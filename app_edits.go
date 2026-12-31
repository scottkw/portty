package main

// Phase 31: files of a server that are being edited. The page names an edit by its ID and sends text,
// never a path; it hears of all edits with the event edits:state.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/scottkw/portty/internal/sftptab"
)

// editsDir is where edits are kept: below Portty's own folder, never a temporary one. "" when there
// is no such folder; then no text opens. A test sets its own.
var editsDir = func() string {
	if testing.Testing() {
		return ""
	}
	if _, err := os.UserConfigDir(); err != nil { // configDir would be a temporary folder
		return ""
	}
	return filepath.Join(configDir(), "edits.noindex") // Spotlight skips a folder named so (31-SECURITY-REVIEW.md, F-9)
}

// downloadsDir is where Get Server's Version puts the user's own. A test sets its own: none may write
// to the user's.
var downloadsDir = func() (string, error) {
	if testing.Testing() {
		return "", errors.New("this test has set no Downloads folder")
	}
	home, err := os.UserHomeDir()
	return filepath.Join(home, "Downloads"), err
}

// SFTPTextApp is what the app for texts of servers is called, "" for none.
func (a *App) SFTPTextApp() string { return a.sftpTabs().TextApp() }

// StopSFTPEdit ends the opening of an edit in its Mac app, or, once it is open there, the uploading of later saves.
func (a *App) StopSFTPEdit(id string) { a.sftpTabs().StopEdit(id) }

// SaveSFTPEditAgain uploads what a Mac app saved once more, after a failure. How that goes is in the edit's state.
func (a *App) SaveSFTPEditAgain(id string) { a.sftpTabs().SaveEditAgain(id) }

// SFTPEdits are all edits, for a page that has just mounted.
func (a *App) SFTPEdits() []sftptab.Edit { return a.sftpTabs().Edits() }

// DraftSFTPEdit keeps the newest text of an edit on this Mac. A problem means that it wasn't.
func (a *App) DraftSFTPEdit(id, text string) sftptab.Problem {
	return a.sftpTabs().DraftEdit(id, text)
}

// SaveSFTPEdit does the same, and then puts the text on the server. How that goes is in the edit's
// state; a problem means that nothing is sent.
func (a *App) SaveSFTPEdit(id, text string) sftptab.Problem {
	return a.sftpTabs().SaveEdit(id, text)
}

// CloseSFTPEdit closes the editor of an edit. keep: what the server hasn't got stays on this Mac.
func (a *App) CloseSFTPEdit(id string, keep bool) { a.sftpTabs().CloseEdit(id, keep) }

// AnswerSFTPEdit answers an edit's question: cancel, overwrite, server, create or into. An answer to a
// question that isn't open any more, or of another kind, does nothing.
func (a *App) AnswerSFTPEdit(id string, question int, action string) sftptab.EditAnswer {
	if action == "server" && !navigationGuarded.Load() { // as OpenSFTPFile
		no := notGuarded
		no.Name = a.editName(id)
		return sftptab.EditAnswer{Problem: no}
	}
	return a.sftpTabs().AnswerEdit(id, question, action)
}

// OpenKeptSFTPEdit opens an editor for an edit that has none, in a tab that leads to its server.
func (a *App) OpenKeptSFTPEdit(tab, id string) sftptab.Opened {
	if !navigationGuarded.Load() { // as OpenSFTPFile
		return sftptab.Opened{Problem: notGuarded}
	}
	if t := a.sftpTabs().Get(tab); t != nil {
		return t.OpenKept(id)
	}
	return sftptab.Opened{Problem: sftptab.Problem{Code: "cancelled"}}
}

// UploadSFTPEdit uploads an edit that has no editor, once its connection has a link, and says which connection that
// is, as Edit.Conn: the page shows its SFTP tab or opens one. "" when it can't be uploaded.
func (a *App) UploadSFTPEdit(id string) string { return a.sftpTabs().UploadEdit(id) }

// SaveSFTPEditCopy saves the text of an edit where the user says in macOS's own panel. The page never names a
// path. No name and no problem: the user cancelled.
func (a *App) SaveSFTPEditCopy(id string) sftptab.EditCopy {
	to, err := a.saveFileDialogFunc(a.ctx, runtime.SaveDialogOptions{Title: "Save a Copy", DefaultFilename: a.editName(id), CanCreateDirectories: true})
	if err != nil {
		return sftptab.EditCopy{Problem: sftptab.Problem{Code: "failed", Reason: err.Error()}}
	}
	if to == "" {
		return sftptab.EditCopy{}
	}
	return a.sftpTabs().SaveEditCopy(id, to)
}

