package sftptab

// Phase 31 (FILE-04 to FILE-06): a text file of the server, changed in the app and saved back. The
// server is macOS's own sftp-server over a pipe.

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/scottkw/portty/internal/sshconn"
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
	if reads != 2 { // one to read it, one to ask whether it may be written to
		t.Errorf("the file was opened %d times", reads)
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
	stops := func(what, state, reason string) {
		t.Helper()
		if e := save(t, tab.tabs, o.Edit.ID, "mine\n"); e.State != state || e.Reason != reason {
			t.Errorf("%s: %+v", what, e)
		}
	}
	must(t, os.Remove(link))
	must(t, os.Symlink("v2.conf", link))
	stops("turned", EditWaiting, "")
	must(t, os.Remove(link))
	write(t, link, "same\n") // a file of its own
	stops("a file in its place", EditWaiting, "")
	must(t, os.Remove(link))
	must(t, os.Mkdir(link, 0o755))
	stops("a folder in its place", EditFailed, "it changed on the server")
	if now := []string{snap(t, one), snap(t, two)}; !slices.Equal(now, was) {
		t.Errorf("before %q, after %q", was, now)
	}
	must(t, os.Remove(link))
	stops("gone", EditWaiting, "")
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
	if e := save(t, tab.tabs, id, "mine\n"); e.State != EditWaiting || content(t, file) != "two\n" {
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

	// What is typed after the last save isn't uploaded: nobody asked for it.
	begin("six\n")
	if p := tab.tabs.SaveEdit(id, "seven\n"); p.Code != "" {
		t.Errorf("%+v", p)
	}
	if p := tab.tabs.DraftEdit(id, "half a li"); p.Code != "" {
		t.Errorf("%+v", p)
	}
	if e := over(); e.State != EditEdited || content(t, file) != "seven\n" {
		t.Errorf("%+v, %q", e, content(t, file))
	}
	if _, text := onDisk(t, tab.tabs, id); text != "half a li" {
		t.Errorf("on this Mac: %q", text)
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
	if o := second.Open(g.ID, find(t, g, "changed").ID, "open"); o.Edit != nil || len(o.Kept) != 1 || o.Kept[0].ID != changed {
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
	stops("the server can't keep its special permissions") // it could only be written into, and that takes them away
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
	if e := save(t, tab.tabs, id, "again\n"); e.State != EditWaiting || theirs == "" || snap(t, file) != theirs {
		t.Errorf("%+v, %s", e, snap(t, file))
	}
}

// What a crash, a full disk or a closed tab leaves.

// disk puts f in front of every file that an edit writes on this Mac.
func disk(t *testing.T, f func(path string, b []byte) (bool, error)) {
	t.Helper()
	replaceFile = func(path string, b []byte, _ ...func() error) error {
		if done, err := f(path, b); done || err != nil {
			return err
		}
		return sshconn.ReplaceFile(path, b)
	}
	t.Cleanup(func() { replaceFile = sshconn.ReplaceFile })
}

// restart is a new Portty over the edits of tabs, with a tab for the same server.
func restart(t *testing.T, edits string) (*Tab, *server) {
	t.Helper()
	tab, srv := openTab(t, t.TempDir()), startServer(t)
	tab.tabs.EditsDir, srv.remote.identity = edits, "me@one:22"
	tab.up(srv.remote, nil)
	return tab, srv
}

// adopt gives a kept edit to a tab, so that it can be saved.
func adopt(t *testing.T, tab *Tab, id string) {
	t.Helper()
	e := tab.tabs.edit(id)
	if e == nil {
		t.Fatal("no such edit")
	}
	tab.tabs.edits.mu.Lock()
	defer tab.tabs.edits.mu.Unlock()
	e.tab, e.keep, e.page.Tab = tab, true, tab.ID
}

func idle(t *testing.T, tabs *Tabs, id string) (e Edit) {
	t.Helper()
	testutil.WaitFor(t, 10*time.Second, func() bool { e = editOf(t, tabs, id); return e.State != EditUploading }, "still uploading")
	return e
}

// tree is everything below dir.
func tree(t *testing.T, dir string) (all []string) {
	t.Helper()
	must(t, filepath.WalkDir(dir, func(at string, _ fs.DirEntry, err error) error {
		all = append(all, strings.TrimPrefix(at, dir)+": "+snap(t, at))
		return err
	}))
	return all
}

func TestEdits_OnDiskFirst(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	file := filepath.Join(dir, "a.txt")
	write(t, file, "one\n")
	tab, srv, f := opener(t, dir)
	id := openText(t, tab, f, "a.txt").Edit.ID
	first := ""
	srv.mu.Lock()
	srv.keep = func(packet []byte) bool {
		const creates = 0x08
		if first != "" || packet[4] != reqWrite && (packet[4] != reqOpen || binary.BigEndian.Uint32(packet[13+binary.BigEndian.Uint32(packet[9:]):])&creates == 0) {
			return false
		}
		b, _ := os.ReadFile(filepath.Join(tab.tabs.EditsDir, id, "edit.json"))
		sent, _ := os.ReadFile(filepath.Join(tab.tabs.EditsDir, id, "sent"))
		text, _ := os.ReadFile(filepath.Join(tab.tabs.EditsDir, id, "text"))
		var r record
		_ = json.Unmarshal(b, &r)
		made := packet[13 : 13+binary.BigEndian.Uint32(packet[9:])]
		if len(r.Parts) != 1 || !bytes.Equal(r.Parts[0], made) {
			t.Errorf("the server is asked for %q before the record has it: %q", made, r.Parts)
		}
		first = fmt.Sprintf("%d %q %q %v %v", packet[4], sent, text, r.Baseline == hashOf([]byte("one\n")), r.Sending != nil && *r.Sending == sending{Hash: hashOf([]byte("mine\n"))})
		return false
	}
	srv.mu.Unlock()
	if e := save(t, tab.tabs, id, "mine\n"); e.State != EditOpen {
		t.Errorf("%+v", e)
	}
	if want := fmt.Sprintf("%d %q %q true true", reqOpen, "mine\n", "mine\n"); first != want {
		t.Errorf("at the first request that writes: %s; want %s", first, want)
	}
	if r, _ := onDisk(t, tab.tabs, id); len(r.Parts) != 0 {
		t.Errorf("the record still has %q", r.Parts)
	}
}

// The app is gone at each step of a save: before or after each request, and before, in and after each
// write on this Mac. A new one goes on from what is on the disk.
func TestEdits_CrashAnywhere(t *testing.T) {
	const old, mine = "one\n", "mine\n"
	points := 0
	for _, how := range []string{"a request never arrives", "a request isn't answered", "before the disk", "in the disk", "after the disk"} {
		reached := true
		for n := 0; reached; n++ {
			for _, next := range []string{mine, "newer\n"} {
				t.Run(fmt.Sprintf("%s, %d, then %q", how, n, next), func(t *testing.T) {
					dir := t.TempDir()
					file := filepath.Join(dir, "a.txt")
					write(t, file, old)
					tab, srv, f := opener(t, dir)
					id := openText(t, tab, f, "a.txt").Edit.ID
					var dead atomic.Bool
					requests, writes := 0, 0
					srv.hook(func(byte) verdict {
						if dead.Load() {
							return sever
						}
						if requests++; requests-1 != n || strings.Contains(how, "disk") {
							return pass
						}
						dead.Store(true)
						return map[bool]verdict{true: sever, false: lose}[strings.Contains(how, "never")]
					})
					disk(t, func(path string, b []byte) (bool, error) {
						over := errors.New("the app is gone")
						if dead.Load() {
							return true, over
						}
						if writes++; writes-1 != n || !strings.Contains(how, "disk") {
							return false, nil
						}
						dead.Store(true)
						switch how {
						case "in the disk":
							must(t, os.WriteFile(path+".tmp-1", b[:len(b)/2], 0o600))
						case "after the disk":
							must(t, sshconn.ReplaceFile(path, b))
						}
						return true, over
					})
					saved := tab.tabs.SaveEdit(id, mine)
					idle(t, tab.tabs, id)
					srv.kill()
					if !dead.Load() {
						reached = false
						return
					}
					points++
					replaceFile = sshconn.ReplaceFile

					again, _ := restart(t, tab.tabs.EditsDir)
					onServer := content(t, file)
					all := again.tabs.Edits()
					if len(all) == 0 { // all was over, or the text never got to the disk and the page was told
						if onServer != mine && (saved.Code == "" || onServer != old) {
							t.Errorf("the edit is gone: %+v, %q", saved, onServer)
						}
						return
					}
					r, text := onDisk(t, again.tabs, id)
					e := editOf(t, again.tabs, id)
					if len(all) != 1 || e.State != EditKept || e.Tab != "" || e.Unreadable != "" || e.Name != "a.txt" || e.Path != file || text != mine {
						t.Errorf("%+v, %q", all, text)
					}
					if has := hashOf([]byte(onServer)); has != r.Baseline && (r.Sending == nil || has != r.Sending.Hash) {
						t.Errorf("the record doesn't know what the server has, %q: %+v", onServer, r)
					}
					adopt(t, again, id)
					if e := save(t, again.tabs, id, next); e.State != EditOpen || e.Reason != "" || content(t, file) != next {
						t.Errorf("%+v, %q", e, content(t, file))
					}
					again.tabs.CloseEdit(id, true)
					if left := tree(t, again.tabs.EditsDir); len(left) != 1 {
						t.Errorf("left %q", left)
					}
					if left := parts(t, dir); len(left) != 0 {
						t.Errorf("left on the server: %q", left)
					}
				})
			}
		}
	}
	if points < 60 {
		t.Errorf("only %d points were tried", points)
	}
}

// cutShort is what a Portty leaves that was killed in the middle of a save of dir/a.txt: its unfinished copy on the
// server, beside others that look the same, and the edit on this Mac.
func cutShort(t *testing.T) (dir, part, edits, id string) {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	must(t, err)
	write(t, filepath.Join(dir, "a.txt"), "one\n")
	tab, srv, f := opener(t, dir)
	id = openText(t, tab, f, "a.txt").Edit.ID
	srv.hold(reqWrite, "")
	if p := tab.tabs.SaveEdit(id, "mine\n"); p.Code != "" {
		t.Fatalf("%+v", p)
	}
	srv.waiting(t, 1)
	edits = filepath.Join(t.TempDir(), "edits")
	must(t, os.CopyFS(edits, os.DirFS(tab.tabs.EditsDir)))
	srv.kill()
	idle(t, tab.tabs, id)
	left := parts(t, dir)
	if len(left) != 1 {
		t.Fatalf("%q", left)
	}
	part = left[0]
	write(t, filepath.Join(dir, ".a.txt.0123456789abcdef.portty-part"), "somebody's\n")
	write(t, filepath.Join(dir, "sub", part), "somebody's\n")
	return dir, part, edits, id
}

// onlyOthers reports what of others' files is gone, or that the part isn't.
func onlyOthers(t *testing.T, dir, part string) {
	t.Helper()
	left := parts(t, dir)
	if want := []string{".a.txt.0123456789abcdef.portty-part", filepath.Join("sub", part)}; !slices.Equal(left, want) {
		t.Errorf("left %q, want %q", left, want)
	}
}

func TestEdits_PartAfterCrash(t *testing.T) {
	t.Parallel()
	const conn = "id:c1"
	left := func(t *testing.T, dir, part, when string) {
		t.Helper()
		if _, err := os.Lstat(filepath.Join(dir, part)); err != nil || len(parts(t, dir)) != 3 {
			t.Errorf("%s: %v, %q", when, err, parts(t, dir))
		}
	}

	t.Run("uploaded", func(t *testing.T) {
		t.Parallel()
		dir, part, edits, id := cutShort(t)
		tabs := started(t, edits)
		signIn(t, tabs, conn, "me@one:22", nil)
		left(t, dir, part, "nobody has asked for anything")
		tabs.UploadEdit(id)
		testutil.WaitFor(t, 10*time.Second, func() bool { return !listed(tabs, id) }, "still listed")
		if content(t, filepath.Join(dir, "a.txt")) != "mine\n" {
			t.Error("not uploaded")
		}
		onlyOthers(t, dir, part)
	})

	// It goes even when the upload then has a question.
	t.Run("changed on the server", func(t *testing.T) {
		t.Parallel()
		dir, part, edits, id := cutShort(t)
		write(t, filepath.Join(dir, "a.txt"), "theirs\n")
		tabs := started(t, edits)
		signIn(t, tabs, conn, "me@one:22", nil)
		tabs.UploadEdit(id)
		ofKind(t, idle(t, tabs, id), "changed")
		onlyOthers(t, dir, part)
		if r, text := onDisk(t, tabs, id); len(r.Parts) != 0 || text != "mine\n" {
			t.Errorf("%q, %q", r.Parts, text)
		}
	})

	t.Run("gone already", func(t *testing.T) {
		t.Parallel()
		dir, part, edits, id := cutShort(t)
		must(t, os.Remove(filepath.Join(dir, part)))
		tabs := started(t, edits)
		signIn(t, tabs, conn, "me@one:22", nil)
		tabs.UploadEdit(id)
		testutil.WaitFor(t, 10*time.Second, func() bool { return !listed(tabs, id) }, "still listed")
		onlyOthers(t, dir, part)
	})

	t.Run("can't be removed", func(t *testing.T) {
		t.Parallel()
		dir, part, edits, id := cutShort(t)
		tabs := started(t, edits)
		tab, srv := signIn(t, tabs, conn, "me@one:22", nil)
		adopt(t, tab, id)
		srv.hook(nth(reqRemove, 1, deny))
		if e := save(t, tabs, id, "newer\n"); e.State != EditOpen || content(t, filepath.Join(dir, "a.txt")) != "newer\n" {
			t.Errorf("%+v", e)
		}
		left(t, dir, part, "refused")
		if r, _ := onDisk(t, tabs, id); len(r.Parts) != 1 || string(r.Parts[0]) != filepath.Join(dir, part) {
			t.Errorf("%q", r.Parts)
		}
		if e := save(t, tabs, id, "newest\n"); e.State != EditOpen {
			t.Errorf("%+v", e)
		}
		onlyOthers(t, dir, part)
	})

	t.Run("another server", func(t *testing.T) {
		t.Parallel()
		dir, part, edits, id := cutShort(t)
		tabs := started(t, edits)
		tab, srv := signIn(t, tabs, conn, "me@two:22", nil)
		srv.hook(func(kind byte) verdict {
			if kind == reqRemove {
				t.Error("another server was asked to remove something")
			}
			return pass
		})
		tabs.UploadEdit(id)
		idle(t, tabs, id)
		if d := tabs.DiscardEdit(id); d.Problem != (Problem{}) || listed(tabs, id) {
			t.Errorf("%+v", d)
		}
		tab.queue.working.Wait()
		left(t, dir, part, "another server")
	})

	t.Run("discarded", func(t *testing.T) {
		t.Parallel()
		dir, part, edits, id := cutShort(t)
		tabs := started(t, edits)
		signIn(t, tabs, "id:c2", "me@two:22", nil)
		signIn(t, tabs, conn, "me@one:22", nil)
		if d := tabs.DiscardEdit(id); d.Problem != (Problem{}) || listed(tabs, id) {
			t.Errorf("%+v", d)
		}
		testutil.WaitFor(t, 10*time.Second, func() bool { return len(parts(t, dir)) == 2 }, "the unfinished copy is still there")
		onlyOthers(t, dir, part)
		if got := content(t, filepath.Join(dir, "a.txt")); got != "one\n" {
			t.Errorf("%q", got)
		}
	})

	t.Run("discarded without a connection", func(t *testing.T) {
		t.Parallel()
		dir, part, edits, id := cutShort(t)
		tabs := started(t, edits)
		if d := tabs.DiscardEdit(id); d.Problem != (Problem{}) || listed(tabs, id) {
			t.Errorf("%+v", d)
		}
		left(t, dir, part, "no connection")
	})

	// What isn't the name of an unfinished copy is never removed, whatever the record says; and one without the names is
	// as good as ever.
	t.Run("another record", func(t *testing.T) {
		t.Parallel()
		dir, part, edits, id := cutShort(t)
		rewrite(t, edits, id, func(r *record) {
			r.Parts = nil
			for _, bad := range []string{"a.txt", ".hidden", "", "/", "sub/../" + part} {
				write(t, filepath.Join(dir, ".hidden"), "x\n")
				r.Parts = append(r.Parts, []byte(dir+"/"+bad))
			}
			r.Parts = append(r.Parts, []byte(part))
		})
		tabs := started(t, edits)
		tab, srv := signIn(t, tabs, conn, "me@one:22", nil)
		srv.hook(func(kind byte) verdict {
			if kind == reqRemove {
				t.Error("something was removed")
			}
			return pass
		})
		adopt(t, tab, id)
		if e := save(t, tabs, id, "mine\n"); e.State != EditOpen || content(t, filepath.Join(dir, "a.txt")) != "mine\n" {
			t.Errorf("%+v", e)
		}
		left(t, dir, part, "not in the record")
		if r, _ := onDisk(t, tabs, id); len(r.Parts) != 0 {
			t.Errorf("%q", r.Parts)
		}
		if b := content(t, filepath.Join(edits, id, "edit.json")); strings.Contains(b, "parts") { // as an earlier build wrote it
			t.Error(b)
		}
	})
}

func TestEdits_Draft(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "a.txt")
	write(t, file, "one\n")
	tab, srv, f := opener(t, dir)
	tabs := tab.tabs
	id := openText(t, tab, f, "a.txt").Edit.ID
	asked := false
	srv.hook(func(byte) verdict { asked = true; return pass })
	draft := func(text string) Edit {
		t.Helper()
		if p := tabs.DraftEdit(id, text); p.Code != "" {
			t.Fatalf("%+v", p)
		}
		return editOf(t, tabs, id)
	}
	for _, text := range []string{"a", "ab", "abc"} {
		e := draft(text)
		if _, got := onDisk(t, tabs, id); got != text || e.State != EditEdited || e.Unsafe != "" {
			t.Errorf("%q, %+v", got, e)
		}
	}

	was := tree(t, tabs.EditsDir)
	if draft("abc"); !slices.Equal(tree(t, tabs.EditsDir), was) {
		t.Error("the same text was written again")
	}

	refusal := map[string]error{}
	disk(t, func(path string, _ []byte) (bool, error) { return false, refusal[filepath.Base(path)] })
	for _, name := range []string{"text", "edit.json"} {
		for err, why := range map[error]string{syscall.ENOSPC: "the disk is full", fs.ErrPermission: "you don't have permission"} {
			refusal[name] = &fs.PathError{Op: "write", Path: "/secret/x", Err: err}
			p := tabs.DraftEdit(id, "new "+name)
			if e := editOf(t, tabs, id); p.Reason != why || e.Unsafe != why || e.State != EditEdited {
				t.Errorf("%s: %+v, %+v", name, p, e)
			}
			if _, got := onDisk(t, tabs, id); got != "abc" {
				t.Errorf("%s: the last good copy is %q", name, got)
			}
			delete(refusal, name)
		}
	}
	if e := draft("abcd"); e.Unsafe != "" {
		t.Errorf("%+v", e)
	}
	must(t, os.RemoveAll(filepath.Join(tabs.EditsDir, id))) // by somebody else, while it is open
	draft("abcde")
	if r, got := onDisk(t, tabs, id); got != "abcde" || r.Baseline != hashOf([]byte("one\n")) {
		t.Errorf("%+v, %q", r, got)
	}
	if asked {
		t.Error("the server was asked")
	}
	srv.hook(nil)

	// The server takes the file, and then this Mac's disk refuses to note that: the file is saved.
	n := 0
	disk(t, func(path string, _ []byte) (bool, error) {
		if filepath.Base(path) != "edit.json" {
			return false, nil
		}
		if n++; n == 3 { // for the text, before the upload, after it
			return true, syscall.ENOSPC
		}
		return false, nil
	})
	e := save(t, tabs, id, "saved\n")
	if e.State != EditOpen || e.Reason != "" || e.Unsafe != "" || e.Saved == 0 || content(t, file) != "saved\n" {
		t.Errorf("%+v, %q", e, content(t, file))
	}
	if r, _ := onDisk(t, tabs, id); r.Sending == nil {
		t.Errorf("the disk took it: %+v", r)
	}
	if e := draft("other\n"); e.State != EditEdited {
		t.Errorf("%+v", e)
	}
	if e := draft("saved\n"); e.State != EditOpen { // the text that the server has
		t.Errorf("%+v", e)
	}
	tabs.CloseEdit(id, true)
	if left := tree(t, tabs.EditsDir); len(left) != 1 || len(tabs.Edits()) != 0 {
		t.Errorf("listed though it is on the server: %q, %+v", left, tabs.Edits())
	}
}

func TestEdits_OneAtATime(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	file := filepath.Join(dir, "a.txt")
	write(t, file, "one\n")
	tab, srv, f := opener(t, dir)
	id := openText(t, tab, f, "a.txt").Edit.ID
	parts := 0
	srv.mu.Lock()
	srv.on = func(kind byte) verdict {
		if kind == reqWrite {
			parts++
		}
		return pass
	}
	srv.mu.Unlock()
	srv.hold(reqWrite, "")
	if p := tab.tabs.SaveEdit(id, "two\n"); p.Code != "" {
		t.Fatalf("%+v", p)
	}
	srv.waiting(t, 1)
	for i := range 10 {
		if p := tab.tabs.SaveEdit(id, fmt.Sprintf("save %d\n", i)); p.Code != "" {
			t.Errorf("%+v", p)
		}
	}
	srv.hold(0xFF, "")
	srv.release(t, "")
	if e := idle(t, tab.tabs, id); e.State != EditOpen || content(t, file) != "save 9\n" {
		t.Errorf("%+v, %q", e, content(t, file))
	}
	srv.mu.Lock()
	defer srv.mu.Unlock()
	if parts != 1 { // and the one that was held
		t.Errorf("%d uploads more", parts)
	}
}

func TestEdits_Grown(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	file := filepath.Join(dir, "a.txt")
	write(t, file, "one\n")
	tab, srv, f := opener(t, dir)
	id := openText(t, tab, f, "a.txt").Edit.ID
	big := strings.Repeat("a line of text\n", 5_000_000/15)
	if e := save(t, tab.tabs, id, big); e.State != EditOpen || content(t, file) != big || e.Size != int64(len(big)) {
		t.Errorf("%s, %s", e.State, e.Reason)
	}
	was := snap(t, file)
	srv.hook(func(byte) verdict { t.Error("the server was asked"); return pass })
	huge := strings.Repeat("x", maxOpen+1)
	if e := save(t, tab.tabs, id, huge); e.State != EditFailed || e.Reason != "the file is now larger than 20 MB" || e.Unsafe != "" {
		t.Errorf("%s, %s, %s", e.State, e.Reason, e.Unsafe)
	}
	srv.hook(nil)
	if _, text := onDisk(t, tab.tabs, id); text != huge {
		t.Errorf("%d bytes on this Mac", len(text))
	}
	if snap(t, file) != was {
		t.Error("the server's file was touched")
	}
	if e := save(t, tab.tabs, id, huge[1:]); e.State != EditOpen {
		t.Errorf("%s, %s", e.State, e.Reason)
	}
}

func TestEdits_BadRecord(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	file := filepath.Join(dir, "a.txt")
	write(t, file, "one\n")
	tab, _, f := opener(t, dir)
	good := openText(t, tab, f, "a.txt").Edit.ID
	if p := tab.tabs.DraftEdit(good, "mine\n"); p.Code != "" {
		t.Fatalf("%+v", p)
	}
	edits := tab.tabs.EditsDir
	r, _ := onDisk(t, tab.tabs, good)
	id := 0
	// broken makes a copy of the edit and does something to it.
	broken := func(do func(dir string, r *record)) (name string) {
		id++
		name = fmt.Sprintf("%032x", id)
		at, r := filepath.Join(edits, name), r
		must(t, os.Mkdir(at, 0o700))
		put(t, filepath.Join(at, "text"), "mine\n", 0o600)
		do(at, &r)
		b, err := json.Marshal(r)
		must(t, err)
		if _, err := os.Lstat(filepath.Join(at, "edit.json")); os.IsNotExist(err) {
			put(t, filepath.Join(at, "edit.json"), string(b), 0o600)
		}
		return name
	}
	raw := func(text string) func(string, *record) {
		return func(dir string, _ *record) { put(t, filepath.Join(dir, "edit.json"), text, 0o600) }
	}
	whole := content(t, filepath.Join(edits, good, "edit.json"))
	bad := map[string]string{
		"cut":          broken(raw(whole[:len(whole)/2])),
		"empty":        broken(raw("")),
		"foreign":      broken(raw(`{"name": "x"}`)),
		"a list":       broken(raw(`[]`)),
		"no record":    broken(func(dir string, _ *record) { must(t, os.Symlink("nowhere", filepath.Join(dir, "edit.json"))) }),
		"a folder":     broken(func(dir string, _ *record) { must(t, os.Mkdir(filepath.Join(dir, "edit.json"), 0o700)) }),
		"newer":        broken(func(_ string, r *record) { r.Version++ }),
		"no server":    broken(func(_ string, r *record) { r.Server = "" }),
		"relative":     broken(func(_ string, r *record) { r.Path = []byte("a.txt") }),
		"no real path": broken(func(_ string, r *record) { r.Real = nil }),
		"baseline":     broken(func(_ string, r *record) { r.Baseline = "abc" }),
		"quiet":        broken(func(_ string, r *record) { r.Quiet = strings.Repeat("z", 64) }),
		"sending":      broken(func(_ string, r *record) { r.Sending = &sending{Hash: "../../x"} }),
		"no text":      broken(func(dir string, _ *record) { must(t, os.Remove(filepath.Join(dir, "text"))) }),
		"text is a link": broken(func(dir string, _ *record) {
			p := filepath.Join(dir, "text")
			must(t, os.Remove(p))
			must(t, os.Symlink(file, p))
		}),
	}
	bad["a file"] = strings.Repeat("a", 32)
	put(t, filepath.Join(edits, bad["a file"]), "x", 0o600)
	bad["a link"] = strings.Repeat("b", 32)
	must(t, os.Symlink(good, filepath.Join(edits, bad["a link"])))
	// Not Portty's: no word about them.
	put(t, filepath.Join(edits, ".DS_Store"), "x", 0o600)
	must(t, os.Mkdir(filepath.Join(edits, "notes"), 0o700))
	// What an interrupted write leaves is neither the text nor in the way.
	put(t, filepath.Join(edits, good, "text.tmp-123"), "not this", 0o600)
	put(t, filepath.Join(edits, good, "edit.json.tmp-4"), "{", 0o600)
	put(t, filepath.Join(edits, good, "sent.tmp-5"), "nor this", 0o600)

	was := tree(t, edits)
	again, srv := restart(t, edits)
	srv.hook(func(byte) verdict { t.Error("the server was asked"); return pass })
	all := again.tabs.Edits()
	if len(all) != len(bad)+1 {
		t.Errorf("%d edits, want %d", len(all), len(bad)+1)
	}
	for what, id := range bad {
		e := editOf(t, again.tabs, id)
		if e.State != EditKept || e.Unreadable == "" || strings.Contains(e.Unreadable, "/") {
			t.Errorf("%s: %+v", what, e)
		}
		if p, q := again.tabs.DraftEdit(id, "x"), again.tabs.SaveEdit(id, "x"); p.Code == "" || q.Code == "" {
			t.Errorf("%s was changed: %+v, %+v", what, p, q)
		}
		again.tabs.CloseEdit(id, false)
		adopt(t, again, id) // whoever tries all the same
		again.upload(again.tabs.edit(id))
		if e := idle(t, again.tabs, id); e.State != EditFailed || e.Reason != e.Unreadable {
			t.Errorf("%s was uploaded: %+v", what, e)
		}
		again.tabs.CloseEdit(id, false)
	}
	if e := editOf(t, again.tabs, bad["newer"]); e.Unreadable != "it was made by a newer version of Portty" {
		t.Errorf("%+v", e)
	}
	if e := editOf(t, again.tabs, bad["foreign"]); e.Name != "" || e.Path != "" {
		t.Errorf("%+v", e)
	}
	if e := editOf(t, again.tabs, good); e.State != EditKept || e.Unreadable != "" || e.Size != 5 || e.Key == "" || e.Conn != "id:c1" || e.Server != "h" {
		t.Errorf("%+v", e)
	}
	if now := tree(t, edits); !slices.Equal(now, was) {
		t.Errorf("before %q, after %q", was, now)
	}
	srv.hook(nil)
	adopt(t, again, good)
	if again.upload(again.tabs.edit(good)); idle(t, again.tabs, good).State != EditOpen || content(t, file) != "mine\n" {
		t.Errorf("%+v, %q", again.tabs.Edits(), content(t, file))
	}
	again.tabs.CloseEdit(good, true)
	if s := snap(t, filepath.Join(edits, good)); s != "nothing" {
		t.Errorf("the edit is on the server, and still there: %s", s)
	}

	// A folder that can't be read now is read later, and isn't taken for an empty one.
	locked, _ := restart(t, edits)
	must(t, os.Chmod(edits, 0))
	n := len(locked.tabs.Edits())
	must(t, os.Chmod(edits, 0o700))
	if m := len(locked.tabs.Edits()); n != 0 || m != len(bad) {
		t.Errorf("%d edits, then %d; want 0, then %d", n, m, len(bad))
	}

	// Nothing typed: these go without a word.
	broken(func(dir string, r *record) { r.Edited = 0; must(t, os.Remove(filepath.Join(dir, "text"))) })
	broken(func(dir string, _ *record) { put(t, filepath.Join(dir, "text"), "one\n", 0o600) })
	third, _ := restart(t, edits)
	if n := len(third.tabs.Edits()); n != len(bad) {
		t.Errorf("%d edits, want %d", n, len(bad))
	}
	if left, err := os.ReadDir(edits); err != nil || len(left) != len(bad)+2 {
		t.Errorf("%d in the folder, want %d", len(left), len(bad)+2)
	}
}

func TestEdits_LinkLost(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	file := filepath.Join(dir, "a.txt")
	write(t, file, "one\n")
	tab, srv, f := opener(t, dir)
	id := openText(t, tab, f, "a.txt").Edit.ID
	srv.hold(reqWrite, "")
	if p := tab.tabs.SaveEdit(id, "mine\n"); p.Code != "" {
		t.Fatalf("%+v", p)
	}
	srv.waiting(t, 1)
	srv.kill()
	tab.over(false, errLost)
	if e := idle(t, tab.tabs, id); e.State != EditFailed || e.Reason != "the connection was lost" || e.Unsafe != "" {
		t.Errorf("%+v", e)
	}
	if _, text := onDisk(t, tab.tabs, id); text != "mine\n" || content(t, file) != "one\n" || len(parts(t, dir)) != 1 {
		t.Errorf("%q here, %q there, %q", text, content(t, file), parts(t, dir))
	}
	other := startServer(t)
	other.remote.identity = "me@two:22"
	tab.up(other.remote, nil)
	tab.queue.working.Wait()
	if len(parts(t, dir)) != 1 {
		t.Error("another server was cleared up")
	}
	back := startServer(t)
	back.remote.identity = "me@one:22"
	tab.up(back.remote, nil)
	testutil.WaitFor(t, 10*time.Second, func() bool { return len(parts(t, dir)) == 0 }, "the unfinished copy is still there")
	if content(t, file) != "one\n" {
		t.Error("it was uploaded by itself, although it had failed for another reason since")
	}
	if e := save(t, tab.tabs, id, "mine\n"); e.State != EditOpen || content(t, file) != "mine\n" {
		t.Errorf("%+v, %q", e, content(t, file))
	}
}

func TestEdits_TabCloses(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		during func(t *testing.T, tab *Tab, srv *server)
		saved  bool
		part   int
	}{
		"the server answers at once": {func(t *testing.T, _ *Tab, srv *server) { srv.hold(0xFF, ""); srv.release(t, "") }, true, 0},
		"it answers late": {func(t *testing.T, tab *Tab, srv *server) {
			<-tab.saving.Done()
			srv.hold(0xFF, "")
			srv.release(t, "")
		}, false, 0},
		"it never answers": {func(*testing.T, *Tab, *server) {}, false, 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			file := filepath.Join(dir, "a.txt")
			write(t, file, "one\n")
			tab, srv, f := opener(t, dir)
			id := openText(t, tab, f, "a.txt").Edit.ID
			srv.hold(reqWrite, "")
			if p := tab.tabs.SaveEdit(id, "mine\n"); p.Code != "" {
				t.Fatalf("%+v", p)
			}
			srv.waiting(t, 1)
			context.AfterFunc(tab.ctx, srv.kill) // as ssh ends
			go c.during(t, tab, srv)
			start := time.Now()
			tab.tabs.Close(tab.ID)
			if took := time.Since(start); took > EndWithin+time.Second {
				t.Errorf("it took %v", took)
			}
			all := tab.tabs.Edits()
			if c.saved {
				if len(all) != 0 || content(t, file) != "mine\n" || len(tree(t, tab.tabs.EditsDir)) != 1 {
					t.Errorf("%+v, %q", all, content(t, file))
				}
				return
			}
			if len(all) != 1 || all[0].State != EditKept || all[0].Tab != "" || content(t, file) != "one\n" {
				t.Fatalf("%+v, %q", all, content(t, file))
			}
			if _, text := onDisk(t, tab.tabs, id); text != "mine\n" {
				t.Errorf("%q", text)
			}
			if left := parts(t, dir); len(left) != c.part {
				t.Errorf("left %q", left)
			}
		})
	}
}

