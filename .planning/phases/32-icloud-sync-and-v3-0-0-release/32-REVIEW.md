---
phase: 32-icloud-sync-and-v3-0-0-release
reviewed: 2026-12-31T19:54:13Z
depth: deep
files_reviewed: 41
files_reviewed_list:
  - .github/workflows/release.yml
  - app.go
  - app_icloud.go
  - app_sftp.go
  - app_ssh.go
  - build.sh
  - build/entitlements.plist
  - frontend/src/App.tsx
  - frontend/src/components/ConnectionSheet.tsx
  - frontend/src/components/ConnectionsGroup.tsx
  - frontend/src/components/DesktopSetupSheet.tsx
  - frontend/src/components/EditQuestionDialog.tsx
  - frontend/src/components/SettingsSheet.tsx
  - frontend/src/components/Sidebar.tsx
  - frontend/src/lib/connections.ts
  - frontend/src/lib/signInCopy.ts
  - frontend/src/lib/syncCopy.ts
  - icloud_darwin.go
  - icloud_darwin.m
  - internal/cloudsync/engine.go
  - internal/cloudsync/remove.go
  - internal/cloudsync/room.go
  - internal/cloudsync/state.go
  - internal/daemon/api.go
  - internal/daemon/client.go
  - internal/daemon/ssh_signins.go
  - internal/daemon/types.go
  - internal/keychain/keychain.go
  - internal/keychain/keychain_darwin.go
  - internal/keychain/synced.go
  - internal/keychain/synced_darwin.go
  - internal/sshconn/catalog.go
  - internal/sshconn/key.go
  - internal/sshconn/merge.go
  - internal/sshconn/signin.go
  - internal/sshconn/synced.go
  - internal/sshconn/target.go
  - internal/testutil/cloud.go
  - scripts/notices.sh
  - scripts/replace-signing-secrets.sh
  - scripts/sign-bundle.sh
findings:
  critical: 0
  warning: 3
  info: 8
  total: 11
  necessity: 0
status: issues_found
---

# Phase 32: Code Review Report

**Reviewed:** 2026-12-31T19:54:13Z
**Depth:** deep
**Files Reviewed:** 41
**Status:** issues_found

## Summary

Source changes of plans 32-02 to 32-08 at commit cdce4ad2, read across files. app.go, app_sftp.go, App.tsx, SettingsSheet.tsx, Sidebar.tsx, DesktopSetupSheet.tsx, build.sh, release.yml and the daemon's api.go, client.go and types.go were read in the changed parts and what they call; the others whole. Tests were read only where they pin a finding. Everything here comes from reading: nothing was run, and no Keychain or iCloud was touched.

**No path was found that loses a connection or this Mac's own private key, and none that puts a secret into the list in iCloud, a log, the page or a browser.** Three warnings should be settled before the build reaches Macs with real keys:

- WR-01: a sign-in can stay in iCloud Keychain for good after its connection was deleted.
- WR-02: the wait for the storage of another Apple Account is skipped in the most likely case.
- WR-03: a removal that iCloud refuses says "Nothing was changed" when it was.

WARNING and INFO are used as in the agent's classification; nothing is a BLOCKER. "Certain" means the path is certain in the code. Where the result also depends on macOS, that is said.

## Narrative Findings (AI reviewer)

## Warnings

### WR-01: A sign-in stays in iCloud Keychain for good when its connection is deleted before the item was seen here

**File:** `app_ssh.go:127-133`, `internal/cloudsync/engine.go:150-166`, `internal/sshconn/synced.go:432-454`
**Classification:** WARNING. Certain.
**Issue:** With sync on, `DeleteConnection` calls `RemoveSynced` once. That removes what this Mac's Keychain has at that moment, and nothing there counts as done. The note for later (`Later`) is written only while sync is off: `DeletedHere` returns at once when it is on. A deletion that arrives on another Mac never touches iCloud Keychain, by design. So nobody removes an item that the deleting Mac didn't see.

Ways it happens:

1. The office Mac turns on the switch for a password or private key. Before the item reaches the home Mac (about 3 minutes were measured in Phase 27), the home Mac deletes the connection.
2. iCloud Keychain is off on the deleting Mac. Portty says itself that it can't check that.
3. The connection is deleted while sync is on but this Mac has no iCloud identity, or already another account. The deletion is sent later, the items are not looked at again.
4. The other Mac turns the switch on after the deletion was made and before it arrived there.

