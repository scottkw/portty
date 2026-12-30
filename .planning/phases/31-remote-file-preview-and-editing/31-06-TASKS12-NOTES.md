# Phase 31, plan 06: notes on Tasks 1 and 2 (kept edits are shown and finished; their questions; opening their files)

For the executor of Task 3 and for 31-06-SUMMARY.md, which is not written yet. Task 3 (close, quit, update, delete a connection) is not started. FILE-01 to FILE-07 stay open.

## Commits

`plan_head_before: 1800b3b61949b4c2a5894af3bf6c3b52f8521cf1` (also in `.git/gsd-plan-head-before-31-06`)

| Commit | What |
|---|---|
| d75254a9 | Task 1, failing Go tests, with stubs |
| b8a8535c | Task 1, Go and bindings |
| ba89140d | Task 1, failing page tests |
| 5dc98369 | Task 1, page |
| fbc8dc40 | Task 2, failing Go tests, with a stub |
| 66b94672 | Task 2, failing page tests |
| c5aeb18a | Task 2, Go and page, and Task 3's text about a full disk in the plan and 31-UI-SPEC section 6 |

## What the code gives

Go, `internal/sftptab`:

- **`Edit.Tab` is "" when an edit has no editor.** That is the test everywhere, in Go and in the page. `edit.tab` means something else now: the SFTP tab whose link carries the uploads. Without an editor it is the tab that uploads it, and nil for none.
- `Tabs.Edits() []Edit` also tries again to read what couldn't be read, and looks which saved connections are gone. `Edit.Gone bool`. "Broken" of the plan is the field there was already, `Edit.Unreadable string`.
- `Tabs.UploadEdit(id) (conn string)`: "" when nothing will come of it. It marks the edit (`wanted`) and calls `uploadWanted` in each tab of that connection with a link. `Tab.uploadWanted` also takes marked edits without an editor.
- `Tabs.GiveUp(conn)` takes the marks of a connection back: called when a sign-in is cancelled (`Tab.over`), when a tab closes (`closeEdits`), and when `OpenSFTPTab` refuses.
- `Tabs.SaveEditCopy(id, to) EditCopy{Name, Problem}`, `Tabs.DiscardEdit(id) Problem`.
- `Tab.OpenKept(id) Opened`. `Opened.Kept []Edit`: nothing was opened, these wait. `Tab.begin` and `register` look for them (`asksFor`).
- `settle(e, discard bool) error` is still the only function that removes an edit's folder. It does nothing to an edit that has an editor or is being uploaded, whatever its caller thought.
- An edit without an editor whose upload fails or asks keeps that state while its SFTP tab is open, and becomes `kept` when the tab closes.
- Question IDs rise over all edits (`edits.asked`), so the lower one came first.

Bindings: `UploadSFTPEdit(id) string`, `SaveSFTPEditCopy(id) EditCopy`, `DiscardSFTPEdit(id) Problem`, `OpenKeptSFTPEdit(tab, id) Opened`. `SFTPEditCounts`, `SFTPEditsKept` and the event `edits:keep` don't exist yet.

Page:

- `lib/keptEdits.ts`: `rowKeyOf(conn)`, `editName(edit)`, `fileCount(edits)`. Task 3's lines count files, so use `fileCount`'s rule in Go too: one per `Key`, and one per ID where there is no key.
- `App.tsx`: `kept` (all without an editor), `keptOf(tab)` (those of an SFTP tab), `foundEdits` (the banner), `showKept` (the list), `keptAsk` (the question at opening), `uploadKept`.
- **Which question is open** over an SFTP tab is one value, `turn`: `sign-in`, `delete`, `conflict`, `edit` or `open`. The one that is open stays until it is answered. `dialogOpen` is what all of them wait for: Task 3's dialogs belong into that line or into `otherDialog`.
- `answerEdit(tab, editId, question, action)`; `showEditor(from, first, text, copy?)`.
- `EditAsk.primary`: the action that has the keyboard, when it isn't Cancel.

## Differences from the plan

