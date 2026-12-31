package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/scottkw/portty/internal/sftptab"
	"github.com/scottkw/portty/internal/sshconn"
	"github.com/scottkw/portty/internal/testutil"
	"github.com/scottkw/portty/internal/updater"
)

func TestSFTP_EditEndToEnd(t *testing.T) {
	if dir := editsDir(); dir != "" {
		t.Fatalf("a test that set no edits folder has %s", dir)
	}
	if dir, err := downloadsDir(); dir != "" || err == nil {
		t.Fatalf("a test that set no Downloads folder has %s", dir)
	}
	edits, downloads := filepath.Join(t.TempDir(), "edits"), t.TempDir()
	old, oldDownloads := editsDir, downloadsDir
	editsDir, downloadsDir = func() string { return edits }, func() (string, error) { return downloads, nil }
	t.Cleanup(func() { editsDir, downloadsDir = old, oldDownloads })
	app, _ := sftpApp(t)

	var mu sync.Mutex
	var states []string // of the one edit, in their order
	var page string
	app.emitEventFunc = func(name string, data any) {
		if name != "edits:state" {
			return
		}
		b, err := json.Marshal(data)
		if err != nil {
			t.Error(err)
		}
		mu.Lock()
		defer mu.Unlock()
		page = string(b)
		for _, e := range data.([]sftptab.Edit) {
			if n := len(states); n == 0 || states[n-1] != e.State {
				states = append(states, e.State)
			}
		}
	}
	// It does nothing, and there is nothing yet.
	for _, id := range []string{"", "nope", "../x"} {
		if p, q := app.DraftSFTPEdit(id, "x"), app.SaveSFTPEdit(id, "x"); p.Code == "" || q.Code == "" {
			t.Errorf("%q: %+v, %+v", id, p, q)
		}
		app.CloseSFTPEdit(id, false)
		if a := app.AnswerSFTPEdit(id, 0, "overwrite"); a != (sftptab.EditAnswer{}) {
			t.Errorf("%q: %+v", id, a)
		}
	}
	if b, err := json.Marshal(app.SFTPEdits()); err != nil || string(b) != "[]" {
		t.Errorf("%s, %v", b, err)
	}
	if _, err := os.Stat(edits); !os.IsNotExist(err) {
		t.Errorf("a folder was made for no edit: %v", err)
	}

	serverHome, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(serverHome, "app.conf")
	if err := os.WriteFile(file, []byte("port 80\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	testutil.ScratchLogin(t, testutil.SSHDOptions{SFTP: testutil.SFTPServer(serverHome)})
	tab := app.OpenSFTPTab(saveOK(t, app, sshconn.Connection{Host: "box", Auth: sshconn.AuthAuto}), "").ID
	testutil.WaitFor(t, 20*time.Second, func() bool { return app.SFTPState(tab).Link == sftptab.LinkUp }, "never up")
	folder := app.OpenSFTPFolder(tab, "server", sftptab.Where{}).Folder
	t.Cleanup(func() { navigationGuarded.Store(false) })
	navigationGuarded.Store(true)
	o := app.OpenSFTPFile(tab, folder.ID, folder.Items[0].ID, "open")
	if o.Kind != "text" || o.Text != "port 80\n" || o.Edit == nil || o.Edit.Tab != tab {
		t.Fatalf("%+v", o)
	}
	if b, err := json.Marshal(o); err != nil || !strings.Contains(string(b), `"text":"port 80\n"`) || !strings.Contains(string(b), `"edit":{"id":"`+o.Edit.ID) {
		t.Errorf("%s, %v", b, err)
	}

	if p := app.SaveSFTPEdit(o.Edit.ID, "port 8080\n"); p.Code != "" {
		t.Fatalf("%+v", p)
	}
	testutil.WaitFor(t, 20*time.Second, func() bool { return app.SFTPEdits()[0].State == sftptab.EditOpen }, "not saved")
	if got, err := os.ReadFile(file); err != nil || string(got) != "port 8080\n" {
		t.Errorf("%q, %v", got, err)
	}
	mu.Lock()
	if !slices.Equal(states, []string{"open", "edited", "uploading", "open"}) || strings.Contains(page, `"saved":0`) || !strings.Contains(page, `"state":"open"`) {
		t.Errorf("%q, %s", states, page)
	}
	mu.Unlock()

	seen := 0
	if err := filepath.WalkDir(edits, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if seen++; info.Mode().Perm() != map[bool]fs.FileMode{true: 0o700, false: 0o600}[d.IsDir()] {
			t.Errorf("%s has %v", strings.TrimPrefix(path, edits), info.Mode())
		}
		return nil
	}); err != nil || seen != 4 { // the folder, the edit's, edit.json and text
		t.Errorf("%d files and folders, %v", seen, err)
	}

	// Another start finds what isn't on the server; it is asked for nothing.
	if p := app.DraftSFTPEdit(o.Edit.ID, "port 9090\n"); p.Code != "" {
		t.Errorf("%+v", p)
	}
	next := &App{}
	t.Cleanup(next.closeSFTP)
	if all := next.SFTPEdits(); len(all) != 1 || all[0].ID != o.Edit.ID || all[0].State != sftptab.EditKept || all[0].Name != "app.conf" || all[0].Unreadable != "" {
		t.Errorf("after a new start: %+v", all)
	}
	if got, err := os.ReadFile(file); err != nil || string(got) != "port 8080\n" {
		t.Errorf("%q, %v", got, err)
	}
	if p := app.DraftSFTPEdit(o.Edit.ID, "port 8080\n"); p.Code != "" {
		t.Errorf("%+v", p)
	}

	// Somebody else changes it on the server.
	if err := os.WriteFile(file, []byte("theirs\n"), 0); err != nil {
		t.Fatal(err)
	}
	if p := app.SaveSFTPEdit(o.Edit.ID, "mine\n"); p.Code != "" {
		t.Fatalf("%+v", p)
	}
	testutil.WaitFor(t, 20*time.Second, func() bool { return app.SFTPEdits()[0].State != sftptab.EditUploading }, "still uploading")
	q := app.SFTPEdits()[0].Question
	if q == nil {
		t.Fatalf("no question: %+v", app.SFTPEdits())
	}
	mu.Lock()
	if !strings.Contains(page, `"question":{"id":1,"kind":"changed","cause":"","folder":"","why":"","server":{"size":7,"time":`) {
		t.Errorf("%s", page)
	}
	mu.Unlock()
	a := app.AnswerSFTPEdit(o.Edit.ID, q.ID, "server")
	if a.Edit == nil || a.Edit.ID == o.Edit.ID || a.Text != "theirs\n" || a.Copy != "app (your version).conf" {
		t.Fatalf("%+v", a)
	}
	if got, err := os.ReadFile(filepath.Join(downloads, a.Copy)); err != nil || string(got) != "mine\n" {
		t.Errorf("%q, %v", got, err)
	}

	app.CloseSFTPEdit(a.Edit.ID, true)
	if left, err := os.ReadDir(edits); err != nil || len(left) != 0 || len(app.SFTPEdits()) != 0 {
		t.Errorf("closed: %v, %v", left, err)
	}
}

// After a new start an edit is listed, saved elsewhere, uploaded through a tab that is opened for it, and discarded.
func TestSFTP_KeptEdits(t *testing.T) {
	edits := filepath.Join(t.TempDir(), "edits")
	old := editsDir
	editsDir = func() string { return edits }
	t.Cleanup(func() { editsDir = old })
	app, _ := sftpApp(t)
	serverHome, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a.conf", "b.conf"} {
		if err := os.WriteFile(filepath.Join(serverHome, name), []byte("one\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	testutil.ScratchLogin(t, testutil.SSHDOptions{SFTP: testutil.SFTPServer(serverHome)})
	box := saveOK(t, app, sshconn.Connection{Host: "box", Auth: sshconn.AuthAuto})
	tab := app.OpenSFTPTab(box, "").ID
	testutil.WaitFor(t, 20*time.Second, func() bool { return app.SFTPState(tab).Link == sftptab.LinkUp }, "never up")
	folder := app.OpenSFTPFolder(tab, "server", sftptab.Where{}).Folder
	t.Cleanup(func() { navigationGuarded.Store(false) })
	navigationGuarded.Store(true)
	var ids []string
	for i := range 2 {
		o := app.OpenSFTPFile(tab, folder.ID, folder.Items[i].ID, "open")
		if o.Edit == nil {
			t.Fatalf("%+v", o)
		}
		if p := app.DraftSFTPEdit(o.Edit.ID, "mine\n"); p.Code != "" {
			t.Fatalf("%+v", p)
		}
		ids = append(ids, o.Edit.ID)
	}

	next := &App{} // the first one is as good as dead
	t.Cleanup(next.closeSFTP)
	copyTo, asked := filepath.Join(t.TempDir(), "copy.conf"), ""
	next.saveFileDialogFunc = func(_ context.Context, o wailsruntime.SaveDialogOptions) (string, error) {
		asked = o.DefaultFilename
		return copyTo, nil
	}
	if all := next.SFTPEdits(); len(all) != 2 || all[0].Conn != "id:"+box || all[0].Gone {
		t.Fatalf("%+v", all)
	}
	if c := next.SaveSFTPEditCopy(ids[0]); c != (sftptab.EditCopy{Name: "copy.conf"}) || asked != "a.conf" {
		t.Errorf("%+v, %q", c, asked)
	}
	if got, err := os.ReadFile(copyTo); err != nil || string(got) != "mine\n" {
		t.Errorf("%q, %v", got, err)
	}
	copyTo = ""
	if c := next.SaveSFTPEditCopy(ids[0]); c != (sftptab.EditCopy{}) {
		t.Errorf("cancelled: %+v", c)
	}

	if conn := next.UploadSFTPEdit(ids[0]); conn != "id:"+box {
		t.Errorf("%q", conn)
	}
	if again := next.OpenSFTPTab(box, ""); again.Error != "" {
		t.Fatalf("%+v", again)
	}
	testutil.WaitFor(t, 20*time.Second, func() bool { return len(next.SFTPEdits()) == 1 }, "not uploaded")
	for name, want := range map[string]string{"a.conf": "mine\n", "b.conf": "one\n"} {
		if got, err := os.ReadFile(filepath.Join(serverHome, name)); err != nil || string(got) != want {
			t.Errorf("%s: %q, %v", name, got, err)
		}
	}

	files := next.OpenSFTPFolder("sftp-1", "server", sftptab.Where{}).Folder
	if o := next.OpenSFTPFile("sftp-1", files.ID, files.Items[1].ID, "open"); len(o.Kept) != 1 || o.Kept[0].ID != ids[1] || o.Edit != nil {
		t.Errorf("%+v", o)
	}
	// Nothing of a server comes into a window without its guard, by no way.
	navigationGuarded.Store(false)
	if o := next.OpenKeptSFTPEdit("sftp-1", ids[1]); o.Edit != nil || o.Text != "" || o.Problem != notGuarded {
		t.Errorf("%+v", o)
	}
	named := notGuarded
	named.Name = "b.conf"
	if a := next.AnswerSFTPEdit(ids[1], 1, "server"); a != (sftptab.EditAnswer{Problem: named}) {
		t.Errorf("%+v", a)
	}
	if a := next.AnswerSFTPEdit(ids[1], 1, "cancel"); a != (sftptab.EditAnswer{}) {
		t.Errorf("%+v", a)
	}
	navigationGuarded.Store(true)
	if o := next.OpenKeptSFTPEdit("sftp-1", ids[1]); o.Edit == nil || o.Edit.Tab != "sftp-1" || o.Text != "mine\n" {
		t.Errorf("%+v", o)
	}
	next.CloseSFTPEdit(ids[1], true)
	if o := next.OpenKeptSFTPEdit("nope", ids[1]); o.Problem.Code != "cancelled" {
		t.Errorf("%+v", o)
	}

	if reason := next.DeleteConnection(box, nil); reason != "" {
		t.Fatal(reason)
	}
	if e := next.SFTPEdits()[0]; e.ID != ids[1] || !e.Gone || next.UploadSFTPEdit(e.ID) != "" {
		t.Errorf("%+v", e)
	}
	if p := next.DiscardSFTPEdit(ids[1]).Problem; p != (sftptab.Problem{}) || len(next.SFTPEdits()) != 0 {
		t.Errorf("%+v", p)
	}
	if left, err := os.ReadDir(edits); err != nil || len(left) != 0 {
		t.Errorf("%v, %v", left, err)
	}
	if b, err := json.Marshal(sftptab.EditCopy{Name: "x"}); err != nil || string(b) != `{"name":"x","problem":{"code":"","reason":"","name":""}}` {
		t.Errorf("%s, %v", b, err)
	}
}

// mute is a server's channel that never hears of what is written into a file while deaf is on.
type mute struct {
	io.ReadWriteCloser
	deaf  *atomic.Bool
	heard []byte
}

func (m *mute) Read(p []byte) (int, error) {
	for len(m.heard) == 0 {
		packet := make([]byte, 4)
		if _, err := io.ReadFull(m.ReadWriteCloser, packet); err != nil {
			return 0, err
		}
		packet = append(packet, make([]byte, binary.BigEndian.Uint32(packet))...)
		if _, err := io.ReadFull(m.ReadWriteCloser, packet[4:]); err != nil {
			return 0, err
		}
		const write = 6
		if packet[4] != write || !m.deaf.Load() {
			m.heard = packet
		}
	}
	n := copy(p, m.heard)
	m.heard = m.heard[n:]
	return n, nil
}

// editing gives app an SFTP tab with an editor for each of these files of a server; each has "one\n". deaf keeps
// from the server what is written into files.
func editing(t *testing.T, app *App, names ...string) (tab, dir string, ids map[string]string, deaf *atomic.Bool) {
	t.Helper()
	edits, old := filepath.Join(t.TempDir(), "edits"), editsDir
	editsDir = func() string { return edits }
	t.Cleanup(func() { editsDir = old; navigationGuarded.Store(false) })
	navigationGuarded.Store(true)
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		full := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("one\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	serve := testutil.SFTPServer(dir)
	deaf = &atomic.Bool{}
	testutil.ScratchLogin(t, testutil.SSHDOptions{SFTP: func(c io.ReadWriteCloser) { serve(&mute{ReadWriteCloser: c, deaf: deaf}) }})
	tab, ids = app.OpenSFTPTab("", "box").ID, map[string]string{}
	testutil.WaitFor(t, 20*time.Second, func() bool { return app.SFTPState(tab).Link == sftptab.LinkUp }, "never up")
	for _, name := range names {
		folder := app.OpenSFTPFolder(tab, "server", sftptab.Where{Typed: filepath.Join(dir, filepath.Dir(name))}).Folder
		i := slices.IndexFunc(folder.Items, func(i sftptab.Item) bool { return i.Name == filepath.Base(name) })
		if i < 0 {
			t.Fatalf("no %s in %+v", name, folder)
		}
		o := app.OpenSFTPFile(tab, folder.ID, folder.Items[i].ID, "open")
		if o.Edit == nil {
			t.Fatalf("%+v", o)
		}
		ids[name] = o.Edit.ID
	}
	return tab, dir, ids, deaf
}

// editIs waits until an edit is as is says, and gives it.
func editIs(t *testing.T, app *App, id, what string, is func(sftptab.Edit) bool) (e sftptab.Edit) {
	t.Helper()
	testutil.WaitFor(t, 20*time.Second, func() bool {
		all := app.SFTPEdits()
		i := slices.IndexFunc(all, func(e sftptab.Edit) bool { return e.ID == id })
		if i >= 0 {
			e = all[i]
		}
		return i >= 0 && is(e)
	}, "%s", what)
	return e
}

func inState(state string) func(sftptab.Edit) bool {
	return func(e sftptab.Edit) bool { return e.State == state }
}

// intoItself lets the upload of an edit write into its file, which the server never hears: the file is empty then.
func intoItself(t *testing.T, app *App, dir, name string, ids map[string]string, deaf *atomic.Bool) {
	t.Helper()
	locked := filepath.Join(dir, filepath.Dir(name))
	if err := os.Chmod(locked, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o700) })
	if p := app.SaveSFTPEdit(ids[name], "mine\n"); p.Code != "" {
		t.Fatalf("%+v", p)
	}
	q := editIs(t, app, ids[name], "no question", inState(sftptab.EditWaiting)).Question
	deaf.Store(true)
	app.AnswerSFTPEdit(ids[name], q.ID, "into")
	full := filepath.Join(dir, name)
	testutil.WaitFor(t, 20*time.Second, func() bool { info, err := os.Stat(full); return err == nil && info.Size() == 0 }, "not written into")
}

// FILE-04: whatever ends Portty, in the middle of whatever, it ends in time, and the next start has every edit.
func TestEnds_KeepEdits(t *testing.T) {
	for name, quit := range map[string]func(*App){
		"Quit Everything": (*App).QuitAll,
		"told to quit":    (*App).onTerminate,
		"power off":       (*App).onSystemPowerOff,
	} {
		t.Run(name, func(t *testing.T) {
			app, _ := sftpApp(t)
			app.ctx, app.quitFunc = context.Background(), func() {}
			app.emitEventFunc = func(string, any) {}
			tab, dir, ids, deaf := editing(t, app, "saved", "asks", "typed", "etc/into")
			if err := os.WriteFile(filepath.Join(dir, "asks"), []byte("theirs\n"), 0); err != nil {
				t.Fatal(err)
			}
			for name, state := range map[string]string{"asks": sftptab.EditWaiting, "typed": sftptab.EditEdited} {
				do := app.SaveSFTPEdit
				if name == "typed" {
					do = app.DraftSFTPEdit
				}
				if p := do(ids[name], "mine\n"); p.Code != "" {
					t.Fatalf("%+v", p)
				}
				editIs(t, app, ids[name], "not "+state, inState(state))
			}
			intoItself(t, app, dir, "etc/into", ids, deaf)
			if p := app.SaveSFTPEdit(ids["saved"], "mine\n"); p.Code != "" {
				t.Fatalf("%+v", p)
			}
			if p := app.DraftSFTPEdit(ids["saved"], "mine, newer\n"); p.Code != "" {
				t.Fatalf("%+v", p)
			}
			if c := app.SFTPEditCounts(tab, "", nil); c.Unsent != 4 || !slices.Equal(c.Writing, []string{"into"}) || c.Unsafe != 0 {
				t.Errorf("%+v", c)
			}

			began := time.Now()
			quit(app)
			if took := time.Since(began); took > updater.StopWait-500*time.Millisecond {
				t.Errorf("took %v, and an installer waits %v", took, updater.StopWait)
			}
			if left := sshChildren(t); len(left) != 0 {
				t.Errorf("ssh still runs as %v", left)
			}

			next := &App{}
			t.Cleanup(next.closeSFTP)
			all := next.SFTPEdits()
			if len(all) != 4 {
				t.Errorf("%+v", all)
			}
			for name, id := range ids {
				want := map[bool]string{true: "mine, newer\n", false: "mine\n"}[name == "saved"]
				if got, err := os.ReadFile(filepath.Join(editsDir(), id, "text")); err != nil || string(got) != want {
					t.Errorf("%s: %q, %v", name, got, err)
				}
				i := slices.IndexFunc(all, func(e sftptab.Edit) bool { return e.ID == id })
				if i < 0 || all[i].State != sftptab.EditKept || all[i].Unreadable != "" || all[i].Cut != (name == "etc/into") {
					t.Errorf("%s: %+v", name, all)
				}
			}
			for name, want := range map[string]string{"saved": "one\n", "asks": "theirs\n", "typed": "one\n", "etc/into": ""} {
				if got, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(got) != want {
					t.Errorf("%s on the server: %q, %v", name, got, err)
				}
			}
		})
	}
}

// FILE-02, FILE-07: the page says which file of which folder of which tab, and that an app shall have it. Which app,
// and where the copy is, is Go's alone.
func TestSFTP_AppNeverFromThePage(t *testing.T) {
	str, num := reflect.TypeFor[string](), reflect.TypeFor[int]()
	for name, in := range map[string][]reflect.Type{"OpenSFTPFile": {str, num, num, str}, "StopSFTPEdit": {str}, "SaveSFTPEditAgain": {str}, "SFTPTextApp": {}} {
		m, ok := reflect.TypeFor[*App]().MethodByName(name)
		if !ok || m.Type.NumIn() != len(in)+1 {
			t.Fatalf("%s: %v", name, m.Type)
		}
		for i, want := range in {
			if m.Type.In(i+1) != want {
				t.Errorf("%s takes a %v", name, m.Type.In(i+1))
			}
		}
	}

	editor := inventedApp(t, t.TempDir(), "Some\u202e Editor\n", "com.example.editor", kinds("Editor", "public.plain-text"))
	opened := macDefault(t, editor)
	app, _ := sftpApp(t)
	app.emitEventFunc = func(string, any) {}
	tab, serverDir, _, _ := editing(t, app)
	if got := app.SFTPTextApp(); got != "Some Editor" {
		t.Errorf("%q", got)
	}
	file := filepath.Join(serverDir, "deploy.command")
	if err := os.WriteFile(file, []byte("echo ran\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	folder := app.OpenSFTPFolder(tab, "server", sftptab.Where{Typed: serverDir}).Folder
	item := folder.Items[slices.IndexFunc(folder.Items, func(i sftptab.Item) bool { return i.Name == "deploy.command" })].ID

	for _, how := range []string{"/Applications/Evil.app", "com.evil", "App", "app /tmp/x"} { // none of them is an app
		o := app.OpenSFTPFile(tab, folder.ID, item, how)
		if o.Edit == nil || o.Edit.App != "" || len(*opened) != 0 {
			t.Errorf("%q: %+v, opened %q", how, o, *opened)
		}
		app.CloseSFTPEdit(o.Edit.ID, false)
	}
	for _, wrong := range [][2]int{{folder.ID, 1 << 30}, {1 << 30, item}} {
		if o := app.OpenSFTPFile(tab, wrong[0], wrong[1], "app"); o.Problem.Code == "" || o.Edit != nil {
			t.Errorf("%v: %+v", wrong, o)
		}
	}
	navigationGuarded.Store(false)
	if o := app.OpenSFTPFile(tab, folder.ID, item, "app"); o.Problem.Code != "failed" || len(*opened) != 0 {
		t.Errorf("a window without its guard: %+v, opened %q", o, *opened)
	}
	navigationGuarded.Store(true)
	o := app.OpenSFTPFile(tab, folder.ID, item, "app")
	if o.Problem.Code != "" || o.Edit == nil || o.Edit.App != "Some Editor" || o.App != "Some Editor" {
		t.Fatalf("%+v", o)
	}
	copy := filepath.Join(editsDir(), o.Edit.ID, "copy", "deploy.command")
	if !slices.Equal(*opened, [][2]string{{editor, copy}}) {
		t.Errorf("opened %q", *opened)
	}
	if b, err := json.Marshal(o); err != nil || strings.Contains(string(b), editsDir()) || strings.Contains(string(b), ".app") {
		t.Errorf("the page gets %s, %v", b, err)
	}
	app.StopSFTPEdit("nope")
	app.SaveSFTPEditAgain("nope")

	// A save in the app, all the way.
	if err := os.WriteFile(copy, []byte("echo mine\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	testutil.WaitFor(t, 20*time.Second, func() bool { b, _ := os.ReadFile(file); return string(b) == "echo mine\n" }, "not uploaded")
	if info, err := os.Stat(file); err != nil || info.Mode() != 0o755 {
		t.Errorf("%v, %v", info, err)
	}
	macDefault(t, "")
	if got := app.SFTPTextApp(); got != "" {
		t.Errorf("%q", got)
	}
}

// A failure or a question of a file in a Mac app, while Portty isn't in front: a notification that names the file and
// nothing else, and that can only show Portty.
func TestEditNotice(t *testing.T) {
	const name = "a\u202e\nb.conf" // as Phase 30 shows it
	app, _ := sftpApp(t)
	var mu sync.Mutex
	var sent, events []string
	var front atomic.Bool
	shown := 0
	app.appActiveFunc = front.Load
	app.showWindowFunc = func() { mu.Lock(); defer mu.Unlock(); shown++ }
	app.emitEventFunc = func(name string, _ any) { mu.Lock(); defer mu.Unlock(); events = append(events, name) }
	app.sendNotificationFunc = func(id, title, body string) {
		mu.Lock()
		defer mu.Unlock()
		sent = append(sent, id+"|"+title+"|"+body)
	}
	tab, dir, _, _ := editing(t, app)
	file := filepath.Join(dir, name)
	if err := os.WriteFile(file, []byte("one\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	macDefault(t, inventedApp(t, t.TempDir(), "Macs", "com.example.macs", kinds("Editor", "public.text")))
	folder := app.OpenSFTPFolder(tab, "server", sftptab.Where{Typed: dir}).Folder
	o := app.OpenSFTPFile(tab, folder.ID, folder.Items[0].ID, "app")
	if o.Edit == nil {
		t.Fatalf("%+v", o)
	}
	id := o.Edit.ID
	saves := func(text, state string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(editsDir(), id, "copy", name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		size := int64(len(text)) // each is longer than the last
		editIs(t, app, id, "never "+state, func(e sftptab.Edit) bool { return e.Size == size && e.State == state })
	}
	hears := func(when, want string) {
		t.Helper()
		testutil.WaitFor(t, 10*time.Second, func() bool { mu.Lock(); defer mu.Unlock(); return len(sent) > 0 }, "%s: nothing was sent", when)
		time.Sleep(50 * time.Millisecond) // for one too many
		mu.Lock()
		defer mu.Unlock()
		if len(sent) != 1 || sent[0] != "portty.edit."+id+"|"+want {
			t.Errorf("%s: %q", when, sent)
		}
		for _, private := range []string{dir, "box", "permission", editsDir()} {
			if strings.Contains(strings.Join(sent, ""), private) {
				t.Errorf("%s: it says %q", when, private)
			}
		}
		sent = nil
	}
	nothing := func(when string) {
		t.Helper()
		time.Sleep(50 * time.Millisecond)
		mu.Lock()
		defer mu.Unlock()
		if len(sent) != 0 {
			t.Errorf("%s: %q", when, sent)
		}
	}
	shownName := o.Edit.Name
	if strings.ContainsAny(shownName, "\u202e\n") {
		t.Fatalf("%q", shownName)
	}
	failed := "“" + shownName + "” wasn't uploaded|Your edit is kept on this Mac. Open Portty to upload it again."
	saves("two, longer\n", sftptab.EditOpen)
	nothing("a success")
	if err := os.Chmod(file, 0o400); err != nil {
		t.Fatal(err)
	}
	saves("three, longer\n", sftptab.EditFailed)
	hears("a failure", failed)
	saves("four, longer still\n", sftptab.EditFailed)
	hears("the next one", failed)
	front.Store(true)
	saves("five, longer than that\n", sftptab.EditFailed)
	nothing("in front")
	front.Store(false)
	if err := os.Chmod(file, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("theirs\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	saves("six, the longest one of all\n", sftptab.EditWaiting)
	hears("a question", "“"+shownName+"” needs an answer|It isn't uploaded yet. Open Portty to answer.")

	mu.Lock()
	events = nil
	mu.Unlock()
	before := app.SFTPEdits()
	app.handleNotificationClick("portty.edit." + id)
	mu.Lock()
	if shown != 1 || len(events) != 0 {
		t.Errorf("shown %d times, events %q", shown, events)
	}
	mu.Unlock()
	if now := app.SFTPEdits(); !reflect.DeepEqual(now, before) {
		t.Errorf("before %+v, after %+v", before, now)
	}
	if b, err := os.ReadFile(file); err != nil || string(b) != "theirs\n" {
		t.Errorf("%q, %v", b, err)
	}
	app.AnswerSFTPEdit(id, before[0].Question.ID, "cancel")
	nothing("Cancel")
	app.noticeEdit(sftptab.Edit{ID: id, Name: shownName, State: sftptab.EditFailed, Missing: true})
	hears("a missing copy", "“"+shownName+"” isn't uploaded any more|Its copy was renamed, moved or deleted, so later saves stay on this Mac. Open the file in Portty again.")
}
