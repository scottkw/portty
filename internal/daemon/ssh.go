package daemon

// SSH tabs (Phase 28). A request names a connection; the daemon builds the
// command, which is this build's own supervisor (internal/sshconn) running
// /usr/bin/ssh in an ordinary session.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/scottkw/portty/internal/sshconn"
)

// maxSSHText bounds each SSHInfo text. A handoff refuses more than
// maxHandoffText, so no session is created that an update could not move.
const maxSSHText = 1024

func (a *API) handleCreateSSHSession(w http.ResponseWriter, r *http.Request) {
	refuse := func(status int, code, detail string) {
		writeJSON(w, status, SSHErrorResponse{Error: code, Detail: detail})
	}
	var req SSHSessionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		refuse(http.StatusBadRequest, SSHErrInvalid, "invalid request body")
		return
	}
	if !sshconn.ValidAlias(req.Alias) {
		refuse(http.StatusBadRequest, SSHErrInvalid, "that host alias has characters ssh can't take")
		return
	}
	target := sshconn.Target{Host: req.Alias}
	info := &SSHInfo{Alias: req.Alias, Name: req.Name, Server: target.Server()}
	if info.Name == "" {
		info.Name = req.Alias
	}
	if max(len(info.Alias), len(info.Name), len(info.Server)) > maxSSHText {
		refuse(http.StatusBadRequest, SSHErrInvalid, "the connection's name is too long")
		return
	}
	// Background context: the session outlives the request.
	id, err := a.engine.createSSHSession(context.Background(), target, info, req.Cols, req.Rows, a.sessionOnExit())
	if err != nil {
		refuse(http.StatusInternalServerError, SSHErrFailed, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, CreateResponse{ID: id})
}

// createSSHSession starts the supervisor for t in the home directory. The
// command is never a shell, so the session's hub stays locked (markIfShell).
func (e *SessionEngine) createSSHSession(ctx context.Context, t sshconn.Target, info *SSHInfo, cols, rows int, onExit func(string, int)) (string, error) {
	exe, err := cliExecutable()
	if err != nil {
		return "", fmt.Errorf("resolve executable: %w", err)
	}
	return e.spawn(ctx, info.Name, "", exe, t.RunArgs(), e.cliPathEnv(), info, cols, rows, onExit)
}
