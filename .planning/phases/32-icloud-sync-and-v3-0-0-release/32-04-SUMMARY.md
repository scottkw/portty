---
phase: 32-icloud-sync-and-v3-0-0-release
plan: 04
subsystem: sync
tags: [icloud, key-value-store, merge, ssh, settings, objective-c]
status: complete

requires:
  - phase: 28-03
    provides: "connections.json with stable IDs, updatedAt, tombstones and unknown fields kept"
  - phase: 32-02
    provides: "The entitlement for iCloud's key-value storage and its profile"
provides:
  - "internal/cloudsync: Store, Engine (Pass, TurnOn, TurnOff, On), Outcome, KnownKey, icloud-sync.json"
  - "Catalog.Merge: the one rule for which record wins and what is sent"
  - "iCloudStore: the bridge to NSUbiquitousKeyValueStore; it refuses in a test binary"
  - "testutil.Cloud: an iCloud for tests, with Macs that are offline, late, quiet or lose a write"
  - "The switch in Settings, ICloudStatus, SetICloudSync, the events connections:changed and icloud:changed"
affects: [32-05, 32-06, 32-07, 32-08, 32-09, 32-10]

actuals:
  tokens: 31300
  tasks: 3
  commits: 4
commits: 4
plan_head_before: d8dd041553c32ed6ad464e3926e8a981cc609ca1
plan_head_after: 3d982d66b30954cf0e5ecc8baf3417237216530f

tech-stack:
  added: []
  patterns:
    - "sshconn knows records and never an iCloud key; cloudsync knows keys, account and time and never looks inside a record"
    - "One goroutine does the passes; everything else only asks for one"
    - "A random test runs from a printed seed and writes down its steps"

key-files:
  created:
    - internal/cloudsync/engine.go
    - internal/cloudsync/state.go
    - internal/cloudsync/engine_test.go
    - internal/cloudsync/state_test.go
    - internal/cloudsync/converge_test.go
    - internal/sshconn/merge.go
    - internal/sshconn/merge_test.go
    - internal/testutil/cloud.go
    - app_icloud.go
    - app_icloud_test.go
    - icloud_darwin.go
    - icloud_darwin.m
    - icloud_darwin_test.go
    - frontend/src/components/__tests__/SettingsSheet.icloud.test.tsx
    - frontend/src/components/__tests__/App.icloud.test.tsx
  modified:
    - internal/sshconn/catalog.go
    - app.go
    - app_ssh.go
    - app_sftp.go
    - frontend/src/App.tsx
    - frontend/src/components/SettingsSheet.tsx
    - frontend/src/wailsjs/go/main/App.d.ts
    - frontend/src/wailsjs/go/main/App.js
    - TESTING.md

key-decisions:
  - "The page's ListConnections asks for a pass: the page calls it at launch and on every focus, so no further binding is needed"
  - "A broken record in iCloud stays until this Mac has a later edit or a deletion for it; one without a readable time counts as the oldest; one of a newer Portty stays in any case"
  - "What the other Macs would refuse isn't sent, records over 4 KB included"
  - "With another account, or one that appears only after turning on, a pass does nothing (32-05 says what happens then)"

requirements-completed: [] # SYNC-01 and SYNC-02 close in 32-12

duration: about 60 min, half of it waiting for a quiet Mac
completed: 2026-12-31
---

# Phase 32 Plan 04: One Saved Connection Travels Between Two Macs Summary

**A switch in Settings shares connections.json through iCloud's key-value storage: one pass at a time, one written merge rule, and 500 random runs on three Macs in which nothing is lost and nothing comes back. No real iCloud was touched; the bridge has only been compiled.**

## What was done

- **The switch:** Settings, General, group **iCloud**, right before Terminal Plugins. Off at first, back with a sentence when the choice can't be stored.
- **A pass** (`Engine.Pass`): account, read, account again, merge, one write. Launch, reading the list (launch and focus of the page), a wake, iCloud's notice, saving, deleting and **Never** in an SFTP tab ask for one. Any number of wishes during a pass lead to one more. After the first turn-on it waits for iCloud's first notice, at most 10 seconds.
- **The merge** (`Catalog.Merge`): a deletion wins; then the later time; at equal times the record that is greater in one fixed form wins on every Mac. iCloud gets only what it lacks, has older, or has as the loser at equal times.
- **What is refused:** everything a save here would refuse, repeated fields, bytes that aren't UTF-8, over 4 KB, times that can't be read or lie after 9998, IDs of another form, unknown formats. Each alone; the others go on.
- **The bridge:** storage, observer and identity on the main thread. Texts cross as base64, so one odd value can't spoil the rest. Only keys of Portty's form are handed to macOS.

