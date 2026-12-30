# 31-03, Task 1: notes for Tasks 2 and 3

Task 1 only. The summary, ROADMAP.md, STATE.md and REQUIREMENTS.md are left to whoever finishes the plan.

`plan_head_before: 550f853932adbc4b1324f7efa6d31efe12b7264f` (also in `.git/gsd-plan-head-before-31-03`; count the plan's commits from there).

Commits: `f92486c4` (the failing App.editor test), `390ad8f7` (the editor, its store and its upload), and the one with this file.

## What there is

A double-click or **Open** on a text file of the server opens it in an editor tab. Typing shows **Edited**, **Save** puts it back, and the tab and the bar say how that goes. **Edit** in the menu does the same for `.md` and `.markdown`.

### edits.go

| Name | Is |
|---|---|
| `Edit` | for the page, as in the plan. Never set yet: `App`, `ReadOnly`, `Cut`, `Got`; states never given yet: `waiting`, `opening` |
| `EditOpen`, `EditEdited`, `EditUploading`, `EditFailed`, `EditKept` | the states |
| `Tabs.EditsDir`, `Tabs.EmitEdits`, `Tabs.edits` | set in `sftpTabs()` (app_sftp.go) |
| `(*Tabs) Edits() []Edit`, `DraftEdit(id, text) Problem`, `SaveEdit(id, text) Problem`, `CloseEdit(id, keep)` | as in the plan. `SaveEdit` returns once the text is on the disk; the upload runs on its own |
| `record`, `sending` | edit.json; `Path` and `Real` are bytes (base64 in the file) |
| `edit` | one edit. `edit.disk` guards the files, `rec` and `over`; `edits.mu` guards `page`, `tab`, `content`, `hash`, `busy`, `again`, `keep` |
| `(*edit) note(func(*record)) error` | the only way edit.json changes: disk first, then memory |
| `(*Tabs) put(e, text) error` | the only way `text` changes after opening. Sets `Unsafe` on an error |
| `(*Tab) begin(textFile, key) (Opened, error)`, `register` | a new edit: record, then text, then the list |
| `(*Tabs) opened(key) (Opened, bool)` | the edit that is open for a file, with its text |
| `(*Tab) upload(e)`, `uploads(e)`, `send(e, content, hash) error`, `confirm(e, hash) error` | "An upload, step by step": `uploads` is the loop, `send` steps 1 to 5, `confirm` step 6 |
| `(*Tab) hashAt(server, full, size) (string, error)` | step 3; Task 2's `readAll` takes its place |
| `(*Tabs) closeEdits(tab)`, `closeEdit`, `settle(e)` | `settle` is the only one that removes an edit's folder (but for one that `begin` couldn't finish) |

Locks, in this order: `edit.disk`, `Tab.mu`, `edits.mu`. `Tabs.mu` isn't taken with any of them.

Errors: `errOtherServer`, `errNotAsBefore` (**it changed on the server**; also for another real path), `errNoPlace`, `errGrown` (over 20 MB). A cancelled write is told as `errLost`.

### open.go, place

- `(*Tab) Open(folder, item int, how string) Opened`; how is `open` or `edit`, anything else counts as `open`. `Opened.Edit`, `Opened.Text`.
- `(serverPlace) realOf(name, was) (string, error)`: the path without links. Opening and saving use the same one, so they can't differ.
- An open text file is answered from this Mac, with the newest text that Go has. So a page that lost an answer gets a whole editor the next time, not an empty one.

### The page

- `RemoteEditor({ edit, text, onWord, onKeep })`; the text area is uncontrolled. `onKeep` hands App the function that puts the newest text on this Mac and says whether it is there. 31-04 and 31-06 want exactly that one.
- Calls to Go go one after another (`line` in RemoteEditor): Wails carries bindings out side by side, so an older draft could land after a newer save. **31-04's clocks must go through `give`, not past it.**
- App: `edits`, `editWords`, `editKeepsRef`, `showEditor`, `closeEditor`, `closeEditors`. `Tab.type` has `editor`; `Tab.edit = { first, text }`; `Tab.word`. The tab's ID is `__edit__{edit ID}`.
- The panels use `.sftp-panel` and `.sftp-panel--hidden`; new CSS is `.editor…`.

## Differences from the plan

- **`DraftSFTPEdit` and `SaveSFTPEdit` return a `Problem`**, not nothing. Without it a tab could close although its last text wasn't kept. Now it stays open and says why.
- **`Edit` isn't in the menu for `.svg`**, as the coordinator said after 31-02: SVG is text and opens with **Open**.
- **A failed save has its banner now** (**Not uploaded: {reason}. Your edit is kept on this Mac.**), without a button, and so has **Unsafe**. The plan wants a save that stops to say why. 31-04 and 31-05 have the rest of both.
- **Closing an editor always keeps** what the server hasn't got; the question comes with 31-05. Closing an SFTP tab closes its editors first, and stops if one can't be kept.
- An edit is marked with `t.give` during its write, so a running "Replace, apply to all" and an open delete question don't cover what was just saved.
- SftpTab.tsx changed by one line, the type of a prop it passes on. App.sftpFiles.test.tsx, open_test.go and app_sftp_test.go were adapted to `how`; "opens nothing for text yet" is gone.
- More tests than named: `TestEdit_ChangedOnServer`, `_Meanwhile`, `_Close`, `_NoPlace`.
- With `sending` on record, a save of the unchanged text still asks the server: it may have the other text.

