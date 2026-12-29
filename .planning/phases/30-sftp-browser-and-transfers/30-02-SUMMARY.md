---
phase: 30-sftp-browser-and-transfers
plan: 02
subsystem: sftp
tags: [sftp, ssh, askpass, host-key, sign-in, licences, wails, react, go]

requires:
  - phase: 30-01
    provides: "The SFTP tab, the side interface, FilePane with this Mac's files"
  - phase: 28-ssh-terminal
    provides: "The ssh command, its private config and the known-hosts rules"
  - phase: 29-reconnect-and-saved-credentials
    provides: "The askpass helper, saved secrets and who may get them"
provides:
  - "internal/sshconn: prepare, the one start of an ssh for the terminal and for SFTP; the Asker interface; StartSFTP with an SFTPError kind"
  - "internal/sftptab: a tab's connection with its whole state, questions answered by number, the server's side on pkg/sftp"
  - "Event sftp:state; bindings SFTPState, ConnectSFTP, CancelSFTPConnect, AnswerSFTPQuestion"
  - "SftpSignInDialog, the server's pane with every state of UI-SPEC section 8"
  - "THIRD_PARTY_NOTICES.txt in every signed bundle, checked by verify-bundle.sh"
  - "TESTING.md M-269"
affects: [30-03, 30-04, 30-05, 30-06, 30-07, 30-08, 31]

actuals:
  tokens: 44603
  tasks: 3
  commits: 8
commits: 8
plan_head_before: 3ab9622714e108d91b89bc41e7c7aeca4e949aba
plan_head_after: 90dbc01b25247f195cdcfde0acf5bef1a97ce819

tech-stack:
  added: ["github.com/pkg/sftp v1.13.13 as a direct requirement (approved and pinned before this plan)"]
  patterns:
    - "A sign-in asks through an Asker: the terminal answers from its PTY, a tab from a dialog"
    - "Go sends a tab's whole state on every change, so the page can't miss a step"
    - "Words of ssh or a server go through one component, a box, always as text"

key-files:
  created:
    - internal/sshconn/start.go
    - internal/sshconn/sftp.go
    - internal/sshconn/sftp_test.go
    - internal/sftptab/remote.go
    - internal/sftptab/remote_test.go
    - frontend/src/components/SftpSignInDialog.tsx
    - frontend/src/components/__tests__/SftpSignInDialog.test.tsx
    - THIRD_PARTY_NOTICES.txt
  modified:
    - internal/sshconn/run.go
    - internal/sshconn/askpass.go
    - internal/sshconn/askpass_darwin.go
    - internal/sshconn/signin.go
    - internal/sshconn/key.go
    - internal/sshconn/link.go
    - internal/testutil/sshd.go
    - internal/sftptab/tab.go
    - app_sftp.go
    - app_sftp_test.go
    - go.mod
    - scripts/sign-bundle.sh
    - scripts/verify-bundle.sh
    - tests/verify-bundle.test.sh
    - frontend/src/App.tsx
    - frontend/src/components/SftpTab.tsx
    - frontend/src/components/FilePane.tsx
    - frontend/src/components/TabBar.tsx
    - frontend/src/lib/fileList.ts
    - frontend/src/style.css
    - TESTING.md

key-decisions:
  - "A dialog's question must come from Portty's own program below this tab's ssh, by the kernel's word; the check for saved secrets is Phase 29's, unchanged"
  - "SFTP says why it failed as a kind (hostkey, saved_key, no_sftp, failed) plus ssh's own text; the page has the sentences"
  - "The server's list takes the focus when it appears, unless the user did something in the other pane or left the tab"

patterns-established:
  - "Tests of an SFTP tab point the scratch ssh config at a ProxyCommand that fails, so none can reach a host"

requirements-completed: []  # CONN-02, SSHT-05, SFTP-01, SFTP-10, SFTP-12 and SFTP-13 stay open: 30-08 and 30-09 close them

coverage:
  - id: D1
    description: "SFTP starts with the command, config and known-hosts rules of an SSH tab; a changed host key stops it before any sign-in"
    requirement: "SSHT-05"
    verification:
      - kind: integration
        ref: "TestSFTP_Starts, TestSFTP_ChangedHostKey, TestSFTP_ConfigCantReachIn"
        status: pass
    human_judgment: true
    rationale: "A real sshd and a jump host are checked only in the VM (M-269, in 30-08)"
  - id: D2
    description: "Every question of a sign-in reaches a dialog, and Cancel ends the attempt"
    requirement: "SFTP-12"
    verification:
      - kind: integration
        ref: "TestSFTP_Questions, TestSFTP_CancelWhileAsked, TestTab_States, SftpSignInDialog.test.tsx, App.sftp.test.tsx"
        status: pass
    human_judgment: true
    rationale: "The dialogs have not run in the real app (M-269)"
  - id: D3
    description: "No other program can bring up a question or get an answer"
    requirement: "SFTP-13"
    verification:
      - kind: integration
        ref: "TestAskpass_AppDoor, TestSFTP_NoSecretInProcess, TestSFTP_NotInTheService"
        status: pass
    human_judgment: false
  - id: D4
    description: "The server's folders are listed beside the Mac's; hostile names and texts can't do harm"
    requirement: "SFTP-10"
    verification:
      - kind: integration
        ref: "TestSFTP_EndToEnd, TestRemote_Browse, TestRemote_HostileNames, TestRemote_ServerWords, TestRemote_SlowServer"
        status: pass
    human_judgment: false
  - id: D5
    description: "No signed bundle passes the gate without the licence notices"
    verification:
      - kind: unit
        ref: "tests/verify-bundle.test.sh"
        status: pass
    human_judgment: false

