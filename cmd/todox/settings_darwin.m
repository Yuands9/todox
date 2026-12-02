#import "shell_ui_darwin.h"
#import <UniformTypeIdentifiers/UniformTypeIdentifiers.h>

extern BOOL TXCloseTaskEditor(void);
extern BOOL TXWriteSecret(NSDictionary *,NSString *,NSString *);
extern NSString *TXReadSecret(NSDictionary *,NSString *);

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

@interface TXSettings : NSObject <NSWindowDelegate>
@property NSWindow *window;
@property NSTabView *tabs;
@property NSMutableDictionary<NSString *, NSControl *> *controls;
@property NSStackView *stageRows;
@property TXAppearanceSample *sample;
@property NSMutableArray *stageIDs;
@property NSDictionary *initialValues, *initialProfile;
@property NSArray *initialStages;
@property NSString *profileID, *activeProfileID;
@property NSTextField *usage;
@property NSButton *save;
@property NSArray<NSDictionary *> *profiles;
@property NSDictionary *editingProfile;
@property NSPopUpButton *profileList, *preset, *protocol, *auth;
@property NSTextField *profileName,*endpoint,*model,*cli,*apiKey,*headers;
@property NSButton *direct;
@property BOOL busy;
@property BOOL restoring;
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
- (NSStackView *)page:(NSString *)name {
    NSTabViewItem *tab = [[NSTabViewItem alloc] initWithIdentifier:name];
    tab.label=name; tab.view=[NSView new]; [self.tabs addTabViewItem:tab];
    NSStackView *stack=TXStack(YES,@[]);
    [tab.view addSubview:stack]; stack.translatesAutoresizingMaskIntoConstraints=NO;
    [NSLayoutConstraint activateConstraints:@[[stack.leadingAnchor constraintEqualToAnchor:tab.view.leadingAnchor constant:18],
        [stack.trailingAnchor constraintEqualToAnchor:tab.view.trailingAnchor constant:-18],
        [stack.topAnchor constraintEqualToAnchor:tab.view.topAnchor constant:18]]];
    return stack;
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

- (instancetype)init {
    if (!(self=[super init])) return nil;
    NSDictionary *s=TXCall(@"settings",@{}); if (!s) return nil;
    _controls=[NSMutableDictionary new]; _stageIDs=[NSMutableArray new];
    _window=[[NSWindow alloc] initWithContentRect:NSMakeRect(0,0,670,570)
        styleMask:NSWindowStyleMaskTitled|NSWindowStyleMaskClosable|NSWindowStyleMaskMiniaturizable backing:NSBackingStoreBuffered defer:NO];
    _window.releasedWhenClosed=NO; _window.delegate=self; _window.title=@"TodoX 设置"; [_window center];
    _tabs=[NSTabView new];
    _save=TXButton(@"保存设置",self,@selector(saveGeneral:));
    NSStackView *outer=TXStack(YES,@[]); TXFill(_window.contentView,outer,14); TXWide(outer,_tabs);
    [_tabs.heightAnchor constraintGreaterThanOrEqualToConstant:486].active=YES;
    [outer addArrangedSubview:_save];

    NSStackView *general=[self page:@"通用"];
    [self choices:@[@"system",@"light",@"dark"] names:@[@"跟随系统",@"浅色",@"深色"] key:@"theme" label:@"主题" in:general value:s[@"theme"]];
    [self toggle:@"sort_by_due" label:@"按交付时间排序" in:general value:s[@"sort_by_due"]];
    [self field:@"hotkey" label:@"快速新增快捷键" hint:@"Ctrl+Alt+T（留空关闭）" in:general value:s[@"hotkey"]];
    [self field:@"capture_hotkey" label:@"收集选区快捷键" hint:@"Ctrl+Alt+Y（留空关闭）" in:general value:s[@"capture_hotkey"]];
    [self field:@"focus_minutes" label:@"专注时长（分钟）" hint:@"1–720" in:general value:s[@"focus_minutes"]];
    [self field:@"snooze_minutes" label:@"稍后提醒（分钟）" hint:@"10–180" in:general value:s[@"snooze_minutes"]];
    [self field:@"quiet_start" label:@"免打扰开始" hint:@"23:00（留空关闭）" in:general value:s[@"quiet_start"]];
    [self field:@"quiet_end" label:@"免打扰结束" hint:@"08:00" in:general value:s[@"quiet_end"]];

    NSStackView *ball=[self page:@"浮球"];
    [self toggle:@"show_ball" label:@"显示桌面浮球" in:ball value:s[@"show_ball"]];
    [self toggle:@"ball_auto_hide" label:@"贴边自动收起" in:ball value:s[@"ball_auto_hide"]];
    [self toggle:@"ball_animations" label:@"启用动画" in:ball value:s[@"ball_animations"]];
    [self choices:@[@"classic",@"pearl",@"white-satin",@"ice-mist",@"folded-ear",@"jelly-ghost",@"layered-mochi",@"ceramic-key"]
            names:@[@"经典",@"月白",@"白帆",@"冰雾",@"猫猫",@"果冻",@"夹心麻薯",@"青瓷键"] key:@"ball_material" label:@"材质" in:ball value:s[@"ball_material"] ?: s[@"ball_style"]];
    [self choices:@[@"a",@"b",@"c",@"d"] names:@[@"A 豆眼",@"B 弧线眼",@"C 星屑眼",@"D 像素眼"] key:@"ball_eyes" label:@"眼睛" in:ball value:s[@"ball_eyes"] ?: s[@"ball_style"]];
    [self field:@"ball_opacity" label:@"不透明度（%）" hint:@"1–100" in:ball value:s[@"ball_opacity"]];

    self.sample=[[TXAppearanceSample alloc] initWithFrame:NSMakeRect(0,0,110,110)];
    [self.sample.widthAnchor constraintEqualToConstant:110].active=YES;
    [self.sample.heightAnchor constraintEqualToConstant:110].active=YES;
    [ball addArrangedSubview:self.sample];
    for(NSString *key in @[@"ball_material",@"ball_eyes",@"ball_animations",@"ball_opacity"]){
        NSControl *control=self.controls[key];control.target=self;control.action=@selector(updateSample:);
    }
    [self updateSample:nil];

    NSStackView *stages=[self page:@"任务阶段"];
    NSScrollView *scroll=[NSScrollView new]; scroll.hasVerticalScroller=YES;
    _stageRows=TXStack(YES,@[]); _stageRows.translatesAutoresizingMaskIntoConstraints=NO; scroll.documentView=_stageRows;
    [_stageRows.leadingAnchor constraintEqualToAnchor:scroll.contentView.leadingAnchor].active=YES;
    [_stageRows.widthAnchor constraintEqualToAnchor:scroll.contentView.widthAnchor].active=YES;
    [_stageRows.topAnchor constraintEqualToAnchor:scroll.contentView.topAnchor].active=YES;
    TXWide(stages,scroll); [scroll.heightAnchor constraintEqualToConstant:320].active=YES;
    for (NSDictionary *stage in TXItems(TXCall(@"stages",@{}))) [self addStageID:stage[@"ID"] name:stage[@"Name"]];
    [stages addArrangedSubview:TXButton(@"添加阶段",self,@selector(addStage:))];

    [self buildAI:s];
    NSStackView *storage=[self page:@"存储"];
    _usage=TXLabel(@""); [_usage setMaximumNumberOfLines:3]; [storage addArrangedSubview:_usage];
    [self refreshUsage];
    [self choices:@[@"",@"daily",@"weekly"] names:@[@"关闭",@"每天",@"每周"] key:@"auto_backup" label:@"自动备份" in:storage value:s[@"auto_backup"]];
    [self field:@"backup_keep" label:@"保留自动备份数" hint:@"1–100" in:storage value:s[@"backup_keep"]];
    [storage addArrangedSubview:TXStack(NO,@[TXButton(@"导出 ZIP…",self,@selector(backup:)),TXButton(@"恢复 ZIP…",self,@selector(restore:)),
         TXButton(@"回收空间",self,@selector(compact:)),TXButton(@"打开数据目录",self,@selector(folder:))])];
    NSStackView *about=[self page:@"版本"];
    [about addArrangedSubview:TXLabel([NSString stringWithFormat:@"TodoX %@ · macOS",TXCall(@"version",@{})])];
    [self toggle:@"auto_update" label:@"自动检查适用于本机的更新" in:about value:s[@"auto_update"]];
    [about addArrangedSubview:TXButton(@"检查更新",self,@selector(checkUpdate:))];
    [about addArrangedSubview:TXButton(@"查看 GitHub 版本与下载",self,@selector(releases:))];
    [about addArrangedSubview:TXButton(@"查看 CNB 镜像",self,@selector(mirror:))];
    _initialValues = [self controlValues];
    _initialStages = [self stages];
    return self;
}
- (void)updateSample:(id)sender {
    NSDictionary *s=@{@"ball_material":[(NSPopUpButton *)self.controls[@"ball_material"] selectedItem].representedObject,
        @"ball_eyes":[(NSPopUpButton *)self.controls[@"ball_eyes"] selectedItem].representedObject,
        @"ball_animations":TXBool([(NSButton *)self.controls[@"ball_animations"] state]==NSControlStateValueOn)};
    self.sample.settings=s;
    self.sample.alphaValue=MAX(1,MIN(100,self.controls[@"ball_opacity"].doubleValue))/100;
}
- (void)addStageID:(NSNumber *)identifier name:(NSString *)name {
    NSTextField *f=TXField(name,@"阶段名称"); NSButton *del=TXButton(@"移除",self,@selector(removeStage:));
    NSButton *up=TXButton(@"上移",self,@selector(moveStage:)); up.tag=-1;
    NSButton *down=TXButton(@"下移",self,@selector(moveStage:)); down.tag=1;
    TXWide(self.stageRows,TXStack(NO,@[f,up,down,del])); [self.stageIDs addObject:identifier ?: @0];
}
- (void)moveStage:(NSButton *)button {
    NSView *row=button.superview;
    NSInteger i=[self.stageRows.arrangedSubviews indexOfObject:row]; NSInteger dest=i+button.tag;
    if(i==NSNotFound || dest<0 || dest>=(NSInteger)self.stageIDs.count)return;
    [self.stageIDs exchangeObjectAtIndex:i withObjectAtIndex:dest];
    [self.stageRows removeArrangedSubview:row];[self.stageRows insertArrangedSubview:row atIndex:dest];
}
- (void)addStage:(id)sender { [self addStageID:@0 name:@""]; }
- (void)removeStage:(NSButton *)button {
    NSView *row=button.superview; NSUInteger i=[self.stageRows.arrangedSubviews indexOfObject:row];
    if(i==NSNotFound)return; [self.stageIDs removeObjectAtIndex:i]; [self.stageRows removeArrangedSubview:row]; [row removeFromSuperview];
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
- (NSArray *)stages {
    NSMutableArray *stages=[NSMutableArray new];
    for (NSUInteger i=0;i<self.stageIDs.count;i++) {
        NSStackView *row=(id)self.stageRows.arrangedSubviews[i]; NSTextField *name=(id)row.arrangedSubviews.firstObject;
        [stages addObject:@{@"ID":self.stageIDs[i],@"Name":name.stringValue}];
    }
    return stages;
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
    NSArray *stages=[self stages];
    NSMutableDictionary *args=[NSMutableDictionary new];
    if (patch.count) args[@"settings"]=patch;
    if (![stages isEqual:self.initialStages]) args[@"stages"]=stages;
    return args;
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
- (void)folder:(id)sender { [NSWorkspace.sharedWorkspace openURL:[NSURL fileURLWithPath:TXCall(@"dataDir",@{})]]; }
- (void)checkUpdate:(id)sender { TXCheckUpdate(YES); }
- (void)releases:(id)sender { [NSWorkspace.sharedWorkspace openURL:[NSURL URLWithString:@"https://github.com/Yuands9/todox/releases"]]; }
- (void)mirror:(id)sender { [NSWorkspace.sharedWorkspace openURL:[NSURL URLWithString:@"https://cnb.cool/yuands9/todox/-/releases"]]; }
- (void)buildAI:(NSDictionary *)settings {
    NSStackView *body=[self page:@"AI"]; body.spacing=5;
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
    self.protocol=TXPopup(@[@"chat/completions",@"responses",@"messages"],nil,NULL);
    [self row:self.protocol label:@"协议" body:body];
    self.auth=TXPopup(@[],nil,NULL);
    for(NSArray *p in @[@[@"自动",@""],@[@"Bearer",@"bearer"],@[@"X-API-Key",@"x-api-key"],@[@"无",@"none"]]) TXItem(self.auth,p[0],p[1]);
    [self row:self.auth label:@"认证" body:body];
    self.apiKey=[NSSecureTextField textFieldWithString:@""]; self.apiKey.placeholderString=@"留空沿用钥匙串中的密钥";
    [self row:self.apiKey label:@"API 密钥" body:body];
    self.headers=[NSSecureTextField textFieldWithString:@""]; self.headers.placeholderString=@"JSON 对象，留空沿用已有请求头";
    [self row:self.headers label:@"自定义请求头" body:body];
    self.cli=TXField(@"",@"完整路径，留空自动查找"); [self row:self.cli label:@"CLI 路径" body:body];
    self.direct=[NSButton checkboxWithTitle:@"直接连接（跳过系统代理）" target:nil action:NULL]; [body addArrangedSubview:self.direct];
    [body addArrangedSubview:TXStack(NO,@[TXButton(@"获取模型…",self,@selector(models:)),TXButton(@"保存并启用",self,@selector(saveProfile:)),TXButton(@"删除配置",self,@selector(deleteProfile:))])];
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
- (BOOL)windowShouldClose:(id)sender { return !self.busy; }
- (void)windowWillClose:(NSNotification *)notification { preferences=nil; }
@end
void TXShowSettings(void) {
    if (!preferences) preferences=[TXSettings new];
    [NSApp activateIgnoringOtherApps:YES]; [preferences.window makeKeyAndOrderFront:nil];
}
