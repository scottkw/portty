---
phase: 30-sftp-browser-and-transfers
plan: 07
subsystem: sftp
tags: [sftp, trash, delete, permissions, chmod, wails, react, go]

requires:
  - phase: 30-06
    provides: "New folder, rename and move; the routine that every change to a folder goes through"
provides:
  - "internal/sftptab/delete.go: the Trash on the Mac, the count and the delete on the server"
  - "internal/sftptab/chmod.go: permission bits of named items on the server"
  - "The question before a delete, its row with Delete Again…, PermissionsDialog"
  - "Every menu and key of 30-UI-SPEC section 3, compared with its tables in a test"
  - "TESTING.md M-275"
affects: [30-08, 30-09, 31]

actuals:
  tokens: 55710
  tasks: 3
  commits: 7
commits: 7
plan_head_before: 20b9f15e47190855dea75675250ea23bdee77bce
plan_head_after: 70506040086f0e73d2024d535f5efe32a8b4a28e

tech-stack:
  added: []
  patterns:
    - "A delete names the number of its question, and the question is taken once"
    - "An answer without an error and without content is an error (remote.look)"

key-files:
  created:
    - internal/sftptab/delete.go
    - internal/sftptab/delete_test.go
    - internal/sftptab/chmod.go
    - internal/sftptab/chmod_test.go
    - frontend/src/components/PermissionsDialog.tsx
    - frontend/src/components/__tests__/PermissionsDialog.test.tsx
    - frontend/src/components/__tests__/SftpTab.delete.test.tsx
  modified:
    - app_sftp.go
    - app_sftp_test.go
    - trash_darwin.go
    - trash_darwin.m
    - internal/sftptab/folder.go
    - internal/sftptab/manage.go
    - internal/sftptab/tab.go
    - internal/sftptab/transfer.go
    - frontend/src/App.tsx
    - frontend/src/components/FilePane.tsx
    - frontend/src/components/RegenerateKeyModal.tsx
    - frontend/src/components/SftpTab.tsx
    - frontend/src/components/TransferDetailsDialog.tsx
    - frontend/src/components/TransferList.tsx
    - frontend/src/lib/paneDrag.ts
    - frontend/src/style.css
    - frontend/src/wailsjs/go/main/App.d.ts
    - frontend/src/wailsjs/go/main/App.js
    - TESTING.md

key-decisions:
  - "A delete is a row of the transfer list that reads the folders again; it takes only what still has the kind it had in the question, and nothing that got its name from the user or a transfer since"
  - "The home folder is found by real paths, and also by name and look, for disks that show a folder at two places without a link; when in doubt nothing is deleted"
  - "Of a delete and a name that exists, the question that was asked first shows"
  - "A box changes one permission bit, a number all nine; special bits can't be sent"

patterns-established:
  - "Dangerous refusals are tested only against an invented server that records and removes nothing"

requirements-completed: []  # SFTP-02, 04, 07 and 08 stay open: 30-09 closes them

coverage:
  - id: D1
    description: "On the Mac items go to the Trash or stay"
    requirement: "SFTP-07"
    verification:
      - kind: integration
        ref: "TestTrash, TestSFTP_TransferEndToEnd, FilePane.test.tsx"
        status: pass
    human_judgment: true
    rationale: "The real Trash, Put Back and a disk without a Trash are M-275, in 30-09"
  - id: D2
    description: "A delete on the server asks with a count, never follows a link, and refuses the home folder"
    requirement: "SFTP-07"
    verification:
      - kind: integration
        ref: "TestCount, TestDelete_*, SftpTab.delete.test.tsx, App.sftp.test.tsx"
        status: pass
    human_judgment: true
    rationale: "A real server is M-275, in 30-09"
  - id: D3
    description: "Only the touched permission bits of the named items change"
    requirement: "SFTP-08"
    verification:
      - kind: integration
        ref: "TestChmod, TestSFTP_TransferEndToEnd, PermissionsDialog.test.tsx, FilePane.test.tsx"
        status: pass
    human_judgment: true
    rationale: "ls -l on a real server is M-275, in 30-09"

duration: 76min  # from the start to this summary, with an interruption
completed: 2026-12-29
status: complete
---

# Phase 30 Plan 07: Trash, Delete and Permissions Summary

**On the Mac items go to the Trash and in no other way. On the server a delete asks first, with a count of everything inside, takes links and never what they lead to, and refuses the home folder. Permissions change bit by bit. Tested against macOS's own sftp-server, not yet with the real Trash, a real server or the real app. One known crash is left open: see "Open fault".**

## Commits

| Task | Commit | What |
|------|--------|------|
| 1, tests | `863eadc9` | tests for the Trash, the count and the delete |
| 1 | `3eb113b9` | the Trash, the count and the delete in Go |
| 2, tests | `6a21b1c4` | tests for the question and its row |
| 2 | `2c7f4168` | the question and its row |
| fix | `ac0d42f1` | an OK without attributes is an error for a delete |
| 3, tests | `b69f8c6a` | tests for permissions |
| 3 | `70506040` | permissions, the last menu item and key |

## Open fault

A server that answers LSTAT with the status OK, and no attributes, still ends the app when a folder's path is checked: `serverPlace.same` (place.go) and `remote.lstat` (remote.go) take the library's nil. **Counting or deleting a folder goes through them**, and so does every other change to one. The new code in delete.go and chmod.go takes such an answer as an error, and so does the library's `Remove`, which panics on one. The two older calls get their fix in a separate step after this plan, as ordered.

## Changes in reviewed files (Task 1)

