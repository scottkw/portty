package main

/*
#cgo darwin CFLAGS: -x objective-c
#cgo darwin LDFLAGS: -framework Cocoa
#include <stdlib.h>

// Implemented in reopen_darwin.m.
int porttyAnswerReopen(const char *className);
*/
import "C"

import "unsafe"

// appDelegate is the class Wails makes the app's delegate; tests swap it.
var appDelegate = "AppDelegate"

// answerReopen makes a double-click in Finder, a click in the Dock and open -a show the window of a
// running Portty, also after Quit GUI Only (reopen_darwin.m). Call it before wails.Run.
func answerReopen() bool {
	name := C.CString(appDelegate)
	defer C.free(unsafe.Pointer(name))
	return C.porttyAnswerReopen(name) != 0
}

// porttyReopened is called on the main thread. It does what the menu bar icon does; without that icon
// (a start from the disk image, which never shows the window) it does nothing.
//
//export porttyReopened
func porttyReopened() { onTrayShow() }
