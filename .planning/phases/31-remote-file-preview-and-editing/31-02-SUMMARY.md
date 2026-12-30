---
phase: 31-remote-file-preview-and-editing
plan: 02
subsystem: sftp
tags: [sftp, preview, limits, progress, webkit]

requires:
  - phase: 31-01
    provides: "Tab.Open, the page's walls, the measured limits in 31-RESULTS.md"
  - phase: 30
    provides: "Panes, their messages and keys, the state event at 500 ms"
provides:
  - "The kind of a server's file by its content, with a reason code for each refusal"
  - "readText: whether the editor can keep these bytes, and which line endings and mark they have"
  - "Pixel limit of 100 million for PNG, JPEG, GIF and WebP, read without decoding"
  - "Progress and Cancel Opening; Open in the menu, by double-click, Cmd-O, Cmd-Down and Space"
  - "One preview for one file of a server, which outlives the link, its SFTP tab and a restart of the service"
affects: [31-03, 31-04, 31-07, 31-09, 31-10]

actuals:
  tokens: 33148
  tasks: 3
  commits: 4
commits: 4
plan_head_before: 609ea2ca27e9e7000dd4224ee03c2bf8ebb86de5
plan_head_after: 91db51031c2dcfebd2cb2e67b548144c14753cd6

tech-stack:
  added: []
  patterns:
    - "Go sends a code, a name and a size; every sentence stands in fileProblem in FilePane.tsx"
    - "ofServer(entry) tells a preview of a server's file by its owner's ID"

key-files:
  created:
    - internal/sftptab/text.go
    - internal/sftptab/text_test.go
    - frontend/src/components/__tests__/FilePane.open.test.tsx
  modified:
    - internal/sftptab/open.go
    - internal/sftptab/open_test.go
    - internal/sftptab/tab.go
    - internal/sftptab/transfer.go
    - app_sftp.go
    - app_sftp_test.go
    - frontend/src/App.tsx
    - frontend/src/components/FilePane.tsx
    - frontend/src/components/SftpTab.tsx
    - frontend/src/components/PreviewPanel.tsx
    - frontend/src/lib/previewStore.ts
    - frontend/src/style.css
    - TESTING.md

key-decisions:
  - "SVG from a server is text for Go, and the page refuses it as a picture too"
  - "The size of a JPEG is read by a walk over all its frame headers, not by image.DecodeConfig, which sees only the first"
  - "A refresh reuses the preview's first owner, so all SFTP tabs of a server share one preview per file"
  - "Text opens nothing and says nothing until its editor comes with 31-03"

requirements-completed: []

coverage:
  - id: D1
    description: "Go says for every file what it is, or why it can't be opened"
    requirement: "FILE-01"
    verification:
      - kind: unit
        ref: "internal/sftptab/open_test.go, internal/sftptab/text_test.go (with FuzzText)"
        status: pass
    human_judgment: false
  - id: D2
    description: "A picture over 100 million pixels, or one that hides its size, isn't drawn"
    requirement: "FILE-07"
    verification:
      - kind: unit
        ref: "internal/sftptab/open_test.go#TestOpen_Pixels, #TestOpen_TwoFrames"
        status: pass
      - kind: manual_procedural
        ref: "M-279 on a signed build (31-09)"
        status: unknown
    human_judgment: false
  - id: D3
    description: "Every file answers Open with its preview or with a sentence; progress and Cancel"
    requirement: "FILE-01"
    verification:
      - kind: unit
        ref: "FilePane.open.test.tsx, App.sftpFiles.test.tsx"
        status: pass
      - kind: manual_procedural
        ref: "M-278 on a signed build (31-09)"
        status: unknown
    human_judgment: false
  - id: D4
    description: "Refresh, one preview per file, and previews that outlive link, tab and service"
    requirement: "FILE-01"
    verification:
      - kind: unit
        ref: "App.sftpFiles.test.tsx, previewStore.test.ts, PreviewPanel.test.tsx"
        status: pass
    human_judgment: false

duration: 18min
completed: 2026-12-30
status: complete
---

# Phase 31 Plan 02: Every Preview From a Server, With Limits, Progress and Reasons Summary

