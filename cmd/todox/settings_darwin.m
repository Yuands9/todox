#import "shell_ui_darwin.h"
#import <UniformTypeIdentifiers/UniformTypeIdentifiers.h>
#import <ServiceManagement/ServiceManagement.h>

extern BOOL TXCloseTaskEditor(void);
extern BOOL TXWriteSecret(NSDictionary *,NSString *,NSString *);
extern NSString *TXReadSecret(NSDictionary *,NSString *);

static NSString *const settingsOrderPasteboard = @"org.todox.settings-order";

@interface TXSettingsPageDocument : NSView
@end

@implementation TXSettingsPageDocument
- (BOOL)isFlipped { return YES; }
@end

@interface TXSettingsCardView : NSView
@end

@implementation TXSettingsCardView
- (void)drawRect:(NSRect)dirtyRect {
    NSBezierPath *shape=[NSBezierPath bezierPathWithRoundedRect:NSInsetRect(self.bounds,.5,.5) xRadius:12 yRadius:12];
    [NSColor.controlBackgroundColor setFill];
    [shape fill];
    [NSColor.separatorColor setStroke];
    [shape stroke];
}
@end

@interface TXSettingsOrderTable : NSTableView
@property(nonatomic,copy) BOOL (^moveRow)(NSTableView *,NSInteger,NSInteger);
@end

@implementation TXSettingsOrderTable
- (void)keyDown:(NSEvent *)event {
    NSString *characters=event.charactersIgnoringModifiers;
    NSEventModifierFlags shortcutModifiers=NSEventModifierFlagShift|NSEventModifierFlagControl|NSEventModifierFlagOption|NSEventModifierFlagCommand;
    if (self.selectedRow >= 0 && self.moveRow && characters.length == 1 && !(event.modifierFlags & shortcutModifiers)) {
        unichar key=[characters characterAtIndex:0];
        if (key == NSUpArrowFunctionKey || key == NSDownArrowFunctionKey) {
            NSInteger row=self.selectedRow, before=key == NSUpArrowFunctionKey ? row-1 : row+2;
            if (before >= 0 && before <= self.numberOfRows) self.moveRow(self,row,before);
            return;
        }
    }
    [super keyDown:event];
}
@end

// The settings sample follows the pointer without activating the desktop panel.
@interface TXAppearanceSample : TXBallView
@end
@implementation TXAppearanceSample
- (void)mouseEntered:(NSEvent *)event { self.trackingPreview=YES; self.needsDisplay=YES; }
- (void)mouseExited:(NSEvent *)event { self.trackingPreview=NO; self.needsDisplay=YES; }
- (void)mouseDown:(NSEvent *)event {}
- (void)mouseDragged:(NSEvent *)event {}
- (void)mouseUp:(NSEvent *)event { [self playReaction:1]; }
- (void)rightMouseDown:(NSEvent *)event {}
@end

@interface TXSettings : NSObject <NSWindowDelegate,NSTableViewDataSource,NSTableViewDelegate>
@property NSWindow *window;
@property NSTabView *tabs;
@property NSMutableDictionary<NSString *, NSControl *> *controls;
@property NSTableView *stageTable, *categoryTable;
@property NSArray<NSDictionary *> *stages, *categories;
@property TXAppearanceSample *sample;
@property NSDictionary *initialValues, *initialProfile;
@property NSString *profileID, *activeProfileID;
@property NSTextField *usage;
@property NSTextField *syncPathLabel, *syncStatus;
@property NSString *syncFolder;
@property NSButton *syncNow;
@property NSArray<NSDictionary *> *profiles;
@property NSDictionary *editingProfile;
@property NSPopUpButton *profileList, *preset, *protocol, *auth;
@property NSTextField *profileName,*endpoint,*model,*cli,*apiKey,*headers;
@property NSButton *direct;
@property BOOL busy;
@property BOOL restoring;
@property NSButton *startup;
@property NSTextField *startupStatus;
@property(nonatomic,weak) NSWindow *returnWindow;
- (BOOL)moveSettingsRow:(NSInteger)from inTable:(NSTableView *)table before:(NSInteger)before;
@end

static TXSettings *preferences;
BOOL TXRestoreInProgress(void) { return preferences.restoring; }
static NSArray *aiPresets(void) {
    return @[@[@"自定义 API",@"custom",@"",@"chat/completions"],
             @[@"Claude",@"anthropic",@"https://api.anthropic.com/v1",@"messages"],
             @[@"OpenAI",@"openai",@"https://api.openai.com/v1",@"responses"],
             @[@"Gemini",@"gemini",@"https://generativelanguage.googleapis.com/v1beta/openai",@"chat/completions"],
             @[@"DeepSeek",@"deepseek",@"https://api.deepseek.com/v1",@"chat/completions"],
             @[@"Kimi",@"kimi",@"https://api.moonshot.cn/v1",@"chat/completions"],
             @[@"通义千问",@"qwen",@"https://dashscope.aliyuncs.com/compatible-mode/v1",@"chat/completions"],
             @[@"智谱",@"zhipu",@"https://open.bigmodel.cn/api/paas/v4",@"chat/completions"],
             @[@"MiniMax",@"minimax",@"https://api.minimax.io/v1",@"chat/completions"],
             @[@"Ollama",@"ollama",@"http://127.0.0.1:11434/v1",@"chat/completions"],
             @[@"Claude Code CLI",@"claude-code-cli"],@[@"Codex CLI",@"codex-cli"],@[@"OpenCode CLI",@"opencode-cli"],
             @[@"Cursor CLI",@"cursor-cli"],@[@"CodeBuddy CLI",@"codebuddy-cli"],@[@"Qoder CLI",@"qoder-cli"],
             @[@"Grok CLI",@"grok-cli"],@[@"Pi Coding Agent",@"pi-cli"]];
}

