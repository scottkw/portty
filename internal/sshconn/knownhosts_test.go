package sshconn

// Phase 28 (SSHT-04): a config that throws known hosts away must not hide a
// changed key. Jump hosts are only ever evaluated here (`ssh -G`, which
// connects to nothing): no test opens a connection through one.

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/scottkw/portty/internal/testutil"
)

// overridesFor asks for the overrides of t under the scratch config.
func overridesFor(t *testing.T, target Target) ([]string, error) {
	t.Helper()
	cmd, remove, err := command(target)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(remove)
	lines, _, err := knownHostsOverrides(context.Background(), target, cmd.Args[2])
	return lines, err
}

// named returns the hosts an override names; "*" is the whole session.
func named(lines []string) []string {
	var out []string
	for _, l := range lines {
		if h, ok := strings.CutPrefix(l, "Host "); ok {
			out = append(out, h)
		}
	}
	return out
}

// effective is what `ssh -G` reports for host through the final wrapper.
func effective(t *testing.T, host string, overrides []string) []string {
	t.Helper()
	cmd, remove, err := command(Target{Host: host})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(remove)
	f, err := files()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cmd.Args[2], []byte(configText(f, overrides)), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd.Args = append([]string{cmd.Args[0], "-G"}, cmd.Args[1:]...)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("ssh -G %s: %v", host, err)
	}
	return strings.Split(string(out), "\n")
}

func TestKnownHosts_ChangedKeyStillStops(t *testing.T) {
	for _, file := range []string{"/dev/null", "none"} {
		t.Run(filepath.Base(file), func(t *testing.T) {
			isolate(t)
			srv, dir := testutil.ScratchLogin(t, testutil.SSHDOptions{Greeting: "ready\r\n"})
			known := filepath.Join(dir, "known_hosts")
			if err := os.Remove(known); err != nil {
				t.Fatal(err)
			}
			config := srv.Alias("box") + "  IdentityFile " + filepath.Join(dir, "id") + "\n" +
				"  UserKnownHostsFile " + file + "\n  StrictHostKeyChecking no\n"
			if err := os.WriteFile(filepath.Join(dir, "config"), []byte(config), 0o600); err != nil {
				t.Fatal(err)
			}

			s := start(t, Target{Host: "box"})
			s.expect("Are you sure you want to continue connecting")
			s.send("yes\r")
			s.signedIn()
			if b, err := os.ReadFile(known); err != nil || strings.Count(string(b), "\n") != 1 {
				t.Fatalf("known_hosts %q, %v; want the accepted key", b, err)
			}

			// The server's key is no longer the one on file.
			changed := srv.KnownHostsLine(testutil.NewSSHSigner(t).PublicKey())
			if err := os.WriteFile(known, []byte(changed), 0o600); err != nil {
				t.Fatal(err)
			}
			before := srv.AuthAttempts()
			s = start(t, Target{Host: "box"})
			s.expect("REMOTE HOST IDENTIFICATION HAS CHANGED")
			if out := s.held(); strings.Contains(out, "ready") {
				t.Errorf("it connected: %q", out)
			}
			if n := srv.AuthAttempts() - before; n != 0 {
				t.Errorf("%d sign-in attempts against a changed key", n)
			}
		})
	}
}

// Only a host whose every file is thrown away gets the normal one.
func TestKnownHosts_OwnFilesStay(t *testing.T) {
	dir := scratch(t, "")
	own := filepath.Join(dir, "own")
	for name, line := range map[string]string{
		"default":           "",
		"a file of its own": "UserKnownHostsFile " + own,
		"two files":         "UserKnownHostsFile " + own + " /dev/null",
	} {
		scratch(t, "Host box\n  "+line+"\n")
		if got, err := overridesFor(t, Target{Host: "box"}); err != nil || got != nil {
			t.Errorf("%s: %q, %v; want no override", name, got, err)
		}
	}
}

