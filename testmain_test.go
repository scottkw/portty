package main

import (
	"errors"
	"go/build"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/scottkw/portty/internal/daemon"
	"github.com/scottkw/portty/internal/sshconn"
)

// TestMain points HOME at a temporary directory so nothing in this package's
// tests reads or writes the user's real ~/Library/Application Support/portty
// (config, capability key, daemon socket), and clears the session id a
// Portty shell would pass to `portty open`, and the ssh agent's socket.
//
// An SSH session made by a test runs this binary as its supervisor.
func TestMain(m *testing.M) {
	askpassByName()
	if os.Getenv("PORTTY_TEST_SLEEP") != "" { // a child for the leak test to find
		time.Sleep(time.Minute)
		os.Exit(0)
	}
	if len(os.Args) > 1 && os.Args[1] == sshconn.RunCommand {
		socket := os.Getenv("PORTTY_TEST_DAEMON_SOCKET") // the leak test records what crosses it
		if socket == "" {
			socket = daemon.DefaultSocketPath() // HOME is a temp folder
		}
		os.Exit(sshconn.Run(os.Args[2:], daemon.NewDaemonClient(socket)))
	}
	os.Unsetenv("SSH_AUTH_SOCK")
	home, err := os.MkdirTemp("", "portty-test-home-")
	if err != nil {
		panic(err)
	}
	// A test runs the go command; without this it downloads every module into home,
	// read-only, and the RemoveAll below fails.
	os.Setenv("GOPATH", build.Default.GOPATH)
	os.Setenv("HOME", home)
	os.Setenv("XDG_CONFIG_HOME", home)
	os.Unsetenv("PORTTY_SESSION_ID") // tests may run inside a Portty session
	code := m.Run()
	os.RemoveAll(home)
	os.Exit(code)
}

// TestAskpass_NotLaunchMode: a process started as portty-askpass is ssh's
// helper, whatever its argument looks like: never the GUI, a command or a usage
// error.
func TestAskpass_NotLaunchMode(t *testing.T) {
	// /tmp, not TMPDIR, so the socket's path fits.
	dir, err := os.MkdirTemp("/tmp", "pak-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, sshconn.AskpassName)
	if err := os.Symlink(exe, link); err != nil {
		t.Fatal(err)
	}
	args := [][]string{{}, {"--help"}, {"-psn_0_1"}, {sshconn.RunCommand}, {"version"}, {"daemon", "run"}}
	// No socket beside the link: nothing printed, exit 1.
	for _, a := range args {
		out, err := exec.Command(link, a...).CombinedOutput()
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 1 || len(out) != 0 {
			t.Errorf("%q: %v, printed %q; want exit 1 and nothing", a, err, out)
		}
	}
	// With one, the answer is printed.
	l, err := net.Listen("unix", filepath.Join(dir, "ask.sock"))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			_, _ = io.WriteString(c, `{"version":1,"answered":true,"answer":"b2s="}`)
			_, _ = c.Read(make([]byte, 4096)) // the question
			c.Close()
		}
	}()
	for _, a := range args {
		if out, err := exec.Command(link, a...).Output(); err != nil || string(out) != "ok\n" {
			t.Errorf("%q: %v, printed %q; want the answer", a, err, out)
		}
	}
}
