package cloudsync

// Phase 32 (SYNC-02, SYNC-05): the copy in iCloud is removed. iCloud is testutil.Cloud, in memory.

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// restart is a new launch of Portty on a Mac.
func (w *world) restart(mac int) {
	w.engines[mac] = w.rings[mac].engine(w.macs[mac], w.lists[mac])
}

// kinds counts the keys that iCloud's server holds.
func (w *world) kinds() (connections, turnOns, markers int) {
	for key := range w.cloud.Server() {
		switch {
		case ConnectionKey(key):
			connections++
		case strings.HasPrefix(key, turnOnKey):
			turnOns++
		case strings.HasPrefix(key, markerKey):
			markers++
		}
	}
	return connections, turnOns, markers
}

func (w *world) empty(when string) {
	w.t.Helper()
	if c, on, rm := w.kinds(); c != 0 || on != 0 || rm != 1 {
		w.t.Errorf("%s: iCloud holds %d connections, %d turn-on IDs and %d markers, want only one marker", when, c, on, rm)
	}
}

func (w *world) off(mac int, banner string) {
	w.t.Helper()
	if s := w.engines[mac].Status(); s.On || s.Case != CaseRemoved || s.Banner != banner || s.At.IsZero() {
		w.t.Errorf("Mac %d: %+v", mac, s)
	}
}

func lists(t *testing.T, w *world) (all []map[string]string) {
	t.Helper()
	for _, list := range w.lists {
		all = append(all, hosts(t, list))
	}
	return all
}

func TestRemove_OtherMacStops(t *testing.T) {
	w := newWorld(t, 2)
	saved(t, w.lists[0], "one.example")
	saved(t, w.lists[1], "two.example")
	w.cloud.Put("c."+strings.Repeat("e", 32), 5) // what nobody can use goes too
	w.settle()
	before := lists(t, w)
	if len(before[0]) != 2 || len(before[1]) != 2 {
		t.Fatalf("they have %v", before)
	}

	w.must(w.engines[0].RemoveCopy())
	w.off(0, "")
	w.cloud.Deliver()
	w.empty("after the removal")
	for _, value := range w.cloud.Server() {
		var m map[string]any
		if err := json.Unmarshal([]byte(value.(string)), &m); err != nil || len(m) != 2 || m["date"] == nil || len(m["ids"].([]any)) != 2 {
			t.Errorf("the marker is %v", value)
		}
	}
	w.pass(1)
	w.off(1, OffRemoved)
	if asked, heard := w.engines[0].Status().At, w.engines[1].Status().At; !asked.Equal(heard) {
		t.Errorf("asked for at %v, there it says %v", asked, heard)
	}
	w.settle()
	w.empty("at the end")
	if after := lists(t, w); !reflect.DeepEqual(after, before) {
		t.Errorf("the lists are %v, not %v", after, before)
	}
	w.restart(1)
	w.off(1, OffRemoved)
	w.must(w.engines[1].DismissNotice())
	w.off(1, "")
}

func TestRemove_OfflineMac(t *testing.T) {
	for _, again := range []bool{false, true} {
		t.Run(fmt.Sprintf("another one started again: %v", again), func(t *testing.T) {
			w := newWorld(t, 3)
			saved(t, w.lists[0], "one.example")
			w.settle()
			w.macs[1].Offline(true)
			w.now = w.now.Add(20 * 24 * time.Hour)
			saved(t, w.lists[1], "late.example")
			w.pass(1)

			w.must(w.engines[0].RemoveCopy())
			w.cloud.Deliver()
			w.pass(2)
			w.cloud.Deliver()
			theirs := saved(t, w.lists[2], "theirs.example")
			if again {
				w.must(w.engines[2].TurnOn())
				w.pass(2)
				w.cloud.Deliver()
			}

			w.macs[1].Offline(false)
			w.cloud.Deliver()
			if c, _, _ := w.kinds(); c == 0 {
				t.Fatal("what it had still sent didn't come")
			}
			w.pass(1)
			if s := w.engines[1].Status(); s.On || s.Banner != OffRemoved {
				t.Errorf("the status is %+v", s)
			}
			if n := len(hosts(t, w.lists[1])); n != 2 {
				t.Errorf("it has %d connections, want 2", n)
			}
			w.settle()
			if !again {
				w.empty("at the end")
				return
			}
			if !w.engines[2].On() || w.cloud.Server()[connectionKey+theirs] == nil {
				t.Error("the one that started again doesn't sync")
			}
		})
	}
}

