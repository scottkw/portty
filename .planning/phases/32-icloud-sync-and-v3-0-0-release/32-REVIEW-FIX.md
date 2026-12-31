---
phase: 32-icloud-sync-and-v3-0-0-release
fixed_at: 2026-12-31
review_path: .planning/phases/32-icloud-sync-and-v3-0-0-release/32-REVIEW.md
iteration: 1
findings_in_scope: 11
fixed: 11
skipped: 0
status: all_fixed
---

# Phase 32: Code Review Fix Report

**Source review:** `32-REVIEW.md` (960cb433)
**Iteration:** 1

**Summary:** the 3 warnings and the 8 infos are done, none is skipped. IN-05, IN-06 and IN-08 change nothing that a user can notice. WR-01, WR-02, WR-03, IN-01, IN-02, IN-03, IN-04 and IN-07 change logic: fixed, requires human verification. Each of them has a test that failed before the fix; what differs is said at the finding.

Everything ran in the isolated worktree `wt-3204` (branch `gsd/v3.0-32-04`), not in the main checkout. No test touches the real Keychain, iCloud Keychain or iCloud's storage, and nothing was seen in the real app.

## Fixed Issues

### WR-01: A sign-in that reaches iCloud Keychain after its connection was deleted stays there

**Commit:** d5b97d02
**Applied fix:** every deletion of a shared connection on this Mac leaves a note once sync was ever on, with the Apple Account and the time. The deletion runs under the engine's lock, so no pass in between drops the note. Portty looks for the item in the pass that sends the deletion, at the first pass of a launch, and then at most once an hour, also after a refusal. Finding one kind doesn't end it. After 30 days there is a last look and the note goes.
**The 30 days** count from when iCloud first has the deletion, not from the deletion itself. With sync off for months the note would otherwise be over before it was of any use, and the delete question ("it's also deleted ... if you turn sync on again") would be untrue.
**No switch for a connection that another Mac deleted:** it was possible before, in the sheet and through the daemon's route. The route now refuses to turn one on unless the connection is live and shared. The sheet shows only a switch that is already on, so that it can be turned off (UI-SPEC: a switch that is on can always be turned off).
**The delete question** stays as it is. Each sentence is also true for an item that arrives later, a private key too. It doesn't mention that case.
**Known limit:** iCloud Keychain switched off on the deleting Mac (32-08-SUMMARY.md, deferred-items.md, for the release notes).
**Test:** `TestLater`, `TestDeleteConnection_ItemsArriveLater`, `TestSyncSignIn_DeletedElsewhere`, one case in `ConnectionSheet.icloud.test.tsx`. `TestLater` uses the new interface, so it could not be run against the old code; the other three failed before the fix.

### WR-02: A second turn-on doesn't wait for the storage of the new Apple Account

**Commit:** 8e3bb63f
**Applied fix:** every turn-on waits for a notice of the storage, at most 10 seconds, and only a notice since the last pass counts. A pass that was about to run when sync is turned on is left to the one that waits.
**What stays:** if macOS exchanges the storage later than 10 seconds after the turn-on, the pass reads what is there. The notice of the account change then turns sync off, as before.
**Test:** `TestAccount_AnotherWaits`

### WR-03: A refused removal of the copy isn't taken back in iCloud's storage

**Commit:** 1d58cad5
**Applied fix:** after a refused write the removed keys go back with their text and the markers go out, before the state is restored, and only while the Apple Account is the same. A value that was no text can't be put back; no Portty can use one.
**Test:** one row (sync on and off) and two cases in `TestRemove_NoIdentity`, with a storage that takes the write and then fails. The case with another account passed before the fix too: it guards the new write.

### IN-01: Turning off in the background service and `follow` in the app can cross

**Commit:** 22e63078
**Applied fix:** right before `follow` writes, it compares the own item's note with the one it saw, not only the content. If the switch was turned off meanwhile, nothing is written.
**What stays:** the moment between that read and the write. The two are different processes, and the Keychain has no compare-and-write.
**Test:** `TestSyncOff_BeforeTheWrite`

