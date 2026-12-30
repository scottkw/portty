# 31-05, Task 1: notes for Tasks 2 and 3

Task 1 only. The summary, ROADMAP.md and REQUIREMENTS.md are left to whoever finishes the plan. In STATE.md only the point about "Save soon" is gone.

`plan_head_before: 64a350c1846ba4a082d276f2ab924d541d4b5429` (also in `.git/gsd-plan-head-before-31-05`; count the plan's commits from there).

Commits: `ff911c6a` (failing tests, with stubs), `ae4b5a26` (the question and its answers), and the one with this file.

## What there is

A save of a file that somebody changed on the server writes nothing and asks: **Cancel**, **Get Server's Version**, **Overwrite**. The same comes when the path leads to another file now, whatever is in that. The question opens while the editor's tab is in front and no other dialog is open; until then the tab says ` · waiting`.

### Go

| Name | Is |
|---|---|
| `EditQuestion{ID, Kind, Why, Server, Mine Stamp, Problem}` | `Edit.Question`, nil without one. `Kind` is `changed`; Task 2 adds its own kinds and fields (cause, folder) |
| `EditAnswer{Edit *Edit, Text, Copy}` | set only after Get Server's Version; else empty |
| `(*Tabs) AnswerEdit(id, question, action) EditAnswer` | `cancel`, `overwrite`, `server`. Anything else, an old number or no open question does nothing |
| `(*edit) turn(state, reason)` | **every change of the state goes through it: it ends the question** |
| `(*edit) ask(asks)` | the only place that puts a question, with a new number |
| `about{real, hash}` | one content of one file. `edit.about` is what the question is about, `edit.agreed` what the next upload may replace; `uploads` takes it once |
| `asks` | the error of `send` that becomes a question. `there.asks()` makes the one for `changed` |
| `(*Tab) find(rec) (there, error)`, `(*there) read(ctx)` | the edit's file as it is now, and its content. Over 20 MB only its hash is kept, not the data |
| `(*Tab) send(e, content, hash, agreed) error` | find, may it be written, read, decide, note, write |
| `(*Tab) make(f, key) (*edit, error)` | the disk half of `begin`: a whole edit that is in no list yet |
| `(*Tab) takeServers`, `serversVersion`, `toDownloads`, `(*edit) asFile`, `flush` | Get Server's Version |
| `(*Tabs) dropQuestions(tab)` | from `Tab.over`: a lost link ends the tab's questions, state failed |
| `besideName(name, more)` | puts `more` before the ending; `keepBoth` uses it too |
| `hashIn`, `readTo` (write.go), `(serverPlace) readOnly` (place.go) | a hash without the content in memory; `mayWrite` where a lost link isn't a "no" |
| `Tabs.Downloads`, `downloadsDir` (app_edits.go) | where the user's version goes. In a test binary it is an error until a test sets it |
| `(*App) AnswerSFTPEdit` | the binding |

Locks as before: `edit.disk`, `Tab.mu`, `edits.mu`. No lock is held while Downloads is touched, since macOS may ask the user about it first.

### Get Server's Version, step by step

1. The server's file is read as it is now, and becomes a **new** edit with its own ID and folder, whole on the disk.
2. The user's newest text goes to Downloads through `writeFile`, then `fsync`.
3. In one step under all locks the new edit takes the old one's place in the list. Then the old folder is removed.

An error, Cancel, a closed tab or newer text before step 3 throws the new edit away and leaves the old one as it was. A crash before step 3 leaves the user's edit on the disk (`TestEditChanged_Crash`); the new one beside it has no changes, so the next start removes it. A crash in step 3 leaves the copy in Downloads.

### The page

- `EditQuestionDialog({ ask, problem, busy, onAnswer })` knows no kind. `changedOnServer(name, question)` gives title, body and buttons, `answerProblem` the line for a problem. **Task 2 writes one such function for each kind and chooses by `question.kind` in App.tsx**, where `changedOnServer` is called. The first button must be Cancel with the action `cancel`.
- App: `askingEdit` is what is shown now, `editAnswers` are answers on their way (or held back, `unsafe`), `answerEdit` carries one out. **Task 3's question at closing must count in `dialogOpen`**, then this one steps aside.
- After Get Server's Version the tab gets a new ID (`__edit__{new edit}`), so React makes a new text area, a new undo history and new refs. Task 3 must not keep a tab's ID across an answer.
- While its question is open the panel is `inert` and the editor not `active`. `focusTerminal` leaves an inert panel alone.
- `RemoteEditor` has `copy`, the name in Downloads, for its banner.

## Differences from the plan

- **The server's version is a new edit**, not a change of the old record. Changing `text`, `edit.json` and the baseline of one edit in place has instants in which a crash leaves the text of one version with the record of the other.
- `server` fetches what is there now, which can be newer than what the question showed, as UI-SPEC says ("what is there now"). If that can't be opened here, a new question comes.
- If the user may not write to the file any more, the server's version opens as read-only, and the edit is gone from the list. Their version is in Downloads all the same.
- `Server` and `Mine` are `Stamp`s, not four fields. A problem is in the question, not in `EditAnswer`. `besideName` gets the brackets too.
- After Cancel the reason is **you chose Cancel**, the words UI-SPEC section 5 has for it. The plan names no reason.
- When this Mac can't keep the newest text, Go isn't asked at all; the dialog says **Couldn't put your version in Downloads: {reason}. Nothing was changed.**
- A file that changes between the two looks of one upload is looked at once more and then asks. If it changes again during that, the save fails with **it changed on the server**: no endless loop.
- Other files than listed: write.go, place.go, open.go, tab.go, app_sftp.go, TabBar.tsx, RemoteEditor.find.test.tsx, 31-UI-SPEC.md (the new banner). No CSS was needed.
- `TestEdit_LinkMoved`, `_ChangedOnServer` and `_KeepsOrStops` said "failed" where the question comes now. A folder in the file's place still fails.

## What Tasks 2 and 3 must know

- **`errGone` still fails** ("gone" question is Task 2's). `find` gives it for the path and for what a link leads to; a folder that is gone looks the same there.
- **`errOwner`, `errFolder`, `errBits`, `errNoSwap` and `cutError` still only fail.** They come from `writeEdit`, after `send` has noted `Baseline` and `Sending`.
- **Consent to a moved file is written down before the write**: `Real`, `Mode` and `Baseline` are the new file's then. If the write fails afterwards, the next save doesn't ask, as long as that file has the content that was agreed to. Consent for `into` must hold a real path of its own, or it would go along to the second file.
- **Overwrite sends the last saved text**, not what was typed since. The panel is inert while the question is open, but typing between Save and the question is a draft. The state is **Edited** then. "Yours" in the question shows the newest text's size and time, so these can differ from what Overwrite sends.
- A question isn't on the disk. After a new start the edit is kept, and the next upload asks again.
- `up` (Task 3) must not start an upload for an edit whose state is failed because of Cancel. `Reason` alone is a poor sign for that: use `wanted`, and clear it in `AnswerEdit`'s cancel.
- `TabCloses` takes 2 s: the tab waits its `closeWait` for an answer that is under way.

## How a version can still be lost

- **Overwrite deletes the server's version.** That is what it says; Portty keeps no copy.
- **The instant between the last look at the content and the swap**, as in 31-03: another program's change with the same size in the same second is overwritten. An answer makes this neither better nor worse.
- **A read-only server version**: only the page has its text, which is also on the server.
- Not lost, but easy to miss: if the page is reloaded between step 3 and its answer, nobody says that the user's version is in Downloads. The copy is there.
- Not lost, but more than one: Cancel, a lost link or newer text after step 2 leaves a finished copy in Downloads. It is never removed; the next try makes ` 2`.

## Limits

- `.env` becomes `.env (your version)`, which Finder hides.
- After a link moved, two editors can belong to one file. Each save compares, so they ask, and don't overwrite each other.
- A file over 20 MB is read whole for its hash, at every question and every answer to it.

## Results

On the code of `ae4b5a26`, Go with 1.26.11. `TestEditChanged_Crash` came after it, with this file; all of sftptab ran again then:

- The plan's eight named tests pass three times with `-race -short`.
- `go test -race -short` over everything but internal/desktop passes: 18 packages. Six ran, among them root (122 s) and sftptab (40 s); twelve were unchanged and came from Go's cache.
- vitest: 186 files, 3741 tests. `tsc`, the page's build, `go build ./...`, `go vet`, gofmt and the three gates are clean.
- One new page test failed until the code was changed: `focusTerminal` took the keyboard out of the dialog when the file was opened again. Nothing failed once and passed later without a change.

## Not checked

- The dialog in the real web view, light and dark, and with VoiceOver: jsdom only.
- The real Downloads folder and macOS's question about it. Go's side of a long wait there is tested with an invented folder.
- Any server but macOS's sftp-server.
- A crash between putting the new edit in the list and removing the old folder was reasoned through, not run: the old edit is then listed again at the next start, and its text is in Downloads too.
