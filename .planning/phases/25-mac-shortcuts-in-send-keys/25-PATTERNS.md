# Phase 25: Mac Shortcuts in Send Keys - Pattern Map

**Mapped:** 2026-12-04
**Files analyzed:** 22 (all analogs are git-tracked source; none are mirror paths)
**Analogs found:** 21 / 22 (the `!darwin` stub has no in-package analog, see the last section)

## File Classification

| New/Modified File | Role | Data Flow | Closest Analog | Match |
|---|---|---|---|---|
| `internal/screencap/shortcuts.go` (NEW: parse, defaults table, chord builder) | utility (pure Go) | transform | `internal/screencap/keytable.go` | exact |
| `internal/screencap/keytable.go` (add reverse vk → code) | utility | transform | same file `KeyCode` L108-111 | exact |
| `internal/screencap/shortcuts_test.go` (NEW, fixture-driven) | test | file-I/O + transform | `keytable_test.go` L15-45; `internal/desktop/protocol_test.go:24` `readGolden` | exact / role-match |
| `internal/screencap/testdata/symbolichotkeys-*.json` (NEW) | fixture | n/a | `internal/desktop/testdata/*.jsonl` | role-match |
| `internal/screencap/shortcuts_darwin.go` + `.m` (NEW cgo read) | bridge | request-response (bytes out) | `pasteboard_darwin.go` L1-58 + `.m` L70-115; `preflight_darwin.go/.m` | exact |
| `internal/screencap/shortcuts_other.go` (optional `!darwin` stub) | stub | n/a | none in screencap (CI is macOS-only) | none |
| `internal/desktop/manager.go` (`Shortcut` type, `msgHello.Shortcuts`, `Deps.Shortcuts`, default) | model + service | request-response | `msgHello.Version` L113-122, `Deps` L178-258, nil-defaults L520-553, hello build L728-741 | exact |
| `internal/desktop/guest_viewer.go` (`msgRights.Shortcuts`, admission send L169) | model | request-response | `msgRights` L51-55, `rightsMap` L57-63 | exact |
| `internal/desktop/rights.go` (`SetRights` send L70) | service | event-driven | same file L70 | exact |
| `internal/daemon/desktop_api.go` / `desktop_share_api.go` (wire reader) | config/wiring | n/a | `desktop_api.go:530-536` deps literal, `wireGuestDeps` `desktop_share_api.go:938-945` | exact |
| `internal/desktop/fanout_test.go` (own-account hello with/without/fail) | test | request-response | `TestHello_RightsAndInputCap` L380-408 | exact |
| `internal/desktop/rights_test.go` (guest rights carry/omit shortcuts) | test | event-driven | `TestGuestRights_TracerControl` L18-55, `rightsIs` `guest_session_test.go:161` | exact |
| `internal/desktop/guest_golden_test.go` + `testdata/signal-guest-v1.jsonl` / `signal-v1.jsonl` | golden test | n/a | `guest_golden_test.go` L32-45 roundTrip, L91-98 hello case | exact |
| `internal/desktop/fakes_test.go` / `guest_session_test.go` (fake reader option) | test fake | n/a | `world.opt()` L55-112; `withGuestInput` `guest_session_test.go:41-46` | exact |
| `internal/desktop/export_test.go` (only if an internal seam is needed) | test seam | n/a | `export_test.go` L17-38 | exact |
| `frontend/src/lib/desktopClient.ts` (`DesktopShortcuts` type, parse, event) | service (client) | event-driven | `DesktopCaps` L82-87, `parseRights` L390-393, `DesktopEvents` L181-200, `handle` hello/rights L816-849 | exact |
| `frontend/src/lib/__tests__/desktopClient.test.ts` / `desktopClient.guest.test.ts` | test | event-driven | `desktopClient.test.ts:1156` caps; `desktopClient.guest.test.ts:134-140,209,343-344` | exact |
| `frontend/src/components/DesktopSendKeysMenu.tsx` | component | transform | same file (constants L6-13, items L54-74) + `ContextMenu.tsx` `hint` L16/L176 | exact |
| `frontend/src/components/__tests__/DesktopSendKeysMenu.test.tsx` | test | n/a | same file `open()` L15-26, chord loop L80-91 | exact |
| `frontend/src/components/DesktopView.tsx` | component (state owner) | event-driven | `client.on('caps')` L770-775, `client.on('rights')` L679 | exact |
| `DesktopControlBar.tsx`, `DesktopPhoneLayer.tsx`, `DesktopPhoneBars.tsx` (prop pass-through) | component | props | `guest` prop chain: View L1497 → Layer L31 → Bars L42 → Menu L281; ControlBar L60/L629 | exact |
| `TESTING.md` §2, §4, §5 | doc | n/a | §2 note L36-40, §4 rows L1004/L1018/L1159, §5 Category BO L2938-2957 | exact |

