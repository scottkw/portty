package main

/*
#cgo darwin CFLAGS: -x objective-c
#cgo darwin LDFLAGS: -framework Cocoa -framework UniformTypeIdentifiers

#include <stdlib.h>

// Implemented in openwith_darwin.m.
int porttyTextApp(char *path, int len);
int porttyAppInfo(const char *app, char *name, int nameLen, char *bundle, int bundleLen);
int porttyOpenInApp(const char *app, const char *file, char *errbuf, int errlen);
*/
import "C"

import (
	"errors"
	"testing"
	"unsafe"
)

// Files of a server open only in an app that is named (openwith_darwin.m), never by what macOS would choose for the
// file: that runs a .command or an app. A test binary refuses before any call to macOS.

var (
	errOpenInTest = errors.New("refusing to ask macOS for an app from a test binary")
	errNoTextApp  = errors.New("this Mac has no app for text files")
	errNoSuchApp  = errors.New("the app isn't there")
)

// defaultTextApp is the full path of the Mac's app for plain text.
func defaultTextApp() (string, error) {
	if testing.Testing() {
		return "", errOpenInTest
	}
	var path [1025]C.char // PATH_MAX
	if C.porttyTextApp(&path[0], C.int(len(path))) != 0 {
		return "", errNoTextApp
	}
	return C.GoString(&path[0]), nil
}

// appInfo is what Finder calls the app at this path, and its bundle ID.
func appInfo(app string) (name, bundle string, err error) {
	if testing.Testing() {
		return "", "", errOpenInTest
	}
	capp := C.CString(app)
	defer C.free(unsafe.Pointer(capp))
	var cname, cbundle [512]C.char
	if C.porttyAppInfo(capp, &cname[0], C.int(len(cname)), &cbundle[0], C.int(len(cbundle))) != 0 {
		return "", "", errNoSuchApp
	}
	return C.GoString(&cname[0]), C.GoString(&cbundle[0]), nil
}

// openInApp opens file in the app at this path and in no other, and returns once macOS says how that went. The
// error is in macOS's words.
func openInApp(app, file string) error {
	if testing.Testing() {
		return errOpenInTest
	}
	capp, cfile := C.CString(app), C.CString(file)
	defer C.free(unsafe.Pointer(capp))
	defer C.free(unsafe.Pointer(cfile))
	var buf [512]C.char
	if C.porttyOpenInApp(capp, cfile, &buf[0], C.int(len(buf))) != 0 {
		return errors.New(C.GoString(&buf[0]))
	}
	return nil
}
