# 30-06, Task 1: new folder, rename, move. Notes for Tasks 2 and 3 and for the summary

Task 1 only. Drags and drops are not started. 30-06-SUMMARY.md, ROADMAP.md, STATE.md and REQUIREMENTS.md are untouched; SFTP-02, 03, 06 and 10 stay open.

## What a drag calls

**To copy to the other pane** (as Upload and Download do):
`StartSFTPTransfers(tab, from, folderId, itemIds, { folder, item })`. `folder` is the ID of the folder the other pane shows, `item` the ID of a folder row in it, or 0 for that folder itself.

**To move within a pane:** `moveTo(items, to)` in `FilePane.tsx`. It calls `MoveSFTPItems(tab, side, folderId, itemIds, to)`, reads the folder again and shows every message. Don't call the binding past it.

| Drop on | `to` |
|---------|------|
| A folder row | `{ folder: folder.id, item: row.id }` |
| Up | `{ folder: folder.id, item: 0, up: true }` |
| (the dialog) | `{ folder: folder.id, item: 0, typed }` |

- `items` are `SFTPItem`s of the folder on show, not IDs: the message needs a name. `to.folder` is an ID of the same side.
- It resolves to a text only for `no_folder` and `into_itself`, which the dialog shows under its field. A drag has no field: pass a text that comes back to `setMessage`.
- A target that is the folder itself is a success that changes nothing. An `item` that is a link or a file is refused as "it's no longer there": the drag must not offer it.
- `StartSFTPTransfers` ignores `up` and `typed`.
- Before a drag starts, a name field must be closed. A press on a row does that by itself, because the field loses the focus.
- With `naming` on item 0, all rows are drawn 28px lower (`shift`). Something that finds a row by its position must add that; `elementFromPoint` needs nothing.

Exactly one of `item`, `up` and `typed` counts; Go looks at `typed` first, then `up`, then `item`.

## Go: internal/sftptab/manage.go

| Method | Does |
|--------|------|
| `Tab.NewFolder(side, folder, name)` | One mkdir that fails when the name exists |
| `Tab.Rename(side, folder, item, name)` | `moveNew` in one folder, in two steps when the item is in its own way |
| `Tab.Move(side, folder, items, to)` | `moveNew` for each item, nothing undone |

All return `Changed{Problem, Select, Failed}`. Codes beside the known ones: `exists`, `bad_name`, `into_itself`, `other_disk`, `moved_part`, `may_be_moved`.

- `place.bring(from, item, name)` is `commitNew` for an item out of another folder; `commitNew` is now `bring` out of the same folder. Task 1 of 30-07 can use it, too.
- `Tab.changing` is the frame for a change: it looks up the folder by its ID, holds up the closing of the tab (at most 2 s, as for a transfer) and opens the folder. Delete and permissions fit into it.
- An item keeps its ID over a rename; a new folder's ID is given out before the folder is read again. `Select` is that ID.
- `Tab.give` notes a name that the user gives while transfers are unfinished. `question()` in transfer.go then answers no question about that path from an earlier "Apply to all". New code that gives an item a name must call it before the rename.
- `Tab.changedIn` lets the other pane read again when it shows the same folder: the server can be this same Mac.

### Two steps

A rename is tried directly first. On this Mac's APFS that also changes capitals or the form of an accent, in one step. Only when the name exists and the disk says that it is the item itself (`spelling`) does the item go to `{name}.{16 hex digits}.portty-rename` and from there to the new name. That name has no dot in front, so it shows in every list, and no cleanup knows it. If the second step fails, the item gets its old name back; if that fails, too, the pane names what it is called.

## Deviations, and why

1. **New folder on the Mac doesn't go through `mkdir`.** `macPlace.mkdir` gives a folder the mark of a download. The user's own new folder must not have it. It uses the same root and also fails when the name exists.
2. **A direct rename comes first**, the two steps only when it is refused. Fewer moments in which the item has a name of its own.
3. **`may_be_moved`, a code and a sentence the plan doesn't have:** "Couldn't rename “{name}”: {reason}. It may now be called “{temp}”." When the link breaks in a step whose answer never came, "It's now called" could be untrue.
4. **Sentences the contract doesn't have:** "1 of {n} items wasn't moved. “{folder}” already has an item with its name.", "{k} of {n} items weren't moved. “{folder}” is on another disk. Use Finder for that.", "{k} of {n} items weren't moved. “{name}”: {reason}." (different causes: the first one is named) and "{k} of {n} items weren't moved: {reason}." The owner should see these.
5. **transfer.go, a real fault this task made reachable:** "Replace" for all could have replaced an item that the user renamed or moved to that name after giving the answer. `batch.given` prevents it; the question comes again.
6. **place.go, a real fault this task made reachable:** a folder on the server that is renamed or moved during an upload took its unfinished copy along, and the row forgot it, because the old path had nothing. The row now names the copy (`errAway`).
7. **A field that waits for its answer is read-only**, not `disabled`: disabled drops the focus. The path field does the same.
8. **The pane keeps the sentence about an item that stopped halfway** over a lost link and after Reconnect, until that item is renamed or the user dismisses it.
9. **New Folder saves "untitled folder" when Return is pressed at once.** "Unchanged cancels" is about Rename.
10. No GUI was run. No protection was taken out of the source to see a test fail; the session's rules forbid that. Whether the race tests would catch a missing check is shown only by the failing run before the code was written.

