package sshconn

// The saved private key (CRED-03, CRED-04): which key signed in, reading it for
// saving, and the agent in this process that serves it to one ssh. The key is
// in its Keychain item and in this process's memory, never in a file.

import (
	"context"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"

	"github.com/scottkw/portty/internal/fdpass"
	"github.com/scottkw/portty/internal/keychain"
)

const (
	usingKeyLine = "Portty: signing in with the saved private key."
	agentSocket  = "agent.sock" // short: a socket's path holds 103 bytes
	publicFile   = "saved-key.pub"
)

// nameKeyOptions make ssh print, whatever the log level, which key the server
// accepted.
var nameKeyOptions = []string{"-o", "LogVerbose=*:input_userauth_pk_ok():*", "-o", "FingerprintHash=sha256"}

// acceptedKey is the key ssh says the server accepted.
type acceptedKey struct {
	pid                    int // of the ssh that printed it
	path, typ, fingerprint string
	agent, token           bool // held by an agent or a token, not by a file
}

// keyLines are what nameKeyOptions add; acceptedLine is the one that names a key.
var (
	keyLines     = regexp.MustCompile(`^debug\d: sshconnect2\.c:input_userauth_pk_ok\(\):`)
	acceptedLine = regexp.MustCompile(`^debug1: sshconnect2\.c:input_userauth_pk_ok\(\):\d+ \([^)]*\bpid=(\d+)\): Server accepts key: (.*) (\S+) (SHA256:\S+?)(?: explicit)?( token| authenticator)?( agent)?$`)
)

