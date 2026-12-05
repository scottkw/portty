# Roadmap: Portty

## Milestones

- ✅ **v1.0 Portty v1.0** — Phases 1-6 (shipped 2026-11-18)
- ✅ **v1.1 Hardening** — Phases 7-8 (shipped 2026-11-19)
- ✅ **v1.2 Previews, Remote URLs, Mobile** — Phases 9-16 (shipped 2026-11-23)
- ✅ **v2.0 Desktop Sharing** — Phases 17-23 (shipped 2026-11-28)
- 🚧 **v2.1 Host Shortcuts** — Phases 24-26 (in progress)

## Phases

<details>
<summary>✅ v1.0 Portty v1.0 (Phases 1-6) — SHIPPED 2026-11-18</summary>

- [x] Phase 1: Plain macOS Terminal (12/12 plans) — completed 2026-11-15
- [x] Phase 2: Tabs + Sidebar Navigation (13/13 plans) — completed 2026-11-16 (two-Mac UAT deferred)
- [x] Phase 3: Portty Brand (6/6 plans) — completed 2026-11-16 (M-70/M-73/M-74 deferred)
- [x] Phase 4: One-Click Share (10/10 plans) — completed 2026-11-17 (live two-Mac repro deferred)
- [x] Phase 5: Overnight Survival (16/16 plans) — completed 2026-11-18 (M-84/M-85, VERF-01 deferred)
- [x] Phase 6: Release Updates (4/4 plans) — completed 2026-11-18 (M-93 first real release deferred)

Full details: `.planning/milestones/v1.0-ROADMAP.md`. Audit: `.planning/milestones/v1.0-MILESTONE-AUDIT.md`.

</details>

<details>
<summary>✅ v1.1 Hardening (Phases 7-8) — SHIPPED 2026-11-19</summary>

- [x] Phase 7: Hardening (5/5 plans) — completed 2026-11-18
- [x] Phase 8: Debt Cleanup (6/6 plans) — completed 2026-11-19

Full details: `.planning/milestones/v1.1-ROADMAP.md`. Audit: `.planning/milestones/v1.1-MILESTONE-AUDIT.md`.

</details>

<details>
<summary>✅ v1.2 Previews, Remote URLs, Mobile (Phases 9-16) — SHIPPED 2026-11-23</summary>

- [x] Phase 9: Upgrades Keep Sessions (7/7 plans) — completed 2026-11-20
- [x] Phase 10: Input Path Reliability (7/7 plans) — completed 2026-11-21
- [x] Phase 11: File Preview (10/10 plans) — completed 2026-11-21
- [x] Phase 12: File Path Click (9/9 plans) — completed 2026-11-22
- [x] Phase 13: Remote Localhost URLs (7/7 plans) — completed 2026-11-22
- [x] Phase 14: Mobile Web App (14/14 plans) — completed 2026-11-22
- [x] Phase 15: v1.2 Hardening (9/9 plans) — completed 2026-11-23
- [x] Phase 16: v1.2 Cleanup (4/4 plans) — completed 2026-11-23

Full details: `.planning/milestones/v1.2-ROADMAP.md`. Audit: `.planning/milestones/v1.2-MILESTONE-AUDIT.md`. dompurify 3.4.18 follows in a v1.2.1 patch (on or after 2026-11-28).

</details>

<details>
<summary>✅ v2.0 Desktop Sharing (Phases 17-23) — SHIPPED 2026-11-28</summary>

