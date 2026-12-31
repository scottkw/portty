---
gsd_state_version: "1.0"
milestone: v3.0
milestone_name: SSH & SFTP
current_phase: 31
current_phase_name: Remote File Preview and Editing
status: executing
stopped_at: "Completed 32-08-PLAN.md (32-04 to 32-08 are done and merged; still open: the findings of 32-REVIEW.md, crash-typing-2s with a large text on a Mac at full speed (31), 31-10 owner checks (M-287: own editor, own server, iPhone); 30-09 owner checks (M-277: own server, iPhone, trackpad); 29-06 owner checks on the iPhone, the other Mac and sleep, so SSHT-07; 28-06 owner checks on the iPhone and the other Mac)"
last_updated: "2026-12-31T17:57:04.000Z"
last_activity: 2026-12-31
last_activity_desc: 32-08 done; the three fixed limits of 31 seen on signed 2.9.33, one timing check to repeat
state_head: 85768d947f8a8e5e5b98eca603346d377b5b6a9d
progress:
  total_phases: 6
  completed_phases: 1
  total_plans: 49
  completed_plans: 44
  percent: 17
---

# Project State

## Project Reference

See: .planning/PROJECT.md (updated 2026-12-28)

**Core value:** A terminal session started on one Mac can be attached to from another Mac (or a browser) over the tailnet, and it survives any idle gap, from minutes to overnight, with history intact.
**Current focus:** Phase 31 — Remote File Preview and Editing

## Current Position

Phase: 31 (Remote File Preview and Editing) — EXECUTING
Plan: 10 of 10 done, the phase isn't verified yet (still open: M-287, the owner's three checks of 31-10, and the accepted limits in 31-RESULTS.md; 30-09 owner checks, M-277: own server, iPhone, trackpad; from earlier phases 29-06 owner checks on the iPhone, the other Mac and sleep, so SSHT-07; 28-06 owner checks on the iPhone and the other Mac)
Status: Phase 27 complete; 28, 29, 30 and 31 wait for owner checks on the first v3.0 test build; all plans of 30 done and verified without a gap (30-VERIFICATION.md)
Last activity: 2026-12-31 — 32-03 done: v3.0.0-rc.1 passes the strict launch gate, and updates from v2.1.0 (in the app, over Finder, by DMG) keep sessions, permissions and saved sign-ins; v2.1.0 often stops at the download, which the release notes have to say. Before that: 31-09 and 31-10 done: previews, editor, hostile files, saving on real servers, Mac editors and every ending are PASS on signed builds in the VM (voiceover PARTIAL, as allowed), and the security review has no open high finding; open for the owner: M-287, M-277, the accepted limits of 31 (F-1 and F-3 among them), text limit 500,000 bytes instead of 1 MB, no SVG preview

Progress: [██░░░░░░░░] 17%


## Performance Metrics

**Velocity:**
- Total plans completed: 110
- Average duration: -
- Total execution time: 0.0 hours

**By Phase:**

| Phase | Plans | Total | Avg/Plan |
|-------|-------|-------|----------|
| 1 | 12 | - | - |
| 7 | 5 | - | - |
| 8 | 6 | - | - |
| 9 | 7 | - | - |
| 10 | 7 | - | - |
| 11 | 10 | - | - |
| 12 | 9 | - | - |
| 13 | 7 | - | - |
| 14 | 14 | - | - |
| 15 | 9 | - | - |
| 16 | 4 | - | - |
| 17 | 12 | - | - |
| 24 | 4 | - | - |
| 25 | 4 | - | - |

**Recent Trend:**
- Last 5 plans: -
- Trend: -

*Updated after each plan completion*
**Per-Plan Metrics:**

| Plan | Duration | Tasks | Files |
|------|----------|-------|-------|
| Phase 1 P01 | 8 min | 3 tasks | 103 files |
| Phase 01 P02 | 26 min | 3 tasks | 103 files |
| Phase 01 P03 | 21 min | 3 tasks | 54 files |
| Phase 01 P04 | 17 min | 3 tasks | 35 files |
| Phase 01 P05 | 9 min | 3 tasks | 32 files |
| Phase 01 P06 | 14m | 2 tasks | 40 files |
| Phase 01 P07 | 15m | 2 tasks | 40 files |
| Phase 01 P08 | 8m | 2 tasks | 25 files |
| Phase 01 P09 | 20 min | 3 tasks | 33 files |
| Phase 01 P10 | 19min | 3 tasks | 60 files |
| Phase 01 P11 | 12min | 3 tasks | 53 files |
| Phase 01 P12 | 12min | 3 tasks | 30 files |
| Phase 3 P01 | 7 min | 3 tasks | 71 files |
| Phase 03 P02 | 28 min | 3 tasks | 15 files |
| Phase 03 P03 | 10 min | 2 tasks | 69 files |
| Phase 03 P04 | 25min | 2 tasks | 13 files |
| Phase 3 P05 | 15min | 3 tasks | 21 files |
| Phase 3 P06 | 53min | 3 tasks | 17 files |
| Phase 4 P01 | 35min | 3 tasks | 67 files |
| Phase 4 P02 | 20min | 2 tasks | 39 files |
| Phase 4 P03 | 35min | 2 tasks | 25 files |
| Phase 4 P04 | 45min | 2 tasks | 28 files |
| Phase 04 P05 | 36min | 2 tasks | 57 files |
| Phase 4 P06 | 11min | 3 tasks | 34 files |
| Phase 04 P07 | 11min | 3 tasks | 7 files |
| Phase 04 P08 | 93 min | 3 tasks | 12 files |
| Phase 04 P09 | 14 min | 2 tasks | 9 files |
| Phase 04 P10 | 8 min | 2 tasks | 6 files |
| Phase 5 P01 | 13min | 3 tasks | 14 files |
| Phase 5 P02 | 12min | 3 tasks | 11 files |
| Phase 05 P03 | 6min | 2 tasks | 3 files |
| Phase 5 P04 | 32min | 2 tasks | 11 files |
| Phase 05 P05 | 18min | 2 tasks | 8 files |
| Phase 5 P06 | 18min | 3 tasks | 7 files |
| Phase 05 P07 | 8min | 2 tasks | 5 files |
| Phase 5 P08 | 12min | 3 tasks | 4 files |
| Phase 05 P09 | 21 min | 3 tasks | 9 files |
| Phase 05 P10 | 16min | 3 tasks | 7 files |
| Phase 5 P11 | 6min | 2 tasks | 5 files |
| Phase 5 P12 | 40min | 3 tasks | 8 files |
| Phase 05 P13 | 39min | 4 tasks | 10 files |
| Phase 05 P14 | 58min | 2 tasks | 2 files |
| Phase 05 P16 | 31min | 2 tasks | 7 files |
| Phase 05 P15 | 20min | 2 tasks | 6 files |
| Phase 6 P02 | 10 min | 3 tasks | 13 files |
| Phase 6 P04 | 95min | 3 tasks | 7 files |
| Phase 12 P01 | 20 min | 2 tasks | 6 files |
| Phase 12 P02 | 2h | 3 tasks | 5 files |
| Phase 12 P03 | 19 min | 3 tasks | 6 files |
| Phase 12 P04 | 16 min | 3 tasks | 10 files |
| Phase 12 P05 | 25min | 2 tasks | 6 files |
| Phase 12 P06 | 35min | 3 tasks | 10 files |
| Phase 12 P08 | 45min | 3 tasks | 10 files |
| Phase 12 P09 | multi-session | 4 tasks | 5 files |
| Phase 13 P01 | ~25m | 3 tasks | 6 files |
| Phase 13 P02 | ~75min | 3 tasks | 9 files |
| Phase 13 P03 | 40min | 3 tasks | 6 files |
| Phase 13 P04 | 12min | 2 tasks | 6 files |
| Phase 13 P05 | 25min | 3 tasks | 8 files |
| Phase 13 P06 | 12min | 3 tasks | 3 files |
| Phase 13 P07 | approx 2h | 4 tasks | 3 files |
| Phase 14 P01 | ~1h | 3 tasks | 14 files |
| Phase 14 P02 | 20m | 2 tasks | 5 files |
| Phase 14 P03 | 35min | 3 tasks | 9 files |
| Phase 14 P04 | 25min | 2 tasks | 12 files |
| Phase 14 P05 | 40min | 2 tasks | 11 files |
| Phase 14 P06 | 10min | 3 tasks | 5 files |
| Phase 14 P08 | 35min | 3 tasks | 13 files |
| Phase 14 P09 | 20min | 3 tasks | 10 files |
| Phase 14 P10 | 35min | 3 tasks | 13 files |
| Phase 14 P11 | 45min | 3 tasks | 18 files |
| Phase 14 P12 | 40min | 2 tasks | 3 files |
| Phase 14 P13 | ~75min | 2 tasks | 1 files |
| Phase 14 P14 | checkpoint run plus Task 3 (about 1 h) | 3 tasks | 6 files |
| Phase 15 P01 | ~10m | 2 tasks | 9 files |
| Phase 15 P02 | 25min | 2 tasks | 9 files |
| Phase 15 P03 | 2 min | 2 tasks | 4 files |
| Phase 15 P04 | 14 min | 3 tasks | 6 files |
| Phase 15 P05 | 8min | 2 tasks | 8 files |
| Phase 15 P07 | 10min | 2 tasks | 2 files |
| Phase 15 P06 | ~15min | 2 tasks | 6 files |
| Phase 15 P08 | 15 min | 2 tasks | 4 files |
| Phase 15 P09 | 50min | 3 tasks | 10 files |
| Phase 16 P01 | 15 min | 2 tasks | 4 files |
| Phase 16 P02 | 8 min | 3 tasks | 9 files |
| Phase 16 P03 | 6 min | 2 tasks | 5 files |
| Phase 16 P04 | 25 min | 3 tasks | 5 files |
| Phase 17 P01 | 13 min | 2 tasks | 10 files |
| Phase 17 P02 | 14 min | 3 tasks | 11 files |
| Phase 17 P03 | 12 min | 2 tasks | 9 files |
| Phase 17 P04 | 17 min | 2 tasks | 7 files |
| Phase 17 P05 | 31min | 2 tasks | 10 files |
| Phase 17 P06 | 36min | 2 tasks | 14 files |
| Phase 17 P09 | 33 min | 3 tasks | 9 files |
| Phase 17 P07 | 16 min | 3 tasks | 9 files |
| Phase 17 P08 | 35min | 3 tasks | 14 files |
| Phase 17 P10 | 35 min | 2 tasks | 10 files |
| Phase 17 P11 | 30min | 3 tasks | 12 files |
| Phase 17 P12 | 43min | 3 tasks | 9 files |
| Phase 27 P01 | 11min | 3 tasks | 10 files |
| Phase 27 P02 | 12min | 4 tasks | 13 files |
| Phase 27 P04 | 205min | 4 tasks | 16 files |
| Phase 28 P01 | 37min | 4 tasks | 39 files |
| Phase 28 P02 | 10min | 3 tasks | 24 files |
| Phase 28 P03 | 20 min | 3 tasks | 28 files |
| Phase 28 P04 | 17min | 2 tasks | 20 files |
| Phase 28 P05 | 20min | 3 tasks | 13 files |
| Phase 29 P01 | 16 min | 2 tasks | 14 files |
| Phase 29 P02 | 61min | 3 tasks | 25 files |
| Phase 29 P03 | 45min | 4 tasks | 45 files |
| Phase 29 P04 | 39min | 4 tasks | 47 files |
| Phase 29 P05 | 53min | 3 tasks | 30 files |
| Phase 29 P06 | 160min | 4 tasks | 18 files |
| Phase 30 P01 | 66min | 3 tasks | 35 files |
| Phase 30 P02 | 36min | 3 tasks | 35 files |
| Phase 30 P03 | 27min | 3 tasks | 22 files |
| Phase 30 P04 | 52min | 3 tasks | 30 files |
| Phase 30 P05 | 78min | 3 tasks | 26 files |
| Phase 30 P06 | 85min | 3 tasks | 33 files |
| Phase 30 P07 | 76min | 3 tasks | 34 files |
| Phase 30 P08 | 298min | 3 tasks | 11 files |
| Phase 30 P09 | 285min | 3 tasks | 13 files |
| Phase 31 P01 | 76min | 3 tasks | 26 files |
| Phase 31 P02 | 18min | 3 tasks | 25 files |
| Phase 31 P03 | 65min | 3 tasks | 26 files |
| Phase 31 P04 | 30min | 3 tasks | 15 files |
| Phase 31 P05 | 60min | 3 tasks | 25 files |
| Phase 31 P06 | 75min | 3 tasks | 46 files |
| Phase 31 P07 | several sessions | 3 tasks | 32 files |
| Phase 31 P08 | several sessions | 3 tasks | 39 files |
| Phase 31 P09 | several sessions | 3 tasks | 26 files |
| Phase 31 P10 | several sessions | 3 tasks | 22 files |
| Phase 32 P03 | about 3 h in VMs | 3 tasks | 5 files |

