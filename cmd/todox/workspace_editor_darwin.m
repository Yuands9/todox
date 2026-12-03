#import "workspace_ui_darwin.h"
#import <Quartz/Quartz.h>

@class TXEditor;
@interface TXEditorWindow : NSWindow
@property(nonatomic,weak) TXEditor *editor;
@end

@interface TXDropArea : NSView
@property(nonatomic,weak) TXEditor *editor;
@end

@interface TXEditorDateField : NSTextField
@end
@implementation TXEditorDateField
- (void)mouseDown:(NSEvent *)event {
    if (self.enabled) [self sendAction:self.action to:self.target];
}
@end

@interface TXEditor : NSObject <NSWindowDelegate,NSTableViewDataSource,NSTableViewDelegate,NSTextFieldDelegate>
@property TXEditorWindow *window;
@property NSDictionary *task;
@property NSArray *projects;
@property NSTextField *titleField, *source, *due, *scheduleLabel;
@property NSTextField *slotStart, *slotMinutes;
@property NSButton *applySchedule, *keepLiteral, *urgent, *aiButton;
@property NSPopUpButton *repeat, *project, *phase, *category;
@property NSArray<NSButton *> *repeatWeekdays;
@property NSTextField *repeatInterval;
@property NSStackView *repeatWeekdayRow, *repeatIntervalRow;
@property NSScrollView *notes, *input;
@property NSTabView *tabs;
@property NSMutableArray<NSMutableDictionary *> *steps;
@property NSMutableArray<NSDictionary *> *files;
@property NSTableView *stepTable, *fileTable, *reminderTable, *subtaskTable;
@property NSArray<NSDictionary *> *subtasks;
@property NSMutableArray<NSNumber *> *reminderTimes;
@property NSStackView *stateActions;
@property NSURL *tempDirectory, *previewDirectory;
@property NSDictionary *original;
@property NSString *literalTitle;
@property NSDictionary *parsed;
@property NSPanel *previewWindow;
@property QLPreviewView *preview;
@property NSNumber *aiJob;
@property NSOperation *aiWork;
@property BOOL saving;
- (void)addURLs:(NSArray<NSURL *> *)urls;
- (BOOL)pasteFiles;
@end

static TXEditor *editor;
static NSString *const stamp = @"yyyy-MM-dd HH:mm";

static NSArray *TXTaskReminderTimes(NSDictionary *task) {
    if ([task[@"Reminders"] isKindOfClass:NSArray.class]) return task[@"Reminders"];
    return [task[@"ReminderAt"] longLongValue] > 0 ? @[task[@"ReminderAt"]] : @[];
}

static NSStackView *TXEditorGroup(NSStackView *page, NSString *title, CGFloat height) {
    NSBox *box = [[NSBox alloc] initWithFrame:NSZeroRect];
    box.title = title;
    TXWide(page,box);
    [box.heightAnchor constraintEqualToConstant:height].active = YES;
    NSStackView *body = TXStack(YES,@[]);
    TXFill(box.contentView,body,5);
    return body;
}

@implementation TXEditorWindow
- (BOOL)performKeyEquivalent:(NSEvent *)e {
    NSEventModifierFlags flags = e.modifierFlags & NSEventModifierFlagDeviceIndependentFlagsMask;
    if (flags == NSEventModifierFlagCommand && [e.charactersIgnoringModifiers.lowercaseString isEqual:@"v"] && [self.editor pasteFiles]) return YES;
    return [super performKeyEquivalent:e];
}
@end
@implementation TXDropArea
- (NSDragOperation)draggingEntered:(id<NSDraggingInfo>)info {
    return [info.draggingPasteboard canReadObjectForClasses:@[NSURL.class] options:@{NSPasteboardURLReadingFileURLsOnlyKey:@YES}] ? NSDragOperationCopy : NSDragOperationNone;
}
- (BOOL)performDragOperation:(id<NSDraggingInfo>)info {
    NSArray *urls = [info.draggingPasteboard readObjectsForClasses:@[NSURL.class] options:@{NSPasteboardURLReadingFileURLsOnlyKey:@YES}];
    [self.editor addURLs:urls];
    return urls.count > 0;
}
@end

