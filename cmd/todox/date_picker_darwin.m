#import "workspace_ui_darwin.h"

@interface TXDateSelection : NSObject
@property NSTextField *dateField;
@property NSDateFormatter *dateFormat;
- (void)calendarChanged:(NSDatePicker *)sender;
@end

@implementation TXDateSelection
- (void)calendarChanged:(NSDatePicker *)sender {
    self.dateField.stringValue = [self.dateFormat stringFromDate:sender.dateValue];
}
@end

NSDate *TXPickDate(NSString *title, NSDate *initial, BOOL includeTime) {
    NSDate *start = initial ?: [NSDate.date dateByAddingTimeInterval:includeTime ? 3600 : 0];
    NSDateFormatter *dateFormat = TXFormatter(@"yyyy-MM-dd");
    NSDateFormatter *clockFormat = TXFormatter(@"HH:mm");
    NSDateFormatter *resultFormat = includeTime ? TXFormatter(@"yyyy-MM-dd HH:mm") : dateFormat;

    TXDateSelection *selection = [TXDateSelection new];
    selection.dateFormat = dateFormat;
    selection.dateField = TXField([dateFormat stringFromDate:start],@"YYYY-MM-DD");
    NSTextField *clock = includeTime ? TXField([clockFormat stringFromDate:start],@"HH:MM") : nil;

    NSDatePicker *calendar = [NSDatePicker new];
    calendar.datePickerStyle = NSDatePickerStyleClockAndCalendar;
    calendar.datePickerElements = NSDatePickerElementFlagYearMonthDay;
    calendar.calendar = [[NSCalendar alloc] initWithCalendarIdentifier:NSCalendarIdentifierGregorian];
    calendar.dateValue = start;
    calendar.target = selection;
    calendar.action = @selector(calendarChanged:);
    [calendar sizeToFit];

    NSView *content = [[NSView alloc] initWithFrame:NSMakeRect(0,0,304,NSHeight(calendar.frame)+90)];
    NSStackView *stack = TXStack(YES,@[]);
    TXFill(content,stack,8);
    NSStackView *fields = TXStack(NO,clock ? @[selection.dateField,clock] : @[selection.dateField]);
    TXWide(stack,fields);
    [stack addArrangedSubview:calendar];
    NSTextField *errorLabel = TXLabel(@"");
    errorLabel.textColor = NSColor.systemRedColor;
    [stack addArrangedSubview:errorLabel];

    NSAlert *dialog = [NSAlert new];
    dialog.messageText = title;
    dialog.accessoryView = content;
    [dialog addButtonWithTitle:@"确定"];
    [dialog addButtonWithTitle:@"取消"];
    dialog.window.initialFirstResponder = selection.dateField;
    while ([dialog runModal] == NSAlertFirstButtonReturn) {
        NSString *date = [selection.dateField.stringValue stringByTrimmingCharactersInSet:NSCharacterSet.whitespaceCharacterSet];
        NSString *clockText = [clock.stringValue stringByTrimmingCharactersInSet:NSCharacterSet.whitespaceCharacterSet];
        NSString *value = clock ? [NSString stringWithFormat:@"%@ %@",date,clockText] : date;
        NSDate *parsed = [resultFormat dateFromString:value];
        if (parsed && [[resultFormat stringFromDate:parsed] isEqualToString:value]) return parsed;
        errorLabel.stringValue = clock ? @"请输入有效的日期和时间" : @"请输入有效的日期";
    }
    return nil;
}
