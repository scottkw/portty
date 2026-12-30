package sftptab

// Phase 30 (SFTP-04, SFTP-07): the Trash on the Mac, and counting and deleting on the
// server. What really deletes works in the test's own temporary folder, which is the
// server's home, over the pipe of write_test.go. The folders that must stay are asked
// about only on a realm: it exists nowhere, and only notes what it is told to remove.

import (
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pkg/sftp"

	"github.com/scottkw/portty/internal/sshconn"
)

// More requests, see write_test.go.
const (
	reqRmdir    = 15
	reqRealpath = 16
)

func TestTrash(t *testing.T) {
	t.Parallel()
	refusal := errors.New("macOS says no")
	for name, c := range map[string]struct {
		items   []string
		refuse  map[string]error // by name
		gone    []string         // before the call
		problem Problem
		failed  int
		left    []string
	}{
		"one":               {items: []string{"a"}, left: []string{"b=2", "docs/", "docs/in=3", "link>docs"}},
		"several":           {items: []string{"a", "docs"}, left: []string{"b=2", "link>docs"}},
		"a link":            {items: []string{"link"}, left: []string{"a=1", "b=2", "docs/", "docs/in=3"}},
		"one refused":       {items: []string{"docs"}, refuse: map[string]error{"docs": refusal}, problem: Problem{"failed", "macOS says no", "docs"}, failed: 1, left: []string{"a=1", "b=2", "docs/", "docs/in=3", "link>docs"}},
		"part refused":      {items: []string{"a", "b", "docs"}, refuse: map[string]error{"b": refusal}, problem: Problem{"failed", "macOS says no", "b"}, failed: 1, left: []string{"b=2", "link>docs"}},
		"no Trash":          {items: []string{"a"}, refuse: map[string]error{"a": ErrNoTrash}, problem: Problem{"no_trash", "this disk has no Trash", "a"}, failed: 1, left: []string{"a=1", "b=2", "docs/", "docs/in=3", "link>docs"}},
		"several, no Trash": {items: []string{"a", "b"}, refuse: map[string]error{"a": ErrNoTrash, "b": ErrNoTrash}, problem: Problem{"no_trash", "this disk has no Trash", "a"}, failed: 2, left: []string{"a=1", "b=2", "docs/", "docs/in=3", "link>docs"}},
		"gone":              {items: []string{"a", "b"}, gone: []string{"a"}, problem: Problem{"failed", notThere, "a"}, failed: 1, left: []string{"docs/", "docs/in=3", "link>docs"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := newBench(t, Mac)
			bin := t.TempDir()
			plant(t, b.dir, "a=1", "b=2", "docs/in=3", "link>docs")
			b.show(t, "")
			var ids []int
			var want []string
			for _, item := range c.items {
				ids = append(ids, find(t, b.on, item).ID)
				if !slices.Contains(c.gone, item) {
					want = append(want, b.at(item))
				}
			}
			for _, item := range c.gone {
				must(t, os.Remove(b.at(item)))
			}
			// The last of several that went waits, and the pane shows the others gone before that.
			waits := name == "several" || name == "part refused"
			var got []string
			changed := b.tab.Trash(b.on.ID, ids, func(at string, last bool) error {
				got = append(got, at)
				if want := waits && len(got) == len(ids); last != want || (b.tab.State().MacGot == 1) != want {
					t.Errorf("%s: last is %v, want %v, and the pane read again %d times", at, last, want, b.tab.State().MacGot)
				}
				if err := c.refuse[filepath.Base(at)]; err != nil {
					return err
				}
				return os.Rename(at, filepath.Join(bin, filepath.Base(at)))
			})
			if changed != (Changed{Problem: c.problem, Failed: c.failed}) {
				t.Errorf("%+v", changed)
			}
			// The link by its own path, and nothing that is gone.
			if !slices.Equal(got, want) {
				t.Errorf("given %q, want %q", got, want)
			}
			has(t, b.dir, c.left...)
		})
	}
	t.Run("only what is on show", func(t *testing.T) {
		t.Parallel()
		b := newBench(t, Mac)
		plant(t, b.dir, "a=1")
		b.show(t, "")
		for what, c := range map[string]Changed{
			"an unknown item":   b.tab.Trash(b.on.ID, []int{find(t, b.on, "a").ID, 99_999}, nil),
			"an unknown folder": b.tab.Trash(99_999, []int{find(t, b.on, "a").ID}, nil),
		} {
			if c.Problem.Code != "failed" || c.Problem.Reason != notThere {
				t.Errorf("%s: %+v", what, c)
			}
		}
		has(t, b.dir, "a=1")
	})
}

// ids are the items with these names in the folder on show.
func (b *bench) ids(t *testing.T, names ...string) (ids []int) {
	t.Helper()
	for _, name := range names {
		ids = append(ids, find(t, b.on, name).ID)
	}
	return ids
}

// ask opens the question about items of the folder on show.
func (b *bench) ask(t *testing.T, names ...string) Count {
	t.Helper()
	c, p := b.tab.CountDelete(b.on.ID, b.ids(t, names...))
	if p.Code != "" || c.ID == 0 {
		t.Fatalf("%+v, %+v", c, p)
	}
	return c
}

// counted waits for the end of the count of the open question.
func (d *desk) counted(t *testing.T) Count {
	t.Helper()
	d.until(t, "counted", func() bool { c := d.tab.State().Count; return c != nil && c.Done })
	return *d.tab.State().Count
}

// erase asks about items, answers yes, and waits for the end.
func (b *bench) erase(t *testing.T, names ...string) Row {
	t.Helper()
	b.ask(t, names...)
	b.press(t)
	b.over(t)
	return b.erased(t)
}

// press answers the open question with yes, once it is counted.
func (d *desk) press(t *testing.T) {
	t.Helper()
	if p := d.tab.DeleteItems(d.counted(t).ID); p.Code != "" {
		t.Fatalf("%+v", p)
	}
	if c := d.tab.State().Count; c != nil {
		t.Errorf("the question is still open: %+v", c)
	}
}

// erased is the newest delete.
func (d *desk) erased(t *testing.T) (found Row) {
	t.Helper()
	for _, r := range d.tab.Transfers(0, 100) {
		if r.Kind == RowDelete {
			found = r
		}
	}
	if found.ID == 0 {
		t.Fatal("no delete")
	}
	return found
}

