package main

// Phase 31 (FILE-02): the app that texts of servers are opened in: the Mac's own for plain text, or the one that the
// user chose. The page says that a choice is to be made, never which; the background service and other Macs have no
// part in it.

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/scottkw/portty/internal/sftptab"
	"github.com/scottkw/portty/internal/sshconn"
)

// The Mac's app for text files, and what opens a file in one. A test sets its own.
var defaultAppFunc, openInAppFunc = defaultTextApp, openInApp

// EditorApp is the app for texts of servers, for Settings.
type EditorApp struct {
	Name    string `json:"name"`    // "" for none
	Chosen  bool   `json:"chosen"`  // else it is the Mac's default
	Missing bool   `json:"missing"` // the chosen one isn't there any more, or is another app by now
	Copies  int    `json:"copies"`  // unchanged copies of server files that nobody watches
	Bytes   int64  `json:"bytes"`   // of those
	Error   string `json:"error"`   // why what was asked for wasn't done, as whole sentences
}

// chosenApp is editor-app.json. An app at the path with another bundle ID is another app.
type chosenApp struct {
	Path   string `json:"path"`
	Bundle string `json:"bundle"`
}

func editorAppFile() string { return filepath.Join(configDir(), "editor-app.json") }

// editorApp is the app for texts of servers, and whether the user chose it. The problem is no_app or app_gone; no other
// app is used then.
func editorApp() (app sftptab.MacApp, chosen bool, p sftptab.Problem) {
	var is chosenApp
	b, err := os.ReadFile(editorAppFile())
	if err == nil && (json.Unmarshal(b, &is) != nil || !filepath.IsAbs(is.Path) || is.Bundle == "") {
		err = errors.New("it is damaged")
	}
	if err == nil {
		app = sftptab.MacApp{Path: is.Path, Bundle: is.Bundle, Name: appName(is.Path)}
		if !isThere(app) {
			p.Code = "app_gone"
		}
		return app, true, p
	}
	if !errors.Is(err, fs.ErrNotExist) { // it stays as it is until the next choice
		log.Printf("sftp: the choice of an app can't be read, so the Mac's default counts: %s", sftptab.Reason(err))
	}
	if app.Path, err = defaultAppFunc(); err == nil {
		var ok bool
		if app.Bundle, ok = editsText(app.Path); ok {
			app.Name = appName(app.Path)
			return app, false, p
		}
	}
	return sftptab.MacApp{}, false, sftptab.Problem{Code: "no_app"}
}

func textApp() (sftptab.MacApp, sftptab.Problem) {
	app, _, p := editorApp()
	return app, p
}

// appName is what Finder calls the app at this path, for one that is gone its name on the disk.
func appName(path string) string {
	name, _, err := appInfo(path)
	if err != nil {
		name = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}
	return sftptab.AppName(name)
}

// isThere reports whether app is still at its place and still edits text.
func isThere(app sftptab.MacApp) bool {
	id, ok := editsText(app.Path)
	return ok && strings.EqualFold(id, app.Bundle)
}

// openIn is the one way in which a file gets to an app, so the look at the app is here: a file can be opened again long
// after the app was chosen.
func openIn(app sftptab.MacApp, file string) error {
	if !isThere(app) {
		return sftptab.ErrAppGone
	}
	return openInAppFunc(app.Path, file)
}

// SFTPEditorApp is the app for texts of servers as Settings shows it.
func (a *App) SFTPEditorApp() EditorApp {
	app, chosen, p := editorApp()
	n, bytes := a.sftpTabs().OldCopies()
	return EditorApp{Name: app.Name, Chosen: chosen, Missing: p.Code == "app_gone", Copies: n, Bytes: bytes}
}

// RemoveSFTPCopies deletes the copies that Settings counts. One that changed since stays, as an edit.
func (a *App) RemoveSFTPCopies() EditorApp {
	if err := a.sftpTabs().RemoveCopies(); err != nil {
		return a.refused("Couldn't remove all copies: " + sftptab.Reason(err) + ".")
	}
	return a.SFTPEditorApp()
}

// ChooseSFTPEditorApp lets the user pick the app in macOS's own panel.
func (a *App) ChooseSFTPEditorApp() EditorApp {
	path, err := a.openFileDialogFunc(a.ctx, runtime.OpenDialogOptions{
		// No filter: Wails makes a type of "*.app" that no app has, and the panel would grey them all out.
		Title: "Choose an App", DefaultDirectory: "/Applications", ResolvesAliases: true,
	})
	if err != nil {
		log.Printf("choose an app for server files: %v", err)
	}
	if err != nil || path == "" {
		return a.SFTPEditorApp()
	}
	id, ok := editsText(path)
	if !ok {
		return a.refused(appName(path) + " can't edit text files. Choose a text editor.")
	}
	b, err := json.Marshal(chosenApp{Path: path, Bundle: id})
	if err == nil {
		err = sshconn.ReplaceFile(editorAppFile(), b)
	}
	return a.saved(err)
}

// ResetSFTPEditorApp goes back to the Mac's default.
func (a *App) ResetSFTPEditorApp() EditorApp {
	err := os.Remove(editorAppFile())
	if errors.Is(err, fs.ErrNotExist) {
		err = nil
	}
	return a.saved(err)
}

func (a *App) saved(err error) EditorApp {
	if err != nil {
		return a.refused("Couldn't save the choice: " + sftptab.Reason(err) + ".")
	}
	return a.SFTPEditorApp()
}

func (a *App) refused(why string) EditorApp {
	now := a.SFTPEditorApp()
	now.Error = why
	return now
}
