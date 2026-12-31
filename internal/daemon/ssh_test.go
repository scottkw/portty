package daemon

// Phase 28: POST /ssh-sessions. Every ssh here runs against a server on
// 127.0.0.1 with scratch files (testutil.ScratchSSH).

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"

	"github.com/scottkw/portty/internal/pty"
	"github.com/scottkw/portty/internal/relay"
	"github.com/scottkw/portty/internal/sshconn"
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

func TestSSHSession_ListCarriesServer(t *testing.T) {
	testutil.ScratchLogin(t, testutil.SSHDOptions{Greeting: "ready\r\n"})
	api, client, _ := testDaemon(t)
	sshID := createSSH(t, client)
	shellID, err := client.CreateSession("shell", "", 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	want := SSHInfo{Alias: "box", Name: "My box", Server: "box"}
	// Renaming the tab leaves what was captured at connect.
	if err := client.RenameSession(sshID, "renamed"); err != nil {
		t.Fatal(err)
	}
	list := listByID(t, client)
	if got := list[sshID].SSH; got == nil || *got != want {
		t.Errorf("ssh session: ssh = %+v, want %+v", got, want)
	}
	if got := list[shellID].SSH; got != nil {
		t.Errorf("shell session: ssh = %+v, want none", got)
	}
	rec := httptest.NewRecorder()
	api.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/sessions/"+shellID, nil))
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), `"ssh"`) {
		t.Errorf("shell session JSON %d %s, want no ssh key", rec.Code, rec.Body)
	}

	if err := client.KillSession(sshID); err != nil {
		t.Fatal(err)
	}
	e := api.engine
	e.mu.RLock()
	defer e.mu.RUnlock()
	_, info := e.sshInfos[sshID]
	_, name := e.tabNames[sshID]
	_, dir := e.sessionWorkDirs[sshID]
	if info || name || dir {
		t.Errorf("after the kill: ssh %v, name %v, dir %v; want none", info, name, dir)
	}
}

func TestSSHSession_HandoffKeepsLockAndServer(t *testing.T) {
	testutil.ScratchLogin(t, testutil.SSHDOptions{Greeting: "ready\r\n"})
	s := newHandoffScene(t, tickScript(false))
	id := createSSH(t, s.client)
	sess, ok := s.old.engine.registry.Get(id)
	if !ok {
		t.Fatal("no session")
	}
	s.mu.Lock()
	s.extraPids = append(s.extraPids, sess.Pid())
	s.mu.Unlock()
	waitOutput(t, s.client, id, "ready")
	if ok, _ := s.old.engine.setLink(id, sshconn.LinkReport{State: up, Identity: "me@host:22"}); !ok {
		t.Fatal("no session")
	}
	before := listByID(t, s.client)[id]

	n, code := s.takeover(BuildVersion)
	if code != takeoverCommitted {
		t.Fatalf("runTakeover = %d, want 0 (events %v)", code, s.events)
	}
	s.waitExit(s.oldExits, "old daemon", 0)

	list := listByID(t, NewDaemonClient(s.socket))
	got := list[id]
	if got.State != "running" || got.Name != before.Name || got.SSH == nil || before.SSH == nil || *got.SSH != *before.SSH {
		t.Errorf("after = %+v (%+v), before %+v (%+v)", got, got.SSH, before, before.SSH)
	}
	// The new service still knows the server a share was made for.
	for identity, want := range map[string]bool{"me@host:22": false, "me@host:2222": true} {
		if _, moved := n.engine.setLink(id, sshconn.LinkReport{State: connecting, Identity: identity}); moved != want {
			t.Errorf("reconnect to %s: moved = %v", identity, moved)
		}
		n.engine.setLink(id, sshconn.LinkReport{State: up, Identity: "me@host:22"})
	}
	if list[s.ids[0]].SSH != nil {
		t.Errorf("the shell session got ssh data: %+v", list[s.ids[0]].SSH)
	}
	for sid, want := range map[string]bool{id: false, s.ids[0]: true} {
		hub, ok := n.engine.manager.Get(sid)
		if !ok {
			t.Fatal("no hub after the handoff")
		}
		if unlocked(hub) != want {
			t.Errorf("session %s: unlocked = %v, want %v", sid, !want, want)
		}
	}
}

// A server's name stays on this Mac: what the share server lists holds the
// session name only.
func TestSSHSession_SharedListHasNoServer(t *testing.T) {
	const alias = "zz-private-server"
	testutil.ScratchSSH(t, fmt.Sprintf("Host %s\n  HostName 127.0.0.1\n  Port 1\n", alias))
	api, client := shareTestDaemon(t)
	id, err := client.CreateSSHSession(SSHSessionRequest{Alias: alias, Name: "office tab"})
	if err != nil {
		t.Fatal(err)
	}
	waitOutput(t, client, id, "Press Return") // held, so it stays running
	u, token := linkParts(t, mustShare(t, client, id).URL)
	for _, path := range []string{"/api/sessions", "/api/sessions/" + id + "/info", "/api/sessions/meta"} {
		r, err := insecureNoRedirectClient().Get(u.Scheme + "://" + u.Host + path + "?cap=" + token)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(r.Body)
		r.Body.Close()
		if r.StatusCode != http.StatusOK || !strings.Contains(string(body), "office tab") {
			t.Errorf("%s = %d %s, want the shared session", path, r.StatusCode, body)
		}
		if strings.Contains(string(body), alias) || strings.Contains(string(body), `"ssh"`) {
			t.Errorf("%s names the server: %s", path, body)
		}
	}
	if len(api.engine.ListSessions()) != 1 {
		t.Error("want one session")
	}
}

