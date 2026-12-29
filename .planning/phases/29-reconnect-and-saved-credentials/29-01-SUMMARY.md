---
phase: 29-reconnect-and-saved-credentials
plan: 01
subsystem: ssh
tags: [ssh, reconnect, keepalive, pty, signals, go]

requires:
  - phase: 28-01
    provides: "The supervisor behind `portty ssh-run`, the wrapper config, the test SSH server and the scratch seam"
  - phase: 28-03
    provides: "Saved connections and their catalog"
  - phase: 28-05
    provides: "`ssh -G` evaluation before every connect; SSH tabs through an update handoff"
provides:
  - "A lost link is told from every other end: sign-in marker, exit 255 and one of ssh's loss lines"
  - "Return starts the next attempt by syscall.Exec: same process id and terminal, the installed build"
  - "Target.ConnectionID and Target.Reconnect; supervisor flags --connection and --reconnect"
  - "sshconn.SavedTarget(dir, id) with typed refusals, used by the daemon and the supervisor"
  - "Keepalive 15 s, 3 times, as a default; ssh's end lines readable after full-screen programs"
  - "Test server: Freeze, Reset, Accepted"
affects: [29-03, 29-06]

actuals:
  tokens: 17300
  tasks: 2
  commits: 4
commits: 4
plan_head_before: 42674d64f71364a2fd204469e3ab8cf02d33336d
plan_head_after: c8bab29100c4c89c1833fa10db69a2c51faa3b01

tech-stack:
  added: []
  patterns:
    - "One process image runs one ssh attempt; the next one is an exec of the program on disk"
    - "ssh reports a good sign-in through LocalCommand (SIGUSR2), given on the command line only"

key-files:
  created:
    - internal/sshconn/link.go
    - internal/sshconn/link_test.go
    - internal/sshconn/target.go
    - internal/sshconn/target_test.go
  modified:
    - internal/sshconn/run.go
    - internal/sshconn/knownhosts.go
    - internal/sshconn/wrapper.go
    - internal/daemon/ssh.go
    - internal/testutil/sshd.go
    - internal/sshconn/run_test.go
    - internal/sshconn/knownhosts_test.go
    - internal/sshconn/testmain_test.go
    - TESTING.md

key-decisions:
  - "A line of ssh's error output without its newline is shown at once, so a ProxyCommand's question can't hide"
  - "The server's 'Received disconnect from' reason is held with the end lines, so it stays readable"
  - "No terminal signal keys (ISIG off) while the supervisor replaces itself; Run switches them on once its handlers are in place"

requirements-completed: []  # SSHT-06 and SSHT-07 close in 29-06

duration: 16min
completed: 2026-12-28
status: complete
---

# Phase 29 Plan 01: A lost SSH link and Return to reconnect Summary

**An SSH tab whose link drops keeps its history, says "Portty: connection lost. Press Return to reconnect.", and Return starts a new shell below it in the same process, running whatever Portty is installed then.**

## Task Commits

1. **Task 1 (tracer), RED** - `a974be73` (test)
2. **Task 1, GREEN** - `fc0c7188` (feat)
3. **Task 2, RED** - `eccb64a7` (test)
4. **Task 2, GREEN** - `c8bab291` (feat)

A further commit holds this summary with STATE.md and ROADMAP.md.

## TDD

