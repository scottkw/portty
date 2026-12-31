package sshconn

// Phase 28 (CRED-01): every way to sign in, at ssh's own prompts, through
// /usr/bin/ssh against a server on 127.0.0.1. Keys are made here; the agent is
// an in-process one on a socket in the scratch folder.

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"

	"github.com/scottkw/portty/internal/keychain"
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

// Phase 29 (CRED-02, CRED-06): a key's saved passphrase. The words are the UI
// contract.
const (
	wantUsingPassphrase = "Portty: signing in with the saved key passphrase."
	wantWrongPassphrase = "Portty: the saved passphrase doesn't open this key. Type it here."
	passphrasePrompt    = "Enter passphrase for key '"
)

// plantPassphrase saves secret as the passphrase of keyFile on srv. ssh names a
// key by the first 100 bytes of its path, and so does the item.
func plantPassphrase(t *testing.T, srv *testutil.SSHD, keyFile, secret string) {
	t.Helper()
	item := itemJSON(1, "tester", "127.0.0.1", srv.Port, fmt.Sprintf(`,"keyFile":%q`, keyFile[:min(len(keyFile), 100)]), secret)
	if err := keychain.Write(connID+":passphrase", "", item); err != nil {
		t.Fatal(err)
	}
}

// offeredRecord puts connID into the catalog the supervisor reads, so that it may
// offer to save, and returns the lines the supervisor's service gets.
func offeredRecord(t *testing.T) (reports func() string) {
	t.Helper()
	dir, err := catalogDir()
	if err != nil {
		t.Fatal(err)
	}
	c := OpenCatalog(dir)
	if _, err := c.Save(Connection{ID: connID, Host: "box", Auth: AuthAuto}, nil); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Remove(c.Path()) })
	path := filepath.Join(t.TempDir(), "reports")
	t.Setenv(reportFileEnv, path)
	return func() string {
		b, _ := os.ReadFile(path)
		return string(b)
	}
}

// wantAsked checks the one question to save of a finished tab.
func wantAsked(t *testing.T, reports func() string, kinds, replace []string) {
	t.Helper()
	var asked []SaveQuestion
	for line := range strings.Lines(reports()) {
		if text, ok := strings.CutPrefix(line, "ask "); ok {
			var q SaveQuestion
			if err := json.Unmarshal([]byte(text), &q); err != nil {
				t.Fatal(err)
			}
			asked = append(asked, q)
		}
	}
	if len(asked) != 1 || !slices.Equal(asked[0].Kinds, kinds) || !slices.Equal(asked[0].Replace, replace) {
		t.Errorf("asked %+v, want one with %v, replacing %v", asked, kinds, replace)
	}
}

// lockedKey is a key with a passphrase, and a server it signs in to.
func lockedKey(t *testing.T, passphrase string, extra ...string) (*testutil.SSHD, string) {
	t.Helper()
	isolate(t)
	key := filepath.Join(t.TempDir(), "id")
	pub := testutil.NewSSHKeyFileWithPassphrase(t, key, passphrase)
	srv, _ := signInServer(t, testutil.SSHDOptions{AuthorizedKeys: []ssh.PublicKey{pub}}, extra...)
	return srv, key
}

func TestSignIn_SavedPassphrase(t *testing.T) {
	srv, key := lockedKey(t, "open sesame")
	plantPassphrase(t, srv, key, "open sesame")
	reports := offeredRecord(t)
	s := start(t, Target{Host: "box", ConnectionID: connID, KeyFile: key})
	s.signedIn()
	s.shows(wantUsingPassphrase, 1)
	s.shows(passphrasePrompt, 0)
	s.hides("open sesame")
	if strings.Contains(reports(), "ask ") {
		t.Errorf("asked about what is saved: %q", reports())
	}
}

func TestSignIn_WrongSavedPassphrase(t *testing.T) {
	srv, key := lockedKey(t, "open sesame")
	plantPassphrase(t, srv, key, "an older one")
	reports := offeredRecord(t)
	s := start(t, Target{Host: "box", ConnectionID: connID, KeyFile: key})
	s.expect(wantWrongPassphrase)
	s.expect(passphrasePrompt)
	s.send("open sesame\r")
	s.signedIn()
	s.shows(wantUsingPassphrase, 1)
	s.shows(wantWrongPassphrase, 1)
	s.hides("open sesame", "an older one")
	wantAsked(t, reports, []string{"passphrase"}, []string{"passphrase"})
}

