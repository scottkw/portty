package screencap

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
)

func on(keys ...string) Shortcut { return Shortcut{Keys: keys, Enabled: true} }

func off() Shortcut { return Shortcut{Keys: []string{}} }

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

// wantDefaults is the report for an empty dictionary, written out by hand from
// HOST-SHORTCUTS-SPEC.md section 2 rather than derived from the table.
func wantDefaults() map[string]Shortcut {
	return map[string]Shortcut{
		"missionControl":            on("ControlLeft", "ArrowUp"),
		"appWindows":                on("ControlLeft", "ArrowDown"),
		"showDesktop":               on("F11"),
		"spotlight":                 on("MetaLeft", "Space"),
		"finderSearch":              on("AltLeft", "MetaLeft", "Space"),
		"spaceLeft":                 on("ControlLeft", "ArrowLeft"),
		"spaceRight":                on("ControlLeft", "ArrowRight"),
		"desktop1":                  off(),
		"desktop2":                  off(),
		"desktop3":                  off(),
		"desktop4":                  off(),
		"desktop5":                  off(),
		"desktop6":                  off(),
		"desktop7":                  off(),
		"desktop8":                  off(),
		"desktop9":                  off(),
		"inputSourcePrevious":       on("ControlLeft", "Space"),
		"inputSourceNext":           on("ControlLeft", "AltLeft", "Space"),
		"screenshotScreen":          on("ShiftLeft", "MetaLeft", "Digit3"),
		"screenshotScreenClipboard": on("ControlLeft", "ShiftLeft", "MetaLeft", "Digit3"),
		"screenshotArea":            on("ShiftLeft", "MetaLeft", "Digit4"),
		"screenshotAreaClipboard":   on("ControlLeft", "ShiftLeft", "MetaLeft", "Digit4"),
		"screenshotToolbar":         on("ShiftLeft", "MetaLeft", "Digit5"),
		"launchpad":                 off(),
		"notificationCenter":        off(),
		"doNotDisturb":              off(),
		"appSwitcher":               on("MetaLeft", "Tab"),
		"lockScreen":                on("ControlLeft", "MetaLeft", "KeyQ"),
		"forceQuit":                 on("AltLeft", "MetaLeft", "Escape"),
	}
}

// fixturePrefs returns the "prefs" object of the named line of
// testdata/symbolichotkeys.jsonl.
func fixturePrefs(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/symbolichotkeys.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	sc := bufio.NewScanner(bytes.NewReader(b))
	for sc.Scan() {
		var l struct {
			Name  string          `json:"name"`
			Prefs json.RawMessage `json:"prefs"`
		}
		if err := json.Unmarshal(sc.Bytes(), &l); err != nil {
			t.Fatalf("bad fixture line %q: %v", sc.Text(), err)
		}
		if l.Name == name {
			return l.Prefs
		}
	}
	t.Fatalf("no fixture %q", name)
	return nil
}

func parseFixture(t *testing.T, name string) map[string]Shortcut {
	t.Helper()
	m, err := ParseSymbolicHotKeys(fixturePrefs(t, name))
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return m
}

func wantReport(t *testing.T, got, want map[string]Shortcut) {
	t.Helper()
	for name, w := range want {
		wantShortcut(t, got, name, w)
	}
	for name, g := range got {
		if _, ok := want[name]; !ok {
			t.Errorf("%s = %+v, want it left out", name, g)
		}
	}
}

func TestParseSymbolicHotKeys_Defaults(t *testing.T) {
	m := parseFixture(t, "defaults")
	if len(m) != 29 {
		t.Errorf("%d entries, want 29", len(m))
	}
	wantReport(t, m, wantDefaults())
}

func TestParseSymbolicHotKeys_SpacesRemapped(t *testing.T) {
	want := wantDefaults()
	want["spaceLeft"] = on("ControlLeft", "MetaLeft", "ArrowLeft")
	want["spaceRight"] = on("ControlLeft", "MetaLeft", "ArrowRight")
	wantReport(t, parseFixture(t, "spaces-remapped"), want)
}

func TestParseSymbolicHotKeys_DisabledIsOff(t *testing.T) {
	want := wantDefaults()
	want["spotlight"] = off()
	want["missionControl"] = off()
	wantReport(t, parseFixture(t, "disabled"), want)
}

func TestParseSymbolicHotKeys_UnmappedKeyDropped(t *testing.T) {
	want := wantDefaults()
	delete(want, "appWindows")                           // kVK_Function has no code
	delete(want, "showDesktop")                          // kVK_Command is a modifier, not a key
	wantReport(t, parseFixture(t, "unmapped-key"), want) // and no hotkey200
}

