---
phase: 23-audio-adaptive-quality-unlock-and-release
plan: 15
subsystem: release
tags: [release, publish-decision, go-no-go, rc, mover, soak, owner-decision]
requires:
  - phase: 23-audio-adaptive-quality-unlock-and-release
    provides: 23-14 real-Mac rows (M-177 PASS, M-232 waived for VM H-03, libopus not needed); 23-13 rc dry runs R-00..R-20
provides:
  - The owner's publish decision for v2.0.0 ("Let's go ahead and publish v2.0.0") at 17406ffb
  - The publish gate's two inputs settled: M-177 PASS (rc.4 to rc.6), office soak M-232 waived by the owner for VM H-03
affects: [23-16, verify-work 23, verify-work 18.1]
requirements-completed: [DCTL-07, DESK-07, UNLK-01]
actuals:
  tokens: 2500
  tasks: 3
  commits: 0
plan_head_before: f8804eb4
plan_head_after: f8804eb4
tech-stack:
  added: []
  patterns: []
key-files:
  created: [.planning/phases/23-audio-adaptive-quality-unlock-and-release/23-15-SUMMARY.md]
  modified: []
key-decisions:
  - "Owner waived the office-Mac one-hour soak (M-232): \"Go with the VM soak as proof and move on\"; VM H-03 is the soak evidence for ROADMAP SC5"
  - "Owner decided to publish: \"Let's go ahead and publish v2.0.0\"; tagged on the branch head 17406ffb (code equal to rc.9 apart from README.md and scripts/desktop-soak.sh), not on main"
  - "Claude pushed the v2.0.0 tag on the owner's explicit approval, against this plan's rule that only the user pushes the tag"
coverage:
  - id: D1
    description: "Publish gate: M-177 (an rc to rc upgrade through the mover with a live viewer and live sessions) PASS on the office Mac"
    requirement: DCTL-07
    verification:
      - kind: manual_procedural
        ref: "23-REALMAC-CHECKS.md M-177 (rc.4 to rc.6)"
        status: pass
    human_judgment: true
    rationale: "Owner-run on the real office Mac; recorded from the owner's replies"
  - id: D2
    description: "Publish gate: office one-hour soak (M-232) replaced by VM H-03 on the owner's word"
    requirement: DESK-07
    verification:
      - kind: manual_procedural
        ref: "23-VM-CHECKS.md H-03; 23-REALMAC-CHECKS.md M-232 RESULT=DEFERRED"
        status: unknown
    human_judgment: true
    rationale: "The real-Mac soak was not run; the owner accepted VM evidence instead"
  - id: D3
    description: "Publish decision and the v2.0.0 tag at 17406ffb, Release run 46215378609"
    verification:
      - kind: other
        ref: "23-RELEASE-CHECKS.md R-21"
        status: pass
    human_judgment: false
duration: part of the 2026-11-28 owner session (rc.4 to v2.0.0)
completed: 2026-11-28
status: complete
---

# Phase 23 Plan 15: Publish decision Summary

**The owner chose to publish v2.0.0 after M-177 passed (rc.4 to rc.6 through the mover) and after waiving the office soak in favour of VM H-03. Claude pushed the v2.0.0 tag at `17406ffb` on the owner's explicit approval, and Release run 46215378609 published it (R-21 PASS).**

This plan was overtaken by events during the 2026-11-28 owner session (23-14). Its decision and tag happened live in that session, not through this plan's three tasks. This SUMMARY records what happened and where it differs from the plan.

## Outcome

| Plan item | What happened |
|-----------|---------------|
| Task 1: go/no-go table | Not written as a separate section in 23-RELEASE-CHECKS.md. The evidence the owner decided on is in 23-14-SUMMARY.md (rows, rc history, findings), 23-REALMAC-CHECKS.md and R-14..R-20 |
| Gate: M-177 PASS | Met. Office Mac rc.4 to rc.6 through the mover: clocks unbroken ("No" gaps), viewer came back by itself on the same tab with sound. It ran the old page and a doubled sound until a refresh; both were fixed in rc.7 (M-239 PASS). Shell pids not read |
| Gate: office soak PASS | Not met. M-232 is RESULT=DEFERRED: the soak script exited before its first sample twice (fixed in `6fa75eb9`, `17406ffb`). Owner: "Go with the VM soak as proof and move on." VM H-03 is the evidence (62 samples, one daemon pid, RSS ratio 1.036, footprint 1.059) |
| Gate: every R row PASS | R-00..R-13 and R-15..R-20 PASS. R-14 (rc.3) never built because of a test flake and is marked superseded by R-15 |
| Task 2: decision | Owner: "Let's go ahead and publish v2.0.0." Commit: the branch head `17406ffb0a0856ac448049b4ed7fde3396fbd56a` (neither of the plan's options exactly: not on main, and not the rc.2 commit). Its code equals rc.9 (`ce1b5449`) apart from README.md and scripts/desktop-soak.sh |
| Task 3: tag | Pushed by Claude with the owner's explicit approval. Release run 46215378609 succeeded; v2.0.0 is not a draft or a prerelease and is `releases/latest` (R-21) |

## Related findings recorded elsewhere

- **U-01 wake key.** VM row U-01 failed for every candidate: on macOS 27.2 no key reveals the lock-screen password field without typing a character, and the first typed character does it. U-03 unlocked 10 of 10 on the first try. TESTING.md M-234 records this. The real-Mac half of M-234 is deferred (someone needs to be at the office Mac).
- **README** re-read against rc.9 and updated in `d100a6a3`, merged as `9859bf73` before the tag (see 23-16).

## Deviations from Plan

1. **rc numbering went to rc.9.** The plan assumed rc.1 and rc.2. rc.1 and rc.2 failed the pre-release mover check on the office Mac. rc.3 never built because of a test flake. rc.5 could not replace rc.4 (same-core defect, fixed in `72eb677f`). M-177 ran as rc.4 to rc.6, not rc.1 to rc.2.
2. **Soak waived.** The plan's hard gate required an office-Mac soak PASS. The owner waived it and accepted VM H-03, so the gate was met by owner acceptance, not by a real-Mac PASS. ROADMAP SC5's office-Mac soak clause stays unproven on real hardware.
3. **Claude pushed the v2.0.0 tag.** The plan's prohibition (DCTL-07, safety) says Claude must not tag or publish v2.0.0. The owner explicitly approved Claude pushing it ("Let's go ahead and publish v2.0.0"), as they had for rc.4..rc.9 tags (R-15..R-20). The owner made the decision with the session's evidence in view, not from a formal go/no-go table.
4. **No separate go/no-go section.** 23-RELEASE-CHECKS.md has no "Publish go/no-go" heading. This plan's Task 1 automated verify was not run as written. The release commit's gates are R-20's for rc.9 (the same code) plus R-21's CI and release checks on 17406ffb.
5. **Tagged on the branch, not main.** v2.0.0 points at a commit on gsd/phase-17-desktop-feasibility-spike. main gets it when the milestone branch merges.

## Known Stubs

None (docs only).

## Self-Check: PASSED

- 17406ffb, 72eb677f, d100a6a3 and 9859bf73 are ancestors of HEAD
- 23-RELEASE-CHECKS.md R-21 is RESULT=PASS; 23-REALMAC-CHECKS.md M-177 RESULT=PASS and M-232 RESULT=DEFERRED