// An editor can be closed although its newest text can't be kept, once the user agreed to that. What was kept before
// stays, and nothing says any more that something is about to be lost.
func TestEdits_CloseUnsafe(t *testing.T) { // it sets replaceFile
	dir := t.TempDir()
	for _, name := range []string{"a.txt", "b.txt", "c.txt"} {
		write(t, filepath.Join(dir, name), "one\n")
	}
	tab, _, f := opener(t, dir)
	ids := map[string]string{}
	for _, name := range []string{"a.txt", "b.txt", "c.txt"} {
		ids[name] = openText(t, tab, f, name).Edit.ID
		if name != "c.txt" {
			tab.tabs.DraftEdit(ids[name], "older\n")
		}
	}
	disk(t, func(string, []byte) (bool, error) { return false, errors.New("the disk is full") })
	for _, id := range ids {
		if p := tab.tabs.DraftEdit(id, "newest\n"); p.Code == "" || editOf(t, tab.tabs, id).Unsafe == "" {
			t.Errorf("%+v", p)
		}
	}
	tab.tabs.CloseEdit(ids["b.txt"], false) // Don't Save
	tab.tabs.Close(tab.ID)
	all := tab.tabs.Edits()
	if len(all) != 1 || all[0].ID != ids["a.txt"] || all[0].State != EditKept || all[0].Unsafe != "" {
		t.Fatalf("%+v", all)
	}
	if _, text := onDisk(t, tab.tabs, ids["a.txt"]); text != "older\n" {
		t.Errorf("%q", text)
	}
	if c := tab.tabs.CountEdits("", "", nil); c.Unsent != 1 || c.Unsafe != 0 {
		t.Errorf("%+v", c)
	}
	if left := inside(t, tab.tabs.EditsDir); len(left) != 1 {
		t.Errorf("%q", left)
	}
}

