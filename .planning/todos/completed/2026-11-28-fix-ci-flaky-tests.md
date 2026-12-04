---
created: 2026-11-28
title: Fix CI flaky tests (first item of the next milestone)
area: testing
resolves_phase: 24
severity: major
files:
  - internal/daemon (TestHandoffDesktop_SessionsAndLinkSurvive)
  - internal/desktop (TestQualityShaped_SlowViewerDoesNotStallOthers, TestWatchdog_RetryProbeFailKeepsLapse); internal/daemon (TestDesktopShareAPI_DisconnectViewer)
  - TestWatchdog_RetryProbeFailKeepsLapse
  - internal/relay/server_test.go (setupTestServer)
---

## Problem

The owner decided on 2026-11-28 that this is the first item of the next milestone. On 2026-11-28 CI failed at random on timing-sensitive tests and needed reruns, sometimes twice, even on docs-only PRs (#17):
- TestHandoffDesktop_SessionsAndLinkSurvive (internal/daemon): "link after the handoff differs"
- TestQualityShaped_SlowViewerDoesNotStallOthers (internal/desktop), under load
- TestWatchdog_RetryProbeFailKeepsLapse
- TestDesktopShareAPI_DisconnectViewer
- setupTestServer in internal/relay/server_test.go has the same gap fixed in pathclick_test.go (6aaa2670): httptest.Server.Close does not wait for websocket handler goroutines, so late log lines leak into the next test.

Already fixed that day: the PathClick log leak (6aaa2670), the TestDesktopProtocol_Rejects broken pipe and the grant-before-viewer-registered race (66b004a4).

## Solution

Reproduce each with `go test -race -cpu=1 -count=60 -run <name> ./<pkg>`. Fix root causes in test code: wait for goroutines, no fixed sleeps, eventually-style waits. Fix product races minimally and call them out. Done when each passes 60/60 locally and CI goes a week of runs without a flake rerun.

## Resolution

Resolved locally in Phase 24 plans 24-01 to 24-04 (CIFL-01). Fix commits: b106fb1a (product race), 7cd3ccb9, 9fa84ce0 (24-01, daemon); 5b60fa96, 44ef895e, b6f0c286 (24-02, desktop; b6f0c286 is a product fix); cb7fd6f9 (24-03, relay).

**Product race (internal/daemon/handoff.go, b106fb1a):** takeover commit installs the share server without startMu; the desktop poller started by serveOn could install a second one. That was the random "link after the handoff differs" in `TestHandoffDesktop_SessionsAndLinkSurvive`. Two more product races in the desktop state loop (b6f0c286: `restartSourceIf` in internal/desktop/manager.go, `watchdogStep` read order in internal/desktop/watchdog.go) started the capture twice when a join coincided with a state-loop tick; these were the CI-only `TestSurface_ResetOnCaptureStop` flake. The other named flakes were test-side: `TestDesktopShareAPI_DisconnectViewer` (event wait for the revoked guest to leave), `TestWatchdog_RetryProbeFailKeepsLapse` (one emit after the restarted source started), `TestQualityShaped_*` (judged against an A-alone control in the same run), and `setupTestServer` in internal/relay (websocket handlers joined in cleanup).

**Extra CI-only flakes and verdicts:**
- `TestShutdown_CaptureActiveClearedBeforeExit` ("directory not empty"): fixed (the test joins `/shutdown`'s desktop stop before TempDir cleanup), 24-01-SUMMARY.md.
- `TestSurface_ResetOnCaptureStop` ("3 sources built, want 2"): fixed, product race as above, 24-02-SUMMARY.md.
- `TestShare_ExitCleanupDropsRecord` (CI "share server still accepting"): not reproduced (200 and 100 runs clean, code shows no second listener; likely port reuse on a shared runner), no change, evidence in 24-01-SUMMARY.md.
- `TestHubSendPreview_NearCapNoKick` (CI "took 6.057s", "kicked: a=true"): not reproduced (60/60 at -cpu=1 and at default GOMAXPROCS), no change, evidence in 24-03-SUMMARY.md.

**Local evidence** (24-04-SUMMARY.md, merged tree, `-race`): each of TestHandoffDesktop_SessionsAndLinkSurvive, TestDesktopShareAPI_DisconnectViewer, TestQualityShaped_SlowViewerDoesNotStallOthers, TestWatchdog_RetryProbeFailKeepsLapse and the relay server test set passed 60/60 at -cpu=1, as did the other tests Phase 24 changed; Handoff passed 300/300 at default GOMAXPROCS and DisconnectViewer 150/150 at -cpu=1 under 24 busy loops. `go test -race -short ./...` and `cd frontend && pnpm test` (156 files, 2876 tests) passed in one clean run.

Still to come:
- The orchestrator runs three `build.yml` runs on the final pushed commit (the push run plus two reruns of a fully passed run); all three must pass on the first attempt.
- The one-week watch with no flake rerun continues through Phases 25 and 26 and is read at milestone close.
- "A docs-only PR no longer needs reruns" follows from these fixes: a docs-only PR runs the same `build.yml` suite as any change, and no CI path filter was added (out of scope). Those three green runs are its evidence.
