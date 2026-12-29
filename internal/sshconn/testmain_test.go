package sshconn

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// runDelayEnv makes the supervisor wait before Run, so a test can type while a
// new process image has no signal handlers of its own yet.
const runDelayEnv = "PORTTY_TEST_RUN_DELAY"

// TestMain also serves as the supervisor: a test (or a session a test starts)
// runs this binary with "ssh-run" and gets the real Run.
//
// HOME is a temp folder so nothing in the package sees the real one. ssh itself
// reads the password database instead, which is why the scratch seam exists
// (wrapper.go).
func TestMain(m *testing.M) {
	if filepath.Base(os.Args[0]) == AskpassName { // ssh asking, as main.go tells it
		os.Exit(Askpass(os.Args))
	}
	if len(os.Args) > 1 && os.Args[1] == RunCommand {
		if d, err := time.ParseDuration(os.Getenv(runDelayEnv)); err == nil {
			time.Sleep(d)
		}
		os.Exit(Run(os.Args[2:], nil)) // no daemon: nothing is offered to save
	}
	home, err := os.MkdirTemp("", "portty-sshconn-home-")
	if err != nil {
		panic(err)
	}
	os.Setenv("HOME", home)
	os.Setenv("XDG_CONFIG_HOME", home)
	os.Unsetenv("SSH_AUTH_SOCK")
	// ssh runs LocalCommand through $SHELL: none of the developer's shell files.
	os.Setenv("SHELL", "/bin/sh")
	code := m.Run()
	os.RemoveAll(home)
	os.Exit(code)
}
