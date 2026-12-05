# Phase 24: CI Reliability - Pattern Map

**Mapped:** 2026-12-04
**Files analyzed:** 11 (all analogs are git-tracked; verified with `git ls-files`)
**Analogs found:** 10 / 11

## File Classification

| New/Modified File | Role | Data Flow | Closest Analog | Match |
|---|---|---|---|---|
| `internal/relay/server_test.go` (setupTestServer) | test helper | event-driven (ws handlers) | `internal/relay/pathclick_test.go` `pcServer` L91-117 | exact |
| `internal/relay/server_inject_test.go` (L47-55) | test helper | event-driven | same `pcServer` | exact |
| `internal/relay/server_test.go` (new regression test) | test | event-driven | `pcServer` + `pathclick_test.go` log capture | role-match |
| `internal/desktop/watchdog_test.go` (RetryProbeFailKeepsLapse L272) | test | event-driven (fake clock) | same file; `eventually` in `loopback_test.go:399` | exact |
| `internal/desktop/fakes_test.go` (`isStarted`) | test fake | request-response | `fakeSource` mutex-guarded fields L150-190 | exact |
| `internal/daemon/desktop_share_api_test.go` (DisconnectViewer L607) | test | request-response | same file; `eventually` in `desktop_api_test.go:309` | exact |
| `internal/daemon/handoff.go` (`takeover.commit` L1371-1385) | service (product) | CRUD (install server) | `internal/daemon/desktop_share_api.go:446` / `share.go:176` startMu holders | exact |
| `internal/daemon/handoff_desktop_test.go` (regression test) | test | event-driven | `handoff_fault_test.go` + `handoffStep` seam (`handoff.go:1465`) | role-match |
| `internal/daemon/desktop_clean_stop_test.go` + `api.go` hook | test + seam | event-driven | `shutdownExit` var (`api.go:452-453`) | exact |
| `internal/desktop/loopback_shaped_test.go` (SlowViewer, StillScreen) | test | streaming | `eventually` L399 + `internal/testutil/wait.go` | partial |
| `internal/daemon/share_test.go`, `internal/desktop/surface_test.go`, `internal/relay/preview_test.go` (extra flakes A, C, D) | test | various | in-file helpers | partial |
| `TESTING.md` | doc | n/a | Section 2/4 conventions | n/a |

## Pattern Assignments

### relay `setupTestServer` and `server_inject_test.go` (test helper, event-driven)

**Analog:** `internal/relay/pathclick_test.go` lines 91-117 (`pcServer`, commit 6aaa2670). Copy verbatim:

```go
// httptest's Close does not wait for hijacked (websocket) handlers; wait for
// them so a handler's leave log can't land in a later test's log capture.
var handlers sync.WaitGroup
srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	handlers.Add(1)
	defer handlers.Done()
	api.ServeHTTP(w, r)
}))
t.Cleanup(func() {
	srv.Close()
	mgr.Shutdown()
	ptyW.Close()
	inW.Close()
	handlers.Wait()   // last
})
```

**Current code to change** (`server_test.go:35-42`): `srv := httptest.NewServer(NewServer(manager, nil))` with cleanup `srv.Close(); manager.Shutdown(); ptyOutputW.Close(); inputCaptureW.Close()`. Wrap `NewServer(manager, nil)` in the handler counter and add `handlers.Wait()` as the final cleanup line. Add imports `net/http` and `sync` if absent.

`server_inject_test.go:47-55` has the same shape (`ts := httptest.NewServer(srv)`; cleanup `ts.Close(); manager.Shutdown(); ptyOutputW.Close()`); apply the same wrapper. Third use of the pattern, so a shared helper is now justified (3-example rule); optional, planner decides.

Cleanup order is LIFO: `dialWS`'s `t.Cleanup(conn.CloseNow)` (server_test.go:55) runs before the server cleanup, so `handlers.Wait()` will not hang on client-open sockets.

---

### `internal/desktop/watchdog_test.go` + `fakes_test.go` (test, event-driven)

**Analog for helper:** `fakes_test.go:150-190`, `fakeSource` guards `started`/`stopped` with `s.mu`:

