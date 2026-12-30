package sftptab

// Phase 30 (SFTP-06, SFTP-10): new folders, new names and moves on both sides, and that
// none of them ever takes the place of something. The server is macOS's own sftp-server
// over the pipe of write_test.go; one that tells capitals apart, and one with names that
// aren't text, is pkg/sftp's in memory. Tests that set a package variable don't run in
// parallel.

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/pkg/sftp"
	"golang.org/x/sys/unix"

	"github.com/scottkw/portty/internal/sshconn"
)

// bench is a folder on one side of a tab.
type bench struct {
	*desk
	side, dir string
	on        Folder // the one on show, somewhere in dir
}

func newBench(t *testing.T, side string) *bench {
	t.Helper()
	b := &bench{desk: newDesk(t, true), side: side}
	b.dir = b.from
	if side == Server {
		b.dir = b.to
		b.args = []string{"-d", b.dir} // its home
		b.srv = b.serve(t, b.tab)
	}
	return b
}

// benches runs a test on both sides.
func benches(t *testing.T, run func(t *testing.T, b *bench)) {
	t.Helper()
	for _, side := range []string{Mac, Server} {
		t.Run(side, func(t *testing.T) { run(t, newBench(t, side)) })
	}
}

func (b *bench) at(name string) string { return filepath.Join(b.dir, name) }

// show opens a folder of dir.
func (b *bench) show(t *testing.T, name string) {
	t.Helper()
	f, p := b.tab.Go(b.side, Where{Typed: b.at(name)})
	if p.Code != "" {
		t.Fatalf("%s: %+v", name, p)
	}
	b.on = f
}

// again is the item with this ID after another read of the folder on show.
func (b *bench) again(t *testing.T, id int) Item {
	t.Helper()
	f, p := b.tab.Go(b.side, Where{Folder: b.on.ID})
	if p.Code != "" {
		t.Fatalf("%+v", p)
	}
	b.on = f
	for _, i := range f.Items {
		if i.ID == id {
			return i
		}
	}
	return Item{}
}

func (b *bench) rename(t *testing.T, name, to string) Changed {
	t.Helper()
	return b.tab.Rename(b.side, b.on.ID, find(t, b.on, name).ID, to)
}

func (b *bench) move(t *testing.T, to Target, names ...string) Changed {
	t.Helper()
	var ids []int
	for _, name := range names {
		ids = append(ids, find(t, b.on, name).ID)
	}
	to.Folder = b.on.ID
	return b.tab.Move(b.side, b.on.ID, ids, to)
}

// is checks the problem of a change.
func (c Changed) is(t *testing.T, code, reason, name string) {
	t.Helper()
	if want := (Problem{Code: code, Reason: reason, Name: name}); c.Problem != want {
		t.Errorf("%+v, want %+v", c.Problem, want)
	}
}

const (
	noPermission = "you don't have permission"
	notThere     = "it's no longer there"
	lostLink     = "the connection was lost"
)

func TestManage_NewFolder(t *testing.T) {
	t.Parallel()
	benches(t, func(t *testing.T, b *bench) {
		plant(t, b.dir, "file=1", "folder/in=2", "link>nowhere")
		b.show(t, "")
		for _, name := range []string{"untitled folder", "  ends  ", ".hidden", "a\nb"} {
			c := b.tab.NewFolder(b.side, b.on.ID, name)
			c.is(t, "", "", "")
			as, _ := shown(name)
			if i := b.again(t, c.Select); c.Select == 0 || i.Name != as || i.Kind != "folder" {
				t.Errorf("%q: selects %+v", name, i)
			}
			info, err := os.Lstat(b.at(name))
			must(t, err)
			if info.Mode().Perm() != 0o777&^macUmask || marked(b.at(name)) {
				t.Errorf("%q: %v, marked as a download: %v", name, info.Mode(), marked(b.at(name)))
			}
			must(t, os.Remove(b.at(name)))
		}
		for _, name := range []string{"file", "folder", "link"} {
			b.tab.NewFolder(b.side, b.on.ID, name).is(t, "exists", "", name)
		}
		for _, name := range []string{"/", "a/b", "../out", ".", "..", "", "a\x00b"} {
			as, _ := shown(name)
			b.tab.NewFolder(b.side, b.on.ID, name).is(t, "bad_name", "", as)
		}
		has(t, b.dir, "file=1", "folder/", "folder/in=2", "link>nowhere")
		loosen(t, b.dir)
		must(t, os.Chmod(b.dir, 0o500))
		b.tab.NewFolder(b.side, b.on.ID, "x").is(t, "failed", noPermission, "x")
		must(t, os.Chmod(b.dir, 0o700))
		has(t, b.dir, "file=1", "folder/", "folder/in=2", "link>nowhere")
	})
}

