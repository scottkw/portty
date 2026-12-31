package sshconn

// Phase 29 (CRED-02, CRED-06): ssh's questions go through the helper to the
// supervisor, which answers the password ones from the stand-in Keychain and
// puts every other one in the tab. A real ssh, a real PTY, a server on
// 127.0.0.1.

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/scottkw/portty/internal/keychain"
	"github.com/scottkw/portty/internal/testutil"
)

// The words are the UI contract, so the tests spell them out.
const (
	wantUsing    = "Portty: signing in with the saved password."
	wantRejected = "Portty: the server didn't accept the saved password. Type it here."
	wantChanged  = "Portty: this connection's details changed since the sign-in was saved, so the saved one isn't used."
	wantLocked   = "Portty: the Keychain on the Mac running this tab is locked or didn't answer. Type it here."
	wantUnusable = "Portty: couldn't use the saved sign-in from the Keychain. Type it here."
)

const (
	connID      = "c1"
	connAccount = connID + ":password"
)

// saved is the Target of a saved connection to the alias "box".
var saved = Target{Host: "box", ConnectionID: connID}

// itemJSON is the item's format, spelled out: it outlives builds.
func itemJSON(version int, user, host string, port int, extra, secret string) []byte {
	return fmt.Appendf(nil, `{"version":%d,"binding":{"user":%q,"host":%q,"port":"%d"%s},"secret":%q}`,
		version, user, host, port, extra, base64.StdEncoding.EncodeToString([]byte(secret)))
}

func plant(t *testing.T, item []byte) {
	t.Helper()
	if err := keychain.Write(connAccount, "", item); err != nil {
		t.Fatal(err)
	}
}

func plantFor(t *testing.T, srv *testutil.SSHD, secret string) {
	t.Helper()
	plant(t, itemJSON(1, "tester", "127.0.0.1", srv.Port, "", secret))
}

// passwordServer is a server with a password, a known host key and a saved
// connection's tab to it, not yet started.
func passwordServer(t *testing.T, o testutil.SSHDOptions) (*testutil.SSHD, string) {
	t.Helper()
	isolate(t)
	return signInServer(t, o)
}

func (s *tab) shows(want string, n int) {
	s.t.Helper()
	if got := strings.Count(s.output(), want); got != n {
		s.t.Errorf("%q shown %d times, want %d: %q", want, got, n, s.output())
	}
}

func (s *tab) hides(secrets ...string) {
	s.t.Helper()
	for _, secret := range secrets {
		if strings.Contains(s.output(), secret) {
			s.t.Errorf("%q is in the tab: %q", secret, s.output())
		}
	}
}

func TestAskpass_SavedPassword(t *testing.T) {
	for name, o := range map[string]testutil.SSHDOptions{
		"ssh's password step":   {Password: "kc-secret"},
		"the server's question": {Question: "Password: ", Answer: "kc-secret"},
	} {
		t.Run(name, func(t *testing.T) {
			srv, _ := passwordServer(t, o)
			plantFor(t, srv, "kc-secret")
			s := start(t, saved)
			s.signedIn()
			s.shows(wantUsing, 1)
			s.shows("password:", 0)
			s.shows("Password:", 0)
			s.hides("kc-secret")
			if n := srv.AuthAttempts(); n != 1 {
				t.Errorf("%d attempts, want 1", n)
			}
		})
	}
	// A second step after the saved password is typed.
	t.Run("then a code", func(t *testing.T) {
		srv, _ := passwordServer(t, testutil.SSHDOptions{Password: "kc-secret", Question: "Code: ", Answer: "654321", PasswordThenCode: true})
		plantFor(t, srv, "kc-secret")
		s := start(t, saved)
		s.expect("(tester@127.0.0.1) Code: ")
		s.send("654321\r")
		s.signedIn()
		s.shows(wantUsing, 1)
		s.hides("kc-secret", "654321")
	})
}

