# Phase 28: SSH Terminal from Saved Connections - Research

**Researched:** 2026-12-28
**Domain:** Apple OpenSSH in a daemon PTY, per-tab supervisor, saved-connection catalog, hosting-side lockdown
**Confidence:** HIGH for prompts, exit codes, supervisor behaviour and code integration; MEDIUM for ProxyJump (read in source, not measured) and Local Network privacy (documentation only)

<user_constraints>
## User Constraints (from CONTEXT.md)

### Locked Decisions

#### Sidebar
- `~/.ssh/config` hosts and saved connections share one mixed list in a "Connections" group; config hosts carry a small mark (user decision).
- Running SSH sessions are nested under their connection, not under "This Mac" (user decision).

#### Engine and contracts (settled by the approved roadmap and research C2, C4)
- `/usr/bin/ssh` runs in the daemon PTY under a per-tab supervisor, built in this phase — **Reversibility:** costly — a supervisor started by one build must keep working after an update to the next, so its environment and arguments are a contract between builds.
- New unix-socket route `POST /ssh-sessions`; an older daemon answers 404 and never opens a local shell instead — **Reversibility:** one-way — GUI, CLI and daemon of different builds talk over it during updates.
- The catalog record is sync-ready from version 1: stable IDs, modified times, tombstones, schema version, unknown fields kept, a file with a higher schema version never rewritten — **Reversibility:** one-way — Phase 32 syncs these records between Macs and must need no migration.
- Forced ssh options beat the user's config: `ControlMaster=no`, `ControlPath=none`, `StrictHostKeyChecking=ask`; the destination follows `--`; a changed host key always stops the connection.
- Path click, `localhost` links and clipboard reads are off in SSH tabs, enforced on the hosting Mac and not only in the viewer.
- Fields are validated on save and again at connect.

### Claude's Discretion
- Clicking a connection with a running session: the user said "You decide". Decided: go to its most recently used session; the context menu starts another. With no session running, a click connects.
- Clipboard write from a server (OSC 52): the user said "You decide". Decided: allowed as in a shell, following the existing Clipboard (OSC 52) switch in Settings, with no new setting. Running `ssh` in a shell tab behaves this way today. Reads are always refused.
- A running session whose connection was deleted, or whose alias left the config file, must stay visible and reachable in the Connections group until it ends.
- Wording, icons and states: UI-SPEC.

### Deferred Ideas (OUT OF SCOPE)
- Per-connection clipboard switch: offered, not chosen.

Also from the phase boundary: saved credentials, Reconnect and link state (Phase 29), SFTP (30, 31) and iCloud sync (32) are not in this phase.

User's words on the target behaviour: "The SSH terminal should mimic the remote terminal used for standard Portty shell connections. The configuration, UI/UX, etc. should be the same."
</user_constraints>

<phase_requirements>
## Phase Requirements

| ID | Description | Research support |
|----|-------------|------------------|
| CONN-01 | Create, edit, duplicate, delete saved connections in the Mac app | Pattern 5 (catalog) |
| CONN-02 (SSH half) | Connect to a saved connection | Patterns 1, 2, 4 |
| CONN-03 | See and connect to `~/.ssh/config` hosts; never edit the file | Pattern 6 (read-only parser) |
| CONN-04 | Config options apply to saved connections too | Pattern 1 (wrapper config includes the user file; unset fields are omitted) |
| CONN-05 | No command or option injection through any field | Pattern 5 validation, `--`, Security Domain |
| CRED-01 | Agent, key files, password, passphrase, one-time code, also when opened from Finder | Prompt table, Pattern 2 (agent environment) |
| SSHT-01 | Same look and behaviour as a shell tab | It is a shell-tab PTY; no second terminal path |
| SSHT-02 | Survives window quit and update | Handoff (additive gob fields), supervisor contract |
| SSHT-03 | Share and `portty attach` as a shell; share screen says viewers get a shell on that server | Session entry carries the server string |
| SSHT-04 | Show a new server's fingerprint; the user must accept | Forced `StrictHostKeyChecking=ask`, `VerifyHostKeyDNS=no` |
| SSHT-05 (SSH half) | Built here per the roadmap | Changed key stops the connection (measured) |
| SSHT-09 | Remote output cannot open files or localhost ports on the hosting Mac, or read a viewer's clipboard | Pattern 3 (lockdown) |
</phase_requirements>

## Summary

Run `/usr/bin/ssh` as a child of a hidden `portty ssh-run` supervisor, in the same PTY and process group. ssh does all authentication and host-key work at its own prompts, so Portty writes no SSH protocol code. A daemon session whose command is not `/bin/zsh` is treated as locked down. That rule needs no new flag and survives the handoff, because the handoff already carries the command path.

Three findings change the milestone research. (1) The supervisor must hold the tab on failure in this phase, not in Phase 29, because the app removes a stopped session within half a second and the host-key warning would vanish. (2) `-o` options on the command line are not forwarded to ProxyJump hops, so the forced options must go in a generated `-F` wrapper config. (3) A LaunchAgent is not exempt from macOS Local Network privacy.

