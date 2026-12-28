---
phase: 27-signing-and-icloud-spike
plan: 01
subsystem: infra
tags: [codesign, provisioning-profile, amfi, entitlements, github-actions, release-gate]

requires: []
provides:
  - "scripts/verify-launch.sh: release gate (profile checks, launch checks, canary), with a safe --static mode"
  - "Gate wired into release.yml (before the DMG) and build.yml (every push), pinned by Go tests"
  - "scripts/sign-bundle.sh PROFILE= input for test builds now and the release in Phase 32"
affects: [27-03, 27-04, 27-06, phase-32-entitlements]

actuals:
  tokens: 14792
  tasks: 3
  commits: 6
plan_head_before: 7d11387a5d534834681ae0159454275f971192da
plan_head_after: dcbf2266bc3519910b0b254b4cb352c56bf1abf7

tech-stack:
  added: []
  patterns:
    - "A launch check counts only beside a canary that macOS killed in the same run"
    - "Release checks fail closed: a missing tool, empty output or timeout is a failure"

key-files:
  created:
    - scripts/verify-launch.sh
    - tests/verify-launch.test.sh
    - .planning/phases/27-signing-and-icloud-spike/evidence/launch-gate-local.log
  modified:
    - scripts/sign-bundle.sh
    - tests/verify-bundle.test.sh
    - .github/workflows/build.yml
    - .github/workflows/release.yml
    - internal/updater/release_workflow_test.go
    - TESTING.md
    - .planning/research/STACK.md

key-decisions:
  - "The launch gate is one script in both workflows; build.yml signs the canary ad-hoc"
  - "release.yml does not pass PROFILE until Phase 32, and build/entitlements.plist is unchanged"
  - "Every restricted claim needs a Developer ID profile of the team that allows it, lasts a year and lists the signing certificate"

requirements-completed: [] # SIGN-02 stays open: the runner and VM proofs are 27-03 and 27-04; 27-06 closes it

coverage:
  - id: D1
    description: "A build whose signature and embedded profile disagree fails the gate without a launch"
    requirement: SIGN-02
    verification:
      - kind: unit
        ref: "bash tests/verify-launch.test.sh (profile checks)"
        status: pass
      - kind: manual_procedural
        ref: "evidence/launch-gate-local.log rows a to d"
        status: pass
    human_judgment: false
  - id: D2
    description: "The app, daemon, command and symlink are started, and a surviving canary fails the gate"
    requirement: SIGN-02
    verification:
      - kind: unit
        ref: "bash tests/verify-launch.test.sh (launch checks, fixture app)"
        status: pass
    human_judgment: true
    rationale: "Proven on a fixture with fake codesign, open and launchctl only; no real Portty.app has been through the launch half (27-03, 27-04)"
  - id: D3
    description: "release.yml and build.yml run the gate where it can stop a release"
    requirement: SIGN-02
    verification:
      - kind: unit
        ref: "internal/updater/release_workflow_test.go#TestReleaseWorkflow_LaunchGate, TestBuildWorkflow_LaunchGate"
        status: pass
    human_judgment: false
  - id: D4
    description: "sign-bundle.sh embeds PROFILE before signing; unset, the signature is as before"
    verification:
      - kind: unit
        ref: "bash tests/verify-bundle.test.sh (PROFILE cases)"
        status: pass
    human_judgment: false

duration: 11min
completed: 2026-12-28
status: complete
---

# Phase 27 Plan 01: Launch gate for the release pipeline Summary

**`scripts/verify-launch.sh` stops a release whose entitlements the embedded profile does not allow, starts the app, daemon and command, and counts those starts only when a canary with an unallowed entitlement is killed.**

## Performance

- **Duration:** about 11 min
- **Completed:** 2026-12-28
- **Tasks:** 3 of 3
- **Files modified:** 10

## Task Commits

1. Task 1, step 0 (brand gate line): `d29444f3` (chore)
2. Task 1 (launch checks, canary, workflows, Go pins): `083bc500` (feat)
3. Task 2 (profile checks): `0f08881c` (test, RED), `0a554848` (feat)
4. Task 3 (`PROFILE=`, TESTING.md): `ad2bfadc` (test, RED), `dcbf2266` (feat)

## Verification

| Command | Result |
|---------|--------|
| `bash tests/verify-launch.test.sh` | 42 passed, 0 failed, 33 s |
| `bash tests/verify-bundle.test.sh` | 50 passed, 0 failed |
| `bash tests/build-script.test.sh` | 49 passed, 0 failed |
| `shellcheck -S warning scripts/verify-launch.sh tests/verify-launch.test.sh` | no findings |
| `GOTOOLCHAIN=go1.26.11 go test -race -count=1 ./internal/updater/` | ok |
| `bash tests/check-brand.sh` | clean |
| `bash tests/check-traceability-paths.sh` | 372 paths exist |
| `bash scripts/verify-launch.sh` | usage, exit 2 |
| `git diff --quiet 9ac12776 -- build/entitlements.plist` | unchanged |

Pin proof (Task 1 step 7): with the gate step moved after "Create and sign DMG" in release.yml, `TestReleaseWorkflow_LaunchGate` failed ("... does not come before "Create and sign DMG""). The file was restored and the test passed again.

Test-first: the profile cases ran 27 passed, 15 failed before the implementation; the `PROFILE=` cases 48 passed, 2 failed.

## Local signing proof

From `evidence/launch-gate-local.log` (macOS 27.3.1, SIP enabled). No Keychain prompt appeared.

```
row=a static=OK exit=0
row=b static=FAIL exit=137
row=c static=FAIL exit=137
row=d static=FAIL exit=137
```

## Decisions Made

None beyond the plan; see key-decisions.

## Deviations from Plan

No auto-fixed issues. Small differences from the plan text:

- The refusals (exit 2) come before the static checks, so a refused run does nothing at all.
- The refusal test sets `CI=` and `VERIFY_LAUNCH_OK=` empty instead of using `env -u CI`; the script treats empty and unset alike.
- Extra test cases: the gate boots out a LaunchAgent the started app installed, and `--static` starts nothing.
- The local proof's fixture binary is named `fixture`, not `Portty`.

## Issues Encountered

None.

## Not checked

- The launch half has not run against a real Portty.app anywhere. On a GitHub runner the first run is 27-03: whether `launchctl print` there answers "Could not find service" (if not, the gate refuses with exit 2), whether `open` starts the app and `ps` shows the expected path, whether the daemon answers `/health` within 30 s, and whether the ad-hoc canary is killed.
- `security cms -D` and the certificate comparison have only met fake output, not a real Developer ID profile (none exists yet; 27-03 and 27-04).
- `codesign`'s own message is not shown when the canary cannot be signed, so that the identity is never printed.

## User Setup Required

None.

## Next Phase Readiness

27-03 can push and watch the gate on a runner. Phase 32 passes `PROFILE=build/Portty.provisionprofile` in release.yml together with the new entitlements.


## Self-Check: PASSED

The four files and the six commits named above exist.
