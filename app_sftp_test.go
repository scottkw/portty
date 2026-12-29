package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/scottkw/portty/internal/daemon"
	"github.com/scottkw/portty/internal/sftptab"
	"github.com/scottkw/portty/internal/sshconn"
	"github.com/scottkw/portty/internal/testutil"
)

// sftpApp is an app whose SFTP tabs see a scratch folder as this Mac's home.
func sftpApp(t *testing.T) (app *App, home string) {
	t.Helper()
	// The stand-in Keychain, and a way to no server at all.
	testutil.ScratchSSH(t, "Host *\n  ProxyCommand /usr/bin/false\n")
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

// From the saved connection to both home folders, over a real /usr/bin/ssh.
func TestSFTP_EndToEnd(t *testing.T) {
	app, home := sftpApp(t)
	serverHome, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{filepath.Join(home, "here.txt"), filepath.Join(serverHome, "there.txt")} {
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	testutil.ScratchLogin(t, testutil.SSHDOptions{SFTP: testutil.SFTPServer(serverHome)})
	states := make(chan sftptab.State, 16)
	app.emitEventFunc = func(name string, data any) {
		if name == "sftp:state" {
			states <- data.(sftptab.State)
		}
	}
	tab := app.OpenSFTPTab(saveOK(t, app, sshconn.Connection{Host: "box", Auth: sshconn.AuthAuto}), "").ID
	for up := false; !up; {
		select {
		case s := <-states:
			if up = s.Link == sftptab.LinkUp; s.Tab != tab || s.Link == sftptab.LinkFailed || s.Question != nil {
				t.Fatalf("state %+v", s)
			}
		case <-time.After(20 * time.Second):
			t.Fatal("never up")
		}
	}
	if s := app.SFTPState(tab); s.Link != sftptab.LinkUp {
		t.Errorf("a page that has just mounted gets %+v", s)
	}
	for side, want := range map[string]string{"mac": "here.txt", "server": "there.txt"} {
		res := app.OpenSFTPFolder(tab, side, sftptab.Where{})
		if res.Problem.Code != "" || len(res.Folder.Items) != 1 || res.Folder.Items[0].Name != want {
			t.Errorf("%s: %+v", side, res)
		}
	}
	app.CloseSFTPTab(tab)
	if out, _ := exec.Command("/usr/bin/pgrep", "-P", strconv.Itoa(os.Getpid()), "-x", "ssh").Output(); len(out) != 0 {
		t.Errorf("ssh is still running: %s", out)
	}
	// All of these are harmless without the tab.
	app.ConnectSFTP(tab)
	app.CancelSFTPConnect(tab)
	app.AnswerSFTPQuestion(tab, 1, true, "x")
	if s := app.SFTPState(tab); s.Link != "" {
		t.Errorf("a closed tab: %+v", s)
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

func TestLastFolders(t *testing.T) {
	app, home := sftpApp(t)
	if err := os.Mkdir(filepath.Join(home, "Sites"), 0o700); err != nil {
		t.Fatal(err)
	}
	id := saveOK(t, app, sshconn.Connection{Host: "h", Auth: sshconn.AuthAuto})
	start := func(connection, alias string) string {
		t.Helper()
		res := app.OpenSFTPFolder(app.OpenSFTPTab(connection, alias).ID, "mac", sftptab.Where{})
		if res.Problem.Code != "" {
			t.Fatalf("%+v", res.Problem)
		}
		return res.Folder.Path
	}
	for _, c := range [][2]string{{id, ""}, {"", "box"}} {
		tab := app.OpenSFTPTab(c[0], c[1]).ID
		if res := app.OpenSFTPFolder(tab, "mac", sftptab.Where{Typed: "~/Sites"}); res.Problem.Code != "" {
			t.Fatalf("%+v", res.Problem)
		}
		if got := start(c[0], c[1]); got != "~/Sites" {
			t.Errorf("%v starts in %q", c, got)
		}
	}
	file := filepath.Join(configDir(), "sftp-folders.json")
	if reason := app.DeleteConnection(id); reason != "" {
		t.Fatal(reason)
	}
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), id) || !strings.Contains(string(b), "alias:box") {
		t.Errorf("after the delete: %s", b)
	}
}

func TestCopyPaths(t *testing.T) {
	app, home := sftpApp(t)
	var copied []string
	app.setClipboardFunc = func(_ context.Context, text string) error {
		copied = append(copied, text)
		return nil
	}
	for _, name := range []string{"a", "b\x1b"} {
		if err := os.WriteFile(filepath.Join(home, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	tab := app.OpenSFTPTab("", "box").ID
	f := app.OpenSFTPFolder(tab, "mac", sftptab.Where{}).Folder
	byName := map[string]int{}
	for _, i := range f.Items {
		byName[i.Name] = i.ID
	}
	if err := app.CopySFTPPaths(tab, "mac", f.ID, []int{byName["a"]}); err != nil {
		t.Error(err)
	}
	if err := app.CopySFTPPaths(tab, "mac", f.ID, []int{byName["a"], byName[`b\u001B`]}); err == nil {
		t.Error("copied a name that isn't exact")
	}
	if err := app.CopySFTPPaths("nope", "mac", f.ID, []int{byName["a"]}); err == nil {
		t.Error("copied from a tab that isn't open")
	}
	if len(copied) != 1 || copied[0] != filepath.Join(home, "a") {
		t.Errorf("clipboard: %q", copied)
	}
	if err := os.Symlink("a", filepath.Join(home, "l")); err != nil {
		t.Fatal(err)
	}
	f = app.OpenSFTPFolder(tab, "mac", sftptab.Where{Folder: f.ID}).Folder
	for _, i := range f.Items {
		if i.Kind == "link" {
			if got := app.SFTPLinkTargets(tab, "mac", f.ID, []int{i.ID}); got[i.ID] != "a" {
				t.Errorf("target %v", got)
			}
		}
	}
	if got := app.SFTPLinkTargets("nope", "mac", 1, []int{1}); got == nil || len(got) != 0 {
		t.Errorf("no tab: %v", got)
	}
}
