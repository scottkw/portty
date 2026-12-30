package sftptab

// Phase 30 (SFTP-03, SFTP-04, SFTP-05, SFTP-10): whole folders, both ways, over the
// desk of transfer_test.go. What only a hostile or another system's server can have
// comes from a forest. Files of one folder come in the order the disk gives them,
// so no test counts on one: what has to come later lies deeper.

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/sys/unix"

	"github.com/scottkw/portty/internal/updater"
)

// More requests, see write_test.go.
const (
	reqRead    = 5
	reqOpendir = 11
	reqMkdir   = 14
)

// plant makes what the lines say below dir: "folder/", "file=its content",
// "link>its target", "pipe|".
func plant(t *testing.T, dir string, lines ...string) {
	t.Helper()
	for _, line := range lines {
		at := strings.IndexAny(line, "=>|")
		if at < 0 {
			must(t, os.MkdirAll(filepath.Join(dir, line), 0o755))
			continue
		}
		full, rest := filepath.Join(dir, line[:at]), line[at+1:]
		must(t, os.MkdirAll(filepath.Dir(full), 0o755))
		switch line[at] {
		case '=':
			put(t, full, rest, 0o644)
		case '>':
			must(t, os.Symlink(rest, full))
		case '|':
			must(t, syscall.Mkfifo(full, 0o644))
		}
	}
}

// grown is everything below dir in the form of plant, with the modes when wanted.
func grown(t *testing.T, dir string, modes bool) (all []string) {
	t.Helper()
	must(t, filepath.WalkDir(dir, func(at string, e fs.DirEntry, err error) error {
		must(t, err)
		if at == dir {
			return nil
		}
		name, _ := filepath.Rel(dir, at)
		info, err := e.Info()
		must(t, err)
		switch kind(info.Mode()) {
		case "folder":
			name += "/"
		case "file":
			name += "=" + content(t, at)
		case "link":
			to, _ := os.Readlink(at)
			name += ">" + to
		default:
			name += "|"
		}
		if modes {
			name = fmt.Sprintf("%o %s", bits(info.Mode()), name)
		}
		all = append(all, name)
		return nil
	}))
	slices.Sort(all)
	return all
}

// has checks what is below dir.
func has(t *testing.T, dir string, want ...string) {
	t.Helper()
	slices.Sort(want)
	if got := grown(t, dir, false); !slices.Equal(got, want) {
		t.Errorf("there is\n%q, want\n%q", got, want)
	}
}

// loosen lets the test's folders be removed at its end.
func loosen(t *testing.T, dirs ...string) {
	t.Cleanup(func() {
		for _, dir := range dirs {
			_ = filepath.WalkDir(dir, func(at string, e fs.DirEntry, _ error) error {
				if e != nil && e.IsDir() {
					_ = os.Chmod(at, 0o700)
				}
				return nil
			})
		}
	})
}

// answer waits for the question about name, and answers it.
func (d *desk) answer(t *testing.T, name, action string) Conflict {
	t.Helper()
	q := d.asked(t, name)
	d.tab.AnswerConflict(q.ID, action, false)
	return q
}

// marked reports whether a file or folder has a download's mark.
func marked(at string) bool {
	b := make([]byte, 200)
	n, err := unix.Getxattr(at, updater.QuarantineAttr, b)
	return err == nil && strings.HasSuffix(string(b[:n]), ";Portty;")
}

func TestFolder_Copy(t *testing.T) {
	real := macUmask
	t.Cleanup(func() { macUmask = real })
	for _, umask := range []fs.FileMode{0o022, 0o077} {
		for _, up := range []bool{true, false} {
			t.Run(fmt.Sprintf("up %v, umask %o", up, umask), func(t *testing.T) {
				macUmask = umask
				d := newDesk(t, up, "-u", fmt.Sprintf("%o", umask))
				loosen(t, d.from, d.to)
				plant(t, d.from, "docs/", "docs/empty/", "docs/.hidden=h", "docs/.git/config=c", "docs/a/b/c/deep=down there",
					"docs/caf\u00e9  two\nlines=odd", "docs/-rf=-", "docs/none=", "docs/run=#!/bin/sh", "docs/mine=secret",
					"docs/closed/in/file=x", "docs/closed/file=y", "docs/private/file=z", "docs/open/")
				for name, mode := range map[string]fs.FileMode{
					"run": 0o755, "mine": 0o600, "closed/in": 0o500, "closed": 0o555, "private": 0o700, "open": 0o777,
				} {
					must(t, os.Chmod(filepath.Join(d.from, "docs", name), mode))
				}
				d.start(t, "docs")
				d.over(t)
				var want []string
				for _, line := range grown(t, d.from, true) {
					var mode fs.FileMode
					_, err := fmt.Sscanf(line, "%o", &mode)
					must(t, err)
					want = append(want, fmt.Sprintf("%o%s", mode&^umask, line[strings.IndexByte(line, ' '):]))
				}
				slices.Sort(want)
				if got := grown(t, d.to, true); !slices.Equal(got, want) {
					t.Errorf("arrived\n%q, want\n%q", got, want)
				}
				if r := d.row(t, "docs"); r.State != RowDone || !r.Folder || r.Reading || r.Files != 11 || r.FilesDone != 11 ||
					r.Failed+r.Links+r.Skipped != 0 || r.Size != 34 || r.Bytes != 34 || r.Retry || r.Reason != "" {
					t.Errorf("%+v", r)
				}
				d.tab.tick(time.Unix(1e9, 0))
				if s := d.tab.State(); s.MacGot+s.ServerGot != 1 || s.Transfers.Done != 1 || s.Transfers.Bytes != 34 {
					t.Errorf("%+v", s)
				}
				if up == marked(filepath.Join(d.to, "docs")) || up == marked(filepath.Join(d.to, "docs/a/b/c/deep")) {
					t.Error("the mark of a download")
				}
			})
		}
	}
}

