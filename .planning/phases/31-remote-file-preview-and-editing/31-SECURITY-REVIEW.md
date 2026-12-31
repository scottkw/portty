# Phase 31 Security Review: files of a server in Portty

Scope: what phase 31 (FILE-01 to FILE-07) changes at the security boundary of the desktop app. Written from the code and from the checks on signed builds in the test VM (M-279, `evidence/vm-hostile.log`; also M-278, M-280, M-285). It replaces the section "Desktop page CSP" of 11-SECURITY-REVIEW.md. The share server and its policy are not changed by this phase.

Names of servers, users and folders are left out. "The guest" is the test VM.

**Verdict:** no open finding with a high severity. Nine findings, five of them fixed: F-4 and F-5 in 31-09, F-2 and F-7 after the code review (31-REVIEW-FIX.md; both seen on signed builds in 31-10), F-9 after 31-10 (seen on signed 2.9.29). F-1 and F-3 stay as they are: accepted by the owner, 2026-12-31. Saving to real servers, crashes and what other devices can reach were checked in 31-10 (M-281 to M-284, M-286; `evidence/vm-saving.log`, `vm-apps.log`, `vm-endings.log`, `vm-no-way-in.log`).

## What is new

1. **A stranger's bytes in Portty's own page.** A preview or a text of a server is shown in the window that can also type into every terminal. If a server's file could run a script there, it could type commands.
2. **A stranger's file in a Mac app.** "Open in TextEdit" puts a server's text on this Mac and gives it to an app.
3. **Copies on this Mac.** Edits are kept in Portty's own folder until they are uploaded, and sometimes in Downloads.
4. **Writes to a server.** A save replaces a file there.

## The page's policy

`<meta http-equiv="Content-Security-Policy">` in `frontend/index.html`. It holds for the desktop app only: a browser gets the stricter header of `internal/webserver/csp_mw.go`.

Before (phase 11):

```
frame-src blob:; child-src blob:; worker-src 'self'
```

After (31-01):

```
script-src 'self' 'wasm-unsafe-eval'; object-src 'none'; base-uri 'none'; form-action 'none'; frame-src blob:; child-src blob:; worker-src 'self'
```

| Directive | Before | After | Why |
|-----------|--------|-------|-----|
| `script-src` | absent, so everything ran | `'self' 'wasm-unsafe-eval'` | **New.** Only Portty's own script files run: no inline script, no event attribute, no `javascript:` address, no `eval`, no script from elsewhere. `'wasm-unsafe-eval'` is for the picture decoder of the terminal. The measured facts show that all five attacks worked before (fact=page-policy-without) and that none does now (fact=page-policy) |
| `object-src` | absent | `'none'` | **New.** No plugin content |
| `base-uri` | absent | `'none'` | **New.** No `<base>` that turns Portty's own addresses into another server's |
| `form-action` | absent | `'none'` | **New.** No form sends anything or leads away |
| `frame-src` | `blob:` | same | A frame shows only the PDF preview, which Portty made itself |
| `child-src` | `blob:` | same | As above, for older rules of browsers |
| `worker-src` | `'self'` | same | The Markdown worker |
| `default-src`, `connect-src`, `img-src`, `style-src` | absent | absent | Not set. Portty's own page may call and load what it likes, so a script that did run could also send things away. That it can't run is what counts. Pictures from the network in a server's Markdown are removed by the sanitizer, not by the policy |

### Why the navigation rule stands beside it

No policy stops a page from being **led to another address**: `location.href`, a refresh, or a link with `target=_top` replaces Portty's page with a stranger's, and Wails takes calls from whatever page the window shows. The measured facts show that this worked (fact=nav-guard-without).

`navigation_darwin.m` adds the missing question to Wails' own class. The main window shows only `wails://wails/`, a frame only `blob:` or `about:blank`, and a new window is always refused. It is installed before the page starts. If it can't be installed, Portty says so in its log and **opens no file of a server at all**: no preview and no editor, and since the code review (591ef82a) also no kept edit and no "Get Server's Version" (`TestSFTP_OpenFile`, `TestSFTP_KeptEdits`). It depends on the name of a class of Wails 2.10.2; `TestNavigation_Installed` fails if an update of Wails changes that.

