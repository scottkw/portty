package sshconn

// Phase 28: the supervisor, driven as a session drives it: this test binary as
// "ssh-run" on a real PTY, with /usr/bin/ssh, scratch files and a server on
// 127.0.0.1. So signals, window sizes and terminal modes are the real ones.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/scottkw/portty/internal/pty"
	"github.com/scottkw/portty/internal/testutil"
)

// isolate gives the test its own temp folder, so wrapper folders left behind
// can be told from another run's. Call it before the first t.TempDir.
func isolate(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "psr-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	t.Setenv("TMPDIR", dir)
	return dir
}

func wrappers(tmp string) []string {
	m, _ := filepath.Glob(filepath.Join(tmp, "portty-ssh-*"))
	return m
}

// tab is one supervisor in a PTY.
type tab struct {
	t    *testing.T
	b    *pty.NativePTYBackend
	sess *pty.Session
	done chan struct{} // closed when the PTY read ends: the supervisor is gone

	mu  sync.Mutex
	out bytes.Buffer
}

func startArgs(t *testing.T, args []string) *tab {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return startProgram(t, exe, args)
}

func startProgram(t *testing.T, exe string, args []string) *tab {
	t.Helper()
	b := pty.NewNativePTYBackend()
	sess, err := b.Create(context.Background(), pty.CreateRequest{CLI: exe, Args: args, Cols: 80, Rows: 24, WorkDir: t.TempDir()})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	s := &tab{t: t, b: b, sess: sess, done: make(chan struct{})}
	t.Cleanup(func() { _ = b.Kill(sess.ID) })
	go func() {
		defer close(s.done)
		buf := make([]byte, 4096)
		for {
			n, err := sess.Read(buf)
			s.mu.Lock()
			s.out.Write(buf[:n])
			s.mu.Unlock()
			if err != nil {
				return
			}
		}
	}()
	return s
}

func start(t *testing.T, target Target) *tab {
	t.Helper()
	return startArgs(t, target.RunArgs())
}

func (s *tab) output() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.out.String()
}

func (s *tab) expect(want string) {
	s.t.Helper()
	testutil.WaitFor(s.t, 15*time.Second, func() bool { return strings.Contains(s.output(), want) }, "no %q in the tab", want)
}

func (s *tab) send(keys string) {
	s.t.Helper()
	if _, err := s.sess.Write([]byte(keys)); err != nil {
		s.t.Fatalf("send %q: %v", keys, err)
	}
}

// stillRunning fails if the supervisor ends within a short window.
func (s *tab) stillRunning() {
	s.t.Helper()
	select {
	case <-s.done:
		s.t.Fatalf("the tab closed; output %q", s.output())
	case <-time.After(300 * time.Millisecond):
	}
}

// ended waits for the supervisor to end and checks that nothing it started is
// left: its process group holds ssh too.
func (s *tab) ended(within time.Duration) {
	s.t.Helper()
	select {
	case <-s.done:
	case <-time.After(within):
		s.t.Fatalf("still running after %v; output %q", within, s.output())
	}
	s.noneLeft()
}

func (s *tab) noneLeft() {
	s.t.Helper()
	s.sess.ReapNaturalExit()
	testutil.WaitFor(s.t, 2*time.Second, func() bool {
		return errors.Is(syscall.Kill(-s.sess.Pid(), 0), syscall.ESRCH)
	}, "a process of the session is left")
}

// exit waits for a natural end and returns the exit status.
func (s *tab) exit() int {
	s.t.Helper()
	s.ended(10 * time.Second)
	return s.sess.ExitCode()
}

// held waits for the closing line, checks Return ends the tab, and returns the
// output.
func (s *tab) held() string {
	s.t.Helper()
	s.expect(closingLine)
	s.stillRunning()
	s.send("\r")
	if code := s.exit(); code != 255 {
		s.t.Errorf("exit status %d after a held failure, want 255", code)
	}
	return s.output()
}

// closedPort is a port on 127.0.0.1 nothing listens on.
func closedPort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

