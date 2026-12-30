---
phase: 30-sftp-browser-and-transfers
plan: 08
subsystem: sftp
tags: [sftp, vm, signed-build, uat, transfers, conflicts]

requires:
  - phase: 30-07
    provides: "The finished SFTP browser: panes, transfers, drags, Trash, delete, permissions"
provides:
  - "First run of M-267 to M-272 on signed builds against real sshd servers, a result line for each check"
  - "Measured times for many small files and many deletes over a link with 50 ms per round trip"
  - "Builds 2.9.11 and 2.9.12, and a guest with servers, users and files, for 30-09"
affects: [30-09]

actuals:
  tokens: 14853
  tasks: 3
  commits: 8
commits: 8
plan_head_before: 72861aeb2382ed34bb5ae72b0229ce950499a1f5
plan_head_after: 6e75c3c8e2df79adba88f937476073f6fa79a9dd

tech-stack:
  added: []
  patterns: []

key-files:
  created:
    - .planning/phases/30-sftp-browser-and-transfers/evidence/vm-setup.log
    - .planning/phases/30-sftp-browser-and-transfers/evidence/vm-signin.log
    - .planning/phases/30-sftp-browser-and-transfers/evidence/vm-look.log
    - .planning/phases/30-sftp-browser-and-transfers/evidence/vm-transfers.log
  modified:
    - .planning/phases/30-sftp-browser-and-transfers/30-RESULTS.md
    - .planning/phases/30-sftp-browser-and-transfers/deferred-items.md
    - frontend/src/style.css
    - frontend/src/components/FilePane.tsx
    - frontend/src/__tests__/style.tokens.test.ts
    - frontend/src/components/__tests__/FilePane.test.tsx
    - TESTING.md

key-decisions:
  - "Uploading new files onto an exFAT disk of a Mac server stays broken for now: the fix changes a write rule, so it is the owner's decision"
  - "The advice after measuring: copy several small files of a folder at once before the release; deleting can stay as it is"

requirements-completed: []  # all stay open until 30-09

coverage:
  - id: D1
    description: "Every way to sign in, saved sign-ins and a lost link on a signed build with real servers"
    requirement: "CONN-02"
    verification:
      - kind: manual_procedural
        ref: "M-269, M-270, evidence/vm-signin.log"
        status: pass
    human_judgment: false
  - id: D2
    description: "The look in light and dark, every key, folders of 10,000 and 12,000 items"
    requirement: "SFTP-01"
    verification:
      - kind: manual_procedural
        ref: "M-267, M-268, evidence/vm-look.log"
        status: pass
    human_judgment: true
    rationale: "VoiceOver doesn't say the place in the folder; allowing a folder in System Settings wasn't possible without the user's password"
  - id: D3
    description: "A file larger than memory, cuts, cancels and the mark on downloads"
    requirement: "SFTP-09"
    verification:
      - kind: manual_procedural
        ref: "M-271, evidence/vm-transfers.log"
        status: pass
    human_judgment: false
  - id: D4
    description: "Name conflicts, a server without the one-step swap, full disks and changing files"
    requirement: "SFTP-05"
    verification:
      - kind: manual_procedural
        ref: "M-272, evidence/vm-transfers.log"
        status: pass
    human_judgment: true
    rationale: "A new file can't go up onto an exFAT disk of a Mac server"

duration: 298min
completed: 2026-12-29
status: complete
---

# Phase 30 Plan 08: Signed Builds in the VM, First Half Summary

**On signed builds and real sshd servers the SFTP browser signs in in every way, survives cuts in the middle of 600 MB and exactly between the two steps of a replace, and copied 5.7 GB both ways with 45 MB of memory. Two small faults were fixed. VoiceOver's "n of N", new files on a Mac server's exFAT disk, and the speed of many small files are open.**

## Commits

| Task | Commit | What |
|------|--------|------|
| 1 | `565a3f6d` | two signed builds, five servers and the files |
| 1 | `8ed045d0` | every sign-in, saved sign-ins, the lost link |
| fix | `6c9bf440` | a scroll bar that is always shown covered the Size column |
| 2 | `20ad08ad` | the look, the keys, large folders |
| 3 | `1f482894` | a file larger than memory, cuts, the mark on downloads |
| 3 | `2f32be4d` | conflicts, the cut between the two steps, exFAT, full disks |
| fix | `62ee737d` | the path field went back to the old folder while the new one opened |
| 3 | `6e75c3c8` | small files over a slow link, speed, dialogs closed while they run |

## Results

29 of the 32 checks of M-267 to M-272 are PASS, among them every one that would stop the plan. The others:

| Check | Result | Why |
|-------|--------|-----|
| voiceover | PARTIAL | rows, dialogs and buttons are read; the place in the folder isn't. VoiceOver takes the list for a group; cause not found |
| privacy-question | PARTIAL | allowing in macOS's question works; allowing later in System Settings asks for the user's password, which nobody types here |
| exfat | FAIL | down onto the Mac's exFAT disk everything works. Up onto an exFAT disk of a Mac server a new file fails, cleanly |

## Measured, 50 ms per round trip

| 1,000 small files | Portty | the same by hand |
|---|---|---|
| Upload | 493 s | `scp -r` 220 s |
| Download | 547 s | `scp -r` 221 s |
| Count, then delete | 3 s, 109 s | sftp `rm *` 109 s |

One file of 1 GB down: 26 s and 27 s, `scp` 27 s, `sftp` 28 s and 27 s.

## Deviations from Plan

**1. [Rule 1 - Bug] A scroll bar that is always shown covered the end of the Size column.** Found in Task 2, fixed in `6c9bf440` with a test, seen again on 2.9.9.

**2. [Rule 1 - Bug] After Return in the path field, a click elsewhere put the old folder's path back while the new one still opened.** Found in the extra checks, fixed in `62ee737d` with a test, seen again on 2.9.11.

**3. More builds than planned.** Each fix needed two new ones: 2.9.7 to 2.9.12 are used up.

**4. For M-271 the guest had 4 GB of memory and a second disk.** Its own disk has no room for a file larger than 8 GB. Both are undone.

**5. More checks than planned**, asked for by the main session: small files over a slow link, speed against scp, Upload while a folder opens, Move and Permissions closed while they run, a folder with Keep Both.

## Not changed, for a decision

All in `deferred-items.md`: many small files (advice: several at once, before the release), exFAT on a Mac server, VoiceOver, file modes after a first upload onto exFAT, four small faults that are older than this phase.

## What 30-09 needs

- It starts at `check=folder-up` in `30-RESULTS.md`.
- Builds 2.9.11 (installed in the guest) and 2.9.12, both from `62ee737d`.
- After a start of the guest: its servers have to be started (`~/p30/up.sh` there).

## Unproven

See `30-RESULTS.md`: other SFTP servers than macOS's own, real networks and Macs, M-252 after **Don't Allow**.

## Self-Check: PASSED

Files and commits above exist. vitest 178 files, 3,583 tests; Go with -race -short without internal/desktop: all ok; the three gates pass; no private key header in the evidence. No guest runs and the drive's image is detached.
