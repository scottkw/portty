package sshconn

// A lost link (SSHT-06, SSHT-07): how it is told from every other end, and the
// next attempt. One process image runs one attempt. For the next one the
// supervisor replaces itself with the Portty on disk: same process id and
// terminal, but the code of the build that is installed now.

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"syscall"

	"golang.org/x/sys/unix"
)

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
	regexp.MustCompile(`^Timeout, server .+ not responding\.$`),       // measured
	regexp.MustCompile(`^Connection to .+ closed by remote host\.$`),  // measured
	regexp.MustCompile(`^Read from remote host .+: `),                 // measured
	regexp.MustCompile(`^client_loop: send disconnect: `),             // measured
	regexp.MustCompile(`^Connection reset by .+ port \d+$`),           // unmeasured
	regexp.MustCompile(`^Connection closed by .+ port \d+$`),          // unmeasured
	regexp.MustCompile(`^Connection to .+ port \d+ timed out$`),       // unmeasured
	regexp.MustCompile(`^Disconnected from .+ port \d+$`),             // unmeasured
	regexp.MustCompile(`^[A-Za-z0-9_]+: Connection to .+ port \d+: `), // unmeasured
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
	held []byte
	lost bool // ssh reported a lost link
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
		loss := isLoss(text)
		e.lost = e.lost || loss
		if !shown && (loss || endLines.Match(text)) {
			e.held = append(e.held, chunk...)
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
func linkOptions(own hostConfig) []string {
	command := "/bin/kill -USR2 " + strconv.Itoa(os.Getpid())
	if own.localCommand != "" {
		command += "; " + own.localCommand
	}
	options := []string{"-o", "PermitLocalCommand=yes", "-o", "LocalCommand=" + command}
	switch own.logLevel {
	case "QUIET", "FATAL", "ERROR": // these hide the line about a timeout
		options = append(options, "-o", "LogLevel=INFO")
	}
	return options
}

// reconnect waits under line and at Return starts the next attempt for t. It
// returns only when the tab is ended.
func reconnect(saved *unix.Termios, stop <-chan os.Signal, t Target, said []byte, line string) {
	for wait(saved, stop, said, line) {
		// The error isn't shown: it names a path, and browsers see the tab.
		_ = restart(saved, t)
		said, line = nil, startLine
	}
}

// restart replaces this process with the supervisor of the next attempt, for
// the connection as it is saved now. It returns only if that can't be done.
func restart(saved *unix.Termios, t Target) error {
	if t.ConnectionID != "" {
		base, err := os.UserConfigDir()
		if err != nil {
			return err
		}
		if t, _, err = SavedTarget(filepath.Join(base, "portty"), t.ConnectionID); err != nil {
			return err
		}
	}
	t.Reconnect = true
	exe, err := os.Executable() // the path the kernel gave at start
	if err != nil {
		return err
	}
	// The new image has no signal handlers for a moment, and Ctrl-C or Ctrl-\
	// would end it with the tab's history: no signal keys until Run has them.
	modes := *saved
	modes.Lflag &^= unix.ISIG
	_ = unix.IoctlSetTermios(0, unix.TIOCSETA, &modes)
	discardInput()
	return syscall.Exec(exe, append([]string{exe}, t.RunArgs()...), os.Environ())
}
