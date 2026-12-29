package main

/*
#cgo darwin CFLAGS: -x objective-c
#cgo darwin LDFLAGS: -framework AppKit

#include <stdlib.h>

// Implemented in dropped_darwin.m.
char *porttyFilesOnPasteboard(const char *name, int *n);
*/
import "C"

import (
	"strings"
	"testing"
	"unsafe"
)

// droppedPaths are the files and folders of the last drag on this Mac, as macOS has them. No
// test may read the user's.
var droppedPaths = func() []string {
	if testing.Testing() {
		return nil
	}
	return filesOnPasteboard("")
}

// filesOnPasteboard are the full paths on a pasteboard, "" for that of drags. Links to
// anything but a file aren't among them.
func filesOnPasteboard(name string) []string {
	cname := C.CString(name)
	defer C.free(unsafe.Pointer(cname))
	var n C.int
	paths := C.porttyFilesOnPasteboard(cname, &n)
	defer C.free(unsafe.Pointer(paths))
	if n == 0 {
		return nil
	}
	return strings.Split(C.GoStringN(paths, n-1), "\x00")
}