func TestParseSymbolicHotKeys_CorruptEntrySkipped(t *testing.T) {
	want := wantDefaults()
	for _, name := range []string{"appWindows", "showDesktop", "spotlight", "finderSearch", "inputSourcePrevious", "inputSourceNext"} {
		delete(want, name)
	}
	want["spaceLeft"] = on("ControlLeft", "MetaLeft", "ArrowLeft")
	wantReport(t, parseFixture(t, "corrupt-entry"), want)
}

// A readable enabled false is off even when the value is malformed, so the
// viewer does not fall back to a default chord the Mac has turned off.
func TestParseSymbolicHotKeys_DisabledCorruptIsOff(t *testing.T) {
	want := wantDefaults()
	want["spaceLeft"] = off()
	want["spaceRight"] = off()
	want["spotlight"] = off()
	wantReport(t, parseFixture(t, "disabled-corrupt"), want) // and no hotkey200
}

func TestParseSymbolicHotKeys_HostShapes(t *testing.T) {
	want := wantDefaults()
	want["desktop1"] = on("ControlLeft", "Digit1") // enabled with no value: the default chord
	want["desktop2"] = off()
	want["launchpad"] = off()          // (65535, 65535, 0): no key assigned
	want["notificationCenter"] = off() // enabled with no value and no default chord
	want["screenshotScreen"] = off()
	want["spotlight"] = on("MetaLeft", "Space") // CapsLock bit ignored
	want["hotkey80"] = on("ControlLeft", "ArrowLeft")
	want["hotkey190"] = off()
	wantReport(t, parseFixture(t, "host-shapes"), want) // 15, 16 and 164 skipped
}

func TestParseSymbolicHotKeys_NotAnObject(t *testing.T) {
	for _, in := range []string{"", "null", "[]", `[{"79":{"enabled":true}}]`, `"x"`, "7"} {
		if m, err := ParseSymbolicHotKeys([]byte(in)); err == nil {
			t.Errorf("ParseSymbolicHotKeys(%q) = %d entries, nil; want an error", in, len(m))
		}
	}
}

func TestParseSymbolicHotKeys_CapsOutsideIDs(t *testing.T) {
	var parts []string
	for id := 1199; id >= 1000; id-- {
		parts = append(parts, fmt.Sprintf(`"%d":{"enabled":true,"value":{"parameters":[97,0,1048576],"type":"standard"}}`, id))
	}
	in := []byte("{" + strings.Join(parts, ",") + "}")
	m, dropped, err := parseSymbolicHotKeys(in)
	if err != nil {
		t.Fatal(err)
	}
	if dropped != 136 {
		t.Errorf("dropped %d, want 136", dropped)
	}
	extras := 0
	for name := range m {
		if strings.HasPrefix(name, "hotkey") {
			extras++
		}
	}
	if extras != maxExtraShortcuts || maxExtraShortcuts != 64 {
		t.Errorf("%d hotkey entries (cap %d), want 64", extras, maxExtraShortcuts)
	}
	wantShortcut(t, m, "hotkey1000", on("MetaLeft", "KeyA"))
	wantShortcut(t, m, "hotkey1063", on("MetaLeft", "KeyA"))
	if _, ok := m["hotkey1064"]; ok {
		t.Error("hotkey1064 reported; want only the 64 lowest ids")
	}
	if pm, err := ParseSymbolicHotKeys(in); err != nil || !reflect.DeepEqual(pm, m) {
		t.Errorf("ParseSymbolicHotKeys differs from parseSymbolicHotKeys: %v", err)
	}
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	if len(b) >= 16<<10 {
		t.Errorf("capped report marshals to %d bytes, want under 16 KiB", len(b))
	}
}

func TestShortcuts_JSONShape(t *testing.T) {
	m := parseFixture(t, "defaults")
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(b, []byte(`"keys":null`)) {
		t.Errorf("report carries null keys: %s", b)
	}
	if len(b) >= 8<<10 {
		t.Errorf("report marshals to %d bytes, want under 8 KiB", len(b))
	}
	d, err := json.Marshal(m["desktop1"])
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"keys":[],"enabled":false}`; string(d) != want {
		t.Errorf("desktop1 marshals %s, want %s", d, want)
	}
}

func TestShortcuts_ResultsDoNotAlias(t *testing.T) {
	for _, fixture := range []string{"defaults", "host-shapes"} {
		first := parseFixture(t, fixture)
		want, err := json.Marshal(first) // bytes, so the mutation below cannot reach it
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range first {
			for i := range s.Keys {
				s.Keys[i] = "Mutated"
			}
		}
		got, err := json.Marshal(parseFixture(t, fixture))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s: mutating a result changed the next parse:\n got %s\nwant %s", fixture, got, want)
		}
	}
}

func TestReadShortcuts_RefusesUnderTest(t *testing.T) {
	m, err := ReadShortcuts()
	if !errors.Is(err, ErrRefusedInTest) || m != nil {
		t.Errorf("ReadShortcuts() = %v, %v; want nil, ErrRefusedInTest", m, err)
	}
}
