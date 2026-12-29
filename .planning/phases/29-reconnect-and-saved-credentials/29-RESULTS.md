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

## The finished phase (29-06)

Portty 2.9.5 and 2.9.6, Developer ID signed (not notarized), both first from commit 3f36deab, then again from 3c6dddf7 and 6b3121b2 with the fixes this plan made, in portty-test (macOS 27.3, SIP and Gatekeeper on). The update in the middle and the unattended checks ran on the last pair. How it was set up: `evidence/vm-setup.log`.

- check=cut-network item=M-258 result=PASS evidence=evidence/vm-link.log note=dropped: 20.4 to 26.6 s to the line, reset while typing: 2.1 s; ssh's own lines readable in every viewer; the ssh_packet_write_poll line was never seen
- check=cut-interface item=M-258 result=PASS evidence=evidence/vm-link.log note=27.7 s idle, 20.5 s while typing; the server was the guest itself by its network address, because the two guests can't reach each other
- check=cut-sleep item=M-258 result=PARTIAL evidence=evidence/vm-link.log note=no guest can sleep or be resumed here; with ssh and its supervisor stopped for 150 s behind a dead link the line came 18.1 s after they went on; owner-sleep remains
- check=cut-fullscreen item=M-258 result=PASS evidence=evidence/vm-link.log note=cut by killing the server's process for the connection, not the network; vim and top: both messages readable, normal screen, visible cursor, no mouse codes, history there; settles M-255
- check=exit-normal item=M-258 result=PASS evidence=evidence/vm-link.log note=exit and exit 3 close the tab, exit 255 holds it with the closing line, as in Phase 28
- check=reconnect-app item=M-259 result=PASS evidence=evidence/vm-viewers.log note=one sign-in, typing goes on at once; Return and Space held on the button type nothing
- check=reconnect-attach item=M-259 result=PASS evidence=evidence/vm-viewers.log note=after the fix 0adf59c0; before it the prompt was hidden under the status line
- check=reconnect-browser item=M-259 result=PASS evidence=evidence/vm-viewers.log note=also in a page opened or reloaded while the tab is lost
- check=reconnect-phone-size item=M-259 result=PASS evidence=evidence/vm-viewers.log note=Safari at 390 points, also as a touch device; the 44-point button and the real keyboard are owner-iphone
- check=two-presses item=M-259 result=PASS evidence=evidence/vm-viewers.log note=after the fix 3c6dddf7; before it a Return 25 to 60 ms after the press reached the new shell as an empty line
- check=late-press item=M-259 result=PASS evidence=evidence/vm-viewers.log note=nothing typed, no second sign-in
- check=edited item=M-259 result=PASS evidence=evidence/vm-viewers.log note=the new port was used
- check=deleted item=M-259 result=PASS evidence=evidence/vm-viewers.log note=line, banner without button, End Session text
- check=localnet-reconnect item=M-259 result=PARTIAL evidence=evidence/vm-viewers.log note=no macOS question after a reconnect, also with a gateway address; no sign-in to another machine was possible
- check=update-lost item=M-260 result=PASS evidence=evidence/vm-viewers.log note=name, history and share stayed, still lost in the app and in Safari after the update; Reconnect ran the new build
- check=save-password item=M-261 result=PASS evidence=evidence/vm-signin.log note=asked once, saved, the next tab signed in with nothing typed
- check=save-passphrase item=M-261 result=PASS evidence=evidence/vm-signin.log note=the next tab signed in with the saved passphrase
- check=save-key item=M-261 result=PASS evidence=evidence/vm-signin.log note=also with the key file moved away; under Automatic another default key still signs in, and with none taken the tab says how to go on
- check=save-replace item=M-261 result=PASS evidence=evidence/vm-signin.log note=one refused try, then Replace Password; the next tab used the new one
- check=save-choices item=M-261 result=PASS evidence=evidence/vm-signin.log note=x asks again in the next new tab, Never doesn't; both can be changed in the sheet
- check=save-locked item=M-261 result=PASS evidence=evidence/vm-signin.log note=the banner says so and keeps the button; new tabs say so and let it be typed; no dialog from Portty
- check=browser-no-question item=M-261 result=PASS evidence=evidence/vm-signin.log note=1100 and 390 points wide, no banner and no such word in the page
- check=browser-refused item=M-261 result=PASS evidence=evidence/vm-signin.log note=403 for the page's own script and for any request with browser headers
- check=peer-save item=M-261 result=PARTIAL evidence=evidence/vm-signin.log note=no second Mac: the share route was called as another Mac's service calls it, it saved and the next tab signed in; owner-other-mac remains
- check=details-changed item=M-262 result=PASS evidence=evidence/vm-signin.log note=after a changed port and after a ProxyJump added in the config; not used, asked, and used again with the old details
- check=rejected-once item=M-262 result=PASS evidence=evidence/vm-signin.log note=one failed try in the server's log
- check=jump-typed item=M-262 result=PASS evidence=evidence/vm-signin.log note=the jump host's password is always typed and never offered
- check=code-after-password item=M-262 result=PASS evidence=evidence/vm-signin.log note=the code is typed and never offered; also with a password change forced in the same sign-in, nothing is offered
- check=saved-line item=M-263 result=PASS evidence=evidence/vm-signin.log note=each kind, nothing saved, after an edit, and on the second build
- check=remove item=M-263 result=PASS evidence=evidence/vm-signin.log note=all three items gone, the key file untouched
- check=remove-locked item=M-263 result=PASS evidence=evidence/vm-signin.log note=macOS lets Portty list and delete its items while the Keychain is locked, so Remove and Delete work; the two "Couldn't" texts did not appear
- check=delete-saved item=M-263 result=PASS evidence=evidence/vm-signin.log note=with a session running and with a key whose file is gone; items gone
- check=secrets-nowhere item=M-264 result=PASS evidence=evidence/vm-secrets.log note=no secret found; the planted copy was; the six digits of the code occur by chance in other programs' log numbers; Match exec and KnownHostsCommand got nothing
- check=no-key-on-disk item=M-264 result=PASS evidence=evidence/vm-secrets.log note=only the user's own key files; the saved key signs in without its file
- check=unattended-password item=M-265 result=PASS evidence=evidence/vm-secrets.log note=window quit, only the service, and screen locked
- check=unattended-passphrase item=M-265 result=PASS evidence=evidence/vm-secrets.log note=window quit, only the service, and screen locked
- check=unattended-key item=M-265 result=PASS evidence=evidence/vm-secrets.log note=window quit, only the service, and screen locked
- check=unattended-update item=M-265 result=PASS evidence=evidence/vm-secrets.log note=all three kinds in new tabs and in tabs from before; also a helper that started after the app was replaced
- check=look-light item=M-266 result=PASS evidence=evidence/vm-look.log note=as in UI-SPEC after two fixes (0adf59c0, 6b3121b2)
- check=look-dark item=M-266 result=PASS evidence=evidence/vm-look.log note=as in UI-SPEC; also the sheet in the shortest window; the passphrase-only and Replace banners were seen in Light only
- check=look-phone item=M-266 result=PASS evidence=evidence/vm-look.log note=Safari at 390 points, Light and Dark; the touch size of the button is owner-iphone
- check=banner-resize item=M-266 result=PASS evidence=evidence/vm-look.log note=the whole program stays visible and nothing is typed into it; vim takes the new size with the next key, as with every banner of Portty
- check=owner-iphone item=M-259 result=PENDING evidence=- note=Reconnect once on the real iPhone; no save question, no keyboard jumps up
- check=owner-other-mac item=M-259,M-261 result=PENDING evidence=- note=Reconnect once, then Save Password there; use a server on another machine and note any Local Network question (localnet-reconnect)
- check=owner-sleep item=M-257,M-258 result=PENDING evidence=- note=lid closed five minutes with a saved password; lost or alive, then Reconnect signs in by itself or says the Keychain is locked (keychain-after-wake)

