package sftptab

// Phase 31 (FILE-04 to FILE-06): a text file of the server, changed in the app and saved back. The
// server is macOS's own sftp-server over a pipe.

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/scottkw/portty/internal/testutil"
)

func editOf(t *testing.T, tabs *Tabs, id string) Edit {
	t.Helper()
	all := tabs.Edits()
	at := slices.IndexFunc(all, func(e Edit) bool { return e.ID == id })
	if at < 0 {
		t.Fatalf("no edit %s in %+v", id, all)
	}
	return all[at]
}

// save saves text, and gives the edit once that is over.
func save(t *testing.T, tabs *Tabs, id, text string) (e Edit) {
	t.Helper()
	if p := tabs.SaveEdit(id, text); p.Code != "" {
		t.Fatalf("%+v", p)
	}
	testutil.WaitFor(t, 10*time.Second, func() bool { e = editOf(t, tabs, id); return e.State != EditUploading }, "still uploading")
	return e
}

func openText(t *testing.T, tab *Tab, f Folder, name string) Opened {
	t.Helper()
	o := tab.Open(f.ID, find(t, f, name).ID, "open")
	if o.Problem.Code != "" || o.Kind != "text" || o.Edit == nil || o.Data != nil {
		t.Fatalf("%s: %+v", name, o)
	}
	return o
}

// onDisk is what an edit has on this Mac.
func onDisk(t *testing.T, tabs *Tabs, id string) (r record, text string) {
	t.Helper()
	dir := filepath.Join(tabs.EditsDir, id)
	must(t, json.Unmarshal([]byte(content(t, filepath.Join(dir, "edit.json"))), &r))
	return r, content(t, filepath.Join(dir, "text"))
}

func TestEdit_OpenSave(t *testing.T) {
	t.Parallel()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	must(t, err)
	target := filepath.Join(dir, "real", "nginx.conf")
	write(t, target, bom+"server {\r\n\tlisten 80;\r\n}\r\n")
	must(t, os.Chmod(target, 0o640))
	must(t, os.Symlink("real/nginx.conf", filepath.Join(dir, "conf")))
	tab, srv, f := opener(t, dir)
	reads := 0
	srv.hook(func(kind byte) verdict {
		if kind == reqOpen {
			reads++
		}
		return pass
	})
	o := openText(t, tab, f, "conf")
	if reads != 1 {
		t.Errorf("%d reads of the file", reads)
	}
	if o.Text != "server {\n\tlisten 80;\n}\n" || o.Name != "conf" {
		t.Errorf("%+v", o)
	}
	e := *o.Edit
	if e.State != EditOpen || e.Name != "conf" || e.Path != filepath.Join(dir, "conf") || e.Tab != tab.ID || e.Conn != "id:c1" || e.Server != "h" || e.Key != o.Key || e.Saved != 0 {
		t.Errorf("%+v", e)
	}
	r, text := onDisk(t, tab.tabs, e.ID)
	if text != content(t, target) || r.Baseline != hashOf([]byte(text)) || r.Quiet != r.Baseline || r.Sending != nil || r.Server != "me@one:22" ||
		string(r.Real) != target || r.Mode != 0o640 || !r.CRLF || !r.BOM {
		t.Errorf("%+v, %q", r, text)
	}

	// The same file by its own name: the same edit, and nothing is read.
	reads = 0
	if again := openText(t, tab, goServer(t, tab, Where{Typed: dir + "/real"}), "nginx.conf"); again.Edit.ID != e.ID || again.Text != o.Text || reads != 0 {
		t.Errorf("%+v, %d reads", again, reads)
	}

	const next = "server {\n\tlisten 8080;\n\n}"
	before := time.Now().UnixMilli()
	e = save(t, tab.tabs, e.ID, next)
	if e.State != EditOpen || e.Reason != "" || e.Saved < before || e.Edited < before {
		t.Errorf("%+v", e)
	}
	const bytes = bom + "server {\r\n\tlisten 8080;\r\n\r\n}"
	if got := content(t, target); got != bytes || e.Size != int64(len(bytes)) {
		t.Errorf("%q, %+v", got, e)
	}
	if info, err := os.Stat(target); err != nil || info.Mode() != 0o640 {
		t.Errorf("%v, %v", info, err)
	}
	if to, err := os.Readlink(filepath.Join(dir, "conf")); err != nil || to != "real/nginx.conf" {
		t.Errorf("the link: %q, %v", to, err)
	}
	if left := parts(t, dir); len(left) > 0 {
		t.Errorf("left on the server: %q", left)
	}
	r, text = onDisk(t, tab.tabs, e.ID)
	if text != bytes || r.Baseline != hashOf([]byte(bytes)) || r.Quiet != r.Baseline || r.Sending != nil {
		t.Errorf("%+v, %q", r, text)
	}
	if _, err := os.Stat(filepath.Join(tab.tabs.EditsDir, e.ID, "sent")); !os.IsNotExist(err) {
		t.Errorf("what was sent is still there: %v", err)
	}
	if again := openText(t, tab, goServer(t, tab, Where{Typed: dir}), "conf"); again.Text != next {
		t.Errorf("opened again: %q", again.Text)
	}
}