// An override is for one host: the others keep their files, and the user's
// options still apply to all of them.
func TestKnownHosts_OneHostOnly(t *testing.T) {
	dir := scratch(t, "")
	own := filepath.Join(dir, "own")
	if err := os.WriteFile(filepath.Join(dir, "config"), []byte(
		"Host box\n  UserKnownHostsFile /dev/null\n  User fromconfig\n"+
			"Host other\n  UserKnownHostsFile "+own+"\n"+
			"Host *\n  Compression yes\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := files()
	if err != nil {
		t.Fatal(err)
	}
	lines, err := overridesFor(t, Target{Host: "box"})
	if err != nil || !slices.Equal(named(lines), []string{"box"}) {
		t.Fatalf("overrides %q, %v", lines, err)
	}
	for host, want := range map[string][]string{
		"box":   {"userknownhostsfile " + f.knownHosts, "user fromconfig", "compression yes", "stricthostkeychecking ask"},
		"other": {"userknownhostsfile " + own, "compression yes", "stricthostkeychecking ask"},
	} {
		got := effective(t, host, lines)
		for _, w := range want {
			if !slices.Contains(got, w) {
				t.Errorf("%s: ssh -G has no line %q", host, w)
			}
		}
	}
}

func TestKnownHosts_JumpHosts(t *testing.T) {
	const config = "Host box\n  ProxyJump hop1,hop2\n" +
		"Host hop2\n  UserKnownHostsFile /dev/null\n  StrictHostKeyChecking no\n  ControlMaster auto\n"
	scratch(t, config)
	f, err := files()
	if err != nil {
		t.Fatal(err)
	}
	lines, err := overridesFor(t, Target{Host: "box"})
	if err != nil || !slices.Equal(named(lines), []string{"hop2"}) {
		t.Fatalf("overrides %q, %v; want hop2 only", lines, err)
	}
	for _, host := range []string{"box", "hop1", "hop2"} {
		got := effective(t, host, lines)
		for _, want := range []string{
			"userknownhostsfile " + f.knownHosts, "stricthostkeychecking ask", "controlmaster false",
		} {
			if !slices.Contains(got, want) {
				t.Errorf("%s: ssh -G has no line %q", host, want)
			}
		}
	}
}

// chain is a config where box jumps through hop1, hop1 through hop2, and so on;
// every host throws its known hosts away.
func chain(hops int) string {
	text := "Host box\n  ProxyJump hop1\n"
	for i := 1; i < hops; i++ {
		text += fmt.Sprintf("Host hop%d\n  ProxyJump hop%d\n", i, i+1)
	}
	return text + "Host *\n  UserKnownHostsFile /dev/null\n"
}

func TestKnownHosts_FollowsHops(t *testing.T) {
	const gone = "  UserKnownHostsFile /dev/null\n"
	for name, c := range map[string]struct {
		config string
		want   []string
	}{
		"a hop of a hop": {"Host box\n  ProxyJump hop1\nHost hop1\n  ProxyJump hop2\nHost hop2\n" + gone, []string{"hop2"}},
		"a loop": {"Host box\n  ProxyJump hop1\nHost hop1\n  ProxyJump hop2\n" + gone +
			"Host hop2\n  ProxyJump hop1\n", []string{"hop1"}},
		"user and port": {"Host box\n  ProxyJump someone@hop:2222\nMatch originalhost hop user someone\n" + gone, []string{"hop"}},
		"IPv6":          {"Host box\n  ProxyJump [::1]:22\nHost ::1\n" + gone, []string{"::1"}},
		"a URI":         {"Host box\n  ProxyJump ssh://someone@hop:22\nHost hop\n" + gone, []string{"hop"}},
		"no jump":       {"Host box\n  ProxyJump none\n" + gone, []string{"box"}},
		"a token":       {"Host box\n  ProxyJump %r@hop\n", []string{"*"}},
		"unsafe name":   {"Host box\n  ProxyJump ho*p\n", []string{"*"}},
		"16 hops":       {chain(maxHops), nil}, // every one by name, checked below
		"17 hops":       {chain(maxHops + 1), []string{"*"}},
	} {
		scratch(t, c.config)
		lines, err := overridesFor(t, Target{Host: "box"})
		got := named(lines)
		if name == "16 hops" {
			if err != nil || len(got) != maxHops+1 || slices.Contains(got, "*") {
				t.Errorf("%s: %q, %v", name, got, err)
			}
			continue
		}
		if err != nil || !slices.Equal(got, c.want) {
			t.Errorf("%s: override for %q, %v; want %q", name, got, err, c.want)
		}
	}
}

func TestKnownHosts_ParseHop(t *testing.T) {
	for in, want := range map[string]Target{
		"hop":                   {Host: "hop"},
		"u@hop:2222":            {Host: "hop", User: "u", Port: 2222},
		"[::1]:22":              {Host: "::1", Port: 22},
		"u@[fe80::1]":           {Host: "fe80::1", User: "u"},
		"fe80::1":               {Host: "fe80::1"},
		"ssh://u@hop:22":        {Host: "hop", User: "u", Port: 22},
		"ssh://hop/":            {Host: "hop"},
		"name@domain@hop:22022": {Host: "hop", User: "name@domain", Port: 22022},
	} {
		if got := parseHop(in); got != want {
			t.Errorf("parseHop(%q) = %+v, want %+v", in, got, want)
		}
	}
}

// listener counts nothing until asked: a connection made to it stays queued.
func listener(t *testing.T) (*net.TCPListener, string) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	return l.(*net.TCPListener), fmt.Sprintf("Host box\n  HostName 127.0.0.1\n  Port %d\n", l.Addr().(*net.TCPAddr).Port)
}

func noConnection(t *testing.T, l *net.TCPListener) {
	t.Helper()
	_ = l.SetDeadline(time.Now().Add(200 * time.Millisecond))
	if c, err := l.Accept(); err == nil {
		c.Close()
		t.Error("ssh connected")
	} else if !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Error(err)
	}
}

