# Phase 32 facts: iCloud sync and the v3.0.0 release

Marks: **READ** (file:line, Apple documentation, header or published source), **MEASURED** (Phase 27 or 28), **LIKELY** (follows from something read, not seen happening), **UNPROVEN**. `fe/` = `frontend/src`. KVS = iCloud key-value storage. Line numbers are from a tree another agent is changing. Nothing was built, run or probed for this file. Sources are listed at the end as [S1]…

## Main findings

- **Without an identity token doesn't mean "signed out".** Apple says the token is nil when signed out **or when iCloud Drive is off**, for the Mac or for this app. (READ [S3][S4]) Whether KVS itself still works then is UNPROVEN. It decides rows 6 and 9 of the design.
- **Two sign-ins made independently on two Macs: one replaces the other, and which one is effectively random.** Apple's sync code keeps the item with the lower random record ID, not the newer one. (READ in source [S8]; LIKELY on macOS 27)
- **Adding the entitlements can change what today's Keychain code touches.** Portty's queries don't say which keychain they mean. Pin them to the file-based one in the same change. (READ [S7])
- **Deletion wins only if `Catalog.Save` stops reviving.** Today saving a deleted ID brings it back, and a test demands it. (READ `internal/sshconn/catalog.go:129`, `catalog_test.go` `TestCatalog_UnknownFieldsAndTombstone`)
- **The current release workflow would produce an app without entitlements and profile, signed with whatever certificate GitHub holds.** All three must change before the first v3.0 tag. (READ; that GitHub still holds the old certificate is LIKELY)
- **A final tag publishes at once, and it is a new build**, not the release candidate that passed the VM. (READ `release.yml:377-388`)
- **The 900 KB own limit is not safe to assume.** A developer reported a 160 KB value that never synced, with no notice; Apple's answer was to stay far from the limits. (READ [S5])

## 1. The nine facts

**Setup for the checks.** Every step uses throwaway VMs, a **separate test Apple Account**, and a small probe built like `spike/icloud`, signed with the real App ID and its profile. All keys get a `probe.` prefix and are removed afterwards. Never sign the owner's account in to a VM.

- iCloud works in a VM made from a macOS 15 or later image on a macOS 15 or later Mac with Apple silicon. A second running clone gets a new identity and must sign in again. (READ [S10])
- iCloud Keychain is not on Apple's list of things a VM lacks. (READ [S11]) That it works is UNPROVEN.
- Signing in needs a two-factor code. One forum report describes a sign-in loop in a Tart guest. **Try the sign-in first (V0): facts 2 to 9 depend on it.** (UNPROVEN)
- Two macOS guests at once is the most one Mac can run, and they slow it. Shut them down after each check.

### Fact 1: managed settings

| | |
|---|---|
| Known | `allowCloudDocumentSync = false` "disables document and key-value syncing to iCloud", macOS 10.11 and later. `allowCloudKeychainSync = false` disables iCloud Keychain sync, macOS 10.12 and later. The restrictions payload may be installed by hand on macOS. (READ [S6]) |
| Known | A public security guide reads the setting with `NSUserDefaults initWithSuiteName:"com.apple.applicationaccess"`. (READ [S12]) |
| Likely | An app without a sandbox can read it the same way, so the app and the daemon both can. |
| Open | What the token, `synchronize` and a Keychain save return while blocked |

**Check, one VM.** (1) Install a profile with both keys set to false by hand in System Settings. (2) Read both values from the app and from the daemon. (3) With the test account: write a key, see that it never reaches the second VM, note token and return values. (4) Remove the profile; see that the key then arrives.
Steps 1 and 2 need no account. No second real Mac needed.

**For the plan:** treat "absent" as "not blocked", and only an explicit `false` as blocked. Read again at every sync, since a profile can come and go.

### Fact 2: signed out, Drive off, off for Portty

| | |
|---|---|
| Known | Token nil when signed out or iCloud Drive is off, and when it is off for the app; a notice is posted on a change. (READ [S3][S4]) |
| Known | `synchronize` returns false without the entitlement. Without an account, changes stay local and are sent **at the next sign-in**. (READ [S1][S2]) |
| Known | With only the KVS entitlement the token was present on both real Macs. (MEASURED, 27) |
| Open | Whether an app that only uses KVS appears in the iCloud app list at all; whether KVS still syncs with Drive off |

