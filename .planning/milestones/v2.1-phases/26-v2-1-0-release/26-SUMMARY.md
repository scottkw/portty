---
phase: 26-v2-1-0-release
plan: none (release phase run from the ROADMAP notes; no PLAN.md files)
subsystem: release
tags: [release, vm-check, send-keys, symbolichotkeys, updater, ci-flake]
status: complete
one-liner: "v2.1.0 published as the Latest release after VM proof of Mac-reported Send Keys chords on three viewer surfaces, a v2.0.1-to-v2.1.0 self-update with sessions intact, and one CI flake fixed without a rerun"

requires:
  - phase: 25
    provides: "Mac-reported shortcuts on the hello and rights messages, and the Send Keys menu that uses them"
  - phase: 24
    provides: "the CI flake fixes, whose one-week no-rerun watch this phase's runs add to"
provides:
  - "v2.1.0 GitHub release (Latest, published 2026-12-05T16:49:43Z), both DMG names signed, notarized and stapled"
  - "docs/releases/v2.1.0.md and the README Send Keys pass (4f033575), read and approved by the owner"
  - "VM evidence for M-241..M-244, the read latency and IN-02"
  - "CIFL-01 follow-up: TestHandoff_RefusesPIDMismatch and TestHandoffFault_EveryStep wait for the old side before their fd check (8300155f)"

tech-stack:
  added: []
  patterns: []

key-files:
  created:
    - .planning/phases/26-v2-1-0-release/26-VM-CHECK.md
    - .planning/phases/26-v2-1-0-release/26-CI-FLAKE.md
    - .planning/phases/26-v2-1-0-release/26-RC1-INSTALL-CHECK.md
    - .planning/phases/26-v2-1-0-release/26-VM-BROWSER-CHECK.md
    - .planning/phases/26-v2-1-0-release/26-UPDATER-CHECK.md
    - docs/releases/v2.1.0.md
  modified:
    - internal/daemon/handoff_test.go
    - README.md
    - TESTING.md

key-decisions:
  - "Owner waiver of SC2: the owner's office-Mac check was replaced by the VM browser and emulated-iPhone checks at the owner's request (\"Can't you do this with the VMs?\"). A real iPhone or office-Mac run stays an optional follow-up"
  - "IN-02 (F-keys and keypad keys posted without Fn/NumericPad) is real but latent: no Send Keys item uses such a key, so it does not block v2.1.0 and is carried to the next milestone"
  - "The rc.1 tag-run flake was fixed in the test (wait on a condition, no sleep, no longer timeout), not rerun"
  - "TestGetSessionStyledTailLines_UnstrippedQueryNeverHangs failed once locally under host load ~350 and is left unchanged (raising its wall-clock guard would hide the hang it checks)"

patterns-established:
  - "Stop the Portty GUI before booting out its daemon, or the GUI starts a new daemon"
  - "Remap symbolic hot keys with typed values (defaults export, plutil -replace -json, defaults import, activateSettings -u). The old -dict-add string syntax stores strings and WindowServer ignores them"

requirements-completed: [REL-02]

completed: 2026-12-05
---

# Phase 26: v2.1.0 Release Summary

