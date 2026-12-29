package sftptab

// Phase 30 (SFTP-03, SFTP-04, SFTP-05, SFTP-09, SFTP-12): many files at once. The
// server is macOS's own sftp-server over the pipe of write_test.go, where a request
// can be kept back, so a row stands exactly where a test wants it. Nothing here
// waits by the clock: a test waits for what the page is told, and calls tick itself.

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/pkg/sftp"

	"github.com/scottkw/portty/internal/sshconn"
)

// desk is a tab with a folder on each side, and the page that uses it.
type desk struct {
	tab      *Tab
	up       bool // the direction of start
	from, to string
	folders  map[string]Folder
	srv      *server
	args     []string // srv's
	parts    []string // the part files that may be left in to
	news     chan struct{}

	mu   sync.Mutex
	told []State
}

func newDesk(t *testing.T, up bool, args ...string) *desk {
	t.Helper()
	d := &desk{up: up, args: args, news: make(chan struct{}, 1)}
	for _, dir := range []*string{&d.from, &d.to} {
		var err error
		*dir, err = filepath.EvalSymlinks(t.TempDir())
		must(t, err)
	}
	t.Cleanup(func() {
		if got := parts(t, d.to); !slices.Equal(got, d.parts) {
			t.Errorf("part files %q, want %q", got, d.parts)
		}
		if got := parts(t, d.from); len(got) != 0 {
			t.Errorf("part files %q beside the sources", got)
		}
	})
	d.open(t)
	d.srv = d.serve(t, d.tab)
	return d
}

// serve makes a new server the one of tab.
func (d *desk) serve(t *testing.T, tab *Tab) *server {
	t.Helper()
	s := startServer(t, d.args...)
	s.told = d.tell
	tab.up(s.remote, nil)
	return s
}

// tell makes until look again.
func (d *desk) tell() {
	select {
	case d.news <- struct{}{}:
	default:
	}
}

// kept waits until s keeps n requests back.
func (d *desk) kept(t *testing.T, s *server, n int) {
	t.Helper()
	d.until(t, fmt.Sprintf("kept %d requests", n), func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return len(s.kept) >= n
	})
}

// open opens the tab, without a server.
func (d *desk) open(t *testing.T) {
	t.Helper()
	home := d.from
	if !d.up {
		home = d.to
	}
	tabs := newTabs(t)
	tabs.ticks = make(chan time.Time)
	tabs.Emit = func(s State) {
		d.mu.Lock()
		d.told = append(d.told, s)
		d.mu.Unlock()
		d.tell()
	}
	t.Cleanup(tabs.CloseAll)
	d.tab = tabs.Open(sshconn.Target{Host: "h"}, "id:c1", home)
}

// ways runs a test for up and for down.
func ways(t *testing.T, run func(t *testing.T, d *desk)) {
	t.Helper()
	for name, up := range map[string]bool{"up": true, "down": false} {
		t.Run(name, func(t *testing.T) { t.Parallel(); run(t, newDesk(t, up)) })
	}
}

func (d *desk) sides() (from, to string) {
	if d.up {
		return Mac, Server
	}
	return Server, Mac
}

// look shows both folders, as they are now.
func (d *desk) look(t *testing.T) {
	t.Helper()
	from, to := d.sides()
	d.folders = map[string]Folder{}
	for side, dir := range map[string]string{from: d.from, to: d.to} {
		f, p := d.tab.Go(side, Where{Typed: dir})
		if p.Code != "" {
			t.Fatalf("%s: %+v", side, p)
		}
		d.folders[side] = f
	}
}

// start copies items of the folder on show.
func (d *desk) start(t *testing.T, names ...string) {
	t.Helper()
	d.look(t)
	from, to := d.sides()
	var ids []int
	for _, name := range names {
		ids = append(ids, find(t, d.folders[from], name).ID)
	}
	if p := d.tab.Transfer(from, d.folders[from].ID, ids, Target{Folder: d.folders[to].ID}); p.Code != "" {
		t.Fatalf("start: %+v", p)
	}
}

// until waits for what the page is told next until ok.
func (d *desk) until(t *testing.T, what string, ok func() bool) {
	t.Helper()
	limit := time.After(20 * time.Second)
	for !ok() {
		select {
		case <-d.news:
		case <-limit:
			t.Fatalf("never %s: %+v, rows %+v", what, d.tab.State(), d.tab.Transfers(0, 100))
		}
	}
}

func (d *desk) row(t *testing.T, name string) (found Row) {
	t.Helper()
	for _, r := range d.tab.Transfers(0, 100) {
		if r.Name == name {
			found = r // the newest
		}
	}
	if found.ID == 0 {
		t.Fatalf("no row %q", name)
	}
	return found
}

// becomes waits until name's row has the state.
func (d *desk) becomes(t *testing.T, name, state string) Row {
	t.Helper()
	d.until(t, name+" "+state, func() bool { return d.row(t, name).State == state })
	return d.row(t, name)
}

// over waits until nothing is unfinished.
func (d *desk) over(t *testing.T) {
	t.Helper()
	d.until(t, "over", func() bool { return d.tab.State().Transfers.Unfinished == 0 })
}

// asked waits for the question about name.
func (d *desk) asked(t *testing.T, name string) Conflict {
	t.Helper()
	d.until(t, "asked about "+name, func() bool { c := d.tab.State().Conflict; return c != nil && c.New == name })
	return *d.tab.State().Conflict
}

// states are the rows' states by name.
func (d *desk) states() string {
	var all []string
	for _, r := range d.tab.Transfers(0, 100) {
		all = append(all, r.Name+" "+r.State)
	}
	return strings.Join(all, ", ")
}

// lose ends the link.
func (d *desk) lose() {
	d.srv.kill()
	d.tab.over(false, errLost)
}

// reconnect connects to a new server on the same folders, and waits for the clean-up.
func (d *desk) reconnect(t *testing.T) {
	t.Helper()
	d.srv = d.serve(t, d.tab)
	d.tab.queue.working.Wait()
}

