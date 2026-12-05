---
phase: 25-mac-shortcuts-in-send-keys
plan: 03
subsystem: desktop-wire
tags: [desktop, signalling, hello, rights, shortcuts, golden-files, vitest]
status: complete

requires:
  - phase: 25-01
    provides: "screencap.Shortcut, screencap.ReadShortcuts (refuses under tests), screencap.ParseSymbolicHotKeys"
  - phase: 25-02
    provides: "parseShortcuts and the client's shortcuts event in frontend/src/lib/desktopClient.ts"
provides:
  - "desktop.Shortcut (alias of screencap.Shortcut) and (m *Manager) shortcutsFor(r Rights), the one gate on RightsControl"
  - "msgHello.Shortcuts and msgRights.Shortcuts, both json:\"shortcuts,omitempty\"; ProtocolVersion stays 1"
  - "Deps.Shortcuts, which NewManager defaults to screencap.ReadShortcuts when nil (internal/daemon unchanged)"
  - "Three send sites: the own-account hello, the guest admission rights message, and SetRights' rights message"
  - "Golden lines hello-server-shortcuts (signal-v1.jsonl) and shortcuts-rights-control (signal-guest-v1.jsonl)"
affects: [25-04 TESTING.md, 26 real-Mac check, Portty Mobile hello.shortcuts]

actuals:
  tokens: 6250
  tasks: 3
  commits: 3
plan_head_before: 75db8b7822e642ec6b7d1edb41c7e9c4f5bf5087
plan_head_after: f8685ebf2569d32326b9e2d1118b9373d9c674f3

tech-stack:
  added: []
  patterns:
    - "One helper on the Manager decides who gets an optional field and reads the native source; every send site calls it with the recipient's rights"

key-files:
  created:
    - internal/desktop/shortcuts.go
    - internal/desktop/shortcuts_test.go
  modified:
    - internal/desktop/manager.go
    - internal/desktop/guest_viewer.go
    - internal/desktop/rights.go
    - internal/desktop/protocol_test.go
    - internal/desktop/testdata/signal-v1.jsonl
    - internal/desktop/testdata/signal-guest-v1.jsonl
    - frontend/src/lib/__tests__/desktopClient.test.ts
    - frontend/src/lib/__tests__/desktopClient.guest.test.ts

key-decisions:
  - "shortcutsFor checks RightsControl before it calls the reader, so a viewer without control never causes a read"
  - "SetRights reads the shortcuts in its send line, which already runs after m.rmu.Unlock(); no Manager lock is held during the read"
  - "A control-granting SetRights reads again even when control was already on: every control-granting message gets a fresh read, as CONTEXT [Read] says"

patterns-established:
  - "fakeShortcuts test reader: atomic call counter, one fixed map nobody mutates, optional error"

requirements-completed: [HKEY-01, HKEY-04, HKEY-05, HKEY-06]

coverage:
  - id: D1
    description: "An own-account hello carries the Mac's shortcuts in the spec's shape, with v still 1"
    requirement: HKEY-04
    verification:
      - kind: integration
        ref: "internal/desktop/shortcuts_test.go#TestShortcuts_OwnAccountHelloCarriesTheMacsChords"
        status: pass
      - kind: unit
        ref: "internal/desktop/protocol_test.go#TestShortcutsGolden_Lines"
        status: pass
      - kind: unit
        ref: "frontend/src/lib/__tests__/desktopClient.test.ts#turns the golden hello-server-shortcuts line into a shortcuts Map, and hello-server into null (Phase 25)"
        status: pass
  - id: D2
    description: "A fresh read for every hello and every control-granting rights message"
    requirement: HKEY-01
    verification:
      - kind: integration
        ref: "internal/desktop/shortcuts_test.go#TestShortcuts_FreshReadPerHello"
        status: pass
  - id: D3
    description: "Only viewers holding control get the field: view-only guests never do, guests get it when control is granted (SetRights or readmission)"
    requirement: HKEY-05
    verification:
      - kind: integration
        ref: "internal/desktop/shortcuts_test.go#TestShortcuts_ViewOnlyGuestNeverGetsThem"
        status: pass
      - kind: integration
        ref: "internal/desktop/shortcuts_test.go#TestShortcuts_GuestGrantedControlBySetRights"
        status: pass
      - kind: integration
        ref: "internal/desktop/shortcuts_test.go#TestShortcuts_GuestReadmittedWithControl"
        status: pass
      - kind: unit
        ref: "frontend/src/lib/__tests__/desktopClient.guest.test.ts#decodes shortcuts-rights-control to the control rights and a shortcuts Map (Phase 25)"
        status: pass
  - id: D4
    description: "A failed read leaves the field out, logs one debug line, and the viewer still joins and streams"
    requirement: HKEY-06
    verification:
      - kind: integration
        ref: "internal/desktop/shortcuts_test.go#TestShortcuts_ReadFailureLeavesFieldOut"
        status: pass
      - kind: integration
        ref: "internal/desktop/shortcuts_test.go#TestShortcuts_UnwiredReaderRefusesUnderTest"
        status: pass

duration: ~10 min
completed: 2026-12-04
---

# Phase 25 Plan 03: The daemon sends the Mac's shortcuts to viewers holding control Summary

