---
phase: 30-sftp-browser-and-transfers
plan: 05
subsystem: sftp
tags: [sftp, transfers, folders, updater, quit, wails, react, go]

requires:
  - phase: 30-04
    provides: "One write routine for a file, rows with questions, Cancel and Retry, and Tabs.Unfinished"
provides:
  - "internal/sftptab/folder.go: whole folders up and down, Merge, Retry of what is missing, Tab.Details"
  - "One answer for all conflicts of the same kind, for what was started together"
  - "Tabs.BeginInstall and EndInstall; EndWithin, the limit for the end of all tabs"
  - "updater.Service.MayInstall, asked between the check and the install"
  - "Bindings SFTPTransferDetails and UnfinishedSFTPTransfers; the close question, the quit dialog's line, the update's alert"
  - "TESTING.md M-273"
affects: [30-06, 30-07, 30-08, 30-09, 31]

actuals:
  tokens: 57226
  tasks: 3
  commits: 10
commits: 10
plan_head_before: 56e733433700f79aae6756af750f6c7870941ae1
plan_head_after: ada7186d99106259b2c3b2a51031d2ed64e91568

tech-stack:
  added: []
  patterns:
    - "A count that decides something and the refusal that follows from it happen under one lock (Tabs.mu)"
    - "A dialog waits for Go only for a limited time, and then uses what the page knows"

key-files:
  created:
    - internal/sftptab/folder.go
    - internal/sftptab/folder_test.go
    - frontend/src/components/TransferDetailsDialog.tsx
    - frontend/src/components/__tests__/TransferDetailsDialog.test.tsx
  modified:
    - internal/sftptab/transfer.go
    - internal/sftptab/place.go
    - internal/sftptab/tab.go
    - internal/sftptab/transfer_test.go
    - internal/sftptab/write_test.go
    - internal/updater/service.go
    - internal/updater/selfinstall_test.go
    - app.go
    - app_sftp.go
    - app_sftp_test.go
    - app_update.go
    - app_update_test.go
    - frontend/src/App.tsx
    - frontend/src/components/ConflictDialog.tsx
    - frontend/src/components/FilePane.tsx
    - frontend/src/components/QuitConfirmModal.tsx
    - frontend/src/components/SftpTab.tsx
    - frontend/src/components/TransferList.tsx
    - frontend/src/style.css
    - frontend/src/wailsjs/go/main/App.d.ts
    - frontend/src/wailsjs/go/main/App.js
    - TESTING.md

key-decisions:
  - "The end of all tabs takes at most 4 seconds, because an installer kills the app 5 seconds after it told it to quit"
  - "A logout clears up SFTP tabs too: nothing of the app runs after macOS's question whether it may quit"
  - "The question before an update is asked after the download was checked, so Not Now keeps a finished download"
  - "Replace for all never covers a file that changes again between the look and the swap"

patterns-established:
  - "Every dialog of the page that belongs to an SFTP tab steps aside for the close and the quit question, and comes back"

requirements-completed: []  # SFTP-03, 04, 05, 09 and 10 stay open: 30-09 closes them

