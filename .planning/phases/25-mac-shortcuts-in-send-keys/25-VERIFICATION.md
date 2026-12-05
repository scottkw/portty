---
phase: 25-mac-shortcuts-in-send-keys
verified: 2026-12-04T08:05:00Z
status: passed
score: 12/12 must-haves verified (the 2 human truths passed in the VM in Phase 26; re-verified 2026-12-05)
re_verified: 2026-12-05T18:20:00Z
covered_files: [".planning/phases/25-mac-shortcuts-in-send-keys/25-01-PLAN.md", ".planning/phases/25-mac-shortcuts-in-send-keys/25-01-SUMMARY.md", ".planning/phases/25-mac-shortcuts-in-send-keys/25-02-PLAN.md", ".planning/phases/25-mac-shortcuts-in-send-keys/25-02-SUMMARY.md", ".planning/phases/25-mac-shortcuts-in-send-keys/25-03-PLAN.md", ".planning/phases/25-mac-shortcuts-in-send-keys/25-03-SUMMARY.md", ".planning/phases/25-mac-shortcuts-in-send-keys/25-04-PLAN.md", ".planning/phases/25-mac-shortcuts-in-send-keys/25-04-SUMMARY.md", "HOST-SHORTCUTS-SPEC.md", "TESTING.md", "frontend/src/components/DesktopControlBar.tsx", "frontend/src/components/DesktopPhoneBars.tsx", "frontend/src/components/DesktopPhoneLayer.tsx", "frontend/src/components/DesktopSendKeysMenu.tsx", "frontend/src/components/DesktopView.tsx", "frontend/src/components/__tests__/DesktopControlBar.guest.test.tsx", "frontend/src/components/__tests__/DesktopPhoneBars.test.tsx", "frontend/src/components/__tests__/DesktopSendKeysMenu.test.tsx", "frontend/src/components/__tests__/DesktopView.test.tsx", "frontend/src/lib/__tests__/desktopClient.guest.test.ts", "frontend/src/lib/__tests__/desktopClient.test.ts", "frontend/src/lib/desktopClient.ts", "internal/desktop/export_test.go", "internal/desktop/guest_viewer.go", "internal/desktop/manager.go", "internal/desktop/protocol_test.go", "internal/desktop/rights.go", "internal/desktop/shortcuts.go", "internal/desktop/shortcuts_test.go", "internal/desktop/testdata/signal-guest-v1.jsonl", "internal/desktop/testdata/signal-v1.jsonl", "internal/screencap/keytable.go", "internal/screencap/keytable_test.go", "internal/screencap/shortcuts.go", "internal/screencap/shortcuts_darwin.go", "internal/screencap/shortcuts_darwin.m", "internal/screencap/shortcuts_darwin_test.go", "internal/screencap/shortcuts_other.go", "internal/screencap/shortcuts_test.go", "internal/screencap/testdata/symbolichotkeys.jsonl"]
covered_digest: "v4:sha256:76a9c264e9923594735fcf857c6e6d641fe63316e7a51dbffa2f14c680d95890"
behavior_unverified: 0
overrides_applied: 0
human_verification:
  - test: "M-241 (Phase 26, portty-test VM then office Mac): first capture the VM's real AppleSymbolicHotKeys and compare every id and default with hotKeyDefaults in internal/screencap/shortcuts.go and testdata/symbolichotkeys.jsonl (fix both before tagging if any differ). Then set Move left/right a space to Ctrl+Cmd+Left/Right, keep two or more Spaces, and from another Mac open Send Keys in the browser viewer, then the Portty app's Desktop tab, then the iPhone web viewer"
    expected: "Previous Space reads ⌃⌘← and Next Space ⌃⌘→. Choosing each one moves the remote Mac's Space, and the viewer Mac's own Spaces do not move. Cmd+Tab, Cmd+Space, Mission Control and Lock Screen (through its confirm) do what their labels say"
    why_human: "Needs the real WindowServer acting on symbolic hot keys and a real System Settings write. The parse, the wire and the menu are unit-tested, but whether a posted chord actually switches Spaces can only be seen on a Mac"
  - test: "M-242 (Phase 26): with a viewer connected, change Move right a space to another chord (for example Ctrl+Opt+Right). Disconnect and reconnect the viewer without restarting Portty"
    expected: "Next Space's hint and action follow the new chord"
    why_human: "Only a real Mac shows whether CFPreferencesAppSynchronize drops the long-running daemon's per-process cache for a cfprefsd write made by System Settings. The fresh read per hello is unit-tested (TestShortcuts_FreshReadPerHello)"
  - test: "M-243 (Phase 26): turn Spotlight's shortcut off, then reconnect. Turn it back on, then reconnect"
    expected: "While it is off, Cmd+Space is greyed, reads 'Turned off on this Mac', and does nothing on the remote Mac. After it is back on, it is enabled and reads ⌘Space"
    why_human: "Needs a real System Settings toggle and the real enabled flag macOS writes"
  - test: "M-244 (Phase 26): from the v2.1 Portty app's Desktop tab, connect to a Mac on v2.0.1. Then connect to a v2.1 Mac with default settings"
    expected: "Every item sends today's chord and shows today's hints (⌃←, ⌃→, ⌃↑, ⌘⇥, ⌘Space, ⌃⌘Q). The default-settings v2.1 Mac gives the same chords and hints"
    why_human: "Needs an older build on a real or VM Mac and a live connection"
  - test: "Phase 26 read latency on the VM and the office Mac: connect an own-account viewer with debug logging on"
    expected: "The hello carries shortcuts, and there is no 'desktop: shortcuts unreadable ... timed out' line. That shows the cgo/XPC read finishes inside the 500 ms shortcutsWait added by the WR-02 fix"
    why_human: "If a real cfprefsd read takes longer than 500 ms, the field is left out without notice and the viewer quietly falls back to today's chords. Only a real Mac can show the actual latency"
  - test: "IN-02 deferral (Phase 26, remapped VM): send Show Desktop (F11) and one keypad-key shortcut through a client that uses the host-reported chord"
    expected: "WindowServer matches the hotkey even though the posted chord has no Fn or NumericPad flag. If it does not, widen KeyFlags before any Send Keys item uses such a key"
    why_human: "Latent: none of the six current Send Keys items uses an F-key or keypad key. Whether the hotkey matches can only be seen on a real Mac"
