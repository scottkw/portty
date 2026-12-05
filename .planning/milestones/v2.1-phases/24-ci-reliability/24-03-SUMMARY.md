---
phase: 24-ci-reliability
plan: 03
subsystem: testing
tags: [go, relay, websocket, test-cleanup, flake]
requires: []
provides:
  - "setupTestServer and setupInjectTestServer join their websocket handlers in cleanup"
  - "TestServer_CleanupJoinsHandlers regression test"
affects: [internal/relay tests, TESTING.md (24-04)]
tech-stack:
  added: []
  patterns: ["handler WaitGroup wrapper around httptest server (pcServer pattern, 6aaa2670)"]
key-files:
  created: []
  modified:
    - internal/relay/server_test.go
    - internal/relay/server_inject_test.go
decisions:
  - "Inline the pcServer handler-join pattern in both fixtures instead of a shared helper (test-only diff in two files)"
  - "NearCap flake not reproduced: preview_test.go left untouched, no speculative edit"
metrics:
  tasks: 2
  files: 2
status: complete
actuals:
  tokens: 4000
  tasks: 2
  commits: 1
plan_head_before: 6f0aa34ec23371b87e51ef9134bee128ffda84f3
plan_head_after: cb7fd6f9
---

# Phase 24 Plan 03: Relay test servers join websocket handlers Summary

setupTestServer and setupInjectTestServer now wait for their websocket handler goroutines (handler WaitGroup, joined last in cleanup, as pcServer has since 6aaa2670), so a handler's viewer-diag leave line can no longer land in the next test's log capture.

Note on `commits`: it counts the code commit (cb7fd6f9); the docs commit holding this SUMMARY follows it.

## Root cause

`httptest.Server.Close` does not wait for hijacked websocket handlers. The relay handler's deferred `Hub.Unsubscribe` logs `viewer-diag: leave` after the test's cleanup returned. This is a test-fixture race; no product race was found (the hub's Unsubscribe/Subscribe logging behaves as designed).

## Tasks

| Task | Name | Commit | Files |
| ---- | ---- | ------ | ----- |
| 1 | Join handlers in cleanup + regression test | cb7fd6f9 | internal/relay/server_test.go, internal/relay/server_inject_test.go |
| 2 | NearCap flake reproduction and whole-package run | (no code change) | none |

## Evidence (all with `-race`, GOTOOLCHAIN=go1.26.11)

Load from sibling executors (24-01 daemon, 24-02 desktop) was running concurrently; `uptime` load averages (1 / 5 / 15 min) recorded per result.

| Run | Result | uptime after run |
| --- | ------ | ---------------- |
| TestServer_CleanupJoinsHandlers, pre-fix, `-cpu=1 -short -count=20` | 3 of 20 FAILED with "outlived" message (test discriminates) | 19.92 12.36 11.01 |
| TestServer_CleanupJoinsHandlers, post-fix, `-cpu=1 -short -count=20` | 20/20 pass | 17.94 12.19 10.96 |
| Relay server test set (plan's regex), `-cpu=1 -short -count=60` | 60/60 pass, exit 0, 255.3 s, no timeout/hang | 5.21 8.65 9.74 |
| TestHubSendPreview_NearCapNoKick, `-cpu=1 -count=60` | 60/60 pass, 191.8 s | 2.38 5.93 8.36 (load before: 5.20 8.35 9.59) |
| TestHubSendPreview_NearCapNoKick, default GOMAXPROCS `-count=60` | 60/60 pass, 131.6 s | 3.92 5.16 7.65 |
| Whole relay package, `-race -short -count=1` | ok, exit 0, 135.7 s | 20.71 10.10 9.15 |

The 60-run test-set finished with no "panic: test timed out", so the plain `handlers.Wait()` never hung (threat T-24-08 mitigated).

## Extra CI-only flakes

**TestHubSendPreview_NearCapNoKick** (CI run 46188032825: "near-cap preview to 2 throttled viewers took 6.057s", "kicked: a=true b=false"): NOT REPRODUCED. Commands: `go test -race -cpu=1 -count=60 -run '^TestHubSendPreview_NearCapNoKick$' ./internal/relay/` (60/60), the same at default GOMAXPROCS (60/60), plus the whole package once (pass); uptime values in the table above. No failing run, so no `queued=256` evidence and the A5 hypothesis (throttled reader slower than the 5 ms tick fills the 256-slot queue) stays unconfirmed. `internal/relay/preview_test.go` is unchanged. The flake is plausibly host-load dependent (CI shared runner); a reproduction needs a loaded runner or a CPU-starved local run.

## Deviations from Plan

None - plan executed as written. One housekeeping note: the per-plan HEAD ledger could not be written under the shared `.git/worktrees` path (tool path guard), so `plan_head_before` is the known worktree base 6f0aa34e, verified at start.

## New test names for 24-04 (TESTING.md owner)

- Added: `TestServer_CleanupJoinsHandlers` in `internal/relay/server_test.go` (no new file, no renames, no removals). It covers CIFL-01, so 24-04 should add a Section 4 traceability row pointing at `internal/relay/server_test.go` if it is not already mapped.

## Known Stubs

None.

## Threat Flags

None.

## Self-Check: PASSED

- internal/relay/server_test.go, internal/relay/server_inject_test.go: modified and committed
- Commit cb7fd6f9 exists on the worktree branch
