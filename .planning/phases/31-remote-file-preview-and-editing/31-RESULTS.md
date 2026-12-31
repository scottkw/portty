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
- check=hostile-in-app item=M-279 result=PASS evidence=evidence/vm-hostile.log note=TextEdit and VS Code: all open as text or are refused, nothing ran, copies -rw------- and alone. From the edits folder by double-click macOS doesn't ask; Terminal says that the file can't be executed. A .command that came to Downloads by Get Server's Version (2.9.29): 0600, marked, by double-click "Not Opened", nothing ran
- check=hostile-in-vscode item=M-279 result=PASS evidence=evidence/vm-hostile.log note=with VS Code's default the workspace opens in Restricted Mode and its task doesn't run; with its question about trust switched off it asks before the task
- check=big-text item=M-280 result=PASS evidence=evidence/vm-editor.log note=measured again on 2.9.25: 62 to 63 ms a key at the start of 500,000 bytes from outside, about 20 without the screen connection (an estimate; 31-09: about 52, bound 50), most 92; the same as WebKit's plain text area beside it. The limit of 500,000 bytes stays, decided by the main session in 31-10, not by the owner
- check=undo-tabs item=M-280 result=PASS evidence=evidence/vm-editor.log note=the first file's copy has the same checksum before and after more undos in the second than it has steps, and its picture is the same to the pixel; dead key, accent menu, a Japanese input method and a dragged word are one step each. Dictation not tried. Once one undo took two compositions, not seen again in two tries
- check=find item=M-280 result=PASS evidence=evidence/vm-editor.log note=the mark is on the letters with both kinds of scroll bars, light and dark, at 800 and 1024 points and at five widths of one drag; every key as in UI-SPEC; the terminal has its own Find
- check=substitutions item=M-280 result=PASS evidence=evidence/vm-editor.log note=163 bytes typed, the same 163 on the server; TextEdit changed the same keys in seven ways. The guest's settings are back
- check=look-light item=M-285 result=PASS evidence=evidence/vm-editor.log note=every state, banner, question, row and dialog is as in UI-SPEC, wide and in the smallest window; the last banner, "Your version is in Downloads as ...", on 2.9.29, also with a name of 200 characters and for a file in TextEdit. The tab's state was cut away by a long name: fixed (f3ba2cb2), seen again on 2.9.23
- check=look-dark item=M-285 result=PASS evidence=evidence/vm-editor.log note=the same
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
- check=save-changed item=M-281 result=PASS evidence=evidence/vm-saving.log note=other content of the same size within the same second, Cancel, Overwrite, a second change while the question is open, a link turned to another file. Get Server's Version (2.9.29), twice: the user's text is in Downloads byte for byte, 0600, marked, the second one with a number; the tab has the server's text
- check=save-gone item=M-281 result=PASS evidence=evidence/vm-saving.log note=deleted: Return is Cancel, then Create It Again with the mode it had; its folder deleted: Not uploaded, nothing is made
- check=save-no-swap item=M-281 result=PASS evidence=evidence/vm-saving.log note=port 2225: the question with its reason, then the same inode
- check=save-readonly item=M-281 result=PASS evidence=evidence/vm-saving.log note=the right taken away while the file is open: Not uploaded, nothing changed, Upload Again works once it is back; a read-only file takes no letters and leaves no edit
- check=crash-typing item=M-282 result=PASS evidence=evidence/vm-endings.log note=kill -9 two seconds after the last key: nothing is missing. In the middle of steady typing: the last 4.5 s are missing (60 of 203 characters), twice the same; the bound is 5 s
- check=crash-uploading item=M-282 result=PASS evidence=evidence/vm-endings.log note=killed in a swap: the old file is whole, Upload without a question. Killed right after it: nothing is listed any more. Killed after 65,536 bytes of writing into the file: the text is kept whole, Write into asks again, the changed question doesn't. A part file of the first kill stays on the server
- check=quit item=M-282 result=PASS evidence=evidence/vm-endings.log note=one question with a line for each kind, also "Portty is writing into"; Return is Keep Running; Quit GUI Only: TextEdit still uploads, a question sends one notification; Quit Everything ends in 2.5 s and the list says that the file may be cut short
- check=update-ask item=M-282 result=PASS evidence=evidence/vm-endings.log note=from the banner and from the menu bar icon with the window hidden: both lines, Return is Not Now; after the install all edits are there by checksum, also text typed right before, and the shell runs on
- check=move item=M-282 result=PASS evidence=evidence/vm-endings.log note=the newer disk image over the running older build, Replace: no word about edits, afterwards all are there by checksum
- check=logout item=M-282 result=PASS evidence=evidence/vm-endings.log note=Portty asks nothing and ends within 3 s, with unsaved text and an upload on its way; after the next login all are listed
- check=close-tab item=M-282 result=PASS evidence=evidence/vm-endings.log note=one and several files, one open in TextEdit; Return and Esc keep it open, Close Tab keeps the edits and the server's files as they were
- check=kept-actions item=M-282 result=PASS evidence=evidence/vm-endings.log note=Upload with no tab open, a sign-in given up, the changed and the Write into question from the list, Save a Copy, Discard, an edit of the other editor with Show, the connection deleted. Get Server's Version from the list (2.9.29): an editor tab with the server's text, the user's in Downloads, nothing is listed after the next save
- check=textedit-two item=M-283 result=PASS evidence=evidence/vm-apps.log note=on the server 1.3 s after each save; of two saves right after each other the last text is there whole. .shtml, .xhtml and .webarchive were a finding, fixed in 0fbf1e81
- check=textedit-autosave item=M-283 result=PASS evidence=evidence/vm-apps.log note=measured: TextEdit saves by itself 32.8 s after typing, and when its window closes
- check=vscode-two item=M-283 result=PASS evidence=evidence/vm-apps.log note=through a link, CRLF and 0640 stay; both saves arrive, also two within a second; 75 s of unsaved typing send nothing
- check=vim-two item=M-283 result=PASS evidence=evidence/vm-apps.log note=with its own defaults (a swap) and with backupcopy=yes (in place): every :w arrives within 2.4 s
- check=app-chosen item=M-284 result=PASS evidence=evidence/vm-apps.log note=chosen in the Mac's panel, kept over a new start, Use Default; a file that is open in TextEdit stays there
- check=app-refused item=M-284 result=PASS evidence=evidence/vm-apps.log note=Terminal, Preview, Script Editor and Safari: refused by name, the choice before stays
- check=app-gone item=M-284 result=PASS evidence=evidence/vm-apps.log note=(not found) in Settings, and the reason with Settings... on a new and on an open file; no other app opens; put back it works
- check=notify item=M-284 result=PASS evidence=evidence/vm-apps.log note=signed 2.9.29, Portty's notifications allowed by the owner: with TextEdit in front one notification for a failure and one for a question, word for word as in UI-SPEC, no path, server or reason. A click brings Portty to the front and nothing else, also after Quit GUI Only (window back within 0.5 s, 3 of 3). None with Portty in front, for a success or after Cancel
- check=after-close item=M-284 result=PASS evidence=evidence/vm-apps.log note=the tab's question counts the files; later saves stay on this Mac and are listed; Open My Edit goes on with the same text; the same after Portty was quit
- check=remove-copies item=M-284 result=PASS evidence=evidence/vm-apps.log note=36 counted, 34 removed; the two others are one that changed while the question was open and one with another file beside it, the watched one and all edits stay
- check=no-way-in item=M-286 result=PASS evidence=evidence/vm-no-way-in.log note=147 answers without a word of the three open files; portty list and attach know the shared tab alone; Safari at 1100 and 390 points shows one tab, "Session". The other Mac is a stand-in that sends what its Portty sends
- check=no-secret item=M-286 result=PASS evidence=evidence/vm-no-way-in.log note=signed 2.9.29 (a3b1b253, F-9): Spotlight finds neither the kept edit of Portty's editor nor the copy for TextEdit, and finds the same text in a folder with another name at that moment. Both outlive Quit Everything byte for byte; Discard Edit removes them. Edits kept by 2.9.28 are in the old folder and aren't listed, as meant. macOS's own traces of TextEdit are under Accepted limits
- check=save-from-sftp-tab item=M-276 result=PASS evidence=evidence/vm-extra.log note=the password typed in an SFTP tab was saved with Save Password; a second tab, all tabs opened again and a new start don't ask
- check=delete-connection item=M-276 result=PASS evidence=evidence/vm-extra.log note=the connection and its Keychain item are gone, every other item is there, and another connection still signs in with its saved password
- check=reopen-after-quit-gui item=M-282 result=PASS evidence=evidence/vm-extra.log note=signed 2.9.29 (28862488): after Quit GUI Only a double-click in Finder and open -a bring the window back within 1 s, 3 of 3 each, with tabs, Dock icon and keyboard. Also hidden with cmd+H, in the Dock, already there, by the Dock icon and the menu bar icon. Opened again while the page loads: an empty window until the page is there. A start from the disk image shows no empty window
- check=owner-editor item=M-287 result=PENDING evidence=- note=
- check=owner-server item=M-287 result=PENDING evidence=- note=
- check=owner-iphone item=M-287 result=PENDING evidence=- note=

