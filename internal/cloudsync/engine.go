// Package cloudsync shares the saved connections between the user's Macs through iCloud's key-value
// storage. It knows the keys, the account and when to look; what a record is and which one wins is
// sshconn's (Catalog.Merge). It is plain Go: the storage comes from the app.
package cloudsync

import (
	"path/filepath"
	"strings"
	"sync"

	"github.com/scottkw/portty/internal/sshconn"
)

// connectionKey and a connection's ID are its key in iCloud. The value is the record in JSON.
const connectionKey = "c."

// KnownKey reports whether Portty writes this key. iCloud's storage ends the app when a key is too
// long, so nothing else may be handed to it.
func KnownKey(key string) bool {
	id, ok := strings.CutPrefix(key, connectionKey)
	return ok && sshconn.ValidID(id)
}

// Store is this Mac's copy of iCloud's key-value storage. macOS keeps it up to date, so nothing here
// waits for the network.
type Store interface {
	// Account is the Apple Account in a form that can be kept; nil without an iCloud identity, which
	// is signed out or iCloud Drive off.
	Account() []byte
	// SameAccount compares a kept account with the present one; false when there is none.
	SameAccount(saved []byte) bool
	// Read returns every key with a text, and the keys whose value is something else.
	Read() (values map[string]string, odd []string)
	// Write sets and removes keys in one go.
	Write(set map[string]string, remove []string) error
}

// Engine is the sync of one catalog.
type Engine struct {
	store   Store
	catalog *sshconn.Catalog
	path    string     // of the state
	mu      sync.Mutex // one pass at a time, and none while the switch is turned
}

// New is the sync of catalog, with its state in dir. It touches nothing.
func New(store Store, catalog *sshconn.Catalog, dir string) *Engine {
	return &Engine{store: store, catalog: catalog, path: filepath.Join(dir, stateFile)}
}

// On is the user's choice.
func (e *Engine) On() bool { return loadState(e.path).On }

// TurnOn stores the choice, and the account it is for.
func (e *Engine) TurnOn() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	return state{On: true, Account: e.store.Account()}.save(e.path)
}

// TurnOff stores the choice. When it returns, nothing is read or written any more. The list and
// iCloud's copy stay.
func (e *Engine) TurnOff() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	s := loadState(e.path)
	s.On = false
	return s.save(e.path)
}

// Outcome is what a pass did here.
type Outcome struct {
	Changed []string // IDs of the connections that are new or different here
	Deleted []string // IDs of those that are gone here
	Refused int      // records in iCloud that this Portty can't use
	Err     error
}

// Pass reads iCloud, merges it with the list and writes what iCloud lacks. It does nothing while
// sync is off, without an iCloud identity, or with another account than the one it was turned on for.
func (e *Engine) Pass() Outcome {
	e.mu.Lock()
	defer e.mu.Unlock()
	s := loadState(e.path)
	if !s.On || len(s.Account) == 0 || !e.store.SameAccount(s.Account) {
		return Outcome{}
	}
	values, odd := e.store.Read()
	if !e.store.SameAccount(s.Account) {
		return Outcome{} // it changed meanwhile: nobody knows whose records these are
	}
	cloud := map[string][]byte{}
	for key, value := range values {
		if id, ok := strings.CutPrefix(key, connectionKey); ok {
			cloud[id] = []byte(value)
		}
	}
	for _, key := range odd {
		if id, ok := strings.CutPrefix(key, connectionKey); ok {
			cloud[id] = nil // no JSON, so it is refused and counted like one
		}
	}
	m, err := e.catalog.Merge(cloud)
	if err != nil {
		return Outcome{Err: err}
	}
	if len(m.Send) > 0 {
		set := map[string]string{}
		for id, record := range m.Send {
			set[connectionKey+id] = string(record)
		}
		err = e.store.Write(set, nil)
	}
	return Outcome{Changed: m.Changed, Deleted: m.Deleted, Refused: m.Refused, Err: err}
}
