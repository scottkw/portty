---
phase: 30-sftp-browser-and-transfers
plan: 01
subsystem: sftp
tags: [sftp, file-list, keyboard, voiceover, wails, react, go]

requires:
  - phase: 28-ssh-terminal
    provides: "The Connections group, saved connections, config hosts, and the refusals of an SSH connect"
  - phase: 29-reconnect-and-saved-credentials
    provides: "The confirm for a missing key, the outdated-service sheet"
provides:
  - "30-RESULTS.md: six facts about a real WKWebView, all PASS"
  - "internal/sftptab: Tabs, Tab, the side interface, folders and items by ID, problems as codes, last folders"
  - "Bindings OpenSFTPTab, CloseSFTPTab, OpenSFTPFolder, SFTPLinkTargets, CopySFTPPaths"
  - "SftpTab and FilePane, with the left pane finished for browsing"
  - "TESTING.md category BT with M-267 and M-268"
affects: [30-02, 30-03, 30-04, 30-05, 30-06, 30-07, 30-08, 31, 32]

actuals:
  tokens: 53827
  tasks: 3
  commits: 5
commits: 5
plan_head_before: 1bf94d589605c8505e8ea63936d2c652300722a8
plan_head_after: 40202f8f821ef08180a0190b84b2e4de3854207b

tech-stack:
  added: []
  patterns:
    - "The page holds item IDs; the raw names stay in Go and are never taken from the page"
    - "One goroutine per folder read, which the pane can abandon; only the newest call of a pane is answered"
    - "A list prevents only the keys it knows, so the menu bar keeps the others"

key-files:
  created:
    - internal/sftptab/tab.go
    - internal/sftptab/local.go
    - internal/sftptab/names.go
    - internal/sftptab/last.go
    - app_sftp.go
    - frontend/src/components/SftpTab.tsx
    - frontend/src/components/FilePane.tsx
    - frontend/src/lib/fileList.ts
    - frontend/src/lib/formatSize.ts
  modified:
    - frontend/src/App.tsx
    - frontend/src/components/TabBar.tsx
    - frontend/src/components/ConnectionsGroup.tsx
    - frontend/src/components/Sidebar.tsx
    - frontend/src/style.css
    - app.go
    - app_ssh.go
    - TESTING.md

key-decisions:
  - "All six WebKit facts passed, so no fallback of UI-SPEC is in use"
  - "The side interface has what this Mac and a server both need (home, join, parent, stat, lstat, readlink, list); 30-02 adds the server behind it"
  - "Letting go of a slow folder reads the shown one again quietly, so the app drops the stuck read too"
  - "A restart of the background service keeps the open SFTP tabs, since they do not belong to it"

patterns-established:
  - "A pane names a folder by ID plus one step (typed path, up, or an item), never by a name from the page"

requirements-completed: []  # CONN-02, SFTP-01, SFTP-02, SFTP-11 and SFTP-13 stay open until 30-08, as the plan says

coverage:
  - id: D1
    description: "Six facts about keys, drops, drags, 10,000 rows and VoiceOver in a real WKWebView"
    verification:
      - kind: manual_procedural
        ref: "30-RESULTS.md, evidence/spike.log"
        status: pass
    human_judgment: false
  - id: D2
    description: "Open SFTP on a saved connection or config host opens or finds a tab that lists this Mac's home folder"
    requirement: "CONN-02"
    verification:
      - kind: integration
        ref: "app_sftp_test.go, frontend/src/components/__tests__/App.sftp.test.tsx"
        status: pass
    human_judgment: true
    rationale: "Not run in the real app yet (M-267, in 30-08)"
  - id: D3
    description: "The left pane browses, sorts, selects and answers the keyboard, menus and VoiceOver's roles"
    requirement: "SFTP-02"
    verification:
      - kind: unit
        ref: "internal/sftptab/tab_test.go, FilePane.test.tsx, fileList.test.ts"
        status: pass
    human_judgment: true
    rationale: "Look, speech and macOS's folder questions need a signed build (M-267, M-268)"
  - id: D4
    description: "Nothing of SFTP is reachable from the service, the relay, the share server or web mode"
    requirement: "SFTP-13"
    verification:
      - kind: integration
        ref: "TestSFTP_NotInTheService, the two files_removed_test.go, the web-mode test in App.sftp.test.tsx"
        status: pass
    human_judgment: false

