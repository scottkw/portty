---
phase: 31-remote-file-preview-and-editing
plan: 08
subsystem: sftp
tags: [settings, macos-apps, notifications, crash-recovery, dialogs]

requires:
  - phase: 31-06
    provides: "The list of edits, Upload, Discard, Open My Edit; EditCounts and the lines about edits"
  - phase: 31-07
    provides: "MacApp, OpenIn and launch; the watcher of the copies; Stop Uploading; Opened.Closed"
provides:
  - "App for server files in Settings: the Mac's default for text or one chosen app, never a terminal"
  - "openIn: the look at the app before every file it gets"
  - "Tabs.OldCopies and RemoveCopies, and the line with Remove Copies in Settings"
  - "Open My Edit for an edit that a Mac app left, also by another connection to the same server"
  - "Tabs.Notice and App.noticeEdit: a notification for a failure or a question while Portty isn't in front"
  - "EditCounts.InApps and App, and the lines about files in Mac apps before a tab, Portty or an update ends"
affects: [31-09, 31-10]

actuals:
  tokens: 45059
  tasks: 3
  commits: 10
commits: 10
plan_head_before: f24706467f9c34b2f877ac6eb22458240109d14a
plan_head_after: 1d7e83cf0a9f0f4fcc111899771af0bbef27500a

tech-stack:
  added: []
  patterns:
    - "What an app edits is read from its own Info.plist and nothing else, so tests use invented bundles"
    - "An old copy is a list of its own: nobody walks the disk after the start"
    - "A state that the user should hear of is marked where it is set, and told once, after the page has it"

key-files:
  created:
    - app_editorapp.go
    - app_editorapp_test.go
    - frontend/src/components/__tests__/SettingsSheet.editorApp.test.tsx
  modified:
    - openwith_darwin.go
    - openwith_darwin.m
    - app_edits.go
    - app_sftp.go
    - app_update.go
    - internal/sftptab/appcopy.go
    - internal/sftptab/editquestion.go
    - internal/sftptab/edits.go
    - internal/sftptab/kept.go
    - internal/sftptab/open.go
    - internal/sftptab/tab.go
    - frontend/src/App.tsx
    - frontend/src/components/SettingsSheet.tsx
    - frontend/src/components/FilePane.tsx
    - frontend/src/lib/keptEdits.ts
    - TESTING.md

key-decisions:
  - "The role Editor for plain text decides, and a fixed list of terminals is refused whatever it claims: Warp does claim it"
  - "Remove Copies leaves a copy that has another file beside it: Save As in an app offers that folder"
  - "A missing old copy is neither an edit nor counted, since an app can be in the middle of a save"
  - "An edit's folder loses its record last, so what can't be removed keeps its name and can be tried again"

requirements-completed: []

coverage:
  - id: D1
    description: "Texts of servers open in the Mac's default for text or in one app chosen in Settings, never in a terminal, and in no other app when that one is gone"
    requirement: "FILE-02"
    verification:
      - kind: unit
        ref: "app_editorapp_test.go#TestEditorApp_Kinds, #TestEditorApp_Default, #TestEditorApp_Choose, #TestEditorApp_Missing, #TestEditorApp_File; SettingsSheet.editorApp.test.tsx; FilePane.open.test.tsx"
        status: pass
      - kind: manual_procedural
        ref: "The real panel and real apps, M-284 steps 1 to 4 (31-10)"
        status: unknown
    human_judgment: false
  - id: D2
    description: "A copy that changed while nobody watched it is an edit again, and going on with it uploads as ever"
    requirement: "FILE-06"
    verification:
      - kind: unit
        ref: "kept_test.go#TestOldCopy_Found, #TestOldCopy_New, #TestOldCopy_OpenMyEdit, #TestOldCopy_OpenMyEditNot, #TestOldCopy_Missing; App.edits.test.tsx"
        status: pass
      - kind: manual_procedural
        ref: "M-284 step 8 (31-10)"
        status: unknown
    human_judgment: false
  - id: D3
    description: "Unchanged copies are counted in Settings and go only on request; watched, changed and unreadable ones stay"
    requirement: "FILE-06"
    verification:
      - kind: unit
        ref: "kept_test.go#TestOldCopy_Remove, #TestOldCopy_RemoveFails; app_editorapp_test.go#TestEditorApp_Copies; SettingsSheet.editorApp.test.tsx"
        status: pass
      - kind: manual_procedural
        ref: "M-284 step 9 (31-10)"
        status: unknown
    human_judgment: false
  - id: D4
    description: "A failure or a question while Portty isn't in front is a notification that names the file alone, and a click only shows Portty"
    requirement: "FILE-03"
    verification:
      - kind: unit
        ref: "app_edits_test.go#TestEditNotice; kept_test.go#TestNotice_Once"
        status: pass
      - kind: manual_procedural
        ref: "Real notifications, M-284 steps 5 to 7 (31-10)"
        status: unknown
    human_judgment: false
  - id: D5
    description: "Closing an SFTP tab, quitting and updating say which files are open in Mac apps"
    requirement: "FILE-03"
    verification:
      - kind: unit
        ref: "kept_test.go#TestEditCounts_InApps; app_update_test.go#TestUpdate_AppsAsk, #TestEditLines; App.edits.test.tsx; QuitConfirmModal.test.tsx"
        status: pass
      - kind: manual_procedural
        ref: "M-284 steps 7, 8 and 10 (31-10)"
        status: unknown
    human_judgment: false

