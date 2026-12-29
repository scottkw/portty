# Phase 29 facts (Reconnect and Saved Credentials)

Gathered 2026-12-28. Marks: **MEASURED** (command), **READ** (file:line or man page), **UNPROVEN**.

Measurements: `/usr/bin/ssh` (OpenSSH_10.6p1, LibreSSL 3.3.6) inside a PTY against a throwaway x/crypto server on
127.0.0.1, own `-F` config (checked with `ssh -G`), scratch known_hosts, no agent, no Keychain. The throwaway
program (`main.go`, outputs `*.out`) is in the session scratch folder `p29/`, not in the repo. Commands below are
`p29bin run <name>`. No real sshd, jump host, launchd, signed build or Keychain was used.

## 1. SSH_ASKPASS with SSH_ASKPASS_REQUIRE=force

**It answers password and key-passphrase sign-ins.** MEASURED (`run auth`). `SSH_ASKPASS_PROMPT` was **unset in
every case** below, so it can't tell them apart.

| Question | Prompt given to the helper (`argv[1]`) | Mark |
|---|---|---|
| password | `tester@127.0.0.1's password: ` | MEASURED |
| keyboard-interactive | `(tester@127.0.0.1) ` + server's text, verbatim (e.g. `Password:`) | MEASURED |
| one-time code | `(tester@127.0.0.1) Verification code: ` | MEASURED |
| key passphrase | `Enter passphrase for key '<path>': ` | MEASURED |
| host key | `The authenticity of host '…' can't be established.\nED25519 key fingerprint is: …\n…(yes/no/[fingerprint])? ` | MEASURED |
| password change, `Please type 'yes'…`, FIDO touch (`SSH_ASKPASS_PROMPT=none`) | not produced | UNPROVEN |

- The user@host in the password prompt is the **resolved** name, lower-cased, not the alias; `HostKeyAlias`
  replaces the host (`tester@zed's password: `). MEASURED (`run more`).
- **Telling them apart is safe**: ssh itself puts `(user@host) ` in front of all server-written text. A server that
  sent `tester@127.0.0.1's password: `, or `\r…\ntester@127.0.0.1's password: `, or a fake passphrase prompt,
  still arrived with the prefix. MEASURED (`kbd-spoof*`). Match from the start of the string only, and also check
  the caller is Portty's own ssh (a jump host's ssh is another process; UNPROVEN, no jump run allowed).
- ssh turns ESC into `\033` but passes `\r` and `\n` through, so a helper that prints a prompt must strip control
  characters. The server's name and instruction lines go straight to the terminal. MEASURED (`kbd-spoof`).

**Everything goes to the helper**, host-key question and one-time code included; ssh never falls back to the
terminal. MEASURED (`run auth`).

- **A helper that exits non-zero is not "skip"**: for password and keyboard-interactive ssh sends an **empty
  answer**, three times (three failed logins on the server, a lockout risk). For the host key it fails closed
  (`Host key verification failed.`). MEASURED (`password-helper-exit1`, `kbd-password`, `hostkey-fail`).
- **There is a clean way to answer only one**: the helper opens `/dev/tty`, asks there and prints the reply.
  Host-key `yes` and a one-time code both worked this way; Ctrl-C killed ssh (status -1). MEASURED
  (`hostkey-tty-relay`, `otp-relay`, `otp-relay-ctrlC`). ssh offers no other way (man ssh, SSH_ASKPASS_REQUIRE).
- The relay must: switch echo off by default (`term.ReadPassword` MEASURED, `run more`), echo only for the
  host-key question (ssh doesn't pass on the server's echo flag); flush pending input first, or a stray Return
  answers it (UNPROVEN); never exit non-zero on a secret question.

**Wrong secret** (MEASURED, `run auth`): ssh asks again with the identical prompt, 3 times (password,
keyboard-interactive, passphrase per key), then exit 255. `-o NumberOfPasswordPrompts=1` gives exactly one try,
but then the user can't correct it in the tab. Better: answer once, relay the second identical prompt to the tty
(MEASURED, `once-then-relay-hidden`: sign-in succeeded on the second try).

