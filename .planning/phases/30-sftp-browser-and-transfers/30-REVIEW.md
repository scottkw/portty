---
phase: 30-sftp-browser-and-transfers
reviewed: 2026-12-29T16:10:00Z
depth: deep
files_reviewed: 28
files_reviewed_list:
  - internal/sftptab/folder.go
  - internal/sftptab/last.go
  - internal/sftptab/local.go
  - internal/sftptab/manage.go
  - internal/sftptab/names.go
  - internal/sftptab/place.go
  - internal/sftptab/remote.go
  - internal/sftptab/tab.go
  - internal/sftptab/transfer.go
  - internal/sftptab/write.go
  - internal/sshconn/start.go
  - internal/sshconn/sftp.go
  - app_sftp.go
  - app_update.go
  - app.go
  - dropped_darwin.go
  - dropped_darwin.m
  - internal/updater/service.go
  - frontend/src/components/SftpTab.tsx
  - frontend/src/components/FilePane.tsx
  - frontend/src/components/TransferList.tsx
  - frontend/src/components/ConflictDialog.tsx
  - frontend/src/components/TransferDetailsDialog.tsx
  - frontend/src/components/MoveDialog.tsx
  - frontend/src/components/SftpSignInDialog.tsx
  - frontend/src/lib/paneDrag.ts
  - frontend/src/lib/fileList.ts
  - frontend/src/App.tsx
findings:
  critical: 4
  warning: 2
  info: 0
  total: 6
  necessity: 0
status: issues_found
---

# Phase 30: Code Review Report

**Commit:** 20b9f15e (plans 30-01 to 30-06). **Depth:** deep. **Status:** issues_found

## Summary

Four blockers and two warnings. Five of the six were reproduced in an unpacked copy; WR-02 is from reading, and an existing test pins the behaviour. `app.go`, `App.tsx` and `internal/updater/service.go` were read only in their SFTP parts. The necessity reference was not read, so no finding is judged by it.

Line numbers are those at 20b9f15e.

## Narrative Findings (AI reviewer)

## Critical Issues

### CR-01: Upload and Download copy into the old folder while the other pane already names the new one

**File:** `frontend/src/components/FilePane.tsx:425,436-441` (path shown: `:388`), `frontend/src/components/SftpTab.tsx:130,148`
**Classification:** BLOCKER (a file lands in the wrong place)
**Trigger:**
1. The server's pane shows `/var/www`. Double-click `shop`; the server takes a moment.
2. The path field says `/var/www/shop` at once, and after 300 ms the list is dimmed with "Loading…".
3. Click Upload in the left pane. The file goes to `/var/www`.

The same happens with Download while the left pane waits, for example for macOS's permission question.
**Why:** `copy()` checks only its own pane (`still`, `down`). `into` is the last folder that did open. The transfer row names no target, so nothing corrects the impression. A drag is safe: `overAt` refuses a pane that is `still`, and its label names the real folder.
**Evidence:** page test in the copy: path field `/var/www/shop`, status "Loading…", Upload not disabled, call `StartSFTPTransfers("sftp-1","mac",100,[3],{folder:200,item:0})`; 200 is `/var/www`.
**Against it:** the button's `title` names the real folder, but only on hover. UI-SPEC section 4 says "the folder shown in the other pane", and section 2 says the path field already shows the new one.
**Fix:** let a pane report no folder while it opens another one, so the button is off:
```tsx
useEffect(() => { onShown(heading === null ? folder : null) }, [folder, heading])
```
`heading` is not set for a typed path, for Up or for a link, so set a flag in `go()` for everything that is not a re-read and use that in place of `heading`. A re-read must not switch the button off.

### CR-02: Retry after the connection was edited copies to, or from, another server

**File:** `internal/sftptab/transfer.go:1057-1087`, `internal/sftptab/tab.go:366-380`
**Classification:** BLOCKER (a file lands in the wrong place, or a wrong file arrives)
**Trigger:**
1. An upload to server A fails because the link breaks.
2. Edit the saved connection so that it leads to server B. Press Reconnect; that uses the new details, as UI-SPEC section 8 wants.
3. Press Retry Failed. The file goes to the same path on B. A download reads that path on B.

A folder that was half copied to A gets only its missing files on B when the folder exists there, and the row then says "Done, N files".
**Why:** a row keeps only paths. `sweep()` compares `server.at` before it touches unfinished copies, but `RetryTransfers` does not. `up()` also carries the old server's folders over, so until B's folder was read the left pane's Upload is on with A's folder.
**Evidence:** `TestReview_RetryElsewhere`: with `server.at` changed, the rows of both directions become `done`.
**Fix:** keep `server.at` on the row at `start()`. In `RetryTransfers`, end a row whose value differs with a reason such as "this tab leads to another server now", without Retry. In `up()`, take `kept` over only when `at` is the same. `at` does not see a changed `HostName` behind an alias of `~/.ssh/config`; comparing ssh's evaluated host would.

### CR-03: "Replace" for all overwrites a file the user named after that answer, from another tab or through another path

**File:** `internal/sftptab/manage.go:280-292`, `internal/sftptab/transfer.go:181-184,740-744`
**Classification:** BLOCKER (a file is overwritten without a question)
**Trigger:**
1. Download several files and answer Replace with "Apply to all". `report` is later in that batch and does not exist on the Mac yet.
2. In a second SFTP tab, or in the same tab after typing a path that goes through a link or uses other capitals, rename `draft` to `report` in that folder.
3. The batch reaches `report`, finds a file, and replaces it. The only copy of the user's file is gone.

