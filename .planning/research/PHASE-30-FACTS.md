# Phase 30 facts: SFTP browser and transfers

Marks: **READ** (file:line), **MEASURED**, **UNPROVEN**. `AH:` = the AgentHub repo. `WAILS:` = module cache `github.com/wailsapp/wails/v2@v2.10.2`. Sizes are line counts. `fe/` = `frontend/src`.

## Main findings

- Most of Phase 30 does not need Phase 29. SFTP with an agent or key sign-in to an already known host needs no prompt. (READ for the parts, UNPROVEN end to end; see 7.)
- AgentHub's browser is a single-pane, single-select, HTTP client for one session folder. The list, sort, path bar and dialogs port; the screen, transport and upload queue do not.
- AgentHub's list is **not** virtualized. STACK.md:55 says `FileListPane` uses `@tanstack/react-virtual`; only `AH:frontend/src/components/Hub/ChatPanel.tsx:32` does. READ.
- One ssh per tab plus "Cancel kills ssh" (ROADMAP notes, PITFALLS.md:241) would cancel **every** transfer. SFTP-04 needs single cancel. See 6.
- A drag inside the page also reaches Wails' Finder-drop handler. See 3.

## 1. AgentHub's file browser

Licence: MIT, "Copyright (c) 2026 Ken Scott", the same holder and licence as Portty (`AH:LICENSE:1-3`, Portty `LICENSE:1-3`). READ. No third-party header was seen in the files opened (UNPROVEN for those not opened).

### Frontend (`AH:frontend/src/`)

Verdicts: **as is** / **change** / **drop**. All sizes MEASURED (`wc -l`); jobs READ.

| File | Lines | Job | Verdict for SFTP-01..13 |
|---|---|---|---|
| `components/FileBrowser/sortEntries.ts` | 95 | folders first; name, size, mtime | As is (01). Name order is plain lowercase, not Finder's numeric order; `Intl.Collator(numeric)` if wanted |
| `components/FileBrowser/FileListPane.tsx` | 402 | header, column resize, filter, keys, list | Change. Single select (`selectedName`, `aria-multiselectable="false"`), keys by name, Enter opens, Backspace goes up, renders every row. Needs multi-select by ID, Mac keys, context menu, windowing (01, 02, 11) |
| `components/FileBrowser/FileRow.tsx` | 250 | row, hover action buttons | Change: drop hover actions, add permissions column, drag. Size 0 shows "—" (lazy size), fix |
| `components/FileBrowser/BreadcrumbBar.tsx` | 204 | crumbs, refresh, new file/folder/upload | Change: relative to a session folder; needs absolute paths, typed path, Go to Folder (01). Drop "new file" and "Upload" |
| `components/FileBrowser/StatusLine.tsx` | 89 | count and filter box | As is, restyled |
| `components/FileBrowser/InlineNameInput.tsx` | 134 | inline new/rename | As is (06); blur cancels |
| `.../modals/DeleteConfirmModal.tsx` | 149 | delete confirm | Change: many items, server name, full path (07) |
| `.../modals/CollisionConfirmModal.tsx` | 126 | Replace/Cancel | Change: Replace, Skip, Keep Both, Apply to all (05) |
| `.../modals/MoveToPickerModal.tsx` | 267 | folder tree | Change: absolute paths; no-overwrite (06). Drag onto a folder may cover the first cut |
| `.../modals/ConflictModal.tsx`, `UnsavedChangesModal.tsx` | 165, 130 | editor | Phase 31 |
| `components/FileBrowser/UploadQueuePanel.tsx` | 203 | upload rows | Rewrite as a transfer list: no cancel, retry, speed or total (04) |
| `components/FileBrowser/UploadDropOverlay.tsx` | 85 | HTML5 `File` drop | Drop: no real paths |
| `components/FileBrowser/DownloadButton.tsx` | 85 | save one file | Drop |
| `components/FileBrowser/EmptyDirectoryState.tsx`, `NetworkErrorState.tsx` | 30, 49 | empty, retry | Change the text; show the server's message (12) |
| `components/FileBrowser/PermissionDeniedTakeover.tsx`, `EnableWebSharingTakeover.tsx` | 34, 46 | share permissions | Drop |
| `PreviewPane`, `ImagePreview`, `TextPreview`, `MarkdownPreview`, `UnsupportedFile` `.tsx` | 246, 43, 29, 33, 61 | preview | Drop; Portty has its own (Phase 31) |
| `EditorHeader.tsx`, `SaveIndicator.tsx`, `components/Editor.tsx` | 104, 75, 270 | editor | Phase 31 |
| `components/FileBrowserTab.tsx` | 1486 | the whole screen, one folder | Drop; write one `FilePane`, mounted twice. Its divider drag (`:250-283`) is reusable |
| `lib/filesApi.ts` | 391 | HTTP client, `FileEntry`, 50 MiB cap | Drop transport. `mode` is `number` here (`:17`) but a Go string (`AH:internal/files/types.go:30`) |
| `lib/filesTypes.ts` | 40 | sort, crumb, preview types | Keep sort and crumb types |
| `lib/useFilesWrite.ts` | 244 | save states, upload | Phase 31 |
| `lib/useFilesCapability.ts` | 142 | share permission | Drop |
| `lib/sanitizeFilename.ts` | 33 | Save-dialog name | Already in Portty (`fe/lib/sanitizeFilename.ts`). **Not** a path-safety check |
| `lib/humanSize.ts` | 32 | sizes | Copy; Portty has none (grep) |
| `style.css` | 165 lines mention `file-browser` (MEASURED) | look | Rewrite on Portty tokens |

