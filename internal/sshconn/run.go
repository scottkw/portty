package sshconn

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"sync/atomic"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// RunCommand is the hidden command of portty that supervises one SSH tab.
const RunCommand = "ssh-run"

const (
	sshPath = "/usr/bin/ssh"
	// closingLine keeps ssh's own message readable: a stopped session's tab is
	// removed at once.
	closingLine = "Portty: ssh ended with an error. Press Return to close this tab."
	fread       = 1 // FREAD: TIOCFLUSH discards pending input
)

// Target is what one SSH tab connects to.
type Target struct {
	Host         string // alias or host name
	User         string // "" = the config decides
	Port         int    // 0 = the config decides
	KeyFile      string // absolute path, "" = none chosen
	PasswordOnly bool
	ConnectionID string // "" = a config host: nothing is ever saved or looked up
	Reconnect    bool   // an earlier attempt in this tab had signed in
	NoOffer      bool   // Not Now was pressed in this tab: it is never asked again
}

// Server is the name shown for t: user@host, or host.
func (t Target) Server() string {
	if t.User == "" {
		return t.Host
	}
	return t.User + "@" + t.Host
}

// RunArgs and parseRunArgs are a contract between builds: after an update the
// old daemon can start the new supervisor. Only add flags; never rename or
// remove one.
//
//	ssh-run [--user U] [--port N] [--key PATH] [--password-only] [--connection ID] [--reconnect] [--no-offer] -- HOST
func (t Target) RunArgs() []string {
	args := []string{RunCommand}
	if t.User != "" {
		args = append(args, "--user", t.User)
	}
	if t.Port != 0 {
		args = append(args, "--port", strconv.Itoa(t.Port))
	}
	if t.KeyFile != "" {
		args = append(args, "--key", t.KeyFile)
	}
	if t.PasswordOnly {
		args = append(args, "--password-only")
	}
	if t.ConnectionID != "" {
		args = append(args, "--connection", t.ConnectionID)
	}
	if t.Reconnect {
		args = append(args, "--reconnect")
	}
	if t.NoOffer {
		args = append(args, "--no-offer")
	}
	return append(args, "--", t.Host)
}

// parseRunArgs reads what RunArgs wrote, without the command name.
func parseRunArgs(args []string) (Target, error) {
	var t Target
	for i := 0; i < len(args); i++ {
		flag := args[i]
		switch flag {
		case "--":
			if rest := args[i+1:]; len(rest) == 1 && rest[0] != "" {
				t.Host = rest[0]
				return t, nil
			}
			return Target{}, errors.New("want one host after --")
		case "--password-only":
			t.PasswordOnly = true
		case "--reconnect":
			t.Reconnect = true
		case "--no-offer":
			t.NoOffer = true
		case "--user", "--port", "--key", "--connection":
			if i++; i == len(args) {
				return Target{}, fmt.Errorf("%s needs a value", flag)
			}
			switch flag {
			case "--user":
				t.User = args[i]
			case "--key":
				t.KeyFile = args[i]
			case "--connection":
				t.ConnectionID = args[i]
			default:
				n, err := strconv.Atoi(args[i])
				if err != nil || n < 1 || n > 65535 {
					return Target{}, fmt.Errorf("bad port %q", args[i])
				}
				t.Port = n
			}
		default:
			return Target{}, fmt.Errorf("unknown option %q", flag)
		}
	}
	return Target{}, errors.New("no host")
}

// command builds the ssh process for t and its config file; it starts nothing.
// remove deletes the config once ssh has ended.
func command(t Target) (cmd *exec.Cmd, remove func(), err error) {
	f, err := files()
	if err != nil {
		return nil, nil, err
	}
	wrapper, remove, err := writeWrapper(f)
	if err != nil {
		return nil, nil, err
	}
	args := []string{"-F", wrapper}
	if t.User != "" {
		args = append(args, "-l", t.User)
	}
	if t.Port != 0 {
		args = append(args, "-p", strconv.Itoa(t.Port))
	}
	switch {
	case t.KeyFile != "":
		args = append(args, "-i", t.KeyFile, "-o", "IdentitiesOnly=yes")
	case t.PasswordOnly:
		args = append(args, "-o", "PubkeyAuthentication=no", "-o", "PreferredAuthentications=keyboard-interactive,password")
	}
	cmd = exec.Command(sshPath, append(args, "--", t.Host)...)
	cmd.Env = sshEnv(os.Environ(), f.agentDir)
	return cmd, remove, nil
}