coverage:
  - id: D1
    description: "Folders go up and down whole, merge, fail in part, and say what is missing"
    requirement: "SFTP-03"
    verification:
      - kind: integration
        ref: "TestFolder_*, TestTransfers_Details, TransferDetailsDialog.test.tsx, TransferList.test.tsx"
        status: pass
    human_judgment: true
    rationale: "Thousands of files over a real network are M-273, in 30-09"
  - id: D2
    description: "Retry copies what is missing"
    requirement: "SFTP-04"
    verification:
      - kind: integration
        ref: "TestTransfers_RetryFolder, _RetryFailed"
        status: pass
    human_judgment: false
  - id: D3
    description: "One answer covers all conflicts of the same kind and never the risky ones"
    requirement: "SFTP-05"
    verification:
      - kind: integration
        ref: "TestTransfers_ApplyToAll, _ApplyToAllNever, ConflictDialog.test.tsx"
        status: pass
    human_judgment: false
  - id: D4
    description: "Closing a tab, quitting and installing an update say what they end, and ask first"
    requirement: "SFTP-09"
    verification:
      - kind: integration
        ref: "TestUpdate_TransfersAsk, TestUpdate_NoNewTransfers, TestTransfers_Install, TestDownload_MayInstall, App.sftp.test.tsx, QuitConfirmModal.test.tsx"
        status: pass
    human_judgment: true
    rationale: "A real installer, the native alert and a real logout are M-273, in 30-09"
  - id: D5
    description: "However the app ends, no ssh and no half file on the Mac is left, inside the time the app has"
    requirement: "SFTP-09"
    verification:
      - kind: integration
        ref: "TestQuit_EndsTabs, TestTransfers_CloseAll"
        status: pass
    human_judgment: true
    rationale: "A real logout is M-273, in 30-09"

duration: 78min
completed: 2026-12-29
status: complete
---

# Phase 30 Plan 05: Whole Folders, and Nothing Ends Unasked Summary

**Whole folders go both ways, merge, and say what is missing; closing a tab, quitting and installing an update ask before they end a transfer, and the app's end clears up in at most 4 seconds. Proven against macOS's own sftp-server, a fake installer and a fake alert, not yet in the real app.**

## Commits

| Task | Commit | What |
|------|--------|------|
| 1, tests | `44067b2f` | tests for whole folders |
| 1 | `2b14f88a` | whole folders up and down |
| 2, tests | `b6c5005a`, `d7ae8e1c` | tests for Apply to all, Retry and Details, in Go and in the page |
| 2 | `586ef2b1` | Apply to all, Retry of what is missing, Details |
| 2, fix | `9d457169` | a file that goes on changing is asked about again |
| 1 and 2, notes | `31c32ee4`, `03cfd7f2` | notes for Task 3; many small files are measured in 30-08 |
| 3, tests | `30efe0e5` | tests for closing, quitting and updating |
| 3 | `ada7186d` | the questions, the limit, the refusal during an install |

Tasks 1 and 2 in detail, with their nine deviations and everything that can be lost, left behind or left out: 30-05-TASKS12-NOTES.md. Task 3 changed two things in the code they built on: the end of the tabs (below) and the start of a transfer, which can now be refused.

## The time limits

| Who ends the app | Time it gives | Where |
|---|---|---|
| An installer that puts another copy in place, or rolls back: SIGTERM, then SIGKILL | **5 s** | `updater.StopWait` |
| The new version after an update, for the old one to quit | 20 s | `updater.QuitWait` |
| macOS at a logout | not in our code; about 45 s from memory, not checked | |
| Quit Everything | none from outside | |

Before, the end of the tabs had no hard limit: usually up to 5 s, all that an installer gives. Now it has one deadline, `sftptab.EndWithin`, of **4 s**, for any number of tabs:

1. All transfers are cancelled at once. They get up to 2 s to remove their unfinished copies, or to finish a replacement that is in its last step. This time is not shorter than before.
2. ssh is told to end, which takes 1.5 s at worst (then it is killed) and 0.5 s more if something else holds its pipes.
3. Whatever still isn't over at 4 s is left.

None of this is a fixed wait: with nothing running it takes no time. Measured with two downloads from a server that hangs: 2.1 s, and 3.6 s when ssh hangs as well. The rest of the quit has at least 1 s. An app's end that begins while the user is closing a tab waits for that tab too.

## Verification

