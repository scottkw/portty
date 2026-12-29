---
phase: 27-signing-and-icloud-spike
verified: 2026-12-29T13:54:37Z
status: human_needed
score: 9/9 must-haves verified
covered_files: [".github/workflows/build.yml", ".github/workflows/release.yml", ".planning/phases/27-signing-and-icloud-spike/27-01-PLAN.md", ".planning/phases/27-signing-and-icloud-spike/27-01-SUMMARY.md", ".planning/phases/27-signing-and-icloud-spike/27-02-PLAN.md", ".planning/phases/27-signing-and-icloud-spike/27-02-SUMMARY.md", ".planning/phases/27-signing-and-icloud-spike/27-03-PLAN.md", ".planning/phases/27-signing-and-icloud-spike/27-03-SUMMARY.md", ".planning/phases/27-signing-and-icloud-spike/27-04-PLAN.md", ".planning/phases/27-signing-and-icloud-spike/27-04-SUMMARY.md", ".planning/phases/27-signing-and-icloud-spike/27-05-PLAN.md", ".planning/phases/27-signing-and-icloud-spike/27-05-SUMMARY.md", ".planning/phases/27-signing-and-icloud-spike/27-06-PLAN.md", ".planning/phases/27-signing-and-icloud-spike/27-06-SUMMARY.md", "TESTING.md", "build/Portty.provisionprofile", "internal/updater/release_workflow_test.go", "scripts/sign-bundle.sh", "scripts/verify-launch.sh", "spike/icloud/.gitignore", "spike/icloud/Info.plist", "spike/icloud/README.md", "spike/icloud/bridge_darwin.go", "spike/icloud/build.sh", "spike/icloud/entitlements.plist", "spike/icloud/go.mod", "spike/icloud/main.go", "spike/icloud/main_test.go", "spike/icloud/portty-real.entitlements.plist", "spike/icloud/probe_darwin.m", "spike/icloud/verdict.go", "tests/verify-bundle.test.sh", "tests/verify-launch.test.sh"]
covered_digest: "v4:sha256:bc5d3f0da3e956bc6d812e940a0961c054a0698c1e65ba8100cf0cffb41a496d"
behavior_unverified: 0
overrides_applied: 0
human_verification:
  - test: "Confirm the 23 plan prohibitions (table below), in particular those that only logs or narrative support: the installed Portty was never touched, the real-ID and mismatched builds ran only in the VM, nothing was changed in the Apple portal or in iCloud/System Settings for the owner, no password was asked for, and the push was OKed first."
    expected: "The owner confirms, or names the one that was broken."
    why_human: "Negative statements about what was done on real machines; the codebase cannot prove them."
  - test: "On the office Mac, in the Terminal app, run \"$HOME/Library/Application Support/PorttyProbe/portty-probe\" uninstall, close the Portty Probe window and move Portty Probe to the Trash (27-06-PLAN.md human-check)."
    expected: "The command says its job, folder and values are removed. The installed Portty keeps running with its sessions."
    why_human: "Only the owner works on the office Mac. 27-RESULTS.md records it as still waiting."
---

# Phase 27: Signing and iCloud Spike Verification Report

**Phase Goal:** The owner knows which iCloud route works for Portty before any sync code is written, and no release from here on can ship a build that macOS refuses to launch.
**Verified:** 2026-12-29T13:54:37Z
**Status:** human_needed (no gaps)
**Re-verification:** No

## Goal Achievement

### Observable Truths

| # | Truth | Status | Evidence |
|---|-------|--------|----------|
| 1 | SC1: signed, notarized test build launches on two Macs as app, launchd daemon and symlinked command, each with pass/fail | VERIFIED | `evidence/home-launch.log`, `evidence/sync-window.log` (both Macs, `launchdLabel` and both entitlements per mode), RESULTS launch rows. Command is `portty-probe` on real Macs and `portty` in the VM (CONTEXT decision) |
| 2 | SC2: each route has its own result and the Phase 32 route is written | VERIFIED | `sync-window.log`: all four pairs echo a nonce of the reading Mac, in both directions, daemon included. The home nonces were issued 13:37Z, inside the window from 13:31Z. RESULTS: "Route for Phase 32: iCloud key-value" |
| 3 | SC3: a mismatched build stops the release before anything is published; a good build passes the same gate | VERIFIED | `release.yml:259` runs the gate before `Create and sign DMG` (line 262); `publish` needs `sign-macos` (line 334). Fixture tests 51 passed, 0 failed. Named Go pins pass. VM: good build passes strict, mismatched build exits 1. The `release.yml` step itself has not run on a tag (M-248, by design) |
| 4 | SC4: VM update from v2.1.0 recorded for sessions and permissions | VERIFIED | `evidence/vm-update.log`: sessions, Screen Recording, Accessibility PASS, 0 new prompts. Old app is a rebuild of v2.1.0, as recorded |
| 5 | Static checks fail a missing, expiring, other-team, development or unreadable profile, an unallowed claim, or an unlisted certificate | VERIFIED | `scripts/verify-launch.sh:88-179`; each case exercised by `tests/verify-launch.test.sh` |
| 6 | A surviving canary fails by default; only the two workflows report it (owner decision) | VERIFIED | `verify-launch.sh:245-249`; fixture cases; latest green Build run shows `canary: exit=0` and the NOTE |
| 7 | `PROFILE=` is copied before signing; shipping entitlements unchanged; `release.yml` passes no profile | VERIFIED | `scripts/sign-bundle.sh`; `build/entitlements.plist` holds the two network keys only |
| 8 | The probe is separate from Portty and counts only an echoed own nonce as sync | VERIFIED | `spike/icloud/verdict.go`; `go test -run Verdict` passes; own App ID and group in `entitlements.plist`; `release.yml` never names `spike/` |
| 9 | SIGN-02's open point is written and M-245 to M-248 are in TESTING.md | VERIFIED | REQUIREMENTS.md SIGN-02 note; TESTING.md Category BQ; `check-traceability-paths.sh` OK (406 paths) |

