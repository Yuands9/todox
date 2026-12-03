//go:build darwin && todox_ui_test

// Compiled only by scripts/test-macos-ui.sh. Actions go through the production
// AppKit controls, Go bridge and SQLite store on the application's main thread.
#import "shell_ui_darwin.h"

static void requireUI(BOOL ok, const char *message) {
    if (!ok) { fprintf(stderr, "TodoX UI test: %s\n", message); exit(1); }
}
static NSWindow *visibleWindow(NSString *title) {
    for (NSWindow *w in NSApp.windows) if (w.visible && [w.title isEqual:title]) return w;
    return nil;
}
static NSButton *buttonNamed(NSView *view, NSString *title) {
    if ([view isKindOfClass:NSButton.class] && [((NSButton *)view).title isEqual:title]) return (NSButton *)view;
    for (NSView *child in view.subviews) {
        NSButton *found = buttonNamed(child,title);
        if (found) return found;
    }
    return nil;
}
static void click(NSView *view, NSString *title) {
    NSButton *button = buttonNamed(view,title);
    requireUI(button.enabled && [NSApp sendAction:button.action to:button.target from:button], title.UTF8String);
}
static NSTextView *textArea(NSView *view, NSString *label) {
    if ([view isKindOfClass:NSTextView.class] && [view.accessibilityLabel isEqual:label]) return (NSTextView *)view;
    for (NSView *child in view.subviews) {
        NSTextView *found = textArea(child,label);
        if (found) return found;
    }
    return nil;
}
static void checkUnsavedText(NSString *tab, NSString *field) {
    TXEditTask(@{@"section":tab});
    NSWindow *editor = visibleWindow(@"新建任务");
    NSTextView *text = textArea(editor.contentView,field);
    requireUI(text != nil,"editor text area missing");
    [text insertText:@"待处理的原始文字" replacementRange:NSMakeRange(0,0)];
    NSTimer *keepEditing = [NSTimer timerWithTimeInterval:.02 repeats:YES block:^(NSTimer *timer) {
        if (NSApp.modalWindow) [NSApp stopModalWithCode:NSAlertFirstButtonReturn];
    }];
    [NSRunLoop.mainRunLoop addTimer:keepEditing forMode:NSModalPanelRunLoopMode];
    BOOL closed = TXCloseTaskEditor();
    [keepEditing invalidate];
    requireUI(!closed && editor.visible,"draft text silently discarded on close");
    text.string = @"";
    requireUI(TXCloseTaskEditor(),"empty draft could not be closed");
}
@protocol TXTestSettings
@property (readonly) NSPopUpButton *profileList;
@property (readonly) NSTextField *profileName;
@property (readonly) NSTabView *tabs;
- (void)removeProfile:(NSDictionary *)profile;
@end
static void checkDefaultShortcuts(void) {
    NSDictionary *patch=@{@"hotkey":@"Ctrl+Shift+F8",@"capture_hotkey":@"Ctrl+Shift+F9"};
    requireUI([TXCall(@"saveSettings",@{@"settings":patch}) boolValue],"failed to seed custom shortcuts");
    TXShowSettings();
    NSWindow *window=visibleWindow(@"TodoX 设置");
    id<TXTestSettings> form=(id)window.delegate;
    [form.tabs selectTabViewItemWithIdentifier:@"快捷键"];
    click(window.contentView,@"恢复默认快捷键");
    NSDictionary *saved=TXCall(@"settings",@{}), *defaults=TXCall(@"shortcutDefaults",@{});
    requireUI(window.visible && [saved[@"hotkey"] isEqual:defaults[@"hotkey"]] &&
        [saved[@"capture_hotkey"] isEqual:defaults[@"capture_hotkey"]],"restoring shortcuts did not save both defaults");
    [window close];
}
static void checkModelSettings(void) {
    NSMutableArray *profiles=[NSMutableArray new];
    for (NSString *name in @[@"a",@"b",@"c"]) {
        [profiles addObject:@{@"id":name,@"provider":@"codex-cli",@"name":name}];
    }
    requireUI([TXCall(@"saveSettings",@{@"settings":@{@"ai_profiles":profiles,@"active_ai_profile":@"c"}}) boolValue],"failed to seed model settings");
    TXShowSettings();
    NSWindow *window=visibleWindow(@"TodoX 设置");
    id<TXTestSettings> form=(id)window.delegate;
    [form removeProfile:form.profileList.itemArray[1].representedObject];
    NSDictionary *saved=TXCall(@"settings",@{});
    requireUI(!window.visible && [saved[@"ai_profiles"] count]==2 && [saved[@"active_ai_profile"] isEqual:@"c"],"deleting an inactive model changed the active model");

    TXShowSettings(); window=visibleWindow(@"TodoX 设置"); form=(id)window.delegate;
    NSButton *sort=buttonNamed(window.contentView,@"按交付时间排序");
    sort.state=NSControlStateValueOn;
    [form.tabs selectTabViewItemWithIdentifier:@"AI"];
    form.profileName.stringValue=@"renamed";
    click(window.contentView,@"保存并启用");
    saved=TXCall(@"settings",@{});
    requireUI(!window.visible && [saved[@"sort_by_due"] boolValue] && [saved[@"ai_profiles"][1][@"name"] isEqual:@"renamed"],"saving settings discarded edits in another tab");
    TXCall(@"saveSettings",@{@"settings":@{@"sort_by_due":@NO}});
}

