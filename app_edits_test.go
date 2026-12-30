package main

import (
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/scottkw/portty/internal/sftptab"
	"github.com/scottkw/portty/internal/sshconn"
	"github.com/scottkw/portty/internal/testutil"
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
		if a := app.AnswerSFTPEdit(id, 0, "server"); a != (sftptab.EditAnswer{}) {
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
	if o := next.OpenKeptSFTPEdit("sftp-1", ids[1]); o.Edit == nil || o.Edit.Tab != "sftp-1" || o.Text != "mine\n" {
		t.Errorf("%+v", o)
	}
	next.CloseSFTPEdit(ids[1], true)
	if o := next.OpenKeptSFTPEdit("nope", ids[1]); o.Problem.Code != "cancelled" {
		t.Errorf("%+v", o)
	}

	if reason := next.DeleteConnection(box); reason != "" {
		t.Fatal(reason)
	}
	if e := next.SFTPEdits()[0]; e.ID != ids[1] || !e.Gone || next.UploadSFTPEdit(e.ID) != "" {
		t.Errorf("%+v", e)
	}
	if p := next.DiscardSFTPEdit(ids[1]); p != (sftptab.Problem{}) || len(next.SFTPEdits()) != 0 {
		t.Errorf("%+v", p)
	}
	if left, err := os.ReadDir(edits); err != nil || len(left) != 0 {
		t.Errorf("%v, %v", left, err)
	}
	if b, err := json.Marshal(sftptab.EditCopy{Name: "x"}); err != nil || string(b) != `{"name":"x","problem":{"code":"","reason":"","name":""}}` {
		t.Errorf("%s, %v", b, err)
	}
}
