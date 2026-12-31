package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Wails has no answer to "open again" of its own (an update that does fails here), and answerReopen adds
// Portty's to the class that Wails makes the app's delegate, before it is one. A test binary has no app,
// so another class stands in.
func TestReopen_Installed(t *testing.T) {
	dir, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", "github.com/wailsapp/wails/v2").Output()
	if err != nil {
		t.Fatal(err)
	}
	src, err := os.ReadFile(filepath.Join(strings.TrimSpace(string(dir)), "internal/frontend/desktop/darwin/AppDelegate.m"))
	if err != nil {
		t.Fatal(err)
	}
	if s := string(src); !strings.Contains(s, "@implementation "+appDelegate) || strings.Contains(s, "applicationShouldHandleReopen") {
		t.Fatal("Wails' app delegate changed: reconcile it with reopen_darwin.m")
	}
	main, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatal(err)
	}
	if before, _, _ := strings.Cut(string(main), "wails.Run("); !strings.Contains(before, "answerReopen()") {
		t.Error("runGUI doesn't call answerReopen before wails.Run")
	}

	was := appDelegate
	t.Cleanup(func() { appDelegate = was })
	appDelegate = "PorttyNoSuchClass"
	if answerReopen() {
		t.Error("the answer counts as installed without a class to carry it")
	}
	appDelegate = "NSUndoManager"
	for i := range 2 {
		if !answerReopen() {
			t.Fatalf("call %d: the answer isn't installed", i+1)
		}
	}
}

// A start from the disk image has no menu bar icon and never shows the window.
func TestReopen_NoTray(t *testing.T) {
	was := trayCallbackApp
	t.Cleanup(func() { trayCallbackApp = was })
	trayCallbackApp = nil
	porttyReopened()
}
