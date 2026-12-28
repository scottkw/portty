# Project Research Summary

**Project:** Portty
**Milestone:** v3.0 SSH & SFTP
**Domain:** macOS terminal app (Go daemon + Wails/React GUI, Developer ID, not sandboxed) gaining SSH terminal sessions, a two-pane SFTP browser, a saved connection catalog and Keychain credentials, with opt-in iCloud sync
**Researched:** 2026-12-28
**Confidence:** MEDIUM overall. Repo facts and library choices are HIGH. Everything iCloud, Keychain-from-a-signed-daemon and askpass-under-real-login rests on Apple documentation that partly contradicts itself, or on untested behaviour. Nothing was run against a real SSH server, a signed build, iCloud or the Keychain.

## Executive Summary

Portty v3.0 adds two client features to a terminal app that already has daemon-owned PTY sessions, tailnet sharing and a handoff that keeps live sessions across updates. Experts building this kind of Mac app keep the SSH protocol in the system client (`/usr/bin/ssh`) and do not reimplement it in Go. That keeps `~/.ssh/config`, the agent, `known_hosts` and `ProxyJump` working as the user already has them, and it is the only option that survives a Portty update with the SSH session still open: the PTY file descriptors move in the existing handoff, while an in-process Go SSH client's crypto state cannot be moved. SFTP runs as `ssh -s host sftp` piped into `github.com/pkg/sftp` v1.13.13. Secrets live in the Keychain through a small cgo wrapper, and the catalog is a local JSON file that can optionally mirror to iCloud.

The recommended shape: the GUI owns the catalog, Keychain writes, SFTP and transfers. The daemon owns the SSH terminal process. A small per-tab supervisor (`ssh-run`) runs `ssh` on the PTY and keeps the PTY alive when the link drops, so the existing exit, share and tab-removal paths do not change. Reconnect becomes ordinary terminal input (Return) on every viewer. SSH tabs are untyped terminal tabs with a flag that turns off the three features that trust local-looking output (Cmd-click path preview, OSC 7 cwd, printed-port proxy). SFTP and the catalog are Mac-app only: no daemon, relay or share-server route exists for them.

The main risks are, in order: (1) signing. Adding restricted iCloud or Keychain entitlements without a matching Developer ID profile makes macOS kill the GUI, the daemon and the `portty` symlink at launch, and every current release gate still passes. (2) Catalog data arriving from iCloud is remote input: a host of `-oProxyCommand=...` is code execution, and a synced edit can hand a stored password to a new host. Validate fields, use `--`, keep free-form options out of the schema and bind each secret to its target. (3) iCloud key-value storage for a Developer ID app is UNPROVEN: Apple's capability table says yes, the class reference says it requires the App Store. (4) Deleting or updating a synced Keychain item changes every Mac. The phase order therefore starts with a signed-build spike for iCloud and Keychain, then builds everything that needs no entitlements (catalog, local Keychain, SSH terminal, Reconnect, SFTP), and puts sync last.

## Conflicts Between Research Files (surfaced, not silently resolved)

### C1. Phase order
ARCHITECTURE: catalog and local Keychain, then SSH terminal, dropped-link handling, SFTP, transfers, iCloud last. PITFALLS: signing spike, SSH sessions, catalog and credentials, sync, SFTP, preview/edit. FEATURES: connections and SSH tab, credentials, SFTP, editing, sync last.
**Resolution:** Use the ARCHITECTURE order. The SSH terminal needs the catalog (its `ssh-run` reads the connection by ID) and the secret lookup (askpass), so catalog and local Keychain come first. Sync stays last because it is the only phase that needs the signing spike to pass, and nothing else depends on it. PITFALLS' "sync before SFTP" is not adopted: SFTP does not need sync, and the catalog format must be sync-ready (stable IDs, per-record `updatedAt`, tombstones) from phase 1 so that sync can come later without a migration.

### C2. Reconnect and the dropped link
ARCHITECTURE proposes a supervisor (`ssh-run`) that keeps the PTY and hub alive while ssh is replaced, so `checkExits`, `watchSessionExit`, share grace and tab removal stay as they are. PITFALLS assumes the ssh process exits and calls for a "disconnected" session state, with a handoff change and a terminal-mode reset.
**Resolution:** Adopt the supervisor. It avoids most of the PITFALLS concern: the session never reaches `stopped` on link loss, the hub and history stay, and the share stays up. The PITFALLS requirements still apply and are carried by the supervisor: reset terminal modes on link loss (leave alt screen, mouse, bracketed paste, show cursor; never RIS or clear), make Reconnect idempotent (two clicks must spawn one ssh), and decide who may press Reconnect. Two points remain open and are listed under Gaps: whether a disconnected tab survives an update (the supervisor is the old binary and holds the PTY, so it should; this is untested), and whether a supervisor can outlive a daemon that is restarted.

### C3. Where the secret is read for an SSH login
ARCHITECTURE: `ssh-run` and its askpass child read the Keychain directly. STACK and PITFALLS: the process that owns the Keychain read answers askpass over a 0600 socket, and askpass never reads the Keychain itself.
**Resolution:** Adopt STACK/PITFALLS. The daemon-side `ssh-run` reads the Keychain and answers askpass over the socket, authorized by a single-use token in the environment and a peer-PID check against the ssh it spawned (`fdpass.PeerPID`). This keeps the Keychain read in one process and off every other process's environment. ARCHITECTURE's goal (reconnect works with no GUI) is still met, because `ssh-run` runs in the daemon. Confirm in the Phase 2 spike.

### C4. ControlMaster
STACK: respect the user's `ControlMaster` config and add nothing. PITFALLS: force `ControlMaster=no -o ControlPath=none` for both terminal and SFTP.
**Resolution:** Adopt PITFALLS. A master connection stays alive after `exit` while any multiplexed client is open, so typing `exit` in a tab can appear to hang, and a stale master can hold the SFTP pipes. The cost is one extra password or 2FA prompt when SFTP opens, which the research already accepts. Revisit only if that prompt annoys the owner.

### C5. iCloud key-value store under Developer ID
STACK recommends `NSUbiquitousKeyValueStore` for the catalog. Apple's capability table marks it "yes" for Developer ID; the `NSUbiquitousKeyValueStore` class reference says the app must be distributed through the App Store. One developer report says it works.
**Resolution:** Mark it **UNPROVEN** until the Phase 0 signed-build spike passes on two Macs on one Apple Account. Named fallbacks, in order: (a) store the catalog as synchronizable Keychain items, which uses the entitlements the credentials feature already needs, is end-to-end encrypted, and has no change notification (re-read on launch and focus; sync then depends on iCloud Keychain being on); (b) CloudKit, which adds a schema, a production deployment, push notifications and much more code for a list of a few hundred small records. Nothing in the local design changes under either fallback, because the local file stays the source of truth.