duration: several sessions, not measured
completed: 2026-12-30
status: complete
---

# Phase 31 Plan 08: The App for Server Files, Old Copies and Notifications Summary

**The user chooses in Settings which app opens a server's text, old copies are found when they changed and go only on request, and a failed upload is said while the user looks at another app.** No real app, panel or notification was used for this: that is M-284 in the VM (31-10).

## What works now

- **Settings, General, App for server files:** the Mac's default, or one app that the user picks in the Mac's own panel. A terminal, a viewer and an app that doesn't edit text are refused. If the app is gone, a message with **Settings…** says so, and nothing else opens.
- **Changed copies come back:** at the start, when an SFTP tab to that server opens, and when the file is opened. **Open My Edit** opens the same copy in the app, and the next save is uploaded.
- **Remove Copies…** in Settings, with the number of unchanged copies and their size.
- **A notification** when an upload failed or needs an answer and Portty isn't in front. It names the file and nothing else.
- **Closing an SFTP tab, quitting and updating** say how many files are open in other apps.
- **Upload** of an edit whose copy can't be read says why in the list. It did nothing visible before.

## Task Commits

1. **Task 1: the choice of the app** - `6cee7dfa`, `0f32bde9` (test), `dc34d713`, `c4ee4f58` (feat), `9165db10` (notes)
2. **Task 2: old copies** - `b565c437` (feat, with its tests), `acd8a818` (fix: a copy with a file beside it stays)
3. **Task 3: notifications, files in other apps** - `818f1079` (feat, with its tests), `126c0fc3` (a test's timing), `1d7e83cf` (TESTING.md)

## Checks

On the code of `126c0fc3`, Go 1.26.11. GitHub's Build doesn't run for this branch, so these are the only results.

| Check | Result |
|-------|--------|
| The twelve tests that the plan names, and six more of this plan, three times with -race | 54 of 54 passed |
| Go with -race -short, without internal/desktop and internal/daemon, beside vitest and the page's build | all 17 packages with tests passed (eleven from Go's cache: nothing they depend on changed) |
| internal/daemon alone, -race -short, no cache | passed (274 s) |
| internal/desktop | left out of the last run, as the plan says. A run before it had it in by a mistake in my filter: passed (207 s). It uses invented pictures and 127.0.0.1, and nothing in it changed |
| vitest | 189 files, 3,911 tests: the last run all passed; the one before it had one failure, see below |
| tsc and the page's build; go build, go vet, gofmt | clean |
| Share removal, brand and traceability gates | clean at each commit |

## Ways Remove Copies could take something wrong

It removes a copy only when nobody watches it, its content was on the server when it was compared last, it is the only file in its folder, and it reads the same again right before.

1. **A copy that is still open in an app.** What the app saves later has no file any more, or a file that nobody knows. The question says so; Portty can't see it.
2. **A save in the moment between the last look and the removal.** The look is right before it, without a wait between them.
3. **An app that empties the file first,** when the server's file was empty when it was opened: in the middle of such a save the copy looks unchanged.
4. **The server's file is gone or changed since.** "Unchanged" means as the server had it at the last upload or opening. Portty doesn't ask the server again, so the copy can be the last one of that text.

