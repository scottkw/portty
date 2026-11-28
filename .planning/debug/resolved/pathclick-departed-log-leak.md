---
status: resolved
trigger: "Release validate job failed twice on TestPathClick_DepartedOrRevokedRefused/departed in internal/relay; prior diagnosis: TestPathClick_RelayPumpReadOnly's server logs a leave line after its cleanup returns, landing in the next test's process-wide log capture."
created: 2026-11-28T13:10:00Z
updated: 2026-11-28T13:40:00Z
---

## Current Focus

bug_class: Heisenbug (timing-dependent goroutine outliving its test)
hypothesis: pcServer's cleanup returns before handleSession's deferred hub.Unsubscribe runs, because httptest.Server.Close does not wait for hijacked (websocket) handlers; the leave log then lands in the next test's log.SetOutput buffer.
next_action: wrap the server handler in a WaitGroup in pcServer and Wait at the end of cleanup; rerun -count=60.

reasoning_checkpoint:
  hypothesis: "The leave line comes from RelayPumpReadOnly's handleSession goroutine, still running after pcServer's cleanup because httptest.Server.Close drops hijacked conns from its WaitGroup."
  confirming_evidence:
    - "Every failure message is 'viewer-diag: leave session=pc-sessi conn=1 origin=local' (pc-session is pcServer's session id; the departed subtest's hub has no server and no origin=local subscriber)"
    - "Race report: write by log.Printf from Hub.Unsubscribe <- Server.handleSession deferred func (server.go:115) in an httptest goroutine; read by bytes.Buffer.Len in the departed subtest (pathclick_test.go:288)"
  falsification_test: "If failures persist after cleanup waits for every handler to return, the line comes from somewhere else."
  fix_rationale: "Waiting for handler return in cleanup guarantees the deferred Unsubscribe (and its log) finished before the next test starts; no product change."
  blind_spots: "setupTestServer has the same cleanup shape; not changed here."
  candidate_causes:
    - "code (test): pcServer cleanup does not join handler goroutines"
    - "environment: -cpu=1 / CI scheduling makes the handler run late; not a cause by itself, only widens the window"
  and_gate: "yes: needs a leftover handler goroutine AND a following test capturing the process-wide logger without filtering"

## Symptoms

expected: TestPathClick_DepartedOrRevokedRefused passes every run
actual: fails ~1 in 3 runs with -race -cpu=1 with "log line after a refused click: viewer-diag: leave session=pc-sessi ..." plus DATA RACE on the bytes.Buffer
errors: pathclick_test.go:289 log line after a refused click; WARNING: DATA RACE (bytes.Buffer.Len vs log.Printf from Hub.Unsubscribe)
reproduction: go test -race -cpu=1 -count=30 -run TestPathClick ./internal/relay/
started: release workflow validate job (rc.3)

## Eliminated

## Evidence

- timestamp: 2026-11-28T13:10:00Z
  checked: go test -race -cpu=1 -count=30 -run TestPathClick ./internal/relay/ (go1.27.4)
  found: 9 failing subtests (7 departed, 2 revoked), 3 DATA RACE reports; every message is the pc-session leave line
  implication: both subtests are hit; the line is from pcServer's session, i.e. the preceding RelayPumpReadOnly test
- timestamp: 2026-11-28T13:12:00Z
  checked: race stack, server.go handleSession, hub.go Unsubscribe, server_test.go dialWS
  found: deferred hub.Unsubscribe logs after the client conn closes; dialWS cleanup closes the client, pcServer cleanup calls srv.Close which does not wait for hijacked conns
  implication: the handler goroutine outlives the test
- timestamp: 2026-11-28T13:20:00Z
  checked: fix applied, go test -race -cpu=1 -count=60 -run TestPathClick ./internal/relay/
  found: ok, 0 FAIL, 0 DATA RACE
  implication: hypothesis confirmed (before 9/30, after 0/60)

## Resolution

root_cause: pcServer (pathclick_test.go) cleanup did not wait for the websocket handler goroutines; httptest.Server.Close does not track hijacked conns, so handleSession's deferred Unsubscribe logged its leave line after the test ended, into the next test's process-wide log capture (and raced its bytes.Buffer).
fix: pcServer wraps the relay Server in a handler that counts in-flight requests on a sync.WaitGroup, and its cleanup Waits after closing the server, manager and pipes. Test-only; no product race (log.Printf is internally serialized; the race was the test reading its own bytes.Buffer while the leftover goroutine wrote it).
verification:
  repro_before_fix: 9 failing subtests / 30 runs, 3 DATA RACE reports (go test -race -cpu=1 -count=30 -run TestPathClick)
  after_fix_60x: 0 failures, 0 DATA RACE (go1.27.4, -race -cpu=1 -count=60 -run TestPathClick)
  after_fix_60x_pinned: ok on GOTOOLCHAIN=go1.26.11
  full_package: go test -race -count=1 ./internal/relay/ ok (229s), 0 FAIL, 0 DATA RACE
  commit: 6aaa2670
oracle_type: specified (the test asserts no log line after a refused click)
files_changed: [internal/relay/pathclick_test.go]
