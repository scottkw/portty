package screencap

import (
	"encoding/json"
	"reflect"
	"testing"
)

// sampleShortcuts runs pc_symbolic_hotkeys_sample's kind through the real JSON
// conversion and the real parser.
func sampleShortcuts(t *testing.T, kind int) (map[string]Shortcut, []byte) {
	t.Helper()
	b, err := symbolicHotKeysJSONForTest(kind)
	if err != nil {
		t.Fatalf("sample %d: %v", kind, err)
	}
	m, err := ParseSymbolicHotKeys(b)
	if err != nil {
		t.Fatalf("parse sample %d (%s): %v", kind, b, err)
	}
	return m, b
}

func wantShortcut(t *testing.T, m map[string]Shortcut, name string, want Shortcut) {
	t.Helper()
	got, ok := m[name]
	if !ok {
		t.Errorf("%s: missing, want %+v", name, want)
		return
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s = %+v, want %+v", name, got, want)
	}
}

func on(keys ...string) Shortcut { return Shortcut{Keys: keys, Enabled: true} }

func TestSymbolicHotKeysBridge_SpecRemapEndToEnd(t *testing.T) {
	m, _ := sampleShortcuts(t, 0)
	wantShortcut(t, m, "spaceLeft", on("ControlLeft", "MetaLeft", "ArrowLeft"))
	wantShortcut(t, m, "spaceRight", on("ControlLeft", "MetaLeft", "ArrowRight"))
	wantShortcut(t, m, "spotlight", offShortcut())
	wantShortcut(t, m, "missionControl", on("ControlLeft", "ArrowUp"))
	wantShortcut(t, m, "appSwitcher", on("MetaLeft", "Tab"))
	wantShortcut(t, m, "lockScreen", on("ControlLeft", "MetaLeft", "KeyQ"))
	wantShortcut(t, m, "forceQuit", on("AltLeft", "MetaLeft", "Escape"))
	b, err := json.Marshal(m["spaceLeft"])
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"keys":["ControlLeft","MetaLeft","ArrowLeft"],"enabled":true}`; string(b) != want {
		t.Errorf("spaceLeft marshals %s, want %s", b, want)
	}
}

func TestSymbolicHotKeysBridge_DropsWhatJSONCannotHold(t *testing.T) {
	m, b := sampleShortcuts(t, 1)
	if !json.Valid(b) {
		t.Fatalf("bridge output is not JSON: %s", b)
	}
	wantShortcut(t, m, "spaceLeft", on("ControlLeft", "MetaLeft", "ArrowLeft"))
	wantShortcut(t, m, "spaceRight", on("ControlLeft", "MetaLeft", "ArrowRight"))
	wantShortcut(t, m, "showDesktop", on("F11")) // NSData value dropped: enabled-only entry
	for _, name := range []string{"appWindows", "missionControl"} {
		if s, ok := m[name]; ok {
			t.Errorf("%s = %+v, want it left out (corrupt after sanitizing)", name, s)
		}
	}
}

func TestSymbolicHotKeysBridge_AbsentIsEmptyObject(t *testing.T) {
	m, b := sampleShortcuts(t, 2)
	if string(b) != "{}" {
		t.Errorf("absent dictionary = %q, want {}", b)
	}
	if len(m) != 29 {
		t.Errorf("absent dictionary parses to %d entries, want 29", len(m))
	}
}

func TestSymbolicHotKeysBridge_NonDictionaryIsAnError(t *testing.T) {
	if b, err := symbolicHotKeysJSONForTest(3); err == nil {
		t.Errorf("non-dictionary = %q, nil; want an error", b)
	}
}