func TestCount(t *testing.T) {
	t.Parallel()
	tree := []string{"docs/a=1", "docs/.hidden=2", "docs/.git/x=3", "docs/sub/deep/y=4", "docs/link>../elsewhere", "docs/sub/broken>nowhere",
		"docs/pipe|", "elsewhere/one=1", "elsewhere/two=2", "empty/", "file=5", "toDir>elsewhere", "caf\u00e9/z=6"}
	for name, c := range map[string]struct {
		items []string
		want  Count
	}{
		// a, .hidden, .git, x, sub, deep, y, link, broken, pipe
		"a folder":      {[]string{"docs"}, Count{Items: 10, Links: true, Of: 1, Kind: "folder", Folders: true, Path: "docs"}},
		"without links": {[]string{"elsewhere"}, Count{Items: 2, Of: 1, Kind: "folder", Folders: true, Path: "elsewhere"}},
		"an empty one":  {[]string{"empty"}, Count{Of: 1, Kind: "folder", Folders: true, Path: "empty"}},
		"a file":        {[]string{"file"}, Count{Of: 1, Kind: "file", Path: "file"}},
		"a link":        {[]string{"toDir"}, Count{Links: true, Of: 1, Kind: "link", Path: "toDir"}},
		"several": {[]string{"docs", "empty", "elsewhere", "file", "toDir", "caf\u00e9"},
			Count{Items: 13, Links: true, Of: 6, Folders: true}},
		"several files": {[]string{"file", "toDir"}, Count{Links: true, Of: 2}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := newBench(t, Server)
			plant(t, b.dir, tree...)
			b.show(t, "")
			b.ask(t, c.items...)
			got := b.counted(t)
			c.want.ID, c.want.Done = got.ID, true
			c.want.Path, _ = shown(path.Join(b.dir, c.want.Path))
			c.want.Names = c.items[:min(5, len(c.items))]
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("%+v, want %+v", got, c.want)
			}
			has(t, b.dir, append([]string{"docs/", "docs/.git/", "docs/sub/", "docs/sub/deep/", "elsewhere/", "caf\u00e9/"}, tree...)...)
		})
	}
	t.Run("progress and Stop", func(t *testing.T) {
		t.Parallel()
		b := newBench(t, Server)
		plant(t, b.dir, "docs/a=1", "docs/sub/b=2", "docs/sub/c=3")
		b.show(t, "")
		b.srv.hold(reqOpendir, "sub")
		id := b.ask(t, "docs").ID
		b.kept(t, b.srv, 1)
		b.tab.tick(time.Unix(1e9, 0))
		if c := b.tab.State().Count; c == nil || c.ID != id || c.Items != 2 || c.Done || c.Reason != "" {
			t.Errorf("%+v", c)
		}
		if p := b.tab.DeleteItems(id); p.Code == "" {
			t.Error("a delete before the count was done")
		}
		b.tab.StopDelete(id + 1)
		if b.tab.State().Count == nil {
			t.Error("another ID closed the question")
		}
		b.tab.StopDelete(id)
		if c := b.tab.State().Count; c != nil {
			t.Errorf("%+v", c)
		}
		b.srv.hold(reqOpendir, "nothing")
		b.srv.release(t, "sub")
		b.tab.queue.working.Wait()
		if c := b.tab.State().Count; c != nil {
			t.Errorf("it came back: %+v", c)
		}
		if p := b.tab.DeleteItems(id); p.Code == "" || b.tab.State().Transfers.Rows != 0 {
			t.Error("a stopped question started a delete")
		}
		has(t, b.dir, "docs/", "docs/a=1", "docs/sub/", "docs/sub/b=2", "docs/sub/c=3")
	})
	t.Run("a folder that can't be read", func(t *testing.T) {
		t.Parallel()
		b := newBench(t, Server)
		loosen(t, b.dir)
		plant(t, b.dir, "docs/a=1", "docs/shut/b=2", "docs/sub/c=3", "shut/d=4")
		must(t, os.Chmod(b.at("docs/shut"), 0))
		must(t, os.Chmod(b.at("shut"), 0))
		b.show(t, "")
		for item, items := range map[string]int{"docs": 4, "shut": 0} { // a, shut, sub, c
			b.ask(t, item)
			if c := b.counted(t); c.Items != items || c.Reason != noPermission {
				t.Errorf("%s: %+v", item, c)
			}
		}
		// Not even for a moment is it done and says nothing.
		b.mu.Lock()
		defer b.mu.Unlock()
		for _, s := range b.told {
			if s.Count != nil && s.Count.Done && s.Count.Reason == "" {
				t.Errorf("%+v", s.Count)
			}
		}
	})
	t.Run("a new question ends the one before", func(t *testing.T) {
		t.Parallel()
		b := newBench(t, Server)
		plant(t, b.dir, "docs/a=1", "file=2")
		b.show(t, "")
		b.srv.hold(reqOpendir, "docs")
		first := b.ask(t, "docs").ID
		b.kept(t, b.srv, 1)
		second := b.ask(t, "file").ID
		b.srv.hold(reqOpendir, "nothing")
		b.srv.release(t, "docs")
		b.tab.queue.working.Wait()
		if c := b.counted(t); first == second || c.ID != second || c.Path != b.at("file") {
			t.Errorf("%+v", c)
		}
		if p := b.tab.DeleteItems(first); p.Code == "" {
			t.Error("the first one started a delete")
		}
		has(t, b.dir, "docs/", "docs/a=1", "file=2")
	})
	t.Run("the link goes", func(t *testing.T) {
		t.Parallel()
		b := newBench(t, Server)
		plant(t, b.dir, "docs/a=1")
		b.show(t, "")
		b.srv.hold(reqOpendir, "docs")
		b.ask(t, "docs")
		b.kept(t, b.srv, 1)
		b.lose()
		if c := b.tab.State().Count; c != nil {
			t.Errorf("%+v", c)
		}
		if _, p := b.tab.CountDelete(b.on.ID, b.ids(t, "docs")); p.Reason != lostLink {
			t.Errorf("%+v", p)
		}
	})
}

func TestDelete_Tree(t *testing.T) {
	t.Parallel()
	b := newBench(t, Server)
	outside := t.TempDir()
	plant(t, outside, "keep=k", "dir/keep=k")
	plant(t, b.dir, "docs/a=1", "docs/.hidden=2", "docs/sub/deep/b=3", "docs/sub/empty/", "docs/pipe|", "docs/two\nlines=4", "docs/sub/c 3=5",
		"docs/inside>../stay", "docs/sub/toFile>../../stay/file", "docs/out>"+outside+"/dir", "docs/outFile>"+outside+"/keep", "docs/broken>nowhere",
		"stay/file=6", "docs2/x=7", "alone=8", "more/y=9")
	b.show(t, "")
	r := b.erase(t, "docs")
	// 14 inside, and the folder itself.
	if r.State != RowDone || r.Name != "docs" || r.From != b.at("docs") || r.Of != 1 || r.Files != 15 || r.FilesDone != 15 || r.Failed != 0 || r.Retry {
		t.Errorf("%+v", r)
	}
	left := []string{"stay/", "stay/file=6", "docs2/", "docs2/x=7"}
	has(t, b.dir, append([]string{"alone=8", "more/", "more/y=9"}, left...)...)
	has(t, outside, "keep=k", "dir/", "dir/keep=k")

	// The pane reads again, and several items are one row.
	b.tab.tick(time.Unix(1e9, 0))
	if s := b.tab.State(); s.ServerGot != 1 {
		t.Errorf("the pane was told %d times", s.ServerGot)
	}
	b.again(t, 0)
	if r = b.erase(t, "more", "alone"); r.State != RowDone || r.Name != "" || r.From != b.dir || r.Of != 2 || r.Files != 3 || r.FilesDone != 3 {
		t.Errorf("%+v", r)
	}
	has(t, b.dir, left...)

	// A folder that is shown through a link: the real one's items go, and the link stays.
	plant(t, b.dir, "way>stay", "stay/sub/z=1")
	b.show(t, "way")
	if r = b.erase(t, "sub"); r.State != RowDone || r.Files != 2 {
		t.Errorf("%+v", r)
	}
	has(t, b.dir, append(left, "way>stay")...)
}