| What | Why |
|---|---|
| `SaveSFTPEditCopy` returns `EditCopy{name, problem}`, not `EditAnswer` | `EditAnswer` has no problem, and its text and edit mean something else |
| `Edit.Broken` isn't there | `Edit.Unreadable` from 31-03 is the same |
| `Tabs.GiveUp`, and `OpenSFTPTab` calls it | without it a refused tab would leave the mark, and a later connect would upload |
| A sign-in that merely fails keeps the mark | **Try Again** in that tab is meant to go on with it; Cancel and closing the tab take it back |
| `TestEdits_KeepWhileUploading` changed | after Keep for Later an upload that needs an answer now waits for it, as this plan says; before, it became `kept` |
| **Upload** asks again whether to write into the file | the consent was "until you close the file", and it is closed |
| `TestEdit_Close` changed | its last step opened a file anew beside its kept edit; now that asks |
| Page tests of seven other files have a new field or prop | the types got them |
| One dialog at a time is one rule for five questions | before, a conflict that came later took the place of an open question |
| `EditQuestionDialog` still says "until you close the file" for a row | words of section 6; the file isn't open then, and each **Upload** asks |

## What Task 3 must know

- **A full disk and closing one editor:** decided by the main session, now in 31-06-PLAN.md (Task 3, behavior) and 31-UI-SPEC.md section 6. The place is `askToClose` in App.tsx, where `!(await keep())` returns today. `closeEditor(tab, kept)` has the same return for the closing SFTP tab. CloseSFTPEdit(id, false) during an upload keeps the edit all the same.
- `CountEdits`: unsent is what isn't `EditOpen`, or has no editor, or has a question. `edit.rec` is guarded by `edit.disk`, so for `Cut` use `page.Cut`. Being written into right now is `busy` and `page.Cut` together, but `page.Cut` can also be left from an earlier attempt whose repair hasn't begun to write.
- `BeginInstall` must stop three ways to begin an upload: `Tab.upload`, `Tab.uploadWanted` and, through that, `UploadEdit`. All hold `Tab.mu` and `edits.mu`. `EndInstall` can call `uploadWanted` for each tab with a link; marks and `wanted` are still there.
- After `closeEdits(tab)` every edit of the tab is `kept`, and rows of other tabs of the same connection show it at once, by `Conn`.
- `Tabs.Forget("id:…")` marks edits as gone. The Delete Connection line can count with `Edit.Conn`.
- M-282 is named in TESTING.md's rows and isn't written yet.
- `KeptEditsDialog` closes itself with its last entry and hides under the quit question.

## Results

All after the last code change (c5aeb18a):

- The ten TestKept tests three times with `-race`: all pass.
- `go test -race -short` of all packages but internal/desktop: all pass but one test, see below. Root package included.
- vitest: 188 files, 3813 tests pass. Page build, tsc, go build, go vet and gofmt are clean. The three gates pass at each commit.
- **Failed, and passed alone:** `TestGetSessionStyledTailLines_UnstrippedQueryNeverHangs/random_blob` in internal/daemon, in both full runs, at its limit of 10 s. Nothing of internal/daemon changed in this plan. It is pure computing, 3 to 5 s alone, and the Mac had a load of 20 to 39 from two backups, vitest and the other packages. Alone it passed three times, and so did the whole package (279 s). Not changed here: outside this plan. Whoever runs the full suite next does well to run internal/daemon by itself.
- `TestEdit_Close` failed in the first full run for what Task 2 changed on purpose, and was changed.

## What can be lost, or stay unseen

- **Not lost:** no order of events was found in which this code deletes the only copy of a text without Don't Save or **Discard Edit**. Get Server's Version puts the text into Downloads first, as before.
- An edit whose note on the disk is too damaged to name its file is in the list as **Unknown file**, and only **Discard…** works. Its text file is still in its folder. Opening the file on the server doesn't ask, since nobody knows that they belong together.
- When the folder of all edits can't be read, nothing is listed and only the log says so (31-03). The next look tries again; the banner comes only if the first look finds something.
- The banner is about what was there at the start. An edit kept during this run whose SFTP tab is closed, and one whose banner was dismissed, is seen again when an SFTP tab of its connection opens, when its file is opened, or at the next start. With a deleted connection only the last two apply. There is no menu item for the list (UI-SPEC section 8 has none).
- **Upload**, then a sign-in that fails: the mark stays while that tab is open. A later connect of any tab of the same connection uploads it, with every check and question. Cancelling the sign-in of one tab takes the mark back also when a second tab of the connection is still signing in: the edit stays, and **Upload** must be pressed again.
- The same server under another name has another identity, so a file opened there doesn't ask, and there can be two edits of it. Both are shown, and the second upload asks.

## Not checked

- A real window, macOS's save panel, VoiceOver, light and dark, 800 x 600: no VM in this plan (31-09, 31-10, M-282).
- A Portty that is really killed: the tests copy the folder of a running one.
- 31-08's edits of Mac apps: rows and list don't tell them apart yet.
