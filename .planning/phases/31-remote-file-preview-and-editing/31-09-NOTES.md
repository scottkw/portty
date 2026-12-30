# 31-09: where it stands, for the next executor

Stopped on 2026-12-30 inside Task 2. The plan isn't complete: no SUMMARY, STATE.md and ROADMAP.md untouched, FILE-01 to FILE-07 open.
`plan_head_before` is 553c29f9 (also in `.git/gsd-plan-head-before-31-09`).

| Part | State |
|---|---|
| Discard Edit keeps other files | done, 81b12238 |
| Task 1: builds, servers, M-278, walls-in-build | done, a0d57ca9 |
| Task 2, M-280 | undo-tabs, find, substitutions PASS; read-only and killed as specified; **big-text open** |
| Task 2, M-285 | not begun |
| Task 3, M-279 and 31-SECURITY-REVIEW.md | not begun |

## First: big-text needs a calm Mac

- Typing at the start of 500,000 bytes took 143 ms of CPU a key and a median of 158 ms; a small file 10 and 58. In 31-01 it was 22 ms. This Mac was busy with other work (load 14 to 28), so nothing is decided. Near the end it was 52 ms of CPU and a median of 84.
- Before measuring: `uptime` on this Mac under about 5, and `calib()` of h31.py near 584 ms in the guest. Every line of `ty()` prints both, before and after.
- The screen connection adds about 50 ms to each key. What counts is the difference to the small file, and the CPU a key.
- `b8.py` does it: it goes to each place through Find. One thing to mend: the text recognition splits the lines of big.txt into words, so give `at()` the pattern `^line` and take the row by its place, or wait a second longer.
- If it is still over the bound (median 50 ms, no key over 200) on a calm Mac: that is a finding, and the limit of 500,000 bytes is the owner's decision. Nearly all of the time is WebKit's own layout.
- Still to do in step 1: the line of 99,000 characters, Find open, select all and delete, 1,000 pasted lines, over 1 MB. `pbcopy` works over ssh in the guest.

## The guest

- **Always without sound.** `on.sh` has `--no-audio`, refuses to start without it, and looks at the running process. Until 14:13 the guest beeped through this Mac's speakers.
- Off now, image detached. Start: attach PorttyVMs.sparsebundle, then `bash $S/p30/on.sh`; stop: `bash $S/p30/off.sh`, then detach. (`$S` is the session's scratchpad.)
- 2.9.19 is installed, 2.9.20 is a disk image in `~/p18` for the feed (31-10). Next free versions: 2.9.21 and 2.9.22.
- Kept there on purpose: edits of crash.txt and one.txt that aren't on the server, so the start banner, the rows and the dialog can be looked at for M-285.
- On the server typed.conf has 163 bytes now, view/photo.jpg is turned by 180 degrees. ro.conf and find.txt are as before.
- Typing substitutions, scroll bars and input methods are back as they were.

## Helpers

All in `spike/icloud/build/vm/p31/helpers/` (ignored by git), run from `$S/p31` with `bash $S/p31/d.sh FILE.py`. Pictures go to `spike/icloud/build/vm/p31/`; `sheet.sh OUT COLUMNS WIDTH NAME...` puts several on one sheet.

- `h31.py`: `main(folder)`, `ed(name, folder)`, `op(name, how)`, `tab`, `tabs`, `bar`, `es(name)` (copy's size and checksum), `srv(path)`, `region` and `diff`, `ty` (typing speed), `up`, `quitgui`.
- To end Portty use `rig quit-gui`. **Quit GUI Only** in the app only hides it.
- After each start the window is 1024 x 682 with its corner at (1024, 712). Drag from there; hide the other apps first (`opt+cmd+h`), or a missed corner clicks into them.
- A banner above the tabs moves everything down by 40 points: dismiss it at (995, 102) first.
- The guest counts clicks at one place on and on. `op` moves the pointer in between; for a drag start some points away from the double click.
- After cmd+T click into the terminal before typing (deferred-items.md).
- `ime/ime on|off ID` switches an input method. Japanese works (`com.apple.inputmethod.Kotoeri.RomajiTyping.Japanese`), change the tab once afterwards; Pinyin didn't compose.
- Portty prints `navigation: guard installed` only with `open --stderr`.

## For Task 3

- The listener is `~/p31/tool listen >> /tmp/listener.log` on port 7799, not started yet. Prove it with one `curl` before each check that expects silence.
- The hostile files are on the server in `~/p31/hostile` and `~/p31/h-app`; each of the latter would make `/tmp/p31-ran-*`.
- The lying server's source is `$S/p30/liar/main.go`; for lying-server it still needs: no permissions in the answer, a file without an end, a wrong size, no answer, odd names.
- 31-08 asked for step 4 with VS Code as the chosen app too, for a `.command` and a `.sh`.
