package sftptab

// Phase 31 (FILE-02, FILE-03, FILE-07): a text file of the server in an app of this Mac. The test plays the app: it
// is given two paths and writes into one of them. Nothing here asks macOS to start or open anything.

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/scottkw/portty/internal/testutil"
	"github.com/scottkw/portty/internal/updater"
)

var editor = MacApp{Path: "/Applications/Editor.app", Bundle: "com.example.editor", Name: "Editor"}

// appDesk is a tab with an app for texts.
type appDesk struct {
	*Tab
	*server
	clock chan time.Time

	mu     sync.Mutex
	files  []string                 // what the app was asked to open
	open   func(string) error       // how that goes; nil for well
	heard  []string                 // the states of all edits, in their order, without repeats
	emits  func(all []Edit)         // told every change
	inApp  func() (MacApp, Problem) // nil for editor
	folder Folder
}

func newAppDesk(t *testing.T, dir string) *appDesk {
	t.Helper()
	d := &appDesk{clock: make(chan time.Time)}
	d.Tab, d.server, d.folder = opener(t, dir)
	d.serve(t, d.tabs)
	return d
}

func (d *appDesk) serve(t *testing.T, tabs *Tabs) {
	tabs.looks = d.clock
	tabs.App = func() (MacApp, Problem) {
		if d.inApp != nil {
			return d.inApp()
		}
		return editor, Problem{}
	}
	tabs.OpenIn = func(app MacApp, file string) error {
		if app.Path != "/Applications/Editor.app" {
			t.Errorf("opened in %+v", app)
		}
		d.mu.Lock()
		d.files = append(d.files, file)
		open := d.open
		d.mu.Unlock()
		if open != nil {
			return open(file)
		}
		return nil
	}
	tabs.EmitEdits = func(all []Edit) {
		d.mu.Lock()
		defer d.mu.Unlock()
		for _, e := range all {
			if n := len(d.heard); n == 0 || d.heard[n-1] != e.State {
				d.heard = append(d.heard, e.State)
			}
		}
	}
}

// states are the ones since the last call.
func (d *appDesk) states() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	heard := d.heard
	d.heard = nil
	return heard
}

func (d *appDesk) asked() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.files)
}

func (d *appDesk) in(t *testing.T, name string) Opened {
	t.Helper()
	return d.Tab.Open(d.folder.ID, find(t, d.folder, name).ID, "app")
}

// opened opens a file in the app, and says where its copy is.
func (d *appDesk) opened(t *testing.T, name string) (e Edit, copy string) {
	t.Helper()
	o := d.in(t, name)
	if o.Problem.Code != "" || o.Edit == nil || o.Text != "" || o.Data != nil || o.App != "Editor" {
		t.Fatalf("%s: %+v", name, o)
	}
	all := d.asked()
	return *o.Edit, all[len(all)-1]
}

// look lets the watcher look n times.
func (d *appDesk) look(t *testing.T, n int) {
	t.Helper()
	for range n {
		select {
		case d.clock <- time.Now():
		case <-time.After(10 * time.Second):
			t.Fatal("nobody watches the copies")
		}
	}
}

// saved waits until what the app wrote is on the server.
func (d *appDesk) saved(t *testing.T, id string, after int64) (e Edit) {
	t.Helper()
	testutil.WaitFor(t, 10*time.Second, func() bool {
		e = editOf(t, d.tabs, id)
		return e.State == EditOpen && e.Saved > after
	}, "not uploaded")
	return e
}

func unmarked(t *testing.T, file string) {
	t.Helper()
	if _, err := unix.Getxattr(file, updater.QuarantineAttr, nil); !errors.Is(err, unix.ENOATTR) {
		t.Errorf("%s has a mark: %v", filepath.Base(file), err)
	}
}

