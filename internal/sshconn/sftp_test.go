package sshconn

// Phase 30 (SSHT-05, SFTP-12, SFTP-13): SFTP over a real /usr/bin/ssh and a
// server on 127.0.0.1. The questions go to a stand-in for the app's dialogs.

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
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

	"github.com/scottkw/portty/internal/testutil"
)

// dialogs answers like a user: reply says what, false refuses.
type dialogs struct {
	reply func(q Question) (string, bool)

	mu    sync.Mutex
	asked []Question
	said  []string
}

func (d *dialogs) Ask(_ context.Context, q Question) ([]byte, bool) {
	d.mu.Lock()
	d.asked = append(d.asked, q)
	d.mu.Unlock()
	answer, ok := d.reply(q)
	return []byte(answer), ok
}

func (d *dialogs) Say(line string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.said = append(d.said, line)
}

func (d *dialogs) questions() []Question {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.asked)
}

// answers gives one answer to each question in turn, and refuses the next.
func answers(all ...string) *dialogs {
	return &dialogs{reply: func(Question) (string, bool) {
		if len(all) == 0 {
			return "", false
		}
		answer := all[0]
		all = all[1:]
		return answer, true
	}}
}

// sftpServer is signInServer with SFTP on it.
func sftpServer(t *testing.T, o testutil.SSHDOptions, extra ...string) (*testutil.SSHD, string) {
	t.Helper()
	if o.SFTP == nil {
		o.SFTP = testutil.SFTPServer(t.TempDir())
	}
	return signInServer(t, o, extra...)
}

