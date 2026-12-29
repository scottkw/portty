package sshconn

// One ssh that carries SFTP for a tab of the app. It has no terminal: questions
// go to the app's dialogs, ssh's own words are kept for the pane, and its input
// and output are the subsystem's stream.

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

// Why an SFTP connection ended.
const (
	SFTPHostKey   = "hostkey"   // the server, or one on the way, has another key than the known one
	SFTPSavedKey  = "saved_key" // the server didn't take the saved key, nor anything else
	SFTPNoSFTP    = "no_sftp"   // signed in, but no SFTP came
	SFTPFailed    = "failed"
	SFTPCancelled = "cancelled"
)

// SFTPError is why there is no SFTP connection, or none any more.
type SFTPError struct {
	Kind string
	Said string // ssh's own text without control characters, at most 16 KB
}

func (e SFTPError) Error() string { return "SFTP: " + e.Kind }

const (
	maxSaid = 16 << 10
	// stopGrace is how long ssh, and what it started, get to end by themselves:
	// Close is to return within 2 s.
	stopGrace = 1500 * time.Millisecond
)

// sftpOptions keep a server away from this Mac, and the stream clean, whatever
// the config says. ClearAllForwardings covers ports and tunnels.
var sftpOptions = []string{
	"-o", "ForwardAgent=no", "-o", "ForwardX11=no", "-o", "ClearAllForwardings=yes",
	"-o", "PermitLocalCommand=no", "-o", "RemoteCommand=none", "-o", "RequestTTY=no",
}

// SFTP is one running ssh.
type SFTP struct {
	cmd      *exec.Cmd
	ask      *signIn
	user     string
	identity string
	in, out  *os.File // ssh's input and output, our ends
	said     *errOut
	tail     *tail
	stop     sync.Once
	done     chan struct{} // closed when ssh, all it started and its folder are gone

	mu        sync.Mutex
	head      []byte // the first bytes of the stream, up to a packet's type
	closed    bool   // Close was called
	cancelled bool   // the user gave up
	over      bool   // ssh has ended, and what was typed is being forgotten
	err       SFTPError
}

// StartSFTP starts ssh for t. It returns before the sign-in: that has worked
// once the server's first packet can be read. ctx ends the connection. An error
// is an SFTPError.
func StartSFTP(ctx context.Context, t Target, ui Asker) (*SFTP, error) {
	a, err := prepare(ctx, t, ui, true, new(atomic.Bool), func() bool { return false })
	var no rejected
	switch {
	case ctx.Err() != nil && err != nil:
		return nil, SFTPError{Kind: SFTPCancelled}
	case errors.As(err, &no):
		return nil, SFTPError{SFTPFailed, readable(no.said)}
	case err != nil:
		return nil, SFTPError{SFTPFailed, err.Error()}
	case a.ask == nil: // it could ask nothing
		a.cleanup()
		return nil, SFTPError{SFTPFailed, "Portty couldn't get ready to pass on ssh's questions."}
	}
	s := &SFTP{cmd: a.cmd, ask: a.ask, user: a.own.user, identity: a.own.user + "@" + a.own.hostName + ":" + a.own.port, tail: &tail{}, done: make(chan struct{})}
	s.said = &errOut{out: s.tail, names: a.names, marked: make(chan struct{})}
	s.ask.refused = s.cancel

	args := slices.Insert(s.cmd.Args, 3, append(slices.Clone(sftpOptions), logOptions(a.own)...)...)
	// The last two are -- and the host.
	args = slices.Insert(args, len(args)-2, "-s")
	s.cmd.Args = append(args, "sftp")
	s.cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := s.start(a.cleanup); err != nil {
		a.cleanup()
		return nil, SFTPError{SFTPFailed, "can't start ssh: " + err.Error()}
	}
	context.AfterFunc(ctx, s.cancel)
	return s, nil
}

// start runs ssh on three pipes of its own.
func (s *SFTP) start(cleanup func()) (err error) {
	var files []*os.File
	pipe := func() (r, w *os.File) {
		if err == nil {
			if r, w, err = os.Pipe(); err == nil {
				files = append(files, r, w)
			}
		}
		return r, w
	}
	in, inW := pipe()
	outR, out := pipe()
	errR, errW := pipe()
	if err == nil {
		s.cmd.Stdin, s.cmd.Stdout, s.cmd.Stderr = in, out, errW
		err = s.cmd.Start()
	}
	if err != nil {
		for _, f := range files {
			_ = f.Close()
		}
		return err
	}
	for _, f := range []*os.File{in, out, errW} {
		_ = f.Close()
	}
	s.in, s.out = inW, outR
	s.ask.running(s.cmd.Process.Pid)
	go s.wait(errR, cleanup)
	return nil
}

// wait sees ssh to its end, finds out why it ended and clears up.
func (s *SFTP) wait(errR *os.File, cleanup func()) {
	copied := make(chan struct{})
	go func() {
		defer close(copied)
		_, _ = io.Copy(s.said, errR)
	}()
	_ = s.cmd.Wait() // the status is read from ProcessState

	// A helper with an open question, or a program of the config, may be left.
	s.signal(syscall.SIGTERM)
	for end := time.Now().Add(stopGrace); syscall.Kill(-s.cmd.Process.Pid, 0) == nil; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			s.signal(syscall.SIGKILL)
			break
		}
	}
	// One that left the group can hold the pipes open: what is in them can still
	// be read for a moment.
	soon := time.Now().Add(500 * time.Millisecond)
	_ = errR.SetReadDeadline(soon)
	_ = s.out.SetReadDeadline(soon)
	<-copied
	_ = errR.Close()

	refused := s.said.denied && s.ask.savedKeyRefused()
	s.mu.Lock()
	s.over = true
	s.mu.Unlock()
	cleanup()
	s.mu.Lock()
	s.err = s.reason(s.cmd.ProcessState.ExitCode(), refused)
	s.mu.Unlock()
	close(s.done)
}