func TestFolder_Quarantine(t *testing.T) {
	real := fsetxattr
	t.Cleanup(func() { fsetxattr = real })
	isFolder := func(fd int) bool {
		var s unix.Stat_t
		must(t, unix.Fstat(fd, &s))
		return s.Mode&unix.S_IFMT == unix.S_IFDIR
	}
	t.Run("before anything is in it", func(t *testing.T) {
		d := newDesk(t, false)
		loosen(t, d.from, d.to)
		plant(t, d.from, "docs/App.app/Contents/run=x", "docs/closed/in/file=y", "docs/old/new/file=z", "docs/file=f", "docs/empty/")
		must(t, os.Chmod(filepath.Join(d.from, "docs/closed"), 0o555))
		plant(t, d.to, "docs/old/there=t")
		merged := map[string]bool{filepath.Join(d.to, "docs"): true, filepath.Join(d.to, "docs/old"): true}
		calls := 0
		fsetxattr = func(fd int, attr string, data []byte, flags int) error {
			// What is marked now was just made. All that already holds something has its mark.
			calls++
			must(t, filepath.WalkDir(filepath.Join(d.to, "docs"), func(at string, e fs.DirEntry, err error) error {
				must(t, err)
				if in := filepath.Dir(at); e.Name() != "there" && at != filepath.Join(d.to, "docs") && !merged[in] && !marked(in) {
					t.Errorf("%s was made in a folder without the mark", at)
				}
				return nil
			}))
			return real(fd, attr, data, flags)
		}
		d.start(t, "docs")
		d.answer(t, "docs", "merge")
		d.over(t)
		if r := d.row(t, "docs"); r.State != RowDone || calls != 10 {
			t.Errorf("%+v, %d marks", r, calls)
		}
		for _, name := range grown(t, d.to, false) {
			name = strings.TrimSuffix(strings.SplitN(name, "=", 2)[0], "/")
			at := filepath.Join(d.to, name)
			if want := !merged[at] && name != "docs/old/there"; marked(at) != want {
				t.Errorf("%s has the mark: %v", name, !want)
			}
		}
	})
	t.Run("refused", func(t *testing.T) {
		d := newDesk(t, false)
		plant(t, d.from, "docs/sub/file=x", "docs/file=y")
		after := 0 // folders that are still marked
		fsetxattr = func(fd int, attr string, data []byte, flags int) error {
			if after--; isFolder(fd) && after < 0 {
				return unix.ENOTSUP
			}
			return real(fd, attr, data, flags)
		}
		d.start(t, "docs")
		d.over(t)
		if r := d.row(t, "docs"); r.State != RowFailed || !strings.Contains(r.Reason, "not supported") || !r.Retry {
			t.Errorf("%+v", r)
		}
		has(t, d.to)
		d.tab.ClearTransfers()
		after = 1
		d.start(t, "docs")
		d.over(t)
		if r := d.row(t, "docs"); r.State != RowPartly || r.Files != 2 || r.FilesDone != 1 || r.Failed != 1 {
			t.Errorf("%+v", r)
		}
		has(t, d.to, "docs/", "docs/file=y")
	})
}

// forest is a server that says for each folder what is in it. A file's content is its own path.
type forest func(dir string) []fs.FileInfo

type leaf struct {
	claimed
	size int
}

func (l leaf) Size() int64 { return int64(l.size) }

func aFile(dir, name string) fs.FileInfo {
	return leaf{claimed{name, 0o644}, len(path.Join(dir, name))}
}
func aFolder(name string) fs.FileInfo { return claimed{name, fs.ModeDir | 0o755} }

func (f forest) Fileread(r *sftp.Request) (io.ReaderAt, error) {
	return strings.NewReader(r.Filepath), nil
}
func (f forest) Filelist(r *sftp.Request) (sftp.ListerAt, error) {
	if r.Method == "List" {
		return lying{items: f(r.Filepath)}, nil
	}
	if r.Filepath == "/" {
		return lying{items: []fs.FileInfo{aFolder("/")}}, nil
	}
	for _, i := range f(path.Dir(r.Filepath)) {
		if i.Name() == path.Base(r.Filepath) {
			return lying{items: []fs.FileInfo{i}}, nil
		}
	}
	return nil, os.ErrNotExist
}

func (f forest) serve(c io.ReadWriteCloser) {
	_ = sftp.NewRequestServer(c, sftp.Handlers{FileGet: f, FileList: f}).Serve()
}

// grove is a forest of these: files, and folders with a slash at the end.
func grove(paths ...string) forest {
	return func(dir string) (all []fs.FileInfo) {
		for _, p := range paths {
			name, isFolder := strings.CutSuffix(p, "/")
			switch {
			case path.Dir(name) != dir:
			case isFolder:
				all = append(all, aFolder(path.Base(name)))
			default:
				all = append(all, aFile(dir, path.Base(name)))
			}
		}
		return all
	}
}

func TestFolder_CaseSiblings(t *testing.T) {
	t.Parallel()
	siblings := grove("/T/", "/T/A", "/T/a", "/T/B/", "/T/b/", "/T/B/x", "/T/b/x", "/T/B/in/", "/T/b/in/", "/T/B/in/y", "/T/b/in/y")
	type step struct{ name, there, action string }
	for name, c := range map[string]struct {
		before []string // what is in the target
		steps  []step
		want   []string
	}{
		"skip": {nil, []step{{"a", "A", "skip"}, {"b", "B", "skip"}},
			[]string{"T/", "T/A=/T/A", "T/B/", "T/B/x=/T/B/x", "T/B/in/", "T/B/in/y=/T/B/in/y"}},
		"keep both": {nil, []step{{"a", "A", "keep_both"}, {"b", "B", "keep_both"}},
			[]string{"T/", "T/A=/T/A", "T/a 2=/T/a", "T/B/", "T/B/x=/T/B/x", "T/b 2/", "T/b 2/x=/T/b/x",
				"T/B/in/", "T/B/in/y=/T/B/in/y", "T/b 2/in/", "T/b 2/in/y=/T/b/in/y"}},
		// The Merge of b is for what b meets in B, not for a folder in it that B brought.
		"replace and merge": {nil, []step{{"a", "A", "replace"}, {"b", "B", "merge"}, {"x", "x", "replace"}, {"in", "in", "merge"}, {"y", "y", "skip"}},
			[]string{"T/", "T/A=/T/a", "T/B/", "T/B/x=/T/b/x", "T/B/in/", "T/B/in/y=/T/B/in/y"}},
		// The Merge of T covers B, which was there, but not b, which comes second.
		"in a merged folder": {[]string{"T/B/old=o"}, []step{{"T", "T", "merge"}, {"a", "A", "skip"}, {"b", "B", "merge"}, {"x", "x", "skip"}, {"in", "in", "skip"}},
			[]string{"T/", "T/A=/T/A", "T/B/", "T/B/old=o", "T/B/x=/T/B/x", "T/B/in/", "T/B/in/y=/T/B/in/y"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d := fakeDesk(t, false, siblings.serve)
			plant(t, d.to, c.before...)
			d.start(t, "T")
			for _, s := range c.steps {
				q := d.asked(t, s.name)
				if q.Name != s.there || q.SameName != (s.name != s.there) || q.All {
					t.Errorf("%+v", q)
				}
				// Without an answer the first one is as it came.
				first := map[string]string{"a": "T/A=/T/A", "x": "T/B/x=/T/B/x", "y": "T/B/in/y=/T/B/in/y"}[s.name]
				if first != "" && !slices.Contains(grown(t, d.to, false), first) {
					t.Errorf("asked about %s, and there is %q", s.name, grown(t, d.to, false))
				}
				d.tab.AnswerConflict(q.ID, s.action, false)
			}
			d.over(t)
			has(t, d.to, c.want...)
			if r := d.row(t, "T"); r.State != RowDone || r.Failed != 0 {
				t.Errorf("%+v", r)
			}
		})
	}
}

