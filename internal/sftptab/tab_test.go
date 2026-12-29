package sftptab

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/scottkw/portty/internal/sshconn"
)

// hooked is a side whose reads a test can take over.
type hooked struct {
	side
	list_     func(dir string) ([]fs.FileInfo, bool, error)
	readlink_ func(path string) (string, error)
}

func (h hooked) list(dir string) ([]fs.FileInfo, bool, error) {
	if h.list_ != nil {
		return h.list_(dir)
	}
	return h.side.list(dir)
}

func (h hooked) readlink(path string) (string, error) {
	if h.readlink_ != nil {
		return h.readlink_(path)
	}
	return h.side.readlink(path)
}

func newTabs(t *testing.T) *Tabs {
	t.Helper()
	return &Tabs{File: filepath.Join(t.TempDir(), "sftp-folders.json")}
}

func openTab(t *testing.T, home string) *Tab {
	t.Helper()
	tabs := newTabs(t)
	t.Cleanup(tabs.CloseAll)
	return tabs.Open(sshconn.Target{Host: "h"}, "id:c1", home)
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// goTo opens a folder and fails the test when it can't.
func goTo(t *testing.T, tab *Tab, w Where) Folder {
	t.Helper()
	f, p := tab.Go(Mac, w)
	if p.Code != "" {
		t.Fatalf("Go(%+v): %+v", w, p)
	}
	return f
}

func find(t *testing.T, f Folder, name string) Item {
	t.Helper()
	for _, i := range f.Items {
		if i.Name == name {
			return i
		}
	}
	t.Fatalf("no %q in %+v", name, f.Items)
	return Item{}
}

func TestFolder_Home(t *testing.T) {
	home := t.TempDir()
	write(t, filepath.Join(home, "a.txt"), "hello")
	write(t, filepath.Join(home, "dir", "x"), "")
	at := time.Unix(1_700_000_000, 0)
	if err := os.Chtimes(filepath.Join(home, "a.txt"), at, at); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(home, "a.txt"), 0o640|fs.ModeSetgid); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("dir", filepath.Join(home, "link")); err != nil {
		t.Fatal(err)
	}

	f := goTo(t, openTab(t, home), Where{})
	if f.Path != "~" || f.Name != filepath.Base(home) || f.ID == 0 || f.More || f.Unusable != 0 || f.Select != 0 || f.Missing != "" || len(f.Items) != 3 {
		t.Errorf("folder %+v", f)
	}
	a := find(t, f, "a.txt")
	if a.ID == 0 || a.Kind != "file" || a.Size != 5 || a.Time != at.Unix() || a.Mode != 0o2640 || !a.Exact {
		t.Errorf("a.txt = %+v", a)
	}
	if d := find(t, f, "dir"); d.Kind != "folder" {
		t.Errorf("dir = %+v", d)
	}
	if l := find(t, f, "link"); l.Kind != "link" {
		t.Errorf("link = %+v", l)
	}
}

func TestFolder_IDsStay(t *testing.T) {
	home := t.TempDir()
	write(t, filepath.Join(home, "stays"), "")
	write(t, filepath.Join(home, "goes", "x"), "")
	tab := openTab(t, home)
	before := goTo(t, tab, Where{})
	if err := os.RemoveAll(filepath.Join(home, "goes")); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(home, "new"), "")

	after := goTo(t, tab, Where{Folder: before.ID})
	if after.ID != before.ID || find(t, after, "stays").ID != find(t, before, "stays").ID {
		t.Errorf("before %+v, after %+v", before, after)
	}
	gone := find(t, before, "goes").ID
	if id := find(t, after, "new").ID; id == gone || id == find(t, after, "stays").ID {
		t.Errorf("new has the ID %d", id)
	}
	if _, p := tab.Go(Mac, Where{Folder: after.ID, Item: gone}); p.Code != "failed" || p.Reason != "it's no longer there" {
		t.Errorf("the removed item: %+v", p)
	}
}

