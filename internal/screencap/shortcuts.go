package screencap

// shortcuts.go: the parse of com.apple.symbolichotkeys, the Mac's configured
// system shortcuts, into the named report every controlling viewer gets
// (HOST-SHORTCUTS-SPEC.md). Pure Go, so it is tested everywhere; only the read
// is cgo (shortcuts_darwin.go). An id missing from the preferences keeps its
// macOS default, an id turned off is reported off, and a key with no W3C code
// is dropped, never guessed.

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"strconv"
	"testing"
)

// Shortcut is one action's chord: W3C KeyboardEvent.code values, modifiers
// first (Control, Option, Shift, Command), then the key. Keys is empty, never
// null, when the action is off.
type Shortcut struct {
	Keys    []string `json:"keys"`
	Enabled bool     `json:"enabled"`
}

type hotKeyDefault struct {
	name string
	keys []string // nil: no default chord
	on   bool
}

// hotKeyDefaults is the spec's table, keyed by symbolic hot key id. The ids are
// well known but undocumented by Apple; Phase 26 checks them on a real Mac.
var hotKeyDefaults = map[int]hotKeyDefault{
	32:  {"missionControl", []string{"ControlLeft", "ArrowUp"}, true},
	33:  {"appWindows", []string{"ControlLeft", "ArrowDown"}, true},
	36:  {"showDesktop", []string{"F11"}, true},
	64:  {"spotlight", []string{"MetaLeft", "Space"}, true},
	65:  {"finderSearch", []string{"AltLeft", "MetaLeft", "Space"}, true},
	79:  {"spaceLeft", []string{"ControlLeft", "ArrowLeft"}, true},
	81:  {"spaceRight", []string{"ControlLeft", "ArrowRight"}, true},
	118: {"desktop1", []string{"ControlLeft", "Digit1"}, false},
	119: {"desktop2", []string{"ControlLeft", "Digit2"}, false},
	120: {"desktop3", []string{"ControlLeft", "Digit3"}, false},
	121: {"desktop4", []string{"ControlLeft", "Digit4"}, false},
	122: {"desktop5", []string{"ControlLeft", "Digit5"}, false},
	123: {"desktop6", []string{"ControlLeft", "Digit6"}, false},
	124: {"desktop7", []string{"ControlLeft", "Digit7"}, false},
	125: {"desktop8", []string{"ControlLeft", "Digit8"}, false},
	126: {"desktop9", []string{"ControlLeft", "Digit9"}, false},
	60:  {"inputSourcePrevious", []string{"ControlLeft", "Space"}, true},
	61:  {"inputSourceNext", []string{"ControlLeft", "AltLeft", "Space"}, true},
	28:  {"screenshotScreen", []string{"ShiftLeft", "MetaLeft", "Digit3"}, true},
	29:  {"screenshotScreenClipboard", []string{"ControlLeft", "ShiftLeft", "MetaLeft", "Digit3"}, true},
	30:  {"screenshotArea", []string{"ShiftLeft", "MetaLeft", "Digit4"}, true},
	31:  {"screenshotAreaClipboard", []string{"ControlLeft", "ShiftLeft", "MetaLeft", "Digit4"}, true},
	184: {"screenshotToolbar", []string{"ShiftLeft", "MetaLeft", "Digit5"}, true},
	160: {"launchpad", nil, false},
	163: {"notificationCenter", nil, false},
	175: {"doNotDisturb", nil, false},
}

// fixedShortcuts are the chords macOS does not let a user change. They are not
// read from the preferences and are always enabled.
var fixedShortcuts = map[string][]string{
	"appSwitcher": {"MetaLeft", "Tab"},
	"lockScreen":  {"ControlLeft", "MetaLeft", "KeyQ"},
	"forceQuit":   {"AltLeft", "MetaLeft", "Escape"},
}

// maxExtraShortcuts caps the ids outside the table (reported as hotkey<id>),
// so a strange dictionary cannot grow the hello toward the 32 KiB read limit
// of the signalling legs.
const maxExtraShortcuts = 64

// noKey is the virtualKey of a shortcut with no key assigned.
const noKey = 65535

// chordModifiers is the order modifiers are reported in. Every other mask bit
// (Fn, NumericPad, CapsLock) is dropped: KeyFlags re-adds Fn and NumericPad
// when an arrow is posted.
var chordModifiers = []struct {
	bit  int64
	code string
}{
	{FlagControl, "ControlLeft"}, {FlagOption, "AltLeft"}, {FlagShift, "ShiftLeft"}, {FlagCommand, "MetaLeft"},
}

func offShortcut() Shortcut { return Shortcut{Keys: []string{}} }

// hotKeyEntry is one decoded preferences entry. hasValue false means the
// entry carried only enabled.
type hotKeyEntry struct {
	enabled  bool
	hasValue bool
	vk, mask int64
}

