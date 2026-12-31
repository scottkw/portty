package daemon

// Phase 32 (SYNC-03, SYNC-05): the switches of the saved sign-ins. Two Macs are two daemons, each with a
// home folder, a stand-in Keychain and saved connections of its own; they share the folder that stands in
// for iCloud Keychain. The server and ssh are real.

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/scottkw/portty/internal/keychain"
	"github.com/scottkw/portty/internal/sshconn"
	"github.com/scottkw/portty/internal/testutil"
)

// syncMac is one of the user's Macs.
type syncMac struct {
	*askScene
	home string
}

// firstMac is a Mac with a saved connection to a new server, and an empty iCloud Keychain.
func firstMac(t *testing.T, o testutil.SSHDOptions) *syncMac {
	t.Helper()
	t.Setenv("PORTTY_TEST_SYNCED_DIR", t.TempDir())
	return &syncMac{newAskScene(t, o), os.Getenv("HOME")}
}

// otherMac is another Mac with the same connection. Tabs opened from now on are on it.
func (m *syncMac) otherMac() *syncMac {
	t := m.t
	t.Helper()
	conn := m.entry().Connection
	dir := testutil.ScratchSSH(t, "")
	writeScratch(t, dir, "known_hosts", m.srv.KnownHostsLine(m.srv.HostKey))
	api, direct, sock := testDaemon(t)
	o := &syncMac{&askScene{t: t, api: api, direct: direct, srv: m.srv, dir: dir, conn: m.conn}, os.Getenv("HOME")}
	saveConnection(t, conn)
	o.tap = newSocketTap(t, sock)
	o.client = NewDaemonClient(o.tap.path)
	t.Cleanup(o.tap.noSecrets)
	o.use()
	return o
}

// use makes m the Mac that the environment names.
func (m *syncMac) use() {
	m.t.Setenv("HOME", m.home)
	m.t.Setenv("PORTTY_TEST_SSH_DIR", m.dir)
	m.t.Setenv("PORTTY_TEST_DAEMON_SOCKET", m.tap.path)
}

func (m *syncMac) entry() sshconn.Entry {
	m.t.Helper()
	entries, _ := sshconn.OpenCatalog(daemonConfigDir()).List()
	i := slices.IndexFunc(entries, func(e sshconn.Entry) bool { return e.ID == m.conn })
	if i < 0 {
		m.t.Fatal("no such connection")
	}
	return entries[i]
}

// state is what the sheet shows of a kind.
func (m *syncMac) state(kind string) sshconn.KindState {
	m.t.Helper()
	all, err := sshconn.SyncState(m.entry().Connection)
	if err != nil {
		m.t.Fatal(err)
	}
	for _, k := range all {
		if k.Kind == kind {
			return k
		}
	}
	return sshconn.KindState{}
}

// turn asks the route, as the app does.
func (m *syncMac) turn(kind, action, seen, want string) SyncSignInResponse {
	m.t.Helper()
	got, err := m.client.SyncSignIn(SyncSignInRequest{ConnectionID: m.conn, Kind: kind, Action: action, Write: seen})
	if err != nil || got.Status != want {
		m.t.Fatalf("%s %s: %+v, %v; want %s", kind, action, got, err, want)
	}
	return got
}

// savePassword signs in with the typed password and saves it, as the user does.
func (m *syncMac) savePassword() { m.t.Helper(); m.saveNew(askSecret) }

// saveNew gives the server that password, and types and saves it here.
func (m *syncMac) saveNew(password string) {
	m.t.Helper()
	m.srv.SetPassword(password)
	id := m.open()
	waitOutput(m.t, m.direct, id, "password:")
	typeInto(m.t, m.api, id, password+"\r")
	waitOutput(m.t, m.direct, id, "ready")
	q := waitQuestion(m.t, m.client, id)
	if got := answer(m.t, m.client, id, q.ID, sshconn.ActionSave); got != sshconn.OutcomeSaved {
		m.t.Fatalf("saved: %s", got)
	}
	m.close(id)
}

func (m *syncMac) close(id string) {
	m.t.Helper()
	if err := m.direct.KillSession(id); err != nil {
		m.t.Fatal(err)
	}
}

