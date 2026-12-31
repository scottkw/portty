package sftptab

// Phase 30 (SFTP-01, SFTP-10, SFTP-12): the server's side. Browsing runs against
// macOS's own sftp-server over a pipe, a server that lies is pkg/sftp's, and the
// states run over a real /usr/bin/ssh to 127.0.0.1.

import (
	"errors"
	"io"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/pprof"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"

	"github.com/scottkw/portty/internal/sshconn"
	"github.com/scottkw/portty/internal/testutil"
)

// TestMain also serves as ssh's helper, and keeps the real home folder out.
func TestMain(m *testing.M) {
	if filepath.Base(os.Args[0]) == sshconn.AskpassName {
		os.Exit(sshconn.Askpass(os.Args))
	}
	home, err := os.MkdirTemp("", "portty-sftptab-home-")
	if err != nil {
		panic(err)
	}
	os.Setenv("HOME", home)
	os.Setenv("XDG_CONFIG_HOME", home)
	os.Unsetenv("SSH_AUTH_SOCK")
	os.Setenv("SHELL", "/bin/sh")
	code := m.Run()
	os.RemoveAll(home)
	os.Exit(code)
}

// connected is a tab whose server is served by serve, without an ssh.
func connected(t *testing.T, tab *Tab, serve func(io.ReadWriteCloser)) {
	t.Helper()
	ours, theirs := net.Pipe()
	go func() {
		defer theirs.Close()
		serve(theirs)
	}()
	server, err := newRemote(ours)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.client.Close() })
	tab.up(server, nil)
}

func goServer(t *testing.T, tab *Tab, w Where) Folder {
	t.Helper()
	f, p := tab.Go(Server, w)
	if p.Code != "" {
		t.Fatalf("Go(%+v): %+v", w, p)
	}
	return f
}

func names(f Folder) []string {
	var all []string
	for _, i := range f.Items {
		all = append(all, i.Name)
	}
	slices.Sort(all)
	return all
}

func TestRemote_Browse(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(home, "a.txt"), "hello")
	write(t, filepath.Join(home, "dir", "inner", "x"), "")
	write(t, filepath.Join(home, "closed", "x"), "")
	for link, to := range map[string]string{"link": "dir", "broken": "nowhere", "to-file": "a.txt"} {
		if err := os.Symlink(to, filepath.Join(home, link)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chmod(filepath.Join(home, "closed"), 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(home, "closed"), 0o755) })
	tab := openTab(t, home)
	if _, p := tab.Go(Server, Where{}); p.Code != "failed" || p.Reason != "the connection was lost" {
		t.Errorf("before the sign-in: %+v", p)
	}
	connected(t, tab, testutil.SFTPServer(home))

	// Both sides look at the same folder, so each step has to give the same.
	kept := map[string]Folder{}
	same := func(what string, w func(f Folder) Where) (server Folder) {
		t.Helper()
		mac, macProblem := tab.Go(Mac, w(kept[Mac]))
		server, problem := tab.Go(Server, w(kept[Server]))
		if macProblem != problem {
			t.Errorf("%s: %+v on the server, %+v on the Mac", what, problem, macProblem)
		}
		if problem.Code != "" {
			return server
		}
		kept[Mac], kept[Server] = mac, server
		if rest, ok := strings.CutPrefix(mac.Path, "~"); ok {
			mac.Path = home + rest
		}
		if server.Path != mac.Path || server.Name != mac.Name || !slices.Equal(names(server), names(mac)) {
			t.Errorf("%s: %+v on the server, %+v on the Mac", what, server, mac)
		}
		for _, item := range server.Items {
			m := find(t, mac, item.Name)
			if item.ID, m.ID = 0, 0; item != m {
				t.Errorf("%s: %+v on the server, %+v on the Mac", what, item, m)
			}
		}
		if (server.Select == 0) != (mac.Select == 0) {
			t.Errorf("%s: selected %d on the server, %d on the Mac", what, server.Select, mac.Select)
		}
		return server
	}
	at := func(w Where) func(Folder) Where { return func(f Folder) Where { w.Folder = f.ID; return w } }
	item := func(name string) func(Folder) Where {
		return func(f Folder) Where { return Where{Folder: f.ID, Item: find(t, f, name).ID} }
	}
	f := same("home", func(Folder) Where { return Where{} })
	if f.Path != home || len(f.Items) != 6 {
		t.Fatalf("home %+v", f)
	}
	targets := tab.LinkTargets(Server, f.ID, []int{find(t, f, "link").ID, find(t, f, "a.txt").ID})
	if len(targets) != 1 || targets[find(t, f, "link").ID] != "dir" {
		t.Errorf("targets %v", targets)
	}
	if text, err := tab.Paths(Server, f.ID, []int{find(t, f, "a.txt").ID}); err != nil || text != filepath.Join(home, "a.txt") {
		t.Errorf("paths %q, %v", text, err)
	}
	same("a folder without permission", item("closed"))
	same("a broken link", item("broken"))
	if f = same("a link to a file", item("to-file")); f.Select != find(t, f, "to-file").ID {
		t.Errorf("selected %d", f.Select)
	}
	if f = same("a link", item("link")); f.Path != home+"/link" {
		t.Errorf("opened %q", f.Path)
	}
	if f = same("up", at(Where{Up: true})); f.Select != find(t, f, "link").ID {
		t.Errorf("selected %d", f.Select)
	}
	same("a relative path", at(Where{Typed: "dir/inner"}))
	same("a path from home", at(Where{Typed: "~/dir"}))
	same("a full path", at(Where{Typed: home + "/dir/inner"}))
	if f = same("a file", at(Where{Typed: "~/a.txt"})); f.Path != home || f.Select != find(t, f, "a.txt").ID {
		t.Errorf("a file: %+v", f)
	}
	same("nothing there", at(Where{Typed: "nope"}))
	same("into a folder", item("dir"))
	if err := os.RemoveAll(filepath.Join(home, "dir")); err != nil {
		t.Fatal(err)
	}
	mac, _ := tab.Go(Mac, at(Where{})(kept[Mac]))
	server, _ := tab.Go(Server, at(Where{})(kept[Server]))
	if server.Missing != home+"/dir" || mac.Missing != "~/dir" || server.Path != home {
		t.Errorf("a folder that is gone: %+v, %+v", server, mac)
	}
}

