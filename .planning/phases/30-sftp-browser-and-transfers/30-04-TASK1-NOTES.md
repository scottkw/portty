# 30-04, Task 1: notes for Tasks 2 and 3

Task 1 only. The plan's summary, ROADMAP.md and STATE.md are left to whoever finishes the plan.

**The two mutation checks of the acceptance criteria were not run; accepted by reading** (see "Mutation checks").

Commits: `a9577e3d` (tests, seen failing against an empty `writeFile`), `721df8c7` (the routine).

## What there is

### write.go

`writeFile(ctx, src source, dst place, name string, was *seen, gap string, progress func(n int64)) error`

- `src`: an open file. `*os.File` for an upload, `remote.open(path)` for a download. The caller closes it.
- `was` nil: the name must be free. Else it is the value `dst.lstat(name)` gave when the question was asked, unchanged.
- `gap`: the part's name that the warning showed (`Conflict.Gap`), made with `partName`; `""` without a warning.
- `progress`: total bytes so far, from the library's goroutine, one call at a time; it must return quickly. For an upload it counts bytes read here, up to 2 MB ahead of the server.

Steps: `newPart`, `fill` (copy and "unchanged" check, knows nothing of part files, for Phase 31), flush when something is replaced, Close, `arrived` (size by name), `beforeCommit` (tests), a last look at `ctx`, `finish` (looks again, commits). `finish` takes no context: Cancel no longer counts there.

### place.go

`openMacPlace(dir)` (close it) and `serverPlace{remote, dir}` with a full, clean path. Methods used by Task 2 besides writeFile's own:

| Method | Use |
|---|---|
| `lstat(name) (seen, error)` | is there something, and what the question shows; `gone(err)` means free |
| `seen.replaceable()` | false: Replace isn't offered |
| `spelling(name)` | the existing spelling, for the page only; reads the whole folder, so only for a question |
| `swaps()` | false on the server: the question needs `Gap` |
| `remove(part)` | the clean-up after Reconnect, on a new `serverPlace` for the same folder |

`seen` is the plan's `found`; that name is taken by a function in tab.go. For a link: `link` is its text, `leads` says it leads to a file, `file` (server) is the resolved path, and size and time are that file's. With a chain of links `link` and `file` name different files; the one that changes is `file`.

`remote.first` holds the first file made on this connection as the server made it; its `FileStat.UID` is the signed-in user's number for the owner line. nil before that, and again after a Reconnect.

### names.go

`partName(name)`, `keepBoth(dst, name)` (one lstat per try).

## Errors, and what the caller must do

Look for `leftError` first, with `errors.As`:

| Error | Do |
|---|---|
| `leftError`, `whole` | Fail the row with `reason(left.error)`, Part, Whole, Unsure. **Never** put the part on a clean-up list, never ask a question, never start the same row again |
| `leftError`, not `whole` | Remember `part` with its folder for the clean-up after Reconnect, then treat `left.error` as below |
| `errExists` | Ask; also after Keep Both, with a new name |
| `errChanged` | Look again: free now means `was` nil, else ask with the new facts. Also given for a `was` that can't be replaced |
| `errNoSwap` | Ask again with `Gap`. Comes before a byte is copied |
| `context.Canceled` | Cancelled |
| `errLost` | Failed, the connection was lost |
| any other | Failed: `reason(err)`. `errMoved`, `errFull`, `errShort` have their words |

- For Replace pass the name as the new item has it, not `spelling`: the lookup finds the same file, and the disk keeps the existing spelling.
- With a link on the server the part lies in the folder of `seen.file`, not in the pane's. The clean-up must use `dst.follow(name, was)`.
- A name this Mac can't hold gives `EILSEQ` from `create`; `reason` has no words for it yet (UI-SPEC section 11, Task 2).
- Open a source on the Mac so that a pipe can't hold the open back (`O_NONBLOCK`); `fill` refuses what isn't a regular file.
- `leftError` with a part can come although nothing was made: the link broke while the part was being created. "May be left" is true.