func TestEdit_NothingChanged(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	file := filepath.Join(dir, "notes.txt")
	write(t, file, "hello\n")
	was := snap(t, file)
	tab, srv, f := opener(t, dir)
	o := openText(t, tab, f, "notes.txt")
	asked := false
	srv.hook(func(byte) verdict { asked = true; return pass })
	if e := save(t, tab.tabs, o.Edit.ID, o.Text); e.State != EditOpen || e.Saved != 0 || e.Edited != 0 {
		t.Errorf("%+v", e)
	}
	// Changed and changed back.
	if p := tab.tabs.DraftEdit(o.Edit.ID, "bye\n"); p.Code != "" || editOf(t, tab.tabs, o.Edit.ID).State != EditEdited {
		t.Errorf("%+v, %+v", p, tab.tabs.Edits())
	}
	if e := save(t, tab.tabs, o.Edit.ID, o.Text); e.State != EditOpen || e.Saved != 0 {
		t.Errorf("%+v", e)
	}
	if asked || snap(t, file) != was {
		t.Errorf("asked %v, %s", asked, snap(t, file))
	}
}

func TestEdit_OtherServer(t *testing.T) {
	t.Parallel()
	dir := t.TempDir() // both servers have it: the same path, the same content
	file := filepath.Join(dir, "app.conf")
	write(t, file, "port 80\n")
	tab, _, f := opener(t, dir)
	first := openText(t, tab, f, "app.conf")

	// The connection was edited, and connected again.
	other := startServer(t)
	other.remote.identity = "me@two:22"
	tab.up(other.remote, nil)
	asked := false
	other.hook(func(byte) verdict { asked = true; return pass })
	e := save(t, tab.tabs, first.Edit.ID, "port 8080\n")
	if e.State != EditFailed || e.Reason != "this connection leads to another server now" {
		t.Errorf("%+v", e)
	}
	if asked {
		t.Error("the other server was asked")
	}
	if _, text := onDisk(t, tab.tabs, e.ID); text != "port 8080\n" {
		t.Errorf("on this Mac: %q", text)
	}
	other.hook(nil)
	second := openText(t, tab, goServer(t, tab, Where{Typed: dir}), "app.conf")
	if second.Edit.ID == e.ID || second.Key == first.Key || second.Text != "port 80\n" {
		t.Errorf("the other server's file: %+v", second)
	}
	if got := content(t, file); got != "port 80\n" {
		t.Errorf("written: %q", got)
	}

	back := startServer(t)
	back.remote.identity = "me@one:22"
	tab.up(back.remote, nil)
	if e = save(t, tab.tabs, first.Edit.ID, "port 8080\n"); e.State != EditOpen || content(t, file) != "port 8080\n" {
		t.Errorf("%+v, %q", e, content(t, file))
	}

	srv := startServer(t)
	srv.remote.identity = "me@one:22"
	tab.up(srv.remote, nil)
	srv.kill()
	tab.over(false, errLost)
	if e = save(t, tab.tabs, first.Edit.ID, "port 1\n"); e.State != EditFailed || e.Reason != "the connection was lost" {
		t.Errorf("without a link: %+v", e)
	}
}

