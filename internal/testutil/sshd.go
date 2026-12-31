package testutil

// An SSH server on 127.0.0.1 for tests (Phase 28). Tests that connect to it
// use ScratchSSH, so ssh sees none of the developer's files.

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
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
	"sync/atomic"
	"testing"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

// SSHDOptions says how the server lets a client in. The zero value lets nobody
// in.
type SSHDOptions struct {
	Password         string          // "" = no password sign-in
	AuthorizedKeys   []ssh.PublicKey // public keys that are accepted
	Question, Answer string          // one keyboard-interactive question; "" = none
	PasswordThenCode bool            // the password alone is not enough: the question follows
	KeyThenPassword  bool            // an authorized key alone is not enough: the password follows
	Greeting         string          // printed when the shell starts
	Silent           bool            // accept the TCP connection and say nothing until Release
	// SFTP serves the subsystem "sftp" until it returns; nil refuses it.
	SFTP func(io.ReadWriteCloser)
}

// SSHD is a running test server. Its shell echoes what is typed; a line
// "exit N" ends it with status N and a line "drop" cuts the connection.
type SSHD struct {
	Port    int
	HostKey ssh.PublicKey

	release chan struct{}
	once    sync.Once
	frozen  atomic.Bool

	mu     sync.Mutex
	pass   string // the password it accepts now
	conns  []net.Conn
	closed int
	shells []ssh.Channel
	sizes  [][2]int
	typed  bytes.Buffer
	auths  int
	user   string
	env    []string
	keys   []ssh.PublicKey
	agents int
	asked  []string
}

// NewSSHSigner returns a fresh ed25519 key.
func NewSSHSigner(t testing.TB) ssh.Signer {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	s, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// ScratchSSH makes the one folder sshconn may use under test, holding config,
// and points the seam at it. known_hosts is that folder's "known_hosts".
func ScratchSSH(t testing.TB, config string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "config"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PORTTY_TEST_SSH_DIR", dir) // sshconn reads it in test binaries only
	return dir
}

// NewSSHKeyFile writes a fresh private key to path and returns its public half.
func NewSSHKeyFile(t testing.TB, path string) ssh.PublicKey {
	t.Helper()
	return NewSSHKeyFileWithPassphrase(t, path, "")
}

// NewSSHKeyFileWithPassphrase is NewSSHKeyFile for a key locked with a
// passphrase; "" = none.
func NewSSHKeyFileWithPassphrase(t testing.TB, path, passphrase string) ssh.PublicKey {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	var block *pem.Block
	if passphrase == "" {
		block, err = ssh.MarshalPrivateKey(priv, "")
	} else {
		block, err = ssh.MarshalPrivateKeyWithPassphrase(priv, "", []byte(passphrase))
	}
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, pem.EncodeToMemory(block), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	return s.PublicKey()
}

// KnownHostsLine is the known_hosts entry that trusts key for this server.
func (s *SSHD) KnownHostsLine(key ssh.PublicKey) string {
	return knownhosts.Line([]string{fmt.Sprintf("127.0.0.1:%d", s.Port)}, key) + "\n"
}

// ScratchLogin starts a server that the alias "box" signs in to with a scratch
// key and a known host key, so no question is asked. It returns the server and
// the scratch folder.
func ScratchLogin(t testing.TB, o SSHDOptions) (*SSHD, string) {
	t.Helper()
	dir := ScratchSSH(t, "")
	key := filepath.Join(dir, "id")
	o.AuthorizedKeys = append(o.AuthorizedKeys, NewSSHKeyFile(t, key))
	s := StartSSHD(t, o)
	for name, text := range map[string]string{
		"config":      s.Alias("box") + "  IdentityFile " + key + "\n",
		"known_hosts": s.KnownHostsLine(s.HostKey),
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return s, dir
}

// SFTPServer is macOS's own SFTP server, for SSHDOptions.SFTP. Its home is dir.
func SFTPServer(dir string) func(io.ReadWriteCloser) {
	return func(c io.ReadWriteCloser) {
		cmd := exec.Command("/usr/libexec/sftp-server", "-e", "-d", dir)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = c, c, io.Discard
		_ = cmd.Run()
	}
}

// StartSSHD serves until the test ends.
func StartSSHD(t testing.TB, o SSHDOptions) *SSHD {
	t.Helper()
	hostKey := NewSSHSigner(t)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &SSHD{Port: l.Addr().(*net.TCPAddr).Port, HostKey: hostKey.PublicKey(), release: make(chan struct{}), pass: o.Password}

	denied := errors.New("denied")
	cfg := &ssh.ServerConfig{
		AuthLogCallback: func(c ssh.ConnMetadata, method string, _ error) {
			s.mu.Lock()
			defer s.mu.Unlock()
			s.user = c.User()
			if method != "none" { // the client's probe for the method list
				s.auths++
			}
		},
	}
	var code func(ssh.ConnMetadata, ssh.KeyboardInteractiveChallenge) (*ssh.Permissions, error)
	if o.Question != "" {
		code = func(_ ssh.ConnMetadata, ask ssh.KeyboardInteractiveChallenge) (*ssh.Permissions, error) {
			a, err := ask("", "", []string{o.Question}, []bool{false})
			if err != nil || len(a) != 1 || a[0] != o.Answer {
				return nil, denied
			}
			return nil, nil
		}
		if !o.PasswordThenCode {
			cfg.KeyboardInteractiveCallback = code
		}
	}
	var password func(ssh.ConnMetadata, []byte) (*ssh.Permissions, error)
	if o.Password != "" {
		password = func(_ ssh.ConnMetadata, p []byte) (*ssh.Permissions, error) {
			s.mu.Lock()
			now := s.pass
			s.mu.Unlock()
			if string(p) != now {
				return nil, denied
			}
			if o.PasswordThenCode {
				return nil, &ssh.PartialSuccessError{Next: ssh.ServerAuthCallbacks{KeyboardInteractiveCallback: code}}
			}
			return nil, nil
		}
	}
	if !o.KeyThenPassword {
		cfg.PasswordCallback = password
	}
	if len(o.AuthorizedKeys) > 0 {
		cfg.PublicKeyCallback = func(_ ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
			s.mu.Lock()
			if !slices.ContainsFunc(s.keys, func(k ssh.PublicKey) bool { return bytes.Equal(k.Marshal(), key.Marshal()) }) {
				s.keys = append(s.keys, key)
			}
			s.mu.Unlock()
			if slices.ContainsFunc(o.AuthorizedKeys, func(k ssh.PublicKey) bool { return bytes.Equal(k.Marshal(), key.Marshal()) }) {
				if o.KeyThenPassword {
					return nil, &ssh.PartialSuccessError{Next: ssh.ServerAuthCallbacks{PasswordCallback: password}}
				}
				return nil, nil
			}
			return nil, denied
		}
	}
	cfg.AddHostKey(hostKey)

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			s.mu.Lock()
			s.conns = append(s.conns, c)
			s.mu.Unlock()
			wg.Add(1)
			go func() {
				defer wg.Done()
				defer c.Close()
				if o.Silent {
					<-s.release
					return
				}
				s.serve(freezable{c, s}, cfg, o)
				s.mu.Lock()
				s.closed++
				s.mu.Unlock()
			}()
		}
	}()
	t.Cleanup(func() {
		_ = l.Close()
		s.Release()
		s.mu.Lock()
		for _, c := range s.conns {
			_ = c.Close()
		}
		s.mu.Unlock()
		wg.Wait()
	})
	return s
}

