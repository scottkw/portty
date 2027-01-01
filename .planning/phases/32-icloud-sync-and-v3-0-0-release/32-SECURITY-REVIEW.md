# Phase 32 Security Review: connections and sign-ins in iCloud

Scope: what phase 32 (SYNC-01 to SYNC-05, REL-01) changes at the security boundary of Portty. Written from the code, its tests, the code review (32-REVIEW.md, 32-REVIEW-FIX.md) and the checks on signed builds in the test VMs (M-245 to M-248, M-288 to M-295; `32-RESULTS.md`, `evidence/`).

**What these checks can't show:** no test Mac has an Apple Account. Two Macs were two VMs with a shared folder that plays iCloud. What Apple's storage and iCloud Keychain really do is checked by the owner on his own Macs in 32-10 (M-291 to M-293).

**Verdict:** no open finding with a high severity. Eight findings: one accepted by the owner, two known and documented limits, and five small or for the owner to decide.

## What is new

1. **Names of servers in Apple's hands.** With sync on, the list of connections is in iCloud's key-value storage: names, server addresses, user names, paths of key files, and whether to offer saving a sign-in. A path can hold the Mac user's name.
2. **Sign-ins in iCloud Keychain.** A password, a key's passphrase or a private key goes there, for each connection only when the user turns its switch on.
3. **Records from outside.** What another Mac, or whoever has the Apple Account, wrote comes into Portty's list, and from there into `ssh`.
4. **The signing certificate on GitHub.** A new certificate and its password are secrets of the release job. The app now carries entitlements and a provisioning profile; without the right ones macOS doesn't start it.

Sync is off until the user turns it on. Turned off, nothing is sent (`TestSync_OffSendsNothing`); Portty only looks whether a copy is there, to say so in Settings, and removes that copy or a sign-in when the user asks.

## What is in iCloud, and who can read it

| What | Where | Who can read it |
|------|-------|-----------------|
| The list of connections, with deletions and a few random IDs | iCloud's key-value storage | Apple encrypts it on the way and on its servers, but **by default holds the keys, so Apple could read it**. With Apple's Advanced Data Protection that may differ; Portty neither knows nor says. Portty adds **no encryption of its own**: the owner's decision of 2026-12-31 |
| Passwords, passphrases, private keys whose switch is on | iCloud Keychain | The user's devices only: Apple says that it is **end-to-end encrypted**. Portty can't tell whether iCloud Keychain is on |
| Everything else: known hosts, `~/.ssh/config`, key files, other sign-ins, settings, sessions | nowhere but this Mac | - |

No record of the list holds a password or key. The stand-in's 34 records were searched for the invented ones, as text, hex and base64, and for the header of a private key: none, while the connections' names were found (M-295).

## What lies on this Mac

- **`connections.json`**, as before: names and addresses, unencrypted, 0600.
- **`icloud-sync.json`**, new, beside it: on or off, macOS's opaque mark of the Apple Account, random IDs, dates, and for deleted connections their IDs for 30 days. No name, no address, no secret.
- **macOS's own copy of the key-value storage**, in the user's Library. It is not encrypted beyond the disk's own encryption, so it is as open to the user's other programs as `connections.json` is today. In the VM, without an account, it held nothing of Portty's list.
- **The Keychain.** A sign-in of this Mac stays in the login Keychain. One in iCloud Keychain is in Portty's own group, which only programs with Portty's signature can open. It is readable after the first unlock since the Mac started, because the background service signs in while the screen is locked.
- **Time Machine** copies both JSON files, as it does the user's other files.

## What another Mac's record can do here

Every record goes through the same check as a connection typed by hand, and once more when it is opened. Each field takes only what its rule lists: no address or user that starts with a hyphen, no quotes or `$` in an address, no `$` or `%` in a path. Unknown formats and records over 4 KB are refused (`TestMerge_Refused`). A record can't:

