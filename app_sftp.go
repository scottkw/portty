package main

// Phase 30: the SFTP tabs, for the Mac app's own page only. Files never go
// through the background service, so no browser and no other Mac can ask for them.

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/scottkw/portty/internal/daemon"
	"github.com/scottkw/portty/internal/sftptab"
	"github.com/scottkw/portty/internal/sshconn"
)

// sftpHome is the folder the left pane calls home. A test sets its own: none
// may read the user's.
var sftpHome = func() (string, error) {
	if testing.Testing() {
		return "", errors.New("this test has set no home folder")
	}
	return os.UserHomeDir()
}

// sftpTabs are the open tabs, with the file of the last folders and the way to
// the page set.
func (a *App) sftpTabs() *sftptab.Tabs {
	a.sftpOnce.Do(func() {
		a.sftp.File = filepath.Join(configDir(), "sftp-folders.json")
		a.sftp.Connections = configDir()
		a.sftp.Emit = func(s sftptab.State) { a.emitEvent("sftp:state", s) }
		a.sftp.Service = func(tab string) sshconn.Service { return sftpService{a, tab} }
		a.sftp.EditsDir = editsDir()
		a.sftp.Downloads = downloadsDir
		a.sftp.App = textApp
		a.sftp.OpenIn = openIn
		a.sftp.EmitEdits = func(all []sftptab.Edit) { a.emitEvent("edits:state", all) }
		a.sftp.Notice = func(e sftptab.Edit) { go a.noticeEdit(e) } // it asks the main thread
	})
	return &a.sftp
}

// SFTPTabResult is the new tab, or a daemon.SSHErr* code with its detail.
type SFTPTabResult struct {
	ID     string `json:"id"`
	Server string `json:"server"` // user@host, the host, or the alias
	Port   int    `json:"port"`   // 0 when the connection sets none
	Error  string `json:"error"`
	Detail string `json:"detail"`
}

// OpenSFTPTab opens an SFTP tab for a saved connection or a host of the ssh
// config, and connects it in the background. It refuses with the codes of
// CreateSSHSession.
func (a *App) OpenSFTPTab(connectionID, alias string) SFTPTabResult {
	target, key := sshconn.Target{Host: alias}, "alias:"+alias
	if connectionID != "" {
		key = "id:" + connectionID
	}
	refuse := func(code, detail string) SFTPTabResult {
		a.sftpTabs().GiveUp(key) // an edit that waits for this tab
		return SFTPTabResult{Error: code, Detail: detail}
	}
	if (alias == "") == (connectionID == "") {
		return refuse(daemon.SSHErrInvalid, "name one connection, by its alias or its ID")
	}
	if connectionID != "" {
		var err error
		if target, _, err = sshconn.SavedTarget(configDir(), connectionID); err != nil {
			var noKey sshconn.KeyMissingError
			switch {
			case errors.As(err, &noKey):
				return refuse(daemon.SSHErrKeyMissing, noKey.KeyFile)
			case errors.Is(err, sshconn.ErrNotFound):
				return refuse(daemon.SSHErrNotFound, err.Error())
			case errors.Is(err, sshconn.ErrCatalogUnreadable):
				return refuse(daemon.SSHErrFailed, err.Error())
			}
			return refuse(daemon.SSHErrInvalid, err.Error())
		}
	} else if !sshconn.ValidAlias(alias) {
		return refuse(daemon.SSHErrInvalid, "that host alias has characters ssh can't take")
	}
	home, err := sftpHome()
	if err != nil {
		return refuse(daemon.SSHErrFailed, err.Error())
	}
	tab := a.sftpTabs().Open(target, key, home)
	tab.Connect()
	return SFTPTabResult{ID: tab.ID, Server: target.Server(), Port: target.Port}
}

// SFTPState is a tab's connection, for a page that has just mounted; the event
// sftp:state carries every change after that.
func (a *App) SFTPState(tab string) sftptab.State {
	if t := a.sftpTabs().Get(tab); t != nil {
		return t.State()
	}
	return sftptab.State{Tab: tab}
}