func TestEdit_LinkMoved(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	one, two, link := filepath.Join(dir, "v1.conf"), filepath.Join(dir, "v2.conf"), filepath.Join(dir, "current.conf")
	write(t, one, "same\n")
	write(t, two, "same\n")
	must(t, os.Symlink("v1.conf", link))
	tab, _, f := opener(t, dir)
	o := openText(t, tab, f, "current.conf")
	was := []string{snap(t, one), snap(t, two)}
	failed := func(what string) {
		t.Helper()
		if e := save(t, tab.tabs, o.Edit.ID, "mine\n"); e.State != EditFailed || e.Reason != "it changed on the server" {
			t.Errorf("%s: %+v", what, e)
		}
	}
	must(t, os.Remove(link))
	must(t, os.Symlink("v2.conf", link))
	failed("turned")
	must(t, os.Remove(link))
	write(t, link, "same\n") // a file of its own
	failed("a file in its place")
	must(t, os.Remove(link))
	must(t, os.Mkdir(link, 0o755))
	failed("a folder in its place")
	if now := []string{snap(t, one), snap(t, two)}; !slices.Equal(now, was) {
		t.Errorf("before %q, after %q", was, now)
	}
	must(t, os.Remove(link))
	if e := save(t, tab.tabs, o.Edit.ID, "mine\n"); e.State != EditFailed || e.Reason != errGone.Error() {
		t.Errorf("gone: %+v", e)
	}
	must(t, os.Symlink("v1.conf", link))
	if e := save(t, tab.tabs, o.Edit.ID, "mine\n"); e.State != EditOpen || content(t, one) != "mine\n" {
		t.Errorf("turned back: %+v, %q", e, content(t, one))
	}
}

func TestEdit_ChangedOnServer(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	file := filepath.Join(dir, "a.txt")
	write(t, file, "one\n")
	tab, srv, f := opener(t, dir)
	id := openText(t, tab, f, "a.txt").Edit.ID
	write(t, file, "two\n")
	if e := save(t, tab.tabs, id, "mine\n"); e.State != EditFailed || e.Reason != "it changed on the server" || content(t, file) != "two\n" {
		t.Errorf("%+v, %q", e, content(t, file))
	}
	write(t, file, "mine\n") // by someone else
	was := snap(t, file)
	if e := save(t, tab.tabs, id, "mine\n"); e.State != EditOpen || snap(t, file) != was {
		t.Errorf("the same as the edit: %+v, %s", e, snap(t, file))
	}

	// The answer to the last step is lost: the next try finds what was sent.
	srv.hook(loseSwap())
	if e := save(t, tab.tabs, id, "three\n"); e.State != EditFailed || content(t, file) != "three\n" {
		t.Errorf("%+v, %q", e, content(t, file))
	}
	if r, _ := onDisk(t, tab.tabs, id); r.Sending == nil || r.Sending.Hash != hashOf([]byte("three\n")) || r.Quiet != hashOf([]byte("mine\n")) {
		t.Errorf("%+v", r)
	}
	again := startServer(t)
	again.remote.identity = "me@one:22"
	tab.up(again.remote, nil)
	if e := save(t, tab.tabs, id, "four\n"); e.State != EditOpen || content(t, file) != "four\n" {
		t.Errorf("%+v, %q", e, content(t, file))
	}
}

// loseSwap cuts the link after the one-step swap was carried out. The flush before it is one of the
// same kind of requests.
func loseSwap() func(byte) verdict {
	n := 0
	return func(kind byte) verdict {
		if kind != reqExtend {
			return pass
		}
		if n++; n == 2 {
			return lose
		}
		return pass
	}
}

