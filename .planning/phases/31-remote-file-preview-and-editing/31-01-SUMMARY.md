---
phase: 31-remote-file-preview-and-editing
plan: 01
subsystem: sftp
tags: [sftp, preview, csp, webkit, navigation, vm, spike]

requires:
  - phase: 30-09
    provides: "SFTP tabs with IDs instead of paths, the server's identity (CR-02), the guest with its servers"
  - phase: 11
    provides: "Preview store and renderers, previewfile.MIME"
provides:
  - "31-RESULTS.md: sixteen measured facts, each with the design that follows"
  - "A script policy for the app's page, and a rule that keeps the window on Portty's own page"
  - "OpenSFTPFile and Tab.Open: a file of the server in memory, by two IDs, 20 MB at most"
  - "PNG, JPEG, GIF and WebP of a server open in a preview tab with a double-click"
affects: [31-02, 31-03, 31-04, 31-07, 31-08, 31-09, 31-10]

actuals:
  tokens: 37402
  tasks: 3
  commits: 5
commits: 5
plan_head_before: 3d765e1e76eac2edd71d53684f672895d9c65a92
plan_head_after: a601a019f868324854e906360e130a370346fb9d

tech-stack:
  added: []
  patterns:
    - "A missing delegate method is added to Wails' own class before the web view exists; a test reads Wails' source and fails when Wails brings its own"
    - "Nothing of a server reaches the page while navigationGuarded is false"
    - "What arrives is counted, not the size a server says"

key-files:
  created:
    - .planning/phases/31-remote-file-preview-and-editing/31-RESULTS.md
    - .planning/phases/31-remote-file-preview-and-editing/evidence/spike.log
    - navigation_darwin.go
    - navigation_darwin.m
    - navigation_darwin_test.go
    - internal/sftptab/open.go
    - internal/sftptab/open_test.go
    - frontend/src/components/__tests__/App.sftpFiles.test.tsx
  modified:
    - frontend/index.html
    - frontend/vite.config.ts
    - main.go
    - app_sftp.go
    - frontend/src/App.tsx
    - frontend/src/components/FilePane.tsx
    - frontend/src/components/SftpTab.tsx
    - TESTING.md

key-decisions:
  - "Text opens up to 500,000 bytes instead of 1 MB: typing at 1 MB is too slow in the VM (fact big-text)"
  - "No preview for SVG from a server: a 1.6 KB file stopped the window for 72 s (fact image-bomb); it opens as text"
  - "Pixel limit 100 million; a JPEG whose last frame header is larger is refused (31-02)"
  - "Own undo history for each text area (31-04), and no mark of a download on working copies (31-07)"
  - "No file of a server opens while the navigation rule isn't installed"

requirements-completed: []

coverage:
  - id: D1
    description: "Sixteen facts about WebKit, Mac editors and sshd, each with a result, evidence and a design"
    requirement: "FILE-07"
    verification:
      - kind: manual_procedural
        ref: "31-RESULTS.md, evidence/spike.log"
        status: pass
    human_judgment: true
    rationale: "Four facts failed and change what the owner accepted: text up to 1 MB, and previews of SVG"
  - id: D2
    description: "The page runs only Portty's scripts, and the window stays on Portty's page"
    requirement: "FILE-07"
    verification:
      - kind: unit
        ref: "navigation_darwin_test.go, PreviewRenderers.test.tsx"
        status: pass
      - kind: manual_procedural
        ref: "M-279 on a signed build (31-09)"
        status: unknown
    human_judgment: false
  - id: D3
    description: "A picture on the server opens in a preview tab, and closing it goes back to the list"
    requirement: "FILE-01"
    verification:
      - kind: unit
        ref: "internal/sftptab/open_test.go, app_sftp_test.go#TestSFTP_OpenFile, App.sftpFiles.test.tsx"
        status: pass
    human_judgment: false

duration: 76min
completed: 2026-12-30
status: complete
---

# Phase 31 Plan 01: Measured Facts, Two Walls and the First Picture Summary

**Sixteen facts measured in the VM, a script policy and a navigation rule around the app's page, and a server's picture that opens in a preview tab from memory alone.**

## Performance

- **Duration:** about 76 min (04:06 to 05:22)
- **Tasks:** 3 of 3
- **Files:** 26

## What works now