- [x] Phase 17: Desktop Feasibility Spike (12/12 plans) — completed 2026-11-25 (office-Mac M-163 deferred)
- [x] Phase 18: Self-Installing Updates (10/10 plans) — completed 2026-11-26 (real Gatekeeper and M-171 deferred)
- [x] Phase 18.1: Apple Silicon Release Pipeline (4/4 plans, INSERTED) — completed 2026-11-26 (M-172 step 4 deferred)
- [x] Phase 19: Unattended Desktop Viewing (17/17 plans) — completed 2026-11-26 (real-Mac rows deferred)
- [x] Phase 20: Remote Control (11/11 plans) — completed 2026-11-27 (real-Mac rows deferred)
- [x] Phase 21: Portty App and iPhone Viewers (13/13 plans) — completed 2026-11-27 (real iPhone DVWR-03 deferred)
- [x] Phase 22: Click-to-Share for Tailnet People (13/13 plans) — completed 2026-11-27 (second-account DSHR-03 deferred)
- [x] Phase 23: Audio, Adaptive Quality, Unlock and Release (16/16 plans) — completed 2026-11-28 (v2.0.0 and v2.0.1 published; SC4 install paths on the owner's Macs deferred)

Full details: `.planning/milestones/v2.0-ROADMAP.md`. Audit: `.planning/milestones/v2.0-MILESTONE-AUDIT.md`. Released as v2.0.0, then v2.0.1.

</details>

### 🚧 v2.1 Host Shortcuts

**Milestone Goal:** Send Keys uses each Mac's own configured keyboard shortcuts, so items like Next Space work on a Mac whose shortcuts were changed. The CI suite also stops failing at random. Input spec: `HOST-SHORTCUTS-SPEC.md`.

**Holds for every phase:** Reliability comes first, because nobody can get to the unattended office Mac to fix it. The desktop protocol version stays 1: every new field is optional, and older viewers ignore it. Links stay token-gated and tailnet-only, and the CSP is unchanged. Every phase that adds, renames or removes tests updates TESTING.md: the Section 2 manifest, Section 4 traceability rows (repo-relative paths, checked with `bash tests/check-traceability-paths.sh`), and Section 5 M-NN items for anything the Tart VMs cannot prove. Claude drives VM checks in `portty-test`, not on this host, and research never touches the host's live tailscaled. All work stays on `gsd/v2.1-host-shortcuts` and merges to main at milestone end.

- [x] **Phase 24: CI Reliability** - The five timing-sensitive tests from v2.0 stop flaking, so a CI run on an unchanged commit passes without a rerun (completed 2026-12-04)
- [x] **Phase 25: Mac Shortcuts in Send Keys** - The Mac reports its configured system shortcuts to viewers that can send input; Send Keys sends the Mac's real chord, shows it as a hint, and disables items the Mac turned off (completed 2026-12-04)
- [x] **Phase 26: v2.1.0 Release** - Checked on a remapped VM and then the office Mac, released as v2.1.0 with release notes and a README that match the build, published on the owner's decision (completed 2026-12-05; office-Mac SC2 waived by the owner for VM browser and emulated-iPhone checks)

## Phase Details

### Phase 24: CI Reliability
**Goal**: CI results mean something again. The tests that failed at random during v2.0 now pass every time. A red run points at a real fault, and a docs-only PR no longer needs reruns.
**Depends on**: Nothing (first v2.1 phase; the owner put it first on 2026-11-28)
**Requirements**: CIFL-01
**Success Criteria** (what must be TRUE):
  1. Each named test passes 60 runs in a row locally with `go test -race -cpu=1 -count=60 -run <name> ./<pkg>`: TestHandoffDesktop_SessionsAndLinkSurvive and TestDesktopShareAPI_DisconnectViewer (`internal/daemon`), and TestQualityShaped_SlowViewerDoesNotStallOthers and TestWatchdog_RetryProbeFailKeepsLapse (`internal/desktop`). (CIFL-01)
  2. Relay tests that use `setupTestServer` wait for their websocket handler goroutines to finish before the server goes away, as `pathclick_test.go` has done since 6aaa2670. No log line from one test lands in the next. The relay server tests pass 60 runs in a row the same way. (CIFL-01)
  3. Each fix removes the race itself, not its symptom: tests wait on events, and no fix adds a fixed sleep or a longer timeout. Any product race found is fixed minimally and named in the plan summary and the commit message. (CIFL-01)
  4. The full Go suite under `-race` and the vitest suite pass locally in one clean run. Three runs of `build.yml` on the phase's final commit, with no change between them, all pass on the first attempt. (CIFL-01)
**Plans**: 4/4 plans complete
Plans:
**Wave 1**
- [x] 24-01-PLAN.md — daemon: close the takeover share-server product race under startMu (regression test), DisconnectViewer viewer-list wait, Shutdown TempDir join, ShareExit verdict
- [x] 24-02-PLAN.md — desktop: watchdog single emit after start, shaped quality tests relative to an A-alone control, Surface verdict
- [x] 24-03-PLAN.md — relay: setupTestServer/setupInjectTestServer join their websocket handlers (regression test), NearCap verdict

**Wave 2** *(blocked on Wave 1 completion)*
- [x] 24-04-PLAN.md — merged-tree proof: full Go -race and vitest clean run, 60-run of every named test, stressed and parallel runs, TESTING.md and todo
**Notes**: Todo `2026-11-28-fix-ci-flaky-tests`. Its longer check, a week of CI runs with no flake rerun, carries on through Phases 25 and 26 and is read at milestone close. TestDesktopShareAPI_DisconnectViewer lives in `internal/daemon/desktop_share_api_test.go`, not in `internal/desktop` as the todo says.

### Phase 25: Mac Shortcuts in Send Keys
**Goal**: Send Keys does what its label says on any Mac. When a viewer that can send input connects, the Mac reports every system shortcut it knows, as the user configured it, and each Send Keys item sends that chord. A Mac that reports nothing gets today's chords, so nothing changes for older Macs or for Macs with default settings.
**Depends on**: Phase 24 (the owner's order: reliable CI first)
**Requirements**: HKEY-01, HKEY-02, HKEY-03, HKEY-04, HKEY-05, HKEY-06, SKEY-01, SKEY-02, SKEY-03, SKEY-04
**Success Criteria** (what must be TRUE):
  1. On a Mac whose "Move left/right a space" shortcuts are set to Ctrl+Cmd+Left/Right, Previous Space and Next Space in Send Keys switch Spaces, and the items read "Previous Space ⌃⌘←" and "Next Space ⌃⌘→". Cmd+Tab, Cmd+Space, Mission Control and Lock Screen send the Mac's reported appSwitcher, spotlight, missionControl and lockScreen chords the same way. This works in the browser, the Portty app's Desktop tab and the iPhone web viewer. (HKEY-01, HKEY-03, SKEY-01, SKEY-04)
  2. After a shortcut is changed in System Settings, the viewer gets the new chord at the next connect, with no Portty restart. When Spotlight's shortcut is turned off, Cmd+Space shows as disabled with the caption "Turned off on this Mac" and sends nothing. (HKEY-01, HKEY-03, SKEY-03)
  3. The hello carries an optional `shortcuts` field. It lists every action in the spec's table (ids missing from the preferences get their macOS default) plus the fixed appSwitcher, lockScreen and forceQuit. Each entry is a key list in W3C codes, modifiers first in the order Control, Option, Shift, Command, with no Fn or keypad bits, plus an enabled flag. The hello `v` is unchanged. Fixture tests cover defaults, the Ctrl+Cmd+Arrow remap, a disabled id, a key with no code (dropped), and a corrupt entry (skipped while the rest are still reported). (HKEY-02, HKEY-03, HKEY-04)
  4. Own-account viewers and guests the sharer allows control get the shortcuts. A view-only guest never does. If the read fails, the field is left out, one debug line is logged, and the viewer connects and streams as normal. (HKEY-05, HKEY-06)
  5. A viewer that gets no shortcuts, such as the Portty app's Desktop tab on a v2.0.x Mac, sends exactly today's chords. So does a viewer on a Mac with default settings. `DesktopSendKeysMenu.test.tsx` runs its table once with no `shortcuts` (today's chords) and once with a remapped fixture. (SKEY-02)
**Plans**: 4/4 plans complete
Plans:
**Wave 1**
- [x] 25-01-PLAN.md — host read and parse (internal/screencap): Shortcut type, defaults table, ParseSymbolicHotKeys, CodeForVK, cgo CFPreferences read via NSJSONSerialization with sanitizer, !darwin stub, fixture suite
- [x] 25-02-PLAN.md — web viewer: parseShortcuts and the client's shortcuts event, DesktopView state to the control bar and the iPhone bars, Send Keys lookup, fallback, "Turned off on this Mac", hints

**Wave 2** *(blocked on Wave 1 completion)*
- [x] 25-03-PLAN.md — desktop wire: Deps.Shortcuts defaulting to screencap.ReadShortcuts, shortcuts on the own-account hello and on control-granting rights messages, failure leaves it out with one debug line, golden lines checked in Go and vitest

**Wave 3** *(blocked on Wave 2 completion)*
- [x] 25-04-PLAN.md — merged-tree proof: full Go -race and vitest, repeated runs of the new tests, TESTING.md (manifest, HKEY/SKEY traceability, Category BP M-241..M-244)
**Notes**:
- Guests and the hello: a guest's hello goes out view-only at the knock, before admission (`internal/desktop/guest_viewer.go`). Control arrives later in a `rights` message, either at admission or from `SetRights` (`internal/desktop/rights.go`). So the hello alone can never reach a guest who is allowed control. Settle at discuss how those guests get the field. The likely answer is the same optional `shortcuts` on the `rights` message that turns control on, with ProtocolVersion still 1. Portty Mobile reads `hello.shortcuts`, so own-account viewers must get it in the hello, as the spec says.
- One `DesktopSendKeysMenu` serves the control bar (browser and Portty app Desktop tab) and the iPhone web viewer's bars, so one change covers all three. `sendChord` does not apply the Ctrl/Cmd swap, so a reported chord is sent exactly as reported. The browser and iPhone pages are served by the host Mac itself. Only the Portty app's Desktop tab (and Portty Mobile) can meet a Mac that sends no shortcuts.
- Read the preferences in the daemon, which is the capture host (FEAS-02), for the logged-in user. Check that a change made in System Settings shows up in the long-running daemon's next read: CFPreferences caches per process, so `CFPreferencesAppSynchronize` may be needed. Check the symbolic ids and defaults against the macOS the VM and office Mac run, using a real `com.apple.symbolichotkeys` captured in the VM, before writing them into fixtures (spec section 2).
- Portty Mobile's side lives in its own repo. Keep the field's JSON shape exactly as the spec shows it.
**UI hint**: yes

### Phase 26: v2.1.0 Release
**Goal**: v2.1.0 is out, and it was proven on a Mac with remapped shortcuts before anyone relies on it: first in the VM, then on the office Mac. The release notes and README describe the build that shipped, and the owner decides when it is published.
**Depends on**: Phase 25
**Requirements**: REL-02
**Success Criteria** (what must be TRUE):
  1. In the `portty-test` VM, on a v2.1 build with "Move left/right a space" set to Ctrl+Cmd+Left/Right, Previous Space and Next Space in Send Keys switch Spaces. With default shortcuts every item sends today's chord, and so does the v2.1 Portty app's Desktop tab on a v2.0.1 Mac. (REL-02)
  2. On the office Mac, running the v2.1.0 rc with Spaces remapped to Ctrl+Cmd+Arrow, the owner switches Spaces from Previous Space and Next Space. (REL-02)
  3. `docs/releases/v2.1.0.md` says what changed and passes the CI release-notes check. The README matches the shipped build, and the owner has read both before the final tag. (REL-02)
  4. On the owner's publish decision, v2.1.0 becomes the latest GitHub release, signed and notarized under both DMG names. A VM on v2.0.1 finds, verifies and installs it through its own updater, and its terminal sessions stay intact. (REL-02)
**Plans**: No PLAN.md files; run from these notes. Evidence: 26-VM-CHECK.md, 26-CI-FLAKE.md, 26-RC1-INSTALL-CHECK.md, 26-VM-BROWSER-CHECK.md, 26-UPDATER-CHECK.md; 26-SUMMARY.md, 26-VERIFICATION.md
**Notes**: Order: the VM check; Claude pushes `v2.1.0-rc.N` once CI is green; the owner's office-Mac check; the release notes, drafted together with the README pass and shown to the owner; then the owner's publish decision and the final tag, which Claude does not push unasked. Every command the owner is asked to run on a real Mac is run in the VM first, exactly as given. `gsd/v2.1-host-shortcuts` merges to main at milestone end. The CI runs in this phase add to CIFL-01's week of runs with no flake rerun.

## Progress

**Execution Order:** Phases run in numeric order: 24 → 25 → 26.

| Phase | Milestone | Plans Complete | Status | Completed |
|-------|-----------|----------------|--------|-----------|
| 24. CI Reliability | v2.1 | 4/4 | Complete    | 2026-12-04 |
| 25. Mac Shortcuts in Send Keys | v2.1 | 4/4 | Complete    | 2026-12-04 |
| 26. v2.1.0 Release | v2.1 | n/a | Complete    | 2026-12-05 |