func parseAccepted(line []byte) (acceptedKey, bool) {
	m := acceptedLine.FindStringSubmatch(string(line))
	if m == nil {
		return acceptedKey{}, false
	}
	pid, _ := strconv.Atoi(m[1])
	return acceptedKey{
		pid: pid,
		// ssh's log doubles a backslash.
		path: strings.ReplaceAll(m[2], `\\`, `\`), typ: m[3], fingerprint: m[4],
		token: m[5] == " token", agent: m[6] != "",
	}, true
}

// errKeyUnusable: this build can't open the key in memory, so it can't serve it.
var errKeyUnusable = errors.New("the key can't be used from the Keychain")

// readKey is the key file's bytes as they are, so that a locked key stays
// locked in its item, once it has opened in memory as the key ssh named.
func readKey(path, fingerprint string, passphrase []byte) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	private, err := ssh.ParseRawPrivateKey(data)
	var public ssh.PublicKey
	var locked *ssh.PassphraseMissingError
	if errors.As(err, &locked) {
		public = locked.PublicKey // nil when the format hides it
		if len(passphrase) > 0 {
			private, err = ssh.ParseRawPrivateKeyWithPassphrase(data, passphrase)
		}
	}
	if err == nil {
		var signer ssh.Signer
		if signer, err = ssh.NewSignerFromKey(private); err == nil {
			public = signer.PublicKey()
		}
	}
	switch {
	case public != nil && ssh.FingerprintSHA256(public) != fingerprint:
		err = errors.New("the key file changed")
	case err != nil:
		err = errKeyUnusable // not the parser's text: it has read the key
	default:
		return data, nil
	}
	clear(data)
	return nil, err
}

// keyCandidate is the key that signed in, when it may be offered: one from a
// file, locked with the passphrase of this sign-in or else the connection's own
// key file, and not saved as it is already.
func (s *signIn) keyCandidate(key acceptedKey, passphrase []byte) (typedSecret, bool) {
	if key.path == "" || key.agent || key.token || strings.HasSuffix(key.typ, "-CERT") {
		return typedSecret{}, false
	}
	data, err := os.ReadFile(key.path)
	if err != nil {
		return typedSecret{}, false
	}
	defer clear(data)
	_, err = ssh.ParseRawPrivateKey(data)
	var locked *ssh.PassphraseMissingError
	if errors.As(err, &locked) {
		if len(passphrase) == 0 { // it didn't sign in: nothing opened it
			return typedSecret{}, false
		}
	} else if key.path != s.keyFile {
		return typedSecret{}, false
	} else {
		passphrase = nil
	}
	bound := s.bound
	bound.KeyFile, bound.Fingerprint = key.path, key.fingerprint
	if got := s.saved[SecretKey]; got != nil && got.err == nil && got.item.holds(bound, data) {
		return typedSecret{}, false
	}
	return typedSecret{kind: SecretKey, bound: bound, passphrase: slices.Clone(passphrase)}, true
}

// useSavedKey serves the saved key, when there is one for these details, from
// an agent in this process, and returns the options that make ssh use it. The
// agent's folder is dir, the tab's own.
//
// fallbacks are the key files ssh tries by itself when no other is named.
func (s *signIn) useSavedKey(dir string, fallbacks []string) []string {
	s.one.Lock()
	defer s.one.Unlock()
	got := s.load(SecretKey)
	if got.err != nil {
		return nil
	}
	saved := got.item.Binding
	if !saved.sameTarget(s.bound) || s.keyFile != "" && saved.KeyFile != s.keyFile {
		s.say(changedLine)
		return nil
	}
	private := s.openSaved(got)
	if private == nil {
		return nil
	}
	options, err := s.serveKey(dir, private)
	if err != nil {
		s.say(unusableLine)
		return nil
	}
	if s.keyFile == "" {
		options = append(options, defaultKeys(fallbacks)...)
	}
	return options
}

// defaultKeys names the default key files that are there: naming the saved key
// makes ssh drop them, and it may no longer be the one the server takes. Key
// files of the config stay by themselves, and would be tried twice.
func defaultKeys(identities []string) (options []string) {
	// shortcut: ssh -G doesn't say which are defaults, so a config that names
	// both of these files itself has them tried twice.
	if !slices.Contains(identities, "~/.ssh/id_rsa") || !slices.Contains(identities, "~/.ssh/id_ecdsa") {
		return nil
	}
	for _, name := range identities {
		if path, ok := FindKey(name); ok {
			options = append(options, "-i", path)
		}
	}
	return options
}

// keyRefused says that the server took none of the keys, the saved one among
// them. Not when ssh never got to it, as when a jump host let nothing through.
func (s *signIn) keyRefused() {
	s.one.Lock()
	defer s.one.Unlock()
	if s.savedKeyRefused() {
		s.say(keyRefusedLine)
	}
}

// savedKeyRefused: ssh was given the saved key, and the server didn't take it.
func (s *signIn) savedKeyRefused() bool { return s.keyRead.Load() && !s.keyUsed.Load() }

// openSaved opens the saved key, with the passphrase saved with it when it is
// locked; nil and a line in the tab when it can't. The caller holds one.
func (s *signIn) openSaved(key *savedRead) any {
	data := key.item.Secret
	private, err := ssh.ParseRawPrivateKey(data)
	var locked *ssh.PassphraseMissingError
	if errors.As(err, &locked) && key.synced {
		if len(key.item.Passphrase) > 0 {
			private, err = ssh.ParseRawPrivateKeyWithPassphrase(data, key.item.Passphrase)
		}
	} else if errors.As(err, &locked) {
		got := s.load(SecretPassphrase)
		want := s.bound
		want.KeyFile = keyName(key.item.Binding.KeyFile)
		switch {
		case errors.Is(got.err, keychain.ErrNotFound):
			s.say(unusableLine)
			return nil
		case got.err != nil: // load has said it
			return nil
		case !got.item.Binding.equal(want):
			s.say(changedLine)
			return nil
		}
		private, err = ssh.ParseRawPrivateKeyWithPassphrase(data, got.item.Secret)
		if errors.Is(err, x509.IncorrectPasswordError) {
			s.say(wrongPassphraseLine)
			return nil
		}
	}
	if err != nil {
		s.say(unusableLine)
		return nil
	}
	return private
}

// announced says in the tab that the saved key signs, which is after the server
// has accepted it: a refused key has no line until the sign-in has failed.
type announced struct {
	agent.ExtendedAgent
	read, say func()
}

func (a announced) List() ([]*agent.Key, error) {
	a.read()
	return a.ExtendedAgent.List()
}

func (a announced) SignWithFlags(key ssh.PublicKey, data []byte, flags agent.SignatureFlags) (*ssh.Signature, error) {
	a.say()
	return a.ExtendedAgent.SignWithFlags(key, data, flags)
}

// serveKey serves private to this attempt's ssh, and no other process, until
// stopKey or the attempt ends. ssh needs the public half as a file to offer it.
func (s *signIn) serveKey(dir string, private any) ([]string, error) {
	signer, err := ssh.NewSignerFromKey(private)
	if err != nil {
		return nil, err
	}
	keyring := agent.NewKeyring()
	if err := keyring.Add(agent.AddedKey{PrivateKey: private}); err != nil {
		return nil, err
	}
	public := filepath.Join(dir, publicFile)
	if err := os.WriteFile(public, ssh.MarshalAuthorizedKey(signer.PublicKey()), 0o600); err != nil {
		return nil, err
	}
	socket := filepath.Join(dir, agentSocket)
	l, err := net.Listen("unix", socket)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(s.ctx)
	context.AfterFunc(ctx, func() { _ = l.Close() })
	s.stopKey = func() {
		cancel()
		_ = l.Close() // the socket is gone when this returns
	}
	served := announced{keyring.(agent.ExtendedAgent), func() { s.keyRead.Store(true) }, func() {
		s.keyUsed.Store(true)
		s.one.Lock()
		defer s.one.Unlock()
		s.say(usingKeyLine)
	}}
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			s.wg.Add(1)
			go func() {
				defer s.wg.Done()
				defer c.Close()
				defer context.AfterFunc(ctx, func() { _ = c.Close() })()
				if s.isSSH(c.(*net.UnixConn)) {
					_ = agent.ServeAgent(served, io.ReadWriter(c))
				}
			}()
		}
	}()
	// ForwardAgent=no beats the config: a server must not be able to sign with
	// this key.
	return []string{
		"-o", "IdentityAgent=" + socket, "-o", "IdentitiesOnly=yes",
		"-i", public, "-o", "ForwardAgent=no",
	}, nil
}

// isSSH reports whether this attempt's ssh itself is on c.
func (s *signIn) isSSH(c *net.UnixConn) bool {
	select {
	case <-s.started:
	case <-s.ctx.Done():
		return false
	}
	pid, err := fdpass.PeerPID(c)
	return err == nil && pid == s.sshPID
}
