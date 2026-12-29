---
phase: 28-ssh-terminal-from-saved-connections
plan: 03
subsystem: ssh
tags: [ssh, connections, catalog, sidebar, react, wails, go]

requires:
  - phase: 28-01
    provides: "POST /ssh-sessions, the supervisor and its --user, --port, --key, --password-only flags, the test SSH server"
  - phase: 28-02
    provides: "The Connections group, connectionRows, the connect flow and its banners"
provides:
  - "connections.json: internal/sshconn Catalog (List, Save, Delete), schemaVersion 1"
  - "sshconn.Validate, the one field rule set, used at save and at connect"
  - "Connect by connectionId; error codes not_found and key_missing"
  - "Bindings SaveConnection, DeleteConnection, ValidateConnection, ChooseKeyFile"
  - "ConnectionSheet, saved rows, row menus and the delete confirm"
affects: [28-04, 28-06, 29, 32]

actuals:
  tokens: 43400
  tasks: 3
  commits: 5
plan_head_before: 4303e100ec3e756f1de834f8a57cfbe93d9c522c
plan_head_after: d745ba21e9f268fb91c12baf42c1013931446fc0

tech-stack:
  added: []
  patterns:
    - "A saved file is decoded into raw fields, so a later version's fields survive every write"
    - "A session's sessionKey (saved:{id} or config:{alias}) names its sidebar row"

key-files:
  created:
    - internal/sshconn/catalog.go
    - internal/sshconn/catalog_test.go
    - frontend/src/components/ConnectionSheet.tsx
    - frontend/src/components/__tests__/ConnectionSheet.test.tsx
  modified:
    - internal/sshconn/validate.go
    - internal/daemon/ssh.go
    - internal/daemon/types.go
    - internal/daemon/handoff.go
    - internal/testutil/sshd.go
    - app.go
    - app_ssh.go
    - frontend/src/App.tsx
    - frontend/src/components/ConnectionsGroup.tsx
    - frontend/src/components/Sidebar.tsx
    - frontend/src/lib/connections.ts
    - frontend/src/style.css
    - TESTING.md

key-decisions:
  - "A file with a repeated JSON name, a bad UTF-8 byte or a dangling link counts as unreadable: each would otherwise lose data at the next write"
  - "keyFile is stored only with Key File, so a path left over from another choice is never kept unchecked"
  - "In a newer file, an invalid record with no session does nothing on click and is aria-disabled, because it can neither connect nor be edited"

requirements-completed: []  # CONN-01, CONN-04 and CONN-05 close in 28-06

duration: 20min
completed: 2026-12-28
status: complete
---

# Phase 28 Plan 03: Saved connections Summary

**Servers can be saved, edited, duplicated, deleted and connected from the sidebar, stored in a `connections.json` that keeps unknown fields and is never written when it can't be read or comes from a newer version.**

## Task Commits

1. **Task 1: the file and the field rules** - `09863cda`
2. **Task 2: connect by ID, bindings** - `88772972`
3. **Addition to 28-02: a shortened host name shows whole on hover** - `cbc5d85f`
4. **Task 3a: the connection sheet** - `188024f8`
5. **Task 3b: rows, menus, delete, status lines, TESTING.md** - `d745ba21`

A further commit holds this summary with STATE.md and ROADMAP.md.

## Verification

Go commands with `GOTOOLCHAIN=go1.26.11`.

| Command | Result |
|---------|--------|
| `go test -race -short -count=1 -run 'TestValidate\|TestCatalog' ./internal/sshconn/` | ok |
| `go vet ./internal/sshconn/` | exit 0 |
| `go test -race -short -count=1 -run 'TestSSHSession_\|TestHandoff' ./internal/daemon/` | ok (29 s), after one test-ordering bug of mine was fixed |
| `go test -race -short -count=1 -run 'TestSSH_\|TestCreateSSHSession\|TestListConnections\|TestSaveConnection\|TestDeleteConnection\|TestValidateConnection\|TestChooseKeyFile' .` | ok |
| `pnpm --dir frontend exec tsc --noEmit` | exit 0 |
| `pnpm --dir frontend test && pnpm --dir frontend run build` | 160 files, 2986 tests passed; built |
| `go test -race -short` on every package but internal/desktop | exit 0, 16 packages ok, no race (test cache allowed) |
| `check-traceability-paths.sh`, `check-brand.sh`, `check-share-removal.sh` | ok (384 paths) |

## Deviations from Plan

**1. [Rule 2] More ways the file counts as unreadable.** A repeated name anywhere in the JSON, invalid UTF-8, a record with an empty ID and a link whose target is missing. Each parses or reads as "nothing" and would lose data at the next write.

**2. [Rule 2] `Save` clears `keyFile` unless authentication is Key File.**

**3. [Rule 1] A gone config host's heading now shows its alias.** It showed the oldest session's tab name, such as "box 2" (28-02).

**4. Design gap.** UI-SPEC says an invalid row's click opens the Edit sheet and that Edit is disabled in a newer file. Both cannot hold, so such a row does nothing there.

**5. Small additions:** `ChooseKeyFile` opens in the home folder when `~/.ssh` is missing (Wails refuses a missing folder); a late `invalid_connection` answer never replaces an open sheet; `TestValidateConnection`; the test SSH server records user, environment and offered keys.

**6. New service texts, shown after "Couldn't connect to “{name}”:"** (UI-SPEC allows the service's text): "it isn't among your saved connections any more", "the saved connections file can't be read or isn't valid", "the saved connection has a field that isn't valid".

**7. Test expectation changed:** 28-02's status-line test now expects the New Connection row in the empty and unreadable-config states, as UI-SPEC says.

**8. "Letters" in Host and User means ASCII letters.**

**TDD:** each task is one commit with its tests, as in 28-01 and 28-02. The tests were written with the code and were not run failing first.

## Notes for later plans

- **The record** (28-06, 29, 32): `port` is a number (0 = not set), times are UTC with milliseconds, a tombstone keeps `updatedAt`, `deletedAt` and unknown fields. Only `Save` and `Delete` write; a Phase 32 merge needs its own method on `Catalog`, under the same lock.
- A `connections.json` that is a working symlink is replaced by a regular file at the first write; the target is left as it was.
- A record whose `keyFile` has a wrong type while authentication is not Key File is marked invalid, but the sheet has no field to show the message under. Saving fixes it.
- **28-06:** check in the VM the sheet's look in both appearances, the key file panel (hidden files), and where focus goes after the sheet closes: WebKit does not focus a clicked button, so `+` may hand focus back elsewhere. TESTING.md Section 5 items are still to be written.

## Not checked

The look (light, dark, vibrancy), VoiceOver, the native file panel, a real sshd, jump hosts, `wails build` against the hand-written stubs, Playwright and `internal/desktop` tests. The app was never started.

## Known Stubs

None.

## Self-Check: PASSED

The five commits and the four created files exist.
