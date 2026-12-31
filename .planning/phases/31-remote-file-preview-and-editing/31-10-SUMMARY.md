---
phase: 31-remote-file-preview-and-editing
plan: 10
subsystem: testing
tags: [vm, signed-build, sftp, saving, textedit, vscode, vim, crash-recovery, notifications]

requires:
  - phase: 31-09
    provides: "Signed builds, servers and hostile files in the VM, and the security review"
provides:
  - "Results on signed builds for M-281 to M-284 and M-286, with evidence"
  - "FILE-01 to FILE-07 closed"
  - "Opening a running Portty again shows its window after Quit GUI Only"
  - "Kept edits in edits.noindex, which Spotlight doesn't read"
  - "Accepted limits: ten, accepted by the owner on 2026-12-31; three more were fixed instead"
affects: [32]

actuals:
  tokens: 64002
  tasks: 3
  commits: 20
commits: 20
plan_head_before: 608c159c0a729d82c0e85ddae03bd2a3a323f457
plan_head_after: 85768d947f8a8e5e5b98eca603346d377b5b6a9d

tech-stack:
  added: []
  patterns:
    - "A check of a change on the server asserts first that the server's file really changed"

key-files:
  created:
    - reopen_darwin.go
    - reopen_darwin.m
    - reopen_darwin_test.go
    - .planning/phases/31-remote-file-preview-and-editing/evidence/vm-saving.log
    - .planning/phases/31-remote-file-preview-and-editing/evidence/vm-apps.log
    - .planning/phases/31-remote-file-preview-and-editing/evidence/vm-endings.log
    - .planning/phases/31-remote-file-preview-and-editing/evidence/vm-no-way-in.log
    - .planning/phases/31-remote-file-preview-and-editing/evidence/vm-extra.log
  modified:
    - internal/sftptab/appcopy.go
    - app_edits.go
    - main.go
    - .planning/REQUIREMENTS.md
    - TESTING.md

key-decisions:
  - "TextEdit isn't offered .shtml, .xhtml and .webarchive files: it rewrites them or can't save them"
  - "The edits folder is edits.noindex; a file .metadata_never_index doesn't help on macOS 27.3"
  - "The owner's three checks wait for the first official v3.0 test build"

requirements-completed: [FILE-01, FILE-02, FILE-03, FILE-04, FILE-05, FILE-06, FILE-07]

duration: several sessions, not measured
completed: 2026-12-31
status: complete
---

# Phase 31 Plan 10: Saving, Mac Editors and Every Ending on a Signed Build Summary

**On signed builds, saves on real servers keep what a file had or ask first, two saves each in TextEdit, VS Code and vim arrive, and no crash, quit, update, move or logout lost an edit.** Portty ran in the test VM only. On the owner's own Macs nothing of this was tried.

## Results

| Item | Result |
|---|---|
| M-281 saving on real servers (10 checks) | all PASS |
| M-282 crash, quit, update, move, logout (8 checks) | all PASS |
| M-283 Mac editors (4 checks, and step 6) | all PASS |
| M-284 the app, notifications, old copies (6 checks) | all PASS |
| M-286 nothing seen from outside (2 checks) | both PASS |
| Three checks added from phases 30 and 32 | all PASS |
| M-287, the owner's three | **PENDING** |

The lines are in 31-RESULTS.md. Most checks ran on 2.9.25 to 2.9.28, the last ones on 2.9.29.

**The last part, 2026-12-31, on 2.9.29:** Portty's notifications and its Downloads folder were off in the VM. The owner allowed both. For the folder macOS asked for a password; the owner turned it on and typed it. Then:

- **Get Server's Version** puts the user's text into Downloads byte for byte, readable by the user alone and marked as downloaded, with a number if the name is taken. It works in the editor, from **Edits Not on the Server**, and for a file in TextEdit.
- A `.command` that came there this way: "Not Opened", nothing ran.
- Both notifications have the specified words. A click shows Portty and does nothing else.

## Still open, for the owner

