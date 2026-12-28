# Pitfalls Research

**Domain:** Adding SSH terminals, two-pane SFTP, a synced connection catalog and Keychain credentials to an existing macOS Go daemon + Wails v2 app (milestone v3.0)
**Researched:** 2026-12-28
**Confidence:** MEDIUM overall

Tags: **[H]** Apple or OpenSSH documentation or source, or read in this repo. **[M]** established practice or consistent third-party reports. **[L]** inference; prove it in a spike. Tags were assigned by judgement; the GSD `classify-confidence` and research-cache seams were not run.

Nothing here was tested on a running build. No Keychain, `~/.ssh`, iCloud data or remote host was touched.

---

## Read This First: Facts That Change the Plan

1. **The desktop app has no script CSP.** `frontend/index.html` sets only `frame-src blob:; child-src blob:; worker-src 'self'`, on purpose, so Wails' injected scripts keep working. The strict `default-src 'none'` policy (`internal/webserver/csp_mw.go`) covers only pages served to browsers. Any script injection in SFTP preview, editor or file list in the Mac app reaches every Wails binding, which means full control of the Mac. [H, read in repo]
2. **A restricted entitlement without a matching profile gets the app killed at launch, and every current release gate still passes.** `verify-bundle.sh`, notarization, `spctl`, `updater.Verify` and `VerifyApp` check signatures and notarization, not profile authorization. [H for the profile rule, TN3125; M that all gates pass]
3. **Keychain sync forces the profile.** Synchronizable items live only in the data protection keychain, whose access groups come from entitlements that "must be authorized by a provisioning profile" (TN3137). [H]
4. **Developer ID does support the capabilities** (Keychain sharing, iCloud key-value storage, CloudKit) per Apple's capability table. But the `NSUbiquitousKeyValueStore` reference page says "you must distribute your app through the App Store or Mac App Store". These conflict. **Spike before designing sync on it.** [H that both statements exist]
5. **SSH sessions survive app updates only if `ssh` is a child process on a PTY.** The handoff passes PTY file descriptors (`internal/daemon/handoff.go`). The crypto state of an in-process Go SSH client cannot be passed, so every update would drop every SSH tab. Use `/usr/bin/ssh` for terminals. [H for the handoff, L that no workaround exists]

---

## Critical Pitfalls

### Pitfall 1: Signing change kills the app at launch

**What goes wrong:**
`keychain-access-groups` or an iCloud entitlement is added to `build/entitlements.plist` without `Contents/embedded.provisionprofile`, or the profile does not list that entitlement, team, bundle ID or signing certificate. The kernel (AMFI) kills the process. The GUI, the daemon (same main executable), the LaunchAgent and `portty` on the PATH all die together.

**Why it happens:**
`codesign` accepts any entitlement. Notarization and Gatekeeper do not check the profile. CI never executes the signed build.

**How to avoid:**
- Create a Developer ID profile for `app.portty.Portty`. In `scripts/sign-bundle.sh` (the R-3 comment at line 71 already marks the spot) copy it to `Contents/embedded.provisionprofile` **before** signing, so it is sealed. The profile has no private key and can be committed.
- `codesign` does not add what Xcode adds. The plist needs `com.apple.application-identifier` (`S2K7P43927.app.portty.Portty`), `com.apple.developer.team-identifier`, `keychain-access-groups` with the team prefix, and the iCloud entitlement if used.
- **Add a launch gate to `release.yml` and `build.sh --sign`:** after signing, execute `Portty.app/Contents/MacOS/Portty --version`, once directly and once through a symlink, and fail on a kill. This is the cheapest check that catches the whole class.
- Extend `verify-bundle.sh --signed`: profile present, every restricted entitlement is in the profile's allowlist, `ProvisionsAllDevices` true, expiry far in the future, signing certificate listed in `DeveloperCertificates`.
- Keep entitlements off dev, ad-hoc and `vmpreview` builds. Ad-hoc signing cannot use the profile. Those builds take an explicit "no sync" keychain path, not a silent fallback from `errSecMissingEntitlement` (-34018).
- Request T558S9Q5B3 (persistent content capture) would go into the **same** profile. If Apple grants it, regenerate one profile holding both.

