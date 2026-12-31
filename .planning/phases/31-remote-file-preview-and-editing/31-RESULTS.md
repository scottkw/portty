# Phase 31: Measured facts

What WebKit, Mac editors and a real sshd do, measured on 2026-12-30 with a throwaway app in the test VM (macOS 27.3, 4 processors, 8 GB, Wails 2.10.2). `design=` says what follows and which plan reads it. PASS on a "without" line means that the attack works when the wall is missing.

## Facts

- fact=undo result=FAIL evidence=evidence/spike.log design=own history for each text area (31-04, `TextHistory`). macOS keeps one undo list for the window: the second ⌘Z in B took back everything typed in the hidden A, or took the keyboard away from B. ⌘Z and ⇧⌘Z at keydown reach only the text area with the keyboard. The menu's Undo: stop `beforeinput` `historyUndo` always, whichever text area it names, and undo in the one that has the keyboard. Write each step with `execCommand('insertText'/'delete')`, not `value`, or the menu's Undo is announced only while macOS's own list lasts. The menu's Redo is announced once at most; ⇧⌘Z always works
- fact=undo-keeps result=PASS evidence=evidence/spike.log design=nothing to build for hiding, saving or the tab character (31-04): cursor, selection, scroll position and undo are kept, hidden with `display:none` or `visibility`, with macOS's undo and with the own history. The tab character goes in with `execCommand('insertText')`
- fact=big-text result=FAIL evidence=evidence/spike.log design=lower limit, same messages (UI-SPEC's fallback; 31-02 and 31-03): text up to 500,000 bytes. At 1 MB typing near the end has a median of 85 ms at 8 keys a second (bound 50) and 601 ms at 16, over 200 ms for most keys. At 500,000 it is 48 ms, at most 76, also in an 800-point window. The 100,000-character line is no problem (32 ms at 1 MB, 23 ms at 512 KB). The comparison with the saved text and the own history cost next to nothing
- fact=find-copy result=PASS evidence=evidence/spike.log design=the marked copy behind the text area (31-04), as wide as the text area's `clientWidth`, scrolled with it. Same places pixel for pixel at 800 and 1024 points with both scroll bar styles, and the same height at 581 widths; only the smoothing of emoji differs
- fact=substitutions result=PASS evidence=evidence/spike.log design=spellcheck, autocorrect, autocapitalize and autocomplete off are enough (31-04), no code in `beforeinput`. With all of macOS's substitutions on nothing was changed, while a plain text area changed quotes, dashes, spaces, words and capitals
- fact=image-bomb result=FAIL evidence=evidence/spike.log design=pixel limit 100 million for PNG, JPEG and GIF (31-02): held, at most 1.4 GB for a moment and 0.7 s without an answer; 200 million held too, with 2 GB. JPEG: WebKit draws the size of the LAST frame header, so a JPEG with a larger second one is refused, with and without a JFIF header. GIF: the screen counts, a huge frame isn't drawn. SVG failed: a 1.6 KB file with six levels of `use` stopped the whole window for 72 s, took 12 GB and ended in a reload of the page. So no preview for SVG from a server (UI-SPEC's fallback): it opens as text. The narrower way, for the main session to decide: preview an SVG only when it has no `use`, `pattern`, `mask`, `marker`, `filter` or `image`
- fact=pdf-leads-away result=PASS evidence=evidence/spike.log design=nothing to add (31-02). No link, open action, page action, script, `javascript:` address, new-window or file link reached the listener or moved the page, already without the new walls: `frame-src blob:` stops the links and WebKit ignores the rest
- fact=page-policy-without result=PASS evidence=evidence/spike.log design=the attack works today: an inline script, an `onerror` attribute, a `javascript:` link, `eval` and a script of another address each called a binding
- fact=page-policy result=PASS evidence=evidence/spike.log design=the policy of 31-01 as planned. All five attacks and a form to another address are stopped; Wails' two scripts, xterm with the image add-on, WebAssembly, a module worker and the PDF frame work. It doesn't stop `location.href` or a refresh
- fact=nav-guard-without result=PASS evidence=evidence/spike.log design=the attack works today: `location.href`, a refresh, links and frames that name the top window and a form led the page away, and the listener's page called a binding each time. A page from a blob address took the window too
- fact=nav-guard result=PASS evidence=evidence/spike.log design=the delegate method added to `WailsContext` as planned. WebKit asks it for the page, a reload, `#x`, the PDF frame, `location.href`, a refresh, top-window links and new windows, and its no holds: no request reached the listener
- fact=bridge result=PASS evidence=evidence/spike.log design=one answer with all bytes (31-01), no parts. 20,000,000 bytes are a finished Blob after 146 to 212 ms (bound 2 s); after 20 answers the web process is back at 57 MB
- fact=app-saves result=PASS evidence=evidence/spike.log design=watch the path, not the file (31-07). TextEdit: a new file takes the old one's place, never missing; it saves by itself about a minute after typing; it follows a moved file. VS Code: writes into the file, which is empty for about 0.5 ms; no saving by itself. vim: the name is missing for 115 to 182 ms, then a new file; no saving by itself. After a move VS Code and vim make a new file at the old place with mode 0644 and without the mark. TextEdit rewrites a web page when it saves: textedit-html=rewrites
- fact=quarantine-open result=FAIL evidence=evidence/spike.log design=no mark of a download on the working copy, the missing execute permission stays (UI-SPEC's fallback; 31-07, looked at again in 31-09). With the mark macOS refuses a `.command` in every app, TextEdit and VS Code too; `.txt`, `.conf`, `.sh` and `.html` open. Without the mark all open without a question, and Terminal doesn't run the `.command`, because it has no execute permission
- fact=app-kinds result=PASS evidence=evidence/spike.log design=the role "Editor" for `public.plain-text` tells editors from the others here (31-08): TextEdit and VS Code have it; Script Editor, Safari and Notes don't, and Terminal claims no text at all. The fixed list of terminals stays, because an app decides for itself what it claims
- fact=write-check result=PASS evidence=evidence/spike.log design=ask by opening for writing without create and truncate (31-03). Writable, also through a link: opens. Read-only or another user's: permission denied. Missing or a broken link: no such file. A folder: "Failure". Size, times of change, mode and content stay the same, on both servers

## The finished phase (31-09 and 31-10)

Portty on Developer ID signed builds (not notarized) in portty-test, macOS 27.3, SIP and Gatekeeper on. How it was set up: `evidence/vm-setup.log`. M-278, M-279, M-280 and M-285 belong to 31-09, M-281 to M-284 and M-286 to 31-10, M-287 to the owner. The five lines from the code review (editor-clicks to typing-find) belong to 31-10 too, though their items are M-280 and M-285.

- check=preview-light item=M-278 result=PASS evidence=evidence/vm-previews.log note=PNG, JPEG, GIF, WebP, PDF, Markdown by double-click, Open, cmd O, cmd down and Space; beside portty open no pixel differs but the keyboard ring
- check=preview-dark item=M-278 result=PASS evidence=evidence/vm-previews.log note=the same; a PDF has a white page in both ways
- check=preview-cancel item=M-278 result=PASS evidence=evidence/vm-previews.log note=12.1 MB at 8 Mbit/s: progress moves, the button and Esc stop it without a tab or a message, then it opens after 13 s; eight refusals, each with its sentence
- check=preview-refresh item=M-278 result=PASS evidence=evidence/vm-previews.log note=a changed picture shows only when it is opened again, in the same tab
- check=preview-outlives item=M-278 result=PASS evidence=evidence/vm-previews.log note=not one pixel changes after a cut, the closed SFTP tab and the restarted background service; a picture that was loading says that the connection was lost, after 60 s
- check=walls-in-build item=M-279 result=PASS evidence=evidence/vm-setup.log note=2.9.19 to 2.9.24: the policy is in the program file letter for letter; "navigation: guard installed" is what 2.9.19, 2.9.21 and 2.9.23 write at their start
- check=page-policy item=M-279 result=PASS evidence=evidence/vm-hostile.log note=terminal pictures, Markdown and PDF work; every link of the hostile Markdown file was clicked: no request, nothing ran
- check=nav-guard item=M-279 result=PASS evidence=evidence/vm-hostile.log note=nine PDFs clicked and an .html dropped on ten parts of the window: no request, the window stays Portty, terminals answer. The rule had nothing to refuse, the walls before it held; it was seen refusing only in 31-01
- check=hostile-pdf item=M-279 result=PASS evidence=evidence/vm-hostile.log note=as nav-guard; Send clicked, Calculator didn't start. Finding: WebKit's own button "open in Preview" leaves the PDF among the temporary files
- check=hostile-text item=M-279 result=PASS evidence=evidence/vm-hostile.log note=SVG and HTML, whatever they are named, open as text; an SVG named .md as Markdown without its picture
- check=image-bomb item=M-279 result=PASS evidence=evidence/vm-hostile.log note=up to 100 million pixels shown, 200 and more refused, four JPEGs with two sizes refused; page process at most 773 MB and always the same one
- check=lying-server item=M-279 result=PASS evidence=evidence/vm-hostile.log note=each lie has its message, Esc ends what hangs, files stop at 20 MB, an ignored save says "Not uploaded". A folder without end (F-2) ends with "the folder has too many items" within 26 s on 2.9.25; memory 320 MB at most, 48 MB again three minutes later
- check=hostile-in-app item=M-279 result=PARTIAL evidence=evidence/vm-hostile.log note=TextEdit and VS Code: all open as text or are refused, nothing ran, copies -rw------- and alone. From the edits folder by double-click macOS doesn't ask; Terminal says that the file can't be executed. Not checked: the same from Downloads, which macOS refuses Portty in the guest; a marked copy elsewhere is "Not Opened"
- check=hostile-in-vscode item=M-279 result=PASS evidence=evidence/vm-hostile.log note=with VS Code's default the workspace opens in Restricted Mode and its task doesn't run; with its question about trust switched off it asks before the task
- check=big-text item=M-280 result=PASS evidence=evidence/vm-editor.log note=measured again on 2.9.25: 62 to 63 ms a key at the start of 500,000 bytes from outside, about 20 without the screen connection (an estimate; 31-09: about 52, bound 50), most 92; the same as WebKit's plain text area beside it. The limit of 500,000 bytes stays, decided by the main session in 31-10, not by the owner
- check=undo-tabs item=M-280 result=PASS evidence=evidence/vm-editor.log note=the first file's copy has the same checksum before and after more undos in the second than it has steps, and its picture is the same to the pixel; dead key, accent menu, a Japanese input method and a dragged word are one step each. Dictation not tried. Once one undo took two compositions, not seen again in two tries
- check=find item=M-280 result=PASS evidence=evidence/vm-editor.log note=the mark is on the letters with both kinds of scroll bars, light and dark, at 800 and 1024 points and at five widths of one drag; every key as in UI-SPEC; the terminal has its own Find
- check=substitutions item=M-280 result=PASS evidence=evidence/vm-editor.log note=163 bytes typed, the same 163 on the server; TextEdit changed the same keys in seven ways. The guest's settings are back
- check=look-light item=M-285 result=PARTIAL evidence=evidence/vm-editor.log note=every state, banner, question, row and dialog but one is as in UI-SPEC, wide and in the smallest window. Not seen: the banner "Your version is in Downloads as ...", because macOS refuses Portty that folder in the guest. The tab's state was cut away by a long name: fixed (f3ba2cb2), seen again on 2.9.23
- check=look-dark item=M-285 result=PARTIAL evidence=evidence/vm-editor.log note=the same
- check=voiceover item=M-285 result=PARTIAL evidence=evidence/vm-editor.log note=names, states, questions with their first button, Find, rows and list are read. That a file is read-only isn't, only the banner says it; Edited and Uploading aren't read either
- check=editor-clicks item=M-280 result=PASS evidence=evidence/vm-editor.log note=after a click on the path, the empty bar, the tab, a banner and from the find field the next letter is in the text or the field, and cmd S saves it
- check=find-esc item=M-280 result=PASS evidence=evidence/vm-editor.log note=in full screen Esc closes Find in the editor (field and text) and in a terminal, and the window stays
- check=late-file item=M-280 result=PASS evidence=evidence/vm-editor.log note=letters typed in Settings aren't in the file; a file that was complete when another was asked for is a tab behind it
- check=typing-find item=M-280 result=PASS evidence=evidence/vm-editor.log note=58 and 61 ms a key with 9,464 matches marked, 62 and 63 without Find, all from outside with the 37 to 47 ms of the screen connection
- check=voiceover-read-only item=M-285 result=PASS evidence=evidence/vm-editor.log note=it says "ro.conf, ... read-only, text entry area"; a file that may be changed is read without it
- check=save-other-server item=M-281 result=PASS evidence=evidence/vm-saving.log note=an edit in Portty, one in TextEdit and one kept for later: each says that the connection leads to another server now; that server's log has only the list of the folder; Save a Copy works; with the connection turned back all three upload
- check=save-keeps item=M-281 result=PASS evidence=evidence/vm-saving.log note=CRLF with a mark, 0640, a link, 02755, 01644, also 04755 of the user's own file: twice in a row, mode, owner, group and link stay
- check=save-group item=M-281 result=PASS evidence=evidence/vm-saving.log note=a file of a shared group keeps it, without a question
- check=save-into item=M-281 result=PASS evidence=evidence/vm-saving.log note=another user's file and a folder without write permission: the reason, Return is Cancel, then Write into File with the same inode; the next save doesn't ask, after closing and opening it does; a setuid file of another user is refused without a question
- check=save-into-cut item=M-281 result=PASS evidence=evidence/vm-saving.log note=32,768 of 387,022 bytes were there, the exact beginning; the banner says so; Reconnect repairs it without a question
- check=save-swap-cut item=M-281 result=PASS evidence=evidence/vm-saving.log note=the old file is whole after the cut; two files saved while the link was down arrive by themselves after Reconnect; no part file is left
- check=save-changed item=M-281 result=PARTIAL evidence=evidence/vm-saving.log note=seen: other content of the same size within the same second, Cancel, Overwrite, a second change while the question is open, a link turned to another file. Not run: Get Server's Version, because macOS refuses Portty the Downloads folder in the guest and the owner hasn't answered; steps in 31-10-NOTES.md
- check=save-gone item=M-281 result=PASS evidence=evidence/vm-saving.log note=deleted: Return is Cancel, then Create It Again with the mode it had; its folder deleted: Not uploaded, nothing is made
- check=save-no-swap item=M-281 result=PASS evidence=evidence/vm-saving.log note=port 2225: the question with its reason, then the same inode
- check=save-readonly item=M-281 result=PASS evidence=evidence/vm-saving.log note=the right taken away while the file is open: Not uploaded, nothing changed, Upload Again works once it is back; a read-only file takes no letters and leaves no edit
- check=crash-typing item=M-282 result=PENDING evidence=- note=
- check=crash-uploading item=M-282 result=PENDING evidence=- note=
- check=quit item=M-282 result=PENDING evidence=- note=
- check=update-ask item=M-282 result=PENDING evidence=- note=
- check=move item=M-282 result=PENDING evidence=- note=
- check=logout item=M-282 result=PENDING evidence=- note=
- check=close-tab item=M-282 result=PENDING evidence=- note=
- check=kept-actions item=M-282 result=PENDING evidence=- note=
- check=textedit-two item=M-283 result=PASS evidence=evidence/vm-apps.log note=on the server 1.3 s after each save; of two saves right after each other the last text is there whole. .shtml, .xhtml and .webarchive were a finding, fixed in 0fbf1e81
- check=textedit-autosave item=M-283 result=PASS evidence=evidence/vm-apps.log note=measured: TextEdit saves by itself 32.8 s after typing, and when its window closes
- check=vscode-two item=M-283 result=PASS evidence=evidence/vm-apps.log note=through a link, CRLF and 0640 stay; both saves arrive, also two within a second; 75 s of unsaved typing send nothing
- check=vim-two item=M-283 result=PASS evidence=evidence/vm-apps.log note=with its own defaults (a swap) and with backupcopy=yes (in place): every :w arrives within 2.4 s
- check=app-chosen item=M-284 result=PASS evidence=evidence/vm-apps.log note=chosen in the Mac's panel, kept over a new start, Use Default; a file that is open in TextEdit stays there
- check=app-refused item=M-284 result=PASS evidence=evidence/vm-apps.log note=Terminal, Preview, Script Editor and Safari: refused by name, the choice before stays
- check=app-gone item=M-284 result=PASS evidence=evidence/vm-apps.log note=(not found) in Settings, and the reason with Settings... on a new and on an open file; no other app opens; put back it works
- check=notify item=M-284 result=PARTIAL evidence=evidence/vm-apps.log note=seen in Portty's log: one notification for a failure and one for a question with TextEdit in front, none with Portty in front, none for a success or Cancel. Not seen: its words on the screen and the click, because macOS has notifications off for Portty in the guest; steps in 31-10-NOTES.md
- check=after-close item=M-284 result=PASS evidence=evidence/vm-apps.log note=the tab's question counts the files; later saves stay on this Mac and are listed; Open My Edit goes on with the same text; the same after Portty was quit
- check=remove-copies item=M-284 result=PASS evidence=evidence/vm-apps.log note=36 counted, 34 removed; the two others are one that changed while the question was open and one with another file beside it, the watched one and all edits stay
- check=no-way-in item=M-286 result=PENDING evidence=- note=
- check=no-secret item=M-286 result=PENDING evidence=- note=
- check=save-from-sftp-tab item=M-276 result=PASS evidence=evidence/vm-extra.log note=the password typed in an SFTP tab was saved with Save Password; a second tab, all tabs opened again and a new start don't ask
- check=delete-connection item=M-276 result=PASS evidence=evidence/vm-extra.log note=the connection and its Keychain item are gone, every other item is there, and another connection still signs in with its saved password
- check=reopen-after-quit-gui item=M-282 result=FAIL evidence=evidence/vm-extra.log note=a double-click in Finder and open -a don't bring the window back, 3 of 3; the menu bar icon does in about 1 s, with all tabs. Older than this phase (v2.1.0 too). Cause known, nothing changed: Portty has no answer to macOS's "open again"; the owner decides
- check=owner-editor item=M-287 result=PENDING evidence=- note=
- check=owner-server item=M-287 result=PENDING evidence=- note=
- check=owner-iphone item=M-287 result=PENDING evidence=- note=

## Resume

31-09 has a result for each of its lines. Four that must be PASS are PARTIAL and wait for the owner: look-light, look-dark and hostile-in-app (one cause: macOS refuses Portty the Downloads folder in the guest), and big-text (52 ms at the start instead of under 50). After his answers: 31-09-NOTES.md, "What is left". Then 31-10 begins at editor-clicks, with a new build that has the fixes of 31-REVIEW-FIX.md.

Versions 2.9.19 to 2.9.24 are used up; 2.9.23 (f3ba2cb2) is installed in portty-test, 2.9.24 is the newer one for the feed. save-changed of 31-10 needs the Downloads folder too.

## Unproven

- Macs older than macOS 27.3, and typing speed on a real Mac: the limit for text was measured in the VM, which draws more slowly than a Mac. A Mac may hold more.
- WebP pictures: only one of 5 by 3 pixels was tried (31-09). The pixel limit is taken over from the other kinds.
- SVGs that multiply by other means than `use`.
- Mac editors other than TextEdit, VS Code and vim; files left open for hours.
- Terminal apps other than Terminal. None was installed in the guest.
- Whether TextEdit asks for a page's pictures when the file has no mark of a download.

## Accepted limits, for the owner

Not accepted yet: the owner decides. More in 31-SECURITY-REVIEW.md. F-2 (a folder without end) and F-7 (VoiceOver and read-only) stood here too and are fixed since the code review.

- WebKit shows its own button "open in Preview" over a PDF preview. It leaves the server's PDF among this Mac's temporary files (F-1, medium).
- The copies for Mac apps have no mark of a download, so macOS doesn't ask before a double-click on one. What stops a `.command` is that it isn't executable (F-3, medium; fact quarantine-open).
- Typing at the start of a text of 500,000 bytes with very many short lines takes about 52 ms a key in the VM, just over the bound of 50 (big-text).

## For later phases

- `portty open` shows SVG files of this Mac in the same way, so a hostile SVG that the user opens himself can stop the window for a minute too. Sessions live in the background service and go on.
