---
phase: 31-remote-file-preview-and-editing
fixed_at: 2026-12-30
review_path: .planning/phases/31-remote-file-preview-and-editing/31-REVIEW.md
iteration: 1
findings_in_scope: 16
fixed: 16
skipped: 0
status: all_fixed
---

# Phase 31: Code Review Fix Report

**Source review:** `31-REVIEW.md` (read at 5606c41e), and F-2 and F-7 of `31-SECURITY-REVIEW.md`
**Iteration:** 1

**Summary:** the 14 findings of the review and the two of the security review are fixed, none is skipped. Each claim was checked in the code first and each one holds. Each fix has a test that failed before it, but for F-2: there the code came before the test. Everything ran in the main checkout, no worktree. Nothing was seen in the real app yet.

All of these change logic, so a human should look at them: fixed, requires human verification.

## Fixed Issues, Go

### GO-WR-01: Portty crashes when an editor is closed at the end of Get Server's Version

**Commit:** c110e986
**Applied fix:** when `settle` finds that the edit has no tab any more, it lets go of the tab and of the page's name for it together. The crash was reproduced (index -1 in `editquestion.go`).
**Test:** `TestEditChanged_ClosedAtTheEnd`

### GO-WR-02: The working copy for a Mac app isn't flushed

**Commit:** 42f5ab90
**Applied fix:** `layCopy` flushes the copy to the disk before it gets its name.
**Test:** `TestAppCopy_OnDiskFirst`. It shows the order of the calls, not a power cut.

### GO-IN-01: An edit opened in a second tab while the first still uploads it

**Commit:** cc8b67b4
**Applied fix:** it isn't taken over until the upload is over; the second tab says that it is in use.
**Test:** `TestKept_OpenMyEdit`, "not while another tab uploads it"

### GO-IN-02: A file whose size the server doesn't tell can never be saved

**Commit:** 1c578ff2
**Applied fix:** it opens for reading only.
**Test:** `TestOpen_SizeUntrue`
**Limits:** its banner says that the server doesn't let you change the file, which isn't the exact reason. A log that grows in the instant of opening is read-only too; opening it again helps.

### GO-IN-03: Kept edits and Get Server's Version don't ask whether the window is protected

**Commit:** 591ef82a
**Applied fix:** both ask, with the same message as opening a file.
**Test:** `TestSFTP_KeptEdits`

### GO-IN-04: Upload takes a Mac app's copy as it is in that instant

**Commit:** f939f875
**Applied fix:** when the copy is empty and the text wasn't, Upload waits one second, without any lock, and looks once more.
**Test:** `TestOldCopy_UploadEmptiedFirst`
**Limit:** a copy that is empty on purpose takes a second longer. An app that needs more than a second is still caught in between.

### F-2: A folder without end fills the memory

**Commit:** 7f3d1130
**Applied fix:** the filter on the server's answers (`internal/sftptab/answers.go`) adds up what one reading of a folder brings, 256 bytes for each name beside its text. Over 512 MB the reading ends with "the folder has too many items", never with a short list. File data doesn't count, the sum begins anew with each folder, and the connection goes on.
**Test:** `TestRemote_EndlessFolder`, with a limit of 1 MB: names for ever, answers without a name for ever, an honest folder read ten times, a file of 3 MB
**Limits:** a tree of ever new folders, each below the limit, isn't bounded. Answers without a name end only after about two million of them; they take time and no memory.

## Fixed Issues, page

### PAGE-WR-01: The editor takes the keyboard from an open dialog

**Commit:** 57a6929a
**Applied fix:** under any dialog an editor isn't active, so a file that arrives behind Settings takes no keys.
**Test:** `App.editor.test.tsx`, for Settings, New Session and the question at quitting, and for Settings over the editor's own question

### PAGE-WR-02: After a click beside the text, ⌘S, ⌘F and typing go nowhere

**Commit:** 57a6929a
**Applied fix:** a click on the bar or a banner leaves the keyboard where it is, or brings it back to the text or the find field. A click on the tab in front gives it the keyboard; not in a browser, where a phone's keyboard would come up.
**Test:** `RemoteEditor.test.tsx`, `App.editor.test.tsx`
**Limit:** the path and a banner's text can't be selected with the mouse any more. Their tooltips show them whole.

### PAGE-WR-03: A file that finished just as another one was opened stays open in Go without a tab

**Commit:** fa597de6
**Applied fix:** it opens as a tab behind the one asked for last. The other way, to close it in Go, could have thrown away an edit that was kept before. A read-only file is still dropped, because Go keeps nothing of it.
**Test:** `App.editor.test.tsx`

### PAGE-WR-04: Esc in the find field also ends full screen

**Commit:** ba37eae0
**Applied fix:** the find bar uses the key up. It is the terminal's find bar too, so both are fixed.
**Test:** `RemoteEditor.find.test.tsx`

### PAGE-IN-03: ⌘W acts behind the question about closing an SFTP tab

**Commit:** ef07494c
**Applied fix:** while that question is open, or opens meanwhile, no editor closes and none asks.
**Test:** `App.edits.test.tsx`

### PAGE-IN-01, PAGE-IN-02, PAGE-IN-04 and F-7

**Commit:** 53ff867e
**Applied fix:**
- IN-01: the cursor is noted when an accent begins, so undo goes back to it.
- IN-02: a held ⌘S saves once.
- IN-04: the text is set once at the start and isn't React's `defaultValue` any more, which React wrote again at every key.
- F-7: the text area's name ends with ", read-only". 31-UI-SPEC.md said that macOS announces it; corrected.

**Test:** `RemoteEditor.test.tsx`, one each

## Verification

All in the main checkout at 53ff867e, with Go 1.26.11. Each ran once and passed at the first try.

- `go vet ./...` and `gofmt`: clean.
- `go test -race -short -count=1` for all packages but `internal/desktop` and `internal/daemon`: 17 packages with tests passed (`internal/sftptab` 66 s).
- `internal/daemon` alone, the same way: passed, 270 s.
- vitest: 189 files, 3,926 tests passed. `tsc` and the frontend build passed.
- `check-share-removal.sh`, `check-brand.sh`, `check-traceability-paths.sh`: passed.

`internal/desktop` was not run. The page's commits were tested together, not one by one.

**Not proven:** nothing was tried in the real app, with VoiceOver or in real full screen. Five checks wait for 31-10 as PENDING lines in `31-RESULTS.md`: editor-clicks, find-esc, late-file, typing-find, voiceover-read-only. The folder without end wasn't tried again on a signed build. Whether typing got faster by IN-04 wasn't measured.

---

_Fixer: Claude (gsd-code-fixer)_
_Iteration: 1_