**Profile expiry and rotation:** Developer ID profiles are long-lived (18 years for those made after Feb 2017) but are evaluated **at every launch**; an expired one stops the app launching. A profile is also tied to specific certificates, so renewing the Developer ID certificate (which leaves the designated requirement unchanged) needs a new profile in the same release. [H for launch-time evaluation and the certificate list; M for 18 years]

**Effect on the updater and TCC:**
- Self-update: the installer runs from a copy of the *old* bundle and rolls back if the new GUI or daemon is not healthy (`installer.go`, `rollback("open"|"gui-exited"|"health")`), so a killed build should recover [M]. A drag install or the DMG mover has **no** rollback.
- Screen Recording and Accessibility: grants follow the designated requirement, which entitlements do not change and which `verify-bundle.sh` pins. They should survive [M]. Never edit `DESIGNATED_REQUIREMENT` or the bundle ID to make signing work.

**Warning signs:** `zsh: killed` / exit 137; Console shows AMFI "No matching profile found" (-413); update reports "didn't take"; daemon restart loop.

**Phase to address:** Phase 1 (signing spike), before any code depends on it. Acceptance: VM upgrade from v2.1.0 with TCC granted and live sessions to the entitled build; grants and sessions intact; a deliberately broken profile rolls back.

---

### Pitfall 2: Synced catalog becomes command execution, or steals a saved password

**What goes wrong:**
- A host or user value starting with `-` is parsed as an ssh option (`-oProxyCommand=...` runs a local shell command). Shell metacharacters in a host or user reach `ProxyCommand` / `Match exec` in the user's own `~/.ssh/config` through `%h` / `%r` (the CVE-2023-51385 class; ssh does no quoting).
- A catalog record that can carry free-form options, `ProxyCommand` or `LocalCommand` turns anyone who can write the iCloud data (or a merge bug) into code execution on the other Mac.
- A synced edit changes only the **hostname** of a connection. The password is looked up by connection ID, so Portty hands it to the new host.

**Why it happens:**
The catalog is treated as the user's own trusted input. After sync it is remote input.

**How to avoid:**
- Structured fields only: label, host, user, port, jump host, identity file path, auth method. **No "extra options" field.** Power users have `~/.ssh/config`, which is never synced.
- Validate on save **and again at spawn** (records arrive by sync): host and user match a strict allowlist, no leading `-`, port is an integer. Apply to jump hosts too.
- Build argv as a slice, no shell: `/usr/bin/ssh -p N -l user ... -- host`. The `--` matters: ssh otherwise keeps parsing options after the destination. Use the absolute path, because `AugmentServicePath` puts Homebrew first.
- Bind each saved credential to `(user, host, port, jump)`. If the record no longer matches, do not send it; ask the user to re-confirm.

**Warning signs:** `fmt.Sprintf` or `sh -c` near ssh; a catalog schema with a string-array field; Keychain account keyed only by UUID.

**Phase to address:** Catalog/SSH engine phase. Table tests with `-oProxyCommand=x`, `a;b`, `$(x)`, `u@h`, newline; a test that a changed host blocks credential use.

---

### Pitfall 3: Secrets leak between Keychain and ssh

**What goes wrong:**
- Password put in argv (`sshpass`) or env: visible to other same-user processes, inherited by `ProxyCommand` children, and copied into the takeover daemon's env.
- Password "typed" into the PTY when output matches `password:`. The remote server controls that text, and it lands in a shared terminal.
- A daemon socket route such as `GET /credential` lets any same-user process (including a program in a Portty shell) read secrets, bypassing Keychain access control.
- The askpass helper answers **every** prompt with the saved secret. With `ProxyJump` the target's password goes to the jump host; a wrong saved password is retried until a corporate account locks out.
- `SSH_ASKPASS` points at Portty, ssh passes the prompt as argv[1], and `main.go` treats an unknown first argument as a usage error (exit 2) or, worse, a launch starts the GUI.