**Check, one VM** (a second one to see arrival). For each of signed in, Drive off, off for the app if listed, signed out: note token, `synchronize`, whether the notice came, and whether a written key reaches the other VM.

**For the plan:** keep "no token, no writing". It is the only guard against writing into whichever account signs in next. If Drive off gives no token, row 6 must name iCloud Drive as a possible cause.

### Fact 3: removal while offline, and order

| | |
|---|---|
| Known | Writes go to memory first and to disk later. (READ [S1]) So quitting right after a write could lose it; call `synchronize` before returning. |
| Known | Each method call is one transaction. (READ [S2]) Nothing promises an order **between** keys. |
| Known | If this Mac's storage changed recently and the server's did too, the local value may **not** be written; the app gets a notice instead. (READ [S2]) |
| Likely | A removal made offline is sent later by the system, also with Portty closed |

**Check, two VMs.** (1) Turn A's network off in the guest, remove five records and add a marker, call `synchronize`, quit. (2) Turn the network on, leave Portty closed, watch B for 15 minutes. (3) Repeat with B having changed one of those records meanwhile. (4) Log the order of keys B sees, over ten tries.

**For the plan:** make the merge right for **any** order. A record that vanished without a marker or tombstone means nothing: write it again. Write the marker before the removals. Write the own marker again at launch if it is missing.

### Fact 4: does the token stay equal

| | |
|---|---|
| Known | Compare with `isEqual`; it can be archived. A notice is posted on a change of account. (READ [S3]) |
| Known | On an account change KVS replaces the old account's data with the new one's and posts reason "account change". (READ [S1]) |
| Open | Equal after restart, macOS update, signing out and in; whether token and data change in the same moment |

**Check, one VM.** Archive the token, compare after app restart, guest restart, and sign out and in with the same account. A **second test account** is needed for the "seen before the data" half: log the time of token change, notice and first foreign key.

**For the plan:** check the token before **and after** reading the storage, and drop the read if they differ. On reason "account change" merge nothing in that launch. Both are cheap and make the open part harmless.

### Fact 5: synced item without iCloud Keychain

| | |
|---|---|
| Known | With iCloud Keychain off, items stay on this Mac. At sign-out macOS asks whether to keep them; kept ones no longer follow other devices. (READ [S9]) |
| Known | The modern keychain exists only in a user's login session. (READ [S9]) Portty's daemon runs in one, and it worked. (MEASURED, 27) |
| Known | At sign-out Apple's code deletes only Apple's own groups, with a note that this may change. (READ [S8]) |
| Known | A build without the entitlement gets -34018. (READ [S7]) |
| Likely | Saving succeeds with iCloud Keychain off. So **a successful save does not mean it syncs** |
| Open | Reading before the first unlock; with FileVault the user's agents don't run before login anyway |

**Check, one VM.** Save, read, replace, remove from app and daemon: iCloud Keychain on, off, signed out (keep), signed out (delete), and right after a restart. Then sign in again and see whether an item removed while signed out **comes back**.

**For the plan:** never say "synced" after a save; say what was done. Map -34018 to its own error, never to "locked".

### Fact 6: removal and replacement arrive

| | |
|---|---|
| Known | Update and delete of a synced item affect all copies. (READ [S7]) A new item reached the other Mac within about 3 minutes. (MEASURED, 27) |
| Known | Items in a team-prefixed group belong to a synced group of their own in Apple's published policy. (READ [S8]) |
| Likely | A normal replacement keeps its record ID, so the server's value wins and arrives as replaced |

**Check, two VMs.** Save on A, wait for B. Replace on A; B shows the new readable ID. Remove on B; A no longer finds it. Repeat with B off for 10 minutes. Time each.

### Fact 7: both at once, offline, after sleep