## Pattern Assignments

### `internal/screencap/shortcuts.go` + reverse table in `keytable.go` (pure Go, transform)

**Analog:** `internal/screencap/keytable.go`. File header style (L1-9): a comment block saying what the file holds, that it is pure Go and tested everywhere, and the "dropped, never guessed" rule. Copy that tone; the unmapped-vk rule is the same.

Flag constants already exist (L16-25), reuse them, do not redefine:
```go
const (
	FlagAlphaShift = 0x10000
	FlagShift      = 0x20000
	FlagControl    = 0x40000
	FlagOption     = 0x80000
	FlagCommand    = 0x100000
	FlagNumericPad = 0x200000
	FlagFn         = 0x800000 // kCGEventFlagMaskSecondaryFn
)
```
Table shape (L37-46): `map[string]keyEntry{"KeyA": {"kVK_ANSI_A", 0x00}, ...}`. Lookup function shape (L106-111):
```go
// KeyCode returns the kVK for a W3C KeyboardEvent.code; ok is false for a code
// with no entry.
func KeyCode(code string) (vk uint16, ok bool) {
	e, ok := keyTable[code]
	return e.vk, ok
}
```
Reverse map: build once from `keyTable` (a vk appears once, guarded by `TestKeytable_UniqueAndNamed`), e.g. `var codeByVK = func() map[uint16]string {...}()`, with a `CodeForVK(vk uint16) (code string, ok bool)` mirroring `KeyCode`'s doc and signature. `modifierFlags` (L98-104) maps code → bit; the chord builder emits only the Left codes in order ControlLeft, AltLeft, ShiftLeft, MetaLeft, ignoring FlagFn, FlagNumericPad, FlagAlphaShift and any other bit.

`KeyFlags` (L27-35) is why Fn/NumPad are dropped from the reported chord: the injector re-adds them for arrows.

Parser input: bytes (JSON from the cgo side). Accept `enabled` as bool or 0/1 number, `value.parameters` as exactly three integers; anything else skips the id. Defaults table is a Go map keyed by symbolic id → {name, default keys, enabledByDefault}, plus fixed `appSwitcher`, `lockScreen`, `forceQuit`. Unknown-but-mappable ids go under `hotkey<id>`.

---

### `internal/screencap/shortcuts_test.go` + `testdata/` (test, fixture-driven)

**Analog (table-driven style):** `keytable_test.go` L15-30:
```go
func TestKeytable_KnownCodes(t *testing.T) {
	for _, c := range []struct {
		code string
		vk   uint16
	}{
		{"KeyA", 0x00}, {"Backspace", 0x33}, ...
	} {
		if vk, ok := KeyCode(c.code); !ok || vk != c.vk {
			t.Errorf("KeyCode(%q) = %#x, %v; want %#x, true", c.code, vk, ok, c.vk)
		}
	}
```
Also add a reverse round-trip check next to `TestKeytable_UniqueAndNamed` (L32-45): for every `keyTable` entry `CodeForVK(e.vk) == code`.

**Analog (fixture loading):** `internal/desktop/protocol_test.go:24-36` (`readGolden`): `os.ReadFile(path)` with a relative `testdata/...` path, `t.Fatal(err)` on read failure. No existing `internal/screencap/testdata/` directory; create it (Go ignores `testdata` for builds). Existing tracked testdata dirs: `internal/desktop/testdata/`, `internal/webserver/testdata/`.

