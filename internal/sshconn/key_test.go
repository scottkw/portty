package sshconn

// Phase 29 (CRED-03, CRED-04): the saved private key, with /usr/bin/ssh against
// a server on 127.0.0.1. Keys are made here; the only agent besides Portty's own
// is an in-process one.

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"

	"github.com/scottkw/portty/internal/keychain"
	"github.com/scottkw/portty/internal/testutil"
)

// The words are the UI contract.
const (
	wantUsingKey  = "Portty: signing in with the saved private key."
	keyPassphrase = "open sesame"
)

// keyFile makes a key file, locked with passphrase unless it is "".
func keyFile(t *testing.T, passphrase string) (string, ssh.PublicKey) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "id")
	return path, testutil.NewSSHKeyFileWithPassphrase(t, path, passphrase)
}

// keyTab is the test's saved connection "box" and what its tabs report.
type keyTab struct {
	t       *testing.T
	reports string // the file of the service
	answers string // the file that answers the question
}

// keyRecord saves connID as a connection that offers offer, and signs in with
// key when it names one.
func keyRecord(t *testing.T, offer, key string) keyTab {
	t.Helper()
	dir, err := catalogDir()
	if err != nil {
		t.Fatal(err)
	}
	c := OpenCatalog(dir)
	conn := Connection{ID: connID, Host: "box", Auth: AuthAuto, Offer: offer}
	if key != "" {
		conn.Auth, conn.KeyFile = AuthKey, key
	}
	if _, err := c.Save(conn, nil); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Remove(c.Path()) })
	k := keyTab{t: t, reports: filepath.Join(t.TempDir(), "reports"), answers: filepath.Join(t.TempDir(), "answer")}
	t.Setenv(reportFileEnv, k.reports)
	t.Setenv(answerFileEnv, k.answers)
	return k
}

// open starts a tab to the connection as it is saved now, as the daemon does.
func (k keyTab) open() *tab {
	k.t.Helper()
	dir, err := catalogDir()
	if err != nil {
		k.t.Fatal(err)
	}
	target, _, err := SavedTarget(dir, connID)
	if err != nil {
		k.t.Fatalf("SavedTarget: %v", err)
	}
	if err := os.Remove(k.reports); err != nil && !os.IsNotExist(err) {
		k.t.Fatal(err)
	}
	return start(k.t, target)
}

func (k keyTab) reported() string {
	b, _ := os.ReadFile(k.reports)
	return string(b)
}

// up waits until the supervisor has dealt with the sign-in: it reports the link
// and decides what to ask in one go, before it looks at anything else.
func (k keyTab) up(s *tab) {
	k.t.Helper()
	s.expect("ready")
	testutil.WaitFor(k.t, 15*time.Second, func() bool { return strings.Contains(k.reported(), "up\n") }, "no up report")
}

// asked is every question the tab's service got.
func (k keyTab) asked() (asked []SaveQuestion) {
	k.t.Helper()
	for line := range strings.Lines(k.reported()) {
		if text, ok := strings.CutPrefix(line, "ask "); ok {
			var q SaveQuestion
			if err := json.Unmarshal([]byte(text), &q); err != nil {
				k.t.Fatal(err)
			}
			asked = append(asked, q)
		}
	}
	return asked
}

// finish ends a signed-in tab and checks its one question; nil kinds is none.
func (k keyTab) finish(s *tab, kinds, replace []string) {
	k.t.Helper()
	k.up(s)
	s.send("exit 0\r")
	if code := s.exit(); code != 0 {
		k.t.Errorf("exit status %d, want 0", code)
	}
	asked := k.asked()
	if kinds == nil {
		if len(asked) != 0 {
			k.t.Errorf("asked %+v, want nothing", asked)
		}
		return
	}
	if len(asked) != 1 || !slices.Equal(asked[0].Kinds, kinds) || !slices.Equal(asked[0].Replace, replace) {
		k.t.Errorf("asked %+v, want one with %v, replacing %v", asked, kinds, replace)
	}
}

// save answers the tab's question with Save and returns the outcome.
func (k keyTab) save() string {
	k.t.Helper()
	testutil.WaitFor(k.t, 15*time.Second, func() bool { return len(k.asked()) > 0 }, "no question")
	if err := os.WriteFile(k.answers, []byte(ActionSave), 0o600); err != nil {
		k.t.Fatal(err)
	}
	testutil.WaitFor(k.t, 15*time.Second, func() bool { return len(k.asked()) > 1 }, "no outcome")
	if err := os.Remove(k.answers); err != nil {
		k.t.Fatal(err)
	}
	return k.asked()[1].Outcome
}