func TestManage_Rename(t *testing.T) {
	t.Parallel()
	benches(t, func(t *testing.T, b *bench) {
		plant(t, b.dir, "file=1", "folder/in=2", "link>file", "broken>nowhere", "gone=x", "taken=3")
		b.show(t, "")
		must(t, os.Remove(b.at("gone")))
		before := map[string]string{}
		for _, name := range []string{"file", "folder", "link", "broken"} {
			before[name] = snap(t, b.at(name))
			c := b.rename(t, name, "  "+name+" 2")
			c.is(t, "", "", "")
			if id := find(t, b.on, name).ID; c.Select != id || b.again(t, id).Name != "  "+name+" 2" {
				t.Errorf("%s: selects %d, had %d", name, c.Select, id)
			}
			if now := snap(t, b.at("  "+name+" 2")); now != before[name] {
				t.Errorf("%s was changed: %q, was %q", name, now, before[name])
			}
			b.rename(t, "  "+name+" 2", name).is(t, "", "", "")
			b.again(t, 0)
		}
		b.show(t, "")
		b.rename(t, "file", "file").is(t, "", "", "")
		b.rename(t, "file", "taken").is(t, "exists", "", "taken")
		b.rename(t, "file", "folder").is(t, "exists", "", "folder")
		b.rename(t, "folder", "broken").is(t, "exists", "", "broken")
		for _, bad := range []string{"/", "folder/x", "../x", ".", "..", "", "a\x00b"} {
			as, _ := shown(bad)
			b.rename(t, "file", bad).is(t, "bad_name", "", as)
		}
		b.rename(t, "file", strings.Repeat("n", 300))
		want := []string{"file=1", "folder/", "folder/in=2", "link>file", "broken>nowhere", "taken=3"}
		has(t, b.dir, want...)

		plant(t, b.dir, "gone=x")
		b.show(t, "")
		must(t, os.Remove(b.at("gone")))
		b.rename(t, "gone", "x").is(t, "failed", notThere, "x")
		loosen(t, b.dir)
		must(t, os.Chmod(b.dir, 0o500))
		b.rename(t, "file", "x").is(t, "failed", noPermission, "x")
		must(t, os.Chmod(b.dir, 0o700))
		has(t, b.dir, want...)
	})
}

// memory is a tab whose server keeps its files in memory, tells capitals apart and
// takes any bytes as a name.
func memory(t *testing.T, names ...string) (*Tab, *sftp.Client) {
	t.Helper()
	tab := openTab(t, t.TempDir())
	connected(t, tab, func(c io.ReadWriteCloser) { _ = sftp.NewRequestServer(c, sftp.InMemHandler()).Serve() })
	client := tab.server.side.(remote).client
	for _, name := range names {
		f, err := client.Create("/" + name)
		must(t, err)
		_, err = f.Write([]byte("this is " + name))
		must(t, err)
		must(t, f.Close())
	}
	return tab, client
}

// inMemory checks which files the server of memory has, and that each has its own text.
func inMemory(t *testing.T, client *sftp.Client, want map[string]string) {
	t.Helper()
	items, err := client.ReadDir("/")
	must(t, err)
	for _, i := range items {
		f, err := client.Open("/" + i.Name())
		must(t, err)
		text, err := io.ReadAll(f)
		must(t, err)
		must(t, f.Close())
		if was, ok := want[i.Name()]; !ok || string(text) != "this is "+was {
			t.Errorf("%q has %q", i.Name(), text)
		}
	}
	if len(items) != len(want) {
		t.Errorf("%d items, want %d", len(items), len(want))
	}
}

func TestManage_RenameNotText(t *testing.T) {
	t.Parallel()
	tab, client := memory(t, "caf\xe9", "other")
	f := goServer(t, tab, Where{Typed: "/"})
	odd := find(t, f, `caf\xE9`)
	c := tab.Rename(Server, f.ID, odd.ID, "café")
	c.is(t, "", "", "")
	if c.Select != odd.ID {
		t.Errorf("selects %d, want %d", c.Select, odd.ID)
	}
	inMemory(t, client, map[string]string{"café": "caf\xe9", "other": "other"})
	// The page's form of such a name is a name of its own.
	f = goServer(t, tab, Where{Folder: f.ID})
	tab.Rename(Server, f.ID, odd.ID, `caf\xE9`).is(t, "", "", "")
	inMemory(t, client, map[string]string{`caf\xE9`: "caf\xe9", "other": "other"})
}

// What is renamed and moved, and what turns up under its new name.
var (
	things = map[string][]string{
		"file":   {"=mine"},
		"folder": {"/", "/in=mine"},
		"link":   {">nowhere"},
	}
	newcomers = map[string][]string{
		"file":         {"=theirs"},
		"empty file":   {"="},
		"folder":       {"/", "/in=theirs"},
		"empty folder": {"/"},
		"link":         {">elsewhere"},
	}
)

// called are lines for plant about something with this name.
func called(name string, lines []string) (all []string) {
	for _, line := range lines {
		all = append(all, name+line)
	}
	return all
}

// deed is a rename, a move or a new folder: item gets the name taken.
type deed struct {
	item, taken string
	also        []string
	do          func(t *testing.T, b *bench) Changed
}

var deeds = map[string]deed{
	"rename": {"old", "new", nil, func(t *testing.T, b *bench) Changed { return b.rename(t, "old", "new") }},
	"move": {"new", "into/new", []string{"into/"}, func(t *testing.T, b *bench) Changed {
		return b.move(t, Target{Item: find(t, b.on, "into").ID}, "new")
	}},
	"new folder": {"", "new", nil, func(t *testing.T, b *bench) Changed { return b.tab.NewFolder(b.side, b.on.ID, "new") }},
}

// each runs every deed with everything it can be done to, each in a folder of its own;
// thing is "" for a new folder.
func (b *bench) each(t *testing.T, run func(t *testing.T, what string, d deed, thing string, mine []string)) {
	t.Helper()
	for name, d := range deeds {
		for thing, lines := range things {
			if d.item == "" {
				if thing != "folder" {
					continue
				}
				thing, lines = "", nil
			}
			b.dir = filepath.Join(b.dir, "one")
			mine := slices.Concat(called(d.item, lines), d.also)
			must(t, os.Mkdir(b.dir, 0o755))
			plant(t, b.dir, mine...)
			b.show(t, "")
			run(t, strings.TrimSpace(name+" "+thing), d, thing, mine)
			must(t, os.RemoveAll(b.dir))
			b.dir = filepath.Dir(b.dir)
		}
	}
}