func TestDelete_LinkItself(t *testing.T) {
	t.Parallel()
	b := newBench(t, Server)
	plant(t, b.dir, "docs/a=1", "file=2", "toDir>docs", "toFile>file", "broken>nowhere", "home>.")
	b.show(t, "")
	left := []string{"docs/", "docs/a=1", "file=2", "toDir>docs", "toFile>file", "broken>nowhere", "home>."}
	for _, name := range []string{"toDir", "toFile", "broken", "home"} {
		if r := b.erase(t, name); r.State != RowDone || r.Files != 1 || r.FilesDone != 1 {
			t.Errorf("%s: %+v", name, r)
		}
		left = slices.DeleteFunc(left, func(line string) bool { return strings.HasPrefix(line, name+">") })
		has(t, b.dir, left...)
	}
}

func TestDelete_LinkSwappedIn(t *testing.T) {
	t.Parallel()
	elsewhere := []string{"other/", "other/a=o", "other/sub/", "other/sub/b=o"}
	start := func(t *testing.T) *bench {
		b := newBench(t, Server)
		plant(t, b.dir, "docs/a=1", "docs/sub/b=2", "other/a=o", "other/sub/b=o")
		b.show(t, "")
		return b
	}
	// swap makes at a link to elsewhere; what was there is called moved.
	swap := func(t *testing.T, b *bench, at, to string) {
		t.Helper()
		must(t, os.Rename(b.at(at), b.at("moved")))
		must(t, os.Symlink(to, b.at(at)))
	}
	t.Run("the item itself", func(t *testing.T) {
		t.Parallel()
		b := start(t)
		b.ask(t, "docs")
		b.counted(t)
		swap(t, b, "docs", "other")
		b.press(t)
		b.over(t)
		if r := b.erased(t); r.State != RowDone || r.Files != 1 {
			t.Errorf("%+v", r)
		}
		has(t, b.dir, append(elsewhere, "moved/", "moved/a=1", "moved/sub/", "moved/sub/b=2")...)
	})
	t.Run("in it, before the delete reads", func(t *testing.T) {
		t.Parallel()
		b := start(t)
		b.ask(t, "docs")
		b.counted(t)
		swap(t, b, "docs/sub", "../other/sub")
		b.press(t)
		b.over(t)
		if r := b.erased(t); r.State != RowDone || r.Files != 3 {
			t.Errorf("%+v", r)
		}
		has(t, b.dir, append(elsewhere, "moved/", "moved/b=2")...)
	})
	t.Run("in it, after the delete has read", func(t *testing.T) {
		t.Parallel()
		b := start(t)
		plant(t, b.dir, "docs/sub/deep/c=3", "other/sub/deep/c=o")
		b.ask(t, "docs")
		b.srv.hold(reqRemove, "") // the deepest one comes first
		b.press(t)
		b.kept(t, b.srv, 1)
		swap(t, b, "docs/sub", "../other/sub")
		b.srv.hold(reqRemove, "nothing")
		b.srv.release(t, "deep/c")
		b.over(t)
		r := b.erased(t)
		if r.State != RowPartly && r.State != RowFailed {
			t.Errorf("%+v", r)
		}
		// The request that was on its way went through the link: SFTP has no better one. All later ones didn't.
		left := grown(t, b.dir, false)
		for _, line := range []string{"other/a=o", "other/sub/", "other/sub/b=o", "other/sub/deep/", "docs/sub>../other/sub", "moved/b=2", "moved/deep/c=3"} {
			if !slices.Contains(left, line) {
				t.Errorf("%q is gone: %q", line, left)
			}
		}
	})
	t.Run("the folder on show", func(t *testing.T) {
		t.Parallel()
		b := start(t)
		b.show(t, "docs")
		b.ask(t, "sub", "a")
		b.counted(t)
		swap(t, b, "docs", "other")
		b.press(t)
		b.over(t)
		if r := b.erased(t); r.State != RowFailed || r.Reason != "something else has the name by now" || r.FilesDone != 0 {
			t.Errorf("%+v", r)
		}
		has(t, b.dir, append(elsewhere, "docs>other", "moved/", "moved/a=1", "moved/sub/", "moved/sub/b=2")...)
	})
	// The question spoke of a file, not of all that a folder has.
	t.Run("a folder in place of a file, and the other way round", func(t *testing.T) {
		t.Parallel()
		b := start(t)
		plant(t, b.dir, "file=1")
		b.show(t, "")
		b.ask(t, "file", "docs")
		b.counted(t)
		must(t, os.Rename(b.at("file"), b.at("moved")))
		must(t, os.Rename(b.at("docs"), b.at("file")))
		must(t, os.Rename(b.at("moved"), b.at("docs")))
		b.press(t)
		b.over(t)
		if r := b.erased(t); r.State != RowFailed || r.Failed != 2 {
			t.Errorf("%+v", r)
		}
		has(t, b.dir, append(elsewhere, "docs=1", "file/", "file/a=1", "file/sub/", "file/sub/b=2")...)
	})
}

// realm is a server whose tree exists only here. What it is told to remove it only
// notes, and nothing it is asked touches a disk.
type realm struct {
	mu      sync.Mutex
	home    string
	tree    map[string]string // by full path: "folder" with anything after it for another one, "file", or ">" and the target
	folds   bool              // other capitals are the same name, and it answers with those it was asked with
	mute    bool              // it can't give a real path
	okay    string            // it answers this LSTAT or STAT, method and path, with OK and nothing else
	stuck   string            // it can't remove this
	removed []string
}

// find is what p names, and its path, links in it resolved; the last one only with follow.
func (r *realm) find(p string, follow bool) (at, is string, err error) {
	at, is = "/", "folder"
	parts := strings.FieldsFunc(p, func(c rune) bool { return c == '/' })
	for i, part := range parts {
		next, found := path.Join(at, part), ""
		for name, kind := range r.tree {
			if name == next || r.folds && strings.EqualFold(name, next) {
				found = kind
			}
		}
		if found == "" {
			return "", "", os.ErrNotExist
		}
		if to, link := strings.CutPrefix(found, ">"); link && (follow || i < len(parts)-1) {
			if !path.IsAbs(to) {
				to = path.Join(at, to)
			}
			if next, found, err = r.find(to, true); err != nil {
				return "", "", err
			}
		}
		at, is = next, found
	}
	return at, is, nil
}