The other Mac then loses the row and its own password, and iCloud's item stays on every Mac of the account. No Portty screen names it any more, because `SavedSignIn` (`app_ssh.go:179-183`) only answers for listed connections, and Remove from iCloud leaves sign-ins alone. This is a secret that outlives its use, and no summary lists it as a limit. `TestLater/no reason to wait` pins the missing note.

**Fix:** Write the note for every deletion of a shared connection made here, also with sync on, and drop it only once an item was really removed. A pass looks again, for example once per launch.

```go
// app_ssh.go
if shared { // also with sync on: the item may arrive later
	if err := engine.DeletedHere(id); err != nil { ... }
}
// engine.go, DeletedHere
if !s.Ever {
	return nil
}
```

`RemoveSynced` then has to say whether it found something, or `removeLater` forgets the note at the first pass. Way 2 can't be closed on the deleting Mac: write it down as a known limit, in the release notes too.

### WR-02: Turning sync on for another Apple Account doesn't wait for that account's storage

**File:** `app_icloud.go:104-111`, `app_icloud.go:182-184`
**Classification:** WARNING. Certain in the code; how much it does depends on when macOS exchanges the storage, which PHASE-32-FACTS (fact 4) lists as open.
**Issue:** The wait for the first notice is asked for only if the storage wasn't started yet in this launch: `if !s.started.Load() { s.first.Store(true) }`. The usual way to another account is different:

1. Portty runs with sync on. The user changes the Apple Account. The identity notice leads to a pass, sync turns off, and the banner appears.
2. The banner's **Settings…** leads to the switch, and the user turns it on.
3. `started` is true, so there is no wait. `TurnOn` has stored the new account, `SameAccount` is true, and the pass reads at once.

If the storage still holds the old account's records, they are merged as the new account's, and the list is written. If it is still empty, this Mac's older records are written before the first download. When macOS's "account changed" notice then comes, `fresh` is already false, so `look` (`engine.go:329-332`) turns sync off again, with a banner about an account the user has just agreed to.

The wait is also weaker than it looks where it does happen. `noticed` is a channel of size one that only the wait empties. Any notice from earlier in the launch stays in it, and the next wait, also the one after `FirstAccount`, ends at once.

Nothing here is deleted by it, and macOS may drop early writes. But it is the case that the rule "no mixing of accounts" is about, and `FirstAccount` waits for the same reason.

**Fix:** Wait after every turn-on, and let only notices since the last pass count.

```go
if on {
	turn = s.engine.TurnOn
	s.first.Store(true)
}
```

```go
// startICloud, before a pass that doesn't wait
select {
case <-s.noticed:
default:
}
```

Add a test: another account, sync turns off, on again in the same launch, and no read before the storage's notice.

### WR-03: After a refused removal Settings says "Nothing was changed", but the copy was changed

**File:** `internal/cloudsync/remove.go:186-192`, `icloud_darwin.m:142-159`
**Classification:** WARNING. Certain in the code; whether macOS ever answers this way here isn't known. Apple documents NO from `synchronize`.
**Issue:** `porttyICloudWrite` first sets and removes every key in the storage's memory and then returns what `synchronize` said, or 0 after an exception in the middle. A 0 therefore doesn't mean that nothing was taken. `RemoveCopy` treats it that way: it puts the old state back and returns `ErrUnavailable`. The page shows **Couldn't remove the copy: … Nothing was changed.**

In truth the records are gone from this Mac's copy, and the marker with this Mac's own turn-on ID is there. The next pass, at the next focus, finds the marker, turns sync off and shows **another Mac asked to remove the copy in iCloud**. macOS can send all of it later, and the other Macs turn off too. Each Mac keeps its list, so no connection is lost, but three texts are untrue.

The test "the write fails" (`remove_test.go`) passes because its `failing` storage takes nothing, which the bridge can't promise.

**Fix:** Put back what was there before the state is restored, as far as that works:

```go
// RemoveCopy, after a failed Write: the storage may have taken it in memory all the same
back := map[string]string{}
for _, key := range remove {
	if v, ok := values[key]; ok {
		back[key] = v
	}
}
_ = e.store.Write(back, slices.Collect(maps.Keys(write)))
```