func TestManage_Race(t *testing.T) {
	// Whatever turns up is refused, and both are whole.
	try := func(t *testing.T, b *bench, arrive func(func())) {
		t.Helper()
		b.each(t, func(t *testing.T, what string, d deed, _ string, mine []string) {
			for kind, theirs := range newcomers {
				was, came := "nothing", ""
				if d.item != "" {
					was = snap(t, b.at(d.item))
				}
				arrive(func() {
					if came == "" {
						plant(t, b.dir, called(d.taken, theirs)...)
						came = snap(t, b.at(d.taken))
					}
				})
				d.do(t, b).is(t, "exists", "", map[bool]string{true: "new", false: "into"}[d.also == nil])
				if d.item != "" && snap(t, b.at(d.item)) != was {
					t.Errorf("%s, %s: the item was changed", what, kind)
				}
				if came == "" || snap(t, b.at(d.taken)) != came {
					t.Errorf("%s, %s: the newcomer was changed", what, kind)
				}
				has(t, b.dir, slices.Concat(mine, called(d.taken, theirs))...)
				must(t, os.RemoveAll(b.at(d.taken)))
			}
		})
	}
	benches(t, func(t *testing.T, b *bench) {
		try(t, b, func(f func()) { before(t, f) })
	})

	// A disk without RENAME_EXCL.
	refusing := func(t *testing.T, f func()) {
		t.Helper()
		real := renameExcl
		renameExcl = func(int, string, int, string) error { f(); return unix.ENOTSUP }
		t.Cleanup(func() { renameExcl = real })
	}
	claimed := func(t *testing.T, f func(name string) error) {
		t.Helper()
		renameat = func(from int, item string, to int, name string) error {
			if err := f(name); err != nil {
				return err
			}
			return unix.Renameat(from, item, to, name)
		}
		t.Cleanup(func() { renameat = unix.Renameat })
	}
	t.Run("without RENAME_EXCL, no race", func(t *testing.T) {
		b := newBench(t, Mac)
		refusing(t, func() {})
		b.each(t, func(t *testing.T, what string, d deed, thing string, _ []string) {
			was := ""
			if thing != "" {
				was = snap(t, b.at(d.item))
			}
			d.do(t, b).is(t, "", "", "")
			if thing == "" {
				has(t, b.dir, "new/")
				return
			}
			if now := snap(t, b.at(d.taken)); now != was {
				t.Errorf("%s: %q, was %q", what, now, was)
			}
			has(t, b.dir, slices.Concat(called(d.taken, things[thing]), d.also)...)
		})
	})
	t.Run("without RENAME_EXCL, before the claim", func(t *testing.T) {
		b := newBench(t, Mac)
		// A new folder needs no claim: there it comes before the folder is made.
		try(t, b, func(f func()) { refusing(t, f); before(t, f) })
	})
	t.Run("without RENAME_EXCL, into the claimed folder", func(t *testing.T) {
		b := newBench(t, Mac)
		b.each(t, func(t *testing.T, what string, d deed, thing string, mine []string) {
			if thing != "folder" {
				return
			}
			refusing(t, func() {})
			claimed(t, func(string) error { plant(t, b.dir, d.taken+"/theirs=theirs"); return nil })
			was := snap(t, b.at(d.item))
			if c := d.do(t, b); c.Problem.Code != "exists" {
				t.Errorf("%s: %+v", what, c)
			}
			if snap(t, b.at(d.item)) != was {
				t.Errorf("%s: the folder was changed", what)
			}
			has(t, b.dir, slices.Concat(mine, []string{d.taken + "/", d.taken + "/theirs=theirs"})...)
		})
	})
	t.Run("without RENAME_EXCL, the claim goes when the rename fails", func(t *testing.T) {
		b := newBench(t, Mac)
		b.each(t, func(t *testing.T, what string, d deed, thing string, mine []string) {
			if thing == "" {
				return
			}
			refusing(t, func() {})
			claims := 0
			claimed(t, func(name string) error {
				if _, err := os.Lstat(b.at(d.taken)); err == nil {
					claims++
				}
				return unix.EIO
			})
			d.do(t, b).is(t, "failed", unix.EIO.Error(), map[bool]string{true: "new", false: d.item}[d.also == nil])
			if claims != 1 {
				t.Errorf("%s: %d claims", what, claims)
			}
			has(t, b.dir, mine...)
		})
	})
	// OpenSSH looks itself before it renames.
	t.Run("on the server, after Portty's own look", func(t *testing.T) {
		b := newBench(t, Server)
		b.each(t, func(t *testing.T, what string, d deed, thing string, mine []string) {
			for _, theirs := range [][]string{newcomers["file"], newcomers["folder"]} {
				if thing == "" {
					return
				}
				b.srv.onRequest(reqRename, pass, func() { plant(t, b.dir, called(d.taken, theirs)...) })
				if c := d.do(t, b); c.Problem.Code != "exists" {
					t.Errorf("%s: %+v", what, c)
				}
				has(t, b.dir, slices.Concat(mine, called(d.taken, theirs))...)
				must(t, os.RemoveAll(b.at(d.taken)))
			}
		})
	})
}

