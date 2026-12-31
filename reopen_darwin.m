// reopen_darwin.m: opening Portty again shows its window (31-10).
//
// After Quit GUI Only the window is off the screen (orderOut) and AppKit only brings back one that is
// in the Dock. Wails v2.10.2's AppDelegate has no answer to "open again", so this adds it. If Wails
// ever brings its own, nothing is added and TestReopen_Installed fails.

#import <Cocoa/Cocoa.h>
#import <objc/runtime.h>

extern void porttyReopened(void);

static BOOL porttyShouldHandleReopen(id self, SEL _cmd, NSApplication *app, BOOL hasVisibleWindows) {
	porttyReopened();
	return YES;
}

// porttyAnswerReopen reports whether the class answers with the function above.
int porttyAnswerReopen(const char *className) {
	Class delegate = objc_getClass(className);
	SEL sel = @selector(applicationShouldHandleReopen:hasVisibleWindows:);
	if (delegate == Nil) {
		return 0;
	}
	class_addMethod(delegate, sel, (IMP)porttyShouldHandleReopen, "B@:@B");
	return class_getMethodImplementation(delegate, sel) == (IMP)porttyShouldHandleReopen;
}
