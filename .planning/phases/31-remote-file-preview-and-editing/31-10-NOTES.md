# 31-10: where it stands, for the next executor

**Finished on 2026-12-31: 31-10-SUMMARY.md.** Open are only the owner's three checks (M-287) and his answer to the accepted limits in 31-RESULTS.md. These notes stay for whoever uses the VM again.

## The two switches in the guest

The owner allowed both on 2026-12-31. Notifications went on without a password. For the Downloads folder macOS asked for the user's password, so the owner turned it on and typed it. Both are on. Desktop is off, Documents and Network Volumes are on, as before.

## The two findings are fixed

no-secret (a3b1b253, the folder is `edits.noindex`) and reopen-after-quit-gui (28862488, reopen_darwin.m) PASS on signed 2.9.29, built from 28862488. Two small new things are in deferred-items.md: the empty window while the page loads, and a second start from the disk image during **Replace**.

## The guest

- Off and the image detached, unless a check runs. Always without sound: `bash $S/p30/on.sh` refuses to start without `--no-audio`. (`$S` is the session's scratchpad.) Stop: `bash $S/p30/off.sh`, then `hdiutil detach /Volumes/PorttyVMs`.
- 2.9.34 is installed (from 535bf30d, 2026-12-31), also on the image in `p31/2.9.34`. Next free: 2.9.35. An old edit, `te3.txt` from 2.9.29, stands in **Edits Not on the Server** since then: its copy was renamed before a save. Its banner moves a tab's text down by 41 points; close it before a driver reads the window.
- `edits.noindex` has one unchanged copy that was renamed in TextEdit. The copies in Downloads are removed. The old folder `edits` still has nine edits of 2.9.28; 2.9.29 doesn't read it.
- For about 90 seconds after a restart Portty's page doesn't appear, in 2.9.28 too: wait before a check.
- A notification stays about five seconds: click it at once (`nt3.py`), a later click meets what is behind it.
- Never run `python3`, `git` or `strings` in the guest: macOS then offers to install the developer tools. It happened twice; nothing was installed.
- Files on the server: `~/p31/s10` and `~/p31/s10/apps`, made by `set10.sh`. Port 2225 logs each request to `/var/tmp/p28/sftp2225.log`.

## Helpers

`spike/icloud/build/vm/p31/helpers/` (ignored by git), run from `$S/p31`: `x.py` holds everything of 31-10; `g.sh A.py B.py` runs drivers one after another in the background and refuses while one is running, `gw.sh SECONDS A.out` waits. `res.py CHECK RESULT EVIDENCE NOTE` writes a result line, `san2.sh` takes names and addresses out of a log.

- `r1.py` holds the window checks (`guionly`, `finder`, `keys`, `after`, `cold`), `f16.py` to `f18.py` the check of no-secret. A Portty that takes over from the disk image puts the .dmg in the Trash: copy it first.
- `sf.py` after `x.py` opens an SFTP tab also when the menu's text is misread.
- Close all tabs before a new check: with more than six the names can't be read.
- After full screen macOS makes the window 1200 points wide: end Portty with `quitgui()` and start it again.

## Things that cost time on 2026-12-31

- `gv.py` has `gsv()` for **Get Server's Version**, `DL()` for the copies in Downloads and `theirs()`, which changes a file on the server and checks that it did: with `'...'` inside `srv10` a text that begins with # becomes a comment.
- **Keep for Later** is offered only after a refused or cancelled upload.
- A click on the title of TextEdit's front window renames the file. Click the window's edge.
- After a restart of the guest the listener on 7799 is off: `(nohup ~/p31/tool listen >> /tmp/listener.log 2>&1 &)`.

A new build: `cd $S/p31; B=../p31 bash ../p30/build9.sh 2.9.30`, then `bash deploy.sh /Volumes/PorttyVMs/p31/2.9.30 2.9.30`. The merged signing work of 32-02 is in HEAD, so a new build has the iCloud entitlements and the profile.
