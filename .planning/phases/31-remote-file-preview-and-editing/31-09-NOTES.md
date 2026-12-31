# 31-09: where it stands, for the next executor

All checks of the plan were made on 2026-12-30. The plan is NOT complete: four lines that must be PASS are PARTIAL, and the owner decides about them. No SUMMARY yet, STATE.md and ROADMAP.md untouched, FILE-01 to FILE-07 open.
`plan_head_before` is 553c29f9 (also in `.git/gsd-plan-head-before-31-09`).

| Part | State |
|---|---|
| Discard Edit keeps other files | done, 81b12238 |
| Task 1: builds, servers, M-278, walls-in-build | done, a0d57ca9 |
| Task 2, M-280 | undo-tabs, find, substitutions PASS; read-only and killed as specified (7716ce93); big-text PARTIAL |
| Task 2, M-285 | look-light, look-dark, voiceover PARTIAL (a6c3493f) |
| Task 3, M-279 and 31-SECURITY-REVIEW.md | seven PASS, hostile-in-app PARTIAL; review written |
| Defects fixed | a tab's state beside a long name (b17b8348, f3ba2cb2); the app chooser let nobody choose (f3ba2cb2) |

## For the owner to decide

1. **The Downloads folder in the test VM.** macOS refuses it to Portty there since an earlier check. Somebody has to allow it in the guest (System Settings, Privacy & Security, Files & Folders, Portty), or say that these parts stay unchecked. It holds up look-light, look-dark, hostile-in-app here, and save-changed in 31-10.
2. **Typing speed at the start of a large file:** about 52 ms a key where 50 was the bound. Accept it, or lower the limit of 500,000 bytes (a text of UI-SPEC).
3. **WebKit's "open in Preview" button** leaves the PDF among the temporary files (F-1). Accept, or a later fix.
4. **A folder without end** fills the memory (F-2, from phase 30). Accept, or a later fix.
5. **Copies for Mac apps have no mark of a download** (F-3), and **VoiceOver doesn't say read-only** (F-7). Accept, or a later fix.

## What is left after the answers

- With Downloads allowed: choose **Get Server's Version** for a changed text; look at the banner "Your version is in Downloads as ..." in light and dark, wide and in the smallest window; then the same with a `.command`, look at it with `ls -l@` (0600, marked), and double-click it in Finder. Set the three lines to PASS if it is so.
- Put the owner's answers, quoted, into the notes of the lines and into "Accepted limits" of 31-RESULTS.md.
- Then 31-09-SUMMARY.md, STATE.md and ROADMAP.md. Keep STATE.md's notes on the open owner checks.

## The guest

- **Always without sound.** `on.sh` has `--no-audio`, refuses to start without it, and looks at the running process.
- Off now, image detached. Start: attach PorttyVMs.sparsebundle, then `bash $S/p30/on.sh`; stop: `bash $S/p30/off.sh`, then detach. (`$S` is the session's scratchpad.)
- 2.9.23 is installed. 2.9.24 is on the image in `p31/2.9.24`; the feed in the guest still has the disk image of 2.9.20, so 31-10 makes a new one. Next free versions: 2.9.25 and 2.9.26.
- The app for server files is the Mac's default. VS Code asks about trust again, as it does for a user.
- Edits that wait in Portty there: crash.txt, one.txt, one-more.conf, into2.conf, gone.conf, nginx.conf, sites.conf, run2-me.command, and one without a record (left by a hard end of the guest). Unchanged copies from TextEdit and VS Code. Discard them before 31-10 counts anything.
- On the server big.txt has 1,039,068 bytes now, sites.conf some more lines, typed.conf 163 bytes; view/photo.jpg is turned by 180 degrees.
- The lying server of phase 30 is back on port 2226; the one with more lies is `~/p31/liar2` in the guest, its source `$S/p31/liar2/main.go`.
- `python3` isn't in the guest: calling it makes macOS offer developer tools.

## Helpers

All in `spike/icloud/build/vm/p31/helpers/` (ignored by git), run from `$S/p31` with `bash $S/p31/d.sh FILE.py`; `m.sh A.py B.py` runs several in the background and `w.sh` waits. Pictures go to `spike/icloud/build/vm/p31/`; `sheet.sh OUT COLUMNS WIDTH NAME...` puts several on one sheet.

- `h31.py`: `main(folder)`, `ed(name, folder)`, `op(name, how)`, `tab`, `tabs`, `bar`, `srv(path)`, `ty` (typing speed), `up`. `look31.py`: `look(name, what)` takes the four pictures, `cap()` reads VoiceOver's panel. `hz.py`: `proof`, `silence`, `alive` for hostile files. `n21h.py`: files in Mac apps. `buh.py`: big files.
- To end Portty use `rig quit-gui`. **Quit GUI Only** in the app only hides it.
- Bring Portty to the front (`mine()`) before each step after another app was opened. With more than six tabs the names can't be read any more.
- A banner above the tabs moves everything down by 40 points: dismiss it at (995, 102) first.
- After cmd+T, Return makes the session; click into the terminal before typing (deferred-items.md).
- The guest's clock is six hours ahead of this Mac's.