// The flags are a contract between builds: these lines may only grow.
func TestRunArgs_Contract(t *testing.T) {
	const id = "-i /k/id -o IdentitiesOnly=yes"
	const pw = "-o PubkeyAuthentication=no -o PreferredAuthentications=keyboard-interactive,password"
	for _, c := range []struct {
		target    Target
		args, ssh string
	}{
		{Target{Host: "box"}, "ssh-run -- box", "-- box"},
		{Target{Host: "h", User: "u"}, "ssh-run --user u -- h", "-l u -- h"},
		{Target{Host: "h", Port: 2222}, "ssh-run --port 2222 -- h", "-p 2222 -- h"},
		{Target{Host: "h", KeyFile: "/k/id"}, "ssh-run --key /k/id -- h", id + " -- h"},
		{Target{Host: "h", PasswordOnly: true}, "ssh-run --password-only -- h", pw + " -- h"},
		{Target{Host: "h", User: "u", Port: 1, KeyFile: "/k/id", PasswordOnly: true},
			"ssh-run --user u --port 1 --key /k/id --password-only -- h", "-l u -p 1 " + id + " -- h"},
		// Phase 29: ssh sees nothing of the three new flags.
		{Target{Host: "h", ConnectionID: "c1"}, "ssh-run --connection c1 -- h", "-- h"},
		{Target{Host: "box", Reconnect: true}, "ssh-run --reconnect -- box", "-- box"},
		{Target{Host: "h", User: "u", Port: 1, KeyFile: "/k/id", PasswordOnly: true, ConnectionID: "c1", Reconnect: true},
			"ssh-run --user u --port 1 --key /k/id --password-only --connection c1 --reconnect -- h", "-l u -p 1 " + id + " -- h"},
		{Target{Host: "h", ConnectionID: "c1", NoOffer: true}, "ssh-run --connection c1 --no-offer -- h", "-- h"},
		{Target{Host: "h", ConnectionID: "c1", Reconnect: true, NoOffer: true}, "ssh-run --connection c1 --reconnect --no-offer -- h", "-- h"},
	} {
		args := c.target.RunArgs()
		if got := strings.Join(args, " "); got != c.args {
			t.Errorf("RunArgs(%+v) = %q, want %q", c.target, got, c.args)
		}
		if got, err := parseRunArgs(args[1:]); err != nil || got != c.target {
			t.Errorf("parse %q = %+v, %v; want %+v", args, got, err, c.target)
		}
		testutil.ScratchSSH(t, "")
		cmd, remove, err := command(c.target)
		if err != nil {
			t.Fatal(err)
		}
		remove()
		if got := strings.Join(cmd.Args[3:], " "); cmd.Args[1] != "-F" || got != c.ssh {
			t.Errorf("ssh argv %q, want -F <file> %s", cmd.Args, c.ssh)
		}
	}
	for _, bad := range [][]string{
		{}, {"box"}, {"--"}, {"--", ""}, {"--", "a", "b"}, {"--bogus", "--", "box"}, {"-user", "u", "--", "box"},
		{"--user"}, {"--connection"}, {"--port", "0", "--", "h"}, {"--port", "70000", "--", "h"}, {"--port", "x", "--", "h"},
	} {
		if got, err := parseRunArgs(bad); err == nil {
			t.Errorf("parse %q = %+v, want an error", bad, got)
		}
	}
}

// Only someone running the hidden command by hand gets here.
func TestRun_NeedsATerminal(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	cmd := exec.Command(exe, RunCommand, "--", "box") // stdin is /dev/null
	cmd.Stderr = &stderr
	var exit *exec.ExitError
	if err := cmd.Run(); !errors.As(err, &exit) || exit.ExitCode() != 2 || !strings.Contains(stderr.String(), "needs a terminal") {
		t.Errorf("run = %v, stderr %q; want status 2", err, stderr.String())
	}
}

// A supervisor that just exits would take its message with it, so a bad call
// is held like any failure.
func TestRun_BadArgumentsHold(t *testing.T) {
	isolate(t)
	testutil.ScratchSSH(t, "")
	for _, args := range [][]string{{"ssh-run", "--bogus", "--", "box"}, {"ssh-run", "box"}, {"ssh-run", "--"}} {
		s := startArgs(t, args)
		out := s.held()
		if !strings.Contains(out, "Portty: ") || strings.Index(out, "Portty: ") >= strings.Index(out, closingLine) {
			t.Errorf("%q: no sentence before the closing line: %q", args, out)
		}
	}
}

