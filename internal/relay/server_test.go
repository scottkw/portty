package relay

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/scottkw/portty/internal/testutil"
)

// setupTestServer creates a test HTTP server with a relay Server backed by a
// HubManager. The PTY is simulated by an io.Pipe pair:
//   - ptyWrite: callers write PTY output here (simulates PTY -> Hub direction)
//   - inputRead: callers read PTY input here (simulates client input arriving at PTY)
//
// Returns the httptest server, manager, ptyWrite, inputRead and the test session ID.
func setupTestServer(t *testing.T) (*httptest.Server, *HubManager, *io.PipeWriter, *io.PipeReader, string) {
	t.Helper()

	// ptyOutput pipe: hub reads from ptyOutputR, test writes to ptyOutputW.
	ptyOutputR, ptyOutputW := io.Pipe()

	// inputCapture pipe: hub writes to inputCaptureW, test reads from inputCaptureR.
	inputCaptureR, inputCaptureW := io.Pipe()

	const sessionID = "test-session"
	manager := NewHubManager()
	manager.Create(sessionID, ptyOutputR, inputCaptureW, nil)

	api := NewServer(manager, nil)
	// httptest's Close does not wait for hijacked (websocket) handlers; wait for
	// them so a handler's leave log can't land in a later test's log capture.
	var handlers sync.WaitGroup
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handlers.Add(1)
		defer handlers.Done()
		api.ServeHTTP(w, r)
	}))
	t.Cleanup(func() {
		srv.Close()
		manager.Shutdown()
		ptyOutputW.Close()
		inputCaptureW.Close()
		handlers.Wait()
	})

	return srv, manager, ptyOutputW, inputCaptureR, sessionID
}

// TestServer_CleanupJoinsHandlers guards setupTestServer's cleanup: once the
// subtest's cleanups have run, the websocket handler must have returned, so its
// viewer-diag leave line is already logged and cannot land in the next test's
// log capture. Without the handler join the leave line races the cleanup.
func TestServer_CleanupJoinsHandlers(t *testing.T) {
	buf := captureDiag(t)
	var sid string
	t.Run("serve", func(t *testing.T) {
		var srv *httptest.Server
		srv, _, _, _, sid = setupTestServer(t)
		dialWS(t, srv.URL, sid)
		join := "viewer-diag: join session=" + DiagID(sid) + " "
		testutil.WaitFor(t, 2*time.Second, func() bool { return strings.Contains(buf.String(), join) },
			"handler never subscribed:\n%s", buf.String())
	}) // t.Run returns after the subtest's cleanups: client close, then server cleanup
	leave := "viewer-diag: leave session=" + DiagID(sid) + " "
	if !strings.Contains(buf.String(), leave) {
		t.Fatalf("a websocket handler outlived its test server's cleanup (no leave line yet):\n%s", buf.String())
	}
}

// dialWS dials a WebSocket connection to the given test server for the given session.
func dialWS(t *testing.T, serverURL, sessionID string) *websocket.Conn {
	t.Helper()
	wsURL := "ws" + strings.TrimPrefix(serverURL, "http") + "/sessions/" + sessionID + "/ws"
	conn, _, err := websocket.Dial(context.Background(), wsURL, nil)
	if err != nil {
		t.Fatalf("dialWS: %v", err)
	}
	t.Cleanup(func() { conn.CloseNow() })
	return conn
}

// readFrame reads one binary message from the connection and returns (msgType, payload).
// Times out after 5 seconds.
func readFrame(t *testing.T, conn *websocket.Conn) (byte, []byte) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, msg, err := conn.Read(ctx)
	if err != nil {
		t.Fatalf("readFrame: %v", err)
	}
	msgType, payload, err := ParseFrame(msg)
	if err != nil {
		t.Fatalf("readFrame ParseFrame: %v", err)
	}
	return msgType, payload
}