// lying lists what a hostile server says.
type lying struct {
	items []fs.FileInfo
	err   error
}

type claimed struct {
	name string
	mode fs.FileMode
}

func (c claimed) Name() string      { return c.name }
func (claimed) Size() int64         { return -1 }
func (c claimed) Mode() fs.FileMode { return c.mode }
func (claimed) ModTime() time.Time  { return time.Unix(0, 0) }
func (claimed) IsDir() bool         { return false }
func (claimed) Sys() any            { return nil }

func (l lying) Filelist(r *sftp.Request) (sftp.ListerAt, error) {
	if l.err != nil {
		return nil, l.err
	}
	if r.Method != "List" {
		l.items = []fs.FileInfo{claimed{"srv", fs.ModeDir | 0o755}}
	}
	return l, nil
}

func (l lying) ListAt(to []fs.FileInfo, from int64) (int, error) {
	if n := copy(to, l.items[min(int(from), len(l.items)):]); n > 0 {
		return n, nil
	}
	return 0, io.EOF
}

func (l lying) serve(c io.ReadWriteCloser) {
	_ = sftp.NewRequestServer(c, sftp.Handlers{FileList: l}).Serve()
}

func TestRemote_HostileNames(t *testing.T) {
	var items []fs.FileInfo
	for _, name := range []string{"../x", "a/b", "/", "", "nul\x00", "twice", "twice", "plain", "..", ".", "/etc/passwd", "x"} {
		items = append(items, claimed{name, 0o644})
	}
	tab := openTab(t, t.TempDir())
	connected(t, tab, lying{items: items}.serve)
	f := goServer(t, tab, Where{Typed: "/srv"})
	// The library gives only the last part of a name with a slash; "." and ".." it drops.
	if want := []string{"b", "passwd", "plain", "twice", "x"}; !slices.Equal(names(f), want) {
		t.Errorf("shown %q, want %q", names(f), want)
	}
	if want := len(items) - 2 - len(f.Items); f.Unusable != want {
		t.Errorf("%d left out, want %d", f.Unusable, want)
	}
	for _, i := range f.Items {
		path, err := tab.Paths(Server, f.ID, []int{i.ID})
		if err != nil || filepath.Dir(path) != "/srv" || i.Size != 0 {
			t.Errorf("%+v has the path %q, %v", i, path, err)
		}
	}
}

func TestRemote_ServerWords(t *testing.T) {
	tab := openTab(t, t.TempDir())
	connected(t, tab, lying{err: errors.New("no\x1b[2J \u202epe\n" + strings.Repeat("é", 5000))}.serve)
	_, p := tab.Go(Server, Where{Typed: "/srv"})
	text, ok := strings.CutPrefix(p.Reason, "the server said “")
	text, closed := strings.CutSuffix(text, "”")
	if p.Code != "failed" || !ok || !closed || !strings.HasPrefix(text, "no[2J peé") || len([]rune(text)) != 200 {
		t.Errorf("%q, %+v", text, p)
	}
}

// bottomless is a folder without end: each answer has so many names of it.
type bottomless struct {
	liar
	names int
}

func (b bottomless) Filelist(*sftp.Request) (sftp.ListerAt, error) { return b, nil }
func (b bottomless) ListAt(to []fs.FileInfo, _ int64) (int, error) {
	n := min(b.names, len(to))
	for i := range n {
		to[i] = sized{1}
	}
	return n, nil
}

