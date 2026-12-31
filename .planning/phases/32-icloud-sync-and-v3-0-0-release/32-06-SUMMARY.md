---
phase: 32-icloud-sync-and-v3-0-0-release
plan: 06
subsystem: sync
tags: [icloud, conflicts, deletion, private-key, keychain, react]
status: complete

requires:
  - phase: 32-05
    provides: "the engine's state file, room, Remove from iCloud, App as the one reader of iCloud's state"
provides:
  - "Catalog.Save(conn, seen) with ErrChanged and ErrDeleted; SaveConnection answers saved, changed or deleted"
  - "The local mark of a connection that another Mac deleted (marked, kept); Catalog.Keep, MarkSeen, Deleted, Incoming"
  - "sshconn.OwnKeys: whether this Mac has its own private key for a connection, without reading it"
  - "The note forget in the state file: sign-ins that still have to go"
  - "Bindings KeepConnection, DeletedNoticeSeen; ICloudState.ever; the connection's state, unsure, seen"
  - "lib/signInCopy.ts deleteBody: the whole delete question from facts"
affects: [32-07, 32-08, 32-09, 32-10]

actuals:
  tokens: 43357
  tasks: 3
  commits: 4
commits: 4
plan_head_before: 6e53d889b14738b821fbc01878c70cf4b61354a4
plan_head_after: 467e62a00923ce9cc487b3b39eafaba97971ee7d

tech-stack:
  added: []
  patterns:
    - "A marked or kept connection is live in the file and a deletion for everything that has to do with iCloud: shared(r) in merge.go is the one place"
    - "What needs the Keychain is noted in the state file before the merge and done after it, so an end of Portty in between loses nothing"

key-files:
  created:
    - internal/cloudsync/arriving_test.go
  modified:
    - internal/sshconn/catalog.go
    - internal/sshconn/merge.go
    - internal/sshconn/signin.go
    - internal/cloudsync/engine.go
    - internal/cloudsync/state.go
    - app_icloud.go
    - app_ssh.go
    - frontend/src/App.tsx
    - frontend/src/components/ConnectionSheet.tsx
    - frontend/src/components/ConnectionsGroup.tsx
    - frontend/src/components/Sidebar.tsx
    - frontend/src/lib/connections.ts
    - frontend/src/lib/signInCopy.ts
    - frontend/src/lib/syncCopy.ts
    - TESTING.md

key-decisions:
  - "A save is compared by the values the sheet was opened with, not by a time"
  - "No answer from the Keychain counts as a private key: the connection is marked, not removed"
  - "A private key that is saved between the question and the merge stays, and the note with it"

requirements-completed: [] # SYNC-01, SYNC-02 and SYNC-05 close in 32-12

completed: 2026-12-31
---

# Phase 32 Plan 06: What Another Mac Changes or Deletes Summary

**A save asks before it writes over another Mac's change and never revives a deletion. A deletion from another Mac takes the connection and its passwords, but where this Mac has, or may have, its own private key the connection stays, marked, until the user chooses. The delete question says beforehand what happens on the other Macs. No real iCloud and no real Keychain was touched.**

## What was done

- **The save:** `Catalog.Save` compares inside the lock. The sheet closes, asks, or offers **Save as New Connection**. A deleted ID stays deleted on every way in.
- **An arriving deletion:** the engine asks the Keychain, without reading a key, for each connection that would go. "No key" removes it with its sign-ins; a key or no answer marks it. The removal of sign-ins is noted before the merge, so a locked Keychain or an end of Portty only delays it.
- **Marked and kept:** they work as before here. iCloud gets only the deletion, also into a full one, and they never count as `Live`. A kept one survives Remove from iCloud and turning on again.
- **The page:** a banner for one or several, **Keep on This Mac** there and right before **Edit…**, the hints **deleted elsewhere** and **not synced**, the line in the sheet.
- **The delete question:** `deleteBody` builds it for sync off, off but on before, and on. With sync never on, every text is as before.
- **Open tabs:** a reconnect uses the edited details and doesn't send the sign-in saved for the old server; once the connection is gone, it says so and doesn't connect.

