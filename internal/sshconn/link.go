package sshconn

// A lost link (SSHT-06, SSHT-07): how it is told from every other end, what the
// daemon is told about it, and the next attempt. One process image runs one
// attempt. For the next one the supervisor replaces itself with the Portty on
// disk: same process id and terminal, but the code of the build that is
// installed now.

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/netip"
	"os"
	"os/signal"
	"regexp"
	"strconv"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// The link states every viewer is told; "" is unknown.
const (
	LinkUp         = "up"
	LinkLost       = "lost"
	LinkConnecting = "connecting"
	LinkGone       = "gone" // lost, and this tab can't reconnect
)

// LinkReport is what a supervisor tells its daemon.
type LinkReport struct {
	State  string `json:"state"`
	Server string `json:"server,omitempty"` // with connecting: what is being connected to now
	// Identity is user@host:port as ssh evaluates them, once it has: with up, and
	// with the connecting that is confirmed right before ssh starts. A share ends
	// when it changes.
	Identity string `json:"identity,omitempty"`
}

// reporter tells the daemon the link state. One goroutine sends, always the
// newest, so a state that is sent late can't overwrite a newer one.
type reporter struct {
	mu      sync.Mutex
	newest  LinkReport
	waiting []chan struct{} // closed once newest, or a later one, is done with
	more    chan struct{}
}

func newReporter(service Service) *reporter {
	r := &reporter{more: make(chan struct{}, 1)}
	go func() {
		for range r.more {
			r.mu.Lock()
			report, waiting := r.newest, r.waiting
			r.waiting = nil
			r.mu.Unlock()
			if len(waiting) == 0 {
				continue
			}
			// An error is a daemon without the route, or none at all: the tab says
			// nothing about it, and Return works without any state.
			if service != nil {
				_ = service.ReportLink(context.Background(), report)
			}
			for _, done := range waiting {
				close(done)
			}
		}
	}()
	return r
}

// send queues report. The channel closes when the daemon has answered it or a
// later one, or it was given up.
func (r *reporter) send(report LinkReport) <-chan struct{} {
	done := make(chan struct{})
	r.mu.Lock()
	r.newest = report
	r.waiting = append(r.waiting, done)
	r.mu.Unlock()
	select {
	case r.more <- struct{}{}:
	default:
	}
	return done
}

// confirm sends report and waits for it; false when the session is being ended.
func (r *reporter) confirm(report LinkReport, stop <-chan os.Signal) bool {
	select {
	case <-r.send(report):
		return true
	case <-stop:
		return false
	}
}

const (
	lostLine  = "Portty: connection lost. Press Return to reconnect."
	retryLine = "Portty: couldn't reconnect. Press Return to try again."
	startLine = "Portty: couldn't start the connection. Press Return to try again."
)

// ssh's lines about a lost link. Only its fixed words count, never the host:
// behind a jump host or proxy it prints "UNKNOWN port 65535". Some can also
// come before sign-in, where they mean nothing lost. "Unmeasured" ones were
// read in macOS's ssh but no run here has produced them.
var lossLines = []*regexp.Regexp{
	regexp.MustCompile(`^Timeout, server .+ not responding\.$`),      // measured
	regexp.MustCompile(`^Connection to .+ closed by remote host\.$`), // measured
	regexp.MustCompile(`^Read from remote host .+: `),                // measured
	regexp.MustCompile(`^client_loop: send disconnect: `),            // measured
	regexp.MustCompile(`^Connection reset by .+ port \d+$`),          // unmeasured
	regexp.MustCompile(`^Connection closed by .+ port \d+$`),         // unmeasured
	regexp.MustCompile(`^Connection to .+ port \d+ timed out$`),      // unmeasured
	regexp.MustCompile(`^Disconnected from .+ port \d+$`),            // unmeasured
	// Measured with two prefixes, when ssh's own write fails first.
	regexp.MustCompile(`^(?:[A-Za-z0-9_]+: )+Connection to .+ port \d+: `),
}

// deniedLine is ssh giving up because the server took none of what it offered.
var deniedLine = regexp.MustCompile(`: Permission denied \(|: Too many authentication failures$`)

// noRouteLine is ssh's failure when macOS keeps Portty off the local network,
// among other causes. A jump host's ssh writes it too, for the jump host.
var noRouteLine = regexp.MustCompile(`^ssh: connect to host (\S+) port \d+: No route to host$`)

const localNetworkLine = "Portty: if this server is on the same local network, check System Settings, Privacy & Security, Local Network on the Mac running this tab."

// maybeLocal is false only for an address that is not on a private network. A
// name can't be judged without looking it up, so it counts; the line says "if".
func maybeLocal(host string) bool {
	addr, err := netip.ParseAddr(host)
	return err != nil || addr.IsPrivate() || addr.IsLinkLocalUnicast()
}

// endLines also end a session that lost nothing, so they are no sign of a loss:
// ssh's goodbye, and the server's own reason for one.
var endLines = regexp.MustCompile(`^(Connection to .+ closed\.$|Received disconnect from )`)

// maxLine bounds what is kept of one line to judge it; none of ssh's is longer.
const maxLine = 1024

// errOut passes ssh's error output on, holding back what it says about the end
// until ssh has ended: the terminal's modes are reset first, or a full-screen
// program's screen would take the reason with it.
type errOut struct {
	out  io.Writer
	line []byte // the unfinished line, which is already on screen
	held tail
	lost bool // ssh reported a lost link

	denied  bool // ssh reported that the server let nothing in
	noRoute bool // ssh found no route to a server that may be on the local network

	// Set when ssh is asked to name the accepted key (key.go): those lines and
	// the mark after the sign-in stay out of the tab. marked is closed at the
	// mark, by when every line before it has been read.
	names    bool
	marked   chan struct{}
	mu       sync.Mutex
	accepted acceptedKey // the last one named
}