// The library collects a folder's names until the server says that there are no more.
func TestRemote_EndlessFolder(t *testing.T) { // it sets maxListing
	was := maxListing
	maxListing = 1 << 20
	t.Cleanup(func() { maxListing = was })

	for what, names := range map[string]int{"names": 100, "answers without a name": 0} {
		r, done := served(t, bottomless{names: names}), make(chan error)
		go func() {
			items, more, err := r.list("/")
			if len(items) != 0 || more { // half a folder would pass for all of it
				t.Errorf("%s: %d items", what, len(items))
			}
			done <- err
		}()
		select {
		case err := <-done:
			if err != errTooMany {
				t.Errorf("%s: %v", what, err)
			}
		case <-time.After(time.Minute):
			t.Fatalf("%s: it reads on", what)
		}
		if _, err := r.stat("/"); errors.Is(err, errLost) { // the connection goes on
			t.Errorf("%s: %v", what, err)
		}
	}
	tab := openTab(t, t.TempDir())
	connected(t, tab, func(conn io.ReadWriteCloser) {
		b := bottomless{names: 100}
		_ = sftp.NewRequestServer(conn, sftp.Handlers{FileGet: b, FilePut: b, FileCmd: b, FileList: b}).Serve()
	})
	if f, p := tab.Go(Server, Where{Typed: "/"}); p.Code != "failed" || p.Reason != "the folder has too many items" || len(f.Items) != 0 {
		t.Errorf("%d items, %+v", len(f.Items), p)
	}

	// Honest folders pass, one after the other with the same handle, and what is in a file doesn't count.
	dir := t.TempDir()
	for i := range 500 {
		write(t, filepath.Join(dir, strconv.Itoa(i)), "")
	}
	srv := startServer(t)
	for range 10 { // more than the limit together
		if items, more, err := srv.list(dir); len(items) != 500 || more || err != nil {
			t.Fatalf("%d items, %v", len(items), err)
		}
	}
	write(t, filepath.Join(dir, "large"), text(int(3*maxListing)))
	f, err := srv.open(filepath.Join(dir, "large"))
	must(t, err)
	if n, err := f.WriteTo(io.Discard); n != 3*maxListing || err != nil {
		t.Errorf("%d bytes, %v", n, err)
	}
	must(t, f.Close())
}

// A server that answers one kind of request with the status OK and does nothing else for it. The
// library takes that for success also where something is due, such as attributes or a handle.
func TestRemote_OKForEverything(t *testing.T) {
	t.Parallel()
	mac := []string{"new=n", "file=f", "tree/", "tree/x=x", "tree/sub/", "tree/sub/y=y"}
	server := []string{"file=1", "docs/", "docs/a=2", "docs/sub/", "docs/sub/b=3", "in/", "link>docs/a"}
	with := func(lines []string, more ...string) []string { return append(slices.Clone(lines), more...) }
	but := func(lines []string, less ...string) []string {
		return slices.DeleteFunc(slices.Clone(lines), func(line string) bool { return slices.Contains(less, line) })
	}
	open := func(w func(t *testing.T, b *bench) Where) func(*testing.T, *bench) string {
		return func(t *testing.T, b *bench) string {
			f, p := b.tab.Go(Server, w(t, b))
			b.tab.LinkTargets(Server, b.on.ID, b.ids(t, "link"))
			if p.Code == "" && len(f.Items) == 0 {
				t.Errorf("shows nothing: %+v", f)
			}
			return p.Code
		}
	}
	// over waits for the rows, and says why they failed.
	over := func(t *testing.T, b *bench) (why string) {
		b.desk.each(t, func(Conflict) (string, bool) { return "replace", true })
		for _, r := range b.tab.Transfers(0, 9) {
			why += r.Reason
			for _, d := range b.tab.Details(r.ID).Failed {
				why += d.Reason
			}
			if r.State != RowDone && why == "" {
				t.Errorf("no word why: %+v", r)
			}
		}
		return why
	}
	copies := func(from, name string) func(*testing.T, *bench) string {
		return func(t *testing.T, b *bench) string {
			source, target := goTo(t, b.tab, Where{Typed: b.from}), b.on
			if from == Server {
				source, target = target, source
			}
			if p := b.tab.Transfer(from, source.ID, []int{find(t, source, name).ID}, Target{Folder: target.ID}); p.Code != "" {
				return p.Code
			}
			return over(t, b)
		}
	}
	for name, c := range map[string]struct {
		do          func(t *testing.T, b *bench) string
		mac, server []string // what is there when nothing went wrong
	}{
		"browse": {open(func(t *testing.T, b *bench) Where { return Where{Folder: b.on.ID, Item: find(t, b.on, "docs").ID} }), mac, server},
		"path":   {open(func(_ *testing.T, b *bench) Where { return Where{Typed: b.at("file")} }), mac, server},
		"link":   {open(func(t *testing.T, b *bench) Where { return Where{Folder: b.on.ID, Item: find(t, b.on, "link").ID} }), mac, server},
		"home":   {open(func(*testing.T, *bench) Where { return Where{Typed: "~"} }), mac, server},

		"upload":          {copies(Mac, "new"), mac, with(server, "new=n")},
		"replace":         {copies(Mac, "file"), mac, with(but(server, "file=1"), "file=f")},
		"upload folder":   {copies(Mac, "tree"), mac, with(server, "tree/", "tree/x=x", "tree/sub/", "tree/sub/y=y")},
		"download":        {copies(Server, "file"), with(but(mac, "file=f"), "file=1"), server},
		"download folder": {copies(Server, "docs"), with(mac, "docs/", "docs/a=2", "docs/sub/", "docs/sub/b=3"), server},

		"new folder": {func(_ *testing.T, b *bench) string { return b.tab.NewFolder(Server, b.on.ID, "made").Problem.Code }, mac, with(server, "made/")},
		"rename":     {func(t *testing.T, b *bench) string { return b.rename(t, "file", "other").Problem.Code }, mac, with(but(server, "file=1"), "other=1")},
		"move": {func(t *testing.T, b *bench) string {
			return b.move(t, Target{Item: find(t, b.on, "in").ID}, "file").Problem.Code
		}, mac, with(but(server, "file=1"), "in/file=1")},
		"delete": {func(t *testing.T, b *bench) string {
			_, p := b.tab.CountDelete(b.on.ID, b.ids(t, "docs", "link"))
			if p.Code == "" {
				if c := b.counted(t); c.Reason == "" && c.Items != 3 {
					t.Errorf("counted %+v", c)
				}
				b.press(t)
				return over(t, b)
			}
			return p.Reason
		}, mac, []string{"file=1", "in/"}},
		"permissions": {func(t *testing.T, b *bench) string {
			return b.tab.SetPermissions(b.on.ID, b.ids(t, "file"), 0o020, 0).Problem.Code
		}, mac, server},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for kind := byte(reqOpen); kind <= 20; kind++ {
				b := newBench(t, Server)
				plant(t, b.from, mac...)
				plant(t, b.dir, server...)
				b.show(t, "")
				answered := false
				b.srv.hook(func(is byte) verdict {
					if is != kind {
						return pass
					}
					answered = true
					return okay
				})
				why := c.do(t, b)
				b.srv.hook(nil)
				b.parts = parts(t, b.dir) // when it was told that they are gone
				left := func(dir string) (lines []string) {
					for _, line := range grown(t, dir, false) {
						if !strings.Contains(line, ".portty-part") {
							lines = append(lines, line)
						}
					}
					return lines
				}
				hereNow, thereNow := left(b.from), left(b.dir)
				// Of a request with nothing due but a word, OK is the word.
				if owes([]byte{4: kind, 12: 0}) || !answered {
					right := slices.Equal(hereNow, slices.Sorted(slices.Values(c.mac))) && slices.Equal(thereNow, slices.Sorted(slices.Values(c.server)))
					if why == "" && !right {
						t.Errorf("request %d: no word that it failed, and there is\n%q\n%q", kind, hereNow, thereNow)
					}
				}
				for _, text := range []string{"n", "x", "y"} {
					if !slices.ContainsFunc(hereNow, func(line string) bool { return strings.HasSuffix(line, "="+text) }) {
						t.Errorf("request %d: %s is lost, there is %q", kind, text, hereNow)
					}
				}
				for _, text := range []string{"1", "2", "3"} {
					if wanted := name == "delete" && text != "1" || name == "replace" && text == "1"; wanted {
						continue
					}
					if !slices.ContainsFunc(thereNow, func(line string) bool { return strings.HasSuffix(line, "="+text) }) {
						t.Errorf("request %d: %s is lost, there is %q", kind, text, thereNow)
					}
				}
			}
		})
	}
	t.Run("room on the disk", func(t *testing.T) {
		s := startServer(t)
		if left, err := (serverPlace{remote: s.remote, dir: "/"}).free(); err != nil || left == 0 {
			t.Errorf("%d, %v", left, err)
		}
		s.onRequest(200, okay, nil)
		if _, err := (serverPlace{remote: s.remote, dir: "/"}).free(); !errors.Is(err, errAnswer) {
			t.Error(err)
		}
	})
	t.Run("data of no length", func(t *testing.T) {
		t.Parallel()
		d := fakeDesk(t, false, func(c io.ReadWriteCloser) {
			s := shelf{names: []string{"x"}}
			_ = sftp.NewRequestServer(c, sftp.Handlers{FileGet: blank{}, FilePut: s, FileCmd: s, FileList: s}).Serve()
		})
		d.start(t, "x")
		d.over(t)
		if r := d.row(t, "x"); r.State != RowFailed || r.Reason != errAnswer.Error() {
			t.Errorf("%+v", r)
		}
	})
}

