package relay

import (
	"encoding/json"
	"log"
	"net"
	"net/http"

	"github.com/coder/websocket"
	"github.com/scottkw/portty/internal/pty"
)

// Server is an HTTP handler that exposes relay sessions over WebSocket.
type Server struct {
	manager *HubManager
	backend pty.SessionBackend
	mux     *http.ServeMux
	// testReadOnly marks every new local subscriber read-only. Production never
	// sets it; only an in-package test does, to reach the pump's read-only
	// arms through a real connection.
	testReadOnly bool
}

// NewServer creates a Server backed by the given HubManager and SessionBackend
// and registers routes. backend is used to forward resize events from connected
// WebSocket clients to the underlying PTY.
func NewServer(manager *HubManager, backend pty.SessionBackend) *Server {
	s := &Server{
		manager: manager,
		backend: backend,
		mux:     http.NewServeMux(),
	}
	s.mux.HandleFunc("GET /sessions/{id}/ws", s.handleSession)
	s.mux.HandleFunc("GET /sessions", s.handleListSessions)
	return s
}

// ServeHTTP implements http.Handler by delegating to the internal mux.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

// handleSession upgrades the HTTP connection to WebSocket and starts pumping
// messages between the client and its session Hub.
//
// Hub.Join subscribes and captures the catch-up replay as one atomic step under
// the lock the drain loop records and broadcasts under, so every frame reaches
// the client exactly once: in the replay or via the Msgs channel. A ?resume=
// offset the ring still covers gets only the missed output (SHAR-07).
func (s *Server) handleSession(w http.ResponseWriter, r *http.Request) {
	sessionID := r.PathValue("id")

	// MC-05: parse client metadata from URL query params at upgrade time.
	// Local subscribers are never read-only; only the webserver sets ReadOnly,
	// from the verified capability's write perm.
	clientName := r.URL.Query().Get("client")
	if len(clientName) > 64 {
		clientName = clientName[:64] // cap identity name to prevent injection
	}

	hub, ok := s.manager.Get(sessionID)
	if !ok {
		http.Error(w, "session not found", http.StatusNotFound)
		return
	}

	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		// Phase 88 (CONTEXT D-08/D-09): loopback-only Origin allowlist
		// replaces InsecureSkipVerify. The relay is bound to 127.0.0.1
		// by daemon/api.go, so in normal operation all clients are
		// loopback. This allowlist is belt-and-suspenders for the
		// landmine case where the listener is ever rebound to a
		// non-loopback interface — a future maintainer must consciously
		// add the new origin, which is the friction we want.
		//
		// Port derivation (RESEARCH Pitfall 7 option a): the Server
		// struct does not own its listener (daemon/api.go does), so we
		// read the port from r.Host. Empty port -> empty allowlist ->
		// library falls back to same-Host check, which is also correct
		// for a loopback-only deployment.
		OriginPatterns: loopbackOriginPatterns(r.Host),
	})
	if err != nil {
		// websocket.Accept already wrote an HTTP error response.
		return
	}

	ctx := r.Context()

	// Create subscriber with a buffered channel. CloseSlow disconnects the client
	// when the buffer fills up, preventing a slow client from blocking fan-out.
	sub := &Subscriber{
		Msgs: make(chan []byte, 256),
		Name: clientName,

		ReadOnly: s.testReadOnly,
	}
	sub.CloseSlow = func() {
		conn.Close(websocket.StatusPolicyViolation, "too slow")
	}
	// An upgrade handoff's commit (RestartViewers): the client reconnects to
	// the new daemon with resume.
	sub.Restart = func() {
		conn.Close(websocket.StatusServiceRestart, CloseReasonServiceRestart)
	}

	sub.Origin = "local" // read by the grid bootstrap (Hub.ResizeClient)

	// Join subscribes and captures the catch-up replay atomically (SHAR-07):
	// every frame reaches this viewer exactly once, in the replay or in Msgs.
	resume, hasResume := ParseResume(r.URL.Query().Get("resume"))
	replay := hub.Join(sub, resume, hasResume)
	NotifyViewerCount(hub) // push updated viewer count to all clients
	defer func() {
		hub.Unsubscribe(sub)
		NotifyViewerCount(hub)
	}()
	defer conn.CloseNow()

	// VIEW-03: push authoritative host grid BEFORE scrollback replay so that
	// replayed raw bytes land in a correctly-sized terminal grid. Direct conn.Write
	// (not sub.Msgs) guarantees ordering before any queued live output.
	// Only for a known grid (INPT-06): Cols/Rows give the 220x50 fallback on a
	// never-sized hub, and a local tab that follows the server grid would
	// flash it on every new session; its own first report bootstraps the grid
	// and broadcasts it. The share server keeps the fallback push for web
	// guests, which only ever follow the host's grid until they claim.
	if c, r := hub.Cols(), hub.Rows(); hub.GridKnown() && c > 0 && r > 0 {
		if err := conn.Write(ctx, websocket.MessageBinary, MakeResizeFrame(uint16(c), uint16(r))); err != nil {
			return
		}
	}

	// Phase 175 (BUG-04, #119) / Phase 5 (SHAR-07): the catch-up replay, bracketed
	// by MsgMeta{replay} and MsgMeta{offset}. A full replay is byte-faithful raw
	// scrollback while the ring is intact (#109) and the live emulator's current
	// screen once it wrapped (M-51); a delta is only the ring bytes after the
	// client's resume offset. See Hub.Join.
	for _, f := range replay.Frames() {
		if err := conn.Write(ctx, websocket.MessageBinary, f); err != nil {
			return
		}
	}
	// Live frames held while the replay was written, then Msgs from here on (WR-01).
	for frames := hub.TakePending(sub); len(frames) > 0; frames = hub.TakePending(sub) {
		for _, f := range frames {
			if err := conn.Write(ctx, websocket.MessageBinary, f); err != nil {
				return
			}
		}
	}
	log.Printf("viewer-diag: replay session=%s conn=%d mode=%s bytes=%d resume=%t",
		DiagID(sessionID), sub.ID, replay.Mode, replay.Bytes(), hasResume)

	// Read pump — runs in a separate goroutine, parsing client -> PTY frames.
	//
	// Phase 115 / Issue #60: per-subscriber InputAbsorber filters OSC 10/11
	// + DA1 replies emitted by xterm.js in response to terminal queries
	// before they reach PTY stdin. The webserver-layer handleWSSRelay
	// applies the same absorber for the web-share path; this one catches
	// the daemon-direct attach path used by the Wails desktop GUI and by
	// CLI `portty attach`. State must persist across MsgInput frames
	// because envelopes may split across frames.
	readDone := make(chan struct{})
	absorber := hub.NewInputAbsorber()
	in := hub.OpenInput(sub) // INPT-01: queue input so the pump never blocks on the PTY
	pongs := NewPongOwed()
	go func() {
		defer close(readDone)
		defer in.Close() // queued frames are still delivered after the socket goes
		for {
			_, msg, err := conn.Read(ctx)
			if err != nil {
				return
			}
			msgType, payload, err := ParseFrame(msg)
			if err != nil {
				continue
			}
			// 0x30-0x37 are RETIRED (chat, presence, typing, alias, inject, self):
			// no case and no default arm, so old clients' frames are dropped.
			switch msgType {
			case MsgInput:
				if !sub.ReadOnly { // MC-03: discard input for read-only clients
					filtered := absorber.Filter(payload)
					if len(filtered) > 0 {
						if IsUserInput(filtered) { // INPT-06: typing claims; terminal auto-replies never do
							_ = hub.NoteTyping(sub)
						}
						// ErrInputClosed (the session is ending, or its PTY write failed) is not
						// an exit: the write pump closes with "session ended" on hub.Done, and
						// returning here would race that with an abnormal close or drop a
						// live hub's viewer into a reconnect loop (WR-04). Input is dropped.
						_ = in.Write(filtered)
					}
				}
			case MsgResize2:
				// INPT-06: a claim takes the grid, a report only stores the size.
				if cols, rows, claim, ok := ParseResize(payload); ok && !sub.ReadOnly {
					if claim {
						_ = hub.ClaimGrid(sub, cols, rows)
					} else {
						_ = hub.ResizeClient(sub, cols, rows)
					}
				}
			case MsgPathClick:
				// PATH-02: a click resolves on its own goroutine, so the pump keeps
				// answering pings. Read-only subscribers are refused here and in
				// Hub.PathClick (MC-03).
				if !sub.ReadOnly {
					hub.PathClick(sub, payload)
				}
			case MsgReconnect:
				// SSHT-07: the capability to type, checked here and in the hub. The
				// payload is ignored: nothing a viewer sends picks what is connected to.
				if !sub.ReadOnly {
					hub.RequestReconnect(sub)
				}
			case MsgPing:
				// INPT-02: the write pump writes it ahead of queued output.
				// No WebSocket heartbeat on this loopback relay.
				pongs.Owe()
			}
		}
	}()

	// Write pump — forwards Hub broadcast frames to the WebSocket client.
	WritePump(ctx, conn, hub, sub, pongs, readDone)
}