// readDataFrame reads frames from conn, skipping any MsgMeta and MsgResize
// frames, and returns the first PTY-data frame. Used in tests that predate
// Phase 157 and only care about PTY output: meta and join-push resize frames
// are server-push housekeeping, not PTY data.
// Tests that must assert the ordering of the join-push resize should use
// readFrame directly instead.
func readDataFrame(t *testing.T, conn *websocket.Conn) (byte, []byte) {
	t.Helper()
	for {
		msgType, payload := readFrame(t, conn)
		if msgType == MsgMeta || msgType == MsgResize {
			continue // skip server-push housekeeping frames
		}
		return msgType, payload
	}
}

// dialWSWithQuery dials a WebSocket connection with optional query parameters appended.
func dialWSWithQuery(t *testing.T, serverURL, sessionID, query string) *websocket.Conn {
	t.Helper()
	wsURL := "ws" + strings.TrimPrefix(serverURL, "http") + "/sessions/" + sessionID + "/ws"
	if query != "" {
		wsURL += "?" + query
	}
	conn, _, err := websocket.Dial(context.Background(), wsURL, nil)
	if err != nil {
		t.Fatalf("dialWSWithQuery: %v", err)
	}
	t.Cleanup(func() { conn.CloseNow() })
	return conn
}

// TestServer_ClientNameQueryParam verifies MC-05: the ?client= query param is parsed
// and the subscriber count reflects the connected client.
func TestServer_ClientNameQueryParam(t *testing.T) {
	srv, manager, _, _, sessionID := setupTestServer(t)

	_ = dialWSWithQuery(t, srv.URL, sessionID, "client=macbook")

	hub, ok := manager.Get(sessionID)
	if !ok {
		t.Fatal("session not found in manager")
	}
	// The connection handler subscribes asynchronously; poll until it registers
	// rather than sleeping a fixed interval that races the Subscribe (issue #80).
	testutil.WaitFor(t, 2*time.Second, func() bool {
		return hub.SubscriberCount() >= 1
	}, "SubscriberCount stayed < 1: connection handler never registered the subscriber")
}

// waitTwoSubscribers waits until both dialled clients are subscribed. dialWS
// returns at the handshake and the server's Join comes later; a write before it
// reaches that client in its full replay, with the ring's 0x01 frame header.
func waitTwoSubscribers(t *testing.T, manager *HubManager, sessionID string) {
	t.Helper()
	hub, ok := manager.Get(sessionID)
	if !ok {
		t.Fatal("session not found in manager")
	}
	testutil.WaitFor(t, 2*time.Second, func() bool { return hub.SubscriberCount() >= 2 },
		"SubscriberCount stayed < 2: the server never joined both clients")
}

// TestHub_TwoClientsFanOut verifies criterion 1: two WS clients connected to the
// same session both receive the same PTY output simultaneously.
func TestHub_TwoClientsFanOut(t *testing.T) {
	srv, manager, ptyWrite, _, sessionID := setupTestServer(t)

	clientA := dialWS(t, srv.URL, sessionID)
	clientB := dialWS(t, srv.URL, sessionID)
	waitTwoSubscribers(t, manager, sessionID)

	// Write PTY output.
	const payload = "hello world"
	if _, err := ptyWrite.Write([]byte(payload)); err != nil {
		t.Fatalf("ptyWrite: %v", err)
	}

	// Both clients must receive MsgOutput with "hello world".
	gotTypeA, gotPayloadA := readDataFrame(t, clientA)
	gotTypeB, gotPayloadB := readDataFrame(t, clientB)

	if gotTypeA != MsgOutput {
		t.Errorf("clientA: got type 0x%02x, want MsgOutput (0x%02x)", gotTypeA, MsgOutput)
	}
	if string(gotPayloadA) != payload {
		t.Errorf("clientA: got payload %q, want %q", gotPayloadA, payload)
	}
	if gotTypeB != MsgOutput {
		t.Errorf("clientB: got type 0x%02x, want MsgOutput (0x%02x)", gotTypeB, MsgOutput)
	}
	if string(gotPayloadB) != payload {
		t.Errorf("clientB: got payload %q, want %q", gotPayloadB, payload)
	}
}

