package cloudsync

// Phase 32 (SYNC-05): what goes to iCloud when not everything fits, and what is said then.

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func key(kind string, n int) string { return fmt.Sprintf("%s%032x", kind, n) }

// size is what the keys take in iCloud.
func size(all map[string]string) (keys, bytes int) {
	for k, v := range all {
		bytes += len(k) + len(v)
	}
	return len(all), bytes
}

// after is what iCloud holds once a pass has written.
func after(have, set map[string]string, remove []string) map[string]string {
	all := maps.Clone(have)
	maps.Copy(all, set)
	for _, k := range remove {
		delete(all, k)
	}
	return all
}

// fill is n keys of a kind, from number on, each of 100 bytes with its value.
func fill(kind string, from, n int) map[string]string { return fillOf(100, kind, from, n) }

func fillOf(each int, kind string, from, n int) map[string]string {
	all := map[string]string{}
	for i := range n {
		k := key(kind, from+i)
		all[k] = strings.Repeat("v", each-len(k))
	}
	return all
}

func livesOf(all ...map[string]string) map[string]bool {
	live := map[string]bool{}
	for _, m := range all {
		for k := range m {
			if strings.HasPrefix(k, connectionKey) {
				live[k] = true
			}
		}
	}
	return live
}

func TestRoom_Limits(t *testing.T) {
	t.Run("the number of keys", func(t *testing.T) {
		have := fill(connectionKey, 0, 500)
		for n, want := range map[int]int{maxKeys - 501: 0, maxKeys - 500: 0, maxKeys - 499: 1} {
			more := fill(connectionKey, 1000, n)
			set, remove, left := room(have, more, livesOf(have, more))
			if keys, _ := size(after(have, set, remove)); left != want || len(remove) != 0 || keys != 500+n-want {
				t.Errorf("%d more: %d left out, %d taken out, %d keys", n, left, len(remove), keys)
			}
		}
	})
	t.Run("the bytes in all", func(t *testing.T) {
		const most = maxTotal / 200
		have := fillOf(200, connectionKey, 0, most-1)
		k := key(connectionKey, 5000)
		free := maxTotal - 200*(most-1) - len(k) // for its value
		for size1, want := range map[int]int{free - 1: 0, free: 0, free + 1: 1} {
			set, remove, left := room(have, map[string]string{k: strings.Repeat("é", size1/2) + strings.Repeat("v", size1%2)}, livesOf(have, map[string]string{k: ""}))
			if _, bytes := size(after(have, set, remove)); left != want || len(remove) != 0 || bytes > maxTotal {
				t.Errorf("a value of %d bytes: %d left out, %d taken out, %d bytes", size1, left, len(remove), bytes)
			}
		}
	})
	t.Run("one record", func(t *testing.T) {
		w := newWorld(t, 2)
		ordinary := saved(t, w.lists[0], "ordinary.example")
		w.pass(0)
		// The record as iCloud gets it, to make one that is exactly as long as wanted.
		record := func(n int) string {
			b := `{"host":"h.example","updatedAt":"2026-05-01T12:00:00Z","x":""}`
			inCloud := len(`"format":1,`) + len(b)
			return strings.Replace(b, `"x":""`, `"x":"`+strings.Repeat("x", n-inCloud)+`"`, 1)
		}
		for n, want := range map[int]int{4095: 0, 4096: 0, 4097: 1} {
			id := fmt.Sprintf("%032x", n)
			var f struct {
				SchemaVersion int
				Connections   map[string]json.RawMessage
			}
			b, err := os.ReadFile(w.lists[0].Path())
			w.must(err)
			w.must(json.Unmarshal(b, &f))
			f.Connections[id] = json.RawMessage(record(n))
			b, err = json.Marshal(map[string]any{"schemaVersion": 1, "connections": f.Connections})
			w.must(err)
			w.must(os.WriteFile(w.lists[0].Path(), b, 0o600))
			w.pass(0)
			w.cloud.Deliver()
			value, _ := w.cloud.Server()[connectionKey+id].(string)
			if (value == "") != (want == 1) || value != "" && len(value) != n {
				t.Errorf("a record of %d bytes: %d bytes are in iCloud", n, len(value))
			}
			if want == 1 {
				if s := w.engines[0].Status(); s.Case != CaseNoRoom || s.Count != 1 {
					t.Errorf("the status is %+v", s)
				}
				if hosts(t, w.lists[0])[id] == "" {
					t.Error("it is gone from the list")
				}
				w.must(w.lists[0].Delete(id))
			}
		}
		w.pass(0)
		w.cloud.Deliver()
		w.pass(1)
		if s := w.engines[0].Status(); s.Case != CaseOn {
			t.Errorf("without the long one: %+v", s)
		}
		if hosts(t, w.lists[1])[ordinary] == "" {
			t.Error("the ordinary one didn't travel")
		}
	})
	t.Run("a deletion in the place of a record", func(t *testing.T) {
		// iCloud is over every limit, and the deletion is longer than the short record it replaces.
		have := fill(connectionKey, 0, 2*maxKeys)
		k := key(connectionKey, 7)
		have[k] = "{}"
		live := livesOf(have)
		live[k] = false
		set, remove, left := room(have, map[string]string{k: strings.Repeat("d", 90)}, live)
		if set[k] == "" {
			t.Error("the deletion isn't sent")
		}
		keys, bytes := size(after(have, set, remove))
		if keys > maxKeys || bytes > maxTotal || left != 2*maxKeys-keys {
			t.Errorf("%d keys, %d bytes, %d without room", keys, bytes, left)
		}
	})
}

