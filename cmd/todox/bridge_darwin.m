#import "mac_darwin.h"
#import <Security/Security.h>

extern char *TXRequest(char *operation, char *arguments);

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

static id invoke(NSString *op, NSDictionary *args) {
    BOOL quiet=[op isEqual:@"quietUpdate"]; if(quiet)op=@"update";
    NSError *error = nil;
    NSData *data = [NSJSONSerialization dataWithJSONObject:args options:0 error:&error];
    if (!data) { TXReport(error.localizedDescription); return nil; }
    NSString *json = [[NSString alloc] initWithData:data encoding:NSUTF8StringEncoding];
    char *response = TXRequest((char *)op.UTF8String, (char *)json.UTF8String);
    // NSData takes ownership of the malloc-allocated Go response.
    NSData *result = [NSData dataWithBytesNoCopy:response length:strlen(response) freeWhenDone:YES];
    NSDictionary *reply = [NSJSONSerialization JSONObjectWithData:result options:0 error:&error];
    if (!reply || reply[@"error"]) { if(!quiet) TXReport(reply[@"error"] ?: error.localizedDescription); return nil; }
    int reaction=[reply[@"reaction"] intValue];
    if (reaction) {
        if (NSThread.isMainThread) TXPlayBallReaction(reaction);
        else dispatch_async(dispatch_get_main_queue(),^{ TXPlayBallReaction(reaction); });
    }
    return reply[@"value"];
}

static NSDictionary *secretQuery(NSDictionary *profile, NSString *kind) {
    NSString *dir=invoke(@"dataDir",@{});
    if (!dir) return nil;
    NSArray *identity = @[dir,profile[@"id"] ?: @"",profile[@"endpoint"] ?: @"",kind];
    NSData *data = [NSJSONSerialization dataWithJSONObject:identity options:0 error:NULL];
    NSString *account = [[NSString alloc] initWithData:data encoding:NSUTF8StringEncoding];
    return @{(__bridge id)kSecClass:(__bridge id)kSecClassGenericPassword,
             (__bridge id)kSecAttrService:@"TodoX AI", (__bridge id)kSecAttrAccount:account};
}

static BOOL credentialResult(OSStatus status) {
    if (status == errSecSuccess) return YES;
    TXReport(CFBridgingRelease(SecCopyErrorMessageString(status,NULL)));
    return NO;
}

BOOL TXWriteSecret(NSDictionary *profile, NSString *kind, NSString *value) {
    NSMutableDictionary *q = [secretQuery(profile,kind) mutableCopy];
    if (!q) return NO;
    if (!value.length) {
        OSStatus status=SecItemDelete((__bridge CFDictionaryRef)q);
        return status==errSecItemNotFound || credentialResult(status);
    }
    NSDictionary *attrs = @{(__bridge id)kSecValueData:[value dataUsingEncoding:NSUTF8StringEncoding]};
    OSStatus status = SecItemUpdate((__bridge CFDictionaryRef)q,(__bridge CFDictionaryRef)attrs);
    if (status == errSecItemNotFound) {
        [q addEntriesFromDictionary:attrs];
        q[(__bridge id)kSecAttrAccessible] = (__bridge id)kSecAttrAccessibleWhenUnlockedThisDeviceOnly;
        status = SecItemAdd((__bridge CFDictionaryRef)q,NULL);
    }
    return credentialResult(status);
}
NSString *TXReadSecret(NSDictionary *profile, NSString *kind) {
    NSMutableDictionary *q = [secretQuery(profile,kind) mutableCopy];
    if (!q) return nil;
    q[(__bridge id)kSecReturnData] = @YES;
    CFTypeRef data = NULL;
    OSStatus status = SecItemCopyMatching((__bridge CFDictionaryRef)q,&data);
    if (status==errSecItemNotFound) return @"";
    if (!credentialResult(status)) return nil;
    return data ? [[NSString alloc] initWithData:CFBridgingRelease(data) encoding:NSUTF8StringEncoding] : @"";
}

