#import "mac_darwin.h"

static NSTimer *updateTimer;
static BOOL checking;
static NSString *offered;

void TXCheckUpdate(BOOL manual) {
    if(checking)return;
    checking=YES;
    dispatch_async(dispatch_get_global_queue(QOS_CLASS_UTILITY,0),^{
        NSDictionary *release=TXCall(manual ? @"update" : @"quietUpdate",@{});
        dispatch_async(dispatch_get_main_queue(),^{
            checking=NO;
            if(!release || (!manual && (!release[@"tag"] || [offered isEqual:release[@"tag"]])))return;
            NSAlert *alert=[NSAlert new];
            if (!release[@"tag"]) { alert.messageText=@"目前没有适用于这台 Mac 的更新包。"; [alert runModal]; return; }
            offered=release[@"tag"];
            alert.messageText=[NSString stringWithFormat:@"TodoX %@ 可下载",offered];
            NSString *notes=release[@"notes"] ?: @"";
            alert.informativeText=[notes substringToIndex:MIN(420,notes.length)];
            [alert addButtonWithTitle:@"下载更新并重启"]; [alert addButtonWithTitle:@"稍后"]; [alert addButtonWithTitle:@"查看发布页"];
            NSModalResponse choice=[alert runModal];
            if (choice == NSAlertThirdButtonReturn) [NSWorkspace.sharedWorkspace openURL:[NSURL URLWithString:release[@"url"]]];
            if (choice != NSAlertFirstButtonReturn || !TXCloseTaskEditor()) return;
            checking=YES;
            NSPanel *progress=[[NSPanel alloc] initWithContentRect:NSMakeRect(0,0,320,90)
                           styleMask:NSWindowStyleMaskTitled backing:NSBackingStoreBuffered defer:NO];
            progress.title=@"正在下载并验证更新";
            NSProgressIndicator *indicator=[[NSProgressIndicator alloc] initWithFrame:NSMakeRect(20,35,280,20)];
            [progress.contentView addSubview:indicator]; [indicator startAnimation:nil]; [progress center]; [progress orderFront:nil];
            dispatch_async(dispatch_get_global_queue(QOS_CLASS_UTILITY,0),^{
                id installed=TXCall(@"installUpdate",@{@"text":release[@"tag"]});
                dispatch_async(dispatch_get_main_queue(),^{
                    [indicator stopAnimation:nil]; [progress orderOut:nil]; checking=NO;
                    if (installed) [NSApp terminate:nil];
                });
            });
        });
    });
}

void TXUpdateSchedule(void) {
    BOOL on=[TXCall(@"settings",@{})[@"auto_update"] boolValue];
    if(!on){[updateTimer invalidate];updateTimer=nil;return;}
    if(updateTimer)return;
    updateTimer=[NSTimer scheduledTimerWithTimeInterval:6*3600 repeats:YES block:^(NSTimer *timer){TXCheckUpdate(NO);}];
    updateTimer.fireDate=[NSDate dateWithTimeIntervalSinceNow:10];
    updateTimer.tolerance=2;
}