func startSFTP(t *testing.T, target Target, ui Asker) *SFTP {
	t.Helper()
	s, err := StartSFTP(t.Context(), target, ui)
	if err != nil {
		t.Fatalf("StartSFTP: %+v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// hello exchanges the two packets every SFTP connection starts with.
func hello(s *SFTP) error {
	if _, err := s.Write([]byte{0, 0, 0, 5, 1, 0, 0, 0, 3}); err != nil {
		return err
	}
	var head [9]byte
	if _, err := io.ReadFull(s, head[:]); err != nil {
		return err
	}
	if head[4] != 2 {
		return fmt.Errorf("no version packet: %q", head)
	}
	return nil
}

func mustHello(t *testing.T, s *SFTP) {
	t.Helper()
	if err := hello(s); err != nil {
		t.Fatalf("%v; %+v", err, s.Err())
	}
}

// gone closes s and checks that nothing of it is left.
func gone(t *testing.T, s *SFTP, tmp string) {
	t.Helper()
	began := time.Now()
	_ = s.Close()
	if took := time.Since(began); took > 2*time.Second {
		t.Errorf("Close took %v", took)
	}
	if err := syscall.Kill(-s.cmd.Process.Pid, 0); err == nil {
		t.Error("a process of the connection is left")
	}
	if left := wrappers(tmp); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
}

func TestSFTP_Starts(t *testing.T) {
	t.Run("agent key", func(t *testing.T) {
		tmp := isolate(t)
		dir, sock, pub := startAgent(t)
		t.Setenv("SSH_AUTH_SOCK", sock)
		agentServer(t, testutil.SSHDOptions{SFTP: testutil.SFTPServer(t.TempDir())}, pub, dir)
		ui := answers()
		s := startSFTP(t, Target{Host: "box"}, ui)
		mustHello(t, s)
		if s.User() != "tester" { // the config's
			t.Errorf("user %q", s.User())
		}
		if len(ui.questions()) != 0 {
			t.Errorf("asked %+v", ui.questions())
		}
		if _, err := net.Dial("unix", askSocketFor(tmp)); err == nil {
			t.Error("the socket for questions is open after the sign-in")
		}
		gone(t, s, tmp)
	})
	t.Run("key file", func(t *testing.T) {
		tmp := isolate(t)
		path, pub := keyFile(t, "")
		srv, _ := sftpServer(t, testutil.SSHDOptions{AuthorizedKeys: []ssh.PublicKey{pub}})
		s := startSFTP(t, Target{Host: "box", User: "someone", KeyFile: path}, answers())
		mustHello(t, s)
		if s.User() != "someone" || srv.User() != "someone" {
			t.Errorf("user %q, the server saw %q", s.User(), srv.User())
		}
		gone(t, s, tmp)
	})
}

func askSocketFor(tmp string) string {
	m, _ := filepath.Glob(filepath.Join(tmp, "portty-ssh-*"))
	if len(m) != 1 {
		return ""
	}
	return filepath.Join(m[0], askSocket)
}

func TestSFTP_Questions(t *testing.T) {
	ask := func(t *testing.T, target Target, ui *dialogs, want ...Question) *SFTP {
		t.Helper()
		s := startSFTP(t, target, ui)
		mustHello(t, s)
		if got := ui.questions(); !slices.Equal(got, want) {
			t.Errorf("asked %+v\nwant  %+v", got, want)
		}
		return s
	}
	const password = "tester@127.0.0.1's password: "
	t.Run("password", func(t *testing.T) {
		for _, target := range []Target{{Host: "box"}, {Host: "box", ConnectionID: connID}} {
			sftpServer(t, testutil.SSHDOptions{Password: "s3cret"})
			ask(t, target, answers("s3cret"), Question{Kind: AskPassword, Text: password})
		}
	})
	t.Run("refused password", func(t *testing.T) {
		const again = "The server didn't accept that password. Type it again."
		sftpServer(t, testutil.SSHDOptions{Password: "s3cret"})
		ask(t, Target{Host: "box"}, answers("wrong", "", "s3cret"),
			Question{Kind: AskPassword, Text: password},
			Question{Kind: AskPassword, Text: password, Line: again},
			Question{Kind: AskPassword, Text: password, Line: again})
	})
	t.Run("the server's own password question", func(t *testing.T) {
		sftpServer(t, testutil.SSHDOptions{Question: "Password: ", Answer: "s3cret"})
		ask(t, Target{Host: "box"}, answers("s3cret"), Question{Kind: AskPassword, Text: "(tester@127.0.0.1) Password: "})
	})
	t.Run("code", func(t *testing.T) {
		sftpServer(t, testutil.SSHDOptions{Password: "s3cret", Question: "One line\nCode\x1b[2J: ", Answer: "654321", PasswordThenCode: true})
		s := startSFTP(t, Target{Host: "box"}, answers("s3cret", "654321"))
		mustHello(t, s)
		got := s.ask.ui.(*dialogs).questions()
		if len(got) != 2 || got[1].Kind != AskAnswer || got[1].Line != "" || got[1].Other ||
			!strings.Contains(got[1].Text, "One line") || strings.Contains(got[1].Text, "\x1b") {
			t.Errorf("asked %+v", got)
		}
	})
	t.Run("passphrase", func(t *testing.T) {
		path, pub := keyFile(t, "open sesame")
		sftpServer(t, testutil.SSHDOptions{AuthorizedKeys: []ssh.PublicKey{pub}})
		text := "Enter passphrase for key '" + path + "': "
		ask(t, Target{Host: "box", KeyFile: path}, answers("wrong", "open sesame"),
			Question{Kind: AskPassphrase, Text: text, Key: path},
			Question{Kind: AskPassphrase, Text: text, Key: path, Line: "That passphrase doesn't open this key. Type it again."})
	})
	t.Run("first connect", func(t *testing.T) {
		for _, answer := range []string{"yes", "no"} {
			srv, dir := sftpServer(t, testutil.SSHDOptions{Password: "s3cret"})
			known := filepath.Join(dir, "known_hosts")
			if err := os.WriteFile(known, nil, 0o600); err != nil {
				t.Fatal(err)
			}
			ui := answers(answer, "s3cret")
			s := startSFTP(t, Target{Host: "box"}, ui)
			err := hello(s)
			q := ui.questions()[0]
			if q.Kind != AskHostKey || q.Other || !strings.Contains(q.Text, ssh.FingerprintSHA256(srv.HostKey)) || !strings.Contains(q.Text, "\n") {
				t.Errorf("asked %+v", q)
			}
			b, _ := os.ReadFile(known)
			if answer == "yes" {
				if err != nil || !strings.Contains(string(b), "ssh-ed25519") {
					t.Errorf("after yes: %v, known_hosts %q", err, b)
				}
			} else if err == nil || len(b) != 0 || srv.AuthAttempts() != 0 {
				t.Errorf("after no: %v, known_hosts %q, %d sign-ins", err, b, srv.AuthAttempts())
			}
		}
	})
}

func TestQuestionKind(t *testing.T) {
	for _, c := range []struct {
		prompt, hint string
		own          bool
		kind         string
	}{
		{"The authenticity of host 'gate (192.0.2.1)' can't be established.", "", false, AskHostKey},
		{"Please type 'yes', 'no' or the fingerprint: ", "", true, AskHostKey},
		{"Accept updated hostkeys? (yes/no): ", "", true, AskConfirm},
		{"Allow use of key?", "confirm", true, AskConfirm},
		{"a@gate's password: ", "", false, AskAnswer},
		{"Enter passphrase for key '/k': ", "", false, AskAnswer},
		{"(a@b) The authenticity of host ", "", true, AskAnswer},
		{"(a@b) a@b's password: ", "", true, AskAnswer},
		{"Enter PIN for ECDSA-SK key /k: ", "", true, AskAnswer},
	} {
		if kind, _ := questionKind(askRequest{Prompt: c.prompt, Hint: c.hint}, c.own); kind != c.kind {
			t.Errorf("%q, own %v: %s, want %s", c.prompt, c.own, kind, c.kind)
		}
	}
}

func TestSFTP_CancelWhileAsked(t *testing.T) {
	t.Run("refused", func(t *testing.T) {
		tmp := isolate(t)
		srv, _ := sftpServer(t, testutil.SSHDOptions{Password: "s3cret"})
		s := startSFTP(t, Target{Host: "box"}, answers())
		if err := hello(s); err == nil {
			t.Fatal("signed in without an answer")
		}
		if e := s.Err(); e.Kind != SFTPCancelled {
			t.Errorf("ended as %+v", e)
		}
		testutil.WaitFor(t, 5*time.Second, func() bool { return srv.Closed() == 1 }, "the server still has the connection")
		if n := srv.AuthAttempts(); n != 0 {
			t.Errorf("%d sign-ins", n)
		}
		gone(t, s, tmp)
	})
	t.Run("ssh ends first", func(t *testing.T) {
		srv, _ := sftpServer(t, testutil.SSHDOptions{Password: "s3cret"})
		asked, over := make(chan struct{}), make(chan error, 1)
		s := startSFTP(t, Target{Host: "box"}, askerFunc(func(ctx context.Context, _ Question) ([]byte, bool) {
			close(asked)
			<-ctx.Done()
			over <- ctx.Err()
			return nil, false
		}))
		<-asked
		if err := syscall.Kill(s.cmd.Process.Pid, syscall.SIGKILL); err != nil {
			t.Fatal(err)
		}
		select {
		case <-over:
		case <-time.After(5 * time.Second):
			t.Fatal("the question is still open")
		}
		if e := s.Err(); e.Kind != SFTPFailed {
			t.Errorf("ended as %+v", e)
		}
		if n := srv.AuthAttempts(); n != 0 {
			t.Errorf("%d sign-ins", n)
		}
	})
	t.Run("the attempt is given up", func(t *testing.T) {
		tmp := isolate(t)
		sftpServer(t, testutil.SSHDOptions{Silent: true})
		ctx, cancel := context.WithCancel(t.Context())
		s, err := StartSFTP(ctx, Target{Host: "box"}, answers())
		if err != nil {
			t.Fatal(err)
		}
		cancel()
		if e := s.Err(); e.Kind != SFTPCancelled {
			t.Errorf("ended as %+v", e)
		}
		gone(t, s, tmp)
		if _, err := StartSFTP(ctx, Target{Host: "box"}, answers()); !errors.Is(err, SFTPError{Kind: SFTPCancelled}) {
			t.Errorf("started after it was given up: %v", err)
		}
	})
}

type askerFunc func(context.Context, Question) ([]byte, bool)

func (f askerFunc) Ask(ctx context.Context, q Question) ([]byte, bool) { return f(ctx, q) }
func (askerFunc) Say(string)                                           {}

func TestSFTP_ChangedHostKey(t *testing.T) {
	for name, extra := range map[string]string{
		"checking off":   "  StrictHostKeyChecking no\n",
		"no known hosts": "  UserKnownHostsFile /dev/null\n  StrictHostKeyChecking no\n",
		"a quiet config": "  LogLevel QUIET\n",
		"a plain config": "",
	} {
		t.Run(name, func(t *testing.T) {
			srv, dir := sftpServer(t, testutil.SSHDOptions{Password: "s3cret"}, extra)
			known := filepath.Join(dir, "known_hosts")
			before := srv.KnownHostsLine(testutil.NewSSHSigner(t).PublicKey())
			if err := os.WriteFile(known, []byte(before), 0o600); err != nil {
				t.Fatal(err)
			}
			ui := answers("yes", "s3cret")
			s := startSFTP(t, Target{Host: "box"}, ui)
			if err := hello(s); err == nil {
				t.Fatal("connected")
			}
			if e := s.Err(); e.Kind != SFTPHostKey || !strings.Contains(e.Said, "known_hosts:1") {
				t.Errorf("ended as %+v", e)
			}
			if n := srv.AuthAttempts(); n != 0 || len(ui.questions()) != 0 {
				t.Errorf("%d sign-ins, asked %+v", n, ui.questions())
			}
			if b, _ := os.ReadFile(known); string(b) != before {
				t.Errorf("known_hosts was written: %q", b)
			}
		})
	}
}

func TestSFTP_NoSubsystem(t *testing.T) {
	for name, c := range map[string]struct {
		sftp func(io.ReadWriteCloser)
		give string // the password
		kind string
		said string
	}{
		"refused":      {nil, "s3cret", SFTPNoSFTP, "subsystem request failed"},
		"ends at once": {func(io.ReadWriteCloser) {}, "s3cret", SFTPNoSFTP, ""},
		"prints text": {func(c io.ReadWriteCloser) {
			_, _ = io.WriteString(c, "Welcome to box\n")
			_, _ = io.Copy(io.Discard, c)
		}, "s3cret", SFTPNoSFTP, ""},
		"wrong password": {nil, "wrong", SFTPFailed, "Permission denied"},
	} {
		t.Run(name, func(t *testing.T) {
			signInServer(t, testutil.SSHDOptions{Password: "s3cret", SFTP: c.sftp})
			s := startSFTP(t, Target{Host: "box"}, answers(c.give, c.give, c.give))
			if err := hello(s); err == nil {
				t.Fatal("SFTP started")
			}
			_ = s.Close()
			if e := s.Err(); e.Kind != c.kind || !strings.Contains(e.Said, c.said) {
				t.Errorf("ended as %+v", e)
			}
		})
	}
}

func TestSFTP_ConfigCantReachIn(t *testing.T) {
	dir, sock, pub := startAgent(t)
	t.Setenv("SSH_AUTH_SOCK", sock)
	srv := agentServer(t, testutil.SSHDOptions{SFTP: testutil.SFTPServer(t.TempDir())}, pub, dir)
	local := closedPort(t)
	addConfig(t, dir, fmt.Sprintf("  ForwardAgent yes\n  ForwardX11 yes\n  RemoteForward 127.0.0.1:%d 127.0.0.1:%d\n  LocalForward 127.0.0.1:%d 127.0.0.1:%d\n"+
		"  RequestTTY force\n  RemoteCommand echo in\n  PermitLocalCommand yes\n  LocalCommand echo reached\n", local, local, local, local))
	s := startSFTP(t, Target{Host: "box"}, answers())
	mustHello(t, s) // the first bytes are the version packet
	if c, err := net.Dial("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(local))); err == nil {
		c.Close()
		t.Error("a local port is forwarded")
	}
	_ = s.Close()
	got := slices.DeleteFunc(srv.Requests(), func(r string) bool {
		return r == "env" || strings.HasSuffix(r, "@openssh.com") && !strings.Contains(r, "agent")
	})
	if !slices.Equal(got, []string{"subsystem"}) || srv.AgentRequests() != 0 {
		t.Errorf("the server was asked for %v", srv.Requests())
	}

	// The same config opens all of it to a terminal: the options are what stops it.
	control := exec.Command(sshPath, "-F", filepath.Join(dir, "config"), "-o", "UserKnownHostsFile="+filepath.Join(dir, "known_hosts"), "-o", "GlobalKnownHostsFile=/dev/null",
		"-o", "IdentityAgent="+sock, "-o", "IdentityFile=none", "-o", "BatchMode=yes", "--", "box")
	control.Env = []string{"PATH=/usr/bin:/bin", "SHELL=/bin/sh", "SSH_AUTH_SOCK=" + sock}
	_ = control.Start()
	defer func() { _ = control.Process.Kill(); _ = control.Wait() }()
	testutil.WaitFor(t, 10*time.Second, func() bool {
		r := srv.Requests()
		return slices.Contains(r, "tcpip-forward") && slices.Contains(r, "pty-req") && srv.AgentRequests() > 0
	}, "this config asks for nothing: the test proves nothing")
}

func TestSFTP_BadConfig(t *testing.T) {
	tmp := isolate(t)
	l, port := listener(t)
	testutil.ScratchSSH(t, "Host box\n  HostName 127.0.0.1\n  Port "+port+"\n  NoSuchOption yes\n")
	_, err := StartSFTP(t.Context(), Target{Host: "box"}, answers())
	var e SFTPError
	if !errors.As(err, &e) || e.Kind != SFTPFailed || !strings.Contains(strings.ToLower(e.Said), "bad configuration option: nosuchoption") {
		t.Errorf("got %+v", err)
	}
	noConnection(t, l)
	if left := wrappers(tmp); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
}

func TestSFTP_SavedKeyRefused(t *testing.T) {
	saved, savedPub := keyFile(t, "")
	_, other := keyFile(t, "")
	srv, _ := keyBox(t, testutil.SSHDOptions{}, []ssh.PublicKey{other})
	plantKey(t, srv.Port, "/old/id", savedPub, readFile(t, saved))
	s := startSFTP(t, keyRecordTarget(t), answers())
	if err := hello(s); err == nil {
		t.Fatal("signed in")
	}
	if e := s.Err(); e.Kind != SFTPSavedKey || !strings.Contains(e.Said, "Permission denied (publickey") {
		t.Errorf("ended as %+v", e)
	}
}

func keyRecordTarget(t *testing.T) Target {
	t.Helper()
	keyRecord(t, OfferKey, "")
	return Target{Host: "box", ConnectionID: connID}
}

// Only Portty's own helper below this tab's ssh gets a dialog.
func TestAskpass_AppDoor(t *testing.T) {
	const question = `{"version":1,"prompt":"tester@127.0.0.1's password: ","hint":""}`
	silent := func(t *testing.T, tmp, lines string) (*dialogs, string) {
		t.Helper()
		srv := testutil.StartSSHD(t, testutil.SSHDOptions{Silent: true}) // ssh itself asks nothing
		testutil.ScratchSSH(t, srv.Alias("box")+strings.ReplaceAll(lines, "PORT", strconv.Itoa(srv.Port)))
		plantFor(t, srv, "kc-secret")
		ui := answers("typed", "typed")
		startSFTP(t, saved, ui)
		return ui, askSocketPath(t, tmp)
	}
	none := func(t *testing.T, ui *dialogs) {
		t.Helper()
		if got := ui.questions(); len(got) != 0 {
			t.Errorf("a dialog for %+v", got)
		}
	}
	const askAsPerl = `use IO::Socket::UNIX;
my $s = IO::Socket::UNIX->new(Peer => $ARGV[0]) or die;
print $s $ARGV[1], "\n"; $s->flush; my $got = <$s>; print defined $got ? "got $got" : "closed";`

	t.Run("another program", func(t *testing.T) {
		ui, sock := silent(t, isolate(t), "")
		out, err := exec.Command("/usr/bin/perl", "-e", askAsPerl, sock, question).CombinedOutput()
		if err != nil || string(out) != "closed" {
			t.Errorf("%q, %v", out, err)
		}
		none(t, ui)
	})
	t.Run("another program below ssh", func(t *testing.T) {
		tmp := isolate(t)
		got := filepath.Join(t.TempDir(), "got")
		script := filepath.Join(t.TempDir(), "ask.sh")
		text := fmt.Sprintf("/usr/bin/perl -e '%s' \"$(dirname \"$SSH_ASKPASS\")/ask.sock\" \"$(cat %s.q)\" > %s.new; mv %s.new %s; exec sleep 30\n", askAsPerl, got, got, got, got)
		for name, b := range map[string]string{script: text, got + ".q": question} {
			if err := os.WriteFile(name, []byte(b), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		ui, _ := silent(t, tmp, "  ProxyCommand /bin/sh "+script+"\n")
		if b := waitFile(t, got); b != "closed" {
			t.Errorf("it got %q", b)
		}
		none(t, ui)
	})
	t.Run("Portty's file outside the tree", func(t *testing.T) {
		ui, sock := silent(t, isolate(t), "")
		out, err := exec.Command(filepath.Join(filepath.Dir(sock), AskpassName), "tester@127.0.0.1's password: ").CombinedOutput()
		if err == nil || len(out) != 0 {
			t.Errorf("%q, %v", out, err)
		}
		none(t, ui)
	})
	t.Run("the helper two steps below", func(t *testing.T) {
		tmp := isolate(t)
		got := filepath.Join(t.TempDir(), "got")
		script := filepath.Join(t.TempDir(), "ask.sh")
		text := fmt.Sprintf("a=$(\"$SSH_ASKPASS\" \"tester@127.0.0.1's password: \"); printf %%s \"$a\" > %s.new; mv %s.new %s; exec sleep 30\n", got, got, got)
		if err := os.WriteFile(script, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		ui, _ := silent(t, tmp, "  ProxyCommand /bin/sh -c '/bin/sh "+script+"; true'\n")
		if b := waitFile(t, got); b != "typed" {
			t.Errorf("it got %q, want what was typed", b)
		}
		want := []Question{{Kind: AskAnswer, Text: "tester@127.0.0.1's password: ", Other: true}}
		if q := ui.questions(); !slices.Equal(q, want) {
			t.Errorf("asked %+v, want %+v", q, want)
		}
		if len(ui.said) != 0 {
			t.Errorf("said %q", ui.said)
		}
	})
}

func waitFile(t *testing.T, path string) string {
	t.Helper()
	testutil.WaitFor(t, 10*time.Second, func() bool { _, err := os.Stat(path); return err == nil }, "no %s", path)
	return string(readFile(t, path))
}

func TestSFTP_NoSecretInProcess(t *testing.T) {
	sftpServer(t, testutil.SSHDOptions{Password: "typed-s3cret", Question: "Code: ", Answer: "c0de-typed", PasswordThenCode: true})
	var s *SFTP
	started := make(chan struct{})
	var seen []byte
	ui := &dialogs{reply: func(q Question) (string, bool) {
		if q.Kind == AskPassword {
			return "typed-s3cret", true
		}
		<-started // the password is used, and the helper of this question runs
		out, _ := exec.Command("/bin/ps", "eww", "-A", "-o", "pgid=,command=").Output()
		for line := range bytes.Lines(out) {
			if bytes.HasPrefix(bytes.TrimSpace(line), []byte(strconv.Itoa(s.cmd.Process.Pid)+" ")) {
				seen = append(seen, line...)
			}
		}
		return "c0de-typed", true
	}}
	s = startSFTP(t, Target{Host: "box"}, ui)
	close(started)
	mustHello(t, s)
	if !bytes.Contains(seen, []byte(AskpassName)) || !bytes.Contains(seen, []byte("SSH_ASKPASS_REQUIRE=force")) || !bytes.Contains(seen, []byte(sshPath)) {
		t.Fatalf("looked in the wrong place: %q", seen)
	}
	// macOS hides the environment of its own programs, so ssh's is read here.
	seen = append(seen, strings.Join(append(s.cmd.Env, s.cmd.Args...), "\n")...)
	for _, secret := range []string{"typed-s3cret", "c0de-typed"} {
		for _, form := range []string{secret, base64.StdEncoding.EncodeToString([]byte(secret))} {
			if bytes.Contains(seen, []byte(form)) {
				t.Errorf("%q is in a process", form)
			}
		}
	}
}