// blank answers a read with no data, and doesn't say that the file ends.
type blank struct{}

func (blank) Fileread(*sftp.Request) (io.ReaderAt, error) { return blank{}, nil }
func (blank) ReadAt([]byte, int64) (int, error)           { return 0, nil }

// silentSFTP starts SFTP and then answers nothing.
func silentSFTP(c io.ReadWriteCloser) {
	var hello [9]byte
	if _, err := io.ReadFull(c, hello[:]); err == nil {
		_, _ = c.Write([]byte{0, 0, 0, 5, 2, 0, 0, 0, 3})
		_, _ = io.Copy(io.Discard, c)
	}
}

// states is what a tab told its page, newest last.
type states struct {
	mu  sync.Mutex
	all []State
}

func (s *states) add(state State) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.all = append(s.all, state)
}

// until waits for a state that is wanted, after the first skip ones.
func (s *states) until(t *testing.T, skip int, what string, want func(State) bool) (State, int) {
	t.Helper()
	var found State
	var at int
	testutil.WaitFor(t, 20*time.Second, func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		for i := skip; i < len(s.all); i++ {
			if want(s.all[i]) {
				found, at = s.all[i], i+1
				return true
			}
		}
		return false
	}, "never %s", what)
	return found, at
}

func link(want string) func(State) bool { return func(s State) bool { return s.Link == want } }

// sshTab is a tab to the alias "box" of the scratch config.
func sshTab(t *testing.T) (*Tab, *states) {
	t.Helper()
	seen := &states{}
	tabs := newTabs(t)
	tabs.Emit = seen.add
	t.Cleanup(tabs.CloseAll)
	return tabs.Open(sshconn.Target{Host: "box"}, "alias:box", t.TempDir()), seen
}