Both walls were found in the signed builds (walls-in-build). The rule refused nothing in the hostile checks, because the frame's policy already stopped every PDF link before the rule was asked. An `.html` file dropped from Finder on ten parts of the window changed nothing either; the page takes drops itself. So in the signed build the rule was seen installed, and seen refusing only in the measured facts (fact=nav-guard).

## The functions the page can call

Each new one, with what the page gives. None takes a path, an app or a command from the page.

| Function | The page gives | What can go wrong, and what stops it |
|----------|----------------|--------------------------------------|
| `OpenSFTPFile` | tab, folder number, item number, one of three words | The numbers belong to a list that Go read itself. A made-up number is refused (`TestOpen_IDsOnly`). The word says preview, editor or Mac app, never which app (`TestSFTP_AppNeverFromThePage`) |
| `StopOpeningSFTPFile` | tab | Ends one opening |
| `SFTPEdits`, `SFTPEditCounts`, `SFTPTextApp`, `SFTPEditorApp` | nothing; or tab, connection and unsaved texts to count | They only answer |
| `DraftSFTPEdit`, `SaveSFTPEdit` | an edit's ID and its text | The place on the server comes from the record on this Mac, not from the page. The size limits hold here too |
| `SaveSFTPEditAgain`, `UploadSFTPEdit`, `StopSFTPEdit`, `CloseSFTPEdit`, `DiscardSFTPEdit`, `OpenKeptSFTPEdit` | an edit's ID (and a tab, or "keep") | Unknown IDs do nothing |
| `AnswerSFTPEdit` | an edit's ID, the question's number, one of its answers | An answer to an older question does nothing. "Overwrite" counts only for the version that the question showed (`TestEditChanged_Overwrite`) |
| `SaveSFTPEditCopy` | an edit's ID | macOS's own panel chooses the place |
| `ChooseSFTPEditorApp`, `ResetSFTPEditorApp` | nothing | macOS's own panel chooses the app; an app that isn't a text editor, and every terminal, is refused |
| `RemoveSFTPCopies` | nothing | Only unchanged copies that nobody watches |
| `SFTPEditsKept` | how many edits the page wrote to the disk before the end | It only ends a wait that ends by itself too |

None of them is in the background service or in what a share link can reach (`TestSFTP_NotInTheService`; from outside, on a signed build, M-286: no-way-in).

## Where text of a server is shown

| Place | How |
|-------|-----|
| The editor | A plain text area. The copy behind it, for the marks of Find, is made of text alone |
| Pictures | `<img>` from bytes in memory. SVG is never drawn; it opens as text |
| PDF | A frame with WebKit's own PDF viewer |
| Markdown | Parsed in a worker that is stopped after 3 seconds, then sanitized. Links ask first |
| Names and paths | As text. Direction marks and control characters are written out, as `\u202E` or `\n` |
| A server's own words in a message | As text, at most 200 characters |
| Notifications | The file's name only, no path, no server |

The content decides what a file is, not its name: HTML named `.pdf` or `.png` opened as text.

## The app that opens a file

- Portty names the app and gives it one file. It never asks macOS to pick an app for a file, because macOS would run a `.command` or start an app.
- The app must say of itself that it edits plain text, and must be none of a fixed list of terminals. The choice is stored with its path and its bundle ID, and both are looked at again before each file. **What the list can't do:** a terminal that isn't on it and says that it edits text would be accepted.
- The copy is alone in its folder, readable for the user only (`-rw-------`) and **not executable**.
- **The copy has no mark of a download.** That was measured in 31-01: with the mark, macOS refuses a server's `.command` in every app, so it couldn't be edited at all. So macOS doesn't warn about these copies.
- What happens when the user himself double-clicks such a `.command` in Finder, in Portty's edits folder (checked in the guest): **macOS does not ask.** Terminal starts and says "The file … could not be executed because you do not have appropriate access privileges." Nothing ran. The only thing that stops it is the missing execute permission. If the user sets that permission, it runs without a question.
- A file named `.app`: Finder says that it isn't supported on this Mac. Nothing ran.
- A copy that Portty saved with "Save a Copy…" has the mark. A double-click on such a `.command`: "Not Opened. Apple could not verify …". Nothing ran. Copies in Downloads are made by the same function: a `.command` that came there by **Get Server's Version** is `-rw-------` with the mark, and a double-click says the same (signed 2.9.29, 31-10).