**Primary recommendation:** build a thin slice first (alias in, supervisor, `POST /ssh-sessions`, lockdown, tab) against an in-process Go SSH server, then add the catalog, sidebar and hardening.

## What changes the milestone research

| # | Change | How known |
|---|--------|-----------|
| 1 | Supervisor holds the tab on failure in Phase 28. Use `signal.Notify`, never `signal.Ignore`, for SIGINT and SIGQUIT (ignored signals are inherited, and Ctrl-C at the password prompt is then swallowed). | measured |
| 2 | Forced options do not reach ProxyJump hops via `-o`. Use a `-F` wrapper config. ssh does not quote the `-F` path when it builds the jump command, so the path must have no spaces. | read in OpenSSH source |
| 3 | `ssh -G` is not needed for defaults such as `ServerAliveInterval` (put them after the includes). It is needed to detect `UserKnownHostsFile /dev/null`. | measured |
| 4 | Lockdown derives from the handoff's existing `CLI` field. No new connection-id or link-state field is needed for security. | read in code |
| 5 | Block OSC 52 clipboard-read replies in the host's input filter, not only in the frontend. Old viewers and `portty attach` are then covered. | read in code |
| 6 | The hosting Mac's own GUI opens `localhost` links today, both from the web-links addon and from xterm's default OSC 8 handler. Both need the gate. | read in code |
| 7 | Local Network: "The exception for launchd daemons doesn't apply to launchd agents." | cited TN3179 |
| 8 | `IdentityFile` accumulates. "Key File" cannot mean "that identity only" while the user config is included. | measured with `ssh -G` |
| 9 | ssh itself accepts `%h`, `u@h` and `ssh://u@h:2` as destinations, so Portty's validation must refuse them. | measured |
| 10 | `VerifyHostKeyDNS yes` in a config lets ssh trust a key with no question. Force it to `no`. | cited `man ssh_config` |

## Project Constraints (from CLAUDE.md)

- `TESTING.md` is updated in the same phase: new test files in Section 2, traceability rows in Section 4 (repo-relative file paths only), manual items in Section 5; run `bash tests/check-traceability-paths.sh`. No build tags, no file moves. Re-apply branch protection only if `build.yml` matrix entries change.
- Go: `go fmt`, `golangci-lint`, `ctx context.Context` on blocking functions. TypeScript: typed, ESLint and Prettier. `pnpm` for Node.
- No silent fallbacks: fail loudly.
- MIT license; macOS only; keep Go, Wails, React, tsnet. Outgoing SSH is an allowed network exception. Keep token-gated tailnet-only share links and the CSP.
- Chesterton's Fence before removing anything. Three real examples before abstracting.
- Never kill `node` processes. File changes go through a GSD workflow.
- Go commands need `GOTOOLCHAIN=go1.26.11`; the root package does not compile with the installed Go 1.27.5 (`toolchain_guard.go`).

## Architectural Responsibility Map

| Capability | Primary | Secondary | Rationale |
|------------|---------|-----------|-----------|
| SSH protocol, auth, host keys | `/usr/bin/ssh` | — | Never reimplement |
| argv, wrapper config, agent env, hold on failure | supervisor (`portty ssh-run`) | — | Lives with the session, outlives daemon builds |
| Session create, validation at connect, lockdown, metadata, handoff | daemon | relay hub | Hosting-side enforcement |
| Catalog write and CRUD, config alias listing | GUI process (Go) | daemon reads at connect | One writer |
| Sidebar, sheet, link and clipboard gates | React | relay meta bit | Viewer side is defence in depth |

## Findings

| Question | Answer | How known |
|----------|--------|-----------|
| 1 Prompts, exit codes | Table below | measured |
| 2 Which options win | Command line beats config for `-l`, `-p`, `-o`; `IdentityFile` accumulates; `Match` applies; `ssh -G` runs `Match exec` once per call | measured |
| 2 Jump hops | Only `-l -p -J -F -v` are forwarded to the jump ssh | read in source (V_10_3_P1, V_10_6_P1 `ssh.c`); **not measured** |
| 3 Listing aliases | Small read-only Go parser; ssh matches the alias case-sensitively as typed | matching measured; parser is design |
| 4 Agent socket | `launchctl getenv SSH_AUTH_SOCK` is set on this Mac; the daemon's inherited value depends on who started it | measured (set/not set only) and read |
| 5 Supervisor | Session leader with controlling terminal, ssh in the same foreground group; resize, End Session and PTY close work | measured with a prototype |
| 5 Survives bundle swap | Swap is a rename, never an in-place write | read; running-supervisor survival **assumed** |
| 6 Lockdown | Derive from `CLI != sessionShell` | read in code |
| 7 API | `POST /ssh-sessions`, `APIVersion` 6, client gate | read in code |
| 8 Catalog | `connections.json` beside `settings.json` | read and design |
| 9 Local Network | Expect a prompt attributed to Portty | cited; **VM check** |
| 10 Test server | In-process `golang.org/x/crypto/ssh` server works with `/usr/bin/ssh` | measured |