// noSSH checks that this test binary has no ssh left.
func noSSH(t *testing.T) {
	t.Helper()
	out, _ := exec.Command("/usr/bin/pgrep", "-P", strconv.Itoa(os.Getpid()), "-x", "ssh").Output()
	if len(out) != 0 {
		t.Errorf("ssh is still running: %s", out)
	}
}

func TestRemote_SlowServer(t *testing.T) {
	testutil.ScratchLogin(t, testutil.SSHDOptions{SFTP: silentSFTP})
	tab, seen := sshTab(t)
	tab.Connect()
	seen.until(t, 0, "up", link(LinkUp))
	problem := make(chan Problem, 2)
	open := func() { _, p := tab.Go(Server, Where{}); problem <- p }
	go open()
	pane := tab.pane(Server)
	testutil.WaitFor(t, 5*time.Second, func() bool { pane.mu.Lock(); defer pane.mu.Unlock(); return pane.stop != nil }, "the read didn't start")
	quick(t, "the Mac side", func() { goTo(t, tab, Where{}) })
	go open() // another path, or the shown folder after Esc
	quick(t, "letting go", func() {
		if p := <-problem; p.Code != "cancelled" {
			t.Errorf("the older read: %+v", p)
		}
	})
	began := time.Now()
	tab.tabs.Close(tab.ID)
	if took := time.Since(began); took > 2*time.Second {
		t.Errorf("closing took %v", took)
	}
	noSSH(t)
	if p := <-problem; p.Code != "cancelled" {
		t.Errorf("the read of a closed tab: %+v", p)
	}
}

func TestTab_States(t *testing.T) {
	sftpOn := testutil.SFTPServer(t.TempDir())
	var mu sync.Mutex
	serve := sftpOn
	dir := testutil.ScratchSSH(t, "")
	srv := testutil.StartSSHD(t, testutil.SSHDOptions{Password: "s3cret", SFTP: func(c io.ReadWriteCloser) {
		mu.Lock()
		f := serve
		mu.Unlock()
		f(c)
	}})
	for name, text := range map[string]string{"config": srv.Alias("box"), "known_hosts": srv.KnownHostsLine(srv.HostKey)} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	tab, seen := sshTab(t)
	asked := func(s State) bool { return s.Question != nil }
	if s := tab.State(); s.Tab != tab.ID || s.Link != "" {
		t.Errorf("a new tab: %+v", s)
	}

	tab.Connect()
	tab.Connect() // does nothing
	s, at := seen.until(t, 0, "asked", asked)
	if s.Link != LinkConnecting || s.Tab != tab.ID || s.Question.Kind != "password" || s.Question.Text != "tester@127.0.0.1's password: " || s.Question.Other {
		t.Errorf("asked %+v %+v", s, s.Question)
	}
	if now := tab.State(); now.Question == nil || *now.Question != *s.Question {
		t.Errorf("a page that has just mounted gets %+v", now)
	}
	tab.Answer(s.Question.ID+1, true, "s3cret") // no such question
	tab.Answer(s.Question.ID, false, "")
	s, at = seen.until(t, at, "cancelled", link(LinkCancelled))
	if s.Question != nil {
		t.Errorf("cancelled %+v", s)
	}
	if n := srv.Accepted(); n != 1 {
		t.Errorf("%d connections, want 1", n)
	}

	tab.Connect()
	seen.until(t, at, "asked", asked)
	tab.CancelConnect()
	_, at = seen.until(t, at, "cancelled", link(LinkCancelled))

	tab.Connect()
	s, at = seen.until(t, at, "asked", asked)
	first := s.Question.ID
	for range 3 {
		tab.Answer(s.Question.ID, true, "wrong")
		tab.Answer(first, true, "s3cret") // late: its question is over
		s, at = seen.until(t, at, "asked again or failed", func(s State) bool { return asked(s) && s.Question.ID != first || s.Link == LinkFailed })
		if s.Question == nil {
			break
		}
		if first = s.Question.ID; s.Question.Line != "The server didn't accept that password. Type it again." {
			t.Errorf("asked again with %+v", s.Question)
		}
	}
	if s.Link != LinkFailed || s.Error != sshconn.SFTPFailed || !strings.Contains(s.Said, "Permission denied") {
		t.Errorf("failed as %+v", s)
	}

	mu.Lock()
	serve = func(io.ReadWriteCloser) {}
	mu.Unlock()
	signIn := func() {
		t.Helper()
		tab.Connect()
		s, at = seen.until(t, at, "asked", asked)
		tab.Answer(s.Question.ID, true, "s3cret")
	}
	signIn()
	if s, at = seen.until(t, at, "failed", link(LinkFailed)); s.Error != sshconn.SFTPNoSFTP {
		t.Errorf("without SFTP: %+v", s)
	}

	mu.Lock()
	serve = sftpOn
	mu.Unlock()
	signIn()
	s, at = seen.until(t, at, "up", link(LinkUp))
	if s.Question != nil || s.Error != "" {
		t.Errorf("up %+v", s)
	}
	goServer(t, tab, Where{})
	n := srv.Accepted()
	tab.Connect()   // does nothing
	tab.Reconnect() // neither
	if srv.Accepted() != n || tab.State().Link != LinkUp {
		t.Errorf("connected again, state %+v", tab.State())
	}
	tab.tabs.Close(tab.ID)
	noSSH(t)
}

