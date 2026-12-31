package sshconn

// The sign-ins the user picked for all their Macs (SYNC-03, SYNC-05). iCloud Keychain has one item for
// all of them, so each Mac also keeps its own copy, and states says which of the two counts. Turning a
// switch on writes a new item: an existing one is never made into a synced one, that would move it.
//
// Both items have a readable note (itemNote). Everything but the sign-in itself and TurnSyncOn is
// answered from the notes.

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/scottkw/portty/internal/keychain"
)

// The states of a switch (32-UI-SPEC.md section 4).
const (
	StateOff      = "off"      // an own copy only, never turned on here
	StateOn       = "on"       // both, turned on here
	StateOwn      = "own"      // both, not turned on here
	StateReplaced = "replaced" // both, a private key, and another Mac put another one there
	StateGone     = "gone"     // turned on here, and there is none in iCloud Keychain any more
	StateReceived = "received" // only in iCloud Keychain
)

// KindState is one kind of sign-in with a copy here, in iCloud Keychain or both.
type KindState struct {
	Kind   string `json:"kind"`
	State  string `json:"state"` // "": no switch, a passphrase beside an own private key
	Own    bool   `json:"own"`
	Synced bool   `json:"synced"`
	// Passphrase: a private key's passphrase goes with it.
	Passphrase bool `json:"passphrase"`
	// Differs: the item in iCloud Keychain, or without one the own item, was saved for other details.
	Differs bool   `json:"differs"`
	Target  string `json:"target"` // where the one in iCloud Keychain signs in
	Write   string `json:"write"`  // which write put it there

	syncedPassphrase bool
}

// fromICloud: a sign-in uses the item in iCloud Keychain. An own private key is used in every state: in
// StateOn both are the same.
func (k KindState) fromICloud() bool {
	return k.State == StateReceived || k.State == StateOn && k.Kind != SecretKey
}

// itemNote is what is readable of an item, one line each; the last ones are left out when empty.
type itemNote struct {
	target  string
	keyFile string // of a key or a passphrase; in iCloud Keychain with ~/ (sharedPath)
	// write names the write that put the item into iCloud Keychain. On an own item: the one it was
	// turned on with.
	write      string
	passphrase bool // a key in iCloud Keychain has its passphrase with it
}

func parseNote(note string) itemNote {
	lines := append(strings.Split(note, "\n"), "", "", "")
	return itemNote{target: lines[0], keyFile: lines[1], write: lines[2], passphrase: lines[3] == SecretPassphrase}
}

func (n itemNote) String() string {
	last := ""
	if n.passphrase {
		last = SecretPassphrase
	}
	return strings.TrimRight(strings.Join([]string{n.target, n.keyFile, n.write, last}, "\n"), "\n")
}

// differs: the item was saved for other details than c has now. An item without a note fits.
func (n itemNote) differs(c Connection) bool {
	if n.target == "" {
		return false
	}
	where, _, _ := strings.Cut(n.target, " via ") // a jump host is no field of the connection
	if where != targetName(Target{Host: c.Host, User: c.User}.Server(), c.Port) {
		return true
	}
	if n.keyFile == "" || c.Auth != AuthKey { // only a key and its passphrase are tied to a key file
		return false
	}
	keyFile, _ := FindKey(c.KeyFile)
	return keyName(n.keyFile) != keyName(keyFile)
}

// sharedPath writes a key file's path for all the user's Macs, whose home folders can have different
// names; localPath is this Mac's again. A passphrase only knows the first 100 bytes of its key's path
// (keyName). One that may be cut stays as it is, so it fits only where the home folder has the same name.
func sharedPath(kind, path string) string {
	home, err := os.UserHomeDir()
	rest, ok := strings.CutPrefix(path, home+string(filepath.Separator))
	if err != nil || !ok || kind == SecretPassphrase && len(path) >= keyNameLimit {
		return path
	}
	return "~/" + rest
}

func localPath(path string) string {
	if home, err := os.UserHomeDir(); err == nil && strings.HasPrefix(path, "~/") {
		return home + path[1:]
	}
	return path
}

