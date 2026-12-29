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
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pkg/sftp"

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
	client, err := sftp.NewClientPipe(ours, ours)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	tab.up(client)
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
	quick := func(what string, f func()) {
		t.Helper()
		began := time.Now()
		if f(); time.Since(began) > time.Second {
			t.Errorf("%s took %v", what, time.Since(began))
		}
	}
	pane := tab.pane(Server)
	testutil.WaitFor(t, 5*time.Second, func() bool { pane.mu.Lock(); defer pane.mu.Unlock(); return pane.stop != nil }, "the read didn't start")
	quick("the Mac side", func() { goTo(t, tab, Where{}) })
	go open() // another path, or the shown folder after Esc
	quick("letting go", func() {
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
	tab.Connect() // does nothing
	srv.Reset()
	seen.until(t, at, "failed", link(LinkFailed))
	if srv.Accepted() != n {
		t.Error("it connected without being asked")
	}
	if _, p := tab.Go(Server, Where{}); p.Reason != "the connection was lost" {
		t.Errorf("without a link: %+v", p)
	}
	noSSH(t)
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
