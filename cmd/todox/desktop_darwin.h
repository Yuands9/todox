#pragma once

void TXShowStartupError(const char *message);
char *TXReplacementDirectory(const char *parent, char **message);
void TXActivateExisting(const char *path);
void TXObserveActivation(const char *path);
void TXStopObservingActivation(void);
int TXLoginStartup(void);
char *TXSetLoginStartup(int enabled);
char *TXCredentialAccount(const char *dir, const char *profile, const char *endpoint, const char *kind);
int TXLoadAISecret(const char *account, char **secret, unsigned long *length);
int TXWriteAISecret(const char *account, const char *secret, unsigned long length);
char *TXKeychainError(int status);
