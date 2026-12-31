package daemon

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"os"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/scottkw/portty/internal/sshconn"
	"github.com/scottkw/portty/internal/tailnet"
)

// DaemonClient is a typed Go client that communicates with the daemon API
// over a Unix socket or Windows named pipe.
type DaemonClient struct {
	http *http.Client
	base string
	ctx  context.Context // nil: context.Background(); see WithContext
	link *lastLink       // a supervisor's last report (ReportLink)
}

// WithContext returns a copy of c whose requests end when ctx does, so a
// cancel unblocks a call to a daemon that accepted the connection and hung
// (V-05b; Quit All cancels the ensure, IN-07).
func (c *DaemonClient) WithContext(ctx context.Context) *DaemonClient {
	cc := *c
	cc.ctx = ctx
	return &cc
}

func (c *DaemonClient) reqCtx() context.Context {
	if c.ctx == nil {
		return context.Background()
	}
	return c.ctx
}

// NewDaemonClient creates a DaemonClient that dials the given daemon socket path.
// All HTTP requests use http://daemon as the base URL — the custom transport
// rewrites the actual network connection to the platform daemon socket.
func NewDaemonClient(socketPath string) *DaemonClient {
	transport := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return dialDaemonSocket(ctx, socketPath)
		},
	}
	return &DaemonClient{
		// A wedged daemon must not hang callers forever (review WR-05). Every
		// request here is a bounded JSON call (tailnet peers caps itself at 10 s),
		// except StreamDesktopShareEvents, which copies the client and lifts the bound.
		http: &http.Client{Transport: transport, Timeout: 30 * time.Second},
		base: "http://daemon",
		link: &lastLink{sending: make(chan struct{}, 1)},
	}
}

// Health returns nil if the daemon is reachable and returns {"status":"ok"}.
func (c *DaemonClient) Health() error {
	var h HealthResponse
	return c.doJSON(http.MethodGet, "/health", nil, &h)
}

// GetDaemonVersion returns the version reported by the daemon's health endpoint.
// It is empty if the daemon doesn't report a version (pre-v2.1.2). A failed
// read is an error, never "" (08-06-REVIEW IN-06: unknown is not a mismatch).
func (c *DaemonClient) GetDaemonVersion() (string, error) {
	var h HealthResponse
	if err := c.doJSON(http.MethodGet, "/health", nil, &h); err != nil {
		return "", err
	}
	return h.Version, nil
}

// HealthInfo reads /health once: version, API and handoff support.
func (c *DaemonClient) HealthInfo() (HealthResponse, error) {
	var h HealthResponse
	err := c.doJSON(http.MethodGet, "/health", nil, &h)
	return h, err
}

// DaemonAPI is the API version h reports; an absent "api" means 1, the
// v1.0/v1.1 route set (08-06-REVIEW-FIX IN-03).
func DaemonAPI(h HealthResponse) int {
	if h.API == 0 {
		return 1
	}
	return h.API
}

// MinDaemonAPI is the lowest daemon API this GUI and CLI can use; below it
// they say "update needed" (UPGR-04). 1 keeps a v1.1 daemon (no "api" field)
// usable after Not Now or --keep-daemon. A var so tests and vmpreview raise it.
var MinDaemonAPI = 1

// ListSessions returns all current sessions.
func (c *DaemonClient) ListSessions() ([]SessionInfo, error) {
	var sessions []SessionInfo
	if err := c.doJSON(http.MethodGet, "/sessions", nil, &sessions); err != nil {
		return nil, err
	}
	if sessions == nil {
		sessions = []SessionInfo{}
	}
	return sessions, nil
}

// CreateSession creates a new login-shell session and returns its ID.
// Empty workDir starts in the home directory.
// cols and rows specify the initial PTY dimensions; pass 0 for defaults (80x24).
func (c *DaemonClient) CreateSession(name, workDir string, cols, rows int) (string, error) {
	req := CreateRequest{Name: name, WorkDir: workDir, Cols: cols, Rows: rows}
	var resp CreateResponse
	if err := c.doJSON(http.MethodPost, "/sessions", req, &resp); err != nil {
		return "", err
	}
	return resp.ID, nil
}

// KillSession terminates the given session.
func (c *DaemonClient) KillSession(id string) error {
	return c.doJSON(http.MethodDelete, "/sessions/"+id, nil, nil)
}

// RenameSession changes the display name of a session.
func (c *DaemonClient) RenameSession(id, name string) error {
	return c.doJSON(http.MethodPatch, "/sessions/"+id+"/name", RenameRequest{Name: name}, nil)
}

// GetSessionTailLines returns the last n plain-text lines from the session's
// scrollback buffer, with ANSI escape sequences and framing bytes stripped.
// Phase 132 / CARD-07.
func (c *DaemonClient) GetSessionTailLines(id string, n int) ([]string, error) {
	var resp TailLinesResponse
	if err := c.doJSON(http.MethodGet, fmt.Sprintf("/sessions/%s/tail?n=%d", id, n), nil, &resp); err != nil {
		return nil, err
	}
	return resp.Lines, nil
}