// saveConnection stores c where the daemon reads it (the test's temp HOME).
func saveConnection(t *testing.T, c sshconn.Connection) string {
	t.Helper()
	if c.Auth == "" {
		c.Auth = sshconn.AuthAuto
	}
	id, err := sshconn.OpenCatalog(daemonConfigDir()).Save(c, nil)
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	return id
}

func createSaved(t *testing.T, client *DaemonClient, connectionID, name string) string {
	t.Helper()
	id, err := client.CreateSSHSession(SSHSessionRequest{ConnectionID: connectionID, Name: name, Cols: 200, Rows: 24})
	if err != nil {
		t.Fatalf("CreateSSHSession: %v", err)
	}
	return id
}

// typeInto writes keys to the session's terminal.
func typeInto(t *testing.T, api *API, id, keys string) {
	t.Helper()
	sess, ok := api.engine.registry.Get(id)
	if !ok {
		t.Fatal("no session")
	}
	if _, err := sess.Write([]byte(keys)); err != nil {
		t.Fatalf("type: %v", err)
	}
}

// writeScratch writes one file of the scratch ssh folder.
func writeScratch(t *testing.T, dir, name, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// scratchServer starts a server a connection to 127.0.0.1 reaches: its host key
// is known, and config names the scratch key "cfg", which it accepts.
func scratchServer(t *testing.T, o testutil.SSHDOptions, config func(srv *testutil.SSHD, key string) string) (*testutil.SSHD, string, ssh.PublicKey) {
	t.Helper()
	dir := testutil.ScratchSSH(t, "")
	key := filepath.Join(dir, "cfg")
	pub := testutil.NewSSHKeyFile(t, key)
	o.AuthorizedKeys = append(o.AuthorizedKeys, pub)
	srv := testutil.StartSSHD(t, o)
	writeScratch(t, dir, "known_hosts", srv.KnownHostsLine(srv.HostKey))
	text := "Host 127.0.0.1\n  IdentityFile " + key + "\n"
	if config != nil {
		text = config(srv, key)
	}
	writeScratch(t, dir, "config", text)
	return srv, dir, pub
}

func TestSSHSession_SavedConnection(t *testing.T) {
	srv, _, _ := scratchServer(t, testutil.SSHDOptions{Greeting: "ready\r\n"}, nil)
	api, client, _ := testDaemon(t)
	conn := saveConnection(t, sshconn.Connection{Host: "127.0.0.1", Port: strconv.Itoa(srv.Port), User: "tester"})

	// The tab's name may differ from the connection's.
	id := createSaved(t, client, conn, "tester@127.0.0.1 2")
	waitOutput(t, client, id, "ready")
	waitOutput(t, client, id, fmt.Sprintf("Connecting to tester@127.0.0.1 port %d…", srv.Port))
	if u := srv.User(); u != "tester" {
		t.Errorf("signed in as %q", u)
	}
	want := SSHInfo{ConnectionID: conn, Name: "tester@127.0.0.1", Server: "tester@127.0.0.1"}
	got := listByID(t, client)[id]
	if got.SSH == nil || *got.SSH != want || got.Name != "tester@127.0.0.1 2" {
		t.Errorf("session %q %+v, want %+v", got.Name, got.SSH, want)
	}

	named := saveConnection(t, sshconn.Connection{Name: "Office", Host: "127.0.0.1", Port: strconv.Itoa(srv.Port), User: "tester"})
	namedID := createSaved(t, client, named, "")
	got = listByID(t, client)[namedID]
	if got.SSH == nil || got.SSH.Name != "Office" || got.Name != "Office" || got.SSH.Server != "tester@127.0.0.1" {
		t.Errorf("named: %q %+v", got.Name, got.SSH)
	}
	if n := len(api.engine.ListSessions()); n != 2 {
		t.Errorf("%d sessions", n)
	}
}

// CONN-04: the config applies to a saved connection whose host matches, and
// what the user typed wins. Checked by what the server saw.
func TestSSHSession_ConfigOptionsApply(t *testing.T) {
	srv, _, _ := scratchServer(t, testutil.SSHDOptions{Greeting: "ready\r\n"}, func(s *testutil.SSHD, key string) string {
		block := func(name string, port int) string {
			return fmt.Sprintf("Host %s\n  HostName 127.0.0.1\n  Port %d\n  User cfguser\n  SetEnv PORTTY_MARK=%s\n  IdentityFile %s\n", name, port, name, key)
		}
		return block("cfgbox", s.Port) + block("overbox", 1)
	})
	_, client, _ := testDaemon(t)

	waitOutput(t, client, createSaved(t, client, saveConnection(t, sshconn.Connection{Host: "cfgbox"}), ""), "ready")
	if u, env := srv.User(), srv.Env(); u != "cfguser" || !slices.Contains(env, "PORTTY_MARK=cfgbox") {
		t.Errorf("port and user empty: user %q, env %q; want the config's", u, env)
	}

	typed := saveConnection(t, sshconn.Connection{Host: "overbox", Port: strconv.Itoa(srv.Port), User: "typed"})
	waitOutput(t, client, createSaved(t, client, typed, ""), "ready")
	if u, env := srv.User(), srv.Env(); u != "typed" || !slices.Contains(env, "PORTTY_MARK=overbox") {
		t.Errorf("typed port and user: user %q, env %q; want the typed ones and the config's SetEnv", u, env)
	}
}

// countingAgent notes that ssh asked it for its keys.
type countingAgent struct {
	agent.Agent
	lists atomic.Int32
}

func (a *countingAgent) List() ([]*agent.Key, error) {
	a.lists.Add(1)
	return a.Agent.List()
}

// scratchAgent runs an agent holding one new key on a socket in dir.
func scratchAgent(t *testing.T, dir string) (*countingAgent, ssh.PublicKey) {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	a := &countingAgent{Agent: agent.NewKeyring()}
	if err := a.Add(agent.AddedKey{PrivateKey: priv}); err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	// The supervisor keeps only a socket inside the resolved scratch folder.
	dir, err = filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	sock := filepath.Join(dir, "a")
	l, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				defer c.Close()
				_ = agent.ServeAgent(a, c)
			}()
		}
	}()
	t.Cleanup(func() { _ = l.Close(); wg.Wait() })
	t.Setenv("SSH_AUTH_SOCK", sock)
	return a, signer.PublicKey()
}