---

# Phase 25: Mac Shortcuts in Send Keys Verification Report

**Phase Goal:** Send Keys does what its label says on any Mac. When a viewer that can send input connects, the Mac reports every system shortcut it knows, as the user configured it, and each Send Keys item sends that chord. A Mac that reports nothing gets today's chords, so nothing changes for older Macs or for Macs with default settings.
**Verified:** 2026-12-04T08:05:00Z
**Status:** human_needed
**Re-verification:** No. This is the first verification (there was no earlier 25-VERIFICATION.md).

## Goal Achievement

### Observable Truths

| # | Truth | Status | Evidence |
|---|-------|--------|----------|
| 1 | SC1: On a Mac with Spaces remapped to Ctrl+Cmd+Arrow, Previous/Next Space switch Spaces and read ⌃⌘← / ⌃⌘→. The other four items send the reported appSwitcher/spotlight/missionControl/lockScreen. Works in the browser, the Desktop tab and the iPhone viewer (HKEY-01, HKEY-03, SKEY-01, SKEY-04) | ? UNCERTAIN (automated half verified) | `DesktopSendKeysMenu.tsx` PLAIN_ITEMS maps each label to its action, and `resolveShortcut` sends the reported keys. The Lock confirm sends `lock.keys`, and `sendChord(LOCK_SCREEN)` is gone. All three mounts get the prop: DesktopView → DesktopControlBar (`shortcuts={shortcuts}`, l.1647) and DesktopView `bars={{…shortcuts}}` → DesktopPhoneLayer Pick → DesktopPhoneBars (`shortcuts={shortcuts}`, l.284). DesktopTab.tsx mounts the same DesktopView. Only `internal/desktop` touches the hello, so no proxy re-encodes it. Tests: DesktopView "Phase 25" describe (control bar and phone puts ControlLeft, MetaLeft, ArrowLeft down/up on sendInput, phone hint ⌃⌘←) and the remapped SCENARIOS row in DesktopSendKeysMenu.test.tsx. **Not checkable here:** whether the chord actually switches Spaces on a Mac (M-241) |
| 2 | SC2: After a System Settings change, the next connect gets the new chord with no restart. Spotlight off makes Cmd+Space disabled with "Turned off on this Mac", and it sends nothing (HKEY-01, HKEY-03, SKEY-03) | ? UNCERTAIN (automated half verified) | `shortcuts_darwin.m` `pc_symbolic_hotkeys` calls `CFPreferencesAppSynchronize` (l.90) before `CFPreferencesCopyAppValue` (l.91). There is no cache: `shortcutsFor` starts a new read unless one is already in flight. TestShortcuts_FreshReadPerHello passes: two hellos make two reads. The off state comes from `resolveShortcut` and `TURNED_OFF_CAPTION`. The spotlight-off tests in DesktopSendKeysMenu.test.tsx and DesktopPhoneBars.test.tsx check that the item is aria-disabled, shows the caption, and that a click sends nothing. **Not checkable here:** whether cfprefsd shows a System Settings write to the long-running daemon (M-242, M-243) |
| 3 | SC3: The hello carries an optional `shortcuts` field with every spec-table action (missing ids get their default) plus appSwitcher/lockScreen/forceQuit. Entries are W3C codes, modifiers ordered Control, Option, Shift, Command, with no Fn or keypad bit, plus an enabled flag. v is unchanged. Fixtures cover defaults, the remap, a disabled id, an unmapped key and a corrupt entry (HKEY-02/03/04) | ✓ VERIFIED | `hotKeyDefaults` matches HOST-SHORTCUTS-SPEC.md §2 id for id (26 ids, plus the three in `fixedShortcuts`). `chordModifiers` order is Control, Option, Shift, Command, and the other bits are dropped. `msgHello.Shortcuts` is `json:"shortcuts,omitempty"`, and `ProtocolVersion = 1`. Tests I ran, all passing: TestParseSymbolicHotKeys_{Defaults, SpacesRemapped, DisabledIsOff, UnmappedKeyDropped, CorruptEntrySkipped, DisabledCorruptIsOff, HostShapes, NotAnObject, CapsOutsideIDs}, TestShortcuts_JSONShape, TestSymbolicHotKeysBridge_* (4), TestShortcutsGolden_Lines, and TestGuestViewer_Golden |
| 4 | SC4: Own-account viewers and guests granted control get the shortcuts. A view-only guest never does. A failed read leaves the field out, logs one debug line, and the viewer connects and streams (HKEY-05, HKEY-06) | ✓ VERIFIED | `shortcutsFor` returns nil before any read unless the rights include `RightsControl`. The three send sites are the own-account hello (manager.go:759), guest admission (guest_viewer.go:171) and SetRights (rights.go:47/75). The knock hello is still `rightsMap(RightsViewOnly)` with no field. Tests passing: TestShortcuts_{ViewOnlyGuestNeverGetsThem, GuestGrantedControlBySetRights, GuestReadmittedWithControl, ReadFailureLeavesFieldOut (one "desktop: shortcuts unreadable", then join), UnwiredReaderRefusesUnderTest, WedgedReadDoesNotHoldTheHello, WedgedReadIsShared} |
| 5 | SC5: A viewer that gets no shortcuts, or one on a Mac with default settings, sends exactly today's chords. DesktopSendKeysMenu.test.tsx runs its table once with no shortcuts and once with a remapped fixture (SKEY-02) | ✓ VERIFIED | `resolveShortcut` returns the fallback constant when the field or the action is absent. The defaults in the host table match the menu constants exactly: CMD_SPACE=spotlight, MISSION_CONTROL=32, PREVIOUS/NEXT_SPACE=79/81, CMD_TAB=appSwitcher, LOCK_SCREEN=lockScreen. The SCENARIOS table (l.242) runs over "prop omitted", "null" and "remapped", plus a partial-report case. The client emits null on a hello without the field, and desktopClient.test.ts checks that on reconnect |
| 6 | The cgo read cannot throw into the daemon: values JSON cannot hold are sanitized, an absent dictionary becomes `{}`, and a non-dictionary is an error | ✓ VERIFIED | `shortcuts_darwin.m` has a depth-capped sanitizer, an `isValidJSONObject` gate, and `@catch (NSException *)` plus `@catch (id)` at both entry points (IN-03 fix). The `_sample` entry point makes no CFPreferences call. All four TestSymbolicHotKeysBridge_* tests pass |
| 7 | No test reads the host's preferences. ReadShortcuts and readSymbolicHotKeys refuse under testing.Testing(). internal/screencap compiles for GOOS=linux CGO_ENABLED=0 through the !darwin stub | ✓ VERIFIED | TestReadShortcuts_RefusesUnderTest passes. `shortcuts_darwin.go:26` refuses in the read. `GOOS=linux CGO_ENABLED=0 go vet ./internal/screencap/` printed linux-vet-ok |
| 8 | At most 64 ids outside the table are reported (as hotkey<id>, lowest ids first), so the report stays well under the 32 KiB signalling limit | ✓ VERIFIED | `maxExtraShortcuts = 64`, with a sort followed by a slice. TestParseSymbolicHotKeys_CapsOutsideIDs passes. The viewer's parseShortcuts also caps at 128 entries and 6 keys |
| 9 | parseShortcuts is a bounded, validated Map: no prototype pollution, strict name and code patterns | ✓ VERIFIED | desktopClient.ts:400-415 (Map, `^[A-Za-z0-9]{1,32}$` / `{1,16}$`, `enabled === true`, keys copied). The hardening cases are in desktopClient.test.ts, which passes |
| 10 | The review warnings are fixed: SetRights' last swap is the last rights message (WR-01), and a wedged cfprefsd cannot hold a hello or pile up threads (WR-02) | ✓ VERIFIED | rights.go reads before taking any lock and holds `v.rightsSendMu` across the swap and the send. shortcuts.go has a single in-flight read, a 500 ms `scWait` timer, and a recover in the read goroutine. TestShortcuts_SetRightsLastSwapIsLastMessage, WedgedReadDoesNotHoldTheHello and WedgedReadIsShared pass (the orchestrator also ran them 60/60 at -cpu=1). See Info finding 1 for a residual ordering note |
| 11 | internal/daemon is unchanged, and NewManager defaults Deps.Shortcuts to screencap.ReadShortcuts. build.yml is unchanged | ✓ VERIFIED | `git diff --quiet cced9f9b -- internal/daemon/` printed daemon-unchanged. manager.go:570-571 sets the default. build.yml is unchanged |
| 12 | TESTING.md: Go 285 / vitest 156 / total 453 with a Phase 25 note, at least one Section 4 row per HKEY/SKEY requirement, and Category BP with M-241..M-244. Repo gates pass | ✓ VERIFIED | `git ls-files` recount gives 285 and 156. Row counts: HKEY-01 3, 02 1, 03 3, 04 5, 05 2, 06 1, SKEY-01 3, 02 3, 03 2, 04 3. Category BP is at l.3016, and M-241's first step captures the VM's real dictionary (the amended plan-check deferral). check-traceability-paths, check-brand and check-share-removal all exit 0 |