**Score:** 9/9 truths verified (0 behavior-unverified)

### Required Artifacts and Key Links

All artifacts of the six plans exist and are substantive. `verify.artifacts` and `verify.key-links` reported two misses, both false: `verify-launch.sh:240` writes the endpoint-security key with escaped dots, and `spike/icloud/main.go` reaches `C.pb_*` through `bridge_darwin.go`, as the plan says.

Data-flow trace: not applicable (no rendered data).

### Behavioral Spot-Checks

| Behavior | Command | Result | Status |
|----------|---------|--------|--------|
| Launch gate fixtures | `bash tests/verify-launch.test.sh` | 51 passed, 0 failed | PASS |
| Workflow pins | `go test ./internal/updater -run 'LaunchGate\|VerifyLaunch_PinsTeam'` | 3 passed | PASS |
| Verdict rules | `go -C spike/icloud test -run Verdict` | ok | PASS |
| Gate on a GitHub runner | `gh run view 52519467118 --log` | gate step ran, canary reported | PASS |
| Second probe build stapled | `xcrun stapler validate` on the local copy | worked; zip hash matches `sync-window.log` | PASS |

The launch half was not run on this Mac. Probes (`probe-*.sh`): none declared.

### Requirements Coverage

| Requirement | Status | Evidence |
|-------------|--------|----------|
| SIGN-01 | SATISFIED | Truths 1, 2, 4 |
| SIGN-02 | SATISFIED, with the written gap (M-248) | Truths 3, 5, 6, 9 |

No orphaned requirements. SIGN-03 stays with Phase 32.

### Can a build that macOS would refuse still be published?

Not for the classes the static checks model (entitlement claims against the embedded profile, team, profile type and expiry, signing certificate). Outside them, yes in principle. None of these is a gap in this phase; the first is the owner's recorded choice.

| # | Severity | File | Finding |
|---|----------|------|---------|
| 1 | Warning | `.github/workflows/release.yml:385` | On GitHub the launch run cannot see a refusal (SIP off). The only other net is the manual M-245 VM check, and nothing in the pipeline waits for it: a final tag publishes at once (only `-rc` tags are drafts) |
| 2 | Warning | `scripts/verify-launch.sh:112,150` | All `com.apple.security.*` claims skip the profile comparison, including ones such as `application-groups` that can need a profile (the script header says so; Portty claims none). Line 129 decodes the profile without checking its signature |
| 3 | Info | `internal/updater/release_workflow_test.go:345` | The pins reject `continue-on-error` and `--static`, but an added `if:` or `\|\| true` on the gate step would still pass them. The workflow as written has neither |
| 4 | Info | `main:.github/workflows/release.yml` | `main` has no gate until the milestone merge. A hotfix tag cut from `main` would not run it (`main` claims no restricted entitlement) |

No TBD, FIXME, XXX, TODO or HACK markers in the phase's code. The brand gate is clean.

### Follow-ups for Phase 32 (not Phase 27 gaps)

- The repository secrets `MACOS_CERTIFICATE*` were last updated 2026-11-20, before the new certificate of 2026-12-28 (`gh secret list`, dates only). By inference CI still signs with the old certificate, which expires 2027-02-01. Once `PROFILE=` is passed, the gate will fail closed until the secrets are replaced. `27-RESULTS.md:144` "Carried to Phase 32" does not list this, and line 28 records it as not checked.
- M-248: first tag run of the gate step, before v3.0.0 is published.

### Prohibitions (judgment tier, not authoritative)

All 23 are still `status: unresolved` in the plans and are flagged `unverified-prohibition, human review recommended`.

| Plan | Count | Judge's view |
|------|-------|--------------|
| 27-01 | 4 | No v tag on origin or unmerged locally; canary handling follows the recorded owner decision; brand gate clean. "Installed Portty untouched" rests on records |
| 27-02 | 3 | Code uses its own IDs, folder and labels only; no sign of a breach |
| 27-03 | 4 | No `continue-on-error`; push OK is recorded. Portal and password statements rest on records |
| 27-04 | 4 | Logs show the builds in the VM and the same daemon PID (1163) before and after. The rest rests on records |
| 27-05 | 3 | No FAIL from one window, no VM sync result, labels only in evidence. "Settings untouched" rests on records |
| 27-06 | 5 | SIGN-02 gap is written, no tag pushed, evidence holds labels only |

### Human Verification Required

1. **Confirm the prohibitions.** Expected: confirmed, or the broken one named.
2. **Remove the probe from the office Mac.** Terminal app: `"$HOME/Library/Application Support/PorttyProbe/portty-probe" uninstall`, close the window, Trash the app. Expected: job, folder and values removed; the installed Portty keeps its sessions.

### Gaps Summary

None. The route is known and the launch gate is in place.

---

_Verifier: Claude (gsd-verifier)_
