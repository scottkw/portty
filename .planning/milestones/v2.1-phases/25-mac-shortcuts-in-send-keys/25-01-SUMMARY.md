---
phase: 25-mac-shortcuts-in-send-keys
plan: 01
subsystem: screencap
tags: [cgo, objective-c, cfpreferences, symbolichotkeys, json, keytable]
status: complete

requires: []
provides:
  - "screencap.Shortcut wire type (Keys json:\"keys\" never null, Enabled json:\"enabled\")"
  - "screencap.ParseSymbolicHotKeys(b []byte) (map[string]Shortcut, error): pure Go, any GOOS"
  - "screencap.ReadShortcuts() (map[string]Shortcut, error): refuses with ErrRefusedInTest under testing.Testing()"
  - "screencap.CodeForVK(vk uint16) (string, bool): reverse of keyTable"
  - "pc_symbolic_hotkeys cgo read (synchronize then copy, sanitized JSON) and a !darwin stub"
affects: [25-03 desktop wire and daemon wiring, 25-04 TESTING.md, 26 real-Mac check]

actuals:
  tokens: 7400
  tasks: 2
  commits: 2
plan_head_before: 166d7d4d548e19d6ad73fa5acda19027862218ed
plan_head_after: f5d5a2df7c6edbabbffa0efd6ebd1bc85db53046

tech-stack:
  added: []
  patterns:
    - "cgo bridge that serializes a CF dictionary to JSON through a sanitizer, so the parse stays pure Go"
    - "test-only sample entry point (pc_symbolic_hotkeys_sample) that shares the real conversion helper and makes no preferences call"

key-files:
  created:
    - internal/screencap/shortcuts.go
    - internal/screencap/shortcuts_darwin.go
    - internal/screencap/shortcuts_darwin.m
    - internal/screencap/shortcuts_other.go
    - internal/screencap/shortcuts_test.go
    - internal/screencap/shortcuts_darwin_test.go
    - internal/screencap/testdata/symbolichotkeys.jsonl
  modified:
    - internal/screencap/keytable.go
    - internal/screencap/keytable_test.go

key-decisions:
  - "JSON route via NSJSONSerialization behind a depth-capped sanitizer (no new module); an absent AppleSymbolicHotKeys is {} so every id keeps its default"
  - "Ids outside the table must be canonical base-10 strings (strconv.Itoa(id) == key), so '032' cannot shadow table id 32"
  - "readSymbolicHotKeys also refuses under testing.Testing(), on top of ReadShortcuts, so no test can read the host's preferences even through the internal function"
  - "The 64-id cap count is returned by an unexported parseSymbolicHotKeys; ReadShortcuts logs one slog.Debug line when ids are dropped; the exported signature is unchanged"

patterns-established:
  - "Whole-report test assertions: start from a hand-written wantDefaults() map, apply the case's changes, compare every entry both ways (missing and extra)"

requirements-completed: [HKEY-01, HKEY-02, HKEY-03, HKEY-04]

coverage:
  - id: D1
    description: "Read of com.apple.symbolichotkeys through cgo, safe against values JSON cannot hold"
    requirement: HKEY-01
    verification:
      - kind: unit
        ref: "internal/screencap/shortcuts_darwin_test.go#TestSymbolicHotKeysBridge_DropsWhatJSONCannotHold"
        status: pass
      - kind: unit
        ref: "internal/screencap/shortcuts_darwin_test.go#TestSymbolicHotKeysBridge_AbsentIsEmptyObject"
        status: pass
      - kind: unit
        ref: "internal/screencap/shortcuts_darwin_test.go#TestSymbolicHotKeysBridge_NonDictionaryIsAnError"
        status: pass
  - id: D2
    description: "Spec defaults table plus the fixed three (29 entries from an empty dictionary)"
    requirement: HKEY-02
    verification:
      - kind: unit
        ref: "internal/screencap/shortcuts_test.go#TestParseSymbolicHotKeys_Defaults"
        status: pass
  - id: D3
    description: "Off and remapped entries: the spec's Ctrl+Cmd+Arrow Spaces remap, disabled ids, unmapped and corrupt entries left out, real-host shapes"
    requirement: HKEY-03
    verification:
      - kind: unit
        ref: "internal/screencap/shortcuts_darwin_test.go#TestSymbolicHotKeysBridge_SpecRemapEndToEnd"
        status: pass
      - kind: unit
        ref: "internal/screencap/shortcuts_test.go#TestParseSymbolicHotKeys_SpacesRemapped"
        status: pass
      - kind: unit
        ref: "internal/screencap/shortcuts_test.go#TestParseSymbolicHotKeys_DisabledIsOff"
        status: pass
      - kind: unit
        ref: "internal/screencap/shortcuts_test.go#TestParseSymbolicHotKeys_UnmappedKeyDropped"
        status: pass
      - kind: unit
        ref: "internal/screencap/shortcuts_test.go#TestParseSymbolicHotKeys_CorruptEntrySkipped"
        status: pass
      - kind: unit
        ref: "internal/screencap/shortcuts_test.go#TestParseSymbolicHotKeys_HostShapes"
        status: pass
  - id: D4
    description: "Entry shape: keys never null, report bounded (64 extra ids, under 8 KiB for defaults), results do not alias the table"
    requirement: HKEY-04
    verification:
      - kind: unit
        ref: "internal/screencap/shortcuts_test.go#TestShortcuts_JSONShape"
        status: pass
      - kind: unit
        ref: "internal/screencap/shortcuts_test.go#TestParseSymbolicHotKeys_CapsOutsideIDs"
        status: pass
      - kind: unit
        ref: "internal/screencap/shortcuts_test.go#TestShortcuts_ResultsDoNotAlias"
        status: pass