## Resume

All checks of 31-09 and 31-10 that must be PASS are PASS since 2026-12-31, and FILE-01 to FILE-07 are closed. Not PASS:

- owner-editor, owner-server, owner-iphone: the owner, on his Macs, with the first official v3.0 test build. The steps worked word for word in the guest.
- voiceover: PARTIAL, as it may be.

The Downloads folder: macOS asked for the user's password for that switch in the guest. The owner turned it on and typed it on 2026-12-31. Versions up to 2.9.29 are used up.

no-secret and reopen-after-quit-gui failed in 2.9.27 and 2.9.28. Both were fixed on 2026-12-30 (a3b1b253, 28862488) and PASS on signed 2.9.29.

## Unproven

- macOS's own question about the Downloads folder: the owner allowed it in System Settings, so it didn't come (31-10). With the folder refused, Portty said so and changed nothing.
- Macs older than macOS 27.3, and typing speed on a real Mac: the limit for text was measured in the VM, which draws more slowly than a Mac. A Mac may hold more.
- WebP pictures: only one of 5 by 3 pixels was tried (31-09). The pixel limit is taken over from the other kinds.
- SVGs that multiply by other means than `use`.
- Mac editors other than TextEdit, VS Code and vim; files left open for hours.
- Terminal apps other than Terminal. None was installed in the guest.
- Whether TextEdit asks for a page's pictures when the file has no mark of a download.
- A real second Mac, a real iPhone and a real server of somebody else: all were stand-ins in the guest (31-10).
- An update that fails while it installs, a save in the middle of an install, an update beside unfinished transfers, and a full disk on this Mac, on a signed build. Tests cover the full disk.
- TextEdit hung once in its own save, after macOS had opened it again at a login. Not seen again, not understood.
- A start of Portty that was opened again eight times while it loaded had an empty window for about 8 s, once in 42 such starts; not understood. Not checked: opening it again with Start Minimized, in full screen or on another desktop.
- An edit in a Mac app other than TextEdit: whether that app or macOS keeps versions of it.

