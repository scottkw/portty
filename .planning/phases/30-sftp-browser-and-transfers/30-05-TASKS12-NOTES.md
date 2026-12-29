# Phase 30, plan 05: notes on Tasks 1 and 2 (whole folders; Apply to all, Retry, Details)

For the executor of Task 3 and for 30-05-SUMMARY.md, which is not written yet. Task 3 (close, quit and update ask first) is not started. SFTP-03, 04, 05, 09 and 10 stay open.

## Commits

`plan_head_before: 56e73343` (the last commit before this plan)

| Commit | What |
|---|---|
| 44067b2f | Task 1, failing tests, with the new row fields declared |
| 2b14f88a | Task 1 |
| b6c5005a | Task 2, failing Go tests, with stubs for `Details` and the `all` argument |
| d7ae8e1c | Task 2, failing page tests |
| 586ef2b1 | Task 2 |
| 9d457169 | Fix after reading it all again: a file that goes on changing, and Cancel in the last step |

The diff of these is about 164,000 bytes, 41,000 tokens at 4 bytes each (without this file and Task 3).

## What the code gives

- `folder.go`: `piece` (one item of a transfer, with its `mark`), `walk` (reads a folder whole), `tree` (copies what is open in it), `fill` (one folder), `Tab.Details`. The row's numbers are counted from the marks (`count`), and Details reads the same marks.
- Every transfer has a list `all []piece`: a file has one, a folder all that is in it. `Tab.one` copies one piece, `Tab.file` calls `writeFile`, which is the only way a file is written. write.go is unchanged.
- `place` got `sub(names...)`, `same`, `items`, `open`, `mkdir(name, mode)`, `setMode`, `rmdir`. Never through a link. `sub` takes several names, and `mkdir` takes the mode and returns what the umask leaves of it; the plan had one name and no mode.
- `Row`: `Folder, Reading, Files, FilesDone, Failed, Links, Skipped`, as planned, and `PartOf`, the file in the folder that `Part` is a copy of (the sentence for an unanswered last step needs its name). State `partly`. In `Totals` it counts as failed.
- `Conflict.All`: the checkbox may show. `AnswerConflict(id, action, all)`; `merge` is a new action.
- `batch`: what was started together, with the answers for all (kinds `file`, `folder`, `cant`; an empty kind is always asked alone) and `made`, the names it created, wrote or merged into. Retry starts a new batch: no answers, but what the old ones made.
- `SFTPTransferDetails(tab, row)`; `TransferDetailsDialog`, which App.tsx owns. While it is open a question waits, as under every other dialog (`dialogOpen`). Task 3's dialogs belong in the same line.

For Task 3: `Tabs.Unfinished` counts rows, and a folder is one row. Start and Retry both take `Tabs.mu` first, so a refusal under that lock stops both. `stopTransfers` and `settle` work for folders as they are; Cancel is looked at before every file and every folder, and within the reading of one.

## Deviations

1. **Retry after the target folder was removed copies all of it again,** also the files that were finished. The plan says that Retry takes only the failed and the not reached ones. Then the row would have said that all files are done while most were gone.
2. **A folder that couldn't be read gets its permissions read again at Retry** (found by a test): the first reading had seen mode 0, and the copy would have got no permissions at all.
3. **The first question about another gap after "Replace" for all** can't be shown with a real server: the client knows from the start of the connection whether the server swaps in one step. The rule is in the code and tested on its own (`batch.answer`); on such a server the first question already has the warning. The same rule for another owner is tested through the rows.
4. **Rows that are over and still name a copy that is left stay at the next start,** also when they are done or skipped. Before, only failed and cancelled ones stayed.
5. **An answer for all also answers the rows that already ask.** Several rows of a batch ask at once, so the user would otherwise see the same question again.
6. **While a folder is read there is no speed** (the plan's decision; UI-SPEC section 5 still has one).
7. Files that the plan's lists don't name and that had to change: write_test.go (`parts` looks into folders too), App.tsx, FilePane.test.tsx, TESTING.md. tab.go is in the list and needed nothing.
8. **Replace for all doesn't cover a file that changed between the look and the swap** (not in the plan). Found by reading: a target that something else goes on writing, such as a log, was copied again and again without a question and without an end. Such a file is now asked about on its own, without the checkbox. `TestTransfers_ApplyToAllNever` has the case; it failed before the fix.
9. The wording for a pipe, socket or device in ConflictDialog is the one that was ordered with these tasks.

## Results

- Verify commands of both tasks: 12 and 5 tests, three times each with `-race`, all passed. vitest: 173 files, 3349 tests passed. `tsc` and the build passed.
- Stress: the test binary with `-race`, 4 processes at once, 12 times each over `TestTransfers_`, `TestWrite_` and `TestFolder_`: two such rounds passed on the last code. In a round before, one of 48 runs of `TestFolder_CaseSiblings` failed: the test had looked at the target while the first file was still being written. The test was wrong, not the code, and is corrected.
- internal/sftptab with `-race -short`: 19.5 s before, 20.0 s after (between 18.9 and 20.0 s).
- The full Go race run (`-race -short -count=1`, all packages but internal/desktop): passed on 586ef2b1, and once more on 9d457169, the last code.
- The three gates passed before each commit.
- **No mutation checks,** as ordered. That the tests fail without a protection is not shown, except that they failed before the code was there.

## What can be lost, left behind or left out

Lost:
- Nothing new beside what 30-04-TASK1-NOTES.md lists for a single file; each file of a folder has the same limits.
- On the server Portty looks right before each file whether a folder on the way has become a link. In the instant after that somebody with rights in that folder can still lead a file elsewhere, in either direction. On the Mac this can't happen, because the folder is held open.

Left behind:
- Cancel, a failure and a lost link leave the folders that were made, also empty ones. Finished files stay, as planned.
- A source folder without write permission: its copy keeps rwx for its owner until all in it is copied. If something in it failed and nobody presses Retry, it stays so. Nobody else gets more than at the source.
- If macOS refuses the mark, or a server the permissions, the new folder is removed again. If that removal fails too, an empty folder stays and no text names it.
- If the link breaks while a folder is made, the folder may be there. Retry then asks about it as about any other.

Left out or reported in few words:
- **When a whole folder fails (it can't be read, or it changed while it was copied), Details has one line for the folder,** not one for each file in it. The row's "{k} of {n} files" counts the files that are known; those of a folder that couldn't be read are not known.
- What appears at the source after the reading isn't copied and isn't noticed (planned).
- A finished file that the user removes from a target folder that is still there isn't copied again by Retry, and the row still counts it as done.
- **A folder copied into itself** through a server on this Mac is recognised by its path. If the two sides write the path differently (through a link, or in other capitals), or if the folder of that name is already in it and the user chooses Merge, it isn't refused. It still ends, because all is read before anything is made; the folder then has a copy of itself in it.
- A folder's own date isn't kept, and neither are ACLs, extended attributes and owners.

Memory: an endless tree from a server grows in memory until the user presses Cancel (accepted in the plan as T-30-33). Depth ends at a path of 4096 bytes on the server.

## Not proven

A real network and a real sshd, another SFTP server than macOS's own and pkg/sftp's, a folder with a hundred thousand files, macOS asking about an `.app` folder that was downloaded, exFAT: M-271 and M-272. How slow many small files are over a real link wasn't measured; they go one after another, about six round trips each and one or two more for the look at the folders (`shortcut:` in folder.go).
