---
phase: 30-sftp-browser-and-transfers
plan: 06
subsystem: sftp
tags: [sftp, drag-and-drop, finder, rename, move, wails, react, go]

requires:
  - phase: 30-05
    provides: "Whole folders, one answer for a batch, and the refusal to start during an install"
provides:
  - "internal/sftptab/manage.go: new folder, rename and move on both sides, never over anything"
  - "MoveDialog; New Folder, Rename and Move… in both panes"
  - "frontend/src/lib/paneDrag.ts: what a drag means over a place, and the hook that carries it out"
  - "Tab.Upload and the binding UploadDroppedFiles: files dropped from Finder"
  - "dropped_darwin: which files macOS had in the last drag"
  - "TESTING.md M-274"
affects: [30-07, 30-09, 31]

actuals:
  tokens: 51358
  tasks: 3
  commits: 10
commits: 10
plan_head_before: c4f0bc3c9c49c204254f1d7325ebc91a4ac00266
plan_head_after: d1a68d637f20bc936bf245f45e0896ac1bad7bd7

tech-stack:
  added: []
  patterns:
    - "A drop counts only when the place under the pointer still means what the ring and the words said"
    - "What the page says about the user's files is checked against macOS before it is used"

key-files:
  created:
    - internal/sftptab/manage.go
    - internal/sftptab/manage_test.go
    - dropped_darwin.go
    - dropped_darwin.m
    - frontend/src/components/MoveDialog.tsx
    - frontend/src/lib/paneDrag.ts
    - frontend/src/components/__tests__/MoveDialog.test.tsx
    - frontend/src/components/__tests__/SftpTab.drag.test.tsx
    - frontend/src/lib/__tests__/paneDrag.test.ts
  modified:
    - main.go
    - app_sftp.go
    - app_sftp_test.go
    - internal/sftptab/local.go
    - internal/sftptab/names.go
    - internal/sftptab/place.go
    - internal/sftptab/remote.go
    - internal/sftptab/tab.go
    - internal/sftptab/tab_test.go
    - internal/sftptab/transfer.go
    - internal/sftptab/transfer_test.go
    - internal/sftptab/write_test.go
    - frontend/src/App.tsx
    - frontend/src/components/FilePane.tsx
    - frontend/src/components/SftpTab.tsx
    - frontend/src/style.css
    - frontend/src/wailsjs/go/main/App.d.ts
    - frontend/src/wailsjs/go/main/App.js
    - frontend/src/wailsjs/runtime/runtime.js
    - frontend/src/components/__tests__/App.saveSignIn.test.tsx
    - frontend/src/components/__tests__/App.sftp.test.tsx
    - frontend/src/components/__tests__/FilePane.test.tsx
    - frontend/src/components/__tests__/appHarness.ts
    - TESTING.md

key-decisions:
  - "A target that changes under a pointer that stays is no target until the pointer moves"
  - "Go uploads a dropped path only when macOS had it as a file in the last drag; the page's word isn't enough"
  - "No link can be dropped anywhere in the app: Wails reads links as paths and crashes on one without a path"
  - "A dropped file gets its name as the disk spells it, so that it is the same as an upload from the left pane"

patterns-established:
  - "Drags hold items and the ID of their folder, never elements or positions"

requirements-completed: []  # SFTP-02, 03, 06 and 10 stay open: 30-09 closes them

coverage:
  - id: D1
    description: "New folder, rename and move on both sides, never over anything"
    requirement: "SFTP-06"
    verification:
      - kind: integration
        ref: "TestManage_*, TestSFTP_TransferEndToEnd, FilePane.test.tsx, MoveDialog.test.tsx"
        status: pass
    human_judgment: true
    rationale: "Other servers' disks and the look in WebKit are M-274, in 30-09"
  - id: D2
    description: "A drag to the other pane copies, onto a folder or Up of the same pane moves, as the label says"
    requirement: "SFTP-03"
    verification:
      - kind: unit
        ref: "paneDrag.test.ts, SftpTab.drag.test.tsx"
        status: pass
    human_judgment: true
    rationale: "A real mouse in WebKit is M-274, in 30-09"
  - id: D3
    description: "Files dropped from Finder upload to the ringed place, and only what was really dragged"
    requirement: "SFTP-10"
    verification:
      - kind: integration
        ref: "TestUploadDropped, TestFilesOnPasteboard, TestSFTP_TransferEndToEnd, SftpTab.drag.test.tsx, App.sftp.test.tsx"
        status: pass
    human_judgment: true
    rationale: "A real drop from Finder is M-274, in 30-09"

