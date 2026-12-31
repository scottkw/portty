package cloudsync

// Removing the copy in iCloud (32-UI-SPEC section 3). Each time a Mac turns sync on it makes a turn-on
// ID, a random one, and writes it to iCloud. Whoever removes the copy also writes a marker with the
// turn-on IDs it sees, and a Mac that finds its own in one turns its sync off. So nobody puts the copy
// straight back, and a Mac that was turned on later stays on. No clock decides anything: a marker's
// date is only shown. A marker can't delete a record or keep one away. Markers stay for good, because
// nobody knows whether a Mac that was away still needs one.

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"time"
)

const (
	// maxMarker bounds what is read of a marker, in bytes, and maxNamed the IDs that go into one.
	maxMarker = 4096
	maxNamed  = 100
)

// ErrUnavailable says that there is no iCloud identity, or not the one that sync is for, or that iCloud's storage
// can't be read or written.
var ErrUnavailable = errors.New("iCloud isn't available right now")

type marker struct {
	Date time.Time `json:"date"`
	IDs  []string  `json:"ids"`
}

func newID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b) // it never fails
	return hex.EncodeToString(b)
}

// markers reads those among Portty's keys. named are all turn-on IDs in them, each with the latest
// date. One that isn't valid says nothing.
func markers(have map[string]string) (named map[string]time.Time) {
	named = map[string]time.Time{}
	for key, value := range have {
		var m marker
		if !strings.HasPrefix(key, markerKey) || len(value) > maxMarker || json.Unmarshal([]byte(value), &m) != nil {
			continue
		}
		for _, id := range m.IDs {
			if at, there := named[id]; !there || m.Date.After(at) {
				named[id] = m.Date
			}
		}
	}
	return named
}

// turnedOn are the turn-on IDs in iCloud.
func turnedOn(have map[string]string) (ids []string) {
	for key := range have {
		if id, ok := strings.CutPrefix(key, turnOnKey); ok {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids
}

// leave is what a pass does once a marker names this Mac's turn-on ID: sync is off, and the list stays
// as it is. If nobody has turned sync on since, this Mac also takes away what it had still sent.
func (e *Engine) leave(s state, named map[string]time.Time, have map[string]string, cloud map[string][]byte) Outcome {
	remove := []string{turnOnKey + s.TurnOn}
	if s.OffAt = named[s.TurnOn]; s.OffAt.IsZero() {
		s.OffAt = time.Now()
	}
	o := e.turnOffBy(s, OffRemoved)
	if o.Err != nil {
		return o
	}
	if !slices.ContainsFunc(turnedOn(have), func(id string) bool { _, is := named[id]; return !is }) {
		here, _ := e.catalog.Held(cloud) // no other Mac's records
		for _, id := range here {
			remove = append(remove, connectionKey+id)
		}
	}
	if e.store.SameAccount(s.Account) {
		o.Err = e.store.Write(nil, remove)
	}
	return o
}

// restore writes this Mac's own markers again if iCloud has lost them: macOS can drop a write. It does
// so once in a launch, while sync is off since that removal.
func (e *Engine) restore(s state) Outcome {
	if len(s.Markers) == 0 || e.restored {
		return Outcome{}
	}
	values, _, err := e.read(s.Account)
	if err != nil {
		return Outcome{} // later
	}
	e.restored = true
	lost := maps.Clone(s.Markers)
	maps.DeleteFunc(lost, func(key, _ string) bool { return values[key] != "" })
	if len(lost) == 0 || !e.store.SameAccount(s.Account) {
		return Outcome{}
	}
	return Outcome{Err: e.store.Write(lost, nil)}
}

// read is a read for account, looked at before and after. It is for what the user asks for.
func (e *Engine) read(account []byte) (values map[string]string, odd []string, err error) {
	if !e.store.SameAccount(account) {
		return nil, nil, ErrUnavailable
	}
	values, odd, err = e.store.Read()
	if err != nil || !e.store.SameAccount(account) {
		return nil, nil, ErrUnavailable
	}
	return values, odd, nil
}

// accountOf is the one that sync is or was for, or else the present one.
func (e *Engine) accountOf(s state) []byte {
	if len(s.Account) > 0 {
		return s.Account
	}
	return e.store.Account()
}

// OnlyInICloud counts the connections in iCloud that this Mac doesn't have. It merges nothing.
func (e *Engine) OnlyInICloud() (int, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	values, odd, err := e.read(e.accountOf(loadState(e.path)))
	if err != nil {
		return 0, err
	}
	_, only := e.catalog.Held(records(values, odd))
	return only, nil
}

// RemoveCopy turns sync off here, and takes every connection out of iCloud, with a marker for the
// other Macs. This Mac's list stays. After an error everything is as before.
func (e *Engine) RemoveCopy() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	before := loadState(e.path)
	account := e.accountOf(before)
	values, odd, err := e.read(account)
	if err != nil {
		return err
	}
	have := porttys(values, odd)
	ids := turnedOn(have)
	if id := before.TurnOn; id != "" && !slices.Contains(ids, id) {
		ids = append(ids, id)
	}
	var remove []string
	for key := range have {
		if !strings.HasPrefix(key, markerKey) {
			remove = append(remove, key)
		}
	}

	now := time.Now()
	s := before
	s.On, s.Off, s.OffAt, s.Banner, s.TurnOn, s.Account = false, OffRemoved, now, false, "", account
	s.Markers = maps.Clone(before.Markers)
	if s.Markers == nil {
		s.Markers = map[string]string{}
	}
	write := map[string]string{}
	for some := range slices.Chunk(ids, maxNamed) {
		b, err := json.Marshal(marker{Date: now, IDs: some})
		if err != nil {
			return err
		}
		key := markerKey + newID()
		write[key], s.Markers[key] = string(b), string(b)
	}
	if err := s.save(e.path); err != nil {
		return err
	}
	if e.store.SameAccount(account) {
		if e.store.Write(write, remove) == nil { // the markers first
			return nil
		}
		// A refusal doesn't say that nothing was taken: macOS sets the keys in memory first. So they go back,
		// but for a value that was no text, which nobody can use.
		back := map[string]string{}
		for _, key := range remove {
			if value, text := values[key]; text {
				back[key] = value
			}
		}
		if e.store.SameAccount(account) {
			_ = e.store.Write(back, slices.Collect(maps.Keys(write))) // refused too, and taken all the same
		}
	}
	if err := before.save(e.path); err != nil {
		return err
	}
	return ErrUnavailable
}
