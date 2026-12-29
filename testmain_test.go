package main

import (
	"os"
	"testing"

	"github.com/scottkw/portty/internal/sshconn"
)

// TestMain points HOME at a temporary directory so nothing in this package's
// tests reads or writes the user's real ~/Library/Application Support/portty
// (config, capability key, daemon socket), and clears the session id a
// Portty shell would pass to `portty open`, and the ssh agent's socket.
//
// An SSH session made by a test runs this binary as its supervisor.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == sshconn.RunCommand {
		os.Exit(sshconn.Run(os.Args[2:]))
	}
	os.Unsetenv("SSH_AUTH_SOCK")
	home, err := os.MkdirTemp("", "portty-test-home-")
	if err != nil {
		panic(err)
	}
	os.Setenv("HOME", home)
	os.Setenv("XDG_CONFIG_HOME", home)
	os.Unsetenv("PORTTY_SESSION_ID") // tests may run inside a Portty session
	code := m.Run()
	os.RemoveAll(home)
	os.Exit(code)
}