func TestSignIn_PassphraseOtherKey(t *testing.T) {
	// The connection now names another key file: its details changed.
	t.Run("changed key path", func(t *testing.T) {
		srv, key := lockedKey(t, "open sesame")
		plantPassphrase(t, srv, "/old/id", "open sesame")
		reports := offeredRecord(t)
		s := start(t, Target{Host: "box", ConnectionID: connID, KeyFile: key})
		s.expect(passphrasePrompt)
		s.send("open sesame\r")
		s.signedIn()
		s.shows(wantChanged, 1)
		s.shows(wantUsingPassphrase, 0)
		wantAsked(t, reports, []string{"passphrase"}, []string{"passphrase"})
	})
	// No key is chosen, and the config's key isn't the saved one's: typed.
	t.Run("another key", func(t *testing.T) {
		isolate(t)
		key := filepath.Join(t.TempDir(), "id")
		pub := testutil.NewSSHKeyFileWithPassphrase(t, key, "open sesame")
		srv, _ := signInServer(t, testutil.SSHDOptions{AuthorizedKeys: []ssh.PublicKey{pub}}, "  IdentityFile "+key+"\n")
		plantPassphrase(t, srv, "/another/id", "not this one")
		reports := offeredRecord(t)
		s := start(t, saved)
		s.expect(passphrasePrompt)
		s.send("open sesame\r")
		s.signedIn()
		s.shows(wantChanged, 0)
		s.shows(wantUsingPassphrase, 0)
		s.shows(wantWrongPassphrase, 0)
		wantAsked(t, reports, []string{"passphrase"}, []string{"passphrase"})
		if data, err := keychain.Read(connID + ":passphrase"); err != nil || !strings.Contains(string(data), "/another/id") {
			t.Errorf("the saved item: %q, %v", data, err)
		}
	})
}

// A password the server made the user replace in the same sign-in isn't offered.
func TestSignIn_PasswordReplaced(t *testing.T) {
	isolate(t)
	signInServer(t, testutil.SSHDOptions{Password: "old-pw", Question: "New password: ", Answer: "new-pw", PasswordThenCode: true})
	tabs := keyRecord(t, OfferPasswords, "")
	s := tabs.open()
	s.expect("password:")
	s.send("old-pw\r")
	s.expect("New password:")
	s.send("new-pw\r")
	tabs.finish(s, nil, nil)
}

// Phase 29 (CRED-05): what the sheet is told is saved, from the items' notes.
func TestSavedFor(t *testing.T) {
	testutil.ScratchSSH(t, "")
	path, _ := keyFile(t, "")
	now := Connection{ID: connID, Host: "h", User: "u", Port: "22", Auth: AuthKey, KeyFile: path}
	note := func(kind, note string) {
		t.Helper()
		if err := keychain.Write(connID+":"+kind, note, []byte("never read")); err != nil {
			t.Fatal(err)
		}
	}
	want := func(c Connection, want Saved) {
		t.Helper()
		got, err := SavedFor(c)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("SavedFor = %+v, %v; want %+v", got, err, want)
		}
	}
	want(now, Saved{Target: "u@h:22"})

	for _, kind := range savedKinds {
		note(kind, "u@h:22\n"+path)
		want(now, Saved{Kinds: []string{kind}, Target: "u@h:22"})
		if err := keychain.Delete(connID + ":" + kind); err != nil {
			t.Fatal(err)
		}
	}

	note(SecretPassword, "u@h:22 via j1,j2")
	note(SecretPassphrase, "u@h:22 via j1,j2\n"+path)
	note(SecretKey, "u@h:22 via j1,j2\n"+path)
	all := []string{SecretPassword, SecretPassphrase, SecretKey}
	want(now, Saved{Kinds: all, Target: "u@h:22 via j1,j2"}) // a jump host is no field of the connection
	for name, change := range map[string]func(*Connection){
		"host": func(c *Connection) { c.Host = "other" },
		"user": func(c *Connection) { c.User = "" },
		"port": func(c *Connection) { c.Port = "" },
		"key":  func(c *Connection) { c.KeyFile = "/another/id" },
	} {
		t.Run(name, func(t *testing.T) {
			c := now
			change(&c)
			want(c, Saved{Kinds: all, Target: "u@h:22 via j1,j2", Differs: true})
		})
	}

	// A key saved under Automatic names its file too: the sheet can tell that
	// another one chosen later doesn't fit.
	chosen := now
	chosen.Auth, chosen.KeyFile = AuthAuto, ""
	want(chosen, Saved{Kinds: all, Target: "u@h:22 via j1,j2"})

	// A password is not tied to a key file, and one changed item is enough.
	for _, kind := range all[1:] {
		if err := keychain.Delete(connID + ":" + kind); err != nil {
			t.Fatal(err)
		}
	}
	other := now
	other.KeyFile = "/another/id"
	want(other, Saved{Kinds: all[:1], Target: "u@h:22 via j1,j2"})
	note(SecretKey, "u@old\n"+path)
	want(now, Saved{Kinds: []string{SecretPassword, SecretKey}, Target: "u@old", Differs: true})
	// An item from an earlier build has no note: the connection's own details.
	note(SecretPassword, "")
	note(SecretKey, "")
	want(now, Saved{Kinds: []string{SecretPassword, SecretKey}, Target: "u@h:22"})

	marker := filepath.Join(os.Getenv("PORTTY_TEST_SSH_DIR"), "keychain-locked")
	if err := os.WriteFile(marker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := SavedFor(now); !errors.Is(err, keychain.ErrLocked) {
		t.Errorf("locked: %+v, %v; want the error, never an empty answer", got, err)
	}
}

