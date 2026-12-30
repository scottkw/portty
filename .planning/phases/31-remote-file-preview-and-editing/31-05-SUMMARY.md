---
phase: 31-remote-file-preview-and-editing
plan: 05
subsystem: sftp
tags: [editor, conflicts, in-place-write, reconnect, dialogs]

requires:
  - phase: 31-03
    provides: "writeEdit with edited{known, into, mode}, the store of edits, errOwner, errFolder, errNoSwap, cutError"
  - phase: 31-04
    provides: "RemoteEditor with onKeep, edit.saved, the words of the states"
provides:
  - "AnswerSFTPEdit: cancel, overwrite, server (changed), create (gone), into (can only be written into)"
  - "Get Server's Version: the user's version goes to Downloads first"
  - "Edit.Cut: the server's file may be cut short; on the disk before the first byte"
  - "What was saved while the link was down goes up after Reconnect"
  - "Banners with Upload Again, Reconnect and Cancel; the sign-in's question over the editor"
  - "closeAsk and askToClose: an editor with changes asks before it closes"
affects: [31-06, 31-07, 31-09, 31-10]

actuals:
  tokens: 52677
  tasks: 3
  commits: 14
commits: 14
plan_head_before: 64a350c1846ba4a082d276f2ab924d541d4b5429
plan_head_after: 9dafd105653867905fafd0fd8666548eee9043e5

tech-stack:
  added: []
  patterns:
    - "A question is about one content of one file (about{real, hash}); an answer counts for nothing else"
    - "Consent to write into a file is the file's real path, and is checked only after the swap was refused"
    - "The page's question at closing keeps its buttons while it is open; Don't Save counts only if nothing changed since"

key-files:
  created:
    - internal/sftptab/editquestion.go
    - internal/sftptab/editquestion_test.go
    - frontend/src/components/EditQuestionDialog.tsx
    - frontend/src/components/__tests__/EditQuestionDialog.test.tsx
  modified:
    - internal/sftptab/edits.go
    - internal/sftptab/write.go
    - internal/sftptab/place.go
    - internal/sftptab/tab.go
    - app_edits.go
    - frontend/src/App.tsx
    - frontend/src/components/RemoteEditor.tsx
    - TESTING.md

key-decisions:
  - "The swap is tried first at every save, so the consent to write into a file is only used when it is needed"
  - "A file that Portty cut short is known by its content: empty, or the beginning of what was sent. The next upload then repairs it without a question"
  - "After Reconnect only saves that failed for the lost link go up; every other failure waits for Upload Again"
  - "Don't Save that arrives while an upload runs keeps the edit, since the server's file can still be cut short"
  - "A file is not emptied when the server says that its disk has no room for the new content"

requirements-completed: []

coverage:
  - id: D1
    description: "A file that changed, is gone, or can only be written into asks first; Cancel is the default and writes nothing"
    requirement: "FILE-05"
    verification:
      - kind: unit
        ref: "editquestion_test.go#TestEditChanged_*, #TestEditGone, #TestEditInto_*; EditQuestionDialog.test.tsx"
        status: pass
      - kind: manual_procedural
        ref: "Real servers and owners, M-281 (31-10)"
        status: unknown
    human_judgment: false
  - id: D2
    description: "A cut write into a file is said in the banner, is on this Mac's disk, and is repaired by the next upload"
    requirement: "FILE-06"
    verification:
      - kind: unit
        ref: "editquestion_test.go#TestEditInto_Cut, #TestEditInto_CrashAnywhere; RemoteEditor.test.tsx#a file that is cut short"
        status: pass
      - kind: manual_procedural
        ref: "A link that dies on the way, M-281 save-into-cut (31-10)"
        status: unknown
    human_judgment: false
  - id: D3
    description: "Saves during a lost link go up after Reconnect, never to another server"
    requirement: "FILE-06"
    verification:
      - kind: unit
        ref: "edits_test.go#TestEdits_AfterReconnect"
        status: pass
    human_judgment: false
  - id: D4
    description: "An editor with changes asks before it closes"
    requirement: "FILE-04"
    verification:
      - kind: unit
        ref: "App.editor.test.tsx#closing an editor with changes, edits_test.go#TestEdits_KeepWhileUploading"
        status: pass
    human_judgment: false

duration: 60min
completed: 2026-12-30
status: complete
---

# Phase 31 Plan 05: Questions, Failures, Reconnect Summary

**A save never overwrites or cuts short a server's file without an answer, a failed one says what to press, and closing an editor with changes asks first.**

## What works now

- **Changed on the server.** Cancel, Get Server's Version (yours goes to Downloads first), or Overwrite.
- **Gone from the server.** Create It Again makes it with the mode it had, while its name is free. A folder that is gone is named, and nothing is made.
- **Can only be written into** (another owner, a folder without write permission, a server without the one-step swap). Portty says why and asks once per file, until it is closed. If the write is cut, the banner says that the server's file is cut short, and the next upload repairs it without a question.
- **Lost link.** Typing goes on. The banner has Reconnect, and the sign-in's question opens over the editor. What was saved meanwhile goes up by itself, one file after the other, each with its check.
- **Closing with changes** asks, by button, menu and ⌘W: Save, Don't Save or Keep for Later, depending on the state.

Not there yet: a list of the kept edits (31-06). Until then **Keep for Later** keeps them safely, but nothing in Portty shows them.