// A disk of the server without hard links, such as exFAT. The server itself renames a folder or a
// link without one, so there only a file is refused for that.
func TestManage_NoHardLinks(t *testing.T) {
	b := newBench(t, Server)
	b.each(t, func(t *testing.T, what string, d deed, thing string, mine []string) {
		if thing == "" {
			return
		}
		was := snap(t, b.at(d.item))
		linkless(b.srv, nil)
		c := d.do(t, b)
		b.srv.hook(nil)
		if thing != "file" {
			if c.Problem.Reason != "the server said “Failure”" {
				t.Errorf("%s: %+v", what, c)
			}
			has(t, b.dir, mine...)
			return
		}
		c.is(t, "", "", "")
		if now := snap(t, b.at(d.taken)); now != was {
			t.Errorf("%s: %q, was %q", what, now, was)
		}
		has(t, b.dir, slices.Concat(called(d.taken, things[thing]), d.also)...)
	})
	// The item is the only copy: wherever the link breaks it is whole, under one of its names.
	for at := range afterRefusal {
		for how, v := range map[string]verdict{"never arrives": sever, "isn't answered": lose} {
			t.Run(fmt.Sprintf("request %d %s", at, how), func(t *testing.T) {
				t.Parallel()
				b := newBench(t, Server)
				plant(t, b.dir, "old=mine")
				b.show(t, "")
				was := snap(t, b.at("old"))
				linkless(b.srv, func(n int, _ byte) verdict {
					if n == at {
						return v
					}
					return pass
				})
				b.rename(t, "old", "new").is(t, "failed", lostLink, "new")
				b.srv.kill() // what it had been sent is done
				name, lines := "old", []string{"old=mine"}
				switch {
				case at == len(afterRefusal)-1 && v == lose:
					name, lines = "new", []string{"new=mine"}
				case at > 2 || at == 2 && v == lose:
					lines = append(lines, "new=")
				}
				if now := snap(t, b.at(name)); now != was {
					t.Errorf("%s is %q, was %q", name, now, was)
				}
				has(t, b.dir, lines...)
			})
		}
	}
}

// own is the name of its own that an item in dir has in the middle of a change of
// capitals; it fails when there isn't exactly one.
func own(t *testing.T, dir string) string {
	t.Helper()
	items, err := os.ReadDir(dir)
	must(t, err)
	var found []string
	for _, i := range items {
		if strings.HasSuffix(i.Name(), ".portty-rename") {
			found = append(found, i.Name())
		}
	}
	if len(found) != 1 {
		t.Fatalf("own names %q", found)
	}
	return found[0]
}

func TestManage_CapitalsOnly(t *testing.T) {
	// changes tries a name in other capitals, and one with the accent in another form.
	changes := func(t *testing.T, b *bench) {
		t.Helper()
		for thing, lines := range things {
			for from, to := range map[string]string{"readme.txt": "README.txt", ".env": ".ENV", "caf\u00e9": "cafe\u0301"} {
				plant(t, b.dir, called(from, lines)...)
				b.show(t, "")
				was := snap(t, b.at(from))
				c := b.rename(t, from, to)
				c.is(t, "", "", "")
				if i := b.again(t, c.Select); i.Name != to || i.ID != c.Select {
					t.Errorf("%s: selects %+v", thing, i)
				}
				if now := snap(t, b.at(to)); now != was {
					t.Errorf("%s: %q, was %q", thing, now, was)
				}
				has(t, b.dir, called(to, lines)...)
				must(t, os.RemoveAll(b.at(to)))
			}
		}
	}
	benches(t, changes)

	real := renameExcl
	// limited is a disk without RENAME_EXCL. f is called before each rename, with its
	// number: with an error the disk refuses it.
	limited := func(t *testing.T, f func(n int, item, name string) error) {
		t.Helper()
		n := 0
		renameExcl = func(_ int, item string, _ int, name string) error {
			n++
			if err := f(n, item, name); err != nil {
				return err
			}
			return unix.ENOTSUP
		}
		t.Cleanup(func() { renameExcl = real })
	}
	t.Run("on a disk without RENAME_EXCL", func(t *testing.T) {
		b := newBench(t, Mac)
		step := 0
		limited(t, func(_ int, _, name string) error {
			if strings.HasSuffix(name, ".portty-rename") {
				if step++; strings.HasPrefix(name, ".") || !strings.HasPrefix(name, map[bool]string{true: "env.", false: name[:4]}[strings.HasPrefix(name, "env")]) {
					t.Errorf("its own name is %q", name)
				}
			}
			return nil
		})
		changes(t, b)
		if step != len(things)*3 {
			t.Errorf("%d names of their own", step)
		}
	})
	t.Run("two files on a server", func(t *testing.T) {
		tab, client := memory(t, "readme", "README")
		f := goServer(t, tab, Where{Typed: "/"})
		tab.Rename(Server, f.ID, find(t, f, "readme").ID, "README").is(t, "exists", "", "README")
		inMemory(t, client, map[string]string{"readme": "readme", "README": "README"})
		tab.Rename(Server, f.ID, find(t, f, "readme").ID, "ReadMe").is(t, "", "", "")
		inMemory(t, client, map[string]string{"ReadMe": "readme", "README": "README"})
	})
	// refuse makes the second step fail with a word about it.
	refused := func(t *testing.T, b *bench, reason string) {
		t.Helper()
		b.rename(t, "readme", "README").is(t, "failed", reason, "README")
		has(t, b.dir, "readme=mine")
	}
	t.Run("the second step is refused, on the Mac", func(t *testing.T) {
		b := newBench(t, Mac)
		plant(t, b.dir, "readme=mine")
		b.show(t, "")
		limited(t, func(n int, _, name string) error {
			if n == 3 {
				if name != "README" {
					t.Errorf("the third rename makes %q", name)
				}
				return unix.EACCES
			}
			return nil
		})
		refused(t, b, noPermission)
	})
	t.Run("the second step is refused, on the server", func(t *testing.T) {
		b := newBench(t, Server)
		plant(t, b.dir, "readme=mine")
		b.show(t, "")
		n := 0
		b.srv.hook(func(kind byte) verdict {
			if kind == reqRename {
				n++
			}
			if n == 2 && (kind == reqRename || kind == reqExtend) { // nor a swap onto the empty file
				return deny
			}
			return pass
		})
		refused(t, b, "the server said “Failure”")
	})
	// A newcomer under the new name has the old one, too, on a disk that takes them for one.
	benches(t, func(t *testing.T, b *bench) {
		plant(t, b.dir, "readme=mine")
		b.show(t, "")
		id := find(t, b.on, "readme").ID
		if b.side == Mac {
			limited(t, func(int, string, string) error { return nil })
		}
		n := 0
		before(t, func() {
			if n++; n == 3 {
				plant(t, b.dir, "Readme=theirs")
			}
		})
		c := b.rename(t, "readme", "README")
		now := own(t, b.dir)
		c.is(t, "moved_part", errExists.Error(), now)
		has(t, b.dir, now+"=mine", "Readme=theirs")
		if i := b.again(t, id); c.Select != id || i.Name != now {
			t.Errorf("selects %d, the item is %+v", c.Select, i)
		}
	})

	// The link breaks: the item is whole, and nothing ever cleans it up.
	for name, c := range map[string]struct {
		code string
		on   func(s *server) // called when the first step begins
	}{
		"after the first step": {"moved_part", func(s *server) {
			first := true
			s.hook(func(kind byte) verdict {
				if kind == reqRename {
					first = false
				}
				if kind == reqLstat && !first {
					return sever
				}
				return pass
			})
		}},
		"in the first step":                        {"may_be_moved", func(s *server) { s.onRequest(reqRename, lose, nil) }},
		"in the second step, which never arrives":  {"may_be_moved", func(s *server) { onSecond(s, sever) }},
		"in the second step, which isn't answered": {"may_be_moved", func(s *server) { onSecond(s, lose) }},
	} {
		t.Run("the link breaks "+name, func(t *testing.T) {
			b := newBench(t, Server)
			plant(t, b.dir, "readme=mine")
			b.show(t, "")
			c.on(b.srv)
			got := b.rename(t, "readme", "README")
			b.srv.kill() // what it had been sent is done
			if got.Problem.Code != c.code || got.Problem.Reason != lostLink || !strings.HasSuffix(got.Problem.Name, ".portty-rename") {
				t.Errorf("%+v", got)
			}
			now := "README"
			if !strings.HasSuffix(name, "isn't answered") {
				now = own(t, b.dir)
				if now != got.Problem.Name {
					t.Errorf("it is %q, and the pane says %q", now, got.Problem.Name)
				}
			}
			b.lose()
			b.reconnect(t)
			has(t, b.dir, now+"=mine")
			b.tab.tabs.Close(b.tab.ID)
			has(t, b.dir, now+"=mine")
		})
	}
}

