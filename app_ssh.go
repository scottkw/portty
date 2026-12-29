package main

import (
	"errors"
	"os"

	"github.com/scottkw/portty/internal/daemon"
	"github.com/scottkw/portty/internal/sshconn"
)

// ConnectionList is what the sidebar's Connections group lists: the host names
// of ~/.ssh/config and how much of it could be read (a sshconn.Config* value).
type ConnectionList struct {
	Hosts        []string `json:"hosts"`
	ConfigStatus string   `json:"configStatus"`
}

// ListConnections reads the list afresh. It only reads files.
func (a *App) ListConnections() ConnectionList {
	home, err := os.UserHomeDir()
	if err != nil {
		return ConnectionList{Hosts: []string{}, ConfigStatus: sshconn.ConfigUnreadable}
	}
	hosts, status := sshconn.ListAliases(home)
	return ConnectionList{Hosts: hosts, ConfigStatus: status}
}

// SSHSessionResult is the outcome of CreateSSHSession for the frontend: the new
// session's ID, or a daemon.SSHErr* code and its detail.
type SSHSessionResult struct {
	SessionID string `json:"sessionId"`
	ErrorCode string `json:"errorCode"`
	Detail    string `json:"detail"`
}

// CreateSSHSession opens an SSH tab to a saved connection. It never throws, and
// it never opens a local shell instead.
func (a *App) CreateSSHSession(req daemon.SSHSessionRequest) SSHSessionResult {
	failed := func(err error) SSHSessionResult {
		var se *daemon.SSHSessionError
		if errors.As(err, &se) {
			return SSHSessionResult{ErrorCode: se.Code, Detail: se.Detail}
		}
		return SSHSessionResult{ErrorCode: daemon.SSHErrFailed, Detail: err.Error()}
	}
	if a.client == nil {
		return failed(errors.New("daemon not connected"))
	}
	unlock, err := a.lockForCreate()
	if err != nil {
		return failed(err)
	}
	defer unlock()
	h, err := a.client.HealthInfo()
	if err != nil {
		return failed(err)
	}
	if daemon.DaemonAPI(h) < daemon.SSHAPI {
		return SSHSessionResult{ErrorCode: daemon.SSHErrOutdated}
	}
	id, err := a.client.CreateSSHSession(req)
	if err != nil {
		return failed(err)
	}
	return SSHSessionResult{SessionID: id}
}
