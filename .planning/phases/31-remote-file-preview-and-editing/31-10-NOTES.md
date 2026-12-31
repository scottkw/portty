# 31-10: where it stands, for the next executor

`plan_head_before` is 608c159c (also in `.git/gsd-plan-head-before-31-10`). The result lines of 31-RESULTS.md say what is done: go on at the first PENDING one.

## Waiting for the owner

macOS refuses Portty the Downloads folder in the test VM. The owner was asked whether the switch may be turned on and hasn't answered. Nobody turns it on, resets it or works around it. Until then look-light, look-dark, hostile-in-app and a part of save-changed stay PARTIAL; the exact steps are at the end of this file.

## The guest

- Off and the image detached, unless a check runs. Always without sound: `bash $S/p30/on.sh` refuses to start without `--no-audio`. (`$S` is the session's scratchpad.) Stop: `bash $S/p30/off.sh`, then `hdiutil detach /Volumes/PorttyVMs`.
- 2.9.25 is installed, 2.9.26 is on the image in `p31/2.9.26`; both from 608c159c. Next free: 2.9.27 to 2.9.30.
- Files on the server: `~/p31/s10` and `~/p31/s10/apps`, made by `set10.sh`. Port 2225 logs each request to `/var/tmp/p28/sftp2225.log`.

## Helpers

`spike/icloud/build/vm/p31/helpers/` (ignored by git), run from `$S/p31`: `x.py` holds everything of 31-10; `g.sh A.py B.py` runs drivers one after another in the background and refuses while one is running, `gw.sh SECONDS A.out` waits. `res.py CHECK RESULT EVIDENCE NOTE` writes a result line, `san2.sh` takes names and addresses out of a log.

- Close all tabs before a new check: with more than six the names can't be read.
- After full screen macOS makes the window 1200 points wide: end Portty with `quitgui()` and start it again.

## Steps left once Downloads is allowed

1. Change `~/p31/s10/changed.conf` in Portty and on the server, press ⌘S, choose **Get Server's Version**. The user's text is in Downloads as `changed (your version).conf`, 0600, marked as downloaded (`ls -l@`), without execute permission; the tab shows the server's text and the banner "Your version is in Downloads as ...". Do it once more: the name gets a number. Then save-changed is PASS.
2. Look at that banner in light and dark, wide and in the smallest window: look-light and look-dark are PASS.
3. The same with `~/p31/h-app/run-me.command`, then a double-click on the copy in Finder: macOS says "Not Opened", nothing runs. hostile-in-app is PASS.
4. The same from a file that is open in TextEdit: a second window has the server's text, and a save in the older one doesn't reach the server (M-283 step 6).