duration: ~5min (from recorded start; plan reading not included)
completed: 2026-12-04
---

# Phase 25 Plan 01: Read and parse the Mac's symbolic hot keys Summary

**The Mac's `com.apple.symbolichotkeys` is read with a cgo CFPreferences bridge (synchronize, then copy, then a sanitizer, then NSJSONSerialization inside @try/@catch) and parsed in pure Go into the spec's named report. Example: the spec's remapped Mac (ids 79/81 = 65535, 123|124, 9699328) comes out as `spaceLeft` = `[ControlLeft, MetaLeft, ArrowLeft]`.**

## Performance

- **Duration:** about 5 min of execution after the start time was recorded
- **Completed:** 2026-12-04
- **Tasks:** 2 of 2
- **Files:** 7 created, 2 modified

## Accomplishments

- `ParseSymbolicHotKeys`: the 26 spec-table actions at their defaults plus `appSwitcher`, `lockScreen` and `forceQuit`. Each entry is decoded on its own. `enabled` can be a bool or 0/1. Parameters must be exactly three integers. Modifiers are emitted in the order Control, Option, Shift, Command; Fn, NumericPad, CapsLock and any unknown bits are dropped. Ids outside the table are reported as `hotkey<id>`, at most 64 of them, lowest ids first.
- `CodeForVK`, the reverse of `keyTable`, built once.
- `pc_symbolic_hotkeys` (the real read) and `pc_symbolic_hotkeys_sample` (in-memory dictionaries for tests, with no CFPreferences call) go through one shared JSON helper. A nil dictionary becomes `{}`. A value that is not a dictionary is error -90502.
- A `!darwin` stub, so `GOOS=linux CGO_ENABLED=0` compiles and its read returns an error.
- Fixture suite (`testdata/symbolichotkeys.jsonl`, 6 named cases) and 11 parser tests plus 4 bridge tests.

## Task Commits

1. **Task 1 (tracer): bridge + parser end to end:** `90d8a840` (feat)
2. **Task 2 (tdd): fixture suite, non-darwin stub, CodeForVK test:** `f5d5a2df` (test)

## Test Results

- `go test -race -count=1 -run '^(TestParseSymbolicHotKeys_|TestShortcuts_|TestReadShortcuts_|TestCodeForVK_|TestKeytable_|TestSymbolicHotKeysBridge_)' ./internal/screencap/`: all 19 PASS
- `go test -race -short -count=1 ./internal/screencap/`: ok (21.5s)
- `GOOS=linux CGO_ENABLED=0 go vet ./internal/screencap/`: ok. `go vet ./internal/screencap/ ./internal/desktop/`: ok
- `gofmt -l internal/screencap`: clean. `bash tests/check-brand.sh`: clean. `internal/daemon/` is unchanged since cced9f9b.
- Mutation checks, run and then reverted: making off entries carry nil `Keys` failed 7 tests, and putting Command first in the modifier order failed 4 tests.

## TDD Gate Compliance

Task 2 wrote its tests against the parser Task 1 had already committed. None of them failed, so no parser rule was missing and Task 2 needed no GREEN commit to `shortcuts.go`. To show the tests are not vacuous, the two mutation checks above stood in for a RED run.

## Decisions Made

See `key-decisions` in the frontmatter. The two that go beyond the plan's text are the canonical-id rule for ids outside the table and the second `testing.Testing()` guard on `readSymbolicHotKeys`.

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 2 - Safety] `readSymbolicHotKeys` also refuses under tests**
- **Found during:** Task 1
- **Issue:** The plan guards only `ReadShortcuts`. A future test that called the unexported raw read would read the host's real preferences, which a hard constraint of this phase forbids.
- **Fix:** Added a `testing.Testing()` refusal to `readSymbolicHotKeys`, following the house rule that every real bridge refuses under tests.
- **Files modified:** internal/screencap/shortcuts_darwin.go
- **Commit:** 90d8a840

**2. [Rule 1 - Bug] Ids outside the table must be canonical**
- **Found during:** Task 1
- **Issue:** `strconv.Atoi` accepts "032" and "+32". A non-canonical key could then be treated as table id 32 and race with the real "32" entry, because map iteration order is random.
- **Fix:** A key is skipped unless `strconv.Itoa(id) == key`.
- **Files modified:** internal/screencap/shortcuts.go
- **Commit:** 90d8a840

Small placement change: the shared test helpers (`on`, `off`, `wantShortcut`) live in `shortcuts_test.go`, which has no build tag, so the darwin-only bridge test and the any-GOOS parser test can both use them.

## Issues Encountered

None.

## Known Stubs

None. `shortcuts_other.go` is the intended non-darwin read error (CONTEXT [Parse]), not a stub.

## Threat Flags

None. The only new surface is the planned one: the read of the preferences (T-25-01..04). It is mitigated as the threat register says.

## Next Phase Readiness

25-03 can use `screencap.ReadShortcuts`, `screencap.Shortcut` and `ParseSymbolicHotKeys` exactly as the plan's interface states. Phase 26 still needs to check the ids and defaults against a real macOS dictionary in the VM.

## Self-Check: PASSED

- FOUND: internal/screencap/shortcuts.go, shortcuts_darwin.go, shortcuts_darwin.m, shortcuts_other.go, shortcuts_test.go, shortcuts_darwin_test.go, testdata/symbolichotkeys.jsonl
- FOUND: 90d8a840, f5d5a2df (ancestors of HEAD)
