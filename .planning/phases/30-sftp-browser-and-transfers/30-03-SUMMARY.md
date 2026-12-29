---
phase: 30-sftp-browser-and-transfers
plan: 03
subsystem: sftp
tags: [sftp, ssh, keychain, sign-in, reconnect, wails, react, go]

requires:
  - phase: 30-02
    provides: "An SFTP tab's connection with its whole state, sign-in dialogs, the server's pane"
  - phase: 29-reconnect-and-saved-credentials
    provides: "Saved secrets and who may get them, the question to save, reading the saved connection again"
provides:
  - "internal/sshconn: SFTP.SignedIn, the question to save after the first folder; Again, the target of the next attempt"
  - "internal/sftptab: link states lost, reconnecting and gone; Tab.Reconnect to the same folder with the same item IDs"
  - "Event sftp:save; bindings SFTPSaveQuestion, AnswerSFTPSave, ReconnectSFTP"
  - "FilePane's strip: a list that stays but takes nothing while the link is down"
  - "TESTING.md M-270"
affects: [30-04, 30-05, 30-06, 30-07, 30-08, 31]

actuals:
  tokens: 28277
  tasks: 3
  commits: 6
commits: 6
plan_head_before: d02be450d5aecdb80c3d659d3ae0b880e77780d9
plan_head_after: d4a6ff16e67518a5b7fd088072bbeb8e2b83e270

tech-stack:
  added: []
  patterns:
    - "Each attempt is a new client and a new pane; the folders the tab still knows and the last item ID move over, so the page's IDs stay valid"
    - "The page marks a press by the state it was made in, so the next state always takes a press again"

key-files:
  created: []
  modified:
    - internal/sshconn/sftp.go
    - internal/sshconn/target.go
    - internal/sftptab/tab.go
    - internal/sftptab/remote.go
    - app.go
    - app_sftp.go
    - frontend/src/App.tsx
    - frontend/src/components/SftpTab.tsx
    - frontend/src/components/FilePane.tsx
    - frontend/src/style.css
    - frontend/src/wailsjs/go/main/App.d.ts
    - frontend/src/wailsjs/go/main/App.js
    - TESTING.md

key-decisions:
  - "The question to save an SFTP tab's sign-in lives and is answered in the app; no socket, route or other viewer ever sees it"
  - "A tab's state carries the server and port of its newest attempt, so a sign-in dialog after an edit names the server that is really asking"
  - "A changed host key at a reconnect takes the list away and shows the state of a first connect; every other failure keeps the list and says why in the strip"

patterns-established:
  - "FilePane is down when it gets a strip: every action checks that, and the folder is read again when the strip goes"

requirements-completed: []  # SFTP-12 and SFTP-13 stay open: 30-09 closes them

coverage:
  - id: D1
    description: "A saved sign-in opens an SFTP tab with nothing typed, and the pane says which one was used"
    requirement: "SFTP-12"
    verification:
      - kind: integration
        ref: "TestSFTP_SavedSignIns, TestSFTP_SavedRefused"
        status: pass
    human_judgment: true
    rationale: "The real Keychain and an update between signed builds are M-270, in 30-08"
  - id: D2
    description: "A typed sign-in that worked is offered for saving, never for a host of the ssh config, whose Keychain items are never read"
    requirement: "SFTP-13"
    verification:
      - kind: integration
        ref: "TestSFTPSave, TestSFTP_ConfigHostReadsNoKeychain, App.saveSignIn.test.tsx"
        status: pass
    human_judgment: false
  - id: D3
    description: "A lost link keeps the list; one press brings back the same folder and selection; nothing reconnects by itself"
    requirement: "SFTP-12"
    verification:
      - kind: integration
        ref: "TestTab_Lost, TestTab_Reconnect, TestTab_ReconnectFolderGone, TestTab_ReconnectCancelled, TestTab_ReconnectFailed, TestTab_FrozenServer, FilePane.test.tsx"
        status: pass
    human_judgment: true
    rationale: "A dead network path and the real window are M-270, in 30-08"
  - id: D4
    description: "Reconnect uses the connection as it is saved now, and says that it can't when it is gone; Delete Connection says so for open tabs"
    requirement: "SFTP-12"
    verification:
      - kind: integration
        ref: "TestAgain, TestTab_ReconnectUsesNewDetails, App.connections.test.tsx"
        status: pass
    human_judgment: false
  - id: D5
    description: "A saved secret used by an SFTP tab shows up in no log, event, state, file or process"
    requirement: "SFTP-13"
    verification:
      - kind: integration
        ref: "TestSecretsNowhere, TestSecretsNowhere_SearchWorks"
        status: pass
    human_judgment: false