// signsIn opens a tab that gets in with nothing typed.
func (m *syncMac) signsIn(line string) {
	m.t.Helper()
	id := m.open()
	waitOutput(m.t, m.direct, id, "ready")
	if text := sshHistory(m.t, m.direct, id); !strings.Contains(text, line) || strings.Contains(text, "password:") {
		m.t.Errorf("the tab: %q, want %q and no question", text, line)
	}
	m.close(id)
}

// asks opens a tab that asks for the password and has sent none.
func (m *syncMac) asks() {
	m.t.Helper()
	before := m.srv.AuthAttempts()
	id := m.open()
	waitOutput(m.t, m.direct, id, "password:")
	if text := sshHistory(m.t, m.direct, id); strings.Contains(text, usingLine) {
		m.t.Errorf("the tab used the saved one: %q", text)
	}
	if n := m.srv.AuthAttempts(); n != before {
		m.t.Errorf("%d sign-ins were tried", n-before)
	}
	m.close(id)
}

// inICloud is the password in iCloud Keychain.
func (m *syncMac) inICloud() string {
	m.t.Helper()
	data, err := keychain.ReadSynced(m.conn + ":password")
	var item struct{ Secret []byte }
	if err != nil || json.Unmarshal(data, &item) != nil {
		m.t.Fatalf("iCloud's item: %v", err)
	}
	return string(item.Secret)
}

// kept is every item of both Keychains, to see that nothing changed.
func (m *syncMac) kept() string {
	m.t.Helper()
	var all bytes.Buffer
	for _, dir := range []string{m.dir, os.Getenv("PORTTY_TEST_SYNCED_DIR")} {
		files, err := os.ReadDir(dir)
		if err != nil {
			m.t.Fatal(err)
		}
		for _, f := range files {
			if strings.HasPrefix(f.Name(), "keychain-item-") || strings.HasPrefix(f.Name(), "keychain-note-") {
				b, err := os.ReadFile(dir + "/" + f.Name())
				if err != nil {
					m.t.Fatal(err)
				}
				all.WriteString(f.Name() + "\n" + string(b) + "\n")
			}
		}
	}
	return all.String()
}

// SYNC-03, success criterion 2: picked on one Mac, it signs in on the other, by that Mac's background
// service and with nothing typed.
func TestSyncSignIn_OtherMacSignsIn(t *testing.T) {
	a := firstMac(t, testutil.SSHDOptions{})
	a.savePassword()
	if _, err := keychain.NoteSynced(a.conn + ":password"); !errors.Is(err, keychain.ErrNotFound) {
		t.Fatalf("saving put it into iCloud Keychain: %v", err)
	}
	if k := a.state("password"); k.State != sshconn.StateOff {
		t.Errorf("before: %+v", k)
	}

	b := a.otherMac()
	b.asks()
	a.use()
	a.turn("password", sshconn.SyncOn, "", sshconn.SyncOK)
	if k := a.state("password"); k.State != sshconn.StateOn || !k.Own || k.Differs {
		t.Errorf("on A: %+v", k)
	}
	b.use()
	if k := b.state("password"); k.State != sshconn.StateReceived || k.Own || k.Differs {
		t.Errorf("on B: %+v", k)
	}
	b.signsIn(usingLine)
	if storedSecret(t, b.conn) != "" {
		t.Error("B made itself an own copy")
	}
}

// SYNC-05: the Mac where it was saved doesn't need iCloud.
func TestSyncSignIn_OwnCopyStays(t *testing.T) {
	a := firstMac(t, testutil.SSHDOptions{})
	a.savePassword()
	a.turn("password", sshconn.SyncOn, "", sshconn.SyncOK)
	if got := storedSecret(t, a.conn); got != askSecret {
		t.Errorf("the own item holds %q", got)
	}
	note, err := keychain.Note(a.conn + ":password")
	want := "tester@127.0.0.1:" + strconv.Itoa(a.srv.Port) + "\n\n" + a.state("password").Write
	if err != nil || note != want || len(a.state("password").Write) < 20 {
		t.Errorf("the own note: %q, %v; want %q", note, err, want)
	}
	a.signsIn(usingLine)
	if err := keychain.DeleteSynced(a.conn + ":password"); err != nil { // as after signing out of iCloud
		t.Fatal(err)
	}
	if k := a.state("password"); k.State != sshconn.StateGone {
		t.Errorf("without iCloud's: %+v", k)
	}
	a.signsIn(usingLine)
	remove := marker(t, os.Getenv("PORTTY_TEST_SYNCED_DIR"), "keychain-locked")
	a.signsIn(usingLine)
	remove()
	t.Setenv("PORTTY_TEST_SYNCED_DIR", "") // a build that can't use iCloud Keychain
	a.signsIn(usingLine)
}

