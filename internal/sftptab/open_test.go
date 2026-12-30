package sftptab

// Phase 31 (FILE-01, FILE-07): a file of the server, opened in the app. The server is macOS's own
// sftp-server over a pipe, or pkg/sftp's where it has to lie.

import (
	"bytes"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pkg/sftp"
)

const picture = "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR and the rest"

// opener is a tab whose server pane shows dir.
func opener(t *testing.T, dir string) (*Tab, *server, Folder) {
	t.Helper()
	tab, srv := openTab(t, t.TempDir()), startServer(t)
	srv.remote.identity = "me@one:22"
	tab.up(srv.remote, nil)
	return tab, srv, goServer(t, tab, Where{Typed: dir})
}

func TestOpen_Picture(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	const odd = "evil\u202egnp.exe"
	for _, name := range []string{"cat.png", "dog.png", odd} {
		write(t, filepath.Join(dir, name), picture+name)
	}
	write(t, filepath.Join(dir, "notes.txt"), "hello")
	write(t, filepath.Join(dir, "drawing.svg"), "<svg></svg>")
	must(t, os.Symlink("cat.png", filepath.Join(dir, "link")))
	must(t, os.Symlink(dir, filepath.Join(dir, "self")))

	tab, _, f := opener(t, dir)
	cat := tab.Open(f.ID, find(t, f, "cat.png").ID)
	if cat.Kind != "image" || cat.MIME != "image/png" || cat.Name != "cat.png" || string(cat.Data) != picture+"cat.png" || cat.Size != int64(len(cat.Data)) || cat.Problem.Code != "" {
		t.Fatalf("%+v", cat)
	}
	if len(cat.Key) != 32 || strings.Trim(cat.Key, "0123456789abcdef") != "" {
		t.Errorf("key %q", cat.Key)
	}
	key := func(tab *Tab, f Folder, name, shown string) string {
		t.Helper()
		o := tab.Open(f.ID, find(t, f, shown).ID)
		if o.Kind != "image" || o.Name != shown {
			t.Errorf("%s: %+v", name, o)
		}
		return o.Key
	}
	if key(tab, f, "by a link", "link") != cat.Key {
		t.Error("a link to the file has another key")
	}
	through, p := tab.Go(Server, Where{Item: find(t, f, "self").ID, Folder: f.ID})
	if p.Code != "" || key(tab, through, "by a folder's link", "cat.png") != cat.Key {
		t.Errorf("by a link to its folder it has another key, or %+v", p)
	}
	f = goServer(t, tab, Where{Typed: dir})
	if key(tab, f, "another file", "dog.png") == cat.Key {
		t.Error("another file has the same key")
	}
	key(tab, f, "a name that turns the text around", `evil\u202Egnp.exe`)
	for _, name := range []string{"notes.txt", "drawing.svg"} {
		if o := tab.Open(f.ID, find(t, f, name).ID); o.Problem != named("not_viewable", name) || o.Data != nil || o.Kind != "" {
			t.Errorf("%s: %+v", name, o)
		}
	}

	second, _, g := opener(t, dir)
	if key(second, g, "a second tab", "cat.png") != cat.Key {
		t.Error("in a second tab it has another key")
	}
	// The same connection, edited to lead elsewhere.
	other := startServer(t)
	other.remote.identity = "me@two:22"
	second.up(other.remote, nil)
	if o := second.Open(g.ID, find(t, g, "cat.png").ID); o.Problem.Reason != errGone.Error() || o.Data != nil {
		t.Errorf("a row of the server before: %+v", o)
	}
	if key(second, goServer(t, second, Where{Typed: dir}), "another server", "cat.png") == cat.Key {
		t.Error("on another server it has the same key")
	}
}

// A status OK in place of an answer ends the app where nobody looks out for it.
func TestOpen_OKForAnAnswer(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, filepath.Join(dir, "cat.png"), picture)
	must(t, os.Symlink("cat.png", filepath.Join(dir, "link")))
	for _, name := range []string{"cat.png", "link"} {
		for what, kind := range map[string]byte{"OPEN": 3, "READ": 5, "LSTAT": 7, "FSTAT": 8, "REALPATH": 16, "STAT": 17} {
			tab, srv, f := opener(t, dir)
			asked := false
			srv.hook(func(is byte) verdict {
				if is != kind {
					return pass
				}
				asked = true
				return okay
			})
			o := tab.Open(f.ID, find(t, f, name).ID)
			srv.hook(nil)
			switch {
			case what == "STAT": // never asked for
				if asked || o.Problem.Code != "" {
					t.Errorf("%s, STAT: %v, %+v", name, asked, o.Problem)
				}
			case !asked || o.Problem.Code == "" || o.Data != nil:
				t.Errorf("%s, %s: asked %v, %+v", name, what, asked, o)
			}
		}
	}
}

// endless is a picture without an end. most is the furthest byte asked for.
type endless struct {
	liar
	most *atomic.Int64
}

func (e endless) Fileread(*sftp.Request) (io.ReaderAt, error) { return e, nil }
func (e endless) ReadAt(p []byte, off int64) (int, error) {
	for end := off + int64(len(p)); ; {
		if was := e.most.Load(); end <= was || e.most.CompareAndSwap(was, end) {
			break
		}
	}
	n, err := e.liar.ReadAt(p, off)
	if off == 0 {
		copy(p[:n], picture)
	}
	return n, err
}

