package desktop_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"sync"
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

// ownHello dials an own-account viewer, says hello and returns the server's hello.
func ownHello(ctx context.Context, t *testing.T, env *tracerEnv, tok string) map[string]any {
	t.Helper()
	c, _, err := env.dial(ctx, tok)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.CloseNow() })
	writeJSON(ctx, t, c, map[string]any{"type": "hello", "v": 1, "caps": map[string]int{"video": 1, "input": 1}})
	return readType(ctx, t, c, "hello")
}

// sameShortcuts reports whether got matches the fake's map entry for entry.
func sameShortcuts(got, want map[string]desktop.Shortcut) bool {
	if len(got) != len(want) {
		return false
	}
	for k, w := range want {
		if g, ok := got[k]; !ok || g.Enabled != w.Enabled || !slices.Equal(g.Keys, w.Keys) {
			return false
		}
	}
	return true
}

// withShortcuts installs f as a guest env's reader on top of mods.
func withShortcuts(f *fakeShortcuts, mods ...func(*desktop.Deps)) func(*desktop.Deps) {
	return func(d *desktop.Deps) {
		for _, m := range mods {
			m(d)
		}
		d.Shortcuts = f.read
	}
}

// TestShortcuts_FreshReadPerHello: every hello reads the preferences again (no
// cache), so a change in System Settings is seen at the next connect.
func TestShortcuts_FreshReadPerHello(t *testing.T) {
	f := remappedMac(t)
	env := newTracerServer(t, func(_ *tracerEnv, d *desktop.Deps) { d.Shortcuts = f.read })
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	tok := env.token(t, "g1")
	for i := range 2 {
		if sc, ok := shortcutsIn(t, ownHello(ctx, t, env, tok)); !ok || !sameShortcuts(sc, f.sc) {
			t.Errorf("hello %d shortcuts = %v (present %v), want the reader's report", i+1, sc, ok)
		}
	}
	if n := f.calls.Load(); n != 2 {
		t.Errorf("reads = %d, want 2 for two hellos", n)
	}
}

// TestShortcuts_ReadFailureLeavesFieldOut: a failed read leaves the field out,
// logs one debug line for that message, and the viewer still joins and streams.
func TestShortcuts_ReadFailureLeavesFieldOut(t *testing.T) {
	logs := captureLogs(t)
	f := &fakeShortcuts{err: errors.New("screencap: symbolic hot keys unreadable (code -90501)")}
	env := newTracerServer(t, func(_ *tracerEnv, d *desktop.Deps) { d.Shortcuts = f.read })
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	tok := env.token(t, "g1")

	hello := ownHello(ctx, t, env, tok)
	if _, ok := hello["shortcuts"]; ok {
		t.Errorf("hello %v carries shortcuts after a failed read", hello)
	}
	if n := logs.count("desktop: shortcuts unreadable"); n != 1 {
		t.Errorf("%d \"desktop: shortcuts unreadable\" lines for one hello, want 1", n)
	}
	requireKeyframe(t, "viewer", env.join(ctx, t, tok).firstAU(t, 5*time.Second))
}

