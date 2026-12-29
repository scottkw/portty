---
phase: 28-ssh-terminal-from-saved-connections
plan: 05
subsystem: ssh
tags: [ssh, security, known-hosts, agent, handoff, local-network, go]

requires:
  - phase: 28-01
    provides: "The supervisor behind `portty ssh-run`, the wrapper config, the test SSH server and the scratch seam"
  - phase: 28-03
    provides: "Saved connections with their sign-in choices"
provides:
  - "sshconn.sshEnv and the seam launchctlGetenv: login-session agent, else inherited, else none; LANG default"
  - "sshconn.knownHostsOverrides: a host whose config discards known hosts gets the normal file back"
  - "Sign-in tests for agent, key, passphrase, password and one-time code; handoff tests for a live and a held SSH session"
  - "The new Local Network text; TESTING.md Category BR, M-249 to M-256"
affects: [28-06, 29, 30]

actuals:
  tokens: 19500
  tasks: 3
  commits: 4
commits: 4
plan_head_before: 7c0814cb516421571f732cab6048fc95c433e242
plan_head_after: b36c28f7f234dfa9091bd89950f5c5e05964c586

tech-stack:
  added: []
  patterns:
    - "Lines that must beat the user's config go above the includes, closed by `Host *`"
    - "Jump hosts are tested with `ssh -G` only"

key-files:
  created:
    - internal/sshconn/env.go
    - internal/sshconn/env_test.go
    - internal/sshconn/knownhosts.go
    - internal/sshconn/knownhosts_test.go
    - internal/sshconn/signin_test.go
  modified:
    - internal/sshconn/run.go
    - internal/sshconn/wrapper.go
    - internal/testutil/sshd.go
    - internal/daemon/ssh_test.go
    - internal/daemon/handoff_test.go
    - build/darwin/Info.plist
    - build/darwin/Info.dev.plist
    - TESTING.md

key-decisions:
  - "A config ssh can't evaluate connects nowhere: its message stays in the tab"
  - "A destination name that a Host line can't hold gets the session-wide override only when it discards known hosts; such a jump host name always does"
  - "The handoff needed no change: both SSH handoff tests passed as written"

requirements-completed: []  # CRED-01, SSHT-02, SSHT-04 and CONN-04 close in 28-06

duration: 20min
completed: 2026-12-28
status: complete
---

# Phase 28 Plan 05: Sign-in, known hosts and updates Summary

**Agent, key file, passphrase, password and one-time code all sign in at ssh's own prompts, a config that discards known hosts no longer hides a changed key, and a live or waiting SSH session goes through an update handoff.**

## Task Commits

1. **Task 1: every sign-in method, whoever started the service** - `0ff73d85`
2. **Task 2: a config can't hide a changed host key** - `e8fee604`
3. **Task 3a: the handoff tests** - `8196ab37`
4. **Task 3b: Local Network text and the VM checklist** - `b36c28f7`

A further commit holds this summary with STATE.md and ROADMAP.md.

## Verification

Go commands with `GOTOOLCHAIN=go1.26.11`.

| Command | Result |
|---------|--------|
| `go test -race -short -count=1 -run 'TestSignIn\|TestSSHEnv' ./internal/sshconn/ ./internal/daemon/` | ok (13 s, 3 s) |
| `go test -race -short -count=1 ./internal/sshconn/` (after Task 1 and after Task 2) | ok |
| `go test -race -short -count=1 -run 'TestKnownHosts\|TestRun_\|TestWrapper_' ./internal/sshconn/` | ok |
| `go test -race -short -count=1 -run 'TestSSH_' .` | ok |
| `go test -race -short -count=3 -run 'TestHandoff_LiveSSHSession\|TestHandoff_HeldSSHSession' ./internal/daemon/` | ok, all three rounds |
| `plutil -lint build/darwin/Info.plist build/darwin/Info.dev.plist` | **fails**, as it does without this change (deviation 1) |
| the same with the `{{…}}` template tags removed | OK; both carry the same Local Network text |
| `go test -race -short` on every package but internal/desktop | exit 0, 16 packages ok, no race (test cache allowed for unchanged packages) |
| `go vet ./...` | no finding |
| `check-traceability-paths.sh`, `check-brand.sh`, `check-share-removal.sh`, `grep M-256 TESTING.md` | ok (391 paths) |

With the override turned off, `TestKnownHosts_ChangedKeyStillStops` fails for both `/dev/null` and `none`.

TDD: each task is one commit with its tests, as in 28-01 to 28-03. The tests were written with the code and were not run failing first, apart from the check above.

## Deviations from Plan

**1. [Rule 1 - plan wrong about the code] `plutil -lint` can't read either plist.** Both are Wails templates with `{{…}}` tags, before and after this change.

**2. Two signatures differ from the plan's interfaces:** `sshEnv(base, agentDir)` takes the folder a test's agent socket must be in, and `knownHostsOverrides(ctx, t, wrapper)` takes a context so that ending the session stops a running `ssh -G`.

**3. Test server:** `PasswordThenCode` covers password-then-code; no second-question option was added, no case needs one. Added `Closed()`, `Shells()` and a passphrase key helper. `internal/testutil/sshd.go` also changed in Task 3.

**4. Tests placed differently:** the supervisor tests for Task 2 are in `knownhosts_test.go`; `run_test.go` is unchanged. Added: Ctrl-C, hang-up and terminate while `ssh -G` runs.

**5. TESTING.md rows** also for SSHT-05 (SSH half only) and `env_test.go`.

## Accepted limits, for the owner

- **A config can still throw known hosts away by another route.** Portty replaces `/dev/null` and `none`. A file of your own that is always empty or new (or a link to `/dev/null`) is treated as your own file and left alone.
- **A `ProxyCommand ssh …` you wrote yourself** is a separate ssh without Portty's options.
- **An agent exported only in `.zshrc`** is not seen; `IdentityAgent` in the ssh config is the way.
- **`Match exec` commands in the config run more often:** once for each `ssh -G` (the server and each jump host) and once for the connect.

## Notes for 28-06

- M-249 to M-256 are written with `_Last run:_ not run yet (28-06)`; eight lines.
- Nothing about a real jump host is proven: that the jump ssh reads Portty's file is M-251. Only `ssh -G` was used here.
- The real `launchctl getenv SSH_AUTH_SOCK` has never run: a test binary gets "". M-249's agent sign-in from a Finder start is its first run.
- `ssh -G` runs before every connect with stdin closed.

## Not checked

A real sshd, a real agent under launchd, a jump host, the Local Network prompt, a real bundle swap and `internal/desktop` tests. The frontend is untouched and its tests were not run. The app was never started.

## Known Stubs

None.

## Self-Check: PASSED

The four commits and the five created files exist.
