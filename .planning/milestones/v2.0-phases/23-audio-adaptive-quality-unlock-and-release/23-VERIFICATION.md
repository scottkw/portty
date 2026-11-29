---
phase: 23-audio-adaptive-quality-unlock-and-release
verified: 2026-11-29T02:42:19Z
status: human_needed
score: 4/5 must-haves verified
covered_files:
  - ".planning/phases/23-audio-adaptive-quality-unlock-and-release/23-01-PLAN.md"
  - ".planning/phases/23-audio-adaptive-quality-unlock-and-release/23-01-SUMMARY.md"
  - ".planning/phases/23-audio-adaptive-quality-unlock-and-release/23-02-PLAN.md"
  - ".planning/phases/23-audio-adaptive-quality-unlock-and-release/23-02-SUMMARY.md"
  - ".planning/phases/23-audio-adaptive-quality-unlock-and-release/23-03-PLAN.md"
  - ".planning/phases/23-audio-adaptive-quality-unlock-and-release/23-03-SUMMARY.md"
  - ".planning/phases/23-audio-adaptive-quality-unlock-and-release/23-04-PLAN.md"
  - ".planning/phases/23-audio-adaptive-quality-unlock-and-release/23-04-SUMMARY.md"
  - ".planning/phases/23-audio-adaptive-quality-unlock-and-release/23-05-PLAN.md"
  - ".planning/phases/23-audio-adaptive-quality-unlock-and-release/23-05-SUMMARY.md"
  - ".planning/phases/23-audio-adaptive-quality-unlock-and-release/23-06-PLAN.md"
  - ".planning/phases/23-audio-adaptive-quality-unlock-and-release/23-06-SUMMARY.md"
  - ".planning/phases/23-audio-adaptive-quality-unlock-and-release/23-07-PLAN.md"
  - ".planning/phases/23-audio-adaptive-quality-unlock-and-release/23-07-SUMMARY.md"
  - ".planning/phases/23-audio-adaptive-quality-unlock-and-release/23-08-PLAN.md"
  - ".planning/phases/23-audio-adaptive-quality-unlock-and-release/23-08-SUMMARY.md"
  - ".planning/phases/23-audio-adaptive-quality-unlock-and-release/23-09-PLAN.md"
  - ".planning/phases/23-audio-adaptive-quality-unlock-and-release/23-09-SUMMARY.md"
  - ".planning/phases/23-audio-adaptive-quality-unlock-and-release/23-10-PLAN.md"
  - ".planning/phases/23-audio-adaptive-quality-unlock-and-release/23-10-SUMMARY.md"
  - ".planning/phases/23-audio-adaptive-quality-unlock-and-release/23-11-PLAN.md"
  - ".planning/phases/23-audio-adaptive-quality-unlock-and-release/23-11-SUMMARY.md"
  - ".planning/phases/23-audio-adaptive-quality-unlock-and-release/23-12-PLAN.md"
  - ".planning/phases/23-audio-adaptive-quality-unlock-and-release/23-12-SUMMARY.md"
  - ".planning/phases/23-audio-adaptive-quality-unlock-and-release/23-13-PLAN.md"
  - ".planning/phases/23-audio-adaptive-quality-unlock-and-release/23-13-SUMMARY.md"
  - ".planning/phases/23-audio-adaptive-quality-unlock-and-release/23-14-PLAN.md"
  - ".planning/phases/23-audio-adaptive-quality-unlock-and-release/23-14-SUMMARY.md"
  - ".planning/phases/23-audio-adaptive-quality-unlock-and-release/23-15-PLAN.md"
  - ".planning/phases/23-audio-adaptive-quality-unlock-and-release/23-15-SUMMARY.md"
  - ".planning/phases/23-audio-adaptive-quality-unlock-and-release/23-16-PLAN.md"
  - ".planning/phases/23-audio-adaptive-quality-unlock-and-release/23-16-SUMMARY.md"
  - ".planning/phases/23-audio-adaptive-quality-unlock-and-release/23-REALMAC-CHECKS.md"
  - ".planning/phases/23-audio-adaptive-quality-unlock-and-release/23-RELEASE-CHECKS.md"
  - ".planning/phases/23-audio-adaptive-quality-unlock-and-release/23-VM-CHECKS.md"
  - ".planning/phases/23-audio-adaptive-quality-unlock-and-release/deferred-items.md"
  - "README.md"
  - "TESTING.md"
  - "frontend/src/components/DesktopControlBar.tsx"
  - "frontend/src/components/DesktopPhoneBars.tsx"
  - "frontend/src/components/DesktopSoundButton.tsx"
  - "frontend/src/components/DesktopUnlockPanel.tsx"
  - "frontend/src/components/DesktopView.tsx"
  - "frontend/src/lib/unlockSecret.ts"
  - "internal/desktop/audio.go"
  - "internal/desktop/guest_viewer.go"
  - "internal/desktop/input.go"
  - "internal/desktop/manager.go"
  - "internal/desktop/peer.go"
  - "internal/desktop/quality.go"
  - "internal/desktop/relock.go"
  - "internal/desktop/still.go"
  - "internal/desktop/unlock.go"
  - "internal/screencap/audio.go"
  - "internal/screencap/audio_darwin.go"
  - "internal/screencap/audio_darwin.m"
  - "internal/screencap/unlock_darwin.go"
  - "internal/screencap/unlock_darwin.m"
  - "scripts/desktop-soak.sh"