**The Mac's shortcuts now go out on the wire. An own-account viewer gets them in its hello. A guest gets them on the rights message that grants it control, whether at admission or from SetRights. A single helper, `shortcutsFor(rights)`, makes the call: no control means no field and no read, and a failed read means no field plus one debug line. Example: the spec's remapped Mac arrives as `spaceLeft` = `[ControlLeft, MetaLeft, ArrowLeft]`.**

## Performance

- **Duration:** about 10 min
- **Completed:** 2026-12-04
- **Tasks:** 3 of 3
- **Files:** 2 created, 8 modified

## Accomplishments

- `internal/desktop/shortcuts.go` adds `type Shortcut = screencap.Shortcut` and `shortcutsFor`. Without `RightsControl` it returns nil and never calls the reader. Otherwise it reads once. On an error it logs `slog.Debug("desktop: shortcuts unreadable", "err", err)` and returns nil. There is no cache.
- `msgHello.Shortcuts` and `msgRights.Shortcuts` both use `omitempty`. With a nil result, every message marshals to the same bytes as before, and every existing golden test still passes.
- `Deps.Shortcuts` is defaulted in `NewManager` to `screencap.ReadShortcuts`, so `internal/daemon` is unchanged (diff against cced9f9b is empty).
- The guest's knock hello is untouched; its guard line is still present. The admission rights message and SetRights' message both carry `m.shortcutsFor(...)`.
- 7 `TestShortcuts_` tests, the Go `TestShortcutsGolden_Lines`, and one vitest per client (own-account and guest) cover the two new golden lines.

## Task Commits

1. **Task 1 (tracer): own-account hello end to end:** `d321f644` (feat)
2. **Task 2 (tdd): guest rights sites, fresh read, failure, view-only:** `65e37249` (feat)
3. **Task 3 (tdd): golden lines checked in Go and vitest:** `f8685ebf` (test)

Tracer gate: Task 1's verify was re-run end to end before expanding: the shortcuts test and every existing hello/golden test passed.

## Test Results

- `go test -race -count=1 -run '^TestShortcuts_' ./internal/desktop/`: 7/7 PASS
- `go test -race -cpu=1 -count=20 -run '^TestShortcuts_' ./internal/desktop/`: ok (20/20, 23.1s)
- `go test -race -count=1 -run '^(TestGuestRights_|TestGuestViewer_|TestHello_)' ./internal/desktop/`: ok
- `go test -race -count=1 -run '^(TestShortcutsGolden_Lines|TestGuestViewer_Golden|TestProtocolGolden_.*|TestAudio_GoldenLines|TestUnlock_GoldenLines|TestControl_GoldenServerLines)$' ./internal/desktop/`: all 9 PASS
- `go test -race -short -count=1 ./internal/desktop/ ./internal/screencap/`: ok (199.7s, 19.9s)
- vitest on the four golden readers (desktopClient, desktopClient.guest, DesktopView.quality, DesktopUnlockPanel): 4 files, 167 tests passed. `tsc -p tsconfig.json --noEmit`: clean.
- `gofmt -l internal/desktop`: clean. `go vet ./internal/desktop/`: ok. `bash tests/check-brand.sh`: clean. `time.Sleep` in shortcuts_test.go: 0.

## TDD Gate Compliance

Task 2: the guest tests were written before the send-site edits. They failed as expected: `TestShortcuts_GuestGrantedControlBySetRights` and `_GuestReadmittedWithControl` reported "present false, reads = 0". After the two one-line edits they passed. The RED run also caught a mistake in one test (`_ViewOnlyGuestNeverGetsThem` skipped the waiting admission message), which was fixed before GREEN. Task 3's golden lines are test data. The `msgRights` field from Task 2 is what makes `TestGuestViewer_Golden`'s byte round trip of `shortcuts-rights-control` pass. Without that field the round trip would drop the shortcuts and fail.

## Decisions Made

See `key-decisions` in the frontmatter.

## Deviations from Plan

None that change behaviour. Small test-shape notes:
- Task 1: "the viewer streams" is checked with the existing `requireKeyframe(firstAU)` helpers after `env.join`. `env.join` dials its own connection and sends its own hello, so the read count is checked before the join.
- Task 2, failure case: the one-line count is checked right after the first hello. The later `env.join` makes its own hello, and that hello logs its own line.
- Task 3: the guest vitest reads the last rights event with `events[events.length - 1]` rather than `.at(-1)`, because the frontend tsconfig's lib does not include ES2022 (tsc flagged it).

## Issues Encountered

None.

## Known Stubs

None.

## Threat Flags

None. The only new surface is the planned one: who gets the field (T-25-09) and the read on the hello path (T-25-10, T-25-11). Both are mitigated and tested as the register says.

## Next Phase Readiness

25-04 can record `internal/desktop/shortcuts_test.go` (new) and the edited `protocol_test.go`, `desktopClient.test.ts` and `desktopClient.guest.test.ts` in TESTING.md. Phase 26 still owns the System Settings end-to-end check (M-242).

## Self-Check: PASSED

- FOUND: internal/desktop/shortcuts.go, internal/desktop/shortcuts_test.go
- FOUND: d321f644, 65e37249, f8685ebf (ancestors of HEAD)