func TestFolder_LinksAreLeftOut(t *testing.T) {
	t.Parallel()
	ways(t, func(t *testing.T, d *desk) {
		elsewhere := t.TempDir()
		put(t, filepath.Join(elsewhere, "secret"), "secret", 0o644)
		plant(t, d.from, "docs/file=x", "docs/to a file>"+filepath.Join(elsewhere, "secret"), "docs/to a folder>"+elsewhere,
			"docs/sub/up>..", "docs/sub/broken>nowhere", "docs/sub/pipe|", "docs/sub/file=y")
		d.start(t, "docs")
		d.over(t)
		if r := d.row(t, "docs"); r.State != RowDone || r.Links != 4 || r.Skipped != 1 || r.Files != 2 || r.FilesDone != 2 || r.Failed != 0 {
			t.Errorf("%+v", r)
		}
		has(t, d.to, "docs/", "docs/file=x", "docs/sub/", "docs/sub/file=y")
	})
}

func TestFolder_LinkSwappedIn(t *testing.T) {
	t.Parallel()
	// swap puts a link to elsewhere where at is.
	swap := func(t *testing.T, at, elsewhere string) {
		t.Helper()
		must(t, os.Rename(at, filepath.Join(t.TempDir(), "away")))
		must(t, os.Symlink(elsewhere, at))
	}
	t.Run("in the source", func(t *testing.T) {
		t.Parallel()
		ways(t, func(t *testing.T, d *desk) {
			elsewhere := t.TempDir()
			plant(t, elsewhere, "f=secret", "b=secret")
			plant(t, d.from, "docs/first=1", "docs/sub/f=2", "docs/other/b=3", "docs/other/fine=4")
			d.srv.hold(reqOpen, "first")
			d.start(t, "docs")
			d.kept(t, d.srv, 1) // it was read, and nothing below docs was opened yet
			swap(t, filepath.Join(d.from, "docs/sub"), elsewhere)
			swap(t, filepath.Join(d.from, "docs/other/b"), filepath.Join(elsewhere, "b"))
			d.srv.release(t, "first")
			d.over(t)
			if r := d.row(t, "docs"); r.State != RowPartly || r.Failed != 2 || r.FilesDone != 2 {
				t.Errorf("%+v", r)
			}
			has(t, d.to, "docs/", "docs/first=1", "docs/other/", "docs/other/fine=4")
		})
	})
	t.Run("a folder of the target", func(t *testing.T) {
		t.Parallel()
		ways(t, func(t *testing.T, d *desk) {
			elsewhere := t.TempDir()
			plant(t, elsewhere, "f=theirs")
			plant(t, d.from, "docs/first=1", "docs/sub/f=2")
			plant(t, d.to, "docs/sub/")
			d.srv.hold(reqOpen, "first")
			d.start(t, "docs")
			d.answer(t, "docs", "merge")
			d.kept(t, d.srv, 1)
			swap(t, filepath.Join(d.to, "docs/sub"), elsewhere)
			d.srv.release(t, "first")
			if q := d.answer(t, "sub", "skip"); q.Case != "link" { // the Merge doesn't answer for it
				t.Errorf("%+v", q)
			}
			d.over(t)
			has(t, elsewhere, "f=theirs")
		})
	})
	t.Run("the target itself, while it is written into", func(t *testing.T) {
		t.Parallel()
		ways(t, func(t *testing.T, d *desk) {
			elsewhere := t.TempDir()
			plant(t, elsewhere, "sub/f=theirs")
			plant(t, d.from, "docs/first=1", "docs/sub/f=2", "docs/new/f=3")
			plant(t, d.to, "docs/")
			last := byte(reqRename) // the end of the first file
			if !d.up {
				last = reqRead
			}
			d.srv.hold(last, "")
			d.start(t, "docs")
			d.answer(t, "docs", "merge")
			d.kept(t, d.srv, 1)
			d.srv.hold(last, "nothing")
			swap(t, filepath.Join(d.to, "docs"), elsewhere)
			d.srv.release(t, "")
			d.over(t)
			if r := d.row(t, "docs"); r.State != RowFailed && r.State != RowPartly || r.Failed == 0 {
				t.Errorf("%+v", r)
			}
			has(t, elsewhere, "sub/", "sub/f=theirs")
		})
	})
}

