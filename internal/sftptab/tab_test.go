package sftptab

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/scottkw/portty/internal/sshconn"
)

// hooked is a side whose folder reads a test can take over.
type hooked struct {
	side
	list_ func(dir string) ([]fs.FileInfo, bool, error)
}

func (h hooked) list(dir string) ([]fs.FileInfo, bool, error) { return h.list_(dir) }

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
	tab.mac.side = hooked{real, func(dir string) ([]fs.FileInfo, bool, error) {
		if filepath.Base(dir) == "stuck" {
			reading <- struct{}{}
			<-release
		}
		return real.list(dir)
	}}
	f := goTo(t, tab, Where{})

	stuck := make(chan Problem, 2)
	goStuck := func() {
		_, p := tab.Go(Mac, Where{Folder: f.ID, Item: find(t, f, "stuck").ID})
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
	go goStuck()
	<-reading
	if got := goTo(t, tab, Where{Folder: f.ID, Item: find(t, f, "fine").ID}); got.Path != "~/fine" {
		t.Errorf("the other folder: %+v", got)
	}
	answer()

	f = goTo(t, tab, Where{})
	go goStuck()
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