func TestRemove_TurnedOnAgain(t *testing.T) {
	w := newWorld(t, 3)
	saved(t, w.lists[0], "one.example")
	w.must(w.engines[2].TurnOff())
	w.settle()
	w.macs[2].Offline(true) // nobody knows of its turn-on ID
	w.must(w.engines[2].TurnOn())
	saved(t, w.lists[2], "three.example")
	w.pass(2)

	w.must(w.engines[0].RemoveCopy())
	w.settle()
	w.empty("without the third Mac")
	w.off(1, OffRemoved)

	w.macs[2].Offline(false)
	w.settle()
	if s := w.engines[2].Status(); !s.On || s.Banner != "" {
		t.Errorf("the one that turned on later: %+v", s)
	}
	if c, on, rm := w.kinds(); c != 2 || on != 1 || rm != 1 {
		t.Errorf("iCloud holds %d connections, %d turn-on IDs, %d markers", c, on, rm)
	}

	// The others turn it on again: the old marker means nothing to them.
	w.must(w.engines[0].TurnOn())
	w.must(w.engines[1].TurnOn())
	w.settle()
	for i, e := range w.engines {
		if s := e.Status(); !s.On || s.Banner != "" {
			t.Errorf("Mac %d: %+v", i, s)
		}
	}
	if all := w.agree(); len(all) != 2 {
		t.Errorf("they have %v", all)
	}
}

func TestRemove_AnyOrder(t *testing.T) {
	parts := func(w *world) [][]string {
		var marker, records, ids []string
		for key := range w.macs[0].Unsent() {
			switch {
			case strings.HasPrefix(key, markerKey):
				marker = append(marker, key)
			case ConnectionKey(key):
				records = append(records, key)
			default:
				ids = append(ids, key)
			}
		}
		slices.Sort(records)
		return [][]string{marker, records[:1], records[1:], ids}
	}
	for _, order := range orders(4) {
		t.Run(fmt.Sprint(order), func(t *testing.T) {
			w := newWorld(t, 2)
			for i := range 3 {
				saved(t, w.lists[i%2], fmt.Sprintf("h%d.example", i))
			}
			w.settle()
			before := lists(t, w)
			w.must(w.engines[0].RemoveCopy())
			all := parts(w)
			if len(all[0]) != 1 || len(all[2]) != 2 || len(all[3]) != 2 {
				t.Fatalf("it wrote %v", all)
			}
			for _, i := range order {
				w.macs[0].Upload(all[i]...)
				w.macs[1].Download(all[i]...)
				w.pass(1)
				w.macs[1].Upload() // and is heard at once
			}
			w.settle()
			w.off(1, OffRemoved)
			w.empty("at the end")
			if after := lists(t, w); !reflect.DeepEqual(after, before) {
				t.Errorf("the lists are %v, not %v", after, before)
			}
		})
	}

	t.Run("the marker is lost until the next launch", func(t *testing.T) {
		w := newWorld(t, 2)
		saved(t, w.lists[0], "one.example")
		w.settle()
		before := lists(t, w)
		w.must(w.engines[0].RemoveCopy())
		w.pass(0)
		w.macs[0].Drop(parts(w)[0]...)
		w.settle()
		if c, _, rm := w.kinds(); !w.engines[1].On() || c != 1 || rm != 0 {
			t.Fatalf("on %v, %d connections, %d markers; want the other Mac to go on", w.engines[1].On(), c, rm)
		}
		w.restart(0)
		if !w.engines[0].Active() {
			t.Error("the app wouldn't start the storage")
		}
		if !w.pass(0) || w.pass(0) {
			t.Error("a launch has to write the marker again, once")
		}
		w.settle()
		w.off(1, OffRemoved)
		w.empty("at the end")
		w.restart(0)
		if w.pass(0) {
			t.Error("it wrote a marker that is there")
		}
		if after := lists(t, w); !reflect.DeepEqual(after, before) {
			t.Errorf("the lists are %v, not %v", after, before)
		}

		// Turned on again here, it is nobody's any more.
		w.must(w.engines[0].TurnOn())
		w.must(w.engines[0].TurnOff())
		if w.engines[0].Active() {
			t.Error("it still looks after the old marker")
		}
	})
}

func TestRemove_DeletedStaysDeleted(t *testing.T) {
	w := newWorld(t, 2)
	stays := saved(t, w.lists[0], "stays.example")
	gone, late := saved(t, w.lists[0], "gone.example"), saved(t, w.lists[0], "late.example")
	w.settle()
	w.must(w.lists[0].Delete(gone))
	w.settle()
	w.macs[1].Offline(true) // it never hears of this one before the removal
	w.must(w.lists[0].Delete(late))
	w.pass(0)
	w.must(w.engines[0].RemoveCopy())
	w.macs[1].Offline(false)
	w.settle()
	w.empty("removed")
	if n := len(hosts(t, w.lists[1])); n != 2 {
		t.Errorf("the other Mac has %d, want 2", n)
	}
	for _, first := range []int{1, 0} {
		w.must(w.engines[first].TurnOn())
		w.settle()
	}
	if all := w.agree(); len(all) != 1 || all[stays] == nil {
		t.Errorf("they have %v", all)
	}
}