// T-32-31: it answers only where it was saved for. The item's own binding is changed here, so that
// no jump host has to run.
func TestSyncSignIn_BindingHolds(t *testing.T) {
	a := firstMac(t, testutil.SSHDOptions{})
	a.savePassword()
	a.turn("password", sshconn.SyncOn, "", sshconn.SyncOK)
	account := a.conn + ":password"
	item, err := keychain.ReadSynced(account)
	if err != nil {
		t.Fatal(err)
	}
	note, err := keychain.NoteSynced(account)
	if err != nil {
		t.Fatal(err)
	}
	b := a.otherMac()
	b.signsIn(usingLine)
	port := strconv.Itoa(a.srv.Port)
	for name, change := range map[string][2]string{
		"user": {`"user":"tester"`, `"user":"other"`},
		"host": {`"host":"127.0.0.1"`, `"host":"localhost"`},
		"port": {`"port":"` + port + `"`, `"port":"22"`},
		"jump": {`"port":"` + port + `"`, `"port":"` + port + `","jumps":["hop"]`},
	} {
		t.Run(name, func(t *testing.T) {
			other := bytes.Replace(item, []byte(change[0]), []byte(change[1]), 1)
			if bytes.Equal(other, item) {
				t.Fatalf("nothing to change in %s", name)
			}
			if err := keychain.WriteSynced(account, note, other); err != nil {
				t.Fatal(err)
			}
			b.asks()
		})
	}
	if err := keychain.WriteSynced(account, note, item); err != nil {
		t.Fatal(err)
	}
	// And the other way round: the connection has another user now.
	c := b.entry().Connection
	c.User = "other"
	saveConnection(t, c)
	b.asks()
	if k := b.state("password"); !k.Differs {
		t.Errorf("the sheet: %+v", k)
	}
}

func TestSyncSignIn_Refused(t *testing.T) {
	a := firstMac(t, testutil.SSHDOptions{})
	a.savePassword()
	before := a.kept()
	unchanged := func(step string) {
		t.Helper()
		if a.kept() != before {
			t.Errorf("%s changed the Keychain", step)
		}
	}
	synced := os.Getenv("PORTTY_TEST_SYNCED_DIR")
	for _, dir := range []string{a.dir, synced} {
		for name, want := range map[string]string{"keychain-locked": sshconn.SyncLocked, "keychain-unusable": sshconn.SyncFailed} {
			remove := marker(t, dir, name)
			a.turn("password", sshconn.SyncOn, "", want)
			remove()
			unchanged(name)
		}
	}
	t.Setenv("PORTTY_TEST_SYNCED_DIR", "")
	a.turn("password", sshconn.SyncOn, "", sshconn.SyncNoAccess)
	t.Setenv("PORTTY_TEST_SYNCED_DIR", synced)
	for _, kind := range []string{"key", "passphrase"} {
		a.turn(kind, sshconn.SyncOn, "", sshconn.SyncFailed)
	}
	unchanged("a kind that isn't saved")

	ok := SyncSignInRequest{ConnectionID: a.conn, Kind: "password", Action: sshconn.SyncOn}
	for name, edit := range map[string]func(*SyncSignInRequest){
		"ID with a path": func(r *SyncSignInRequest) { r.ConnectionID = "../" + r.ConnectionID[3:] },
		"ID in capitals": func(r *SyncSignInRequest) { r.ConnectionID = strings.Repeat("A", 32) },
		"short ID":       func(r *SyncSignInRequest) { r.ConnectionID = r.ConnectionID[1:] },
		"kind":           func(r *SyncSignInRequest) { r.Kind = "token" },
		"action":         func(r *SyncSignInRequest) { r.Action = "off" },
	} {
		req := ok
		edit(&req)
		if got, err := a.client.SyncSignIn(req); err == nil || !strings.Contains(err.Error(), "status 400") {
			t.Errorf("%s: %+v, %v; want 400", name, got, err)
		}
	}
	unchanged("a bad request")

	// A browser and another Mac reach the relay port and the share server, never this route.
	if err := a.api.BootstrapCapabilityState(); err != nil {
		t.Fatal(err)
	}
	a.api.SetShareSeamsForTest(healthyTailnet, loopbackShareServer, noWarm)
	u, token := linkParts(t, mustShare(t, a.direct, newShareSession(t, a.direct)).URL)
	body, err := json.Marshal(ok)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/ssh-signins", "/no-such-route"} {
		rec := httptest.NewRecorder()
		a.api.RelayHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body)))
		if rec.Code < 400 {
			t.Errorf("relay %s: %d", path, rec.Code)
		}
		resp, err := insecureNoRedirectClient().Post(u.Scheme+"://"+u.Host+path+"?cap="+token, "application/json", bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		if resp.StatusCode < 400 {
			t.Errorf("share server %s: %d", path, resp.StatusCode)
		}
	}
	unchanged("a request from elsewhere")
	a.turn("password", sshconn.SyncOn, "", sshconn.SyncOK) // and it does work
}

