# Architecture Research: v3.0 SSH & SFTP

**Domain:** macOS terminal app (Go daemon + Wails GUI) gaining SSH sessions, a two-pane SFTP browser, a synced connection catalog and Keychain credentials
**Researched:** 2026-12-28
**Confidence:** HIGH for repo integration points (read in code). MEDIUM/LOW for OpenSSH, Keychain and iCloud runtime behavior; each such claim is listed under "Spikes".

Confidence legend: **HIGH** read in this repo or an Apple/system file. **MEDIUM** official doc plus inference, or strong prior. **LOW** unverified; prove before planning on it.

---

## 0. Findings that change the brief

1. **There is no separate daemon binary (HIGH).** The launchd agent runs `<app executable> daemon` (`internal/daemon/launchd.go:87-104`); GUI, daemon and CLI are one Mach-O. `scripts/sign-bundle.sh:77-78` signs it with `build/entitlements.plist`, so any entitlement added there applies to the daemon and to every helper mode too. The provisioning-profile slot is already noted at `sign-bundle.sh:71-73`. The risk is not "daemon lacks entitlements" but "a bad profile stops the GUI and the daemon from launching at all".
2. **`app.go` deletes every exited session (HIGH).** `checkExits` (`app.go:1127-1152`) kills any session whose state is `stopped`; the frontend does the same on restore (`App.tsx:419-423`) and closes the tab on `session:exit` (`App.tsx:488-497`); the daemon drops the share 10 s after exit (`api.go:529-545`). Do not fight these four paths. **Keep the PTY process alive across link drops** with a small supervisor (Pattern 1).
3. **An old daemon would turn "SSH to prod" into a local shell (HIGH).** `CreateRequest` (`types.go:18-25`) is decoded leniently, so a daemon kept running after an upgrade ("Not Now") ignores an unknown `connectionId` field and spawns a local zsh under the server's name. Use a **new route** (`POST /ssh-sessions`), which an old daemon 404s, and gate in `app.go` as `OpenRemotePort` does (`app.go:1805-1815`).
4. **Three existing terminal features are unsafe on SSH output (HIGH).** Path click opens **local** files named in session output (`relay/pathclick.go:57-100`), OSC 7 from the remote host feeds its relative-path resolution (`relay/cwd.go`), and the localhost-port grant proxies **this Mac's** ports that the session printed (`relay/portprinted.go:21`, `webserver/portproxy.go:110-113`). A remote server controls all of that text. All three must be off for SSH hubs.

---

## 1. Standard Architecture

### System overview

```
┌──────────────────────────── Mac app only ────────────────────────────┐
│ React: Connections list, editor, SFTP tab, built-in editor, prompts  │
│        │ Wails bindings (no HTTP route anywhere)                     │
│ GUI process: catalog (only writer), iCloud sync, Keychain writes,    │
│              SFTP clients, transfers, edit watcher, prompt socket    │
│        │ spawns: /usr/bin/ssh -s host sftp  (stdin/stdout pipes)     │
└────────┼─────────────────────────────────────────────────────────────┘
         │ unix socket: POST /ssh-sessions {connectionId}
┌────────▼─────────────── daemon (launchd, may have no GUI) ───────────┐
│ SessionEngine ── PTY ── `portty ssh-run <id>` ── /usr/bin/ssh        │
│      │ Hub (history, offsets, viewers, share)        │ askpass       │
│      ▲ PUT /sessions/{id}/link (socket only)         ▼               │
│                                        `portty` in askpass mode      │
└──────────────────────────────────────────────────────────────────────┘
   reads (never writes): catalog file, Keychain items
   viewers (app, browser, iPhone, peers, CLI attach): unchanged relay
```

### Process ownership

| Concern | Owner | Why |
|---------|-------|-----|
| SSH terminal process | daemon (PTY) running `ssh-run` | Survives GUI quit, shareable, handoff unchanged |
| Secret **read** for SSH | `ssh-run` / askpass child, directly from Keychain | Same signed executable; secrets never cross the socket or HTTP; reconnect works with no GUI |
| Secret **write** | GUI | Only the Mac app edits connections |
| Catalog file | GUI writes; `ssh-run` reads | One writer, no daemon catalog API to leak |
| iCloud sync | GUI | Needs a run loop and notifications; catalog only changes there. No GUI means no sync until it opens, which is acceptable |
| SFTP connection, transfers, local pane | GUI | Makes "Mac app only" structural; local file access prompts attribute to the app. Window hidden in the menu bar keeps it running (`app.go:1004`) |

