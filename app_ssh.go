package main

import (
	"errors"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/scottkw/portty/internal/daemon"
	"github.com/scottkw/portty/internal/sshconn"
)

// ConnectionList is what the sidebar's Connections group lists: the host names
// of ~/.ssh/config and how much of it could be read (a sshconn.Config* value),
// and the saved connections with the state of their file (sshconn.Catalog*).
type ConnectionList struct {
	Hosts        []string          `json:"hosts"`
	ConfigStatus string            `json:"configStatus"`
	Saved        []SavedConnection `json:"saved"`
	SavedStatus  string            `json:"savedStatus"`
	SavedPath    string            `json:"savedPath"` // for the status line, with ~
}

// SavedConnection is one record with the name its row shows.
type SavedConnection struct {
	sshconn.Entry
	DisplayName string `json:"displayName"`
}

func catalog() *sshconn.Catalog { return sshconn.OpenCatalog(configDir()) }

// underHome writes a path under home as ~/…
func underHome(path, home string) string {
	if rest, ok := strings.CutPrefix(path, home+string(filepath.Separator)); ok && home != "" {
		return "~/" + rest
	}
	return path
}

// ListConnections reads both lists afresh. It only reads files.
func (a *App) ListConnections() ConnectionList {
	file := catalog()
	entries, savedStatus := file.List()
	list := ConnectionList{Hosts: []string{}, ConfigStatus: sshconn.ConfigUnreadable, Saved: []SavedConnection{}, SavedStatus: savedStatus, SavedPath: file.Path()}
	for _, e := range entries {
		list.Saved = append(list.Saved, SavedConnection{Entry: e, DisplayName: e.DisplayName()})
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return list
	}
	list.SavedPath = underHome(list.SavedPath, home)
	list.Hosts, list.ConfigStatus = sshconn.ListAliases(home)
	return list
}

// SaveConnectionResult is the saved record's ID, or what is wrong with its
// fields, or why the file couldn't be written.
type SaveConnectionResult struct {
	ID          string            `json:"id"`
	FieldErrors map[string]string `json:"fieldErrors,omitempty"`
	Error       string            `json:"error"`
}

// SaveConnection creates (empty ID) or changes a saved connection.
func (a *App) SaveConnection(c sshconn.Connection) SaveConnectionResult {
	if errs := sshconn.Validate(c); len(errs) > 0 {
		return SaveConnectionResult{FieldErrors: errs}
	}
	id, err := catalog().Save(c)
	if err != nil {
		return SaveConnectionResult{Error: err.Error()}
	}
	return SaveConnectionResult{ID: id}
}

// DeleteConnection deletes a saved connection and what is saved for it in the
// Keychain; "" or the reason it couldn't. Sessions to it keep running.
func (a *App) DeleteConnection(id string) string {
	// The secret first: a record without one is better than a secret nothing
	// names. This is the only Keychain call in the app's own process.
	if err := sshconn.RemoveSaved(id); err != nil {
		log.Printf("delete connection: %v", err)
		return "its saved sign-in couldn't be removed from the Keychain"
	}
	if err := catalog().Delete(id); err != nil {
		return err.Error()
	}
	return ""
}

// SavedSignInResult is what is saved for a connection: never a secret.
type SavedSignInResult struct {
	Status  string   `json:"status"` // ok, locked, daemon_outdated
	Kinds   []string `json:"kinds"`
	Target  string   `json:"target"`
	Differs bool     `json:"differs"`
}

// SavedSignIn says what is saved for a connection.
func (a *App) SavedSignIn(connectionID string) SavedSignInResult { return SavedSignInResult{} }

// RemoveSavedSignIn removes it.
func (a *App) RemoveSavedSignIn(connectionID string) string { return "" }

// ConnectionCheck is what the sheet shows while its fields change.
type ConnectionCheck struct {
	FieldErrors map[string]string `json:"fieldErrors"`
	KeyMissing  bool              `json:"keyMissing"` // no file at the key path; saving still works
}

// ValidateConnection judges the sheet's fields without writing anything.
func (a *App) ValidateConnection(c sshconn.Connection) ConnectionCheck {
	check := ConnectionCheck{FieldErrors: sshconn.Validate(c)}
	if c.Auth == sshconn.AuthKey && check.FieldErrors["keyFile"] == "" {
		_, found := sshconn.FindKey(c.KeyFile)
		check.KeyMissing = !found
	}
	return check
}

// ChooseKeyFile opens the file panel in ~/.ssh and returns the chosen path,
// with ~ for the home folder; "" on cancel.
func (a *App) ChooseKeyFile() string {
	home, err := os.UserHomeDir()
	if err != nil {
		log.Printf("choose key file: %v", err)
		return ""
	}
	dir := filepath.Join(home, ".ssh")
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		dir = home // the panel refuses a folder that isn't there
	}
	path, err := a.openFileDialogFunc(a.ctx, runtime.OpenDialogOptions{DefaultDirectory: dir, ShowHiddenFiles: true})
	if err != nil {
		log.Printf("choose key file: %v", err)
		return ""
	}
	return underHome(path, home)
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

// SSHQuestion is the question to save, as the banner needs it: never a secret.
type SSHQuestion struct {
	ID      string   `json:"id"`
	Kinds   []string `json:"kinds"`
	Replace []string `json:"replace"`
}

// signInClient is the service's client, nil when it can't hold a question.
func (a *App) signInClient() *daemon.DaemonClient {
	if a.client == nil {
		return nil
	}
	if h, err := a.client.HealthInfo(); err != nil || daemon.DaemonAPI(h) < daemon.SignInAPI {
		return nil
	}
	return a.client
}

// SSHSaveQuestion is the open question to save of a session, on this Mac or
// (remote) on the Mac this one views it from; nil for none. It never throws.
func (a *App) SSHSaveQuestion(sessionID string, remote bool) *SSHQuestion {
	client := a.signInClient()
	if client == nil {
		return nil
	}
	var q *sshconn.SaveQuestion
	var err error
	if remote {
		var reply daemon.SSHPeerReply
		reply, err = client.PeerSSHQuestion(sessionID, "", "")
		q = reply.Question
	} else {
		q, err = client.SSHSaveQuestion(sessionID)
	}
	if err != nil {
		log.Printf("save question: %v", err)
	}
	if q == nil {
		return nil
	}
	return &SSHQuestion{ID: q.ID, Kinds: q.Kinds, Replace: q.Replace}
}

// AnswerSSHSave answers it: action is a sshconn.Action* value, the result an
// sshconn.Outcome* value, or "unreachable" for another Mac. It never throws.
func (a *App) AnswerSSHSave(sessionID string, remote bool, id, action string) string {
	failed := sshconn.OutcomeFailed
	if remote {
		failed = "unreachable"
	}
	client := a.signInClient()
	if client == nil {
		return failed
	}
	var outcome string
	var err error
	if remote {
		var reply daemon.SSHPeerReply
		reply, err = client.PeerSSHQuestion(sessionID, id, action)
		outcome = reply.Outcome
	} else {
		outcome, err = client.AnswerSSHSave(sessionID, id, action)
	}
	if err != nil {
		log.Printf("save question: %v", err)
		return failed
	}
	return outcome
}
