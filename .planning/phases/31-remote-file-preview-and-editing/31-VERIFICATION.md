---
phase: 31-remote-file-preview-and-editing
verified: 2026-12-31T14:55:04Z
status: human_needed
score: 62/65 must-haves verified, 1 more overridden by the owner
covered_files: [".planning/phases/31-remote-file-preview-and-editing/31-01-PLAN.md", ".planning/phases/31-remote-file-preview-and-editing/31-01-SUMMARY.md", ".planning/phases/31-remote-file-preview-and-editing/31-02-PLAN.md", ".planning/phases/31-remote-file-preview-and-editing/31-02-SUMMARY.md", ".planning/phases/31-remote-file-preview-and-editing/31-03-PLAN.md", ".planning/phases/31-remote-file-preview-and-editing/31-03-SUMMARY.md", ".planning/phases/31-remote-file-preview-and-editing/31-04-PLAN.md", ".planning/phases/31-remote-file-preview-and-editing/31-04-SUMMARY.md", ".planning/phases/31-remote-file-preview-and-editing/31-05-PLAN.md", ".planning/phases/31-remote-file-preview-and-editing/31-05-SUMMARY.md", ".planning/phases/31-remote-file-preview-and-editing/31-06-PLAN.md", ".planning/phases/31-remote-file-preview-and-editing/31-06-SUMMARY.md", ".planning/phases/31-remote-file-preview-and-editing/31-07-PLAN.md", ".planning/phases/31-remote-file-preview-and-editing/31-07-SUMMARY.md", ".planning/phases/31-remote-file-preview-and-editing/31-08-PLAN.md", ".planning/phases/31-remote-file-preview-and-editing/31-08-SUMMARY.md", ".planning/phases/31-remote-file-preview-and-editing/31-09-PLAN.md", ".planning/phases/31-remote-file-preview-and-editing/31-09-SUMMARY.md", ".planning/phases/31-remote-file-preview-and-editing/31-10-PLAN.md", ".planning/phases/31-remote-file-preview-and-editing/31-10-SUMMARY.md", ".planning/phases/31-remote-file-preview-and-editing/31-RESULTS.md", ".planning/phases/31-remote-file-preview-and-editing/31-REVIEW-FIX.md", ".planning/phases/31-remote-file-preview-and-editing/31-SECURITY-REVIEW.md", ".planning/phases/31-remote-file-preview-and-editing/evidence/spike.log", ".planning/phases/31-remote-file-preview-and-editing/evidence/vm-apps.log", ".planning/phases/31-remote-file-preview-and-editing/evidence/vm-editor.log", ".planning/phases/31-remote-file-preview-and-editing/evidence/vm-endings.log", ".planning/phases/31-remote-file-preview-and-editing/evidence/vm-extra.log", ".planning/phases/31-remote-file-preview-and-editing/evidence/vm-hostile.log", ".planning/phases/31-remote-file-preview-and-editing/evidence/vm-no-way-in.log", ".planning/phases/31-remote-file-preview-and-editing/evidence/vm-previews.log", ".planning/phases/31-remote-file-preview-and-editing/evidence/vm-saving.log", ".planning/phases/31-remote-file-preview-and-editing/evidence/vm-setup.log", "TESTING.md", "app.go", "app_editorapp.go", "app_editorapp_test.go", "app_edits.go", "app_edits_test.go", "app_sftp.go", "app_sftp_test.go", "app_update.go", "app_update_test.go", "frontend/index.html", "frontend/src/App.tsx", "frontend/src/__tests__/homeScreen.test.ts", "frontend/src/components/EditQuestionDialog.tsx", "frontend/src/components/FilePane.tsx", "frontend/src/components/FindBar/FindBar.tsx", "frontend/src/components/KeptEditsDialog.tsx", "frontend/src/components/PreviewPanel.tsx", "frontend/src/components/QuitConfirmModal.tsx", "frontend/src/components/RemoteEditor.tsx", "frontend/src/components/SettingsSheet.tsx", "frontend/src/components/SftpTab.tsx", "frontend/src/components/TabBar.tsx", "frontend/src/components/TransferList.tsx", "frontend/src/components/__tests__/App.editor.test.tsx", "frontend/src/components/__tests__/App.edits.test.tsx", "frontend/src/components/__tests__/App.sftp.test.tsx", "frontend/src/components/__tests__/App.sftpFiles.test.tsx", "frontend/src/components/__tests__/EditQuestionDialog.test.tsx", "frontend/src/components/__tests__/FilePane.open.test.tsx", "frontend/src/components/__tests__/FilePane.test.tsx", "frontend/src/components/__tests__/KeptEditsDialog.test.tsx", "frontend/src/components/__tests__/PreviewPanel.test.tsx", "frontend/src/components/__tests__/PreviewRenderers.test.tsx", "frontend/src/components/__tests__/QuitConfirmModal.test.tsx", "frontend/src/components/__tests__/RemoteEditor.find.test.tsx", "frontend/src/components/__tests__/RemoteEditor.test.tsx", "frontend/src/components/__tests__/SettingsSheet.desktop.test.tsx", "frontend/src/components/__tests__/SettingsSheet.editorApp.test.tsx", "frontend/src/components/__tests__/SettingsSheet.share.test.tsx", "frontend/src/components/__tests__/SettingsSheet.tailscale-status.test.tsx", "frontend/src/components/__tests__/SftpTab.delete.test.tsx", "frontend/src/components/__tests__/SftpTab.drag.test.tsx", "frontend/src/components/__tests__/TabBar.test.tsx", "frontend/src/components/__tests__/TransferList.test.tsx", "frontend/src/lib/__tests__/previewStore.test.ts", "frontend/src/lib/__tests__/textFind.test.ts", "frontend/src/lib/__tests__/textHistory.test.ts", "frontend/src/lib/fileList.ts", "frontend/src/lib/keptEdits.ts", "frontend/src/lib/previewAssembler.ts", "frontend/src/lib/previewStore.ts", "frontend/src/lib/textFind.ts", "frontend/src/lib/textHistory.ts", "frontend/src/style.css", "frontend/src/wailsjs/go/main/App.d.ts", "frontend/src/wailsjs/go/main/App.js", "frontend/vite.config.ts", "internal/sftptab/answers.go", "internal/sftptab/appcopy.go", "internal/sftptab/appcopy_test.go", "internal/sftptab/delete_test.go", "internal/sftptab/editquestion.go", "internal/sftptab/editquestion_test.go", "internal/sftptab/edits.go", "internal/sftptab/edits_test.go", "internal/sftptab/folder_test.go", "internal/sftptab/kept.go", "internal/sftptab/kept_test.go", "internal/sftptab/last.go", "internal/sftptab/manage.go", "internal/sftptab/names.go", "internal/sftptab/names_test.go", "internal/sftptab/open.go", "internal/sftptab/open_test.go", "internal/sftptab/place.go", "internal/sftptab/remote.go", "internal/sftptab/remote_test.go", "internal/sftptab/tab.go", "internal/sftptab/text.go", "internal/sftptab/text_test.go", "internal/sftptab/transfer.go", "internal/sftptab/transfer_test.go", "internal/sftptab/write.go", "internal/sftptab/write_test.go", "internal/sshconn/catalog.go", "main.go", "navigation_darwin.go", "navigation_darwin.m", "navigation_darwin_test.go", "openwith_darwin.go", "openwith_darwin.m", "openwith_darwin_test.go", "reopen_darwin.go", "reopen_darwin.m", "reopen_darwin_test.go"]
covered_digest: "v4:sha256:35bba2d390ab0c988bd78790ecf07f718f9d32fb7e12fed7b8fc97005ef6c750"
behavior_unverified: 0
overrides_applied: 1
overrides:
  - must_have: "In a real window 1 MB of text can be typed in, searched and undone, each tab for itself, and macOS changes nothing in it (ROADMAP SC3, FILE-04)"
    reason: "Typing slows down beyond 500,000 bytes in WebKit's own text area; larger text opens in the Mac app. The owner accepted 500,000 bytes among ten limits."
    accepted_by: "the owner"
    accepted_at: "2026-12-31"
