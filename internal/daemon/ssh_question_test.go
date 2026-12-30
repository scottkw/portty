package daemon

// Phase 29 (CRED-02, CRED-07): the question to save. A real ssh on a server on
// 127.0.0.1, the real supervisor in a session, the stand-in Keychain. The
// supervisor reaches its daemon through a tap, which records every byte.

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/scottkw/portty/internal/keychain"
	"github.com/scottkw/portty/internal/relay"
	"github.com/scottkw/portty/internal/sshconn"
	"github.com/scottkw/portty/internal/testutil"
)

const (
	askSecret = "s3cret-Q7x"
	usingLine = "Portty: signing in with the saved password."
)

// socketTap stands between a supervisor and its daemon: it records what crosses
// and can cut the connections, which is what a daemon's exit looks like.
type socketTap struct {
	t        *testing.T
	path, to string

	mu    sync.Mutex
	l     net.Listener
	conns []net.Conn
	seen  []*bytes.Buffer // one for each direction of each connection
}

func newSocketTap(t *testing.T, to string) *socketTap {
	t.Helper()
	p := &socketTap{t: t, path: shortSocketPath(t, "tap.sock"), to: to}
	p.up()
	t.Cleanup(p.down)
	return p
}

func (p *socketTap) up() {
	p.t.Helper()
	l, err := net.Listen("unix", p.path)
	if err != nil {
		p.t.Fatal(err)
	}
	p.mu.Lock()
	p.l = l
	p.mu.Unlock()
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			d, err := net.Dial("unix", p.to)
			if err != nil {
				c.Close()
				continue
			}
			p.pipe(c, d)
			p.pipe(d, c)
		}
	}()
}

func (p *socketTap) pipe(from, to net.Conn) {
	record := &bytes.Buffer{}
	p.mu.Lock()
	p.conns = append(p.conns, from)
	p.seen = append(p.seen, record)
	p.mu.Unlock()
	go func() {
		defer from.Close()
		defer to.Close()
		buf := make([]byte, 4096)
		for {
			n, err := from.Read(buf)
			p.mu.Lock()
			record.Write(buf[:n])
			p.mu.Unlock()
			if _, werr := to.Write(buf[:n]); err != nil || werr != nil {
				return
			}
		}
	}()
}

func (p *socketTap) cut() {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, c := range p.conns {
		c.Close()
	}
	p.conns = nil
}

func (p *socketTap) down() {
	p.mu.Lock()
	l := p.l
	p.mu.Unlock()
	l.Close()
	p.cut()
}

func (p *socketTap) record() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	var all strings.Builder
	for _, b := range p.seen {
		all.Write(b.Bytes())
		all.WriteString("\n--\n")
	}
	return all.String()
}

// posts counts the supervisor's questions and reports.
func (p *socketTap) posts() int { return strings.Count(p.record(), "POST /sessions/") }

// noSecrets fails if the secret crossed the socket, plain or base64.
func (p *socketTap) noSecrets() {
	p.t.Helper()
	all := p.record()
	for _, secret := range []string{askSecret, base64.StdEncoding.EncodeToString([]byte(askSecret)), base64.RawStdEncoding.EncodeToString([]byte(askSecret))} {
		if strings.Contains(all, secret) {
			p.t.Errorf("the secret crossed the socket: %q", all)
		}
	}
}

// askScene is a daemon, a password server and a saved connection to it.
type askScene struct {
	t      *testing.T
	api    *API
	direct *DaemonClient // past the tap
	client *DaemonClient // through it, so its bodies are recorded
	tap    *socketTap
	srv    *testutil.SSHD
	dir    string // the scratch folder
	conn   string // the saved connection
}

// askServer starts a server with a known host key, in a fresh scratch folder.
func askServer(t *testing.T, o testutil.SSHDOptions) (*testutil.SSHD, string) {
	t.Helper()
	dir := testutil.ScratchSSH(t, "")
	o.Greeting = "ready\r\n"
	if o.Password == "" && o.Question == "" && len(o.AuthorizedKeys) == 0 {
		o.Password = askSecret
	}
	srv := testutil.StartSSHD(t, o)
	writeScratch(t, dir, "known_hosts", srv.KnownHostsLine(srv.HostKey))
	return srv, dir
}

func savedFor(t *testing.T, srv *testutil.SSHD) string {
	t.Helper()
	return saveConnection(t, sshconn.Connection{Host: "127.0.0.1", User: "tester", Port: strconv.Itoa(srv.Port), Auth: sshconn.AuthPassword})
}

func newAskScene(t *testing.T, o testutil.SSHDOptions) *askScene {
	t.Helper()
	srv, dir := askServer(t, o)
	api, direct, sock := testDaemon(t)
	s := &askScene{t: t, api: api, direct: direct, srv: srv, dir: dir, conn: savedFor(t, srv)}
	s.tap = newSocketTap(t, sock)
	s.client = NewDaemonClient(s.tap.path)
	t.Setenv("PORTTY_TEST_DAEMON_SOCKET", s.tap.path)
	t.Cleanup(s.tap.noSecrets)
	return s
}

func (s *askScene) open() string { return createSaved(s.t, s.direct, s.conn, "q") }

// waitCount waits until the session shows want n times.
func waitCount(t *testing.T, c *DaemonClient, id, want string, n int) {
	t.Helper()
	testutil.WaitFor(t, 15*time.Second, func() bool { return strings.Count(sshHistory(t, c, id), want) >= n }, "%q not shown %d times", want, n)
}

// signIn types the password at ssh's question.
func (s *askScene) signIn(id string) {
	s.t.Helper()
	waitOutput(s.t, s.direct, id, "password:")
	typeInto(s.t, s.api, id, askSecret+"\r")
	waitOutput(s.t, s.direct, id, "ready")
}

func questionRequest(t *testing.T, c *DaemonClient, method, sid string, body any) (int, []byte) {
	t.Helper()
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, "http://daemon/sessions/"+sid+"/ssh-question", r)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, b
}

// question is what GET shows, false for 204.
func question(t *testing.T, c *DaemonClient, sid string) (q sshconn.SaveQuestion, ok bool) {
	t.Helper()
	switch code, body := questionRequest(t, c, http.MethodGet, sid, nil); code {
	case http.StatusOK:
		if err := json.Unmarshal(body, &q); err != nil {
			t.Fatal(err)
		}
		return q, true
	case http.StatusNoContent:
		return q, false
	default:
		t.Fatalf("GET ssh-question: %d %s", code, body)
		return q, false
	}
}