## Commits

| Commit | What |
| --- | --- |
| d32017ab | feat(32-06): a save asks before it writes over a change, and never revives a deletion |
| bd7471b0 | feat(32-06): a deletion from another Mac never takes this Mac's own private key |
| 3d9c11a2 | feat(32-06): the delete question says what it does on the other Macs |
| 467e62a0 | test(32-06): the state after another account also says that sync was on |

## Results

| Check | Result |
| --- | --- |
| Go with `-race -short`, all packages but internal/desktop, daemon and relay | 16 packages pass, 4 without tests; the root package failed once in `TestAccount_ChangedTellsThePage`, which compared the whole state and didn't know the new field `ever` |
| The root package again after that fix (467e62a0, tests only) | pass, 167 s |
| internal/daemon, internal/relay, each alone | pass, 262 s and 127 s |
| `go vet ./...` | clean |
| TestConverge_Random | 500 seeds with `-race` in the full run; 1,000 more (from 10001 and 20001) without |
| The plan's tests of Task 2, `-race -count=3` | pass |
| The tests of open tabs and of deleting, `-race -count=3 -cpu 1,4` | pass |
| Full vitest, 2 workers | 192 files, 4001 tests pass |
| Frontend build, `tsc --noEmit` | exit 0 |
| The share removal, brand and traceability gates | clean |

A guest was running during all of the Go runs: it started after they did. Playwright and internal/desktop weren't run.

Each task's tests were written with its code and didn't compile without it, so there was no separate failing run.

## Deviations from Plan

1. **The save takes the opened values, not a time** (`seen`, null writes over). A time can't say whether a value really differs. So there is no `UpdatedAt` in `Entry`, and the plan's pattern `updatedAt` isn't in ConnectionSheet.tsx.
2. **`DeletedNoticeSeen` takes the IDs that were shown,** so a mark that comes meanwhile isn't counted as seen.
3. **A key saved between the question and the merge stays.** The connection is gone then, and the note stays too, so its other sign-ins stay as well as long as the key does.
4. **`OwnKeys` asks a locked Keychain once in a pass,** not once for each connection. A Keychain that doesn't answer can hold a pass for about 10 seconds.
5. **A mark made without an answer stays the user's choice,** also when the Keychain later says there is no key.
6. **32-08's sentence about iCloud Keychain has its place in `deleteBody`, but no input yet:** a parameter nothing uses would only be guessed.
7. **`ICloudState.ever` is new,** because "off, but on before" has its own sentence.
8. **The random test** has saved sign-ins and Keep as steps, and all Macs meet twice in a run; before, a mark hardly ever came up. A seed is another run than in 32-04 and 32-05.
9. **The tests of open tabs are in app_icloud_test.go,** not app_ssh_test.go. RegenerateKeyModal.tsx needed no change; Sidebar.tsx did.

## Not checked

- **Two real Macs** (M-291, the owner in 32-10).
- **The look of the banner and hints, and VoiceOver** (32-09).
- `Save` for an ID that isn't in the list still creates it when no opened connection is given. Only tests do that; the sheet always gives one.

## For the merge and the next plans

- **New signatures:** `Catalog.Save(conn, seen)`, `Catalog.Merge(cloud, keys)`, `SaveConnection(c, opened)`. A branch with another call of them doesn't compile until it is given the new argument.
- 32-07 and 32-08: `Engine.forget` is the one place that removes sign-ins because of another Mac. What goes into iCloud Keychain must not make `OwnKeys` say "saved".
- A test with an SSH tab that reconnects has to set `PORTTY_TEST_DAEMON_SOCKET`, or its supervisor waits about 30 seconds for a daemon in the test's empty HOME.
- TESTING.md: counts in Section 2 (Go 344, total 550) and the newest note will conflict with any branch that adds tests: recount, keep both notes. M-291 is new.
- STATE.md, ROADMAP.md and REQUIREMENTS.md are untouched, as told.

## Self-Check: PASSED

The files named above exist and the four commits are on the branch.
