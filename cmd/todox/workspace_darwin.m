#import "workspace_ui_darwin.h"

static NSString *const taskPasteboard = @"org.todox.schedule-task";

@interface TXRows : NSTableView <NSTableViewDataSource,NSTableViewDelegate>
@property NSArray<NSDictionary *> *records;
@property(copy) void (^openRecord)(NSDictionary *);
@property(copy) NSMenu *(^actions)(NSDictionary *);
@property BOOL draggableTasks;
@property BOOL taskRows;
@end
@implementation TXRows
- (NSInteger)numberOfRowsInTableView:(NSTableView *)table { return self.records.count; }
- (BOOL)tableView:(NSTableView *)table isGroupRow:(NSInteger)row { return self.records[row][@"group"] != nil; }
- (BOOL)tableView:(NSTableView *)table shouldSelectRow:(NSInteger)row { return !self.records[row][@"group"]; }
- (NSView *)tableView:(NSTableView *)table viewForTableColumn:(NSTableColumn *)column row:(NSInteger)row {
    NSDictionary *entry = self.records[row]; NSString *key = column.identifier;
    BOOL inlineTitle = self.tableColumns.count == 1 && [key isEqual:@"Title"];
    if (self.taskRows && entry[@"State"] && ([key isEqual:@"Status"] || inlineTitle) && !entry[@"group"]) {
        TXTaskStatusLine *line = [self makeViewWithIdentifier:@"taskStatus" owner:nil];
        if (!line) { line = [TXTaskStatusLine line]; line.identifier=@"taskStatus"; }
        [line showState:[entry[@"State"] integerValue] detail:inlineTitle ? entry[@"Title"] : entry[@"Status"]];
        if (inlineTitle) {
            line.detail.attributedStringValue=TXCategorizedTitle(entry[@"Title"],entry[@"TaskCategory"],[NSFont systemFontOfSize:13],
                [entry[@"Urgent"] boolValue] ? NSColor.systemRedColor : NSColor.labelColor);
        }
        line.toolTip=entry[@"TaskCategory"] ? [@"分类 · " stringByAppendingString:entry[@"TaskCategory"][@"Name"]] : nil;
        return line;
    }
    NSTextField *cell = [self makeViewWithIdentifier:@"value" owner:nil];
    if (!cell) { cell = TXLabel(@""); cell.identifier = @"value"; cell.lineBreakMode = NSLineBreakByTruncatingTail; }
    NSString *value = entry[@"group"] ?: TXString(key ? entry[key] : nil);
    cell.stringValue = value; cell.toolTip = entry[@"Notes"] ?: value;
    cell.font = entry[@"group"] ? [NSFont boldSystemFontOfSize:12] : [NSFont systemFontOfSize:13];
    cell.textColor = [key isEqual:@"Title"] && [entry[@"Urgent"] boolValue] ? NSColor.systemRedColor : NSColor.labelColor;
    if ([key isEqual:@"Title"] && entry[@"TaskCategory"]) {
        cell.attributedStringValue=TXCategorizedTitle(value,entry[@"TaskCategory"],cell.font,cell.textColor);
        cell.toolTip=[@"分类 · " stringByAppendingString:entry[@"TaskCategory"][@"Name"]];
    }
    return cell;
}
- (void)open:(id)sender {
    NSInteger row = self.clickedRow;
    if (row >= 0 && self.openRecord && !self.records[row][@"group"]) self.openRecord(self.records[row]);
}
- (NSMenu *)menuForEvent:(NSEvent *)event {
    NSInteger row = [self rowAtPoint:[self convertPoint:event.locationInWindow fromView:nil]];
    if (row < 0 || !self.actions || self.records[row][@"group"]) return nil;
    [self selectRowIndexes:[NSIndexSet indexSetWithIndex:row] byExtendingSelection:NO];
    return self.actions(self.records[row]);
}
- (id<NSPasteboardWriting>)tableView:(NSTableView *)table pasteboardWriterForRow:(NSInteger)row {
    NSDictionary *task = self.records[row];
    if (!self.draggableTasks || !task[@"ID"] || [task[@"State"] integerValue] == 2 || [task[@"Archived"] boolValue]) return nil;
    NSPasteboardItem *item = [NSPasteboardItem new];
    [item setString:[task[@"ID"] stringValue] forType:taskPasteboard]; return item;
}
@end
@interface TXDay : NSButton
@property NSString *date;
@property(copy) void (^drop)(NSNumber *,NSString *);
@end
@implementation TXDay
- (NSDragOperation)draggingEntered:(id<NSDraggingInfo>)sender {
    return [sender.draggingPasteboard availableTypeFromArray:@[taskPasteboard]] ? NSDragOperationMove : NSDragOperationNone;
}
- (BOOL)performDragOperation:(id<NSDraggingInfo>)sender {
    NSNumber *ident = @([[sender.draggingPasteboard stringForType:taskPasteboard] longLongValue]);
    if (!ident.longLongValue || !self.drop) return NO;
    self.drop(ident,self.date); return YES;
}
@end

@interface TXWorkbench : NSObject <NSWindowDelegate,NSSearchFieldDelegate>
@property NSWindow *window;
@property NSSegmentedControl *tabs;
@property NSSearchField *search;
@property NSPopUpButton *filter,*source;
@property NSButton *add;
@property NSStackView *filters;
@property NSView *body;
@property NSArray *tasks,*stages,*projects,*categories;
@property NSNumber *categoryFilter;
@property BOOL sidebarCollapsed;
@property BOOL showingTrash;
@property BOOL calendarWeek;
@property BOOL suggestionsOpen, calendarLoading, calendarForceRefresh;
@property NSUInteger calendarGeneration;
@property NSString *agendaDay;
@property NSDate *agendaTime;
@property NSDictionary *agenda;
@property BOOL advancedFilterOpen;
@property NSDictionary *advancedFilter;
@property NSArray *savedTaskFilters;
@property NSArray *filterProjects;
@property NSPopUpButton *filterProject, *filterDue;
@property NSDictionary *settings;
@property TXRows *primary;
@property NSArray<TXRows *> *boards;
@property NSString *month;
@property NSString *day;
@property NSDictionary *lastSchedule;
@property NSNumber *projectID;
@property NSInteger projectTab;
@property NSMutableArray<NSNumber *> *eventPages;
@property NSScrollView *phaseNames;
@property NSString *today;
@property NSDateFormatter *dayFormat;
@end
NSDictionary *TXListFilters;
static TXWorkbench *bench;
static NSWindow *workbenchWindow;

