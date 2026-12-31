// Package cloudsync shares the saved connections between the user's Macs through iCloud's key-value
// storage. It knows the keys, the account and when to look; what a record is and which one wins is
// sshconn's (Catalog.Merge). It is plain Go: the storage comes from the app.
package cloudsync

import (
	"errors"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/scottkw/portty/internal/sshconn"
)

// connectionKey and a connection's ID are its key in iCloud. The value is the record in JSON.
const (
	connectionKey = "c."
	turnOnKey     = "on." // and a turn-on ID: a Mac that has sync on
	markerKey     = "rm." // and an ID: somebody removed the copy
)

// ConnectionKey reports whether this is the key of a connection.
func ConnectionKey(key string) bool {
	id, ok := strings.CutPrefix(key, connectionKey)
	return ok && sshconn.ValidID(id)
}

// KnownKey reports whether Portty writes this key. iCloud's storage ends the app when a key is too
// long, so nothing else may be handed to it.
func KnownKey(key string) bool {
	return slices.ContainsFunc([]string{connectionKey, turnOnKey, markerKey}, func(kind string) bool {
		id, ok := strings.CutPrefix(key, kind)
		return ok && sshconn.ValidID(id)
	})
}

// What macOS says of the storage, as far as it matters here: NSUbiquitousKeyValueStoreChangeReasonKey,
// and one of our own.
const (
	NoticeIdentity = -1 // the iCloud identity is there, gone or another one; nothing about the storage
	NoticeQuota    = 2  // no room, as macOS sees it
	NoticeAccount  = 3  // the storage is another account's now
)

// Store is this Mac's copy of iCloud's key-value storage. macOS keeps it up to date, so nothing here
// waits for the network.
type Store interface {
	// Account is the Apple Account in a form that can be kept; nil without an iCloud identity, which
	// is signed out or iCloud Drive off.
	Account() []byte
	// SameAccount compares a kept account with the present one; false when there is none.
	SameAccount(saved []byte) bool
	// HasCopy reports whether there is a key of a connection. It is the only question while sync is
	// off, and reads no record.
	HasCopy() bool
	// Read returns every key with a text, and the keys whose value is something else. After an error
	// nothing is known: that is no empty iCloud.
	Read() (values map[string]string, odd []string, err error)
	// Write sets and removes keys in one go.
	Write(set map[string]string, remove []string) error
}

// Engine is the sync of one catalog.
type Engine struct {
	store   Store
	catalog *sshconn.Catalog
	path    string     // of the state
	mu      sync.Mutex // one pass at a time, and none while the switch is turned

	// This Mac's own Keychain; a test with several Macs gives each its own.
	ownKeys     func(ids []string) map[string]sshconn.OwnKey
	removeSaved func(id string) error
	// removeSynced removes them from iCloud Keychain. Only a deletion made on this Mac leads to it.
	removeSynced func(id string) error

	switched atomic.Bool // macOS said that the storage is another account's, and no pass has judged that yet
	fresh    bool        // sync was just turned on: what macOS said until the first pass is about the start
	away     bool        // the account was gone or is new: macOS's next word of a switch is about its return
	refused  int         // of the last pass
	left     int         // connections that the last pass had no room for
	restored bool        // the own markers were looked at in this launch
	full     atomic.Bool // macOS said that there is no room, and nothing was written since

	looked map[string]time.Time // when this launch last looked into iCloud Keychain for a connection of Later
}

// New is the sync of catalog, with its state in dir. It touches nothing.
func New(store Store, catalog *sshconn.Catalog, dir string) *Engine {
	return &Engine{store: store, catalog: catalog, path: filepath.Join(dir, stateFile),
		looked: map[string]time.Time{}, ownKeys: sshconn.OwnKeys, removeSaved: sshconn.RemoveSaved,
		removeSynced: func(id string) error {
			return sshconn.RemoveSynced(id, []string{sshconn.SecretPassword, sshconn.SecretPassphrase, sshconn.SecretKey})
		}}
}

// On is the user's choice.
func (e *Engine) On() bool { return loadState(e.path).On }

// Notice takes what macOS said. It never waits, so the main thread may call it. A pass has to follow.
func (e *Engine) Notice(reason int) {
	switch reason {
	case NoticeQuota:
		e.full.Store(true)
	case NoticeAccount:
		e.switched.Store(true)
	}
}