**How to avoid:**
- Daemon reads the Keychain; no API ever returns a secret. The UI sends a secret in once to save it. No "reveal password" (a desktop-share viewer would see it).
- Askpass = the Portty binary, detected by an env marker **before** normal dispatch. The env carries only a one-time random token, never a secret. It asks the daemon over the 0600 unix socket; the daemon checks the token and that the peer's parent is the ssh pid it spawned (`fdpass.PeerPID` exists).
- Match prompts exactly and anchored (`user@host's password:`, `Enter passphrase for key '...':`), each answered **once** per spawn. Keyboard-interactive prompts are server text; OpenSSH prefixes them with `(user@host) `, so never match them as a key passphrase.
- With `SSH_ASKPASS_REQUIRE=force`, ssh does not fall back to the terminal, and host-key questions also go to askpass. The helper needs a path for unknown prompts (ask the user on `/dev/tty` or in the GUI). **Never auto-answer yes.** Set askpass only when a saved credential exists; otherwise let ssh prompt in the terminal.
- **Private keys saved in the Keychain:** do not write temp key files and do not `ssh-add` into the user's agent. Serve the key from a short-lived in-process agent (`x/crypto/ssh/agent`) on a private socket given as `-o IdentityAgent=`, closed after authentication.
- Do not log argv env, bridge arguments or prompts. Check the Wails log level does not print bound-method arguments.

**Warning signs:** `ps eww` on the ssh child shows a secret; grep of `daemon.log` for the test password hits; a secret-returning method in `wailsjs/go`.

**Phase to address:** Spike askpass prompt handling early in the SSH phase; credentials phase enforces the rest.

---

### Pitfall 4: Host keys weakened or bypassed

**What goes wrong:**
`StrictHostKeyChecking=no` added to make SFTP or tests work (no tty to answer the question); a user's `~/.ssh/config` already sets `no` or `UserKnownHostsFile /dev/null`, silently breaking the promise "always warns when a host key changes"; a one-click "remove old key and reconnect" button.

**How to avoid:**
- Always pass `-o StrictHostKeyChecking=ask` (command line beats config).
- Decide explicitly what to do when the config discards known_hosts: warn on the connection.
- SFTP has no terminal: the first-connect fingerprint needs its own GUI dialog through askpass.
- Changed key: hard stop, show both facts and the file and line. Editing `known_hosts` stays a manual act.
- Never write `known_hosts` yourself; let ssh do it.

**Warning signs:** `StrictHostKeyChecking=no` or `accept-new` anywhere in source; SFTP to a new host succeeds with no dialog.

**Phase to address:** SSH terminal phase (terminal), SFTP phase (dialog).

---

### Pitfall 5: Remote server output drives features that act on the local Mac

**What goes wrong:**
An SSH tab looks like any session to the hub, but its output now comes from another machine:
- **Path click** (`relay/pathclick.go`) previews `/...` or `~/...` from the **local** disk if the session printed it. A hostile server, or a shared viewer of an SSH tab who types into the *remote* shell, can print a local path, click it, and read local images, PDF, SVG or Markdown.
- **Port links** (`relay/portprinted.go`, peer port proxy): `http://localhost:3000` printed by the server grants access to port 3000 on the **host Mac**.
- **OSC 7** with an empty or `localhost` host is accepted as a local directory (the code says the host check "is not a security boundary").
- **OSC 52 read:** `ClipboardAddon` is on by default and its stock provider answers `?` with `navigator.clipboard.readText()`, typed back into the session. Replays strip this query (`hub.go`); live output does not appear to. A server could read a viewer's clipboard. [M: from upstream addon source; WKWebView/browser permission prompts may block it, test it]

**How to avoid:**
- Give sessions a `kind` (local/ssh). For ssh, refuse path click and port grant **in the host code**, not only the UI, and do not record OSC 7.
- Pass the addon a provider whose `readText` returns `''` (for all sessions; writes still work).
- Carry `kind` through the handoff struct. An older daemon after a rollback drops unknown gob fields and would treat the tab as local; the default for an unknown kind should be safe.

**Warning signs:** Cmd-click in an SSH tab opens a preview.

