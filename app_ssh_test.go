package main

// Phase 28: the whole chain, from the app's method to a server on 127.0.0.1,
// with nothing faked between them: client, route, engine, PTY, supervisor and
// /usr/bin/ssh with scratch files.

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/scottkw/portty/internal/daemon"
	"github.com/scottkw/portty/internal/relay"
	"github.com/scottkw/portty/internal/sshconn"
	"github.com/scottkw/portty/internal/testutil"
)

const closingLine = "Portty: ssh ended with an error. Press Return to close this tab."

// viewer is a terminal on a session, joined through the relay like a tab.
type viewer struct {
	t    *testing.T
	conn *websocket.Conn
	mu   sync.Mutex
	out  strings.Builder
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
			if len(b) > 0 && b[0] == relay.MsgOutput {
				v.mu.Lock()
				v.out.Write(b[1:])
				v.mu.Unlock()
			}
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

	want := ConnectionList{Hosts: []string{"box"}, ConfigStatus: sshconn.ConfigOK}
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
	if want := `{"hosts":[],"configStatus":"none"}`; err != nil || string(b) != want {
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
