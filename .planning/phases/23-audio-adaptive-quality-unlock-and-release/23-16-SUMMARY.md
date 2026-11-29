---
phase: 23-audio-adaptive-quality-unlock-and-release
plan: 16
subsystem: release
tags: [release, v2.0.0, published-release, updater, readme, human-needed]
requires:
  - phase: 23-audio-adaptive-quality-unlock-and-release
    provides: 23-15 publish decision; v2.0.0 tag at 17406ffb
provides:
  - README re-read against rc.9 and updated before the tag (d100a6a3, merged 9859bf73)
  - Published v2.0.0 verified like the updater (R-21 PASS; covers the plan's R-08..R-11)
  - Owner home-Mac rows M-93 step 3, M-172 step 4 and M-171 left human_needed, not run
affects: [verify-work 23, verify-work 18.1, verify-work 18]
requirements-completed: [DCTL-07, DESK-07, UNLK-01]
actuals:
  tokens: 2500
  tasks: 1
  commits: 0
plan_head_before: f8804eb4
plan_head_after: f8804eb4
tech-stack:
  added: []
  patterns: []
key-files:
  created: [.planning/phases/23-audio-adaptive-quality-unlock-and-release/23-16-SUMMARY.md]
  modified: []
key-decisions:
  - "R-21 stands in for the plan's R-08..R-11. R-11 differs: the real releases/latest JSON was fed to Checker.Latest through httptest instead of running TestReleaseJSON"
  - "V-01 (real v1.2.0 in a VM) and V-02 (Phase 18-era build in a VM) were not run"
  - "M-93 step 3, M-172 step 4 and M-171 need the home Mac's installed v1.2.x and are human_needed, not run; M-169 part 2 stays open until the release after v2.0"
coverage:
  - id: D1
    description: "README re-read and updated against rc.9 before the v2.0.0 tag"
    verification:
      - kind: other
        ref: "d100a6a3 (merged 9859bf73, ancestor of the v2.0.0 tag 17406ffb)"
        status: pass
    human_judgment: false
  - id: D2
    description: "Published v2.0.0: not a draft or prerelease, releases/latest, both DMG names, two-line checksums match, notes start with the Apple Silicon line, TestRealDMG PASS for both DMGs, verify-bundle --notarized, updater Checker.Latest finds 2.0.0 and the universal DMG"
    verification:
      - kind: integration
        ref: "23-RELEASE-CHECKS.md R-21"
        status: pass
    human_judgment: false
  - id: D3
    description: "V-01: a real v1.2.0 in a VM finds, verifies and reveals v2.0.0 through the universal name"
    verification: []
    human_judgment: true
    rationale: "Not run"
  - id: D4
    description: "V-02: a Phase 18-era build stamped v1.99.0 self-installs v2.0.0 with sessions kept"
    verification: []
    human_judgment: true
    rationale: "Not run"
  - id: D5
    description: "Home Mac's installed v1.2.x finds, verifies and reveals v2.0 with one notification (M-93 step 3, M-172 step 4); Put Back state recorded (M-171)"
    verification: []
    human_judgment: true
    rationale: "Needs the owner at the home Mac with its installed v1.2.x; not run"
duration: part of the 2026-11-28 owner session
completed: 2026-11-28
status: complete
---

# Phase 23 Plan 16: README re-read, v2.0.0 tag and published-release checks Summary

**README was updated against rc.9 (`d100a6a3`, merged `9859bf73`) before the tag. The published v2.0.0 passes every updater-facing check in R-21. The VM upgrade rows (V-01, V-02) and the owner's home-Mac rows (M-93 step 3, M-172 step 4, M-171) were not run and stay human_needed.**

This plan was overtaken by events in the 2026-11-28 owner session. The README re-read (an operator step in STATE.md) and the tag happened there. This SUMMARY records the results and what is still open.

## Rows

| Plan row | Result | Evidence |
|----------|--------|----------|
| README re-read | Done | `d100a6a3` "v2.0.0-rc.9 DMG self-install, desktop zoom and pan, Spaces keys, iPhone More menu", merged as `9859bf73`, contained in the tag |
| v2.0.0 tag | Pushed by Claude on the owner's approval at `17406ffb`; Release run 46215378609 success | R-21 |
| R-08 published state and assets | PASS (in R-21) | Draft false, prerelease false, `releases/latest` = v2.0.0; exactly checksums.txt, `portty-v2.0.0-darwin-arm64.dmg`, `portty-v2.0.0-darwin-universal.dmg`; notes start with "Apple Silicon and macOS 14 or later only." |
| R-09 checksums | PASS (in R-21) | Two lines, both OK, equal to GitHub's asset digests |
| R-10 TestRealDMG per DMG | PASS (in R-21) | Universal and arm64 `--- PASS`, neither skipped; wrong-name copies refused |
| R-11 release JSON | PASS by a different method (in R-21) | Real `releases/latest` JSON served to `Checker{Allow: GitHubAllow}.Latest`: found 2.0.0, the universal DMG, size and sha256 match. TestReleaseJSON itself was not run |
| V-01 real v1.2.0 in a VM | Not run | none |
| V-02 Phase 18-era build in a VM | Not run | none |
| Office Mac rc to v2.0 move | Not recorded | none |

## Still human_needed (not run, not folded into any pass)

- **M-93 step 3** (TESTING.md): on the home Mac, the installed older release shows the update banner about 10 s after launch and a delivered notification attributed to Portty. Help → Check for Updates… offers v2.0. v1.2.x has no self-install, so it reveals the DMG, which opens and installs. Steps 1 and 2 (the release job's verify step, TestRealDMG) are covered by R-21. Step 2's TestReleaseJSON was run as the Checker.Latest equivalent, not by name.
- **M-172 step 4** (TESTING.md): at the real v2.0 release, an installed v1.2.x copy finds, verifies and installs it through the universal name (with M-93). Steps 1 to 3 PASS for rc.1/rc.2 and again for v2.0.0 in R-21.
- **M-171** (TESTING.md): after an update, select the old Portty.app in the Trash and record whether File → Put Back is offered. Then drag it out and confirm it opens as the older version. Last run: not yet run.
- **M-169 part 2**: Update clicked in the banner on the office Mac. Needs the release after v2.0.
- **V-01 and V-02**: the VM halves of ROADMAP SC4's "an installed v1.2.x copy updates through the universal name, and a Phase 18 build updates through self-install". SC4's install-path clauses therefore rest only on the asset names and the updater check in R-21, plus the mover installs in 23-14, until V-01/V-02 or M-93/M-172 step 4 run.

## Deviations from Plan

1. **rc numbering went to rc.9** (see 23-14 and 23-15). The office Mac ran rc.9, not rc.2, when v2.0.0 was published.
2. **The tag was pushed by Claude** on the owner's explicit approval, not by the user (23-15 deviation 3).
3. **R-08..R-11 were not written as separate rows.** R-21 covers them in one row. R-11 used Checker.Latest on the real JSON instead of TestReleaseJSON.
4. **Tasks 2 and 3 were not run.** No rig subcommands (release-install-old, stamp-build, update-click) were added and no V-01/V-02 evidence exists. TESTING.md M-93, M-171 and M-172 have no new Last run lines from this plan.

## Next

- `/gsd-verify-work 23`: SC4's upgrade-path clauses (V-01, V-02, M-93 step 3, M-172 step 4) and SC5's office soak (M-232, waived) are the open items. The 22 deferred real-Mac rows from 23-14 stay human_needed.
- `/gsd-verify-work 18.1`: M-172 steps 1 to 3 are now proven on rc.1, rc.2 and v2.0.0. Step 4 is still open.

## Known Stubs

None (docs only).

## Self-Check: PASSED

- `d100a6a3` and `9859bf73` are ancestors of `17406ffb` and of HEAD
- 23-RELEASE-CHECKS.md R-21 RESULT=PASS; TESTING.md M-171 Last run "not yet run"; M-172 Last run says step 4 not yet run