## Resume

Everything but the owner's three lines is done (29-06). Go on with owner-iphone, owner-other-mac and owner-sleep when a v3.0 test build is on the owner's Macs; until then SSHT-07 stays open.

## Unproven

- A real sleep and wake, and a Keychain that locked itself on sleep or after a timeout. No guest can sleep (owner-sleep).
- The real iPhone: the 44-point Reconnect button, and that no keyboard jumps up (owner-iphone).
- The app on another Mac: the banner that names the Mac running the tab, and a saved sign-in from there. Only its request was sent by hand (owner-other-mac).
- A server on another machine: every server here was the guest itself, also in cut-interface. The two guests couldn't reach each other.
- What macOS's Local Network question does to a sign-in to another machine after a reconnect. It never appeared here.
- ssh's line "ssh_packet_write_poll" for a broken connection was never seen; the unit test covers it.
- A notarized build: these were Developer ID signed only, and the update's signature answers came from the test rig.
- On a signed build: the texts "Couldn't check what's saved", "Couldn't remove it" and "Couldn't save to the Keychain", the one for a key Portty can't use, and "It's too late to save this one". macOS never gave a reason for them; the unit tests cover them.
- The environment of ssh itself: macOS hides it. The ones of Portty's own processes were searched.
- Safari is the only browser that was used.
- In Dark: the banners for a passphrase alone and for Replace. They are the same banner with other words.
- A network cut while vim or top runs: those two were cut by killing the server's process. The way back to the normal screen is the same code for every loss.

## Accepted limits, for the owner

- If you set a longer keepalive yourself in `~/.ssh/config`, your value wins, and "connection lost" can take longer than about a minute.
- Portty recognises a password question by its text, "Password:" without the spaces at its end. A server that asks in other words gets no saved password; you type it.
- A program that runs under your own account can call the address of the save question by hand and answer it. It can't read a secret that way.
- A tab that signs in with a saved key uses no ssh agent and forwards none.
- Portty saves the key that ssh itself says the server accepted, never one it guessed.
- A passphrase isn't offered for saving when it was typed at the last question ssh allows and only that try worked. It is offered at a later sign-in where an earlier try works.
- While your Mac's Keychain is locked, a saved sign-in can still be removed. macOS allows that; reading it, it doesn't.
- When a banner leaves, a full-screen program such as vim takes the free rows with the next key you press, not at once. All of Portty's banners do this.
- Right after a Mac starts, or in the moment its screen locks, a sign-in can take some seconds. In the virtual Mac the first one took 8 to 18 s; plain ssh was slow there too.
- After another viewer presses Reconnect, a Return typed within a quarter of a second is dropped.

## For later phases

- Phase 30 (SFTP): the askpass helper and its messages can be used again. It answers only when it is Portty's own program file and writes to the pipe that this ssh reads, also after the app on disk was replaced. A `Match exec` or `KnownHostsCommand` line gets nothing.
- Phase 32 (sync): a Keychain item is one per connection and kind (password, passphrase, key), with a readable note of the target it was saved for and, for a key, its file. Listing and deleting work with a locked Keychain, reading and writing don't.
- Local Network: no question appeared for the guest's own network address or for its gateway, before or after a reconnect. It has to be looked at on the owner's Macs.
- After a guest start the service came up 45 s after the window program (11:48:01, 11:48:47). See `deferred-items.md`.
