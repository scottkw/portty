# Phase 31 facts: remote file preview and editing

Marks: **READ** (file:line or documentation), **MEASURED**, **UNPROVEN**. `fe/` = `frontend/src`. `AH:` = the AgentHub repo. `WAILS:` = module cache `wails/v2@v2.10.2`. Phase 30 code does not exist yet (no `pkg/sftp` in `go.mod`, READ). Line numbers are from a tree another agent is changing.

## Main findings

- Preview needs no new renderer or package: feed `previewStore` from a new binding. (READ)
- A temp-then-rename upload **cannot keep extended attributes, ACLs, hard links or another user's ownership** over SFTP. It also **replaces a read-only file without complaint**. (READ)
- AgentHub's editor **turns CRLF into LF** on save, although its comments say otherwise. (READ)
- `open` by file type would **run** some files: `.command` maps to Terminal. Always name the app. (MEASURED)
- ROADMAP and REQUIREMENTS put the permissions change in **Phase 30** (SFTP-08, Phase 30 success criterion 3), not 31. (READ) Section 5 serves whichever plan takes it.

## 1. Existing previews

**How a file arrives** (READ). `portty open` or a Cmd-clicked path → `previewfile.Open` (`internal/previewfile/previewfile.go`) → relay hub, `MsgPreview` 0x21 frames (`internal/relay/preview.go`) → `fe/lib/previewAssembler.ts` (header, chunks, end; builds a `Blob`) → `handlePreview` (`fe/App.tsx:703`) → `fe/lib/previewStore.ts` → `PreviewPanel.tsx`.

**Limits** (READ): 20,000,000 bytes (`preview.go:27`, `previewAssembler.ts:4`); seven MIME types (`preview.go:51`); 10 tabs and 100 MiB retained (`previewStore.ts:4-6`).

**Type and sanitizing** (READ):
- `previewfile.MIME(name, data)` sniffs images and PDF by content; SVG and Markdown by extension plus content; SVG with entity declarations refused.
- Images and SVG are only `<img src=blob:>`. SVG script and external loads did not run (MEASURED in 11-SPIKE S-05).
- Markdown: `marked` in a worker with a 3 s limit, raw HTML dropped, no `<img>`, output capped at 2 MB / 50,000 elements, DOMPurify allowlist, links only `http`, `https`, `mailto`, `#`, through the risk prompt.
- PDF: unsandboxed `<iframe src=blob:>` in WebKit's PDF view.

**CSP** (READ). The Mac app page has only `frame-src blob:; child-src blob:; worker-src 'self'` (`frontend/index.html`), no `script-src`. Wails sets no navigation policy and takes script messages from **any frame** (`WAILS:internal/frontend/desktop/darwin/WailsContext.m:479-496`). So script in the page, or a foreign page in a frame, reaches every binding. `frame-src` is what stops a PDF link loading a page into the preview (11-SECURITY-REVIEW amendment, CR-01).

**What must change for remote bytes**:
- Go binding: `(sftp tab, entry ID)` → `{name, mime, bytes}`. Read through `io.LimitReader(max+1)`; never trust the listed size. `previewfile.Open` takes a local path, but `MIME` takes bytes, so call `MIME` directly. No temp file, no hub (a hub broadcasts to share viewers). READ.
- Base64 over the bridge is about 27 MB for a 20 MB file; time and memory UNPROVEN.
- JS: call `cleanPreviewName`, make a `Blob` with the type from the viewer's own table, call `previewStore.handle(sftpTabId, start)` then `complete`. The 32-hex `key` is one per server path (hash), so re-preview refreshes the tab. Closing and tab order already work by `ownerTabId` (`App.tsx:677-690`). The SFTP panel must hide behind its preview, as terminals do (`App.tsx:1337-1338, 1545`). READ.
- Copy: "Run portty open again" and the "20 MB" texts in `PreviewPanel.tsx` need an SFTP variant. A slow download needs Cancel; today's receiving view has none. READ.
- Text files are not a `PreviewKind`; FILE-01 names images, PDF, Markdown only. READ.