func TestTransfers_Order(t *testing.T) {
	t.Parallel()
	ways(t, func(t *testing.T, d *desk) {
		names := []string{"slow1", "bad", "slow2", "slow3", "x", "y"}
		for _, name := range names {
			put(t, filepath.Join(d.from, name), name, 0o644)
		}
		must(t, os.Chmod(filepath.Join(d.from, "bad"), 0))
		d.srv.hold(reqOpen, "slow")
		d.start(t, names...)
		if r := d.becomes(t, "bad", RowFailed); r.Reason != "you don't have permission" || !r.Retry || r.Part != "" {
			t.Errorf("%+v", r)
		}
		d.becomes(t, "slow3", RowRunning)
		if got, want := d.states(), "slow1 running, bad failed, slow2 running, slow3 running, x waiting, y waiting"; got != want {
			t.Errorf("%s, want %s", got, want)
		}
		d.kept(t, d.srv, 3)
		d.srv.release(t, "slow2")
		d.becomes(t, "y", RowDone)
		if got, want := d.states(), "slow1 running, bad failed, slow2 done, slow3 running, x done, y done"; got != want {
			t.Errorf("%s, want %s", got, want)
		}
		if s := d.tab.State().Transfers; s.Rows != 6 || s.Done != 3 || s.Failed != 1 || s.Retry != 1 || s.Unfinished != 2 || s.Bytes != 7 || s.Size != 17 {
			t.Errorf("%+v", s)
		}
		d.srv.release(t, "slow")
		d.over(t)
		for _, name := range names {
			if name == "bad" {
				continue
			}
			if got := content(t, filepath.Join(d.to, name)); got != name {
				t.Errorf("%s has %q", name, got)
			}
			if r := d.row(t, name); r.State != RowDone || r.Bytes != int64(len(name)) || r.Size != r.Bytes || r.Retry || path.Base(r.From) != name {
				t.Errorf("%+v", r)
			}
		}
		if got := d.tab.Transfers(4, 100); len(got) != 2 || got[0].Name != "x" || len(d.tab.Transfers(9, 3)) != 0 || len(d.tab.Transfers(-1, -1)) != 0 {
			t.Errorf("from the fifth on: %+v", got)
		}
		// The next start takes the finished rows away, and Clear List the rest.
		d.start(t, "x")
		if got := d.states(); !strings.HasPrefix(got, "bad failed, x ") {
			t.Error(got)
		}
		d.tab.AnswerConflict(d.asked(t, "x").ID, "skip")
		d.tab.ClearTransfers()
		if s := d.tab.State().Transfers; s != (Totals{}) {
			t.Errorf("cleared: %+v", s)
		}
	})
}

// shelf is a server with files that needn't exist anywhere: each has its own name
// as its content. What is written to it goes nowhere.
type shelf struct {
	names []string
	owner func(name string) uint32 // nil: it sends none
}

type onShelf struct {
	claimed
	owner uint32
}

func (o onShelf) Size() int64 { return int64(len(o.name)) }
func (o onShelf) IsDir() bool { return o.mode.IsDir() }
func (o onShelf) Uid() uint32 { return o.owner }
func (o onShelf) Gid() uint32 { return o.owner }

func (s shelf) item(name string, mode fs.FileMode) fs.FileInfo {
	o := onShelf{claimed: claimed{name, mode}}
	if s.owner != nil {
		o.owner = s.owner(name)
	}
	return o
}

func (s shelf) Fileread(r *sftp.Request) (io.ReaderAt, error) {
	return strings.NewReader(path.Base(r.Filepath)), nil
}
func (shelf) Filewrite(*sftp.Request) (io.WriterAt, error) { return liar{}, nil }
func (shelf) Filecmd(*sftp.Request) error                  { return nil }
func (s shelf) Filelist(r *sftp.Request) (sftp.ListerAt, error) {
	name := path.Base(r.Filepath)
	switch {
	case r.Method == "List":
		var all lying
		for _, name := range s.names {
			all.items = append(all.items, s.item(name, 0o644))
		}
		return all, nil
	case r.Filepath == "/":
		return lying{items: []fs.FileInfo{s.item("/", fs.ModeDir|0o755)}}, nil
	case slices.Contains(s.names, name) || strings.HasSuffix(name, ".portty-part"):
		return lying{items: []fs.FileInfo{s.item(name, 0o644)}}, nil
	}
	return nil, os.ErrNotExist
}

func (s shelf) serve(c io.ReadWriteCloser) {
	_ = sftp.NewRequestServer(c, sftp.Handlers{FileGet: s, FilePut: s, FileCmd: s, FileList: s}).Serve()
}

// shelfDesk is a desk whose server is s; its folder is "/".
func shelfDesk(t *testing.T, up bool, s shelf) *desk {
	t.Helper()
	return fakeDesk(t, up, s.serve)
}

func fakeDesk(t *testing.T, up bool, serve func(io.ReadWriteCloser)) *desk {
	t.Helper()
	d := &desk{up: up, from: "/", to: "/", news: make(chan struct{}, 1)}
	mac := &d.to
	if up {
		mac = &d.from
	}
	*mac = t.TempDir()
	t.Cleanup(func() {
		if got := parts(t, *mac); len(got) != 0 {
			t.Errorf("part files %q", got)
		}
	})
	d.open(t)
	connected(t, d.tab, serve)
	return d
}