// loopbackOriginPatterns returns the allowlist of origin patterns
// authorised to open a relay WebSocket. Three classes of caller exist:
//
//  1. Browsers connecting via http(s)://127.0.0.1:<port> or
//     http(s)://localhost:<port> — the dashboard and (in future) any
//     locally-served HTML.
//  2. The Wails desktop webview, whose origin is wails://wails.localhost
//     (macOS, Linux) or http://wails.localhost (Windows). Production
//     builds have no port; dev builds expose a Vite HMR port. Both
//     forms must be matched. The wails.localhost host is reserved by
//     the Wails runtime and cannot be impersonated by an external
//     browser, so allow-listing it does not weaken the loopback
//     security boundary.
//  3. CLI / Go HTTP clients (no Origin header) — coder/websocket allows
//     these unconditionally per its Accept() docs ("empty Origin
//     header is allowed").
//
// If host cannot be split into host:port, the loopback IP-port
// patterns are omitted but the Wails patterns are kept — the daemon
// always binds the relay to 127.0.0.1 anyway, so the GUI must still
// reach it across the wails:// → 127.0.0.1 origin boundary.
//
// CONTEXT D-09: schemes included because the relay may be fronted by
// TLS in a future deployment; both "localhost" and "127.0.0.1" included
// because browsers and tools emit either form.
func loopbackOriginPatterns(host string) []string {
	// Production startURL by platform (Wails v2.12.0):
	//   macOS / Linux: wails://wails/         → Origin: wails://wails
	//   Windows:       http://wails.localhost → Origin: http://wails.localhost
	// Dev mode appends ".localhost" + the Vite HMR port:
	//   macOS / Linux: wails://wails.localhost:<port>
	//   Windows:       http://wails.localhost:<port>
	// All four combinations must be permitted; only `wails.localhost` and
	// `wails` are reserved Wails-runtime hosts that an external browser
	// cannot impersonate.
	wails := []string{
		"wails://wails",             // production macOS / Linux
		"wails://wails.localhost:*", // dev macOS / Linux
		"http://wails.localhost",    // production Windows
		"http://wails.localhost:*",  // dev Windows
	}
	_, port, err := net.SplitHostPort(host)
	if err != nil || port == "" {
		return wails
	}
	return append(wails,
		"http://localhost:"+port,
		"http://127.0.0.1:"+port,
		"https://localhost:"+port,
		"https://127.0.0.1:"+port,
	)
}

