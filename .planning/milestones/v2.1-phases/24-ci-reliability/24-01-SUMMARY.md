---
phase: 24-ci-reliability
plan: 01
subsystem: testing
tags: [go, daemon, handoff, race, flaky-tests, startMu]
requires: []
provides:
  - "takeover.commit holds startMu from before serveOn until the share server install (product race closed)"
  - "TestHandoffDesktop_OneShareServerAfterCommit deterministic regression test"
  - "event wait in TestDesktopShareAPI_DisconnectViewer"
  - "shutdownDesktopStopped test seam; TestShutdown_CaptureActiveClearedBeforeExit joins stopDesktop"
affects: [24-04]
actuals:
  tokens: 4500
  tasks: 3
  commits: 3
plan_head_before: 6f0aa34ec23371b87e51ef9134bee128ffda84f3
plan_head_after: 9fa84ce007663aaac1d7ae40ca389d6417655c98
tech-stack:
  added: []
  patterns:
    - "handoffStep trace point observed through handoffScene.setFault to check a lock deterministically"
    - "package-var test seam (shutdownDesktopStopped) like shutdownExit"
key-files:
  created: []
  modified:
    - internal/daemon/handoff.go
    - internal/daemon/handoff_desktop_test.go
    - internal/daemon/desktop_share_api_test.go
    - internal/daemon/api.go
    - internal/daemon/desktop_clean_stop_test.go
key-decisions:
  - "Hold startMu from before serveOn (not only around StartOn/installShareServer) so the poller cannot install a server that commit then overwrites"
  - "TestShare_ExitCleanupDropsRecord: no change; not reproduced and the code shows no second listener"
requirements-completed: [CIFL-01]
status: complete
duration: 15min
completed: 2026-12-04
---

# Phase 24 Plan 01: Daemon package CI flakes Summary

Closed the takeover share-server product race under `startMu`, and fixed the DisconnectViewer and Shutdown flakes with event waits and a join seam. Nothing was papered over: no fixed sleep and no raised timeout was added.

## Named product race

**takeover commit installs the share server without startMu; the desktop poller started by serveOn could install a second one.**

`serveOn` starts the desktop poller and its first tick is immediate. A tick that read `webServer` as nil reached `bringUpDesktopLocked`, built a second share server and installed it after commit's own install, so the desktop link changed (random failure of `TestHandoffDesktop_SessionsAndLinkSurvive`). Production hides it only because the fixed share port makes the second `Start` fail.

Fix (`internal/daemon/handoff.go`, commit b106fb1a): `a.startMu.Lock()` right before `serveOn`, `a.startMu.Unlock()` right after the `if t.ws != nil` install block (explicit pair, not defer, since commit runs long afterwards). Plus the trace point `new:after-serve-before-install` (error discarded, not a fault step, not in the `TestHandoffFault_EveryStep` list).

### Deadlock check (Assumption A6), all points confirmed in code
- Lock order is startMu then a.mu (api.go line 34). `installShareServer` and `dropShares` take only `a.mu` inside, which matches.
- `serveOn` and `serveRelay` only assign fields and start goroutines; neither takes startMu.
- `desktopTick` takes the write gate through `enterWrite`, a non-blocking `TryRLock`, before startMu; the takeover side never holds writeGate's write lock (only the old daemon's `drainWrites` does).
- `startDesktopPoller` just starts a goroutine. API handlers started by serveOn that need startMu just wait for the Unlock.
- Evidence: every `Handoff` test passes (no "test timed out").

## Task results

### Task 1 (b106fb1a) red/green
Before the fix, the new test failed on the startMu assertion:

```
--- FAIL: TestHandoffDesktop_OneShareServerAfterCommit (0.28s)
    handoff_desktop_test.go:427: startMu was free between serveOn and the share server install; the desktop poller could install a second share server
```

After the fix:

