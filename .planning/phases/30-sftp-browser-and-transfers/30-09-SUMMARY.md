---
phase: 30-sftp-browser-and-transfers
plan: 09
subsystem: sftp
tags: [sftp, vm, signed-build, uat, drag, trash, delete, security]

requires:
  - phase: 30-08
    provides: "First half of the signed-build checks (M-267 to M-272), the guest with its servers, users and files"
provides:
  - "Last run of M-272 to M-276 on signed builds, a result line and evidence for each check"
  - "The fixes made after 30-08 seen on a signed build, with times beside scp"
  - "CONN-02, SSHT-05 and SFTP-01 to SFTP-13 closed"
  - "Three steps for the owner (M-277), each tried word for word in the guest"
affects: [31, 32]

actuals:
  tokens: 18125
  tasks: 3
  commits: 9
commits: 9
plan_head_before: 830456eaeb01d517988f7457ab79dd5f0a2aee43
plan_head_after: d2a8bbb313309ec1b752d801bbff4b0b7bed161f

tech-stack:
  added: []
  patterns:
    - "Several items for the Trash: the last one 2.5 s after the others, so that macOS writes down the way back of all"
    - "A native alert opens only after the window's activation is done, or it never has the keyboard"

key-files:
  created:
    - .planning/phases/30-sftp-browser-and-transfers/evidence/vm-rechecks.log
    - .planning/phases/30-sftp-browser-and-transfers/evidence/vm-folders.log
    - .planning/phases/30-sftp-browser-and-transfers/evidence/vm-manage.log
    - .planning/phases/30-sftp-browser-and-transfers/evidence/vm-no-way-in.log
  modified:
    - app_update.go
    - app_sftp.go
    - internal/sftptab/delete.go
    - internal/sftptab/delete_test.go
    - TESTING.md
    - .planning/REQUIREMENTS.md
    - .planning/phases/30-sftp-browser-and-transfers/30-RESULTS.md
    - .planning/phases/30-sftp-browser-and-transfers/deferred-items.md

key-decisions:
  - "Several items for the Trash: the last waits 2.5 s so that Finder can put all of them back; a single item doesn't wait"
  - "The fifteen requirements of the phase are closed on checks in the VM; the owner's three steps (M-277) stay pending and hold none of them open"

requirements-completed: [CONN-02, SSHT-05, SFTP-01, SFTP-02, SFTP-03, SFTP-04, SFTP-05, SFTP-06, SFTP-07, SFTP-08, SFTP-09, SFTP-10, SFTP-11, SFTP-12, SFTP-13]

coverage:
  - id: D1
    description: "Whole folders both ways, retry of what is missing, and closing, quitting, updating and logging out in the middle"
    requirement: "SFTP-04"
    verification:
      - kind: manual_procedural
        ref: "M-273, evidence/vm-folders.log"
        status: pass
    human_judgment: false
  - id: D2
    description: "Every drag between the panes and from Finder, names and moves"
    requirement: "SFTP-03"
    verification:
      - kind: manual_procedural
        ref: "M-274, evidence/vm-manage.log"
        status: pass
    human_judgment: true
    rationale: "A hand on a trackpad is the owner's (M-277)"
  - id: D3
    description: "The Trash with Put Back, deletes with a right count, permissions that change only the touched bits"
    requirement: "SFTP-07"
    verification:
      - kind: manual_procedural
        ref: "M-275, evidence/vm-manage.log"
        status: pass
      - kind: unit
        ref: "internal/sftptab/delete_test.go#TestTrash"
        status: pass
    human_judgment: false
  - id: D4
    description: "Nothing of SFTP from outside, no secret left behind, nothing outside the chosen folder from a lying server"
    requirement: "SFTP-13"
    verification:
      - kind: manual_procedural
        ref: "M-276, evidence/vm-no-way-in.log"
        status: pass
    human_judgment: true
    rationale: "The other Mac and the iPhone were stand-ins"

duration: 285min
completed: 2026-12-30
status: complete
---

# Phase 30 Plan 09: Signed Builds in the VM, Second Half Summary

**All 20 remaining VM checks of the SFTP browser pass on signed builds, and so do the rechecks of what changed after 30-08. 1,000 small files over a slow link now take 119 s up and 92 s down, where `scp -r` takes 207 s. Two faults were found and fixed: the update's question had no keyboard, and only the first of several items could be put back from the Trash. Three steps wait for the owner.**

## Commits