### Measured prompts (OpenSSH_10.6p1, LibreSSL 3.3.6, macOS 27.3, scratch server on 127.0.0.1)

Every prompt is preceded by a bare `\r`.

| Case | Bytes (PTY) | Exit |
|------|-------------|------|
| New host key | `The authenticity of host '[127.0.0.1]:PORT ([127.0.0.1]:PORT)' can't be established.\r\nED25519 key fingerprint is: SHA256:…\r\nThis key is not known by any other names.\r\nAre you sure you want to continue connecting (yes/no/[fingerprint])? ` | — |
| after `yes` | `Warning: Permanently added '[127.0.0.1]:PORT' (ED25519) to the list of known hosts.\r\r\n` | — |
| `no` or Return | `Host key verification failed.\r\r\n` (nothing written) | 255 |
| Changed key, ask forced, config says `no` | `WARNING: REMOTE HOST IDENTIFICATION HAS CHANGED!` block, `Offending ED25519 key in PATH:1`, `Host key for NAME has changed and you have requested strict checking.`, `Host key verification failed.` | 255 |
| Changed key, ask **not** forced, config `no` | Same warning, then ssh continues with password and keyboard-interactive disabled (a key or agent login would succeed) | 255 here |
| Changed key, `UserKnownHostsFile /dev/null` | Invisible: the plain new-host question every time | — |
| Password | `USER@HOST's password: `; wrong: `Permission denied, please try again.`; third: `USER@HOST: Permission denied (password).` | 255 |
| Key passphrase | `Enter passphrase for key '/full/path': `; three wrong, or Return, then `Permission denied (publickey).` | 255 |
| Keyboard-interactive | `(USER@HOST) Verification code: `; then `Permission denied (keyboard-interactive).` | 255 |
| Connection refused | `ssh: connect to host 127.0.0.1 port 1: Connection refused\r\r\n` | 255 |
| DNS failure | `ssh: Could not resolve hostname X: nodename nor servname provided, or not known\r\r\n` | 255 |
| Bad option | `command-line: line 0: Bad configuration option: nosuchoption` | 255 |
| Remote `exit N` (0, 1, 3, 255) | `Connection to HOST closed.` | N |
| Server drops TCP | `Connection to HOST closed by remote host.` | 255 |
| Remote exit-signal, or close with no status | — | 255 |
| `~.` | — | 255 |
| SIGTERM, SIGHUP, SIGINT during session | `Connection to HOST closed.` | 255 |
| SIGKILL; SIGTERM or Ctrl-C at a prompt | — | signal death (no code) |

With `HostKeyAlias`, the alias replaces the host in the prompt. Do not parse any of this text in Phase 28; it is for tests and the VM.

## Standard Stack

| Component | Version | Purpose |
|-----------|---------|---------|
| `/usr/bin/ssh` | OpenSSH 10.6p1 on this Mac | All SSH work |
| Go standard library (`os/exec`, `os/signal`, `syscall`, `encoding/json`) | go.mod toolchain 1.26.11 | Supervisor, catalog, parser |
| `golang.org/x/sys/unix` | already in the module | termios and flush in the supervisor |
| `golang.org/x/crypto/ssh` | v0.52.0, already indirect (`go.mod:96`) | **Tests only** (becomes direct) |
| `github.com/creack/pty` | v1.1.24, already indirect (`go.mod:40`) | Test PTY driver if wanted (go-pty v0.2.3 also works) |

**Installation:** none. No new module.

## Package Legitimacy Audit

No external package is installed in this phase. Both test modules are already in `go.sum`.

## Architecture Patterns

### Data flow

```
sidebar click ──> App.CreateSSHSession{connectionId | alias, name, cols, rows}
                    │ daemon api < 6 ─> banner, no tab
                    v
          unix socket: POST /ssh-sessions      (not on the relay or web server)
                    │ read catalog, validate (or validate alias)
                    │ refuse ─> error, no session
                    v
        engine: PTY ──> portty ssh-run [flags] -- host      (hub born locked)
                                │ pick agent socket; write wrapper config
                                v
                         /usr/bin/ssh -F wrapper [-l][-p][-i] -- host
                                │                    └─ ProxyJump child: ssh -F wrapper -W …
              exit 0..254 ─> supervisor exits with it ─> tab closes
              exit 255 or signal ─> reset modes, message, wait for Return
PTY output ──> hub (no path click, no port record, no cwd) ──> viewers (meta ssh:true)
viewer input ──> absorber (drops OSC 52 replies) ──> PTY
```

### Pattern 1: wrapper config and argv

Write a per-session file in a fresh `os.MkdirTemp(os.TempDir(), …)` directory (0700, file 0600), and remove it when ssh exits. Refuse loudly if the path contains a space. The measured `-G` behaviour: first value wins, so lines above the includes are forced, lines below are defaults.