// TurnOn stores the choice, and the account it is for: the present one, or else the first that appears.
func (e *Engine) TurnOn() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	s := loadState(e.path)
	if s.On {
		return nil
	}
	on := state{On: true, Account: e.store.Account(), TurnOn: newID(), Forget: s.Forget, Later: s.Later}
	if e.store.SameAccount(s.Account) {
		on.Arrived = s.Arrived
	}
	if err := on.save(e.path); err != nil {
		return err
	}
	e.fresh, e.away, e.refused, e.left = true, false, 0, 0
	e.full.Store(false)
	return nil
}

// TurnOff stores the choice. When it returns, nothing is read or written any more. The list and
// iCloud's copy stay.
func (e *Engine) TurnOff() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	s := loadState(e.path)
	id := s.TurnOn
	s.On, s.TurnOn = false, ""
	if err := s.save(e.path); err != nil {
		return err
	}
	if id != "" && e.store.SameAccount(s.Account) {
		_ = e.store.Write(nil, []string{turnOnKey + id}) // sync is off all the same, and one ID too many does no harm
	}
	return nil
}

// DeletedHere notes that the user deletes a connection on this Mac, and then does it. While sync is off the
// other Macs still have the connection, so its sign-ins stay in iCloud Keychain until a pass has sent the
// deletion. With sync on another Mac may have turned a switch on whose item isn't here yet. No pass runs in
// between: it would find the connection alive and forget the note.
func (e *Engine) DeletedHere(id string, remove func() error) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if s := loadState(e.path); s.Ever {
		account := s.Account // the one it is shared with
		if now := e.store.Account(); now != nil && (!s.On || account == nil) {
			account = now
		}
		if s.Later == nil {
			s.Later = map[string]deletedHere{}
		}
		s.Later[id] = deletedHere{Account: account}
		if err := s.save(e.path); err != nil {
			return err
		}
	}
	return remove()
}

// Active reports whether the storage is needed: sync is on, or own markers have to be looked at.
func (e *Engine) Active() bool {
	s := loadState(e.path)
	return s.On || len(s.Markers) > 0
}

// DismissNotice stores that the user has seen why sync turned itself off.
func (e *Engine) DismissNotice() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	s := loadState(e.path)
	if !s.Banner {
		return nil
	}
	s.Banner = false
	return s.save(e.path)
}

// FirstAccount takes the present account if sync was turned on without an iCloud identity and has seen
// none since. The next pass should wait for the storage's first notice, like one after a turn-on.
func (e *Engine) FirstAccount() (taken bool, err error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	s := loadState(e.path)
	if !s.On || len(s.Account) != 0 {
		return false, nil
	}
	if s.Account = e.store.Account(); s.Account == nil {
		return false, nil
	}
	if err := s.save(e.path); err != nil {
		return false, err
	}
	e.fresh, e.away = true, true
	return true, nil
}

// Case is a row of 32-UI-SPEC section 2. The page has the words.
type Case string

const (
	CaseList      Case = "list"      // the list can't be used
	CaseAccount   Case = "account"   // off: another Apple Account
	CaseRemoved   Case = "removed"   // off: the removal of the copy was asked for, At
	CaseOff       Case = "off"       // off
	CaseNoAccount Case = "noAccount" // on, without an iCloud identity
	CaseNoRoom    Case = "noRoom"    // on, Count connections have no room in iCloud; 0 when only macOS says so
	CaseRefused   Case = "refused"   // on, Count records can't be used
	CaseOn        Case = "on"        // on, nothing has come from another Mac
	CaseArrived   Case = "arrived"   // on, something has, the last time At
)

// Status is what this Mac knows of its sync. Nothing in it says that something reached iCloud.
type Status struct {
	On        bool
	Ever      bool // it is on or was at some time
	Case      Case
	Count     int
	At        time.Time
	Copy      bool   // a copy is in iCloud, and it is known whose
	NoAccount bool   // on, and no account has been seen since
	Banner    string // why it turned itself off, OffAccount or OffRemoved, until the user has seen it
}