| Run | Result | uptime (load avg 1/5/15 before -> after) |
|---|---|---|
| OneShareServerAfterCommit, -race -cpu=1 -count=60 | ok 18.2s | 20.61 12.37 11.00 -> 16.78 12.13 10.95 |
| SessionsAndLinkSurvive, -race -cpu=1 -count=60 | ok 55.2s | 16.72 12.19 10.98 -> 12.06 11.54 10.81 |
| SessionsAndLinkSurvive, -race -count=300 (default GOMAXPROCS) | ok 235.3s | 11.42 11.42 10.77 -> 8.24 8.65 9.65 |
| `-run Handoff` -race -count=1 | ok 27.8s | 8.22 8.64 9.64 -> 6.19 8.11 9.42 |

### Task 2 (7cd3ccb9)
Test-only. `cutViewer` starts `closeSocket` in a goroutine and the viewer stays in the Manager's set until the serve handler's leave runs, so a second Disconnect right after the client saw 4432 could get a 204. The test now waits (`eventually`, 5 s) for "the revoked guest to leave the viewer list" before the `no_viewer` assertion. The 4432, 4430 and 1001 assertions are unchanged (awk-scoped count = 3).

| Run | Result | uptime |
|---|---|---|
| DisconnectViewer, -race -cpu=1 -count=60 | ok 31.3s | 5.41 7.81 9.28 -> 3.86 7.21 9.01 |
| `-run '^TestDesktopShareAPI_'` -race -count=1 | ok 5.9s | n/a |

The stressed 150-run check is in 24-04, as planned.

### Task 3 (9fa84ce0)
Part A: `shutdownDesktopStopped` (no-op func var beside `shutdownExit`) is called when `/shutdown`'s `stopDesktop` returns. `TestShutdown_CaptureActiveClearedBeforeExit` replaces and restores it, and its cleanup closes the viewer then waits (10 s select, loud `t.Errorf` on timeout) for stopDesktop before TempDir RemoveAll (cleanup is registered after the TempDir, so LIFO runs it first). `shutdownDesktopGrace` (500 ms) and the 50 ms pause are untouched.

| Run | Result | uptime |
|---|---|---|
| ShutdownCaptureActive..., -race -cpu=1 -count=60 | ok 55.4s | 3.54 6.92 8.86 -> 2.06 5.93 8.37 |
| Whole package, -race -short -count=1 | ok 108.3s (exit 0) | 2.48 5.56 8.12 -> 4.09 5.22 7.68 |

## Extra CI-only flakes

- **TestShutdown_CaptureActiveClearedBeforeExit** (CI runs 46188032825, 46204332153, 46118231456, 46075572077, "directory not empty"): fixed at the root above.
- **TestShare_ExitCleanupDropsRecord** (CI run 46191860667, "share server still accepting on 127.0.0.1:50435"): **not reproduced, no change made.**
  - `-race -count=200` (default GOMAXPROCS): ok 5.8s, uptime load 2.21 5.72 8.24 -> 2.49 5.67 8.19.
  - `-race -cpu=1 -count=100`: ok 3.3s, same uptime window.
  - Also green in the whole-package run.
  - Code reading: `shareTestDaemon` has the desktop off, so no poller can build a second share server; the only server comes from `startShareServer` under `startMu` on port 0. There is no second listener in this test. The remaining explanation is ephemeral port reuse: after `Stop` frees the port 0 listener, another process in the same CI job (parallel package test binaries) or an outgoing connection can take that number before `assertNotListening` dials it. That cannot be told apart from a leak by this dial, and cannot be reproduced locally. `assertNotListening` is left as is.

## Deviations from Plan

None. Plan executed as written (the ledger/commit protocol note: SUMMARY commit follows the three task commits).

## Known Stubs

None.

## Threat Flags

None. T-24-01 mitigated (lock held plus regression test), T-24-02 close-code assertions intact, T-24-03 lock-order analysis recorded above, T-24-04 and T-24-05 accepted (inert seams).

## Test names for TESTING.md (24-04 owns the edit)

New test function (existing file `internal/daemon/handoff_desktop_test.go`, no new files): `TestHandoffDesktop_OneShareServerAfterCommit`.

## Self-Check: PASSED

Files modified exist and commits b106fb1a, 7cd3ccb9, 9fa84ce0 are in the branch history. No daemon test process ran concurrently with another.