```
StrictHostKeyChecking ask
ControlMaster no
ControlPath none
ForkAfterAuthentication no
StdinNull no
NoHostAuthenticationForLocalhost no
VerifyHostKeyDNS no
# per-host UserKnownHostsFile override goes here, only when needed
Include ~/.ssh/config
Include /etc/ssh/ssh_config
# defaults (Phase 29: ServerAliveInterval) would go here under "Host *"
```

- The first three are locked decisions. The next four are recommended: without `ForkAfterAuthentication no` a config can fork ssh and the tab closes. [ASSUMED for the fork effect]
- With `-F`, ssh no longer reads `/etc/ssh/ssh_config` by itself, so include it. On this Mac it includes `ssh_config.d/*` and sets `SendEnv LANG LC_*`.
- An `Include` after a file that ends inside a `Host` block still applies globally (measured). Included files get ssh's ownership and mode check [VERIFIED: OpenSSH V_10_6 `readconf.c:2135` `flags | SSHCONF_CHECKPERM |`]. A missing included file is ignored, so no existence check is needed (measured with `-G`).
- argv: `ssh -F <wrapper> [-l user] [-p port] [-i key -o IdentitiesOnly=yes | -o PubkeyAuthentication=no -o PreferredAuthentications=keyboard-interactive,password] -- <host or alias>`. Omit every unset field so the config applies. A config host is `ssh -F <wrapper> -- alias`.
- `UserKnownHostsFile /dev/null`: run `ssh -G -F <wrapper> [-l] [-p] -- host`. If `userknownhostsfile` is only `/dev/null`, add `Host <name>` with `UserKnownHostsFile ~/.ssh/known_hosts` above the includes. Repeat for each `proxyjump` hop that `-G` lists. `-G` runs the user's `Match exec` commands, as a connect would.

Why the wrapper covers jump hops [VERIFIED: OpenSSH V_10_6_P1 `ssh.c` ~1308-1322]:

```
"%s%s%s%s%s%s%s%s%s%s%.*s -W '[%%h]:%%p' %s",
...
config == NULL ? "" : " -F ",
config == NULL ? "" : config,
```

No `-o` is forwarded and the path is not quoted. A user's own `ProxyCommand ssh …` is not covered by any of this; state it as a limit.

### Pattern 2: supervisor (`portty ssh-run`)

Route it in `runCLI` beside the existing internal command, before the daemon is ensured [VERIFIED: `main.go:246-248`]:

```go
if cmd == installUpdateCmd { // internal: no daemon flags, no daemon ensure, no usage entry
    os.Exit(runInstallUpdateFunc(args[1:]))
}
```

Behaviour, measured with a prototype unless marked:

1. Catch SIGINT and SIGQUIT with `signal.Notify` and drop them. Catch SIGHUP and SIGTERM and exit.
2. Start ssh with the inherited stdin, stdout and stderr, **no** `Setpgid`. It is then the foreground group with the supervisor, and receives SIGWINCH (the server saw the new size).
3. Print `Connecting to {server}…` first (UI-SPEC).
4. Exit status 0..254: exit with the same status.
5. 255 or signal death: check for a pending SIGHUP or SIGTERM; restore the saved termios with echo off; flush pending input (`TIOCFLUSH`, `FREAD`); reset terminal modes; print the UI-SPEC line; wait for Return. Exit on SIGHUP, SIGTERM or stdin EOF too.

`~^Z` does not suspend (the group is orphaned), which is harmless.

**Mode reset.** A bare `ESC[?1049l` moves the cursor even on the normal screen, because it restores the saved cursor [VERIFIED: xterm.js 6.0.0 `InputHandler.ts` `saveCursor` stores on `_activeBuffer`; the 1049 reset calls `restoreCursor`]. Save first:

```
ESC 7  ESC[?1049l
ESC 7  ESC[r  ESC 8                      (ESC[r alone homes the cursor)
ESC[0m ESC[?25h ESC[?1000;1002;1003;1006;1004;2004l ESC[?1l ESC >
```

Check this in the VM after a dropped full-screen program.

