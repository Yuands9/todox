#import "shell_ui_darwin.h"
#import <Carbon/Carbon.h>
#import <ApplicationServices/ApplicationServices.h>
#import <UserNotifications/UserNotifications.h>
#import <math.h>

static NSString * const activationName = @"TodoX.OpenWorkspace";

static NSMenuItem *action(NSMenu *menu, NSString *name, id target, SEL selector, NSString *key) {
    NSMenuItem *item = [menu addItemWithTitle:name action:selector keyEquivalent:key ?: @""];
    item.target = target;
    return item;
}
static NSScreen *screenAt(NSPoint p) {
    for (NSScreen *screen in NSScreen.screens) if (NSPointInRect(p, screen.frame)) return screen;
    return NSScreen.mainScreen;
}
static double bounded(double value, double lo, double hi) { return MAX(lo, MIN(hi,value)); }

@interface TXHoverContent : NSView
@end
@implementation TXHoverContent {
    NSTrackingArea *_area;
}
- (void)updateTrackingAreas {
    [super updateTrackingAreas];
    if (_area) [self removeTrackingArea:_area];
    _area = [[NSTrackingArea alloc] initWithRect:NSZeroRect options:NSTrackingMouseEnteredAndExited|NSTrackingActiveAlways|NSTrackingInVisibleRect owner:self userInfo:nil];
    [self addTrackingArea:_area];
}
- (void)mouseExited:(NSEvent *)event { TXBallExited(); }
@end

@interface TXQuickWindow : NSPanel
@end
@implementation TXQuickWindow
- (void)cancelOperation:(id)sender { [self close]; }
@end

@interface TXShell : NSObject <NSApplicationDelegate, NSMenuDelegate, NSTableViewDelegate, NSTableViewDataSource, UNUserNotificationCenterDelegate, NSWindowDelegate>
@property(nonatomic,strong) NSStatusItem *status;
@property(nonatomic,strong) NSPanel *ball, *preview, *compact;
@property(nonatomic,strong) TXBallView *face;
@property(nonatomic,strong) NSTableView *previewList, *compactList;
@property(nonatomic,strong) NSTextField *emptyPreview;
@property(nonatomic,strong) NSSearchField *search;
@property(nonatomic,strong) NSPopUpButton *filter, *source;
@property(nonatomic,strong) NSButton *focus;
@property(nonatomic,strong) NSArray *previewTasks, *compactTasks, *stages, *categories;
@property(nonatomic,strong) NSDictionary *settings;
@property(nonatomic,strong) NSNumber *latestID;
@property(nonatomic,strong) NSNumber *latestOccurrence;
@property(nonatomic,copy) NSString *latestTitle;
@property(nonatomic,weak) NSStackView *workspaceReminder, *compactReminder;
@property(nonatomic) NSUInteger reminderGeneration;
@property(nonatomic,strong) NSTimer *alarm, *focusClock;
@property(nonatomic) NSTimeInterval nextReminder;
@property(nonatomic) NSPoint expandedOrigin;
@property(nonatomic) BOOL retracted, refreshing, menuOpen, compactPinned;
@property(nonatomic) EventHotKeyRef quickKey, captureKey;
@property(nonatomic) EventHandlerRef keyHandler;
- (void)togglePanel;
- (void)reload;
- (NSString *)bindShortcuts:(NSDictionary *)settings;
- (void)showPreview;
- (void)hidePreview;
- (void)retractLater;
- (void)showPanel;
- (void)save:(NSDictionary *)values;
- (void)expand;
- (void)placeBall:(NSPoint)origin persist:(BOOL)persist;
- (void)captureSelection;
- (NSMenu *)menu;
- (void)updateReminderBanner;
- (void)dismissReminder:(id)sender;
@end
static TXShell *shell;

NSStackView *TXReminderBanner(BOOL compact) {
    NSTextField *title = TXLabel(@"");
    title.lineBreakMode = NSLineBreakByTruncatingTail;
    [title setContentHuggingPriority:1 forOrientation:NSLayoutConstraintOrientationHorizontal];
    [title setContentCompressionResistancePriority:NSLayoutPriorityDefaultLow forOrientation:NSLayoutConstraintOrientationHorizontal];
    NSStackView *row = TXStack(NO,@[title,TXButton(@"查看提醒",shell,@selector(reminderAction:)),
        TXButton(@"稍后提醒",shell,@selector(snoozeLatest:)),TXButton(@"关闭提醒",shell,@selector(dismissReminder:))]);
    if (compact) shell.compactReminder = row; else shell.workspaceReminder = row;
    [shell updateReminderBanner];
    return row;
}

static OSStatus hotkeyEvent(EventHandlerCallRef next, EventRef event, void *context) {
    EventHotKeyID key = {0};
    if (GetEventParameter(event, kEventParamDirectObject, typeEventHotKeyID, NULL, sizeof(key), NULL, &key) != noErr || key.signature != 'TdXk') return eventNotHandledErr;
    if (NSApp.modalWindow) { NSBeep(); return noErr; }
    if (key.id == 1) { [shell hidePreview]; TXEditTask(@{}); } else [shell captureSelection];
    return noErr;
}
typedef struct { UInt32 code, flags; } TXKey;
static BOOL parseKey(NSString *value, TXKey *key) {
    NSDictionary *codes = @{
        @"A":@0,@"S":@1,@"D":@2,@"F":@3,@"H":@4,@"G":@5,@"Z":@6,@"X":@7,@"C":@8,@"V":@9,@"B":@11,@"Q":@12,@"W":@13,@"E":@14,@"R":@15,@"Y":@16,@"T":@17,@"1":@18,@"2":@19,@"3":@20,@"4":@21,@"6":@22,@"5":@23,@"9":@25,@"7":@26,@"8":@28,@"0":@29,@"O":@31,@"U":@32,@"I":@34,@"P":@35,@"L":@37,@"J":@38,@"K":@40,@"N":@45,@"M":@46,@"ENTER":@36,@"RETURN":@36,@"TAB":@48,@"SPACE":@49,@"ESC":@53,@"ESCAPE":@53,@"F1":@122,@"F2":@120,@"F3":@99,@"F4":@118,@"F5":@96,@"F6":@97,@"F7":@98,@"F8":@100,@"F9":@101,@"F10":@109,@"F11":@103,@"F12":@111};
    NSArray *parts = [value.uppercaseString componentsSeparatedByString:@"+"];
    NSDictionary *mods = @{@"COMMAND":@(cmdKey),@"CMD":@(cmdKey),@"ALT":@(optionKey),@"OPTION":@(optionKey),@"CTRL":@(controlKey),@"CONTROL":@(controlKey),@"SHIFT":@(shiftKey)};
    UInt32 flags = 0;
    NSCharacterSet *spaces = NSCharacterSet.whitespaceCharacterSet;
    NSNumber *code = codes[[parts.lastObject stringByTrimmingCharactersInSet:spaces]];
    for (NSUInteger i=0; i+1 < parts.count; ++i) {
        NSNumber *modifier = mods[[parts[i] stringByTrimmingCharactersInSet:spaces]];
        if (!modifier || (flags & modifier.unsignedIntValue)) return NO;
        flags |= modifier.unsignedIntValue;
    }
    if (!code || !flags) return NO;
    *key=(TXKey){code.unsignedIntValue,flags};
    return YES;
}
NSString *TXHotkeyError(NSString *quick, NSString *capture) {
    TXKey first={0}, second={0};
    if ((quick.length && !parseKey(quick,&first)) || (capture.length && !parseKey(capture,&second))) {
        return @"快捷键需要一个或多个修饰键及一个按键，例如 Ctrl+Alt+T。留空可关闭。";
    }
    if (quick.length && capture.length && first.code==second.code && first.flags==second.flags) return @"两个快捷键需要不同的组合。";
    return nil;
}
static EventHotKeyRef bindKey(NSString *value, UInt32 identifier) {
    TXKey key;
    if (!value.length || !parseKey(value,&key)) return NULL;
    EventHotKeyRef ref = NULL;
    RegisterEventHotKey(key.code,key.flags,(EventHotKeyID){'TdXk',identifier},GetApplicationEventTarget(),0,&ref);
    return ref;
}