covered_digest: "v4:sha256:026a42695fadb5e4320df45373eeb1a0d167d9ae38f44083435070d3352900e2"
behavior_unverified: 1
overrides_applied: 1
overrides:
  - must_have: "A one-hour desktop soak on the office Mac ends with no crash, leak or stuck state (ROADMAP SC5, second clause)"
    reason: "The soak script exited before its first sample twice on the office Mac (stalled download, then a pipefail kill in the daemon-pid lookup; fixed in 6fa75eb9 and 17406ffb). The owner then waived the office run and accepted VM row H-03 (62 one-minute samples, one daemon pid, viewer connected, motion cycles, RSS ratio 1.036, footprint ratio 1.059, files 43-46, goroutines 65-71, no WARN or ERROR) as the soak evidence. Recorded verbatim in 23-REALMAC-CHECKS.md M-232 and 23-15-SUMMARY.md. The office-Mac clause stays unproven on real hardware."
    accepted_by: "project owner, 23-14 session (\"Go with the VM soak as proof and move on.\")"
    accepted_at: "2026-11-28"
behavior_unverified_items:
  - truth: "SC4 install paths: an installed v1.2.x copy updates to v2.0 through the universal name, and a Phase 18 build updates through self-install"
    test: "On the home Mac (still on v1.2.x) run M-93 step 3 and M-172 step 4: the update banner offers v2.0.0, the universal DMG verifies and is revealed, it installs; then M-171 (Put Back). For self-install, let the office Mac's rc.9 (a Phase 18-era self-installing build) take v2.0.0 through its own updater, or run VM rows V-01 and V-02"
    expected: "v1.2.x finds v2.0.0 by the universal asset name, verifies and reveals it, and the install keeps sessions; a self-installing build downloads, verifies and installs v2.0.0 with sessions kept and no extra dialog"
    why_human: "R-21 proves the published assets, names, checksums, signatures and that Checker.Latest picks the universal DMG from the real releases/latest JSON, but no installed copy has ever updated from the published release. V-01, V-02, M-93 step 3 and M-172 step 4 were not run; the real-Mac installs in 23-14 were manual DMG opens through the mover (v1.2.x to rc.4, rc.4 to rc.6), not updater-found updates"
