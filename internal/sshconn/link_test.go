package sshconn

// Phase 29 (SSHT-06, SSHT-07): a lost link, told from every other end, and the
// next attempt. Driven as in run_test.go: a real ssh on a real PTY against a
// server on 127.0.0.1.

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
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
	wantStart = "Portty: couldn't start the connection. Press Return to try again."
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

// ssh's own write fails before a read does: its line for that has two prefixes.
func TestRun_WriteFails(t *testing.T) {
	isolate(t)
	srv, dir := testutil.ScratchLogin(t, testutil.SSHDOptions{Greeting: "ready\r\n"})
	tmp := t.TempDir()
	proxy, closed := filepath.Join(tmp, "proxy.pl"), filepath.Join(tmp, "closed")
	if err := os.WriteFile(proxy, []byte(`use IO::Socket::INET; use IO::Select;
my ($port, $close) = @ARGV;
my $s = IO::Socket::INET->new(PeerAddr => "127.0.0.1", PeerPort => $port) or die;
binmode STDIN; binmode STDOUT; $| = 1;
my $all = IO::Select->new(\*STDIN, $s);
while (1) {
  if (-e $close) { close(STDIN); open(my $f, ">", "$close.done"); close($f); sleep 20; exit 0; }
  for my $h ($all->can_read(0.05)) {
    my $n = sysread($h, my $b, 65536); exit 0 unless $n;
    syswrite($h == $s ? *STDOUT : $s, $b);
  }
}
`), 0o600); err != nil {
		t.Fatal(err)
	}
	addConfig(t, dir, fmt.Sprintf("  ProxyCommand /usr/bin/perl %s %d %s\n", proxy, srv.Port, closed))
	s := start(t, Target{Host: "box"})
	s.expect("ready")
	if err := os.WriteFile(closed, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	testutil.WaitFor(t, 10*time.Second, func() bool { _, err := os.Stat(closed + ".done"); return err == nil }, "the proxy still reads")
	s.send("x")
	s.expect(wantLost)
	if out := s.output(); !strings.Contains(out, "ssh_packet_write_poll: Connection to ") || strings.Contains(out, closingLine) {
		t.Errorf("output %q", out)
	}
	s.stillRunning()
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

func TestLossLine(t *testing.T) {
	// judged reports what the writer makes of one line, written as ssh writes it.
	judged := func(line string) (lost, held bool) {
		var out bytes.Buffer
		e := &errOut{out: &out}
		if _, err := e.Write([]byte(line)); err != nil || out.String()+string(e.held) != line {
			t.Errorf("%q: passed %q and held %q, %v", line, out.String(), e.held, err)
		}
		return e.lost, len(e.held) > 0
	}
	for _, form := range []string{
		"Timeout, server %s not responding.",
		"Connection to %s closed by remote host.",
		"Read from remote host %s: Connection reset by peer",
		"client_loop: send disconnect: Broken pipe",
		"Connection reset by %s port %d",
		"Connection closed by %s port %d",
		"Connection to %s port %d timed out",
		"Disconnected from %s port %d",
		"ssh_dispatch_run_fatal: Connection to %s port %d: Broken pipe",
		"client_loop: ssh_packet_write_poll: Connection to %s port %d: Broken pipe",
	} {
		for _, at := range []struct {
			host string
			port int
		}{{"127.0.0.1", 22}, {"UNKNOWN", 65535}} {
			line := strings.NewReplacer("%s", at.host, "%d", strconv.Itoa(at.port)).Replace(form)
			for _, end := range []string{"\n", "\r\n"} {
				if lost, held := judged(line + end); !lost || !held {
					t.Errorf("%q: lost %v, held %v", line+end, lost, held)
				}
			}
		}
	}
	// What a normal end or the server's own word says is held, but isn't a loss.
	for _, line := range []string{
		"Connection to box closed.\r\n",
		"Received disconnect from 127.0.0.1 port 22:2: Too many authentication failures\r\n",
	} {
		if lost, held := judged(line); lost || !held {
			t.Errorf("%q: lost %v, held %v", line, lost, held)
		}
	}
	for _, line := range []string{
		"tester@127.0.0.1: Permission denied (publickey,password).\r\n",
		"ssh: connect to host 127.0.0.1 port 22: Connection refused\r\n",
		"ssh: connect to host 127.0.0.1 port 22: Operation timed out\r\n",
		"kex_exchange_identification: Connection closed by remote host\r\n",
		"Warning: Permanently added 'box' (ED25519) to the list of known hosts.\r\n",
	} {
		if lost, held := judged(line); lost || held {
			t.Errorf("%q: lost %v, held %v", line, lost, held)
		}
	}
	// A line that arrives in pieces shows at once and still counts.
	var out bytes.Buffer
	e := &errOut{out: &out}
	for _, piece := range []string{"Timeout, server h ", "not responding.\r\n"} {
		_, _ = e.Write([]byte(piece))
		if !strings.HasSuffix(out.String(), piece) {
			t.Errorf("%q was held back: %q", piece, out.String())
		}
	}
	if !e.lost {
		t.Error("a loss line in two pieces was missed")
	}
}

// A server's own program can write such lines without end.
func TestErrOut_HoldsTheLastOnly(t *testing.T) {
	line := []byte("Connection closed by 10.0.0.1 port 22\n")
	e := &errOut{out: io.Discard}
	for range maxSaid {
		_, _ = e.Write(line)
	}
	if len(e.held) != maxSaid || !bytes.HasSuffix(e.held, line) {
		t.Errorf("%d bytes held, ending in %q", len(e.held), e.held[max(0, len(e.held)-50):])
	}
}

// addConfig adds lines to the last block of the scratch config, which
// ScratchLogin leaves as box's.
func addConfig(t *testing.T, dir, lines string) {
	t.Helper()
	f, err := os.OpenFile(filepath.Join(dir, "config"), os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(lines); err != nil {
		t.Fatal(err)
	}
}

// signedInTab is a tab of box at its shell, with lines added to box's config.
func signedInTab(t *testing.T, lines string) (*testutil.SSHD, string, *tab) {
	t.Helper()
	srv, dir := testutil.ScratchLogin(t, testutil.SSHDOptions{Greeting: "ready\r\n"})
	addConfig(t, dir, lines)
	s := start(t, Target{Host: "box"})
	s.expect("ready")
	return srv, dir, s
}

func TestRun_LostWhenFrozen(t *testing.T) {
	isolate(t)
	srv, _, s := signedInTab(t, "  ServerAliveInterval 1\n")
	srv.Freeze()
	s.expect(wantLost)
	inOrder(t, s.output(), "ready", modeReset, "Timeout, server 127.0.0.1 not responding.", wantLost)
	s.stillRunning()
}

// A config that silences ssh must not hide the one line a frozen link gives.
func TestRun_QuietConfigStillLost(t *testing.T) {
	isolate(t)
	srv, _, s := signedInTab(t, "  ServerAliveInterval 1\n  LogLevel QUIET\n")
	srv.Freeze()
	s.expect(wantLost)
}

func TestRun_LostByReset(t *testing.T) {
	for _, typing := range []bool{false, true} {
		name := map[bool]string{false: "idle", true: "typing"}[typing]
		t.Run(name, func(t *testing.T) {
			isolate(t)
			srv, _, s := signedInTab(t, "")
			stop, stopped := make(chan struct{}), make(chan struct{})
			go func() {
				defer close(stopped)
				for typing {
					select {
					case <-stop:
						return
					case <-time.After(time.Millisecond):
						_, _ = s.sess.Write([]byte("k"))
					}
				}
			}()
			if typing {
				s.expect("kkk")
			}
			srv.Reset()
			s.expect(wantLost)
			close(stop)
			<-stopped
			out := s.output()
			said := out[strings.LastIndex(out, modeReset)+len(modeReset) : strings.Index(out, wantLost)]
			t.Logf("ssh said %q", said)
			if strings.TrimSpace(said) == "" {
				t.Errorf("no reason above the line: %q", out)
			}
			s.stillRunning()
		})
	}
}

// Without a sign-in nothing is lost, whatever ssh says about the end.
func TestRun_EndsBeforeSignIn(t *testing.T) {
	for name, cut := range map[string]func(*testutil.SSHD){
		"closed": (*testutil.SSHD).Release,
		"reset":  (*testutil.SSHD).Reset,
	} {
		t.Run(name, func(t *testing.T) {
			isolate(t)
			srv := testutil.StartSSHD(t, testutil.SSHDOptions{Silent: true})
			testutil.ScratchSSH(t, srv.Alias("box"))
			s := start(t, Target{Host: "box"})
			testutil.WaitFor(t, 15*time.Second, func() bool { return srv.Accepted() == 1 }, "ssh never connected")
			cut(srv)
			out := s.held()
			if strings.Contains(out, "connection lost") || strings.Contains(out, "reconnect") {
				t.Errorf("offered a reconnect: %q", out)
			}
		})
	}
}

// The refusal of macOS's Local Network setting can't be made here, so a
// ProxyCommand says what ssh says then. Nothing is connected to or looked up.
func TestRun_LocalNetworkHint(t *testing.T) {
	const hint = "Portty: if this server is on the same local network, check System Settings, Privacy & Security, Local Network on the Mac running this tab."
	for _, c := range []struct {
		host, reason string
		want         bool
	}{
		{"192.168.64.7", "No route to host", true},
		{"fe80::1", "No route to host", true},
		{"nas.local", "No route to host", true}, // a name: not looked up
		{"203.0.113.9", "No route to host", false},
		{"100.101.102.103", "No route to host", false}, // a tailnet address
		{"192.168.64.7", "Connection refused", false},
	} {
		t.Run(c.host+" "+c.reason, func(t *testing.T) {
			isolate(t)
			said := fmt.Sprintf("ssh: connect to host %s port 22: %s", c.host, c.reason)
			script := filepath.Join(t.TempDir(), "proxy")
			if err := os.WriteFile(script, []byte("echo '"+said+"' >&2\nexit 255\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			testutil.ScratchSSH(t, "Host box\n  ProxyCommand /bin/sh "+script+"\n")
			out := start(t, Target{Host: "box"}).held()
			failed, at := strings.Index(out, said), strings.Index(out, hint)
			if failed < 0 || (at >= 0) != c.want || c.want && (at < failed || at > strings.Index(out, closingLine)) {
				t.Errorf("hint at %d, ssh's line at %d, want a hint: %v; output %q", at, failed, c.want, out)
			}
		})
	}
}

func TestRun_KeepaliveDefaults(t *testing.T) {
	for name, c := range map[string]struct {
		config string
		want   []string
	}{
		"ours":            {"", []string{"serveraliveinterval 15", "serveralivecountmax 3"}},
		"the user's wins": {"Host box\n  ServerAliveInterval 90\n  ServerAliveCountMax 7\n", []string{"serveraliveinterval 90", "serveralivecountmax 7"}},
	} {
		scratch(t, c.config)
		got := effective(t, "box", nil)
		for _, w := range c.want {
			if !slices.Contains(got, w) {
				t.Errorf("%s: ssh -G has no line %q", name, w)
			}
		}
	}
}

func TestRun_ReasonReadable(t *testing.T) {
	const fullScreen, reason = "\x1b[?1049h", "Connection to 127.0.0.1 closed by remote host."
	isolate(t)
	srv, _, s := signedInTab(t, "")
	srv.Print(fullScreen + "a full-screen program")
	s.expect("a full-screen program")
	s.send("drop\r")
	s.expect(wantLost)
	out := s.output()
	inOrder(t, out, fullScreen, modeReset, reason, wantLost)
	if n := strings.Count(out, reason); n != 1 {
		t.Errorf("ssh's line is there %d times: %q", n, out)
	}
}

// A Return typed before the line was shown reconnects nothing.
func TestRun_LostDropsEarlierReturn(t *testing.T) {
	isolate(t)
	// The sleep holds ssh's error pipe, so the supervisor learns that ssh has
	// ended a second late: time for a Return that waits in the terminal.
	srv, _, s := signedInTab(t, "  ServerAliveInterval 1\n  PermitLocalCommand yes\n  LocalCommand sleep 30 &\n")
	srv.Freeze()
	s.send("\r")
	testutil.WaitFor(t, 15*time.Second, func() bool {
		return exec.Command("/usr/bin/pgrep", "-g", strconv.Itoa(s.sess.Pid()), "-x", "ssh").Run() != nil
	}, "ssh did not end")
	if strings.Contains(s.output(), wantLost) {
		t.Fatal("the line came too soon to type before it")
	}
	s.send("\r")
	s.expect(wantLost)
	s.stillRunning()
	if n := strings.Count(s.output(), "Connecting to "); n != 1 || srv.Accepted() != 1 {
		t.Errorf("reconnected on an earlier Return: %q", s.output())
	}
}

func TestRun_FailedReconnectIsOfferedAgain(t *testing.T) {
	isolate(t)
	srv, dir, s := lostTab(t)
	config := filepath.Join(dir, "config")
	good, err := os.ReadFile(config)
	if err != nil {
		t.Fatal(err)
	}
	refusing := strings.Replace(string(good), "Port "+strconv.Itoa(srv.Port), "Port "+strconv.Itoa(closedPort(t)), 1)
	if err := os.WriteFile(config, []byte(refusing), 0o600); err != nil {
		t.Fatal(err)
	}
	s.send("\r")
	s.expect(wantRetry)
	inOrder(t, s.output(), wantLost, "Connection refused", wantRetry)
	s.stillRunning()
	if err := os.WriteFile(config, good, 0o600); err != nil {
		t.Fatal(err)
	}
	s.send("\r")
	s.expectCount("ready", 2)
}

// An update replaces the program: for a moment there is none to start.
func TestRun_ProgramMissing(t *testing.T) {
	tmp := isolate(t)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	program, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	installed := filepath.Join(tmp, "portty-copy")
	install := func() {
		t.Helper()
		if err := os.WriteFile(installed, program, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	install()
	testutil.ScratchLogin(t, testutil.SSHDOptions{Greeting: "ready\r\n"})
	s := startProgram(t, installed, Target{Host: "box"}.RunArgs())
	s.expect("ready")
	s.send("drop\r")
	s.expect(wantLost)

	if err := os.Remove(installed); err != nil {
		t.Fatal(err)
	}
	s.send("\r")
	s.expect(wantStart)
	s.stillRunning()
	if out := s.output(); strings.Contains(out, "portty-copy") || strings.Contains(out, filepath.Base(tmp)) {
		t.Errorf("a path reached the tab: %q", out)
	}
	install()
	s.send("\r")
	s.expectCount("ready", 2)
	ps, err := exec.Command("/bin/ps", "-ww", "-o", "command=", "-p", strconv.Itoa(s.sess.Pid())).Output()
	if err != nil || !strings.Contains(string(ps), " --reconnect ") {
		t.Errorf("process %d is %q, %v; want the next attempt", s.sess.Pid(), ps, err)
	}
}

// The new process image has no handlers for a moment; the signal keys must not
// end it then.
func TestRun_CtrlCWhileRestarting(t *testing.T) {
	isolate(t)
	t.Setenv(runDelayEnv, "300ms")
	_, _, s := lostTab(t)
	s.send("\r")
	testutil.WaitFor(t, 5*time.Second, func() bool {
		ps, _ := exec.Command("/bin/ps", "-ww", "-o", "command=", "-p", strconv.Itoa(s.sess.Pid())).Output()
		return strings.Contains(string(ps), " --reconnect ")
	}, "never restarted")
	s.send("\x03")
	s.send("\x1c") // Ctrl-\
	s.expectCount("ready", 2)
	s.stillRunning()
}

func TestRun_CtrlCAfterReconnect(t *testing.T) {
	isolate(t)
	srv := testutil.StartSSHD(t, testutil.SSHDOptions{Password: "s3cret", Greeting: "ready\r\n"})
	dir := testutil.ScratchSSH(t, srv.Alias("box"))
	if err := os.WriteFile(filepath.Join(dir, "known_hosts"), []byte(srv.KnownHostsLine(srv.HostKey)), 0o600); err != nil {
		t.Fatal(err)
	}
	s := start(t, Target{Host: "box"})
	s.expectCount("password:", 1)
	s.send("s3cret\r")
	s.expect("ready")
	s.send("drop\r")
	s.expect(wantLost)
	s.send("\r")
	s.expectCount("password:", 2)
	s.send("\x03")
	s.expect(wantRetry)
	s.stillRunning()
	s.send("\r")
	s.expectCount("password:", 3)
	s.send("s3cret\r")
	s.expectCount("ready", 2)
	s.send("\x03")
	testutil.WaitFor(t, 5*time.Second, func() bool { return strings.Contains(srv.Typed(), "\x03") }, "Ctrl-C never reached the server")
	s.stillRunning()
}

// A press that lost against a typed Return sends its signal while the process
// replaces itself; that must end nothing and type nothing (T-29-53).
func TestRun_WakeWhileRestarting(t *testing.T) {
	isolate(t)
	srv, _, s := lostTab(t)
	typed := srv.Typed()
	s.send("\r")
	for end := time.Now().Add(15 * time.Second); strings.Count(s.output(), "ready") < 2; time.Sleep(2 * time.Millisecond) {
		select {
		case <-s.done:
			t.Fatalf("the signal ended the tab; output %q", s.output())
		default:
		}
		if time.Now().After(end) {
			t.Fatalf("no second shell: %q", s.output())
		}
		_ = syscall.Kill(s.sess.Pid(), syscall.SIGUSR1)
	}
	for range 100 {
		_ = syscall.Kill(s.sess.Pid(), syscall.SIGUSR1)
		time.Sleep(2 * time.Millisecond)
	}
	s.stillRunning()
	if got := srv.Typed(); got != typed || srv.Shells() != 2 {
		t.Errorf("the server got %q over %d shells, want %q over 2", got, srv.Shells(), typed)
	}
}

// A Return from a viewer that has not yet heard of another one's press is not
// typed into the new shell.
func TestRun_ReturnRightAfterAPress(t *testing.T) {
	isolate(t)
	srv, _, s := lostTab(t)
	typed := srv.Typed()
	s.send("\r")
	s.expectCount("Connecting to box…", 2)
	time.Sleep(50 * time.Millisecond)
	s.send("\r")
	s.expectCount("ready", 2)
	s.send("after\r")
	testutil.WaitFor(t, 5*time.Second, func() bool { return strings.Contains(srv.Typed(), "after") }, "typing never reached the server")
	if got, want := srv.Typed(), typed+"after"; !strings.HasPrefix(got, want) {
		t.Errorf("the server got %q, want %q", got, want)
	}
}