- A double-click on a PNG, JPEG, GIF or WebP in the right pane opens it beside its SFTP tab. A link to a picture works too. Closing the preview goes back to the list.
- Foreign script doesn't run in the app's page, and no link, refresh, form or PDF leads the window elsewhere.
- Any other file is still only selected, without a message. The sentences come with 31-02.

## Facts

Twelve passed, four failed. Each failed one has its fallback, and none of them stops the phase.

| Fact | Result | What follows |
|------|--------|--------------|
| undo | FAIL | macOS keeps one undo list for the window. Own history for each text area (31-04), measured and working |
| big-text | FAIL | At 1 MB a key takes 85 ms near the end (bound 50). Limit 500,000 bytes, where it is 48 ms (31-02, 31-03) |
| image-bomb | FAIL, for SVG only | A 1.6 KB SVG stopped the window for 72 s and took 12 GB. SVG opens as text. PNG, JPEG and GIF: 100 million pixels |
| quarantine-open | FAIL, for `.command` | With the mark of a download macOS refuses it in every app. Copies get no mark and no execute permission (31-07) |

Passed: undo-keeps, find-copy, substitutions, pdf-leads-away, page-policy, page-policy-without, nav-guard, nav-guard-without, bridge, app-saves (`textedit-html=rewrites`), app-kinds, write-check. Numbers and designs are in 31-RESULTS.md.

## Task Commits

1. **Task 1: facts app in the VM** - `fbba5847` (docs)
2. **Task 2: the page's walls** - `ed347ff4` (test), `2dcd8a64` (feat)
3. **Task 3: a picture opens** - `98a8d11c` (test), `a601a019` (feat)

## Decisions Made

- **Whose key:** SHA-256 over `remote.identity` and the file's real path. A link, a second tab and a folder reached by a link give the same key; another server gives another one.
- **A link in the right pane** opens as before first. Only when that shows a file is it read, so links to folders and broken links behave as in Phase 30.
- **Reading** goes through `serverFile.WriteTo` with `counted`, the present form of Phase 30's code, not the plan's older quote of `fill`.

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 3 - Blocking] homeScreen.test.ts pinned the old policy**
- **Found during:** Task 2
- **Fix:** It now checks the new policy's beginning and end; the whole text is pinned in PreviewRenderers.test.tsx
- **Commit:** `2dcd8a64`

**2. [Rule 3 - Blocking] A test binary has no Wails window class**
- **Found during:** Task 2
- **Fix:** TestNavigation_Installed reads Wails' own source for the class and the missing method, and installs the rule on a stand-in class
- **Commit:** `ed347ff4`

**3. [Rule 1 - Bug] The dependency check downloaded modules into a test's folder**
- **Found during:** Task 3
- **Issue:** `go list` in `internal/sftptab` runs with a scratch home, so one run fetched Go modules from the network into the temporary folder
- **Fix:** Removed from TestOpen_NothingOnTheMac, and the folder deleted. The same check is TestSFTP_NotInTheService in the app's package, and it passes
- **Commit:** `a601a019`

### Different from the plan's text

- `Problem` also has the code `too_large`, with the size. The page says nothing for it until 31-02.
- TestOpen_OKForAnAnswer: opening never sends STAT, so for STAT the test checks that. The other five each give a problem.
- TestOpen_ClosingEndsIt is new: a read that hangs ends when the tab closes.
- FilePane.test.tsx, SftpTab.delete.test.tsx and SftpTab.drag.test.tsx got the new prop.

## Unproven

- Both walls and the preview in a signed Portty: M-279 and M-278, in 31-09. The same rule and policy were measured in the throwaway app only.
- `domReady` closes all SFTP tabs after each finished load of the page. A refused navigation should not count as one. That follows from how WebKit reports loads and wasn't measured; M-279 has a step for it.
- `wails dev` with the new policy wasn't started.
- Until 31-02 a picture has no pixel limit, so this state must not be released.
- Everything under "Unproven" in 31-RESULTS.md: older macOS, a real Mac's typing speed, WebP bombs, other editors and terminals.

## What the guest keeps

VS Code (signature and notarization checked before its first start, nothing accepted) with telemetry and updates off, and `~/p31`, both for 31-09 and 31-10. Its scroll bar setting was removed after the check; what it was before wasn't written down.

## Next

31-02 reads the pixel limit, the SVG result and the text limit from 31-RESULTS.md.

## Self-Check: PASSED