**Score:** 10/12 truths verified (0 present but behavior-unverified; 2 uncertain, with the real-Mac halves routed to Phase 26)

### Required Artifacts

| Artifact | Expected | Status | Details |
|----------|----------|--------|---------|
| `internal/screencap/shortcuts.go` | Shortcut, defaults table, ParseSymbolicHotKeys, ReadShortcuts | ✓ VERIFIED | Substantive (about 260 lines). Used by internal/desktop (alias + default reader) |
| `internal/screencap/keytable.go` | CodeForVK | ✓ VERIFIED | Called by `chord()`. Covered by TestCodeForVK_ReversesKeyTable |
| `internal/screencap/shortcuts_darwin.go` / `.m` | cgo read, sanitizer, @try/@catch | ✓ VERIFIED | Synchronize comes before copy. Both functions are declared and called |
| `internal/screencap/shortcuts_other.go` | `//go:build !darwin` stub | ✓ VERIFIED | Has no cgo. Its read returns an error |
| `internal/screencap/testdata/symbolichotkeys.jsonl` | named fixtures | ✓ VERIFIED | Has the spaces-remapped and corrupt-entry lines, among others |
| `internal/desktop/shortcuts.go` | alias + shortcutsFor | ✓ VERIFIED | One gate serves all three send sites |
| `internal/desktop/manager.go`, `guest_viewer.go`, `rights.go` | wire fields, Deps default, send sites | ✓ VERIFIED | Both fields are omitempty, so existing goldens are unchanged |
| `internal/desktop/testdata/signal-v1.jsonl`, `signal-guest-v1.jsonl` | golden lines | ✓ VERIFIED | hello-server-shortcuts and shortcuts-rights-control are read by Go and by vitest |
| `frontend/src/lib/desktopClient.ts` | MacShortcuts, parseShortcuts, shortcuts event | ✓ VERIFIED | Emitted on hello (l.848) and on guest rights (l.880-882) |
| `frontend/src/components/DesktopSendKeysMenu.tsx` | resolveShortcut, chordGlyphs, TURNED_OFF_CAPTION | ✓ VERIFIED | Every item gets a hint. An off item is disabled and sends nothing |
| `DesktopView.tsx` / `DesktopControlBar.tsx` / `DesktopPhoneLayer.tsx` / `DesktopPhoneBars.tsx` | prop chain to every mount | ✓ VERIFIED | Both DesktopSendKeysMenu mounts receive `shortcuts` |
| `TESTING.md` | manifest, traceability, Category BP | ✓ VERIFIED | Gates pass |