// signedInMark is what linkOptions make ssh write to its error output once the
// sign-in has worked.
const signedInMark = "portty-signed-in"

// keyLine takes a line that names the accepted key, or the mark.
func (e *errOut) keyLine(line []byte) bool {
	if string(line) == signedInMark {
		select {
		case <-e.marked:
		default:
			close(e.marked)
		}
		return true
	}
	if !keyLines.Match(line) {
		return false
	}
	if key, ok := parseAccepted(line); ok {
		e.mu.Lock()
		e.accepted = key
		e.mu.Unlock()
	}
	return true
}

// acceptedBy is the last key the ssh with pid named before its sign-in mark.
func (e *errOut) acceptedBy(pid int) acceptedKey {
	if !e.names {
		return acceptedKey{}
	}
	select {
	case <-e.marked:
	case <-time.After(time.Second):
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.accepted.pid != pid { // a jump host's ssh writes here too
		return acceptedKey{}
	}
	return e.accepted
}

// Write never fails: an error would stop the copy and break ssh's pipe.
func (e *errOut) Write(p []byte) (int, error) {
	n := len(p)
	for len(p) > 0 {
		i := bytes.IndexByte(p, '\n')
		if i < 0 { // not ssh's: it writes whole lines, and a question must show
			_, _ = e.out.Write(p)
			e.line = append(e.line, p[:min(len(p), maxLine-len(e.line))]...)
			break
		}
		chunk := p[:i+1]
		p = p[i+1:]
		shown := len(e.line) > 0
		text := bytes.TrimRight(append(e.line, chunk[:min(len(chunk), maxLine)]...), "\r\n")
		e.line = e.line[:0]
		if e.names && !shown && e.keyLine(text) {
			continue
		}
		loss := isLoss(text)
		e.lost = e.lost || loss
		e.denied = e.denied || deniedLine.Match(text)
		if m := noRouteLine.FindSubmatch(text); m != nil {
			e.noRoute = maybeLocal(string(m[1]))
		}
		if !shown && (loss || endLines.Match(text)) {
			_, _ = e.held.Write(chunk)
		} else {
			_, _ = e.out.Write(chunk)
		}
	}
	return n, nil
}

func isLoss(line []byte) bool {
	for _, l := range lossLines {
		if l.Match(line) {
			return true
		}
	}
	return false
}

// linkOptions make ssh send this process SIGUSR2 once the sign-in has worked,
// and keep it saying why a link ended. On the command line, so a jump host's ssh
// gets none of it; the user's own LocalCommand, which this replaces, runs after
// Portty's.
func linkOptions(own hostConfig, mark bool) []string {
	command := "/bin/kill -USR2 " + strconv.Itoa(os.Getpid())
	if mark { // through sh: $SHELL may not know >&2
		command = "/bin/sh -c 'echo " + signedInMark + " >&2'; " + command
	}
	if own.localCommand != "" {
		command += "; " + own.localCommand
	}
	return append([]string{"-o", "PermitLocalCommand=yes", "-o", "LocalCommand=" + command}, logOptions(own)...)
}

// logOptions keep ssh saying why it ends.
func logOptions(own hostConfig) []string {
	switch own.logLevel {
	case "QUIET", "FATAL", "ERROR": // these hide the line about a timeout
		return []string{"-o", "LogLevel=INFO"}
	}
	return nil
}

var errEnded = errors.New("the session is being ended")

// reconnect waits under line and, at Return or a viewer's press (wake), starts
// the next attempt for t. It returns only when the tab is ended. A tab that
// can't reconnect stays: its history is not another viewer's to discard.
func reconnect(saved *unix.Termios, stop <-chan os.Signal, wake chan os.Signal, links *reporter, t Target, said []byte, line string) {
	state := LinkLost
	// After the line, so any press answers a state its viewer has seen.
	report := func() { links.send(LinkReport{State: state}) }
	take := pressedReturn
	for wait(saved, stop, wake, said, line, take, report) {
		err := restart(saved, stop, links, t)
		if errors.Is(err, errEnded) {
			return
		}
		signal.Notify(wake, syscall.SIGUSR1) // restart ignores it for the exec
		// The error itself isn't shown: it names a path, and browsers see the tab.
		said = nil
		line, state = refusal(err, t.Host)
		if state == LinkGone {
			wake, take = nil, func([]byte) bool { return false }
		}
	}
}

// restart replaces this process with the supervisor of the next attempt, for
// the connection as it is saved now. It returns only if that can't be done.
func restart(saved *unix.Termios, stop <-chan os.Signal, links *reporter, t Target) error {
	dir, err := catalogDir()
	if err != nil {
		return err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	if t, err = t.again(dir, home); err != nil {
		return err
	}
	t.Reconnect = true
	exe, err := os.Executable() // the path the kernel gave at start
	if err != nil {
		return err
	}
	// Confirmed by the daemon before anything typed is dropped: from here on no
	// viewer has a button, and a second Return never reaches the new shell.
	if !links.confirm(LinkReport{State: LinkConnecting, Server: t.Server()}, stop) {
		return errEnded
	}
	discardInput()
	// A press that lost against a typed Return may send its signal now, and the
	// new image has no handler for a moment: ignored carries over until Go's own
	// is there.
	signal.Ignore(syscall.SIGUSR1)
	// The new image has no signal handlers for a moment, and Ctrl-C or Ctrl-\
	// would end it with the tab's history: no signal keys until Run has them.
	modes := *saved
	modes.Lflag &^= unix.ISIG
	_ = unix.IoctlSetTermios(0, unix.TIOCSETA, &modes)
	return syscall.Exec(exe, append([]string{exe}, t.RunArgs()...), os.Environ())
}
