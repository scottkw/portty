package main

// Phase 30: the SFTP tabs, for the Mac app's own page only. Files never go
// through the background service, so no browser and no other Mac can ask for them.

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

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

// sftpTabs are the open tabs, with the file of the last folders set.
func (a *App) sftpTabs() *sftptab.Tabs {
	a.sftpOnce.Do(func() { a.sftp.File = filepath.Join(configDir(), "sftp-folders.json") })
	return &a.sftp
}

// SFTPTabResult is the new tab, or a daemon.SSHErr* code with its detail.
type SFTPTabResult struct {
	ID     string `json:"id"`
	Server string `json:"server"` // user@host, the host, or the alias
	Error  string `json:"error"`
	Detail string `json:"detail"`
}

// OpenSFTPTab opens an SFTP tab for a saved connection or a host of the ssh
// config. It refuses with the codes of CreateSSHSession.
func (a *App) OpenSFTPTab(connectionID, alias string) SFTPTabResult {
	refuse := func(code, detail string) SFTPTabResult { return SFTPTabResult{Error: code, Detail: detail} }
	if (alias == "") == (connectionID == "") {
		return refuse(daemon.SSHErrInvalid, "name one connection, by its alias or its ID")
	}
	target, key := sshconn.Target{Host: alias}, "alias:"+alias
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
		key = "id:" + connectionID
	} else if !sshconn.ValidAlias(alias) {
		return refuse(daemon.SSHErrInvalid, "that host alias has characters ssh can't take")
	}
	home, err := sftpHome()
	if err != nil {
		return refuse(daemon.SSHErrFailed, err.Error())
	}
	return SFTPTabResult{ID: a.sftpTabs().Open(target, key, home).ID, Server: target.Server()}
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