func (e *Engine) Status() Status {
	e.mu.Lock()
	defer e.mu.Unlock()
	s := loadState(e.path)
	st := Status{
		On:        s.On,
		Ever:      s.Ever,
		Copy:      (len(s.Account) == 0 || e.store.SameAccount(s.Account)) && e.store.HasCopy(),
		NoAccount: s.On && len(s.Account) == 0,
	}
	if s.Banner {
		st.Banner = s.Off
	}
	// The first that applies.
	_, list := e.catalog.List()
	switch {
	case list != sshconn.CatalogOK:
		st.Case = CaseList
	case !s.On && s.Off == OffAccount:
		st.Case = CaseAccount
	case !s.On && s.Off == OffRemoved && !st.Copy:
		st.Case, st.At = CaseRemoved, s.OffAt
	case !s.On:
		st.Case = CaseOff
	case e.store.Account() == nil:
		st.Case = CaseNoAccount
	case e.left > 0 || e.full.Load():
		st.Case, st.Count = CaseNoRoom, e.left
	case e.refused > 0:
		st.Case, st.Count = CaseRefused, e.refused
	case s.Arrived.IsZero():
		st.Case = CaseOn
	default:
		st.Case, st.At = CaseArrived, s.Arrived
	}
	return st
}

// Outcome is what a pass did here.
type Outcome struct {
	Changed []string // IDs of the connections that are new or different here
	Deleted []string // IDs of those that are gone here
	Marked  []string // IDs of those that another Mac deleted and that stay here, marked
	Refused int      // records in iCloud that this Portty can't use
	Err     error
}

// porttys are Portty's keys in iCloud with their values; "" stands for one that is no text.
func porttys(values map[string]string, odd []string) map[string]string {
	have := map[string]string{}
	for key, value := range values {
		if KnownKey(key) {
			have[key] = value
		}
	}
	for _, key := range odd {
		if KnownKey(key) {
			have[key] = ""
		}
	}
	return have
}

// records are the connections in iCloud, by ID.
func records(values map[string]string, odd []string) map[string][]byte {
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
	return cloud
}

// whose is what a look at the account says.
type whose int

const (
	nobody whose = iota // no iCloud identity
	ours                // the account that sync is for
	foreign
)

// look compares the account of s with the present one. macOS's word that the storage is another
// account's counts too, unless this Mac's own account has just come back.
func (e *Engine) look(s state) whose {
	same := e.store.SameAccount(s.Account)
	if !same && e.store.Account() == nil {
		e.away = true
		e.switched.Store(false) // it was about the going
		return nobody
	}
	if e.switched.Swap(false) && !e.fresh {
		if !e.away {
			return foreign
		}
		e.away = false
	}
	if same || e.store.SameAccount(s.Account) { // the second time: it may have come back in between
		return ours
	}
	return foreign
}

// turnOffBy turns the sync off by itself, for the reason. Nothing is merged or written after it.
func (e *Engine) turnOffBy(s state, reason string) Outcome {
	s.On, s.Off, s.Banner, s.TurnOn = false, reason, true, ""
	return Outcome{Err: s.save(e.path)}
}

// Pass reads iCloud, merges it with the list and writes what iCloud lacks. It does nothing without an
// iCloud identity or before FirstAccount took one, and with sync off it only looks after own markers.
// It turns sync off with another account than the one that sync is for, and when the copy was removed.
// In any case it removes the sign-ins of connections that another Mac deleted, if some are still here.
func (e *Engine) Pass() Outcome {
	e.mu.Lock()
	defer e.mu.Unlock()
	o := e.pass()
	o.Err = errors.Join(o.Err, e.forget())
	return o
}

// forget removes the sign-ins of the connections noted in the state, and each note once that is done.
// A private key that was saved since the merge asked stays, like one that can't be ruled out.
func (e *Engine) forget() error {
	s := loadState(e.path)
	if len(s.Forget) == 0 {
		return nil
	}
	gone, err := e.catalog.Deleted(s.Forget) // the others were noted and then not deleted
	if err != nil {
		return err
	}
	var left []string
	keys := e.ownKeys(gone)
	for _, id := range gone {
		if keys[id] == sshconn.KeyNone && err == nil {
			err = e.removeSaved(id)
		}
		if keys[id] != sshconn.KeyNone || err != nil {
			left = append(left, id)
		}
	}
	if len(left) == len(s.Forget) {
		return err
	}
	s.Forget = left
	return errors.Join(err, s.save(e.path))
}

const (
	lookAgain = time.Hour           // between two looks, so that a slow Keychain doesn't hold up every pass
	keepLater = 30 * 24 * time.Hour // how long an item may still come after the deletion
)

