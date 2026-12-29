---
phase: 30-sftp-browser-and-transfers
plan: 04
subsystem: sftp
tags: [sftp, transfers, conflicts, data-safety, wails, react, go]

requires:
  - phase: 30-03
    provides: "An SFTP tab whose link can be lost and come back to the same folder"
provides:
  - "internal/sftptab: writeFile, the one routine that writes a file on either side; fill, its half for Phase 31"
  - "internal/sftptab/transfer.go: rows, questions, Cancel, Retry; Tab.Transfer, Transfers, AnswerConflict, CancelTransfers, RetryTransfers, ClearTransfers; Tabs.Unfinished"
  - "Bindings StartSFTPTransfers, SFTPTransfers, AnswerSFTPConflict, CancelSFTPTransfers, RetrySFTPTransfers, ClearSFTPTransfers; sftp:state carries transfers, conflict, macGot, serverGot"
  - "TransferList and ConflictDialog; Upload and Download in both panes"
  - "TESTING.md M-271 and M-272"
affects: [30-05, 30-06, 30-07, 30-08, 31]

actuals:
  tokens: 61406
  tasks: 3
  commits: 8
commits: 8
plan_head_before: 8d2497f636a3d04633dd3a152e500e40c476e9c1
plan_head_after: 14fa8d7e2e9ebec94983d2ac185febae4c88656f

tech-stack:
  added: []
  patterns:
    - "A row that asks holds no goroutine and no place: its question is state on the row, and the answer makes it wait its turn again"
    - "The page gets counts by event and fetches only the rows it draws, one call at a time"

key-files:
  created:
    - internal/sftptab/write.go
    - internal/sftptab/place.go
    - internal/sftptab/transfer.go
    - internal/sftptab/write_test.go
    - internal/sftptab/transfer_test.go
    - frontend/src/components/TransferList.tsx
    - frontend/src/components/ConflictDialog.tsx
    - frontend/src/components/__tests__/TransferList.test.tsx
    - frontend/src/components/__tests__/ConflictDialog.test.tsx
  modified:
    - internal/sftptab/tab.go
    - internal/sftptab/remote.go
    - internal/sftptab/names.go
    - internal/updater/install.go
    - app_sftp.go
    - frontend/src/App.tsx
    - frontend/src/components/SftpTab.tsx
    - frontend/src/components/FilePane.tsx
    - frontend/src/lib/fileList.ts
    - frontend/src/style.css
    - frontend/src/wailsjs/go/main/App.d.ts
    - frontend/src/wailsjs/go/main/App.js
    - TESTING.md

key-decisions:
  - "A question stays on show until it is answered or over, also when an earlier row starts to ask, so it never changes under a click"
  - "The total under the tab counts the bytes of finished rows too, so the line never jumps back when a file is done"
  - "A selection with a folder in it can't be started at all until 30-05, in the page and in Go, so nothing is left out without a word"

patterns-established:
  - "Lock order in internal/sftptab: Tabs.mu, Tab.mu, pane.mu. Start and Retry hold Tabs.mu, so a count of what is unfinished and a new start can't cross"

requirements-completed: []  # SFTP-03, 04, 05, 09, 10, 11 and 12 stay open: 30-09 closes them

coverage:
  - id: D1
    description: "Selected files go up or down, several at once, each with its own row, progress, Cancel and end"
    requirement: "SFTP-03"
    verification:
      - kind: integration
        ref: "TestTransfers_Order, _Items, _Progress, _Folders, TestSFTP_TransferEndToEnd, TransferList.test.tsx, App.sftp.test.tsx"
        status: pass
    human_judgment: true
    rationale: "Large files, speed and the real window are M-271, in 30-08"
  - id: D2
    description: "Cancel works at once also on a server that hangs, and Retry copies from the start"
    requirement: "SFTP-04"
    verification:
      - kind: integration
        ref: "TestTransfers_Cancel, _CancelStalled, _Retry"
        status: pass
    human_judgment: false
  - id: D3
    description: "Nothing that exists is replaced without an answer, and no Return gives that answer"
    requirement: "SFTP-05"
    verification:
      - kind: integration
        ref: "TestTransfers_Conflict, _AskedAgain, _NoSwapAsksEvenAfterAll, _Owner, TestWrite_RaceNew, TestWrite_RaceReplace, ConflictDialog.test.tsx"
        status: pass
    human_judgment: true
    rationale: "A server without the swap, exFAT and another user's file are M-272, in 30-08"
  - id: D4
    description: "No real name ever holds half a file; the whole new file that a cut in the gap leaves is never removed, and its row names it"
    requirement: "SFTP-09"
    verification:
      - kind: integration
        ref: "TestWrite_CancelAndCut, TestWrite_CutInTheGap, TestTransfers_KeptPart, _LostLink, _Close"
        status: pass
    human_judgment: true
    rationale: "A real network cut in the gap is M-272, in 30-08"

duration: 52min
completed: 2026-12-29
status: complete
---

# Phase 30 Plan 04: Files Up and Down Summary

**Files go both ways through one write routine that never leaves half a file under a real name, with a row, a Cancel and a Retry for each and a question before anything is replaced. Proven against macOS's own sftp-server and a test server on 127.0.0.1, not yet in the real app.**

## Commits

| Task | Commit | What |
|------|--------|------|
| 1, tests | `a9577e3d` | tests for writing one file |
| 1 | `721df8c7` | the write routine |
| 1, notes | `dfcde1b4`, `29bff8cd` | notes for Tasks 2 and 3, and the review |
| 2, tests | `02025bfb` | tests for the rows, questions, Cancel and Retry |
| 2 | `3900b2f1` | the rows in Go |
| 3, tests | `8b80536f` | tests for the list, the dialog and the buttons |
| 3 | `14fa8d7e` | the page, TESTING.md |