Only do that while the account is still the same. Or keep the removal's state and say that it may still take effect. Test with a storage that takes the write and then returns an error.

## Info

### IN-01: A sign-in in progress can turn a switch back on that was just turned off

**File:** `internal/sshconn/signin.go:776-797`, `internal/sshconn/synced.go:610-627`
**Classification:** INFO. Certain; the window is a few Keychain calls long.
**Issue:** `follow` runs in the tab's process, `TurnSyncOff` in the background service, so the mutex `turning` doesn't cover both. `follow` reads the note, sees the switch on, and later calls `rewrite.put`, which compares only the data. **Turn Off Here** changes only the note. If it falls in between, `follow` overwrites this Mac's password with iCloud's and marks the switch as on again. A private key is never affected. `TestSyncOff_DuringSignIn` covers only a switch that was off before `follow` read the note.
**Fix:** Give `put` the expected note too and return `errMeanwhile` when it differs. It reads the note anyway (line 621).

### IN-02: Until the first answer about iCloud the delete question says that sync is off

**File:** `frontend/src/App.tsx:2636-2651`
**Classification:** INFO. Certain; normally a moment after launch, longer while a pass waits for the Keychain, because `Status` waits for the same lock.
**Issue:** `iCloud` is null until `ICloudStatus` has answered, and `iCloud?.on ? 'on' : iCloud?.ever ? 'ever' : 'off'` makes "not known" into "off". The question then says only that the connection is removed from Portty, while Go, with sync on, deletes it on all Macs. For sign-ins Go catches this, because `told` is empty and the answer is `changed`. For the connection nothing does.
**Fix:** With `iCloud === null`, disable the confirm button (`confirmDisabled` exists), or wait for the first answer in `askDelete`.

### IN-03: The first turn-on nearly always waits the full 10 seconds

**File:** `icloud_darwin.m:37-59`, `icloud_darwin.go:43-55`, `app_icloud.go:104-111`
**Classification:** INFO. Certain.
**Issue:** The page asks for the status at launch. With sync off that leads to `HasCopy`, which registers the observer and calls `synchronize`. The notice of the first download then arrives while `iCloudNotice` is still nil and is dropped. A later turn-on waits for a notice that has already been, until the limit. Meanwhile Settings says that nothing has arrived. Nothing goes wrong otherwise.
**Fix:** Remember in the bridge that a storage notice came before `Start`, and pass it on there. Take it together with WR-02.

### IN-04: A read that fails looks like an empty iCloud

**File:** `icloud_darwin.go:98-101`
**Classification:** INFO. Certain in the code; no way was found to make it fail with real values.
**Issue:** If the bridge returns NULL or its JSON can't be read, `readICloud` logs it and returns nothing. `Merge` then sends the whole list, also over newer records, and `RemoveCopy` reports success after removing nothing. CLAUDE.md asks for no silent fallbacks, and "damaged data never overwrites" is a rule of this phase.
**Fix:** Give `Store.Read` an error, and let a pass, `OnlyInICloud` and `RemoveCopy` stop on it.

### IN-05: The sign-in route can hold up an update of the background service

**File:** `internal/daemon/ssh_signins.go:3-5`, `internal/daemon/api.go:192-212`, `internal/daemon/handoff.go:77`, `internal/daemon/handoff.go:509-512`
**Classification:** INFO. Certain; it needs a slow Keychain and an update at the same moment.
**Issue:** `POST /ssh-signins` holds the write gate while it runs. It makes a dozen or more Keychain calls, each with a limit of 5 seconds. A handoff waits 1 second for writes and then rolls back. The file's comment says that the write "is over before one goes on", and `freezeGate` says that no slow route may hold the gate. The rollback itself is safe and no session is lost.
**Fix:** Correct the comment. If the route is taken out of the gate, a service that ends in the middle must not leave half a change, so leaving it in is the safer choice.

### IN-06: For SFTP tabs the app itself reads the secrets, not only the background service