func waitQuestion(t *testing.T, c *DaemonClient, sid string) (q sshconn.SaveQuestion) {
	t.Helper()
	testutil.WaitFor(t, 15*time.Second, func() (ok bool) { q, ok = question(t, c, sid); return ok }, "no question to save")
	return q
}

func waitNoQuestion(t *testing.T, c *DaemonClient, sid string) {
	t.Helper()
	testutil.WaitFor(t, 15*time.Second, func() bool { _, ok := question(t, c, sid); return !ok }, "the question stayed")
}

func answer(t *testing.T, c *DaemonClient, sid, qid, action string) string {
	t.Helper()
	code, body := questionRequest(t, c, http.MethodPut, sid, map[string]string{"id": qid, "action": action})
	var out struct {
		Outcome string `json:"outcome"`
	}
	if err := json.Unmarshal(body, &out); code != http.StatusOK || err != nil {
		t.Fatalf("PUT ssh-question: %d %s", code, body)
	}
	return out.Outcome
}

// storedSecret is the secret of the connection's item, "" for none.
func storedSecret(t *testing.T, conn string) string {
	t.Helper()
	data, err := keychain.Read(conn + ":password")
	if errors.Is(err, keychain.ErrNotFound) {
		return ""
	}
	var item struct {
		Secret []byte `json:"secret"`
	}
	if err != nil || json.Unmarshal(data, &item) != nil {
		t.Fatalf("read the item: %q, %v", data, err)
	}
	return string(item.Secret)
}

// noQuestion checks that a finished sign-in asked nothing.
func (s *askScene) noQuestion(id string) {
	s.t.Helper()
	time.Sleep(time.Second)
	if q, ok := question(s.t, s.client, id); ok {
		s.t.Errorf("asked: %+v", q)
	}
	if n := s.tap.posts(); n != 0 {
		s.t.Errorf("%d questions posted", n)
	}
}

