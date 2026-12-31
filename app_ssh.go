package main

import (
	"errors"
	"log"
	"os"
	"path/filepath"
	"slices"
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

// ListConnections reads both lists afresh. It only reads files. The page asks at launch and when the
// window gets the focus, so it is also the time to look into iCloud (app_icloud.go).
func (a *App) ListConnections() ConnectionList {
	defer a.askSync()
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

// SaveConnectionResult says what became of a save: a Save* status, or what is wrong with the fields,
// or why the file couldn't be written.
type SaveConnectionResult struct {
	ID          string            `json:"id"`
	Status      string            `json:"status"`
	FieldErrors map[string]string `json:"fieldErrors,omitempty"`
	Error       string            `json:"error"`
}

// The statuses of a save. Nothing is stored after the last two.
const (
	SaveSaved   = "saved"
	SaveChanged = "changed" // it isn't any more as the sheet was opened with it
	SaveDeleted = "deleted"
)

// SaveConnection creates (empty ID) or changes a saved connection. opened is the connection as the
// sheet was opened with it, nil once the user wants to write over another change.
func (a *App) SaveConnection(c sshconn.Connection, opened *sshconn.Connection) SaveConnectionResult {
	if errs := sshconn.Validate(c); len(errs) > 0 {
		return SaveConnectionResult{FieldErrors: errs}
	}
	id, err := catalog().Save(c, opened)
	switch {
	case errors.Is(err, sshconn.ErrChanged):
		return SaveConnectionResult{Status: SaveChanged}
	case errors.Is(err, sshconn.ErrDeleted):
		return SaveConnectionResult{Status: SaveDeleted}
	case err != nil:
		return SaveConnectionResult{Error: err.Error()}
	}
	a.askSync()
	return SaveConnectionResult{ID: id, Status: SaveSaved}
}

// removeSignIns removes everything saved for a connection: with synced first from iCloud Keychain, for
// all Macs, and then here. told are the kinds in iCloud Keychain that the question named. It returns "",
// "changed" when something else is there, or the side that failed: "icloud" or "keychain". Then the sides
// after it are untouched. In its own process the app only reads notes and deletes.
func removeSignIns(id string, synced bool, told []string) string {
	side, err := "icloud", error(nil)
	if synced {
		err = sshconn.RemoveSynced(id, told)
	}
	if err == nil {
		side, err = "keychain", sshconn.RemoveSaved(id)
	}
	switch {
	case err == nil:
		return ""
	case errors.Is(err, sshconn.ErrUntold):
		return "changed"
	}
	log.Printf("remove what is saved: %s: %v", side, err)
	return side
}

// DeleteConnection deletes a saved connection and what is saved for it; "" or the reason it couldn't:
// one of removeSignIns when what is saved couldn't be removed. told is as there. Sessions to it keep
// running. What is in iCloud Keychain goes only while the connection is synced. With sync off it goes
// once the deletion is sent, like what comes there only later (Engine.DeletedHere). Of one that another Mac
// deleted it is not this Mac's to remove.
func (a *App) DeleteConnection(id string, told []string) string {
	engine := a.iCloud().engine
	entries, _ := catalog().List()
	shared := slices.ContainsFunc(entries, func(e sshconn.Entry) bool { return e.ID == id && e.State == "" })
	synced := shared && engine.On()
	// The secrets first: a record without them is better than a secret nothing
	// names. But only once the new list is written beside the old one, so that a
	// connection that can't be deleted keeps them.
	kept := ""
	remove := func() error {
		return catalog().Delete(id, func() error {
			if kept = removeSignIns(id, synced, told); kept != "" {
				return errors.New(kept)
			}
			return nil
		})
	}
	var err error
	if shared {
		err = engine.DeletedHere(id, remove)
	} else {
		err = remove()
	}
	if err == nil { // once more: a tab may have saved one in between
		kept = removeSignIns(id, false, nil)
	}
	if kept != "" {
		return kept
	}
	if err != nil {
		return withoutPath(err).Error()
	}
	a.askSync()
	a.sftpTabs().Forget("id:" + id)
	return ""
}

// SavedSignInResult is what is saved for a connection: never a secret.
type SavedSignInResult struct {
	Status  string   `json:"status"` // ok, locked, daemon_outdated
	Kinds   []string `json:"kinds"`
	Target  string   `json:"target"`
	Differs bool     `json:"differs"`
	// States is what is where, for the switches; SyncedKinds are the kinds in iCloud Keychain.
	States      []sshconn.KindState `json:"states"`
	SyncedKinds []string            `json:"syncedKinds"`
}

// SavedSignIn says what is saved for a connection, here (Kinds) and in iCloud Keychain. It never
// throws, and it reads no secret. A service below daemon.SignInAPI would not use what is saved.
func (a *App) SavedSignIn(connectionID string) SavedSignInResult {
	result := SavedSignInResult{Status: "ok", Kinds: []string{}, States: []sshconn.KindState{}, SyncedKinds: []string{}}
	if a.client != nil {
		if h, err := a.client.HealthInfo(); err == nil && daemon.DaemonAPI(h) < daemon.SignInAPI {
			result.Status = "daemon_outdated"
			return result
		}
	}
	entries, _ := catalog().List()
	i := slices.IndexFunc(entries, func(e sshconn.Entry) bool { return e.ID == connectionID })
	if i < 0 {
		return result
	}
	saved, err := sshconn.SavedFor(entries[i].Connection)
	var states []sshconn.KindState
	if err == nil {
		states, err = sshconn.SyncState(entries[i].Connection)
	}
	if err != nil {
		log.Printf("saved sign-in: %v", err)
		result.Status = "locked"
		return result
	}
	if len(saved.Kinds) > 0 {
		result.Kinds, result.Target, result.Differs = saved.Kinds, saved.Target, saved.Differs
	}
	if len(states) > 0 {
		result.States = states
		result.SyncedKinds = append(result.SyncedKinds, sshconn.SyncedKinds(states)...)
	}
	return result
}

// SyncSignIn turns the switch of one kind of sign-in. Its status is an sshconn.Sync* value, or
// "unreachable" without an answer of the background service, which alone touches the secret. It never throws.
func (a *App) SyncSignIn(connectionID, kind, action, write string) daemon.SyncSignInResponse {
	client := a.signInClient()
	if client == nil {
		return daemon.SyncSignInResponse{Status: "unreachable"}
	}
	reply, err := client.SyncSignIn(daemon.SyncSignInRequest{ConnectionID: connectionID, Kind: kind, Action: action, Write: write})
	if err != nil {
		log.Printf("sync a sign-in: %v", err)
		return daemon.SyncSignInResponse{Status: "unreachable"}
	}
	return reply
}

// RemoveSavedSignIn removes everything saved for a connection, also from iCloud Keychain. The kinds told
// and the answer are those of removeSignIns.
func (a *App) RemoveSavedSignIn(connectionID string, told []string) string {
	return removeSignIns(connectionID, true, told)
}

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