func (r *realm) info(name, is string) fs.FileInfo {
	mode := fs.FileMode(0o644)
	switch {
	case strings.HasPrefix(is, "folder"):
		mode = fs.ModeDir | 0o755
	case strings.HasPrefix(is, ">"):
		mode = fs.ModeSymlink | 0o777
	}
	return leaf{claimed{name, mode}, len(is)}
}

func (r *realm) RealPath(p string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.mute {
		return "", errors.New("no real paths here")
	}
	if p == "." {
		return r.home, nil
	}
	at, _, err := r.find(p, true)
	return at, err
}

func (r *realm) Readlink(p string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, is, err := r.find(p, false)
	return strings.TrimPrefix(is, ">"), err
}

func (r *realm) Lstat(q *sftp.Request) (sftp.ListerAt, error) { return r.look(q, false) }

func (r *realm) look(q *sftp.Request, follow bool) (sftp.ListerAt, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, is, err := r.find(q.Filepath, follow)
	if r.okay == q.Method+" "+q.Filepath {
		err = sftp.ErrSSHFxOk
	}
	if err != nil {
		return nil, err
	}
	return lying{items: []fs.FileInfo{r.info(path.Base(q.Filepath), is)}}, nil
}

func (r *realm) Filelist(q *sftp.Request) (sftp.ListerAt, error) {
	if q.Method != "List" {
		return r.look(q, true)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	dir, _, err := r.find(q.Filepath, true)
	if err != nil {
		return nil, err
	}
	var all []fs.FileInfo
	for _, name := range slices.Sorted(maps.Keys(r.tree)) {
		if up := path.Dir(name); up == dir || r.folds && strings.EqualFold(up, dir) {
			all = append(all, r.info(path.Base(name), r.tree[name]))
		}
	}
	return lying{items: all}, nil
}

func (r *realm) Filecmd(q *sftp.Request) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.removed = append(r.removed, q.Method+" "+q.Filepath)
	switch {
	case r.stuck != q.Filepath:
		return nil
	case q.Method == "Remove":
		return os.ErrPermission
	}
	return errors.New("not a folder")
}

func (r *realm) serve(c io.ReadWriteCloser) {
	_ = sftp.NewRequestServer(c, sftp.Handlers{FileCmd: r, FileList: r}).Serve()
}

func (r *realm) told() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.removed)
}