// Something huge that isn't Portty's doesn't push the connections out.
func TestRoom_Foreign(t *testing.T) {
	known := fill(connectionKey, 0, 10)
	have := after(known, map[string]string{key(markerKey, 1): strings.Repeat("x", 2*maxTotal)}, nil)
	more := fill(connectionKey, 100, 1)
	if set, remove, left := room(have, more, livesOf(known, more)); len(set) != 1 || len(remove) != 0 || left != 0 {
		t.Errorf("%d sent, %d taken out, %d without room", len(set), len(remove), left)
	}
}

func TestRoom_Order(t *testing.T) {
	marker, turnOn := key(markerKey, 9), key(turnOnKey, 9)
	known := fill(connectionKey, 100, maxKeys-3)
	gone, more := fill(connectionKey, 9000, 2), fill(connectionKey, 0, 3)
	want := map[string]string{marker: "m", turnOn: "1"}
	maps.Copy(want, gone)
	maps.Copy(want, more)
	live := livesOf(known, more)

	set, remove, left := room(known, want, live)
	// Three keys are free and four go first, so the last known one makes room, and no new one has any.
	last := key(connectionKey, 100+maxKeys-4)
	if !slices.Equal(slices.Sorted(maps.Keys(set)), slices.Sorted(maps.Keys(map[string]bool{marker: true, turnOn: true, key(connectionKey, 9000): true, key(connectionKey, 9001): true}))) ||
		!slices.Equal(remove, []string{last}) || left != 4 {
		t.Errorf("set %d keys, removed %v, %d left out", len(set), remove, left)
	}

	// The less room there is, the less goes, from the end of the order.
	junk := func(n int) map[string]string { return fill(connectionKey, 50000, n) } // no connection of this Mac's: it stays
	for free, want := range map[int][]string{
		0: nil,
		1: {marker},
		2: {marker, turnOn},
		3: {marker, turnOn, key(connectionKey, 9000)},
		4: {marker, turnOn, key(connectionKey, 9000), key(connectionKey, 9001)},
		5: {marker, turnOn, key(connectionKey, 9000), key(connectionKey, 9001), key(connectionKey, 0)},
	} {
		asked := map[string]string{marker: "m", turnOn: "1"}
		maps.Copy(asked, gone)
		maps.Copy(asked, more)
		set, remove, _ := room(junk(maxKeys-free), asked, live)
		if got := slices.Sorted(maps.Keys(set)); !slices.Equal(got, slices.Sorted(slices.Values(want))) || len(remove) != 0 {
			t.Errorf("room for %d: %v and %d taken out, want %v", free, got, len(remove), want)
		}
	}
}

