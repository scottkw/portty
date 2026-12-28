# Stack Research

**Domain:** SSH terminals, SFTP browser, iCloud-synced connection catalog and Keychain credentials in an existing macOS Go + Wails app (Developer ID, not sandboxed)
**Milestone:** v3.0 SSH & SFTP (additions only; the v2.x stack is unchanged and not re-researched)
**Researched:** 2026-12-28
**Confidence:** MEDIUM. SSH and library choices are HIGH (source and local checks). Everything iCloud rests on Apple documentation that has one internal contradiction and on a signing path this project has never exercised; prove it in a spike before building on it.

Tags: [HIGH] verified in source, on this Mac, or in Apple primary docs. [MED] primary source with a conflict, or secondary sources agreeing. [LOW] unverified or training knowledge.

---

## Decisions at a glance

| Question | Decision | Confidence |
|----------|----------|------------|
| SSH engine | **System `/usr/bin/ssh` in the existing daemon PTY.** Do not use `golang.org/x/crypto/ssh` as the client. | HIGH |
| Secrets to ssh | `SSH_ASKPASS` = the Portty binary in a helper mode, `SSH_ASKPASS_REQUIRE=force`, set **only when a secret is stored** | HIGH (mechanism, tested) |
| Stored private keys | In-memory agent (`x/crypto/ssh/agent`) on a private unix socket. Never write the key to disk. | MED (spike) |
| SFTP | `github.com/pkg/sftp` **v1.13.13** `NewClientPipe` over `ssh -s ... sftp`. Not v2 (alpha). | HIGH |
| Catalog storage | Local JSON file; opt-in mirror to `NSUbiquitousKeyValueStore`. Not CloudKit, not iCloud Documents. | MED (spike) |
| Local credentials | Own cgo wrapper on `SecItem*`, file-based login keychain, no entitlements | HIGH |
| Synced credentials | `kSecAttrSynchronizable`, data-protection keychain, needs provisioning profile + entitlements | HIGH (requirement) |
| Editor | CodeMirror 6, AgentHub's working subset | HIGH |
| New Go modules | One: `pkg/sftp` (plus a `golang.org/x/crypto` bump) | HIGH |

---

## Recommended Stack

### Core Technologies

| Technology | Version | Purpose | Why Recommended |
|------------|---------|---------|-----------------|
| Apple OpenSSH `/usr/bin/ssh` | ships with macOS (10.6p1 on this Mac) | SSH terminal and SFTP transport | Exact `~/.ssh/config`, agent and `known_hosts` behavior for free; survives daemon upgrades (see below). Always call it by absolute path. |
| `github.com/pkg/sftp` | **v1.13.13** (2026-11-24) | SFTP client on the ssh process's pipes | Maintained (pushed 2026-12-18), `NewClientPipe` is documented for exactly this use, client is safe for concurrent use. |
| `golang.org/x/crypto` (`ssh`, `ssh/agent` only) | **v0.61.0** (go.mod has v0.52.0 indirect; `pkg/sftp` needs at least v0.54.0) | Parse a stored private key and serve it from an in-memory agent | Several `x/crypto/ssh` advisories are fixed only in 0.55.0 and 0.56.0. Already in the module graph. |
| `NSUbiquitousKeyValueStore` (Foundation, cgo) | macOS 14+ | Opt-in catalog sync | Smallest iCloud API: no container schema, no push entitlement, no server code. Limits (1 MB, 1024 keys) fit hundreds of connections. |
| `Security.framework` `SecItem*` (cgo) | macOS 14+ | Password, passphrase and private-key storage | One API covers both local and synced items; about 100 lines in the repo's existing cgo style (`internal/screencap/pasteboard_darwin.go`). |
| CodeMirror 6 | see below | Built-in text editor | Already proven in AgentHub; line numbers, search, undo, highlighting. A `<textarea>` gives none of these and degrades on large files. |