Tests (MEASURED): `__tests__` BreadcrumbBar 206, FileListPane 293, FileRowActions 230, PreviewPane 260, Upload 348, sortEntries 144; five `FileBrowserTab.*`/`EnableWebSharing` files 350; `components/__tests__/App.{fileBrowserMode,remoteFileBrowser}` 101, 130; `lib/__tests__` filesApi 259, sanitizeFilename 49, useFilesCapability 154, useFilesWrite 354; `AH:frontend/e2e/files-{browser,write}.spec.ts` 639, 634. Port sortEntries and parts of FileListPane only.

### Go (`AH:`), all an HTTP surface over a session's sandboxed folder

| File | Lines (tests) | Job |
|---|---|---|
| `internal/files/handler.go` / `write.go` | 309 / 303 (1021 / 1321) | list, stat, read / write, upload, delete, rename, mkdir |
| `internal/files/sandbox.go` | 614 (591) | `os.Root` sandbox, atomic write, denylist |
| `internal/files/mime.go`, `types.go` | 95 (64), 67 | MIME, wire types |
| `internal/files/concurrent_read_{unix,windows}_test.go` | 12, 42 | tests |
| `internal/daemon/remote_files.go`, `relay_remote_files.go`, `client_remote_files.go` | 369, 81, 222 (673, 584, 123) | proxy to another computer's files |
| `internal/webserver/files_routes_test.go`, `internal/relay/server_files_test.go`, `app_remote_files_test.go` | 429, 176, 59 | tests |

Verdict: **drop all**. Ideas worth taking: the 10,000 cap (`handler.go:100`), `os.Root` + `O_EXCL` temp + rename (`sandbox.go:294-405`). READ.

### The four defects not to carry over (all confirmed, READ)

1. New File on an existing name empties it: `FileBrowserTab.tsx:652` writes `''` with no `If-Match`; `write.go:76` treats that as overwrite. (Phase 30 needs no New File.)
2. A second save reports a false conflict: the ETag is not refreshed, `FileBrowserTab.tsx:951-962`.
3. Rename and move replace an existing file: `sandbox.go:425-449` is a plain `root.Rename`; the "Replace?" path never fires.
4. Delete count shows 0 when listing fails: `FileBrowserTab.tsx:555-575`.

### Dependencies, and what is left in Portty

- AH deps used: `@heroicons/react` (in Portty, `frontend/package.json`); `react-markdown`, `remark-gfm` (preview, drop); CodeMirror (Phase 31); Go stdlib only in `internal/files` as far as read. READ.
- Removed from Portty by STRP-02 (commits `465101b2`, `21c4db43`, `c1a5fe3b`): no browser component, no `file-browser` CSS, no files route. READ.
- Leftovers: `sanitizeFilename.ts`; `OpenDirectoryDialog` (`app.go:1610`); guards `internal/daemon/files_removed_test.go`, `internal/webserver/files_removed_test.go`. **Keep the guards**: SFTP must add no route.

