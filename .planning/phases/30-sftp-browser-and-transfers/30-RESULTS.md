# Phase 30: Results

What was measured for the SFTP browser, one line per fact. Task 1 of 30-01 measured these in a real WKWebView, with a throwaway app in the guest `portty-test` on 2026-12-29. Later plans add their own lines.

## Facts to prove early (UI-SPEC)

- fact=keys result=PASS evidence=evidence/spike.log design=as in UI-SPEC section 3, no change of the Edit menu. Every key reaches the page as keydown before the menu sees it, and preventDefault keeps the menu from acting. In a text field and in the terminal ⌘A, ⌘C, ⌘V, ⌘X and ⌘Z keep their usual meaning.
- fact=terminal-drop result=PASS evidence=evidence/spike.log design=the option can be on (30-06). Today a Finder drop on a terminal does nothing at all, and with the option on and no listener it does the same nothing. The page may listen only while an SFTP tab is the visible one.
- fact=drop-place result=PASS evidence=evidence/spike.log design=folder rows can be drop targets (30-06). The coordinates equal the page's own at all four corners and at the first and last point of a 28px row, in a normal window and in full screen. No correction for the title bar.
- fact=pointer-drag result=PASS evidence=evidence/spike.log design=pointer events with pointer capture (30-06). No native drag starts, the events go on outside the window, Esc arrives. Text selection has to be prevented, see below.
- fact=rows result=PASS evidence=evidence/spike.log design=10,000 entries in one reply, about 60 rows drawn. First paint 55 to 66 ms and 306 ms in the very first run (bound 500), new sort 38 to 103 ms (bound 200), longest frame while scrolling 57 ms (bound 100). One frame of 244 ms in the very first run, while a screenshot of the guest was taken; it did not come back in five more runs, two of them in a freshly started app.
- fact=voiceover result=PASS evidence=evidence/spike.log design=role listbox with aria-activedescendant, aria-posinset and aria-setsize. VoiceOver says the row's name, "selected" and "(14 of 10,000)", also for the last row, which was not drawn before the jump.

## What this means for the panes and for later plans

- **Prevent only the keys a list knows** (30-01, 30-04, 30-06, 30-07). preventDefault on a key the menu owns, such as ⌘W or ⌘T, switches the menu item off while the list has the focus.
- **A list has to prevent Esc and Space** (30-01, 30-06). An Esc that isn't prevented takes the window out of full screen, also in the middle of a drag. A Space that isn't prevented scrolls the list by a page.
- **A drag has to prevent `selectstart` on the window while it runs** (30-06). `user-select: none` on the list alone isn't enough: once the pointer is over other text, that text gets selected.
- **A Finder drop on a text field** writes the path into the field, today and with the option on. While the page listens, the field gets nothing and the page gets the paths. So the path field of an SFTP tab stops taking drops unless 30-06 handles them.
- **While the page listens, a drop anywhere in the window arrives**, also one over a terminal or the sidebar. 30-06 has to check the place itself and must stop listening when no SFTP tab is visible.

## The finished phase (30-08 and 30-09)

Portty on Developer ID signed builds (not notarized) in portty-test, macOS 27.3, SIP and Gatekeeper on. How it was set up: `evidence/vm-setup.log`. M-267 to M-272 belong to 30-08, M-273 to M-277 to 30-09.

