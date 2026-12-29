---
phase: 29-reconnect-and-saved-credentials
plan: 06
subsystem: ssh
tags: [ssh, keychain, reconnect, signed-build, vm, acceptance]

requires:
  - phase: 29-02
    provides: "The Keychain proof on two signed builds (proof=PASS)"
  - phase: 29-03
    provides: "Lost-link state and Reconnect in every viewer"
  - phase: 29-05
    provides: "Saved keys, what is saved, Remove, the leak test"
provides:
  - "Every VM check of Phase 29 with evidence, on Developer ID signed builds"
  - "Three commits of fixes: the prompt under portty attach's status line, a Return typed just after another viewer's press, the word on a selected row and the sheet beside a scrollbar"
  - "What is unproven, the accepted limits in plain words, notes for Phases 30 and 32"
affects: [30, 32, owner-checks]

actuals:
  tokens: 19420
  tasks: 4
  commits: 9
commits: 9
plan_head_before: 3f36deab8009e9c06d1aecfe982a0a57ea66c682
plan_head_after: fd4dd8a4fd6251ac88bcb3c2ab5f9190a0e4cba3

tech-stack:
  added: []
  patterns:
    - "Portty waits a quarter of a second after another viewer's Reconnect before it drops typed input and starts ssh"

key-files:
  created:
    - .planning/phases/29-reconnect-and-saved-credentials/evidence/vm-setup.log
    - .planning/phases/29-reconnect-and-saved-credentials/evidence/vm-link.log
    - .planning/phases/29-reconnect-and-saved-credentials/evidence/vm-viewers.log
    - .planning/phases/29-reconnect-and-saved-credentials/evidence/vm-signin.log
    - .planning/phases/29-reconnect-and-saved-credentials/evidence/vm-secrets.log
    - .planning/phases/29-reconnect-and-saved-credentials/evidence/vm-look.log
  modified:
    - internal/sshconn/run.go
    - internal/statusbar/bar.go
    - internal/attach/loop.go
    - frontend/src/style.css
    - TESTING.md
    - .planning/REQUIREMENTS.md
    - .planning/phases/29-reconnect-and-saved-credentials/29-RESULTS.md

key-decisions:
  - "A program takes the size a banner leaves with the next key (INPT-06), so banner-resize passes with that note and the rule stays"
  - "remove-locked passes: macOS lets Portty list and delete its items while the login Keychain is locked"
  - "SSHT-07 stays open until the owner's iPhone and other Mac have pressed Reconnect"

patterns-established: []

requirements-completed: [SSHT-06, SSHT-08, CRED-02, CRED-03, CRED-04, CRED-05, CRED-06, CRED-07]

coverage:
  - id: D1
    description: "A dropped link is noticed and Reconnect works from the app, portty attach and a browser"
    requirement: "SSHT-06"
    verification:
      - kind: manual_procedural
        ref: "evidence/vm-link.log, evidence/vm-viewers.log"
        status: pass
    human_judgment: true
    rationale: "SSHT-07 needs the real iPhone and the other Mac (owner-iphone, owner-other-mac)"
  - id: D2
    description: "A lost, shared tab survives an update"
    requirement: "SSHT-08"
    verification:
      - kind: manual_procedural
        ref: "evidence/vm-viewers.log, update-lost"
        status: pass
    human_judgment: false
  - id: D3
    description: "Password, passphrase and key are saved from the window and used with nobody there, also after an update"
    requirement: "CRED-02"
    verification:
      - kind: manual_procedural
        ref: "evidence/vm-signin.log, evidence/vm-secrets.log"
        status: pass
    human_judgment: false
  - id: D4
    description: "No saved secret where it does not belong"
    requirement: "CRED-07"
    verification:
      - kind: manual_procedural
        ref: "evidence/vm-secrets.log, secrets-nowhere"
        status: pass
    human_judgment: false

duration: 160min
completed: 2026-12-29
status: complete
---

# Phase 29 Plan 06: The Finished Phase on Signed Builds Summary

**On Developer ID signed builds in the virtual Mac, lost SSH tabs are noticed and reconnect from every viewer a VM can have, and a saved password, passphrase and key sign in with nobody there, also across an update; four defects were found and fixed on the way.**

## Performance

- **Duration:** about 160 min
- **Started:** 2026-12-29T09:47Z
- **Completed:** 2026-12-29T12:25Z
- **Tasks:** 4
- **Files modified:** 18 (619 insertions, 41 deletions)

## Results

45 checks of M-258 to M-266: 39 PASS, 3 PARTIAL, 3 for the owner. Each line with its evidence is in `29-RESULTS.md`.

| Item | Result |
|------|--------|
| M-258 a real cut | PASS; cut-sleep PARTIAL, no guest can sleep. Settles M-255 |
| M-259 Reconnect from every viewer | PASS; localnet-reconnect PARTIAL, no other machine could be reached |
| M-260 a lost tab through an update | PASS |
| M-261 the save question | PASS; peer-save PARTIAL, the other Mac's request was sent by hand |
| M-262 only where it belongs | PASS |
| M-263 what is saved, Remove, Delete | PASS |
| M-264 no secret on a running Mac | PASS |
| M-265 with nobody there | PASS for all three kinds |
| M-266 the look | PASS after two fixes |