**Phase to address:** SSH terminal phase, same plan that creates the session type. One negative test per feature.

---

### Pitfall 6: "Reconnect" fights the existing session lifecycle

**What goes wrong:**
Today an exited process means a finished session: `watchSessionExit` marks it stopped, the share is removed after a 10 s grace (`sessionOnExit`), `handoffEntries` **drops stopped sessions**, and the hub reads one PTY for its whole life. Built naively, a dropped link cuts off remote viewers, loses the Reconnect button and history at the next update, or creates a new tab instead.
Also: the dead remote program leaves alt screen, mouse reporting and bracketed paste on; the tab spews mouse codes.

**How to avoid:**
- Design a "disconnected" state: session ID, hub, history and share stay; Reconnect attaches a new PTY to the same hub. Include it in the handoff (an fd-less session frame), or state plainly that updates discard disconnected tabs.
- Write a terminal-mode reset into the stream on disconnect.
- ssh exits 255 on connection errors; a clean `exit` closes the tab as a shell does.
- Reconnect is idempotent (two viewers clicking must spawn one ssh). Decide whether remote viewers may trigger it, since it uses a stored credential.

**Warning signs:** a disconnected tab vanishes after 10 s for browser viewers; two ssh processes after a double click.

**Phase to address:** SSH terminal phase; this is its largest design item.

---

### Pitfall 7: Keychain unavailable on the unattended, locked Mac

**What goes wrong:**
The office Mac is usually locked. Items with the default accessibility (`WhenUnlocked`) fail with `errSecInteractionNotAllowed`, so Reconnect from home fails. Code treats the error as "no password" and overwrites or deletes it. A file-based keychain item with a mismatched access list raises a modal prompt nobody can click, and the daemon blocks forever.

**How to avoid:**
- `AfterFirstUnlock` (`...ThisDeviceOnly` when not synced) for items the daemon reads.
- Daemon reads with UI disabled and a timeout; surface "Keychain is locked" distinctly; never write on a read error.
- The data protection keychain needs a user login context. Portty's LaunchAgent has one; a fallback daemon spawned by the CLI from an SSH login does not [H for the rule in TN3137, L for this codebase path]. Report that case, do not treat it as empty.
- Tests never touch the real keychain (follow the existing `testing.Testing()` refusal seams).

**Warning signs:** works at the desk, fails with the screen locked; a Keychain dialog after an update; -25308 in logs.

**Phase to address:** Credentials phase. VM row: lock the screen, reconnect from a browser.

---

### Pitfall 8: Sync and Keychain deletion spread data loss to every Mac

**What goes wrong:**
"Updating or deleting items using `kSecAttrSynchronizable` affects all copies" (Apple). So "turn sync off" implemented as delete-synced-then-add-local removes the password from the other Mac. A new or signed-out Mac uploads an empty catalog over the good one; an account change replaces local data; whole-file last-writer-wins drops edits; deleted connections come back. Queries without `kSecAttrSynchronizableAny` miss items and create duplicates.

**How to avoid:**
- The local catalog file is the source of truth; iCloud is a replica. Merge per record with `updatedAt` and tombstones. An empty or unavailable cloud never deletes local records.
- Turning sync off: copy to local first, keep the cloud copy by default, make removal a separate confirmed action naming "your other Macs". Same wording when deleting a synced connection.
- KVS limits are 1 MB and 1024 keys, stored unencrypted on disk: never put secrets there.
- Corporate Mac: iCloud or iCloud Keychain may be disabled, or signed into a corporate Apple Account, which would put personal hosts and keys into it. Opt-in per Mac, both off by default, and show "sync unavailable" without breaking local use. Sync success cannot be assumed or polled.

**Warning signs:** sync tests only cover two populated, online Macs.

**Phase to address:** iCloud sync phase, after local catalog and credentials are solid.

---

### Pitfall 9: Malicious or odd remote file names