// Typing goes on during an upload, and Save counts for afterwards.
func TestEdit_Meanwhile(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	file := filepath.Join(dir, "a.txt")
	write(t, file, "one\n")
	tab, srv, f := opener(t, dir)
	id := openText(t, tab, f, "a.txt").Edit.ID
	begin := func(text string) {
		t.Helper()
		srv.hold(reqWrite, "")
		if p := tab.tabs.SaveEdit(id, text); p.Code != "" {
			t.Fatalf("%+v", p)
		}
		srv.waiting(t, 1)
	}
	over := func() (e Edit) {
		t.Helper()
		srv.hold(0xFF, "")
		srv.release(t, "")
		testutil.WaitFor(t, 10*time.Second, func() bool { e = editOf(t, tab.tabs, id); return e.State != EditUploading }, "still uploading")
		return e
	}
	begin("two\n")
	if p := tab.tabs.DraftEdit(id, "typed\n"); p.Code != "" || editOf(t, tab.tabs, id).State != EditUploading {
		t.Errorf("%+v, %+v", p, tab.tabs.Edits())
	}
	if e := over(); e.State != EditEdited || content(t, file) != "two\n" {
		t.Errorf("%+v, %q", e, content(t, file))
	}
	if _, text := onDisk(t, tab.tabs, id); text != "typed\n" {
		t.Errorf("on this Mac: %q", text)
	}
	begin("three\n")
	for _, text := range []string{"four\n", "five\n"} {
		if p := tab.tabs.SaveEdit(id, text); p.Code != "" {
			t.Errorf("%+v", p)
		}
	}
	if e := over(); e.State != EditOpen || content(t, file) != "five\n" {
		t.Errorf("%+v, %q", e, content(t, file))
	}
}

func TestEdit_Close(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	for _, name := range []string{"same", "changed", "thrown away"} {
		write(t, filepath.Join(dir, name), "x\n")
	}
	tab, _, f := opener(t, dir)
	tabs := tab.tabs
	folders := func() int {
		all, err := os.ReadDir(tabs.EditsDir)
		must(t, err)
		return len(all)
	}
	second := tabs.Open(tab.Target, "id:c1", t.TempDir())
	srv := startServer(t)
	srv.remote.identity = "me@one:22"
	second.up(srv.remote, nil)
	g := goServer(t, second, Where{Typed: dir})

	same, changed, thrown := openText(t, tab, f, "same").Edit.ID, openText(t, tab, f, "changed").Edit.ID, openText(t, tab, f, "thrown away").Edit.ID
	if o := openText(t, second, g, "changed"); o.Edit.ID != changed || o.Edit.Tab != tab.ID {
		t.Errorf("from a second tab: %+v", o)
	}
	for _, id := range []string{changed, thrown} {
		if p := tabs.DraftEdit(id, "mine\n"); p.Code != "" {
			t.Fatalf("%+v", p)
		}
	}
	tabs.CloseEdit(thrown, false)
	if folders() != 2 {
		t.Errorf("%d folders", folders())
	}
	if p := tabs.SaveEdit(thrown, "late\n"); p.Code == "" {
		t.Error("an edit that is gone was saved")
	}
	tabs.Close(tab.ID)
	if all := tabs.Edits(); len(all) != 1 || all[0].ID != changed || all[0].State != EditKept || all[0].Tab != "" || folders() != 1 {
		t.Errorf("%+v, %d folders; %s was the same", all, folders(), same)
	}
	if _, text := onDisk(t, tabs, changed); text != "mine\n" {
		t.Errorf("%q", text)
	}
	if p := tabs.SaveEdit(changed, "mine\n"); p.Code == "" || content(t, filepath.Join(dir, "changed")) != "x\n" {
		t.Errorf("saved without an editor: %+v", p)
	}
	if o := openText(t, second, g, "changed"); o.Edit.ID == changed || o.Text != "x\n" {
		t.Errorf("opened again: %+v", o)
	}
}

