---
phase: 28-ssh-terminal-from-saved-connections
plan: 01
subsystem: ssh
tags: [ssh, pty, daemon, relay, handoff, go]

requires:
  - phase: none
    provides: "Uses the existing session engine, relay hubs and handoff"
provides:
  - "internal/sshconn: per-tab ssh config with forced options, and the supervisor behind `portty ssh-run`"
  - "POST /ssh-sessions on the daemon socket (API 6, SSHAPI), App.CreateSSHSession"
  - "Hubs locked by default; only a session running /bin/zsh can open files or localhost ports"
  - "SSHInfo {alias, name, server} on sessions, through lists and handoff"
  - "In-process SSH server and scratch helpers for tests (internal/testutil/sshd.go)"
affects: [28-02, 28-03, 28-04, 28-05, 28-06, 29, 30]

actuals:
  tokens: 31700
  tasks: 4
  commits: 5
plan_head_before: 2ac8df537de5248b8ae7174e8b2f6fce34d74d43
plan_head_after: ef4e1ba5dad6f094607fe5485d30e508345d76a1

tech-stack:
  added: []
  patterns:
    - "A test binary may start ssh only with PORTTY_TEST_SSH_DIR set to a scratch folder under the temp folder"
    - "The test binary's TestMain runs sshconn.Run for `ssh-run`, so tests cover the real chain"

key-files:
  created:
    - internal/sshconn/run.go
    - internal/sshconn/wrapper.go
    - internal/sshconn/validate.go
    - internal/sshconn/run_test.go
    - internal/sshconn/wrapper_test.go
    - internal/daemon/ssh.go
    - internal/daemon/ssh_test.go
    - internal/daemon/lockdown_test.go
    - internal/relay/lockdown_test.go
    - internal/testutil/sshd.go
    - app_ssh.go
    - app_ssh_test.go
  modified:
    - internal/relay/hub.go
    - internal/daemon/engine.go
    - internal/daemon/handoff.go
    - internal/daemon/types.go
    - internal/daemon/client.go
    - app.go
    - main.go
    - go.mod
    - TESTING.md

key-decisions:
  - "A hub is locked until the engine marks it; the lock comes from the session's command (CLI), never from the SSH field"
  - "The supervisor passes a SIGHUP or SIGTERM sent to it alone on to ssh"
  - "The share server answers 405 to any unknown POST, so 'not served' there means the same answer as a made-up path"

requirements-completed: []  # SSHT-01/02/04/09 and CONN-05 are served here and close in 28-06 after the VM checks

duration: 37min
completed: 2026-12-28
status: complete
---

# Phase 28 Plan 01: One SSH tab end to end Summary

**`App.CreateSSHSession` with a config alias now opens a locked daemon session that runs `/usr/bin/ssh` under a supervisor, with forced host-key options and failures held on screen until Return.**

## Task Commits

1. **Task 1: lock every session that does not run the user's shell** - `4869b3cb`
2. **Task 2a: supervisor, forced-options config, scratch seam, test server** - `1c39f413`
3. **Task 2b: route, client, app binding, end-to-end tests** - `58dd0bf2`
4. **Task 3: hold, reset and end** - `1cd0708a`
5. **Task 4: SSH data through lists, handoff and the app; TESTING.md** - `ef4e1ba5`

A further commit holds this summary with STATE.md and ROADMAP.md.

## Verification

All Go commands with `GOTOOLCHAIN=go1.26.11`.

| Command | Result |
|---------|--------|
| Task 1: `go test -race -short -count=1 ./internal/relay/ ./internal/webserver/ ./internal/daemon/` | ok (relay 210 s, webserver 23 s, daemon 117 s) |
| Task 1: `-run 'TestIsShell\|TestLockdown_'` (daemon), `-run 'TestHub_LockedByDefault\|TestMarkShell_OnlyTheEngine'` (relay) | ok |
| Task 1: `go vet ./...` | exit 0 |
| Task 2: `-run 'TestSSH_EndToEnd\|TestCreateSSHSession' .` | ok, also re-run as the tracer gate |
| Task 2: `go test -race -short -count=1 ./internal/sshconn/ ./internal/daemon/` | ok |
| Task 2: `go vet ./... && git diff --exit-code -- go.sum` | exit 0, go.sum unchanged |
| Task 3: `./internal/sshconn/`; `-count=5 -run 'TestRun_'`; `-run 'TestSSHRun_\|TestSSH_EndToEnd\|TestInstallUpdate_' .` | ok, all five rounds |
| Task 4: `-run 'TestSSHSession_\|TestLockdown_\|TestHandoff' ./internal/daemon/` | ok (31 s) |
| Task 4: every package but internal/desktop, `-race -short -count=1` | exit 0, no failure, no data race |
| Task 4: `check-traceability-paths.sh`, `check-brand.sh`, `check-share-removal.sh` | ok (378 paths) |

The two subtle supervisor tests were also run with their code removed: without the input flush `TestRun_EarlierReturnDoesNotClose` fails, and without signal forwarding `TestRun_EndSession/connected/terminate` fails.

## Deviations from Plan

**1. [Rule 1 - plan wrong about the code] The share server answers 405, not 404, for `POST /ssh-sessions`.**
Its `GET /` catch-all gives 405 to a POST of any path it does not serve. `TestSSHSession_SocketOnly` requires the same answer as for a made-up path, and no new session. The relay handler answers 404 as planned.

**2. [Rule 2] The supervisor forwards SIGHUP and SIGTERM to ssh.**
The plan relies on ssh getting the signal with the process group. A signal sent to the supervisor alone would otherwise be ignored while ssh runs.

**3. [Test detail] `ssh -G` does not print `UseKeychain`, and prints `escapechar ~`.**
`TestWrapper_OnlyScratchPaths` reads `UseKeychain no` from the wrapper file and allows the escape-character line.

**Small additions:** a `lockForCreate` helper shared by `CreateSession` and `CreateSSHSession`; the scratch folder is also refused when a config there uses `%d` (ssh expands it to the real home); extra tests `TestRun_BadArgumentsHold`, `TestRun_NeedsATerminal`, `TestSSHSession_SocketOnly`, `TestSSHSession_SharedListHasNoServer`, `TestSSHSessionClient_Errors`. `engine_test.go` and `engine_fdleak_test.go` changed only for the new `importSession` parameter.

**Acceptance criterion read narrowly:** "no test sets `PORTTY_TEST_SSH_DIR` to anything but its own folder". The refusal test the plan asks for sets it to the real `.ssh`, `/usr/share` and `.` to prove they are refused; `command()` rejects the `.ssh` value before touching it and starts nothing.

## Notes for later plans

- **28-02:** the committed Wails stubs do not yet have `CreateSSHSession` or `SessionInfo.ssh`.
- **28-05:** `SSH_AUTH_SOCK` is whatever the daemon inherited (no `launchctl getenv` choice yet), and `LANG` is not defaulted.
- **28-06:** the TESTING.md Section 5 items are not written yet.
- **28-04:** the lock covers path clicks and port grants only. Viewer link gates and the clipboard-read filter are still open (SSHT-09).

## Not checked

A real sshd, a Finder or launchd start, a jump host, a signed update with a live tab, and the Local Network prompt (28-06, in the VM). The app was never started. `internal/desktop` tests were compiled by `go vet` and not run, as planned.

## Known Stubs

None.

## Self-Check: PASSED