// LoopbackOriginPatterns is the exported wrapper around loopbackOriginPatterns,
// letting the daemon's remote-WS proxy (internal/daemon/remote_ws_proxy.go) reuse
// the exact same inbound-Origin allowlist that handleSession uses for the local
// relay WebSocket. It delegates to the unexported helper so the pattern slice is
// defined in exactly one place (T-134-06-01 spoofing mitigation: the proxy's
// inbound websocket.Accept must apply the same loopback/Wails allowlist).
func LoopbackOriginPatterns(host string) []string { return loopbackOriginPatterns(host) }

// NotifyViewerCount pushes a MsgMeta frame with the current viewer count
// to all subscribers. Must be called AFTER Subscribe/Unsubscribe returns
// (outside hub.mu) to avoid deadlock.
func NotifyViewerCount(hub *Hub) {
	count := hub.SubscriberCount()
	frame := MakeMeta(MetaPayload{ViewerCount: &count})
	hub.BroadcastMeta(frame)
}

// handleListSessions returns a JSON array of currently registered session IDs.
func (s *Server) handleListSessions(w http.ResponseWriter, r *http.Request) {
	ids := s.manager.SessionIDs()
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(ids); err != nil {
		http.Error(w, "failed to encode sessions", http.StatusInternalServerError)
	}
}
