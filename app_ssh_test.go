package main

// Phase 28: the whole chain, from the app's method to a server on 127.0.0.1,
// with nothing faked between them: client, route, engine, PTY, supervisor and
// /usr/bin/ssh with scratch files.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/scottkw/portty/internal/daemon"
	"github.com/scottkw/portty/internal/keychain"
	"github.com/scottkw/portty/internal/relay"
	"github.com/scottkw/portty/internal/sshconn"
	"github.com/scottkw/portty/internal/testutil"
)

const closingLine = "Portty: ssh ended with an error. Press Return to close this tab."

// viewer is a terminal on a session, joined through the relay like a tab.
type viewer struct {
	t       *testing.T
	conn    *websocket.Conn
	mu      sync.Mutex
	out     strings.Builder
	replies []string // previews and notices: the host's answers to clicks
}

func joinViewer(t *testing.T, app *App, id string) *viewer {
	t.Helper()
	conn, _, err := websocket.Dial(context.Background(), fmt.Sprintf("ws://127.0.0.1:%d/sessions/%s/ws", app.GetRelayPort(), id), nil)
	if err != nil {
		t.Fatalf("join: %v", err)
	}
	conn.SetReadLimit(1 << 20)
	t.Cleanup(func() { conn.CloseNow() })
	v := &viewer{t: t, conn: conn}
	go func() {
		for {
			_, b, err := conn.Read(context.Background())
			if err != nil {
				return
			}
			if len(b) == 0 {
				continue
			}
			v.mu.Lock()
			switch {
			case b[0] == relay.MsgOutput:
				v.out.Write(b[1:])
			case b[0] == relay.MsgPreview || (b[0] == relay.MsgMeta && strings.Contains(string(b[1:]), `"notice"`)):
				v.replies = append(v.replies, string(b))
			}
			v.mu.Unlock()
		}
	}()
	return v
}

func (v *viewer) output() string {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.out.String()
}