human_verification:
  - test: "SC4: M-93 step 3, M-172 step 4 and M-171 on the home Mac's installed v1.2.x (needs v1.2.x, so must run before the home Mac is moved)"
    expected: "v1.2.x offers v2.0.0 with one banner and one notification, reveals the verified universal DMG, the install keeps sessions; Put Back state recorded"
    why_human: "Needs the owner at the home Mac with its installed v1.2.x; not run (23-16)"
  - test: "SC4: a Phase 18-era build self-installs v2.0.0 (V-02 in a VM, or the office Mac's rc.9 taking v2.0.0 through its own updater)"
    expected: "Download, verify and self-install with sessions kept; then About reads 2.0.0"
    why_human: "Not run. The office Mac still runs v2.0.0-rc.9, not v2.0.0; moving it through its updater would both close this item and put the shipped build on the target Mac"
  - test: "M-240 iPhone bar on rc.9 (or v2.0.0): Clipboard, View Only/Control, Swap; Unlock box fully above the keyboard in landscape; wrong-password line; unlock works"
    expected: "Every item works with 44 pt targets; password field and Unlock button visible in landscape with the keyboard up"
    why_human: "Not run; rc.9 carries the fix for M-228's landscape failure and no device has shown it"
  - test: "Physical-presence items on the office Mac: M-225 (Caps Lock at the lock screen), M-234 part 1 (which key reveals the field), M-174 (battery and display sleep), M-230 (switch audio output), M-233 (heavy load, tailscaled), M-179 step 3 (grants off and on), M-163 and M-222 (extras)"
    expected: "As written in TESTING.md Section 5 and 23-REALMAC-CHECKS.md"
    why_human: "Need someone at the office Mac's own keyboard, power, audio ports or grant switches; a failure there cannot be recovered from home"
  - test: "Remote items not run in the 23-14 session: M-161 (encoder readback, ceiling, CPU), M-226 (sharp when still, smooth scroll, weak link and recovery on real Macs), M-227 (two viewers, only the slow one told slow), M-229 (Chrome transport-cc, packets, Save password bubble), M-223 and M-224 step 4 (re-lock under a busy frontmost app), M-224 wrong try, M-176, M-178, M-231, M-175, M-179 steps 1-2, M-234 part 2, and the extras M-157, M-159, M-164"
    expected: "As written in TESTING.md Section 5"
    why_human: "Real-Mac observation of the adaptive ladder recovering, the two-viewer slow chip, Chrome behaviour and appearance; VM rows cover the logic but not the real link or display"
  - test: "Open items on rows recorded PARTIAL: M-173 Safari first frame (\"Longer\" than about 2 s, not re-timed on rc.7), M-228 Home Screen launch"
    expected: "Safari first frame within about 2 s on a direct path; Home Screen icon opens the viewer"
    why_human: "Real browser timing on the real path (the office path is currently relayed: hard NAT)"
audit_acknowledged:
  milestone: v2.0
  at: 2026-11-28
  status: human_needed
---

# Phase 23: Audio, Adaptive Quality, Unlock and Release Verification Report

**Phase Goal:** Viewers hear the shared Mac, and the picture adapts to what is on screen and to the network. Remote unlock either ships, if Phase 17 proved it, or is cut and documented. Hardening on real Macs shows v2.0 is safe to leave running unattended, and v2.0 ships through the Phase 18.1 release pipeline after a v2.0.0-rc.1 dry run.
**Verified:** 2026-11-29T02:42:19Z
**Status:** human_needed
**Re-verification:** No, initial verification

## Goal Achievement

v2.0.0 is published (R-21: Release run 46215378609 success, not draft, not prerelease, `releases/latest`, both DMGs verify, `Checker.Latest` picks the universal DMG). The tagged commit `17406ffb` has code identical to rc.9 (`ce1b5449`) apart from README.md and `scripts/desktop-soak.sh`, and HEAD `1e6b9aa3` differs from the tag outside `.planning` only in TESTING.md, so the code verified here is the code that shipped. Build and Release on `17406ffb` both concluded success (`gh run list --commit 17406ffb`).

Audio, adaptive quality and unlock exist, are substantive, are wired from the daemon through the WebRTC peer to the browser, pass their targeted tests at HEAD, and are proven in VM rows and partly on the real office Mac. Remote unlock took the "feasible" branch and shipped. Two parts of the goal are not proven on real hardware: the office-Mac soak (owner-waived, VM H-03 stands in; recorded as an override) and SC4's install paths from an installed v1.2.x and from a Phase 18 build (never run). I found no missing, stubbed or broken implementation, so this is `human_needed`, not `gaps_found`.

### Observable Truths