- run a command, or set an option of `ssh`: it has no field for either;
- connect by itself: only a click or a key opens a connection;
- set a mark that is only for this Mac (`TestMerge_LocalFieldNeverTravels`);
- empty the list by being missing: only a valid deletion deletes (`TestMerge_NothingFromNothing`);
- get a saved sign-in for another host: each is bound to user, host, port and jump host (`TestOpenTab_EditedElsewhere`, `TestSyncSignIn_BindingHolds`). In the VM a sheet with a changed user said "Those details have changed, so Portty asks again";
- take a connection away for which this Mac has a private key of its own: it is marked, and the user decides (M-291).

## What a stolen Apple Account could do

**With the account but not into iCloud Keychain** (which also asks for a device's passcode or another device's consent):

- read every name, address, user name and key path in the list;
- add, change and delete connections on all Macs that sync. Deleted ones go with their saved passwords; private keys a Mac has of its own stay;
- turn sync off everywhere, or fill the storage, so that later changes don't arrive.

It can **run nothing**, connect nowhere by itself, and get no saved secret sent to another host. What it can do is wait: if it changes a host, the user's next click goes to the wrong server. `ssh` then asks about an unknown host key, and no saved sign-in is used. A user who says yes and types the password gives it away (F-3).

**With iCloud Keychain as well** it has every sign-in whose switch is on, as it has every website's password there. That is the price of the switch. A sign-in without it isn't there.

## The ways in

- **One new route, `POST /ssh-signins`,** of the background service, on its socket only (`srw-------`). It takes a connection's ID, a kind, an action and a random ID, and answers with a word. No secret goes in or out. On the share server and on the relay's port every address of this phase is refused or unknown, with a share's key, without it, and as another Mac's Portty (M-295, 223 addresses each time). Other methods on the socket get 405, and an empty request 400.
- **The page's new functions** (`ICloudStatus`, `SetICloudSync`, `DismissICloudNotice`, `KeepConnection`, `DeletedNoticeSeen`, `ICloudOnlyCount`, `RemoveICloudCopy`, `SyncSignIn`) take a switch or an ID and give a state or a code. None gives a secret or the account's mark.
- **The command line** knows nothing of this phase.
- **A share viewer** sees the terminal alone, as before.
- **Entitlements:** four keys, all with Portty's own identifier: its name, its team, its own Keychain group, its own key-value storage. No container and no other app's group.

## What nobody can bound

- **When iCloud delivers.** A deletion, or the removal of a sign-in, reaches another Mac when that Mac next hears from iCloud. A Mac that is switched off keeps what it has.
- **Whether iCloud Keychain is on.** Portty can't ask. An item can lie on this Mac alone although its switch is on; the sheet says so.
- **The instant between the last look at the account and a write.** It is one step inside the app.
- **Apple's side:** what Apple stores, keeps or gives out.

## Findings

**F-1. Apple can read the list of servers by default.**
severity: medium status: accepted by the owner, 2026-12-31
No encryption of Portty's own. Settings names what is shared, beside the switch; the README and the release notes say it plainly (32-11).

**F-2. A sign-in can stay in iCloud Keychain after its connection is gone.**
severity: medium status: known limit, for the release notes (deferred-items.md)
If a connection is deleted on a Mac where iCloud Keychain is off, its sign-in stays there and no screen of Portty names it. One that only arrives late is found: Portty looks in the pass that sends the deletion, at each start and hourly, for 30 days (d5b97d02; in the VM it was gone right after the next start, M-293).

**F-3. Who has the Apple Account can lead the user to a wrong server.**
severity: medium status: open, for the owner to accept
As described above. Nothing saved is sent, and `ssh` asks about the unknown host key. But nothing tells the user that the address was changed by another Mac. Apple's two-factor sign-in stands before it. No change is proposed for v3.0.0.

**F-4. macOS starts a build with another app's profile.**
severity: low status: bounded by the release job
Seen with a wrong profile on macOS 27.3 (rc-other-profile). Only the static check, right after signing, refuses it; a release can't pass it (`verify-bundle.test.sh`).