// This Mac's disk can hang while an edit is written, and the end of its tab waits no longer for that than for a server.
func TestEdits_DiskHangs(t *testing.T) { // it sets replaceFile
	dir := t.TempDir()
	write(t, filepath.Join(dir, "a.txt"), "one\n")
	tab, _, f := opener(t, dir)
	id := openText(t, tab, f, "a.txt").Edit.ID
	stuck, over, done := make(chan bool, 9), make(chan bool), make(chan Problem)
	disk(t, func(string, []byte) (bool, error) { stuck <- true; <-over; return false, nil })
	go func() { done <- tab.tabs.DraftEdit(id, "mine\n") }()
	<-stuck
	closed := make(chan bool)
	go func() { tab.tabs.Close(tab.ID); close(closed) }()
	select {
	case <-closed:
	case <-time.After(EndWithin + time.Second/2):
		t.Error("the end waits for the disk")
	}
	close(over)
	<-closed
	if p := <-done; p.Code != "" {
		t.Errorf("%+v", p)
	}
	testutil.WaitFor(t, 5*time.Second, func() bool { return editOf(t, tab.tabs, id).State == EditKept }, "not kept")
	if _, text := onDisk(t, tab.tabs, id); text != "mine\n" {
		t.Errorf("%q", text)
	}
}