### Key Link Verification

| From | To | Via | Status | Details |
|------|----|-----|--------|---------|
| screencap/shortcuts.go | keytable.go | CodeForVK + IsModifierCode in `chord()` | WIRED | |
| screencap/shortcuts.go | shortcuts_darwin.go / _other.go | ReadShortcuts → readSymbolicHotKeys | WIRED | |
| shortcuts_darwin.go | shortcuts_darwin.m | C.pc_symbolic_hotkeys / _sample | WIRED | |
| desktop/manager.go | screencap.ReadShortcuts | `d.Shortcuts = screencap.ReadShortcuts` in NewManager | WIRED | The daemon builds its Manager through NewManager without setting Shortcuts, so production gets the real reader |
| desktop/shortcuts.go | hello / admission rights / SetRights rights | `m.shortcutsFor(rights)` | WIRED | |
| desktopClient.ts | DesktopView.tsx | `client.on('shortcuts', setShortcuts)` in the offs array | WIRED | |
| DesktopView.tsx | DesktopControlBar / DesktopPhoneLayer → DesktopPhoneBars | props / bars Pick spread | WIRED | |
| DesktopSendKeysMenu.tsx | ContextMenu | `hint`, `disabled` | WIRED | |
| signal-guest-v1.jsonl | desktopClient.guest.test.ts | golden line read by name | WIRED | |