- **Task 1 RED:** `TestRun_LostLink` failed on its assertion (no lost line; Phase 28's closing line instead). `check tdd-red-evidence`: RED_EVIDENCE_OK. The target ran and failed for the planned reason.
- **Task 2 RED:** `TestRun_CtrlCWhileRestarting` failed (the supervisor died of the typed Ctrl-C; no second shell). RED_EVIDENCE_OK. `TestLossLine`, `_LostWhenFrozen`, `_QuietConfigStillLost`, `_LostByReset`, `_KeepaliveDefaults` and `_LostDropsEarlierReturn` failed too. `_EndsBeforeSignIn`, `_ReasonReadable`, `_FailedReconnectIsOfferedAgain`, `_ProgramMissing` and `_CtrlCAfterReconnect` already passed: Task 1's code gave that behavior.
- The tracer gate (Task 1's verify, again after its commit) passed: 30 of 30.

## Verification

Go commands with `GOTOOLCHAIN=go1.26.11`.

| Command | Result |
|---------|--------|
| Task 1 gate: 6 tests, `-race -short -count=5` | 30 PASS, 0 FAIL |
| Task 2 gate: 12 tests, `-race -short -count=3` | 36 PASS, 0 FAIL |
| Final: all 18 new tests and `TestRunArgs_Contract`, `-race -short -count=5` | each 5 PASS, 0 FAIL; no data race; no process or temp folder left |
| `go test -race -short` on every package but internal/desktop | exit 0, 16 packages ok, no race (cache allowed for unchanged packages) |
| `go vet ./...` | no finding |
| `check-traceability-paths.sh`, `check-brand.sh` | OK (393 paths), clean |

TESTING.md: Go 302, equal to `git ls-files` without spike/ and .claire/.

## Measured on the way

The test server's TCP reset, idle and while typing, made macOS's ssh print all of `Read from remote host 127.0.0.1: Connection reset by peer`, `Connection to 127.0.0.1 closed.` and `client_loop: send disconnect: Broken pipe`. Two lines the plan marked unmeasured are now marked measured in link.go. Five forms stay unmeasured.

## Deviations from Plan

**1. [Rule 2 - missing critical behavior] Unfinished lines pass at once.** The plan says whole lines are passed on. A question written to stderr without a newline (a ProxyCommand's) would then never show. ssh writes its own lines whole, so they are still held and judged. In `link.go`, covered by `TestLossLine`.

**2. [Rule 2] `Received disconnect from …` is held too.** It isn't counted as a loss; it is the server's reason, and a full-screen program's screen would otherwise take it.

**3. The failed-start line came in Task 1,** not Task 2: `restart` can fail from the first commit, and a tab must not be left without a way on.

**4. Tests beyond or unlike the plan:**
- `TestRun_ExitStatuses/dropped` is gone: a dropped link is no longer a held failure (`TestRun_LostLink`).
- `TestRun_LostDropsEarlierReturn` also types a Return after ssh has ended and before the line shows (a `sleep` of the config's LocalCommand holds the pipe). A Return typed only while the server is frozen is read by ssh and would prove nothing about the flush.
- `testmain_test.go` sets `SHELL=/bin/sh`, because every sign-in now runs a LocalCommand through `$SHELL`. The daemon and root package tests still use the developer's shell, with a temp HOME.

**5. TESTING.md M-255:** its PASS line said Return closes the tab, which is no longer true after a cut. Updated, with the planned note.

## For the owner

- **"About a minute" is a default.** A `ServerAliveInterval` of the user's own config wins, also a longer one or 0; for that host the promise doesn't hold.
- **A config with `LogLevel` QUIET, FATAL or ERROR** gets INFO for Portty's own ssh, so that user also sees ssh's "Connection closed" lines.

## Unproven, for 29-06

- A real network cut, sleep and wake, a Wi-Fi change. Only a server that closed, froze or reset on 127.0.0.1 was used.
- The five unmeasured loss forms, and any line behind a jump host or proxy.
- An update between the loss and the Return, and the exec under the launchd service from the installed bundle. `TestRun_ProgramMissing` uses a copy of the test program.
- Viewers other than the terminal text. The app was never started.
- Any loss line in ssh's error output counts, a ProxyCommand's own included: such a line followed much later by a remote `exit 255` would be called a lost link. It only offers a Reconnect (T-29-10).

## Noticed, not changed

Six `portty-ssh-` folders from `TestHandoff_LiveSSHSession` runs earlier today were in the temp folder before this plan's last runs. The runs here added none. Cause not looked into.

## Known Stubs

None.

## Self-Check

PASSED: the four new files and the four commits exist.
