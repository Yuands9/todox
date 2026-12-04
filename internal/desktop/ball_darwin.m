#import <Cocoa/Cocoa.h>
#import <math.h>
#import "desktop_darwin.h"
#import "_cgo_export.h"

extern CGFloat txScreenTop(void);
extern TXRect txDesktopRect(NSRect frame);

// Match the shared Go Action values used by the Windows ball.
enum { TogglePanel = 1, ClockChanged = 6, PreviewBall = 7, LeaveBall = 8, DragBall = 9, BallContextMenu = 10 };
static const CGFloat diameter = 60;

@interface TXBallView : NSView
@property int material, eyes;
@property BOOL light, focused, visible, autoHide, trackingPreview, disableAnimation;
- (void)place:(NSPoint)origin snap:(BOOL)snap;
- (void)resetBlink;
- (void)playReaction:(int)reaction;
- (void)refreshDock;
@end

static NSPanel *panel;
static TXBallView *face;

static NSScreen *screenAt(NSPoint p) {
    for (NSScreen *screen in NSScreen.screens) {
        if (NSMouseInRect(p, screen.frame, NO)) return screen;
    }
    return NSScreen.mainScreen;
}

static void sendAction(int action) {
    txDesktopBallAction(action, txDesktopRect(panel.frame), txDesktopRect((panel.screen ?: NSScreen.mainScreen).visibleFrame));
}

@implementation TXBallView {
    NSTrackingArea *_area;
    NSPoint _start, _origin, _expanded;
    BOOL _dragging, _pressed, _over, _retracted;
    NSTimeInterval _blink, _reactionStart, _reactionDuration;
    int _reaction;
}

- (BOOL)ballMotionEnabled {
    return !_disableAnimation && !NSWorkspace.sharedWorkspace.accessibilityDisplayShouldReduceMotion;
}

- (void)updateTrackingAreas {
    [super updateTrackingAreas];
    if (_area) [self removeTrackingArea:_area];
    _area = [[NSTrackingArea alloc] initWithRect:NSZeroRect
        options:NSTrackingActiveAlways | NSTrackingInVisibleRect | NSTrackingMouseEnteredAndExited | NSTrackingMouseMoved owner:self userInfo:nil];
    [self addTrackingArea:_area];
}

- (BOOL)acceptsFirstMouse:(NSEvent *)event { return YES; }

- (void)place:(NSPoint)p snap:(BOOL)snap {
    NSRect work = screenAt(NSMakePoint(p.x + diameter / 2, p.y + diameter / 2)).visibleFrame;
    CGFloat left = NSMinX(work), right = MAX(left, NSMaxX(work) - diameter);
    CGFloat bottom = NSMinY(work), top = MAX(bottom, NSMaxY(work) - diameter);
    p.x = MAX(left, MIN(p.x, right));
    p.y = MAX(bottom, MIN(p.y, top));
    if (snap) {
        if (p.x - left < 16) p.x = left;
        else if (right - p.x < 16) p.x = right;
        if (p.y - bottom < 16) p.y = bottom;
        else if (top - p.y < 16) p.y = top;
    }
    _expanded = p;
    _retracted = NO;
    [panel setFrame:NSMakeRect(p.x, p.y, diameter, diameter) display:YES];
    self.frame = NSMakeRect(0, 0, diameter, diameter);
}

- (void)refreshDock {
    [NSObject cancelPreviousPerformRequestsWithTarget:self selector:@selector(retract) object:nil];
    if (_retracted && (!_autoHide || _over || _trackingPreview)) [self place:_expanded snap:NO];
    if (_visible && _autoHide && !_over && !_pressed && !_trackingPreview) {
        double remaining = _reactionStart + _reactionDuration - NSProcessInfo.processInfo.systemUptime;
        [self performSelector:@selector(retract) withObject:nil afterDelay:MAX(1.2, remaining + 0.1)];
    }
}

- (void)retract {
    if (_retracted || !_visible || _over || _pressed || _trackingPreview || NSPointInRect(NSEvent.mouseLocation, panel.frame)) return;
    NSRect work = panel.screen.visibleFrame;
    NSRect full = NSMakeRect(_expanded.x, _expanded.y, diameter, diameter);
    if (fabs(NSMinX(full) - NSMinX(work)) < 1) full.origin.x -= diameter - 16;
    else if (fabs(NSMaxX(full) - NSMaxX(work)) < 1) full.origin.x += diameter - 16;
    else if (fabs(NSMinY(full) - NSMinY(work)) < 1) full.origin.y -= diameter - 16;
    else if (fabs(NSMaxY(full) - NSMaxY(work)) < 1) full.origin.y += diameter - 16;
    else return;
    NSRect clipped = NSIntersectionRect(full, work);
    _retracted = YES;
    [panel setFrame:clipped display:YES];
    self.frame = NSMakeRect(NSMinX(full) - NSMinX(clipped), NSMinY(full) - NSMinY(clipped), diameter, diameter);
}