static NSTableView *taskTable(NSView *view) {
    if ([view isKindOfClass:NSTableView.class] && [(NSTableView *)view tableColumnWithIdentifier:@"Status"]) return (NSTableView *)view;
    for (NSView *child in view.subviews) {
        NSTableView *found=taskTable(child); if (found) return found;
    }
    return nil;
}
static NSTextField *projectNameField(NSView *view) {
    if ([view isKindOfClass:NSTextField.class] && [view.accessibilityLabel isEqual:@"项目名称"]) return (NSTextField *)view;
    for (NSView *child in view.subviews) {
        NSTextField *found=projectNameField(child); if (found) return found;
    }
    return nil;
}
static void checkBadge(NSInteger state) {
    TXRefreshWorkspace();
    NSTableView *table=taskTable(visibleWindow(@"TodoX · 工作台").contentView);
    requireUI(table.numberOfRows == 1,"missing task in workspace");
    TXTaskStatusLine *line=[table viewAtColumn:[table columnWithIdentifier:@"Status"] row:0 makeIfNecessary:YES];
    requireUI([line isKindOfClass:TXTaskStatusLine.class],"missing task state badge");
    NSTextField *badge=(NSTextField *)line.arrangedSubviews.firstObject;
    requireUI([badge.stringValue isEqual:TXStates()[state]] && [badge.accessibilityValue isEqual:badge.stringValue],"incorrect task state badge");
}
static void checkTaskFeedback(void) {
    TXCall(@"saveSettings",@{@"settings":@{@"show_ball":@YES,@"ball_animations":@YES}});
    TXShellReload();
    TXBallView *face=nil;
    for (NSWindow *window in NSApp.windows) {
        for (NSView *child in window.contentView.subviews) if (child.class == TXBallView.class) face=(TXBallView *)child;
    }
    requireUI(face.window.visible,"missing desktop ball");
    BOOL motion=!NSWorkspace.sharedWorkspace.accessibilityDisplayShouldReduceMotion;
    void (^expectReaction)(int)=^(int expected) {
        if (motion) requireUI([[face valueForKey:@"reaction"] intValue]==expected && face.reactionRemaining>0,"incorrect desktop ball reaction");
        else requireUI(face.reactionRemaining==0,"Reduce Motion ignored");
    };
    NSMenuItem *newProject=[TXShellMenu() itemWithTitle:@"新建项目…"];
    requireUI(newProject!=nil,"missing new project action in floating menu");
    NSTimer *submit=[NSTimer timerWithTimeInterval:.02 repeats:YES block:^(NSTimer *timer) {
        NSTextField *field=projectNameField(NSApp.modalWindow.contentView);
        if (field) { field.stringValue=@"UI 项目"; [NSApp stopModalWithCode:NSAlertFirstButtonReturn]; }
    }];
    [NSRunLoop.mainRunLoop addTimer:submit forMode:NSModalPanelRunLoopMode];
    [NSApp sendAction:newProject.action to:newProject.target from:newProject];
    [submit invalidate];
    requireUI([TXCall(@"projects",@{}) count]==1,"floating menu did not create project");
    expectReaction(5);
    TXHideWorkspace();
    NSNumber *tid=TXCall(@"saveTask",@{@"task":@{@"Title":@"UI 动作",@"Steps":@[@{@"Title":@"确认"}]}});
    TXShowWorkspace(); checkBadge(0);
    TXCall(@"state",@{@"id":tid,@"state":@1}); expectReaction(5); checkBadge(1);
    TXCall(@"nextStep",@{@"id":tid}); expectReaction(6);
    TXCall(@"state",@{@"id":tid,@"state":@3}); expectReaction(7); checkBadge(3);
    TXCall(@"state",@{@"id":tid,@"state":@2}); expectReaction(2); checkBadge(2);
    TXCall(@"saveSettings",@{@"settings":@{@"ball_animations":@NO}}); TXShellReload();
    TXCall(@"state",@{@"id":tid,@"state":@1});
    requireUI(face.reactionRemaining==0,"disabled animations played");
    TXCall(@"saveSettings",@{@"settings":@{@"ball_animations":@YES,@"show_ball":@NO}}); TXShellReload();
    TXCall(@"state",@{@"id":tid,@"state":@3});
    requireUI(!face.window.visible && face.reactionRemaining==0,"hidden ball animated or reappeared");
    TXCall(@"delete",@{@"id":tid}); TXHideWorkspace();
}
static void checkReminder(void) {
    long long now = (long long)NSDate.date.timeIntervalSince1970;
    NSNumber *tid = TXCall(@"saveTask",@{@"task":@{@"Title":@"提醒测试",@"ReminderAt":@(now-5)}});
    requireUI(tid.longLongValue > 0,"reminder fixture missing");
    TXShowWorkspace(); TXShellReload();
    NSWindow *workspace = visibleWindow(@"TodoX · 工作台");
    click(workspace.contentView,@"查看提醒");
    requireUI(visibleWindow(@"编辑任务") != nil && TXCloseTaskEditor(),"reminder did not open task editor");
    click(workspace.contentView,@"快捷面板");
    NSWindow *quick = visibleWindow(@"TodoX 快捷面板");
    NSButton *snooze = buttonNamed(quick.contentView,@"稍后提醒");
    requireUI(snooze && !snooze.hiddenOrHasHiddenAncestor,"reminder missing from quick panel");
    click(quick.contentView,@"稍后提醒");
    requireUI([TXCall(@"task",@{@"id":tid})[@"ReminderAt"] longLongValue] > now && snooze.hiddenOrHasHiddenAncestor,"snooze did not clear and reschedule reminder");
    click(quick.contentView,@"工作台");
    TXCall(@"delete",@{@"id":tid});
}
static void cycle(unsigned index) {
    @autoreleasepool {
        TXShowWorkspace();
        requireUI(visibleWindow(@"TodoX · 工作台") != nil, "workspace is hidden");
        NSString *title = [NSString stringWithFormat:@"ui-smoke-%u",index];
        TXEditTask(@{@"Title":title});
        NSWindow *edit = visibleWindow(@"新建任务");
        NSButton *urgent = buttonNamed(edit.contentView,@"加急");
        requireUI(urgent != nil,"priority checkbox missing");
        urgent.state = NSControlStateValueOn;
        click(edit.contentView,@"保存任务");
        requireUI(!edit.visible, "task save left editor open");
        TXShowSettings();
        NSWindow *settings = visibleWindow(@"TodoX 设置");
        NSButton *sort = buttonNamed(settings.contentView,@"按交付时间排序");
        requireUI(sort != nil,"sort checkbox missing"); sort.state = NSControlStateValueOn;
        if (index == 1) {
            requireUI([TXCall(@"saveSettings",@{@"settings":@{@"show_ball":@YES}}) boolValue],"menu change failed");
        }
        click(settings.contentView,@"保存设置");
        requireUI(!settings.visible, "settings save left window open");
        if (index == 1) {
            requireUI([TXCall(@"settings",@{})[@"show_ball"] boolValue],"settings reverted a newer menu change");
            TXCall(@"saveSettings",@{@"settings":@{@"show_ball":@NO}});
        }
        TXHideWorkspace();
    }
    // Give AppKit a fresh event-loop turn to release closed windows.
    dispatch_after(dispatch_time(DISPATCH_TIME_NOW, NSEC_PER_MSEC*100),dispatch_get_main_queue(),^{
        if (index < 20) { cycle(index+1); return; }
        NSUInteger count = 0;
        for (NSWindow *w in NSApp.windows) {
            if ([@[@"TodoX · 工作台",@"TodoX 设置",@"新建任务"] containsObject:w.title]) count++;
        }
        fprintf(stderr,"Closed workspace/editor/settings windows still registered: %lu\n",(unsigned long)count);
        requireUI(count <= 3,"closed native windows accumulated");
        [NSApp terminate:nil];
    });
}