func marker(t *testing.T, dir, name string) (remove func()) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	return func() {
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSaveQuestion_EndToEnd(t *testing.T) {
	s := newAskScene(t, testutil.SSHDOptions{})
	if h, err := s.direct.HealthInfo(); err != nil || DaemonAPI(h) < SignInAPI {
		t.Errorf("health %+v, %v; want api %d", h, err, SignInAPI)
	}
	first := s.open()
	s.signIn(first)
	q := waitQuestion(t, s.client, first)
	if q.ID == "" || !slices.Equal(q.Kinds, []string{"password"}) || q.Replace != nil || q.Outcome != "" {
		t.Errorf("question %+v", q)
	}
	if got := storedSecret(t, s.conn); got != "" {
		t.Errorf("stored before the answer: %q", got)
	}
	if got := answer(t, s.client, first, q.ID, "save"); got != "saved" {
		t.Fatalf("outcome %q", got)
	}
	waitNoQuestion(t, s.client, first)
	if got := storedSecret(t, s.conn); got != askSecret {
		t.Errorf("stored %q", got)
	}

	second := s.open()
	waitOutput(t, s.direct, second, "ready") // nothing typed
	if out := sshHistory(t, s.direct, second); !strings.Contains(out, usingLine) || strings.Contains(out, "password:") {
		t.Errorf("second sign-in: %q", out)
	}
	posts := s.tap.posts()
	time.Sleep(time.Second)
	if _, ok := question(t, s.client, second); ok || s.tap.posts() != posts {
		t.Error("asked again about a saved password that worked")
	}

	// A saved password the server refuses is replaced on request.
	data, err := keychain.Read(s.conn + ":password")
	if err != nil {
		t.Fatal(err)
	}
	old := bytes.Replace(data, []byte(base64.StdEncoding.EncodeToString([]byte(askSecret))), []byte("b2xk"), 1)
	if err := keychain.Write(s.conn+":password", "", old); err != nil {
		t.Fatal(err)
	}
	third := s.open()
	s.signIn(third)
	q = waitQuestion(t, s.client, third)
	if !slices.Equal(q.Replace, []string{"password"}) {
		t.Errorf("question %+v, want a replace", q)
	}
	if got := answer(t, s.client, third, q.ID, "save"); got != "saved" || storedSecret(t, s.conn) != askSecret {
		t.Errorf("replace: %q, stored %q", got, storedSecret(t, s.conn))
	}
}

func TestSaveQuestion_OnlyAfterSuccess(t *testing.T) {
	t.Run("failed sign-in", func(t *testing.T) {
		s := newAskScene(t, testutil.SSHDOptions{})
		id := s.open()
		for i, wrong := range []string{"one", "two", "three"} {
			waitCount(t, s.direct, id, "password:", i+1)
			typeInto(t, s.api, id, wrong+"\r")
		}
		waitOutput(t, s.direct, id, "Press Return to close this tab.")
		s.noQuestion(id)
	})
	t.Run("a password tried before the right one", func(t *testing.T) {
		s := newAskScene(t, testutil.SSHDOptions{})
		id := s.open()
		waitOutput(t, s.direct, id, "password:")
		typeInto(t, s.api, id, "wrong\r")
		waitCount(t, s.direct, id, "password:", 2)
		s.signIn(id)
		q := waitQuestion(t, s.client, id)
		if q.Replace != nil {
			t.Errorf("question %+v: nothing was saved to replace", q)
		}
		if got := answer(t, s.client, id, q.ID, "save"); got != "saved" || storedSecret(t, s.conn) != askSecret {
			t.Errorf("outcome %q, stored %q", got, storedSecret(t, s.conn))
		}
	})
	t.Run("one-time code", func(t *testing.T) {
		s := newAskScene(t, testutil.SSHDOptions{Question: "Code: ", Answer: "123456"})
		id := s.open()
		waitOutput(t, s.direct, id, "Code: ")
		typeInto(t, s.api, id, "123456\r")
		waitOutput(t, s.direct, id, "ready")
		s.noQuestion(id)
	})
	t.Run("host key", func(t *testing.T) {
		key := filepath.Join(t.TempDir(), "id")
		pub := testutil.NewSSHKeyFile(t, key)
		s := newAskScene(t, testutil.SSHDOptions{AuthorizedKeys: []ssh.PublicKey{pub}})
		writeScratch(t, s.dir, "known_hosts", "")
		s.conn = saveConnection(t, sshconn.Connection{Host: "127.0.0.1", User: "tester", Port: strconv.Itoa(s.srv.Port), Auth: sshconn.AuthKey, KeyFile: key})
		id := s.open()
		waitOutput(t, s.direct, id, "continue connecting")
		typeInto(t, s.api, id, "yes\r")
		waitOutput(t, s.direct, id, "ready")
		s.noQuestion(id)
	})
	t.Run("config host", func(t *testing.T) {
		s := newAskScene(t, testutil.SSHDOptions{})
		writeScratch(t, s.dir, "config", s.srv.Alias("box"))
		id := createSSH(t, s.direct)
		s.signIn(id)
		s.noQuestion(id)
	})
	t.Run("a saved password that worked", func(t *testing.T) {
		s := newAskScene(t, testutil.SSHDOptions{})
		item := `{"version":1,"binding":{"user":"tester","host":"127.0.0.1","port":"` + strconv.Itoa(s.srv.Port) +
			`"},"secret":"` + base64.StdEncoding.EncodeToString([]byte(askSecret)) + `"}`
		if err := keychain.Write(s.conn+":password", "", []byte(item)); err != nil {
			t.Fatal(err)
		}
		id := s.open()
		waitOutput(t, s.direct, id, "ready")
		s.noQuestion(id)
	})
}

func TestSaveQuestion_NotNow(t *testing.T) {
	s := newAskScene(t, testutil.SSHDOptions{})
	id := s.open()
	s.signIn(id)
	q := waitQuestion(t, s.client, id)
	if got := answer(t, s.client, id, q.ID, "not_now"); got != "done" {
		t.Errorf("outcome %q, want done", got)
	}
	waitNoQuestion(t, s.client, id)
	if got := answer(t, s.client, id, q.ID, "save"); got != "expired" || storedSecret(t, s.conn) != "" {
		t.Errorf("a save after not now: %q, stored %q", got, storedSecret(t, s.conn))
	}
	if n := s.tap.posts(); n != 2 {
		t.Errorf("%d posts, want the question and its report", n)
	}
}

func TestSaveQuestion_Ends(t *testing.T) {
	gone := func(t *testing.T, end func(s *askScene, id string)) {
		t.Helper()
		s := newAskScene(t, testutil.SSHDOptions{})
		id := s.open()
		s.signIn(id)
		q := waitQuestion(t, s.client, id)
		end(s, id)
		waitNoQuestion(t, s.client, id)
		if got := answer(t, s.client, id, q.ID, "save"); got != "expired" || storedSecret(t, s.conn) != "" {
			t.Errorf("a late save: %q, stored %q", got, storedSecret(t, s.conn))
		}
	}
	t.Run("session ended", func(t *testing.T) {
		gone(t, func(s *askScene, id string) {
			if err := s.direct.KillSession(id); err != nil {
				t.Fatal(err)
			}
		})
	})
	t.Run("link lost", func(t *testing.T) {
		gone(t, func(s *askScene, id string) { typeInto(t, s.api, id, "drop\r") })
	})
	t.Run("after ten minutes", func(t *testing.T) {
		t.Setenv("PORTTY_TEST_SAVE_TIME", "3s")
		gone(t, func(*askScene, string) {})
	})
	t.Run("another id", func(t *testing.T) {
		s := newAskScene(t, testutil.SSHDOptions{})
		id := s.open()
		s.signIn(id)
		q := waitQuestion(t, s.client, id)
		if got := answer(t, s.client, id, "another", "save"); got != "expired" || storedSecret(t, s.conn) != "" {
			t.Errorf("another id: %q", got)
		}
		if again, ok := question(t, s.client, id); !ok || again.ID != q.ID {
			t.Errorf("the question after: %+v, %v", again, ok)
		}
		if code, _ := questionRequest(t, s.client, http.MethodPut, id, map[string]string{"id": q.ID, "action": "delete"}); code != http.StatusBadRequest {
			t.Errorf("an unknown action: %d, want 400", code)
		}
	})
}

func TestSaveQuestion_Locked(t *testing.T) {
	for file, want := range map[string]string{"keychain-locked": "locked", "keychain-unusable": "failed"} {
		t.Run(want, func(t *testing.T) {
			s := newAskScene(t, testutil.SSHDOptions{})
			id := s.open()
			s.signIn(id)
			q := waitQuestion(t, s.client, id)
			restore := marker(t, s.dir, file)
			if got := answer(t, s.client, id, q.ID, "save"); got != want {
				t.Fatalf("outcome %q, want %q", got, want)
			}
			if again := waitQuestion(t, s.client, id); again.ID != q.ID {
				t.Errorf("the question after: %+v", again)
			}
			restore()
			if got := storedSecret(t, s.conn); got != "" {
				t.Errorf("stored %q", got)
			}
			if got := answer(t, s.client, id, q.ID, "save"); got != "saved" || storedSecret(t, s.conn) != askSecret {
				t.Errorf("second save: %q, stored %q", got, storedSecret(t, s.conn))
			}
		})
	}
}

func TestSaveQuestion_Handoff(t *testing.T) {
	srv, _ := askServer(t, testutil.SSHDOptions{})
	s := newHandoffScene(t)
	conn := savedFor(t, srv)
	tap := newSocketTap(t, s.socket)
	t.Cleanup(tap.noSecrets)
	t.Setenv("PORTTY_TEST_DAEMON_SOCKET", tap.path)
	client := NewDaemonClient(tap.path)
	id := createSaved(t, s.client, conn, "q")
	s.trackPid(id)
	waitOutput(t, s.client, id, "password:")
	typeInto(t, s.old, id, askSecret+"\r")
	q := waitQuestion(t, client, id)

	// A waiting question holds nothing up, and a frozen daemon still takes the
	// question's writes.
	s.setFault(func(side, step string) error {
		if side+":"+step == "old:after-freeze" {
			if got := answer(t, client, id, "another", "save"); got != "expired" {
				t.Errorf("frozen: %q", got)
			}
		}
		return nil
	})
	if _, code := s.takeover(BuildVersion); code != takeoverCommitted {
		t.Fatalf("runTakeover = %d, want 0 (events %v)", code, s.events)
	}
	s.waitExit(s.oldExits, "old daemon", 0)
	tap.cut() // the old daemon's exit ends its connections

	if again := waitQuestion(t, client, id); again.ID != q.ID {
		t.Fatalf("the new daemon's question %+v, want %q", again, q.ID)
	}
	if got := answer(t, client, id, q.ID, "save"); got != "saved" || storedSecret(t, conn) != askSecret {
		t.Errorf("save after the handoff: %q, stored %q", got, storedSecret(t, conn))
	}
}

// ssh's end ends the question, also while the link state, which goes first when
// the question is asked again, is still on its way to a service that says nothing.
func TestSaveQuestion_EndsBehindAReport(t *testing.T) {
	t.Setenv("PORTTY_SESSION_ID", "s1")
	reported, asked, cut, over := make(chan struct{}), make(chan struct{}), make(chan struct{}), make(chan struct{})
	front := newLinkFront(t, "", func(w http.ResponseWriter, r *http.Request, _ []string) bool {
		if strings.HasSuffix(r.URL.Path, "/link") {
			close(reported)
			<-over
			w.WriteHeader(http.StatusNoContent)
			return true
		}
		close(asked)
		<-cut
		hangUp(t, w)
		return true
	})
	client := NewDaemonClient(front.path)
	sent := make(chan error, 1)
	go func() { sent <- client.ReportLink(context.Background(), sshconn.LinkReport{State: up}) }()
	<-reported
	ctx, end := context.WithCancel(context.Background())
	defer end()
	ended := make(chan error, 1)
	go func() {
		_, err := client.AskToSave(ctx, sshconn.SaveQuestion{ID: "q"})
		ended <- err
	}()
	<-asked
	close(cut)
	time.Sleep(time.Second) // it is on its way to asking again
	end()
	select {
	case err := <-ended:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("ended with %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Error("still waits for the report")
	}
	close(over)
	if err := <-sent; err != nil {
		t.Errorf("the report: %v", err)
	}
	if got, want := front.seen(), []string{"PUT up", "POST /sessions/s1/ssh-question"}; !slices.Equal(got, want) {
		t.Errorf("requests %q, want %q", got, want)
	}
}

// A service that is handing its sessions over is waited for, and no longer than
// the question lives.
func TestSaveQuestion_EndsInAFreeze(t *testing.T) {
	t.Setenv("PORTTY_SESSION_ID", "s1")
	asked := make(chan struct{}, 9)
	front := newLinkFront(t, "", func(w http.ResponseWriter, _ *http.Request, _ []string) bool {
		w.Header().Set("Retry-After", "2")
		w.WriteHeader(http.StatusServiceUnavailable)
		asked <- struct{}{}
		return true
	})
	ctx, end := context.WithCancel(context.Background())
	time.AfterFunc(300*time.Millisecond, end)
	began := time.Now()
	_, err := NewDaemonClient(front.path).AskToSave(ctx, sshconn.SaveQuestion{ID: "q"})
	if took := time.Since(began); len(asked) != 1 || !errors.Is(err, context.Canceled) || took > time.Second {
		t.Errorf("ended after %v and %d requests with %v", took, len(asked), err)
	}
}

func TestSaveQuestion_ConnectionCut(t *testing.T) {
	asked := func(t *testing.T, budget string) (*askScene, string, sshconn.SaveQuestion) {
		t.Helper()
		t.Setenv("PORTTY_TEST_RETRY_BUDGET", budget)
		s := newAskScene(t, testutil.SSHDOptions{})
		id := s.open()
		s.signIn(id)
		return s, id, waitQuestion(t, s.client, id)
	}
	t.Run("asked again", func(t *testing.T) {
		s, id, q := asked(t, "20s")
		s.tap.cut()
		testutil.WaitFor(t, 10*time.Second, func() bool { return s.tap.posts() >= 2 }, "not asked again")
		if again := waitQuestion(t, s.client, id); again.ID != q.ID {
			t.Errorf("asked again with %+v, want %q", again, q.ID)
		}
		if got := answer(t, s.client, id, q.ID, "save"); got != "saved" {
			t.Errorf("outcome %q", got)
		}
	})
	t.Run("given up", func(t *testing.T) {
		s, id, _ := asked(t, "2s")
		before := sshHistory(t, s.direct, id)
		posts := s.tap.posts()
		s.tap.down()
		time.Sleep(4 * time.Second) // past the budget
		s.tap.up()
		time.Sleep(time.Second)
		if q, ok := question(t, s.direct, id); ok || s.tap.posts() != posts {
			t.Errorf("still asking: %+v, %d posts", q, s.tap.posts()-posts)
		}
		if after := sshHistory(t, s.direct, id); after != before {
			t.Errorf("the tab changed: %q, was %q", after, before)
		}
	})
	t.Run("ssh ends", func(t *testing.T) {
		s, id, _ := asked(t, "1m")
		s.tap.down()
		time.Sleep(time.Second)
		typeInto(t, s.api, id, "exit 0\r")
		testutil.WaitFor(t, 5*time.Second, func() bool { return listByID(t, s.direct)[id].State == "stopped" }, "the supervisor still waits")
		s.tap.up()
	})
}

func TestSaveQuestion_NoSecretOnSocket(t *testing.T) {
	s := newAskScene(t, testutil.SSHDOptions{})
	id := s.open()
	s.signIn(id)
	q := waitQuestion(t, s.client, id)
	restore := marker(t, s.dir, "keychain-locked")
	answer(t, s.client, id, q.ID, "save")
	restore()
	waitQuestion(t, s.client, id)
	if got := answer(t, s.client, id, q.ID, "save"); got != "saved" {
		t.Fatalf("outcome %q", got)
	}
	record := s.tap.record()
	for _, want := range []string{"POST /sessions/", "GET /sessions/", "PUT /sessions/", `"outcome":"locked"`, `"outcome":"saved"`, `"action":"save"`} {
		if !strings.Contains(record, want) {
			t.Errorf("not recorded: %s", want)
		}
	}
	s.tap.noSecrets()
}

// A daemon from before the route: its mux answers 404, and that is the end.
func TestSaveQuestion_OldDaemon(t *testing.T) {
	s := newAskScene(t, testutil.SSHDOptions{})
	path := shortSocketPath(t, "old.sock")
	l, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var asked []string
	mux := http.NewServeMux()
	old := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		asked = append(asked, r.Method+" "+r.URL.Path)
		mu.Unlock()
		mux.ServeHTTP(w, r)
	})}
	go old.Serve(l) //nolint:errcheck
	t.Cleanup(func() { old.Close() })
	t.Setenv("PORTTY_TEST_DAEMON_SOCKET", path)

	id := s.open()
	s.signIn(id)
	before := sshHistory(t, s.direct, id)
	time.Sleep(1500 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	// Each once: the question, and the link report of the same sign-in.
	slices.Sort(asked)
	if want := []string{"POST /sessions/" + id + "/ssh-question", "PUT /sessions/" + id + "/link"}; !slices.Equal(asked, want) {
		t.Errorf("asked %q, want %q", asked, want)
	}
	if after := sshHistory(t, s.direct, id); after != before || strings.Contains(after, "404") {
		t.Errorf("the tab: %q, was %q", after, before)
	}
}