| | |
|---|---|
| Known | KVS keeps the last change per key. (Apple's 2012 talk, second-hand [S13]) It knows nothing of Portty's times. |
| Known | The change notice was seen on only one of the two Macs. (MEASURED, 27) |
| Likely | The merge repairs a wrong winner as soon as the Mac with the newer record runs |

**Check, two VMs.** (1) Same record changed on both within a second. (2) A deletes while B is offline and edits. (3) Both change different records at once. PASS when both lists are equal, the deletion won, and nothing keeps being rewritten for 10 minutes.
**Needs the two real Macs:** a wake after a long sleep (guests can't sleep), and the final build on the owner's account.

**For the plan:** never rely on the notice. Also read on launch, on focus and on `system:wake` (`app.go:1952`).

### Fact 8: over the limit

| | |
|---|---|
| Known | 1,024 keys, 1 MB in total, key names up to 128 UTF-16 units (an older guide: 64 bytes). **A longer name raises an exception**, which would end the app. (READ [S1][S2]) |
| Known | Documentation promises a quota notice. A developer saw none, at 160 KB. (READ [S1][S5]) |

**Check, one VM** (two to see arrival). Write 300 realistic records, then 1,000; then grow the total to 100, 200, 400 and 900 KB. At each step: did it arrive, was there a notice. Then pass 1,024 keys.

**For the plan:** a normal list is far below this: tens of records at a few hundred bytes. Set Portty's own total to the largest size **proved**, not 900 KB, and add a limit per record, since unknown fields have none.

### Fact 9: turned on here before the other's item arrived

| | |
|---|---|
| Known | Same item made on two Macs: the lower random record ID wins, the other is removed everywhere. The older sync path keeps the newest instead. (READ [S8]) |
| Likely | Portty's items take the newer path. **Either Mac's item can lose, this one's included**, and both end up equal |

**Check, two VMs.** Turn both offline, turn the same sign-in on with different values, go online. Repeat ten times with the order swapped. Always the same Mac or the later one: another rule than read. A mix: as read.

**For the plan:** look for an existing item first and offer that one. After saving, read the readable ID again at each sync; if it changed, show "differs". The caption may say only that one of the two is kept.

### What can be settled where

| Facts | Where |
|---|---|
| 1 (reading only) | one VM, no account |
| 1 (effect), 2, 4, 5, 8 | one VM and the test account, a second VM to see arrival |
| 3, 6, 9, most of 7 | two VMs and the test account |
| 7: long sleep; the final build | the two real Macs only |
| All but 1 (reading), if V0 fails | the two real Macs only |

On the owner's Macs, signing the account out, or turning Drive or Keychain off, is **not** an acceptable check: it touches everything else on that account. If V0 fails, those parts stay unproven and the "If it fails" column applies.

## 2. What changes in the code

### By file

| Where | Change |
|---|---|
| `internal/sshconn/catalog.go` | New `Merge`: takes cloud records, works under the lock of `change` (222), returns what to write to iCloud and what happened. Pure Go, so it is testable as a table. |
| `catalog.go:129` `Save` | Takes the `updatedAt` the sheet was opened with; answers "changed" or "deleted"; no longer drops `deletedAt`. Compare and write inside **one** `change` call. Change the test that demands the revival. |
| `catalog.go:324` `deleted` | Keep for local files. For cloud records demand a readable time: today `"deletedAt": true` counts as a deletion. |
| `catalog.go:222` `change` | Has only yes or no as its answer; needs a way to pass an error out of `edit`. |
| `catalog.go:169` `SetOffer` | Also called by the daemon (`internal/daemon/ssh_question.go:162`) and the SFTP tab (`app_sftp.go:217`). Both must lead to a sync: the first at the next focus, the second at once. |
| `internal/sshconn/validate.go:50` | Reuse as it is for every incoming record. |
| `internal/keychain/keychain_darwin.go` `pk_query` | Add `kSecUseDataProtectionKeychain = false`. |
| `internal/keychain`, new functions | Synced item: access group, synchronizable, modern keychain, after-first-unlock. A fake for tests, as today. Never flip "synchronizable" on an existing item: that **moves** it. (READ [S7]) |
| `internal/sshconn/signin.go:89` `SavedFor` | Reads everything after the note's first line as the key file. A third line for "turned on here" would break it: change the parser first, or use another attribute. |
| `signin.go:122, 133, 142` | `RemoveSaved` removes own copies only. `anySaved` and `keySaved` must also count a usable synced item. |
| `signin.go:459, 484, 652` `load`, `fromSaved`, `save` | Own copy first, then the synced one, each with the same `binding` check. `Replace` counts own copies only. |
| `internal/sshconn/key.go:139` `useSavedKey` | Compares full paths; two Macs can have different home folders. Compare relative to home. |
| `internal/sshconn/target.go:86` `SavedTarget` | "Key file isn't on this Mac" must not appear when a synced key can be used. |
| `internal/daemon/types.go:107`, `api.go` | Route that moves a secret between own and synced item; new API number. Answers codes, never a secret. |
| New `icloud_darwin.go/.m` in the app | KVS on the main thread, observer registered before the first `synchronize`; pattern in `spike/icloud/probe_darwin.m`. The app only, not the daemon. Refuse in a test binary, as `trash_darwin.go` does. |
| `app_ssh.go:70, 84, 108, 134` | New answers from save; delete also sends the tombstone; per-kind state for the sheet. |
| `fe/App.tsx` (`readConnections`, delete dialog), `ConnectionSheet.tsx`, `ConnectionsGroup.tsx`, `SettingsSheet.tsx`, `RegenerateKeyModal.tsx`, `lib/signInCopy.ts`, `lib/connections.ts`, `wailsjs/go/main/App.d.ts` | An event after a merge that changed something, the switch and its rows, the texts. The stubs are hand-written. |

### The merge rule

1. A tombstone on either side wins, whatever the times say.
2. Otherwise the later `updatedAt` wins. Missing counts as oldest. Equal: each Mac keeps its own.
3. Write to iCloud only if this Mac's record is **newer, missing there, or a deletion iCloud lacks**. Never because only the content or format differs: two Macs would answer each other for ever.
4. An empty or unreadable iCloud changes nothing here.

### Traps

| Trap | What to do |
|---|---|
| **Clocks differ** | `stamp` (382) always goes past the last time it saw, so an edit made after seeing the other's always wins. Only edits made without knowing of each other depend on the clocks. Accept that; don't reject "future" times, as clocks also step. |
| **Times as text** | Parse, never compare strings. Refuse a year past 9998: one more millisecond would break the format for good. |
| **A newer Portty's record** | Own format number in each iCloud record. Newer: leave it, don't overwrite, keep the local one. |
| **Crafted ID** | Accept and send only 32 hex digits. A long hand-made ID would raise the key-name exception, and the ID is part of the Keychain account name. |
| **Crafted record** | Same checks as a local save, plus repeated names (`repeatsName`, 287), valid UTF-8, a size limit. One bad record must not stop the others. |
| **Crafted value type** | KVS can hold dates, data and numbers. Check the class before converting; read strings by length, not as C strings. |
| **Crafted local field** | Keep what never leaves the Mac under one reserved name. Strip it when sending **and** when receiving. |
| **Harmful but valid record** | A changed host or user passes every check. The `binding` check protects saved secrets, and `ssh` checks the host key. Never connect because of a sync. |
| **Tombstones add up** | They, the markers and the turn-on IDs count towards 1,024 keys. |
| **First turn-on** | Read, wait for the first download or a short limit, merge, then write. An early write can be dropped. (READ [S1]) |
| **Arriving deletion, Keychain locked** | Tombstone first, with a note of what is still to be removed; try again later. |
| **Open tabs** | An arriving deletion must do what a delete here does: `Forget("id:"+id)` for SFTP. |
| **Resolved user name** | `binding` holds the user that `ssh -G` resolved. With no user set and different account names on the Macs, the synced password doesn't fit and Portty asks. Correct; say so. |
| **Key path over 100 bytes** | `keyName` (214) cuts it, so it can't be matched relative to home. Portty asks. |
| **Development builds** | No entitlements in `build.yml` or ad-hoc builds. Everything must work without; use row 6. |

`connections.json` is new in v3.0, so no released version can misread it. (READ)

## 3. The update from v2.1.0

**What can cost permissions**

| Cause | Guard today | State |
|---|---|---|
| macOS ties permissions to the app's signing rule | The rule names identifier, Developer ID and team, the same for both certificates; pinned in `scripts/verify-bundle.sh` and a Go test | MEASURED in 27: Screen Recording and Accessibility kept, no question |
| Someone edits that rule | The pins. Never change them to make a build pass | READ |
| macOS 27.3 moved Accessibility elsewhere in System Settings | None; the wording in `DesktopSetupSheet.tsx` is an open item | READ |

**What can cost sessions, or the app**

| Cause | Guard today | State |
|---|---|---|
| Entitlements without the matching profile: macOS kills the app at start (exit 137) | v2.1.0 runs the new copy with `--version` **before** swapping, so such a build is refused; after a swap, 60 s health check and rollback | READ v2.1.0 `appinstall.go`; kill MEASURED |
| Profile of another App ID: macOS does **not** kill it, sync just fails | Only `scripts/verify-launch.sh` | MEASURED |
| Sessions pass from old to new service | Handoff version 1 in both. **Phase 32 must not raise it** (`internal/daemon/handoff.go:65`) | READ; MEASURED with a rebuilt v2.1.0 |
| v2.1.0 waits only 3 s for its installer; macOS's first scan took 1.8 to 2.1 s in 27 and about 9 s in 28 | Can't be fixed in v2.1.0. It then shows the download in Finder. Costs no session or permission, but someone must install by hand | MEASURED |

**For the plan:**
- The release note must say what to do when Finder opens instead. Rehearse exactly that in the VM.
- v2.1.0 has no Keychain code, so no old item can lock itself against the new certificate. (READ)
- Not yet proved: the **published** v2.1.0 with the real update feed. 27 used a rebuilt one with a fake feed. Repeat M-247 with the published app and the release candidate.
- The updater skips drafts and pre-releases (`internal/updater/update.go:257`), so a candidate reaches a real Mac only as a hand-installed DMG. The real in-app path is first used by the final release.
- For the office Mac: update it while someone can reach it, or after the home Mac has done it.

## 4. The release pipeline

`release.yml` runs on a `v*` tag: validate → build → sign, notarize, launch gate, DMG → publish. (READ)

**What is missing**

| Item | Where | Now |
|---|---|---|
| Certificate and its password | GitHub secrets of the `release` environment | LIKELY the old ones, whose certificate ends 2027-02-01 |
| Profile | `PROFILE=build/Portty.provisionprofile` at `release.yml:239` | Not passed. `sign-bundle.sh:84` supports it; the file is in the repo |
| Four entitlements | `build/entitlements.plist` | Only network client and server. Target shape: `spike/icloud/portty-real.entitlements.plist` |
| Local signed build | `build.sh:138` | Same gap; it would make an app macOS kills |
| Static check before notarization | after `release.yml:240` | `verify-launch.sh` runs only after it (line 260). Its `--static` part right after signing saves a round of waiting |
| Tests | `tests/verify-bundle.test.sh:441` demands exactly two entitlements; `release_workflow_test.go:267, 345` | Update; pin `PROFILE`, and that the gate step has no `if:` and nothing that swallows its failure |

- The runner has Apple's newer intermediate certificate, so the new certificate can build its chain there. (READ [S14])
- Old and new certificate have the **same name**. The exported file must hold only the new one, or signing by name is ambiguous. On this Mac, sign by the certificate's hash.
- GitHub's Macs have SIP off, so the gate can't show the kill there (`CANARY_SURVIVOR=report`). M-245 in the VM is the real check. (MEASURED)
- The final tag builds anew. M-245 on a candidate says nothing sure about the final file.

**Order**

1. Rehearse the export on a throwaway certificate, so the owner gets steps that work.
2. Owner: export the new certificate with its key as one password-protected file; replace both secrets; delete the file. Don't revoke the old certificate.
3. **One commit:** entitlements, `PROFILE` in `release.yml` and `build.sh`, the Keychain pin, the tests, the early static check.
4. CI green. Push `v3.0.0-rc.1`; it becomes a draft. Read the gate step's result (M-248).
5. VM: M-245 strict on that DMG. Then M-247 from the published v2.1.0, including the "Finder opens" case.
6. VMs: the sync checks of section 1 with this build.
7. Both real Macs, by hand from the DMG: owner checks of 28 and 29, then sync, including one night of sleep.
8. README, `docs/releases/v3.0.0.md` (a final tag fails without it), licence notices, TESTING.md. Show the owner README and notes.
9. Owner's yes. Merge to `main`, push the final tag.
10. Check the final DMG in the VM (M-245), **then** publish (question 3).
11. Update the home Mac in the app, then the office Mac.

A failure in 4 to 7: fix, new candidate, start again at 4.

## 5. Suggested slices

| # | Slice | Needs |
|---|---|---|
| 0 | V0 and the nine checks with a probe | Test account |
| 1 | Entitlements, profile, Keychain pin, pipeline, first candidate | Owner's export |
| 2 | `Merge`, `Save` answers, tombstones: pure Go | nothing |
| 3 | KVS bridge, switch, rows, markers, events | 0, 2 |
| 4 | Synced sign-ins | 0 (facts 5, 6, 9), 1 |
| 5 | Checks on two Macs, documents, release | all |

2 can start now. 1 should come early: the first signed build with entitlements is the largest unknown of the release.

## Questions only the owner can answer

1. **A test Apple Account for the VMs.** (a) One new account with nothing in it, the owner receiving the sign-in codes; (b) two, so that switching accounts is checked too; (c) none, everything on the two real Macs. **Recommend (b), or (a) if a second is a nuisance.** You notice: a few codes on your phone. With (c), signed out, Drive off and account switches stay unchecked.
2. **When to replace the signing certificate on GitHub.** (a) At the start of this phase; (b) just before the final release. **Recommend (a).** You notice: about 10 minutes with steps already rehearsed; problems show up on a draft instead of on release day.
3. **The final release waits as a draft until its own file has passed the VM.** (a) Yes, then it is published with your yes; (b) as today, public the moment the tag is pushed. **Recommend (a).** You notice: about half an hour between tag and release; no Mac is offered an unchecked file.

## Pitfalls, by damage

1. **A build that macOS kills, or a broken update, on the office Mac.** Nobody can get in to repair it. Guards: one commit for profile and entitlements, `--version` before the swap, rollback, M-245 on the final file, home Mac first.
2. **The list is emptied on both Macs.** Empty storage, another account's data or a sign-out read as "all deleted". Only a tombstone deletes; token checked before and after reading; the local file stays the truth.
3. **A private key is lost for good.** An arriving deletion or a lost race removes the only copy. Own key kept until the owner answers; the secret read back before an old copy is removed.
4. **Secrets reach the wrong place.** A secret in KVS, a log or the page; a synced sign-in sent to a changed server. Only the daemon handles secrets, and `binding` is checked for synced items too.
5. **A deleted connection comes back**, by `Save`, an old Mac or a restored item. Tombstones stay for good; `Save` answers "deleted".
6. **Entitlements silently change today's Keychain code.** Pin to the file-based keychain in the same commit; test own sign-ins before and after.
7. **The app ends on crafted or odd cloud data**: long key, unexpected type. It would do so at every launch. Check before every call.
8. **Two Macs rewrite each other for ever.** macOS then slows all syncing. Write only when strictly newer.
9. **"It syncs" when it doesn't**: Drive off, blocked, over the limit, no notice. Show the time of the last arrival, not of the last write.
10. **v2.1.0's 3 seconds.** A hand install is needed. Annoying, harmless, written in the release note.

## Sources

- [S1] `NSUbiquitousKeyValueStore`: Apple's reference and the macOS SDK header.
- [S2] Archived: iCloud Design Guide (key-value data); Storing Preferences in iCloud.
- [S3] `ubiquityIdentityToken` and its change notice: SDK header `NSFileManager.h`; archived QA1935.
- [S4] Apple Developer Forums 830587, an Apple engineer's answer.
- [S5] Apple Developer Forums 785350: a developer's report and Apple's answer.
- [S6] Apple's device-management repository, `com.apple.applicationaccess.yaml`.
- [S7] SDK header `SecItem.h`; Apple's published Security source, `SecItem.cpp`.
- [S8] The same source: `CKKSIncomingQueueOperation.m`, `SecItemDataSource.c`, `Policy.swift`, the sign-out deletion code. Published source can differ from macOS 27.3.
- [S9] Apple Support 109016; Technote TN3137.
- [S10] Apple, Using iCloud with macOS virtual machines.
- [S11] Apple Support 120468.
- [S12] Public security guide for macOS, rule V-277111.
- [S13] Notes on Apple's 2012 iCloud Storage Overview talk; not Apple's own text.
- [S14] `actions/runner-images`, `configure-machine.sh`.
- Project: `27-RESULTS.md`, `28-RESULTS.md` and their evidence, `32-CONTEXT.md`, `32-UI-SPEC.md`, TESTING.md M-245 to M-248.

Not read: two forum threads about iCloud Keychain and KVS (854637, 838382); the site refused the requests.