func TestFolder_OneFailure(t *testing.T) {
	t.Parallel()
	ways(t, func(t *testing.T, d *desk) {
		loosen(t, d.from)
		plant(t, d.from, "docs/bad=1", "docs/fine=2", "docs/shut/file=3", "docs/sub/fine=4")
		must(t, os.Chmod(filepath.Join(d.from, "docs/bad"), 0))
		must(t, os.Chmod(filepath.Join(d.from, "docs/shut"), 0))
		d.start(t, "docs")
		d.over(t)
		if r := d.row(t, "docs"); r.State != RowPartly || r.Files != 3 || r.FilesDone != 2 || r.Failed != 2 || !r.Retry {
			t.Errorf("%+v", r)
		}
		if s := d.tab.State().Transfers; s.Done != 0 || s.Failed != 1 || s.Retry != 1 {
			t.Errorf("%+v", s)
		}
		has(t, d.to, "docs/", "docs/fine=2", "docs/sub/", "docs/sub/fine=4")

		// Without anything in it that could be copied, it is the folder that failed.
		plant(t, d.from, "locked/file=5")
		must(t, os.Chmod(filepath.Join(d.from, "locked"), 0))
		d.start(t, "locked")
		d.over(t)
		if r := d.row(t, "locked"); r.State != RowFailed || r.Reason != "you don't have permission" {
			t.Errorf("%+v", r)
		}
		if _, err := os.Lstat(filepath.Join(d.to, "locked")); err == nil {
			t.Error("it was made all the same")
		}
	})
}

func TestFolder_HostileNames(t *testing.T) {
	t.Parallel()
	// The library gives only the last part of a name with a slash.
	names := func(dir string) []fs.FileInfo {
		switch dir {
		case "/":
			return []fs.FileInfo{aFolder("T")}
		case "/T":
			return []fs.FileInfo{aFile(dir, "../x"), aFile(dir, "nul\x00"), aFile(dir, "caf\xe9"), aFile(dir, "/etc/passwd"),
				aFile(dir, "fine"), aFile(dir, ".."), aFolder("\xe9"), aFolder("sub\x00")}
		}
		return []fs.FileInfo{aFile(dir, "in")}
	}
	d := fakeDesk(t, false, forest(func(dir string) []fs.FileInfo {
		all := names(dir)
		for i, f := range all { // the last part is what it is asked for later
			if l, ok := f.(leaf); ok && strings.Contains(l.name, "/") {
				all = append(all, aFile(dir, path.Base(l.name)))
				all[i] = leaf{l.claimed, len(path.Join(dir, path.Base(l.name)))}
			}
		}
		return all
	}).serve)
	d.start(t, "T")
	for d.tab.State().Transfers.Unfinished > 0 { // it names some of them twice
		if c := d.tab.State().Conflict; c != nil {
			if c.All {
				t.Errorf("%+v", c)
			}
			d.tab.AnswerConflict(c.ID, "skip", false)
		}
		d.until(t, "on", func() bool { s := d.tab.State(); return s.Conflict != nil || s.Transfers.Unfinished == 0 })
	}
	has(t, d.to, "T/", "T/x=/T/x", "T/passwd=/T/passwd", "T/fine=/T/fine")
	if r := d.row(t, "T"); r.State != RowPartly || r.Failed != 4 || r.FilesDone != 3 || r.Skipped != 2 {
		t.Errorf("%+v", r)
	}
}

func TestFolder_Merge(t *testing.T) {
	t.Parallel()
	ways(t, func(t *testing.T, d *desk) {
		plant(t, d.from, "docs/new=n", "docs/skip=n", "docs/both=n", "docs/sub/replace=n", "docs/sub/new=n", "docs/fresh/x=n")
		plant(t, d.to, "docs/kept=o", "docs/skip=o", "docs/both=o", "docs/sub/kept=o", "docs/sub/replace=o", "docs/untouched/z=o")
		must(t, os.Chmod(filepath.Join(d.to, "docs/sub"), 0o700))
		d.start(t, "docs")
		q := d.answer(t, "docs", "merge")
		if want := (Conflict{ID: q.ID, Case: "folder", Name: "docs", New: "docs", Folder: filepath.Base(d.to), KeepBoth: "docs 2", Now: q.Now, Then: q.Then}); q != want {
			t.Errorf("%+v, want %+v", q, want)
		}
		for asked := 0; asked < 2; asked++ { // in the order of the disk
			d.until(t, "asked", func() bool { return d.tab.State().Conflict != nil })
			q := *d.tab.State().Conflict
			action := map[string]string{"skip": "skip", "both": "keep_both"}[q.New]
			if q.Case != "file" || action == "" || q.Folder != "docs" {
				t.Fatalf("%+v", q)
			}
			d.tab.AnswerConflict(q.ID, action, false)
		}
		if q := d.answer(t, "replace", "replace"); q.Case != "file" || q.Folder != "sub" || q.Now.Size != 1 || q.Then.Size != 1 {
			t.Errorf("%+v", q)
		}
		d.over(t)
		has(t, d.to, "docs/", "docs/kept=o", "docs/new=n", "docs/skip=o", "docs/both=o", "docs/both 2=n", "docs/sub/", "docs/sub/kept=o",
			"docs/sub/replace=n", "docs/sub/new=n", "docs/untouched/", "docs/untouched/z=o", "docs/fresh/", "docs/fresh/x=n")
		if r := d.row(t, "docs"); r.State != RowDone || r.Files != 6 || r.FilesDone != 5 || r.Skipped != 1 || r.Failed != 0 || r.Size != 5 {
			t.Errorf("%+v", r)
		}
		if info, err := os.Lstat(filepath.Join(d.to, "docs/sub")); err != nil || info.Mode().Perm() != 0o700 {
			t.Errorf("a merged folder has the mode %v, %v", info.Mode(), err)
		}
	})
}

