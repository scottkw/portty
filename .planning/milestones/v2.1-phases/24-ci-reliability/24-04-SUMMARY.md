---
phase: 24-ci-reliability
plan: 04
subsystem: testing
tags: [go, vitest, flaky-tests, race, verification, testing-md]
requires: [24-01, 24-02, 24-03]
provides:
  - "Merged-tree proof: full Go suite under -race -short and vitest pass in one clean run"
  - "60-run proofs of every named and changed test, 300/300 Handoff at default GOMAXPROCS, 150/150 DisconnectViewer under 24 busy loops"
  - "TESTING.md Phase 24 note and ten CIFL-01 traceability rows"
  - "fix-ci-flaky-tests todo moved to completed with its Resolution"
affects: []
actuals:
  tokens: 6000
  tasks: 3
  commits: 2
plan_head_before: d2c3d8842572e2a8b13bdaf57b222edeeaf8e4c7
plan_head_after: 383e6577b09941205133315b981ffc7db0339e94
tech-stack:
  added: []
  patterns: []
key-files:
  created: []
  modified:
    - TESTING.md
    - .planning/todos/completed/2026-11-28-fix-ci-flaky-tests.md
key-decisions:
  - "No product or test code changed in this plan: every run passed, so there was nothing to fix"
requirements-completed: [CIFL-01]
status: complete
completed: 2026-12-04
---

# Phase 24 Plan 04: Merged-tree verification and records Summary

Every Phase 24 test passes its serialized 60-run on the merged tree, the full Go suite under `-race -short` and vitest pass in one clean run, and TESTING.md and the todo are updated. No code was changed here.

Note on `commits: 2`: the TESTING.md and todo commit (383e6577, recorded as `plan_head_after`) plus the commit that holds this SUMMARY.

## Task 1: full suite and vitest on the merged tree (commit d2c3d884, no edits between)

| Command | Result | Wall | uptime (load avg 1/5/15) at start |
|---|---|---|---|
| `go test -race -short -count=1 -timeout 60m ./...` run 1 | FAIL: one test, `TestNoFakeWhoIsInRelease` (root package), not a flake: `pattern all:frontend/dist: no matching files found` | 216 s | 11.07 7.27 25.34 |
| same, run 2 (after creating `frontend/dist/.gitkeep`) | exit 0, 16 `ok` lines incl. daemon 119 s, desktop 197 s, relay 162 s | 207 s | 13.71 11.80 22.78 (10.02 12.47 20.81 at the end) |
| `cd frontend && pnpm test` | 156 files, 2876 tests passed | 39 s | taken right after run 2 |

Run 1 failed because a fresh worktree has no `frontend/dist`. `build.yml` runs `mkdir -p frontend/dist && touch frontend/dist/.gitkeep` ("Ensure frontend/dist exists for embed") before `go test`, and TESTING.md's test list assumes the same. Creating it (untracked, never staged) is the CI step, not a code change, so run 2 is the clean run on the same commit. Run 1's log was kept in the scratchpad.

## Task 2: serialized runs (all `-race`, one go test process at a time)

Counts are `--- PASS` lines at top level of `-v` output; `fail=0` and exit 0 for every row. `uptime` is the load average right before each run. The host was shared and not quiet at the start (the first two rows followed my own vitest run, load 54 and 24); it was 2 to 4 from the relay row on.

