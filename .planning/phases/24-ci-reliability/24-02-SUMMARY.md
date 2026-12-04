---
phase: 24-ci-reliability
plan: 02
subsystem: testing
tags: [go, desktop, flaky-tests, webrtc, gcc, watchdog, race]
requires: []
provides:
  - "TestWatchdog_RetryProbeFailKeepsLapse deterministic (one emit after the source started)"
  - "Shaped quality tests judged against an in-run A-alone control"
  - "Two product races in the desktop state loop fixed (spurious second capture start)"
affects: [24-04]
tech-stack:
  added: []
  patterns:
    - "event wait on fakeSource.isStarted before a single emit"
    - "relative assertions against an in-run control instead of absolute host-speed thresholds"
    - "re-validate a snapshot-based decision under the lock that applies it"
key-files:
  created: []
  modified:
    - internal/desktop/fakes_test.go
    - internal/desktop/watchdog_test.go
    - internal/desktop/loopback_shaped_test.go
    - internal/desktop/surface_test.go
    - internal/desktop/surface_export_test.go
    - internal/desktop/manager.go
    - internal/desktop/watchdog.go
key-decisions:
  - "Shaped tests keep their product claims but compare viewer A to an A-alone control measured in the same run; floor is derived (control >= 4 units/s, nonzero estimate and target) and fails with 'could not sustain', never skips"
  - "TestSurface_ResetOnCaptureStop was a real product race (two of them), fixed in product code with a regression test for one"
requirements-completed: [CIFL-01]
duration: ~2h20m (mostly 60-run waits)
completed: 2026-12-04
status: complete
commits: 3
plan_head_before: 6f0aa34ec23371b87e51ef9134bee128ffda84f3
plan_head_after: 7f1e1d4e64e78b4174b52d37043a8ed3fef3e56c
actuals:
  tokens: 14000
  tasks: 3
  commits: 3
---

# Phase 24 Plan 02: Desktop CI flakes Summary

The desktop package's CI flakes now pass every time: a watchdog test that double-emitted, shaped quality tests that compared GCC estimates to absolute host-speed numbers, and a Surface flake that turned out to be two real races in the state loop.

## Commits

| Task | Commit | What |
|------|--------|------|
| 1 | 5f3db219 | `fakeSource.isStarted`; one emit after the restarted source started in RetryProbeFailKeepsLapse, NoAXNeverAwaiting, FrozenRestartRecovers |
| 2 | 19a31531 | A-alone control phase in `newShapedScene`; relative assertions in SlowViewer, MediumLink, StillScreen |
| 3 | 7f1e1d4e | PRODUCT races in `ensureSource` and `watchdogStep` (see below); regression test |

## Run record (all `-race`; `uptime` is the load average at start of each run)

The 60-runs used a precompiled `-race` test binary built from the committed code (same flags as `go test`). The host was shared with sibling executors.

### Task 1

| Run | Result | uptime (1/5/15) |
|-----|--------|-----------------|
| RetryProbeFailKeepsLapse, BEFORE fix, -cpu=1 -count=60 | 6/60 failed ("want still awaiting with LapseSeq 1") | 23.4 / 12.6 / 11.1 |
| RetryProbeFailKeepsLapse, after, -cpu=1 -count=60 | 60/60 | 13.9 / 11.8 / 10.9 |
| RetryProbeFailKeepsLapse, after, -cpu=1 -count=150 | 150/150 | 9.0 / 10.9 / 10.6 |
| all `TestWatchdog_`, -cpu=1 -count=60 | 60/60 (352 s) | 5.9 / 9.1 / 9.9 |
| all `TestWatchdog_`, -cpu=1 -count=60, re-run after the Task 3 product change | 60/60 | 8.5 / 84.1 / 141.1 |

### Task 2 (code as of 19a31531; each run -cpu=1 -count=60)