// TestHub_ReconnectScrollback verifies criterion 2: a disconnected client reconnects
// and receives scrollback replay then resumes live output.
func TestHub_ReconnectScrollback(t *testing.T) {
	srv, _, ptyWrite, _, sessionID := setupTestServer(t)

	// Client A connects and confirms receipt of first output.
	clientA := dialWS(t, srv.URL, sessionID)

	const before = "before disconnect"
	if _, err := ptyWrite.Write([]byte(before)); err != nil {
		t.Fatalf("ptyWrite before: %v", err)
	}
	readDataFrame(t, clientA) // consume — confirms receipt; clientA has it.

	// Disconnect clientA.
	clientA.CloseNow()

	// Write output that goes to scrollback only (no live subscribers).
	const during = "during disconnect"
	if _, err := ptyWrite.Write([]byte(during)); err != nil {
		t.Fatalf("ptyWrite during: %v", err)
	}

	// Small delay to ensure hub drain goroutine processes the write before client B connects.
	time.Sleep(20 * time.Millisecond)

	// Client B connects — simulates reconnect.
	clientB := dialWS(t, srv.URL, sessionID)

	// The first message client B receives may be a MsgMeta frame (viewer count update).
	// Skip meta frames to get to the scrollback snapshot (MsgOutput).
	snapshotType, snapshotPayload := readDataFrame(t, clientB)
	if snapshotType != MsgOutput {
		t.Errorf("snapshot msg type: got 0x%02x, want MsgOutput", snapshotType)
	}

	// The snapshot is the raw scrollback bytes, which is the concatenation of
	// MakeOutputFrame("before disconnect") + MakeOutputFrame("during disconnect").
	// After ParseFrame on the first byte we get the first segment type + the rest.
	// Actually the snapshot itself is the whole scrollback buffer (already framed).
	// We expect both strings to appear somewhere in the full snapshot.
	fullSnapshot := string(snapshotPayload)
	if !strings.Contains(fullSnapshot, before) {
		t.Errorf("snapshot missing %q; got: %q", before, fullSnapshot)
	}
	if !strings.Contains(fullSnapshot, during) {
		t.Errorf("snapshot missing %q; got: %q", during, fullSnapshot)
	}

	// Write live output after reconnect.
	const after = "after reconnect"
	if _, err := ptyWrite.Write([]byte(after)); err != nil {
		t.Fatalf("ptyWrite after: %v", err)
	}

	liveType, livePayload := readDataFrame(t, clientB)
	if liveType != MsgOutput {
		t.Errorf("live msg type: got 0x%02x, want MsgOutput", liveType)
	}
	if string(livePayload) != after {
		t.Errorf("live payload: got %q, want %q", livePayload, after)
	}
}

// TestHub_InputFanOut verifies criterion 3: input from any connected client reaches
// the PTY and produces output visible to all clients.
func TestHub_InputFanOut(t *testing.T) {
	srv, manager, ptyWrite, inputRead, sessionID := setupTestServer(t)

	clientA := dialWS(t, srv.URL, sessionID)
	clientB := dialWS(t, srv.URL, sessionID)
	waitTwoSubscribers(t, manager, sessionID)

	// Client A sends an input frame.
	inputFrame := MakeInputFrame([]byte("ls\n"))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := clientA.Write(ctx, websocket.MessageBinary, inputFrame); err != nil {
		t.Fatalf("clientA send input: %v", err)
	}

	// Read the input from the PTY side.
	gotInput := make([]byte, 3)
	if _, err := io.ReadFull(inputRead, gotInput); err != nil {
		t.Fatalf("inputRead: %v", err)
	}
	if string(gotInput) != "ls\n" {
		t.Errorf("PTY received %q, want %q", gotInput, "ls\n")
	}

	// Write output back to PTY (simulates PTY responding).
	const response = "file1 file2"
	if _, err := ptyWrite.Write([]byte(response)); err != nil {
		t.Fatalf("ptyWrite response: %v", err)
	}

	// Both clients receive the output.
	typeA, payloadA := readDataFrame(t, clientA)
	typeB, payloadB := readDataFrame(t, clientB)

	if typeA != MsgOutput || string(payloadA) != response {
		t.Errorf("clientA: got type=0x%02x payload=%q, want MsgOutput %q", typeA, payloadA, response)
	}
	if typeB != MsgOutput || string(payloadB) != response {
		t.Errorf("clientB: got type=0x%02x payload=%q, want MsgOutput %q", typeB, payloadB, response)
	}
}