## 2. What a non-terminal tab needs in Portty

Existing kinds: `preview` (made by `App.tsx:701-712`) and `desktop` (`App.tsx:1170-1176`, `lib/tabs.ts` `desktopTabId`). READ.

Places to touch:

| Where | What |
|---|---|
| `fe/components/TabBar.tsx:25` | add `'sftp'` (and `connectionId`/alias fields by `:29-47`) |
| `TabBar.tsx:236-286` | tab icon and accessible name (pattern: `isPreview`, `playing`) |
| `TabBar.tsx:120-122, 195, 347-365` | nothing: `isLocal` already withholds Rename, End Session and Share; "Close Tab" stays. A "server" chip could follow `:362` |
| `fe/App.tsx:1653` | **must add `'sftp'`** to the skip list, or it renders a `TerminalPanel` |
| `App.tsx` after `:1710` | a panel block like Desktop's `:1688-1710`: stays mounted when hidden, so listings and transfers survive |
| `App.tsx:680-700` | `removeTabState`: close the Go SFTP session; ask first if transfers run |
| `App.tsx:536-540` | ⌘W goes straight to `removeTabState`; the question must sit on the shared close path, not the button |
| `lib/tabs.ts` `tabLabel` | nothing: typed tabs keep their own name |
| `App.tsx:459-464, 1290-1308` | launch/Retry rebuild tabs from daemon sessions, so SFTP tabs are not restored (same as Desktop) |
| `fe/components/ConnectionsGroup.tsx:51-62` | add "Open SFTP" to `menuItems`; the `!saved` branch (config hosts) returns only Connect today |
| `App.tsx:1066-1071, 1359-1360` | open handler next to `openConnection`; pass it through `Sidebar` |
| `App.tsx` `mode === 'web'` gates (e.g. `:925`) | no SFTP UI in web mode (13) |
| `main.go:181-222` `appMenu` | menu items only if wanted; events are wired `App.tsx:532-545` |
| new `app_sftp.go` | bindings on `App` (`main.go:137`); regenerate `fe/wailsjs` |

All line references READ.

**Keyboard.** `App.tsx` has no global `keydown` handler (grep, READ), so pane keys go on the focused pane. Menu-owned: ⌘T, ⌘W, ⌘, , ⌘H, ⌘Q, ⌃⌘S and the Edit menu (`main.go:191-215`, READ). Whether ⌘A/⌘C reach the page or only the Edit menu's selectAll/copy in WKWebView: UNPROVEN; test early (02).

**Quit.** `beforeClose` (`app.go:992`) emits `app:quit-requested`; `App.tsx:545-575` opens `QuitConfirmModal` (props `QuitConfirmModal.tsx:5-14`). Add a transfer count there. "Keep running in menu bar" (`QuitGUIOnly`, `app.go:1009`) only hides the window, so transfers continue; `QuitAll` (`:1031`) ends them. The red close button goes through the same `beforeClose`. READ. Logout (`onSystemPowerOff`) asks nothing, so partial files must be safe without a goodbye.

**Update.** One button downloads and installs (`app_update.go:170`), then `startInstaller` (`app_install.go:88`) calls `onTerminate` (`:143`), which skips the quit question. Also reached from the tray and the Check for Updates alert, and by the mover (`app_mover.go:167`). Put the guard in Go, before the install starts; a late error from `startInstaller` would read as a failed install (UNPROVEN what it shows). READ.

**Confirm dialogs to reuse:** `RegenerateKeyModal.tsx` (generic confirm, 28-UI-SPEC), `useDialogFocus`, `ContextMenu.tsx` + `isMenuKey`, `.dialog*`/`.button*`/`.banner*` classes. Look: existing tokens, 28px rows, 11/12/13px, heroicons 24/outline, no new package (`28-UI-SPEC.md`). READ.

## 3. Finder drop and pane-to-pane drag (Wails v2.10.2)

