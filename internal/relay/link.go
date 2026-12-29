package relay

// The link state of an SSH session (SSHT-06, SSHT-07). Its supervisor reports
// it through the daemon; every viewer is told. A viewer's Reconnect is this one
// request, never typed input, and the hub decides who was first: only the call
// that turns lost into connecting reaches the supervisor.

import "github.com/scottkw/portty/internal/sshconn"

// SetLink records the state and tells every viewer of a change. Only a session
// that runs a supervisor has one: a shell's hub ignores it.
func (h *Hub) SetLink(state string) {
	if h.userShell.Load() {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.setLinkLocked(state)
}

func (h *Hub) setLinkLocked(state string) {
	if state == h.link {
		return
	}
	h.link = state
	h.sendLinkLocked()
}

func (h *Hub) sendLinkLocked() {
	state := h.link
	frame := MakeMeta(MetaPayload{Link: &state})
	for sub := range h.subscribers {
		h.sendLocked(sub, frame)
	}
}

// RepeatLink sends the state again: a question to save came or went, and the
// Mac app asks for it when it hears the link.
func (h *Hub) RepeatLink() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.link != "" {
		h.sendLinkLocked()
	}
}

// Link is the state last reported, "" when none was.
func (h *Hub) Link() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.link
}

// OnReconnect sets what an accepted request calls. The engine sets it once, for
// an SSH session.
func (h *Hub) OnReconnect(wake func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.onReconnect = wake
}

// RequestReconnect is sub's press. It does something only while the link is
// lost and sub may write: a late press, or a second one, is dropped.
func (h *Hub) RequestReconnect(sub *Subscriber) {
	if sub == nil || sub.ReadOnly {
		return
	}
	h.mu.Lock()
	_, joined := h.subscribers[sub]
	if !joined || sub.revoked || h.closed || h.link != sshconn.LinkLost {
		h.mu.Unlock()
		return
	}
	h.setLinkLocked(sshconn.LinkConnecting)
	wake := h.onReconnect
	h.mu.Unlock()
	if wake != nil {
		wake()
	}
}
