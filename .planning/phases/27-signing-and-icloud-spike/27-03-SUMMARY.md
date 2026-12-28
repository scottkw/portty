---
phase: 27-signing-and-icloud-spike
plan: 03
subsystem: infra
tags: [developer-id, g2-certificate, provisioning-profile, notarization, github-actions, sip]

requires:
  - phase: 27-signing-and-icloud-spike (plans 01, 02)
    provides: "launch gate in both workflows; Portty Probe and its build script"
provides:
  - "build/Portty.provisionprofile: Developer ID profile of app.portty.Portty, valid to 2044-12-23, naming the new G2 certificate"
  - "Notarized probe zip for two real Macs"
  - "Measured: GitHub's macOS runners have SIP off, so the launch run there cannot refuse a bad entitlement"
affects: [27-04, 27-05, 27-06, phase-32-icloud-sync]

key-files:
  created:
    - build/Portty.provisionprofile
    - .planning/phases/27-signing-and-icloud-spike/evidence/probe-build.log
    - .planning/phases/27-signing-and-icloud-spike/evidence/runner-launch-gate.log
  modified:
    - spike/icloud/build.sh
    - .planning/phases/27-signing-and-icloud-spike/27-RESULTS.md

key-decisions:
  - "New G2 certificate before the profiles, because the old one and its issuer expire 2027-02-01; the old one stays installed and is not revoked"
  - "The probe is signed by the hash of the certificate its profile names, because both certificates share one name"
  - "Owner, 2026-12-28: \"GitHub + VM check (Recommended)\" (static-guard)"

requirements-completed: [] # SIGN-01 and SIGN-02 close in 27-06
completed: 2026-12-28
---

# Phase 27 Plan 03: Certificate, profiles, notarized probe and the GitHub runner Summary

**Portty has a new signing certificate and an iCloud profile, the probe is notarized, and GitHub's Macs turned out not to enforce entitlements.**

## What was done
- Task 1: the owner made the G2 certificate (valid to 2028-01-27), two App IDs with iCloud, two Developer ID profiles and the notary login, and approved pushing the branch.
- Task 2: both profiles decoded and compared with the entitlements, team, certificate and expiry; Portty's committed. The probe is notarized and launches on the home Mac with both entitlements.
- Task 3 fired: on the runner SIP is disabled and the canary survives. The owner chose static-guard; 27-04 applied it (3f478f73) and the Build run is green.

## Commits
- 11d4e2d8, f94d7d8f, a4227e09, a8231529

## Deviations
- The certificate step was added on the day (Amendment in 27-03-PLAN.md).
- Three tries on GitHub found no free machine; no step ran in them.
- The first placeholder command for the notary login was run unedited; a version that asks for the Apple ID replaced it.
- One push was refused and passed when repeated; the reason was not captured.

## Open
- The CI secrets MACOS_CERTIFICATE and MACOS_CERTIFICATE_PWD still hold the old certificate. The owner replaces them before 2027-02-01 and before the first v3.0 tag (Phase 32).
- release.yml has not run on a tag with the gate (M-248, 27-06).

## Self-Check: PASSED
