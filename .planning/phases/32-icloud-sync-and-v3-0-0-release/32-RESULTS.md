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
- check=update-app item=M-247 result=PENDING evidence=- note=32-03
- check=update-own-sign-ins item=M-247 result=PENDING evidence=- note=32-03
- check=update-dmg item=M-289 result=PENDING evidence=- note=32-03
- check=update-finder item=M-289 result=PENDING evidence=- note=32-03

## Unproven

- What macOS shows after the password in part C: the window that chooses the app for Screen Recording, and Portty in both lists.
- That GitHub signs with the new certificate (M-248, 32-03).
- That macOS starts a Portty signed with the entitlements and the profile, and that v3.0 test builds still read what they saved before (32-03).

## Accepted limits, for the owner

## For the release notes
