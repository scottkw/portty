package main

/*
#cgo darwin CFLAGS: -x objective-c
#cgo darwin LDFLAGS: -framework Foundation

#include <stdlib.h>

// Implemented in trash_darwin.m.
#define PORTTY_NO_TRASH 2
int porttyTrashItem(const char *path, char *errbuf, int errlen);
*/
import "C"

import (
	"errors"
	"testing"
	"unsafe"
)

// noTrashError is the error for a disk that has no Trash, in macOS's words.
type noTrashError string

func (e noTrashError) Error() string { return string(e) }

// trashItem moves path to the user's Trash (trash_darwin.m). A test binary never does: it
// refuses before any cgo call. The error carries macOS's description, never the path, so a
// caller may log it.
func trashItem(path string) error {
	if testing.Testing() {
		return errors.New("refusing to trash from a test binary")
	}
	cpath := C.CString(path)
	defer C.free(unsafe.Pointer(cpath))
	var buf [512]C.char
	switch C.porttyTrashItem(cpath, &buf[0], C.int(len(buf))) {
	case 0:
		return nil
	case C.PORTTY_NO_TRASH:
		return noTrashError("trash: " + C.GoString(&buf[0]))
	}
	return errors.New("trash: " + C.GoString(&buf[0]))
}