// keySecret is the secret of the connection's item of kind, "" for none.
func keySecret(t *testing.T, kind string) string {
	t.Helper()
	data, err := keychain.Read(connID + ":" + kind)
	if err != nil {
		return ""
	}
	var item savedItem
	if err := json.Unmarshal(data, &item); err != nil {
		t.Fatal(err)
	}
	return string(item.Secret)
}

// plantKey saves data as the key of path, for a sign-in to port.
func plantKey(t *testing.T, port int, path string, pub ssh.PublicKey, data []byte) {
	t.Helper()
	extra := fmt.Sprintf(`,"keyFile":%q,"fingerprint":%q`, path, ssh.FingerprintSHA256(pub))
	item := itemJSON(1, "tester", "127.0.0.1", port, extra, string(data))
	if err := keychain.Write(connID+":key", "", item); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// keyBox is a server that lets the keys in, as the alias "box".
func keyBox(t *testing.T, o testutil.SSHDOptions, pubs []ssh.PublicKey, extra ...string) (*testutil.SSHD, string) {
	t.Helper()
	o.AuthorizedKeys = pubs
	return signInServer(t, o, extra...)
}

func TestKey_SSHNamesIt(t *testing.T) {
	isolate(t)
	// ssh writes a path as it is, but for its backslashes.
	keys := filepath.Join(t.TempDir(), `my kéys "x" \y`)
	if err := os.Mkdir(keys, 0o700); err != nil {
		t.Fatal(err)
	}
	var paths []string
	var pubs []ssh.PublicKey
	for i := range 3 {
		path := filepath.Join(keys, fmt.Sprintf("id %d", i))
		paths, pubs = append(paths, path), append(pubs, testutil.NewSSHKeyFile(t, path))
	}
	// run signs in with the given keys on offer and returns what ssh named.
	run := func(t *testing.T, offered []string) (acceptedKey, string) {
		t.Helper()
		cmd, remove, err := command(Target{Host: "box"})
		if err != nil {
			t.Fatal(err)
		}
		defer remove()
		args := slices.Clone(nameKeyOptions)
		for _, path := range offered {
			args = append(args, "-i", path)
		}
		cmd.Args = append(slices.Insert(cmd.Args, 3, args...), "true") // refused after the sign-in
		var shown bytes.Buffer
		said := &errOut{out: &shown, names: true, marked: make(chan struct{})}
		cmd.Stderr = said
		_ = cmd.Run()
		close(said.marked)
		if other := said.acceptedBy(cmd.Process.Pid + 1); other != (acceptedKey{}) {
			t.Errorf("another process's line counts: %+v", other)
		}
		return said.acceptedBy(cmd.Process.Pid), shown.String() + string(said.held)
	}
	for n := 1; n <= 3; n++ {
		t.Run(fmt.Sprintf("%d offered", n), func(t *testing.T) {
			keyBox(t, testutil.SSHDOptions{}, []ssh.PublicKey{pubs[n-1]})
			got, shown := run(t, paths[:n])
			if got.path != paths[n-1] || got.fingerprint != ssh.FingerprintSHA256(pubs[n-1]) || got.typ != "ED25519" || got.agent || got.token {
				t.Errorf("ssh named %+v, want %s %s; it said %q", got, paths[n-1], ssh.FingerprintSHA256(pubs[n-1]), shown)
			}
			if strings.Contains(shown, "accepts key") {
				t.Errorf("the line is in the tab: %q", shown)
			}
		})
	}
	t.Run("agent", func(t *testing.T) {
		dir, sock, pub := startAgent(t)
		t.Setenv("SSH_AUTH_SOCK", sock)
		agentServer(t, testutil.SSHDOptions{}, pub, dir)
		got, shown := run(t, nil)
		if !got.agent || got.fingerprint != ssh.FingerprintSHA256(pub) {
			t.Errorf("ssh named %+v; it said %q", got, shown)
		}
	})
}

func TestKey_Offer(t *testing.T) {
	const pw, pp, k = "password", "passphrase", "key"
	// certificate makes a key file with a certificate beside it, which is what
	// the server lets in.
	certificate := func(t *testing.T, path string, pub ssh.PublicKey) ssh.PublicKey {
		t.Helper()
		cert := &ssh.Certificate{Key: pub, CertType: ssh.UserCert, ValidPrincipals: []string{"tester"}, ValidBefore: ssh.CertTimeInfinity}
		if err := cert.SignCert(rand.Reader, testutil.NewSSHSigner(t)); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path+"-cert.pub", ssh.MarshalAuthorizedKey(cert), 0o600); err != nil {
			t.Fatal(err)
		}
		return cert
	}
	// hidden makes a locked key in the old PEM form without a .pub file: ssh
	// can't ask the server about it first, so it never names it.
	hidden := func(t *testing.T) (string, ssh.PublicKey) {
		t.Helper()
		private, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		der, err := x509.MarshalECPrivateKey(private)
		if err != nil {
			t.Fatal(err)
		}
		//nolint:staticcheck // the old form is the point
		block, err := x509.EncryptPEMBlock(rand.Reader, "EC PRIVATE KEY", der, []byte(keyPassphrase), x509.PEMCipherAES128)
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(t.TempDir(), "id")
		if err := os.WriteFile(path, pem.EncodeToMemory(block), 0o600); err != nil {
			t.Fatal(err)
		}
		pub, err := ssh.NewPublicKey(&private.PublicKey)
		if err != nil {
			t.Fatal(err)
		}
		return path, pub
	}
	for _, c := range []struct {
		name     string
		offer    string
		locked   bool   // the key has a passphrase
		from     string // where the key is from: "" the connection's key file, config, cert, hidden, none
		password bool   // the server wants a password too, or only
		saved    bool   // the passphrase is saved already
		kinds    []string
	}{
		{name: "password only", offer: OfferKey, from: "none", password: true, kinds: []string{pw}},
		{name: "key, Passwords", offer: OfferPasswords},
		{name: "key, Passwords and Key", offer: OfferKey, kinds: []string{k}},
		{name: "passphrase, Passwords", offer: OfferPasswords, locked: true, kinds: []string{pp}},
		{name: "passphrase, Passwords and Key", offer: OfferKey, locked: true, kinds: []string{pp, k}},
		{name: "key and password", offer: OfferKey, password: true, kinds: []string{pw, k}},
		{name: "all three", offer: OfferKey, locked: true, password: true, kinds: []string{pw, pp, k}},
		{name: "never", offer: OfferNever, locked: true},
		{name: "a config's key", offer: OfferKey, from: "config"},
		{name: "a config's locked key", offer: OfferKey, from: "config", locked: true, kinds: []string{pp, k}},
		{name: "certificate", offer: OfferKey, from: "cert"},
		{name: "a key ssh doesn't name", offer: OfferKey, from: "hidden", locked: true, kinds: []string{pp}},
		{name: "saved passphrase, key not saved", offer: OfferKey, locked: true, saved: true, kinds: []string{k}},
	} {
		t.Run(c.name, func(t *testing.T) {
			isolate(t)
			passphrase := ""
			if c.locked {
				passphrase = keyPassphrase
			}
			var path string
			var pub ssh.PublicKey
			switch c.from {
			case "hidden":
				path, pub = hidden(t)
			default:
				path, pub = keyFile(t, passphrase)
			}
			if c.from == "cert" {
				pub = certificate(t, path, pub)
			}
			o := testutil.SSHDOptions{}
			pubs := []ssh.PublicKey{pub}
			if c.password {
				o.Password, o.KeyThenPassword = "s3cret", true
			}
			if c.from == "none" {
				o.KeyThenPassword, pubs = false, nil
			}
			extra, connectionKey := "", path
			switch c.from {
			case "config":
				extra, connectionKey = "  IdentityFile "+path+"\n", ""
			case "none":
				connectionKey = ""
			}
			srv, _ := keyBox(t, o, pubs, extra)
			if c.saved {
				plantPassphrase(t, srv, path, passphrase)
			}
			tabs := keyRecord(t, c.offer, connectionKey)
			s := tabs.open()
			if c.locked && !c.saved {
				s.expect(passphrasePrompt)
				s.send(passphrase + "\r")
			}
			if c.password {
				s.expect("password:")
				s.send("s3cret\r")
			}
			tabs.finish(s, c.kinds, nil)
			s.hides("accepts key", "portty-signed-in")
		})
	}
	t.Run("an agent's key", func(t *testing.T) {
		isolate(t)
		dir, sock, pub := startAgent(t)
		t.Setenv("SSH_AUTH_SOCK", sock)
		agentServer(t, testutil.SSHDOptions{}, pub, dir)
		tabs := keyRecord(t, OfferKey, "")
		tabs.finish(tabs.open(), nil, nil)
	})
}