func TestDelete_Refused(t *testing.T) {
	t.Parallel()
	tree := map[string]string{
		"/Users": "folder", "/Users/me": "folder of mine", "/Users/me/docs": "folder", "/Users/me/docs/a": "file", "/Users/me2": "folder", "/Users/m": "folder",
		"/way": ">/Users", "/Users/myhome": ">me", "/top": ">/",
		"/other": "folder", "/other/me": "folder of another", "/other/Users": "folder that is no other's",
		// The same folders by another way that is no link, as macOS has them below /System/Volumes/Data.
		"/Data": "folder", "/Data/Users": "folder", "/Data/Users/me": "folder of mine",
		"/file": "file",
	}
	no := func(string) []string { return nil }
	alone := func(at string) []string { return []string{"Rmdir " + at} }
	for name, c := range map[string]struct {
		realm *realm
		show  string
		items []string
		want  func(at string) []string // what it is told to remove; no: refused
	}{
		"the home folder":                     {&realm{home: "/Users/me"}, "/Users", []string{"me"}, no},
		"a folder above it":                   {&realm{home: "/Users/me"}, "/", []string{"Users"}, no},
		"among others":                        {&realm{home: "/Users/me"}, "/Users", []string{"m", "me", "me2"}, no},
		"through a link":                      {&realm{home: "/Users/me"}, "/way", []string{"me"}, no},
		"above it, through a link":            {&realm{home: "/Users/me"}, "/top", []string{"Users"}, no},
		"with a slash at the end":             {&realm{home: "/Users/me/"}, "/Users/", []string{"me"}, no},
		"in other capitals":                   {&realm{home: "/Users/me", folds: true}, "/USERS", []string{"me"}, no},
		"the server's home in other capitals": {&realm{home: "/users/ME", folds: true}, "/Users", []string{"me"}, no},
		"by another way":                      {&realm{home: "/Users/me"}, "/Data/Users", []string{"me"}, no},
		"above it, by another way":            {&realm{home: "/Users/me"}, "/Data", []string{"Users"}, no},
		"beside it":                           {&realm{home: "/Users/me"}, "/Users", []string{"me2"}, alone},
		"with the beginning of its name":      {&realm{home: "/Users/me"}, "/Users", []string{"m"}, alone},
		"in it":                               {&realm{home: "/Users/me"}, "/Users/me", []string{"docs"}, func(string) []string { return []string{"Remove /Users/me/docs/a", "Rmdir /Users/me/docs"} }},
		"another one with its name":           {&realm{home: "/Users/me"}, "/other", []string{"me"}, alone},
		"another one named as one above it":   {&realm{home: "/Users/me"}, "/other", []string{"Users"}, alone},
		"a link to it":                        {&realm{home: "/Users/me"}, "/Users", []string{"myhome"}, func(at string) []string { return []string{"Remove " + at} }},
		"where the home folder is the top":    {&realm{home: "/"}, "/Users", []string{"me2"}, alone},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c.realm.tree = tree
			d := fakeDesk(t, true, c.realm.serve)
			f := goServer(t, d.tab, Where{Typed: c.show})
			var ids []int
			for _, item := range c.items {
				ids = append(ids, find(t, f, item).ID)
			}
			_, p := d.tab.CountDelete(f.ID, ids)
			want := c.want(path.Join(c.show, c.items[0]))
			if want == nil {
				if p.Code != "home_folder" || d.tab.State().Count != nil {
					t.Errorf("%+v, %+v", p, d.tab.State().Count)
				}
			} else {
				if p.Code != "" {
					t.Fatalf("%+v", p)
				}
				d.press(t)
				d.over(t)
				if r := d.erased(t); r.State != RowDone {
					t.Errorf("%+v", r)
				}
			}
			if got := c.realm.told(); !slices.Equal(got, want) {
				t.Errorf("told %q, want %q", got, want)
			}
		})
	}

	// A folder that shows it once more somewhere inside goes, but for that.
	t.Run("somewhere inside", func(t *testing.T) {
		t.Parallel()
		r := &realm{home: "/Users/me", tree: map[string]string{
			"/Users": "folder", "/Users/me": "folder of mine", "/Users/me/a": "file", "/vol": "folder", "/vol/b": "file", "/vol/x": "folder",
			"/vol/x/me": "folder of mine", "/vol/x/me/a": "file", "/vol/y": "folder", "/vol/y/me": "folder of another", "/vol/y/me/a": "file",
		}}
		d := fakeDesk(t, true, r.serve)
		f := goServer(t, d.tab, Where{Typed: "/"})
		if _, p := d.tab.CountDelete(f.ID, []int{find(t, f, "vol").ID}); p.Code != "" {
			t.Fatalf("%+v", p)
		}
		if c := d.counted(t); c.Items != 6 || c.Reason != errHome.Error() {
			t.Errorf("%+v", c)
		}
		d.press(t)
		d.over(t)
		if row := d.erased(t); row.State != RowPartly || row.Failed != 3 || !slices.Contains(d.tab.Details(row.ID).Failed, Detail{"x/me", errHome.Error()}) {
			t.Errorf("%+v", row)
		}
		if got, want := r.told(), []string{"Remove /vol/y/me/a", "Rmdir /vol/y/me", "Rmdir /vol/y", "Remove /vol/b"}; !slices.Equal(got, want) {
			t.Errorf("told %q, want %q", got, want)
		}
	})

	// Where the server doesn't say which folder is the home folder, or this one, none goes.
	for name, c := range map[string]struct {
		realm  *realm
		reason string
	}{
		"no real paths":          {&realm{home: "/Users/me"}, "the server said “no real paths here”"},
		"a home behind a link":   {&realm{home: "/way/me"}, "the server doesn't say where the folder really is"},
		"a home that isn't told": {&realm{home: ""}, "the server doesn't say where the folder really is"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c.realm.tree = tree
			d := fakeDesk(t, true, c.realm.serve)
			f := goServer(t, d.tab, Where{Typed: "/other"})
			c.realm.mu.Lock()
			c.realm.mute = name == "no real paths"
			c.realm.mu.Unlock()
			_, p := d.tab.CountDelete(f.ID, []int{find(t, f, "me").ID})
			if p.Code != "failed" || p.Reason != c.reason {
				t.Errorf("%+v", p)
			}
			if got := c.realm.told(); got != nil {
				t.Errorf("told %q", got)
			}
		})
	}

	// It is asked again right before the delete.
	t.Run("the home folder since the question", func(t *testing.T) {
		t.Parallel()
		r := &realm{home: "/Users/me", tree: tree}
		d := fakeDesk(t, true, r.serve)
		f := goServer(t, d.tab, Where{Typed: "/Users"})
		if _, p := d.tab.CountDelete(f.ID, []int{find(t, f, "me2").ID}); p.Code != "" {
			t.Fatalf("%+v", p)
		}
		d.counted(t)
		r.mu.Lock()
		r.home = "/Users/me2"
		r.mu.Unlock()
		d.press(t)
		d.over(t)
		if row := d.erased(t); row.State != RowFailed || row.Reason != "it's your home folder, or your home folder is in it" {
			t.Errorf("%+v", row)
		}
		if got := r.told(); got != nil {
			t.Errorf("told %q", got)
		}
	})

	// OK instead of what was asked for is no answer: the library makes nil of it.
	for name, c := range map[string]struct {
		okay, stuck, show string
		items             []string
		asks              bool // the question is refused already
		want              []string
	}{
		"OK for the item":         {okay: "Lstat /file", show: "/", items: []string{"file", "other"}, want: []string{"Rmdir /other/me", "Rmdir /other/Users", "Rmdir /other"}},
		"OK for a name like home": {okay: "Lstat /other/me", show: "/other", items: []string{"me"}, asks: true},
		"OK after a refusal":      {okay: "Stat /file", stuck: "/file", show: "/", items: []string{"file", "other"}, want: []string{"Rmdir /other/me", "Rmdir /other/Users", "Rmdir /other", "Remove /file", "Rmdir /file"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := &realm{home: "/Users/me", tree: tree, stuck: c.stuck}
			d := fakeDesk(t, true, r.serve)
			f := goServer(t, d.tab, Where{Typed: c.show})
			var ids []int
			for _, item := range c.items {
				ids = append(ids, find(t, f, item).ID)
			}
			r.mu.Lock()
			r.okay = c.okay
			r.mu.Unlock()
			_, p := d.tab.CountDelete(f.ID, ids)
			if c.asks {
				if p.Code != "failed" || p.Reason != errAnswer.Error() {
					t.Errorf("%+v", p)
				}
			} else {
				d.press(t)
				d.over(t)
				row := d.erased(t)
				if failed := d.tab.Details(row.ID).Failed; row.State != RowPartly || row.Failed != 1 || len(failed) != 1 || failed[0].Reason != errAnswer.Error() {
					t.Errorf("%+v, %+v", row, failed)
				}
			}
			if got := r.told(); !slices.Equal(got, c.want) {
				t.Errorf("told %q, want %q", got, c.want)
			}
		})
	}

	// Names that lead out of a folder: /, . and .. are never deleted, and what has them stays.
	t.Run("names that lead away", func(t *testing.T) {
		t.Parallel()
		var told realm
		evil := forest(func(dir string) []fs.FileInfo {
			switch dir {
			case "/":
				return []fs.FileInfo{aFolder("T"), aFolder("/"), aFolder("."), aFolder(".."), aFolder("")}
			case "/T":
				return []fs.FileInfo{aFolder("/"), aFolder(".."), aFolder("."), aFile(dir, "../x"), aFile(dir, "ok")}
			}
			return nil
		})
		d := fakeDesk(t, true, func(c io.ReadWriteCloser) {
			_ = sftp.NewRequestServer(c, sftp.Handlers{FileCmd: &told, FileList: evil}).Serve()
		})
		f := goServer(t, d.tab, Where{Typed: "/"})
		if len(f.Items) != 1 {
			t.Errorf("%+v", f.Items)
		}
		if _, p := d.tab.CountDelete(f.ID, []int{0}); p.Code == "" {
			t.Error("item 0 was asked about")
		}
		if _, p := d.tab.CountDelete(f.ID, nil); p.Code == "" {
			t.Error("nothing was asked about")
		}
		if _, p := d.tab.CountDelete(f.ID, []int{find(t, f, "T").ID}); p.Code != "" {
			t.Fatalf("%+v", p)
		}
		if c := d.counted(t); c.Reason != "the name can't be used" {
			t.Errorf("%+v", c)
		}
		d.press(t)
		d.over(t)
		if r := d.erased(t); r.State != RowPartly || r.FilesDone != 2 {
			t.Errorf("%+v", r)
		}
		// Of a path the library takes the last name, which is one in this folder.
		if got := told.told(); !slices.Equal(got, []string{"Remove /T/ok", "Remove /T/x"}) {
			t.Errorf("told %q", got)
		}
	})
}

