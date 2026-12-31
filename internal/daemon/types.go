package daemon

import "github.com/scottkw/portty/internal/sshconn"

// SessionInfo is the JSON-serialisable representation of a session.
type SessionInfo struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	State       string `json:"state"`
	Status      string `json:"status"` // running/exited/errored, derived from State + ExitCode
	CreatedAt   string `json:"createdAt"`
	Hostname    string `json:"hostname"`
	WebEnabled  bool   `json:"webEnabled"`
	ViewerCount int    `json:"viewerCount"`        // Phase 168 / FIX-04, D-03: number of remote (web-origin) viewers only — excludes the app's own internal Origin=="local" WebSocket subscribers
	ExitCode    *int   `json:"exitCode,omitempty"` // nil while running; set when State is "stopped"
	Duration    *int   `json:"duration,omitempty"` // seconds since CreatedAt; set when State is "stopped"
	WorkDir     string `json:"workDir"`            // Phase 131 / GRID-02: EvalSymlinks-resolved session working directory; populated from engine.sessionWorkDirs map; enables Hub card grouping by directory
	// SSH is what an SSH session connected to; nil is a shell session.
	SSH *SSHInfo `json:"ssh,omitempty"`
}

// SSHInfo describes an SSH session, captured when it connected.
type SSHInfo struct {
	Alias        string `json:"alias,omitempty"`        // the ssh config alias
	ConnectionID string `json:"connectionId,omitempty"` // or the saved connection
	Name         string `json:"name"`                   // the connection's name at connect
	Server       string `json:"server"`                 // what the session last connected to
	// Link is the link state (sshconn.LinkUp and so on), filled when a list is
	// made; "" = none reported.
	Link string `json:"link,omitempty"`
	// Identity is that server as ssh evaluated it, user@host:port; "" = not
	// reported yet, or by an older build. ShareStopped: sharing ended because the
	// tab went on to another server, and it hasn't been shared since.
	Identity     string `json:"identity,omitempty"`
	ShareStopped bool   `json:"shareStopped,omitempty"`
}

// SSHSessionRequest is the request body for POST /ssh-sessions. It names a
// connection and never carries a host, argument or option: the daemon builds
// the command (CONN-05).
type SSHSessionRequest struct {
	// Exactly one of the two.
	Alias        string `json:"alias,omitempty"`
	ConnectionID string `json:"connectionId,omitempty"`
	Name         string `json:"name"` // the tab's name; "" = the connection's
	Cols         int    `json:"cols,omitempty"`
	Rows         int    `json:"rows,omitempty"`
}

// SSH session error codes.
const (
	SSHErrInvalid    = "invalid_connection"
	SSHErrNotFound   = "not_found"
	SSHErrKeyMissing = "key_missing" // detail = the path as saved
	SSHErrOutdated   = "daemon_outdated"
	SSHErrFailed     = "failed"
)

// SSHErrorResponse is the body of a failed POST /ssh-sessions.
type SSHErrorResponse struct {
	Error  string `json:"error"`
	Detail string `json:"detail,omitempty"`
}

// CreateRequest is the request body for POST /sessions. Legacy "cli" and
// "args" keys from older clients are ignored: every session is a login shell.
type CreateRequest struct {
	Name    string `json:"name"`
	WorkDir string `json:"workDir"`
	Cols    int    `json:"cols,omitempty"`
	Rows    int    `json:"rows,omitempty"`
}

// CreateResponse is the response body for POST /sessions.
type CreateResponse struct {
	ID string `json:"id"`
}

// RenameRequest is the request body for PATCH /sessions/{id}/name.
type RenameRequest struct {
	Name string `json:"name"`
}

// TailLinesResponse is the response body for GET /sessions/{id}/tail.
// Phase 132 / CARD-07.
type TailLinesResponse struct {
	Lines []string `json:"lines"`
}

// StyledSpan is one styled cell in the VT grid — the wire type for
// GET /sessions/{id}/styled-tail. All color values are hex strings
// ("#rrggbb") or ANSI index markers ("ansi:N") or "" for terminal default.
// Phase 139 / CARD-05.
type StyledSpan struct {
	Char string `json:"c"`            // Unicode grapheme cluster
	FG   string `json:"fg,omitempty"` // "#rrggbb", "ansi:N", or "" (default fg)
	BG   string `json:"bg,omitempty"` // "#rrggbb", "ansi:N", or "" (default bg)
	Bold bool   `json:"b,omitempty"`  // true when bold attribute set
}

