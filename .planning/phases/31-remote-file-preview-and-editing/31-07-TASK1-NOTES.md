# Phase 31, plan 07: notes on Task 1 (a server's text in the Mac's text editor)

For the executor of Tasks 2 and 3 and for 31-07-SUMMARY.md, which is not written yet. Tasks 2 and 3 are not started. FILE-01 to FILE-07 stay open.

## Commits

`plan_head_before: db4e741f518ca798ae4d1f44e2b80ebc5c27bbca` (also in `.git/gsd-plan-head-before-31-07`)

| Commit | What |
|---|---|
| 563e9828 | failing Go tests, with stubs |
| 78de6397 | Go: the copy, the watcher, the native calls, the bindings' Go side |
| b772f455 | failing page tests, and the bindings' page side |
| 0147a3e9 | page |
| the one with this file | TESTING.md and these notes |

## What works now

**Open in {app}** by menu, ⌘E and the button in four refusals; the app is the Mac's own for plain text. Each save there is on the server a few seconds later, with the checks of every other edit. The row under the panes says how far it is. Nothing of this ran with a real app: that is M-283 (31-10).

## What the code gives

Go, `internal/sftptab`:

- **An edit is for a Mac app when `Edit.App != ""`.** `Edit.Tab` is then the SFTP tab that watches its copy; `""`: nobody watches it. So `Tab != ""` is still "it is open somewhere". `edit.tab` is the same tab for as long as it watches.
- New state `EditOpening`. Its edit is in the list before anything is read, without a key, without a record and with nothing on the disk.
- On the disk: `edits/{id}/edit.json` with `app` and `copy` (the copy's name, bytes), and `edits/{id}/copy/{name}`. No `text`. `{name}` is the last part of the file's real path.
- `Tab.openInApp(folder, item) Opened`: `Open(…, "app")`. `Tabs.StopEdit(id)` ends an opening. `Tabs.TextApp() string`.
- `Tabs.App func() (MacApp, Problem)`, `Tabs.OpenIn func(MacApp, file) error`, `Tabs.looks` (the watcher's clock in tests; `appDesk.look(t, n)`).
- `Opened.App` (the app's name) and `Opened.Other *Edit` (what has the file: `open_here`, `edit_here`, `open_there`). `Tabs.inUse(key)` decides between the three.
- `Tab.copyOut` claims the key, then writes record and copy. `Tabs.watchCopy` starts the watching. `Tabs.watchCopies` is the one goroutine, `Tabs.look(e)` one look at one copy, `edit.readCopy()` one whole reading, `Tabs.take(e, content)` makes that the newest content.
- `Tabs.unlist(e)` takes an edit out of the list and touches no file.

Root package: `defaultTextApp`, `appInfo`, `openInApp` (native, refuse in a test binary), `textAppFunc` and `openInAppFunc` (a test sets its own), `textApp()`. Bindings: `SFTPTextApp() string`, `StopSFTPEdit(id)`, `OpenSFTPFile(…, "app")`.

Page: `OpenHow`, `FilePane` prop `app`, its `offer` (the button of a message, tied to that message's text), `openThere(name, edit)`; `rowsOf(tab)` in App.tsx is the watched files of an SFTP tab and then `keptOf(tab)`; `shownTime` in `lib/fileList.ts`.

## Differences from the plan

| What | Why |
|---|---|
| No mark of a download on a working copy | fact quarantine-open is FAIL. The copy isn't made with `macPlace.create`, which sets it. `TestAppCopy_OpenAndSave` proves there is none, and that a copy can't be executed |
| `TestAppCopy_BadName` is a test of its own | a name that isn't UTF-8 needs the server in memory; APFS has no such file |
| Three more Go tests: `_Cancel`, `_Stays`, `_NoLink`, and `_NotBoth` | what happens to a copy when something ends is where a text could be lost |
| Portty's editor and an app never have the same file at once, from Task 1 on | without that rule two editors would write to one file until Task 3. Interim: `open_here` also comes for an editor without changes, and a second **Open in {app}** says `open_there` |
| `settle`, `load`, `CloseEdit`, `DraftEdit`, `SaveEdit`, `OpenKept`, `UploadEdit`, `SaveEditCopy`, `AnswerEdit` (server) and the counts know of an app's edits | each of them would have removed, ignored or rewritten a copy |
| `keepEdits` doesn't wait for an app's edits | the page has no text of them |
| ⌘E is left alone in this Mac's pane | as ⌘I |
| `app.go` and `style.css` unchanged | not needed |

## What Task 2 must know

- `look` has the rules: the same stamp (file number, size, both times) at two looks one second apart, then one reading, which counts only when the stamp is still the same after it. `edit.known` is the stamp that was read last, `edit.seen` that of the last look; both belong to the watcher alone.
- **Not there yet:** the five seconds for a copy that is empty (`shortcut:` comment at `look`: an app that empties the file and fills it more than a second later puts an empty file on the server, until its next look); a failed state for a copy that isn't a file, can't be read or is over 20 MB (now it is tried again every second and says nothing); a missing copy says nothing either.
- `take` and the upload happen under `e.disk`: a tab that closes meanwhile finds the edit before or after both. The upload is `Tab.upload`, so an install, a lost link and a running upload are handled there.
- The time isn't an input of `look` yet; `looks` sends it, and `watchCopies` drops it.

## What Task 3 must know

- A watched row in the state waiting has **no dialog yet**: `editAsk` still looks at `keptOf`, not `rowsOf`. The row and the tab say it, and closing the SFTP tab keeps the edit. A failed watched row has no buttons yet either.
- `AnswerEdit(…, "server")` does nothing for an app's edit, although the dialog of a kept one offers it.
- The sentence for a file that is open there names **Stop Uploading**, which doesn't exist yet.
- `UploadEdit(id)` answers "" for a watched edit; **Upload Again** needs its own way. The same content saved again after a failure isn't uploaded: its hash isn't new.
- `inUse` compares the server's identity and the real path (`Edit.Key`). A kept edit has its key from its record.
- **Open in {app}** for a file already open there must open `e.copyFile()` again.
- `settle(e, true)` removes an app's copy. It refuses while a tab watches it (`Edit.Tab`), so **Discard** of a watched row has to end the watching first.

## For 31-08

Unchanged copies are on the disk and in no list. Only a start compares them (`load`); the other two moments are 31-08's. `Edits()` shows a changed one from an earlier run as kept, with its app's name.

## Ways a save could be missed

1. A save in the last two seconds before its SFTP tab closes or Portty quits, and every save after that: on this Mac's disk, listed at the next start, not before.
2. Saves after an opening that was cancelled or that macOS said failed, when the app got the copy all the same: the same.
3. **Save As**, or a copy that is moved or renamed: Portty watches one name in one folder.
4. A copy that Portty can't read, or over 20 MB: silent until Task 2.
5. The same content once more after a failure: not tried again until Task 3.

In 1 to 4 the text itself is where the app put it; Portty removes a copy only for **Discard Edit**.

## Ways a copy could run something

1. The Mac's app for text is whatever the user or another app made it. One that runs what it opens would run a server's file; Portty can't tell.
2. VS Code with a `.code-workspace` file that has a task for opening: VS Code asks about trust first. To be seen in M-279.
3. A copy has no mark of a download. Without its execute permission a `.command` file doesn't run by a double-click in Finder either, but **Save As** or `chmod` in the hands of the user makes a file that macOS doesn't warn about.
4. TextEdit draws other rich formats than `.html` and `.htm` too (`.rtf`, `.webarchive`, `.xhtml`): not measured, not refused.

## Results

On this Mac, after the last change of code (0147a3e9):

- The plan's first check: 4 tests, 3 runs each, pass. All `TestAppCopy_*` 8 times more with `-race`: pass.
- The plan's second check: pass.
- `go test -race -short` of all packages without `internal/desktop` and `internal/daemon`: pass. `internal/daemon` alone afterwards: pass.
- vitest: 188 files, 3,870 tests, pass. Page build, tsc, `go build`, `go vet`, gofmt: clean. The three gates: clean.
- GitHub's Build workflow doesn't run for this branch.

No test failed once and passed later without a change. While the task was written, `TestAppCopy_BadName` failed because its file's content wasn't UTF-8 either, and seven page tests because they knew neither ⌘E nor the new menu item, or had a wrong expectation of mine; all were corrected.

## Not checked

No app was started, so: that macOS opens the copy in the named app and no other, the wait for macOS's answer, its words for an app that won't start, how TextEdit, VS Code and vim save, and the look of the row and the button. All of it is M-279 and M-283 in the VM (31-10). `internal/desktop` wasn't run; nothing in it changed.
