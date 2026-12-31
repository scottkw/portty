---
phase: 32-icloud-sync-and-v3-0-0-release
plan: 08
subsystem: sync
tags: [icloud-keychain, saved-sign-ins, private-key, delete, licence-notices, react]
status: complete

requires:
  - phase: 32-07
    provides: "TurnSyncOn, the table of the states, the switches in the connection's sheet, POST /ssh-signins"
  - phase: 32-06
    provides: "a connection that is shared, marked or kept; the delete question; Engine.forget for arriving deletions"
provides:
  - "sshconn.TurnSyncOff (off-here, off-for-all) and the outcome still_synced"
  - "sshconn.RemoveSynced(id, told): removes iCloud Keychain's items, but only kinds that the question named"
  - "App.RemoveSavedSignIn(id, told) and App.DeleteConnection(id, told); answers changed, icloud, keychain"
  - "Engine.DeletedHere and Later in icloud-sync.json: a connection deleted with sync off loses its items once the deletion is sent"
  - "scripts/notices.sh, which writes THIRD_PARTY_NOTICES.txt; TestNotices"
affects: [32-09, 32-10, 32-11]

actuals:
  tokens: 71102 # of these about 38400 are the generated THIRD_PARTY_NOTICES.txt
  tasks: 3
  commits: 3
commits: 3
plan_head_before: 37f79a546bd00bf11152218f335e5f46b616b43c
plan_head_after: 92866eccc140e550e4223248ee52a023de1bed80

tech-stack:
  added: []
  patterns:
    - "A question passes on what it named (told); the act stops with changed when there is more"
    - "A note for later is kept per account: Forget for arriving deletions (own items), Later for own ones (iCloud's items)"

key-files:
  created:
    - notices_test.go
    - scripts/notices.sh
  modified:
    - internal/sshconn/synced.go
    - internal/sshconn/signin.go
    - internal/daemon/ssh_signins.go
    - internal/cloudsync/engine.go
    - internal/cloudsync/state.go
    - app_ssh.go
    - frontend/src/App.tsx
    - frontend/src/components/ConnectionSheet.tsx
    - frontend/src/components/EditQuestionDialog.tsx
    - frontend/src/components/DesktopSetupSheet.tsx
    - frontend/src/lib/signInCopy.ts
    - THIRD_PARTY_NOTICES.txt
    - TESTING.md

key-decisions:
  - "Remove… and Delete pass on the kinds that the question named; nothing else is removed from iCloud Keychain"
  - "Of dompurify's two licences (MPL-2.0 or Apache-2.0) Portty takes Apache-2.0"

requirements-completed: [] # SYNC-04 and REL-03 close in 32-12

completed: 2026-12-31
---

# Phase 32 Plan 08: Taking a Sign-in Away Summary

**A switch can be turned off, for this Mac only or for all Macs, and Remove… and Delete Connection also take what is in iCloud Keychain. Each of them says first what the other Macs lose. The app carries the licence texts of what is linked and bundled, with one gap. All of this ran on stand-ins: no real Keychain and no iCloud was touched.**

## For the owner: licences

- **No licence found asks for more than its text.** Kinds: MIT, BSD 2-clause, BSD 3-clause, ISC, Zlib, Apache-2.0. No GPL, LGPL or other licence that asks for source code.
- **dompurify** can be used under MPL-2.0 or Apache-2.0. Portty takes Apache-2.0, which asks for its text only.
- **inwasm, closed afterwards:** `@xterm/addon-image` contains a small helper of this package without a copyright line or licence. Its repository's LICENSE is MIT (`Copyright (c) 2022, 2026 Joerg Breitbart`, read 2026-12-31), and `scripts/notices.sh` adds it.
- **sixel** and the parts of Visual Studio Code in the xterm packages also come without a licence file. Their source files say MIT and name the copyright holder; the notices have those lines with the MIT text.

## What was done

- **Turning a switch off** asks first. **Turn Off Here** leaves the other Macs alone; **Remove for All Macs** takes the item out of iCloud Keychain. In both cases this Mac's own copy is written and read back first. If iCloud's item can't be removed, the sheet says that it is still there.
- **Remove…** also shows for a sign-in that only iCloud Keychain has. iCloud's items go first, then the own ones.
- **Delete Connection** with sync on takes iCloud's items, then the own ones, then the connection. With sync off iCloud's stay. If sync was on before, they go once sync is on again under the same account and the deletion is sent.
- **A deletion from another Mac** never touches iCloud Keychain.
- **Licence notices:** 86 entries, up from 2. `scripts/notices.sh` fails when a licence is missing (tried once with a wrong path).
- **Accessibility:** the setup sheet names **System & App Protection Override** first, then the earlier names, and the **+** for an empty list. README.md doesn't name the place.

## Commits

| Commit | What |
| --- | --- |
| be25e0da | feat(32-08): a sign-in's switch can be turned off, here or for all Macs |
| d69b0b30 | feat(32-08): Remove… and Delete Connection take a sign-in out of iCloud Keychain too |
| 92866ecc | feat(32-08): complete licence notices, and Accessibility's place on macOS 27.3 |

## Results