```go
type fakeSource struct {
	mu       sync.Mutex
	frames   chan screencap.AccessUnit
	started  bool
	stopped  bool
	...
}
func (s *fakeSource) Start(...) error { s.mu.Lock(); defer s.mu.Unlock(); ... s.started = true ... }
```
Add `isStarted()` with the same lock pattern (RESEARCH Pattern 2).

**Analog for waits:** `loopback_test.go:399-409`:
```go
func eventually(t *testing.T, d time.Duration, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if cond() { return }
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}
```

**Code to change** (`watchdog_test.go:279-285`): the current loop emits inside the poll:
```go
eventually(t, 3*time.Second, "the restarted stream's own frame", func() bool {
	r.src.last().emit(true)               // BUG: one emit per poll
	return r.env.mgr.FramesSeenForTest() > before
})
```
Replace with: `eventually(... isStarted)`, one `emit(true)`, then `eventually(FramesSeenForTest() > before)`. Same fix is suggested for `TestWatchdog_NoAXNeverAwaiting` and `TestWatchdog_FrozenRestartRecovers`, which emit right after `r.src.count() == 2` (count is not "started").

---

### `internal/daemon/desktop_share_api_test.go` DisconnectViewer (test, request-response)

**Analog:** `internal/daemon/desktop_api_test.go:309-318` `eventually` (same body as the desktop one). Existing state read in the same test (L626-631): `e.api.shareState().Viewers` with `v.ID`/`v.Mode`.

Insert before the final assertion at L641-643 (currently `e.client.DisconnectDesktopViewer(gid)` expecting `isShareErr(err, "no_viewer")`):
```go
eventually(t, 5*time.Second, "the revoked guest to leave the viewer list", func() bool {
	for _, v := range e.api.shareState().Viewers {
		if v.ID == gid { return false }
	}
	return true
})
```
Keep the 4432, 4430 and 1001 `waitClosed` assertions unchanged (security assertions; do not weaken).

---

### `internal/daemon/handoff.go` `takeover.commit` (product, minimal hold of startMu)

**Current** (`handoff.go:1371-1385`): `a.serveOn(t.ln, t.relayLn)` (starts the poller) then un-locked `t.ws.StartOn(t.shareLn)` / `a.installShareServer(t.ws)` / `t.dropShares()`.

**Analog for lock usage:** `api.go:34` field doc: `startMu sync.Mutex // serializes share-on, start through mint (taken before mu, never under it)`. Holders all follow the shape:
```go
a.startMu.Lock() // lock order: startMu, then a.mu
defer a.startMu.Unlock()
```
(`desktop_share_api.go:446-447`, `share.go:176-177`, `desktop_api.go:427-428`, `562-563`, `684-685`.) `share.go:232` documents "Caller holds a.startMu, so no other start can install one meanwhile". Here use explicit Lock/Unlock around the `if t.ws != nil { ... }` block, not `defer`, because `commit` continues for a long time afterward (hubs start, watchers). Apply RESEARCH Pattern 4. Before editing, read `enterWrite`/`frozen` (assumption A6, deadlock check).

**Test seam analog** for a deterministic regression test: `handoff.go:1465-1471` `postStep` calls `handoffStep("new", step)`; existing step `after-commit-before-serve` at `handoff.go:1371`; step list in `handoff_fault_test.go:68` and the switch at `:273`, `:387`. Add a new step `after-serve-before-install` right after `a.serveOn(...)` and register it in those three places (an exact copy of how `after-commit-before-serve` is wired). Note that `postStep` returns `t.dead` and treats a returned error as a death; the new hook needs to block rather than die, so check what the fault test table expects before adding a name. Alternative from RESEARCH: count `newServer` calls via `n.SetShareSeamsForTest(healthyTailnet, newServer, warm)` in `handoff_desktop_test.go`.

---

### `internal/daemon/desktop_clean_stop_test.go` + `api.go` (Shutdown TempDir flake B)

