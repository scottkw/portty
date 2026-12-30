---
phase: 31-remote-file-preview-and-editing
plan: 03
subsystem: sftp
tags: [sftp, editor, crash-safety, permissions, uploads]

requires:
  - phase: 31-02
    provides: "Tab.Open with the kind of a file, readText and its textForm"
  - phase: 30
    provides: "writeFile, the one routine that replaces a server's file, and its part files"
provides:
  - "A text file of a server opens in an editor tab, is saved back, and only to the server it came from"
  - "writeEdit: all twelve permission bits, owner and group stay, or the server's file isn't touched"
  - "Edits on this Mac in edits/{32 hex}/ (edit.json, text, sent), read again at the first use after a start"
  - "Edit.Unreadable, for an edit that can't be read: listed, never changed, uploaded or removed"
  - "edited.into: writing into the file itself, for the question of 31-05"
affects: [31-04, 31-05, 31-06, 31-07, 31-09, 31-10]

actuals:
  tokens: 38820
  tasks: 3
  commits: 6
commits: 6
plan_head_before: 550f853932adbc4b1324f7efa6d31efe12b7264f
plan_head_after: ec0be8a50125dcbf29ddc4600b1d7473a941b04e

tech-stack:
  added: []
  patterns:
    - "Disk first: the record says what is being sent before the first byte goes, and what arrived after it"
    - "onServer() is the one rule for 'the server has the newest text': the hash is the confirmed one and no upload is unanswered"
    - "settle is the only place that removes an edit's folder, besides the cleanup of an opening that failed"
    - "What this Mac's disk can refuse goes through the variable replaceFile, so that a test can refuse it"

key-files:
  created:
    - internal/sftptab/edits.go
    - internal/sftptab/edits_test.go
    - app_edits.go
    - app_edits_test.go
    - frontend/src/components/RemoteEditor.tsx
    - frontend/src/components/__tests__/App.editor.test.tsx
  modified:
    - internal/sftptab/write.go
    - internal/sftptab/write_test.go
    - internal/sftptab/place.go
    - internal/sftptab/open.go
    - internal/sftptab/open_test.go
    - internal/sftptab/tab.go
    - internal/sftptab/transfer.go
    - internal/sshconn/catalog.go
    - app_sftp.go
    - app_sftp_test.go
    - frontend/src/App.tsx
    - frontend/src/components/TabBar.tsx
    - frontend/src/components/FilePane.tsx
    - frontend/src/components/SftpTab.tsx
    - frontend/src/style.css
    - frontend/src/wailsjs/go/main/App.d.ts
    - frontend/src/wailsjs/go/main/App.js
    - TESTING.md

key-decisions:
  - "An edit read from the disk belongs to no tab and is kept; nothing uploads it by itself"
  - "An edit whose last upload wasn't answered never counts as unchanged, even if its text is the confirmed one"
  - "If the server took the file and only this Mac's disk refuses the note, the save counts as saved"
  - "Special permission bits are set through the open handle, not by path, so nobody can turn the path into a link in between"
  - "Unfinished files of an interrupted write in an edit's folder are ignored and go with the folder"
  - "A closing tab stops uploads after one second, so that one more second is left to remove their part file"

requirements-completed: []

coverage:
  - id: D1
    description: "A text file opens in a tab, is changed, saved, and comes back byte for byte in its form"
    requirement: "FILE-04"
    verification:
      - kind: unit
        ref: "edits_test.go#TestEdit_*, app_edits_test.go#TestSFTP_EditEndToEnd, App.editor.test.tsx"
        status: pass
      - kind: manual_procedural
        ref: "The editor in the real web view on a signed build (31-09)"
        status: unknown
    human_judgment: false
  - id: D2
    description: "A save never replaces what another program wrote since, also not with the same size and time"
    requirement: "FILE-05"
    verification:
      - kind: unit
        ref: "write_test.go#TestWriteEdit_SameSecond, edits_test.go#TestEdit_ChangedOnServer, #TestEdit_KeepsOrStops"
        status: pass
    human_judgment: false
  - id: D3
    description: "Permissions, owner and group stay, or nothing is written"
    requirement: "FILE-06"
    verification:
      - kind: unit
        ref: "write_test.go#TestWriteEdit_*"
        status: pass
      - kind: manual_procedural
        ref: "Real servers with a real other owner, M-281 (31-10)"
        status: unknown
    human_judgment: false
  - id: D4
    description: "An edit survives a crash at every step, a full disk, a lost link and a closed tab"
    requirement: "FILE-06"
    verification:
      - kind: unit
        ref: "edits_test.go#TestEdits_*"
        status: pass
      - kind: manual_procedural
        ref: "Real cuts and a killed app, 31-09 and 31-10"
        status: unknown
    human_judgment: false

duration: 65min
completed: 2026-12-30
status: complete
---

# Phase 31 Plan 03: Built-In Editor With a Crash-Safe Store Summary

**A server's text file opens in an editor tab and is saved back with its permissions and owner, or not at all; what was saved is on this Mac's disk before the first byte goes out, and a new start finds it again.**

## Performance

- **Duration:** about 65 min from the plan's base commit to its last code commit
- **Tasks:** 3 of 3

