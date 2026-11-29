---
phase: 23-audio-adaptive-quality-unlock-and-release
plan: 14
subsystem: release
tags: [real-mac, owner-session, rc, mover, desktop, audio, unlock, soak]
requires:
  - phase: 23-audio-adaptive-quality-unlock-and-release
    provides: 23-13 rc drafts and verified DMGs; 23-12 Phase 23 M-NN items; 23-11 scripts/desktop-soak.sh
provides:
  - 23-REALMAC-CHECKS.md with a RESULT= token in all 34 item rows (9 PASS, 3 PARTIAL, 0 FAIL, 22 DEFERRED)
  - TESTING.md Last run lines for every item on the sheet, VM evidence kept
  - libopus decision recorded as not needed (M-162 PASS)
affects: [23-15, 23-16]
requirements-completed: [DCTL-07, DESK-07, UNLK-01]
actuals:
  tokens: 12000
  tasks: 3
  commits: 1
plan_head_before: 17406ffb0a0856ac448049b4ed7fde3396fbd56a
plan_head_after: da132a0c
tech-stack:
  added: []
  patterns: []
key-files:
  created: [.planning/phases/23-audio-adaptive-quality-unlock-and-release/23-14-SUMMARY.md]
  modified: [.planning/phases/23-audio-adaptive-quality-unlock-and-release/23-REALMAC-CHECKS.md, TESTING.md]
key-decisions:
  - "The office-Mac one-hour soak (M-232, ROADMAP SC5) was waived by the owner; VM row H-03 stands as the soak evidence"
  - "libopus not needed: M-162 PASS on the office Mac's real output device"
  - "Soft text at rc.9 over the office link is designed adaptation to a relayed tailnet path (office hard NAT), not a defect; the office network fix is deferred by the owner"
  - "v2.0.0 published at 17406ffb with the owner's approval: \"Let's go ahead and publish v2.0.0\""
duration: one owner session, 2026-11-28 (rc.4 to rc.9)
completed: 2026-11-28
status: complete
---

# Phase 23 Plan 14: Owner real-Mac session Summary

The owner's real-Mac session took the office Mac from v1.2.x through nine release candidates to a published v2.0.0: the mover upgrade, sound, unlock and re-lock, zoom and pan, Spaces keys and native ultrawide capture all passed on the real Macs. The office-Mac soak was waived for the VM soak, and 22 rows stay deferred, most because they need someone at the office Mac.

`commits: 1` is measured from this run's ledger (`git rev-list --count 17406ffb..da132a0c`). The earlier 23-14 record commits made during the session were `d3bad5d4` (run sheet), `c8d17a47`, `b6c684c1`, `c3c42eb4`, `d987715a` and `6fa75eb9`; the soak script fix is `6fa75eb9` and `17406ffb`. This SUMMARY is committed after them.

## Commits

| Task | Commit | What |
|------|--------|------|
| 1 | `d3bad5d4` | Owner run sheet with criteria and the RustDesk remote notes |
| 2 | `c8d17a47`, `b6c684c1`, `c3c42eb4`, `d987715a`, `6fa75eb9` | Results recorded during the session (M-169, M-170, M-177, M-173, M-224, M-162, M-228, M-232) |
| 2, 3 | `da132a0c` | Remaining rows deferred, M-235..M-240 added, TESTING.md Last run lines, libopus not needed |

## rc history

| Build | What happened |
|-------|---------------|
| rc.1, rc.2 | Failed the pre-release mover safety check on the office Mac (could not install over v1.2) |
| rc.3 | Never built (test flake in the release run) |
| rc.4 | First install over v1.2 (pre-release mover fix `ffaaf917`): M-169 part 1 and M-170 PASS |
| rc.5 | Could not replace rc.4 (same-core defect; fix `72eb677f` shipped in rc.6) |
| rc.6 | rc to rc through the mover (M-177 PASS, rc.4 to rc.6); cursor fix (M-237) |
| rc.7 | Native ultrawide capture (M-238), drag-pan in View Only, viewer auto-reload after a host upgrade, one audio track after reconnect (M-239) |
| rc.8 | Edge auto-pan in Control when zoomed (M-235) |
| rc.9 | iPhone bar parity and landscape Unlock (M-240, not yet run) |
| v2.0.0 | Published at `17406ffb` with the owner's approval: "Let's go ahead and publish v2.0.0" |

## Rows