// The routes hand out a question about a secret: this socket only.
func TestSaveQuestion_SocketOnly(t *testing.T) {
	testutil.ScratchSSH(t, "")
	api, client := shareTestDaemon(t)
	id := newShareSession(t, client)
	resp := mustShare(t, client, id)
	if code, body := questionRequest(t, client, http.MethodGet, id, nil); code != http.StatusNoContent {
		t.Fatalf("on the socket: %d %s, want 204", code, body)
	}
	u, token := linkParts(t, resp.URL)
	for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodPut} {
		relayStatus := func(path string) int {
			rec := httptest.NewRecorder()
			api.RelayHandler().ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(`{"id":"x","action":"save"}`)))
			return rec.Code
		}
		shareStatus := func(path string) int {
			req, err := http.NewRequest(method, u.Scheme+"://"+u.Host+path+"?cap="+token, strings.NewReader(`{"id":"x","action":"save"}`))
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
		route, none := "/sessions/"+id+"/ssh-question", "/sessions/"+id+"/no-such-route"
		for name, status := range map[string]func(string) int{"relay": relayStatus, "share server": shareStatus} {
			if got, want := status(route), status(none); got != want || got < 400 {
				t.Errorf("%s %s: %d, an unknown route: %d", name, method, got, want)
			}
		}
	}
}

