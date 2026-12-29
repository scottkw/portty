package webserver

// Phase 29 (CRED-02, contract 8): the owner's other Mac reads and answers the
// question to save a sign-in of an SSH tab that runs here.
//
// POST /api/peer/sessions/{id}/ssh-question, with X-Portty-Cap. A body of {}
// reads ({"question":{…}|null}); {"id","action"} answers ({"outcome"}). Other
// Macs with other versions call it, so it is one-way once released.
//
// Never a browser: a request with Origin or any Sec-Fetch-* header is refused
// whatever it holds, so the Origin allow rule of the page routes is not used.
// Every refusal is refusePort's.

import (
	"context"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"slices"
	"strings"

	"github.com/scottkw/portty/internal/sshconn"
)

// SSHQuestions is the daemon's store of open questions. A question never holds a
// secret.
type SSHQuestions interface {
	// SSHQuestion is the session's open question, nil for none; ssh is false
	// for a session that isn't an SSH one.
	SSHQuestion(sessionID string) (q *sshconn.SaveQuestion, ssh bool)
	// AnswerSSHQuestion returns an sshconn.Outcome* value, "" when ctx ended.
	AnswerSSHQuestion(ctx context.Context, sessionID, id, action string) string
}

// SetSSHQuestions is called before Start.
func (ws *WebServer) SetSSHQuestions(s SSHQuestions) { ws.sshQuestions = s }

const maxQuestionBody = 1 << 10

// fromBrowser reports the headers a browser sends and no Portty app does.
func fromBrowser(h http.Header) bool {
	for name := range h {
		if name == "Origin" || strings.HasPrefix(name, "Sec-Fetch-") {
			return true
		}
	}
	return false
}

// handlePeerSSHQuestion checks, in this order: browser headers, content type,
// body, write capability, SSH session.
func (ws *WebServer) handlePeerSSHQuestion(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if fromBrowser(r.Header) {
		refusePort(w)
		return
	}
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
		refusePort(w)
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxQuestionBody))
	var body struct {
		ID     string `json:"id"`
		Action string `json:"action"`
	}
	if err == nil {
		err = json.Unmarshal(raw, &body)
	}
	read := body.ID == "" && body.Action == ""
	if err != nil || !read && (body.ID == "" || !slices.Contains([]string{sshconn.ActionSave, sshconn.ActionNever, sshconn.ActionNotNow}, body.Action)) {
		refusePort(w)
		return
	}
	if _, ok := ws.portCapability(r, id); !ok || ws.sshQuestions == nil {
		refusePort(w)
		return
	}
	q, ssh := ws.sshQuestions.SSHQuestion(id)
	if !ssh {
		refusePort(w)
		return
	}
	var reply any = map[string]*sshconn.SaveQuestion{"question": q}
	if !read {
		outcome := ws.sshQuestions.AnswerSSHQuestion(r.Context(), id, body.ID, body.Action)
		if outcome == "" {
			return
		}
		reply = map[string]string{"outcome": outcome}
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(reply) //nolint:errcheck
}