// The Mac that deleted a connection takes its items out of iCloud Keychain, also those that come later. So nothing
// goes there for a connection that another Mac deleted, also when it stays here; what is there can be let go.
func TestSyncSignIn_DeletedElsewhere(t *testing.T) {
	a := firstMac(t, testutil.SSHDOptions{})
	a.savePassword()
	b := a.otherMac()
	b.savePassword()
	a.use()
	a.turn("password", sshconn.SyncOn, "", sshconn.SyncOK)
	write := a.state("password").Write
	list := sshconn.OpenCatalog(daemonConfigDir())
	deletion := map[string][]byte{a.conn: []byte(`{"format":1,"updatedAt":"2030-01-01T00:00:00Z","deletedAt":"2030-01-01T00:00:00Z"}`)}
	if _, err := list.Merge(deletion, map[string]sshconn.OwnKey{a.conn: sshconn.KeySaved}); err != nil {
		t.Fatal(err)
	}
	for _, state := range []string{sshconn.Marked, sshconn.Kept} {
		if state == sshconn.Kept {
			if err := list.Keep(a.conn); err != nil {
				t.Fatal(err)
			}
			a.turn("password", sshconn.SyncOffHere, write, sshconn.SyncOK) // one that is on can always be turned off
		}
		if got := a.entry().State; got != state {
			t.Fatalf("the connection is %q, want %q", got, state)
		}
		before := a.kept()
		for _, action := range []string{sshconn.SyncOn, sshconn.SyncOnThisMac, sshconn.SyncOnICloud} {
			a.turn("password", action, write, sshconn.SyncChanged)
		}
		if a.kept() != before {
			t.Errorf("%s: the Keychain changed", state)
		}
	}
	if err := list.Delete(a.conn); err != nil {
		t.Fatal(err)
	}
	a.turn("password", sshconn.SyncOn, "", sshconn.SyncChanged)
	if note, err := keychain.NoteSynced(a.conn + ":password"); err != nil || !strings.Contains(note, write) {
		t.Errorf("iCloud's item: %q, %v; it isn't this Mac's to remove", note, err)
	}
}

// A write is believed only once it was read back.
func TestSyncSignIn_ReadBack(t *testing.T) {
	a := firstMac(t, testutil.SSHDOptions{})
	a.savePassword()
	before := a.kept()
	t.Cleanup(func() { keychain.OnTestChange = nil })
	for name, stored := range map[string]func([]byte) []byte{
		"not at all": func([]byte) []byte { return nil },
		"different":  func(b []byte) []byte { return append(bytes.Clone(b), ' ') },
	} {
		for _, side := range []bool{true, false} {
			done := false
			keychain.OnTestChange = func(synced bool, _ string, data []byte) ([]byte, error) {
				if done || synced != side || data == nil {
					return data, nil
				}
				done = true
				return stored(data), nil
			}
			a.turn("password", sshconn.SyncOn, "", sshconn.SyncFailed)
			if !done || a.kept() != before {
				t.Errorf("%s, iCloud's side %v: reached %v; the Keychains aren't as before", name, side, done)
			}
		}
	}
	keychain.OnTestChange = nil
	a.signsIn(usingLine)
	a.turn("password", sshconn.SyncOn, "", sshconn.SyncOK)
}

