#import <Cocoa/Cocoa.h>
#import <ApplicationServices/ApplicationServices.h>
#import <Vision/Vision.h>
#import <ImageIO/ImageIO.h>
#import "desktop_darwin.h"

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

char *txSelectedText(char **source, char **error) {
    @autoreleasepool {
        if (!AXIsProcessTrustedWithOptions((__bridge CFDictionaryRef)@{(__bridge NSString *)kAXTrustedCheckOptionPrompt:@YES})) {
            *error = strdup("请在「系统设置 → 隐私与安全性 → 辅助功能」中允许 TodoX，然后返回原应用重试选区快捷键。");
            return NULL;
        }
        AXUIElementRef system = AXUIElementCreateSystemWide();
        CFTypeRef focused = NULL, value = NULL;
        if (AXUIElementCopyAttributeValue(system, kAXFocusedUIElementAttribute, &focused) == kAXErrorSuccess &&
            focused && CFGetTypeID(focused) == AXUIElementGetTypeID()) {
            AXUIElementCopyAttributeValue((AXUIElementRef)focused, kAXSelectedTextAttribute, &value);
        }
        NSString *text = value && CFGetTypeID(value) == CFStringGetTypeID() ? (__bridge NSString *)value : nil;
        char *result = text.length ? strdup(text.UTF8String) : NULL;
        if (focused) CFRelease(focused);
        if (value) CFRelease(value);
        CFRelease(system);
        if (result) *source = strdup((NSWorkspace.sharedWorkspace.frontmostApplication.localizedName ?: @"").UTF8String);
        else *error = strdup("原应用没有提供选中文字。可以复制内容后，在新建任务中粘贴。");
        return result;
    }
}
