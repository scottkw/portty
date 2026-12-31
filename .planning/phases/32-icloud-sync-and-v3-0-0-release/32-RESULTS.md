# Phase 32: Results

One line per check: `- check=NAME item=M-NNN result=PASS|FAIL|PARTIAL|PENDING evidence=evidence/x.log note=…`. A measured fact: `- fact=NAME result=… evidence=… design=…`. Each plan adds its lines as PENDING before it starts checking. A new executor goes on at the first PENDING line.

## Facts

- fact=keychain-access-locked result=PASS evidence=evidence/vm-baseline.log design=macOS 27.3 asks for the login password before Keychain Access opens at all, and Cancel closes it. No agent can rehearse a click in it; the owner's steps start with that password.
- fact=signed-static result=PASS evidence=evidence/signing-local.log design=v2.9.31 signed with only the certificate given carries six entitlements and the profile and passes both gates; signed with `PROFILE=` it still passes `verify-bundle.sh --signed`, and only the static check refuses it, naming the missing profile. So the static check runs right after signing everywhere.
- fact=managed-read result=PENDING evidence=- design=32-03

## Checks

- check=secrets-script item=M-288 result=PASS evidence=evidence/vm-baseline.log note=the right file accepted, four wrong ones and a wrong password refused in the guest, with a gh that only notes; the clicks in Keychain Access before it were not rehearsed
- check=secrets-replaced item=M-288 result=PASS evidence=evidence/vm-baseline.log note=the owner exported from Keychain Access and ran the script on 2026-12-30, twice, both times to its last line; `gh secret list --env release` shows both names dated 2026-12-30T18:52:11Z; the file is gone from Downloads
- check=notary-login item=M-288 result=PASS evidence=evidence/vm-baseline.log note=exit 0 on 2026-12-30 with the screen unlocked; the 69 of before came from the locked screen, so Task 3 part B is dropped
- check=baseline-v210 item=M-288 result=PASS evidence=evidence/vm-baseline.log note=both permissions granted by the owner on 2026-12-30, still there after a restart, Test Capture works, Gatekeeper is on
- check=rc-gate item=M-248 result=PENDING evidence=- note=32-03
- check=rc-strict item=M-245 result=PENDING evidence=- note=32-03
- check=rc-no-profile item=M-245 result=PENDING evidence=- note=32-03
- check=rc-other-profile item=M-245 result=PENDING evidence=- note=32-03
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