## What works now

- **Open, change, save.** Line endings and byte order mark come back as they were. A save goes only to the server and the file the text came from.
- **The server's file stays whole.** Its twelve permission bits, owner and group are on the new file before the swap. If the server refuses one of them, the save stops and the old file is untouched.
- **Another program's change stops the save**, also one with the same size in the same second: the content is compared, not the time.
- **An edit survives.** After a crash at any step a new start lists it as kept, with its newest saved text, and uploads nothing. The next save knows again what an interrupted one had sent.
- **A full disk** leaves the last good copy, and the page is told that the newest text isn't safe.
- **A damaged edit** is listed with a reason. It is never changed, uploaded or removed.

The page doesn't list kept edits yet. That comes with 31-06; until then they are safe on the disk but can't be seen.

## Task Commits

1. **Task 1: a text file is edited in a tab and saved back** - `f92486c4` (test), `390ad8f7` (feat), `9913a4d5` (notes)
2. **Task 2: a save keeps everything of the file, or stops** - `747e1676` (feat, with its tests)
3. **Task 3: an edit survives a crash at every step** - `a5e6b52e` (test), `ec0be8a5` (feat)

## Checks

| Check | Result |
|-------|--------|
| Task 2's ten named tests, three times with -race | all ran, all passed |
| Task 3's nine named tests, three times with -race | all ran, all passed |
| Go with -race -short without internal/desktop, on `ec0be8a5` | 18 packages, all passed |
| go build, go vet (without internal/desktop), gofmt | clean |
| vitest after the last change of the page | 181 files, 3653 tests passed |
| Frontend build and tsc | clean |
| Brand, share removal and traceability gates | clean |
| write_test.go against the plan's base | 722 lines added, none changed or removed |

## Ways an edit or a server's file can still be lost

1. **What was typed since the last save**, if the app ends: the safety copy while typing comes with 31-04.
2. **Another program's change in the instant between the last look and the swap.** SFTP has no swap with a condition.
3. **Hard links, ACLs and extended attributes of the old file.** A swap makes a new file, and SFTP doesn't show them.
4. **Writing into the file itself** leaves it short if the link breaks in the middle. Nothing asks for it before 31-05; the whole text stays on this Mac.
5. **Two Portty at once** share the folder of edits, and nothing prevents a second one. The second can remove the folder of an edit that the first has open and unchanged. The next save in the first writes it again.

A part file can stay on the server when the app ends while the link is dead. It is litter, not a loss.

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 1 - Bug] Writing into a file sent blocks out of order**
- **Found during:** Task 2, by TestWriteEdit_IntoCut
- **Fix:** Such a write goes front to back, and its errors are told as the server's
- **Commit:** `747e1676`

**2. [Rule 1 - Bug] An edit with an unanswered upload could go as unchanged**
- **Found during:** Task 3
- **Issue:** Typing back to the confirmed text after a cut made the edit look clean, though the server may have the other text
- **Fix:** One rule, `onServer()`, asks for both
- **Commit:** `ec0be8a5`

**3. [Rule 1 - Bug] A refused note after an upload made the save a failed one**
- **Found during:** Task 3
- **Fix:** The save counts as saved; the record on the disk still says what was sent, so a later run finds it out
- **Commit:** `ec0be8a5`

**4. [Rule 2 - Missing] A folder of an edit that was removed under an open editor**
- **Found during:** Task 3
- **Fix:** The next write makes it again
- **Commit:** `ec0be8a5`

### Different from the plan's text

- **Tests first:** done for Tasks 1 and 3. In Task 2 only `TestWrite_Requests` came before the code, and those tests weren't proven by taking protections out.
- **Four of Task 3's nine tests passed before its code** (`_OnDiskFirst`, `_OneAtATime`, `_Grown`, `_TabCloses`), because Task 1 already held that. `_TabCloses` was made stricter afterwards.
- **Special bits** are set through the open handle after the size was checked there, not by path after the close.
- **No own error for "may not write":** the usual permission error says it.
- **A server that sends no permissions** can't be saved to; the plan didn't name it.
- **`Edit.Unreadable`** is new, for the page of 31-06.
- **More tests than named:** `TestWrite_Requests`, `TestWriteEdit_NewFile`, `TestEdit_KeepsOrStops`.

## Failed once, passed later

None passed later without a change. While Task 3 was written, two failed after its first version:

- `TestEdits_BadRecord` crashed: `load` went over a list that `settle` was shortening. A bug in the new code, fixed.
- `TestEdits_CrashAnywhere`, "after the disk, 4": a mistake in the test. It took an edit that was already on the server, and so rightly gone, for a lost one.

## Unproven

- Servers other than macOS's own and the invented ones, a real other owner, real cuts and reconnects: 31-10, M-281.
- The editor in the real web view, and a killed app on a signed build: 31-09.
- A power cut. The tests copy the folder as it stands after each step; they don't test what the disk itself reorders.

## Next

31-04 builds undo, Find, read-only and the safety copy while typing on `DraftEdit`. 31-05 asks the questions, with `edited.into`. 31-06 shows kept edits, with `Unreadable`.

## Self-Check: PASSED