func onSecond(s *server, v verdict) {
	n := 0
	s.hook(func(kind byte) verdict {
		if kind == reqRename {
			if n++; n == 2 {
				return v
			}
		}
		return pass
	})
}

func TestManage_Move(t *testing.T) {
	t.Parallel()
	benches(t, func(t *testing.T, b *bench) {
		plant(t, b.dir, "here/file=1", "here/docs/sub/in=2", "here/link>docs", "here/alias>docs/sub", "here/into/", "else/")
		here := []string{"here/", "here/docs/", "here/docs/sub/", "here/docs/sub/in=2", "here/into/", "else/", "here/link>docs", "here/alias>docs/sub", "here/file=1"}
		b.show(t, "here")
		// The page reads it again, and finds what is still there under the same IDs.
		moved := func(c Changed, from, to string) {
			t.Helper()
			c.is(t, "", "", "")
			if c.Failed != 0 {
				t.Errorf("%d weren't moved", c.Failed)
			}
			if _, err := os.Lstat(b.at(from)); err == nil {
				t.Errorf("%s is still there", from)
			}
			must(t, os.Rename(b.at(to), b.at(from)))
			has(t, b.dir, here...)
		}
		into := Target{Item: find(t, b.on, "into").ID}
		moved(b.move(t, into, "file"), "here/file", "here/into/file")
		moved(b.move(t, into, "docs"), "here/docs", "here/into/docs")
		moved(b.move(t, into, "link"), "here/link", "here/into/link")
		moved(b.move(t, Target{Up: true}, "file"), "here/file", "file")
		for typed, to := range map[string]string{
			"~": "file", "~/else": "else/file", b.at("else"): "else/file", "into": "here/into/file", "../else/": "else/file", "..": "file",
			"link": "here/docs/file", "alias/": "here/docs/sub/file", // a link leads to its folder
		} {
			moved(b.move(t, Target{Typed: typed}, "file"), "here/file", to)
		}
		// A link can go into the folder it leads to.
		moved(b.move(t, Target{Typed: "docs"}, "link"), "here/link", "here/docs/link")

		for _, typed := range []string{"nope", "~/nope/x", "/nope", "file", "file/x"} {
			b.move(t, Target{Typed: typed}, "file").is(t, "no_folder", "", typed)
		}
		// Where it already is: nothing to do.
		for _, to := range []Target{{}, {Typed: "."}, {Typed: b.at("here")}} {
			b.move(t, to, "file", "docs").is(t, "", "", "")
		}
		// A folder into itself or below, also by a link; then nothing of the selection moves.
		for _, to := range []Target{{Item: find(t, b.on, "docs").ID}, {Typed: "docs"}, {Typed: "docs/sub"}, {Typed: "link"}, {Typed: "alias"}, {Typed: b.at("here/alias")}} {
			c := b.move(t, to, "file", "docs")
			if c.is(t, "into_itself", "", "docs"); c.Failed != 2 {
				t.Errorf("%d weren't moved", c.Failed)
			}
		}
		if c := b.move(t, Target{Typed: "DOCS/sub"}, "docs"); c.Problem.Code == "" || b.side == Mac && c.Problem.Code != "into_itself" {
			t.Errorf("in other capitals: %+v", c)
		}
		has(t, b.dir, here...)

		// Names that exist there.
		plant(t, b.dir, "here/into/file=theirs")
		c := b.move(t, into, "file")
		if c.is(t, "exists", "", "into"); c.Failed != 1 {
			t.Errorf("%d weren't moved", c.Failed)
		}
		plant(t, b.dir, "here/into/docs>nowhere")
		c = b.move(t, into, "docs", "file", "link")
		if c.is(t, "exists", "", "into"); c.Failed != 2 {
			t.Errorf("%d weren't moved", c.Failed)
		}
		has(t, b.dir, "here/", "here/docs/", "here/docs/sub/", "here/docs/sub/in=2", "here/into/", "else/", "here/alias>docs/sub", "here/file=1",
			"here/into/file=theirs", "here/into/docs>nowhere", "here/into/link>docs")

		// Two causes: the sentence is about the first one.
		must(t, os.Remove(b.at("here/alias")))
		c = b.move(t, into, "alias", "file")
		if c.is(t, "failed", notThere, "alias"); c.Failed != 2 {
			t.Errorf("%d weren't moved", c.Failed)
		}
		loosen(t, b.dir)
		must(t, os.Chmod(b.at("else"), 0o500))
		b.move(t, Target{Typed: "~/else"}, "file").is(t, "failed", noPermission, "file")
		if got := content(t, b.at("here/file")); got != "1" {
			t.Errorf("%q", got)
		}
	})
	t.Run("the link breaks", func(t *testing.T) {
		t.Parallel()
		b := newBench(t, Server)
		plant(t, b.dir, "a=1", "b=2", "c=3", "into/")
		b.show(t, "")
		onSecond(b.srv, sever)
		c := b.move(t, Target{Item: find(t, b.on, "into").ID}, "a", "b", "c")
		if c.is(t, "failed", lostLink, "b"); c.Failed != 2 {
			t.Errorf("%d weren't moved", c.Failed)
		}
		has(t, b.dir, "b=2", "c=3", "into/", "into/a=1")
	})
}

