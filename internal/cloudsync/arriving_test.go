package cloudsync

// Phase 32 (SYNC-02): a deletion from another Mac arrives where sign-ins are saved. Each Mac has a
// Keychain of its own, in memory; the app's tests use the file-backed stand-in.

import (
	"errors"
	"maps"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/scottkw/portty/internal/sshconn"
)

// ring is one Mac's own Keychain: for which connections it has a private key, and what else.
type ring struct {
	t      testing.TB
	keys   map[string]bool
	others map[string]bool
	locked bool
	// removed are the connections whose sign-ins a pass took out of iCloud Keychain.
	removed []string
}

func newRing(t testing.TB) *ring {
	return &ring{t: t, keys: map[string]bool{}, others: map[string]bool{}}
}

// engine is the sync of list with this Keychain.
func (r *ring) engine(store Store, list *sshconn.Catalog) *Engine {
	e := New(store, list, filepath.Dir(list.Path()))
	e.ownKeys = func(ids []string) map[string]sshconn.OwnKey {
		all := map[string]sshconn.OwnKey{}
		for _, id := range ids {
			switch {
			case r.locked:
				all[id] = sshconn.KeyMaybe
			case r.keys[id]:
				all[id] = sshconn.KeySaved
			default:
				all[id] = sshconn.KeyNone
			}
		}
		return all
	}
	e.removeSaved = func(id string) error {
		if r.keys[id] {
			r.t.Errorf("a pass removes this Mac's own key of %.4s", id)
		}
		if r.locked {
			return errors.New("locked")
		}
		delete(r.others, id)
		return nil
	}
	e.removeSynced = func(id string) error {
		r.removed = append(r.removed, id)
		return nil
	}
	return e
}

// removedHere is what a delete on this Mac does.
func (r *ring) removedHere(id string) {
	delete(r.keys, id)
	delete(r.others, id)
}

func states(t *testing.T, list *sshconn.Catalog) map[string]string {
	t.Helper()
	all := map[string]string{}
	entries, _ := list.List()
	for _, e := range entries {
		all[e.ID] = e.State
	}
	return all
}

// Portty ends, or the Keychain refuses, anywhere between the note and the last sign-in.
func TestArriving_Interrupted(t *testing.T) {
	for _, when := range []string{"after the note", "after the tombstone", "in the middle", "the Keychain refuses"} {
		t.Run(when, func(t *testing.T) {
			w := newWorld(t, 2)
			gone, stays := saved(t, w.lists[0], "gone.example"), saved(t, w.lists[0], "stays.example")
			w.settle()
			ring := w.rings[1]
			ring.others = map[string]bool{gone: true, stays: true}
			w.must(w.lists[0].Delete(gone))
			w.pass(0)
			w.cloud.Deliver()

			path := w.engines[1].path
			note := func() []string { return loadState(path).Forget }
			switch when {
			case "after the note":
				s := loadState(path)
				s.Forget = []string{gone}
				w.must(s.save(path))
			case "after the tombstone":
				w.engines[1].removeSaved = func(string) error { return errors.New("ended") }
			case "in the middle":
				w.engines[1].removeSaved = func(id string) error {
					ring.others["half "+id] = true
					delete(ring.others, id)
					return errors.New("ended")
				}
			case "the Keychain refuses":
				w.engines[1].removeSaved = func(string) error { return errors.New("refused") }
			}
			if when != "after the note" {
				if o := w.engines[1].Pass(); o.Err == nil || !reflect.DeepEqual(o.Deleted, []string{gone}) {
					t.Errorf("%+v", o)
				}
				if o := w.engines[1].Pass(); o.Err == nil || len(o.Deleted) != 0 {
					t.Errorf("tried again: %+v", o)
				}
				if got := note(); !reflect.DeepEqual(got, []string{gone}) {
					t.Errorf("the note is %v", got)
				}
			}
			w.must(w.engines[1].TurnOff()) // the rest goes with sync off too, and turning it on again forgets no note
			w.must(w.engines[1].TurnOn())
			if got := note(); !reflect.DeepEqual(got, []string{gone}) {
				t.Errorf("the note is %v after turning sync off and on", got)
			}
			if when != "after the note" {
				w.must(w.engines[1].TurnOff())
			}

			w.restart(1)
			removed := []string{}
			remove := w.engines[1].removeSaved
			w.engines[1].removeSaved = func(id string) error {
				removed = append(removed, id)
				delete(ring.others, "half "+id)
				return remove(id)
			}
			w.pass(1)
			if !reflect.DeepEqual(removed, []string{gone}) || !maps.Equal(ring.others, map[string]bool{stays: true}) {
				t.Errorf("removed %v, left %v", removed, ring.others)
			}
			if got := note(); len(got) != 0 {
				t.Errorf("the note stays: %v", got)
			}
			if got := hosts(t, w.lists[1]); len(got) != 1 || got[stays] == "" {
				t.Errorf("the list is %v", got)
			}
			w.pass(1)
			if len(removed) != 1 {
				t.Errorf("removed again: %v", removed)
			}
		})
	}
}