## How transfers and changes meet

Nothing is locked: a user may rename what a transfer uses. Tested in `TestManage_WhileTransfersRun`, both ways unless noted.

| The user | What happens |
|----------|--------------|
| Renames the target folder of a running download | The copy ends in the renamed folder: the Mac side holds the folder, not its path. The row still shows the old name |
| Renames the target folder on the server during an upload | The row fails with "it's no longer there" and names the unfinished copy, which lies in the renamed folder |
| Moves a source folder that is being copied | The row fails, or says that some items failed. The source is whole |
| Renames the item that a question is about, then answers Replace | The renamed item stays, the new file gets the name |
| Gives an item a name that a later file of the batch has, after "Replace" for all | Asked again for that file |

Not covered by a test: two folders that swap their names while one of them is copied. The copy can then hold files of both. The same happens when another program does it.

## What can still go wrong

**Something could be lost**
- A server that isn't OpenSSH and whose plain rename replaces a file: a file that turns up between Portty's look and the rename is replaced. SFTP version 3 has no better request.
- OpenSSH, when a **folder or a link** is renamed or moved: it looks and then renames. A broken link, or for a folder an empty folder, that turns up in that instant is replaced. For a file OpenSSH uses a hard link, which refuses.
- A Mac disk without RENAME_EXCL: something that another program puts in the place of Portty's claim, in the instant before the rename, is replaced. For a folder macOS refuses unless the newcomer is an empty folder.

**An item could have a name the user didn't choose**
- Two steps, and the second fails and the way back, too: the pane names it.
- Portty or the Mac ends between the two steps: the item is whole as `{name}.{hex}.portty-rename`, and nothing says so but the list.
- Only on disks that take both names for one and refuse the direct rename, and on servers with such a disk.

**Something could be reported wrongly, or not at all**
- The link breaks while a rename, a move or a new folder waits for its answer: the pane says only that the link is lost. After Reconnect the list shows what is there. A change that was carried out is not announced.
- An unanswered second step can have worked: the pane says "may now be called", also when the item has its new name.
- Move on a server with a disk that ignores capitals: a folder into itself, typed in other capitals, gives the server's own words, not "A folder can't be moved into itself". Nothing moves.
- Another tab that shows the same folder isn't read again.
- On a crash the claim on a disk without RENAME_EXCL stays: an empty file or folder with the new name.
- An item renamed to a name with a dot in front leaves the list while hidden files are hidden. Nothing says so.

## Results

| Check | Result |
|-------|--------|
| The six `TestManage_` tests of the plan, `-race`, 3 times | pass |
| All `TestManage_`, `TestTransfers_`, `TestWrite_`, `TestFolder_` with `-race`, 4 processes at once, 12 times each | 48 of 48 pass, no race |
| `internal/sftptab` with `-race -short`, alone | 25.6 and 26.0 s before, 26.3 and 27.0 s after |
| gofmt, go vet, golangci-lint on the changed Go code | clean |
| tsc and vite build; vitest | clean; 174 files, 3,407 tests pass |
| **All Go packages but internal/desktop, `-race -short -count=1`, once** | **failed: one test in internal/daemon**; the 17 other packages with tests pass, no race |

The one failure is `TestCLIAttach_Hypotheses/replayed_query_replies`: an older race in that test, which counts a late second copy of its own input as unwanted output. internal/daemon doesn't use internal/sftptab, and nothing in it was changed. It is in deferred-items.md. The run wasn't repeated, and a linter ran beside it for a while.

Failing first: all `TestManage_` tests against empty functions (`80766804`), and 56 page tests (`d817c222`).

## Not proven

- Nothing was seen in the real app: the look of the field in a row, light and dark, focus in WebKit (a click on a button gives it no focus there), VoiceOver, and that switching to another app keeps the field. jsdom shows none of these. They belong to M-274 and 30-09.
- A second disk and a disk without RENAME_EXCL are simulated by the seams, never mounted.
- Servers other than macOS's own sftp-server and pkg/sftp's in memory. Folders with other owners.
- A Mac or an app that ends between the two steps of a change of capitals.
