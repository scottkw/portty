# Deferred items, phase 31

- [31-05] `TestHandoff_HappyPath` (internal/daemon/handoff_test.go) fails about once in 1024 runs with "a wrong token got 302". It writes `xx` over the last two characters of the token, and the last base64 character has two bits that the decoder ignores: a signature that ends in `xw` stays the same one. Seen once on 2026-12-30. Fix: change a character in the middle of the signature. **Fixed on 2026-12-30.**

- **31-07:** App.editor.test.tsx, `typed()` in "App: closing an editor with changes", clears the list of calls after typing. On a slow Mac the editor's safety copy (0.8 s after the last key) has come before that, and the test then waits for a second one. Wait for that copy there, or give the test a clock of its own. **Fixed on 2026-12-30 (31-08):** in that block time stands still, so no safety copy comes by itself.

- **31-08:** MarkdownPreview.test.tsx, "autoFocus focuses the article once rendered", failed once in a full run beside the Go tests. Its `render` waits until the article is there, but the focus comes in an effect after that. Fix: wait for the focus in the test.

- **31-09:** after ⌘T, or **Create Session**, the new terminal has no keyboard until it is clicked: what is typed goes nowhere. Seen in portty-test in 2.9.19, 2.9.18 and the released 2.1.0, with keys sent over the guest's screen connection. Not from this phase; whether a real keyboard shows it too is not known.

- **31-09:** after **Quit GUI Only** Portty's window is hidden, and `open -a Portty` didn't bring it back in portty-test (waited two minutes, twice); after a SIGTERM and a new start it was there. Not checked in an older version, and not with a click in Finder or in the menu bar. **31-10:** the same with a double-click in Finder, 3 of 3; the menu bar icon works. Cause: no `applicationShouldHandleReopen` in Portty or Wails 2. A fix would add it to the app's delegate, as navigation_darwin.m adds its method, and show the window as `onTrayShow` does. **Fixed on 2026-12-30** (reopen_darwin.m); PASS on signed 2.9.29.
- **31-09:** between **Uploading…** and **Saved on the server at …** the bar can say **Edited** for a moment (once in five saves).

- **31-09:** a server that sends a folder's names without end: `remote.list` (internal/sftptab) waits for pkg/sftp's `ReadDir`, which collects them all first. The limit `maxItems` counts only afterwards, and opening another folder doesn't stop it. A limit needs its own loop over the answers, or a context that ends with the folder. (F-2 of 31-SECURITY-REVIEW.md.) **Fixed on 2026-12-30 (7f3d1130):** the filter on the server's answers counts what one folder brings and ends it with an error over 512 MB.

- **31-09:** the lying-server list says "This folder is empty." beside "Loading..." while a folder is being read.

- **31-10:** Spotlight finds the text of kept edits (F-9 of 31-SECURITY-REVIEW.md; check no-secret). Fix: name the folder `edits.noindex` (`editsDir()` in the app; the text of UI-SPEC and the security review name it too). Before v3.0.0 nothing has to be moved; later it has. A file `.metadata_never_index` doesn't help on macOS 27.3. **Fixed on 2026-12-30;** PASS on signed 2.9.29.

- **31-10:** opening Portty again while its page is still loading shows the window without its page until the page is there: 0.2 s as a rule, 40 s right after a restart of the guest. The page itself isn't later. The menu bar icon does the same. Waiting for the page (`domReady`) before showing would avoid it.

- **31-10:** a second start from the mounted disk image in the seconds between **Replace** and the end of the first copy asks its question again; it then answered neither the buttons nor SIGTERM, used 2.6 processors and had to be ended by force. Seen once, with `open` six times in a row on 2.9.29; probably because the image was ejected under it. Not from the two fixes: it is a new process.

- **31-10:** a kill of Portty in the middle of a save can leave `.name.….portty-part` beside the file on the server. Portty doesn't look for it at the next start. **Fixed on 2026-12-31 (bd8b13c4):** its path is in the edit's record, and the next upload or a discard with a connection removes it. PASS on signed 2.9.33 (crash-part-upload, crash-part-discard, crash-part-into).

- **31-10:** TextEdit hung once in its own save, after macOS had opened it again at a login (evidence/vm-no-way-in.log). Seen twice more on 2026-12-31: again with a TextEdit that macOS had opened at the login, where a sample shows a thread of its save that macOS had stopped after an exception, and once when ⌘S came while its first window was still opening. TextEdit's or macOS's own; the row goes on saying **Open in TextEdit**, and nothing is lost on the server (evidence/vm-limits.log).

- **31-10:** a working copy that is renamed in its app (a click on TextEdit's window title is enough) is missing for Portty, and its row goes on saying **Open in TextEdit** while saves reach nobody. Known since 31-07 (31-07-SUMMARY.md, "a copy that is moved or renamed"), seen on 2.9.29. A line in the row for a copy that stays missing would tell the user; the text would be new in UI-SPEC. **Fixed on 2026-12-31 (c80b3e99),** with that line. PASS on signed 2.9.33 (renamed, renamed-open, renamed-discard).

- **Limits in the VM, 2026-12-31:** a copy that is renamed before anything was ever saved in it is known to Portty as unchanged. Its row and the notification say that it is missing, but after a new start it isn't in **Edits Not on the Server**, and **Remove Copies…** doesn't count it. What was saved under the new name stays in `edits.noindex/<id>/copy/`, and nothing in Portty leads there. Seen on signed 2.9.33 with a rename in a shell. **Fixed on 2026-12-31:** such an edit is listed after a start, and Discard puts the file into Downloads (`TestDiscard_KeepsRenamedCopy`, "never saved, after a new start"). PASS on signed 2.9.34 (renamed-unsaved).

- **Limits in the VM, 2026-12-31:** at a window of 1024 points the row cuts **Not uploaded: its copy was renamed, moved or deleted, so later saves stay on this Mac** after "stay on"; the pointer over it shows the whole sentence.
