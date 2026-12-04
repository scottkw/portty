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