duration: 27min
completed: 2026-12-29
status: complete
---

# Phase 30 Plan 03: Saved Sign-Ins and Reconnect Summary

**An SFTP tab signs in with what Phase 29 saved, offers to save what was typed, and after a lost link one press brings back the same folder. Proven with a fake Keychain and test servers on 127.0.0.1, not yet in the real app.**

## Commits

| Task | Commit | What |
|------|--------|------|
| 1, tests | `624dd78c` | tests for saved sign-ins and the question to save |
| 1 | `ea187be8` | the question to save, asked and answered in the app |
| 2, tests | `e939046f` | tests for a lost link and its reconnect |
| 2 | `ce0a1915` | lost, reconnecting, gone; back to the same folder |
| 3, tests | `1820dcb7` | tests for the strips over the list and for Delete Connection |
| 3 | `d4a6ff16` | the strips, Delete Connection's sentence, TESTING.md |

## Verification

- Task 1: its six named tests pass with the race detector, as do the SFTP, askpass and question tests of `internal/sshconn` and the leak test of the root package.
- Task 2: its seven named tests pass three times in a row with the race detector. The suites of `internal/sshconn` and `internal/daemon` and the SFTP tests of the root package pass with it too.
- Task 3: 170 frontend files with 3247 tests, `tsc` and the build pass.
- Go, all packages except `internal/desktop`, with `-race -short -count=1`, on `d4a6ff16`: pass, 18 packages with tests, no data race.
- `go vet ./...` and gofmt: clean. The three gates: clean at every commit. TESTING.md's counts equal `git ls-files`.

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 2 - Missing critical] After an edit, a dialog named the old server**
- **Found during:** Task 2. The connection can be edited while its link is lost, and the page knew only the server the tab was opened with. The state now carries server and port of the newest attempt; dialogs, the pane, the strip and the tab's tooltip use them.
- **Commits:** `ce0a1915`, `d4a6ff16`

**2. [Rule 1 - Bug] Reconnect could stay pressed for good**
- **Found during:** Task 3, while reading the code again. An attempt that fails at once (the connections file can't be read) can reach the page together with its start, so the strip never changed and its button stayed inert. A test showed it first. The press now counts only for the state it was made in.
- **Commit:** `d4a6ff16`

### Other differences

- Task 1's tests and code were written together, and Task 2's tests need the new functions to compile, so neither test commit builds alone. Task 3's tests were seen failing first, except the two that already held.
- `app.go`, `internal/sftptab/remote.go` and `App.saveSignIn.test.tsx`'s fixture in Task 3 changed though the plan doesn't list them there. `SessionEndedBanner.tsx`, `SaveSignInBanner.tsx` and `tab_test.go` are listed and needed no change.
- Tests beyond the plan: `TestSFTP_SignedInWhileItEnds`, `TestAgain`, `TestLastLine`.

### Choices UI-SPEC does not cover

- When Reconnect or Cancel goes away while it has the focus, the server's list gets it. When a changed host key takes that list away, this Mac's list gets it.
- A held Return presses Reconnect once.
- The selection stays visible in the dimmed list, and the status bar still counts it.
- A first connect or Try Again on a connection that was deleted meanwhile shows **Couldn't Connect** with Portty's words.
- If ssh ended without a word, the strip says **Couldn't reconnect: ssh didn't say why.**

## Not proven

- The real Keychain, saved sign-ins after an update to a second signed build, and a cut network path: M-270, in 30-08. Nothing of this has run in the real app.
- The strips were looked at only in headless Chromium with a fake bridge (1100 x 640 in Light and Dark, 800 x 600 in Light), not in WebKit and not with VoiceOver.
- What was typed stays in the app's memory until the first folder was read or the connection ends. The question to save needs it for that long.

## Self-Check: PASSED

The named files exist and the six commits are on the branch.