const (
	secondSecret = "an0ther-W4k"
	thirdSecret  = "th3-last-Z2m"
)

// Two different passwords never fight in silence: the user says which one stays.
func TestSyncSignIn_Differs(t *testing.T) {
	a := firstMac(t, testutil.SSHDOptions{})
	a.savePassword()
	b := a.otherMac()
	b.savePassword()
	a.use()
	a.turn("password", sshconn.SyncOn, "", sshconn.SyncOK)
	write := a.state("password").Write

	b.use()
	if k := b.state("password"); k.State != sshconn.StateOwn {
		t.Errorf("before: %+v", k)
	}
	b.turn("password", sshconn.SyncOn, "", sshconn.SyncOK) // the same password needs no question
	if k := b.state("password"); k.State != sshconn.StateOn || k.Write != write {
		t.Errorf("the same password: %+v, want on and iCloud's as it was", k)
	}

	differs := func() string {
		t.Helper()
		before := b.kept()
		got := b.turn("password", sshconn.SyncOn, "", sshconn.SyncDiffers)
		if k := b.state("password"); b.kept() != before || got.Write == "" || got.Write != k.Write || k.State != sshconn.StateOwn {
			t.Errorf("the question changed something, or is about another write: %+v, %+v", got, k)
		}
		return got.Write
	}
	b.saveNew(secondSecret)
	b.turn("password", sshconn.SyncOnICloud, differs(), sshconn.SyncOK)
	if k := b.state("password"); storedSecret(t, b.conn) != askSecret || b.inICloud() != askSecret || k.State != sshconn.StateOn || k.Write != write {
		t.Errorf("Use iCloud's: %+v", k)
	}
	b.saveNew(secondSecret)
	b.turn("password", sshconn.SyncOnThisMac, differs(), sshconn.SyncOK)
	if k := b.state("password"); storedSecret(t, b.conn) != secondSecret || b.inICloud() != secondSecret || k.State != sshconn.StateOn || k.Write == write {
		t.Errorf("Use This Mac's: %+v", k)
	}
	a.use()
	if storedSecret(t, a.conn) != askSecret {
		t.Error("the other Mac's own copy changed")
	}
}

// T-32-36: the answer is about the item that the question was about, or nothing happens.
func TestSyncSignIn_ChangedMeanwhile(t *testing.T) {
	a := firstMac(t, testutil.SSHDOptions{})
	a.savePassword()
	a.turn("password", sshconn.SyncOn, "", sshconn.SyncOK)
	b := a.otherMac()
	b.saveNew(secondSecret)
	asked := b.turn("password", sshconn.SyncOn, "", sshconn.SyncDiffers).Write

	a.use()
	a.saveNew(thirdSecret)
	a.turn("password", sshconn.SyncOnThisMac, a.turn("password", sshconn.SyncOn, "", sshconn.SyncDiffers).Write, sshconn.SyncOK)
	b.use()
	before := b.kept()
	refused := func(step, seen string) {
		t.Helper()
		for _, action := range []string{sshconn.SyncOnThisMac, sshconn.SyncOnICloud} {
			b.turn("password", action, seen, sshconn.SyncChanged)
			if b.kept() != before {
				t.Errorf("%s, %s: it was written", step, action)
			}
		}
	}
	refused("replaced", asked)
	refused("no question", "")

	now := b.turn("password", sshconn.SyncOn, "", sshconn.SyncDiffers).Write
	if err := keychain.DeleteSynced(b.conn + ":password"); err != nil {
		t.Fatal(err)
	}
	before = b.kept()
	refused("removed", now)
}