- The four named tests of Task 3 pass with the race detector. TestQuit_EndsTabs and the root package's SFTP and update tests passed five times in a row.
- Stress: all `TestTransfers_*`, `TestWrite_*` and `TestFolder_*` with the race detector, in 4 processes at once, 12 times each: all pass.
- Go, all packages except `internal/desktop`, with `-race -short -count=1`, on `ada7186d`: pass, 18 packages with tests, no data race. `go vet` over the same packages and gofmt: clean.
- 173 frontend files with 3355 tests, `tsc` and the build pass.
- The three gates: clean at both commits. TESTING.md's counts equal `git ls-files` (319, 173, 10, 3; 505 in all). M-273 is in it, not run yet.
- The existing update tests are unchanged and pass.
- Task 3's tests were seen failing first, against empty functions. In that run the three cases of TestQuit_EndsTabs other than the power off failed only on the count: ssh and copies were cleared up before this task too.
- **No mutation checks**, as ordered.

## Deviations from Plan (Task 3)

### Auto-fixed Issues

**1. [Rule 2 - Missing critical] The end of the tabs could take longer than an installer waits**
- It waited for ssh without a limit. Now everything shares one deadline of 4 s.
- **Files:** internal/sftptab/tab.go. **Commit:** `ada7186d`

**2. [Rule 2 - Missing critical] A logout cleared up nothing**
- macOS ends the app right after `onSystemPowerOff`; `shutdown` doesn't run. Unfinished copies stayed on the Mac. It now ends the tabs as every other way does.
- **Files:** app.go. **Commit:** `ada7186d`

**3. [Rule 1 - Bug] The app's end didn't wait for a tab that was just being closed**
- Its copy could be left behind when the app ended at that moment.
- **Files:** internal/sftptab/tab.go. **Commit:** `ada7186d`

### Other differences

- After **Cancel Transfers and Install** the app waits up to 2 s for the copies to be removed and then installs anyway. A server that hangs can't hold an update; the app's end clears up once more.
- A Retry during an install doesn't start; its row says why and keeps Retry.
- If Go gives no count within 2 s, the quit dialog has no line about transfers (planned), and closing a tab uses the count the page already has.
- **Closing…** lasts at most 6 s, also if Go never answers.
- FilePane.tsx and its test changed though the plan doesn't list them: the refusal during an install needs its own words, not "Couldn't start the upload". SftpTab.tsx is listed and needed no change for Task 3.
- QuitGUIOnly can't run without a window. The test reads its text: it doesn't touch SFTP.

## How a transfer can still end without a question

- Logout, restart and shutdown, by design.
- SIGTERM: another copy of Portty that the user told to replace the installed one, a rollback of a failed update, or `kill`.
- A force quit, a crash, a power cut, a lost link.
- A transfer that starts between the question and the answer is cancelled with the others.
- Go doesn't answer the count within 2 s: Quit Everything then doesn't mention transfers, and a tab closes at once if the page thinks nothing is unfinished.

## How an update, a quit or a logout can be held up

- An update: by its own question, until somebody answers (accepted, T-30-35). The running Portty goes on working. An alert that can't be shown means Not Now. Cancelling adds 2 s at most.
- Quit Everything: 4 s for the tabs, then as before up to 1 s for a busy daemon and the daemon's own answer.
- A logout or SIGTERM: 4 s at most. While a native alert is open, macOS may hold a logout back. That was so for every alert before; not checked.
- ⌘Q needs a page that answers, as before.

## What can be left behind at the app's end

- An unfinished copy on the server, if the server doesn't answer within the 2 s. Portty doesn't know it after the restart.
- On the Mac only if the disk itself hangs beyond 4 s, or after SIGKILL.
- After a replacement that was in its gap for longer than 2 s: the whole new file, under its hidden name.

## Not proven

- The real app: the native alert, a real installer, a real logout, the window coming to the front. M-273, in 30-09.
- **Esc in the update's alert.** UI-SPEC wants Not Now for Return and Esc. Wails gives a button one key only, and Return wins, so Esc probably does nothing. In deferred-items.md and M-273.
- Folders of thousands of files over a real network, a real sshd, exFAT, macOS asking about a downloaded app: M-271 to M-273.
- How slow many small files are: calculated, not measured (deferred-items.md).

## Self-Check: PASSED

The named files exist and the ten commits are on the branch.
