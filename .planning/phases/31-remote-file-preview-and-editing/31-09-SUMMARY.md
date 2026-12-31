---
phase: 31-remote-file-preview-and-editing
plan: 09
subsystem: testing
tags: [vm, signed-build, previews, editor, security-review, voiceover]

requires:
  - phase: 31-08
    provides: "The finished code of phase 31: previews, editor, Mac editors, questions, kept edits"
provides:
  - "Results on signed builds for M-278, M-279, M-280 and M-285, with evidence"
  - "31-SECURITY-REVIEW.md, which replaces the section on the page's policy of 11-SECURITY-REVIEW.md"
  - "Discard Edit puts files that the user saved beside a copy into Downloads first"
affects: [31-10, 32]

actuals:
  tokens: 44065
  tasks: 3
  commits: 9
commits: 9
plan_head_before: 553c29f9a7e5b358711bb2e4927be6322ab26ea5
plan_head_after: 62261943fd154df715643e75e5bfec6d62cd172d

tech-stack:
  added: []
  patterns:
    - "A listener in the guest proves itself with one call before each check that expects silence"

key-files:
  created:
    - .planning/phases/31-remote-file-preview-and-editing/31-SECURITY-REVIEW.md
    - .planning/phases/31-remote-file-preview-and-editing/evidence/vm-setup.log
    - .planning/phases/31-remote-file-preview-and-editing/evidence/vm-previews.log
    - .planning/phases/31-remote-file-preview-and-editing/evidence/vm-hostile.log
    - .planning/phases/31-remote-file-preview-and-editing/evidence/vm-editor.log
  modified:
    - internal/sftptab/kept.go
    - internal/sftptab/editquestion.go
    - app_editorapp.go
    - frontend/src/components/TabBar.tsx
    - frontend/src/components/KeptEditsDialog.tsx
    - TESTING.md

key-decisions:
  - "The limit for text stays at 500,000 bytes: typing there takes as long as in WebKit's own text area (decided by the main session)"
  - "Findings F-1 and F-3 stay open as limits until the owner accepts them"

requirements-completed: []

duration: about 6 h, and the last part of three checks on 2026-12-31
completed: 2026-12-31
status: complete
---

# Phase 31 Plan 09: Previews, Editor and Hostile Files on a Signed Build Summary

**On signed builds in the test VM every preview, the editor and every state look and work as specified, and no hostile file ran anything, reached an address or led the window away.**

## Results

| Item | Result |
|---|---|
| M-278 previews (5 checks) | all PASS |
| M-279 hostile files (9 checks) | all PASS |
| M-280 editor (4 checks) | all PASS |
| M-285 looks | look-light and look-dark PASS; voiceover PARTIAL, as the plan allows |

- **voiceover:** names, questions, their first button, rows, **Saved** and **Not uploaded** are read. **Edited** and **Uploading…** aren't. Read-only is said since the fix of F-7.
- **big-text** was just over its bound of 50 ms a key when seen from outside. Measured again in 31-10: about 20 ms without the screen connection, an estimate.
- **look-light, look-dark, hostile-in-app** waited for the Downloads folder in the VM. The owner turned the switch on and typed the password on 2026-12-31. They ran on 2.9.29.

The lines are in 31-RESULTS.md, the steps in TESTING.md.

## Task Commits

1. **Task 1, builds, servers and previews** - `81b12238` (fix), `a0d57ca9` (docs)
2. **Task 2, the editor and how all looks** - `7716ce93`, `a6c3493f`, `62261943` (docs), `b17b8348`, `f3ba2cb2` (fix)
3. **Task 3, hostile files and the security review** - `14e8671f` (docs)

The ninth commit in that range, `cddcc605`, belongs to 32-01. The last three results are in 31-10's `85768d94`.

## Deviations from Plan

**1. [Rule 2 - Missing] Discard Edit would have deleted a file that the user saved beside the copy.** It goes to Downloads first (`81b12238`).

**2. [Rule 1 - Bug] The app for server files couldn't be chosen: the Mac's panel let nobody pick an app** (F-4). Fixed in `f3ba2cb2`.

**3. [Rule 1 - Bug] A long file name cut "not uploaded" out of the tab** (F-5). Fixed in `b17b8348` and `f3ba2cb2`.

The plan stopped for the owner because of the Downloads folder, as its rules say. The code review and its fixes came in between (31-REVIEW-FIX.md).

## Findings of the security review

No open finding with a high severity. Open, both medium, and **not accepted by the owner yet**: F-1 (WebKit's "open in Preview" leaves the PDF among the temporary files) and F-3 (copies for Mac apps have no mark of a download). F-2, F-4, F-5, F-7 and F-9 are fixed.

## Unproven

- Macs older than macOS 27.3, typing speed on a real Mac, dictation, vim's Mac app.
- PDFs that attack WebKit itself.

## Next

31-10: saving on real servers, Mac editors and everything that ends Portty.

## Self-Check: PASSED