func TestAppCopy_OpenAndSave(t *testing.T) {
	t.Parallel()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	must(t, err)
	target, run := filepath.Join(dir, "real", "site.conf"), filepath.Join(dir, "deploy.command")
	const old = "a\r\nb\nc\rcaf\xe9\r\n" // three kinds of lines, and no UTF-8
	write(t, target, old)
	must(t, os.Chmod(target, 0o640))
	must(t, os.Symlink("real/site.conf", filepath.Join(dir, "conf")))
	write(t, run, "#!/bin/sh\necho ran\n")
	must(t, os.Chmod(run, 0o755))

	d := newAppDesk(t, dir)
	d.open = func(file string) error {
		was := map[string]string{"site.conf": old, "deploy.command": "#!/bin/sh\necho ran\n"}[filepath.Base(file)]
		if got := content(t, file); got != was {
			t.Errorf("the app gets %q", got)
		}
		if info, err := os.Lstat(file); err != nil || info.Mode() != 0o600 {
			t.Errorf("%v, %v", info, err)
		}
		unmarked(t, file) // fact quarantine-open: with one, macOS refuses some files in every app
		in := filepath.Dir(file)
		if all := inside(t, in); len(all) != 1 {
			t.Errorf("beside it: %q", all)
		}
		if info, err := os.Lstat(in); err != nil || info.Mode().Perm() != 0o700 {
			t.Errorf("its folder: %v, %v", info, err)
		}
		return nil
	}
	e, copy := d.opened(t, "conf")
	if e.State != EditOpen || e.App != "Editor" || e.Tab != d.ID || e.Name != "conf" || e.Path != filepath.Join(dir, "conf") || e.Size != int64(len(old)) || e.Saved != 0 || e.Edited != 0 {
		t.Errorf("%+v", e)
	}
	if copy != filepath.Join(d.tabs.EditsDir, e.ID, "copy", "site.conf") {
		t.Errorf("the copy is %s", copy)
	}
	if got := d.states(); !slices.Equal(got, []string{"opening", "open"}) {
		t.Errorf("%q", got)
	}

	at := int64(0)
	for _, next := range []string{"a\r\nmine\nc\rcaf\xe9\r\n", "again\x00, whatever the app writes"} {
		before := time.Now().UnixMilli()
		write(t, copy, next)
		d.look(t, 2)
		e = d.saved(t, e.ID, at)
		if at = e.Saved; at < before || e.Edited < before || e.Size != int64(len(next)) || content(t, target) != next || content(t, copy) != next {
			t.Errorf("%+v, %q", e, content(t, target))
		}
		if got := d.states(); !slices.Equal(got, []string{"uploading", "open"}) {
			t.Errorf("%q", got)
		}
		time.Sleep(2 * time.Millisecond) // so that the next one is later
	}
	if info, err := os.Stat(target); err != nil || info.Mode() != 0o640 {
		t.Errorf("%v, %v", info, err)
	}
	if to, err := os.Readlink(filepath.Join(dir, "conf")); err != nil || to != "real/site.conf" {
		t.Errorf("the link: %q, %v", to, err)
	}
	if left := parts(t, dir); len(left) > 0 {
		t.Errorf("left on the server: %q", left)
	}

	e, copy = d.opened(t, "deploy.command")
	write(t, copy, "#!/bin/sh\necho mine\n")
	d.look(t, 2)
	d.saved(t, e.ID, 0)
	if info, err := os.Stat(run); err != nil || info.Mode() != 0o755 || content(t, run) != "#!/bin/sh\necho mine\n" {
		t.Errorf("%v, %v, %q", info, err, content(t, run))
	}
	if info, err := os.Stat(copy); err != nil || info.Mode() != 0o600 {
		t.Errorf("the copy: %v, %v", info, err)
	}
}

