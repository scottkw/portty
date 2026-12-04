---
phase: 24-ci-reliability
verified: 2026-12-04T10:15:00Z
status: passed
score: 4/4 must-haves verified (ROADMAP SC1-SC4; SC4's three-CI-run half is deferred to the orchestrator's post-verification step, not a gap)
covered_files:
  - ".planning/phases/24-ci-reliability/24-01-PLAN.md"
  - ".planning/phases/24-ci-reliability/24-01-SUMMARY.md"
  - ".planning/phases/24-ci-reliability/24-02-PLAN.md"
  - ".planning/phases/24-ci-reliability/24-02-SUMMARY.md"
  - ".planning/phases/24-ci-reliability/24-03-PLAN.md"
  - ".planning/phases/24-ci-reliability/24-03-SUMMARY.md"
  - ".planning/phases/24-ci-reliability/24-04-PLAN.md"
  - ".planning/phases/24-ci-reliability/24-04-SUMMARY.md"
  - "TESTING.md"
  - "internal/daemon/api.go"
  - "internal/daemon/desktop_clean_stop_test.go"
  - "internal/daemon/desktop_share_api_test.go"
  - "internal/daemon/handoff.go"
  - "internal/daemon/handoff_desktop_test.go"
  - "internal/desktop/fakes_test.go"
  - "internal/desktop/loopback_shaped_test.go"
  - "internal/desktop/manager.go"
  - "internal/desktop/surface_export_test.go"
  - "internal/desktop/surface_test.go"
  - "internal/desktop/watchdog.go"
  - "internal/desktop/watchdog_test.go"
  - "internal/relay/server_inject_test.go"
  - "internal/relay/server_test.go"
covered_digest: "v4:sha256:edecf24af149bbcd9f10c08faa1f97e04b9d9c59d22b2890b8d99559a25388d3"
behavior_unverified: 0
overrides_applied: 0
deferred:
  - truth: "Three build.yml runs on the phase's final commit, no change between them, all first-attempt passes (second half of ROADMAP SC4)"
    addressed_in: "Orchestrator post-verification step (after the phase.complete commit, because those commits change HEAD)"
    evidence: "User-authorized route: push run plus gh run rerun of a fully passed run. Evidence so far: run 47306586267 (wave-1 code, d2c3d884) passed first attempt."
---

# Phase 24: CI Reliability Verification Report

**Phase Goal:** CI results mean something again. The tests that failed at random during v2.0 now pass every time. A red run points at a real fault, and a docs-only PR no longer needs reruns.
**Verified:** 2026-12-04
**Status:** passed
**Re-verification:** No, initial verification

## Goal Achievement

### Observable Truths (ROADMAP Success Criteria, the contract)

