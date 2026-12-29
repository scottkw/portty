---
phase: 27-signing-and-icloud-spike
plan: 05
subsystem: infra
tags: [icloud, keychain, vm, update, probe]

requires:
  - phase: 27-signing-and-icloud-spike (plan 04)
    provides: "The probe rehearsed in the VM and running on the home Mac"
provides:
  - "Key-value sync and synced Keychain items pass between the two real Macs, for app and daemon"
  - "The VM update from v2.1.0 keeps sessions and both permissions"
affects: [27-06, phase-32-icloud-sync]

requirements-completed: []
completed: 2026-12-29
---

# Phase 27 Plan 05: Two real Macs and the update test Summary

**All four sync checks between the owner's Macs passed within about 3 minutes, and an update to a build with the iCloud entitlements lost no session and no permission.**

## What was done
- Task 1: the owner installed the probe on the office Mac. App, daemon and command run there with both entitlements.
- Task 2 (2026-12-28): v2.1.0 to v2.9.0 in the VM; sessions, Screen Recording and Accessibility survived, no new prompt.
- Task 3: key-value and Keychain, app and daemon: PASS in both directions with echoed nonces, read on both Macs. Recheck: not needed.

## Deviations
- **The first probe copy didn't open on the office Mac.** Its build set no minimum macOS, so it needed the 27.3 of the Mac that built it. `build.sh` now sets and checks macOS 14; the copy was notarized again. The VM rehearsal could not find this, because the guest also runs 27.3.
- Step 7's command was first pasted without its quotes; repeated with them.
- The window was read about 10 minutes after the start, not 15: a pass with an echo is conclusive at any time, only a miss needs the wait.
- The iCloud switches were not asked for again after both stores had synced. The office Mac's macOS version is not recorded.

## Commits
- 992b0db5 (build for macOS 14), the docs commit with this file (results), and the VM commits of 2026-12-28

## Self-Check: PASSED