// SetPassword gives the account another password, as a user does on a real server.
func (s *SSHD) SetPassword(p string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pass = p
}

// Release closes the connections a Silent server holds, and lets the goroutines
// of a frozen one end.
func (s *SSHD) Release() { s.once.Do(func() { close(s.release) }) }

// Freeze makes the server stop reading and writing, as when a cable is pulled:
// nothing is closed, and nothing more arrives, until the server ends.
func (s *SSHD) Freeze() { s.frozen.Store(true) }

// Reset cuts every connection with a TCP reset.
func (s *SSHD) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range s.conns {
		_ = c.(*net.TCPConn).SetLinger(0)
		_ = c.Close()
	}
}

// Accepted counts the TCP connections ever accepted.
func (s *SSHD) Accepted() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.conns)
}

// freezable blocks the server's reads and writes once it is frozen.
type freezable struct {
	net.Conn
	s *SSHD
}

func (c freezable) wait() {
	if c.s.frozen.Load() {
		<-c.s.release
	}
}

// Read waits after reading: a read that was already blocked must not deliver.
func (c freezable) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	c.wait()
	return n, err
}

func (c freezable) Write(p []byte) (int, error) {
	c.wait()
	return c.Conn.Write(p)
}

func (s *SSHD) serve(c net.Conn, cfg *ssh.ServerConfig, o SSHDOptions) {
	conn, chans, reqs, err := ssh.NewServerConn(c, cfg)
	if err != nil {
		return
	}
	defer conn.Close()
	go func() {
		for req := range reqs {
			s.request(req.Type)
			if req.WantReply {
				_ = req.Reply(false, nil)
			}
		}
	}()
	for nc := range chans {
		if nc.ChannelType() != "session" {
			_ = nc.Reject(ssh.UnknownChannelType, "sessions only")
			continue
		}
		ch, requests, err := nc.Accept()
		if err != nil {
			return
		}
		go s.session(c, ch, requests, o)
	}
}