NSDictionary *TXResetShortcuts(void) {
    NSDictionary *defaults=TXCall(@"shortcutDefaults",@{});
    if (!defaults) return nil;
    NSDictionary *previous=shell.settings;
    NSString *blocked=[shell bindShortcuts:defaults];
    if (blocked) {
        [shell bindShortcuts:previous];
        TXWarn([NSString stringWithFormat:@"快捷键 %@ 无法注册，请检查是否被占用。",blocked]);
        return nil;
    }
    if (!TXCall(@"saveSettings",@{@"settings":defaults})) {
        [shell bindShortcuts:previous];
        return nil;
    }
    NSMutableDictionary *settings=[previous mutableCopy];
    [settings addEntriesFromDictionary:defaults];
    shell.settings=settings;
    return defaults;
}

@implementation TXShell
- (void)applicationDidFinishLaunching:(NSNotification *)note {
    NSMenu *main = [NSMenu new];
    NSMenu *app = [NSMenu new];
    [main addItemWithTitle:@"TodoX" action:NULL keyEquivalent:@""].submenu = app;
    action(app,@"设置…",self,@selector(settingsAction:),@",");
    action(app,@"隐藏 TodoX",NSApp,@selector(hide:),@"h");
    action(app,@"退出 TodoX",NSApp,@selector(terminate:),@"q");
    NSMenu *edit = [NSMenu new];
    [main addItemWithTitle:@"编辑" action:NULL keyEquivalent:@""].submenu = edit;
    action(edit,@"撤销",nil,@selector(undo:),@"z");
    action(edit,@"重做",nil,@selector(redo:),@"Z");
    [edit addItem:NSMenuItem.separatorItem];
    action(edit,@"剪切",nil,@selector(cut:),@"x");
    action(edit,@"复制",nil,@selector(copy:),@"c");
    action(edit,@"粘贴",nil,@selector(paste:),@"v");
    action(edit,@"全选",nil,@selector(selectAll:),@"a");
    NSMenu *tasks = [NSMenu new];
    [main addItemWithTitle:@"任务" action:NULL keyEquivalent:@""].submenu = tasks;
    action(tasks,@"新建任务…",self,@selector(quickAction:),@"n");
    action(tasks,@"搜索待办",self,@selector(findTask:),@"f");
    action(tasks,@"工作台",self,@selector(workspaceAction:),@"1");
    action(tasks,@"快捷面板",self,@selector(panelAction:),@"2");
    NSApp.mainMenu = main;

    self.status = [NSStatusBar.systemStatusBar statusItemWithLength:NSVariableStatusItemLength];
    self.status.button.image = [NSImage imageWithSystemSymbolName:@"checklist" accessibilityDescription:@"TodoX"];
    if (!self.status.button.image) self.status.button.title = @"TX";
    self.status.button.toolTip = NSBundle.mainBundle.infoDictionary[@"CFBundleDisplayName"] ?: @"TodoX";
    self.status.menu = [NSMenu new]; self.status.menu.delegate = self;
    self.ball = [[NSPanel alloc] initWithContentRect:NSMakeRect(0,0,60,60) styleMask:NSWindowStyleMaskBorderless|NSWindowStyleMaskNonactivatingPanel backing:NSBackingStoreBuffered defer:NO];
    self.ball.opaque = NO; self.ball.backgroundColor = NSColor.clearColor;
    self.ball.hasShadow = NO; self.ball.hidesOnDeactivate = NO;
    self.ball.level = NSFloatingWindowLevel;
    self.ball.collectionBehavior = NSWindowCollectionBehaviorCanJoinAllSpaces | NSWindowCollectionBehaviorFullScreenAuxiliary;
    self.face = [[TXBallView alloc] initWithFrame:self.ball.contentView.bounds];
    [self.ball.contentView addSubview:self.face];
    NSDictionary *pos = TXCall(@"ballPosition",@{});
    NSRect screen = NSScreen.mainScreen.visibleFrame;
    [self placeBall:pos[@"x"] ? NSMakePoint([pos[@"x"] doubleValue],[pos[@"y"] doubleValue]) : NSMakePoint(NSMaxX(screen)-84,NSMidY(screen)) persist:NO];
    EventTypeSpec type = {kEventClassKeyboard,kEventHotKeyPressed};
    InstallApplicationEventHandler(hotkeyEvent,1,&type,NULL,&_keyHandler);
    NSNotificationCenter *center = NSNotificationCenter.defaultCenter;
    [center addObserver:self selector:@selector(changed:) name:@"TXChanged" object:nil];
    [center addObserver:self selector:@selector(changed:) name:NSSystemClockDidChangeNotification object:nil];
    [center addObserver:self selector:@selector(changed:) name:NSSystemTimeZoneDidChangeNotification object:nil];
    [NSWorkspace.sharedWorkspace.notificationCenter addObserver:self selector:@selector(changed:) name:NSWorkspaceDidWakeNotification object:nil];
    [center addObserver:self selector:@selector(screenChanged:) name:NSApplicationDidChangeScreenParametersNotification object:nil];
    [NSDistributedNotificationCenter.defaultCenter addObserver:self selector:@selector(reopen:) name:activationName object:TXCall(@"dataDir",@{}) suspensionBehavior:NSNotificationSuspensionBehaviorDeliverImmediately];
    if (NSBundle.mainBundle.bundleIdentifier) UNUserNotificationCenter.currentNotificationCenter.delegate = self;
    [self reload];
    if ([_settings[@"compact"] boolValue]) [self showPanel]; else TXShowWorkspace();
    [self retractLater];
    TXUpdateSchedule();
    TXCall(@"updateReady",@{});
}
- (BOOL)applicationShouldHandleReopen:(NSApplication *)sender hasVisibleWindows:(BOOL)visible { [self workspaceAction:nil]; return YES; }
- (NSApplicationTerminateReply)applicationShouldTerminate:(NSApplication *)sender {
    if (!TXCloseTaskEditor()) return NSTerminateCancel;
    // Finish the current terminate Apple event before unwinding -run so Go
    // gets to close SQLite. A stop from a run-loop source needs a wake event.
    dispatch_async(dispatch_get_main_queue(), ^{
        [NSApp stop:nil];
        NSEvent *wake = [NSEvent otherEventWithType:NSEventTypeApplicationDefined
            location:NSZeroPoint modifierFlags:0 timestamp:0 windowNumber:0 context:nil
            subtype:0 data1:0 data2:0];
        [NSApp postEvent:wake atStart:NO];
    });
    return NSTerminateCancel;
}
- (void)cleanup {
    [_alarm invalidate]; [_focusClock invalidate];
    [NSObject cancelPreviousPerformRequestsWithTarget:self];
    [NSObject cancelPreviousPerformRequestsWithTarget:_face];
    if (_quickKey) UnregisterEventHotKey(_quickKey);
    if (_captureKey) UnregisterEventHotKey(_captureKey);
    if (_keyHandler) RemoveEventHandler(_keyHandler);
    [NSNotificationCenter.defaultCenter removeObserver:self];
    [NSDistributedNotificationCenter.defaultCenter removeObserver:self];
    [NSWorkspace.sharedWorkspace.notificationCenter removeObserver:self];
    [NSStatusBar.systemStatusBar removeStatusItem:_status];
}
- (void)reopen:(NSNotification *)note { if (!NSApp.modalWindow) [self workspaceAction:nil]; }
- (void)screenChanged:(NSNotification *)note { [self placeBall:_expandedOrigin persist:NO]; [self hidePreview]; [self retractLater]; }
- (void)changed:(NSNotification *)note {
    if ([note.object isEqual:@"restore"]) {
        [self dismissReminder:nil];
        _nextReminder = 0;
    }
    [NSObject cancelPreviousPerformRequestsWithTarget:self selector:@selector(reload) object:nil];
    [self performSelector:@selector(reload) withObject:nil afterDelay:0];
}
- (void)menuNeedsUpdate:(NSMenu *)menu {
    if (menu != _status.menu) return;
    NSMenu *fresh = self.menu;
    [menu removeAllItems];
    for (NSMenuItem *item in fresh.itemArray) { [fresh removeItem:item]; [menu addItem:item]; }
}
- (NSMenu *)menu {
    NSMenu *menu = [NSMenu new];
    action(menu,@"打开工作台",self,@selector(workspaceAction:),nil);
    action(menu,_compact.visible ? @"收起快捷面板":@"打开快捷面板",self,@selector(panelAction:),nil);
    action(menu,@"新建任务…",self,@selector(quickAction:),nil);
    action(menu,@"新建项目…",self,@selector(projectAction:),nil);
    [menu addItem:NSMenuItem.separatorItem];
    action(menu,[self focusLabel],self,@selector(focusAction:),nil);
    if (_latestID) {
        action(menu,[NSString stringWithFormat:@"提醒 · %@",_latestTitle],self,@selector(reminderAction:),nil);
        action(menu,@"稍后提醒",self,@selector(snoozeLatest:),nil);
        action(menu,@"关闭提醒",self,@selector(dismissReminder:),nil);
    }
    action(menu,[_settings[@"show_ball"] boolValue] ? @"隐藏浮球":@"显示浮球",self,@selector(ballAction:),nil);
    action(menu,@"找回浮球",self,@selector(findBall:),nil);
    action(menu,@"设置…",self,@selector(settingsAction:),nil);
    [menu addItem:NSMenuItem.separatorItem];
    action(menu,@"退出 TodoX",NSApp,@selector(terminate:),nil);
    return menu;
}
- (void)settingsAction:(id)sender { [self hidePreview]; TXShowSettings(); }
- (void)findTask:(id)sender { if (!NSApp.modalWindow) TXFocusTaskSearch(); }
- (void)workspaceAction:(id)sender {
    [self hidePreview]; [_compact close]; TXShowWorkspace();
    if ([_settings[@"compact"] boolValue]) [self save:@{@"compact":@NO}];
}
- (void)panelAction:(id)sender { [self togglePanel]; }
- (void)quickAction:(id)sender { [self hidePreview]; TXEditTask(@{}); }
- (void)projectAction:(id)sender { [self hidePreview]; TXNewProject(); }
- (void)save:(NSDictionary *)values { TXCall(@"saveSettings",@{@"settings":values}); }
- (void)ballAction:(id)sender { [self save:@{@"show_ball":TXBool(![_settings[@"show_ball"] boolValue])}]; }
- (void)findBall:(id)sender {
    NSRect r = screenAt(NSEvent.mouseLocation).visibleFrame;
    [self placeBall:NSMakePoint(NSMaxX(r)-90,NSMidY(r)) persist:YES];
    if (![_settings[@"show_ball"] boolValue]) [self save:@{@"show_ball":@YES}];
    [_ball orderFrontRegardless];
}
- (NSString *)focusLabel {
    double seconds = [_settings[@"focus_end"] doubleValue]-NSDate.date.timeIntervalSince1970;
    return seconds > 0 ? [NSString stringWithFormat:@"结束专注（剩余 %.0f 分钟）",ceil(seconds/60)] : [NSString stringWithFormat:@"开始专注 · %@ 分钟", _settings[@"focus_minutes"] ?: @25];
}
- (void)focusAction:(id)sender {
    NSTimeInterval now = NSDate.date.timeIntervalSince1970;
    long long end = [_settings[@"focus_end"] doubleValue] > now ? 0 : (long long)now+60*(NSInteger)bounded([_settings[@"focus_minutes"] integerValue],1,720);
    [self save:@{@"focus_end":@(end)}];
}
- (void)captureSelection {
    if (!AXIsProcessTrustedWithOptions((__bridge CFDictionaryRef)@{(__bridge NSString *)kAXTrustedCheckOptionPrompt:@YES})) {
        TXWarn(@"请在「系统设置 → 隐私与安全性 → 辅助功能」中允许 TodoX，然后返回原应用重试选区快捷键。");
        return;
    }
    NSString *source = NSWorkspace.sharedWorkspace.frontmostApplication.localizedName ?: @"";
    AXUIElementRef system = AXUIElementCreateSystemWide();
    CFTypeRef focused = NULL, value = NULL;
    if (AXUIElementCopyAttributeValue(system,kAXFocusedUIElementAttribute,&focused) == kAXErrorSuccess && CFGetTypeID(focused)==AXUIElementGetTypeID())
        AXUIElementCopyAttributeValue((AXUIElementRef)focused,kAXSelectedTextAttribute,&value);
    NSString *text = value && CFGetTypeID(value) == CFStringGetTypeID() ? [(__bridge NSString *)value copy] : nil;
    if (focused) CFRelease(focused);
    if (value) CFRelease(value);
    CFRelease(system);
    if (!text.length) { TXWarn(@"原应用没有提供选中文字。可以复制内容后，在新建任务中粘贴。"); return; }
    NSString *first = [text componentsSeparatedByCharactersInSet:NSCharacterSet.newlineCharacterSet].firstObject;
    if (first.length > 200) first = [first substringWithRange:[first rangeOfComposedCharacterSequencesForRange:NSMakeRange(0,200)]];
    TXEditTask(@{@"Title":first ?: @"", @"Notes":[first isEqual:text] ? @"" : text, @"Source":source});
}
- (void)placeBall:(NSPoint)p persist:(BOOL)persist {
    NSSize size = NSMakeSize(60,60);
    NSRect r = screenAt(NSMakePoint(p.x+size.width/2,p.y+size.height/2)).visibleFrame;
    p.x = bounded(p.x,NSMinX(r),NSMaxX(r)-size.width); p.y = bounded(p.y,NSMinY(r),NSMaxY(r)-size.height);
    if (persist) {
        if (p.x-NSMinX(r)<16) p.x = NSMinX(r);
        else if (NSMaxX(r)-p.x-size.width<16) p.x = NSMaxX(r)-size.width;
        if (p.y-NSMinY(r)<16) p.y = NSMinY(r);
        else if (NSMaxY(r)-p.y-size.height<16) p.y = NSMaxY(r)-size.height;
        TXCall(@"saveBallPosition",@{@"x":@(p.x),@"y":@(p.y)});
    }
    self.expandedOrigin = p; self.retracted = NO; [_ball setFrame:NSMakeRect(p.x,p.y,60,60) display:NO]; _face.frame = NSMakeRect(0,0,60,60);
}
- (void)expand {
    [NSObject cancelPreviousPerformRequestsWithTarget:self selector:@selector(retract) object:nil];
    [NSObject cancelPreviousPerformRequestsWithTarget:self selector:@selector(leftPreview) object:nil];
    if (_retracted) [self placeBall:_expandedOrigin persist:NO];
}
- (void)retractLater {
    [NSObject cancelPreviousPerformRequestsWithTarget:self selector:@selector(retract) object:nil];
    if ([_settings[@"ball_auto_hide"] boolValue] && [_settings[@"show_ball"] boolValue])
        [self performSelector:@selector(retract) withObject:nil afterDelay:MAX(1.2,[_face reactionRemaining]+0.1)];
}
- (void)retract {
    if (_retracted || !_ball.visible || _preview.visible || NSPointInRect(NSEvent.mouseLocation,_ball.frame)) return;
    NSRect r = _ball.screen.visibleFrame, b = _ball.frame;
    NSPoint p = _expandedOrigin;
    if (fabs(p.x-NSMinX(r))<1) p.x -= b.size.width-16;
    else if (fabs(p.x+b.size.width-NSMaxX(r))<1) p.x += b.size.width-16;
    else if (fabs(p.y-NSMinY(r))<1) p.y -= b.size.height-16;
    else if (fabs(p.y+b.size.height-NSMaxY(r))<1) p.y += b.size.height-16;
    else return;
    // Shrink inside this display; an adjacent monitor must not receive the hidden body.
    NSRect full = NSMakeRect(p.x,p.y,b.size.width,b.size.height);
    NSRect visible = NSIntersectionRect(full,r);
    [_ball setFrame:visible display:NO];
    _face.frame = NSMakeRect(p.x-visible.origin.x,p.y-visible.origin.y,b.size.width,b.size.height);
    _retracted = YES;
}
- (void)hidePreview {
    [NSObject cancelPreviousPerformRequestsWithTarget:self selector:@selector(showPreview) object:nil];
    [_preview close];
    _preview = nil; _previewList = nil; _previewTasks = nil; _emptyPreview = nil;
    _face.trackingPreview = NO; _face.needsDisplay = YES; [self refreshFocusClock];
}
- (void)leftPreview {
    if (_menuOpen || NSPointInRect(NSEvent.mouseLocation,_ball.frame) || (_preview.visible && NSPointInRect(NSEvent.mouseLocation,_preview.frame))) return;
    [self hidePreview]; [self retractLater];
}
- (NSTableView *)tableIn:(NSView *)content frame:(NSRect)frame {
    NSScrollView *scroll = [[NSScrollView alloc] initWithFrame:frame];
    scroll.hasVerticalScroller = YES; scroll.autohidesScrollers = YES;
    scroll.autoresizingMask = NSViewWidthSizable|NSViewHeightSizable;
    NSTableView *table = [NSTableView new];
    NSTableColumn *column = [[NSTableColumn alloc] initWithIdentifier:@"task"];
    [table addTableColumn:column]; table.headerView = nil; table.rowHeight = 48;
    table.columnAutoresizingStyle = NSTableViewLastColumnOnlyAutoresizingStyle;
    table.selectionHighlightStyle = NSTableViewSelectionHighlightStyleNone;
    table.delegate = self; table.dataSource = self;
    scroll.documentView = table; [content addSubview:scroll];
    return table;
}
- (void)showPreview {
    if (_retracted || !_ball.visible || NSApp.modalWindow || !NSPointInRect(NSEvent.mouseLocation,_ball.frame)) return;
    [self openPreview];
}
- (void)openPreview {
    if (_preview.visible) return;
    self.preview = [[NSPanel alloc] initWithContentRect:NSMakeRect(0,0,340,65) styleMask:NSWindowStyleMaskBorderless|NSWindowStyleMaskNonactivatingPanel backing:NSBackingStoreBuffered defer:NO];
    _preview.releasedWhenClosed = NO; _preview.hidesOnDeactivate = NO; _preview.hasShadow = YES;
    _preview.opaque = NO; _preview.backgroundColor = NSColor.clearColor;
    _preview.level = NSFloatingWindowLevel+1; _preview.collectionBehavior = _ball.collectionBehavior;
    TXHoverContent *content = [[TXHoverContent alloc] initWithFrame:_preview.contentView.bounds];
    content.wantsLayer = YES; content.layer.cornerRadius = 12; content.layer.masksToBounds = YES;
    NSVisualEffectView *background = [[NSVisualEffectView alloc] initWithFrame:content.bounds];
    background.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
    background.material = NSVisualEffectMaterialPopover; background.state = NSVisualEffectStateActive;
    [content addSubview:background]; _preview.contentView = content;
    self.previewList = [self tableIn:content frame:NSInsetRect(content.bounds,4,4)];
    self.emptyPreview = TXLabel(@"暂无待处理任务");
    _emptyPreview.frame = NSInsetRect(content.bounds,12,13); [content addSubview:_emptyPreview];
    self.stages = TXItems(TXCall(@"stages",@{}));
    [self updateTables:TXItems(TXCall(@"tasks",@{}))];
    [_preview orderFrontRegardless]; [self refreshFocusClock];
    _face.trackingPreview = YES; _face.needsDisplay = YES;
}
- (void)layoutPreview {
    CGFloat height = MAX(1,MIN(5,_previewTasks.count))*50+8, width = 340;
    NSRect r = _ball.screen.visibleFrame,b = _ball.frame;
    CGFloat y = NSMinY(b)-height;
    if (y < NSMinY(r)) y = NSMaxY(b);
    [_preview setFrame:NSMakeRect(bounded(NSMidX(b)-width/2,NSMinX(r),NSMaxX(r)-width),bounded(y,NSMinY(r),NSMaxY(r)-height),width,height) display:YES];
    _emptyPreview.hidden = _previewTasks.count != 0;
    _emptyPreview.stringValue = [_settings[@"focus_end"] doubleValue]>NSDate.date.timeIntervalSince1970 ? self.focusLabel : @"暂无待处理任务";
}
- (void)togglePanel {
    [self hidePreview];
    if (_compact.visible) { [_compact close]; return; }
    [self showPanel];
    if (![_settings[@"compact"] boolValue]) [self save:@{@"compact":@YES}];
}
- (void)pinPanel:(NSButton *)sender {
    self.compactPinned = sender.state == NSControlStateValueOn;
    _compact.level = _compactPinned ? NSFloatingWindowLevel : NSNormalWindowLevel;
}
- (void)showPanel {
    TXHideWorkspace();
    if (!_compact) {
        self.compact = [[TXQuickWindow alloc] initWithContentRect:NSMakeRect(0,0,444,480) styleMask:NSWindowStyleMaskTitled|NSWindowStyleMaskClosable|NSWindowStyleMaskResizable backing:NSBackingStoreBuffered defer:NO];
        _compact.title = @"TodoX 快捷面板"; _compact.minSize = NSMakeSize(398,240); _compact.releasedWhenClosed = NO; _compact.hidesOnDeactivate = NO; _compact.delegate = self;
        [_compact center];
        [_compact setFrameAutosaveName:@"TodoX Quick Panel"];
        NSView *content = _compact.contentView;
        self.search = [NSSearchField new]; _search.placeholderString = @"搜索标题、备注、来源或拼音";
        _search.target = self; _search.action = @selector(filterChanged:); _search.sendsSearchStringImmediately = YES;
        _search.stringValue = TXListFilters[@"query"] ?: @"";
        self.filter = TXCategoryPopup(self,@selector(filterChanged:));
        self.source = TXPopup(@[],self,@selector(filterChanged:));
        _source.accessibilityLabel = @"任务来源";
        [_source.widthAnchor constraintLessThanOrEqualToConstant:110].active = YES;
        NSStackView *tools = TXStack(NO,@[_search,_source,_filter,TXButton(@"新建",self,@selector(quickAction:))]);
        tools.frame = NSMakeRect(10,NSHeight(content.bounds)-40,NSWidth(content.bounds)-20,32); tools.autoresizingMask = NSViewWidthSizable|NSViewMinYMargin;
        [_search setContentHuggingPriority:1 forOrientation:NSLayoutConstraintOrientationHorizontal];
        [content addSubview:tools];
        self.compactList = [self tableIn:content frame:NSMakeRect(4,48,NSWidth(content.bounds)-8,NSHeight(content.bounds)-92)];
        NSStackView *reminder = TXReminderBanner(YES);
        reminder.frame = NSMakeRect(10,NSHeight(content.bounds)-77,NSWidth(content.bounds)-20,30);
        reminder.autoresizingMask = NSViewWidthSizable | NSViewMinYMargin;
        [content addSubview:reminder];
        self.focus = TXButton(self.focusLabel,self,@selector(focusAction:));
        NSButton *pin = [NSButton checkboxWithTitle:@"置顶" target:self action:@selector(pinPanel:)];
        pin.state = _compactPinned ? NSControlStateValueOn : NSControlStateValueOff;
        _compact.level = _compactPinned ? NSFloatingWindowLevel : NSNormalWindowLevel;
        NSStackView *actions = TXStack(NO,@[_focus,pin,TXButton(@"工作台",self,@selector(workspaceAction:)),TXButton(@"设置",self,@selector(settingsAction:))]);
        actions.frame = NSMakeRect(10,8,NSWidth(content.bounds)-20,32); actions.autoresizingMask = NSViewWidthSizable | NSViewMaxYMargin;
        [content addSubview:actions];
    }
    self.stages = TXItems(TXCall(@"stages",@{}));
    [_compact makeKeyAndOrderFront:nil]; [NSApp activateIgnoringOtherApps:YES]; [self filterChanged:nil]; [self refreshFocusClock];
}
- (void)windowWillClose:(NSNotification *)note {
    if (note.object == _compact) {
        TXRememberFilters(_search,_filter,_source); _source = nil;
        _compact = nil; _compactList = nil; _search = nil; _filter = nil; _focus = nil; _compactTasks = nil; [self refreshFocusClock];
    }
}
- (void)filterChanged:(id)sender {
    NSString *query = _search.stringValue ?: @"";
    NSArray *all = _preview || !query.length ? TXItems(TXCall(@"tasks",@{})) : @[];
    [self updateTables:all];
}
- (void)refreshFocusClock {
    [_focusClock invalidate]; _focusClock = nil;
    double left = [_settings[@"focus_end"] doubleValue] - NSDate.date.timeIntervalSince1970;
    if (left <= 0 || (!_compact.visible && !_preview.visible)) return;
    _focus.title = self.focusLabel;
    if (_preview.visible && !_previewTasks.count) _emptyPreview.stringValue = self.focusLabel;
    double delay = fmod(left,60.0);
    _focusClock = [NSTimer scheduledTimerWithTimeInterval:MAX(.2,delay) target:self selector:@selector(focusTick:) userInfo:nil repeats:NO];
}
- (void)focusTick:(NSTimer *)timer { [self refreshFocusClock]; }
- (NSArray *)sorted:(NSArray *)tasks {
    BOOL byDue = [_settings[@"sort_by_due"] boolValue];
    return [tasks sortedArrayUsingComparator:^NSComparisonResult(NSDictionary *a, NSDictionary *b) {
        for (NSString *key in @[@"ProjectFollowUp",@"Urgent"]) {
            NSComparisonResult cmp = [b[key] compare:a[key]];
            if (cmp != NSOrderedSame) return cmp;
        }
        if (byDue) {
            NSString *da = [a[@"Due"] length] ? a[@"Due"] : @"9999-12-31";
            NSString *db = [b[@"Due"] length] ? b[@"Due"] : @"9999-12-31";
            NSComparisonResult cmp = [da compare:db];
            if (cmp != NSOrderedSame) return cmp;
        }
        NSComparisonResult cmp = [b[@"CreatedAt"] compare:a[@"CreatedAt"]];
        return cmp == NSOrderedSame ? [b[@"ID"] compare:a[@"ID"]] : cmp;
    }];
}
- (void)updateTables:(NSArray *)all {
    self.categories = TXItems(TXCall(@"categories",@{}));
    if (_preview) {
        double now = NSDate.date.timeIntervalSince1970;
        NSMutableArray *rows = [NSMutableArray new];
        for (NSDictionary *t in all) if (![t[@"Archived"] boolValue] && [t[@"State"] intValue]<2 && (![t[@"ProjectFollowUp"] boolValue] || ([t[@"ReminderAt"] doubleValue]>0 && [t[@"ReminderAt"] doubleValue]<=now))) [rows addObject:t];
        self.previewTasks = [self sorted:rows];
        [_previewList reloadData]; [self layoutPreview];
    }
    if (_compact) {
        if (_search.stringValue.length) all = TXItems(TXCall(@"tasks",@{@"query":_search.stringValue}));
        TXLoadSources(_source);
        NSString *source = _source.selectedItem.representedObject;
        NSInteger filter = _filter.indexOfSelectedItem;
        NSString *today = filter == 0 ? [TXFormatter(@"yyyy-MM-dd") stringFromDate:NSDate.date] : nil;
        NSMutableArray *rows = [NSMutableArray new];
        for (NSDictionary *t in all) {
            if ((!source.length || [source isEqual:t[@"Source"]]) && TXMatchesStatusFilter(t,filter,today)) [rows addObject:t];
        }
        self.compactTasks = rows; [_compactList reloadData]; _focus.title = self.focusLabel;
    }
}
- (NSInteger)numberOfRowsInTableView:(NSTableView *)table { return (table==_compactList ? _compactTasks:_previewTasks).count; }
- (NSNumber *)nextStage:(NSDictionary *)t {
    if ([t[@"ProjectFollowUp"] boolValue] || [t[@"State"] intValue] == 2) return nil;
    NSUInteger index = 0;
    if ([t[@"State"] intValue] == 1 || [t[@"State"] intValue] == 3) {
        NSUInteger current = [_stages indexOfObjectPassingTest:^BOOL(NSDictionary *stage,NSUInteger i,BOOL *stop){ return [stage[@"ID"] isEqual:t[@"StageID"]]; }];
        if (current != NSNotFound) index = current + ([t[@"State"] intValue] == 1);
    }
    return index<_stages.count ? _stages[index][@"ID"] : nil;
}
- (NSString *)advanceLabel:(NSDictionary *)t {
    if ([t[@"State"] intValue]==2 || [t[@"Archived"] boolValue]) return @"查看";
    if ([t[@"State"] intValue]==1 && [t[@"StepCount"] intValue]>[t[@"DoneStepCount"] intValue]) return @"下一步";
    if ([self nextStage:t]) return @[@"开始",@"下一阶段",@"查看",@"恢复"][[t[@"State"] integerValue]];
    return @"完成";
}
- (NSView *)tableView:(NSTableView *)table viewForTableColumn:(NSTableColumn *)col row:(NSInteger)row {
    NSDictionary *t = (table==_compactList ? _compactTasks:_previewTasks)[row];
    NSStackView *cell = [table makeViewWithIdentifier:@"taskRow" owner:self];
    if (!cell) {
        NSButton *title = TXButton(@"",self,@selector(editRow:)); title.bordered = NO; title.alignment = NSTextAlignmentLeft; title.lineBreakMode = NSLineBreakByTruncatingTail;
        title.font = [NSFont systemFontOfSize:13 weight:NSFontWeightMedium];
        TXTaskStatusLine *status = [TXTaskStatusLine line];
        NSStackView *details = TXStack(YES,@[title,status]); details.spacing = 2;
        [title.widthAnchor constraintEqualToAnchor:details.widthAnchor].active = YES;
        [status.widthAnchor constraintEqualToAnchor:details.widthAnchor].active = YES;
        [title setContentCompressionResistancePriority:200 forOrientation:NSLayoutConstraintOrientationHorizontal];
        [details setContentHuggingPriority:1 forOrientation:NSLayoutConstraintOrientationHorizontal];
        NSButton *advance = TXButton(@"",self,@selector(advanceRow:));
        NSButton *more = TXButton(@"···",self,@selector(moreRow:)); more.toolTip = @"更多任务操作";
        cell = TXStack(NO,@[details,advance,more]); cell.identifier = @"taskRow"; cell.spacing = 3;
    }
    NSStackView *details = (NSStackView *)cell.arrangedSubviews[0];
    NSButton *title = (NSButton *)details.arrangedSubviews[0], *advance = (NSButton *)cell.arrangedSubviews[1], *more = (NSButton *)cell.arrangedSubviews[2];
    TXTaskStatusLine *line = (TXTaskStatusLine *)details.arrangedSubviews[1];
    title.tag = advance.tag = more.tag = [t[@"ID"] integerValue];
    NSDictionary *category = TXFindCategory(self.categories,t[@"CategoryID"]);
    NSString *name = [t[@"Urgent"] boolValue] ? [@"!  " stringByAppendingString:t[@"Title"]] : t[@"Title"];
    title.attributedTitle = TXCategorizedTitle(name,category,title.font,NSColor.labelColor);
    title.toolTip = category ? [NSString stringWithFormat:@"%@ · %@",t[@"Title"],category[@"Name"]] : t[@"Title"];
    title.accessibilityLabel = t[@"Title"];
    NSMutableArray *info = [NSMutableArray new];
    NSString *detail=TXTaskDetail(t,_stages);
    if (detail.length) [info addObject:detail];
    if ([t[@"Due"] length]) [info addObject:t[@"Due"]];
    if ([t[@"StepCount"] intValue]) [info addObject:[NSString stringWithFormat:@"步骤 %@/%@",t[@"DoneStepCount"],t[@"StepCount"]]];
    [line showState:[t[@"State"] integerValue] detail:[info componentsJoinedByString:@"  ·  "]];
    advance.title = [self advanceLabel:t];
    return cell;
}
- (void)editRow:(NSButton *)sender { NSNumber *tid = @(sender.tag); [self hidePreview]; TXEditTask(@{@"ID":tid}); }
- (void)advanceRow:(NSButton *)sender {
    NSDictionary *task = TXCall(@"task",@{@"id":@(sender.tag)});
    if (!task) return;
    NSString *label = [self advanceLabel:task];
    if ([label isEqual:@"查看"]) { [self editRow:sender]; return; }
    NSNumber *stage = [self nextStage:task];
    if ([label isEqual:@"下一步"]) TXCall(@"nextStep",@{@"id":task[@"ID"]});
    else TXCall(@"state",@{@"id":task[@"ID"],@"state":stage ? @1 : @2,@"stageID":stage ?: @0});
}
- (void)moreRow:(NSButton *)sender {
    NSNumber *tid = @(sender.tag);
    NSDictionary *t = TXCall(@"task",@{@"id":tid});
    if (!t) return;
    NSMenu *menu = [NSMenu new];
    action(menu,@"打开任务…",self,@selector(openMenuTask:),nil).representedObject = tid;
    if (![t[@"Archived"] boolValue]) {
        action(menu,[t[@"Urgent"] boolValue] ? @"取消加急" : @"加急",self,@selector(setUrgent:),nil).representedObject = @{@"id":tid,@"urgent":TXBool(![t[@"Urgent"] boolValue])};
        if (TXItems(t[@"Steps"]).count) {
            NSMenu *steps = [NSMenu new];
            for (NSDictionary *step in TXItems(t[@"Steps"])) {
                NSMenuItem *item = action(steps,step[@"Title"],self,@selector(tickStep:),nil);
                item.state = [step[@"Done"] boolValue] ? NSControlStateValueOn : NSControlStateValueOff;
                item.representedObject = @{@"id":tid,@"position":step[@"Position"],@"done":TXBool(![step[@"Done"] boolValue])};
            }
            [menu addItemWithTitle:@"查看步骤" action:NULL keyEquivalent:@""].submenu = steps;
        }
        for (NSArray *pair in @[@[@"完成",@2],@[@"搁置",@3],@[@"移至待开始",@0]]) {
            if (![pair[1] isEqual:t[@"State"]]) action(menu,pair[0],self,@selector(setTaskState:),nil).representedObject = @{@"id":tid,@"state":pair[1]};
        }
        for (NSDictionary *stage in _stages) action(menu,stage[@"Name"],self,@selector(setTaskState:),nil).representedObject = @{@"id":tid,@"state":@1,@"stageID":stage[@"ID"]};
        if ([t[@"State"] intValue]<2) action(menu,@"稍后提醒",self,@selector(snoozeTask:),nil).representedObject = tid;
    }
    [menu addItem:NSMenuItem.separatorItem];
    action(menu,[t[@"Archived"] boolValue] ? @"恢复归档" : @"归档",self,@selector(setArchived:),nil).representedObject = @{@"id":tid,@"archived":TXBool(![t[@"Archived"] boolValue])};
    action(menu,@"删除…",self,@selector(deleteTask:),nil).representedObject = tid;
    self.menuOpen = YES;
    [menu popUpMenuPositioningItem:nil atLocation:NSMakePoint(0,0) inView:sender];
    self.menuOpen = NO; TXBallExited();
}
- (void)openMenuTask:(NSMenuItem *)sender { NSNumber *tid = sender.representedObject; [self hidePreview]; TXEditTask(@{@"ID":tid}); }
- (void)setUrgent:(NSMenuItem *)sender { TXCall(@"urgent",sender.representedObject); }
- (void)setArchived:(NSMenuItem *)sender { TXCall(@"archive",sender.representedObject); }
- (void)tickStep:(NSMenuItem *)sender { TXCall(@"step",sender.representedObject); }
- (void)deleteTask:(NSMenuItem *)sender {
    NSNumber *ident = sender.representedObject;
    NSAlert *ask = [NSAlert new];
    ask.messageText = @"删除此任务？"; ask.informativeText = @"可以在工作台的回收站恢复任务、步骤和附件。";
    [ask addButtonWithTitle:@"取消"]; [ask addButtonWithTitle:@"删除"];
    if ([ask runModal] == NSAlertSecondButtonReturn) TXCall(@"delete",@{@"id":ident});
}
- (void)setTaskState:(NSMenuItem *)sender { TXCall(@"state",sender.representedObject); }
- (void)snooze:(NSNumber *)tid {
    if (!tid) return;
    long long at = (long long)NSDate.date.timeIntervalSince1970 + 60*(NSInteger)bounded([_settings[@"snooze_minutes"] intValue],10,180);
    NSNumber *occurrence = [_latestID isEqual:tid] ? _latestOccurrence : @0;
    if (TXCall(@"reminder",@{@"id":tid,@"at":@(at-at%60),@"occurrence":occurrence ?: @0})) {
        if ([_latestID isEqual:tid]) [self dismissReminder:nil];
    }
}
- (void)snoozeTask:(NSMenuItem *)sender { [self snooze:sender.representedObject]; }
- (void)snoozeLatest:(id)sender { [self snooze:_latestID]; }
- (void)reminderAction:(id)sender { if (_latestID) TXEditTask(@{@"ID":_latestID}); }
- (void)setReminderText:(NSString *)text on:(NSStackView *)row {
    NSTextField *label = (NSTextField *)row.arrangedSubviews.firstObject;
    label.stringValue = text; label.toolTip = text;
    row.hidden = !text.length;
}
- (void)updateReminderBanner {
    NSString *text = _latestID ? [@"提醒 · " stringByAppendingString:_latestTitle] : @"";
    [self setReminderText:text on:_workspaceReminder];
    [self setReminderText:text on:_compactReminder];
    NSRect content = _compact.contentView.bounds;
    _compactList.enclosingScrollView.frame = NSMakeRect(4,48,NSWidth(content)-8,NSHeight(content)-92-(_latestID ? 36 : 0));
    _status.button.toolTip = _latestID ? text : @"TodoX";
}
- (void)dismissReminder:(id)sender {
    self.latestID = nil; self.latestOccurrence = nil; self.latestTitle = nil; self.reminderGeneration++;
    if (NSBundle.mainBundle.bundleIdentifier.length) {
        UNUserNotificationCenter *center = UNUserNotificationCenter.currentNotificationCenter;
        [center removePendingNotificationRequestsWithIdentifiers:@[@"TodoX.reminder"]];
        [center removeDeliveredNotificationsWithIdentifiers:@[@"TodoX.reminder"]];
    }
    [self updateReminderBanner];
}
- (NSDate *)quietUntil:(NSDate *)now {
    NSString *start = _settings[@"quiet_start"], *end = _settings[@"quiet_end"];
    if (start.length!=5 || end.length!=5 || [start isEqual:end]) return nil;
    NSCalendar *calendar = NSCalendar.currentCalendar;
    NSDateComponents *clock = [calendar components:NSCalendarUnitHour|NSCalendarUnitMinute fromDate:now];
    NSString *current = [NSString stringWithFormat:@"%02ld:%02ld",(long)clock.hour,(long)clock.minute];
    BOOL afterStart = [current compare:start] != NSOrderedAscending;
    BOOL beforeEnd = [current compare:end] == NSOrderedAscending;
    if ([start compare:end] == NSOrderedAscending ? !(afterStart && beforeEnd) : !(afterStart || beforeEnd)) return nil;
    return [calendar nextDateAfterDate:now matchingHour:[[end substringToIndex:2] integerValue] minute:[[end substringFromIndex:3] integerValue] second:0 options:NSCalendarMatchNextTime];
}
- (void)notify:(NSString *)title body:(NSString *)body task:(NSNumber *)tid {
    if (!NSBundle.mainBundle.bundleIdentifier.length) { NSBeep(); return; }
    UNUserNotificationCenter *center = UNUserNotificationCenter.currentNotificationCenter;
    NSUInteger generation = _reminderGeneration;
    [center requestAuthorizationWithOptions:UNAuthorizationOptionAlert|UNAuthorizationOptionSound completionHandler:^(BOOL granted,NSError *error) {
        if (!granted) return;
        UNMutableNotificationContent *content = [UNMutableNotificationContent new];
        content.title = title; content.body = body; content.sound = UNNotificationSound.defaultSound;
        if (tid) content.userInfo = @{@"id":tid};
        dispatch_async(dispatch_get_main_queue(), ^{
            if (tid && (generation != self.reminderGeneration || ![tid isEqual:self.latestID])) return;
            [center addNotificationRequest:[UNNotificationRequest requestWithIdentifier:tid ? @"TodoX.reminder" : @"TodoX.focus" content:content trigger:nil] withCompletionHandler:nil];
        });
    }];
}
- (void)userNotificationCenter:(UNUserNotificationCenter *)center willPresentNotification:(UNNotification *)note withCompletionHandler:(void (^)(UNNotificationPresentationOptions))complete { complete(UNNotificationPresentationOptionBanner|UNNotificationPresentationOptionSound); }
- (void)userNotificationCenter:(UNUserNotificationCenter *)center didReceiveNotificationResponse:(UNNotificationResponse *)response withCompletionHandler:(void (^)(void))complete {
    NSNumber *tid = response.notification.request.content.userInfo[@"id"];
    dispatch_async(dispatch_get_main_queue(), ^{
        if (tid && [TXCall(@"nextReminder",@{@"id":tid})[@"ID"] isEqual:tid] && !NSApp.modalWindow) TXEditTask(@{@"ID":tid});
        else if (!NSApp.modalWindow) [self workspaceAction:nil];
        complete();
    });
}
- (NSString *)bindShortcuts:(NSDictionary *)settings {
    if (_quickKey) UnregisterEventHotKey(_quickKey);
    if (_captureKey) UnregisterEventHotKey(_captureKey);
    NSString *quick=settings[@"hotkey"], *capture=settings[@"capture_hotkey"];
    _quickKey=bindKey(quick,1);
    _captureKey=bindKey(capture,2);
    if (quick.length && !_quickKey) return quick;
    if (capture.length && !_captureKey) return capture;
    return nil;
}
- (void)reload {
    if (_refreshing) return;
    self.refreshing = YES;
    NSDictionary *old = _settings; self.settings = TXCall(@"settings",@{}) ?: old;
    if (!_settings) { self.refreshing = NO; return; }
    if (![old[@"hotkey"] isEqual:_settings[@"hotkey"]] || ![old[@"capture_hotkey"] isEqual:_settings[@"capture_hotkey"]]) {
        if ([self bindShortcuts:_settings])
            dispatch_async(dispatch_get_main_queue(),^{TXWarn(@"全局快捷键无效或已被占用。请在 TodoX 设置中更换组合键。");});
    }
    if (![old isEqual:_settings]) {
        NSString *theme = _settings[@"theme"];
        NSApp.appearance = [theme isEqual:@"dark"] ? [NSAppearance appearanceNamed:NSAppearanceNameDarkAqua] : [theme isEqual:@"light"] ? [NSAppearance appearanceNamed:NSAppearanceNameAqua] : nil;
        _face.settings = _settings;
        _ball.alphaValue = bounded([_settings[@"ball_opacity"] doubleValue],1,100)/100;
        if (![_settings[@"ball_auto_hide"] boolValue]) [self expand];
        if ([_settings[@"show_ball"] boolValue]) { [_ball orderFrontRegardless]; [self retractLater]; }
        else { [self hidePreview]; [_ball orderOut:nil]; }
    }
    if (_compact || _preview || !_stages || ![old isEqual:_settings]) self.stages = TXItems(TXCall(@"stages",@{}));
    if (_compact || _preview) [self filterChanged:nil];
    [self refreshFocusClock];
    NSDate *now = NSDate.date; double unixTime = now.timeIntervalSince1970;
    double next = [[NSCalendar.currentCalendar dateByAddingUnit:NSCalendarUnitDay value:1 toDate:[NSCalendar.currentCalendar startOfDayForDate:now] options:0] timeIntervalSince1970];
    NSDate *quiet = [self quietUntil:now];
    double focusEnd = [_settings[@"focus_end"] doubleValue];
    if (focusEnd>0 && focusEnd<=unixTime) {
        if (TXCall(@"saveSettings",@{@"settings":@{@"focus_end":@0}})) {
            if (!quiet) [self notify:@"TodoX 专注" body:@"本次专注时间已到。" task:nil];
        } else next = MIN(next,unixTime+30);
    } else if (focusEnd>unixTime) {
        next = MIN(next,focusEnd);
    }
    if (_latestID) {
        NSDictionary *latest = TXCall(@"nextReminder",@{@"id":_latestID,@"at":_latestOccurrence ?: @0});
        if ([latest[@"ID"] isEqual:_latestID] && [latest[@"ReminderAt"] doubleValue]<=unixTime)
            self.latestTitle = latest[@"Title"];
        else [self dismissReminder:nil];
    }
    NSDictionary *t = TXCall(@"nextReminder",@{});
    if ([t[@"ID"] longLongValue]) {
        double at = MAX(MAX([t[@"ReminderAt"] doubleValue],quiet.timeIntervalSince1970),_nextReminder);
        if (at > unixTime) next = MIN(next,at);
        else {
            self.nextReminder = unixTime+30;
            if (TXCall(@"notified",@{@"id":t[@"ID"],@"at":t[@"ReminderAt"]})) {
                self.latestID = t[@"ID"]; self.latestOccurrence = t[@"ReminderAt"]; self.latestTitle = t[@"Title"];
                [self notify:[t[@"ProjectFollowUp"] boolValue] ? @"TodoX 跟进提醒" : @"TodoX 待办提醒" body:_latestTitle task:_latestID];
                TXPlayBallReaction(3);
            }
            next = MIN(next,_nextReminder);
        }
    }
    [self updateReminderBanner];
    [_alarm invalidate];
    self.alarm = [NSTimer scheduledTimerWithTimeInterval:MAX(0.2,next-unixTime) target:self selector:@selector(timerFired:) userInfo:nil repeats:NO];
    self.refreshing = NO;
}
- (void)timerFired:(NSTimer *)timer { [self reload]; }
@end