### IN-02: The delete question can say that sync is off while it is on

**Commit:** 45456a1b
**Applied fix:** until the first answer about the sync the question says **Checking…** and **Delete Connection** can't be pressed. A marked or kept connection needs no answer. New row in 32-UI-SPEC.md.
**Test:** two cases in `App.icloud.test.tsx`. The one for a kept connection passed before the fix too: it guards against waiting without need.

### IN-03: The first turn-on in a launch usually waits the whole 10 seconds

**Commit:** 065d4f0c
**Applied fix:** a notice that came before the storage was started is remembered with the Apple Account of that moment, and passed on at the start if the account is still the same. It never counts once macOS has said in this launch that the identity changed. Later turn-ons wait as in WR-02.
**Unproven:** that the storage's first notice really comes before the turn-on on a real Mac, and so that the wait gets shorter. The lines that connect this to macOS can't run in a test. If it doesn't come, Portty waits as before.
**Test:** `TestICloud_EarlyNotice`, `TestAccount_SpokeBefore`. Only the first one was seen failing; the second one tests the loop, which already did the right thing with a notice at the start.

### IN-04: A failed read of the storage counts as an empty iCloud

**Commit:** 6ce19044
**Applied fix:** `Store.Read` returns an error. The pass ends with it, sends nothing and changes neither the list nor the state. Removing the copy, and counting what is only in iCloud, say that iCloud isn't available.
**Test:** `TestSync_FailedRead`, `TestICloud_BridgeRefusesInTests`

### IN-05: `POST /ssh-signins` can hold the handoff's gate for longer than it waits

**Commit:** 9cd87780
**Applied fix:** comments only, in `ssh_signins.go` and at `freezeGate`. The handoff rolls back and the old service goes on, so an update loses nothing. Outside the gate the service could end in the middle of a change.
**Test:** none

### IN-06: For SFTP tabs the app itself reads the secrets

**Commit:** 3e379590
**Applied fix:** two comments in `app_ssh.go` and the rule in 32-UI-SPEC.md. The check two-sign-in in 32-09-PLAN.md has an SFTP tab with a sign-in that is only in iCloud Keychain.
**Test:** none

### IN-07: A failed rename puts the path with the user's home folder into the sentence and the log

**Commit:** a211b1db
**Applied fix:** `withoutPath` handles `*os.LinkError`. Saving a connection uses it too: its error showed the whole path before, for every kind of failure.
**Test:** `TestWithoutPath`, `TestSaveConnection`

### IN-08: `Outcome.Refused` is read by no code but tests

**Commit:** 12d737e8
**Applied fix:** removed. `TestSync_KeysAndOddValues` asks the status instead, which the page reads too, and checks the same number twice as before.
**Test:** `TestSync_KeysAndOddValues`

## Checks at the end

All in the worktree, on 12d737e8, Go 1.26.11.

| Check | Result |
|-------|--------|
| `go test -race` internal/cloudsync | pass, 42 s |
| `go test -race` root package | pass, 204 s |
| `go test -race` internal/sshconn, internal/keychain | pass, 410 s and 1 s |
| `go test -race` internal/daemon, only the sign-in route and one handoff limit | pass, 64 s |
| `TestAccount_*` with `-race -cpu 1 -count=8`, and together with `TestSync_*`, `TestSetICloud*`, `TestICloud_*` with `-race -count=8` | pass (at IN-03) |
| vitest, whole | 4095 pass in 193 files |
| `tsc --noEmit`, `go vet ./...` | clean |
| check-share-removal.sh, check-brand.sh, check-traceability-paths.sh | clean, 471 paths |

**Not run:** the whole of internal/daemon and internal/relay, Playwright, the app, a VM, a real Mac.

---

_Fixer: Claude (gsd-code-fixer)_
