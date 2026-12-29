---
phase: 27-signing-and-icloud-spike
plan: 06
subsystem: infra
tags: [icloud, route, testing-md, launch-gate]

requires:
  - phase: 27-signing-and-icloud-spike (plan 05)
    provides: "Four passed sync pairs, no recheck needed"
provides:
  - "Route for Phase 32: iCloud key-value for the list, synced Keychain items for credentials"
  - "TESTING.md M-245 to M-248"
affects: [phase-32-icloud-sync]

requirements-completed: [SIGN-01, SIGN-02]
completed: 2026-12-29
---

# Phase 27 Plan 06: The route and the records Summary

**The connection list will sync by iCloud key-value storage and the chosen credentials by synced Keychain items.**

## What was done
- Task 1 did not fire: no route was open after the first window.
- Task 2: route lines written by the tables; SIGN-01 and SIGN-02 closed, SIGN-02 with the note that `release.yml`'s gate step has not run on a tag (M-248); TESTING.md M-245 to M-248 and the SIGN-01 row. M-245 says what was really seen: a wrong App ID's profile is stopped by the static checks, not killed by macOS.
- Probe removed from the home Mac; the installed Portty's daemon kept its process id.
- Task 3 did not fire: both routes work.

## Open
- The owner removes the probe from the office Mac.
- Carried to Phase 32: see `27-RESULTS.md`.

## Self-Check: PASSED