@implementation TXWorkbench
- (instancetype)init {
    if (!(self = [super init])) return nil;
    self.dayFormat = TXFormatter(@"yyyy-MM-dd"); self.day = [self.dayFormat stringFromDate:NSDate.date];
    self.month = [[self.day substringToIndex:7] stringByAppendingString:@"-01"];
    self.eventPages = [NSMutableArray arrayWithObject:@0];
    if (!workbenchWindow) {
        workbenchWindow = [[NSWindow alloc] initWithContentRect:NSMakeRect(0,0,960,600)
            styleMask:NSWindowStyleMaskTitled|NSWindowStyleMaskClosable|NSWindowStyleMaskMiniaturizable|NSWindowStyleMaskResizable
            backing:NSBackingStoreBuffered defer:NO];
        workbenchWindow.title = @"TodoX · 工作台";
        workbenchWindow.minSize = NSMakeSize(820,510);
        workbenchWindow.releasedWhenClosed = NO;
        [workbenchWindow center];
        [workbenchWindow setFrameAutosaveName:@"TodoX 工作台"];
    }
    self.window = workbenchWindow;
    self.window.delegate = self;
    self.window.contentView = [NSView new];
    NSStackView *root = TXStack(YES,@[]); TXFill(self.window.contentView,root,16);
    self.tabs = [NSSegmentedControl segmentedControlWithLabels:@[@"列表",@"看板",@"日历",@"记录",@"项目"] trackingMode:NSSegmentSwitchTrackingSelectOne target:self action:@selector(tabChanged:)];
    self.tabs.selectedSegment = 0; self.tabs.segmentStyle = NSSegmentStyleTexturedRounded;
    self.tabs.controlSize = NSControlSizeLarge;
    self.tabs.segmentDistribution = NSSegmentDistributionFillEqually;
    [self.tabs setContentHuggingPriority:NSLayoutPriorityDefaultLow - 1 forOrientation:NSLayoutConstraintOrientationHorizontal];
    self.add = TXIconButton(@"新建任务",@"plus",self,@selector(add:));
    self.add.controlSize = NSControlSizeLarge;
    NSStackView *toolbar = TXStack(NO,@[self.tabs,self.add,TXButton(self.window.level == NSNormalWindowLevel ? @"置顶" : @"取消置顶",self,@selector(pin:)),TXButton(@"快捷面板",self,@selector(quick:)),TXButton(@"设置",self,@selector(settings:))]);
    toolbar.distribution = NSStackViewDistributionFill;
    TXWide(root,toolbar);
    self.search = [NSSearchField new]; self.search.delegate = self;
    self.search.controlSize = NSControlSizeLarge;
    self.search.font = [NSFont systemFontOfSize:15];
    self.search.placeholderString = @"搜索待办…";
    self.search.accessibilityLabel = @"搜索待办";
    self.search.toolTip = @"搜索标题、备注、来源或拼音";
    self.search.stringValue = TXListFilters[@"query"] ?: @"";
    self.filter = TXCategoryPopup(self,@selector(changeStatusFilter:));
    self.filter.controlSize = NSControlSizeLarge;
    self.source = TXPopup(@[],self,@selector(rebuild:));
    self.filters = TXStack(NO,@[self.filter,self.search,self.source]);
    self.filters.spacing = 12;
    self.filters.distribution = NSStackViewDistributionFill;
    [self.search setContentHuggingPriority:NSLayoutPriorityDefaultLow forOrientation:NSLayoutConstraintOrientationHorizontal];
    TXWide(root,self.filters);
    [NSLayoutConstraint activateConstraints:@[
        [self.filter.widthAnchor constraintEqualToConstant:112],
        [self.search.widthAnchor constraintGreaterThanOrEqualToConstant:136],
        [self.search.heightAnchor constraintGreaterThanOrEqualToConstant:38],
        [self.source.widthAnchor constraintEqualToConstant:110]
    ]];
    TXWide(root,TXReminderBanner(NO));
    self.body = [NSView new]; TXWide(root,self.body);
    [NSNotificationCenter.defaultCenter addObserver:self selector:@selector(changed:) name:@"TXChanged" object:nil];
    for (NSNotificationName name in @[NSCalendarDayChangedNotification, NSSystemTimeZoneDidChangeNotification, NSSystemClockDidChangeNotification])
        [NSNotificationCenter.defaultCenter addObserver:self selector:@selector(clockChanged:) name:name object:nil];
    [NSWorkspace.sharedWorkspace.notificationCenter addObserver:self selector:@selector(clockChanged:) name:NSWorkspaceDidWakeNotification object:nil];
    [self refresh];
    return self;
}
- (void)pin:(NSButton *)sender {
    BOOL pin = self.window.level == NSNormalWindowLevel;
    self.window.level = pin ? NSFloatingWindowLevel : NSNormalWindowLevel; sender.title = pin ? @"取消置顶" : @"置顶";
}
- (void)quick:(id)sender { TXShowQuick(); }
- (void)settings:(id)sender { TXShowSettings(); }
- (void)tabChanged:(id)sender { [self refresh]; }
- (void)controlTextDidChange:(NSNotification *)n {
    [NSObject cancelPreviousPerformRequestsWithTarget:self selector:@selector(refreshTaskResults) object:nil];
    [self performSelector:@selector(refreshTaskResults) withObject:nil afterDelay:0.13];
}
- (void)changed:(NSNotification *)note {
    if (note.object && ![note.object isKindOfClass:NSString.class]) return;
    [NSObject cancelPreviousPerformRequestsWithTarget:self selector:@selector(refresh) object:nil];
    if ([note.object isEqual:@"restore"]) {
        self.lastSchedule = nil;
        self.agendaDay = nil; self.agenda = nil; self.calendarGeneration++;
        self.projectID = nil;
        self.projectTab = 0;
        self.eventPages = [NSMutableArray arrayWithObject:@0];
        [self refresh];
        return;
    }
    [self performSelector:@selector(refresh) withObject:nil afterDelay:0];
}
- (void)clockChanged:(NSNotification *)note {
    self.dayFormat = TXFormatter(@"yyyy-MM-dd");
    self.agendaDay = nil; self.agenda = nil; self.calendarGeneration++;
    [self changed:nil];
}
- (void)windowWillClose:(NSNotification *)n {
    [NSNotificationCenter.defaultCenter removeObserver:self];
    [NSWorkspace.sharedWorkspace.notificationCenter removeObserver:self];
    [NSObject cancelPreviousPerformRequestsWithTarget:self];
    [self.window makeFirstResponder:nil];
    TXRememberFilters(self.search,self.filter,self.source);
    self.window.delegate = nil;
    self.window.contentView = nil;
    bench = nil;
}
- (void)refresh {
    [NSObject cancelPreviousPerformRequestsWithTarget:self selector:@selector(refreshTaskResults) object:nil];
    self.savedTaskFilters = TXItems(TXCall(@"taskFilters",@{}));
    self.stages = TXItems(TXCall(@"stages",@{})); self.settings = TXCall(@"settings",@{});
    self.categories = TXItems(TXCall(@"categories",@{}));
    if (!TXFindCategory(self.categories,self.categoryFilter)) self.categoryFilter = @0;
    if (self.tabs.selectedSegment == 4) self.projects = TXItems(TXCall(@"projects",@{})); else self.projects = @[];
    self.filterProjects = self.tabs.selectedSegment == 0 && self.advancedFilterOpen ? TXItems(TXCall(@"projects",@{})) : @[];
    TXLoadSources(self.source);
    [self refreshTaskResults];
}
- (void)refreshTaskResults {
    self.today = [self.dayFormat stringFromDate:NSDate.date];
    self.tasks = TXItems(TXCall(@"tasks",@{@"query":self.tabs.selectedSegment == 4 ? @"" : self.search.stringValue,
        @"view":self.tabs.selectedSegment == 0 ? self.advancedFilter ?: @{} : @{}}));
    [self rebuild:nil];
}
- (BOOL)visible:(NSDictionary *)t {
    NSString *source = self.source.selectedItem.representedObject;
    if (source.length && ![source isEqual:t[@"Source"]]) return NO;
    if (self.categoryFilter.longLongValue && ![self.categoryFilter isEqual:t[@"CategoryID"]]) return NO;
    if (self.tabs.selectedSegment == 3) return [t[@"State"] integerValue] == 2;
    return TXMatchesStatusFilter(t,self.filter.indexOfSelectedItem,self.today);
}
- (NSArray *)displayTasks:(NSArray *)tasks {
    NSMutableArray *display = [NSMutableArray new];
    NSDateFormatter *completed = self.tabs.selectedSegment == 3 ? TXFormatter(@"MM-dd HH:mm") : nil;
    for (NSDictionary *t in tasks) {
        NSMutableDictionary *r = [t mutableCopy]; r[@"Status"] = TXTaskDetail(t,self.stages);
        r[@"TaskCategory"] = TXFindCategory(self.categories,t[@"CategoryID"]);
        NSInteger steps = [t[@"StepCount"] integerValue];
        r[@"Progress"] = steps ? [NSString stringWithFormat:@"%@/%@",t[@"DoneStepCount"],t[@"StepCount"]] : @"";
        if (self.tabs.selectedSegment == 3 && [t[@"CompletedAt"] doubleValue]) {
            r[@"Completed"] = [completed stringFromDate:[NSDate dateWithTimeIntervalSince1970:[t[@"CompletedAt"] doubleValue]]];
        }
        [display addObject:r];
    }
    return display;
}
- (NSScrollView *)table:(NSArray *)rows columns:(NSArray<NSArray *> *)cols task:(BOOL)task {
    TXRows *table = [TXRows new]; table.records = rows; table.delegate = table; table.dataSource = table;
    table.taskRows = task;
    table.target = table; table.doubleAction = @selector(open:); table.rowHeight = [self.settings[@"compact"] boolValue] ? 24 : 32;
    table.usesAlternatingRowBackgroundColors = YES; table.allowsColumnReordering = NO;
    table.columnAutoresizingStyle = NSTableViewLastColumnOnlyAutoresizingStyle;
    for (NSArray *info in cols) {
        NSTableColumn *c = [[NSTableColumn alloc] initWithIdentifier:info[0]]; c.title = info[1];
        c.width = [info[2] doubleValue]; c.minWidth = MIN(60,c.width);
        [table addTableColumn:c];
    }
    if (task) {
        __weak TXWorkbench *weak = self;
        table.actions = ^NSMenu *(NSDictionary *t){ return [weak menu:t]; };
        table.openRecord = ^(NSDictionary *t){TXEditTask(t);};
    }
    NSScrollView *scroll = [NSScrollView new]; scroll.borderType = NSBezelBorder;
    scroll.hasVerticalScroller = YES; scroll.hasHorizontalScroller = YES; scroll.autohidesScrollers = YES; scroll.documentView = table;
    self.primary = table; return scroll;
}
- (NSArray *)columns {
    return @[@[@"Title",@"任务",@320],@[@"Status",@"状态",@136],@[@"Due",@"交付日期",@100],@[@"Progress",@"步骤",@64],@[@"Source",@"来源",@100]];
}
- (NSArray *)grouped:(NSArray *)tasks {
    BOOL history = self.tabs.selectedSegment == 3;
    if (!history && self.filter.indexOfSelectedItem != 0) return tasks;
    NSArray *names = @[@"待跟进",@"加急",@"已逾期",@"今日交付",@"今日时段",@"计划今天做",@"今日开始"];
    NSMutableDictionary<NSString *,NSMutableArray *> *groups = [NSMutableDictionary new];
    for (NSDictionary *task in tasks) {
        NSString *key;
        if (history) key = [task[@"CompletedAt"] doubleValue] ? [self.dayFormat stringFromDate:[NSDate dateWithTimeIntervalSince1970:[task[@"CompletedAt"] doubleValue]]] : @"完成日期未记录";
        else if ([task[@"ProjectFollowUp"] boolValue]) key = names[0];
        else if ([task[@"Urgent"] boolValue]) key = names[1];
        else if (TXString(task[@"Due"]).length && [task[@"Due"] compare:self.today] == NSOrderedAscending) key = names[2];
        else if ([task[@"Due"] isEqual:self.today]) key = names[3];
        else if ([TXScheduledDay(task) isEqual:self.today]) key = names[4];
        else if ([task[@"PlannedOn"] isEqual:self.today]) key = names[5]; else key = names[6];
        if (!groups[key]) groups[key] = [NSMutableArray new]; [groups[key] addObject:task];
    }
    if (history) names = [[[groups.allKeys sortedArrayUsingSelector:@selector(compare:)] reverseObjectEnumerator] allObjects];
    NSMutableArray *result = [NSMutableArray new];
    for (NSString *name in names) {
        if (!groups[name].count) continue;
        [result addObject:@{@"group":[NSString stringWithFormat:@"%@   %lu",name,(unsigned long)groups[name].count]}];
        [result addObjectsFromArray:groups[name]];
    }
    return result;
}
- (void)toggleSidebar:(id)sender {
    self.sidebarCollapsed = !self.sidebarCollapsed;
    [self rebuild:nil];
}
- (void)chooseCategory:(NSButton *)sender {
    self.categoryFilter = @(sender.tag);
    [self rebuild:nil];
}
- (void)changeStatusFilter:(id)sender {
    if ([self.filter.titleOfSelectedItem isEqual:@"收件箱"]) {
        self.categoryFilter = @0;
        self.advancedFilter = nil;
        [self refreshTaskResults];
        return;
    }
    [self rebuild:nil];
}
- (void)chooseInbox:(id)sender {
    [self.filter selectItemWithTitle:@"收件箱"];
    self.tabs.selectedSegment = 0;
    self.showingTrash = NO;
    [self changeStatusFilter:nil];
}
- (NSView *)categorySidebar {
    BOOL collapsed = self.sidebarCollapsed;
    NSBox *panel = [NSBox new]; panel.boxType = NSBoxCustom; panel.cornerRadius = 10;
    panel.borderWidth = 1; panel.borderColor = NSColor.separatorColor; panel.fillColor = NSColor.controlBackgroundColor;
    panel.contentViewMargins = NSZeroSize;
    NSStackView *stack = TXStack(YES,@[]); stack.alignment = NSLayoutAttributeCenterX;
    TXFill(panel.contentView,stack,7);
    NSButton *inbox = collapsed ? TXIconButton(@"收件箱",@"tray",self,@selector(chooseInbox:)) : TXButton(@"收件箱",self,@selector(chooseInbox:));
    inbox.contentTintColor = [self.filter.titleOfSelectedItem isEqual:@"收件箱"] ? NSColor.controlAccentColor : NSColor.labelColor;
    TXWide(stack,inbox);
    if (!collapsed) [stack addArrangedSubview:TXLabel(@"分类")];
    NSScrollView *scroll = [NSScrollView new]; scroll.hasVerticalScroller = YES; scroll.drawsBackground = NO;
    NSStackView *rows = TXStack(YES,@[]); rows.spacing = 5; rows.translatesAutoresizingMaskIntoConstraints = NO;
    scroll.documentView = rows;
    [NSLayoutConstraint activateConstraints:@[
        [rows.leadingAnchor constraintEqualToAnchor:scroll.contentView.leadingAnchor],
        [rows.topAnchor constraintEqualToAnchor:scroll.contentView.topAnchor],
        [rows.widthAnchor constraintEqualToAnchor:scroll.contentView.widthAnchor]
    ]];
    TXWide(stack,scroll);
    NSArray *categories = [@[@{@"ID":@0,@"Name":@"全部分类"}] arrayByAddingObjectsFromArray:self.categories];
    for (NSDictionary *category in categories) {
        if ([category[@"Hidden"] boolValue]) continue;
        NSString *name = category[@"Name"];
        NSButton *button = TXButton(collapsed ? @"" : name,self,@selector(chooseCategory:));
        button.tag = [category[@"ID"] integerValue];
        [button setButtonType:NSButtonTypePushOnPushOff];
        button.state = [category[@"ID"] isEqual:self.categoryFilter] ? NSControlStateValueOn : NSControlStateValueOff;
        button.toolTip = name; button.accessibilityLabel = name;
        button.image = category[@"Color"] ? TXCategorySwatch(category[@"Color"]) : [NSImage imageWithSystemSymbolName:@"tag" accessibilityDescription:nil];
        button.imagePosition = collapsed ? NSImageOnly : NSImageLeading;
        button.alignment = collapsed ? NSTextAlignmentCenter : NSTextAlignmentLeft;
        button.lineBreakMode = NSLineBreakByTruncatingTail;
        [button setContentCompressionResistancePriority:NSLayoutPriorityDefaultLow forOrientation:NSLayoutConstraintOrientationHorizontal];
        [button.heightAnchor constraintEqualToConstant:32].active = YES;
        TXWide(rows,button);
    }
    if (self.savedTaskFilters.count && !collapsed) [rows addArrangedSubview:TXLabel(@"已保存筛选")];
    for (NSUInteger i = 0; i < self.savedTaskFilters.count; i++) {
        NSString *name = self.savedTaskFilters[i][@"Name"];
        NSButton *saved = TXButton(collapsed ? @"⌕" : name,self,@selector(chooseTaskFilter:));
        saved.toolTip = name; saved.accessibilityLabel = name; saved.tag = i;
        [saved setContentCompressionResistancePriority:NSLayoutPriorityDefaultLow forOrientation:NSLayoutConstraintOrientationHorizontal];
        TXWide(rows,saved);
    }
    NSString *label = collapsed ? @"展开侧栏" : @"收起侧栏";
    NSButton *toggle = TXIconButton(@"",collapsed ? @"arrow.right" : @"sidebar.left",self,@selector(toggleSidebar:));
    toggle.bordered = NO; toggle.imagePosition = NSImageOnly;
    toggle.toolTip = label; toggle.accessibilityLabel = label;
    [toggle.widthAnchor constraintEqualToConstant:34].active = YES;
    [toggle.heightAnchor constraintEqualToConstant:32].active = YES;
    [stack addArrangedSubview:toggle];
    [panel.widthAnchor constraintEqualToConstant:collapsed ? 52 : 150].active = YES;
    return panel;
}
- (void)chooseTaskFilter:(NSButton *)button {
    if ((NSUInteger)button.tag >= self.savedTaskFilters.count) return;
    self.advancedFilter = self.savedTaskFilters[button.tag]; self.advancedFilterOpen = YES;
    self.categoryFilter = self.advancedFilter[@"CategoryID"] ?: @0;
    [self.filter selectItemWithTitle:self.advancedFilter[@"Status"] ?: @"全部"];
    [self.tabs setSelectedSegment:0]; self.showingTrash = NO; [self refresh];
}
- (void)toggleAdvancedFilter:(id)sender {
    self.advancedFilterOpen = !self.advancedFilterOpen;
    if (self.advancedFilterOpen) self.filterProjects = TXItems(TXCall(@"projects",@{}));
    else self.filterProjects = @[];
    [self rebuild:nil];
}
- (NSDictionary *)chosenTaskFilter {
    return @{@"Name":self.advancedFilter[@"Name"] ?: @"",@"Status":self.filter.titleOfSelectedItem ?: @"全部",
        @"ProjectID":self.filterProject.selectedItem.representedObject ?: @0,@"CategoryID":self.categoryFilter ?: @0,
        @"Due":self.filterDue.titleOfSelectedItem ?: @"全部日期"};
}
- (void)applyTaskFilter:(id)sender { self.advancedFilter = [self chosenTaskFilter]; [self refreshTaskResults]; }
- (void)clearTaskFilter:(id)sender { self.advancedFilter = nil; [self refreshTaskResults]; }
- (void)saveTaskFilter:(id)sender {
    NSAlert *alert = [NSAlert new]; alert.messageText = @"保存为常用筛选";
    NSTextField *name = TXField(self.advancedFilter[@"Name"],@"例如 本周交付");
    name.frame = NSMakeRect(0,0,220,24); alert.accessoryView = name;
    [alert addButtonWithTitle:@"保存到侧栏"]; [alert addButtonWithTitle:@"取消"];
    [alert.window setInitialFirstResponder:name];
    if ([alert runModal] != NSAlertFirstButtonReturn) return;
    NSMutableDictionary *filter = [[self chosenTaskFilter] mutableCopy];
    filter[@"Name"] = [name.stringValue stringByTrimmingCharactersInSet:NSCharacterSet.whitespaceAndNewlineCharacterSet];
    if (TXCall(@"saveTaskFilter",@{@"view":filter})) { self.advancedFilter = filter; [self refresh]; }
}
- (void)removeTaskFilter:(id)sender {
    if (TXCall(@"removeTaskFilter",@{@"text":self.advancedFilter[@"Name"] ?: @""})) { self.advancedFilter = nil; [self refresh]; }
}
- (NSView *)advancedFilterControls {
    self.filterProject = TXPopup(@[],self,@selector(applyTaskFilter:)); TXItem(self.filterProject,@"全部项目",@0);
    for (NSDictionary *p in self.filterProjects) TXItem(self.filterProject,p[@"Name"],p[@"ID"]);
    TXSelect(self.filterProject,self.advancedFilter[@"ProjectID"] ?: @0);
    self.filterDue = TXPopup(@[@"全部日期",@"未来 7 天",@"已逾期",@"无交付日期"],self,@selector(applyTaskFilter:));
    [self.filterDue selectItemWithTitle:self.advancedFilter[@"Due"] ?: @"全部日期"];
    NSMutableArray *buttons = [NSMutableArray arrayWithArray:@[self.filterProject,self.filterDue,
        TXButton(@"保存为常用筛选…",self,@selector(saveTaskFilter:)),TXButton(@"重置",self,@selector(clearTaskFilter:))]];
    for (NSDictionary *saved in self.savedTaskFilters) if ([saved[@"Name"] isEqual:self.advancedFilter[@"Name"]]) {
        [buttons addObject:TXButton(@"删除筛选",self,@selector(removeTaskFilter:))]; break;
    }
    return TXStack(NO,buttons);
}
- (void)rebuild:(id)sender {
    NSInteger tab = self.tabs.selectedSegment;
    if (tab != 0) self.showingTrash = NO;
    self.add.title = tab == 4 ? @"新建项目" : @"新建任务";
    self.filters.hidden = tab == 4; self.filter.hidden = tab == 3;
    for (NSView *v in self.body.subviews.copy) [v removeFromSuperview];
    self.primary = nil; self.boards = nil;
    NSStackView *content = TXStack(YES,@[]);
    if (tab == 4) { TXFill(self.body,content,0); [self showProjects:content]; return; }
    NSView *sidebar = [self categorySidebar];
    NSStackView *workspace = TXStack(NO,@[sidebar,content]);
    workspace.alignment = NSLayoutAttributeTop; workspace.distribution = NSStackViewDistributionFill;
    TXFill(self.body,workspace,0);
    [sidebar.heightAnchor constraintEqualToAnchor:workspace.heightAnchor].active = YES;
    [content.heightAnchor constraintEqualToAnchor:workspace.heightAnchor].active = YES;
    if (self.showingTrash) {
        NSArray *tasks = TXItems(TXCall(@"trashedTasks",@{}));
        NSButton *back = TXButton(@"返回列表",self,@selector(toggleTrash:));
        [content addArrangedSubview:TXStack(NO,@[TXLabel(@"回收站"),back])];
        TXWide(content,[self table:[self displayTasks:tasks] columns:[self columns] task:YES]);
        self.primary.openRecord = nil;
        [content addArrangedSubview:TXButton(@"恢复所选任务",self,@selector(restoreTrash:))];
        return;
    }
    NSMutableArray *visible = [NSMutableArray new];
    for (NSDictionary *t in self.tasks) if ([self visible:t]) [visible addObject:t];
    NSArray *tasks = [self displayTasks:visible];
    if (tab == 0 && self.advancedFilterOpen) TXWide(content,[self advancedFilterControls]);
    if (tab == 1) [self showBoard:tasks in:content];
    else if (tab == 2) [self showCalendar:tasks in:content];
    else {
        if (tab == 0 && !tasks.count && [self.filter.titleOfSelectedItem isEqual:@"收件箱"] && !self.search.stringValue.length &&
            ![self.source.selectedItem.representedObject length] && !self.categoryFilter.longLongValue && !self.advancedFilter.count) {
            [content addArrangedSubview:TXLabel(@"收件箱为空。只填标题的新任务会出现在这里。")];
        }
        if (tab == 0 && self.filter.indexOfSelectedItem == 0 && !self.categoryFilter.longLongValue && !self.search.stringValue.length &&
            ![self.source.selectedItem.representedObject length] && ![self.advancedFilter[@"ProjectID"] longLongValue] &&
            (!TXString(self.advancedFilter[@"Due"]).length || [self.advancedFilter[@"Due"] isEqual:@"全部日期"])) [self showSuggestions:content];
        NSArray *cols = [self columns];
        if (tab == 3) cols = [cols arrayByAddingObject:@[@"Completed",@"完成时间",@125]];
        TXWide(content,[self table:[self grouped:tasks] columns:cols task:YES]);
        self.primary.allowsMultipleSelection = tab == 0;
    }
    NSButton *actions = TXButton(@"任务操作 ▾",self,@selector(actions:));
    NSMutableArray *footer = [NSMutableArray arrayWithArray:@[actions,TXLabel([NSString stringWithFormat:@"%lu 项任务",(unsigned long)tasks.count])]];
    if (tab == 0) [footer addObjectsFromArray:@[TXButton(@"更多筛选",self,@selector(toggleAdvancedFilter:)),
        TXButton(@"批量操作 ▾",self,@selector(batchTaskMenu:)),TXButton(@"回收站",self,@selector(toggleTrash:))]];
    [content addArrangedSubview:TXStack(NO,footer)];
}
- (void)showSuggestions:(NSStackView *)content {
    [content addArrangedSubview:TXButton(self.suggestionsOpen ? @"收起今日建议" : @"今日建议",self,@selector(toggleSuggestions:))];
    if (!self.suggestionsOpen) return;
    NSArray *tasks = TXItems(TXCall(@"todaySuggestions",@{}));
    if (!tasks.count) [content addArrangedSubview:TXLabel(@"暂无建议")];
    for (NSDictionary *task in tasks) {
        NSTextField *title = TXLabel(TXString(task[@"Title"])); title.lineBreakMode = NSLineBreakByTruncatingTail;
        [title setContentHuggingPriority:NSLayoutPriorityDefaultLow forOrientation:NSLayoutConstraintOrientationHorizontal];
        NSButton *add = TXButton(@"加入今天",self,@selector(addSuggestion:));
        add.identifier = [task[@"ID"] stringValue];
        TXWide(content,TXStack(NO,@[title,add]));
    }
}
- (void)toggleSuggestions:(id)sender { self.suggestionsOpen = !self.suggestionsOpen; [self rebuild:nil]; }
- (void)addSuggestion:(NSButton *)sender { TXCall(@"planToday",@{@"id":@(sender.identifier.longLongValue),@"planned":@YES}); }
- (void)batchTaskMenu:(NSButton *)button {
    NSMutableArray *ids = [NSMutableArray new];
    [self.primary.selectedRowIndexes enumerateIndexesUsingBlock:^(NSUInteger index, BOOL *stop) {
        NSNumber *ident = self.primary.records[index][@"ID"];
        if (ident) [ids addObject:ident];
    }];
    if (!ids.count) { TXWarn(@"先用 Command 或 Shift 选择任务"); return; }
    NSMenu *menu = [NSMenu new];
    for (NSArray *action in @[@[@"更改交付日期…",@"schedule"],@[@"更换分类…",@"category"],@[@"归档所选任务",@"archive"]]) {
        NSMenuItem *item = [menu addItemWithTitle:action[0] action:@selector(applyTaskBatch:) keyEquivalent:@""];
        item.target = self; item.representedObject = @{@"ids":ids,@"text":action[1]};
    }
    [menu popUpMenuPositioningItem:nil atLocation:NSMakePoint(0,NSHeight(button.bounds)) inView:button];
}
- (void)applyTaskBatch:(NSMenuItem *)item {
    NSMutableDictionary *args = [item.representedObject mutableCopy];
    if ([args[@"text"] isEqual:@"schedule"]) {
        NSDate *date = TXPickDate(@"更改交付日期（保留原提醒）",NSDate.date,NO);
        if (!date) return;
        args[@"date"] = [self.dayFormat stringFromDate:date];
    } else if ([args[@"text"] isEqual:@"category"]) {
        NSPopUpButton *categories = TXPopup(@[],nil,NULL); TXItem(categories,@"未分类",@0);
        for (NSDictionary *category in self.categories) TXCategoryMenuItem(categories,category,category[@"ID"]);
        NSAlert *ask = [NSAlert new]; ask.messageText = @"更换所选任务的分类"; ask.accessoryView = categories;
        [ask addButtonWithTitle:@"更换"]; [ask addButtonWithTitle:@"取消"];
        if ([ask runModal] != NSAlertFirstButtonReturn) return;
        args[@"category"] = @{@"ID":categories.selectedItem.representedObject ?: @0};
    }
    if (TXCall(@"taskBatch",args)) [self refresh];
}
- (void)toggleTrash:(id)sender { self.showingTrash = !self.showingTrash; [self rebuild:nil]; }
- (void)restoreTrash:(id)sender {
    NSInteger selected = self.primary.selectedRow;
    if (selected >= 0 && TXCall(@"restoreTask",@{@"id":self.primary.records[selected][@"ID"]})) [self refresh];
}
- (void)showBoard:(NSArray *)tasks in:(NSStackView *)parent {
    NSScrollView *scroll = [NSScrollView new]; scroll.hasHorizontalScroller = YES;
    NSStackView *columns = TXStack(NO,@[]); columns.alignment = NSLayoutAttributeTop;
    scroll.documentView = columns; columns.translatesAutoresizingMaskIntoConstraints = NO;
    [columns.heightAnchor constraintEqualToAnchor:scroll.contentView.heightAnchor].active = YES;
    TXWide(parent,scroll);
    NSMutableArray *stages = [NSMutableArray arrayWithObject:@{@"Name":@"未开始",@"state":@0}];
    for (NSDictionary *s in self.stages) [stages addObject:@{@"Name":s[@"Name"],@"state":@1,@"stage":s[@"ID"]}];
    [stages addObjectsFromArray:@[@{@"Name":@"已完成",@"state":@2},@{@"Name":@"已搁置",@"state":@3}]];
    NSMutableArray *tables = [NSMutableArray new];
    for (NSDictionary *group in stages) {
        NSMutableArray *members = [NSMutableArray new];
        for (NSDictionary *t in tasks) if ([t[@"State"] isEqual:group[@"state"]] &&
            (!group[@"stage"] || [group[@"stage"] isEqual:t[@"StageID"]] || (![t[@"StageID"] longLongValue] && [group[@"stage"] isEqual:self.stages.firstObject[@"ID"]]))) [members addObject:t];
        NSScrollView *table = [self table:members columns:@[@[@"Title",group[@"Name"],@195]] task:YES]; [tables addObject:self.primary];
        [columns addArrangedSubview:table]; [table.widthAnchor constraintEqualToConstant:200].active = YES;
        [table.heightAnchor constraintEqualToAnchor:columns.heightAnchor].active = YES;
    }
    self.boards = tables;
}
- (void)showCalendar:(NSArray *)tasks in:(NSStackView *)parent {
    NSCalendar *cal = [[NSCalendar alloc] initWithCalendarIdentifier:NSCalendarIdentifierGregorian];
    NSDate *monthStart = [self.dayFormat dateFromString:self.month];
    NSDate *anchor = self.calendarWeek ? [self.dayFormat dateFromString:self.day] : monthStart;
    NSDate *first = [cal dateByAddingUnit:NSCalendarUnitDay value:-(([cal component:NSCalendarUnitWeekday fromDate:anchor]+5)%7) toDate:anchor options:0];
    NSString *title = self.calendarWeek ? [NSString stringWithFormat:@"%@ 至 %@",[self.dayFormat stringFromDate:first],[TXFormatter(@"MM-dd") stringFromDate:[cal dateByAddingUnit:NSCalendarUnitDay value:6 toDate:first options:0]]] : [TXFormatter(@"yyyy 年 MM 月") stringFromDate:monthStart];
    NSTextField *monthTitle = TXLabel(title);
    monthTitle.alignment = NSTextAlignmentCenter;
    monthTitle.font = [NSFont boldSystemFontOfSize:17];
    [monthTitle setContentHuggingPriority:NSLayoutPriorityDefaultLow forOrientation:NSLayoutConstraintOrientationHorizontal];
    NSButton *previous = TXIconButton(self.calendarWeek ? @"上周" : @"上月",@"chevron.left",self,@selector(moveMonth:)); previous.tag = -1;
    NSButton *next = TXIconButton(self.calendarWeek ? @"下周" : @"下月",@"chevron.right",self,@selector(moveMonth:)); next.tag = 1;
    NSButton *undo = TXButton(@"撤销排期",self,@selector(undo:)); undo.enabled = self.lastSchedule != nil;
    NSStackView *split = TXStack(NO,@[]); split.alignment = NSLayoutAttributeTop; TXWide(parent,split);
    NSStackView *left = TXStack(YES,@[]), *right = TXStack(YES,@[]);
    split.spacing = 12;
    split.distribution = NSStackViewDistributionFill;
    [split addArrangedSubview:left]; [split addArrangedSubview:right]; [right.widthAnchor constraintEqualToConstant:248].active = YES;
    [left.heightAnchor constraintEqualToAnchor:split.heightAnchor].active = YES;
    [right.heightAnchor constraintEqualToAnchor:split.heightAnchor].active = YES;
    NSStackView *monthHeader = TXStack(NO,@[previous,monthTitle,next,TXButton(self.calendarWeek ? @"月视图" : @"周视图",self,@selector(toggleCalendarPeriod:))]);
    monthHeader.distribution = NSStackViewDistributionFill;
    TXWide(left,monthHeader);
    [previous.widthAnchor constraintEqualToAnchor:next.widthAnchor].active = YES;
    [monthHeader.heightAnchor constraintEqualToConstant:36].active = YES;
    NSTextField *queueTitle = TXLabel(@"安排交付日期");
    queueTitle.font = [NSFont boldSystemFontOfSize:15];
    NSStackView *queueHeader = TXStack(NO,@[queueTitle,undo]);
    TXWide(right,queueHeader);
    [queueHeader.heightAnchor constraintEqualToAnchor:monthHeader.heightAnchor].active = YES;
    NSStackView *weekdays = TXStack(NO,@[]); weekdays.distribution = NSStackViewDistributionFillEqually;
    weekdays.spacing = 4;
    for (NSString *w in @[@"一",@"二",@"三",@"四",@"五",@"六",@"日"]) {
        NSTextField *label = TXLabel(w); label.alignment = NSTextAlignmentCenter; label.textColor = NSColor.secondaryLabelColor;
        [weekdays addArrangedSubview:label];
    }
    TXWide(left,weekdays);
    NSMutableDictionary *counts = [NSMutableDictionary new];
    NSMutableArray *selected = [NSMutableArray new], *queue = [NSMutableArray new];
    for (NSDictionary *t in tasks) {
        NSString *due = TXString(t[@"Due"]), *slot = TXScheduledDay(t);
        if (due.length) counts[due] = @([counts[due] integerValue]+1);
        if (slot.length && ![slot isEqual:due]) counts[slot] = @([counts[slot] integerValue]+1);
        if ([due isEqual:self.day] || [slot isEqual:self.day]) {
            NSMutableDictionary *row = [t mutableCopy];
            row[@"TimeBlock"] = [slot isEqual:self.day] ? TXTimeBlock(t) : @"";
            [selected addObject:row];
        }
        if (![t[@"Archived"] boolValue] && ![t[@"ProjectFollowUp"] boolValue] && [t[@"State"] integerValue] != 2) [queue addObject:t];
    }
    [selected sortWithOptions:NSSortStable usingComparator:^NSComparisonResult(NSDictionary *a, NSDictionary *b) {
        NSString *leftTime = a[@"TimeBlock"], *rightTime = b[@"TimeBlock"];
        if ((leftTime.length == 0) != (rightTime.length == 0)) return leftTime.length ? NSOrderedAscending : NSOrderedDescending;
        return [leftTime compare:rightTime];
    }];
    __weak TXWorkbench *weak = self;
    for (int w=0;w<(self.calendarWeek ? 1 : 6);w++) {
        NSStackView *row = TXStack(NO,@[]); row.distribution = NSStackViewDistributionFillEqually;
        row.spacing = weekdays.spacing;
        for (int d=0;d<7;d++) {
            NSDate *date = [cal dateByAddingUnit:NSCalendarUnitDay value:w*7+d toDate:first options:0];
            NSString *key = [self.dayFormat stringFromDate:date]; NSString *name = [NSString stringWithFormat:@"%ld",(long)[cal component:NSCalendarUnitDay fromDate:date]];
            if ([counts[key] integerValue]) name = [name stringByAppendingFormat:@" · %@",counts[key]];
            TXDay *day = [TXDay buttonWithTitle:name target:self action:@selector(dayClicked:)];
            day.date = key; day.toolTip = key; day.accessibilityLabel = key; day.bezelStyle = NSBezelStyleRounded;
            if ([key isEqual:self.day]) day.contentTintColor = NSColor.controlAccentColor;
            else if (!self.calendarWeek && ![key hasPrefix:[self.month substringToIndex:7]]) day.contentTintColor = NSColor.tertiaryLabelColor;
            [day registerForDraggedTypes:@[taskPasteboard]];
            day.drop = ^(NSNumber *ident,NSString *to){ [weak schedule:ident date:to]; };
            [row addArrangedSubview:day];
        }
        TXWide(left,row);
        [row.heightAnchor constraintEqualToConstant:34].active = YES;
    }
    [left addArrangedSubview:TXStack(NO,@[TXLabel([self.day stringByAppendingString:@" 的待办"]),
        TXButton(@"新增时段任务",self,@selector(newSlotTask:))])];
    TXWide(left,[self table:selected columns:@[@[@"TimeBlock",@"时段",@96],@[@"Title",@"任务",@195],@[@"Status",@"状态",@104]] task:YES]);
    TXRows *dayTasks = self.primary;
    NSString *calendarFile = TXCall(@"calendarFile",@{}) ?: @"";
    NSString *subscription = TXCall(@"calendarSubscription",@{}) ?: @"";
    NSMutableArray *calendarActions = [NSMutableArray arrayWithArray:@[TXButton(@"选择 .ics 文件…",self,@selector(pickCalendarFile:)),
        TXButton(subscription.length ? @"编辑订阅…" : @"订阅日历…",self,@selector(editCalendarSubscription:))]];
    [left addArrangedSubview:TXLabel(@"外部日历")];
    if (calendarFile.length || subscription.length) [calendarActions addObject:TXButton(@"重新读取",self,@selector(reloadCalendar:))];
    [left addArrangedSubview:TXStack(NO,calendarActions)];
    if (calendarFile.length) {
        [left addArrangedSubview:TXStack(NO,@[TXLabel([calendarFile.lastPathComponent stringByAppendingString:@" · 只读"]),
            TXButton(@"移除文件",self,@selector(removeCalendarFile:))])];
    }
    if (subscription.length) [left addArrangedSubview:TXLabel(@"订阅日历 · 只读")];
    if (calendarFile.length || subscription.length) {
        if (![self.agendaDay isEqual:self.day] || self.agendaTime.timeIntervalSinceNow < -1800) [self loadCalendarAgenda];
        if (![self.agendaDay isEqual:self.day]) [left addArrangedSubview:TXLabel(@"正在读取外部日程…")];
        else {
            NSArray *events = TXItems(self.agenda[@"Events"]);
            NSString *problem = TXString(self.agenda[@"Problem"]);
            if (problem.length) [left addArrangedSubview:TXLabel(problem)];
            if (events.count) TXWide(left,[self table:events columns:@[@[@"Time",@"时间",@74],@[@"Title",@"日程",@240]] task:NO]);
            else if (!problem.length) [left addArrangedSubview:TXLabel(@"当天没有外部日程")];
        }
    }
    NSTextField *queueHint = TXLabel(queue.count ? @"拖到日期，或先选任务再点日期" : @"暂无可排期的任务");
    queueHint.textColor = NSColor.secondaryLabelColor;
    [right addArrangedSubview:queueHint];
    TXWide(right,[self table:queue columns:@[@[@"Title",@"待安排任务",@236]] task:YES]);
    self.primary.draggableTasks = YES;
    [self.primary setDraggingSourceOperationMask:NSDragOperationMove forLocal:YES]; self.boards = @[dayTasks,self.primary];
}
- (void)newSlotTask:(id)sender {
    TXEditTask(@{@"section":@"排期",@"ScheduledAt":[self.day stringByAppendingString:@" 09:00"],@"DurationMinutes":@30,
        @"CategoryID":self.categoryFilter ?: @0});
}
- (void)pickCalendarFile:(id)sender {
    NSOpenPanel *panel = NSOpenPanel.openPanel;
    if ([panel runModal] == NSModalResponseOK && TXCall(@"setCalendarFile",@{@"path":panel.URL.path ?: @""})) [self reloadCalendar:nil];
}
- (void)removeCalendarFile:(id)sender { if (TXCall(@"setCalendarFile",@{@"path":@""})) [self reloadCalendar:nil]; }
- (void)editCalendarSubscription:(id)sender {
    NSString *current = TXCall(@"calendarSubscription",@{}) ?: @"";
    NSTextField *address = TXField(current,@"https:// 或 webcal://");
    address.frame = NSMakeRect(0,0,360,26);
    NSAlert *dialog = [NSAlert new]; dialog.messageText = @"日历订阅链接"; dialog.accessoryView = address;
    dialog.window.initialFirstResponder = address;
    [dialog addButtonWithTitle:@"保存订阅"]; [dialog addButtonWithTitle:@"关闭"];
    if (current.length) [dialog addButtonWithTitle:@"取消订阅"];
    NSModalResponse choice = [dialog runModal];
    if (choice == NSAlertFirstButtonReturn || choice == NSAlertThirdButtonReturn) {
        NSString *value = choice == NSAlertThirdButtonReturn ? @"" : address.stringValue;
        if (TXCall(@"setCalendarSubscription",@{@"text":value})) [self reloadCalendar:nil];
    }
}
- (void)reloadCalendar:(id)sender {
    self.agendaDay = nil; self.agenda = nil;
    self.calendarGeneration++; self.calendarForceRefresh = sender != nil;
    [self rebuild:nil];
}
- (void)loadCalendarAgenda {
    if (self.calendarLoading) return;
    self.calendarLoading = YES;
    NSUInteger generation = self.calendarGeneration;
    NSString *day = self.day;
    BOOL refresh = self.calendarForceRefresh; self.calendarForceRefresh = NO;
    __weak TXWorkbench *weak = self;
    dispatch_async(dispatch_get_global_queue(QOS_CLASS_UTILITY,0), ^{
        NSDictionary *agenda = TXCall(@"calendarAgenda",@{@"date":day,@"refresh":TXBool(refresh)});
        dispatch_async(dispatch_get_main_queue(), ^{
            TXWorkbench *bench = weak;
            bench.calendarLoading = NO;
            if (bench.calendarGeneration == generation) {
                bench.agendaDay = day; bench.agenda = agenda; bench.agendaTime = NSDate.date;
            }
            if (bench.tabs.selectedSegment == 2) [bench rebuild:nil];
        });
    });
}
- (void)toggleCalendarPeriod:(id)sender {
    if (!self.calendarWeek && ![self.day hasPrefix:[self.month substringToIndex:7]]) self.day = self.month;
    self.month = [[self.day substringToIndex:7] stringByAppendingString:@"-01"];
    self.calendarWeek = !self.calendarWeek;
    [self rebuild:nil];
}
- (void)moveMonth:(NSButton *)s {
    NSCalendar *cal = [[NSCalendar alloc] initWithCalendarIdentifier:NSCalendarIdentifierGregorian];
    if (self.calendarWeek) {
        self.day = [self.dayFormat stringFromDate:[cal dateByAddingUnit:NSCalendarUnitDay value:7*s.tag toDate:[self.dayFormat dateFromString:self.day] options:0]];
        self.month = [[self.day substringToIndex:7] stringByAppendingString:@"-01"];
    } else {
        NSDate *monthStart = [self.dayFormat dateFromString:self.month];
        self.month = [self.dayFormat stringFromDate:[cal dateByAddingUnit:NSCalendarUnitMonth value:s.tag toDate:monthStart options:0]];
    }
    [self rebuild:nil];
}
- (void)dayClicked:(TXDay *)day {
    NSInteger selected = self.primary.selectedRow;
    if (selected >= 0) [self schedule:self.primary.records[selected][@"ID"] date:day.date];
    else { self.day = day.date; [self rebuild:nil]; }
}
- (void)schedule:(NSNumber *)ident date:(NSString *)date {
    for (NSDictionary *t in self.tasks) if ([t[@"ID"] isEqual:ident]) {
        NSString *before = TXString(t[@"Due"]);
        if ([before isEqual:date]) return;
        BOOL shift = NO;
        if (before.length && date.length && [t[@"ReminderAt"] doubleValue]) {
            NSAlert *ask = [NSAlert new]; ask.messageText = @"调整交付日期和提醒";
            if (![t[@"Notified"] boolValue]) ask.informativeText = [@"当前下一次提醒：" stringByAppendingString:[TXFormatter(@"yyyy-MM-dd HH:mm") stringFromDate:[NSDate dateWithTimeIntervalSince1970:[t[@"ReminderAt"] doubleValue]]]];
            [ask addButtonWithTitle:@"保留原提醒"]; [ask addButtonWithTitle:@"提醒一起顺延"]; [ask addButtonWithTitle:@"取消"];
            NSModalResponse choice = [ask runModal];
            if (choice != NSAlertFirstButtonReturn && choice != NSAlertSecondButtonReturn) return;
            shift = choice == NSAlertSecondButtonReturn;
        }
        if (TXCall(@"schedule",@{@"id":ident,@"date":date,@"fromDate":before,@"shiftReminders":TXBool(shift)})) {
            self.lastSchedule = @{@"id":ident,@"before":before,@"after":date,@"shiftReminders":TXBool(shift)};
            if (date.length) self.day = date; [self refresh];
        }
        break;
    }
}
- (void)undo:(id)sender {
    NSDictionary *change = self.lastSchedule;
    if (!change) return;
    NSDictionary *t = TXCall(@"task",@{@"id":change[@"id"]});
    if ([TXString(t[@"Due"]) isEqual:change[@"after"]]) TXCall(@"schedule",@{@"id":change[@"id"],@"date":change[@"before"],@"fromDate":change[@"after"],@"shiftReminders":change[@"shiftReminders"]});
    else TXWarn(@"该任务的交付日期已变更");
    self.lastSchedule = nil; [self refresh];
}
- (NSMenu *)menu:(NSDictionary *)t {
    NSMenu *menu = [NSMenu new];
    __block NSMenu *target = menu;
    void (^item)(NSString *,NSString *,NSDictionary *) = ^(NSString *title,NSString *op,NSDictionary *args){
        NSMenuItem *entry = [target addItemWithTitle:title action:@selector(taskAction:) keyEquivalent:@""];
        entry.target = self; entry.representedObject = @{@"op":op,@"args":args};
    };
    NSNumber *ident = t[@"ID"];
    if ([t[@"DeletedAt"] longLongValue]) {
        item(@"恢复任务",@"restoreTask",@{@"id":ident});
        item(@"永久删除…",@"purgeTask",@{@"id":ident});
        return menu;
    }
    item(@"编辑任务…",@"edit",@{@"id":ident});
    if (![t[@"ProjectFollowUp"] boolValue]) {
        item(@"子任务…",@"edit",@{@"id":ident,@"section":@"子任务"});
        item(@"安排时段…",@"edit",@{@"id":ident,@"section":@"排期"});
    }
    if ([t[@"StepCount"] integerValue]) item(@"查看步骤…",@"edit",@{@"id":ident,@"section":@"步骤"});
    if ([t[@"AttachmentCount"] integerValue]) item(@"查看附件…",@"edit",@{@"id":ident,@"section":@"附件"});
    if (![t[@"Archived"] boolValue]) {
        if ([t[@"State"] integerValue] != 2) {
            NSCalendar *calendar = NSCalendar.currentCalendar; NSDate *now = NSDate.date;
            if (![t[@"ProjectFollowUp"] boolValue]) {
                BOOL planned = [t[@"PlannedOn"] isEqual:self.today];
                if ([t[@"State"] integerValue] != 3) item(planned ? @"移出今日计划" : @"加入今天",@"planToday",@{@"id":ident,@"planned":TXBool(!planned)});
                if ([t[@"Repeat"] integerValue]) item(@"跳过本次",@"skipOccurrence",@{@"id":ident});
                NSMenuItem *dates = [menu addItemWithTitle:@"交付日期" action:NULL keyEquivalent:@""];
                target = [NSMenu new]; dates.submenu = target;
                NSArray *names = @[@"今天交付",@"明天交付",@"后天交付"];
                for (NSInteger day=0;day<3;day++) {
                    NSDate *date = [calendar dateByAddingUnit:NSCalendarUnitDay value:day toDate:now options:0];
                    item(names[day],@"schedule",@{@"id":ident,@"date":[self.dayFormat stringFromDate:date]});
                }
                item(@"自选日期…",@"pickDue",@{@"id":ident,@"date":TXString(t[@"Due"])});
                if (TXString(t[@"Due"]).length && ![t[@"Repeat"] integerValue]) item(@"清除交付日期",@"schedule",@{@"id":ident,@"date":@""});
            }
            NSMenuItem *reminders = [menu addItemWithTitle:[t[@"ProjectFollowUp"] boolValue] ? @"跟进时间" : @"提醒时间" action:NULL keyEquivalent:@""];
            target = [NSMenu new]; reminders.submenu = target;
            for (NSNumber *minutes in @[@15,@60]) item([minutes isEqual:@15] ? @"15 分钟后" : @"1 小时后",@"reminder",@{@"id":ident,@"at":@((long long)now.timeIntervalSince1970+60*minutes.integerValue)});
            NSDate *tomorrow = [calendar dateByAddingUnit:NSCalendarUnitDay value:1 toDate:now options:0];
            NSDate *morning = [calendar dateBySettingHour:9 minute:0 second:0 ofDate:tomorrow options:0];
            item(@"明天 09:00",@"reminder",@{@"id":ident,@"at":@((long long)morning.timeIntervalSince1970)});
            item(@"自选时间…",@"pickReminder",@{@"id":ident,@"at":t[@"ReminderAt"] ?: @0});
            if (![t[@"ProjectFollowUp"] boolValue] && [t[@"ReminderAt"] longLongValue]) item(@"清除提醒",@"reminder",@{@"id":ident,@"at":@0});
            target = menu;
        }
        [menu addItem:NSMenuItem.separatorItem];
        NSInteger stateIndex = [t[@"State"] integerValue];
        NSInteger stageIndex = -1;
        for (NSInteger i=0;i<(NSInteger)self.stages.count;i++) if ([t[@"StageID"] isEqual:self.stages[i][@"ID"]]) { stageIndex=i; break; }
        NSInteger next = stateIndex == 1 ? stageIndex+1 : (stateIndex == 3 ? MAX(0,stageIndex) : 0);
        if (stateIndex != 2 && next < (NSInteger)self.stages.count)
            item((@[@"开始任务",@"下一阶段",@"",@"恢复进行"])[stateIndex],@"state",@{@"id":ident,@"state":@1,@"stageID":self.stages[next][@"ID"]});
        if (stateIndex == 1 || stateIndex == 2) {
            NSInteger previous = stateIndex == 2 ? stageIndex : stageIndex-1;
            item(@"退回一步",@"state",@{@"id":ident,@"state":@(previous < 0 ? 0 : 1),@"stageID":previous < 0 ? @0 : self.stages[previous][@"ID"]});
        }
        for (NSInteger state = 0;state < 4;state++) {
            if (state == 1 && self.stages.count) for (NSDictionary *s in self.stages)
                item([@"进入 · " stringByAppendingString:s[@"Name"]],@"state",@{@"id":ident,@"state":@1,@"stageID":s[@"ID"]});
            else item(TXStates()[state],@"state",@{@"id":ident,@"state":@(state),@"stageID":@0});
        }
        if ([t[@"DoneStepCount"] integerValue] < [t[@"StepCount"] integerValue]) item(@"完成下一步",@"nextStep",@{@"id":ident});
        item([t[@"Urgent"] boolValue] ? @"取消加急" : @"标为加急",@"urgent",@{@"id":ident,@"urgent":TXBool(![t[@"Urgent"] boolValue])});
        if ([t[@"State"] integerValue] != 2 && [t[@"ReminderAt"] doubleValue]) {
            NSInteger minutes = MAX(1,[self.settings[@"snooze_minutes"] integerValue]);
            item([NSString stringWithFormat:@"%ld 分钟后提醒",(long)minutes],@"reminder",@{@"id":ident,@"at":@((long long)NSDate.date.timeIntervalSince1970+minutes*60)});
        }
    }
    [menu addItem:NSMenuItem.separatorItem];
    item([t[@"Archived"] boolValue] ? @"取消归档" : @"归档",@"archive",@{@"id":ident,@"archived":TXBool(![t[@"Archived"] boolValue])});
    item(@"删除任务…",@"delete",@{@"id":ident}); return menu;
}
- (void)taskAction:(NSMenuItem *)item {
    NSString *op = item.representedObject[@"op"]; NSDictionary *args = item.representedObject[@"args"];
    if ([op isEqual:@"edit"]) { TXEditTask(@{@"ID":args[@"id"],@"section":args[@"section"] ?: @"详情"}); return; }
    if ([op isEqual:@"pickDue"]) {
        NSDate *chosen = TXPickDate(@"交付日期",[self.dayFormat dateFromString:args[@"date"]],NO);
        if (chosen) [self schedule:args[@"id"] date:[self.dayFormat stringFromDate:chosen]]; return;
    }
    if ([op isEqual:@"schedule"]) { [self schedule:args[@"id"] date:args[@"date"]]; return; }
    if ([op isEqual:@"pickReminder"]) {
        NSDate *initial = [NSDate dateWithTimeIntervalSince1970:[args[@"at"] doubleValue]];
        if ([initial timeIntervalSinceNow] < 0) initial = [NSDate dateWithTimeIntervalSinceNow:3600];
        NSDate *chosen = TXPickDate(@"提醒时间",initial,YES);
        if (chosen) TXCall(@"reminder",@{@"id":args[@"id"],@"at":@((long long)chosen.timeIntervalSince1970)}); return;
    }
    if ([op isEqual:@"delete"]) {
        NSAlert *ask = [NSAlert new]; ask.messageText = @"将任务、步骤和附件移入回收站？"; [ask addButtonWithTitle:@"取消"]; [ask addButtonWithTitle:@"删除"];
        if ([ask runModal] != NSAlertSecondButtonReturn) return;
    }
    if ([op isEqual:@"purgeTask"]) {
        NSAlert *ask = [NSAlert new]; ask.messageText = @"永久删除此任务及其附件？";
        [ask addButtonWithTitle:@"取消"]; [ask addButtonWithTitle:@"永久删除"];
        if ([ask runModal] != NSAlertSecondButtonReturn) return;
    }
    if (TXCall(op,args) && [op isEqual:@"purgeTask"]) [self refresh];
}
- (void)actions:(NSButton *)button {
    TXRows *table = self.primary;
    for (TXRows *candidate in self.boards) if (candidate.selectedRow >= 0) {
        table = candidate; if (self.window.firstResponder == candidate) break;
    }
    if (table.selectedRow < 0) { TXWarn(@"请先选择一项任务"); return; }
    [[self menu:table.records[table.selectedRow]] popUpMenuPositioningItem:nil atLocation:NSMakePoint(0,NSHeight(button.bounds)) inView:button];
}
- (NSDictionary *)project {
    for (NSDictionary *project in self.projects) if ([project[@"ID"] isEqual:self.projectID]) return project;
    return nil;
}
- (NSDictionary *)currentPhase:(NSDictionary *)project {
    for (NSDictionary *phase in TXItems(project[@"Phases"])) if (![phase[@"CompletedAt"] longLongValue]) return phase;
    return nil;
}
- (void)add:(id)sender {
    if (self.tabs.selectedSegment == 4) [self editProject:nil]; else TXEditTask(@{@"CategoryID":self.categoryFilter ?: @0});
}
- (void)showProjects:(NSStackView *)parent {
    NSDictionary *p = [self project]; __weak TXWorkbench *weak = self;
    if (!p) {
        NSMutableArray *rows = [NSMutableArray new];
        for (NSDictionary *project in self.projects) {
            NSMutableDictionary *row = [project mutableCopy]; NSDictionary *current = [self currentPhase:project];
            row[@"Current"] = current[@"Name"] ?: @"已完成"; row[@"Waiting"] = TXString(current[@"WaitingFor"]);
            row[@"Deadline"] = TXString(current[@"Deadline"]);
            NSArray *phases = TXItems(project[@"Phases"]); NSUInteger done = 0;
            for (NSDictionary *phase in phases) if ([phase[@"CompletedAt"] longLongValue]) done++;
            row[@"Progress"] = [NSString stringWithFormat:@"%lu/%lu",(unsigned long)done,(unsigned long)phases.count]; [rows addObject:row];
        }
        TXWide(parent,[self table:rows columns:@[@[@"Name",@"项目",@245],@[@"Progress",@"进度",@72],@[@"Current",@"当前阶段",@155],@[@"Waiting",@"等待对象",@135],@[@"Deadline",@"正式截止",@115]] task:NO]);
        self.primary.openRecord = ^(NSDictionary *row){ [weak enterProject:row[@"ID"]]; };
        [parent addArrangedSubview:TXButton(@"打开选中项目",self,@selector(openProject:))]; return;
    }
    NSTextField *heading = TXLabel(p[@"Name"]); heading.font = [NSFont systemFontOfSize:18 weight:NSFontWeightSemibold];
    [parent addArrangedSubview:TXStack(NO,@[TXButton(@"‹ 项目列表",self,@selector(back:)),heading,TXButton(@"编辑项目",self,@selector(editProject:))])];
    if (TXString(p[@"Notes"]).length) { NSTextField *notes = TXLabel(p[@"Notes"]); notes.toolTip = p[@"Notes"]; notes.lineBreakMode = NSLineBreakByTruncatingTail; TXWide(parent,notes); }
    NSSegmentedControl *tabs = [NSSegmentedControl segmentedControlWithLabels:@[@"阶段",@"待办",@"跟进记录"] trackingMode:NSSegmentSwitchTrackingSelectOne target:self action:@selector(switchProjectTab:)];
    tabs.selectedSegment = self.projectTab; [parent addArrangedSubview:tabs];
    if (self.projectTab == 1) {
        NSMutableArray *tasks = [NSMutableArray new];
        for (NSDictionary *t in self.tasks) if ([t[@"ProjectID"] isEqual:p[@"ID"]]) [tasks addObject:t];
        TXWide(parent,[self table:[self displayTasks:tasks] columns:self.columns task:YES]);
        [parent addArrangedSubview:TXStack(NO,@[TXButton(@"新增项目待办",self,@selector(projectTask:)),TXButton(@"任务操作 ▾",self,@selector(actions:))])];
    } else if (self.projectTab == 2) {
        NSDictionary *page = TXCall(@"events",@{@"projectID":p[@"ID"],@"beforeID":self.eventPages.lastObject ?: @0});
        NSMutableArray *rows = [NSMutableArray new];
        NSDateFormatter *df = TXFormatter(@"yyyy-MM-dd HH:mm");
        for (NSDictionary *event in TXItems(page[@"events"])) {
            NSMutableDictionary *row = [event mutableCopy]; row[@"Time"] = [df stringFromDate:[NSDate dateWithTimeIntervalSince1970:[event[@"At"] doubleValue]]]; [rows addObject:row];
        }
        TXWide(parent,[self table:rows columns:@[@[@"Time",@"时间",@150],@[@"Title",@"事项",@220],@[@"Notes",@"记录",@360]] task:NO]);
        self.primary.openRecord = ^(NSDictionary *event){ TXWarn([NSString stringWithFormat:@"%@\n%@\n%@",event[@"Time"],event[@"Title"],event[@"Notes"]]); };
        NSButton *prev = TXButton(@"上一页",self,@selector(previousEvents:)); prev.enabled = self.eventPages.count > 1;
        NSButton *next = TXButton(@"下一页",self,@selector(nextEvents:)); next.enabled = [page[@"more"] boolValue];
        [parent addArrangedSubview:TXStack(NO,@[TXButton(@"记录跟进…",self,@selector(writeNote:)),prev,next])];
    } else {
        NSMutableArray *rows = [NSMutableArray new]; NSDictionary *current = [self currentPhase:p];
        for (NSDictionary *phase in TXItems(p[@"Phases"])) {
            NSMutableDictionary *r = [phase mutableCopy];
            BOOL done = [phase[@"CompletedAt"] longLongValue] != 0;
            r[@"Status"] = done ? @"已完成" : ([phase[@"ID"] isEqual:current[@"ID"]] ? @"当前阶段" : @"待开始");
            NSString *start = TXString(phase[@"PlanStart"]), *end = TXString(phase[@"PlanEnd"]), *deadline = TXString(phase[@"Deadline"]);
            r[@"Plan"] = end.length && ![start isEqual:end] ? [NSString stringWithFormat:@"%@ 至 %@",start,end] : start;
            if (!done && deadline.length && [deadline compare:self.today] == NSOrderedAscending) r[@"Status"] = @"已逾期";
            else if (!done && start.length && [(end.length ? end : start) compare:self.today] == NSOrderedAscending) r[@"Status"] = @"需复核排期";
            [rows addObject:r];
        }
        TXWide(parent,[self table:rows columns:@[@[@"Name",@"阶段",@145],@[@"Status",@"状态",@84],@[@"Plan",@"预计排期",@215],@[@"Deadline",@"正式截止",@100],@[@"WaitingFor",@"等待对象",@125]] task:NO]);
        self.primary.openRecord = ^(NSDictionary *row) { [weak phaseForm:row]; };
        [parent addArrangedSubview:TXStack(NO,@[TXButton(@"新增阶段",self,@selector(newPhase:)),TXButton(@"编辑阶段",self,@selector(editPhase:)),TXButton(@"完成阶段",self,@selector(finishPhase:)),TXButton(@"重开阶段",self,@selector(reopenPhase:)),TXButton(@"安排跟进",self,@selector(followup:)),TXButton(@"新增待办",self,@selector(projectTask:))])];
    }
}
- (NSDictionary *)selectedRecord {
    NSInteger index = self.primary.selectedRow;
    if (index >= 0 && index < self.primary.records.count) return self.primary.records[index];
    TXWarn(@"请先选中一行"); return nil;
}
- (void)enterProject:(NSNumber *)ident {
    self.projectID = ident; self.projectTab = 0; self.eventPages = [NSMutableArray arrayWithObject:@0]; [self rebuild:nil];
}
- (void)openProject:(id)sender { NSDictionary *row = [self selectedRecord]; if (row) [self enterProject:row[@"ID"]]; }
- (void)back:(id)sender { [self enterProject:nil]; }
- (void)switchProjectTab:(NSSegmentedControl *)sender { self.projectTab = sender.selectedSegment; [self rebuild:nil]; }
- (void)previousEvents:(id)sender { if (self.eventPages.count > 1) [self.eventPages removeLastObject]; [self rebuild:nil]; }
- (void)nextEvents:(id)sender {
    NSNumber *last = self.primary.records.lastObject[@"ID"]; if (last) [self.eventPages addObject:last]; [self rebuild:nil];
}
- (NSStackView *)form:(NSAlert *)dialog title:(NSString *)title {
    dialog.messageText = title; [dialog addButtonWithTitle:@"保存"]; [dialog addButtonWithTitle:@"取消"];
    NSStackView *fields = TXStack(YES,@[]); [fields.widthAnchor constraintEqualToConstant:385].active = YES;
    dialog.accessoryView = fields; return fields;
}
- (BOOL)accept:(NSAlert *)dialog {
    if (TXRestoreInProgress()) { TXWarn(@"正在恢复备份，请在完成后编辑项目。"); return NO; }
    NSView *form = dialog.accessoryView;
    [form layoutSubtreeIfNeeded]; [form setFrameSize:form.fittingSize];
    return [dialog runModal] == NSAlertFirstButtonReturn;
}
- (void)templateChanged:(NSPopUpButton *)sender {
    NSArray *examples = @[@"规划\n实现\n测试\n发布",@"项目接手\n需求确认\n合同与立项\n开发交付\n联调与试运行\n验收结项",@"推进"];
    ((NSTextView *)self.phaseNames.documentView).string = examples[sender.indexOfSelectedItem];
}
- (void)editProject:(id)sender {
    NSDictionary *p = sender ? [self project] : nil;
    NSAlert *dialog = [NSAlert new]; NSStackView *form = [self form:dialog title:p ? @"编辑项目" : @"新建项目"];
    NSTextField *name = TXField(p[@"Name"],@"项目名称"); TXWide(form,name);
    NSScrollView *notes = TXTextArea(p[@"Notes"],62,@"项目备注"); [form addArrangedSubview:TXLabel(@"项目备注")]; TXWide(form,notes);
    if (!p) {
        NSPopUpButton *template = TXPopup(@[@"个人开发",@"项目交付",@"自由安排"],self,@selector(templateChanged:));
        [form addArrangedSubview:TXStack(NO,@[TXLabel(@"阶段模板"),template])];
        [form addArrangedSubview:TXLabel(@"阶段名称，每行一个")];
        self.phaseNames = TXTextArea(@"",94,@"阶段名称"); TXWide(form,self.phaseNames); [self templateChanged:template];
    }
    while ([self accept:dialog]) {
        NSMutableDictionary *project = [p mutableCopy] ?: [NSMutableDictionary new];
        project[@"Name"] = name.stringValue; project[@"Notes"] = ((NSTextView *)notes.documentView).string;
        id ident = TXCall(@"saveProject",@{@"project":project,@"phaseNames":TXLines(((NSTextView *)self.phaseNames.documentView).string ?: @"")});
        if (ident) { self.projectID = ident; self.projectTab = 0; self.eventPages = [NSMutableArray arrayWithObject:@0]; [self refresh]; break; }
    }
    self.phaseNames = nil;
}
- (void)newPhase:(id)sender { [self phaseForm:nil]; }
- (void)editPhase:(id)sender { NSDictionary *r = [self selectedRecord]; if (r) [self phaseForm:r]; }
- (void)phaseForm:(NSDictionary *)existing {
    NSMutableDictionary *phase = [existing mutableCopy] ?: [NSMutableDictionary new]; phase[@"ProjectID"] = self.projectID;
    NSAlert *dialog = [NSAlert new]; NSStackView *form = [self form:dialog title:existing ? @"编辑阶段" : @"新增阶段"];
    NSArray *fields = @[@[@"Name",@"阶段名称"],@[@"WaitingFor",@"等待对象"],@[@"PlanStart",@"预计开始"],@[@"PlanEnd",@"预计结束"],@[@"Deadline",@"正式截止"],@[@"Reason",@"排期变更原因"]];
    NSMutableDictionary<NSString *,NSTextField *> *inputs = [NSMutableDictionary new];
    for (NSArray *f in fields) {
        NSString *key = f[0], *label = f[1];
        BOOL date = [@[@"PlanStart",@"PlanEnd",@"Deadline"] containsObject:key];
        NSTextField *field = TXField(phase[key],date ? @"YYYY-MM-DD" : label); inputs[key] = field;
        NSTextField *caption = TXLabel(label); [caption.widthAnchor constraintEqualToConstant:94].active = YES;
        TXWide(form,TXStack(NO,@[caption,field]));
    }
    while ([self accept:dialog]) {
        for (NSString *key in inputs) if (![key isEqual:@"Reason"]) phase[key] = inputs[key].stringValue;
        if (TXCall(@"savePhase",@{@"phase":phase,@"reason":inputs[@"Reason"].stringValue})) break;
    }
}
- (void)writeNote:(id)sender { [self noteForPhase:nil]; }
- (void)noteForPhase:(NSDictionary *)phase {
    NSAlert *dialog = [NSAlert new]; NSStackView *form = [self form:dialog title:phase ? [@"完成阶段 · " stringByAppendingString:phase[@"Name"]] : @"记录跟进"];
    NSScrollView *notes = TXTextArea(@"",104,@"跟进记录"); TXWide(form,notes);
    while ([self accept:dialog]) {
        if (TXCall(phase ? @"completePhase" : @"noteProject",@{@"phaseID":phase[@"ID"] ?: @0,@"projectID":self.projectID,@"notes":((NSTextView *)notes.documentView).string})) {
            self.eventPages = [NSMutableArray arrayWithObject:@0]; break;
        }
    }
}
- (void)finishPhase:(id)sender {
    NSDictionary *phase = [self selectedRecord]; if (!phase) return;
    if (![phase[@"ID"] isEqual:[self currentPhase:self.project][@"ID"]]) { TXWarn(@"请选择当前阶段"); return; }
    [self noteForPhase:phase];
}
- (void)reopenPhase:(id)sender {
    NSDictionary *phase = [self selectedRecord]; if (phase) TXCall(@"reopenPhase",@{@"phaseID":phase[@"ID"],@"projectID":self.projectID});
}
- (void)projectTask:(id)sender {
    NSDictionary *phase = (self.projectTab == 0 && self.primary.selectedRow >= 0) ? self.primary.records[self.primary.selectedRow] : [self currentPhase:self.project];
    TXEditTask(@{@"ProjectID":self.projectID,@"ProjectPhaseID":phase[@"ID"] ?: @0});
}
- (void)followup:(id)sender {
    NSDictionary *phase = [self selectedRecord]; if (!phase) return;
    if (![phase[@"ID"] isEqual:[self currentPhase:self.project][@"ID"]]) { TXWarn(@"请选择当前阶段安排跟进"); return; }
    NSCalendar *cal = NSCalendar.currentCalendar;
    NSDate *tomorrow = [cal dateByAddingUnit:NSCalendarUnitDay value:1 toDate:NSDate.date options:0];
    NSDate *at = [cal dateBySettingHour:9 minute:0 second:0 ofDate:tomorrow options:0];
    TXEditTask(@{@"ProjectID":self.projectID,@"ProjectPhaseID":phase[@"ID"],@"ProjectFollowUp":@YES,@"Title":[@"跟进 " stringByAppendingString:phase[@"Name"]],@"Notes":TXString(phase[@"WaitingFor"]),@"ReminderAt":@((long long)at.timeIntervalSince1970)});
}
@end

void TXShowWorkspace(void) {
    if (!bench) bench = [TXWorkbench new]; else [bench refresh];
    [NSApp activateIgnoringOtherApps:YES]; [bench.window makeKeyAndOrderFront:nil];
}
void TXFocusTaskSearch(void) {
    if (!bench.window.isKeyWindow) TXShowWorkspace();
    if (bench.tabs.selectedSegment == 4 || bench.showingTrash) {
        bench.tabs.selectedSegment = 0;
        bench.showingTrash = NO;
        [bench refresh];
    }
    [bench.window makeFirstResponder:bench.search];
    [bench.search selectText:nil];
}
void TXRefreshWorkspace(void) {
    if (bench.window.isVisible || bench.window.isMiniaturized) [bench refresh];
}
void TXNewProject(void) {
    TXShowWorkspace();
    bench.tabs.selectedSegment=4;
    [bench rebuild:nil];
    [bench editProject:nil];
}

void TXHideWorkspace(void) { [bench.window close]; }