func TestKey_SignInWithoutFile(t *testing.T) {
	for name, passphrase := range map[string]string{"open key": "", "locked key": keyPassphrase} {
		t.Run(name, func(t *testing.T) {
			isolate(t)
			path, pub := keyFile(t, passphrase)
			original := readFile(t, path)
			keyBox(t, testutil.SSHDOptions{}, []ssh.PublicKey{pub})
			tabs := keyRecord(t, OfferKey, path)
			s := tabs.open()
			if passphrase != "" {
				s.expect(passphrasePrompt)
				s.send(passphrase + "\r")
			}
			tabs.up(s)
			if got := tabs.save(); got != OutcomeSaved {
				t.Fatalf("outcome %q", got)
			}
			s.send("exit 0\r")
			s.exit()
			if got := keySecret(t, SecretKey); got != string(original) {
				t.Error("the item doesn't hold the file's bytes as they are")
			}
			if got := keySecret(t, SecretPassphrase); got != passphrase {
				t.Errorf("passphrase item %q", got)
			}
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}

			s = tabs.open() // SavedTarget doesn't refuse the missing file
			tabs.finish(s, nil, nil)
			s.shows(wantUsingKey, 1)
			s.shows(passphrasePrompt, 0)
			s.shows("password:", 0)
			s.hides("Identity file", path, keyPassphrase)
		})
	}
	// Without a saved key a missing file still refuses the connection.
	t.Run("nothing saved", func(t *testing.T) {
		isolate(t)
		testutil.ScratchSSH(t, "")
		keyRecord(t, OfferKey, filepath.Join(t.TempDir(), "gone"))
		dir, _ := catalogDir()
		var missing KeyMissingError
		if _, _, err := SavedTarget(dir, connID); !errors.As(err, &missing) {
			t.Errorf("SavedTarget: %v", err)
		}
	})
}