duration: 85min  # from the commit before this plan to this summary
completed: 2026-12-29
status: complete
---

# Phase 30 Plan 06: Names, Moves, Drags and Drops Summary

**Both panes make folders, rename and move without replacing anything; a drag copies to the other pane or moves within one, and files from Finder upload to the place that has the ring. Tested against macOS's own sftp-server and the page's events, not yet with a real mouse, Finder or the real app.**

## Commits

| Task | Commit | What |
|------|--------|------|
| 1, tests | `80766804`, `d817c222` | tests for new folders, names and moves, in Go and in the page |
| 1 | `db86e222`, `a4950062` | new folder, rename, move; the same in both panes |
| 1, notes | `0479ef36` | notes for Tasks 2 and 3 |
| 2, tests | `d4f90301` | tests for the drags |
| 2 | `dce99fc3` | the drags |
| 3, tests | `a10df675` | tests for the drops from Finder |
| 3 | `d1a68d63` | the drops from Finder |

The measured count of 10 includes `f821cd7f`, a fix of a daemon test that isn't part of this plan. Task 1 in detail, with its ten deviations and everything that can go wrong in it: 30-06-TASK1-NOTES.md. Tasks 2 and 3 changed nothing in manage.go, folder.go, place.go and write.go.

## How the target is certain

- What a drop would do is worked out anew in every frame, from the element under the pointer and the folder on show. The ring, the label and the drop use that one result.
- If it changes while the pointer stays (the list scrolled, was read again or replaced), there is no target until the pointer moves.
- When the button is let go, the place is looked up once more. If it isn't what the ring said, nothing happens.
- While a list scrolls by itself at its edge, its rows are no targets. In the other pane the target is then the folder on show, in the same pane there is none.
- Esc, a lost link, another tab, another app in front, a lost pointer and a folder that changed under the dragged items end the drag. Nothing happens and nothing stays highlighted.

## How only a real drop feeds paths

Wails sends dropped paths over the same channel that any script in the page can write to, so Go can't tell the two apart by the message. `UploadDroppedFiles` therefore reads macOS's own drag pasteboard and takes a path only when it is there **as a file**. The page can't write that pasteboard, nor can a name from a server. What isn't there gives the message about a name that can't be read.

What remains:

- A script in the page could upload the user's **last** drag again, or to another folder of the server. It gains nothing by that: the calls of the left pane can upload any file already.
- Another app decides what it puts into a drag. A page or an app the user drags from could offer another file than it shows (T-30-40, accepted in the plan): each item is a row with its path and Cancel.

## What Wails does with links

Read in Wails' source, and tried with the same calls in a small program outside the app:

- It hands every dragged link on as a path: a link to `https://host/Users/x/key` becomes the local path `/Users/x/key`.
- A link without a path, as `mailto:`, crashes the app. With the drop option on, that would happen wherever the page accepts a drop, text fields of terminal tabs included.

So the page refuses every drag with a link, in the whole Mac app. **A link can no longer be dropped into a text field to insert its address;** pasting works.

## Verification