// The passphrase of a key with one, its server and the connection that uses it.
const phrase = "open sesame"

// keyScene is newAskScene with a connection that signs in with a key that has a
// passphrase. thenPassword: the server asks for the password after the key.
func keyScene(t *testing.T, thenPassword bool) (s *askScene, key string) {
	t.Helper()
	key = filepath.Join(t.TempDir(), "id")
	pub := testutil.NewSSHKeyFileWithPassphrase(t, key, phrase)
	o := testutil.SSHDOptions{AuthorizedKeys: []ssh.PublicKey{pub}}
	if thenPassword {
		o.Password, o.KeyThenPassword = askSecret, true
	}
	s = newAskScene(t, o)
	s.conn = saveConnection(t, sshconn.Connection{Host: "127.0.0.1", User: "tester", Port: strconv.Itoa(s.srv.Port), Auth: sshconn.AuthKey, KeyFile: key})
	return s, key
}

// unlock types each answer at ssh's passphrase question.
func (s *askScene) unlock(id string, answers ...string) {
	s.t.Helper()
	for i, a := range answers {
		waitCount(s.t, s.direct, id, "Enter passphrase for key", i+1)
		typeInto(s.t, s.api, id, a+"\r")
	}
}

// plant saves secret as the connection's item of kind, as a sign-in to this
// server would have. keyFile is for a passphrase.
func (s *askScene) plant(kind, keyFile, secret string) {
	s.t.Helper()
	extra := ""
	if keyFile != "" { // ssh names a key by the first 100 bytes of its path
		extra = `,"keyFile":` + strconv.Quote(keyFile[:min(len(keyFile), 100)])
	}
	item := `{"version":1,"binding":{"user":"tester","host":"127.0.0.1","port":"` + strconv.Itoa(s.srv.Port) + `"` + extra +
		`},"secret":"` + base64.StdEncoding.EncodeToString([]byte(secret)) + `"}`
	if err := keychain.Write(s.conn+":"+kind, "", []byte(item)); err != nil {
		s.t.Fatal(err)
	}
}

// storedKind is the secret of the connection's item of kind, "" for none.
func storedKind(t *testing.T, conn, kind string) string {
	t.Helper()
	data, err := keychain.Read(conn + ":" + kind)
	if errors.Is(err, keychain.ErrNotFound) {
		return ""
	}
	var item struct {
		Secret []byte `json:"secret"`
	}
	if err != nil || json.Unmarshal(data, &item) != nil {
		t.Fatalf("read the %s item: %q, %v", kind, data, err)
	}
	return string(item.Secret)
}

func offerOf(t *testing.T, conn string) string {
	t.Helper()
	entries, _ := sshconn.OpenCatalog(daemonConfigDir()).List()
	for _, e := range entries {
		if e.ID == conn {
			return e.Offer
		}
	}
	t.Fatalf("no connection %s", conn)
	return ""
}

func TestSaveQuestion_Kinds(t *testing.T) {
	const pw, pp = "password", "passphrase"
	for _, c := range []struct {
		name           string
		key, password  bool     // what this sign-in types
		saved          []string // saved before, and wrong
		kinds, replace []string
	}{
		{name: "password", password: true, kinds: []string{pw}},
		{name: "password replaced", password: true, saved: []string{pw}, kinds: []string{pw}, replace: []string{pw}},
		{name: "passphrase", key: true, kinds: []string{pp}},
		{name: "passphrase replaced", key: true, saved: []string{pp}, kinds: []string{pp}, replace: []string{pp}},
		{name: "both", key: true, password: true, kinds: []string{pw, pp}},
		{name: "both replaced", key: true, password: true, saved: []string{pw, pp}, kinds: []string{pw, pp}, replace: []string{pw, pp}},
		{name: "one of both replaced", key: true, password: true, saved: []string{pw}, kinds: []string{pw, pp}, replace: []string{pw}},
	} {
		t.Run(c.name, func(t *testing.T) {
			var s *askScene
			key := ""
			if c.key {
				s, key = keyScene(t, c.password)
			} else {
				s = newAskScene(t, testutil.SSHDOptions{})
			}
			for _, kind := range c.saved {
				path := key
				if kind == pw {
					path = ""
				}
				s.plant(kind, path, "out of date")
			}
			id := s.open()
			if c.key {
				s.unlock(id, phrase)
			}
			if c.password {
				waitOutput(t, s.direct, id, "password:")
				typeInto(t, s.api, id, askSecret+"\r")
			}
			waitOutput(t, s.direct, id, "ready")
			q := waitQuestion(t, s.client, id)
			if !slices.Equal(q.Kinds, c.kinds) || !slices.Equal(q.Replace, c.replace) {
				t.Errorf("question %+v, want %v replacing %v", q, c.kinds, c.replace)
			}
			if got := answer(t, s.client, id, q.ID, "save"); got != "saved" {
				t.Fatalf("outcome %q", got)
			}
			if c.password && storedKind(t, s.conn, pw) != askSecret {
				t.Errorf("password stored %q", storedKind(t, s.conn, pw))
			}
			if c.key && storedKind(t, s.conn, pp) != phrase {
				t.Errorf("passphrase stored %q", storedKind(t, s.conn, pp))
			}
		})
	}
}