The later review fixes hold too: the check that the helper is Portty's own file works signed under launchd, also in a tab whose helper started after the app on disk was replaced; `Match exec` and `KnownHostsCommand` got no secret; with a saved key under Automatic, another default key still signs in, and with none taken the tab says how to go on.

## Task Commits

1. **Task 1: Builds and rig** - `bd1c4c1e` (docs)
2. **Task 2: Cuts, viewers, update** - `0adf59c0`, `3c6dddf7` (fix), `ee2ee4ea` (docs)
3. **Task 3: Signing in and saving, unattended use, search** - `03ac389c`, `8eef0c36` (docs)
4. **Task 4: The look and closing** - `6b3121b2` (fix), `856373ea`, `fd4dd8a4` (docs)

## Verification

| Check | Result |
|-------|--------|
| `go test -race -short` over all packages but `internal/desktop` | exit 0 |
| vitest | 165 files, 3111 tests passed |
| frontend build | exit 0 |
| `check-traceability-paths.sh`, `check-brand.sh`, `check-share-removal.sh` | OK |
| Every result line has its evidence; no line but the owner's is pending | OK |
| No v2.9 tag, one worktree | OK |

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 1 - Bug] The prompt after a lost link was hidden under the status line of `portty attach`**
- **Found during:** Task 2, reconnect-attach
- **Fix:** the status bar keeps its scroll region after the reset; test `TestRun_BarKeepsScrollRegion`
- **Commit:** `0adf59c0`

**2. [Rule 1 - Bug] "disconnected" on the selected sidebar row was dark on blue**
- **Found during:** Task 2
- **Fix:** the word takes the row's own text colour; a style test
- **Commit:** `0adf59c0`

**3. [Rule 1 - Bug] A Return typed 25 to 60 ms after another viewer's Reconnect reached the new shell**
- **Found during:** Task 2, two-presses
- **Fix:** Portty waits 250 ms before it drops typed input and starts ssh; test `TestRun_ReturnRightAfterAPress`
- **Commit:** `3c6dddf7`

**4. [Rule 1 - Bug] In Edit Connection a scrollbar covered the right edge of the fields and of Remove**
- **Found during:** Task 4 (seen while Task 3 ran), on a Mac that always shows scrollbars
- **Fix:** the sheet's body reaches the dialog's edges, so the bar stands beside the fields; a style test
- **Commit:** `6b3121b2`

### Changes to the procedure

- The builds were made three times, after the fixes. The save checks ran on the second pair and in part again on the last; the update, the unattended checks, the search with environments and the look of the sheet ran on the last.
- cut-interface used the guest's own network address, because the two guests can't reach each other. The second guest was deleted early.
- The first sign-ins with a locked screen were judged after a fixed 5 s, which was too short in the moment of locking. They were run again with timing.
- `portty-test` keeps running, as the main session asked.

## Unproven

A real sleep and wake; the real iPhone; the app on another Mac; a server on another machine and macOS's Local Network question; a notarized build; some warning texts macOS gave no reason for. The full list is in `29-RESULTS.md`.

## Accepted limits, for the owner

- If you set a longer keepalive yourself in `~/.ssh/config`, your value wins over "about a minute".
- A password question is recognised as "Password:" without the spaces at its end.
- A program under your own account can call the address of the save question by hand, but can't read a secret.
- A tab that uses a saved key uses no agent and forwards none.
- Portty saves the key that ssh itself says the server accepted, never one it guessed.
- A passphrase isn't offered when the last question ssh allows was the one that worked.
- With a locked Keychain a saved sign-in can still be removed, but not used.
- A full-screen program takes the rows a banner leaves with the next key, not at once.
- A Return typed within a quarter of a second after another viewer's Reconnect is dropped.

## Known Stubs

None.

## Human check still to do

With a v3.0 test build on both of the owner's Macs:

1. Share an SSH tab, let the server's network go away, press Reconnect once on the real iPhone and once in the app on the other Mac. Both bring a new shell in the same tab.
2. On the other Mac type a password at a fresh sign-in and press Save Password. It names the Mac that runs the tab, and the next connect needs no typing. The iPhone never asks.
3. Close the hosting Mac's lid for five minutes with an SSH tab open to a connection with a saved password, open it, press Reconnect. The tab says within about a minute that the connection is lost, or it is still alive; then it signs in by itself, or says that the Keychain is locked and lets the password be typed.

Results go into owner-iphone, owner-other-mac and owner-sleep. SSHT-07 closes with the first two.

## Next Phase Readiness

Phase 30 can use the askpass helper and the saved sign-ins. Notes for Phases 30 and 32 are in `29-RESULTS.md`, "For later phases".

## Self-Check: PASSED

The six evidence files exist, the nine commits are on this branch, and the counts are taken from `29-RESULTS.md` and the test log.