void TXRun(void) {
    @autoreleasepool {
        [NSApplication sharedApplication]; [NSApp setActivationPolicy:NSApplicationActivationPolicyRegular];
        shell = [TXShell new]; NSApp.delegate = shell;
        [NSApp run];
        [shell cleanup]; NSApp.delegate = nil; shell = nil;
    }
}
void TXActivateExisting(const char *dir) {
    @autoreleasepool {
        NSString *path = [NSString stringWithUTF8String:dir];
        if (path) [NSDistributedNotificationCenter.defaultCenter postNotificationName:activationName object:path userInfo:nil deliverImmediately:YES];
    }
}
void TXShellReload(void) { [shell reload]; }
void TXShowQuick(void) {
    [shell hidePreview]; [shell showPanel];
    if (![shell.settings[@"compact"] boolValue]) [shell save:@{@"compact":@YES}];
}
void TXTogglePanel(void) {
    BOOL wasVisible = shell.compact.visible;
    [shell togglePanel];
    if (wasVisible || !shell.compact.visible) return;
    NSRect screen = shell.ball.screen.visibleFrame, ball = shell.ball.frame, panel = shell.compact.frame;
    CGFloat x = NSMaxX(ball)+4;
    if (x+NSWidth(panel)>NSMaxX(screen)) x = NSMinX(ball)-NSWidth(panel)-4;
    [shell.compact setFrameOrigin:NSMakePoint(bounded(x,NSMinX(screen),NSMaxX(screen)-NSWidth(panel)),
        bounded(NSMaxY(ball)-NSHeight(panel),NSMinY(screen),NSMaxY(screen)-NSHeight(panel)))];
}
NSMenu *TXShellMenu(void) { return shell.menu; }
void TXPlayBallReaction(int reaction) {
    if (!shell.ball.visible || ![shell.settings[@"show_ball"] boolValue]) return;
    [shell.face playReaction:reaction];
    if ([shell.face reactionRemaining] > 0) {
        [shell expand];
        [shell retractLater];
    }
}
void TXBallEntered(void) {
    [shell expand];
    [NSObject cancelPreviousPerformRequestsWithTarget:shell selector:@selector(showPreview) object:nil];
    [shell performSelector:@selector(showPreview) withObject:nil afterDelay:.25];
}
void TXBallExited(void) {
    [NSObject cancelPreviousPerformRequestsWithTarget:shell selector:@selector(leftPreview) object:nil];
    [shell performSelector:@selector(leftPreview) withObject:nil afterDelay:.55];
}
void TXBallDragged(void) { [shell expand]; [shell hidePreview]; }
void TXBallReleased(void) { [shell placeBall:shell.ball.frame.origin persist:YES]; [shell retractLater]; }