**A file on the server now opens as picture, PDF or Markdown by its content, or says in one sentence why it can't; huge pictures are refused before anything draws them.**

## Performance

- **Duration:** 18min
- **Tasks:** 3 of 3

## What works now

- PNG, JPEG, GIF, WebP, PDF and Markdown open with a double-click, **Open** in the menu, ⌘O, ⌘↓ or Space.
- Every other file but text says why it doesn't open: too large, too many pixels, not UTF-8, mixed line endings, a very long line, unknown content, a pipe, no permission.
- A slow file shows **Opening “name”, 3.2 MB of 12.4 MB** after 300 ms. **Cancel Opening** or Esc stops it, and no tab opens.
- Opening a file again refreshes its one preview, also from a second SFTP tab of the same server. The preview stays when the link, the SFTP tab or the background service goes.
- **Text opens nothing and says nothing yet.** Its editor comes with 31-03.

## Task Commits

1. **Task 1: kinds, limits, progress and stop in Go** - `3a87f53d` (test), `8f47e929` (feat)
2. **Task 2: Open, progress and messages** - `a551ea63` (feat, with its tests)
3. **Task 3: refresh, one limit, hostile files** - `91db5103` (feat, with its tests)

## Checks

| Check | Result |
|-------|--------|
| Task 1's named tests with -race | all ran, all passed |
| FuzzText, 20 s | passed |
| vitest after the last change | 180 files, 3644 tests passed |
| Frontend build, tsc, go vet (app and sftptab), gofmt | clean |
| Go with -race -short without internal/desktop | 18 packages passed |
| Brand, share removal and traceability gates | clean |

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 1 - Bug] A link's kind came from the link's own name**
- **Found during:** Task 1, by TestOpen_Kinds
- **Fix:** The name of the file it leads to decides whether Markdown is Markdown
- **Commit:** `8f47e929`

**2. [Rule 2 - Missing] The page took an SVG if Go had sent one**
- **Found during:** Task 2
- **Fix:** The page refuses it too, so one wall alone never carries the rule
- **Commit:** `a551ea63`

### Different from the plan's text

- **Measured rules:** text up to 500,000 bytes instead of 1 MB, and SVG as text without a preview, Space or an Edit entry.
- **Tests first:** done for Task 1 only. In Tasks 2 and 3 code and tests were written together, so no failing run stands before the code, and each has one commit.
- **Pixels:** JPEG has its own walk over the frame headers instead of `DecodeConfig`. A JPEG without a readable size is refused. A PNG with more than one header is refused, and for a WebP the largest size it names counts. These two are precautions and weren't measured.
- **A broken `.md`** that isn't UTF-8 is refused as such; `previewfile.MIME` never makes it text of another kind.
- **The text itself** isn't sent to the page; 31-03 adds that.
- **Not connected:** a row has no menu then, as in Phase 30, so Open never appears disabled.
- **The nested SVG** has no fixture file; the test builds a small one in place.
- **First start:** `init` never closed previews, so only `retryInit` had to change.
- **Already so:** a Markdown preview draws no picture out of its file. Tests of Phase 11 pin that, and App.sftpFiles.test.tsx now does it for a server's file with four more kinds of address.

## Failed once, passed later

- `TestOpen_Kinds`: three failures while it was written. Two were mistakes in the test (a disk that ignores case, a name that ended in `.md`), one was the bug above.
- In App.sftpFiles.test.tsx "has one tab for all SFTP tabs of the server", "opens a PDF and Markdown as their tab" and the hostile Markdown test failed until the tests themselves were right (a menu item's name, waiting for the parse, a link that starts with `http:`).

## Unproven

- The look, a real slow link and a real restart: M-278, in 31-09. Hostile pictures and the lying server in the real web view: M-279, in 31-09.
- How WebKit treats a WebP over the limit, and anything after a JPEG's end marker.
- For files over 64 KB the first 64 KB are read twice. The cost on a slow link wasn't measured.

## Next

31-03 takes `readText` and its `textForm`, and opens text where App.tsx returns without a message now.

## Self-Check: PASSED