- check=look-light item=M-267 result=PASS evidence=evidence/vm-look.log note=2.9.8 and 2.9.9; a scroll bar covered the end of the Size column, fixed in 6c9bf440 and seen again
- check=look-dark item=M-267 result=PASS evidence=evidence/vm-look.log note=same states, same sizes
- check=keys item=M-267 result=PASS evidence=evidence/vm-look.log note=Home, End and the Page keys by mapped keys; ctrl cmd F enters full screen but doesn't leave it, as before this phase
- check=voiceover item=M-267 result=PARTIAL evidence=evidence/vm-look.log note=rows, dialogs and buttons are read; missing: the place in the folder (n of N), because VoiceOver takes the list for a group; cause not found
- check=list-10000 item=M-268 result=PASS evidence=evidence/vm-look.log note=sorting, cmd A, type-ahead under 0.1 s; opening 34 to 270 ms, the very first on the server 667 ms
- check=list-12000 item=M-268 result=PASS evidence=evidence/vm-look.log note=message and status on both sides
- check=privacy-question item=M-268 result=PARTIAL evidence=evidence/vm-look.log note=unanswered, refused and allowed in the question work; missing: allowing in System Settings, which asks for the user's password
- check=signin-password item=M-269 result=PASS evidence=evidence/vm-signin.log note=wrong password asked again, one ssh per tab, none after closing
- check=signin-passphrase item=M-269 result=PASS evidence=evidence/vm-signin.log note=wrong passphrase asked again
- check=signin-code item=M-269 result=PASS evidence=evidence/vm-signin.log note=the server's question word for word; key and agent sign in with nothing typed
- check=signin-jump item=M-269 result=PASS evidence=evidence/vm-signin.log note=the hop's question says where it can come from; the saved password went only to the server behind
- check=first-connect item=M-269 result=PASS evidence=evidence/vm-signin.log note=Return cancels, Trust and Connect adds the key; fingerprint equals the server's
- check=changed-key item=M-269 result=PASS evidence=evidence/vm-signin.log note=with StrictHostKeyChecking no; the server saw no sign-in
- check=changed-key-jump item=M-269 result=PASS evidence=evidence/vm-signin.log note=the same on the hop; Portty's sentence names the server behind, ssh's text the host itself
- check=no-sftp item=M-269 result=PASS evidence=evidence/vm-signin.log note=port 2224
- check=cancel-dialogs item=M-269 result=PASS evidence=evidence/vm-signin.log note=five dialogs, Cancel or No, and Esc; no process left
- check=saved-use item=M-270 result=PASS evidence=evidence/vm-signin.log note=password, passphrase and private key saved in SSH tabs, used in SFTP tabs
- check=saved-update item=M-270 result=PASS evidence=evidence/vm-signin.log note=2.9.7 to 2.9.8 through the app; the rig answered the notarization check
- check=save-from-sftp item=M-270 result=PASS evidence=evidence/vm-signin.log note=a password; the banner's code is the same for a passphrase and a key
- check=cut-reconnect item=M-270 result=PASS evidence=evidence/vm-signin.log note=drop: banner after 25 s; reset: after 20 and 24 s; folder and selection back after one press
- check=edited-deleted item=M-270 result=PASS evidence=evidence/vm-signin.log note=edited to another port: signs in there, an old row's Retry is refused; deleted: can't reconnect
- check=big-up item=M-271 result=PASS evidence=evidence/vm-transfers.log note=5.7 GB with 4 GB of memory: checksum equal, the app 37 to 40 MB
- check=big-down item=M-271 result=PASS evidence=evidence/vm-transfers.log note=checksum equal, the app 40 to 45 MB
- check=big-cancel item=M-271 result=PASS evidence=evidence/vm-transfers.log note=both ways, no copy left, the next transfer goes on
- check=big-cut item=M-271 result=PASS evidence=evidence/vm-transfers.log note=both ways, old file whole; Reconnect removes the copy on the server; Retry Failed finishes
- check=quarantine item=M-271 result=PASS evidence=evidence/vm-transfers.log note=script, zipped app and app folder: macOS refuses each at its first start; 0444 kept
- check=conflicts item=M-272 result=PASS evidence=evidence/vm-transfers.log note=every case of UI-SPEC section 6, up and down
- check=other-owner item=M-272 result=PASS evidence=evidence/vm-transfers.log note=also in fresh sign-ins that had made no file; ls -l after Replace
- check=no-swap item=M-272 result=PASS evidence=evidence/vm-transfers.log note=cut right after the remove, twice; the kept file is whole after Reconnect, Cancel All, Retry and closing the tab
- check=exfat item=M-272 result=PASS evidence=evidence/vm-rechecks.log note=2.9.13, after FAIL on 2.9.9; up onto the server's disk: new, folder, Keep Both, rename, move, two cuts; down as in vm-transfers.log
- check=disk-full item=M-272 result=PASS evidence=evidence/vm-transfers.log note=both ways, old file whole, no copy left
- check=changing-source item=M-272 result=PASS evidence=evidence/vm-transfers.log note=both ways; Retry works once the file is quiet
- check=folder-up item=M-273 result=PASS evidence=evidence/vm-folders.log note=3,001 files in 8 s, names and sha256 equal, 60 links named as skipped
- check=folder-down item=M-273 result=PASS evidence=evidence/vm-folders.log note=the same, an unreadable folder named as failed
- check=folder-retry item=M-273 result=PASS evidence=evidence/vm-folders.log note=676 and 671 files done before the cut, not opened again and unchanged; the rest finished; sha256 equal
- check=close-tab item=M-273 result=PASS evidence=evidence/vm-folders.log note=button and cmd W, both answers
- check=quit item=M-273 result=PASS evidence=evidence/vm-folders.log note=all three answers; Quit GUI Only goes on and the row is there again
- check=update-ask item=M-273 result=PASS evidence=evidence/vm-folders.log note=from the menu bar icon with the window hidden and from the banner; the question had no keyboard on 2.9.13, fixed and seen on 2.9.15; Esc does nothing in it, see deferred-items.md
- check=logout item=M-273 result=PASS evidence=evidence/vm-folders.log note=no half file and no part after logging out, nor after the next login
- check=drag item=M-274 result=PASS evidence=evidence/vm-manage.log note=every row in light and dark; the edges of a folder of 10,000, also with cmd R; Esc, cmd Tab and a cut link
- check=drag-fullscreen item=M-274 result=PASS evidence=evidence/vm-manage.log note=every row in light and dark but the cut link, which was tried in a normal window; Esc doesn't leave full screen
- check=finder-drop item=M-274 result=PASS evidence=evidence/vm-manage.log note=files, folder, line break, accents equal byte for byte; items of a web page are taken nowhere
- check=terminal-drop item=M-274 result=PASS evidence=evidence/vm-manage.log note=nothing happens, on 2.9.15 and on 2.1.0 alike
- check=names-and-moves item=M-274 result=PASS evidence=evidence/vm-manage.log note=both sides, and both sides on exFAT; readme to README, a folder too
- check=trash item=M-275 result=PASS evidence=evidence/vm-manage.log note=eight items with two links, Put Back for all; before 83b56ed2 only the first item of several could be put back
- check=trash-none item=M-275 result=PASS evidence=evidence/vm-manage.log note=a disk image on which no Trash can be made, and a network disk
- check=delete item=M-275 result=PASS evidence=evidence/vm-manage.log note=counts equal to find; Cancel after 348 of 3,214 and a cut after 312; nothing outside touched
- check=delete-refused item=M-275 result=PASS evidence=evidence/vm-manage.log note=home folder in other capitals, through a link and the data volume, and its parents
- check=permissions item=M-275 result=PASS evidence=evidence/vm-manage.log note=only the touched bits; setuid, setgid and sticky stay; another user's file refused
- check=no-way-in item=M-276 result=PASS evidence=evidence/vm-no-way-in.log note=every address refused or without a word of it; the page shows the shared terminal alone at 1100 and 390 points; the other Mac is a stand-in
- check=no-secret item=M-276 result=PASS evidence=evidence/vm-no-way-in.log note=typed and saved secrets; a planted copy is found; the running app's memory not searched
- check=hostile-server item=M-276 result=PASS evidence=evidence/vm-no-way-in.log note=nothing outside the chosen folder, names as plain text, the app runs on
- check=owner-server item=M-277 result=PENDING evidence=- note=waits for the owner; run in the guest 2026-12-30 through a jump host: works as written
- check=owner-iphone item=M-277 result=PENDING evidence=- note=waits for the owner; run in the guest 2026-12-30 with Safari at 390 points: works as written
- check=owner-finder item=M-277 result=PENDING evidence=- note=waits for the owner; run in the guest 2026-12-30: works as written, step 3 says now how to reach a full-screen window

