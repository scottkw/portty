---
phase: 31-remote-file-preview-and-editing
plan: 06
subsystem: sftp
tags: [editor, crash-recovery, quit, update, dialogs]

requires:
  - phase: 31-05
    provides: "Questions of a save, AnswerSFTPEdit, closeAsk and askToClose, Edit.Cut"
  - phase: 30-05
    provides: "The questions about unfinished transfers at closing, quitting and updating, and EndWithin"
provides:
  - "Edits Not on the Server: list, start banner and rows, with Upload, Save a Copy and Discard"
  - "Opening a file that has such an edit asks first"
  - "Tabs.CountEdits / SFTPEditCounts: what a tab, a connection or the app takes with it"
  - "BeginInstall and EndInstall hold uploads of edits back too"
  - "Event edits:keep, answered with SFTPEditsKept: the page's newest texts before an update asks"
  - "One question for transfers and edits at closing, quitting, updating and deleting a connection"
affects: [31-07, 31-08, 31-09, 31-10]

actuals:
  tokens: 69760
  tasks: 3
  commits: 14
commits: 14
plan_head_before: 1800b3b61949b4c2a5894af3bf6c3b52f8521cf1
plan_head_after: 39e90c2784877877c0c7334fa35f3bb595dd5e9f

tech-stack:
  added: []
  patterns:
    - "keepText: every question first puts the editors' newest texts on this Mac's disk, and says why when it can't"
    - "What the user was told is kept with the question; a text that can't be kept and wasn't in it leads to a new question"
    - "During an install an upload ends as failed and wanted, so a failed install goes on with it"

key-files:
  created:
    - internal/sftptab/kept.go
    - internal/sftptab/kept_test.go
    - frontend/src/lib/keptEdits.ts
    - frontend/src/components/KeptEditsDialog.tsx
    - frontend/src/components/__tests__/KeptEditsDialog.test.tsx
    - frontend/src/components/__tests__/App.edits.test.tsx
  modified:
    - internal/sftptab/edits.go
    - internal/sftptab/tab.go
    - internal/sftptab/transfer.go
    - app_edits.go
    - app_update.go
    - frontend/src/App.tsx
    - frontend/src/components/TransferList.tsx
    - frontend/src/components/QuitConfirmModal.tsx
    - frontend/src/components/EditQuestionDialog.tsx
    - frontend/src/components/RemoteEditor.tsx
    - TESTING.md

key-decisions:
  - "A row that is only kept doesn't make its SFTP tab ask at closing: nothing of it goes with the tab"
  - "An edit whose newest text can't be kept is in a line of its own and not in the one about kept edits"
  - "SIGTERM and a logout ask nothing and wait for nothing new; at most the last second of typing is missing"
  - "The end of a tab or the app doesn't wait for a disk of this Mac that hangs"

requirements-completed: []

coverage:
  - id: D1
    description: "An edit that isn't on its server is found at the next start and can be uploaded, saved as a copy or discarded, never by itself and never to another server"
    requirement: "FILE-06"
    verification:
      - kind: unit
        ref: "kept_test.go#TestKept_*; KeptEditsDialog.test.tsx; App.edits.test.tsx"
        status: pass
      - kind: manual_procedural
        ref: "A Portty that is really killed, M-282 (31-10)"
        status: unknown
    human_judgment: false
  - id: D2
    description: "Closing an SFTP tab, quitting, updating and deleting a connection say in their one question what becomes of edits"
    requirement: "FILE-04"
    verification:
      - kind: unit
        ref: "kept_test.go#TestEditCounts; app_update_test.go#TestUpdate_EditsAsk, #TestUpdate_KeepsTextFirst, #TestEditLines; App.edits.test.tsx; QuitConfirmModal.test.tsx"
        status: pass
      - kind: manual_procedural
        ref: "Real installer, alert and logout, M-282 (31-10)"
        status: unknown
    human_judgment: false
  - id: D3
    description: "Quit Everything, SIGTERM and a logout end in time and keep every edit"
    requirement: "FILE-06"
    verification:
      - kind: unit
        ref: "app_edits_test.go#TestEnds_KeepEdits; edits_test.go#TestEdits_DiskHangs"
        status: pass
    human_judgment: false
  - id: D4
    description: "An editor whose text can't be kept closes only after the question said that it is lost"
    requirement: "FILE-04"
    verification:
      - kind: unit
        ref: "App.editor.test.tsx#when this Mac cannot keep the newest text; edits_test.go#TestEdits_CloseUnsafe"
        status: pass
    human_judgment: false

duration: 75min
completed: 2026-12-30
status: complete
---

# Phase 31 Plan 06: Edits Outlive Portty Summary

**An edit that isn't on its server is found again after a crash, quit or update and can always be finished, and whatever ends Portty or a tab says first what becomes of it.**

## What works now

- **After a restart** a banner says that there are edits that aren't on the server. **Edits Not on the Server** lists them, without a connection, with **Upload**, **Save a Copy…** and **Discard…**. Portty never uploads one by itself.
- **Rows** below an SFTP tab show the edits of its server that have no editor. A question about one opens over the SFTP tab.
- **Opening a file** that has such an edit asks first: **Open My Edit** goes on with it.
- **Closing an SFTP tab** asks once, about transfers and edits together. **Keep Open** has the focus.
- **Quitting, installing an update, deleting a connection** have a line about edits in the question they had. An update now also asks when there are only edits.
- **Closing one editor while this Mac's disk is full** works: **Cancel** or **Don't Save**, and it says that the text is lost. Before, such an editor couldn't be closed at all.
- **An upload never begins during an install.** If the install fails, it goes up by itself.