@implementation TXSettings
- (NSStackView *)page:(NSString *)name action:(NSButton *)action {
    NSTabViewItem *tab = [[NSTabViewItem alloc] initWithIdentifier:name];
    tab.label=name; tab.view=[NSView new]; [self.tabs addTabViewItem:tab];
    NSScrollView *scroll=[NSScrollView new]; scroll.hasVerticalScroller=YES; scroll.drawsBackground=NO;
    TXFill(tab.view,scroll,2);
    NSView *document=[TXSettingsPageDocument new];
    scroll.documentView=document; document.translatesAutoresizingMaskIntoConstraints=NO;
    [NSLayoutConstraint activateConstraints:@[
        [document.leadingAnchor constraintEqualToAnchor:scroll.contentView.leadingAnchor],
        [document.topAnchor constraintEqualToAnchor:scroll.contentView.topAnchor],
        [document.widthAnchor constraintEqualToAnchor:scroll.contentView.widthAnchor]
    ]];
    NSStackView *stack=TXStack(YES,@[]); stack.spacing=10;
    TXFill(document,stack,16);
    NSTextField *title=TXLabel(name); title.font=[NSFont boldSystemFontOfSize:20];
    if (action) {
        TXWide(stack,TXStack(NO,@[title,[NSView new],action]));
    } else {
        [stack addArrangedSubview:title];
    }
    return stack;
}
- (NSStackView *)editablePage:(NSString *)name {
    return [self page:name action:TXIconButton(@"保存设置",@"checkmark",self,@selector(saveGeneral:))];
}
- (NSStackView *)section:(NSString *)title in:(NSStackView *)page {
    NSView *card=[TXSettingsCardView new];
    TXWide(page,card);
    NSStackView *body=TXStack(YES,@[]); body.spacing=8;
    TXFill(card,body,12);
    if (title.length) {
        NSTextField *heading=TXLabel(title); heading.font=[NSFont boldSystemFontOfSize:14];
        [body addArrangedSubview:heading];
    }
    return body;
}
- (void)row:(NSView *)field label:(NSString *)name body:(NSStackView *)body {
    NSTextField *label=TXLabel(name); [label.widthAnchor constraintEqualToConstant:120].active=YES;
    NSStackView *row=TXStack(NO,@[label,field]); TXWide(body,row);
}
- (void)choices:(NSArray *)choices names:(NSArray *)names key:(NSString *)key label:(NSString *)name in:(NSStackView *)stack value:(id)value {
    NSPopUpButton *pop=TXPopup(@[],nil,NULL);
    for (NSUInteger i=0;i<choices.count;i++) TXItem(pop,names[i],choices[i]);
    TXSelect(pop,value); self.controls[key]=pop;
    [self row:pop label:name body:stack];
}
- (void)toggle:(NSString *)key label:(NSString *)name in:(NSStackView *)stack value:(id)value {
    NSButton *b=[NSButton checkboxWithTitle:name target:nil action:NULL];
    b.state=[value boolValue]; self.controls[key]=b; [stack addArrangedSubview:b];
}
- (void)field:(NSString *)key label:(NSString *)name hint:(NSString *)hint in:(NSStackView *)body value:(id)value {
    NSTextField *f=TXField([value description],hint); self.controls[key]=f; [self row:f label:name body:body];
}

- (NSTableView *)settingsList:(NSStackView *)page label:(NSString *)label {
    NSScrollView *scroll=[NSScrollView new]; scroll.hasVerticalScroller=YES;
    TXSettingsOrderTable *table=[TXSettingsOrderTable new];
    table.delegate=self; table.dataSource=self; table.headerView=nil;
    table.rowHeight=42; table.gridStyleMask=NSTableViewSolidHorizontalGridLineMask;
    table.accessibilityLabel=label;
    NSTableColumn *column=[[NSTableColumn alloc] initWithIdentifier:@"name"];
    column.resizingMask=NSTableColumnAutoresizingMask;
    [table addTableColumn:column];
    table.columnAutoresizingStyle=NSTableViewLastColumnOnlyAutoresizingStyle;
    [table registerForDraggedTypes:@[settingsOrderPasteboard]];
    [table setDraggingSourceOperationMask:NSDragOperationMove forLocal:YES];
    [table setDraggingSourceOperationMask:NSDragOperationNone forLocal:NO];
    __weak TXSettings *weak=self;
    table.moveRow=^BOOL(NSTableView *orderedTable,NSInteger from,NSInteger before) {
        return [weak moveSettingsRow:from inTable:orderedTable before:before];
    };
    scroll.documentView=table;
    [scroll.heightAnchor constraintEqualToConstant:320].active=YES;
    TXWide([self section:nil in:page],scroll);
    return table;
}