Not taken: a watched, changed, unreadable or missing copy, one with another file beside it, and whatever a link leads to. **Discard Edit** is older and doesn't look for a file beside the copy: that one goes with the edit.

## Ways an app could pass the check and run what it opens

1. **A terminal, or another app that runs files, that says it edits plain text and isn't in the list.** The list names Terminal, iTerm2, Ghostty, kitty, WezTerm, Alacritty, Warp, Hyper, Tabby and Portty, with their other builds. Rio, Wave and others aren't in it. The copy can't be executed as it is, so an app would have to hand it to a shell.
2. **An app at the chosen path with the same bundle ID.** The signature isn't checked. Who can put it there has the user's rights already.
3. **An app that is exchanged between the look and macOS opening it.** That is a moment.
4. **An editor that runs things by itself,** as VS Code does with tasks in a folder that the user trusts.
5. **An `Info-macos.plist`** in a bundle can say something else to macOS than the `Info.plist` that Portty reads.

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 2 - Missing] Remove Copies would have taken a file that the user saved beside a copy**
- **Found during:** a look at what lies in a copy's folder, before the last run. Save As in an app offers that folder.
- **Fix:** a copy with another file beside it isn't counted and stays.
- **Commit:** `acd8a818`

**2. [Rule 1 - Bug] An edit's folder that could only be removed in part became an edit without a name**
- **Found during:** `TestEditorApp_Copies`. The record went first, so nobody knew whose the rest was.
- **Fix:** the copy goes first and the record last.
- **Commit:** `b565c437`

**3. [Rule 1 - Bug] Of two edits of one file, Open My Edit said "there are several" or "open in {app}", by chance**
- **Found during:** `TestOldCopy_OpenMyEditNot`, in the second of three runs.
- **Commit:** `b565c437`

### Added by the review, as asked

- **Upload** of an app's edit whose copy can't be read: `TestOldCopy_UploadUnreadable`.
- App.editor.test.tsx, "says what becomes of them: not uploaded": time stands still in that block now, so no safety copy comes in between. deferred-items.md has it as fixed.
- App.connections.test.tsx, "says which key file is missing": it has no timer and waits for nothing but the page's own steps, so no cause but load was found. Left as it is.

### Different from the plan's text

- The tests of Tasks 2 and 3 were written beside the code and committed with it. Only Task 1's were seen to fail before their code was there.
- An old copy that is missing isn't an edit: an app can be in the middle of a save. It is looked at again at the next moment.
- After **Open My Edit** the row says **Not uploaded: you haven't uploaded it yet**.
- If the app doesn't open for **Open My Edit**, the edit stays as it was, in the list.
- The quit and update questions say "in other apps" also when it is one app, as UI-SPEC has it. Closing a tab names the app.
- When Go doesn't answer the question about a tab or quitting, the page counts the files in Mac apps itself.
- The last test's old expectation of 31-07, a message when the app is asked for a file that has an edit from it, is the question of UI-SPEC section 8 now.
- UI-SPEC has the texts that were added, in sections 5 and 9.
- Task 1: 31-08-TASK1-NOTES.md.

## Failed once, passed later

- **MarkdownPreview.test.tsx, "autoFocus focuses the article once rendered"**: failed in the full run beside the Go tests, passed in the next. The test waits for the article, and the focus comes in an effect after that. From an earlier phase and not touched here; in deferred-items.md.

## Unproven

- The Mac's panel with the filter for apps, the look of the rows, and every real app: M-284 steps 1 to 4.
- Real notifications, and whether macOS counts Portty as in front as the code does: M-284 steps 5 to 7.
- What TextEdit does with a copy that Remove Copies took while it was open: not asked anywhere, the question warns of it.

## For 31-09 and 31-10

- 31-09: hostile files in the chosen app too (M-279 step 4): a `.command` and a `.sh` file with VS Code as the choice.
- 31-10: M-284 whole. Look closest at step 2 (Terminal and Script Editor refused by the real panel), step 5 (one notification, no path, a click changes nothing), step 8 (Open My Edit after a restart) and step 9 (Remove Copies with a changed copy, a watched one, and one with a new file beside it).
- FILE-01 to FILE-07 stay open until 31-10.

## Next

31-09: previews, the editor and hostile files on a signed build in the VM, and the security review.

## Self-Check: PASSED
