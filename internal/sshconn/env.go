package sshconn

// ssh's environment. The supervisor inherits the daemon's, which depends on who
// started the daemon (the app, launchd, a terminal), so what matters for
// signing in is decided here.

import (
	"context"
	"net"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// launchctlGetenv asks launchd for a variable of the login session, "" when it
// has none. A test binary gets nothing unless a test replaces it: the real
// agent is never reached from a test.
var launchctlGetenv = func(name string) string {
	if testing.Testing() {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "/bin/launchctl", "getenv", name).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// sshEnv is what ssh inherits from base: the agent of the login session, else
// the inherited one, else none; every question in the tab, never in a window;
// and a language. agentDir, when set (under test), is the only folder an agent
// socket may be in.
func sshEnv(base []string, agentDir string) []string {
	out := make([]string, 0, len(base)+3)
	inherited, language := "", false
	for _, e := range base {
		name, value, _ := strings.Cut(e, "=")
		switch name {
		case "SSH_ASKPASS", "DISPLAY", "SSH_ASKPASS_REQUIRE":
			continue
		case "SSH_AUTH_SOCK":
			inherited = value
			continue
		case "LANG", "LC_ALL", "LC_CTYPE":
			language = language || value != ""
		}
		out = append(out, e)
	}
	for _, sock := range []string{launchctlGetenv("SSH_AUTH_SOCK"), inherited} {
		// The folder is checked first: a socket outside it is not even dialled.
		if sock != "" && (agentDir == "" || within(filepath.Clean(sock), agentDir)) && accepts(sock) {
			out = append(out, "SSH_AUTH_SOCK="+sock)
			break
		}
	}
	if !language {
		out = append(out, "LANG=en_US.UTF-8")
	}
	return append(out, "SSH_ASKPASS_REQUIRE=never")
}

// accepts reports whether something listens on the socket.
func accepts(sock string) bool {
	c, err := net.DialTimeout("unix", sock, time.Second)
	if err != nil {
		return false
	}
	_ = c.Close()
	return true
}