- Option `DragAndDrop{EnableFileDrop, DisableWebViewDrop, CSSDropProperty, CSSDropValue}` (`WAILS:pkg/options/options.go:198-213`). Portty sets none (`main.go` options, READ).
- Native `performDragOperation` reads `NSURL`s from the pasteboard, sends their real paths as `DD:x:y:paths`, then lets WebKit handle the drop unless `DisableWebViewDrop` (`WAILS:internal/frontend/desktop/darwin/WailsWebView.m:22-70`). READ.
- Go splits paths on `\n` and emits `wails:file-drop` (`internal/frontend/dispatcher/draganddrop.go`). A name containing a newline arrives broken. READ.
- JS `OnFileDrop(cb, useDropTarget)` adds window `dragover`/`dragleave`/`drop` listeners that `preventDefault`; with `useDropTarget` the callback fires only if `elementFromPoint(x,y)` has `--wails-drop-target: drop` (inherited), and drop targets with that inline style get `.wails-drop-target-active` (`internal/frontend/runtime/desktop/draganddrop.js`). Go also has `runtime.OnFileDrop` (`pkg/runtime/draganddrop.go`), but it adds no page listeners, so register from JS. READ.
- Consequences:
  - `elementFromPoint` gives the pane or folder row under the drop. Coordinates under Portty's hidden-inset title bar: UNPROVEN.
  - With the option on, a drag **inside** the page also goes through `performDragOperation`; with no URL on the pasteboard it emits `paths == [""]`. The callback must keep absolute paths only, and rows must not be `<a>`/`<img>` (those carry URLs). READ; runtime UNPROVEN.
  - The page listener forces `dropEffect = 'copy'`, which fights an HTML5 drag that allows only `move`.
  - **Recommendation:** pane-to-pane and onto-folder drags use pointer events, not HTML5 drag-and-drop. It avoids all three.
  - The listener is window-wide: a Finder file dropped on a terminal is then swallowed. Portty has no drop handling today (grep `onDrop|dataTransfer|OnFileDrop` in `fe/`, only generated typings). What a Finder drop does today: UNPROVEN.
  - Dragging from a pane out to Finder is not offered by this API (deferred, SUMMARY.md:90).
- Downloads of dropped paths: Go gets paths, so no bytes cross the bridge (SFTP-11).

## 4. 10,000 rows

- Portty has no virtualizer and no `content-visibility` (grep, READ). AgentHub's only one is `@tanstack/react-virtual` in ChatPanel; its file list renders every row. READ.
- MEASURED: offscreen `WKWebView` (macOS 27.3, this Mac), 10,000 grid rows with icon + 3 spans, plain `innerHTML`, forced layout, no paint, 2 runs:

| | build | select one | width change | scroll |
|---|---|---|---|---|
| plain | 900-1050 ms | 3-14 ms | 170-205 ms | 1-2 ms |
| `content-visibility: auto` | 575-585 ms | 15-24 ms | 145-210 ms | 9-13 ms |

- UNPROVEN: React on top (element creation and reconciliation of 10,000 rows, likely more than the above), paint, the MacBook Air targets.
- **Recommendation:** hand-written windowing, no package: fixed row height (28px), `scrollTop / 28`, render about 60 rows between two spacers, about 30 lines. Selection lives in state by entry ID, so ⌘A and type-ahead work on rows not in the DOM. Set `aria-setsize`/`aria-posinset`. `content-visibility` alone leaves a half-second build per pane and per re-sort.
- Also needed: cancel a listing on navigation (`ReadDirContext`), stale-reply guard, and send 10,000 entries as one reply (size over the bridge UNPROVEN). AgentHub truncated at 10,000 with a banner; SFTP-11 says usable, so say what happens above it.

## 5. Local delete to Trash

- Exists: `trashItem(path)` (`trash_darwin.go:23`, `trash_darwin.m`), `NSFileManager trashItemAtURL`, Foundation only, no Finder automation prompt; errors never carry the path. READ.
- It **refuses in a test binary** (`trash_darwin.go:24`): give the SFTP code a function seam.
- Call per item; report failures per item. On a volume with no Trash, show the error, never fall back to `os.Remove`. UNPROVEN: that behaviour, and whether Finder offers "Put Back" for these.
- Other cgo pattern to follow: one `.go` declaring the C function plus its own `.m` (`trash_*`, `terminate_*`, `appearance_*`, `about_*`, `window_occlusion_*`). Quarantine for downloads: `updater.Quarantine` (`internal/updater/install.go:155`). READ.
- Local rename/move must not overwrite: `os.Rename` does. `unix.RenamexNp(from, to, unix.RENAME_EXCL)` is already available (`x/sys@v0.46.0/unix/syscall_darwin.go:407`). READ; case-only rename (`a`→`A`) with it: UNPROVEN.
- The GUI listing Desktop, Documents, Downloads or external volumes may raise macOS permission prompts; `build/darwin/Info.plist` has only the Local Network usage text (READ). Prompt behaviour UNPROVEN.