func TestDelete_Row(t *testing.T) {
	t.Parallel()
	t.Run("progress and Cancel", func(t *testing.T) {
		t.Parallel()
		b := newBench(t, Server)
		plant(t, b.dir, "docs/a=1", "docs/sub/b=2", "docs/sub/deep/c=3")
		b.show(t, "")
		b.ask(t, "docs")
		b.srv.hold(reqRemove, "/b")
		b.press(t)
		b.kept(t, b.srv, 1) // c and deep are gone
		b.tab.tick(time.Unix(1e9, 0))
		if r := b.erased(t); r.State != RowRunning || r.Reading || r.Files != 6 || r.FilesDone != 2 || r.Failed != 0 {
			t.Errorf("%+v", r)
		}
		if s := b.tab.State(); s.Transfers.Unfinished != 1 || b.tab.tabs.Unfinished() != 1 {
			t.Errorf("%+v", s.Transfers)
		}
		b.tab.CancelTransfers([]int{b.erased(t).ID})
		if r := b.erased(t); r.State != RowCancelling {
			t.Errorf("%+v", r)
		}
		b.srv.hold(reqRemove, "nothing")
		b.srv.release(t, "")
		b.over(t)
		if r := b.erased(t); r.State != RowCancelled || r.FilesDone != 3 || r.Retry { // b was on its way
			t.Errorf("%+v", r)
		}
		if s := b.tab.State().Transfers; s.Retry != 0 || s.Failed != 0 || s.Stopped != 1 {
			t.Errorf("%+v", s)
		}
		b.tab.RetryTransfers(nil)
		b.tab.RetryTransfers([]int{b.erased(t).ID})
		if _, p := b.tab.CountDeleteAgain(b.erased(t).ID); p.Code == "" {
			t.Error("a cancelled one is asked about again")
		}
		b.over(t)
		has(t, b.dir, "docs/", "docs/a=1", "docs/sub/")
	})
	t.Run("cancelled while it waits, and while it reads", func(t *testing.T) {
		t.Parallel()
		b := newBench(t, Server)
		plant(t, b.dir, "docs/a=1", "docs/sub/b=2")
		b.show(t, "")
		b.ask(t, "docs")
		b.counted(t)
		b.srv.hold(reqOpendir, "sub")
		b.press(t)
		b.kept(t, b.srv, 1)
		b.tab.CancelTransfers(nil)
		b.srv.hold(reqOpendir, "nothing")
		b.srv.release(t, "")
		b.over(t)
		if r := b.erased(t); r.State != RowCancelled || r.FilesDone != 0 {
			t.Errorf("%+v", r)
		}
		has(t, b.dir, "docs/", "docs/a=1", "docs/sub/", "docs/sub/b=2")
	})
	t.Run("one that stays", func(t *testing.T) {
		t.Parallel()
		b := newBench(t, Server)
		loosen(t, b.dir)
		plant(t, b.dir, "docs/a=1", "docs/locked/x=2", "docs/shut/y=3", "docs/sub/z=4", "file=5")
		must(t, os.Chmod(b.at("docs/locked"), 0o500))
		must(t, os.Chmod(b.at("docs/shut"), 0))
		b.show(t, "")
		r := b.erase(t, "docs")
		// docs, a, locked, x, shut, sub, z: nobody saw y.
		if r.State != RowPartly || r.Files != 7 || r.FilesDone != 3 || r.Failed != 4 || r.Retry {
			t.Errorf("%+v", r)
		}
		left := []string{"docs/", "docs/locked/", "docs/locked/x=2", "docs/shut/", "docs/shut/y=3", "file=5"}
		stays := func(t *testing.T) {
			t.Helper()
			for _, dir := range []string{"docs/locked", "docs/shut"} {
				must(t, os.Chmod(b.at(dir), 0o700))
			}
			has(t, b.dir, left...)
			must(t, os.Chmod(b.at("docs/locked"), 0o500))
			must(t, os.Chmod(b.at("docs/shut"), 0))
		}
		stays(t)
		got := b.tab.Details(r.ID)
		slices.SortFunc(got.Failed, func(a, b Detail) int { return strings.Compare(a.Path, b.Path) })
		if want := []Detail{{"docs", "it isn't empty"}, {"locked", "it isn't empty"}, {"locked/x", noPermission}, {"shut", noPermission}}; !slices.Equal(got.Failed, want) || len(got.Skipped) != 0 {
			t.Errorf("%+v", got)
		}
		b.tab.RetryTransfers(nil)
		if s := b.tab.State().Transfers; s.Unfinished != 0 || s.Retry != 0 || s.Failed != 1 {
			t.Errorf("%+v", s)
		}
		stays(t)

		// Delete Again asks, counts anew, and the new row takes the place of the old one.
		plant(t, b.dir, "docs/new=n")
		must(t, os.Chmod(b.at("docs/shut"), 0o700))
		if _, p := b.tab.CountDeleteAgain(r.ID); p.Code != "" {
			t.Fatalf("%+v", p)
		}
		if c := b.counted(t); c.Items != 5 || c.Of != 1 || c.Path != b.at("docs") || c.Kind != "folder" || c.Reason != "" {
			t.Errorf("%+v", c)
		}
		b.press(t)
		b.over(t)
		next := b.erased(t)
		if all := b.tab.Transfers(0, 9); len(all) != 1 || next.ID == r.ID || next.State != RowPartly || next.FilesDone != 3 || next.Failed != 3 {
			t.Errorf("%+v", all)
		}
		has(t, b.dir, "docs/", "docs/locked/", "docs/locked/x=2", "file=5")
	})
	t.Run("nothing went", func(t *testing.T) {
		t.Parallel()
		b := newBench(t, Server)
		loosen(t, b.dir)
		plant(t, b.dir, "docs/x=2", "gone=1", "here=1")
		must(t, os.Chmod(b.at("docs"), 0o500))
		b.show(t, "")
		if r := b.erase(t, "docs"); r.State != RowFailed || r.Reason != noPermission || r.Failed != 2 {
			t.Errorf("%+v", r)
		}
		must(t, os.Remove(b.at("gone")))
		r := b.erase(t, "gone", "here")
		if r.State != RowPartly || r.FilesDone != 1 {
			t.Errorf("%+v", r)
		}
		if got := b.tab.Details(r.ID).Failed; !slices.Equal(got, []Detail{{"gone", notThere}}) {
			t.Errorf("%+v", got)
		}
		// Only what is left is asked about again.
		if _, p := b.tab.CountDeleteAgain(r.ID); p.Code != "" {
			t.Fatalf("%+v", p)
		}
		if c := b.counted(t); c.Of != 1 || !slices.Equal(c.Names, []string{"gone"}) {
			t.Errorf("%+v", c)
		}
	})
	// Something new in it keeps the folder, and is whole.
	t.Run("something is added while it runs", func(t *testing.T) {
		t.Parallel()
		b := newBench(t, Server)
		plant(t, b.dir, "docs/a=1")
		b.show(t, "")
		b.ask(t, "docs")
		b.srv.hold(reqRemove, "")
		b.press(t)
		b.kept(t, b.srv, 1)
		plant(t, b.dir, "docs/new=n")
		b.srv.hold(reqRemove, "nothing")
		b.srv.release(t, "")
		b.over(t)
		r := b.erased(t)
		if got := b.tab.Details(r.ID).Failed; r.State != RowPartly || r.FilesDone != 1 || !slices.Equal(got, []Detail{{"docs", "it isn't empty"}}) {
			t.Errorf("%+v, %+v", r, got)
		}
		has(t, b.dir, "docs/", "docs/new=n")
	})
	for name, v := range map[string]verdict{"the link breaks": sever, "the link breaks before the answer": lose} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := newBench(t, Server)
			plant(t, b.dir, "docs/a=1", "docs/sub/b=2", "docs/sub/deep/c=3", "docs/x/d=4", "file=1")
			b.show(t, "")
			b.ask(t, "docs")
			b.counted(t)
			n := 0
			b.srv.hook(func(kind byte) verdict {
				if kind == reqRemove {
					if n++; n == 2 {
						return v
					}
				}
				return pass
			})
			b.press(t)
			b.over(t)
			r := b.erased(t)
			if r.State != RowFailed || r.Reason != lostLink || r.Retry {
				t.Errorf("%+v", r)
			}
			b.lose()
			left := grown(t, b.dir, false)
			b.srv = b.serve(t, b.tab)
			b.srv.hook(func(kind byte) verdict {
				if kind == reqRemove || kind == reqRmdir {
					t.Error("it goes on after Reconnect")
				}
				return pass
			})
			b.tab.queue.working.Wait()
			b.tab.RetryTransfers(nil)
			b.tab.RetryTransfers([]int{r.ID})
			b.tab.queue.working.Wait()
			has(t, b.dir, left...)
			if s := b.tab.State(); s.Transfers.Retry != 0 || s.Transfers.Unfinished != 0 || s.Count != nil {
				t.Errorf("%+v", s)
			}
			// Only a new question goes on.
			b.srv.hook(nil)
			if _, p := b.tab.CountDeleteAgain(r.ID); p.Code != "" {
				t.Fatalf("%+v", p)
			}
			b.press(t)
			b.over(t)
			has(t, b.dir, "file=1")
		})
	}
	t.Run("the tab closes", func(t *testing.T) {
		t.Parallel()
		b := newBench(t, Server)
		plant(t, b.dir, "docs/a=1", "docs/sub/b=2")
		b.show(t, "")
		b.ask(t, "docs")
		b.srv.hold(reqRemove, "")
		b.press(t)
		b.kept(t, b.srv, 1)
		b.tab.stopTransfers()
		b.srv.hold(reqRemove, "nothing")
		b.srv.release(t, "")
		b.tab.tabs.Close(b.tab.ID)
		has(t, b.dir, "docs/", "docs/a=1", "docs/sub/")
	})
}

