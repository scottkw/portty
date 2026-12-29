package sshconn

// Phase 28 (CRED-01): every way to sign in, at ssh's own prompts, through
// /usr/bin/ssh against a server on 127.0.0.1. Keys are made here; the agent is
// an in-process one on a socket in the scratch folder.

import (
	"crypto/ed25519"
	"crypto/rand"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"

	"github.com/scottkw/portty/internal/testutil"
)

// signInServer starts a server with a known host key that the alias "box"
// reaches; extra config lines go into the alias's block.
func signInServer(t *testing.T, o testutil.SSHDOptions, extra ...string) (*testutil.SSHD, string) {
	t.Helper()
	o.Greeting = "ready\r\n"
	srv := testutil.StartSSHD(t, o)
	dir := testutil.ScratchSSH(t, srv.Alias("box")+strings.Join(extra, ""))
	if err := os.WriteFile(filepath.Join(dir, "known_hosts"), []byte(srv.KnownHostsLine(srv.HostKey)), 0o600); err != nil {
		t.Fatal(err)
	}
	return srv, dir
}

// count waits until the tab shows want n times.
func (s *tab) count(want string, n int) {
	s.t.Helper()
	testutil.WaitFor(s.t, 15*time.Second, func() bool { return strings.Count(s.output(), want) >= n }, "%q not shown %d times", want, n)
}

func (s *tab) signedIn() {
	s.t.Helper()
	s.expect("ready")
	s.send("exit 0\r")
	if code := s.exit(); code != 0 {
		s.t.Errorf("exit status %d, want 0", code)
	}
}

// startAgent serves a keyring with one new key on a socket in a folder of its
// own, and makes that folder the scratch folder. It returns the folder, the
// socket and the key.
func startAgent(t *testing.T) (dir, sock string, pub ssh.PublicKey) {
	t.Helper()
	dir = socketDir(t)
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	keyring := agent.NewKeyring()
	if err := keyring.Add(agent.AddedKey{PrivateKey: priv}); err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	sock = filepath.Join(dir, "agent")
	l := listen(t, sock)
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				_ = agent.ServeAgent(keyring, c)
			}(c)
		}
	}()
	return dir, sock, signer.PublicKey()
}

// agentServer is signInServer for the agent's scratch folder.
func agentServer(t *testing.T, o testutil.SSHDOptions, pub ssh.PublicKey, dir string) *testutil.SSHD {
	t.Helper()
	o.Greeting = "ready\r\n"
	o.AuthorizedKeys = []ssh.PublicKey{pub}
	srv := testutil.StartSSHD(t, o)
	for name, text := range map[string]string{"config": srv.Alias("box"), "known_hosts": srv.KnownHostsLine(srv.HostKey)} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PORTTY_TEST_SSH_DIR", dir)
	return srv
}

func TestSignIn_Agent(t *testing.T) {
	dir, sock, pub := startAgent(t)
	t.Setenv("SSH_AUTH_SOCK", sock)
	agentServer(t, testutil.SSHDOptions{}, pub, dir)
	s := start(t, Target{Host: "box"})
	s.signedIn()
	if out := s.output(); strings.Contains(out, "password") || strings.Contains(out, "passphrase") {
		t.Errorf("a question was asked: %q", out)
	}
}

// Password as the chosen method offers no key, also not the agent's.
func TestSignIn_PasswordOnlyOffersNoKey(t *testing.T) {
	dir, sock, pub := startAgent(t)
	t.Setenv("SSH_AUTH_SOCK", sock)
	srv := agentServer(t, testutil.SSHDOptions{Password: "s3cret"}, pub, dir)
	s := start(t, Target{Host: "box", PasswordOnly: true})
	s.expect("password:")
	s.send("s3cret\r")
	s.signedIn()
	if n := len(srv.OfferedKeys()); n != 0 {
		t.Errorf("%d keys offered", n)
	}
}

func TestSignIn_KeyWithPassphrase(t *testing.T) {
	for name, answers := range map[string][]string{
		"right":       {"open sesame"},
		"three wrong": {"one", "two", "three"},
	} {
		t.Run(name, func(t *testing.T) {
			isolate(t)
			key := filepath.Join(t.TempDir(), "id")
			pub := testutil.NewSSHKeyFileWithPassphrase(t, key, "open sesame")
			signInServer(t, testutil.SSHDOptions{AuthorizedKeys: []ssh.PublicKey{pub}})
			s := start(t, Target{Host: "box", KeyFile: key})
			for i, a := range answers {
				s.count("Enter passphrase for key", i+1)
				s.send(a + "\r")
			}
			if name == "right" {
				s.signedIn()
				return
			}
			if out := s.held(); !strings.Contains(out, "Permission denied (publickey)") {
				t.Errorf("ssh's message is missing: %q", out)
			}
		})
	}
}

func TestSignIn_Password(t *testing.T) {
	for name, answers := range map[string][]string{
		"right":            {"s3cret"},
		"wrong then right": {"nope", "s3cret"},
		"three wrong":      {"one", "two", "three"},
	} {
		t.Run(name, func(t *testing.T) {
			isolate(t)
			srv, _ := signInServer(t, testutil.SSHDOptions{Password: "s3cret"})
			s := start(t, Target{Host: "box"})
			for i, a := range answers {
				s.count("password:", i+1)
				s.send(a + "\r")
			}
			if name == "three wrong" {
				if out := s.held(); !strings.Contains(out, "Permission denied (password)") {
					t.Errorf("ssh's message is missing: %q", out)
				}
				return
			}
			s.signedIn()
			if got := srv.AuthAttempts(); got != len(answers) {
				t.Errorf("%d attempts, want %d", got, len(answers))
			}
			for _, a := range answers {
				if strings.Contains(s.output(), a) {
					t.Errorf("%q was echoed: %q", a, s.output())
				}
			}
		})
	}
}

func TestSignIn_OneTimeCode(t *testing.T) {
	const question = "Verification code: "
	t.Run("code", func(t *testing.T) {
		isolate(t)
		signInServer(t, testutil.SSHDOptions{Question: question, Answer: "123456"})
		s := start(t, Target{Host: "box"})
		s.expect("(tester@127.0.0.1) " + question)
		s.send("123456\r")
		s.signedIn()
	})
	t.Run("password then code", func(t *testing.T) {
		isolate(t)
		signInServer(t, testutil.SSHDOptions{Password: "s3cret", Question: question, Answer: "123456", PasswordThenCode: true})
		s := start(t, Target{Host: "box"})
		s.expect("password:")
		if strings.Contains(s.output(), question) {
			t.Fatalf("the code was asked first: %q", s.output())
		}
		s.send("s3cret\r")
		s.expect(question)
		s.send("123456\r")
		s.signedIn()
	})
}

// The server gets the language ssh was given (macOS's ssh_config has SendEnv).
func TestSignIn_ServerGetsLanguage(t *testing.T) {
	isolate(t)
	for _, name := range []string{"LANG", "LC_ALL", "LC_CTYPE"} {
		t.Setenv(name, "")
	}
	srv, dir := testutil.ScratchLogin(t, testutil.SSHDOptions{Greeting: "ready\r\n"})
	if err := os.WriteFile(filepath.Join(dir, "system_config"), []byte("Host *\n  SendEnv LANG\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := start(t, Target{Host: "box"})
	s.signedIn()
	if !slices.Contains(srv.Env(), "LANG=en_US.UTF-8") {
		t.Errorf("the server got %q", srv.Env())
	}
}