// A marker comes from outside: at most it turns sync off.
func TestRemove_CraftedMarker(t *testing.T) {
	many := func(own string) string {
		return `{"date":"2026-05-01T12:00:00Z","ids":["` + own + `"` + strings.Repeat(`,"`+strings.Repeat("a", 32)+`"`, 5000) + `]}`
	}
	for name, c := range map[string]struct {
		value func(own string) any
		on    bool
	}{
		"too many IDs":    {func(own string) any { return many(own) }, true},
		"data":            {func(string) any { return []byte("x") }, true},
		"no JSON":         {func(own string) any { return own }, true},
		"a list":          {func(own string) any { return `["` + own + `"]` }, true},
		"null":            {func(string) any { return `null` }, true},
		"IDs of any type": {func(own string) any { return `{"date":"2026-05-01T12:00:00Z","ids":["` + own + `",5]}` }, true},
		"a wrong date":    {func(own string) any { return `{"date":"yesterday","ids":["` + own + `"]}` }, true},
		"no ID":           {func(string) any { return `{"date":"2026-05-01T12:00:00Z","ids":["",null]}` }, true},
		"a connection's":  {func(string) any { return `{"date":"2026-05-01T12:00:00Z","ids":["` + strings.Repeat("c", 32) + `"]}` }, true},
		"no date":         {func(own string) any { return `{"ids":["` + own + `"]}` }, false},
		"a date far away": {func(own string) any { return `{"date":"9999-12-31T23:59:59Z","ids":["` + own + `"]}` }, false},
		"unknown fields":  {func(own string) any { return `{"date":"2026-05-01T12:00:00Z","ids":["` + own + `"],"x":{}}` }, false},
	} {
		t.Run(name, func(t *testing.T) {
			m := newMac(t)
			theirs := strings.Repeat("c", 32)
			m.cloud.Put("c."+theirs, foreignRecord)
			m.cloud.Deliver()
			m.turnOn()
			m.pass()
			m.cloud.Put(key(markerKey, 1), c.value(loadState(m.engine.path).TurnOn))
			m.cloud.Deliver()
			before := m.text()
			for range 2 {
				m.pass()
			}
			s := m.engine.Status()
			if s.On != c.on || !c.on && (s.Banner != OffRemoved || s.At.IsZero()) {
				t.Errorf("the status is %+v", s)
			}
			if after := m.text(); after != before {
				t.Errorf("the list is now %s", after)
			}
			if there := m.cloud.Server()["c."+theirs] != nil; there != c.on {
				t.Errorf("the record is in iCloud: %v", there)
			}
		})
	}
	t.Run("records that only iCloud has", func(t *testing.T) {
		m := newMac(t)
		m.turnOn()
		m.pass()
		// Both come in one download: it never had this connection, so it isn't its own to take away.
		m.cloud.Put("c."+strings.Repeat("c", 32), foreignRecord)
		m.cloud.Put(key(markerKey, 1), `{"date":"2026-05-01T12:00:00Z","ids":["`+loadState(m.engine.path).TurnOn+`"]}`)
		m.cloud.Deliver()
		m.pass()
		if m.engine.On() || m.cloud.Server()["c."+strings.Repeat("c", 32)] == nil || m.cloud.Server()["c."+m.mine] != nil {
			t.Errorf("on %v, iCloud holds %v", m.engine.On(), m.cloud.Server())
		}
	})
}

// A hundred turn-on IDs fit into one marker. If there are more, there are more markers.
func TestRemove_ManyMacs(t *testing.T) {
	m := newMac(t)
	for i := range 2*maxNamed + 1 {
		m.cloud.Put(key(turnOnKey, i), "1")
	}
	m.cloud.Deliver()
	m.must(m.engine.RemoveCopy())
	m.cloud.Deliver()
	server := texts(m.cloud.Server())
	named := markers(server)
	for _, value := range server {
		if len(value) > maxMarker {
			t.Errorf("a marker of %d bytes", len(value))
		}
	}
	if len(server) != 3 || len(named) != 2*maxNamed+1 {
		t.Errorf("%d keys name %d IDs", len(server), len(named))
	}
}

func (m *oneMac) must(err error) {
	m.t.Helper()
	if err != nil {
		m.t.Fatal(err)
	}
}