// Only what is deleted loses its sign-ins, and never a private key.
func TestArriving_NoteIsNoOrder(t *testing.T) {
	w := newWorld(t, 1)
	live, late := saved(t, w.lists[0], "live.example"), saved(t, w.lists[0], "late.example")
	w.must(w.lists[0].Delete(late))
	ring := w.rings[0]
	ring.others = map[string]bool{live: true, late: true}
	ring.keys = map[string]bool{late: true} // saved in the moment between the question and the deletion
	path := w.engines[0].path
	s := loadState(path)
	s.Forget = []string{live, late, "never"}
	w.must(s.save(path))
	for range 2 {
		w.pass(0)
		if got := loadState(path).Forget; !reflect.DeepEqual(got, []string{late}) || len(ring.others) != 2 {
			t.Errorf("noted are %v, left %v", got, ring.others)
		}
	}
	ring.locked = true
	delete(ring.keys, late)
	w.pass(0)
	ring.locked = false
	if len(ring.others) != 2 {
		t.Error("a locked Keychain counts as one without a key")
	}
	w.pass(0)
	if got := loadState(path).Forget; len(got) != 0 || !maps.Equal(ring.others, map[string]bool{live: true}) {
		t.Errorf("noted are %v, left %v", got, ring.others)
	}
}

// A state that can't be written: nothing is deleted, since what is to be removed couldn't be noted.
func TestArriving_NoteFirst(t *testing.T) {
	w := newWorld(t, 2)
	id := saved(t, w.lists[0], "box.example")
	w.settle()
	w.must(w.lists[0].Delete(id))
	w.pass(0)
	w.cloud.Deliver()
	path := w.engines[1].path
	w.engines[1].path = filepath.Join(filepath.Dir(path), "no folder", stateFile)
	good := loadState(path)
	readable := w.engines[1].ownKeys
	w.engines[1].path = path
	w.engines[1].ownKeys = func(ids []string) map[string]sshconn.OwnKey { // the folder is gone from here on
		w.engines[1].path = filepath.Join(filepath.Dir(path), "no folder", stateFile)
		return readable(ids)
	}
	if o := w.engines[1].Pass(); o.Err == nil || len(o.Deleted) != 0 || len(hosts(t, w.lists[1])) != 1 {
		t.Errorf("%+v", o)
	}
	w.engines[1].path, w.engines[1].ownKeys = path, readable
	if got := loadState(path); !reflect.DeepEqual(got, good) {
		t.Errorf("the state is %+v", got)
	}
	w.pass(1)
	if len(hosts(t, w.lists[1])) != 0 {
		t.Error("the next pass didn't delete it")
	}
}