// GetSessionStyledTailLines returns the last n styled-cell lines from the
// session's scrollback buffer via GET /sessions/{id}/styled-tail.
// Phase 139 / CARD-05.
func (c *DaemonClient) GetSessionStyledTailLines(id string, n int) ([][]StyledSpan, error) {
	var resp StyledTailLinesResponse
	if err := c.doJSON(http.MethodGet, fmt.Sprintf("/sessions/%s/styled-tail?n=%d", id, n), nil, &resp); err != nil {
		return nil, err
	}
	return resp.Lines, nil
}

// GetStartMinimized returns the persisted start-minimized preference.
func (c *DaemonClient) GetStartMinimized() (bool, error) {
	var resp map[string]bool
	if err := c.doJSON(http.MethodGet, "/settings/start-minimized", nil, &resp); err != nil {
		return false, err
	}
	return resp["startMinimized"], nil
}

// SetStartMinimized persists the start-minimized preference.
func (c *DaemonClient) SetStartMinimized(val bool) error {
	return c.doJSON(http.MethodPatch, "/settings/start-minimized",
		map[string]bool{"startMinimized": val}, nil)
}

// GetAppearance returns the persisted Appearance override (system|light|dark).
func (c *DaemonClient) GetAppearance() (string, error) {
	var resp map[string]string
	if err := c.doJSON(http.MethodGet, "/settings/appearance", nil, &resp); err != nil {
		return "", err
	}
	return resp["appearance"], nil
}

// SetAppearance persists the Appearance override; the daemon rejects values
// outside system|light|dark.
func (c *DaemonClient) SetAppearance(v string) error {
	return c.doJSON(http.MethodPatch, "/settings/appearance",
		map[string]string{"appearance": v}, nil)
}

// GetTerminalFont returns the persisted Terminal Font.
func (c *DaemonClient) GetTerminalFont() (TerminalFont, error) {
	var f TerminalFont
	err := c.doJSON(http.MethodGet, "/settings/terminal-font", nil, &f)
	return f, err
}

// SetTerminalFont persists the Terminal Font; the daemon validates it.
func (c *DaemonClient) SetTerminalFont(f TerminalFont) error {
	return c.doJSON(http.MethodPatch, "/settings/terminal-font", f, nil)
}

// GetPluginSettings fetches the persisted plugin enable/disable preferences.
func (c *DaemonClient) GetPluginSettings() (PluginSettings, error) {
	var resp PluginSettings
	if err := c.doJSON(http.MethodGet, "/settings/plugins", nil, &resp); err != nil {
		return PluginSettings{}, err
	}
	return resp, nil
}

// SetPluginSettings persists the plugin enable/disable preferences via the
// daemon API. The full PluginSettings struct is sent in the body (full
// replace semantic; the route is PATCH for consistency with surrounding
// settings routes, not for partial-update semantics).
func (c *DaemonClient) SetPluginSettings(s PluginSettings) error {
	return c.doJSON(http.MethodPatch, "/settings/plugins", s, nil)
}

// SetSearchConfig persists ONLY the SearchConfig sub-key of PluginSettings via
// the daemon API. Phase 94-07 WR-03 gap closure — the find bar must not race
// PluginsSection's stale local edit buffer by writing the full PluginSettings
// from a snapshot prop. This sub-key writer routes to the engine's
// SetSearchConfig method which mutates only e.pluginSettings.SearchConfig
// under the engine mutex.
func (c *DaemonClient) SetSearchConfig(cfg SearchConfig) error {
	return c.doJSON(http.MethodPatch, "/settings/search-config", cfg, nil)
}

// SetWebLinksConfig persists ONLY the WebLinksConfig sub-key of PluginSettings
// via the daemon API. Phase 95 LNK-05 / LNK-06 — mirrors Phase 94-07
// SetSearchConfig. Routes to engine.SetWebLinksConfig which mutates only
// e.pluginSettings.WebLinksConfig under the engine mutex, preserving
// PluginsSection's edit buffer for unrelated plugin booleans.
func (c *DaemonClient) SetWebLinksConfig(cfg WebLinksConfig) error {
	return c.doJSON(http.MethodPatch, "/settings/web-links-config", cfg, nil)
}

// SetImageConfig persists ONLY the ImageConfig sub-key of PluginSettings via
// the daemon API. Phase 96 IMG-02 — mirrors Phase 95 SetWebLinksConfig and
// Phase 94-07 SetSearchConfig. Routes to engine.SetImageConfig which mutates
// only e.pluginSettings.ImageConfig under the engine mutex, preserving
// PluginsSection's edit buffer for unrelated plugin booleans.
//
// The daemon validates StorageLimit is in [1, 1000] MB; out-of-range values
// surface as a non-nil error from this call (HTTP 400 from the handler).
func (c *DaemonClient) SetImageConfig(cfg ImageConfig) error {
	return c.doJSON(http.MethodPatch, "/settings/image-config", cfg, nil)
}

