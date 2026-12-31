---
phase: 32-icloud-sync-and-v3-0-0-release
plan: 07
subsystem: sync
tags: [icloud-keychain, saved-sign-ins, private-key, keychain, background-service, react]
status: complete

requires:
  - phase: 32-06
    provides: "a connection that is shared, marked or kept; OwnKeys; RemoveSaved as the one place that removes own sign-ins"
provides:
  - "keychain.ReadSynced, WriteSynced, NoteSynced, DeleteSynced: items of iCloud Keychain in Portty's group; keychain.ErrNoAccess"
  - "sshconn.SyncState: what is where for each kind, from notes alone; sshconn.TurnSyncOn: turns a switch on, all or nothing"
  - "POST /ssh-signins on the socket; APIVersion and SignInAPI 8"
  - "App.SyncSignIn; SavedSignInResult.states and .syncedKinds"
  - "The switches in the connection's sheet and the question when iCloud Keychain has another one"
affects: [32-08, 32-09, 32-10]

actuals:
  tokens: 44749
  tasks: 3
  commits: 3
commits: 3
plan_head_before: ce5116e8923ba7fb1b348dff15ad505e91ede74e
plan_head_after: 11f1f7102ebd2f9f3415db2fb91aa7f219a61b70

tech-stack:
  added: []
  patterns:
    - "One table (states in internal/sshconn/synced.go) says which of the two copies counts, for the sheet and for a sign-in"
    - "Several Keychain items change through rewrite: each must be as it was read, is read back, and a failure puts all back"
    - "Two Macs in a test are two background services with a Keychain each and one folder as iCloud Keychain"

key-files:
  created:
    - internal/keychain/synced.go
    - internal/keychain/synced_darwin.go
    - internal/keychain/synced_test.go
    - internal/sshconn/synced.go
    - internal/sshconn/synced_test.go
    - internal/daemon/ssh_signins.go
    - internal/daemon/ssh_signins_test.go
    - frontend/src/components/__tests__/ConnectionSheet.icloud.test.tsx
  modified:
    - internal/keychain/keychain.go
    - internal/sshconn/signin.go
    - internal/sshconn/key.go
    - internal/sshconn/target.go
    - internal/daemon/types.go
    - internal/daemon/api.go
    - internal/daemon/client.go
    - internal/testutil/sshd.go
    - app_ssh.go
    - app_ssh_secrets_test.go
    - frontend/src/components/ConnectionSheet.tsx
    - frontend/src/lib/signInCopy.ts
    - frontend/src/style.css
    - TESTING.md

key-decisions:
  - "An own private key is used in every state, also where the switch is on; iCloud's is used only on a Mac without one"
  - "A switch is there for a connection that is shared, or for a sign-in that is already in iCloud Keychain"
  - "The write ID is in the readable note and inside the item, so the ID and the content are read together"

requirements-completed: [] # SYNC-03 and SYNC-05 close in 32-12

completed: 2026-12-31
---

# Phase 32 Plan 07: Sign-ins on All the User's Macs Summary

**A switch in the connection's sheet puts a password, a key passphrase, or a private key with its passphrase into iCloud Keychain, and the other Mac's background service signs in with it. Each Mac's own copy stays. Where the two differ, the user says which one stays. All of this ran on stand-ins: no real Keychain and no iCloud was touched, so whether macOS does the same is open until 32-09 and 32-10.**

**No build for the owner's Macs before 32-08:** a switch can't be turned off yet, and deleting a connection leaves its item in iCloud Keychain.

## What was done

- **The item:** a new one with its own service name in Portty's group. An own item is only read; its note gets the ID of the write it was turned on with.
- **The route:** `POST /ssh-signins`, on the socket only. It writes, reads back, marks the own copy, and answers with a code. A failure at any step puts everything back.
- **Which copy counts:** one table from the notes. The own one: a switch that is off, `own`, `replaced`, `gone`, and every own private key. iCloud's: a password or key-file passphrase that is turned on here, and what this Mac has no own copy of. What it was saved for is checked for both.
- **A key and its passphrase** are one item. The key is opened in memory; the other Mac needs no key file, and its home folder may have another name.
- **An own password follows** the one another Mac put there, after the server accepted it. A private key never does.
- **The sheet:** a switch for each kind, off at first, with the line of its state, errors below it, and the question with **Cancel** in focus.

## Commits

| Commit | What |
| --- | --- |
| 7b745dd1 | feat(32-07): a password picked on one Mac signs in on the other |
| 70807390 | test(32-07): a private key picked on one Mac signs in on the other |
| 11f1f710 | feat(32-07): two different sign-ins: the user says which one stays |

## Results