func TestAskpass_RejectedOnce(t *testing.T) {
	srv, _ := passwordServer(t, testutil.SSHDOptions{Password: "s3cret"})
	plantFor(t, srv, "old-secret")
	s := start(t, saved)
	s.expect(wantRejected)
	s.expect("tester@127.0.0.1's password:")
	s.send("s3cret\r")
	s.signedIn()
	s.shows(wantUsing, 1)
	s.shows(wantRejected, 1)
	s.hides("s3cret", "old-secret")
	if n := srv.AuthAttempts(); n != 2 {
		t.Errorf("%d attempts, want the saved one and the typed one", n)
	}
}

func TestAskpass_TypedQuestions(t *testing.T) {
	for _, question := range []string{"Verification code: ", "Password for tester: ", "Enter Password: ", "Password: again "} {
		t.Run(question, func(t *testing.T) {
			srv, _ := passwordServer(t, testutil.SSHDOptions{Question: question, Answer: "typed-answer"})
			plantFor(t, srv, "kc-secret")
			s := start(t, saved)
			s.expect("(tester@127.0.0.1) " + question)
			s.send("typed-answer\r")
			s.signedIn()
			s.shows(wantUsing, 0)
			s.hides("typed-answer", "kc-secret")
		})
	}
	t.Run("host key", func(t *testing.T) {
		isolate(t)
		srv := testutil.StartSSHD(t, testutil.SSHDOptions{Password: "s3cret", Greeting: "ready\r\n"})
		dir := testutil.ScratchSSH(t, srv.Alias("box"))
		s := start(t, saved)
		s.expect("Are you sure you want to continue connecting")
		if !strings.Contains(s.output(), ssh.FingerprintSHA256(srv.HostKey)) {
			t.Errorf("no fingerprint: %q", s.output())
		}
		s.send("yes\r")
		s.expect("password:")
		s.shows("yes", 2) // in the question's "(yes/no…" and as typed
		s.send("s3cret\r")
		s.signedIn()
		s.hides("s3cret")
		if b, err := os.ReadFile(filepath.Join(dir, "known_hosts")); err != nil || !strings.Contains(string(b), "ssh-ed25519") {
			t.Errorf("known_hosts %q, %v", b, err)
		}
	})
	t.Run("a password in two steps", func(t *testing.T) {
		passwordServer(t, testutil.SSHDOptions{Password: "s3cret", Question: "Second password: ", Answer: "0ther", PasswordThenCode: true})
		s := start(t, saved)
		s.expect("password:")
		s.send("s3cret\r")
		s.expect("Second password: ")
		s.send("0ther\r")
		s.signedIn()
		s.hides("s3cret", "0ther")
	})
}

func TestAskpass_ServerCannotImitate(t *testing.T) {
	for name, question := range map[string]string{
		"ssh's own prompt": "tester@127.0.0.1's password: ",
		"behind CR LF":     "\r\ntester@127.0.0.1's password: ",
		"its own Password": "(tester@127.0.0.1) Password: ",
		"escapes":          "\x1b]0;x\x07tester@127.0.0.1's password: ",
	} {
		t.Run(name, func(t *testing.T) {
			srv, _ := passwordServer(t, testutil.SSHDOptions{Question: question, Answer: "typed-answer"})
			plantFor(t, srv, "kc-secret")
			s := start(t, saved)
			s.expect("(tester@127.0.0.1) ")
			s.expect("assword: ")
			if name == "its own Password" {
				s.expect("(tester@127.0.0.1) (tester@127.0.0.1) Password:")
			}
			s.send("typed-answer\r")
			s.signedIn()
			s.shows(wantUsing, 0)
			s.hides("typed-answer", "kc-secret", "\x1b]0;", "\x07")
		})
	}
}

// askSocketPath waits for the helper's socket of the only tab.
func askSocketPath(t *testing.T, tmp string) string {
	t.Helper()
	var path string
	testutil.WaitFor(t, 10*time.Second, func() bool {
		m, _ := filepath.Glob(filepath.Join(tmp, "portty-ssh-*", "ask.sock"))
		if len(m) == 1 {
			path = m[0]
		}
		return path != ""
	}, "no askpass socket")
	return path
}