// What ssh can't evaluate, Portty can't check: nothing connects.
func TestRun_BadConfigConnectsNowhere(t *testing.T) {
	tmp := isolate(t)
	l, config := listener(t)
	testutil.ScratchSSH(t, config+"  NoSuchOption yes\n")
	s := start(t, Target{Host: "box"})
	s.expect(closingLine)
	out := s.held()
	if at := strings.Index(out, "Bad configuration option"); at < 0 || at > strings.Index(out, closingLine) {
		t.Errorf("ssh's message is not above the closing line: %q", out)
	}
	noConnection(t, l)
	if w := wrappers(tmp); len(w) != 0 {
		t.Errorf("left %v", w)
	}
}

// Ctrl-C holds and ending the session ends it while ssh -G is still running.
func TestRun_InterruptedWhileEvaluating(t *testing.T) {
	for name, end := range map[string]func(*tab){
		"Ctrl-C":    func(s *tab) { s.send("\x03"); s.held() },
		"hang up":   func(s *tab) { _ = syscall.Kill(-s.sess.Pid(), syscall.SIGHUP); s.ended(2 * time.Second) },
		"terminate": func(s *tab) { _ = syscall.Kill(s.sess.Pid(), syscall.SIGTERM) },
	} {
		t.Run(name, func(t *testing.T) {
			tmp := isolate(t)
			t.Setenv("SHELL", "/bin/sh") // runs the command below
			l, config := listener(t)
			mark := filepath.Join(tmp, "evaluating")
			testutil.ScratchSSH(t, "Match exec \"echo $$ >"+mark+"; exec sleep 30\"\n"+config)
			s := start(t, Target{Host: "box"})
			testutil.WaitFor(t, 15*time.Second, func() bool { _, err := os.Stat(mark); return err == nil }, "ssh -G never ran")
			end(s)
			if name == "terminate" {
				select {
				case <-s.done:
				case <-time.After(5 * time.Second):
					t.Fatal("the supervisor waited for ssh -G")
				}
				// Only the supervisor and ssh were signalled: the user's own
				// command goes on, and this test stops it.
				b, err := os.ReadFile(mark)
				if err != nil {
					t.Fatal(err)
				}
				pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
				if err != nil {
					t.Fatal(err)
				}
				_ = syscall.Kill(pid, syscall.SIGKILL)
				s.noneLeft()
			}
			noConnection(t, l)
			testutil.WaitFor(t, 2*time.Second, func() bool { return len(wrappers(tmp)) == 0 }, "the wrapper folder is left")
		})
	}
}