### Frontend packages (npm)

All versions are at least 14 days old as of 2026-12-28 (project age rule).

| Library | Version | Purpose |
|---------|---------|---------|
| `codemirror` | 6.0.2 | `basicSetup` (includes search, history, line numbers, bracket matching) |
| `@codemirror/state` | 6.7.6 | `EditorState`, `Compartment` |
| `@codemirror/view` | 6.44.3 | `EditorView` (6.44.5 is only 4 days old) |
| `@codemirror/commands` | 6.11.2 | `indentWithTab` |
| `@codemirror/language` | 6.13.1 | `StreamLanguage`, `syntaxHighlighting` |
| `@codemirror/language-data` | 6.5.2 | Lazy per-language loading by filename |
| `@codemirror/legacy-modes` | 6.5.5 | Shell mode for `.zsh`, which the registry may miss |
| `@lezer/highlight` | 1.2.5 | `classHighlighter`, so light and dark colors come from CSS |
| `@tanstack/react-virtual` | ^3.14.3 | Only if AgentHub's `FileListPane` is ported as is (it uses it) |

AgentHub also lists nine `@codemirror/lang-*` packages as direct dependencies, but its source imports none of them; `language-data` pulls them in. Do not copy those lines. AgentHub's `Editor.tsx` (imperative mount, `editable` and `language` compartments, 500 KB warning, 5 MB plain-text mode) and `lib/languageFor.ts` port almost unchanged; replace the hard-coded TokyoNight theme with system light/dark. The Wails page CSP only restricts `frame-src`, `child-src` and `worker-src`, so CodeMirror's injected styles work.

Preview needs **no new packages**: reuse `internal/previewfile` and the existing `marked` + `dompurify` path.

### Development Tools

| Tool | Purpose | Notes |
|------|---------|-------|
| `ssh -G -F <scratch config>` | Test config resolution | No network. Verified that `Match` and `ProxyJump` resolve. |
| `ssh-keygen -y` with a scratch passphrase key | Test the askpass helper without a server | Verified: `SSH_ASKPASS_REQUIRE=force` calls the helper with no `DISPLAY`. |
| `sshd` in a Tart VM | End-to-end password, key, 2FA, host-key-change and SFTP tests | Keep Go tests off the real keychain and real `~/.ssh` (same guard pattern as `runLaunchctl` refusing under `testing.Testing()`). |
| `security cms -D -i <profile>` + `plutil` | CI gate on the provisioning profile | Check `ExpirationDate`, team, App ID and allowed entitlements. |

## Installation

```bash
go get github.com/pkg/sftp@v1.13.13 golang.org/x/crypto@v0.61.0
go mod tidy    # also moves x/net, x/sys, x/term, x/text forward

pnpm -C frontend add codemirror@6.0.2 @codemirror/state@6.7.6 @codemirror/view@6.44.3 \
  @codemirror/commands@6.11.2 @codemirror/language@6.13.1 @codemirror/language-data@6.5.2 \
  @codemirror/legacy-modes@6.5.5 @lezer/highlight@1.2.5
```

---

## 1. SSH engine

### Comparison

| Criterion | System `/usr/bin/ssh` in the PTY | Native `x/crypto/ssh` |
|-----------|----------------------------------|------------------------|
| `ssh_config`: `Match`, `Include`, `ProxyJump`, `ProxyCommand`, canonicalization | Complete [HIGH] | None built in. `kevinburke/ssh_config` does not evaluate `Match`; jumps and proxy commands are hand-written. |
| Agent, `IdentityAgent` (1Password, Secretive) | Automatic | Agent protocol yes; config selection by hand |
| Secure Enclave keys (`SecurityKeyProvider /usr/lib/ssh-keychain.dylib`) | Works through the user's config (not tested here) [LOW] | Only via an agent |
| FIDO hardware keys | **Not built into Apple's ssh** ("internal security key support not enabled"; `ssh-sk-helper` links no libfido2) [HIGH]. Works via a user-supplied provider or agent. | Only via an agent |
| `known_hosts`, host-key change | OpenSSH's own warning and refusal | `knownhosts` package; algorithm-order and CA edge cases |
| Keyboard-interactive / 2FA | Prompts appear in the terminal | Build a prompt UI |
| **Daemon upgrade handoff** | **Unchanged: ssh is a child with a PTY, moved by the existing fd passing** [HIGH, `internal/daemon/handoff.go`] | **Impossible: transport keys and sequence numbers live in the old daemon's memory, with no API to export them. Every Portty update would drop every SSH session.** |
| Maintenance | Apple patches it | Portty owns a client and its CVEs |

