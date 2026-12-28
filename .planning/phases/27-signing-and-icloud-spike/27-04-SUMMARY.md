---
phase: 27-signing-and-icloud-spike
plan: 04
subsystem: infra
tags: [signing, notarization, provisioning-profile, launch-gate, tart-vm, gatekeeper, icloud, launchd]

requires:
  - phase: 27-signing-and-icloud-spike (plan 01)
    provides: "scripts/verify-launch.sh, the static half and the canary"
  - phase: 27-signing-and-icloud-spike (plan 02)
    provides: "Portty Probe in spike/icloud and its Office Mac steps"
  - phase: 27-signing-and-icloud-spike (plan 03)
    provides: "Both Developer ID profiles, the notarized probe zip, the GitHub runner result"
provides:
  - "Portty with its real App ID and the new entitlements passes the full launch gate in a VM with SIP enabled"
  - "CANARY_SURVIVOR=report in verify-launch.sh, used by both workflows; strict stays the default"
  - "Office Mac steps rehearsed from a quarantined zip to removal"
  - "Portty Probe running on the home Mac, label home"
affects: [27-05, 27-06, phase-32-icloud-sync]

actuals:
  tokens: 9052   # chars/4 over the changed lines of this plan's 7 task commits
  tasks: 4
  commits: 11    # git rev-list --count plan_head_before..plan_head_after; 7 are this plan's, 4 are plan 27-03's
plan_head_before: 5e975382a43bb90096c6cc058be761dd7d03078f
plan_head_after: e95a549cc818da1ebd67f8d3c1ccf689b949bda2

tech-stack:
  added: []
  patterns:
    - "A final release needs a strict launch gate run in a VM with SIP enabled; GitHub's Macs only report a surviving canary"

key-files:
  created:
    - .planning/phases/27-signing-and-icloud-spike/evidence/vm-setup.log
    - .planning/phases/27-signing-and-icloud-spike/evidence/vm-launch-gate.log
    - .planning/phases/27-signing-and-icloud-spike/evidence/vm-probe-rehearsal.log
    - .planning/phases/27-signing-and-icloud-spike/evidence/home-launch.log
  modified:
    - scripts/verify-launch.sh
    - tests/verify-launch.test.sh
    - .github/workflows/build.yml
    - .github/workflows/release.yml
    - internal/updater/release_workflow_test.go
    - TESTING.md
    - .planning/REQUIREMENTS.md
    - spike/icloud/README.md
    - .planning/phases/27-signing-and-icloud-spike/27-04-PLAN.md
    - .planning/phases/27-signing-and-icloud-spike/27-05-PLAN.md
    - .planning/phases/27-signing-and-icloud-spike/27-06-PLAN.md
    - .planning/phases/27-signing-and-icloud-spike/27-RESULTS.md

key-decisions:
  - "Owner, 2026-12-28: \"GitHub + VM check (Recommended)\": releases stay on GitHub's Macs, and each release candidate is also opened in the VM before the final release"
  - "A profile of another App ID is refused only by the static checks: macOS (27.3, SIP on) logs a soft-restriction failure and runs the build"
  - "The VM proof of a macOS refusal is the no-profile and ungranted-entitlement builds, both killed with exit 137"
  - "Close the Portty Probe window before trashing the app; the command's own message was left as it is, so the delivered zip is unchanged"

requirements-completed: [] # SIGN-01 and SIGN-02 stay open until 27-06