func TestAppCopy_Refusals(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	for name, text := range map[string]string{
		"cat.png": picture, "manual.pdf": "%PDF-1.4\nplain so far\n", "zero.txt": "plain\x00text", "late.txt": strings.Repeat("0123456789abcde\n", firstPart/16) + "\x00",
		"locked.conf": "one\n", "fine.conf": "one\n",
	} {
		write(t, filepath.Join(dir, name), text)
	}
	must(t, os.Chmod(filepath.Join(dir, "locked.conf"), 0o444))
	must(t, unix.Mkfifo(filepath.Join(dir, "pipe"), 0o600))
	write(t, filepath.Join(dir, "big.log"), "")
	must(t, os.Truncate(filepath.Join(dir, "big.log"), maxOpen+1))
	d := newAppDesk(t, dir)
	refused := func(name, code, reason string, copies int) Opened {
		t.Helper()
		o := d.in(t, name)
		if o.Problem.Code != code || o.Problem.Reason != reason || o.Edit != nil || o.Data != nil || o.Text != "" {
			t.Errorf("%s: %+v", name, o)
		}
		if all := d.tabs.Edits(); len(all) != 0 {
			t.Errorf("%s: %+v", name, all)
		}
		if left, _ := filepath.Glob(filepath.Join(d.tabs.EditsDir, "*", "*", "*")); len(left) != copies {
			t.Errorf("%s: %q", name, left)
		}
		return o
	}
	for name, code := range map[string]string{
		"cat.png": "not_text", "manual.pdf": "not_text", "zero.txt": "not_text", "late.txt": "not_text", "locked.conf": "read_only", "pipe": "not_a_file", "big.log": "too_large",
	} {
		if o := refused(name, code, "", 0); o.Problem.Name != name || code == "too_large" && o.Size != maxOpen+1 {
			t.Errorf("%s: %+v", name, o)
		}
	}

	d.hook(func(byte) verdict { t.Error("the server was asked although there is no app"); return pass })
	for _, code := range []string{"no_app", "app_gone"} {
		d.inApp = func() (MacApp, Problem) { return MacApp{Name: "Old Editor"}, Problem{Code: code} }
		if o := refused("fine.conf", code, "", 0); o.App != "Old Editor" {
			t.Errorf("%+v", o)
		}
	}
	d.inApp = nil
	d.hook(nil)
	if got := d.asked(); len(got) != 0 {
		t.Errorf("the app was asked for %q", got)
	}
	d.open = func(string) error { return errors.New("it is damaged") }
	if o := refused("fine.conf", "app_failed", "it is damaged", 1); o.App != "Editor" || o.Problem.Name != "fine.conf" {
		t.Errorf("%+v", o)
	}
	if got := d.asked(); len(got) != 1 || content(t, got[0]) != "one\n" { // the app may still have it
		t.Errorf("%q", got)
	}
	d.tabs.EditsDir = ""
	if o := d.in(t, "fine.conf"); o.Problem.Reason != errNoPlace.Error() {
		t.Errorf("%+v", o)
	}
}

// Whether this Mac takes a name is found out by trying.
func TestAppCopy_BadName(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("x", 300)
	tab, _ := memory(t, "caf\xe9.txt", long, "fine.txt")
	d := &appDesk{Tab: tab, clock: make(chan time.Time)}
	d.serve(t, tab.tabs)
	tab.tabs.EditsDir = filepath.Join(t.TempDir(), "edits")
	d.folder = goServer(t, tab, Where{Typed: "/"})
	for name, shown := range map[string]string{`caf\xE9.txt`: `caf\xE9.txt`, long: long} {
		if o := d.in(t, name); o.Problem != (Problem{Code: "bad_name", Name: shown}) || o.Edit != nil {
			t.Errorf("%.20s: %+v", name, o)
		}
	}
	if left := inside(t, tab.tabs.EditsDir); len(left) != 0 || len(d.asked()) != 0 || len(tab.tabs.Edits()) != 0 {
		t.Errorf("%q, %q", left, d.asked())
	}
	if e, copy := d.opened(t, "fine.txt"); e.State != EditOpen || content(t, copy) != "this is fine.txt" {
		t.Errorf("%+v", e)
	}
	o := tab.Open(d.folder.ID, find(t, d.folder, `caf\xE9.txt`).ID, "open") // the other editor's copy has a name of its own
	if o.Edit == nil || o.Problem.Code != "" {
		t.Errorf("%+v", o)
	}
}