// Kept is kept, on this Mac alone.
func TestKeep(t *testing.T) {
	w := newWorld(t, 3)
	id := saved(t, w.lists[0], "secret.example")
	w.settle()
	w.rings[1].keys[id] = true
	third := w.macs[2]
	third.Offline(true) // and misses all of this
	w.must(w.lists[0].Delete(id))
	w.pass(0)
	w.cloud.Deliver()
	w.pass(1)
	key := connectionKey + id
	is := func(when, state string) {
		t.Helper()
		if got := states(t, w.lists[1]); len(got) != 1 || got[id] != state {
			t.Errorf("%s: %v, want %s", when, got, state)
		}
		if got := states(t, w.lists[0]); len(got) != 0 {
			t.Errorf("%s: it is back where it was deleted: %v", when, got)
		}
		if s := texts(w.cloud.Server())[key]; strings.Contains(s, "secret") {
			t.Errorf("%s: iCloud holds %s", when, s)
		}
	}
	is("arrived", sshconn.Marked)
	w.must(w.lists[1].Keep(id))
	is("kept", sshconn.Kept)
	w.settle()
	is("after more passes", sshconn.Kept)

	// A Mac that hasn't heard of the deletion puts it back into iCloud, with a later edit.
	w.cloud.Put(key, `{"format":1,"updatedAt":"2033-01-01T00:00:00Z","host":"later.example"}`)
	w.macs[1].Download()
	if !w.pass(1) {
		t.Error("the deletion isn't sent over a live record")
	}
	w.macs[1].Upload()
	if s := texts(w.cloud.Server())[key]; !strings.Contains(s, "deletedAt") || strings.Contains(s, "example") {
		t.Errorf("iCloud holds %s", s)
	}
	third.Offline(false)
	w.settle()
	if got := states(t, w.lists[2]); len(got) != 0 {
		t.Errorf("the third Mac has %v", got)
	}
	is("after a later edit", sshconn.Kept)

	w.restart(1)
	w.must(w.engines[1].TurnOff())
	w.settle()
	w.must(w.engines[1].TurnOn())
	w.settle()
	is("after a restart, off and on", sshconn.Kept)

	w.must(w.engines[0].RemoveCopy())
	w.settle()
	is("after Remove from iCloud", sshconn.Kept)
	if n, err := w.engines[1].OnlyInICloud(); n != 0 || err != nil {
		t.Errorf("only in iCloud: %d, %v", n, err)
	}
	for i := range w.engines {
		w.must(w.engines[i].TurnOn())
	}
	w.settle()
	is("on again after that", sshconn.Kept)
	if s := texts(w.cloud.Server())[key]; !strings.Contains(s, "deletedAt") {
		t.Errorf("the deletion isn't in iCloud again: %q", s)
	}

	w.must(w.lists[1].Delete(id))
	if w.pass(1) {
		t.Error("deleting a kept one wrote to iCloud")
	}
	if got := states(t, w.lists[1]); len(got) != 0 {
		t.Errorf("deleted here too, and still %v", got)
	}
}

// iCloud is full: the deletion of a marked or kept connection goes all the same, and neither has a
// place there or counts as one without.
func TestArriving_NoRoom(t *testing.T) {
	w := newWorld(t, 2)
	const n = 1200
	for _, list := range w.lists {
		writeList(t, list.Path(), 0, n, 0)
	}
	w.settle()
	has := func(id string) bool { return texts(w.cloud.Server())[connectionKey+id] != "" }
	in, out := key("", 0), key("", n-1)
	if !has(in) || has(out) {
		t.Fatal("the test needs one with a place in iCloud and one without")
	}
	for _, id := range []string{in, out} {
		w.rings[1].keys[id] = true
		w.must(w.lists[0].Delete(id))
	}
	w.settle()
	w.must(w.lists[1].Keep(in))
	for _, id := range []string{in, out} { // a Mac that missed the deletion
		w.cloud.Put(connectionKey+id, `{"format":1,"updatedAt":"2033-01-01T00:00:00Z","host":"later.example"}`)
	}
	w.macs[1].Download()
	w.pass(1)
	w.macs[1].Upload()
	all := texts(w.cloud.Server())
	for _, id := range []string{in, out} {
		if s := all[connectionKey+id]; !strings.Contains(s, "deletedAt") {
			t.Errorf("iCloud holds %s", s)
		}
	}
	w.settle()
	all = texts(w.cloud.Server())
	connections := 0
	for k, v := range all {
		if ConnectionKey(k) && !strings.Contains(v, "deletedAt") {
			connections++
		}
	}
	if keys, bytes := size(all); keys > maxKeys || bytes > maxTotal {
		t.Errorf("%d keys, %d bytes", keys, bytes)
	}
	if s := w.engines[1].Status(); s.Count != n-2-connections {
		t.Errorf("%+v, want %d without room", s, n-2-connections)
	}
	if got := states(t, w.lists[1]); got[in] != sshconn.Kept || got[out] != sshconn.Marked || len(got) != n {
		t.Errorf("%q and %q of %d", got[in], got[out], len(got))
	}
}