// removeLater removes the sign-ins of the connections in ids from iCloud Keychain, where iCloud has the
// deletion and the Apple Account is the one of then. An item can come days later, and each kind on its own,
// so finding one ends nothing: it looks in the pass that sent the deletion, at the first one of a launch and
// every lookAgain, until keepLater is over.
func (e *Engine) removeLater(s state, ids []string, has func(id string) bool) (err error) {
	var due []string
	for _, id := range ids {
		last, there := e.looked[id]
		if (!there || time.Since(last) >= lookAgain) && has(id) && e.store.SameAccount(s.Later[id].Account) {
			due = append(due, id)
			e.looked[id] = time.Now()
		}
	}
	changed := false
	for _, id := range due {
		if err == nil { // after a refusal the others wait too
			err = e.removeSynced(id)
		}
		switch note := s.Later[id]; {
		case note.Sent.IsZero():
			note.Sent = time.Now()
			s.Later[id] = note
		case err == nil && time.Since(note.Sent) >= keepLater:
			delete(s.Later, id)
		default:
			continue
		}
		changed = true
	}
	if changed {
		err = errors.Join(err, s.save(e.path))
	}
	return err
}

func (e *Engine) pass() Outcome {
	s := loadState(e.path)
	if !s.On {
		return e.restore(s)
	}
	if len(s.Account) == 0 {
		return Outcome{}
	}
	var values map[string]string
	var odd []string
	var err error
	who := e.look(s)
	if who == ours {
		values, odd, err = e.store.Read()
		who = e.look(s) // it may have changed meanwhile, and then nobody knows whose records these are
	}
	switch who {
	case nobody:
		return Outcome{}
	case foreign:
		o := e.turnOffBy(s, OffAccount)
		if o.Err != nil {
			e.switched.Store(true) // still on, so the next pass has to know
		}
		return o
	}
	if err != nil {
		return Outcome{Err: err}
	}
	e.fresh = false
	have, cloud := porttys(values, odd), records(values, odd)
	named := markers(have)
	if _, mine := named[s.TurnOn]; mine {
		return e.leave(s, named, have, cloud)
	}
	// The Keychain can take seconds, so it is asked before the merge. The note comes first: if Portty
	// ends in between, a later pass goes on.
	keys := e.ownKeys(e.catalog.Incoming(cloud))
	noted := len(s.Forget)
	for id, key := range keys {
		if key == sshconn.KeyNone && !slices.Contains(s.Forget, id) {
			s.Forget = append(s.Forget, id)
		}
	}
	// What was noted and then not deleted is out of it now: a deletion that comes with this merge isn't this Mac's.
	later, err := e.catalog.Deleted(slices.Collect(maps.Keys(s.Later)))
	if err != nil {
		return Outcome{Err: err}
	}
	stale := len(later) < len(s.Later)
	maps.DeleteFunc(s.Later, func(id string, _ deletedHere) bool { return !slices.Contains(later, id) })
	if len(s.Forget) > noted || stale {
		if err := s.save(e.path); err != nil {
			return Outcome{Err: err}
		}
	}
	m, err := e.catalog.Merge(cloud, keys)
	if err != nil {
		return Outcome{Err: err}
	}
	want, live := map[string]string{}, map[string]bool{}
	if own := turnOnKey + s.TurnOn; have[own] == "" {
		want[own] = "1"
	}
	for id, record := range m.Send {
		want[connectionKey+id] = string(record)
	}
	for id, is := range m.Live {
		live[connectionKey+id] = is
	}
	set, remove, left := room(have, want, live)
	e.refused, e.left = m.Refused, left+m.TooLong
	if m.Arrived {
		s.Arrived = time.Now()
		err = s.save(e.path)
	}
	sent := len(set)+len(remove) == 0
	if !sent && e.store.SameAccount(s.Account) {
		full := e.full.Swap(false) // before it, since macOS may say so again
		if werr := e.store.Write(set, remove); werr != nil {
			err = errors.Join(err, werr)
			e.full.CompareAndSwap(false, full)
		} else {
			sent = true
		}
	}
	if sent {
		err = errors.Join(err, e.removeLater(s, later, func(id string) bool {
			_, there := m.Live[id] // a deletion too: iCloud has it, or it is in m.Send
			key := connectionKey + id
			return there && (want[key] == "" || set[key] != "")
		}))
	}
	return Outcome{Changed: m.Changed, Deleted: m.Deleted, Marked: m.Marked, Refused: m.Refused, Err: err}
}