## Task Commits

1. **Task 1: list, banner, rows** - `d75254a9`, `ba89140d` (test), `b8a8535c`, `5dc98369` (feat)
2. **Task 2: questions without an editor, opening** - `fbc8dc40`, `66b94672` (test), `c5aeb18a` (feat), `3db20552` (notes)
3. **Task 3: closing, quitting, updating, deleting** - `225ff43c`, `7bc3b54f` (test), `76114b22`, `16cf66a4` (feat), `39e90c27` (TESTING.md, UI-SPEC)

The measured 14 include `7e0b1b84`, which is 32-01's. The tokens leave out its files.

## Checks

On the code of `39e90c27`, Go 1.26.11. GitHub's Build doesn't run for this branch, so these are the only results.

| Check | Result |
|-------|--------|
| Task 3's six named tests and four more, three times with -race | 30 of 30 passed |
| Go with -race -short, no cache, without internal/desktop and internal/daemon, beside vitest and the page's build | all 17 packages with tests passed |
| internal/daemon alone, -race -short | passed (267 s) |
| internal/desktop | **not run** (left out as the plan says; nothing in it changed) |
| vitest | 188 files, 3836 tests passed |
| tsc and the page's build; go build, go vet, gofmt | clean |
| Share removal, brand and traceability gates | clean |
| app_mover.go, go.mod, package.json, lock file | unchanged |

## Ways a text can still be lost

1. **Don't Save** and **Discard Edit**. Both say so.
2. **A text this Mac can't keep** (full or hanging disk), when the user goes on. Each question says so and why. What was kept before it stays.
3. **A crash, `kill`, a logout or SIGTERM:** up to a second of typing, since nothing asks or waits then. With a full disk, everything since the last copy that worked.
4. **An update while the page doesn't answer:** Portty waits one second for its newest texts, then asks without them. The same second or so of typing is missing, and the alert doesn't mention it. What is typed while the alert is open or while it installs is kept by the safety copy, about a second later.
5. **A file being written into** when Portty ends is cut short on the server until the next upload. The questions say so; a logout doesn't. The text is on this Mac.

No order of events was found in which this code deletes the only copy of a text without one of these.

## Ways an edit can stay unseen

- The banner is about what was there at the start. An edit kept later, or whose banner was dismissed, shows up again when an SFTP tab of its connection opens, when its file is opened, or at the next start. After its connection was deleted only the last two apply. The list has no menu item.
- An edit whose note on the disk is damaged is listed as **Unknown file** and can only be discarded. Its text is still in its folder.
- If the folder of all edits can't be read, only the log says so until the next look.
- The same server under another name counts as another one, so opening the file there doesn't ask.
- When Go doesn't answer the count within half a second, the question uses what the page knows. Then the lines about files being written into or cut short are missing.
- **Upload**, then a sign-in that fails: the mark stays while that tab is open, and a later connection of the same server uploads the edit, with every check.

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 1 - Bug] The end of a tab or of Portty had no limit when this Mac's disk hangs**
- **Found during:** Task 3. `closeEdits` waited for the lock of an edit that was being written to the disk.
- **Fix:** it has the 2 seconds that the transfers have. Test: `TestEdits_DiskHangs`.
- **Commit:** `76114b22`

**2. [Rule 1 - Bug] A warning stayed after its reason was gone**
- **Found during:** Task 3. An edit closed with a text that couldn't be kept stayed "unsafe" in Go, and so did an editor whose text was taken back to the kept one. Both would have been counted as about to be lost.
- **Commits:** `76114b22`, `16cf66a4`

**3. [Rule 2 - Missing] A refused SFTP tab left its edit marked for upload**
- **Found during:** Task 1. A later connection would have uploaded it. `Tabs.GiveUp` takes the mark back.
- **Commit:** `b8a8535c`

### Different from the plan's text

- `EditCounts.Writing` is a list, since several files can be written into at once. `InApps` and `App` are 0 and empty until 31-08.
- `CountEdits` has a third argument: the texts that the page couldn't get kept, and why.
- Closing an SFTP tab doesn't count rows that are only kept.
- Deleting a connection doesn't say that a text which can't be kept is lost: its editor stays open.
- The page waits 1.5 s for the texts and 0.5 s for the count, so that no question waits longer than 2 s.
- Singular forms and the sentence during an install are in 31-UI-SPEC.md, section 9.
- Tasks 1 and 2: 31-06-TASKS12-NOTES.md.

## Failed once, passed later

- **`TestGetSessionStyledTailLines_UnstrippedQueryNeverHangs/random_blob`** (internal/daemon, not touched): hit its 10 s limit in two full runs of Tasks 1 and 2 on a busy Mac, passed alone. In this last check, alone, it passed at once.
- `TestEdit_Close` failed in Task 2 for what that task changed on purpose, and was changed.
- In Task 3 no test failed without a reason in the code or in the new test itself.

## Unproven

- A Portty that is really killed, a real installer with its native alert, a real logout, moving to Applications: M-282, 31-10. The tests use the same code with stand-ins.
- Real servers and a link that really dies during a write: M-281, 31-10.
- The questions in the real web view, light and dark, 800 x 600, VoiceOver, and macOS's save panel: jsdom only.

## Next

31-07: the Mac editor. 31-08 fills `InApps` and `App` and their lines.

## Self-Check: PASSED
