---
phase: 23-audio-adaptive-quality-unlock-and-release
fixed_at: 2026-11-28T21:10:00Z
review_path: .planning/phases/23-audio-adaptive-quality-unlock-and-release/23-REVIEW.md
iteration: 1
findings_in_scope: 1
fixed: 1
skipped: 0
deferred: 10
status: all_fixed
---

# Phase 23: Code Review Fix Report

**Fixed at:** 2026-11-28
**Source review:** .planning/phases/23-audio-adaptive-quality-unlock-and-release/23-REVIEW.md
**Iteration:** 1
**Scope (orchestrator-selected):** ME-01. LO-01 to LO-10 stay as recorded follow-ups.

**Summary:**
- Findings in scope: 1 (ME-01)
- Fixed: 1
- Deferred (out of scope by decision): 10 (LO-01 to LO-10)

## Disposition

| ID | Severity | Disposition | Commit(s) | Regression test |
|---|---|---|---|---|
| ME-01 | Medium | Fixed | `3eb0072e` | `TestUnlock_FlagLagNeverTypesIntoAnUnlockedDesktop` (internal/desktop/unlock_test.go) |

## Fixed Issues

### ME-01: The per-key lock gate cannot see the lock flag's own ~2 s lag, so the retype could type the password, and Return, into a Mac that had just unlocked

**Files modified:** `internal/desktop/unlock.go`, `internal/desktop/unlock_test.go`, `TESTING.md`
**Commit:** `3eb0072e`
**Applied fix:**
- After a still-locked 10 s check, `attemptUnlock` now waits `unlockFlagLag` (3 s, more than the flag's measured ~2 s lag). It then takes a fresh `lockedForKey` read before it announces `retrying` or posts any retyped key. If the Mac reads unlocked there, the submit ends as `ulUnlocked`: Portty's success, the `unlocked` audit line, the re-lock armed and no failure counted.
- The per-key reads in `typeStrokes` were already in place and are unchanged. Every stroke and both Returns go out only after a fresh locked read, so the first read that says unlocked stops the rest.
- Failure counting, the pause rule and the audit lines are unchanged.

**Tests (written first; the two timing cases failed before the fix):**
- `accepted 9 s after Return` (the flag clears at 11 s): no retype, the viewer hears `unlocking, unlocked`, and no key goes out after the acceptance.
- `still locked after the settle`: exactly one retype, starting 13 s after the first Return.
- `unlocked before the first Return` and `unlocked mid-retype`: no key after the read that says unlocked, and no Return.
- Two existing tests were updated for the new timing. In `TestUnlock_RetriesOnceThenFails`, Return to the retry is now 13 s. In `TestUnlock_UnlockedBeforeTheRetypeTypesNothing/in the middle of the retype`, the unlock now lands at 13.1 s.

**Residual (human verification):** This is a timing fix, so the logic needs a person to confirm it. The flag lag is a measured figure, not a guarantee. An acceptance that lands more than 3 s after the check's last locked read is still invisible to the gate. The review's stronger option, gating keys on a signal that changes at acceptance (such as loginwindow frontmost or the shield window), was not taken.

## Verification

All runs were in the isolated worktree checkout:
- `GOTOOLCHAIN=go1.26.11 go test -race -count=1 ./internal/desktop/ -run 'Unlock|Relock'`: ok
- `GOTOOLCHAIN=go1.26.11 go test -race -count=1 ./internal/desktop/`: ok (195.6 s)
- `go vet ./...`: clean
- `bash tests/check-traceability-paths.sh`: OK (368 paths)
- `bash tests/check-brand.sh`: clean

---

_Fixed: 2026-11-28_
_Fixer: Claude (gsd-code-fixer)_
_Iteration: 1_