// editName is what an edit is called, "" when there is none.
func (a *App) editName(id string) string {
	for _, e := range a.sftpTabs().Edits() {
		if e.ID == id {
			return e.Name
		}
	}
	return ""
}

// DiscardSFTPEdit deletes an edit from this Mac for good. A problem: it is still there. moved is what lay
// beside its copy and is in Downloads now.
func (a *App) DiscardSFTPEdit(id string) sftptab.Discarded { return a.sftpTabs().DiscardEdit(id) }

// SFTPEditCounts is what the page's question says before an SFTP tab, a connection or, with neither, the app goes.
// unkept are the edits, by ID, whose newest text the page couldn't put on this Mac's disk, and why.
func (a *App) SFTPEditCounts(tab, connection string, unkept map[string]string) sftptab.EditCounts {
	return a.sftpTabs().CountEdits(tab, connection, unkept)
}

// keepWait is how long an update waits for the page's newest texts. A page that doesn't answer costs at most what
// was typed since the last safety copy, which is about a second.
const keepWait = time.Second

// keepEdits asks the page to put the newest text of every editor on this Mac's disk, and waits for that a little.
func (a *App) keepEdits() {
	if !slices.ContainsFunc(a.sftpTabs().Edits(), func(e sftptab.Edit) bool { return e.Tab != "" && e.App == "" }) {
		return
	}
	kept := make(chan struct{})
	a.editsKeptMu.Lock()
	a.editsKeptN++
	n := a.editsKeptN
	a.editsKept = kept
	a.editsKeptMu.Unlock()
	a.emitEvent("edits:keep", n)
	select {
	case <-kept:
	case <-time.After(keepWait):
	}
}

// SFTPEditsKept is the page's answer to the event edits:keep with this number.
func (a *App) SFTPEditsKept(n int) {
	a.editsKeptMu.Lock()
	defer a.editsKeptMu.Unlock()
	if n == a.editsKeptN && a.editsKept != nil {
		close(a.editsKept)
		a.editsKept = nil
	}
}

// editNotificationID begins the identifier of a notification about an edit; the edit's ID follows, so that the next one
// of the same file takes its place.
const editNotificationID = "portty.edit."

// noticeEdit says that a file in a Mac app wasn't uploaded, or needs an answer, when Portty isn't in front. It names
// the file and nothing else: others may see the screen. A click only shows Portty (handleNotificationClick).
func (a *App) noticeEdit(e sftptab.Edit) {
	if a.appActiveAndVisible() {
		return
	}
	title, body := "“"+e.Name+"” wasn't uploaded", "Your edit is kept on this Mac. Open Portty to upload it again."
	switch {
	case e.Missing:
		title, body = "“"+e.Name+"” isn't uploaded any more", "Its copy was renamed, moved or deleted, so later saves stay on this Mac. Open the file in Portty again."
	case e.State == sftptab.EditWaiting:
		title, body = "“"+e.Name+"” needs an answer", "It isn't uploaded yet. Open Portty to answer."
	}
	a.sendNotificationFunc(editNotificationID+e.ID, title, body)
}

// editLines is what an update's question says of edits. The page's own are in keptEdits.ts.
func editLines(c sftptab.EditCounts) (lines []string) {
	switch {
	case c.Unsent == 1:
		lines = append(lines, "1 file has an edit that isn't on the server. It's kept on this Mac, and you can upload it after the restart.")
	case c.Unsent > 1:
		lines = append(lines, fmt.Sprintf("%d files have edits that aren't on the server. They're kept on this Mac, and you can upload them after the restart.", c.Unsent))
	}
	switch {
	case c.InApps == 1:
		lines = append(lines, "1 file is open in another app. After the restart, later saves there stay on this Mac.")
	case c.InApps > 1:
		lines = append(lines, fmt.Sprintf("%d files are open in other apps. After the restart, later saves there stay on this Mac.", c.InApps))
	}
	switch {
	case c.Unsafe == 1:
		lines = append(lines, "1 edit can't be kept on this Mac: "+c.Reason+". It is lost if you go on.")
	case c.Unsafe > 1:
		lines = append(lines, fmt.Sprintf("%d edits can't be kept on this Mac: %s. They are lost if you go on.", c.Unsafe, c.Reason))
	}
	for _, name := range c.Writing {
		lines = append(lines, "Portty is writing into “"+name+"” right now. If you go on, that file stays cut short until you upload again.")
	}
	return lines
}