### C6. Keychain backend for local items
STACK: local items use the file-based login keychain (no entitlements, works in unsigned and ad-hoc builds); synced items need the data-protection keychain plus entitlements. PITFALLS (debt table): two backends means migration and duplicate lookups; prefer one backend in release builds.
**Resolution:** Accept two backends for v3.0. The file-based keychain is the only route that works without a profile, which the local-only requirement needs. Keep both behind one `internal/keychain` interface, make "sync on" a per-item attribute and not a second store, and do not add a migration path until Phase 7 forces the question. Ad-hoc dev builds will prompt for Keychain access after each rebuild; that is expected, not a bug.

### C7. Additional points surfaced while merging
- **SSH agent for stored keys:** STACK and ARCHITECTURE agree on an in-process `x/crypto/ssh/agent` on a private socket. FEATURES' table says "Keys mode copies the chosen key file into the Keychain," which is a different thing. **Resolution:** the key is stored in the Keychain and served from the agent; it is never written to disk and never added to the user's agent. FEATURES' wording is read as "stored in the Keychain," not "copied to a file."
- **Keyboard-interactive prompts:** all three agree they are server text, matched only by anchored patterns, never auto-answered. Under `SSH_ASKPASS_REQUIRE=force`, prompts other than the exact password and passphrase prompts go to `/dev/tty` (terminal) or the GUI (SFTP). Not yet confirmed that OpenSSH's `(user@host)` prefix appears under `force`.
- **Forward agent:** STACK and PITFALLS force `ForwardAgent=no` for SFTP and for connections with stored keys; ARCHITECTURE leaves a terminal's agent forwarding to the user's own config. Adopted as written: the terminal keeps the user's config, and the catalog has no forwarding option.

## Key Findings

### Recommended Stack

- **SSH engine: `/usr/bin/ssh` (absolute path) in the daemon PTY.** Gives exact config, agent, `known_hosts`, `Match` and `ProxyJump` behaviour, Apple's patching, and survival across upgrades. Rejected: `golang.org/x/crypto/ssh` as the client (every upgrade drops its sessions; no `Match`, `Include` or `ProxyJump` in config).
- **Forced options:** `-o StrictHostKeyChecking=ask` (a user config of `no` cannot silence changed-key warnings); `ServerAliveInterval=15`, `ServerAliveCountMax=3` unless `ssh -G` shows the user already set them; `ControlMaster=no`, `ControlPath=none`; `EnableEscapeCommandline=no` so a shared viewer cannot open `~C`. Always `--` before the destination. Run `ssh -G -- host` to read the effective settings.
- **Exit 255 means ssh's own failure** (link drop, auth failure, host-key refusal). Any other code is the remote shell's and closes the tab like a shell tab. Caveat: a remote command can also exit 255; see Gaps.
- **Askpass:** the Portty binary in a helper mode, detected by an environment marker at the top of `main()` before argument parsing or Cocoa (ssh calls `SSH_ASKPASS` with only the prompt as `argv[1]`, which a normal parser would reject). `SSH_ASKPASS_REQUIRE=force`, set **only when a secret is stored** for that connection. Answer only the exact password and passphrase prompts, once per ssh run; never auto-answer a `(user@host) ` prefixed prompt.
- **SFTP:** `github.com/pkg/sftp` **v1.13.13** with `NewClientPipe` over `ssh -o ForwardX11=no -o ForwardAgent=no -o PermitLocalCommand=no -o ClearAllForwardings=yes -o RemoteCommand=none -o RequestTTY=no -s [-p N] [-l user] -- host sftp`. Not v2 (alpha). Run in the GUI process. Put a deadline on the handshake and drain stderr into the UI.
- **Catalog:** one local JSON file (`~/Library/Application Support/portty/connections.json`, 0600, temp-file-plus-rename), `schemaVersion`, one record per UUID with `label, host, port, user, identityFile, jumpHost, remotePath, secretKind, syncSecret, updatedAt, deletedAt`. No free-form options field.
- **Local credentials:** own cgo wrapper on `SecItem*` (`kSecClassGenericPassword`, service `app.portty.Portty.ssh`, account `<connection-uuid>:<kind>`), file-based login keychain, no entitlements. Do not use `zalando/go-keyring` (drives `/usr/bin/security`, no sync), `99designs/keyring` (stale), or `keybase/go-keychain`.
- **Synced credentials:** `kSecAttrSynchronizable` with `kSecAttrAccessibleAfterFirstUnlock` (the default "when unlocked" breaks Reconnect on a locked office Mac). `ThisDeviceOnly` is not allowed with sync.
- **Editor and preview:** CodeMirror 6 (`codemirror` 6.0.2 and the `@codemirror/*` set listed in STACK.md), ported from AgentHub's `Editor.tsx` and `languageFor.ts`, with system light/dark. Preview needs no new package: reuse `internal/previewfile` and the existing `marked` + `dompurify` path.
- **New Go modules:** `pkg/sftp` and a `golang.org/x/crypto` bump to v0.61.0 (`ssh` and `ssh/agent` only). Several `x/crypto/ssh` advisories are fixed only in 0.55.0 and later. `go mod tidy` also moves `x/net`, `x/sys`, `x/term`, `x/text`; the full suite must run because `tailscale.com` shares them.

### Expected Features