func TestManage_OtherDisk(t *testing.T) {
	b := newBench(t, Mac)
	plant(t, b.dir, "a=1", "b/in=2", "into/")
	b.show(t, "")
	real := renameExcl
	t.Cleanup(func() { renameExcl = real })
	renameExcl = func(int, string, int, string) error { return unix.EXDEV }
	into := Target{Item: find(t, b.on, "into").ID}
	b.move(t, into, "a").is(t, "other_disk", "", "into")
	if c := b.move(t, into, "a", "b"); c.Problem.Code != "other_disk" || c.Failed != 2 {
		t.Errorf("%+v", c)
	}
	has(t, b.dir, "a=1", "b/", "b/in=2", "into/")
}

func TestManage_OnlyShownItems(t *testing.T) {
	t.Parallel()
	benches(t, func(t *testing.T, b *bench) {
		lines := []string{"one/", "one/a=1", "one/into/", "two/", "two/b=2"}
		plant(t, b.dir, lines...)
		b.show(t, "one")
		one := b.on
		b.show(t, "two") // from here on the pane keeps this one alone
		b.show(t, "two")
		b.on = Folder{}
		two, p := b.tab.Go(b.side, Where{Typed: b.at("two")})
		if p.Code != "" {
			t.Fatal(p)
		}
		a, in, other := find(t, one, "a").ID, find(t, one, "into").ID, find(t, two, "b").ID
		for what, c := range map[string]Changed{
			"rename in a folder that isn't on show":     b.tab.Rename(b.side, one.ID, a, "x"),
			"rename an item of another folder":          b.tab.Rename(b.side, two.ID, a, "x"),
			"rename an unknown item":                    b.tab.Rename(b.side, two.ID, 99_999, "x"),
			"rename item 0":                             b.tab.Rename(b.side, two.ID, 0, "x"),
			"a new folder in an unknown one":            b.tab.NewFolder(b.side, 99_999, "x"),
			"move from a folder that isn't on show":     b.tab.Move(b.side, one.ID, []int{a}, Target{Folder: two.ID}),
			"move an item of another folder":            b.tab.Move(b.side, two.ID, []int{other, a}, Target{Folder: two.ID, Up: true}),
			"move into an item of another folder":       b.tab.Move(b.side, two.ID, []int{other}, Target{Folder: two.ID, Item: in}),
			"move into a file":                          b.tab.Move(b.side, two.ID, []int{other}, Target{Folder: two.ID, Item: other}),
			"move to a folder that isn't on show":       b.tab.Move(b.side, two.ID, []int{other}, Target{Folder: one.ID}),
			"rename on an unknown side":                 b.tab.Rename("elsewhere", two.ID, other, "x"),
			"a new folder in one that isn't on show":    b.tab.NewFolder(b.side, one.ID, "x"),
			"move with a relative path from an old one": b.tab.Move(b.side, two.ID, []int{other}, Target{Folder: one.ID, Typed: "into"}),
		} {
			if c.Problem.Code != "failed" || c.Problem.Reason != notThere && c.Problem.Reason != lostLink {
				t.Errorf("%s: %+v", what, c)
			}
		}
		has(t, b.dir, lines...)
		b.lose()
		if b.side == Server {
			b.tab.Rename(b.side, two.ID, other, "x").is(t, "failed", lostLink, "")
		}
		b.tab.tabs.Close(b.tab.ID)
		if c := b.tab.NewFolder(b.side, two.ID, "x"); c.Problem.Code == "" {
			t.Error("a closed tab made a folder")
		}
		has(t, b.dir, lines...)
	})
}