@implementation TXEditor
- (NSStackView *)tab:(NSString *)name on:(NSTabView *)tabs {
    NSTabViewItem *item = [[NSTabViewItem alloc] initWithIdentifier:name];
    item.label = name;
    item.view = [NSView new];
    [tabs addTabViewItem:item];
    NSStackView *body = TXStack(YES,@[]);
    body.distribution = NSStackViewDistributionGravityAreas;
    [item.view addSubview:body];
    body.translatesAutoresizingMaskIntoConstraints = NO;
    [NSLayoutConstraint activateConstraints:@[[body.topAnchor constraintEqualToAnchor:item.view.topAnchor constant:16],
        [body.leadingAnchor constraintEqualToAnchor:item.view.leadingAnchor constant:14],
        [body.trailingAnchor constraintEqualToAnchor:item.view.trailingAnchor constant:-14],
        [body.bottomAnchor constraintLessThanOrEqualToAnchor:item.view.bottomAnchor constant:-8]]];
    return body;
}
- (void)row:(NSString *)label field:(NSView *)field in:(NSStackView *)body {
    NSTextField *title = TXLabel(label);
    [title.widthAnchor constraintEqualToConstant:64].active = YES;
    NSStackView *row = TXStack(NO,@[title,field]);
    TXWide(body,row);
    [field setContentHuggingPriority:200 forOrientation:NSLayoutConstraintOrientationHorizontal];
}
- (NSTableView *)table:(NSString *)label container:(NSStackView *)body height:(CGFloat)height {
    NSTableView *table = [NSTableView new];
    table.accessibilityLabel = label;
    NSTableColumn *column = [[NSTableColumn alloc] initWithIdentifier:label];
    [table addTableColumn:column];
    table.headerView = nil;
    table.rowHeight = 29;
    table.delegate = self; table.dataSource = self;
    NSScrollView *scroll = [NSScrollView new];
    scroll.documentView = table; scroll.hasVerticalScroller = YES; scroll.borderType = NSBezelBorder;
    TXWide(body,scroll);
    [scroll.heightAnchor constraintEqualToConstant:height].active = YES;
    return table;
}
- (instancetype)initWithTask:(NSDictionary *)task {
    if (!(self = [super init])) return nil;
    self.task = task;
    self.reminderTimes = [TXTaskReminderTimes(task) mutableCopy];
    self.projects = TXItems(TXCall(@"projects",@{}));
    self.steps = [NSMutableArray new];
    for (NSDictionary *step in TXItems(task[@"Steps"])) [self.steps addObject:[step mutableCopy]];
    self.files = [TXItems(task[@"Attachments"]) mutableCopy];
    self.window = [[TXEditorWindow alloc] initWithContentRect:NSMakeRect(0,0,602,508)
        styleMask:NSWindowStyleMaskTitled|NSWindowStyleMaskClosable|NSWindowStyleMaskResizable
        backing:NSBackingStoreBuffered defer:NO];
    self.window.title = [task[@"ID"] longLongValue] ? @"编辑任务" : @"新建任务";
    if ([task[@"ParentID"] longLongValue]) self.window.title = [task[@"ID"] longLongValue] ? @"编辑子任务" : @"新建子任务";
    self.window.minSize = NSMakeSize(548,510);
    self.window.delegate = self; self.window.releasedWhenClosed = NO; self.window.editor = self;
    TXDropArea *drop = [TXDropArea new];
    self.window.contentView = drop; drop.editor = self;
    [drop registerForDraggedTypes:@[NSPasteboardTypeFileURL]];

    NSStackView *root = TXStack(YES,@[]); TXFill(drop,root,12);
    self.titleField = TXField(task[@"Title"],@"任务标题，例如 明天上午9点提醒我发送周报");
    self.titleField.font = [NSFont systemFontOfSize:18 weight:NSFontWeightMedium];
    self.titleField.delegate = self;
    TXWide(root,self.titleField);
    self.scheduleLabel = TXLabel(@"");
    self.applySchedule = TXButton(@"应用排期",self,@selector(applyDate:));
    self.keepLiteral = TXButton(@"保留原文",self,@selector(keepTitle:));
    NSStackView *parseRow = TXStack(NO,@[self.scheduleLabel,self.applySchedule,self.keepLiteral]);
    [root addArrangedSubview:parseRow];

    NSTabView *tabs = [NSTabView new]; self.tabs = tabs; TXWide(root,tabs);
    NSStackView *details = [self tab:@"详情" on:tabs];
    self.notes = TXTextArea(task[@"Notes"],106,@"任务备注");
    TXWide(details,self.notes);
    self.source = TXField(task[@"Source"],@"来源（选填）"); [self row:@"来源" field:self.source in:details];
    self.category = TXPopup(@[],nil,NULL);
    self.category.accessibilityLabel = @"任务分类";
    TXItem(self.category,@"未分类",@0);
    for (NSDictionary *category in TXItems(TXCall(@"categories",@{}))) TXCategoryMenuItem(self.category,category,category[@"ID"]);
    TXSelect(self.category,task[@"CategoryID"] ?: @0);
    [self row:@"任务分类" field:self.category in:details];
    self.urgent = [NSButton checkboxWithTitle:@"加急" target:nil action:NULL];
    self.urgent.state = [task[@"Urgent"] boolValue];
    [details addArrangedSubview:self.urgent];
    self.project = TXPopup(@[],self,@selector(projectChanged:)); TXItem(self.project,@"无项目",@0);
    for (NSDictionary *p in self.projects) TXItem(self.project,p[@"Name"],p[@"ID"]);
    TXSelect(self.project,task[@"ProjectID"] ?: @0);
    self.phase = TXPopup(@[],nil,NULL);
    [self projectChanged:nil]; TXSelect(self.phase,task[@"ProjectPhaseID"] ?: @0);
    [self row:@"项目归属" field:TXStack(NO,@[self.project,self.phase]) in:details];
    [self buildSchedule:tabs];

    NSStackView *steps = [self tab:@"步骤" on:tabs];
    self.stepTable = [self table:@"任务步骤" container:steps height:282];
    [steps addArrangedSubview:TXStack(NO,@[TXButton(@"添加步骤",self,@selector(addStep:)),TXButton(@"移除步骤",self,@selector(removeStep:))])];
    if ([task[@"ID"] longLongValue] && ![task[@"ProjectFollowUp"] boolValue]) [self buildSubtasks:tabs];
    NSStackView *files = [self tab:@"附件" on:tabs];
    self.fileTable = [self table:@"任务附件" container:files height:282];
    self.fileTable.target = self; self.fileTable.doubleAction = @selector(previewFile:);
    [files addArrangedSubview:TXStack(NO,@[TXButton(@"添加文件…",self,@selector(chooseFiles:)),TXButton(@"粘贴",self,@selector(paste:)),TXButton(@"预览",self,@selector(previewFile:)),TXButton(@"另存为…",self,@selector(exportFile:)),TXButton(@"移除",self,@selector(removeFile:))])];
    NSStackView *ai = [self tab:@"AI 整理" on:tabs];
    [ai addArrangedSubview:TXLabel(@"将文字或附件中的第一张图片发送到已配置的模型服务。")];
    self.input = TXTextArea(@"",110,@"待整理内容"); TXWide(ai,self.input);
    [ai addArrangedSubview:TXLabel(@"留空时使用当前标题和备注。整理结果可以在保存前修改。")];
    self.aiButton = TXButton(@"发送并整理",self,@selector(organize:)); [ai addArrangedSubview:self.aiButton];

    if ([task[@"ID"] longLongValue]) {
        NSStackView *state = [self tab:@"状态" on:tabs];
        self.stateActions = TXEditorGroup(state,@"当前状态",132);
        [self refreshStateActions];
        NSStackView *remove = TXEditorGroup(state,@"删除任务",60);
        NSButton *delete = TXIconButton(@"删除任务…",@"trash",self,@selector(deleteTask:));
        [remove addArrangedSubview:delete];
    }

    NSButton *save = TXIconButton(@"保存任务",@"checkmark",self,@selector(save:)); save.keyEquivalent = @"s"; save.keyEquivalentModifierMask = NSEventModifierFlagCommand;
    [root addArrangedSubview:TXStack(NO,@[save,TXButton(@"关闭",self,@selector(close:))])];
    [self updateParse]; self.original = [self values];
    [self.window center]; [self.window makeFirstResponder:self.titleField];
    return self;
}
- (void)buildSchedule:(NSTabView *)tabs {
    BOOL followUp = [self.task[@"ProjectFollowUp"] boolValue];
    NSStackView *schedule = [self tab:@"排期" on:tabs];
    self.due = [[TXEditorDateField alloc] initWithFrame:NSZeroRect];
    self.due.stringValue = TXString(self.task[@"Due"]);
    self.due.placeholderString = @"YYYY-MM-DD";
    self.due.accessibilityLabel = @"交付日期";
    self.due.target = self; self.due.action = @selector(pickDue:);
    self.due.editable = NO;
    self.due.bezeled = YES;
    self.due.bezelStyle = NSTextFieldRoundedBezel;
    self.repeat = TXPopup(@[@"不重复",@"每天",@"每周",@"工作日（周一至周五）",@"指定星期",@"每月",@"每隔 N 天"],self,@selector(repeatChanged:));
    [self.repeat selectItemAtIndex:[self.task[@"Repeat"] integerValue]];
    if (followUp) {
        self.project.enabled = NO; self.phase.enabled = NO; self.repeat.enabled = NO;
    } else {
        NSStackView *due = TXEditorGroup(schedule,@"交付日期",121);
        TXWide(due,TXStack(NO,@[self.due,TXIconButton(@"选择日期",@"calendar",self,@selector(pickDue:))]));
        [self.due.widthAnchor constraintGreaterThanOrEqualToConstant:165].active = YES;
        [self.due.heightAnchor constraintGreaterThanOrEqualToConstant:24].active = YES;
        NSMutableArray *dates = [NSMutableArray new];
        NSArray *labels = @[@"今天",@"明天",@"后天",@"一周后",@"两周后",@"清除日期"];
        NSArray *offsets = @[@0,@1,@2,@7,@14,@(-1)];
        for (NSUInteger i = 0; i < labels.count; i++) {
            NSButton *option = TXButton(labels[i],self,@selector(quickDue:));
            option.tag = [offsets[i] integerValue];
            [dates addObject:option];
        }
        [due addArrangedSubview:TXStack(NO,dates)];
        [self row:@"任务重复" field:self.repeat in:due];
        NSMutableArray<NSButton *> *weekdays = [NSMutableArray new];
        for (NSString *title in @[@"周一",@"周二",@"周三",@"周四",@"周五",@"周六",@"周日"]) {
            NSButton *day = [NSButton checkboxWithTitle:title target:nil action:NULL];
            day.state = ([self.task[@"RepeatDays"] integerValue] & (1 << weekdays.count)) != 0;
            [weekdays addObject:day];
        }
        self.repeatWeekdays = weekdays;
        self.repeatWeekdayRow = TXStack(NO,weekdays);
        self.repeatInterval = TXField([self.task[@"RepeatInterval"] integerValue] ? [self.task[@"RepeatInterval"] stringValue] : @"",@"天数（1–365）");
        self.repeatIntervalRow = TXStack(NO,@[TXLabel(@"每隔"),self.repeatInterval,TXLabel(@"天")]);
        [schedule addArrangedSubview:self.repeatWeekdayRow];
        [schedule addArrangedSubview:self.repeatIntervalRow];
        [self repeatChanged:nil];
    }
    if (!followUp) {
        self.slotStart = TXField(TXString(self.task[@"ScheduledAt"]),@"YYYY-MM-DD HH:MM"); self.slotStart.accessibilityLabel = @"时段开始时间";
        self.slotMinutes = TXField([self.task[@"DurationMinutes"] integerValue] ? [self.task[@"DurationMinutes"] stringValue] : @"",@"分钟");
        self.slotMinutes.accessibilityLabel = @"时长（分钟）";
        [self.slotStart.widthAnchor constraintGreaterThanOrEqualToConstant:144].active = YES;
        [self.slotMinutes.widthAnchor constraintGreaterThanOrEqualToConstant:58].active = YES;
        NSStackView *slot = TXStack(NO,@[self.slotStart,TXIconButton(@"选择开始时间",@"clock",self,@selector(pickSlot:)),
            self.slotMinutes,TXLabel(@"分钟"),TXButton(@"清除",self,@selector(clearSlot:))]);
        [self row:@"安排时段" field:slot in:schedule];
    }
    NSStackView *reminders = TXEditorGroup(schedule,followUp ? @"跟进时间" : @"提醒时间",followUp ? 155 : 166);
    self.reminderTable = [self table:@"提醒时间列表" container:reminders height:followUp ? 91 : 70];
    NSButton *add = TXIconButton(followUp ? @"设置跟进时间" : @"添加提醒",@"plus",self,@selector(addReminder:));
    [reminders addArrangedSubview:add];
    if (!followUp) {
        NSMutableArray *options = [NSMutableArray new];
        for (NSString *label in @[@"15 分钟后",@"1 小时后",@"明天 09:00",@"后天 09:00"]) {
            NSButton *option = TXButton(label,self,@selector(quickReminder:));
            option.tag = (NSInteger)options.count;
            [options addObject:option];
        }
        [reminders addArrangedSubview:TXStack(NO,options)];
    }
}
- (void)pickSlot:(id)sender {
    NSDateFormatter *format = TXFormatter(stamp);
    NSDate *initial = [format dateFromString:self.slotStart.stringValue];
    if (!initial && self.due.stringValue.length) initial = [format dateFromString:[self.due.stringValue stringByAppendingString:@" 09:00"]];
    NSDate *selected = TXPickDate(@"时段开始时间",initial,YES);
    if (selected) {
        self.slotStart.stringValue = [format stringFromDate:selected];
        if (!self.slotMinutes.stringValue.length) self.slotMinutes.stringValue = @"30";
    }
}
- (void)clearSlot:(id)sender { self.slotStart.stringValue = @""; self.slotMinutes.stringValue = @""; }
- (void)buildSubtasks:(NSTabView *)tabs {
    NSStackView *body = [self tab:@"子任务" on:tabs];
    if ([self.task[@"ParentID"] longLongValue]) {
        NSDictionary *parent = TXCall(@"taskSummary",@{@"id":self.task[@"ParentID"]});
        if ([parent[@"ID"] longLongValue]) {
            NSButton *open = TXButton([@"查看父任务 · " stringByAppendingString:TXString(parent[@"Title"])],self,@selector(openParent:));
            [body addArrangedSubview:open];
        } else [body addArrangedSubview:TXLabel(@"父任务已移入回收站")];
        return;
    }
    self.subtasks = TXItems(TXCall(@"subtasks",@{@"id":self.task[@"ID"]}));
    if (self.subtasks.count) {
        self.subtaskTable = [self table:@"子任务" container:body height:282];
        self.subtaskTable.target = self; self.subtaskTable.doubleAction = @selector(openSubtask:);
        [body addArrangedSubview:TXButton(@"编辑所选子任务",self,@selector(openSubtask:))];
    } else [body addArrangedSubview:TXLabel(@"暂无子任务")];
    [body addArrangedSubview:TXIconButton(@"添加子任务",@"plus",self,@selector(addSubtask:))];
}
- (void)openParent:(id)sender { TXEditTask(@{@"ID":self.task[@"ParentID"],@"section":@"子任务"}); }
- (void)openSubtask:(id)sender {
    NSInteger row = self.subtaskTable.selectedRow;
    if (row >= 0 && row < (NSInteger)self.subtasks.count) TXEditTask(self.subtasks[row]);
}
- (void)addSubtask:(id)sender {
    TXEditTask(@{@"ParentID":self.task[@"ID"],@"ProjectID":self.task[@"ProjectID"] ?: @0,
        @"ProjectPhaseID":self.task[@"ProjectPhaseID"] ?: @0,@"CategoryID":self.task[@"CategoryID"] ?: @0});
}
- (void)pickDue:(id)sender {
    NSDateFormatter *format = TXFormatter(@"yyyy-MM-dd");
    NSDate *date = TXPickDate(@"交付日期",[format dateFromString:self.due.stringValue],NO);
    if (date) { self.due.stringValue = [format stringFromDate:date]; [self updateParse]; }
}
- (void)quickDue:(NSButton *)sender {
    if (sender.tag < 0) {
        self.due.stringValue = @"";
    } else {
        NSDate *date = [NSCalendar.currentCalendar dateByAddingUnit:NSCalendarUnitDay value:sender.tag toDate:NSDate.date options:0];
        self.due.stringValue = [TXFormatter(@"yyyy-MM-dd") stringFromDate:date];
    }
    [self updateParse];
}
- (void)addReminder:(id)sender {
    [self pickReminderAt:[self.task[@"ProjectFollowUp"] boolValue] && self.reminderTimes.count ? 0 : -1];
}
- (void)editReminder:(NSButton *)sender {
    [self pickReminderAt:sender.tag];
}
- (void)pickReminderAt:(NSInteger)row {
    NSDate *initial = row >= 0 ? [NSDate dateWithTimeIntervalSince1970:self.reminderTimes[row].doubleValue] : nil;
    NSDate *date = TXPickDate(@"提醒时间",initial,YES);
    if (!date) return;
    if ([date timeIntervalSinceNow] <= 0 && ![date isEqualToDate:initial]) { TXWarn(@"提醒时间须晚于现在"); return; }
    [self setReminderDate:date row:row];
}
- (void)quickReminder:(NSButton *)sender {
    NSDate *now = NSDate.date;
    if (sender.tag < 2) {
        [self setReminderDate:[now dateByAddingTimeInterval:sender.tag == 0 ? 900 : 3600] row:-1];
        return;
    }
    NSCalendar *calendar = NSCalendar.currentCalendar;
    NSDate *day = [calendar dateByAddingUnit:NSCalendarUnitDay value:sender.tag-1 toDate:now options:0];
    [self setReminderDate:[calendar dateBySettingHour:9 minute:0 second:0 ofDate:day options:0] row:-1];
}
- (void)setReminderDate:(NSDate *)date row:(NSInteger)row {
    long long unixTime = (long long)date.timeIntervalSince1970;
    NSNumber *at = @(unixTime-unixTime%60);
    if (row >= 0) [self.reminderTimes removeObjectAtIndex:row];
    if (![self.reminderTimes containsObject:at]) [self.reminderTimes addObject:at];
    [self.reminderTimes sortUsingSelector:@selector(compare:)];
    [self.reminderTable reloadData]; [self updateParse];
}
- (void)removeReminder:(NSButton *)sender {
    NSInteger row = sender.tag;
    if (row >= 0) { [self.reminderTimes removeObjectAtIndex:row]; [self.reminderTable reloadData]; [self updateParse]; }
}
- (void)refreshStateActions {
    for (NSView *child in self.stateActions.arrangedSubviews) {
        [self.stateActions removeArrangedSubview:child];
        [child removeFromSuperview];
    }
    NSInteger state = [self.task[@"State"] integerValue];
    BOOL archived = [self.task[@"Archived"] boolValue];
    NSArray *stages = TXItems(TXCall(@"stages",@{}));
    TXTaskStatusLine *status = [TXTaskStatusLine line];
    [status showState:state detail:TXTaskDetail(self.task,stages)];
    [self.stateActions addArrangedSubview:status];
    if (!archived) {
        NSMutableArray *actions = [NSMutableArray new];
        NSInteger stage = -1;
        for (NSInteger index = 0; index < (NSInteger)stages.count; index++) {
            if ([stages[index][@"ID"] isEqual:self.task[@"StageID"]]) { stage = index; break; }
        }
        if (state == 0 || state == 3 || (state == 1 && stage + 1 < (NSInteger)stages.count)) {
            NSString *title = state == 0 ? @"开始任务" : state == 3 ? @"恢复进行" : @"下一阶段";
            NSInteger next = state == 1 ? stage + 1 : MAX(0,stage);
            NSButton *advance = TXIconButton(title,@"arrow.right",self,@selector(changeState:));
            advance.tag = 1;
            NSNumber *stageID = next < (NSInteger)stages.count ? stages[next][@"ID"] : @0;
            advance.identifier = stageID.stringValue;
            [actions addObject:advance];
        }
        if (state == 1 || state == 2) {
            NSInteger previous = state == 2 ? stage : stage - 1;
            NSButton *back = TXIconButton(@"退回一步",@"arrow.uturn.backward",self,@selector(changeState:));
            back.tag = previous < 0 ? 0 : 1;
            NSNumber *stageID = previous < 0 ? @0 : stages[previous][@"ID"];
            back.identifier = stageID.stringValue;
            [actions addObject:back];
        }
        if (state != 2) {
            NSButton *complete = TXIconButton(@"完成任务",@"checkmark",self,@selector(changeState:));
            complete.tag = 2;
            [actions addObject:complete];
        }
        if (state != 2 && state != 3) {
            NSButton *pause = TXIconButton(@"搁置任务",@"pause",self,@selector(changeState:));
            pause.tag = 3;
            [actions addObject:pause];
        }
        [self.stateActions addArrangedSubview:TXStack(NO,actions)];
    }
    [self.stateActions addArrangedSubview:TXIconButton(archived ? @"取消归档" : @"归档任务",@"archivebox",self,@selector(toggleArchive:))];
}
- (void)changeState:(NSButton *)sender {
    if (TXCall(@"state",@{@"id":self.task[@"ID"],@"state":@(sender.tag),@"stageID":@(sender.identifier.longLongValue)})) {
        [self reloadTaskState];
    }
}
- (void)toggleArchive:(id)sender {
    if (TXCall(@"archive",@{@"id":self.task[@"ID"],@"archived":TXBool(![self.task[@"Archived"] boolValue])})) {
        [self reloadTaskState];
    }
}
- (void)reloadTaskState {
    NSDictionary *latest = TXCall(@"task",@{@"id":self.task[@"ID"]});
    if (!latest) return;
    NSMutableDictionary *original = [self.task mutableCopy];
    for (NSString *key in @[@"State",@"StageID",@"Archived"]) original[key] = latest[key];
    self.task = original;
    [self refreshStateActions];
}
- (void)deleteTask:(id)sender {
    NSAlert *confirm = [NSAlert new];
    confirm.alertStyle = NSAlertStyleWarning;
    confirm.messageText = @"将任务、步骤和附件移入回收站？";
    [confirm addButtonWithTitle:@"取消"];
    NSButton *remove = [confirm addButtonWithTitle:@"确认删除"];
    remove.hasDestructiveAction = YES;
    if ([confirm runModal] == NSAlertSecondButtonReturn && TXCall(@"delete",@{@"id":self.task[@"ID"]})) {
        self.saving = YES;
        [self.window close];
    }
}
- (void)projectChanged:(id)sender {
    [self.phase removeAllItems]; TXItem(self.phase,@"整个项目",@0);
    for (NSDictionary *project in self.projects) {
        if (![project[@"ID"] isEqual:self.project.selectedItem.representedObject]) continue;
        NSNumber *current = nil;
        for (NSDictionary *p in TXItems(project[@"Phases"])) {
            TXItem(self.phase,p[@"Name"],p[@"ID"]);
            if (!current && ![p[@"CompletedAt"] longLongValue]) current = p[@"ID"];
        }
        if (sender && current) TXSelect(self.phase,current);
    }
}
- (void)controlTextDidChange:(NSNotification *)note {
    if (note.object == self.titleField) [self updateParse];
}
- (void)updateParse {
    self.parsed = nil;
    NSString *title = self.titleField.stringValue;
    if (![self.task[@"ID"] longLongValue] && ![self.task[@"ProjectFollowUp"] boolValue] && title.length && ![title isEqual:self.literalTitle]) {
        NSDictionary *entry = TXCall(@"parse",@{@"text":title});
        NSMutableArray *parts = [NSMutableArray new];
        if (TXString(entry[@"Due"]).length && !self.due.stringValue.length) [parts addObject:[@"交付 " stringByAppendingString:entry[@"Due"]]];
        if ([entry[@"ReminderAt"] doubleValue] && !self.reminderTimes.count) {
            [parts addObject:[TXFormatter(stamp) stringFromDate:[NSDate dateWithTimeIntervalSince1970:[entry[@"ReminderAt"] doubleValue]]]];
        }
        if (parts.count) {
            self.parsed = entry;
            self.scheduleLabel.stringValue = [parts componentsJoinedByString:@" · "];
        }
    }
    self.scheduleLabel.superview.hidden = !self.parsed;
}
- (void)applyDate:(id)sender {
    if (!self.parsed) return;
    self.titleField.stringValue = self.parsed[@"Title"];
    if (!self.due.stringValue.length) self.due.stringValue = TXString(self.parsed[@"Due"]);
    if (!self.reminderTimes.count && [self.parsed[@"ReminderAt"] longLongValue]) {
        [self.reminderTimes addObject:self.parsed[@"ReminderAt"]];
        [self.reminderTable reloadData];
    }
    [self updateParse];
}
- (void)keepTitle:(id)sender { self.literalTitle = self.titleField.stringValue; [self updateParse]; }
- (NSInteger)numberOfRowsInTableView:(NSTableView *)table {
    if ([table.accessibilityLabel isEqual:@"子任务"]) return self.subtasks.count;
    if ([table.accessibilityLabel isEqual:@"提醒时间列表"]) return self.reminderTimes.count;
    return table == self.stepTable ? self.steps.count : self.files.count;
}
- (NSView *)tableView:(NSTableView *)table viewForTableColumn:(NSTableColumn *)col row:(NSInteger)row {
    if ([table.accessibilityLabel isEqual:@"子任务"]) {
        NSDictionary *child = self.subtasks[row];
        NSString *due = TXString(child[@"Due"]);
        NSString *status = TXStates()[[child[@"State"] integerValue]];
        return TXLabel([NSString stringWithFormat:@"%@   %@%@",status,TXString(child[@"Title"]),due.length ? [@"   " stringByAppendingString:due] : @""]);
    }
    if ([table.accessibilityLabel isEqual:@"提醒时间列表"]) {
        NSString *value = [TXFormatter(stamp) stringFromDate:[NSDate dateWithTimeIntervalSince1970:self.reminderTimes[row].doubleValue]];
        NSButton *edit = TXIconButton(value,@"clock",self,@selector(editReminder:));
        edit.tag = row;
        if ([self.task[@"ProjectFollowUp"] boolValue]) return edit;
        NSButton *remove = TXIconButton(@"移除",@"minus",self,@selector(removeReminder:));
        remove.tag = row;
        return TXStack(NO,@[edit,remove]);
    }
    if (table == self.stepTable) {
        NSDictionary *step = self.steps[row];
        NSButton *done = [NSButton checkboxWithTitle:@"" target:self action:@selector(stepDone:)];
        done.state = [step[@"Done"] boolValue]; done.accessibilityLabel = @"完成步骤";
        NSTextField *title = TXField(step[@"Title"],@"步骤内容"); title.delegate = self;
        title.target = self; title.action = @selector(stepEdited:);
        title.identifier = @"stepTitle";
        return TXStack(NO,@[done,title]);
    }
    NSDictionary *f = self.files[row];
    return TXLabel([NSString stringWithFormat:@"%@    %@", f[@"Name"],[NSByteCountFormatter stringFromByteCount:[f[@"Size"] longLongValue] countStyle:NSByteCountFormatterCountStyleFile]]);
}
- (void)stepDone:(NSButton *)button {
    NSInteger row = [self.stepTable rowForView:button];
    if (row >= 0) self.steps[row][@"Done"] = TXBool(button.state == NSControlStateValueOn);
}
- (void)stepEdited:(NSTextField *)field {
    NSInteger row = [self.stepTable rowForView:field];
    if (row >= 0) self.steps[row][@"Title"] = field.stringValue;
}
- (void)controlTextDidEndEditing:(NSNotification *)note {
    NSTextField *field = note.object;
    if ([field.identifier isEqual:@"stepTitle"]) [self stepEdited:field];
}
- (void)addStep:(id)sender {
    [self.window makeFirstResponder:nil];
    [self.steps addObject:[@{@"Title":@"",@"Done":@NO,@"Position":@(-1)} mutableCopy]]; [self.stepTable reloadData];
    NSInteger row = self.steps.count-1; [self.stepTable scrollRowToVisible:row];
    [self.stepTable selectRowIndexes:[NSIndexSet indexSetWithIndex:row] byExtendingSelection:NO];
    NSStackView *stack = [self.stepTable viewAtColumn:0 row:row makeIfNecessary:YES];
    [self.window makeFirstResponder:stack.arrangedSubviews.lastObject];
}
- (void)removeStep:(id)sender {
    NSInteger row = self.stepTable.selectedRow;
    if (row >= 0) { [self.window makeFirstResponder:nil]; [self.steps removeObjectAtIndex:row]; [self.stepTable reloadData]; }
}
- (void)chooseFiles:(id)sender {
    NSOpenPanel *panel = [NSOpenPanel openPanel]; panel.allowsMultipleSelection = YES;
    if ([panel runModal] == NSModalResponseOK) [self addURLs:panel.URLs];
}
- (void)addURLs:(NSArray<NSURL *> *)urls {
    long long total = 0; for (NSDictionary *f in self.files) total += [f[@"Size"] longLongValue];
    NSMutableArray *added = [NSMutableArray new];
    for (NSURL *url in urls) {
        NSNumber *regular, *size;
        if (![url getResourceValue:&regular forKey:NSURLIsRegularFileKey error:nil] || !regular.boolValue ||
            ![url getResourceValue:&size forKey:NSURLFileSizeKey error:nil]) { TXWarn(@"请选择可读取的文件"); return; }
        if (size.longLongValue > (25LL<<20) || total + size.longLongValue > (100LL<<20)) { TXWarn(@"单个附件最多 25 MB，每项任务合计最多 100 MB"); return; }
        total += size.longLongValue;
        [added addObject:@{@"Name":url.lastPathComponent,@"Size":size,@"path":url.path}];
    }
    [self.files addObjectsFromArray:added]; [self.fileTable reloadData];
}
- (NSURL *)temporaryURL:(NSString *)name {
    NSError *error;
    NSFileManager *fm = NSFileManager.defaultManager;
    if (!self.tempDirectory) {
        NSString *path = TXCall(@"draftDirectory",@{});
        if (!path.length) return nil;
        NSURL *dir = [NSURL fileURLWithPath:path isDirectory:YES];
        if (![fm createDirectoryAtURL:dir withIntermediateDirectories:YES attributes:@{NSFilePosixPermissions:@0700} error:&error]) { TXWarn(error.localizedDescription); return nil; }
        self.tempDirectory = dir;
    }
    NSURL *dir = [self.tempDirectory URLByAppendingPathComponent:NSUUID.UUID.UUIDString isDirectory:YES];
    if (![fm createDirectoryAtURL:dir withIntermediateDirectories:NO attributes:nil error:&error]) { TXWarn(error.localizedDescription); return nil; }
    NSString *safe = name.lastPathComponent;
    if (!safe.length || [safe isEqual:@".."] || [safe isEqual:@"."] || [safe isEqual:@"/"]) safe = @"附件";
    return [dir URLByAppendingPathComponent:safe];
}
- (BOOL)pasteFiles {
    NSPasteboard *pb = NSPasteboard.generalPasteboard;
    NSArray *urls = [pb readObjectsForClasses:@[NSURL.class] options:@{NSPasteboardURLReadingFileURLsOnlyKey:@YES}];
    if (urls.count) { [self addURLs:urls]; return YES; }
    NSString *type = [pb availableTypeFromArray:@[NSPasteboardTypePNG,NSPasteboardTypeTIFF]];
    if (!type) return NO;
    NSData *bytes = [pb dataForType:type];
    if (!bytes.length || bytes.length > (25<<20)) { TXWarn(@"截图为空或超过 25 MB"); return YES; }
    NSURL *url = [self temporaryURL:([type isEqual:NSPasteboardTypePNG] ? @"截图.png" : @"截图.tiff")];
    NSError *err;
    if (url && [bytes writeToURL:url options:NSDataWritingAtomic error:&err]) {
        NSUInteger old = self.files.count; [self addURLs:@[url]];
        if (old == self.files.count) [NSFileManager.defaultManager removeItemAtURL:url.URLByDeletingLastPathComponent error:nil];
    } else if (err) TXWarn(err.localizedDescription);
    return YES;
}
- (void)paste:(id)sender { if (![self pasteFiles]) TXWarn(@"剪贴板中没有图片或文件"); }
- (void)removeFile:(id)sender {
    NSInteger idx = self.fileTable.selectedRow;
    if (idx < 0) return;
    NSString *path = self.files[idx][@"path"];
    // Screenshot files belong to this draft. User-selected source files are never removed.
    if (self.tempDirectory && [path.stringByDeletingLastPathComponent.stringByDeletingLastPathComponent isEqual:self.tempDirectory.path])
        [NSFileManager.defaultManager removeItemAtPath:path.stringByDeletingLastPathComponent error:nil];
    [self.files removeObjectAtIndex:idx]; [self.fileTable reloadData];
}
- (BOOL)writeFile:(NSDictionary *)f to:(NSURL *)url {
    NSDictionary *args = f[@"path"]
        ? @{@"sourcePath":f[@"path"],@"path":url.path}
        : @{@"id":self.task[@"ID"],@"attachmentID":f[@"ID"],@"path":url.path};
    return TXCall(@"exportAttachment",args) != nil;
}
- (void)exportFile:(id)sender {
    if (self.fileTable.selectedRow < 0) return;
    NSDictionary *f = self.files[self.fileTable.selectedRow];
    NSSavePanel *save = [NSSavePanel savePanel]; save.nameFieldStringValue = [f[@"Name"] lastPathComponent];
    if ([save runModal] == NSModalResponseOK) [self writeFile:f to:save.URL];
}
- (void)previewFile:(id)sender {
    if (self.fileTable.selectedRow < 0) return;
    NSDictionary *f = self.files[self.fileTable.selectedRow];
    self.preview.previewItem = nil; [self.preview close]; self.preview = nil;
    if (self.previewDirectory) [NSFileManager.defaultManager removeItemAtURL:self.previewDirectory error:nil];
    self.previewDirectory = nil;
    NSURL *url;
    if (f[@"path"]) url = [NSURL fileURLWithPath:f[@"path"]];
    else {
        url = [self temporaryURL:f[@"Name"]];
        if (!url) return;
        self.previewDirectory = url.URLByDeletingLastPathComponent;
        if (![self writeFile:f to:url]) return;
    }
    if (!self.previewWindow) {
        self.previewWindow = [[NSPanel alloc] initWithContentRect:NSMakeRect(0,0,640,500) styleMask:NSWindowStyleMaskTitled|NSWindowStyleMaskClosable|NSWindowStyleMaskResizable backing:NSBackingStoreBuffered defer:NO];
        self.previewWindow.releasedWhenClosed = NO; [self.previewWindow center];
        self.previewWindow.delegate = self;
    }
    self.preview = [[QLPreviewView alloc] initWithFrame:self.previewWindow.contentView.bounds style:QLPreviewViewStyleNormal];
    self.preview.autostarts = YES; self.preview.previewItem = url;
    self.previewWindow.contentView = self.preview;
    self.previewWindow.title = f[@"Name"]; [self.previewWindow makeKeyAndOrderFront:nil];
}
- (void)organize:(id)sender {
    if (self.aiJob) return;
    NSString *text = ((NSTextView *)self.input.documentView).string;
    NSMutableDictionary *args = [NSMutableDictionary new];
    if (!text.length) {
        text = [NSString stringWithFormat:@"%@\n%@",self.titleField.stringValue,((NSTextView *)self.notes.documentView).string];
        for (NSDictionary *f in self.files) {
            if (![@[@"jpg",@"jpeg",@"png",@"gif",@"bmp",@"webp",@"tif",@"tiff",@"heic"] containsObject:[f[@"Name"] pathExtension].lowercaseString]) continue;
            if (f[@"path"]) args[@"path"] = f[@"path"];
            else { args[@"id"] = self.task[@"ID"]; args[@"attachmentID"] = f[@"ID"]; }
            break;
        }
    }
    args[@"text"] = [text copy];
    self.aiJob = TXCall(@"beginOrganize",@{});
    if (!self.aiJob) return;
    args[@"jobID"] = self.aiJob;
    self.aiButton.enabled = NO; self.aiButton.title = @"正在整理…";
    __weak TXEditor *weak = self;
    // Vision can finish its current image after cancellation. Keep image
    // decoding serial even when an editor is closed and immediately reopened.
    static NSOperationQueue *queue;
    static dispatch_once_t once;
    dispatch_once(&once,^{ queue = [NSOperationQueue new]; queue.maxConcurrentOperationCount = 1; });
    self.aiWork = [NSBlockOperation blockOperationWithBlock:^{
        NSDictionary *draft = TXCall(@"organize",args);
        dispatch_async(dispatch_get_main_queue(), ^{
            TXEditor *active = weak;
            if (!active || active != editor) return;
            TXCall(@"cancelOrganize",@{@"jobID":active.aiJob}); active.aiJob = nil; active.aiWork = nil;
            active.aiButton.enabled = YES; active.aiButton.title = @"发送并整理";
            if (!draft) return;
            if (!active.titleField.stringValue.length) active.titleField.stringValue = TXString(draft[@"Title"]);
            NSTextView *notes = (NSTextView *)active.notes.documentView;
            if (!notes.string.length) notes.string = TXString(draft[@"Notes"]);
            if (!active.source.stringValue.length) active.source.stringValue = TXString(draft[@"Source"]);
            if (!active.due.stringValue.length) active.due.stringValue = TXString(draft[@"Due"]);
            if (!active.steps.count) {
                for (NSDictionary *step in TXItems(draft[@"Steps"])) {
                    NSMutableDictionary *newStep=[step mutableCopy]; newStep[@"Position"]=@(-1);
                    [active.steps addObject:newStep];
                }
                [active.stepTable reloadData];
            }
            [active updateParse]; TXWarn(@"已整理，可修改草稿后保存。");
        });
    }];
    [queue addOperation:self.aiWork];
}
- (void)repeatChanged:(id)sender {
    self.repeatWeekdayRow.hidden = self.repeat.indexOfSelectedItem != 4;
    self.repeatIntervalRow.hidden = self.repeat.indexOfSelectedItem != 6;
}
- (NSDictionary *)values {
    NSInteger weekdays = 0;
    for (NSUInteger i = 0; i < self.repeatWeekdays.count; i++) if (self.repeatWeekdays[i].state == NSControlStateValueOn) weekdays |= 1 << i;
    NSString *intervalText = [self.repeatInterval.stringValue stringByTrimmingCharactersInSet:NSCharacterSet.whitespaceCharacterSet];
    NSInteger interval = [intervalText rangeOfCharacterFromSet:NSCharacterSet.decimalDigitCharacterSet.invertedSet].location == NSNotFound ? intervalText.integerValue : 0;
    NSString *minutes = [self.slotMinutes.stringValue stringByTrimmingCharactersInSet:NSCharacterSet.whitespaceCharacterSet] ?: @"";
    return @{@"Title":self.titleField.stringValue,@"Notes":[((NSTextView *)self.notes.documentView).string copy],
        @"Source":self.source.stringValue,@"Due":self.due.stringValue,@"Reminders":[self.reminderTimes copy],
        @"ScheduledAt":self.slotStart.stringValue ?: @"",@"DurationMinutes":@(minutes.integerValue),@"SlotMinutesText":minutes,
        @"Repeat":@(self.repeat.indexOfSelectedItem),@"RepeatDays":@(weekdays),@"RepeatInterval":@(interval),@"Urgent":TXBool(self.urgent.state==NSControlStateValueOn),
        @"CategoryID":self.category.selectedItem.representedObject ?: @0,
        @"ProjectID":self.project.selectedItem.representedObject ?: @0,@"ProjectPhaseID":self.phase.selectedItem.representedObject ?: @0,
        @"Steps":[[NSArray alloc] initWithArray:self.steps copyItems:YES],@"files":[self.files copy]};
}
- (void)save:(id)sender {
    [self.window makeFirstResponder:nil];
    [self updateParse]; if (self.parsed) [self applyDate:nil];
    NSMutableDictionary *task = [self.task mutableCopy];
    [task addEntriesFromDictionary:[self values]]; [task removeObjectForKey:@"files"];
    NSString *minutes = task[@"SlotMinutesText"];
    [task removeObjectForKey:@"SlotMinutesText"];
    if (minutes.length && ([minutes rangeOfCharacterFromSet:NSCharacterSet.decimalDigitCharacterSet.invertedSet].location != NSNotFound || minutes.integerValue < 1)) {
        TXWarn(@"请填写有效的时段分钟数"); return;
    }
    NSMutableArray *kept = [NSMutableArray new], *paths = [NSMutableArray new];
    for (NSDictionary *f in self.files) {
        if (f[@"path"]) [paths addObject:f[@"path"]]; else [kept addObject:f];
    }
    task[@"Attachments"] = kept;
    if ([task[@"ID"] longLongValue]) {
        // List actions can update the same task while this editor is open.
        NSDictionary *latest = TXCall(@"task",@{@"id":task[@"ID"]});
        if (!latest) return;
        for (NSString *key in @[@"Urgent",@"Due",@"CategoryID"]) {
            if (latest[key] && [task[key] isEqual:self.original[key]]) task[key] = latest[key];
        }
        if ([task[@"Reminders"] isEqual:self.original[@"Reminders"]]) task[@"Reminders"] = TXTaskReminderTimes(latest);
        NSMutableDictionary *statuses = [NSMutableDictionary new];
        for (NSDictionary *step in TXItems(latest[@"Steps"])) if (step[@"Position"]) statuses[step[@"Position"]] = step[@"Done"];
        NSMutableDictionary *originalDone = [NSMutableDictionary new];
        for (NSDictionary *step in TXItems(self.task[@"Steps"])) if (step[@"Position"]) originalDone[step[@"Position"]] = step[@"Done"];
        NSMutableArray *merged = [NSMutableArray new];
        for (NSDictionary *step in self.steps) {
            NSNumber *position = step[@"Position"];
            if (position && statuses[position] && [step[@"Done"] isEqual:originalDone[position]]) {
                NSMutableDictionary *updated = [step mutableCopy]; updated[@"Done"] = statuses[position]; [merged addObject:updated];
            } else [merged addObject:step];
        }
        task[@"Steps"] = merged;
    }
    if (TXCall(@"saveTask",@{@"task":task,@"paths":paths})) {
        self.saving = YES; [self.window close];
    }
}
- (void)close:(id)sender { [self.window performClose:nil]; }
- (BOOL)windowShouldClose:(NSWindow *)window {
    if (window != self.window || self.saving) return YES;
    [window makeFirstResponder:nil];
    if ([[self values] isEqual:self.original] && !((NSTextView *)self.input.documentView).string.length && !self.aiJob) return YES;
    NSAlert *ask = [NSAlert new]; ask.messageText = @"放弃未保存的任务修改？";
    [ask addButtonWithTitle:@"继续编辑"]; [ask addButtonWithTitle:@"放弃修改"];
    return [ask runModal] == NSAlertSecondButtonReturn;
}
- (void)windowWillClose:(NSNotification *)n {
    if (n.object == self.previewWindow) {
        self.preview.previewItem = nil; [self.preview close]; self.preview = nil; self.previewWindow = nil;
        if (self.previewDirectory) [NSFileManager.defaultManager removeItemAtURL:self.previewDirectory error:nil];
        self.previewDirectory = nil; return;
    }
    if (self.aiJob) {
        [self.aiWork cancel]; self.aiWork = nil;
        TXCall(@"cancelOrganize",@{@"jobID":self.aiJob}); self.aiJob = nil;
    }
    [self.previewWindow close];
    if (self.tempDirectory) [NSFileManager.defaultManager removeItemAtURL:self.tempDirectory error:nil];
    editor = nil;
}
@end

void TXEditTask(NSDictionary *draft) {
    if (TXRestoreInProgress()) { TXWarn(@"正在恢复备份，请在完成后打开任务。"); return; }
    NSString *section = draft[@"section"];
    if (editor) {
        BOOL same = [draft[@"ID"] longLongValue] && [editor.task[@"ID"] isEqual:draft[@"ID"]];
        if (!same && ![editor windowShouldClose:editor.window]) { [editor.window makeKeyAndOrderFront:nil]; return; }
        if (!same) [editor.window close];
    }
    if (!editor) {
        if ([draft[@"ID"] longLongValue]) {
            draft = TXCall(@"task",@{@"id":draft[@"ID"]});
            if (!draft) return;
        }
        editor = [[TXEditor alloc] initWithTask:draft ?: @{}];
    }
    if (section && [editor.tabs indexOfTabViewItemWithIdentifier:section] != NSNotFound) [editor.tabs selectTabViewItemWithIdentifier:section];
    [NSApp activateIgnoringOtherApps:YES]; [editor.window makeKeyAndOrderFront:nil];
}

BOOL TXCloseTaskEditor(void) {
    if (!editor) return YES;
    if (![editor windowShouldClose:editor.window]) return NO;
    [editor.window close];
    return YES;
}