**Table stakes (must ship in v3.0):**
- Connection list in the Mac sidebar (Connections group, hidden in browser and iPhone views). Double-click opens SSH. Context menu: Open SFTP, Edit, Duplicate, Delete. Delete confirms and says whether it removes saved credentials and, if synced, from the other Macs.
- Connection editor: name (defaults to `user@host`), host, port, user, authentication (default agent and `~/.ssh` keys, key file, or password), Keychain save box, separate iCloud box (both off by default, iCloud disabled until save is on). Validate on save. No "test connection."
- Read-only "From SSH config" group: concrete `Host` aliases only (skip `*`, `?`, `!`), following `Include`. Connect by alias so every option applies. Never edit or copy the file.
- Save-to-Keychain only after authentication succeeds; never save a one-time code. A rejected saved password re-prompts and offers to replace it, with no retry loop (lockouts). "Forget" removes the stored secret; nothing ever reveals or exports one.
- Allowed-credential choice (passwords and passphrases only, or private keys too). Narrowing it asks what happens to already-saved keys.
- Host-key prompts: new key shows host, type and SHA256 fingerprint and goes through ssh's own prompt (terminal) or a sheet (SFTP). Changed key is a hard stop with both fingerprints and the `known_hosts` line; no "connect anyway"; removal stays a manual `ssh-keygen -R` step.
- SSH tab behaves like a shell tab: fonts, palette, find, links, OSC 52 write, resize, rename, close confirm, tray and notifications, share, `portty attach`. Session lives in the daemon and survives quitting the app.
- Link-drop detection within about a minute (keepalives), a banner "Connection lost," and a Reconnect control. History stays, a separator marks the break, a new shell starts in the same tab with the same session ID, name and share. Failed reconnect keeps the control.
- Local-only features off in SSH tabs: Cmd-click path preview, OSC 7 cwd and the printed-port proxy (all three trust output that the remote server chooses). OSC 52 clipboard read must be refused (a provider whose read returns empty).
- SFTP two panes: local left, remote right; path bar with editable path and Go to Folder (⇧⌘G); back/up; refresh; sortable Name/Size/Modified; remote permissions column; starts in the home folder. Multi-select (⌘-click, ⇧-click, ⌘A). Return renames, ⌘↓ opens, ⌘↑ goes up, ⌘⌫ deletes, Space previews, type-ahead, context menu.
- Transfers: upload and download by buttons, context menu, drag between panes and drop from Finder; folders recurse. Per-item and total progress, speed and state; cancel one or all; retry failed; one failure does not stop the rest. Temp name, then rename; remove the partial on cancel or failure.
- Conflicts: Replace / Skip / Keep Both with size and date of both, "Apply to all," folder over folder merges, default button is not Replace.
- Remote delete is permanent (confirm with item count and full path); local delete goes to the Trash (`trash_darwin.go`). Move via "Move to…" or drag onto a folder. Rename onto an existing name is refused. Recursive delete never follows symlinks and reports what it could not remove.
- Permissions: rwx grid plus octal field, applies to the selection; no owner or group change; server refusal shown inline.
- Preview of images, SVG, PDF and Markdown and text through Portty's existing preview pipeline, with the 20 MB cap; over the cap, offer download.
- "Open in Mac editor" (private temp copy, opened with `open -t` or a chosen editor) and upload on save (poll path mtime and size; upload only after it is stable; the remote-changed check on upload).
- Built-in editor: UTF-8 text, about 5 MB cap, ⌘S, ⌘F, dirty marker, unsaved guard, same remote-changed check, keeps CRLF and the trailing newline; refuses binary or non-UTF-8.
- Catalog sync (opt-in, off by default): merge on turning on, never replace or empty either side; last writer wins per connection; deletions propagate with tombstones; turning off keeps the local copy and says so; the app works fully without iCloud; one status line (last sync or the error). Per-credential sync is a separate opt-in with an explicit warning that changing it changes the other Mac.

**Differentiators (fall out of existing Portty features):**
- SSH tabs shared to the other Mac, a browser and an iPhone. No compared client does this. The share popover must say that a viewer gets a shell on a third machine.
- "Open SFTP" from an SSH tab in one click.
- SSH sessions survive quitting and updating (verify with the upgrade test).

**Defer (post-v3.0):** resume of partial transfers (retry from zero instead); drag from the remote pane to Finder; SFTP opening at the shell's current folder (needs remote OSC 7, which is untrusted); groups or folders in the catalog; ControlMaster reuse; `scp`.

**Anti-features (do not build):** auto-reconnect and tmux or mosh integration (settled: ask first); a password reveal or export; key generation or key manager; importers from other apps; folder mirror or compare; recursive chmod or chown; any SFTP or catalog access in the browser or iPhone view; FTP, S3, WebDAV, mount as drive; port-forwarding, jump-host or snippet UI; `StrictHostKeyChecking=no` or `accept-new` anywhere in source; secrets in argv, env or logs.

### Architecture Approach

Two processes own the new work, plus the existing ones. The **GUI** (Mac app only) owns the catalog (sole writer), Keychain writes, iCloud sync, SFTP clients, transfers, the edit watcher and the prompt socket for SFTP. The **daemon** owns the SSH PTY through a supervisor (`portty ssh-run <id>`), which runs `/usr/bin/ssh` and reads the catalog and the Keychain itself; the daemon never receives a secret over a socket and never gets an SFTP or catalog endpoint.

Exactly two new daemon routes, both on the unix-socket mux only: `POST /ssh-sessions` (a new route, so an older daemon returns 404 instead of spawning a local shell from a `connectionId` it ignores) and `PUT /sessions/{id}/link` (link state). Neither goes on the relay handler or the share server. `APIVersion` moves to 6.

Supervisor behaviour: run ssh; on exit 255 or death by signal, reset terminal modes, print "Connection lost. Press Return to reconnect," report `link=down`, and wait for Return. Any other exit status closes the tab as a shell does. The hub, history ring, resume offsets and share are unchanged across reconnects, because the hub reads one PTY for its whole life.

The handoff carries two additive gob fields, `ConnID` and `LinkDown`, set in `importSession`. Without them an upgraded daemon would re-enable path click on an SSH hub. The askpass environment contract and catalog schema must stay backward compatible, because a supervisor started by the old binary will call the new binary's askpass after an upgrade.

Catalog sync is one iCloud key per record (fits the 1 MB and 1024-key limits; if the KVS spike fails, the fallback is synchronizable Keychain items, see C5). Per-record merge by newest `updatedAt`; tombstones kept permanently; unknown fields preserved; never rewrite a file with a higher `schemaVersion`; an empty or unavailable cloud never deletes local records.

**Major components:**
1. `internal/catalog`: schema, validation (strict host and user character set, no leading `-`, integer port, applied on save and again at spawn), atomic store, pure merge. Phase 1.
2. `internal/keychain`: `SecItem` cgo wrapper behind an interface, with a fake for tests and a refusal under `testing.Testing()`. Local backend first; synced backend after the spike.
3. `internal/sshrun` and `cmd_ssh.go`: supervisor loop, argv and env builder (shared with SFTP), askpass helper, optional in-memory key agent. The daemon-side secret read and socket.
4. Daemon changes in `engine.go`, `api.go`, `types.go`, `client.go`: `CreateSSHSession` (spawns `cliExecutable()`, not the symlink, with an empty WorkDir); `SessionInfo` gains `ConnectionID` and `Link`, copied in `ListSessionsChecked` (the copy is field by field and silently drops new fields); `handoff.go` gains the two fields.
5. Relay changes in `hub.go`, `protocol.go`, `pathclick.go`, `portprinted.go`: an SSH-hub flag that makes `PathClick` and `PortPrinted` return false; `Link` on `MetaPayload`, broadcast on change and included in replay meta for late joiners.
6. `internal/sftpfs`: one Go interface (`List, Stat, Open, Create, Mkdir, Rename, Remove, Chmod`) with two implementations, local `os` and `pkg/sftp`. A transfer is a copy between two of them. Writes go through one temp-then-rename routine with one conflict check, shared by transfers, the built-in editor and upload on save.
7. Frontend: `ConnectionsSection`, `ConnectionEditor`, `SftpTab`, one `FilePane` mounted twice, `TransferQueue`, `EditorTab`, `PromptDialog`, Reconnect banner. SSH tabs stay untyped terminal tabs so restore, sidebar, share and close behave as they do now; `TabBar.tsx` gains `sftp` and `editor` types, excluded from the terminal map at `App.tsx:1501`.