**Environment** (set by the supervisor, so the daemon's starter does not matter):

- `SSH_AUTH_SOCK`: use `launchctl getenv SSH_AUTH_SOCK` if it names a live socket; else the inherited one if live; else unset. Put the `launchctl` call behind a seam like the daemon's `runLaunchctl`, which refuses in tests. An agent exported only in `.zshrc` is not seen; `IdentityAgent` in the config is. [ASSUMED: this order is what users expect]
- Remove `SSH_ASKPASS` and `DISPLAY`; set `SSH_ASKPASS_REQUIRE=never` (Phase 29 changes this).
- If none of `LANG`, `LC_ALL`, `LC_CTYPE` is set, set `LANG=en_US.UTF-8` (ssh sends it to the server). [ASSUMED]

**Cross-build contract.** Between the updater's bundle swap and the daemon restart, the still-running old daemon resolves `os.Executable()` to the path that now holds the new binary. So an **old daemon can start a new supervisor**. Never rename or remove an `ssh-run` flag; only add. [ASSUMED from `cliExecutable()` semantics; VM check] A running supervisor keeps its old code: the swap is `unix.RenamexNp(staged, target, unix.RENAME_SWAP)` [VERIFIED: `internal/updater/appinstall.go:339`], and the installer signals only GUI processes. Cost per tab: a second Portty process, 14.5 MB max RSS and 4.8 MB peak footprint for `portty version` (measured; an idle supervisor was not measured separately).

### Pattern 3: lockdown on the hosting Mac

Rule: locked unless the session's command is the shell. Set it at both places a hub is born, before anyone can join:

- create: `internal/daemon/engine.go:251` `hub := e.manager.Create(id, sess, sess, resizeFn)`. `HubManager.Create` already starts `go hub.Run()` (`internal/relay/manager.go:27-38`), so give it a way to set the flag before `Run`; do not set it afterwards.
- handoff import: between `engine.go:352-357` (`relay.NewHubFromState` … `e.manager.AddStaged`), from `meta.CLI != sessionShell`.

An unknown or empty `CLI` locks. `HubState` needs no new field.

| Consumer of output | Locked behaviour | Where |
|--------------------|------------------|-------|
| Path click | `PathClick` returns false; `Join` leaves `PathClick` false | `internal/relay/pathclick.go:57`, `hub.go:1825-1827` |
| Printed localhost ports (used by the peer port grant) | `PortPrinted` returns false | `internal/relay/portprinted.go:21` |
| OSC 7 cwd | do not record | handler registration near `hub.go:1385` |
| `localhost` links | meta bit, for example `ssh: true`; GUI and web viewers disable both link paths | `Replay.Frames` `hub.go:1842-1854`, `relayClient.ts` `handleMeta` ~544-577 |
| Clipboard read (OSC 52 `?`) | input absorber drops viewer replies | `relay/server.go:166`, `webserver/server.go:1050` |

**Absorber drop mode.** `ESC ] 52 ;` starts a discard state that eats base64 and `;` bytes until BEL or ST. Do not buffer: a reply can exceed the absorber's `maxEnvelopeBytes = 4096`, whose overflow passes bytes through. Leave the state on any other byte so it cannot swallow input for ever. Known limit: a raw terminal behind `portty attach` that splits exactly between ESC and `]` leaks. Extend `FuzzInputAbsorberFilter`.

**Frontend.** For an SSH tab: give `ClipboardAddon` a provider whose read returns `''` (`TerminalPanel.tsx:950`); gate the web-links handler (`TerminalPanel.tsx` ~1005); set `linkHandler` on the `Terminal` (`:521`), because xterm's default OSC 8 handler confirms and calls `window.open`. Do not reuse `classifyLoopbackUrl` for the gate: it only matches `http://` with fixed host spellings. Compare `new URL(uri).hostname` (normalises `127.1` and decimal forms) against `localhost`, `*.localhost`, `localhost.`, `127.*`, `0.0.0.0`, `[::1]`, `[::]`, and IPv4-mapped forms.

Not a risk, so no work: `portty open` / preview is a socket-only route and the server never learns the session id; image and progress addons only draw; no notification is triggered by output; the frontend has no `onTitleChange`.

**Test breakage to plan for.** Daemon tests spawn `/bin/cat` or `/bin/sh` through `SetSpawnCommandForTest`, which the rule treats as not a shell. `portforward_e2e_test.go:65,198` expect printed ports. Make the test seam also count its command as the shell (it must apply to the importing engine in handoff tests too).

### Pattern 4: route, types and copies

- Register `POST /ssh-sessions` in `internal/daemon/api.go` next to line 235 (`a.mux.HandleFunc("POST /sessions", a.handleCreateSession)`). Never in `RelayHandler` or the web server. The handoff freeze gate already covers mutating methods.
- `const APIVersion = 5` (`types.go:64`) becomes 6, with `SSHAPI = 6`. `internal/daemon/client_test.go:50` pins `APIVersion != 5` and must change.
- App binding mirrors `CreateSession` (`app.go:1067`) and gates like `OpenRemotePort` (`daemon.DaemonAPI(h) < daemon.SSHAPI`), so the UI shows the UI-SPEC banner. An old daemon answers 404 and creates nothing.
- Request: `{connectionId | alias, name, cols, rows}`. Never host, argv or options. The daemon reads the catalog and builds the supervisor argv, so the supervisor never reads the catalog.
- Response and `SessionInfo`: kind, connection id or alias, connection name, `{server}` string, all captured at start.

Every place that copies fields (a missed one drops data silently):

1. `internal/daemon/types.go:4-16` `SessionInfo`
2. engine per-session maps, `ListSessions`, and cleanup in kill
3. `internal/daemon/handoff.go:203-208` `hsSession` (additive gob fields; `HandoffVersion = 1` stays), its export ~675, import ~985, size caps in `invalid` ~1159
4. `app.go:29` `SessionInfo` and `app.go:1167` `ListSessionsChecked`
5. `frontend/src/wailsjs/go/main/App.d.ts:6`, `App.js`, `models.ts` (committed stubs; a second copy exists under `frontend/src/wailsjs/wailsjs/`)

Do **not** add them to the web server's `sessionListItem` or meta routes. `portty list --json` picks them up by itself; `attach` and `kill` are unchanged.

Mixed builds: an old GUI on a new daemon shows the SSH session as a plain tab under This Mac, and its frontend does not gate `localhost` links. The host-side blocks (path, ports, clipboard replies) still apply.

### Pattern 5: catalog

`~/Library/Application Support/portty/connections.json` (`daemonConfigDir()`, `engine.go:61-69`, 0700), file 0600.

```json
{ "schemaVersion": 1,
  "connections": {
    "<random id from crypto/rand>": {
      "name": "", "host": "", "port": 0, "user": "",
      "auth": "auto", "keyFile": "",
      "updatedAt": "RFC3339", "deletedAt": "RFC3339, absent when live" } } }
```

- Keep unknown fields: decode the top level and each record into `map[string]json.RawMessage`.
- Higher `schemaVersion`: list and connect, never write. Unreadable or invalid JSON: never write.
- Tombstones are kept.
- Write: flock a sidecar lock file, re-read, modify, write a temp file in the same directory, fsync, rename. The lock is for a second GUI process (`portty gui`); no single-instance lock was found in `main.go` or `app.go` [ASSUMED none exists].

Validation (one Go function, used on save and at connect; UI-SPEC is the contract):

| Field | Rule |
|-------|------|
| name | no control characters, up to 64 |
| host | required, up to 253, no leading `-`, only letters, digits, `.` `-` `_` `:`, and `%` in IPv6 |
| user | no leading `-`, only letters, digits, `.` `_` `-` `@` `+` |
| port | empty (0) or 1..65535 |
| keyFile | required with Key File; starts `/` or `~/`; no control characters, `%` or `$` (ssh expands both) |
| alias (at connect) | no leading `-`, no spaces, control or shell characters, `@`, `://`, or `*?!` |

The character allow-lists already exclude `@` in host and `ssh://`. ssh's own refusals (measured, and `readconf.c` V_10_6 ~3440-3471) are a second line only.

### Pattern 6: list config aliases without running anything

About 60 lines of Go. Read `~/.ssh/config` only: keywords case-insensitive; separator is whitespace or `=`; `"…"` and `'…'` quoting; `#` comments; several patterns per `Host`; `Include` with several paths, `~`, globs, relative paths under `~/.ssh`, depth limit 16; list includes even inside `Host` blocks. Skip patterns containing `*?!` and any alias that fails the alias rule. Dedupe, keep case. Return a status: ok, none, unreadable, partial. Measured with `ssh -G`: several names per `Host`, wildcards, negation, `Host=x`, inline comments and globbed `Include` behave as described; matching is case-sensitive.

### Recommended file layout

```
internal/sshconn/     catalog, validation, alias parser   (GUI and daemon share it)
cmd_ssh_run.go        supervisor (root package)
internal/daemon/      ssh.go: route, create, metadata
internal/relay/       lockdown flag, absorber drop mode
```

## Integration points (quotes)

- `internal/daemon/engine.go:207-208` `// Fixed argv: callers never supply process arguments (T-01-15).` `cliPath, args := e.spawnCommand()`. The SSH path is a second entry that builds argv from validated fields only.
- `internal/daemon/engine.go:179` `const sessionShell = "/bin/zsh"`
- `internal/pty/native.go:69` `cmd.Env = mergeEnv(os.Environ(), req.Env, "TERM=xterm-256color", "COLORTERM=truecolor", "PORTTY_SESSION_ID="+id)`
- `app.go:1141` `if s.State == "stopped" && a.client.KillSession(s.ID) == nil {` (why the hold is required)
- `internal/daemon/launchd.go:87` `RenderAgentPlist`: keys include `ProgramArguments` `[exe, daemon]`; add `AssociatedBundleIdentifiers` = `app.portty.Portty`. Check how an already installed, running job picks up the changed plist.
- `build/darwin/Info.plist:71-72` `NSLocalNetworkUsageDescription` exists: `Portty needs this to show your other Mac's desktop in a tab.` Reword to include SSH servers.
- Frontend: `App.tsx` restore ~438, `createTab` `:584`, poll ~773-800, `<Sidebar` `:1232`; `Sidebar.tsx` local group must filter out SSH sessions; `SharePopover` gets the server line.

## Recommended order of work

1. **Thin slice:** `ssh-run` (hold included), wrapper config, `POST /ssh-sessions` by alias, lockdown from `CLI`, `APIVersion` 6, one temporary way to open it; tests against the Go server.
2. Catalog, validation, CRUD bindings, alias parser.
3. Sidebar group, sheet, nesting; session metadata through all five copy sites; share-popover line.
4. Viewer gates: meta bit, both link paths, clipboard provider; absorber drop mode.
5. Agent environment, `/dev/null` known-hosts override, Local Network plist and strings.
6. Handoff and update with a live SSH tab; VM checks; TESTING.md.

## Don't Hand-Roll

| Problem | Don't build | Use | Why |
|---------|-------------|-----|-----|
| SSH protocol, auth, known_hosts | Go SSH client | `/usr/bin/ssh` | Locked; keychain, agent, FIDO, jumps come free |
| Effective config evaluation | `Match` / `Include` evaluator | ssh itself, `ssh -G` | The alias parser only lists names |
| Password or fingerprint dialogs | prompt scraping | ssh prompts in the tab | Text is locale- and version-bound, and a server can imitate it |
| Second terminal or session type | new PTY path | the existing engine, hub and handoff | Parity is the requirement |

## Common Pitfalls

1. **Failure output disappears.** `checkExits` removes stopped sessions. Hold in the supervisor.
2. **Ignored signals are inherited.** Use `Notify`.
3. **Jump hops skip forced options.** Wrapper file, space-free path (`Application Support` has a space).
4. **Tests reach the real `~/.ssh`.** ssh takes the home directory from the password database, not `$HOME` [VERIFIED: `ssh.c` V_10_6 ~582 `pw->pw_dir, _PATH_SSH_USER_CONFFILE`], so the `TestMain` temp home does **not** isolate it. Every test run needs a seam that replaces both includes, plus `IdentityAgent none`, `IdentityFile none` or a scratch key, `IdentitiesOnly yes`, `UseKeychain no`, `AddKeysToAgent no`, scratch `UserKnownHostsFile`, `GlobalKnownHostsFile /dev/null`. Make the seam refuse the real paths under `testing.Testing()`.
5. **A field copy is missed** and SSH sessions appear under This Mac after a GUI restart or update.
6. **`?1049l` moves the cursor** on the normal screen.
7. **Lock state added as a new stored flag** defaults to unlocked when lost. Derive it.
8. **`client_test.go:50`** and the `/bin/sh` port tests break.
9. **A config can change tab behaviour** (`RemoteCommand`, `RequestTTY no`, `BatchMode yes`, forwards, `ForwardAgent`). These are the user's own choices; leave them, and expect the hold screen for `BatchMode`.

## Code Examples

Supervisor core (prototype that was run, condensed):

```go
sigs := make(chan os.Signal, 8)
signal.Notify(sigs, syscall.SIGINT, syscall.SIGQUIT) // Notify, not Ignore
stop := make(chan os.Signal, 2)
signal.Notify(stop, syscall.SIGHUP, syscall.SIGTERM)

saved, _ := unix.IoctlGetTermios(0, unix.TIOCGETA) // product code: handle the error
cmd := exec.Command("/usr/bin/ssh", args...)
cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
err := cmd.Run() // ExitCode() is -1 for a signal
// ... pending stop -> exit 0; restore termios ...
_ = unix.IoctlSetPointerInt(0, unix.TIOCFLUSH, 1 /* FREAD */)
```

## State of the Art

| Old | Current | Impact |
|-----|---------|--------|
| App Sandbox-only thinking about network prompts | macOS 15+ Local Network privacy covers non-sandboxed agents | prompt on first LAN connect |
| `yes/no` host prompt | `yes/no/[fingerprint]` | tests must match the new text |

## VM checks (new M items, numbering starts at M-245)

1. Finder-launched app, daemon under launchd, real sshd: agent, key file, passphrase, password, PAM one-time code, new-host fingerprint.
2. Changed key with config `StrictHostKeyChecking no` and `UserKnownHostsFile /dev/null`: stops.
3. **ProxyJump through two real sshds**, including a changed **jump** key with `no` set for the jump host, and `ssh -v` to confirm the jump child reads the wrapper. Nothing about jumps was measured.
4. **Local Network:** fresh VM snapshot, signed build, connect to a second VM's LAN address: which name the alert shows; with the GUI quit; with the screen locked; the error seen before approval; System Settings > Privacy & Security > Local Network. Also whether `/usr/bin/ssh` under the supervisor is treated as exempt.
5. Live SSH tab and a held tab through a signed update: both survive; Return works afterwards; a new SSH tab opened between swap and restart works.
6. `portty attach`, browser and iPhone share of an SSH tab; no path underline, `localhost` notice, no clipboard read.
7. Dropped connection inside a full-screen program: screen and cursor after the reset.

## TESTING.md updates

Section 2: add the new Go and vitest files to the suite manifest. Section 4: rows for CONN-01, 03, 04, 05, CRED-01, SSHT-01..04, 09 and the SSH halves of CONN-02 and SSHT-05. Section 5: the items above. `build.yml` needs no matrix change (`go test -race -short ./...` at line 45 picks the tests up; `/usr/bin/ssh` exists on macOS runners [ASSUMED]).

## Security Domain

### ASVS

| Category | Applies | Control |
|----------|---------|---------|
| V2 Authentication | yes | Delegated to ssh; Portty stores no secret in this phase |
| V3 Session management | no new | Existing share tokens |
| V4 Access control | yes | Create route on the owner-only unix socket; no remote creation |
| V5 Input validation | yes | Pattern 5, on save and at connect; `--` before the destination |
| V6 Cryptography | no | ssh only |

### Threats

| Threat | STRIDE | Mitigation |
|--------|--------|------------|
| Argument or option injection via a field or alias | Elevation | allow-lists, `--`, no free-form option field, no shell |
| `%` / `$` expansion in key path or user | Elevation | refuse |
| Silent host-key acceptance or changed key | Spoofing | forced `ask`, `VerifyHostKeyDNS no`, `/dev/null` override, wrapper for jumps |
| Hostile output opens local files or ports, reads clipboard | Information disclosure | Pattern 3 |
| Hostile output imitates Portty's closing line or a password prompt | Spoofing | Accepted: input goes only to the server; same as a shell tab |
| Typed secrets leaking | Information disclosure | No echo in history; never log input bytes (verify relay diagnostics do not) [ASSUMED]; a write-capable viewer can type at prompts, as in a shell |
| Wrapper file tampering | Tampering | 0700 directory, random name, 0600 |
| Catalog written by a same-user process | Tampering | validate again at connect |

`~/.ssh/config` is trusted: its `ProxyCommand`, `LocalCommand` and `Match exec` run on the Mac, as with plain `ssh`. No catalog record, including a future synced one, may add lines to the wrapper beyond validated host names.

## Assumptions Log

| # | Claim | Risk if wrong |
|---|-------|---------------|
| A1 | An old daemon after a bundle swap starts the new supervisor binary | the contract rule is stricter than needed (harmless) |
| A2 | A running supervisor keeps working after its bundle is swapped and later deleted | held or future output lost on update; VM check 5 |
| A3 | The agent-socket preference order matches what the user expects | wrong agent, password prompts |
| A4 | `ForkAfterAuthentication`, `StdinNull` in a config would break the tab | two extra lines |
| A5 | Tailscale 100.x addresses do not count as local network (TN3179 excludes VPN interfaces, so likely) | extra prompt |
| A6 | `ssh -i` with the chosen key is tried before config identities | measured in `-G` order only |
| A7 | GUI has no single-instance lock | the flock is unnecessary |

## Open Questions (RESOLVED)

1. **"Key File" wording.** RESOLVED: the chosen key is tried first; `IdentityFile` entries of the user's config may follow; `IdentitiesOnly=yes` keeps other agent keys out. The UI-SPEC caption is now "Tries this key first. …". Dropping the config would break CONN-04.
2. **ProxyJump at runtime.** RESOLVED as a VM check, not an experiment on the owner's Mac: the permission check refused the local experiment, so no plan or executor repeats it there. VM check 3 (two real sshds, a changed jump key, `ssh -v`) decides it before the phase closes. Until it passes, "the forced options reach jump hosts" is unproven.
3. **Local Network prompt on an unattended Mac.** RESOLVED as VM check 4, before the phase closes. If a prompt appears that nobody at the Mac can answer, that is a finding for the owner, not something to work around silently.
4. **Clipboard reads in shell tabs.** RESOLVED: out of scope, unchanged.
5. **Remote shell exit 255.** RESOLVED: holds the tab, as the UI-SPEC accepts.

## Environment Availability

| Dependency | Required by | Available | Version | Fallback |
|------------|-------------|-----------|---------|----------|
| `/usr/bin/ssh` | product and tests | yes | 10.6p1 | — |
| Go toolchain 1.26.11 | build, tests | yes (built here) | 1.26.11 | set `GOTOOLCHAIN` |
| `frontend/node_modules` | vitest | no | — | `pnpm install` before frontend work |
| Tart VM `portty-test` | manual checks | not checked | — | — |

## Sources

### Primary
- Experiments on this Mac: scratch Go SSH server, PTY driver and supervisor prototype; `ssh -G` with scratch configs
- OpenSSH portable source `ssh.c`, `readconf.c` (V_10_3_P1, V_10_6_P1) — upstream, not Apple's build
- xterm.js 6.0.0 `InputHandler.ts`, ClipboardAddon sources
- Repository files cited above
- `man ssh_config`; `/System/Library/LaunchAgents/com.openssh.ssh-agent.plist`

### Documentation
- [TN3179 Understanding local network privacy](https://developer.apple.com/documentation/technotes/tn3179-understanding-local-network-privacy)

## Metadata

**Confidence:** stack HIGH (nothing new); architecture HIGH (code read, prototype run); pitfalls HIGH except jumps and Local Network (MEDIUM). Tiers were assigned by hand.

**Not checked:** ProxyJump at runtime; any real sshd, PAM or 2FA; a real agent from Finder; Local Network behaviour; update or handoff with a live SSH tab; vitest and Playwright (not run); Apple's ssh patches against upstream source.

**Research date:** 2026-12-28. **Valid until:** about 30 days, or the next macOS update that changes OpenSSH.