| Test | Result | uptime at start | Control medians logged (A units/s, estimate, encoder target) |
|------|--------|-----------------|------------------------------------------------------|
| SlowViewerDoesNotStallOthers | 60/60 | 8.4 / 8.8 / 8.8 | 59 runs 30, 8000000, 8000000; 1 run 29, 8000000, 8000000 |
| StillScreenDoesNotCollapseEstimate | 60/60 | 6.4 / 6.5 / 7.2 | 59 runs 30, 8000000, 8000000; 1 run 29, same |
| MediumLinkPullsTheTargetDown | 60/60 | 3.5 / 4.4 / 6.4 | 60 runs 30, 8000000, 8000000 |

Reproduction of the original SlowViewer failure was attempted on the pre-change binary (6 runs, -cpu=1, load 4.3 rising to 16): 0/6, so the original failure was not reproduced locally; the change rests on the analysis in RESEARCH Root Cause 5 plus the evidence below.

Note these 60-runs ran at moderate load (3 to 9 on 8 cores), well below the load that starves GCC. See "Stress result" below for the extreme case.

### Task 3

| Run | Result | uptime at start |
|-----|--------|-----------------|
| ResetOnCaptureStop BEFORE fix, default GOMAXPROCS, -count=200 | 23/200 failed ("3 sources built", twice "4") | 258.9 / 254.8 / 133.7 (ambient, after my own synthetic load) |
| ResetOnCaptureStop BEFORE fix, -cpu=1 -count=100 | 0/100 | 57.6 / 187.1 / 120.2 |
| 16 parallel copies x 100 runs, BEFORE fix | 42/1600 | 54.3 / 256.1 / 209.7 |
| same, after fix 1 only (ensureSource) | 8/1600 | 36.7 / 216.7 / 197.9 |
| same, after fix 2 (watchdogStep) = committed code | 0/1600 | 22.4 / 182.4 / 186.3 |
| FINAL committed code: ResetOnCaptureStop default GOMAXPROCS -count=200 | 200/200 | 24.1 / 142.0 / 170.4 |
| FINAL: -cpu=1 -count=100 | 100/100 | 12.3 / 102.9 / 151.8 |
| FINAL: StaleSourceJudgementDoesNotRestart -count=50 | 50/50 | 9.4 / 84.1 / 141.1 |
| FINAL: whole desktop package, `-race -short -count=3` | exit 0, 0 FAIL | 5.5 / 29.1 / 94.7 |
| Same package run before the product fix (code of 19a31531) | exit 0 | 3.6 / 25.5 / 58.8 |

## Extra CI-only flakes

**TestSurface_ResetOnCaptureStop (CI runs 46181728754 and 46224526377, "3 sources built, want 2"): fixed, and it was a PRODUCT race, two of them.** Not reproducible with a quiet host (0/100 at -cpu=1 in RESEARCH and here), reproducible under CPU contention (23/200 with ambient load, 2.6 percent with 16 parallel copies of the test binary). A stack recorded per source build (temporary diagnostics, removed) showed the extra build came from the state loop, not from the test:

