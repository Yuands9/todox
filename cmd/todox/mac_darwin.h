#pragma once

void TXRun(void);
void TXShowStartupError(const char *message);
void TXActivateExisting(const char *dir);
char *TXReplacementDirectory(const char *parent, char **message);
#ifdef __OBJC__
#import <Cocoa/Cocoa.h>
// NSJSONSerialization must see CFBoolean, including when C comparisons return int.
static inline NSNumber *TXBool(BOOL value) { return [NSNumber numberWithBool:value]; }
id TXCall(NSString *op, NSDictionary *args);
void TXShowWorkspace(void);
void TXFocusTaskSearch(void);
void TXNewProject(void);
void TXRefreshWorkspace(void);
void TXHideWorkspace(void);
BOOL TXCloseTaskEditor(void);
BOOL TXRestoreInProgress(void);
void TXEditTask(NSDictionary *draft);
void TXShowQuick(void);
void TXShowSettings(void);
NSString *TXHotkeyError(NSString *quick, NSString *capture);
void TXUpdateSchedule(void);
void TXCheckUpdate(BOOL manual);
void TXShellReload(void);
void TXPlayBallReaction(int reaction);
NSStackView *TXReminderBanner(BOOL compact);
#endif