// TestHub_SlowClientDisconnected verifies that a slow client (full send buffer) is
// disconnected while other clients continue receiving data uninterrupted.
//
// Design: slowClient never reads, so its 256-slot Msgs channel fills. normalClient
// reads actively in a concurrent goroutine so its channel stays drained.
// MsgMeta frames are sent on each subscribe event (SB-04), so slowClient receives
// 2 MsgMeta frames before the flood — we account for this by flooding with 300
// frames (> 256-2=254 remaining slots) to guarantee overflow.
func TestHub_SlowClientDisconnected(t *testing.T) {
	if testing.Short() {
		t.Skip("timing-sensitive under race detector and CI")
	}
	srv, _, ptyWrite, _, sessionID := setupTestServer(t)

	// Normal client that actively reads — drains concurrently with the flood so
	// its 256-slot Msgs channel never fills.
	normalClient := dialWS(t, srv.URL, sessionID)

	// Slow client — we dial it but never read from it, so its 256-entry channel fills up.
	slowClient := dialWS(t, srv.URL, sessionID)

	// Drain normalClient concurrently so its Msgs channel never overflows.
	normalDone := make(chan struct{})
	go func() {
		defer close(normalDone)
		for {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			_, _, err := normalClient.Read(ctx)
			cancel()
			if err != nil {
				return
			}
		}
	}()

	// Flood the PTY pipe with 300 distinct messages to overflow the slow client's buffer.
	// We write each message individually to maximize frame count.
	for i := range 300 {
		msg := []byte{byte(i & 0xFF), byte(i >> 8)}
		if _, err := ptyWrite.Write(msg); err != nil {
			// Pipe might be closed already; that's fine after enough writes.
			break
		}
	}

	// Slow client should have been disconnected (CloseSlow closes the WS connection).
	// Drain any buffered frames until we get the close error.
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
		_, _, err := slowClient.Read(ctx)
		cancel()
		if err != nil {
			// Expected — connection was closed by CloseSlow.
			return
		}
	}
	t.Error("slowClient: expected connection to be closed within 5s, but it remained open")
}

// TestRelayJoin_PushesResizeBeforeScrollback asserts VIEW-03 on the relay path:
// a guest's first non-meta frame is a 0x02 MsgResize with the hub's authoritative
// grid (cols=120, rows=30) and it arrives BEFORE the scrollback snapshot.
func TestRelayJoin_PushesResizeBeforeScrollback(t *testing.T) {
	srv, manager, ptyWrite, _, sessionID := setupTestServer(t)

	hub, ok := manager.Get(sessionID)
	if !ok {
		t.Fatal("hub not found in manager")
	}

	// Create a synthetic local subscriber so ResizeClient accepts the call and
	// stamps the hub's ptyCols/ptyRows to 120×30.
	localSub := &Subscriber{
		Origin: "local",
		Msgs:   make(chan []byte, 64),
	}
	localSub.CloseSlow = func() {}
	hub.Subscribe(localSub)
	if err := hub.ResizeClient(localSub, 120, 30); err != nil {
		t.Fatalf("ResizeClient: %v", err)
	}

	// Write PTY data so scrollback is non-empty — the ordering assertion only
	// makes sense if there is scrollback for the resize to precede.
	if _, err := ptyWrite.Write([]byte("terminal-output")); err != nil {
		t.Fatalf("ptyWrite: %v", err)
	}
	// Let the hub drain the PTY pipe into the scrollback buffer before the guest joins.
	testutil.WaitFor(t, 2*time.Second, func() bool {
		snap := hub.ScrollbackSnapshot()
		return len(snap) > 0
	}, "scrollback never populated")

	// Connect the guest.
	conn := dialWS(t, srv.URL, sessionID)

	// Read non-housekeeping frames in order, skipping MsgMeta
	// but NOT MsgResize so we can verify the ordering (resize arrives before scrollback).
	readOrdered := func() (byte, []byte) {
		for {
			typ, payload := readFrame(t, conn)
			if typ == MsgMeta {
				continue // skip server-push housekeeping frames
			}
			return typ, payload
		}
	}

	// The first non-meta frame must be the VIEW-03 resize push.
	firstType, firstPayload := readOrdered()
	if firstType != MsgResize {
		t.Fatalf("first non-meta frame: got type 0x%02x, want MsgResize (0x%02x)", firstType, MsgResize)
	}
	if len(firstPayload) != 4 {
		t.Fatalf("MsgResize payload length: got %d, want 4", len(firstPayload))
	}
	gotCols := int(uint16(firstPayload[0])<<8 | uint16(firstPayload[1]))
	gotRows := int(uint16(firstPayload[2])<<8 | uint16(firstPayload[3]))
	if gotCols != hub.Cols() || gotRows != hub.Rows() {
		t.Errorf("resize frame dims %dx%d don't match hub.Cols()/hub.Rows() %dx%d",
			gotCols, gotRows, hub.Cols(), hub.Rows())
	}
	if gotCols != 120 || gotRows != 30 {
		t.Errorf("resize frame: got %dx%d, want 120x30", gotCols, gotRows)
	}

	// The next non-meta frame must be the scrollback snapshot (MsgOutput),
	// proving the resize arrived BEFORE the replayed bytes.
	secondType, _ := readOrdered()
	if secondType != MsgOutput {
		t.Errorf("second non-meta frame: got type 0x%02x, want MsgOutput (0x%02x)", secondType, MsgOutput)
	}
}