| # | Truth | Status | Evidence |
|---|-------|--------|----------|
| 1 | SC1 (DCTL-07): a viewer hears the shared Mac's audio with the picture; audio starts muted, one tap or click to unmute | ✓ VERIFIED | Daemon: one Opus track per viewer, `opusCapability` stereo with `stereo=1;sprop-stereo=1` (`internal/desktop/audio.go:23-28`), registered and added in `peer.go:96,165`; capture and AudioConverter Opus in `internal/screencap/audio_darwin.m`; audio failure is a state, not an outage (`manager.go:135,357`). Browser: `DesktopSoundButton.tsx` starts from `video.muted`, mounted in `DesktopControlBar.tsx` and `DesktopPhoneBars.tsx`; `DesktopView.tsx:470,603-604,904` forces the `muted` attribute on every load. Tests at HEAD: `TestAudio_TracerLoopback`, `TestAudio_AnswerFmtp`, `TestAudio_FailureIsStateNotOutage`, `TestAudio_SilenceIsNotAStall` ok; vitest DesktopSoundButton (12), DesktopView.sound (25) passed. VM A-01 (left-only tone, left RMS ≥ 3x right, opus 2 ch), A-03/A-03r2, T-01 (WKWebView tab plays after reconnect) PASS; A-02 PARTIAL (Chrome half unread). Real Mac: M-162 PASS ("Sound works and lip sync is perfect", left came out left), M-239 PASS (one track after reconnect, no echo). libopus not needed |
| 2 | SC2 (DESK-07): sharp when still, smooth while moving, adapts as the network worsens or improves without stalling other viewers | ✓ VERIFIED | `quality.go` (784 lines: GCC/TWCC estimate, minimum of non-slow viewers with hysteresis, bitrate→fps→resolution ladder via encoder rebuild, slow set), `still.go` (refine after quiet, idle refresh). Tests at HEAD: `TestQuality_SlowViewerIsLeftOutOfTheMinimum`, `CleanViewerNotSlowBesideASlowOne`, `ConstrainedLinkStepsTheLadderDown`, `CleanViewerClimbsBackFromTheFloor`, `TestStill_*` ok. VM: Q-02/Q-02r/Q-02r2 (adapts down on a shaped link), Q-03 (two viewers, the clean one unaffected), Q-04 (still detected about 1 s), Q-03-lone4 (ladder returns to step 0) PASS. Real Mac: M-238 PASS on rc.7 (3440x1440 native, "Text is sharp and readable"); on rc.9 it adapted down to step 3 on the relayed office path, the designed behaviour. Known limit, not an SC condition: the slow chip arrives 15-18 s after a link degrades (Q-03r5 FAIL against the 3-10 s design aim) and can drop out mid-slow; the other viewer was never marked slow or stalled. Real-Mac recovery and two-viewer checks (M-226, M-227) are deferred |
| 3 | SC3 (UNLK-01): feasible branch: own-account viewer unlocks a locked, logged-in Mac by typing the password; password never stored or logged; click-to-share guests never get unlock | ✓ VERIFIED (with accepted deviations) | Binary type byte 0x01 only (`unlock.go:37`, routed from `input.go:311-314`), bytes copied into a `secretBytes` whose String/GoString/Format/MarshalJSON/LogValue all print `redacted` (`unlock.go:69-83`), zeroed after use; `!v.unlockCap` drops the message and counts `unlock_forbidden` (`unlock.go:223`); `unlockCap: true` only on the own-account viewer (`manager.go:744`), the guest viewer (`guest_viewer.go:172-174`) never sets it and its hello carries no `unlock` cap. Rate limit, 15-minute pause after 3 failures, re-lock after the last own-account viewer leaves with lost-chord retry (`relock.go`). Tests at HEAD: `TestUnlock_GuestNeverUnlocks`, `TestUnlock_RateLimited`, `TestUnlock_ThreeFailuresPause`, `TestUnlockRedact_*`, `TestRelock_Tracer`, `TestRelock_LostChordIsRetriedNotClaimed`, `TestRelock_RestartResumes`, `TestRelock_LockWithAViewerBackIsNotClaimed` ok; vitest DesktopUnlockPanel (34), unlockSecret (4) passed. VM U-02..U-06, U-08 (guest sees Locked chip, no password field), U-09..U-12, U-03r (13 of 13), RL-02 (lost chord re-posted, `relocked` only after a locked read) PASS. Real Mac: M-224 PARTIAL (unlock from Safari, re-lock 31 s after leave, no password or length in audit), M-228 PARTIAL (iPhone unlock works, no save-password offer). Accepted deviations: U-01 FAIL (no wake key reveals the field; the first typed character does, retry is the safety net); P-01 FAIL (Chrome offers Save password?; nothing is saved unless clicked; accepted as a known limit and documented in README line 61) |
| 4 | SC4: v2.0.0-rc.1 draft runs the 18.1 pipeline end to end and both DMGs verify, then v2.0 ships; an installed v1.2.x updates through the universal name and a Phase 18 build through self-install | ⚠️ PRESENT_BEHAVIOR_UNVERIFIED | Release half met: R-00 gates, R-01..R-07 (rc.1 draft, prerelease, three assets, checksums, TestRealDMG both DMGs, verify-bundle --notarized, designated requirement equal to v1.2's) PASS; R-12..R-20 for rc.2..rc.9 PASS (R-14 rc.3 FAIL, test flake, superseded); R-21 v2.0.0 published PASS. Install half not run: V-01, V-02, M-93 step 3, M-172 step 4, M-171. The real-Mac installs (M-169 v1.2.x to rc.4, M-177 rc.4 to rc.6) were manual DMG opens through the pre-release mover, not updater-found updates. Deviations: rc.1 and rc.2 could not install on the office Mac (mover fix in rc.4); v2.0.0 tag pushed by Claude on the owner's explicit approval against the plan's rule; tagged on the milestone branch, not main |
| 5 | SC5 (DESK-03, final hardening): on a real Mac a two-build upgrade with a live viewer and live sessions keeps every session and brings the viewer back by itself; a one-hour office-Mac soak ends with no crash, leak or stuck state | PASSED (override) | Upgrade half, real Mac: M-177 PASS, rc.4 to rc.6 through the mover, clocks unbroken ("No" gaps), viewer came back by itself on the same tab with sound. Deviations: shell pids not read (unbroken clocks are the evidence); the viewer ran the old page and played a doubled sound until a refresh, both fixed in rc.7 (M-239 PASS) but the rc to rc upgrade was not repeated on rc.7 or later. VM rehearsal H-01 (pids kept, 2 sessions moved in 165 ms, history intact, viewer back in 5-6 s without reload, audio back without a new Unmute) and H-02 (re-lock armed across the upgrade) PASS. Soak half: M-232 DEFERRED on the office Mac; owner waived it: "Go with the VM soak as proof and move on." Override: VM H-03 PASS (62 samples, one daemon pid 64837, streaming, 1 viewer and audio ok in every sample, RSS ratio 1.036, footprint 1.059, files 43-46, goroutines 65-71, CPU ≤ 10.7 %, no WARN/ERROR). The office-Mac clause is unproven on real hardware |

**Score:** 4/5 truths verified (1 present, behavior-unverified; 1 of the 4 by owner override)

Tally against the five ROADMAP success criteria: met 2 (SC1, SC2), met with deviation 2 (SC3 with the accepted U-01 and P-01 limits; SC5 with the owner-waived office soak and an upgrade proven on rc.4 to rc.6 only), human_needed 1 (SC4's install paths).

### Required Artifacts

| Artifact | Expected | Status | Details |
|----------|----------|--------|---------|
| `internal/screencap/audio_darwin.{go,m}`, `audio.go` | Same-SCStream audio, AudioConverter Opus stereo | VERIFIED | 287-line Objective-C path; M-162 real device |
| `internal/desktop/audio.go`, `peer.go` | Opus track per viewer, stereo fmtp, audio watchdog | VERIFIED | Wired into every own-account and guest PeerConnection |
| `internal/desktop/quality.go`, `still.go` | Adaptive controller, ladder, slow set, refine when still | VERIFIED | Stats route exposes `quality.*`, read by VM rows and the soak sampler |
| `internal/desktop/unlock.go`, `internal/screencap/unlock_darwin.{go,m}` | Binary unlock, redaction, throttle, wake/type/check/retry | VERIFIED | Only reached from `input.go` binary branch |
| `internal/desktop/relock.go` | Fail-secure re-lock, lost-chord retry, survives restart | VERIFIED | RL-02 and H-02 in the VM; M-224 on the real Mac |
| `frontend/src/components/DesktopSoundButton.tsx` | Muted start, Unmute/Mute | VERIFIED | Mounted in control bar and phone bars |
| `frontend/src/components/DesktopUnlockPanel.tsx`, `frontend/src/lib/unlockSecret.ts` | Unlock This Mac panel, uncontrolled password field | VERIFIED | Mounted from `DesktopView.tsx` |
| `scripts/desktop-soak.sh` | 60 s soak sampler | VERIFIED (script fixed after two office failures) | Ran in VM H-03; never completed on the office Mac |
| README.md | Sound, unlock, its limits, Chrome bubble | VERIFIED | Lines 36, 42, 61, 63 |
| TESTING.md | Phase 23 suite note, traceability rows, M-NN items | VERIFIED | Last run lines for all 34 sheet items; `check-traceability-paths.sh` OK 368 paths |

### Key Link Verification

| From | To | Via | Status | Details |
|------|----|-----|--------|---------|
| Capture audio | viewer's Opus track | `audioOut` writes RTP to `viewer.audio` | WIRED | VM A-01 left/right RMS; M-162 |
| Sound button click | video element | `video.muted = false; play()` inside the click | WIRED | T-01, M-162, M-228 |
| TWCC feedback | encoder bitrate and ladder | GCC estimate → `quality.go` decide → `Source.Rebuild` | WIRED | Q-02, Q-03-lone4, M-238 |
| Unlock panel submit | daemon unlock | input data channel binary 0x01 → `handleUnlockBytes` → `runUnlock` | WIRED | U-02, M-224, M-228 |
| Guest viewer | unlock | `unlockCap` false → `unlock_forbidden` | WIRED (refusal) | `TestUnlock_GuestNeverUnlocks`, U-08 |
| Last own-account leave | re-lock chord and audit | `relock.go` grace, confirm read, retry | WIRED | RL-02, H-02, M-224 |
| Release tag | published DMGs | `.github/workflows/release.yml` (Phase 18.1) | WIRED | R-01..R-21 |
| Published release | installed copies | updater `Checker.Latest` on `releases/latest` | PARTIAL | Checker reads the real JSON (R-21); no installed copy has updated from it |

### Data-Flow Trace (Level 4)

| Artifact | Data Variable | Source | Produces Real Data | Status |
|----------|---------------|--------|--------------------|--------|
| Debug read-out / stats | `quality.target_bps`, `step`, `slow` | controller state per tick | Yes (H-03 CSV: step 0/1/2/3 moved with load) | FLOWING |
| Sound | audio RTP | SCStream audio → Opus | Yes (M-162 by ear; H-01 packets rising about 50/s) | FLOWING |
| Unlock panel state | `msgUnlock` | `unlockTell` / `sendUnlock` | Yes (U-02 `Unlocking…` then `Mac unlocked.`) | FLOWING |
| Guest Locked chip | lock state | `Locked()` → join message | Yes (U-08) | FLOWING |

### Behavioral Spot-Checks

| Behavior | Command | Result | Status |
|----------|---------|--------|--------|
| Go vet | `GOTOOLCHAIN=go1.26.11 go vet ./...` | exit 0 | PASS |
| Traceability paths | `bash tests/check-traceability-paths.sh` | `OK: 368 traceability paths exist`, exit 0 | PASS |
| Brand gate | `bash tests/check-brand.sh` | `OK: brand gate clean`, exit 0 | PASS |
| Frontend typecheck | `pnpm --dir frontend exec tsc --noEmit` | exit 0, no output | PASS |
| Audio, quality, still, unlock, relock (targeted) | `go test -count=1 -run 'TestUnlock_GuestNeverUnlocks\|TestUnlock_ThreeFailuresPause\|TestUnlock_RateLimited\|TestUnlockRedact_\|TestAudio_SilenceIsNotAStall\|TestAudio_FailureIsStateNotOutage\|TestAudio_TracerLoopback\|TestAudio_AnswerFmtp\|TestQuality_SlowViewerIsLeftOutOfTheMinimum\|TestQuality_CleanViewerNotSlowBesideASlowOne\|TestQuality_ConstrainedLinkStepsTheLadderDown\|TestQuality_CleanViewerClimbsBackFromTheFloor\|TestStill_\|TestRelock_Tracer\|TestRelock_LostChordIsRetriedNotClaimed\|TestRelock_RestartResumes\|TestRelock_LockWithAViewerBackIsNotClaimed' ./internal/desktop` | ok (10.1 s) | PASS |
| Frontend (one file per run) | `vitest run` DesktopSoundButton (12), DesktopView.sound (25), DesktopUnlockPanel (34), unlockSecret (4) | all passed | PASS |
| CI on the release commit | `gh run list --commit 17406ffb...` | Build success, Release success | PASS |
| Code drift since the tag | `git diff --stat 17406ffb HEAD -- . ':!.planning'` | TESTING.md only | PASS |

Full suites were not re-run (CI green on `17406ffb`). Nothing was run that starts Portty, captures the screen, plays audio, posts input or contacts tailscaled or a 100.x address; no VM was touched.

### Probe Execution

SKIPPED: the phase's probes are the Tart VM rig (`rig/p23-rig.sh`) that runs only inside the guests, and the release rows run against GitHub and scratch mounts. Results read from 23-VM-CHECKS.md (with `evidence/`) and 23-RELEASE-CHECKS.md; not re-run.

### Requirements Coverage

| Requirement | Source Plans | Description | Status | Evidence |
|-------------|--------------|-------------|--------|----------|
| DCTL-07 | 23-01, 06, 08, 09, 12, 14, 15, 16 | Viewer hears the Mac; starts muted with tap to unmute | SATISFIED (real Mac M-162, M-239); M-229, M-230, M-231 deferred | Truth 1 |
| DESK-07 | 23-02, 03, 08, 09, 12, 14, 15, 16 | Sharp when still, smooth when moving, adapts to the network | SATISFIED in code, VM and M-238; M-161, M-226, M-227 deferred; slow-chip timing a known limit | Truth 2 |
| UNLK-01 | 23-04, 05, 07, 08, 10, 12, 14, 15, 16 | Own-account unlock of a locked, logged-in Mac | SATISFIED, shipped in v2.0.0 (VM U-rows, RL-02; real Mac M-224, M-228 PARTIAL with unlock working); M-223, M-225, M-234, M-240 deferred | Truth 3 |
| REL-01 (run only) | 23-13, 15, 16 | v2.0 ships on the Phase 18.1 pipeline | Release SATISFIED (R-21); upgrade from installed copies NEEDS HUMAN | Truth 4 |
| DESK-03 (final hardening) | 23-11, 14 | Viewer and sessions survive an upgrade; soak | Upgrade SATISFIED on real Mac (M-177); soak by owner override (VM H-03) | Truth 5 |

All three Phase 23 IDs appear in plan frontmatter and map to Phase 23 in REQUIREMENTS.md; no orphaned requirements. REQUIREMENTS.md already marks them `[x]` Complete with the deferred items named in the traceability table, which matches what the evidence shows.

### Anti-Patterns Found

| File | Line | Pattern | Severity | Impact |
|------|------|---------|----------|--------|
| Phase 23 source files (13 checked) | - | TBD, FIXME, XXX, TODO, HACK | none found | - |
| `.planning/phases/23-*/` | - | No 23-REVIEW.md, 23-SECURITY.md or 23-UAT.md | Warning | The phase adds remote password entry and keystroke injection at the lock screen, and the project's constraints call remote write access powerful. Phase 22 ran code review and `/gsd-secure-phase`; Phase 23 has neither on record. The redaction, guest refusal and throttle have tests, but no threat register was written |
| `TESTING.md` | 40 | Phase 23 suite note says M-224..M-234 "owner-run, none run yet" | Info | Stale after 23-14 (M-224, M-228 PARTIAL; several PASS). The per-item Last run lines are current |
| `deferred-items.md` | - | RTP sequence restart fix (M-221) | Info | Resolved in code, browser-video PASS in the VM; real-Mac browser check still open per TESTING.md |
| Office Mac | - | Runs v2.0.0-rc.9, not v2.0.0 | Info | Code is identical apart from README.md and the soak script, so behaviour is the same; the shipped build itself has not run on the target Mac. Moving it through rc.9's updater would also give SC4 its first self-install evidence |

### Gate Results Recorded

- VM rows (23-VM-CHECKS.md): PASS for S-00, A-01, A-03, A-03r2, Q-02, Q-02r, Q-02r2, Q-03, Q-03-lone4, Q-04, T-01, U-02..U-06, U-08..U-12, U-03r, U-04r, U-10r, U-12r, EW-01r, RL-02, RL-02c, H-00..H-03. PARTIAL: A-02, Q-01, U-07, Z-01, EW-01, Q-03-lone3, Q-03r5-light. FAIL: U-01 (accepted, wake key), P-01 (accepted, Chrome bubble), Q-03-lone2 and Q-03r4 (superseded by later fixes and Q-03-lone4), Q-03r5 (slow-chip timing, known limit), RL-01r (fixed, RL-02 PASS). NOT-RUN: RL-01.
- Real-Mac sheet (23-REALMAC-CHECKS.md): 34 rows; 9 PASS (M-169, M-170, M-162, M-177, M-235..M-239), 3 PARTIAL (M-173, M-224, M-228), 0 FAIL, 22 DEFERRED. The office Mac went v1.2.x to rc.4 to rc.6 to rc.7 to rc.9; it was not moved to v2.0.0.
- Release rows (23-RELEASE-CHECKS.md): R-00..R-13, R-15..R-21 PASS; R-14 (rc.3) FAIL, superseded.
- Owner decisions: libopus not needed; office soak waived for VM H-03; publish v2.0.0 at `17406ffb`; office network (hard NAT, relayed path) fix deferred.

### Human Verification Required

See the `human_verification` list in the frontmatter. In short:

1. **Home Mac, needs v1.2.x (must run before that Mac is upgraded):** M-93 step 3, M-172 step 4, M-171. These are the only real-hardware proof that an installed v1.2.x updates to v2.0 through the universal name (SC4).
2. **Self-install to v2.0.0:** V-02 in a VM, or the office Mac's rc.9 taking v2.0.0 through its own updater. The office Mac still runs rc.9.
3. **M-240** (iPhone bar parity and landscape Unlock on rc.9): not run.
4. **Physical presence at the office Mac:** M-225, M-234 part 1, M-174, M-230, M-233, M-179 step 3, and the extras M-163 and M-222.
5. **Remote items not reached in the 23-14 session:** M-161, M-226, M-227, M-229, M-223 and M-224 step 4 and wrong try, M-176, M-178, M-231, M-175, M-179 steps 1-2, M-234 part 2, and the extras M-157, M-159, M-164.
6. **Open parts of PARTIAL rows:** M-173 Safari first frame timing, M-228 Home Screen launch.

The office-Mac one-hour soak (M-232) is not listed as a human item because the owner waived it; it stays DEFERRED in TESTING.md, and running it on v2.0.0 with the fixed script would turn the override into real evidence.

### Gaps Summary

No gaps that block the goal in code. Every artifact for DCTL-07, DESK-07 and UNLK-01 exists, is substantive, is wired, passes its targeted tests at HEAD, and v2.0.0 shipped through the 18.1 pipeline. What remains is evidence code checks cannot give:

- **SC4 install paths** (behavior-unverified): no installed v1.2.x or Phase 18-era copy has updated from the published v2.0.0. This is the one success criterion not met by evidence or override.
- **SC5 office soak**: owner-waived, VM H-03 stands in (override). The real-Mac rc to rc upgrade passed on rc.4 to rc.6, with a stale page and echo that rc.7 fixed but no later rc to rc upgrade has re-run.
- **22 deferred real-Mac rows**, most needing physical presence, plus M-240 not run on rc.9.
- **Process gap (Warning):** no code review or security verification is on record for a phase that ships remote unlock.

---

_Verified: 2026-11-29T02:42:19Z_
_Verifier: Claude (gsd-verifier)_