// GetRelayPort returns the TCP port the daemon's relay server is listening on.
func (c *DaemonClient) GetRelayPort() (int, error) {
	var resp RelayPortResponse
	if err := c.doJSON(http.MethodGet, "/relay-port", nil, &resp); err != nil {
		return 0, err
	}
	return resp.Port, nil
}

// ShutdownDaemon sends POST /shutdown to terminate the daemon process.
// Connection-reset errors are expected (daemon exits before response completes)
// and are treated as success, unless a daemon still answers /health on a
// fresh connection (a takeover after a handoff): it gets /shutdown once more.
// A daemon frozen for a handoff answers 503: it is waited out (doRetrying)
// and still returned as an error once the wait is spent.
func (c *DaemonClient) ShutdownDaemon() error {
	hc := *c.http
	hc.Timeout = 2 * time.Second                  // per attempt
	deadline := time.Now().Add(frozenRetryBudget) // IN-03 (it2): one budget for both posts
	post := func() (*http.Response, error) {
		return c.doRetrying(&hc, deadline, func() (*http.Request, error) {
			return http.NewRequestWithContext(c.reqCtx(), http.MethodPost, c.base+"/shutdown", nil)
		})
	}
	resp, err := post()
	if err != nil && c.answersAfterDrop(&hc, err) {
		resp, err = post() // IN-05: once, to the daemon that still answers
	}
	if err != nil {
		// Connection reset is expected — daemon exited. Treat as success.
		return nil
	}
	resp.Body.Close()
	if resp.StatusCode == http.StatusServiceUnavailable {
		return fmt.Errorf("daemon API POST /shutdown: status %d", resp.StatusCode)
	}
	return nil
}

// errNotStale: the daemon answering is this build's, so a restart must not
// stop it (a takeover moved the sessions to it).
var errNotStale = errors.New("the daemon answering is this build's; not stopping it")