// TestRelayJoin_NoGridPushWhenUnknown: a local viewer joining a never-sized
// hub gets no grid frame before the replay meta. Cols/Rows would give the
// 220x50 fallback, and a local tab that follows the server grid would flash
// it on every new session (INPT-06).
func TestRelayJoin_NoGridPushWhenUnknown(t *testing.T) {
	srv, _, _, _, sessionID := setupTestServer(t)
	conn := dialWS(t, srv.URL, sessionID)
	typ, payload := readFrame(t, conn)
	if typ == MsgResize {
		t.Fatalf("a never-sized hub pushed a grid frame %v at join", payload)
	}
	if typ != MsgMeta {
		t.Fatalf("first frame type 0x%02x, want the replay meta", typ)
	}
}

// readJoinReplay reads frames up to the offset meta and returns the replay
// mode, the concatenated replay output and the offset.
func readJoinReplay(t *testing.T, conn *websocket.Conn) (string, []byte, uint64) {
	t.Helper()
	mode := ""
	var out []byte
	for {
		typ, payload := readFrame(t, conn)
		switch typ {
		case MsgOutput:
			if mode == "" {
				t.Fatalf("output before the replay meta: %q", payload)
			}
			out = append(out, payload...)
		case MsgMeta:
			var m MetaPayload
			if err := json.Unmarshal(payload, &m); err != nil {
				t.Fatalf("meta json: %v", err)
			}
			if m.Replay != nil {
				mode = *m.Replay
			}
			if m.Offset != nil {
				if mode == "" {
					t.Fatal("offset meta before the replay meta")
				}
				return mode, out, *m.Offset
			}
		}
	}
}

