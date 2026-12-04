#import <Cocoa/Cocoa.h>
#import <QuartzCore/QuartzCore.h>
#import "desktop_darwin.h"

CGFloat txScreenTop(void) {
    return NSMaxY(NSScreen.screens.firstObject.frame);
}

TXRect txDesktopRect(NSRect frame) {
    CGFloat top = txScreenTop();
    return (TXRect){round(NSMinX(frame)), round(top - NSMaxY(frame)),
        round(NSMaxX(frame)), round(top - NSMinY(frame))};
}

static NSWindow *findWindow(const char *title) {
    NSString *name = [NSString stringWithUTF8String:title];
    for (NSWindow *window in NSApp.windows) {
        if ([window.title isEqualToString:name]) return window;
    }
    return nil;
}

void txMoveDesktopWindow(const char *title, TXPoint point) {
    NSWindow *window = findWindow(title);
    [window setFrameOrigin:NSMakePoint(point.x, txScreenTop() - point.y - NSHeight(window.frame))];
}

int txResizeDesktopWindow(const char *title, TXRect bounds) {
    NSWindow *window = findWindow(title);
    if (!window) return 0;
    [window setFrame:NSMakeRect(bounds.left, txScreenTop() - bounds.bottom,
        bounds.right - bounds.left, bounds.bottom - bounds.top) display:YES];
    return 1;
}

int txDesktopWindowBounds(const char *title, TXRect *bounds) {
    NSWindow *window = findWindow(title);
    if (!window || !window.visible) return 0;
    *bounds = txDesktopRect(window.frame);
    return 1;
}

void txActivateDesktopWindow(const char *title) {
    [findWindow(title) makeKeyAndOrderFront:nil];
    [NSApp activateIgnoringOtherApps:YES];
}

int txDesktopWindowOpacity(const char *title, int opacity) {
    NSWindow *window = findWindow(title);
    if (!window) return 0;
    window.alphaValue = opacity / 255.0;
    return 1;
}

void txRoundDesktopWindow(const char *title, int radius) {
    NSWindow *window = findWindow(title);
    if (!window) return;
    window.opaque = NO;
    window.backgroundColor = NSColor.clearColor;
    window.contentView.layer.cornerRadius = radius;
    window.contentView.layer.masksToBounds = YES;
}

TXPoint txDesktopPointer(void) {
    NSPoint cursor = NSEvent.mouseLocation;
    return (TXPoint){round(cursor.x), round(txScreenTop() - cursor.y)};
}