human_verification:
  - test: "owner-editor (M-287, step 1). Open a text file of one of your servers with Open in {app} in your own editor, save twice, look at its row each time, then at the file with a terminal."
    expected: "Both saves reach the server, and the row says so each time."
    why_human: "The owner's editor and Mac. Waits for the first official v3.0 test build by the owner's decision."
  - test: "owner-server (M-287, step 2). Open a config file that you may only change as a member of a group, and save it."
    expected: "The file still has its group, and the web server or service still reads it."
    why_human: "The owner's servers. Waits for the first official v3.0 test build."
  - test: "owner-iphone (M-287, step 3). With an editor tab open and an SSH tab shared, open the share on the iPhone."
    expected: "The iPhone shows only the shared terminal."
    why_human: "Only a phone-size page in the VM was used. Waits for the first official v3.0 test build."
  - test: "Decide on one reduction the main session made after measuring: an SVG from a server opens as text, without a preview."
    expected: "The owner accepts it, or asks for something else."
    why_human: "It wasn't among the limits he answered on 2026-12-31. 31-UI-SPEC.md foresaw it as a fallback."
  - test: "Review the 45 plan prohibitions (table 'Prohibitions'), all still 'status: unresolved' with no verification tier."
    expected: "The owner accepts or rejects the non-authoritative verdicts."
    why_human: "unverified-prohibition - human review recommended."
  - test: "Accept the PARTIAL row voiceover (M-285): VoiceOver doesn't say Edited and Uploading by itself."
    expected: "The owner accepts it, or asks for a follow-up."
    why_human: "Decision about a known limit. The plan allows PARTIAL here."