func TestEdit_NoPlace(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, filepath.Join(dir, "a.txt"), "x\n")
	write(t, filepath.Join(dir, "a.md"), "# x\n")
	tab, _, f := opener(t, dir)
	good := tab.tabs.EditsDir
	tab.tabs.EditsDir = ""
	if o := tab.Open(f.ID, find(t, f, "a.txt").ID, "open"); o.Problem != (Problem{Code: "failed", Name: "a.txt", Reason: "this Mac has no place to keep your edit safe"}) || o.Edit != nil || o.Text != "" {
		t.Errorf("%+v", o)
	}
	tab.tabs.EditsDir = good
	if o := tab.Open(f.ID, find(t, f, "a.md").ID, "open"); o.Kind != "markdown" || o.Edit != nil {
		t.Errorf("open: %+v", o)
	}
	o := tab.Open(f.ID, find(t, f, "a.md").ID, "edit")
	if o.Kind != "text" || o.Text != "# x\n" || o.Edit == nil {
		t.Errorf("edit: %+v", o)
	}
	if o := tab.Open(f.ID, find(t, f, "a.md").ID, "open"); o.Kind != "markdown" || string(o.Data) != "# x\n" {
		t.Errorf("open beside its editor: %+v", o)
	}

	// The disk doesn't take it: nothing is sent.
	must(t, os.Chmod(filepath.Join(good, o.Edit.ID), 0o500))
	p := tab.tabs.SaveEdit(o.Edit.ID, "# y\n")
	must(t, os.Chmod(filepath.Join(good, o.Edit.ID), 0o700))
	if e := editOf(t, tab.tabs, o.Edit.ID); p.Code == "" || e.Unsafe != "you don't have permission" || e.State != EditOpen {
		t.Errorf("%+v, %+v", p, e)
	}
	if got := content(t, filepath.Join(dir, "a.md")); got != "# x\n" {
		t.Errorf("sent: %q", got)
	}
	if e := save(t, tab.tabs, o.Edit.ID, "# y\n"); e.Unsafe != "" || e.State != EditOpen || content(t, filepath.Join(dir, "a.md")) != "# y\n" {
		t.Errorf("%+v", e)
	}
	must(t, filepath.WalkDir(good, func(path string, d fs.DirEntry, err error) error {
		must(t, err)
		if info, _ := d.Info(); info.Mode().Perm() != map[bool]fs.FileMode{true: 0o700, false: 0o600}[d.IsDir()] {
			t.Errorf("%s has %v", strings.TrimPrefix(path, good), info.Mode())
		}
		return nil
	}))
}

// What a save can't keep of the file stops it, and says why.
func TestEdit_KeepsOrStops(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	file := filepath.Join(dir, "run.sh")
	write(t, file, "one\n")
	tab, srv, f := opener(t, dir)
	id := openText(t, tab, f, "run.sh").Edit.ID
	stops := func(why string) {
		t.Helper()
		was := snap(t, file)
		if e := save(t, tab.tabs, id, "mine\n"); e.State != EditFailed || e.Reason != why {
			t.Errorf("want %q: %+v", why, e)
		}
		if snap(t, file) != was || len(parts(t, dir)) != 0 {
			t.Errorf("%s: %s, before %s", why, snap(t, file), was)
		}
	}
	must(t, os.Chmod(file, 0o444))
	stops("you don't have permission")
	must(t, os.Chmod(file, 0o755|fs.ModeSetgid))
	must(t, os.Chmod(dir, 0o500))
	stops("you can't add files to its folder")
	must(t, os.Chmod(dir, 0o700))
	if e := save(t, tab.tabs, id, "mine\n"); e.State != EditOpen || content(t, file) != "mine\n" {
		t.Errorf("%+v", e)
	}
	if info, err := os.Stat(file); err != nil || info.Mode() != 0o755|fs.ModeSetgid {
		t.Errorf("%v, %v", info.Mode(), err)
	}

	// Changed in the very second, after the first look.
	at := time.Now().Add(-time.Hour).Truncate(time.Second)
	must(t, os.Chtimes(file, at, at))
	theirs := ""
	srv.onRequest(reqWrite, pass, func() { // the first byte of the part
		must(t, os.WriteFile(file, []byte("your\n"), 0))
		must(t, os.Chmod(file, 0o755|fs.ModeSetgid))
		must(t, os.Chtimes(file, at, at))
		theirs = snap(t, file)
	})
	if e := save(t, tab.tabs, id, "again\n"); e.State != EditFailed || e.Reason != "it changed on the server" || theirs == "" || snap(t, file) != theirs {
		t.Errorf("%+v, %s", e, snap(t, file))
	}
}