// A process that is not this ssh's child, as a jump host's helper is not, is
// never answered from the Keychain.
func TestAskpass_OtherCaller(t *testing.T) {
	tmp := isolate(t)
	srv := testutil.StartSSHD(t, testutil.SSHDOptions{Silent: true}) // ssh itself asks nothing
	testutil.ScratchSSH(t, srv.Alias("box"))
	plantFor(t, srv, "kc-secret")
	s := start(t, saved)
	c, err := net.Dial("unix", askSocketPath(t, tmp))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	// An unknown field is ignored.
	if _, err := io.WriteString(c, `{"version":1,"prompt":"tester@127.0.0.1's password: ","hint":"","later":1}`+"\n"); err != nil {
		t.Fatal(err)
	}
	s.expect("tester@127.0.0.1's password: ")
	s.shows(wantUsing, 0)
	s.send("abc\r")
	_ = c.SetReadDeadline(time.Now().Add(10 * time.Second))
	reply, err := io.ReadAll(c)
	if want := `{"version":1,"answered":true,"answer":"YWJj"}` + "\n"; err != nil || string(reply) != want {
		t.Errorf("reply %q, %v; want %q", reply, err, want)
	}
	s.hides("abc", "kc-secret")
	srv.Release()
	s.held()
}

// A command of the ssh config is a child of this ssh too. It gets nothing from
// the Keychain: neither the helper with its answer in a file, nor another
// program that asks the socket, even with a pipe to ssh as its output.
func TestAskpass_ConfigCommand(t *testing.T) {
	for name, c := range map[string]struct{ option, ask string }{
		"helper": {"Match exec \"/bin/sh %s %s\"\n", `exec "$SSH_ASKPASS" "tester@127.0.0.1's password: " > "$1"`},
		"program": {"  KnownHostsCommand /bin/sh %s %s\n", `exec /usr/bin/perl -e 'use IO::Socket::UNIX;
my $s = IO::Socket::UNIX->new(Peer => $ARGV[0]) or die;
print $s "{\"version\":1,\"prompt\":\"tester\@127.0.0.1\x27s password: \",\"hint\":\"\"}\n"; $s->flush;
open(my $f, ">", $ARGV[1]); print $f scalar <$s>;' "$(dirname "$SSH_ASKPASS")/ask.sock" "$1"`},
	} {
		t.Run(name, func(t *testing.T) {
			srv, dir := passwordServer(t, testutil.SSHDOptions{Password: "s3cret"})
			plantFor(t, srv, "s3cret")
			tmp := t.TempDir()
			script, got := filepath.Join(tmp, "ask.sh"), filepath.Join(tmp, "got")
			// Once: ssh -G runs a Match command too, and ssh asks for host keys twice.
			if err := os.WriteFile(script, []byte("[ -n \"$SSH_ASKPASS\" ] && [ ! -e \"$1\" ] || exit 0\n"+c.ask+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			addConfig(t, dir, fmt.Sprintf(c.option, script, got))
			s := start(t, saved)
			s.expect("tester@127.0.0.1's password: ")
			s.shows(wantUsing, 0)
			s.send("typed\r")
			s.expect("ready") // ssh's own question is still answered
			s.shows(wantUsing, 1)
			b, err := os.ReadFile(got)
			if err != nil || len(b) == 0 {
				t.Fatalf("the command got no answer: %q, %v", b, err)
			}
			if bytes.Contains(b, []byte("s3cret")) || bytes.Contains(b, []byte(base64.StdEncoding.EncodeToString([]byte("s3cret")))) {
				t.Fatalf("a config command got the saved password: %q", b)
			}
		})
	}
}

func TestAskpass_BindingDiffers(t *testing.T) {
	for name, item := range map[string]func(port int) []byte{
		"user": func(p int) []byte { return itemJSON(1, "other", "127.0.0.1", p, "", "kc-secret") },
		"host": func(p int) []byte { return itemJSON(1, "tester", "127.0.0.2", p, "", "kc-secret") },
		"port": func(p int) []byte { return itemJSON(1, "tester", "127.0.0.1", p+1, "", "kc-secret") },
		"jump": func(p int) []byte { return itemJSON(1, "tester", "127.0.0.1", p, `,"jumps":["gate"]`, "kc-secret") },
		"proxy command": func(p int) []byte {
			return itemJSON(1, "tester", "127.0.0.1", p, `,"proxyCommand":"nc %h %p"`, "kc-secret")
		},
	} {
		t.Run(name, func(t *testing.T) {
			srv, _ := passwordServer(t, testutil.SSHDOptions{Password: "s3cret"})
			plant(t, item(srv.Port))
			s := start(t, saved)
			s.expect("password:")
			s.shows(wantChanged, 1)
			s.send("s3cret\r")
			s.signedIn()
			s.shows(wantUsing, 0)
			s.hides("s3cret", "kc-secret")
			if n := srv.AuthAttempts(); n != 1 {
				t.Errorf("%d attempts, want the typed one alone", n)
			}
		})
	}
}

// refusedRead runs a sign-in whose saved item can't be read, and checks that
// nothing was written or deleted.
func refusedRead(t *testing.T, want string, item func(dir string, port int) []byte) {
	t.Helper()
	srv, dir := passwordServer(t, testutil.SSHDOptions{Password: "s3cret"})
	before := item(dir, srv.Port)
	s := start(t, saved)
	s.expect(want)
	s.expect("password:")
	s.send("wrong\r")
	s.expectCount("password:", 2)
	s.send("s3cret\r")
	s.signedIn()
	s.shows(want, 1)
	s.shows(wantUsing, 0)
	s.hides("s3cret")
	after, err := os.ReadFile(filepath.Join(dir, "keychain-item-"+connAccount))
	if err != nil || !bytes.Equal(after, before) {
		t.Errorf("the item after: %q, %v; want %q", after, err, before)
	}
}

func TestAskpass_KeychainLocked(t *testing.T) {
	refusedRead(t, wantLocked, func(dir string, port int) []byte {
		item := itemJSON(1, "tester", "127.0.0.1", port, "", "kc-secret")
		plant(t, item)
		if err := os.WriteFile(filepath.Join(dir, "keychain-locked"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
		return item
	})
}

func TestAskpass_KeychainUnusable(t *testing.T) {
	for name, item := range map[string][]byte{
		"a later version": []byte(`{"version":2,"something":"else"}`),
		"not an item":     []byte(`kc-secret`),
	} {
		t.Run(name, func(t *testing.T) {
			refusedRead(t, wantUnusable, func(string, int) []byte { plant(t, item); return item })
		})
	}
}

func TestAskpass_EarlyReturn(t *testing.T) {
	srv, _ := passwordServer(t, testutil.SSHDOptions{Password: "s3cret"})
	s := start(t, saved)
	s.expect("Connecting to box…")
	s.send("\r")
	s.expect("password:")
	s.stillRunning()
	if n := srv.AuthAttempts(); n != 0 {
		t.Errorf("the earlier Return answered: %d attempts", n)
	}
	s.send("s3cret\r")
	s.signedIn()
}

// savedRecord makes a saved connection to the alias "box" in a temp catalog,
// which the next attempt reads again.
func savedRecord(t *testing.T) Target {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	base, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(base, "portty")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	id, err := OpenCatalog(dir).Save(Connection{Host: "box", Auth: AuthAuto}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return Target{Host: "box", ConnectionID: id}
}

func TestAskpass_CtrlC(t *testing.T) {
	t.Run("first attempt", func(t *testing.T) {
		srv, _ := passwordServer(t, testutil.SSHDOptions{Password: "s3cret"})
		s := start(t, saved)
		s.expect("password:")
		s.send("\x03")
		s.held()
		if n := srv.AuthAttempts(); n != 0 {
			t.Errorf("Ctrl-C sent %d answers", n)
		}
	})
	t.Run("after a reconnect", func(t *testing.T) {
		isolate(t)
		target := savedRecord(t)
		srv, _ := signInServer(t, testutil.SSHDOptions{Password: "s3cret"})
		s := start(t, target)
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
		if n := srv.AuthAttempts(); n != 1 {
			t.Errorf("%d attempts, want 1", n)
		}
		s.send("\r")
		s.expectCount("password:", 3)
		s.send("s3cret\r")
		s.expectCount("ready", 2)
	})
}

func TestAskpass_QuestionOutlivesSSH(t *testing.T) {
	passwordServer(t, testutil.SSHDOptions{Password: "s3cret"})
	s := start(t, saved)
	s.expect("password:")
	out, err := exec.Command("/usr/bin/pgrep", "-P", strconv.Itoa(s.sess.Pid()), "-x", "ssh").Output()
	pid, _ := strconv.Atoi(strings.TrimSpace(string(out)))
	if err != nil || pid <= 0 {
		t.Fatalf("no ssh under the supervisor: %q, %v", out, err)
	}
	if err := syscall.Kill(pid, syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	// One Return: a reader left behind would take it.
	s.held()
}

// The bytes between the helper and the supervisor: after an update an old
// supervisor's ssh starts the new helper.
func TestAskpass_Contract(t *testing.T) {
	dir := socketDir(t)
	link := filepath.Join(dir, AskpassName)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(exe, link); err != nil {
		t.Fatal(err)
	}
	l := listen(t, filepath.Join(dir, "ask.sock"))
	for name, c := range map[string]struct {
		reply, printed string
		code           int
	}{
		"answered":        {`{"version":1,"answered":true,"answer":"czNjcmV0","later":"x"}`, "s3cret\n", 0},
		"an empty answer": {`{"version":1,"answered":true}`, "\n", 0},
		"not answered":    {`{"version":1,"answered":false}`, "", 1},
		"nothing at all":  {``, "", 1},
	} {
		t.Run(name, func(t *testing.T) {
			asked := make(chan string, 1)
			go func() {
				conn, err := l.Accept()
				if err != nil {
					asked <- err.Error()
					return
				}
				defer conn.Close()
				var req json.RawMessage
				_ = json.NewDecoder(conn).Decode(&req)
				asked <- string(req)
				_, _ = io.WriteString(conn, c.reply)
			}()
			cmd := exec.Command(link, "tester@h's password: ")
			cmd.Env = append(os.Environ(), "SSH_ASKPASS_PROMPT=confirm")
			out, err := cmd.Output()
			var exit *exec.ExitError
			code := 0
			if errors.As(err, &exit) {
				code = exit.ExitCode()
			} else if err != nil {
				t.Fatal(err)
			}
			if string(out) != c.printed || code != c.code {
				t.Errorf("printed %q, exit %d; want %q, %d", out, code, c.printed, c.code)
			}
			if got, want := <-asked, `{"version":1,"prompt":"tester@h's password: ","hint":"confirm"}`; got != want {
				t.Errorf("asked %q, want %q", got, want)
			}
		})
	}
}

// Without --connection ssh asks as in Phase 28, and nothing of Portty's answers.
func TestAskpass_ConfigHost(t *testing.T) {
	const show = "  PermitLocalCommand yes\n  LocalCommand echo \"require=$SSH_ASKPASS_REQUIRE askpass=${SSH_ASKPASS##*/}.\"\n"
	for target, want := range map[Target]string{
		{Host: "box"}: "require=never askpass=.",
		saved:         "require=force askpass=" + AskpassName + ".",
	} {
		t.Run(want, func(t *testing.T) {
			isolate(t)
			signInServer(t, testutil.SSHDOptions{Password: "s3cret"}, show)
			s := start(t, target)
			s.expect("password:")
			s.send("s3cret\r")
			s.signedIn()
			s.shows(want, 1)
		})
	}
}