- (void)mouseEntered:(NSEvent *)event {
    _over = YES;
    [self refreshDock];
    [NSObject cancelPreviousPerformRequestsWithTarget:self selector:@selector(preview) object:nil];
    if (!_pressed) [self performSelector:@selector(preview) withObject:nil afterDelay:0.32];
    self.needsDisplay = YES;
}
- (void)preview {
    if (_visible && _over && !_pressed && !_trackingPreview) sendAction(PreviewBall);
}
- (void)mouseMoved:(NSEvent *)event {
    if (self.ballMotionEnabled) self.needsDisplay = YES;
}
- (void)mouseExited:(NSEvent *)event {
    _over = NO;
    [NSObject cancelPreviousPerformRequestsWithTarget:self selector:@selector(preview) object:nil];
    if (!_pressed) sendAction(LeaveBall);
    [self refreshDock];
    self.needsDisplay = YES;
}
- (void)mouseDown:(NSEvent *)event {
    _start = NSEvent.mouseLocation;
    _origin = panel.frame.origin;
    _dragging = NO;
    _pressed = YES;
}
- (void)mouseDragged:(NSEvent *)event {
    NSPoint p = NSEvent.mouseLocation;
    if (!_dragging && hypot(p.x - _start.x, p.y - _start.y) < 3) return;
    if (!_dragging) sendAction(DragBall);
    _dragging = YES;
    [panel setFrameOrigin:NSMakePoint(_origin.x + p.x - _start.x, _origin.y + p.y - _start.y)];
}
- (void)mouseUp:(NSEvent *)event {
    _pressed = NO;
    if (_dragging) {
        [self place:panel.frame.origin snap:YES];
        TXRect bounds = txDesktopRect(panel.frame);
        txDesktopBallMoved((TXPoint){bounds.left, bounds.top});
    } else {
        sendAction(TogglePanel);
    }
    _dragging = NO;
    [self refreshDock];
}
- (void)rightMouseDown:(NSEvent *)event {
    [NSObject cancelPreviousPerformRequestsWithTarget:self selector:@selector(preview) object:nil];
    sendAction(BallContextMenu);
}
- (void)clockChanged:(NSNotification *)note { sendAction(ClockChanged); }
- (void)screenChanged:(NSNotification *)note {
    [self place:_expanded snap:NO];
    [self refreshDock];
}
- (void)resetBlink {
    [NSObject cancelPreviousPerformRequestsWithTarget:self selector:@selector(blink) object:nil];
    if (!_visible || !self.ballMotionEnabled) _reactionDuration = 0;
    else [self performSelector:@selector(blink) withObject:nil afterDelay:5.2];
    self.needsDisplay = YES;
}
- (void)blink {
    if (!_visible || !self.ballMotionEnabled) return;
    _blink = NSProcessInfo.processInfo.systemUptime;
    self.needsDisplay = YES;
    [self performSelector:@selector(blink) withObject:nil afterDelay:5.2];
}
- (void)playReaction:(int)reaction {
    if (!_visible || !self.ballMotionEnabled) return;
    _reaction = reaction;
    _reactionStart = NSProcessInfo.processInfo.systemUptime;
    _reactionDuration = txBallReactionDuration(reaction);
    [self refreshDock];
    self.needsDisplay = YES;
}
- (void)refreshFrame { self.needsDisplay = YES; }
- (void)drawRect:(NSRect)dirty {
    int size = MIN(256, MAX(1, (int)ceil(NSWidth([self convertRectToBacking:self.bounds]))));
    NSMutableData *pixels = [NSMutableData dataWithLength:(NSUInteger)size * size * 4];
    double t = NSProcessInfo.processInfo.systemUptime;
    BOOL animations = self.ballMotionEnabled;
    double blink = animations && t - _blink < .20 ? sin(M_PI * (t - _blink) / .20) : 0;
    BOOL reacting = animations && _reactionDuration > 0 && t - _reactionStart < _reactionDuration;
    NSPoint p = [self convertPoint:panel.mouseLocationOutsideOfEventStream fromView:nil];
    txRenderBall(pixels.mutableBytes, size, _light, _focused, _material, _eyes,
        MAX(-1, MIN(1, p.x / NSMidX(self.bounds) - 1)), MAX(-1, MIN(1, 1 - p.y / NSMidY(self.bounds))),
        animations && (_over || _trackingPreview), blink, reacting ? _reaction : 0,
        reacting ? (t - _reactionStart) / _reactionDuration : 0);
    CGDataProviderRef provider = CGDataProviderCreateWithCFData((__bridge CFDataRef)pixels);
    CGColorSpaceRef space = CGColorSpaceCreateDeviceRGB();
    CGImageRef image = CGImageCreate(size, size, 8, 32, size * 4, space,
        kCGImageAlphaPremultipliedFirst | kCGBitmapByteOrder32Little, provider, NULL, false, kCGRenderingIntentDefault);
    if (image) {
        CGContextDrawImage(NSGraphicsContext.currentContext.CGContext, NSRectToCGRect(self.bounds), image);
        CGImageRelease(image);
    }
    CGColorSpaceRelease(space);
    CGDataProviderRelease(provider);
    if (_visible && animations && (t - _blink < .20 || reacting)) {
        [NSObject cancelPreviousPerformRequestsWithTarget:self selector:@selector(refreshFrame) object:nil];
        [self performSelector:@selector(refreshFrame) withObject:nil afterDelay:1. / 24.];
    }
}
@end