## What lies on this Mac

- **The edits folder** in Portty's support folder: 0700, its files 0600. It holds the text of a server's file for as long as an edit isn't uploaded, and copies for Mac apps until they are removed. That can be a configuration with passwords. It is not encrypted by Portty. **Time Machine copies it**, as it does the user's other files.
- **Downloads:** the user's version after "Get Server's Version", and other files that he saved beside a copy, when he discards an edit (81b12238). Those other files are **moved as they are, without a mark of a download**: they were made on this Mac by the user's app, not by the server. A file there is never replaced; the new one gets another name.
- **What deletes on a server** (2026-12-31, bd8b13c4): beside what the user deletes himself, only Portty's own unfinished copies. For an edit their full paths are in its record on this Mac before they are made. The next upload of the edit, or its discard with a connection, removes exactly those, on the server the record names and on no other. A path that doesn't end in a name like `.….portty-part` is never removed, whatever the record says; nothing is searched for. `TestEdits_PartAfterCrash`.
- **A copy under another name** (2026-12-31, c80b3e99): when the copy is missing, Discard moves everything else in the edit's folder to Downloads, hidden files too. `TestDiscard_KeepsRenamedCopy`.
- **What deletes:** Discard, Don't Save, and Remove Copies. Remove Copies compares each copy right before; a changed or watched one stays. Removal works by handles, so a link in the folder can't lead it elsewhere.
- **WebKit's own button over a PDF** makes one more copy; see F-1.

## What nobody can bound

- **A hostile PDF inside WebKit.** WebKit reads it in a process of its own. Portty can only say how large the file may be (20 MB).
- **An app that the user chose.** What TextEdit or VS Code does with a file is that app's matter. VS Code has its own question about trust.
- **The instant after the last look.** Before a swap Portty compares the file on the server with what was opened. SFTP has no "replace only if unchanged", so a change in the last moment, one round trip to the server, is written over.
- **A server that lies in everything.** It can always show a wrong content and keep something else than was sent. After an upload Portty asks for the file's size and says "Not uploaded" if it is wrong (seen in the guest with a server that says yes to a save and does nothing). It doesn't read the content back, so a server that keeps other bytes of the same length isn't found out.

## Findings

**F-1. WebKit's "open in Preview" button leaves the server's PDF on this Mac.**
severity: medium status: accepted by the owner, 2026-12-31
When the pointer is over a PDF preview, WebKit shows its own buttons. One of them opens the PDF in Preview. For that, WebKit writes it to the Mac's folder for temporary files (folder 0700, file 0400, no mark of a download), and it stays there after Preview and Portty's tab are closed. It needs a click of the user. Preview itself asked before it opened a link of that PDF. But it contradicts the design's sentence that a preview never lies on this Mac's disk; `TestOpen_NothingOnTheMac` covers Portty's own part only. The same button has been there for PDFs of this Mac's own sessions since phase 11.

**F-2. A folder that never ends fills the memory.**
severity: medium status: fixed (7f3d1130), seen on signed 2.9.25: the message after 26 s at most, memory 320 MB at most
A lying server that sent names of a folder without end was read without a limit, also after the user had gone on to another folder: in the guest Portty used up to 9.7 GB after some seven minutes. The window and the terminals went on, and closing the tab ended it and gave the memory back. It was from phase 30, not from this one, and needed a server that the user himself connected to. Files were not affected: they stop at 20 MB.
Now the filter on the server's answers (`internal/sftptab/answers.go`) adds up what one reading of a folder brings, with 256 bytes for each name beside its text. Over 512 MB the reading ends with the error "the folder has too many items", never with a short list, and the connection goes on. `TestRemote_EndlessFolder`. **What it can't do:** the sum is for one folder. A tree of ever new folders, each below the limit, isn't bounded by it. A server that sends answers without a name is stopped only after about two million of them; they take time and no memory.

