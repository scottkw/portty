package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/scottkw/portty/internal/daemon"
	"github.com/scottkw/portty/internal/sftptab"
	"github.com/scottkw/portty/internal/sshconn"
	"github.com/scottkw/portty/internal/testutil"
	"github.com/scottkw/portty/internal/updater"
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
	app.ReconnectSFTP(tab)
	app.CancelSFTPConnect(tab)
	app.AnswerSFTPQuestion(tab, 1, true, "x")
	if s := app.SFTPState(tab); s.Link != "" {
		t.Errorf("a closed tab: %+v", s)
	}
}

// A file up and one down, a name that exists, and a lost link, over a real
// /usr/bin/ssh and with the real clock.
func TestSFTP_TransferEndToEnd(t *testing.T) {
	app, home := sftpApp(t)
	serverHome, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	big := bytes.Repeat([]byte("0123456789abcdef"), 1<<18) // 4 MB
	put := func(dir, name string, content []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), content, 0o640); err != nil {
			t.Fatal(err)
		}
	}
	has := func(dir, name string, want []byte) {
		t.Helper()
		if got, err := os.ReadFile(filepath.Join(dir, name)); err != nil || !bytes.Equal(got, want) {
			t.Errorf("%s has %d bytes, want %d: %v", name, len(got), len(want), err)
		}
	}
	put(home, "up", big)
	put(serverHome, "down", big[1:])
	put(serverHome, "taken", []byte("new"))
	put(home, "taken", []byte("old"))
	if err := os.Mkdir(filepath.Join(serverHome, "folder"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("inside", filepath.Join(serverHome, "folder", "link")); err != nil {
		t.Fatal(err)
	}
	put(filepath.Join(serverHome, "folder"), "inside", []byte("in it"))
	srv, _ := testutil.ScratchLogin(t, testutil.SSHDOptions{SFTP: testutil.SFTPServer(serverHome)})
	p := newSFTPPage(t, app, "")
	tab := p.open(saveOK(t, app, sshconn.Connection{Host: "box", Auth: sshconn.AuthAuto}))
	folders := map[string]sftptab.Folder{}
	for _, side := range []string{"mac", "server"} {
		res := app.OpenSFTPFolder(tab, side, sftptab.Where{})
		if res.Problem.Code != "" {
			t.Fatalf("%+v", res.Problem)
		}
		folders[side] = res.Folder
	}
	start := func(from, to string, names ...string) {
		t.Helper()
		var ids []int
		for _, i := range folders[from].Items {
			if slices.Contains(names, i.Name) {
				ids = append(ids, i.ID)
			}
		}
		if p := app.StartSFTPTransfers(tab, from, folders[from].ID, ids, sftptab.Target{Folder: folders[to].ID}); p.Code != "" {
			t.Fatalf("%+v", p)
		}
	}
	until := func(what string, ok func(sftptab.State) bool) sftptab.State {
		t.Helper()
		testutil.WaitFor(t, 20*time.Second, func() bool { s, _, _ := p.told(tab); return ok(s) }, "never %s", what)
		s, _, _ := p.told(tab)
		return s
	}
	start("mac", "server", "up")
	start("server", "mac", "down", "taken", "folder")
	asked := until("asked", func(s sftptab.State) bool { return s.Conflict != nil }).Conflict
	if asked.Case != "file" || asked.Name != "taken" || asked.Now.Size != 3 || asked.Owner || asked.Gap != "" {
		t.Errorf("%+v", asked)
	}
	app.AnswerSFTPConflict(tab, asked.ID, "replace", false)
	until("over", func(s sftptab.State) bool { return s.Transfers.Unfinished == 0 })
	has(serverHome, "up", big)
	has(home, "down", big[1:])
	has(home, "taken", []byte("new"))
	has(home, "folder/inside", []byte("in it"))
	until("told to read the folders again", func(s sftptab.State) bool { return s.MacGot > 0 && s.ServerGot > 0 })
	if rows := app.SFTPTransfers(tab, 0, 9); len(rows) != 4 && len(rows) != 3 { // "up" may have been over at the second start
		t.Errorf("%+v", rows)
	} else if at := slices.IndexFunc(rows, func(r sftptab.Row) bool { return r.Folder }); at < 0 || rows[at].Links != 1 ||
		!slices.Equal(app.SFTPTransferDetails(tab, rows[at].ID).Skipped, []sftptab.Detail{{Path: "link", Reason: "links aren't copied"}}) {
		t.Errorf("%+v", rows)
	}

	// A new folder, a new name and a move, on the server.
	there := folders["server"].ID
	made := app.NewSFTPFolder(tab, "server", there, "made")
	var up int
	for _, i := range app.OpenSFTPFolder(tab, "server", sftptab.Where{Folder: there}).Folder.Items {
		if i.Name == "up" {
			up = i.ID
		}
	}
	renamed := app.RenameSFTPItem(tab, "server", there, up, "Up")
	moved := app.MoveSFTPItems(tab, "server", there, []int{up}, sftptab.Target{Folder: there, Item: made.Select})
	if ok := (sftptab.Changed{}); made.Problem != ok.Problem || renamed != (sftptab.Changed{Select: up}) || moved != ok {
		t.Errorf("%+v, %+v, %+v", made, renamed, moved)
	}
	has(serverHome, "made/Up", big)

	// A drop from another app. Only what macOS says was dragged is uploaded, whatever the page sends.
	outside := t.TempDir()
	put(outside, "dropped", []byte("dropped"))
	put(outside, "never dragged", nil)
	app.ClearSFTPTransfers(tab)
	drop := func(names ...string) sftptab.Problem {
		for i := range names {
			names[i] = filepath.Join(outside, names[i])
		}
		return app.UploadDroppedFiles(tab, names, sftptab.Target{Folder: there, Item: made.Select})
	}
	if p := drop("dropped"); p.Code != "bad_drop" {
		t.Errorf("a test sees the user's last drag: %+v", p)
	}
	old := droppedPaths
	droppedPaths = func() []string {
		return []string{filepath.Join(outside, "dropped"), filepath.Join(outside, "two\nlines")}
	}
	t.Cleanup(func() { droppedPaths = old })
	if p := drop("never dragged"); p.Code != "bad_drop" || app.SFTPState(tab).Transfers.Rows != 0 {
		t.Errorf("%+v, %+v", p, app.SFTPTransfers(tab, 0, 9))
	}
	if p := drop("dropped", "never dragged"); p.Code != "bad_drop" {
		t.Errorf("%+v", p)
	}
	until("dropped", func(s sftptab.State) bool { return s.Transfers.Done == 1 && s.Transfers.Rows == 1 })
	has(serverHome, "made/dropped", []byte("dropped"))
	if p := drop("dropped"); p != (sftptab.Problem{}) {
		t.Errorf("%+v", p)
	}
	until("asked", func(s sftptab.State) bool { return s.Conflict != nil })
	app.CancelSFTPTransfers(tab, nil)
	app.ClearSFTPTransfers(tab)

	// Its permissions.
	if c := app.SetSFTPPermissions(tab, there, []int{made.Select}, 0o020, 0o005); c != (sftptab.Changed{}) {
		t.Errorf("%+v", c)
	}
	if info, err := os.Stat(filepath.Join(serverHome, "made")); err != nil || info.Mode().Perm() != 0o770 {
		t.Errorf("%v, %v", info, err)
	}

	// To the Trash, which is a scratch folder here, and a delete on the server.
	trash := func() sftptab.Changed {
		t.Helper()
		f := app.OpenSFTPFolder(tab, "mac", sftptab.Where{Folder: folders["mac"].ID}).Folder
		i := slices.IndexFunc(f.Items, func(i sftptab.Item) bool { return i.Name == "up" })
		if i < 0 {
			t.Fatalf("%+v", f.Items)
		}
		return app.TrashSFTPItems(tab, f.ID, []int{f.Items[i].ID})
	}
	if c := trash(); c.Failed != 1 || c.Problem.Reason != "refusing to trash from a test binary" {
		t.Errorf("a test reaches the user's Trash: %+v", c)
	}
	realTrash, bin := trashItemFunc, t.TempDir()
	t.Cleanup(func() { trashItemFunc = realTrash })
	for text, want := range map[error]sftptab.Problem{
		errors.New("trash: “up” couldn’t be moved."):        {Code: "failed", Name: "up", Reason: "“up” couldn’t be moved"},
		noTrashError("trash: The volume doesn’t have one."): {Code: "no_trash", Name: "up", Reason: "this disk has no Trash"},
	} {
		trashItemFunc = func(string) error { return text }
		if c := trash(); c.Problem != want || c.Failed != 1 {
			t.Errorf("%+v", c)
		}
	}
	has(home, "up", big)
	trashItemFunc = func(at string) error { return os.Rename(at, filepath.Join(bin, filepath.Base(at))) }
	if c := trash(); c != (sftptab.Changed{}) {
		t.Errorf("%+v", c)
	}
	has(bin, "up", big)
	question := app.CountSFTPDelete(tab, there, []int{made.Select})
	if question.Problem.Code != "" || question.Count.Kind != "folder" {
		t.Fatalf("%+v", question)
	}
	app.StopSFTPDelete(tab, question.Count.ID)
	if p := app.DeleteSFTPItems(tab, question.Count.ID); p.Code == "" {
		t.Error("a stopped question started a delete")
	}
	question = app.CountSFTPDelete(tab, there, []int{made.Select})
	counted := until("counted", func(s sftptab.State) bool { return s.Count != nil && s.Count.Done }).Count
	if counted.ID != question.Count.ID || counted.Items != 2 {
		t.Errorf("%+v", counted)
	}
	if p := app.DeleteSFTPItems(tab, counted.ID); p.Code != "" {
		t.Errorf("%+v", p)
	}
	until("deleted", func(s sftptab.State) bool { return s.Transfers.Done == 1 && s.Transfers.Rows == 1 })
	if _, err := os.Lstat(filepath.Join(serverHome, "made")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("it is still there: %v", err)
	}
	has(serverHome, "down", big[1:])
	app.ClearSFTPTransfers(tab)

	start("server", "mac", "taken")
	until("asked", func(s sftptab.State) bool { return s.Conflict != nil })
	srv.Reset()
	s := until("lost", func(s sftptab.State) bool { return s.Link == sftptab.LinkLost })
	if s.Conflict != nil || s.Transfers.Failed != 1 || s.Transfers.Retry != 1 {
		t.Errorf("%+v", s)
	}
	app.ReconnectSFTP(tab)
	p.until(tab, sftptab.LinkUp)
	app.RetrySFTPTransfers(tab, nil)
	until("asked", func(s sftptab.State) bool { return s.Conflict != nil })
	app.CancelSFTPTransfers(tab, nil)
	app.ClearSFTPTransfers(tab)
	if s := app.SFTPState(tab); s.Transfers != (sftptab.Totals{}) || s.Conflict != nil {
		t.Errorf("cleared: %+v", s)
	}
	app.CloseSFTPTab(tab)

	// All of these are harmless without the tab.
	if p := app.StartSFTPTransfers(tab, "mac", 1, []int{1}, sftptab.Target{}); p.Code != "cancelled" {
		t.Errorf("%+v", p)
	}
	if p := app.UploadDroppedFiles(tab, []string{"/x"}, sftptab.Target{}); p.Code != "cancelled" {
		t.Errorf("%+v", p)
	}
	app.StopSFTPDelete(tab, 1)
	for _, p := range []sftptab.Problem{app.CountSFTPDelete(tab, 1, []int{1}).Problem, app.CountSFTPDeleteAgain(tab, 1).Problem, app.DeleteSFTPItems(tab, 1)} {
		if p.Code != "cancelled" {
			t.Errorf("%+v", p)
		}
	}
	for _, c := range []sftptab.Changed{app.NewSFTPFolder(tab, "mac", 1, "x"), app.RenameSFTPItem(tab, "mac", 1, 1, "x"),
		app.MoveSFTPItems(tab, "mac", 1, []int{1}, sftptab.Target{}), app.TrashSFTPItems(tab, 1, []int{1}), app.SetSFTPPermissions(tab, 1, []int{1}, 1, 0)} {
		if c.Problem.Code != "cancelled" {
			t.Errorf("%+v", c)
		}
	}
	if rows := app.SFTPTransfers(tab, 0, 9); rows == nil || len(rows) != 0 {
		t.Errorf("%+v", rows)
	}
	if d := app.SFTPTransferDetails(tab, 1); d.Failed == nil || d.Skipped == nil {
		t.Errorf("%+v", d)
	}
	app.AnswerSFTPConflict(tab, 1, "replace", false)
	app.CancelSFTPTransfers(tab, nil)
	app.RetrySFTPTransfers(tab, nil)
	app.ClearSFTPTransfers(tab)
}

// Wails takes any dragged link for a file: https://host/Users/me/key becomes /Users/me/key.
// macOS knows which ones are. The pasteboard has a name of its own, and is not the user's.
func TestFilesOnPasteboard(t *testing.T) {
	name := "app.portty.test." + rand.Text()
	run := func(script string) {
		t.Helper()
		const with = "ObjC.import('AppKit'); function run([name, ...files]) { const pb = $.NSPasteboard.pasteboardWithName(name); %s }"
		args := []string{"-l", "JavaScript", "-e", fmt.Sprintf(with, script), name, "/scratch/a b", "/scratch/two\nlines"}
		if out, err := exec.Command("/usr/bin/osascript", args...).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	t.Cleanup(func() { run("pb.releaseGlobally") })
	if got := filesOnPasteboard(name); len(got) != 0 {
		t.Errorf("an empty one has %q", got)
	}
	run(`pb.clearContents
		const links = ['https://example.com/scratch/secret', 'mailto:a@example.com', 'https://example.com'].map((l) => $.NSURL.URLWithString(l))
		pb.writeObjects($([...files.map((f) => $.NSURL.fileURLWithPath(f)), ...links]))`)
	if got, want := filesOnPasteboard(name), []string{"/scratch/a b", "/scratch/two\nlines"}; !slices.Equal(got, want) {
		t.Errorf("%q, want %q", got, want)
	}
}

// T-31-02: a picture of the server reaches the page only while the window can't be led away.
func TestSFTP_OpenFile(t *testing.T) {
	app, _ := sftpApp(t)
	if res := app.OpenSFTPFile("nope", 1, 1, "open"); res.Problem.Code == "" || res.Data != nil {
		t.Errorf("an unknown tab: %+v", res)
	}
	serverHome, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	const shown = "iVBORw0KGgoAAAANSUhEUgAAAAUAAAADCAIAAADUVFKvAAAAAElFTkSuQmCC"
	picture, err := base64.StdEncoding.DecodeString(shown)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(serverHome, "cat.png"), picture, 0o600); err != nil {
		t.Fatal(err)
	}
	asked, hold := new(atomic.Int64), new(sync.Mutex) // bytes that reached the server
	serve := testutil.SFTPServer(serverHome)
	testutil.ScratchLogin(t, testutil.SSHDOptions{SFTP: func(c io.ReadWriteCloser) { serve(counting{c, asked, hold}) }})
	tab := app.OpenSFTPTab(saveOK(t, app, sshconn.Connection{Host: "box", Auth: sshconn.AuthAuto}), "").ID
	testutil.WaitFor(t, 20*time.Second, func() bool { return app.SFTPState(tab).Link == sftptab.LinkUp }, "never up")
	folder := app.OpenSFTPFolder(tab, "server", sftptab.Where{}).Folder
	if len(folder.Items) != 1 {
		t.Fatalf("%+v", folder)
	}

	t.Cleanup(func() { navigationGuarded.Store(false) })
	navigationGuarded.Store(false)
	was := asked.Load()
	res := app.OpenSFTPFile(tab, folder.ID, folder.Items[0].ID, "open")
	if res.Problem.Reason != "Portty's window isn't protected. Restart Portty" || res.Problem.Code != "failed" || res.Data != nil {
		t.Errorf("without the navigation rule: %+v", res)
	}
	if asked.Load() != was {
		t.Error("the server was asked")
	}

	navigationGuarded.Store(true)
	res = app.OpenSFTPFile(tab, folder.ID, folder.Items[0].ID, "open")
	if res.Kind != "image" || !bytes.Equal(res.Data, picture) || res.Problem.Code != "" || asked.Load() == was {
		t.Errorf("%+v", res)
	}
	page, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{`"kind":"image"`, `"name":"cat.png"`, `"mime":"image/png"`, `"key":"`, `"size":45`, `"data":"` + shown + `"`, `"problem":{"code":""`} {
		if !strings.Contains(string(page), field) {
			t.Errorf("no %s in %s", field, page)
		}
	}

	hold.Lock()
	defer hold.Unlock()
	got := make(chan sftptab.Opened)
	go func() { got <- app.OpenSFTPFile(tab, folder.ID, folder.Items[0].ID, "open") }()
	testutil.WaitFor(t, 10*time.Second, func() bool { return app.SFTPState(tab).Opening != nil }, "nothing is opening")
	if page, err = json.Marshal(app.SFTPState(tab)); err != nil || !strings.Contains(string(page), `"opening":{"name":"cat.png","got":0,"size":45}`) {
		t.Errorf("%s, %v", page, err)
	}
	app.StopOpeningSFTPFile("nope")
	app.StopOpeningSFTPFile(tab)
	if res := <-got; res.Problem.Code != "cancelled" || res.Data != nil {
		t.Errorf("stopped: %+v", res)
	}
}

// counting counts what is read from it, and holds it back while hold is locked.
type counting struct {
	io.ReadWriteCloser
	n    *atomic.Int64
	hold *sync.Mutex
}

func (c counting) Read(p []byte) (int, error) {
	n, err := c.ReadWriteCloser.Read(p)
	c.hold.Lock()
	defer c.hold.Unlock()
	c.n.Add(int64(n))
	return n, err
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
	if reason := app.DeleteConnection(id, nil); reason != "" {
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

// sftpPage is the page of a test: it hears the app, and types typed at every
// question of a sign-in.
type sftpPage struct {
	t     *testing.T
	app   *App
	typed string

	mu     sync.Mutex
	states map[string]sftptab.State
	asked  int
	saves  map[string]int // the events sftp:save, by tab
	// Everything the page was told, for the search for secrets.
	events, results [][]byte
}

func newSFTPPage(t *testing.T, app *App, typed string) *sftpPage {
	t.Helper()
	p := &sftpPage{t: t, app: app, typed: typed, states: map[string]sftptab.State{}, saves: map[string]int{}}
	app.emitEventFunc = func(name string, data any) {
		b, err := json.Marshal(data)
		if err != nil {
			t.Error(err)
		}
		p.mu.Lock()
		defer p.mu.Unlock()
		p.events = append(p.events, []byte(name), b)
		switch name {
		case "sftp:save":
			p.saves[data.(string)]++
		case "sftp:state":
			s := data.(sftptab.State)
			p.states[s.Tab] = s
			if s.Question != nil {
				p.asked++
				go app.AnswerSFTPQuestion(s.Tab, s.Question.ID, true, p.typed)
			}
		}
	}
	return p
}

// got records what a binding returned.
func (p *sftpPage) got(result string) string {
	p.record(result)
	return result
}

func (p *sftpPage) record(result any) {
	b, err := json.Marshal(result)
	if err != nil {
		p.t.Error(err)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.results = append(p.results, b)
}

func (p *sftpPage) told(tab string) (state sftptab.State, asked, saves int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.states[tab], p.asked, p.saves[tab]
}

// until waits for the tab's link to be link.
func (p *sftpPage) until(tab, link string) {
	p.t.Helper()
	testutil.WaitFor(p.t, 20*time.Second, func() bool { s, _, _ := p.told(tab); return s.Link == link }, "never %s", link)
}

// open opens a tab for the connection and waits until it is up.
func (p *sftpPage) open(id string) string {
	p.t.Helper()
	res := p.app.OpenSFTPTab(id, "")
	if res.Error != "" {
		p.t.Fatalf("OpenSFTPTab: %+v", res)
	}
	p.until(res.ID, sftptab.LinkUp)
	return res.ID
}

// list reads the first folder of the server.
func (p *sftpPage) list(tab string) {
	p.t.Helper()
	res := p.app.OpenSFTPFolder(tab, "server", sftptab.Where{})
	p.record(res)
	p.record(p.app.SFTPState(tab))
	if res.Problem.Code != "" {
		p.t.Fatalf("the first folder: %+v", res.Problem)
	}
}

func (p *sftpPage) question(tab string) SSHQuestion {
	p.t.Helper()
	var q SSHQuestion
	testutil.WaitFor(p.t, 15*time.Second, func() bool {
		_, _, saves := p.told(tab)
		q = p.app.SFTPSaveQuestion(tab)
		return q.ID != "" && saves > 0
	}, "the page wasn't told of a question to save")
	p.record(q)
	return q
}

// quiet checks that no question comes for a moment.
func (p *sftpPage) quiet(tab, when string) {
	p.t.Helper()
	time.Sleep(300 * time.Millisecond)
	if q := p.app.SFTPSaveQuestion(tab); q.ID != "" {
		p.t.Errorf("asked %s: %+v", when, q)
	}
}

func TestSFTPSave(t *testing.T) {
	const typed = "s3cret"
	start := func(t *testing.T) (p *sftpPage, srv *testutil.SSHD, dir, id string) {
		t.Helper()
		app, _ := sftpApp(t)
		srv = testutil.StartSSHD(t, testutil.SSHDOptions{Password: typed, SFTP: testutil.SFTPServer(t.TempDir())})
		dir = testutil.ScratchSSH(t, "")
		for name, text := range map[string]string{"config": srv.Alias("box"), "known_hosts": srv.KnownHostsLine(srv.HostKey)} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		return newSFTPPage(t, app, typed), srv, dir, saveOK(t, app, sshconn.Connection{Host: "box", Auth: sshconn.AuthPassword})
	}
	answer := func(t *testing.T, p *sftpPage, tab, id, action, want string) {
		t.Helper()
		if got := p.app.AnswerSFTPSave(tab, id, action); got != want {
			t.Errorf("%s: %q, want %q", action, got, want)
		}
	}

	t.Run("save", func(t *testing.T) {
		p, _, dir, id := start(t)
		tab := p.open(id)
		p.quiet(tab, "before the first folder")
		p.list(tab)
		q := p.question(tab)
		if len(q.Kinds) != 1 || q.Kinds[0] != "password" || len(q.Replace) != 0 {
			t.Errorf("asked %+v", q)
		}
		answer(t, p, tab, "another", "save", "expired")
		answer(t, p, tab, q.ID, "delete everything", "failed")
		locked := filepath.Join(dir, "keychain-locked")
		if err := os.WriteFile(locked, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		answer(t, p, tab, q.ID, "save", "locked")
		if again := p.question(tab); again.ID != q.ID { // it can be tried again
			t.Errorf("asked %+v", again)
		}
		if err := os.Remove(locked); err != nil {
			t.Fatal(err)
		}
		answer(t, p, tab, q.ID, "save", "saved")
		answer(t, p, tab, q.ID, "save", "expired")
		p.quiet(tab, "after the save")

		_, before, _ := p.told(tab)
		second := p.open(id)
		p.list(second)
		p.quiet(second, "about what is saved")
		if _, after, _ := p.told(second); after != before {
			t.Error("the saved password was asked for")
		}
		if got := p.app.SavedSignIn(id); len(got.Kinds) != 1 || got.Kinds[0] != "password" {
			t.Errorf("saved %+v", got)
		}
	})
	t.Run("never", func(t *testing.T) {
		p, _, _, id := start(t)
		tab := p.open(id)
		p.list(tab)
		answer(t, p, tab, p.question(tab).ID, "never", "done")
		if offer := p.app.ListConnections().Saved[0].Offer; offer != sshconn.OfferNever {
			t.Errorf("the connection offers %q", offer)
		}
		second := p.open(id)
		p.list(second)
		p.quiet(second, "after Never")
	})
	t.Run("not now", func(t *testing.T) {
		p, srv, _, id := start(t)
		tab := p.open(id)
		p.list(tab)
		answer(t, p, tab, p.question(tab).ID, "not_now", "done")
		srv.Reset()
		p.until(tab, sftptab.LinkLost)
		p.app.ReconnectSFTP(tab)
		p.until(tab, sftptab.LinkUp)
		p.list(tab)
		p.quiet(tab, "again in this tab")
		second := p.open(id)
		p.list(second)
		p.question(second)
	})
	t.Run("ends with the tab", func(t *testing.T) {
		p, _, _, id := start(t)
		tab := p.open(id)
		p.list(tab)
		q := p.question(tab)
		_, _, before := p.told(tab)
		p.app.CloseSFTPTab(tab)
		if left := p.app.SFTPSaveQuestion(tab); left.ID != "" {
			t.Errorf("still asks %+v", left)
		}
		if _, _, after := p.told(tab); after == before {
			t.Error("the page wasn't told")
		}
		answer(t, p, tab, q.ID, "save", "expired")
	})
	t.Run("connection deleted", func(t *testing.T) {
		p, _, _, id := start(t)
		tab := p.open(id)
		p.list(tab)
		q := p.question(tab)
		if reason := p.app.DeleteConnection(id, nil); reason != "" {
			t.Fatal(reason)
		}
		answer(t, p, tab, q.ID, "never", "failed") // there is nowhere to write it
		answer(t, p, tab, p.question(tab).ID, "save", "expired")
		if got := p.app.SavedSignIn(id); len(got.Kinds) != 0 {
			t.Errorf("saved for a deleted connection: %+v", got)
		}
	})
}

// stuck is a server's channel that gives no more data of files after the first MB, until over.
// All other answers go on: a second file has to begin also when the first one took that MB.
type stuck struct {
	io.ReadWriteCloser
	mu   sync.Mutex
	in   []byte // the start of an answer
	left int
	held []byte
	over bool
}

func (s *stuck) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.in = append(s.in, p...)
	var out []byte
	for len(s.in) > 4 {
		n := 4 + int(binary.BigEndian.Uint32(s.in))
		if len(s.in) < n {
			break
		}
		const data = 103
		if s.in[4] == data {
			s.left -= n
		}
		if s.in[4] == data && s.left < 0 && !s.over {
			s.held = append(s.held, s.in[:n]...)
		} else {
			out = append(out, s.in[:n]...)
		}
		s.in = s.in[n:]
	}
	_, err := s.ReadWriteCloser.Write(out)
	return len(p), err
}

func (s *stuck) release() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.over = true
	_, _ = s.ReadWriteCloser.Write(s.held)
	s.held = nil
}

// downloads starts n downloads in a tab of its own, which stand still in the middle until
// release. home is the folder they go to.
func downloads(t *testing.T, app *App, home string, n int) (tab string, release func()) {
	t.Helper()
	dir := t.TempDir()
	for i := range n {
		name := filepath.Join(dir, "big"+strconv.Itoa(i))
		if err := os.WriteFile(name, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Truncate(name, 16<<20); err != nil {
			t.Fatal(err)
		}
	}
	over := make(chan struct{})
	release = sync.OnceFunc(func() { close(over) })
	t.Cleanup(release)
	serve := testutil.SFTPServer(dir)
	testutil.ScratchLogin(t, testutil.SSHDOptions{SFTP: func(c io.ReadWriteCloser) {
		s := &stuck{ReadWriteCloser: c, left: 1 << 20}
		go func() { <-over; s.release() }()
		serve(s)
	}})
	tab = app.OpenSFTPTab("", "box").ID
	testutil.WaitFor(t, 20*time.Second, func() bool { return app.SFTPState(tab).Link == sftptab.LinkUp }, "never up")
	mac, server := app.OpenSFTPFolder(tab, "mac", sftptab.Where{}), app.OpenSFTPFolder(tab, "server", sftptab.Where{Typed: dir})
	if mac.Problem.Code != "" || server.Problem.Code != "" || len(server.Folder.Items) != n {
		t.Fatalf("%+v, %+v", mac, server)
	}
	var ids []int
	for _, i := range server.Folder.Items {
		ids = append(ids, i.ID)
	}
	if p := app.StartSFTPTransfers(tab, "server", server.Folder.ID, ids, sftptab.Target{Folder: mac.Folder.ID}); p.Code != "" {
		t.Fatalf("%+v", p)
	}
	testutil.WaitFor(t, 20*time.Second, func() bool { return len(unfinishedCopies(t, home)) == n }, "not all of them began")
	return tab, release
}

// unfinishedCopies are the part files in dir.
func unfinishedCopies(t *testing.T, dir string) []string {
	t.Helper()
	parts, err := filepath.Glob(filepath.Join(dir, ".*.portty-part"))
	if err != nil {
		t.Fatal(err)
	}
	return parts
}

// sshChildren are the running ssh of this test.
func sshChildren(t *testing.T) (pids []int) {
	t.Helper()
	out, _ := exec.Command("/usr/bin/pgrep", "-P", strconv.Itoa(os.Getpid()), "-x", "ssh").Output()
	for _, line := range strings.Fields(string(out)) {
		pid, err := strconv.Atoi(line)
		if err != nil {
			t.Fatal(err)
		}
		pids = append(pids, pid)
	}
	return pids
}

// SFTP-09: however the app ends, its ssh ends with it and no half file is left on the
// Mac, within the time that the shortest-tempered of those who end it gives.
func TestQuit_EndsTabs(t *testing.T) {
	for name, c := range map[string]struct {
		quit   func(*App)
		frozen bool // ssh doesn't hear that it is to end
	}{
		"Quit Everything":  {quit: (*App).QuitAll},
		"the window's end": {quit: func(a *App) { a.shutdown(context.Background()) }},
		"told to quit":     {quit: (*App).onTerminate, frozen: true},
		"power off":        {quit: (*App).onSystemPowerOff},
	} {
		t.Run(name, func(t *testing.T) {
			app, home := sftpApp(t)
			app.ctx, app.quitFunc = context.Background(), func() {}
			app.emitEventFunc = func(string, any) {}
			tab, _ := downloads(t, app, home, 2)
			if n, all := app.UnfinishedSFTPTransfers(tab), app.UnfinishedSFTPTransfers(""); n != 2 || all != 2 {
				t.Errorf("%d unfinished in the tab, %d in all", n, all)
			}
			children := sshChildren(t)
			if len(children) != 1 {
				t.Fatalf("ssh runs as %v", children)
			}
			if c.frozen {
				if err := syscall.Kill(children[0], syscall.SIGSTOP); err != nil {
					t.Fatal(err)
				}
			}
			began := time.Now()
			c.quit(app)
			if took := time.Since(began); took > updater.StopWait-500*time.Millisecond {
				t.Errorf("took %v, and an installer waits %v", took, updater.StopWait)
			}
			if left := sshChildren(t); len(left) != 0 {
				t.Errorf("ssh still runs as %v", left)
			}
			if left := unfinishedCopies(t, home); len(left) != 0 {
				t.Errorf("left %q", left)
			}
			if n := app.UnfinishedSFTPTransfers(tab); n != 0 {
				t.Errorf("%d unfinished in a closed tab", n)
			}
		})
	}
	// It needs a window, so its text has to do: it only hides.
	src, err := os.ReadFile("app.go")
	if err != nil {
		t.Fatal(err)
	}
	_, body, _ := strings.Cut(string(src), "\nfunc (a *App) QuitGUIOnly() {")
	if body, _, _ = strings.Cut(body, "\n}\n"); body == "" || strings.Contains(strings.ToLower(body), "sftp") {
		t.Errorf("QuitGUIOnly: %s", body)
	}
}