**File:** `internal/sftptab/tab.go:384`, `internal/sshconn/signin.go:534-562`, `app_ssh.go:204-205`
**Classification:** INFO. Certain.
**Issue:** An SFTP tab runs `StartSFTP` in the app. Its sign-in reads the own item and, new in this phase, iCloud Keychain's item with key and passphrase, and `follow` can write the own item there. The secret stays in Go's memory and never reaches the page. But the rule "only the background service reads them" doesn't hold as written, and the comment on `SyncSignIn` ("which alone touches the secret") is misleading.
**Fix:** If this is accepted since Phase 30, correct the comment and the rule in the phase's documents. The VM check should also cover an SFTP tab with a sign-in that is only in iCloud Keychain, since it is another process than the one Phase 27 measured.

### IN-07: A failed rename puts the path with the user's home folder into the sentence and the log

**File:** `app_icloud.go:138-144`, `internal/sshconn/catalog.go:502`
**Classification:** INFO. Certain.
**Issue:** `withoutPath` knows only `*fs.PathError`. `os.Rename`, the last step of `ReplaceFile`, returns `*os.LinkError`, whose text has both full paths. Settings, the banner and the log would show them. There is no secret in it.
**Fix:** Handle `*os.LinkError` the same way. `internal/desktop/audit.go:209` already does.

### IN-08: `Outcome.Refused` is read by no code but tests

**File:** `internal/cloudsync/engine.go:275`, `internal/cloudsync/engine.go:495`
**Classification:** INFO. Certain.
**Issue:** The status takes the number from `Engine.refused`. The field in `Outcome` repeats it for nobody.
**Fix:** Remove it and let the tests ask `Status`, or leave it knowingly.

## Areas without a finding, and what was checked there

- **The merge** (`merge.go`): every pair of live, deleted, invalid, newer, too long and missing; equal times; marked and kept. A deletion wins in each, nothing is deleted because iCloud lacks it, and no pair makes two Macs answer each other for ever. A record from iCloud can't make the local file unreadable: repeated names (also written with escapes), wrong bytes, depth and size are refused before it is stored. No panic is reachable from a cloud value.
- **The save and the lock:** comparing and writing is one step under the file lock. The engine's lock is always taken before the file's, never the other way round. No iCloud call is made under the file lock, and no Keychain call but those of a delete.
- **An arriving deletion:** the note is stored before the merge; the key is asked for before it and again before anything is removed; "no answer" never counts as "no key". A stop at any step leaves the connection or the note.
- **The account:** looked at before and after each read and before each write. Without an identity nothing is written. Apart from WR-02 no way to mix accounts was found; between the last look and the write there is one hop to the main thread, which is accepted here.
- **Moving a sign-in** (`synced.go`): turning on, both answers to the question, both ways of turning off, for a password, a key-file passphrase, and a key with and without passphrase, with a failure at each step. An own private key is written over only by **Use iCloud's**; iCloud's item is removed only after the own one was read back. If the Keychain stops answering in between, it is as the summary says.
- **What is used for a sign-in:** the binding is checked for both copies before a secret is used, so a changed host or user gets none. An own private key is used in every state.
- **Secrets:** the notes, the socket's answers, the log lines and the page hold only kinds, targets and random IDs. Neither the web server nor another Mac can reach the route. The buffers are cleared where Go allows it.
- **The Objective-C bridge:** compiled without ARC; every object is autoreleased inside a pool; the two observers live as long as the app on purpose; notices never wait. All calls are made on the main thread, and nothing on the main thread waits for the engine's lock, also not at quit. Null, wrong classes and texts that can't be converted are handled.
- **Room and removal:** the order of what goes first, the limits, crafted markers, two removals at once, and turning on again.
- **The texts:** each was compared with what the code does in that state. Only WR-03 and IN-02 say something untrue.
- **Signing and release:** the entitlements and the profile are one pair of defaults, the static check runs right after signing in both places, and every tag waits as a draft.
- **Needless code:** nothing that can be shown to guard against an impossible state. The class checks in `porttyICloudWrite` look needless but aren't: Go sends null for an empty `set` or `remove`. Only IN-08 could go.

**Not checked:** `internal/testutil/sshd.go`, the hand-written bindings, `style.css`, THIRD_PARTY_NOTICES.txt, most test code, and everything that only macOS can answer (32-09 and 32-10).

---

_Reviewed: 2026-12-31T19:54:13Z_
_Reviewer: Claude (gsd-code-reviewer)_
_Depth: deep_
