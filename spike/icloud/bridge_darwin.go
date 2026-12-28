package main

// bridge_darwin.go: every C prototype and its Go wrapper; the Objective-C is in probe_darwin.m.

/*
#include <stdlib.h>
#cgo darwin CFLAGS: -x objective-c -fobjc-arc -mmacosx-version-min=14.0
#cgo darwin LDFLAGS: -framework Foundation -framework Security -framework AppKit

const char *pb_info(void);
int pb_kv_sync(void);
const char *pb_kv_get(const char *key);
void pb_kv_set(const char *key, const char *value);
const char *pb_kc_get(const char *account);
const char *pb_kc_set(const char *account, const char *value);
const char *pb_kc_delete(const char *account);
void pb_run_loop(void);
void pb_run_app(void);
void pb_window_text(const char *text);
*/
import "C"

import (
	"encoding/json"
	"unsafe"
)

type info struct {
	BundlePath, BundleID string
	KVStore              string   // key-value store entitlement, "" when absent
	Groups               []string // Keychain access group entitlement
	ICloudToken          bool
}

type kvValue struct {
	Value        string
	ChangeReason *int
	ChangedKeys  []string
}

type kcValue struct {
	OSStatus     int
	OSStatusText string
	Value        string
}

// decode copies and frees one JSON result. The .m side builds it from strings and numbers only,
// so a decode error is a bug in this program.
func decode[T any](p *C.char) (v T) {
	defer C.free(unsafe.Pointer(p))
	if err := json.Unmarshal([]byte(C.GoString(p)), &v); err != nil {
		panic(err)
	}
	return v
}

func cString(s string) (*C.char, func()) {
	p := C.CString(s)
	return p, func() { C.free(unsafe.Pointer(p)) }
}

// The Apple calls, replaced by the tests.
var (
	readInfo = func() info { return decode[info](C.pb_info()) }
	kvSync   = func() bool { return C.pb_kv_sync() != 0 }
	kvGet    = func(key string) kvValue {
		k, free := cString(key)
		defer free()
		return decode[kvValue](C.pb_kv_get(k))
	}
	// kvSet with an empty value removes the key.
	kvSet = func(key, value string) {
		k, free := cString(key)
		defer free()
		var v *C.char
		if value != "" {
			var freeValue func()
			v, freeValue = cString(value)
			defer freeValue()
		}
		C.pb_kv_set(k, v)
	}
	kcGet = func(account string) kcValue {
		a, free := cString(account)
		defer free()
		return decode[kcValue](C.pb_kc_get(a))
	}
	kcSet = func(account, value string) kcValue {
		a, free := cString(account)
		defer free()
		v, freeValue := cString(value)
		defer freeValue()
		return decode[kcValue](C.pb_kc_set(a, v))
	}
	kcDelete = func(account string) kcValue {
		a, free := cString(account)
		defer free()
		return decode[kcValue](C.pb_kc_delete(a))
	}
)

func runLoop() { C.pb_run_loop() }
func runApp()  { C.pb_run_app() }

func windowText(s string) {
	p, free := cString(s)
	defer free() // the .m side copies it before it returns
	C.pb_window_text(p)
}