// ConnectSFTP connects a tab again, after it was cancelled or failed.
func (a *App) ConnectSFTP(tab string) {
	if t := a.sftpTabs().Get(tab); t != nil {
		t.Connect()
	}
}

// ReconnectSFTP brings a lost connection back, as it is saved now.
func (a *App) ReconnectSFTP(tab string) {
	if t := a.sftpTabs().Get(tab); t != nil {
		t.Reconnect()
	}
}

// CancelSFTPConnect gives a sign-in up.
func (a *App) CancelSFTPConnect(tab string) {
	if t := a.sftpTabs().Get(tab); t != nil {
		t.CancelConnect()
	}
}

// AnswerSFTPQuestion answers the open question id of a sign-in; ok false gives
// it up. The answer is never logged or kept.
func (a *App) AnswerSFTPQuestion(tab string, id int, ok bool, answer string) {
	if t := a.sftpTabs().Get(tab); t != nil {
		t.Answer(id, ok, answer)
	}
}

// saveAnswerLimit bounds how long an answer waits for what became of it.
const saveAnswerLimit = 15 * time.Second

// sftpAsk is a tab's question to save. It never leaves the app, and the secret
// stays with the sign-in: the page sees kinds and sends an ID and an action.
type sftpAsk struct {
	q       sshconn.SaveQuestion
	action  chan string
	outcome chan string // to the one who answered; nil until then
}

// sftpService is the sshconn.Service of an SFTP tab.
type sftpService struct {
	app *App
	tab string
}

func (sftpService) ReportLink(context.Context, sshconn.LinkReport) error { return nil }

// AskToSave shows q until it is answered or ctx ends. With an outcome it first
// tells the one who answered before; only a save that can be tried again leaves
// the question open.
func (s sftpService) AskToSave(ctx context.Context, q sshconn.SaveQuestion) (string, error) {
	a := s.app
	outcome := q.Outcome
	q.Outcome = ""
	ask := &sftpAsk{q: q, action: make(chan string, 1)}
	a.sftpAskMu.Lock()
	if prev := a.sftpAsks[s.tab]; prev != nil && prev.outcome != nil && prev.q.ID == q.ID {
		prev.outcome <- outcome
	}
	if outcome != "" && outcome != sshconn.OutcomeLocked && outcome != sshconn.OutcomeFailed {
		delete(a.sftpAsks, s.tab)
		a.sftpAskMu.Unlock()
		return "", nil
	}
	if a.sftpAsks == nil {
		a.sftpAsks = map[string]*sftpAsk{}
	}
	a.sftpAsks[s.tab] = ask
	a.sftpAskMu.Unlock()
	a.emitEvent("sftp:save", s.tab)

	select {
	case action := <-ask.action:
		if ctx.Err() == nil {
			return action, nil
		}
	case <-ctx.Done():
	}
	a.sftpAskMu.Lock()
	if a.sftpAsks[s.tab] == ask {
		delete(a.sftpAsks, s.tab)
		if ask.outcome != nil { // answered at the same moment
			ask.outcome <- sshconn.OutcomeExpired
		}
	}
	a.sftpAskMu.Unlock()
	a.emitEvent("sftp:save", s.tab)
	return "", ctx.Err()
}

// SFTPSaveQuestion is a tab's open question to save, empty without one. The
// event sftp:save says that it came or went.
func (a *App) SFTPSaveQuestion(tab string) SSHQuestion {
	a.sftpAskMu.Lock()
	defer a.sftpAskMu.Unlock()
	ask := a.sftpAsks[tab]
	if ask == nil || ask.outcome != nil {
		return SSHQuestion{}
	}
	return SSHQuestion{ID: ask.q.ID, Kinds: ask.q.Kinds, Replace: ask.q.Replace}
}