// TestRelay_ResumeDelta: the local relay speaks the same replay contract as the
// share server; a reconnect with the offset meta value gets only missed output.
func TestRelay_ResumeDelta(t *testing.T) {
	srv, manager, ptyW, _, sid := setupTestServer(t)
	hub, _ := manager.Get(sid)
	write := func(s string) {
		want := hub.scrollback.End() + uint64(1+len(s))
		if _, err := io.WriteString(ptyW, s); err != nil {
			t.Fatal(err)
		}
		testutil.WaitFor(t, 2*time.Second, func() bool { return hub.scrollback.End() >= want }, "hub never recorded %q", s)
	}

	write("SEEN-OUTPUT\r\n")
	conn := dialWS(t, srv.URL, sid)
	mode, out, off := readJoinReplay(t, conn)
	if mode != ReplayFull || !strings.Contains(string(out), "SEEN-OUTPUT") {
		t.Fatalf("first join: mode %q out %q, want full with SEEN-OUTPUT", mode, out)
	}
	conn.CloseNow()

	write("MISSED-OUTPUT\r\n")
	conn2 := dialWSWithQuery(t, srv.URL, sid, fmt.Sprintf("resume=%d", off))
	mode, out, end := readJoinReplay(t, conn2)
	if mode != ReplayDelta || !strings.Contains(string(out), "MISSED-OUTPUT") || strings.Contains(string(out), "SEEN-OUTPUT") {
		t.Fatalf("resume join: mode %q out %q, want delta with only MISSED-OUTPUT", mode, out)
	}
	if end <= off {
		t.Fatalf("offset meta %d, want > %d", end, off)
	}
}

// TestRelay_PingGetsPong: the local relay answers MsgPing with MsgPong too, so
// every endpoint speaks the same app-level liveness protocol (SHAR-07).
func TestRelay_PingGetsPong(t *testing.T) {
	srv, _, _, _, sid := setupTestServer(t)
	conn := dialWS(t, srv.URL, sid)
	readJoinReplay(t, conn)
	if err := conn.Write(context.Background(), websocket.MessageBinary, []byte{MsgPing}); err != nil {
		t.Fatalf("write ping: %v", err)
	}
	for {
		if typ, _ := readFrame(t, conn); typ == 0x04 { // fails after 5s without a pong
			return
		}
	}
}

// TestRestartViewers_Close1012 (UPGR-02): at a handoff's commit every relay
// viewer gets 1012 service restart, which clients retry (never 1000 session
// ended), and the returned channel waits for the close handshake.
func TestRestartViewers_Close1012(t *testing.T) {
	srv, manager, _, _, sid := setupTestServer(t)
	conn := dialWS(t, srv.URL, sid)
	hub, _ := manager.Get(sid)
	testutil.WaitFor(t, 2*time.Second, func() bool { return hub.SubscriberCount() == 1 }, "viewer never joined")

	done := hub.RestartViewers()
	select {
	case <-done:
		t.Fatal("RestartViewers finished before the viewer answered the close")
	case <-time.After(200 * time.Millisecond):
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var err error
	for err == nil {
		_, _, err = conn.Read(ctx)
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("RestartViewers never finished")
	}
	if code := websocket.CloseStatus(err); code != websocket.StatusServiceRestart {
		t.Fatalf("close %v (%v), want 1012", code, err)
	}
	var ce websocket.CloseError
	if !errors.As(err, &ce) || ce.Reason != CloseReasonServiceRestart {
		t.Fatalf("close reason %q, want %q", ce.Reason, CloseReasonServiceRestart)
	}
	if IsTerminalClose(err) {
		t.Fatal("IsTerminalClose: a restart close must be retried")
	}
	select {
	case <-hub.Done():
		t.Fatal("RestartViewers ended the session")
	default:
	}
}

// TestRestartViewers_NilRestartFallsBack: a subscriber without Restart is
// closed through CloseSlow, and the channel still closes.
func TestRestartViewers_NilRestartFallsBack(t *testing.T) {
	hub := NewHub("restart", nil, nil, DefaultScrollbackBytes, nil)
	slow := make(chan struct{})
	hub.Subscribe(&Subscriber{Msgs: make(chan []byte, 1), CloseSlow: func() { close(slow) }})
	select {
	case <-hub.RestartViewers():
	case <-time.After(2 * time.Second):
		t.Fatal("RestartViewers never finished")
	}
	select {
	case <-slow:
	default:
		t.Fatal("CloseSlow was not called")
	}
}

// TestRestartViewers_NoSubscribers: nothing to close, so the channel is
// closed at once.
func TestRestartViewers_NoSubscribers(t *testing.T) {
	hub := NewHub("restart", nil, nil, DefaultScrollbackBytes, nil)
	select {
	case <-hub.RestartViewers():
	default:
		t.Fatal("channel not closed for a hub without viewers")
	}
}
