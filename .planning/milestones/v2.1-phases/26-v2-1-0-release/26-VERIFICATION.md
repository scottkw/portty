---
phase: 26-v2-1-0-release
verified: 2026-12-05T18:00:00Z
status: passed
score: 4/4 success criteria met (SC2 by owner waiver)
overrides_applied: 1
overrides:
  - criterion: "SC2: the owner switches Spaces on the office Mac running the v2.1.0 rc"
    decision: "Waived by the owner, who asked \"Can't you do this with the VMs?\". Replaced by M-241 in the Chrome browser viewer and an emulated iPhone on the v2.1.0-rc.1 release DMG (26-VM-BROWSER-CHECK.md) and the owner-style rc.1 install (26-RC1-INSTALL-CHECK.md)"
    follow_up: "Optional: a real iPhone (iOS Safari) and office-Mac run of M-241"
---

# Phase 26: v2.1.0 Release Verification Report

**Phase Goal:** v2.1.0 is out, and it was proven on a Mac with remapped shortcuts before anyone relies on it: first in the VM, then on the office Mac. The release notes and README describe the build that shipped, and the owner decides when it is published.
**Verified:** 2026-12-05, from the phase evidence files and live checks of the published release
**Status:** passed (one owner waiver)

## Success Criteria

| # | Criterion | Status | Evidence |
|---|-----------|--------|----------|
| SC1 | In `portty-test`, with Spaces remapped to Ctrl+Cmd+Arrow, Previous/Next Space switch Spaces. With defaults every item sends today's chord, and so does the v2.1 Desktop tab on a v2.0.1 Mac | VERIFIED | 26-VM-CHECK.md: M-241 PASS (Desktop tab), M-242 PASS, M-243 PASS, M-244 parts 1 and 2 PASS. 26-VM-BROWSER-CHECK.md: M-241 PASS in Chrome and in an emulated iPhone on the rc.1 release DMG, office Space 1→4→1 |
| SC2 | On the office Mac with the rc, the owner switches Spaces from Send Keys | WAIVED (owner) | See the override in the frontmatter. The VM checks above replaced it at the owner's request |
| SC3 | `docs/releases/v2.1.0.md` says what changed and passes the CI release-notes check. The README matches the shipped build. The owner read both before the final tag | VERIFIED | Commit 4f033575. The owner approved and said "publish v2.1.0". The Release workflow on tag v2.1.0 (run 47543284324) passed, and that workflow publishes the notes from docs/releases/<tag>.md. The GitHub release body equals the file |
| SC4 | v2.1.0 is the latest GitHub release, signed and notarized under both DMG names. A VM on v2.0.1 finds, verifies and installs it through its own updater, with sessions intact | VERIFIED | `releases/latest` = v2.1.0, published 2026-12-05T16:49:43Z. Both DMGs pass checksums, `stapler validate`, and `spctl` "Notarized Developer ID" (team S2K7P43927). 26-UPDATER-CHECK.md: v2.0.1 found and installed v2.1.0 with no dialog, same shell PIDs, 55 ticks with no gaps |

## Requirements Coverage

| Requirement | Status | Evidence |
|-------------|--------|----------|
| REL-02 | SATISFIED (office-Mac half by owner waiver) | Release notes and README per SC3. The Ctrl+Cmd+Arrow remap switches Spaces from Send Keys in the VM on three viewer surfaces (SC1) |

Phase 25's human_needed items are closed by this phase: M-241..M-244 PASS in the VM, the read latency PASS (indirect), and IN-02 confirmed as a latent issue and carried forward.

## Gaps and Debt

- No blocking gaps.
- IN-02 (latent): `KeyFlags` posts F-keys and keypad keys without Fn/NumericPad, so a host-reported F11 chord would not fire. No current Send Keys item uses one. Carried to the next milestone.
- CIFL-01: one tag-run flake (`TestHandoff_RefusesPIDMismatch`, Build 47413153337) was fixed in the test (8300155f), with no rerun.
- Release-signed Screen Recording grants: shown to survive the DMG upgrade (`portty-test`). Not shown for the self-update path, because `portty-test-2` never had a release-signed grant.