### Data-Flow Trace (Level 4)

| Artifact | Data Variable | Source | Produces Real Data | Status |
|----------|---------------|--------|--------------------|--------|
| DesktopSendKeysMenu items | `shortcuts` prop | DesktopView state ← client `shortcuts` event ← `parseShortcuts(hello.shortcuts / rights.shortcuts)` ← daemon `shortcutsFor` ← `Deps.Shortcuts` = `screencap.ReadShortcuts` ← cgo CFPreferences read | Yes, a real preferences read in production. A nil result means a fallback by design | ✓ FLOWING |

### Behavioral Spot-Checks

| Behavior | Command | Result | Status |
|----------|---------|--------|--------|
| Parser, bridge and keytable tests | `GOTOOLCHAIN=go1.26.11 go test -race -count=1 -run '^(TestParseSymbolicHotKeys_\|TestShortcuts_\|TestReadShortcuts_\|TestCodeForVK_\|TestKeytable_\|TestSymbolicHotKeysBridge_)' ./internal/screencap/` | 21 PASS, ok | ✓ PASS |
| Desktop wire, guest and golden tests | `go test -race -count=1 -run '^(TestShortcuts_.*\|TestShortcutsGolden_Lines\|TestGuestViewer_Golden\|TestProtocolGolden_.*\|TestHello_.*)$' ./internal/desktop/` | 17 PASS, ok | ✓ PASS |
| Off-darwin compile | `GOOS=linux CGO_ENABLED=0 go vet ./internal/screencap/` | clean | ✓ PASS |
| Viewer tests (6 files) | `pnpm --dir frontend exec vitest run` on the menu, view, phone bars, guest bar, client and guest client tests | 6 files, 375 tests passed | ✓ PASS |
| Repo gates | check-traceability-paths / check-brand / check-share-removal | 0 / 0 / 0 | ✓ PASS |
| Full suites (orchestrator, HEAD) | `go test -race -short ./...`, `pnpm test`, `tsc --noEmit` | 3287 Go tests and 2917 vitest tests passed, tsc clean | ✓ PASS (not re-run here; this also covers the Phase 24 regression set) |