## Accumulated Context

### Roadmap Evolution
- v3.0 SSH & SFTP roadmap created 2026-12-28: Phases 27-32 (signing and iCloud spike, SSH terminal, reconnect and saved credentials, SFTP browser, remote file editing, sync and v3.0.0 release); 50/50 requirements mapped
- v2.1 Host Shortcuts roadmap created 2026-12-03: Phases 24-26 (CI reliability, Mac shortcuts in Send Keys, v2.1.0 release); 12/12 requirements mapped
- v2.0 Desktop Sharing roadmap created 2026-11-24: Phases 17-23 (spike, self-install, unattended viewing, control, app and iPhone viewers, click-to-share, audio/quality/unlock/release); 39/39 requirements mapped
- Phase 15 added: v1.2 Hardening (close pending v1.2 todos and flakes before milestone close; 2026-11-22)
- Phase 18.1 inserted after Phase 18: Apple Silicon Release Pipeline: REL-01 and Phase 23's release items pulled forward (user approved 2026-11-25); depends on Phase 18

### Decisions

Decisions are logged in PROJECT.md Key Decisions table.
Recent decisions affecting current work:

- [Roadmap v3.0]: Phase 27 (signed test build) blocks only Phase 32 and can run beside Phase 28. Sync route: iCloud key-value if it passes, else synced Keychain items (owner decision 2026-12-28); if both fail, stop and ask the owner
- [Roadmap v3.0]: The SSH terminal (28) comes before saved credentials (29), unlike the research order: typing secrets at ssh's own prompts needs no Keychain or askpass, so a usable SSH tab does not wait on the unproven parts
- [Roadmap v3.0]: The per-tab ssh supervisor and the sync-ready catalog format (stable IDs, modified times, tombstones) are built in Phase 28, so Phases 29 and 32 need no rework or migration
- [Roadmap v3.0]: Any viewer may press Reconnect (owner decision 2026-12-28); a disconnected tab must survive an update (SSHT-08)
- [Roadmap v3.0]: The new entitlements enter the shipping app only in Phase 32; Phases 28-31 must work on a build without them
- [Roadmap v2.1]: Phase 24 (flaky CI tests) runs first, by the owner's decision of 2026-11-28
- [Roadmap v2.1]: The Mac side (HKEY-01..06) and the web viewer (SKEY-01..04) are one phase, 25: a vertical slice proven end to end on a remapped Mac, not a server phase followed by a client phase
- [Roadmap v2.1]: A guest's hello goes out view-only before admission, and control arrives in a later `rights` message, so HKEY-05's allowed-control guests need the field outside the hello (likely on the `rights` message); settle at Phase 25 discuss
- [Roadmap v2.0]: Phase 17 (real-Mac spike) gates the capture-host architecture (research conflict C1) and UNLK-01; Phase 19 is not planned until FEAS-02 is recorded
- [Roadmap v2.0]: Self-install (Phase 18) is independent of the spike and lands before the first release that bundles a capture helper
- [Roadmap v2.0]: Order is own-account always-available viewing in the browser (19), then control (20), app and iPhone viewers (21), click-to-share (22), audio/adaptive quality/unlock/release (23)
- [Roadmap v2.0]: Window share (DESK-05, DCTL-05) ships with control in Phase 20, because window coordinates and click confinement live in the input mapping
- [Roadmap v2.0]: DCTL-04 (last typer holds control ~2 s, physical input wins) ships with click-to-share in Phase 22, where the sharer sits at the Mac while a guest controls
- [Roadmap v2.0]: UNLK-01 sits in Phase 23 with two outcomes: ship it if Phase 17 proved lock-screen capture and typing, else cut it and document "works while awake and unlocked"
- [Roadmap v2.0]: 7 phases at coarse granularity (39 requirements, new media stack, four viewer surfaces, security widening); Phases 20 and 21 can merge if the user wants fewer
- [Roadmap]: Strip-down before rebrand, so the rename (about 179 files reference "agenthub" today) touches the smallest tree
- [Roadmap]: Navigation before rebrand, so help and in-app text are rewritten once against the final UI
- [Roadmap]: NAV-02 (peer sessions in sidebar) ships with Hub removal so GUI remote attach never regresses (it currently lives in Hub remote cards)
- [Roadmap]: Overnight survival is its own phase so the overnight-length test doesn't hold up same-day share verification
- [Roadmap v1.1]: One phase, Phase 7 Hardening, holds all 8 HARD requirements (user-approved; granularity coarse); numbering continues from v1.0
- [Phase 1]: 01-01: Renamed internal/daemon/ipc_nonwindows.go to ipc.go so no *nonwindows* file stays tracked
- [Phase 1]: 01-01: godbus and tailscale/go-winio stay in go.mod as indirect transitive deps (wails linux backend, tailscale safesocket); only direct requires removed
- [Phase 1]: 01-01: release.yml publishes only the signed DMG + checksums.txt; user must re-apply branch protection (build (agenthub, darwin/universal, macos-latest) + playwright) when CI is re-enabled
- [Phase 01]: Web-share guests get no session-menu chevron for any cap; the webFilesEnabled prop and the web bootstrap /info perms probe are removed
- [Phase 01]: RemoteJoinCodeModal and App joinModalForSession keep only 'open-session' and 'hub-modal' intents (dead 'files' intent dropped)
- [Phase 01]: IssueCapabilitiesResponse.homeDir removed from hand-maintained bindings with SessionInfo.homeDir/browseEnabled; Go keeps sending them until 01-03
- [Phase 01]: CodeMirror removed with local pnpm 12; lockfile stays lockfileVersion 9.0, removal-only, frozen install passes
- [Phase 01]: Caps mint only read / read,write; legacy read,files.read tokens stay read-only via whole-token HasPerm(perms,"write")
- [Phase 01]: Kept FilesCORS/FilesPreflight/isAllowedFilesOrigin names (chat CORS), RemoteCapStore + /api/remote-files/caps routes + wrapRelayWithRemoteFiles (remote attach); only comments updated
- [Phase 01]: isRWGated now has no production reader after originAllowedForWrite removal; SetRWGate still written by funnel-write handlers — flagged for later cleanup
- [Phase 01]: wailsapp/mimetype stays in go.mod as // indirect (wails/v2 assetserver imports it)
- [Phase 01]: 01-04: Every session spawns GetShellPath() with exactly -l via an unexported spawnCommand field; tests override with SetSpawnCommandForTest("/bin/cat", nil)
- [Phase 01]: 01-04: CreateRequest drops cli/args; legacy keys are ignored by the plain json.Decoder (T-01-15, asserted by TestHandleCreateSession_LegacyBodyIgnored)
- [Phase 01]: 01-04: Remaining non-test 'opencode' strings (app.go displayNameForCLI, internal/pty/detect.go) left for 01-06 / 01-05 which delete those symbols
- [Phase 01]: 01-04: Tab and hubSessions seed keep cli: 'shell' until 01-07 removes SessionInfo.cli / Tab.cli
- [Phase 1]: 01-05: resolveDefaultShellPath = $SHELL only if absolute, existing, executable, non-directory; else /bin/zsh; shared by GetShellPath display and spawn
- [Phase 1]: 01-05: kept knownShells stale-path filter (drops shell-valued overrides for non-shell keys incl. tailscale), minus Windows names; legacy agent cliPaths keys load as inert data
- [Phase 01]: Status is derived from process state only: running / exited (code 0 or killed) / errored (non-zero); the TS normalizer maps any other value to running
- [Phase 01]: GroupCounts drops the waiting field; Hub attention means errored only
- [Phase 01]: KillSession emits session:status exited (killed sessions read as exited)
- [Phase 01]: 01-07: Frontend reads no cli/cliType; session names fall back to 'shell'; web-share warning gated on enabled && !warned for every session
- [Phase 01]: 01-07: Deleted all agent CSS palettes plus the consumerless .hub-card__chip--agent and .hub-card__badge rules
- [Phase 1]: 01-08: webserver session resolver is (name, status, hostname string, ok bool); /api/sessions/{id}/info 404s on !ok (empty-cliType sentinel removed)
- [Phase 1]: 01-08: pty Session.CLI / CreateRequest.CLI (spawn binary path) kept — internal spawn path, not wire agent identity
- [Phase 01]: 0x35/0x36 are RETIRED relay wire bytes (CHAT-01); read pumps have no case and no default arm, so old clients' inject frames are dropped without a PTY write
- [Phase 01]: ChatPanel isReadOnly state and its /info fetch removed with the inject gesture (sole reader); server-side PTY input gating unchanged
- [Phase 01]: Security fuzz harness (STRP-04): FuzzParseFrame, FuzzInputAbsorberFilter, FuzzSanitizeChatContent, FuzzRequireCapability, FuzzWebServerRoutes plus FuzzVerify; crashers that pin a fixed bug are committed under testdata/fuzz
- [Phase 01]: assetsNoStore returns 404 for non-UTF-8 /assets/ paths (was 500 via fs.Sub ErrInvalid; found by FuzzWebServerRoutes)
- [Phase 01]: 01-10: Exit detection is one app-wide 500 ms watcher (app.go startExitWatcher/checkExits) with no deadline and no cold-start baseline; every session:exit closes the tab and KillSession removes the session, also for tab-less sessions
- [Phase 01]: 01-10: init/retryInit remove sessions already stopped at restore instead of restoring them as tabs
- [Phase 01]: 01-10: SessionCardGrid sort and FLIP reorder deleted with the attention key; the Hub keeps arrival order and group counts are { total } only
- [Phase 01]: 01-10: Daemon derived status and its GetSessionStatus route stay for CLI/web/peers; only the GUI binding and all status display are gone
- [Phase 01]: Every session spawns the constant /bin/zsh -l (sessionShell); $SHELL and legacy shellPath are ignored
- [Phase 01]: loadSettingsFromDisk rewrites settings.json only on an old schemaVersion now that the stale-path filter is gone
- [Phase 01]: sendNotification is the single native notification path; QuitGUIOnly calls it through a.sendNotificationFunc (Phase 6 reuses it)
- [Phase 01]: TailscaleHealth is LocalAPI-only and fail-closed: connected only when tailscaled answers with BackendState Running; the zero value means not connected
- [Phase 01]: The Tailscale poller emits its first result unconditionally (lastHealth nil sentinel) so a launch-time disconnect is reported
- [Phase 01]: tailscaleOff is false while health is null (unchecked, and always in web mode); the NET-01 sentence lives once in frontend/src/lib/tailscale.ts
- [Phase 3]: Module path is github.com/scottkw/portty; all 57 importing .go files rewritten by one sed, zero new gofmt diffs
- [Phase 3]: Portty stores settings, capability.key and daemon.sock in os.UserConfigDir()/portty (0700), fresh start, no migration from the old directory
- [Phase 3]: LaunchAgent label is portty-daemon so it sits beside any old upstream agent
- [Phase 03]: Portty web/peer port is 7444 (tailnet.DefaultProbePort); the daemon binds the same constant the probe dials
- [Phase 03]: Peer discovery requires X-Portty: 1 with 200 or 401 on GET /api/sessions; the probe no longer reads the body, so upstream-app peers are not shown; the header is an identity hint, not authentication
- [Phase 03]: Update check reads scottkw/portty via go-selfupdate Filters matching portty-v<x.y.z>-darwin-universal.dmg; no-release and error paths stay silent
- [Phase 03]: 03-03: tray icons load as one template NSImage with an 18 px and a 36 px rep (18x18 pt each); trayIconBytesForState returns the (1x, @2x) pair, error pair still wins
- [Phase 03]: 03-03: portty-brand/, build/gen_icon.go and build/gen_progress_icons.go deleted; each brand asset has one source
- [Phase 03]: 03-03: scripts/verify-icons.sh uses only sips/cmp/stat; Windows, Linux and ImageMagick checks dropped
- [Phase 03]: 03-04: wails.json name and outputfilename both Portty, giving build/bin/Portty.app; bundle ID app.portty.Portty in both Info.plist templates
- [Phase 03]: 03-04: About Portty uses the native AppKit standard panel via about_darwin.go/.m and the menuShowAbout seam; only credits and a blank build version are passed
- [Phase 03]: 03-04: GitHub Help item and openGitHubCallback removed, not renamed
- [Phase 03]: 03-04: quit-to-menu-bar copy lives in pure quitToMenuBarBody(n) (0/1/n), identifier portty.quit-gui-only, title Portty
- [Phase 3]: 03-05: Web pages change text only (Portty in the system font, no logo or CSS changes); the live /dashboard and /join routes are tested for copy and the CSP header
- [Phase 3]: 03-05: Folder memory key is portty:lastWorkDir with no migration (it resets once to home)
- [Phase 3]: 03-05: Negative test assertions use patterns that never spell the old name out (App.test namespaced theme-key regex)
- [Phase 3]: 03-06: Brand gate is tests/check-brand.sh run from build.yml (bracket-class patterns; exit 0/1/2), not inline negated shell
- [Phase 3]: 03-06: Release DMG is a plain hdiutil UDZO image signed with codesign; no create-dmg or package-manager install; first exercised in Phase 6
- [Phase 3]: 03-06: RELEASE_PUBLISH_TOKEN logic kept, comment only; Phase 6 revisits publishing
- [Phase 3]: 03-06: build.yml context renamed to build (portty, darwin/universal, macos-latest); branch protection re-apply is a manual user step when CI is re-enabled
- [Phase 4]: 04-01: relay.Subscriber.ReadOnly and the webserver HasPerm(claims.Perms, "write") check stay as the capability write gate; only ways to create a view-only link were removed
- [Phase 4]: 04-01: issueCapabilitiesForSession mints one read,write grant; IssueCapabilitiesResponse keeps only writeUrl until 04-02 replaces it with the share switch
- [Phase 4]: 04-01: Section 5 Category J (share warning GUI switch) left for 04-05
- [Phase 4]: 04-02: Share state is one in-memory daemon record per session behind GET/PUT /sessions/{id}/share; the share server runs exactly while a record exists (no boot server, no LAN fallback)
- [Phase 4]: 04-02: A taken share port is ErrPortInUse (port_in_use), never a random port; only EADDRINUSE maps to it
- [Phase 4]: 04-02: App share bindings return ShareResult with errorCode (daemon codes, start_failed/stop_failed, unavailable for GetSessionShare) and never throw
- [Phase 4]: 04-02: Key regeneration re-mints every share link; exit and kill drop the record via unshareLocked
- [Phase 4]: 04-02: vmpreview build tag fakes Tailscale on 127.0.0.1:7444 for the Tart VM; check-brand.sh fails if it reaches .github, build.sh or scripts
- [Phase 4]: Peer capability route returns the share record's existing token (one token per share); GET falls through to 404
- [Phase 4]: Revoke order everywhere: ClearGrants, DisableSession, RevokeWebViewers(relay.CloseReasonShareStopped), then Stop; key regeneration clears grants before kicking
- [Phase 4]: Same-account meta 200 carries no X-Portty marker; only the 403 refusal does
- [Phase 4]: POST /peers/connect is the one viewing-side path for CLI and GUI: host from tailscaled's peer list, base URL from the peer's DNS name, cap stored in the daemon
- [Phase 4]: FetchPeerSessionsMetaWithClient returns (sessions, MetaStatus, error) so a refused port maps to not_sharing
- [Phase 4]: portty attach resolves a bare argument as a local session first, then a host; host:session is always remote
- [Phase 04]: 04-05: SharePopover takes a shared prop (webEnabled from the poll) so it never flashes off and follows shares made from the sidebar or CLI while open
- [Phase 04]: 04-05: The Share popover stays open when Tailscale drops and shows the reason; turning Share off still works
- [Phase 04]: 04-05: The popover VM check is TESTING.md M-81 (M-78 was taken by 04-02); M-82 covers Tailscale-off share controls
- [Phase 04]: 04-05: Sidebar's Other Macs GlobeAltIcon is kept (peer-group icon, not a removed exposure icon)
- [Phase 4]: 04-06: Clicking the row of an open working peer tab only activates it; ConnectPeerSession runs for a new or connect-failed tab
- [Phase 4]: 04-06: Removal gate narrowed after dry run: TS 'public write' fields and the kept read-only capability model are not removed features; legacy settings fixture out of scope
- [Phase 4]: 04-06: No vmpreview WhoIs fake: M-79's browser path is cap-gated, only meta and peer-cap routes use WhoIs
- [Phase 04]: 04-07: UAT gap 1 root cause not pinned in-process; H-grid and H-net need the 04-08 log and M-83 live repro
- [Phase 04]: 04-07: Hub.ReconnectPreamble strips reply-eliciting terminal queries (liveEmuQueryStripPattern, now with XTVERSION and kitty CSI ? u) so a joining terminal never types answers into the shared shell
- [Phase 04]: 04-07: 32 KiB coder/websocket read limit drops proxied joiners on long sessions; deferred (deferred-items.md)
- [Phase 04]: 04-08: the detached daemon logs to daemon.log (0600, one rotation per start) in its config dir; viewer-diag lines on host and viewing Mac give live evidence for UAT gap 1 (M-83)
- [Phase 04]: 04-08: proxy log errors strip the whole upstream query before redacting the raw token (redactCapTokenFromError alone left cap=<redacted>)
- [Phase 04]: 04-08: relay.DiagID shortens session IDs for viewer-diag lines in hub, webserver and proxy
- [Phase 04]: 04-09: share server session info returns magicDNSLabel(h.Domain), the tailnet short name, not the OS hostname, so the browser stop banner matches the GUI and CLI (UAT gap 2)
- [Phase 04]: 04-09: user decision 2026-11-17 (UAT gap 3) Button opens when shared: with Tailscale off, shareDisabled = tailscaleOff && !activeShared; unshared stays aria-disabled, daemon still refuses share-on
- [Phase 04]: 04-10: relay.ViewerReadLimit = 4 * DefaultScrollbackBytes (1 MiB) on the viewing daemon proxy upstream conn and in attach.AttachSession; share server, local relay and proxy clientConn keep the 32 KiB default (guest-input DoS guard). Raw-ring preamble is hard-capped by the ring; the wrapped-ring RenderSnapshot bound is estimated, not enforced (UAT gap 4)
- [Phase 5]: 05-01: Hub.Join is the single replay builder; Replay.Frames() emits grid-follow-on sequence Meta{replay}, <=16 KiB chunks, Meta{offset} for both servers
- [Phase 5]: 05-01: Run records and broadcasts under emuMu so Join is exactly-once; Join strips/chunks outside the lock
- [Phase 5]: 05-01: client resume position = offset meta + len of every later MsgOutput frame (type byte included)
- [Phase 5]: 05-02: Heartbeat returns false (no reap log) when a ping fails because the handler ctx ended
- [Phase 5]: 05-02: no WebSocket heartbeat on the loopback relay or the proxy's client side; only the share server (toward viewers) and the proxy (toward upstream) ping
- [Phase 05]: 05-03: scrollback history is a hub-owned rendered-line ring (10,000 lines / 4 MiB, memory only) drained from the emulator after every write; ESC[3J and RIS empty it; resize pushes visible rows before the rebuild
- [Phase 05]: 05-03: wrapped full replay = history CRLF + all Height() rows CRLF-joined + CUP + ascending DEC mode restores (never 47/1047/1049/2048); intact-ring raw replay unchanged (#109)
- [Phase 5]: 05-04: watchdog death and wake events dial at once (no backoff for that attempt); ordinary closes back off
- [Phase 5]: 05-04: stale-socket detection uses a generation counter, since this.ws still points at the dead socket during the async beforeReconnect
- [Phase 5]: 05-04: hot-swap 'never term.reset()' guard allows exactly the onReset full-replay line
- [Phase 05]: 05-05: ConnectPeerSession no_such_session maps to the stopped-sharing banner (mid-gap the daemon cannot tell Share-off from session-ended)
- [Phase 05]: 05-05: the pre-redial hook never touches tab state, so the guest view keeps its key and xterm buffer across reconnects
- [Phase 5]: 05-06: CLI watchdog measures silence on the wall clock (UnixNano) so a Mac's sleep counts; a healthy socket may be redialed once after wake (cheap delta)
- [Phase 5]: 05-06: stdin chunks read while disconnected are stamped stale and dropped (besides draining in the gap), so gap keystrokes never reach the shell
- [Phase 05]: 05-07: the share-removal gate's /join route pattern skips an underscore so TESTING.md can name internal/relay/join_test.go
- [Phase 05]: 05-07: VERF-01 rows are accelerated stand-ins; M-84/M-85 deferred-capable, gate decision left to the user at verification
- [Phase 5]: 05-08: Join sends no delta or raw replay across a genuine host resize (geomEnd); the first resize from the unknown grid keeps the #109 raw replay
- [Phase 5]: 05-08: rendered replays never restore 2026 and re-print the last-column cell when the host cursor is in pending wrap (inferred; vt hides atPhantom)
- [Phase 05]: 05-09: openWebSessionTab decides add-or-update inside setTabs(prev => ...); handleOpenRemoteSession has a per-session in-flight guard
- [Phase 05]: 05-09: ErrorBoundary per terminal tab, around WebShareSessionView (resetKey=activeId) and at the root; fallback is fixed copy, log is label + error.name only
- [Phase 05]: 05-09: VM GUI checks read the Accessibility tree (~/ptest/axdump) because WebKit in the Tart VMs cannot paint into screencapture
- [Phase 05]: 05-10: pure-Go wake detector (internal/wakewatch: wall-clock tick gap + routable interface addresses) supersedes 'no NSWorkspace wake hook'; user approved 2026-11-17
- [Phase 05]: 05-10: a wake-triggered redial restarts the backoff at attempt 0; a wake probe drops only a ponged socket silent for ProbeGrace (5 s); WakeMinGap 5 s caps wake actions
- [Phase 5]: 05-11: Pin Go toolchain go1.26.11 (go.mod toolchain line + build.sh GOTOOLCHAIN export + //go:build go1.27 guard in package main); tailscale.com v1.98.3 JSON breaks on Go 1.27 and GOTOOLCHAIN=auto never downgrades. Remove guard and pin together after TestTailscaleJSON_FormatTagCanary passes on the new Go
- [Phase 5]: 05-12: guest resets and host grid changes go through xterm's write queue (RIS write, resize inside an empty write's callback), never the synchronous reset()/resize()
- [Phase 5]: 05-12: guest scale fits the container content box; guest element width = max(contentW / scale, grid width) so xterm's scrollbar sits at the pane edge
- [Phase 05]: 05-13: Go wake/network detector reaches guest views as Wails system:wake, bridged in App.tsx to window 'portty:wake'; RelayClient never imports the Wails runtime
- [Phase 05]: 05-13: a system wake redials even in a hidden window and restarts the backoff (attempt = 0); one wake action per 5 s across the Wails event and the browser's watchdog tick gap
- [Phase 05]: 05-13 (folded todo): peer poll every 5 s while visible, 30 s while hidden, immediate on focus/visible/wake, one fan-out at a time
- [Phase 05]: 05-14: R6 FAIL recorded, not fixed: nothing respawns the viewing Mac's daemon, so its GUI tab and CLI retry forever; respawn point left to the orchestrator
- [Phase 05]: 05-14: ECONNREFUSED question answered as matrix row R9 (PASS): no transient condition made the host refuse, only a real host-daemon stop or reboot did
- [Phase 05]: 05-16: viewing-Mac daemon respawns in-process from the GUI tray poller (serialized, 10 s to 2 min backoff, daemon:error on the 3rd attempt) and the portty attach re-auth; no launchd agent
- [Phase 05]: 05-16: the NAV-01 session poll refreshes relayPort (only after init, never to 0) so new local tabs reach a respawned daemon
- [Phase 05]: 05-15: TESTING.md reconciled for 05-08..05-16 (Go 123, vitest 86, total 217); Go commands run with GOTOOLCHAIN=go1.26.11; M-88..M-90 added; five gap-source todos completed
- [Phase 6]: 06-02: Service.Check is serialized by its own mutex (a second check waits, then runs as a cheap 304); busy covers only downloading and verifying
- [Phase 6]: 06-02: update cadence is an hourly tick checking when 24h of wall clock passed since the last completed check, so sleep does not stretch it; failures retry on the next tick
- [Phase 6]: 06-04: TestUpdateDefaults_ReleaseBuild lives in a !vmpreview file; the VM-only fake update feed reuses the vmpreview tag guarded by check-brand.sh
- [Phase 6]: 06-04: M-92 VM checks U-01..U-06 PASS with a real notarized same-team DMG (no verify bypass); notification delivery is left to M-93 on the notarized release
- [Phase 12]: 12-01: previewfile.Open takes maxBytes as an argument so it imports no module package; CleanPreviewName lives in relay (wire contract), not previewfile
- [Phase 12]: 12-02: zsh shim script is RESEARCH Pattern 1 verbatim; zshEnv returns nil and logs 'zsh shim:' on any failure so the session keeps the user's startup files
- [Phase 12]: 12-03: OSC 7 parsed by our own emulator handler (not vt's WorkingDirectory callback) and keyed to absolute output rows (History.Pushed + scrollback + cursor Y); log capped at 1024 records / 64 KiB, carried in HubState.Cwds and HistoryPushed
- [Phase 12]: 12-04: capability bit set in Hub.Join; outcome code 'missing' covers every non-notice open failure; path-click log line carries outcome and byte count only
- [Phase 12]: 12-05: read-only path clicks refused in the share pump, the relay pump and Hub.PathClick on purpose; PathClickAPI 4 documents the feature, viewers follow the replay-meta bit
- [Phase 12]: 12-06: bare-form path links may not start with ~ and anchored ones need a non-slash after the prefix (~user/x.png and // are not links)
- [Phase 12]: 12-06: path notice is cleared when another banner takes the slot and hidden while the pane is inactive, not only dropped on arrival
- [Phase 12]: 12-08: desktop peer tabs follow this Mac's own webLinks and webLinksConfig only (user-ratified 2026-11-21); no CORS header, no cross-origin config fetch
- [Phase 12]: 12-08: link refresh guards on xterm Linkifier _activeLine (_lastBufferCell is not an own property before the first hover); pin test hovers first
- [Phase 12]: 12-09: Phase 12 approved on the VM re-run; C-08 ssh localhost, C-06 desktop underline and Claude Code are manual checks for the user's own Macs (M-133, M-131, M-132); F-1 and F-2 are todos, not blockers
- [Phase 13]: Hop-1 URL host is the stored base URL host (hostname:port) so the stub-host tests and production share one path
- [Phase 13]: Stream-close revocation requires the close to come from the peer side, so a local webview close frame cannot revoke forwards
- [Phase 13]: Forward refuses request targets over 8192 bytes or not starting with / (414/400) so a long URL cannot close the forward via the host's identical 403
- [Phase 13]: 13-03: one shared HTTP/1.1 transport for the host port proxy; its dialer ignores the URL host and takes only a validated port
- [Phase 13]: 13-05: a consent answer to the consent-true call ends in the unreachable notice, never a second sheet
- [Phase 13]: 13-06: re-share steps use a real POST /peers/connect against the host's share server, with a second shared session keeping the share server up so only the grant revoke can end streams
- [Phase 13]: Phase 13 approved on the real-machine run: all nine rows L-00..L-08 PASS (user, 2026-11-22: approve)
- [Phase 13]: UI-1 (a different tailnet user) accepted as automated-only; UI-2 (real Vite or webpack HMR) is a check on the user's own Macs (M-140)
- [Phase 13]: G-1 (internal/pty TestKillClean_NoOrphans, one gate FAIL) recorded as the known flake; a re-run alone with -count=5 passed
- [Phase 14]: 14-01: no WhoIs verdict cache; every gated request does its own StatusWithoutPeers and WhoIs (measurement is M-149 in 14-12, decision at 14-14)
- [Phase 14]: 14-02: a bare ESC ending a MsgInput frame is forwarded at once by InputAbsorber.Filter; the only accepted cost is a reply split exactly between ESC and the introducer (pinned by test, T-14-09); IsUserInput unchanged so a lone Esc does not claim the grid
- [Phase 14]: 14-03: requireSameUser's body lives in sameUserStatus (0/403/503); requireSameUser and requireSameUserPage are thin writers over it
- [Phase 14]: 14-04: shareInfoVerdict's X-Portty marker parameter is required so a forgotten call site fails tsc; CLOSE_REASON_OTHER_ACCOUNT is client-only
- [Phase 14]: 14-05: CSP Amendment 4 is exactly manifest-src 'self'; manifest has no start_url or id; icon is full-bleed opaque RGB derived from appicon.png
- [Phase 14]: 14-06: vmwhois keeps the real tailnet server and changes only the WhoIs answer via $HOME/p14/whois-mode (other/pass/fault, unknown fails closed); this Mac's own node always passes
- [Phase 14]: 14-08: the unreachable banner always carries Reload on a phone; reconnecting only while connectStuck
- [Phase 14]: 14-10: KeyBar disarms Ctrl before send so the input transform never double-maps bar bytes; canWrite undefined (info failed) shows the bar
- [Phase 14]: 14-11: pinch setSize sends deltas against the size the pinch last asked for (pinchSizeRef), because the rendered fontSize lags between renders
- [Phase 14]: 14-11: the stuck-viewport heal hides the root, forces reflow, and restores display next frame; [ASSUMED] on iOS 26 standalone until 14-13
- [Phase 14]: 14-12: nothing decided in the evidence plan; two gate flakes (pty G-1, linkifier), the P-04 cache rule (estimate 82.8 ms, largest p95 6.88 ms) and the vim 1.1 s timeoutlen note go to 14-14's checkpoint
- [Phase 14]: 14-13: S-02 keyboard inset recorded FAIL on its literal 8 pt criterion (bar 85 to 117 pt above keyboard, Safari form-assist bar and URL pill between); 14-14 judges it
- [Phase 14]: 14-13: S-04 passed, the Home Screen launch URL keeps session and cap; icon lands in the App Library only on a fresh device and dies with the share (S-07)
- [Phase 14]: 14-14: Phase 14 verdict approved with S-02 accepted as a limit (iOS form-assist bar, user decision 2026-11-22); CSP Amendment 4 approved; UI-A accepted, UI-B keep uncached, UI-C accepted
- [Phase 15]: 15-01: watchResize takes a reserve func so rows-1 is tested through the real SIGWINCH loop; Bar.ReservedRows is 1 only once Start sized the terminal
- [Phase 15]: 15-02: Session.reaped is set explicitly after cmd.Wait, never inferred from ExitCode; killSession skips signals and a second Wait on a reaped session
- [Phase 15]: 15-02: todo 2026-11-20 items 2 and 3 documented at HubManager.Shutdown and closeSessionFiles, not fixed (no caller today)
- [Phase 15]: Daemon socket: chmod 0600 after listen (fails closed), not a umask change; takeover tightens the inherited socket after COMMIT, log-only on failure
- [Phase 15]: 15-04: F-1 fixed in row numbering (History.Skip in the ED 3 handler); Hub.PathClick and cwdLog.at unchanged
- [Phase 15]: 15-04: linkifier test keeps one 20 ms sleep for the no-input window; all other waits use vi.waitFor
- [Phase 15]: 15-05: ended peer tab flag lives on the Tab (survives panel remount); no_such_session maps to ended only after the session-ended close, not_sharing/forbidden stay share-stopped
- [Phase 15]: 15-07: refused share port (ECONNREFUSED) is reachable with zero sessions via MetaRefused; timeout stays unreachable; no grace; no IP retry on refusal
- [Phase 15]: 15-06: update notification click shows window plus existing banner via update:show; never starts a download; delegate registered at launch
- [Phase 15]: 15-08: takeover pid check uses its own seam takeoverPeerPID (never peerPID); a LOCAL_PEERPID lookup error refuses, never trusts HELLO-OK
- [Phase 15]: 15-08: fdpass.rightsFromOOB walks control messages one at a time and never closes; Recv's close loop frees each fd once
- [Phase 15]: 15-09: Phase 15 adds no test files; TESTING.md counts stay 174/122/10/1 = 307; Category BF M-152..M-155 recorded as not yet run (M-155 is a ship blocker until it passes in the VM)
- [Phase 16]: D-01: unknown leading flags exit 2 with usage; GUI allowlist is exactly -psn_*, -NS*, -Apple*; --version/-v map to the version command
- [Phase 16]: kill and rename resolve their session argument with lookupSession (name, ID, unique prefix); ambiguous names touch nothing
- [Phase 16]: 16-02 IN-03: guard History.Skip with !emu.IsAltScreen() only; Clear() left unchanged
- [Phase 16]: 16-02 IN-06: optional ping hook lives in dialResumePing; dialResume wraps it with a nil hook (Go has no optional params)
- [Phase 16]: 16-02 DoS-bound vitest tests: 30 s per-test timeout, inputs and assertions unchanged
- [Phase 16]: 16-03: PREV-02/PREV-04 recorded on 11-10 and MOB-01..05 on 14-14 as requirements-completed, each citing its passed VERIFICATION.md inline; selection-offset todo triaged as already fixed at 7a37bfb4
- [Phase 16]: IN-05 stays open: M-152's relaunch step is not the cold launch-from-notification path; PathClickAPI removal recorded in the TESTING.md note, not the Phase 15 disposition
- [Phase 17]: 17-01: FEAS-02 decision rule committed verbatim in 17-SPIKE-MATRIX.md before any probe ran
- [Phase 17]: 17-01: spike serve calls startEncoder separately from startSource (the planned startSource signature has no bitrate)
- [Phase 17]: 17-01: viewer page served no-store with no referrer because the token is in its URL; /report treats a null frameJpeg as absent
- [Phase 17]: 17-02: spk_sck_start sizes and recreates the VideoToolbox session at the real capture size, leaving server.go untouched
- [Phase 17]: 17-02: forceKeyframe calls spk_request_refresh, re-sending the cached picture as an IDR while a stream runs (PLI, FIR, viewer join)
- [Phase 17]: 17-02: probe-loop --stream starts one SCStream once and never restarts it, so a failed or stopped stream is observed, not re-prompted
- [Phase 17]: 17-02: bare spike prints usage and exits 0 (the plan's own verify pipes it into grep under pipefail)
- [Phase 17]: R00 GO in the Tart guest (macOS 27.2, 26B123): SCK frames, IOSurface and a hardware H.264 session work, so capture-dependent rows stay in the VM and only R18 and R20 route to host-run
- [Phase 17]: R10 GO: Screen Recording grant and designated requirement survive a same-identity rebuild and RENAME_SWAP; macOS 27.2 also raises a bypass-private-window-picker prompt once per bundle (characterise in R19)
- [Phase 17]: 17-04: R02 is GO although the helper holds two TCC identities (Screen Recording on the parent bundle app.portty.spike, Accessibility and PostEvent on the helper path); R09-A counts 3 Settings entries for the FEAS-02 tiebreaker
- [Phase 17]: R06 SSH nohup respawn recorded NO-GO: tccd's subject is sshd-keygen-wrapper and the no-grant control got SCError -3801; R07-B launchd kickstart is GO so DAEMON-RESPAWN holds
- [Phase 17]: R09-B counts 3 Settings entries (Screen Recording, Accessibility, Login Items), equal to R09-A; the daemon needs one TCC key (Bundle ID), the helper two
- [Phase 17]: 17-06: R15 and R17 GO for both shapes with the display held awake; the unaided lock loses the SCK stream at about 31 s (SCError -3815) when the guest display turns off
- [Phase 17]: 17-06: provisional FEAS-02 outcome in-daemon by row 7, Pipeline shape: daemon; R16-B PARTIAL (typing unlocked 2 of 3 daemon attempts, 3 of 3 helper attempts)
- [Phase 17]: 17-09: R21 GO (AudioConverter Opus at 960 frames per packet, SCK delivers system audio in the guest); R19 PARTIAL (monthly prompt is the picker-bypass dialog on a fresh start with an aged approval, frames flow under it, a replayd restart silently freezes a running stream, so a zero-frame check alone cannot detect expiry)
- [Phase 17]: 17-07: R01-vm is PARTIAL on a DERP-relayed tailnet path (SC1 clause not shown); R11 lite and full, R22 and R23 GO; viewer.html sends null when canvas readback fails
- [Phase 17]: 17-08: R12 Chrome and R13 Wails web view are GO over the tailnet in both ICE modes; the shell's Local Network prompt names SpikeShell and, while unanswered, leaves media at ICE new (real Portty app prompt is a Phase 21 check)
- [Phase 17]: 17-10: R18-vm is NO-GO against its own criterion: display sleep ends the SCK stream (-3815) and wake does not bring frames back; no restart-after-wake flag added
- [Phase 17]: 17-10: host-run exits before serving when Screen Recording is not granted; typing needs --allow-input and a listed keycode, refused at parse time otherwise
- [Phase 17]: 17-11: R14 GO; iOS Safari and Home Screen start video only from a user tap, so the DVWR-03 iPhone viewer must start playback from a tap
- [Phase 17]: 17-11: host Screen Recording not approved within 120 s; R01-host, R18-host, R20-host and base rows R01, R18, R20 PARTIAL (user-skip, user-not-approved); host revoked and proven clean
- [Phase 17]: 17-11 session 2 (user added the grant by hand): the host-run spike crashed at about ready+66 s (SIGTRAP on the main thread in spk_app_run, native frame unknown); R20-host numbers for 20 s of motion (hardware AVC, 2560 x 1664, 29.10 fps, latency mean 12.69 ms, own CPU 29.6 percent, SSIM 0.999024), R01-host pings DERP both times and no viewer report, R18-host not reached; all three stay PARTIAL; host revoked, no app.portty.spike TCC rows left
- [Phase 17]: 17-11 session 3 (after the nil-font fix bf95b9a6): full 180 s host run completed, no 'chart text skipped' line; R20 GO (hardware AVC, 2560 x 1664, 60 s motion at 29.15 fps, latency mean 12.85 ms, own CPU 27.0 percent, SSIM 0.999327); R18 NO-GO (stream ends with -3815 0.7 s after display sleep and does not return after the wake; on battery the Mac idle-slept 5.5 s after the display); R01 PARTIAL (1853 frames decoded from the real Mac, but DERP both pings); host revoked, no spike TCC rows left
- [Phase 17]: FEAS-02 DECIDED: capture host in-daemon (rule row 7); capture, encode and WebRTC serve run in the existing daemon on its legacy LaunchAgent, one TCC identity, no helper bundle
- [Phase 17]: CLI respawns the daemon only through launchd (launchctl kickstart, R07-B GO); an SSH-started daemon is attributed to sshd-keygen-wrapper (R06 NO-GO)
- [Phase 17]: UNLK-01 feasible (R15-R17 GO): ship, not cut
- [Phase 17]: 17-12 host tccutil proof accepted from 17-11 session 3 revoke (user reply: accept); permission system refused the host reset in 17-12
- [Phase 20]: planned 2026-11-26 while Phase 19 executes: 11 plans in 7 waves (UI-SPEC approved); 20-09 gated on 19-12 and 19-15, 20-10 on 19-13 and 19-14, 20-11 on 19-16 (SUMMARY.md preconditions); M-NN numbers computed at execution after Phase 19's
- [Phase 21]: planned 2026-11-26 while Phase 20 is unbuilt: 13 plans in 8 waves (UI-SPEC approved); 21-01..21-07 ungated, 21-08..21-13 gated on Phase 20 SUMMARY.md preconditions (20-01/02/05/06/07/08/09/11); M-NN numbers computed at execution
- [Phase 22]: planned 2026-11-26 while Phases 20 and 21 execute: 13 plans in 10 waves (UI-SPEC approved); 22-01..22-03 runnable now, 22-04..22-13 gated on 20-/21- SUMMARY.md preconditions (20-04/05/07..11, 21-07..13); arbiter fails closed on an unhealthy tap; M-NN numbers computed at execution
- [Phase 23]: planned 2026-11-26 while Phases 20 to 22 are in flight: 16 plans in 13 waves (UI-SPEC approved). Every plan hard-gated by `test -f` on upstream 20-/21-/22- SUMMARY.md files. User checkpoints: VM permission clicks (23-09), rc.1/rc.2 tag pushes (23-13), owner real-Mac session incl. M-177 rc.1 to rc.2 upgrade before publish (23-14, conditional libopus decision), publish decision and v2.0.0 tag (23-15), post-publish owner rows (23-16). Checker passed on iteration 2 (0 blockers, 0 warnings)
- [Phase 23]: 23-14/23-15: owner waived the office-Mac one-hour soak (M-232): "Go with the VM soak as proof and move on"; VM H-03 is the SC5 soak evidence
- [Phase 23]: 23-15: owner decided "Let's go ahead and publish v2.0.0"; Claude pushed the v2.0.0 tag at 17406ffb on that approval (the plan said only the user pushes it); rc numbering ran to rc.9
- [Phase 23]: 23-16: R-21 covers R-08..R-11 (R-11 via Checker.Latest on the real releases/latest JSON, not TestReleaseJSON); V-01, V-02, M-93 step 3, M-172 step 4 and M-171 not run, human_needed; M-169 part 2 waits for the release after v2.0
- [Phase 27]: The launch gate is one script in both workflows; build.yml signs the canary ad-hoc
- [Phase 27]: release.yml does not pass PROFILE until Phase 32, and build/entitlements.plist is unchanged
- [Phase 32]: 32-03: the launch gate keeps its 30 s; in the first minutes of a new guest macOS looks at a new copy for up to 35 s, so a "no answer" there is repeated, "killed" never
- [Phase 32]: 32-03: managed-read is PARTIAL: a running program doesn't see a managed setting change, so 32-05 reads none and its text names an organization that may block iCloud (UI-SPEC's "If it fails")
- [Phase 32]: the list in iCloud gets no encryption of its own (owner, 2026-12-31); the README says what is synced and that Apple could read it
- [Phase 31]: of 13 limits the owner had three fixed and accepted ten (2026-12-31), 500,000 bytes instead of 1 MB among them
- [Phase 27]: Every restricted claim needs a Developer ID profile of the team that allows it, lasts a year and lists the signing certificate
- [Phase 27]: Portty Probe writes to iCloud and the Keychain only when its signature carries the entitlement
- [Phase 27]: A new value of the other Mac with an old echo is one-way, never a pass
- [Phase 27]: The release certificate and its issuer (Developer ID G1) expire 2027-02-01; a new G2 certificate comes before the profiles, and the CI certificate secrets must be replaced before that date and before the first v3.0 tag (27-03 amendment)
- [Phase 27]: Releases stay on GitHub's Macs (file checks stop a wrong profile; a surviving canary is reported); before each final release the candidate is opened in the VM with SIP on
- [Phase 27]: macOS does not kill a profile of another App ID (27.3, SIP on): only verify-launch.sh --static refuses it, so 27-06 M-245 must not say it is killed
- [Phase 28]: A session is locked (no path click, no port grant) unless its command is /bin/zsh; the lock comes from CLI, never from the SSH data
- [Phase 28]: The ssh-run flags are a contract between builds: only add
- [Phase 28]: An Include only ssh can expand (% token or ${VAR}) makes the config status partial, so no host is called 'not listed' on a guess
- [Phase 28]: A very long config alias shows 'From ~/.ssh/config' on hover, not its full name: the UI-SPEC's exact title wins over its long-text line
- [Phase 28]: connections.json that repeats a JSON name, has invalid UTF-8 or is a dangling link counts as unreadable and is never written
- [Phase 28]: A saved connection stores keyFile only with Key File authentication
- [Phase 28]: In a newer file, an invalid saved row with no session does nothing on click
- [Phase 28]: In a locked (SSH) session the input filter removes clipboard content from the outgoing bytes; a selection name that is not base64 does not end the removal
- [Phase 28]: Viewers learn that a session is SSH from the replay meta (ssh: true); a peer tab's snapshot keeps it
- [Phase 28]: A config ssh can't evaluate connects nowhere; known hosts thrown away with /dev/null or none are replaced by the normal file, per host
- [Phase 29]: 29-01: a lost SSH link is the sign-in marker, exit 255 and one of ssh's loss lines; the next attempt is an exec of the installed program in the same process
- [Phase 29]: 29-01: keepalive 15 s x 3 is a default below the user's ssh config, so their own value wins
- [Phase 29]: The file-based login Keychain answers ssh on a signed build with nobody at the screen and across an update (M-257 proof=PASS): 29-04 and 29-05 run as planned
- [Phase 29]: Delete Connection removes the Keychain item before the record; a refused Keychain delete keeps both
- [Phase 29]: Reconnect is a request the host accepts only from a writer while the link is lost; it never types
- [Phase 29]: A deleted connection, or a host gone from an ssh config read in full, can't reconnect; an unknown link state shows no banner
- [Phase 29]: A passphrase is offered only when ssh asked for it fewer times than NumberOfPasswordPrompts
- [Phase 29]: The daemon writes Never to the connection itself; a file it can't write leaves the question open
- [Phase 29]: The other Mac's save route refuses any Origin or Sec-Fetch header, also with a write capability
- [Phase 29]: ssh's own LogVerbose line names the accepted key, so the plan's narrower fallback rule was not needed
- [Phase 29]: A saved key is served by an agent inside the tab's supervisor; that tab uses no other ssh agent and forwards none
- [Phase 29]: Keychain items carry a readable note (target and key file) for the sheet; the app process never reads a secret
- [Phase 29]: Signed builds prove the phase in the VM (39 PASS, 3 PARTIAL); owner-iphone, owner-other-mac and owner-sleep are open, so SSHT-07 stays open
- [Phase 29]: Portty waits 250 ms after another viewer's Reconnect before it drops typed input, so a late Return never reaches the new shell
- [Phase 29]: A program takes the size a banner leaves with the next key (INPT-06); the rule stays
- [Phase 30]: All six WebKit facts passed in the VM, so no fallback of 30-UI-SPEC is in use; a list prevents only the keys it knows, plus Esc and Space (30-01)
- [Phase 30]: The page names SFTP folders and items by ID only; the raw names stay in the app's Go part (30-01)
- [Phase 30]: One ssh start (prepare) serves the terminal and SFTP; a question reaches a dialog only from Portty's own helper below that tab's ssh, and saved secrets keep Phase 29's stricter check (30-02)
- [Phase 30]: Go sends an SFTP tab's whole state on every change (sftp:state); the page answers questions by number (30-02)
- [Phase 30]: The question to save an SFTP tab's sign-in lives and is answered in the app; no socket, route or other viewer sees it (30-03)
- [Phase 30]: An SFTP tab's state carries the server of its newest attempt; a changed host key at a reconnect takes the list away, every other failure keeps it (30-03)
- [Phase 30]: One routine writes every file (part file, last look, swap); the whole new file that a cut in the gap leaves is never removed, only named (30-04)
- [Phase 30]: A transfer's question is state on its row and stays on show until it is over; Skip is the default, Replace and Merge never; Start and Retry hold the lock of the count of unfinished transfers (30-04)
- [Phase 30]: Closing an SFTP tab, quitting and installing an update ask before they end a transfer; the count and the refusal of new ones share one lock, and a logout asks nothing but clears up (30-05)
- [Phase 30]: The end of all SFTP tabs takes at most 4 s, because an installer kills the app 5 s after SIGTERM (30-05)
- [Phase 30]: A drop counts only when the place under the pointer still means what the ring said; what changes under a pointer that stays is no target (30-06)
- [Phase 30]: Go uploads a dropped path only when macOS had it as a file in the last drag (30-06)
- [Phase 30]: No link can be dropped anywhere in the Mac app: Wails reads links as paths and crashes on one without a path (30-06)
- [Phase 30]: A delete on a server names the number of its question, takes the question once, and takes only what still has the kind it had; names the user or a transfer gave since are left alone (30-07)
- [Phase 30]: The home folder on a server is found by real paths, and by name and look for disks that show a folder twice; when a real path can't be had nothing is deleted (30-07)
- [Phase 30]: On the Mac there is no way to delete but the Trash, also not after the Trash refused (30-07)
- [Phase 30]: New files onto an exFAT disk of a Mac server fail and stay so until the owner decides: macOS's sshd renames with a hard link, and the fix changes a write rule (30-08)
- [Phase 30]: Measured at 50 ms per round trip: 1,000 small files take 493 s up and 547 s down, twice as long as scp; several at once are advised before the release. Deleting is as fast as sftp (30-08)
- [Phase 30]: Several items for the Trash: the last follows 2.5 s after the others, so that Finder's Put Back works for all; a process for each item was tried and lost 1 in 10 (30-09)
- [Phase 30]: The fixes after 30-08 hold on a signed build: new files onto a Mac server's exFAT disk work, and 1,000 small files at 50 ms take 119 s up and 92 s down, scp -r 207 s (30-09)
- [Phase 31]: Text of a server opens up to 500,000 bytes, not 1 MB: typing at 1 MB was too slow in the VM (31-RESULTS big-text)
- [Phase 31]: No preview for SVG from a server, it opens as text: a 1.6 KB file stopped the window for 72 s; other pictures up to 100 million pixels (31-RESULTS image-bomb)
- [Phase 31]: The page runs only Portty's scripts, and a navigation rule added to Wails' delegate keeps the window on Portty's page; without the rule no file of a server opens
- [Phase 31]: SVG from a server is text for Go, and the page refuses it as a picture too (31-02)
- [Phase 31]: One preview per file of a server for all its SFTP tabs; it outlives link, tab and service (31-02)
- [Phase 31]: 31-03: an edit read from this Mac's disk belongs to no tab and is kept; nothing uploads it by itself, and one that can't be read is never changed or removed
- [Phase 31]: 31-03: an edit whose last upload wasn't answered never counts as unchanged; if only this Mac's disk refuses the note after an upload, the save counts as saved
- [Phase 31]: 31-03: a save keeps the twelve permission bits, owner and group of the server's file, or doesn't touch it; the content is compared before the swap, not the time
- [Phase 31]: An upload of the built-in editor sends what was saved last, not what was typed since; a read-only file is in no list of Go and is read anew each time (31-04)
- [Phase 31]: Undo steps go in with setRangeText and only the last character with execCommand: WebKit takes 30 ms for each line otherwise (31-04)
- [Phase 31]: 31-05: a question is about one content of one file; an answer counts for nothing else. Consent to write into a file is its real path, ends with the editor, and is used only after the swap was refused
- [Phase 31]: 31-05: after Reconnect only saves that failed for the lost link go up by themselves; Don't Save that reaches Go while an upload runs keeps the edit
- [Phase 31]: A row that is only kept doesn't make its SFTP tab ask at closing; quit and update count all edits
- [Phase 31]: SIGTERM and a logout ask nothing about edits and wait for nothing new; at most the last second of typing is missing
- [Phase 31]: A save in a Mac app counts when two looks a second apart saw the same file, which is still the same after the reading; an emptied copy counts after five looks (31-07)
- [Phase 31]: Portty's editor closes for the Mac app only without changes, and an edit never moves from one to the other; Portty never removes or writes to a copy that an app may have open (31-07)
- [Phase 31]: The app for server files counts by the role Editor for plain text in its own Info.plist; a fixed list of terminals is refused all the same, since Warp claims that role; the same look comes before every file an app gets (31-08)
- [Phase 31]: Remove Copies takes only unwatched copies that are as the server had them last, read once more right before, and none with another file beside it; an app can still have one open, which the question says (31-08)
- [Phase 31]: TextEdit isn't offered .shtml, .xhtml and .webarchive files, which it rewrites or can't save (31-10)
- [Phase 31]: Kept edits are in edits.noindex so that Spotlight doesn't read them; opening a running Portty again shows its window (31-10)

### Pending Todos

- Follow-up: restored tabs after an app restart still start at 80×24, so their scrollback replay can show the old % mark in history (see 261116-ku9 SUMMARY).
- [2026-11-17] [docs] Document multi-line prompt resize artifacts in user docs — [todo file](.planning/todos/pending/2026-11-17-document-multi-line-prompt-resize-artifacts.md)
- [2026-11-17] [relay] Send the catch-up replay in chunks of 32 KiB or less — [todo file](.planning/todos/pending/2026-11-17-chunk-catch-up-replay.md)
- [2026-11-17] [testing] Isolate daemon settings tests from the real config dir — [todo file](.planning/todos/pending/2026-11-17-isolate-daemon-settings-tests.md)
- [2026-11-17] [frontend] Split pastes over 32 KiB into multiple input frames — [todo file](.planning/todos/pending/2026-11-17-split-large-pastes.md)
- [2026-11-17] [relay] Strip remaining reply-eliciting terminal queries from the catch-up replay — [todo file](.planning/todos/pending/2026-11-17-strip-more-terminal-queries-from-replay.md)

### Blockers/Concerns

- [v3.0 Phase 27]: needs owner steps in the Apple portal (iCloud capability on the App ID, a Developer ID profile) and two Macs on one Apple Account. Apple's pages disagree on key-value sync for Developer ID apps
- [v3.0 Phase 29]: askpass at a real sign-in and Keychain reads from the launchd daemon (screen locked, after an update) are unproven; prove them before building on them
- [v2.0 Phase 20 M-05, RESOLVED 2026-11-27]: the window-share key gate limit (non-activating launcher panels can receive keys), accepted for Phase 20 only, is implemented in Phase 22 (d18a8e04: window-share keys also require the shared window to hold keyboard focus); VM G-11 PARTIAL (keys dropped by the raising check first), real-panel check M-214 deferred
- [v2.0 Phase 18, RESOLVED 2026-11-26]: RC-WR04-stall was not a session stall: the portty-test guest clock was stepped forward 17 min by NTP (timed) mid-row, so wall-clock deltas showed a fake gap; ticks ran steadily (0.985/s) and nothing was held. Evidence: phases/18-self-installing-updates/evidence/RC-WR04-clockstep.log, debug/resolved/rc-wr04-stall.md (c06f8b65). Rig lesson: check the timed log or use monotonic/tick counts before calling a VM time gap a hang.
- [v2.0]: Apple's persistent-content-capture entitlement request: filed, awaiting Apple (filed 2026-11-25, Request ID T558S9Q5B3, App ID app.portty.Portty; reported waits weeks to 2+ months); until it is granted, someone at the office Mac approves Screen Recording about monthly (DPRM-03 surfaces it)
- [v2.0]: Tart VMs have no hardware encoder or TCC automation; capture, encode, TCC, lock-screen, display and iPhone checks need real-Mac M-NN rows on the user's Macs
- [v2.0 REL-01]: v1.2.x updaters look only for `portty-v<ver>-darwin-universal.dmg` and identifier `portty-v<ver>-darwin-universal` (internal/updater/update.go DMGAssetName, install.go Clean, release.yml); an arm64-only rename would strand v1.2 installs unless the old name stays or both ship
- [v2.0 Phase 17]: Host display sleep: on battery a display sleep took the MacBook Air to system idle sleep within 6 s (17-11 session 3), suspending the capture server, and the SCK stream does not resume after the wake (R18 NO-GO). Phase 19 needs a system-sleep and display-awake assertion while a viewer watches, or a stream restart on -3815, and its own battery test. (The 17-11 session 2 host-run crash is resolved: nil font fixed in bf95b9a6, session 3 ran the full schedule.)
- [v2.0 Phase 18]: Self-install only helps upgrades from a build that contains it; v1.2.x to the first self-install build still goes through Reveal-in-Finder
- [v2.0 Phase 19]: Planned 2026-11-25. 17 plans in 8 waves (19-01..19-17). UI-SPEC approved. Ready to execute after Phases 18 and 18.1. The daemon starts only through launchd; the GUI shows a repair state instead of spawning a daemon. Lapse notification: the GUI sends while it runs, the daemon sends otherwise, one claim per lapse
- [v2.0 Phase 18.1]: Planned 2026-11-25. 4 plans in 4 sequential waves (18.1-01..18.1-04): arm64/macOS 14 build plus bundle gate, inside-out signing with the v1.2 DR pin, release.yml publishing both DMG names, then TESTING.md and the branch protection checkpoint. 18.1-03 waits for Phase 18's 18-02 (DMGAssetNames); 18.1-04 waits for 18-09 and stops at a merge checkpoint before the protection PUT. SC2 runtime proof is deferred to Phase 23 rc.1

- [Phase 4]: User confirmed 2026-11-16 that both Macs are on the same Tailscale account (same login, so the same numeric user ID for the WhoIs gate). Remaining risk: a node that is ACL-tagged is refused by design; check `tailscale status` shows no tags on either Mac during the two-Mac UAT (M-80).


- [Phase 4]: Phase 1 review WR-01/WR-02 (deferred by verifier): the daemon auto-starts a password-gated LAN web server when Tailscale is off (`internal/daemon/process.go:114-145`), StartWebServer falls back to a LAN-only self-signed server when Tailscale is up but tailnet HTTPS certs are off (`app.go:736-743`), and CLI `serve` has no Tailscale check. Phase 4's tailnet-only share must close all three.
- [Phase 2]: Flaky vitest `SessionShareModal.test.tsx:813-821` (SM-02 tabpanel) needs `vi.waitFor`; the Share modal moves in Phase 2 anyway.
- [Phase 2]: LOOK-01 (2026-11-15) — GUI redesign to a macOS-native look, folded into Phase 2 so the UI is redone once with tabs + sidebar and THEM-01. A mockup artifact is being made to feed discuss/planning. UI-REVIEW 01 findings (banner hex colors, disabled-reason tooltips) get fixed as part of this.
- [Phase 2]: THEM-01 (2026-11-15) — remove the theme library/picker; app chrome + xterm follow prefers-color-scheme live (desktop and web share). Check OSC/tray glyphs and the WebGL renderer under both modes.
- [Phase 2]: Remove chat entirely (CHAT-01, decided 2026-11-15) — ChatPanel/ChatBadge/MentionPopover/TerminalChatHost, chat store + routes, relay chat frames, FuzzSanitizeChatContent, chat CORS (FilesCORS naming). Chat panel, Share modal, Funnel risk panel, and web-share session view live under `frontend/src/components/Hub/`. Hub removal must move them, not delete them. Remote-peer polling in `App.tsx` only runs while the Hub tab is active.
- [Phase 3]: NOTF-01 (v1: update check points at Portty's feed) overlaps DIST-02 (v2: auto-update pulls from Portty's feed). The v1 check must cope with no Portty release existing yet.
- [Phase 4]: Remote attach today uses a join-code/capability handshake (`RemoteJoinCodeModal`). SHAR-01's "one action, no separate toggles" must define how peers get capabilities without weakening the capability model.
- [Phase 4]: Since 01-03, the public-write consent gate state (`SetRWGate`/`isRWGated`) is still written by the funnel-write handlers, but no production code reads it (its only reader, `originAllowedForWrite`, was removed). WebSocket write is still enforced by grants. The Share redesign must decide whether to keep or remove the gate.
- [Phase 6]: The update check uses the anonymous GitHub Releases API, which returns 404 for private repos. `scottkw/portty` must be made public before the first release, or installed copies never see an update.
- [Phase 2, post-execution]: Inherited bug, found in a VM check on 2026-11-15. On a fresh install with no settings.json, `loadSettingsFromDisk` returns early (`internal/daemon/engine.go:99-101`) and `e.pluginSettings` stays zero-valued, so every terminal plugin reports off: webgl, search, links, image with storageLimit 0, and the rest. `defaultPluginSettings()` (`plugin_settings.go:96`, WebGL true) is only applied when a file exists. The bug is also present on main at c2f4255d. Fix: initialise pluginSettings (and shellWebShareWarningEnabled=true) in the constructor or in the missing-file branch, plus a test. Run it as a /gsd-quick after Phase 2 or fold it into the code-review fix pass.
- [Phase 5]: User (2026-11-15) finds the real overnight test excessive. At Phase 5 discuss, propose replacing the 12h-idle criteria with accelerated tests:
  - forced connection drop and auto-reconnect
  - VM sleep/wake
  - shortened token TTLs, noting `funnelReadCodeMaxTTL = 8h` in `internal/daemon/api.go`
  - daemon restart
  - scrollback diff
  Rewrite VERF-01 as a short two-Mac sleep/wake check. Real overnight use becomes an informal check, not a gate. The requirement wording is the user's, so confirm at discuss before changing it.
- [Phase 5]: On a remote `portty attach`, the status bar shows `[reconnecting]` after 5 s with no output, because the host sends no heartbeat frame and the cmd_attach.go watcher keys on received frames. That misleads on any idle session (UAT gap 1 diagnosis, 04-07). Phase 5's reconnect/idle work owns the fix.
- [Phase 5]: The office Mac must not sleep overnight. Keep-awake (CONV-01) is v2, so the overnight test needs manual `caffeinate`/Energy settings. The home Mac sleeping overnight needs reconnect-on-wake.
- ~~05-14 R6 FAIL~~ resolved by 05-16 (daemon respawn; R6 PASS on VMs)
- Developer ID certificate expires 2027-02-01: decide before 27-03 creates the profiles whether to make a new one first

### Quick Tasks Completed

| # | Description | Date | Commit | Directory |
|---|-------------|------|--------|-----------|
| 261115-rc8 | Phase 2 UI polish: sidebar vibrancy material, terminal padding, LAN-mode wording, type/spacing leftovers | 2026-11-15 | 3251a80e | [261115-rc8-phase-2-ui-polish-sidebar-vibrancy-mater](./quick/261115-rc8-phase-2-ui-polish-sidebar-vibrancy-mater/) |
| 261116-c9f | Sidebar "native, alive" refresh: header glyphs, New Session row and +, peer host rows with status dots, compact footer | 2026-11-16 | b501b8f8 | [261116-c9f-sidebar-native-alive-refresh](./quick/261116-c9f-sidebar-native-alive-refresh/) |
| 261116-ku9 | Terminal Font setting (daemon-persisted, live), first-prompt % fix (PTY sized before spawn + measured grid), Settings copy, plugin save-on-change, single empty-state New Session | 2026-11-16 | a363abd6 | [261116-ku9-terminal-font-setting-and-ui-review-fixe](./quick/261116-ku9-terminal-font-setting-and-ui-review-fixe/) |
| 3 | Terminal font: Nerd Font fallbacks after SF Mono so Powerlevel10k icons render | 2026-11-16 | ffe5a118 | — |
| 5 | Menu bar dead at launch: Dock hand-off after Accessory→Regular switch | 2026-11-16 | 3740b04a | — |
| 6 | Share dialog: 12px gap between link cards | 2026-11-16 | 09da9268 | — |
| 261123-kcr | unshare requires an 8-character minimum ID prefix like kill/rename (cmd_share.go lookupSessionStrict), with a test | 2026-11-23 | 1e476af0 | [261123-kcr-unshare-requires-an-8-character-minimum-](./quick/261123-kcr-unshare-requires-an-8-character-minimum-/) |
| 8 | CI fixes for v1.2.0: frontend/dist before go test; fdpass openFds via Readdirnames | 2026-11-23 | 9a21f65b | — |
| 9 | Remove portty.app/app link from README iPhone section | 2026-11-24 | 8a44e0c1 | — |
| 10 | Re-enable e2e.yml (disabled after a billing-blocked run, not a workflow fault); add workflow_dispatch; first dispatch green | 2026-11-25 | 017ec8c6 | — |
| 261126-dfn | Phase 18 follow-up: a late first-install failure from a DMG posts "Portty couldn't install version X." from the installer (osascript; Script Editor icon), and mover mode shows an earlier failed result once before retrying; VM row QT-WR02 PENDING (needs a VM with no installed Portty) | 2026-11-26 | 504b7287 | [261126-dfn-late-install-failure-notice](./quick/261126-dfn-late-install-failure-notice/) |
| 261126-wsg | Fix flaky TestSameUserGate_WebSocket: the same-user subtest now waits for its subscriber to join the hub, then leave after close (the 101 precedes hub.Join); -race -count=200 clean | 2026-11-26 | d6120016 | [261126-wsg-flaky-same-user-gate-websocket-test](./quick/261126-wsg-flaky-same-user-gate-websocket-test/) |
| 261126-e29 | Apply accepted ponytail-review fixes (quit-timeout relaunch, put-back keepDaemon, sweep removes failed new copies, one daemon client) and deletions (StageFrom, Busy, IsDir, installer-start var, repeated release-notes line) | 2026-11-26 | a40e8ae8 | [261126-e29-apply-accepted-ponytail-review-fixes-and](./quick/261126-e29-apply-accepted-ponytail-review-fixes-and/) |
| 261126-fw6 | 18.1 review CR-01 (build.sh --sign ends with verify-bundle.sh --notarized), WR-01 (jq missing fails closed), WR-02 (per-file fake codesign, --notarized cases), WR-03 (sign-bundle names a missing plist key); deterministic SharePopover Copied! test (50/50); mover takes back a stale keepDaemon result before installing a newer copy (WR-04 kept); VM row QT-FW6 PENDING (portty-test busy with Phase 19) | 2026-11-26 | 4eb9de0e | [261126-fw6-18-1-review-fixes-flaky-sharepopover-mov](./quick/261126-fw6-18-1-review-fixes-flaky-sharepopover-mov/) |
| 261126-oq0 | Phase 19 ponytail-review fixes: PUT /desktop skips freeze gate, poller warms cert outside gate, desktop-only finalize never fails a handoff, CLI install resolves symlinks, lapse retry survives AX probe failure, runtime state fsync, process-wide native capture lock, Test Capture leak, dead FramesSeen removed | 2026-11-26 | c95728b9 | [261126-oq0-apply-accepted-phase-19-ponytail-review-](./quick/261126-oq0-apply-accepted-phase-19-ponytail-review-/) |
| 261126-pn6 | A restart's /shutdown is pinned to the stale daemon it checked (one connection for /health and /shutdown), so a CLI --restart-daemon after launchdTakeover's 15 s timeout never stops the daemon a late launchd re-home moved the sessions to | 2026-11-26 | 9e884e05 | [261126-pn6-pin-restart-shutdown-to-stale-daemon](./quick/261126-pn6-pin-restart-shutdown-to-stale-daemon/) |
| 261127-bb7 | Phase 20 ponytail-review fixes: encoder rebuild keeps old session on failure, chorded mouse buttons released, bar menu state reset on unmount, closed input channel unregistered, post-Close flush, repeat-after-release test, one flushInput/bridgeErr/utf8Len | 2026-11-27 | b41055f0 | [261127-bb7-apply-accepted-phase-20-ponytail-review-](./quick/261127-bb7-apply-accepted-phase-20-ponytail-review-/) |
| 261127-fb9 | Phase 21 ponytail-review fixes (phone picker selectFailed notice, no Swap in app tab, sendChord gate, dead props/CSS, refresh-failure close tests) | 2026-11-27 | 7b60fe5f | [261127-fb9-phase-21-ponytail-review-fixes](./quick/261127-fb9-phase-21-ponytail-review-fixes/) |
| 261127-lub | Phase 22 ponytail-review fixes (Disconnect of an already-cut row deny-lists the person, media lookup failure retryable with no false revoke, no tap rebuild per input event, deny/disconnect single lookup and audit reason undo, waiting guest pings on wake, phone guest chips, Esc while the sheet is busy, dead share-event state) | 2026-11-27 | ca35af32 | [261127-lub-phase-22-ponytail-review-fixes](./quick/261127-lub-phase-22-ponytail-review-fixes/) |

## Deferred Items

Items acknowledged and deferred at milestone close, most recent first:

| Category | Item | Status | Deferred At | Milestone |
|----------|------|--------|-------------|-----------|
| debug_sessions | o-22-06-media-identity-false-cut | awaiting_human_verify | 2026-11-28 | v2.0 |
| debug_sessions | q03-clean-viewer-flagged-slow | awaiting_human_verify | 2026-11-28 | v2.0 |
| todos | 2026-11-24-persistent-content-capture-entitlement.md | (presence-only) | 2026-11-28 | v2.0 |
| uat_gaps | 18/18-UAT.md | pending | 2026-11-28 | v2.0 |
| uat_gaps | 18.1/18.1-UAT.md | pending | 2026-11-28 | v2.0 |
| uat_gaps | 19/19-UAT.md | testing (11 pending) | 2026-11-28 | v2.0 |
| uat_gaps | 20/20-UAT.md | testing (9 pending) | 2026-11-28 | v2.0 |
| uat_gaps | 21/21-UAT.md | testing (6 pending) | 2026-11-28 | v2.0 |
| uat_gaps | 22/22-UAT.md | testing (16 pending) | 2026-11-28 | v2.0 |
| verification_gaps | 18/18-VERIFICATION.md | human_needed | 2026-11-28 | v2.0 |
| verification_gaps | 18.1/18.1-VERIFICATION.md | human_needed | 2026-11-28 | v2.0 |
| verification_gaps | 19/19-VERIFICATION.md | human_needed | 2026-11-28 | v2.0 |
| verification_gaps | 20/20-VERIFICATION.md | human_needed | 2026-11-28 | v2.0 |
| verification_gaps | 21/21-VERIFICATION.md | human_needed | 2026-11-28 | v2.0 |
| verification_gaps | 22/22-VERIFICATION.md | human_needed | 2026-11-28 | v2.0 |
| verification_gaps | 23/23-VERIFICATION.md | human_needed (SC4 install paths on the owner's Macs) | 2026-11-28 | v2.0 |
| deferred_items | 17/deferred-items.md: From 17-09 (R15-R17 results in the Routing table, not Rows) | acknowledged | 2026-11-28 | v2.0 |
| deferred_items | 19/deferred-items.md: From 19-12 (loopback media test failures; resolved in-text at d2d7ea7a) | acknowledged | 2026-11-28 | v2.0 |
| deferred_items | 19/deferred-items.md: From 19-14 (more loopback keyframe failures; resolved in-text at d2d7ea7a) | acknowledged | 2026-11-28 | v2.0 |
| deferred_items | 23/deferred-items.md: RTP sequence reset on source restart (resolved in code; browser check M-221 pending) | acknowledged | 2026-11-28 | v2.0 |
| debug_sessions | dead-viewer-backlog | awaiting_human_verify | 2026-11-23 | v1.2 |
| debug_sessions | pty-fd-leak | awaiting_human_verify | 2026-11-23 | v1.2 |
| todos | 2026-11-21-dompurify-3418.md | (presence-only) — v1.2.1 patch on/after 2026-11-28 | 2026-11-23 | v1.2 |
| todos | 2026-11-21-v12-release-checks.md | (presence-only) | 2026-11-23 | v1.2 |
| deferred_items | 12/deferred-items.md: From 12-03 (installed portty shadows test fixture; resolved in-text) | acknowledged | 2026-11-23 | v1.2 |
| deferred_items | 14/deferred-items.md: From 14-01 (Firefox selection-offset copy; resolved in-text at 9b3e6b2a) | acknowledged | 2026-11-23 | v1.2 |
| deferred_items | 14/deferred-items.md: From 14-08 (pathLinks linkifier reconnect flake) | acknowledged | 2026-11-23 | v1.2 |
| debug_sessions | long-output-gap-flake | awaiting_human_verify | 2026-11-18 | v1.0 |
| uat_gaps | 01/01-UAT.md | passed | 2026-11-18 | v1.0 |
| uat_gaps | 02/02-UAT.md | testing | 2026-11-18 | v1.0 |
| uat_gaps | 03/03-UAT.md | testing | 2026-11-18 | v1.0 |
| verification_gaps | 02/02-VERIFICATION.md | human_needed | 2026-11-18 | v1.0 |
| verification_gaps | 03/03-VERIFICATION.md | human_needed | 2026-11-18 | v1.0 |
| verification_gaps | 04/04-VERIFICATION.md | human_needed | 2026-11-18 | v1.0 |
| verification_gaps | 05/05-VERIFICATION.md | human_needed | 2026-11-18 | v1.0 |
| verification_gaps | 06/06-VERIFICATION.md | human_needed | 2026-11-18 | v1.0 |
| todos | 2026-11-17-alt-screen-scrollback-growth.md | (presence-only) | 2026-11-18 | v1.0 |
| todos | 2026-11-17-document-multi-line-prompt-resize-artifacts.md | (presence-only) | 2026-11-18 | v1.0 |
| todos | 2026-11-17-isolate-daemon-settings-tests.md | (presence-only) | 2026-11-18 | v1.0 |
| todos | 2026-11-17-split-large-pastes.md | (presence-only) | 2026-11-18 | v1.0 |
| todos | 2026-11-17-strip-more-terminal-queries-from-replay.md | (presence-only) | 2026-11-18 | v1.0 |
| todos | 2026-11-18-daemon-tests-read-host-settings.md | (presence-only) | 2026-11-18 | v1.0 |
| todos | 2026-11-18-relay-fanout-flake.md | (presence-only) | 2026-11-18 | v1.0 |
| todos | 2026-11-18-spurious-respawn-at-launch.md | (presence-only) | 2026-11-18 | v1.0 |
| todos | 2026-11-18-tab-switch-full-replay.md | (presence-only) | 2026-11-18 | v1.0 |
| todos | 2026-11-18-update-notification-click.md | (presence-only) | 2026-11-18 | v1.0 |
| deferred_items | 02/02-04-SUMMARY.md: SessionShareModal SM-02 flake (resolved in 02-05) | acknowledged | 2026-11-18 | v1.0 |
| deferred_items | 02/02-05-SUMMARY.md: orphan remoteAdapter/remoteSession helpers; hub-share-modal class names | acknowledged | 2026-11-18 | v1.0 |
| deferred_items | 02/02-09-SUMMARY.md: plugin sub-options native checkboxes; LinkConfirmPopover not a sheet; close fade only on Share dialog | acknowledged | 2026-11-18 | v1.0 |
| deferred_items | 02/02-10-SUMMARY.md: ShellWebShareBanner legacy rules; banner-stack cap | acknowledged | 2026-11-18 | v1.0 |
| deferred_items | 02/02-11-SUMMARY.md: Cmd+, opens Settings over another dialog (needs VM check) | acknowledged | 2026-11-18 | v1.0 |
| deferred_items | 04/deferred-items.md: proxied joiners over 32 KiB (fixed in 04-10) | acknowledged | 2026-11-18 | v1.0 |
| deferred_items | 04/deferred-items.md: scrollback_altscreen_test.go not gofmt-clean | acknowledged | 2026-11-18 | v1.0 |
| deferred_items | 04/deferred-items.md: TestRevoke_InputAfterRevokeNeverReachesPTY flaked once | acknowledged | 2026-11-18 | v1.0 |
| deferred_items | 04/deferred-items.md: TestAPIAppearance/TerminalFont tests read real settings.json | acknowledged | 2026-11-18 | v1.0 |
| deferred_items | 04/deferred-items.md: TestExitEvent_ListSessions flaked once | acknowledged | 2026-11-18 | v1.0 |
| deferred_items | 05/05-04-SUMMARY.md: SharePopover Copy / initialGrid load flakes | acknowledged | 2026-11-18 | v1.0 |
| deferred_items | 05/05-05-SUMMARY.md: same two vitest load flakes | acknowledged | 2026-11-18 | v1.0 |
| deferred_items | 05/05-06-SUMMARY.md: TestCLIAttach_LongHistoryJoiners load flake; gofmt altscreen test | acknowledged | 2026-11-18 | v1.0 |
| deferred_items | 05/05-13-SUMMARY.md: ECONNREFUSED ends peer tab; proxy 45 s watchdog without wakewatch | acknowledged | 2026-11-18 | v1.0 |
| deferred_items | 05/05-14-SUMMARY.md: R6 respawn (fixed in 05-15/16); R5 wake backoff; sidebar relist delay; R4 proxy wake 9-12 s | acknowledged | 2026-11-18 | v1.0 |

## Deferred Verification

| Phase | State | Resume |
|-------|-------|--------|
| 2 | verification_deferred_human | /gsd-verify-work 2 |
| 3 | verification_deferred_human | /gsd-verify-work 3 |
| 4 | verification_deferred_human | /gsd-verify-work 4 |
| 5 | verification_deferred_human | /gsd-verify-work 5 |
| 6 | verification_deferred_human | /gsd-verify-work 6 |
| 18 | verification_deferred_human | /gsd-verify-work 18 |
| 18.1 | verification_deferred_human | /gsd-verify-work 18.1 |
| 19 | verification_deferred_human | /gsd-verify-work 19 |
| 20 | verification_deferred_human | /gsd-verify-work 20 |
| 21 | verification_deferred_human | /gsd-verify-work 21 |
| 22 | verification_deferred_human | /gsd-verify-work 22 |

Phase 2 UAT items 2-5 (peer attach, Share/Tailscale live state, web page appearance, VoiceOver) need both Macs. The user deferred them on 2026-11-16 ("push that UAT until later and move on"). Item 1 passed.

Phase 3 UAT items M-70 (two Macs), M-73 (signed build) and M-74 (README on GitHub; repo private) cannot run in the VM; deferred on 2026-11-16 the same way. M-71 and M-72 passed in the VM.

Phase 5: VM matrix, post-review regression, iteration-3 spot check and browser view all ran on two Tart VMs over the real tailnet. Two-physical-Mac items M-84 (overnight reattach, VERF-01 gate) and M-85 (lid sleep + real Wi-Fi AP switch) deferred by the user on 2026-11-18 ("Defer, keep going"). The milestone audit lists them.

Phase 18: verification human_needed (14/15, no blocking gaps); closed 2026-11-26 by user decision. Tracked in 18-UAT.md: M-169 parts 1-2 on the office Mac (SC1's office-Mac half), real Gatekeeper enforcement (VM assessments disabled), M-170 Downloads prompt with a Developer ID release, M-171 Finder Put Back.

Phase 18.1: verification human_needed (3/4); closed 2026-11-26 by user decision. Tracked in 18.1-UAT.md: M-172, the SC2 runtime proof (first tag run of release.yml, both DMGs notarized, stapled and verified, v1.2.x updates through the universal name), runs at the Phase 23 v2.0.0-rc.1 dry run. Review findings CR-01 and WR-01..03 fixed by quick 261126-fw6.

Phase 19: verification human_needed (5/5 must-haves, no blocking gaps); closed 2026-11-26 by user decision ("Close, merge, start 20"). Tracked in 19-UAT.md (11 items) and TESTING.md M-173..M-179: daemon-posted lapse notification on a notarized build (M-176), direct tailnet path and first-frame time (M-157, M-173), battery display-sleep (M-174), Retina sharpness (M-161), iPhone Home Screen link across restart and upgrade (M-175), real 30-day re-approval (M-160), office display sleep (M-159), FA-1 probe (M-163), Tailscale mode (M-164), look and feel (M-179), and the F5 upgrade tick gap with a viewer on the office Mac. Security 19-SECURITY.md threats_open 0.

Phase 20: verification human_needed (4/4 must-haves, no blocking gaps); closed 2026-11-27 by user decision (per-phase close and merge for v2.0). Tracked in 20-UAT.md (9 items) and TESTING.md M-180..M-193: pointer accuracy on Retina and external displays (M-180), input methods and dead keys (M-181), held keys and Send Keys with the Ctrl/Cmd swap after H-02 (M-182, M-183), window share on the office Mac with sheets, panels and pop-up menus after e9dfa052 (M-184..M-187), display switching after M-01, M-03 and M-04 (M-188), clipboard in Chrome and Safari and Paste from Other Apps (M-189, M-190), Keyboard Lock, light and dark, password field and Caps Lock, hidden control bar after UI-1 (M-191, M-192), no Streaming before the first frame (M-193). Review finding M-05 (window-share key gate versus non-activating launcher panels) accepted by the user for Phase 20 only; Phase 22 must fix or re-accept it before guests. Security 20-SECURITY.md threats_open 0; UI review 18/24.

Phase 21: verification human_needed (4/5 must-haves; DVWR-03 present and wired, behavior unverified on a real iPhone; no blocking gaps); closed 2026-11-27 by user decision (per-phase close and merge for v2.0). DVWR-01 and DVWR-04 proved in the Tart VMs (21-VM-CHECKS.md). Tracked in 21-UAT.md (13 items) and TESTING.md M-194..M-205: iPhone trackpad, tap, long-press right click, drag and two-finger scroll (M-194, M-195), pinch to 5x and no Safari tab overview (M-196), soft keyboard and armed modifiers (M-197), Send Keys and surface picker (M-198), sleep and resume (M-199), Home Screen relaunch and CSP (M-200), two real Macs with the Local Network prompt, sharpness and direct path (M-201), control mode chords and the release chord Ctrl+Option+Cmd+Shift+Return with the unreproduced K6 held-Control observation (M-202), Cmd+V with a password-manager item (M-203), hidden-window display sleep (M-204), Light and Dark legibility (M-205), plus a real-app re-check of review fixes WR-01..WR-05. Accepted risk AR-21-01 (viewer does not filter Desktop rows by Tailscale account) resolved by making the own-account filter a required Phase 22 item (f4c2f8e1). Security 21-SECURITY.md 48/48 closed, threats_open 0; UI review 18/24.

Phase 22: verification human_needed (5/7 must-haves; SC1/DSHR-03 and the M-05 window key-focus gate present and wired, behavior unverified live; no blocking gaps); closed 2026-11-27 by user decision (per-phase close and merge for v2.0). Proved in the Tart VMs (22-VM-CHECKS.md): G-01..G-11 with nine PASS, G-04 (Stop with two guests, one 6.9 s straggler under host load) and G-11 (M-05 key gate reached via the raising check, not window_key_focus) PARTIAL, SC1 (live two-account guest flow) and AR-21-01 (own-account peer filter on a real tailnet) UNVERIFIED because the test tailnet has no second Tailscale account. M-05 and AR-21-01 are now implemented (d18a8e04, 130f64ea). Tracked in 22-UAT.md (16 items) and TESTING.md M-206..M-220: SC1 live two-account guest flow (M-206), AR-21-01 filter on a real tailnet (M-207), restrictive ACL (M-208), tray sharing icon in light and dark (M-209), Admit sheet while typing (M-210), right-to-left or look-alike names (M-211), "Someone is using this Mac" with real hardware input (M-212), warp check and Secure Keyboard Entry (M-213), M-05 with a real non-activating panel (M-214), Stop with two real guests on a quiet machine (M-215), Admit stacking and window forward (M-216), banners while the display is captured (M-217), Share stopped banner and upgrade handoff (M-218), Quit GUI Only and GUI crash (M-219), VoiceOver (M-220), plus a real-app re-check of review fixes WR-01..WR-08 and IN-02. Code review 0 critical, 8 warnings, all fixed (22-REVIEW-FIX.md). Security 22-SECURITY.md re-audited: 37 closed, T-22-02, T-22-13 and T-22-16 accepted-pending-real-check (fake WhoIs only, tied to M-206/M-207, AR-22-09), T-22-19 open below high, threats_open 0. UI review 18/24.

Phase 6: U-01..U-06 passed in the Tart VMs against a fake GitHub feed; verification 7/7, human_needed. Real-release items (M-93: first v* tag CI run with DMG identifier signing, notarize and staple; notarized DMG verify and reveal; delivered notification) need a public repo and release secrets, so they wait for the first real release. U-06 noasset re-run after WR-04 is still to do in the VM.

## Session Continuity

Last session: 2026-12-31T17:57:04.000Z
Stopped at: Completed 32-08-PLAN.md (32-04 to 32-08 are done and merged; still open: the findings of 32-REVIEW.md, crash-typing-2s with a large text on a Mac at full speed (31), 31-10 owner checks (M-287: own editor, own server, iPhone); 30-09 owner checks (M-277: own server, iPhone, trackpad); 29-06 owner checks on the iPhone, the other Mac and sleep, so SSHT-07; 28-06 owner checks on the iPhone and the other Mac)
Resume file: None

## Operator Next Steps

- Run /gsd-discuss-phase 27; /gsd-discuss-phase 28 can run beside it
- Later candidates, not in v3.0: IN-02 KeyFlags Fn/NumericPad widening; Phase 24 WR-01/IN-01 (stall clock stamped before src.Start); @catch (id) in the sibling .m bridges; the REQUIREMENTS Future list (installer follow-ups, clipboard sync, capture entitlement, new Send Keys items)
- CIFL-01 watch: read the Build runs on main through about 2026-12-11 and confirm none needed a flake rerun
- Optional (owner waiver of v2.1 Phase 26 SC2): run M-241 on the office Mac and a real iPhone (iOS Safari) on v2.1.0
- Owner, if not yet done: v2.0 Phase 23 SC4 (installed copies on the home and office Macs updating through their updaters, M-93 step 3, M-172 step 4, M-171 Put Back), per TESTING.md