- (instancetype)init {
    if (!(self=[super init])) return nil;
    NSDictionary *s=TXCall(@"settings",@{}); if (!s) return nil;
    _controls=[NSMutableDictionary new];
    _window=[[NSWindow alloc] initWithContentRect:NSMakeRect(0,0,780,590)
        styleMask:NSWindowStyleMaskTitled|NSWindowStyleMaskClosable|NSWindowStyleMaskMiniaturizable backing:NSBackingStoreBuffered defer:NO];
    _window.releasedWhenClosed=NO; _window.delegate=self; _window.title=@"TodoX 设置"; [_window center];
    _tabs=[NSTabView new];
    NSStackView *outer=TXStack(YES,@[]); TXFill(_window.contentView,outer,14);
    NSButton *back=TXIconButton(@"",@"arrow.left",self,@selector(returnToPrevious:));
    back.imagePosition=NSImageOnly;
    back.bordered=NO;
    back.accessibilityLabel=@"返回";
    back.toolTip=@"返回上一步";
    [back.widthAnchor constraintEqualToConstant:34].active=YES;
    [back.heightAnchor constraintEqualToConstant:34].active=YES;
    NSTextField *heading=TXLabel(@"设置");
    heading.font=[NSFont boldSystemFontOfSize:18];
    [outer addArrangedSubview:TXStack(NO,@[back,heading])];
    TXWide(outer,_tabs);
    [_tabs.heightAnchor constraintGreaterThanOrEqualToConstant:465].active=YES;

    NSStackView *general=[self section:@"启动与任务排序" in:[self editablePage:@"通用"]];
    self.startup = [NSButton checkboxWithTitle:@"开机自启" target:self action:@selector(toggleStartup:)];
    self.startupStatus = TXLabel(@"");
    self.startupStatus.textColor = NSColor.secondaryLabelColor;
    [general addArrangedSubview:TXStack(NO,@[self.startup,self.startupStatus])];
    [self refreshStartup];
    [self toggle:@"sort_by_due" label:@"按交付时间排序" in:general value:s[@"sort_by_due"]];

    NSStackView *appearance=[self section:@"颜色主题" in:[self editablePage:@"外观"]];
    [self choices:@[@"system",@"light",@"dark"] names:@[@"跟随系统",@"浅色",@"深色"] key:@"theme" label:@"主题" in:appearance value:s[@"theme"]];

    NSStackView *ball=[self editablePage:@"浮球"];
    NSStackView *ballBehavior=[self section:@"显示与交互" in:ball];
    [self toggle:@"show_ball" label:@"显示桌面浮球" in:ballBehavior value:s[@"show_ball"]];
    [self toggle:@"ball_auto_hide" label:@"贴边自动收起" in:ballBehavior value:s[@"ball_auto_hide"]];
    [self toggle:@"ball_animations" label:@"启用动画" in:ballBehavior value:s[@"ball_animations"]];
    NSStackView *ballAppearance=[self section:@"浮球外观" in:ball];
    [self choices:@[@"classic",@"pearl",@"white-satin",@"ice-mist",@"folded-ear",@"jelly-ghost",@"layered-mochi",@"ceramic-key"]
            names:@[@"经典",@"月白",@"白帆",@"冰雾",@"猫猫",@"果冻",@"夹心麻薯",@"青瓷键"] key:@"ball_material" label:@"材质" in:ballAppearance value:s[@"ball_material"] ?: s[@"ball_style"]];
    [self choices:@[@"a",@"b",@"c",@"d"] names:@[@"A 豆眼",@"B 弧线眼",@"C 星屑眼",@"D 像素眼"] key:@"ball_eyes" label:@"眼睛" in:ballAppearance value:s[@"ball_eyes"] ?: s[@"ball_style"]];
    [self field:@"ball_opacity" label:@"不透明度（%）" hint:@"1–100" in:ballAppearance value:s[@"ball_opacity"]];

    self.sample=[[TXAppearanceSample alloc] initWithFrame:NSMakeRect(0,0,110,110)];
    [self.sample.widthAnchor constraintEqualToConstant:110].active=YES;
    [self.sample.heightAnchor constraintEqualToConstant:110].active=YES;
    [ballAppearance addArrangedSubview:self.sample];
    for(NSString *key in @[@"ball_material",@"ball_eyes",@"ball_animations",@"ball_opacity"]){
        NSControl *control=self.controls[key];control.target=self;control.action=@selector(updateSample:);
    }
    [self updateSample:nil];

    NSStackView *storage=[self page:@"存储管理" action:nil];
    NSStackView *usage=[self section:@"存储占用" in:storage];
    _usage=TXLabel(@""); [_usage setMaximumNumberOfLines:3]; [usage addArrangedSubview:_usage];
    [self refreshUsage];
    [usage addArrangedSubview:TXStack(NO,@[TXButton(@"回收空间",self,@selector(compact:)),TXButton(@"打开数据目录",self,@selector(folder:))])];
    NSStackView *backup=[self section:@"备份与恢复" in:storage];
    [backup addArrangedSubview:TXStack(NO,@[TXButton(@"导出 ZIP…",self,@selector(backup:)),TXButton(@"恢复 ZIP…",self,@selector(restore:))])];
    NSStackView *sync=[self section:@"同步文件夹" in:storage];
    [sync addArrangedSubview:TXLabel(@"在两台设备选择同一个 OneDrive 或网盘文件夹，再点击立即同步。")];
    self.syncFolder=TXCall(@"syncFolder",@{}) ?: @"";
    self.syncPathLabel=TXLabel(self.syncFolder.length ? self.syncFolder : @"未选择同步文件夹");
    self.syncPathLabel.lineBreakMode=NSLineBreakByTruncatingMiddle;
    TXWide(sync,self.syncPathLabel);
    self.syncNow=TXButton(@"立即同步",self,@selector(syncNow:)); self.syncNow.enabled=self.syncFolder.length>0;
    [sync addArrangedSubview:TXStack(NO,@[TXButton(@"选择文件夹…",self,@selector(selectSyncFolder:)),self.syncNow,TXButton(@"关闭同步",self,@selector(disableSync:))])];
    self.syncStatus=TXLabel(@""); self.syncStatus.maximumNumberOfLines=3;
    TXWide(sync,self.syncStatus);
    NSStackView *automatic=[self section:@"自动备份" in:storage];
    [self choices:@[@"",@"daily",@"weekly"] names:@[@"关闭",@"每天",@"每周"] key:@"auto_backup" label:@"备份频率" in:automatic value:s[@"auto_backup"]];
    [self field:@"backup_keep" label:@"保留自动备份数" hint:@"1–100" in:automatic value:s[@"backup_keep"]];
    TXWide(automatic,TXStack(NO,@[[NSView new],TXIconButton(@"保存备份设置",@"checkmark",self,@selector(saveGeneral:))]));

    NSStackView *shortcuts=[self section:nil in:[self editablePage:@"快捷键"]];
    NSTextField *shortcutHeading=TXLabel(@"全局快捷键"); shortcutHeading.font=[NSFont boldSystemFontOfSize:14];
    NSButton *reset=TXIconButton(@"恢复默认快捷键",@"arrow.counterclockwise",self,@selector(resetShortcuts:));
    TXWide(shortcuts,TXStack(NO,@[shortcutHeading,[NSView new],reset]));
    [self field:@"hotkey" label:@"快速新增快捷键" hint:@"未绑定" in:shortcuts value:s[@"hotkey"]];
    [self field:@"capture_hotkey" label:@"整理选中文字" hint:@"未绑定" in:shortcuts value:s[@"capture_hotkey"]];
    self.controls[@"hotkey"].accessibilityLabel=@"快速新增快捷键";
    self.controls[@"capture_hotkey"].accessibilityLabel=@"整理选中文字";

    NSButton *addStage=TXIconButton(@"新增阶段",@"plus",self,@selector(editStage:)); addStage.tag=-1;
    NSStackView *stages=[self page:@"阶段" action:addStage];
    NSTextField *stageHint=TXLabel(@"阶段用于看板分栏和任务推进。");
    stageHint.textColor=NSColor.secondaryLabelColor;
    [stages addArrangedSubview:stageHint];
    self.stages=TXItems(TXCall(@"stages",@{}));
    self.stageTable=[self settingsList:stages label:@"任务阶段列表"];
    [self.stageTable reloadData];

    NSButton *addCategory=TXIconButton(@"新增分类",@"plus",self,@selector(editCategory:)); addCategory.tag=-1;
    self.categoryTable=[self settingsList:[self page:@"分类" action:addCategory] label:@"任务分类列表"];
    [self reloadCategories];

    NSStackView *reminders=[self editablePage:@"提醒"];
    NSStackView *timers=[self section:@"提醒与专注" in:reminders];
    [self field:@"focus_minutes" label:@"专注时长（分钟）" hint:@"1–720" in:timers value:s[@"focus_minutes"]];
    [self field:@"snooze_minutes" label:@"稍后提醒（分钟）" hint:@"10–180" in:timers value:s[@"snooze_minutes"]];
    NSStackView *quiet=[self section:@"免打扰" in:reminders];
    [self field:@"quiet_start" label:@"免打扰开始" hint:@"23:00（留空关闭）" in:quiet value:s[@"quiet_start"]];
    [self field:@"quiet_end" label:@"免打扰结束" hint:@"08:00" in:quiet value:s[@"quiet_end"]];

    [self buildAI:s];
    NSStackView *updates=[self editablePage:@"更新"];
    NSStackView *automaticUpdates=[self section:@"自动检查更新" in:updates];
    [self toggle:@"auto_update" label:@"自动检查适用于本机的更新" in:automaticUpdates value:s[@"auto_update"]];
    NSStackView *versionUpdates=[self section:@"版本与更新" in:updates];
    NSTextField *currentVersion=TXLabel([NSString stringWithFormat:@"当前版本 v%@",TXCall(@"version",@{})]);
    currentVersion.textColor=NSColor.secondaryLabelColor;
    TXWide(versionUpdates,TXStack(NO,@[currentVersion,[NSView new],TXButton(@"GitHub Releases",self,@selector(releases:)),
        TXIconButton(@"检查更新",@"arrow.clockwise",self,@selector(checkUpdate:))]));
    NSStackView *about=[self page:@"关于" action:nil];
    [[self section:@"版本信息" in:about] addArrangedSubview:TXLabel([NSString stringWithFormat:@"TodoX %@ · macOS",TXCall(@"version",@{})])];
    NSStackView *releases=[self section:@"发布仓库" in:about];
    [releases addArrangedSubview:TXStack(NO,@[TXButton(@"查看 GitHub 版本与下载",self,@selector(releases:)),TXButton(@"查看 CNB 镜像",self,@selector(mirror:))])];
    _initialValues = [self controlValues];
    return self;
}
- (void)updateSample:(id)sender {
    NSDictionary *s=@{@"ball_material":[(NSPopUpButton *)self.controls[@"ball_material"] selectedItem].representedObject,
        @"ball_eyes":[(NSPopUpButton *)self.controls[@"ball_eyes"] selectedItem].representedObject,
        @"ball_animations":TXBool([(NSButton *)self.controls[@"ball_animations"] state]==NSControlStateValueOn)};
    self.sample.settings=s;
    self.sample.alphaValue=MAX(1,MIN(100,self.controls[@"ball_opacity"].doubleValue))/100;
}
- (void)reloadCategories {
    self.categories=TXItems(TXCall(@"categories",@{}));
    [self.categoryTable reloadData];
}
- (NSArray<NSDictionary *> *)settingsListItems:(NSTableView *)table {
    return table == self.stageTable ? self.stages : self.categories;
}
- (NSInteger)numberOfRowsInTableView:(NSTableView *)table {
    return [self settingsListItems:table].count;
}
- (NSView *)tableView:(NSTableView *)table viewForTableColumn:(NSTableColumn *)column row:(NSInteger)index {
    BOOL stages=table == self.stageTable;
    NSArray<NSDictionary *> *items=[self settingsListItems:table];
    NSDictionary *item=items[index];
    NSString *nameText=item[@"Name"];
    BOOL hidden=[item[@"Hidden"] boolValue];
    NSTextField *name=TXLabel(@"");
    name.attributedStringValue=TXCategorizedTitle(nameText,stages ? nil : item,[NSFont systemFontOfSize:14],hidden ? NSColor.secondaryLabelColor : NSColor.labelColor);
    name.lineBreakMode=NSLineBreakByTruncatingTail;
    [name setContentHuggingPriority:NSLayoutPriorityDefaultLow - 1 forOrientation:NSLayoutConstraintOrientationHorizontal];
    [name setContentCompressionResistancePriority:NSLayoutPriorityDefaultLow forOrientation:NSLayoutConstraintOrientationHorizontal];
    NSButton *edit=TXIconButton(@"",@"pencil",self,stages ? @selector(editStage:) : @selector(editCategory:));
    NSButton *remove=TXIconButton(@"",@"trash",self,stages ? @selector(removeStage:) : @selector(removeCategory:));
    edit.tag=remove.tag=stages ? index : [item[@"ID"] integerValue];
    edit.imagePosition=remove.imagePosition=NSImageOnly;
    edit.toolTip=stages ? @"编辑阶段" : @"编辑分类";
    remove.toolTip=stages ? @"删除阶段" : @"删除分类";
    edit.accessibilityLabel=[@"编辑 " stringByAppendingString:nameText];
    remove.accessibilityLabel=[@"删除 " stringByAppendingString:nameText];
    remove.enabled=!stages || items.count > 1;
    [edit.widthAnchor constraintEqualToConstant:36].active=YES;
    [remove.widthAnchor constraintEqualToConstant:36].active=YES;
    NSImageView *grip=[NSImageView new];
    grip.image=[NSImage imageWithSystemSymbolName:@"line.3.horizontal" accessibilityDescription:@"拖动排序"];
    grip.toolTip=@"拖动排序，或选中后按 ↑ ↓ 移动";
    [grip.widthAnchor constraintEqualToConstant:26].active=YES;
    grip.alphaValue=items.count < 2 ? .4 : 1;
    NSMutableArray<NSView *> *controls=[NSMutableArray arrayWithArray:@[name,edit,remove]];
    if (!stages) {
        NSString *action=hidden ? @"在侧栏显示" : @"从侧栏隐藏";
        NSButton *visibility=TXIconButton(@"",hidden ? @"eye.slash" : @"eye",self,@selector(toggleCategoryVisibility:));
        visibility.imagePosition=NSImageOnly;
        visibility.toolTip=action;
        visibility.accessibilityLabel=[NSString stringWithFormat:@"%@ %@",action,nameText];
        visibility.tag=[item[@"ID"] integerValue];
        [visibility.widthAnchor constraintEqualToConstant:36].active=YES;
        [controls addObject:visibility];
    }
    [controls addObject:grip];
    NSView *cell=[NSView new];
    TXFill(cell,TXStack(NO,controls),6);
    return cell;
}
- (id<NSPasteboardWriting>)tableView:(NSTableView *)table pasteboardWriterForRow:(NSInteger)row {
    NSArray<NSDictionary *> *items=[self settingsListItems:table];
    if (self.busy || items.count < 2) return nil;
    NSPasteboardItem *item=[NSPasteboardItem new];
    NSNumber *source=table == self.stageTable ? @(row) : items[row][@"ID"];
    [item setString:source.stringValue forType:settingsOrderPasteboard];
    return item;
}
- (NSDragOperation)tableView:(NSTableView *)table validateDrop:(id<NSDraggingInfo>)info proposedRow:(NSInteger)row proposedDropOperation:(NSTableViewDropOperation)operation {
    NSInteger count=[self numberOfRowsInTableView:table];
    if (self.busy || info.draggingSource != table || row < 0 || row > count) return NSDragOperationNone;
    if (operation == NSTableViewDropOn && row < count) {
        NSPoint point=[table convertPoint:info.draggingLocation fromView:nil];
        if (point.y >= NSMidY([table rectOfRow:row])) row++;
    }
    [table setDropRow:row dropOperation:NSTableViewDropAbove];
    return NSDragOperationMove;
}
- (BOOL)tableView:(NSTableView *)table acceptDrop:(id<NSDraggingInfo>)info row:(NSInteger)row dropOperation:(NSTableViewDropOperation)operation {
    if (self.busy || info.draggingSource != table) return NO;
    NSString *source=[info.draggingPasteboard stringForType:settingsOrderPasteboard];
    if (!source.length) return NO;
    NSInteger from=source.integerValue;
    if (table == self.categoryTable) {
        NSNumber *identifier=@(source.longLongValue);
        NSUInteger index=[self.categories indexOfObjectPassingTest:^BOOL(NSDictionary *item,NSUInteger index,BOOL *stop){
            return [item[@"ID"] isEqual:identifier];
        }];
        if (index == NSNotFound) return NO;
        from=(NSInteger)index;
    }
    return [self moveSettingsRow:from inTable:table before:row];
}
- (BOOL)moveSettingsRow:(NSInteger)from inTable:(NSTableView *)table before:(NSInteger)before {
    NSInteger count=[self numberOfRowsInTableView:table];
    if (self.busy || from < 0 || from >= count || before < 0 || before > count) return NO;
    NSInteger destination=from < before ? before-1 : before;
    if (from == destination) return YES;
    if (table == self.stageTable) {
        NSMutableArray *stages=[self.stages mutableCopy];
        NSDictionary *stage=stages[from];
        [stages removeObjectAtIndex:from];
        [stages insertObject:stage atIndex:destination];
        if (![self saveStages:stages]) return NO;
    } else {
        NSNumber *identifier=self.categories[from][@"ID"];
        NSNumber *anchor=before < count ? self.categories[before][@"ID"] : @0;
        if (!TXCall(@"moveCategory",@{@"id":identifier,@"beforeID":anchor})) return NO;
        [self reloadCategories];
    }
    [table selectRowIndexes:[NSIndexSet indexSetWithIndex:destination] byExtendingSelection:NO];
    [table scrollRowToVisible:destination];
    return YES;
}
- (void)toggleCategoryVisibility:(NSButton *)sender {
    if (self.busy) return;
    NSNumber *identifier=@(sender.tag);
    NSDictionary *category=TXFindCategory(self.categories,identifier);
    if (category && TXCall(@"setCategoryHidden",@{@"id":identifier,@"hidden":TXBool(![category[@"Hidden"] boolValue])})) [self reloadCategories];
}
- (void)editCategory:(NSButton *)sender {
    if (self.busy) return;
    NSNumber *identifier=@(MAX(0,sender.tag));
    NSDictionary *category=TXFindCategory(self.categories,identifier);
    if (identifier.longLongValue && !category) { [self reloadCategories]; return; }
    NSTextField *name=TXField(category[@"Name"],@"分类名称");
    NSPopUpButton *color=TXPopup(@[],nil,NULL); color.accessibilityLabel=@"分类颜色";
    for (NSDictionary *option in TXItems(TXCall(@"categoryColors",@{}))) TXCategoryMenuItem(color,option,option[@"Color"]);
    TXSelect(color,category[@"Color"] ?: color.itemArray.firstObject.representedObject);
    NSStackView *fields=TXStack(YES,@[]);
    fields.frame=NSMakeRect(0,0,280,62);
    TXWide(fields,name); TXWide(fields,color);
    NSAlert *alert=[NSAlert new]; alert.messageText=category ? @"编辑分类" : @"新增分类";
    alert.accessoryView=fields;
    [alert addButtonWithTitle:@"保存分类"]; [alert addButtonWithTitle:@"取消"];
    alert.window.initialFirstResponder=name;
    while ([alert runModal] == NSAlertFirstButtonReturn) {
        if (TXCall(@"saveCategory",@{@"category":@{@"ID":identifier,@"Name":name.stringValue,@"Color":color.selectedItem.representedObject ?: @0}})) {
            [self reloadCategories];
            break;
        }
    }
}
- (void)removeCategory:(NSButton *)sender {
    if (self.busy) return;
    NSNumber *identifier=@(sender.tag);
    NSDictionary *category=TXFindCategory(TXItems(TXCall(@"categories",@{})),identifier);
    if (!category) { [self reloadCategories]; return; }
    NSAlert *alert=[NSAlert new]; alert.messageText=[NSString stringWithFormat:@"删除「%@」？",category[@"Name"]];
    alert.informativeText=@"此分类下的任务会保留，并改为未分类。";
    [alert addButtonWithTitle:@"取消"]; [alert addButtonWithTitle:@"删除分类"];
    if ([alert runModal] == NSAlertSecondButtonReturn && TXCall(@"deleteCategory",@{@"id":identifier})) [self reloadCategories];
}
- (void)editStage:(NSButton *)sender {
    NSInteger index=sender.tag;
    if (self.busy || index >= (NSInteger)self.stages.count) return;
    NSDictionary *stage=index < 0 ? nil : self.stages[index];
    NSTextField *name=TXField(stage[@"Name"],@"阶段名称");
    name.frame=NSMakeRect(0,0,280,26);
    NSAlert *alert=[NSAlert new]; alert.messageText=stage ? @"编辑阶段" : @"新增阶段";
    alert.accessoryView=name;
    [alert addButtonWithTitle:@"确定"]; [alert addButtonWithTitle:@"取消"];
    alert.window.initialFirstResponder=name;
    while ([alert runModal] == NSAlertFirstButtonReturn) {
        NSString *value=[name.stringValue stringByTrimmingCharactersInSet:NSCharacterSet.whitespaceAndNewlineCharacterSet];
        if (!value.length) { TXWarn(@"请输入阶段名称"); continue; }
        NSDictionary *updated=@{@"ID":stage[@"ID"] ?: @0,@"Name":value};
        NSMutableArray *stages=[self.stages mutableCopy];
        if (index < 0) [stages addObject:updated];
        else stages[index]=updated;
        if ([self saveStages:stages]) break;
    }
}
- (void)removeStage:(NSButton *)sender {
    NSInteger index=sender.tag;
    if (self.busy || self.stages.count <= 1 || index < 0 || index >= (NSInteger)self.stages.count) return;
    NSAlert *alert=[NSAlert new];
    alert.messageText=[NSString stringWithFormat:@"删除「%@」？",self.stages[index][@"Name"]];
    alert.informativeText=@"使用该阶段的进行中任务会移到首个阶段。";
    [alert addButtonWithTitle:@"取消"]; [alert addButtonWithTitle:@"删除阶段"];
    if ([alert runModal] != NSAlertSecondButtonReturn) return;
    NSMutableArray *stages=[self.stages mutableCopy];
    [stages removeObjectAtIndex:index];
    [self saveStages:stages];
}
- (BOOL)saveStages:(NSArray *)stages {
    NSArray *saved=TXCall(@"saveStages",@{@"stages":stages});
    if (!saved) return NO;
    self.stages=saved;
    [self.stageTable reloadData];
    return YES;
}
- (NSDictionary *)controlValues {
    NSMutableDictionary *values=[NSMutableDictionary new];
    for (NSString *key in self.controls) {
        NSControl *v=self.controls[key];
        if ([v isKindOfClass:NSPopUpButton.class]) values[key]=((NSPopUpButton *)v).selectedItem.representedObject;
        else if ([v isKindOfClass:NSButton.class]) values[key]=TXBool(((NSButton *)v).state == NSControlStateValueOn);
        else values[key]=[v.stringValue stringByTrimmingCharactersInSet:NSCharacterSet.whitespaceAndNewlineCharacterSet];
    }
    return values;
}
- (NSMutableDictionary *)settingsArguments {
    NSDictionary *values=[self controlValues];
    NSMutableDictionary *patch=[NSMutableDictionary new];
    NSDictionary *ranges=@{@"focus_minutes":@[@1,@720],@"snooze_minutes":@[@10,@180],@"backup_keep":@[@1,@100],@"ball_opacity":@[@1,@100]};
    for (NSString *key in values) {
        if ([values[key] isEqual:self.initialValues[key]]) continue;
        patch[key]=values[key];
        if (ranges[key]) {
            NSScanner *scanner=[NSScanner scannerWithString:values[key]]; NSInteger n;
            if (![scanner scanInteger:&n] || !scanner.isAtEnd || n < [ranges[key][0] integerValue] || n > [ranges[key][1] integerValue]) {
                TXWarn([NSString stringWithFormat:@"%@应在 %@ 到 %@ 之间",self.controls[key].accessibilityLabel ?: @"数值",ranges[key][0],ranges[key][1]]); return nil;
            }
            patch[key]=@(n);
        }
    }
    if (patch[@"hotkey"] || patch[@"capture_hotkey"]) {
        NSString *error=TXHotkeyError(values[@"hotkey"],values[@"capture_hotkey"]);
        if (error) { TXWarn(error); return nil; }
    }
    NSMutableDictionary *args=[NSMutableDictionary new];
    if (patch.count) args[@"settings"]=patch;
    return args;
}
- (void)resetShortcuts:(id)sender {
    if (self.busy) return;
    [self.window makeFirstResponder:nil];
    NSDictionary *defaults=TXResetShortcuts();
    if (!defaults) return;
    NSMutableDictionary *initial=[self.initialValues mutableCopy];
    for (NSString *key in defaults) {
        self.controls[key].stringValue=defaults[key];
        initial[key]=defaults[key];
    }
    self.initialValues=initial;
}
- (void)saveGeneral:(id)sender {
    if (self.busy) return;
    [self.window makeFirstResponder:nil];
    if (![[self profile] isEqual:self.initialProfile] || self.apiKey.stringValue.length || self.headers.stringValue.length) {
        [self saveProfile:sender]; return;
    }
    NSDictionary *args=[self settingsArguments];
    if (args && (!args.count || TXCall(@"saveSettings",args))) [self.window close];
}
- (void)refreshUsage {
    NSDictionary *s=TXCall(@"storage",@{}); if (!s) return;
    NSString *(^size)(NSString *)=^NSString *(NSString *key){return [NSByteCountFormatter stringFromByteCount:[s[key] longLongValue] countStyle:NSByteCountFormatterCountStyleFile];};
    self.usage.stringValue=[NSString stringWithFormat:@"数据库 %@（其中附件 %@）\n备份 %@　可回收 %@",size(@"Database"),size(@"Attachments"),size(@"Backups"),size(@"Reclaimable")];
}
- (void)storageAction:(NSString *)op args:(NSDictionary *)args {
    if (self.busy) return;
    self.busy=YES;
    self.restoring=[op isEqual:@"restore"];
    if (self.restoring) self.usage.stringValue=@"正在备份当前数据并恢复所选备份…";
    dispatch_async(dispatch_get_global_queue(QOS_CLASS_UTILITY,0), ^{
        id result=TXCall(op,args);
        dispatch_async(dispatch_get_main_queue(), ^{
            self.busy=NO;
            self.restoring=NO;
            if (!self.window.visible) return;
            if (!result) { [self refreshUsage]; return; }
            if ([op isEqual:@"restore"]) { [self.window close]; TXShowSettings(); }
            else [self refreshUsage];
            TXWarn(@"操作已完成");
        });
    });
}
- (void)backup:(id)sender {
    if(self.busy)return; NSSavePanel *p=NSSavePanel.savePanel; p.nameFieldStringValue=@"TodoX-backup.zip";
    if ([p runModal]==NSModalResponseOK) [self storageAction:@"backup" args:@{@"path":p.URL.path}];
}
- (void)restore:(id)sender {
    if(self.busy)return; NSOpenPanel *p=NSOpenPanel.openPanel; p.allowedContentTypes=@[UTTypeZIP];
    if ([p runModal]!=NSModalResponseOK) return;
    NSDictionary *args=@{@"path":p.URL.path};
    self.busy=YES;
    dispatch_async(dispatch_get_global_queue(QOS_CLASS_USER_INITIATED,0),^{
        NSDictionary *info=TXCall(@"inspectRestore",args);
        dispatch_async(dispatch_get_main_queue(),^{
            self.busy=NO;
            if (!info)return;
            NSAlert *a=[NSAlert new];
            a.messageText=@"用备份替换当前任务、项目及设置？";
            a.informativeText=[NSString stringWithFormat:@"备份时间 %@\n包含 %@ 个任务、%@ 个附件。恢复前会自动备份当前数据库。",
                info[@"created_at"],info[@"tasks"],info[@"attachments"]];
            [a addButtonWithTitle:@"取消"]; [a addButtonWithTitle:@"恢复"];
            if([a runModal]==NSAlertSecondButtonReturn && TXCloseTaskEditor()) [self storageAction:@"restore" args:args];
            else TXCall(@"cancelRestore",@{});
        });
    });
}
- (void)compact:(id)sender { [self storageAction:@"compactStorage" args:@{}]; }
- (void)selectSyncFolder:(id)sender {
    if (self.busy) return;
    NSOpenPanel *panel=NSOpenPanel.openPanel; panel.canChooseDirectories=YES; panel.canChooseFiles=NO;
    if ([panel runModal]!=NSModalResponseOK) return;
    self.syncFolder=panel.URL.path; self.syncPathLabel.stringValue=self.syncFolder; self.syncNow.enabled=YES;
    self.syncStatus.stringValue=@"";
}
- (void)syncNow:(id)sender { if (self.syncFolder.length) [self runSyncForFolder:self.syncFolder choice:@""]; }
- (void)disableSync:(id)sender { [self runSyncForFolder:@"" choice:@""]; }
- (void)runSyncForFolder:(NSString *)folder choice:(NSString *)choice {
    if (self.busy || !TXCloseTaskEditor()) return;
    self.busy=YES; self.restoring=YES; self.syncNow.enabled=NO; self.syncStatus.stringValue=@"正在同步任务…";
    dispatch_async(dispatch_get_global_queue(QOS_CLASS_UTILITY,0), ^{
        NSDictionary *result=TXCall(@"sync",@{@"path":folder,@"text":choice});
        dispatch_async(dispatch_get_main_queue(), ^{
            self.busy=NO; self.restoring=NO;
            if (!self.window.visible) return;
            if (result && !folder.length) { self.syncFolder=@""; self.syncPathLabel.stringValue=@"未选择同步文件夹"; }
            self.syncNow.enabled=self.syncFolder.length>0;
            self.syncStatus.stringValue=result ? (folder.length ? TXString(result[@"Message"]) : @"已关闭同步") : @"同步失败";
            [self refreshUsage];
            NSArray *heads=TXItems(result[@"Heads"]);
            if (!heads.count) return;
            NSPopUpButton *revisions=TXPopup(@[],nil,NULL);
            for (NSDictionary *revision in heads) {
                NSString *identifier=revision[@"ID"];
                if (identifier.length<6) continue;
                TXItem(revisions,[NSString stringWithFormat:@"%@ · %@",revision[@"Time"],[identifier substringToIndex:6]],identifier);
            }
            NSAlert *alert=[NSAlert new]; alert.messageText=@"已保留不同的同步版本";
            alert.informativeText=@"接收所选版本前会自动备份本机数据。使用本机版本时，其他版本仍保存在同步文件夹。";
            alert.accessoryView=revisions;
            [alert addButtonWithTitle:@"稍后"]; [alert addButtonWithTitle:@"接收所选版本"]; [alert addButtonWithTitle:@"以本机为准"];
            NSModalResponse response=[alert runModal];
            if (response==NSAlertSecondButtonReturn && revisions.selectedItem.representedObject) [self runSyncForFolder:folder choice:revisions.selectedItem.representedObject];
            if (response==NSAlertThirdButtonReturn) [self runSyncForFolder:folder choice:@"local"];
        });
    });
}
- (void)folder:(id)sender { [NSWorkspace.sharedWorkspace openURL:[NSURL fileURLWithPath:TXCall(@"dataDir",@{})]]; }
- (void)checkUpdate:(id)sender { TXCheckUpdate(YES); }
- (void)releases:(id)sender { [NSWorkspace.sharedWorkspace openURL:[NSURL URLWithString:@"https://github.com/Yuands9/todox/releases"]]; }
- (void)mirror:(id)sender { [NSWorkspace.sharedWorkspace openURL:[NSURL URLWithString:@"https://cnb.cool/yuands9/todox/-/releases"]]; }
- (void)buildAI:(NSDictionary *)settings {
    NSStackView *page=[self page:@"AI" action:TXIconButton(@"保存并启用",@"checkmark",self,@selector(saveProfile:))];
    NSStackView *body=[self section:@"模型配置" in:page];
    self.profileList=TXPopup(@[],self,@selector(selectProfile:));
    self.profiles=TXItems(settings[@"ai_profiles"]);
    for(NSDictionary *p in self.profiles) TXItem(self.profileList,p[@"name"] ?: @"模型",p);
    TXItem(self.profileList,@"＋ 新建配置",@{});
    [self row:self.profileList label:@"模型配置" body:body];
    self.preset=TXPopup(@[],self,@selector(selectPreset:));
    for(NSArray *p in aiPresets()) TXItem(self.preset,p[0],p[1]);
    [self row:self.preset label:@"服务商" body:body];
    self.profileName=TXField(@"",@"配置名称"); [self row:self.profileName label:@"名称" body:body];
    self.endpoint=TXField(@"",@"https://…/v1"); [self row:self.endpoint label:@"服务地址" body:body];
    self.model=TXField(@"",@"模型 ID"); [self row:self.model label:@"模型" body:body];
    self.cli=TXField(@"",@"完整路径，留空自动查找"); [self row:self.cli label:@"CLI 路径" body:body];
    NSStackView *connection=[self section:@"连接与认证" in:page];
    self.protocol=TXPopup(@[@"chat/completions",@"responses",@"messages"],nil,NULL);
    [self row:self.protocol label:@"协议" body:connection];
    self.auth=TXPopup(@[],nil,NULL);
    for(NSArray *p in @[@[@"自动",@""],@[@"Bearer",@"bearer"],@[@"X-API-Key",@"x-api-key"],@[@"无",@"none"]]) TXItem(self.auth,p[0],p[1]);
    [self row:self.auth label:@"认证" body:connection];
    self.apiKey=[NSSecureTextField textFieldWithString:@""]; self.apiKey.placeholderString=@"留空沿用钥匙串中的密钥";
    [self row:self.apiKey label:@"API 密钥" body:connection];
    self.headers=[NSSecureTextField textFieldWithString:@""]; self.headers.placeholderString=@"JSON 对象，留空沿用已有请求头";
    [self row:self.headers label:@"自定义请求头" body:connection];
    self.direct=[NSButton checkboxWithTitle:@"直接连接（跳过系统代理）" target:nil action:NULL]; [connection addArrangedSubview:self.direct];
    [connection addArrangedSubview:TXStack(NO,@[TXButton(@"获取模型…",self,@selector(models:)),TXButton(@"删除配置",self,@selector(deleteProfile:))])];
    self.activeProfileID=settings[@"active_ai_profile"];
    for(NSMenuItem *i in self.profileList.itemArray) if([i.representedObject[@"id"] isEqual:self.activeProfileID]) [self.profileList selectItem:i];
    [self selectProfile:nil];
}
- (void)selectPreset:(id)sender {
    NSArray *preset=aiPresets()[self.preset.indexOfSelectedItem]; BOOL remote=preset.count>2;
    if(sender){
        self.profileName.stringValue=preset[0];
        self.endpoint.stringValue=remote ? preset[2] : @"";
        [self.protocol selectItemWithTitle:remote?preset[3]:@"chat/completions"];
        self.model.stringValue=@""; self.apiKey.stringValue=@""; self.headers.stringValue=@"";
    }
    self.cli.enabled=!remote; self.apiKey.enabled=remote; self.headers.enabled=remote;
    self.endpoint.enabled=remote; self.direct.enabled=remote; self.protocol.enabled=remote; self.auth.enabled=remote;
}
- (void)selectProfile:(id)sender {
    NSDictionary *p=self.profileList.selectedItem.representedObject; self.editingProfile=p;
    self.profileID=p[@"id"] ?: NSUUID.UUID.UUIDString;
    TXSelect(self.preset,p[@"provider"] ?: @"custom"); [self selectPreset:nil];
    self.profileName.stringValue=TXString(p[@"name"]); self.endpoint.stringValue=TXString(p[@"endpoint"]);
    self.model.stringValue=TXString(p[@"model"]); self.cli.stringValue=TXString(p[@"cli_path"]);
    self.apiKey.stringValue=@""; self.headers.stringValue=@"";
    self.direct.state=[p[@"direct"] boolValue]; TXSelect(self.auth,p[@"auth"] ?: @"");
    [self.protocol selectItemWithTitle:[p[@"protocol"] length]?p[@"protocol"]:@"chat/completions"];
    self.initialProfile=[self profile];
}
- (NSDictionary *)profile {
    NSCharacterSet *spaces=NSCharacterSet.whitespaceAndNewlineCharacterSet;
    return @{@"id":self.profileID,@"name":[self.profileName.stringValue stringByTrimmingCharactersInSet:spaces],@"provider":self.preset.selectedItem.representedObject,
        @"endpoint":[self.endpoint.stringValue stringByTrimmingCharactersInSet:spaces],@"model":[self.model.stringValue stringByTrimmingCharactersInSet:spaces],@"protocol":self.protocol.titleOfSelectedItem,
        @"auth":self.auth.selectedItem.representedObject,@"direct":TXBool(self.direct.state==NSControlStateValueOn),@"cli_path":[self.cli.stringValue stringByTrimmingCharactersInSet:spaces]};
}
- (void)models:(NSButton *)sender {
    if(self.busy)return;
    NSDictionary *args=@{@"profile":[self profile],@"key":self.apiKey.stringValue,@"headers":self.headers.stringValue};
    self.busy=YES; sender.enabled=NO;
    dispatch_async(dispatch_get_global_queue(QOS_CLASS_USER_INITIATED,0),^{
        NSArray *models=TXCall(@"models",args);
        dispatch_async(dispatch_get_main_queue(),^{
            self.busy=NO; sender.enabled=YES; if (!self.window.visible || !models) return;
            if (![[self profile] isEqual:args[@"profile"]] || ![self.apiKey.stringValue isEqual:args[@"key"]] || ![self.headers.stringValue isEqual:args[@"headers"]]) return;
            if (!models.count) { TXWarn(@"此服务没有返回可选模型，可手动填写模型 ID。"); return; }
            NSAlert *a=[NSAlert new]; a.messageText=@"选择模型";
            NSPopUpButton *list=TXPopup(models,nil,NULL); a.accessoryView=list;
            [a addButtonWithTitle:@"选择"]; [a addButtonWithTitle:@"取消"];
            if([a runModal]==NSAlertFirstButtonReturn) self.model.stringValue=list.titleOfSelectedItem;
        });
    });
}
- (void)saveProfile:(id)sender {
    if (self.busy) return;
    [self.window makeFirstResponder:nil];
    NSMutableDictionary *args=[self settingsArguments]; if (!args) return;
    NSDictionary *p=[self profile]; BOOL cli=[p[@"provider"] hasSuffix:@"-cli"];
    if (![p[@"name"] length] || (!cli && (![p[@"endpoint"] length] || ![p[@"model"] length]))) {
        TXWarn(@"请填写配置名称、服务地址及模型。CLI 可以使用默认模型。");return;
    }
    if (!TXCall(@"validateProfile",@{@"profile":p,@"key":self.apiKey.stringValue,@"headers":self.headers.stringValue})) return;
    NSMutableArray *profiles=[self.profiles mutableCopy];
    NSUInteger idx=[profiles indexOfObject:self.editingProfile];
    if(idx==NSNotFound)[profiles addObject:p];else profiles[idx]=p;
    NSMutableDictionary *patch=args[@"settings"] ?: [NSMutableDictionary new];
    [patch addEntriesFromDictionary:@{@"ai_profiles":profiles,@"active_ai_profile":p[@"id"],@"ai_endpoint":@"",@"ai_model":@""}];
    args[@"settings"]=patch;
    NSMutableDictionary *previous=[NSMutableDictionary new];
    NSDictionary *secrets=cli ? @{} : @{@"key":self.apiKey.stringValue,@"headers":self.headers.stringValue};
    for (NSString *kind in secrets) {
        if (![secrets[kind] length]) continue;
        NSString *old=TXReadSecret(p,kind);
        if (!old || !TXWriteSecret(p,kind,secrets[kind])) {
            for (NSString *changed in previous) TXWriteSecret(p,changed,previous[changed]);
            return;
        }
        previous[kind]=old;
    }
    if(TXCall(@"saveSettings",args)) {
        if(self.editingProfile[@"id"] && ![TXString(self.editingProfile[@"endpoint"]) isEqual:TXString(p[@"endpoint"])]){
            TXWriteSecret(self.editingProfile,@"key",@""); TXWriteSecret(self.editingProfile,@"headers",@"");
        }
        self.apiKey.stringValue=@""; self.headers.stringValue=@"";
        [self.window close];
    } else {
        for (NSString *kind in previous) TXWriteSecret(p,kind,previous[kind]);
    }
}
- (void)deleteProfile:(id)sender {
    if (self.busy) return;
    NSDictionary *p=self.editingProfile; if(!p[@"id"])return;
    NSAlert *a=[NSAlert new]; a.messageText=@"删除模型配置及其已存密钥？";
    [a addButtonWithTitle:@"取消"]; [a addButtonWithTitle:@"删除"]; if([a runModal]!=NSAlertSecondButtonReturn)return;
    [self removeProfile:p];
}
- (void)removeProfile:(NSDictionary *)p {
    [self.window makeFirstResponder:nil];
    NSMutableDictionary *args=[self settingsArguments]; if (!args) return;
    NSMutableArray *profiles=[self.profiles mutableCopy]; [profiles removeObject:p];
    NSString *active=self.activeProfileID;
    if (![[profiles valueForKey:@"id"] containsObject:active ?: @""]) active=[profiles.firstObject objectForKey:@"id"] ?: @"";
    NSMutableDictionary *patch=args[@"settings"] ?: [NSMutableDictionary new];
    [patch addEntriesFromDictionary:@{@"ai_profiles":profiles,@"active_ai_profile":active,@"ai_endpoint":@"",@"ai_model":@""}];
    args[@"settings"]=patch;
    if(TXCall(@"saveSettings",args)){
        if (![p[@"provider"] hasSuffix:@"-cli"]) { TXWriteSecret(p,@"key",@""); TXWriteSecret(p,@"headers",@""); }
        [self.window close];
    }
}
- (void)refreshStartup {
    SMAppServiceStatus status = SMAppService.mainAppService.status;
    self.startup.state = status == SMAppServiceStatusEnabled || status == SMAppServiceStatusRequiresApproval;
    self.startupStatus.stringValue = status == SMAppServiceStatusRequiresApproval ? @"请在系统设置的登录项中允许 TodoX" : @"登录 macOS 后自动启动 TodoX";
}
- (void)toggleStartup:(NSButton *)sender {
    SMAppService *service = SMAppService.mainAppService;
    NSError *error = nil;
    if (sender.state == NSControlStateValueOn) [service registerAndReturnError:&error];
    else [service unregisterAndReturnError:&error];
    [self refreshStartup];
    if (error && service.status != SMAppServiceStatusRequiresApproval) TXWarn(error.localizedDescription);
}
- (void)returnToPrevious:(id)sender {
    NSWindow *current = self.window;
    NSWindow *previous = self.returnWindow;
    [current performClose:nil];
    if (!current.visible && previous.visible) [previous makeKeyAndOrderFront:nil];
}
- (BOOL)windowShouldClose:(id)sender { return !self.busy; }
- (void)windowDidBecomeKey:(NSNotification *)notification { [self refreshStartup]; }
- (void)windowWillClose:(NSNotification *)notification { preferences=nil; }
@end
void TXShowSettings(void) {
    if (!preferences) {
        NSWindow *previous = NSApp.keyWindow;
        preferences=[TXSettings new];
        preferences.returnWindow=previous;
    }
    [preferences refreshStartup];
    [NSApp activateIgnoringOtherApps:YES]; [preferences.window makeKeyAndOrderFront:nil];
}