func TestFolder_Conflicts(t *testing.T) {
	t.Parallel()
	ways(t, func(t *testing.T, d *desk) {
		there := []string{"docs/old=o", "file=o", "link>docs", "to a file>file", "pipe|"}
		plant(t, d.to, there...)
		for _, c := range []struct{ name, kind string }{
			{"docs", "folder"}, {"file", "folder_on_file"}, {"link", "link"}, {"to a file", "link"}, {"pipe", "other"},
		} {
			plant(t, d.from, c.name+"/sub/x=n")
			d.start(t, c.name)
			q := d.asked(t, c.name)
			if q.Case != c.kind || q.KeepBoth != c.name+" 2" || q.Link+q.Gap != "" || q.Owner {
				t.Errorf("%+v", q)
			}
			d.tab.AnswerConflict(q.ID, "replace", false) // never offered for a folder
			if c.kind != "folder" {
				d.tab.AnswerConflict(q.ID, "merge", false)
			}
			if s := d.tab.State(); s.Conflict == nil || s.Conflict.ID != q.ID {
				t.Errorf("%s: %+v", c.name, s.Conflict)
			}
			d.tab.AnswerConflict(q.ID, "keep_both", false)
			d.over(t)
			there = append(there, c.name+" 2/", c.name+" 2/sub/", c.name+" 2/sub/x=n")
			d.tab.ClearTransfers()
			d.start(t, c.name)
			d.answer(t, c.name, "skip")
			d.over(t)
			if r := d.row(t, c.name); r.State != RowSkipped || r.Retry {
				t.Errorf("%+v", r)
			}
			d.tab.ClearTransfers()
		}
		has(t, d.to, append(there, "docs/")...)

		// Inside a merged folder the same is asked, and a folder that is skipped takes all in it along.
		plant(t, d.from, "outer/sub/x=n", "outer/sub/in/y=n", "outer/z=n")
		plant(t, d.to, "outer/sub=o")
		d.start(t, "outer")
		d.answer(t, "outer", "merge")
		if q := d.answer(t, "sub", "skip"); q.Case != "folder_on_file" || q.Folder != "outer" {
			t.Errorf("%+v", q)
		}
		d.over(t)
		if r := d.row(t, "outer"); r.State != RowDone || r.Files != 1 || r.FilesDone != 1 || r.Skipped != 1 || r.Size != 1 {
			t.Errorf("%+v", r)
		}
		has(t, filepath.Join(d.to, "outer"), "sub=o", "z=n")
	})
}

func TestFolder_RaceMkdir(t *testing.T) {
	t.Parallel()
	ways(t, func(t *testing.T, d *desk) {
		plant(t, d.from, "docs/x=n")
		kind := byte(reqMkdir)
		if !d.up {
			kind = reqOpendir // the name was looked at before the folder is read
		}
		d.srv.hold(kind, "/docs")
		d.start(t, "docs")
		d.kept(t, d.srv, 1)
		plant(t, d.to, "docs/x=o")
		d.srv.hold(kind, "nothing")
		d.srv.release(t, "/docs")
		if q := d.asked(t, "docs"); q.Case != "folder" {
			t.Errorf("%+v", q)
		}
		has(t, d.to, "docs/", "docs/x=o")
		d.answer(t, "docs", "skip")
		d.over(t)
		if r := d.row(t, "docs"); r.State != RowSkipped {
			t.Errorf("%+v", r)
		}
		has(t, d.to, "docs/", "docs/x=o")
	})
}

func TestFolder_IntoItself(t *testing.T) {
	t.Parallel()
	for _, into := range []string{"docs", "docs/sub"} {
		t.Run(into, func(t *testing.T) {
			t.Parallel()
			d := newDesk(t, true)
			plant(t, d.from, "docs/x=1", "docs/sub/y=2")
			d.to = filepath.Join(d.from, into)
			d.start(t, "docs")
			d.over(t)
			if r := d.row(t, "docs"); r.State != RowFailed || r.Reason != "“docs” can't be copied into itself" {
				t.Errorf("%+v", r)
			}
			has(t, d.from, "docs/", "docs/x=1", "docs/sub/", "docs/sub/y=2")
		})
	}
	t.Run("the same path on another Mac", func(t *testing.T) {
		t.Parallel()
		d := newDesk(t, true)
		plant(t, d.from, "docs/x=1", "docs/docs/y=2") // this one was there before
		d.to = filepath.Join(d.from, "docs")
		d.start(t, "docs")
		if q := d.answer(t, "docs", "cancel"); q.Case != "folder" {
			t.Errorf("%+v", q)
		}
		d.over(t)
	})
}

func TestFolder_Cancel(t *testing.T) {
	t.Parallel()
	ways(t, func(t *testing.T, d *desk) {
		plant(t, d.from, "docs/done=1", "docs/sub/held="+long, "docs/sub/later/never=3")
		kind := byte(reqWrite)
		if !d.up {
			kind = reqRead
		}
		d.srv.hold(reqOpen, "held")
		d.start(t, "docs")
		d.kept(t, d.srv, 1)
		d.srv.hold(kind, "")
		d.srv.release(t, "held")
		d.kept(t, d.srv, 1)
		if got := parts(t, d.to); len(got) != 1 || !strings.HasPrefix(got[0], "docs/sub/") {
			t.Fatalf("part files %q", got)
		}
		d.tab.tick(time.Unix(1e9, 0))
		if r := d.row(t, "docs"); r.State != RowRunning || r.Reading || r.Files != 3 || r.FilesDone != 1 || r.Size != int64(len(long)+2) {
			t.Errorf("%+v", r)
		}
		d.tab.CancelTransfers(nil)
		d.srv.hold(kind, "nothing")
		d.srv.release(t, "")
		d.over(t)
		if r := d.row(t, "docs"); r.State != RowCancelled || r.Files != 3 || r.FilesDone != 1 || r.Failed != 0 || !r.Retry || r.Part != "" {
			t.Errorf("%+v", r)
		}
		has(t, d.to, "docs/", "docs/done=1", "docs/sub/")
	})
}

// A server can name folders without end. Nothing is made before all is read, the row
// counts up meanwhile, and Cancel ends it.
func TestFolder_Endless(t *testing.T) {
	t.Parallel()
	t.Run("in number", func(t *testing.T) {
		t.Parallel()
		d := fakeDesk(t, false, forest(func(dir string) []fs.FileInfo {
			return []fs.FileInfo{aFile(dir, "f"), aFolder("a"), aFolder("b")}
		}).serve)
		d.start(t, "a")
		clock, last := time.Unix(1e9, 0), 0
		for range 3 {
			d.until(t, "more", func() bool {
				clock = clock.Add(tickEvery)
				d.tab.tick(clock)
				d.tell()
				return d.row(t, "a").Files > last
			})
			r := d.row(t, "a")
			if last = r.Files; r.State != RowRunning || !r.Reading || r.Size == 0 || r.FilesDone != 0 {
				t.Errorf("%+v", r)
			}
		}
		d.tab.CancelTransfers(nil)
		d.over(t)
		if r := d.row(t, "a"); r.State != RowCancelled || r.Reading {
			t.Errorf("%+v", r)
		}
		has(t, d.to)
	})
	t.Run("in depth", func(t *testing.T) {
		t.Parallel()
		deeper := strings.Repeat("d", 200)
		d := fakeDesk(t, false, forest(func(dir string) []fs.FileInfo { return []fs.FileInfo{aFolder(deeper)} }).serve)
		d.start(t, deeper)
		d.over(t) // no path can be longer than 4096
		if r := d.row(t, deeper); r.State != RowFailed && r.State != RowPartly || r.Failed != 1 {
			t.Errorf("%+v", r)
		}
	})
}