// While an update is installed the upload that runs ends, and none begins: not the next one of the same edit, not
// one that waited behind it. When the install fails they go up.
func TestEdits_Install(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	for _, name := range []string{"a.txt", "b.txt"} {
		write(t, filepath.Join(dir, name), "one\n")
	}
	tab, srv, f := opener(t, dir)
	tabs := tab.tabs
	a, b := openText(t, tab, f, "a.txt").Edit.ID, openText(t, tab, f, "b.txt").Edit.ID
	srv.hold(reqWrite, "")
	for _, s := range [][2]string{{a, "first\n"}, {a, "second\n"}} {
		if p := tabs.SaveEdit(s[0], s[1]); p.Code != "" {
			t.Fatalf("%+v", p)
		}
		srv.waiting(t, 1) // the first text is on its way, else the upload would begin with the second
	}
	if n, edits, begun := tabs.BeginInstall(false); n != 0 || edits.Unsent != 1 || begun {
		t.Fatalf("%d, %+v, %v", n, edits, begun)
	}
	if _, edits, begun := tabs.BeginInstall(true); edits.Unsent != 1 || !begun {
		t.Fatalf("%+v, %v", edits, begun)
	}
	srv.hold(0xFF, "")
	srv.release(t, "")
	tab.queue.working.Wait()
	tabs.DraftEdit(b, "mine\n")
	tabs.CloseEdit(b, true)
	tabs.UploadEdit(b)
	tab.queue.working.Wait()
	for id, want := range map[string]string{a: "first\n", b: "one\n"} {
		if e := editOf(t, tabs, id); e.State != EditFailed || e.Reason != "Portty is about to restart for an update" {
			t.Errorf("%+v", e)
		}
		if got := content(t, filepath.Join(dir, map[string]string{a: "a.txt", b: "b.txt"}[id])); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
	tabs.EndInstall()
	testutil.WaitFor(t, 10*time.Second, func() bool { all := tabs.Edits(); return len(all) == 1 && all[0].State == EditOpen }, "they don't go on")
	if x, y := content(t, filepath.Join(dir, "a.txt")), content(t, filepath.Join(dir, "b.txt")); x != "second\n" || y != "mine\n" {
		t.Errorf("%q, %q", x, y)
	}

	// Without an install that ended, nothing begins by itself.
	if e := save(t, tabs, a, "third\n"); e.State != EditOpen {
		t.Errorf("%+v", e)
	}
	tabs.DraftEdit(a, "typed\n")
	tabs.EndInstall()
	tab.queue.working.Wait()
	if got := content(t, filepath.Join(dir, "a.txt")); got != "third\n" {
		t.Errorf("%q", got)
	}
}

// What was saved while the link was down goes up once it is back, and nothing else does.
func TestEdits_AfterReconnect(t *testing.T) {
	t.Parallel()
	type desk struct {
		*asker
		ids map[string]string
	}
	at := func(d desk, name string) string { return filepath.Join(d.dir, name) }
	// set is a tab with an editor for each name.
	set := func(t *testing.T, names ...string) desk {
		t.Helper()
		d := desk{&asker{dir: t.TempDir()}, map[string]string{}}
		for _, name := range names {
			write(t, at(d, name), "one\n")
		}
		var f Folder
		d.Tab, d.srv, f = opener(t, d.dir)
		for _, name := range names {
			d.ids[name] = openText(t, d.Tab, f, name).Edit.ID
		}
		d.id = d.ids[names[0]]
		return d
	}
	draft := func(t *testing.T, d desk, name, text string) {
		t.Helper()
		if p := d.tabs.DraftEdit(d.ids[name], text); p.Code != "" {
			t.Fatalf("%+v", p)
		}
	}
	state := func(t *testing.T, d desk, name, state, reason, there string) {
		t.Helper()
		if e := idle(t, d.tabs, d.ids[name]); e.State != state || e.Reason != reason || content(t, at(d, name)) != there {
			t.Errorf("%s: %+v, %q; want %s %q, %q", name, e, content(t, at(d, name)), state, reason, there)
		}
	}

	t.Run("one after the other", func(t *testing.T) {
		t.Parallel()
		d := set(t, "first", "second", "changed", "typed", "full", "cancelled", "asked")
		d.srv.onRequest(reqWrite, refuse, nil)
		d.srv.nothingFree()
		if e := save(t, d.tabs, d.ids["full"], "mine\n"); e.State != EditFailed || e.Reason != "the disk is full" {
			t.Errorf("%+v", e)
		}
		d.srv.hold(0xFF, "")
		for _, name := range []string{"cancelled", "asked"} {
			write(t, at(d, name), "theirs\n")
			q := *save(t, d.tabs, d.ids[name], "mine\n").Question
			if name == "cancelled" {
				d.tabs.AnswerEdit(d.ids[name], q.ID, "cancel")
			}
		}
		d.lose(t)
		for _, name := range []string{"first", "second", "changed"} {
			if e := save(t, d.tabs, d.ids[name], "mine\n"); e.State != EditFailed || e.Reason != errLost.Error() {
				t.Errorf("%s: %+v", name, e)
			}
		}
		draft(t, d, "first", "mine, and typed since\n") // never saved
		draft(t, d, "typed", "mine\n")
		write(t, at(d, "changed"), "theirs\n")

		var order []string
		next := startServer(t)
		next.remote.identity = "me@one:22"
		next.keep = func(packet []byte) bool {
			for name := range d.ids {
				if bytes.Contains(packet, []byte("/"+name)) && (len(order) == 0 || order[len(order)-1] != name) {
					order = append(order, name)
				}
			}
			return false
		}
		d.up(next.remote, nil)
		state(t, d, "first", EditEdited, "", "mine\n")
		state(t, d, "second", EditOpen, "", "mine\n")
		state(t, d, "changed", EditWaiting, "", "theirs\n")
		state(t, d, "asked", EditWaiting, "", "theirs\n")
		state(t, d, "typed", EditEdited, "", "one\n")
		state(t, d, "full", EditFailed, "the disk is full", "one\n")
		state(t, d, "cancelled", EditFailed, "you chose Cancel", "theirs\n")
		next.mu.Lock()
		defer next.mu.Unlock()
		if want := []string{"first", "second", "changed", "asked"}; !slices.Equal(order, want) {
			t.Errorf("asked about %q, want %q", order, want)
		}
	})

	t.Run("cut in the middle", func(t *testing.T) {
		t.Parallel()
		for _, still := range []bool{false, true} { // the old upload ends only when the new link is there
			d := set(t, "file")
			d.srv.hold(reqWrite, "")
			if p := d.tabs.SaveEdit(d.id, "mine\n"); p.Code != "" {
				t.Fatalf("%+v", p)
			}
			d.srv.waiting(t, 1)
			if !still {
				d.lose(t)
				state(t, d, "file", EditFailed, errLost.Error(), "one\n")
			}
			next := startServer(t)
			next.remote.identity = "me@one:22"
			d.up(next.remote, nil)
			d.srv.kill()
			state(t, d, "file", EditOpen, "", "mine\n")
		}
	})

	t.Run("to another server", func(t *testing.T) {
		t.Parallel()
		d := set(t, "first", "second")
		d.lose(t)
		save(t, d.tabs, d.ids["first"], "mine\n")
		save(t, d.tabs, d.ids["second"], "mine\n")
		other := startServer(t)
		other.remote.identity = "me@two:22"
		asked := false
		other.hook(func(byte) verdict { asked = true; return pass })
		d.up(other.remote, nil)
		for name := range d.ids {
			state(t, d, name, EditFailed, "this connection leads to another server now", "one\n")
		}
		if other.hook(nil); asked {
			t.Error("the other server was asked")
		}
		other.kill()
		d.over(false, errLost)
		d.again(t) // that failure waits for Upload Again
		for name := range d.ids {
			state(t, d, name, EditFailed, "this connection leads to another server now", "one\n")
		}
		if e := save(t, d.tabs, d.id, "mine\n"); e.State != EditOpen {
			t.Errorf("%+v", e)
		}
	})

	t.Run("taken back meanwhile", func(t *testing.T) {
		t.Parallel()
		d := set(t, "file")
		d.lose(t)
		save(t, d.tabs, d.id, "mine\n")
		if e := save(t, d.tabs, d.id, "one\n"); e.State != EditOpen {
			t.Errorf("%+v", e)
		}
		write(t, at(d, "file"), "theirs\n")
		d.again(t)
		state(t, d, "file", EditOpen, "", "theirs\n")
	})
}

// An editor that is closed with Keep for Later while its upload runs.
func TestEdits_KeepWhileUploading(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		newer  string
		theirs bool
		thrown bool // Don't Save was pressed before the page knew of the upload
	}{"nothing newer": {}, "newer text": {newer: "mine, newer\n"}, "it ends with a question": {theirs: true},
		"thrown away, and it ends well": {thrown: true}, "thrown away, and it ends with a question": {theirs: true, thrown: true}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newAsker(t, "a.txt", "one\n")
			a.srv.hold(reqWrite, "")
			if p := a.tabs.SaveEdit(a.id, "mine\n"); p.Code != "" {
				t.Fatalf("%+v", p)
			}
			a.srv.waiting(t, 1)
			if c.newer != "" {
				if p := a.tabs.DraftEdit(a.id, c.newer); p.Code != "" {
					t.Errorf("%+v", p)
				}
			}
			a.tabs.CloseEdit(a.id, !c.thrown)
			if e := editOf(t, a.tabs, a.id); e.State != EditUploading || e.Tab != "" {
				t.Errorf("%+v", e)
			}
			if c.theirs {
				write(t, a.file, "theirs\n")
			}
			a.srv.hold(0xFF, "")
			a.srv.release(t, "")
			a.queue.working.Wait()
			want, kept := "mine\n", c.newer
			if c.theirs {
				want, kept = "theirs\n", "mine\n"
			}
			if content(t, a.file) != want {
				t.Errorf("%q", content(t, a.file))
			}
			if kept == "" {
				if all := a.tabs.Edits(); len(all) != 0 || len(inside(t, a.tabs.EditsDir)) != 0 {
					t.Errorf("%+v", all)
				}
				return
			}
			if e := editOf(t, a.tabs, a.id); c.theirs {
				a.question(t, e) // which its row shows
			} else if e.State != EditKept || e.Question != nil {
				t.Errorf("%+v", e)
			}
			if _, text := onDisk(t, a.tabs, a.id); text != kept {
				t.Errorf("%q", text)
			}
		})
	}
}

