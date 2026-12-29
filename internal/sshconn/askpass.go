package sshconn

// ssh's questions, for a saved connection (contract 5). ssh puts each one to a
// helper: this binary, started through a link in the tab's folder. The helper
// only carries it to the supervisor over a socket beside the link; the
// supervisor answers it from the Keychain (signin.go) or asks in the tab.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
	"unicode"

	"golang.org/x/sys/unix"

	"github.com/scottkw/portty/internal/fdpass"
)

// AskpassName is the name the helper is started by, which is how the binary
// knows that it is one.
const AskpassName = "portty-askpass"

const askSocket = "ask.sock" // short: a socket's path holds 103 bytes

// Asker is where a sign-in asks and tells: a tab's terminal, or the dialogs of
// the app.
type Asker interface {
	// Ask returns the answer; false gives the attempt up. It ends with ctx.
	Ask(ctx context.Context, q Question) (answer []byte, ok bool)
	Say(line string)
}

// The kinds of question.
const (
	AskPassword   = SecretPassword
	AskPassphrase = SecretPassphrase
	AskAnswer     = "answer"  // a code, and anything else a server asks
	AskConfirm    = "confirm" // yes or no, asked by ssh
	AskHostKey    = "hostkey" // yes or no to an unknown host
)

// Question is one question of a sign-in.
type Question struct {
	Kind  string
	Text  string // ssh's own words without control characters
	Line  string // why it is asked, for above the field; "" = nothing to say
	Key   string // the key file, for a passphrase
	Other bool   // it can come from a server on the way
}

// terminal asks in the tab. It leaves out Line, which it was told to say before.
type terminal struct{}

func (terminal) Ask(ctx context.Context, q Question) ([]byte, bool) {
	return askTab(ctx, q.Text, q.Kind == AskConfirm || q.Kind == AskHostKey)
}

func (terminal) Say(line string) { fmt.Print(printable(line) + "\r\n") }

// The messages are a contract between builds: after an update an old
// supervisor's ssh starts the new helper. Fields are only added.
type askRequest struct {
	Version int    `json:"version"`
	Prompt  string `json:"prompt"`
	Hint    string `json:"hint"` // SSH_ASKPASS_PROMPT: "", "confirm" or "none"
}

type askReply struct {
	Version  int    `json:"version"`
	Answered bool   `json:"answered"`
	Answer   []byte `json:"answer,omitempty"`
}

// Askpass is the helper: args are its own path and ssh's question. It prints
// the answer, or nothing and exits 1.
func Askpass(args []string) int {
	// Ctrl-C ends ssh, and that ends the question. A helper that died of it first
	// would make ssh send an empty password.
	signal.Ignore(syscall.SIGINT, syscall.SIGQUIT)
	if len(args) == 0 {
		return 1
	}
	c, err := net.Dial("unix", filepath.Join(filepath.Dir(args[0]), askSocket))
	if err != nil {
		return 1
	}
	defer c.Close()
	req := askRequest{Version: 1, Hint: os.Getenv("SSH_ASKPASS_PROMPT")}
	if len(args) > 1 {
		req.Prompt = args[1]
	}
	var reply askReply
	if json.NewEncoder(c).Encode(req) != nil || json.NewDecoder(c).Decode(&reply) != nil || !reply.Answered {
		return 1
	}
	_, _ = os.Stdout.Write(append(reply.Answer, '\n'))
	return 0
}

// listenAskpass makes the helper's link and socket in dir, the tab's 0700
// folder, and returns the link's path.
func listenAskpass(dir string) (net.Listener, string, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, "", err
	}
	link := filepath.Join(dir, AskpassName)
	if err := os.Symlink(exe, link); err != nil {
		return nil, "", err
	}
	l, err := net.Listen("unix", filepath.Join(dir, askSocket))
	return l, link, err
}

// serve takes the helpers' questions until the listener is closed.
func (s *signIn) serve(l net.Listener) {
	defer s.wg.Done()
	for {
		c, err := l.Accept()
		if err != nil {
			return
		}
		s.wg.Add(1)
		go s.handle(c.(*net.UnixConn))
	}
}

func (s *signIn) handle(c *net.UnixConn) {
	defer s.wg.Done()
	defer c.Close()
	if s.app && !s.belowSSH(c) {
		return
	}
	var req askRequest
	_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
	if json.NewDecoder(c).Decode(&req) != nil {
		return
	}
	_ = c.SetReadDeadline(time.Time{})
	ctx, cancel := context.WithCancel(s.ctx)
	defer cancel()
	go func() { // a helper that is gone waits for no answer
		_, _ = io.Copy(io.Discard, c)
		cancel()
	}()
	if req.Hint == "none" { // a notice, such as "touch your security key"
		s.ui.Say(clean(req.Prompt))
		<-ctx.Done()
		return
	}
	reply := askReply{Version: 1}
	reply.Answer, reply.Answered = s.answer(ctx, req, s.fromSSH(c))
	defer clear(reply.Answer)
	_ = json.NewEncoder(c).Encode(reply)
}

