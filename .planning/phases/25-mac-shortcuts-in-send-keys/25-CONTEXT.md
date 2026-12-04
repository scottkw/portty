# Phase 25: Mac Shortcuts in Send Keys - Context

**Gathered:** 2026-12-04
**Status:** Ready for planning

<domain>
## Phase Boundary

The Mac reads its configured system shortcuts (`com.apple.symbolichotkeys`) and reports them to every viewer that can send input. The web viewer's Send Keys menu sends the Mac's real chord for each item, shows it as a hint, and disables items the Mac turned off. A Mac that reports nothing gets today's chords (HKEY-01..06, SKEY-01..04). Source spec: `HOST-SHORTCUTS-SPEC.md` at the repo root.

In scope:
- Host: read + parse the symbolic hot keys, the defaults table, the `shortcuts` field on the hello (own-account) and on the `rights` message (guests granted control), daemon wiring.
- Web viewer: `frontend/src/lib/desktopClient.ts` keeps the shortcuts; `frontend/src/components/DesktopSendKeysMenu.tsx` uses them. One menu serves the browser control bar, the Portty app Desktop tab and the iPhone web viewer bars.
- TESTING.md: Section 2 manifest, Section 4 traceability, new M-NN items for the real-Mac Spaces check.

Out of scope:
- The real-Mac / remapped-VM check itself (Phase 26).
- Portty Mobile (separate repo). The JSON shape must stay exactly as the spec shows, because Mobile reads `hello.shortcuts`.
- New Send Keys menu items. The host reports every action, but the menu keeps its six items.

</domain>

<decisions>
## Implementation Decisions

### Decided autonomously
- [Wire] Q: "How do guests allowed control get the field, given their hello goes out view-only at the knock?" → Selected: "Send `shortcuts` in the hello when the viewer already holds control (own-account viewers). The `rights` message carries the same optional `shortcuts` field whenever it grants control (at admission and from `SetRights`), and omits it when control is absent. The web viewer stores shortcuts from whichever message arrives. Hello `v` (ProtocolVersion 1) unchanged." — the only way to reach a guest who is allowed control after the hello. It's additive and old viewers ignore it.
- [Read] Q: "How is the preference read, and is a System Settings change seen by the long-running daemon?" → Selected: "`CFPreferencesAppSynchronize(\"com.apple.symbolichotkeys\")` first, then `CFPreferencesCopyAppValue(\"AppleSymbolicHotKeys\", \"com.apple.symbolichotkeys\")`, in the daemon (the capture host, the user session). Read freshly on every own-account hello and on every control-granting `rights` message. No cache, no watcher." — CFPreferences caches per process; synchronize drops the cache.
- [Parse] Q: "Where does the logic live?" → Selected: "All parse logic in pure Go, testable without cgo (and on any GOOS). cgo only for the read: it turns the CF dictionary into bytes (e.g. JSON via NSJSONSerialization, or an XML plist) that the pure-Go parser takes. A non-darwin build returns a read error (field omitted)." — fixtures can then be plain files in testdata and run in CI without a session.
- [Table] Q: "Which ids and defaults?" → Selected: "Exactly the spec's table (section 2), plus the fixed `appSwitcher` = MetaLeft Tab, `lockScreen` = ControlLeft MetaLeft KeyQ, `forceQuit` = AltLeft MetaLeft Escape." — spec-given.
- [Chord] Q: "How are modifier bits and keys turned into a chord?" → Selected: "Drop Fn 0x800000 and NumericPad 0x200000. Modifiers in the order Control (ControlLeft), Option (AltLeft), Shift (ShiftLeft), Command (MetaLeft), then the key. The key's W3C code comes from the reverse of `internal/screencap/keytable.go` (vk → code)." — matches today's chord arrays and `keytable.go` already re-adds Fn/NumPad to posted arrows.
- [Failure] Q: "What does a read failure do?" → Selected: "Omit the field, log one debug line, and send the hello / rights message as normal." — HKEY-06.
- [Tests] Q: "What fixtures?" → Selected: "Fixture-based unit tests for every case the spec lists: defaults (ids missing), the remapped Ctrl+Cmd+Arrow Spaces case (79/81 = (65535, 123|124, 9699328)), a disabled id, an unmapped key (dropped), a corrupt entry (skipped while others are still reported). Plus hello/rights encoding tests: present with control, absent without, read failure leaves it out and the hello still succeeds." — spec section 4.
- [Web] Q: "How does the web viewer use them?" → Selected: "`desktopClient.ts` keeps `shortcuts` on client state next to caps/rights. `DesktopSendKeysMenu.tsx` maps Cmd+Tab → appSwitcher, Cmd+Space → spotlight, Mission Control → missionControl, Previous/Next Space → spaceLeft/spaceRight, Lock Screen → lockScreen. It sends the reported `keys` when present and enabled, falls back to today's constants when the field or the action is absent (SKEY-02), disables an item reported off with the caption \"Turned off on this Mac\" (SKEY-03), and shows the chord as a hint, e.g. \"Previous Space ⌃⌘←\" (SKEY-04). The existing test table runs once without shortcuts and once with a remapped fixture." — spec + requirements.
- [Phone] Q: "Does the iPhone viewer have its own Send Keys chord constants?" → Selected: "No. Checked: `DesktopPhoneLayer.tsx` / `desktopPhoneInput.ts` only name modifier codes for the sticky modifier keys; the iPhone bars mount the same `DesktopSendKeysMenu`. Routing the menu through the lookup covers all three surfaces, so make sure every mount passes the shortcuts." — one change covers all.

