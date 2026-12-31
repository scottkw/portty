---
phase: 31-remote-file-preview-and-editing
reviewed: 2026-12-30
depth: deep
findings:
  critical: 0
  warning: 6
  info: 8
  total: 14
status: issues_found
---

# Phase 31: Code Review (3d765e1e..b17b8348)

Two reviewers, one for each half. In fixes and commits the numbers get a letter: GO-WR-01, PAGE-WR-01 and so on.


# Phase 31: Code Review Report, Go and Objective-C half

**Commit:** b17b8348, range from 3d765e1e. **Depth:** deep. **Status:** issues_found

## Summary

No critical finding, two warnings, four infos. All of it is from reading: nothing was run, built or reproduced. What rests on more than the code is marked **unproven**.

- app.go, main.go, catalog.go, app_update.go and transfer.go were read in the parts that the phase changed, and in their callers. The other files were read whole.
- App.tsx, EditQuestionDialog.tsx and RemoteEditor.tsx were read only as callers, to see whether a sequence can happen.
- F-1 to F-8 and deferred-items.md are not repeated. Lost access lists, attributes and hard links are left out too: 31-03-SUMMARY names them.
- Necessity (code that guards against what can't happen) was not assessed.
- Line numbers are those at b17b8348.

## Warnings

### GO-WR-01: Portty crashes when an editor is closed with "Don't Save" at the end of Get Server's Version

**File:** `internal/sftptab/editquestion.go:196-208`, `internal/sftptab/edits.go:1006-1022` and `:1096-1101`
**Severity:** warning (the whole app ends; the window is short)

**Sequence**
1. A save finds that the file changed on the server. The user picks **Get Server's Version**. `takeServers` runs in a goroutine of `queue.working`.
2. The server's version is here, and `asFile` has read the user's text. `writeFile` and `flush` now put it into Downloads, without a lock.
3. In that moment the editor is closed with **Don't Save**: `CloseEdit(id, false)`, `letGo`, `settle(e, false)`. The edit isn't busy, `keep` is false and `discard` is false, so the check on `e.getting` (edits.go:1078) doesn't stop it. The default branch takes `e` out of `edits.all` and sets `over`. It leaves `e.tab` and `e.page.Question` as they were.
4. `takeServers` goes on. `err` is nil, the hash is the same, and `waits()` is still true: same tab, same question. `slices.Index(tabs.edits.all, e)` gives -1, and `tabs.edits.all[-1] = next` panics.

**Result:** the panic is in a goroutine of Portty's own, so nothing catches it. The app ends, with every SFTP transfer and every upload in it. An in-place write that runs in another tab leaves its file cut short. Terminal sessions live in the daemon and stay.

**Tried to disprove**
- The page can do it: for a waiting edit the close question has **Don't Save** (`closeAsk`), and it takes the place of the question that is being carried out.
- `keep` true with real changes is safe: the `kept` branch sets `e.tab = nil`. With `keep` true and a text that was changed back to the original, `onServer()` is true and the same branch as above is taken.
- Before `asFile` it is safe too: that answers `errGone`. So the time that macOS's own question about Downloads takes doesn't count. What is left is one file write and one full flush, some tens of milliseconds by estimate (**unproven**, not measured), more on a busy disk.
- `DiscardEdit` is stopped by the check on `getting`. A Mac app's edit always gets `e.tab = nil`.

**Fix:** one line in the default branch of `settle` (edits.go:1101), which makes `waits()` false:
```go
e.over, e.tab = true, nil
```
`takeServers` then removes the new edit's folder and answers with nothing. The user's text stays in Downloads, which does no harm.

**Test:** none covers it. `TestEditChanged_ServerFails`, "closed", closes with keep true, and it does so while `Downloads` is asked for, which is before `asFile`. A test needs a hook between `toDownloads` and the last lock, for example `beforeCommit` (called inside `writeFile`), with `CloseEdit(id, false)` in it.

### GO-WR-02: A working copy for a Mac app isn't flushed, so after a power cut an empty copy can count as the user's edit

**File:** `internal/sftptab/appcopy.go:466-471`
**Severity:** warning (a server's file can be replaced by an empty or short one, after one click of the user)

**Sequence**
1. **Open in TextEdit**. `lay` writes edit.json through `ReplaceFile`, which flushes it. Then `layCopy` writes the copy with `file.Write` and `file.Close`, without `Sync`.
2. The Mac loses power or panics soon after. The record is on the disk with the hash of the whole file; the copy is there with no bytes, or not all of them.
3. At the next start `readEdit` reads the copy. Its hash isn't `Quiet`, so `onServer()` is false, and the file is listed as an edit that isn't on the server. Nothing says that the user never typed anything.
4. The user presses **Upload**. `UploadEdit` reads the same short copy. In `send` the server's file still has the `Baseline` hash, so there is no question, and the empty or short text replaces it.

**Result:** the server's file is emptied or cut, and Portty says it is saved. **Open My Edit** shows the empty text, but Upload doesn't.

**Tried to disprove**
- No other check catches it. The rule that an empty copy counts only after five looks (appcopy.go:555) holds for watched copies, not for `UploadEdit`.
- The same step for the built-in editor is safe: `text` goes through `ReplaceFile`.
- **Unproven:** that APFS leaves the file with too few bytes in this case. It gives no promise for data that wasn't flushed. 31-03-SUMMARY says that a power cut wasn't tested.

**Fix:** one call:
```go
_, err = file.Write(f.data)
if err == nil {
	err = file.Sync() // else a power cut leaves an empty copy, which counts as an edit
}
if err = errors.Join(err, file.Close()); err == nil {
```
What the app itself writes later is the app's matter.

**Test:** none. `TestAppCopy_OnDiskFirst` checks the order of record and copy and a full disk, not the flush. A test can't show a power cut; a seam such as `replaceFile` could show that the call is made.

## Info

### GO-IN-01: An edit that is opened in a second tab while the first still uploads it fails when the first tab closes

**File:** `internal/sftptab/kept.go:464-474`, `internal/sftptab/kept.go:515`, `internal/sftptab/edits.go:686-712`

**Sequence:** two SFTP tabs of the same server. An editor of tab 1 is closed during its upload (Keep for Later). In tab 2 the file is opened, then **Open My Edit**. `takeKept` allows a busy edit and sets `e.tab` to tab 2, but the upload still runs on tab 1's connection. Now tab 1 is closed. `CountEdits` skips the edit, since `e.tab` isn't tab 1, so no question mentions it. After one second `stopSaving` ends the upload.

**Result:** the editor says **Not uploaded: the connection was lost**, although tab 2 is connected. `wanted` is set, but tab 2 tries again only after its next reconnect. If it was a write into the file itself, the server's file is cut short without the warning that closing a tab gives otherwise. Nothing is lost: the text is on the Mac, and **Upload Again** works.

**Fix:** let `takeKept` refuse it for that moment, with the message that is there already:
```go
case q != nil && q.ID == e.getting, e.busy && e.tab != t:
	return o, false, errInUse
```
**Test:** none for two tabs.

### GO-IN-02: A file whose size the server doesn't tell opens for editing and can never be saved

**File:** `internal/sftptab/open.go:263-297`, `internal/sftptab/edits.go:806-811`

**Sequence:** as root, open a file of `/proc/sys`. It says 0 bytes and has some. `read` takes what arrives, so the editor opens with the text. On Save, `f.read` allows only the size that the folder says (0), gets `errMoved`, and makes `errNotAsBefore` of it.

**Result:** **Not uploaded: it changed on the server**, at every try, although nobody changed it. The edit is kept and the server's file isn't touched. Files of `/sys` say 4096 bytes and have fewer; those get past this step and fail later. What they say then wasn't followed to the end (**unproven**).

**Fix:** open such a file for reading only, in `read` after the call of `readOnly`:
```go
text.readOnly = text.readOnly || info.Size() != int64(len(data))
```
A log that grows in that moment would open read-only too; opening it again helps.

**Test:** `open_test.go:592` ("says nothing of its size") covers the opening. None covers the save.

### GO-IN-03: Kept edits and Get Server's Version don't ask whether the window is protected

**File:** `app_edits.go:70-80`, compare `app_sftp.go:410`

`navigation_darwin.go:24` and 31-SECURITY-REVIEW say that without the navigation rule no file of a server opens. Only `OpenSFTPFile` checks `navigationGuarded`. `OpenKeptSFTPEdit` and `AnswerSFTPEdit` with `server` give a server's text to the page without it.

**Result:** little today. The text goes into a plain text area, which can't lead the window away, and the rule is missing only after an update of Wails that a test would show. But the sentence isn't true as it stands.

**Fix:** the same check at the start of `OpenKeptSFTPEdit`, and in `AnswerSFTPEdit` for `server`; or limit the sentence to files that are opened from the pane.

**Test:** `app_sftp_test.go:449` and `app_edits_test.go:491` cover `OpenSFTPFile`. The tests of the other two weren't searched for this case.

### GO-IN-04: Upload of a kept Mac app's edit takes the copy as it is in that instant

**File:** `internal/sftptab/kept.go:79-92`, compare `internal/sftptab/appcopy.go:534-562`

A watched copy counts only after two looks saw the same, and an empty one after five, because apps empty a file and then write it. `UploadEdit` reads once. If the app, which can still have the file open, saves in the same milliseconds as the user presses **Upload**, `readCopy` can find an empty file that doesn't change during the reading.

**Result:** the server gets the empty text, without a question. `settle` then finds the newer copy and keeps it as an edit, so the user's text isn't lost, but the server's file is empty until the next Upload. The window is a few milliseconds and needs the click in it. **Unproven** in practice.

**Fix:** if the copy is empty and `e.content` isn't, wait one `lookEvery` without the lock and read again. This would also be a second wall for WR-02.

**Test:** `TestWatch_EmptiedFirst` covers watched copies only.

## The two rules that hold everywhere

**Lock order** (edits.reading, edit.disk, Tabs.mu, Tab.mu, edits.mu): no violation found. Checked at each place that takes two:
- `load` to `settle`: reading, disk, edits.mu. Nobody who holds an `edit.disk` calls `load` or `edit`.
- `SaveEdit` and `look` to `upload`, `OpenKept` to `takeKept`, `openKeptInApp` to `mayWatch`, the end of `takeServers`: disk, Tab.mu, edits.mu.
- `BeginInstall` and `EndInstall`: Tabs.mu, Tab.mu, edits.mu. `uploads` takes Tabs.mu alone. `UploadEdit` lets Tabs.mu go before it takes a Tab.mu.
- Two `edit.disk` are never held at once: `takeServers` holds the old edit's only.
- No lock is held while a server, macOS's Downloads question or the opening of an app is waited for. `Notice` starts a goroutine, so it doesn't wait for the main thread under `edits.mu`.

**`settle` as the only remover:** it isn't, in one place that matters. `takeServers` (editquestion.go:208-213) puts the new edit in the old one's place in `edits.all`, sets `over` and removes the folder itself. It holds all three locks and the text is in Downloads by then, so no data is at risk. But the two removers don't know of each other, and that is WR-01. The others are harmless:
- `begin`, `lay` and `openInApp` remove folders of edits that no editor and no app has yet.
- `setAside` and `unlist` take an edit out of the list and leave the disk alone.
- `unreadable`, `readAgain`, `again` and `mayWatch` put a freshly read record of the same folder in its place.

## Extra question: a cap for a folder listing without end (F-2)

**Yes, it is worth it, and the place is there already.** `internal/sftptab/answers.go` is the connection's reader: it looks at the head of every packet, and already turns answers that the library can't take into a status. For a folder packet that head has the number of names in it.

**How**
1. In `Write`: for `readdir` (type 12) note the handle for that request, by making `owed` a `map[uint32]string`. For `close` (type 4) forget the handle's sum: OpenSSH gives the same handle to the next folder.
2. In `next`: for a names packet (type 104) that answers a `readdir`, add `rest + 256*(1+count)` to the handle's sum. `rest` is the packet's own size and `count` is `word`. The 256 stands for what the library makes of a name. The 1 also ends a server that sends empty packets for ever.
3. Above 512 MB, turn that packet into a status with a code of its own, as is done for `noAnswer`. The rest of the packet is then read as the status's words, which the library allows, and the listing ends with an error.
4. In `said` (remote.go:229) that code becomes "the folder has too many items".

**Why it breaks nothing**
- Transfers: file data is type 103 and isn't counted. `realpath` and `readlink` answer with type 104 too, but only `readdir` requests have a handle noted.
- Honest folders: 512 MB is roughly 1.1 to 1.3 million items, by an estimate of 140 to 200 bytes for each on the wire. Today such a folder already takes half a GB. The pane shows 10,000 in any case.
- It must be an **error and not an early end of the list**. A copy or a delete would take a short list for the whole folder. As an error it fails that folder alone.

**Also gained:** a listing that the user left (`Go` stops waiting, but the library reads on, remote.go:201) ends by itself.

**Size:** answers.go about 20 lines, remote.go about 5, one test with a lying server about 40. No new package, no copy of the library's reading.

**What it doesn't cover:** a tree of endlessly many folders that are each below the cap. That needs a copy or a delete that the user started, takes about 200 bytes for each item, and ends with Cancel.

The library's side was read in pkg/sftp 1.13.13: `ReadDirContext` (client.go:406), `recvPacket` (packet.go:363, at most 256 KB for each packet), `unmarshalStatus` (packet.go:285), `sendPacket` (a `readdir` request is one write). Nothing of the proposal was built or run.

---

_Reviewer: Claude (gsd-code-reviewer). Depth: deep. Read only._


---


# Phase 31: Code Review Report, page half

**Commit:** b17b8348. **Range:** 3d765e1e..b17b8348. **Depth:** deep. **Status:** issues_found

## Summary

No blocker, four warnings, four notes. Everything here is from reading: no test, build or app was run, so no finding was reproduced. Each says what it rests on and what is unproven.

I found no way in which typed text is lost or uploaded to another file by itself. The worst finding is WR-01: keys meant for a dialog can go into a server's file behind it.

Read in full: App.tsx's changed parts and what they call, RemoteEditor, EditQuestionDialog, KeptEditsDialog, FindBar's key handling, textHistory, keptEdits, textFind, previewStore. The other files were read as their diff. For the contract: app_edits.go, app_editorapp.go (first half), and in internal/sftptab edits.go, editquestion.go, kept.go, open.go and part of appcopy.go. The necessity reference was not read, so nothing is judged by it.

Known items (F-1 to F-8, deferred-items.md) are not repeated.

## Narrative Findings (AI reviewer)

## Warnings

### PAGE-WR-01: The editor takes the keyboard from an open dialog, and what is typed goes into the server's file

**File:** `frontend/src/App.tsx:2376-2388` (`asked`), `:980-990` (`showEditor`), `:1090-1097` (`focusTerminal`); `frontend/src/components/RemoteEditor.tsx:204`
**Classification:** WARNING

An editor is inert, and doesn't ask for the keyboard, only while one of its own two questions is open. No other dialog counts. Two ways into it:

**A. A file arrives while a dialog is open**
1. Double-click a text on a slow server.
2. While it loads, press ⌘T (New Session), ⌘, (Settings), ⌘Q, or open New Connection, Move or Permissions.
3. The answer comes. The SFTP tab is still the front tab, so `showEditor` makes the editor active. RemoteEditor's effect and then `focusTerminal` focus its text.
4. The dialog is still on top, but the next keys go into the file. That can be half a password in New Connection, or a Return.

**B. Settings over a question**
1. "changed on the server" is open over an editor.
2. Press ⌘,. `turns` becomes empty, so `asked` turns false and `active` turns true in the same commit that mounts Settings.
3. SettingsSheet stands before the editors in the tree (`:2262` against `:2371`), so its focus effect runs first and the editor's second. The keyboard ends in the text under Settings.

**Result:** the text says **Edited** and has letters that were meant for something else. The safety copy puts them on this Mac's disk within a second. They reach the server only with a later Save, and ⌘Z removes them; that is why this is no blocker.

**Against it:** the quit dialog in case B is safe, since it stands after the editors. `useDialogFocus` holds only Tab inside a dialog; it doesn't take the focus back.

**Unproven:** the order of the two effects in B is React's documented one, not observed here.

**Fix:** any dialog makes the editor inert. The existing effect gives it the keyboard when the dialog goes, and `focusTerminal` already respects `inert`:
```tsx
const asked = dialogOpen || turn !== undefined
```
**Test:** none. `App.editor.test.tsx:352` covers only the quit dialog (B), and `:371` only the editor's own question. Add: open Settings, then let `OpenSFTPFile` resolve, then look at `document.activeElement`.

### PAGE-WR-02: After a click on the editor's bar, a banner or its own tab, ⌘S, ⌘F and typing go nowhere

**File:** `frontend/src/components/RemoteEditor.tsx:308-309`, `frontend/src/App.tsx:1988`
**Classification:** WARNING

1. Type in an editor.
2. Click the path in the bar, the text of a banner, or the tab that is already in front.
3. Press ⌘S.

**Result:** nothing is saved and nothing says so, other than the bar that still says **Edited**. Letters go nowhere too, until the text is clicked.

**Why:** ⌘S and ⌘F are handled by `onKeyDown` on the editor's root, so they need the focus inside it. `onMouseDown` keeps the keyboard only for clicks on buttons. A click on the active tab calls `setActiveId` with the same ID, so no effect runs. UI-SPEC section 2 says that these keys act "in the visible editor".

**Evidence:** FilePane's own comment says it of WebKit: "WebKit gives a clicked button no focus and takes it from the list". That a click on plain text in the bar does the same is WebKit's usual behaviour, not seen here.

**Fix:** two lines.
```tsx
// RemoteEditor: only the fields take the keyboard by a click
onMouseDown={(e) => { if (!(e.target as Element).closest('textarea, input')) e.preventDefault() }}
// App: the active tab gives it back
onSelect={(id) => { if (id === activeId) focusTerminal(id); setActiveId(id) }}
```
The second line also helps terminals and SFTP tabs.
**Test:** none. jsdom moves no focus on a click, so this needs a look in the VM.

### PAGE-WR-03: A file that finished loading just as another one was opened stays open in Go without a tab, and shows its old text later

**File:** `frontend/src/App.tsx:1060`; contract `internal/sftptab/open.go` (`Open`), `internal/sftptab/edits.go` (`opened`)
**Classification:** WARNING

1. Double-click `a.conf`. Go has read it, has passed its check for "cancelled", and is writing the working copy.
2. Double-click `b.conf` now. The page raises its number, so the answer for `a.conf` is dropped with `return null`.
3. Go has registered `a.conf` as open in this SFTP tab. The page never shows it and never calls `CloseSFTPEdit`.
4. Somebody changes `a.conf` on the server. An hour later you double-click it.
5. Go finds "its editor" and answers with the text of step 1. By design the server isn't asked.

**Result:** the file opens with old content and nothing says so. A save is still safe, since it asks about the change. Somebody who only reads gets the wrong text. It stays so until the SFTP tab closes.

**Against it:** the window is short: from Go's last look at the context, over two writes to the disk, until the answer is in the page. I estimate tens of milliseconds, more on a slow disk. The other two places where an answer comes too late do call `CloseSFTPEdit` (`:1012`, `:1068`).

**Fix:** the file was complete before it was replaced, so show it as a tab behind. Don't just close it here: with two quick openings of the same file the second answer carries the same edit, and closing it would leave a dead editor. Sketch:
```tsx
const there = tabsRef.current.some((t) => t.id === ownerTabId)
if (there && o.of[ownerTabId] !== id && r.kind === 'text' && r.edit) { showEditor(ownerTabId, r.edit, r.text, undefined, /* behind */ true); return null }
```
**Test:** `App.sftpFiles.test.tsx:189` ("only the file asked for last") uses pictures only, which leave nothing in Go.

### PAGE-WR-04: Esc in the find field closes Find and also ends full screen

**File:** `frontend/src/components/FindBar/FindBar.tsx:94-99`
**Classification:** WARNING

1. Portty is in full screen, with an editor in front.
2. ⌘F, look for something, Esc.

**Result:** Find closes, and the window leaves full screen. UI-SPEC section 2 says for Esc: "Closes Find. Nothing else".

**Why:** FindBar's handler calls `stopPropagation()` but not `preventDefault()`. RemoteEditor's own handler, which does prevent it, never hears the key. With the focus in the text it is right.

**Evidence:** 30-RESULTS.md: "An Esc that isn't prevented takes the window out of full screen." Not tried in this bar. The terminal's find bar has had the same line since before this phase.

**Fix:** `e.preventDefault()` beside `e.stopPropagation()`.
**Test:** `RemoteEditor.find.test.tsx:137,190-201` press Esc in the field but don't look at `defaultPrevented`.

## Info

### PAGE-IN-01: Undo of an accented letter can jump to where typing was before

**File:** `frontend/src/components/RemoteEditor.tsx:175, 352`

`known.current.select` isn't updated once `composing` is true, and `compositionstart` comes before the first `beforeinput`. So: type in line 1, click into line 9000, type é with ⌥E E, press ⌘Z. The text is right again, but the cursor and the view go to line 1. The step also holds everything between the two places, twice. In a 500,000-byte file about 20 to 50 such steps push older undo steps out of the 20 million characters. The event order is from knowledge of WebKit, not seen here.
**Fix:** `onCompositionStart={() => { known.current.select = selected(); composing.current = true }}`.
**Test:** `RemoteEditor.test.tsx:402` never moves the cursor first.

### PAGE-IN-02: Holding ⌘S sends the whole text again with each repeat

**File:** `frontend/src/components/RemoteEditor.tsx:291`

`e.repeat` isn't looked at, and `uploading` lets each one through. Every repeat is a call with the whole text, one after the other, so with a large file the next safety copy waits behind them. Go uploads the same content only once.
**Fix:** `if (!e.repeat && (words.save === 'on' || …))`.
**Test:** none.

### PAGE-IN-03: ⌘W acts behind the question about closing an SFTP tab

**File:** `frontend/src/App.tsx:863-874`

With an editor in front, press × on its SFTP tab, so that "Close “shop”?" opens, and then ⌘W. `askToClose` looks at `otherDialogRef`, which doesn't include `sftpClose`. An editor without changes closes behind the question. One with changes sets its own question, which appears after **Keep Open** although nobody asks for it any more. Nothing is lost.
**Fix:** `if (editClosingRef.current || editClose || sftpCloseRef.current) return`.
**Test:** none.

### PAGE-IN-04: React does write to the text area, at every key

**File:** `frontend/src/components/RemoteEditor.tsx:350` (and the comment at `:67-69`, "React never writes it")

React 19.2.4 puts the props of a form field back after every `input` event (`restoreStateOfTarget`, `updateTextarea` in react-dom). With `defaultValue={text}` that sets `element.defaultValue` to the whole text that was opened, for every key and for every render of the editor. The value stays right, because the text area is "dirty" after the first key. It costs work that grows with the file; see the next section.
**Fix:** drop the prop, and write the text once:
```tsx
useLayoutEffect(() => { area.current!.value = text }, []) // before the effects that compare it
```
**Test:** none needed beyond the existing ones; they read `value`.

## The extra question: 150 ms a key at the start of 500,000 bytes

**Short answer:** the page's own work is about 8% of it. Most is WebKit laying out the text again. No small change in the page will turn 150 ms into 50. The likely main cause is the busy Mac.

### What is measured (by others, only read here)

The numbers in this list are from `$S/p31/sample2.txt`, the sample of the page process that the VM check took while typing at the start. I added up its lines; I measured nothing. Shares are of the main thread, which was never idle. They overlap.

| Work | Share |
|---|---|
| Layout of the text | 42% |
| Styles (`resolveStyle`) | 18% |
| WebKit's "editor state" after each step (word at the cursor and so on) | 15% |
| All of the page's event handlers, with React and the calls they make into WebKit | 7.6% |
| in that: reading `selectionStart` and `selectionEnd` | 3.1% |
| in that: React setting `defaultValue` (IN-04) | 1.7% |

31-01 measured 22 ms at the same place in a bare page, which had the comparison and a history of its own but no React and no app around it.

### What runs for each key (from the code)

| Work | Where | Grows with the text? |
|---|---|---|
| WebKit puts the letter in and lays out what follows | none of our code | yes, most at the start |
| `beforeinput` of every open editor: compares the target, then reads the selection | RemoteEditor:170-176 | yes, a little |
| React compares the value with the one it saw last | react-dom | reads the text once |
| `compare()` | RemoteEditor:81 | hardly: another length ends it |
| `remember()` and `record()`: two loops over the characters before and after the cursor | RemoteEditor:135, textHistory:34, 38 | yes, all of it, wherever the cursor is |
| React sets `defaultValue` | IN-04 | yes, all of it |
| `setDirty` | RemoteEditor:81 | no, and it draws only when the answer changes |

### What does not run for each key

- **App doesn't draw.** It hears from an editor only when its word changes, for example from nothing to **edited**.
- **The safety copy** comes 0.8 s after the last key, or every 5 s while typing. It sends the whole text to Go, and Go's answer draws App once and the editor about three times. That can explain single slow keys, not the median.
- **Find's marks**, while Find is closed. While it is open they come 100 ms after the last key. At 8 keys a second that is after every key: a search through all of the text, three new pieces of text, and the layout of the second copy. I expect about twice the layout then. **That case is not measured yet** and should be.

### Reasoning, not measured

- Even with all of the page's work gone, 143 ms of CPU would become about 132.
- Layout alone was about 60 ms here, and in 31-01 a whole key took 22 ms. So this Mac was at least about three times slower at that moment. On a calm Mac I expect 30 to 40 ms a key at the start. That is an estimate, and the calm run decides.
- 18% for styles is more than I'd expect for one text area. Setting `defaultValue` is the only change that the page itself makes to its elements at each key, so it may be what causes some of it. The sample doesn't show who asked for it.

### The smallest change

1. IN-04: one line less and one more. Certain gain about 2%; possibly part of the 18%.
2. Then measure on a calm Mac, with the same sample, and once with Find open.
3. Leave the history alone. Its loops are within the 7.6%, and 31-01 found no difference with and without a history.
4. If the calm run is still over 50 ms, what is left is WebKit's layout. Then the lever is the limit of 500,000 bytes, which is the owner's decision.

## Looked at, and found right

- The order of Go's events and answers: both go through the same queue of the window, so an edit's state never arrives after the answer to the call that caused it. `onServer` depends on that.
- Closing by itself after **Save**, also when typing goes on during the upload and before the safety copy.
- **Don't Save** when the state changed while the question was open.
- The counts: with and without an answer of Go, for one SFTP tab, one connection and all.
- Get Server's Version with newer text in the window, and with the tab closed meanwhile.
- An editor that Go closed for the Mac app, with something typed at that moment.
- Text and names of a server reach the page only as text. SVG is excluded by the page too.
- A reload of the page: Go closes all SFTP tabs then, and their edits become kept ones.

## Not checked

- Nothing was run, so timing and WebKit's focus behaviour are from the code and from notes of earlier checks.
- VoiceOver, and how the dialogs and rows look.
- SettingsSheet, SftpTab, TransferList, TabBar and style.css outside of their diff.
- The Go and Objective-C code, except as the contract of the calls.

---

_Reviewer: Claude (gsd-code-reviewer)_
_Depth: deep_
