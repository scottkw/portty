---
phase: 30-sftp-browser-and-transfers
fixed_at: 2026-12-29T17:10:00Z
review_path: .planning/phases/30-sftp-browser-and-transfers/30-REVIEW.md
iteration: 1
findings_in_scope: 7
fixed: 7
skipped: 0
status: all_fixed
---

# Phase 30: Code Review Fix Report

**Source review:** `30-REVIEW.md` (read at 20b9f15e; the fixes are on top of 30-07)
**Iteration:** 1

**Summary:** the six findings of the review and one addition (A1) are fixed, none is skipped. Everything ran in the main checkout, no worktree.

## Fixed Issues

### CR-01: Upload and Download copy into the old folder while the other pane already names the new one

**Commit:** 1c03c0ef
**Applied fix:** a pane reports no folder while it opens another one, by a row, a link, a typed path or Up. The other pane's button and menu item are off until that ends, fails or is cancelled. Reading a folder again changes nothing. The reason for VoiceOver is a text of its own.
**Test:** `FilePane.test.tsx`, "while the other pane opens a folder"

### CR-02: Retry after the connection was edited copies to, or from, another server

**Commit:** de4f2c13
**Applied fix:** one identity, `remote.identity` in `internal/sftptab/remote.go`: `user@host:port` as `ssh -G` evaluates them. The evaluation was there already, so it costs no connection. Every row keeps it (`transfer.server`), and so do the unfinished copies. Retry, Delete Again, the start of a row and the clean-up compare it. The kept folders are taken over only for the same identity; else the pane starts like a new tab.
**Test:** `TestTransfers_AnotherServer`, `TestTab_ReconnectCancelled` (an alias that leads to another port, over a real ssh)
**Limits:** another jump host doesn't show in it, nor a name that leads to another machine now. The same server by another name counts as another one.

### CR-03: "Replace" for all overwrites a file the user named after that answer

**Commit:** 8c2bb087 (fixed: requires human verification, as logic)
**Applied fix:** `Tabs.taken` (`internal/sftptab/taken.go`) notes when a name got something new, from the user or from a transfer, in any tab and by the folder's real path. A batch knows when it began; what is newer is asked about by itself, and a delete leaves it alone. It replaces the lists that each batch had. Its lock is the innermost one, and no request is made under it.
**Test:** `TestManage_NewerThanTheAnswer` (another tab, a link, other capitals, another form of an accent, another batch; both directions), `TestDelete_WhileOthersRun`, `TestTaken`
**Limits:** what a transfer made counts for the same identity only. A link on a server whose text has another form of an accent isn't seen through.

### CR-04: A server ends the whole app with one odd answer

**Commit:** ef03af84
**Applied fix:** one guard on the stream (`internal/sftptab/answers.go`) in place of checks at each call: OK where a handle, attributes, a name or data are due becomes an error before the library sees it. That also covers the calls inside the library, an endless read, and a list that ends early and looked whole. 30-07's `remote.look` and `unlink` are gone.
**Test:** `TestRemote_OKForEverything` (each request type in turn, through everything that a tab can do)

### WR-01: A server can fill the app's memory through ssh's error output

**Commit:** 4e682141
**Applied fix:** what is held back keeps its last 16 KB, with the type that the rest of the text has already.
**Test:** `TestErrOut_HoldsTheLastOnly`

### WR-02: The Move dialog can't be left while a move hangs

**Commit:** ad657ea2
**Applied fix:** Esc and Cancel close Move and Permissions while they run. The change goes on and the pane says how it ended, also when it worked. A late answer can't close another dialog.
**Test:** `MoveDialog.test.tsx`, `PermissionsDialog.test.tsx`, `FilePane.test.tsx`
**Limit:** nothing is said at the moment of closing, so a change that never ends leaves no word.

### A1: A server that gives less for a read than was asked for

**Commit:** dfe9b9e8
**Applied fix:** confirmed: every download of more than 32 KB from such a server failed with "it changed while it was copied". Portty reads the pieces itself now, as many at once as the library did, and asks again for the rest of one. One byte past the end is asked for too, so a file that grew is still noticed.
**Test:** `TestWrite_ShortReads`

## Seen in 30-07's code, not changed (A2)

- A file that the user moves into a folder on the server after its delete was confirmed is deleted with it, if the delete hasn't passed there yet. Only the selected items themselves are protected. To leave such a file would change what "with everything inside" means, so it is a decision.

## Verification

All in the main checkout, with Go 1.26.11.

- `internal/sftptab` with `-race`, 4 processes at once, 12 times each: 48 of 48 passed.
- All Go packages but `internal/desktop`, `-race -short -count=1`: the first run failed in `TestQuit_EndsTabs/told_to_quit` ("not all of them began"). The code from before these fixes fails there too, 2 of 24 runs under load. The test's server stopped every answer after its first MB, so a second download sometimes couldn't begin. Fixed in the test (c1547d2e): 0 of 24. The second full run passed.
- `go vet`, `gofmt`, `tsc`, vitest (178 files, 3,581 tests), the frontend build and the three gates passed.

**Not proven:** nothing was tried in the real app, with VoiceOver, on a network disk that hangs, or against a server other than macOS's own and the invented ones.

---

_Fixer: Claude (gsd-code-fixer)_
_Iteration: 1_