// decodeHotKeyEntry decodes one entry; ok is false for a corrupt one. A cleanly
// decoded enabled false is never corrupt: whatever the value holds, the action
// is off (hasValue false when the value is unreadable).
func decodeHotKeyEntry(raw json.RawMessage) (e hotKeyEntry, ok bool) {
	var v struct {
		Enabled any             `json:"enabled"`
		Value   json.RawMessage `json:"value"`
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if dec.Decode(&v) != nil {
		return e, false
	}
	switch b := v.Enabled.(type) {
	case bool:
		e.enabled = b
	case json.Number:
		if b != "0" && b != "1" {
			return e, false
		}
		e.enabled = b == "1"
	default:
		return e, false
	}
	if v.Value == nil || string(v.Value) == "null" {
		return e, true
	}
	var val struct {
		Parameters []any `json:"parameters"`
	}
	dec = json.NewDecoder(bytes.NewReader(v.Value))
	dec.UseNumber()
	if dec.Decode(&val) != nil || len(val.Parameters) != 3 {
		return e, !e.enabled
	}
	var p [3]int64
	for i, x := range val.Parameters {
		n, isNum := x.(json.Number)
		if !isNum {
			return e, !e.enabled
		}
		i64, err := strconv.ParseInt(string(n), 10, 64)
		if err != nil {
			return e, !e.enabled
		}
		p[i] = i64
	}
	if p[1] < 0 || p[1] > noKey || p[2] < 0 {
		return e, !e.enabled
	}
	e.hasValue, e.vk, e.mask = true, p[1], p[2]
	return e, true
}

// chord turns a virtual key and modifier mask into W3C codes; ok is false when
// the key has no code or is itself a modifier.
func chord(vk, mask int64) ([]string, bool) {
	code, ok := CodeForVK(uint16(vk))
	if !ok || IsModifierCode(code) {
		return nil, false
	}
	keys := make([]string, 0, len(chordModifiers)+1)
	for _, m := range chordModifiers {
		if mask&m.bit != 0 {
			keys = append(keys, m.code)
		}
	}
	return append(keys, code), true
}

// ParseSymbolicHotKeys turns the AppleSymbolicHotKeys dictionary, as JSON keyed
// by id, into the named report: every table action (a missing id at its macOS
// default), the fixed three, and up to maxExtraShortcuts other ids whose key
// maps. A corrupt entry or an unmapped key leaves its action out, so the viewer
// uses its own default; one bad entry never fails the batch. Input that is not
// a JSON object is an error.
func ParseSymbolicHotKeys(b []byte) (map[string]Shortcut, error) {
	m, _, err := parseSymbolicHotKeys(b)
	return m, err
}

// parseSymbolicHotKeys is ParseSymbolicHotKeys plus how many ids outside the
// table were dropped by the cap.
func parseSymbolicHotKeys(b []byte) (map[string]Shortcut, int, error) {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(b, &top); err != nil {
		return nil, 0, err
	}
	if top == nil { // JSON null
		return nil, 0, errors.New("screencap: symbolic hot keys are not an object")
	}
	out := make(map[string]Shortcut, len(hotKeyDefaults)+len(fixedShortcuts))
	for _, d := range hotKeyDefaults {
		if d.on {
			out[d.name] = Shortcut{Keys: slices.Clone(d.keys), Enabled: true}
		} else {
			out[d.name] = offShortcut()
		}
	}
	for name, keys := range fixedShortcuts {
		out[name] = Shortcut{Keys: slices.Clone(keys), Enabled: true}
	}
	type extra struct {
		id int
		s  Shortcut
	}
	var extras []extra
	for k, raw := range top {
		id, err := strconv.Atoi(k)
		if err != nil || id < 0 || strconv.Itoa(id) != k { // only canonical base-10 ids
			continue
		}
		e, ok := decodeHotKeyEntry(raw)
		d, inTable := hotKeyDefaults[id]
		if !inTable {
			if !ok || !e.hasValue || e.vk == noKey {
				continue
			}
			keys, mapped := chord(e.vk, e.mask)
			if !mapped {
				continue
			}
			s := offShortcut()
			if e.enabled {
				s = Shortcut{Keys: keys, Enabled: true}
			}
			extras = append(extras, extra{id, s})
			continue
		}
		switch {
		case !ok:
			delete(out, d.name)
		case !e.enabled:
			out[d.name] = offShortcut()
		case !e.hasValue:
			if d.keys != nil {
				out[d.name] = Shortcut{Keys: slices.Clone(d.keys), Enabled: true}
			} else {
				out[d.name] = offShortcut()
			}
		case e.vk == noKey:
			out[d.name] = offShortcut()
		default:
			if keys, mapped := chord(e.vk, e.mask); mapped {
				out[d.name] = Shortcut{Keys: keys, Enabled: true}
			} else {
				delete(out, d.name)
			}
		}
	}
	slices.SortFunc(extras, func(a, b extra) int { return a.id - b.id })
	dropped := max(len(extras)-maxExtraShortcuts, 0)
	for _, x := range extras[:len(extras)-dropped] {
		out["hotkey"+strconv.Itoa(x.id)] = x.s
	}
	return out, dropped, nil
}

// ReadShortcuts reads the Mac's symbolic hot keys freshly (no cache, no
// watcher) and parses them. It refuses under testing.Testing(), so no test
// depends on the host's preferences.
func ReadShortcuts() (map[string]Shortcut, error) {
	if testing.Testing() {
		return nil, ErrRefusedInTest
	}
	b, err := readSymbolicHotKeys()
	if err != nil {
		return nil, err
	}
	m, dropped, err := parseSymbolicHotKeys(b)
	if dropped > 0 {
		slog.Debug("screencap: symbolic hot keys outside the table dropped", "dropped", dropped, "kept", maxExtraShortcuts)
	}
	return m, err
}
