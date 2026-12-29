// trash_darwin.m — moves a path to the user's Trash (Phase 18, UPD-05/UPD-06).
// Kept in its own .m file, like terminate_darwin.m, so ObjC symbols are
// compiled once by cgo.
//
// NSFileManager trashItemAtURL, not a Finder AppleEvent: no Automation prompt
// on an unattended Mac, and the item stays recoverable by hand from the Trash
// (CONTEXT: the old Portty.app goes to the Trash, never deleted). It needs only
// Foundation, so the installer process, which never starts NSApplication, can
// call it synchronously.

#import <Foundation/Foundation.h>
#include <string.h>
#include <sys/stat.h>

// porttyTrashItem moves path to the Trash. 0 on success; otherwise 1, or 2 on a disk
// without a Trash, with the error's description in errbuf (always NUL-terminated).
int porttyTrashItem(const char *path, char *errbuf, int errlen) {
	@autoreleasepool {
		// The bytes as they are: a name that isn't text has no NSString. fileURLWithPath
		// would also call a link to a folder a folder.
		struct stat is;
		BOOL folder = lstat(path, &is) == 0 && S_ISDIR(is.st_mode);
		NSURL *url = [NSURL fileURLWithFileSystemRepresentation:path isDirectory:folder relativeToURL:nil];
		NSError *err = nil;
		if ([[NSFileManager defaultManager] trashItemAtURL:url resultingItemURL:nil error:&err]) {
			return 0;
		}
		const char *msg = err == nil ? "trash failed" : [[err localizedDescription] UTF8String];
		if (errlen > 0) {
			strlcpy(errbuf, msg == NULL ? "trash failed" : msg, (size_t)errlen);
		}
		return [err.domain isEqualToString:NSCocoaErrorDomain] && err.code == NSFeatureUnsupportedError ? 2 : 1;
	}
}