### Again on 2.9.13, after the fixes that followed 30-08

- check=again-smoke item=M-269,M-270,M-271 result=PASS evidence=evidence/vm-rechecks.log note=password, a cut with Reconnect, 1 GB both ways
- check=again-small-files item=M-271 result=PASS evidence=evidence/vm-rechecks.log note=1,000 files at 50 ms: 119 s up, 92 s down, scp -r 207 and 208 s; before 493 and 547 s; checksums equal
- check=again-exfat-server item=M-272 result=PASS evidence=evidence/vm-rechecks.log note=new files, modes on another disk, cut during the upload and right after the empty file
- check=again-merge item=M-272 result=PASS evidence=evidence/vm-rechecks.log note=eight rounds, each file as answered, no part copy
- check=share-other-server item=M-259 result=PASS evidence=evidence/vm-rechecks.log note=port and user edited: the viewer loses the tab, the tab goes on; unchanged: the share stays, also after an update (vm-folders.log)
- check=reload-with-transfer item=M-273 result=PASS evidence=evidence/vm-rechecks.log note=by WebKit's own reload after its page process ended; the error screen's button itself not seen
- check=service-notice item=M-273 result=PASS evidence=evidence/vm-rechecks.log note=service stopped and continued

## Resume

Nothing to go on with but the owner's three lines. Every other check ran on 2026-12-30. Versions 2.9.7 to 2.9.18 are used up; 2.9.18 (83b56ed2) is the build of the last code. The builds are on the drive's image under `p30/a`.

