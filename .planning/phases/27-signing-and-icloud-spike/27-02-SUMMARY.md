---
phase: 27-signing-and-icloud-spike
plan: 02
subsystem: testing
tags: [icloud, nsubiquitouskeyvaluestore, keychain, cgo, launchd, developer-id, notarization, spike]

requires:
  - phase: 27-signing-and-icloud-spike (plan 01)
    provides: "scripts/verify-launch.sh --static, run by the probe's build.sh before notarization"
provides:
  - "Portty Probe in spike/icloud: one binary as app, launchd daemon and symlinked command, with a tested verdict on what counts as sync"
  - "spike/icloud/build.sh: signs, statically gates, notarizes and zips the probe once a profile exists"
  - "Owner command sheet (README, Office Mac steps) and 27-RESULTS.md with every result row waiting"
affects: [27-03, 27-04, 27-05, 27-06, phase-32-icloud-sync]

actuals:
  tokens: 14838
  tasks: 4
  commits: 5
plan_head_before: 6adfb96d2eebf3b8552d25dd48576380c9cc01a3
plan_head_after: bac13fdf3b42b9b65e11d2c5ed1a4b38f48ebd73

tech-stack:
  added: []
  patterns:
    - "The probe writes to iCloud and the Keychain only when its signature carries the matching entitlement"
    - "Apple calls and launchctl are package variables, so the tick, install and uninstall are tested without touching the Mac"

key-files:
  created:
    - spike/icloud/verdict.go
    - spike/icloud/main.go
    - spike/icloud/bridge_darwin.go
    - spike/icloud/probe_darwin.m
    - spike/icloud/main_test.go
    - spike/icloud/go.mod
    - spike/icloud/build.sh
    - spike/icloud/Info.plist
    - spike/icloud/entitlements.plist
    - spike/icloud/portty-real.entitlements.plist
    - spike/icloud/.gitignore
    - spike/icloud/README.md
    - .planning/phases/27-signing-and-icloud-spike/27-RESULTS.md
  modified: []

key-decisions:
  - "An unentitled build reads but never writes, so an unsigned run leaves iCloud and the Keychain alone"
  - "A new value of the other Mac with an old echo is one-way (marked stale echo), never a pass; stale is an old value or old echo with nothing new"
  - "The release Developer ID certificate expires 2027-02-01; it is also this Mac's only one, so both profiles name it unless the owner makes a new one first"

requirements-completed: [] # SIGN-01 stays open until 27-06 records the two-Mac result

coverage:
  - id: D1
    description: "A pass needs this Mac's own nonce, issued inside the window, echoed back by the other Mac"
    requirement: SIGN-01
    verification:
      - kind: unit
        ref: "spike/icloud/main_test.go#TestVerdict, TestParseSlot, TestEchoStops"
        status: pass
    human_judgment: false
  - id: D2
    description: "The probe runs as daemon and command, logs evidence, installs and uninstalls its own job and slots only"
    requirement: SIGN-01
    verification:
      - kind: unit
        ref: "spike/icloud/main_test.go#TestInstallTickStatusUninstall, TestInstallRefuses, TestNotEntitledWritesNothing"
        status: pass
      - kind: manual_procedural
        ref: "unsigned daemon run of 40 s in a temp HOME, then status"
        status: pass
    human_judgment: true
    rationale: "The window was never opened, launchd never loaded the job, and nothing ran signed (27-03, 27-04)"
  - id: D3
    description: "One command makes a signed, checked, notarized zip when a profile exists"
    verification:
      - kind: other
        ref: "shellcheck, plutil -lint and the refusal runs of build.sh"
        status: pass
    human_judgment: true
    rationale: "Only the refusals ran; no profile exists yet, so signing and notarizing have not run (27-03)"

duration: 12min
completed: 2026-12-28
status: complete
---

# Phase 27 Plan 02: Portty Probe and the results sheet Summary

**A Go and Objective-C test app with its own App ID that runs as app, launchd daemon and command, calls a route a pass only on a nonce echoed by the other Mac, and is ready to sign once a profile exists.**

## Performance

- **Duration:** about 12 min
- **Started:** 2026-12-28T18:09:35Z
- **Completed:** 2026-12-28
- **Tasks:** 4 of 4
- **Files:** 13 created

