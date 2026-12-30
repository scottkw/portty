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
	"fmt"
	"os"
	"os/exec"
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

// trashItemCmd is internal, so not in the usage: `portty trash-item PATH`, one process per item.
const trashItemCmd = "trash-item"

const exitNoTrash = 3 // not 2: a crash of Go exits with that

// runTrashItem is that process. It says macOS's reason on stdout, never the path.
func runTrashItem(args []string) int {
	if len(args) != 1 {
		return 1
	}
	err := trashItem(args[0])
	if err == nil {
		return 0
	}
	fmt.Print(err)
	if errors.As(err, new(noTrashError)) {
		return exitNoTrash
	}
	return 1
}

// trashItemApart is trashItem in a process of its own. In a running app macOS records at once
// only the first item's way back; the others have no Put Back in Finder (seen on macOS 27.3).
func trashItemApart(path string) error {
	exe, err := os.Executable()
	if err != nil || testing.Testing() { // a test binary would run its tests again
		return trashItem(path)
	}
	return trashItemWith(exe, path)
}

func trashItemWith(exe, path string) error {
	out, err := exec.Command(exe, trashItemCmd, path).Output()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return nil
	case !errors.As(err, &exit): // it never ran: the app was moved or deleted
		return trashItem(path)
	case exit.ExitCode() == exitNoTrash:
		return noTrashError(out)
	case len(out) == 0:
		return errors.New("trash: trash failed")
	}
	return errors.New(string(out))
}