| Test or set | Flags | Passed / runs | Wall | uptime before |
|---|---|---|---|---|
| TestHandoffDesktop_SessionsAndLinkSurvive (daemon) | -cpu=1 | 60/60 | 54 s | 54.47 27.22 25.81 |
| TestDesktopShareAPI_DisconnectViewer (daemon) | -cpu=1 | 60/60 | 35 s | 24.65 23.50 24.51 |
| TestQualityShaped_SlowViewerDoesNotStallOthers (desktop) | -cpu=1 | 60/60 | 1407 s | 16.09 21.47 23.73 |
| TestWatchdog_RetryProbeFailKeepsLapse (desktop) | -cpu=1 | 60/60 | 58 s | 5.60 9.93 11.43 |
| Relay server test set (24-03 regexp verbatim, 36 test functions) | -cpu=1 -short | 2160/2160 (60 x 36) | 252 s | 3.66 8.60 10.83 |
| TestHandoffDesktop_OneShareServerAfterCommit (daemon) | -cpu=1 | 60/60 | 20 s | 2.47 5.51 8.90 |
| TestShutdown_CaptureActiveClearedBeforeExit (daemon) | -cpu=1 | 60/60 | 60 s | 2.34 5.28 8.74 |
| TestQualityShaped_StillScreenDoesNotCollapseEstimate (desktop) | -cpu=1 | 60/60 | 1526 s | 4.04 5.22 8.47 |
| TestQualityShaped_MediumLinkPullsTheTargetDown (desktop) | -cpu=1 | 60/60 | 925 s | 3.48 4.17 4.97 |
| TestSurface_ResetOnCaptureStop (desktop; extra CI-only flake fixed in 24-02) | -cpu=1 | 60/60 | 33 s | 3.78 4.15 4.31 |
| TestSurface_StaleSourceJudgementDoesNotRestart (desktop; new in 24-02) | -cpu=1 | 60/60 | 18 s | 3.18 3.94 4.22 |
| TestHandoffDesktop_SessionsAndLinkSurvive | default GOMAXPROCS | 300/300 | 235 s | 3.11 3.88 4.19 |
| TestDesktopShareAPI_DisconnectViewer under 24 busy loops | -cpu=1 | 150/150 | 85 s | 9.54 5.40 4.72 (110.05 35.38 16.05 after) |

Stress run: 24 background `while :; do :; done` subshells, PIDs written to a scratchpad file (24 lines), a trap killed exactly those PIDs on exit, and afterwards `ps -p` found none of the 24 alive. No pkill or killall, no node process touched. Process `pgrep -f '\.test'` showed no leftover test binary before the run.

Answer to 24-02's open question: `TestQualityShaped_SlowViewerDoesNotStallOthers` passed 60/60 serialized at ordinary load (16 falling to 4). 24-02's 2/10 failure appeared only under a synthetic load average of 200 to 400; that case was not repeated here and the claim stays "passes at ordinary and moderately loaded host load". No run needed a retry, a sleep or a longer timeout.

## Task 3: TESTING.md and the todo (commit 383e6577)

- Recount before writing: 282 Go test files, 156 vitest, total 450, as expected.
- Section 2: Phase 24 note above the 2026-11-28 note (no files added, renamed or removed; every edited file; the two new tests from the plan plus `TestSurface_StaleSourceJudgementDoesNotRestart`; the product-race sentence from 24-01; the two desktop state-loop races).
- Section 4: ten CIFL-01 rows, one per edited test file (daemon: handoff_desktop, desktop_share_api, desktop_clean_stop; desktop: watchdog, fakes, loopback_shaped, surface, surface_export; relay: server, server_inject).
- Todo moved with `git mv` to completed with a `## Resolution`: fix commit hashes, the product race, extra-flake verdicts (two fixed, two not reproduced), local evidence, and three lines for the three `build.yml` runs by the orchestrator, the one-week watch through Phases 25 and 26, and the docs-only PR link.
- `bash tests/check-traceability-paths.sh` (368 paths) and `bash tests/check-brand.sh` both OK; `grep -c CIFL-01 TESTING.md` is 11 (needs 7), `^| CIFL-01 | internal/` rows are 10 (needs 6).

## Docs-only PR goal (ROADMAP)

"A docs-only PR no longer needs reruns" is a consequence of the flake fixes, not a separate change: a docs-only PR runs the same `build.yml` suite, and no CI path filter was added (out of scope). Its evidence is the orchestrator's three first-attempt green `build.yml` runs on the final commit, then the one-week no-rerun watch read at milestone close.

## Deviations from Plan

**1. [Rule 3 - blocking, environment] `frontend/node_modules` missing in the worktree.** Task 1's precondition names it. node_modules is gitignored, so a fresh worktree has none. I ran `pnpm install --frozen-lockfile --offline` in `frontend/`: it installs exactly the lockfile's pinned versions from the local pnpm store, adds no package and fetches nothing, so the package-legitimacy exclusion (a failed or unknown package) did not apply. Untracked and never staged.

**2. [Rule 3 - blocking, environment] `frontend/dist` missing.** See Task 1; created the same way `build.yml` does.

No Rule 1, 2 or 4 deviations. No product or test code was edited in this plan.

## Known Stubs

None.

## Threat Flags

None.

## Self-Check: PASSED

- TESTING.md and `.planning/todos/completed/2026-11-28-fix-ci-flaky-tests.md` exist; the pending copy is gone (the deletion in 383e6577 is the intended move).
- Commit 383e6577 is in the branch history.
- No STATE.md, ROADMAP.md or `.github/workflows/build.yml` change; no push; no CI run.
