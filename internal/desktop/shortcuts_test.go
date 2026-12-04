package desktop_test

import (
	"context"
	"encoding/json"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/scottkw/portty/internal/desktop"
	"github.com/scottkw/portty/internal/screencap"
)

// remappedMacPrefs is the spec's remapped Mac as com.apple.symbolichotkeys
// holds it: Spaces left and right on Ctrl+Cmd+Arrow (the Fn bit rides along on
// arrows), Spotlight turned off.
const remappedMacPrefs = `{
	"79": {"enabled": true, "value": {"parameters": [65535, 123, 9699328], "type": "standard"}},
	"81": {"enabled": true, "value": {"parameters": [65535, 124, 9699328], "type": "standard"}},
	"64": {"enabled": false, "value": {"parameters": [32, 49, 1048576], "type": "standard"}}
}`

// fakeShortcuts stands in for screencap.ReadShortcuts: it counts reads and
// returns one map nobody mutates afterwards, or err.
type fakeShortcuts struct {
	calls atomic.Int32
	sc    map[string]desktop.Shortcut
	err   error
}

func (f *fakeShortcuts) read() (map[string]desktop.Shortcut, error) {
	f.calls.Add(1)
	return f.sc, f.err
}

// remappedMac is a fake reader returning the real parser's report of the spec's remapped Mac.
func remappedMac(t *testing.T) *fakeShortcuts {
	t.Helper()
	sc, err := screencap.ParseSymbolicHotKeys([]byte(remappedMacPrefs))
	if err != nil {
		t.Fatal(err)
	}
	return &fakeShortcuts{sc: sc}
}

// shortcutsIn decodes msg's shortcuts field; ok is false when the key is absent.
func shortcutsIn(t *testing.T, msg map[string]any) (sc map[string]desktop.Shortcut, ok bool) {
	t.Helper()
	raw, ok := msg["shortcuts"]
	if !ok {
		return nil, false
	}
	b, err := json.Marshal(raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &sc); err != nil {
		t.Fatalf("shortcuts field %s: %v", b, err)
	}
	return sc, true
}

// TestShortcuts_OwnAccountHelloCarriesTheMacsChords: the spec's remapped Mac,
// parsed by the real parser and read through Deps.Shortcuts, arrives in the
// own-account hello in the spec's shape, the hello's v stays 1, and the viewer
// still joins and streams.
func TestShortcuts_OwnAccountHelloCarriesTheMacsChords(t *testing.T) {
	f := remappedMac(t)
	env := newTracerServer(t, func(_ *tracerEnv, d *desktop.Deps) { d.Shortcuts = f.read })
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	tok := env.token(t, "g1")

	c, _, err := env.dial(ctx, tok)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.CloseNow() }()
	writeJSON(ctx, t, c, map[string]any{"type": "hello", "v": 1, "caps": map[string]int{"video": 1, "input": 1}})
	hello := readType(ctx, t, c, "hello")
	if hello["v"] != float64(1) {
		t.Errorf("hello v %v, want 1 (the field is optional, the version unchanged)", hello["v"])
	}
	sc, ok := shortcutsIn(t, hello)
	if !ok {
		t.Fatalf("hello %v has no shortcuts field", hello)
	}
	for name, keys := range map[string][]string{
		"spaceLeft":  {"ControlLeft", "MetaLeft", "ArrowLeft"},
		"spaceRight": {"ControlLeft", "MetaLeft", "ArrowRight"},
	} {
		if got := sc[name]; !got.Enabled || !slices.Equal(got.Keys, keys) {
			t.Errorf("%s = %+v, want %v enabled", name, got, keys)
		}
	}
	if got := sc["spotlight"]; got.Enabled || got.Keys == nil || len(got.Keys) != 0 {
		t.Errorf("spotlight = %+v, want keys [] (not null) and enabled false", got)
	}
	for _, name := range []string{"appSwitcher", "lockScreen", "forceQuit"} {
		if _, ok := sc[name]; !ok {
			t.Errorf("hello shortcuts have no %s", name)
		}
	}
	if n := f.calls.Load(); n != 1 {
		t.Errorf("reads = %d, want 1 for one hello", n)
	}

	requireKeyframe(t, "viewer", env.join(ctx, t, tok).firstAU(t, 5*time.Second))
}
