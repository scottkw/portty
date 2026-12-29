package sshconn

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
)

// RunCommand is the hidden command of portty that supervises one SSH tab.
const RunCommand = "ssh-run"

const (
	sshPath = "/usr/bin/ssh"
	// closingLine keeps ssh's own message readable: a stopped session's tab is
	// removed at once.
	closingLine = "Portty: ssh ended with an error. Press Return to close this tab."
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
	cmd.Env = childEnv(os.Environ(), f.agentDir)
	return cmd, remove, nil
}

// childEnv is env for ssh: every question stays in the tab, never in a window.
func childEnv(env []string, agentDir string) []string {
	out := make([]string, 0, len(env)+1)
	for _, e := range env {
		name, value, _ := strings.Cut(e, "=")
		switch name {
		case "SSH_ASKPASS", "DISPLAY", "SSH_ASKPASS_REQUIRE":
			continue
		case "SSH_AUTH_SOCK":
			if agentDir != "" && !within(value, agentDir) {
				continue
			}
		}
		out = append(out, e)
	}
	return append(out, "SSH_ASKPASS_REQUIRE=never")
}

// Run supervises one ssh for the arguments after "ssh-run" and returns the
// exit status. ssh shares the terminal and the process group, so its prompts,
// resizes and signals need no help; Portty reads none of its output.
func Run(args []string) int {
	// Caught and dropped, never ignored: ssh would inherit "ignored".
	signal.Notify(make(chan os.Signal, 1), syscall.SIGINT, syscall.SIGQUIT)
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGHUP, syscall.SIGTERM)

	t, err := parseRunArgs(args)
	if err != nil {
		return fail(stop, err)
	}
	line := "Connecting to " + t.Server()
	if t.Port != 0 && t.Port != 22 {
		line += " port " + strconv.Itoa(t.Port)
	}
	fmt.Println(line + "…")

	cmd, remove, err := command(t)
	if err != nil {
		return fail(stop, err)
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	err = cmd.Run()
	remove()
	if cmd.ProcessState == nil {
		return fail(stop, err)
	}
	// -1 is death by signal.
	if code := cmd.ProcessState.ExitCode(); code >= 0 && code < 255 {
		return code
	}
	return hold(stop)
}

// fail says why ssh never ran, and holds.
func fail(stop <-chan os.Signal, err error) int {
	fmt.Printf("Portty: %v.\r\n", err)
	return hold(stop)
}

// hold keeps the failure on screen until Return, end of input, SIGHUP or
// SIGTERM.
func hold(stop <-chan os.Signal) int {
	fmt.Print("\r\n" + closingLine + "\r\n")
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
	return 255
}