func TestSSHSession_KeyFile(t *testing.T) {
	// A unix socket path holds about 100 bytes; the usual temp folder is too long.
	short, err := os.MkdirTemp("/tmp", "pk")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(short) })
	t.Setenv("TMPDIR", short)

	srv, dir, cfgPub := scratchServer(t, testutil.SSHDOptions{Greeting: "ready\r\n"}, nil)
	chosen := filepath.Join(dir, "chosen")
	chosenPub := testutil.NewSSHKeyFile(t, chosen) // not authorized, so ssh goes on to the others
	keys, agentPub := scratchAgent(t, dir)
	api, client, _ := testDaemon(t)
	connect := func(keyFile string) (string, error) {
		conn := saveConnection(t, sshconn.Connection{Host: "127.0.0.1", Port: strconv.Itoa(srv.Port), User: "tester", Auth: sshconn.AuthKey, KeyFile: keyFile})
		return client.CreateSSHSession(SSHSessionRequest{ConnectionID: conn, Cols: 200, Rows: 24})
	}

	id, err := connect(chosen)
	if err != nil {
		t.Fatal(err)
	}
	waitOutput(t, client, id, "ready")
	offered := srv.OfferedKeys()
	marshal := func(k ssh.PublicKey) string { return string(k.Marshal()) }
	if len(offered) != 2 || marshal(offered[0]) != marshal(chosenPub) || marshal(offered[1]) != marshal(cfgPub) {
		t.Errorf("%d keys offered, want the chosen one, then the config's", len(offered))
	}
	if slices.ContainsFunc(offered, func(k ssh.PublicKey) bool { return marshal(k) == marshal(agentPub) }) {
		t.Error("another key of the agent was offered")
	}
	if keys.lists.Load() == 0 {
		t.Error("ssh never asked the agent, so the check above proves nothing")
	}

	rec := &recordingBackend{SessionBackend: api.engine.backend}
	api.engine.backend = rec
	for _, path := range []string{filepath.Join(dir, "nope"), dir, "~/nope"} {
		_, err := connect(path)
		var e *SSHSessionError
		if !errors.As(err, &e) || e.Code != SSHErrKeyMissing || e.Detail != path {
			t.Errorf("%s: %v, want %s with the path as saved", path, err, SSHErrKeyMissing)
		}
	}
	if len(rec.reqs) != 0 || len(api.engine.ListSessions()) != 1 {
		t.Errorf("a missing key started something: %d processes, %d sessions", len(rec.reqs), len(api.engine.ListSessions()))
	}
}

func TestSSHSession_PasswordOnly(t *testing.T) {
	for name, c := range map[string]struct {
		o              testutil.SSHDOptions
		prompt, answer string
	}{
		"password":             {testutil.SSHDOptions{Password: "s3cret"}, "password:", "s3cret"},
		"keyboard-interactive": {testutil.SSHDOptions{Question: "Code: ", Answer: "123456"}, "Code:", "123456"},
	} {
		t.Run(name, func(t *testing.T) {
			c.o.Greeting = "ready\r\n"
			// The config names a key the server would take.
			srv, _, _ := scratchServer(t, c.o, nil)
			api, client, _ := testDaemon(t)
			conn := saveConnection(t, sshconn.Connection{Host: "127.0.0.1", Port: strconv.Itoa(srv.Port), User: "tester", Auth: sshconn.AuthPassword})
			id := createSaved(t, client, conn, "")
			waitOutput(t, client, id, c.prompt)
			typeInto(t, api, id, c.answer+"\r")
			waitOutput(t, client, id, "ready")
			if n := len(srv.OfferedKeys()); n != 0 {
				t.Errorf("%d public keys offered", n)
			}
		})
	}
}

func TestSSHSession_SavedRefused(t *testing.T) {
	testutil.ScratchSSH(t, "")
	api, client, _ := testDaemon(t)
	rec := &recordingBackend{SessionBackend: api.engine.backend}
	api.engine.backend = rec
	refused := func(name, connectionID, code string) {
		t.Helper()
		_, err := client.CreateSSHSession(SSHSessionRequest{ConnectionID: connectionID, Name: "n"})
		var e *SSHSessionError
		if !errors.As(err, &e) || e.Code != code {
			t.Errorf("%s: %v, want %s", name, err, code)
		}
	}
	refused("unknown", "nope", SSHErrNotFound)
	gone := saveConnection(t, sshconn.Connection{Host: "127.0.0.1", Port: "1"})
	if err := sshconn.OpenCatalog(daemonConfigDir()).Delete(gone); err != nil {
		t.Fatal(err)
	}
	refused("deleted", gone, SSHErrNotFound)

	write := func(content string) {
		writeScratch(t, daemonConfigDir(), "connections.json", content)
	}
	write(`{"schemaVersion":1,"connections":{
		"option":{"host":"-oProxyCommand=x"},
		"port":{"host":"127.0.0.1","port":"22"},
		"user":{"host":"127.0.0.1","user":"-l"}}}`)
	for _, id := range []string{"option", "port", "user"} {
		refused(id, id, SSHErrInvalid)
	}
	write(`{`)
	refused("unreadable file", "option", SSHErrFailed)

	if len(rec.reqs) != 0 || len(api.engine.ListSessions()) != 0 {
		t.Errorf("started %d processes, %d sessions", len(rec.reqs), len(api.engine.ListSessions()))
	}
}