---

## 2. Integration points

### 2.1 SSH sessions: system ssh in the existing PTY

The assumption holds, with the supervisor added. Checked against the code:

| Area | Finding | Change |
|------|---------|--------|
| Spawn path | `spawnCommand` is fixed to `/bin/zsh -l` (`engine.go:197-198`); "callers never supply process arguments" (`engine.go:207-208`). `pty.CreateRequest` already takes any CLI/Args (`pty/native.go:34`). | Factor the body of `CreateSession` (`engine.go:206-275`) into `spawn(...)`; add `CreateSSHSession(connectionID, ...)` spawning `cliExecutable()` (`clilink.go`, not the symlink) with `ssh-run <id>`. Daemon validates only the ID's shape, so the fixed-argv rule survives. `zshEnv` is already skipped for non-zsh (`engine.go:229`). Pass an empty `WorkDir` to the session record (`engine.go:259-271` would otherwise store the home dir). |
| Entry point | `main.go` routes by `launchMode` (`main.go:89`); unknown words are errors. | Add `ssh-run` beside `daemon` (before `EnsureDaemon`). Add an **env-var check for askpass mode before `launchMode`**: ssh calls `SSH_ASKPASS` with only the prompt as argv. `ParseGUIPids` already ignores processes with other args (`updater/installer.go:356`), so the installer will not signal them. |
| Exit watcher / Reconnect | See finding 2. | `ssh-run` loop: run ssh; exit status other than 255 means the remote shell ended, so exit with it and the tab closes like any shell tab. On 255 or death by signal: reset terminal modes (leave alt screen, mouse, bracketed paste, show cursor; never RIS or clear), print "Connection lost. Press Return to reconnect.", flush pending input, report `link=down`, wait for Return. **No change to `watchSessionExit`, `checkExits`, share grace or tab removal.** A first-connect failure lands in the same state with ssh's own error on screen. |
| History ring / offsets | Hub reads one PTY for its whole life (`relay/hub.go:719`). | Nothing. Same hub, same ring, same resume offsets, same share across reconnects. |
| Handoff | `hsSession` carries ID, name, workDir, CLI, pid, hub state (`handoff.go:203-208`); the PTY fds move (`handoff.go:675-685`); ssh stays a child of the supervisor. | Works as is. Add gob fields `ConnID`, `LinkDown` (additive) and set them in `importSession` (`engine.go:345`, call at `handoff.go:986`), or the upgraded daemon re-enables path click on an SSH hub. A running supervisor is the **old** binary; its askpass children are the **new** one, so the askpass env contract and catalog schema must stay backward compatible. |
| Naming / status | Name is `shell N` (`App.tsx:585`); status is running/exited/errored (`engine.go:477-486`). | Name = connection label. Add `ConnectionID`, `Link` to `SessionInfo` (`types.go:4-16`) and **copy them in `ListSessionsChecked`** (`app.go:1175-1192` copies field by field and silently drops new ones). State stays `running` while the link is down. |
| Reconnect button | Meta frames already carry per-hub facts (`relay/protocol.go:101-118`). | Add `Link` to `MetaPayload`; broadcast on change and include in the replay meta for late joiners. The button in `TerminalPanel` sends `\r` as ordinary input. It therefore works in the app, browser, iPhone, peer proxy and `portty attach` with **no new remote endpoint**. |
| Link detection | ssh default `ServerAliveInterval` is 0, so a dead link after sleep can hang for minutes. | Pass `ServerAliveInterval=15`, `ServerAliveCountMax=3` unless `ssh -G` shows the user already set one. |
| Host keys | Native prompt and changed-key refusal already appear in the terminal. | Pass `-o StrictHostKeyChecking=ask` so a user config of `no` cannot silence the warning. |
| `SSH_AUTH_SOCK` | The system agent publishes it via `SecureSocketWithKey` (`/System/Library/LaunchAgents/com.openssh.ssh-agent.plist`), and `launchctl getenv SSH_AUTH_SOCK` is non-empty in this user's session (HIGH). A detached fallback daemon or one started from an SSH login can inherit nothing or a dead forwarded socket (MEDIUM). | `ssh-run`: if unset or not a live socket, take `launchctl getenv SSH_AUTH_SOCK`. 1Password-style `IdentityAgent` in ssh config needs nothing. Agent variables exported only in `.zshrc` will not be seen; document it. |
| Locale / PATH | launchd env has no `LANG`; macOS ssh sends `LANG LC_*`. PATH is augmented with Homebrew only (`daemon/path.go`), which `ProxyCommand` inherits. | Set `LANG=en_US.UTF-8` if unset. Do not wrap ssh in a login shell unless a real `ProxyCommand` needs it. |