Task 1 in detail, with its errors and how to use it: 30-04-TASK1-NOTES.md. write.go and place.go did not change after its review.

## Verification

- Task 1: its 19 named tests pass with the race detector. **Its two mutation checks were not run.** The session's permission check refused the command; the review accepted them by reading.
- Task 2: its 16 named tests pass three times in a row with the race detector. All `TestTransfers_*` also passed 40 times in a row, and 10 times on one processor.
- Task 3: 172 frontend files with 3310 tests, `tsc` and the build pass. A test for each of the ten cases of the dialog says that Skip is the only default.
- Go, all packages except `internal/desktop`, with `-race -short -count=1`, on the code of `14fa8d7e`: pass, 18 packages with tests, no data race. `go vet` over the same packages and gofmt: clean.
- internal/sftptab with `-race`: 19.7 s before Task 2, 19.4 and 19.8 s after.
- The three gates: clean at every commit. TESTING.md's counts equal `git ls-files`.
- Tests were seen failing first: Task 2's all at their start, against empty functions; Task 3's 66 new or changed ones, against two empty components.

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 2 - Missing critical] A server that calls every name taken could hold a cancelled row for good**
- **Found during:** Task 2. `keepBoth` tries names until one is free. It now stops with the row's context.
- **Files:** internal/sftptab/names.go, names_test.go. **Commit:** `3900b2f1`

**2. [Rule 1 - Bug] Two fixtures sent a tab's state without its new fields**
- **Found during:** Task 3. Go always sends them, so the page does not guard against their absence.
- **Files:** App.saveSignIn.test.tsx, App.connections.test.tsx. **Commit:** `14fa8d7e`

### Other differences

- A question doesn't wait on a channel in a goroutine. It is stored on its row and the goroutine ends. What the user sees is as planned.
- The total's bytes count finished rows of the list too, not only unfinished ones as UI-SPEC section 1 says. Otherwise the line under the tab jumps back with every finished file. One condition in `tell` changes it.
- The dialog has one case more than UI-SPEC: a pipe, socket or device has the name. Its words are mine: "Something that is no file and no folder has this name, and Portty can't replace it. Keep Both saves the new one as “…”."
- For a link on the server the dialog names the file that really changes, not the link's own text.
- Rows and totals say whether a retry is possible (`retry`), so the page need not guess.
- `AnswerSFTPConflict` already takes `all` and ignores it. There is no checkbox until 30-05.
- A selection with a folder in it can't be started: the button and the menu item are off, and Go refuses it.
- When a button of the list goes away while it has the focus, the rows get it, not the next button. A second Return after Cancel All would else press Clear List.
- The second click of a double-click answers nothing in the dialog: the next question can stand in the same place.
- FilePane.test.tsx, lib/fileList.ts and the two fixtures changed though the plan doesn't list them. TabBar.tsx is listed and needed no change.
- Tests beyond the plan: `TestTransfers_Close`, and "Upload and Download" in FilePane.test.tsx.

## How a file can be lost, left behind or reported wrongly

Lost (all from the write routine, Task 1's notes have the details):
- What another program writes to the old file in the instant between the last look and the swap; on a server also a change of the same length within the same second.
- On a server that isn't OpenSSH, or whose disk has no hard links: a file that turns up between the last look and the rename.
- On a server without the swap: an empty folder that takes the name right in the gap.
- On a Mac disk without the exclusive rename: what another program writes into the empty claim.
- A power cut soon after a new file got its name.

Left behind:
- The whole new file after a cut in the gap, on purpose. Its row names it; Clear List and closing the tab end that note, not the file.
- An unfinished copy on the server after a cut. It is removed after Reconnect, but only if the tab still leads to the same server and port. It stays for good if the tab is closed first or Portty ends.
- An unfinished copy whose removal the disk or the server refuses. Its row names it, nobody tries again.

Reported wrongly:
- A new file whose last step was sent and not answered counts as failed though it may be there with its whole content. Retry then asks about the name.
- A folder that is being opened at the very moment a file lands in it can miss that file until Refresh.
- For an upload, the progress is up to 2 MB ahead of the server.

## For the next plans

- 30-05: `Tabs.Unfinished` counts under the same lock as Start and Retry, so the start of an install can take its place there. Closing all tabs takes at most about 5 s, for any number of tabs. The installer waits 20 s for the app to quit, but a GUI that gets SIGTERM has only 5 s before SIGKILL.
- 30-05: `batch` on a row is what was started together; `Target.Item` already names a folder in the folder on show (for drops, 30-06).

## Not proven

- The real app, a real network, a real sshd, exFAT, a really full disk, a file larger than memory and another user's file: M-271 and M-272, in 30-08.
- The page was looked at only in headless Chromium with a fake bridge (1100 x 640 in Light and Dark, 800 x 600 in Light), not in WebKit and not with VoiceOver. A long text about a copy that is left is cut off there; the tooltip has all of it.

## Self-Check: PASSED

The named files exist and the eight commits are on the branch.

## Review by the main session (2026-12-29)

The code was read in full; no fault found. The full Go run failed once in `TestTransfers_NoSwapAsksEvenAfterAll`: rows run at once, so either can ask first, and the test wanted one order. Stress runs then showed that `TestTransfers_Unfinished` cancelled a row that sometimes hadn't asked the server yet. Both were mistakes of the tests and are fixed; the app's code is unchanged. After that: 150 runs of the two, and 48 runs of all `TestTransfers_*` and `TestWrite_*` in four processes at once, all with -race, pass.

For 30-05: the sentence for a pipe, socket or device in ConflictDialog becomes "Something other than a file or folder has this name, so Portty can't replace it. Keep Both saves the new one as “…”."