## What Task 2 must do differently because of today's write code

`fill` is `fill(ctx, w, src, before fs.FileInfo, progress)`: `before` is `src.Stat()` from the start of `writeFile`. The plan's line lacks it.

- **An edit that replaces a file never reaches `claim`.** `finish` goes `lstat`, `follow`, `swap` (PosixRename) when `was` isn't nil. `claim` is behind `commitNew`, `bring`, only for a name that is free, on a disk without hard links. It matters for **Create It Again** (31-05) alone. There `mode` must come from the record with `exact` true; the part has it before the claim, and the claim's empty file is replaced by the part, so its default mode is only there for a moment.
- **`send` already gives the resolved path**: `dst` is the folder of the real file, `was.kind` is `file` and `was.file` is empty, so `follow` stays where it is. `writeEdit` can take a `serverPlace` and needs no link handling. The path as opened is followed in `send`, before.
- **Where the edit's steps go:** owner and group right after `newPart` (its `create` has already set the nine permission bits, before any content); special bits and the look at them after `arrived`; the hash of the old content after that and before `finish`. `beforeCommit` runs after `arrived`; TestWriteEdit_SameSecond wants its change after the hash was looked at, so it needs a point of its own or the hash before `beforeCommit`. write_test.go may only grow.
- `create` keeps what the server withholds from new files in `remote.made`, per folder. With `exact` it doesn't count, and an edit always has `exact`.
- **`into`:** `serverFile` embeds `*sftp.File`, so it has `ReadFromWithConcurrency` and `fill` would write 64 pieces at once, out of order. The wrapper must hide that method; then `fill` calls `src.WriteTo(c)`, and for an `*os.File` that is front to back.
- **`seen` is compared whole** (`now != *was` in `finish`). A new `group` field counts there for transfers too, which is right, but the invented servers of the tests must send a steady one.
- `serverFile.Sync` does nothing without `fsync@openssh.com`; `writeFile` calls it only when something is replaced.
- Reading: use `serverFile.WriteTo(&counted{…})`, not the library's own, which takes a short answer for the end. `counted.size` is also how far it asks ahead: give it the size from `lstat`, not the 20 MB limit, or a small file costs 64 requests.
- Until Task 2: **a save drops setuid, setgid and sticky, and gives the file to the signed-in user and their group, without a word.** No build may go out between the two tasks.

## What Task 3 must know

- **A part file of an edit that is left behind is forgotten.** `send` drops the `leftError`. `sweep` does `l.row.notes` for each leftover, so one without a row crashes it: give `leftover` a way to have none.
- Uploads run in `Tab.queue.working` with `Tab.ctx`. Closing the tab doesn't cancel them; they get the 2 seconds of `closeWait`, then `Tab.end` cuts them. `closeEdits` runs right after `stopTransfers`; an upload that is still running then settles its edit itself.
- Nothing reads the edits folder yet. Edits that were kept in an earlier run stay on the disk, unseen and untouched. `tmp` files of an interrupted `ReplaceFile` stay as well.
- `edit.content` holds the newest bytes in memory, also of kept edits. For edits read from the disk either load it or read `text` in `uploads`.
- `SaveEdit` on a kept edit keeps the text and returns a problem, for nothing would send it.
- If the disk refuses the record right after the server took the file, the state is failed although the server has it. The next save finds that out in step 3.
- `Edits()` gives kept edits too. The page ignores them until 31-06.

## How an edit can still be lost

- **What was typed since the last save is only in the page** until 31-04's safety copy: quitting, a crash or a reload of the page loses it. Closing a tab doesn't.
- What another program writes on the server between the hash and the swap, if it has the same size and the same second. Task 2 narrows that to the instant after its second look.

## Results

All on the code of `390ad8f7`, Go with 1.26.11:

- The plan's five named tests pass with `-race -short`; all of `TestEdit_*` also five times and three times in a row.
- `go test -race -short -count=1` over everything but internal/desktop: all 18 packages with tests pass (root 123 s, daemon 264 s, sshconn 302 s, sftptab 26 s).
- vitest: 181 files, 3653 tests. `tsc`, the page's build, `go vet`, `go build` and gofmt are clean, and so are the three gates.
- write_test.go is untouched.
- One test failed on the way: `TestOpen_Progress`, because its second name leads to a file that was still open from the first and so wasn't read again. The test closes the edit now. Nothing failed once and passed later without a change.

## Not checked

- The look in the real web view, light and dark, and typing, undo and VoiceOver there. The page was tested in jsdom only. The manual rows come with the later plans.
- A real reconnect to another server through an edited connection: `TestEdit_OtherServer` puts the second link in by hand, as `TestOpen_Picture` does. The identity itself is tested with real ssh in 30's tests.
- Any server but macOS's sftp-server.
- After a save the SFTP pane shows the old size and time until **Refresh**. No plan asks for more.