---

# Phase 31: Remote File Preview and Editing Verification Report

**Phase Goal:** The user looks at and edits files on a server as if they were local, in the editor they like, with no lost edits and no way for a remote file to run on the Mac.
**Verified:** 2026-12-31T14:55:04Z, at commit 06bd36ac (product code as in 85768d94)
**Status:** human_needed
**Re-verification:** No - initial verification

**Answered since, 2026-12-31:** the owner accepted ten limits, with 500,000 bytes of text, F-1 and F-3 among them, and had three fixed: W3, W6 and the five seconds of typing that a crash could cost (c80b3e99, 8c237f7e, bd8b13c4). What follows is the report on 06bd36ac, with these answers put in where it says so. **The three fixes are newer than the report:** no verifier has looked at their code. They were seen on signed 2.9.33 on 2026-12-31 (evidence/vm-limits.log): eight of nine checks PASS. The ninth, crash-typing-2s, was PARTIAL there in 499,000 bytes and is PASS on signed 2.9.34 the same day: at most 1.6 s of the text in the window at a key every 100 ms, 1.9 s at one every 200 ms, on a Mac still in Low Power Mode. A copy renamed before its first save, a finding on 2.9.33, is fixed in b8fa9867 and PASS on 2.9.34 (renamed-unsaved).

No gap was found. The five success criteria hold in the code, in single tests run at this commit and on signed builds in the VM. What is open needs the owner.

## Goal Achievement

### Observable Truths: roadmap success criteria

| # | Truth | Status | Evidence |
|---|---|---|---|
| 1 | Remote images, PDFs and Markdown in Portty's preview tabs | VERIFIED | `sftptab/open.go`, `App.tsx`, `PreviewPanel.tsx`. `TestOpen_*`, App.sftpFiles and PreviewRenderers vitest pass. vm-previews.log. PNG, JPEG, GIF and WebP; an SVG opens as text (W1). |
| 2 | A remote file in the Mac's default text editor or one chosen in Settings; each save uploads with a visible state; TextEdit, VS Code and vim, two saves each | VERIFIED | `appcopy.go`, `app_editorapp.go`, `openwith_darwin.*`. `TestAppCopy_*`, `TestWatch_*`, `TestEditorApp_*` pass. vm-apps.log: textedit-two, vscode-two, vim-two. vim ran in a terminal on the copy, while TextEdit was the named app. |
| 3 | UTF-8 text in the built-in editor with save and find; line endings kept; warned about unsaved changes on closing the tab, quitting and updating | VERIFIED | `text.go`, `RemoteEditor.tsx`, `textFind.ts`, `app_update.go`. `TestText*`, `TestUpdate_EditsAsk`, RemoteEditor, App.editor and App.edits vitest pass. vm-editor.log, vm-endings.log. |
| 4 | Asked before a changed file is overwritten; permissions and symlink kept; an edit saved while the link is down, or cut off by a quit, is still there and can be uploaded | VERIFIED | `write.go`, `place.go`, `edits.go`, `editquestion.go`, `kept.go`. `TestEditChanged*`, `TestWriteEdit*`, `TestEdits_CrashAnywhere`, `TestEdits_AfterReconnect`, `TestKept_*` pass. vm-saving.log, vm-endings.log. |
| 5 | A remote `.command`, app bundle, or SVG or Markdown with script never runs | VERIFIED | Only one place opens a server's file, and it names the app (below). `TestNavigation_*`, `TestSFTP_AppNeverFromThePage`, `TestOpenWith_*` pass. vm-hostile.log: nothing ran, no request left. |

