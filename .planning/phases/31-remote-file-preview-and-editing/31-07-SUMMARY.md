---
phase: 31-remote-file-preview-and-editing
plan: 07
subsystem: sftp
tags: [editor, macos-apps, file-watching, crash-recovery, dialogs]

requires:
  - phase: 31-05
    provides: "Questions of a save, AnswerSFTPEdit, Get Server's Version"
  - phase: 31-06
    provides: "Edits without an editor: list, rows, Upload, Discard; CountEdits, BeginInstall, keepText"
provides:
  - "Open in {app}: a server's text opens in the Mac's app for text, and every save there is uploaded"
  - "Tabs.look: what counts as a save, whichever way an app saves"
  - "Tabs.lastLooks: a save right before a tab, Portty or an update ends is counted and kept"
  - "Stop Uploading, Upload Again and Discard for a file that an app has; SaveSFTPEditAgain"
  - "One editor per file: Opened.Other and Opened.Closed, and Show in the message"
  - "Get Server's Version for an app, in a new copy; SFTPEditAnswer.app and .problem"
affects: [31-08, 31-09, 31-10]

actuals:
  tokens: 60859
  tasks: 3
  commits: 12
commits: 12
plan_head_before: db4e741f518ca798ae4d1f44e2b80ebc5c27bbca
plan_head_after: 0a2b6ea2033055b863d808b3771b5bce1037cb7c

tech-stack:
  added: []
  patterns:
    - "One goroutine looks at every copy once a second and asks the disk, not macOS, for news"
    - "A content counts when two looks saw the same stamp and the stamp is still the same after the reading"
    - "Portty never removes, replaces or writes to a copy that an app may have open; only Discard Edit removes one"

key-files:
  created:
    - openwith_darwin.go
    - openwith_darwin.m
    - openwith_darwin_test.go
    - internal/sftptab/appcopy.go
    - internal/sftptab/appcopy_test.go
  modified:
    - internal/sftptab/edits.go
    - internal/sftptab/editquestion.go
    - internal/sftptab/kept.go
    - internal/sftptab/open.go
    - internal/sftptab/tab.go
    - internal/sftptab/transfer.go
    - app_edits.go
    - app_sftp.go
    - frontend/src/App.tsx
    - frontend/src/components/FilePane.tsx
    - frontend/src/components/SftpTab.tsx
    - frontend/src/components/TransferList.tsx
    - frontend/src/components/KeptEditsDialog.tsx
    - TESTING.md

key-decisions:
  - "The copy has no mark of a download (fact quarantine-open is FAIL), and no execute permission"
  - "TextEdit is refused .html and .htm only, since only those were measured"
  - "Portty's editor closes for the app only when its text is as on the server; an edit never moves from one to the other"
  - "Discard of a file that an app has works only after a failure, and not when the app has saved since"

requirements-completed: []

coverage:
  - id: D1
    description: "A server's text opens in the Mac's app for text, named by Portty, and a save there uploads it with a visible state"
    requirement: "FILE-02"
    verification:
      - kind: unit
        ref: "appcopy_test.go#TestAppCopy_OpenAndSave, #TestAppCopy_Refusals, #TestAppCopy_OnDiskFirst; app_edits_test.go#TestSFTP_AppNeverFromThePage; FilePane.open.test.tsx; TransferList.test.tsx"
        status: pass
      - kind: manual_procedural
        ref: "TextEdit, VS Code and vim, M-283 (31-10)"
        status: unknown
    human_judgment: false
  - id: D2
    description: "Every way of saving is uploaded once, whole, and twice in a row; what can't be uploaded is said in the row"
    requirement: "FILE-03"
    verification:
      - kind: unit
        ref: "appcopy_test.go#TestWatch_*"
        status: pass
      - kind: manual_procedural
        ref: "Real apps, M-283 (31-10)"
        status: unknown
    human_judgment: false
  - id: D3
    description: "A changed or missing file, a failure and a lost link behave as in Portty's editor, and no file under an open editor is changed"
    requirement: "FILE-05"
    verification:
      - kind: unit
        ref: "editquestion_test.go#TestAppQuestion_Server, #TestAppQuestion_Rest; appcopy_test.go#TestAppCopy_OtherServer; App.edits.test.tsx"
        status: pass
    human_judgment: false
  - id: D4
    description: "A save right before the end of a tab, of Portty or before an update is counted and kept"
    requirement: "FILE-06"
    verification:
      - kind: unit
        ref: "appcopy_test.go#TestWatch_LastLook, #TestWatch_FoundLater"
        status: pass
    human_judgment: false
  - id: D5
    description: "No copy can be executed, and the page can't name an app or a path"
    requirement: "FILE-07"
    verification:
      - kind: unit
        ref: "appcopy_test.go#TestAppCopy_OpenAndSave; openwith_darwin_test.go; app_edits_test.go#TestSFTP_AppNeverFromThePage"
        status: pass
      - kind: manual_procedural
        ref: "Hostile files in real apps, M-279 (31-10)"
        status: unknown
    human_judgment: false
  - id: D6
    description: "One file is in one of the two editors at a time, and the message leads to what has it"
    requirement: "FILE-02"
    verification:
      - kind: unit
        ref: "appcopy_test.go#TestAppCopy_OneEditor, #TestAppCopy_TypedMeanwhile, #TestAppCopy_Twice; App.edits.test.tsx; FilePane.open.test.tsx"
        status: pass
    human_judgment: false