| Check | Result |
| --- | --- |
| Go with `-race -short`, all packages but internal/desktop, daemon and relay | 17 packages pass, 4 without tests |
| internal/daemon alone | pass, 399 s |
| `go vet ./...`, `tsc --noEmit` | clean |
| `TestSyncSignIn_*` and four of `TestSyncKey_*`, `-race -cpu 1 -count=3` | pass |
| vitest: the sheet, App.connections, App.icloud, signInCopy | 5 files pass |
| The share removal, brand and traceability gates | clean |
| **internal/relay, the full vitest, the frontend build** | **not run** |

A guest started in the VM during the Go run. The rest then waited 30 minutes for a quiet Mac, which didn't come. internal/relay was stopped early, so it has no result. To run, from the root of the worktree:

```
GOTOOLCHAIN=go1.26.11 go test -race -short -count=1 ./internal/relay
(cd frontend && npx vitest run --maxWorkers=2 && pnpm run build)
```

**Not test first:** the code came before its tests, so there was no failing run. Nearly all Go code of Tasks 2 and 3 is in the first commit; their own commits add the tests and the question.

## The prohibitions

| Prohibition | Held by | Test |
| --- | --- | --- |
| No secret leaves the background service or the sign-in | the route and the sheet have codes and notes only | `TestSecretsNowhere` (page, log, socket, processes, notes, iCloud's storage) with the switch on and with only iCloud's item; `TestSecretsNowhere_SearchWorks` |
| An existing item is never made a synced one | `synced_darwin.go` has a query and a write of its own, which own items never go through | `TestSynced_Query`, `TestSyncSignIn_OwnCopyStays` |
| Nothing goes into iCloud Keychain without the switch, nor back by itself | `TurnSyncOn` is the only writer, called by the route alone | `TestSyncSignIn_OtherMacSignsIn` (saving doesn't), `_Gone`, `_NewPassword`, `TestSyncKey_OwnKeyWins` |
| No test touches the real Keychain, iCloud or the support folder | a test binary gets stand-ins and is refused before any call of macOS | `TestSynced_StandIn`, `TestKeychain_TestBinary` |

## Deviations from Plan

1. **An own private key also counts where its switch is on.** UI-SPEC's table names iCloud's there. Both are the same then, and this way "the own key wins" has no exception.
2. **The note has a fourth line, `passphrase`,** for a key that has its passphrase with it. The switch's name depends on it, and a note is all the sheet reads.
3. **The write ID is also inside the item.** Read apart, the note and the content could be from two writes.
4. **A key file's path over 100 bytes** isn't rewritten for another home folder, because ssh cuts it there. Its passphrase then fits only where the home folder has the same name; the other Mac asks.
5. **A key saved on a Mac whose passphrase is only in iCloud Keychain** takes the passphrase along, or the new pair couldn't be opened.
6. **A marked or kept connection has no switch,** as it isn't synced, unless that sign-in is in iCloud Keychain already.
7. **The tab's line** for an item with other details stays the one of Phase 29; the sheet says **This Mac reaches the server with other details, so Portty asks.**
8. **Own words for three errors** that UI-SPEC doesn't have: `changed`, `no_access`, `unreachable`. No managed setting is read and no switch is blocked for one, as decided.
9. **`SSHD.SetPassword`** is new in the test server. app_icloud.go, App.tsx and key_test.go needed no change.

## Known limits

- A Keychain that stops answering in the middle can't be put back either (`shortcut:` in synced.go). No private key is lost and no half pair is in iCloud Keychain; the sheet shows the state that is left.
- When iCloud Keychain's side is locked, the sheet says that it couldn't check, also about the own copy. Sign-ins go on with the own copy.

## Not checked

- **The real iCloud Keychain** in a signed build, its status numbers and the text for them (32-09).
- **Two real Macs** (M-292, the owner in 32-10).
- **The look of the switches and what VoiceOver says** (32-09).
- internal/relay, the full vitest and the frontend build (see Results); internal/desktop and Playwright weren't run either.

## For the merge and the next plans

- **32-08, turning off:** `KindState` has all it needs. In ConnectionSheet.tsx a switch that is on is `blocked`; the question for turning off takes that place. The own note's third line has to go when a switch is turned off here, or the state is `gone`.
- **32-08, removing:** **Remove…** shows only for own copies, and `RemoveSaved` and `Engine.forget` leave iCloud's items alone (`TestOwnKeys_NotSynced`). The plan's check that `DeleteSynced` has three callers will find one more: `rewrite`, which takes back its own write.
- **32-09:** the background service logs `ssh-signins: kind action: code, error` with macOS's status number.
- **API 8:** the app asks an older service nothing about sign-ins and shows its line. The handoff version is unchanged.
- TESTING.md: counts in Section 2 (Go 347, vitest 193, total 554) and the newest note will conflict with any branch that adds tests: recount, keep both notes. M-292 is new.
- STATE.md, ROADMAP.md and REQUIREMENTS.md are untouched, as told.

## Self-Check: PASSED

The files named above exist and the three commits are on the branch. The three runs named under Results are open.