var (
	noSubsystemLine = regexp.MustCompile(`(?m)^subsystem request failed on channel \d+$`)
	changedKeyLine  = regexp.MustCompile(`REMOTE HOST IDENTIFICATION HAS CHANGED`)
)

// reason says why it ended; the caller holds mu.
func (s *SFTP) reason(status int, savedKeyRefused bool) SFTPError {
	said := readable(append(slices.Clone(*s.tail), s.said.held...))
	version := len(s.head) == packetHead && s.head[0] == 0 && s.head[4] == versionPacket
	// Signed in: the server sent something, or its status, or refused only SFTP.
	// ssh's own failures are all 255; below 0 it was ended by a signal.
	signedIn := len(s.head) > 0 || !s.closed && status >= 0 && status < 255 || noSubsystemLine.MatchString(said)
	switch {
	case s.cancelled:
		return SFTPError{SFTPCancelled, said}
	case signedIn && !version:
		return SFTPError{SFTPNoSFTP, said}
	case !signedIn && s.closed:
		return SFTPError{SFTPCancelled, said}
	case !signedIn && changedKeyLine.MatchString(said):
		return SFTPError{SFTPHostKey, said}
	case !signedIn && savedKeyRefused:
		return SFTPError{SFTPSavedKey, said}
	}
	return SFTPError{SFTPFailed, said}
}

// An SFTP packet starts with its length in 4 bytes and its type; the server's
// first is its version.
const packetHead, versionPacket = 5, 2

// Read reads the subsystem's output. Its first byte ends the sign-in, and with
// it the way to ask a question. The end of the stream is told once ssh has ended
// too, so that Err knows its own reason and a Close can't be taken for it.
func (s *SFTP) Read(p []byte) (int, error) {
	n, err := s.out.Read(p)
	s.mu.Lock()
	first := n > 0 && len(s.head) == 0
	if len(s.head) < packetHead {
		s.head = append(s.head, p[:min(n, packetHead-len(s.head))]...)
	}
	s.mu.Unlock()
	if first {
		_ = s.ask.l.Close()
		if s.ask.stopKey != nil {
			s.ask.stopKey()
		}
		if s.ask.id == "" { // nothing is ever saved for a host of the ssh config
			s.ask.signedIn(nil, acceptedKey{}) // forgets what was typed
		}
	}
	if err == io.EOF {
		select {
		case <-s.done:
		case <-time.After(stopGrace):
		}
	}
	return n, err
}

// SignedIn says, once, that the sign-in was good for something: service is asked
// whether to save what was typed for it, unless notNow is set, and Not Now sets
// it. What was typed is kept until then, or until ssh ends. It doesn't block.
func (s *SFTP) SignedIn(service Service, notNow *atomic.Bool) {
	go func() {
		key := s.said.acceptedBy(s.cmd.Process.Pid)
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.over {
			return
		}
		s.ask.notNow = notNow
		s.ask.signedIn(service, key)
	}()
}

// Write writes to the subsystem. Close ends one that hangs.
func (s *SFTP) Write(p []byte) (int, error) { return s.in.Write(p) }

// Close ends ssh and everything it started, and returns within 2 seconds.
func (s *SFTP) Close() error {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
	s.end()
	<-s.done
	_ = s.in.Close()
	_ = s.out.Close()
	return nil
}

// Err is why the connection ended; it waits until it has.
func (s *SFTP) Err() SFTPError {
	<-s.done
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.err
}

// User is the name ssh signs in with.
func (s *SFTP) User() string { return s.user }

// Identity is the server and the user as ssh evaluates them: user@host:port.
func (s *SFTP) Identity() string { return s.identity }

// cancel gives the attempt up for the user.
func (s *SFTP) cancel() {
	s.mu.Lock()
	s.cancelled = true
	s.mu.Unlock()
	s.end()
}

// end makes ssh end; wait does the rest.
func (s *SFTP) end() {
	s.stop.Do(func() {
		select {
		case <-s.done: // its process number may be another's by now
			return
		default:
		}
		// ssh before its helper: with only that gone it would send an empty answer.
		_ = s.cmd.Process.Signal(syscall.SIGTERM)
		s.signal(syscall.SIGTERM)
		time.AfterFunc(stopGrace, func() {
			select {
			case <-s.done:
			default:
				s.signal(syscall.SIGKILL)
			}
		})
	})
}

// signal reaches ssh and what it started: they are one process group.
func (s *SFTP) signal(sig syscall.Signal) { _ = syscall.Kill(-s.cmd.Process.Pid, sig) }

// tail keeps the last maxSaid bytes written to it.
type tail []byte

func (t *tail) Write(p []byte) (int, error) {
	*t = append(*t, p...)
	*t = (*t)[max(0, len(*t)-maxSaid):]
	return len(p), nil
}

// readable is what ssh said, for the pane.
func readable(said []byte) string {
	text := strings.TrimSpace(clean(string(said)))
	return strings.ToValidUTF8(text[max(0, len(text)-maxSaid):], "")
}