func (v *viewer) expect(want string) {
	v.t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for !strings.Contains(v.output(), want) {
		if time.Now().After(deadline) {
			v.t.Fatalf("no %q in %q", want, v.output())
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func (v *viewer) typeKeys(s string) {
	v.t.Helper()
	if err := v.conn.Write(context.Background(), websocket.MessageBinary, relay.MakeInputFrame([]byte(s))); err != nil {
		v.t.Fatalf("type: %v", err)
	}
}

// session returns the daemon's view of id.
func session(t *testing.T, app *App, id string) daemon.SessionInfo {
	t.Helper()
	list, err := app.client.ListSessions()
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(list, func(s daemon.SessionInfo) bool { return s.ID == id })
	if i < 0 {
		t.Fatalf("session %s is gone", id)
	}
	return list[i]
}

func waitStopped(t *testing.T, app *App, id string) daemon.SessionInfo {
	t.Helper()
	testutil.WaitFor(t, 10*time.Second, func() bool { return session(t, app, id).State == "stopped" }, "session never ended")
	return session(t, app, id)
}

// openSSH creates a session to the alias "box" and joins it.
func openSSH(t *testing.T, app *App) (string, *viewer) {
	t.Helper()
	res := app.CreateSSHSession(daemon.SSHSessionRequest{Alias: "box", Name: "box", Cols: 200, Rows: 24})
	if res.SessionID == "" || res.ErrorCode != "" {
		t.Fatalf("CreateSSHSession = %+v", res)
	}
	t.Cleanup(func() { // a failed test leaves no held supervisor behind
		if session(t, app, res.SessionID).State == "running" {
			_ = app.client.KillSession(res.SessionID)
		}
	})
	return res.SessionID, joinViewer(t, app, res.SessionID)
}

func TestSSH_EndToEnd(t *testing.T) {
	t.Run("signed in", func(t *testing.T) {
		dir := testutil.ScratchSSH(t, "")
		srv := testutil.StartSSHD(t, testutil.SSHDOptions{Password: "s3cret", Greeting: "welcome aboard\r\n"})
		if err := os.WriteFile(filepath.Join(dir, "config"), []byte(srv.Alias("box")), 0o600); err != nil {
			t.Fatal(err)
		}
		app := testApp(t)
		id, v := openSSH(t, app)
		v.expect("Connecting to box…")
		v.expect("Are you sure you want to continue connecting")
		if n := srv.AuthAttempts(); n != 0 {
			t.Errorf("%d sign-in attempts before the host key was accepted", n)
		}
		v.typeKeys("yes\r")
		v.expect("password:")
		v.typeKeys("s3cret\r")
		v.expect("welcome aboard")
		v.typeKeys("hello there\r")
		v.expect("hello there")
		if strings.Contains(v.output(), "s3cret") {
			t.Error("the password was echoed")
		}
		v.typeKeys("exit 7\r")
		s := waitStopped(t, app, id)
		if s.ExitCode == nil || *s.ExitCode != 7 {
			t.Errorf("exit code %v, want 7", s.ExitCode)
		}
		if strings.Contains(v.output(), closingLine) {
			t.Error("a normal exit showed the closing line")
		}
	})
	t.Run("refused", func(t *testing.T) {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		port := l.Addr().(*net.TCPAddr).Port
		l.Close()
		testutil.ScratchSSH(t, fmt.Sprintf("Host box\n  HostName 127.0.0.1\n  Port %d\n", port))
		app := testApp(t)
		id, v := openSSH(t, app)
		v.expect("Connection refused")
		v.expect(closingLine)
		v.typeKeys("x")
		time.Sleep(300 * time.Millisecond)
		if got := session(t, app, id).State; got != "running" {
			t.Fatalf("state %q after a key that is not Return", got)
		}
		v.typeKeys("\r")
		if s := waitStopped(t, app, id); s.ExitCode == nil || *s.ExitCode != 255 {
			t.Errorf("exit code %v, want 255", s.ExitCode)
		}
	})
}

// Nothing a server prints reaches this Mac, even through a viewer that answers
// every query and clicks every link.
func TestSSH_HostileServer(t *testing.T) {
	srv, _ := testutil.ScratchLogin(t, testutil.SSHDOptions{Greeting: "welcome aboard\r\n"})
	folder := t.TempDir()
	file := filepath.Join(folder, "shot.png")
	if err := os.WriteFile(file, []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"), 0o600); err != nil {
		t.Fatal(err)
	}
	app := testApp(t)
	_, v := openSSH(t, app)
	v.expect("welcome aboard")

	const link, hidden = "http://localhost:8000/", "http://localhost:8000/admin"
	srv.Print("\x1b]52;c;?\x07" +
		"\x1b]7;file://localhost" + folder + "\x07" +
		file + "\r\nshot.png\r\n" + link + "\r\n" +
		"\x1b]8;;" + hidden + "\x1b\\docs\x1b]8;;\x1b\\\r\nall printed\r\n")
	v.expect("all printed")

	const reply = "\x1b]52;c;U0VDUkVU\x07"
	v.typeKeys(reply)
	v.typeKeys(reply[:1]) // cut after ESC
	v.typeKeys(reply[1:])
	for i := range len(reply) {
		v.typeKeys(reply[i : i+1])
	}
	v.typeKeys("\x1b]10;rgb:cccc/cccc/cccc\x07\x1b[?1;2c")
	for _, click := range []string{file, "shot.png", link, hidden} {
		if err := v.conn.Write(context.Background(), websocket.MessageBinary, relay.MakePathClickFrame(click)); err != nil {
			t.Fatalf("click: %v", err)
		}
	}
	v.typeKeys("done\r")

	testutil.WaitFor(t, 10*time.Second, func() bool { return strings.HasSuffix(srv.Typed(), "done\r") }, "the last keys never arrived")
	// The two cut replies leave their empty frame and no content.
	if got, want := srv.Typed(), "\x1b]52;\x07\x1b]52;\x07done\r"; got != want {
		t.Errorf("the server received %q, want %q", got, want)
	}
	time.Sleep(500 * time.Millisecond) // a click resolves on its own goroutine
	v.mu.Lock()
	defer v.mu.Unlock()
	if len(v.replies) != 0 {
		t.Errorf("a click was answered: %.80q", v.replies)
	}
}

// Portty never writes the config or a file it includes (CONN-03).
func TestListConnections_FilesUnchanged(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, ".ssh") // one folder for the list and for ssh
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	srv := testutil.StartSSHD(t, testutil.SSHDOptions{Password: "s3cret", Greeting: "welcome aboard\r\n"})
	files := map[string]string{
		filepath.Join(dir, "config"): "Include " + filepath.Join(dir, "hosts") + "\n",
		filepath.Join(dir, "hosts"):  srv.Alias("box"),
	}
	past := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	for path, text := range files {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, past, past); err != nil {
			t.Fatal(err)
		}
	}
	app := testApp(t)
	t.Setenv("HOME", home)
	t.Setenv("PORTTY_TEST_SSH_DIR", dir)

	want := ConnectionList{Hosts: []string{"box"}, ConfigStatus: sshconn.ConfigOK,
		Saved: []SavedConnection{}, SavedStatus: sshconn.CatalogOK, SavedPath: savedPathShown}
	if got := app.ListConnections(); !reflect.DeepEqual(got, want) {
		t.Fatalf("ListConnections = %+v, want %+v", got, want)
	}
	id, v := openSSH(t, app)
	v.expect("Are you sure you want to continue connecting")
	v.typeKeys("yes\r")
	v.expect("password:")
	v.typeKeys("s3cret\r")
	v.expect("welcome aboard")
	v.typeKeys("exit 0\r")
	waitStopped(t, app, id)

	for path, text := range files {
		b, err := os.ReadFile(path)
		if err != nil || string(b) != text {
			t.Errorf("%s changed: %q, %v", filepath.Base(path), b, err)
		}
		if info, err := os.Stat(path); err != nil || !info.ModTime().Equal(past) {
			t.Errorf("%s was written: %v", filepath.Base(path), err)
		}
	}
}

// The lists are never null in the frontend.
func TestListConnections_NoConfig(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	b, err := json.Marshal((&App{}).ListConnections())
	if want := `{"hosts":[],"configStatus":"none","saved":[],"savedStatus":"ok","savedPath":"` + savedPathShown + `"}`; err != nil || string(b) != want {
		t.Errorf("JSON %s, %v; want %s", b, err, want)
	}
}

// A running service without the route opens nothing, and no shell in its place.
func TestCreateSSHSession_DaemonOutdated(t *testing.T) {
	for name, c := range map[string]struct {
		api, status int
		want        []string
	}{
		"api 5":      {5, http.StatusNotFound, nil},
		"no route":   {daemon.SSHAPI, http.StatusNotFound, []string{"POST /ssh-sessions"}},
		"wrong verb": {daemon.SSHAPI, http.StatusMethodNotAllowed, []string{"POST /ssh-sessions"}},
	} {
		t.Run(name, func(t *testing.T) {
			dir, err := os.MkdirTemp("", "so")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { os.RemoveAll(dir) })
			sock := filepath.Join(dir, "d.sock")
			ln, err := net.Listen("unix", sock)
			if err != nil {
				t.Fatal(err)
			}
			var mu sync.Mutex
			var got []string
			srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/health" {
					fmt.Fprintf(w, `{"status":"ok","api":%d}`, c.api)
					return
				}
				mu.Lock()
				got = append(got, r.Method+" "+r.URL.Path)
				mu.Unlock()
				w.WriteHeader(c.status)
			})}
			go srv.Serve(ln) //nolint:errcheck
			t.Cleanup(func() { srv.Close() })

			app := &App{ctx: context.Background(), client: daemon.NewDaemonClient(sock)}
			res := app.CreateSSHSession(daemon.SSHSessionRequest{Alias: "box", Name: "box"})
			if res.SessionID != "" || res.ErrorCode != daemon.SSHErrOutdated {
				t.Errorf("result %+v, want %s", res, daemon.SSHErrOutdated)
			}
			mu.Lock()
			defer mu.Unlock()
			if !slices.Equal(got, c.want) {
				t.Errorf("requests %v, want %v", got, c.want)
			}
		})
	}
}