**Patterns to follow:**
- Supervisor owns the link, daemon owns the terminal (Reconnect becomes ordinary terminal input, so it works in the app, browser, iPhone, peer proxy and `portty attach` with no new endpoint).
- Pass identifiers, not commands or secrets: the socket and iCloud carry a connection ID; the process that needs argv or a password resolves it locally.
- Absent capability is the default state: sync probes its entitlement at runtime and disables itself with a reason; local storage never depends on it.

**Anti-patterns to avoid:**
- Marking the session stopped on link loss, or special-casing `checkExits`, restore and share grace.
- Daemon-side SFTP or catalog endpoints "for later."
- Temp files for private keys, or `ssh-add` into the user's agent.
- Integration tests that reach real state. ssh resolves `~` from the password database, not `$HOME`: tests need `-F /dev/null`, a temp `UserKnownHostsFile`, `IdentityAgent=none`, and an in-process or VM sshd.

**AgentHub reuse (`~/dev/agenthub`).** Port and restyle: `sortEntries.ts`, `FileListPane.tsx`, `FileRow.tsx`, `BreadcrumbBar.tsx`, `InlineNameInput.tsx`, `StatusLine.tsx`, the delete, collision, conflict, unsaved and move-to modals, `Editor.tsx`, `EditorHeader.tsx`, `SaveIndicator.tsx`, `languageFor.ts`, and the save-state logic in `useFilesWrite.ts`. Split, do not copy, `FileBrowserTab.tsx` (1,486 lines) into one `FilePane` mounted twice. Rewrite the upload queue as a transfer queue. Skip the Go `internal/files/` package (HTTP sandbox; reuse only the ideas), the preview components (Portty's are newer) and the `filesApi.ts` transport (keep the types; fix `FileEntry.mode`, which is a string in Go and `number` in TypeScript, before building chmod). Rename the `agenthub.*` storage keys. Do not carry over four AgentHub defects found by reading: New File on an existing name empties it; a second save after a save reports a false conflict; rename and move replace an existing file without the "Replace?" prompt; the delete count shows 0 when listing fails.

### Critical Pitfalls

1. **Signing change kills the app at launch (AMFI).** A restricted entitlement without a matching profile kills the GUI, the daemon (same binary), the LaunchAgent and the `portty` symlink together. Notarization, `spctl`, `verify-bundle.sh` and `updater.Verify` do not check profile authorization. **Prevention:** commit the Developer ID profile (it holds no private key and ships in every DMG) and copy it to `Contents/embedded.provisionprofile` before signing (the R-3 slot in `scripts/sign-bundle.sh`). Add a CI gate that executes the signed binary (`--version`, direct and through the symlink) and fails on a kill. Extend `verify-bundle.sh --signed` to check the profile is present, unexpired, lists the team and signing certificate, and authorizes each restricted entitlement. Keep entitlements out of dev, ad-hoc and VM builds, which get an explicit "no sync" path. Profiles are checked at every launch; regenerate them whenever the Developer ID certificate changes.

2. **Synced catalog becomes command execution, or hands a password to the wrong host.** **Prevention:** structured fields only, no options field; validate on save and at spawn, including jump hosts; argv as a slice with `--` and the absolute path; bind each secret to `(user, host, port, jump)` and refuse to use it if the record no longer matches, asking the user to re-confirm. Table tests with `-oProxyCommand=x`, `a;b`, `$(x)`, `u@h`, and a newline.

3. **Secrets leak between Keychain, ssh and the daemon API.** **Prevention:** no API returns a secret (`SetSecret`, `HasSecret`, `DeleteSecret` only); the secret never appears in argv, env, logs or bridge arguments; askpass answers only exact anchored prompts, once; the daemon checks the single-use token and the peer PID. Check that Wails logging does not print bound-method arguments. No "reveal password," because a desktop-share viewer would see it.

4. **Host keys weakened.** A user config of `StrictHostKeyChecking no` or `UserKnownHostsFile /dev/null` silently breaks the changed-key promise. **Prevention:** always pass `StrictHostKeyChecking=ask`; SFTP needs its own first-connect dialog through the prompt socket; never write `known_hosts` yourself. A changed key blocks both terminal and SFTP, even with `no` in the config.

5. **Remote output drives local features and the Mac app.** Path click previews local files named by the remote server; the printed-port proxy grants this Mac's ports; OSC 7 sets local cwd; OSC 52 can read the viewer's clipboard. Also: the Mac app has no script CSP (`frontend/index.html` sets only `frame-src`, `child-src`, `worker-src`), so any script injected into a preview, editor or file list reaches every Wails binding, which means control of the Mac. **Prevention:** `kind` on sessions and in the handoff (an unknown kind defaults to safe); refuse the three features in host code, not only in the UI; empty `readText` for OSC 52 read; preview only through the existing sanitizing pipeline; no `dangerouslySetInnerHTML`, no HTML preview; keep the CSP test. One negative test per feature.

6. **Reconnect fights the session lifecycle.** Today an exited process means a finished session: `checkExits` kills stopped sessions, the frontend closes the tab on `session:exit`, the share is dropped after 10 s, and `handoffEntries` drops stopped sessions. **Prevention:** the supervisor keeps the PTY alive (C2), so these paths do not change; reset terminal modes; keep Reconnect idempotent; decide and test which viewers may press it, since it uses a stored credential.

7. **Keychain unavailable on the locked, unattended Mac.** Items with the default accessibility fail with `errSecInteractionNotAllowed`; code that treats the error as "no password" then overwrites or deletes it. A mismatched access list can raise a modal prompt nobody can click, and the daemon blocks. **Prevention:** `AfterFirstUnlock` for items the daemon reads; read with UI disabled and a timeout; report "Keychain is locked" distinctly; never write on a read error; a process without a login context reports "unavailable," not "empty."

8. **Sync and Keychain deletion spread data loss to every Mac.** Updating or deleting a synchronizable item changes all copies, so "turn sync off" implemented as delete-then-add-local removes the password from the other Mac. A new or signed-out Mac uploading an empty catalog would overwrite good data. **Prevention:** local file is the source of truth; merge per record with tombstones; turning sync off copies to local first and keeps the cloud copy by default; removal is a separate confirmed action that names "your other Macs"; query with `kSecAttrSynchronizableAny` to avoid duplicates; sync is opt-in per Mac, shows "unavailable" with the reason, and never breaks local use.

9. **Hostile remote file names.** Names containing `/` or equal to `..` must never write outside the chosen folder (the CVE-2019-6111 class). Names are bytes; JSON turns invalid UTF-8 into U+FFFD, so a rename can send a different name back. Local APFS is case- and normalization-insensitive, so `A`/`a` or NFC/NFD pairs overwrite each other on download. **Prevention:** reject empty, `.`, `..`, `/` and NUL; write under an `os.Root` for the destination (AgentHub already uses it; go.mod is 1.26); the frontend refers to entries by ID; download targets opened with `O_EXCL`, and "exists" becomes a conflict prompt; do not copy setuid or setgid; quarantine downloads (`updater.Quarantine`). Test against an in-process SFTP server that returns hostile names.

10. **Transfers corrupt or destroy files.** Writing straight to the destination leaves it truncated after a drop; "delete then rename" loses the file if the link drops between the steps; temp-and-rename replaces symlinks and loses mode and owner. `UseConcurrentWrites` can leave holes after an error. **Prevention:** transfer to `name.portty-part`, check size, then rename; upload resolves a symlink with `RealPath` first, `Chmod`s the temp to the original mode, and uses `PosixRename` when `HasExtension("posix-rename@openssh.com")` says so (otherwise ask before a non-atomic replace); if the folder is not writable but the file is, ask before writing in place. Enable concurrent writes only with truncation on error. `Lstat` for delete and recursion; never descend into a symlinked directory; bound depth; report partial deletes.

11. **Hangs after sleep, Wi-Fi changes, and update.** A half-open TCP link leaves transfers stuck at 40%. A Go context does not interrupt an `io.Copy` blocked on a pipe, so Cancel must close the file or kill that ssh. Update install calls `onTerminate`, which bypasses the quit confirmation and kills work in progress. **Prevention:** keepalives on both; one ssh process per SFTP tab; Cancel kills that process; install, Quit and tab close check for active transfers and unsaved edits and ask first.

12. **"Open in Mac editor" runs or loses the file.** Bare `open` executes a downloaded `.command`, `.tool`, `.terminal` or app. Editors that save by rename defeat file watchers. The remote file can change underneath, and a failed upload can lose the edit. **Prevention:** `open -t` or `open -a <chosen editor>`, never bare `open`; poll the path (mtime, size, hash) every 1–2 s and upload only when stable; record remote mtime and size at download and re-stat before upload, offering overwrite, save-as-copy or cancel on mismatch (SFTP mtime has 1 s resolution; hash small files); keep working copies in a 0700 folder under Application Support, not `$TMPDIR`, with a manifest so a restarted app offers to upload; delete only after a confirmed upload or an explicit discard. Test vim, VS Code and TextEdit, two saves each, plus a save while offline.

13. **Signing, TCC and the upgrade path.** The designated requirement does not change with entitlements, so Screen Recording and Accessibility grants should survive (MEDIUM; prove it). Never change `DESIGNATED_REQUIREMENT` or the bundle ID to make signing work. The installer rolls back a build that will not start; a drag install or DMG mover has no rollback.

### Technical Debt and Shortcuts to Refuse

| Shortcut | Verdict |
|----------|---------|
| In-process Go SSH client for terminals | Never (updates drop sessions) |
| `StrictHostKeyChecking=no` for SFTP | Never |
| Whole catalog as one iCloud blob | Never (lost edits, resurrected deletes) |
| Skip atomic replace | Never |
| No transfer resume | Acceptable for v3.0 |
| Two Keychain backends | Acceptable until Phase 7 forces the question (C6) |

## Implications for Roadmap

Suggested phase structure. Each phase lists what it needs to prove, so a failed spike changes the plan before the work that depends on it.

### Phase 0: Signing and iCloud spike (timeboxed, owner actions)
**Rationale:** Can change scope, needs owner steps in the Apple portal (App ID with iCloud key-value storage; a Developer ID profile), and blocks only Phase 7. Everything else in v3.0 can be built with entitlements absent, so this runs in parallel with Phases 1–2 rather than in front of them. The run-up to this phase is the owner's portal work.
**Delivers:** A signed build on two Macs on one Apple Account with the profile embedded. Exit criteria: GUI, the launchd daemon, the `portty` symlink, `ssh-run`/askpass and the copied installer all launch; the designated requirement is unchanged; a synced test item written on one Mac is readable from the daemon on the other; a key-value round trip works (or the fallback is chosen, C5); a signed upgrade keeps Screen Recording and Accessibility grants and a live SSH-free session; a deliberately broken profile is caught by the CI launch gate and rolls back.
**Addresses:** the sync features; the CI gate.
**Avoids:** Pitfalls 1, 13; C5.
**Research flag:** needs research during planning (Apple portal steps, profile contents, KVS behaviour).

### Phase 1: Catalog and local credentials (no entitlements)
**Rationale:** Needed by everything after it. The SSH terminal reads the catalog by ID and the Keychain by connection; SFTP connects from the same records. Stable IDs, `updatedAt` and tombstones must exist from day one so sync (Phase 7) needs no migration.
**Delivers:** `internal/catalog` (schema, validation, atomic store, pure merge with tests); `internal/keychain` local backend (login keychain, fake in tests); connection list and editor; `~/.ssh/config` alias listing via `ssh -G`-verified names; save, forget and the allowed-credential choice; delete confirmation.
**Uses:** `SecItem*` cgo wrapper in the style of `internal/screencap/pasteboard_darwin.go`.
**Addresses:** connections list, editor, config aliases, local Keychain save, forget, allowed-credential choice.
**Avoids:** Pitfalls 2 (validation, no options field, target binding), 3 (no secret APIs), 7 (`AfterFirstUnlock` decision made here).
**Research flag:** light; the cgo wrapper is standard, but test it on the real login keychain in a VM before trusting it (Tart has no hardware keychain behaviour to rely on).

### Phase 2: SSH terminal (engine, askpass, daemon route)
**Rationale:** The core new value. Needs Phase 1 for the catalog and secret lookup. The spike here decides C3 and the askpass prompt routing.
**Delivers:** `internal/sshrun` supervisor and `ssh-run` entry point; argv and env builder shared with SFTP; `POST /ssh-sessions` with an API gate as in `OpenRemotePort`; `CreateSSHSession` spawning `cliExecutable()` with an empty WorkDir; `kind` flag on the hub that disables path click, OSC 7 and printed ports, and empties OSC 52 read; askpass helper with socket, token and peer-PID check; forced options (C4, `StrictHostKeyChecking=ask`, keepalives, `EnableEscapeCommandline=no`, `LANG`); `SSH_AUTH_SOCK` fallback via `launchctl getenv`; handoff fields `ConnID` and `LinkDown`; `APIVersion` 6; `SessionInfo` fields copied in `ListSessionsChecked`; host-key prompts in the terminal.
**Uses:** `/usr/bin/ssh`, `ssh -G`, `SSH_ASKPASS_REQUIRE=force`.
**Addresses:** SSH tab parity (fonts, find, share, `portty attach`, tray), host-key handling, local-only features disabled, "Open SFTP" entry point (wired in Phase 4).
**Avoids:** Pitfalls 4, 5, 3 (askpass design), and the old-daemon-spawns-local-shell trap (ARCHITECTURE finding 3).
**Research flag:** needs research during planning. Askpass under a real login and `force` prompts, `(user@host)` prefix, whether exit 255 covers every link-loss case on this OpenSSH, Local Network permission for LAN hosts from a daemon session (an unattended Mac cannot click Allow), SSH-spawned daemon behaviour. Test in the VM with a loopback sshd.

### Phase 3: Dropped link and Reconnect
**Rationale:** Depends on Phase 2's supervisor. ARCHITECTURE expects it may merge with Phase 2; keep it separate if the terminal-mode reset and the viewer permissions need their own review.
**Delivers:** link state on `MetaPayload` (broadcast and replay meta); "Connection lost" banner on every viewer; terminal-mode reset on link loss; Reconnect as Return input, idempotent; an explicit decision on which viewers may press it (recommendation: Mac app and the owner's own account only until reviewed); a test that two clicks spawn one ssh.
**Addresses:** link-drop detection, Reconnect button, history and share preserved.
**Avoids:** Pitfalls 6, 11 (terminal side).
**Research flag:** needs research during planning for the viewer-permission question and whether a disconnected tab survives an update (C2). Standard patterns for the banner and meta frames.

### Phase 4: SFTP browse and manage
**Rationale:** Needs Phase 1 (connection records) and Phase 2's argv builder. Independent of sync. Brings the two-pane browser, which is the largest UI piece.
**Delivers:** `internal/sftpfs` (interface, local `os` and `pkg/sftp` implementations, handshake deadline, stderr drain); prompt socket and host-key and password sheet (`PromptDialog`); one `FilePane` mounted twice; listing, sorting, path bar, Go to Folder, multi-select, Mac key map, context menu; rename, move, delete (remote permanent, local to Trash), new folder; permissions with octal and rwx grid; hidden toggle; symlink marking; hostile-name guard with `os.Root`; `FileEntry.mode` fixed to a number for chmod; "Open SFTP" from the SSH tab.
**Uses:** `github.com/pkg/sftp` v1.13.13; AgentHub's list, breadcrumb, modal and sort code.
**Addresses:** the SFTP two-pane table-stakes rows, except transfers.
**Avoids:** Pitfalls 9 (names), 4 (SFTP host-key dialog), 11 (quit and install gate starts here).
**Research flag:** needs research during planning. `pkg/sftp` over `ssh -s` in a VM sshd; Finder drop and in-pane drag coexistence in WKWebView (`OnFileDrop`). Otherwise standard, since AgentHub's UI is proven.

### Phase 5: Transfers and conflicts
**Rationale:** Needs Phase 4. One shared write-and-replace routine serves transfers here, the editor in Phase 6 and upload on save. Build it once, here.
**Delivers:** transfer queue (throttled progress events, a small fixed number of concurrent transfers, cancel one or all, retry failed); temp-then-rename with size check; `RealPath`, `Chmod` and `PosixRename` upload path with its fallback; conflict policy (Replace, Skip, Keep Both, Apply to all, folder merge); recursion that never follows symlinked folders; quit, install and tab-close gates for active transfers.
**Addresses:** upload and download, transfer list, no false completes, overwrite conflicts, recursive transfer safety.
**Avoids:** Pitfalls 10, 11 (cancel, quit gate), and the resume trap (defer resume).
**Research flag:** needs research during planning for the posix-rename fallback on servers that lack the extension, and for the Finder-drop path. Standard otherwise.

### Phase 6: Preview, Mac editor with upload on save, built-in editor
**Rationale:** Needs Phase 5's write routine. The security-sensitive phase: remote bytes reach the webview, and the Mac app has no script CSP.
**Delivers:** preview tabs fed by a binding that returns bytes and MIME (capped at 20 MB with `LimitReader`) through `previewStore`, with no hub involvement; "Open in Mac editor" with `open -t`, 0700 working folder under Application Support, manifest for restart recovery, poll-based upload on save with remote-changed check; built-in CodeMirror editor (UTF-8 only, CRLF kept, ⌘S, unsaved guard, same check).
**Addresses:** preview, open in Mac editor, upload on save, built-in editor.
**Avoids:** Pitfalls 12, 13, 5 (rendering).
**Research flag:** needs research during planning and a security review before ship. Test vim, VS Code and TextEdit, two saves each, plus an offline save. `previewfile.Open` takes a local path, so either download first or factor out the checks.

### Phase 7: iCloud sync (catalog, then per-credential)
**Rationale:** Last, because it has the highest signing risk and nothing else depends on it. Needs Phase 0's outcome (KVS or fallback) and Phase 1's catalog format. Turning sync on before the release pipeline is verified would be the largest risk in the milestone.
**Delivers:** catalog mirror (one key per record, or synchronizable Keychain items under fallback C5); merge on enable; per-record last-writer-wins; tombstone deletes; sync status line; runtime entitlement probe that disables the toggle with a reason; synced Keychain items (`kSecAttrSynchronizable`, `AfterFirstUnlock`, write-verify-delete on toggle, confirmed removal wording); `build/entitlements.plist`, `sign-bundle.sh`, `verify-bundle.sh`, `release.yml` and the CI launch gate; `TESTING.md` updates.
**Addresses:** catalog sync, credential sync, sync state.
**Avoids:** Pitfalls 1, 8, 2 (synced input is remote input).
**Research flag:** needs research during planning and two-Mac signed tests. Not expected to be settled by desk research.

### Phase Ordering Rationale

- The signing spike is first in time but not in the build critical path: Phases 1–6 need no entitlement, so they proceed while the owner does the portal work. Phase 7 waits for the spike.
- The catalog and local Keychain come before the SSH terminal because the terminal depends on them; this also means the ID and tombstone design exists before any sync code.
- Reconnect (Phase 3) follows the terminal because it depends on the supervisor, and it is kept separate so the viewer-permission question gets its own review.
- SFTP (Phases 4–6) follows the terminal so "Open SFTP" and the argv builder exist, and so that the shared write routine lands once in Phase 5 before the editor needs it.
- Sync is last. It is the only phase with a signed-build dependency that can fail outright.

### Research Flags

Phases needing deeper research during planning:
- **Phase 0:** Apple portal steps, profile contents, KVS vs fallback, signed upgrade behaviour with TCC grants.
- **Phase 2:** askpass under a real login, prompt routing under `force`, exit-255 coverage on macOS OpenSSH, Local Network permission from a daemon session, C3 secret read location.
- **Phase 3:** viewer permissions for Reconnect; whether a disconnected tab survives an update.
- **Phase 4:** `pkg/sftp` over `ssh -s` in a VM sshd; Finder drop and in-pane drag in WKWebView.
- **Phase 5:** posix-rename fallback on servers without the extension.
- **Phase 6:** security review; editor matrix.
- **Phase 7:** signed two-Mac sync tests; entitlement and profile gating.

Phases with standard patterns (skip research-phase, but still test in the VM):
- **Phase 1:** catalog and merge are plain Go; the cgo `SecItem` wrapper follows an existing bridge style.
- **Phase 3 (banner and meta frames only):** existing relay meta pattern.
- **Phase 4 (listing, sorting, modals):** AgentHub code is proven and ported.

## Pending Owner Decisions

1. **iCloud key-value store under Developer ID:** accept KVS if the spike passes, or pre-approve the synchronizable-Keychain fallback (no change notification; needs iCloud Keychain on)? Approve the owner-side portal steps for Phase 0.
2. **Credential type choice (passwords and passphrases only, or private keys too):** is it one global setting or per connection? FEATURES reads it as one setting; the owner's request reads as a per-connection option.
3. **Reconnect from other viewers:** may a browser or iPhone viewer, or a click-to-share guest, press Reconnect (which uses the stored credential)? Recommendation: Mac app and the owner's own account only, until reviewed.
4. **Disconnected tabs across updates:** must a disconnected SSH tab survive an app update? The supervisor design says yes at no extra cost; PITFALLS says it needs a protocol change. Decide after the Phase 2 spike.
5. **OSC 52 clipboard write from a remote server:** allow it (as a shell tab does today) or block it for SSH tabs? Reads are blocked either way.
6. **Shell share warning:** confirm that a shared SSH tab gives the viewer a shell on a third machine, with a warning in the share popover.
7. **External editor:** default text editor only, or default plus a Settings override (recommended)?
8. **Upload-on-save conflict wording and default:** confirm "Overwrite / Download theirs (keeps yours as a copy) / Cancel," with the default not Overwrite.
9. **Minimum macOS:** 14 (already the project minimum; needed for KVS and synced Keychain behaviour as documented). Confirm no change.
10. **Limitations to accept:** FIDO keys and Secure Enclave keys work only through a user-configured agent; keys held by 1Password, Secretive or the Secure Enclave may need Touch ID on the host Mac, so Reconnect from a browser can stall there. Accept, or require local-only key files for unattended Reconnect?
11. **Corporate Mac:** is the office Mac signed into a corporate Apple Account, and does its MDM allow iCloud or iCloud Keychain? If not, sync helps only between personal Macs. Confirm before building Phase 7.

## Gaps to Address

- **Phase 0 (blocking Phase 7):** KVS under Developer ID (C5); profile-and-entitlement launch on a signed build; `portty` symlink with restricted entitlements (LOW); TCC grants across a signed upgrade (MEDIUM).
- **Phase 1:** data-protection keychain from the launchd daemon's children, and the daemon-spawned-over-SSH fallback (detached, no login context): expected to report "unavailable," not verified.
- **Phase 2:** askpass prompt strings under `force` (alias vs resolved host; `(user@host)` prefix); exit 255 versus a remote command that exits 255 (ambiguous, so a Reconnect offer may appear after a clean remote exit; decide whether to check ssh's stderr or a marker); macOS Local Network permission for LAN hosts from a daemon session (LOW; needs a VM row and possibly the office Mac); the agent that `SSH_AUTH_SOCK` resolves to when the daemon was started by takeover or from an SSH login; `LANG` handling; the `portty` symlink path for `ssh-run`.
- **Phase 3:** a disconnected tab across an update (supervisor expected to survive; untested); the supervisor's behaviour if the daemon restarts while the link is down.
- **Phase 4:** `pkg/sftp` over `ssh -s` with stderr-only auth failures; the behaviour of a server-side shell that prints text during the handshake (deadline added, not tested); Finder drop and in-pane drag coexistence in WKWebView.
- **Phase 5:** `posix-rename@openssh.com` absent on some servers (fallback path needs a decision); network loss mid-transfer leaving `.portty-part` files (cleanup rule to test).
- **Phase 6:** same-second, same-size remote change is missed by mtime+size (accepted by FEATURES; hashing small files is the PITFALLS mitigation; choose one); save-as-copy naming; manifest recovery after a crash.
- **Phase 7:** synced-item deletion semantics on two Macs (only tested by reading Apple's documentation); per-record conflict when both Macs edit the same connection within the same second; behaviour on iCloud account change and under MDM.
- **Cross-cutting:** every SSH feature needs negative tests (path click, port proxy, OSC 52 read refused; changed host key blocks both terminal and SFTP even with `StrictHostKeyChecking no` in config; secret absent from argv, env and logs). `TESTING.md` needs new suite rows and M-NN manual items for the real-login, locked-screen, sleep and two-Mac rows, per the project's standing convention. Keep `files_removed_test.go` and add route-404 tests on the relay handler and share server, plus a `go list -deps` guard that `internal/webserver`, `internal/relay` and `internal/daemon` do not import the sftp, secrets or catalog packages.
- **Not verified by any research:** every claim about live behaviour. No connection was made to any SSH server, and nothing was read from or written to the Keychain, `~/.ssh` or iCloud. Untested: askpass during a real login, the private-key agent, `ssh -s` with `pkg/sftp`, any signed build with a profile, any iCloud sync, Secure Enclave keys, lock-screen Keychain behaviour, and Local Network prompts.

## Confidence Assessment

| Area | Confidence | Notes |
|------|------------|-------|
| Stack | MEDIUM | Library versions and the choice of system `ssh` are HIGH (source, `ssh -G`, a local askpass test, `otool`). Keychain and iCloud requirements are HIGH from TN3137 and TN3125; whether KVS works under Developer ID is MEDIUM at best (Apple's own pages conflict). Developer ID profile lifetime (18 years) is read from one Apple page by STACK and only from a search summary by PITFALLS; confirm before relying on it. |
| Features | MEDIUM | Repo and AgentHub behaviour is HIGH (read directly). Competitor behaviour (Termius, Transmit, Cyberduck, Royal TSX, SecureCRT, ForkLift, Core Shell) is LOW or PRIOR: treat as a hypothesis, not a requirement. |
| Architecture | MEDIUM | Repo integration points (`engine.go`, `handoff.go`, `app.go`, `main.go`, `pathclick.go`, `portprinted.go`) are HIGH. The supervisor design is sound on paper but untested. OpenSSH askpass details are MEDIUM (source and release notes). The Keychain and iCloud runtime from a launchd daemon is MEDIUM-to-LOW. |
| Pitfalls | MEDIUM | Repo facts (CSP, handoff, path click, exit handling) are HIGH. Apple profile rules are HIGH for launch-time checking and the certificate list, MEDIUM for the rest. Security claims (CVE classes, prompt injection via keyboard-interactive) are HIGH from the cited sources. Behaviour under real sleep, lock and update is untested. |

**Overall confidence:** MEDIUM. The roadmap can commit to the architecture (system `ssh`, supervisor, Mac-only SFTP and catalog, sync last). It cannot commit to iCloud sync, the Keychain-from-daemon path, or the lock-screen and sleep behaviour until the spikes have run on real signed builds and real Macs.

### Gaps to Address

- Phase 0 must complete before any Phase 7 work is scheduled. Its outcome (KVS, synchronizable-Keychain fallback or CloudKit) changes Phase 7's scope but not Phases 1–6.
- Phase 2's spike must answer C3 and the `force` prompt list before the askpass design is final; if the spike fails, the fallback is to prompt in the terminal for every credential and drop the saved-password feature for the first release.
- Owner decisions 1–4 above gate Phases 0, 2 and 3.
- The real-Mac and VM rows (locked screen, sleep and Wi-Fi change, two-Mac sync, update with live SSH tab) must be written into `TESTING.md` as M-NN items during planning, since they cannot be automated.

## Sources

### Primary (HIGH confidence)
- Repo at branch `gsd/v3.0-ssh-sftp`: `internal/daemon` (`engine.go`, `handoff.go`, `launchd.go`, `clilink.go`, `path.go`, `api.go`, `types.go`), `internal/relay` (`hub.go`, `pathclick.go`, `portprinted.go`, `cwd.go`, `protocol.go`), `internal/pty/native.go`, `internal/previewfile`, `internal/webserver` (`csp_mw.go`, `portproxy.go`, `server.go`), `app.go`, `app_install.go`, `main.go`, `internal/updater` (`installer.go`, `install.go`, `appinstall.go`), `scripts/sign-bundle.sh`, `scripts/verify-bundle.sh`, `build/entitlements.plist`, `.github/workflows/release.yml`, `frontend/index.html`, `TESTING.md`, `go.mod`, `.planning/PROJECT.md`.
- AgentHub checkout at `~/dev/agenthub`: `frontend/src/components/FileBrowserTab.tsx`, `components/FileBrowser/`, `components/Editor.tsx`, `lib/filesApi.ts`, `lib/useFilesWrite.ts`, `internal/files/`, `frontend/package.json`.
- OpenSSH portable V_10_3_P1 and V_10_6_P1: `readpass.c`, `sshconnect2.c`, `ssh.c`, `sftp.c`; local `ssh -V`, `ssh -G`, a scratch-key askpass test, `man ssh`, `man ssh_config`, `man ssh-keychain`, `man sc_auth`.
- `proxy.golang.org`, `github.com/pkg/sftp` releases and `client.go`, `vuln.go.dev` (GO-2026-7077).
- Apple: [TN3125 provisioning profiles](https://developer.apple.com/documentation/technotes/tn3125-inside-code-signing-provisioning-profiles); [TN3137 Mac keychains](https://developer.apple.com/documentation/technotes/tn3137-on-mac-keychains); [Signing a daemon with a restricted entitlement](https://developer.apple.com/documentation/xcode/signing-a-daemon-with-a-restricted-entitlement); [Supported capabilities (macOS)](https://developer.apple.com/help/account/reference/supported-capabilities-macos); [Developer ID](https://developer.apple.com/support/developer-id/); [`NSUbiquitousKeyValueStore`](https://developer.apple.com/documentation/foundation/nsubiquitouskeyvaluestore); [`kSecAttrSynchronizable`](https://developer.apple.com/documentation/security/ksecattrsynchronizable); [keychain accessibility](https://developer.apple.com/documentation/security/ksecattraccessibleafterfirstunlock); [sharing access to keychain items](https://developer.apple.com/documentation/security/sharing-access-to-keychain-items-among-a-collection-of-apps).

### Secondary (MEDIUM confidence)
- [Developer report that `NSUbiquitousKeyValueStore` works under Developer ID](https://blog.scottjlittle.net/2023/05/23/icloud-keyvalue-store.html) (one report; contradicts the class documentation).
- [CVE-2023-51385 advisory](https://github.com/advisories/GHSA-5mq4-x9g5-4vc4) (shell metacharacters in ssh config expansion).
- [CVE-2019-6111](https://lwn.net/Articles/776745/) (scp path traversal class).
- [pkg/sftp `client.go`](https://github.com/pkg/sftp/blob/master/client.go) (concurrent writes, `RemoveAll`, `PosixRename`).
- [xterm.js clipboard addon](https://github.com/xtermjs/xterm.js/blob/master/addons/addon-clipboard/src/ClipboardAddon.ts) (OSC 52 read default).
- [OpenSSH keyboard-interactive prefix, `sshconnect2.c`](https://github.com/openssh/openssh-portable/blob/master/sshconnect2.c).
- [Atomic saves and inodes](https://eclecticlight.co/2020/04/17/how-apps-save-changed-files/).
- [AMFI kill from `keychain-access-groups` without a profile](https://github.com/TelegramMessenger/telegram-macos/issues/48); [`errSecInteractionNotAllowed` while locked](https://github.com/stozo04/Mac-Toolbox/pull/96).
- `/System/Library/LaunchAgents/com.openssh.ssh-agent.plist` (agent socket publication, local).

### Tertiary (LOW confidence, needs validation)
- Competitor behaviour (Termius sync and key handling; Transmit, Cyberduck and ForkLift overwrite, edit and OpenSSH support; Core Shell; Royal TSX and SecureCRT, not searched): from one web search or training knowledge.
- Corporate MDM behaviour toward iCloud and iCloud Keychain: not researched.
- Local Network permission behaviour for LAN hosts from a daemon session: not verified.
- Secure Enclave and third-party agent (1Password, Secretive) behaviour with `IdentityAgent`: not tested.
- FileZilla ticket on re-prompting for 2FA per transfer: cited as a hypothesis.

---
*Research completed: 2026-12-28*
*Ready for roadmap: yes, after Phase 0 outcomes and owner decisions 1–4 are recorded. Phases 1 and 2 can be planned now; Phase 7 cannot be scheduled until Phase 0 passes.*