// A password saved after the server refused iCloud's is this Mac's own.
func TestSyncSignIn_NewPassword(t *testing.T) {
	a := firstMac(t, testutil.SSHDOptions{})
	a.savePassword()
	a.turn("password", sshconn.SyncOn, "", sshconn.SyncOK)
	write := a.state("password").Write

	a.srv.SetPassword(secondSecret)
	id := a.open()
	waitOutput(t, a.direct, id, "password:")
	if text := sshHistory(t, a.direct, id); !strings.Contains(text, usingLine) {
		t.Errorf("iCloud's wasn't tried: %q", text)
	}
	typeInto(t, a.api, id, secondSecret+"\r")
	q := waitQuestion(t, a.client, id)
	if !slices.Equal(q.Kinds, []string{"password"}) || !slices.Equal(q.Replace, []string{"password"}) {
		t.Errorf("the question: %+v", q)
	}
	if got := answer(t, a.client, id, q.ID, sshconn.ActionSave); got != sshconn.OutcomeSaved {
		t.Fatalf("saved: %s", got)
	}
	if k := a.state("password"); k.State != sshconn.StateOwn || k.Write != write || a.inICloud() != askSecret || storedSecret(t, a.conn) != secondSecret {
		t.Errorf("then: %+v; want iCloud's as it was, and off here", k)
	}
	typeInto(t, a.api, id, "drop\r")
	waitOutput(t, a.direct, id, "Press Return to reconnect")
	typeInto(t, a.api, id, "\r")
	waitCount(t, a.direct, id, "ready", 2)
	if n := strings.Count(sshHistory(t, a.direct, id), "password:"); n != 1 {
		t.Errorf("asked %d times for the password, want once", n)
	}
}

// The own copy of a password follows the one that another Mac put there, once the server took it.
func TestSyncSignIn_OwnFollows(t *testing.T) {
	a := firstMac(t, testutil.SSHDOptions{})
	a.savePassword()
	a.turn("password", sshconn.SyncOn, "", sshconn.SyncOK)
	b := a.otherMac()
	b.savePasswordBeside()
	b.turn("password", sshconn.SyncOn, "", sshconn.SyncOK)

	replace := func(password string) {
		t.Helper()
		a.use()
		a.saveNew(password)
		a.turn("password", sshconn.SyncOnThisMac, a.turn("password", sshconn.SyncOn, "", sshconn.SyncDiffers).Write, sshconn.SyncOK)
		b.use()
	}
	replace(secondSecret)
	if k := b.state("password"); k.State != sshconn.StateOn || storedSecret(t, b.conn) != askSecret {
		t.Errorf("before a sign-in: %+v", k)
	}
	b.signsIn(usingLine)
	testutil.WaitFor(t, 15*time.Second, func() bool { return storedSecret(t, b.conn) == secondSecret }, "the own copy didn't follow")
	if note, err := keychain.Note(b.conn + ":password"); err != nil || !strings.HasSuffix(note, "\n"+b.state("password").Write) {
		t.Errorf("its note: %q, %v", note, err)
	}

	// iCloud's is refused: the own copy stays, whatever is typed then.
	replace(thirdSecret)
	b.srv.SetPassword(askSecret)
	id := b.open()
	waitOutput(t, b.direct, id, "password:")
	typeInto(t, b.api, id, askSecret+"\r")
	waitQuestion(t, b.client, id)
	if storedSecret(t, b.conn) != secondSecret {
		t.Error("the own copy followed a password that the server refused")
	}
	b.close(id)
}

// savePasswordBeside saves the password here before iCloud Keychain's reached this Mac.
func (m *syncMac) savePasswordBeside() {
	m.t.Helper()
	shared := os.Getenv("PORTTY_TEST_SYNCED_DIR")
	m.t.Setenv("PORTTY_TEST_SYNCED_DIR", m.t.TempDir())
	m.savePassword()
	m.t.Setenv("PORTTY_TEST_SYNCED_DIR", shared)
}

// Removed from iCloud Keychain on another Mac: this Mac goes on with its own, and nothing comes back by itself.
func TestSyncSignIn_Gone(t *testing.T) {
	a := firstMac(t, testutil.SSHDOptions{})
	a.savePassword()
	a.turn("password", sshconn.SyncOn, "", sshconn.SyncOK)
	if err := keychain.DeleteSynced(a.conn + ":password"); err != nil {
		t.Fatal(err)
	}
	before := a.kept()
	for range 2 {
		if k := a.state("password"); k.State != sshconn.StateGone || !k.Own || k.Synced {
			t.Errorf("%+v", k)
		}
		a.signsIn(usingLine)
	}
	if a.kept() != before {
		t.Error("a sign-in changed a Keychain")
	}
	a.turn("password", sshconn.SyncOn, "", sshconn.SyncOK) // the user can turn it on again
}