func TestOpen_StopsAtTheLimit(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		says, has int64
		opens     bool
	}{
		"says 10 bytes, sends without end": {10, 1 << 40, false},
		"says 21 MB":                       {21_000_000, 1 << 40, false},
		"one byte over":                    {maxOpen, maxOpen + 1, false},
		"just fits":                        {maxOpen, maxOpen, true},
		"says nothing of its size":         {0, 1000, true},
		"an absurd size":                   {-1, 1000, true},
	} {
		t.Run(name, func(t *testing.T) {
			most := new(atomic.Int64)
			l := endless{liar{says: c.says, has: c.has}, most}
			tab := openTab(t, t.TempDir())
			connected(t, tab, func(conn io.ReadWriteCloser) {
				_ = sftp.NewRequestServer(conn, sftp.Handlers{FileGet: l, FilePut: l, FileCmd: l, FileList: l}).Serve()
			})
			f := goServer(t, tab, Where{Typed: "/"})
			o := tab.Open(f.ID, find(t, f, "file").ID)
			if most.Load() > maxOpen+1 {
				t.Errorf("asked for %d bytes", most.Load())
			}
			if c.opens {
				if o.Kind != "image" || o.Size != c.has || int64(len(o.Data)) != c.has {
					t.Errorf("%q, %d bytes, %+v", o.Kind, len(o.Data), o.Problem)
				}
			} else if o.Problem.Code != "too_large" || o.Data != nil || o.Kind != "" || o.Size <= maxOpen {
				t.Errorf("%q, %d of %d bytes, %+v", o.Kind, len(o.Data), o.Size, o.Problem)
			}
		})
	}
}

func TestOpen_ClosingEndsIt(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, filepath.Join(dir, "cat.png"), picture)
	tab, srv, f := opener(t, dir)
	srv.hold(5, "") // the read hangs
	got := make(chan Opened)
	go func() { got <- tab.Open(f.ID, find(t, f, "cat.png").ID) }()
	select {
	case o := <-got:
		t.Fatalf("it didn't wait: %+v", o)
	case <-time.After(100 * time.Millisecond):
	}
	go tab.tabs.Close(tab.ID)
	select {
	case o := <-got:
		if o.Problem.Code != "cancelled" || o.Data != nil {
			t.Errorf("%+v", o)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("it still waits")
	}
}

// T-31-04: the file is in the app's memory alone.
func TestOpen_NothingOnTheMac(t *testing.T) {
	home, temp, dir := t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("TMPDIR", temp)
	write(t, filepath.Join(dir, "cat.png"), picture)
	tab, _, f := opener(t, dir)
	places := []string{home, temp, dir, tab.mac.tilde, filepath.Dir(tab.tabs.File)}
	files := func() (all []string) {
		for _, place := range places {
			must(t, filepath.WalkDir(place, func(path string, _ fs.DirEntry, err error) error {
				all = append(all, path)
				return err
			}))
		}
		return all
	}
	before := strings.Join(files(), "\n")
	if o := tab.Open(f.ID, find(t, f, "cat.png").ID); o.Kind != "image" {
		t.Fatalf("%+v", o)
	}
	if after := strings.Join(files(), "\n"); after != before {
		t.Errorf("before:\n%s\nafter:\n%s", before, after)
	}

	const root = "github.com/scottkw/portty/internal/"
	var out bytes.Buffer
	list := exec.Command("go", "list", "-deps", root+"daemon", root+"relay", root+"webserver", root+"tailnet")
	list.Stdout = &out
	must(t, list.Run())
	if !strings.Contains(out.String(), root+"relay\n") || strings.Contains(out.String(), root+"sftptab\n") {
		t.Error("the service, the share server or the way to other Macs can reach the files of a server")
	}
}

// T-31-05: a page names a file by what it was shown, or not at all.
func TestOpen_IDsOnly(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	for _, name := range []string{"cat.png", "gone.png", filepath.Join("folder", "inner.png")} {
		write(t, filepath.Join(dir, name), picture)
	}
	tab, srv, f := opener(t, dir)
	for i := range 20 { // so that its IDs are none of the server's
		write(t, filepath.Join(tab.mac.tilde, string(rune('a'+i))+".png"), picture)
	}
	mac := goTo(t, tab, Where{Typed: tab.mac.tilde})
	inner := goServer(t, tab, Where{Typed: filepath.Join(dir, "folder")})
	f = goServer(t, tab, Where{Typed: dir})
	must(t, os.Remove(filepath.Join(dir, "gone.png")))

	read := false
	srv.hook(func(kind byte) verdict {
		read = read || kind == 3 || kind == 5
		return pass
	})
	cat := find(t, f, "cat.png").ID
	for name, ids := range map[string][2]int{
		"of the left pane":    {f.ID, mac.Items[19].ID},
		"both of the left":    {mac.ID + 1000, mac.Items[19].ID},
		"of another folder":   {f.ID, find(t, inner, "inner.png").ID},
		"in the wrong folder": {inner.ID, cat},
		"a folder":            {f.ID, find(t, f, "folder").ID},
		"one that is gone":    {f.ID, find(t, f, "gone.png").ID},
		"none":                {0, 0},
		"negative":            {-1, -1},
	} {
		if o := tab.Open(ids[0], ids[1]); o.Problem.Code == "" || o.Data != nil || o.Kind != "" {
			t.Errorf("%s: %+v", name, o)
		}
	}
	srv.hook(nil)
	if read {
		t.Error("something was read")
	}
	if o := tab.Open(f.ID, cat); o.Kind != "image" {
		t.Errorf("the right one: %+v", o)
	}
	if o := openTab(t, t.TempDir()).Open(1, 1); o.Problem.Reason != errLost.Error() {
		t.Errorf("without a link: %+v", o)
	}
}
