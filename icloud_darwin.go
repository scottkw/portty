package main

/*
#cgo darwin CFLAGS: -x objective-c
#cgo darwin LDFLAGS: -framework Foundation

#include <stdlib.h>

// Implemented in icloud_darwin.m. A returned buffer is malloc'd; NULL means none.
void porttyICloudStart(void);
void *porttyICloudAccount(size_t *len);
int porttyICloudSameAccount(const void *saved, size_t len);
void *porttyICloudRead(int namesOnly, size_t *len);
int porttyICloudWrite(const void *json, size_t len);
*/
import "C"

import (
	"encoding/json"
	"errors"
	"log"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"unicode/utf8"
	"unsafe"

	"github.com/scottkw/portty/internal/cloudsync"
)

// iCloudStore is this Mac's iCloud key-value storage (icloud_darwin.m). It decides nothing. A test
// binary never gets to it: every method refuses before any cgo call. Its calls wait for the main
// thread, so the main thread must not wait for them.
type iCloudStore struct{}

var errNoICloud = errors.New("iCloud isn't available")

var (
	iCloudNotice atomic.Pointer[func(reason int)]
	iCloudEarly  earlyNotice
)

// porttyICloudChanged is called on the main thread.
//
//export porttyICloudChanged
func porttyICloudChanged(reason C.int) {
	if f := iCloudNotice.Load(); f != nil {
		(*f)(int(reason))
		return
	}
	iCloudEarly.said(int(reason), iCloudStore{}.Account())
}

// earlyNotice is what came before Start. The first question about a copy, at launch and with sync off,
// already lets macOS download, and the storage's first word is then not said again after a turn-on.
type earlyNotice struct {
	mu      sync.Mutex
	account []byte // the Apple Account at the storage's first word
	changed bool   // the identity changed, so nobody knows whose records the storage holds now
}

func (e *earlyNotice) said(reason int, account []byte) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if reason == cloudsync.NoticeIdentity {
		e.changed = true
	} else if len(e.account) == 0 {
		e.account = account
	}
}

// counts reports whether the storage has said its first word for the present account. same isn't called with the
// lock held: it waits for the main thread, which may be in said.
func (e *earlyNotice) counts(same func(account []byte) bool) bool {
	e.mu.Lock()
	account, changed := e.account, e.changed
	e.mu.Unlock()
	return !changed && same(account)
}

func (iCloudStore) Start(notice func(reason int)) {
	if testing.Testing() {
		return
	}
	iCloudNotice.Store(&notice)
	C.porttyICloudStart()
	if iCloudEarly.counts(iCloudStore{}.SameAccount) {
		notice(0)
	}
}

// taken copies a buffer of icloud_darwin.m and frees it.
func taken(p unsafe.Pointer, n C.size_t) []byte {
	if p == nil {
		return nil
	}
	defer C.free(p)
	return C.GoBytes(p, C.int(n))
}

func (iCloudStore) Account() []byte {
	if testing.Testing() {
		return nil
	}
	var n C.size_t
	p := C.porttyICloudAccount(&n)
	return taken(p, n)
}

func (iCloudStore) SameAccount(saved []byte) bool {
	if testing.Testing() || len(saved) == 0 {
		return false
	}
	return C.porttyICloudSameAccount(unsafe.Pointer(&saved[0]), C.size_t(len(saved))) != 0
}

func (iCloudStore) HasCopy() bool {
	_, names, _ := readICloud(1) // unread, no copy is seen
	return slices.ContainsFunc(names, cloudsync.ConnectionKey)
}

func (iCloudStore) Read() (values map[string]string, odd []string, err error) { return readICloud(0) }

// readICloud returns the texts, and the keys of everything else; with namesOnly every key is one.
func readICloud(namesOnly C.int) (values map[string]string, odd []string, err error) {
	if testing.Testing() {
		return nil, nil, errNoICloud
	}
	var n C.size_t
	p := C.porttyICloudRead(namesOnly, &n)
	// Each text as base64, so that no odd one can spoil the rest; null is a value that isn't a text.
	var all map[string]*[]byte
	if err := json.Unmarshal(taken(p, n), &all); err != nil {
		log.Printf("icloud sync: reading: %v", err)
		return nil, nil, errNoICloud
	}
	values = map[string]string{}
	for key, value := range all {
		if value == nil {
			odd = append(odd, key)
		} else {
			values[key] = string(*value)
		}
	}
	return values, odd, nil
}

func (iCloudStore) Write(set map[string]string, remove []string) error {
	if testing.Testing() {
		return errNoICloud
	}
	b, err := iCloudChange(set, remove)
	if err != nil {
		return err
	}
	if C.porttyICloudWrite(unsafe.Pointer(&b[0]), C.size_t(len(b))) == 0 {
		return errNoICloud
	}
	return nil
}

// iCloudChange is what porttyICloudWrite reads. It refuses a key that isn't Portty's: a long one
// would end the app.
func iCloudChange(set map[string]string, remove []string) ([]byte, error) {
	for key, value := range set {
		if !cloudsync.KnownKey(key) || !utf8.ValidString(value) {
			return nil, errors.New("refusing a key or a value that isn't Portty's")
		}
	}
	for _, key := range remove {
		if !cloudsync.KnownKey(key) {
			return nil, errors.New("refusing a key that isn't Portty's")
		}
	}
	return json.Marshal(struct {
		Set    map[string]string `json:"set"`
		Remove []string          `json:"remove"`
	}{set, remove})
}
