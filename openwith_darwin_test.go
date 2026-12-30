package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// Phase 31 (FILE-02): no test asks macOS for an app, and none opens anything in one. Whether macOS really opens a
// copy in the named app alone is checked in the VM (TESTING.md, M-283).
func TestOpenWith_RefusesInTests(t *testing.T) {
	t.Setenv("HOME", t.TempDir()) // where no app is chosen
	file := filepath.Join(t.TempDir(), "a.txt")
	if err := os.WriteFile(file, []byte("a\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	const app = "/System/Applications/TextEdit.app"
	if at, err := defaultTextApp(); at != "" || !errors.Is(err, errOpenInTest) {
		t.Errorf("the app for text: %q, %v", at, err)
	}
	if name, bundle, err := appInfo(app); name != "" || bundle != "" || !errors.Is(err, errOpenInTest) {
		t.Errorf("%q, %q, %v", name, bundle, err)
	}
	if err := openInApp(app, file); !errors.Is(err, errOpenInTest) {
		t.Errorf("opened: %v", err)
	}
	if app, p := textApp(); app.Path != "" || p.Code != "no_app" { // what a test gets that sets no app of its own
		t.Errorf("%+v, %+v", app, p)
	}
}