// ssh stops asking once a passphrase opens the key, so with as many questions as
// it may ask nobody knows what became of the last answer.
func TestSaveQuestion_PassphraseCertain(t *testing.T) {
	for _, c := range []struct {
		name    string
		answers []string
		config  string
		offered bool
	}{
		{name: "first", answers: []string{phrase}, offered: true},
		{name: "second", answers: []string{"wrong", phrase}, offered: true},
		{name: "third of three", answers: []string{"wrong", "wrong again", phrase}},
		{name: "one allowed", answers: []string{phrase}, config: "Host *\nNumberOfPasswordPrompts 1\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, _ := keyScene(t, false)
			writeScratch(t, s.dir, "config", c.config)
			id := s.open()
			s.unlock(id, c.answers...)
			waitOutput(t, s.direct, id, "ready")
			if !c.offered {
				s.noQuestion(id)
				return
			}
			q := waitQuestion(t, s.client, id)
			if got := answer(t, s.client, id, q.ID, "save"); got != "saved" || storedKind(t, s.conn, "passphrase") != phrase {
				t.Errorf("outcome %q, stored %q", got, storedKind(t, s.conn, "passphrase"))
			}
		})
	}
}

func TestSaveQuestion_LastAnswerWins(t *testing.T) {
	t.Run("wrong, wrong, right", func(t *testing.T) {
		s := newAskScene(t, testutil.SSHDOptions{})
		id := s.open()
		for i, wrong := range []string{"one", "two"} {
			waitCount(t, s.direct, id, "password:", i+1)
			typeInto(t, s.api, id, wrong+"\r")
		}
		waitCount(t, s.direct, id, "password:", 3)
		s.signIn(id)
		q := waitQuestion(t, s.client, id)
		if got := answer(t, s.client, id, q.ID, "save"); got != "saved" || storedSecret(t, s.conn) != askSecret {
			t.Errorf("outcome %q, stored %q", got, storedSecret(t, s.conn))
		}
	})
	t.Run("password then a code", func(t *testing.T) {
		s := newAskScene(t, testutil.SSHDOptions{Password: askSecret, Question: "Code: ", Answer: "654321", PasswordThenCode: true})
		id := s.open()
		waitOutput(t, s.direct, id, "password:")
		typeInto(t, s.api, id, askSecret+"\r")
		waitOutput(t, s.direct, id, "Code: ")
		typeInto(t, s.api, id, "654321\r")
		waitOutput(t, s.direct, id, "ready")
		q := waitQuestion(t, s.client, id)
		if !slices.Equal(q.Kinds, []string{"password"}) {
			t.Errorf("question %+v", q)
		}
		if got := answer(t, s.client, id, q.ID, "save"); got != "saved" || storedSecret(t, s.conn) != askSecret {
			t.Errorf("outcome %q, stored %q", got, storedSecret(t, s.conn))
		}
	})
}

// gate is a TCP door before srv that opens at the returned call, so a test can
// act while ssh is connected and has asked nothing yet.
func gate(t *testing.T, srv *testutil.SSHD) (port int, open func()) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	opened := make(chan struct{})
	var once sync.Once
	open = func() { once.Do(func() { close(opened) }) }
	t.Cleanup(func() { open(); l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				<-opened
				d, err := net.Dial("tcp", "127.0.0.1:"+strconv.Itoa(srv.Port))
				if err != nil {
					return
				}
				defer d.Close()
				go func() { _, _ = io.Copy(d, c) }()
				_, _ = io.Copy(c, d)
			}()
		}
	}()
	return l.Addr().(*net.TCPAddr).Port, open
}