// StyledTailLinesResponse is the response body for GET /sessions/{id}/styled-tail.
// Phase 139 / CARD-05.
type StyledTailLinesResponse struct {
	Lines [][]StyledSpan `json:"lines"`
}

// APIVersion is the daemon API this build serves (UPGR-04). v1.0 and v1.1
// send no "api" field and count as 1. 3 adds the preview route (PreviewAPI);
// 4 adds path clicks (viewers gate them on the replay meta's pathClick bit);
// 5 adds remote localhost forwards (PortProxyAPI); 6 adds SSH sessions
// (SSHAPI); 7 adds the question to save a sign-in; 8 uses the
// sign-ins in iCloud Keychain and turns their switches (SignInAPI).
const APIVersion = 8

// SignInAPI is the lowest daemon API that knows everything the sheet shows of saved sign-ins.
const SignInAPI = 8

// SyncSignInRequest is the body of POST /ssh-signins: one switch of a connection's sheet. Neither it nor
// the answer ever holds a secret.
type SyncSignInRequest struct {
	ConnectionID string `json:"connectionId"`
	Kind         string `json:"kind"`   // sshconn.Secret*
	Action       string `json:"action"` // sshconn.SyncOn, SyncOnThisMac, SyncOnICloud
	Write        string `json:"write"`  // of the item in iCloud Keychain that the user was asked about
}

// SyncSignInResponse answers it.
type SyncSignInResponse struct {
	Status string `json:"status"`          // sshconn.SyncOK and the others
	Write  string `json:"write,omitempty"` // with SyncDiffers: of the item that is there
}

// The bodies of /sessions/{id}/ssh-question (ssh_question.go). The question
// itself is sshconn.SaveQuestion. None of them holds a secret.
type (
	// SSHQuestionAnswer is the body of PUT.
	SSHQuestionAnswer struct {
		ID     string `json:"id"`
		Action string `json:"action"`
	}
	// SSHQuestionAction is what the waiting POST returns.
	SSHQuestionAction struct {
		Action string `json:"action"`
	}
	// SSHQuestionOutcome is what PUT returns.
	SSHQuestionOutcome struct {
		Outcome string `json:"outcome"`
	}
	// SSHPeerQuestion is the body of POST /peers/ssh-question, for a session on
	// another Mac: no ID and no action reads.
	SSHPeerQuestion struct {
		SessionID string `json:"sessionId"`
		ID        string `json:"id,omitempty"`
		Action    string `json:"action,omitempty"`
	}
	// SSHPeerReply is its answer: the question of a read (nil for none), the
	// outcome of an answer.
	SSHPeerReply struct {
		Question *sshconn.SaveQuestion `json:"question,omitempty"`
		Outcome  string                `json:"outcome,omitempty"`
	}
)

// SSHAPI is the lowest daemon API that serves POST /ssh-sessions. The app
// checks it first, like PreviewAPI and PortProxyAPI; a service without the route
// would answer 404, which the client reports the same way.
const SSHAPI = 6

// PreviewAPI is the lowest daemon API that serves POST /sessions/{id}/preview;
// `portty open` needs it (CONTEXT "Session id").
const PreviewAPI = 3

// PortProxyAPI is the lowest daemon API that serves POST /peers/ports. The GUI
// checks its own daemon with it; a viewing daemon learns whether a host
// supports forwards from the grant route's answer (405 without the marker),
// not from this number.
const PortProxyAPI = 5

// PreviewResponse is the 202 body of POST /sessions/{id}/preview: how many
// viewers the preview streams to.
type PreviewResponse struct {
	Viewers int `json:"viewers"`
}

// HealthResponse is the response body for GET /health.
type HealthResponse struct {
	Status  string `json:"status"`
	Version string `json:"version,omitempty"`
	API     int    `json:"api,omitempty"`     // absent: 1, the v1.0/v1.1 route set
	Handoff int    `json:"handoff,omitempty"` // absent: cannot hand off its sessions
	Launchd bool   `json:"launchd,omitempty"` // started by launchd; absent or false: unmanaged (a fallback or takeover daemon)
	PID     int    `json:"pid,omitempty"`     // the daemon's pid, so a caller can tell whose job holds the lock
}