func TestAppCopy_OnDiskFirst(t *testing.T) { // it sets replaceFile
	dir, err := filepath.EvalSymlinks(t.TempDir())
	must(t, err)
	write(t, filepath.Join(dir, "a.conf"), "one\n")
	d := newAppDesk(t, dir)
	full := false
	disk(t, func(path string, _ []byte) (bool, error) {
		if all := inside(t, filepath.Dir(path)); len(all) != 0 {
			t.Errorf("before its record there is %q", all)
		}
		if full {
			return false, unix.ENOSPC
		}
		return false, nil
	})
	d.open = func(file string) error {
		var r record
		must(t, json.Unmarshal([]byte(content(t, filepath.Join(filepath.Dir(filepath.Dir(file)), "edit.json"))), &r))
		one := hashOf([]byte("one\n"))
		if r.Baseline != one || r.Quiet != one || r.Sending != nil || r.App != "Editor" || string(r.Copy) != "a.conf" || r.Server != "me@one:22" || r.Conn != "id:c1" ||
			string(r.Path) != filepath.Join(dir, "a.conf") || string(r.Real) != string(r.Path) {
			t.Errorf("%+v", r)
		}
		return nil
	}
	full = true
	if o := d.in(t, "a.conf"); o.Problem != (Problem{Code: "failed", Reason: "the disk is full", Name: "a.conf"}) {
		t.Errorf("%+v", o)
	}
	if left := inside(t, d.tabs.EditsDir); len(left) != 0 || len(d.asked()) != 0 || len(d.tabs.Edits()) != 0 {
		t.Errorf("%q, %q", left, d.asked())
	}
	full = false
	if d.opened(t, "a.conf"); len(d.asked()) != 1 {
		t.Errorf("%q", d.asked())
	}
}

// fact app-saves: TextEdit shows a web page, and saves its own idea of it.
func TestAppCopy_TextEditHTML(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	for _, name := range []string{"page.html", "PAGE2.HTM", "notes.txt", "html", "page.html.bak", "page.css"} {
		write(t, filepath.Join(dir, name), "<p>hello</p>\n")
	}
	must(t, os.Symlink("page.html", filepath.Join(dir, "start")))
	must(t, os.Symlink("notes.txt", filepath.Join(dir, "notes.html"))) // the app gets notes.txt
	d := newAppDesk(t, dir)
	textEdit := editor
	textEdit.Bundle = "com.apple.TextEdit"
	d.inApp = func() (MacApp, Problem) { return textEdit, Problem{} }
	read := false
	for _, name := range []string{"page.html", "PAGE2.HTM", "start"} {
		d.hook(func(kind byte) verdict { read = read || kind == reqOpen; return pass })
		if o := d.in(t, name); o.Problem != (Problem{Code: "would_rewrite", Name: name}) || o.App != "Editor" || read {
			t.Errorf("%s: %+v, read %v", name, o, read)
		}
		d.hook(nil)
	}
	if len(d.asked()) != 0 || len(inside(t, filepath.Dir(d.tabs.EditsDir))) != 0 {
		t.Errorf("%q", d.asked())
	}
	for _, name := range []string{"notes.txt", "html", "page.html.bak", "page.css"} {
		d.opened(t, name)
	}
	d.inApp = nil
	for _, name := range []string{"page.html", "PAGE2.HTM"} {
		if _, copy := d.opened(t, name); filepath.Base(copy) != name {
			t.Errorf("%s: %s", name, copy)
		}
	}
}

