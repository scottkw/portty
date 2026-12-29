package daemon

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/scottkw/portty/internal/desktop"
	"github.com/scottkw/portty/internal/sshconn"
)

// realHome and testHome are HOME before and after TestMain moved it.
var realHome, testHome string

// TestMain points HOME at a short /tmp dir before any test (HARD-06): the
// real settings.json leaked into the appearance and font tests, and
// runDaemonCore's test bound the real socket and lock. /tmp, not TMPDIR, so
// DefaultSocketPath fits the 103-char sun_path limit.
func TestMain(m *testing.M) {
	// ssh runs this binary by the helper's name to ask a saved connection's questions.
	if filepath.Base(os.Args[0]) == sshconn.AskpassName {
		os.Exit(sshconn.Askpass(os.Args))
	}
	// A session made by POST /ssh-sessions runs this binary as its supervisor.
	if len(os.Args) > 1 && os.Args[1] == sshconn.RunCommand {
		os.Exit(runSupervisor(os.Args[2:]))
	}
	os.Unsetenv("SSH_AUTH_SOCK") // no test reaches the developer's agent
	// Daemon tests never read the host's lock, display or power state and never
	// take a power assertion (the host may be locked while tests run).
	desktopTestDeps = func(d *desktop.Deps) {
		no := func() (bool, error) { return false, nil }
		hold := func(string) (func() error, error) { return func() error { return nil }, nil }
		d.Lock, d.DisplayAsleep, d.OnAC = no, no, no
		d.HoldDisplay, d.HoldSystem = hold, hold
		d.DeclareActivity = func(string) error { return nil }
	}
	if mode := os.Getenv(takeoverHelperEnv); mode != "" {
		helperTakeover(mode) // a fake `daemon --takeover` started by a status-pipe test
	}
	os.Exit(runInTempHome(m))
}

// runSupervisor is ssh-run as a session starts it, its daemon on DefaultSocketPath
// (the test's temp HOME). The question's tests name their own socket and
// shorten its waits.
func runSupervisor(args []string) int {
	socket := os.Getenv("PORTTY_TEST_DAEMON_SOCKET")
	if socket == "" {
		socket = DefaultSocketPath()
	}
	if d, err := time.ParseDuration(os.Getenv("PORTTY_TEST_RETRY_BUDGET")); err == nil {
		frozenRetryBudget = d
	}
	if d, err := time.ParseDuration(os.Getenv("PORTTY_TEST_SAVE_TIME")); err == nil {
		sshconn.SaveQuestionLife = d
	}
	return sshconn.Run(args, NewDaemonClient(socket))
}

// runInTempHome runs the tests in a temp HOME and removes it on return. The
// defer lives here because os.Exit skips defers (IN-07); a panic in a test's
// own goroutine still kills the process first and leaves the /tmp dir.
func runInTempHome(m *testing.M) int {
	realHome = os.Getenv("HOME")
	home, err := os.MkdirTemp("/tmp", "pdh-")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(home)
	testHome = home
	// XDG_CONFIG_HOME is ignored by os.UserConfigDir on darwin; set for Linux CI.
	for _, k := range []string{"HOME", "XDG_CONFIG_HOME"} {
		if err := os.Setenv(k, home); err != nil {
			panic(err)
		}
	}
	return m.Run()
}

func TestTestMain_IsolatesConfigDir(t *testing.T) {
	for _, p := range []string{daemonConfigDir(), DefaultSocketPath()} {
		if !strings.HasPrefix(p, testHome+string(filepath.Separator)) {
			t.Errorf("%s is not under the test HOME %s", p, testHome)
		}
		if realHome != "" && strings.HasPrefix(p, realHome) {
			t.Errorf("%s is under the real HOME %s", p, realHome)
		}
	}
}

// A settings file in the TestMain HOME (another test may write one) must not
// reach testDaemon's engine.
func TestTestDaemon_IgnoresSettingsFile(t *testing.T) {
	path := settingsPath(daemonConfigDir())
	if err := os.WriteFile(path, []byte(`{"appearance":"dark","terminalFontFamily":"Menlo","terminalFontSize":16}`), 0600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(path) })

	_, _, socketPath := testDaemon(t)

	if got := getAppearanceViaAPI(t, socketPath); got != "system" {
		t.Errorf("appearance = %q, want system", got)
	}
	if got := getTerminalFontViaAPI(t, socketPath); got != (TerminalFont{Size: 13}) {
		t.Errorf("terminal font = %+v, want {\"\" 13}", got)
	}
}
