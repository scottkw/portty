package cloudsync

// Phase 32 (SYNC-05): no iCloud identity, another account, the same one again. What macOS really
// answers then is M-290's. iCloud is testutil.Cloud, in memory.

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/scottkw/portty/internal/sshconn"
	"github.com/scottkw/portty/internal/testutil"
)

const foreignRecord = `{"format":1,"host":"foreign.example"}`

// oneMac is a Mac with an own connection, whose iCloud holds nothing.
type oneMac struct {
	*testutil.CloudMac
	t      *testing.T
	cloud  *testutil.Cloud
	engine *Engine
	list   *sshconn.Catalog
	mine   string
}

func newMac(t *testing.T) *oneMac {
	t.Helper()
	cloud, dir := testutil.NewCloud(), t.TempDir()
	m := &oneMac{CloudMac: cloud.Mac(), t: t, cloud: cloud, list: sshconn.OpenCatalog(dir)}
	m.restart()
	m.mine = saved(t, m.list, "mine.example")
	return m
}

// restart is a new launch of Portty.
func (m *oneMac) restart() {
	m.engine = New(m, m.list, filepath.Dir(m.list.Path()))
	m.Start(m.engine.Notice)
}

func (m *oneMac) turnOn() {
	m.t.Helper()
	if err := m.engine.TurnOn(); err != nil {
		m.t.Fatal(err)
	}
}

// pass is one as the app does it.
func (m *oneMac) pass() Outcome {
	m.t.Helper()
	if _, err := m.engine.FirstAccount(); err != nil {
		m.t.Fatal(err)
	}
	o := m.engine.Pass()
	if o.Err != nil {
		m.t.Fatal(o.Err)
	}
	m.cloud.Deliver()
	return o
}

func (m *oneMac) text() string {
	m.t.Helper()
	b, err := os.ReadFile(m.list.Path())
	if err != nil {
		m.t.Fatal(err)
	}
	return string(b)
}

func TestAccount_NoIdentity(t *testing.T) {
	m := newMac(t)
	edited, gone := saved(t, m.list, "before.example"), saved(t, m.list, "gone.example")
	m.turnOn()
	m.pass()
	_, _, writes := m.Calls()

	m.SignIn(nil, NoticeAccount, NoticeIdentity)
	m.cloud.Put("c."+strings.Repeat("a", 32), foreignRecord)
	m.cloud.Deliver()
	for _, change := range []func() error{
		func() error { return nil },
		func() error { m.restart(); return nil },
		func() error { m.Notify(0); return nil },
		func() error {
			_, err := m.list.Save(sshconn.Connection{ID: edited, Host: "after.example", Auth: sshconn.AuthAuto}, nil)
			return err
		},
		func() error { m.Notify(NoticeAccount); return nil },
		func() error { return m.list.Delete(gone) },
		m.engine.TurnOff,
		func() error { m.turnOn(); return nil },
	} {
		if err := change(); err != nil {
			t.Fatal(err)
		}
		if o := m.engine.Pass(); !reflect.DeepEqual(o, Outcome{}) {
			t.Errorf("a pass did %+v", o)
		}
	}
	if _, _, n := m.Calls(); n != writes {
		t.Errorf("%d writes without an identity", n-writes)
	}
	if got := hosts(t, m.list); !reflect.DeepEqual(got, map[string]string{m.mine: "mine.example", edited: "after.example"}) {
		t.Errorf("the list is %v", got)
	}

	// The same one is back, and what was changed meanwhile goes there.
	m.SignIn([]byte("account"), NoticeIdentity)
	m.pass()
	server := m.cloud.Server()
	if s, _ := server["c."+edited].(string); !strings.Contains(s, "after.example") {
		t.Errorf("the edit is %q in iCloud", s)
	}
	if s, _ := server["c."+gone].(string); !strings.Contains(s, "deletedAt") {
		t.Errorf("the deletion is %q in iCloud", s)
	}
}