// The row's X, another opening and a closing tab end the wait, whichever it is for.
func TestAppCopy_Cancel(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, filepath.Join(dir, "a.log"), strings.Repeat("a line\n", 20_000))
	write(t, filepath.Join(dir, "b.conf"), "b\n")
	for name, how := range map[string]func(d *appDesk, id string){
		"its X":            func(d *appDesk, id string) { d.tabs.StopEdit(id) },
		"another opening":  func(d *appDesk, _ string) { d.beginOpening(d.ctx) },
		"the tab's close":  func(d *appDesk, _ string) { d.tabs.Close(d.ID) },
		"closing them all": func(d *appDesk, _ string) { d.tabs.CloseAll() },
	} {
		for _, loading := range []bool{true, false} {
			t.Run(name, func(t *testing.T) {
				d := newAppDesk(t, dir)
				var row Edit
				starting, answer := make(chan struct{}, 1), make(chan error)
				d.open = func(string) error { starting <- struct{}{}; return <-answer }
				defer close(answer)
				if loading {
					d.hold(reqRead, "\x00\x00\x00\x00\x00\x01\x00\x00\x00\x00\x80\x00") // the piece from 64 KB on
				}
				got := make(chan Opened, 1)
				go func() { got <- d.in(t, "a.log") }()
				if loading {
					d.waiting(t, 1)
				} else {
					<-starting
				}
				all := d.tabs.Edits()
				if len(all) != 1 {
					t.Fatalf("%+v", all)
				}
				if row = all[0]; row.State != EditOpening || row.App != "Editor" || row.Name != "a.log" || row.Size != 140_000 || (row.Got == row.Size) == loading {
					t.Errorf("%+v", row)
				}
				if s := d.State().Opening; s != nil {
					t.Errorf("the pane shows it too: %+v", s)
				}
				if name == "another opening" && !loading { // that has nothing to do with it any more
					how(d, "")
					answer <- nil
					if o := <-got; o.Problem.Code != "" || editOf(t, d.tabs, row.ID).State != EditOpen {
						t.Errorf("%+v", o)
					}
					return
				}
				began := time.Now()
				how(d, row.ID)
				if o := <-got; o.Problem.Code != "cancelled" || o.Edit != nil {
					t.Errorf("%+v", o)
				}
				if took := time.Since(began); took > EndWithin+time.Second {
					t.Errorf("took %v", took)
				}
				if all := d.tabs.Edits(); len(all) != 0 {
					t.Errorf("%+v", all)
				}
				copies, _ := filepath.Glob(filepath.Join(d.tabs.EditsDir, "*", "copy", "a.log"))
				if loading && len(inside(t, filepath.Dir(d.tabs.EditsDir))) != 0 || !loading && len(copies) != 1 { // the app was asked
					t.Errorf("loading %v: %q", loading, copies)
				}
			})
		}
	}
}

// An app can have its copy open for as long as it likes, so only Discard removes one.
func TestAppCopy_Stays(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	for _, name := range []string{"same.conf", "changed.conf", "sent.conf"} {
		write(t, filepath.Join(dir, name), "one\n")
	}
	d := newAppDesk(t, dir)
	edits, copies := map[string]Edit{}, map[string]string{}
	for _, name := range []string{"same.conf", "changed.conf", "sent.conf"} {
		edits[name], copies[name] = d.opened(t, name)
	}
	// The page can neither write to one nor close it.
	id := edits["same.conf"].ID
	if p, q := d.tabs.DraftEdit(id, "page\n"), d.tabs.SaveEdit(id, "page\n"); p.Code == "" || q.Code == "" {
		t.Errorf("%+v, %+v", p, q)
	}
	d.tabs.CloseEdit(id, false)
	if p := d.tabs.DiscardEdit(id); p.Reason != errInUse.Error() || editOf(t, d.tabs, id).State != EditOpen {
		t.Errorf("%+v", p)
	}
	write(t, copies["sent.conf"], "two\n")
	d.look(t, 2)
	d.saved(t, edits["sent.conf"].ID, 0)
	d.tabs.Close(d.ID)
	if all := d.tabs.Edits(); len(all) != 0 {
		t.Errorf("after closing: %+v", all)
	}
	write(t, copies["changed.conf"], "mine\n") // nobody looks any more

	tab, _ := restart(t, d.tabs.EditsDir)
	all := tab.tabs.Edits()
	if len(all) != 1 || all[0].ID != edits["changed.conf"].ID || all[0].State != EditKept || all[0].App != "Editor" || all[0].Tab != "" || all[0].Unreadable != "" || all[0].Size != 5 {
		t.Fatalf("after a new start: %+v", all)
	}
	kept, to := all[0].ID, t.TempDir()
	if c := tab.tabs.SaveEditCopy(kept, filepath.Join(to, "mine.conf")); c.Problem.Code != "" || content(t, filepath.Join(to, "mine.conf")) != "mine\n" {
		t.Errorf("%+v", c)
	}
	if o := tab.OpenKept(kept); o.Edit != nil || o.Problem.Code == "" { // it never moves to Portty's editor
		t.Errorf("%+v", o)
	}
	if conn := tab.tabs.UploadEdit(kept); conn != "id:c1" {
		t.Errorf("%q", conn)
	}
	testutil.WaitFor(t, 10*time.Second, func() bool { return !listed(tab.tabs, kept) }, "still a row")
	if got := content(t, filepath.Join(dir, "changed.conf")); got != "mine\n" {
		t.Errorf("%q", got)
	}
	for name, want := range map[string]string{"same.conf": "one\n", "changed.conf": "mine\n", "sent.conf": "two\n"} {
		if got := content(t, copies[name]); got != want {
			t.Errorf("%s: %q", name, got)
		}
	}

	write(t, copies["same.conf"], "mine too\n")
	again, _ := restart(t, d.tabs.EditsDir)
	if all := again.tabs.Edits(); len(all) != 1 || all[0].ID != id {
		t.Fatalf("%+v", all)
	}
	if p := again.tabs.DiscardEdit(id); p.Code != "" || snap(t, filepath.Join(d.tabs.EditsDir, id)) != "nothing" {
		t.Errorf("%+v", p)
	}
}