## Task Commits

1. Task 1: `fccdd616` (test, RED), `8c650e31` (feat, GREEN)
2. Task 2 (tracer): `1626f870` (feat)
3. Task 3: `2cf6e9af` (feat)
4. Task 4: `bac13fdf` (docs)

RED: 20 of 20 test results failed on their assertions against a stub that compiled (`RED_EVIDENCE_OK`, target `TestVerdict`). GREEN: all passed. No refactor commit.

## Verification

| Command | Result |
|---------|--------|
| `go -C spike/icloud vet ./...` and `test -count=1 -v ./...` | exit 0; 7 top-level tests passed, no FAIL line |
| Unsigned `daemon` for 40 s, then `status`, temp HOME | exit 0; `kv daemon: not-entitled`, `kc daemon: not-entitled`, app lines `no record`, no `pass`; 2 records |
| `plutil -lint` on the three plists, `shellcheck -S warning build.sh` | OK, no findings |
| `build.sh` without a profile, ad-hoc identity, foreign team | exit 2 each |
| Brand gate | clean |
| Task 4 verify on 27-RESULTS.md | exit 0; 26 PENDING rows; route, serial and 18 hours lines present |
| `require` in the probe's go.mod; spike packages in root `go list ./...` | 0; 0 |
| `app.portty.Portty` in the probe's `.go` and `.m` files | none |
| `git diff --quiet 9ac12776 -- build/entitlements.plist build.sh` | unchanged |
| `launchctl list`, the support folder and LaunchAgent on this Mac | no probe job, neither file |

Unsigned run, what was seen: `syncReturned` false, Keychain read `-34018` ("A required entitlement is not present."), `icloudToken` true, both entitlements absent. Nothing was written to iCloud or the Keychain (writes are skipped without the entitlement).

## Decisions Made

See key-decisions.

## Deviations from Plan

**1. [Rule 2 - Missing critical] Writes are skipped without the entitlement**
- **Found during:** Task 2
- **Issue:** the unsigned run must not write to the owner's iCloud or Keychain, and the plan relied on macOS refusing the calls.
- **Fix:** key-value set needs the key-value entitlement, Keychain set needs the access group; reads still run.
- **Commit:** `1626f870`

**2. [Rule 1 - Bug risk] Verdict order where the plan's two sentences overlap**
- "Peer nonce first seen inside the window, no fresh echo: one-way" and "an echo of an old nonce is reported as stale" both fit a new value carrying an old echo. It is `one-way` and the status line says the echo is stale. Never a pass.
- **Commit:** `8c650e31`

**3. [Rule 2] Small additions for reliability**
- `install` retries `bootstrap` for up to 5 s, because a job just booted out may still be leaving.
- `uninstall` removes the label first so an open window stops writing, and reports any synced value it could not remove.
- The app holds an activity assertion so App Nap does not stretch the 30 s tick.
- Tests beyond the plan: install, tick, status and uninstall with fake Apple calls.
- **Commit:** `1626f870`

**Total deviations:** 3 (additions and one interpretation). No scope beyond the probe.

## Issues Encountered

- The release certificate expires 2027-02-01, 35 days from today. New signing after that needs a new certificate, new profiles and new CI secrets. Recorded in 27-RESULTS.md; worth deciding before 27-03 creates the profiles.
- The notary login `portty-notarize` is not on this Mac (exit 69), so 27-03 asks for it.

## Not checked

- Nothing was signed with a certificate, notarized, installed or loaded into launchd. `build.sh` past its refusals has not run.
- The app window has never been opened.
- Real KVS and Keychain writes, the change notification, the daemon under launchd, and the symlinked command finding the profile (research A5, A9) wait for a signed build.
- `TESTING.md` is not updated here; 27-06 adds the SIGN-01 row and the spike test's place.

## User Setup Required

None in this plan. 27-03 is the owner's stop.

## Next Phase Readiness

27-03 has what it needs: the certificate (serial `2E47997D90B13B39`), the fact that the notary login is missing, and `PROBE_PROFILE=<file> bash spike/icloud/build.sh --notarize`.

## Self-Check: PASSED

The 13 files and the five commits named above exist.
