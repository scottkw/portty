package sshconn

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"syscall"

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
//	ssh-run [--user U] [--port N] [--key PATH] [--password-only] -- HOST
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
		case "--user", "--port", "--key":
			if i++; i == len(args) {
				return Target{}, fmt.Errorf("%s needs a value", flag)
			}
			switch flag {
			case "--user":
				t.User = args[i]
			case "--key":
				t.KeyFile = args[i]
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
// resizes and signals need no help; Portty reads none of its output.
//
// A failure is held on screen until Return: the app removes a stopped session,
// and its message would go with it.
func Run(args []string) int {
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

	code, stopped, err := connect(args, stop, interrupt)
	switch {
	case stopped:
		return 255
	case err != nil: // ssh never ran
		fmt.Printf("Portty: %v.\r\n", err)
	case code >= 0 && code < 255: // -1 is death by signal
		return code
	}
	hold(saved, stop)
	return 255
}

// connect runs ssh for args until it ends and returns its exit status, or
// stopped when a signal ended the session.
func connect(args []string, stop, interrupt <-chan os.Signal) (code int, stopped bool, err error) {
	t, err := parseRunArgs(args)
	if err != nil {
		return 0, false, err
	}
	line := "Connecting to " + t.Server()
	if t.Port != 0 && t.Port != 22 {
		line += " port " + strconv.Itoa(t.Port)
	}
	fmt.Println(line + "…")

	cmd, remove, err := command(t)
	if err != nil {
		return 0, false, err
	}
	defer remove()

	// Before the connect: what the config would do to host keys. A config ssh
	// can't evaluate is one Portty can't check, so nothing connects.
	ctx, unwatch := signal.NotifyContext(context.Background(), syscall.SIGHUP, syscall.SIGTERM)
	overrides, err := knownHostsOverrides(ctx, t, cmd.Args[2]) // [1] is -F
	ended := ctx.Err() != nil
	unwatch()
	var no rejected
	switch {
	case ended:
		return 0, true, nil
	case errors.As(err, &no):
		_, _ = os.Stderr.Write(no.said)
		return 255, false, nil
	case err != nil:
		return 0, false, err
	case len(interrupt) > 0: // Ctrl-C while ssh -G ran
		return 255, false, nil
	}
	if len(overrides) > 0 {
		f, err := files()
		if err != nil {
			return 0, false, err
		}
		if err := os.WriteFile(cmd.Args[2], []byte(configText(f, overrides)), 0o600); err != nil {
			return 0, false, fmt.Errorf("write the ssh config: %w", err)
		}
	}

	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Start(); err != nil {
		return 0, false, fmt.Errorf("can't start ssh: %w", err)
	}
	done := make(chan struct{})
	go func() {
		_ = cmd.Wait() // the status is read from ProcessState
		close(done)
	}()
	select {
	case sig := <-stop:
		// ssh usually got it with the group; a signal to this process alone
		// is passed on, so ssh never outlives its tab.
		_ = cmd.Process.Signal(sig)
		<-done
		return 0, true, nil
	case <-done:
		return cmd.ProcessState.ExitCode(), false, nil
	}
}

// hold keeps the failure on screen until Return, end of input, SIGHUP or
// SIGTERM.
func hold(saved *unix.Termios, stop <-chan os.Signal) {
	// ssh may have died in raw mode: back to the modes it found, without echo
	// or line editing.
	quiet := *saved
	quiet.Lflag &^= unix.ECHO | unix.ICANON
	quiet.Cc[unix.VMIN], quiet.Cc[unix.VTIME] = 1, 0
	_ = unix.IoctlSetTermios(0, unix.TIOCSETA, &quiet)
	// A key typed before the line was shown must not answer it.
	_ = unix.IoctlSetPointerInt(0, unix.TIOCFLUSH, fread)
	fmt.Print(modeReset + "\r\n" + closingLine + "\r\n")

	done := make(chan struct{})
	go func() {
		defer close(done)
		b := make([]byte, 1)
		for {
			if _, err := os.Stdin.Read(b); err != nil || b[0] == '\r' || b[0] == '\n' {
				return
			}
		}
	}()
	select {
	case <-done:
	case <-stop:
	}
}
