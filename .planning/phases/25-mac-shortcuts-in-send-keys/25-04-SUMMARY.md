---
phase: 25-mac-shortcuts-in-send-keys
plan: 04
subsystem: testing
tags: [regression, race, vitest, testing-md, traceability, symbolichotkeys]
status: complete

requires:
  - phase: 25-01
    provides: "screencap shortcuts read and parse, three new Go test files' first two, the symbolichotkeys fixture"
  - phase: 25-02
    provides: "the viewer's parseShortcuts, the shortcuts event, Send Keys hints and off state"
  - phase: 25-03
    provides: "shortcuts on the hello and rights messages, internal/desktop/shortcuts_test.go, two golden lines"
provides:
  - "Merged-tree proof: full Go -race -short suite, full vitest, tsc and the linux vet of internal/screencap, one clean run"
  - "Repeat-run evidence for every test the phase added (60/60 and 20/20 tables below)"
  - "TESTING.md: Section 2 counts and Phase 25 note, Section 4 HKEY/SKEY rows, Section 5 Category BP M-241..M-244"
affects: [26 real-Mac and VM check, CIFL-01 no-rerun watch]

actuals:
  tokens: 7000
  tasks: 3
  commits: 1
plan_head_before: 4ff65740c050e4a727bd2a3505a961dead886f8c
plan_head_after: 94547a0640745a4f730eb621aca027fe160fdb36

tech-stack:
  added: []
  patterns: []

key-files:
  created:
    - .planning/phases/25-mac-shortcuts-in-send-keys/25-04-SUMMARY.md
  modified:
    - TESTING.md

key-decisions:
  - "M-241 starts by capturing the VM's real com.apple.symbolichotkeys and comparing ids and defaults with hotKeyDefaults and the fixture; any difference is fixed before tagging (CONTEXT, amended at plan check)"
  - "chordGlyphs is traced to SKEY-04 (the hint), not SKEY-03 (the off state)"

patterns-established: []

requirements-completed: [HKEY-01, HKEY-02, HKEY-03, HKEY-04, HKEY-05, HKEY-06, SKEY-01, SKEY-02, SKEY-03, SKEY-04]

coverage:
  - id: D1
    description: "The merged tree passes the full Go suite under -race -short, the whole vitest suite and the type-check, and internal/screencap vets for linux without cgo"
    verification:
      - kind: other
        ref: "GOTOOLCHAIN=go1.26.11 go test -race -short -count=1 ./..."
        status: pass
      - kind: other
        ref: "cd frontend && pnpm test"
        status: pass
      - kind: other
        ref: "pnpm --dir frontend exec tsc -p tsconfig.json"
        status: pass
      - kind: other
        ref: "GOOS=linux CGO_ENABLED=0 GOTOOLCHAIN=go1.26.11 go vet ./internal/screencap/"
        status: pass
    human_judgment: false
  - id: D2
    description: "Every test the phase added passes its repeated runs; internal/daemon untouched; no fixed sleeps added"
    verification:
      - kind: other
        ref: "go test -race -cpu=1 -count=60 -run '^TestShortcuts_' ./internal/desktop/"
        status: pass
      - kind: other
        ref: "go test -race -count=60 -run '^TestShortcuts_' ./internal/desktop/"
        status: pass
      - kind: other
        ref: "go test -race -count=20 golden and neighbouring guest tests ./internal/desktop/"
        status: pass
      - kind: other
        ref: "go test -race -count=60 screencap shortcut tests ./internal/screencap/"
        status: pass
    human_judgment: false
  - id: D3
    description: "TESTING.md records Phase 25 per the standing rule; traceability, brand and share-removal gates pass"
    verification:
      - kind: other
        ref: "bash tests/check-traceability-paths.sh && bash tests/check-brand.sh && bash tests/check-share-removal.sh"
        status: pass
    human_judgment: false
  - id: D4
    description: "Real-Mac checks M-241..M-244 (Spaces remap, freshness at reconnect, shortcut off, older Macs)"
    verification: []
    human_judgment: true
    rationale: "Needs the real WindowServer, real System Settings writes and two Portty builds on real Macs; Phase 26 runs them in the portty-test VM and on the office Mac"