func TestTransfers_Items(t *testing.T) {
	t.Parallel()
	ways(t, func(t *testing.T, d *desk) {
		at := func(name string) string { return filepath.Join(d.from, name) }
		put(t, at("file"), "file", 0o644)
		must(t, os.Symlink("file", at("link")))
		must(t, syscall.Mkfifo(at("pipe"), 0o644))
		put(t, at("gone"), "", 0o644)
		put(t, at("became a folder"), "", 0o644)
		put(t, at("became a link"), "", 0o644)
		must(t, os.Mkdir(at("folder"), 0o755))
		names := []string{"link", "pipe", "gone", "became a folder", "became a link", "file"}
		d.look(t)
		from, to := d.sides()
		id := func(name string) int { return find(t, d.folders[from], name).ID }
		must(t, os.Remove(at("gone")))
		must(t, os.Remove(at("became a folder")))
		must(t, os.Mkdir(at("became a folder"), 0o755))
		must(t, os.Remove(at("became a link")))
		must(t, os.Symlink("file", at("became a link")))
		var ids []int
		for _, name := range names {
			ids = append(ids, id(name))
		}
		target := Target{Folder: d.folders[to].ID}
		// Folders come later, and nothing is left out without a word.
		if p := d.tab.Transfer(from, d.folders[from].ID, append(slices.Clone(ids), id("folder")), target); p.Code != "failed" || p.Name != "folder" {
			t.Errorf("with a folder: %+v", p)
		}
		if p := d.tab.Transfer(from, d.folders[from].ID, []int{id("file"), 9999}, target); p.Reason != "it's no longer there" {
			t.Errorf("an unknown item: %+v", p)
		}
		if p := d.tab.Transfer(from, d.folders[from].ID, []int{id("file")}, Target{Folder: target.Folder, Item: 9999}); p.Reason != "it's no longer there" {
			t.Errorf("an unknown target: %+v", p)
		}
		if n := d.tab.State().Transfers.Rows; n != 0 {
			t.Errorf("%d rows of refused starts", n)
		}
		if p := d.tab.Transfer(from, d.folders[from].ID, ids, target); p.Code != "" {
			t.Fatalf("start: %+v", p)
		}
		d.over(t)
		if got, want := d.states(), "link link, pipe skipped, gone failed, became a folder failed, became a link link, file done"; got != want {
			t.Errorf("%s, want %s", got, want)
		}
		if r := d.row(t, "gone"); r.Reason != "it's no longer there" {
			t.Errorf("%+v", r)
		}
		if items, _ := os.ReadDir(d.to); len(items) != 1 {
			t.Errorf("arrived: %v", items)
		}
	})
	t.Run("a folder in the folder on show", func(t *testing.T) {
		t.Parallel()
		d := newDesk(t, true)
		put(t, filepath.Join(d.from, "file"), "file", 0o644)
		must(t, os.Mkdir(filepath.Join(d.to, "in"), 0o755))
		d.look(t)
		mac, srv := d.folders[Mac], d.folders[Server]
		if p := d.tab.Transfer(Mac, mac.ID, []int{find(t, mac, "file").ID}, Target{srv.ID, find(t, srv, "in").ID}); p.Code != "" {
			t.Fatal(p)
		}
		d.over(t)
		if got := content(t, filepath.Join(d.to, "in", "file")); got != "file" {
			t.Error(got)
		}
	})
	t.Run("a name this Mac can't hold", func(t *testing.T) {
		t.Parallel()
		d := shelfDesk(t, false, shelf{names: []string{"caf\xe9", "plain"}})
		d.start(t, `caf\xE9`, "plain")
		d.over(t)
		if r := d.row(t, `caf\xE9`); r.State != RowFailed || r.Reason != "this Mac can't use the name. Rename it on the server first" {
			t.Errorf("%+v", r)
		}
		if got := content(t, filepath.Join(d.to, "plain")); got != "plain" {
			t.Error(got)
		}
	})
}

func TestTransfers_Conflict(t *testing.T) {
	t.Parallel()
	old := time.Unix(1_700_000_000, 0)
	ways(t, func(t *testing.T, d *desk) {
		put(t, filepath.Join(d.to, "target"), "target", 0o644)
		must(t, os.Chtimes(filepath.Join(d.to, "target"), old, old))
		there := func(name string) string { return filepath.Join(d.to, name) }
		is := func(name, text string) func(t *testing.T) {
			return func(t *testing.T) {
				t.Helper()
				if got := content(t, there(name)); got != text {
					t.Errorf("%s has %.40q, want %q", name, got, text)
				}
			}
		}
		file := func(name string) {
			put(t, there(name), "old", 0o644)
			must(t, os.Chtimes(there(name), old, old))
		}
		now, folder := Stamp{3, old.Unix()}, filepath.Base(d.to)
		linked := "mac"
		if d.up {
			linked = there("target")
		}
		for _, c := range []struct {
			name, action, state string
			make                func(name string)
			want                Conflict
			after               func(t *testing.T)
		}{
			{"skipped.txt", "skip", RowSkipped, file, Conflict{Case: "file", KeepBoth: "skipped 2.txt", Now: now}, is("skipped.txt", "old")},
			{"both.tar.gz", "keep_both", RowDone, file, Conflict{Case: "file", KeepBoth: "both.tar 2.gz", Now: now}, func(t *testing.T) {
				is("both.tar.gz", "old")(t)
				is("both.tar 2.gz", "new both.tar.gz")(t)
			}},
			{"replaced", "replace", RowDone, file, Conflict{Case: "file", KeepBoth: "replaced 2", Now: now}, is("replaced", "new replaced")},
			{"folder", "keep_both", RowDone, func(name string) { must(t, os.Mkdir(there(name), 0o755)); must(t, os.Chtimes(there(name), old, old)) },
				Conflict{Case: "file_on_folder", KeepBoth: "folder 2", Now: Stamp{64, old.Unix()}}, is("folder 2", "new folder")},
			{"broken", "keep_both", RowDone, func(name string) { must(t, os.Symlink("nowhere", there(name))) },
				Conflict{Case: "link", KeepBoth: "broken 2"}, is("broken 2", "new broken")},
			{"to a folder", "skip", RowSkipped, func(name string) { must(t, os.Symlink(".", there(name))) },
				Conflict{Case: "link", KeepBoth: "to a folder 2"}, func(*testing.T) {}},
			{"pipe", "skip", RowSkipped, func(name string) { must(t, syscall.Mkfifo(there(name), 0o644)) },
				Conflict{Case: "other", KeepBoth: "pipe 2"}, func(*testing.T) {}},
			{"to a file", "replace", RowDone, func(name string) { must(t, os.Symlink("target", there(name))) },
				Conflict{Case: "file", KeepBoth: "to a file 2", Now: Stamp{6, old.Unix()}, Link: linked}, func(t *testing.T) {
					is("to a file", "new to a file")(t)
					info, err := os.Lstat(there("to a file"))
					must(t, err)
					if isLink := info.Mode()&fs.ModeSymlink != 0; isLink != d.up {
						t.Errorf("a link: %v", isLink)
					}
				}},
			{"ReadMe", "replace", RowDone, func(string) { file("README") },
				Conflict{Case: "file", Name: "README", KeepBoth: "ReadMe 2", Now: now, SameName: true}, is("README", "new ReadMe")},
		} {
			put(t, filepath.Join(d.from, c.name), "new "+c.name, 0o644)
			must(t, os.Chtimes(filepath.Join(d.from, c.name), old.Add(time.Hour), old.Add(time.Hour)))
			c.make(c.name)
			d.start(t, c.name)
			got := d.asked(t, c.name)
			if r := d.row(t, c.name); r.State != RowAsking {
				t.Errorf("%+v", r)
			}
			c.want.ID, c.want.New, c.want.Folder = got.ID, c.name, folder
			c.want.Then = Stamp{int64(4 + len(c.name)), old.Unix() + 3600}
			if c.want.Name == "" {
				c.want.Name = c.name
			}
			if c.want.Now == (Stamp{}) {
				c.want.Now = got.Now
			}
			if c.want.Case == "file_on_folder" {
				c.want.Now.Size = got.Now.Size
			}
			if got != c.want {
				t.Errorf("%s:\n%+v, want\n%+v", c.name, got, c.want)
			}
			if c.want.Case != "file" {
				d.tab.AnswerConflict(got.ID, "replace") // isn't offered
			}
			d.tab.AnswerConflict(got.ID, "nonsense")
			d.tab.AnswerConflict(got.ID+1, "skip")
			if s := d.tab.State(); s.Conflict == nil || *s.Conflict != got {
				t.Errorf("%s: after answers that count for nothing: %+v", c.name, s.Conflict)
			}
			d.tab.AnswerConflict(got.ID, c.action)
			d.tab.AnswerConflict(got.ID, "cancel") // late
			d.over(t)
			if r := d.row(t, c.name); r.State != c.state {
				t.Errorf("%+v, want %s", r, c.state)
			}
			if s := d.tab.State(); s.Conflict != nil {
				t.Errorf("%s: still asked %+v", c.name, s.Conflict)
			}
			c.after(t)
			d.tab.ClearTransfers()
		}
		is("target", map[bool]string{true: "new to a file", false: "target"}[d.up])(t)
	})
	t.Run("cancel", func(t *testing.T) {
		t.Parallel()
		d := newDesk(t, true)
		for _, name := range []string{"slow1", "slow2", "taken", "waits1", "waits2", "waits3"} {
			put(t, filepath.Join(d.from, name), name, 0o644)
		}
		put(t, filepath.Join(d.to, "taken"), "old", 0o644)
		d.srv.hold(reqOpen, "")
		d.start(t, "slow1")
		d.start(t, "slow2", "taken")
		q := d.asked(t, "taken")
		d.start(t, "waits1", "waits2")
		d.kept(t, d.srv, 3)
		d.tab.AnswerConflict(q.ID, "cancel")
		if got, want := d.states(), "slow1 running, slow2 cancelling, taken cancelled, waits1 running, waits2 waiting"; got != want {
			t.Errorf("%s, want %s", got, want)
		}
		d.srv.hold(reqOpen, "nothing")
		d.srv.release(t, "")
		d.over(t)
		if got, want := d.states(), "slow1 done, slow2 cancelled, taken cancelled, waits1 done, waits2 done"; got != want {
			t.Errorf("%s, want %s", got, want)
		}
		if got := content(t, filepath.Join(d.to, "taken")); got != "old" {
			t.Error(got)
		}
	})
	t.Run("two items with one name on this Mac", func(t *testing.T) {
		t.Parallel()
		d := shelfDesk(t, false, shelf{names: []string{"Name", "name"}})
		d.start(t, "Name", "name")
		d.until(t, "asked", func() bool { return d.tab.State().Conflict != nil })
		q := *d.tab.State().Conflict
		if q.Case != "file" || !q.SameName || !strings.EqualFold(q.New, q.Name) || q.New == q.Name {
			t.Errorf("%+v", q)
		}
		d.becomes(t, q.Name, RowDone)
		if got := content(t, filepath.Join(d.to, "name")); got != q.Name {
			t.Errorf("%q has the name", got)
		}
		d.tab.AnswerConflict(q.ID, "keep_both")
		d.over(t)
		if got := content(t, filepath.Join(d.to, q.KeepBoth)); got != q.New {
			t.Errorf("%s has %q", q.KeepBoth, got)
		}
	})
}

