package main

/*
#cgo darwin CFLAGS: -x objective-c
#cgo darwin LDFLAGS: -framework Cocoa -framework UniformTypeIdentifiers

#include <stdlib.h>

// Implemented in openwith_darwin.m.
int porttyTextApp(char *path, int len);
int porttyAppInfo(const char *app, char *name, int nameLen, char *bundle, int bundleLen);
int porttyEditsText(const char *app, char *bundle, int bundleLen);
int porttyOpenInApp(const char *app, const char *file, char *errbuf, int errlen);
*/
import "C"

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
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

// terminals are the apps that never get a server's file: they could run it. The list stands beside what an app says of
// itself because Warp, for one, says that it edits plain text. By bundle ID, and with what follows it after a dot or a
// hyphen: a Warp-Stable, a Ghostty of its developers.
var terminals = []string{
	"com.apple.Terminal", "com.googlecode.iterm2", "com.mitchellh.ghostty", "net.kovidgoyal.kitty", "com.github.wez.wezterm",
	"org.alacritty", "io.alacritty", "dev.warp.Warp", "co.zeit.hyper", "org.tabby",
	"app.portty.Portty",
}

// editsText reports whether an app may get texts of servers, and its bundle ID: whether it says in its own bundle that
// it edits plain text, and is no terminal. It starts nothing and asks nobody, so it works in a test too.
func editsText(app string) (id string, ok bool) {
	if !strings.EqualFold(filepath.Ext(app), ".app") {
		return "", false
	}
	capp := C.CString(app)
	defer C.free(unsafe.Pointer(capp))
	var bundle [512]C.char
	if C.porttyEditsText(capp, &bundle[0], C.int(len(bundle))) != 0 {
		return "", false
	}
	id = C.GoString(&bundle[0])
	return id, id != "" && !slices.ContainsFunc(terminals, func(t string) bool {
		return len(id) >= len(t) && strings.EqualFold(id[:len(t)], t) && (len(id) == len(t) || strings.ContainsRune(".-", rune(id[len(t)])))
	})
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