// AnswerSFTPSave answers it as AnswerSSHSave does: the first answer counts.
func (a *App) AnswerSFTPSave(tab, id, action string) (outcome string) {
	switch action {
	case sshconn.ActionSave, sshconn.ActionNever, sshconn.ActionNotNow:
	default:
		return sshconn.OutcomeFailed
	}
	t := a.sftpTabs().Get(tab)
	a.sftpAskMu.Lock()
	ask := a.sftpAsks[tab]
	if t == nil || ask == nil || ask.q.ID != id || ask.outcome != nil {
		a.sftpAskMu.Unlock()
		return sshconn.OutcomeExpired
	}
	// Written before the sign-in hears of it: a file that can't be written leaves
	// the question as it was.
	if action == sshconn.ActionNever && catalog().SetOffer(t.Target.ConnectionID, sshconn.OfferNever) != nil {
		a.sftpAskMu.Unlock()
		return sshconn.OutcomeFailed
	}
	if action == sshconn.ActionNever {
		a.askSync()
	}
	became := make(chan string, 1)
	ask.outcome = became
	ask.action <- action
	a.sftpAskMu.Unlock()

	select {
	case outcome = <-became:
		return outcome
	case <-time.After(saveAnswerLimit):
	}
	a.sftpAskMu.Lock()
	defer a.sftpAskMu.Unlock()
	if a.sftpAsks[tab] == ask {
		delete(a.sftpAsks, tab)
	}
	return sshconn.OutcomeFailed
}

// CloseSFTPTab ends a tab and what it is doing.
func (a *App) CloseSFTPTab(tab string) { a.sftpTabs().Close(tab) }

// closeSFTP ends every tab: the app is on its way out.
func (a *App) closeSFTP() { a.sftpTabs().CloseAll() }

// SFTPFolderResult is the folder a pane shows now, or why it stays where it is.
type SFTPFolderResult struct {
	Folder  sftptab.Folder  `json:"folder"`
	Problem sftptab.Problem `json:"problem"`
}

// OpenSFTPFolder opens a folder in a pane; side is mac or server.
func (a *App) OpenSFTPFolder(tab, side string, where sftptab.Where) SFTPFolderResult {
	t := a.sftpTabs().Get(tab)
	if t == nil {
		return SFTPFolderResult{Problem: sftptab.Problem{Code: "cancelled"}}
	}
	folder, problem := t.Go(side, where)
	return SFTPFolderResult{Folder: folder, Problem: problem}
}

// StartSFTPTransfers copies files of a folder into one of the other pane's; from is
// the side they are on.
func (a *App) StartSFTPTransfers(tab, from string, folder int, items []int, to sftptab.Target) sftptab.Problem {
	if t := a.sftpTabs().Get(tab); t != nil {
		return t.Transfer(from, folder, items, to)
	}
	return sftptab.Problem{Code: "cancelled"}
}

// UploadDroppedFiles uploads what the user dropped from another app on the server's pane.
// The page passes on what Wails told it, and a script in the page could make that up. So a
// path counts only when macOS had it in the last drag.
func (a *App) UploadDroppedFiles(tab string, paths []string, to sftptab.Target) sftptab.Problem {
	t := a.sftpTabs().Get(tab)
	if t == nil {
		return sftptab.Problem{Code: "cancelled"}
	}
	dragged := map[string]bool{}
	for _, path := range droppedPaths() {
		dragged[path] = true
	}
	files := slices.DeleteFunc(slices.Clone(paths), func(path string) bool { return !dragged[path] })
	problem := t.Upload(files, to)
	if problem.Code == "" && len(files) < len(paths) {
		problem.Code = "bad_drop"
	}
	return problem
}

// NewSFTPFolder makes a folder in a folder of a pane, which nothing may have the name of.
func (a *App) NewSFTPFolder(tab, side string, folder int, name string) sftptab.Changed {
	if t := a.sftpTabs().Get(tab); t != nil {
		return t.NewFolder(side, folder, name)
	}
	return sftptab.Changed{Problem: sftptab.Problem{Code: "cancelled"}}
}