## Commits

| Task | Commit | What |
|---|---|---|
| 1 | `79d99075` | Switch, engine, bridge, page, testutil.Cloud |
| 2 | `cf6c803f` | The merge rule and what is refused |
| 3 | `d8f0257b` | Offline, late, any order |
| end | `3d982d66` | A comment in merge.go |

## Results

| Check | Result |
|---|---|
| The plan's named tests, with `-race -short` | all pass; Task 3's three times in a row, `TestConverge_Random` in 9 to 14 s |
| The app's sync tests, 30 times each at full width and with `-cpu 1` | pass |
| Full Go race run without internal/desktop (untouched) | 17 packages pass; internal/daemon and internal/relay each failed one timing test at a load of 25 to 40 |
| These two packages again, alone, at a load under 8 | pass (300 s and 211 s); both tests also ten times in a row |
| `go vet ./...` | clean |
| Frontend | 191 files, 3932 tests; tsc and the build pass |
| Gates | share removal, brand and traceability (461 paths) clean |

The two are `TestRelay_PasteBacklogKeepsPonging` (a pong after 1.5 s, the limit is 1 s) and `TestHandoff_LostSSHSession` (it counts the server's shells right after the link is up). In an earlier run at a load of 17, `TestSFTP_SavedSignIns` in internal/sshconn had no answer in time; alone and in the full run it passes. Neither the tests nor the code they check is changed here.

The tests of each task failed before the code was there: Task 1 didn't compile, and most of Task 2's failed against Task 1's simple merge, each rule among them (TestMerge_BothListsAreKept passed already). Task 3's tests passed at once: the random test found nothing to repair in its 500 seeds and six more blocks of 500. That it can fail, and fails again at the same seeds with its steps printed, was seen by tightening its own limit for a moment.

## Deviations from Plan

1. **`change` got no way to pass an error out of its edit.** `Merge` has no such error, and `SetOffer` already shows the way for 32-06: a variable of the caller.
2. **`ListConnections` asks for a pass** instead of a new call from the page at focus. The daemon's **Never** reaches iCloud right away too, because the page reads the list again after it.
3. **`iCloudStore` has a fifth method, `Start(notice)`**, in the app's own interface; `cloudsync.Store` has the four of the plan.
4. **Unknown keys are left out by the engine,** not by the bridge, so that the tests cover it. A key that begins with `c.` and isn't an ID counts as refused; other keys are ignored.
5. **The second look at the account** (planned for 32-05) is already in `Pass`: one line, and it is about foreign records.
6. **Two seams in catalog.go for tests:** the clock field is exported (`Catalog.Now`), and `sshconn.SyncFile` lets the random test not wait for the disk 15,000 times (one minute instead of 13 seconds).
7. **`icloud:changed` is sent after the switch, and nobody listens yet.** The status row of 32-05 will.
8. Three existing SettingsSheet tests know the new binding.

## Not checked

- **The bridge has never run.** It compiles without a warning. First run: 32-09; real iCloud: 32-10.
- Whether macOS gives a first notice when iCloud is empty. If not, the first pass comes after 10 seconds.
- Whether the kept account can be compared after a restart or a macOS update (PHASE-32-FACTS, fact 4). If not, passes do nothing.

## For the merge and for 32-05 and 32-06

- **No build for real Macs with sync on before 32-06.** Until then an arriving deletion leaves the connection's saved sign-ins in the Keychain and doesn't tell an open SFTP tab, and it doesn't ask before a connection with an own private key goes.
- Sync that was turned on without an iCloud identity stays silent, also when an account appears, until it is turned off and on again (32-05).
- A record over 4 KB stays on this Mac without a word; `Merged` doesn't count it yet (32-05, room.go).
- `Merged.Refused` counts only what stays in iCloud, not what this pass writes over.
- TESTING.md: the counts at the top of Section 2 and the newest note will conflict with any other branch that adds tests: recount, keep both notes.
- `App` has the new field `cloud`; tests that make an `App` need nothing.

STATE.md, ROADMAP.md and REQUIREMENTS.md are untouched, as told.

## Self-Check: PASSED

The files named above and the commits exist; the tree is clean but for this summary.