**Recommendation: system ssh.** The handoff row alone decides it, and it also delivers "same terminal as a Portty shell" with no new session type: `CreateRequest{CLI: "/usr/bin/ssh", Args: ...}`.

### Integration points

**Command line.** `ssh [-p N] [-l user] [-J jump] -- destination`. Always put `--` before the destination.

**Treat catalog entries as untrusted input.** They can arrive from iCloud. A host of `-oProxyCommand=...` is code execution without `--`. Validate host and user against a strict character set, and do not let a catalog entry carry free-form ssh options.

**Options to force only when needed.** Run `ssh -G -- host` first:
- `serveraliveinterval 0`: add `-o ServerAliveInterval=15 -o ServerAliveCountMax=3`, so a dead link ends the process and the Reconnect button appears.
- `stricthostkeychecking false`: add `-o StrictHostKeyChecking=ask` so changed keys are never accepted silently.
- Note that `ssh -G` runs any `Match exec` commands, as a real connection would.

**Exit status.** 255 is ssh's own failure (link drop, auth failure): show Reconnect. Any other code is the remote shell's.

**PATH.** A launchd-started daemon has the minimal system PATH (`cliPathEnv` copies the daemon's own). A `ProxyCommand` that calls Homebrew tools (`cloudflared`, `aws`, `nc` variants) fails with "command not found" unless Portty captures the login shell's PATH once and passes it in `Env`. Do not wrap the SFTP process in `zsh -l`: anything a profile prints corrupts the SFTP stream.

**Do not apply the zsh shim** (`zshEnv()`) to ssh sessions; it is already gated on `sessionShell`. OSC 7 path tracking and `portty open` are local features and will not work remotely.

### SSH_ASKPASS helper

Verified in `readpass.c` (V_10_3 and V_10_6 are equivalent for this) and by a local test:

- `SSH_ASKPASS_REQUIRE=force` routes **every** prompt to the helper, including host-key confirmation and 2FA. The helper gets the prompt as `argv[1]` and prints the answer on stdout.
- So: set it only when the connection has a stored secret. Otherwise set nothing and ssh prompts in the terminal natively.
- The helper answers **only** an exact expected prompt: `user@host's password: ` or `Enter passphrase for key '/path': `. For anything else it prompts on `/dev/tty` itself (it inherits the session's terminal). With no tty (SFTP), it asks the GUI.
- **Never auto-answer a prompt that starts with `(user@host) `.** That is server-controlled keyboard-interactive text; a hostile server could ask for anything.
- Answer a given prompt **once** per connection. ssh retries `NumberOfPasswordPrompts` times and a stale password would otherwise be sent three times.
- `SSH_ASKPASS_PROMPT=none` is a notification (for example "Confirm user presence"), not a question.
- `SSH_ASKPASS` takes a path with no arguments and the prompt arrives as `argv[1]`, which Portty's argument parser would reject as a usage error. Detect helper mode from an environment variable at the very top of `main()`, before argument handling and Cocoa.
- The helper gets the secret from the process that spawned ssh over a unix socket, authorized by a single-use token in the environment. It does not read the Keychain itself, and it must be the main Portty executable, not a second binary (a second binary could not carry restricted entitlements).
- `ProxyJump` children inherit the environment, so the helper serves them too. They do **not** inherit `-o` options (verified in `ssh.c`: only `-l`, `-p`, `-J`, `-F`, `-v` are passed on).

### Stored private keys

Serve them from an agent Portty runs on a short-lived socket in a 0700 directory (socket path limit 104 bytes):
- `ssh.ParseRawPrivateKey(WithPassphrase)` + `agent.NewKeyring()` + `agent.ServeAgent`.
- Forward list and sign requests to the user's real agent as well, so jump hosts and other keys keep working.
- Set `SSH_AUTH_SOCK` in the environment (reaches jump hosts) and `-o IdentityAgent=<sock>` (beats a config `IdentityAgent` for the destination).
- Add `-o ForwardAgent=no` for these connections so a server cannot use the stored key.

Rejected: a temp key file for `-i` (secret on disk), `ssh-add` into the user's agent (pollutes it; some third-party agents refuse adds).

### ControlMaster: not in the first version

It would save a second password or 2FA prompt for SFTP, but a master terminal session stays alive until every multiplexed client closes, so typing `exit` in the tab can appear to hang while the file browser is open [MED, training knowledge]. Respect the user's own `ControlMaster` config and add nothing. Revisit if double 2FA prompts annoy.

---

## 2. SFTP library

- `github.com/pkg/sftp` **v1.13.13**. The 1.13.11 to 1.13.13 releases bound a hostile-server memory allocation and harden client reply parsing; GO-2026-7077 (fixed in 1.13.13) is server-side only. v2 is `2.0.0-alpha2`: do not use.
- `func NewClientPipe(rd io.Reader, wr io.WriteCloser, opts ...ClientOption) (*Client, error)`.
- Invocation, mirroring what `/usr/bin/sftp` passes (from `sftp.c`), plus two overrides for user configs:

```
ssh -o ForwardX11=no -o ForwardAgent=no -o PermitLocalCommand=no -o ClearAllForwardings=yes \
    -o RemoteCommand=none -o RequestTTY=no -s [-p N] [-l user] -- host sftp
```

- Drain stderr into the UI (host-key and auth errors appear only there). Put a deadline on the handshake: a server-side shell that prints text, or an unanswered prompt, stalls it.
- Concurrency: one `*Client` per browser tab, shared by goroutines. Concurrent reads are on by default. For uploads enable `UseConcurrentWrites(true)` **and** write to a temporary name, then `PosixRename` over the target and delete the temporary file on error, because concurrent writes can leave holes. Preserve the original mode with `Chmod` before the rename; check `HasExtension("posix-rename@openssh.com")`.
- Run the SFTP client in the **GUI process**: SFTP is Mac-app-only, so it needs no daemon API or relay frames. Cost: transfers stop if the app quits. It reuses the same askpass socket code.
- Upload-on-save: poll the local temp file's size and mtime about once a second. Editors save by rename, which makes file watchers fragile; no `fsnotify`.
- Open with `/usr/bin/open -t` or a user-chosen editor. Never a bare `open` on a downloaded remote file: a `.command` or `.app` would execute.

---

## 3. iCloud for a Developer ID app outside the App Store

### What is supported

Apple's [Supported capabilities (macOS)](https://developer.apple.com/help/account/reference/supported-capabilities-macos) table marks all of these **yes** in the Developer ID column (parsed from the page HTML).

| Service | Supported with Developer ID | Needs | Confidence and source |
|---------|-----------------------------|-------|-----------------------|
| `NSUbiquitousKeyValueStore` | Yes per capability table. **The class documentation says the opposite**: "you must distribute your app through the App Store or Mac App Store". | App ID with iCloud (Key-value storage), Developer ID profile, `com.apple.developer.ubiquity-kvstore-identifier` = `S2K7P43927.app.portty.Portty`, `com.apple.application-identifier`, `com.apple.developer.team-identifier`. No container. | **MED**. [capability table](https://developer.apple.com/help/account/reference/supported-capabilities-macos) vs [class doc](https://developer.apple.com/documentation/foundation/nsubiquitouskeyvaluestore); one [developer report](https://blog.scottjlittle.net/2023/05/23/icloud-keyvalue-store.html) says it works and the doc is wrong. |
| Synchronizable Keychain items | Yes | Data-protection keychain, an access group from `com.apple.application-identifier` or `keychain-access-groups`, authorized by an embedded profile. User must have iCloud Keychain on. | **HIGH** on requirements: [TN3137](https://developer.apple.com/documentation/technotes/tn3137-on-mac-keychains), [TN3125](https://developer.apple.com/documentation/technotes/tn3125-inside-code-signing-provisioning-profiles), [kSecAttrSynchronizable](https://developer.apple.com/documentation/security/ksecattrsynchronizable), [access groups](https://developer.apple.com/documentation/security/sharing-access-to-keychain-items-among-a-collection-of-apps). HIGH on support (capability table, "Keychain sharing"). |
| CloudKit | Yes | iCloud container, `icloud-services`, `icloud-container-identifiers`, `icloud-container-environment` = Production, schema deployed to production, and Push Notifications for change delivery | **HIGH** that it is supported (capability table); entitlement details **LOW** (not fetched, not needed) |
| iCloud Documents | Yes | iCloud container, `ubiquity-container-identifiers` | **HIGH** that it is supported (capability table); details **LOW** |

Use KVS. CloudKit adds a schema, a deployment step, push and much more code for a list of a few hundred small records. iCloud Documents adds file coordination and conflict copies.

**If the KVS spike fails:** store the catalog as synchronizable Keychain items too. It uses the entitlements you already need, and is end-to-end encrypted; the price is no change notification (re-read on launch and focus) and catalog sync then depends on iCloud Keychain being on.

### Signing changes (all four are needed together)

1. **Portal:** explicit App ID `app.portty.Portty` with iCloud (Key-value storage); create a **Developer ID** provisioning profile for the certificate CI signs with. Keychain sharing needs no separate capability [MED].
2. **Bundle:** copy it to `Portty.app/Contents/embedded.provisionprofile` before signing. `scripts/sign-bundle.sh` already reserves this spot (its R-3 comment). The profile holds no private key and ships inside every DMG, so it can be committed rather than stored as a secret.
3. **Entitlements** (release signing only):
   - `com.apple.application-identifier` = `S2K7P43927.app.portty.Portty`
   - `com.apple.developer.team-identifier` = `S2K7P43927`
   - `com.apple.developer.ubiquity-kvstore-identifier` = `S2K7P43927.app.portty.Portty`
   - `keychain-access-groups` = `[S2K7P43927.app.portty.Portty]`
4. **Gates:** `verify-bundle.sh` already compares entitlements to the plist. Add: profile present, not expired, and **execute the signed binary** in CI.

**The failure mode is severe.** A restricted entitlement the profile does not authorize makes macOS kill the app at launch, and notarization is not a launch test. Unsigned, ad-hoc and `wails dev` builds must not claim these entitlements, so keep them out of anything those paths use, and have the code detect the missing entitlement (`SecTaskCopyValueForEntitlement`) and show sync as unavailable. `errSecMissingEntitlement` (-34018) is the symptom on the Keychain side.

The designated requirement does not change with entitlements, so TCC grants (screen recording, accessibility) should survive the update [MED]. Prove it with an upgrade in the VM before it reaches the office Mac.

### Daemon and CLI

| Process | iCloud / synced Keychain | Why |
|---------|--------------------------|-----|
| GUI | Yes | Main executable of the bundle |
| Daemon (`Portty.app/Contents/MacOS/Portty daemon`, LaunchAgent) | Yes | Same Mach-O, so it gets the same entitlements and profile; data-protection keychain works in a user context. [HIGH for the rule (TN3137, TN3125), MED until tested] |
| A separate helper executable | **No** | A standalone executable has nowhere to embed a profile ([Apple article](https://developer.apple.com/documentation/xcode/signing-a-daemon-with-a-restricted-entitlement)) |
| Daemon spawned by a CLI call over SSH (fallback path) | Keychain likely unavailable | Not a user login context [MED]. Fall back to prompting in the terminal. |
| `portty` symlink on PATH | Expected to work | Resolves to the bundle executable. **Untested**; include in the spike. |

Put KVS in the **GUI only** (it has the run loop and the only catalog UI; change notifications arrive on a background thread). Keychain reads go in the daemon too, because Reconnect and daemon-owned sessions must work with the GUI quit.

### Profile expiry

Apple's [Developer ID page](https://developer.apple.com/support/developer-id/) [HIGH]: Developer ID profiles generated after 2017-02-22 are valid for **18 years** from creation, independent of certificate expiry, and are checked **at every launch**; an app whose profile has expired **no longer launches**. Today Portty uses no profile, so this is a new, if distant, way to stop working. Regenerate the profile whenever the Developer ID certificate is replaced (the profile lists the allowed certificates).

---

## 4. Keychain from Go

Write `internal/keychain` with four cgo functions (add, get, update, delete) over `kSecClassGenericPassword`, service `app.portty.Portty.ssh`, account `<connection-uuid>:<kind>`, behind a small interface with a fake for tests.

**Local-only (default, no entitlements):** plain `SecItem*` with neither `kSecUseDataProtectionKeychain` nor `kSecAttrSynchronizable` targets the file-based login keychain (TN3137) [HIGH]. Access is bound to the app's signature, which GUI and daemon share and updates preserve, so no prompts are expected [MED]. Ad-hoc dev builds will prompt after each rebuild. The file-based keychain is "on the road to deprecation" but not deprecated; this is the price of working without a profile.

**Synced:** `kSecAttrSynchronizable = true` with `kSecAttrAccessibleAfterFirstUnlock`. The default ("when unlocked") would break Reconnect on a locked office Mac. `ThisDeviceOnly` values are not allowed with sync.

**Behavior to design around** [HIGH, Apple doc]: updating or deleting a synced item affects every device. Turning sync off for a connection therefore removes the credential from the other Mac too; say so in the UI. Local and synced copies live in different keychains, so "toggle sync" means write the new one, verify, then delete the old one.

**Do not add:** `zalando/go-keyring` (drives `/usr/bin/security` on macOS, so item access is not limited to Portty, and no sync [MED]), `99designs/keyring` (last release 2022), `keybase/go-keychain` (v0.0.1; more wrapper than the four calls need).

---

## Alternatives Considered

| Recommended | Alternative | When to Use Alternative |
|-------------|-------------|-------------------------|
| System ssh | `x/crypto/ssh` client | Only for a non-macOS client, which is out of scope |
| `pkg/sftp` over ssh pipes | Scripting `/usr/bin/sftp` or `scp` | Never: parsing human output, no structured listing or chmod |
| KVS | Synced Keychain items for the catalog | If KVS does not work under Developer ID |
| KVS | CloudKit | If the catalog outgrows 1 MB or needs sharing between accounts |
| CodeMirror 6 | `<textarea>` | If editing were limited to tiny config tweaks; it was not asked for that way |
| CodeMirror 6 | Monaco | Never here: far larger, worker setup, CSP friction |

## What NOT to Use

| Avoid | Why | Use Instead |
|-------|-----|-------------|
| `golang.org/x/crypto/ssh` as the client | Sessions die on every update; partial config support | `/usr/bin/ssh` |
| Homebrew or bundled OpenSSH | Loses Apple's `UseKeychain` and agent integration; you patch it | `/usr/bin/ssh` |
| `kevinburke/ssh_config` | No `Match`; ssh already resolves config | `ssh -G`; to list host aliases for import, a few lines that read `Host` and `Include` |
| Scraping PTY output for "password:" and typing it | Server output can fake the prompt | `SSH_ASKPASS` |
| `sshpass`, `expect`, passwords in argv or env | Leaks through `ps` | Askpass over a socket |
| `tmux`, `mosh`, auto-reconnect | Rejected by the user | Reconnect button |
| SQLite or another database for the catalog | A few hundred records | One JSON file beside the existing settings; `crypto/rand` IDs |
| `fsnotify` | Fragile with rename-on-save | Poll mtime and size |
| Extra `@codemirror/lang-*` and theme packages | Already pulled in or replaceable with CSS | `language-data`, `classHighlighter` |

## Version Compatibility

| Package | Compatible With | Notes |
|---------|-----------------|-------|
| `pkg/sftp@v1.13.13` | go 1.25+, repo is go 1.26.4 | Requires `x/crypto` >= 0.54.0, `x/sys` >= 0.47.0 |
| `x/crypto@v0.61.0` | go 1.26.0+ | Requires `x/net` 0.64.0, `x/sys` 0.51.0. Run the full suite: `tailscale.com` shares these. |
| `SSH_ASKPASS_REQUIRE` | OpenSSH 8.4+ | macOS 14 ships newer [MED for the exact macOS 14 version] |
| Synced private keys | macOS 11+ | Earlier systems synced only passwords; minimum here is 14 |

## Risks that affect scope

1. **FIDO hardware keys do not work with Apple's ssh out of the box.** State it as a limitation (they work through a user-configured provider or agent).
2. **KVS under Developer ID is contradicted by Apple's own class documentation.** Spike it first, with signed builds on two machines on one Apple Account.
3. **The two Macs must share an Apple Account** for any sync, and a managed corporate Mac can disable iCloud Keychain or iCloud data by MDM [LOW]. Ask the user before building the sync phases.
4. **Keys held by 1Password, Secretive or the Secure Enclave may require Touch ID on the host Mac**, so a Reconnect from the iPhone or browser can stall there.
5. **Signing now can brick the app** if profile and entitlements disagree; the CI launch gate is not optional.

## Not verified

No connection was made to any SSH server, and nothing was read from or written to the Keychain, `~/.ssh` or iCloud. Untested: askpass during a real login, the private-key agent, `ssh -s` with `pkg/sftp`, any signed build with a profile, any iCloud sync, Secure Enclave keys.

## Sources

- OpenSSH portable V_10_3_P1 / V_10_6_P1: `readpass.c`, `sshconnect2.c`, `ssh.c`, `sftp.c`; local `ssh -V`, `ssh -G`, `ssh-keygen` askpass test, `otool`/`strings` on `ssh` and `ssh-sk-helper`, `man ssh-keychain`, `man sc_auth`, `man ssh_config` (HIGH)
- proxy.golang.org, pkg/sftp GitHub releases and `client.go`, vuln.go.dev (HIGH)
- registry.npmjs.org; `/Users/ken/dev/agenthub/frontend` `package.json`, `Editor.tsx`, `languageFor.ts` (HIGH)
- Apple: TN3125, TN3137, Signing a daemon with a restricted entitlement, Supported capabilities (macOS), Developer ID support page, `NSUbiquitousKeyValueStore`, `kSecAttrSynchronizable`, `kSecUseDataProtectionKeychain`, access groups, keychain accessibility (URLs above)
- Repo: `go.mod`, `internal/pty`, `internal/daemon` (`handoff.go`, `engine.go`, `clilink.go`, `launchd.go`), `scripts/sign-bundle.sh`, `scripts/verify-bundle.sh`, `release.yml`, `build/entitlements.plist`, `frontend/index.html`

---
*Stack research for: v3.0 SSH & SFTP*
*Researched: 2026-12-28*
