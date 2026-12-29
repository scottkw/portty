package daemon

// SSH tabs (Phase 28). A request names a connection; the daemon builds the
// command, which is this build's own supervisor (internal/sshconn) running
// /usr/bin/ssh in an ordinary session.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"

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
		var e *SSHSessionError
		if target, connection, e = savedTarget(req.ConnectionID); e != nil {
			status := http.StatusBadRequest
			switch e.Code {
			case SSHErrNotFound:
				status = http.StatusNotFound
			case SSHErrFailed:
				status = http.StatusInternalServerError
			}
			refuse(status, e.Code, e.Detail)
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

// savedTarget reads the saved connection now and judges it by the same rules as
// at save, so a hand edit gets no further (CONN-05). The request names a
// record, never a file.
func savedTarget(id string) (sshconn.Target, string, *SSHSessionError) {
	refused := func(code, detail string) (sshconn.Target, string, *SSHSessionError) {
		return sshconn.Target{}, "", &SSHSessionError{Code: code, Detail: detail}
	}
	entries, status := sshconn.OpenCatalog(daemonConfigDir()).List()
	if status == sshconn.CatalogUnreadable {
		return refused(SSHErrFailed, "the saved connections file can't be read or isn't valid")
	}
	i := slices.IndexFunc(entries, func(e sshconn.Entry) bool { return e.ID == id })
	if i < 0 {
		return refused(SSHErrNotFound, "it isn't among your saved connections any more")
	}
	c := entries[i]
	if len(c.FieldErrors) > 0 {
		return refused(SSHErrInvalid, "the saved connection has a field that isn't valid")
	}
	t := sshconn.Target{Host: c.Host, User: c.User}
	t.Port, _ = strconv.Atoi(c.Port) // checked: digits, or empty for 0
	switch c.Auth {
	case sshconn.AuthPassword:
		t.PasswordOnly = true
	case sshconn.AuthKey:
		path, ok := sshconn.FindKey(c.KeyFile)
		if !ok {
			return refused(SSHErrKeyMissing, c.KeyFile)
		}
		t.KeyFile = path
	}
	return t, c.DisplayName(), nil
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