func TestDelete_CountMustMatch(t *testing.T) {
	t.Parallel()
	b := newBench(t, Server)
	lines := []string{"docs/", "docs/a=1", "file=2", "two/", "two/b=3"}
	plant(t, b.dir, lines...)
	b.show(t, "")
	refuses := func(what string, ids ...int) {
		t.Helper()
		for _, id := range ids {
			if p := b.tab.DeleteItems(id); p.Code == "" {
				t.Errorf("%s: %d started a delete", what, id)
			}
		}
		b.tab.queue.working.Wait()
		if s := b.tab.State().Transfers; s.Rows != 0 {
			t.Errorf("%s: %+v", what, s)
		}
		has(t, b.dir, lines...)
	}
	refuses("without a question", 0, 1, -1)

	stopped := b.ask(t, "docs").ID
	b.counted(t)
	refuses("another one's", stopped-1, stopped+1)
	b.tab.StopDelete(stopped)
	refuses("a stopped one", stopped)

	replaced := b.ask(t, "docs").ID
	b.counted(t)
	open := b.ask(t, "file").ID
	refuses("a replaced one", replaced)
	if c := b.tab.State().Count; c == nil || c.ID != open {
		t.Errorf("the open one is %+v", c)
	}

	// Items of another folder, and of one that isn't on show any more.
	first := b.on
	b.show(t, "docs")
	b.show(t, "docs")
	for what, ask := range map[string]func() (Count, Problem){
		"an item of another folder":      func() (Count, Problem) { return b.tab.CountDelete(b.on.ID, []int{find(t, first, "file").ID}) },
		"a folder that isn't on show":    func() (Count, Problem) { return b.tab.CountDelete(first.ID, []int{find(t, first, "file").ID}) },
		"one that is there, and one not": func() (Count, Problem) { return b.tab.CountDelete(b.on.ID, []int{find(t, b.on, "a").ID, 99_999}) },
		"an unknown row":                 func() (Count, Problem) { return b.tab.CountDeleteAgain(99) },
	} {
		if c, p := ask(); p.Code != "failed" || p.Reason != notThere || c.ID != 0 {
			t.Errorf("%s: %+v, %+v", what, c, p)
		}
	}

	// An update has begun.
	if _, _, begun := b.tab.tabs.BeginInstall(false); !begun {
		t.Fatal("an open question counts as a transfer")
	}
	if p := b.tab.DeleteItems(open); p.Code != "installing" {
		t.Errorf("%+v", p)
	}
	b.tab.tabs.EndInstall()
	refuses("one that was refused", open)

	b.show(t, "")
	lost := b.ask(t, "docs").ID
	b.counted(t)
	b.lose()
	refuses("without a link", lost)
	b.reconnect(t)
	refuses("after Reconnect", lost)

	// And one starts one delete.
	b.show(t, "")
	once := b.ask(t, "file").ID
	b.counted(t)
	var started sync.WaitGroup
	results := make(chan string, 8)
	for range cap(results) {
		started.Go(func() { results <- b.tab.DeleteItems(once).Code })
	}
	started.Wait()
	close(results)
	n := 0
	for code := range results {
		if code == "" {
			n++
		}
	}
	b.over(t)
	if s := b.tab.State().Transfers; n != 1 || s.Rows != 1 || s.Done != 1 {
		t.Errorf("%d started, %+v", n, s)
	}
	has(t, b.dir, "docs/", "docs/a=1", "two/", "two/b=3")
}

