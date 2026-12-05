# Retrospective

## Milestone: v1.0 — Portty v1.0

**Shipped:** 2026-11-18
**Phases:** 6 | **Plans:** 61 | **Commits since fork:** ~560 (2026-11-14 → 2026-11-18)

### What Was Built
- AgentHub stripped to a plain macOS terminal (login zsh, no agent CLIs, file browser, Windows/Linux).
- Tabs + source-list sidebar, system light/dark, native macOS sheets and toolbar; chat removed.
- Full Portty rebrand with a CI brand gate; DMG-only releases.
- One Share switch: same-account tailnet peers plus a tailnet web link; `portty attach host:session`.
- Overnight survival: resumable replay, heartbeats, wake/network detection, reconnect loops in GUI, browser and CLI, daemon single-instance lock and auto-respawn.
- GitHub-release updater with digest, Team ID, signing-identifier and notarization checks; reveal in Finder.

### What Worked
- Two Tart VMs on the real tailnet as stand-ins for the two Macs: the resilience matrix (R1-R9) found R6 (no daemon respawn) that unit tests could not.
- Code review → fix → re-review loops caught real security issues (Phase 6 WR-01: same-team DMG / downgrade swap).
- Fake GitHub feed behind a build tag (vmpreview) let the whole update UX run in VMs with no real release.
- Chesterton's Fence with full fork history made deletions safe.

### What Was Inefficient
- Host load from parallel VMs and agents produced recurring test flakes (SharePopover Copy, initialGrid, LongHistoryJoiners) that cost reruns.
- Daemon tests reading the host's real settings.json/caches went unnoticed until Phase 4/6.
- Human checks needing two physical Macs piled up across Phases 2-5 and were all deferred.

### Patterns Established
- TESTING.md as the regression home: suite manifest, traceability paths gate, M-NN manual items.
- Worktree-isolated executors, fast-forward merge onto stacked phase branches.
- VM evidence files (05-VM-MATRIX.md, 06-VM-CHECKS.md) recorded per check with PASS/FAIL and evidence.

### Key Lessons
- Verify identity, not just signer: a shared Developer ID team needs an identifier check.
- Anything that must recover unattended (daemon, viewers) needs an explicit respawn path tested by killing it.
- Isolate HOME in tests that touch app paths from day one.

### Cost Observations
- Model mix: mostly Opus (orchestrator, executors, reviewers).
- Notable: VM checks were the slowest steps (60-110 min each) but the highest-value evidence.

## Cross-Milestone Trends

| Milestone | Phases | Plans | Days | Deferred human checks |
|-----------|--------|-------|------|-----------------------|
| v1.0 | 6 | 61 | 4 | ~15 (two-Mac + first release) |
| v1.1 | 2 | 11 | 1 | 0 new |
| v1.2 | 8 | 67 | 4 | 2 (real-Mac preview look, M-93 notarized delivery) |
| v2.0 | 8 | 96 | 4 | many (SC4 install paths, real iPhone, second account, ~40 real-Mac rows) |
| v2.1 | 3 | 8 | 2 | 1 optional (office-Mac / real-iPhone M-241, waived for VM checks) |

## Milestone: v1.1 — Hardening

**Shipped:** 2026-11-19
**Phases:** 2 (7 Hardening, 8 Debt Cleanup) | **Plans:** 11

### What Was Built
- Bounded alt-screen memory, intact large pastes everywhere, faithful query-free replays, delta rejoin on tab switch.
- The launch blip found and fixed; fast daemon failure; safe upgrades (no missing daemon, consent before ending sessions).
- Hermetic, deterministic tests: HOME isolation, a tailnet guard, race fixes, nothing skipped.

### What Worked
- Code review with probe overlays found real bugs every round: a session freeze from binary output, OSC 8 injection into viewers, an upgrade leaving no daemon.
- VM checks after every fix round caught what unit tests can't: a no-argument launch crash, the CPU pinned by a paste, the root cause of the login-time blip.
- The user's firewall alerts exposed tests probing the real tailnet.

### What Was Inefficient
- Fix rounds introduced regressions twice (wrap keying by line number; the lock-wait readiness check). Each needed another review round.
- Worktrees always started from an old commit, and every executor needed a fast-forward step at startup.
- A planning commit made on the phase branch while agents ran forced cherry-picks instead of fast-forwards.

### Key Lessons
- Never let a test binary reach the network: guard the choke points, not the call sites.
- Anything touching `main()`'s argument routing needs a real launch check; unit tests don't run main.
- "Ready" must mean the right version, not just answering.
- An upgrade path is part of reliability: test it with live sessions.

## Milestone: v1.2 — Previews, Remote URLs, Mobile

**Shipped:** 2026-11-23 (released as v1.2.0)
**Phases:** 8 (9-16) | **Plans:** 67