// notesOf reads the notes of a connection's items, by kind.
func notesOf(connectionID string, synced bool) (map[string]itemNote, error) {
	notes := map[string]itemNote{}
	for _, kind := range savedKinds {
		note, err := place{synced, account(connectionID, kind)}.note()
		if errors.Is(err, keychain.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		n := parseNote(note)
		if synced {
			n.keyFile = localPath(n.keyFile)
		}
		notes[kind] = n
	}
	return notes, nil
}

// states is the one table of what is where and which copy counts.
func states(own, synced map[string]itemNote) (all []KindState) {
	ownKey, hasOwnKey := own[SecretKey]
	for _, kind := range savedKinds {
		mine, here := own[kind]
		theirs, there := synced[kind]
		if !here && !there {
			continue
		}
		k := KindState{Kind: kind, Own: here, Synced: there, Target: theirs.target, Write: theirs.write, syncedPassphrase: theirs.passphrase}
		turnedOn := mine.write != ""
		switch {
		case kind == SecretPassphrase && hasOwnKey: // it goes with the key, or isn't used
		case !here:
			k.State, k.Passphrase = StateReceived, theirs.passphrase
		case !there && turnedOn:
			k.State = StateGone
		case !there:
			k.State = StateOff
		case !turnedOn:
			k.State = StateOwn
		case kind == SecretKey && mine.write != theirs.write:
			k.State = StateReplaced
		default:
			k.State = StateOn
		}
		if kind == SecretKey && here {
			phrase, ok := own[SecretPassphrase]
			k.Passphrase = ok && keyName(phrase.keyFile) == keyName(ownKey.keyFile)
			if k.State == StateOn && k.Passphrase && phrase.write != mine.write {
				k.State = StateOwn // another passphrase was saved here since
			}
		}
		all = append(all, k)
	}
	return all
}

// SyncState says for each kind what is where. A Keychain that can't be read is an error, never an empty
// answer; without access to iCloud Keychain there is nothing in it.
func SyncState(c Connection) ([]KindState, error) {
	own, err := notesOf(c.ID, false)
	if err != nil {
		return nil, err
	}
	synced, err := notesOf(c.ID, true)
	if err != nil && !errors.Is(err, keychain.ErrNoAccess) {
		return nil, err
	}
	all := states(own, synced)
	for i, k := range all {
		n := own[k.Kind]
		if k.Synced {
			n = synced[k.Kind]
		}
		all[i].Differs = n.differs(c)
	}
	return all, nil
}

// SyncedKinds are the kinds in iCloud Keychain, a passphrase that is in its key's item among them.
func SyncedKinds(all []KindState) (kinds []string) {
	for _, kind := range savedKinds {
		if slices.ContainsFunc(all, func(k KindState) bool {
			return k.Synced && (k.Kind == kind || kind == SecretPassphrase && k.syncedPassphrase)
		}) {
			kinds = append(kinds, kind)
		}
	}
	return kinds
}

// syncedKeyFits: a private key in iCloud Keychain signs in for c, as far as its note says.
func syncedKeyFits(c Connection) bool {
	note, err := keychain.NoteSynced(account(c.ID, SecretKey))
	n := parseNote(note)
	n.keyFile = localPath(n.keyFile)
	return err == nil && !n.differs(c)
}

// parseSynced is an item of iCloud Keychain with this Mac's path of the key file.
func parseSynced(data []byte) (savedItem, error) {
	item, err := parseSaved(data)
	if err == nil && item.Write == "" {
		err = keychain.ErrUnusable
	}
	item.Binding.KeyFile = localPath(item.Binding.KeyFile)
	return item, err
}

// What a switch asks for. The last two answer the question after SyncDiffers.
const (
	SyncOn        = "on"
	SyncOnThisMac = "on-this-mac" // this Mac's copy replaces the one in iCloud Keychain
	SyncOnICloud  = "on-icloud"   // and the other way round

	SyncOffHere   = "off-here"
	SyncOffForAll = "off-for-all" // and remove it from iCloud Keychain
)

// What becomes of it. After all but SyncOK and SyncStill everything is as before.
const (
	SyncOK       = "ok"
	SyncDiffers  = "differs"
	SyncChanged  = "changed" // it isn't any more as the user saw it
	SyncLocked   = "locked"
	SyncNoAccess = "no_access"
	SyncFailed   = "failed"
	SyncStill    = "still_synced" // off here, but the item is still in iCloud Keychain
)

// ErrUntold: more is in iCloud Keychain than the user was asked about.
var ErrUntold = errors.New("the question didn't name what is in iCloud Keychain")

var (
	errMeanwhile = errors.New("the item was changed meanwhile")
	errReadBack  = errors.New("the item didn't come back as it was written")
	errNothing   = errors.New("nothing is saved to turn on")
)

func syncOutcome(err error) string {
	switch {
	case err == nil:
		return SyncOK
	case errors.Is(err, errMeanwhile):
		return SyncChanged
	case errors.Is(err, keychain.ErrLocked):
		return SyncLocked
	case errors.Is(err, keychain.ErrNoAccess):
		return SyncNoAccess
	}
	return SyncFailed
}

// turning is held while a switch is turned: each reads several items and then writes them.
var turning sync.Mutex

// switchOf is the state of one kind's switch, with the notes of this Mac and of iCloud Keychain.
func switchOf(connectionID, kind string) (own, synced map[string]itemNote, now KindState, err error) {
	if own, err = notesOf(connectionID, false); err != nil {
		return nil, nil, now, err
	}
	if synced, err = notesOf(connectionID, true); err != nil {
		return nil, nil, now, err
	}
	all := states(own, synced)
	i := slices.IndexFunc(all, func(k KindState) bool { return k.Kind == kind && k.State != "" })
	if i < 0 {
		return nil, nil, now, errNothing
	}
	return own, synced, all[i], nil
}

// TurnSyncOn turns the switch of one kind on. seen is the write of the item in iCloud Keychain that the
// user was asked about. After SyncDiffers, write names the one there now. err is for the log; it holds
// no name and no secret.
func TurnSyncOn(connectionID, kind, action, seen string) (outcome, write string, err error) {
	turning.Lock()
	defer turning.Unlock()
	own, synced, now, err := switchOf(connectionID, kind)
	if err != nil {
		return syncOutcome(err), "", err
	}
	switch {
	case action != SyncOn && (now.Write != seen || seen == ""):
		return SyncChanged, "", nil
	case action == SyncOn && (now.State == StateOn || now.State == StateReceived):
		return SyncOK, "", nil
	case !now.Own: // the answer to a question about an own copy that is gone
		return SyncChanged, "", nil
	}

	mine, items, err := readOwn(connectionID, kind)
	defer func() {
		mine.clear()
		for _, item := range items {
			clear(item.data)
		}
	}()
	if err != nil {
		return syncOutcome(err), "", err
	}
	var there []byte // the item in iCloud Keychain, as it is compared here
	if now.Synced {
		there, err = keychain.ReadSynced(account(connectionID, kind))
		defer clear(there)
		if errors.Is(err, keychain.ErrNotFound) {
			err = errMeanwhile
		}
		var theirs savedItem
		if err == nil {
			theirs, err = parseSynced(there)
			defer theirs.clear()
		}
		if err != nil {
			return syncOutcome(err), "", err
		}
		switch {
		case theirs.same(mine): // nothing to write there
			err := markOwn(&rewrite{}, items, theirs.Write)
			return syncOutcome(err), "", err
		case action == SyncOn:
			return SyncDiffers, theirs.Write, nil
		case theirs.Write != seen:
			return SyncChanged, "", nil
		case action == SyncOnICloud:
			err := takeSynced(connectionID, kind, theirs, synced[kind], items, theirs.Write)
			return syncOutcome(err), "", err
		}
	}

	id := rand.Text()
	item := mine
	item.Write = id
	item.Binding.KeyFile = sharedPath(kind, item.Binding.KeyFile)
	data, err := json.Marshal(item)
	if err != nil {
		return SyncFailed, "", err
	}
	defer clear(data)
	note := itemNote{target: own[kind].target, keyFile: item.Binding.KeyFile, write: id, passphrase: len(item.Passphrase) > 0}
	r := &rewrite{}
	if err = r.put(place{true, account(connectionID, kind)}, there, note.String(), data); err == nil {
		err = markOwn(r, items, id)
	} else {
		r.undo()
	}
	return syncOutcome(err), "", err
}

// TurnSyncOff turns the switch of one kind off on this Mac, and with SyncOffForAll then removes the item
// from iCloud Keychain. seen is the write of the item that the user was asked about. In both cases this
// Mac's own copy is written and read back first; it is made from iCloud's only where there is none. err is
// for the log, as for TurnSyncOn.
func TurnSyncOff(connectionID, kind, action, seen string) (outcome string, err error) {
	turning.Lock()
	defer turning.Unlock()
	_, synced, now, err := switchOf(connectionID, kind)
	switch {
	case errors.Is(err, errNothing):
		return SyncChanged, nil
	case err != nil:
		return syncOutcome(err), err
	case now.State != StateOn && now.State != StateReceived, now.Write != seen:
		return SyncChanged, nil
	}

	there := place{true, account(connectionID, kind)}
	var data []byte
	var theirs savedItem
	if !now.Own || action == SyncOffForAll {
		data, err = there.read()
		defer clear(data)
		if errors.Is(err, keychain.ErrNotFound) {
			err = errMeanwhile
		}
		if err == nil {
			theirs, err = parseSynced(data)
			defer theirs.clear()
		}
		if err == nil && theirs.Write != seen {
			err = errMeanwhile
		}
		if err != nil {
			return syncOutcome(err), err
		}
	}
	if now.Own {
		mine, items, readErr := readOwn(connectionID, kind)
		defer func() {
			mine.clear()
			for _, item := range items {
				clear(item.data)
			}
		}()
		if err = readErr; err == nil {
			err = markOwn(&rewrite{}, items, "")
		}
	} else {
		err = takeSynced(connectionID, kind, theirs, synced[kind], nil, "")
	}
	if err != nil || action == SyncOffHere {
		return syncOutcome(err), err
	}

	r := &rewrite{}
	defer r.forget() // never put back
	if err = r.put(there, data, "", nil); err != nil {
		if _, gone := there.note(); !errors.Is(gone, keychain.ErrNotFound) {
			return SyncStill, err
		}
	}
	return SyncOK, nil
}

// RemoveSynced removes everything saved for a connection from iCloud Keychain, on all the user's Macs;
// nothing there is fine, and so is a build without access. told are the kinds that the user has read of
// and chose to remove. With another one there it is ErrUntold, and nothing is removed.
func RemoveSynced(connectionID string, told []string) error {
	notes, err := notesOf(connectionID, true)
	if errors.Is(err, keychain.ErrNoAccess) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, kind := range SyncedKinds(states(nil, notes)) {
		if !slices.Contains(told, kind) {
			return ErrUntold
		}
	}
	for _, kind := range savedKinds {
		if _, there := notes[kind]; !there {
			continue
		}
		if err := keychain.DeleteSynced(account(connectionID, kind)); err != nil {
			return err
		}
	}
	return nil
}

// ownItem is an own item as it was read.
type ownItem struct {
	place place
	note  itemNote
	data  []byte
}

// readOwn reads this Mac's copy of a kind, for a key with its passphrase, and the items it is in.
func readOwn(connectionID, kind string) (item savedItem, items []ownItem, err error) {
	read := func(kind string) (savedItem, error) {
		p := place{false, account(connectionID, kind)}
		data, err := p.read()
		if err != nil {
			return savedItem{}, err
		}
		note, err := p.note()
		items = append(items, ownItem{p, parseNote(note), data})
		if err != nil {
			return savedItem{}, err
		}
		return parseSaved(data)
	}
	item, err = read(kind)
	if err != nil || kind != SecretKey {
		return item, items, err
	}
	phrase, err := read(SecretPassphrase)
	if errors.Is(err, keychain.ErrNotFound) {
		return item, items, nil
	}
	if err != nil {
		return item, items, err
	}
	want := item.Binding
	want.KeyFile, want.Fingerprint = keyName(want.KeyFile), ""
	if phrase.Binding.equal(want) {
		item.Passphrase = phrase.Secret
	} else { // of another key
		phrase.clear()
		clear(items[1].data)
		items = items[:1]
	}
	return item, items, nil
}

// markOwn notes on the own items that they are what the write id put into iCloud Keychain. If it can't,
// everything r did is taken back.
func markOwn(r *rewrite, items []ownItem, id string) error {
	for _, item := range items {
		item.note.write = id
		if err := r.put(item.place, item.data, item.note.String(), item.data); err != nil {
			r.undo()
			return err
		}
	}
	r.forget()
	return nil
}

// takeSynced makes this Mac's copy the one of iCloud Keychain, for a key both parts at once. items are
// the own ones as they were read, none where this Mac has none. write is noted as the one the switch was
// turned on with, "" for a switch that is off.
func takeSynced(connectionID, kind string, theirs savedItem, note itemNote, items []ownItem, write string) (err error) {
	r := &rewrite{}
	defer func() {
		if err != nil {
			r.undo()
		} else {
			r.forget()
		}
	}()
	put := func(kind string, before []byte, bound binding, secret []byte) error {
		data, err := json.Marshal(savedItem{Version: itemVersion, Binding: bound, Secret: secret})
		if err != nil {
			return err
		}
		defer clear(data)
		n := itemNote{target: note.target, keyFile: bound.KeyFile, write: write}
		return r.put(place{false, account(connectionID, kind)}, before, n.String(), data)
	}
	phrase := place{false, account(connectionID, SecretPassphrase)}
	if len(theirs.Passphrase) > 0 { // before its key, so that no stop in between leaves a new key without it
		before, err := phrase.read() // also one of another key: there is one place for a passphrase
		if err != nil && !errors.Is(err, keychain.ErrNotFound) {
			return err
		}
		defer clear(before)
		bound := theirs.Binding
		bound.KeyFile, bound.Fingerprint = keyName(bound.KeyFile), ""
		if err := put(SecretPassphrase, before, bound, theirs.Passphrase); err != nil {
			return err
		}
	}
	var before []byte
	if len(items) > 0 {
		before = items[0].data
	}
	if err := put(kind, before, theirs.Binding, theirs.Secret); err != nil {
		return err
	}
	if len(theirs.Passphrase) == 0 && len(items) > 1 {
		return r.put(phrase, items[1].data, "", nil)
	}
	return nil
}

// place is one item: an own one, or one in iCloud Keychain.
type place struct {
	synced  bool
	account string
}

func (p place) read() ([]byte, error) {
	if p.synced {
		return keychain.ReadSynced(p.account)
	}
	return keychain.Read(p.account)
}

func (p place) note() (string, error) {
	if p.synced {
		return keychain.NoteSynced(p.account)
	}
	return keychain.Note(p.account)
}

// store writes the item, or removes it when data is nil.
func (p place) store(note string, data []byte) error {
	switch {
	case p.synced && data == nil:
		return keychain.DeleteSynced(p.account)
	case p.synced:
		return keychain.WriteSynced(p.account, note, data)
	case data == nil:
		return keychain.Delete(p.account)
	}
	return keychain.Write(p.account, note, data)
}

// rewrite changes several items so that all are changed or none is.
//
// shortcut: a Keychain that stops answering in between can't be put back either. No private key is lost
// by that: this Mac's own one is written over only by the one of iCloud Keychain, which stays there.
type rewrite struct {
	done  []replaced
	noted string // the note each item must have before; "" asks for none
}

// replaced is what was in a place, nil data for nothing, and the note that was put there.
type replaced struct {
	place
	oldNote, newNote string
	old              []byte
	removed          bool
}

// put changes one item, which must be before (nil: none), and reads it back. data nil removes it.
func (r *rewrite) put(p place, before []byte, note string, data []byte) error {
	old, err := p.read()
	if err != nil && !errors.Is(err, keychain.ErrNotFound) {
		return err
	}
	if !bytes.Equal(old, before) {
		clear(old)
		return errMeanwhile
	}
	oldNote := ""
	if err == nil {
		if oldNote, err = p.note(); err != nil {
			clear(old)
			return err
		}
	}
	if r.noted != "" && oldNote != r.noted {
		clear(old)
		return errMeanwhile
	}
	r.done = append(r.done, replaced{p, oldNote, note, old, data == nil})
	if err := p.store(note, data); err != nil {
		return err
	}
	back, err := p.read()
	defer clear(back)
	if data == nil && errors.Is(err, keychain.ErrNotFound) {
		return nil
	}
	if err != nil && !errors.Is(err, keychain.ErrNotFound) {
		return err
	}
	if noted, noteErr := p.note(); err != nil || noteErr != nil || noted != note || !bytes.Equal(back, data) {
		return errReadBack
	}
	return nil
}

// undo puts back what was there, the last change first. What isn't as put left it stays: another Mac or
// another tab wrote or removed it since.
func (r *rewrite) undo() {
	for _, was := range slices.Backward(r.done) {
		note, err := was.note()
		if err == nil && !was.removed && note == was.newNote || was.removed && errors.Is(err, keychain.ErrNotFound) {
			_ = was.store(was.oldNote, was.old)
		}
	}
	r.forget()
}

func (r *rewrite) forget() {
	for _, was := range r.done {
		clear(was.old)
	}
	r.done = nil
}