- **folder.go**: a delete counts every piece, links and folders too; the walk asks whether a folder must stay before it lists it, so a home folder deeper down stays; links and other things stay open for a delete instead of being skipped; when nothing went, the row says the first real reason and not "it isn't empty"; Details keeps the selected item's name when there were several.
- **manage.go**: `give` was split, so that a name the user gives to something is also noted for the open question of a delete.
- **transfer.go**: the kind `delete` with its fields and totals; `start` was split into `start` and `enlist`, so that a question is taken and its row starts under one lock; a delete is never retried; what a transfer writes is noted for deletes; closing, quitting and updating end the count.
- **tab.go**: the open question is in the state, and a lost link closes it.

## What happens beside other work

| Meanwhile | Result |
|-----------|--------|
| An upload into the folder that is deleted | its part file and the folder go; the upload fails with "it's no longer there" |
| A download out of it | fails, or in part, with the reason; files already copied are whole |
| An upload that replaces a selected item, running at the question or later | the item stays: "something else has the name by now" |
| The user renames, moves or makes something to a selected name | it stays, same reason; looked at before every single request |
| The folder is moved away in the middle | the delete stops; what was moved is whole |
| Cancel while counting | the question is gone, nothing is deleted |
| Cancel while deleting | the request under way ends, the rest stays; a cancelled delete can't be repeated from its row |
| A lost link | the question closes, a running delete fails; nothing goes on after Reconnect |
| Closing the tab, quitting, an update | a running delete counts as unfinished and asks like a transfer; the count just ends |
| Permissions changed during an upload that replaces the file | the upload asks again |
| Permissions changed on a folder that an upload is making | they stay, but for a folder without write permission at its source: that one gets the source's when it is full |

## What could go that the question didn't name

- What is put into a selected folder after the question goes with it, if it is there before the delete reads that folder.
- Another program on the server puts something of the same kind under a selected name: it isn't noticed.
- Between the look and the request lies an instant. If a folder in the path is swapped for a link in it, the one request under way can go through the link. SFTP has no better request.
- The library's Remove tries RMDIR after a refusal, so an empty folder that took a file's place in that instant can go.
- A server that sends no modes makes a folder look like a file; at most an empty folder goes by that.
- ⌘⌫ on the Mac moves to the Trash whatever has the name now.

## Which permission could change that nobody touched

- SFTP asks and changes in two steps, and sends all bits. What another program changes in between is set back to what was read.
- If a link takes the name in between, what it leads to gets the bits.
- A number stands for all nine bits, also those that looked right already.
- A server can clear setuid or setgid by itself when permissions change.

## Refused although it may be fine

- A folder with the name of the home folder, or of one above it, and the same size, time, mode and owner. A copy of the home folder made with rsync can look so.
- Every delete on a server that gives no real paths, or whose home folder stays behind a link.

## Verification

| Check | Result |
|-------|--------|
| The named tests of all three tasks | pass |
| gofmt, go vet; golangci-lint | clean; no finding in the new files |
| vitest; `tsc` and the build | 178 files, 3,561 tests pass; clean |
| `TestTrash`, `TestCount`, `TestDelete_`, `TestChmod` with all `TestTransfers_`, `TestWrite_`, `TestFolder_`, `TestManage_`, `-race`, 4 processes at once, 12 times each | 48 of 48 runs pass, no race |
| `internal/sftptab` with `-race -short`, alone | 25.9 and 27.3 s; 26.4 s before |
| All Go packages but `internal/desktop`, `-race -short -count=1`, once, on `70506040` | pass: 18 packages with tests, no data race |
| The page in headless Chromium with a fake bridge, light and dark | pass: menu, both dialogs, the row; a dash, a refused change, a wrong number; Return on the question cancels |
| The three gates | clean at every commit |

All tests were seen failing first; the test of the empty answer crashed in three places before its fix. **No mutation checks**, as ordered. TESTING.md's counts equal `git ls-files` (322, 178, 10, 3; 513 in all). M-275 is in it, not run yet.

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 1 - Bug] The Trash could take a link to a folder for the folder, and crashed on a name that isn't text**
- The path goes to macOS as the disk has it, and a link isn't taken for a folder.
- **Files:** trash_darwin.go, trash_darwin.m. **Commit:** `3eb113b9`

**2. [Rule 2 - Missing critical] An OK without attributes crashed a delete**
- Counts as an error in the new code. What is left: "Open fault".
- **Files:** internal/sftptab/delete.go. **Commit:** `ac0d42f1`

**3. [Rule 2 - Missing critical] Two questions could have been open at once**
- App.tsx, which isn't in the plan's list, shows the older one of a delete and a name that exists, and puts both aside for closing and quitting.
- **Commit:** `2c7f4168`

### Other differences

- `onMove` of the panes is `onAsk` now, for Move… and Permissions… alike.
- Cancelled deletes are counted apart, so that the header doesn't say "Done".
- "Enter three digits from 0 to 7." comes at once for a wrong character or a fourth digit, and for an unfinished number when it is sent.
- The menus say **Permissions…** with ⌘I as the hint, as section 3's rule for shortcuts wants.

## Threat Flags

| Flag | File | Description |
|------|------|-------------|
| threat_flag: hostile server | internal/sftptab/place.go, remote.go | an OK without attributes ends the app, as under "Open fault" |

## Not proven

- The real Trash, Put Back, a disk without a Trash, a network disk, a real sshd, other users' files, VoiceOver and WebKit: M-275, in 30-09.
- How long a delete of thousands of files takes on a slow link. It goes one by one, about two requests an item (`shortcut:` in delete.go). To be measured in 30-08, see deferred-items.md.

## Self-Check: PASSED

All seven new files exist, all seven commits are in the branch, and the count is measured.