### What Was Built
- Upgrades keep sessions: fd passing and a two-phase handoff to the new daemon; viewers resume with a delta; a failed handoff falls back to the old daemon.
- Preview tabs (`portty open`, Cmd-click printed paths) over the session's own stream, for app and browser viewers.
- Remote `localhost` links through a consented, token-gated tailnet proxy.
- The iPhone share view, and browser links limited to the host's Tailscale account.

### What Worked
- Spikes before building on uncertain platform behaviour (PDF in the Wails web view and Safari, Home Screen launch on the iOS Simulator) settled design questions before plans depended on them.
- Security reviews recorded per phase, with CSP changes amended explicitly, kept the "token-gated, tailnet-only" constraint intact across four new surfaces.
- Two Tart VMs on the real tailnet caught handoff and proxy issues unit tests could not.

### What Was Inefficient
- Two hardening/cleanup phases (15, 16) were needed after the feature phases; several items were review findings that a tighter first pass would have caught.
- Verification goes "stale" on any TESTING.md edit, which forced a re-verification sweep and still showed stale at close.
- Deferred-items files written as prose with tables confuse the audit scanner (table rows read as open items).

### Key Lessons
- Destructive CLI commands need one shared strict resolver; the unshare gap (W-2) existed because only kill/rename got it.
- A dependency age rule (14 days) and a known-not-affected advisory are a reason to patch after release, not to hold one.
- Write deferred entries in the scanner's heading-plus-status shape from the start.

## Milestone: v2.0 — Desktop Sharing

**Shipped:** 2026-11-28 (released as v2.0.0, then v2.0.1)
**Phases:** 8 (17, 18, 18.1, 19-23) | **Plans:** 96

### What Was Built
- A feasibility spike that settled capture host, browser ICE, lock-screen, audio and encode questions with a go/no-go matrix before production code.
- Self-installing updates with rollback, and an arm64-only signed and notarized release pipeline (Phase 18.1, inserted).
- WebRTC desktop sharing over the tailnet: always-available unattended mode, control, clipboard, audio, adaptive quality, app and iPhone viewers, click-to-share for tailnet people, and remote unlock.

### What Worked
- Writing the FEAS-02 decision rule into the matrix before any probe ran kept the capture-host choice evidence-driven; it held through every later phase.
- Pulling the release pipeline forward into 18.1 meant rc builds exercised the real signing path long before the v2.0 tag.
- VM rows for upgrade, soak, unlock and guest flows gave real-macOS evidence without touching the host or the owner's Macs.

### What Was Inefficient
- Nine release candidates before v2.0.0; several rc rounds fixed issues only a real install could show.
- Most real-Mac, iPhone and second-account checks were still deferred at close; the human_needed list grew faster than the owner could run it.
- Host-environment noise (a locked screen breaking loopback media tests, VM clock steps faking stalls) cost investigation time before the cause was clear.

### Key Lessons
- Media-path state that viewers depend on (RTP sequence, timestamps) must outlive a source restart; restart paths need their own loopback test.
- Tests that touch native state need injected fakes by default, or the host's lock state decides the result.
- Close a milestone once the release is published and verified; carry owner-only install checks forward rather than holding the archive.

## Milestone: v2.1 — Host Shortcuts

**Shipped:** 2026-12-05 (released as v2.1.0, one rc)
**Phases:** 3 (24-26) | **Plans:** 8

### What Was Built
- The five v2.0 CI flakes fixed at the root (tests wait on events), plus one product race in the takeover share server.
- The Mac reads its own symbolic hot keys on each control-capable connect and sends them in an optional field. Send Keys uses them, shows them as hints and disables items turned off on the Mac, on all three viewer surfaces.
- v2.1.0 released after one rc, with a v2.0.1 self-update proven in the VM.

### What Worked
- Putting CI reliability first made later red runs believable. The one tag-run failure was treated as a real fault and fixed in the test within hours, with no rerun.
- Checking the VM's real `com.apple.symbolichotkeys` against the defaults table before tagging, as the plan required, confirmed the table without guessing.
- Chrome DevTools (CDP) in the VM covered the browser and emulated-iPhone viewers after Safari WebDriver failed, which let the owner waive the office-Mac run.

### What Was Inefficient
- Old pre-v2.0 `~/ptest/Portty.app` bundles in the VMs were run by mistake twice and once replaced a daemon. Stale test builds in a VM are a trap.
- A position-based click in the VM sidebar opened a Desktop tab to the owner's real Mac. Only scoped AX presses are safe in a list that can reflow.
- `defaults write -dict-add` silently stored strings that WindowServer ignores, which cost a round before the typed plist route was used.

### Key Lessons
- A tag build runs on a different runner at a different time, so it is a free extra flake probe. Read its failures as seriously as branch failures.
- "Fd count equal before and after" checks must wait until the other side's handoff has ended, not just until our side returned.
- Phases that change shared files (TESTING.md, manager.go) make earlier phases' verification digests read stale. Expect that at milestone close, and record it as an override rather than re-running verifiers.

