# Phase 32: Results

One line per check: `- check=NAME item=M-NNN result=PASS|FAIL|PARTIAL|PENDING evidence=evidence/x.log note=…`. A measured fact: `- fact=NAME result=… evidence=… design=…`. Each plan adds its lines as PENDING before it starts checking. A new executor goes on at the first PENDING line.

## Facts

- fact=keychain-access-locked result=PASS evidence=evidence/vm-baseline.log design=macOS 27.3 asks for the login password before Keychain Access opens at all, and Cancel closes it. No agent can rehearse a click in it; the owner's steps start with that password.

## Checks

- check=secrets-script item=M-288 result=PASS evidence=evidence/vm-baseline.log note=the right file accepted, four wrong ones and a wrong password refused in the guest, with a gh that only notes; the clicks in Keychain Access before it were not rehearsed
- check=secrets-replaced item=M-288 result=PENDING evidence=- note=owner, Task 3 part A
- check=notary-login item=M-288 result=PENDING evidence=evidence/vm-baseline.log note=the check of 2026-12-30 ended with 69 while this Mac's screen was locked; check again unlocked, Task 3 part B only if it still fails
- check=baseline-v210 item=M-247 result=PENDING evidence=evidence/vm-baseline.log note=the published v2.1.0 is installed in portty-v210, both permissions off; every click up to the password windows is rehearsed. Waits for the owner, Task 3 part C: three passwords, the third for "App Store & Known Developers", because the image comes with Gatekeeper off

## Unproven

- Everything in Keychain Access after its first password window: the rows, **Export Items…**, the format, the password for the file, the question for the key. The labels are read from the app's own files, not seen on the screen.
- That a file written by Keychain Access itself is read like one written by `security export`. Both should use the same routine of macOS, which was not checked; the owner's run is the first real try, and a file that can't be read is refused before anything is sent.
- What macOS shows after the password in part C: the window that chooses the app for Screen Recording, and Portty in both lists.
- That GitHub signs with the new certificate (M-248, 32-03).

## Accepted limits, for the owner

## For the release notes