## 6. github.com/pkg/sftp

- Not in either `go.mod`/`go.sum`. The module cache holds only `v1.13.9.info`, no source (READ). Facts below are **from public documentation** (pkg.go.dev and the v1.13.13 tag on GitHub, via a web-fetch agent), not from the cache: treat as READ-web.
- v1.13.13 (2026-11-24), **BSD-2-Clause** (notice must ship with the app). v1.13.12 and earlier carry GO-2026-7077 (server side).
- Needs go 1.25, `github.com/kr/fs v0.1.0`, `x/crypto v0.54.0`, `x/sys v0.47.0`. Portty has v0.52.0 and v0.46.0 (`go.mod`), so adding it bumps both and needs a download at plan time.

| Need | Call | Note |
|---|---|---|
| pipes | `NewClientPipe(rd, wr)` | made for `exec`'d ssh |
| atomic replace | `PosixRename` | sends the extension without checking; check `HasExtension("posix-rename@openssh.com")` first |
| plain rename | `Rename` | overwrite behaviour is the server's; OpenSSH refusing an existing target is UNPROVEN, so stat first and still treat as racy |
| sync | `File.Sync` | needs `fsync@openssh.com`, else "unsupported" |
| links | `Lstat`, `ReadLink`, `RealPath`, `Symlink(target, link)` | argument order: target first |
| delete | `RemoveAll` | removes links as links; no context, no report of partial failure: write the walk |
| listing | `ReadDirContext` | the **only** call that takes a context; link attributes, not followed |
| new file | `OpenFile(..., O_CREATE\|O_EXCL)` | enforced by the server |
| mode | `Chmod` | no umask |
| copy | `File.ReadFrom` / `WriteTo` | concurrent writes are off by default and can leave holes after an error |

**Cancel.** No transfer call takes a context, and `File.Close` waits for the running transfer (same mutex). Cancel one by wrapping the local reader/writer so it returns `ctx.Err()`, then delete the temp file (inference, UNPROVEN). That never fires on a dead link: keepalives (`ServerAliveInterval`) or killing ssh handle that, and end all of the tab's transfers. Kill ssh only for "cancel all", stall and tab close.

## 7. Slices

### What Phase 28 already gives (READ)