// Several files of a folder at once.

// flock are n lines for plant, with a text of its own for each.
func flock(dir string, n int, text string) (lines []string) {
	for i := range n {
		lines = append(lines, fmt.Sprintf("%s/f%02d=%s%02d", dir, i, text, i))
	}
	return lines
}

// moving are the requests with a file's bytes.
func (d *desk) moving() byte {
	if d.up {
		return reqWrite
	}
	return reqRead
}

// waiting is how many requests the server hasn't got, after everything else was answered.
func (d *desk) waiting(t *testing.T) int {
	t.Helper()
	for range 3 {
		_, err := d.srv.lstat("/")
		must(t, err)
	}
	d.srv.mu.Lock()
	defer d.srv.mu.Unlock()
	return len(d.srv.kept)
}

func TestFolder_SeveralAtOnce(t *testing.T) {
	t.Parallel()
	t.Run("not more than maxFiles", func(t *testing.T) {
		t.Parallel()
		ways(t, func(t *testing.T, d *desk) {
			lines := flock("docs", 12, "text ")
			plant(t, d.from, lines...)
			d.srv.hold(reqOpen, "docs")
			d.start(t, "docs")
			d.kept(t, d.srv, maxFiles)
			if n := d.waiting(t); n != maxFiles {
				t.Errorf("%d files are open, want %d", n, maxFiles)
			}
			d.srv.hold(reqOpen, "nothing")
			d.srv.release(t, "docs")
			d.over(t)
			has(t, d.to, append(lines, "docs/")...)
		})
	})
	// Together they ask for no more than one large file does.
	t.Run("not more requests than one file", func(t *testing.T) {
		t.Parallel()
		ways(t, func(t *testing.T, d *desk) {
			plant(t, d.from, "docs/")
			for i := range 5 {
				put(t, filepath.Join(d.from, "docs", fmt.Sprint("f", i)), text(20*pieceSize), 0o644)
			}
			d.srv.hold(d.moving(), "")
			d.start(t, "docs")
			d.kept(t, d.srv, 3*20)
			if n := d.waiting(t); n > piecesAhead {
				t.Errorf("%d requests at once, want %d at most", n, piecesAhead)
			}
			d.srv.hold(d.moving(), "nothing")
			d.srv.release(t, "")
			d.over(t)
			for i := range 5 {
				if content(t, filepath.Join(d.to, "docs", fmt.Sprint("f", i))) != text(20*pieceSize) {
					t.Errorf("f%d is another", i)
				}
			}
		})
	})
	t.Run("on a disk without hard links", func(t *testing.T) {
		t.Parallel()
		d := newDesk(t, true)
		lines := flock("docs", 12, "text ")
		plant(t, d.from, lines...)
		linkless(d.srv, nil)
		d.start(t, "docs")
		d.over(t)
		if has(t, d.to, append(lines, "docs/")...); d.row(t, "docs").State != RowDone {
			t.Errorf("%+v", d.row(t, "docs"))
		}
	})
	t.Run("a large file has the link for itself", func(t *testing.T) {
		t.Parallel()
		ways(t, func(t *testing.T, d *desk) {
			plant(t, d.from, flock("docs", 6, "")...)
			put(t, filepath.Join(d.from, "docs/large"), text(3<<20), 0o644)
			d.srv.hold(reqOpen, "large")
			d.start(t, "docs")
			d.kept(t, d.srv, 1)
			opened := 0
			d.srv.hook(func(kind byte) verdict {
				if kind == reqOpen {
					opened++
				}
				return pass
			})
			d.srv.hold(d.moving(), "")
			d.srv.release(t, "large")
			d.kept(t, d.srv, piecesAhead)
			d.waiting(t)
			d.srv.hook(nil)
			if got := parts(t, d.to); opened != 0 || len(got) != 1 {
				t.Errorf("%d more were opened, part files %q", opened, got)
			}
			d.srv.hold(d.moving(), "nothing")
			d.srv.release(t, "")
			d.over(t)
			if r := d.row(t, "docs"); r.State != RowDone || r.FilesDone != 7 {
				t.Errorf("%+v", r)
			}
		})
	})
}