### Edge cases settled from a real `com.apple.symbolichotkeys` (macOS 27.2, read-only `defaults export` on the dev host)
The dev host's own preferences match the spec's example: 79 and 81 are `(65535, 123|124, 9699328)`, enabled. They also show shapes the spec does not mention:
- An entry with only `enabled` and no `value` (ids 15–26 there). `enabled` false → report off. `enabled` true with no value → use the default keys for that id if we know one, else skip the id.
- `virtualKey` 65535 (no key assigned, e.g. 160 `(65535, 65535, 0)` enabled true) → report off: `{keys: [], enabled: false}`.
- `enabled` may decode as bool or as 0/1 integer. Accept both.
- Off is always `{keys: [], enabled: false}` (the spec says keys are empty when off), including the off-by-default ids (desktop1..9, launchpad, notificationCenter, doNotDisturb) when they are missing.
- A corrupt entry (wrong types, parameters not three integers) is left out of the map. The viewer falls back to its own default for that action. An unmapped `virtualKey` is likewise left out.
- Ids present in the dictionary but not in the table are reported when their key maps, under the stable name `hotkey<id>` (e.g. `hotkey80`). The spec asks for them ("plus any other id present ... that maps to a known code").
- Unknown modifier bits beyond the four modifiers and Fn/NumPad (e.g. CapsLock 0x10000) are ignored.
- Ids and defaults could not be checked against a vanilla 27.2 here: the VMs are stopped, and booting one rejoins the tailnet. The Phase 26 remapped-VM check confirms them on a real Mac.

### Amended at plan check (2026-12-04)
- An entry with `enabled` true and no `value`, for a table id that has **no default chord** (launchpad 160, notificationCenter 163, doNotDisturb 175), is reported off (`{keys: [], enabled: false}`) rather than skipped. With nothing assigned, the shortcut does nothing, so reporting it off is the truthful answer, and it matches how a missing off-by-default id is reported. No Send Keys item uses these ids.
- The ROADMAP note asks for ids and defaults to be checked against a real `com.apple.symbolichotkeys` in the VM "before writing them into fixtures". That is deferred, not dropped. The fixtures follow the spec table and the dev host's real dictionary (macOS 27.2.1, which matches the spec's remap example). Phase 26 captures the VM's real dictionary as the first step of its remapped-VM check, and it must update the defaults table and fixtures before tagging if any id or default differs (manual item in TESTING.md Category BP).
- Ids outside the table are capped at 64, lowest first. `ReadShortcuts` logs one debug line when any are dropped.

