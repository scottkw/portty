# 31-10: where it stands, for the next executor

`plan_head_before` is 608c159c (also in `.git/gsd-plan-head-before-31-10`). All checks have a result but the owner's three. Five that must be PASS are PARTIAL, all because of the Downloads folder in the test VM. So neither this plan nor 31-09 is complete, and neither has a summary: one would count the plan as done. FILE-01 to FILE-04 are closed.

The full run at the end (code as in 0fbf1e81): the Go race run without internal/desktop, all frontend tests (3926 passed (3926)), the frontend build and the three gates: green.

## Waiting for the owner

The owner was asked: "May I turn on Downloads folder access and notifications for Portty in the test VM's System Settings?" and answered on 2026-12-31: "Yes, turn them on".

- **Notifications: on.** No password was asked. notify is PASS.
- **Downloads: off.** After the click and **Allow**, macOS asks: "Privacy & Security is trying to change Files & Folders settings. Enter the password for the user ... to continue with Privacy & Security." Nothing was typed; Cancel, and the switch is off again. No executor types a password there, uses another way in or resets the privacy database. Either the owner types it in the guest's window, or he says what happens instead.

Until then save-changed, kept-actions, look-light, look-dark, hostile-in-app and M-283 step 6 stay open.

## The two findings are fixed

no-secret (a3b1b253, the folder is `edits.noindex`) and reopen-after-quit-gui (28862488, reopen_darwin.m) PASS on signed 2.9.29, built from 28862488. Two small new things are in deferred-items.md: the empty window while the page loads, and a second start from the disk image during **Replace**.

## The guest

- Off and the image detached, unless a check runs. Always without sound: `bash $S/p30/on.sh` refuses to start without `--no-audio`. (`$S` is the session's scratchpad.) Stop: `bash $S/p30/off.sh`, then `hdiutil detach /Volumes/PorttyVMs`.
- 2.9.29 is installed (from 28862488), also on the image in `p31/2.9.29`; 2.9.27 and 2.9.28 there are from 0fbf1e81. Next free: 2.9.30.
- `edits.noindex` is empty. The old folder `edits` still has nine edits of 2.9.28; 2.9.29 doesn't read it.
- For about 90 seconds after a restart Portty's page doesn't appear, in 2.9.28 too: wait before a check.
- Portty's notifications are on since 2026-12-31. A notification stays about five seconds: click it at once (`nt3.py`), a later click meets what is behind it.
- Never run `python3`, `git` or `strings` in the guest: macOS then offers to install the developer tools. It happened twice; nothing was installed.
- Files on the server: `~/p31/s10` and `~/p31/s10/apps`, made by `set10.sh`. Port 2225 logs each request to `/var/tmp/p28/sftp2225.log`.

## Helpers

`spike/icloud/build/vm/p31/helpers/` (ignored by git), run from `$S/p31`: `x.py` holds everything of 31-10; `g.sh A.py B.py` runs drivers one after another in the background and refuses while one is running, `gw.sh SECONDS A.out` waits. `res.py CHECK RESULT EVIDENCE NOTE` writes a result line, `san2.sh` takes names and addresses out of a log.

- `r1.py` holds the window checks (`guionly`, `finder`, `keys`, `after`, `cold`), `f16.py` to `f18.py` the check of no-secret. A Portty that takes over from the disk image puts the .dmg in the Trash: copy it first.
- `sf.py` after `x.py` opens an SFTP tab also when the menu's text is misread.
- Close all tabs before a new check: with more than six the names can't be read.
- After full screen macOS makes the window 1200 points wide: end Portty with `quitgui()` and start it again.

## Steps left once Downloads is allowed

1. Change `~/p31/s10/changed.conf` in Portty and on the server, press ⌘S, choose **Get Server's Version**. The user's text is in Downloads as `changed (your version).conf`, 0600, marked as downloaded (`ls -l@`), without execute permission; the tab shows the server's text and the banner "Your version is in Downloads as ...". Do it once more: the name gets a number. Then save-changed is PASS. The same from **Edits Not on the Server** with **Upload**: an editor tab with the server's text opens. Then kept-actions is PASS.
2. Look at that banner in light and dark, wide and in the smallest window: look-light and look-dark are PASS.
3. The same with `~/p31/h-app/run-me.command`, then a double-click on the copy in Finder: macOS says "Not Opened", nothing runs. hostile-in-app is PASS.
4. The same from a file that is open in TextEdit: a second window has the server's text, and a save in the older one doesn't reach the server (M-283 step 6).

Then both summaries, STATE.md and ROADMAP.md.

A new build: `cd $S/p31; B=../p31 bash ../p30/build9.sh 2.9.30`, then `bash deploy.sh /Volumes/PorttyVMs/p31/2.9.30 2.9.30`. The merged signing work of 32-02 is in HEAD, so a new build has the iCloud entitlements and the profile.