| # | Truth | Status | Evidence |
|---|-------|--------|----------|
| SC1 | The four named tests (Handoff SessionsAndLinkSurvive, DisconnectViewer, SlowViewer, Watchdog RetryProbeFailKeepsLapse) each pass 60 in a row with `-race -cpu=1 -count=60` | VERIFIED | 24-04-SUMMARY run table has 60/60 for each on the merged tree (d2c3d884), plus Handoff 300/300 at default GOMAXPROCS and DisconnectViewer 150/150 under 24 busy loops. I re-ran independently on HEAD: Handoff SessionsAndLinkSurvive, OneShareServerAfterCommit and DisconnectViewer at `-race -cpu=1 -count=20` passed (`ok ... 32.8s`); Watchdog RetryProbeFailKeepsLapse, Surface ResetOnCaptureStop and StaleSourceJudgementDoesNotRestart at `-count=20` passed. The only code change since the 60-runs is a docstring (7830fcc4). The pre-fix failure rate for RetryProbeFailKeepsLapse was 6/60, so 60/60 plus 150/150 is discriminating. |
| SC2 | Relay tests using `setupTestServer` wait for websocket handler goroutines before the server goes away (as `pcServer` since 6aaa2670); no log line leaks into the next test; relay server tests pass 60 in a row | VERIFIED | `internal/relay/server_test.go` and `server_inject_test.go` wrap the handler in a `sync.WaitGroup` and call `handlers.Wait()` as the last cleanup statement (read in code). `TestServer_CleanupJoinsHandlers` exists; pre-fix it failed 3/20 (discriminating), post-fix 20/20. The relay server test set (36 functions) passed 60/60 (2160/2160) in 24-04. I re-ran `TestServer_.*` and `TestRelay_handleSession_.*` at `-race -cpu=1 -short -count=5`: ok. |
| SC3 | Each fix removes the race itself: event waits, no fixed sleep, no longer timeout; any product race fixed minimally and named in the SUMMARY and the commit message | VERIFIED | `git diff dd3ce00a..HEAD -- internal` has no added `time.Sleep` or `t.Skip` (grep). Waits added are events: `isStarted`, viewer-list `eventually`, `shutdownDesktopStopped` join, `handlers.Wait()`, A-units event wait. The one added bounded wait (10 s in the shutdown cleanup) is a loud `t.Errorf` failure path, not a hiding sleep. Product races: (1) `handoff.go` takeover commit now holds `startMu` from before `serveOn` until the share server install; the SUMMARY and commit b106fb1a carry the named sentence; (2) two desktop state-loop races (`ensureSource` via `restartSourceIf`, `watchdogStep` read order), named as PRODUCT races in commit b6f0c286 and the 24-02 SUMMARY. `shutdownDesktopGrace` 500 ms unchanged (guard grep = 1). |
| SC4 | Full Go suite under `-race` and vitest pass locally in one clean run | VERIFIED | 24-04-SUMMARY: `go test -race -short -count=1 -timeout 60m ./...` exit 0 (run 2; run 1's one failure was a missing `frontend/dist` embed dir, the step `build.yml` performs, not a flake) and vitest 156 files, 2876 tests passed. Not independently re-run in full (too long); the orchestrator reports the same plus a post-merge gate on relay/daemon/desktop. `go vet` on the three changed packages is clean. |
| SC4b | Three `build.yml` runs on the final commit, no rerun of failed jobs | DEFERRED (not a gap) | Performed by the orchestrator after this verification and the phase.complete commit, since those change HEAD; user authorized the route. Evidence so far: Build run 47306586267 on wave-1 code (d2c3d884) passed on the first attempt; the three most recent Build runs on the branch (47306586267, 47284892780, 47272336235) all succeeded. |

**Score:** 4/4 truths verified (SC4's CI half deferred as above). `behavior_unverified: 0`: every behavior-dependent truth (the startMu hold, handler join, viewer-list drain, shutdown join) has a passing exercising test.

### Plan must-haves cross-checked against code

| Must-have | Status | Evidence |
|-----------|--------|----------|
| `takeover.commit` holds startMu across serveOn and the install; trace point `after-serve-before-install` | VERIFIED | `internal/daemon/handoff.go:1379-1390`: `a.startMu.Lock()` before `serveOn`, trace point at 1381 (error discarded), `a.startMu.Unlock()` after the install block. |
| Deadlock-safe | VERIFIED | `installShareServer` and `dropShares` take only `a.mu` (lock order startMu then a.mu, api.go:34). `serveOn` does not take startMu. All Handoff tests pass (no test timeout). |
| Deterministic regression test for the lock | VERIFIED | `TestHandoffDesktop_OneShareServerAfterCommit` (handoff_desktop_test.go:~375) uses `TryLock` at the trace point and a webServer pointer identity check; 24-01 SUMMARY quotes its pre-fix failure ("startMu was free between serveOn and the share server install"). Passes 20/20 on my re-run, 60/60 in 24-04. |
| DisconnectViewer waits for the guest to leave; 4432/4430/1001 assertions unchanged | VERIFIED | `eventually(... "the revoked guest to leave the viewer list" ...)` present before the `no_viewer` assertion; awk-scoped close-code assertion count = 3 (guard). |
| `shutdownDesktopStopped` hook + test joins stopDesktop before TempDir cleanup | VERIFIED | Declared and called in api.go; replaced/restored and waited on in desktop_clean_stop_test.go. 60/60 in 24-04. |
| Watchdog tests emit one frame after `isStarted()` | VERIFIED | `isStarted` in fakes_test.go; three watchdog tests use it; no `emit(` inside the "restarted stream's own frame" wait closure. |
| Shaped tests relative to an in-run A-alone control, never skip, derived floor | VERIFIED | `measureControl` event-waits on A's units, then a 5 s measurement window; floor is `ctlUnits >= 4`, nonzero estimate/target, failing with "could not sustain". Guard greps: `4_000_000` absent from SlowViewer (0), `6_400_000` absent from StillScreen (0), `4_000_000` kept in MediumLink (1), `slices.Equal(got, []bool{true})` (1), `64<<20` (1), `goroutinesSettled(t, sc.baseGoroutines` (1), no non-comment `t.Skip` (0). |
| TESTING.md note and Section 4 CIFL-01 rows; todo moved with Resolution; both gates pass | VERIFIED | `CIFL-01` count in TESTING.md = 11; `check-traceability-paths.sh` OK (368 paths); `check-brand.sh` OK; completed todo exists with `## Resolution` at line 29; pending copy gone. `.github/workflows/build.yml` unchanged since dd3ce00a (0 diff lines). |

### Required Artifacts

| Artifact | Status | Details |
|----------|--------|---------|
| `internal/daemon/handoff.go` | VERIFIED | Substantive (lock pair + trace point), wired into `takeover.commit`. |
| `internal/daemon/api.go` | VERIFIED | Hook declared and invoked in `handleShutdown`; no behaviour change. |
| `internal/desktop/manager.go`, `watchdog.go` | VERIFIED | `restartSourceIf` called from `ensureSource`; `restartSource` delegates to it; `watchdogStep` read order fixed. |
| Test files (daemon x3, desktop x5, relay x2) | VERIFIED | All changed as claimed; compile and pass on re-run. |
| `TESTING.md`, completed todo | VERIFIED | See above. |

### Key Link Verification

| From | To | Status | Details |
|------|----|--------|---------|
| handoff_desktop_test.go | handoff.go | WIRED | Fault func observes `new:after-serve-before-install`. |
| desktop_clean_stop_test.go | api.go | WIRED | `shutdownDesktopStopped` replaced and restored like `shutdownExit`. |
| watchdog_test.go | fakes_test.go | WIRED | `r.src.last().isStarted()` gates the emit. |
| server_test.go | hub.go | WIRED | Test asserts the `viewer-diag: leave` line after subtest cleanup. |
| TESTING.md | check-traceability-paths.sh | WIRED | Script passes on the new rows. |

### Requirements Coverage

| Requirement | Source Plans | Description | Status | Evidence |
|-------------|-------------|-------------|--------|----------|
| CIFL-01 | 24-01, 24-02, 24-03, 24-04 (all four list it) | A CI run on an unchanged commit passes without a flaky-test rerun; the five v2.0 tests; each passes 60 in a row locally | SATISFIED locally; CI half pending orchestrator runs | See SC1-SC4. No orphaned requirements: REQUIREMENTS.md maps only CIFL-01 to Phase 24 and every plan claims it. Note REQUIREMENTS.md still shows CIFL-01 as Pending, to be flipped at phase completion. |

### Anti-Patterns Found

None. No `TBD`, `FIXME`, `XXX`, `TODO` or `HACK` in the lines added since dd3ce00a; no added sleeps or skips.

### Deferred Items

| # | Item | Addressed In | Evidence |
|---|------|--------------|----------|
| 1 | Three first-attempt `build.yml` runs on the final commit | Orchestrator post-verification step | See SC4b. |
| 2 | WR-01 (review): stall clock stamped before `src.Start`, so a slow start can still look stalled | A later phase (recorded in 24-REVIEW-DISPOSITION.md) | Pre-existing product behaviour, not introduced here, not a CI flake; explicitly out of CIFL-01 scope. |
| 3 | IN-01 (review): `fanDone` nil for no-source states | Same later phase | Pre-existing edge, no observed failure. |

### Probe Execution

SKIPPED: no `scripts/*/tests/probe-*.sh` declared by the phase plans.

### Human Verification Required

None.

### Caveats worth knowing (not gaps)

1. **SlowViewer under extreme load.** 24-02 recorded 8/10 passes at a synthetic load average of 200 to 400 on 8 cores (both failures were the "one sample in ten low" estimate tolerance). The old absolute rule would also have failed there, and the serialized 60/60 on the merged tree at ordinary load (16 falling to 4) is what SC1 asks for. The claim is "passes at ordinary and moderately loaded host load", not "immune to starvation". If a starved CI runner still trips it, the first suspect is the low-estimate tolerance, not the product.
2. **Partial regression coverage of the watchdogStep race.** The `ensureSource` race has a deterministic test (`TestSurface_StaleSourceJudgementDoesNotRestart`); the `watchdogStep` read-order race has none and rests on a statistical result (42 to 8 to 0 of 1600 across the two fixes). The 24-02 SUMMARY states this openly. CONTEXT asked for "a test that would have caught it" for each product race, so this is a partial miss on that preference, not on any ROADMAP SC.
3. **Two extra CI-only flakes are recorded as not reproduced** (TestShare_ExitCleanupDropsRecord, TestHubSendPreview_NearCapNoKick) with commands, counts, `uptime` and CI run IDs, and no speculative edits. This matches CONTEXT ("fix it the same way, or record it with evidence if it is out of reach"), but a CI failure of either remains possible; the one-week watch through Phases 25 and 26 is the check.
4. **Docs-only PR clause.** The goal's "a docs-only PR no longer needs reruns" is a consequence of the flake fixes (no CI path filter was added or required). The wave-1 docs-only commit run (47306586267) passing first attempt is supporting evidence; the three orchestrator runs and the one-week watch are the full proof.

### Gaps Summary

No gaps. Every ROADMAP success criterion that can be established before the final commit is verified against the code and by independent re-runs; the remaining CI-run item is handled by the orchestrator as planned.

---

_Verified: 2026-12-04_
_Verifier: Claude (gsd-verifier)_