// modeReset undoes what a full-screen program on the server can leave behind:
// the alternate screen, the scroll region, colours, a hidden cursor, mouse and
// focus reporting, bracketed paste, the application keys, line-drawing
// characters, insert mode and no wrap. The cursor is saved first because ?1049l
// restores the saved cursor even on the normal screen, and again around ESC[r,
// which homes it. The character set comes last: restoring the cursor brings the
// saved one back. Nothing is cleared.
const modeReset = "\x1b7\x1b[?1049l" +
	"\x1b7\x1b[r\x1b8" +
	"\x1b[0m\x1b[?25h\x1b[?1000;1002;1003;1006;1004;2004l\x1b[?1l\x1b>" +
	"\x0f\x1b(B\x1b[4l\x1b[?7h"

// Run supervises one ssh for the arguments after "ssh-run" and returns the
// exit status. ssh shares the terminal and the process group, so its prompts,
// resizes and signals need no help; of its output Portty reads only the error
// lines.
//
// A failure is held on screen until Return: the app removes a stopped session,
// and its message would go with it. After a lost link Return starts the next
// attempt instead (link.go).
func Run(args []string, service Service) int {
	saved, err := unix.IoctlGetTermios(0, unix.TIOCGETA)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Portty: "+RunCommand+" needs a terminal.")
		return 2
	}
	// Caught and dropped, never ignored: ssh would inherit "ignored".
	interrupt := make(chan os.Signal, 1)
	signal.Notify(interrupt, syscall.SIGINT, syscall.SIGQUIT)
	stop := make(chan os.Signal, 1) // the session is being ended
	signal.Notify(stop, syscall.SIGHUP, syscall.SIGTERM)
	signedIn := make(chan os.Signal, 1) // sent by ssh's LocalCommand
	signal.Notify(signedIn, syscall.SIGUSR2)
	wake := make(chan os.Signal, 1) // a viewer pressed Reconnect
	// Ignored before it is caught, so Go records "ignored" as what was there
	// before. Without that, a signal that meets restart's Ignore is re-raised by
	// Go with its default action, which ends the tab.
	signal.Ignore(syscall.SIGUSR1)
	signal.Notify(wake, syscall.SIGUSR1)
	// The handlers are in place: the signal keys restart switched off come back.
	saved.Lflag |= unix.ISIG
	_ = unix.IoctlSetTermios(0, unix.TIOCSETA, saved)

	said := &errOut{out: os.Stderr, marked: make(chan struct{})}
	links := newReporter(service)
	var code int
	var in, stopped bool
	var notNow atomic.Bool // Not Now was pressed in this tab
	t, err := parseRunArgs(args)
	if err == nil {
		notNow.Store(t.NoOffer)
		code, in, stopped, err = connect(t, &notNow, said, service, links, stop, interrupt, signedIn)
		t.NoOffer = notNow.Load() // the next attempt is told
	}
	switch {
	case stopped:
		return 255
	case err != nil: // ssh never ran
		// Not at a reconnect: the error can name a path, browsers see the tab,
		// and the line below says what to do.
		if !t.Reconnect {
			fmt.Printf("Portty: %v.\r\n", err)
		}
	case code >= 0 && code < 255: // -1 is death by signal
		if len(said.held) > 0 {
			fmt.Print(modeReset + string(said.held))
		}
		return code
	}
	switch {
	case in && code == 255 && said.lost:
		reconnect(saved, stop, wake, links, t, said.held, lostLine)
	case t.Reconnect && !in:
		reconnect(saved, stop, wake, links, t, said.held, retryLine)
	default:
		wait(saved, stop, nil, said.held, closingLine, pressedReturn, nil)
	}
	return 255
}