func TestSSHSession_OneReference(t *testing.T) {
	testutil.ScratchSSH(t, "")
	api, client, _ := testDaemon(t)
	conn := saveConnection(t, sshconn.Connection{Host: "127.0.0.1", Port: "1"})
	for name, req := range map[string]SSHSessionRequest{
		"both":    {Alias: "box", ConnectionID: conn, Name: "n"},
		"neither": {Name: "n"},
	} {
		_, err := client.CreateSSHSession(req)
		var e *SSHSessionError
		if !errors.As(err, &e) || e.Code != SSHErrInvalid {
			t.Errorf("%s: %v, want %s", name, err, SSHErrInvalid)
		}
	}
	if len(api.engine.ListSessions()) != 0 {
		t.Error("a session started")
	}
}

// What is typed at ssh's questions is in no log and not in the session's
// history (CRED-01).
func TestSignIn_NoSecretsAnywhere(t *testing.T) {
	const password, passphrase, code = "pw-7Qk2-secret", "phrase-9Lm4-secret", "480913"
	const question = "Verification code: "
	logs := captureDiag(t)
	dir := testutil.ScratchSSH(t, "")
	key := filepath.Join(dir, "locked")
	pub := testutil.NewSSHKeyFileWithPassphrase(t, key, passphrase)
	greet := "ready\r\n"
	servers := map[string]*testutil.SSHD{
		"pw":   testutil.StartSSHD(t, testutil.SSHDOptions{Greeting: greet, Password: password}),
		"key":  testutil.StartSSHD(t, testutil.SSHDOptions{Greeting: greet, AuthorizedKeys: []ssh.PublicKey{pub}}),
		"code": testutil.StartSSHD(t, testutil.SSHDOptions{Greeting: greet, Question: question, Answer: code}),
	}
	var config, known strings.Builder
	for alias, srv := range servers {
		config.WriteString(srv.Alias(alias))
		if alias == "key" {
			config.WriteString("  IdentityFile " + key + "\n")
		}
		known.WriteString(srv.KnownHostsLine(srv.HostKey))
	}
	writeScratch(t, dir, "config", config.String())
	writeScratch(t, dir, "known_hosts", known.String())
	api, client, _ := testDaemon(t)

	for alias, c := range map[string]struct{ prompt, secret string }{
		"pw":   {"password:", password},
		"key":  {"Enter passphrase for key", passphrase},
		"code": {question, code},
	} {
		id, err := client.CreateSSHSession(SSHSessionRequest{Alias: alias, Cols: 200, Rows: 24})
		if err != nil {
			t.Fatalf("%s: %v", alias, err)
		}
		waitOutput(t, client, id, c.prompt)
		typeInto(t, api, id, c.secret+"\r")
		waitOutput(t, client, id, "ready") // so the secret was typed and accepted

		hub, ok := api.engine.manager.Get(id)
		if !ok {
			t.Fatal("no hub")
		}
		sub := &relay.Subscriber{Msgs: make(chan []byte, 256), CloseSlow: func() {}}
		replay := hub.Join(sub, 0, false)
		hub.Unsubscribe(sub)
		var history []byte
		for _, chunk := range replay.Chunks {
			history = append(history, chunk...)
		}
		if !strings.Contains(string(history), "ready") {
			t.Fatalf("%s: the replay is not the session's output: %q", alias, history)
		}
		for _, secret := range []string{password, passphrase, code} {
			if strings.Contains(string(history), secret) {
				t.Errorf("%s: the history holds %q", alias, secret)
			}
		}
	}
	for _, secret := range []string{password, passphrase, code} {
		if strings.Contains(string(logs.bytes()), secret) {
			t.Errorf("the log holds %q", secret)
		}
	}
}

// Phase 29 (SSHT-06, SSHT-07): the link state from the supervisor to every
// viewer, and Reconnect back.

// linkFront stands between a supervisor and its daemon and notes each request.
// answer, when set, may take one over.
type linkFront struct {
	path string
	mu   sync.Mutex
	got  []string // "PUT lost", or method and path for another route
}

func newLinkFront(t *testing.T, to string, answer func(w http.ResponseWriter, r *http.Request, seen []string) bool) *linkFront {
	t.Helper()
	f := &linkFront{path: shortSocketPath(t, "front.sock")}
	proxy := &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) { r.Out.URL.Scheme, r.Out.URL.Host = "http", "daemon" },
		Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", to)
		}},
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		r.Body = io.NopCloser(bytes.NewReader(body))
		note := r.Method + " " + r.URL.Path
		if strings.HasSuffix(r.URL.Path, "/link") {
			var report sshconn.LinkReport
			_ = json.Unmarshal(body, &report)
			note = "PUT " + report.State
		}
		f.mu.Lock()
		f.got = append(f.got, note)
		seen := slices.Clone(f.got)
		f.mu.Unlock()
		if answer == nil || !answer(w, r, seen) {
			proxy.ServeHTTP(w, r)
		}
	})}
	l, err := net.Listen("unix", f.path)
	if err != nil {
		t.Fatal(err)
	}
	go srv.Serve(l) //nolint:errcheck // ends with Close
	t.Cleanup(func() { srv.Close() })
	return f
}

func (f *linkFront) seen() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.got)
}

// hangUp drops the request without an answer, as a daemon that exits does.
func hangUp(t *testing.T, w http.ResponseWriter) {
	conn, _, err := w.(http.Hijacker).Hijack()
	if err != nil {
		t.Error(err)
		return
	}
	conn.Close()
}

// linkViewer is one viewer's socket: the link states it was told, in order.
type linkViewer struct {
	t     *testing.T
	conn  *websocket.Conn
	mu    sync.Mutex
	links []string
	pongs int
	ended error // why the socket closed
}