- `sshconn.command(Target)` (`internal/sshconn/run.go:105-128`): `-F` wrapper, `-l`, `-p`, `-i`, `-- host`. SFTP needs `-s`, the extra `-o`s and the trailing `sftp`.
- The wrapper forces `StrictHostKeyChecking ask`, `ControlMaster no` (`wrapper.go:21-28`); **no keepalives**, so SFTP adds them.
- The changed-host-key protection for configs that discard known_hosts runs inside `connect` (`run.go:188-224`, `knownHostsOverrides`). SFTP must call the same code: factor it out, do not copy `command` alone (SSHT-05).
- `sshEnv` sets `SSH_ASKPASS_REQUIRE=never` (`env.go:63`). Catalog: `catalog()` (`app_ssh.go:33`). Atomic local write: `replaceFile` (`catalog.go:360`).
- Test server `internal/testutil/sshd.go` has no `subsystem` request: add it (serve with pkg/sftp's server; an in-memory handler can return hostile names).

### Order (each works end to end)

| # | Slice | Covers | Needs 29? |
|---|---|---|---|
| 1 | SFTP tab with **local** pane (both sides can be local for now): path bar, sort, hidden, windowed list, multi-select, keys, context menu, new folder, rename, move, Trash | 01, 02, 06/07 local, 11 | no |
| 2 | Remote pane: "Open SFTP", agent/key sign-in, `BatchMode=yes`, listing, inline errors, reconnect to the same folder, changed host key, web/peer/route guards | CONN-02, 12, 13, SSHT-05 | no |
| 3 | One-file transfers by button: the single safe-write routine, conflict question, progress, cancel, retry, hostile names, quit/close/update guards | 04, 05, 09, 10, 11 | no |
| 4 | Folders: recursive walk, Apply to all, symlinks skipped and reported | 03, 05 | no |
| 5 | Drag between panes, drop from Finder | 03 | no |
| 6 | Remote manage: new folder, rename, move, delete with count, chmod | 06, 07, 08 | no |
| 7 | Password, passphrase, one-time code, first-connect fingerprint in a dialog; remove `BatchMode` | completes CONN-02 | **yes** |

- Slice 3 before 4-6: nothing else writes until the safe write exists.
- UNPROVEN: with `BatchMode=yes` a password host and an unknown host fail cleanly (the latter can be accepted first in an SSH tab), and a passphrase key works only via agent or `UseKeychain`. Without `BatchMode`, a GUI-launched ssh has no way to answer; do not ship it without.
- The safe write: temp `name.portty-part` opened exclusive → copy → size check → mode (no setuid/setgid) → rename. Upload over a link: resolve with `RealPath` first. Download: inside `os.Root` of the chosen folder, names with `/`, `..`, NUL or empty rejected, quarantine set. The UI refers to remote entries by ID (names are bytes; JSON damages non-UTF-8). PITFALLS.md:188-226.

## Decisions (2026-12-28)

Owner, on a question card:
- **Start folder (Q5):** the last folders used for that server, on both sides.

Defaults taken from the recommendations, not asked; show them to the owner with the phase's design:
- Q1: warn, then replace, on servers without a one-step swap.
- Q2: double-click opens folders and only selects files until Phase 31.
- Q3: every download gets the macOS quarantine mark.
- Q4: SFTP for the same server jumps to its open tab; "New Tab" is in the menu.
- Q6: the slices that need no saved password may be built before Phase 29 is finished.

Open: adding `github.com/pkg/sftp` is a download and needs the owner's OK first.

## Questions only the owner can answer

1. **Replacing a file on a server that cannot swap it in one step.** (a) Warn that the file is briefly missing, then replace if you agree; (b) refuse Replace there, offer Keep Both; (c) replace without asking. **Recommend (a).** You notice: one extra question, on unusual servers only.
2. **Double-click on a file, before Phase 31 adds preview and editing.** (a) Copy it to the other pane; (b) do nothing; (c) open local files in their Mac app, nothing for remote. **Recommend (b)**, so the meaning does not change a phase later. You notice: folders open, files only select.
3. **Downloaded files and the macOS "downloaded from the internet" warning.** (a) Mark every download, as a browser does; (b) mark only apps and scripts; (c) mark none. **Recommend (a).** You notice: macOS asks the first time you open a downloaded app or script.
4. **Opening SFTP again for the same server.** (a) Jump to the open tab, with "New Tab" in the menu; (b) always a new tab. **Recommend (a)**, like Connect does today. You notice: one tab per server unless you ask.
5. **Where a new tab starts.** (a) Home on both sides; (b) the last folders used for that server. **Recommend (b).** You notice: you land where you left off.
6. **Ship order while saved passwords (Phase 29) is unfinished.** (a) Build slices 1-6 now, key sign-in only at first; (b) wait for Phase 29. **Recommend (a).** You notice: a browser to try sooner that cannot yet reach password-only servers.

## Risks that could sink the plan

1. **A silent overwrite or half file.** Local `os.Rename`, server `Rename`, symlinks and case-insensitive disks (`A`/`a`) all overwrite quietly.
2. **Host-key protection lost** if SFTP builds its own ssh line instead of sharing Phase 28's override step.
3. **Cancel and hangs.** No context on transfers; a half-open link stalls. Prove in slice 3 with a test server that stops reading.
4. **Update install kills transfers** unless the guard is in Go (`app_install.go:143`).
5. **WKWebView behaviour** (drop coordinates, in-page drag, ⌘A, 10,000 rows in React) is all unproven. Spike in slice 1.
6. **Dependency bump** of `x/crypto`/`x/sys`, shared with `tailscale.com`: run the full suite (SUMMARY.md:61).
7. **macOS folder prompts** on an unattended Mac could block a listing until someone clicks.
8. **Screen control.** SFTP-13 keeps SFTP off every network route, but someone you let control your Mac's screen can use the window like you can, as they can a terminal.