// A jump host's ssh is another process. No test connects through one here, so
// the test itself stands in as a caller that isn't the tab's ssh.
func TestSaveQuestion_JumpCaller(t *testing.T) {
	// Short, for the helper's socket, and set before the scratch folder is made
	// under it.
	tmp, err := os.MkdirTemp("/tmp", "psq-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(tmp) })
	t.Setenv("TMPDIR", tmp)
	key := filepath.Join(t.TempDir(), "id")
	pub := testutil.NewSSHKeyFile(t, key)
	s := newAskScene(t, testutil.SSHDOptions{AuthorizedKeys: []ssh.PublicKey{pub}})
	port, open := gate(t, s.srv)
	writeScratch(t, s.dir, "known_hosts", strings.Replace(s.srv.KnownHostsLine(s.srv.HostKey), strconv.Itoa(s.srv.Port), strconv.Itoa(port), 1))
	s.conn = saveConnection(t, sshconn.Connection{Host: "127.0.0.1", User: "tester", Port: strconv.Itoa(port), Auth: sshconn.AuthKey, KeyFile: key})
	id := s.open()
	var link string
	testutil.WaitFor(t, 15*time.Second, func() bool {
		found, _ := filepath.Glob(filepath.Join(tmp, "portty-ssh-*", sshconn.AskpassName))
		if len(found) == 1 {
			link = found[0]
		}
		_, err := os.Stat(filepath.Join(filepath.Dir(link), "ask.sock"))
		return link != "" && err == nil
	}, "no helper link")
	for _, question := range []string{"tester@127.0.0.1's password: ", "Enter passphrase for key '" + key + "': "} {
		helper := exec.Command(link, question)
		var out bytes.Buffer
		helper.Stdout = &out
		if err := helper.Start(); err != nil {
			t.Fatal(err)
		}
		waitOutput(t, s.direct, id, question[len(question)-10:])
		typeInto(t, s.api, id, "jump-secret\r")
		if err := helper.Wait(); err != nil || out.String() != "jump-secret\n" {
			t.Fatalf("the helper got %q, %v", out.String(), err)
		}
	}
	open()
	waitOutput(t, s.direct, id, "ready")
	s.noQuestion(id)
}

// Something may be saved already when the Keychain couldn't be read.
func TestSaveQuestion_AfterReadError(t *testing.T) {
	for _, file := range []string{"keychain-locked", "keychain-unusable"} {
		t.Run(file, func(t *testing.T) {
			s := newAskScene(t, testutil.SSHDOptions{})
			restore := marker(t, s.dir, file)
			id := s.open()
			waitOutput(t, s.direct, id, "password:")
			restore()
			s.signIn(id)
			s.noQuestion(id)
		})
	}
	// An item of a later Portty is never offered to be replaced.
	t.Run("a newer item", func(t *testing.T) {
		s := newAskScene(t, testutil.SSHDOptions{})
		if err := keychain.Write(s.conn+":password", "", []byte(`{"version":2}`)); err != nil {
			t.Fatal(err)
		}
		id := s.open()
		s.signIn(id)
		s.noQuestion(id)
	})
}

// Two secrets are saved both or neither.
func TestSaveQuestion_Partial(t *testing.T) {
	for _, before := range []string{"", "out of date"} {
		t.Run("before "+before, func(t *testing.T) {
			s, _ := keyScene(t, true)
			if before != "" {
				s.plant("password", "", before)
			}
			id := s.open()
			s.unlock(id, phrase)
			waitOutput(t, s.direct, id, "password:")
			typeInto(t, s.api, id, askSecret+"\r")
			waitOutput(t, s.direct, id, "ready")
			q := waitQuestion(t, s.client, id)
			// The stand-in's item is a file: one that links nowhere reads as not
			// there and can't be written.
			dir, err := filepath.EvalSymlinks(s.dir)
			if err != nil {
				t.Fatal(err)
			}
			second := filepath.Join(dir, "keychain-item-"+s.conn+":passphrase")
			if err := os.Symlink(filepath.Join(dir, "no-such-folder", "item"), second); err != nil {
				t.Fatal(err)
			}
			if got := answer(t, s.client, id, q.ID, "save"); got != "failed" {
				t.Fatalf("outcome %q, want failed", got)
			}
			if got := storedKind(t, s.conn, "password"); got != before {
				t.Errorf("the first item after: %q, want %q", got, before)
			}
			if err := os.Remove(second); err != nil {
				t.Fatal(err)
			}
			waitQuestion(t, s.client, id)
			if got := answer(t, s.client, id, q.ID, "save"); got != "saved" || storedKind(t, s.conn, "password") != askSecret || storedKind(t, s.conn, "passphrase") != phrase {
				t.Errorf("second save: %q", got)
			}
		})
	}
}

// A question can stay open while another tab saves a sign-in: its Save must not
// put the older one back.
func TestSaveQuestion_NewerSaved(t *testing.T) {
	const newer = "newer-Q7x"
	for _, c := range []struct {
		name      string
		before    string // saved when the tab signs in
		meanwhile func(t *testing.T, s *askScene)
		outcome   string
		after     string
	}{
		{"nothing before", "", func(_ *testing.T, s *askScene) { s.plant("password", "", newer) }, "expired", newer},
		{"another one before", "out of date", func(_ *testing.T, s *askScene) { s.plant("password", "", newer) }, "expired", newer},
		{"the same one", "", func(_ *testing.T, s *askScene) { s.plant("password", "", askSecret) }, "saved", askSecret},
		{"removed", "out of date", func(t *testing.T, s *askScene) {
			if err := sshconn.RemoveSaved(s.conn); err != nil {
				t.Fatal(err)
			}
		}, "saved", askSecret},
		{"by a newer Portty", "", func(t *testing.T, s *askScene) {
			item := `{"version":2,"secret":"` + base64.StdEncoding.EncodeToString([]byte(newer)) + `"}`
			if err := keychain.Write(s.conn+":password", "", []byte(item)); err != nil {
				t.Fatal(err)
			}
		}, "expired", newer},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := newAskScene(t, testutil.SSHDOptions{})
			if c.before != "" {
				s.plant("password", "", c.before)
			}
			id := s.open()
			s.signIn(id)
			q := waitQuestion(t, s.client, id)
			c.meanwhile(t, s)
			if got := answer(t, s.client, id, q.ID, "save"); got != c.outcome {
				t.Errorf("outcome %q, want %q", got, c.outcome)
			}
			if got := storedKind(t, s.conn, "password"); got != c.after {
				t.Errorf("saved now: %q, want %q", got, c.after)
			}
			waitNoQuestion(t, s.client, id)
		})
	}
	t.Run("one of two", func(t *testing.T) {
		s, _ := keyScene(t, true)
		id := s.open()
		s.unlock(id, phrase)
		waitOutput(t, s.direct, id, "password:")
		typeInto(t, s.api, id, askSecret+"\r")
		waitOutput(t, s.direct, id, "ready")
		q := waitQuestion(t, s.client, id)
		s.plant("passphrase", "another key", newer)
		if got := answer(t, s.client, id, q.ID, "save"); got != "expired" {
			t.Errorf("outcome %q", got)
		}
		if password, passphrase := storedKind(t, s.conn, "password"), storedKind(t, s.conn, "passphrase"); password != "" || passphrase != newer {
			t.Errorf("saved now: %q and %q, want only the newer passphrase", password, passphrase)
		}
	})
}

// Not Now silences this tab, also after Reconnect.
func TestSaveQuestion_NotNowStays(t *testing.T) {
	s := newAskScene(t, testutil.SSHDOptions{})
	id := s.open()
	s.signIn(id)
	q := waitQuestion(t, s.client, id)
	if got := answer(t, s.client, id, q.ID, "not_now"); got != "done" {
		t.Fatalf("outcome %q", got)
	}
	typeInto(t, s.api, id, "drop\r")
	waitOutput(t, s.direct, id, "Press Return to reconnect.")
	typeInto(t, s.api, id, "\r")
	waitCount(t, s.direct, id, "password:", 2)
	typeInto(t, s.api, id, askSecret+"\r")
	waitCount(t, s.direct, id, "ready", 2)
	time.Sleep(time.Second)
	if q, ok := question(t, s.client, id); ok {
		t.Errorf("asked again after Reconnect: %+v", q)
	}
	if n := s.tap.posts(); n != 2 {
		t.Errorf("%d posts, want the first question and its report", n)
	}
	other := s.open()
	s.signIn(other)
	waitQuestion(t, s.client, other)
}

