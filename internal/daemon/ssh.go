package daemon

// SSH tabs (Phase 28). A request names a connection; the daemon builds the
// command, which is this build's own supervisor (internal/sshconn) running
// /usr/bin/ssh in an ordinary session.

import (
	"context"
	"encoding/json"
	"errors"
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
	if (req.Alias == "") == (req.ConnectionID == "") {
		refuse(http.StatusBadRequest, SSHErrInvalid, "name one connection, by its alias or its ID")
		return
	}
	var target sshconn.Target
	var connection string // the connection's own name
	if req.ConnectionID != "" {
		var err error
		if target, connection, err = sshconn.SavedTarget(daemonConfigDir(), req.ConnectionID); err != nil {
			status, code, detail := http.StatusBadRequest, SSHErrInvalid, err.Error()
			var noKey sshconn.KeyMissingError
			switch {
			case errors.As(err, &noKey):
				code, detail = SSHErrKeyMissing, noKey.KeyFile
			case errors.Is(err, sshconn.ErrNotFound):
				status, code = http.StatusNotFound, SSHErrNotFound
			case errors.Is(err, sshconn.ErrCatalogUnreadable):
				status, code = http.StatusInternalServerError, SSHErrFailed
			}
			refuse(status, code, detail)
			return
		}
	} else {
		if !sshconn.ValidAlias(req.Alias) {
			refuse(http.StatusBadRequest, SSHErrInvalid, "that host alias has characters ssh can't take")
			return
		}
		target = sshconn.Target{Host: req.Alias}
		// An alias has no name of its own besides the one the tab is given.
		if connection = req.Name; connection == "" {
			connection = req.Alias
		}
	}
	name := req.Name
	if name == "" {
		name = connection
	}
	info := &SSHInfo{Alias: req.Alias, ConnectionID: req.ConnectionID, Name: connection, Server: target.Server()}
	if max(len(name), len(info.Alias), len(info.ConnectionID), len(info.Name), len(info.Server)) > maxSSHText {
		refuse(http.StatusBadRequest, SSHErrInvalid, "the connection's name is too long")
		return
	}
	// Background context: the session outlives the request.
	id, err := a.engine.createSSHSession(context.Background(), name, target, info, req.Cols, req.Rows, a.sessionOnExit())
	if err != nil {
		refuse(http.StatusInternalServerError, SSHErrFailed, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, CreateResponse{ID: id})
}

// createSSHSession starts the supervisor for t in the home directory. The
// command is never a shell, so the session's hub stays locked (markIfShell).
func (e *SessionEngine) createSSHSession(ctx context.Context, name string, t sshconn.Target, info *SSHInfo, cols, rows int, onExit func(string, int)) (string, error) {
	exe, err := cliExecutable()
	if err != nil {
		return "", fmt.Errorf("resolve executable: %w", err)
	}
	return e.spawn(ctx, name, "", exe, t.RunArgs(), e.cliPathEnv(), info, cols, rows, onExit)
}
