package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/scottkw/portty/internal/daemon"
	"github.com/scottkw/portty/internal/sftptab"
	"github.com/scottkw/portty/internal/sshconn"
	"github.com/scottkw/portty/internal/testutil"
)

// sftpApp is an app whose SFTP tabs see a scratch folder as this Mac's home.
func sftpApp(t *testing.T) (app *App, home string) {
	t.Helper()
	testutil.ScratchSSH(t, "") // the stand-in Keychain
	t.Setenv("HOME", t.TempDir())
	home = t.TempDir()
	old := sftpHome
	sftpHome = func() (string, error) { return home, nil }
	t.Cleanup(func() { sftpHome = old })
	app = &App{}
	t.Cleanup(app.closeSFTP)
	return app, home
}

func TestOpenSFTPTab(t *testing.T) {
	unset := &App{}
	if res := unset.OpenSFTPTab("", "box"); res.ID != "" || res.Error != daemon.SSHErrFailed {
		t.Errorf("a test without a home got a tab: %+v", res)
	}

	app, home := sftpApp(t)
	if err := os.WriteFile(filepath.Join(home, "a.txt"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	id := saveOK(t, app, sshconn.Connection{Host: "h", User: "u", Auth: sshconn.AuthAuto})
	saved, alias := app.OpenSFTPTab(id, ""), app.OpenSFTPTab("", "box")
	if saved.ID == "" || saved.Server != "u@h" || saved.Error != "" {
		t.Errorf("by ID: %+v", saved)
	}
	if alias.ID == "" || alias.ID == saved.ID || alias.Server != "box" || alias.Error != "" {
		t.Errorf("by alias: %+v", alias)
	}
	res := app.OpenSFTPFolder(saved.ID, "mac", sftptab.Where{})
	if res.Problem.Code != "" || len(res.Folder.Items) != 1 || res.Folder.Items[0].Name != "a.txt" {
		t.Errorf("home: %+v", res)
	}
	if res := app.OpenSFTPFolder(saved.ID, "elsewhere", sftptab.Where{}); res.Problem.Code == "" {
		t.Errorf("an unknown side: %+v", res)
	}
	app.CloseSFTPTab(saved.ID)
	app.CloseSFTPTab(saved.ID) // harmless
	if res := app.OpenSFTPFolder(saved.ID, "mac", sftptab.Where{}); res.Problem.Code != "cancelled" {
		t.Errorf("a closed tab: %+v", res)
	}

	noKey := saveOK(t, app, sshconn.Connection{Host: "h", Auth: sshconn.AuthKey, KeyFile: "~/.ssh/nope"})
	edited := saveOK(t, app, sshconn.Connection{Host: "handmade", Auth: sshconn.AuthAuto})
	b, err := os.ReadFile(savedFile())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(savedFile(), []byte(strings.Replace(string(b), "handmade", "-oProxyCommand=x", 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct{ id, alias, code, detail string }{
		"key missing":    {noKey, "", daemon.SSHErrKeyMissing, "~/.ssh/nope"},
		"invalid record": {edited, "", daemon.SSHErrInvalid, ""},
		"unknown":        {"nope", "", daemon.SSHErrNotFound, ""},
		"bad alias":      {"", "-oProxyCommand=x", daemon.SSHErrInvalid, ""},
		"both":           {id, "box", daemon.SSHErrInvalid, ""},
		"neither":        {"", "", daemon.SSHErrInvalid, ""},
	} {
		res := app.OpenSFTPTab(c.id, c.alias)
		if res.ID != "" || res.Error != c.code || res.Detail == "" || (c.detail != "" && res.Detail != c.detail) {
			t.Errorf("%s: %+v", name, res)
		}
	}
}

// T-30-01: files are read and written by the app alone. Neither the service nor
// anything that answers a browser or another Mac can reach the code for it.
func TestSFTP_NotInTheService(t *testing.T) {
	const own = "github.com/scottkw/portty/internal/sftptab"
	list := func(pkg string) string {
		t.Helper()
		out, err := goListDeps("", pkg)
		if err != nil {
			t.Fatal(err)
		}
		return "\n" + out
	}
	if !strings.Contains(list("."), "\n"+own+"\n") {
		t.Fatal("the app doesn't use the package, so this test proves nothing")
	}
	for _, pkg := range []string{"./internal/daemon", "./internal/webserver", "./internal/relay", "./internal/tailnet"} {
		deps := list(pkg)
		for _, banned := range []string{own, "github.com/pkg/sftp"} {
			if strings.Contains(deps, "\n"+banned+"\n") {
				t.Errorf("%s depends on %s", pkg, banned)
			}
		}
	}
}