**What a hostile server can do with a file it serves**:

| Attack | State |
|---|---|
| Lie about size, or never end | stopped by the capped read plus cancel/timeout (design) |
| Lie about type (HTML named `.pdf`) | type comes from content and the fixed table; HTML is refused. READ |
| Bidi or control characters in the name | stripped by `cleanPreviewName`. READ |
| Script in SVG or Markdown | does not run (above) |
| Small image with huge pixel size, or nested-`<use>` SVG | **not** bounded by the byte cap; could exhaust the web view. Wails has no content-process-crash handler (grep), so the window, terminals included, might stay blank. UNPROVEN |
| Hostile PDF | parser bugs in WebKit; links blocked in the frame by `frame-src`. Whether a PDF link or action can navigate the **top** page is UNPROVEN: test in a VM |
| Markdown link to a lookalike site | confirm popover for risky ones, opens in the browser. READ |

No `dangerouslySetInnerHTML` for anything new: file names, server error text and editor content are text nodes.

## 2. Built-in editor

**What exists** (READ). Portty: no CodeMirror, Monaco or code textarea (`frontend/package.json`). AgentHub: CodeMirror 6 (`codemirror` 6.0.2, `@codemirror/*`, language packs) in `AH:frontend/src/components/Editor.tsx` (270 lines), no Monaco; no `node_modules` installed in either checkout for it. Adding it is a download (owner OK).

**Do not carry over** (READ):
- No `lineSeparator` set. CodeMirror splits on `\n`, `\r\n`, `\r` and joins with `\n` (codemirror.net/docs/ref, `EditorState.lineSeparator`, `Text.toString`). A CRLF file is saved as LF, and `doc.toString() !== snapshot` is always true for it.
- Hard-coded dark theme; `onSave`/`onDirty` captured once at mount; false conflict on second save (PHASE-30-FACTS §1); large-file "plain text" at 5 MiB equals the read cap, so it never applies.

**Smallest safe design**: CodeMirror `state`, `view`, `commands`, `search`. No language packs unless colouring is wanted (question 5). A `<textarea>` needs no package but normalizes CRLF to LF (HTML standard) and needs a hand-written find.

| Concern | Rule |
|---|---|
| Encoding | Go checks `utf8.Valid`; refuse otherwise and offer the Mac editor. Strip a BOM in Go, remember it, put it back. (A default JS `TextDecoder` silently drops it, MEASURED) |
| Binary | refuse any NUL byte |
| Line endings | every `\n` preceded by `\r` → `lineSeparator '\r\n'`; else `'\n'`, so stray `\r` stays as a character and mixed files round-trip. Read with `state.sliceDoc()`, never `doc.toString()`. Round-trip test per case (UNPROVEN until then) |
| Final newline | CodeMirror keeps it as an empty last line; add nothing. UNPROVEN until tested |
| Size | 5 MB (research default), enforced by the capped read; speed in WKWebView UNPROVEN |
| Undo | CodeMirror history. The native Edit menu (`main.go` `menu.EditMenu()`) may take ⌘Z first: UNPROVEN in WKWebView, spike it |
| Find | `@codemirror/search` panel, ⌘F. No global keydown in `App.tsx`; ⌘S is not a menu item (⌃⌘S is) (`main.go` `appMenu`). READ |
| Dirty state | compare `doc.eq(savedDoc)`, cheap and exact |

**Unsaved changes** (READ for hooks):
- Tab close and ⌘W share `removeTabState` (`App.tsx:536-540, 670`): put the question on that path.
- Quit: `beforeClose` (`app.go:992`) → `app:quit-requested` → `QuitConfirmModal`. "Keep running in menu bar" only hides the window.
- Logout/shutdown (`app.go:983`) and SIGTERM (`app.go:342`) ask **nothing**.
- Update: `startInstaller` calls `onTerminate` (`app_install.go:143`), skipping the question; `app_mover.go:163, 212` too. Guard in Go before the install starts.
- So a dialog is not enough: write the buffer to the working copy on a short delay (draft). That also covers crashes. The built-in editor then shares the Mac editor's working copy and upload path.

