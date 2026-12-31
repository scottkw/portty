# Phase 32: Results

One line per check: `- check=NAME item=M-NNN result=PASS|FAIL|PARTIAL|PENDING evidence=evidence/x.log note=…`. A measured fact: `- fact=NAME result=… evidence=… design=…`. Each plan adds its lines as PENDING before it starts checking. A new executor goes on at the first PENDING line.

## Facts

- fact=keychain-access-locked result=PASS evidence=evidence/vm-baseline.log design=macOS 27.3 asks for the login password before Keychain Access opens at all, and Cancel closes it. No agent can rehearse a click in it; the owner's steps start with that password.
- fact=signed-static result=PASS evidence=evidence/signing-local.log design=v2.9.31 signed with only the certificate given carries six entitlements and the profile and passes both gates; signed with `PROFILE=` it still passes `verify-bundle.sh --signed`, and only the static check refuses it, naming the missing profile. So the static check runs right after signing everywhere.
- fact=managed-read result=PARTIAL evidence=evidence/vm-rc1-gate.log design=Read right at a program's start: there or not, forced or not, and what it says; an ordinary setting of the user is told apart. But a program that is already running never saw the setting come, change or go within 20 to 30 s, neither with a new object nor after CFPreferencesAppSynchronize nor after cfprefsd was started again; only the file itself shows a change at once. So "read at every pass" in 32-05 doesn't hold with a file put there by hand: decide before 32-05 whether Portty reads the file, reads once at its start, or uses the UI-SPEC's "If it fails". A real profile tells macOS of the change, and that is unproven.
- fact=icloud-without-account result=PASS evidence=evidence/vm-no-icloud.log design=Without an Apple Account macOS gives no identity, and its key-value databases hold nothing of Portty after turning sync on, edits, a deletion and a restart. macOS takes an item for iCloud Keychain all the same, and a restart doesn't lose it; so a switch that is on says nothing about syncing, as the design assumes. Whether the storage gives a notice wasn't seen: Portty doesn't log it.

## Checks