// A server can be this same Mac: then the other pane shows the change, too.
func TestManage_BothPanesReadAgain(t *testing.T) {
	t.Parallel()
	b := newBench(t, Mac)
	plant(t, b.dir, "a=1", "into/")
	b.show(t, "")
	goServer(t, b.tab, Where{Typed: b.dir})
	got := func(mac, server int) {
		t.Helper()
		if s := b.tab.State(); s.MacGot != mac || s.ServerGot != server {
			t.Errorf("the panes read again %d and %d times, want %d and %d", s.MacGot, s.ServerGot, mac, server)
		}
	}
	b.rename(t, "a", "b").is(t, "", "", "")
	got(0, 1)
	b.tab.NewFolder(Mac, b.on.ID, "b").is(t, "exists", "", "b")
	got(0, 1)
	b.again(t, 0)
	goServer(t, b.tab, Where{Typed: b.at("into")})
	b.move(t, Target{Item: find(t, b.on, "into").ID}, "b").is(t, "", "", "")
	got(0, 2)
}

// What a rename or a move does to a transfer that is on its way, and the other way round.
func TestManage_WhileTransfersRun(t *testing.T) {
	t.Parallel()
	// into starts names into the folder "in" of the target.
	into := func(t *testing.T, d *desk, names ...string) {
		t.Helper()
		d.look(t)
		from, to := d.sides()
		var ids []int
		for _, name := range names {
			ids = append(ids, find(t, d.folders[from], name).ID)
		}
		if p := d.tab.Transfer(from, d.folders[from].ID, ids, Target{Folder: d.folders[to].ID, Item: find(t, d.folders[to], "in").ID}); p.Code != "" {
			t.Fatalf("%+v", p)
		}
	}
	rename := func(t *testing.T, d *desk, side, name, to string) {
		t.Helper()
		d.tab.Rename(side, d.folders[side].ID, find(t, d.folders[side], name).ID, to).is(t, "", "", "")
	}
	t.Run("the target folder gets another name", func(t *testing.T) {
		t.Parallel()
		ways(t, func(t *testing.T, d *desk) {
			_, target := d.sides()
			plant(t, d.from, "file="+long)
			plant(t, d.to, "in/")
			d.srv.hold(map[bool]byte{true: reqWrite, false: reqRead}[d.up], "")
			into(t, d, "file")
			d.kept(t, d.srv, 1)
			rename(t, d, target, "in", "out")
			d.srv.hold(reqWrite, "nothing")
			d.srv.release(t, "")
			d.over(t)
			r := d.row(t, "file")
			if !d.up { // the Mac holds on to the folder itself
				if r.State != RowDone {
					t.Errorf("%+v", r)
				}
				has(t, d.to, "out/", "out/file="+long)
				return
			}
			if r.State != RowFailed || r.Reason != notThere || r.Part == "" || r.Whole {
				t.Errorf("%+v", r)
			}
			d.parts = []string{"out/" + r.Part}
			if _, err := os.Lstat(filepath.Join(d.to, d.parts[0])); err != nil {
				t.Errorf("the row names a copy that isn't there: %v", err)
			}
			// It stays true after Reconnect, which can't find it either.
			d.lose()
			d.reconnect(t)
			if now := d.row(t, "file"); now.Part != r.Part {
				t.Errorf("after Reconnect the row names %q", now.Part)
			}
		})
	})
	t.Run("the source moves away", func(t *testing.T) {
		t.Parallel()
		ways(t, func(t *testing.T, d *desk) {
			source, _ := d.sides()
			plant(t, d.from, "docs/a=1", "docs/sub/b=2", "later=3", "into/")
			// The folder has been read, and nothing of it is copied yet.
			d.srv.hold(reqOpen, "docs")
			if d.up {
				d.srv.hold(reqMkdir, "docs")
			}
			d.start(t, "docs")
			d.kept(t, d.srv, 1)
			f := d.folders[source]
			c := d.tab.Move(source, f.ID, []int{find(t, f, "docs").ID}, Target{Folder: f.ID, Item: find(t, f, "into").ID})
			c.is(t, "", "", "")
			d.srv.hold(reqOpen, "nothing")
			d.srv.release(t, "docs")
			d.over(t)
			if r := d.row(t, "docs"); r.State == RowDone || r.Failed == 0 && r.Reason == "" {
				t.Errorf("%+v", r)
			}
			has(t, d.from, "into/", "into/docs/", "into/docs/a=1", "into/docs/sub/", "into/docs/sub/b=2", "later=3")
		})
	})
	t.Run("what is about to be replaced gets another name", func(t *testing.T) {
		t.Parallel()
		ways(t, func(t *testing.T, d *desk) {
			_, target := d.sides()
			plant(t, d.from, "file=new")
			plant(t, d.to, "file=old")
			d.start(t, "file")
			q := d.asked(t, "file")
			rename(t, d, target, "file", "kept")
			d.tab.AnswerConflict(q.ID, "replace", false)
			d.over(t)
			if r := d.row(t, "file"); r.State != RowDone {
				t.Errorf("%+v", r)
			}
			has(t, d.to, "file=new", "kept=old")
		})
	})
	// "Replace" for all was said before the user gave the name.
	t.Run("a name given after Replace for all", func(t *testing.T) {
		t.Parallel()
		for how, during := range map[string]bool{"before the copy looks": false, "while it is copied": true} {
			t.Run(how, func(t *testing.T) {
				t.Parallel()
				ways(t, func(t *testing.T, d *desk) {
					_, target := d.sides()
					plant(t, d.from, "a=new", "report="+long, "docs/in=new")
					plant(t, d.to, "a=old", "draft=only", "folder/in=only")
					d.srv.hold(reqOpen, "report")
					if !during {
						d.srv.hold(reqLstat, "report") // up: the look at the name; down: at the source
					}
					d.start(t, "a", "report", "docs")
					q := d.asked(t, "a")
					d.kept(t, d.srv, 1)
					d.tab.AnswerConflict(q.ID, "replace", true)
					d.becomes(t, "a", RowDone)
					d.srv.hold(reqOpen, "nothing") // the rename asks the server about the same name
					rename(t, d, target, "draft", "report")
					d.srv.release(t, "report")
					if q := d.asked(t, "report"); q.All || q.Case != "file" {
						t.Errorf("%+v", q)
					}
					if got := content(t, filepath.Join(d.to, "report")); got != "only" {
						t.Errorf("the user's file has %.20q", got)
					}
					d.tab.AnswerConflict(d.asked(t, "report").ID, "skip", false)
					d.over(t)
				})
			})
		}
	})
}