// lostTab is a tab that was up, showed the folder "sites" and lost its link. root
// is the server's home; sign-in needs no question.
func lostTab(t *testing.T) (l lost) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"stays", "goes", "dir/x"} {
		write(t, filepath.Join(root, "sites", name), "")
	}
	l.root = root
	l.srv, l.dir = testutil.ScratchLogin(t, testutil.SSHDOptions{SFTP: testutil.SFTPServer(root)})
	l.tab, l.seen = sshTab(t)
	t.Cleanup(func() {
		l.tab.tabs.Close(l.tab.ID)
		noSSH(t)
	})
	l.tab.Connect()
	_, l.at = l.seen.until(t, 0, "up", link(LinkUp))
	l.shown = goServer(t, l.tab, Where{Typed: root + "/sites"})
	l.lose(t)
	return l
}

type lost struct {
	tab       *Tab
	seen      *states
	at        int // the states seen so far
	srv       *testutil.SSHD
	root, dir string // the server's home, and the scratch ssh folder
	shown     Folder
}

func (l *lost) until(t *testing.T, want string) (s State) {
	t.Helper()
	s, l.at = l.seen.until(t, l.at, want, link(want))
	return s
}

func (l *lost) lose(t *testing.T) {
	t.Helper()
	began := time.Now()
	l.srv.Reset()
	if s := l.until(t, LinkLost); s.Reason != "" || s.Question != nil {
		t.Errorf("lost: %+v", s)
	}
	if took := time.Since(began); took > 2*time.Second {
		t.Errorf("the loss was told after %v", took)
	}
}