// belowSSH reports whether Portty's own program is on c, started by this
// attempt's ssh or by something it started. That is who may ask in the app's
// dialogs, where a question has no tab around it that shows where it is from.
func (s *signIn) belowSSH(c *net.UnixConn) bool {
	pid, ok := s.peer(c)
	if !ok || !isPortty(pid) {
		return false
	}
	for range 10 { // steps: a jump host's ssh, and what a config puts in between
		p, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
		if err != nil {
			return false
		}
		if pid = int(p.Eproc.Ppid); pid == s.sshPID {
			return true
		}
		if pid <= 1 {
			return false
		}
	}
	return false
}

// peer is the process on c, once this attempt's ssh runs.
func (s *signIn) peer(c *net.UnixConn) (int, bool) {
	select {
	case <-s.started:
	case <-s.ctx.Done():
		return 0, false
	}
	pid, err := fdpass.PeerPID(c)
	return pid, err == nil
}

// fromSSH reports whether this attempt's ssh started the helper on c and reads
// its answer. A jump host's ssh is another process, so its questions are not
// this sign-in's.
func (s *signIn) fromSSH(c *net.UnixConn) bool {
	pid, ok := s.peer(c)
	if !ok {
		return false
	}
	helper, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	return err == nil && int(helper.Eproc.Ppid) == s.sshPID && answersTo(pid, s.sshPID)
}

// The two questions a saved password answers. ssh writes "(user@host) " before
// everything a server wrote, so neither can be imitated from the start on.
var (
	sshPasswordQuestion    = regexp.MustCompile(`^[^\s()]+@[^\s()]+'s password: $`)
	serverPasswordQuestion = regexp.MustCompile(`^\([^\s()]+@[^\s()]+\) Password: *$`)
)

// questionKind tells the questions apart. A server's own text has "(user@host) "
// before it, so it can't pass for ssh's. One that isn't this ssh's own is an
// answer to a server on the way, unless it is a plain yes or no.
func questionKind(req askRequest, own bool) (kind, key string) {
	for _, start := range []string{"The authenticity of host ", "Please type 'yes'"} {
		if strings.HasPrefix(req.Prompt, start) {
			return AskHostKey, ""
		}
	}
	if req.Hint == "confirm" || strings.HasPrefix(req.Prompt, "Accept updated hostkeys?") {
		return AskConfirm, ""
	}
	if own && req.Hint == "" {
		if m := passphraseQuestion.FindStringSubmatch(req.Prompt); m != nil {
			return AskPassphrase, m[1]
		}
		if sshPasswordQuestion.MatchString(req.Prompt) || serverPasswordQuestion.MatchString(req.Prompt) {
			return AskPassword, ""
		}
	}
	return AskAnswer, ""
}

// clean is text of ssh without control characters, line breaks kept: a server
// writes part of it.
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if r != '\n' && unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
}

// printable is clean for a terminal in raw mode.
func printable(s string) string { return strings.ReplaceAll(clean(s), "\n", "\r\n") }

// askTab puts a question in the tab and returns the line typed there; false
// when the input ended or ctx did.
func askTab(ctx context.Context, prompt string, echo bool) ([]byte, bool) {
	before, err := unix.IoctlGetTermios(0, unix.TIOCGETA)
	if err != nil {
		return nil, false
	}
	line := *before
	line.Iflag |= unix.ICRNL
	line.Lflag |= unix.ICANON | unix.ISIG | unix.ECHO
	if !echo {
		line.Lflag &^= unix.ECHO
	}
	_ = unix.IoctlSetTermios(0, unix.TIOCSETA, &line)
	defer func() { _ = unix.IoctlSetTermios(0, unix.TIOCSETA, before) }()
	discardInput() // a key typed before the question must not answer it
	fmt.Print(printable(prompt))
	var answer []byte
	ok := readTerminal(ctx, 1024, func(p []byte) bool {
		answer = append(answer, p...)
		return bytes.HasSuffix(p, []byte("\n"))
	})
	if !echo || !ok {
		fmt.Print("\r\n")
	}
	if !ok {
		clear(answer)
		return nil, false
	}
	return bytes.TrimSuffix(answer, []byte("\n")), true
}

// readTerminal hands take what the terminal has, at most size bytes at a time,
// until take has enough, the input ends or ctx does. Nothing stays reading
// afterwards, so the next key goes to whoever reads next.
func readTerminal(ctx context.Context, size int, take func([]byte) bool) bool {
	// macOS's poll doesn't take terminals, so select, with a pipe to wake it.
	r, w, err := os.Pipe()
	if err != nil {
		return false
	}
	defer r.Close()
	defer w.Close()
	stop := context.AfterFunc(ctx, func() { _ = w.Close() })
	defer stop()
	wake := int(r.Fd())
	buf := make([]byte, size)
	defer clear(buf)
	for {
		var ready unix.FdSet
		ready.Set(0)
		ready.Set(wake)
		if _, err := unix.Select(wake+1, &ready, nil, nil, nil); err == unix.EINTR {
			continue
		} else if err != nil || ready.IsSet(wake) {
			return false
		}
		n, err := unix.Read(0, buf)
		if err == unix.EINTR || err == unix.EAGAIN {
			continue
		}
		if err != nil || n == 0 {
			return false
		}
		if take(buf[:n]) {
			return true
		}
	}
}
