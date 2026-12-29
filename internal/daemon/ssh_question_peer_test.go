package daemon

// Phase 29 (CRED-02, contract 8): two daemons in one process. The viewing one
// reads and answers the hosting one's question over its real share server
// (loopback, self-signed certificate, same-user WhoIs fake). Nothing reaches the
// tailnet.

import (
	"bytes"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/scottkw/portty/internal/sshconn"
	"github.com/scottkw/portty/internal/testutil"
)

// traffic records what goes between the viewing daemon and the host.
type traffic struct {
	next http.RoundTripper
	mu   sync.Mutex
	seen bytes.Buffer
}

func (tr *traffic) RoundTrip(r *http.Request) (*http.Response, error) {
	var body []byte
	if r.Body != nil {
		body, _ = io.ReadAll(r.Body)
		r.Body = io.NopCloser(bytes.NewReader(body))
	}
	resp, err := tr.next.RoundTrip(r)
	if err != nil {
		return nil, err
	}
	reply, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	resp.Body = io.NopCloser(bytes.NewReader(reply))
	tr.mu.Lock()
	defer tr.mu.Unlock()
	tr.seen.WriteString(r.URL.Path + " " + string(body) + " " + string(reply) + "\n")
	return resp, nil
}

// twoMacs is a shared SSH tab on the hosting Mac with its question open, and the
// viewing Mac holding the share's capability.
type twoMacs struct {
	host   *askScene
	id     string
	q      sshconn.SaveQuestion
	view   *DaemonClient
	tap    *socketTap // the viewing Mac's socket
	wire   *traffic
	viewed string // the viewing Mac's stand-in Keychain
}

func newTwoMacs(t *testing.T) *twoMacs {
	t.Helper()
	s := newAskScene(t, testutil.SSHDOptions{})
	if err := s.api.BootstrapCapabilityState(); err != nil {
		t.Fatal(err)
	}
	s.api.SetShareSeamsForTest(healthyTailnet, loopbackShareServer, noWarm)
	m := &twoMacs{host: s, id: s.open()}
	link := mustShare(t, s.direct, m.id)
	s.signIn(m.id)
	m.q = waitQuestion(t, s.client, m.id)

	// The session runs already: from here the environment is the viewing Mac's,
	// but for the saved connections the host's daemon writes.
	hostHome := os.Getenv("HOME")
	m.viewed = t.TempDir()
	t.Setenv("PORTTY_TEST_SSH_DIR", m.viewed)
	viewAPI, _, viewSocket := testDaemon(t)
	t.Setenv("HOME", hostHome)
	peer := insecureNoRedirectClient()
	m.wire = &traffic{next: peer.Transport}
	peer.Transport = m.wire
	viewAPI.SetPeerClientForTest(peer)
	u, token := linkParts(t, link.URL)
	if err := viewAPI.remoteCaps.Put(m.id, "https://"+u.Host, "", token); err != nil {
		t.Fatal(err)
	}
	m.tap = newSocketTap(t, viewSocket)
	m.view = NewDaemonClient(m.tap.path)
	return m
}

// ask reads (no id, no action) or answers from the viewing Mac.
func (m *twoMacs) ask(t *testing.T, id, action string) SSHPeerReply {
	t.Helper()
	reply, err := m.view.PeerSSHQuestion(m.id, id, action)
	if err != nil {
		t.Fatal(err)
	}
	return reply
}

func TestPeerQuestion_TwoMacs(t *testing.T) {
	m := newTwoMacs(t)
	got := m.ask(t, "", "")
	if got.Question == nil || got.Question.ID != m.q.ID || !slices.Equal(got.Question.Kinds, []string{"password"}) {
		t.Fatalf("the question from here: %+v", got)
	}
	if got := m.ask(t, m.q.ID, "save"); got.Outcome != "saved" {
		t.Fatalf("outcome %q", got.Outcome)
	}
	if data, err := os.ReadFile(filepath.Join(m.host.dir, "keychain-item-"+m.host.conn+":password")); err != nil || !strings.Contains(string(data), base64.StdEncoding.EncodeToString([]byte(askSecret))) {
		t.Errorf("the hosting Mac's item: %q, %v", data, err)
	}
	if files, _ := filepath.Glob(filepath.Join(m.viewed, "keychain-item-*")); len(files) != 0 {
		t.Errorf("the viewing Mac holds %v", files)
	}
	if got := m.ask(t, "", ""); got.Question != nil {
		t.Errorf("still asked: %+v", got.Question)
	}
	m.tap.noSecrets()
	m.wire.mu.Lock()
	defer m.wire.mu.Unlock()
	seen := m.wire.seen.String()
	if !strings.Contains(seen, m.q.ID) {
		t.Fatalf("nothing recorded: %q", seen)
	}
	for _, secret := range []string{askSecret, base64.StdEncoding.EncodeToString([]byte(askSecret)), url.QueryEscape(askSecret)} {
		if strings.Contains(seen, secret) {
			t.Errorf("the secret crossed to the viewing Mac: %q", seen)
		}
	}
}

func TestPeerQuestion_FirstWins(t *testing.T) {
	m := newTwoMacs(t)
	if got := m.ask(t, m.q.ID, "never"); got.Outcome != "done" {
		t.Fatalf("outcome %q", got.Outcome)
	}
	if got := offerOf(t, m.host.conn); got != sshconn.OfferNever {
		t.Errorf("offer %q", got)
	}
	if got := answer(t, m.host.client, m.id, m.q.ID, "save"); got != "expired" {
		t.Errorf("the hosting Mac, second: %q", got)
	}
	if got := m.ask(t, m.q.ID, "save"); got.Outcome != "expired" {
		t.Errorf("the other Mac, late: %q", got.Outcome)
	}
}

// oneOff is a viewing daemon whose held capability points at base.
func oneOff(t *testing.T, base string) *DaemonClient {
	t.Helper()
	api, client, _ := testDaemon(t)
	api.SetPeerClientForTest(insecureNoRedirectClient())
	if base != "" {
		if err := api.remoteCaps.Put("s1", base, "", "a-capability"); err != nil {
			t.Fatal(err)
		}
	}
	return client
}

func nothingThere(t *testing.T, client *DaemonClient) {
	t.Helper()
	if got, err := client.PeerSSHQuestion("s1", "", ""); err != nil || got.Question != nil || got.Outcome != "" {
		t.Errorf("read = %+v, %v; want no question", got, err)
	}
	if got, err := client.PeerSSHQuestion("s1", "q1", "save"); err != nil || got.Outcome != "unreachable" {
		t.Errorf("answer = %+v, %v; want unreachable", got, err)
	}
}

// A host from before the route: its mux knows no such path.
func TestPeerQuestion_OldHost(t *testing.T) {
	for _, status := range []int{http.StatusNotFound, http.StatusMethodNotAllowed, http.StatusForbidden} {
		old := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, `{"outcome":"saved","question":{"id":"q1"}}`, status)
		}))
		t.Cleanup(old.Close)
		nothingThere(t, oneOff(t, old.URL))
	}
	// An outcome this build doesn't know is not passed on.
	odd := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"outcome":"your password is hunter2","question":{"id":"q1"}}`))
	}))
	t.Cleanup(odd.Close)
	nothingThere(t, oneOff(t, odd.URL))
}

func TestPeerQuestion_HostGone(t *testing.T) {
	gone := httptest.NewTLSServer(http.NotFoundHandler())
	gone.Close()
	nothingThere(t, oneOff(t, gone.URL))
	nothingThere(t, oneOff(t, "")) // no capability held
}