// The app copies session fields one by one; a missed one is dropped silently.
func TestListSessionsChecked_CopiesSSH(t *testing.T) {
	testutil.ScratchSSH(t, "Host box\n  HostName 127.0.0.1\n  Port 1\n")
	app := testApp(t)
	res := app.CreateSSHSession(daemon.SSHSessionRequest{Alias: "box", Name: "My box"})
	if res.SessionID == "" {
		t.Fatalf("CreateSSHSession = %+v", res)
	}
	t.Cleanup(func() { _ = app.client.KillSession(res.SessionID) })
	list, err := app.ListSessionsChecked()
	if err != nil || len(list) != 1 {
		t.Fatalf("list %+v, %v", list, err)
	}
	want := daemon.SSHInfo{Alias: "box", Name: "My box", Server: "box"}
	if got := list[0].SSH; got == nil || *got != want {
		t.Errorf("ssh = %+v, want %+v", got, want)
	}
	// Phase 29: the link state reaches the app with it.
	t.Setenv("PORTTY_SESSION_ID", res.SessionID) // a report as the supervisor makes it
	if err := app.client.ReportLink(context.Background(), sshconn.LinkReport{State: sshconn.LinkLost}); err != nil {
		t.Fatal(err)
	}
	want.Link = sshconn.LinkLost
	if list, err = app.ListSessionsChecked(); err != nil || len(list) != 1 || *list[0].SSH != want {
		t.Errorf("after lost: %+v, %v", list, err)
	}
}

// ssh-run is internal: the daemon starts it, nobody types it.
func TestSSHRun_HiddenFromUsage(t *testing.T) {
	old := os.Stderr
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stderr = w
	usage()
	_ = w.Close()
	os.Stderr = old
	b, _ := io.ReadAll(r)
	if len(b) == 0 || strings.Contains(string(b), sshconn.RunCommand) {
		t.Errorf("usage mentions %s, or is empty:\n%s", sshconn.RunCommand, b)
	}
}

func TestSSHRun_LaunchModeIsCLI(t *testing.T) {
	mode, args, err := launchMode((sshconn.Target{Host: "box", Port: 2222}).RunArgs())
	if mode != modeCLI || err != nil || len(args) != 5 || args[0] != sshconn.RunCommand {
		t.Errorf("launchMode = %d, %v, %v; want the CLI with the arguments kept", mode, args, err)
	}
}

const savedPathShown = "~/Library/Application Support/portty/connections.json"

// savedFile is where the bindings keep connections under the test's HOME.
func savedFile() string { return filepath.Join(configDir(), "connections.json") }

func saveOK(t *testing.T, app *App, c sshconn.Connection) string {
	t.Helper()
	res := app.SaveConnection(c, nil)
	if res.ID == "" || res.Error != "" || len(res.FieldErrors) != 0 {
		t.Fatalf("SaveConnection = %+v", res)
	}
	return res.ID
}

