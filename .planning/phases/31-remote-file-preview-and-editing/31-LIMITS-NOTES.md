# The three fixed limits: what to see in the VM

The owner's answer of 2026-12-31 to the 13 limits of 31-RESULTS.md was "Fix three, accept ten". The three are fixed on branch `gsd/v3.0-31-limits`: c80b3e99 (a renamed copy), 8c237f7e (steady typing), bd8b13c4 (the part file). Below is the run for all three.

**Outcome, 2026-12-31, signed 2.9.33 from db9cd6f7 (evidence/vm-limits.log):** renamed, renamed-open, renamed-discard, saves-not-missing, big-text-2s, crash-part-upload, crash-part-discard and crash-part-into PASS. crash-typing-2s was PARTIAL there: in 499,000 bytes keys piled up in front of the page on the busy Mac, and a crash took those too (up to 6.2 s in all, at most 2.1 s of what was in the window).

**The same day, signed 2.9.34 from 535bf30d:** crash-typing-2s PASS. Six runs at 100 ms lost at most 1.6 s of what was in the window and 2.5 s in all, two at 200 ms at most 1.9 s. The Mac was still on battery in Low Power Mode, so this isn't a measurement at full speed. renamed-unsaved (a copy renamed before its first save, b8fa9867) PASS, with an ordinary name and with one that begins with a dot. No key waits for a copy, so the 2 s stay. Two small findings are in deferred-items.md.

The guest, its helpers and its traps are in 31-10-NOTES.md: start and stop scripts, no sound, wait 90 seconds after a restart, click a window's edge and not its title, close all tabs before a new check. Everything below runs in portty-test, never on this Mac. Write results as `res.py` lines into 31-RESULTS.md under the names given here, and set the "Last run" lines of M-282 and M-283.

## 1. renamed (M-283 steps 8 to 10)

Leave TextEdit time to open its window before the first ⌘S, and don't use the one that macOS opens again at a login: it hung there twice.

Set-up: TextEdit is the app for server files, a tab of the guest's sshd is open at `~/p31/s10/apps`, notifications are allowed. Take a new file, `ren.conf`.

1. **Open in TextEdit**, type a line, save. The row: **Saved on the server at …**. This first save matters for step 7.
2. Click the title of TextEdit's window, type `other`, Return. Note the time.
3. Watch the row. Within about 12 seconds, and not before about 9: **Not uploaded: its copy was renamed, moved or deleted, so later saves stay on this Mac**, one button, **Stop Uploading**. The SFTP tab says **not uploaded**. The pointer over the text shows the same, and **. Open the file again to go on.**
4. With TextEdit in front, exactly one notification: **“ren.conf” isn't uploaded any more**, **Its copy was renamed, moved or deleted, so later saves stay on this Mac. Open the file in Portty again.**
5. Type and save in TextEdit. The checksum on the server stays, the row stays, no second notification.
6. Give the document its old name back (the same click on the title). Within three seconds the text of step 5 is on the server and the row says **Saved on the server at …**.
7. Rename again to `other`, save a new line, wait for the row, then **Open in TextEdit** on `ren.conf` in Portty's list. A second window with the server's text comes, the old row goes, the new row says **Open in TextEdit**. Save in the new window: it arrives. The renamed file has its own text still (`shasum` in `edits.noindex/<id>/copy/`).
8. Close the SFTP tab. Its question has one line, about files open in TextEdit, and none about edits that aren't on the server.
9. Settings, **Remove Copies…** when it is offered: the renamed file stays.
10. **Quit Everything**, start Portty. **Edits Not on the Server** lists `ren.conf` with **Portty can't read this copy**. **Discard…**: the renamed file is in Downloads, complete, and the dialog says so.
11. Once with a name that begins with a dot, given with `mv` in a shell to a copy that isn't open: Discard puts that one into Downloads too. Before the fix it was deleted.
12. Ten saves each in TextEdit, VS Code and vim: the row never says that the copy is missing. The longest save measured has no file for 182 ms, the row waits for ten looks, one a second.