func TestAccount_FirstAfterTurnOn(t *testing.T) {
	m := newMac(t)
	m.Token = nil
	m.turnOn()
	nothing := func() {
		t.Helper()
		m.pass()
		if _, _, writes := m.Calls(); writes != 0 {
			t.Errorf("%d writes", writes)
		}
		if s := m.engine.Status(); s.Case != CaseNoAccount || !s.NoAccount {
			t.Errorf("the status is %+v", s)
		}
	}
	nothing()
	m.restart()
	nothing()

	// It appears, with macOS's words for that in any order around the pass.
	m.SignIn([]byte("first"), NoticeAccount, NoticeIdentity)
	if o := m.engine.Pass(); !reflect.DeepEqual(o, Outcome{}) {
		t.Errorf("a pass took the account by itself, without a wait: %+v", o)
	}
	for _, want := range []bool{true, false} {
		if taken, err := m.engine.FirstAccount(); taken != want || err != nil {
			t.Errorf("it was taken: %v, %v; want %v", taken, err, want)
		}
	}
	m.pass()
	m.Notify(NoticeAccount)
	m.pass()
	if !m.engine.On() || m.cloud.Server()["c."+m.mine] == nil {
		t.Errorf("on %v, iCloud holds %v", m.engine.On(), m.cloud.Server())
	}
	if s := m.engine.Status(); s.Case != CaseOn || s.NoAccount {
		t.Errorf("the status is %+v", s)
	}

	// From now on it is an account like any other.
	m.restart()
	m.SignIn([]byte("second"))
	m.pass()
	if s := m.engine.Status(); s.Case != CaseAccount || s.On || s.Banner != OffAccount {
		t.Errorf("with a second account: %+v", s)
	}
}

// Another account: nothing of it comes here, nothing goes there, and sync is off.
func TestAccount_Changed(t *testing.T) {
	foreign := "c." + strings.Repeat("a", 32)
	for name, change := range map[string]func(m *oneMac){
		"before a pass":       func(m *oneMac) { m.SignIn([]byte("two")) },
		"with the notices":    func(m *oneMac) { m.SignIn([]byte("two"), NoticeAccount, NoticeIdentity) },
		"by the notice alone": func(m *oneMac) { m.Notify(NoticeAccount) },
		"while it reads":      func(m *oneMac) { m.OnRead = func() { m.SignIn([]byte("two")) } },
		"the notice while it reads": func(m *oneMac) {
			m.OnRead = func() { m.Notify(NoticeAccount) }
		},
		"after some time without one": func(m *oneMac) {
			m.SignIn(nil, NoticeAccount, NoticeIdentity)
			m.pass()
			m.SignIn([]byte("two"), NoticeAccount, NoticeIdentity)
		},
	} {
		t.Run(name, func(t *testing.T) {
			m := newMac(t)
			m.turnOn()
			m.pass()
			saved(t, m.list, "later.example")
			m.cloud.Put(foreign, foreignRecord)
			m.Download()
			before := m.text()
			_, _, writes := m.Calls()

			change(m)
			for range 2 {
				m.pass()
			}
			if after := m.text(); after != before {
				t.Errorf("the list is now %s", after)
			}
			if _, _, n := m.Calls(); n != writes {
				t.Error("it wrote to the new account")
			}
			m.OnRead = nil
			for range 2 {
				if s := m.engine.Status(); s.On || s.Case != CaseAccount || s.Banner != OffAccount {
					t.Errorf("the status is %+v", s)
				}
				m.restart()
			}
			if err := m.engine.DismissNotice(); err != nil {
				t.Fatal(err)
			}
			m.restart()
			if s := m.engine.Status(); s.Banner != "" || s.Case != CaseAccount {
				t.Errorf("after the user has seen it: %+v", s)
			}

			// The user turns it on for this account.
			m.turnOn()
			m.pass()
			if n := len(hosts(t, m.list)); n != 3 || m.engine.Status().Case != CaseArrived {
				t.Errorf("turned on again: %d connections, %+v", n, m.engine.Status())
			}
		})
	}
}