// CONN-01 and CONN-04, from the sheet's save to a server on 127.0.0.1.
func TestSSH_SavedConnection(t *testing.T) {
	dir := testutil.ScratchSSH(t, "")
	srv := testutil.StartSSHD(t, testutil.SSHDOptions{Password: "s3cret", Greeting: "welcome aboard\r\n"})
	if err := os.WriteFile(filepath.Join(dir, "known_hosts"), []byte(srv.KnownHostsLine(srv.HostKey)), 0o600); err != nil {
		t.Fatal(err)
	}
	app := testApp(t)
	conn := saveOK(t, app, sshconn.Connection{Name: "Office", Host: "127.0.0.1", Port: strconv.Itoa(srv.Port), User: "tester", Auth: sshconn.AuthPassword})
	res := app.CreateSSHSession(daemon.SSHSessionRequest{ConnectionID: conn, Name: "Office", Cols: 200, Rows: 24})
	if res.SessionID == "" || res.ErrorCode != "" {
		t.Fatalf("CreateSSHSession = %+v", res)
	}
	t.Cleanup(func() {
		if session(t, app, res.SessionID).State == "running" {
			_ = app.client.KillSession(res.SessionID)
		}
	})
	v := joinViewer(t, app, res.SessionID)
	v.expect("password:")
	v.typeKeys("s3cret\r")
	v.expect("welcome aboard")
	list, err := app.ListSessionsChecked()
	want := daemon.SSHInfo{ConnectionID: conn, Name: "Office", Server: "tester@127.0.0.1"}
	if err != nil || len(list) != 1 || list[0].SSH == nil || *list[0].SSH != want {
		t.Errorf("list %+v, %v; want ssh %+v", list, err, want)
	}
}

func TestCreateSSHSession_KeyMissing(t *testing.T) {
	testutil.ScratchSSH(t, "")
	app := testApp(t)
	conn := saveOK(t, app, sshconn.Connection{Host: "127.0.0.1", Port: "1", Auth: sshconn.AuthKey, KeyFile: "~/.ssh/nope"})
	res := app.CreateSSHSession(daemon.SSHSessionRequest{ConnectionID: conn, Name: "n"})
	if want := (SSHSessionResult{ErrorCode: daemon.SSHErrKeyMissing, Detail: "~/.ssh/nope"}); res != want {
		t.Errorf("result %+v, want %+v", res, want)
	}
	if list, err := app.ListSessionsChecked(); err != nil || len(list) != 0 {
		t.Errorf("sessions %+v, %v", list, err)
	}
}