13. **renamed-unsaved:** rename a copy before anything was saved in it, then save a line under the new name: once by TextEdit's title, once with `mv` to a name that begins with a dot. **Quit Everything**, start: both are in **Edits Not on the Server**, **Remove Copies…** leaves them, **Discard…** puts each into Downloads byte for byte and says so.

Lines: `renamed`, `renamed-open`, `renamed-discard`, `saves-not-missing`, `renamed-unsaved`, all item=M-283.

## 2. kept-steady (M-282 step 8)

1. A small file in Portty's editor. Type one character every 100 ms from outside for 20 seconds, all different or numbered. `kill -9` Portty at second 12. Start it, open the kept edit, compare with what was typed. Three times. Expected: at most about 2.5 seconds missing (2 s, the copy itself and the key in between). On 2.9.27 it was 4.5 s.
2. The same in the 500,000-byte file of big-text, three times.
3. In that file measure the time of each key for 30 seconds as in big-text (`evidence/vm-editor.log`). Expected: the same median as there, 62 to 63 ms from outside. Look at the keys that fall on a copy, one about every two seconds: more than 50 ms on top of the others is a finding. Then keep 5 s for large texts alone, by length, in `RemoteEditor.tsx` (`STEADY`).

What is known without a window (fact draft-cost): the page needs about 2 ms for one copy of 500,000 bytes; reading the message and writing take about 16 ms more, beside the page. **Not known:** what WebKit takes to hand 500,000 bytes over, on the page's thread. Step 3 is for that.

Lines: `crash-typing-2s`, `big-text-2s`, item=M-282.

## 3. kept-part (M-282 steps 9 and 10)

1. A file of about 400 KB, `part.conf`, that is swapped (your own, in your own folder, port 22). Change it in Portty's editor, drop the packets with pf, ⌘S, and `kill -9` Portty while it says **Uploading…** and `.part.conf.….portty-part` is there. crash-uploading in `evidence/vm-endings.log` did the same.
2. Before the next start look at `edits.noindex/<id>/edit.json`: `parts` has one entry, base64 of exactly that path.
3. Beside it make `.part.conf.0123456789abcdef.portty-part` with some text: somebody else's.
4. Take the pf rule away, start Portty, open a tab of the other server (port 2225 counts as another one). Both files are still there, and the log of 2225 has no remove.
5. **Upload** in **Edits Not on the Server**. The first part file is gone, the one of step 3 is there, `part.conf` has the new text, and `edit.json` is gone or has no `parts`.
6. Steps 1 and 3 again. With a tab of port 22 open: **Discard…**, **Discard Edit**. The part file is gone within seconds, step 3's file stays, `part.conf` is the old one.
7. Step 1 again. **Discard Edit** without any SFTP tab: no message, the edit is gone, the part file stays. That is the limit that is left.
8. Once with a file that Portty writes into (another user's file, or a folder without write permission), killed in the middle: no part file, `edit.json` has no `parts` or one that isn't on the server, **Upload** asks **Write into File** as before.

Lines: `crash-part-upload`, `crash-part-discard`, `crash-part-into`, item=M-282.

Part files that builds up to 2.9.29 left (`.swapkill.conf.….portty-part` in `~/p31/s10/apps`) aren't in any record. Portty leaves them there, and that is right.

## Tests

The main session ran the full ones on ffa34783 on 2026-12-31, all passed: Go with `-race -short`, 18 packages (internal/relay and internal/daemon each by itself; without internal/desktop, which nothing here touches), and all of vitest, 189 files with 3931 tests.

Before that, also passed: all of internal/sftptab without the race detector, and its new tests with it; `TestEditNotice` of the app; the page's tests of the editor, the editor tabs, the kept edits, the bottom list and opening; `go vet`, tsc, the page's build, the three gates.

## Afterwards (done on 2026-12-31)

When all lines are PASS: take "not yet seen on a signed build" out of 31-RESULTS.md (Accepted limits) and deferred-items.md, and change the "Last run" lines in TESTING.md.