duration: ~9 min (12:43 to 12:52 UTC)
completed: 2026-12-04
---

# Phase 25 Plan 04: Merged-tree proof and TESTING.md Summary

**On the merged tree (base 4ff65740) the full Go -race suite (16 packages ok, 4 with no tests), the whole vitest suite (156 files, 2917 tests), the type-check and the linux vet of internal/screencap all passed in one run. Every test the phase added passed its repeat loops: 60/60 at -cpu=1 and 60/60 at default GOMAXPROCS for the seven desktop `TestShortcuts_` tests, 20/20 for the golden and neighbouring guest tests, and 60/60 for the 16 screencap tests. TESTING.md now has Go 285 / vitest 156 / total 453, a row for every HKEY and SKEY requirement, and Category BP M-241..M-244 for Phase 26.**

## Performance

- **Duration:** about 9 min (12:43 to 12:52 UTC), most of it the Go suite
- **Tasks:** 3 of 3
- **Files:** 1 modified (TESTING.md), plus this SUMMARY

## Setup

- Ran `pnpm install --frozen-lockfile --prefer-offline` in frontend/, then `pnpm --dir frontend build`, because the `wailsassets` embed needs frontend/dist. dist is gitignored and was not committed.
- `GOTOOLCHAIN=go1.26.11 go version` gave go1.26.11. No Go test binary was running before any run. Test processes ran one at a time.

## Task 1: one clean run on the merged tree

The host was busy during these runs: Spotlight indexing (`mds_stores`) and an iOS Simulator app were using CPU. Nothing from this plan caused that load. Every command below passed anyway.

| Command | Result | Wall | `uptime` right before |
|---------|--------|------|------------------------|
| `GOTOOLCHAIN=go1.26.11 go test -race -short -count=1 ./...` | exit 0: 16 packages ok, 4 with no test files, no FAIL or panic lines (desktop 202.0s, daemon 127.8s, screencap 27.6s) | 219s | 6:43 up 15 days, load averages: 5.94 5.30 5.21 |
| `cd frontend && pnpm test` | exit 0: Test Files 156 passed (156), Tests 2917 passed (2917) | 58s | 6:47, load averages: 13.27 11.14 8.02 |
| `pnpm --dir frontend exec tsc -p tsconfig.json` | exit 0 | <1 min | 6:48, load averages: 67.89 27.63 14.42 |
| `GOOS=linux CGO_ENABLED=0 GOTOOLCHAIN=go1.26.11 go vet ./internal/screencap/` | exit 0 | <1 min | 6:48, load averages: 67.89 27.63 14.42 |

The only extra output from the Go run was the linker's existing `ld: warning: ignoring duplicate libraries: '-lobjc'` for the root package.

