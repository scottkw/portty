---
phase: 32-icloud-sync-and-v3-0-0-release
plan: 05
subsystem: sync
tags: [icloud, key-value-store, settings, status, limits, react]
status: complete

requires:
  - phase: 32-04
    provides: "cloudsync.Engine, Catalog.Merge, the bridge, testutil.Cloud and the switch"
provides:
  - "Engine.Status: one case with its number and date; lib/syncCopy.ts: every text of the group"
  - "Engine.FirstAccount, Notice, DismissNotice, Active, OnlyInICloud, RemoveCopy; Store.HasCopy"
  - "room.go: 1,000 keys, 128 KB in all, 4 KB for one record, and what goes first"
  - "remove.go: turn-on IDs (on.) and markers (rm.)"
  - "Catalog.Held; Merged.Live, TooLong and Arrived"
  - "Bindings DismissICloudNotice, ICloudOnlyCount, RemoveICloudCopy; ICloudStatus with all its fields"
affects: [32-06, 32-07, 32-08, 32-09, 32-10]

actuals:
  tokens: 42156
  tasks: 3
  commits: 5
commits: 5
plan_head_before: 4f8e7e4c7974bd4fa0982e6c9ae6d1ed018f6b04
plan_head_after: bf0643f6bb7ecbd7d86044272a3b89c2e7590b34

tech-stack:
  added: []
  patterns:
    - "Go gives a case, the page has the words; a text says only what this Mac has seen"
    - "App reads iCloud's state and hands it to Settings: one reader for the banner and the group"

key-files:
  created:
    - internal/cloudsync/room.go
    - internal/cloudsync/remove.go
    - internal/cloudsync/account_test.go
    - internal/cloudsync/room_test.go
    - internal/cloudsync/remove_test.go
    - frontend/src/lib/syncCopy.ts
    - frontend/src/lib/__tests__/syncCopy.test.ts
  modified:
    - internal/cloudsync/engine.go
    - internal/cloudsync/state.go
    - internal/sshconn/merge.go
    - internal/testutil/cloud.go
    - app_icloud.go
    - icloud_darwin.go
    - icloud_darwin.m
    - frontend/src/App.tsx
    - frontend/src/components/SettingsSheet.tsx
    - TESTING.md

key-decisions:
  - "macOS's notice of another account turns sync off by itself only if this Mac's own account wasn't away in this launch and isn't new"
  - "A connection that is in iCloud loses its place when a turn-on ID or a deletion needs the room"
  - "A Mac that hears of a removal takes only those records away that its own list has"
  - "The removal can't be confirmed until it is known how many connections only iCloud has"

requirements-completed: [] # SYNC-01, SYNC-02 and SYNC-05 close in 32-12

completed: 2026-12-31
---

# Phase 32 Plan 05: What Settings Says of iCloud, and Removing the Copy Summary

**Settings names one state of the sync from what this Mac knows, another account or a removal turns sync off before anything is merged, what doesn't fit is counted, and Remove from iCloud empties the copy while every Mac keeps its list. There is no state "Blocked": the fact managed-read is PARTIAL. No real iCloud was touched.**

## What was done

- **The status:** `Engine.Status` picks the case, in the order of UI-SPEC section 2. `syncCopy.ts` has the words, with a singular for every number. VoiceOver hears another case, not another date.
- **No identity:** nothing is written. Sync that was turned on without one takes the first account that appears, says so before, and waits for the storage's first notice or 10 seconds.
- **Another account:** looked for before and after each read. Then sync is off, nothing is merged or written, and a banner stays until it was seen, also after a restart.
- **No room:** markers, turn-on IDs, deletions, known connections, new ones, each by key, so all Macs leave out the same ones. macOS's own word of no room shows without a number until something was written again.
- **Remove from iCloud:** a marker with the turn-on IDs, then every record goes. The other Macs turn off when they find their ID, and take away what they had still sent unless somebody started again. A lost marker is written again at the next launch.

## Commits

| Commit | What |
| --- | --- |
| 523310e0 | feat(32-05): Settings says what this Mac knows of its iCloud sync |
| 8fdd6f3a | feat(32-05): what doesn't fit into iCloud stays here, and is counted |
| cb43792b | feat(32-05): Remove from iCloud empties the copy, and every Mac keeps its list |
| 5beef67c | fix(32-05): a removal that iCloud refuses gets the one sentence for it |
| bf0643f6 | feat(32-05): the status names an organization that may block iCloud, and nothing more |

## Results