// RenameSFTPItem gives an item another name, which nothing may have.
func (a *App) RenameSFTPItem(tab, side string, folder, item int, name string) sftptab.Changed {
	if t := a.sftpTabs().Get(tab); t != nil {
		return t.Rename(side, folder, item, name)
	}
	return sftptab.Changed{Problem: sftptab.Problem{Code: "cancelled"}}
}

// MoveSFTPItems moves items of a folder into another one of the same side. It never
// replaces anything, and never copies.
func (a *App) MoveSFTPItems(tab, side string, folder int, items []int, to sftptab.Target) sftptab.Changed {
	if t := a.sftpTabs().Get(tab); t != nil {
		return t.Move(side, folder, items, to)
	}
	return sftptab.Changed{Problem: sftptab.Problem{Code: "cancelled"}}
}

// SetSFTPPermissions changes the permission bits in set and clear, and no others, of items of a
// folder on the server.
func (a *App) SetSFTPPermissions(tab string, folder int, items []int, set, clear uint32) sftptab.Changed {
	if t := a.sftpTabs().Get(tab); t != nil {
		return t.SetPermissions(folder, items, set, clear)
	}
	return sftptab.Changed{Problem: sftptab.Problem{Code: "cancelled"}}
}

// Finder's Put Back needs a note that macOS makes at once only for the first item of a running
// app. It keeps the others' and writes them all with an item that comes at least 2 s after the
// one before (measured on macOS 27.3; 1.5 s was too short). So the last of several waits.
const putBackWait = 2500 * time.Millisecond

// TrashSFTPItems moves items of a folder on this Mac to the Trash. What the Trash doesn't
// take stays where it is.
func (a *App) TrashSFTPItems(tab string, folder int, items []int) sftptab.Changed {
	t := a.sftpTabs().Get(tab)
	if t == nil {
		return sftptab.Changed{Problem: sftptab.Problem{Code: "cancelled"}}
	}
	return t.Trash(folder, items, func(path string, last bool) error {
		if last {
			time.Sleep(putBackWait)
		}
		err := trashItemFunc(path)
		var none noTrashError
		if errors.As(err, &none) {
			return sftptab.ErrNoTrash
		}
		if err != nil { // macOS's sentence becomes the end of one of ours
			err = errors.New(strings.TrimRight(strings.TrimPrefix(err.Error(), "trash: "), "."))
		}
		return err
	})
}

// SFTPCountResult is the open question of a delete, or why there is none: home_folder for
// the user's home folder on the server or a folder that contains it.
type SFTPCountResult struct {
	Count   sftptab.Count   `json:"count"`
	Problem sftptab.Problem `json:"problem"`
}

// CountSFTPDelete asks whether to delete items of a folder on the server, and starts to
// count what is inside. The question and its count are in the tab's state.
func (a *App) CountSFTPDelete(tab string, folder int, items []int) SFTPCountResult {
	t := a.sftpTabs().Get(tab)
	if t == nil {
		return SFTPCountResult{Problem: sftptab.Problem{Code: "cancelled"}}
	}
	count, problem := t.CountDelete(folder, items)
	return SFTPCountResult{count, problem}
}

// CountSFTPDeleteAgain asks the same about what the delete row left.
func (a *App) CountSFTPDeleteAgain(tab string, row int) SFTPCountResult {
	t := a.sftpTabs().Get(tab)
	if t == nil {
		return SFTPCountResult{Problem: sftptab.Problem{Code: "cancelled"}}
	}
	count, problem := t.CountDeleteAgain(row)
	return SFTPCountResult{count, problem}
}

// StopSFTPDelete is the answer no to the question count.
func (a *App) StopSFTPDelete(tab string, count int) {
	if t := a.sftpTabs().Get(tab); t != nil {
		t.StopDelete(count)
	}
}

// DeleteSFTPItems is the answer yes, once: it deletes what the question count is about.
func (a *App) DeleteSFTPItems(tab string, count int) sftptab.Problem {
	if t := a.sftpTabs().Get(tab); t != nil {
		return t.DeleteItems(count)
	}
	return sftptab.Problem{Code: "cancelled"}
}