func TestRemove_NoIdentity(t *testing.T) {
	for name, c := range map[string]struct {
		change func(m *oneMac)
		want   error
	}{
		"signed out":                          {func(m *oneMac) { m.SignIn(nil) }, ErrUnavailable},
		"another account":                     {func(m *oneMac) { m.SignIn([]byte("two")) }, ErrUnavailable},
		"another while reading":               {func(m *oneMac) { m.OnRead = func() { m.SignIn([]byte("two")) } }, ErrUnavailable},
		"the write fails":                     {func(m *oneMac) { m.engine.store = failing{m} }, ErrUnavailable},
		"the write is taken and then refused": {func(m *oneMac) { m.engine.store = refusing{m} }, ErrUnavailable},
		"the state can't be stored": {func(m *oneMac) {
			dir := filepath.Dir(m.list.Path())
			m.must(os.Chmod(dir, 0o500))
			m.t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
		}, os.ErrPermission},
	} {
		for _, on := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s, sync on: %v", name, on), func(t *testing.T) {
				m := newMac(t)
				m.turnOn()
				m.pass()
				m.cloud.Put("c."+strings.Repeat("a", 32), foreignRecord)
				m.cloud.Deliver()
				if !on {
					m.must(m.engine.TurnOff())
					m.cloud.Deliver()
				}
				if n, err := m.engine.OnlyInICloud(); n != 1 || err != nil {
					t.Fatalf("the question says %d, %v", n, err)
				}
				state, err := os.ReadFile(m.engine.path)
				m.must(err)
				list, server := m.text(), m.cloud.Server()

				c.change(m)
				if err := m.engine.RemoveCopy(); !errors.Is(err, c.want) {
					t.Errorf("it said %v, want %v", err, c.want)
				}
				m.OnRead = nil
				m.cloud.Deliver()
				if after, _ := os.ReadFile(m.engine.path); string(after) != string(state) {
					t.Errorf("the state is now %s", after)
				}
				if m.text() != list || !maps.Equal(texts(m.cloud.Server()), texts(server)) {
					t.Errorf("iCloud holds %v, before %v", m.cloud.Server(), server)
				}
			})
		}
	}
	t.Run("refused, and the next pass", func(t *testing.T) {
		m := newMac(t)
		m.turnOn()
		m.pass()
		m.engine.store = refusing{m}
		if err := m.engine.RemoveCopy(); !errors.Is(err, ErrUnavailable) {
			t.Error(err)
		}
		m.engine.store = m
		m.pass()
		if s := m.engine.Status(); !s.On || s.Banner != "" {
			t.Errorf("sync went off after all: %+v", s)
		}
	})
	t.Run("another account while it is refused", func(t *testing.T) {
		m := newMac(t)
		m.turnOn()
		m.pass()
		_, _, before := m.Calls()
		m.engine.store = refusing{m}
		m.OnWrite = func() { m.SignIn([]byte("two")) }
		if err := m.engine.RemoveCopy(); !errors.Is(err, ErrUnavailable) {
			t.Error(err)
		}
		if _, _, n := m.Calls(); n != before+1 {
			t.Errorf("%d writes, want one: the storage may be the other account's now", n-before)
		}
	})
	t.Run("never on, and no account", func(t *testing.T) {
		m := newMac(t)
		m.Token = nil
		if _, err := m.engine.OnlyInICloud(); !errors.Is(err, ErrUnavailable) {
			t.Error(err)
		}
		if err := m.engine.RemoveCopy(); !errors.Is(err, ErrUnavailable) {
			t.Error(err)
		}
		if _, err := os.Stat(m.engine.path); err == nil {
			t.Error("it stored something")
		}
	})
}

// The question names what is lost. It reads, and merges nothing.
func TestRemove_OnlyInICloud(t *testing.T) {
	m := newMac(t)
	gone := saved(t, m.list, "gone.example")
	m.must(m.list.Delete(gone))
	for id, value := range map[string]any{
		m.mine:                  `{"format":1,"host":"newer.example","updatedAt":"2099-01-01T00:00:00Z"}`,
		gone:                    foreignRecord,
		strings.Repeat("a", 32): foreignRecord,
		strings.Repeat("b", 32): `{"format":2,"host":"later.example"}`,
		strings.Repeat("c", 32): 5,
		strings.Repeat("d", 32): `{"format":1,"deletedAt":"2026-01-01T00:00:00Z"}`,
		"e":                     foreignRecord,
	} {
		m.cloud.Put("c."+id, value)
	}
	m.cloud.Deliver()
	before := m.text()
	if n, err := m.engine.OnlyInICloud(); n != 3 || err != nil {
		t.Errorf("%d, %v; want 3", n, err)
	}
	if m.text() != before {
		t.Error("it changed the list")
	}
	m.must(os.WriteFile(m.list.Path(), []byte("{"), 0o600))
	if n, err := m.engine.OnlyInICloud(); n != 5 || err != nil {
		t.Errorf("with a list that can't be used: %d, %v; want 5", n, err)
	}
}

// refusing is a storage that takes everything and then says that it didn't: the real one sets the keys in memory first.
type refusing struct{ Store }

func (r refusing) Write(set map[string]string, remove []string) error {
	_ = r.Store.Write(set, remove)
	return errors.New("refused")
}