**Success signal.** `-o PermitLocalCommand=yes -o LocalCommand=…` ran after a good sign-in and not after a failed
one. MEASURED (`run lc`). This gives "save only after success". The supervisor reads no output, so it has no
signal today. Given on the command line it isn't inherited by a jump hop (READ wrapper.go:22-33); it replaces a
user's own LocalCommand and runs through `$SHELL` (READ man ssh_config).

**Consequence for saving.** With no askpass, ssh reads the secret from the terminal and Portty never sees it. To
offer "save" after typing in the tab, askpass must be on for that sign-in and relay the question (measured works).
Today `sshEnv` forces `SSH_ASKPASS_REQUIRE=never` (READ env.go, last line of `sshEnv`); research STACK.md:19 says
"only when a secret is stored", which can't save a first-time typed secret.

**Keyboard-interactive servers.** `PasswordOnly` sets `keyboard-interactive,password` (READ run.go `command`), so
on a server offering both, the question is asked first and a saved password is never used unless password is put
first. A server offering only keyboard-interactive needs an owner decision (question 1).

## 2. Getting the secret to the helper; a key from memory

- argv: never. Environment: carry only a socket path and a one-time random token, never the secret. Env is
  visible to same-user processes, inherited by `ProxyCommand`/`Match exec`/`LocalCommand`, and a user's
  `SendEnv *` could send it to the server (READ man ssh_config SendEnv), so the token alone must be useless.
- Inherited file descriptor: **does not work**, ssh closes fds above 2 before running askpass. MEASURED (fd 3 passed
  to ssh arrived closed in the helper, `run auth`).
- So: a unix socket in a 0700 folder, served by the supervisor. Check the token, then `LOCAL_PEERPID`
  (READ internal/fdpass/fdpass.go:139) and that the peer's **parent** is the ssh child. MEASURED: askpass's ppid
  equals ssh's pid. The socket exchange itself is UNPROVEN. `sun_path` is 104 bytes.
- `SSH_ASKPASS` may be a path containing a space. MEASURED (`run tee`). It takes no arguments, so `main` must
  detect helper mode from the env before `launchMode` (READ research/STACK.md:127). The helper contract must stay
  compatible across builds: after an update an old supervisor's ssh starts the new binary.

**Private key without a file** (MEASURED, `run agent`; `golang.org/x/crypto/ssh/agent` `NewKeyring` + `ServeAgent`
on a private socket):
- `-o IdentityAgent=<sock>` on the command line works and beats the config's value.
- With `IdentitiesOnly=yes` and no identity file the agent key is **not** offered. Adding `-i <public key file>`
  fixes it (a public key on disk is not the secret). Without `IdentitiesOnly` it works with no file.
- Must force `ForwardAgent=no` on these connections, or a config with forwarding lets the server sign with the
  stored key (READ man ssh_config ForwardAgent; research STACK/PITFALLS). Portty's forced list doesn't include it.
- The override hides the user's own agent from this ssh. A jump hop doesn't get `-o`, so a stored key can't sign
  in to a jump host (READ wrapper.go comment). Check the peer pid on agent connections too.
- `ssh-add -` would need an agent process and, for a locked key, askpass; the in-process keyring needs neither.
  Never `ssh-add` into the user's agent. (`ssh-add -` itself UNPROVEN, not run.)
- UNPROVEN: parsing every key format to store it (x/crypto may not read encrypted PKCS#8; FIDO `sk` keys can't be
  served by the keyring).

## 3. Cut links and exit status

Cut simulated in the server: the connection stops reading and writing, stays open. MEASURED (`run alive`):

| Interval / CountMax | ssh ended after | while typing |
|---|---|---|
| 15 / 3 | 58.9 s | 58.9 s |
| 15 / 2 | 43.9 s | n/a |
| 10 / 3 | 38.9 s | 38.9 s |
| 5 / 3 | 19.0 s | n/a |