func TestTransfers_AskedAgain(t *testing.T) {
	t.Parallel()
	ways(t, func(t *testing.T, d *desk) {
		at := filepath.Join(d.to, "a.txt")
		put(t, filepath.Join(d.from, "a.txt"), "new", 0o644)
		put(t, at, "old", 0o644)
		d.start(t, "a.txt")
		first := d.asked(t, "a.txt")
		again := func(id int, action string) Conflict {
			t.Helper()
			d.tab.AnswerConflict(id, action)
			d.until(t, "asked again", func() bool { c := d.tab.State().Conflict; return c != nil && c.ID != id })
			return *d.tab.State().Conflict
		}
		put(t, at, "theirs", 0o644)
		second := again(first.ID, "replace")
		if second.Now.Size != 6 || second.KeepBoth != "a 2.txt" {
			t.Errorf("after a change: %+v", second)
		}
		put(t, filepath.Join(d.to, "a 2.txt"), "theirs too", 0o644)
		third := again(second.ID, "keep_both")
		if third.Name != "a.txt" || third.Now.Size != 6 || third.KeepBoth != "a 3.txt" {
			t.Errorf("after the name was taken: %+v", third)
		}
		if content(t, at) != "theirs" || content(t, filepath.Join(d.to, "a 2.txt")) != "theirs too" {
			t.Error("a file was touched")
		}
		must(t, os.Remove(at)) // then there is nothing to ask
		d.tab.AnswerConflict(third.ID, "replace")
		d.over(t)
		if r := d.row(t, "a.txt"); r.State != RowDone || content(t, at) != "new" {
			t.Errorf("%+v", r)
		}
	})
}

func TestTransfers_AskingHoldsNoPlace(t *testing.T) {
	t.Parallel()
	d := newDesk(t, true)
	names := []string{"ask1", "ask2", "slow1", "slow2", "slow3", "slow4"}
	for _, name := range names {
		put(t, filepath.Join(d.from, name), "new", 0o644)
	}
	put(t, filepath.Join(d.to, "ask1"), "old", 0o644)
	put(t, filepath.Join(d.to, "ask2"), "old", 0o644)
	d.srv.hold(reqOpen, "slow")
	d.start(t, names...)
	d.becomes(t, "slow3", RowRunning)
	if got, want := d.states(), "ask1 asking, ask2 asking, slow1 running, slow2 running, slow3 running, slow4 waiting"; got != want {
		t.Errorf("%s, want %s", got, want)
	}
	on := *d.tab.State().Conflict
	d.tab.AnswerConflict(on.ID, "skip")
	other := *d.tab.State().Conflict
	if on.New == other.New || !strings.HasPrefix(on.New, "ask") || !strings.HasPrefix(other.New, "ask") {
		t.Errorf("asked %+v, then %+v", on, other)
	}
	// Its answer waits for a place, and gets the next one.
	d.tab.AnswerConflict(other.ID, "replace")
	if r := d.row(t, other.New); r.State != RowWaiting {
		t.Errorf("%+v", r)
	}
	d.kept(t, d.srv, 3)
	d.srv.release(t, "slow1")
	d.becomes(t, other.New, RowDone)
	d.kept(t, d.srv, 3)
	d.srv.release(t, "slow")
	d.over(t)
}