### Observable Truths: plan must-haves (60)

| Plan | Truths | Verified | Main evidence besides the table above |
|---|---|---|---|
| 31-01 facts, page policy, first preview | 5 | 5 | spike.log (measured before the design was built); policy in `frontend/index.html`, `navigation_darwin.m`; `TestOpen_StopsAtTheLimit` |
| 31-02 all previews | 5 | 5 | `TestOpen_Kinds`, FilePane.open vitest; vm-previews.log: preview-cancel, preview-outlives, preview-refresh |
| 31-03 saving | 6 | 6 | `TestEdits_OnDiskFirst`, `TestEdit_OtherServer`, `TestEdit_KeepsOrStops`; every write goes through `writeOne` |
| 31-04 the editor | 5 | 5 | `TestEdits_Draft`, `TestEdits_ReadOnly`; RemoteEditor and RemoteEditor.find vitest |
| 31-05 questions | 6 | 6 | `TestEditChanged*`, `TestEditInto*`, `TestEditGone*`; EditQuestionDialog vitest |
| 31-06 kept edits | 7 | 7 | `TestKept_*`, `TestDiscard_*`, `TestEnds_KeepEdits`; KeptEditsDialog and App.edits vitest |
| 31-07 Mac editors | 6 | 6 | `TestWatch_*`, `TestAppCopy_*`, `TestAppQuestion_*`. With the limit of W3 |
| 31-08 choice of app, old copies, notices | 6 | 6 | `TestEditorApp_*`, `TestOldCopy_*`, `TestEditNotice*`; vm-apps.log, vm-no-way-in.log |
| 31-09 signed builds, first half | 6 | 4 | "1 MB of text": overridden, the owner accepted 500,000 bytes (W1). "Every finding fixed, accepted by the owner or stopping the phase": holds since he accepted F-1 and F-3. UNCERTAIN: "No guest runs outside a check" (only the logs' on and off times say so) |
| 31-10 signed builds, second half | 8 | 7 | UNCERTAIN: "No guest runs outside a check, and none after this plan", same reason |

**Score:** 62/65 truths verified (0 present, behavior-unverified) and one overridden. It was 61 before the owner's answer. The two uncertain ones are rules for the work, not product behaviour.

### What was asked for in particular

**No path runs a server's file: holds.**
- The one opener is `openIn` (`app_editorapp.go`), used by `openInApp` (`appcopy.go:73`). It hands the copy to a named app through `NSWorkspace`. It never opens a file by its type.
- The copy has mode 0600 and is alone in its folder. The page sends only tab, folder and item numbers, never a path or an app.
- Without the navigation rule no server file opens (`navigationGuarded`).
- The other uses of `open` in the app are for Tailscale, System Settings, share links, updates and web links.
- A `.command` double-clicked in the edits folder didn't run, because it isn't executable. macOS didn't ask (F-3).

**No kept edit is lost silently: holds, but the wording is slightly too strong.** `settle` (`edits.go:1067`) keeps what the server hasn't got, what can't be read and what lies beside a copy. Five removals go around it, not only the one in `takeServers`:

| Where | What it removes | Loss |
|---|---|---|
| `editquestion.go:213` | the edit after Get Server's Version | none: the same text is complete in Downloads by then |
| `editquestion.go:220` | the new edit that nobody waits for any more | none: no app and no user saw it |
| `edits.go:401` | a second new edit of a file that is open already | none: never shown |
| `edits.go:456` | a new edit whose folder couldn't be written | none: never shown |
| `appcopy.go:154` | a new copy when the opening was cancelled | none: no app got it |

**A save keeps mode and link, or stops: holds.** `writeOne` follows the link to the real file, sets mode, owner and group on a part file, reads them back, compares the server's content and only then swaps. If something can't be kept, nothing is written or the user is asked. Writing into the file keeps the same file. A setuid or setgid file is refused there.

**Evidence and summaries: they match.** Every result line of 31-RESULTS.md was compared with its log. One log lacks a step (W5). 70 lines are PASS, one is PARTIAL, three are PENDING.

**TESTING.md: complete.** All 453 paths exist. Each of the phase's 22 new test files has a row, and all 162 Go test names in the rows exist. M-278 to M-287 are in Section 5 with their last run.

### Fixes made after the plans

Each fix is still in the code.

| Fix | Pinned by | Run here |
|---|---|---|
| 81b12238 (Discard Edit keeps other files) | `TestDiscard_KeepsOtherFiles` | pass |
| b17b8348, f3ba2cb2 (tab state, app chooser) | TabBar vitest, `TestEditorApp_Choose` | pass |
| c110e986 (closing at the end of Get Server's Version) | `TestEditChanged_ClosedAtTheEnd` | pass |
| 42f5ab90 (copy on the disk before the app gets it) | `TestAppCopy_OnDiskFirst` | pass |
| cc8b67b4, 1c578ff2, 591ef82a, f939f875 (review's smaller findings) | `TestKept_OpenMyEdit`, `TestOpen_SizeUntrue`, `TestSFTP_KeptEdits`, `TestOldCopy_UploadEmptiedFirst` | pass |
| 7f3d1130 (folder without end, F-2) | `TestRemote_EndlessFolder` | pass |
| 57a6929a, fa597de6, ba37eae0, ef07494c, 53ff867e (the page) | App.editor, App.edits, RemoteEditor, RemoteEditor.find vitest | pass |
| 0fbf1e81 (.shtml, .xhtml, .webarchive not for TextEdit) | `TestAppCopy_TextEditHTML` | pass |
| a3b1b253 (`edits.noindex`, F-9) | none for Spotlight itself | seen on signed 2.9.29 |
| 28862488 (window back after Quit GUI Only) | `TestReopen_Installed`, `_NoTray` | pass; seen on signed 2.9.29 |

### Evidence older than the last change of its code

Last product commit of this phase: 28862488, which is build 2.9.29. None of these breaks a criterion.

| Seen on | What | Does it matter |
|---|---|---|
| 2.9.19 | previews (M-278) | No. Of the preview code only `open.go` changed later (1c578ff2, files whose size the server doesn't tell); its tests pass here. |
| 2.9.21, 2.9.23 | most hostile files (M-279), before the review's fixes | Little. The policy, the navigation rule and the opener are the same, and the endless folder and hostile-in-app were repeated on 2.9.25 and 2.9.29. |
| 2.9.25 to 2.9.28 | saving, Mac editors, endings (M-281 to M-283), before the folder's new name | Little. The change is the name. Kept edits, Get Server's Version and quitting were seen on 2.9.29. |
| never | a build with 32-02's iCloud entitlements | Belongs to phase 32, which checks its first such build. |

### Warnings (none blocks the goal)

| # | Where | Finding |
|---|---|---|
| W1 | `internal/sftptab/text.go:10` | Text over 500,000 bytes is refused with a button for the Mac app; the owner had agreed to 1 MB. An SVG from a server isn't previewed. Both are fallbacks that UI-SPEC foresaw, chosen by the main session. The roadmap names no size. The 500,000 bytes are accepted by the owner, 2026-12-31; the SVG wasn't asked. |
| W2 | `31-RESULTS.md`, voiceover | PARTIAL: Edited and Uploading aren't read out. |
| W3 | `internal/sftptab/appcopy.go:561` | A copy that is renamed or moved in its app is waited for without end. Later saves stay on this Mac, and the row still says "Open in {app}". Nothing is deleted, but the user isn't told. Worth a line in the row. Fixed on 2026-12-31 (c80b3e99), seen on signed 2.9.33. |
| W4 | `openwith_darwin.go:63` | The list of terminals can't know every terminal (F-8). An unknown one that says it edits text would be accepted. The copy still isn't executable. |
| W5 | `evidence/vm-saving.log:126-131` | save-gone: the log shows mode 644 before and 640 after, and doesn't show that the check itself had set 640 in between. The claim "with the mode it had" is right; `TestEditGone` covers it. |
| W6 | server side | A crash in the middle of a save can leave `.name.….portty-part` beside the file. Known, in deferred-items.md. Fixed on 2026-12-31 (bd8b13c4), seen on signed 2.9.33. |
| W7 | deferred-items.md | Small and known: an empty window while the page loads, "Edited" for a moment after an upload, TextEdit hung once in its own save, one unsteady test (MarkdownPreview). |

### Override

The one for W1 is in the frontmatter: 500,000 bytes instead of 1 MB, accepted by the owner on 2026-12-31.

### Required Artifacts and Key Links

| Artifact / link | Status |
|---|---|
| `internal/sftptab/{open,text,edits,write,editquestion,kept,appcopy}.go` | VERIFIED: substantive, bound to the page through `App`, real SFTP and file data |
| `app_edits.go`, `app_editorapp.go`, `openwith_darwin.*`, `navigation_darwin.*` | VERIFIED: used by `main.go` and `app_sftp.go` |
| `RemoteEditor`, `EditQuestionDialog`, `KeptEditsDialog`, `textFind.ts`, `textHistory.ts`, `keptEdits.ts` | VERIFIED: fed by `App` calls and events, no static data |
| The page's policy in `frontend/index.html` | VERIFIED: in the built page and in the signed build (walls-in-build) |

All 26 artifacts of the plans pass the automatic check. For the links it reports two pattern misses, both only about how something is written: `openInAppFunc` is in `app_editorapp.go`, not `app_edits.go`, and `quiet` in `kept.go` is now `lookAtOld` and `onServer`. The function is there in both cases.

### Behavioral Spot-Checks

| Behavior | Result |
|---|---|
| About 125 tests of `internal/sftptab` on opening, saving, questions, kept edits and Mac apps | pass |
| 23 tests of the app (navigation rule, app choice, update, notices, reopening) | pass |
| 12 vitest files of this phase, 467 tests | pass |
| `check-traceability-paths.sh`, `check-brand.sh`, `check-share-removal.sh` | pass |

Run without the race detector. Probe execution: none declared. Full suites were not repeated here; the main session reports them as passed on 85768d94, and only documents changed since.

### Requirements Coverage

| Requirement | Marked | Assessment |
|---|---|---|
| FILE-01 | Complete | Satisfied; SVG as text (W1) |
| FILE-02, FILE-03 | Complete | Satisfied; FILE-03 with W3 |
| FILE-04 | Complete | Satisfied up to 500,000 bytes (W1) |
| FILE-05, FILE-06 | Complete | Satisfied, with the limits the owner accepted on 2026-12-31 |
| FILE-07 | Complete | Satisfied |

No orphaned requirement. The phase's box in ROADMAP.md is still open, as expected before this report.

### Deferred items

None in `deferred-items.md` breaks a success criterion. No open point is moved to a later phase as a gap.

### Anti-Patterns Found

No TBD, FIXME, XXX, TODO or HACK in the phase's product files, no stub, no skipped test.

### Prohibitions (judgment tier, NON-AUTHORITATIVE, unverified-prohibition - human review recommended)

| Plan | Prohibitions | Verdict from reading the code and logs |
|---|---|---|
| 31-01 (5) | no server byte in the page before the policy and the rule; no preview written to this Mac; none to daemon, relay or viewers; no hostile file on this Mac; no idle guest | Holds; the last two rest on the logs. WebKit's own button writes a PDF (F-1), Portty doesn't. |
| 31-02 (3) | preview pipeline not loosened; no pixels decoded in Go; no tab for an incomplete file | Holds |
| 31-03 (6) | on disk before the first byte; no open for writing elsewhere; nothing over an unknown change; no other server; no silent change of owner or bits; no temporary folder, no names in logs | Holds |
| 31-04 (3) | no change of text by find, tabs or a save; no extra editor features or package; no other way to write a read-only file | Holds; no new package in go.mod or package.json |
| 31-05 (4) | Return and Esc never write; no dropping before the copy in Downloads is complete; no answer for other content; no upload by itself except after Reconnect | Holds |
| 31-06 (4) | no removal by age, closed tab or bad record; no connection after a start; no second dialog; no delay of a logout | Holds |
| 31-07 (5) | no opening by type; no executable copy; no path from the page; no copy deleted unasked; no app started by a test | Holds |
| 31-08 (4) | no terminal; no removal of a changed copy; no names in notices or logs; the choice only on this Mac | Holds, but for unknown terminals (W4) |
| 31-09 (5) | nothing on this Mac; no password in a macOS dialog; no secret or path in the repository; no idle guest; no PASS for a partial check | Rests on the logs. The owner typed the one password himself. No key, address or home path of the owner found in the evidence. |
| 31-10 (6) | the same; nothing on the owner's Macs; no requirement closed on a partial check | Same. The checks named for each requirement are all PASS. |

### Not verified

- The owner's editor, servers and iPhone, and a second real Mac.
- Servers other than macOS's own sshd and the invented ones of the tests.
- Macs older than macOS 27.3, and typing speed on a real Mac.
- A full disk on this Mac and an update that fails while it installs, on a signed build.

### Gaps Summary

None. The phase can be closed once the owner's items above are done or accepted; M-287 is open.

---

_Verified: 2026-12-31T14:55:04Z_
_Verifier: Claude (gsd-verifier)_
