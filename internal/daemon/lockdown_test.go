package daemon

// Phase 28 (SSHT-09): only a session running the user's own shell gets an
// unlocked hub, on create and on import.

import (
	"context"
	"io"
	"os"
	"os/exec"
	"testing"

	"github.com/scottkw/portty/internal/pty"
	"github.com/scottkw/portty/internal/relay"
)

func TestIsShell(t *testing.T) {
	for _, c := range []struct {
		name, cli, testCommand string
		underTest, want        bool
	}{
		{"shell in the product", sessionShell, "", false, true},
		{"shell under test", sessionShell, "/bin/cat", true, true},
		{"test command under test", "/bin/cat", "/bin/cat", true, true},
		{"test command in the product", "/bin/cat", "/bin/cat", false, false},
		{"unknown command", "/usr/bin/ssh", "/bin/cat", true, false},
		{"unknown command in the product", "/usr/bin/ssh", "", false, false},
		{"empty command", "", "", false, false},
		{"empty command and empty test command", "", "", true, false},
	} {
		if got := isShell(c.cli, c.testCommand, c.underTest); got != c.want {
			t.Errorf("%s: isShell(%q, %q, %v) = %v, want %v", c.name, c.cli, c.testCommand, c.underTest, got, c.want)
		}
	}
}

// unlocked reports whether hub offers path clicks to a writing viewer.
func unlocked(hub *relay.Hub) bool {
	sub := &relay.Subscriber{Msgs: make(chan []byte, 256), CloseSlow: func() {}}
	defer hub.Unsubscribe(sub)
	return hub.Join(sub, 0, false).PathClick
}

// idleHubState is the state of an empty hub, as a handoff would send it.
func idleHubState(t *testing.T, id string) relay.HubState {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.Close(); _ = r.Close() })
	h := relay.NewHub(id, r, io.Discard, relay.DefaultScrollbackBytes, nil)
	go h.Run()
	if err := h.Freeze(); err != nil {
		t.Fatalf("Freeze: %v", err)
	}
	st, err := h.Export()
	if err != nil {
		t.Fatalf("Export: %v", err)
	}
	return st
}

func TestLockdown_UnknownCommandLocks(t *testing.T) {
	cmd := exec.Command("sleep", "30")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _, _ = cmd.Process.Wait() })

	e := NewSessionEngine()
	e.SetSpawnCommandForTest("/bin/cat", nil)
	for _, c := range []struct {
		id, cli string
		want    bool
	}{
		{"lock-empty", "", false},
		{"lock-unknown", "/usr/local/bin/portty", false},
		{"lock-shell", sessionShell, true},
		{"lock-test-command", "/bin/cat", true},
	} {
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = w.Close(); _ = r.Close() })
		meta := pty.AdoptMeta{ID: c.id, Pid: cmd.Process.Pid, CLI: c.cli}
		sess, hub, err := e.importSession(meta, "n", "", nil, idleHubState(t, c.id), r, w)
		if err != nil {
			t.Fatalf("%s: import: %v", c.id, err)
		}
		t.Cleanup(func() { closeSessionFiles(sess) })
		if got := unlocked(hub); got != c.want {
			t.Errorf("%s: command %q unlocked = %v, want %v", c.id, c.cli, got, c.want)
		}
	}
}

func TestLockdown_CreateSession(t *testing.T) {
	e := NewSessionEngine()
	e.SetSpawnCommandForTest("/bin/cat", nil)
	id, err := e.CreateSession(context.Background(), "s", t.TempDir(), 80, 24, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.KillSession(id) })
	hub, ok := e.manager.Get(id)
	if !ok {
		t.Fatal("no hub")
	}
	if !unlocked(hub) {
		t.Error("a session made by CreateSession is locked")
	}
}
