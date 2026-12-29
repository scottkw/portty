package webserver

// Phase 29 (CRED-02, contract 8): the owner's other Mac reads and answers the
// question to save a sign-in of an SSH tab that runs here.

import (
	"context"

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