## Deviations from the plan

- `gap` is the part's name, not a bool. The warning shows that name before the copy starts, so the routine has to use it.
- `place` also has `spelling`, `follow`, `swaps`, `close`, and `create` takes `exact` (a replaced file's mode as it is, or less the umask).
- `leftError` has `unsure`, as the tests ask for.
- In cut (c) `unsure` is false when the look before the rename failed: the rename was never sent.
- `said` calls a closed pipe a lost connection. Before, the last request could end as "the server said “… closed pipe”".
- tab.go: `reason` says "the disk is full" for ENOSPC and EDQUOT. The file isn't in Task 1's list; action 5 needs it.
- TESTING.md already has the new test file, its counts and rows. M-271 and M-272 are Task 3's.
- A server that sends no permissions counts as 0600.
- last.go still writes and renames the tab's own file of last folders (30-01). Apart from that, only write.go and place.go create, rename or remove.
- The big-file test uses 64 MB instead of 128: enough to fail a routine that holds the file, in half the time.

## Results

- The 19 named tests pass with `-race -short`. The four race and cut tests pass 20 times in a row (8.3 s). internal/updater passes.
- `go vet ./...` and `go build ./...` are clean. staticcheck could not run: the installed one is built with an older Go.
- internal/sftptab with `-race`: 18.2 and 18.7 s before, 19.8, 19.5 and 19.6 s after.

## Mutation checks

**Not done.** The permission check of the session refused the command that would have taken protections out of the source, run the tests and put them back; nothing of it ran, and it was not tried in another way. So it isn't shown that `TestWrite_RaceNew` fails without RENAME_EXCL and `TestWrite_RaceReplace` without the last look. From reading alone: for a new name `finish` goes straight to `commitNew`, so on the Mac only RENAME_EXCL stands between the newcomer and the part.

**Review by the main session (2026-12-29): accepted by reading, not by trial.** Without RENAME_EXCL the rename replaces the newcomer and `writeFile` returns nil; without the last look it returns nil too. `TestWrite_RaceNew` demands errExists and `TestWrite_RaceReplace` demands errChanged, and both compare the newcomer with what it was, so both would fail. The denied command was not repeated.

If the owner allows it, one at a time, and put back: in place.go `unix.RENAME_EXCL` to `0`; in write.go's `finish` drop the case with `now != *was`.

## How a file can still be lost or left behind

Lost:
- What another program writes to the old file in the instant between the last look and the swap (accepted in the plan). A server gives times in whole seconds, so a change of the same length within the same second isn't seen either.
- On a server that isn't OpenSSH, or whose disk has no hard links: a file that turns up between the look and the plain rename.
- In the gap on a server without the swap: pkg/sftp's `Remove` also asks to remove a folder when removing the file is refused. An empty folder that took the name after the last look would go.
- On a Mac disk without RENAME_EXCL: what another program writes into the empty claim before the part replaces it.
- A power cut soon after a new file got its name: new files aren't flushed (as planned), nor is a replaced one on a server without fsync.

Left behind:
- The whole new file after a failure in the gap, on purpose.
- The part on the server when the link breaks, until the clean-up after Reconnect; for good if the tab closes first.
- A part whose removal is refused, or, on the server, whose folder was moved meanwhile. In the second case it is taken for gone and no error names it.
- After a crash of Portty: the part, and on a disk without RENAME_EXCL possibly the empty claim.

A server that refuses to set permissions fails every upload. That is on purpose: else a private file could be readable there without a word. A full quota on a server shows the server's own words, because it reports free space without quotas.

## Not proven

A real network, a real sshd, exFAT, a really full disk, a file larger than memory, another SFTP server than macOS's own and pkg/sftp's: M-271 and M-272. RENAME_EXCL being refused was only simulated.