func TestEdits_CloseClean(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	file := filepath.Join(dir, "a.txt")
	write(t, file, "one\n")
	tab, srv, f := opener(t, dir)
	tabs := tab.tabs
	left := func() int { return len(tree(t, tabs.EditsDir)) - 1 }

	id := openText(t, tab, f, "a.txt").Edit.ID
	tabs.CloseEdit(id, true)
	if left() != 0 || len(tabs.Edits()) != 0 {
		t.Errorf("%d, %+v", left(), tabs.Edits())
	}
	id = openText(t, tab, f, "a.txt").Edit.ID
	save(t, tabs, id, "two\n")
	tabs.CloseEdit(id, true)
	if left() != 0 || len(tabs.Edits()) != 0 {
		t.Errorf("after a save: %d, %+v", left(), tabs.Edits())
	}

	// The last step wasn't answered, and then the change was taken back: the server may have it, so
	// the text it had before may be only here.
	id = openText(t, tab, f, "a.txt").Edit.ID
	srv.hook(loseSwap())
	if e := save(t, tabs, id, "three\n"); e.State != EditFailed || content(t, file) != "three\n" {
		t.Errorf("%+v, %q", e, content(t, file))
	}
	if p := tabs.DraftEdit(id, "two\n"); p.Code != "" {
		t.Errorf("%+v", p)
	}
	tabs.CloseEdit(id, true)
	if e := editOf(t, tabs, id); e.State != EditKept || left() == 0 {
		t.Errorf("%+v", e)
	}
	if _, text := onDisk(t, tabs, id); text != "two\n" {
		t.Errorf("%q", text)
	}
	again, _ := restart(t, tabs.EditsDir)
	if e := editOf(t, again.tabs, id); e.State != EditKept {
		t.Errorf("%+v", e)
	}
}