coverage:
  - id: D1
    description: "The real App ID build with the new entitlements passes the full launch gate with SIP enabled"
    requirement: SIGN-02
    verification:
      - kind: manual_procedural
        ref: "evidence/vm-launch-gate.log: gate=good exit=0, canary exit=137; command, symlink, daemon, app"
        status: pass
    human_judgment: false
  - id: D2
    description: "A wrong profile is refused: statically for another App ID, by macOS for no profile or an ungranted entitlement"
    requirement: SIGN-02
    verification:
      - kind: manual_procedural
        ref: "evidence/vm-launch-gate.log: gate=mismatched exit=1; noprofile and ungranted exit=137"
        status: pass
    human_judgment: false
  - id: D3
    description: "The gate reports a surviving canary only when told to, and stays strict by default"
    requirement: SIGN-02
    verification:
      - kind: unit
        ref: "tests/verify-launch.test.sh; internal/updater/release_workflow_test.go"
        status: pass
    human_judgment: false
  - id: D4
    description: "Every owner command and click for the office Mac ran in the VM as written"
    requirement: SIGN-01
    verification:
      - kind: manual_procedural
        ref: "evidence/vm-probe-rehearsal.log"
        status: pass
    human_judgment: true
    rationale: "The VM has no iCloud: delivery by iCloud Drive and sync were not run"
  - id: D5
    description: "The probe runs on the home Mac as app, launchd daemon and symlinked command; the installed Portty daemon kept its pid"
    requirement: SIGN-01
    verification:
      - kind: manual_procedural
        ref: "evidence/home-launch.log; 27-RESULTS.md home rows"
        status: pass
    human_judgment: false

duration: several sessions on 2026-12-28, including waits for the owner
completed: 2026-12-28
status: complete
---

# Phase 27 Plan 04: VM launch gate, rehearsal and home probe Summary

**Portty with the new entitlements passes the launch gate in a VM with SIP enabled, the office Mac steps are rehearsed from a quarantined zip to removal, and the probe runs on the home Mac with iCloud signed in; sync itself is still untested.**

## Performance

- **Tasks:** 4 of 4
- **Completed:** 2026-12-28

## Task Commits

1. Task 1 (test VM): `6823b567`
2. Task 2 (launch gate): `3f478f73` (report mode), `8b3527ad` (VM results), `50c49a73` (amendment and wording)
3. Task 3 (rehearsal): `b7ed1937` (first attempt, stopped), `1212bc91` (passed)
4. Task 4 (home probe): `e95a549c`

## Task 1: the test VM

From evidence/vm-setup.log: `macos-golden-gate-vanilla:27.3` (build 26C62) in tart 2.43.0, stored in an APFS image on the external drive. SIP enabled, Gatekeeper off at creation, no Apple Account, no Portty, no signing identity. Screen access is `tart run --no-graphics --vnc-experimental`. The first shutdown hung and left a kernel panic report.

## Launch gate in the VM

| Build | Gate | What ran |
|-------|------|----------|
| good (Portty profile, notarized, stapled) | `gate=good exit=0`, canary `exit=137` | command, symlink, daemon (`/health` v2.9.0, `portty list`), app |
| mismatched (probe profile) | `gate=mismatched exit=1` (static only) | launched in all four shapes, Gatekeeper off and on |
| new entitlements, no profile | static FAIL | killed, `exit=137` |
| Portty profile, ungranted entitlement | static FAIL | killed, `exit=137` |

## Office Mac steps as rehearsed

| Step | Seen on screen |
|------|----------------|
| In iCloud Drive, double-click `PorttyProbe.zip` | "Portty Probe" appears beside it (rehearsed in Downloads) |
| Drag Portty Probe into Applications | moves, no prompt |
| Open it from Applications; click Open if asked | "“Portty Probe” is an app downloaded from the Internet. Are you sure you want to open it?", then a window: "Run the install command first." |
| Terminal: `"/Applications/Portty Probe.app/Contents/MacOS/portty-probe" install office` | "Installed as office. Now run:" plus the status command; an "App Background Activity" notice |
| Wait one minute | the window shows "Portty Probe on the office Mac. Leave this window open." and four verdict lines |
| Terminal: `"$HOME/Library/Application Support/PorttyProbe/portty-probe" status` | both entitlements, `label: office`, two JSON records, four verdict lines |
| Removal, only when asked: `"$HOME/Library/Application Support/PorttyProbe/portty-probe" uninstall` | "Removed the launchd job and the PorttyProbe folder." and "Removed this Mac's synced values. Now drag Portty Probe to the Trash." |
| Close the Portty Probe window, then drag the app to the Trash | the app quits, then moves. With the window open Finder refuses: "can't be moved to the Trash because it's open" |