v2.1.0 is the Latest GitHub release (https://github.com/scottkw/portty/releases/tag/v2.1.0, published 2026-12-05T16:49:43Z, tag on `28489bb2`). Its notes on GitHub match `docs/releases/v2.1.0.md`.

## What happened, in order

1. **VM check on a scratch v2.1 build of `e837c178`** (`26-VM-CHECK.md`, 2026-12-04). The VM's real `com.apple.symbolichotkeys` matched the defaults table and fixtures, so no code change was needed. In the Portty app's Desktop tab, M-244 parts 1 and 2 (v2.0.1 Mac, and a v2.1 Mac with defaults) passed, as did M-241 (Spaces remapped to Ctrl+Cmd+Arrow: hints ⌃⌘← and ⌃⌘→ shown and the Space switches), M-242 (a change shows at the next connect, same daemon pid) and M-243 (Spotlight off reads "Turned off on this Mac" and sends nothing). The read latency passed indirectly: six fresh connects, each inside the 500 ms wait. IN-02 failed as a latent issue: F11 posted without Fn does not fire Show Desktop.
2. **v2.1.0-rc.1 tagged on `dc5797cf`.** The Release workflow passed. The tag's Build run 47413153337 failed once in `TestHandoff_RefusesPIDMismatch` (`26-CI-FLAKE.md`): the test read `/dev/fd` while the old side still held a short-lived dup of `daemon.lock`. There is no product leak. The fix is test-only (`8300155f`, `waitOldHandoffEnded`), and it passed 60/60 locally. Build 47470829047 on the fix passed on attempt 1. The failed run was not rerun.
3. **rc.1 install as the owner would do it** (`26-RC1-INSTALL-CHECK.md`, `portty-test-2`). Gatekeeper, then Open, then Replace, then the Downloads-access prompt. The DMG replaced a running v2.0.1 and the session kept all 300 history lines. One environment-specific point came up: that VM never had a Screen Recording grant for the release-signed app, so it reports `needs_permission`.
4. **Release notes and README** (`4f033575`). The owner read and approved both and said "publish v2.1.0".
5. **M-241 in the browser and emulated-iPhone viewers on the rc.1 release DMG** (`26-VM-BROWSER-CHECK.md`). Chrome 158 and Chrome iPhone emulation (390×844, touch) both showed ⌃⌘← and ⌃⌘→, and both switched office's Space 1→4→1 from the bottom bar and the key row. Office's release-signed Screen Recording and Accessibility grants survived the DMG upgrade.
6. **Published v2.1.0** on the owner's decision. Build 47543284168 and Release 47543284324 on the tag passed on attempt 1. Both DMGs, `portty-v2.1.0-darwin-arm64.dmg` and `portty-v2.1.0-darwin-universal.dmg`, pass `shasum -c checksums.txt` and `xcrun stapler validate`. `spctl -a -t open` accepts them as "Notarized Developer ID" (team S2K7P43927), checked 2026-12-05 at milestone close.
7. **Self-update from v2.0.1** (`26-UPDATER-CHECK.md`, `portty-test-2`). v2.0.1 found v2.1.0 about 10 s after launch. One Update press installed it about 10 s later, with no dialog. The session survived with the same shell PIDs and 55 ticks with no gaps.

## Owner waiver (SC2)

ROADMAP Phase 26 SC2 asked the owner to switch Spaces on the office Mac running the rc. At the owner's request ("Can't you do this with the VMs?"), the VM browser-viewer and emulated-iPhone checks on the rc.1 release DMG (step 5) replaced it, together with the owner-style rc.1 install check (step 3). This is recorded as an owner waiver. The optional follow-up is a real iPhone (iOS Safari) and office-Mac run of M-241. The VM could not cover WebKit/iOS behaviour or a System Settings click on real hardware.

## Deviations and incidents

- Tester slips: an old pre-v2.0 `~/ptest/Portty.app` bundle was run by mistake twice, once in each VM. In `portty-test-2`, the rc.1 daemon refused the downgrade handoff (an unplanned check of the never-downgrade rule). In `portty-test`, the old build replaced a scratch daemon before the rc upgrade, and its log was lost. Neither affects the release. Deleting `~/ptest/Portty.app` from both VMs is recommended.
- In the first VM check, a position-based click opened a Desktop tab to the owner's real Mac for about 15 s. No input was sent. Later clicks used scoped AXPress only.
- Office's system tailscaled (VM tooling, not Portty's tsnet) exited once and was kickstarted.

## Carried forward

- IN-02: widen `KeyFlags` (`internal/screencap/keytable.go`) to add Fn for the F-keys and Home/End/PageUp/PageDown/ForwardDelete/Help, and NumericPad for keypad keys, before any Send Keys item uses them. This also affects a viewer pressing a real F11 (pre-existing v2.0 behaviour).
- An optional real-iPhone or office-Mac M-241 run (the SC2 waiver above).
- A load-sensitive `TestGetSessionStyledTailLines_UnstrippedQueryNeverHangs`: look at it first if it ever fails on a CI runner.