**Why:** 30-06 closed this fault for one case only (deviation 5 of its Task 1 notes). `give()` marks only the rows of its own tab, and `isGiven` compares paths as text. All tabs share this Mac's side. The last look in `finish` does not help: the rename came before `question()` looked.
From reading, not run: `made` is per batch too. A file that a second batch put there after the answer is replaced in the same way.
**Evidence:** `TestReview_Given` ("another tab", "another path"): no question, row `done`, `report` holds the server's bytes. The existing test for one tab and one path passes.
**Fix:** keep the given names in `Tabs`, with the side and the server, and with the folder's real path (`EvalSymlinks`; `RealPath` on the server). Mark the unfinished batches of every tab. Let `claim()` do the same for the other batches.

### CR-04: A server ends the whole app with one odd answer

**File:** `internal/sftptab/remote.go:36-39,47-50,76-84`, `internal/sftptab/place.go:109-116,627-642,688-702,783-788`
**Classification:** BLOCKER (crash from a server's answer)
**Trigger:** the server answers STAT, LSTAT, FSTAT or OPEN with the status OK in place of attributes or a handle. Typing a path is enough, or one upload.
**Why:** pkg/sftp v1.13.13 turns the status OK into "no error" (`normaliseError`) and returns `nil, nil`. The wrappers pass that on. `lookAt(nil)`, `info.IsDir()` and `file.Stat()` then dereference nil in goroutines without a recover, which ends the process: every window tab, and every transfer with its unfinished copy left behind.
**Evidence:** `TestReview_OKForAStat` and `TestReview_OKForAnUpload` end the test process with SIGSEGV, at `tab.go:602` and `place.go:111`. `TestWrite_LyingServer` does not have this case.
**Fix:** in `remote.stat`, `lstat`, `open`, `serverFile.Stat`, `create` and `free`, treat a nil result without an error as an error. For `stat` also check the value in `Sys()`: `Client.Stat` wraps the nil. The library has the same fault inside `File.WriteTo` (client.go:1545) and `Client.Remove` (client.go:957), which these checks don't reach, so those two calls need a `recover` that returns an error.
The same rule makes a READDIR that ends with OK in place of EOF look like a complete list. Only a lying server does that, and the library hides it.

## Warnings

### WR-01: A server can fill the app's memory through ssh's error output

**File:** `internal/sshconn/link.go:231-232`, used by `internal/sshconn/sftp.go:90,144,182`
**Classification:** WARNING
**Trigger:** after the sign-in, the server's sftp process writes lines like `Connection closed by x port 22` to its error output without end. ssh passes them on.
**Why:** `tail` keeps 16 KB, but such lines go to `held`, which has no bound and is kept until ssh ends. Unlike the endless listing (T-30-13), this needs no action of the user and shows nothing.
**Evidence:** `TestReview_Held`: 19,000,000 bytes written, 19,000,000 held.
**Fix:** cut `e.held` to its last 16 KB after the append. SSH tabs use the same code and gain from it.

### WR-02: The Move dialog can't be left while a move hangs

**File:** `frontend/src/components/MoveDialog.tsx:24,73`
**Classification:** WARNING
**Trigger:** Move… to a path on a network disk that no longer answers, or on a server whose disk hangs while ssh still answers. `MoveSFTPItems` does not return.
**Why:** while `moving`, Cancel is disabled and Esc does nothing. The dialog covers the whole window, terminal tabs included. On the server's side a lost link closes it; on the Mac's side nothing does. By reading, ⌘W and Quit still work, but nothing says so.
**Against it:** `MoveDialog.test.tsx` pins this on purpose, so that nobody believes a move was undone.
**Fix:** let Esc and Cancel close the dialog while it moves. The move goes on, and `moveTo` already reports its result in the pane. An error it would show under the field then has to become the pane's message.

## Read, nothing found

- **One file's way** (`write.go`, `place.go`): cut copies, cancel, a full disk, a source that changes, links, capitals and accents, the gap without the swap, clean-up. Nothing beyond the notes.
- **Folders:** Merge, Skip, Retry, a removed target folder, permissions given last, closing of handles.
- **Names from a server:** every one passes `usable` before it becomes part of a path. The page uses them only as React text and attributes.
- **Locks:** `Tabs.mu`, then `Tab.mu`, then `pane.mu` everywhere. No path takes them the other way round, the updater's status callback included. Goroutines end with the connection.
- **Update and quit:** no status between `MayInstall` and "installing" can allow transfers again.
- **Questions:** an answer counts only for the ID on show. A late answer changes nothing.
- **Finder drops:** target, landing and the check against the pasteboard agree with the notes.

## Not judged

- WebKit, a real mouse, Finder, VoiceOver, native alerts, a real sshd, real networks, exFAT and network disks.
- Servers that give less than 32 KB per read: by reading, a download of a larger file then always fails with "it changed while it was copied". Nothing is lost. Whether such servers are in use was not checked.
- Whether a panic inside a Wails call, not in a goroutine of its own, also ends the app.
- No whole suite was run. Commit 3eb113b9 (30-07) was not read; new code there that asks the server for attributes can have CR-04 too.

Reproductions: `internal/sftptab/zz_review_test.go`, `internal/sftptab/zz_review2_test.go`, `internal/sshconn/zz_review_test.go` and the test named REVIEW in `frontend/src/components/__tests__/SftpTab.drag.test.tsx`, all in the reviewer's own unpacked copy, not in this repo.

---

_Reviewer: Claude (gsd-code-reviewer)_