## Accepted limits, for the owner

Not accepted yet: the owner decides. More in 31-SECURITY-REVIEW.md. F-2 (a folder without end) and F-7 (VoiceOver and read-only) stood here too; both are fixed and were seen on a signed build.

- **The last instant before a save.** Portty looks at the file on the server right before it replaces it. What another program writes there between that look and the replacement is lost with the old file.
- **Extra access lists, attributes and hard links** of a file on the server don't survive a save, and Portty can't see that they were there.
- **A file that Portty has to write into** (another user's file, or a folder without write permission) stays cut short on the server if the connection drops while it writes, until you save again. Your text is kept on this Mac.
- **An editor that saves while you type** uploads unfinished text. TextEdit saves by itself about half a minute after typing.
- **What a PDF does inside macOS's own viewer, and what an app you chose does with a file, is theirs to decide.** TextEdit rewrites .rtf files in its own way when it saves.
- **Another machine behind the same address.** Portty compares user, address and port, also behind an alias of your ssh config, and doesn't send a kept edit to another one (save-other-server; the alias in tests). It doesn't notice a changed jump host, or a name that leads to another machine now. ssh's own check of the host key still applies.
- **A crash can cost the last seconds of typing:** at most five while you type without a pause, nothing after a pause of a second. Your edits are in Time Machine backups of this Mac.
- **A crash in the middle of a save can leave a small hidden file** (`.name.….portty-part`) beside the file on the server. Portty doesn't remove it later.
- **A copy that is renamed or moved in its app** is no longer watched: later saves there stay on this Mac, and the row doesn't say so (it goes on with "Open in {app}"). Seen in TextEdit on 2.9.29. The server's file stays as it is.
- **WebKit's own button "open in Preview"** over a PDF preview leaves the server's PDF among this Mac's temporary files (F-1, medium).
- **The copies for Mac apps have no mark of a download,** so macOS doesn't ask before a double-click on one. What stops a `.command` is that it isn't executable (F-3, medium; fact quarantine-open).
- **Typing in a text of 500,000 bytes** with very many short lines takes about as long as in WebKit's own text area, 20 to 52 ms a key in the VM, most 92 from outside (big-text). The limit stays: decided by the main session, not by the owner.
- **What you save in TextEdit leaves traces that are macOS's own:** versions of the document until the copy is gone, its name in the lists of recent documents, and now and then a typed word in macOS's list of learned words, which stays. Portty's own editor leaves none of these. Spotlight finds neither kind of edit any more (F-9, fixed).

## For later phases

- `portty open` shows SVG files of this Mac in the same way, so a hostile SVG that the user opens himself can stop the window for a minute too. Sessions live in the background service and go on.
- **32:** the edits folder and `editor-app.json` stay on their Mac and must not be synced.
- **32:** the release notes and the README name the built-in editor's limits: UTF-8 text up to 500,000 bytes, find and undo, no colours, no replace.
- **32:** the edits folder is `edits.noindex` since 2.9.29. Edits kept by a test build up to 2.9.28 stay in `edits`; those builds ran in the test VM.
