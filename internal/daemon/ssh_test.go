package daemon

// Phase 28: POST /ssh-sessions. Every ssh here runs against a server on
// 127.0.0.1 with scratch files (testutil.ScratchSSH).

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/scottkw/portty/internal/pty"
	"github.com/scottkw/portty/internal/relay"
	"github.com/scottkw/portty/internal/testutil"
)

// createSSH opens a session to the alias "box".
func createSSH(t *testing.T, client *DaemonClient) string {
	t.Helper()
	id, err := client.CreateSSHSession(SSHSessionRequest{Alias: "box", Name: "My box", Cols: 200, Rows: 24})
	if err != nil {
		t.Fatalf("CreateSSHSession: %v", err)
	}
	return id
}

// waitOutput waits until the session's output holds want.
func waitOutput(t *testing.T, client *DaemonClient, id, want string) {
	t.Helper()
	var got string
	testutil.WaitFor(t, 15*time.Second, func() bool {
		lines, err := client.GetSessionTailLines(id, 50)
		got = strings.Join(lines, "\n")
		return err == nil && strings.Contains(got, want)
	}, "no %q in the session's output", want)
}

func TestSSHSession_BadAliasStartsNothing(t *testing.T) {
	testutil.ScratchSSH(t, "")
	api, client, _ := testDaemon(t)
	for _, alias := range []string{
		"-oProxyCommand=x", "a b", "a;b", "a@b", "ssh://a", "a*", "", "a\nb", strings.Repeat("a", 256),
	} {
		_, err := client.CreateSSHSession(SSHSessionRequest{Alias: alias, Name: "n"})
		var e *SSHSessionError
		if !errors.As(err, &e) || e.Code != SSHErrInvalid {
			t.Errorf("alias %q: err = %v, want %s", alias, err, SSHErrInvalid)
		}
	}
	for _, body := range []string{`{"alias":"a b"}`, `{`} {
		rec := httptest.NewRecorder()
		api.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/ssh-sessions", strings.NewReader(body)))
		if rec.Code != http.StatusBadRequest {
			t.Errorf("body %s: status %d, want 400", body, rec.Code)
		}
	}
	if got := api.engine.backend.(*pty.NativePTYBackend).List(); len(got) != 0 {
		t.Errorf("%d processes started", len(got))
	}
	if got := api.engine.ListSessions(); len(got) != 0 {
		t.Errorf("sessions = %+v, want none", got)
	}
}

// recordingBackend notes what each session was started with.
type recordingBackend struct {
	pty.SessionBackend
	reqs []pty.CreateRequest
}

func (b *recordingBackend) Create(ctx context.Context, req pty.CreateRequest) (*pty.Session, error) {
	b.reqs = append(b.reqs, req)
	return b.SessionBackend.Create(ctx, req)
}

// The command is this build's supervisor and nothing else: no shell, so no
// command string a request could add to, and nothing that unlocks the hub.
func TestSSHSession_CommandIsSupervisor(t *testing.T) {
	testutil.ScratchLogin(t, testutil.SSHDOptions{Greeting: "ready\r\n"})
	api, client, _ := testDaemon(t)
	rec := &recordingBackend{SessionBackend: api.engine.backend}
	api.engine.backend = rec
	id := createSSH(t, client)
	waitOutput(t, client, id, "ready")

	want, err := cliExecutable()
	if err != nil {
		t.Fatal(err)
	}
	if len(rec.reqs) != 1 {
		t.Fatalf("%d processes started, want 1", len(rec.reqs))
	}
	req := rec.reqs[0]
	if req.CLI != want {
		t.Errorf("command %q, want %q", req.CLI, want)
	}
	if n := len(req.Args); n < 3 || req.Args[0] != "ssh-run" || !slices.Equal(req.Args[n-2:], []string{"--", "box"}) {
		t.Errorf("args %q, want ssh-run … -- box", req.Args)
	}
	if home, _ := os.UserHomeDir(); req.WorkDir != home {
		t.Errorf("work dir %q, want the home folder %q", req.WorkDir, home)
	}
	if slices.ContainsFunc(req.Env, func(e string) bool { return strings.HasPrefix(e, "ZDOTDIR=") }) {
		t.Errorf("an SSH session got the zsh environment: %q", req.Env)
	}
}