func dialLink(t *testing.T, url string, opts *websocket.DialOptions) *linkViewer {
	t.Helper()
	conn, _, err := websocket.Dial(context.Background(), url, opts)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	conn.SetReadLimit(1 << 20)
	v := &linkViewer{t: t, conn: conn}
	t.Cleanup(func() { conn.CloseNow() })
	go func() {
		for {
			_, msg, err := conn.Read(context.Background())
			if err != nil {
				v.mu.Lock()
				v.ended = err
				v.mu.Unlock()
				return
			}
			typ, payload, err := relay.ParseFrame(msg)
			if err != nil {
				continue
			}
			var m relay.MetaPayload
			v.mu.Lock()
			switch {
			case typ == relay.MsgMeta && json.Unmarshal(payload, &m) == nil && m.Link != nil:
				v.links = append(v.links, *m.Link)
			case typ == relay.MsgPong:
				v.pongs++
			}
			v.mu.Unlock()
		}
	}()
	return v
}

// localViewer is the Mac app's way in: the loopback relay.
func localViewer(t *testing.T, api *API, id string) *linkViewer {
	t.Helper()
	srv := httptest.NewServer(api.RelayHandler())
	t.Cleanup(srv.Close)
	return dialLink(t, "ws"+strings.TrimPrefix(srv.URL, "http")+"/sessions/"+id+"/ws", nil)
}

// shareViewer is a browser's, an iPhone's and another Mac's: the share link.
func shareViewer(t *testing.T, link, id string) *linkViewer {
	t.Helper()
	u, token := linkParts(t, link)
	return dialLink(t, "wss://"+u.Host+"/sessions/"+id+"/ws?cap="+token, &websocket.DialOptions{
		HTTPClient: &http.Client{Transport: insecureNoRedirectClient().Transport},
		HTTPHeader: http.Header{"Origin": {"https://" + u.Host}},
	})
}

func (v *linkViewer) send(frame []byte) {
	v.t.Helper()
	if err := v.conn.Write(context.Background(), websocket.MessageBinary, frame); err != nil {
		v.t.Fatalf("send: %v", err)
	}
}

// press sends a Reconnect request and waits until the host has handled it.
func (v *linkViewer) press() {
	v.t.Helper()
	v.mu.Lock()
	n := v.pongs
	v.mu.Unlock()
	v.send([]byte{relay.MsgReconnect})
	v.send([]byte{relay.MsgPing})
	testutil.WaitFor(v.t, 5*time.Second, func() bool { v.mu.Lock(); defer v.mu.Unlock(); return v.pongs > n }, "no pong")
}

func (v *linkViewer) states() []string {
	v.mu.Lock()
	defer v.mu.Unlock()
	return slices.Clone(v.links)
}

// expect waits until the viewer was told exactly want.
func (v *linkViewer) expect(want ...string) {
	v.t.Helper()
	testutil.WaitFor(v.t, 15*time.Second, func() bool { return len(v.states()) >= len(want) }, "viewer told %q, want %q", v, want)
	if got := v.states(); !slices.Equal(got, want) {
		v.t.Fatalf("viewer told %q, want %q", got, want)
	}
}

func (v *linkViewer) String() string { return fmt.Sprint(v.states()) }

const (
	up         = sshconn.LinkUp
	lost       = sshconn.LinkLost
	connecting = sshconn.LinkConnecting
)

// waitLink waits until the session list shows the link state.
func waitLink(t *testing.T, c *DaemonClient, id, state string) *SSHInfo {
	t.Helper()
	var got *SSHInfo
	testutil.WaitFor(t, 15*time.Second, func() bool {
		got = listByID(t, c)[id].SSH
		return got != nil && got.Link == state
	}, "the list never showed %s", state)
	return got
}

// linkDaemon is a test daemon that shares and that its supervisors report to.
func linkDaemon(t *testing.T) (*API, *DaemonClient, string) {
	t.Helper()
	api, client, sock := testDaemon(t)
	if err := api.BootstrapCapabilityState(); err != nil {
		t.Fatalf("BootstrapCapabilityState: %v", err)
	}
	api.SetShareSeamsForTest(healthyTailnet, loopbackShareServer, noWarm)
	t.Setenv("PORTTY_TEST_DAEMON_SOCKET", sock)
	return api, client, sock
}

// sshTab opens a tab to "box" and waits until it is up.
func sshTab(t *testing.T) (*testutil.SSHD, *API, *DaemonClient, string) {
	t.Helper()
	srv, _ := testutil.ScratchLogin(t, testutil.SSHDOptions{Greeting: "ready\r\n"})
	api, client, _ := linkDaemon(t)
	id := createSSH(t, client)
	waitLink(t, client, id, up)
	return srv, api, client, id
}

func TestSSHLink_EndToEnd(t *testing.T) {
	srv, api, client, id := sshTab(t)
	share := mustShare(t, client, id)
	before := listByID(t, client)[id]
	local, remote := localViewer(t, api, id), shareViewer(t, share.URL, id)
	local.expect(up)
	remote.expect(up)

	typeInto(t, api, id, "drop\r")
	local.expect(up, lost)
	remote.expect(up, lost)
	remote.press()
	local.expect(up, lost, connecting, up)
	remote.expect(up, lost, connecting, up)

	waitCount(t, client, id, "ready", 2)
	if n := srv.Shells(); n != 2 {
		t.Errorf("%d shells, want 2", n)
	}
	after := listByID(t, client)
	if got := after[id]; len(after) != 1 || got.Name != before.Name || got.State != "running" || !got.WebEnabled {
		t.Errorf("sessions %+v, want the one shared %q still", after, before.Name)
	}
	if got, err := client.GetSessionShare(id); err != nil || got.URL != share.URL {
		t.Errorf("share %+v, %v; want %q", got, err, share.URL)
	}
}