## Unproven

- **owner-server, owner-iphone, owner-finder** (M-277): the owner's servers over the internet, a real iPhone and a trackpad. Each step works in the guest with stand-ins. They wait for the first official v3.0 test build.
- Another real Mac asking for SFTP: a program sent what its Portty sends.
- The error screen's own **Reload** button with a transfer running: a signed build shows no error screen on demand. The reload itself was checked.
- The running app's memory was not searched for secrets.
- Allowing a folder in System Settings after it was refused: macOS asks for the user's password there. Allowing in the question itself works.
- Why VoiceOver takes the list for a group and leaves out "n of N".
- M-252 step after **Don't Allow** (macOS's Local Network question): it needs a fresh copy of the guest and a server on another machine.
- Speed on the real MacBook Airs and over a real tailnet; the guest is slower to start but runs on the same kind of chip, and its links are delayed ones on one machine.
- Other SFTP servers than macOS's own.

## Accepted limits, for the owner

From the plan:

- On a server that isn't OpenSSH, a file that appears in the very instant of the last step can be overwritten.
- A file you replace belongs to you afterwards. The dialog says so when it can tell that somebody else owned it; on some servers it can't.
- On a server that can't swap two files in one step, a cut can leave the new file under its temporary name. Portty names it and never deletes it.
- Copies get the time of the copy, not of the original. Cancelling on a dead link takes up to a minute. A tab closed on a dead link can leave an unfinished file on the server.
- A server that lies with a "/" in a name: you see the last part of it, and it isn't counted. On a server that tells capitals apart, a folder whose path differs from your home folder's only in capitals can't be deleted.

Seen in these checks, details in `deferred-items.md`:

- VoiceOver doesn't say the place of a row in a folder.
- Esc does nothing in the question about running transfers before an update. Return is **Not Now**.
- Several items for the Trash: the last one follows 2.5 seconds later, so that Finder can put all of them back. A single item goes at once; a second one within 2 seconds gets its **Put Back** only when something else goes to the Trash later.

## For later phases

- Phase 31 builds on the two halves of the write routine, on `Row`, and on the free place in the menu after **Open**.
- Phase 32 has to look at `sftp-folders.json`, and at the licence notices of Portty's older dependencies: the notices file covers only this phase's two packages.
- A window that stays white or away for up to a minute when Portty is opened right after the Mac starts, while the disk is busy. Seen once in 30-08, where it took a new start (`evidence/vm-transfers.log`), and once in 30-09, where it came by itself. Its cause is not known.