id TXCall(NSString *op, NSDictionary *args) {
    if ([op isEqual:@"organize"] || [op isEqual:@"models"]) {
        NSDictionary *profile = args[@"profile"];
        if (!profile) {
            NSDictionary *s = invoke(@"settings",@{});
            NSArray *profiles = s[@"ai_profiles"];
            profile = profiles.firstObject;
            for (NSDictionary *p in profiles) if ([p[@"id"] isEqual:s[@"active_ai_profile"]]) {profile=p;break;}
        }
        if (!profile) { TXReport(@"请先在设置中添加 AI 模型配置。"); return nil; }
        NSMutableDictionary *a = [args mutableCopy]; a[@"profile"] = profile;
        if (![profile[@"provider"] hasSuffix:@"-cli"]) {
            for (NSString *kind in @[@"key",@"headers"]) {
                if ([kind isEqual:@"key"] && [profile[@"auth"] isEqual:@"none"]) { [a removeObjectForKey:kind]; continue; }
                if (![a[kind] length]) {
                    NSString *secret = TXReadSecret(profile,kind); if (!secret) return nil;
                    a[kind] = secret;
                }
            }
        }
        return invoke(op,a);
    }
    id value = invoke(op,args);
    static NSSet *mutations;
    static dispatch_once_t once;
    dispatch_once(&once,^{mutations = [NSSet setWithArray:@[@"saveTask",@"saveStages",@"saveCategory",@"deleteCategory",@"moveCategory",@"setCategoryHidden",@"state",@"urgent",@"archive",@"delete",@"restoreTask",@"planToday",@"skipOccurrence",@"schedule",@"step",@"nextStep",@"reminder",@"notified",@"saveProject",@"savePhase",@"completePhase",@"reopenPhase",@"noteProject",@"saveSettings",@"restore",@"taskBatch",@"sync"]];});
    if (value && [mutations containsObject:op]) {
        dispatch_async(dispatch_get_main_queue(),^{
            [[NSNotificationCenter defaultCenter] postNotificationName:@"TXChanged" object:op];
            if ([op isEqual:@"saveSettings"] || [op isEqual:@"restore"]) TXUpdateSchedule();
        });
    }
    return value;
}

#import <Vision/Vision.h>
#import <ImageIO/ImageIO.h>

// Scale large screenshots before recognition to bound the decoded pixel buffer.
char *TXRecognize(void *bytes, size_t length) {
    @autoreleasepool {
        NSData *data = [NSData dataWithBytesNoCopy:bytes length:length freeWhenDone:NO];
        CGImageSourceRef source = CGImageSourceCreateWithData((__bridge CFDataRef)data,NULL);
        if (!source) return NULL;
        NSDictionary *options = @{(__bridge id)kCGImageSourceCreateThumbnailFromImageAlways:@YES,
                                  (__bridge id)kCGImageSourceCreateThumbnailWithTransform:@YES,
                                  (__bridge id)kCGImageSourceThumbnailMaxPixelSize:@4096};
        CGImageRef image = CGImageSourceCreateThumbnailAtIndex(source,0,(__bridge CFDictionaryRef)options);
        CFRelease(source);
        if (!image) return NULL;
        VNRecognizeTextRequest *req = [VNRecognizeTextRequest new];
        req.recognitionLevel = VNRequestTextRecognitionLevelAccurate;
        req.recognitionLanguages = @[@"zh-Hans",@"en-US"];
        VNImageRequestHandler *handler = [[VNImageRequestHandler alloc] initWithCGImage:image options:@{}];
        CGImageRelease(image);
        if (![handler performRequests:@[req] error:NULL]) return NULL;
        NSMutableArray *lines = [NSMutableArray new];
        for (VNRecognizedTextObservation *line in req.results) {
            NSString *text = [line topCandidates:1].firstObject.string;
            if (text.length) [lines addObject:text];
        }
        return lines.count ? strdup([lines componentsJoinedByString:@"\n"].UTF8String) : NULL;
    }
}