**F-3. Copies for Mac apps have no mark of a download.**
severity: medium status: accepted by the owner, 2026-12-31 (in 31-01 by the main session)
As described above. A double-click on a `.command` there ran nothing, but because of a permission and not because macOS asked.

**F-4. The app chooser in Settings let nobody choose an app.**
severity: low status: fixed
Every app was greyed out in macOS's panel, so only the Mac's default could be used. No hole, but no choice of VS Code either. The filter is gone; what isn't a text editor is refused afterwards, as before. `TestEditorApp_Choose`; seen again in the guest.

**F-5. A long name hid "not uploaded" in a tab.**
severity: low status: fixed
The tab showed the name and cut the state away, so a user could take an edit for uploaded. The name is cut now. `TabBar.test.tsx`; seen again in the guest.

**F-6. The page's policy has no `connect-src`.**
severity: low status: accepted
Only a script that already runs in the page could use it, and none does. Wails' own calls and Portty's connections would have to be listed first.

**F-7. VoiceOver doesn't say that a text is read-only.**
severity: low status: fixed (53ff867e), heard with VoiceOver on a signed build
No security matter by itself. It is here because the user could think that he changed a file: letters typed there do nothing. The text area's name ends with ", read-only" now. `RemoteEditor.test.tsx`; with VoiceOver in 31-10 (check=voiceover-read-only).

**F-8. A terminal that isn't on the list and says that it edits text would be accepted.**
severity: low status: accepted
The user has to choose it himself, and the copy isn't executable.

**F-9. Spotlight finds the text of kept edits.**
severity: low status: fixed (a3b1b253), seen on signed 2.9.29
A search on this Mac finds the words of an edit that isn't uploaded yet, of Portty's own editor and of copies for Mac apps: Spotlight reads the edits folder as any other. Only the user himself finds them, and they were gone from the search seconds after **Discard Edit**. But a server's configuration can hold passwords, and M-286 asks that the text is nowhere else. macOS also keeps versions of a file that TextEdit saves, readable for the system only, and drops them with the copy; that is TextEdit's doing.
Tried on macOS 27.3: a `.metadata_never_index` file in the folder does nothing; a folder whose name ends in `.noindex` stays out. So the fix is one name, `edits.noindex` in place of `edits`. Made on 2026-12-30, before any released version has that folder. Edits kept by a test build up to 2.9.28 stay in `edits` and aren't listed any more. On signed 2.9.29 a search finds neither kind of edit, while it finds a copy of the same text in another folder (`evidence/vm-no-way-in.log`). TextEdit's versions remain until the copy is gone. macOS's list of learned words can keep a single word typed in TextEdit for longer; one typed in Portty's editor wasn't in it.

## Each threat

"Tests" ran in the full Go race run and the full frontend run of this plan. "VM" is a check on a signed build.

