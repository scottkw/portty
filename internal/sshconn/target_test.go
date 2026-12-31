package sshconn

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/scottkw/portty/internal/keychain"
	"github.com/scottkw/portty/internal/testutil"
)

// The daemon and the supervisor read a saved connection through one function.
func TestSavedTarget(t *testing.T) {
	dir := t.TempDir()
	key := filepath.Join(dir, "id")
	if err := os.WriteFile(key, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	save := func(c Connection) string {
		t.Helper()
		id, err := OpenCatalog(dir).Save(c, nil)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	write := func(content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, catalogFile), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	refused := func(name, id string, want error) {
		t.Helper()
		if got, _, err := SavedTarget(dir, id); !errors.Is(err, want) || got != (Target{}) {
			t.Errorf("%s: %+v, %v; want %v", name, got, err, want)
		}
	}

	refused("no file yet", "nope", ErrNotFound)
	for name, c := range map[string]struct {
		conn Connection
		want Target
		as   string
	}{
		"plain":    {Connection{Host: "box", Auth: AuthAuto}, Target{Host: "box"}, "box"},
		"password": {Connection{Name: "Mine", Host: "h", User: "u", Port: "2222", Auth: AuthPassword}, Target{Host: "h", User: "u", Port: 2222, PasswordOnly: true}, "Mine"},
		"key":      {Connection{Host: "h", User: "u", Auth: AuthKey, KeyFile: key}, Target{Host: "h", User: "u", KeyFile: key}, "u@h"},
	} {
		c.want.ConnectionID = save(c.conn)
		if got, as, err := SavedTarget(dir, c.want.ConnectionID); err != nil || got != c.want || as != c.as {
			t.Errorf("%s: %+v, %q, %v; want %+v, %q", name, got, as, err, c.want, c.as)
		}
	}

	gone := save(Connection{Host: "box", Auth: AuthAuto})
	if err := OpenCatalog(dir).Delete(gone); err != nil {
		t.Fatal(err)
	}
	refused("deleted", gone, ErrNotFound)

	noKey := save(Connection{Host: "h", Auth: AuthKey, KeyFile: filepath.Join(dir, "missing")})
	var missing KeyMissingError
	if _, _, err := SavedTarget(dir, noKey); !errors.As(err, &missing) || missing.KeyFile != filepath.Join(dir, "missing") {
		t.Errorf("key missing: %v (%q)", err, missing.KeyFile)
	}

	write(`{"schemaVersion":1,"connections":{"bad":{"host":"-oProxyCommand=x"}}}`)
	refused("invalid", "bad", ErrInvalidRecord)
	write(`{`)
	refused("unreadable", "bad", ErrCatalogUnreadable)
}

// Phase 32 (SYNC-03): a key that came through iCloud Keychain stands in for the file, where it fits.
func TestSavedTarget_SyncedKey(t *testing.T) {
	testutil.ScratchSSH(t, "")
	shared := t.TempDir()
	t.Setenv("PORTTY_TEST_SYNCED_DIR", shared)
	dir := t.TempDir()
	c := Connection{ID: connID, Host: "h", User: "u", Auth: AuthKey, KeyFile: "~/.ssh/nowhere"}
	if _, err := OpenCatalog(dir).Save(c, nil); err != nil {
		t.Fatal(err)
	}
	check := func(step string, fits bool) {
		t.Helper()
		var missing KeyMissingError
		target, _, err := SavedTarget(dir, connID)
		if fits && (err != nil || target.KeyFile != filepath.Join(os.Getenv("HOME"), ".ssh", "nowhere")) || !fits && !errors.As(err, &missing) {
			t.Errorf("%s: %+v, %v; want it to connect: %v", step, target, err, fits)
		}
	}
	check("nothing saved", false)
	for note, fits := range map[string]bool{
		"u@h\n~/.ssh/nowhere\nW": true, "u@h via hop\n~/.ssh/nowhere\nW\npassphrase": true,
		"u@other\n~/.ssh/nowhere\nW": false, "u@h\n~/.ssh/another\nW": false, "u@h:22\n~/.ssh/nowhere\nW": false,
	} {
		if err := keychain.WriteSynced(account(connID, SecretKey), note, []byte("never read")); err != nil {
			t.Fatal(err)
		}
		check(note, fits)
	}
	if err := keychain.WriteSynced(account(connID, SecretKey), "u@h\n~/.ssh/nowhere\nW", []byte("never read")); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(shared, "keychain-locked")
	if err := os.WriteFile(marker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	check("locked", false)
	if err := os.Remove(marker); err != nil {
		t.Fatal(err)
	}
	check("unlocked", true)
	t.Setenv("PORTTY_TEST_SYNCED_DIR", "")
	check("no access", false)
}

// Phase 29 (SSHT-07): a reconnect reads the connection as it is saved now. The
// lines are the UI contract, so the tests spell them out.
const (
	wantDeleted    = "Portty: this connection was deleted, so this tab can't reconnect."
	wantAliasGone  = "Portty: box is no longer in ~/.ssh/config, so this tab can't reconnect."
	wantUnreadable = "Portty: couldn't read your saved connections. Press Return to try again."
	wantInvalid    = "Portty: the saved connection isn't valid. Fix it on the Mac running this tab, then press Return to try again."
	wantNoKey      = "Portty: the key file for this connection isn't on this Mac. Press Return to try again."
)

// reported makes the supervisors of this test write their link reports to a
// file, and returns a check that they are exactly want.
func reported(t *testing.T) func(want ...string) {
	t.Helper()
	file := filepath.Join(t.TempDir(), "reports")
	t.Setenv(reportFileEnv, file)
	return func(want ...string) {
		t.Helper()
		var got []string
		read := func() {
			b, _ := os.ReadFile(file)
			got = strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
		}
		testutil.WaitFor(t, 10*time.Second, func() bool { read(); return len(got) >= len(want) }, "not %d reports", len(want))
		if !slices.Equal(got, want) {
			t.Errorf("reports %q, want %q", got, want)
		}
	}
}

// savedTab is a lost tab of a saved connection.
type savedTab struct {
	*tab
	srv     *testutil.SSHD
	key     string // the key file that signs in
	dir     string // the scratch ssh folder
	catalog *Catalog
	record  Connection
}

func lostSaved(t *testing.T, auth string) savedTab {
	t.Helper()
	t.Setenv("HOME", t.TempDir()) // this test's own saved connections
	dir := testutil.ScratchSSH(t, "")
	key := filepath.Join(dir, "cfg")
	srv := testutil.StartSSHD(t, testutil.SSHDOptions{
		Greeting:       "ready\r\n",
		AuthorizedKeys: []ssh.PublicKey{testutil.NewSSHKeyFile(t, key)},
	})
	for name, text := range map[string]string{
		"config":      "Host *\n  IdentityFile " + key + "\n",
		"known_hosts": srv.KnownHostsLine(srv.HostKey),
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	base, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	s := savedTab{srv: srv, key: key, dir: dir, catalog: OpenCatalog(filepath.Join(base, "portty"))}
	s.record = Connection{Host: "127.0.0.1", User: "tester", Port: strconv.Itoa(srv.Port), Auth: auth}
	if auth == AuthKey {
		s.record.KeyFile = key
	}
	if s.record.ID, err = s.catalog.Save(s.record, nil); err != nil {
		t.Fatal(err)
	}
	target, _, err := SavedTarget(filepath.Join(base, "portty"), s.record.ID)
	if err != nil {
		t.Fatal(err)
	}
	s.tab = start(t, target)
	s.expect("ready")
	s.send("drop\r")
	s.expect(wantLost)
	return s
}

// rewrite changes the saved connections file by hand and returns the way back.
func (s savedTab) rewrite(edit func([]byte) []byte) (restore func()) {
	s.t.Helper()
	before, err := os.ReadFile(s.catalog.Path())
	if err != nil {
		s.t.Fatal(err)
	}
	write := func(b []byte) {
		s.t.Helper()
		if err := os.WriteFile(s.catalog.Path(), b, 0o600); err != nil {
			s.t.Fatal(err)
		}
	}
	write(edit(before))
	return func() { write(before) }
}

// ignoresBoth checks that neither Return nor a viewer's press does anything,
// and that ending the session still works.
func (s *tab) ignoresBoth(srv *testutil.SSHD) {
	s.t.Helper()
	before := s.output()
	s.send("\r")
	_ = syscall.Kill(s.sess.Pid(), syscall.SIGUSR1)
	s.stillRunning()
	if got := s.output(); got != before || srv.Accepted() != 1 {
		s.t.Errorf("a gone tab answered: %q, %d connections", got[len(before):], srv.Accepted())
	}
	_ = syscall.Kill(-s.sess.Pid(), syscall.SIGHUP)
	s.ended(2 * time.Second)
}

func TestReconnect_Edited(t *testing.T) {
	isolate(t)
	reports := reported(t)
	s := lostSaved(t, AuthAuto)
	key, err := os.ReadFile(s.key)
	if err != nil || len(key) == 0 {
		t.Fatal(err)
	}
	pub, err := ssh.ParsePrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	other := testutil.StartSSHD(t, testutil.SSHDOptions{Greeting: "other ready\r\n", AuthorizedKeys: []ssh.PublicKey{pub.PublicKey()}})
	// ssh looks a numeric host up as 127.0.0.1.
	known := s.srv.KnownHostsLine(s.srv.HostKey) + other.KnownHostsLine(other.HostKey)
	if err := os.WriteFile(filepath.Join(s.dir, "known_hosts"), []byte(known), 0o600); err != nil {
		t.Fatal(err)
	}
	s.record.Host, s.record.Port = "127.1", strconv.Itoa(other.Port)
	if _, err := s.catalog.Save(s.record, nil); err != nil {
		t.Fatal(err)
	}
	s.send("\r")
	s.expect(fmt.Sprintf("Connecting to tester@127.1 port %d…", other.Port))
	s.expect("other ready")
	// The server with connecting is what the session list then shows.
	reports("up", "lost", "connecting tester@127.1", "connecting tester@127.1", "up")
}

func TestReconnect_Deleted(t *testing.T) {
	isolate(t)
	reports := reported(t)
	s := lostSaved(t, AuthAuto)
	if err := s.catalog.Delete(s.record.ID); err != nil {
		t.Fatal(err)
	}
	s.send("\r")
	s.expect(wantDeleted)
	reports("up", "lost", "gone")
	s.ignoresBoth(s.srv)
}

// aliasHome gives the test a home whose ssh config, the one that is listed,
// holds text. ssh itself reads the scratch folder.
func aliasHome(t *testing.T, text string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := os.Mkdir(filepath.Join(home, ".ssh"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".ssh", "config"), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestReconnect_AliasGone(t *testing.T) {
	isolate(t)
	reports := reported(t)
	aliasHome(t, "Host other\n")
	srv, _, s := lostTab(t)
	s.send("\r")
	s.expect(wantAliasGone)
	reports("up", "lost", "gone")
	s.ignoresBoth(srv)
}

// A name that may be in a file that couldn't be read is not called gone.
func TestReconnect_AliasListIncomplete(t *testing.T) {
	isolate(t)
	aliasHome(t, "Include %d/more\nHost other\n")
	_, _, s := lostTab(t)
	s.send("\r")
	s.expectCount("ready", 2)
}

// refused presses Return on a lost tab that can't be started, checks the line
// and the state, repairs, and presses again.
func (s savedTab) refused(line string, reports func(...string), repair func()) {
	s.t.Helper()
	s.send("\r")
	s.expect(line)
	reports("up", "lost", "lost")
	s.stillRunning()
	if n := s.srv.Accepted(); n != 1 {
		s.t.Errorf("%d connections", n)
	}
	repair()
	s.send("\r")
	s.expectCount("ready", 2)
	reports("up", "lost", "lost", "connecting tester@127.0.0.1", "connecting tester@127.0.0.1", "up")
}

func TestReconnect_Unreadable(t *testing.T) {
	isolate(t)
	reports := reported(t)
	s := lostSaved(t, AuthAuto)
	restore := s.rewrite(func([]byte) []byte { return []byte("{") })
	s.refused(wantUnreadable, reports, restore)
}

func TestReconnect_Invalid(t *testing.T) {
	isolate(t)
	reports := reported(t)
	s := lostSaved(t, AuthAuto)
	restore := s.rewrite(func(b []byte) []byte { return bytes.Replace(b, []byte(`"127.0.0.1"`), []byte(`"bad host"`), 1) })
	s.refused(wantInvalid, reports, restore)
}

func TestReconnect_KeyMissing(t *testing.T) {
	isolate(t)
	reports := reported(t)
	s := lostSaved(t, AuthKey)
	away := s.key + ".away"
	if err := os.Rename(s.key, away); err != nil {
		t.Fatal(err)
	}
	s.refused(wantNoKey, reports, func() {
		if err := os.Rename(away, s.key); err != nil {
			t.Fatal(err)
		}
	})
}

// Browsers and iPhones see these lines: of Portty's own, only the one about the
// ssh config names a file.
func TestReconnect_NoPathInLines(t *testing.T) {
	tmp := isolate(t)
	s := lostSaved(t, AuthKey)
	// The next attempt can't make its folder: the error names a path.
	if err := os.Chmod(tmp, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(tmp, 0o700) })
	s.send("\r")
	s.expect(wantRetry)
	if err := os.Chmod(tmp, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(s.key); err != nil {
		t.Fatal(err)
	}
	s.send("\r")
	s.expect(wantNoKey)
	if err := s.catalog.Delete(s.record.ID); err != nil {
		t.Fatal(err)
	}
	s.send("\r")
	s.expect(wantDeleted)
	for _, line := range strings.Split(s.output(), "\n") {
		if i := strings.Index(line, "Portty: "); i >= 0 && strings.Contains(line[i:], "/") {
			t.Errorf("a path in %q", line)
		}
	}
	for _, line := range []string{wantDeleted, wantAliasGone, wantUnreadable, wantInvalid, wantNoKey, wantLost, wantRetry, wantStart} {
		if strings.Contains(strings.Replace(line, "~/.ssh/config", "", 1), "/") {
			t.Errorf("a path in %q", line)
		}
	}
}

// Phase 30 (SFTP-12): the app asks the same way. ErrNotFound is what ends a tab
// for good; everything else can be repaired.
func TestAgain(t *testing.T) {
	dir, home := t.TempDir(), t.TempDir()
	c := OpenCatalog(dir)
	record := Connection{Host: "h", User: "u", Port: "2222", Auth: AuthAuto}
	id, err := c.Save(record, nil)
	if err != nil {
		t.Fatal(err)
	}
	old := Target{Host: "old", ConnectionID: id}
	if got, err := Again(old, dir, home); err != nil || got.Server() != "u@h" || got.Port != 2222 || got.ConnectionID != id {
		t.Errorf("edited: %+v, %v", got, err)
	}
	if err := c.Delete(id); err != nil {
		t.Fatal(err)
	}
	if _, err := Again(old, dir, home); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleted: %v", err)
	}

	alias := Target{Host: "box"}
	if got, err := Again(alias, dir, home); err != nil || got != alias {
		t.Errorf("without a config: %+v, %v", got, err)
	}
	if err := os.Mkdir(filepath.Join(home, ".ssh"), 0o700); err != nil {
		t.Fatal(err)
	}
	for text, gone := range map[string]bool{"Host box\n": false, "Host other\n": true, "Include %d/x\nHost other\n": false} {
		if err := os.WriteFile(filepath.Join(home, ".ssh", "config"), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Again(alias, dir, home); errors.Is(err, ErrNotFound) != gone || (err != nil) != gone {
			t.Errorf("config %q: %v", text, err)
		}
	}
	if err := os.WriteFile(c.Path(), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Again(old, dir, home); err == nil || errors.Is(err, ErrNotFound) {
		t.Errorf("unreadable: %v", err)
	}
}
