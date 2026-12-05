# Phase 24: CI Reliability - Context

**Gathered:** 2026-12-03
**Status:** Ready for planning

<domain>
## Phase Boundary

The tests that failed at random in CI during v2.0 pass every time, so a red CI run means a real fault (CIFL-01). The fixes go in test code, plus any real race in Portty itself that the investigation turns up. No new features.

In scope:
- TestHandoffDesktop_SessionsAndLinkSurvive (`internal/daemon/handoff_desktop_test.go:95`): "link after the handoff differs"
- TestDesktopShareAPI_DisconnectViewer (`internal/daemon/desktop_share_api_test.go:607`)
- TestQualityShaped_SlowViewerDoesNotStallOthers (`internal/desktop/loopback_shaped_test.go:435`): flaky under load
- TestWatchdog_RetryProbeFailKeepsLapse (`internal/desktop/watchdog_test.go:272`)
- setupTestServer (`internal/relay/server_test.go:24`): the same gap fixed for `pcServer` in 6aaa2670, where httptest.Server.Close does not wait for websocket handler goroutines, so late log lines leak into the next test's capture

Also in scope: any other test that fails during the 60-run reproductions or the three CI runs. Fix it the same way, or record it with evidence if it is out of reach.

</domain>

<decisions>
## Implementation Decisions

### Method
- Reproduce each test before changing it, with `GOTOOLCHAIN=go1.26.11 go test -race -cpu=1 -count=60 -run '^<Name>$' ./<pkg>/`. Also try the package's full test list under `-race`, because several of these flake only when other tests run alongside them.
- Fix the race at its root: wait for goroutines and handlers, use eventually-style waits on a condition (the package's existing `eventually`/`testutil.WaitFor` helpers), and own the shared state per test.
- Don't add fixed sleeps or raise timeouts to hide a race.
- A real product race found along the way is fixed minimally. It is named in the plan SUMMARY and the commit message, with a test that would have caught it.

### Done criteria
- Each named test passes 60/60 locally under the command above.
- The relay server tests pass 60/60 after the setupTestServer fix.
- The full Go suite under `-race` and the frontend vitest suite pass in one clean local run.
- `build.yml` passes three times in a row on the phase's final commit, with no rerun. Push the branch, then run `gh workflow run` or re-run the same commit's Build twice more.
- The todo `fix-ci-flaky-tests` moves to completed. The one-week no-rerun watch continues through Phases 25–26 and is read at milestone close.

### Decided autonomously
- [Scope] Q: "Run the 3x CI check on the milestone branch or on main?" → Selected: "On the milestone branch gsd/v2.1-host-shortcuts" — the branch merges at milestone end, and CI runs the same workflow either way
- [Method] Q: "One plan per test or one plan for all?" → Selected: "The planner decides; parallel plans per package are fine (daemon, desktop, relay touch disjoint test files)" — plan structure is cheap to change
- [Method] Q: "Use go1.26.11 locally?" → Selected: "Yes, GOTOOLCHAIN=go1.26.11" — the go.mod pin and toolchain_guard require it, and go1.27 fails the guard

### Claude's Discretion
How to restructure each test's synchronization, provided it waits on a real condition and keeps what the test is checking.

</decisions>

<code_context>
## Existing Code Insights

### Reusable Assets
- `internal/testutil.WaitFor` and the desktop package's `eventually(t, d, what, cond)` (`internal/desktop/loopback_test.go:399`): condition waits.
- 6aaa2670 (`internal/relay/pathclick_test.go` `pcServer`): counts running handlers and waits for them in cleanup. This is the pattern for setupTestServer.
- 66b004a4: earlier flake fixes in `internal/desktop` (oversized-frame broken pipe, grant-before-viewer-registered retry). These show the accepted style.

### Established Patterns
- Tests capture process-wide logs in places, so any goroutine outliving its test pollutes the next one. Cleanup must join goroutines.
- Fake clocks (`r.clk.Advance`) are used in desktop lease and watchdog tests. Flakes there usually come from real-time waits mixed with the fake clock.

### Integration Points
- CI: `.github/workflows/build.yml` (required check `build (portty, darwin/arm64, macos-latest)`), plus a second run of the same job on pull requests.
- TESTING.md standing rule: test files added or renamed go in its Section 2/4.

</code_context>

<specifics>
## Specific Ideas

Evidence from 2026-11-28: PR #17 (docs-only) failed CI on TestWatchdog_RetryProbeFailKeepsLapse, then on TestDesktopShareAPI_DisconnectViewer at rerun. rc.8's CI failed once on TestHandoffDesktop_SessionsAndLinkSurvive. rc.7's agent saw TestQualityShaped_SlowViewerDoesNotStallOthers fail under load.

</specifics>

<deferred>
## Deferred Ideas

None. The discussion stayed within the phase's scope.

</deferred>
