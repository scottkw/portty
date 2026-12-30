// openwith_darwin.m: the Mac's app for text, and one file opened in one named app (Phase 31, FILE-02).
// Kept in its own .m file, like trash_darwin.m, so ObjC symbols are compiled once by cgo.
//
// openURLs:withApplicationAtURL: gives the file to that app as a document. openURL: alone, and the open command
// without -a, let macOS choose: a .command file runs in Terminal then, and an app starts.

#import <Cocoa/Cocoa.h>
#import <UniformTypeIdentifiers/UniformTypeIdentifiers.h>
#include <string.h>

int porttyTextApp(char *path, int len) {
	@autoreleasepool {
		NSURL *app = [[NSWorkspace sharedWorkspace] URLForApplicationToOpenContentType:UTTypePlainText];
		return app != nil && [app getFileSystemRepresentation:path maxLength:(NSUInteger)len] ? 0 : 1;
	}
}

int porttyAppInfo(const char *app, char *name, int nameLen, char *bundle, int bundleLen) {
	@autoreleasepool {
		NSFileManager *files = [NSFileManager defaultManager];
		NSString *path = [files stringWithFileSystemRepresentation:app length:strlen(app)];
		NSBundle *is = path == nil ? nil : [NSBundle bundleWithPath:path];
		if (is == nil || is.bundleIdentifier == nil) {
			return 1;
		}
		NSString *shown = [files displayNameAtPath:path];
		if ([shown.pathExtension caseInsensitiveCompare:@"app"] == NSOrderedSame) { // Finder can show all endings
			shown = shown.stringByDeletingPathExtension;
		}
		const char *n = shown.UTF8String, *b = is.bundleIdentifier.UTF8String;
		strlcpy(name, n == NULL ? "" : n, (size_t)nameLen);
		strlcpy(bundle, b == NULL ? "" : b, (size_t)bundleLen);
		return 0;
	}
}

// porttyOpenInApp waits for macOS's answer, so it isn't for the main thread. 0 on success, else 1 with the
// description in errbuf.
int porttyOpenInApp(const char *app, const char *file, char *errbuf, int errlen) {
	@autoreleasepool {
		// The bytes as they are: a name needn't have an NSString.
		NSURL *in = [NSURL fileURLWithFileSystemRepresentation:app isDirectory:YES relativeToURL:nil];
		NSURL *what = [NSURL fileURLWithFileSystemRepresentation:file isDirectory:NO relativeToURL:nil];
		NSWorkspaceOpenConfiguration *how = [NSWorkspaceOpenConfiguration configuration];
		how.allowsRunningApplicationSubstitution = NO; // this app, not another copy of it
		dispatch_semaphore_t answered = dispatch_semaphore_create(0);
		__block int failed = 0;
		[[NSWorkspace sharedWorkspace] openURLs:@[ what ]
		                    withApplicationAtURL:in
		                           configuration:how
		                       completionHandler:^(NSRunningApplication *running, NSError *err) {
			if (err != nil || running == nil) {
				failed = 1;
				const char *msg = err.localizedDescription.UTF8String;
				strlcpy(errbuf, msg == NULL ? "macOS didn't say why" : msg, (size_t)errlen);
			}
			dispatch_semaphore_signal(answered);
		}];
		dispatch_semaphore_wait(answered, DISPATCH_TIME_FOREVER);
		dispatch_release(answered);
		return failed;
	}
}