Fixtures (one file each, or one JSON with named cases): defaults (empty dict), spec remap (79/81 = `[65535,123,9699328]`/`[65535,124,9699328]`), disabled id, `enabled`-only entry, vk 65535, unmapped vk, corrupt entry next to a good one, unknown id → `hotkey<id>`, integer vs bool `enabled`. Test file is pure Go (no `_darwin` suffix) so it needs no session.

---

### `internal/screencap/shortcuts_darwin.go` + `shortcuts_darwin.m` (cgo bridge, bytes out)

**Analog:** `pasteboard_darwin.go` L1-58 (the one existing bridge that hands a malloc'd buffer back to Go) plus `preflight_darwin.m` (smallest `.m`).

Go side header and call (pasteboard_darwin.go L8-16, L45-58):
```go
/*
#cgo darwin LDFLAGS: -framework AppKit
#include <stdlib.h>

int pc_pb_read(int maxBytes, int *outcome, char **text, int *n);
*/
import "C"
...
	if testing.Testing() {
		return "", ReadEmpty, ErrRefusedInTest
	}
	var out, n C.int
	var buf *C.char
	if rc := C.pc_pb_read(C.int(maxBytes), &out, &buf, &n); rc != 0 {
		return "", ReadEmpty, bridgeErr("reading the pasteboard", rc)
	}
	if buf != nil {
		defer C.free(unsafe.Pointer(buf))
		text = C.GoStringN(buf, n)
	}
```
For this phase use `-framework Foundation` (CFPreferences is CoreFoundation, NSJSONSerialization is Foundation) and `C.GoBytes(unsafe.Pointer(buf), n)` (as `media_darwin.go:790-791`). `bridgeErr` lives at `input_darwin.go:51-53`; `ErrRefusedInTest` at `screencap.go:117`.

ObjC side (pasteboard_darwin.m L75-83 malloc/memcpy hand-off; preflight_darwin.m L11-20 `@try/@catch` returning a negative code):
```objc
int pc_preflight(int *sr, int *ax, int *pe) {
	@try {
		...
		return 0;
	} @catch (NSException *e) {
		return -90001;
	}
}
```
```objc
	char *buf = malloc(bytes);
	if (buf == NULL) {
		return kPCPbNilErr;
	}
	memcpy(buf, [s UTF8String], bytes);
	*text = buf;
	*n = (int)bytes;
```
Wrap in `@autoreleasepool` (pasteboard L90). Body: `CFPreferencesAppSynchronize(CFSTR("com.apple.symbolichotkeys"))`, then `CFPreferencesCopyAppValue(CFSTR("AppleSymbolicHotKeys"), ...)`, bridge-transfer to `NSDictionary`, keys are NSString ids; `NSJSONSerialization dataWithJSONObject:` (NSNumber booleans serialize as true/false or 1/0, the parser accepts both). JSON route needs no new Go module.

**Testing.Testing() decision:** every other real read in screencap refuses under tests (`preflight_darwin.go:20-22`, `pasteboard_darwin.go:46-48`). A CFPreferences read is harmless, but the desktop Manager tests would then get host-dependent shortcuts in every own-account hello. Recommended: refuse under `testing.Testing()` like the others, so desktop tests inject a fake; a darwin-only `shortcuts_darwin_test.go` can assert the refusal (as `screencap_darwin_test.go` `TestListSurfaces_RefusesUnderTest`).

---

### `internal/desktop/manager.go` (wire type, Deps seam, own-account hello)

**Wire field analog** (L113-122): `Version` is the precedent for an own-account-only optional field:
```go
	// Version is the running Portty (own-account hello only): an open page that
	// was served by another version reloads once after an upgrade.
	Version string `json:"version,omitempty"`
```
Add `Shortcuts map[string]Shortcut `json:"shortcuts,omitempty"`` and the `Shortcut` struct exactly as spec §3 (`Keys []string `json:"keys"``, never nil: build with `[]string{}` for off). Where `Shortcut` lives: defining it in `screencap` and aliasing in desktop (`type Shortcut = screencap.Shortcut`) avoids a copy; precedent for an alias in desktop: `type EngineSummary = engineSummary` (`export_test.go`).

**Deps seam analog** (L196-210, comment style "nil means screencap.X, which refuses under tests, so tests inject a fake"):
```go
	// Pasteboard reads and writes the Mac's clipboard for a viewer's explicit
	// Copy and Paste; nil means screencap.NewPasteboard, which refuses under
	// tests, so tests inject a fake.
	Pasteboard PasteboardBridge
```
New: `Shortcuts func() (map[string]Shortcut, error)`. Default fill in `NewManager` (L520-553):
```go
	if d.Pasteboard == nil {
		d.Pasteboard = screencap.NewPasteboard()
	}
```

**Hello build** (L728-741), add after `Version: m.d.Version,` only when `rights&RightsControl != 0`; on error `slog.Debug(...)` and leave nil (log style: `slog.Error("desktop: viewer id", "err", err)` at L723):
```go
	rights := RightsOwnAccount
	hello := msgHello{
		Type: typeHello, V: ProtocolVersion, Viewer: id,
		Caps: map[string]int{"video": 1, "input": 1, "audio": 1, "unlock": 1},
		Rights: map[string]bool{ "control": rights&RightsControl != 0, ... },
		Version: m.d.Version,
	}
	if err := send(ctx, c, hello); err != nil {
```
A small helper (e.g. `m.shortcutsFor(r Rights) map[string]Shortcut`) serves hello and both rights sends (three call sites, so the helper is justified).

---

### `internal/desktop/guest_viewer.go` + `rights.go` (rights message)

`msgRights` (guest_viewer.go L51-55):
```go
// msgRights tells a guest what it may do now: the same map the hello carries.
type msgRights struct {
	Type   string          `json:"type"`
	Rights map[string]bool `json:"rights"`
}
```
Add `Shortcuts map[string]Shortcut `json:"shortcuts,omitempty"``. Send sites:
- admission, guest_viewer.go L169: `send(ctx, c, msgRights{Type: typeRights, Rights: rightsMap(rights)})`
- `SetRights`, rights.go L70: `_ = send(context.Background(), v.ws, msgRights{Type: typeRights, Rights: rightsMap(r)})` (runs after `m.rmu.Unlock()`, so the CFPreferences read is outside the lock, keep it that way).
The guest hello (view-only at knock) stays without the field.

---

### Daemon wiring (`internal/daemon/desktop_api.go` L530-536 / `desktop_share_api.go` L938-945)

```go
	deps := desktop.Deps{
		Bind: addr, MediaPort: port, NewSource: newSource, SourceConfig: screencap.DefaultConfig(),
		ConfigDir: a.engine.configDir, Version: BuildVersion, Notify: notifyDesktop,
	}
	a.wireGuestDeps(&deps)
	if desktopTestDeps != nil {
		desktopTestDeps(&deps)
	}
```
If `NewManager` defaults `d.Shortcuts` to the screencap reader (house pattern), the daemon needs no change. Only add `Shortcuts: screencap.ReadShortcuts` here if the planner chooses "nil means none". Daemon tests override via `desktopTestDeps` (`desktop_api_test.go:901-908`).

---

### Desktop tests (hello / rights with fake deps)

**Own-account hello:** extend or sit beside `fanout_test.go` `TestHello_RightsAndInputCap` (L380-408):
```go
	env := newTracerServer(t, func(_ *tracerEnv, d *desktop.Deps) { d.Version = "v9.9.9-rc.1" })
	...
	writeJSON(ctx, t, c, map[string]any{"type": "hello", "v": 1, "caps": map[string]int{"video": 1, "input": 1}})
	hello := readType(ctx, t, c, "hello")
	...
	if hello["version"] != "v9.9.9-rc.1" {
```
Three cases: fake returns a map (field present, JSON shape `{"keys":[...],"enabled":true}`, `keys` `[]` not `null` when off), fake returns error (field absent, hello still arrives and join works), and default under test (refuses, field absent).

**Guest rights:** `rights_test.go` `TestGuestRights_TracerControl` L18-55 with `newGuestEnv(t, mod func(*desktop.Deps))` (`guest_viewer_test.go:64`), `e.mgr.SetRights(g.viewerID(), true, false)`, `g.wait(t, "rights", rightsIs(true, false))`. Option pattern to copy (`guest_session_test.go:41-46`):
```go
func withGuestInput(fb *fakeInputBridge) func(*desktop.Deps) {
	return func(d *desktop.Deps) {
		d.Input = fb
		d.DisplayBounds = testDisplay
	}
}
```
Matcher pattern to copy for a `hasShortcuts(bool)` predicate (`guest_session_test.go:161-166`):
```go
func rightsIs(control, clipboard bool) func(map[string]any) bool {
	return func(m map[string]any) bool {
		r, _ := m["rights"].(map[string]any)
		return r["control"] == control && r["clipboard"] == clipboard
	}
}
```
Cases: admitted with control → rights carries shortcuts; admitted view-only → absent; SetRights on → present; SetRights off → absent; the guest hello never has it.

**Fake world:** `fakes_test.go` `world.opt()` (L55-112) sets each Deps func under `w.mu`; add `d.Shortcuts` there only if many tests need it, otherwise a per-test option like `withGuestInput`.

**Goldens:** `guest_golden_test.go` roundTrip (L32-45) compacts and compares JSON, so a new optional field leaves existing lines stable (omitempty). Add one line to `testdata/signal-guest-v1.jsonl` (format, line 5):
```json
{"name":"rights-control-and-clipboard","dir":"server","valid":true,"wire":{"type":"rights","rights":{"clipboard":true,"control":true,"surface":false}}}
```
e.g. `rights-control-with-shortcuts` with a `shortcuts` object, and a `hello-server-with-shortcuts` line in `signal-v1.jsonl` (line 8 format). Map key order: Go marshals maps sorted, so write fixture keys sorted or roundTrip fails. The hello case at L91-98 asserts a guest hello carries every right false; keep any shortcuts hello line in the own-account file, not the guest file. These files are also read by vitest (`desktopClient.test.ts`, `desktopClient.guest.test.ts`), so both sides catch drift.

---

### `frontend/src/lib/desktopClient.ts` (client state + events)

Types (L82-87, L108-113):
```ts
export interface DesktopCaps {
  audio: boolean
  unlock: boolean
  /** The running Portty version (own-account hello only; absent from older hosts and guests). */
  version?: string
}
```
Parser to copy (L390-393), strict, never trusts shape:
```ts
function parseRights(v: unknown): DesktopRights {
  const r = (isObj(v) ? v : {}) as Record<string, unknown>
  return { control: r.control === true, clipboard: r.clipboard === true, surface: r.surface === true }
}
```
`parseShortcuts(v): DesktopShortcuts | undefined`: drop entries whose `keys` is not a string array or `enabled` not boolean.

Event map (L181-200): add `shortcuts: DesktopShortcuts | null` beside `caps` and register it in the listener sets (L423 `rights: new Set(), caps: new Set(), ...`).

Handle (L816-849):
```ts
        case 'hello': {
          ...
          emit('rights', parseRights(m.rights))
          const caps = m.caps as Record<string, unknown> | undefined
          ...
          emit('caps', { audio: caps?.audio === 1, unlock: caps?.unlock === 1, ...(typeof m.version === 'string' && m.version ? { version: m.version } : {}) })
        ...
        case 'rights':
          if (guest) emit('rights', parseRights(m.rights))
          break
```
Per CONTEXT: hello with field sets, hello without clears (emit null); rights sets only when it carries the field. Note the `rights` case is guest-only today; own-account hosts never send `rights`, so keep the shortcuts branch inside that `if (guest)` or alongside it.

Tests: `desktopClient.test.ts:1156` (`e.client.on('caps', (c) => seen.push(c))`), guest: `desktopClient.guest.test.ts` `helloMsg` L134, `lastT(e).recv({ type: 'rights', rights: {...} })` L209, malformed L343-344.

---

### `frontend/src/components/DesktopSendKeysMenu.tsx` + test

Today's constants (L6-13) are the SKEY-02 fallback, keep exported:
```ts
export const CMD_TAB = ['MetaLeft', 'Tab']
export const CMD_SPACE = ['MetaLeft', 'Space']
export const LOCK_SCREEN = ['ControlLeft', 'MetaLeft', 'KeyQ']
export const MISSION_CONTROL = ['ControlLeft', 'ArrowUp']
export const PREVIOUS_SPACE = ['ControlLeft', 'ArrowLeft']
export const NEXT_SPACE = ['ControlLeft', 'ArrowRight']
```
Items (L54-74), `hint` already used on Lock Screen; captions via `{ kind: 'caption', text, id }` (L75); `inert` (L50) must still win:
```ts
  const items: ContextMenuEntry[] = [
    { label: 'Cmd+Tab', onSelect: () => sendChord(CMD_TAB), disabled: inert, describedBy, title },
    ...
  ]
  if (!guest) {
    items.push({ label: 'Lock Screen…', hint: 'Ctrl+Cmd+Q', separatorBefore: true, disabled: inert, ... })
```
Add an optional prop `shortcuts?: DesktopShortcuts | null` to `DesktopSendKeysMenuProps` (L17-32, JSDoc per prop). The confirm's `sendChord(LOCK_SCREEN)` (L106) must use the resolved lockScreen chord too. Hint renders in `ContextMenu.tsx:176` as `.desktop-menu__hint`. A small pure `chordHint(keys)` (glyph map) is easiest to test if exported from the menu file or a `lib/` file.

Test (`__tests__/DesktopSendKeysMenu.test.tsx`): `open(over)` L15-26 merges props, so run the chord table with `open()` and with `open({ shortcuts: remapped })`. Existing loop L80-91:
```ts
  for (const [label, codes] of [
    ['Mission Control', ['ControlLeft', 'ArrowUp']],
    ['Previous Space', ['ControlLeft', 'ArrowLeft']],
    ['Next Space', ['ControlLeft', 'ArrowRight']],
  ] as const) {
    it(`choosing ${label} taps ${codes.join('+')}`, () => {
      const p = open()
      click(byLabel(label))
      expect(p.sendChord).toHaveBeenCalledWith(codes)
```
The hint assertion L62 (`toBe('Ctrl+Cmd+Q')`) changes to `'⌃⌘Q'`. `byLabel` uses `startsWith`, so hints in the same element are fine; labels are read from `.desktop-menu__text` (L59).

---

### Mounts and prop flow (`DesktopView.tsx` → bars → menu)

State owner is `DesktopView.tsx`; copy the caps subscription (L770-775):
```ts
      client.on('caps', ({ audio, unlock, version }) => {
        if (!embedded) reloadIfHostUpgraded(version)
        setHasAudio(audio)
        setHasUnlock(unlock && !guest)
      }),
```
Add `client.on('shortcuts', setShortcuts)` in the same `offs` array (L675). Note the phone layer uses `phoneClient` (L1491) and the bar uses `clientRef`; both are the same client events path in DesktopView.

Copy the `guest` prop chain, the existing precedent for one value reaching all three mounts:
- Browser control bar + Desktop tab: `DesktopView.tsx:1607` `<DesktopControlBar ...>` → `DesktopControlBarProps` (L114, `guest?: boolean` L146) → `<DesktopSendKeysMenu ... guest={guest}>` (L625-635).
- iPhone: `DesktopView.tsx:1490` `<DesktopPhoneLayer ... guest={guest}>` → `DesktopPhoneLayerProps` (L22, `guest?` L31) → `<DesktopPhoneBars ... guest={guest}>` (L496-512) → `DesktopPhoneBarsProps` (`guest?` L42) → `<DesktopSendKeysMenu ... guest={guest}>` (L273-282).
The Desktop tab in the app uses the same `DesktopView` + `DesktopControlBar`, so no separate mount.

Tests that render these mounts and may need the new prop: `DesktopControlBar.test.tsx`, `DesktopControlBar.guest.test.tsx`, `DesktopPhoneBars.test.tsx`, `DesktopPhoneLayer.test.tsx`, `DesktopView.test.tsx`.

---

### `TESTING.md`

**§2 (L26-31 table + notes from L36):** bump the Go / vitest counts in the table and the Total, and add a `> Note: Portty Phase 25 (...)` paragraph at the top of the notes (newest first, L36 is Phase 24) in the house form: counts "(recounted from `git ls-files`)", "New Go: ...", "New vitest: ...", "Edited in place: file (`TestName`)", golden-file changes, "No build tags were added and `build.yml` is unchanged.", "Not automated: Section 5 Category BP, M-241..". `*_darwin_test.go` files compile on darwin only, say so as Phase 20's note did.

**§4 row format** (e.g. L1004, L1159; append after the Phase 24 CIFL-01 rows, before the BUG-07 note at ~L1172):
```
| DCTL-03 | internal/screencap/keytable_test.go | Go | Pre-v2.0: `TestKeyFlags_ArrowsCarryFnAndNumericPad` (a posted arrow carries ...) |
| DCTL-03 | frontend/src/components/__tests__/DesktopSendKeysMenu.test.tsx | vitest | Pre-v2.0 (edited in place): Mission Control, ... |
```
Columns: requirement ID (HKEY-01..06, SKEY-01..04), repo-relative path only, `Go`/`vitest`, "Phase 25" or "Phase 25 (edited in place): `TestName` (plain-words behaviour)". Run `bash tests/check-traceability-paths.sh`.

**§5:** new `### Category BP — Mac Shortcuts in Send Keys (Phase 25: HKEY-..., SKEY-...)` after Category BO (ends ~L2984, before `## 6.`). Item format (M-236, L2952-2956):
```
- **M-236** Send Keys → Next Space switches the remote Space (DCTL-03; the owner runs it).
  1. On the office Mac set up at least two Spaces. ...
  PASS when: ...
  - _Last run:_ ...
  - _Why not automatable:_ the real WindowServer's symbolic hotkeys; ... unit-tested (`TestKeyFlags_ArrowsCarryFnAndNumericPad`), and a test never posts real keys.
```
Next free number is **M-241**. For not-yet-run items use `_Last run:_ not yet run (Phase 26 runs it).`

## Shared Patterns

### Native read refuses under tests, Deps nil-default
**Source:** `preflight_darwin.go:20-22`, `pasteboard_darwin.go:46-48`; `manager.go:196-210, 551-553`
**Apply to:** shortcuts reader, Manager Deps
```go
	if testing.Testing() {
		return ..., ErrRefusedInTest
	}
```

### Optional wire field, protocol v unchanged
**Source:** `manager.go:120-121` (`Version ... omitempty`); goldens round-trip with `json.Compact` (`guest_golden_test.go:32-45`)
**Apply to:** `msgHello.Shortcuts`, `msgRights.Shortcuts`. Keep `Keys` without omitempty so off is `"keys":[]`.

### Strict client parsing
**Source:** `desktopClient.ts:390-393` (`=== true`, `isObj`)
**Apply to:** `parseShortcuts`

### Prop threading to every Send Keys mount
**Source:** the `guest` prop chain above
**Apply to:** `shortcuts` prop

## No Analog Found

| File | Role | Reason |
|---|---|---|
| `internal/screencap/shortcuts_other.go` (`//go:build !darwin`) | stub | `internal/screencap` has no non-darwin stubs; `internal/desktop` already calls darwin-only screencap symbols (`screencap.NewPasteboard`, `ListSurfaces`), and CI runs only `macos-latest` (`.github/workflows/build.yml:15`). The only `_other.go` in the repo, `internal/pty/reap_other.go`, has no build tag and is not a platform stub. Pure-Go parse + fixtures already run in CI; a stub adds nothing that builds today. Planner may skip it, or add it with `//go:build !darwin` returning `errors.New("screencap: shortcuts are macOS only")`. |

## Metadata

**Analog search scope:** `internal/screencap`, `internal/desktop` (+ testdata), `internal/daemon`, `internal/pty`, `frontend/src/lib`, `frontend/src/components` (+ `__tests__`), `TESTING.md`, `.github/workflows/build.yml`
**Files scanned:** ~40
**Pattern extraction date:** 2026-12-04