func TestRun_ExitStatuses(t *testing.T) {
	for _, n := range []int{0, 1, 3, 254} {
		t.Run(strconv.Itoa(n), func(t *testing.T) {
			tmp := isolate(t)
			testutil.ScratchLogin(t, testutil.SSHDOptions{Greeting: "ready\r\n"})
			s := start(t, Target{Host: "box"})
			s.expect("ready")
			s.send(fmt.Sprintf("exit %d\r", n))
			if got := s.exit(); got != n {
				t.Errorf("exit status %d, want %d", got, n)
			}
			if strings.Contains(s.output(), closingLine) {
				t.Errorf("a normal end held the tab: %q", s.output())
			}
			if w := wrappers(tmp); len(w) != 0 {
				t.Errorf("left %v", w)
			}
		})
	}
	t.Run("255", func(t *testing.T) { // a dropped link is link_test.go's
		tmp := isolate(t)
		testutil.ScratchLogin(t, testutil.SSHDOptions{Greeting: "ready\r\n"})
		s := start(t, Target{Host: "box"})
		s.expect("ready")
		s.send("exit 255\r")
		s.held()
		if w := wrappers(tmp); len(w) != 0 {
			t.Errorf("left %v", w)
		}
	})
}

func TestRun_HoldOnFailure(t *testing.T) {
	tmp := isolate(t)
	testutil.ScratchSSH(t, "")
	port := closedPort(t)
	s := start(t, Target{Host: "127.0.0.1", User: "tester", Port: port})
	s.expect(closingLine)
	// ssh has ended, so its file is gone while the message is still shown.
	if w := wrappers(tmp); len(w) != 0 {
		t.Errorf("left %v", w)
	}
	s.send("x")
	s.send("\x03") // Ctrl-C
	s.send(" ")
	s.stillRunning()
	s.send("\r")
	if code := s.exit(); code != 255 {
		t.Errorf("exit status %d, want 255", code)
	}
	out := s.output()
	var at []int
	for _, part := range []string{
		fmt.Sprintf("Connecting to tester@127.0.0.1 port %d…", port),
		"Connection refused", modeReset, closingLine,
	} {
		at = append(at, strings.Index(out, part))
	}
	if !slices.IsSorted(at) || at[0] < 0 || at[1] < 0 || at[2] < 0 {
		t.Errorf("output out of order %v: %q", at, out)
	}
	if rest := out[at[3]+len(closingLine):]; strings.ContainsAny(rest, "x^") {
		t.Errorf("keys were echoed under the closing line: %q", rest)
	}
}

func TestRun_EarlierReturnDoesNotClose(t *testing.T) {
	isolate(t)
	srv := testutil.StartSSHD(t, testutil.SSHDOptions{Silent: true})
	testutil.ScratchSSH(t, srv.Alias("box"))
	s := start(t, Target{Host: "box"})
	s.expect("Connecting to box…")
	s.send("\r")
	s.stillRunning()
	srv.Release()
	s.held()
}

func TestRun_CtrlCAtPrompt(t *testing.T) {
	t.Run("password question", func(t *testing.T) {
		isolate(t)
		srv := testutil.StartSSHD(t, testutil.SSHDOptions{Password: "s3cret"})
		dir := testutil.ScratchSSH(t, srv.Alias("box"))
		if err := os.WriteFile(filepath.Join(dir, "known_hosts"), []byte(srv.KnownHostsLine(srv.HostKey)), 0o600); err != nil {
			t.Fatal(err)
		}
		s := start(t, Target{Host: "box"})
		s.expect("password:")
		s.send("\x03")
		s.held()
	})
	t.Run("remote shell", func(t *testing.T) {
		isolate(t)
		srv, _ := testutil.ScratchLogin(t, testutil.SSHDOptions{Greeting: "ready\r\n"})
		s := start(t, Target{Host: "box"})
		s.expect("ready")
		s.send("\x03")
		testutil.WaitFor(t, 5*time.Second, func() bool { return strings.Contains(srv.Typed(), "\x03") }, "Ctrl-C never reached the server")
		s.stillRunning()
		s.send("\r")
		s.send("exit 0\r")
		if code := s.exit(); code != 0 {
			t.Errorf("exit status %d, want 0", code)
		}
	})
}