// If it can't be stored that sync is off, the next pass has to find out again.
func TestAccount_ChangedCantStore(t *testing.T) {
	m := newMac(t)
	m.turnOn()
	m.pass()
	m.cloud.Put("c."+strings.Repeat("a", 32), foreignRecord)
	m.Download()
	m.Notify(NoticeAccount)
	dir := filepath.Dir(m.list.Path())
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	o := m.engine.Pass()
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if o.Err == nil || !m.engine.On() {
		t.Errorf("%+v, on %v", o, m.engine.On())
	}
	m.pass()
	if got := hosts(t, m.list); len(got) != 1 || m.engine.On() {
		t.Errorf("the list is %v, on %v", got, m.engine.On())
	}
}

func TestAccount_SameAgain(t *testing.T) {
	for name, signIn := range map[string]func(m *oneMac){
		"without notices": func(m *oneMac) {
			m.SignIn(nil)
			m.pass()
			m.SignIn([]byte("account"))
		},
		"with all of them": func(m *oneMac) {
			m.SignIn(nil, NoticeAccount, NoticeIdentity)
			m.pass()
			m.SignIn([]byte("account"), NoticeAccount, NoticeIdentity)
		},
		"the storage's after the pass": func(m *oneMac) {
			m.SignIn(nil, NoticeAccount)
			m.pass()
			m.SignIn([]byte("account"), NoticeIdentity)
			m.pass()
			m.Notify(NoticeAccount)
		},
		"gone while it reads": func(m *oneMac) {
			m.OnRead = func() { m.SignIn(nil, NoticeAccount) }
			m.pass()
			m.OnRead = nil
			m.SignIn([]byte("account"), NoticeAccount)
		},
		"over a restart": func(m *oneMac) {
			m.SignIn(nil, NoticeAccount)
			m.restart()
			m.pass()
			m.restart()
			m.SignIn([]byte("account"))
		},
	} {
		t.Run(name, func(t *testing.T) {
			m := newMac(t)
			m.turnOn()
			m.pass()
			signIn(m)
			later := saved(t, m.list, "later.example")
			m.pass()
			if s := m.engine.Status(); !s.On || s.Banner != "" || s.Case != CaseOn {
				t.Errorf("the status is %+v", s)
			}
			if m.cloud.Server()["c."+later] == nil {
				t.Error("what was saved then isn't in iCloud")
			}
		})
	}
}

// With sync off iCloud is asked one question, and only when it is known whose answer it is.
func TestCopySeen(t *testing.T) {
	m := newMac(t)
	seen := func(want bool, when string) {
		t.Helper()
		m.pass()
		if got := m.engine.Status().Copy; got != want {
			t.Errorf("%s: a copy is seen: %v", when, got)
		}
	}
	seen(false, "nothing there")
	m.cloud.Put("on."+strings.Repeat("a", 32), "1")
	m.cloud.Put("rm."+strings.Repeat("a", 32), "{}")
	seen(false, "no connection there")
	m.cloud.Put("c."+strings.Repeat("a", 32), foreignRecord)
	m.cloud.Deliver()
	seen(true, "sync was never on")
	m.SignIn(nil)
	seen(true, "no account to compare with")
	if _, reads, writes := m.Calls(); reads != 0 || writes != 0 {
		t.Errorf("with sync off %d reads and %d writes", reads, writes)
	}

	m.SignIn([]byte("account"))
	m.turnOn()
	seen(true, "sync is on")
	if err := m.engine.TurnOff(); err != nil {
		t.Fatal(err)
	}
	seen(true, "turned off")
	_, reads, writes := m.Calls()
	m.SignIn([]byte("two"))
	seen(false, "another account than the remembered one")
	m.SignIn(nil)
	seen(false, "none, and one is remembered")
	m.SignIn([]byte("account"))
	seen(true, "the remembered one again")
	if _, r, w := m.Calls(); r != reads || w != writes {
		t.Errorf("turned off: %d more reads, %d more writes", r-reads, w-writes)
	}
}
