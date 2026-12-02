#import <Cocoa/Cocoa.h>
#import "mac_darwin.h"

@interface TXTaskStatusLine : NSStackView
+ (instancetype)line;
- (void)showState:(NSInteger)state detail:(NSString *)detail;
@property (readonly) NSTextField *detail;
@end
NSArray<NSString *> *TXStates(void);
NSString *TXTaskDetail(NSDictionary *task, NSArray *stages);

static inline NSArray *TXItems(id value) {
    return [value isKindOfClass:NSArray.class] ? value : @[];
}
static inline NSString *TXString(id value) {
    return [value isKindOfClass:NSString.class] ? value : @"";
}
static inline NSStackView *TXStack(BOOL vertical, NSArray<NSView *> *views) {
    NSStackView *stack = [NSStackView stackViewWithViews:views];
    stack.orientation = vertical ? NSUserInterfaceLayoutOrientationVertical : NSUserInterfaceLayoutOrientationHorizontal;
    stack.alignment = vertical ? NSLayoutAttributeLeading : NSLayoutAttributeCenterY;
    stack.spacing = 8;
    stack.detachesHiddenViews = YES;
    return stack;
}
static inline void TXFill(NSView *parent, NSView *child, CGFloat margin) {
    child.translatesAutoresizingMaskIntoConstraints = NO;
    [parent addSubview:child];
    [NSLayoutConstraint activateConstraints:@[
        [child.topAnchor constraintEqualToAnchor:parent.topAnchor constant:margin],
        [child.bottomAnchor constraintEqualToAnchor:parent.bottomAnchor constant:-margin],
        [child.leadingAnchor constraintEqualToAnchor:parent.leadingAnchor constant:margin],
        [child.trailingAnchor constraintEqualToAnchor:parent.trailingAnchor constant:-margin]]];
}
static inline void TXWide(NSStackView *stack, NSView *view) {
    [stack addArrangedSubview:view];
    [view.widthAnchor constraintEqualToAnchor:stack.widthAnchor].active = YES;
}
static inline NSButton *TXButton(NSString *name, id target, SEL action) {
    return [NSButton buttonWithTitle:name target:target action:action];
}
static inline NSTextField *TXLabel(NSString *text) {
    return [NSTextField labelWithString:text ?: @""];
}
static inline NSTextField *TXField(NSString *value, NSString *hint) {
    NSTextField *field = [NSTextField textFieldWithString:TXString(value)];
    field.placeholderString = hint;
    [field setContentCompressionResistancePriority:NSLayoutPriorityDefaultLow forOrientation:NSLayoutConstraintOrientationHorizontal];
    [field.widthAnchor constraintGreaterThanOrEqualToConstant:80].active = YES;
    field.accessibilityLabel = hint;
    return field;
}
static inline NSPopUpButton *TXPopup(NSArray<NSString *> *titles, id target, SEL action) {
    NSPopUpButton *pop = [NSPopUpButton new];
    [pop addItemsWithTitles:titles];
    pop.target = target; pop.action = action;
    return pop;
}
static inline void TXItem(NSPopUpButton *pop, NSString *name, id object) {
    NSMenuItem *item = [[NSMenuItem alloc] initWithTitle:name action:NULL keyEquivalent:@""];
    item.representedObject = object;
    [pop.menu addItem:item];
}
static inline void TXSelect(NSPopUpButton *pop, id value) {
    NSInteger index = [pop indexOfItemWithRepresentedObject:value];
    [pop selectItemAtIndex:index < 0 ? 0 : index];
}
// Both windows discard their controls on close. Keep only the active list criteria.
extern NSDictionary *TXListFilters;
static inline void TXRememberFilters(NSSearchField *search, NSPopUpButton *category, NSPopUpButton *source) {
    TXListFilters = @{@"query":[(search.currentEditor.string ?: search.stringValue) copy], @"category":category.titleOfSelectedItem ?: @"全部",
        @"source":source.selectedItem.representedObject ?: @""};
}
static inline NSPopUpButton *TXCategoryPopup(id target, SEL action) {
    NSPopUpButton *pop = TXPopup(@[@"今日",@"全部",@"未开始",@"进行中",@"已完成",@"已搁置",@"归档"],target,action);
    [pop selectItemWithTitle:TXListFilters[@"category"] ?: @"全部"];
    pop.accessibilityLabel = @"任务分类";
    return pop;
}
static inline void TXLoadSources(NSPopUpButton *popup) {
    NSString *selected = popup.selectedItem.representedObject ?: TXListFilters[@"source"] ?: @"";
    NSArray *sources = TXItems(TXCall(@"sources", @{}));
    NSArray *current = [popup.itemArray valueForKey:@"representedObject"];
    NSArray *expected = [@[@""] arrayByAddingObjectsFromArray:sources];
    if (![current isEqualToArray:expected]) {
        [popup removeAllItems]; TXItem(popup,@"全部来源",@"");
        for (NSString *source in sources) TXItem(popup,source,source);
        TXSelect(popup,selected);
    }
    popup.toolTip = popup.titleOfSelectedItem;
}
static inline BOOL TXMatchesCategory(NSDictionary *task, NSInteger category, NSString *today) {
    NSInteger state = [task[@"State"] integerValue];
    if ([task[@"Archived"] boolValue] || category == 6) return [task[@"Archived"] boolValue] && category == 6;
    if (category != 0) return category == 1 || category == state + 2;
    if (state == 2 || state == 3) return NO;
    if ([task[@"ProjectFollowUp"] boolValue]) return [task[@"ReminderAt"] doubleValue] > 0 && [task[@"ReminderAt"] doubleValue] <= NSDate.date.timeIntervalSince1970;
    return (TXString(task[@"Due"]).length && [task[@"Due"] compare:today] != NSOrderedDescending) ||
        (state == 1 && [task[@"StartedOn"] isEqual:today]);
}