// connect runs ssh for t until it ends and returns its exit status and whether
// the sign-in worked, or stopped when a signal ended the session.
func connect(t Target, notNow *atomic.Bool, said *errOut, service Service, links *reporter, stop, interrupt, signedIn <-chan os.Signal) (code int, in, stopped bool, err error) {
	line := "Connecting to " + t.Server()
	if t.Port != 0 && t.Port != 22 {
		line += " port " + strconv.Itoa(t.Port)
	}
	fmt.Println(line + "…")

	cmd, remove, err := command(t)
	if err != nil {
		return 0, false, false, err
	}
	defer remove()

	// Before the connect: what the config would do to host keys. A config ssh
	// can't evaluate is one Portty can't check, so nothing connects.
	ctx, unwatch := signal.NotifyContext(context.Background(), syscall.SIGHUP, syscall.SIGTERM)
	overrides, own, err := knownHostsOverrides(ctx, t, cmd.Args[2]) // [1] is -F
	ended := ctx.Err() != nil
	unwatch()
	var no rejected
	switch {
	case ended:
		return 0, false, true, nil
	case errors.As(err, &no):
		_, _ = os.Stderr.Write(no.said)
		return 255, false, false, nil
	case err != nil:
		return 0, false, false, err
	case len(interrupt) > 0: // Ctrl-C while ssh -G ran
		return 255, false, false, nil
	}
	if len(overrides) > 0 {
		f, err := files()
		if err != nil {
			return 0, false, false, err
		}
		if err := os.WriteFile(cmd.Args[2], []byte(configText(f, overrides)), 0o600); err != nil {
			return 0, false, false, fmt.Errorf("write the ssh config: %w", err)
		}
	}

	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, said
	var ask *signIn // saved connections only (contract 5)
	if askpassWanted(t) {
		if ask = newSignIn(t, own, filepath.Dir(cmd.Args[2]), notNow); ask != nil {
			defer ask.end()
			cmd.Env = append(cmd.Env, ask.env()...)
			if !t.PasswordOnly {
				// Options go after -F <file>, so before -i with the key file.
				cmd.Args = slices.Insert(cmd.Args, 3, ask.useSavedKey(filepath.Dir(cmd.Args[2]), own.identities)...)
				if offer, _ := savedOffer(t.ConnectionID); offer == OfferKey && !t.NoOffer {
					said.names = true
					cmd.Args = slices.Insert(cmd.Args, 3, nameKeyOptions...)
				}
			}
		}
	}
	cmd.Args = slices.Insert(cmd.Args, 3, linkOptions(own, said.names)...)
	// Without its file a connection got this far because a key is saved for it:
	// ssh must neither warn about the path nor try its default keys instead.
	if i := slices.Index(cmd.Args, t.KeyFile); t.KeyFile != "" && i > 0 {
		if _, ok := FindKey(t.KeyFile); !ok {
			cmd.Args[i-1], cmd.Args[i] = "-o", "IdentityFile=none"
		}
	}
	cmd.WaitDelay = time.Second // a leftover child can hold the pipe open
	if t.Reconnect {
		// Said again here: an older build's supervisor came this way without it.
		if !links.confirm(LinkReport{State: LinkConnecting, Server: t.Server()}, stop) {
			return 0, false, true, nil
		}
		// Another viewer may press Return before the connecting state gets there;
		// nothing typed for the lost shell reaches this one.
		time.Sleep(lateReturn)
		discardInput()
	}
	if err := cmd.Start(); err != nil {
		return 0, false, false, fmt.Errorf("can't start ssh: %w", err)
	}
	if ask != nil {
		ask.running(cmd.Process.Pid)
	}
	done := make(chan struct{})
	go func() {
		_ = cmd.Wait() // the status is read from ProcessState
		close(done)
	}()
	for {
		select {
		case sig := <-stop:
			// ssh usually got it with the group; a signal to this process alone
			// is passed on, so ssh never outlives its tab.
			_ = cmd.Process.Signal(sig)
			<-done
			return 0, false, true, nil
		case <-interrupt:
			// Ctrl-C at a question of Portty's ends ssh, as at one of ssh's own.
			if ask != nil && ask.isAsking() {
				_ = cmd.Process.Signal(syscall.SIGTERM)
			}
		case <-signedIn:
			in = true
			links.send(LinkReport{State: LinkUp})
			if ask != nil {
				ask.signedIn(service, said.acceptedBy(cmd.Process.Pid))
			}
		case <-done:
			if ask != nil && !in && said.denied {
				ask.keyRefused()
			}
			if !in && said.noRoute {
				fmt.Print(localNetworkLine + "\r\n")
			}
			return cmd.ProcessState.ExitCode(), in || len(signedIn) > 0, false, nil
		}
	}
}

// wait puts the terminal back, writes what ssh said and then line under the
// last output, calls shown, and reports whether take took a key or wake fired;
// false is the end of input, SIGHUP or SIGTERM.
func wait(saved *unix.Termios, stop, wake <-chan os.Signal, said []byte, line string, take func([]byte) bool, shown func()) bool {
	// ssh may have died in raw mode: back to the modes it found, without echo
	// or line editing.
	quiet := *saved
	quiet.Lflag &^= unix.ECHO | unix.ICANON
	quiet.Cc[unix.VMIN], quiet.Cc[unix.VTIME] = 1, 0
	_ = unix.IoctlSetTermios(0, unix.TIOCSETA, &quiet)
	// Neither a press nor a key from before the line was shown may answer it.
	select {
	case <-wake:
	default:
	}
	discardInput()
	fmt.Print(modeReset + string(said) + "\r\n" + line + "\r\n")
	if shown != nil {
		shown()
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var woken atomic.Bool
	go func() {
		select {
		case <-stop:
		case <-wake: // never for a nil channel
			woken.Store(true)
		case <-ctx.Done():
		}
		cancel()
	}()
	return readTerminal(ctx, 1, take) || woken.Load()
}

func pressedReturn(b []byte) bool { return b[0] == '\r' || b[0] == '\n' }

// lateReturn is how long a reconnect waits for a Return typed at the lost line.
const lateReturn = 250 * time.Millisecond

// discardInput drops what was typed and not yet read.
func discardInput() { _ = unix.IoctlSetPointerInt(0, unix.TIOCFLUSH, fread) }