func TestTransfers_NoSwapAsksEvenAfterAll(t *testing.T) {
	t.Parallel()
	d := newDesk(t, true, "-P", "posix-rename")
	for _, name := range []string{"one", "two"} {
		put(t, filepath.Join(d.from, name), "new", 0o644)
		put(t, filepath.Join(d.to, name), "old", 0o600)
	}
	must(t, os.Symlink("two", filepath.Join(d.to, "link")))
	put(t, filepath.Join(d.from, "link"), "through the link", 0o644)
	d.start(t, "one", "link")
	// The name in the warning is the one the copy will have, in the folder where it will be.
	gaps := map[string]string{"one": ".one.", "link": ".two."}
	for last := 0; len(gaps) > 0; { // both run at once: either can ask first
		var q Conflict
		d.until(t, "asked again", func() bool {
			if c := d.tab.State().Conflict; c != nil {
				q = *c
			}
			return q.ID != 0 && q.ID != last
		})
		gap, ok := gaps[q.New]
		if !ok || !strings.HasPrefix(q.Gap, gap) || !strings.HasSuffix(q.Gap, ".portty-part") {
			t.Fatalf("%+v", q)
		}
		delete(gaps, q.New)
		last = q.ID
		d.tab.AnswerConflict(q.ID, "replace")
	}
	d.over(t)
	if content(t, filepath.Join(d.to, "one")) != "new" || content(t, filepath.Join(d.to, "two")) != "through the link" {
		t.Error("not replaced")
	}
}

func TestTransfers_Cancel(t *testing.T) {
	t.Parallel()
	ways(t, func(t *testing.T, d *desk) {
		names := []string{"slow1", "slow2", "slow3", "never1", "never2"}
		for _, name := range names {
			put(t, filepath.Join(d.from, name), long, 0o644)
		}
		d.look(t)
		d.srv.hold(reqOpen, "slow")
		d.start(t, names...)
		opened := false
		d.srv.mu.Lock()
		keep := d.srv.keep
		d.srv.keep = func(packet []byte) bool {
			opened = opened || packet[4] == reqOpen && strings.Contains(string(packet), "never")
			return keep(packet)
		}
		d.srv.mu.Unlock()
		d.kept(t, d.srv, 3)
		d.tab.CancelTransfers([]int{d.row(t, "never1").ID, d.row(t, "slow2").ID})
		if got, want := d.states(), "slow1 running, slow2 cancelling, slow3 running, never1 cancelled, never2 waiting"; got != want {
			t.Errorf("%s, want %s", got, want)
		}
		d.tab.CancelTransfers(nil)
		if got, want := d.states(), "slow1 cancelling, slow2 cancelling, slow3 cancelling, never1 cancelled, never2 cancelled"; got != want {
			t.Errorf("%s, want %s", got, want)
		}
		d.srv.release(t, "slow")
		d.over(t)
		if s := d.tab.State(); s.Link != LinkUp || s.Transfers.Retry != 5 || s.Transfers.Size != 0 {
			t.Errorf("%+v", s)
		}
		d.look(t) // the link is as it was
		if _, to := d.sides(); len(d.folders[to].Items) != 0 {
			t.Errorf("arrived: %v", names)
		}
		d.srv.mu.Lock()
		defer d.srv.mu.Unlock()
		if opened {
			t.Error("a row that was cancelled while it waited opened something")
		}
	})
}

func TestTransfers_CancelStalled(t *testing.T) {
	t.Parallel()
	stall := func(t *testing.T) *desk {
		d := newDesk(t, true)
		put(t, filepath.Join(d.from, "file"), long, 0o644)
		put(t, filepath.Join(d.from, "other"), "other", 0o644)
		frozen := make(chan struct{})
		d.srv.onRequest(reqWrite, pass, func() { d.srv.signal(syscall.SIGSTOP); close(frozen) })
		d.start(t, "file")
		<-frozen
		quick(t, "all of it", func() {
			d.tab.CancelTransfers(nil)
			if r := d.row(t, "file"); r.State != RowCancelling || r.Retry {
				t.Errorf("%+v", r)
			}
			mac, srv := d.folders[Mac], d.folders[Server]
			if p := d.tab.Transfer(Mac, mac.ID, []int{find(t, mac, "other").ID}, Target{Folder: srv.ID}); p.Code != "" {
				t.Errorf("start: %+v", p)
			}
			d.tab.CancelTransfers([]int{d.row(t, "other").ID})
			goTo(t, d.tab, Where{Folder: mac.ID})
		})
		return d
	}
	t.Run("thawed", func(t *testing.T) {
		t.Parallel()
		d := stall(t)
		d.srv.signal(syscall.SIGCONT)
		if r := d.becomes(t, "file", RowCancelled); r.Part != "" || !r.Retry {
			t.Errorf("%+v", r)
		}
		d.over(t)
	})
	t.Run("killed", func(t *testing.T) {
		t.Parallel()
		d := stall(t)
		d.lose()
		r := d.becomes(t, "file", RowCancelled)
		d.over(t)
		if d.parts = parts(t, d.to); len(d.parts) != 1 || r.Part != d.parts[0] || r.Whole || r.Reason != "" {
			t.Errorf("%+v, left %q", r, d.parts)
		}
	})
}

func TestTransfers_LostLink(t *testing.T) {
	t.Parallel()
	d := newDesk(t, true)
	names := []string{"taken", "written", "slow1", "slow2", "waits"}
	for _, name := range names {
		put(t, filepath.Join(d.from, name), name, 0o644)
	}
	put(t, filepath.Join(d.to, "taken"), "old", 0o644)
	foreign := partName("written")
	put(t, filepath.Join(d.to, foreign), "theirs", 0o644)
	d.parts = []string{foreign}
	d.srv.hold(reqWrite, "") // so each has its part file
	d.start(t, names...)
	d.asked(t, "taken")
	d.kept(t, d.srv, 3)
	d.lose()
	if s := d.tab.State(); s.Link != LinkLost || s.Conflict != nil {
		t.Errorf("%+v", s)
	}
	d.over(t)
	for _, name := range names {
		r := d.row(t, name)
		if left := r.Part != ""; r.State != RowFailed || r.Reason != "the connection was lost" || !r.Retry || r.Whole || left != slices.Contains(names[1:4], name) {
			t.Errorf("%+v", r)
		}
		if r.Part != "" && !slices.Contains(parts(t, d.to), r.Part) {
			t.Errorf("%s isn't there", r.Part)
		}
	}
	d.tab.RetryTransfers(nil) // there is nothing to retry with
	from, to := d.folders[Mac], d.folders[Server]
	if p := d.tab.Transfer(Mac, from.ID, []int{find(t, from, "waits").ID}, Target{Folder: to.ID}); p.Reason != "the connection was lost" {
		t.Errorf("a start without a link: %+v", p)
	}
	before := d.states()

	d.reconnect(t)
	if got := d.states(); got != before {
		t.Errorf("after Reconnect: %s", got)
	}
	for _, name := range names {
		if r := d.row(t, name); r.Part != "" {
			t.Errorf("still named: %+v", r)
		}
	}
	if got := parts(t, d.to); !slices.Equal(got, d.parts) {
		t.Errorf("left %q", got)
	}
	if items, _ := os.ReadDir(d.to); len(items) != 2 || content(t, filepath.Join(d.to, "taken")) != "old" {
		t.Errorf("there now: %v", items)
	}

	// Another server gets no request about what was left on this one.
	d.tab.RetryTransfers([]int{d.row(t, "written").ID})
	d.becomes(t, "written", RowDone)
	d.tab.RetryTransfers([]int{d.row(t, "slow1").ID})
	d.becomes(t, "slow1", RowDone)
	put(t, filepath.Join(d.from, "last"), "last", 0o644)
	d.srv.hold(reqWrite, "")
	d.start(t, "last")
	d.kept(t, d.srv, 1)
	d.lose()
	r := d.becomes(t, "last", RowFailed)
	d.srv = startServer(t)
	d.srv.remote.at = "elsewhere"
	d.tab.up(d.srv.remote, nil)
	d.tab.queue.working.Wait()
	if got := d.row(t, "last").Part; got != r.Part || !slices.Contains(parts(t, d.to), got) {
		t.Errorf("another server was asked to remove it: %q", got)
	}
	d.lose()
	d.reconnect(t)
}