// Whatever ends a row ends all its files under way, and Retry copies what is missing, once.
func TestFolder_SeveralEnd(t *testing.T) {
	t.Parallel()
	const files = 12
	for how, end := range map[string]func(t *testing.T, d *desk, letGo func()){
		"cancel": func(t *testing.T, d *desk, letGo func()) {
			d.tab.CancelTransfers(nil)
			letGo()
			d.over(t)
			if r := d.row(t, "docs"); r.State != RowCancelled || r.Failed != 0 {
				t.Errorf("%+v", r)
			}
		},
		"lost link": func(t *testing.T, d *desk, _ func()) {
			d.lose()
			d.over(t)
			if r := d.row(t, "docs"); r.State != RowFailed || r.Reason != lostLink {
				t.Errorf("%+v", r)
			}
			if got := d.tab.Details(d.row(t, "docs").ID); len(got.Failed) != maxFiles {
				t.Errorf("%+v", got)
			}
			d.reconnect(t)
			if r := d.row(t, "docs"); r.Part != "" {
				t.Errorf("still names %q", r.Part)
			}
		},
		"update": func(t *testing.T, d *desk, letGo func()) {
			go func() {
				d.until(t, "cancelling", func() bool { return d.row(t, "docs").State == RowCancelling })
				letGo()
			}()
			if n, _, begun := d.tab.tabs.BeginInstall(true); n != 1 || !begun || d.tab.State().Transfers.Unfinished != 0 {
				t.Errorf("%d unfinished, begun %v", n, begun)
			}
			d.tab.tabs.EndInstall()
		},
		"close": func(t *testing.T, d *desk, letGo func()) {
			go func() {
				for d.row(t, "docs").State == RowRunning { // a tab that closes tells nobody
					time.Sleep(time.Millisecond)
				}
				letGo()
			}()
			d.tab.tabs.Close(d.tab.ID)
		},
	} {
		t.Run(how, func(t *testing.T) {
			t.Parallel()
			ways(t, func(t *testing.T, d *desk) {
				loosen(t, d.from, d.to)
				lines := flock("docs", files, long)
				plant(t, d.from, lines...)
				must(t, os.Chmod(filepath.Join(d.from, "docs"), 0o555))
				first := map[bool]string{true: "docs", false: "docs/f"}[d.up]
				d.srv.hold(reqOpen, first)
				d.start(t, "docs")
				d.kept(t, d.srv, maxFiles)
				d.srv.hold(d.moving(), "")
				d.srv.release(t, first)
				each := len(long)/pieceSize + 1
				if !d.up {
					each++ // the byte that must not be there
				}
				d.kept(t, d.srv, each*maxFiles)
				if got := parts(t, d.to); len(got) != maxFiles {
					t.Errorf("part files %q", got)
				}
				end(t, d, func() {
					d.srv.hold(d.moving(), "nothing")
					d.srv.release(t, "")
				})
				if got := parts(t, d.to); len(got) != 0 {
					t.Errorf("left %q", got)
				}
				whole := 0
				for _, line := range grown(t, d.to, false) {
					if whole++; line != "docs/" && !slices.Contains(lines, line) {
						t.Errorf("%.40q is another", line)
					}
				}
				if how == "close" {
					return
				}
				opened := 0
				d.srv.hold(0, "")
				d.srv.hook(func(kind byte) verdict {
					if kind == reqOpen {
						opened++
					}
					return pass
				})
				d.tab.RetryTransfers(nil)
				d.over(t)
				d.srv.hook(nil)
				if opened != files-(whole-1) {
					t.Errorf("%d were opened again, and %d were there", opened, whole-1)
				}
				has(t, d.to, append(lines, "docs/")...)
				if r := d.row(t, "docs"); r.State != RowDone || r.FilesDone != files || r.Bytes != int64(files*(len(long)+2)) || r.Size != r.Bytes {
					t.Errorf("%+v", r)
				}
				if info, err := os.Lstat(filepath.Join(d.to, "docs")); err != nil || info.Mode().Perm() != 0o555 {
					t.Errorf("the folder has %v, %v", info.Mode(), err)
				}
			})
		})
	}
}

// Many questions while several files are under way: one after the other, each answer for the file
// that it was given for.
func TestFolder_SeveralAsk(t *testing.T) {
	t.Parallel()
	const files = 15
	actions := []string{"replace", "skip", "keep_both"}
	t.Run("one by one", func(t *testing.T) {
		t.Parallel()
		ways(t, func(t *testing.T, d *desk) {
			plant(t, d.from, flock("docs", files, "new")...)
			plant(t, d.to, flock("docs", files, "old")...)
			d.start(t, "docs")
			d.answer(t, "docs", "merge")
			asked := map[string]int{}
			var last Conflict
			d.each(t, func(q Conflict) (string, bool) {
				if r := d.row(t, "docs"); r.State != RowAsking {
					t.Errorf("asked while the row is %s", r.State)
				}
				if got := parts(t, d.to); len(got) != 0 {
					t.Errorf("asked while %q are under way", got)
				}
				var n int
				_, err := fmt.Sscanf(q.New, "f%d", &n)
				must(t, err)
				asked[q.New]++
				last = q
				return actions[n%3], false
			})
			want := []string{"docs/"}
			for i := range files {
				switch old, new := fmt.Sprintf("docs/f%02d=old%02d", i, i), fmt.Sprintf("new%02d", i); actions[i%3] {
				case "replace":
					want = append(want, fmt.Sprintf("docs/f%02d=%s", i, new))
				case "skip":
					want = append(want, old)
				case "keep_both":
					want = append(want, old, fmt.Sprintf("docs/f%02d 2=%s", i, new))
				}
			}
			has(t, d.to, want...)
			for name, n := range asked {
				if n != 1 {
					t.Errorf("asked %d times about %s", n, name)
				}
			}
			if len(asked) != files || last.All {
				t.Errorf("asked about %d, the last with %+v", len(asked), last)
			}
			if r := d.row(t, "docs"); r.State != RowDone || r.FilesDone != files-files/3 || r.Skipped != files/3 {
				t.Errorf("%+v", r)
			}
		})
	})
	for _, action := range actions {
		t.Run(action+" for all", func(t *testing.T) {
			t.Parallel()
			ways(t, func(t *testing.T, d *desk) {
				plant(t, d.from, flock("docs", files, "new")...)
				plant(t, d.to, flock("docs", files, "old")...)
				d.start(t, "docs")
				d.answer(t, "docs", "merge")
				asked := 0
				d.each(t, func(Conflict) (string, bool) { asked++; return action, true })
				want := []string{"docs/"}
				for i := range files {
					old, new := fmt.Sprintf("docs/f%02d=old%02d", i, i), fmt.Sprintf("docs/f%02d=new%02d", i, i)
					want = append(want, map[string][]string{"replace": {new}, "skip": {old},
						"keep_both": {old, strings.Replace(new, "=", " 2=", 1)}}[action]...)
				}
				has(t, d.to, want...)
				if asked != 1 {
					t.Errorf("asked %d times", asked)
				}
			})
		})
	}
	t.Run("cancel", func(t *testing.T) {
		t.Parallel()
		ways(t, func(t *testing.T, d *desk) {
			plant(t, d.from, flock("docs", files, "new")...)
			old := flock("docs", files, "old")
			plant(t, d.to, old...)
			d.start(t, "docs")
			d.answer(t, "docs", "merge")
			d.each(t, func(Conflict) (string, bool) { return "cancel", false })
			has(t, d.to, append(old, "docs/")...)
			if r := d.row(t, "docs"); r.State != RowCancelled || r.FilesDone != 0 {
				t.Errorf("%+v", r)
			}
		})
	})
	// Replace changes the file that the link leads to, which has a turn of its own.
	t.Run("a link to another of them", func(t *testing.T) {
		t.Parallel()
		d := newDesk(t, true)
		plant(t, d.from, "docs/link=new link", "docs/theirs=new theirs")
		plant(t, d.to, "docs/theirs=o", "docs/link>theirs")
		d.start(t, "docs")
		d.answer(t, "docs", "merge")
		last := ""
		d.each(t, func(q Conflict) (string, bool) { last = q.New; return "replace", false })
		has(t, d.to, "docs/", "docs/link>theirs", "docs/theirs=new "+last)
	})
}

