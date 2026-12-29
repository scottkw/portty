# Phase 28 results: signed-build checks in the virtual Mac (plan 28-06)

Builds: Portty 2.9.1 and 2.9.2 from e4a56481 (the update checks: from b289e8cf; the viewer checks: 2.9.2 from 44432a05), guest macOS 27.3 with SIP on. Evidence paths are relative to this folder.

## Checks

- check=signin-agent item=M-249 result=PASS evidence=evidence/vm-signin.log note=key only in the login agent, signed in from a Finder start
- check=signin-key item=M-249 result=PASS evidence=evidence/vm-signin.log note=saved connection; port, user and SetEnv from the config applied; agent key not offered
- check=signin-passphrase item=M-249 result=PASS evidence=evidence/vm-signin.log note=asked in the tab
- check=signin-password item=M-249 result=PASS evidence=evidence/vm-signin.log note=wrong passwords: message stays until Return; right one signs in
- check=signin-code item=M-249 result=PASS evidence=evidence/vm-signin.log note=PAM module asks Verification code, wrong then right
- check=reopen item=M-249 result=PASS evidence=evidence/vm-signin.log note=window close and a new GUI process from Finder; after a new start the terminal needs a click
- check=parity item=M-249 result=PASS evidence=evidence/vm-signin.log note=no difference from the shell tab; Portty has no bell handling in either
- check=newkey item=M-249 result=PASS evidence=evidence/vm-signin.log note=no, then yes
- check=changedkey item=M-250 result=PASS evidence=evidence/vm-signin.log note=warning although the config set StrictHostKeyChecking no and UserKnownHostsFile /dev/null
- check=jump item=M-251 result=PASS evidence=evidence/vm-signin.log note=jump ssh runs with -F Portty file
- check=jump-changedkey item=M-251 result=PASS evidence=evidence/vm-signin.log note=stopped with StrictHostKeyChecking no and with UserKnownHostsFile /dev/null on the jump host
- check=dropped-fullscreen item=M-255 result=PARTIAL evidence=evidence/vm-signin.log note=the screen is usable and Portty's line is readable, but ssh's own message (why the link ended) is not visible after vim or top
- check=localnet-prompt item=M-252 result=PARTIAL evidence=evidence/vm-local-network.log note=the alert names Portty; the first connect already fails with No route to host and the tab does not mention Local Network; after Allow TCP connects, but the guests cannot reach each other, so no full sign-in
- check=localnet-window-closed item=M-252 result=PASS evidence=evidence/vm-local-network.log note=same alert with the window closed
- check=localnet-locked item=M-252 result=PARTIAL evidence=evidence/vm-local-network.log note=no alert on the lock screen; what happens after unlocking was not seen
- check=update-live item=M-253 result=PASS evidence=evidence/vm-update.log note=needed a fix (b289e8cf); same sessions, no gap in the counter; builds not notarized, the rig answered the updater's checks
- check=update-held item=M-253 result=PASS evidence=evidence/vm-update.log note=the waiting tab survived; Return closed it
- check=update-between item=M-253 result=PASS evidence=evidence/vm-update.log note=the old service started the new supervisor and the session worked
- check=attach item=M-254 result=PASS evidence=evidence/vm-viewers.log note=works as a shell after a fix (44432a05): Apple Terminal lost all output after a status bar redraw, in shell tabs too
- check=browser item=M-254 result=PASS evidence=evidence/vm-viewers.log note=normal and iPhone size; touch layout needs the real iPhone
- check=nothing-opens item=M-254 result=PARTIAL evidence=evidence/vm-viewers.log note=nothing opens by itself and the app and browser refuse localhost links; behind portty attach, Apple Terminal itself opens a printed localhost address on Command-double-click; owner decides
- check=look-light item=M-256 result=PASS evidence=evidence/vm-look.log note=matches the spec; small observations in the evidence
- check=look-dark item=M-256 result=PASS evidence=evidence/vm-look.log note=matches the spec; small observations in the evidence
- check=owner-iphone item=M-254 result=PENDING evidence=- note=-
- check=owner-other-mac item=M-254 result=PENDING evidence=- note=-

## Resume

Continue at the first PENDING line.

## Unproven

- Signing in with a key or an agent against anything but macOS OpenSSH servers on loopback.
- Local Network: a sign-in to another machine after Allow, turning the switch on after Don't Allow, and the alert after a locked screen is unlocked. Also the office Mac's case (nobody at the screen).
- The update with notarized builds: the rig answered the updater's signature and notarization questions.