| Check | Result |
| --- | --- |
| Root package, `-race -short`, all tests with Task 2's code (`TestSecretsNowhere` included) | pass, 270 s |
| `TestNotices`, `TestNoFakeWhoIsInRelease`, `TestGoListDeps_ReportsFailure`, with Task 3's code | pass |
| The plan's six named tests of Task 2, `-race` | pass |
| internal/cloudsync: `TestLater`, `TestRemove*`, `TestArriving*`, `TestKeep`, `TestSync_*`, `TestAccount*`, `TestConverge*`, `-race` | pass, 87 s |
| `TestSyncOff_*` and `TestSync*` in internal/sshconn and internal/daemon, `-race`, at Task 1's code | pass, 163 s and 77 s |
| New tests of sshconn, cloudsync and the root package, `-cpu 1 -count=3` | pass |
| Full vitest and the frontend build, at Task 2's code | 193 files, 4092 tests pass; built |
| DesktopSetupSheet.test.tsx, `tsc --noEmit`, `go vet ./...`, with Task 3's code | pass |
| `bash scripts/notices.sh` leaves the file as committed; 172 lines with `====` | yes |
| `tests/verify-bundle.test.sh` | 55 pass |
| The share removal, brand and traceability gates | clean |
| **The other Go packages in full; internal/daemon alone; internal/relay alone** | **not run** |

A guest ran in the VM for the whole 20 minutes of waiting. To run, one after the other, from the root of the worktree:

```
export GOTOOLCHAIN=go1.26.11
nice -n 10 go test -p 2 -race -short -count=1 $(go list ./... | grep -vE '/internal/(desktop|daemon|relay)$')
nice -n 10 go test -race -short -count=1 ./internal/daemon
nice -n 10 go test -race -short -count=1 ./internal/relay
nice -n 10 go test -short -cpu 1 -count=3 -run '^TestSyncOff_' ./internal/daemon
```

**Test first:** `TestSyncOff_*`, the Go tests of Task 2, the page's tests and `TestNotices` were seen failing before the code. **Not test first:** `TestSyncOff_DuringSignIn` (its guard came first), and `TestArriving_LeavesICloudAlone` with the other-account case of `TestDeleteConnection_SyncOffThenOn`, which pass without the new code because they check that nothing happens.

## The prohibitions

| Prohibition | Held by | Test |
| --- | --- | --- |
| Nothing in iCloud Keychain goes before the user has read that it affects the other Macs | the question comes first and passes on what it named; more there than named stops the act | `TestRemoveSignIn_Synced`, `TestSyncOff_ChangedMeanwhile`, `TestDeleteConnection_SyncedSignIns`; every text letter for letter in signInCopy.test.ts; ConnectionSheet.icloud and App.icloud tests |
| iCloud's copy stays until this Mac's own one is written and read back | `takeSynced` before the removal | `TestSyncOff_ForAll`, `TestSyncOff_Key` (a failure at every step) |
| A deletion or marker from another Mac removes nothing from iCloud Keychain | only `DeletedHere`, an act on this Mac, writes the note for later | `TestArriving_LeavesICloudAlone`, `TestLater` |
| No test touches the real Keychain, iCloud or the support folder | the stand-ins of 32-07; Portty was not started | `TestSynced_StandIn` |

## Deviations from Plan

1. **Both bindings have a second parameter, `told`.** Without it an item that arrived after the question would go unread.
2. **Two sentences about keys differ from the UI-SPEC's table.** With sync off now but on before, a key in iCloud Keychain gets the warning about the last copy, because it goes later. With sync never on, a key that stays in iCloud Keychain gets no "only copy" warning, because that would be untrue.
3. **A key's passphrase is written before the key** when an own copy is made, so that a stop in between never leaves a key that can't be opened.
4. **Files outside the plan's list:** EditQuestionDialog.tsx (its buttons can have a look of their own), and tests that the new signature or the leak search touches. `goListDeps` takes extra flags now.
5. **`DeleteSynced` is called in two places, not three:** `RemoveSynced` (Remove…, a deletion) and `rewrite` (turning off, and taking back an own write).
6. **Screen Recording's line is unchanged,** as the plan names only Accessibility. On macOS 27.3 its list is empty too and needs the **+**.

## Known limits

- **For the release notes: iCloud Keychain switched off on the Mac where a connection is deleted.** That Mac then sees no item and can remove none, and Portty can't tell that it is off. The sign-in stays in iCloud Keychain of the other Macs, and no screen of Portty names it any more. If iCloud Keychain is turned on there within 30 days, with sync on, Portty still removes it (32-REVIEW-FIX.md, WR-01).
- An own password that is older than iCloud's stays the older one when the switch is turned off or removed for all: the own copy is written from iCloud's only where there is none.
- If iCloud's item is replaced by another Mac between the own copy and the removal, it stays and the sheet says so (`still_synced`).
- The notices don't include Vite's few lines of loader code in the page, nor Go's PATENTS files.
- The new Accessibility line is about a quarter longer. M-179 allows four lines; nobody has seen it.

## Not checked

- The real iCloud Keychain in a signed build (32-09), and two real Macs (M-293, the owner in 32-10).
- internal/desktop and Playwright weren't run.

## For the merge and the next plans

- **Signatures:** a branch that calls `DeleteConnection` or `RemoveSavedSignIn` needs the second argument, in Go tests and in the page.
- **32-09:** the route's codes are now also `still_synced`; the API version stays 8. `icloud-sync.json` can have `later`.
- **After a merge that changes a dependency:** run `bash scripts/notices.sh`, or `TestNotices` fails. It needs `node_modules` and the module cache.
- **TESTING.md:** counts (Go 348, vitest 193, total 555), the newest note and M-293 will conflict with a branch that adds tests: recount, keep both notes.
- STATE.md, ROADMAP.md and REQUIREMENTS.md are untouched, as told.

## Self-Check: PASSED

The files named above exist and the three commits are on the branch. The Go runs named under Results are open.
