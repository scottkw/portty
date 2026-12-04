# Phase 25: Mac Shortcuts in Send Keys - Research

**Researched:** 2026-12-04
**Domain:** Go host (cgo + CFPreferences) reporting macOS symbolic hot keys over the desktop signalling WebSocket; React viewer menu (Send Keys)
**Confidence:** HIGH for host wiring, wire shape, cgo read and test seams (all read in this session, the cgo read prototyped and run read-only); MEDIUM for the frontend route (read, not built); the symbolic ids and defaults are spec-given and cross-checked only against one real macOS 27.2 dictionary (Phase 26 owns the vanilla-Mac check)

<user_constraints>
## User Constraints (from CONTEXT.md)

### Locked Decisions

#### Decided autonomously
- [Wire] Q: "How do guests allowed control get the field, given their hello goes out view-only at the knock?" → Selected: "Send `shortcuts` in the hello when the viewer already holds control (own-account viewers). The `rights` message carries the same optional `shortcuts` field whenever it grants control (at admission and from `SetRights`), and omits it when control is absent. The web viewer stores shortcuts from whichever message arrives. Hello `v` (ProtocolVersion 1) unchanged." — the only way to reach a guest who is allowed control after the hello. It's additive and old viewers ignore it.
- [Read] Q: "How is the preference read, and is a System Settings change seen by the long-running daemon?" → Selected: "`CFPreferencesAppSynchronize(\"com.apple.symbolichotkeys\")` first, then `CFPreferencesCopyAppValue(\"AppleSymbolicHotKeys\", \"com.apple.symbolichotkeys\")`, in the daemon (the capture host, the user session). Read freshly on every own-account hello and on every control-granting `rights` message. No cache, no watcher." — CFPreferences caches per process; synchronize drops the cache.
- [Parse] Q: "Where does the logic live?" → Selected: "All parse logic in pure Go, testable without cgo (and on any GOOS). cgo only for the read: it turns the CF dictionary into bytes (e.g. JSON via NSJSONSerialization, or an XML plist) that the pure-Go parser takes. A non-darwin build returns a read error (field omitted)." — fixtures can then be plain files in testdata and run in CI without a session.
- [Table] Q: "Which ids and defaults?" → Selected: "Exactly the spec's table (section 2), plus the fixed `appSwitcher` = MetaLeft Tab, `lockScreen` = ControlLeft MetaLeft KeyQ, `forceQuit` = AltLeft MetaLeft Escape." — spec-given.
- [Chord] Q: "How are modifier bits and keys turned into a chord?" → Selected: "Drop Fn 0x800000 and NumericPad 0x200000. Modifiers in the order Control (ControlLeft), Option (AltLeft), Shift (ShiftLeft), Command (MetaLeft), then the key. The key's W3C code comes from the reverse of `internal/screencap/keytable.go` (vk → code)." — matches today's chord arrays and `keytable.go` already re-adds Fn/NumPad to posted arrows.
- [Failure] Q: "What does a read failure do?" → Selected: "Omit the field, log one debug line, and send the hello / rights message as normal." — HKEY-06.
- [Tests] Q: "What fixtures?" → Selected: "Fixture-based unit tests for every case the spec lists: defaults (ids missing), the remapped Ctrl+Cmd+Arrow Spaces case (79/81 = (65535, 123|124, 9699328)), a disabled id, an unmapped key (dropped), a corrupt entry (skipped while others are still reported). Plus hello/rights encoding tests: present with control, absent without, read failure leaves it out and the hello still succeeds." — spec section 4.
- [Web] Q: "How does the web viewer use them?" → Selected: "`desktopClient.ts` keeps `shortcuts` on client state next to caps/rights. `DesktopSendKeysMenu.tsx` maps Cmd+Tab → appSwitcher, Cmd+Space → spotlight, Mission Control → missionControl, Previous/Next Space → spaceLeft/spaceRight, Lock Screen → lockScreen. It sends the reported `keys` when present and enabled, falls back to today's constants when the field or the action is absent (SKEY-02), disables an item reported off with the caption \"Turned off on this Mac\" (SKEY-03), and shows the chord as a hint, e.g. \"Previous Space ⌃⌘←\" (SKEY-04). The existing test table runs once without shortcuts and once with a remapped fixture." — spec + requirements.
- [Phone] Q: "Does the iPhone viewer have its own Send Keys chord constants?" → Selected: "No. Checked: `DesktopPhoneLayer.tsx` / `desktopPhoneInput.ts` only name modifier codes for the sticky modifier keys; the iPhone bars mount the same `DesktopSendKeysMenu`. Routing the menu through the lookup covers all three surfaces, so make sure every mount passes the shortcuts." — one change covers all.

#### Edge cases settled from a real `com.apple.symbolichotkeys` (macOS 27.2, read-only `defaults export` on the dev host)
The dev host's own preferences match the spec's example: 79 and 81 are `(65535, 123|124, 9699328)`, enabled. They also show shapes the spec does not mention:
- An entry with only `enabled` and no `value` (ids 15–26 there). `enabled` false → report off. `enabled` true with no value → use the default keys for that id if we know one, else skip the id.
- `virtualKey` 65535 (no key assigned, e.g. 160 `(65535, 65535, 0)` enabled true) → report off: `{keys: [], enabled: false}`.
- `enabled` may decode as bool or as 0/1 integer. Accept both.
- Off is always `{keys: [], enabled: false}` (the spec says keys are empty when off), including the off-by-default ids (desktop1..9, launchpad, notificationCenter, doNotDisturb) when they are missing.
- A corrupt entry (wrong types, parameters not three integers) is left out of the map. The viewer falls back to its own default for that action. An unmapped `virtualKey` is likewise left out.
- Ids present in the dictionary but not in the table are reported when their key maps, under the stable name `hotkey<id>` (e.g. `hotkey80`). The spec asks for them ("plus any other id present ... that maps to a known code").
- Unknown modifier bits beyond the four modifiers and Fn/NumPad (e.g. CapsLock 0x10000) are ignored.
- Ids and defaults could not be checked against a vanilla 27.2 here: the VMs are stopped, and booting one rejoins the tailnet. The Phase 26 remapped-VM check confirms them on a real Mac.

