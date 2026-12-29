package webserver

// Phase 29 (SSHT-06, SSHT-07): what a browser, the iPhone or another Mac gets
// about a lost link, and what it may send.

import (
	"context"
	"encoding/json"
	"io"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/scottkw/portty/internal/relay"
	"github.com/scottkw/portty/internal/sshconn"
)

// linkMeta reads conn until a meta frame with a link state, and returns the
// frame's JSON.
func linkMeta(t *testing.T, conn *websocket.Conn, want string) (text string) {
	t.Helper()
	wpcRead(t, conn, "link "+want, func(typ byte, payload []byte) bool {
		var m relay.MetaPayload
		if typ == relay.MsgMeta && json.Unmarshal(payload, &m) == nil && m.Link != nil && *m.Link == want {
			text = string(payload)
			return true
		}
		return false
	})
	return text
}

func wsSend(t *testing.T, conn *websocket.Conn, frame []byte) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := conn.Write(ctx, websocket.MessageBinary, frame); err != nil {
		t.Fatalf("write: %v", err)
	}
}

func TestWebShare_ReconnectFrame(t *testing.T) {
	const sid = "sess-ssh-reconnect"
	ws, client, _, ptyIn := testServerWithLockedHub(t, sid)
	ws.SetSigningKey(capTestKey)
	hub, _ := ws.manager.Get(sid)
	var woken atomic.Int32
	hub.OnReconnect(func() { woken.Add(1) })
	hub.SetLink(sshconn.LinkLost)

	ro := wpcDial(t, ws, client, sid, "read")
	if m := wpcReplayMeta(t, ro); m["link"] != sshconn.LinkLost {
		t.Errorf("read-only replay meta %v, want link lost", m)
	}
	// The pong says the frame before it was handled.
	wsSend(t, ro, []byte{relay.MsgReconnect})
	wsSend(t, ro, []byte{relay.MsgPing})
	wpcRead(t, ro, "a pong", func(typ byte, _ []byte) bool { return typ == relay.MsgPong })
	if hub.Link() != sshconn.LinkLost || woken.Load() != 0 {
		t.Fatalf("read-only: link %q, woken %d", hub.Link(), woken.Load())
	}

	rw := wpcDial(t, ws, client, sid, "read,write")
	wpcReplayMeta(t, rw)
	wsSend(t, rw, append([]byte{relay.MsgReconnect}, "other-host"...))
	linkMeta(t, rw, sshconn.LinkConnecting)
	linkMeta(t, ro, sshconn.LinkConnecting)
	if woken.Load() != 1 {
		t.Errorf("woken %d times, want 1", woken.Load())
	}
	// Nothing was typed.
	wsSend(t, rw, relay.MakeInputFrame([]byte("x")))
	if got := readPipeWithTimeout(t, ptyIn, 2*time.Second); string(got) != "x" {
		t.Errorf("the PTY got %q, want only the typed x", got)
	}
}

// The state is one word: no server, user or connection name goes with it.
func TestWebShare_LinkNamesNothing(t *testing.T) {
	const sid = "sess-ssh-names"
	ws, client, ptyW, _ := testServerWithLockedHub(t, sid)
	ws.SetSigningKey(capTestKey)
	hub, _ := ws.manager.Get(sid)

	conn := wpcDial(t, ws, client, sid, "read,write")
	wpcReplayMeta(t, conn)
	var metas []string
	for _, state := range []string{sshconn.LinkUp, sshconn.LinkLost, sshconn.LinkConnecting, sshconn.LinkUp, sshconn.LinkGone} {
		hub.SetLink(state)
		metas = append(metas, linkMeta(t, conn, state))
	}
	_, _ = io.WriteString(ptyW, "tester@secret-host\r\n")
	want := []string{`{"link":"up"}`, `{"link":"lost"}`, `{"link":"connecting"}`, `{"link":"up"}`, `{"link":"gone"}`}
	if !slices.Equal(metas, want) || strings.Contains(strings.Join(metas, ""), "secret-host") {
		t.Errorf("link metas %q, want %q", metas, want)
	}
}
