package daemon

// SSH tabs (Phase 28). A request names a connection; the daemon builds the
// command, which is this build's own supervisor (internal/sshconn) running
// /usr/bin/ssh in an ordinary session.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"slices"

	"github.com/scottkw/portty/internal/pty"
	"github.com/scottkw/portty/internal/relay"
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

// handlePutLink takes a session's supervisor's word for the state of its link,
// which every viewer is then told.
func (a *API) handlePutLink(w http.ResponseWriter, r *http.Request) {
	var report sshconn.LinkReport
	err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxSSHQuestion)).Decode(&report)
	if err != nil || !slices.Contains([]string{sshconn.LinkUp, sshconn.LinkLost, sshconn.LinkConnecting, sshconn.LinkGone}, report.State) {
		http.Error(w, "invalid link state", http.StatusBadRequest)
		return
	}
	if len(report.Identity) > maxSSHText {
		http.Error(w, "the server's name is too long", http.StatusBadRequest)
		return
	}
	id := r.PathValue("id")
	a.mu.Lock() // no share can be made between the new server and the end of the old share
	ok, moved := a.engine.setLink(id, report)
	if _, shared := a.shares[id]; moved && shared {
		a.unshareLocked(id)
		a.engine.setShareStopped(id, true)
	}
	a.mu.Unlock()
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// setLink records a report; ok is false without the session. moved says that a
// reconnect leads, or may lead, to another server than the last one: an older
// build's supervisor, or the service that handed the session over, may not have
// said which one that was, or which one it is now.
func (e *SessionEngine) setLink(id string, report sshconn.LinkReport) (ok, moved bool) {
	hub, ok := e.manager.Get(id)
	if !ok {
		return false, false
	}
	reconnecting := report.State == sshconn.LinkConnecting || hub.Link() == sshconn.LinkConnecting
	e.changeSSHInfo(id, func(info *SSHInfo) {
		if report.State == sshconn.LinkConnecting && report.Server != "" {
			info.Server = report.Server
		}
		// A reconnect's first word comes before ssh has evaluated its config, and
		// says nothing yet; nothing is started until the second one is answered.
		if report.Identity != "" || report.State == sshconn.LinkUp {
			moved = (report.Identity == "" || report.Identity != info.Identity) && (reconnecting || info.Identity != "")
			info.Identity = report.Identity
		}
	})
	hub.SetLink(report.State)
	return true, moved
}

// setShareStopped notes, or forgets, that sharing ended with a change of server.
func (e *SessionEngine) setShareStopped(id string, stopped bool) {
	e.changeSSHInfo(id, func(info *SSHInfo) { info.ShareStopped = stopped })
}

// changeSSHInfo changes a copy: a list or a handoff may hold the old one. It does
// nothing for a session that isn't SSH.
func (e *SessionEngine) changeSSHInfo(id string, change func(*SSHInfo)) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if old := e.sshInfos[id]; old != nil {
		info := *old
		change(&info)
		e.sshInfos[id] = &info
	}
}

// wakeOnReconnect lets an accepted Reconnect reach the session's supervisor.
func wakeOnReconnect(hub *relay.Hub, sess *pty.Session) {
	hub.OnReconnect(func() {
		if err := sess.Wake(); err != nil {
			log.Printf("reconnect: session %s: %v", relay.DiagID(sess.ID), err)
		}
	})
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