func TestFolder_StuckReadDoesNotBlock(t *testing.T) {
	home := t.TempDir()
	write(t, filepath.Join(home, "stuck", "x"), "")
	write(t, filepath.Join(home, "fine", "y"), "")
	tabs := newTabs(t)
	tab := tabs.Open(sshconn.Target{Host: "h"}, "id:c1", home)
	release, reading := make(chan struct{}), make(chan struct{}, 2)
	t.Cleanup(func() { close(release) })
	real := tab.mac.side
	tab.mac.side = hooked{side: real, list_: func(dir string) ([]fs.FileInfo, bool, error) {
		if filepath.Base(dir) == "stuck" {
			reading <- struct{}{}
			<-release
		}
		return real.list(dir)
	}}
	f := goTo(t, tab, Where{})

	stuck := make(chan Problem, 2)
	goStuck := func(w Where) {
		_, p := tab.Go(Mac, w)
		stuck <- p
	}
	answer := func() {
		t.Helper()
		select {
		case p := <-stuck:
			if p.Code != "cancelled" {
				t.Errorf("the stuck read: %+v", p)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("the stuck read still holds its call")
		}
	}
	go goStuck(Where{Folder: f.ID, Item: find(t, f, "stuck").ID})
	<-reading
	if got := goTo(t, tab, Where{Folder: f.ID, Item: find(t, f, "fine").ID}); got.Path != "~/fine" {
		t.Errorf("the other folder: %+v", got)
	}
	answer()

	go goStuck(Where{Typed: "~/stuck"})
	<-reading
	tabs.Close(tab.ID)
	answer()
	if tabs.Get(tab.ID) != nil {
		t.Error("the tab is still there")
	}
	if _, p := tab.Go(Mac, Where{}); p.Code != "cancelled" {
		t.Errorf("after closing: %+v", p)
	}
}

func TestFolder_TenThousand(t *testing.T) {
	home := t.TempDir()
	for i := range 10_000 {
		if err := os.WriteFile(filepath.Join(home, fmt.Sprintf("f%d", i)), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	tab := openTab(t, home)
	f := goTo(t, tab, Where{})
	if len(f.Items) != 10_000 || f.More {
		t.Errorf("%d items, more %v", len(f.Items), f.More)
	}
	write(t, filepath.Join(home, "one more"), "")
	if f = goTo(t, tab, Where{Folder: f.ID}); len(f.Items) != 10_000 || !f.More {
		t.Errorf("with one more: %d items, more %v", len(f.Items), f.More)
	}
}

func TestFolder_Where(t *testing.T) {
	home := t.TempDir()
	write(t, filepath.Join(home, "Sites", "shop", "index.html"), "x")
	write(t, filepath.Join(home, "notes.txt"), "x")
	tab := openTab(t, home)
	root := goTo(t, tab, Where{})
	if root.Select != 0 {
		t.Errorf("a new tab selects %d", root.Select)
	}
	sites := goTo(t, tab, Where{Folder: root.ID, Item: find(t, root, "Sites").ID})
	if sites.Path != "~/Sites" || sites.Name != "Sites" || sites.Select != 0 || len(sites.Items) != 1 {
		t.Errorf("Sites = %+v", sites)
	}

	up := goTo(t, tab, Where{Folder: sites.ID, Up: true})
	if up.Path != "~" || up.Select != find(t, up, "Sites").ID {
		t.Errorf("up = %+v", up)
	}
	if root, usr := goTo(t, tab, Where{Typed: "/"}), goTo(t, tab, Where{Typed: "/usr"}); root.Up != "" || usr.Up != "/" || sites.Up != up.Name || up.Name == "" {
		t.Errorf("above / is %q, above /usr %q, above Sites %q", root.Up, usr.Up, sites.Up)
	}

	for typed, want := range map[string]struct{ path, sel string }{
		filepath.Join(home, "Sites"): {"~/Sites", ""},
		"~":                          {"~", ""},
		"~/":                         {"~", ""},
		"~/Sites/shop":               {"~/Sites/shop", ""},
		"~/Sites/shop/":              {"~/Sites/shop", ""},
		"Sites/shop":                 {"~/Sites/shop", ""},
		"./Sites/../Sites":           {"~/Sites", ""},
		"~/notes.txt":                {"~", "notes.txt"},
		"Sites/shop/index.html":      {"~/Sites/shop", "index.html"},
		filepath.Dir(home):           {filepath.Dir(home), ""},
	} {
		base := goTo(t, tab, Where{Typed: "~"})
		f := goTo(t, tab, Where{Folder: base.ID, Typed: typed})
		sel := ""
		if f.Select != 0 {
			for _, i := range f.Items {
				if i.ID == f.Select {
					sel = i.Name
				}
			}
		}
		if f.Path != want.path || sel != want.sel {
			t.Errorf("typed %q: %s, selected %q", typed, f.Path, sel)
		}
	}

	base := goTo(t, tab, Where{Typed: "~"})
	for _, typed := range []string{"~/nope", "nope", "/nope at all", "~/notes.txt/x", "~nobody"} {
		if _, p := tab.Go(Mac, Where{Folder: base.ID, Typed: typed}); p.Code != "no_folder" || p.Name != typed {
			t.Errorf("typed %q: %+v", typed, p)
		}
	}
	// The pane still has the folder it showed.
	if again := goTo(t, tab, Where{Folder: base.ID}); again.ID != base.ID {
		t.Errorf("after the misses: %+v", again)
	}

	top := goTo(t, tab, Where{Typed: "/"})
	if stays := goTo(t, tab, Where{Folder: top.ID, Up: true}); stays.Path != "/" || stays.Name != "/" || stays.ID != top.ID || stays.Select != 0 {
		t.Errorf("up at / = %q, selected %d", stays.Path, stays.Select)
	}

	// macOS opens a folder by another spelling of its name; the row is still found.
	if info, err := os.Stat(filepath.Join(home, "SITES")); err == nil && info.IsDir() {
		other := goTo(t, tab, Where{Typed: "~/SITES"})
		if f := goTo(t, tab, Where{Folder: other.ID, Up: true}); f.Select != find(t, f, "Sites").ID {
			t.Errorf("up from the other spelling selects %d", f.Select)
		}
	}
}

func TestFolder_Links(t *testing.T) {
	home := t.TempDir()
	write(t, filepath.Join(home, "far", "away", "x"), "")
	write(t, filepath.Join(home, "file"), "")
	for name, target := range map[string]string{"dirlink": "far/away", "filelink": "file", "broken": "no\nwhere", "loop": "loop"} {
		if err := os.Symlink(target, filepath.Join(home, name)); err != nil {
			t.Fatal(err)
		}
	}
	tab := openTab(t, home)
	var asked []string
	real := tab.mac.side
	tab.mac.side = hooked{side: real, readlink_: func(path string) (string, error) {
		asked = append(asked, filepath.Base(path))
		return real.readlink(path)
	}}
	root := goTo(t, tab, Where{})
	id := func(name string) int { return find(t, root, name).ID }

	in := goTo(t, tab, Where{Folder: root.ID, Item: id("dirlink")})
	if in.Path != "~/dirlink" || len(in.Items) != 1 {
		t.Errorf("through the link: %+v", in)
	}
	if up := goTo(t, tab, Where{Folder: in.ID, Up: true}); up.Path != "~" || up.Select != id("dirlink") {
		t.Errorf("up from the link: %+v", up)
	}
	if f := goTo(t, tab, Where{Folder: root.ID, Item: id("filelink")}); f.ID != root.ID || f.Select != id("filelink") {
		t.Errorf("a link to a file: %+v", f)
	}
	for _, name := range []string{"broken", "loop"} {
		if _, p := tab.Go(Mac, Where{Folder: root.ID, Item: id(name)}); p.Code != "broken_link" || p.Name != name {
			t.Errorf("%s: %+v", name, p)
		}
	}
	if _, p := tab.Go(Mac, Where{Typed: "~/broken"}); p.Code != "broken_link" || p.Name != "broken" {
		t.Errorf("typed: %+v", p)
	}

	if len(asked) != 0 {
		t.Errorf("targets read without being asked for: %v", asked)
	}
	got := tab.LinkTargets(Mac, root.ID, []int{id("dirlink"), id("broken"), id("file"), 999})
	if want := map[int]string{id("dirlink"): "far/away", id("broken"): `no\nwhere`}; !reflect.DeepEqual(got, want) {
		t.Errorf("targets %v, want %v", got, want)
	}
	if want := []string{"dirlink", "broken"}; !reflect.DeepEqual(asked, want) {
		t.Errorf("read the targets of %v", asked)
	}
}

func TestFolder_Problems(t *testing.T) {
	home := t.TempDir()
	write(t, filepath.Join(home, "shut", "x"), "")
	write(t, filepath.Join(home, "goes", "x"), "")
	write(t, filepath.Join(home, "Documents", "x"), "")
	shut := filepath.Join(home, "shut")
	if err := os.Chmod(shut, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(shut, 0o700) })
	tab := openTab(t, home)
	root := goTo(t, tab, Where{})
	open := func(name string) (Folder, Problem) {
		return tab.Go(Mac, Where{Folder: root.ID, Item: find(t, root, name).ID})
	}

	if _, p := open("shut"); p != (Problem{Code: "failed", Reason: "you don't have permission", Name: "shut"}) {
		t.Errorf("no permission: %+v", p)
	}
	if again := goTo(t, tab, Where{Folder: root.ID}); again.ID != root.ID {
		t.Errorf("the old folder: %+v", again)
	}

	goes, _ := open("goes")
	if err := os.RemoveAll(filepath.Join(home, "goes")); err != nil {
		t.Fatal(err)
	}
	if f := goTo(t, tab, Where{Folder: goes.ID}); f.Path != "~" || f.Missing != "~/goes" {
		t.Errorf("the folder on show is gone: %+v", f)
	}
	if f := goTo(t, tab, Where{Typed: "~"}); f.Missing != "" {
		t.Errorf("still says missing: %+v", f)
	}

	real := tab.mac.side
	tab.mac.side = hooked{side: real, list_: func(dir string) ([]fs.FileInfo, bool, error) {
		if filepath.Base(dir) == "Documents" {
			return nil, false, &fs.PathError{Op: "open", Path: dir, Err: syscall.EPERM}
		}
		return real.list(dir)
	}}
	if _, p := open("Documents"); p.Code != "private" || p.Name != "Documents" {
		t.Errorf("macOS refuses: %+v", p)
	}

	// Not even home opens: the reason has no path in it.
	tab.mac.side = hooked{side: real, list_: func(dir string) ([]fs.FileInfo, bool, error) {
		return nil, false, &fs.PathError{Op: "open", Path: dir, Err: syscall.EIO}
	}}
	if _, p := tab.Go(Mac, Where{}); p.Code != "failed" || p.Reason != "input/output error" {
		t.Errorf("home: %+v", p)
	}
}

func TestLastFolders(t *testing.T) {
	home := t.TempDir()
	write(t, filepath.Join(home, "Sites", "x"), "")
	write(t, filepath.Join(home, "other", "x"), "")
	tabs := newTabs(t)
	t.Cleanup(tabs.CloseAll)
	target := sshconn.Target{Host: "h"}
	first := tabs.Open(target, "id:c1", home)
	goTo(t, first, Where{})
	goTo(t, first, Where{Typed: "~/Sites"})

	info, err := os.Stat(tabs.File)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", info.Mode())
	}
	if f := goTo(t, tabs.Open(target, "id:c1", home), Where{}); f.Path != "~/Sites" || f.Missing != "" {
		t.Errorf("a second tab starts in %+v", f)
	}
	if f := goTo(t, tabs.Open(target, "alias:c1", home), Where{}); f.Path != "~" {
		t.Errorf("another server starts in %q", f.Path)
	}
	// It survives the app.
	later := &Tabs{File: tabs.File}
	t.Cleanup(later.CloseAll)
	if f := goTo(t, later.Open(target, "id:c1", home), Where{}); f.Path != "~/Sites" {
		t.Errorf("after a restart: %q", f.Path)
	}

	// A re-read of the folder on show changes nothing on disk.
	before, _ := os.Stat(tabs.File)
	goTo(t, first, Where{Folder: goTo(t, first, Where{Typed: "~/Sites"}).ID})
	if after, _ := os.Stat(tabs.File); !os.SameFile(before, after) {
		t.Error("written again for the same folder")
	}

	if err := os.RemoveAll(filepath.Join(home, "Sites")); err != nil {
		t.Fatal(err)
	}
	if f := goTo(t, tabs.Open(target, "id:c1", home), Where{}); f.Path != "~" || f.Missing != "" {
		t.Errorf("the remembered folder is gone: %+v", f)
	}

	goTo(t, first, Where{Typed: "~/other"})
	tabs.Forget("id:c1")
	saved := func() string {
		b, err := os.ReadFile(tabs.File)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	if s := saved(); strings.Contains(s, "id:c1") || !strings.Contains(s, "alias:c1") {
		t.Errorf("after Forget: %s", s)
	}
	// Its tab is still open, and doesn't bring the entry back.
	goTo(t, first, Where{Typed: "~"})
	if s := saved(); strings.Contains(s, "id:c1") {
		t.Errorf("the open tab wrote it again: %s", s)
	}

	// A path that isn't text can't be kept in the file, so it isn't.
	tab := tabs.Open(target, "id:c2", home)
	goTo(t, tab, Where{Typed: "~/other"})
	tab.remember(Mac, home+"/caf\xE9")
	if f := goTo(t, tabs.Open(target, "id:c2", home), Where{}); f.Path != "~/other" {
		t.Errorf("starts in %q", f.Path)
	}

	// A file nobody can read starts at home and is written anew.
	if err := os.WriteFile(tabs.File, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	if f := goTo(t, tabs.Open(target, "id:c2", home), Where{}); f.Path != "~" {
		t.Errorf("broken file: %q", f.Path)
	}
}

func TestCopyPaths(t *testing.T) {
	home := t.TempDir()
	write(t, filepath.Join(home, "a b.txt"), "")
	write(t, filepath.Join(home, "c"), "")
	write(t, filepath.Join(home, "line\nbreak", "in it"), "")
	tab := openTab(t, home)
	f := goTo(t, tab, Where{})
	a, c, odd := find(t, f, "a b.txt").ID, find(t, f, "c").ID, find(t, f, `line\nbreak`)
	if odd.Exact {
		t.Errorf("%+v", odd)
	}

	if got, err := tab.Paths(Mac, f.ID, []int{c, a}); err != nil || got != filepath.Join(home, "c")+"\n"+filepath.Join(home, "a b.txt") {
		t.Errorf("Paths = %q, %v", got, err)
	}
	if got, err := tab.Paths(Mac, f.ID, []int{a, odd.ID}); err == nil || got != "" {
		t.Errorf("a name that isn't exact: %q, %v", got, err)
	}
	if got, err := tab.Paths(Mac, f.ID, []int{a, 999}); err == nil || got != "" {
		t.Errorf("an item that is gone: %q, %v", got, err)
	}
	// The folder's own name counts too: pasted, its line break would run a command.
	in := goTo(t, tab, Where{Folder: f.ID, Item: odd.ID})
	if got, err := tab.Paths(Mac, in.ID, []int{find(t, in, "in it").ID}); err == nil || got != "" {
		t.Errorf("inside it: %q, %v", got, err)
	}
}
