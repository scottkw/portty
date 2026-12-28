# Feature Research

**Domain:** SSH terminal, two-pane SFTP, synced connection catalog and Keychain credentials, added to a macOS terminal app
**Milestone:** v3.0 SSH & SFTP
**Researched:** 2026-12-28
**Confidence:** MEDIUM overall. Portty and AgentHub code claims are HIGH (read directly). Competitor behavior is LOW to MEDIUM.

Tags: `[CODE]` read in the repo (HIGH). `[WEB]` one web search (LOW) or cross-checked (MEDIUM). `[PRIOR]` training knowledge, not re-verified; treat as a hypothesis. No SSH host, Keychain, `~/.ssh` or iCloud data was touched. Royal TSX and SecureCRT claims are all `[PRIOR]`.

Complexity: LOW = days or less inside existing patterns. MEDIUM = new component. HIGH = new subsystem or real data-loss/security risk.

## How Comparable Clients Behave

| Topic | What Mac users see elsewhere | Source |
|-------|------------------------------|--------|
| Connection list | Termius, Royal TSX, SecureCRT: sidebar/tree of saved hosts with folders. Transmit, Cyberduck: flat favorites/bookmarks. Double-click connects. | [PRIOR] |
| `~/.ssh/config` | Core Shell can use it as the source of advanced options. ForkLift 4.2.5 moved to OpenSSH so `ProxyJump` and `Include` work. | [WEB] LOW ([Core Shell](https://apps.apple.com/us/app/core-shell/id1354319581), [ForkLift](https://binarynights.com/versionhistory)) |
| Credentials and sync | Termius syncs the vault by default, with a separate "Sync keys and identities" switch. Core Shell's Keychain use is optional. | [WEB] LOW ([Termius](https://docs.termius.com/keychain/sync-of-keys-and-passwords)) |
| Host keys | OpenSSH asks on a new key and refuses a changed one. | [WEB] MEDIUM ([Oracle](https://docs.oracle.com/en/operating-systems/oracle-linux/openssh/openssh-WorkingWithknownhosts.html)) |
| Overwrite | Transmit asks by default. Cyberduck offers Overwrite, Resume, Rename, Skip, Compare. | [WEB] LOW ([Transmit](https://library.panic.com/transmit5/transfers/), [Cyberduck](https://docs.cyberduck.io/cyberduck/transfer)) |
| External editor | Cyberduck downloads to a temp folder and uploads on every save. Transmit does the same and checks for server-side edit conflicts (can be turned off). | [WEB] LOW ([Cyberduck](https://docs.cyberduck.io/cyberduck/edit), [Transmit changelog](https://mac.softpedia.com/progChangelog/Transmit-Changelog-3318.html)) |
| 2FA | Clients that open a new connection per operation re-prompt for every transfer. Users hate it. | [WEB] LOW ([FileZilla](https://trac.filezilla-project.org/ticket/12715)) |

## Table Stakes by Category

### Connections

| Feature | Expected behavior | Cx | Notes / depends on |
|---------|-------------------|----|--------------------|
| Saved list in the sidebar | A "Connections" section. Double-click opens SSH. Context menu: Open SFTP, Edit, Duplicate, Delete. | LOW | Existing sidebar. Mac app only; must not appear in browser/iPhone view. |
| Editor sheet | Name (optional, defaults to `user@host`), Host, Port (22), User, Authentication (Default: agent and `~/.ssh` keys / Key file / Password), Keychain save box, Keychain iCloud box. Validate on save. No "test connection" button. | LOW | Reuse dialog styles from `NewSessionModal`. |
| `~/.ssh/config` hosts listed | Read-only "From SSH config" group. Only concrete `Host` aliases (skip `*`, `?`, `!`), following `Include`. Connect by alias so every option applies. Never edit the file, copy entries into the catalog, or sync them. Re-read when the list is shown. | MEDIUM | Alias listing is easy; effective settings must come from OpenSSH itself (`ssh -G`), not a home-made parser. |
| Saved entry honors config | A saved connection whose host matches a config alias still gets `ProxyJump`, `IdentityFile` and so on. Explicit fields override. | LOW with system `ssh`, HIGH with a Go SSH library | Input to the engine decision. |
| Delete with confirm | Says whether it also deletes saved credentials, and if synced, that it disappears from the other Macs too. | LOW | |

### Credentials

| Feature | Expected behavior | Cx | Notes / depends on |
|---------|-------------------|----|--------------------|
| Prompts | Password, key passphrase and keyboard-interactive (2FA) show the server's prompt text verbatim. In SSH tabs, prompt in the terminal as `ssh` does. For SFTP, a sheet. | LOW (terminal), MEDIUM (sheet) | Terminal prompts also work for browser and iPhone viewers with no new UI. |
| Save to Keychain | Off by default, per connection. Set in the editor, or offered in the prompt sheet ("Remember in Keychain"). Save only after authentication succeeds. Never save a one-time code. A rejected saved password re-prompts and offers to replace it; no retry loop (server lockouts). | MEDIUM | Signing/entitlements (main risk in PROJECT.md). Local save must work without them. |
| Allowed-credential choice | One setting: passwords and passphrases only, or private keys too (user decision). Keys mode copies the chosen key file into the Keychain. | MEDIUM | Narrowing the setting must say what happens to already-saved keys (delete, after confirm). |
| Per-credential iCloud sync | Separate box, off by default, disabled until "save" is on. | MEDIUM-HIGH | Needs Keychain-sharing entitlement. Show disabled with a reason if the build cannot do it. |
| Forget | "Remove saved password/key" in the editor. Never reveal or export a stored secret. | LOW | |
| Missing key file | Synced or imported entry pointing to a key not on this Mac: clear error naming the path, not a silent password fallback. | LOW | Store paths with `~`. |
| ssh-agent | Used automatically, including agents set by `IdentityAgent` (1Password, Secretive). A Finder-launched app and the daemon may not have the shell's `SSH_AUTH_SOCK`. | LOW-MEDIUM | Daemon environment. Test from Finder launch, not a terminal. |

### SSH terminal

| Feature | Expected behavior | Cx | Notes / depends on |
|---------|-------------------|----|--------------------|
| Same as a shell tab | Fonts, palette, find, links, OSC 52, resize, rename, close confirm, tray/notifications, share, `portty attach`. Session runs in the daemon and survives quitting the app. | LOW if SSH is a child process in a PTY, HIGH otherwise | Existing daemon/relay. **Upgrade handoff passes PTY file descriptors** ([CODE] UPGR-01..05): an in-process Go SSH connection cannot be handed over, so every update would drop SSH sessions. |
| New host key prompt | Host, key type, SHA256 fingerprint, yes/no. Accepted keys go to `~/.ssh/known_hosts`. Never auto-accept. | LOW (ssh does it) | SFTP needs the same prompt as a sheet. |
| Changed host key | Hard stop with a loud warning, both fingerprints and the offending `known_hosts` line. No one-click "connect anyway". Recovery is a deliberate separate step (show `ssh-keygen -R host`). | LOW | Settled: always warns. `StrictHostKeyChecking no` in the user's config must not weaken this silently. |
| Link drop detected | After sleep or a Wi-Fi change the tab must show "Connection lost" within about a minute, not hang. Needs keepalives. | LOW | `ServerAliveInterval`; do not override a user's own value without reason. |
| Reconnect button | History stays, a separator marks the break, a new shell starts in the same tab (same session ID, name and share). A normal `exit` is a normal session end, not "lost". Failed reconnect keeps the button. | MEDIUM-HIGH | New daemon state: "ended but restartable, same hub". `SessionEndedBanner` is the starting point. Must not be confused with the existing viewer-to-daemon reconnect. |
| Local-only features disabled | **Path Cmd-click, OSC 7 cwd and remote `localhost:PORT` links must be off (or handled as remote) in SSH tabs.** | LOW | [CODE] `pathclick.go` reads a file from the Mac hosting the session for any path the session printed. In an SSH tab the remote server chooses that text, so a click would show a local file (wrong file, and a leak to share viewers). `localhost` links would open the Mac's own port, not the server's. `portty open` does not exist remotely. |

### SFTP browser

| Feature | Expected behavior | Cx | Notes / depends on |
|---------|-------------------|----|--------------------|
| Two panes | Local left, remote right. Each has path bar (editable or "Go to Folder" ⇧⌘G), up/back, refresh, sortable Name/Size/Modified, permissions on remote. Opens as a tab. Starts in the home folder. | MEDIUM | Tabs. Local pane uses Wails bindings directly, never the daemon HTTP API or share server. |
| Multi-select | ⌘-click, ⇧-click, ⌘A. All operations act on the selection. | MEDIUM | AgentHub is single-select. |
| Mac keys | Return renames, ⌘↓ opens, ⌘↑ up, ⌘⌫ deletes, Space previews, type-ahead. Context menu on rows. | LOW-MEDIUM | Existing `ContextMenu.tsx`. |
| Upload / download | Buttons and context menu, drag between panes, drop from Finder. Folders recurse. | MEDIUM-HIGH | Finder drop needs Wails `OnFileDrop` (real paths); HTML5 `File` objects are not enough. Verify both drag kinds coexist in WKWebView. |
| Transfer list | Per item and total: bytes, percent, speed, state. Cancel one or all. Retry failed. One failure does not stop the rest. A few transfers at once; browsing stays responsive. | MEDIUM-HIGH | Streams in Go; progress via Wails events. |
| No false completes | Write to a temporary name, rename on success, remove the partial on cancel/failure. | MEDIUM | See rename notes below. |
| Overwrite conflicts | Replace / Skip / Keep Both (Finder wording), with size and date of both, and "Apply to all". Folder over folder merges. Default button is not Replace. | MEDIUM | |
| Delete, rename, move, new folder | Remote delete is permanent: confirm with item count. Local delete goes to Trash. Move via "Move to…" or drag onto a folder. Rename onto an existing name is refused. | MEDIUM | Portty has `trash_darwin.go` [CODE]. |
| Recursive delete safety | Never follow symlinks: delete the link only. If listing fails mid-count, say so instead of showing 0. | MEDIUM | |
| Permissions | rwx grid for owner/group/other plus octal field, current value prefilled, applies to the selection. No owner/group change. Server refusal shown. | LOW | SFTP `chmod`. |
| Hidden files | Off by default, ⇧⌘. toggles (Finder shortcut). | LOW | |
| Symlinks | Marked; a link to a folder opens; broken link marked. Recursive transfers do not follow folder links (loops) and report what was skipped. | MEDIUM | Needs a stat of the target. |
| Errors | Permission denied shown inline with the server message; you can still go up. Disconnect shows Reconnect and returns to the same folder. | LOW-MEDIUM | |
| Large folders | 10,000 entries stay usable; a spinner, and navigating away cancels. | MEDIUM | AgentHub renders every row. Try CSS `content-visibility: auto` on rows before adding a virtualizer. |
| Hostile names | A server-supplied name containing `/`, or equal to `..`, can never write outside the chosen folder. Handle two remote names differing only in case (local disk is case-insensitive). | MEDIUM | Security requirement, needs tests. |
| Auth reuse | "Open SFTP" from a connection with a saved or agent credential does not prompt. With 2FA, one prompt per SFTP tab, not per file. | MEDIUM | One connection (or multiplexing) per tab. |
| Quit with transfers running | Confirm. | LOW | `QuitConfirmModal`. |

### File editing

| Feature | Expected behavior | Cx | Notes / depends on |
|---------|-------------------|----|--------------------|
| Preview | Space or double-click previews images, SVG, PDF, Markdown, text. Over the cap: offer download. | LOW-MEDIUM | Reuse Portty's `ImagePreview`, `PdfPreview`, `MarkdownPreview` and the 20 MB cap and type checks in `previewfile` [CODE], not AgentHub's. Remote content is untrusted: same sanitizing path. |
| Open in Mac editor | "Open in Editor": private temp copy, opened in the default text editor or one app chosen in Settings. **Never launch a downloaded file with its default handler** (a `.command` or `.app` would run). | MEDIUM | |
| Upload on save | Each save uploads; visible "Uploading / Saved / Failed". Editors save by writing a new file and renaming over, so watch the path (polling mtime+size+hash is enough, no new dependency). | HIGH | Watch lasts while the SFTP tab is open. Closing it or quitting with unsent changes warns. Never delete an unsent temp copy; show where it is. |
| Remote changed underneath | Record size and mtime at download. Re-stat before upload; if different, ask: Overwrite / Download theirs (keeps yours as a copy) / Cancel. | MEDIUM | SFTP mtime is 1 s resolution, so a same-second same-size change is missed. Accept it. |
| Safe upload | Temp file then atomic replace, **keeping permissions**, and writing through a symlink to its target. | HIGH | Plain SFTP rename fails if the target exists; overwrite needs `posix-rename@openssh.com`, with a fallback ([WEB] MEDIUM, [libssh2](https://libssh2.org/libssh2_sftp_posix_rename_ex.html)). Replacing by rename loses mode and replaces symlinks unless handled. If the folder is not writable but the file is, write in place. |
| Built-in editor | UTF-8 text with a size cap (about 5 MB), ⌘S, ⌘F, dirty marker, unsaved guard on file switch, tab close and quit, same remote-changed check. Refuse binary/non-UTF-8 rather than corrupt it. **Keep CRLF line endings.** | MEDIUM | CodeMirror 6 is a new dependency for Portty. [PRIOR] CodeMirror joins lines with `\n` unless `lineSeparator` is set. |

### Sync

| Feature | Expected behavior | Cx | Notes / depends on |
|---------|-------------------|----|--------------------|
| Catalog sync switch | One global switch in Settings, off by default. Credential sync stays per connection. | MEDIUM-HIGH | Storage mechanism and entitlements are covered by the signing research. Catalog must have stable IDs and per-record modified times from phase one. |
| Turning on | Merges the two catalogs; never replaces or empties either. | MEDIUM | |
| Edits | Last writer wins per connection, not per file. No conflict dialog. | MEDIUM | |
| Deletes | Deletion reaches the other Macs and does not come back (tombstones). | MEDIUM | |
| Turning off / signed out | Keeps the local copy, stops syncing, says so. App works fully without iCloud. | LOW-MEDIUM | |
| Synced credential removal | Updating or deleting a synced Keychain item affects all devices ([WEB] MEDIUM, [Apple](https://developer.apple.com/documentation/security/ksecattrsynchronizable)). So unchecking a credential's iCloud box removes it from the other Mac too: confirm and say so. | LOW | |
| Partial arrival | Connection arrives before (or without) its credential: prompt normally, no error. | LOW | |
| Visible state | One line: last sync or the error. Arrival can take minutes; do not promise instant. | LOW | |
| Not synced | `known_hosts`, `~/.ssh/config` entries, key files on disk, transfer history. | LOW | |

## Differentiators

Only those that fall out of what Portty already has.

| Feature | Value | Cx | Recommendation |
|---------|-------|----|----------------|
| SSH tabs shared to the other Mac, browser, iPhone | No compared client does this; it is the reason to be in Portty. | LOW given daemon sessions | In scope (settled). |
| "Open SFTP" from an SSH tab | One click from shell to files. | LOW | v3.0. |
| Survives quit and app update | Long remote jobs outlive the app. | LOW if child-process `ssh` | v3.0, verify with the upgrade test. |
| SFTP opens at the SSH shell's current folder | Nice, but needs remote OSC 7 and trusting server output. | MEDIUM | Defer. |
| Resume partial transfers | Cyberduck/ForkLift have it. | MEDIUM | Defer; Retry from zero in v3.0. Add if large files over poor links hurt. |

## Anti-Features

| Anti-feature | Why requested | Why not | Instead |
|--------------|---------------|---------|---------|
| Auto-reconnect, tmux integration | Termius-like convenience | Settled: ask first | Reconnect button |
| Folders, tags, colors, search operators | Royal TSX, SecureCRT, Termius | A personal list is short | Flat list sorted by name; add a filter box only if it grows |
| Port forwarding UI, jump-host UI, snippets, serial/telnet/RDP | Full SSH suites | Scope | `~/.ssh/config` already covers `ProxyJump` and `LocalForward` |
| Key generation, key manager, `ssh-copy-id` | Termius keychain | A second product | `ssh-keygen`, 1Password, Secretive |
| Importers for Termius/Transmit/etc. | Migration | Formats churn | `~/.ssh/config` |
| Folder sync/mirror, compare | Transmit, ForkLift, Cyberduck | Data-loss surface | Recursive transfer with conflict prompt |
| Drag from remote pane out to Finder | Transmit does it | Needs native file promises; no Wails v2 support found ([WEB] LOW) | Drag to the local pane |
| Recursive chmod, chown | "Apply to enclosed items" | Easy to wreck a server | Terminal `chmod -R` |
| SFTP or catalog in browser/iPhone view | Parity | Settled; turns a share link into file access on third hosts | Mac app only |
| FTP, S3, WebDAV, mount as drive | Cyberduck | Not SSH | None |

## Feature Dependencies

```
SSH engine choice ──> config/agent/known_hosts behavior, prompts, upgrade survival, SFTP transport
    └──> everything below

Local catalog (stable IDs, per-record mtime)
    ├──> SSH tab ──> disable path click / localhost links ──> share
    │       └──> Reconnect (restartable session)
    ├──> SFTP connect + host-key and credential sheets
    │       └──> two panes ──> transfers + conflicts ──> preview ──> safe upload
    │                                                       └──> external editor watch
    │                                                       └──> built-in editor
    ├──> Keychain local ──> Keychain iCloud sync
    └──> catalog iCloud sync

iCloud/Keychain entitlements ──> only the two sync features (must not block local ones)
```

- **Safe upload is shared:** transfers, external editor and built-in editor must use one write-and-replace routine with one conflict check.
- **Sync last:** highest signing risk, nothing else depends on it, but the catalog format must be sync-ready first.

## MVP Definition

All settled features ship in v3.0. Suggested order:

1. **Connections + SSH tab**: catalog, config hosts, engine, host-key handling, disabling local-only features, sharing, Reconnect.
2. **Credentials (local Keychain)**: save/forget, allowed-credential choice.
3. **SFTP browser**: two panes, transfers, conflicts, file management, permissions.
4. **File editing**: preview, safe upload, external editor, built-in editor.
5. **Sync**: catalog, then credentials. Start with a signing spike at the very beginning, since a failed spike changes scope.

Defer: resume, drag-out, follow-shell-folder, groups.

## Feature Prioritization Matrix

| Feature | User value | Cost | Priority |
|---------|------------|------|----------|
| SSH tab with host-key safety and Reconnect | HIGH | MEDIUM | P1 |
| Catalog + config hosts | HIGH | MEDIUM | P1 |
| Local Keychain save | HIGH | MEDIUM | P1 |
| SFTP browse, transfer, manage | HIGH | HIGH | P1 |
| Preview | MEDIUM | LOW | P1 (settled) |
| External editor, built-in editor | HIGH | HIGH | P1 (settled) |
| iCloud sync (catalog, credentials) | MEDIUM | HIGH | P1 (settled), sequenced last |
| Resume | LOW | MEDIUM | P3 |

## AgentHub Code Reuse [CODE]

AgentHub's browser is a **single-pane, single-select** browser with preview, over an HTTP API that sandboxes the session's own working directory. It is a parts source, not a base to drop in.

| Piece | Verdict | Notes |
|-------|---------|-------|
| `sortEntries.ts` | Port as is | Folders first, name/size/modified. |
| `FileListPane.tsx`, `FileRow.tsx` | Port and extend | Keyboard nav, sort headers, resizable columns, filter. Add multi-select, permissions column, hidden toggle, Mac keys, drag source/target. Replace hover icon buttons with a context menu; restyle. |
| `BreadcrumbBar.tsx`, `InlineNameInput.tsx`, `StatusLine.tsx` | Port with changes | Breadcrumbs assume a relative "session" root; need absolute paths. |
| `modals/` (Delete, Collision, Conflict, Unsaved, MoveToPicker) | Port, restyle | Collision needs Keep Both and Apply to all; MoveTo needs the new listing call. |
| `Editor.tsx`, `EditorHeader.tsx`, `SaveIndicator.tsx`, `languageFor.ts` | Port | Drop the hard-coded Tokyo Night theme (Portty is system light/dark). Fix line-ending preservation. Language packs are optional extra dependencies. |
| `useFilesWrite.ts` | Keep the idea | Save states and typed outcomes (saved/conflict/error). HTTP, expiry and peer-version branches go. |
| `filesApi.ts` | Keep the types only | Replace transport with Wails bindings. `FileEntry.mode` is `number` in TS but a string in Go; fix before building chmod. |
| `UploadQueuePanel.tsx`, `UploadDropOverlay.tsx` | Rewrite | Upload only, percent only, no cancel, no folders, hard-coded colors, DOM `File` objects, 50 MB cap. |
| `PreviewPane`, `ImagePreview`, `MarkdownPreview`, `TextPreview` | Skip | Portty already has newer preview components. |
| `FileBrowserTab.tsx` (1,486 lines) | Rewrite | Capability probing, web-share takeovers and one path/selection state. Two panes want one pane component used twice. |
| `internal/files/` (Go) | Mostly skip | `os.Root` sandbox and HTTP handlers do not apply to SFTP or a whole-home local pane. Reuse the temp-then-rename and mtime+size conflict ideas. |

**Do not carry over these AgentHub defects** (found by reading, not run):

1. New File on an existing name silently empties it: `Write` without `If-Match` overwrites (`FileBrowserTab.tsx` `handleInlineCommit`, `write.go`).
2. After a save the ETag is not refreshed, so a second save reports a false conflict (`handleSave`).
3. Rename and Move use `root.Rename`, which replaces an existing file on macOS without a 409, so the "Replace?" prompt never appears (`sandbox.go` `Rename`).
4. The delete count swallows listing errors and shows 0 (`countFilesRecursive`).

Missing for two-pane SFTP: local pane, multi-select, download and folder transfers, cancel and totals, conflict policy, permissions, hidden toggle, symlink handling, edit-in-external-app, large-list performance.

## Open Questions for Requirements

1. Can browser/iPhone viewers with control press Reconnect, or only the Mac app? Smallest choice: Mac app only, others see "Connection lost".
2. Should Settings expose the external editor choice, or always use the default text editor? Recommend default plus one override.
3. With a Go SSH library or system `ssh`? Feature behavior above favors system `ssh` (config, agent, prompts, upgrade survival); confirm in the engine research, including how a saved password is supplied.
4. On the office-to-home share case, the SSH credential lives on the hosting Mac. Confirm that viewers never receive it (expected).

## Sources

- AgentHub source: `frontend/src/components/FileBrowserTab.tsx`, `components/FileBrowser/`, `components/Editor.tsx`, `lib/filesApi.ts`, `lib/useFilesWrite.ts`, `internal/files/`
- Portty source: `internal/relay/pathclick.go`, `internal/previewfile/`, `internal/daemon/zshshim.zsh`, `frontend/src/lib/pathLinks.ts`, `localhostUrl.ts`; `.planning/PROJECT.md`
- Web links inline above. Vendor pages for SecureCRT and Royal TSX were not searched; Termius sync deletion and conflict behavior was not found.

---
*Feature research for: SSH, SFTP, connection catalog, Keychain, iCloud sync*
*Researched: 2026-12-28*