duration: 36min
completed: 2026-12-29
status: complete
---

# Phase 30 Plan 02: The Server's Pane Summary

**Open SFTP now signs in to the server over the same `/usr/bin/ssh` start as an SSH tab, asks every question in a dialog, and lists the server's files beside the Mac's. Proven against test servers on 127.0.0.1, not yet in the real app.**

## Commits

| Task | Commit | What |
|------|--------|------|
| 1, move | `03bda160` | one place that prepares an ssh, no change of behaviour |
| 1, tests | `c5ecd91b` | tests for SFTP over ssh and for who may ask |
| 1 | `5dafe512` | StartSFTP, the Asker, the app's door in the helper's socket |
| 2, tests | `ea6784e5` | tests for the server's files and the notices |
| 2 | `0f5a6874` | the tab's connection, the server's side, the notices in the bundle |
| 3, tests | `dd09f60c` | tests for the pane, its states and the dialogs |
| 3 | `0512376b` | the server's pane, the dialogs, TESTING.md |
| after 3 | `90dbc01b` | the start of SFTP on a connection moved into `remote.go`, no change of behaviour |

## Verification

- Task 1: its named tests pass with the race detector. The suites of `internal/sshconn`, `internal/daemon` and the root package pass twice in a row with it. The terminal's own tests are unmodified.
- Task 2: its eight named tests pass, `verify-bundle.test.sh` 53 of 53, `go mod verify` clean, pkg/sftp `v1.13.13 false`. The commit moves one line in go.mod and none in go.sum.
- Task 3: 170 frontend files with 3231 tests, `tsc` and the build pass.
- Go, all packages except `internal/desktop`, with `-race -short -count=1`: pass. It ran before `90dbc01b`; after it the whole `internal/sftptab` suite and Task 2's named tests passed again.
- `go vet ./...` and gofmt on the changed files: clean. The three gates: clean.

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 1 - Bug] An SFTP reader and the end of a sign-in raced**
- **Found during:** Task 1, by the race detector. `end()` cleared the typed secrets while the first packet did the same. It now does so under the lock.
- **Commit:** `5dafe512`

**2. [Rule 1 - Bug] An ssh that ended by itself was reported as cancelled**
- **Found during:** Task 1. The end of the stream is now told only after ssh has ended, so the real cause counts.
- **Commit:** `5dafe512`

**3. [Rule 3 - Blocking] An existing test pinned one exact line of App.tsx**
- App.test.tsx checked the text of the `tabs=` line, which now also carries the waiting mark. It still checks that the names come from the session list.
- **Commit:** `dd09f60c`

### Other differences

- Task 1's tests and code were written together. Its test commit doesn't compile alone, so it never showed a failing run by itself. The tests of Task 3, and the new cases for the notices, were seen failing first.
- `frontend/src/lib/fileList.ts`, its test, `internal/sshconn/key.go`, `askpass_darwin.go` and `App.test.tsx` were changed though the plan doesn't list them. `names.go`, `askpass_test.go` and `signin_test.go` are listed and needed no change.
- The `saved_key` state is already there and tested in Go; 30-03 was to bring saved sign-ins.

### Choices UI-SPEC does not cover

- A first-connect or yes-or-no question of a jump host keeps its own dialog and adds the sentence about a server on the way. Every other question of a jump host is "Needs an Answer".
- "No" in the yes-or-no dialog answers ssh, which then goes on without it. Esc ends the attempt.
- "Accept updated hostkeys?" that comes after the server's first packet gets no dialog; the keys just aren't renewed.
- The terminal's hint about macOS's Local Network setting isn't shown for SFTP, only ssh's "No route to host".
- A Return that is still held down answers no dialog.
- ssh's text can be reached with Tab, so the keyboard can scroll it.
- **Upload** and **Download** don't exist yet, so there is nothing to disable; 30-04 brings them.

## Shortcuts

- The server's list stops being shown at 10,000 items, but pkg/sftp reads the folder in full first. A listing without end can use up the app's memory (accepted in the plan, T-30-13).

## Not proven

- Nothing of this has run in the real app or against a real sshd. Sign-ins by dialog, a changed key on a jump host and VoiceOver are M-269 and M-267, in 30-08. No jump host was used on this Mac.
- The page was looked at only in headless Chromium with a fake bridge (1100 x 640 in Light and Dark, 800 x 600 in Light), not in WebKit.
- A connection that drops shows Couldn't Connect and the list goes away; the banner and Reconnect are 30-03.

## Self-Check: PASSED

The named files exist and the eight commits are on the branch.