// cutInGap cuts the link of a row in the gap of a replacement, as in TestWrite_CutInTheGap.
func cutInGap(t *testing.T, d *desk, name string, cut func(*server)) Row {
	t.Helper()
	put(t, filepath.Join(d.to, name), "old", 0o644)
	d.start(t, name)
	q := d.asked(t, name)
	if cut != nil {
		cut(d.srv)
	}
	d.tab.AnswerConflict(q.ID, "replace")
	r := d.becomes(t, name, RowFailed)
	if r.Part != q.Gap || !r.Whole {
		t.Fatalf("%+v, want %q", r, q.Gap)
	}
	d.parts = append(d.parts, r.Part)
	slices.Sort(d.parts)
	return r
}

func TestTransfers_KeptPart(t *testing.T) {
	t.Parallel()
	afterRemove := func(s *server) {
		gone := false
		s.hook(func(kind byte) verdict {
			if gone {
				return sever
			}
			gone = kind == reqRemove
			return pass
		})
	}
	noSwap := []string{"-P", "posix-rename"}
	kept := func(t *testing.T, d *desk, r Row) {
		t.Helper()
		if got := content(t, filepath.Join(d.to, r.Part)); got != long {
			t.Errorf("%s has %d bytes, want %d", r.Part, len(got), len(long))
		}
		for _, now := range d.tab.Transfers(0, 100) {
			if now.ID == r.ID {
				if now.Retry = r.Retry; now != r {
					t.Errorf("%+v, before %+v", now, r)
				}
				return
			}
		}
		t.Errorf("no row names %s", r.Part)
	}
	for name, c := range map[string]struct {
		args []string
		cut  func(*server)
		old  bool // it is still there
	}{
		"a": {noSwap, func(s *server) { s.onRequest(reqRemove, lose, nil) }, false},
		"b": {noSwap, func(s *server) { s.onRequest(reqRemove, sever, nil) }, true},
		"c": {noSwap, afterRemove, false},
		"d": {[]string{"-P", "posix-rename,remove"}, nil, true},
	} {
		start := func(t *testing.T) (*desk, Row) {
			t.Helper()
			t.Parallel()
			d := newDesk(t, true, c.args...)
			put(t, filepath.Join(d.from, "name"), long, 0o644)
			r := cutInGap(t, d, "name", c.cut)
			if r.Unsure || !r.Retry {
				t.Errorf("%+v", r)
			}
			return d, r
		}
		t.Run(name+", cancel", func(t *testing.T) {
			d, r := start(t)
			d.tab.CancelTransfers(nil)
			d.tab.CancelTransfers([]int{r.ID})
			kept(t, d, r)
		})
		t.Run(name+", reconnect", func(t *testing.T) {
			d, r := start(t)
			d.lose()
			d.reconnect(t)
			kept(t, d, r)
		})
		t.Run(name+", retry", func(t *testing.T) {
			d, r := start(t)
			d.lose()
			d.reconnect(t)
			d.tab.RetryTransfers([]int{r.ID})
			if now := d.tab.Transfers(0, 9); len(now) != 2 || now[0].Retry || now[1].ID == r.ID || now[1].Whole || now[1].Part != "" {
				t.Fatalf("%+v", now)
			}
			if c.old {
				d.tab.AnswerConflict(d.asked(t, "name").ID, "skip")
			}
			d.over(t)
			kept(t, d, r)
			d.tab.RetryTransfers(nil) // the old row isn't started again
			if now := d.tab.Transfers(0, 9); len(now) != 2 {
				t.Errorf("%+v", now)
			}
			d.start(t) // nor does a new start take it away
			kept(t, d, r)
		})
		t.Run(name+", close", func(t *testing.T) {
			d, r := start(t)
			d.tab.tabs.Close(d.tab.ID)
			kept(t, d, r)
		})
	}
	t.Run("cancel while the server is frozen in the gap", func(t *testing.T) {
		for _, killed := range []bool{true, false} {
			t.Run(fmt.Sprint("killed ", killed), func(t *testing.T) {
				t.Parallel()
				d := newDesk(t, true, noSwap...)
				put(t, filepath.Join(d.from, "name"), long, 0o644)
				put(t, filepath.Join(d.to, "name"), "old", 0o644)
				d.start(t, "name")
				q := d.asked(t, "name")
				frozen := make(chan struct{})
				d.srv.onRequest(reqRemove, pass, func() { d.srv.signal(syscall.SIGSTOP); close(frozen) })
				d.tab.AnswerConflict(q.ID, "replace")
				<-frozen
				d.tab.CancelTransfers(nil)
				if got := d.states(); got != "name cancelling" {
					t.Error(got)
				}
				if !killed { // too late to cancel: the new file is there
					d.srv.signal(syscall.SIGCONT)
					d.becomes(t, "name", RowDone)
					if content(t, filepath.Join(d.to, "name")) != long {
						t.Error("not replaced")
					}
					return
				}
				d.lose()
				r := d.becomes(t, "name", RowFailed)
				if d.parts = []string{q.Gap}; !r.Whole || r.Part != q.Gap {
					t.Errorf("%+v", r)
				}
				d.reconnect(t)
				kept(t, d, r)
			})
		}
	})
	t.Run("two cuts in a row", func(t *testing.T) {
		t.Parallel()
		d := newDesk(t, true, noSwap...)
		put(t, filepath.Join(d.from, "name"), long, 0o644)
		first := cutInGap(t, d, "name", afterRemove)
		d.lose()
		d.reconnect(t)
		put(t, filepath.Join(d.to, "name"), "theirs", 0o644)
		d.tab.RetryTransfers(nil)
		q := d.asked(t, "name")
		afterRemove(d.srv)
		d.tab.AnswerConflict(q.ID, "replace")
		second := d.becomes(t, "name", RowFailed)
		if second.ID == first.ID || second.Part != q.Gap || first.Part == second.Part {
			t.Errorf("%+v, then %+v", first, second)
		}
		d.parts = append(d.parts, second.Part)
		slices.Sort(d.parts)
		d.lose()
		d.reconnect(t)
		kept(t, d, first)
		kept(t, d, second)
	})
	t.Run("e, the rename isn't answered", func(t *testing.T) {
		t.Parallel()
		d := newDesk(t, true, noSwap...)
		put(t, filepath.Join(d.from, "name"), long, 0o644)
		r := cutInGap(t, d, "name", func(s *server) { s.onRequest(reqRename, lose, nil) })
		d.parts = nil // it was carried out
		if !r.Unsure {
			t.Errorf("%+v", r)
		}
		d.srv.kill()
		if got := content(t, filepath.Join(d.to, "name")); got != long {
			t.Errorf("%d bytes", len(got))
		}
	})
}

