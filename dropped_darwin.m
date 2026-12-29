// dropped_darwin.m: which files were in the last drag on this Mac (Portty 30-06).
// Kept in its own .m file, like trash_darwin.m, so ObjC symbols are compiled once by cgo.
//
// Wails hands every dragged link on as a path, also one of a web page, and a message of the page
// can look the same to it as a drop. The pasteboard tells files from links, and no page writes it.

#import <AppKit/AppKit.h>
#include <stdlib.h>
#include <string.h>

// porttyFilesOnPasteboard returns the paths of the files and folders on the pasteboard with this
// name, that of drags without one. Each ends with a NUL, *n counts the bytes. The caller frees it.
char *porttyFilesOnPasteboard(const char *name, int *n) {
	*n = 0;
	@autoreleasepool {
		@try {
			NSPasteboard *pb = [NSPasteboard pasteboardWithName:name[0] == 0 ? NSPasteboardNameDrag : [NSString stringWithUTF8String:name]];
			NSArray<NSURL *> *urls = [pb readObjectsForClasses:@[ [NSURL class] ]
								   options:@{NSPasteboardURLReadingFileURLsOnlyKey : @YES}];
			NSMutableData *all = [NSMutableData data];
			for (NSURL *url in urls) {
				const char *path = [url fileSystemRepresentation]; // as Wails writes it: the two are compared
				if (path != NULL) {
					[all appendBytes:path length:strlen(path) + 1];
				}
			}
			char *out = malloc([all length] + 1);
			if (out != NULL) {
				memcpy(out, [all bytes], [all length]);
				*n = (int)[all length];
			}
			return out;
		} @catch (NSException *e) {
			return NULL;
		}
	}
}
