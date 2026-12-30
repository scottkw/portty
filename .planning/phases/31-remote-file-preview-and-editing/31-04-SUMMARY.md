---
phase: 31-remote-file-preview-and-editing
plan: 04
subsystem: sftp
tags: [editor, undo, find, safety-copy, webkit]

requires:
  - phase: 31-03
    provides: "RemoteEditor, DraftSFTPEdit and SaveSFTPEdit, the store of edits, serverPlace.mayWrite"
  - phase: 31-01
    provides: "What WebKit does to undo, large texts, the copy behind the text and substitutions"
provides:
  - "The editor says in words where an edit is, in bar and tab, and keeps what is typed on this Mac"
  - "Edit.ReadOnly: a file the server doesn't let the user write to is only shown; Go keeps nothing of it"
  - "TextHistory: undo and redo for each editor, never in a hidden one"
  - "Find in the editor, with FindBar's new props label and plain, and findAll in lib/textFind.ts"
  - "edit.saved: an upload sends what was saved, not what was typed since"
affects: [31-05, 31-06, 31-09, 31-10]

actuals:
  tokens: 23868
  tasks: 3
  commits: 6
commits: 6
plan_head_before: 5e21bc36fb7e423c64d3d19645fd70371bf18995
plan_head_after: 1c766a49ef19c71fe12f13605f3b65ec1c8ae9aa

tech-stack:
  added: []
  patterns:
    - "wordsOf is the only place with the words of a state"
    - "Every call to Go goes through give; draft compares only after the calls before it are answered"
    - "A long undo step goes in with setRangeText, and only its last character with execCommand"

key-files:
  created:
    - frontend/src/lib/textHistory.ts
    - frontend/src/lib/textFind.ts
    - frontend/src/lib/__tests__/textHistory.test.ts
    - frontend/src/lib/__tests__/textFind.test.ts
    - frontend/src/components/__tests__/RemoteEditor.test.tsx
    - frontend/src/components/__tests__/RemoteEditor.find.test.tsx
  modified:
    - internal/sftptab/edits.go
    - internal/sftptab/open.go
    - internal/sftptab/edits_test.go
    - frontend/src/App.tsx
    - frontend/src/components/RemoteEditor.tsx
    - frontend/src/components/FindBar/FindBar.tsx
    - frontend/src/components/__tests__/App.editor.test.tsx
    - frontend/src/style.css
    - TESTING.md

key-decisions:
  - "A read-only file is in no list of Go; opening it again reads it anew and takes the place of its tab"
  - "Any clear no to the write check makes a file read-only; a lost link or a missing file is an error of the opening"
  - "What is typed after a save isn't uploaded with it"
  - "A refused safety copy is tried again every five seconds, also when nobody types"
  - "Find forgets its text when it closes, as the terminal's does"

requirements-completed: []

coverage:
  - id: D1
    description: "Typed text is on this Mac within a second of the last key, and every five seconds while typing goes on"
    requirement: "FILE-06"
    verification:
      - kind: unit
        ref: "RemoteEditor.test.tsx#the safety copy, edits_test.go#TestEdits_Draft"
        status: pass
      - kind: manual_procedural
        ref: "A killed app on a signed build, M-280 (31-09)"
        status: unknown
    human_judgment: false
  - id: D2
    description: "Bar, tab and Save say where the edit is; a file the user may not change is only read"
    requirement: "FILE-04"
    verification:
      - kind: unit
        ref: "RemoteEditor.test.tsx#what it says, edits_test.go#TestEdits_ReadOnly, #TestEdits_RightTakenAway"
        status: pass
    human_judgment: false
  - id: D3
    description: "Undo works per file; Find never changes the text"
    requirement: "FILE-04"
    verification:
      - kind: unit
        ref: "textHistory.test.ts, RemoteEditor.test.tsx#typing, RemoteEditor.find.test.tsx, textFind.test.ts"
        status: pass
      - kind: manual_procedural
        ref: "A real window, the Edit menu, input methods, VoiceOver: M-280 and M-285 (31-09)"
        status: unknown
    human_judgment: false

duration: 30min
completed: 2026-12-30
status: complete
---

# Phase 31 Plan 04: Complete Editor Summary

**The built-in editor has undo for each file, Find, words for every state, read-only files, and a copy of what is typed on this Mac within a second of the last key.**

## What works now

- **States.** Bar, tab and **Save** say Edited, Uploading, Saved on the server, Not uploaded or Read-only. ⌘S during an upload saves once more afterwards.
- **Safety copy.** It is made 0.8 s after the last key, and every 5 s while typing goes on. If this Mac refuses it, a banner says so and Portty tries again every 5 s.
- **Read-only.** A file the user may not write to opens without **Save**. Nothing of it is on this Mac's disk. After **Permissions…**, opening it again makes it editable.
- **Undo.** ⌘Z, ⇧⌘Z and the menu's Undo work only in the text that has the keyboard. Tab puts in a tab character, ⇧Tab goes to **Save**.
- **Find.** ⌘F, ⌘G, ⇧⌘G, Return, **Aa** and Esc. The match is marked behind the text, and closing Find selects it.

Not there yet: the questions and the buttons in the banners (31-05), the last copy at quit and the list of kept edits (31-06).

## Task Commits

1. **Task 1: states, read-only, safety copy** - `20e76f49` (test), `17e0f1f7` (feat)
2. **Task 2: typing, undo, changing tabs** - `ed652828` (test), `a8f45a9a` (feat)
3. **Task 3: Find** - `18911afb` (test), `1c766a49` (feat)