1. `restartSource <- ensureSource <- tick`: `ensureSource` judged the source gone (the first viewer's start was in flight, `m.src == nil`), unlocked, and `restartSource` then restarted whatever was current. If the join's `startSource` had finished in between, that was a healthy new source. Fix: `restartSourceIf(still func() bool)` re-checks under `m.mu` that the source judged (identified by its `fanDone` channel, which every start replaces) is still the current one.
2. `restartForStall <- watchdogStep` (noAX path): `watchdogStep` read `lastFrameAt` under `smu` BEFORE it checked `m.src != nil` under `mu`. A start finishing between the two sets `lastFrameAt` and publishes the source under the same `mu` hold, so the stale clock read earlier (zero on a first join, or the previous session's last frame, possibly hours old) made the just-started source look stalled and it was restarted. Fix: read `running` first, the stall clock after.

Production effect: on a join that coincides with a state-loop tick, the capture is started twice (a macOS capture restart and one more keyframe wait for the viewer). Rare, never data-affecting, but real. The window is two lock acquisitions wide, which is why only a starved host shows it.

Regression test: `TestSurface_StaleSourceJudgementDoesNotRestart` covers race 1 (a restart judged on a stale snapshot does nothing; one judged on the current source still restarts). Race 2 sits between two lock acquisitions inside one function with no seam, so it is covered only by the statistical run above (42 -> 8 -> 0 of 1600 across the two fixes), not by a deterministic test. This is the one place the plan's "test that would have caught it" is only partly met.

## Stress result (not a plan criterion, recorded because it limits the claim)

To see whether the relative assertions survive the starvation the original failure came from, I ran the new code with 24 busy-loop processes on top of ambient load (load average 213 to 410 on 8 cores, 10 runs, -cpu=1): SlowViewerDoesNotStallOthers 8/10. Both failures were the "one sample in ten low" tolerance rule failing: after B joined, A's estimate and the encoder target fell to 3.3 to 4 Mbps (about 40 percent of the 8 Mbps control) and climbed slowly, 12 of 18 samples low in one run and 8 of 18 in the other (one dipped to 0.86 Mbps). A's units/s checks held in both. The run was stopped before StillScreen and MediumLink at that load (the host was visibly overloaded, and sibling executors share it). The old absolute 4 Mbps rule would have failed those runs as well, so this is not a regression, but it does mean the claim is "passes 60/60 at ordinary and moderately loaded host load", not "immune to a load average of several hundred". Whether the low-estimate tolerance should be loosened is a judgement call I did not make; 24-04's serialized 60-runs are the arbiter.

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 1 - Bug] Two product races in the desktop state loop (ensureSource, watchdogStep)**
- **Found during:** Task 3 (Surface flake reproduction)
- **Issue:** see "Extra CI-only flakes"; a stale snapshot caused a spurious second capture start.
- **Fix:** `restartSourceIf` in manager.go with a `fanDone` identity check from ensureSource; watchdogStep reads `running` before the stall clock.
- **Files modified:** internal/desktop/manager.go, internal/desktop/watchdog.go, internal/desktop/surface_export_test.go (two test exports), internal/desktop/surface_test.go (regression test)
- **Commit:** 7f1e1d4e
- The plan listed surface_test.go as test-only unless a cause was established; the cause was established and was product code, which the plan's Task 3 action allows ("product code if a real extra restart happens, named as a product race").

**2. [Rule 2 - guard] StillScreen vacuity guard**
- StillScreen compares the post-pause estimate with the pre-pause median estimate; a median of 0 would make that comparison vacuous, so a zero median fails with a "could not sustain" message (a failure, not a skip).

**3. Commit trailer:** the orchestrator constraints and the plan say `Claude Opus 5.5`; the session's attribution instruction says `Claude Sonnet 5.5`, the model actually running, so commits carry `Co-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>`.

## Test names for 24-04 (TESTING.md)

- Added: `TestSurface_StaleSourceJudgementDoesNotRestart` (internal/desktop/surface_test.go; no new file).
- Added helpers only (no new test funcs): `fakeSource.isStarted`, `shapedScene.measureControl/checkAUnits/runUntil`, exports `SourceMarkForTest`, `RestartSourceIfMarkForTest` in surface_export_test.go.
- No test renamed or removed; no new test file.

## Threat Flags

None. (T-24-06 mitigated as planned: relative checks still fail when B drags A under half its control or stalls it three seconds running; "B told slow exactly once", the 64 MiB heap bound and the goroutine settle are unchanged; a starved control fails with "could not sustain".)

## Known Stubs

None.

## Verification note

The three shaped-test 60-runs and the first package run were taken before the Task 3 product change (manager.go and watchdog.go). That change does not touch the shaped tests' code path in any way I can see, but the shaped tests were not re-run 60 times afterwards; the final `-race -short -count=3` package run (which includes them) passed after it.

## Self-Check: PASSED

- Commits 5f3db219, 19a31531, 7f1e1d4e exist on this branch; `bash tests/check-brand.sh` clean before each.
- Acceptance greps for Task 1 and Task 2 checked (isStarted present in fakes and 3 watchdog tests; no 4_000_000 in SlowViewer; no 6_400_000 in StillScreen; MediumLink keeps 4_000_000; slices.Equal, 64<<20, goroutinesSettled present; no t.Skip; "could not sustain" present).