**F-5. The signing certificate and its password are on GitHub.**
severity: medium status: accepted with Phase 18.1, unchanged in kind
Who can change the release workflow and use its `release` environment could sign as the owner. The secrets were replaced in this phase from a file that is deleted now, by a script that prints none of it (M-288). The old certificate isn't revoked, so published versions go on starting. Who may use the environment on GitHub was not looked at here.

**F-6. Without the entitlements the switch of a sign-in is there, and says no only when pressed.**
severity: low status: accepted, as designed
"This copy of Portty can't use iCloud Keychain." Nothing is stored. Such a build doesn't pass the release's check (M-290).

**F-7. VoiceOver doesn't say that sync turned itself off, if the user is elsewhere.**
severity: low status: open (deferred-items.md)
The banner is silent; the status in Settings is spoken. A user who can't see the banner learns later that changes no longer go out.

**F-8. The test builds for the VM contain a stand-in that keeps sign-ins in an open folder.**
severity: low status: bounded
Two files behind the build tag `vmpreview`, with one fixed folder that exists only in the VM. `TestNoFakeICloudInRelease` fails if a release's file list has either. Real secrets must never be used with such a build; they weren't.

## Each threat

"Tests" are the Go and frontend tests named in the plans; they ran in the plans' full runs. "VM" is a check on a signed build, those of M-291 to M-294 with the stand-in.