- check=secrets-script item=M-288 result=PASS evidence=evidence/vm-baseline.log note=the right file accepted, four wrong ones and a wrong password refused in the guest, with a gh that only notes; the clicks in Keychain Access before it were not rehearsed
- check=secrets-replaced item=M-288 result=PASS evidence=evidence/vm-baseline.log note=the owner exported from Keychain Access and ran the script on 2026-12-30, twice, both times to its last line; `gh secret list --env release` shows both names dated 2026-12-30T18:52:11Z; the file is gone from Downloads
- check=notary-login item=M-288 result=PASS evidence=evidence/vm-baseline.log note=exit 0 on 2026-12-30 with the screen unlocked; the 69 of before came from the locked screen, so Task 3 part B is dropped
- check=baseline-v210 item=M-288 result=PASS evidence=evidence/vm-baseline.log note=both permissions granted by the owner on 2026-12-30, still there after a restart, Test Capture works, Gatekeeper is on
- check=rc-gate item=M-248 result=PASS evidence=evidence/vm-rc1-gate.log note=GitHub's release run of v3.0.0-rc.1: static checks passed right after signing, the launch gate green between notarization and the DMG, its canary killed; the release is a draft and a pre-release; the DMG matches checksums.txt
- check=rc-strict item=M-245 result=PASS evidence=evidence/vm-rc1-gate.log note=the whole gate is green for the app out of the candidate's DMG, protection on, canary killed. It was red twice before, in the first minutes of two new guests: no answer within 30 s, nothing refused. macOS looks at each new copy for 10 to 35 s there, at 2.1.0 without entitlements as long as at the candidate; the second start takes no time. The gate wasn't changed
- check=rc-no-profile item=M-245 result=PASS evidence=evidence/vm-rc1-gate.log note=refused by the static check, and killed by macOS at its start (137) as command, symlink and service; the app doesn't open
- check=rc-other-profile item=M-245 result=PASS evidence=evidence/vm-rc1-gate.log note=refused by the static check, which names the entitlement; macOS 27.3 itself still starts it, as in Phase 27, so only the static check stands between such a build and a release
- check=update-app item=M-247 result=PASS evidence=evidence/vm-rc1-update.log note=twice, each in a fresh clone: same session IDs and shells, no number missing, both permissions on, macOS asked nothing. But these were tries 4 and 5; tries 1 to 3 went over Finder (update-finder). v2.1.0 allows its installer 3 s, and here it took 2963 and 1694 ms
- check=update-own-sign-ins item=M-247 result=PASS evidence=evidence/vm-rc1-update.log note=password, key passphrase and private key saved by v2.9.29 without entitlements sign in after the update to 2.9.32, by the window and by the service alone, nothing typed, no window of macOS; one more saved, read again and removed
- check=update-dmg item=M-289 result=PASS evidence=evidence/vm-rc1-dmg.log note=v3.0.0-rc.1's DMG over the published v2.1.0: macOS's question about a downloaded app with Open, Portty's Replace, 31 s in all; same sessions and shells, no number missing, both permissions on; macOS didn't ask about the Downloads folder
- check=update-finder item=M-289 result=PASS evidence=evidence/vm-rc1-dmg.log note=came by itself in 3 of 5 tries, no load needed. The user sees a yellow banner "Portty couldn't start the installer. The download is shown in Finder.", the DMG in a Finder window, and in 2 of 3 macOS's message "Portty.app is damaged and can't be opened", once only after the double-click on the new Portty. Nothing is damaged: v2.1.0 deletes its installer while macOS still checks it. OK, then the DMG, Open and Replace: no session, number or permission lost
- check=no-account item=M-290 result=PASS evidence=evidence/vm-no-icloud.log note=signed 2.9.35, as a release is built: Waiting for iCloud with its sentence, also after a restart; off says No copy seen in iCloud; a connection saved, edited and deleted; both saved passwords sign in; macOS's own databases have nothing of Portty; connections.json the same but for the edits
- check=no-entitlement item=M-290 result=PASS evidence=evidence/vm-no-icloud.log note=2.9.37: same status and words, no crash, nothing in the logs that repeats, saved password works. This plan expected no switch for a sign-in; it is there, as UI-SPEC section 4 and 32-07-PLAN have it, stays off when pressed and says that this copy of Portty can't use iCloud Keychain (status -34018). The static check refuses such a build
- check=managed-setting item=M-290 result=PASS evidence=evidence/vm-no-icloud.log note=managed-read is PARTIAL, so the other text was checked: both settings forced to no while Portty ran, at a start with sync on and off, and gone again: always Waiting for iCloud with 'or your organization may block it', no Blocked; both switches work both ways, a sign-in still goes into the Keychain here. A file put there by hand, not a real profile
- check=synced-item-local item=M-290 result=PASS evidence=evidence/vm-no-icloud.log note=without an account macOS takes the item from the background service, which reads it back and signs in with the window quit; still there after the guest's restart; Remove… takes it out. This Mac's own copy was there too, so the log doesn't show which of the two signed in
- check=two-lists item=M-291 result=PENDING evidence=evidence/vm-two-macs.log note=-
- check=two-edits item=M-291 result=PENDING evidence=evidence/vm-two-macs.log note=-
- check=two-deletes item=M-291 result=PENDING evidence=evidence/vm-two-macs.log note=-
- check=two-remove-copy item=M-291 result=PENDING evidence=evidence/vm-two-macs.log note=-
- check=two-sign-in item=M-292 result=PENDING evidence=evidence/vm-two-macs.log note=-
- check=two-take-away item=M-293 result=PENDING evidence=evidence/vm-two-macs.log note=-
- check=sync-look-light item=M-294 result=PENDING evidence=evidence/vm-sync-look.log note=-
- check=sync-look-dark item=M-294 result=PENDING evidence=evidence/vm-sync-look.log note=-
- check=sync-voiceover item=M-294 result=PENDING evidence=evidence/vm-sync-look.log note=-
- check=sync-no-way-in item=M-295 result=PENDING evidence=evidence/vm-sync-no-way-in.log note=-
- check=sync-no-secret item=M-295 result=PENDING evidence=evidence/vm-sync-no-way-in.log note=-

## Unproven

- What macOS shows after the password in part C: the window that chooses the app for Screen Recording, and Portty in both lists.
- What a real restrictions profile does to a Portty that is running (managed-read). Installing one asks for a password.
- How often v2.1.0's update goes over Finder on a real Mac. macOS looked at a copy of the published v2.1.0 for 1.9 to 8.4 s in these guests, and v2.1.0 allows 3.
- macOS's question about the Downloads folder after an install from there (M-170): it didn't come in this guest.

## Accepted limits, for the owner

- The 3 seconds are in the published v2.1.0 and can't be changed any more. Updates from v3.0.0 on wait 30 seconds (b289e8cf); macOS's longest look at a new copy was 35 s, in the first minutes of a new guest. Only the release notes can help here.

## For the release notes

Updating from v2.1.0, as seen in the VM (docs/releases/v3.0.0.md, 32-11):

> If Portty 2.1.0 says that it couldn't start the installer, the download is open in Finder: double-click it, double-click Portty in the window that opens, then choose **Open** and **Replace**; your sessions keep running. macOS may also say that "Portty.app" is damaged; nothing is, so choose **OK** and go on.

What is in iCloud (README, 32-11; owner, 2026-12-31): names, server addresses, user names, key file paths and sign-in choices of the saved connections. Apple encrypts them in transit and on its servers, but by default holds the keys, so it could read them. Passwords and keys are never among them: they go only through iCloud Keychain, which is end-to-end encrypted, and only where the user turned that on.
