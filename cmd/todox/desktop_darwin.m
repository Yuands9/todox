#import "desktop_darwin.h"
#import <Cocoa/Cocoa.h>
#import <Security/Security.h>
#import <ServiceManagement/ServiceManagement.h>

char *TXReplacementDirectory(const char *parent, char **message) {
    @autoreleasepool {
        NSURL *volume = [NSURL fileURLWithFileSystemRepresentation:parent isDirectory:YES relativeToURL:nil];
        NSError *error = nil;
        NSURL *dir = [NSFileManager.defaultManager URLForDirectory:NSItemReplacementDirectory
            inDomain:NSUserDomainMask appropriateForURL:volume create:YES error:&error];
        if (!dir) {
            *message = strdup((error.localizedDescription ?: @"无法创建临时导出目录").UTF8String);
            return NULL;
        }
        return strdup(dir.fileSystemRepresentation);
    }
}

static void TXReport(NSString *text) {
    void (^show)(void) = ^{
        NSAlert *alert = [NSAlert new];
        alert.messageText = @"TodoX"; alert.informativeText = text ?: @"操作失败";
        [alert runModal];
    };
    if (NSThread.isMainThread) show(); else dispatch_async(dispatch_get_main_queue(), show);
}

void TXShowStartupError(const char *message) {
    @autoreleasepool {
        [NSApplication.sharedApplication setActivationPolicy:NSApplicationActivationPolicyRegular];
        [NSApplication.sharedApplication activateIgnoringOtherApps:YES];
        TXReport([NSString stringWithUTF8String:message]);
    }
}

static NSString *const activationName = @"TodoX.OpenWorkspace";
extern void txReopenWorkbench(void);

@interface TXActivationObserver : NSObject
@end

@implementation TXActivationObserver
- (void)reopen:(NSNotification *)notification {
    dispatch_async(dispatch_get_main_queue(), ^{ txReopenWorkbench(); });
}
@end

static TXActivationObserver *activationObserver;

void TXActivateExisting(const char *path) {
    @autoreleasepool {
        [NSDistributedNotificationCenter.defaultCenter postNotificationName:activationName
            object:[NSString stringWithUTF8String:path] userInfo:nil deliverImmediately:YES];
    }
}

void TXObserveActivation(const char *path) {
    activationObserver = [TXActivationObserver new];
    [NSDistributedNotificationCenter.defaultCenter addObserver:activationObserver selector:@selector(reopen:) name:activationName
        object:[NSString stringWithUTF8String:path] suspensionBehavior:NSNotificationSuspensionBehaviorDeliverImmediately];
}

void TXStopObservingActivation(void) {
    if (!activationObserver) return;
    [NSDistributedNotificationCenter.defaultCenter removeObserver:activationObserver];
    activationObserver = nil;
}

int TXLoginStartup(void) {
    if (@available(macOS 13.0, *)) {
        SMAppServiceStatus status = SMAppService.mainAppService.status;
        return status == SMAppServiceStatusEnabled || status == SMAppServiceStatusRequiresApproval;
    }
    return 0;
}

char *TXSetLoginStartup(int enabled) {
    @autoreleasepool {
        if (@available(macOS 13.0, *)) {
            SMAppService *service = SMAppService.mainAppService;
            NSError *error = nil;
            BOOL ok = enabled ? [service registerAndReturnError:&error] : [service unregisterAndReturnError:&error];
            if (ok || (enabled && service.status == SMAppServiceStatusRequiresApproval)) return NULL;
            return strdup((error.localizedDescription ?: @"无法修改登录项").UTF8String);
        }
        return strdup("登录项需要 macOS 13 或更新版本");
    }
}

char *TXCredentialAccount(const char *dir, const char *profile, const char *endpoint, const char *kind) {
    @autoreleasepool {
        NSArray *identity = @[[NSString stringWithUTF8String:dir], [NSString stringWithUTF8String:profile],
            [NSString stringWithUTF8String:endpoint], [NSString stringWithUTF8String:kind]];
        NSData *data = [NSJSONSerialization dataWithJSONObject:identity options:0 error:NULL];
        NSString *account = [[NSString alloc] initWithData:data encoding:NSUTF8StringEncoding];
        return strdup(account.UTF8String);
    }
}

static NSMutableDictionary *aiSecretQuery(const char *account) {
    return [@{(__bridge id)kSecClass:(__bridge id)kSecClassGenericPassword,
        (__bridge id)kSecAttrService:@"TodoX AI", (__bridge id)kSecAttrAccount:[NSString stringWithUTF8String:account]} mutableCopy];
}

int TXLoadAISecret(const char *account, char **secret, unsigned long *length) {
    @autoreleasepool {
        NSMutableDictionary *query = aiSecretQuery(account);
        query[(__bridge id)kSecReturnData] = @YES;
        CFTypeRef result = NULL;
        OSStatus status = SecItemCopyMatching((__bridge CFDictionaryRef)query, &result);
        if (status) return status;
        NSData *value = CFBridgingRelease(result);
        *length = value.length;
        *secret = malloc(MAX(1, value.length));
        if (!*secret) return errSecAllocate;
        [value getBytes:*secret length:value.length];
        return errSecSuccess;
    }
}

int TXWriteAISecret(const char *account, const char *secret, unsigned long length) {
    @autoreleasepool {
        NSMutableDictionary *query = aiSecretQuery(account);
        if (!secret) {
            OSStatus status = SecItemDelete((__bridge CFDictionaryRef)query);
            return status == errSecItemNotFound ? errSecSuccess : status;
        }
        NSData *data = [NSData dataWithBytes:secret length:length];
        NSDictionary *attributes = @{(__bridge id)kSecValueData:data};
        OSStatus status = SecItemUpdate((__bridge CFDictionaryRef)query, (__bridge CFDictionaryRef)attributes);
        if (status == errSecItemNotFound) {
            [query addEntriesFromDictionary:attributes];
            query[(__bridge id)kSecAttrAccessible] = (__bridge id)kSecAttrAccessibleWhenUnlockedThisDeviceOnly;
            status = SecItemAdd((__bridge CFDictionaryRef)query, NULL);
        }
        return status;
    }
}

char *TXKeychainError(int status) {
    @autoreleasepool {
        NSString *message = CFBridgingRelease(SecCopyErrorMessageString(status, NULL));
        return strdup((message ?: @"钥匙串操作失败").UTF8String);
    }
}