func TestRun_EndSession(t *testing.T) {
	connected := func(t *testing.T) *tab {
		testutil.ScratchLogin(t, testutil.SSHDOptions{Greeting: "ready\r\n"})
		s := start(t, Target{Host: "box"})
		s.expect("ready")
		return s
	}
	holding := func(t *testing.T) *tab {
		testutil.ScratchSSH(t, "")
		s := start(t, Target{Host: "127.0.0.1", Port: closedPort(t)})
		s.expect(closingLine)
		return s
	}
	for state, open := range map[string]func(*testing.T) *tab{"connected": connected, "holding": holding} {
		for how, end := range map[string]func(*tab){
			// What End Session and a closing PTY do: the group gets SIGHUP.
			"hang up": func(s *tab) { _ = syscall.Kill(-s.sess.Pid(), syscall.SIGHUP) },
			// The supervisor alone is signalled: ssh must not outlive it.
			"terminate": func(s *tab) { _ = syscall.Kill(s.sess.Pid(), syscall.SIGTERM) },
			"end session": func(s *tab) {
				began := time.Now()
				_ = s.b.Kill(s.sess.ID)
				if d := time.Since(began); d > 1900*time.Millisecond {
					s.t.Errorf("End Session took %v: the supervisor needed SIGKILL", d)
				}
			},
		} {
			t.Run(state+"/"+how, func(t *testing.T) {
				tmp := isolate(t)
				s := open(t)
				end(s)
				s.ended(2 * time.Second)
				if w := wrappers(tmp); len(w) != 0 {
					t.Errorf("left %v", w)
				}
			})
		}
	}
}

func TestRun_ResizeReachesServer(t *testing.T) {
	isolate(t)
	srv, _ := testutil.ScratchLogin(t, testutil.SSHDOptions{Greeting: "ready\r\n"})
	s := start(t, Target{Host: "box"})
	s.expect("ready")
	if err := s.b.Resize(s.sess.ID, 101, 33); err != nil {
		t.Fatal(err)
	}
	testutil.WaitFor(t, 5*time.Second, func() bool {
		sizes := srv.Sizes()
		return len(sizes) > 0 && sizes[len(sizes)-1] == [2]int{101, 33}
	}, "the new size never reached the server")
}

func TestRun_NewHostKey(t *testing.T) {
	isolate(t)
	srv := testutil.StartSSHD(t, testutil.SSHDOptions{Password: "s3cret"})
	dir := testutil.ScratchSSH(t, srv.Alias("box"))
	known := filepath.Join(dir, "known_hosts")

	s := start(t, Target{Host: "box"})
	s.expect("Are you sure you want to continue connecting")
	if fp := ssh.FingerprintSHA256(srv.HostKey); !strings.Contains(s.output(), fp) {
		t.Errorf("the question does not name %s: %q", fp, s.output())
	}
	s.send("no\r")
	s.expect("Host key verification failed.")
	s.held()
	if b, err := os.ReadFile(known); err == nil && len(b) != 0 {
		t.Errorf("a refused key was written: %q", b)
	}

	s = start(t, Target{Host: "box"})
	s.expect("Are you sure you want to continue connecting")
	if n := srv.AuthAttempts(); n != 0 {
		t.Errorf("%d sign-in attempts before the answer", n)
	}
	s.send("yes\r")
	s.expect("password:")
	b, err := os.ReadFile(known)
	if err != nil || strings.Count(string(b), "\n") != 1 {
		t.Errorf("known_hosts %q, %v; want one line", b, err)
	}
}

// The user's own config must not be able to wave a changed key through.
func TestRun_ChangedHostKeyStops(t *testing.T) {
	isolate(t)
	srv, dir := testutil.ScratchLogin(t, testutil.SSHDOptions{Greeting: "ready\r\n"})
	other := filepath.Join(dir, "other_known_hosts")
	line := srv.KnownHostsLine(testutil.NewSSHSigner(t).PublicKey())
	config := srv.Alias("box") + "  IdentityFile " + filepath.Join(dir, "id") + "\n" +
		"  StrictHostKeyChecking no\n  UserKnownHostsFile " + other + "\n"
	for path, text := range map[string]string{other: line, filepath.Join(dir, "config"): config} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	s := start(t, Target{Host: "box"})
	s.expect("REMOTE HOST IDENTIFICATION HAS CHANGED")
	out := s.held()
	if !strings.Contains(out, "Host key verification failed.") || strings.Contains(out, "ready") {
		t.Errorf("output %q", out)
	}
	if n := srv.AuthAttempts(); n != 0 {
		t.Errorf("%d sign-in attempts against a changed key", n)
	}
	if b, _ := os.ReadFile(other); string(b) != line {
		t.Errorf("known_hosts changed: %q", b)
	}
}