// overwriting is a server whose plain rename takes the place of what has the name.
type overwriting struct{ sftp.FileCmder }

func (o overwriting) Filecmd(r *sftp.Request) error {
	if to, ok := o.FileCmder.(sftp.PosixRenameFileCmder); ok && r.Method == "Rename" {
		return to.PosixRename(r)
	}
	return o.FileCmder.Filecmd(r)
}

// Files that are copied at once never race for one name, whatever the server does with a rename.
func TestFolder_SeveralSameName(t *testing.T) {
	t.Parallel()
	t.Run("the name for Keep Both", func(t *testing.T) {
		t.Parallel()
		h := sftp.InMemHandler()
		h.FileCmd = overwriting{h.FileCmd}
		d := fakeDesk(t, true, func(c io.ReadWriteCloser) { _ = sftp.NewRequestServer(c, h).Serve() })
		client := d.tab.server.side.(remote).client
		must(t, client.Mkdir("/docs"))
		contents := map[string]bool{}
		for i := range 6 {
			name := fmt.Sprint("f", i)
			for _, line := range []string{name + "=" + name, name + " 2=" + name + " two", name + " 3=" + name + " three"} {
				plant(t, d.from, "docs/"+line)
				contents[line[strings.IndexByte(line, '=')+1:]] = true
			}
			f, err := client.Create("/docs/" + name)
			must(t, err)
			_, err = f.Write([]byte("old " + name))
			must(t, err)
			must(t, f.Close())
			contents["old "+name] = true
		}
		d.start(t, "docs")
		d.answer(t, "docs", "merge")
		d.each(t, func(Conflict) (string, bool) { return "keep_both", true })
		items, err := client.ReadDir("/docs")
		must(t, err)
		for _, i := range items {
			f, err := client.Open("/docs/" + i.Name())
			must(t, err)
			text, err := io.ReadAll(f)
			must(t, err)
			must(t, f.Close())
			delete(contents, string(text))
		}
		if len(items) != 24 || len(contents) != 0 {
			t.Errorf("%d files, and %v are gone", len(items), contents)
		}
	})
	t.Run("capitals and accents", func(t *testing.T) {
		t.Parallel()
		paths := []string{"/T/"}
		want := []string{"T/"}
		for i := range 8 {
			for _, pair := range [][2]string{{"Name", "nAME"}, {"caf\u00e9", "cafe\u0301"}, {"\u00dcBER", "u\u0308ber"}} {
				first, second := fmt.Sprint("/T/", pair[0], i), fmt.Sprint("/T/", pair[1], i)
				paths = append(paths, first, second)
				want = append(want, first[1:]+"="+first)
			}
		}
		d := fakeDesk(t, false, grove(paths...).serve)
		d.start(t, "T")
		asked := 0
		d.each(t, func(q Conflict) (string, bool) {
			if asked++; !q.SameName || q.All {
				t.Errorf("%+v", q)
			}
			return "skip", false
		})
		if has(t, d.to, want...); asked != 24 {
			t.Errorf("asked %d times", asked)
		}
	})
}

func TestFolder_SeveralProgress(t *testing.T) {
	t.Parallel()
	ways(t, func(t *testing.T, d *desk) {
		plant(t, d.from, flock("docs", 10, "12345678")...) // ten bytes each
		d.srv.hold(d.moving(), "")
		d.start(t, "docs")
		clock, last := time.Unix(1e9, 0), Row{}
		tick := func() Row {
			t.Helper()
			clock = clock.Add(tickEvery)
			d.tab.tick(clock)
			r := d.row(t, "docs")
			if r.Bytes < last.Bytes || r.FilesDone < last.FilesDone || r.Bytes > r.Size && !r.Reading || r.Speed < 0 {
				t.Errorf("%+v, before %+v", r, last)
			}
			last = r
			return r
		}
		released := 0
		for d.tab.State().Transfers.Unfinished > 0 {
			d.until(t, "on, or over", func() bool {
				d.srv.mu.Lock()
				defer d.srv.mu.Unlock()
				return len(d.srv.kept) > 0 || d.tab.State().Transfers.Unfinished == 0
			})
			r := tick()
			if d.up && r.State == RowRunning && !r.Reading && r.Bytes < int64(10*r.FilesDone) {
				t.Errorf("fewer bytes than whole files: %+v", r)
			}
			d.srv.mu.Lock()
			some := len(d.srv.kept) > 0
			d.srv.mu.Unlock()
			if some {
				released++
				d.srv.release(t, "")
			}
		}
		if r := d.row(t, "docs"); r.State != RowDone || r.Bytes != 100 || r.Size != 100 || r.FilesDone != 10 || released < 3 {
			t.Errorf("%+v after %d steps", r, released)
		}
	})
	t.Run("a file that fails takes only its own bytes back", func(t *testing.T) {
		t.Parallel()
		d := newDesk(t, true)
		plant(t, d.from, flock("docs", maxFiles, "12345678")...)
		d.srv.hold(reqOpen, "docs")
		d.start(t, "docs")
		d.kept(t, d.srv, maxFiles)
		d.srv.hold(reqClose, "") // every byte is there, and the last word about it isn't
		d.srv.release(t, "docs")
		d.kept(t, d.srv, maxFiles)
		clock := time.Unix(1e9, 0)
		if d.tab.tick(clock); d.row(t, "docs").Bytes != 10*maxFiles {
			t.Errorf("%+v", d.row(t, "docs"))
		}
		put(t, filepath.Join(d.to, parts(t, d.to)[0]), "short", 0o644) // the look at its size fails
		d.srv.hold(reqClose, "nothing")
		d.srv.release(t, "")
		d.over(t)
		if r := d.row(t, "docs"); r.State != RowPartly || r.Bytes != 10*(maxFiles-1) || r.FilesDone != maxFiles-1 || r.Failed != 1 {
			t.Errorf("%+v", r)
		}
		if got := d.tab.Details(d.row(t, "docs").ID); len(got.Failed) != 1 || got.Failed[0].Reason != errShort.Error() {
			t.Errorf("%+v", got)
		}
	})
}
