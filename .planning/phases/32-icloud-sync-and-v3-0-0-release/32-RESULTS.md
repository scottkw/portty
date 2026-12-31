# Phase 32: Results

One line per check: `- check=NAME item=M-NNN result=PASS|FAIL|PARTIAL|PENDING evidence=evidence/x.log note=…`. A measured fact: `- fact=NAME result=… evidence=… design=…`. Each plan adds its lines as PENDING before it starts checking. A new executor goes on at the first PENDING line.

## Facts

- fact=keychain-access-locked result=PASS evidence=evidence/vm-baseline.log design=macOS 27.3 asks for the login password before Keychain Access opens at all, and Cancel closes it. No agent can rehearse a click in it; the owner's steps start with that password.
- fact=signed-static result=PASS evidence=evidence/signing-local.log design=v2.9.31 signed with only the certificate given carries six entitlements and the profile and passes both gates; signed with `PROFILE=` it still passes `verify-bundle.sh --signed`, and only the static check refuses it, naming the missing profile. So the static check runs right after signing everywhere.
- fact=managed-read result=PARTIAL evidence=evidence/vm-rc1-gate.log design=Read right at a program's start: there or not, forced or not, and what it says; an ordinary setting of the user is told apart. But a program that is already running never saw the setting come, change or go within 20 to 30 s, neither with a new object nor after CFPreferencesAppSynchronize nor after cfprefsd was started again; only the file itself shows a change at once. So "read at every pass" in 32-05 doesn't hold with a file put there by hand: decide before 32-05 whether Portty reads the file, reads once at its start, or uses the UI-SPEC's "If it fails". A real profile tells macOS of the change, and that is unproven.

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