| Check | Result |
|-------|--------|
| The named tests of Tasks 2 and 3 | pass |
| gofmt, go vet; golangci-lint | clean; no finding that is new since before this plan |
| vitest; `tsc` and the build | 176 files, 3,470 tests pass; clean |
| `TestUploadDropped` and all `TestTransfers_`, `TestWrite_`, `TestFolder_`, `TestManage_` with `-race`, 4 processes at once, 12 times each | 48 of 48 runs pass, no race |
| `internal/sftptab` with `-race -short`, alone | 26.2 and 26.8 s; about 27 s before |
| All Go packages but `internal/desktop`, `-race -short -count=1`, once, on `d1a68d63` | pass: 18 packages with tests, no data race |
| The page in headless Chromium with a fake bridge, light and dark, 25 checks each | pass: real pointer events, a list of 9,000 files, scrolling at the edge, the click after a drag, Esc, no text selected; the drop from Finder with events made by the page |
| The three gates | clean at every commit |

The tests of both tasks were seen failing first, against empty functions. **No mutation checks**, as ordered. TESTING.md's counts equal `git ls-files` (320, 176, 10, 3; 509 in all). M-274 is in it, not run yet.

## Deviations from Plan (Tasks 2 and 3)

### Auto-fixed Issues

**1. [Rule 2 - Missing critical] A script in the page could have uploaded any file as "dropped"**
- Go compares with the pasteboard. New: dropped_darwin.go and dropped_darwin.m.
- **Commit:** `d1a68d63`

**2. [Rule 2 - Missing critical] The drop option would have let a dragged link crash the app**
- App.tsx refuses links everywhere; the SFTP tab does so for its own listeners.
- **Commit:** `d1a68d63`

**3. [Rule 1 - Bug] A dropped file with an accent could arrive under other bytes than the same file from the left pane**
- macOS can give a dragged name in another form than the disk has. `Upload` takes the disk's.
- **Commit:** `d1a68d63`

### Other differences

- `Folder` has a new field `up`, the name of the enclosing folder, for **Move to “{folder}”** over Up. The page can't get it from the path, which can be shortened.
- `dropMeaning` also takes the dragged items and whether the server is connected; the plan has fewer arguments.
- `Tab.Transfer` was split into three smaller parts so that `Upload` uses the same start. What it does is the same.
- A drag doesn't start while ⌘, ⇧, ⌃ or ⌥ is held: those presses select.
- Over the other pane's Up button, path field and file rows the target is the folder on show, as the ring around the list says.
- The status line of the server's pane shows the words of a drop from Finder only over a target.

## Where something can still land wrongly, or be moved and not copied

- **A move asks nothing.** A press that slips by 4px and ends on a folder row of the same pane moves the item there. The label and the ring show it, Esc stops it, there is no undo.
- Within a pane a drag always moves, to the other pane it always copies, also when the server is this same Mac and both panes show the same folder.
- A target is a path. If another program puts another folder at that path between the drop and the copy, the copy goes there. That was so for the buttons, too.
- The label names a folder without its path. Two folders of one name look the same in it; the ring shows which.
- A link to a folder is no target. A drop on its row goes to the folder on show, as the label says.
- Files dropped from Finder go into the folder on show when the row under the pointer is a file.

## Threat Flags

| Flag | File | Description |
|------|------|-------------|
| threat_flag: page input | app_sftp.go | `UploadDroppedFiles` takes full paths from the page. Checked against the drag pasteboard, as above |
| threat_flag: pasteboard | dropped_darwin.m | The app reads the drag pasteboard, only for file paths and only when that binding is called |

## Not proven

- A real mouse, WebKit, Finder, a full-screen window, light and dark in the real app: M-274, in 30-09.
- That a refused drop never reaches Wails' native side in WebKit. The spike saw refused drops end without a drop; links weren't among them.
- That files dropped on a terminal still do what they did. The spike saw that they do nothing, with and without the option (fact terminal-drop); M-274 compares this build with the last release.
- Whether Finder's drag gives names with an accent in the other form. Only the two kinds of file links were tried.
- Whether macOS ever asks about the app's own look at the drag pasteboard. Wails reads the same one in every drop.
- Task 1's open points are in its notes.

## Self-Check: PASSED

The named files exist and the ten commits are on the branch.
