#import "workspace_ui_darwin.h"

NSArray<NSString *> *TXStates(void) { return @[@"未开始",@"进行中",@"已完成",@"已搁置"]; }

NSString *TXTaskDetail(NSDictionary *task, NSArray *stages) {
    NSMutableArray *info = [NSMutableArray new];
    if ([task[@"Archived"] boolValue]) [info addObject:@"已归档"];
    if ([task[@"ProjectFollowUp"] boolValue]) [info addObject:@"待跟进"];
    if ([task[@"State"] integerValue] == 1) {
        for (NSDictionary *s in stages) {
            if ([s[@"ID"] isEqual:task[@"StageID"]] && [s[@"Name"] length] && ![s[@"Name"] isEqual:@"进行中"]) {
                [info addObject:s[@"Name"]]; break;
            }
        }
    }
    return [info componentsJoinedByString:@" · "];
}

static NSColor *rgb(unsigned color) {
    return [NSColor colorWithSRGBRed:(color>>16)/255.0 green:((color>>8)&255)/255.0 blue:(color&255)/255.0 alpha:1];
}

@interface TXTaskBadge : NSTextField
@property NSInteger state;
@end
@implementation TXTaskBadge
- (NSSize)intrinsicContentSize { return NSMakeSize(51,18); }
- (void)viewDidChangeEffectiveAppearance { [super viewDidChangeEffectiveAppearance]; self.needsDisplay=YES; }
- (void)drawRect:(NSRect)dirty {
    static const unsigned colors[][4] = {
        {0x475569,0xE8EDF2,0xD0D8E2,0x323943}, {0x194F88,0xDCECFB,0xA9D1FF,0x19354F},
        {0x185C39,0xDCF2E4,0x9DE4B6,0x203D30}, {0x774607,0xFBECCF,0xF2CD89,0x483921}
    };
    BOOL dark = [[self.effectiveAppearance bestMatchFromAppearancesWithNames:@[NSAppearanceNameAqua,NSAppearanceNameDarkAqua]] isEqual:NSAppearanceNameDarkAqua];
    const unsigned *pair = colors[self.state]+(dark ? 2 : 0);
    [rgb(pair[1]) setFill];
    [[NSBezierPath bezierPathWithRoundedRect:self.bounds xRadius:8 yRadius:8] fill];
    NSDictionary *attributes = @{NSFontAttributeName:self.font, NSForegroundColorAttributeName:rgb(pair[0])};
    NSSize size = [self.stringValue sizeWithAttributes:attributes];
    [self.stringValue drawAtPoint:NSMakePoint(floor(NSMidX(self.bounds)-size.width/2),floor(NSMidY(self.bounds)-size.height/2)) withAttributes:attributes];
}
@end

@implementation TXTaskStatusLine
+ (instancetype)line {
    TXTaskBadge *badge=[TXTaskBadge labelWithString:@""];
    badge.font=[NSFont systemFontOfSize:11 weight:NSFontWeightSemibold];
    [badge setContentHuggingPriority:NSLayoutPriorityRequired forOrientation:NSLayoutConstraintOrientationHorizontal];
    [badge setContentCompressionResistancePriority:NSLayoutPriorityRequired forOrientation:NSLayoutConstraintOrientationHorizontal];
    NSTextField *detail=TXLabel(@"");
    detail.font=[NSFont systemFontOfSize:11]; detail.textColor=NSColor.secondaryLabelColor;
    detail.lineBreakMode=NSLineBreakByTruncatingTail;
    [detail setContentCompressionResistancePriority:NSLayoutPriorityDefaultLow forOrientation:NSLayoutConstraintOrientationHorizontal];
    TXTaskStatusLine *line=[self stackViewWithViews:@[badge,detail]];
    line.alignment=NSLayoutAttributeCenterY;
    line.spacing=5;
    return line;
}
- (NSTextField *)detail { return (NSTextField *)self.arrangedSubviews[1]; }
- (void)showState:(NSInteger)state detail:(NSString *)detail {
    TXTaskBadge *badge=(TXTaskBadge *)self.arrangedSubviews[0];
    badge.state=MIN(3,MAX(0,state));
    badge.stringValue=TXStates()[badge.state]; badge.accessibilityValue=badge.stringValue;
    badge.needsDisplay=YES;
    self.detail.stringValue=detail ?: @"";
    self.toolTip=detail.length ? [NSString stringWithFormat:@"%@ · %@",badge.stringValue,detail] : badge.stringValue;
}
@end