After a guest restart and automatic login the daemon started by itself about a minute after the login.

Delivery zip SHA-256: `7d6c20fd51502829d60becda1098ef482e6d947e8698675187279e34ea30a565`.

## This Mac

The probe runs with label `home` since 22:01 UTC, window left open. Both entitlements, `icloudToken` true, key-value synchronize true, no Keychain write error (-25300 is the read of the office item). All four verdicts `not-arrived`, as expected. Installed Portty daemon pid 1163 before and after.

## Verification

Run again after the last task commit.

| Command | Result |
|---------|--------|
| Task 1: VM address, `csrutil status` in the guest; vm-setup.log greps and brand gate | exit 0, exit 0 |
| Task 2: vm-launch-gate.log greps | exit 0 |
| Task 2: `verify-bundle.sh --notarized`, `verify-launch.sh --static` on new; `--static` must fail on mismatched | exit 0 |
| Task 2: `tests/verify-launch.test.sh`, `go test ./internal/updater/`, brand gate | 51 passed, 0 failed; ok; clean |
| Task 3: rehearsal log greps and brand gate | exit 0 |
| Task 4: probe `status 5` and daemon `state = running` | exit 0 |
| Task 4: daemon pid before equals after; brand gate | exit 0 |
| `tests/check-traceability-paths.sh` | 372 paths exist |

## Decisions Made

See key-decisions.

## Deviations from Plan

**1. [Plan contradicted by macOS] The mismatched build is not killed.** Stopped and reported. The plan was amended (27-04-PLAN.md, "Amendment 2026-12-28"), the static-check message now says macOS may refuse to launch, and two other builds give the VM proof. Commits `8b3527ad`, `50c49a73`.

**2. [Order] Task 2 step 1 (the owner's runner decision) was applied before the guest runs**, when the decision arrived. Commit `3f478f73`.

**3. [Accepted] Test builds use Wails CLI v2.16.0**, while go.mod pins v2.10.2.

**4. [Rule 3] `frontend/dist/.gitkeep` added inside the throwaway build worktrees**, as release.yml does, so the Go embed compiles.

**5. [Guest setting] Gatekeeper on the guest needed the owner.** `spctl --global-enable` leaves the image on "App Store" only. The owner entered the guest password; no password was typed by the executor.

**6. [Rule 1] Two written steps were wrong or incomplete.** Fixed in spike/icloud/README.md, 27-05-PLAN.md Task 1 and the removal lines of 27-06-PLAN.md. Commit `1212bc91`.

**7. [Method] The guest restart for the new-login check** replaced a log out and in. The install command was pasted, as the owner will do, not typed key by key.

**Total deviations:** 7. No scope added.

## Issues Encountered

- A signing step blocked once on a Keychain prompt; the executor stopped, and the owner then allowed the key.
- The external drive was removed for a while between sessions.

## For plan 27-06

- **M-245 wording is wrong as planned.** It says a mismatched build "is killed". Write: refused by the static check (it launches); no-profile and ungranted builds are killed with exit 137.
- **Add a manual row for the owner's decision:** before every final release, open the release candidate in the VM and run the strict gate (green, canary `exit=137`). It needs the external drive.
- **SIGN-02 stays open** until 27-06, including that the release.yml gate step has not run on a tag (M-248).

## Not checked

- iCloud delivery of the zip and sync in either direction: they need the two real Macs (27-05, 27-06).
- iCloud or Keychain access in the mismatched build; a profile of another team.
- `CANARY_SURVIVOR=report` on a GitHub runner was pushed and watched by the main session; its result is not recorded here.
- The rehearsal ran in English on macOS 27.3; the office Mac's version was not checked.

## User Setup Required

The owner's office Mac step (27-05 Task 1). Leave the Portty Probe window open on the home Mac.

## Next Phase Readiness

27-05 can start: every command in its instructions is in the rehearsal log character for character, and the probe is running on the home Mac.

## Self-Check: PASSED

The four evidence files and the seven task commits named above exist.