func TestKey_CantOpen(t *testing.T) {
	for _, c := range []struct{ name, passphrase, line string }{
		{"wrong saved passphrase", "an older one", wantWrongPassphrase},
		{"no saved passphrase", "", wantUnusable},
		{"locked Keychain", "locked", wantLocked},
	} {
		t.Run(c.name, func(t *testing.T) {
			isolate(t)
			path, pub := keyFile(t, keyPassphrase)
			srv, dir := keyBox(t, testutil.SSHDOptions{}, []ssh.PublicKey{pub})
			plantKey(t, srv.Port, path, pub, readFile(t, path))
			switch c.passphrase {
			case "locked":
				if err := os.WriteFile(filepath.Join(dir, "keychain-locked"), nil, 0o600); err != nil {
					t.Fatal(err)
				}
			case "":
			default:
				plantPassphrase(t, srv, path, c.passphrase)
			}
			tabs := keyRecord(t, OfferKey, path)
			s := tabs.open()
			s.expect(c.line)
			s.expect(passphrasePrompt) // ssh goes on with the file
			s.send(keyPassphrase + "\r")
			s.signedIn()
			s.shows(wantUsingKey, 0)
		})
	}
}

func TestKey_NeverOnDisk(t *testing.T) {
	tmp := isolate(t)
	path, pub := keyFile(t, "")
	original := readFile(t, path)
	srv, scratch := keyBox(t, testutil.SSHDOptions{Password: "s3cret", KeyThenPassword: true}, []ssh.PublicKey{pub})
	plantKey(t, srv.Port, path, pub, original)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	tabs := keyRecord(t, OfferKey, path)
	s := tabs.open()
	s.expect("password:") // the key has signed; the sign-in is not over

	needles := [][]byte{[]byte("PRIVATE KEY"), original}
	for line := range bytes.Lines(original) {
		if line = bytes.TrimSpace(line); len(line) >= 16 && !bytes.HasPrefix(line, []byte("-----")) {
			needles = append(needles, line)
		}
	}
	seen := map[string]bool{}
	for _, root := range []string{tmp, scratch, os.Getenv("HOME")} {
		err := filepath.WalkDir(root, func(file string, d fs.DirEntry, err error) error {
			// The stand-in Keychain is where the key belongs.
			if err != nil || !d.Type().IsRegular() || strings.HasPrefix(d.Name(), "keychain-item-") {
				return err
			}
			seen[d.Name()] = true
			content := readFile(t, file)
			for _, needle := range needles {
				if bytes.Contains(content, needle) {
					t.Errorf("%s holds the key", file)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if !seen[publicFile] || !seen["config"] || len(needles) < 4 {
		t.Fatalf("looked in the wrong place: %v", seen)
	}
	s.send("s3cret\r")
	tabs.finish(s, []string{"password"}, nil)
	s.shows(wantUsingKey, 1)
}

// A config that forwards the agent would let the server sign with the saved key.
func TestKey_NoForwarding(t *testing.T) {
	const forward = "  ForwardAgent yes\n"
	t.Run("control: the user's own agent is forwarded", func(t *testing.T) {
		isolate(t)
		dir, sock, pub := startAgent(t)
		t.Setenv("SSH_AUTH_SOCK", sock)
		srv := agentServer(t, testutil.SSHDOptions{}, pub, dir)
		if err := os.WriteFile(filepath.Join(dir, "config"), []byte(srv.Alias("box")+forward), 0o600); err != nil {
			t.Fatal(err)
		}
		start(t, Target{Host: "box"}).signedIn()
		if srv.AgentRequests() == 0 {
			t.Fatal("this server sees no forwarding: the test proves nothing")
		}
	})
	t.Run("saved key", func(t *testing.T) {
		isolate(t)
		path, pub := keyFile(t, "")
		srv, _ := keyBox(t, testutil.SSHDOptions{}, []ssh.PublicKey{pub}, forward)
		plantKey(t, srv.Port, path, pub, readFile(t, path))
		tabs := keyRecord(t, OfferKey, path)
		s := tabs.open()
		tabs.finish(s, nil, nil)
		s.shows(wantUsingKey, 1)
		if n := srv.AgentRequests(); n != 0 {
			t.Errorf("%d requests to forward the agent", n)
		}
	})
}

func TestKey_AgentOnlyForOurSSH(t *testing.T) {
	tmp := isolate(t)
	path, pub := keyFile(t, "")
	srv, _ := keyBox(t, testutil.SSHDOptions{Password: "s3cret", KeyThenPassword: true}, []ssh.PublicKey{pub})
	plantKey(t, srv.Port, path, pub, readFile(t, path))
	tabs := keyRecord(t, OfferNever, path)
	s := tabs.open()
	s.expect("password:")
	sockets, _ := filepath.Glob(filepath.Join(tmp, "portty-ssh-*", agentSocket))
	if len(sockets) != 1 {
		t.Fatalf("agent sockets %v", sockets)
	}
	c, err := net.Dial("unix", sockets[0])
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if keys, err := agent.NewClient(c).List(); err == nil {
		t.Errorf("another process got %v", keys)
	}
	s.send("s3cret\r")
	tabs.up(s)
	if _, err := os.Lstat(sockets[0]); !os.IsNotExist(err) {
		t.Errorf("the socket is still there after the sign-in: %v", err)
	}
	s.send("exit 0\r")
	s.exit()
}

func TestKey_Rejected(t *testing.T) {
	isolate(t)
	saved, savedPub := keyFile(t, "")
	path, pub := keyFile(t, "")
	_, other := keyFile(t, "")
	srv, _ := keyBox(t, testutil.SSHDOptions{Password: "s3cret"}, []ssh.PublicKey{other})
	plantKey(t, srv.Port, path, savedPub, readFile(t, saved))
	tabs := keyRecord(t, OfferKey, path)
	s := tabs.open()
	s.expect("password:")
	s.send("s3cret\r")
	tabs.finish(s, []string{"password"}, nil)
	s.shows(wantUsingKey, 0)
	s.hides("Portty: couldn't use", "Portty: the saved", "Portty: this connection")
	offered := srv.OfferedKeys()
	if len(offered) != 2 || !bytes.Equal(offered[0].Marshal(), savedPub.Marshal()) || !bytes.Equal(offered[1].Marshal(), pub.Marshal()) {
		t.Errorf("%d keys offered, want the saved one and then the file's", len(offered))
	}
	if n := srv.AuthAttempts(); n != 3 {
		t.Errorf("%d attempts, want the saved key, the file's and the password", n)
	}
}

// With no other way in, the tab names the saved key as what may be in the way.
func TestKey_RejectedAndNothingElse(t *testing.T) {
	const want = "Portty: the server didn't accept the saved private key. Remove it in Edit Connection to use other keys."
	isolate(t)
	saved, savedPub := keyFile(t, "")
	_, other := keyFile(t, "")
	srv, _ := keyBox(t, testutil.SSHDOptions{}, []ssh.PublicKey{other})
	plantKey(t, srv.Port, "/old/id", savedPub, readFile(t, saved))
	s := keyRecord(t, OfferKey, "").open()
	s.expect(closingLine)
	inOrder(t, s.output(), "Permission denied (publickey", want, closingLine)
	s.shows(want, 1)
	s.shows(wantUsingKey, 0)

	// Without a saved key the same failure says nothing about one.
	if err := keychain.Delete(connID + ":key"); err != nil {
		t.Fatal(err)
	}
	s = keyRecord(t, OfferKey, "").open()
	s.expect(closingLine)
	s.shows(want, 0)
}

// Naming the saved key makes ssh drop its default keys: they are named again.
func TestDefaultKeys(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := os.Mkdir(filepath.Join(home, ".ssh"), 0o700); err != nil {
		t.Fatal(err)
	}
	there := filepath.Join(home, ".ssh", "id_ed25519")
	if err := os.WriteFile(there, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	// What this Mac's ssh lists without any IdentityFile.
	config := filepath.Join(t.TempDir(), "empty")
	if err := os.WriteFile(config, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	own, err := evaluate(t.Context(), Target{Host: "h"}, config, os.Environ())
	if err != nil {
		t.Fatal(err)
	}
	if got := defaultKeys(own.identities); !slices.Equal(got, []string{"-i", there}) {
		t.Errorf("defaults %q gave %q", own.identities, got)
	}
	for _, named := range [][]string{nil, {"none"}, {"~/.ssh/id_ed25519"}} { // the config's own stay by themselves
		if got := defaultKeys(named); got != nil {
			t.Errorf("%q gave %q, want nothing", named, got)
		}
	}
}

func TestKey_Unusable(t *testing.T) {
	isolate(t)
	path, pub := keyFile(t, "")
	// ssh opens this cipher; the library the agent uses doesn't.
	out, err := exec.Command("/usr/bin/ssh-keygen", "-q", "-p", "-P", "", "-N", keyPassphrase, "-Z", "aes256-gcm@openssh.com", "-f", path).CombinedOutput()
	if err != nil {
		t.Fatalf("ssh-keygen: %v %s", err, out)
	}
	keyBox(t, testutil.SSHDOptions{}, []ssh.PublicKey{pub})
	tabs := keyRecord(t, OfferKey, path)
	s := tabs.open()
	s.expect(passphrasePrompt)
	s.send(keyPassphrase + "\r")
	tabs.up(s)
	if got := tabs.save(); got != OutcomeUnusable {
		t.Errorf("outcome %q", got)
	}
	s.send("exit 0\r")
	s.exit()
	if got := keySecret(t, SecretPassphrase); got != keyPassphrase {
		t.Errorf("passphrase item %q", got)
	}
	if got := keySecret(t, SecretKey); got != "" {
		t.Error("the key was saved")
	}
}

func TestKey_FileChanged(t *testing.T) {
	isolate(t)
	path, pub := keyFile(t, keyPassphrase)
	keyBox(t, testutil.SSHDOptions{}, []ssh.PublicKey{pub})
	tabs := keyRecord(t, OfferKey, path)
	s := tabs.open()
	s.expect(passphrasePrompt)
	s.send(keyPassphrase + "\r")
	tabs.up(s)
	testutil.NewSSHKeyFileWithPassphrase(t, path, keyPassphrase) // another key, before the press
	if got := tabs.save(); got != OutcomeFailed {
		t.Errorf("outcome %q", got)
	}
	for _, kind := range savedKinds {
		if keySecret(t, kind) != "" {
			t.Errorf("a %s was saved", kind)
		}
	}
	s.send("exit 0\r")
	s.exit()
}

func TestKey_OtherDetails(t *testing.T) {
	for _, name := range []string{"another port", "another path"} {
		t.Run(name, func(t *testing.T) {
			isolate(t)
			old, oldPub := keyFile(t, "")
			path, pub := keyFile(t, "")
			srv, _ := keyBox(t, testutil.SSHDOptions{}, []ssh.PublicKey{pub, oldPub})
			if name == "another port" {
				plantKey(t, srv.Port+1, path, oldPub, readFile(t, old))
			} else {
				plantKey(t, srv.Port, old, oldPub, readFile(t, old))
			}
			tabs := keyRecord(t, OfferKey, path)
			s := tabs.open()
			tabs.finish(s, []string{"key"}, []string{"key"})
			s.shows(wantChanged, 1)
			s.shows(wantUsingKey, 0)
		})
	}
}