// A file that the user may not write to is only shown, and nothing of it is on this Mac's disk.
func TestEdits_ReadOnly(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	file := filepath.Join(dir, "a.txt")
	write(t, file, "one\n")
	must(t, os.Symlink("a.txt", filepath.Join(dir, "link")))
	must(t, os.Chmod(file, 0o444)) // its folder would allow to replace it
	tab, srv, f := opener(t, dir)
	tabs := tab.tabs
	was := snap(t, file)
	for _, name := range []string{"a.txt", "link"} {
		o := openText(t, tab, f, name)
		e := *o.Edit
		if !e.ReadOnly || e.State != EditOpen || e.Name != name || e.Path != filepath.Join(dir, name) || e.Server != "h" || e.Tab != tab.ID || e.Key != o.Key || o.Text != "one\n" {
			t.Errorf("%+v", o)
		}
		asked := false
		srv.hook(func(byte) verdict { asked = true; return pass })
		for _, call := range []func(string, string) Problem{tabs.SaveEdit, tabs.DraftEdit} {
			if p := call(e.ID, "mine\n"); p.Code == "" {
				t.Error("no problem")
			}
		}
		tabs.CloseEdit(e.ID, true)
		if srv.hook(nil); asked {
			t.Error("the server was asked")
		}
	}
	if _, err := os.Stat(tabs.EditsDir); !errors.Is(err, fs.ErrNotExist) || len(tabs.Edits()) != 0 || snap(t, file) != was {
		t.Errorf("%v, %+v, %s", err, tabs.Edits(), snap(t, file))
	}

	// Changed since, and now they may: opening it again shows that.
	must(t, os.Chmod(file, 0o644))
	write(t, file, "two\n")
	o := openText(t, tab, f, "a.txt")
	if o.Edit.ReadOnly || o.Text != "two\n" {
		t.Errorf("%+v", o)
	}
	if e := save(t, tabs, o.Edit.ID, "mine\n"); e.State != EditOpen || content(t, file) != "mine\n" {
		t.Errorf("%+v, %q", e, content(t, file))
	}

	// No answer isn't a no.
	other := filepath.Join(dir, "b.txt")
	write(t, other, "one\n")
	f = goServer(t, tab, Where{Typed: dir})
	opens := 0
	srv.hook(func(kind byte) verdict {
		if kind == reqOpen {
			if opens++; opens == 2 {
				return lose
			}
		}
		return pass
	})
	if o := tab.Open(f.ID, find(t, f, "b.txt").ID, "open"); o.Problem.Reason != errLost.Error() || o.Edit != nil {
		t.Errorf("%+v", o)
	}
}

func TestEdits_RightTakenAway(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	file := filepath.Join(dir, "a.txt")
	write(t, file, "one\n")
	tab, _, f := opener(t, dir)
	tabs := tab.tabs
	id := openText(t, tab, f, "a.txt").Edit.ID
	must(t, os.Chmod(file, 0o444))
	was := snap(t, file)
	if e := save(t, tabs, id, "mine\n"); e.State != EditFailed || e.Reason != "you don't have permission" || e.ReadOnly || snap(t, file) != was || len(parts(t, dir)) != 0 {
		t.Errorf("%+v, %s", e, snap(t, file))
	}
	if p := tabs.DraftEdit(id, "mine, and more\n"); p.Code != "" {
		t.Errorf("%+v", p)
	}
	if _, text := onDisk(t, tabs, id); text != "mine, and more\n" || editOf(t, tabs, id).State != EditFailed {
		t.Errorf("%q, %+v", text, tabs.Edits())
	}
	must(t, os.Chmod(file, 0o640))
	if e := save(t, tabs, id, "mine, and more\n"); e.State != EditOpen || e.Reason != "" || content(t, file) != "mine, and more\n" {
		t.Errorf("%+v, %q", e, content(t, file))
	}
}