// shutdownIfStale is a restart's /shutdown (DEBT-08): it reads /health and
// posts /shutdown over one connection, so the post can only reach the process
// whose version it checked, and it stops that process only if it is from
// another build (errNotStale otherwise). Unlike ShutdownDaemon it never sends
// on a second connection: a handoff that commits while the post waits out the
// freeze drops the connection, and the sessions' new daemon serves the socket.
// A dropped or unreadable connection is no answer and stops nothing.
func (c *DaemonClient) shutdownIfStale() error {
	tr, ok := c.http.Transport.(*http.Transport)
	if !ok || tr.DialContext == nil {
		return errors.New("daemon client has no socket dialer")
	}
	conn, err := tr.DialContext(c.reqCtx(), "unix", "daemon")
	if err != nil {
		return err
	}
	var used atomic.Bool
	pinned := &http.Transport{
		DialContext: func(context.Context, string, string) (net.Conn, error) {
			if used.Swap(true) {
				return nil, errors.New("connection to the checked daemon closed")
			}
			return conn, nil
		},
		MaxConnsPerHost: 1,
	}
	defer func() {
		pinned.CloseIdleConnections()
		if !used.Load() {
			conn.Close()
		}
	}()
	hc := &http.Client{Transport: pinned, Timeout: 2 * time.Second}
	send := func(method, path string) (*http.Response, error) {
		req, err := http.NewRequestWithContext(c.reqCtx(), method, c.base+path, nil)
		if err != nil {
			return nil, err
		}
		return hc.Do(req)
	}
	resp, err := send(http.MethodGet, "/health")
	if err != nil {
		return err
	}
	var h HealthResponse
	err = json.NewDecoder(resp.Body).Decode(&h)
	_, _ = io.Copy(io.Discard, resp.Body) // to EOF, or the transport drops the pinned connection
	resp.Body.Close()
	if err != nil {
		return err
	}
	if !StaleVersion(h.Version) {
		return errNotStale
	}
	deadline := time.Now().Add(frozenRetryBudget)
	for {
		resp, err := send(http.MethodPost, "/shutdown")
		if err != nil {
			return err
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusServiceUnavailable || resp.Header.Get("Retry-After") == "" {
			return nil
		}
		if time.Now().Add(time.Second).After(deadline) {
			return fmt.Errorf("daemon API POST /shutdown: status %d", resp.StatusCode)
		}
		time.Sleep(time.Second) // frozen for a handoff: ask the same process again
	}
}

// answersAfterDrop reports whether, after err ended a /shutdown, a daemon
// still answers /health on a fresh connection (IN-05). During a handoff the
// exiting old daemon drops connections while a takeover keeps the sessions,
// so a drop alone does not prove the sessions' daemon stopped. A timeout is a
// hung daemon, not a drop: Quit All does not wait on it a second time.
// Whichever version answers is the one that owns the socket now.
func (c *DaemonClient) answersAfterDrop(hc *http.Client, err error) bool {
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() || c.reqCtx().Err() != nil {
		return false
	}
	c.http.CloseIdleConnections() // a pooled connection may still lead to the exiting daemon
	req, err := http.NewRequestWithContext(c.reqCtx(), http.MethodGet, c.base+"/health", nil)
	if err != nil {
		return false
	}
	resp, err := hc.Do(req)
	if err != nil {
		return false
	}
	resp.Body.Close()
	return true
}

// frozenRetryBudget bounds how long a mutating call waits out a daemon frozen
// for a handoff. It must outlast 09-04's worst-case 503 window, maxFrozen
// (19 s), by one Retry-After wait; a 09-04 test pins that. A var so tests can
// shrink it.
var frozenRetryBudget = 20 * time.Second

// doRetrying sends the request newReq builds with hc, and sends a mutating one
// again while the daemon answers 503 with Retry-After (09-04's handoff freeze)
// or 429 with Retry-After (a preview still streaming on that session),
// waiting Retry-After seconds (1 s if unreadable, at most 2 s) each time, until
// deadline (now + frozenRetryBudget for one call); then the last 503 is
// returned. The first attempt is always sent. A GET is never
// retried: a frozen daemon still serves reads. A 503 without Retry-After is
// no freeze (e.g. Tailscale off) and is returned at once.
func (c *DaemonClient) doRetrying(hc *http.Client, deadline time.Time, newReq func() (*http.Request, error)) (*http.Response, error) {
	for {
		req, err := newReq()
		if err != nil {
			return nil, err
		}
		resp, err := hc.Do(req)
		waitable := resp != nil && (resp.StatusCode == http.StatusServiceUnavailable || resp.StatusCode == http.StatusTooManyRequests)
		if err != nil || req.Method == http.MethodGet || !waitable || resp.Header.Get("Retry-After") == "" {
			return resp, err
		}
		wait := time.Second
		if s, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && s > 0 {
			wait = min(time.Duration(s)*time.Second, 2*time.Second)
		}
		if time.Now().Add(wait).After(deadline) {
			return resp, nil
		}
		resp.Body.Close()
		select {
		case <-time.After(wait):
		case <-req.Context().Done():
			return nil, req.Context().Err()
		}
	}
}

// RegenerateSigningKey rotates the HMAC signing key (D-16 panic button).
// Every old link stops verifying; shares are re-minted with new links.
func (c *DaemonClient) RegenerateSigningKey() error {
	return c.doJSON(http.MethodPost, "/capability/regenerate-key", nil, nil)
}

// ListTailnetPeers returns discovered tailnet peers running Portty.
func (c *DaemonClient) ListTailnetPeers() ([]tailnet.Peer, error) {
	var peers []tailnet.Peer
	if err := c.doJSON(http.MethodGet, "/tailnet/peers", nil, &peers); err != nil {
		return nil, err
	}
	if peers == nil {
		peers = []tailnet.Peer{}
	}
	return peers, nil
}

// GetSessionShare reports whether a session is shared and returns its link.
func (c *DaemonClient) GetSessionShare(id string) (ShareResponse, error) {
	var resp ShareResponse
	err := c.doJSON(http.MethodGet, "/sessions/"+id+"/share", nil, &resp)
	return resp, err
}

// SetSessionShared turns sharing on or off. Share failures come back as
// *ShareError carrying a stable code.
func (c *DaemonClient) SetSessionShared(id string, shared bool) (ShareResponse, error) {
	b, err := json.Marshal(ShareRequest{Shared: shared})
	if err != nil {
		return ShareResponse{}, err
	}
	// Retried like every write: a share-on that meets a handoff's freeze lands
	// on whichever daemon serves after it (WR-01 it2).
	resp, err := c.doRetrying(c.http, time.Now().Add(frozenRetryBudget), func() (*http.Request, error) {
		req, err := http.NewRequestWithContext(c.reqCtx(), http.MethodPut, c.base+"/sessions/"+id+"/share", bytes.NewReader(b))
		if err == nil {
			req.Header.Set("Content-Type", "application/json")
		}
		return req, err
	})
	if err != nil {
		return ShareResponse{}, fmt.Errorf("do request: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		var e ShareErrorResponse
		if json.Unmarshal(body, &e) == nil && e.Error != "" {
			return ShareResponse{}, &ShareError{Code: e.Error, Detail: e.Detail}
		}
		return ShareResponse{}, fmt.Errorf("daemon API PUT share: status %d: %s", resp.StatusCode, body)
	}
	var out ShareResponse
	if err := json.Unmarshal(body, &out); err != nil {
		return ShareResponse{}, fmt.Errorf("decode response: %w", err)
	}
	return out, nil
}

// DesktopStatus reads the always-available desktop's state.
func (c *DaemonClient) DesktopStatus() (DesktopStatusResponse, error) {
	var resp DesktopStatusResponse
	err := c.doJSON(http.MethodGet, "/desktop", nil, &resp)
	return resp, err
}

// DesktopStatusAsGUI is DesktopStatus from the running GUI: it also tells the
// daemon the GUI is present, which makes the GUI the lapse notification's sender.
func (c *DaemonClient) DesktopStatusAsGUI() (DesktopStatusResponse, error) {
	var resp DesktopStatusResponse
	err := c.doJSON(http.MethodGet, "/desktop?gui=1", nil, &resp)
	return resp, err
}

// ClaimDesktopLapse asks to be the sender of lapse seq's notification; true
// means this caller won and must post it.
func (c *DaemonClient) ClaimDesktopLapse(seq int) (bool, error) {
	var resp LapseClaimResponse
	err := c.doJSON(http.MethodPost, "/desktop/lapse-claim", lapseClaimRequest{LapseSeq: seq}, &resp)
	return resp.Claimed, err
}

// SetDesktopAlwaysAvailable turns the desktop link on or off. Refusals come
// back as *ShareError carrying a stable code (tailscale_off, https_off,
// tailscale_userspace, port_in_use, start_failed).
func (c *DaemonClient) SetDesktopAlwaysAvailable(on bool) (DesktopResponse, error) {
	b, err := json.Marshal(DesktopRequest{AlwaysAvailable: on})
	if err != nil {
		return DesktopResponse{}, err
	}
	resp, err := c.doRetrying(c.http, time.Now().Add(frozenRetryBudget), func() (*http.Request, error) {
		req, err := http.NewRequestWithContext(c.reqCtx(), http.MethodPut, c.base+"/desktop", bytes.NewReader(b))
		if err == nil {
			req.Header.Set("Content-Type", "application/json")
		}
		return req, err
	})
	if err != nil {
		return DesktopResponse{}, fmt.Errorf("do request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		var e ShareErrorResponse
		if json.Unmarshal(body, &e) == nil && e.Error != "" {
			return DesktopResponse{}, &ShareError{Code: e.Error, Detail: e.Detail}
		}
		return DesktopResponse{}, fmt.Errorf("daemon API PUT desktop: status %d: %s", resp.StatusCode, body)
	}
	var out DesktopResponse
	if err := json.Unmarshal(body, &out); err != nil {
		return DesktopResponse{}, fmt.Errorf("decode response: %w", err)
	}
	return out, nil
}

// DesktopLink returns the always-available link; an error while the desktop is
// off or its server is not running.
func (c *DaemonClient) DesktopLink() (string, error) {
	var out struct {
		URL string `json:"url"`
	}
	if err := c.doJSON(http.MethodGet, "/desktop/link", nil, &out); err != nil {
		return "", err
	}
	return out.URL, nil
}

// DesktopPermissions reads the live Screen Recording and Accessibility grants
// from the daemon's fresh-process probe. A failed probe is an error, never
// false, false.
func (c *DaemonClient) DesktopPermissions() (sr, ax bool, err error) {
	var out DesktopPermissionsResponse
	if err := c.doJSON(http.MethodGet, "/desktop/permissions", nil, &out); err != nil {
		return false, false, err
	}
	return out.SR, out.AX, nil
}

// DesktopTestCapture asks the daemon for one still of the main display. A
// refusal the daemon words (needs_permission, timeout, capture_failed) comes
// back as code with a nil error; err is for a call that did not complete.
func (c *DaemonClient) DesktopTestCapture() (jpeg []byte, code string, err error) {
	resp, err := c.doRetrying(c.http, time.Now().Add(frozenRetryBudget), func() (*http.Request, error) {
		return http.NewRequestWithContext(c.reqCtx(), http.MethodPost, c.base+"/desktop/test-capture", nil)
	})
	if err != nil {
		return nil, "", fmt.Errorf("do request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, "", fmt.Errorf("read response: %w", err)
	}
	if resp.StatusCode == http.StatusOK {
		return body, "", nil
	}
	var e struct {
		Code string `json:"code"`
	}
	if json.Unmarshal(body, &e) == nil && e.Code != "" {
		return nil, e.Code, nil
	}
	return nil, "", fmt.Errorf("daemon API POST desktop/test-capture: status %d", resp.StatusCode)
}

// SendPreview errors, one per refusal the CLI words differently (11-08).
var (
	ErrPreviewNoSession   = errors.New("no such session")
	ErrPreviewEnded       = errors.New("the session has ended")
	ErrPreviewTooLarge    = errors.New("file is larger than 20 MB")
	ErrPreviewUnsupported = errors.New("unsupported file type")
	ErrPreviewBusy        = errors.New("a preview is still streaming")
)

// SendPreview hands a file's bytes to the session's viewers (POST
// /sessions/{id}/preview). name is the base name, sent percent-encoded; key
// is 32 lowercase hex identifying the file. No path is ever sent. It waits
// out a frozen daemon and a preview still streaming within frozenRetryBudget.
func (c *DaemonClient) SendPreview(sessionID, name, mime, key string, data []byte) (PreviewResponse, error) {
	resp, err := c.doRetrying(c.http, time.Now().Add(frozenRetryBudget), func() (*http.Request, error) {
		req, err := http.NewRequestWithContext(c.reqCtx(), http.MethodPost, c.base+"/sessions/"+sessionID+"/preview", bytes.NewReader(data))
		if err == nil {
			req.Header.Set("Content-Type", "application/octet-stream")
			req.Header.Set("X-Portty-Name", url.QueryEscape(name))
			req.Header.Set("X-Portty-Mime", mime)
			req.Header.Set("X-Portty-Key", key)
		}
		return req, err
	})
	if err != nil {
		return PreviewResponse{}, fmt.Errorf("do request: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	switch resp.StatusCode {
	case http.StatusAccepted:
		var out PreviewResponse
		if err := json.Unmarshal(body, &out); err != nil {
			return PreviewResponse{}, fmt.Errorf("decode response: %w", err)
		}
		return out, nil
	case http.StatusNotFound:
		return PreviewResponse{}, ErrPreviewNoSession
	case http.StatusConflict:
		return PreviewResponse{}, ErrPreviewEnded
	case http.StatusRequestEntityTooLarge:
		return PreviewResponse{}, ErrPreviewTooLarge
	case http.StatusUnsupportedMediaType:
		return PreviewResponse{}, ErrPreviewUnsupported
	case http.StatusTooManyRequests:
		return PreviewResponse{}, ErrPreviewBusy
	}
	return PreviewResponse{}, fmt.Errorf("daemon API POST preview: status %d: %s", resp.StatusCode, bytes.TrimSpace(body))
}

// ConnectPeer asks the daemon to connect to a session shared from another Mac
// (POST /peers/connect). Failures come back as *PeerConnectError.
func (c *DaemonClient) ConnectPeer(host, session string) (PeerConnectResponse, error) {
	b, err := json.Marshal(PeerConnectRequest{Host: host, Session: session})
	if err != nil {
		return PeerConnectResponse{}, err
	}
	resp, err := c.http.Post(c.base+"/peers/connect", "application/json", bytes.NewReader(b))
	if err != nil {
		return PeerConnectResponse{}, fmt.Errorf("do request: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		var e PeerConnectErrorResponse
		if json.Unmarshal(body, &e) == nil && e.Error != "" {
			return PeerConnectResponse{}, &PeerConnectError{Code: e.Error, Detail: e.Detail, Hosts: e.Hosts, Sessions: e.Sessions}
		}
		return PeerConnectResponse{}, fmt.Errorf("daemon API POST /peers/connect: status %d: %s", resp.StatusCode, body)
	}
	var out PeerConnectResponse
	if err := json.Unmarshal(body, &out); err != nil {
		return PeerConnectResponse{}, fmt.Errorf("decode response: %w", err)
	}
	return out, nil
}

// ConnectPeerDesktop asks the daemon to fetch host's standing desktop token into
// its memory (POST /peers/desktop). The answer carries the peer's full MagicDNS
// name and short name, never the token. Failures come back as *PeerConnectError.
func (c *DaemonClient) ConnectPeerDesktop(host string) (PeerDesktopResponse, error) {
	b, err := json.Marshal(PeerDesktopRequest{Host: host})
	if err != nil {
		return PeerDesktopResponse{}, err
	}
	resp, err := c.http.Post(c.base+"/peers/desktop", "application/json", bytes.NewReader(b))
	if err != nil {
		return PeerDesktopResponse{}, fmt.Errorf("do request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		var e PeerConnectErrorResponse
		if json.Unmarshal(body, &e) == nil && e.Error != "" {
			return PeerDesktopResponse{}, &PeerConnectError{Code: e.Error, Detail: e.Detail, Hosts: e.Hosts, Sessions: e.Sessions}
		}
		return PeerDesktopResponse{}, fmt.Errorf("daemon API POST /peers/desktop: status %d: %s", resp.StatusCode, body)
	}
	var out PeerDesktopResponse
	if err := json.Unmarshal(body, &out); err != nil {
		return PeerDesktopResponse{}, fmt.Errorf("decode response: %w", err)
	}
	return out, nil
}

// PeerDesktopLink returns the browser link (base URL + /desktop/?cap=<token>) of
// the desktop held for host (GET /peers/desktop/link). It makes no network call
// on the daemon; an error means no token is held.
func (c *DaemonClient) PeerDesktopLink(host string) (string, error) {
	resp, err := c.http.Get(c.base + "/peers/desktop/link?host=" + url.QueryEscape(host))
	if err != nil {
		return "", fmt.Errorf("do request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("daemon API GET /peers/desktop/link: status %d: %s", resp.StatusCode, bytes.TrimSpace(body))
	}
	var out PeerDesktopLinkResponse
	if err := json.Unmarshal(body, &out); err != nil {
		return "", fmt.Errorf("decode response: %w", err)
	}
	return out.URL, nil
}

// PortOpenError is a POST /peers/ports failure with a stable PortErr* code.
type PortOpenError struct{ Code string }

func (e *PortOpenError) Error() string { return e.Code }

// OpenRemotePort asks the daemon to open a loopback forward for a remote
// session's localhost URL (POST /peers/ports). Failures come back as
// *PortOpenError; a daemon whose mux lacks the route gives PortErrDaemonOutdated.
func (c *DaemonClient) OpenRemotePort(sessionID, rawURL string, consent bool) (PortOpenResponse, error) {
	b, err := json.Marshal(PortOpenRequest{SessionID: sessionID, URL: rawURL, Consent: consent})
	if err != nil {
		return PortOpenResponse{}, err
	}
	resp, err := c.http.Post(c.base+"/peers/ports", "application/json", bytes.NewReader(b))
	if err != nil {
		return PortOpenResponse{}, fmt.Errorf("do request: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		var e PortOpenErrorResponse
		if json.Unmarshal(body, &e) == nil && e.Error != "" {
			return PortOpenResponse{}, &PortOpenError{Code: e.Error}
		}
		if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusMethodNotAllowed {
			return PortOpenResponse{}, &PortOpenError{Code: PortErrDaemonOutdated}
		}
		return PortOpenResponse{}, fmt.Errorf("daemon API POST /peers/ports: status %d: %s", resp.StatusCode, bytes.TrimSpace(body))
	}
	var out PortOpenResponse
	if err := json.Unmarshal(body, &out); err != nil {
		return PortOpenResponse{}, fmt.Errorf("decode response: %w", err)
	}
	return out, nil
}

// SSHSessionError is a POST /ssh-sessions failure with a stable SSHErr* code.
type SSHSessionError struct{ Code, Detail string }

func (e *SSHSessionError) Error() string { return e.Code + ": " + e.Detail }

// CreateSSHSession asks the daemon for an SSH tab (POST /ssh-sessions) and
// returns its session ID. A refusal is an *SSHSessionError; a daemon whose mux
// lacks the route gives SSHErrOutdated.
func (c *DaemonClient) CreateSSHSession(req SSHSessionRequest) (string, error) {
	b, err := json.Marshal(req)
	if err != nil {
		return "", err
	}
	resp, err := c.doRetrying(c.http, time.Now().Add(frozenRetryBudget), func() (*http.Request, error) {
		r, err := http.NewRequestWithContext(c.reqCtx(), http.MethodPost, c.base+"/ssh-sessions", bytes.NewReader(b))
		if err == nil {
			r.Header.Set("Content-Type", "application/json")
		}
		return r, err
	})
	if err != nil {
		return "", fmt.Errorf("do request: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		var e SSHErrorResponse
		if json.Unmarshal(body, &e) == nil && e.Error != "" {
			return "", &SSHSessionError{Code: e.Error, Detail: e.Detail}
		}
		if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusMethodNotAllowed {
			return "", &SSHSessionError{Code: SSHErrOutdated}
		}
		return "", fmt.Errorf("daemon API POST /ssh-sessions: status %d: %s", resp.StatusCode, bytes.TrimSpace(body))
	}
	var out CreateResponse
	if err := json.Unmarshal(body, &out); err != nil {
		return "", fmt.Errorf("decode response: %w", err)
	}
	return out.ID, nil
}

// doJSON is a shared request/response helper. It marshals body (if non-nil),
// sends the request, checks the status code, and decodes result (if non-nil).
func (c *DaemonClient) doJSON(method, path string, body, result any) error {
	var b []byte
	if body != nil {
		var err error
		if b, err = json.Marshal(body); err != nil {
			return fmt.Errorf("marshal request: %w", err)
		}
	}

	resp, err := c.doRetrying(c.http, time.Now().Add(frozenRetryBudget), func() (*http.Request, error) {
		var reqBody io.Reader
		if body != nil {
			reqBody = bytes.NewReader(b)
		}
		req, err := http.NewRequestWithContext(c.reqCtx(), method, c.base+path, reqBody)
		if err != nil {
			return nil, fmt.Errorf("new request: %w", err)
		}
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		return req, nil
	})
	if err != nil {
		return fmt.Errorf("do request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		b, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("daemon API %s %s: status %d: %s", method, path, resp.StatusCode, string(b))
	}

	if result != nil && resp.StatusCode != http.StatusNoContent {
		if err := json.NewDecoder(resp.Body).Decode(result); err != nil {
			return fmt.Errorf("decode response: %w", err)
		}
	}

	return nil
}

// AskToSave is sshconn.Service, for the supervisor inside a session: it puts the
// question to its daemon and waits for the answer.
func (c *DaemonClient) AskToSave(ctx context.Context, q sshconn.SaveQuestion) (string, error) {
	id := os.Getenv("PORTTY_SESSION_ID")
	if id == "" {
		return "", errors.New("not in a Portty session")
	}
	var reply SSHQuestionAction
	// The service that took over may not have the link state: it goes first.
	err := c.supervisorRequest(ctx, http.MethodPost, "/sessions/"+url.PathEscape(id)+"/ssh-question", q, &reply,
		func() { c.resendLink(ctx) })
	return reply.Action, err
}

// lastLink is shared by the copies of a client. It is locked while the report is
// on its way, so a repeat of it can't land after a newer one. That can take as
// long as a service is waited for, so waiting for the lock ends with a context: a
// session's end must not be held back by it.
type lastLink struct {
	sending chan struct{} // holds one while it is locked
	report  *sshconn.LinkReport
}

func (l *lastLink) lock(ctx context.Context) error {
	select {
	case l.sending <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (l *lastLink) unlock() { <-l.sending }

// ReportLink is sshconn.Service: the supervisor's word for the state of its
// link. Any answer ends it, a 404 from a service without the route too.
func (c *DaemonClient) ReportLink(ctx context.Context, r sshconn.LinkReport) error {
	if err := c.link.lock(ctx); err != nil {
		return err
	}
	defer c.link.unlock()
	c.link.report = &r
	return c.sendLink(ctx)
}

// resendLink sends the last report again.
func (c *DaemonClient) resendLink(ctx context.Context) {
	if c.link.lock(ctx) != nil {
		return
	}
	defer c.link.unlock()
	if c.link.report != nil {
		_ = c.sendLink(ctx)
	}
}

// sendLink puts the last report; the caller holds its lock.
func (c *DaemonClient) sendLink(ctx context.Context) error {
	id := os.Getenv("PORTTY_SESSION_ID")
	if id == "" {
		return errors.New("not in a Portty session")
	}
	// A daemon that takes the request and never answers must not hold a Return.
	ctx, cancel := context.WithTimeout(ctx, 2*frozenRetryBudget)
	defer cancel()
	return c.supervisorRequest(ctx, http.MethodPut, "/sessions/"+url.PathEscape(id)+"/link", c.link.report, nil, nil)
}

// supervisorRequest is a supervisor's call to its daemon. It has no time limit
// of its own and ends with ctx. An update replaces the daemon, which breaks off
// a waiting request: one that ends without any answer is sent again, until
// frozenRetryBudget has passed since the daemon was last reached. Any answer
// ends it, a 404 from a daemon without the route too. again, when set, runs
// before the request is sent again. A nil result reads no body.
func (c *DaemonClient) supervisorRequest(ctx context.Context, method, path string, body, result any, again func()) error {
	b, err := json.Marshal(body)
	if err != nil {
		return err
	}
	hc := *c.http
	hc.Timeout = 0
	reached := time.Now()
	for {
		connected := false
		traced := httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{GotConn: func(httptrace.GotConnInfo) { connected = true }})
		resp, err := c.doRetrying(&hc, time.Now().Add(frozenRetryBudget), func() (*http.Request, error) {
			return http.NewRequestWithContext(traced, method, c.base+path, bytes.NewReader(b))
		})
		if err == nil {
			defer resp.Body.Close()
			if resp.StatusCode >= 400 {
				return fmt.Errorf("daemon API %s %s: status %d", method, path, resp.StatusCode)
			}
			if result == nil {
				return nil
			}
			return json.NewDecoder(resp.Body).Decode(result)
		}
		if connected { // it was there until now
			reached = time.Now()
		}
		if ctx.Err() != nil || time.Since(reached) >= frozenRetryBudget {
			return err
		}
		c.http.CloseIdleConnections()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(250 * time.Millisecond):
		}
		if again != nil {
			again()
		}
	}
}

// SSHSaveQuestion is the open question to save of a session on this Mac, nil
// for none.
func (c *DaemonClient) SSHSaveQuestion(sessionID string) (*sshconn.SaveQuestion, error) {
	var q sshconn.SaveQuestion
	if err := c.doJSON(http.MethodGet, "/sessions/"+url.PathEscape(sessionID)+"/ssh-question", nil, &q); err != nil || q.ID == "" {
		return nil, err
	}
	return &q, nil
}

// AnswerSSHSave answers it and returns what became of the answer.
func (c *DaemonClient) AnswerSSHSave(sessionID, id, action string) (string, error) {
	var reply SSHQuestionOutcome
	err := c.doJSON(http.MethodPut, "/sessions/"+url.PathEscape(sessionID)+"/ssh-question", SSHQuestionAnswer{ID: id, Action: action}, &reply)
	return reply.Outcome, err
}

// SyncSignIn turns a switch of a saved sign-in (POST /ssh-signins).
func (c *DaemonClient) SyncSignIn(req SyncSignInRequest) (SyncSignInResponse, error) {
	var reply SyncSignInResponse
	err := c.doJSON(http.MethodPost, "/ssh-signins", req, &reply)
	return reply, err
}

// PeerSSHQuestion reads (no id, no action) or answers the question of a session
// this Mac views on another one.
func (c *DaemonClient) PeerSSHQuestion(sessionID, id, action string) (SSHPeerReply, error) {
	var reply SSHPeerReply
	err := c.doJSON(http.MethodPost, "/peers/ssh-question", SSHPeerQuestion{SessionID: sessionID, ID: id, Action: action}, &reply)
	return reply, err
}