static inline NSArray *TXLines(NSString *text) {
    NSMutableArray *lines = [NSMutableArray new];
    for (NSString *line in [text componentsSeparatedByCharactersInSet:NSCharacterSet.newlineCharacterSet]) {
        NSString *trim = [line stringByTrimmingCharactersInSet:NSCharacterSet.whitespaceCharacterSet];
        if (trim.length) [lines addObject:trim];
    }
    return lines;
}
static inline NSDateFormatter *TXFormatter(NSString *format) {
    NSDateFormatter *formatter = [NSDateFormatter new];
    formatter.locale = [[NSLocale alloc] initWithLocaleIdentifier:@"en_US_POSIX"];
    formatter.dateFormat = format;
    return formatter;
}
static inline void TXWarn(NSString *text) {
    NSAlert *alert = [NSAlert new];
    alert.messageText = text;
    [alert runModal];
}
static inline NSScrollView *TXTextArea(NSString *value, CGFloat height, NSString *name) {
    NSScrollView *scroll = [NSTextView scrollableTextView];
    NSTextView *text = (NSTextView *)scroll.documentView;
    text.richText = NO; text.allowsUndo = YES;
    text.font = [NSFont systemFontOfSize:NSFont.systemFontSize];
    text.textContainerInset = NSMakeSize(4,4);
    text.string = TXString(value);
    text.accessibilityLabel = name;
    scroll.borderType = NSBezelBorder;
    [scroll.heightAnchor constraintEqualToConstant:height].active = YES;
    return scroll;
}

static inline NSDate *TXPickDate(NSString *title, NSDate *initial, BOOL time) {
    NSAlert *dialog = [NSAlert new]; dialog.messageText = title;
    [dialog addButtonWithTitle:@"确定"]; [dialog addButtonWithTitle:@"取消"];
    NSDatePicker *picker = [NSDatePicker new];
    picker.datePickerStyle = NSDatePickerStyleClockAndCalendar;
    picker.datePickerElements = NSDatePickerElementFlagYearMonthDay | (time ? NSDatePickerElementFlagHourMinute : 0);
    picker.calendar = [[NSCalendar alloc] initWithCalendarIdentifier:NSCalendarIdentifierGregorian];
    picker.dateValue = initial ?: NSDate.date; [picker sizeToFit];
    dialog.accessoryView = picker;
    return [dialog runModal] == NSAlertFirstButtonReturn ? picker.dateValue : nil;
}