## Task Commits

1. **Task 1: changed on the server** - `ff911c6a` (test), `ae4b5a26` (feat), `cbe4a2b6` (notes)
2. **Task 2: gone, or only to be written into** - `bf296382` (test), `7dc02afc` (feat)
3. **Task 3: failures, a lost link, closing** - `ae7612a0` (test), `9dafd105` (feat)

The measured count of 14 has 7 that aren't this plan's: five of 32-01, their merge, and `d7b4b236` (CI). The tokens leave out their scripts and notes.

## Checks

On the code of `9dafd105`, Go 1.26.11:

| Check | Result |
|-------|--------|
| The seven named tests of Task 2 and the two of Task 3, three times with -race | all ran, all passed |
| Go with -race -short without internal/desktop, no cache | 17 of 18 packages passed; `TestHandoff_HappyPath` in internal/daemon failed (below) |
| internal/daemon once more, alone | passed (280 s) |
| vitest | 186 files, 3775 tests passed |
| tsc and the page's build; go build, go vet, gofmt | clean |
| Share removal, brand and traceability gates | clean |
| Packages (package.json, lock file, go.mod) | unchanged |

## Ways a version can still be lost or a file cut short

1. **Overwrite** deletes the server's version, and **Don't Save** the user's. Both say so.
2. **A cut while writing into a file** leaves it cut short until the next upload. Portty, the Mac or the link can end there. The text is on this Mac before the file is emptied, but after a crash nobody says it before 31-06.
3. **Cut, and then the path leads to another file:** if the user overwrites that one, the first stays cut short, and Portty no longer mentions it.
4. **The server's disk fills up while Portty writes into a file**, or a quota it doesn't tell of: cut short, with the banner.
5. **The instant between the last look and the write.** Another program's change in it is overwritten. For a write into the file this is the time between its hash and emptying it.
6. **A file that somebody emptied after Portty's cut write** counts as left by Portty and is written without a question. There is nothing in it to lose.
7. As in 31-04: a crash within a second of the last key, and a disk of this Mac that is full. In that case an editor with changes can't be closed at all, since its text can't be kept first; Quit is the way out, without the text.

Not a loss, but not exact:

- The banner about a cut file stays when somebody else repairs it, until the next upload.
- The file can be refused as "the disk is full" although its own old content would have made room.
- If a file that was gone comes back with its old content after a failed creation, a needless question can come.

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 2 - Missing] A file was emptied although the server's disk had no room**
- **Found during:** Task 2. The answer "full" came only after the old content was gone.
- **Fix:** Portty asks for the free space first. A server that names no disk size isn't believed when it says 0.
- **Commit:** `7dc02afc`

**2. [Rule 2 - Missing] Don't Save could throw away the only whole copy**
- **Found during:** Task 3. An upload after Reconnect can begin while the question is open. If it is cut, the server's file is short and the edit would be deleted.
- **Fix:** Go keeps an edit whose upload runs. The page asks anew when the state isn't the one the question named.
- **Commit:** `9dafd105`

**3. [Rule 2 - Missing] Reconnect in the editor could not have asked for a password**
- **Found during:** Task 3. The question of a sign-in opened only over the SFTP tab.
- **Commit:** `9dafd105`

**4. [Rule 1 - Bug] Task 2's commit broke a test of the root package**
- **Found during:** Task 3's full run. `TestSFTP_EditEndToEnd` compares the question's JSON, which has `cause` and `folder` since `7dc02afc`. Task 2's own commands don't run that package, so the test fails on that one commit.
- **Commit:** `9dafd105`

### Different from the plan's text

- **While the link is down a failed upload has no Upload Again**; it could only fail again. The link's banner stands below it.
- **A new sentence** for a server that has another key after a reconnect: **Couldn't reconnect. The SFTP tab says why.** Both are in 31-UI-SPEC.md.
- **A Return on a banner's button acts when it is let go.** The keyboard goes to the text then, where a held Return would make new lines.
- **The closing question brings its tab to the front.**
- **setuid and setgid files** that could only be written into are refused without a question: writing takes those bits away.
- Task 1's differences are in 31-05-TASK1-NOTES.md.

## Failed once, passed later

- **`TestHandoff_HappyPath`** (internal/daemon, not touched here): "a wrong token got 302 after the handoff". Then it passed 20 times. The likely cause is the test: it makes the wrong token by writing `xx` over the last two characters, and Go's decoder ignores the last two bits, so a signature that ends in `xw` stays the same one, about once in 1024 runs. I checked the decoder, not that run's token. Not changed; it is in deferred-items.md.
- **`TestGetSessionStyledTailLines_UnstrippedQueryNeverHangs`** ran into its 10 seconds while two of my full runs overlapped by mistake. It passed in the clean run.
- `TestSFTP_EditEndToEnd` was a real failure and was fixed (above).

## Unproven

- Real servers, a real second owner and group, a link that really dies while a file is written into: M-281, 31-10.
- The dialogs and banners in the real web view, light and dark, and with VoiceOver: jsdom only.
- macOS's question about the Downloads folder.
- Free space on servers other than macOS's own.

## Next

31-06: the list of kept edits, closing an SFTP tab with edits, quit and update. `closeEditors` still keeps without a question, and `onKeep` can also save.

## Self-Check: PASSED
