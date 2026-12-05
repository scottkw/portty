# Phase 24: CI Reliability - Research

**Researched:** 2026-12-04
**Domain:** Go test flakiness (race detector, goroutine joins, real-time WebRTC loopback tests), GitHub Actions CI
**Confidence:** HIGH for 4 of the 5 named items (reproduced, mechanism logged, fix validated in a scratch copy); MEDIUM for TestQualityShaped_SlowViewerDoesNotStallOthers (reproduced, mechanism is CPU starvation, fix shape is a design choice); MEDIUM-LOW for the five extra CI-only flakes (not reproduced locally, hypotheses only)

<user_constraints>
## User Constraints (from CONTEXT.md)

### Locked Decisions

#### Method
- Reproduce each test before changing it, with `GOTOOLCHAIN=go1.26.11 go test -race -cpu=1 -count=60 -run '^<Name>$' ./<pkg>/`. Also try the package's full test list under `-race`, because several of these flake only when other tests run alongside them.
- Fix the race at its root: wait for goroutines and handlers, use eventually-style waits on a condition (the package's existing `eventually`/`testutil.WaitFor` helpers), and own the shared state per test.
- Don't add fixed sleeps or raise timeouts to hide a race.
- A real product race found along the way is fixed minimally. It is named in the plan SUMMARY and the commit message, with a test that would have caught it.

#### Done criteria
- Each named test passes 60/60 locally under the command above.
- The relay server tests pass 60/60 after the setupTestServer fix.
- The full Go suite under `-race` and the frontend vitest suite pass in one clean local run.
- `build.yml` passes three times in a row on the phase's final commit, with no rerun. Push the branch, then run `gh workflow run` or re-run the same commit's Build twice more.
- The todo `fix-ci-flaky-tests` moves to completed. The one-week no-rerun watch continues through Phases 25-26 and is read at milestone close.

#### Decided autonomously
- [Scope] Q: "Run the 3x CI check on the milestone branch or on main?" -> Selected: "On the milestone branch gsd/v2.1-host-shortcuts" - the branch merges at milestone end, and CI runs the same workflow either way
- [Method] Q: "One plan per test or one plan for all?" -> Selected: "The planner decides; parallel plans per package are fine (daemon, desktop, relay touch disjoint test files)" - plan structure is cheap to change
- [Method] Q: "Use go1.26.11 locally?" -> Selected: "Yes, GOTOOLCHAIN=go1.26.11" - the go.mod pin and toolchain_guard require it, and go1.27 fails the guard

### Claude's Discretion
How to restructure each test's synchronization, provided it waits on a real condition and keeps what the test is checking.

### Deferred Ideas (OUT OF SCOPE)
None. The discussion stayed within the phase's scope.
</user_constraints>

<phase_requirements>
## Phase Requirements

| ID | Description | Research Support |
|----|-------------|------------------|
| CIFL-01 | A CI run on an unchanged commit passes without a flaky-test rerun. Covers the five tests seen in v2.0: TestHandoffDesktop_SessionsAndLinkSurvive, TestQualityShaped_SlowViewerDoesNotStallOthers, TestWatchdog_RetryProbeFailKeepsLapse, TestDesktopShareAPI_DisconnectViewer, and the setupTestServer cleanup gap. Each passes 60 runs in a row locally (`-race -cpu=1 -count=60`). | Sections "Root Causes" 1-5 give the exact race, reproduction rate and fix for each; "Additional CI-only flakes" lists the other tests that failed in CI since 2026-11-26 and fall under CONTEXT's "any other test that fails" clause. |
</phase_requirements>

## Summary

All five named items are test-synchronization bugs. One of them (Handoff) also exposes a real, minimal product race that is harmless in production only because of a port-bind accident. Four were reproduced locally with the mechanism captured in logs; for each, the fix was applied in a scratch copy of the repo and re-run (results in the table). Root causes, one line each:

1. **TestWatchdog_RetryProbeFailKeepsLapse** - the test's `eventually` loop calls `emit(true)` on every poll, so two frames are pushed into the fake source; the check `FramesSeenForTest() > before` goes true after the first one is counted. The test then flips AX off and advances the fake clock, and the state loop's `noteAwaitSeq(m.frameCount())` snapshots the counter while frame #2 is still queued in the fan-out goroutine. Frame #2 lands one tick later, `frames > awaitSeq` with `!inRetry`, and `stallRecovered` ends the lapse. Reproduced 10/150 and 2/60 at `-cpu=1`. Test-only; the product behaviour (a frame after the retry ends the lapse) is by design.
2. **TestDesktopShareAPI_DisconnectViewer** - the last assertion expects `no_viewer` for a guest whose WebSocket the client already saw close (4432). `Manager.cutViewer` only starts `closeSocket` in a goroutine; the viewer stays in the Manager's viewer set until the server-side handler runs `leave`. A second Disconnect in that window finds the viewer, `cutViewer` is a no-op (already cut) and the API answers 204. Reproduced 1/150 under 24 busy loops. Test-only.
3. **TestHandoffDesktop_SessionsAndLinkSurvive** - a real product race. `takeover.commit` calls `a.serveOn(...)`, which starts the desktop poller (first tick immediate), and only afterwards `t.ws.StartOn(shareLn)` + `a.installShareServer(t.ws)`. Neither holds `a.startMu`. A poller tick that read `a.webServer == nil` runs `startShareServer`, builds and installs a second share server after the handoff's install, so `a.webServer` is the poller's server on a different port and the link differs. In production the fixed share port makes the second `Start()` fail with port-in-use, so it surfaces only as a log line; in the test the loopback server binds port 0, so the second server really starts. Reproduced 1/290 at default GOMAXPROCS (0/100 at `-cpu=1`, 0/100 under 24 busy loops at `-cpu=1`); with debug prints widening the window, 59/369. Fix: hold `a.startMu` around `StartOn` + `installShareServer` in `commit` (minimal product change, named in the SUMMARY).
4. **setupTestServer** - `httptest.Server.Close` does not wait for hijacked WebSocket handlers. Instrumented count: 25 of the 26 setupTestServer tests that dial a websocket still have a handler goroutine running when the cleanup returns (5/5 runs for 23 of them) at `-cpu=1`. The fix is the `pcServer` pattern; applied in scratch, 0 leaks and 0 failures over 60 runs of the whole set.
5. **TestQualityShaped_SlowViewerDoesNotStallOthers** - not a race. Real pion/GCC over loopback, wall-clock one-second samples, absolute thresholds (A at least 15 units/s, estimate over 4 Mbps in 9 of 10 samples). On a CPU-starved process (`-cpu=1` with the userspace link shaper, two pion stacks and the race detector on one P) A's estimate collapses and A's units/s drops; measured 6/6 fail at host load 25-100, 1/6 fail at host load about 11, 0/5 at default GOMAXPROCS. The fix must make the assertions relative to what the same machine does without the slow viewer (see Root Cause 5).

**Primary recommendation:** Plan three parallel plans (daemon, desktop, relay) plus a final verification plan. Fix 1, 2, 4 in test code; fix 3 with the one-line `startMu` hold plus a regression test; redesign 5 around an in-test control measurement; treat the five extra CI-only flakes as a second wave of the desktop and daemon plans, reproduced first and fixed the same way or recorded with evidence.

### Reproduction results (this machine, go1.26.11, `-race`)

Host load average while these ran was 11 to 105 (Backblaze, Xcode build service, other agents), see Pitfall 7. Binaries were built once with `go test -race -c` and run directly.

| Item | Command shape | Before fix | After fix (scratch copy) |
|------|---------------|------------|--------------------------|
| Watchdog RetryProbeFail | `-cpu=1 -count=60/150` | 2/60, 10/150 fail (6.7%), always `want still awaiting with LapseSeq 1` | 0/300 |
| DisconnectViewer | `-cpu=1 -count=60`, no stress | 0/60 | not re-run under stress (see Open Question 3) |
| DisconnectViewer | `-cpu=1 -count=150` + 24 busy `while :; do :; done` loops | 1/150: `desktop_share_api_test.go:642: disconnecting a gone viewer = <nil>; want no_viewer` | not re-run under stress |
| Handoff | `-cpu=1 -count=60` | 0/60 | n/a |
| Handoff | `-cpu=1 -count=100` + 24 busy loops | 0/100 | n/a |
| Handoff | default GOMAXPROCS (8) `-count=300` | 1/290: `link after the handoff differs from the link before it` | not re-run without prints (rate too low to show a difference) |
| Handoff | debug build (stderr prints in `startShareServer` and `commit` widen the window) default GOMAXPROCS | 59/369 fail, 62 extra `startShareServer` builds | 0/300 fail, exactly 300 builds (one per iteration: the old daemon's PUT), with `startMu` held in `commit` |
| setupTestServer set (26 tests) | `-cpu=1 -short -count=5`, handler counter in cleanup | 25 of 26 tests leak every run | 0 leaks, 0 failures, `-count=60` |
| SlowViewer | `-cpu=1 -count=60`, host load 12-30 | 6/6 failed before I stopped it | n/a |
| SlowViewer | `-cpu=1 -count=6`, host load about 11 | 1/6: `14 of 28 samples had A's estimate or the encoder target at or under 4 Mbps` | n/a |
| SlowViewer | default GOMAXPROCS `-count=5` | 0/5 | n/a |
| Surface_ResetOnCaptureStop | `-cpu=1 -count=100` | 0/100 | n/a |
| Shutdown_CaptureActiveClearedBeforeExit | `-cpu=1 -count=100` | 0/100 (but see Additional flake B: the product goroutine is provably still running when the test ends, 15/15) | n/a |
| Share_ExitCleanupDropsRecord | `-cpu=1 -count=100` | 0/100 | n/a |
| Relay full package | `-cpu=1 -short -count=1` | passes, 3m31s | n/a |

## Architectural Responsibility Map

This phase changes test code and one daemon handoff ordering; there are no UI, browser or CDN tiers.

| Capability | Primary Tier | Secondary Tier | Rationale |
|------------|-------------|----------------|-----------|
| Test synchronization (waits, joins) | Test code (`*_test.go`) | - | Every named flake is a missing join or an over-eager emit in the test |
| Share server install during handoff | Daemon (`internal/daemon/handoff.go`, `share.go`) | - | Product race: handoff commit and the desktop poller both install `a.webServer` |
| Desktop stall watchdog lapse semantics | Desktop Manager (`internal/desktop/watchdog.go`) | Test fake source | Behaviour is correct; the fake source's emit pattern is the bug |
| CI gate | GitHub Actions `.github/workflows/build.yml` | - | Runs `go test -race -short ./...` and `pnpm test` |

## Standard Stack

### Core
| Library | Version | Purpose | Why Standard |
|---------|---------|---------|--------------|
| Go toolchain | go1.26.11 (`GOTOOLCHAIN=go1.26.11`) | Build and run tests | CONTEXT locked; local default is go1.27.4 which fails the toolchain guard [VERIFIED: `go version` -> `go version go1.27.4 darwin/arm64`; `GOTOOLCHAIN=go1.26.11 go version` -> `go version go1.26.11 darwin/arm64`] |
| `internal/testutil.WaitFor` | in-repo | Condition wait, 10 ms poll | `func WaitFor(t testing.TB, timeout time.Duration, cond func() bool, msg string, args ...any)` [VERIFIED: internal/testutil, read this session] |
| desktop `eventually(t, d, what, cond)` | in-repo | Condition wait, 10 ms poll | `internal/desktop/loopback_test.go:399` [VERIFIED: read this session] |
| daemon `eventually(t, d, what, cond)` and `waitFor(t, what, d, cond)` | in-repo | Same, daemon package | `internal/daemon/desktop_api_test.go:309`, `internal/daemon/attach_viewers_test.go:151` [VERIFIED: grep this session] |
| `sync.WaitGroup` handler counter | stdlib | Join WebSocket handlers | The pattern of 6aaa2670 in `internal/relay/pathclick_test.go` (`pcServer`) [VERIFIED: `git show 6aaa2670`] |

No new packages are needed. No external package is installed by this phase, so there is no Package Legitimacy Audit entry (the `package-legitimacy` gate is not applicable).

### Alternatives Considered
| Instead of | Could Use | Tradeoff |
|------------|-----------|----------|
| `handlers.Wait()` plain | Wait with a bounded timeout and `t.Errorf` | A test that leaves a client websocket open at cleanup would hang the suite until the 30-minute job timeout. In scratch the plain Wait did not hang over 60 runs of all 26 tests; a bounded wait that fails loudly is safer if the planner prefers it (it is a failure path, not a hiding sleep) |
| `startMu` hold in `commit` | Start the poller after the install (`serveOn` without the poller, then `startDesktopPoller()` after `installShareServer`) | Equivalent outcome for this race; the `startMu` hold also protects against the poller's later ticks and matches the "caller holds startMu" contract documented on `startShareServer` |
| Relative assertions for SlowViewer | `testing.Short()` skip | `build.yml` runs `-short`, so a skip would make CI green without testing; the local 60-run criterion has no `-short`, so it would not satisfy success criterion 1 either |

**Installation:** none.

**Version verification:** Go toolchain versions confirmed above. No registry packages.

## Package Legitimacy Audit

Not applicable: no external packages are installed or upgraded in this phase.

**Packages removed due to [SLOP] verdict:** none
**Packages flagged as suspicious [SUS]:** none

## Architecture Patterns

### System Architecture Diagram (handoff takeover, the product race)

```
old daemon ---(fd pass: unix socket, relay listener, share listener)---> takeover process
                                                                              |
                          finalize(): newServer(t.health) -> t.ws, CheckListener(t.shareLn)
                                                                              |
                                                                           commit()
                                          +-----------------------------------+-----------------------------------+
                                          |                                                                       |
                          a.serveOn(ln, relayLn)                                                  t.ws.StartOn(t.shareLn)
                             -> startDesktopPoller()                                                              |
                             -> go runDesktopPoller -> desktopTick() (first tick immediate)             a.installShareServer(t.ws)
                                          |                                                           (a.webServer = t.ws, link P1)
              reads running := a.webServer != nil  (false)                                                        |
                                          |                                                                       |
              warmShareCert -> enterWrite -> a.startMu.Lock()   <------ commit does NOT take startMu ------------+
                                          |
              bringUpDesktopLocked: haveServer := a.webServer != nil  (read under a.mu)
                                          |
              startShareServer: newServer() + ws.Start()  (test: port 0 -> succeeds)  (prod: fixed port -> ErrPortInUse)
                                          |
              installShareServer(ws2)  --->  a.webServer = ws2 (link P2)   <- test asserts link == P1
```

The window is the time `startShareServer` spends building and starting a server; it is hit when `haveServer` was read before `commit` installed `t.ws` but the poller's install runs after it.

### Recommended Project Structure
No structural change. Edits are confined to:
```
internal/daemon/desktop_share_api_test.go   # DisconnectViewer
internal/daemon/handoff.go                  # startMu hold in takeover.commit (product, one hunk)
internal/daemon/handoff_desktop_test.go     # regression test for the double install
internal/daemon/desktop_clean_stop_test.go  # Shutdown test join (+ api.go hook, see Additional flake B)
internal/desktop/watchdog_test.go           # RetryProbeFail
internal/desktop/fakes_test.go              # fakeSource.isStarted helper
internal/desktop/loopback_shaped_test.go    # SlowViewer / StillScreen redesign
internal/relay/server_test.go               # setupTestServer
```

### Pattern 1: Join handlers in cleanup (setupTestServer)
**What:** count in-flight handlers on a WaitGroup, wait for them after the server and hub are shut down.
**When to use:** any `httptest.Server` that serves WebSockets (hijacked connections that `Close` does not wait for).
**Example:**
```go
// Source: internal/relay/pathclick_test.go (commit 6aaa2670), validated in scratch for setupTestServer
api := NewServer(manager, nil)
var handlers sync.WaitGroup
srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	handlers.Add(1)
	defer handlers.Done()
	api.ServeHTTP(w, r)
}))
t.Cleanup(func() {
	srv.Close()
	manager.Shutdown()
	ptyOutputW.Close()
	inputCaptureW.Close()
	handlers.Wait() // last: Shutdown and the pipe closes are what end the handlers
})
```
Cleanup order is LIFO, so `dialWS`'s `t.Cleanup(func() { conn.CloseNow() })` (registered after `setupTestServer`) runs first, then this one. `server_inject_test.go:47-48` builds its own `NewServer` + `httptest.NewServer` and has the same gap; apply the same wrapper there or share one helper.

### Pattern 2: Emit exactly once, after the source started (desktop fake source)
**What:** `sources.factory()` appends the fake source to `r.all` when the Manager calls `NewSource()`, before `Start`, so `r.src.count()` can exceed the previous value while `emit` is still a no-op (`if !s.started || s.stopped { return }`). Waiting on count is not waiting on start.
**Example:**
```go
// fakes_test.go
func (s *fakeSource) isStarted() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.started
}

// watchdog_test.go, TestWatchdog_RetryProbeFailKeepsLapse
before := r.env.mgr.FramesSeenForTest()
eventually(t, 3*time.Second, "the restarted source to start", func() bool { return r.src.last().isStarted() })
r.src.last().emit(true) // exactly one: a second, still queued, would land after the retry ends
eventually(t, 3*time.Second, "the restarted stream's own frame", func() bool { return r.env.mgr.FramesSeenForTest() > before })
r.w.set(func() { r.w.perms.AX = false })
```
Validated: 0/300 at `-cpu=1` (was 6.7%). The same one-emit-after-started helper is worth using in `TestWatchdog_NoAXNeverAwaiting` and `TestWatchdog_FrozenRestartRecovers`, which emit right after `r.src.count() == 2` and so have the (tiny, unreproduced) window where the emit is dropped.

### Pattern 3: Wait on a state fact, not on the peer's close frame (DisconnectViewer)
```go
// desktop_share_api_test.go, before the final assertion
eventually(t, 5*time.Second, "the revoked guest to leave the viewer list", func() bool {
	for _, v := range e.api.shareState().Viewers {
		if v.ID == gid {
			return false
		}
	}
	return true
})
if err := e.client.DisconnectDesktopViewer(gid); !isShareErr(err, "no_viewer") { ... }
```
`shareState()` reads `mgr.ViewerList()` [VERIFIED: internal/daemon/desktop_share_api.go:259-276]. The waits that precede it (the 4432 and 1001 close codes) stay as they are.

### Pattern 4: Hold startMu around the handoff's server install (product, minimal)
```go
// internal/daemon/handoff.go, takeover.commit, replacing the existing `if t.ws != nil { ... }` block
if t.ws != nil {
	a.startMu.Lock() // the poller started by serveOn must not install a second share server meanwhile
	if err := t.ws.StartOn(t.shareLn); err != nil {
		log.Printf("handoff: the share server did not start (%v); shares are off", err)
		t.dropShares()
	} else {
		a.installShareServer(t.ws)
	}
	a.startMu.Unlock()
}
```
Lock order: `startMu` is taken before `a.mu` everywhere (`api.go:34`: "serializes share-on, start through mint (taken before mu, never under it)"); `installShareServer` and `dropShares` take `a.mu` inside, which matches. `desktopTick` takes `enterWrite()` (write gate read lock) and then `startMu`; the takeover is not frozen when `commit` runs, so no cycle was found, but the planner should re-check `enterWrite`/`frozen` semantics when implementing.

### Anti-Patterns to Avoid
- **Waiting on the peer's observation of a close to infer server-side state** (DisconnectViewer): the client sees the close frame before the server's handler has returned.
- **Emitting inside an `eventually` poll when the extra emits have side effects on a counter the test also reads** (RetryProbeFail): the poll's side effects outlive its return.
- **Treating `httptest.Server.Close()` as a join for hijacked handlers** (setupTestServer).
- **Asserting a congestion-control estimate against an absolute number on a shared, CPU-starved process** (SlowViewer).

## Don't Hand-Roll

| Problem | Don't Build | Use Instead | Why |
|---------|-------------|-------------|-----|
| Condition waits | New sleep loops with fixed durations | `testutil.WaitFor` / the package's `eventually` | Same 10 ms poll, same failure message style, already used everywhere |
| Handler joins | Sleeps after `srv.Close()` | `sync.WaitGroup` wrapper (pattern of 6aaa2670) | Deterministic; a sleep is the "fixed sleep" CONTEXT forbids |
| Congestion-control behaviour in tests | A fake GCC | The real pion stack already in `newShapedScene` | The test's point is real closed-loop behaviour |

**Key insight:** every flake here comes from a wait that observed a proxy (a count, a close frame, a returned `Close()`) instead of the fact the next line depends on (source started, viewer left the set, handler returned).

## Runtime State Inventory

Not a rename/refactor/migration phase. Omitted.

## Root Causes

### 1. TestWatchdog_RetryProbeFailKeepsLapse (`internal/desktop/watchdog_test.go:272`) - test-only
**Failure (CI, 2 of the failed runs, and locally):** `watchdog_test.go:291: after a failed probe in the retry: {State:streaming Viewers:1 Locked:false ApproachingLapse:false LapseSeq:1 LapseClaimedSeq:1 Reason:}, want still awaiting with LapseSeq 1` [VERIFIED: CI runs 46224526377 and 46203553147 logs; reproduced locally with the identical text].
**Mechanism (captured with a scratch build that logs every `noteFrame`, `emit`, and the recovery site):**
```
WARN DBG emit ms=98381            <- emit #1
WARN DBG noteFrame n=2 ms=98381
WARN DBG emit ms=98394            <- emit #2, 13 ms later (the eventually poll)
WARN DBG retry-noAX frames=2 now=2 awaitSeq=1   <- state tick: noteAwaitSeq(m.frameCount()) sees 2
WARN DBG noteFrame n=3 ms=98395   <- emit #2 handled by the fan-out goroutine after the snapshot
WARN DBG recovered-top frames=3 awaitSeq=2 phase=4 retry=false
```
- Shared state: `Manager.frames` / `awaitSeq` (guarded by `smu`), written by the fan-out goroutine (`noteFrame`) and by the state loop (`noteAwaitSeq(m.frameCount())`, `watchdog.go:126`).
- Missing wait: the test's loop `r.src.last().emit(true); return FramesSeenForTest() > before` emits once per 10 ms poll until the first frame is counted. With two emits in flight, the condition is true after the first is counted while the second is still in the fake source's buffered channel. The test then sets AX off and calls `r.settle(2100ms)`, which advances the fake clock; the state loop ticks immediately, takes the snapshot, and the late frame ends the lapse (`watchdog.go:85`: `if awaiting && !inRetry && frames > awaitSeq`).
- Why `-cpu=1`/CI: one P (or a busy runner) makes the fan-out goroutine lag the test goroutine by one poll.
- Product: correct by design (a frame after a retry cycle ended is recovery). Not a product race.
**Fix:** Pattern 2 above. 300/300 at `-cpu=1` in scratch.

### 2. TestDesktopShareAPI_DisconnectViewer (`internal/daemon/desktop_share_api_test.go:607`) - test-only
**Failure (reproduced under 24 busy loops, 1/150):** `desktop_share_api_test.go:642: disconnecting a gone viewer = <nil>; want no_viewer`. The CI failure on 2026-11-28 (the rerun of PR #17's run) is not retrievable: attempt 2 returns 404 [VERIFIED: `gh run view 46224526377 --attempt 2` -> `HTTP 404: Not Found`]. The local failure is at the only assertion in this test whose truth depends on server-side bookkeeping after a client-observed event, so it is the best-supported explanation, not a confirmed match with the CI report.
**Mechanism:** `g.waitClosed(5s)` returns when the client read goroutine sees close code 4432. The server side is `Manager.CloseViewer` -> `closeGuestUser` -> `cutViewer`, which ends with `go closeSocket(v.ws, v.drop, code, reason)` [VERIFIED: internal/desktop/revoke.go, `cutViewer`]; the viewer is deleted from `m.viewers` only when the serve handler's `leave` runs after the socket ends. `handleShareDisconnect` looks the viewer up via `a.shareViewer(id)` (ViewerList); while the viewer is still listed it calls `mgr.CloseViewer` again, `cutViewer` returns at once (`if !v.cut.CompareAndSwap(false, true)`), and the handler answers 204. Idempotent and harmless as product behaviour.
**Fix:** Pattern 3 above. Keep every other wait in the test.
**Not seen:** the other waits (4432, 4430 knock refusal, 1001) did not fail in any run I made; the 4430 case is safe because `RevokeUser` deny-lists before the cut (`revoke.go`: "Deny first and unconditionally").

### 3. TestHandoffDesktop_SessionsAndLinkSurvive (`internal/daemon/handoff_desktop_test.go:95`) - REAL PRODUCT RACE (minimal fix)
**Failure:** `handoff_desktop_test.go:135: link after the handoff differs from the link before it` [VERIFIED: CI runs 46222095125 and 46103634474; reproduced locally].
**Mechanism (captured with scratch stderr prints in `startShareServer` and `commit`):**
```
DBG startShareServer installs https://127.0.0.1:62759     <- old daemon's server (the link before)
handoff: takeover pid 94410 (build "") accepted
DBG commit installs https://127.0.0.1:62759               <- handoff installs the received listener's server
handoff: committed: serving 2 sessions handed over by pid 94410
DBG startShareServer built server
DBG startShareServer installs https://127.0.0.1:62761     <- the poller installs a SECOND server afterwards
daemon: desktop not started: port_in_use                  <- Manager can't start: old daemon still holds the media port
--- FAIL: TestHandoffDesktop_SessionsAndLinkSurvive
```
- Shared state: `API.webServer`. Writers: `takeover.commit` (`handoff.go:1379-1385`: `a.serveOn(t.ln, t.relayLn)` then `t.ws.StartOn(t.shareLn)` then `a.installShareServer(t.ws)`) and `startShareServer` via the desktop poller (`share.go:232`: "Caller holds a.startMu, so no other start can install one meanwhile").
- Missing synchronization: `commit` never takes `a.startMu`, and `serveOn` starts the poller (`startDesktopPoller`, first tick immediate) before the install. A tick that read `running := a.webServer != nil` as false proceeds to `bringUpDesktopLocked`, reads `haveServer` under `a.mu` before `commit`'s install, then builds and starts a server for a few ms and installs it after.
- Why default GOMAXPROCS shows it and `-cpu=1` does not: the poller goroutine must run concurrently with `commit`'s main goroutine; 0/260 across two `-cpu=1` runs (one under 24 busy loops), 1/290 at default.
- Production effect: the share server binds a fixed port (`fixedPortShareServer`'s comment: "the real fixed port 7444"); the received listener already holds it, so the second `ws.Start()` returns `webserver.ErrPortInUse` -> `ShareErrPortInUse`/`start_failed`, which is the `daemon: desktop not started: start_failed` / `port_in_use` lines seen in the CI log around these tests. So the race is latent in production (a wasted cert warm-up and an error log) and live in the test, whose `loopbackShareServer` binds port 0. It is still a real race on `a.webServer` and should be closed, not papered over in the test.
**Fix:** Pattern 4 (hold `startMu` around the install in `commit`). **Name it** in the plan SUMMARY and commit message as "takeover commit installs the share server without startMu; the desktop poller started by serveOn could install a second one".
**Test that would have caught it:** wrap the takeover API's `newServer` seam (`n.SetShareSeamsForTest(healthyTailnet, newServer, warm)`, used at `handoff_desktop_test.go`) to count calls and to make every call after the first block until `runTakeover` has returned, then assert after `hasDesktopMgr` that the count is 1 and the link equals the old link. Pre-fix this still depends on the poller tick landing in the window, so for a deterministic check either (a) add a test hook between `serveOn` and the install (the existing `t.postStep("after-commit-before-serve")` is before `serveOn`; a new step name `after-serve-before-install` fits the existing `handoffStep` fault seam), or (b) run it `-count=300` at default GOMAXPROCS and accept a probabilistic guard. The hook route is deterministic and cheap. Leave the final choice to the planner.
**Handoff fix validation (scratch, print-widened build, default GOMAXPROCS, `-count=300`):** 0 failures and no poller-built extra server, against 59 failures and 62 extra builds on the same build without the `startMu` hold. The widened build is what makes this a meaningful check; the unwidened rate is about 0.3%.

### 4. setupTestServer (`internal/relay/server_test.go:24`) - test-only
**Mechanism:** `srv.Close()` closes the listener and idle connections but not hijacked (WebSocket) ones, so `handleSession` outlives the test and its deferred `Hub.Unsubscribe` writes a `viewer-diag: leave ...` line to the process-wide `log` output of whichever test runs next. Victims are the tests that swap `log.SetOutput` and then read the buffer: `pathclick_test.go:283-285` uses an unlocked `var logs bytes.Buffer` (a data race when a leaked handler writes), `TestHub_DiagLog` (`hub_test.go:869`) and the grid-owner `captureDiag` tests (`hub_grid_owner_test.go:128`, `:360`, `hub_test.go:869`) read exact lines.
**Measured:** with a handler counter added to the scratch `setupTestServer`, every run of 23 tests leaked at least one handler at the end of cleanup (5/5), 3 more leaked 2-4 of 5 (`TestRelay_handleSession_MixedReplyAndKeystrokes` 4/5, `TestServer_LoopbackOriginLocalhostAccepted` 3/5, `TestRestartViewers_Close1012` 2/5). The leak is therefore near-certain; the visible failure needs a victim test next, which is why it flakes at low rate. The tests using `setupTestServer` are in `hub_grid_owner_test.go`, `input_limit_test.go`, `origin_test.go`, `oscabsorb_relay_test.go`, `server_input_queue_test.go`, `server_test.go`.
**Fix:** Pattern 1. After the fix (scratch): 0 leaks, 0 failures, `-cpu=1 -short -count=60` over this `-run` set (runtime about 3-4 minutes):
```
^(TestRelayPump_ClaimTakesGrid|TestServer_.*|TestRelay_handleSession_.*|TestRelay_DeadInputKeepsViewer|TestRelay_InputClosedDefersToSessionEnd|TestRelay_PasteBacklogKeepsPonging|TestHub_InputFanOut|TestHub_ReconnectScrollback|TestHub_SlowClientDisconnected|TestHub_TwoClientsFanOut|TestRelay_PingGetsPong|TestRelay_ResumeDelta|TestRelayJoin_.*|TestRestartViewers_Close1012)$
```
`TestServer_.*` also matches tests that do not use `setupTestServer`; that is harmless. The whole relay package takes 3m31s at `-cpu=1 -short`, so `-count=60` of the whole package (3.5 hours) is not a sensible gate; use the set above for the "relay server tests pass 60 runs in a row" criterion.
**Regression test:** a subtest sequence that installs a locked log capture after a `setupTestServer` subtest has finished and asserts no `viewer-diag` line arrives within the capture; deterministic after the fix because no handler can outlive the subtest's cleanup. Also fix `server_inject_test.go:47-48`.

### 5. TestQualityShaped_SlowViewerDoesNotStallOthers (`internal/desktop/loopback_shaped_test.go:435`) - load sensitivity, not a race
**Failure modes seen locally (`-cpu=1`):** `viewer A received N units in a second, want about 30` (N = 0 to 7 for several consecutive seconds), `25 of 27 samples had A's estimate or the encoder target at or under 4 Mbps`, `14 of 28 samples ...`. CI saw the sibling `TestQualityShaped_StillScreenDoesNotCollapseEstimate` fail on `A's estimate 5798245 when motion resumed, want at least 80 percent of the ceiling (6400000)`.
**Mechanism:** one process hosts the daemon Manager, A's pion client, B's pion client, the userspace link shaper (`shapedLink`: two goroutines, a `lane` per direction, thousands of dropped packets per second at 300 kbps) and the race detector. With `-cpu=1` all of it shares one P. GCC (delay-based) reads scheduling delay as congestion, so A's estimate and the encoder target collapse and A's receive loop is starved; the test cannot tell "B drags A down" from "the host cannot run this". Evidence: in failing runs A's `units/s` and estimate collapse in the same second (t=4: estimate 874074, units 6) while `link drops` keep climbing; in passing runs A holds 29-31 units/s and an estimate at or near 8 Mbps. Pass rate tracks host load: 0/6 pass at load 25-100, 5/6 at load about 11, 5/5 at default GOMAXPROCS.
**Not a product race.** The slow-viewer ladder itself was not implicated by any log line; the thresholds measure host headroom.
**Fix shape (planner's decision, recommended order):**
1. Add a control phase inside the test: A alone for a few seconds (`newShapedScene` joins A first, then B); record A's median units/s and its estimate there, under the same CPU conditions. Event: wait until A's estimate has warmed (`eventually` on `estimateA() >= ...` relative to the ceiling, or on A units flowing) instead of assuming it at t=0.
2. Make the B-present assertions relative to the control: A's median units/s with B present at least 50% of the control median; "low estimate" counted against the control estimate (for example below half of it) instead of the absolute 4 Mbps; keep `B told slow exactly once` (`qualityMsgs` equal to `[]bool{true}`), `heap grew under 64 MiB` and `goroutinesSettled` unchanged. These are the claims that mean something about the product and that do not depend on host speed.
3. Replace the fixed 15 s plus 13 s sampling for "B was told slow" with `eventually(15s, bSlow)` (an event wait with the same budget, not a longer timeout), keep the remaining samples only as long as the relative checks need.
4. If the control phase itself cannot reach its baseline (host starved), fail with a message that says the host could not sustain the unshaped baseline; do not `t.Skip` (a skip would hide the signal and CI runs `-short`).
Apply the same treatment to `TestQualityShaped_StillScreenDoesNotCollapseEstimate` (same fixture, failed in CI 46189133177: the "better of the two samples" check at 6.4 Mbps) and review `MediumLinkPullsTheTargetDown`. Verify with `-cpu=1 -count=60` at host load 10 or higher: this test takes about 28 s per run, so 60 runs is about 30 minutes.

## Additional CI-only flakes (CONTEXT: "any other test that fails ... fix it the same way, or record it with evidence")

From all failed `build.yml` runs since 2026-11-26 (58 runs, 49 with downloadable logs; `TestEncoderRefine_KeyframeIsSharperThanMoving` failed on every push for two days until "enforce the refine quality floor on real Macs only" and is fixed, not flaky). Failures after the 66b004a4 and 6aaa2670 fixes on 2026-11-28:

| Test | Package | CI runs | Message | Reproduced locally | Hypothesis |
|------|---------|---------|---------|--------------------|------------|
| TestShutdown_CaptureActiveClearedBeforeExit | daemon | 46188032825, 46204332153 (also 46118231456, 46075572077 earlier) | `testing.go:1464: TempDir RemoveAll cleanup: unlinkat .../002: directory not empty` | 0/100 at `-cpu=1`; mechanism proven (below) | B |
| TestSurface_ResetOnCaptureStop | desktop | 46181728754 (rc.4), 46224526377 | `surface_test.go:695: 3 sources built, want 2` | 0/100 at `-cpu=1` | A |
| TestShare_ExitCleanupDropsRecord | daemon | 46191860667 | `share_test.go:381: share server still accepting on 127.0.0.1:50435` | 0/100 at `-cpu=1` | C |
| TestHubSendPreview_NearCapNoKick | relay | 46188032825 | `preview_test.go:350: near-cap preview to 2 throttled viewers took 6.057s`, `kicked: a=true b=false` | 0/15 at `-cpu=1` | D |
| TestQualityShaped_StillScreenDoesNotCollapseEstimate | desktop | 46189133177 | `A's estimate 5798245 when motion resumed, want at least 80 percent of the ceiling (6400000)` | 0/? (not run, same fixture as SlowViewer) | same as Root Cause 5 |

**B. Shutdown TempDir.** [VERIFIED by instrumentation] `handleShutdown` runs `a.stopDesktop()` in an inner goroutine and calls `shutdownExit(0)` after `shutdownDesktopGrace = 500 * time.Millisecond` even if it has not finished (`api.go:467-473`). The test's viewer is the stalled one, so `Manager.Close` -> `CloseAll` blocks on the close handshake. With a scratch flag set after `stopDesktop()` returns, the cleanup of the test saw `stopDesktop finished before test cleanup: false` in 15 of 15 runs: the product goroutine is still running when the test returns, and it keeps writing into the config directory (`releaseAllHolds`, `flushLeaves` audit lines) while `t.TempDir`'s RemoveAll runs. Fix shape: a test hook that mirrors `shutdownExit` (for example `var shutdownDesktopStopped = func() {}` called after `stopDesktop()`), set by the test to close a channel, and waited on in the test's cleanup after `v.conn.CloseNow()` (which is what unblocks `Close`). Alternatives that need no product change cannot observe the end of `flushLeaves`. This is a seam, not a behaviour change.
**A. Surface 3 sources.** Not reproduced; the test asserts `world.sourceCount() == 2` with real-time `SyntheticSource` frames. Candidates for the extra build are `ensureSource` (`watchdog.go:314`, runs every tick while a viewer exists and restarts a source whose `fanDone` closed), the wake path (`power.go:144`) and `applySurface`'s fallback restart (`surface.go:341`). Planner action: reproduce at default GOMAXPROCS and under `-race -short` of the whole package (CI sees it 195 s into the package run), log which caller built the third source, then fix; if it stays unreproducible, record the evidence (CI runs above) in the SUMMARY.
**C. ShareExit listening.** Not reproduced. `assertNotListening` dials `u.Host` and fails if anything accepts. `Stop()` is synchronous (`server.go:479-490`, `srv.Close()`), so a connect after it should be refused unless another process re-bound the freed ephemeral port; Go runs packages in parallel on loopback. Planner action: replace the dial with a check on the stopped server object (for example capture `ws := api.webServer` before cleanup and assert `ws.Listener() == nil` and `ws.Addr()` closed, or re-bind the port yourself, `net.Listen("tcp", u.Host)` succeeding proves it is free of this server), which cannot be satisfied by an unrelated listener. Confidence LOW (an assumption, not observed).
**D. Preview NearCap.** Not reproduced. The test's throttled reader sleeps `time.Sleep(time.Millisecond)` per frame while the terminal ticks every 5 ms. Preview frames are windowed (`PreviewWindow = 16` of the 256-slot queue) but terminal output is not, so if the reader's per-frame time exceeds 5 ms the output backlog fills the queue and `broadcast` kicks the viewer ("slow session conn=1 ... queued=256"). CI's run took 4.3 s and 6.0 s for 1220 chunks plus the output frames, about 2.5 ms per frame, so the margin was 2x. Fix shape: make the output event-driven instead of wall-clock, for example the tick goroutine writes one `TICK` per N frames the readers have consumed (a shared atomic counter), which bounds the backlog independent of host speed while keeping the `outputs >= 20` and no-kick assertions. Confidence MEDIUM.

## Common Pitfalls

### Pitfall 1: `r.src.count()` is not "source started"
**What goes wrong:** `sources.factory()` records the fake when the Manager asks for a source, before `Start`; `emit` silently does nothing until `started`.
**How to avoid:** wait on `isStarted()` (Pattern 2) before the first emit after a restart.
**Warning signs:** `eventually ... frame handled` timeouts right after a restart wait.

### Pitfall 2: Reproducing at `-cpu=1` only
**What goes wrong:** the Handoff race needs the poller goroutine to run concurrently with the handoff's main goroutine; at `-cpu=1` it was 0/260, at default GOMAXPROCS 1/290. CI runners have 3 CPUs.
**How to avoid:** run each reproduction both at `-cpu=1` (the criterion) and at default GOMAXPROCS; use stress for the former.

### Pitfall 3: Running daemon tests as parallel processes
**What goes wrong:** the daemon tests use fixed socket paths of the form `/tmp/dtest<N>_api.sock` (observed: `api.Start: daemon already running at /tmp/dtest10_api.sock`, `listen unix /tmp/dtest1_api.sock: bind: file exists`) with a per-process counter, so two daemon test processes at once collide. Three concurrent copies of one daemon test binary produced 75 bogus failures in my stress attempt. `go test ./...` runs one process per package, so CI is unaffected; do not run two `-count` loops of the daemon package side by side. A killed run leaves its socket file behind in `/tmp`.

### Pitfall 4: CI is `go test -race -short ./...`
`.github/workflows/build.yml` line 45 is `run: go test -race -short ./...` [VERIFIED: file read this session]. The full-suite local run for success criterion 4 should use the same flags (`GOTOOLCHAIN=go1.26.11 go test -race -short ./...`) and then `cd frontend && pnpm test`. The relay package alone takes 3m31s at `-cpu=1 -short`; CI's relay run took 212 s and the desktop package 192 s.

### Pitfall 5: `gh workflow run` does not work for build.yml
`build.yml` triggers are `on: [push, pull_request]` with no `workflow_dispatch` (only `e2e.yml` has it) [VERIFIED: grep this session], so `gh workflow run build.yml` is rejected. Ways to get three runs on the final commit: push the branch (push run), have a pull request open for it (pull_request run on the same SHA), then `gh run rerun <id>` once (attempt 2). See Open Question 1 about whether a rerun counts for "no rerun".

### Pitfall 6: Per-run duration
SlowViewer is about 28 s per run, so `-count=60` is about 30 minutes; the watchdog test about 1 s; Handoff about 1 s. Build the test binary once (`go test -race -c -o <scratch>/x.test ./internal/<pkg>/`) and run it from the package directory so `testdata` paths resolve.

### Pitfall 7: Host load distorts local numbers
The host averaged load 11 to 105 during this research (Backblaze, an Xcode build service, spotlight, other agent sessions). Local pass rates of the CPU-bound tests (SlowViewer, StillScreen) track that load. Record `uptime` next to every 60-run result so a failure under load is not misread.

## Code Examples

See Patterns 1 to 4 above (each validated in a scratch copy at `/private/tmp/claude-501/-Users-ken-dev-portty/118cdc22-b23b-4659-bc76-5e0241eb480e/scratchpad/repo` and `.../repo2`, not in the repo).

## State of the Art

| Old Approach | Current Approach | When Changed | Impact |
|--------------|------------------|--------------|--------|
| `httptest.Server.Close` as join | explicit handler WaitGroup | 6aaa2670 (pcServer) | apply to setupTestServer |
| unconditional re-emit in `eventually` | one emit after start | this phase | removes late-frame races |
| `go test` default | `-race -short`, go1.26.11 | build.yml | local runs must match |

**Deprecated/outdated:** none relevant.

## Assumptions Log

| # | Claim | Section | Risk if Wrong |
|---|-------|---------|---------------|
| A1 | Production share server binds a fixed port so the poller's second `Start()` fails with port-in-use, making the Handoff race latent in production | Root Cause 3 | If the second server could start in production, the poller would replace the handed-over server and break the share link after an upgrade: severity rises from test flake to product bug; confirm by reading `webserver.NewWebServer`/`Start` port handling and `loopbackShareServer` vs production `newShareServer` |
| A2 | The CI DisconnectViewer failure was the `no_viewer` assertion (CI log not retrievable) | Root Cause 2 | A second, different race could exist in that test; the 60-run criterion at the end will show it |
| A3 | Additional flake C (port reuse by another package's test) | Additional flakes | A different cause (for example a real double listener) would need a different fix; reproduce first |
| A4 | Additional flake A candidates (ensureSource, wake, fallback restart) | Additional flakes | Wrong guess wastes a plan task; reproduce and log the caller first |
| A5 | Additional flake D arithmetic (reader sleep overshoot under CI load) | Additional flakes | If the kick has another cause, the event-driven tick would not fix it |
| A6 | Holding `startMu` in `commit` cannot deadlock with `enterWrite`/`frozen` on the takeover daemon | Pattern 4 | A deadlock would hang every handoff; the planner must read `enterWrite`/`frozen` before applying |

## Open Questions (RESOLVED)

1. **Does a `gh run rerun` count as one of the "three runs ... pass first attempt"?**
   - What we know: `build.yml` has no `workflow_dispatch`; a push plus an open PR gives two distinct runs on one SHA; a rerun gives attempt 2 of the same run. CONTEXT says "run `gh workflow run` or re-run the same commit's Build twice more".
   - What's unclear: whether a PR from `gsd/v2.1-host-shortcuts` to `main` may be opened before milestone end (CONTEXT says the branch merges at milestone end).
   - Recommendation: open a draft PR for the CI check (push run + pull_request run) and rerun once; or add `workflow_dispatch` to `build.yml` (a CI change the owner has not asked for).
   - **RESOLVED (orchestrator decision, owner: orchestrator, after execution):** no PR and no `build.yml` change. The three runs on the final pushed commit are the push run plus `gh run rerun <id>` of a fully passed run, done twice. The user's brief explicitly allows rerunning a fully passed run; rerunning failed jobs is forbidden. 24-04 covers only the local verification and does not push or re-run CI.
2. **Which assertion shape does the owner accept for SlowViewer?** Relative-to-control (recommended) changes what the test asserts numerically (the 4 Mbps absolute threshold goes away) while keeping what it checks (a slow viewer does not drag others down). CONTEXT's discretion clause covers it; flag in the plan.
   - **RESOLVED (24-02 Task 2):** the A-alone control phase with relative assertions is accepted; the absolute 4 Mbps threshold goes. "B told slow exactly once", the heap bound and the goroutine settle stay, and no shaped test skips itself. The same treatment applies to StillScreen and MediumLink, which share the fixture.
3. **DisconnectViewer fix is not yet re-run under stress** (rate 1/150 under 24 busy loops, so a validating run is about 10 minutes). The planner should include a 150-run stressed check in the plan's verification.
   - **RESOLVED (24-04 Task 2):** a 150-run at `-cpu=1` under 24 busy loops, run serialized on the merged tree so it cannot skew the parallel desktop runs.
4. **Additional flakes A, C, D could not be reproduced here.** Each plan task should start with a reproduction attempt at default GOMAXPROCS and under full-package `-race -short`, and end with either a fix or a recorded-with-evidence note.
   - **RESOLVED (24-01 Task 3 for C, 24-02 Task 3 for A, 24-03 Task 2 for D):** each starts with a reproduction attempt and ends with a root-cause fix or a recorded-with-evidence verdict in that plan's SUMMARY; no speculative edits. Flake B (Shutdown TempDir) is proven and fixed in 24-01 Task 3.

## Environment Availability

| Dependency | Required By | Available | Version | Fallback |
|------------|------------|-----------|---------|----------|
| Go go1.26.11 via GOTOOLCHAIN | all tests | yes | go1.26.11 | none needed |
| Go default toolchain | do not use | go1.27.4 | fails toolchain guard | use GOTOOLCHAIN |
| gh CLI (read-only run logs, rerun, PR) | CI verification | yes | authenticated (logs fetched) | none |
| pnpm / vitest | frontend suite | `frontend/node_modules` present | not run this session | `cd frontend && pnpm test` |
| CPU headroom | SlowViewer 60 runs | host load 11-105 here | - | record `uptime` with results |

**Missing dependencies with no fallback:** none.

## Validation Architecture

Skipped: `workflow.nyquist_validation` is `false` in `.planning/config.json`.

Verification commands the plans should carry (not a Nyquist section):
- Per named test: `GOTOOLCHAIN=go1.26.11 go test -race -cpu=1 -count=60 -run '^<Name>$' ./internal/<pkg>/`
- Relay set: the `-run` regexp in Root Cause 4 with `-count=60 -short`
- Handoff additionally at default GOMAXPROCS, `-count=300`
- Full suite: `GOTOOLCHAIN=go1.26.11 go test -race -short ./...` then `cd frontend && pnpm test`
- TESTING.md: any new test file goes in Section 2 (and Section 4 if it covers a later-milestone requirement); run `bash tests/check-traceability-paths.sh` (standing rule in the repo-root `CLAUDE.md`)

## Security Domain

`security_enforcement` is `true` (ASVS level 1, block on high) in `.planning/config.json`.

### Applicable ASVS Categories

| ASVS Category | Applies | Standard Control |
|---------------|---------|-----------------|
| V2 Authentication | no | - |
| V3 Session Management | no | - |
| V4 Access Control | indirectly | The Handoff fix keeps the single share server and its token-gated, tailnet-only link; the race could otherwise leave a stale second server reachable if its start succeeded (see A1). Verify the second server is never left running after the fix |
| V5 Input Validation | no | - |
| V6 Cryptography | no | - |

### Known Threat Patterns for this stack

| Pattern | STRIDE | Standard Mitigation |
|---------|--------|---------------------|
| Second share listener left alive after a handoff race | Information disclosure | Single install path guarded by `startMu`; the fix removes the second install |
| Test-only changes weakening a security assertion | Tampering | Keep every assertion about revoke codes (4430, 4432, 1001), tokens and CSP in the touched tests |

No change touches token validation, CSP or the tailnet-only bind (the project constraint "Keep token-gated, tailnet-only share links and the CSP intact").

## Project Constraints (from CLAUDE.md)

- `CLAUDE.md` (repo root): `TESTING.md` is the canonical regression-suite home; any phase that adds, renames or removes tests updates it (Section 2 manifest, Section 5 manual items, Section 4 traceability rows with repo-relative `.go/.ts/.tsx/.sh` paths); run `bash tests/check-traceability-paths.sh` before committing; re-apply branch protection if `build.yml` matrix entries change.
- `.claude/CLAUDE.md`: Go/Wails/React/tsnet stack kept; Chesterton's Fence before removing anything (do not delete the stalled-viewer or timing assertions without saying why); security (token-gated tailnet-only links, CSP) stays intact; GSD workflow enforcement (changes go through a GSD command).
- `~/dev/CLAUDE.md` (parent directory): Go: `go fmt`, `golangci-lint`, context-aware functions; Testing: 80%+ coverage in critical components, integration tests; "Silent Fallbacks: `or {}` converts hard failures into silent corruption. Let it crash"; "Premature Abstraction: need 3 real examples before abstracting" (do not build a generic emit-wait framework from two cases; `isStarted` plus a one-line comment is enough).
- Memory constraints observed in this research: no host tailscaled or 100.x contact, no Tart VMs, no mounting of real user files, and only scratch writes (all repros ran in the scratchpad, loopback only).

## Sources

### Primary (HIGH confidence)
- Repository source read this session: `internal/desktop/watchdog.go`, `watchdog_test.go`, `fakes_test.go`, `state.go`, `manager.go` (`join`, `startSource`, `restartSource`, `fanOut`, `Close`), `revoke.go`, `loopback_shaped_test.go`, `surface_test.go`; `internal/daemon/handoff.go` (`finalize`, `commit`), `share.go`, `desktop_api.go`, `desktop_share_api.go`, `desktop_share_api_test.go`, `handoff_desktop_test.go`, `desktop_clean_stop_test.go`, `api.go`; `internal/relay/server_test.go`, `pathclick_test.go`, `preview.go`, `preview_test.go`; `.github/workflows/build.yml`; `TESTING.md` Section 6.
- `git show 6aaa2670`, `git show 66b004a4 --stat`.
- `gh run list/view --log-failed` (read-only) for 58 failed `build.yml` runs since 2026-11-26.
- Local instrumented reproductions in scratch copies (stderr/slog prints, handler counters), results quoted above.

### Secondary (MEDIUM confidence)
- None used (no web or Context7 lookups; the questions are about this repository's own code).

### Tertiary (LOW confidence)
- Hypotheses A, C, D in "Additional CI-only flakes" (not reproduced).

## Metadata

**Confidence breakdown:**
- Standard stack: HIGH - in-repo helpers only, nothing installed.
- Architecture / root causes 1-4: HIGH - reproduced, mechanism logged, fix validated in scratch (3 of 4 re-run; DisconnectViewer fix validated by reasoning plus a stressed reproduction of the failure).
- Root cause 5: MEDIUM - mechanism is CPU starvation (strong correlation with host load), fix shape is a design choice not yet validated.
- Additional flakes: MEDIUM-LOW (B is proven to leak a running goroutine, the others are hypotheses).
- Pitfalls: HIGH.

**Research date:** 2026-12-04
**Valid until:** 2026-12-18 (the repo is moving; re-run reproductions if desktop/daemon/relay sources change)