// writeList makes a connections.json with n connections and gone deleted ones.
func writeList(t *testing.T, path string, from, n, gone int) {
	t.Helper()
	records := map[string]any{}
	for i := range n {
		records[fmt.Sprintf("%032x", from+i)] = map[string]string{"host": fmt.Sprintf("h%d.example", i), "updatedAt": "2026-05-01T12:00:00Z"}
	}
	for i := range gone {
		records[fmt.Sprintf("f%031x", i)] = map[string]string{"deletedAt": "2026-05-01T12:00:00Z", "updatedAt": "2026-05-01T12:00:00Z"}
	}
	b, err := json.Marshal(map[string]any{"schemaVersion": 1, "connections": records})
	if err == nil {
		err = os.WriteFile(path, b, 0o600)
	}
	if err != nil {
		t.Fatal(err)
	}
}

func texts(server map[string]any) map[string]string {
	all := map[string]string{}
	for k, v := range server {
		all[k], _ = v.(string)
	}
	return all
}

// Two Macs with the same list choose alike, whoever is first, and stop writing.
func TestRoom_TwoMacs(t *testing.T) {
	var before map[string]string
	for _, first := range []int{0, 1} {
		w := newWorld(t, 2)
		for _, list := range w.lists {
			writeList(t, list.Path(), 0, 1200, 0)
		}
		w.pass(first)
		if rounds := w.settle(); rounds > 2 {
			t.Errorf("somebody wrote in %d rounds", rounds)
		}
		all := texts(w.cloud.Server())
		connections := maps.Clone(all)
		maps.DeleteFunc(connections, func(k, _ string) bool { return !ConnectionKey(k) })
		if keys, bytes := size(all); keys > maxKeys || bytes > maxTotal {
			t.Errorf("%d keys, %d bytes", keys, bytes)
		}
		for i, e := range w.engines {
			if s := e.Status(); s.Case != CaseNoRoom || s.Count != 1200-len(connections) {
				t.Errorf("Mac %d says %+v with %d in iCloud", i, s, len(connections))
			}
		}
		if before != nil && !reflect.DeepEqual(connections, before) {
			t.Error("who came first decides which ones have room")
		}
		before = connections
	}
}

func TestRoom_Tombstones(t *testing.T) {
	w := newWorld(t, 2)
	writeList(t, w.lists[0].Path(), 0, 200, 900)
	w.settle()
	all := texts(w.cloud.Server())
	deletions, connections := 0, 0
	for k, v := range all {
		switch {
		case strings.Contains(v, "deletedAt"):
			deletions++
		case ConnectionKey(k):
			connections++
		}
	}
	if keys, bytes := size(all); deletions != 900 || keys > maxKeys || bytes > maxTotal {
		t.Errorf("%d deletions, %d keys, %d bytes", deletions, keys, bytes)
	}
	if s := w.engines[0].Status(); connections == 0 || s.Case != CaseNoRoom || s.Count != 200-connections {
		t.Errorf("%d connections are in iCloud, and the status is %+v", connections, s)
	}
	if n := len(hosts(t, w.lists[0])); n != 200 {
		t.Errorf("the list has %d", n)
	}
	// It took one more before its own turn-on ID needed the room.
	if n := len(hosts(t, w.lists[1])); n < connections || n > connections+1 {
		t.Errorf("the other Mac has %d, want %d", n, connections)
	}
}

// macOS says that there is no room, and Portty can't count.
func TestRoom_QuotaNotice(t *testing.T) {
	m := newMac(t)
	m.turnOn()
	m.pass()
	full := func(want bool, when string) {
		t.Helper()
		if s := m.engine.Status(); (s.Case == CaseNoRoom) != want || s.Count != 0 {
			t.Errorf("%s: %+v", when, s)
		}
	}
	full(false, "at first")
	m.Notify(NoticeQuota)
	full(true, "after the notice")
	m.pass()
	full(true, "after a pass that had nothing to write")
	m.OnWrite = func() { m.Notify(NoticeQuota) }
	saved(t, m.list, "two.example")
	m.pass()
	full(true, "macOS says so again")
	m.OnWrite = nil
	saved(t, m.list, "three.example")
	m.engine.store = failing{m}
	if o := m.engine.Pass(); o.Err == nil {
		t.Error("the write didn't fail")
	}
	full(true, "after a write that failed")
	m.engine.store = m
	m.pass()
	full(false, "after a pass that wrote")
}

// failing is a storage that takes nothing.
type failing struct{ *oneMac }

func (failing) Write(map[string]string, []string) error { return errors.New("refused") }
