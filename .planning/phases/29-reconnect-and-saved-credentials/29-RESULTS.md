# Phase 29 results

## The Keychain proof (29-02, M-257)

2026-12-29 (guest UTC), portty-test, macOS 27.3, SIP and Gatekeeper on. Portty 2.9.3 and 2.9.4, Developer ID signed (not notarized), both from commit d219b242. The command, what was expected and what was seen are in `evidence/vm-proof.log`.

- check=askpass-sshd item=M-257 result=PASS evidence=evidence/vm-proof.log note=the signed bundle's helper took ssh's question from a real sshd; the question was "(sshcheck@server) Password:" (PAM, keyboard-interactive)
- check=keychain-save item=M-257 result=PASS evidence=evidence/vm-proof.log note=saved with one answer on the socket; the next session signed in with nothing typed
- check=keychain-window-quit item=M-257 result=PASS evidence=evidence/vm-proof.log note=with the window hidden by Quit GUI Only, and again with only the service running
- check=keychain-screen-locked item=M-257 result=PASS evidence=evidence/vm-proof.log note=screen locked before and after; signed in by itself
- check=keychain-after-wake item=M-257 result=PARTIAL evidence=evidence/vm-proof.log note=the guest refuses to sleep (error 0xe00002e2) and was not suspended, because the running virtual Mac was not this plan's to stop; the login Keychain reports no-timeout with no lock-on-sleep
- check=keychain-locked item=M-257 result=PASS evidence=evidence/vm-proof.log note=the locked line came 83 ms after the session request; typing signed in; no question to save followed
- check=update-new-tab item=M-257 result=PASS evidence=evidence/vm-proof.log note=a 2.9.4 supervisor read the item a 2.9.3 supervisor wrote
- check=update-old-tab item=M-257 result=PASS evidence=evidence/vm-proof.log note=same process id, 2.9.3 code before Return and 2.9.4 after, signed in by itself; unlocked and with the screen locked
- check=keychain-app-delete item=M-257 result=PASS evidence=evidence/vm-proof.log note=deleted in the 2.9.4 window; record and item gone
- check=no-dialog item=M-257 result=PASS evidence=evidence/vm-proof.log note=no dialog from any Portty step; after `security lock-keychain`, `security` itself and macOS's assistantd asked for the Keychain password, both cancelled before Portty connected

- proof=PASS

## Unproven

- A wake from sleep, and a Keychain that locked itself on sleep or after a timeout (29-06, owner-sleep).
- Replacing a saved password on a signed build (the Keychain update call). Only the first write, reads and the delete ran there.
- A notarized build: these two were not.
