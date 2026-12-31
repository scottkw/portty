---
phase: 32-icloud-sync-and-v3-0-0-release
plan: 02
subsystem: infra
tags: [codesign, entitlements, provisioning-profile, icloud, keychain, github-actions, release]
status: complete

requires:
  - phase: 27-signing-and-icloud-spike
    provides: "build/Portty.provisionprofile, PROFILE in sign-bundle.sh, verify-launch.sh"
  - phase: 32-01
    provides: "The new certificate in GitHub's environment release (32-01-NOTES.md; its summary wasn't written yet)"
provides:
  - "Six entitlements in build/entitlements.plist, and their profile as sign-bundle.sh's own default"
  - "verify-launch.sh --static right after signing, in release.yml and build.sh"
  - "Every Keychain query names the file-based keychain"
  - "draft: true for every tag; the signing and launch gate steps pinned as a whole"
affects: [32-03, 32-04, 32-05, 32-12]

actuals:
  tokens: 12400
  tasks: 2
  commits: 3
commits: 3
plan_head_before: 5606c41e30c463721618e34687fef6796acc0320
plan_head_after: cc4beeb5a4a8c02e328981f913cbdfd82164783d

tech-stack:
  added: []
  patterns:
    - "Entitlements and profile are one pair of defaults; PROFILE= (set to nothing) is the only way to leave the profile out"
    - "A workflow step that must not be passed over is compared as a whole, not searched for words"

key-files:
  created:
    - .planning/phases/32-icloud-sync-and-v3-0-0-release/evidence/signing-local.log
  modified:
    - build/entitlements.plist
    - scripts/sign-bundle.sh
    - build.sh
    - .github/workflows/release.yml
    - internal/keychain/keychain_darwin.go
    - internal/keychain/keychain_test.go
    - internal/updater/release_workflow_test.go
    - tests/verify-bundle.test.sh
    - tests/build-script.test.sh
    - spike/icloud/README.md
    - TESTING.md

key-decisions:
  - "The profile is a default of sign-bundle.sh, not an argument of release.yml"
  - "sign-bundle.sh removes the profile of an earlier signature first, so PROFILE= really means none"
  - "Every release, a final one too, waits as a draft and is published by hand"

requirements-completed: [] # SIGN-03 and REL-03 close in 32-12

duration: about 15 min
completed: 2026-12-30
---

# Phase 32 Plan 02: Entitlements with Their Profile, and Every Release a Draft Summary

**One command signs a Portty with the four iCloud entitlements and their profile. A build in which they don't fit is stopped right after signing, and no tag publishes anything by itself.**

## What was done

- **Signing:** `sign-bundle.sh` needs only the certificate. The six entitlements and `build/Portty.provisionprofile` are its defaults. A missing profile stops it before anything is signed.
- **The early check:** `verify-launch.sh --static` is the last line of release.yml's signing step, and in `build.sh` it runs before anything goes to Apple.
- **Saved sign-ins:** all Keychain queries come from `pk_query`, which now says "file-based keychain". A test fails if one doesn't.
- **Releases:** `draft: true` for every tag. release.yml says how a release is published, and that its publish job isn't run again afterwards.
- **Pins:** the signing step and the launch gate step are compared as a whole. A condition, `continue-on-error`, another shell or a swallowed result fails a test. So do `continue-on-error` or `defaults:` anywhere in the file, and a condition on the signing or publish job.

## Commits

| Task | Commit | What |
|---|---|---|
| 1 | `ab75b3b2` | Entitlements, profile, early check and Keychain pin, with their tests, in one commit |
| 2 | `2f91b5e2` | The tests: the draft one failed as it should |
| 2 | `cc4beeb5` | The draft, TESTING.md, the lines for 32-03 |

## Results

| Check | Result |
|---|---|
| v2.9.31, only the certificate given | six entitlements, the profile byte for byte, designated requirement unchanged; `verify-bundle.sh --signed` and `verify-launch.sh --static` pass |
| The same signed with `PROFILE=` | the static check refuses it with exit 1 and names the missing profile; `verify-bundle.sh --signed` alone lets it through |
| Script tests | verify-bundle 55 (was 53), verify-launch 51, build-script 50 (was 49), replace-signing-secrets 20; none failed |
| Go with `-race -short` | updater, keychain, sshconn (303 s) and the root package pass; updater and keychain once more after Task 2 |
| Gates | brand, share removal and traceability (452 paths) clean |

Before the change the new tests failed for the right reasons: the default profile, the entitlements, the order in build.sh, the signing step, the Keychain pin and the draft. Two passed at once, because they pin what was already so: the launch gate's step, and `PROFILE=` on a bundle that had no profile yet.

The plan asked for a test that a draft isn't offered and the same release without the draft mark is. It exists: `TestLatestNotOffered` and `TestLatestFound` in internal/updater/update_test.go use the same release.

## Deviations from Plan

**1. [Rule 1 - Bug] `PROFILE=` left an old profile inside.** Signing a bundle a second time without a profile would have kept the first one's. `sign-bundle.sh` now removes it first, with a test. Commit `ab75b3b2`.

**2. The test build used `-skipbindings`,** because making the bindings runs a part of Portty and nothing of it may start here. The bindings in the repository were used. Wails on this Mac is 2.16.0, go.mod and GitHub have 2.10.2.

**3. Checks that can't hold here:** the plan wants `git worktree list` to have one line. It has two, the main one and this branch's own; the build worktree is gone. The full Go run is left out (see below).

**4. TESTING.md:** no count in Section 2 changed, because no test file was added. Changed: one note at the top of the notes, M-245, M-248, and the words of six rows in Section 4.

STATE.md, ROADMAP.md and REQUIREMENTS.md are untouched, as told.

## Not checked

- That macOS starts this build, and that saved sign-ins of earlier v3.0 test builds can still be read (32-03).
- That GitHub signs it with the new certificate (M-248, 32-03).
- **For the main session after the merge:** the full `go test -race -short` of the plan (every package but internal/desktop), internal/daemon included.

## For 32-03

- The probe's profile for rc-other-profile: `PROFILE=spike/icloud/PorttyProbe.provisionprofile` (in the main folder, not in git).
- **A rebuilt v2.1.0** has to be signed by the script of its own checkout. This branch's script would give it the new entitlements.
- **The old certificate** no longer fits: with it the static check refuses the build, because the profile names only the new one.

## Handover to the main session

1. Merge this branch once Phase 31 has made its last signed build. TESTING.md may conflict at the newest note: keep both. Then run the full Go tests.
2. Push the branch. build.yml doesn't run for it by itself: start it **once by hand** on the commit that will be tagged, and wait until it is green.
3. Tag that commit `v3.0.0-rc.1` and push the tag.
4. Wait until the release run ends. It leaves a draft marked as a pre-release.
5. If a run is red: look at it, fix it on the branch, use the next number. A tag is never moved.

## Self-Check: PASSED

The evidence file and the three commits exist; the build worktree and the bundles are gone; no tag was made.