duration: several sessions, not measured
completed: 2026-12-30
status: complete
---

# Phase 31 Plan 07: A Server's File in a Mac App Summary

**A server's text file opens in the Mac's own text editor, every save there goes back to the server however the app saves, and questions, failures and stopping work as in Portty's editor.** No real app was started for this: that is M-283 and M-279 in the VM (31-10).

## What works now

- **Open in {app}** by menu, ⌘E, or the button in four refusals. A file that is open there already opens again, the same copy, without a download.
- **A row under the panes** for each such file: **Open in**, **Uploading…**, **Saved on the server at**, **Not uploaded: {reason}**, **Waiting for your answer**.
- **Stop Uploading**: later saves stay on this Mac. **Upload Again** after a failure. **Details…** opens the list, where a failed one can also be saved elsewhere or discarded.
- **Get Server's Version** puts the user's version in Downloads, opens the server's in a new window of the app, and says to close the older one.
- **One editor per file.** Portty's editor closes for the app when it has no changes; in every other case a message says what has the file, and **Show** goes there.

## Task Commits

1. **Task 1: opening, first saves, rows** - `563e9828`, `b772f455` (test), `78de6397`, `0147a3e9` (feat), `9f1d85cc` (notes)
2. **Task 2: every way of saving, the last look** - `2fb65e46` (test), `03b9ece7` (feat)
3. **Task 3: questions, stopping, one editor per file** - `a96a3c6a`, `f9977c70` (test), `4570958d`, `7a6f5d95` (feat), `0a2b6ea2` (TESTING.md)

## Checks

On the code of `7a6f5d95`, Go 1.26.11. GitHub's Build doesn't run for this branch, so these are the only results.

| Check | Result |
|-------|--------|
| Task 2's twelve named tests and three more, three times with -race | 45 of 45 passed |
| Task 3's seven named tests and two more, and the `TestWatch_*` again, three times with -race | all passed |
| Go with -race -short, without internal/desktop and internal/daemon, beside vitest and the page's build | all 17 packages with tests passed (eleven from Go's cache: nothing they depend on changed) |
| internal/daemon alone, -race -short, no cache | passed (272 s) |
| internal/desktop | **not run** (left out as the plan says; nothing in it changed) |
| vitest | 188 files, 3,889 tests: two runs in a row all passed at the end; two runs before them had one failure each, see below |
| tsc and the page's build; go build, go vet, gofmt | clean |
| Share removal, brand and traceability gates | clean at each commit |

## Ways a save can still be missed

"Missed" means that it isn't uploaded and nothing says so at once. The text is where the app put it.

1. **After Stop Uploading, after its SFTP tab closed, or after Portty quit.** Listed at the next start of Portty, not before. The same goes for the older window after Get Server's Version.
2. **After an opening that was cancelled or that macOS said failed,** when the app got the copy all the same; also for the new copy of Get Server's Version when its question was cancelled or its tab closed while macOS was opening it.
3. **Save As, or a copy that is moved or renamed.** Portty watches one name in one folder. A copy that is missing isn't said to be.
4. **This Mac's disk hangs** at the moment a tab or Portty ends: the last look has 0.4 seconds, and then the question counts without it.
5. **A row can say Saved while a newer save is up to two seconds old.** The next look uploads it.

## Ways a text can be lost