### Hint and caption (UI)
- The hint is the chord in Mac symbols, modifiers in ⌃ ⌥ ⇧ ⌘ order, then the key glyph (← → ↑ ↓, Space → "Space", Tab → ⇥, Escape → ⎋, letters/digits as their character, F-keys as "F11"). It is drawn in the existing `ContextMenu` `hint` slot, so the label stays exactly as today ("Previous Space") and the hint reads "⌃⌘←".
- The hint shows the chord that will actually be sent: the reported one, or today's fallback. Lock Screen's hint changes from "Ctrl+Cmd+Q" to "⌃⌘Q" for consistency.
- An item reported off is disabled, and its hint slot reads "Turned off on this Mac" (that's the caption). It sends nothing. Window-share and disabledReason greying still win over all of this.
- Client state: a new connection starts with no shortcuts. A hello with the field sets them, and a hello without it clears them. A `rights` message sets them only when it carries the field. A rights message without it (control taken away) leaves them as they are, because the menu is inert without control anyway.

### Claude's Discretion
- Exact file split between `internal/screencap` (read + reverse keytable + parse) and `internal/desktop` (wire type, Manager dependency), and how the daemon injects the reader. Follow the existing deps pattern (`m.d`).
- Whether the cgo bridge serializes to JSON or to an XML plist. Pick the smaller dependable route with no new module dependency.
- Plan and wave split. Host and web work touch disjoint files and can run in parallel.

</decisions>

<code_context>
## Existing Code Insights

### Reusable Assets
- `internal/screencap/keytable.go`: closed `code → kVK` table (`KeyCode`), plus the `Flag*` CGEventFlags constants (FlagShift 0x20000, FlagControl 0x40000, FlagOption 0x80000, FlagCommand 0x100000, FlagNumericPad 0x200000, FlagFn 0x800000). A vk appears once, so the reverse map is well defined. `TestKeytable_MatchesEventsH` guards it.
- `internal/desktop/manager.go` ~L713–747: own-account hello build (`msgHello`, `RightsOwnAccount`, `m.d.Version`).
- `internal/desktop/guest_viewer.go` L51–55 `msgRights`, L169 admission send; `internal/desktop/rights.go` L70 `SetRights` send. `rightsMap(r)`.
- Golden tests: `control_golden_test.go`, `guest_golden_test.go`, `protocol_test.go`. Keep goldens stable when no reader is wired (omitempty).
- `frontend/src/lib/desktopClient.ts` L816–849: `hello` and `rights` handling, `emit('rights')`, `emit('caps')`.
- `frontend/src/components/ContextMenu.tsx`: entries already support `hint`, `disabled`, `describedBy`, `title`, captions.
- `frontend/src/components/DesktopSendKeysMenu.test.tsx`: the chord table to run twice.

### Established Patterns
- Darwin-only code in `*_darwin.go` + `.m` in `internal/screencap`; pure-Go parts tested everywhere.
- Optional wire fields use `omitempty`. The hello `v` stays 1 for additive changes.
- `sendChord` does not apply the viewer's Ctrl/Cmd swap, so a reported chord is sent exactly as reported.

### Integration Points
- Daemon wiring of desktop deps (where `Version` and screencap hooks are set) gets the shortcuts reader.
- Every `DesktopSendKeysMenu` mount (control bar, Desktop tab, iPhone bars) must receive the shortcuts from client state.

</code_context>

<specifics>
## Specific Ideas

Spec example (`HOST-SHORTCUTS-SPEC.md`): 79/81 = `(65535, 123|124, 9699328)` → `spaceLeft` = `["ControlLeft","MetaLeft","ArrowLeft"]`, `spaceRight` = `["ControlLeft","MetaLeft","ArrowRight"]`, hint "⌃⌘←" / "⌃⌘→".

JSON shape (must not drift; Portty Mobile reads it):
`"shortcuts": {"spaceLeft": {"keys": ["ControlLeft","MetaLeft","ArrowLeft"], "enabled": true}, "launchpad": {"keys": [], "enabled": false}, ...}`. `keys` is always present (an empty array, never null).

</specifics>

<deferred>
## Deferred Ideas

- New Send Keys items for the other reported actions (Show Desktop, desktops 1–9, screenshots). The host already reports them, so this needs no host change later.
- Checking ids and defaults on a vanilla macOS install. Phase 26 runs the remapped-VM and office Mac check.

</deferred>