// RelayPortResponse is the response body for GET /relay-port.
type RelayPortResponse struct {
	Port int `json:"port"`
}

// TerminalFont is the persisted Settings ▸ General ▸ Terminal Font value
// (quick 261116-ku9). An empty Family means the default stack (SF Mono first).
type TerminalFont struct {
	Family string `json:"family"`
	Size   int    `json:"size"`
}

// Terminal font bounds. The size range matches the per-tab ⌘+/⌘− zoom clamp.
const (
	DefaultTerminalFontSize  = 13
	MinTerminalFontSize      = 6
	MaxTerminalFontSize      = 32
	MaxTerminalFontFamilyLen = 64 // runes
)

// ShareRequest is the request body for PUT /sessions/{id}/share.
type ShareRequest struct {
	Shared bool `json:"shared"`
}

// ShareResponse is the response body for GET and PUT /sessions/{id}/share.
// URL carries the full-control capability; treat it like a password.
type ShareResponse struct {
	Shared     bool   `json:"shared"`
	URL        string `json:"url,omitempty"`
	FirstShare bool   `json:"firstShare,omitempty"`
}

// ShareErrorResponse is the error body for PUT /sessions/{id}/share.
type ShareErrorResponse struct {
	Error  string `json:"error"`
	Detail string `json:"detail,omitempty"`
}

// Share error codes (ShareErrorResponse.Error).
const (
	ShareErrNotFound     = "not_found"
	ShareErrTailscaleOff = "tailscale_off"
	ShareErrHTTPSOff     = "https_off"
	ShareErrPortInUse    = "port_in_use"
	ShareErrStartFailed  = "start_failed"
	// ShareErrUserspace: Tailscale runs in userspace networking, so the tailnet
	// address is on no local interface and the desktop cannot bind it (19-08).
	ShareErrUserspace = "tailscale_userspace"
)

// ShareError is a share failure with a stable code for the CLI and GUI copy.
type ShareError struct {
	Code   string
	Detail string
}

func (e *ShareError) Error() string {
	if e.Detail == "" {
		return e.Code
	}
	return e.Code + ": " + e.Detail
}

// PeerConnectRequest is the request body for POST /peers/connect. Session may be
// empty: the host's only shared session is picked, or the list comes back.
type PeerConnectRequest struct {
	Host    string `json:"host"`
	Session string `json:"session"`
}

// PeerConnectResponse is the success body for POST /peers/connect. The capability
// is stored in the daemon; URL carries it for the owner's GUI only.
type PeerConnectResponse struct {
	SessionID string `json:"sessionId"`
	Name      string `json:"name"`
	Host      string `json:"host"`
	URL       string `json:"url"`
}

// PeerSessionChoice names one shared session in a PeerConnectErrorResponse.
type PeerSessionChoice struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// PeerConnectErrorResponse is the error body for POST /peers/connect.
type PeerConnectErrorResponse struct {
	Error    string              `json:"error"`
	Detail   string              `json:"detail,omitempty"`
	Hosts    []string            `json:"hosts,omitempty"`
	Sessions []PeerSessionChoice `json:"sessions,omitempty"`
}

// Peer connect error codes (PeerConnectErrorResponse.Error).
const (
	PeerErrTailscaleOff  = "tailscale_off"
	PeerErrUnknownHost   = "unknown_host"
	PeerErrNotSharing    = "not_sharing"
	PeerErrNoSuchSession = "no_such_session"
	PeerErrAmbiguous     = "ambiguous"
	PeerErrMultiple      = "multiple"
	PeerErrForbidden     = "forbidden"
	PeerErrUnreachable   = "unreachable"
)

// PeerConnectError is a POST /peers/connect failure with a stable code plus the
// host or session lists the CLI and GUI copy need.
type PeerConnectError struct {
	Code     string
	Detail   string
	Hosts    []string
	Sessions []PeerSessionChoice
}

func (e *PeerConnectError) Error() string {
	if e.Detail == "" {
		return e.Code
	}
	return e.Code + ": " + e.Detail
}