| Threat | What it is | Test or check | Result |
|--------|-----------|---------------|--------|
| T-31-01 | Foreign script calls Portty's functions | PreviewRenderers "desktop: index.html"; fact=page-policy; VM page-policy, hostile-text | holds |
| T-31-02 | The window is led to a stranger's page | `TestNavigation_Rule`, `_Installed`, `_BeforeRun`, `TestSFTP_OpenFile`; fact=nav-guard; VM nav-guard, hostile-pdf | holds |
| T-31-03 | A server sends without end, lies about a size or gives empty answers | `TestOpen_StopsAtTheLimit`, `TestOpen_OKForAnAnswer`, `TestRemote_EndlessFolder`; VM lying-server | holds; for folders since the fix of F-2 |
| T-31-04 | A server's file reaches a share viewer or stays on the disk | `TestOpen_NothingOnTheMac`; VM no-way-in (M-286) | no other device saw anything; Portty writes nothing; WebKit's button does, F-1 |
| T-31-05 | The page asks for a made-up path | `TestOpen_IDsOnly` | holds |
| T-31-06 | A name with direction marks looks like another | `TestOpen_Picture`; VM lying-server | holds: shown as `photo\u202Egnp.command` |
| T-31-07 | A small file with a huge picture blanks the window | `TestOpen_Pixels`, `TestOpen_TwoFrames`; VM image-bomb | holds; the page's process used up to 773 MB for a moment |
| T-31-08 | Nested SVG or a hostile PDF exhausts the window | SVG is never drawn; VM image-bomb, hostile-pdf | holds for the files tried; a PDF can't be bounded |
| T-31-09 | Script in SVG, Markdown or HTML | App.sftpFiles; VM page-policy, hostile-text | holds |
| T-31-10 | HTML is taken for a picture by its name | `TestOpen_Kinds`; VM hostile-text | holds |
| T-31-11 | An opening that never ends holds the tab | `TestOpen_Stop`; VM lying-server | holds: Esc ended each |
| T-31-12 | Text the editor would silently change | `TestText_Read`, `FuzzText` | holds |
| T-31-13 | Someone else's change is written over | `TestWriteEdit_SameSecond`, `TestEdits_CrashAnywhere`; VM save-changed (M-281) | holds, but for the last instant |
| T-31-14 | A save changes owner, group or permissions | `TestWriteEdit_Bits`, `_BitsRefused`, `_Owner`; VM save-keeps, save-group, save-into (M-281) | holds |
| T-31-15 | A foreign content gets a setuid bit | `TestWriteEdit_Bits` | holds |
| T-31-16 | An edit is lost by a crash, a full disk or a cut | `TestEdits_OnDiskFirst`, `_CrashAnywhere`, `_Draft`; VM killed (M-280), crash-uploading, save-swap-cut, save-into-cut (M-281, M-282) | holds; a full disk in tests only |
| T-31-17 | A server's secrets are readable by others | `TestSFTP_EditEndToEnd`, `TestWriteEdit_Owner`; VM: folder and copies looked at | holds: 0700 and 0600 |
| T-31-18 | The write check changes a file | `TestWriteEdit_MayWrite`; fact=write-check | holds |
| T-31-19 | An unanswered rename is taken for a failure | `TestEdits_CrashAnywhere` | holds |
| T-31-20 | Undo in one tab changes another file | RemoteEditor tests; VM undo-tabs | holds |
| T-31-21 | macOS changes quotes or dashes | RemoteEditor test; VM substitutions | holds |
| T-31-22 | Typing is lost when the app ends | RemoteEditor, `TestEdits_Draft`; VM killed (M-280), crash-typing (M-282) | holds: nothing is missing after a pause of a second, at most the last 5 seconds in steady typing |
| T-31-23 | The copy behind the text runs its content | RemoteEditor.find with markup | holds |
| T-31-24 | A file without write permission is replaced | `TestEdits_ReadOnly`, `TestEdits_RightTakenAway`; VM read-only (M-280) | holds |
| T-31-25 | A key press or an old answer overwrites the server's file | `TestEditChanged_Overwrite`, EditQuestionDialog; VM look (Cancel has the focus) | holds |
| T-31-26 | The user's version is lost while the server's is fetched | `TestEditChanged_Server`, `_ServerFails`; VM: Downloads refused, nothing changed; allowed, the copy has every byte (save-changed) | holds |
| T-31-27 | A cut write leaves a short file nobody knows of | `TestEditInto_Cut`, App.editor; VM lying-server: "The file on the server is cut short until you upload again" | holds |
| T-31-28 | An in-place write empties a file that changed meanwhile | `TestEditInto_ChangedMeanwhile` | holds |
| T-31-29 | The copy in Downloads is a program | `TestEditChanged_Server`; VM: the same marked copy by "Save a Copy…" and in Downloads (hostile-in-app) | holds |
| T-31-30 | An upload after Reconnect surprises the user | `TestEdits_AfterReconnect` | holds |
| T-31-31 | An edit is lost at quit, update, logout or crash | `TestEnds_KeepEdits`, `TestKept_List`, `TestUpdate_KeepsTextFirst`; VM quit, update-ask, move, logout (M-282) | holds |
| T-31-32 | An old edit is uploaded over newer work | `TestKept_Answers`, `_OpenMyEdit`, `_NoConnection` | holds |
| T-31-33 | A question says that edits are kept when they aren't | `TestEditCounts`, App.edits | holds |
| T-31-34 | A kept edit goes to another server | `TestKept_OtherServer`; VM save-other-server (M-281) | holds; another jump host, or a name that leads elsewhere now, isn't noticed |
| T-31-35 | Questions hold up a logout or an update | `TestEnds_KeepEdits`, `TestUpdate_KeepsTextFirst`; VM logout, update-ask (M-282) | holds: Portty asks nothing at a logout and ends within 3 s |
| T-31-36 | A saved copy is readable for others | `TestKept_SaveCopy`; VM | holds: 0600 |
| T-31-37 | A script or bundle of a server runs on the Mac | `TestAppCopy_OpenAndSave`, `TestSFTP_AppNeverFromThePage`; VM hostile-in-app | holds: nothing ran; no mark of a download, F-3 |
| T-31-38 | The editor runs what a file asks for | `TestAppCopy_OpenAndSave`; VM hostile-in-vscode | holds: VS Code opened a workspace with a task in "Restricted Mode", and nothing ran. With its question about trust switched off it asked before the task, and nothing ran either |
| T-31-39 | Half a file is uploaded | `TestWatch_SlowWriter`, `_EmptiedFirst` | holds; an editor that saves unfinished text by itself is only shown |
| T-31-40 | A save is missed | `TestWatch_WrittenInto`, `_Replaced`, `_MissingInBetween`, `_Vim`, `_SameSizeSameTime`; VM textedit-two, vscode-two, vim-two (M-283) | holds |
| T-31-41 | A link in the copy's place uploads another file | `TestWatch_NotAFile` | holds |
| T-31-42 | Portty replaces a file under an open editor | `TestAppQuestion_Server`, `TestAppCopy_Twice` | holds |
| T-31-43 | A terminal as the app for server files | `TestEditorApp_Kinds`, `_Default`; VM app-refused (M-284) | holds, but for unknown terminals, F-8 |
| T-31-44 | Another program takes the chosen app's place | `TestEditorApp_Missing` | holds; one that fakes path and ID runs as the user already |
| T-31-45 | Remove Copies deletes unsent work | `TestOldCopy_Remove`; VM remove-copies (M-284) | holds |
| T-31-46 | A link leads the removal elsewhere | `TestOldCopy_Remove` | holds |
| T-31-47 | A notification shows paths or servers | `TestEditNotice` | holds |
| T-31-48 | A click on a notification answers a question | `TestEditNotice` | holds |
| T-31-59 | An edit overwrites the same path on another server | `TestEdit_OtherServer`; VM save-other-server (M-281) | holds |
| T-31-60 | A turned link sends the edit into another file | `TestEdit_LinkMoved` | holds |
| T-31-61 | A save in a Mac app goes to another server | `TestAppCopy_OtherServer`; VM save-other-server (M-281) | holds |
| T-31-62 | TextEdit rewrites a web page | `TestAppCopy_TextEditHTML`; VM hostile-in-app: `page.html` refused | holds |
| T-31-SC | Package installs | No package was added in any plan of this phase | holds |

## Not checked

- A real server on the network, a Mac of the owner, macOS before 27.3.
- PDFs that attack WebKit itself. None was tried.
- A folder of a lying server that never answers: only in tests (`TestTab_FrozenServer`, `TestRemote_SlowServer`).
- An automatic review tool beside this one: not run.
