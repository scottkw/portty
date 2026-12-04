package screencap

// shortcuts_darwin.go: the cgo side of shortcuts_darwin.m, the read of the
// user's symbolic hot keys as JSON. The real read refuses under
// testing.Testing(), so no test reads the host's preferences; tests drive only
// the in-memory sample.

/*
#cgo darwin LDFLAGS: -framework Foundation
#include <stdlib.h>

int pc_symbolic_hotkeys(char **json, int *n);
int pc_symbolic_hotkeys_sample(int kind, char **json, int *n);
*/
import "C"

import (
	"errors"
	"testing"
	"unsafe"
)

// readSymbolicHotKeys returns AppleSymbolicHotKeys as a JSON object keyed by
// id; an absent dictionary is {}.
func readSymbolicHotKeys() ([]byte, error) {
	if testing.Testing() {
		return nil, ErrRefusedInTest
	}
	return hotKeysJSON("reading the symbolic hot keys", func(out **C.char, n *C.int) C.int {
		return C.pc_symbolic_hotkeys(out, n)
	})
}

// symbolicHotKeysJSONForTest runs a synthetic dictionary (see
// pc_symbolic_hotkeys_sample) through the same JSON conversion as the real read.
func symbolicHotKeysJSONForTest(kind int) ([]byte, error) {
	if !testing.Testing() {
		return nil, errors.New("screencap: symbolicHotKeysJSONForTest outside a test binary")
	}
	return hotKeysJSON("converting a sample of symbolic hot keys", func(out **C.char, n *C.int) C.int {
		return C.pc_symbolic_hotkeys_sample(C.int(kind), out, n)
	})
}

// hotKeysJSON takes the malloc'd buffer call fills and frees it.
func hotKeysJSON(what string, call func(**C.char, *C.int) C.int) ([]byte, error) {
	var out *C.char
	var n C.int
	if rc := call(&out, &n); rc != 0 {
		return nil, bridgeErr(what, rc)
	}
	defer C.free(unsafe.Pointer(out))
	return C.GoBytes(unsafe.Pointer(out), n), nil
}