1. **Discard Edit**, which says so. It is refused when the app saved again after the failure that the row shows.
2. **An unfinished state on the server, for a moment:** an app that stops for over two seconds in the middle of writing, or leaves the file empty for over five, has that uploaded. The next look uploads the rest. If Portty ends or the link goes in between, the server keeps the unfinished state; the whole text is on this Mac.
3. **A write into the file that is cut off** (only after **Write into File**): as in 31-05. The text is on this Mac.
4. **Overwrite** loses the server's version, as it says.

No order of events was found in which this code deletes the only copy of a text without one of these.

## Ways a copy could run something

1. The Mac's app for text is what the user or another app made it. One that runs what it opens would run a server's file, and Portty can't tell.
2. VS Code with a `.code-workspace` file that has a task for opening: VS Code asks about trust first. To be seen in M-279.
3. A copy has no mark of a download. It can't be executed as it is, but **Save As** or `chmod` by the user makes a file that macOS doesn't warn about.
4. TextEdit draws other formats than `.html` and `.htm` too. What it does with `.xhtml`, `.webarchive` and `.rtf` isn't measured, so they aren't refused; M-283 has a step for it.

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 1 - Bug] The size of an app's edit could be that of an earlier upload**
- **Found during:** Task 2, by `TestWatch_DuringUpload`. The question's **Yours: {size}** and the row were wrong after a longer text was replaced by a shorter one.
- **Commit:** `03b9ece7`

**2. [Rule 2 - Missing] The loss of the link took away the message to close the older window**
- **Found during:** Task 3. It stays now until the user dismisses it or opens another folder.
- **Commit:** `7a6f5d95`

### Different from the plan's text

- **The last look** (`TestWatch_LastLook`) was added by the review of Task 1.
- Looks are counted instead of time as an input: there is at least a second between two, so five are the five seconds.
- The same content saved once more is uploaded again when the last upload failed. Marks that macOS or a backup sets are no save.
- The row also says when a copy can't be read or is over 20 MB.
- **Discard** of a file that an app still has is allowed after a failure, without Stop Uploading first. A question open for it is answered first.
- When the app doesn't open the server's version, the message also says that the user's version is in Downloads by then (31-UI-SPEC.md, section 6).
- Get Server's Version is refused with the reason in its question when the file became read-only, or when TextEdit would rewrite it.
- If the app's copy can't be written to this Mac's disk, Portty's editor without changes has closed all the same. Nothing of it is lost.
- Five more Go tests than named: `TestWatch_CantRead`, `_FoundLater`, `_LastLook`, `TestAppCopy_TypedMeanwhile`, `_SaveAgain`. `TestAppCopy_NotBoth` of Task 1 became `TestAppCopy_OneEditor`.
- `edits_test.go`, `app.go`, `style.css`, `TabBar.tsx` and `EditQuestionDialog.tsx` are unchanged; `kept.go`, `transfer.go` and `KeptEditsDialog.tsx` changed.
- Task 1: 31-07-TASK1-NOTES.md.

## Failed once, passed later

Both are page tests from earlier plans, and neither the tests' steps nor the code they are about changed here.

- **App.connections.test.tsx, "says which key file is missing, and Edit… opens the sheet"**: hit vitest's limit of 5 s in the run beside the Go tests. Passed in the three full runs after it.
- **App.editor.test.tsx, "closing an editor with changes › says what becomes of them: not uploaded"**: failed in the next run. Cause: the editor's safety copy comes 0.8 s after the last key, and the test clears its list of calls after that when the Mac is slow. With a pause of 1.1 s at that place the test fails in exactly this way each time. The app does what it should. Not changed here; in deferred-items.md.

## Unproven

- Everything with a real app: how macOS opens a copy in the named one, how TextEdit, VS Code and vim with a window save, what macOS says of an app that won't start. M-283 and M-279, 31-10. The tests use the same code with a stand-in that writes into the copy; `/usr/bin/vim` in silent mode is the one real editor in them.
- Real servers and a link that dies during a write: M-281, 31-10.
- The rows, **Show** and the messages in the real web view: jsdom only.

## For 31-08

- `EditCounts.InApps` and `App` are still 0 and empty.
- Copies that are stopped, cancelled or replaced are in no list. Only a start compares them; the other two moments are 31-08's.
- **Upload** for a kept edit of an app whose copy can't be read does nothing visible.

## Next

31-08: the choice of the app, old copies, and the counts.

## Self-Check: PASSED
