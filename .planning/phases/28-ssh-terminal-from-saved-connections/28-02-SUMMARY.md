---
phase: 28-ssh-terminal-from-saved-connections
plan: 02
subsystem: ssh
tags: [ssh, ssh-config, sidebar, react, wails, go]

requires:
  - phase: 28-01
    provides: "App.CreateSSHSession by alias, sshconn.ValidAlias, SessionInfo.ssh, the SSH session engine"
provides:
  - "sshconn.ListAliases and App.ListConnections: the host names of ~/.ssh/config, read only"
  - "Sidebar Connections group (components/ConnectionsGroup.tsx) with sessions nested under their host"
  - "lib/connections.ts: connectionRows, newSessionName, mostRecentSession"
  - "Connect flow with banners; SSH wording in End Session and the Share popover"
affects: [28-03, 28-06]

actuals:
  tokens: 25300
  tasks: 3
  commits: 3
plan_head_before: 450f2c2caa21fa6b3ecd4ee8f57ca2a38af12456
plan_head_after: 68785a159f6ad11eb098683b615b21f4c191836a

tech-stack:
  added: []
  patterns:
    - "A test binary reads ssh config files under the temp folder only (sshconn.mayRead)"
    - "createTab and the SSH connect add their tab through App's addSessionTab"

key-files:
  created:
    - internal/sshconn/alias.go
    - internal/sshconn/alias_test.go
    - frontend/src/lib/connections.ts
    - frontend/src/lib/__tests__/connections.test.ts
    - frontend/src/components/ConnectionsGroup.tsx
    - frontend/src/components/__tests__/Sidebar.connections.test.tsx
    - frontend/src/components/__tests__/App.connections.test.tsx
  modified:
    - internal/sshconn/wrapper.go
    - app_ssh.go
    - app_ssh_test.go
    - frontend/src/App.tsx
    - frontend/src/components/Sidebar.tsx
    - frontend/src/components/SharePopover.tsx
    - frontend/src/lib/shareCopy.ts
    - frontend/src/style.css
    - frontend/src/wailsjs/go/main/App.d.ts
    - frontend/src/wailsjs/go/main/App.js
    - frontend/src/wailsjs/wailsjs/go/models.ts
    - TESTING.md

key-decisions:
  - "An Include that only ssh can expand (% token or ${VAR}) makes the status partial, so no host is called 'not listed' on a guess"
  - "A very long config alias shows 'From ~/.ssh/config' on hover, not its full name: the UI-SPEC's exact title wins over its long-text line"

requirements-completed: []  # CONN-03, SSHT-01 and SSHT-03 close in 28-06

duration: 10min
completed: 2026-12-28
status: complete
---

# Phase 28 Plan 02: Config hosts in the sidebar Summary

**The sidebar now lists the hosts of `~/.ssh/config`; a click opens an SSH tab with the terminal focused, and its session is nested under the host and behaves like a shell session.**

## Task Commits

1. **Task 1: read the host names, never write the file** - `71c5bd77`
2. **Task 2: the Connections group** - `072f7ed7`
3. **Task 3: connect, banners, End Session and Share wording, TESTING.md** - `68785a15`

A further commit holds this summary with STATE.md and ROADMAP.md.

## Verification

Go commands with `GOTOOLCHAIN=go1.26.11`.

| Command | Result |
|---------|--------|
| `go test -race -short -count=1 -run 'TestListAliases' ./internal/sshconn/` | ok |
| `go test -race -short -count=1 -run 'TestListConnections' .` | ok |
| `pnpm --dir frontend exec tsc --noEmit` (after each task) | exit 0 |
| Task 2: vitest on `connections.test.ts`, `Sidebar.connections`, `Sidebar`, `style.tokens` | 4 files, 93 tests passed |
| Task 3: vitest on `App.connections`, `SharePopover`, `App.createTab.sessionsSeed`, `App.nav` | 4 files, 80 tests passed |
| `pnpm --dir frontend test && pnpm --dir frontend run build` | 159 files, 2948 tests passed; built (existing chunk-size warning) |
| `go test -race -short -count=1 . ./internal/sshconn/ ./internal/release/` | ok |
| `check-traceability-paths.sh`, `check-brand.sh`, `check-share-removal.sh` | ok (382 paths) |

## Deviations from Plan

**1. [Rule 2] The test seam for config reading.** `sshconn.mayRead` lets a test binary read under the temp folder only, and refuses other paths by name before touching them. `wrapper.go`'s temp-folder check moved into `underTemp` so both use it.

**2. [Rule 2] Include handling beyond the plan:** a `%` token or `${VAR}` gives status partial; a glob's `*` skips dot files as ssh does. Each file is walked once (the plan said "files on the current path"): same result, and it also bounds repeats.

**3. [Rule 3] Three source-contract tests follow the moved code:** `App.test.tsx`, `App.shellExit.test.tsx`, `App.createTab.sessionsSeed.test.tsx`. Each keeps its assertion, now against `addSessionTab` and `measureGrid`.

**4. [Rule 1] `addSessionTab` replaces a list entry with the same id**, in case the 3 s poll listed the session first.

**5. CSS:** one class for the popover's server line (8px above, breaks anywhere) and `overflow-wrap: break-word` on `.dialog__body` and `.banner__message`, which the server name in them needs. No indent rule was needed, and `Sidebar.test.tsx` needed no change.

**6. Behavior the plan did not state:** starting a connect clears the previous connect-failure banner.

**TDD:** each task is one commit with its tests, as 28-01 did. The tests were written with the code and were not run failing first.

## Design notes

- UI-SPEC gives a config row the title `From ~/.ssh/config` and also asks for the full long name in `title`. A config row can have only one; the name stays whole in the accessible name.
- After the window is reopened, the restored tab that is shown first counts as "most recently active".

## Notes for later plans

- **28-03:** `connectionRows` matches sessions by `ssh.alias ?? ssh.name` and `connect` returns without an alias; saved rows need their ID matched in both places. `ConnectionsGroup` words every button row as a config host, and its empty line looks only at `hosts`. The header has no `+` yet.
- **28-06:** check in the VM that the terminal really takes focus after a click (here TerminalPanel is a stub), and the look of rows nested under a button row.

## Not checked

The look (light, dark, vibrancy), VoiceOver, the real app and WKWebView, Playwright, `wails build` against the hand-written stubs, and the Go packages other than root, `internal/sshconn` and `internal/release`. The app was never started.

## Known Stubs

None.

## Self-Check: PASSED

The three task commits and the seven created files exist.
