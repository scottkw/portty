# Phase 30: Deferred items

Found while working on this phase, not caused by it, not fixed here.

- `tests/check-share-removal.sh` failed on the Local Network help line of `b45d70dd` (found in 30-01). **Fixed** before the next push: the line now says "on the same local network"; the gate is unchanged.
- **Servers that refuse to set permissions** (found in 30-04, by design): every upload to one fails, with the server's own words, so that a private file is never readable without a word. Some SFTP gateways in front of cloud storage are said to refuse this; not checked. If the owner meets one, decide whether to ask and upload anyway.
- **Folders of many small files** (30-05, by design for now): the files of one folder go one after another, about six round trips each and one or two more for the look at the folders. By that count, not measured: at 50 ms per round trip about 0.35 s for each file, so 1,000 small files take about 6 minutes. Measure it in 30-08 with a delayed link and 1,000 files; if it is that slow, copy several files of a folder at once (`shortcut:` in folder.go) before the release.
- **Esc in the update's question about transfers** (30-05, read in the code, not tried): UI-SPEC section 10 wants **Not Now** for Return and for Esc. Wails gives a button of a native alert one key only, and Return wins, so Esc probably does nothing. Nothing can be installed by mistake. M-273 looks at it.