All: status **255**, stderr `Timeout, server 127.0.0.1 not responding.`

- **Recommend 15/3** (research's value): "about a minute", tolerant of short Wi-Fi drops. 10/3 if the VM shows
  longer. Today neither is set; default interval is 0 (READ `ssh -G`; man ssh_config ServerAliveInterval). Set
  it as a default below the includes so a user's own value wins, or force it (research says only if unset).
- UNPROVEN: a real network cut (here TCP was still acknowledged by the kernel), sleep/wake, Wi-Fi change, and a
  server that stalls **before** sign-in (`ConnectTimeout` default none; keepalives start after sign-in).

**Telling ssh's 255 from a remote `exit 255`** (MEASURED, `run exit`; stderr teed through a pipe):

| End | status | stderr |
|---|---|---|
| `exit 0` / `exit 255` / remote shell killed by signal / user's `~.` | 0 / 255 | `Connection to H closed.` only |
| server drops the connection | 255 | `Connection to H closed by remote host.` then `…closed.` |
| keepalive timeout | 255 | `Timeout, server H not responding.` |
| `LogLevel QUIET` + drop | 255 | `…closed by remote host.` still printed |

- Passwords typed at ssh's own prompt still work with stderr piped (they use `/dev/tty`). MEASURED (`run tee`).
- **Proposed rule**: "Connection lost" = signed in (LocalCommand marker) AND status 255 (or ssh killed) AND a
  link-loss line on stderr. Everything else ends as today. The supervisor copies stderr to the terminal and
  keeps the last lines; set `cmd.WaitDelay`, a leftover child can hold the pipe.
- UNPROVEN: the other loss lines (`client_loop: send disconnect: Broken pipe`, `Read from remote host…`,
  `packet_write_wait…`); collect them in the VM. Force `LogLevel INFO` or check the timeout line under QUIET.
- Alternative: `-E log -o LogLevel=DEBUG1` shows `debug1: Exit status 255` vs `-1` (MEASURED), but moves ssh's
  errors out of the terminal. Not recommended.

## 4. Reconnect

**Where: a loop in the supervisor** (`sshconn.Run`, READ run.go). The PTY, hub, history, share and
`watchSessionExit` (engine.go:319) never notice. A new process in the same PTY would need the daemon to swap a
hub's reader (the hub reads one PTY for life, research PITFALLS.md:139). `connect` already builds a fresh wrapper
config and known-hosts check per call, and `hold` is already a "wait for Return" state.

- **Old code after an update**: a running supervisor stays the old binary. Reconnect could `syscall.Exec` the
  current binary with the same args (same pid, same PTY), so new code and a fresh code signature do the Keychain
  read. UNPROVEN.
- **Args**: `Target` has no connection ID (READ run.go `Target`), so the supervisor can't find a saved secret or
  re-read an edited record. Add `--connection ID` (flags are add-only, READ run.go comment on `RunArgs`).
- **A press**: cheapest is ordinary input `\r` (`MsgInput`), which works in the app, another Mac, browser,
  iPhone and `portty attach` with no new route. **Who may write**: anyone not `ReadOnly` (READ webserver
  server.go:937, 1076; relay server.go:184). Every share grant Portty mints is `read,write` (READ daemon
  share.go:339), so "anyone viewing" holds.
- **Two presses, one connection**: input is one FIFO per hub (READ relay/input.go) and one loop reads it, so only
  one ssh can start. The second Return stays queued in the tty: it may reach the new shell as an empty line, or
  answer a tty relay prompt (flush first). ssh's own password read is believed to flush (UNPROVEN).
- **Stale button risk**: a `\r` from a button that hasn't yet heard "link up" is Enter in the live shell. Hide the
  button on the state change, or use a frame the hub drops unless the link is down.
- **Link state to viewers**: supervisor to daemon needs a socket-only route (research: `PUT /sessions/{id}/link`;
  the child has `PORTTY_SESSION_ID`, READ pty/native.go). Hub adds it to `MetaPayload` (READ relay/protocol.go:99)
  on change and in the replay meta (hub.go `Replay.Frames`) for late joiners. An escape sequence in the output
  instead would be forgeable by the server.
- **Handoff today** (READ handoff.go:203-212, engine.go:348-373): ID, name, workDir, CLI, created, pid, hub state
  (ring, history, modes, grid…), SSH {alias, connection ID, name, server}; PTY fds move. **No link state**: add a
  field, or the new daemon forgets "lost" (supervisor re-reporting after takeover is the alternative). A held
  session already survives a handoff (READ 28-05 SUMMARY, `TestHandoff_HeldSSHSession`).
- **Mixed builds**: old viewers ignore the new meta field and see the terminal line, and can still press Return.
  An old daemon answers 404 to the link route; the supervisor must ignore that. An old daemon taking over drops
  the gob field (the line in the history remains). v2.x daemons refuse SSH sessions (API 6, READ
  daemon/types.go:102-107); no released build has a Phase 28 supervisor (latest tag v2.1.0).
- On loss: `modeReset` (READ run.go) then the line, flush input, wait. `hold`'s reading goroutine ends on Return,
  so it can be looped.

## 5. Keychain from the launchd daemon (read and reasoned, nothing run)

**Research's choice**:
- One own cgo wrapper on `SecItem*`, generic password, service `app.portty.Portty.ssh`, account
  `<connection-uuid>:<kind>` (READ STACK.md:218).
- **Local items (Phase 29): the file-based login keychain**, no `kSecUseDataProtectionKeychain`, no access group,
  no entitlement (READ STACK.md:220, SUMMARY C6). An accessibility class applies only to the data protection
  keychain, so for these items there is none; access is the item's ACL bound to the app's signature (READ TN3137
  as cited; UNPROVEN here). PITFALLS.md "AfterFirstUnlock for items the daemon reads" does not fit this choice.
- **Synced items (Phase 32)**: data protection keychain, `kSecAttrSynchronizable`, `AfterFirstUnlock`, access
  group, needs profile and entitlements (READ STACK.md:222).
- Phase 27's probe exercised only the **data protection + synced** route (READ spike/icloud/probe_darwin.m:105-135);
  its daemon "Keychain as the app" PASS (27-RESULTS.md:48) says nothing about login-keychain items.
- C3: the supervisor reads, the askpass helper never does (READ SUMMARY C3, ROADMAP Phase 29 notes).
- CRED-06: store user, host, port and jump host with the secret, compare with `ssh -G` of this run before
  answering (design, not tested). The passphrase must also match the exact key path in the prompt.

**Locked screen**: the login keychain normally stays unlocked when only the screen is locked, unless the user set
it to lock on sleep or timeout (UNPROVEN). If it is locked, a file-based read can put up an unlock dialog nobody
can click; whether `kSecUseAuthenticationUIFail` suppresses it for this keychain is UNPROVEN, so also use a
timeout, report "locked" distinctly, fall back to the tab, never write or delete after a read error
(READ PITFALLS.md:154-167). After a reboot with nobody logged in there is no daemon (gui LaunchAgent, READ
internal/daemon/launchd.go plist). A daemon started from an SSH login has no login context (READ PITFALLS.md:162).

**Updated signed app**: the designated requirement is pinned (READ scripts/verify-bundle.sh:20), so the new build
should read old items silently (UNPROVEN). **The sharp case**: a supervisor still running the *old* binary after
the bundle was replaced asks for the item; macOS may fail to validate a process whose file is gone, or prompt
(UNPROVEN). The `exec` in section 4 avoids it.

**Must be proven on a signed build in the VM** (dev/ad-hoc builds prove nothing here):
1. Save from the app, read from `ssh-run` under the launchd daemon, no dialog, Portty window quit.
2. The reverse direction if the supervisor ever writes (who writes decides the ACL).
3. Same with the screen locked, and after sleep/wake.
4. Keychain explicitly locked: fails within the timeout with a clear line, no hang, no dialog left behind.
5. After an in-app update: a new tab reads silently; **a tab opened before the update, disconnected, then
   Reconnect**, reads silently.
6. Delete and replace from the app; behavior when a signed and a dev build touch the same item.
7. Password, passphrase and stored key each sign in; then grep history ring, daemon.log, `ps -axEww`, temp
   folders for the secret and any private key.
8. Local Network access still works from the reconnect path on a LAN host.

## Also for the plan

- The test sshd (internal/testutil/sshd.go) needs: a freeze switch (wrap `net.Conn`, block Read and Write), an
  exit-signal line, keyboard-interactive name/instruction. It already has `drop`, `exit N`, `Silent`.
- One-time codes are never saved: only the exact password and passphrase prompts are ever candidates.
- A second sign-in step after a saved password (code) must relay to the tab; measured that it can.

## Decisions (2026-12-28)

Owner, on a question card:
- **Save (Q5):** ask after sign-in. The password is typed in the tab as usual; once it has worked, Portty asks whether to save it.
- **Who may save (Q6):** the Portty app on the hosting Mac and on the owner's other Mac. Never a browser or the iPhone. Always stored on the hosting Mac.
- **Reconnect (Q4):** only after a working session was lost. A failed first try keeps Phase 28's error and Return.

Defaults taken from the recommendations, not asked; show them to the owner with the phase's design:
- Q1: a saved password answers a server's own question once, only when it is exactly "Password:".
- Q2: a line in the tab plus a Reconnect button.
- Q3: Reconnect uses the connection as saved now, and says so if it was deleted.

## Questions only the owner can answer

1. **Some servers ask for the password as their own question instead of the normal password step. Use the saved
   password there?** (a) Never: you type it each time on those servers. (b) Yes, once, only when the question is
   exactly "Password:" (recommended: the same server receives it either way). (c) Yes for any question containing
   "password" (most convenient, can send it in answer to the wrong question).
2. **What does a lost tab look like?** (a) A line in the tab, "Connection lost. Press Return to reconnect."
   (b) That line plus a Reconnect button (recommended). (c) A button only; a `portty attach` or older viewer
   sees no way back.
3. **You edited or deleted the saved connection while its tab was disconnected. Reconnect goes…** (a) to the
   details as saved now, and says so if deleted (recommended). (b) to what the tab was opened with. (c) nowhere:
   open a new tab.
4. **When is Reconnect offered?** (a) Only after a working session was lost (recommended). (b) Also after a first
   attempt that failed (server down, wrong password), as "Try Again" in the same tab.
5. **How do you save a password?** (a) Type it in the tab as usual; after sign-in Portty asks "Save?"
   (recommended). (b) Tick "Save" on the connection beforehand; it is saved on the next successful sign-in.
   (c) A password box on the connection. With (a) or (b), the choice "password only / key too" sits with it.
6. **Who can choose to save?** (a) Only someone at the Portty app on the Mac hosting the tab. (b) Also from your
   other Mac's app (recommended: you're usually there; the secret stays on the hosting Mac). (c) Also from
   browser and iPhone.

## Risks that could sink the plan

1. **Login-keychain read from the daemon's child raises a dialog or fails** (locked, or old binary after an
   update). Prove first; fallback is typing each time (ROADMAP).
2. **Askpass is all or nothing.** Once on, every question goes through Portty's helper; a helper bug or an
   unreachable socket sends empty passwords (account lockouts). It must relay to the tty on any doubt.
3. **Seeing typed secrets** (needed to offer "Save?") makes Portty handle passwords it previously never touched.
4. **Link-loss detection rests on ssh's English stderr lines**; an OS update can reword them. Keep a test per line.
5. **Real cuts and sleep may behave unlike the simulated cut** (longer than a minute, other messages).
6. **A stored key plus a user's `ForwardAgent yes`** exposes the key to the server unless forced off.
