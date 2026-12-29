package sftptab

// Phase 30 (SFTP-08): permissions on the server. Only the bits that were touched change, on
// the items that were named. The server is macOS's own sftp-server below the test's folder;
// bits that a system may refuse are seen on an invented one, which records what it is told.

import (
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"slices"
	"sync"
	"testing"

	"github.com/pkg/sftp"
)

const reqSetstat = 9

// modes is a server that has only names and modes.
type modes struct {
	mu   sync.Mutex
	tree map[string]fs.FileMode
	okay string // it answers an LSTAT of this with OK and nothing else
	told []string
}

func (m *modes) Filelist(q *sftp.Request) (sftp.ListerAt, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if q.Method != "List" {
		mode, ok := m.tree[q.Filepath]
		if q.Filepath == "/" {
			mode, ok = fs.ModeDir|0o755, true
		}
		switch {
		case !ok:
			return nil, os.ErrNotExist
		case q.Filepath == m.okay:
			return nil, sftp.ErrSSHFxOk
		}
		return lying{items: []fs.FileInfo{claimed{path.Base(q.Filepath), mode}}}, nil
	}
	var all []fs.FileInfo
	for _, name := range slices.Sorted(maps.Keys(m.tree)) {
		all = append(all, claimed{path.Base(name), m.tree[name]})
	}
	return lying{items: all}, nil
}
func (m *modes) Lstat(q *sftp.Request) (sftp.ListerAt, error) { return m.Filelist(q) }
func (m *modes) Filecmd(q *sftp.Request) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.told = append(m.told, fmt.Sprintf("%s %s %o", q.Method, q.Filepath, q.Attributes().Mode))
	return nil
}

