package main

/*
#cgo darwin CFLAGS: -x objective-c
#cgo darwin LDFLAGS: -framework WebKit
#include <stdlib.h>

// Implemented in navigation_darwin.m.
int porttyGuardNavigation(const char *className);
*/
import "C"

import (
	"log"
	"regexp"
	"strings"
	"sync/atomic"
	"unsafe"
)

// navigationDelegate is the class Wails makes the web view's navigation delegate; tests swap it.
var navigationDelegate = "WailsContext"

// navigationGuarded says that the rule below is in place. Without it no file of a server opens:
// WebKit reports no error for a missing rule.
var navigationGuarded atomic.Bool

// guardNavigation keeps the window on Portty's own page (navigation_darwin.m). Wails takes calls
// from whatever page the window shows, and a page's policy can't stop it from being led away.
// It must run before wails.Run: WebKit asks a delegate only once which methods it has.
func guardNavigation() bool {
	name := C.CString(navigationDelegate)
	defer C.free(unsafe.Pointer(name))
	ok := C.porttyGuardNavigation(name) != 0
	navigationGuarded.Store(ok)
	return ok
}

// ownPage is the page's address as Wails starts it, in development with a port.
var ownPage = regexp.MustCompile(`\Awails://wails(\.localhost:\d+)?/`)

// mayNavigate holds the rule: the window shows only Portty's page, a frame only a preview.
func mayNavigate(url string, mainFrame bool) bool {
	if mainFrame {
		return ownPage.MatchString(url)
	}
	return strings.HasPrefix(url, "blob:") || url == "about:blank"
}

// porttyMayNavigate is called on the main thread for every navigation. A new window has no frame
// and is always refused (navigation_darwin.m). The address isn't logged.
//
//export porttyMayNavigate
func porttyMayNavigate(url *C.char, newWindow, mainFrame C.int) C.int {
	if newWindow == 0 && mayNavigate(C.GoString(url), mainFrame != 0) {
		return 1
	}
	log.Print("navigation: refused to leave Portty's page")
	return 0
}