// A delete, and transfers, renames and moves in or into the same folder.
func TestDelete_WhileOthersRun(t *testing.T) {
	t.Parallel()
	const taken = "something else has the name by now"
	// start copies a name of the Mac's folder into the folder on show on the server, or into in there.
	upload := func(t *testing.T, b *bench, name, in string) {
		t.Helper()
		mac, p := b.tab.Go(Mac, Where{Typed: b.from})
		if p.Code != "" {
			t.Fatalf("%+v", p)
		}
		to := Target{Folder: b.on.ID}
		if in != "" {
			to.Item = find(t, b.on, in).ID
		}
		if p := b.tab.Transfer(Mac, mac.ID, []int{find(t, mac, name).ID}, to); p.Code != "" {
			t.Fatalf("%+v", p)
		}
	}
	t.Run("an upload into the folder", func(t *testing.T) {
		t.Parallel()
		b := newBench(t, Server)
		plant(t, b.from, "file="+long)
		plant(t, b.dir, "docs/a=1")
		b.show(t, "")
		b.srv.hold(reqWrite, "")
		upload(t, b, "file", "docs")
		b.kept(t, b.srv, 1)
		b.ask(t, "docs")
		b.press(t)
		b.until(t, "deleted", func() bool { return b.erased(t).State == RowDone })
		b.srv.hold(reqWrite, "nothing")
		b.srv.release(t, "")
		b.over(t)
		if r := b.row(t, "file"); r.State != RowFailed || r.Reason != notThere {
			t.Errorf("%+v", r)
		}
		has(t, b.dir)
		has(t, b.from, "file="+long)
	})
	t.Run("a download out of the folder", func(t *testing.T) {
		t.Parallel()
		b := newBench(t, Server)
		plant(t, b.dir, "docs/a="+long, "docs/sub/later=2")
		b.show(t, "")
		mac, p := b.tab.Go(Mac, Where{Typed: b.from})
		if p.Code != "" {
			t.Fatalf("%+v", p)
		}
		b.srv.hold(reqRead, "")
		if p := b.tab.Transfer(Server, b.on.ID, b.ids(t, "docs"), Target{Folder: mac.ID}); p.Code != "" {
			t.Fatalf("%+v", p)
		}
		b.kept(t, b.srv, 1)
		b.ask(t, "docs")
		b.press(t)
		b.until(t, "deleted", func() bool { return b.erased(t).State == RowDone })
		b.srv.hold(reqRead, "nothing")
		b.srv.release(t, "")
		b.over(t)
		has(t, b.dir)
		if r := b.tab.Transfers(0, 9)[0]; r.Kind != RowDownload || r.State != RowPartly || r.Failed != 1 {
			t.Errorf("%+v", r)
		}
		for _, line := range grown(t, b.from, false) { // what is there is whole
			if line != "docs/" && line != "docs/a="+long {
				t.Errorf("%.40q", line)
			}
		}
	})
	t.Run("an upload that replaces the item", func(t *testing.T) {
		t.Parallel()
		b := newBench(t, Server)
		plant(t, b.from, "file=new")
		plant(t, b.dir, "file=old")
		b.show(t, "")
		b.srv.hold(reqWrite, "")
		upload(t, b, "file", "")
		b.tab.AnswerConflict(b.asked(t, "file").ID, "replace", false)
		b.kept(t, b.srv, 1)
		b.ask(t, "file")
		b.press(t)
		b.until(t, "refused", func() bool { return b.erased(t).State == RowFailed })
		if r := b.erased(t); r.Reason != taken {
			t.Errorf("%+v", r)
		}
		b.srv.hold(reqWrite, "nothing")
		b.srv.release(t, "")
		b.over(t)
		has(t, b.dir, "file=new")
	})
	t.Run("a new file since the question", func(t *testing.T) {
		t.Parallel()
		b := newBench(t, Server)
		plant(t, b.from, "file=new")
		plant(t, b.dir, "file=old", "other=o")
		b.show(t, "")
		b.ask(t, "file", "other")
		b.counted(t)
		upload(t, b, "file", "")
		b.tab.AnswerConflict(b.asked(t, "file").ID, "replace", false)
		b.over(t)
		b.press(t)
		b.over(t)
		if r := b.erased(t); r.State != RowPartly || r.FilesDone != 1 || !slices.Equal(b.tab.Details(r.ID).Failed, []Detail{{"file", taken}}) {
			t.Errorf("%+v", r)
		}
		has(t, b.dir, "file=new")
	})
	// The user gives the name of what is about to go to something else.
	for name, item := range map[string]string{"a file": "file", "a folder": "docs"} {
		t.Run(name+" gets the name", func(t *testing.T) {
			t.Parallel()
			b := newBench(t, Server)
			plant(t, b.dir, "file=1", "docs/a=1", "mine/a=m", "keep=k")
			b.show(t, "")
			b.ask(t, item)
			b.counted(t)
			b.srv.hold(reqRealpath, "")
			b.press(t)
			b.kept(t, b.srv, 1)
			b.srv.hold(reqRealpath, "nothing") // the renames ask, too
			b.rename(t, item, "old").is(t, "", "", "")
			b.again(t, 0)
			b.rename(t, map[string]string{"file": "keep", "docs": "mine"}[item], item).is(t, "", "", "")
			b.srv.release(t, "")
			b.over(t)
			if r := b.erased(t); r.State != RowFailed || r.Reason != taken {
				t.Errorf("%+v", r)
			}
			if item == "file" {
				has(t, b.dir, "old=1", "file=k", "docs/", "docs/a=1", "mine/", "mine/a=m")
			} else {
				has(t, b.dir, "file=1", "keep=k", "old/", "old/a=1", "docs/", "docs/a=m")
			}
		})
	}
	t.Run("a file gets the name in another tab, through a link", func(t *testing.T) {
		t.Parallel()
		b := newBench(t, Server)
		plant(t, b.dir, "file=1", "keep=k")
		b.show(t, "")
		b.ask(t, "file")
		b.counted(t)
		other := b.tab.tabs.Open(sshconn.Target{Host: "h"}, "id:c2", b.from)
		b.serve(t, other)
		f := goServer(t, other, Where{Typed: linked(t, b.dir)})
		other.Rename(Server, f.ID, find(t, f, "file").ID, "old").is(t, "", "", "")
		f = goServer(t, other, Where{Folder: f.ID})
		other.Rename(Server, f.ID, find(t, f, "keep").ID, "file").is(t, "", "", "")
		b.press(t)
		b.over(t)
		if r := b.erased(t); r.State != RowFailed || r.Reason != taken {
			t.Errorf("%+v", r)
		}
		has(t, b.dir, "old=1", "file=k")
	})
	t.Run("the folder moves away in the middle", func(t *testing.T) {
		t.Parallel()
		b := newBench(t, Server)
		plant(t, b.dir, "docs/a=1", "docs/sub/b=2", "in/")
		b.show(t, "")
		b.ask(t, "docs")
		b.srv.hold(reqRemove, "/b")
		b.press(t)
		b.kept(t, b.srv, 1)
		b.move(t, Target{Item: find(t, b.on, "in").ID}, "docs").is(t, "", "", "")
		b.srv.hold(reqRemove, "nothing")
		b.srv.release(t, "")
		b.over(t)
		if r := b.erased(t); r.State != RowFailed || r.Reason != notThere {
			t.Errorf("%+v", r)
		}
		has(t, b.dir, "in/", "in/docs/", "in/docs/a=1", "in/docs/sub/", "in/docs/sub/b=2")
	})
}