| Check | Result |
| --- | --- |
| Go with `-race -short`, all packages but internal/desktop, daemon and relay | 17 packages pass, 4 without tests (`-p 2`; a guest started during it) |
| internal/daemon, internal/relay, each alone | pass, 293 s and 259 s; a guest started during each |
| `go vet ./...` | clean |
| TestConverge_Random from four more seeds; the app's sync tests 10 times with `-cpu 1` and 10 times at full width | pass |
| Full vitest, 2 workers, before the last two commits | 192 files, 3958 tests pass |
| After them: syncCopy, SettingsSheet.icloud, App.icloud | 3 files, 32 tests pass |
| Frontend build | exit 0, before the last two commits |
| `tsc --noEmit`; the share removal, brand and traceability gates | clean on the last code commit |

**Not run:** the full vitest and the frontend build on the last code commit: a guest was running and the 30 minutes were over. Since the full run the page changed only by one sentence in syncCopy.ts. Playwright and internal/desktop weren't run.

Each task's tests were written with its code and didn't compile without it, so there was no separate failing run. Three faults came out of them: a pass could take a new account without the wait, a crafted marker of 170 KB pushed every connection out of iCloud, and an existing test refused the first way Settings was closed.

## Deviations from Plan

1. **internal/sshconn/merge.go is changed** though the plan doesn't list it: `Held` (which records the list has) and the fields `Live`, `TooLong`, `Arrived`. Only that package may look into a record.
2. **A deletion longer than 4 KB is sent without unknown fields.** Before, it was never sent, and the connection would have stayed on the other Macs.
3. **The account is looked at a third time right before writing.**
4. **App reads the status, not Settings,** because the banner needs it too. Three SettingsSheet tests lost their fake for it.
5. **With sync off after a removal** a launch reads once and may write the lost marker (UI-SPEC asks for it). Otherwise sync off asks only `HasCopy`; `TestSync_OffSendsNothing` is unchanged.
6. **If iCloud can't be asked, the question shows the failure at once** and can't be confirmed.
7. **The random test** also removes the copy and starts Portty again. `TestSync_OtherAccount` went into account_test.go, since another account now turns sync off.

## Decided here

- **No "Blocked by management", row 2 of the UI-SPEC.** Fact managed-read is PARTIAL: a program sees the setting right at its start, but a running one never saw it come, change or go within 20 to 30 s. The plan needs it at every pass, so the UI-SPEC's "If it fails" applies: row 6 ends with "or your organization may block it", and no switch is blocked. The fact also names two other ways, to read the file itself or to read once at the start. Whoever wants one of them has to decide it; a real profile is unproven.
- **macOS's notice "account changed" with an identity that still compares equal** turns sync off, as planned, but not while this Mac's own account was away in this launch, is the first one, or sync was only just turned on. Otherwise signing out and in again would turn it off.
- **A known connection can lose its place in iCloud,** to a turn-on ID or a deletion. UI-SPEC says connections in iCloud go on syncing; the plan's order and its limit for every pass ask for this. It takes a list near 1,000 keys. It stays on each Mac and is counted. What is longer than 4 KB isn't counted against the limits.
- **A Mac that hears of a removal** takes away only records its own list has, so a marker can't delete another Mac's.

## Not checked

- **The bridge has never run.** Whether a kept account compares equal at all decides much: if it doesn't, sync now turns itself off at the first pass and says another account, instead of doing nothing silently. First run: 32-09 without an account, 32-10 with one.
- Whether macOS gives the account notice at a launch after signing out and in while Portty was closed. If so, sync turns off with that banner although the account is the same. Nothing is lost; the user turns it on again.
- Whether 128 KB syncs, and what macOS does past its own limit.
- How the group, the dialog and the banners look, and VoiceOver (32-09).

## For the merge and the next plans

- `testutil.CloudMac.Start` and the app's `Start` take a notice with a reason; tests that run beside the app change the account with `SignIn`, not `Token`.
- `Engine.Pass` does nothing for a first account until `FirstAccount` took it.
- `cloudsync.Merged` users: `Live` has to be right for whatever 32-06 adds (a marked or kept connection must not be `Live`), or `room` could take a record out.
- TESTING.md: the counts at the top of Section 2 and the newest note will conflict with any branch that adds tests: recount, keep both notes. M-290 is new.
- 32-06 has the same question for iCloud Keychain's managed setting: the fact covers both. 32-09's check managed-setting has to look for the other text.
- STATE.md, ROADMAP.md and REQUIREMENTS.md are untouched, as told.

## Self-Check: PASSED

The files named above exist and the five commits are on the branch. The two runs named as not run are still open.
