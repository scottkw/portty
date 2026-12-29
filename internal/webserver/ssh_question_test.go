package webserver

// Phase 29 (CRED-02, contract 8): the owner's other Mac reads and answers the
// question to save; a browser gets nothing, also with a write capability.

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/scottkw/portty/internal/relay"
	"github.com/scottkw/portty/internal/sshconn"
)

// fakeQuestions is the daemon's store with one SSH session.
type fakeQuestions struct {
	mu       sync.Mutex
	question *sshconn.SaveQuestion
	answered []string
}

func (f *fakeQuestions) SSHQuestion(sid string) (*sshconn.SaveQuestion, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if sid != ppSID {
		return nil, false
	}
	return f.question, true
}

func (f *fakeQuestions) AnswerSSHQuestion(_ context.Context, sid, id, action string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.answered = append(f.answered, sid+" "+id+" "+action)
	return "saved"
}

func (f *fakeQuestions) answers() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return strings.Join(f.answered, ",")
}

const (
	readBody   = `{}`
	answerBody = `{"id":"Q-ID-7f3","action":"save"}`
)

func newQuestionEnv(t *testing.T, o ppOpts) (*ppEnv, *fakeQuestions) {
	t.Helper()
	e := newPPEnv(t, o)
	f := &fakeQuestions{question: &sshconn.SaveQuestion{ID: "Q-ID-7f3", Kinds: []string{"passphrase"}, Replace: []string{"passphrase"}}}
	e.ws.SetSSHQuestions(f)
	return e, f
}

// ask posts body for sid as the owner's other Mac does, plus extra headers.
func (e *ppEnv) ask(t *testing.T, sid, capTok, contentType, body string, extra http.Header) answer {
	t.Helper()
	h := grantHdr(capTok, contentType)
	for k, v := range extra {
		h[k] = v
	}
	return e.send(t, http.MethodPost, "/api/peer/sessions/"+sid+"/ssh-question", h, strings.NewReader(body))
}

func TestPeerQuestion_Route(t *testing.T) {
	e, f := newQuestionEnv(t, ppOpts{})
	for body, want := range map[string]string{
		readBody:   `{"question":{"id":"Q-ID-7f3","kinds":["passphrase"],"replace":["passphrase"]}}`,
		answerBody: `{"outcome":"saved"}`,
	} {
		a := e.ask(t, e.sid, e.capTok, "application/json; charset=utf-8", body, nil)
		if a.status != http.StatusOK || strings.TrimSpace(a.body) != want {
			t.Errorf("%s = %d %q, want %q", body, a.status, a.body, want)
		}
		if a.hdr.Get("Cache-Control") != "no-store" || !strings.HasPrefix(a.hdr.Get("Content-Type"), "application/json") {
			t.Errorf("%s headers %v", body, a.hdr)
		}
	}
	if got := f.answers(); got != ppSID+" Q-ID-7f3 save" {
		t.Errorf("answers %q", got)
	}
	f.question = nil
	if a := e.ask(t, e.sid, e.capTok, "application/json", readBody, nil); strings.TrimSpace(a.body) != `{"question":null}` {
		t.Errorf("no question = %q", a.body)
	}
	before := f.answers()

	other, otherF := newQuestionEnv(t, ppOpts{who: whoIsAs(7)})
	refusals := map[string]func() answer{
		"garbage capability":     func() answer { return e.ask(t, e.sid, "not.a-token", "application/json", answerBody, nil) },
		"no capability":          func() answer { return e.ask(t, e.sid, "", "application/json", answerBody, nil) },
		"read-only capability":   func() answer { return e.ask(t, e.sid, issueCapFor(t, e.ws, e.sid, "read"), "application/json", answerBody, nil) },
		"foreign capability":     func() answer { return e.ask(t, e.sid, issueCapFor(t, e.ws, "another", "read,write"), "application/json", answerBody, nil) },
		"another account":        func() answer { return other.ask(t, other.sid, other.capTok, "application/json", answerBody, nil) },
		"text/plain":             func() answer { return e.ask(t, e.sid, e.capTok, "text/plain", answerBody, nil) },
		"no content type":        func() answer { return e.ask(t, e.sid, e.capTok, "", answerBody, nil) },
		"over 1 KiB":             func() answer { return e.ask(t, e.sid, e.capTok, "application/json", `{"pad":"`+strings.Repeat("a", 1100)+`"}`, nil) },
		"not JSON":               func() answer { return e.ask(t, e.sid, e.capTok, "application/json", `save`, nil) },
		"an action with no id":   func() answer { return e.ask(t, e.sid, e.capTok, "application/json", `{"action":"save"}`, nil) },
		"an id with no action":   func() answer { return e.ask(t, e.sid, e.capTok, "application/json", `{"id":"Q-ID-7f3"}`, nil) },
		"an unknown action":      func() answer { return e.ask(t, e.sid, e.capTok, "application/json", `{"id":"Q-ID-7f3","action":"show"}`, nil) },
		"a session that isn't SSH": func() answer {
			return e.ask(t, "shell", issueCapFor(t, shareShell(t, e), "shell", "read,write"), "application/json", answerBody, nil)
		},
	}
	var ref string
	for name, send := range refusals {
		t.Run(name, func(t *testing.T) {
			a := send()
			assertRefusedAnswer(t, a)
			if ref == "" {
				ref = a.sig()
			} else if a.sig() != ref {
				t.Errorf("answer differs:\n%s\nvs\n%s", a.sig(), ref)
			}
		})
	}
	if f.answers() != before || otherF.answers() != "" {
		t.Errorf("a refused request answered: %q, %q", f.answers(), otherF.answers())
	}
}

