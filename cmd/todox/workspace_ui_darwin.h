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
    NSButton *button = [NSButton buttonWithTitle:name target:target action:action];
    button.bezelStyle = NSBezelStyleRounded;
    return button;
}
static inline NSButton *TXIconButton(NSString *name, NSString *symbol, id target, SEL action) {
    NSButton *button = TXButton(name,target,action);
    button.image = [NSImage imageWithSystemSymbolName:symbol accessibilityDescription:nil];
    button.imagePosition = NSImageLeading;
    return button;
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
static inline NSDictionary *TXFindCategory(NSArray *categories, NSNumber *identifier) {
    if (!identifier.longLongValue) return nil;
    for (NSDictionary *category in categories) {
        if ([category[@"ID"] isEqual:identifier]) return category;
    }
    return nil;
}
static inline NSColor *TXCategoryColor(NSNumber *value) {
    NSUInteger rgb = value.unsignedIntegerValue;
    return [NSColor colorWithSRGBRed:((rgb >> 16) & 255)/255.0 green:((rgb >> 8) & 255)/255.0 blue:(rgb & 255)/255.0 alpha:1];
}
static inline NSImage *TXCategorySwatch(NSNumber *value) {
    return [NSImage imageWithSize:NSMakeSize(14,14) flipped:NO drawingHandler:^BOOL(NSRect rect) {
        [TXCategoryColor(value) setFill];
        [[NSBezierPath bezierPathWithOvalInRect:NSInsetRect(rect,2,2)] fill];
        return YES;
    }];
}
static inline NSAttributedString *TXCategorizedTitle(NSString *name, NSDictionary *category, NSFont *font, NSColor *textColor) {
    NSString *prefix = category ? @"●  " : @"";
    NSMutableAttributedString *text = [[NSMutableAttributedString alloc] initWithString:[prefix stringByAppendingString:TXString(name)]
        attributes:@{NSFontAttributeName:font, NSForegroundColorAttributeName:textColor}];
    if (category) [text addAttribute:NSForegroundColorAttributeName value:TXCategoryColor(category[@"Color"]) range:NSMakeRange(0,1)];
    return text;
}
static inline void TXCategoryMenuItem(NSPopUpButton *pop, NSDictionary *category, NSNumber *identifier) {
    TXItem(pop,category[@"Name"],identifier);
    pop.itemArray.lastObject.image = TXCategorySwatch(category[@"Color"]);
}
// Both windows discard their controls on close. Keep only the active list criteria.
extern NSDictionary *TXListFilters;
static inline void TXRememberFilters(NSSearchField *search, NSPopUpButton *category, NSPopUpButton *source) {
    TXListFilters = @{@"query":[(search.currentEditor.string ?: search.stringValue) copy], @"category":category.titleOfSelectedItem ?: @"全部",
        @"source":source.selectedItem.representedObject ?: @""};
}
static inline NSPopUpButton *TXCategoryPopup(id target, SEL action) {
    NSPopUpButton *pop = TXPopup(@[@"今日",@"全部",@"未开始",@"进行中",@"已完成",@"已搁置",@"归档",@"收件箱"],target,action);
    [pop selectItemWithTitle:TXListFilters[@"category"] ?: @"全部"];
    pop.accessibilityLabel = @"任务状态";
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
static inline NSString *TXScheduledDay(NSDictionary *task) {
    NSString *start = TXString(task[@"ScheduledAt"]);
    return start.length >= 16 ? [start substringToIndex:10] : @"";
}

static inline NSString *TXTimeBlock(NSDictionary *task) {
    NSString *start = TXString(task[@"ScheduledAt"]);
    if (start.length < 16) return @"";
    NSString *clock = [start substringFromIndex:11];
    NSInteger end = [clock substringToIndex:2].integerValue * 60 + [clock substringFromIndex:3].integerValue + [task[@"DurationMinutes"] integerValue];
    return [NSString stringWithFormat:@"%@–%02ld:%02ld",clock,(long)(end/60),(long)(end%60)];
}

static inline BOOL TXMatchesStatusFilter(NSDictionary *task, NSInteger category, NSString *today) {
    NSInteger state = [task[@"State"] integerValue];
    if ([task[@"Archived"] boolValue] || category == 6) return [task[@"Archived"] boolValue] && category == 6;
    if (category == 7) return state == 0 && ![task[@"DeletedAt"] longLongValue] && ![task[@"ProjectFollowUp"] boolValue] &&
        ![task[@"ProjectID"] longLongValue] && ![task[@"CategoryID"] longLongValue] && ![task[@"ParentID"] longLongValue] &&
        !TXString(task[@"Due"]).length && !TXString(task[@"PlannedOn"]).length && !TXString(task[@"ScheduledAt"]).length;
    if (category != 0) return category == 1 || category == state + 2;
    if (state == 2 || state == 3) return NO;
    if ([task[@"ProjectFollowUp"] boolValue]) return [task[@"ReminderAt"] doubleValue] > 0 && [task[@"ReminderAt"] doubleValue] <= NSDate.date.timeIntervalSince1970;
    return [task[@"PlannedOn"] isEqual:today] || [TXScheduledDay(task) isEqual:today] || (TXString(task[@"Due"]).length && [task[@"Due"] compare:today] != NSOrderedDescending) ||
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

NSDate *TXPickDate(NSString *title, NSDate *initial, BOOL includeTime);
