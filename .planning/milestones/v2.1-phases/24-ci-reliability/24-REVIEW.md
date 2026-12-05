---
phase: 24-ci-reliability
reviewed: 2026-12-04T00:00:00Z
depth: standard
files_reviewed: 14
files_reviewed_list:
  - internal/daemon/api.go
  - internal/daemon/desktop_clean_stop_test.go
  - internal/daemon/desktop_share_api_test.go
  - internal/daemon/handoff.go
  - internal/daemon/handoff_desktop_test.go
  - internal/desktop/fakes_test.go
  - internal/desktop/loopback_shaped_test.go
  - internal/desktop/manager.go
  - internal/desktop/surface_export_test.go
  - internal/desktop/surface_test.go
  - internal/desktop/watchdog.go
  - internal/desktop/watchdog_test.go
  - internal/relay/server_inject_test.go
  - internal/relay/server_test.go
findings:
  critical: 0
  warning: 2
  info: 4
  total: 6
  necessity: 0
status: issues_found
---

# Phase 24: Code Review Report

**Reviewed:** 2026-12-04
**Depth:** standard
**Files Reviewed:** 14
**Status:** issues_found

## Summary

I reviewed the phase diff (`6f0aa34e..HEAD -- internal`): three small product race fixes and the CI flaky-test fixes. I also read the code they call: `serveOn`, `startDesktopPoller`/`desktopTick`, `installShareServer`, `WebServer.StartOn`, `dropShares`, `startSource`, `stopSourceLocked`, `noteStartSuccess`/`noteStartFailure`, `fakeSource.Start`/`emit`, `joinSurf`, and the `httptest` close semantics. `go vet` is clean on the three packages, and the new and changed focused tests pass under `-race`.

**Lock ordering / deadlock (handoff.go commit):** I found no deadlock. Between `startMu.Lock` and `Unlock`, `commit` calls `serveOn` (which only starts goroutines: `http.Serve` x2 and the poller via `sync.Once`), the `handoffStep` trace hook, `WebServer.StartOn` (no blocking work, takes only `ws.mu`), `dropShares` (`a.mu`) and `installShareServer` (`a.mu`). All of these follow the documented order: startMu, then a.mu. The poller gets the write gate with `TryRLock` before it asks for `startMu`, so no writer can be waiting on the gate behind it. The span has no early return, so the lock is always released. The poller re-checks `desktopUpToDate` under `startMu`, so a tick that queued behind the takeover finds the installed server and does not build a second one.

**restartSourceIf (manager.go / watchdog.go):** The `still` closure runs under `m.mu`, the same lock that `startSource` and `stopSourceLocked` use when they publish or clear `fanDone`. The identity check is therefore sound for the target race: a join that publishes a fresh source between the judgement and the restart. One identity gap remains (IN-01).

**watchdogStep reorder:** The new read order is correct for what it claims. But `startSource` stamps `lastFrameAt` with the time captured *before* the native Start. A slow start (documented as up to about 35 s) therefore still publishes a source that looks stalled, whatever order the reads are in (WR-01).

**Fixed sleeps / raised timeouts:** I found none that hides a race. The added waits are all event waits: `isStarted`, the viewer-list `eventually`, `stopped`, `handlers.Wait`. `controlWindow` is a measurement window, not a gate. The 10 s cleanup bound in the shutdown test is a ceiling for the failure path only.

## Narrative Findings (AI reviewer)

## Warnings

### WR-01: Stall clock is stamped with the pre-Start time, so a slow start still looks stalled

**File:** `internal/desktop/manager.go:1003`, `internal/desktop/manager.go:1050`, `internal/desktop/runtime_state.go:262`, `internal/desktop/watchdog.go:69-79`
**Issue:** The reorder in `watchdogStep` fixes the case where a start finishes between the two reads. The new comment says this prevents "a source that has just started look[ing] stalled", but it does not fully. `startSource` takes `now := m.d.Now().Round(0)` before `src.Start(sctx, cfg)` (line 1003, then 1008). The comment on `startSource` itself says Start "can block for about 35 s (a pending macOS dialog)". The same pre-Start `now` is then passed to `noteStartSuccess(src, now)` (line 1050), which sets `m.lastFrameAt = now` (runtime_state.go:262).

If Start takes longer than `stallAfter` (5 s), the source is published with `lastFrameAt` already older than 5 s. On the next watchdog step before the first frame, `now.Sub(last) >= stallAfter` holds in `wdIdle`:
- With Accessibility on, the watchdog nudges.
- Without Accessibility, `restartForStall` runs immediately and restarts the healthy source that just started. That restart can raise the slow dialog again.

This is the same false-stall class the phase set out to remove. It is pre-existing, but the new comment now claims it is handled.
**Fix:** Stamp the stall clock at publish time, and keep the pre-Start `now` for the encoder outcome and failure classification:
```go
// startSource, after the mu.Lock and the closed/viewers checks:
published := m.d.Now().Round(0)
...
m.noteStartSuccess(src, now, published)

// noteStartSuccess:
m.smu.Lock()
m.lastFrameAt = published // the stall clock starts when the source is live, not when Start was asked
m.permDenied, m.noDisplay = false, false
m.smu.Unlock()
```
Add a watchdog test with a fake `Deps.Now` that moves forward more than 5 s inside a blocking `fakeSource.Start` (the `block`/`entered` hooks already exist). Assert there is no second source.