// onChange lets see and answer each write and removal in either Keychain, until the test ends or it is nil.
func onChange(t *testing.T, f func(synced bool, data []byte) ([]byte, error)) {
	t.Helper()
	t.Cleanup(func() { keychain.OnTestChange = nil })
	keychain.OnTestChange = nil
	if f != nil {
		keychain.OnTestChange = func(synced bool, _ string, data []byte) ([]byte, error) { return f(synced, data) }
	}
}

// putInICloud replaces iCloud's password, as another Mac's switch does.
func (m *syncMac) putInICloud(password, write string) {
	m.t.Helper()
	account := m.conn + ":password"
	data, err := keychain.ReadSynced(account)
	var item map[string]any
	if err != nil || json.Unmarshal(data, &item) != nil {
		m.t.Fatalf("iCloud's item: %v", err)
	}
	item["secret"], item["write"] = []byte(password), write
	if data, err = json.Marshal(item); err != nil {
		m.t.Fatal(err)
	}
	note := "tester@127.0.0.1:" + strconv.Itoa(m.srv.Port) + "\n\n" + write
	if err := keychain.WriteSynced(account, note, data); err != nil {
		m.t.Fatal(err)
	}
}

// Off here is off here: this Mac has its own copy and uses it, and iCloud's stays as it is.
func TestSyncOff_Here(t *testing.T) {
	a := firstMac(t, testutil.SSHDOptions{})
	a.savePassword()
	a.turn("password", sshconn.SyncOn, "", sshconn.SyncOK)
	b := a.otherMac() // has none of its own
	for _, m := range []*syncMac{a, b} {
		m.use()
		before, was := m.kept(), m.state("password")
		for want, refusal := range map[string]error{sshconn.SyncLocked: keychain.ErrLocked, sshconn.SyncFailed: nil} { // nil: it is lost
			onChange(t, func(synced bool, _ []byte) ([]byte, error) {
				if synced {
					t.Error("it changes iCloud Keychain")
				}
				return nil, refusal
			})
			m.turn("password", sshconn.SyncOffHere, was.Write, want)
			if m.kept() != before || m.state("password") != was {
				t.Errorf("%s: it isn't as before: %+v", want, m.state("password"))
			}
		}
		onChange(t, nil)

		m.turn("password", sshconn.SyncOffHere, was.Write, sshconn.SyncOK)
		if k := m.state("password"); k.State != sshconn.StateOwn || k.Write != was.Write {
			t.Errorf("then: %+v", k)
		}
		if storedSecret(t, m.conn) != askSecret || m.inICloud() != askSecret {
			t.Error("a copy is missing")
		}
		m.putInICloud("not the password", "W2")
		m.signsIn(usingLine) // so it was the own one
		m.putInICloud(askSecret, was.Write)
		m.turn("password", sshconn.SyncOffHere, was.Write, sshconn.SyncChanged) // it is off
	}
	b.turn("password", sshconn.SyncOn, "", sshconn.SyncOK) // and it can be turned on again
}