// config writes the scratch ssh config for box again.
func (l *lost) config(t *testing.T, srv *testutil.SSHD, extra string) {
	t.Helper()
	text := srv.Alias("box") + "  IdentityFile " + filepath.Join(l.dir, "id") + "\n" + extra
	if err := os.WriteFile(filepath.Join(l.dir, "config"), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func (l *lost) known(t *testing.T, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(l.dir, "known_hosts"), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// quick fails when f takes longer than a second.
func quick(t *testing.T, what string, f func()) {
	t.Helper()
	began := time.Now()
	if f(); time.Since(began) > time.Second {
		t.Errorf("%s took %v", what, time.Since(began))
	}
}

// same checks that the folder on show is the one from before the loss.
func (l *lost) same(t *testing.T, want ...string) Folder {
	t.Helper()
	now := goServer(t, l.tab, Where{Folder: l.shown.ID})
	if now.ID != l.shown.ID || now.Path != l.shown.Path || now.Missing != "" || !slices.Equal(names(now), want) {
		t.Errorf("after: %+v\nbefore: %+v", now, l.shown)
	}
	for _, i := range l.shown.Items {
		if slices.Contains(want, i.Name) && find(t, now, i.Name).ID != i.ID {
			t.Errorf("%s has another ID", i.Name)
		}
	}
	return now
}

func TestTab_Lost(t *testing.T) {
	l := lostTab(t)
	n := l.srv.Accepted()
	dir := find(t, l.shown, "dir")
	for _, w := range []Where{{}, {Folder: l.shown.ID}, {Folder: l.shown.ID, Item: dir.ID}, {Folder: l.shown.ID, Up: true}, {Typed: "/"}} {
		if _, p := l.tab.Go(Server, w); p.Code != "failed" || p.Reason != "the connection was lost" {
			t.Errorf("Go(%+v): %+v", w, p)
		}
	}
	if got := l.tab.LinkTargets(Server, l.shown.ID, []int{dir.ID}); len(got) != 0 {
		t.Errorf("targets %v", got)
	}
	goTo(t, l.tab, Where{})
	l.tab.Connect() // only Reconnect does it
	time.Sleep(3 * time.Second)
	if l.srv.Accepted() != n || l.tab.State().Link != LinkLost {
		t.Errorf("%d connections, want %d; %+v", l.srv.Accepted(), n, l.tab.State())
	}
}

func TestTab_Reconnect(t *testing.T) {
	l := lostTab(t)
	n := l.srv.Accepted()
	if err := os.Remove(filepath.Join(l.root, "sites", "goes")); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(l.root, "sites", "new"), "")
	l.tab.Reconnect()
	l.tab.Reconnect()
	quick(t, "the Mac side", func() { goTo(t, l.tab, Where{}) })
	l.until(t, LinkReconnecting)
	if s := l.until(t, LinkUp); s.Reason != "" || s.Server != "box" {
		t.Errorf("up: %+v", s)
	}
	now := l.same(t, "dir", "new", "stays")
	for _, i := range l.shown.Items {
		if i.ID == find(t, now, "new").ID {
			t.Errorf("the new item has the ID of %s", i.Name)
		}
	}
	if got := l.srv.Accepted(); got != n+1 {
		t.Errorf("%d connections, want %d", got, n+1)
	}
	// And once more, from the connection Reconnect made.
	l.lose(t)
	l.tab.Reconnect()
	l.until(t, LinkUp)
	l.same(t, "dir", "new", "stays")
}

func TestTab_ReconnectFolderGone(t *testing.T) {
	l := lostTab(t)
	if err := os.RemoveAll(filepath.Join(l.root, "sites")); err != nil {
		t.Fatal(err)
	}
	l.tab.Reconnect()
	l.until(t, LinkUp)
	if f := goServer(t, l.tab, Where{Folder: l.shown.ID}); f.Path != l.root || f.Missing != l.root+"/sites" {
		t.Errorf("shows %+v", f)
	}
}

func TestTab_ReconnectCancelled(t *testing.T) {
	l := lostTab(t)
	// The server is another one now, and asks for a password.
	srv := testutil.StartSSHD(t, testutil.SSHDOptions{Password: "s3cret", SFTP: testutil.SFTPServer(l.root)})
	l.config(t, srv, "")
	l.known(t, srv.KnownHostsLine(srv.HostKey))
	asked := func() *Question {
		t.Helper()
		l.tab.Reconnect()
		var s State
		s, l.at = l.seen.until(t, l.at, "asked", func(s State) bool { return s.Question != nil })
		if s.Link != LinkReconnecting {
			t.Errorf("asked as %+v", s)
		}
		return s.Question
	}
	for _, cancel := range []func(q *Question){
		func(q *Question) { l.tab.Answer(q.ID, false, "") },
		func(*Question) { l.tab.CancelConnect() },
	} {
		cancel(asked())
		if s := l.until(t, LinkLost); s.Reason != "" || s.Question != nil || s.Error != "" {
			t.Errorf("cancelled: %+v", s)
		}
	}
	l.tab.Answer(asked().ID, true, "s3cret")
	l.until(t, LinkUp)

	// Behind the alias is another server now, so what was on show means nothing there.
	dir := find(t, l.shown, "dir").ID
	if _, p := l.tab.Go(Server, Where{Folder: l.shown.ID, Item: dir}); p.Reason != "it's no longer there" {
		t.Errorf("opened an item of the other server: %+v", p)
	}
	if p := l.tab.Transfer(Server, l.shown.ID, []int{dir}, Target{}); p.Code == "" {
		t.Error("copied one")
	}
	now := goServer(t, l.tab, Where{Folder: l.shown.ID})
	if now.ID <= l.shown.ID || now.Path != l.shown.Path || now.Missing != "" || find(t, now, "dir").ID == dir {
		t.Errorf("read again: %+v\nbefore: %+v", now, l.shown)
	}
}

func TestTab_ReconnectFailed(t *testing.T) {
	l := lostTab(t)
	closed, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := closed.Addr().(*net.TCPAddr).Port
	_ = closed.Close()
	l.config(t, &testutil.SSHD{Port: port}, "")
	l.tab.Reconnect()
	want := "ssh: connect to host 127.0.0.1 port " + strconv.Itoa(port) + ": Connection refused"
	if s := l.until(t, LinkLost); s.Reason != want || s.Error != "" || s.Said != "" {
		t.Errorf("refused: %+v", s)
	}

	l.config(t, l.srv, "")
	l.known(t, l.srv.KnownHostsLine(testutil.NewSSHSigner(t).PublicKey()))
	n := l.srv.AuthAttempts()
	l.tab.Reconnect()
	if s := l.until(t, LinkFailed); s.Error != sshconn.SFTPHostKey || !strings.Contains(s.Said, "known_hosts:1") {
		t.Errorf("another key: %+v", s)
	}
	if got := l.srv.AuthAttempts(); got != n {
		t.Error("signed in to a server with another key")
	}
	l.known(t, l.srv.KnownHostsLine(l.srv.HostKey))
	l.tab.Connect() // Try Again
	l.until(t, LinkUp)
	l.same(t, "dir", "goes", "stays")
}

func TestLastLine(t *testing.T) {
	for said, want := range map[string]string{
		"one\ntwo: gone.\n\n":    "two: gone",
		"":                       "",
		"a\u202eb\x1b[2J":        "ab[2J",
		strings.Repeat("é", 500): strings.Repeat("é", 200),
	} {
		if got := lastLine(said); got != want {
			t.Errorf("%q: %q, want %q", said, got, want)
		}
	}
}

func TestTab_ReconnectUsesNewDetails(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dir := testutil.ScratchSSH(t, "")
	key := filepath.Join(dir, "id")
	public := testutil.NewSSHKeyFile(t, key)
	first := testutil.StartSSHD(t, testutil.SSHDOptions{AuthorizedKeys: []ssh.PublicKey{public}, SFTP: testutil.SFTPServer(root)})
	second := testutil.StartSSHD(t, testutil.SSHDOptions{AuthorizedKeys: []ssh.PublicKey{public}, SFTP: testutil.SFTPServer(root)})
	known := first.KnownHostsLine(first.HostKey) + second.KnownHostsLine(second.HostKey)
	if err := os.WriteFile(filepath.Join(dir, "known_hosts"), []byte(known), 0o600); err != nil {
		t.Fatal(err)
	}

	tabs := newTabs(t)
	tabs.Connections = t.TempDir()
	seen := &states{}
	tabs.Emit = seen.add
	t.Cleanup(tabs.CloseAll)
	catalog := sshconn.OpenCatalog(tabs.Connections)
	record := sshconn.Connection{Host: "127.0.0.1", User: "tester", Port: strconv.Itoa(first.Port), Auth: sshconn.AuthKey, KeyFile: key}
	if record.ID, err = catalog.Save(record, nil); err != nil {
		t.Fatal(err)
	}
	target, _, err := sshconn.SavedTarget(tabs.Connections, record.ID)
	if err != nil {
		t.Fatal(err)
	}
	tab := tabs.Open(target, "id:"+record.ID, t.TempDir())
	if s := tab.State(); s.Server != "tester@127.0.0.1" || s.Port != first.Port {
		t.Errorf("a new tab: %+v", s)
	}
	l := lost{tab: tab, seen: seen, srv: first}
	tab.Connect()
	l.until(t, LinkUp)
	l.lose(t)

	// A record that can't be used now can be repaired.
	good, err := os.ReadFile(catalog.Path())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(catalog.Path(), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	tab.Reconnect()
	if s := l.until(t, LinkLost); s.Reason != "the saved connections file can't be read or isn't valid" {
		t.Errorf("an unreadable file: %+v", s)
	}
	if err := os.WriteFile(catalog.Path(), good, 0o600); err != nil {
		t.Fatal(err)
	}

	record.Port = strconv.Itoa(second.Port)
	if _, err := catalog.Save(record, nil); err != nil {
		t.Fatal(err)
	}
	tab.Reconnect()
	if s := l.until(t, LinkUp); s.Port != second.Port {
		t.Errorf("up: %+v", s)
	}
	if first.Accepted() != 1 || second.Accepted() != 1 {
		t.Errorf("%d and %d connections", first.Accepted(), second.Accepted())
	}

	if err := catalog.Delete(record.ID); err != nil {
		t.Fatal(err)
	}
	goServer(t, tab, Where{}) // the tab goes on
	l.srv = second
	l.lose(t)
	tab.Reconnect()
	l.until(t, LinkGone)
	tab.Reconnect()
	tab.Connect()
	if s := tab.State(); s.Link != LinkGone || second.Accepted() != 1 {
		t.Errorf("after gone: %+v", s)
	}

	// An alias that left the config: the list the sidebar has.
	home := t.TempDir()
	write(t, filepath.Join(home, ".ssh", "config"), "Host box\n")
	if err := os.WriteFile(filepath.Join(dir, "config"), []byte(second.Alias("box")+"  IdentityFile "+key+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	l.tab = tabs.Open(sshconn.Target{Host: "box"}, "alias:box", home)
	l.tab.Connect()
	l.until(t, LinkUp)
	l.lose(t)
	write(t, filepath.Join(home, ".ssh", "config"), "Host other\n")
	l.tab.Reconnect()
	l.until(t, LinkGone)
	tabs.CloseAll()
	noSSH(t)
}

// A server that takes nothing more: writes hang until ssh gives the link up.
func TestTab_FrozenServer(t *testing.T) {
	l := lostTab(t)
	// stall reconnects to a server of its own and fills everything on the way to it.
	stall := func() *sync.WaitGroup {
		t.Helper()
		public := testutil.NewSSHKeyFile(t, filepath.Join(l.dir, "id"))
		srv := testutil.StartSSHD(t, testutil.SSHDOptions{AuthorizedKeys: []ssh.PublicKey{public}, SFTP: testutil.SFTPServer(l.root)})
		l.config(t, srv, "  ServerAliveInterval 1\n")
		l.known(t, srv.KnownHostsLine(srv.HostKey))
		quick(t, "Reconnect", l.tab.Reconnect)
		l.until(t, LinkUp)
		f, err := l.tab.pane(Server).side.(remote).client.Create(l.root + "/big")
		if err != nil {
			t.Fatal(err)
		}
		srv.Freeze()
		var writes sync.WaitGroup
		const piece = 32 << 10
		for i := range 256 {
			writes.Go(func() { _, _ = f.WriteAt(make([]byte, piece), int64(i*piece)) })
		}
		inWrite := func() bool {
			var all strings.Builder
			_ = pprof.Lookup("goroutine").WriteTo(&all, 1)
			return strings.Contains(all.String(), "sshconn.(*SFTP).Write")
		}
		testutil.WaitFor(t, 5*time.Second, func() bool {
			if !inWrite() {
				return false
			}
			time.Sleep(100 * time.Millisecond)
			return inWrite()
		}, "no write hangs")
		return &writes
	}

	writes := stall()
	problem := make(chan Problem, 1)
	go func() { _, p := l.tab.Go(Server, Where{Folder: l.shown.ID}); problem <- p }()
	quick(t, "the Mac side", func() { goTo(t, l.tab, Where{}) })
	l.until(t, LinkLost)
	writes.Wait()
	if p := <-problem; p.Code == "" {
		t.Errorf("the read: %+v", p)
	}

	writes = stall()
	began := time.Now()
	l.tab.tabs.Close(l.tab.ID)
	if took := time.Since(began); took > 2*time.Second {
		t.Errorf("closing took %v", took)
	}
	writes.Wait()
}

func TestTab_FirstFolderIsRemembered(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(home, "sites", "x"), "")
	write(t, filepath.Join(home, "other", "x"), "")
	tabs := newTabs(t)
	t.Cleanup(tabs.CloseAll)
	folders := map[string]string{"id:c1": "sites", "alias:box": "other"}
	for _, visit := range []string{"first", "second"} {
		for key, name := range folders {
			tab := tabs.Open(sshconn.Target{Host: "h"}, key, t.TempDir())
			connected(t, tab, testutil.SFTPServer(home))
			f := goServer(t, tab, Where{})
			want := home
			if visit == "second" {
				want += "/" + name
			}
			if f.Path != want {
				t.Errorf("%s visit of %s starts in %q, want %q", visit, key, f.Path, want)
			}
			goServer(t, tab, Where{Typed: home + "/" + name})
		}
	}
}