**Analog:** the existing test hook in `api.go:452-453` and its test replacement (`desktop_clean_stop_test.go:50-57`):
```go
// shutdownExit is how /shutdown ends the process; a test replaces it.
var shutdownExit = os.Exit
...
prev := shutdownExit
shutdownExit = func(int) { a, _ := readCaptureActive(t, d.cfg); exited <- a }
t.Cleanup(func() { shutdownExit = prev; _ = v.conn.CloseNow() })
```
`handleShutdown` (`api.go:464-475`) runs `a.stopDesktop()` in an inner goroutine `go func() { defer close(stopped); a.stopDesktop() }()` and exits after `shutdownDesktopGrace`. Add a same-style package var, for example `var shutdownDesktopStopped = func() {}`, invoked after `a.stopDesktop()` returns inside that goroutine (before `close(stopped)`'s defer fires, or alongside it). The test saves/restores it exactly like `shutdownExit` and, in cleanup after `v.conn.CloseNow()`, waits on a channel closed by the hook. Chesterton: the 500 ms grace and 50 ms sleep exist so a replacement daemon is not held by the exiting one (`api.go:455-458`); do not change them.

---

### `internal/desktop/loopback_shaped_test.go` (SlowViewer, StillScreen; streaming)

**Analog:** no existing control-measurement pattern. Use `eventually` (`loopback_test.go:399`) for event waits (for example `bSlow`) and the existing scene helpers (`newShapedScene`, sampling loops). Follow RESEARCH Root Cause 5 steps 1-4. Keep the product-meaningful assertions (`qualityMsgs == []bool{true}`, heap under 64 MiB, `goroutinesSettled`). Do not `t.Skip` (CI runs `-short`).

---

## Shared Patterns

### Condition waits (never fixed sleeps)
- `internal/testutil/wait.go:16`: `func WaitFor(t testing.TB, timeout time.Duration, cond func() bool, msg string, args ...any)`, 10 ms poll, `t.Fatalf` on timeout. Used in `pathclick_test.go` `pcPrint`: `testutil.WaitFor(t, 2*time.Second, func() bool { return hub.scrollback.End() >= want }, "hub never recorded the output")`.
- Package-local `eventually(t, d, what, cond)`: desktop (`loopback_test.go:399`), daemon (`desktop_api_test.go:309`); daemon also has `waitFor(t, what, d, cond)` (`attach_viewers_test.go:151`). Relay has no `eventually` taking a duration (its `eventually` lives elsewhere); use `testutil.WaitFor` there.

### Join goroutines in cleanup
WaitGroup handler counter (relay), done-channel via test hook (daemon `shutdownExit` style), `handlers.Wait()` last in `t.Cleanup`.

### Test-seam variables
Package-level `var x = realFunc` replaced and restored in `t.Cleanup` (`shutdownExit`, `takeoverExit`, `handoffStep`).

### Lock order
`startMu` before `a.mu`, never the reverse (`api.go:34`; comments at each holder).

### Regression test bookkeeping (project CLAUDE.md)
Any new test file: add to `TESTING.md` Section 2; add a Section 4 row for later-milestone requirement coverage (repo-relative `.go` path only); run `bash tests/check-traceability-paths.sh`. Editing existing test files needs no manifest change. Tests for flakes A, C, D live in existing files.

## No Analog Found

| File | Role | Data Flow | Reason |
|---|---|---|---|
| `loopback_shaped_test.go` control-phase redesign | test | streaming | No relative-to-baseline assertion exists in the repo; use RESEARCH Root Cause 5 |
| Flake C `assertNotListening` replacement (`share_test.go:381`) | test | request-response | No existing "bind the port yourself" helper; RESEARCH suggests `net.Listen("tcp", u.Host)` |
| Flake D event-driven tick (`preview_test.go:350`) | test | event-driven | No atomic-counter-paced producer exists; RESEARCH shape only |

## Metadata

**Analog search scope:** `internal/relay`, `internal/desktop`, `internal/daemon`, `internal/testutil`
**Files read:** pathclick_test.go (excerpt), server_test.go, server_inject_test.go, fakes_test.go, watchdog_test.go, loopback_test.go, desktop_clean_stop_test.go, desktop_share_api_test.go, handoff.go, api.go, testutil/wait.go
**Pattern extraction date:** 2026-12-04