// At start a link in the copy's place isn't followed, and neither is one in its folder's.
func TestAppCopy_NoLink(t *testing.T) {
	t.Parallel()
	dir, secret := t.TempDir(), filepath.Join(t.TempDir(), "a.conf")
	write(t, filepath.Join(dir, "a.conf"), "one\n")
	write(t, filepath.Join(dir, "b.conf"), "one\n")
	write(t, secret, "secret\n")
	d := newAppDesk(t, dir)
	_, a := d.opened(t, "a.conf")
	b, bCopy := d.opened(t, "b.conf")
	must(t, os.Remove(a))
	must(t, os.Symlink(secret, a))
	d.look(t, 5) // the last look is over once the next one begins
	if got := content(t, filepath.Join(dir, "a.conf")); got != "one\n" {
		t.Errorf("%q", got)
	}
	write(t, bCopy, "two\n") // the others are still watched
	d.look(t, 2)
	d.saved(t, b.ID, 0)
	d.tabs.Close(d.ID)
	must(t, os.Remove(a))
	must(t, os.Remove(filepath.Dir(a)))
	must(t, os.Symlink(filepath.Dir(secret), filepath.Dir(a)))
	tab, _ := restart(t, d.tabs.EditsDir)
	if all := tab.tabs.Edits(); len(all) != 1 || all[0].Unreadable == "" || tab.tabs.UploadEdit(all[0].ID) != "" {
		t.Errorf("%+v", all)
	}
}

// One editor at a time. Task 3 goes on from here.
func TestAppCopy_NotBoth(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	for _, name := range []string{"here.conf", "kept.conf", "there.conf", "README.md"} {
		write(t, filepath.Join(dir, name), "one\n")
	}
	d := newAppDesk(t, dir)
	here, kept := openText(t, d.Tab, d.folder, "here.conf").Edit.ID, openText(t, d.Tab, d.folder, "kept.conf").Edit.ID
	if p := d.tabs.DraftEdit(kept, "mine\n"); p.Code != "" {
		t.Fatalf("%+v", p)
	}
	d.tabs.CloseEdit(kept, true)
	there, _ := d.opened(t, "there.conf")
	page, _ := d.opened(t, "README.md")
	was := tree(t, d.tabs.EditsDir)
	for _, c := range []struct{ name, how, code, other string }{
		{"here.conf", "app", "open_here", here},
		{"kept.conf", "app", "edit_here", kept},
		{"there.conf", "app", "open_there", there.ID},
		{"there.conf", "open", "open_there", there.ID},
		{"README.md", "edit", "open_there", page.ID},
	} {
		o := d.Tab.Open(d.folder.ID, find(t, d.folder, c.name).ID, c.how)
		if o.Problem != (Problem{Code: c.code, Name: c.name}) || o.Other == nil || o.Other.ID != c.other || o.Edit != nil || o.Text != "" {
			t.Errorf("%+v: %+v", c, o)
		}
	}
	if o := d.Tab.Open(d.folder.ID, find(t, d.folder, "README.md").ID, "open"); o.Kind != "markdown" { // a preview is no editor
		t.Errorf("%+v", o)
	}
	if now := tree(t, d.tabs.EditsDir); !slices.Equal(now, was) || len(d.asked()) != 2 {
		t.Errorf("before %q, after %q", was, now)
	}
}
