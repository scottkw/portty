package main

// Phase 31: files of a server that are being edited. The page names an edit by its ID and sends text,
// never a path; it hears of all edits with the event edits:state.

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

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
