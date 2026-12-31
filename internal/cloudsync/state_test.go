package cloudsync

// Phase 32 (SYNC-01): whether sync is on. iCloud is testutil.Cloud, in memory.

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/scottkw/portty/internal/sshconn"
	"github.com/scottkw/portty/internal/testutil"
)

func TestSync_StateFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "icloud-sync.json")
	mac := testutil.NewCloud().Mac()
	start := func() *Engine { return New(mac, sshconn.OpenCatalog(dir), dir) }

	for name, content := range map[string]string{
		"missing":       "",
		"no JSON":       `{"schemaVersion":1,"on":tr`,
		"wrong type":    `{"schemaVersion":1,"on":"true"}`,
		"no version":    `{"on":true}`,
		"newer":         `{"schemaVersion":2,"on":true,"account":"YWNjb3VudA=="}`,
		"no turn-on ID": `{"schemaVersion":1,"on":true,"turnOn":"x"}`,
		"half a number": `{"schemaVersion":1.5,"on":true}`,
	} {
		t.Run(name, func(t *testing.T) {
			_ = os.Remove(path)
			if content != "" {
				if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			e := start()
			if e.On() {
				t.Error("on")
			}
			if o := e.Pass(); o.Err != nil {
				t.Error(o.Err)
			}
			if b, _ := os.ReadFile(path); string(b) != content {
				t.Errorf("a pass replaced it by %s", b)
			}
			if err := e.TurnOn(); err != nil || !e.On() {
				t.Errorf("the user turned it on: %v, on %v", err, e.On())
			}
			if !start().On() {
				t.Error("the choice is gone after a restart")
			}
			if err := e.TurnOff(); err != nil || start().On() {
				t.Errorf("the user turned it off: %v, on %v", err, start().On())
			}
		})
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("mode %v, %v", info.Mode().Perm(), err)
	}
}
