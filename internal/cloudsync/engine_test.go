package cloudsync

// Phase 32 (SYNC-01, SYNC-02): one pass. iCloud is testutil.Cloud, in memory; the merge's own rules
// are internal/sshconn/merge_test.go's.

import (
	"errors"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/scottkw/portty/internal/sshconn"
	"github.com/scottkw/portty/internal/testutil"
)

// syncedMac is a Mac with sync on and a folder of its own.
func syncedMac(t *testing.T, mac *testutil.CloudMac) (*Engine, *sshconn.Catalog) {
	t.Helper()
	dir := t.TempDir()
	list := sshconn.OpenCatalog(dir)
	e := newRing(t).engine(mac, list)
	if err := e.TurnOn(); err != nil {
		t.Fatal(err)
	}
	return e, list
}

func saved(t *testing.T, list *sshconn.Catalog, host string) string {
	t.Helper()
	id, err := list.Save(sshconn.Connection{Host: host, Auth: sshconn.AuthAuto}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// hosts are the servers in a list, by ID.
func hosts(t *testing.T, list *sshconn.Catalog) map[string]string {
	t.Helper()
	entries, status := list.List()
	if status != sshconn.CatalogOK {
		t.Fatalf("the list is %s", status)
	}
	all := map[string]string{}
	for _, e := range entries {
		all[e.ID] = e.Host
	}
	return all
}

func TestSync_KeysAndOddValues(t *testing.T) {
	cloud := testutil.NewCloud()
	good := strings.Repeat("a", 32)
	record := `{"format":1,"host":"good.example"}`
	others := map[string]any{ // none of these is a connection this Portty can use
		"c." + strings.Repeat("b", 32):    []byte("data"),
		"c." + strings.Repeat("c", 32):    5,
		"c." + strings.Repeat("d", 31):    record,
		"c." + strings.Repeat("e", 32):    `{"format":2,"host":"later.example"}`,
		"c." + strings.Repeat("f", 5000):  record,
		"x." + good:                       record,
		good:                              record,
		"C." + good:                       record,
		"rm." + good:                      7,
		"probe." + strings.Repeat("0", 9): "left by the probe",
	}
	for key, value := range others {
		cloud.Put(key, value)
	}
	cloud.Put("c."+good, record)
	mac := cloud.Mac()
	e, list := syncedMac(t, mac)
	mine := saved(t, list, "mine.example")
	cloud.Deliver()

	refused := func() {
		t.Helper()
		if st := e.Status(); st.Case != CaseRefused || st.Count != 5 {
			t.Errorf("%+v, want 5 refused", st)
		}
	}
	o := e.Pass()
	if o.Err != nil || !reflect.DeepEqual(o.Changed, []string{good}) || len(o.Deleted) != 0 {
		t.Errorf("%+v, want %s changed", o, good)
	}
	refused()
	if got := hosts(t, list); !reflect.DeepEqual(got, map[string]string{good: "good.example", mine: "mine.example"}) {
		t.Errorf("the list is %v", got)
	}
	cloud.Deliver()
	server := cloud.Server()
	if s, _ := server["c."+mine].(string); !strings.Contains(s, "mine.example") {
		t.Errorf("mine is %v in iCloud", server["c."+mine])
	}
	for key, value := range others {
		if !reflect.DeepEqual(server[key], value) {
			t.Errorf("%.40s was changed to %v", key, server[key])
		}
	}
	if len(server) != len(others)+3 { // the turn-on ID too
		t.Errorf("%d keys in iCloud, want %d", len(server), len(others)+3)
	}
	if _, reads, writes := mac.Calls(); reads != 1 || writes != 1 {
		t.Errorf("%d reads and %d writes, want one each", reads, writes)
	}
	if o := e.Pass(); len(o.Changed) != 0 {
		t.Errorf("the next pass: %+v", o)
	}
	refused()
	if _, _, writes := mac.Calls(); writes != 1 {
		t.Error("the next pass wrote again")
	}
}

// A list that can't be used is an error, and iCloud keeps what it has.
func TestSync_UnusableList(t *testing.T) {
	cloud := testutil.NewCloud()
	cloud.Put("c."+strings.Repeat("a", 32), `{"format":1,"host":"a.example"}`)
	mac := cloud.Mac()
	e, list := syncedMac(t, mac)
	cloud.Deliver()
	if err := os.WriteFile(list.Path(), []byte(`{"schemaVersion":2}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if o := e.Pass(); o.Err == nil || len(o.Changed)+len(o.Deleted) != 0 {
		t.Errorf("%+v", o)
	}
	if _, _, writes := mac.Calls(); writes != 0 {
		t.Error("it wrote")
	}
}

// A read that fails is no empty iCloud: nothing is sent over what may be there, and nothing is called removed.
func TestSync_FailedRead(t *testing.T) {
	m := newMac(t)
	m.turnOn()
	m.pass()
	gone := saved(t, m.list, "gone.example")
	m.pass()
	// What is there now is newer than this Mac's.
	m.cloud.Put("c."+m.mine, `{"format":1,"host":"newer.example","updatedAt":"2099-01-01T00:00:00Z"}`)
	m.Download()
	m.must(m.engine.DeletedHere(gone, func() error { return m.list.Delete(gone) }))
	before, state := m.text(), loadState(m.engine.path)
	_, _, writes := m.Calls()

	unread := errors.New("unreadable")
	m.ReadErr = unread
	for range 2 {
		if o := m.engine.Pass(); !errors.Is(o.Err, unread) || len(o.Changed)+len(o.Deleted)+len(o.Marked) != 0 {
			t.Errorf("%+v", o)
		}
	}
	if n, err := m.engine.OnlyInICloud(); !errors.Is(err, ErrUnavailable) {
		t.Errorf("only in iCloud: %d, %v", n, err)
	}
	if err := m.engine.RemoveCopy(); !errors.Is(err, ErrUnavailable) {
		t.Errorf("removing the copy: %v", err)
	}
	if _, _, n := m.Calls(); n != writes {
		t.Errorf("%d writes", n-writes)
	}
	if m.text() != before || !reflect.DeepEqual(loadState(m.engine.path), state) {
		t.Errorf("the list or the state changed: %s", m.text())
	}

	m.ReadErr = nil
	m.pass()
	if got := hosts(t, m.list); !reflect.DeepEqual(got, map[string]string{m.mine: "newer.example"}) {
		t.Errorf("then the list is %v", got)
	}
}

// Every row of 32-UI-SPEC section 2 by what is true on this Mac, and which one wins.
func TestStatus_Rows(t *testing.T) {
	const theirs = `{"format":1,"host":"theirs.example"}`
	id := strings.Repeat("a", 32)
	type mac struct {
		*testutil.CloudMac
		cloud  *testutil.Cloud
		engine *Engine
		list   *sshconn.Catalog
	}
	arrive := func(m mac) { m.cloud.Put("c."+id, theirs) }
	refused := func(m mac) { m.cloud.Put("c."+strings.Repeat("b", 32), "{}") }
	unusable := func(m mac) {
		if err := os.WriteFile(m.list.Path(), []byte(`{"schemaVersion":2}`), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	on := func(m mac) {
		if err := m.engine.TurnOn(); err != nil {
			t.Fatal(err)
		}
	}
	off := func(m mac) {
		if err := m.engine.TurnOff(); err != nil {
			t.Fatal(err)
		}
	}
	pass := func(m mac) { m.cloud.Deliver(); m.engine.Pass() }
	remove := func(m mac) {
		if err := m.engine.RemoveCopy(); err != nil {
			t.Fatal(err)
		}
	}
	named := func(m mac) { // another Mac removed the copy
		m.cloud.Put("rm."+id, `{"date":"2026-05-01T12:00:00Z","ids":["`+loadState(m.engine.path).TurnOn+`"]}`)
	}
	tooLong := func(m mac) {
		b := `{"schemaVersion":1,"connections":{"` + strings.Repeat("e", 32) + `":{"host":"h.example","x":"` + strings.Repeat("x", 5000) + `"}}}`
		if err := os.WriteFile(m.list.Path(), []byte(b), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	quota := func(m mac) { m.engine.Notice(NoticeQuota) }
	account := func(token string) func(mac) {
		return func(m mac) {
			m.Token = nil
			if token != "" {
				m.Token = []byte(token)
			}
		}
	}
	for name, c := range map[string]struct {
		steps []func(mac)
		want  Status
	}{
		"1 the list, off":           {[]func(mac){unusable}, Status{Case: CaseList}},
		"1 before everything":       {[]func(mac){on, arrive, refused, pass, unusable, account("")}, Status{On: true, Case: CaseList}},
		"3 another account":         {[]func(mac){on, account("two"), pass}, Status{Case: CaseAccount, Banner: OffAccount}},
		"3 with its copy":           {[]func(mac){on, account("two"), arrive, pass}, Status{Case: CaseAccount, Banner: OffAccount}},
		"4 removed here":            {[]func(mac){on, arrive, pass, remove}, Status{Case: CaseRemoved}},
		"4 removed there":           {[]func(mac){on, pass, named, pass}, Status{Case: CaseRemoved, Banner: OffRemoved}},
		"4 ends with a new copy":    {[]func(mac){on, pass, named, pass, arrive, pass}, Status{Case: CaseOff, Copy: true, Banner: OffRemoved}},
		"4 not while it is on":      {[]func(mac){on, pass, remove, on, pass}, Status{On: true, Case: CaseOn}},
		"3 before 4":                {[]func(mac){on, pass, named, account("two"), pass}, Status{Case: CaseAccount, Banner: OffAccount}},
		"5 off":                     {nil, Status{Case: CaseOff}},
		"5 off, a copy":             {[]func(mac){arrive, pass}, Status{Case: CaseOff, Copy: true}},
		"5 turned off":              {[]func(mac){on, arrive, pass, off}, Status{Case: CaseOff, Copy: true}},
		"5 off, signed out since":   {[]func(mac){on, arrive, pass, off, account("")}, Status{Case: CaseOff}},
		"5 off by hand after row 3": {[]func(mac){on, account("two"), pass, on, off}, Status{Case: CaseOff}},
		"6 no account":              {[]func(mac){on, account("")}, Status{On: true, Case: CaseNoAccount}},
		"6 never one":               {[]func(mac){account(""), on, pass}, Status{On: true, Case: CaseNoAccount, NoAccount: true}},
		"6 before 8 and 10":         {[]func(mac){on, arrive, refused, pass, account("")}, Status{On: true, Case: CaseNoAccount}},
		"7 one is too long":         {[]func(mac){on, tooLong, pass}, Status{On: true, Case: CaseNoRoom, Count: 1}},
		"7 before 8 and 10":         {[]func(mac){on, tooLong, arrive, refused, pass}, Status{On: true, Case: CaseNoRoom, Count: 1, Copy: true}},
		"7 as macOS says":           {[]func(mac){on, arrive, pass, quota, pass}, Status{On: true, Case: CaseNoRoom, Copy: true}},
		"7 not with sync off":       {[]func(mac){on, tooLong, pass, quota, off}, Status{Case: CaseOff}},
		"7 not after 6":             {[]func(mac){on, tooLong, pass, account("")}, Status{On: true, Case: CaseNoAccount}},
		"8 refused":                 {[]func(mac){on, refused, pass}, Status{On: true, Case: CaseRefused, Count: 1, Copy: true}},
		"8 before 10":               {[]func(mac){on, arrive, refused, pass}, Status{On: true, Case: CaseRefused, Count: 1, Copy: true}},
		"9 on":                      {[]func(mac){on, pass}, Status{On: true, Case: CaseOn}},
		"9 after row 3":             {[]func(mac){on, arrive, pass, account("two"), pass, on}, Status{On: true, Case: CaseOn, Copy: true}},
		"10 arrived":                {[]func(mac){on, arrive, pass}, Status{On: true, Case: CaseArrived, Copy: true}},
		"10 off and on again":       {[]func(mac){on, arrive, pass, off, on}, Status{On: true, Case: CaseArrived, Copy: true}},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			cloud := testutil.NewCloud()
			m := mac{CloudMac: cloud.Mac(), cloud: cloud, list: sshconn.OpenCatalog(dir)}
			m.engine = New(m, m.list, dir)
			for _, step := range c.steps {
				step(m)
			}
			got := m.engine.Status()
			if dated := !got.At.IsZero(); dated != (got.Case == CaseArrived || got.Case == CaseRemoved) {
				t.Errorf("the date is %v", got.At)
			}
			if got.On && !got.Ever || len(c.steps) == 0 && got.Ever {
				t.Errorf("ever on: %v", got.Ever)
			}
			got.At, got.Ever = time.Time{}, false
			if got != c.want {
				t.Errorf("%+v, want %+v", got, c.want)
			}
		})
	}
}

// Row 10's date is another Mac's record's, never that of an own one that comes back.
func TestLastArrival(t *testing.T) {
	w := newWorld(t, 2)
	arrived := func() time.Time { return loadState(w.engines[0].path).Arrived } // row 8 hides it from the status
	mine := saved(t, w.lists[0], "mine.example")
	w.pass(0)
	w.cloud.Deliver()
	w.pass(0)
	if at := arrived(); !at.IsZero() {
		t.Errorf("its own record arrived at %v", at)
	}
	w.cloud.Put("c."+strings.Repeat("b", 32), `{"format":1}`)
	w.cloud.Put("c."+strings.Repeat("c", 32), `{"format":2,"host":"newer.example"}`)
	w.cloud.Deliver()
	w.pass(0)
	if at := arrived(); !at.IsZero() {
		t.Errorf("a refused record arrived at %v", at)
	}
	w.pass(1) // it has mine now, and nothing to say
	w.cloud.Deliver()
	w.pass(0)
	if at := arrived(); !at.IsZero() {
		t.Errorf("an own record that was read elsewhere arrived at %v", at)
	}

	last := time.Time{}
	for name, change := range map[string]func(){
		"a new one":  func() { saved(t, w.lists[1], "theirs.example") },
		"a deletion": func() { w.must(w.lists[1].Delete(mine)) },
		"a deletion of one that was never here": func() {
			w.cloud.Put("c."+strings.Repeat("d", 32), `{"format":1,"deletedAt":"2026-01-01T00:00:00Z"}`)
		},
	} {
		change()
		w.pass(1)
		w.cloud.Deliver()
		before := time.Now()
		w.pass(0)
		if at := arrived(); at.Before(before.Truncate(time.Microsecond)) || at.After(time.Now()) || !at.After(last) {
			t.Errorf("%s: it arrived at %v, before that %v", name, at, last)
		} else {
			last = at
		}
		w.pass(0)
		if at := arrived(); !at.Equal(last) {
			t.Errorf("%s: the next pass made it %v", name, at)
		}
	}
}

// What another Mac puts into iCloud Keychain can arrive after its connection was deleted here, so the Mac that
// deleted it goes on looking.
func TestLater(t *testing.T) {
	const off, on = false, true
	// deletedWith is a Mac that has just deleted a connection which both had, with sync on or off again.
	deletedWith := func(t *testing.T, sync bool) (w *world, id string) {
		w = newWorld(t, 2)
		id = saved(t, w.lists[0], "box.example")
		w.settle()
		if !sync {
			w.must(w.engines[0].TurnOff())
		}
		w.must(w.engines[0].DeletedHere(id, func() error { return w.lists[0].Delete(id) }))
		return w, id
	}
	deleted := func(t *testing.T) (w *world, id string) {
		w, id = deletedWith(t, off)
		w.pass(0)
		if got := w.rings[0].removed; len(got) != 0 {
			t.Errorf("sync is off, and it removed %v", got)
		}
		return w, id
	}
	// is compares how often the Mac has looked for the connection in all.
	is := func(t *testing.T, w *world, when, id string, looks int) {
		t.Helper()
		if got := w.rings[0].removed; !slices.Equal(got, slices.Repeat([]string{id}, looks)) {
			t.Errorf("%s: looked for %v, want %d times for %.4s", when, got, looks, id)
		}
		if got := w.rings[1].removed; len(got) != 0 {
			t.Errorf("%s: the other Mac removed %v", when, got)
		}
	}
	// older moves the time at which iCloud got the deletion.
	older := func(w *world, id string, by time.Duration) {
		s := loadState(w.engines[0].path)
		note := s.Later[id]
		note.Sent = note.Sent.Add(-by)
		s.Later[id] = note
		w.must(s.save(w.engines[0].path))
	}
	const days = 24 * time.Hour

	t.Run("sync on", func(t *testing.T) {
		w, id := deletedWith(t, on)
		is(t, w, "before iCloud has the deletion", id, 0)
		w.pass(0)
		is(t, w, "in the pass that sends it", id, 1)
		w.settle()
		w.pass(0)
		is(t, w, "within the hour", id, 1)
		e := w.engines[0]
		e.looked[id] = e.looked[id].Add(-59 * time.Minute)
		w.pass(0)
		is(t, w, "just within the hour", id, 1)
		e.looked[id] = e.looked[id].Add(-time.Minute)
		w.pass(0)
		w.pass(0)
		is(t, w, "after an hour", id, 2)
		w.restart(0)
		w.pass(0)
		w.pass(0)
		is(t, w, "the next launch", id, 3)
	})
	t.Run("30 days", func(t *testing.T) {
		w, id := deletedWith(t, on)
		w.pass(0)
		older(w, id, 30*days-time.Hour)
		w.restart(0)
		w.pass(0)
		if s := loadState(w.engines[0].path); len(s.Later) != 1 {
			t.Error("the note went before 30 days")
		}
		older(w, id, time.Hour)
		w.restart(0)
		w.pass(0)
		is(t, w, "a last look", id, 3)
		if s := loadState(w.engines[0].path); len(s.Later) != 0 {
			t.Errorf("the note is still there: %v", s.Later)
		}
		w.restart(0)
		w.pass(0)
		is(t, w, "then never again", id, 3)
	})
	t.Run("sync off for months", func(t *testing.T) {
		w, id := deleted(t)
		w.restart(0)
		w.must(w.engines[0].TurnOn())
		w.settle()
		is(t, w, "on again", id, 1)
		if note := loadState(w.engines[0].path).Later[id]; time.Since(note.Sent) > time.Minute {
			t.Errorf("the days count from %v, want from now on, not from the deletion", note.Sent)
		}
		older(w, id, 29*days)
		w.restart(0)
		w.pass(0)
		is(t, w, "29 days after iCloud got it", id, 2)
	})
	t.Run("no pass between the note and the deletion", func(t *testing.T) {
		w := newWorld(t, 1)
		id := saved(t, w.lists[0], "box.example")
		w.settle()
		w.must(w.engines[0].DeletedHere(id, func() error {
			if w.engines[0].mu.TryLock() { // a pass would find it alive, and forget the note
				w.engines[0].mu.Unlock()
				t.Error("a pass could run now")
			}
			if s := loadState(w.engines[0].path); len(s.Later) != 1 {
				t.Error("the deletion comes before its note")
			}
			return w.lists[0].Delete(id)
		}))
		w.pass(0)
		is(t, &world{rings: []*ring{w.rings[0], newRing(t)}}, "then", id, 1)
	})
	t.Run("a refusal", func(t *testing.T) {
		w, id := deleted(t)
		w.must(w.engines[0].TurnOn())
		remove, asked := w.engines[0].removeSynced, 0
		w.engines[0].removeSynced = func(string) error { asked++; return errors.New("locked") }
		if o := w.engines[0].Pass(); o.Err == nil {
			t.Error("nobody hears of it")
		}
		w.pass(0)
		if asked != 1 {
			t.Errorf("a Keychain that doesn't answer holds up %d passes, want one an hour", asked)
		}
		w.restart(0)
		w.engines[0].removeSynced = remove
		w.pass(0)
		is(t, w, "the next launch", id, 1)
	})
	t.Run("a refusal, and several", func(t *testing.T) {
		w := newWorld(t, 1)
		for _, host := range []string{"one.example", "two.example", "three.example"} {
			id := saved(t, w.lists[0], host)
			w.must(w.engines[0].DeletedHere(id, func() error { return w.lists[0].Delete(id) }))
		}
		asked := 0
		w.engines[0].removeSynced = func(string) error { asked++; return errors.New("locked") }
		for range 3 {
			w.engines[0].Pass()
		}
		if asked != 1 {
			t.Errorf("it waited for the Keychain %d times, want once an hour for all of them", asked)
		}
	})
	t.Run("not sent", func(t *testing.T) {
		w, id := deleted(t)
		w.must(w.engines[0].TurnOn())
		w.engines[0].store = failing{w.macs[0]}
		if o := w.engines[0].Pass(); o.Err == nil {
			t.Error("nobody hears of it")
		}
		is(t, w, "iCloud took nothing", id, 0)
		w.engines[0].store = w.macs[0]
		w.pass(0)
		is(t, w, "then", id, 1)
	})
	t.Run("no iCloud identity", func(t *testing.T) {
		w := newWorld(t, 2)
		id := saved(t, w.lists[0], "box.example")
		w.settle()
		w.macs[0].SignIn(nil)
		w.must(w.engines[0].DeletedHere(id, func() error { return w.lists[0].Delete(id) }))
		w.pass(0)
		is(t, w, "signed out", id, 0)
		w.macs[0].SignIn([]byte("account"))
		w.pass(0)
		is(t, w, "signed in again", id, 1)
	})
	t.Run("another account", func(t *testing.T) {
		w, id := deleted(t)
		w.macs[0].SignIn([]byte("another"))
		w.must(w.engines[0].TurnOn())
		w.pass(0)
		is(t, w, "the other account", id, 0)
		w.must(w.engines[0].TurnOff())
		w.macs[0].SignIn([]byte("account"))
		w.must(w.engines[0].TurnOn())
		w.pass(0)
		is(t, w, "the first one again", id, 1)
	})
	t.Run("sync on, and already another account", func(t *testing.T) {
		w := newWorld(t, 2)
		id := saved(t, w.lists[0], "box.example")
		w.settle()
		w.macs[0].SignIn([]byte("another"))
		w.must(w.engines[0].DeletedHere(id, func() error { return w.lists[0].Delete(id) }))
		w.pass(0) // sync goes off
		w.must(w.engines[0].TurnOn())
		w.pass(0)
		is(t, w, "the other account never had it", id, 0)
		w.must(w.engines[0].TurnOff())
		w.macs[0].SignIn([]byte("account"))
		w.must(w.engines[0].TurnOn())
		w.pass(0)
		is(t, w, "the one it was shared with", id, 1)
	})
	t.Run("the delete failed, and another Mac's comes", func(t *testing.T) {
		for _, sync := range []bool{off, on} {
			w := newWorld(t, 2)
			id := saved(t, w.lists[0], "box.example")
			w.settle()
			if !sync {
				w.must(w.engines[0].TurnOff())
			}
			refused := errors.New("the Keychain refuses")
			if err := w.engines[0].DeletedHere(id, func() error { return refused }); !errors.Is(err, refused) {
				t.Errorf("it said %v", err)
			}
			w.must(w.lists[1].Delete(id))
			w.pass(1)
			w.cloud.Deliver()
			w.must(w.engines[0].TurnOn())
			w.settle()
			if len(hosts(t, w.lists[0])) != 0 {
				t.Fatal("the deletion didn't arrive")
			}
			is(t, w, "it wasn't deleted here", id, 0)
		}
	})
	t.Run("sync was never on", func(t *testing.T) {
		w := newWorld(t, 1)
		id := saved(t, w.lists[0], "box.example")
		never := New(w.macs[0], w.lists[0], t.TempDir())
		w.must(never.DeletedHere(id, func() error { return w.lists[0].Delete(id) }))
		if s := loadState(never.path); len(s.Later) != 0 || len(hosts(t, w.lists[0])) != 0 {
			t.Errorf("noted %v, the list is %v", s.Later, hosts(t, w.lists[0]))
		}
	})
}