func TestSaveQuestion_Never(t *testing.T) {
	tmp, err := os.MkdirTemp("/tmp", "psq-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(tmp) })
	t.Setenv("TMPDIR", tmp)
	s := newAskScene(t, testutil.SSHDOptions{})
	links := func() []string {
		found, _ := filepath.Glob(filepath.Join(tmp, "portty-ssh-*", sshconn.AskpassName))
		return found
	}
	end := func(id string) {
		t.Helper()
		if err := s.direct.KillSession(id); err != nil {
			t.Fatal(err)
		}
		testutil.WaitFor(t, 10*time.Second, func() bool { return len(links()) == 0 }, "the helper link stayed")
	}

	first := s.open()
	s.signIn(first)
	q := waitQuestion(t, s.client, first)
	// The file can't be written: nothing changes and the question stays.
	path := sshconn.OpenCatalog(daemonConfigDir()).Path()
	file, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, bytes.Replace(file, []byte(`"schemaVersion": 1`), []byte(`"schemaVersion": 2`), 1), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := answer(t, s.client, first, q.ID, "never"); got != "failed" {
		t.Errorf("outcome %q, want failed", got)
	}
	if again, ok := question(t, s.client, first); !ok || again.ID != q.ID {
		t.Errorf("the question after: %+v, %v", again, ok)
	}
	if err := os.WriteFile(path, file, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := answer(t, s.client, first, q.ID, "never"); got != "done" {
		t.Fatalf("outcome %q, want done", got)
	}
	waitNoQuestion(t, s.client, first)
	if got := offerOf(t, s.conn); got != sshconn.OfferNever {
		t.Errorf("offer %q", got)
	}
	if got := storedSecret(t, s.conn); got != "" {
		t.Errorf("stored %q", got)
	}
	end(first)

	// Nothing to offer and nothing saved: ssh asks by itself.
	posts := s.tap.posts()
	second := s.open()
	waitOutput(t, s.direct, second, "password:")
	if found := links(); len(found) != 0 {
		t.Errorf("askpass is on: %v", found)
	}
	s.signIn(second)
	time.Sleep(time.Second)
	if q, ok := question(t, s.client, second); ok || s.tap.posts() != posts {
		t.Errorf("asked: %+v", q)
	}
	end(second)

	// What is saved is still used, and a typed replacement isn't offered.
	s.plant("password", "", askSecret)
	third := s.open()
	waitOutput(t, s.direct, third, "ready")
	if out := sshHistory(t, s.direct, third); !strings.Contains(out, usingLine) {
		t.Errorf("the saved password: %q", out)
	}
	end(third)
	s.plant("password", "", "out of date")
	fourth := s.open()
	s.signIn(fourth)
	time.Sleep(time.Second)
	if q, ok := question(t, s.client, fourth); ok || s.tap.posts() != posts {
		t.Errorf("asked: %+v", q)
	}
}

// The Mac app asks for the question when it hears the link again.
func TestSaveQuestion_ViewersHear(t *testing.T) {
	s := newAskScene(t, testutil.SSHDOptions{})
	id := s.open()
	s.signIn(id)
	q := waitQuestion(t, s.client, id)
	hub, ok := s.api.engine.Manager().Get(id)
	if !ok {
		t.Fatal("no hub")
	}
	testutil.WaitFor(t, 5*time.Second, func() bool { return hub.Link() == sshconn.LinkUp }, "link never up")
	sub := &relay.Subscriber{Msgs: make(chan []byte, 256), CloseSlow: func() {}}
	hub.Join(sub, 0, false)
	// heard counts the link frames since the last call.
	heard := func() (n int) {
		for frames := hub.TakePending(sub); len(frames) > 0; frames = hub.TakePending(sub) {
			for _, f := range frames {
				sub.Msgs <- f
			}
		}
		for {
			select {
			case f := <-sub.Msgs:
				if f[0] == relay.MsgMeta && bytes.Contains(f[1:], []byte(`"link"`)) {
					n++
				}
			default:
				return n
			}
		}
	}
	// A frame may follow the answer by a moment.
	hears := func(want int, what string) {
		t.Helper()
		n := 0
		testutil.WaitFor(t, 5*time.Second, func() bool { n += heard(); return n >= want }, "%s: not heard", what)
		time.Sleep(200 * time.Millisecond)
		if n += heard(); n != want {
			t.Errorf("%s: %d frames, want %d", what, n, want)
		}
	}
	heard()
	restore := marker(t, s.dir, "keychain-locked")
	if got := answer(t, s.client, id, q.ID, "save"); got != "locked" {
		t.Fatalf("outcome %q", got)
	}
	restore()
	hears(2, "a question that went and came back")
	if got := answer(t, s.client, id, q.ID, "not_now"); got != "done" {
		t.Fatalf("outcome %q", got)
	}
	hears(1, "a question that went")
}

// What a supervisor says became of a save reaches whoever pressed; a key that
// can't be used ends the question, with the rest saved.
func TestSaveQuestion_Unusable(t *testing.T) {
	s := newAskScene(t, testutil.SSHDOptions{})
	id := s.open() // its own supervisor waits at the password question
	t.Setenv("PORTTY_SESSION_ID", id)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	last := make(chan string, 1)
	go func() { // another supervisor's two posts
		q := sshconn.SaveQuestion{ID: "q1", Kinds: []string{sshconn.SecretKey}}
		if _, err := s.direct.AskToSave(ctx, q); err != nil {
			last <- err.Error()
			return
		}
		q.Outcome = sshconn.OutcomeUnusable
		action, err := s.direct.AskToSave(ctx, q)
		last <- fmt.Sprintf("%q %v", action, err)
	}()
	waitQuestion(t, s.direct, id)
	if got := answer(t, s.direct, id, "q1", sshconn.ActionSave); got != sshconn.OutcomeUnusable {
		t.Errorf("outcome %q", got)
	}
	if got := <-last; got != `"" <nil>` {
		t.Errorf("the second post: %s", got)
	}
	waitNoQuestion(t, s.direct, id)
}

// A connection deleted while its question is open: a save writes nothing, or a
// secret would stay that nothing names.
func TestSaveQuestion_ConnectionDeleted(t *testing.T) {
	s := newAskScene(t, testutil.SSHDOptions{})
	id := s.open()
	s.signIn(id)
	q := waitQuestion(t, s.client, id)
	if err := sshconn.OpenCatalog(daemonConfigDir()).Delete(s.conn); err != nil {
		t.Fatal(err)
	}
	if got := answer(t, s.client, id, q.ID, "save"); got != "expired" {
		t.Errorf("outcome %q", got)
	}
	if got := storedSecret(t, s.conn); got != "" {
		t.Errorf("stored %q", got)
	}
	waitNoQuestion(t, s.client, id)
}
