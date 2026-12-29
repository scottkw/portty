package sshconn

import (
	"os"
	"testing"
)

// TestMain also serves as the supervisor: a test (or a session a test starts)
// runs this binary with "ssh-run" and gets the real Run.
//
// HOME is a temp folder so nothing in the package sees the real one. ssh itself
// reads the password database instead, which is why the scratch seam exists
// (wrapper.go).
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == RunCommand {
		os.Exit(Run(os.Args[2:]))
	}
	home, err := os.MkdirTemp("", "portty-sshconn-home-")
	if err != nil {
		panic(err)
	}
	os.Setenv("HOME", home)
	os.Setenv("XDG_CONFIG_HOME", home)
	os.Unsetenv("SSH_AUTH_SOCK")
	code := m.Run()
	os.RemoveAll(home)
	os.Exit(code)
}