// An answer for all covers no file that came after it, from wherever that was put there.
func TestManage_NewerThanTheAnswer(t *testing.T) {
	t.Parallel()
	const folder = "Caf\u00e9"
	same := func(_ *testing.T, dir string) string { return dir }
	for how, c := range map[string]struct {
		path  func(t *testing.T, dir string) string // another one to the same folder
		other bool                                  // from another tab
		batch bool                                  // by a transfer, not by the user
	}{
		"in another tab":  {path: same, other: true},
		"through a link":  {path: linked},
		"other capitals":  {path: func(_ *testing.T, dir string) string { return strings.ToUpper(dir) }},
		"another accent":  {path: func(_ *testing.T, dir string) string { return strings.ReplaceAll(dir, "\u00e9", "e\u0301") }},
		"all of it":       {path: func(t *testing.T, dir string) string { return linked(t, strings.ToUpper(dir)) }, other: true},
		"another batch":   {path: same, batch: true},
		"another tab's":   {path: same, batch: true, other: true},
		"one with a link": {path: linked, batch: true, other: true},
	} {
		t.Run(how, func(t *testing.T) {
			t.Parallel()
			ways(t, func(t *testing.T, d *desk) {
				from, to := d.sides()
				plant(t, d.from, "a=new", "report="+long, "more/report=only")
				plant(t, d.to, folder+"/a=old", folder+"/draft=only")
				d.look(t)
				source := d.folders[from]
				d.srv.hold(reqLstat, "report") // up: the look at the name; down: at the source
				ids := []int{find(t, source, "a").ID, find(t, source, "report").ID}
				if p := d.tab.Transfer(from, source.ID, ids, Target{Folder: d.folders[to].ID, Item: find(t, d.folders[to], folder).ID}); p.Code != "" {
					t.Fatalf("%+v", p)
				}
				q := d.asked(t, "a")
				d.kept(t, d.srv, 1)
				d.tab.AnswerConflict(q.ID, "replace", true)
				d.becomes(t, "a", RowDone)
				d.srv.hold(reqLstat, "nothing")

				tab := d.tab
				if c.other {
					tab = tab.tabs.Open(sshconn.Target{Host: "h"}, "id:c2", d.from)
					d.serve(t, tab)
				}
				show := func(side, dir string) Folder {
					t.Helper()
					f, p := tab.Go(side, Where{Typed: dir})
					if p.Code != "" {
						t.Fatalf("%s: %+v", dir, p)
					}
					return f
				}
				in := show(to, c.path(t, filepath.Join(d.to, folder)))
				if c.batch {
					more := show(from, filepath.Join(d.from, "more"))
					if p := tab.Transfer(from, more.ID, []int{find(t, more, "report").ID}, Target{Folder: in.ID}); p.Code != "" {
						t.Fatalf("%+v", p)
					}
					d.until(t, "copied", func() bool {
						rows := tab.Transfers(0, 9)
						return rows[len(rows)-1].State == RowDone
					})
				} else {
					tab.Rename(to, in.ID, find(t, in, "draft").ID, "report").is(t, "", "", "")
				}

				d.srv.release(t, "report")
				q = d.asked(t, "report")
				if q.All || q.Case != "file" {
					t.Errorf("%+v", q)
				}
				if got := content(t, filepath.Join(d.to, folder, "report")); got != "only" {
					t.Errorf("the newer file has %.20q", got)
				}
				d.tab.AnswerConflict(q.ID, "skip", false)
				d.over(t)
			})
		})
	}
}

// linked is a link to dir.
func linked(t *testing.T, dir string) string {
	t.Helper()
	link := filepath.Join(t.TempDir(), "link")
	must(t, os.Symlink(dir, link))
	return link
}

// deny refuses a request without passing it on; see wire.
func TestManage_WireDenies(t *testing.T) {
	t.Parallel()
	s := startServer(t)
	at := path.Join(t.TempDir(), "x")
	s.onRequest(reqMkdir, deny, nil)
	if err := s.client.Mkdir(at); err == nil || errors.Is(err, errLost) {
		t.Errorf("%v", err)
	}
	if now := snap(t, at); now != "nothing" {
		t.Error(fmt.Sprint("it arrived: ", now))
	}
}
