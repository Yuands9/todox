#import "shell_ui_darwin.h"
#import <math.h>

extern void txRenderBall(void *, int, int, int, const char *, const char *, double, double, double, double, int, double);
extern double txBallReactionDuration(int reaction);

@implementation TXBallView {
    NSTrackingArea *_area;
    NSPoint _start, _origin;
    BOOL _dragging, _pressed, _over;
    NSTimeInterval _blink, _reactionStart, _reactionDuration;
    int _reaction;
}
- (void)updateTrackingAreas {
    [super updateTrackingAreas];
    if (_area) [self removeTrackingArea:_area];
    _area = [[NSTrackingArea alloc] initWithRect:NSZeroRect options:NSTrackingActiveAlways | NSTrackingInVisibleRect | NSTrackingMouseEnteredAndExited | NSTrackingMouseMoved owner:self userInfo:nil];
    [self addTrackingArea:_area];
}
- (BOOL)acceptsFirstMouse:(NSEvent *)event { return YES; }
- (void)mouseEntered:(NSEvent *)event {
    _over = YES;
    if (!_pressed) TXBallEntered();
    self.needsDisplay = YES;
}
- (void)mouseMoved:(NSEvent *)event {
    if ([_settings[@"ball_animations"] boolValue]) self.needsDisplay = YES;
}
- (void)mouseExited:(NSEvent *)event {
    _over = NO;
    if (!_pressed) TXBallExited();
    self.needsDisplay = YES;
}
- (void)mouseDown:(NSEvent *)event {
    _start = NSEvent.mouseLocation; _origin = self.window.frame.origin;
    _dragging = NO; _pressed = YES;
}
- (void)mouseDragged:(NSEvent *)event {
    NSPoint p = NSEvent.mouseLocation;
    if (!_dragging && hypot(p.x-_start.x,p.y-_start.y) < 3) return;
    if (!_dragging) TXBallDragged();
    _dragging = YES;
    [self.window setFrameOrigin:NSMakePoint(_origin.x + p.x-_start.x,_origin.y + p.y-_start.y)];
}
- (void)mouseUp:(NSEvent *)event {
    _pressed = NO;
    if (_dragging) TXBallReleased(); else TXTogglePanel();
    _dragging = NO;
}
- (void)rightMouseDown:(NSEvent *)event {
    TXBallDragged();
    [NSMenu popUpContextMenu:TXShellMenu() withEvent:event forView:self];
    TXBallExited();
}
- (void)setSettings:(NSDictionary *)settings {
    _settings = [settings copy];
    [self resetBlink];
    self.needsDisplay = YES;
}
- (void)viewDidMoveToWindow { [super viewDidMoveToWindow]; [self resetBlink]; }
- (void)resetBlink {
    [NSObject cancelPreviousPerformRequestsWithTarget:self selector:@selector(blink) object:nil];
    [NSObject cancelPreviousPerformRequestsWithTarget:self selector:@selector(refreshFrame) object:nil];
    if (!self.window || ![_settings[@"ball_animations"] boolValue] || (_settings[@"show_ball"] && ![_settings[@"show_ball"] boolValue])) {
        _reaction=0; _reactionDuration=0;
    }
    if (self.window && [_settings[@"show_ball"] boolValue] && [_settings[@"ball_animations"] boolValue] && !NSWorkspace.sharedWorkspace.accessibilityDisplayShouldReduceMotion)
        [self performSelector:@selector(blink) withObject:nil afterDelay:5.2];
}
- (void)blink {
    if (NSWorkspace.sharedWorkspace.accessibilityDisplayShouldReduceMotion) return;
    _blink = NSProcessInfo.processInfo.systemUptime;
    self.needsDisplay = YES;
    [self performSelector:@selector(blink) withObject:nil afterDelay:5.2];
}
- (void)playReaction:(int)reaction {
    if (!self.window.visible || ![_settings[@"ball_animations"] boolValue] || NSWorkspace.sharedWorkspace.accessibilityDisplayShouldReduceMotion) return;
    _reaction=reaction;
    _reactionStart=NSProcessInfo.processInfo.systemUptime;
    _reactionDuration=txBallReactionDuration(reaction);
    self.needsDisplay=YES;
}
- (NSTimeInterval)reactionRemaining {
    return MAX(0,_reactionStart+_reactionDuration-NSProcessInfo.processInfo.systemUptime);
}
- (void)refreshFrame { self.needsDisplay = YES; }
- (void)viewDidChangeEffectiveAppearance { [super viewDidChangeEffectiveAppearance]; self.needsDisplay = YES; }
- (void)drawRect:(NSRect)dirty {
    int size = MIN(256, MAX(1,(int)ceil(NSWidth([self convertRectToBacking:self.bounds]))));
    NSMutableData *pixels = [NSMutableData dataWithLength:(NSUInteger)size*size*4];
    BOOL animations = [_settings[@"ball_animations"] boolValue] && !NSWorkspace.sharedWorkspace.accessibilityDisplayShouldReduceMotion;
    double t = NSProcessInfo.processInfo.systemUptime;
    double blink = animations && t-_blink < .20 ? sin(M_PI*(t-_blink)/.20) : 0;
    BOOL reacting = animations && _reactionDuration > 0 && t-_reactionStart < _reactionDuration;
    double phase = reacting ? (t-_reactionStart)/_reactionDuration : 0;
    NSPoint p = [self convertPoint:self.window.mouseLocationOutsideOfEventStream fromView:nil];
    BOOL light = ![[self.effectiveAppearance bestMatchFromAppearancesWithNames:@[NSAppearanceNameAqua,NSAppearanceNameDarkAqua]] isEqual:NSAppearanceNameDarkAqua];
    NSString *legacy = _settings[@"ball_style"];
    NSString *material = _settings[@"ball_material"] ?: legacy ?: @"classic";
    NSString *eyes = _settings[@"ball_eyes"] ?: legacy ?: @"a";
    txRenderBall(pixels.mutableBytes, size, light, [_settings[@"focus_end"] doubleValue] > NSDate.date.timeIntervalSince1970,
        material.UTF8String, eyes.UTF8String,
        MAX(-1,MIN(1,p.x/NSMidX(self.bounds)-1)), MAX(-1,MIN(1,1-p.y/NSMidY(self.bounds))),
        animations && (_over || self.trackingPreview), blink, reacting ? _reaction : 0, phase);
    CGDataProviderRef provider = CGDataProviderCreateWithCFData((__bridge CFDataRef)pixels);
    CGColorSpaceRef colorSpace = CGColorSpaceCreateDeviceRGB();
    CGImageRef image = CGImageCreate(size,size,8,32,size*4,colorSpace,kCGImageAlphaPremultipliedFirst|kCGBitmapByteOrder32Little,provider,NULL,false,kCGRenderingIntentDefault);
    if (image) {
        CGContextDrawImage(NSGraphicsContext.currentContext.CGContext,NSRectToCGRect(self.bounds),image);
        CGImageRelease(image);
    }
    CGColorSpaceRelease(colorSpace);
    CGDataProviderRelease(provider);
    if (self.window.visible && animations && (t-_blink < .20 || reacting)) {
        [NSObject cancelPreviousPerformRequestsWithTarget:self selector:@selector(refreshFrame) object:nil];
        [self performSelector:@selector(refreshFrame) withObject:nil afterDelay:1./24.];
    }
}
@end