func TestSSHLink_TwoPressesAndReturn(t *testing.T) {
	srv, api, client, id := sshTab(t)
	share := mustShare(t, client, id)
	local, remote := localViewer(t, api, id), shareViewer(t, share.URL, id)
	local.expect(up)
	remote.expect(up)
	signIns, typed := srv.AuthAttempts(), ""
	typeInto(t, api, id, "drop\r")
	typed = "drop\r"
	local.expect(up, lost)
	remote.expect(up, lost)

	var wg sync.WaitGroup
	for _, act := range []func(){
		func() { local.send([]byte{relay.MsgReconnect}) },
		func() { remote.send([]byte{relay.MsgReconnect}) },
		func() { local.send(relay.MakeInputFrame([]byte("\r"))) },
	} {
		wg.Add(1)
		go func() { defer wg.Done(); act() }()
	}
	wg.Wait()
	local.expect(up, lost, connecting, up)
	remote.expect(up, lost, connecting, up)
	time.Sleep(time.Second) // a second attempt or a stray Return would show by now
	if got := srv.AuthAttempts(); got != 2*signIns || srv.Accepted() != 2 || srv.Shells() != 2 {
		t.Errorf("%d sign-in attempts (one is %d), %d connections, %d shells; want one more of each",
			got, signIns, srv.Accepted(), srv.Shells())
	}
	if got := srv.Typed(); got != typed {
		t.Errorf("the server got %q, want only %q from before the loss", got, typed)
	}
}

func TestSSHLink_LatePress(t *testing.T) {
	srv, api, client, id := sshTab(t)
	share := mustShare(t, client, id)
	local, remote := localViewer(t, api, id), shareViewer(t, share.URL, id)
	local.expect(up)
	remote.expect(up)

	local.press()
	remote.press()
	time.Sleep(time.Second)
	local.expect(up)
	if srv.Typed() != "" || srv.Accepted() != 1 || listByID(t, client)[id].State != "running" {
		t.Errorf("typed %q, %d connections", srv.Typed(), srv.Accepted())
	}
}

func TestSSHLink_ListFollows(t *testing.T) {
	srv, _, _ := scratchServer(t, testutil.SSHDOptions{Greeting: "ready\r\n"}, nil)
	api, client, _ := linkDaemon(t) // first: it moves the config folder
	record := sshconn.Connection{Host: "127.0.0.1", User: "tester", Port: strconv.Itoa(srv.Port)}
	record.ID = saveConnection(t, record)
	record.Auth = sshconn.AuthAuto
	id := createSaved(t, client, record.ID, "list")
	if got := waitLink(t, client, id, up); got.Server != "tester@127.0.0.1" {
		t.Errorf("server %q", got.Server)
	}
	viewer := localViewer(t, api, id)
	viewer.expect(up)
	typeInto(t, api, id, "drop\r")
	viewer.expect(up, lost)
	if got := waitLink(t, client, id, lost); got.Server != "tester@127.0.0.1" {
		t.Errorf("server %q", got.Server)
	}

	record.User = "second"
	saveConnection(t, record)
	viewer.press()
	viewer.expect(up, lost, connecting, up)
	if got := waitLink(t, client, id, up); got.Server != "second@127.0.0.1" || srv.User() != "second" {
		t.Errorf("after the edit: list %q, server saw %q", got.Server, srv.User())
	}
}

// Sharing goes no further than the server it was turned on for. Here only the
// port changes, so the name the tab shows stays the same.
func TestSSHLink_ShareEndsAtAnotherServer(t *testing.T) {
	first, dir, pub := scratchServer(t, testutil.SSHDOptions{Greeting: "ready\r\n"}, nil)
	other := testutil.StartSSHD(t, testutil.SSHDOptions{Greeting: "ready\r\n", AuthorizedKeys: []ssh.PublicKey{pub}})
	writeScratch(t, dir, "known_hosts", first.KnownHostsLine(first.HostKey)+other.KnownHostsLine(other.HostKey))
	api, client, sock := linkDaemon(t)

	// Holds back the second word of a reconnect, the one with the evaluated server.
	held, release := make(chan struct{}), make(chan struct{})
	front := newLinkFront(t, sock, func(_ http.ResponseWriter, _ *http.Request, seen []string) bool {
		if n := len(seen); n >= 2 && seen[n-1] == "PUT connecting" && seen[n-2] == "PUT connecting" {
			close(held)
			<-release
		}
		return false
	})
	t.Setenv("PORTTY_TEST_DAEMON_SOCKET", front.path)

	record := sshconn.Connection{Host: "127.0.0.1", User: "tester", Port: strconv.Itoa(first.Port)}
	record.ID = saveConnection(t, record)
	id := createSaved(t, client, record.ID, "edited")
	waitLink(t, client, id, up)
	share := mustShare(t, client, id)
	local, remote, second := localViewer(t, api, id), shareViewer(t, share.URL, id), shareViewer(t, share.URL, id)
	for _, v := range []*linkViewer{local, remote, second} {
		v.expect(up)
	}
	typeInto(t, api, id, "drop\r")
	remote.expect(up, lost)

	record.Port = strconv.Itoa(other.Port)
	saveConnection(t, record)
	remote.press()
	<-held
	time.Sleep(300 * time.Millisecond)
	if n := other.Accepted(); n != 0 {
		t.Errorf("%d connections before the service heard of the server", n)
	}
	close(release)

	for _, v := range []*linkViewer{remote, second} {
		testutil.WaitFor(t, 5*time.Second, func() bool { v.mu.Lock(); defer v.mu.Unlock(); return v.ended != nil }, "a viewer of the share stayed")
		var ce websocket.CloseError
		if !errors.As(v.ended, &ce) || ce.Reason != relay.CloseReasonShareStopped {
			t.Errorf("viewer ended with %v", v.ended)
		}
		if slices.Contains(v.states()[1:], up) {
			t.Errorf("a viewer was told %q", v)
		}
	}
	local.expect(up, lost, connecting, up)
	if other.Shells() != 1 {
		t.Errorf("%d shells on the other server, want 1", other.Shells())
	}
	got := listByID(t, client)[id]
	if got.WebEnabled || got.State != "running" || !got.SSH.ShareStopped {
		t.Errorf("after: %+v, ssh %+v; want it running, not shared, with the reason", got, got.SSH)
	}

	if again := mustShare(t, client, id); again.URL == share.URL {
		t.Error("the old link works again")
	}
	if got := listByID(t, client)[id]; !got.WebEnabled || got.SSH.ShareStopped {
		t.Errorf("shared again: %+v, ssh %+v", got, got.SSH)
	}
}