#### Hint and caption (UI)
- The hint is the chord in Mac symbols, modifiers in ⌃ ⌥ ⇧ ⌘ order, then the key glyph (← → ↑ ↓, Space → "Space", Tab → ⇥, Escape → ⎋, letters/digits as their character, F-keys as "F11"). It is drawn in the existing `ContextMenu` `hint` slot, so the label stays exactly as today ("Previous Space") and the hint reads "⌃⌘←".
- The hint shows the chord that will actually be sent: the reported one, or today's fallback. Lock Screen's hint changes from "Ctrl+Cmd+Q" to "⌃⌘Q" for consistency.
- An item reported off is disabled, and its hint slot reads "Turned off on this Mac" (that's the caption). It sends nothing. Window-share and disabledReason greying still win over all of this.
- Client state: a new connection starts with no shortcuts. A hello with the field sets them, and a hello without it clears them. A `rights` message sets them only when it carries the field. A rights message without it (control taken away) leaves them as they are, because the menu is inert without control anyway.

### Claude's Discretion
- Exact file split between `internal/screencap` (read + reverse keytable + parse) and `internal/desktop` (wire type, Manager dependency), and how the daemon injects the reader. Follow the existing deps pattern (`m.d`).
- Whether the cgo bridge serializes to JSON or to an XML plist. Pick the smaller dependable route with no new module dependency.
- Plan and wave split. Host and web work touch disjoint files and can run in parallel.

### Deferred Ideas (OUT OF SCOPE)
- New Send Keys items for the other reported actions (Show Desktop, desktops 1–9, screenshots). The host already reports them, so this needs no host change later.
- Checking ids and defaults on a vanilla macOS install. Phase 26 runs the remapped-VM and office Mac check.
</user_constraints>

<phase_requirements>
## Phase Requirements

| ID | Description | Research Support |
|----|-------------|------------------|
| HKEY-01 | Read `com.apple.symbolichotkeys` for the logged-in user, freshly on every connect | "The cgo read" (JSON route, prototype verified on this host); `Deps.Shortcuts` called once per own-account hello and per control-granting rights message; fresh-read counting fake |
| HKEY-02 | Report every action in the spec table under a stable name, missing ids get the macOS default, plus the fixed three | "Defaults table" (29 entries from `{}`: 26 table actions + 3 fixed); `hotkey<id>` for extras |
| HKEY-03 | Off reported as off; remapped reported with new keys; Ctrl+Cmd+Arrow example is the test | Parser rules + fixtures; real-data cross-check of ids 28-31, 60/61, 64/65, 79-82, 118-121, 160, 184 |
| HKEY-04 | Optional `shortcuts` field of the hello; `v` unchanged; old viewers ignore it | `msgHello`/`msgRights` additions with `omitempty`; golden lines |
| HKEY-05 | Only viewers that can send input get it | Four send sites table; `shortcutsFor(rights)` is the single gate |
| HKEY-06 | Read failure: field omitted, one debug line, viewer still connects | `slog.Debug("desktop: shortcuts unreadable", ...)`; `logSink` capture pattern exists |
| SKEY-01 | Each item sends the reported chord for its action | `DesktopSendKeysMenu` action table + `shortcuts` prop through two mounts |
| SKEY-02 | Mac that reports nothing: today's chords | Fallback to existing constants; first run of the existing test table unchanged |
| SKEY-03 | Item reported off: disabled, caption "Turned off on this Mac" | `ContextMenuItem.disabled` + `hint` slot |
| SKEY-04 | Each item shows the chord as a hint | Glyph helper in a new pure lib; two existing tests assert the old hint state and must be edited |
</phase_requirements>

## Summary

The host work is small and well-seeded by existing patterns. `internal/desktop` already imports `internal/screencap` for every native read through `Deps` seams that default to the screencap function when nil (`internal/desktop/manager.go:469-553`), and the daemon builds `desktop.Deps` at `internal/daemon/desktop_api.go:530-538` without wiring those defaults. A new `Deps.Shortcuts func() (map[string]Shortcut, error)` therefore needs no daemon edit: `NewManager` fills the nil with `screencap.ReadShortcuts`, which refuses under `testing.Testing()` like every other bridge, so every existing hello/golden test stays byte-identical. Four places send a hello or rights message (own-account hello, guest knock hello, admission rights, `SetRights`); exactly three change, and one helper gates all three on `RightsControl`.

The cgo read should serialize to JSON through `NSJSONSerialization`. There is precedent (`pc_list_surfaces`, `internal/screencap/media_darwin.m:1226`), no plist library exists in `go.mod`, and I ran a scratch prototype read-only against this host: `AppleSymbolicHotKeys` is an `__NSDictionaryI` of 31 string-keyed entries, `isValidJSONObject` is true, `enabled` serializes as JSON `true`/`false`, parameters as integers. Two traps were reproduced: a dictionary holding `NSData` throws `NSInvalidArgumentException` (not an `NSError`), and an absent key/domain returns NULL, which must become `{}` (all defaults), not an error.

On the viewer, `desktopClient.ts` has no state object; it emits typed events. Add one `shortcuts` event (value or `null`), emitted at every hello and from a guest `rights` message only when it carries the field; `DesktopView` keeps it in state and passes it to exactly two `DesktopSendKeysMenu` mounts (`DesktopControlBar`, and `DesktopPhoneBars` via `DesktopPhoneLayer`'s `bars`). Showing the hint on every item (the fallback chord too) breaks two existing assertions, listed under Pitfalls.

**Primary recommendation:** Put the wire type, defaults table, parser and reverse keytable in pure Go in `internal/screencap` (`hotkeys.go`, `keytable.go`), the cgo JSON read in `hotkeys_darwin.go/.m` with a `!darwin` stub, a `Shortcuts` dep in `internal/desktop` defaulting to `screencap.ReadShortcuts`, one `shortcutsFor(rights)` helper at the three send sites, and a `shortcuts` event plus prop route on the frontend. Host and web plans touch disjoint files and can run in parallel.

## Architectural Responsibility Map

| Capability | Primary Tier | Secondary Tier | Rationale |
|------------|-------------|----------------|-----------|
| Read the symbolic hot keys | Host daemon (Go + cgo, user session) | — | Only the Mac's own session can read its preferences; the daemon is the capture host |
| Parse, defaults, key-code reverse map | Host daemon, pure Go (`internal/screencap`) | — | Testable in CI with file fixtures; spec says clients get names, not ids |
| Decide who gets the field (control only) | Host daemon (`internal/desktop`) | — | The daemon owns rights; a modified page must not be able to ask for more |
| Deliver the field | Signalling WebSocket (hello, rights) | Peer proxy (raw frame copy) | Additive JSON; the Portty app's proxy copies frames untouched (`internal/daemon/remote_desktop_ws_proxy.go:159-160`) |
| Hold shortcuts per connection | Viewer page (`desktopClient.ts` event, `DesktopView` state) | — | Each Mac can differ; state follows the connection |
| Resolve chord, hint, off state | Viewer page (`DesktopSendKeysMenu`) | — | Fallback for old Macs lives in the viewer; `sendChord` sends it as reported |

## Standard Stack

No new modules on either side. Everything below is already in the repo. [VERIFIED: go.mod, no plist entry: `grep -in plist go.mod go.sum` returned nothing]

### Core
| Library | Version | Purpose | Why Standard |
|---------|---------|---------|--------------|
| Go | go1.26.11 (`GOTOOLCHAIN=go1.26.11`) | host code and tests | go.mod pins `toolchain go1.26.11` (line 5), `go version` printed `go1.26.11 darwin/arm64` |
| `log/slog` | stdlib | the one debug line | the package's logging convention (see Logging) |
| `encoding/json` | stdlib | parse the cgo JSON, encode the wire | `map` keys encode sorted, so output is deterministic |
| Foundation / CoreFoundation | macOS SDK | `CFPreferences*`, `NSJSONSerialization` | `-framework Foundation` already linked by `media_darwin.go` |
| vitest + React Testing via `react-dom/client` `act` | repo's `^4.1.0` | viewer tests | existing menu tests use exactly this |

### Alternatives Considered
| Instead of | Could Use | Tradeoff |
|------------|-----------|----------|
| NSJSONSerialization → JSON | `CFPropertyListCreateData` XML → Go | Needs a hand-written plist parser (no module). JSON is already decoded by stdlib. Rejected. |
| nil Deps default = screencap read | daemon passes `Shortcuts: screencap.ReadShortcuts` explicitly | Equivalent in production; the nil-default matches every other bridge and needs no `internal/daemon` edit. Recommended. |

**Installation:** none.

**Version verification:** `GOTOOLCHAIN=go1.26.11 go build ./...` succeeded (only the pre-existing `ld: warning: ignoring duplicate libraries: '-lobjc'`); `go vet ./internal/screencap ./internal/desktop ./internal/daemon` is clean; `GOOS=linux CGO_ENABLED=0 go vet ./internal/screencap` is clean. [VERIFIED: ran this session]

## Package Legitimacy Audit

No external packages are installed by this phase (Go standard library, existing macOS frameworks, existing frontend dependencies only). The audit is not applicable. Packages removed [SLOP]: none. Packages flagged [SUS]: none.

## Architecture Patterns

### System Architecture Diagram

```
 System Settings / defaults          ~/Library/Preferences (cfprefsd)
        |  writes                              ^
        v                                      | CFPreferencesAppSynchronize + CopyAppValue
 com.apple.symbolichotkeys  <-----------  hotkeys_darwin.m  (pc_symbolic_hotkeys -> JSON bytes)
                                                |
                                      screencap.ReadShortcuts()      [refuses under testing.Testing()]
                                                |  ParseSymbolicHotKeys(json)  (pure Go: defaults + reverse keytable)
                                                v
                                    Deps.Shortcuts() -> map[string]Shortcut
                                                |
            +-----------------------------------+-----------------------------------+
            |                                   |                                   |
   ServeDesktopViewerAs                ServeGuestViewer                         SetRights
   own-account hello                   admission rights msg                    rights msg (control on)
   (always control)                    (only if Grants has control)            (only if control = true)
            |      view-only guest hello and rights-without-control carry NO field  |
            +-----------------------------------+-----------------------------------+
                                                v
                    WebSocket JSON  (Portty app Desktop tab: raw copy through the daemon's proxy)
                                                v
        desktopClient.ts  hello -> emit('shortcuts', parsed | null)   guest rights -> emit only if field present
                                                v
        DesktopView state  ->  DesktopControlBar  -> DesktopSendKeysMenu   (browser bar, app Desktop tab)
                           ->  DesktopPhoneLayer.bars -> DesktopPhoneBars -> DesktopSendKeysMenu   (iPhone)
                                                v
        item = reported keys if present+enabled | today's constant if absent | disabled "Turned off on this Mac"
        hint = glyphs of the chord that will be sent   -> sendChord(keys) sent exactly as reported
```

### Recommended file split (answers question 1)

```
internal/screencap/
├── keytable.go            # + CodeForKey(vk uint16) (code string, ok bool): reverse of keyTable (pure Go)
├── hotkeys.go             # pure Go, NO build tag: Shortcut wire type, defaults table, fixed three,
│                          #   ParseSymbolicHotKeys([]byte) (map[string]Shortcut, error),
│                          #   ReadShortcuts() (testing.Testing() guard, then readSymbolicHotKeys + parse)
├── hotkeys_darwin.go      # cgo: readSymbolicHotKeys() ([]byte, error)
├── hotkeys_darwin.m       # pc_symbolic_hotkeys(char **json, int *n)
├── hotkeys_other.go       # //go:build !darwin : readSymbolicHotKeys returns an error (field omitted)
└── testdata/              # symbolichotkeys-*.json fixtures (the dir does not exist yet)
internal/desktop/
├── shortcuts.go           # type Shortcut = screencap.Shortcut ; (m *Manager) shortcutsFor(r Rights) map[string]Shortcut
├── manager.go             # msgHello.Shortcuts, Deps.Shortcuts, NewManager default, own-account hello
├── guest_viewer.go        # msgRights.Shortcuts, admission rights send
└── rights.go              # SetRights send
```

Why the parser sits in `screencap` and not `desktop`: CONTEXT locks "pure Go, testable ... on any GOOS". `internal/desktop` does not compile off darwin today (`GOOS=linux CGO_ENABLED=0 go build ./internal/desktop` fails with `undefined: screencap.PhysicalReading`, `screencap.ReadOutcome`, `screencap.MouseKind`, `screencap.TopWindow`), while `internal/screencap` does (the same command built it, and `go vet` is clean). `type Shortcut = screencap.Shortcut` in desktop gives `msgHello` the spec's type name with no conversion loop. [VERIFIED: ran both commands this session] CI is a single macOS leg (`.github/workflows/build.yml:10-17`, `go test -race -short ./...`), so the `!darwin` stub is cheap insurance, not a CI need.

### Pattern 1: Deps seam with a screencap default, refused under test
**What:** every host read is a `Deps` func whose nil falls to a screencap function in `NewManager`; screencap bridges return `ErrRefusedInTest` under `testing.Testing()`.
**Evidence:** `Deps` carries `Version      string           // the running Portty, sent in the own-account hello` (`manager.go:184`); defaults block `if d.Lock == nil { d.Lock = defaultLock }` (`manager.go:485-487`), with `defaultLock          = screencap.SessionLocked` (`manager.go:262`); `ErrRefusedInTest = errors.New("screencap: real capture refused in tests")` (`internal/screencap/screencap.go:117`); `if testing.Testing() { return "", ReadEmpty, ErrRefusedInTest }` (`pasteboard_darwin.go:46-47`). [VERIFIED: files read this session]
**Example:**
```go
// internal/desktop/manager.go (Deps): the host's configured system shortcuts for the hello and rights messages.
// nil means screencap.ReadShortcuts, which refuses under tests, so no test depends on the dev host's preferences.
Shortcuts func() (map[string]Shortcut, error)

// NewManager, with the other defaults:
if d.Shortcuts == nil {
	d.Shortcuts = screencap.ReadShortcuts
}

// internal/desktop/shortcuts.go
// shortcutsFor is the shortcuts field of a message to a viewer holding rights r: nil without control,
// and nil (one debug line) when the read fails, so the message still goes out.
func (m *Manager) shortcutsFor(r Rights) map[string]Shortcut {
	if r&RightsControl == 0 {
		return nil
	}
	s, err := m.d.Shortcuts()
	if err != nil {
		slog.Debug("desktop: shortcuts unreadable", "err", err)
		return nil
	}
	return s
}
```

### Pattern 2: every send site (answers question 3)

| Site | Where | Today | Change |
|------|-------|-------|--------|
| Own-account hello | `internal/desktop/manager.go:730-740` (`hello := msgHello{... Version: m.d.Version,}` then `send(ctx, c, hello)`) | `rights := RightsOwnAccount` (line 729), so control is always held | add `Shortcuts: m.shortcutsFor(rights)` to the literal |
| Guest hello at the knock | `internal/desktop/guest_viewer.go:124-128` (`Rights: rightsMap(RightsViewOnly), // the rights message follows an admission`) | view-only | **no change**: HKEY-05, the field must stay absent here |
| Admission rights | `internal/desktop/guest_viewer.go:164-169` (`rights := out.Grants & (RightsControl | RightsClipboard)` then `msgRights{Type: typeRights, Rights: rightsMap(rights)}`) | grants may include control on a re-admission | add `Shortcuts: m.shortcutsFor(rights)` |
| `SetRights` | `internal/desktop/rights.go:70` (`_ = send(context.Background(), v.ws, msgRights{Type: typeRights, Rights: rightsMap(r)})`) | after the locks are released | add `Shortcuts: m.shortcutsFor(r)`; this runs after `m.rmu.Unlock()` (line 62) so no Manager lock is held across the read |

Wire types (verbatim today): `msgHello` is declared at `manager.go:113-123` with `Caps map[string]int `json:"caps,omitempty"``, `Rights map[string]bool `json:"rights,omitempty"``, `Version string `json:"version,omitempty"``; `msgRights` at `guest_viewer.go:52-55` is `Type string `json:"type"`` and `Rights map[string]bool `json:"rights"``; `typeRights    = "rights"` (`guest_viewer.go:37`). Add `Shortcuts map[string]Shortcut `json:"shortcuts,omitempty"`` to both. A nil or empty map is omitted by `omitempty`, so with no reader result both messages marshal byte-identically to today. Nothing else constructs or parses these types: `grep -rn "msgHello\|msgRights\|typeRights\|typeHello" internal cmd` shows only the four send sites, `protocol_test.go:276-303`, `guest_golden_test.go:68-92` and `unlock_golden_test.go:31`. [VERIFIED: grep + reads this session]

The Portty app's Desktop tab reaches a peer through a loopback proxy that copies frames raw (`go copyWS(ctx, upstream, clientConn, "client", errc)` and the reverse, `remote_desktop_ws_proxy.go:159-160`), so the new field passes through unchanged. Both legs keep the 32768-byte read limit (`manager.go:90` `readLimit    = 32768`; proxy header comment). A full report is 29 entries at roughly 60-100 bytes each, an estimate of about 3 KB [ASSUMED]; pin it with a test that asserts the marshalled hello from `{}` is under 8 KiB.

### Pattern 3: the parser (pure Go)

Decode in two levels so one corrupt entry never fails the batch:
```go
// Top level: a JSON object keyed by id. A non-object is an error (the read failed).
var top map[string]json.RawMessage
// Per entry: decode with RawMessage fields, accept enabled as bool or 0/1 number,
// require "parameters" to be exactly three integral numbers (decode as json.Number or float64 and check ==math.Trunc).
```
Rules (all from CONTEXT, restated as the implementation contract):
1. Start from the defaults table (26 table actions) plus the fixed three; an absent id keeps its default (`desktop1..9`, `launchpad`, `notificationCenter`, `doNotDisturb` default **off** = `{Keys: []string{}, Enabled: false}`).
2. Entry present for a table id: `enabled` false → off. `enabled` true with no `value` → default keys for that id, enabled (for the off-by-default ids whose default is "no key", this stays off). With `value`: `virtualKey` 65535 → off; unmapped vk (`CodeForKey` false) or a modifier code as the key → leave the action out of the map (viewer falls back); corrupt entry (wrong types, not three integers) → leave out.
3. Chord: mask & ^(FlagFn|FlagNumericPad); modifiers in order Control→`ControlLeft`, Option→`AltLeft`, Shift→`ShiftLeft`, Command→`MetaLeft`; then the key code. Ignore every other bit (CapsLock 0x10000 etc.).
4. Unknown ids: report as `hotkey<id>` only when the entry has a value whose key maps; recommended: `enabled` false with a mapped value → `{Keys: [], Enabled: false}` (see Open Question 2).
5. The fixed three are always `Enabled: true` and are not read from the dictionary.
6. `Keys` must never be nil (see Pitfall 1).

Flag constants (verbatim, `keytable.go:19-25`): `FlagAlphaShift = 0x10000`, `FlagShift      = 0x20000`, `FlagControl    = 0x40000`, `FlagOption     = 0x80000`, `FlagCommand    = 0x100000`, `FlagNumericPad = 0x200000`, `FlagFn         = 0x800000 // kCGEventFlagMaskSecondaryFn`. [VERIFIED: internal/screencap/keytable.go:19-25]

Reverse keytable: `keyTable` is `map[string]keyEntry` with `keyEntry{name string; vk uint16}` (`keytable.go:33-45`). `TestKeytable_UniqueAndNamed` (`keytable_test.go:34`) asserts a vk appears once, so `CodeForKey` built in an `init`/package var is well defined. Real check: vk 123 → `"ArrowLeft"` (`"ArrowLeft": {"kVK_LeftArrow", 0x7B}`), 124 → `"ArrowRight"`, 49 → `"Space"` (`0x31`), 20/21/23 → `Digit3/4/5` (`0x14`, `0x15`, `0x17`), 103 → `"F11"` (`0x67`). Unmapped test vk: `0x3F` (kVK_Function) has no entry. [VERIFIED: keytable.go read in full; 0x3F and 0x6E do not appear]

### Defaults table (stable names, from the spec, `HOST-SHORTCUTS-SPEC.md:57-81`)

Chord order is Control, Option, Shift, Command, key (so Cmd+Opt+Space is `["AltLeft","MetaLeft","Space"]`).

| Action | id | Default keys | Default |
|---|---|---|---|
| missionControl | 32 | ControlLeft ArrowUp | on |
| appWindows | 33 | ControlLeft ArrowDown | on |
| showDesktop | 36 | F11 | on |
| spotlight | 64 | MetaLeft Space | on |
| finderSearch | 65 | AltLeft MetaLeft Space | on |
| spaceLeft / spaceRight | 79 / 81 | ControlLeft ArrowLeft / ArrowRight | on |
| desktop1..desktop9 | 118..126 | ControlLeft Digit1..Digit9 | **off** |
| inputSourcePrevious | 60 | ControlLeft Space | on |
| inputSourceNext | 61 | ControlLeft AltLeft Space | on |
| screenshotScreen | 28 | ShiftLeft MetaLeft Digit3 | on |
| screenshotScreenClipboard | 29 | ControlLeft ShiftLeft MetaLeft Digit3 | on |
| screenshotArea | 30 | ShiftLeft MetaLeft Digit4 | on |
| screenshotAreaClipboard | 31 | ControlLeft ShiftLeft MetaLeft Digit4 | on |
| screenshotToolbar | 184 | ShiftLeft MetaLeft Digit5 | on |
| launchpad / notificationCenter / doNotDisturb | 160 / 163 / 175 | none | **off** |
| appSwitcher (fixed) | — | MetaLeft Tab | on |
| lockScreen (fixed) | — | ControlLeft MetaLeft KeyQ | on |
| forceQuit (fixed) | — | AltLeft MetaLeft Escape | on |

`{}` in → 29 entries out (26 + 3). The ids and defaults are [CITED: HOST-SHORTCUTS-SPEC.md section 2], which itself says they are "well known but undocumented by Apple". Cross-check against the real macOS 27.2 dictionary on this host (read-only, my scratch program, ids with values): 28 `(51,20,1179648)` = Shift+Cmd+Digit3; 29 `(51,20,1441792)` = Ctrl+Shift+Cmd+Digit3; 30/31 vk 21 = Digit4 with the same masks; 184 `(53,23,1179648)` = Shift+Cmd+Digit5; 60 `(32,49,262144)` = Ctrl+Space; 61 `(32,49,786432)` = Ctrl+Opt+Space; 64 `(32,49,1048576)` = Cmd+Space enabled; 65 `(32,49,1572864)` = Opt+Cmd+Space enabled; 79/81 `(65535,123|124,9699328)` enabled; 118-121 `(65535,18..21,262144)` = Ctrl+Digit1..4 (enabled 0); 160 and 164 `(65535,65535,0)`. Ids 32, 33, 36, 163, 175 are absent from this host's dictionary, so they exercise the "missing means default" rule. Note ids 28-31, 60, 61, 184 are `enabled = 0` here although the spec lists a default chord: both enabled and disabled must come straight from the entry. [VERIFIED: scratch `list.m` run read-only this session; values quoted from its output]

### Anti-Patterns to Avoid
- **Treating an absent `AppleSymbolicHotKeys` as a read error:** a Mac that was never customized may have no such key; that means all defaults, not "report nothing" (Pitfall 2).
- **Letting the viewer swap Ctrl/Cmd on a reported chord:** `sendChord` does not apply the swap (`desktopInput.ts` `sendChord`, lines 473-487: it encodes each code as given), so a reported chord goes out exactly as reported. Do not route it through `swapCode`.
- **Caching the read in the Manager:** locked decision is no cache, no watcher; a test must prove one read per hello.
- **A second hardcoded copy of the chords in the iPhone files:** there is none (CONTEXT, checked); do not add one.

## Don't Hand-Roll

| Problem | Don't Build | Use Instead | Why |
|---------|-------------|-------------|-----|
| Plist parsing | an XML plist parser in Go | `NSJSONSerialization` on the CF dictionary | no plist module in `go.mod`; JSON precedent in `pc_list_surfaces` |
| CF memory management | manual `CFRelease` bookkeeping | `CFBridgingRelease(CFPreferencesCopyAppValue(...))` under ARC | `CopyAppValue` follows the Copy rule (+1); the package builds with `-fobjc-arc` |
| vk → W3C code | a second table | reverse of `keyTable` in `keytable.go` | one source; `TestKeytable_MatchesEventsH` already guards the vks against the SDK header |
| Mac-symbol hint rendering | per-menu string concatenation | one pure `lib/macShortcuts.ts` glyph helper with its own test | the same glyph rules serve every item and later items |
| Wire-field validation | trusting `shortcuts` JSON in the page | a `parseShortcuts` that builds a `Map` from a bounded, validated copy | untrusted-shape input; avoids `__proto__` and size problems (Security) |

**Key insight:** the risky parts (kVK values, the modifier ordering, the Fn/NumPad drop) already exist as tested single sources of truth; this phase only reverses and reorders them.

## The cgo read (answers question 2)

### Structure of existing bridges (verified)
- Pairs of `<name>_darwin.go` (cgo preamble with C prototypes, `import "C"`) and `<name>_darwin.m`. The package-wide flags come from `media_darwin.go`: `#cgo darwin CFLAGS: -x objective-c -fobjc-arc` and `#cgo darwin LDFLAGS: -framework ScreenCaptureKit -framework VideoToolbox -framework CoreMedia -framework CoreVideo -framework CoreGraphics -framework ImageIO -framework Foundation` (`media_darwin.go:11-12`); `pasteboard_darwin.m` states "Compiled by cgo with ARC on (media_darwin.go sets the flags)".
- Every C function returns 0 or a negative error code, wraps its body in `@autoreleasepool { @try { ... } @catch (NSException *e) { return kXxxExceptionErr; } }`, and uses file-local enums for codes (`-90001`, `-90101`, `-90201`, `-90301`, `-90401` are taken; use `-90501` and up).
- Byte results cross as `char **` plus `int *n` filled with `malloc`+`memcpy`; Go does `defer C.free(unsafe.Pointer(out))` and `C.GoBytes(unsafe.Pointer(out), n)` (`media_darwin.go:821-830`, `pasteboard_darwin.go:50-57`). Go errors are `fmt.Errorf("screencap: %s failed (code %d)", what, int32(rc))` (`bridgeErr`, `input_darwin.go:51`).
- `sys_darwin.go` already links `-framework CoreFoundation`; the new file only needs `#cgo darwin LDFLAGS: -framework Foundation`.

### Recommended C (JSON route)
```objc
// hotkeys_darwin.m: the user's symbolic hot keys as JSON in a malloc'd buffer the caller frees.
#import <Foundation/Foundation.h>
#include <stdlib.h>
#include <string.h>

enum { kPCHotkeyExceptionErr = -90501, kPCHotkeyTypeErr = -90502, kPCHotkeyJSONErr = -90503, kPCHotkeyNilErr = -90504 };

// Keeps only what JSON can hold (string-keyed dictionaries, arrays, strings, finite numbers, booleans);
// anything else (NSData, NSDate, NaN) is dropped, because NSJSONSerialization throws on it.
static id pcHotkeySafe(id v, int depth) { /* recursive, depth cap 8 */ }

int pc_symbolic_hotkeys(char **json, int *n) {
	@autoreleasepool {
		@try {
			CFStringRef app = CFSTR("com.apple.symbolichotkeys");
			CFPreferencesAppSynchronize(app); // drops this process's cache; the result is not an error signal
			id v = CFBridgingRelease(CFPreferencesCopyAppValue(CFSTR("AppleSymbolicHotKeys"), app)); // +1, ARC owns it now
			if (v == nil) v = @{};            // never customized: every id keeps its macOS default
			if (![v isKindOfClass:[NSDictionary class]]) return kPCHotkeyTypeErr;
			id safe = pcHotkeySafe(v, 0);
			if (![NSJSONSerialization isValidJSONObject:safe]) return kPCHotkeyJSONErr;
			NSError *err = nil;
			NSData *data = [NSJSONSerialization dataWithJSONObject:safe options:0 error:&err];
			if (data == nil) return kPCHotkeyJSONErr;
			*json = malloc(data.length > 0 ? data.length : 1);
			if (*json == NULL) return kPCHotkeyNilErr;
			memcpy(*json, data.bytes, data.length);
			*n = (int)data.length;
			return 0;
		} @catch (NSException *e) {
			return kPCHotkeyExceptionErr;
		}
	}
}
```
Go side: `readSymbolicHotKeys()` in `hotkeys_darwin.go` does `var out *C.char; var n C.int; rc := C.pc_symbolic_hotkeys(&out, &n)`, errors through a `bridgeErr`-style message, `defer C.free(unsafe.Pointer(out))`, returns `C.GoBytes`. The exported `ReadShortcuts()` in no-tag `hotkeys.go` starts with `if testing.Testing() { return nil, ErrRefusedInTest }`, then `readSymbolicHotKeys` then `ParseSymbolicHotKeys`. `hotkeys_other.go` (`//go:build !darwin`) returns an error from `readSymbolicHotKeys`.

### Verified behaviour (scratch prototype, read-only, this host, macOS 27.2)
Built with `clang -fobjc-arc -framework Foundation` in the session scratchpad and run once: [VERIFIED: ran this session]
- `CFPreferencesAppSynchronize("com.apple.symbolichotkeys")` returned 1.
- Class of the value: `__NSDictionaryI`; `isValidJSONObject` = 1; `dataWithJSONObject` produced 1819 bytes, no error; 31 entries, 0 non-string keys.
- Real shapes: `{"79":{"enabled":true,"value":{"parameters":[65535,123,9699328],"type":"standard"}}}`, `{"15":{"enabled":false}}`, `{"160":{"enabled":true,"value":{"parameters":[65535,65535,0],"type":"standard"}}}`. So CFBoolean becomes JSON `true`/`false` and NSNumber integers become JSON integers; the Go parser still accepts `enabled` as 0/1 per CONTEXT.
- `CopyAppValue` for a missing key and for a nonexistent domain both returned nil.
- `isValidJSONObject` is 0 for a dictionary holding `NSData` or a NaN `NSNumber`, and `dataWithJSONObject` on the `NSData` case **throws `NSInvalidArgumentException`** (not an `NSError`). Hence the sanitizer and the `@try/@catch`.
- Freshness: in a scratch domain (`com.example.portty-research-scratch`, since deleted along with its plist file), a long-running process saw an external `defaults write` both with and without a prior `CFPreferencesAppSynchronize` on this macOS (values 1 then 2). So synchronize is not needed here but is harmless; keep it as locked. A 2005 mailing-list report of a stale daemon read predates cfprefsd; Apple's reference says synchronize reads the latest from permanent storage [CITED: https://developer.apple.com/documentation/corefoundation/cfpreferencesappsynchronize(_:)]. The System-Settings-to-daemon path itself is only proven end to end by the Phase 26 VM check.

### Memory ownership
`CFPreferencesCopyAppValue` returns a retained object (Copy rule). `CFBridgingRelease` hands that +1 to ARC, so there is no `CFRelease`. The `CFSTR` constants are immortal. The only manual ownership is the `malloc`ed result buffer, freed by Go with `C.free`. The `NSData` is autoreleased inside the pool; its bytes are copied before the pool drains.

## Runtime State Inventory

Not a rename/refactor/migration phase. Omitted.

## Common Pitfalls

### Pitfall 1: `keys` serializes as `null` for off entries
**What goes wrong:** `Shortcut{Enabled: false}` marshals `"keys":null`; Portty Mobile and the page expect an array.
**Why:** `Keys []string `json:"keys"`` has no `omitempty` (spec) and a nil slice encodes `null`.
**How to avoid:** the parser builds `Keys: []string{}` for every off entry, including defaults-table off entries; add a test that marshals the whole `{}` result and asserts the bytes contain no `"keys":null` and that `desktop1` is exactly `{"keys":[],"enabled":false}`.
**Warning signs:** a Go decode test passes (nil == empty) while a JS test sees `null`.

### Pitfall 2: absent dictionary treated as failure
**What goes wrong:** a never-customized Mac (or a CI runner) has no `AppleSymbolicHotKeys`; returning an error would omit the field and the viewer would use its fallbacks, defeating HKEY-02 ("including ids missing from the preferences, which get the macOS default").
**How to avoid:** the C code returns `{}` for NULL; only a non-dictionary value is an error. Whether a fresh macOS install pre-populates the key is [ASSUMED]; the design is correct either way. The darwin test of the raw read must accept `{}`.

### Pitfall 3: NSJSONSerialization throws, it does not return an error
**What goes wrong:** one `NSData`/`NSDate` anywhere in the dictionary raises an uncaught Obj-C exception and ends the daemon (the existing `.m` files all wrap in `@try` for exactly this reason).
**How to avoid:** sanitizer plus `isValidJSONObject` plus `@try/@catch` (reproduced above).

### Pitfall 4: the hint breaks two existing assertions
**What goes wrong:** the hint is shown on every item, fallback included (CONTEXT), but today only Lock Screen has one.
**Tests to update:** `frontend/src/components/__tests__/DesktopSendKeysMenu.test.tsx:60` asserts the Lock Screen hint `toBe('Ctrl+Cmd+Q')` and its title at line 53 says "with the Ctrl+Cmd+Q hint"; `frontend/src/components/__tests__/DesktopControlBar.guest.test.tsx:98` asserts `expect(document.querySelector('.desktop-menu__hint')).toBeNull()` for the guest Send Keys menu. The helpers `menuItems()` (`DesktopControlBar.guest.test.tsx:47`) and `items().map(... '.desktop-menu__text')` read the `.desktop-menu__text` span, so label assertions are unaffected, and `byLabel` uses `textContent?.startsWith(t)` which still matches a label followed by a hint. [VERIFIED: tests read this session; no other test asserts `desktop-menu__hint` for Send Keys: `grep -rn menu__hint` found `ContextMenu.test.tsx:189` (the surface picker) and `DesktopControlBar.test.tsx:66` (the picker radios) only]

### Pitfall 5: golden-file consumers break on new lines
**What goes wrong:** `internal/desktop/testdata/signal-guest-v1.jsonl` and `signal-v1.jsonl` are read by Go and by vitest. In `desktopClient.guest.test.ts:393` `named = (prefix) => lines.filter((l) => l.dir === 'server' && l.name.startsWith(prefix))` and the test at line 402 asserts the exact event list for `named('hello')`, `named('admission')`, `named('rights')` (five events). A new guest line named `rights-...` adds a sixth event and fails it.
**How to avoid:** name new guest lines with another prefix, e.g. `shortcuts-rights-control`. Go side is name-driven (`guest_golden_test.go` switches on `head.Type`; its hello branch requires every right false, so put the shortcut-bearing hello only in `signal-v1.jsonl`, e.g. `hello-server-shortcuts`). `TestProtocolGolden_SignalShapes` (`protocol_test.go:140`) accepts extra fields on `hello` (it only requires `v`, `viewer`, `caps`, `rights`), and no consumer of `signal-v1.jsonl` uses a `hello`/`rights` name prefix (only `unlock-` at `desktopClient.test.ts:1103`). The unknown-field round trip is exact: `roundTrip` in `guest_golden_test.go` fails if a wire line re-encodes differently, so the new fields must be on `msgHello` and `msgRights` for those lines to pass.

### Pitfall 6: viewer state keyed on a plain object
**What goes wrong:** `JSON.parse` yields an own `__proto__` key; assigning it into `{}` sets the prototype. **How to avoid:** `parseShortcuts` returns a `Map` (or a null-prototype object), caps at 64 entries, accepts only action names matching `^[A-Za-z0-9]{1,32}$` and key codes matching `^[A-Za-z0-9]{1,16}$`, at most 6 keys, `enabled === true` strict.

### Pitfall 7: race-detector hygiene in the new tests
`SetRights` sends from the caller's goroutine while the viewer's handler goroutine also writes (existing behaviour; coder/websocket `Conn.Write` is concurrency-safe). Reading preferences in `SetRights` is fine: it is after `m.rmu.Unlock()`, and `m.d.Shortcuts` is set once in `NewManager` and never mutated. The new fake reader is called from the handler goroutine (hello) and the test goroutine (`SetRights`), so its call counter must be `atomic.Int32` and its returned map must not be mutated after return. The real reader is stateless (CF is thread-safe), so no mutex is added.

### Pitfall 8: guest hello must stay view-only-clean
`TestGuestViewer_Golden` requires a guest hello with every right false and `hello-guest` has no field; the change must not give the knock hello a field even when a stored grant exists (the grant is applied only after admission).

### Pitfall 9: `omitempty` on a nil map
A nil or empty map is omitted, so unwired Managers and view-only viewers marshal exactly as before. A read that yields an empty non-nil map is also omitted; `ParseSymbolicHotKeys` can never return empty (the defaults fill 29 entries), so this is only theoretical.

### Pitfall 10: the `-race` toolchain and cgo
Run Go with `GOTOOLCHAIN=go1.26.11` (go.mod pins it; the toolchain guard rejects go1.27). New cgo code is exercised by `go test -race -short ./...` on the macOS runner. The non-darwin file must not import `C`.

## Code Examples

### Hello encoding test using the existing tracer (own-account)
The pattern is `TestHello_RightsAndInputCap` (`internal/desktop/fanout_test.go:380-409`): `env := newTracerServer(t, func(_ *tracerEnv, d *desktop.Deps) { d.Version = "v9.9.9-rc.1" })`, `env.dial`, `writeJSON(... hello ...)`, `readType(ctx, t, c, "hello")`. For this phase:
```go
var calls atomic.Int32
want := map[string]desktop.Shortcut{"spaceLeft": {Keys: []string{"ControlLeft", "MetaLeft", "ArrowLeft"}, Enabled: true}}
env := newTracerServer(t, func(_ *tracerEnv, d *desktop.Deps) {
	d.Shortcuts = func() (map[string]desktop.Shortcut, error) { calls.Add(1); return want, nil }
})
// two own-account hellos => calls == 2 (a fresh read per hello); hello["shortcuts"] decodes to want;
// the fake returning an error => hello still arrives, no "shortcuts" key, one captured debug line.
```
`d.Shortcuts` returning `errors.New("boom")` plus `captureLogs(t)` (`watchdog_test.go:46-52`; `logSink.Enabled` returns true for every level, `count(sub)` matches on the message) counts the line `"desktop: shortcuts unreadable"` exactly once.

### Guest rights messages
`newGuestEnv(t, mod)` takes `mod func(*desktop.Deps)` (`guest_viewer_test.go:70-97`), so `d.Shortcuts` is injected the same way. `joinGuest` ends with `readType(ctx, t, c, "rights")` (`guest_session_test.go:81`) and `guestSession.msgs` keeps every later signalling message (`run`, line ~108), so: `SetRights(id, true, false)` then wait for a rights message with `shortcuts` (`g.wait(t, "rights", rightsIs(true, false))`, `rightsIs` at `guest_session_test.go:161`, and check `m["shortcuts"]`); `SetRights(id, false, true)` yields a rights message with no `shortcuts` key and `calls` unchanged. A re-admission with stored grants (`e.gs.SetGrants(key, desktop.RightsControl|desktop.RightsClipboard)` then redial, the pattern at `guest_admission_test.go:107-129`) covers the admission rights message: the first `rights` after `admission` carries `shortcuts`. A plain view-only guest knock+admit asserts `calls == 0`.

### Viewer wire parse (TypeScript)
```ts
// lib/macShortcuts.ts (pure)
export type MacShortcut = { keys: string[]; enabled: boolean }
export type MacShortcuts = ReadonlyMap<string, MacShortcut>
const NAME = /^[A-Za-z0-9]{1,32}$/, CODE = /^[A-Za-z0-9]{1,16}$/
export function parseShortcuts(v: unknown): MacShortcuts | null {
  if (typeof v !== 'object' || v === null || Array.isArray(v)) return null
  const out = new Map<string, MacShortcut>()
  for (const [name, e] of Object.entries(v as Record<string, unknown>).slice(0, 64)) {
    if (!NAME.test(name) || typeof e !== 'object' || e === null) continue
    const { keys, enabled } = e as { keys?: unknown; enabled?: unknown }
    if (!Array.isArray(keys) || keys.length > 6 || !keys.every((k) => typeof k === 'string' && CODE.test(k))) continue
    out.set(name, { keys: keys as string[], enabled: enabled === true })
  }
  return out
}
```
(An off entry the host sent as `{keys: [], enabled: false}` passes; an entry with `enabled: true` and `keys: []` is treated as off by the menu.)

## Frontend route (answers question 4)

**Client model.** `createDesktopClient` has no state object: it emits typed events through `listeners: { [K in keyof DesktopEvents]: Set<...> }` (`desktopClient.ts:421-427`, `emit` at 426) and `DesktopEvents` is declared at lines 181-208 (`rights: DesktopRights`, `caps: DesktopCaps`, ...). The hello case is at line 816 (`if (hadHello) return`, `emit('rights', parseRights(m.rights))`, `emit('caps', {...})`, `if (!guest) await beginOffer(g)`); the rights case at 848-850 is `case 'rights': if (guest) emit('rights', parseRights(m.rights))`. `hadHello` resets on redial (line 640). Changes: add `shortcuts: MacShortcuts | null` to `DesktopEvents` and `shortcuts: new Set()` to the listeners literal (TypeScript requires both); emit `shortcuts` in the hello case with `parseShortcuts(m.shortcuts)` (null when absent, so a hello without it clears); in the rights case, for guests only, emit when `m.shortcuts !== undefined` and the parse is non-null (a rights message without the field leaves state alone).

**State.** `DesktopView.tsx` subscribes in one `offs` array: `client.on('rights', ...)` at line 679 and `client.on('caps', ...)` at line 770; `hasAudio`/`hasUnlock` are the analog (lines 455-457). Add `const [shortcuts, setShortcuts] = useState<MacShortcuts | null>(null)` and `client.on('shortcuts', setShortcuts)` next to caps. Test fakes for the client are generic (`on: (ev, cb) => { if (!ls.has(ev)) ls.set(ev, new Set()) ... }`, e.g. `DesktopView.test.tsx:56`), so an unknown event name is safe.

**Mounts** (exactly two `DesktopSendKeysMenu` call sites; the Portty app's Desktop tab is the same `DesktopView` with `embedded`, and the browser page and iPhone page are the same bundle):
1. `DesktopControlBar.tsx:625-641` (`<DesktopSendKeysMenu anchor invoker windowShare guest disabledReason sendChord onClose />`). `DesktopView.tsx:1607` renders `<DesktopControlBar state=... guest={guest} .../>`: add a `shortcuts?: MacShortcuts | null` prop to `DesktopControlBarProps` (declared at line 114) and pass `shortcuts={shortcuts}`.
2. `DesktopPhoneBars.tsx:273-282` (`<DesktopSendKeysMenu ... above guest={guest} />`). `DesktopPhoneBars` gets props from `DesktopPhoneLayer.tsx:496-514` (`{...bars}` spread), and `bars` is typed `Pick<DesktopPhoneBarsProps, 'mode' | 'onModeChange' | 'swapOn' | 'onSwapChange' | 'clipboard'>` (line 37) and filled at `DesktopView.tsx:1490-1506` (`bars={{ mode, onModeChange: setMode, swapOn, ... }}`). Add `shortcuts` to `DesktopPhoneBarsProps`, to that `Pick`, and to the `bars` object.
Everything else is optional-prop additive, so existing tests that build these props are untouched.

**Menu.** `DesktopSendKeysMenu.tsx` holds today's constants at lines 7-13 (`CMD_TAB = ['MetaLeft', 'Tab']`, `CMD_SPACE = ['MetaLeft', 'Space']`, `LOCK_SCREEN = ['ControlLeft', 'MetaLeft', 'KeyQ']`, `MISSION_CONTROL = ['ControlLeft', 'ArrowUp']`, `PREVIOUS_SPACE = ['ControlLeft', 'ArrowLeft']`, `NEXT_SPACE = ['ControlLeft', 'ArrowRight']`) and an item list at line 55 whose Lock Screen entry carries `hint: 'Ctrl+Cmd+Q'` (line 65). Add a `shortcuts?: MacShortcuts | null` prop; drive the five plain items and Lock Screen from a table `{ label, action, fallback }` with `resolve(action, fallback)`: no entry → `{ keys: fallback, off: false }`; entry `!enabled || keys.length === 0` → off; else the reported keys. `hint` = `chordGlyphs(keys)` or `'Turned off on this Mac'` when off; `disabled: inert || off`. Lock Screen's confirm must read the resolved keys when confirmed (`sendChord(...)` at the `onConfirm`, around line 105-110), not capture them at open. `ContextMenu` already supports `hint`, `disabled`, `describedBy`, `title` (`ContextMenu.tsx:5-17`); a disabled item sets `aria-disabled` and ignores click/Enter and is skipped by arrow keys. `.desktop-menu` is `min-width: 200px; max-width: 360px` and `.desktop-menu__hint` is `flex-shrink: 0; margin-left: 16px` (`style.css:2900-2925`), so the 22-character caption fits.

**Glyphs.** New pure `lib/macShortcuts.ts` `chordGlyphs(keys)`: ControlLeft/Right → ⌃, AltLeft/Right → ⌥, ShiftLeft/Right → ⇧, MetaLeft/Right → ⌘ (in that fixed order regardless of input order), then the key: ArrowLeft ←, ArrowRight →, ArrowUp ↑, ArrowDown ↓, Space `Space`, Tab ⇥, Escape ⎋, Enter ↩, Backspace ⌫, `KeyQ` → `Q`, `Digit3` → `3`, `F11` → `F11`, otherwise the code itself.

**Today's test table** (`DesktopSendKeysMenu.test.tsx`): the chord checks are one test each for Cmd+Tab (line 64), Cmd+Space (line 73) and a `for (const [label, codes] of [...])` loop for Mission Control, Previous Space and Next Space (lines 80-93), plus Lock Screen's confirm at line 188 (`['ControlLeft', 'MetaLeft', 'KeyQ']`). The helper `open(over)` at line 15 builds props; run the same table through a loop over two scenarios (`shortcuts` omitted; and a remapped fixture where `spaceLeft`/`spaceRight` are `['ControlLeft','MetaLeft','ArrowLeft'|'ArrowRight']`), with `spotlight` off for the SKEY-03 case. Add `lib/__tests__/macShortcuts.test.ts` for parse and glyphs, extend `desktopClient.test.ts` (hello with and without the field, golden line `hello-server-shortcuts`) and `desktopClient.guest.test.ts` (rights with the field sets, rights without leaves it, guest hello without clears), and add one assertion each in `DesktopControlBar.test.tsx` and `DesktopPhoneBars.test.tsx` that the prop reaches the menu (a remapped hint shows).

## Logging (answers question 5)

`internal/desktop` logs with the package-level default `log/slog`, lowercase `"desktop: <what>"` messages and key/value attrs: e.g. `slog.Debug("desktop: keyframe", "reason", reason)` (`manager.go:1149`), `slog.Debug("desktop: input released", "reason", reason, "released", len(rels))` (`input.go:828`), `slog.Warn("desktop: surface list failed")` (`surface.go:231`). So the failure line is `slog.Debug("desktop: shortcuts unreadable", "err", err)`. The error text from the bridge is a fixed message with a code, never preference contents. Tests capture with `captureLogs(t)` (`watchdog_test.go:46`), which records `r.Message` for every level. "One debug line per failed read" is per message sent; a test can assert exactly one for one hello.

## TESTING.md (answers question 6)

- **Section 2** (`TESTING.md:22`) is a table of groups with counts: Go **282** `*_test.go` files, vitest **156**, Playwright **10**, build-script **2**, total **450**; each phase adds a `> Note: Portty Phase NN ...` paragraph under it (Phase 24's is the newest). New test files this research recommends: Go `internal/screencap/hotkeys_test.go` (parser, defaults, fixtures, reverse key code), `internal/screencap/hotkeys_darwin_test.go` (the refusal under test and the raw read's shape), `internal/desktop/shortcuts_test.go` (hello/rights encoding, fresh read per hello, failure leaves it out); vitest `frontend/src/lib/__tests__/macShortcuts.test.ts`. That is Go 285, vitest 157, total 454 as a projection; recount from `git ls-files` (leaving out spike/ and the stray tracked `.claire/` file, as the Phase 22 note does). Edits in place (no count change): `keytable_test.go`, `protocol_test.go`/`guest_golden_test.go` (only if the lists of names change), the golden jsonl files, and the vitest files listed above.
- **Section 4** (`TESTING.md:408`) format: `| Requirement | Test File | Suite Group | Notes |`; the Test File cell must be a repo-relative path ending `.go`, `.ts`, `.tsx` or `.sh` with test names only in Notes. One row per requirement/test file, e.g. `| HKEY-03 | internal/screencap/hotkeys_test.go | Go | Portty 25-0x: ... |`. `tests/check-traceability-paths.sh` extracts every `| <path>.(go|ts|tsx|sh) |` cell and fails on a missing file (it exits 1 on zero paths). Run `bash tests/check-traceability-paths.sh`.
- **Section 5** (`TESTING.md:1175`) is a list of `### Category XX` headings; the newest is `### Category BO — Desktop-Browser Zoom and Spaces Keys (pre-v2.0: DVWR-02, DCTL-03)` and its items are M-235..M-240; **the highest M number in the file is M-240** (`grep -o "M-[0-9]\{3\}"` unique maximum). Add `### Category BP — Mac Shortcuts in Send Keys (Phase 25: HKEY-01..HKEY-06, SKEY-01..SKEY-04)` before `---` / Section 6, with **M-241** (Spaces remapped to Ctrl+Cmd+Arrow: Previous/Next Space switch Spaces in the browser, the app's Desktop tab and the iPhone page; hints read "⌃⌘←" and "⌃⌘→"), **M-242** (turn Spotlight's shortcut off: Cmd+Space shows "Turned off on this Mac" and sends nothing; change a shortcut in System Settings and the next connect gets the new chord with no Portty restart), **M-243** (default settings and an older v2.0.x Mac via the app's Desktop tab send today's chords). Item format as M-236: title line with requirement IDs and "the owner runs it", numbered steps, `PASS when:`, `_Last run:_`, `_Why not automatable:_`. Phase 26 runs them.
- **Section 6** (`TESTING.md:2990`, "Standing Convention") repeats the four rules; the `build.yml` matrix is unchanged, so rule 4 does not apply.
- **`tests/check-brand.sh`** (CI step "Brand gate") flags, in tracked files: the old product name, a `github.com/scottkw/` link to any repo but portty, a developer home path matching `/User[s]/[a-z][a-z0-9._-]{2,}/` (allowing `admin|shared|user|name`), and a real tailnet address `100.64.0.0/10` in `.planning` or `TESTING.md` other than `100.64.0.x`. Fixtures under `internal/screencap/testdata/` and new `.planning` text must therefore not contain any of those (this RESEARCH.md uses repo-relative paths only).

## State of the Art

| Old Approach | Current Approach | When Changed | Impact |
|--------------|------------------|--------------|--------|
| Viewers send fixed default chords | Mac reports its chords; viewer falls back to the defaults | this phase (v2.1) | remapped Spaces work; old Macs unchanged |
| Hint only on Lock Screen ("Ctrl+Cmd+Q") | Hint on every item, Mac symbols | this phase | two tests to update |

## Assumptions Log

| # | Claim | Section | Risk if Wrong |
|---|-------|---------|---------------|
| A1 | A full 29-entry report is about 3 KB on the wire, far under the 32768-byte read limit of the proxy legs | Pattern 2 | A larger hello could be dropped by the proxy; mitigated by the size test |
| A2 | A never-customized macOS may lack `AppleSymbolicHotKeys` (so absent must mean all defaults); a fresh install may also pre-populate it | Pitfall 2 | If absent were a real error, the design (return `{}`) still reports defaults, which is correct either way |
| A3 | The ids and macOS default chords in the spec table are right on a vanilla macOS (spec calls them "well known but undocumented by Apple") | Defaults table | A wrong default only matters for ids missing from the dictionary; Phase 26 checks on a real Mac; 14 ids were cross-checked against one 27.2 dictionary |
| A4 | In a window share the daemon's `windowChord` gate (`internal/desktop/gates.go:80-100`, Cmd+Tab / Cmd+Space / Ctrl+Cmd+Q) would not drop a remapped Spotlight chord, but the menu is inert in a window share so no reported chord is sent there | Security | Low; pre-existing and unchanged by this phase |
| A5 | `desktop1..9` with `enabled: true` and no `value` use the default Ctrl+N chord (CONTEXT: "default keys for that id if we know one") | Pattern 3 rule 2 | Reported keys could differ from what macOS does; Phase 26 can check |

## Open Questions

1. **Hint on an inert (window share / Locked) item**
   - What we know: CONTEXT says window-share and `disabledReason` greying still win; the existing menu shows no hints on inert items today.
   - What's unclear: whether an inert item should still show its chord hint.
   - Recommendation: keep the computed hint (chord or "Turned off on this Mac"); inert only affects `disabled`, `title`, `describedBy`. It is the smaller change and the tests can assert it.
2. **Unknown id with `enabled: false`**
   - What we know: CONTEXT reports unknown ids "when their key maps"; the dev host has ids 15-26 with no value and 164 with `(65535,65535,0)`.
   - What's unclear: whether a disabled unknown id with a mapped value is reported.
   - Recommendation: report it as `{keys: [], enabled: false}` only when its value's key maps; skip entries with no value or an unmapped/65535 key.
3. **Does the real System Settings change reach the daemon without a restart?**
   - What we know: reproduced in a scratch domain, a long-running process sees external writes with or without `CFPreferencesAppSynchronize`.
   - What's unclear: end to end through System Settings for `com.apple.symbolichotkeys` in the daemon's launchd session.
   - Recommendation: covered by M-242 in the Phase 26 VM/office-Mac run.

## Environment Availability

| Dependency | Required By | Available | Version | Fallback |
|------------|------------|-----------|---------|----------|
| Go with go1.26.11 toolchain | build and tests | yes | go1.26.11 darwin/arm64 | none needed |
| clang + macOS SDK (`xcrun --sdk macosx --show-sdk-path`) | cgo `.m` file, `TestKeytable_MatchesEventsH` | yes | Apple clang 21.0.0 | none needed |
| node / pnpm | vitest | yes | node v24.22.1, pnpm 12.6.0 (CI pins pnpm 9) | none needed |
| `com.apple.symbolichotkeys` on a test machine | darwin raw-read test | host has it; CI runner unknown | — | the raw-read test accepts `{}` (A2) |

Missing dependencies with no fallback: none. This phase touches no network, no tailscaled, no screen capture and no input injection; the only host read is the preferences domain.

## Security Domain

`security_enforcement` is not disabled in `.planning/config.json`, so this section applies.

### Applicable ASVS Categories

| ASVS Category | Applies | Standard Control |
|---------------|---------|-----------------|
| V2 Authentication | no | unchanged; routes stay token-gated and tailnet-only |
| V3 Session Management | no | unchanged |
| V4 Access Control | yes | `shortcutsFor(r)` returns nil without `RightsControl`; the daemon already enforces rights on input (`gates.go:51`) so a modified page cannot gain control by claiming shortcuts |
| V5 Input Validation | yes | Go: per-entry decode with type checks, integral parameters, depth-capped sanitizer in C; page: `parseShortcuts` bounds and `Map` |
| V6 Cryptography | no | none |

### Known Threat Patterns

| Pattern | STRIDE | Standard Mitigation |
|---------|--------|---------------------|
| Prototype pollution through an attacker-shaped `shortcuts` key (`__proto__`) | Tampering | `Map`, name and code regexes, entry cap (Pitfall 6) |
| Oversized or malformed field from a hostile or buggy host | Denial of service | cap entries and keys, ignore the whole field when malformed; the hello stays under the 32 KiB read limit |
| A view-only guest learning the Mac's shortcuts | Information disclosure | not secret per the spec, but still withheld: only control holders get the field (HKEY-05) |
| Chord reported by the host steers input | Spoofing | chord goes back to the same host that reported it; guest and own-account paths unchanged; Lock Screen still needs the confirm dialog and `lockScreen` is fixed |
| Obj-C exception on odd preference types ending the daemon | Denial of service | sanitizer, `isValidJSONObject`, `@try/@catch` (Pitfall 3) |

Unchanged security invariants to keep: token-gated, tailnet-only share links, the CSP, and `unlockCap` remaining explicit and own-account only (`manager.go` viewer struct comment).

## Sources

### Primary (HIGH confidence)
- Repo files read this session: `internal/desktop/manager.go`, `guest_viewer.go`, `rights.go`, `viewer.go`, `gates.go`, `fanout_test.go`, `protocol_test.go`, `guest_golden_test.go`, `control_golden_test.go`, `unlock_golden_test.go`, `guest_viewer_test.go`, `guest_session_test.go`, `guest_admission_test.go`, `loopback_test.go`, `export_test.go`, `watchdog_test.go`, `testdata/signal-guest-v1.jsonl`, `testdata/signal-v1.jsonl`; `internal/screencap/keytable.go`, `keytable_test.go`, `pasteboard_darwin.go/.m`, `sys_darwin.go`, `media_darwin.go/.m` (`pc_list_surfaces`); `internal/daemon/desktop_api.go`, `remote_desktop_ws_proxy.go`; `frontend/src/lib/desktopClient.ts`, `desktopInput.ts`, `components/DesktopSendKeysMenu.tsx`, `ContextMenu.tsx`, `DesktopControlBar.tsx`, `DesktopPhoneBars.tsx`, `DesktopPhoneLayer.tsx`, `DesktopView.tsx` and the listed tests; `TESTING.md`; `tests/check-brand.sh`; `tests/check-traceability-paths.sh`; `.github/workflows/build.yml`; `HOST-SHORTCUTS-SPEC.md`.
- Scratch prototypes run this session (read-only on the real `com.apple.symbolichotkeys`; a scratch preferences domain created and deleted): JSON conversion, `NSJSONSerialization` exception, nil behaviour, freshness.
- `GOTOOLCHAIN=go1.26.11 go build ./...`, `go vet` on screencap, desktop and daemon, and the linux `CGO_ENABLED=0` vet/build probes.

### Secondary (MEDIUM confidence)
- Apple developer docs, CFPreferencesAppSynchronize: https://developer.apple.com/documentation/corefoundation/cfpreferencesappsynchronize(_:) (surfaced by search; page body not fetched)

### Tertiary (LOW confidence)
- Old cocoa-dev list reports of stale cross-process reads (2005, 2008): predate cfprefsd; contradicted by the scratch freshness test on this macOS.

## Metadata

**Confidence breakdown:**
- Standard stack: HIGH, no new dependencies, everything verified in the repo and by build/vet.
- Architecture: HIGH for host (every send site read, cgo prototype run); MEDIUM for the frontend route (read, not built).
- Pitfalls: HIGH, each traced to a file or reproduced.

**Research date:** 2026-12-04
**Valid until:** 2026-12-18 (the repo's desktop files change often; recheck line numbers if Phase 24/26 commits land)
