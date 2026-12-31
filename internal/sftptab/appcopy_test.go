package sftptab

// Phase 31 (FILE-02, FILE-03, FILE-07): a text file of the server in an app of this Mac. The test plays the app: it
// is given two paths and writes into one of them. Nothing here asks macOS to start or open anything.

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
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
	clock, idle chan bool // the watcher waits for the one, and says so with the other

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
	d := &appDesk{}
	d.Tab, d.server, d.folder = opener(t, dir)
	d.serve(t, d.tabs)
	return d
}

func (d *appDesk) serve(t *testing.T, tabs *Tabs) {
	d.clock, d.idle = make(chan bool), make(chan bool, 1)
	tabs.pause = func() { d.idle <- true; <-d.clock }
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

// look lets the watcher look n times, and returns when it has.
func (d *appDesk) look(t *testing.T, n int) {
	t.Helper()
	waits := func() {
		select {
		case <-d.idle:
		case <-time.After(10 * time.Second):
			t.Fatal("nobody watches the copies")
		}
	}
	for range n {
		waits()
		d.clock <- true
	}
	waits()
	d.idle <- true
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
	d := &appDesk{Tab: tab}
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
	o := tab.Open(d.folder.ID, find(t, d.folder, long).ID, "open") // the other editor's copy has a name of its own
	if o.Edit == nil || o.Problem.Code != "" {
		t.Errorf("%+v", o)
	}
}

func TestAppCopy_OnDiskFirst(t *testing.T) { // it sets replaceFile and syncCopy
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

	// Flushed before the app gets it: after a power cut an empty copy would count as the user's edit.
	flushed := ""
	syncCopy = func(f *os.File) error { flushed = content(t, f.Name()); return unix.EIO }
	t.Cleanup(func() { syncCopy = (*os.File).Sync })
	if o := d.in(t, "a.conf"); o.Problem.Code != "failed" || flushed != "one\n" || len(d.asked()) != 0 || len(inside(t, d.tabs.EditsDir)) != 0 {
		t.Errorf("%+v, flushed %q, asked %q", o, flushed, d.asked())
	}
	syncCopy = (*os.File).Sync
	if d.opened(t, "a.conf"); len(d.asked()) != 1 {
		t.Errorf("%q", d.asked())
	}
}

// fact app-saves: TextEdit shows a web page, and saves its own idea of it.
func TestAppCopy_TextEditHTML(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	for _, name := range []string{"page.html", "PAGE2.HTM", "page.shtml", "page.shtm", "page.xhtml", "page.xhtm", "page.xht",
		"page.webarchive", "notes.txt", "html", "page.html.bak", "page.css"} {
		write(t, filepath.Join(dir, name), "<p>hello</p>\n")
	}
	must(t, os.Symlink("page.html", filepath.Join(dir, "start")))
	must(t, os.Symlink("notes.txt", filepath.Join(dir, "notes.html"))) // the app gets notes.txt
	d := newAppDesk(t, dir)
	textEdit := editor
	textEdit.Bundle = "com.apple.TextEdit"
	d.inApp = func() (MacApp, Problem) { return textEdit, Problem{} }
	read := false
	for _, name := range []string{"page.html", "PAGE2.HTM", "page.shtml", "page.shtm", "page.xhtml", "page.xhtm", "page.xht",
		"page.webarchive", "start"} {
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
	if p := d.tabs.DiscardEdit(id).Problem; p.Reason != errInUse.Error() || editOf(t, d.tabs, id).State != EditOpen {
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
	if p := again.tabs.DiscardEdit(id).Problem; p.Code != "" || snap(t, filepath.Join(d.tabs.EditsDir, id)) != "nothing" {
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
	d.look(t, 5)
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

// One editor has a file at a time, and nothing of the one goes to the other.
func TestAppCopy_OneEditor(t *testing.T) {
	t.Parallel()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	must(t, err)
	names := []string{"clean", "typed", "failed", "waiting", "uploading", "kept", "open", "saved", "app failed", "app waiting", "app uploading", "app kept", "opening", "README.md"}
	for _, name := range names {
		write(t, filepath.Join(dir, name), "one\n")
	}
	d := newAppDesk(t, dir)
	how := func(tab *Tab, f Folder, name, how string) Opened { return tab.Open(f.ID, find(t, f, name).ID, how) }
	ids, copies := map[string]string{}, map[string]string{}
	for _, name := range names[:6] {
		ids[name] = openText(t, d.Tab, d.folder, name).Edit.ID
	}
	d.tabs.DraftEdit(ids["typed"], "mine\n")
	must(t, os.Chmod(filepath.Join(dir, "failed"), 0o400))
	save(t, d.tabs, ids["failed"], "mine\n")
	d.tabs.DraftEdit(ids["kept"], "mine\n")
	d.tabs.CloseEdit(ids["kept"], true)

	// Without changes Portty's closes, and the app opens the server's version.
	o := d.in(t, "clean")
	if o.Problem.Code != "" || o.Edit == nil || o.Edit.App != "Editor" || o.Closed != ids["clean"] || listed(d.tabs, ids["clean"]) {
		t.Fatalf("%+v", o)
	}
	if _, err := os.Lstat(filepath.Join(d.tabs.EditsDir, ids["clean"])); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("%v", err)
	}
	if p := d.tabs.DraftEdit(ids["clean"], "late\n"); p.Code == "" { // so the page knows that nobody has this text
		t.Error("the closed one took a text")
	}
	ids["clean"] = o.Edit.ID
	if o = how(d.Tab, d.folder, "clean", "open"); o.Problem.Code != "open_there" || o.Other.ID != ids["clean"] || o.Other.State != EditOpen || o.Edit != nil {
		t.Errorf("%+v", o)
	}

	for _, name := range names[6:12] {
		var e Edit
		e, copies[name] = d.opened(t, name)
		ids[name] = e.ID
	}
	write(t, copies["saved"], "two\n")
	d.look(t, 2)
	d.saved(t, ids["saved"], 0)
	must(t, os.Chmod(filepath.Join(dir, "app failed"), 0o400))
	write(t, copies["app failed"], "mine\n")
	for _, name := range []string{"waiting", "app waiting"} {
		write(t, filepath.Join(dir, name), "theirs\n")
	}
	write(t, copies["app waiting"], "mine\n")
	d.look(t, 2)
	ofKind(t, idle(t, d.tabs, ids["app waiting"]), "changed")
	idle(t, d.tabs, ids["app failed"])
	ofKind(t, save(t, d.tabs, ids["waiting"], "mine\n"), "changed")
	write(t, copies["app kept"], "mine\n")
	d.tabs.StopEdit(ids["app kept"])
	if e := editOf(t, d.tabs, ids["app kept"]); e.State != EditKept {
		t.Fatalf("%+v", e)
	}
	d.hold(reqWrite, "")
	d.tabs.SaveEdit(ids["uploading"], "mine\n")
	write(t, copies["app uploading"], "mine\n")
	d.look(t, 2)
	d.waiting(t, 2)
	starting, answer := make(chan string, 1), make(chan error)
	d.mu.Lock()
	d.open = func(file string) error { starting <- file; return <-answer }
	d.mu.Unlock()
	opened := make(chan Opened, 1)
	go func() { opened <- d.in(t, "opening") }()
	<-starting
	for _, e := range d.tabs.Edits() {
		if e.State == EditOpening {
			ids["opening"] = e.ID
		}
	}

	// Another connection to the same server finds the same edits.
	other, _ := signIn(t, d.tabs, "id:c2", "me@one:22", nil)
	folder := goServer(t, other, Where{Typed: dir})
	was, asked := tree(t, d.tabs.EditsDir), len(d.asked())
	for _, c := range []struct{ name, how, code, state string }{
		{"typed", "app", "open_here", EditEdited},
		{"failed", "app", "open_here", EditFailed},
		{"waiting", "app", "open_here", EditWaiting},
		{"uploading", "app", "open_here", EditUploading},
		{"kept", "app", "edit_here", EditKept},
		{"open", "open", "open_there", EditOpen},
		{"saved", "open", "open_there", EditOpen},
		{"app failed", "open", "open_there", EditFailed},
		{"app waiting", "open", "open_there", EditWaiting},
		{"app uploading", "open", "open_there", EditUploading},
		{"app kept", "open", "open_there", EditKept},
		{"opening", "open", "open_there", EditOpening},
		{"opening", "app", "open_there", EditOpening},
	} {
		for at, o := range []Opened{how(d.Tab, d.folder, c.name, c.how), how(other, folder, c.name, c.how)} {
			if o.Problem != (Problem{Code: c.code, Name: c.name}) || o.Other == nil || o.Other.ID != ids[c.name] || o.Other.State != c.state || o.Edit != nil || o.Text != "" || o.Closed != "" {
				t.Errorf("%d, %+v: %+v, %+v", at, c, o, o.Other)
			}
		}
	}
	for at, o := range []Opened{how(d.Tab, d.folder, "app kept", "app"), how(other, folder, "app kept", "app")} { // it asks
		if len(o.Kept) != 1 || o.Kept[0].ID != ids["app kept"] || o.Problem.Code != "" || o.Edit != nil || o.Other != nil || o.App != "Editor" {
			t.Errorf("%d: %+v", at, o)
		}
	}
	if now := tree(t, d.tabs.EditsDir); !slices.Equal(now, was) || len(d.asked()) != asked {
		t.Errorf("before %q, after %q", was, now)
	}
	answer <- nil
	if o := <-opened; o.Edit == nil {
		t.Errorf("%+v", o)
	}
	d.mu.Lock()
	d.open = nil
	d.mu.Unlock()
	d.hold(0xFF, "")
	d.release(t, "")

	d.opened(t, "README.md")
	if o := how(d.Tab, d.folder, "README.md", "open"); o.Kind != "markdown" { // a preview is no editor
		t.Errorf("%+v", o)
	}
	if o := how(d.Tab, d.folder, "README.md", "edit"); o.Problem.Code != "open_there" {
		t.Errorf("%+v", o)
	}

	// Its connection is gone, and its edits are still found.
	d.tabs.Close(d.ID)
	if o := how(other, folder, "app failed", "open"); o.Problem.Code != "open_there" || o.Other.ID != ids["app failed"] || o.Other.State != EditKept || o.Other.Conn != "id:c1" {
		t.Errorf("%+v", o)
	}
	if o := how(other, folder, "typed", "app"); o.Problem.Code != "edit_here" || o.Other.ID != ids["typed"] {
		t.Errorf("%+v", o)
	}
}

// What is typed while the file is on its way to the app stays where it is.
func TestAppCopy_TypedMeanwhile(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, filepath.Join(dir, "a.conf"), "one\n")
	d := newAppDesk(t, dir)
	id := openText(t, d.Tab, d.folder, "a.conf").Edit.ID
	d.hold(reqOpen, "a.conf")
	got := make(chan Opened, 1)
	go func() { got <- d.in(t, "a.conf") }()
	d.waiting(t, 1)
	if p := d.tabs.DraftEdit(id, "mine\n"); p.Code != "" {
		t.Errorf("%+v", p)
	}
	d.hold(0xFF, "")
	d.release(t, "a.conf")
	if o := <-got; o.Problem.Code != "open_here" || o.Other.ID != id || o.Closed != "" || len(d.asked()) != 0 {
		t.Errorf("%+v", o)
	}
	if _, text := onDisk(t, d.tabs, id); text != "mine\n" || len(inside(t, d.tabs.EditsDir)) != 1 || len(d.tabs.Edits()) != 1 {
		t.Errorf("%q, %q", text, inside(t, d.tabs.EditsDir))
	}
}

func TestAppCopy_Twice(t *testing.T) {
	t.Parallel()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	must(t, err)
	write(t, filepath.Join(dir, "a.conf"), "one\n")
	must(t, os.Symlink("a.conf", filepath.Join(dir, "link")))
	d := newAppDesk(t, dir)
	e, copy := d.opened(t, "a.conf")
	other, _ := signIn(t, d.tabs, "id:c2", "me@one:22", nil)
	folder := goServer(t, other, Where{Typed: dir})
	d.inApp = func() (MacApp, Problem) { return MacApp{Path: "/Applications/Other.app", Name: "Other"}, Problem{} } // chosen since
	same := func(when string, tab *Tab, f Folder, name string) {
		t.Helper()
		was, asked := tree(t, d.tabs.EditsDir), len(d.asked())
		o := tab.Open(f.ID, find(t, f, name).ID, "app")
		if o.Problem.Code != "" || o.Edit == nil || o.Edit.ID != e.ID || o.App != "Editor" || o.Closed != "" {
			t.Errorf("%s: %+v", when, o)
		}
		if all := d.asked(); len(all) != asked+1 || all[asked] != copy || !slices.Equal(tree(t, d.tabs.EditsDir), was) || len(d.tabs.Edits()) != 1 {
			t.Errorf("%s: %q", when, all)
		}
	}
	d.hook(func(kind byte) verdict { t.Errorf("the server was asked for %d", kind); return pass })
	same("open", d.Tab, d.folder, "a.conf")
	write(t, copy, "mine\n") // the app has it, whatever became of it
	same("with a save on its way", d.Tab, d.folder, "a.conf")
	d.hook(func(kind byte) verdict {
		if kind == reqOpen {
			t.Error("the server was asked for a file")
		}
		return pass
	})
	same("by a link", d.Tab, d.folder, "link")
	same("in another tab", other, folder, "a.conf")
	d.hook(nil)
	d.look(t, 2)
	d.saved(t, e.ID, 0)

	d.open = func(string) error { return errors.New("it is damaged") }
	if o := d.in(t, "a.conf"); o.Problem != (Problem{Code: "app_failed", Reason: "it is damaged", Name: "a.conf"}) || o.App != "Editor" || editOf(t, d.tabs, e.ID).State != EditOpen {
		t.Errorf("%+v", o)
	}
}

func TestAppCopy_Stop(t *testing.T) {
	t.Parallel()
	w := watching(t, "one\n")
	next, nextCopy := w.opened(t, "a.conf") // the same one again
	if next.ID != w.id || nextCopy != w.copy {
		t.Fatalf("%+v", next)
	}
	w.tabs.StopEdit(w.id)
	if all := w.tabs.Edits(); len(all) != 0 || content(t, w.copy) != "one\n" {
		t.Errorf("%+v", all)
	}
	w.tabs.StopEdit(w.id) // twice does no harm

	// It is opened anew, in a copy of its own.
	e, copy := w.opened(t, "a.conf")
	write(t, w.copy, "later\n")
	if copy == w.copy || content(t, copy) != "one\n" || content(t, w.copy) != "later\n" {
		t.Errorf("%s: %q, %q", copy, content(t, copy), content(t, w.copy))
	}
	old := w.copy
	w.id, w.copy = e.ID, copy
	w.states()
	w.look(t, 3)
	w.quiet(t, "after it was stopped")
	if got := content(t, w.target); got != "one\n" {
		t.Errorf("%q", got)
	}

	// An upload goes on to its end, and nothing that is saved later is uploaded.
	w.hold(reqWrite, "")
	write(t, w.copy, "two\n")
	w.look(t, 2)
	w.waiting(t, 1)
	w.tabs.StopEdit(w.id)
	if e := editOf(t, w.tabs, w.id); e.State != EditUploading || e.Tab != "" {
		t.Errorf("%+v", e)
	}
	w.hold(0xFF, "")
	w.release(t, "two")
	testutil.WaitFor(t, 10*time.Second, func() bool { return !listed(w.tabs, w.id) }, "still a row")
	if got := content(t, w.target); got != "two\n" || content(t, w.copy) != "two\n" || content(t, old) != "later\n" {
		t.Errorf("%q", got)
	}

	write(t, old, "one\n") // and back again: no edit, so nothing is asked

	// What was saved right before it is an edit.
	e, copy = w.opened(t, "a.conf")
	write(t, copy, "just now\n")
	w.tabs.StopEdit(e.ID)
	if e := editOf(t, w.tabs, e.ID); e.State != EditKept || e.Tab != "" || content(t, w.target) != "two\n" {
		t.Errorf("%+v", e)
	}
}

func TestAppCopy_Discard(t *testing.T) {
	t.Parallel()
	w := watching(t, "one\n")
	gone := func(id string) bool {
		_, err := os.Lstat(filepath.Join(w.tabs.EditsDir, id))
		return errors.Is(err, fs.ErrNotExist) && !listed(w.tabs, id)
	}
	stays := func(when, want string) {
		t.Helper()
		if p := w.tabs.DiscardEdit(w.id).Problem; p.Code != "failed" || p.Reason != want || gone(w.id) {
			t.Errorf("%s: %+v", when, p)
		}
	}
	stays("open", errInUse.Error())
	w.hold(reqWrite, "")
	write(t, w.copy, "two\n")
	w.look(t, 2)
	w.waiting(t, 1)
	stays("uploading", errInUse.Error())
	w.hold(0xFF, "")
	w.release(t, "two")
	w.saved(t, w.id, 0)
	write(t, w.target, "theirs\n")
	write(t, w.copy, "three\n")
	w.look(t, 2)
	q := ofKind(t, idle(t, w.tabs, w.id), "changed")
	stays("a question", errInUse.Error())
	w.tabs.AnswerEdit(w.id, q.ID, "cancel")

	// The question was about what the row said. A later save is another edit.
	write(t, w.copy, "four\n")
	stays("saved just now", "the app has saved it again")
	w.look(t, 2)
	q = ofKind(t, idle(t, w.tabs, w.id), "changed")
	w.tabs.AnswerEdit(w.id, q.ID, "cancel")
	if p := w.tabs.DiscardEdit(w.id).Problem; p.Code != "" || !gone(w.id) || content(t, w.target) != "theirs\n" {
		t.Errorf("%+v, %q", p, content(t, w.target))
	}
	if p := w.tabs.DiscardEdit(w.id).Problem; p.Code != "" {
		t.Errorf("twice: %+v", p)
	}

	// So does one whose copy is no file any more.
	e, copy := w.opened(t, "a.conf")
	must(t, os.Remove(copy))
	must(t, os.Symlink(w.target, copy))
	w.look(t, 3)
	if p := w.tabs.DiscardEdit(e.ID).Problem; p.Code != "" || !gone(e.ID) || content(t, w.target) != "theirs\n" {
		t.Errorf("%+v", p)
	}

	// An uploaded one goes out of the list alone.
	e, copy = w.opened(t, "a.conf")
	write(t, copy, "mine\n")
	w.tabs.StopEdit(e.ID)
	if conn := w.tabs.UploadEdit(e.ID); conn != "id:c1" {
		t.Errorf("%q", conn)
	}
	testutil.WaitFor(t, 10*time.Second, func() bool { return !listed(w.tabs, e.ID) }, "still a row")
	if content(t, w.target) != "mine\n" || content(t, copy) != "mine\n" {
		t.Errorf("%q, %q", content(t, w.target), content(t, copy))
	}
}

// Two servers have the same file under the same path, and the connection was changed to lead to the second.
func TestAppCopy_OtherServer(t *testing.T) {
	t.Parallel()
	w := watching(t, "one\n")
	w.lose()
	write(t, w.copy, "mine\n")
	w.look(t, 2)
	w.failed(t, "the connection was lost")
	w.server = startServer(t)
	w.server.remote.identity = "me@two:22"
	w.hook(func(kind byte) verdict { t.Errorf("the second server was asked for %d", kind); return pass })
	w.up(w.server.remote, nil)
	const other = "this connection leads to another server now"
	w.failed(t, other)
	for _, text := range []string{"mine too\n", "and more\n"} {
		write(t, w.copy, text)
		w.look(t, 2)
		w.failed(t, other)
	}
	w.tabs.SaveEditAgain(w.id)
	w.failed(t, other)
	w.hook(nil)
	if got := content(t, w.target); got != "one\n" {
		t.Errorf("%q", got)
	}

	w.folder = goServer(t, w.Tab, Where{Typed: filepath.Dir(w.target)})
	e, copy := w.opened(t, "a.conf")
	if e.ID == w.id || copy == w.copy || content(t, copy) != "one\n" || content(t, w.copy) != "and more\n" || len(w.tabs.Edits()) != 2 {
		t.Errorf("%+v, %s", e, copy)
	}

	w.kill()
	w.over(false, errLost)
	w.again(t) // it leads back
	w.tabs.SaveEditAgain(w.id)
	w.saved(t, w.id, 0)
	if got := content(t, w.target); got != "and more\n" {
		t.Errorf("%q", got)
	}
}

func TestAppCopy_SaveAgain(t *testing.T) {
	t.Parallel()
	w := watching(t, "one\n")
	w.tabs.SaveEditAgain(w.id)
	w.quiet(t, "nothing failed")
	must(t, os.Chmod(w.target, 0o400))
	write(t, w.copy, "two\n")
	w.look(t, 2)
	w.failed(t, "you don't have permission")
	w.tabs.SaveEditAgain(w.id)
	w.failed(t, "you don't have permission")
	must(t, os.Chmod(w.target, 0o600))
	w.states()
	w.tabs.SaveEditAgain(w.id)
	w.arrived(t, "two\n")
	w.tabs.SaveEditAgain("nope")
}

// Every way an app can save (31-RESULTS.md, fact app-saves), each twice.

// watched is a file of the server that is open in the app.
type watched struct {
	*appDesk
	id, copy, target string
	last             int64        // when the server got it last
	writes           atomic.Int32 // of the server; a small upload is one
}

func watching(t *testing.T, text string) *watched {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	must(t, err)
	w := &watched{target: filepath.Join(dir, "a.conf")}
	write(t, w.target, text)
	w.appDesk = newAppDesk(t, dir)
	var e Edit
	e, w.copy = w.opened(t, "a.conf")
	w.id = e.ID
	w.counts()
	w.states()
	return w
}

func (w *watched) counts() {
	w.hook(func(kind byte) verdict {
		if kind == reqWrite {
			w.writes.Add(1)
		}
		return pass
	})
}

// arrived waits until the server has text, which took one upload and no more.
func (w *watched) arrived(t *testing.T, text string) {
	t.Helper()
	e := w.saved(t, w.id, w.last)
	w.last = e.Saved
	if got := content(t, w.target); got != text || e.Size != int64(len(text)) {
		t.Errorf("the server has %q, want %q: %+v", got, text, e)
	}
	if got, n := w.states(), w.writes.Swap(0); !slices.Equal(got, []string{"uploading", "open"}) || n > 1 || n == 0 && text != "" {
		t.Errorf("%q, %d uploads", got, n)
	}
	time.Sleep(2 * time.Millisecond) // so that the next one is later
}

// quiet reports an upload, or a change of the row, up to now.
func (w *watched) quiet(t *testing.T, when string) {
	t.Helper()
	if got, n := w.states(), w.writes.Load(); len(got) != 0 || n != 0 {
		t.Errorf("%s: %q, %d uploads", when, got, n)
	}
}

// failed waits until its row says why.
func (w *watched) failed(t *testing.T, want string) {
	t.Helper()
	if e := idle(t, w.tabs, w.id); e.State != EditFailed || e.Reason != want {
		t.Errorf("want %q: %+v", want, e)
	}
}

func replaced(t *testing.T, copy, text string) {
	t.Helper()
	write(t, copy+".new", text)
	must(t, os.Rename(copy+".new", copy))
}

var twoSaves = []string{"two\n", "three, and longer\n"}

func TestWatch_WrittenInto(t *testing.T) { // VS Code
	t.Parallel()
	w := watching(t, "one\n")
	for _, text := range twoSaves {
		w.look(t, 3)
		w.quiet(t, "before")
		write(t, w.copy, text)
		w.look(t, 1)
		w.arrivesAt(t, 1, text)
	}
}

// arrivesAt lets the watcher look n times more, after which the save has to be on its way, and not before.
func (w *watched) arrivesAt(t *testing.T, n int, text string) {
	t.Helper()
	w.look(t, n-1)
	if got := w.states(); len(got) != 0 {
		t.Errorf("too early: %q", got)
	}
	w.look(t, 1)
	w.arrived(t, text)
}

func TestWatch_Replaced(t *testing.T) { // TextEdit
	t.Parallel()
	w := watching(t, "one\n")
	for _, text := range twoSaves {
		replaced(t, w.copy, text)
		w.look(t, 1)
		w.arrivesAt(t, 1, text)
	}
}

func TestWatch_EmptiedFirst(t *testing.T) {
	t.Parallel()
	w := watching(t, "one\n")
	for _, text := range twoSaves {
		must(t, os.Truncate(w.copy, 0))
		w.look(t, 4)
		w.quiet(t, "while it is empty")
		write(t, w.copy, text)
		w.look(t, 1)
		w.arrivesAt(t, 1, text)
	}
}

func TestWatch_MissingInBetween(t *testing.T) {
	t.Parallel()
	w := watching(t, "one\n")
	for _, text := range twoSaves {
		must(t, os.Rename(w.copy, w.copy+"~"))
		w.look(t, missingLooks) // far longer than any save takes
		w.quiet(t, "while it is missing")
		write(t, w.copy, text)
		w.look(t, 1)
		w.arrivesAt(t, 1, text)
	}
}

const lostCopy = "its copy was renamed, moved or deleted, so later saves stay on this Mac"

// missed lets the watcher look until the row says that the copy is missing, and not before.
func (w *watched) missed(t *testing.T) {
	t.Helper()
	w.look(t, missingLooks)
	w.quiet(t, "while it can still be a save")
	w.look(t, 1)
	if e := editOf(t, w.tabs, w.id); e.State != EditFailed || e.Reason != lostCopy || !e.Missing || e.Tab != w.ID {
		t.Fatalf("%+v", e)
	}
}

// The user gives the copy another name in the app, or another place, and goes on there.
func TestWatch_Renamed(t *testing.T) {
	t.Parallel()
	w := watching(t, "one\n")
	var told atomic.Int32
	w.tabs.Notice = func(Edit) { told.Add(1) }
	in := filepath.Dir(w.copy)
	other := filepath.Join(in, "b.conf")
	for i, text := range twoSaves {
		must(t, os.Rename(w.copy, other))
		w.missed(t)
		write(t, other, "not the copy any more\n") // nobody guesses that it is
		w.look(t, 5)
		if got, n := w.states(), told.Load(); !slices.Equal(got, []string{"failed"}) || w.writes.Load() != 0 || int(n) != i+1 {
			t.Errorf("%q, %d uploads, %d notices", got, w.writes.Load(), n)
		}
		c := w.tabs.CountEdits(w.ID, "", nil)
		if c.Unsent != 0 || c.InApps != 1 { // the server has all that Portty knows of
			t.Errorf("%+v", c)
		}
		// Back under its name it is watched again: as it was there is nothing to upload, and a new text is.
		must(t, os.Rename(other, w.copy))
		must(t, os.WriteFile(w.copy, []byte(content(t, w.target)), 0o600))
		w.look(t, 2)
		if e := editOf(t, w.tabs, w.id); e.State != EditOpen || e.Reason != "" || e.Missing || w.writes.Load() != 0 {
			t.Errorf("%+v, %d", e, w.writes.Load())
		}
		w.states()
		write(t, w.copy, text)
		w.look(t, 2)
		w.arrived(t, text)
	}

	// The folder of the copy can go the same way, and the first text after it is back can be a new one.
	must(t, os.Rename(in, in+"2"))
	w.missed(t)
	must(t, os.Rename(in+"2", in))
	write(t, w.copy, "again\n")
	w.states()
	w.look(t, 2)
	w.arrived(t, "again\n")
}

// What couldn't be uploaded is still to be uploaded, and the row says that first.
func TestWatch_RenamedUnsent(t *testing.T) {
	t.Parallel()
	w := watching(t, "one\n")
	must(t, os.Chmod(w.target, 0o400))
	write(t, w.copy, "two\n")
	w.look(t, 2)
	w.failed(t, "you don't have permission")
	must(t, os.Rename(w.copy, w.copy+".old"))
	w.tabs.CountEdits(w.ID, "", nil) // looks before the watcher does
	w.look(t, missingLooks+3)
	if e := editOf(t, w.tabs, w.id); e.State != EditFailed || e.Reason != "you don't have permission" || e.Missing {
		t.Errorf("%+v", e)
	}
	must(t, os.Chmod(w.target, 0o600))
	w.states()
	w.tabs.SaveEditAgain(w.id)
	w.arrived(t, "two\n")
	w.look(t, 1)
	if e := editOf(t, w.tabs, w.id); e.Reason != lostCopy || !e.Missing || content(t, w.copy+".old") != "two\n" {
		t.Errorf("%+v", e)
	}
}

// The ways on from there: the file is opened again, in a new copy, or Stop Uploading. The other file stays.
func TestWatch_RenamedThen(t *testing.T) {
	t.Parallel()
	for _, how := range []string{"open", "open by a link", "stop", "editor", "comes back"} {
		t.Run(how, func(t *testing.T) {
			w := watching(t, "one\n")
			must(t, os.Symlink("a.conf", filepath.Join(filepath.Dir(w.target), "link")))
			w.folder = goServer(t, w.Tab, Where{Typed: filepath.Dir(w.target)})
			other := filepath.Join(filepath.Dir(w.copy), "b.conf")
			must(t, os.Rename(w.copy, other))
			w.missed(t)
			write(t, other, "newer\n")
			switch how {
			case "stop":
				w.tabs.StopEdit(w.id)
				if all := w.tabs.Edits(); len(all) != 0 {
					t.Errorf("%+v", all)
				}
			case "editor": // the two would work on one file
				o := w.Tab.Open(w.folder.ID, find(t, w.folder, "a.conf").ID, "open")
				if o.Problem.Code != "open_there" || o.Other == nil || o.Other.ID != w.id || !listed(w.tabs, w.id) {
					t.Errorf("%+v", o)
				}
			case "comes back":
				write(t, w.copy, "one\n")
				w.look(t, 2)
				if e, copy := w.opened(t, "a.conf"); e.ID != w.id || copy != w.copy { // the same one again
					t.Errorf("%+v", e)
				}
			default:
				name := map[string]string{"open": "a.conf", "open by a link": "link"}[how]
				e, copy := w.opened(t, name)
				if e.ID == w.id || e.State != EditOpen || e.Missing || copy == w.copy || content(t, copy) != "one\n" || listed(w.tabs, w.id) || len(w.tabs.Edits()) != 1 {
					t.Fatalf("%+v, %q", w.tabs.Edits(), copy)
				}
				w.states()
				write(t, copy, "two\n")
				w.look(t, 2)
				w.saved(t, e.ID, 0)
				if got := content(t, w.target); got != "two\n" {
					t.Errorf("%q", got)
				}
			}
			if err := w.tabs.RemoveCopies(); err != nil || content(t, other) != "newer\n" {
				t.Errorf("%v, %q", err, content(t, other))
			}
		})
	}
}

// The one editor that a test runs, without a window and without the settings of whoever runs it.
func TestWatch_Vim(t *testing.T) {
	t.Parallel()
	for _, way := range []string{"yes", "no"} { // it writes into the file, or makes a new one
		t.Run(way, func(t *testing.T) {
			w := watching(t, "one\n")
			in := filepath.Dir(w.copy)
			write(t, filepath.Join(in, ".a.conf.swp"), "a swap file\n")
			for _, text := range twoSaves {
				vim := exec.Command("/usr/bin/vim", "-u", "NONE", "-i", "NONE", "-n", "-es",
					"-c", "set backup backupskip= backupdir=. backupcopy="+way, "-c", "%s/.*/"+strings.TrimSpace(text)+"/", "-c", "wq", w.copy)
				vim.Dir, vim.Env = in, []string{"HOME=" + in, "PATH=/usr/bin:/bin"}
				if out, err := vim.CombinedOutput(); err != nil {
					t.Fatalf("%v: %q", err, out)
				}
				if got := content(t, w.copy); got != text {
					t.Fatalf("vim wrote %q", got)
				}
				w.look(t, 1)
				w.arrivesAt(t, 1, text)
				w.look(t, 2)
				w.quiet(t, "afterwards")
			}
			if all := inside(t, in); !slices.Contains(all, "a.conf~") {
				t.Errorf("no backup: %q", all)
			}
		})
	}
}

func TestWatch_SameContent(t *testing.T) {
	t.Parallel()
	w := watching(t, "one\n")
	was := editOf(t, w.tabs, w.id)
	write(t, w.copy, "one\n")
	w.look(t, 2)
	replaced(t, w.copy, "one\n")
	w.look(t, 2)
	w.quiet(t, "the same content")
	if e := editOf(t, w.tabs, w.id); e != was {
		t.Errorf("%+v, and before %+v", e, was)
	}

	// After a failure it is a try like any other, but only when the app saved: a mark that macOS sets is no save.
	must(t, os.Chmod(w.target, 0o400))
	write(t, w.copy, "two\n")
	w.look(t, 2)
	w.failed(t, "you don't have permission")
	must(t, os.Chmod(w.target, 0o600))
	w.states()
	must(t, unix.Setxattr(w.copy, "user.test", []byte("x"), 0))
	w.look(t, 2)
	w.quiet(t, "a mark")
	write(t, w.copy, "two\n")
	w.look(t, 2)
	w.arrived(t, "two\n")
}

func TestWatch_SlowWriter(t *testing.T) {
	t.Parallel()
	w := watching(t, "one\n")
	for range 2 {
		f, err := os.OpenFile(w.copy, os.O_WRONLY|os.O_TRUNC, 0)
		must(t, err)
		for range 5 {
			_, err = f.WriteString("a second of it\n")
			must(t, err)
			w.look(t, 1)
		}
		_, err = f.WriteString("the end\n")
		must(t, errors.Join(err, f.Close()))
		w.look(t, 1)
		w.arrivesAt(t, 1, strings.Repeat("a second of it\n", 5)+"the end\n")
		write(t, w.copy, "short\n")
		w.look(t, 2)
		w.arrived(t, "short\n")
	}
}

func TestWatch_DuringUpload(t *testing.T) {
	t.Parallel()
	w := watching(t, "one\n")
	w.hold(reqWrite, "")
	write(t, w.copy, "first\n")
	w.look(t, 2)
	w.waiting(t, 1)
	for _, text := range []string{"second\n", "third\n", "last\n"} {
		write(t, w.copy, text)
		w.look(t, 2)
	}
	w.hold(0xFF, "")
	w.release(t, "first")
	w.arrived(t, "last\n") // it counts what wasn't held: one more
}

func TestWatch_Emptied(t *testing.T) {
	t.Parallel()
	w := watching(t, "one\n")
	for range 2 {
		write(t, w.copy, "")
		w.look(t, 1) // from here on it is empty
		w.arrivesAt(t, 5, "")
		w.look(t, 9)
		w.quiet(t, "still empty")
		write(t, w.copy, "one\n")
		w.look(t, 2)
		w.arrived(t, "one\n")
	}
}

func TestWatch_NotAFile(t *testing.T) {
	t.Parallel()
	secret := filepath.Join(t.TempDir(), "secret")
	write(t, secret, "secret\n")
	const odd = "the copy on this Mac isn't a file any more"
	for name, put := range map[string]func(copy string) error{
		"a link":           func(copy string) error { return os.Symlink(secret, copy) },
		"a link to itself": func(copy string) error { return os.Symlink(copy, copy) },
		"a pipe":           func(copy string) error { return unix.Mkfifo(copy, 0o600) },
		"a folder":         func(copy string) error { return os.Mkdir(copy, 0o700) },
		"a linked folder": func(copy string) error {
			return errors.Join(os.Rename(filepath.Dir(copy), filepath.Dir(copy)+"2"), os.Symlink(filepath.Dir(copy)+"2", filepath.Dir(copy)))
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := watching(t, "one\n")
			for _, text := range twoSaves {
				if name == "a linked folder" {
					write(t, w.copy, "elsewhere\n")
				} else {
					must(t, os.Remove(w.copy))
				}
				must(t, put(w.copy))
				w.look(t, 2)
				w.failed(t, odd)
				w.look(t, 3)
				if got := w.states(); !slices.Equal(got, []string{"failed"}) || w.writes.Load() != 0 {
					t.Errorf("%q, %d", got, w.writes.Load())
				}
				if name == "a linked folder" {
					must(t, os.Remove(filepath.Dir(w.copy)))
					must(t, os.Rename(filepath.Dir(w.copy)+"2", filepath.Dir(w.copy)))
				} else {
					must(t, os.Remove(w.copy))
				}
				write(t, w.copy, text)
				w.look(t, 2)
				w.arrived(t, text)
			}
			// The same file again: nothing to upload, and the row is as it was.
			must(t, os.Rename(w.copy, w.copy+"~"))
			must(t, os.Symlink(secret, w.copy))
			w.look(t, 2)
			w.failed(t, odd)
			must(t, os.Rename(w.copy+"~", w.copy))
			w.look(t, 2)
			if e := editOf(t, w.tabs, w.id); e.State != EditOpen || e.Reason != "" || e.Saved != w.last || w.writes.Load() != 0 {
				t.Errorf("%+v, %d", e, w.writes.Load())
			}
		})
	}
}

// What Portty can't read or send isn't passed over in silence either.
func TestWatch_CantRead(t *testing.T) {
	t.Parallel()
	w := watching(t, "one\n")
	must(t, os.Truncate(w.copy, maxOpen+1))
	w.look(t, 2)
	w.failed(t, "the file is now larger than 20 MB")
	write(t, w.copy, "two\n")
	w.states()
	w.look(t, 2)
	w.arrived(t, "two\n")
	replaced(t, w.copy, "three\n")
	must(t, os.Chmod(w.copy, 0))
	w.look(t, 2)
	w.failed(t, "you don't have permission")
	must(t, os.Chmod(w.copy, 0o600))
	w.states()
	w.look(t, 2)
	w.arrived(t, "three\n")
}

func TestWatch_SameSizeSameTime(t *testing.T) {
	t.Parallel()
	w := watching(t, "one\n")
	for _, text := range []string{"two\n", "six\n"} {
		was, err := os.Stat(w.copy)
		must(t, err)
		write(t, w.copy+".new", text)
		must(t, os.Chtimes(w.copy+".new", was.ModTime(), was.ModTime()))
		must(t, os.Rename(w.copy+".new", w.copy))
		if is, err := os.Stat(w.copy); err != nil || is.Size() != was.Size() || !is.ModTime().Equal(was.ModTime()) || os.SameFile(is, was) {
			t.Fatalf("%v, %v", is, err)
		}
		w.look(t, 1)
		w.arrivesAt(t, 1, text)
	}
}

// lose ends the link.
func (w *watched) lose() {
	w.kill()
	w.over(false, errLost)
}

// again is a new connection to the same server.
func (w *watched) again(t *testing.T) {
	t.Helper()
	w.server = startServer(t)
	w.server.remote.identity = "me@one:22"
	w.counts()
	w.up(w.server.remote, nil)
}

func TestWatch_LinkDown(t *testing.T) {
	t.Parallel()
	w := watching(t, "one\n")
	w.lose()
	w.quiet(t, "nothing is unsent")
	write(t, w.copy, "two\n")
	w.look(t, 2)
	w.failed(t, "the connection was lost")
	w.states()
	w.again(t)
	w.arrived(t, "two\n")

	w.lose()
	for _, text := range []string{"three\n", "four\n", "five\n"} {
		write(t, w.copy, text)
		w.look(t, 2)
		w.failed(t, "the connection was lost")
	}
	w.states()
	w.again(t)
	w.arrived(t, "five\n")

	w.lose()
	write(t, w.copy, "mine\n")
	w.look(t, 2)
	w.failed(t, "the connection was lost")
	write(t, w.target, "theirs\n") // meanwhile
	w.again(t)
	ofKind(t, idle(t, w.tabs, w.id), "changed")
	if got := content(t, w.target); got != "theirs\n" {
		t.Errorf("%q", got)
	}
}

// What was saved right before an end is counted and kept, although no look has seen it twice yet. Nothing is
// uploaded for that; a tab that stays open uploads it with its next looks.
func TestWatch_LastLook(t *testing.T) { // it sets lookWait
	defer func(was time.Duration) { lookWait = was }(lookWait)
	lookWait = 10 * time.Second // a busy Mac
	unsent := func(w *watched) []int {
		_, install, _ := w.tabs.BeginInstall(false)
		return []int{w.tabs.CountEdits("", "", nil).Unsent, w.tabs.CountEdits(w.ID, "", nil).Unsent, w.tabs.CountEdits("", "id:c1", nil).Unsent, install.Unsent}
	}
	ends := map[string]func(w *watched){
		"its tab closes": func(w *watched) { w.tabs.Close(w.ID) },
		"Portty quits":   func(w *watched) { w.tabs.CloseAll() },
		"an update":      func(w *watched) { w.tabs.BeginInstall(true); w.tabs.CloseAll() },
	}
	saves := map[string]func(t *testing.T, copy string){
		"written into":  func(t *testing.T, copy string) { write(t, copy, "mine\n") },
		"replaced":      func(t *testing.T, copy string) { replaced(t, copy, "mine\n") },
		"emptied first": func(t *testing.T, copy string) { must(t, os.Truncate(copy, 0)) },
		"missing now":   func(t *testing.T, copy string) { must(t, os.Rename(copy, copy+"~")) },
	}
	for end, over := range ends {
		for way, save := range saves {
			for looks := range 2 { // that have seen it
				t.Run(end+", "+way, func(t *testing.T) {
					w := watching(t, "one\n")
					w.look(t, 2)
					if n := unsent(w); !slices.Equal(n, []int{0, 0, 0, 0}) {
						t.Errorf("before: %v", n)
					}
					w.tabs.EndInstall() // an update that was let through
					save(t, w.copy)
					before := time.Now().Add(-time.Minute).UnixMilli()
					w.look(t, looks)
					w.states()
					if n := unsent(w); !slices.Equal(n, []int{1, 1, 1, 1}) {
						t.Errorf("counted %v", n)
					}
					if got := editOf(t, w.tabs, w.id); got.State != EditOpen || w.writes.Load() != 0 {
						t.Errorf("%+v, %d uploads", got, w.writes.Load())
					}
					over(w)
					e := editOf(t, w.tabs, w.id)
					if e.State != EditKept || e.Tab != "" || e.Edited < before || w.writes.Load() != 0 {
						t.Errorf("%+v, %d uploads", e, w.writes.Load())
					}
					if way == "missing now" { // vim puts the new one there a moment later
						write(t, w.copy, "mine\n")
					}
					want := content(t, w.copy)
					w.tabs.EndInstall()
					signIn(t, w.tabs, "id:c1", "me@one:22", nil)
					if conn := w.tabs.UploadEdit(w.id); conn != "id:c1" {
						t.Fatalf("%q", conn)
					}
					testutil.WaitFor(t, 10*time.Second, func() bool { return !listed(w.tabs, w.id) }, "still a row")
					if got := content(t, w.target); got != want {
						t.Errorf("%q, want %q", got, want)
					}
				})
			}
		}
	}

	t.Run("the tab stays", func(t *testing.T) {
		w := watching(t, "one\n")
		write(t, w.copy, "mine\n")
		if n := unsent(w); !slices.Equal(n, []int{1, 1, 1, 1}) {
			t.Errorf("%v", n)
		}
		w.quiet(t, "nothing goes up from that")
		w.look(t, 2)
		w.arrived(t, "mine\n")
		if n := unsent(w)[:3]; !slices.Equal(n, []int{0, 0, 0}) {
			t.Errorf("%v", n)
		}
	})
	t.Run("the same content", func(t *testing.T) {
		w := watching(t, "one\n")
		replaced(t, w.copy, "one\n")
		if n := w.tabs.CountEdits("", "", nil).Unsent; n != 0 {
			t.Errorf("%d", n)
		}
		w.tabs.Close(w.ID)
		if all := w.tabs.Edits(); len(all) != 0 || content(t, w.copy) != "one\n" {
			t.Errorf("%+v", all)
		}
	})
	t.Run("moved away long ago", func(t *testing.T) {
		w := watching(t, "one\n")
		must(t, os.Rename(w.copy, filepath.Join(t.TempDir(), "mine")))
		w.look(t, 3)
		if n := w.tabs.CountEdits("", "", nil).Unsent; n != 0 {
			t.Errorf("%d", n)
		}
		w.tabs.Close(w.ID)
		if all := w.tabs.Edits(); len(all) != 0 {
			t.Errorf("%+v", all)
		}
	})
	t.Run("the last upload ends after its tab", func(t *testing.T) {
		w := watching(t, "one\n")
		w.hold(reqWrite, "")
		write(t, w.copy, "two\n")
		w.look(t, 2)
		w.waiting(t, 1)
		closed := make(chan bool)
		go func() { w.tabs.Close(w.ID); close(closed) }()
		testutil.WaitFor(t, 5*time.Second, func() bool { return editOf(t, w.tabs, w.id).Tab == "" }, "not closing")
		write(t, w.copy, "three\n")
		w.hold(0xFF, "")
		w.release(t, "two")
		<-closed
		if e := editOf(t, w.tabs, w.id); e.State != EditKept || content(t, w.target) != "two\n" {
			t.Errorf("%+v, %q", e, content(t, w.target))
		}
	})
	t.Run("the disk hangs", func(t *testing.T) {
		w := watching(t, "one\n")
		write(t, w.copy, "mine\n")
		e := w.tabs.edit(w.id)
		e.disk.Lock() // as whoever waits for that disk
		lookWait = 100 * time.Millisecond
		quick := func(what string, limit time.Duration, f func()) {
			t.Helper()
			began, done := time.Now(), make(chan bool)
			go func() { f(); close(done) }()
			select {
			case <-done:
			case <-time.After(limit + time.Second/2):
				t.Errorf("%s waits for the disk: %v", what, time.Since(began))
				<-done
			}
		}
		quick("the count", time.Second, func() { w.tabs.CountEdits("", "", nil) })
		quick("the install", time.Second, func() { w.tabs.BeginInstall(false) })
		quick("the end", EndWithin, func() { w.tabs.Close(w.ID) })
		e.disk.Unlock()
		testutil.WaitFor(t, 5*time.Second, func() bool { return listed(w.tabs, w.id) && editOf(t, w.tabs, w.id).State == EditKept }, "not kept")
	})
}

// After a new start a copy that was saved unseen has the date of its file.
func TestWatch_FoundLater(t *testing.T) {
	t.Parallel()
	w := watching(t, "one\n")
	w.tabs.Close(w.ID)
	write(t, w.copy, "mine\n")
	at := time.Now().Add(-3 * time.Hour).Truncate(time.Second)
	must(t, os.Chtimes(w.copy, at, at))
	tabs := started(t, w.tabs.EditsDir)
	if e := editOf(t, tabs, w.id); e.State != EditKept || e.Edited != at.UnixMilli() {
		t.Errorf("%+v, want %d", e, at.UnixMilli())
	}
	if info, err := os.Lstat(w.copy); err != nil || info.Mode() != fs.FileMode(0o600) {
		t.Errorf("%v, %v", info, err)
	}
}
