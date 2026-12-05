---
phase: 25-mac-shortcuts-in-send-keys
plan: 02
subsystem: web-viewer
status: complete
tags: [send-keys, shortcuts, desktop-viewer, iphone, frontend]
requires: []
provides:
  - "desktopClient: MacShortcut, MacShortcuts, parseShortcuts, the shortcuts event"
  - "DesktopSendKeysMenu: shortcuts prop, resolveShortcut, chordGlyphs, TURNED_OFF_CAPTION, hints on every item"
  - "shortcuts prop chain DesktopView -> DesktopControlBar and DesktopView -> DesktopPhoneLayer -> DesktopPhoneBars"
affects: [25-03, 25-04]
tech-stack:
  added: []
  patterns:
    - "Wire maps parsed into a Map (never a plain object keyed by wire names), bounded and pattern-checked"
    - "Send Keys items driven by one table of label, action, fallback chord"
key-files:
  created: []
  modified:
    - frontend/src/lib/desktopClient.ts
    - frontend/src/components/DesktopSendKeysMenu.tsx
    - frontend/src/components/DesktopControlBar.tsx
    - frontend/src/components/DesktopView.tsx
    - frontend/src/components/DesktopPhoneLayer.tsx
    - frontend/src/components/DesktopPhoneBars.tsx
    - frontend/src/components/__tests__/DesktopView.test.tsx
    - frontend/src/components/__tests__/DesktopSendKeysMenu.test.tsx
    - frontend/src/components/__tests__/DesktopControlBar.guest.test.tsx
    - frontend/src/components/__tests__/DesktopPhoneBars.test.tsx
    - frontend/src/lib/__tests__/desktopClient.test.ts
    - frontend/src/lib/__tests__/desktopClient.guest.test.ts
decisions:
  - "Types and parseShortcuts live in desktopClient.ts beside parseRights; resolveShortcut and chordGlyphs are exported from DesktopSendKeysMenu.tsx beside the fallback constants (no new module)"
  - "An off item (enabled false, or empty keys) is disabled and its hint reads Turned off on this Mac; inert (window share or disabledReason) still wins for disabled, the hint stays"
  - "chordGlyphs strips Key/Digit only when one character follows, so F11 and other codes pass through unchanged"
metrics:
  duration: "~30 min"
  completed: 2026-12-04
estimate:
  tokens: 120000
  tasks: 3
actuals:
  tokens: 10200
  tasks: 3
  commits: 3
plan_head_before: 166d7d4d548e19d6ad73fa5acda19027862218ed
plan_head_after: 3395f650
---

# Phase 25 Plan 02: Send Keys uses the Mac's reported shortcuts Summary

The web viewer's Send Keys menu now sends the chord the Mac reports for each of its six items. If the Mac reports nothing, or leaves an action out, the item sends today's chord. Items the Mac reports as off are disabled and read "Turned off on this Mac". Every item shows the chord it will send as a Mac-symbol hint (⌃⌘←, ⌃⌘Q). This works in the browser control bar, the Portty app's Desktop tab (the same DesktopView) and the iPhone bars.

## What was built

- **Client (`desktopClient.ts`)**: `parseShortcuts(v)` returns a `Map`. It returns null for anything that is not a plain object. It walks at most 128 entries. Names must match `^[A-Za-z0-9]{1,32}$` and codes `^[A-Za-z0-9]{1,16}$`, with at most 6 keys per entry, and `enabled` counts only when it is exactly `true`. The keys array is copied. Every hello emits a `shortcuts` event: the parsed value, or null when the hello has no field. A guest's rights message emits it only when it carries a well-formed field. A rights message without the field changes nothing.
- **Menu (`DesktopSendKeysMenu.tsx`)**:
  - `resolveShortcut(shortcuts, action, fallback)` returns `{keys, off}`.
  - The five plain items come from one table: appSwitcher, spotlight, missionControl, spaceLeft, spaceRight. Lock Screen… looks up lockScreen.
  - The Lock This Mac confirm sends the resolved lockScreen chord. It sends nothing when lockScreen is off or the view is a window share.
  - `chordGlyphs` writes modifiers in ⌃⌥⇧⌘ order, then the key glyph.
  - `TURNED_OFF_CAPTION` holds the off text.
- **Prop chain**: DesktopView keeps a `shortcuts` state, subscribed through `client.on('shortcuts', setShortcuts)`. It passes the value to DesktopControlBar, and through the DesktopPhoneLayer `bars` object to DesktopPhoneBars. Both mount the same menu, and no phone file has a second chord table.

## Tasks

| # | Task | Commit |
|---|------|--------|
| 1 | Tracer: client event to DesktopView to control bar to input channel (remapped Previous Space) | 5f78e370 |
| 2 | Hints, Turned off on this Mac, chord table run with and without shortcuts; client state-rule tests | bf19c066 |
| 3 | iPhone bars get the shortcuts; end-to-end phone test | 3395f650 |

Tracer gate: Task 1's verify was re-run end to end before expanding (5 files, 307 tests passed, tsc clean).

## Verification

- `pnpm --dir frontend test`: 156 files, 2915 tests passed.
- `pnpm --dir frontend exec tsc -p tsconfig.json`: exit 0.
- `bash tests/check-brand.sh`: passed before every commit.
- All acceptance greps in the plan match their expected counts.
- Mutation check: with `shortcuts` taken out of DesktopView's `bars` object, the DesktopView phone test fails. The file was restored before the commit.

## TDD Gate Compliance

Task 2: the new menu, glyph, hint and caption tests were written first and failed (37 failures, RED) before `chordGlyphs`, the hints and the caption were added (GREEN). The client tests in Task 2 already passed at RED because Task 1, the tracer, had built the client behaviour they cover. Task 3's tests went in together with the one-line prop passes.

## Deviations from Plan

None in behaviour. Two small changes to how the tests are laid out:
- The Phase 25 DesktopView describe sits inside the existing "control bar (Phase 20-07 Task 1)" describe, so it can reuse that block's `ownAccount`, `sendKeysBtn` and `menuItem` helpers. They are scoped to that block.
- Two menu tests at first called `open()` twice. That re-renders the same component instance, so its closed-menu state carries over. The partial-report case was split into two tests. The spotlight-off case checks arrow navigation on the menu that is still open, because a click on a disabled item does not close it.

## Known Stubs

None.

## Threat Flags

None. T-25-05 and T-25-06 are mitigated and tested in desktopClient.test.ts: the result is a Map, `__proto__` and punctuated names are rejected, and the 128-entry and 6-key caps hold. T-25-07 is covered by the inert-with-remapped-report tests: every item is disabled and the confirm never opens.

## Self-Check: PASSED

- Files: all 12 modified files exist.
- Commits: 5f78e370, bf19c066 and 3395f650 are on HEAD (`git rev-list --count 166d7d4d..HEAD` = 3 before this SUMMARY commit).