**Native `x/crypto/ssh` instead.** The TCP socket could be passed to a new daemon, but cipher state, sequence numbers and channels cannot, so every app upgrade would drop every SSH session, breaking the validated UPGR requirement (`handoff.go:5-19`). A per-session helper process would fix that and is the same supervisor with ssh reimplemented inside it, plus `ssh_config`, `ProxyJump`, `known_hosts`, agent and FIDO keys. Use system ssh. Add `golang.org/x/crypto` directly only for the in-memory key agent (option B, below).

### 2.2 Credentials and Keychain

New `internal/secrets` (cgo `SecItem`, same pattern as the existing `.m` bridges); never the `security` CLI (secret in argv).

- **Local items:** file-based login keychain. Needs no entitlement, works in unsigned builds. This is the baseline.
- **Synced items:** `kSecAttrSynchronizable` forces the data protection keychain, which needs entitlements authorized by an embedded provisioning profile and is only available in a user login context ([TN3137](https://developer.apple.com/documentation/technotes/tn3137-on-mac-keychains), HIGH). The daemon here is a gui-domain LaunchAgent, which should count as user context (MEDIUM, spike). Use accessibility **after first unlock**, or reconnect from the iPhone fails while the office Mac is locked.
- Every Keychain error falls back to a terminal prompt. Tests use a fake; no test touches the real keychain.
- **Bind each secret to its target.** Store `user@host:port` with the item and release it only if the connection still resolves to that target. Otherwise a synced catalog edit redirects a stored password to another server.
- **Passwords and passphrases (option A):** set `SSH_ASKPASS` + `SSH_ASKPASS_REQUIRE=force` only when a secret is stored for the connection.
- **Private keys too (option B):** `ssh-run` (and the GUI for SFTP) serves the stored key from an in-process `x/crypto/ssh/agent` keyring on a socket in a 0700 directory and passes `-o IdentityAgent=`. The key is never written to disk and never added to the user's own agent.

### 2.3 How prompts reach the user

| Case | Path |
|------|------|
| Terminal, nothing saved | No askpass. ssh prompts in the PTY: password, 2FA, host key. No new UI, identical on every viewer. |
| Terminal, secret saved | Askpass answers **only** an exact `user@host's password:` or `Enter passphrase for key '...'` for this connection, once per ssh run. Everything else (2FA, host key, jump host, wrong-password retry) is read from `/dev/tty` with echo off (`x/term`), so it also appears in the terminal. |
| SFTP (no TTY) | Askpass with `force` connects to a 0600 socket the GUI owns; Wails event opens a dialog; the reply returns on the socket. Host key change shows ssh's own text. |

Remote viewing: a prompt in the PTY is answered by whoever has write access, over the existing tailnet TLS, and is not echoed into history. SFTP prompts never leave the Mac. A remote Return on a down link reauthenticates with the saved secret; that viewer already had a live shell on that server, but it is a user-visible decision to confirm in requirements.

Keyboard-interactive prompt text is server-controlled. OpenSSH 8.5+ prefixes it with `(user@host)`, so match anchored patterns only and never substring "password" (MEDIUM; spike that the prefix is present under `force`).

### 2.4 Trust boundaries

Guarantee by construction, then test it:

1. **SFTP, catalog, secrets: Wails bindings only.** No daemon, relay or share-server route exists, so peers and browsers have nothing to call. The web bundle is the same React app, so also hide the UI when `mode === 'web'`.
2. **Exactly two new daemon routes**, both on the unix-socket mux (`api.go:232-278`): `POST /ssh-sessions`, `PUT /sessions/{id}/link`. Never add them to `RelayHandler` (`api.go:339-342`, `relay_remote_files.go:28-37`, reachable by browser pages per `api.go:260`) or `webserver.setupRoutes` (`webserver/server.go:544+`). Both are writes, so `freezeGate` (`api.go:191-204`) covers them without edits.
3. **Tests:** request every new path against the relay handler and the share server and expect 404; fail if `internal/webserver`, `internal/relay` or `internal/daemon` imports the sftp, secrets or catalog packages (`go list -deps`).
4. **No binding returns a secret.** `SetSecret`, `HasSecret`, `DeleteSecret` only. SFTP previews put hostile server bytes into a webview that holds bindings; reuse the existing sanitizers.
5. **SSH hubs:** a flag that makes `PathClick` and `PortPrinted` return false and leaves the `pathClick` meta bit off.
6. **Argv injection:** the catalog arrives from iCloud. Validate host and user against a strict character set, reject a leading `-`, pass `-l` and `-p` separately, and keep `ProxyCommand` or raw options out of the schema.
7. **Sharing an SSH tab gives the viewer a shell on a third machine.** Say so in the share popover.

### 2.5 SFTP transport

Run `ssh -s <host> sftp` with `ForwardAgent=no`, `ClearAllForwardings=yes`, `RemoteCommand=none`, `RequestTTY=no`, `PermitLocalCommand=no`, and feed the pipes to `github.com/pkg/sftp` `NewClientPipe` (new dependency). Terminal and SFTP then share one auth, config and known-hosts path. A second 2FA prompt for SFTP is expected; `ControlMaster` reuse can wait.

### 2.6 Porting from AgentHub (`~/dev/agenthub`)

| Source | Verdict |
|--------|---------|
| `internal/files/handler.go`, `write.go`, `sandbox.go` | **Do not port.** They are an HTTP surface over a sandboxed session workdir; there is no HTTP here and the local pane is not sandboxed. Reuse only the ideas: `FileEntry` shape (`types.go`), 10,000-entry cap, conflict check before save. |
| `lib/filesApi.ts` | Replace. Keep the client interface and `FileEntry`; back it with Wails bindings. Drop caps, URLs, 403/405 peer logic. Fix `mode` (Go sends a string, TS declares number) and add numeric `perm` for chmod. |
| `lib/useFilesWrite.ts` | Port the save-state and conflict logic; drop expired/peer-outdated arms. |
| `FileBrowserTab.tsx` (1486 lines) | **Split, do not copy.** Extract one `FilePane({fs})` and mount it twice. Drop `useFilesCapability`, the takeover screens, web-sharing and join-code paths, `DownloadButton`. |
| `FileBrowser/FileListPane`, `FileRow`, `BreadcrumbBar`, `StatusLine`, `InlineNameInput`, `sortEntries`, delete/collision/conflict/unsaved modals, `UploadQueuePanel` (becomes transfer queue) | Port and restyle to Portty CSS (light/dark only). Rename `agenthub.*` storage keys (brand gate). |
| `FileBrowser/*Preview`, `PreviewPane` | Drop; Portty's preview tabs replace them. |
| `components/Editor.tsx` (270 lines, CodeMirror 6), `EditorHeader`, `SaveIndicator`, `lib/languageFor.ts` | Port. Re-adds CodeMirror packages that Portty does not have. |

Backend: one Go interface (`List, Stat, Open, Create, Mkdir, Rename, Remove, Chmod`) with two implementations, local `os` and `pkg/sftp`; a transfer is a copy between two of them. Local delete goes to the Trash (`trash_darwin.go:23`).

**Preview tabs:** no daemon involvement. A binding returns bytes (cap `PreviewMaxBytes`, 20 MB) and the MIME from `previewfile.MIME`; the frontend builds the Blob and feeds `previewStore.handle(sftpTabId, start)` then `complete` (`lib/previewStore.ts`, `lib/previewAssembler.ts:21-25`). Tab insertion, limits and URL release come from `handlePreview` (`App.tsx:670`) and `removeTabState` (`App.tsx:637`). Only the "run portty open again" copy in `PreviewPanel.tsx` needs an SFTP variant.

**Open in Mac editor:** download into a private temp dir, launch with `open -t` (or a chosen editor), **never plain `open`**: a remote `.command` or `.terminal` file would execute. Poll mtime and size by path (catches atomic-rename saves; no watcher dependency), compare the remote mtime/size with the download's before uploading, upload to a temp name then rename, keep the mode. Reject remote names containing `/` or `..` in recursive transfers.

### 2.7 Catalog and sync

Location: `~/Library/Application Support/portty/connections.json` (next to `settings.json`, `engine.go:58-91`), 0600, temp-file-plus-rename like `refreshZshShim`.

```json
{ "schemaVersion": 1, "connections": {
  "<uuid>": { "label": "", "host": "", "port": 22, "user": "",
    "identityFile": "", "jumpHost": "", "remotePath": "",
    "secretKind": "none|password|key", "syncSecret": false,
    "updatedAt": "RFC3339", "deletedAt": null } } }
```

- `host` may be an `~/.ssh/config` alias. Whether a secret exists is asked of the Keychain, never stored.
- Merge: per record, newest `updatedAt` wins. Deletion is a tombstone, kept permanently (tiny), so an offline Mac cannot resurrect it.
- Preserve unknown fields on rewrite; never rewrite a file with a higher `schemaVersion`.
- Transport: `NSUbiquitousKeyValueStore`, **one key per record**, which fits its 1 MB / 1024-key limits; CloudKit is unnecessary. The local file is the source of truth; turning sync off stops mirroring and deletes nothing.
- Without the entitlement KVS fails silently: check the entitlement at runtime and disable the toggle with a reason.
- On a tombstone, delete that Mac's local secret. Deleting a synced secret propagates by iCloud Keychain.
- On an iCloud account change, never wipe the local file.

---

## 3. New vs modified

| New | Responsibility |
|-----|----------------|
| `internal/catalog` | schema, validation, atomic store, merge (pure, unit-testable) |
| `internal/secrets` | Keychain bridge behind an interface |
| `internal/sshrun` (+ `cmd_ssh.go`) | supervisor loop, argv/env building (shared with SFTP), askpass, key agent |
| `internal/sftpfs` | pipe client, local/remote FS, transfers, edit watcher |
| iCloud bridge (GUI only, `.m`) | KVS read/write/notify |
| `app_ssh.go`, `app_sftp.go`, `app_catalog.go` | Wails bindings, prompt socket |
| Frontend: `ConnectionsSection`, `ConnectionEditor`, `SftpTab`, `FilePane`, `TransferQueue`, `EditorTab`, `PromptDialog` | UI |

| Modified | Change |
|----------|--------|
| `daemon/engine.go`, `api.go`, `types.go`, `client.go` | `CreateSSHSession`, two routes, `APIVersion` 6 (`types.go:64`) |
| `daemon/handoff.go` | `ConnID`, `LinkDown` in `hsSession` |
| `relay/hub.go`, `protocol.go`, `pathclick.go`, `portprinted.go`, `handoff_state.go` as needed | link meta; SSH flag |
| `main.go` | `ssh-run`, askpass mode |
| `app.go` | new fields in the copy (`:1175-1192`), API gate, transfer guard on `QuitAll` (`:1026`), `onTerminate` (`:966`) and update install |
| `TabBar.tsx` (`Tab.type`, line 25) | add `sftp`, `editor`. **SSH tabs stay untyped terminal tabs**, so they inherit restore, sidebar, share and close behavior |
| `App.tsx:1501` | exclude new tab types from the terminal map |
| `Sidebar.tsx`, `TerminalPanel.tsx` | Connections group (app only), Reconnect banner |
| `build/entitlements.plist`, `sign-bundle.sh:71-78`, `verify-bundle.sh:104-109`, `release.yml`, Info.plist local-network string | sync phase only |
| `TESTING.md` | per standing convention |

`NewSessionModal.tsx` can stay as is; "new SSH tab" starts from the connection list.

---

## 4. Patterns to follow

**Pattern 1: supervisor owns the link, daemon owns the terminal.** A process that outlives ssh turns reconnect into ordinary terminal I/O. Cost: one Go process per SSH tab (tens of MB). Trade-off accepted against rewriting exit handling in three layers.

**Pattern 2: pass identifiers, not commands or secrets.** The socket and iCloud carry a connection ID; the process that needs argv or a password resolves it locally.

**Pattern 3: absent capability is the default state.** Sync features probe their entitlement and disable themselves; local storage never depends on them.

## 5. Anti-patterns to avoid

- **Marking the session stopped on link loss** and special-casing `checkExits`, restore and share grace: four places that must agree, plus a PTY swap under a live hub.
- **Daemon-side SFTP or catalog endpoints "for later"**: every one is a new thing to keep off the share server.
- **Temp files for private keys**, or `ssh-add` into the user's agent.
- **Integration tests that reach real state.** ssh resolves `~` from the password database, not `$HOME`: tests need `-F /dev/null`, a temp `UserKnownHostsFile`, `IdentityAgent=none`, against an in-process loopback server.

---

## 6. Suggested build order

1. **Signing and iCloud spike** (first, because it can change scope and needs owner actions in the Apple portal): profile embedded, designated requirement unchanged, GUI + launchd daemon + `ssh-run`/askpass all launch, synced item readable from each, KVS round trip. Blocks only phase 7.
2. **Catalog and local secrets**: `catalog` (with IDs and tombstones from day one), `secrets` local backend, connection list and editor, `~/.ssh/config` aliases.
3. **SSH terminal**: `sshrun`, askpass, new route and API gate, SSH hub flag, handoff fields. Needs 2. Verify upgrade handoff with a live SSH tab here.
4. **Dropped link and Reconnect**: link meta, banner on all viewers, keepalives, terminal reset. Needs 3. May merge with 3.
5. **SFTP browse and manage**: `sftpfs`, prompt socket and dialog, two panes, ops, chmod. Needs 2 and the argv builder from 3.
6. **Transfers, then files**: queue, preview, built-in editor, Mac editor with upload on save. Needs 5.
7. **iCloud sync**: catalog mirror, synced secrets, then entitlements and release pipeline. Needs 1 and 2.

Option B (stored private keys) fits in 3 or as a small follow-up; it does not move other work.

## 7. Spikes and open questions

| Question | Confidence now | Phase |
|----------|----------------|-------|
| Developer ID profile + data protection keychain works from the launchd daemon's children; a detached daemon started over SSH degrades to prompting | MEDIUM | 1 |
| Restricted entitlements do not break the `bin/portty` symlink, the copied installer process or the updater's signature checks | LOW | 1 |
| Askpass child can open `/dev/tty`; exact prompt strings (alias vs resolved host) and `(user@host)` prefix under `force` | MEDIUM | 3 |
| Does exit 255 cover every link-loss case on macOS's OpenSSH 10.x | MEDIUM | 3 |
| macOS Local Network permission for LAN hosts reached from a daemon session (an unattended Mac cannot click Allow) | LOW | 3, VM |
| Remote OSC 52 clipboard writes reach the viewer's clipboard: same as any shell today, but now from third-party servers | open decision | 3 |

## Sources

- Repo at branch `gsd/v3.0-ssh-sftp`; AgentHub checkout at `~/dev/agenthub` (file:line above).
- [TN3137: On Mac keychain APIs and implementations](https://developer.apple.com/documentation/technotes/tn3137-on-mac-keychains) (HIGH).
- `/System/Library/LaunchAgents/com.openssh.ssh-agent.plist` (HIGH).
- OpenSSH askpass behavior: [release notes](https://www.openssh.com/releasenotes.html), [mindrot bug 3224](https://lists.mindrot.org/pipermail/openssh-bugs/2020-November/022096.html) (MEDIUM, search summaries only).
- `NSUbiquitousKeyValueStore` limits and `pkg/sftp` API: prior knowledge, not re-checked (MEDIUM).

---
*Architecture research for: SSH terminals, SFTP, synced catalog, Keychain credentials*
*Researched: 2026-12-28*