func TestTransfers_Owner(t *testing.T) {
	t.Parallel()
	type owners map[string]uint32 // "/" is the home folder, "made" what is created
	for name, c := range map[string]struct {
		user   string
		owners owners
		made   bool // the tab has created a file before
		want   bool
	}{
		"another's":                           {"me", owners{"/": 501, "file": 502}, false, true},
		"root's":                              {"me", owners{"/": 501, "file": 0}, false, true},
		"mine":                                {"me", owners{"/": 501, "file": 501}, false, false},
		"home is root's":                      {"me", owners{"/": 0, "file": 501}, false, false},
		"home is root's, and I am root":       {"root", owners{"/": 0, "file": 501}, false, true},
		"no owners":                           {"me", nil, false, false},
		"home is root's, after the first":     {"me", owners{"/": 0, "made": 501, "file": 502}, true, true},
		"mine after the first":                {"me", owners{"/": 0, "made": 501, "file": 501}, true, false},
		"home is a third's, after the first":  {"me", owners{"/": 502, "made": 501, "file": 501}, true, false},
		"home is a third's, before the first": {"me", owners{"/": 502, "made": 501, "file": 501}, false, true}, // the limit that is told
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := shelf{names: []string{"file"}}
			if c.owners != nil {
				s.owner = func(name string) uint32 {
					if strings.HasSuffix(name, ".portty-part") {
						name = "made"
					}
					return c.owners[name]
				}
			}
			d := shelfDesk(t, true, s)
			d.tab.mu.Lock()
			server := d.tab.server.side.(remote)
			server.user = c.user
			d.tab.server.side = server
			d.tab.mu.Unlock()
			put(t, filepath.Join(d.from, "file"), "new", 0o644)
			if c.made {
				put(t, filepath.Join(d.from, "first"), "first", 0o644)
				d.start(t, "first")
				d.over(t)
			}
			d.start(t, "file")
			if q := d.asked(t, "file"); q.Owner != c.want {
				t.Errorf("%+v", q)
			}
		})
	}
}

func TestTransfers_Retry(t *testing.T) {
	t.Parallel()
	ways(t, func(t *testing.T, d *desk) {
		for _, name := range []string{"bad", "slow", "slow too", "fine"} {
			put(t, filepath.Join(d.from, name), "new "+name, 0o644)
		}
		must(t, os.Chmod(filepath.Join(d.from, "bad"), 0))
		d.srv.hold(reqOpen, "slow")
		d.start(t, "bad", "slow", "slow too", "fine")
		d.becomes(t, "bad", RowFailed)
		d.becomes(t, "fine", RowDone)
		d.kept(t, d.srv, 2)
		d.tab.CancelTransfers(nil)
		d.srv.hold(reqOpen, "nothing")
		d.srv.release(t, "slow")
		d.over(t)
		if got, want := d.states(), "bad failed, slow cancelled, slow too cancelled, fine done"; got != want {
			t.Errorf("%s, want %s", got, want)
		}
		must(t, os.Chmod(filepath.Join(d.from, "bad"), 0o644))
		put(t, filepath.Join(d.to, "slow"), "theirs", 0o644)
		id := d.row(t, "bad").ID
		d.tab.RetryTransfers([]int{id, d.row(t, "fine").ID})
		if r := d.becomes(t, "bad", RowDone); r.ID != id || r.Reason != "" || r.Retry {
			t.Errorf("%+v", r)
		}
		if got := d.row(t, "slow").State; got != RowCancelled {
			t.Errorf("slow is %s", got)
		}
		d.tab.RetryTransfers(nil)
		d.tab.AnswerConflict(d.asked(t, "slow").ID, "keep_both")
		d.over(t)
		for name, want := range map[string]string{"bad": "new bad", "slow": "theirs", "slow 2": "new slow", "slow too": "new slow too", "fine": "new fine"} {
			if got := content(t, filepath.Join(d.to, name)); got != want {
				t.Errorf("%s has %q", name, got)
			}
		}
	})
}

func TestTransfers_Folders(t *testing.T) {
	t.Parallel()
	ways(t, func(t *testing.T, d *desk) {
		for _, name := range []string{"a", "b", "slow"} {
			put(t, filepath.Join(d.from, name), name, 0o644)
		}
		d.srv.hold(reqOpen, "slow")
		d.start(t, "a", "b", "slow")
		d.becomes(t, "a", RowDone)
		d.becomes(t, "b", RowDone)
		_, to := d.sides()
		got := func() int {
			s := d.tab.State()
			if other := s.MacGot + s.ServerGot; to == Mac && other != s.MacGot || to == Server && other != s.ServerGot {
				t.Errorf("the other side got something: %+v", s)
			}
			return s.MacGot + s.ServerGot
		}
		clock := time.Unix(1e9, 0)
		at := func(ms, want int) {
			t.Helper()
			d.tab.tick(clock.Add(time.Duration(ms) * time.Millisecond))
			if got := got(); got != want {
				t.Errorf("after %d ms: %d, want %d", ms, got, want)
			}
		}
		at(0, 1)
		f, p := d.tab.Go(to, Where{Folder: d.folders[to].ID})
		if p.Code != "" || !slices.Equal(names(f), []string{"a", "b"}) {
			t.Errorf("%+v %+v", f, p)
		}
		at(500, 1)
		d.kept(t, d.srv, 1)
		d.srv.release(t, "slow")
		d.over(t)
		at(999, 1)
		at(1500, 2)
		at(9000, 2)

		// One that isn't on show isn't read.
		put(t, filepath.Join(d.from, "c"), "c", 0o644)
		must(t, os.Mkdir(filepath.Join(d.to, "in"), 0o755))
		d.start(t, "c")
		if _, p := d.tab.Go(to, Where{Typed: filepath.Join(d.to, "in")}); p.Code != "" {
			t.Fatalf("%+v", p)
		}
		d.over(t)
		at(20_000, 2)
	})
}

