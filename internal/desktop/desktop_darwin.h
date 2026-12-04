#pragma once

typedef struct { int x, y; } TXPoint;
typedef struct { int left, top, right, bottom; } TXRect;

TXPoint txLegacyBallPosition(double x, double y);
void txOpenBall(const char *title, int x, int y, int saved);
void txShowBall(int visible);
void txResetBall(void);
void txCloseBall(void);
void txFocusBall(int focused);
void txStyleBall(int light, int material, int eyes);
void txDockBall(int opacity, int hide, int disableAnimation);
void txTrackBallPreview(int tracking);
void txReactBall(int reaction);
int txBallContainsPointer(void);

void txMoveDesktopWindow(const char *title, TXPoint point);
int txResizeDesktopWindow(const char *title, TXRect bounds);
int txDesktopWindowBounds(const char *title, TXRect *bounds);
void txActivateDesktopWindow(const char *title);
int txDesktopWindowOpacity(const char *title, int opacity);
void txRoundDesktopWindow(const char *title, int radius);
TXPoint txDesktopPointer(void);

char *TXRecognize(void *bytes, unsigned long length);
char *txSelectedText(char **source, char **error);