// Remove for All Macs: this Mac's own copy is safe before iCloud's goes, and the others notice.
func TestSyncOff_ForAll(t *testing.T) {
	a := firstMac(t, testutil.SSHDOptions{})
	a.savePassword()
	a.turn("password", sshconn.SyncOn, "", sshconn.SyncOK)
	b, c := a.otherMac(), a.otherMac()
	c.signsIn(usingLine)
	for _, m := range []*syncMac{b, a} {
		m.use()
		before, was := m.kept(), m.state("password")
		onChange(t, func(synced bool, _ []byte) ([]byte, error) {
			if synced {
				t.Error("it touches iCloud Keychain although the own copy isn't safe")
			}
			return nil, keychain.ErrLocked
		})
		m.turn("password", sshconn.SyncOffForAll, was.Write, sshconn.SyncLocked)
		if m.kept() != before {
			t.Error("a refusal changed something")
		}
		removed := false
		onChange(t, func(synced bool, data []byte) ([]byte, error) {
			if synced && data == nil {
				removed = true
				if k := m.state("password"); storedSecret(t, m.conn) != askSecret || k.State != sshconn.StateOwn {
					t.Errorf("iCloud's goes while the own copy isn't safe: %+v", k)
				}
			}
			return data, nil
		})
		m.turn("password", sshconn.SyncOffForAll, was.Write, sshconn.SyncOK)
		onChange(t, nil)
		if _, err := keychain.NoteSynced(m.conn + ":password"); !removed || !errors.Is(err, keychain.ErrNotFound) {
			t.Errorf("iCloud's: %v", err)
		}
		if k := m.state("password"); k.State != sshconn.StateOff {
			t.Errorf("here: %+v", k)
		}
		m.signsIn(usingLine)
		c.use()
		c.asks()
		if m == b {
			a.use()
			if k := a.state("password"); k.State != sshconn.StateGone {
				t.Errorf("on the other Mac with an own copy: %+v", k)
			}
			a.signsIn(usingLine)
			a.turn("password", sshconn.SyncOn, "", sshconn.SyncOK) // for its own turn
		}
	}
}

// T-32-39: iCloud's can't be removed, or isn't the one any more that the user saw. It is off here all the same.
func TestSyncOff_StillSynced(t *testing.T) {
	a := firstMac(t, testutil.SSHDOptions{})
	a.savePassword()
	a.turn("password", sshconn.SyncOn, "", sshconn.SyncOK)
	b := a.otherMac()
	write := b.state("password").Write
	still := func(m *syncMac, in string) {
		t.Helper()
		onChange(t, nil)
		if k := m.state("password"); k.State != sshconn.StateOwn || storedSecret(t, m.conn) != askSecret || m.inICloud() != in {
			t.Errorf("%+v", k)
		}
		m.signsIn(usingLine)
	}
	for _, m := range []*syncMac{a, b} {
		m.use()
		onChange(t, func(synced bool, data []byte) ([]byte, error) {
			if synced {
				return nil, keychain.ErrLocked
			}
			return data, nil
		})
		m.turn("password", sshconn.SyncOffForAll, write, sshconn.SyncStill)
		still(m, askSecret)
	}

	// Another Mac's write, or its removal, comes after the own copy was made.
	between := func(change func()) {
		b.turn("password", sshconn.SyncOn, "", sshconn.SyncOK)
		done := false
		onChange(t, func(_ bool, data []byte) ([]byte, error) {
			if !done {
				done = true
				change()
			}
			return data, nil
		})
	}
	between(func() { b.putInICloud(secondSecret, "W2") })
	b.turn("password", sshconn.SyncOffForAll, write, sshconn.SyncStill)
	still(b, secondSecret)
	b.putInICloud(askSecret, write)
	between(func() {
		if err := keychain.DeleteSynced(b.conn + ":password"); err != nil {
			t.Error(err)
		}
	})
	b.turn("password", sshconn.SyncOffForAll, write, sshconn.SyncOK)
}

// The question was about another item than the one that is there now.
func TestSyncOff_ChangedMeanwhile(t *testing.T) {
	a := firstMac(t, testutil.SSHDOptions{})
	a.savePassword()
	a.turn("password", sshconn.SyncOn, "", sshconn.SyncOK)
	b := a.otherMac()
	asked := b.state("password").Write
	a.putInICloud(secondSecret, "W2")
	refused := func(step string) {
		t.Helper()
		for _, m := range []*syncMac{a, b} {
			m.use()
			before := m.kept()
			for _, action := range []string{sshconn.SyncOffHere, sshconn.SyncOffForAll} {
				for _, seen := range []string{asked, ""} {
					m.turn("password", action, seen, sshconn.SyncChanged)
				}
				if m.kept() != before {
					t.Errorf("%s, %s: it changed something", step, action)
				}
			}
		}
	}
	refused("replaced")
	if err := keychain.DeleteSynced(a.conn + ":password"); err != nil {
		t.Fatal(err)
	}
	refused("removed")
}
