package relay

// Phase 29 (SSHT-06, SSHT-07): the link state of a hub, and Reconnect.

import (
	"encoding/json"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/scottkw/portty/internal/sshconn"
)

// links returns the link states queued for sub, leaving its queue empty. A
// joined sub has no write pump here, so its frames are in pending.
func links(t *testing.T, h *Hub, sub *Subscriber) (states []string) {
	t.Helper()
	for frames := h.TakePending(sub); len(frames) > 0; frames = h.TakePending(sub) {
		for _, f := range frames {
			sub.Msgs <- f
		}
	}
	for {
		select {
		case f := <-sub.Msgs:
			var m MetaPayload
			if f[0] == MsgMeta && json.Unmarshal(f[1:], &m) == nil && m.Link != nil {
				states = append(states, *m.Link)
			}
		default:
			return states
		}
	}
}

func replayMeta(r Replay) string { return string(r.Frames()[0][1:]) }

func TestHubLink_Broadcast(t *testing.T) {
	hub := NewHub("link", strings.NewReader(""), nil, DefaultScrollbackBytes, nil)
	a, _ := previewSub()
	b, _ := previewSub()
	if m := replayMeta(hub.Join(a, 0, false)); strings.Contains(m, "link") {
		t.Errorf("a session that never reported: replay meta %s", m)
	}
	hub.Join(b, 0, false)
	links(t, hub, a)
	links(t, hub, b)

	hub.SetLink(sshconn.LinkLost)
	hub.SetLink(sshconn.LinkLost)
	for name, sub := range map[string]*Subscriber{"a": a, "b": b} {
		if got := links(t, hub, sub); len(got) != 1 || got[0] != sshconn.LinkLost {
			t.Errorf("%s got %q, want lost once", name, got)
		}
	}
	later, _ := previewSub()
	if m := replayMeta(hub.Join(later, 0, false)); !strings.Contains(m, `"link":"lost"`) {
		t.Errorf("a later joiner's replay meta %s", m)
	}

	// A shell runs no supervisor, so it never has a state.
	shell := NewHub("shell", strings.NewReader(""), nil, DefaultScrollbackBytes, nil)
	shell.MarkShell()
	shell.SetLink(sshconn.LinkLost)
	if got := shell.Link(); got != "" {
		t.Errorf("shell hub link = %q", got)
	}
}

func TestHubLink_OnePress(t *testing.T) {
	hub := NewHub("press", strings.NewReader(""), nil, DefaultScrollbackBytes, nil)
	var woken atomic.Int32
	hub.OnReconnect(func() { woken.Add(1) })
	sub, _ := previewSub()
	hub.Subscribe(sub)
	ro, _ := previewSub()
	ro.ReadOnly = true
	hub.Subscribe(ro)
	gone, _ := previewSub()
	hub.Subscribe(gone)
	hub.Unsubscribe(gone)

	for _, state := range []string{"", sshconn.LinkUp, sshconn.LinkConnecting, sshconn.LinkGone} {
		if state != "" {
			hub.SetLink(state)
		}
		hub.RequestReconnect(sub)
		if got := hub.Link(); got != state || woken.Load() != 0 {
			t.Fatalf("in %q: link %q, woken %d", state, got, woken.Load())
		}
	}

	hub.SetLink(sshconn.LinkLost)
	hub.RequestReconnect(ro)
	hub.RequestReconnect(gone)
	hub.RequestReconnect(nil)
	if hub.Link() != sshconn.LinkLost || woken.Load() != 0 {
		t.Fatalf("a viewer that may not: link %q, woken %d", hub.Link(), woken.Load())
	}
	links(t, hub, sub)

	var wg sync.WaitGroup
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			hub.RequestReconnect(sub)
		}()
	}
	wg.Wait()
	if n := woken.Load(); n != 1 || hub.Link() != sshconn.LinkConnecting {
		t.Errorf("woken %d times, link %q; want 1 and connecting", n, hub.Link())
	}
	if got := links(t, hub, sub); len(got) != 1 || got[0] != sshconn.LinkConnecting {
		t.Errorf("broadcast %q, want connecting once", got)
	}
}

func TestRelay_ReconnectFrame(t *testing.T) {
	for name, readOnly := range map[string]bool{"writer": false, "read only": true} {
		t.Run(name, func(t *testing.T) {
			srv, hub, _, sid := pcServer(t, readOnly)
			hub.userShell.Store(false) // pcServer's hub is a shell's
			var woken atomic.Int32
			hub.OnReconnect(func() { woken.Add(1) })
			hub.SetLink(sshconn.LinkLost)

			v := dialWS(t, srv.URL, sid)
			readJoinReplay(t, v)
			pcSend(t, v, []byte{MsgReconnect, 'o', 't', 'h', 'e', 'r'}) // a payload says nothing
			pcFence(t, v)                                               // handled before the ping
			wantState, wantWoken := sshconn.LinkConnecting, int32(1)
			if readOnly {
				wantState, wantWoken = sshconn.LinkLost, 0
			}
			if hub.Link() != wantState || woken.Load() != wantWoken {
				t.Errorf("link %q, woken %d; want %q and %d", hub.Link(), woken.Load(), wantState, wantWoken)
			}
		})
	}
}

// Phase 29: a question to save comes or goes, and the Mac app, which hears the
// link, asks for it. The frame holds nothing but the state.
func TestHubLink_Repeat(t *testing.T) {
	hub := NewHub("again", strings.NewReader(""), nil, DefaultScrollbackBytes, nil)
	sub, _ := previewSub()
	hub.Join(sub, 0, false)
	links(t, hub, sub)
	hub.RepeatLink()
	if got := links(t, hub, sub); len(got) != 0 {
		t.Errorf("repeated a state never reported: %q", got)
	}
	hub.SetLink(sshconn.LinkUp)
	links(t, hub, sub)
	hub.RepeatLink()
	hub.RepeatLink()
	frames := hub.TakePending(sub)
	for _, f := range frames {
		sub.Msgs <- f
	}
	for range 2 {
		select {
		case f := <-sub.Msgs:
			if string(f[1:]) != `{"link":"up"}` {
				t.Errorf("repeated frame %s", f[1:])
			}
		default:
			t.Fatal("not repeated")
		}
	}
}
