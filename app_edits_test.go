package main

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/scottkw/portty/internal/sftptab"
	"github.com/scottkw/portty/internal/sshconn"
	"github.com/scottkw/portty/internal/testutil"
)

func TestSFTP_EditEndToEnd(t *testing.T) {
	if dir := editsDir(); dir != "" {
		t.Fatalf("a test that set no edits folder has %s", dir)
	}
	edits := filepath.Join(t.TempDir(), "edits")
	old := editsDir
	editsDir = func() string { return edits }
	t.Cleanup(func() { editsDir = old })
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

	app.CloseSFTPEdit(o.Edit.ID, true)
	if left, err := os.ReadDir(edits); err != nil || len(left) != 0 || len(app.SFTPEdits()) != 0 {
		t.Errorf("closed: %v, %v", left, err)
	}
}