// TestShortcuts_UnwiredReaderRefusesUnderTest: with Deps.Shortcuts left nil the
// Manager uses screencap.ReadShortcuts, which refuses under tests, so the hello
// has no field and the viewer joins.
func TestShortcuts_UnwiredReaderRefusesUnderTest(t *testing.T) {
	env := newTracerServer(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	tok := env.token(t, "g1")
	if hello := ownHello(ctx, t, env, tok); hello["shortcuts"] != nil {
		t.Errorf("hello %v carries shortcuts with the real reader under test", hello)
	}
	requireKeyframe(t, "viewer", env.join(ctx, t, tok).firstAU(t, 5*time.Second))
}

// TestShortcuts_ViewOnlyGuestNeverGetsThem: a guest admitted view-only never
// gets the field, on its knock hello or its admission rights message, and the
// preferences are never read for it.
func TestShortcuts_ViewOnlyGuestNeverGetsThem(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	f := remappedMac(t)
	e := newGuestEnv(t, withShortcuts(f))
	c := e.dial(ctx, t, 1001, "nodeA")
	writeJSON(ctx, t, c, map[string]any{"type": "hello", "v": 1, "caps": map[string]int{"video": 1, "input": 1}})
	if hello := readType(ctx, t, c, "hello"); hello["shortcuts"] != nil {
		t.Errorf("knock hello %v carries shortcuts", hello)
	}
	if m := readType(ctx, t, c, "admission"); m["state"] != "waiting" {
		t.Fatalf("admission state %v, want waiting", m["state"])
	}
	if err := e.gs.Admit(e.pendingN(t, 1)[0].ID); err != nil {
		t.Fatal(err)
	}
	if m := readType(ctx, t, c, "admission"); m["state"] != "admitted" {
		t.Fatalf("admission state %v, want admitted", m["state"])
	}
	if rights := readType(ctx, t, c, "rights"); rights["shortcuts"] != nil {
		t.Errorf("view-only admission rights %v carries shortcuts", rights)
	}
	if n := f.calls.Load(); n != 0 {
		t.Errorf("reads = %d for a view-only guest, want 0", n)
	}
}

// TestShortcuts_GuestGrantedControlBySetRights: the rights message that grants
// control carries the shortcuts (one read); one without control does not and
// reads nothing; the guest's hello never had them.
func TestShortcuts_GuestGrantedControlBySetRights(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	f := remappedMac(t)
	e := newGuestEnv(t, withShortcuts(f, withGuestInput(&fakeInputBridge{})))
	g := e.joinGuest(ctx, t, 1001, "nodeA")
	if g.hello["shortcuts"] != nil {
		t.Errorf("guest hello %v carries shortcuts", g.hello)
	}

	if err := e.mgr.SetRights(g.viewerID(), true, false); err != nil {
		t.Fatal(err)
	}
	if sc, ok := shortcutsIn(t, g.wait(t, "rights", rightsIs(true, false))); !ok || !sameShortcuts(sc, f.sc) {
		t.Errorf("control-granting rights shortcuts = %v (present %v), want the reader's report", sc, ok)
	}
	if n := f.calls.Load(); n != 1 {
		t.Errorf("reads = %d after control on, want 1", n)
	}

	if err := e.mgr.SetRights(g.viewerID(), false, true); err != nil {
		t.Fatal(err)
	}
	if m := g.wait(t, "rights", rightsIs(false, true)); m["shortcuts"] != nil {
		t.Errorf("rights without control %v carries shortcuts", m)
	}
	if n := f.calls.Load(); n != 1 {
		t.Errorf("reads = %d after control off, want still 1", n)
	}
}

// TestShortcuts_GuestReadmittedWithControl: a guest whose stored grant holds
// control reconnects; its knock hello has no field (the grant applies only
// after admission) and the rights message after admission carries them.
func TestShortcuts_GuestReadmittedWithControl(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	f := remappedMac(t)
	e := newGuestEnv(t, withShortcuts(f))
	old := e.knock(ctx, t, 1001, "nodeA")
	e.connect(ctx, t, old)
	if !e.gs.SetGrants(desktop.AdmissionKey{UserID: 1001, StableID: "stable-nodeA"}, desktop.RightsControl) {
		t.Fatal("SetGrants: not admitted")
	}

	c := e.dial(ctx, t, 1001, "nodeA")
	writeJSON(ctx, t, c, map[string]any{"type": "hello", "v": 1, "caps": map[string]int{"input": 1}})
	if hello := readType(ctx, t, c, "hello"); hello["shortcuts"] != nil {
		t.Errorf("knock hello %v carries shortcuts before admission", hello)
	}
	if m := readType(ctx, t, c, "admission"); m["state"] != "admitted" {
		t.Fatalf("admission state %v, want admitted at once", m["state"])
	}
	rights := readType(ctx, t, c, "rights")
	if r, _ := rights["rights"].(map[string]any); r["control"] != true {
		t.Fatalf("rights %v, want the stored control", rights)
	}
	if sc, ok := shortcutsIn(t, rights); !ok || !sameShortcuts(sc, f.sc) {
		t.Errorf("readmission rights shortcuts = %v (present %v), want the reader's report", sc, ok)
	}
	if n := f.calls.Load(); n != 1 {
		t.Errorf("reads = %d, want 1 (only the control-granting admission)", n)
	}
}

// blockingShortcuts is a reader that counts reads and holds each one until
// release is called; entered is closed when the first read starts.
type blockingShortcuts struct {
	calls   atomic.Int32
	entered chan struct{}
	gate    chan struct{}
	once    sync.Once
	free    sync.Once
	sc      map[string]desktop.Shortcut
}

func newBlockingShortcuts(t *testing.T) *blockingShortcuts {
	b := &blockingShortcuts{entered: make(chan struct{}), gate: make(chan struct{}), sc: remappedMac(t).sc}
	t.Cleanup(b.release) // a read still held when the test ends lets go
	return b
}

func (b *blockingShortcuts) read() (map[string]desktop.Shortcut, error) {
	b.calls.Add(1)
	b.once.Do(func() { close(b.entered) })
	<-b.gate
	return b.sc, nil
}

func (b *blockingShortcuts) release() { b.free.Do(func() { close(b.gate) }) }

// waitEntered waits until the first read has started.
func (b *blockingShortcuts) waitEntered(ctx context.Context, t *testing.T) {
	t.Helper()
	select {
	case <-b.entered:
	case <-ctx.Done():
		t.Fatal("the shortcuts reader was never called")
	}
}

// TestShortcuts_SetRightsLastSwapIsLastMessage: a control-on SetRights whose
// preferences read is slow races a control-off SetRights. Whichever call swaps
// the live bits last must also send the guest's last rights message, so the
// page and the daemon agree on control.
func TestShortcuts_SetRightsLastSwapIsLastMessage(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	b := newBlockingShortcuts(t)
	e := newGuestEnv(t, func(d *desktop.Deps) {
		withGuestInput(&fakeInputBridge{})(d)
		d.Shortcuts = b.read
	})
	g := e.joinGuest(ctx, t, 1001, "nodeA")
	id := g.viewerID()

	onDone := make(chan error, 1)
	go func() { onDone <- e.mgr.SetRights(id, true, false) }()
	b.waitEntered(ctx, t) // the control-on call is inside its read
	if err := e.mgr.SetRights(id, false, false); err != nil {
		t.Fatal(err)
	}
	b.release()
	select {
	case err := <-onDone:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("the control-on SetRights did not return")
	}

	eventually(t, 5*time.Second, "both rights messages", func() bool { return g.count("rights") == 2 })
	var last map[string]any
	g.mu.Lock()
	for _, m := range g.msgs {
		if m["type"] == "rights" {
			last = m
		}
	}
	g.mu.Unlock()
	sent, _ := last["rights"].(map[string]any)
	var live desktop.Rights
	for _, v := range e.mgr.ViewerList() {
		if v.ID == id {
			live = v.Rights
		}
	}
	if got, want := sent["control"] == true, live&desktop.RightsControl != 0; got != want {
		t.Errorf("guest's last rights message says control=%v, live rights say control=%v", got, want)
	}
}

// wedgedReader gives a tracer server b as its reader and a wait of a few
// milliseconds, the bound under test.
func wedgedReader(b *blockingShortcuts) tracerOpt {
	return func(env *tracerEnv, d *desktop.Deps) {
		d.Shortcuts = b.read
		env.preStart = func(m *desktop.Manager) { m.SetShortcutsWaitForTest(5 * time.Millisecond) }
	}
}

// TestShortcuts_WedgedReadDoesNotHoldTheHello: a preferences read that never
// returns (cfprefsd wedged) does not hold the own-account hello: it goes out
// without the field after the wait, one debug line is logged, and the viewer
// joins and streams.
func TestShortcuts_WedgedReadDoesNotHoldTheHello(t *testing.T) {
	logs := captureLogs(t)
	b := newBlockingShortcuts(t)
	env := newTracerServer(t, wedgedReader(b))
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	tok := env.token(t, "g1")

	if hello := ownHello(ctx, t, env, tok); hello["shortcuts"] != nil {
		t.Errorf("hello %v carries shortcuts while the read is wedged", hello)
	}
	if n := logs.count("desktop: shortcuts unreadable"); n != 1 {
		t.Errorf("%d \"desktop: shortcuts unreadable\" lines for one timed-out hello, want 1", n)
	}
	requireKeyframe(t, "viewer", env.join(ctx, t, tok).firstAU(t, 5*time.Second))
}

// TestShortcuts_WedgedReadIsShared: hellos that arrive while a read is wedged
// share it rather than start their own, and once it ends the next hello reads
// afresh.
func TestShortcuts_WedgedReadIsShared(t *testing.T) {
	b := newBlockingShortcuts(t)
	env := newTracerServer(t, wedgedReader(b))
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	tok := env.token(t, "g1")

	for i := range 2 {
		if hello := ownHello(ctx, t, env, tok); hello["shortcuts"] != nil {
			t.Errorf("hello %d %v carries shortcuts while the read is wedged", i+1, hello)
		}
	}
	b.waitEntered(ctx, t)
	if n := b.calls.Load(); n != 1 {
		t.Errorf("reads = %d for two hellos during one wedged read, want 1", n)
	}

	b.release()
	env.mgr.WaitShortcutsReadForTest() // the wedged read has ended
	ownHello(ctx, t, env, tok)
	env.mgr.WaitShortcutsReadForTest()
	if n := b.calls.Load(); n != 2 {
		t.Errorf("reads = %d after the wedged read ended and one more hello, want 2", n)
	}
}