TXPoint txLegacyBallPosition(double x, double y) {
    return (TXPoint){round(x), round(txScreenTop() - y - diameter)};
}

void txOpenBall(const char *title, int x, int y, int saved) {
    panel = [[NSPanel alloc] initWithContentRect:NSMakeRect(0, 0, diameter, diameter)
        styleMask:NSWindowStyleMaskBorderless | NSWindowStyleMaskNonactivatingPanel backing:NSBackingStoreBuffered defer:NO];
    panel.title = [NSString stringWithUTF8String:title];
    panel.opaque = NO;
    panel.backgroundColor = NSColor.clearColor;
    panel.hasShadow = NO;
    panel.hidesOnDeactivate = NO;
    panel.level = NSFloatingWindowLevel;
    panel.collectionBehavior = NSWindowCollectionBehaviorCanJoinAllSpaces | NSWindowCollectionBehaviorFullScreenAuxiliary;
    face = [[TXBallView alloc] initWithFrame:panel.contentView.bounds];
    [panel.contentView addSubview:face];
    if (saved) {
        [face place:NSMakePoint(x, txScreenTop() - y - diameter) snap:NO];
    } else {
        NSRect work = screenAt(NSEvent.mouseLocation).visibleFrame;
        [face place:NSMakePoint(NSMaxX(work) - 84, NSMidY(work)) snap:NO];
    }
    NSNotificationCenter *center = NSNotificationCenter.defaultCenter;
    [center addObserver:face selector:@selector(screenChanged:) name:NSApplicationDidChangeScreenParametersNotification object:nil];
    [center addObserver:face selector:@selector(clockChanged:) name:NSSystemClockDidChangeNotification object:nil];
    [center addObserver:face selector:@selector(clockChanged:) name:NSSystemTimeZoneDidChangeNotification object:nil];
    [NSWorkspace.sharedWorkspace.notificationCenter addObserver:face selector:@selector(clockChanged:) name:NSWorkspaceDidWakeNotification object:nil];
}

void txShowBall(int visible) {
    face.visible = visible;
    if (visible) [panel orderFrontRegardless];
    else [panel orderOut:nil];
    [face resetBlink];
    [face refreshDock];
}
void txResetBall(void) {
    NSRect work = screenAt(NSEvent.mouseLocation).visibleFrame;
    [face place:NSMakePoint(NSMaxX(work) - 84, NSMidY(work)) snap:NO];
    TXRect bounds = txDesktopRect(panel.frame);
    txDesktopBallMoved((TXPoint){bounds.left, bounds.top});
    [face refreshDock];
}
void txCloseBall(void) {
    if (!face) return;
    [NSNotificationCenter.defaultCenter removeObserver:face];
    [NSWorkspace.sharedWorkspace.notificationCenter removeObserver:face];
    [NSObject cancelPreviousPerformRequestsWithTarget:face];
    [panel close];
    face = nil;
    panel = nil;
}
void txFocusBall(int value) { face.focused = value; face.needsDisplay = YES; }
void txStyleBall(int light, int material, int eyes) {
    face.light = light;
    face.material = material;
    face.eyes = eyes;
    face.needsDisplay = YES;
}
void txDockBall(int opacity, int hide, int disableAnimation) {
    panel.alphaValue = opacity / 100.0;
    face.autoHide = hide;
    face.disableAnimation = disableAnimation;
    [face resetBlink];
    [face refreshDock];
}
void txTrackBallPreview(int tracking) {
    face.trackingPreview = tracking;
    [face refreshDock];
}
void txReactBall(int reaction) { [face playReaction:reaction]; }
int txBallContainsPointer(void) { return panel.visible && NSPointInRect(NSEvent.mouseLocation, panel.frame); }
