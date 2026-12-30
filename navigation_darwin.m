// navigation_darwin.m: the rule for every navigation of the window (31-01).
//
// Wails v2.10.2 makes WailsContext the web view's navigation delegate but gives it no method that
// decides about a navigation, so WebKit allows all of them. This adds the missing method to that
// class. If Wails ever brings its own, nothing is added, guardNavigation says no, and
// TestNavigation_Installed fails.

#import <WebKit/WebKit.h>
#import <objc/runtime.h>

extern int porttyMayNavigate(char *url, int newWindow, int mainFrame);

static void porttyDecide(id self, SEL _cmd, WKWebView *webView, WKNavigationAction *action, void (^decide)(WKNavigationActionPolicy)) {
	WKFrameInfo *target = action.targetFrame;
	const char *url = action.request.URL.absoluteString.UTF8String;
	int ok = porttyMayNavigate((char *)(url ?: ""), target == nil, target.isMainFrame);
	decide(ok ? WKNavigationActionPolicyAllow : WKNavigationActionPolicyCancel);
}

// porttyGuardNavigation reports whether the class answers with the rule above.
int porttyGuardNavigation(const char *className) {
	Class delegate = objc_getClass(className);
	SEL sel = @selector(webView:decidePolicyForNavigationAction:decisionHandler:);
	if (delegate == Nil) {
		return 0;
	}
	class_addMethod(delegate, sel, (IMP)porttyDecide, "v@:@@@?");
	return class_getMethodImplementation(delegate, sel) == (IMP)porttyDecide;
}