duration: 66min
completed: 2026-12-29
status: complete
---

# Phase 30 Plan 01: SFTP Tab with This Mac's Pane Summary

**Open SFTP opens a two-pane tab whose left side browses this Mac like a Mac file list, on six facts measured in a real WKWebView. The right side says only "Not connected." until 30-02.**

## Commits

| Task | Commit | What |
|------|--------|------|
| 1 | `6163ba7c` | the six facts and their evidence |
| 2, tests | `0712b8c2` | failing tests from the menu item to the home folder |
| 2 | `bf7ce0d6` | the tab, its bindings and the first listing |
| 3, tests | `e6aba31f` | failing tests for browsing, selecting and keys |
| 3 | `40202f8f` | the finished left pane, TESTING.md |

## Verification

- Go, all packages except `internal/desktop` (as the plan's command says), with `-race -short`: pass.
- Frontend: 169 files, 3189 tests, and the build: pass.
- The five tests Task 3 names ran and passed. Traceability and brand gates: clean.
- **`tests/check-share-removal.sh` fails** on two lines of `internal/sshconn`. They are from `b45d70dd` (Phase 28), before this plan, and no file of this plan is in its findings. So Task 3's last verify command does not pass. See `deferred-items.md`.
- Extra: the page in headless Chromium with a fake bridge, 800 x 600 in Light and 1500 x 800 in Dark. The layout, the columns, the end of a long path and the End key were right. Chromium isn't the app's WebKit.

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 1 - Bug] The pane stayed empty when React mounted it twice**
- **Found during:** Task 3, in the browser check. React does this in development builds only.
- **Fix:** the cleanup also clears the running read. A test mounts the pane in StrictMode.
- **Commit:** `40202f8f`

**2. [Rule 1 - Bug] A long path showed its start after leaving the field**
- **Found during:** Task 3, in the browser check.
- **Fix:** entering the field always counts as editing, so leaving it scrolls back to the end. No unit test: jsdom has no layout. M-267 checks it.
- **Commit:** `40202f8f`

**3. [Rule 1 - Bug] Esc didn't let go of a Refresh that hangs**
- **Found during:** Task 3, reading the code again. A test failed first.
- **Commit:** `40202f8f`

**4. [Rule 3 - Blocking] Existing tests pinned the old menu and exact lines of App.tsx**
- App.nav, App.test and Sidebar.connections now expect Open SFTP and the restored tab list with SFTP tabs kept.
- **Commit:** `bf7ce0d6`

### Choices UI-SPEC does not cover

- Two texts are new: "Couldn't copy the path: {reason}." (and "paths"), and the reason "a name in it has characters that can't be shown".
- An unknown time shows a dash. An item macOS names but can't describe is still listed.
- A right-click in the path field keeps the text field's own menu. A right-click on free space clears the selection.
- Up while a folder is being opened cancels that. ← and → do nothing until the right list exists (30-02).
- The preview panel now says "500 bytes" where it said "1 KB", because it shares `formatSize`.
- `OpenSFTPTab` also returns `detail`, which the text for a missing key file needs.

## Known Stubs

| File | What | Resolved by |
|------|------|-------------|
| frontend/src/components/SftpTab.tsx | the right pane shows only "Not connected." | 30-02 |

## Not proven

- Nothing of the tab has run in the real app. Look, VoiceOver on this list, macOS's folder questions and 12,000 items on a signed build are M-267 and M-268, in 30-08.
- Home, End, Page Up and Page Down in the real web view.
- A read that macOS never answers keeps its goroutine and thread until it does. The pane goes on without it.

## Self-Check: PASSED

The named files exist and the five commits are on the branch. The one failing gate is listed under Verification.