### WR-02: Relay test cleanups join handlers with no bound, so a leaked handler hangs the whole package

**File:** `internal/relay/server_test.go:53`, `internal/relay/server_inject_test.go:61`
**Issue:** `handlers.Wait()` has no deadline. The happens-before chain is sound: `httptest.Server.Close` waits on its per-connection group until each connection is hijacked or closed, and every `Add(1)` runs before the hijack. However, if a regression ever stops a websocket handler from returning after `manager.Shutdown()` and the client `CloseNow`, every test using `setupTestServer` / `setupInjectTestServer` blocks in cleanup. It stays blocked until `go test`'s 10-minute package timeout, and the failure is a goroutine dump rather than a message naming the test. The helpers exist to make cleanup leaks visible, but this form turns a leak into a hang. The equivalent join added in `desktop_clean_stop_test.go` is bounded (10 s with `t.Errorf`), so the two patterns are also inconsistent.
**Fix:**
```go
done := make(chan struct{})
go func() { handlers.Wait(); close(done) }()
select {
case <-done:
case <-time.After(10 * time.Second):
	t.Errorf("a websocket handler did not return within 10 s of the server cleanup")
}
```
(Apply the same change to `internal/relay/pathclick_test.go:116`, which already uses this pattern but is outside this phase's diff.)

## Info

### IN-01: The `fanDone` identity is nil whenever no source exists, so a stale "gone" judgement can bypass a fresh start-failure backoff

**File:** `internal/desktop/watchdog.go:321`, `internal/desktop/watchdog.go:337-339`
**Issue:** `judged := m.fanDone` is commented as "identifies the source judged here". But `stopSourceLocked` and the initial state both leave `fanDone == nil`, so every "no source" state has the same identity. Here is how a stale judgement gets through:
1. `ensureSource` judges `gone` with `fanDone == nil` and evaluates `ready` (`nextStartAt` passed).
2. A join's own start then fails. `noteStartFailure` sets `nextStartAt = now.Add(retryStartEvery)` (runtime_state.go:252) and leaves `fanDone` nil.
3. `restartSourceIf` sees `nil == nil` and starts again at once, skipping the backoff the failure just set.

The source really is still gone, so the restart itself is not wrong. Only the rationing is skipped (one extra native start, possibly another permission prompt).
**Fix:** Re-check readiness inside `still` (it runs under `m.mu`, and `smu` nests under it):
```go
_ = m.restartSourceIf(func() bool {
	m.smu.Lock()
	ok := !m.paused && !m.asleep && !now.Before(m.nextStartAt)
	m.smu.Unlock()
	return ok && m.fanDone == judged
})
```
Alternatively, replace the channel identity with a start generation counter that increments on every start attempt.

### IN-02: Shaped quality tests no longer catch a regression in single-viewer picture rate

**File:** `internal/desktop/loopback_shaped_test.go:399-402`, `internal/desktop/loopback_shaped_test.go:414-431`
**Issue:** The absolute floors (15 and 20 units/s, 4 and 6.4 Mbps) were replaced with checks relative to an A-alone control. The control floor is `ctlUnits >= 4` against a synthetic source of about 30 fps. A product regression that drops every viewer's rate to, say, 6 fps (A alone included) now passes all three tests, because B is judged only against what A had without B. This was accepted on purpose (OQ2), and the tests still guard what they are named for. Recording it so the coverage gap is a known gap, not an accidental one.
**Fix:** If no other test asserts an absolute single-viewer rate on an unstarved path, add a non-race, low-load test that does, or log a warning when the control is far below the source rate.

### IN-03: The StillScreen docstring still states the old absolute invariant

**File:** `internal/desktop/loopback_shaped_test.go:584-593`
**Issue:** The first paragraph still says the estimate must stay "at least 80 percent of the ceiling". The assertion is now 80 percent of the pre-pause motion median. The added paragraph explains the change, but the lead sentence is now wrong. The pre-pause median is also taken during GCC ramp-up, which makes this a weaker bound than "the ceiling".
**Fix:** Reword the lead sentence to "at least 80 percent of its own estimate during the motion before the pause".

### IN-04: Shutdown test cleanup restores the seam while the stop goroutine may still read it (failure path only)

**File:** `internal/daemon/desktop_clean_stop_test.go:59-68`, `internal/daemon/api.go:471`
**Issue:** On the 10 s timeout branch, cleanup writes `shutdownDesktopStopped = prevStopped` while the `stopDesktop` goroutine may still be about to read the global. Under `-race` this reports a data race on top of the real failure, and the TempDir `RemoveAll` race the join was added to prevent comes back. The happy path is correct.
**Fix:** Capture the hook inside `handleShutdown` before starting the goroutine (`done := shutdownDesktopStopped; go func() { ...; done() }()`), so restoring the global cannot race with the call.

---

_Reviewed: 2026-12-04_
_Reviewer: Claude (gsd-code-reviewer)_
_Depth: standard_
