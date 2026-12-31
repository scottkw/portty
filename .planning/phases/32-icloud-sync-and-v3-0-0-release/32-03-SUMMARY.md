---
phase: 32-icloud-sync-and-v3-0-0-release
plan: 03
subsystem: infra
tags: [release-candidate, launch-gate, updater, dmg, keychain, permissions, vm, managed-preferences]
status: complete

requires:
  - phase: 32-02
    provides: "Six entitlements with their profile, the static check right after signing, every release a draft; tag v3.0.0-rc.1"
  - phase: 32-01
    provides: "The guest portty-v210 with both permissions, and the notary login"
provides:
  - "Proof that GitHub's v3.0.0-rc.1 starts on a strict Mac and that an update from v2.1.0 loses no session, permission or saved sign-in"
  - "What a v2.1.0 user sees when Finder opens instead, and two sentences for the release notes"
  - "How a managed setting can be read, and that a running program doesn't see it change"
  - "M-289: a release's DMG over the last published version, both ways"
affects: [32-05, 32-09, 32-10, 32-11, 32-12]

actuals:
  tokens: 19700
  tasks: 3
  commits: 2
commits: 2
plan_head_before: 06bd36ac9338cb8972d2f0a36acbb860705fa5a7
plan_head_after: d9cc1342a8247a88d1252f272eb483aa3a9b9a75

tech-stack:
  added: []
  patterns:
    - "A new guest is slow in its first minutes: macOS looks at every new copy of an app for up to 35 s"

key-files:
  created:
    - .planning/phases/32-icloud-sync-and-v3-0-0-release/evidence/vm-rc1-gate.log
    - .planning/phases/32-icloud-sync-and-v3-0-0-release/evidence/vm-rc1-update.log
    - .planning/phases/32-icloud-sync-and-v3-0-0-release/evidence/vm-rc1-dmg.log
  modified:
    - .planning/phases/32-icloud-sync-and-v3-0-0-release/32-RESULTS.md
    - TESTING.md

key-decisions:
  - "The launch gate's 30 s stay as they are; two red runs in new guests were slowness, not a refusal"
  - "macOS's question about the Downloads folder would have been answered with Don't Allow, so that no guest gets a new permission; it didn't come"

requirements-completed: [] # SIGN-03 and REL-03 close in 32-12

duration: about 3 h in the guests, after the preparation
completed: 2026-12-31
---

# Phase 32 Plan 03: The First Release Candidate in VMs Summary

**v3.0.0-rc.1 starts on a Mac with every protection on, and updating from v2.1.0 costs no session, no permission and no saved sign-in. v2.1.0 itself often stops half way and shows the download in Finder; the release notes have to say what to do then.**

**The sync plans may start.** Before 32-05 one decision is needed: how Portty learns of a managed setting while it runs (see below).

## Results

| Check | Result | What was seen |
|---|---|---|
| rc-gate (M-248) | PASS | GitHub's static check and launch gate green; draft and pre-release; the DMG matches checksums.txt |
| rc-strict (M-245) | PASS | app, service, command and symlink start; the canary is killed. Red twice before, in the first minutes of two new guests |
| rc-no-profile | PASS | refused by the static check, killed by macOS at its start |
| rc-other-profile | PASS | refused by the static check only; macOS still starts it |
| update-app (M-247) | PASS, twice | nothing asked, nothing lost; the installer needed 2963 and 1694 ms of the 3000 that v2.1.0 allows |
| update-own-sign-ins | PASS | password, key passphrase and private key from v2.9.29 used by 2.9.32, by the window and by the service alone |
| update-dmg (M-289) | PASS | the candidate's DMG over the published v2.1.0: Open, Replace, 31 s |
| update-finder (M-289) | PASS | came by itself in 3 of 5 updates; the way over the DMG loses nothing either |
| managed-read (fact) | PARTIAL | right at a program's start; a running program never sees it change |

## The two findings

**1. An update from v2.1.0 can look broken, and isn't.** v2.1.0 gives its installer 3 seconds. If macOS is still checking that new copy, v2.1.0 ends it, deletes it and shows the DMG in Finder. In 2 of 3 such cases macOS then said "Portty.app is damaged and can't be opened", once right after the double-click on the new Portty. macOS's log shows that it means the deleted copy. The published v2.1.0 can't be changed; v3.0.0 waits 30 seconds. The two sentences for the release notes are in 32-RESULTS.md.

**2. A running Portty doesn't see a managed setting change.** Neither a new object nor synchronizing nor a restart of cfprefsd helped within 20 to 30 s; only the file itself shows it at once. 32-05 wants to read the setting at every pass. The choices: read the file, read once at the start, or use the UI-SPEC's "If it fails" text. A real profile tells macOS about the change, and that is unproven.

## Commits

| Task | Commit | What |
|---|---|---|
| 1 | `23606fe0` | Gate evidence, four results, managed-read, M-245, M-248, M-289 |
| 2, 3 | `d9cc1342` | Update and DMG evidence, four results, release note, M-247, M-289 |

## Deviations from Plan

**1. Task 1's gate ran three times.** Runs 1 and 2 ended with "no answer within 30 s". The gate wasn't changed. Timed first starts showed 10 to 35 s for every new copy, also for v2.1.0 without entitlements; the third run of the same gate was green.

**2. update-finder needed no busy disk.** It came by itself in the first three updates. So update-app's two runs are tries 4 and 5, all in the evidence.

**3. The rebuilt v2.1.0 was notarized after the first try,** to be like the published one. That didn't change the outcome.

**4. update-own-sign-ins ran in two parts.** The driver clicked the wrong "Edit" after the update; the last steps ran right after it in the same guest.

**5. Tasks 2 and 3 share one commit,** because their results explain each other.

**6. `git worktree list` has more than one line:** the others belong to other agents. This plan's build worktrees are gone.

No source file changed.

## Not checked

- What a real restrictions profile does. Installing one asks for a password.
- How often v2.1.0's update goes over Finder on a real Mac.
- macOS's question about the Downloads folder (M-170): it didn't come.
- The final v3.0.0 file (32-12).

## Left behind

portty-test now has 2.9.32. The clones are deleted, all guests are off, the drive image is detached. Nothing was pushed, tagged or changed on GitHub.

## Self-Check: PASSED

The three logs and both commits exist; every automated check of the plan passes except the count of worktrees; no secret, name or address is in the evidence.
