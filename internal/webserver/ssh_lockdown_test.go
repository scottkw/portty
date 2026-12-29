package webserver

// Phase 28 (SSHT-09): the same lockdown for a viewer that arrives through the
// share server (a browser, the iPhone, another Mac), whatever it sends.

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/scottkw/portty/internal/relay"
)

func TestSSHLockdown_ShareViewer(t *testing.T) {
	const sid = "sess-ssh-locked"
	ws, client, ptyW, ptyIn := testServerWithLockedHub(t, sid)
	ws.SetSigningKey(capTestKey)
	png := wpcPNGFile(t)

	conn := wpcDial(t, ws, client, sid, "read,write")
	if m := wpcReplayMeta(t, conn); m["ssh"] != true || m["pathClick"] != nil {
		t.Errorf("replay meta %v, want ssh true and no pathClick key", m)
	}
	ro := wpcDial(t, ws, client, sid, "read")
	if m := wpcReplayMeta(t, ro); m["ssh"] != true {
		t.Errorf("read-only replay meta %v, want ssh true", m)
	}
	ro.CloseNow() //nolint:errcheck
	wpcPrint(t, conn, ptyW, "\x1b]52;c;?\x07"+png+"\r\nServing on http://localhost:8000/\r\n% ", "localhost:8000")

	send := func(frame []byte) {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := conn.Write(ctx, websocket.MessageBinary, frame); err != nil {
			t.Fatalf("write: %v", err)
		}
	}
	const reply = "\x1b]52;c;U0VDUkVU\x07"
	send(relay.MakeInputFrame([]byte(reply)))
	send(relay.MakeInputFrame([]byte(reply[:1]))) // cut after ESC
	send(relay.MakeInputFrame([]byte(reply[1:])))
	for i := range len(reply) {
		send(relay.MakeInputFrame([]byte(reply[i : i+1])))
	}
	wpcClick(t, conn, png)
	send(relay.MakeInputFrame([]byte("ok\r")))

	// The two cut replies leave their empty frame and no content.
	const want = "\x1b]52;\x07\x1b]52;\x07ok\r"
	var got []byte
	for len(got) < len(want) {
		got = append(got, readPipeWithTimeout(t, ptyIn, 2*time.Second)...)
	}
	if string(got) != want {
		t.Errorf("the PTY got %q, want %q", got, want)
	}

	e := &ppEnv{ws: ws, client: client, sid: sid}
	token := issueCapFor(t, ws, sid, "read,write")
	assertRefusedAnswer(t, e.grant(t, 8000, token))

	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	for {
		_, msg, err := conn.Read(ctx)
		if err != nil {
			break // the window ended with nothing
		}
		typ, payload, perr := relay.ParseFrame(msg)
		var m map[string]any
		if perr == nil && (typ == relay.MsgPreview || (typ == relay.MsgMeta && json.Unmarshal(payload, &m) == nil && m["notice"] != nil)) {
			t.Fatalf("the path click was answered with frame type 0x%02x", typ)
		}
	}

	// Positive control: the same request on the same output of a shell session.
	hub, ok := ws.manager.Get(sid)
	if !ok {
		t.Fatal("no hub")
	}
	hub.MarkShell()
	if a := e.grant(t, 8000, token); a.status != http.StatusOK {
		t.Errorf("shell session: port grant = %d %q", a.status, a.body)
	}
}