| Item | Result | One line |
|------|--------|----------|
| M-169 | PASS | Part 1 on rc.4: Gatekeeper Open, Replace, sessions kept ticking, home session reconnected, DMG and old app in the Trash |
| M-170 | PASS | Downloads prompt appeared during the rc.4 install, allowed, DMG in the Trash |
| M-162 | PASS | rc.6/rc.7 through the home Chrome viewer: "Sound works and lip sync is perfect", left tone came out left |
| M-177 | PASS | rc.4 to rc.6 through the mover: clock gaps "No", viewer came back on the same tab with sound (old page and echo until refresh, fixed in rc.7) |
| M-235 | PASS | "zoom works"; drag in View Only "It does"; edge auto-pan "Viewer slide works" (the owner's ask for pan in Control became edge auto-pan) |
| M-236 | PASS | "Working, including Ctrl-LeftArrow, Ctrl-RightArrow" |
| M-237 | PASS | "Local pointer is just a dot" |
| M-238 | PASS | rc.7: "Text is sharp and readable"; soft on rc.9 at quality step 3 over a relayed path (designed adaptation) |
| M-239 | PASS | rc.7: "No echo" |
| M-173 | PARTIAL | No Background service row, Chrome "working perfectly", sharp on rc.7; Safari first frame "Longer" than about 2 s |
| M-224 | PARTIAL | rc.6 unlock from Safari, re-lock 31 s after the viewers left; step 4 and the wrong try not run |
| M-228 | PARTIAL | rc.7 iPhone: Unmute works, no save-password offer, unlock works; box hidden in landscape (fix in rc.9, M-240) |
| M-232 | DEFERRED | Soak not run on the office Mac; owner waived it for VM H-03 |

Deferred, needs someone at the office Mac: M-225, M-174, M-233, M-234 (part 1; part 2 not run), M-179 (step 3; steps 1 and 2 not run), M-230.

Deferred, not run in this session: M-161 (numbers), M-176, M-178, M-231, M-229, M-175, M-226, M-227, M-223, M-240 (not yet run on rc.9), and the extras M-157, M-159, M-163, M-164, M-222.

Soak values: none from the office Mac. The evidence used instead is 23-VM-CHECKS.md H-03 (62 samples, one daemon pid, RSS ratio 1.036, footprint ratio 1.059, files 43 to 46, goroutines 65 to 71).

libopus outcome: not needed (M-162 PASS).

## Deviations from Plan

1. **M-232 soak waived by the owner.** The soak script exited before its first sample twice on the office Mac (a stalled download, then the daemon pid lookup dying under pipefail; fixed in `6fa75eb9` and `17406ffb`). Owner: "Go with the VM soak as proof and move on." VM row H-03 stands in for ROADMAP SC5's office-Mac soak, so 23-15's "M-177 and soak both PASS" gate was met by owner acceptance, not by an office-Mac PASS.
2. **libopus decision not needed.** M-162 passed, so Task 3 recorded the not-needed line and did not stop.
3. **Builds differ from the plan.** The plan named rc.1 and rc.2; the session ran rc.4 to rc.9 because rc.1 to rc.3 could not install. M-169 part 1 is recorded on rc.4 and M-177 on rc.4 to rc.6.
4. **Six items added mid-session.** M-235 to M-240 were written for the rc.5 to rc.9 fixes and recorded on the same sheet.
5. **Shell pids not read** in M-169 and M-177; the unbroken ticking clocks are the continuity evidence.

## Findings carried forward

- **Office hard NAT forces a relay.** Tailscale netcheck at the office shows MappingVariesByDestIP true, no IPv6 and no port mapping, so the path between the Macs is relayed and the picture adapts down (rc.9 at quality step 3: long_edge 1280, 15 fps, about 2.5 Mbps, slow 0). The office network fix is deferred by the owner.
- **Safari's first frame is slower than Chrome's** (M-173: "Longer" than about 2 s); not re-timed on rc.7.
- **Soak script pid-lookup bug**, fixed in `17406ffb`.
- **Flaky CI tests seen:** TestHandoffDesktop_SessionsAndLinkSurvive, TestQualityShaped_SlowViewerDoesNotStallOthers, and a setupTestServer cleanup gap.
- **Lesson:** rehearse the owner's steps in the VM before handing them to the owner (from rc.4 on, the install paths were rehearsed in the VM first as MV-rc4 and MV-rc6).
- **Follow-ups:** log the mover's detection decision (why it did or did not offer Replace), and fix the stale-result reader for pre-release versions.

## Known Stubs

None (docs only).

## Next

23-16 still owns M-171 and M-172 step 4 on the home Mac. The deferred rows above stay human_needed for a session with someone at the office Mac.

## Self-Check: PASSED

- 23-REALMAC-CHECKS.md: 34 item rows, each with exactly one RESULT= token (9 PASS, 3 PARTIAL, 0 FAIL, 22 DEFERRED)
- TESTING.md: Last run lines set for all 34 items (M-169 and M-170 were already current)
- `da132a0c` is an ancestor of HEAD
- `bash tests/check-brand.sh` and `bash tests/check-traceability-paths.sh` clean
