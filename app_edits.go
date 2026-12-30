package main

// Phase 31: files of a server that are being edited. The page names an edit by its ID and sends text,
// never a path; it hears of all edits with the event edits:state.

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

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
	return filepath.Join(configDir(), "edits")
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
	return a.sftpTabs().AnswerEdit(id, question, action)
}

// OpenKeptSFTPEdit opens an editor for an edit that has none, in a tab that leads to its server.
func (a *App) OpenKeptSFTPEdit(tab, id string) sftptab.Opened {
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
	tabs := a.sftpTabs()
	name := ""
	for _, e := range tabs.Edits() {
		if e.ID == id {
			name = e.Name
		}
	}
	to, err := a.saveFileDialogFunc(a.ctx, runtime.SaveDialogOptions{Title: "Save a Copy", DefaultFilename: name, CanCreateDirectories: true})
	if err != nil {
		return sftptab.EditCopy{Problem: sftptab.Problem{Code: "failed", Reason: err.Error()}}
	}
	if to == "" {
		return sftptab.EditCopy{}
	}
	return tabs.SaveEditCopy(id, to)
}

// DiscardSFTPEdit deletes an edit from this Mac for good. A problem: it is still there.
func (a *App) DiscardSFTPEdit(id string) sftptab.Problem { return a.sftpTabs().DiscardEdit(id) }

func (a *App) SFTPEditCounts(tab, connection string, unkept map[string]string) sftptab.EditCounts {
	return a.sftpTabs().CountEdits(tab, connection, unkept)
}

func (a *App) SFTPEditsKept(n int) {}

func editLines(c sftptab.EditCounts) []string { return nil }