// session answers one session channel.
func (s *SSHD) session(c net.Conn, ch ssh.Channel, requests <-chan *ssh.Request, o SSHDOptions) {
	for req := range requests {
		s.request(req.Type)
		ok, served := true, func() {}
		switch req.Type {
		case "pty-req":
			var p struct {
				Term             string
				Cols, Rows, W, H uint32
				Modes            string
			}
			if ssh.Unmarshal(req.Payload, &p) == nil {
				s.size(p.Cols, p.Rows)
			}
		case "window-change":
			var p struct{ Cols, Rows, W, H uint32 }
			if ssh.Unmarshal(req.Payload, &p) == nil {
				s.size(p.Cols, p.Rows)
			}
		case "auth-agent-req@openssh.com": // refused, but counted
			s.mu.Lock()
			s.agents++
			s.mu.Unlock()
			ok = false
		case "env":
			var p struct{ Name, Value string }
			if ssh.Unmarshal(req.Payload, &p) == nil {
				s.mu.Lock()
				s.env = append(s.env, p.Name+"="+p.Value)
				s.mu.Unlock()
			}
		case "shell":
			s.mu.Lock()
			s.shells = append(s.shells, ch)
			s.mu.Unlock()
			_, _ = io.WriteString(ch, o.Greeting)
			go s.shell(c, ch)
		case "subsystem":
			var p struct{ Name string }
			if ok = ssh.Unmarshal(req.Payload, &p) == nil && p.Name == "sftp" && o.SFTP != nil; ok {
				served = func() {
					o.SFTP(ch)
					_, _ = ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{0}))
					_ = ch.Close()
				}
			}
		default:
			ok = false
		}
		if req.WantReply {
			_ = req.Reply(ok, nil)
		}
		go served()
	}
}

func (s *SSHD) request(kind string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.asked = append(s.asked, kind)
}

func (s *SSHD) shell(c net.Conn, ch ssh.Channel) {
	var line []byte
	b := make([]byte, 1)
	for {
		if _, err := ch.Read(b); err != nil {
			return
		}
		s.mu.Lock()
		s.typed.Write(b)
		s.mu.Unlock()
		if b[0] != '\r' {
			line = append(line, b[0])
			_, _ = ch.Write(b)
			continue
		}
		_, _ = io.WriteString(ch, "\r\n")
		cmd := string(line)
		line = line[:0]
		if cmd == "drop" {
			_ = c.Close()
			return
		}
		if rest, found := strings.CutPrefix(cmd, "exit "); found {
			n, err := strconv.Atoi(rest)
			if err != nil {
				continue
			}
			_, _ = ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{uint32(n)}))
			_ = ch.Close()
			return
		}
	}
}

func (s *SSHD) size(cols, rows uint32) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sizes = append(s.sizes, [2]int{int(cols), int(rows)})
}

// Print writes b to every shell, as a program on the server would.
func (s *SSHD) Print(b string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, ch := range s.shells {
		_, _ = io.WriteString(ch, b)
	}
}

// Closed counts the connections that have ended.
func (s *SSHD) Closed() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closed
}

// Shells counts the shells ever started.
func (s *SSHD) Shells() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.shells)
}

// Typed returns everything that reached a shell.
func (s *SSHD) Typed() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.typed.String()
}

// Sizes returns the window sizes the client reported, oldest first.
func (s *SSHD) Sizes() [][2]int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.sizes)
}

// AuthAttempts counts the sign-in attempts the server saw.
func (s *SSHD) AuthAttempts() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.auths
}

// User is the name the client last signed in as, or tried to.
func (s *SSHD) User() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.user
}

// Env returns the variables the client asked to set, as "NAME=value".
func (s *SSHD) Env() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.env)
}

// OfferedKeys returns each public key the client offered, in the order of the
// first offer. It is filled only when the server has authorized keys.
func (s *SSHD) OfferedKeys() []ssh.PublicKey {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.keys)
}

// AgentRequests counts the client's requests to forward its agent.
func (s *SSHD) AgentRequests() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.agents
}

// Requests are the types of everything the client asked for after signing in,
// oldest first.
func (s *SSHD) Requests() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.asked)
}

// Alias is a config block that names this server.
func (s *SSHD) Alias(name string) string {
	return fmt.Sprintf("Host %s\n  HostName 127.0.0.1\n  Port %d\n  User tester\n", name, s.Port)
}