## 3. Open in a Mac editor

**Finding and launching**:
- `/usr/bin/open -t` = "default text editor, as determined via LaunchServices" (`man open`, READ).
- `[NSWorkspace URLForApplicationToOpenContentType:UTTypePlainText]` returns it; compiles with `-framework Cocoa -framework UniformTypeIdentifiers` (MEASURED; on the dev Mac it was a third-party editor, not TextEdit). Deployment target is 14.0 (`build/darwin/Info.plist:23`), so no fallback. Same answer as `open -t`: UNPROVEN.
- By extension (MEASURED, same Mac): `.command` → Terminal, `.conf` and `.env` → a terminal app, `.sh` → Xcode, `.service` → none. So never "open with default"; always app + file (`openURLs:withApplicationAtURL:configuration:completionHandler:`, or `open -a <app path> <file>`; app.go:1696 already uses absolute `/usr/bin/open`).
- Follow the `trash_darwin.go` + `.m` pattern, including "refuse in a test binary" and a function seam. READ.
- Override: pick an app with the Wails file panel (seam `openFileDialogFunc`, `app.go:97`). Selecting a `.app` bundle in it is UNPROVEN.
- **Bindings must take only `(tab, entry ID)`**, never a local path or app path from JS. Store the override in a GUI-owned file in `configDir()` (as the catalog does, `app_ssh.go:33`), not in daemon settings.
- A chosen app that is a terminal could execute a `.command`. Working copy `0600` (no execute bit) and quarantine (`updater.Quarantine`, `internal/updater/install.go:155`) should stop it: UNPROVEN. Refusing apps that do not claim plain text is a further guard (UNPROVEN that terminals do not claim it).

**Working copy**:
- `configDir()/edits/<random id>/<remote base name>` + a manifest (connection ID, remote path, app, baseline hash/size/mtime/mode, state). Folders `0700`, file `0600`. One folder per file, so a server cannot plant editor config files beside another. Not `$TMPDIR` (purged). Refuse `configDir()`'s temp fallback (`app.go:1527-1534`). READ.
- Keep the real name (syntax colouring); apply Phase 30's hostile-name check. Regular files only, no NUL, size-capped.
- Write manifest atomically (`replaceFile`, `internal/sshconn/catalog.go:360`).
- Delete only when its hash equals the last confirmed upload **and** the edit is finished, or on explicit Discard. Never on tab close or age alone.
- Time Machine will back these up, secrets included. READ (default location).
- "Show in Finder" for an unsent copy puts a double-clickable file in front of the user; `0600` + quarantine covers it only if the above holds.

**Noticing a save**:
- Existing file watching: none (no fsnotify/FSEvents; only kqueue for process exit, `internal/pty/exitwatch_darwin.go`). READ.
- Poll the **path** every 1 s: inode, size, mtime; when unchanged for 2 polls, hash; upload if the hash differs from the last uploaded one. A missing or empty-when-it-was-not file waits (truncate-then-write, rename gap). Upload a snapshot read once, not the live file. No package needed.
- MEASURED: vim 9.1 with backups allowed replaces the inode (`backupcopy=no` and `auto`); Foundation atomic writes replace the inode and drop extended attributes; with the file under `/private/tmp`, vim writes in place (default `backupskip`), so a `$TMPDIR` test misleads.
- UNPROVEN: TextEdit (it can auto-save while the user types, so uploads happen without ⌘S), VS Code, hours-long opens. The roadmap's two-saves matrix proves these.
- Editors put swap and temp files in the same folder: watch only the one name.
- There is no reliable "editor closed the file" signal for a generic app. UNPROVEN that any exists worth using: watch until the user ends it.

**Pending uploads** (design):