// What a server prints opens nothing on this Mac.
func TestSSHSession_Locked(t *testing.T) {
	const port = 8000
	url := fmt.Sprintf("http://localhost:%d/", port)
	srv, dir := testutil.ScratchLogin(t, testutil.SSHDOptions{Greeting: "ready\r\n"})
	file := filepath.Join(dir, "printed.txt")
	if err := os.WriteFile(file, []byte("x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	api, client, _ := testDaemon(t)

	sshID := createSSH(t, client)
	waitOutput(t, client, sshID, "ready")
	srv.Print(url + "\r\n" + file + "\r\n")

	api.engine.SetSpawnCommandForTest("/bin/sh", []string{"-c", "printf '%s\\n' '" + url + "' '" + file + "'; exec /bin/cat"})
	shellID, err := client.CreateSession("shell", "", 200, 24)
	if err != nil {
		t.Fatal(err)
	}

	for id, want := range map[string]bool{sshID: false, shellID: true} {
		waitOutput(t, client, id, file)
		hub, ok := api.engine.manager.Get(id)
		if !ok {
			t.Fatal("no hub")
		}
		sub := &relay.Subscriber{Msgs: make(chan []byte, 256), CloseSlow: func() {}}
		hub.Join(sub, 0, false)
		if got := hub.PortPrinted(port); got != want {
			t.Errorf("shell %v: PortPrinted = %v", want, got)
		}
		if got := hub.PathClick(sub, []byte(file)); got != want {
			t.Errorf("shell %v: PathClick = %v", want, got)
		}
		hub.Unsubscribe(sub)
	}
}

// The route creates processes, so it is on the owner-only socket and nowhere
// else.
func TestSSHSession_SocketOnly(t *testing.T) {
	testutil.ScratchSSH(t, "")
	api, client := shareTestDaemon(t)
	resp := mustShare(t, client, newShareSession(t, client))
	const body = `{"alias":"box","name":"box"}`

	rec := httptest.NewRecorder()
	api.RelayHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/ssh-sessions", strings.NewReader(body)))
	if rec.Code != http.StatusNotFound {
		t.Errorf("relay handler: %d, want 404", rec.Code)
	}

	// The share server's "GET /" catch-all answers 405 to a POST of any path it
	// doesn't serve, so "not served" means: the same as a made-up path.
	u, token := linkParts(t, resp.URL)
	status := func(path string) int {
		r, err := insecureNoRedirectClient().Post(u.Scheme+"://"+u.Host+path+"?cap="+token, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		return r.StatusCode
	}
	if got, none := status("/ssh-sessions"), status("/no-such-route"); got != none || (got != http.StatusNotFound && got != http.StatusMethodNotAllowed) {
		t.Errorf("share server: %d, a path it doesn't serve: %d", got, none)
	}
	if n := len(api.engine.ListSessions()); n != 1 {
		t.Errorf("%d sessions, want only the shared one", n)
	}
}

// A daemon without the route is "outdated", whichever way its mux says no.
func TestSSHSessionClient_Errors(t *testing.T) {
	for _, c := range []struct {
		status       int
		body, code   string
		detail       string
		plainFailure bool
	}{
		{status: 404, body: "404 page not found\n", code: SSHErrOutdated},
		{status: 405, body: "Method Not Allowed\n", code: SSHErrOutdated},
		{status: 400, body: `{"error":"invalid_connection","detail":"bad alias"}`, code: SSHErrInvalid, detail: "bad alias"},
		{status: 500, body: "boom", plainFailure: true},
	} {
		client := stubPortDaemon(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(c.status)
			fmt.Fprint(w, c.body)
		}))
		id, err := client.CreateSSHSession(SSHSessionRequest{Alias: "box"})
		var e *SSHSessionError
		switch {
		case id != "" || err == nil:
			t.Errorf("%d: id %q err %v, want a failure", c.status, id, err)
		case c.plainFailure:
			if errors.As(err, &e) {
				t.Errorf("%d: %v, want a plain error", c.status, err)
			}
		case !errors.As(err, &e) || e.Code != c.code || e.Detail != c.detail:
			t.Errorf("%d: %v, want code %s detail %q", c.status, err, c.code, c.detail)
		}
	}
}
