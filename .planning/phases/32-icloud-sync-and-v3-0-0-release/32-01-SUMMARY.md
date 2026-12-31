---
phase: 32-icloud-sync-and-v3-0-0-release
plan: 01
subsystem: infra
tags: [codesign, github-secrets, release, tart, vm, update-baseline]
status: complete

requires:
  - phase: 27-signing-and-icloud-spike
    provides: "build/Portty.provisionprofile and the new certificate it names"
provides:
  - "scripts/replace-signing-secrets.sh: checks one exported file against the profile, then replaces both secrets in the environment release"
  - "GitHub's environment release holds the new certificate"
  - "Guest portty-v210: the published v2.1.0 with both permissions granted, only ever cloned"
affects: [32-03, 32-12]

key-files:
  created:
    - scripts/replace-signing-secrets.sh
    - tests/replace-signing-secrets.test.sh
    - .planning/phases/32-icloud-sync-and-v3-0-0-release/evidence/vm-baseline.log
  modified:
    - .github/workflows/build.yml
    - TESTING.md

key-decisions:
  - "The new secrets go to the environment release; the old ones in the repository stay until a build was signed with the new ones"
  - "Part B (the notary login) dropped: its error 69 came from the locked screen"

requirements-completed: [] # SIGN-03 and REL-03 close in 32-12

completed: 2026-12-30
---

# 32-01: the new certificate for GitHub, and a kept Mac with v2.1.0

GitHub has the certificate that Portty's profile names, and a test guest with the published v2.1.0 and both permissions is kept for every later update check.

**Commits:** 4f55faf4, 37f8c9d4, 53f392b6, 608ca6e3, a5134db9 and part C's.

**Results (32-RESULTS.md):** secrets-script, secrets-replaced, notary-login and baseline-v210 are PASS.

**Deviations**
- The secrets were expected in the environment, but were in the repository. The release job runs in the environment, so its values win.
- The owner ran the script twice; both runs ended with its last line. The second one replaced the same two secrets again.
- Keychain Access asks for the Mac's password before it opens, so its clicks could not be rehearsed in the guest. The owner did them without trouble.

**Not proven here:** that GitHub signs with the new certificate, and that macOS starts the entitled build. Both are 32-03.

**Later:** delete the two old secrets in the repository after a build was signed with the new ones. The old certificate is never revoked or deleted.