func TestListConnections_Saved(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	app := &App{}
	id := saveOK(t, app, sshconn.Connection{Host: "h", User: "u", Auth: sshconn.AuthAuto})
	got := app.ListConnections()
	if got.SavedStatus != sshconn.CatalogOK || got.SavedPath != savedPathShown || len(got.Saved) != 1 {
		t.Fatalf("list %+v", got)
	}
	b, err := json.Marshal(got.Saved[0])
	want := `{"id":"` + id + `","name":"","host":"h","port":"","user":"u","auth":"auto","keyFile":"","offerToSave":"","displayName":"u@h"}`
	if err != nil || string(b) != want {
		t.Errorf("JSON %s, %v; want %s", b, err, want)
	}

	if err := os.WriteFile(savedFile(), []byte(`{"schemaVersion":1,"connections":{"a":{"host":"a b"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := app.ListConnections(); len(got.Saved) != 1 || got.Saved[0].FieldErrors["host"] == "" {
		t.Errorf("invalid record: %+v", got.Saved)
	}
	if err := os.WriteFile(savedFile(), []byte(`{`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := app.ListConnections(); got.SavedStatus != sshconn.CatalogUnreadable || got.Saved == nil || len(got.Saved) != 0 {
		t.Errorf("unreadable: %+v", got)
	}
}

// readOnly makes the saved file's folder refuse writes until the test ends.
func readOnly(t *testing.T) {
	t.Helper()
	dir := configDir()
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
}

func TestSaveConnection(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	app := &App{}
	res := app.SaveConnection(sshconn.Connection{Host: "a;b", Auth: sshconn.AuthAuto}, nil)
	if res.ID != "" || res.FieldErrors["host"] == "" || res.Error != "" {
		t.Errorf("bad field: %+v", res)
	}
	if _, err := os.Lstat(savedFile()); !os.IsNotExist(err) {
		t.Errorf("a bad field wrote the file: %v", err)
	}
	saveOK(t, app, sshconn.Connection{Host: "h", Auth: sshconn.AuthAuto})
	readOnly(t)
	res = app.SaveConnection(sshconn.Connection{Host: "h2", Auth: sshconn.AuthAuto}, nil)
	if res.ID != "" || res.Error == "" || strings.HasSuffix(res.Error, ".") || len(res.FieldErrors) != 0 {
		t.Errorf("write error: %+v", res)
	}
}

// What the sheet hears of its Save Connection.
func TestSaveConnection_Status(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	app := &App{}
	id := saveOK(t, app, sshconn.Connection{Host: "h", Auth: sshconn.AuthAuto})
	opened := app.ListConnections().Saved[0].Connection
	want := func(what string, got SaveConnectionResult, want SaveConnectionResult) {
		t.Helper()
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %+v, want %+v", what, got, want)
		}
	}
	mine, bad := opened, opened
	mine.Name, bad.Host = "Mine", "a;b"
	want("saved", app.SaveConnection(mine, &opened), SaveConnectionResult{ID: id, Status: "saved"})
	mine.User = "me"
	want("changed", app.SaveConnection(mine, &opened), SaveConnectionResult{Status: "changed"})
	if got := app.SaveConnection(bad, &opened); got.FieldErrors["host"] == "" || got.Status != "" {
		t.Errorf("a field before changed: %+v", got)
	}
	want("overwritten", app.SaveConnection(mine, nil), SaveConnectionResult{ID: id, Status: "saved"})
	if err := catalog().Delete(id); err != nil {
		t.Fatal(err)
	}
	want("deleted", app.SaveConnection(mine, &mine), SaveConnectionResult{Status: "deleted"})
	want("deleted, overwritten", app.SaveConnection(mine, nil), SaveConnectionResult{Status: "deleted"})
	if got := app.SaveConnection(bad, &opened); got.FieldErrors["host"] == "" || got.Status != "" {
		t.Errorf("a field before deleted: %+v", got)
	}
	mine.ID = ""
	if got := app.SaveConnection(mine, &opened); got.Status != "saved" || got.ID == id || got.ID == "" {
		t.Errorf("as a new one: %+v", got)
	}
}

func TestDeleteConnection(t *testing.T) {
	testutil.ScratchSSH(t, "") // the stand-in Keychain
	t.Setenv("HOME", t.TempDir())
	app := &App{}
	id := saveOK(t, app, sshconn.Connection{Host: "h", Auth: sshconn.AuthAuto})
	keep := saveOK(t, app, sshconn.Connection{Host: "k", Auth: sshconn.AuthAuto})
	if reason := app.DeleteConnection(id, nil); reason != "" {
		t.Fatalf("DeleteConnection = %q", reason)
	}
	if got := app.ListConnections().Saved; len(got) != 1 || got[0].ID != keep {
		t.Errorf("after the delete: %+v", got)
	}
	readOnly(t)
	if reason := app.DeleteConnection(keep, nil); reason == "" || strings.HasSuffix(reason, ".") {
		t.Errorf("write error: reason %q", reason)
	}
}

// CRED-05: a connection's saved password goes with it, the item first.
// savedItems puts an item of every kind, with a note, under each connection.
func savedItems(t *testing.T, ids ...string) {
	t.Helper()
	for _, id := range ids {
		for _, kind := range []string{"password", "passphrase", "key"} {
			if err := keychain.Write(id+":"+kind, "u@h", []byte("item of "+id)); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// itemsOf counts the connection's items.
func itemsOf(t *testing.T, id string) (n int) {
	t.Helper()
	for _, kind := range []string{"password", "passphrase", "key"} {
		_, err := keychain.Note(id + ":" + kind)
		if err == nil {
			n++
		} else if !errors.Is(err, keychain.ErrNotFound) {
			t.Fatal(err)
		}
	}
	return n
}

// lockKeychain makes the stand-in answer as a locked one, until unlock.
func lockKeychain(t *testing.T, dir string) (unlock func()) {
	t.Helper()
	marker := filepath.Join(dir, "keychain-locked")
	if err := os.WriteFile(marker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	return func() {
		if err := os.Remove(marker); err != nil {
			t.Fatal(err)
		}
	}
}

// A service below API 8 would not use what is saved, so the sheet says so.
func TestSavedSignIn_OutdatedService(t *testing.T) {
	dir := testutil.ScratchSSH(t, "")
	t.Setenv("HOME", t.TempDir())
	id := saveOK(t, &App{}, sshconn.Connection{Host: "h", User: "u", Auth: sshconn.AuthAuto})
	savedItems(t, id)
	home := os.Getenv("HOME")
	health := func(api int) *App {
		app, _ := fakeShareDaemon(t, map[string]shareRoute{"GET /health": {body: fmt.Sprintf(`{"status":"ok","api":%d}`, api)}})
		t.Setenv("HOME", home) // the fake service moves it, and the connections are there
		return app
	}
	want := func(app *App, id string, want SavedSignInResult) {
		t.Helper()
		if got := app.SavedSignIn(id); !reflect.DeepEqual(got, want) {
			t.Errorf("SavedSignIn = %+v, want %+v", got, want)
		}
	}
	none := func(status string) SavedSignInResult {
		return SavedSignInResult{Status: status, Kinds: []string{}, States: []sshconn.KindState{}, SyncedKinds: []string{}}
	}
	all := none("ok")
	all.Kinds, all.Target = []string{"password", "passphrase", "key"}, "u@h"
	all.States = []sshconn.KindState{
		{Kind: "password", State: sshconn.StateOff, Own: true},
		{Kind: "passphrase", Own: true},
		{Kind: "key", State: sshconn.StateOff, Own: true, Passphrase: true},
	}
	want(health(daemon.SignInAPI-1), id, none("daemon_outdated"))
	want(health(daemon.SignInAPI), id, all)
	want(&App{}, id, all) // no service to ask
	want(&App{}, "not a connection", none("ok"))
	lockKeychain(t, dir)
	want(health(daemon.SignInAPI), id, none("locked"))
}

// Phase 32 (SYNC-03): the sheet hears what is in iCloud Keychain, and the background service turns the
// switches; the app only passes codes on.
func TestSyncSignIn_Binding(t *testing.T) {
	testutil.ScratchSSH(t, "")
	t.Setenv("PORTTY_TEST_SYNCED_DIR", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	id := saveOK(t, &App{}, sshconn.Connection{Host: "h", User: "u", Auth: sshconn.AuthAuto})
	if err := keychain.WriteSynced(id+":password", "u@old\n\nW1", []byte("never read")); err != nil {
		t.Fatal(err)
	}
	want := SavedSignInResult{
		Status: "ok", Kinds: []string{}, SyncedKinds: []string{"password"},
		States: []sshconn.KindState{{Kind: "password", State: sshconn.StateReceived, Synced: true, Differs: true, Target: "u@old", Write: "W1"}},
	}
	if got := (&App{}).SavedSignIn(id); !reflect.DeepEqual(got, want) {
		t.Errorf("SavedSignIn = %+v, want %+v", got, want)
	}

	const health, turn = "GET /health", "POST /ssh-signins"
	current := shareRoute{body: fmt.Sprintf(`{"status":"ok","api":%d}`, daemon.SignInAPI)}
	app, _ := fakeShareDaemon(t, map[string]shareRoute{health: current, turn: {body: `{"status":"differs","write":"W2"}`}})
	if got := app.SyncSignIn(id, "password", "on", ""); got != (daemon.SyncSignInResponse{Status: "differs", Write: "W2"}) {
		t.Errorf("SyncSignIn = %+v", got)
	}
	refused, _ := fakeShareDaemon(t, map[string]shareRoute{health: current, turn: {status: http.StatusBadRequest}})
	old, hits := fakeShareDaemon(t, map[string]shareRoute{health: {body: fmt.Sprintf(`{"status":"ok","api":%d}`, daemon.SignInAPI-1)}, turn: {body: `{"status":"ok"}`}})
	for name, app := range map[string]*App{"no client": {}, "a refusal": refused, "an old service": old} {
		if got := app.SyncSignIn(id, "password", "on", ""); got.Status != "unreachable" {
			t.Errorf("%s: %+v", name, got)
		}
	}
	if slices.Contains(*hits, turn) {
		t.Error("asked an old service")
	}
}

func TestRemoveSavedSignIn(t *testing.T) {
	dir := testutil.ScratchSSH(t, "")
	t.Setenv("HOME", t.TempDir())
	app := &App{}
	id := saveOK(t, app, sshconn.Connection{Host: "h", Auth: sshconn.AuthAuto})
	keep := saveOK(t, app, sshconn.Connection{Host: "k", Auth: sshconn.AuthAuto})
	savedItems(t, id, keep)

	unlock := lockKeychain(t, dir)
	if got := app.RemoveSavedSignIn(id, nil); got != "keychain" {
		t.Errorf("locked: %q", got)
	}
	unlock()
	if n := itemsOf(t, id); n != 3 {
		t.Errorf("%d items after a refused remove", n)
	}
	for range 2 { // nothing saved is fine
		if got := app.RemoveSavedSignIn(id, nil); got != "" {
			t.Fatalf("RemoveSavedSignIn = %q", got)
		}
	}
	if n, other := itemsOf(t, id), itemsOf(t, keep); n != 0 || other != 3 {
		t.Errorf("items: %d of this connection, %d of the other; want 0 and 3", n, other)
	}
	if len(app.ListConnections().Saved) != 2 {
		t.Error("a connection went with its saved sign-in")
	}
}

// syncedItems puts an item of every kind into iCloud Keychain, the passphrase in its key's.
func syncedItems(t *testing.T, ids ...string) {
	t.Helper()
	for _, id := range ids {
		for kind, note := range map[string]string{"password": "u@h\n\nW1", "key": "u@h\n\nW1\npassphrase"} {
			if err := keychain.WriteSynced(id+":"+kind, note, []byte("iCloud's of "+id)); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// syncedOf counts the connection's items in iCloud Keychain.
func syncedOf(t *testing.T, id string) (n int) {
	t.Helper()
	for _, kind := range []string{"password", "passphrase", "key"} {
		_, err := keychain.NoteSynced(id + ":" + kind)
		if err == nil {
			n++
		} else if !errors.Is(err, keychain.ErrNotFound) {
			t.Fatal(err)
		}
	}
	return n
}

// allKinds is what a question names that says all of them go.
var allKinds = []string{"password", "passphrase", "key"}

// Remove… takes iCloud's first, and only what its question named.
func TestRemoveSignIn_Synced(t *testing.T) {
	dir, shared := testutil.ScratchSSH(t, ""), t.TempDir()
	t.Setenv("PORTTY_TEST_SYNCED_DIR", shared)
	t.Setenv("HOME", t.TempDir())
	app := &App{}
	id := saveOK(t, app, sshconn.Connection{Host: "h", Auth: sshconn.AuthAuto})
	keep := saveOK(t, app, sshconn.Connection{Host: "k", Auth: sshconn.AuthAuto})
	savedItems(t, id, keep)
	syncedItems(t, id, keep)
	remove := func(step, want string, told []string, own, synced int) {
		t.Helper()
		if got := app.RemoveSavedSignIn(id, told); got != want {
			t.Errorf("%s: %q, want %q", step, got, want)
		}
		if n, s := itemsOf(t, id), syncedOf(t, id); n != own || s != synced {
			t.Errorf("%s: %d own items and %d in iCloud Keychain, want %d and %d", step, n, s, own, synced)
		}
	}
	remove("the question named none in iCloud Keychain", "changed", nil, 3, 2)
	remove("the question didn't name the key's passphrase", "changed", []string{"password", "key"}, 3, 2)
	t.Cleanup(func() { keychain.OnTestChange = nil })
	keychain.OnTestChange = func(synced bool, _ string, data []byte) ([]byte, error) {
		if synced {
			return nil, keychain.ErrLocked
		}
		t.Error("an own one went before iCloud's")
		return data, nil
	}
	remove("iCloud's side refuses", "icloud", allKinds, 3, 2)
	keychain.OnTestChange = func(synced bool, account string, data []byte) ([]byte, error) {
		if !synced && strings.HasSuffix(account, ":key") {
			return nil, keychain.ErrLocked
		}
		return data, nil
	}
	remove("this Mac's side refuses the key", "keychain", allKinds, 1, 0)
	keychain.OnTestChange = nil
	if got := app.SavedSignIn(id); !slices.Equal(got.Kinds, []string{"key"}) || len(got.SyncedKinds) != 0 {
		t.Errorf("the sheet shows %+v, want the own key", got)
	}
	remove("then", "", nil, 0, 0)
	if itemsOf(t, keep) != 3 || syncedOf(t, keep) != 2 {
		t.Error("the other connection's went too")
	}

	id = keep
	unlock := lockKeychain(t, shared)
	if got := app.RemoveSavedSignIn(id, allKinds); got != "icloud" || itemsOf(t, id) != 3 {
		t.Errorf("iCloud's side locked: %q", got)
	}
	unlock()
	unlock = lockKeychain(t, dir)
	if got := app.RemoveSavedSignIn(id, allKinds); got != "keychain" {
		t.Errorf("this Mac's locked: %q", got)
	}
	unlock()
	t.Setenv("PORTTY_TEST_SYNCED_DIR", "") // a build without iCloud Keychain
	if got := app.RemoveSavedSignIn(id, nil); got != "" || itemsOf(t, id) != 0 {
		t.Errorf("without access: %q", got)
	}
}

func TestDeleteConnection_AllKinds(t *testing.T) {
	dir := testutil.ScratchSSH(t, "")
	t.Setenv("HOME", t.TempDir())
	app := &App{}
	id := saveOK(t, app, sshconn.Connection{Host: "h", Auth: sshconn.AuthAuto})
	keep := saveOK(t, app, sshconn.Connection{Host: "k", Auth: sshconn.AuthAuto})
	savedItems(t, id, keep)
	record := func(c string) bool {
		return slices.ContainsFunc(app.ListConnections().Saved, func(s SavedConnection) bool { return s.ID == c })
	}
	refused := func(what string) {
		t.Helper()
		if reason := app.DeleteConnection(id, nil); reason != "keychain" {
			t.Errorf("%s: reason %q, want keychain", what, reason)
		}
		if !record(id) {
			t.Errorf("%s: the record is gone", what)
		}
	}

	unlock := lockKeychain(t, dir)
	refused("locked")
	unlock()
	if n := itemsOf(t, id); n != 3 {
		t.Errorf("%d items after a locked delete", n)
	}

	// One item the Keychain won't delete: here a folder that isn't empty.
	items, _ := filepath.Glob(filepath.Join(dir, "keychain-item-"+id+"*key"))
	if len(items) != 1 {
		t.Fatalf("key item files %v", items)
	}
	if err := errors.Join(os.Remove(items[0]), os.MkdirAll(filepath.Join(items[0], "x"), 0o700)); err != nil {
		t.Fatal(err)
	}
	refused("one refused")
	if err := os.RemoveAll(items[0]); err != nil {
		t.Fatal(err)
	}
	savedItems(t, id)

	if reason := app.DeleteConnection(id, nil); reason != "" {
		t.Fatalf("DeleteConnection = %q", reason)
	}
	if n, there := itemsOf(t, id), record(id); n != 0 || there {
		t.Errorf("after the delete: %d items, record %v", n, there)
	}
	if n, there := itemsOf(t, keep), record(keep); n != 3 || !there {
		t.Errorf("the other connection: %d items, record %v", n, there)
	}

	// A connection that stays keeps what is saved for it, whatever refused.
	stays := func(what string) {
		t.Helper()
		if reason := app.DeleteConnection(keep, nil); reason == "" || reason == "keychain" {
			t.Errorf("%s: reason %q", what, reason)
		}
		if n := itemsOf(t, keep); n != 3 {
			t.Errorf("%s: %d items left, want 3", what, n)
		}
	}
	file := catalog().Path()
	good, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	for what, content := range map[string]string{
		"unreadable": "{",
		"newer":      strings.Replace(string(good), `"schemaVersion": 1`, `"schemaVersion": 2`, 1),
	} {
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		stays(what)
	}
	if err := os.WriteFile(file, good, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(configDir(), 0o500); err != nil {
		t.Fatal(err)
	}
	stays("read only")
	if err := os.Chmod(configDir(), 0o700); err != nil || !record(keep) {
		t.Fatalf("the record is gone, or %v", err)
	}

	// One that is gone already, with a secret saved at the same moment.
	if err := catalog().Delete(keep); err != nil {
		t.Fatal(err)
	}
	if reason := app.DeleteConnection(keep, nil); reason != "" || itemsOf(t, keep) != 0 {
		t.Errorf("already deleted: reason %q, %d items", reason, itemsOf(t, keep))
	}
}

func TestValidateConnection(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	app := &App{}
	key := sshconn.Connection{Host: "h", Auth: sshconn.AuthKey, KeyFile: "~/key"}
	if got := app.ValidateConnection(key); !got.KeyMissing || got.FieldErrors == nil || len(got.FieldErrors) != 0 {
		t.Errorf("missing key: %+v", got)
	}
	if err := os.WriteFile(filepath.Join(home, "key"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := app.ValidateConnection(key); got.KeyMissing {
		t.Errorf("key there: %+v", got)
	}
	key.KeyFile = "%h"
	if got := app.ValidateConnection(key); got.KeyMissing || got.FieldErrors["keyFile"] == "" {
		t.Errorf("bad path: %+v", got)
	}
}

func TestChooseKeyFile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	var opts wailsruntime.OpenDialogOptions
	pick, pickErr := "", error(nil)
	app := &App{ctx: context.Background(), openFileDialogFunc: func(_ context.Context, o wailsruntime.OpenDialogOptions) (string, error) {
		opts = o
		return pick, pickErr
	}}
	// No ~/.ssh yet: the panel refuses a folder that isn't there.
	if got := app.ChooseKeyFile(); got != "" || opts.DefaultDirectory != home {
		t.Errorf("cancel: %q, folder %q", got, opts.DefaultDirectory)
	}
	if err := os.Mkdir(filepath.Join(home, ".ssh"), 0o700); err != nil {
		t.Fatal(err)
	}
	for picked, want := range map[string]string{
		filepath.Join(home, ".ssh", "id"): "~/.ssh/id",
		"/Volumes/k/id":                   "/Volumes/k/id",
		home + "-other/id":                home + "-other/id",
		"":                                "",
	} {
		pick = picked
		if got := app.ChooseKeyFile(); got != want {
			t.Errorf("%q: %q, want %q", picked, got, want)
		}
	}
	if opts.DefaultDirectory != filepath.Join(home, ".ssh") || !opts.ShowHiddenFiles {
		t.Errorf("panel %+v", opts)
	}
	pick, pickErr = "/x", errors.New("no panel")
	if got := app.ChooseKeyFile(); got != "" {
		t.Errorf("error: %q", got)
	}
}

// Phase 29 (CRED-02): the app reads and answers the question to save. It never
// throws.
func TestSSHSaveQuestion_Binding(t *testing.T) {
	const health = "GET /health"
	current := shareRoute{body: fmt.Sprintf(`{"status":"ok","api":%d}`, daemon.SignInAPI)}
	read, answer := "GET /sessions/s1/ssh-question", "PUT /sessions/s1/ssh-question"

	app, _ := fakeShareDaemon(t, map[string]shareRoute{
		health: current,
		read:   {body: `{"id":"q1","kinds":["password","passphrase"],"replace":["password"]}`},
		answer: {body: `{"outcome":"locked"}`},
	})
	got := app.SSHSaveQuestion("s1", false)
	want := &SSHQuestion{ID: "q1", Kinds: []string{"password", "passphrase"}, Replace: []string{"password"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("question %+v, want %+v", got, want)
	}
	if out := app.AnswerSSHSave("s1", false, "q1", "save"); out != "locked" {
		t.Errorf("outcome %q", out)
	}

	app, _ = fakeShareDaemon(t, map[string]shareRoute{health: current, read: {status: http.StatusNoContent}, answer: {status: http.StatusBadRequest}})
	if got := app.SSHSaveQuestion("s1", false); got != nil {
		t.Errorf("no question reads as %+v", got)
	}
	if out := app.AnswerSSHSave("s1", false, "q1", "save"); out != "failed" {
		t.Errorf("a refused answer: %q", out)
	}

	// A service from before the upgrade is not asked.
	app, hits := fakeShareDaemon(t, map[string]shareRoute{health: {body: fmt.Sprintf(`{"status":"ok","api":%d}`, daemon.SignInAPI-1)}})
	if app.SSHSaveQuestion("s1", false) != nil || app.AnswerSSHSave("s1", false, "q1", "save") != "failed" {
		t.Error("an old service answered")
	}
	if slices.ContainsFunc(*hits, func(h string) bool { return h != health }) {
		t.Errorf("asked an old service: %v", *hits)
	}

	// A session on another Mac goes through this Mac's service.
	const peer = "POST /peers/ssh-question"
	app, _ = fakeShareDaemon(t, map[string]shareRoute{health: current, peer: {body: `{"question":{"id":"q2","kinds":["password"]},"outcome":"saved"}`}})
	if got := app.SSHSaveQuestion("s1", true); got == nil || got.ID != "q2" {
		t.Errorf("the other Mac's question %+v", got)
	}
	if out := app.AnswerSSHSave("s1", true, "q2", "save"); out != "saved" {
		t.Errorf("outcome %q", out)
	}
	app, _ = fakeShareDaemon(t, map[string]shareRoute{health: current})
	if app.SSHSaveQuestion("s1", true) != nil || app.AnswerSSHSave("s1", true, "q2", "save") != "unreachable" {
		t.Error("a service without the route: want nothing and unreachable")
	}

	for name, app := range map[string]*App{"no client": {}, "service gone": {client: daemon.NewDaemonClient(respawnHome(t))}} {
		if app.SSHSaveQuestion("s1", false) != nil || app.AnswerSSHSave("s1", false, "q1", "save") != "failed" {
			t.Errorf("%s: want nothing and failed", name)
		}
		if app.SSHSaveQuestion("s1", true) != nil || app.AnswerSSHSave("s1", true, "q1", "save") != "unreachable" {
			t.Errorf("%s: want nothing and unreachable", name)
		}
	}
}
