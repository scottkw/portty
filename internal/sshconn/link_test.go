package sshconn

// Phase 29 (SSHT-06, SSHT-07): a lost link, told from every other end, and the
// next attempt. Driven as in run_test.go: a real ssh on a real PTY against a
// server on 127.0.0.1.

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/scottkw/portty/internal/testutil"
)

// The words are the UI contract, so the tests spell them out.
const (
	wantLost  = "Portty: connection lost. Press Return to reconnect."
	wantRetry = "Portty: couldn't reconnect. Press Return to try again."
)

// inOrder fails unless every part is in out, each after the one before.
func inOrder(t *testing.T, out string, parts ...string) {
	t.Helper()
	at := 0
	for _, p := range parts {
		i := strings.Index(out[at:], p)
		if i < 0 {
			t.Fatalf("%q is missing or out of order in %q", p, out)
		}
		at += i + len(p)
	}
}

// expectCount waits for the nth copy of want.
func (s *tab) expectCount(want string, n int) {
	s.t.Helper()
	testutil.WaitFor(s.t, 15*time.Second, func() bool { return strings.Count(s.output(), want) >= n }, "not %d times %q in the tab", n, want)
}

// lostTab signs in to a server that then cuts the connection, and waits for
// the line about it.
func lostTab(t *testing.T) (*testutil.SSHD, string, *tab) {
	t.Helper()
	srv, dir := testutil.ScratchLogin(t, testutil.SSHDOptions{Greeting: "ready\r\n"})
	s := start(t, Target{Host: "box"})
	s.expect("ready")
	s.send("first shell\r")
	s.expect("first shell")
	s.send("drop\r")
	s.expect(wantLost)
	return srv, dir, s
}

func TestRun_LostLink(t *testing.T) {
	tmp := isolate(t)
	_, _, s := lostTab(t)
	s.stillRunning()
	out := s.output()
	inOrder(t, out, "first shell", modeReset, "Connection to 127.0.0.1 closed by remote host.", wantLost)
	if strings.Contains(out, closingLine) || strings.Count(out, "closed by remote host.") != 1 {
		t.Errorf("output %q", out)
	}
	if w := wrappers(tmp); len(w) != 0 {
		t.Errorf("left %v", w)
	}
}

func TestRun_ReturnReconnects(t *testing.T) {
	isolate(t)
	srv, _, s := lostTab(t)
	s.send("\r")
	s.expectCount("ready", 2)
	if n := srv.Shells(); n != 2 {
		t.Fatalf("%d shells, want 2", n)
	}
	// The same process, now the next attempt.
	ps, err := exec.Command("/bin/ps", "-ww", "-o", "command=", "-p", strconv.Itoa(s.sess.Pid())).Output()
	if err != nil || !strings.Contains(string(ps), " --reconnect ") {
		t.Errorf("process %d is %q, %v; want --reconnect", s.sess.Pid(), ps, err)
	}
	inOrder(t, s.output(), "first shell", wantLost, "Connecting to box…", "ready")
	s.send("exit 0\r")
	if code := s.exit(); code != 0 {
		t.Errorf("exit status %d, want 0", code)
	}
}

// Only a lost link is called one.
func TestRun_NotLost(t *testing.T) {
	never := func(t *testing.T, out string) {
		t.Helper()
		if strings.Contains(out, "connection lost") || strings.Contains(out, "reconnect") {
			t.Errorf("offered a reconnect: %q", out)
		}
	}
	shell := func(t *testing.T) *tab {
		isolate(t)
		testutil.ScratchLogin(t, testutil.SSHDOptions{Greeting: "ready\r\n"})
		s := start(t, Target{Host: "box"})
		s.expect("ready")
		return s
	}
	t.Run("remote exit 255", func(t *testing.T) {
		s := shell(t)
		s.send("exit 255\r")
		never(t, s.held())
	})
	t.Run("remote exit 3", func(t *testing.T) {
		s := shell(t)
		s.send("exit 3\r")
		if code := s.exit(); code != 3 {
			t.Errorf("exit status %d, want 3", code)
		}
		never(t, s.output())
	})
	t.Run("first try refused", func(t *testing.T) {
		isolate(t)
		testutil.ScratchSSH(t, "")
		s := start(t, Target{Host: "127.0.0.1", User: "tester", Port: closedPort(t)})
		never(t, s.held())
	})
	t.Run("wrong password", func(t *testing.T) {
		isolate(t)
		srv := testutil.StartSSHD(t, testutil.SSHDOptions{Password: "s3cret"})
		dir := testutil.ScratchSSH(t, srv.Alias("box"))
		if err := os.WriteFile(filepath.Join(dir, "known_hosts"), []byte(srv.KnownHostsLine(srv.HostKey)), 0o600); err != nil {
			t.Fatal(err)
		}
		s := start(t, Target{Host: "box"})
		for i := range 3 {
			s.expectCount("password:", i+1)
			s.send(fmt.Sprintf("wrong%d\r", i))
		}
		s.expect("Permission denied")
		never(t, s.held())
	})
	t.Run("exit after a reconnect", func(t *testing.T) {
		isolate(t)
		_, _, s := lostTab(t)
		s.send("\r")
		s.expectCount("ready", 2)
		s.send("exit 0\r")
		if code := s.exit(); code != 0 {
			t.Errorf("exit status %d, want 0", code)
		}
	})
}

func TestRun_LostEndSession(t *testing.T) {
	tmp := isolate(t)
	_, _, s := lostTab(t)
	_ = syscall.Kill(-s.sess.Pid(), syscall.SIGHUP)
	s.ended(2 * time.Second)
	if w := wrappers(tmp); len(w) != 0 {
		t.Errorf("left %v", w)
	}
}

// Portty's LocalCommand takes the place of the user's, so it runs theirs too.
func TestRun_UserLocalCommandStillRuns(t *testing.T) {
	tmp := isolate(t)
	_, dir := testutil.ScratchLogin(t, testutil.SSHDOptions{Greeting: "ready\r\n"})
	mark := filepath.Join(tmp, "ran")
	config := filepath.Join(dir, "config")
	b, err := os.ReadFile(config)
	if err != nil {
		t.Fatal(err)
	}
	// %% and the quotes must reach the shell as ssh reads them from a config.
	b = append(b, "  PermitLocalCommand yes\n  LocalCommand printf '%%s' 'a %% b' >"+mark+"\n"...)
	if err := os.WriteFile(config, b, 0o600); err != nil {
		t.Fatal(err)
	}
	s := start(t, Target{Host: "box"})
	s.expect("ready")
	testutil.WaitFor(t, 5*time.Second, func() bool { got, _ := os.ReadFile(mark); return string(got) == "a % b" },
		"the user's LocalCommand did not run")
	s.send("drop\r")
	s.expect(wantLost) // and Portty's ran as well
}
