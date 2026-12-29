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
- check=nothing-opens item=M-254 result=PASS evidence=evidence/vm-viewers.log note=nothing opens by itself and the app and browser refuse localhost links; behind portty attach, Apple Terminal itself opens a printed localhost address on Command-double-click; the owner accepted that on 2026-12-29 ("Leave them clickable")
- check=look-light item=M-256 result=PASS evidence=evidence/vm-look.log note=matches the spec; small observations in the evidence
- check=look-dark item=M-256 result=PASS evidence=evidence/vm-look.log note=matches the spec; small observations in the evidence
- check=owner-iphone item=M-254 result=PENDING evidence=- note=-
- check=owner-other-mac item=M-254 result=PENDING evidence=- note=-

## Resume

All checks that need no owner have a result. Open: owner-iphone and owner-other-mac, on the first v3.0 test build. No 28-06-SUMMARY.md until then.

## Unproven

- Signing in with a key or an agent against anything but macOS OpenSSH servers on loopback.
- Local Network: a sign-in to another machine after Allow, turning the switch on after Don't Allow, and the alert after a locked screen is unlocked. Also the office Mac's case (nobody at the screen).
- The update with notarized builds: the rig answered the updater's signature and notarization questions.
- A share of an SSH tab over a real tailnet, to a real iPhone and another Mac (the guest's share server is a stand-in on its own loopback).
- The phone's touch layout: Safari in the guest only had the iPhone's screen size.
- An update across a change in the contract between window, service and supervisor (no two builds with such a change exist).
- A silent dead link: only a killed sshd was tried, which closes the connection at once.

## Accepted limits, for the owner

- **A web address that secretly points at your own Mac.** A public name (DNS) can be set to 127.0.0.1. Portty can't tell without looking it up, so such a link opens. Any web page can hold the same link. (T-28-29)
- **A `ProxyCommand ssh ...` you wrote yourself** is a separate ssh without Portty's forced options. (T-28-32)
- **Apple's Terminal keeps its own links.** Behind `portty attach`, a `localhost` address a server prints can be opened there with Command-double-click, as with plain ssh. Portty itself opens none. (owner, 2026-12-29)
- **kitty's own clipboard protocol.** Behind `portty attach` in the kitty terminal, a server can ask for your clipboard through OSC 5522, which Portty does not filter. kitty asks you before every read. (T-28-41)
- **A Mac still on an older Portty** that views an SSH tab does not get the new link rules (from 28-04).

- **Known-hosts override.** Portty replaces only `UserKnownHostsFile /dev/null` and `none`. Any other file named in the config is used as written.
- **Sharing from the sidebar with one click** does not show the line "Viewers get a shell on {server}."; the share popover does.
- **A newer saved file:** clicking a row whose connection is invalid does nothing.

## Small defects to fix later (28-06 findings)

- ~~After Don't Allow in the Local Network question, the tab says only "No route to host", with no hint about the setting.~~ Fixed in b45d70dd; not seen in the VM yet.
- ~~Clicking a row of a running session does not move the keyboard to the terminal (shell tabs too).~~ Fixed in 36a0d382; not seen in the VM yet. Return and Space leave the keyboard on the row. Rows under Other Macs are unchanged.
- ~~After the connection sheet, opened with the mouse, is closed with Esc, the focus is not back on the + button.~~ Fixed in 48c0ded5; not seen in the VM yet.
- ~~The port's error text wraps to three lines.~~ Fixed in cfdbf5d6: "Use 1 to 65535." takes two; not seen in the VM yet.
- An installed v2.x waits only 3 s for the update installer (fixed in b289e8cf for updates from v3.0 on). The update from v2.1.0 to v3.0.0 may stop at the download: test it in the VM and say it in the release notes (Phase 32).

## For later phases

- Phase 32: the two owner checks (iPhone, other Mac) need a notarized v3.0 build on both Macs, so they can run on the release candidate.

- Phase 29: how long a silent dead link stays quiet was not measured here. Portty sets no ServerAlive option, so it is left to ssh, the SSH config and TCP. ssh's own reason for a dropped link is hidden after a full-screen program (dropped-fullscreen); keeping it needs the supervisor to read ssh's error output.
- Phase 30: a jump ssh is started with the same `-F` file as the connection (seen in the process list), and a changed key on the jump host stops the connect whatever the config says.
- Phase 32: a saved file with a newer schemaVersion still lists and connects, with changes disabled; an unreadable file is left as it is.