### Probe Execution

Not applicable. The phase declares no `scripts/*/tests/probe-*.sh` probes.

### Requirements Coverage

| Requirement | Source Plan | Description | Status | Evidence |
|-------------|-------------|-------------|--------|----------|
| HKEY-01 | 25-01, 25-03, 25-04 | Fresh read of com.apple.symbolichotkeys on every connect | ✓ SATISFIED (real-Mac cache drop: human, M-242) | Synchronize before copy; no cache; TestShortcuts_FreshReadPerHello |
| HKEY-02 | 25-01, 25-04 | Every spec-table action under a stable name, defaults for missing ids, the fixed three | ✓ SATISFIED | Table matches the spec; TestParseSymbolicHotKeys_Defaults (29 entries) |
| HKEY-03 | 25-01, 25-04 | Off is reported off; a remap is reported with its new keys | ✓ SATISFIED | DisabledIsOff, DisabledCorruptIsOff, SpacesRemapped, bridge SpecRemapEndToEnd |
| HKEY-04 | 25-01, 25-03, 25-04 | Optional hello field, W3C codes with modifiers ordered, v unchanged | ✓ SATISFIED | omitempty; ProtocolVersion 1; golden lines in Go and vitest |
| HKEY-05 | 25-03, 25-04 | Only control holders get it | ✓ SATISFIED | RightsControl gate; view-only and guest tests |
| HKEY-06 | 25-03, 25-04 | Read failure: field omitted, one debug line, normal connect | ✓ SATISFIED | ReadFailureLeavesFieldOut; WedgedRead* |
| SKEY-01 | 25-02, 25-04 | Each item sends the reported chord for its action | ✓ SATISFIED (real-Mac effect: human, M-241) | PLAIN_ITEMS + lockScreen; DesktopView e2e |
| SKEY-02 | 25-02, 25-04 | Older Mac: exactly today's chords | ✓ SATISFIED | SCENARIOS undefined/null; client emits null |
| SKEY-03 | 25-02, 25-04 | Off item disabled with "Turned off on this Mac" | ✓ SATISFIED | spotlight-off and lock-off tests |
| SKEY-04 | 25-02, 25-04 | Chord shown as a hint | ✓ SATISFIED | chordGlyphs; ⌃⌘← asserted in the menu, view and phone tests |

Orphaned requirements: none. REQUIREMENTS.md maps exactly HKEY-01..06 and SKEY-01..04 to Phase 25, and every one appears in a plan's `requirements` field.

### Anti-Patterns Found

| File | Line | Pattern | Severity | Impact |
|------|------|---------|----------|--------|
| (all phase files) | — | TBD / FIXME / XXX / TODO / HACK / placeholder in added lines | none found | — |
| phase test files | — | added fixed sleeps (`time.Sleep` / `setTimeout(` / `sleep(`) | 0 found | — |
| `internal/desktop/rights.go` | 47-75 | WR-01 residual ordering (see Info 1) | ℹ️ Info | Not reachable from the app's sharer UI |
| `internal/desktop/shortcuts.go` | 16 | 500 ms read bound gives a silent fallback | ℹ️ Info | Real-Mac latency check routed to Phase 26 |