## Checks

| Check | Result |
|-------|--------|
| TestEdits_ReadOnly, TestEdits_RightTakenAway with -race | both ran, both passed |
| Go with -race -short without internal/desktop, on `1c766a49` | 18 packages, all passed |
| go build, go vet (without internal/desktop), gofmt | clean |
| vitest, on the page's last code | 185 files, 3717 tests passed |
| tsc and the page's build | clean |
| Share removal, brand and traceability gates | clean |
| package.json and pnpm-lock.yaml against the plan's base | unchanged |

FindBar's own tests and the terminal's are unchanged and pass.

## Measured

**In WebKit, outside the app.** The real RemoteEditor ran in a small throwaway program on this Mac: a web view without a visible window, its files in the scratch folder, no Portty. Keys were sent as macOS key events.

- **`execCommand('insertText')` takes about 30 ms for each line in a large text.** Putting back 10,000 lines took 80 s, in which the whole window would have stood still. The design of fact undo was only measured with single characters. With setRangeText for all but the last character the same undo takes about 10 ms, and macOS still announced its menu's Undo.
- WebKit doesn't scroll to a change made this way, so the text area gives up the keyboard for an instant and takes it back.
- The copy behind the text was the same as the text pixel for pixel at four scroll positions, and as high at 381 widths, with one scroll bar style.
- With 499,000 bytes, Find took about 10 ms for a step or a count.

**A draft of 500,000 bytes is cheap enough.** Go needs about 10 ms for it, two flushed files included, and 50 bytes cost the same: the flushing is what takes time. A text grown to 20 MB takes about 31 ms, at most 41 ms. This was measured on this Mac, without the way from the page to Go. Someone who types without a pause writes about 6 MB a minute.

## Ways typed text can still be lost

1. **The app ends** (crash, kill, power) before the copy: what was typed since the last key pause of 0.8 s, at most about 5 s of typing.
2. **Quitting** makes no last copy yet, so the same is lost. 31-06 adds it.
3. **This Mac's disk is full or refuses.** The text is only in the window then. The banner says **Save soon**, but Save needs the same disk first and fails too, so the advice doesn't help. No plan has an answer; the way out today is ⌘A, ⌘C or freeing space. This needs a decision.
4. **A key in the instant** between a closing tab's last copy and the tab going away.
5. **The editor itself fails to draw.** What the last copy hasn't got is gone.
6. **Two Portty at once**, as in 31-03.

Kept edits are safe on the disk but can't be seen before 31-06. Undo steps go with the tab, and the oldest go above 20 MB. What can happen to the server's file is in 31-03-SUMMARY.md.

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 1 - Bug] An upload would have sent half-typed text**
- **Found during:** Task 1. An upload that ran again took the newest text on this Mac, which since this plan can be a draft after the last ⌘S.
- **Fix:** `edit.saved` holds what was saved. An edit from an earlier run starts with its kept text, never with nothing.
- **Commit:** `17e0f1f7`

**2. [Rule 1 - Bug] "As on the server" was compared with an old text**
- **Found during:** Task 1. After an upload with typing meanwhile, going back to the text from before looked unchanged.
- **Fix:** The page then compares with what it saved last.
- **Commit:** `17e0f1f7`

**3. [Rule 1 - Bug] Undo of a long step would have stopped the window** (see Measured)
- **Commit:** `a8f45a9a`

**4. [Rule 2 - Missing] A refused text that Go's state doesn't tell**
- **Found during:** Task 3. If Go doesn't know the edit or gives no answer, nothing was shown.
- **Fix:** The same banner, with that reason.
- **Commit:** `1c766a49`

### Different from the plan's text

- **setRangeText** is used in undo, so not all of a step goes in by `execCommand`. `value` is never written.
- **⇧Tab is taken** and puts the focus on **Save**: WebKit skips buttons unless keyboard navigation is on in System Settings.
- **⌘S, ⌘F, ⌘G and Esc** are heard on the whole editor, so they work from the find field too. Not on the window.
- **TabBar.tsx** needed no change: it shows the word it is given.
- **TestEdits_RightTakenAway passed before the code**; 31-03 already held it.
- **TestEdit_OpenSave** now expects the file to be opened twice: once to read it, once to ask whether it may be written to.

## Failed once, passed later

No test passed later without a change. Two mistakes on the way:

- **`17e0f1f7` was first committed with a finding of the share-removal gate**, because my script hid the exit code. The words were in a test's name. The local commit was amended, and the script stops now.
- TestEdit_OpenSave and TestEdits_BadRecord failed after the first version of Task 1. The second had found that an upload of an older edit would have sent an empty file; that never was in a commit.

## Unproven

- A real window on a signed build: typing speed, both scroll bar styles, light mode, 800 × 600, the find bar's look, VoiceOver (31-09, M-280 and M-285).
- Input methods, dictation, dead keys and the accent menu with real macOS input; the tests only play an input method.
- The menu's **Undo** can be dim after a change of tabs until something is typed. ⌘Z works then.
- A killed app with unsaved typing: M-280, step 6.
- Servers other than macOS's own.

## Next

31-05: the banner's buttons and the questions; `edit.saved` is what a save after Reconnect has to send. 31-06: `onKeep` is the function for the last copy at quit. 31-09: M-280.

## Self-Check: PASSED