Vitest went from 2915 tests (25-02's count) to 2917, because 25-03 added one test to each of desktopClient.test.ts and desktopClient.guest.test.ts. The file count stays 156.

Tracer gate: every verify step is automated, and all of them passed on the first run, so the plan moved on with no checkpoint.

## Task 2: repeat runs and phase-wide guards

The commands are the plan's own, plus `-v`, so each test's passes could be counted from its `--- PASS` lines.

| Test set | Flags | Passed / made | Wall | `uptime` load right before |
|----------|-------|---------------|------|----------------------------|
| `^TestShortcuts_` ./internal/desktop/ (7 tests) | `-race -cpu=1 -count=60 -timeout 30m` | 60/60 for each of the 7 (420/420) | 74s | 50.95 26.37 14.27 |
| `^TestShortcuts_` ./internal/desktop/ (7 tests) | `-race -count=60 -timeout 30m` (default GOMAXPROCS) | 60/60 for each of the 7 (420/420) | 72s | 21.02 22.70 13.91 |
| `TestShortcutsGolden_Lines`, `TestGuestViewer_Golden`, `TestGuestRights_TracerControl`, `TestHello_RightsAndInputCap` | `-race -count=20 -timeout 20m` | 20/20 for each of the 4 (80/80) | 11s | 18.07 21.17 14.00 |
| screencap: `TestParseSymbolicHotKeys_`, `TestShortcuts_`, `TestReadShortcuts_`, `TestCodeForVK_`, `TestSymbolicHotKeysBridge_` (16 tests) | `-race -count=60 -timeout 20m` | 60/60 for each of the 16 (960/960) | 2s | 16.30 20.68 13.91 |

Guards:
- `git diff --quiet cced9f9b -- internal/daemon/ && echo unchanged` printed `unchanged`.
- The fixed-sleep check printed `added fixed sleeps: 0`, counted over the 1244-line diff of every test file since cced9f9b. The plan's one-line version uses `mktemp`, which the worktree sandbox refused, so the diff was written to the session scratchpad first and counted there. The check itself is the same.

## Task 3: TESTING.md

- **Recount:** `git ls-files '*_test.go'`, leaving out spike/ and .claire/, gives 285. `git ls-files 'frontend/src/*.test.ts' 'frontend/src/*.test.tsx'` gives 156. Playwright specs: 10. All three match the plan's expected numbers.
- **Section 2:** Go 285, Total 453, and a short Phase 25 clause added to the Go group's Guards column. The new Phase 25 note sits above the Phase 24 note. It lists the three new Go files, every file edited in place with its new test names, the fixture and the two golden lines, and says "No build tags were added and `build.yml` is unchanged."
- **Section 4:** 26 rows after the last CIFL-01 row: 15 HKEY rows and 11 SKEY rows, so every requirement has at least one. Every path cell is a full repo-relative path.
- **Section 5:** Category BP, M-241..M-244, placed after M-240 and before the `---` that comes before Section 6. M-241 step 1 captures the VM's real `com.apple.symbolichotkeys` and compares each id and default with `hotKeyDefaults` in internal/screencap/shortcuts.go and with the fixture. If any differ, the table and fixtures are updated before tagging (CONTEXT, amended at plan check).
- **Gates:** `check-traceability-paths.sh` printed `OK: 371 traceability paths exist`. `check-brand.sh` printed `OK: brand gate clean`. `check-share-removal.sh` printed `OK: share removal gate clean`. Every acceptance grep in the plan matched: 285/453/156 lines, the Phase 25 note, 15 HKEY rows (12 or more needed), 11 SKEY rows (10 or more needed), no requirement with zero rows, Category BP, and one line each for M-241..M-244.

## Task Commits

1. Task 1: no commit. It only ran checks, and the results are recorded in this SUMMARY.
2. Task 2: no commit, for the same reason.
3. **Task 3:** `94547a06` docs(25-04): record Phase 25 in TESTING.md (manifest, HKEY/SKEY traceability, Category BP)

## Deviations from Plan

- **Plan ledger location:** the sandbox refused writes under `.git/worktrees/`. The commit ledger (`plan_head_before` = 4ff65740, the base this plan was given) was kept in the session scratchpad. `git rev-list --count 4ff65740..HEAD` = 1 before this SUMMARY's commit.
- **`-v` on the repeat loops:** added so the table can give passes per test. It does not change what the tests do.
- **One note corrected before the commit:** the first draft of the `TestCodeForVK_ReversesKeyTable` row said an unknown key "is refused". The test actually checks that kVK_Function has no entry, and the row now says that. `chordGlyphs` was moved from the SKEY-03 row to the SKEY-04 row, because it produces the hint.

No product code changed, and no test failed, so there were no fix commits.

## Known Stubs

None.

## Threat Flags

None. TESTING.md uses only repo-relative paths and contains no tailnet address. The brand and share-removal gates passed (T-25-15). Every Section 4 path exists (T-25-16). The run tables give passes out of runs made, with load, and nothing was re-run to get a pass (T-25-14).

## Not Done Here (by design)

No push, no CI re-run, no change to build.yml. Nothing ran on a real Mac, a VM or the tailnet. M-241..M-244 are for Phase 26.

## Self-Check: PASSED

- FOUND: TESTING.md (modified), .planning/phases/25-mac-shortcuts-in-send-keys/25-04-SUMMARY.md
- FOUND: 94547a06 (ancestor of HEAD)