**Info 1 (WR-01 residual).** The fix guarantees that whichever call swaps the bits last also sends the last rights message. But the preferences read now happens before the lock, so a grant whose read is slow can be applied after a later revoke. The final state is then control on. Page and daemon agree, and the sharer's viewer list shows the live state. `TestShortcuts_SetRightsLastSwapIsLastMessage` accepts either final state. The app's sharer UI cannot trigger this: `ViewerList.run` drops a second call while one is in flight for that viewer (`busy[id]`). It needs concurrent PUT /desktop/share/viewers/{id}/rights calls. This is advisory only. Doing the read after `rightsSendMu.Lock()` would restore request order, at the cost of up to 500 ms held per viewer.

**Info 2.** `internal/desktop/export_test.go` was edited by the WR-02 fix (SetShortcutsWaitForTest, WaitShortcutsReadForTest) and is not in any plan's `files_modified`. It is an existing test-helper file, so no new TESTING.md row is needed.

**Info 3 (IN-02, deferred by the review disposition).** Fn and NumericPad are re-added only for arrows. This is latent for the six current items and routed to Phase 26 (see the human verification list).

### Human Verification Required

These all belong to the Phase 26 VM / office-Mac check. Details are in the frontmatter `human_verification` list.

1. **M-241: Spaces remapped to Ctrl+Cmd+Arrow.** It starts by capturing the VM's real AppleSymbolicHotKeys and checking ids and defaults against the table and fixtures (the deferral recorded in "Amended at plan check"). Then Previous/Next Space should switch Spaces from the browser, the Desktop tab and the iPhone viewer, and the other four items should do what they say.
2. **M-242: A System Settings change is seen at the next connect, with no restart.**
3. **M-243: Spotlight turned off.** Cmd+Space should be greyed with "Turned off on this Mac" and do nothing. After turning it back on, it should show ⌘Space again.
4. **M-244: v2.0.1 Mac and default settings.** Both should give today's chords and hints.
5. **Read latency.** No "shortcuts unreadable ... timed out" line on a real Mac, so the 500 ms bound does not quietly force the fallback.
6. **IN-02.** Show Desktop (F11) and a keypad shortcut posted without Fn/NumericPad, before any client adds such an item.

### Gaps Summary

No gaps. Everything that can be checked in this codebase holds. The host reads the preferences freshly and safely and parses them into the spec's exact shape. The defaults table matches the spec. Only viewers holding control get the field. A failed or wedged read leaves the field out and the hello still goes out. The viewer sends the reported chord from all three surfaces, falls back to today's chords when nothing is reported, disables items that are off with the required caption, and shows the glyph hint. Every requirement ID is accounted for and traced in TESTING.md. The two truths left UNCERTAIN are the real-Mac halves of SC1 and SC2: whether Spaces actually switch, and whether a System Settings write reaches the daemon's next read. Only the Phase 26 VM and office-Mac run (M-241..M-244) can show those, so the status is human_needed, not passed.

---

_Verified: 2026-12-04T08:05:00Z_
_Verifier: Claude (gsd-verifier)_

## Re-verification 2026-12-05 (human items, run in Phase 26)

The two truths that needed a real Mac passed in the `portty-test` VMs on v2.1 builds (26-VM-CHECK.md, 26-VM-BROWSER-CHECK.md; results in 25-UAT.md):

- M-241: PASS in the Desktop tab (scratch v2.1.0), the Chrome browser viewer and Chrome iPhone emulation (v2.1.0-rc.1 release DMG). The VM's real `com.apple.symbolichotkeys` matched `hotKeyDefaults` and the fixtures.
- M-242, M-243, M-244: PASS. Read latency: PASS (indirect).
- IN-02: confirmed latent (F11 without Fn does not fire). No current Send Keys item is affected. Carried to the next milestone.
- Office Mac and real iPhone: waived by the owner in favour of the VM checks (Phase 26 SC2); optional follow-up.

Status moves from human_needed to passed.