// What a report means for the share, as the service has decided it by the time
// it answers: ssh starts after that. An empty identity is an older build's.
func TestSSHLink_ShareByReports(t *testing.T) {
	testutil.ScratchSSH(t, "Host box\n  HostName 127.0.0.1\n  Port 1\n")
	api, client, _ := linkDaemon(t)
	const a, b = "me@host:22", "me@host:2222"
	type report = sshconn.LinkReport
	for _, c := range []struct {
		name    string
		reports []report
		shared  bool
	}{
		{"shared before the first sign-in", []report{{State: up, Identity: a}}, true},
		{"the same server", []report{{State: up, Identity: a}, {State: lost}, {State: connecting, Server: "me@host"}, {State: connecting, Identity: a}, {State: up, Identity: a}}, true},
		{"the same server under another name", []report{{State: up, Identity: a}, {State: lost}, {State: connecting, Server: "alias"}, {State: connecting, Server: "alias", Identity: a}}, true},
		{"another port", []report{{State: up, Identity: a}, {State: lost}, {State: connecting, Server: "me@host"}, {State: connecting, Server: "me@host", Identity: b}}, false},
		{"the word before ssh got lost", []report{{State: up, Identity: a}, {State: lost}, {State: up, Identity: b}}, false},
		{"signed in with an older build", []report{{State: up}, {State: lost}, {State: connecting, Server: "me@host"}, {State: connecting, Identity: a}}, false},
		{"reconnected with an older build", []report{{State: up}, {State: lost}, {State: connecting}, {State: connecting}, {State: up}}, false},
		{"reported again after an update", []report{{State: up}, {State: up}}, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			id := createSSH(t, client)
			waitOutput(t, client, id, "Press Return") // no sign-in, so it reports nothing itself
			mustShare(t, client, id)
			for i, r := range c.reports {
				body, _ := json.Marshal(r)
				rec := httptest.NewRecorder()
				api.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/sessions/"+id+"/link", bytes.NewReader(body)))
				if rec.Code != http.StatusNoContent {
					t.Fatalf("report %d: %d", i, rec.Code)
				}
				want := c.shared || i < len(c.reports)-1
				if got := listByID(t, client)[id]; got.WebEnabled != want || got.SSH.ShareStopped == want {
					t.Fatalf("after report %d: shared %v, reason %v; want shared %v", i, got.WebEnabled, got.SSH.ShareStopped, want)
				}
			}
		})
	}
	t.Run("not shared", func(t *testing.T) {
		id := createSSH(t, client)
		for _, r := range []report{{State: up, Identity: a}, {State: connecting, Identity: b}} {
			if ok, _ := api.engine.setLink(id, r); !ok {
				t.Fatal("no session")
			}
		}
		if listByID(t, client)[id].SSH.ShareStopped {
			t.Error("a tab nobody shared says that sharing ended")
		}
	})
}

// The route changes what every viewer sees: this socket only, and only the four
// states.
func TestSSHLink_Route(t *testing.T) {
	testutil.ScratchSSH(t, "")
	api, client, _ := linkDaemon(t)
	id := newShareSession(t, client)
	share := mustShare(t, client, id)

	put := func(h http.Handler, sid, body string) int {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/sessions/"+sid+"/link", strings.NewReader(body)))
		return rec.Code
	}
	for _, c := range []struct {
		sid, body string
		want      int
	}{
		{id, `{"state":"lost"}`, http.StatusNoContent},
		{"nope", `{"state":"lost"}`, http.StatusNotFound},
		{id, `{"state":"broken"}`, http.StatusBadRequest},
		{id, `{"state":""}`, http.StatusBadRequest},
		{id, `{`, http.StatusBadRequest},
		{id, `{"state":"lost","server":"` + strings.Repeat("a", maxSSHQuestion) + `"}`, http.StatusBadRequest},
		{id, `{"state":"up","identity":"` + strings.Repeat("a", maxSSHText+1) + `"}`, http.StatusBadRequest},
	} {
		if got := put(api.Handler(), c.sid, c.body); got != c.want {
			t.Errorf("socket %.40s: %d, want %d", c.body, got, c.want)
		}
	}
	if got := put(api.RelayHandler(), id, `{"state":"lost"}`); got != http.StatusNotFound {
		t.Errorf("relay handler: %d, want 404", got)
	}
	u, token := linkParts(t, share.URL)
	status := func(path string) int {
		req, err := http.NewRequest(http.MethodPut, u.Scheme+"://"+u.Host+path+"?cap="+token, strings.NewReader(`{"state":"lost"}`))
		if err != nil {
			t.Fatal(err)
		}
		r, err := insecureNoRedirectClient().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		return r.StatusCode
	}
	if got, none := status("/sessions/"+id+"/link"), status("/sessions/"+id+"/no-such-route"); got != none || (got != http.StatusNotFound && got != http.StatusMethodNotAllowed) {
		t.Errorf("share server: %d, a path it doesn't serve: %d", got, none)
	}
}