| Threat | What it is | Test or check | Result |
|--------|-----------|---------------|--------|
| T-32-01 | The new key or its password is left somewhere | `replace-signing-secrets.test.sh`; VM secrets-script (M-288) | holds |
| T-32-02 | The wrong certificate is sent | the same; static check after signing | holds: four wrong files refused |
| T-32-03 | The exported file reaches iCloud Drive | secrets-replaced (M-288) | holds: it was in Downloads, and is gone |
| T-32-04 | The old certificate is revoked | said in the steps; baseline-v210 | holds: v2.1.0 starts |
| T-32-05 | An agent types a password in a VM | the owner granted the permissions himself (baseline-v210) | holds |
| T-32-06 | A build that macOS kills is delivered | VM rc-strict, rc-no-profile (M-245); rc-gate (M-248) | holds |
| T-32-07 | Saved sign-ins vanish in the other Keychain | its pin in the tests; VM update-own-sign-ins (M-247) | holds |
| T-32-08 | A final tag publishes an untried file | `internal/updater/release_workflow_test.go` (draft) | holds |
| T-32-09 | The launch gate is weakened unseen | the same, its pins | holds |
| T-32-10 | The entitlements reach too far | read above | accepted: four keys, Portty's own |
| T-32-11 | The build doesn't start where protection is on | VM rc-strict on the candidate's own file | holds |
| T-32-12 | A local build is checked instead of GitHub's | checksum against the draft (rc-gate) | holds |
| T-32-13 | Permissions or sessions are lost in the update | VM update-app, update-dmg (M-247, M-289) | holds; v2.1.0's own update may go over Finder |
| T-32-14 | Certificate details in the evidence | the gate for hashes and headers | holds |
| T-32-15 | A record carries an option or a command | `TestMerge_Refused` | holds |
| T-32-16 | An odd value ends the app at every start | `TestMerge_Refused`, `TestICloud_BridgeRefusesInTests`; VM state s8 (M-294) | holds: counted and shown |
| T-32-17 | An empty answer empties the list | `TestMerge_NothingFromNothing`, `TestConverge_Random`; VM two-remove-copy | holds |
| T-32-18 | A record sets a local mark | `TestMerge_LocalFieldNeverTravels` | holds |
| T-32-19 | Two Macs rewrite each other for ever | `TestMerge_SameTime`, `TestConverge_Random`; VM two-lists | holds: ten minutes without a write |
| T-32-20 | Something is sent while sync is off, or a secret at all | `TestSync_OffSendsNothing`; VM sync-no-secret (M-295) | holds |
| T-32-21 | Names go to an account that signs in later | `TestAccount_NoIdentity`, `_FirstAfterTurnOn`, `_Changed` | holds |
| T-32-22 | Another account's list is merged | `TestAccount_Changed`; VM state s3 | holds: sync turns off first. Fixed after the code review (WR-02) |
| T-32-23 | A crafted marker turns sync off or deletes | `TestRemove_CraftedMarker` | holds: it can only turn off |
| T-32-24 | A flood of keys fills the storage | limits of 4 KB, 1000 keys, 128 KB; VM state s7 | holds: 63 connections stay here, and Settings says so |
| T-32-25 | Settings says that all is well while nothing arrives | `syncCopy.test.ts`; VM states s9 and s10 | holds |
| T-32-26 | The only copy of a key goes with a deletion elsewhere | `TestArriving_OwnKey`, `_KeyWithoutFile`, `TestConverge_Random`; VM two-deletes | holds |
| T-32-27 | A save brings a deleted connection back | `TestCatalog_SaveDeleted`; VM two-edits | holds: Save as New Connection |
| T-32-28 | Another Mac's edit is written over unasked | `TestCatalog_SaveChanged`; VM two-edits | holds: it asks first |
| T-32-29 | A password outlives its connection | `TestArriving_Interrupted`; VM two-deletes, two-take-away | holds on this Mac; in iCloud Keychain see F-2 |
| T-32-30 | A saved sign-in goes to a host that a synced edit put in | `TestOpenTab_EditedElsewhere` | holds |
| T-32-31 | The same for one in iCloud Keychain | `TestSyncSignIn_BindingHolds` | holds |
| T-32-32 | A secret in the page, a log, an answer or the storage | `TestSecretsNowhere`; VM sync-no-secret | holds |
| T-32-33 | Another Mac's item destroys this Mac's key | `TestSyncKey_OwnKeyWins`, `TestSyncSignIn_Differs`; VM look: "Another Mac replaced…" | holds |
| T-32-34 | A browser or another Mac calls the route | `TestSyncSignIn_Refused`; VM sync-no-way-in (M-295) | holds |
| T-32-35 | Half a key pair after a failure | `TestSyncKey_OneItem` | holds |
| T-32-36 | An answer to a question about an item that is gone | `TestSyncSignIn_ChangedMeanwhile` | holds |
| T-32-37 | The last copy of a key goes without a warning | `TestSyncOff_ForAll`; VM two-take-away, each question read | holds |
| T-32-38 | A deletion elsewhere empties iCloud Keychain | `TestArriving_LeavesICloudAlone` | holds: only the Mac where the user deletes takes its items away |
| T-32-39 | A removed sign-in is still there, unsaid | `TestSyncOff_StillSynced` | holds for what Portty tried; F-2 for what it can't see |
| T-32-40 | A licence text is missing | `notices_test.go` | holds |
| T-32-41 | The stand-in is in a released app | `TestNoFakeICloudInRelease` | holds |
| T-32-42 | The stand-in's success is taken for iCloud's | said in every line and here; 32-10 | holds |
| T-32-43 | Secrets or addresses in the evidence | invented ones, replaced; the logs were searched for them | holds |
| T-32-44 | Forgotten VMs slow the Mac | `tart list` after each task | holds: off, the second one deleted |
| T-32-SC | Package installs | none in the whole phase | nothing installed |

## Not checked

- Apple's half: how iCloud delivers, what it does when two Macs write at once, an account that is signed out and in again, a storage that is really full, and iCloud Keychain itself. M-291 to M-293, by the owner in 32-10.
- macOS's stored copy of the key-value storage with an account: in the VM it held nothing of Portty's list, so the search there shows little.
- The share's addresses on a build without the stand-ins: the VM has no Tailscale, so that part ran on the test build, as in 31-10.
- A real restrictions profile of an organization, and Advanced Data Protection.
- Who may use the `release` environment on GitHub.
