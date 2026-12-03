#import "workspace_ui_darwin.h"

@interface TXBallView : NSView
@property(nonatomic,copy) NSDictionary *settings;
@property(nonatomic) BOOL trackingPreview;
- (void)playReaction:(int)reaction;
- (NSTimeInterval)reactionRemaining;
@end

void TXBallEntered(void);
void TXBallExited(void);
void TXBallDragged(void);
void TXBallReleased(void);
void TXTogglePanel(void);
NSMenu *TXShellMenu(void);
NSDictionary *TXResetShortcuts(void);