// notGuarded is the answer to all that would bring a server's file into a window without navigationGuarded.
var notGuarded = sftptab.Problem{Code: "failed", Reason: "Portty's window isn't protected. Restart Portty"}

// OpenSFTPFile reads a file of the server's pane for the page to show. Nothing of a server gets
// there while the window could be led to a stranger's page, which could call all of this. how is
// open, edit for the text of a file that has a preview, or app for the Mac's app for texts.
func (a *App) OpenSFTPFile(tab string, folder, item int, how string) sftptab.Opened {
	if !navigationGuarded.Load() {
		return sftptab.Opened{Problem: notGuarded}
	}
	if t := a.sftpTabs().Get(tab); t != nil {
		return t.Open(folder, item, how)
	}
	return sftptab.Opened{Problem: sftptab.Problem{Code: "cancelled"}}
}

// StopOpeningSFTPFile ends the OpenSFTPFile of a tab that is under way.
func (a *App) StopOpeningSFTPFile(tab string) {
	if t := a.sftpTabs().Get(tab); t != nil {
		t.StopOpening()
	}
}

// SFTPTransfers are the rows of the transfer list that are drawn. How many there
// are is in the tab's state, whose event says that they changed.
func (a *App) SFTPTransfers(tab string, first, count int) []sftptab.Row {
	if t := a.sftpTabs().Get(tab); t != nil {
		return t.Transfers(first, count)
	}
	return []sftptab.Row{}
}

// AnswerSFTPConflict answers the open question id of a transfer: replace, skip,
// merge, keep_both or cancel. all is "Apply to all".
func (a *App) AnswerSFTPConflict(tab string, id int, action string, all bool) {
	if t := a.sftpTabs().Get(tab); t != nil {
		t.AnswerConflict(id, action, all)
	}
}

// CancelSFTPTransfers cancels rows; none named: all of them.
func (a *App) CancelSFTPTransfers(tab string, rows []int) {
	if t := a.sftpTabs().Get(tab); t != nil {
		t.CancelTransfers(rows)
	}
}

// RetrySFTPTransfers starts failed and cancelled rows again; none named: all of them.
func (a *App) RetrySFTPTransfers(tab string, rows []int) {
	if t := a.sftpTabs().Get(tab); t != nil {
		t.RetryTransfers(rows)
	}
}

// SFTPTransferDetails lists what of a folder's row wasn't copied.
func (a *App) SFTPTransferDetails(tab string, row int) sftptab.Details {
	if t := a.sftpTabs().Get(tab); t != nil {
		return t.Details(row)
	}
	return sftptab.Details{Failed: []sftptab.Detail{}, Skipped: []sftptab.Detail{}}
}

// ClearSFTPTransfers empties the list, but for what isn't finished.
func (a *App) ClearSFTPTransfers(tab string) {
	if t := a.sftpTabs().Get(tab); t != nil {
		t.ClearTransfers()
	}
}

// UnfinishedSFTPTransfers counts the transfers of a tab that aren't over; "" for all tabs.
func (a *App) UnfinishedSFTPTransfers(tab string) int {
	if tab == "" {
		return a.sftpTabs().Unfinished()
	}
	return a.SFTPState(tab).Transfers.Unfinished
}

// SFTPLinkTargets reads where links point to, for the rows that are drawn.
func (a *App) SFTPLinkTargets(tab, side string, folder int, items []int) map[int]string {
	t := a.sftpTabs().Get(tab)
	if t == nil {
		return map[int]string{}
	}
	return t.LinkTargets(side, folder, items)
}

// CopySFTPPaths puts the full paths of items on the clipboard, one per line.
func (a *App) CopySFTPPaths(tab, side string, folder int, items []int) error {
	t := a.sftpTabs().Get(tab)
	if t == nil {
		return errors.New("the tab is closed")
	}
	text, err := t.Paths(side, folder, items)
	if err != nil {
		return err
	}
	set := a.setClipboardFunc
	if set == nil {
		set = runtime.ClipboardSetText
	}
	return set(a.ctx, text)
}