func TestChmod(t *testing.T) {
	t.Parallel()
	start := func(t *testing.T, lines ...string) *bench {
		t.Helper()
		b := newBench(t, Server)
		plant(t, b.dir, lines...)
		return b
	}
	set := func(t *testing.T, b *bench, on, off uint32, names ...string) Changed {
		t.Helper()
		var ids []int
		for _, name := range names {
			ids = append(ids, find(t, b.on, name).ID)
		}
		return b.tab.SetPermissions(b.on.ID, ids, on, off)
	}
	is := func(t *testing.T, b *bench, name string, want fs.FileMode) {
		t.Helper()
		info, err := os.Lstat(b.at(name))
		must(t, err)
		if got := info.Mode() &^ fs.ModeType; got != want {
			t.Errorf("%s has %v, want %v", name, got, want)
		}
	}

	t.Run("one", func(t *testing.T) {
		b := start(t, "a=x", "b=x")
		b.show(t, "")
		set(t, b, 0o020, 0o004, "a").is(t, "", "", "")
		is(t, b, "a", 0o660)
		is(t, b, "b", 0o644)
		if a := find(t, b.on, "a"); b.again(t, a.ID).Mode != 0o660 {
			t.Error("another read doesn't show it")
		}
	})

	t.Run("several, by the bits they have now", func(t *testing.T) {
		b := start(t, "a=x", "b=x", "dir/in=x")
		must(t, os.Chmod(b.at("b"), 0o600))
		b.show(t, "")
		must(t, os.Chmod(b.at("a"), 0o666)) // since it was read
		set(t, b, 0o100, 0o002, "a", "b", "dir").is(t, "", "", "")
		is(t, b, "a", 0o764)
		is(t, b, "b", 0o700)
		is(t, b, "dir", 0o755)
		is(t, b, "dir/in", 0o644)
	})

	t.Run("nothing is sent for what is so already", func(t *testing.T) {
		b := start(t, "a=x")
		b.show(t, "")
		b.srv.onRequest(reqSetstat, deny, nil)
		set(t, b, 0o600, 0o002, "a").is(t, "", "", "")
	})

	t.Run("a real sticky bit", func(t *testing.T) {
		b := start(t, "dir/in=x")
		must(t, os.Chmod(b.at("dir"), 0o755|fs.ModeSticky))
		b.show(t, "")
		set(t, b, 0o020, 0, "dir").is(t, "", "", "")
		is(t, b, "dir", 0o775|fs.ModeSticky)
	})

	t.Run("links are left out", func(t *testing.T) {
		b := start(t, "a=x", "target=x", "link>target", "dir/in=x", "to-dir>dir")
		b.show(t, "")
		set(t, b, 0o111, 0, "link", "a", "to-dir").is(t, "", "", "")
		is(t, b, "a", 0o755)
		is(t, b, "target", 0o644)
		is(t, b, "dir", 0o755)
	})

	t.Run("something else by now", func(t *testing.T) {
		b := start(t, "a=x", "b=x", "dir/", "target=x", "gone=x")
		b.show(t, "")
		for _, name := range []string{"a", "dir", "gone"} {
			must(t, os.Remove(b.at(name)))
		}
		plant(t, b.dir, "a>target", "dir=x")
		c := set(t, b, 0o111, 0, "a", "dir", "gone", "b")
		c.is(t, "failed", errTaken.Error(), "a")
		if c.Failed != 3 {
			t.Errorf("%+v", c)
		}
		is(t, b, "target", 0o644)
		is(t, b, "dir", 0o644)
		is(t, b, "b", 0o755)
	})

	t.Run("one refused of three", func(t *testing.T) {
		b := start(t, "a=x", "b=x", "c=x")
		b.show(t, "")
		n := 0
		b.srv.hook(func(kind byte) verdict {
			if kind == reqSetstat {
				if n++; n == 2 {
					return deny
				}
			}
			return pass
		})
		c := set(t, b, 0, 0o044, "a", "b", "c")
		if c.Failed != 1 || c.Problem.Code != "failed" || c.Problem.Name != "b" || c.Problem.Reason == "" {
			t.Errorf("%+v", c)
		}
		is(t, b, "a", 0o600)
		is(t, b, "b", 0o644)
		is(t, b, "c", 0o600)
	})

	t.Run("a lost link", func(t *testing.T) {
		b := start(t, "a=x", "b=x", "c=x")
		b.show(t, "")
		b.srv.onRequest(reqSetstat, sever, nil)
		c := set(t, b, 0, 0o044, "a", "b", "c")
		c.is(t, "failed", lostLink, "a")
		if c.Failed != 3 {
			t.Errorf("%+v", c)
		}
		for _, name := range []string{"a", "b", "c"} {
			is(t, b, name, 0o644)
		}
	})

	t.Run("only items on show, and only the nine bits", func(t *testing.T) {
		b := start(t, "a=x", "dir/in=x")
		b.show(t, "dir")
		in := find(t, b.on, "in").ID
		b.show(t, "")
		a := find(t, b.on, "a").ID
		if in == a {
			t.Fatal("the test needs two IDs")
		}
		for what, c := range map[string]Changed{
			"an item of another folder": b.tab.SetPermissions(b.on.ID, []int{a, in}, 0o111, 0),
			"no such folder":            b.tab.SetPermissions(b.on.ID+99, []int{a}, 0o111, 0),
			"setuid on":                 b.tab.SetPermissions(b.on.ID, []int{a}, 0o4111, 0),
			"sticky off":                b.tab.SetPermissions(b.on.ID, []int{a}, 0o111, 0o1000),
			"on and off":                b.tab.SetPermissions(b.on.ID, []int{a}, 0o111, 0o001),
		} {
			if c.Problem.Code != "failed" || c.Problem.Reason == "" {
				t.Errorf("%s: %+v", what, c)
			}
		}
		is(t, b, "a", 0o644)
		is(t, b, "dir/in", 0o644)
	})

	t.Run("special bits stay, and answers that say nothing", func(t *testing.T) {
		m := &modes{okay: "/mute", tree: map[string]fs.FileMode{
			"/dir":  fs.ModeDir | fs.ModeSetgid | fs.ModeSticky | 0o775,
			"/mute": 0o644,
			"/none": fs.ModeIrregular, // the library sends 0 for it
			"/tool": fs.ModeSetuid | 0o755,
		}}
		tab := openTab(t, t.TempDir())
		connected(t, tab, func(c io.ReadWriteCloser) {
			_ = sftp.NewRequestServer(c, sftp.Handlers{FileCmd: m, FileList: m}).Serve()
		})
		b := &bench{desk: &desk{tab: tab}, side: Server, on: goServer(t, tab, Where{Typed: "/"})}
		c := set(t, b, 0o020, 0o005, "dir", "tool")
		c.is(t, "", "", "")
		set(t, b, 0o020, 0o005, "none").is(t, "failed", errNoMode.Error(), "none")
		set(t, b, 0o020, 0o005, "mute").is(t, "failed", errAnswer.Error(), "mute")
		if want := []string{"Setstat /dir 3770", "Setstat /tool 4770"}; !slices.Equal(m.told, want) {
			t.Errorf("told %q", m.told)
		}
	})
}