func TestTransfers_Progress(t *testing.T) {
	t.Parallel()
	d := newDesk(t, true)
	put(t, filepath.Join(d.from, "file"), "x", 0o644)
	put(t, filepath.Join(d.from, "waits"), "waits", 0o644)
	d.srv.hold(reqOpen, "file")
	d.start(t, "file")
	d.kept(t, d.srv, 1)
	d.tab.mu.Lock()
	r := d.tab.queue.rows[0]
	r.Size = 1 << 30
	d.tab.mu.Unlock()

	clock := time.Unix(1e9, 0)
	told := func() int { d.mu.Lock(); defer d.mu.Unlock(); return len(d.told) }
	before := told()
	const ticks = 20
	for i := range ticks { // 1 MB in each half second
		r.copied.Store(int64(i) * 1e6)
		if !d.tab.tick(clock) {
			t.Error("says that nothing more comes")
		}
		clock = clock.Add(tickEvery)
	}
	if now := d.row(t, "file"); now.State != RowRunning || now.Bytes != (ticks-1)*1e6 || now.Speed != 2e6 {
		t.Errorf("%+v", now)
	}
	if s := d.tab.State().Transfers; s.Bytes != (ticks-1)*1e6 || s.Size != 1<<30 || s.Speed != 2e6 {
		t.Errorf("%+v", s)
	}
	if n := told() - before; n > ticks {
		t.Errorf("%d events in %d half seconds", n, ticks)
	}
	// The speed is that of the last 5 seconds, not of the whole.
	last := clock.Add(-tickEvery)
	d.tab.tick(last.Add(2500 * time.Millisecond))
	if now := d.row(t, "file"); now.Speed != 1e6 || now.State != RowRunning {
		t.Errorf("%+v", now)
	}
	d.tab.tick(last.Add(stallAfter - time.Millisecond))
	if now := d.row(t, "file"); now.State != RowRunning || now.Speed != 0 {
		t.Errorf("%+v", now)
	}
	d.tab.tick(last.Add(stallAfter))
	if now := d.row(t, "file"); now.State != RowStalled || now.Bytes != (ticks-1)*1e6 {
		t.Errorf("%+v", now)
	}
	before = told()
	d.tab.tick(last.Add(stallAfter + tickEvery))
	if told() != before {
		t.Error("told that nothing changed")
	}
	if s := d.tab.State().Transfers; s.Unfinished != 1 {
		t.Errorf("%+v", s)
	}
	r.copied.Add(1)
	d.tab.tick(last.Add(stallAfter + 2*tickEvery))
	if now := d.row(t, "file"); now.State != RowRunning {
		t.Errorf("%+v", now)
	}
	d.srv.release(t, "file")
	d.over(t)
}

func TestTransfers_Unfinished(t *testing.T) {
	t.Parallel()
	d := newDesk(t, true)
	for _, name := range []string{"slow1", "slow2", "slow3", "waits", "taken", "done"} {
		put(t, filepath.Join(d.from, name), name, 0o644)
	}
	put(t, filepath.Join(d.to, "taken"), "old", 0o644)
	tabs := d.tab.tabs
	other := tabs.Open(sshconn.Target{Host: "h"}, "id:c2", d.from)
	second := d.serve(t, other)
	is := func(want int) {
		t.Helper()
		if got := tabs.Unfinished(); got != want {
			t.Errorf("%d unfinished, want %d: %s", got, want, d.states())
		}
	}
	is(0)
	d.start(t, "done")
	d.over(t)
	is(0)
	d.srv.hold(reqOpen, "slow")
	d.start(t, "taken", "slow1", "slow2", "slow3", "waits")
	d.asked(t, "taken")
	d.becomes(t, "slow3", RowRunning)
	is(5)
	d.kept(t, d.srv, 3) // else slow1 can end before it asks the server for anything
	d.tab.CancelTransfers([]int{d.row(t, "slow1").ID})
	is(5)

	second.hold(reqOpen, "slow")
	mac, p := other.Go(Mac, Where{})
	srv, sp := other.Go(Server, Where{Typed: d.to})
	if p.Code != "" || sp.Code != "" {
		t.Fatal(p, sp)
	}
	if p := other.Transfer(Mac, mac.ID, []int{find(t, mac, "slow1").ID}, Target{Folder: srv.ID}); p.Code != "" {
		t.Fatal(p)
	}
	is(6)
	d.kept(t, second, 1)
	second.kill()
	tabs.Close(other.ID)
	is(5)
	d.srv.hold(reqOpen, "nothing")
	d.srv.release(t, "slow")
	d.tab.AnswerConflict(d.asked(t, "taken").ID, "skip")
	d.over(t)
	is(0)
}

// A tab that closes gives its rows the time to clear up, and takes no new ones.
func TestTransfers_Close(t *testing.T) {
	t.Parallel()
	ways(t, func(t *testing.T, d *desk) {
		put(t, filepath.Join(d.from, "file"), long, 0o644)
		put(t, filepath.Join(d.from, "waits"), "waits", 0o644)
		kind := byte(reqWrite)
		if !d.up {
			kind = 5 // read
		}
		d.srv.hold(kind, "")
		d.start(t, "file")
		d.kept(t, d.srv, 1)
		if got := len(parts(t, d.to)); got != 1 {
			t.Fatalf("%d part files", got)
		}
		d.tab.stopTransfers()
		from, to := d.sides()
		f := d.folders[from]
		if p := d.tab.Transfer(from, f.ID, []int{find(t, f, "waits").ID}, Target{Folder: d.folders[to].ID}); p.Code == "" {
			t.Error("a tab that closes took a new row")
		}
		d.srv.hold(kind, "nothing")
		go d.srv.release(t, "")
		d.tab.tabs.Close(d.tab.ID)
		if items, err := os.ReadDir(d.to); err != nil || len(items) != 0 {
			t.Errorf("left %v, %v", items, err)
		}
	})
}