// What came through iCloud Keychain isn't this Mac's own: a deletion from another Mac neither marks the
// connection for it (OwnKeys) nor takes it away (RemoveSaved).
func TestOwnKeys_NotSynced(t *testing.T) {
	testutil.ScratchSSH(t, "")
	t.Setenv("PORTTY_TEST_SYNCED_DIR", t.TempDir())
	for _, kind := range savedKinds {
		if err := keychain.WriteSynced(account(connID, kind), "u@h", []byte("s")); err != nil {
			t.Fatal(err)
		}
	}
	if got := OwnKeys([]string{connID}); got[connID] != KeyNone {
		t.Errorf("OwnKeys = %v, want none", got)
	}
	marker := filepath.Join(os.Getenv("PORTTY_TEST_SYNCED_DIR"), "keychain-locked")
	if err := os.WriteFile(marker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := OwnKeys([]string{connID}); got[connID] != KeyNone {
		t.Errorf("iCloud's side locked: %v, want none", got)
	}
	if err := os.Remove(marker); err != nil {
		t.Fatal(err)
	}
	if err := RemoveSaved(connID); err != nil {
		t.Fatal(err)
	}
	for _, kind := range savedKinds {
		if _, err := keychain.NoteSynced(account(connID, kind)); err != nil {
			t.Errorf("%s went from iCloud Keychain: %v", kind, err)
		}
	}
}

// Whether a private key is saved, asked without reading one. A locked Keychain is asked once.
func TestOwnKeys(t *testing.T) {
	dir := testutil.ScratchSSH(t, "")
	if err := keychain.Write(account("key", SecretKey), "", []byte("k")); err != nil {
		t.Fatal(err)
	}
	if err := keychain.Write(account("other", SecretPassword), "", []byte("p")); err != nil {
		t.Fatal(err)
	}
	ids := []string{"key", "other", "none"}
	for marker, want := range map[string]map[string]OwnKey{
		"":                  {"key": KeySaved, "other": KeyNone, "none": KeyNone},
		"keychain-locked":   {"key": KeyMaybe, "other": KeyMaybe, "none": KeyMaybe},
		"keychain-unusable": {"key": KeyMaybe, "other": KeyMaybe, "none": KeyMaybe},
	} {
		if marker != "" {
			if err := os.WriteFile(filepath.Join(dir, marker), nil, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if got := OwnKeys(ids); !maps.Equal(got, want) {
			t.Errorf("%q: %v, want %v", marker, got, want)
		}
		if marker != "" {
			if err := os.Remove(filepath.Join(dir, marker)); err != nil {
				t.Fatal(err)
			}
		}
	}
}