// A service from before this route: nothing in the tab says so, Return works,
// and a report it refused is not sent again.
func TestSSHLink_OldService(t *testing.T) {
	testutil.ScratchLogin(t, testutil.SSHDOptions{Greeting: "ready\r\n"})
	api, client, sock := linkDaemon(t)
	front := newLinkFront(t, sock, func(w http.ResponseWriter, r *http.Request, _ []string) bool {
		if !strings.HasSuffix(r.URL.Path, "/link") {
			return false
		}
		http.NotFound(w, r)
		return true
	})
	t.Setenv("PORTTY_TEST_DAEMON_SOCKET", front.path)
	id := createSSH(t, client)
	waitOutput(t, client, id, "ready")
	testutil.WaitFor(t, 5*time.Second, func() bool { return len(front.seen()) == 1 }, "no report")
	typeInto(t, api, id, "drop\r")
	waitOutput(t, client, id, "Press Return to reconnect.")
	typeInto(t, api, id, "\r")
	waitCount(t, client, id, "ready", 2)

	want := []string{"PUT up", "PUT lost", "PUT connecting", "PUT connecting", "PUT up"}
	testutil.WaitFor(t, 5*time.Second, func() bool { return len(front.seen()) >= len(want) }, "reports %q", front)
	time.Sleep(time.Second)
	if got := front.seen(); !slices.Equal(got, want) {
		t.Errorf("reports %q, want %q", got, want)
	}
	if h := sshHistory(t, client, id); strings.Contains(h, "404") || strings.Contains(h, "daemon API") {
		t.Errorf("the tab says something about the service: %q", h)
	}
}

func (f *linkFront) String() string { return fmt.Sprint(f.seen()) }

func TestSSHLink_ReportAfterCut(t *testing.T) {
	t.Run("client", func(t *testing.T) {
		t.Setenv("PORTTY_SESSION_ID", "s1")
		// The first of each request is hung up on.
		front := newLinkFront(t, "", func(w http.ResponseWriter, r *http.Request, seen []string) bool {
			first := 0
			for _, s := range seen {
				if s == seen[len(seen)-1] {
					first++
				}
			}
			switch {
			case first == 1:
				hangUp(t, w)
			case strings.HasSuffix(r.URL.Path, "/link"):
				w.WriteHeader(http.StatusNoContent)
			default:
				writeJSON(w, http.StatusOK, SSHQuestionAction{Action: sshconn.ActionNotNow})
			}
			return true
		})
		client := NewDaemonClient(front.path)
		if err := client.ReportLink(context.Background(), sshconn.LinkReport{State: lost}); err != nil {
			t.Fatalf("ReportLink: %v", err)
		}
		action, err := client.AskToSave(context.Background(), sshconn.SaveQuestion{ID: "q"})
		if err != nil || action != sshconn.ActionNotNow {
			t.Fatalf("AskToSave = %q, %v", action, err)
		}
		const ask = "POST /sessions/s1/ssh-question"
		if got, want := front.seen(), []string{"PUT lost", "PUT lost", ask, "PUT lost", ask}; !slices.Equal(got, want) {
			t.Errorf("requests %q, want %q", got, want)
		}
	})

	// lost is hung up on only after the user has pressed Return, so lost and
	// connecting are both waiting: lost goes out again first, and connecting
	// stands.
	t.Run("supervisor", func(t *testing.T) {
		testutil.ScratchLogin(t, testutil.SSHDOptions{Greeting: "ready\r\n"})
		api, client, sock := linkDaemon(t)
		pressed := make(chan struct{})
		front := newLinkFront(t, sock, func(w http.ResponseWriter, r *http.Request, seen []string) bool {
			if seen[len(seen)-1] != "PUT lost" || slices.Index(seen, "PUT lost") != len(seen)-1 {
				return false
			}
			<-pressed
			time.Sleep(300 * time.Millisecond) // the supervisor queues connecting
			hangUp(t, w)
			return true
		})
		t.Setenv("PORTTY_TEST_DAEMON_SOCKET", front.path)
		id := createSSH(t, client)
		waitLink(t, client, id, up)
		viewer := localViewer(t, api, id)
		viewer.expect(up)
		typeInto(t, api, id, "drop\r")
		waitOutput(t, client, id, "Press Return to reconnect.")
		typeInto(t, api, id, "\r")
		close(pressed)
		viewer.expect(up, lost, connecting, up)
		want := []string{"PUT up", "PUT lost", "PUT lost", "PUT connecting", "PUT connecting", "PUT up"}
		if got := front.seen(); !slices.Equal(got, want) {
			t.Errorf("reports %q, want %q", got, want)
		}
	})
}

func TestSSHLink_ProgramMissing(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	program, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	installed := filepath.Join(t.TempDir(), "portty-copy")
	install := func() {
		t.Helper()
		if err := os.WriteFile(installed, program, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	install()
	prev := cliExecutable
	cliExecutable = func() (string, error) { return installed, nil }
	t.Cleanup(func() { cliExecutable = prev })
	srv, api, client, id := sshTab(t)
	viewer := localViewer(t, api, id)
	viewer.expect(up)
	typeInto(t, api, id, "drop\r")
	viewer.expect(up, lost)

	if err := os.Remove(installed); err != nil {
		t.Fatal(err)
	}
	viewer.press()
	viewer.expect(up, lost, connecting, lost)
	waitOutput(t, client, id, "Portty: couldn't start the connection. Press Return to try again.")
	if srv.Accepted() != 1 {
		t.Errorf("%d connections with no program", srv.Accepted())
	}
	install()
	viewer.press()
	viewer.expect(up, lost, connecting, lost, connecting, up)
	waitCount(t, client, id, "ready", 2)
}