| Task | Commit | What |
|------|--------|------|
| fix | `71e7033b` | the update's question has the keyboard at once |
| 1 | `b3046903` | the fixes after 30-08 seen on a signed build |
| 1 | `2ffdae67` | whole folders, and what ends a transfer (M-273) |
| 2 | `eb786196` | drags, drops from Finder and names (M-274) |
| fix | `2c1298fb` | first try for Put Back, taken back by the next one |
| fix | `83b56ed2` | Put Back for all items |
| 2 | `b9d37d2a` | the Trash, deleting and permissions (M-275) |
| 3 | `cff779da` | nothing seen from outside, no secret left, a lying server (M-276) |
| 3 | `d2a8bbb3` | the owner's three steps tried, requirements closed (M-277) |

## Results

| Item | Checks | Result |
|------|--------|--------|
| M-273 | folder-up, folder-down, folder-retry, close-tab, quit, update-ask, logout | 7 PASS |
| M-274 | drag, drag-fullscreen, finder-drop, terminal-drop, names-and-moves | 5 PASS |
| M-275 | trash, trash-none, delete, delete-refused, permissions | 5 PASS |
| M-276 | no-way-in, no-secret, hostile-server | 3 PASS |
| Rechecks | smoke, small files, exFAT, merging folders, sharing, reload, service notice | 7 PASS |
| M-277 | owner-server, owner-iphone, owner-finder | PENDING, tried in the guest |

A Finder drop on a terminal tab does nothing in this build and nothing in 2.1.0.

### 1,000 small files, 50 ms per round trip

| | Before (30-08) | Now | `scp -r` |
|---|---|---|---|
| Up | 493 s | 119 s | 207 s |
| Down | 547 s | 92 s | 208 s |

The checksums of all files are equal.

## Deviations from Plan

**1. [Rule 1 - Bug] The update's question had no keyboard.** Found in M-273, fixed in `71e7033b`, seen again on 2.9.15. No test: it is macOS's own focus.

**2. [Rule 1 - Bug] Only the first of several items could be put back from the Trash.** Found in M-275. A running app makes macOS write down only the first item's way back at once.
- First fix, `2c1298fb`: a process for each item. Better, but 45 of 50. Taken back.
- Second fix, `83b56ed2`: the last item follows 2.5 s later. 54 of 54, and Put Back of eight items at once by mouse. The test pins which item waits; the way back itself only a real Mac shows.

**3. More builds than planned.** 2.9.13 to 2.9.18 are used up. M-273 ran on 2.9.13 to 2.9.15, M-274 on 2.9.15, M-275 on 2.9.17 and 2.9.18, M-276 and M-277 on 2.9.18.

**4. Rechecks A to F**, asked for by the main session, have their own lines. G (M-252 after **Don't Allow**) stays open: it needs a fresh guest and a server on another machine.

## For the owner: three steps on the first official v3.0 test build

1. **owner-server:** open SFTP to one of your own servers. Upload a folder, download it to another place, compare the two, delete the uploaded one.
2. **owner-iphone:** with an SFTP tab open and an SSH tab shared, open the share on the iPhone. Only the terminal may show.
3. **owner-finder:** in a full-screen window drag between the panes, and from Finder (take the file, keep holding it, ⌃→ to Portty, let go). Then drop a file on a terminal tab: nothing happens.

## Accepted limits, in plain words

- **Overwriting by chance:** on servers that don't use the common OpenSSH software, a file that appears in the very instant a copy is finished can be overwritten.
- **Owner of a file:** a file you replace belongs to you afterwards. Portty says so when it can tell; on some servers it can't.
- **A leftover file:** on some servers a lost connection can leave the new file under a temporary name. Portty tells you the name and never deletes it.
- **Dates and waiting:** a copy gets the time of the copy. Cancelling on a dead connection takes up to a minute, and closing the tab then can leave an unfinished file on the server.
- **Odd names:** if a server sends a name with a slash in it, you see only its last part. On some servers a folder whose path is your home folder's in other capitals can't be deleted.

Seen in these checks: Esc does nothing in the question about running transfers before an update (Return is **Not Now**). VoiceOver doesn't say which row of how many. Several items need 2.5 seconds to be all in the Trash; two single ones within 2 seconds may lack **Put Back** for the second.

## Unproven

- The owner's servers, iPhone and trackpad, a second real Mac, and a real tailnet.
- The error screen's own **Reload** button while a transfer runs: a signed build never shows that screen on demand. The reload itself leaves no ssh and no part file.
- The running app's memory was not searched for secrets.
- Other SFTP servers than macOS's own.

## Self-Check: PASSED

- Files and commits above exist. Every check that a requirement was closed on is PASS.
- vitest 178 files, 3,586 tests. The frontend builds. Go with -race -short without internal/desktop: 18 packages ok. The three gates pass. No private key header in the evidence.
- No guest runs, the drive's image is detached.