@interface TXSmokeRunner : NSObject @end
@implementation TXSmokeRunner
+ (void)load {
    const char *dir = getenv("TODOX_UI_TEST_DIR");
    if (!dir || !*dir) return;
    NSString *expected = [[NSString stringWithUTF8String:dir] stringByResolvingSymlinksInPath];
    [NSNotificationCenter.defaultCenter addObserverForName:NSApplicationDidFinishLaunchingNotification object:nil queue:nil usingBlock:^(NSNotification *note) {
        dispatch_async(dispatch_get_main_queue(),^{
            requireUI([[TXCall(@"dataDir",@{}) stringByResolvingSymlinksInPath] isEqual:expected],"unexpected database directory");
            requireUI([TXCall(@"tasks",@{}) count] == 0,"expected an empty temporary database");
            requireUI(TXHotkeyError(@"Ctrl+Alt+T",@"Option+Control+t") != nil,"equivalent hotkeys passed validation");
            requireUI(TXHotkeyError(@"Command+Bogus",@"") != nil,"invalid hotkey passed validation");
            requireUI(TXHotkeyError(@"Cmd + T",@"") == nil,"valid hotkey rejected");
            checkUnsavedText(@"AI 整理",@"待整理内容");
            checkUnsavedText(@"详情",@"任务备注");
            checkReminder();
            checkDefaultShortcuts();
            checkModelSettings();
            checkTaskFeedback();
            cycle(1);
        });
    }];
}
@end