// shareShell enables a second session, which the store doesn't know as SSH.
func shareShell(t *testing.T, e *ppEnv) *WebServer {
	t.Helper()
	r, w := io.Pipe()
	_, in := io.Pipe()
	e.ws.manager.Create("shell", r, in, nil).MarkShell()
	e.ws.EnableSession("shell")
	t.Cleanup(func() { _ = w.Close(); _ = in.Close() })
	return e.ws
}

func TestPeerQuestion_BrowserRefused(t *testing.T) {
	e, f := newQuestionEnv(t, ppOpts{})
	for _, h := range [][2]string{
		{"Origin", e.ws.BaseURL()}, {"Origin", "null"}, {"Origin", "https://evil.example"}, {"Origin", ""},
		{"Sec-Fetch-Site", "same-origin"}, {"Sec-Fetch-Mode", "cors"}, {"Sec-Fetch-Dest", "empty"}, {"Sec-Fetch-User", "?1"},
	} {
		for _, body := range []string{readBody, answerBody} {
			a := e.ask(t, e.sid, e.capTok, "application/json", body, http.Header{h[0]: {h[1]}})
			t.Run(h[0]+" "+h[1], func(t *testing.T) { assertRefusedAnswer(t, a) })
		}
	}
	for _, m := range []string{http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodPut} {
		a := e.send(t, m, "/api/peer/sessions/"+e.sid+"/ssh-question", grantHdr(e.capTok, "application/json"), strings.NewReader(answerBody))
		if a.status != http.StatusNotFound && a.status != http.StatusMethodNotAllowed || strings.Contains(a.body, "Q-ID") {
			t.Errorf("%s = %d %q", m, a.status, a.body)
		}
	}
	if got := f.answers(); got != "" {
		t.Errorf("a browser answered: %q", got)
	}
}

// While a question is open, comes again and goes, a share viewer hears the link
// state and nothing else, and no list names it.
func TestPeerQuestion_BrowserSeesNothing(t *testing.T) {
	ws, client, _, _ := testServerWithLockedHub(t, ppSID)
	ws.SetSigningKey(capTestKey)
	f := &fakeQuestions{question: &sshconn.SaveQuestion{ID: "Q-ID-7f3", Kinds: []string{"passphrase"}, Replace: []string{"passphrase"}}}
	ws.SetSSHQuestions(f)
	e := &ppEnv{ws: ws, client: client, sid: ppSID, capTok: issueCapFor(t, ws, ppSID, "read,write")}
	hub, _ := ws.manager.Get(ppSID)
	conn := wpcDial(t, ws, client, ppSID, "read,write")
	wpcReplayMeta(t, conn)
	var seen strings.Builder
	hub.SetLink(sshconn.LinkUp)
	seen.WriteString(linkMeta(t, conn, sshconn.LinkUp))
	// The other Mac reads and answers; the daemon repeats the link meanwhile.
	e.ask(t, ppSID, e.capTok, "application/json", readBody, nil)
	e.ask(t, ppSID, e.capTok, "application/json", answerBody, nil)
	hub.RepeatLink()
	seen.WriteString(linkMeta(t, conn, sshconn.LinkUp))
	wsSend(t, conn, []byte{relay.MsgPing})
	wpcRead(t, conn, "a pong", func(typ byte, p []byte) bool {
		seen.Write(p)
		return typ == relay.MsgPong
	})
	for _, path := range []string{"/api/sessions?cap=" + e.capTok, "/api/sessions/" + ppSID + "/info?cap=" + e.capTok, "/api/sessions/meta", "/dashboard"} {
		a := e.send(t, http.MethodGet, path, nil, nil)
		if a.status != http.StatusOK {
			t.Errorf("GET %s = %d", strings.Split(path, "?")[0], a.status)
		}
		seen.WriteString(a.body)
	}
	for _, word := range []string{"Q-ID-7f3", "passphrase", "not_now", "saved", "ssh-question"} {
		if strings.Contains(seen.String(), word) {
			t.Errorf("a share viewer got %q: %q", word, seen.String())
		}
	}
}