| Event | Behaviour |
|---|---|
| SFTP tab closes | the tab owns one `ssh`; either keep the watch in the app with its own connection, or stop and keep the copy (question 2) |
| Link drops | state "failed", copy kept, retry after reconnect; before retrying, run the changed-on-server check again |
| Upload cut mid-way | only the `.portty-part` is partial; remove on next connect |
| Quit | list unsent files; copy and manifest stay; offer upload at next start. Hidden-to-menu-bar keeps watching |
| Update, logout, crash | no dialog possible or wanted beyond the Go guard: the manifest is the recovery. At start, hash every copy; differing = "not uploaded" |
| Sign-in needed at restart | password hosts need Phase 29's askpass; never upload silently after a restart |
| Connection deleted | keep the copies, say where they are |

One upload per file at a time; a save during an upload queues one more.

## 4. Conflicts and safety

**Changed on server**: SFTP times have 1 s resolution (READ, protocol v3), so size + mtime can miss a change. Editable files are small: before each upload **re-read the remote file and compare its SHA-256** with the baseline. After a successful upload the baseline becomes what was sent (AgentHub's bug). A change between check and rename is still possible; SFTP has no compare-and-swap. A deleted or renamed remote file is also a conflict.

**What Phase 30's write routine must accept**: bytes or reader; expected baseline (checked immediately before rename); mode to apply; a symlink policy; a "may I write non-atomically?" answer; typed errors. Ask Phase 30's plan for this now.

| Property | Temp + rename | What to do |
|---|---|---|
| Permissions | lost unless set | `Chmod` temp to the `Stat` mode before rename. `toChmodPerm` keeps setuid/setgid/sticky (pkg/sftp v1.13.13 `client.go`, READ). Phase 30's transfer drops setuid/setgid; an edit should keep them or say so |
| Symlink | replaced by a file | `RealPath`/`ReadLink` first, temp beside the **target**; re-resolve at upload |
| Owner, group | become the login user's | compare `Stat` UID/GID of temp and target; if different, ask or write in place. `Chown` to another user is normally refused |
| Hard links | split | SFTP v3 attributes carry no link count: cannot detect reliably. UNPROVEN whether pkg/sftp exposes the listing text that has it |
| Extended attributes, ACLs, SELinux label | lost, undetectable | pkg/sftp can set but not read extended data; OpenSSH documents no xattr extension (openssh PROTOCOL §4, READ). Only in-place writing keeps them |
| Read-only file | rename **succeeds** if the folder is writable (POSIX) | check owner-write bit first and ask "read-only, replace anyway?"; never silently |
| Folder not writable, file is | temp fails | offer in-place |
| No `posix-rename` | not atomic | Phase 30 Q1 default: warn, then replace |

In-place write (`O_TRUNC`) keeps everything but can leave a truncated server file if the link drops; only with consent, and the local copy remains for retry.

**Never lose the edit**: the local copy is the truth until the server confirms (size check or re-read hash). Full disk, quota, permission denied, host key changed, save-as-conflict: all end in "failed" with Retry, Save a copy (local Save panel), Discard (confirmed). "Get server's version" must first keep the user's version as a separate copy.

## 5. Permissions editor

**Calls** (pkg/sftp v1.13.13, READ): `Stat`/`Lstat` for current bits, `Chmod(path, mode)` → SSH_FXP_SETSTAT with permissions only; special bits preserved by `toChmodPerm`.
- **Refusals**: not the owner (and not root), read-only filesystem, restricted server (`sftp-server -R` or a forced subsystem), non-Unix server ignoring bits. Show the server's message per item; re-`Stat` afterwards and show what actually stuck (the server may silently clear setgid; UNPROVEN per server).
- **Folders**: the selection only; no recursive apply (SUMMARY anti-feature). Label `x` as "open folder". Warn before removing the owner's own `r` or `x`.
- **Symlinks**: `Chmod` follows them; `lsetstat@openssh.com` is not used by pkg/sftp's `Chmod`, and Linux link modes mean nothing anyway. Disable for links, or say "changes the target" with its path; with several items, skip links and say how many.
- **Special bits**: show and preserve them even if the grid has only rwx; an octal field takes 4 digits. Never drop them because the grid lacks a box. Confirm when adding setuid/setgid.
- Mixed selection: a tri-state box leaves that bit as each file has it.
- UI: rwx grid + octal (FEATURES.md). No owner/group change.

## 6. Slices

Each ends usable. 29 is needed only for password, passphrase and one-time-code sign-in, including re-connecting to upload a recovered edit. From 30, every slice needs the remote pane, entry IDs, the per-tab client, reconnect and inline errors.

| # | Slice | Also needs from 30 | Requirements |
|---|---|---|---|
| 0 | Permissions (if not already done in 30) | chmod call | SFTP-08 |
| 1 | Preview images, PDF, Markdown: capped read, feed `previewStore`, hostile fixtures | read stream, cancel | FILE-01, FILE-07 |
| 2 | Working copy + manifest + upload with conflict check, symlink, mode, read-only; **built-in editor** on it, with drafts, unsaved and Go-side update guard, recovery list at start | the write routine (above), quit/update guard | FILE-04, 05, 06, 07 |
| 3 | Mac editor: find/launch app, poll, upload states, Settings override; matrix TextEdit, VS Code, vim, two saves each, plus offline save | nothing new | FILE-02, 03, 07 |
| 4 | Security review and VM run (PDF top navigation, image bomb, ⌘Z) | | FILE-07 |

Slice 1 is independent of 2 and 3. 2 before 3: the pipeline is testable without a foreign app, and 3 then only adds a watcher and a launcher. This changes the roadmap note "built in parallel": editor and Mac editor share slice 2's store.

## Questions only the owner can answer

1. **Double-click on a remote file.** (a) Pictures, PDF, Markdown preview; other text opens in the built-in editor; (b) same, but text opens in the Mac editor; (c) only selects; open from the menu. **Recommend (a).** You notice: what a double-click does; Markdown is edited from the menu.
2. **Closing the SFTP tab while a file is still open in your Mac editor.** (a) Portty keeps watching and uploading until you quit, listed somewhere visible; (b) it asks, then stops watching and keeps your copy. **Recommend (b).** You notice: with (a) later saves still reach the server; with (b) they do not until you reopen.
3. **The file changed on the server since you opened it.** (a) Ask: Cancel (default), Get server's version (yours kept as a copy), Overwrite; (b) never overwrite: upload yours beside it under a new name; (c) Overwrite or Cancel only. **Recommend (a).** You notice: one question, and nothing is lost by pressing Return.
4. **A file that cannot be replaced safely without changing who owns it** (or in a folder you cannot write to). (a) Ask, then write into the existing file; a drop mid-save can leave it cut short until you retry; (b) replace it, ownership becomes yours, after a warning; (c) refuse and offer to save elsewhere. **Recommend (a).** You notice: an extra question on shared or system files.
5. **Colours in the built-in editor.** (a) Plain text with find and undo; (b) syntax colouring for common file types. **Recommend (a)** first. You notice: monochrome text; a smaller app.

## Risks that could sink the plan

1. **Injected or foreign script = control of the Mac.** No `script-src`, any-frame bindings, hostile bytes. One `innerHTML` or one top-level navigation is enough. (Phase 30's Finder drop, if WebKit is allowed to take a dropped HTML file, opens the same door: UNPROVEN, check there.)
2. **Lost edit**: a missed save (unknown editor behaviour), cleanup too early, or update/logout skipping the question.
3. **A file runs**: any path that opens a working copy without naming the app.
4. **Silent server damage**: lost ACLs/labels/hard links, replaced read-only file, replaced symlink.
5. **Phase 30's write routine built for transfers only** (no baseline, mode or in-place option), then rewritten.
6. **WKWebView unknowns**: ⌘Z/⌘F routing, 5 MB editing, 27 MB bridge payload, image bombs.
7. **Editors that save without being asked** upload half-finished config files to a live server. UNPROVEN which do; the visible state is the minimum.