1. **owner-editor, owner-server, owner-iphone** (M-287): with the first official v3.0 test build, on his Macs. The steps worked word for word in the VM.
2. The limits below are answered: on 2026-12-31 the owner accepted ten and had three fixed. The three wait for a signed build (31-LIMITS-NOTES.md).

## Accepted limits (accepted by the owner on 2026-12-31)

The full text is in 31-RESULTS.md.

- **The last instant before a save:** what another program writes on the server between Portty's last look and the replacement is lost with the old file.
- **Extra access lists, attributes and hard links** of a file don't survive a save, and Portty can't see that they were there.
- **A file that Portty has to write into** stays cut short on the server if the connection drops meanwhile, until you save again. Your text is kept on this Mac.
- **An editor that saves while you type** uploads unfinished text. TextEdit does so about half a minute after typing.
- **What a PDF does in macOS's own viewer, and what your chosen app does with a file,** is theirs to decide.
- **Another machine behind the same address:** Portty doesn't notice a changed jump host, or a name that leads elsewhere now. ssh's own check still applies.
- **WebKit's button "open in Preview"** leaves the PDF among the temporary files (F-1).
- **Copies for Mac apps have no mark of a download** (F-3). They can't be executed.
- **Typing in a text of 500,000 bytes** is as slow as in WebKit's own text area.
- **TextEdit leaves traces that are macOS's own:** versions, recent documents, now and then a learned word.

Fixed instead, on 2026-12-31: a crash cost up to five seconds of steady typing (now about two), a crash in the middle of a save left a hidden file on the server for good, and the row of a copy that was renamed in its app didn't say that nothing is uploaded any more.

## Task Commits

1. **Task 1, saving and Mac editors** - `21a4fd2b`, `40117d6e` (docs), `0fbf1e81` (fix)
2. **Task 2, every ending** - `bfbe5ed4` (docs)
3. **Task 3, no way in and the closing records** - `db62cebd`, `1b02c749` (docs), `a3b1b253`, `28862488` (fix), `99365253`, `b4052d9f`, `85768d94` (docs)

Also `d547fc39` (the five checks of the code review), and `ee26a12e` and `d8dd0415` (two tests that didn't wait long enough). The other commits in that range are the merge of 32-02 and the notes of 32-01.

## Deviations from Plan

**1. [Rule 1 - Bug] TextEdit rewrote .shtml and .webarchive files and couldn't save .xhtml.** They are refused now, with the reason (`0fbf1e81`).

**2. [Rule 1 - Bug] Spotlight found the text of kept edits** (F-9). The folder has another name now (`a3b1b253`).

**3. [Rule 1 - Bug] After Quit GUI Only a double-click on Portty didn't bring its window back.** Fixed in `28862488`.

**4. Vim's defaults:** as the plan says, from a terminal on the copy.

The plan stopped twice for the owner, because of the two switches in the VM.

## Checks

On the code of `85768d94`, with the merge of 32-02 in it, 2026-12-31. GitHub's Build doesn't run for this branch.

| Check | Result |
|-------|--------|
| Go 1.26.11 with -race -short, without internal/desktop | 18 packages passed, 12 of them from Go's cache |
| vitest | 189 files, 3,926 tests passed |
| tsc and the page's build | clean |
| Share removal, brand and traceability gates | clean |

The builds up to 2.9.29 were made before that merge. The first build with the iCloud entitlements is checked in phase 32.

## Unproven

- The owner's editor, servers and iPhone, and servers that aren't OpenSSH.
- macOS's own question about the Downloads folder: it was allowed in System Settings, so it didn't come.
- An update that fails while it installs, and a full disk on this Mac, on a signed build. Tests cover the full disk.
- More in 31-RESULTS.md.

## For phase 32

- The edits folder and `editor-app.json` stay on their Mac and must not be synced.
- The release notes and the README name the built-in editor's limits.
- deferred-items.md has what is left: an empty window while the page loads, and small things. The leftover part file and the row of a renamed copy are fixed since.
- The accepted limits a user should know, and the advice that goes with them: 31-RESULTS.md, For later phases.

## Next

The phase is not verified yet. After that: phase 32.

## Self-Check: PASSED