**What goes wrong:**
- A server returns `../../.ssh/authorized_keys` or `a/b` as a name and recursive download writes outside the target (the CVE-2019-6111 class).
- **Wails bridge:** names are bytes; JSON turns non-UTF-8 bytes into U+FFFD, so rename or delete sends a different name back.
- Local APFS is case-insensitive and normalization-insensitive: `A`/`a` or NFC/NFD pairs silently overwrite each other on download.
- Control or bidirectional characters disguise a name in a confirm dialog.

**How to avoid:**
- Reject names that are empty, `.`, `..`, or contain `/` or NUL. Write under an `os.Root` for the destination (AgentHub's sandbox already uses it; go.mod is 1.26).
- Go keeps the listing; the frontend refers to entries by ID, never by sending names back. Display invalid bytes and controls escaped.
- Open download targets with `O_EXCL` and treat "exists" as a conflict prompt.
- Do not copy remote setuid/setgid bits. Set `com.apple.quarantine` on downloads (`updater.Quarantine` shows how).

**Warning signs:** `filepath.Join(dest, name)` with no check; a `name string` parameter on a delete binding.

**Phase to address:** SFTP core phase. Test against an in-process SFTP server that returns hostile names.

---

### Pitfall 10: Transfers corrupt or destroy files

**What goes wrong:**
- Writing straight to the destination leaves it truncated after sleep or a drop.
- SFTP rename fails when the target exists; "delete then rename" loses the file if the link drops between. `posix-rename@openssh.com` is an extension a server may lack.
- Temp-and-rename replaces a symlink with a regular file and loses mode, owner, group and hard links.
- `pkg/sftp` `UseConcurrentWrites` can leave holes after an error (its own documentation).
- Following symlinked directories during recursion loops forever or escapes the tree; a delete that `Stat`s instead of `Lstat`s removes the target's contents.
- Recursive delete stops at the first error, leaving half a tree. There is no remote Trash.

**How to avoid:**
- Both directions: transfer to `name.portty-part`, check size, then rename. Upload: resolve a symlink target with `RealPath` first, `Chmod` the temp to the original mode, use `PosixRename` when `HasExtension` says so; otherwise ask before a non-atomic replace. If the directory is not writable, ask before writing in place.
- Do not enable concurrent writes without truncating on error. No resume in v3.0.
- `Lstat` for delete and recursion; never descend into a symlinked directory; bound depth.
- Delete confirmation shows the count and full path; refuse `/` and the home directory; report what was and was not removed.

**Warning signs:** `.portty-part` leftovers never cleaned; target mode changes after an upload.

**Phase to address:** SFTP core phase.

---

### Pitfall 11: Hangs, lost transfers, lost edits

**What goes wrong:**
- After sleep or a Wi-Fi change the TCP link is half-open: the tab looks alive, transfers sit at 40% forever.
- Cancel does nothing: a Go context does not interrupt an `io.Copy` blocked on the pipe.
- A user's `ControlMaster`/`ControlPersist` leaves a background master that holds the pipes or hands Reconnect a dead connection. `RemoteCommand` or `RequestTTY` in their config breaks SFTP outright.
- **Update install kills work in progress.** `startInstaller` calls `a.onTerminate()`, which sets `quitting` and so bypasses the quit confirmation.

**How to avoid:**
- Terminal and SFTP: `-o ServerAliveInterval=15 -o ServerAliveCountMax=3 -o ConnectTimeout=15 -o ControlMaster=no -o ControlPath=none`.
- SFTP also: `-o ForwardAgent=no -o ClearAllForwardings=yes -o RemoteCommand=none -o RequestTTY=no -o PermitLocalCommand=no`, run as `ssh ... -s -- host sftp` wrapped by `sftp.NewClientPipe`, so config, keys and known_hosts behave exactly as in the terminal.
- Cancel closes the file or kills that ssh process. One ssh process per browser tab at least, so cancel does not take down other work.
- Install, Quit and tab close check for active transfers and unsaved edits and ask.

**Warning signs:** spinner after lid close and reopen; leftover `ssh` processes after closing tabs.

**Phase to address:** SSH terminal phase (keepalives), SFTP phase (cancel, quit/update gate).

---

### Pitfall 12: "Open in Mac editor" misses saves, loses edits, or runs the file

**What goes wrong:**
- **Running it:** `open file` uses the default handler. A remote `.command`, `.tool`, `.terminal` or app bundle **executes**.
- Many editors save by writing a new file and renaming over the old one; a watcher on the file or inode sees nothing afterwards.
- Truncate-then-write editors get an empty or partial file uploaded.
- The remote file changed since download; upload silently overwrites it.
- Upload fails (link dropped, app updated) and the temp copy is cleaned up. The edit is gone.

**How to avoid:**
- Always `open -a <chosen editor>` or `open -t`, never bare `open`; quarantine the copy.
- Poll the **path** (mtime, size, hash) every second or two and upload only after it is stable. This survives atomic saves and needs no watcher library.
- Record remote mtime and size at download; re-`Stat` before upload; on mismatch offer overwrite, save as copy, or cancel (SFTP mtime has 1 s resolution, hash small files).
- Keep working copies in a 0700 folder under Portty's Application Support (not `$TMPDIR`, which macOS purges), with a small manifest so a restarted app offers to upload. Delete only after a confirmed upload or an explicit discard; sweep old clean copies.
- Upload through Pitfall 10's atomic path.

**Warning signs:** tested only with TextEdit, or only with one save.

**Phase to address:** Preview/edit phase. Test vim, VS Code and TextEdit, two saves each, plus a save while offline.

---

### Pitfall 13: Untrusted remote files rendered in the Mac app

**What goes wrong:**
See fact 1: there is no script CSP to catch mistakes. Porting AgentHub's Markdown, text or image preview brings a second rendering pipeline; HTML or inline SVG injected into the DOM runs with Wails access.

**How to avoid:**
- Reuse Portty's pipeline only: `previewfile.MIME` on the downloaded bytes (content sniffing), `MarkdownPreview` (worker, time limit, DOMPurify allowlist, link confirmation), SVG and images only as `<img src=blob:>`, PDF in the existing iframe.
- Enforce `relay.PreviewMaxBytes` (20 MB) while reading with a `LimitReader`; do not trust the server's size. `previewfile.Open` takes a local path, so either download to the work folder first or factor out the checks.
- Text and code display as text nodes or a text editor component. No `dangerouslySetInnerHTML`, no HTML preview.
- Editor: refuse non-UTF-8 or NUL-containing files (saving would corrupt them); keep CRLF and the trailing newline.
- SFTP previews must not go through a session hub, which broadcasts to every shared viewer.
- A stricter desktop CSP would be a welcome extra, but test Wails bindings first [L].

**Warning signs:** `react-markdown`/`rehype-raw` or `innerHTML` appearing in the ported files.

**Phase to address:** Preview/edit phase, with a security review.

---

## Technical Debt Patterns

| Shortcut | Immediate Benefit | Long-term Cost | When Acceptable |
|----------|-------------------|----------------|-----------------|
| In-process Go SSH client for terminals | Easy prompts and reconnect | Updates drop sessions; `ssh_config` only partly reimplemented | Never for terminals |
| `StrictHostKeyChecking=no` | SFTP works without a dialog | Silent interception | Never |
| Store the whole catalog as one iCloud blob | Trivial sync | Lost edits and resurrected deletes | Never without per-record merge |
| Skip atomic replace | Less code | Truncated config files on servers | Never |
| No transfer resume | Much simpler | Large files restart | Fine for v3.0 |
| File-based keychain for local items, data protection for synced | Local works without profile | Two backends, migration, duplicate lookups | Only if the signing spike fails; otherwise one backend in release builds |

## Integration Gotchas

| Integration | Common Mistake | Correct Approach |
|-------------|----------------|------------------|
| SSH agent | Assuming the daemon sees what the user's shell sees; agents exported in `.zshrc` are invisible, and `SSH_AUTH_SOCK` depends on how the daemon was started (launchd, GUI, CLI over SSH, takeover) [M] | Rely on `IdentityAgent` in config; show which agent is used; clear "no agent" error |
| Agent forwarding | A "forward agent" checkbox in the catalog, synced | Off; honor only the user's local `ssh_config`; always off for SFTP |
| Locale | Daemon env has no `LANG`, so ssh sends none and remote UTF-8 drawing breaks [M] | Set `LANG` for ssh sessions when unset |
| `~C` escape | A shared viewer opens port forwards | `-o EnableEscapeCommandline=no` |
| Daemon API | Adding SFTP or catalog routes to the relay or share-server mux | Unix socket only. `files_removed_test.go` (daemon and webserver) exists to keep file routes off; extend it, do not delete it |
| Older peers | Assuming the other Mac knows the new session kind | Additive fields only |
| TESTING.md | New suites not listed | Update Sections 2, 4, 5; SSH tests use an in-process or VM sshd, never a real host |

## Performance Traps

| Trap | Symptoms | Prevention | When It Breaks |
|------|----------|------------|----------------|
| File bytes over the Wails bridge | Memory spike, frozen UI (base64 JSON) | Transfers are path to path in Go; bridge carries only metadata and capped previews | Tens of MB |
| Whole huge directory rendered | UI freeze | `ReadDirContext` with cancel, virtualized list, show count | Thousands of entries |
| Progress event per packet | Janky UI | Throttle to 100 ms, as the updater does | Any fast link |
| One goroutine or ssh per file in a tree | Server refuses sessions | Small fixed queue | Above `MaxSessions` (default 10) |
| Counting a whole tree before transfer | Long silent start | Stream the walk, show running totals | Large trees |

## Security Mistakes

| Mistake | Risk | Prevention |
|---------|------|------------|
| Returning secrets over any API | Any local process reads them | Pitfall 3 |
| Free-form ssh options in synced data | Remote code execution | Pitfall 2 |
| Local features on remote output | Local file, port and clipboard exposure | Pitfall 5 |
| Bare `open` on a downloaded file | Code execution | Pitfall 12 |
| Private keys synced to a corporate account | Key leaves user's control | Separate opt-in, plain warning |
| Script injection in the Mac app | Full Mac control | Pitfall 13 |

## UX Pitfalls

| Pitfall | User Impact | Better Approach |
|---------|-------------|-----------------|
| Exit code 255 shown as "session ended" | Cannot tell why | Keep ssh's own error text in the tab |
| "Sync" toggle that silently does nothing | Believes data is backed up | State: on, unavailable (why), last change |
| Password prompts that appear in a shared tab with no context | Viewer types a password | Normal ssh behavior (no echo); for saved credentials, never show a prompt |
| Two panes with ambiguous delete | Deletes the remote file meaning local | Name side and host in every confirmation; local delete goes to Trash |

## "Looks Done But Isn't" Checklist

- [ ] **Signing:** signed binary actually executed in CI; upgrade from v2.1.0 keeps TCC and sessions
- [ ] **Credentials:** reconnect works with the screen locked; secret absent from argv, env, logs
- [ ] **SSH tab:** survives an app update; disconnected tab also survives (or the loss is stated)
- [ ] **SSH tab:** path click, port proxy, OSC 52 read all refused
- [ ] **Host keys:** changed key blocks both terminal and SFTP, even with `StrictHostKeyChecking no` in config
- [ ] **Sync:** new empty Mac, signed-out Mac, offline delete, sync toggled off
- [ ] **SFTP:** hostile names, non-UTF-8 names, symlink loop, upload cut mid-way, mode preserved
- [ ] **Editor:** second save uploads; offline save is not lost; update install asks first

## Recovery Strategies

| Pitfall | Recovery Cost | Recovery Steps |
|---------|---------------|----------------|
| Bad profile shipped, self-updated | LOW | Installer rollback; publish a fixed release |
| Bad profile, manual install on the unattended Mac | HIGH | Needs someone at the Mac or SSH access to reinstall |
| Secret leaked to logs | MEDIUM | Ship fix, delete logs, user rotates the password |
| Synced deletion | HIGH for passwords (no undo) | Re-enter; keep a local catalog backup before each merge |
| Truncated remote file | HIGH | None from Portty; prevent |

## Pitfall-to-Phase Mapping

Suggested order: signing spike, SSH sessions, catalog and credentials, sync, SFTP, preview/edit.

| Pitfall | Prevention Phase | Verification |
|---------|------------------|--------------|
| 1 Signing/AMFI, KVS doubt (facts 3, 4) | 1 Signing and iCloud spike | CI exec gate; VM upgrade; two-Mac sync proof on a signed build |
| 4, 5, 6 Host keys, remote output, reconnect | 2 SSH terminal | Negative tests; VM drop and update rows |
| 2, 3, 7 Injection, secrets, locked keychain | 2-3 SSH engine, catalog and credentials | Hostile-input table tests; locked-screen row |
| 8 Sync data loss | 4 iCloud sync | Merge unit tests; two-Mac rows |
| 9, 10, 11 Names, transfers, hangs | 5 SFTP | Fake SFTP server tests; sleep row |
| 12, 13 External editor, rendering | 6 Preview and edit | Editor matrix; security review |

## Open Questions (scope risks)

1. Does `NSUbiquitousKeyValueStore` work for a Developer ID app? If not: CloudKit (more work) or synchronizable keychain items for the catalog (needs iCloud Keychain, no change notification).
2. Will MDM on the office Mac allow iCloud or iCloud Keychain at all? If not, sync helps only between personal Macs.
3. Does a disconnected SSH tab need to survive updates? It costs a handoff protocol change.
4. Askpass prompt routing with `force` (unknown prompts, two-factor codes, jump hosts) needs a spike.

## Sources

Apple (read 2026-12-28):
- TN3125, provisioning profiles, restricted entitlements: https://developer.apple.com/documentation/technotes/tn3125-inside-code-signing-provisioning-profiles
- TN3137, Mac keychains: https://developer.apple.com/documentation/technotes/tn3137-on-mac-keychains
- kSecAttrSynchronizable: https://developer.apple.com/documentation/security/ksecattrsynchronizable
- Accessibility classes: https://developer.apple.com/documentation/security/ksecattraccessibleafterfirstunlock
- Capability support for Developer ID: https://developer.apple.com/help/account/reference/supported-capabilities-macos/
- NSUbiquitousKeyValueStore: https://developer.apple.com/documentation/foundation/nsubiquitouskeyvaluestore
- Developer ID profile expiry (search summary, not read in full): https://developer.apple.com/support/developer-id

OpenSSH and SFTP:
- Local `man ssh`, `man ssh_config` (OpenSSH 10.6p1)
- Keyboard-interactive prompt prefix: https://github.com/openssh/openssh-portable/blob/master/sshconnect2.c
- CVE-2023-51385: https://github.com/advisories/GHSA-5mq4-x9g5-4vc4
- CVE-2019-6111: https://lwn.net/Articles/776745/
- pkg/sftp client source (concurrent writes, RemoveAll, PosixRename): https://github.com/pkg/sftp/blob/master/client.go
- xterm.js clipboard addon: https://github.com/xtermjs/xterm.js/blob/master/addons/addon-clipboard/src/ClipboardAddon.ts

Community [M]:
- AMFI kill from keychain-access-groups without a profile: https://github.com/TelegramMessenger/telegram-macos/issues/48
- Atomic saves and inodes: https://eclecticlight.co/2020/04/17/how-apps-save-changed-files/
- errSecInteractionNotAllowed while locked: https://github.com/stozo04/Mac-Toolbox/pull/96

Repository: `scripts/sign-bundle.sh`, `scripts/verify-bundle.sh`, `build/entitlements.plist`, `.github/workflows/release.yml`, `internal/updater/{install,installer,appinstall}.go`, `app_install.go`, `internal/previewfile/previewfile.go`, `internal/relay/{pathclick,portprinted,cwd,hub}.go`, `internal/daemon/{handoff,engine,launchd,path}.go`, `internal/pty/native.go`, `internal/webserver/csp_mw.go`, `frontend/index.html`, `frontend/src/components/{MarkdownPreview,PdfPreview,TerminalPanel}.tsx`.

---
*Pitfalls research for: v3.0 SSH & SFTP*
*Researched: 2026-12-28*
