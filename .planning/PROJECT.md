# Portty

## What This Is

Portty is a macOS terminal emulator with built-in remote access over Tailscale, and since v2.0 it also shares the whole Mac desktop (view, control, audio, unlock) over the tailnet. It is a stripped-down fork of the author's earlier app: it keeps the persistent daemon-backed terminal sessions, Tailscale integration, web/desktop sharing, and notifications, and removes everything specific to AI agent CLIs. Its first user is the author, who runs a terminal (often with Claude Code inside) on an office MacBook Air and controls it from a personal MacBook Air at home.

## Core Value

A terminal session started on one Mac can be attached to from another Mac (or a browser) over the tailnet, and it survives any idle gap, from minutes to overnight, with history intact.

## Current State

v2.1 Host Shortcuts shipped 2026-12-05 (Phases 24-26, 12/12 requirements), released as v2.1.0: Send Keys sends each Mac's own configured system shortcuts, and the CI flakes from v2.0 are fixed. v2.0 Desktop Sharing shipped 2026-11-28 (Phases 17-23, 37/39 requirements, 2 partial on human-only checks), released as v2.0.0 and then v2.0.1. Portty now shares the whole desktop over WebRTC to the Portty app, a browser and an iPhone, in always-available and click-to-share modes, and updates install themselves. v1.2 Previews, Remote URLs, Mobile shipped 2026-11-23 (v1.2.0); v1.1 Hardening shipped 2026-11-19 as the first public release. See `.planning/MILESTONES.md`.

## Current Milestone: v3.0 SSH & SFTP

**Goal:** Connect to any SSH server from Portty, with a terminal that works like today's Portty sessions, a two-pane file browser, and saved connections that can sync through iCloud.

**Target features:**
- Connection catalog: saved SSH/SFTP connections, with opt-in iCloud sync
- Credentials in the Keychain, opt-in per connection, with a separate opt-in for iCloud sync. The user chooses passwords and passphrases only, or private keys too
- SSH terminal with the same look, settings and behavior as a Portty shell; when the link drops, the tab and history stay and a Reconnect button appears
- Two-pane SFTP browser (local left, remote right), starting from AgentHub's file browser: transfer, rename, move, delete, new folder, permissions
- Files over SFTP: preview, open in a Mac editor with upload on save, built-in text editor

**Key context:**
- SSH tabs run in the daemon like other sessions: they survive quitting Portty and can be shared to the other Mac, a browser or the iPhone
- SFTP and the catalog appear only in the Mac app, not in the browser or iPhone view
- Portty reads the existing `~/.ssh/config`, ssh-agent and `known_hosts`, and always warns when a host key changes
- Main risk: the current signing setup has no iCloud or Keychain-sharing entitlements. Local-only storage must work without them

## Requirements

### Validated

<!-- Inherited from AgentHub (forked at 624cbf87, v4.2) and kept in Portty. Validated in AgentHub; must keep working after the strip-down. -->

- ✓ Persistent PTY sessions owned by a background daemon. They survive GUI close/restart. (existing)
- ✓ Wails desktop GUI with tabbed xterm.js terminals and a native macOS tray (NSStatusBar). (existing)
- ✓ Tailscale integration: tailnet peer discovery, browser-trusted TLS over Tailscale HTTPS. (existing)
- ✓ Remote attach to sessions on other tailnet machines, from the GUI and from the CLI (`attach host:id`, WSS relay, tmux-style status bar). (existing)
- ✓ Per-session web share with read-only and read/write capability links, multiple simultaneous clients, and PTY resize arbitration. (existing)
- ✓ Vendored xterm.js plugin suite (GPU render, search, links, sixel, OSC 52, OSC 9;4). (existing)
- ✓ Native notifications. (existing; the inherited go-selfupdate checker was replaced in v1.0)
- ✓ Remove all agent-CLI-specific code (CLI picker, badges, per-agent args/themes, agent status, chat→PTY bridge) — Phase 1
- ✓ New sessions start macOS zsh as a login shell (`/bin/zsh -l`) — Phase 1
- ✓ File browser/editor removed (local and remote) — Phase 1
- ✓ Windows and Linux code paths, packaging, and CI removed. macOS only — Phase 1
- ✓ Tailscale-off state: LocalAPI health check, banner, share/remote/web-server controls disabled — Phase 1 (NET-01)

- ✓ Rebrand to Portty everywhere (binaries, module path, bundle ID, strings, docs, icons from `portty-brand/`); brand gate in CI — v1.0
- ✓ Tabs plus a sidebar listing local and tailnet peers' sessions replace the Hub grid — v1.0
- ✓ System light/dark only for app and terminals; native macOS look — v1.0
- ✓ Session chat removed (desktop, web, daemon API, relay frames) — v1.0
- ✓ One Share state: tailnet peers' sidebars plus a tailnet web link, full control; Funnel and read-only links removed — v1.0
- ✓ `portty attach host:session` for Warp or any terminal — v1.0
- ✓ Sessions survive network glitches, sleep/wake, daemon death (auto-respawn) and replay history without gaps; verified on two Tart VMs over the real tailnet — v1.0
- ✓ GitHub-release update check on launch, daily and on demand; download, SHA-256 + Team ID + signing identifier + notarization verify, reveal in Finder — v1.0
- ✓ Bounded alt-screen memory, intact large pastes, query-free replays, faithful replay and rebuild, consent before a version-mismatch restart ends sessions (HARD-01..08, DEBT-01..08) — v1.1
- ✓ Upgrades keep sessions: the new daemon takes over live PTYs and history, viewers resume, a failed handoff loses nothing, API version reported, clean quit (UPGR-01..05) — v1.2
- ✓ Input path: bounded input queue keeps viewers through long pastes, honest paste notice in app and browser, peer snapshots keyed by host, the typing viewer sets the size, deterministic exit-code test (INPT-01..06) — v1.2
- ✓ `portty open <file>` previews images, SVG, PDF and Markdown over the session's own stream for app and browser viewers; `portty` on the PATH without setup (PREV-01..05) — v1.2
- ✓ OSC 7 working-directory tracking and Cmd-click on a printed file path to preview it (PATH-01..02) — v1.2
- ✓ Remote `localhost:PORT` links open in the normal browser through a token-gated tailnet proxy with per-port consent; local URLs unchanged (URL-01..03) — v1.2
- ✓ iPhone share view (key bar, phone layout, Home Screen, reconnect after sleep), launcher copy for portty.app/app, browser links limited to the host's Tailscale account (MOB-01..05) — v1.2
- ✓ Self-installing updates: verify, swap `/Applications/Portty.app`, relaunch, roll back a build that won't start, Trash the old app and DMG; first launch from a mounted DMG installs itself; sessions survive (UPD-05..09) — v2.0
- ✓ Apple Silicon release pipeline: one arm64 build under both DMG names, inside-out signing, notarized and verified in CI, minimum macOS 14 (REL-01) — v2.0
- ✓ WebRTC desktop sharing over the tailnet only: always-available unattended mode, guided permissions, live view in Chrome, Safari, the Portty app and iPhone, pointer/keyboard/clipboard control, display or window choice, audio, multi-viewer, adaptive quality (FEAS, DPRM, DESK, DCTL, DVWR) — v2.0 (DVWR-03 real-iPhone check pending)
- ✓ Click-to-share desktop links for other tailnet people: Admit by identity, view-only until granted, stop and revoke, audit log (DSHR) — v2.0 (DSHR-03 second-account check pending)
- ✓ Remote unlock of a locked Mac for the host's own account; password never stored or logged; never offered to guests (UNLK-01) — v2.0
- ✓ CI runs on an unchanged commit pass without flaky-test reruns: the five v2.0 timing tests wait on events, not time (CIFL-01) — v2.1 (one-week watch runs to about 2026-12-11)
- ✓ The Mac reports its configured system shortcuts (com.apple.symbolichotkeys, fresh per connect, defaults, remaps, disabled) in an optional field, only to viewers that can send input, protocol still v1 (HKEY-01..06) — v2.1
- ✓ Send Keys sends the Mac's reported chord, shows it as a hint, disables items turned off on the Mac, and keeps today's chords for Macs that report nothing (SKEY-01..04) — v2.1
- ✓ v2.1.0 released with notes and a README that match the build (REL-02) — v2.1 (office-Mac check waived by the owner for VM checks)

### Active

v3.0 SSH & SFTP (detailed in `.planning/REQUIREMENTS.md` once defined):

- [ ] Saved connection catalog with opt-in iCloud sync
- [ ] Opt-in Keychain storage of credentials per connection, with separate opt-in iCloud sync and a choice of passwords/passphrases only or private keys too
- [ ] SSH terminal sessions that match Portty shell sessions, with a Reconnect button after a dropped link
- [ ] Two-pane SFTP browser with transfers and file management, including permissions
- [ ] SFTP preview, open in a Mac editor with upload on save, and a built-in text editor

Later candidates, not in v3.0 (from v2.1):

- [ ] IN-02: post F-key and keypad chords with Fn/NumericPad (`KeyFlags`), needed before new Send Keys items (desktops 1-9, screenshots, Show Desktop) built on the reported shortcuts
- [ ] Desktop stall clock stamped at first publish, not before `src.Start` (v2.1 Phase 24 WR-01/IN-01)
- [ ] Installer follow-ups: full rc version in Info.plist, mover detection logging, rc install failure alert
- [ ] Opt-in clipboard sync between the owner's own Macs, never for guests
- [ ] Optional: M-241 on the office Mac and a real iPhone (iOS Safari), waived for v2.1.0

Carried over:

- [ ] v2.0 SC4: the home Mac (v1.2.x) and office Mac update to v2.0.1 through their updaters (M-93 step 3, M-172 step 4, M-171), or VM V-01/V-02
- [ ] v2.0 real-device checks: iPhone touch (DVWR-03, M-194..M-200), second Tailscale account (DSHR-03, M-206/M-207), and the deferred real-Mac rows from Phases 19-23
- [ ] Persistent content capture entitlement from Apple (monthly re-approval until granted; todo `persistent-content-capture-entitlement`)

- [ ] Overnight two-Mac test (VERF-01, M-84) and lid-sleep / AP-switch test (M-85): deferred by the user at v1.0 close
- [ ] Deferred two-Mac UI checks from Phases 2–4 (peer attach, live share state, VoiceOver, README on GitHub)
- [ ] M-93 on a real Mac: notarized DMG verify + reveal and delivered update notification (repo is public and v1.1.0 shipped through CI)
- [ ] v1.2 release checks on a real Mac: preview panes in light/dark; website install step 2 (todo `v12-release-checks`)
- [ ] Website https://portty.app links to the GitHub release DMGs

### Out of Scope

- AI agent CLI management (detection, picker, agent status, agent bridge): commoditized; Portty is a plain terminal
- Hub session grid: replaced by a simpler tabs + sidebar model
- File browser for Portty shares and peers: the v3.0 browser is for SFTP connections, in the Mac app only (narrowed 2026-12-28; was "File browser/editor: not needed")
- Session chat: not needed (user decision 2026-11-15; removed in Phase 2)
- Windows and Linux: both target machines are Macs; removing them cuts maintenance a lot
- Claude Code Remote Control as the solution: needs a full terminal, not just the Claude session
- Warp session-sharing "tickler": Warp's idle timeout is server-side and not configurable (warpdotdev/warp#11972), and fake activity would type into the live terminal
- Homebrew distribution: releases ship only as GitHub release DMGs linked from portty.app (user decision 2026-11-14)

## Context

- **Origin:** Warp session sharing drops after an idle period, and the user can't reconnect. Warp offers no setting to change that. Portty replaces Warp sharing for office→home control.
- **Codebase:** Forked from AgentHub (`~/dev/agenthub`, github.com/scottkw/agenthub) with full git history. Go 1.26 + Wails v2 + React/Vite frontend, the system tailscaled via LocalAPI (no tsnet; the share server binds the tailnet IP), coder/websocket, go-pty. Internal packages after v1.0: attach, capability, daemon, pty, relay, statusbar, tailnet, testutil, updater, wakewatch, webserver.
- **State after v1.0 (2026-11-18):** six phases shipped; strip-down, tabs + sidebar, rebrand, one-click share, overnight survival, release updates. Daemon single-instance lock + GUI/CLI respawn; viewer replay with offset resume. Release pipeline signs, notarizes and staples the .app and DMG.
- **State after v1.2 (2026-11-23):** upgrades hand live sessions to the new daemon (fd passing, two-phase commit); preview tabs, path click, remote localhost proxy and the iPhone share view all ride the session's authenticated stream or the token-gated tailnet share server. New internal packages: fdpass, previewfile.
- **State after v2.0 (2026-11-28):** the daemon holds Screen Recording and Accessibility and runs capture, encode and a pion ICE-lite peer per viewer, bound to the tailnet address; desktop links ride the same token-gated share server, with a separate guest route gated by tailnet WhoIs. Updates install through a copied-app installer process. New internal packages: desktop, screencap.
- **State after v2.1 (2026-12-05):** the daemon reads the logged-in user's symbolic hot keys through a cgo CFPreferences bridge on each control-capable connect and sends them as an optional `shortcuts` field on the hello (own account) or the control-granting `rights` message (guests). The viewer's single Send Keys menu uses them on the Desktop tab, in the browser and on the iPhone.
- **Known debt:** see `.planning/milestones/v2.1-MILESTONE-AUDIT.md`, `.planning/milestones/v2.0-MILESTONE-AUDIT.md`, `.planning/milestones/v1.2-MILESTONE-AUDIT.md` (and earlier audits) and STATE.md Deferred Items (two-Mac checks, real-release checks, ~10 todos incl. leftover AgentHub plugin-banner code).
- **Brand:** `portty-brand/` (from Claude Design) mirrors AgentHub's asset layout: `build/appicon.png`, `build/AppIcon.iconset/`, `assets/tray_icon*.png` (progress quartiles plus error), `docs/portty-title-logo{,-dark}.png`.
- **Existing quality bar:** AgentHub has a large Go test suite, Vitest, Playwright, and a security-review fuzz harness. Removed features take their tests with them. Kept features keep theirs.
- **Accounts:** office Mac is signed into a corporate Claude account, home Mac into personal Max. Portty is account-agnostic because it just runs a shell.

## Constraints

- **License**: MIT. Keep the root `LICENSE` (MIT, "Copyright (c) 2026 Ken Scott"). README and package metadata (e.g. `frontend/package.json` `license`) state MIT — the user requires the code to be MIT licensed
- **Platform**: macOS only, Apple Silicon only, minimum macOS 14 (since v2.0). Both target machines are Apple Silicon MacBook Airs.
- **Tech stack**: Keep the inherited stack (Go/Wails/React, system tailscaled). v2.0 adds pion/webrtc and native macOS capture (ScreenCaptureKit, VideoToolbox, CGEvent).
- **Network**: Remote access to Portty's own Macs only over the user's tailnet. No new relay servers or cloud dependencies. Two exceptions since v3.0: outgoing SSH/SFTP to any host the user adds, and opt-in iCloud sync.
- **Security**: Keep token-gated, tailnet-only share links and the CSP intact through the refactor. Remote write access to a shell is powerful.
- **Deletion discipline**: Chesterton's Fence. Read each piece and know why it exists before removing it, especially in daemon, relay, and capability code shared between kept and removed features.

## Key Decisions

| Decision | Rationale | Outcome |
|----------|-----------|---------|
| Fork AgentHub instead of building new or using tmux+SSH | Reuses proven daemon, relay, and Tailscale code. The user wants a GUI app plus web share, not just SSH. | ✓ Good — daemon/relay/tsnet reused; v1.0 shipped in 4 days |
| Fork with full git history | Lets us trace why code exists before deleting it, and cherry-pick AgentHub fixes later | ✓ Good — Chesterton's Fence checks relied on it |
| macOS only | Both machines are MacBook Airs. Big code and CI reduction. | ✓ Good — Phase 1 removed Windows/Linux code and CI |
| Tabs + sidebar instead of Hub grid | Simpler navigation for a plain terminal | ✓ Good — Phase 2 |
| One Share action = tailnet peers + web link | User wants sharing to automatically cover both desktop and browser | ✓ Good — Phase 4 |
| Keep CLI `attach` | Fallback from Warp or any terminal; code already exists | ✓ Good — `portty attach`, reconnect + respawn in Phase 5 |
| Keep themes/plugins, notifications/updates; drop file browser | User's explicit choice | ✓ Good — themes later reduced to light/dark |
| Only macOS light/dark, following the system (drops the theme library) | Simpler, consistent look across app and terminals (user decision 2026-11-15) | ✓ Good — Phase 2 |
| Radical simplicity: one share state, full control, tailnet only; no Funnel, no read-only links | User wants Portty MUCH simpler than AgentHub (2026-11-15) | ✓ Good — Phase 4 |
| Remove session chat (reverses the earlier "keep chat") | Not needed for remote terminal control (user decision 2026-11-15) | ✓ Good — Phase 2 |
| v1.2.0 ships on dompurify 3.4.17; the bump waits for the 14-day age rule and lands in v1.2.1 | The advisory's mode is not in our config, so waiting 5 days costs nothing but a scanner flag | — Pending (v1.2.1, 2026-11-28) |
| Website portty.app; private repo scottkw/portty | User decision 2026-11-14 | — Pending (site not yet linked) |
| No Homebrew. GitHub release DMGs plus a GIFsmith-style update check, download and verify | Same distribution model as GIFsmith/TransomWM | ✓ Good — Phase 6; adds signing-identifier check |
| macOS-native GUI redesign, folded into Phase 2 | macOS-only app no longer needs cross-platform chrome; redo the UI once alongside tabs + sidebar (user decision 2026-11-15) | ✓ Good — plus 2026-11-18 polish |
| Daemon respawn from GUI poller + CLI, single-instance flock | Remote Mac must recover on its own; no one can log in to fix it | ✓ Good — Phase 5 R6 |
| Updater verifies DMG signing identifier, not just Team ID | Same team signs GIFsmith; blocks cross-app and downgrade swaps | ✓ Good — Phase 6 WR-01 |
| Make scottkw/portty public before the first release | The anonymous Releases API returns 404 for private repos, so update checks would never see a release | ✓ Good — public; v1.1.0 released |
| Mobile UI served by each host Mac; portty.app/app is a static launcher only | Trusting the website's origin would turn a website compromise into shell access on every Mac | ✓ Good — v1.2 Phase 14 |
| Remote localhost URLs proxied over the tailnet into the normal browser, no embedded browser | Wails v2 has a single web view; the proxy covers the real need (remote dev servers) | ✓ Good — v1.2 Phase 13 |
| Path click previews only paths the session printed | Keeps "no generic remote file-read API" | ✓ Good — v1.2 Phase 12 |
| Upgrades hand live sessions to the new daemon; DEBT-08 consent stays as the fallback | Upgrading the unattended office Mac must never cost a session | ✓ Good — v1.2 Phase 9 |
| Hardening checks fail toward the old daemon (takeover refuses an unconfirmed pid; socket 0600 with no process-wide umask) | A false refusal costs a consent prompt; a leaked umask or wrong pid could cost the remote Mac | ✓ Good — Phase 15; real two-build upgrade chain passed in the VM (M-155) |
| The viewer you type in sets the PTY size, also for `portty attach` (rows-1 under its bar) | One grid-owner rule for every viewer; a passive CLI watching a taller GUI grid keeps today's behaviour | ✓ Good — Phase 15 (user decision 2026-11-23) |
| Desktop sharing over WebRTC (pion) inside Portty, tailnet only with no STUN/TURN/cloud | One app for terminal + desktop, browser and iPhone viewers, smoother than VNC; corp Mac restricts Screen Sharing (user decision 2026-11-24) | ✓ Good — v2.0 shipped; ICE-lite over the tailnet works in Chrome, Safari, Wails and iPhone |
| v2.0 targets Apple Silicon only, minimum macOS 14 | Both Macs are Apple Silicon; native capture makes universal cgo builds costly; 14 enables newer ScreenCaptureKit and the persistent-capture entitlement path (user decision 2026-11-24) | ✓ Good — Phase 18.1 pipeline; one arm64 build under both DMG names |
| Click-to-share guests are view-only until the sharer allows control per person | Guests are other people on the tailnet with write access to a desktop (user decision 2026-11-24) | ✓ Good — Phase 22 |
| Click-to-share desktop links may be opened by other people on the tailnet, not only the host's own account | User wants to show a desktop to tailnet colleagues; widens MOB-05 for desktop links only (user decision 2026-11-24) | ✓ Good — Phase 22 with 22-SECURITY.md; live second-account check still pending |
| Capture host lives in the daemon, not a launchd helper (FEAS-02) | Spike rule row 7: one TCC identity, survives SSH kickstart, no extra process to keep alive | ✓ Good — Phase 17 decision, held through Phases 19-23 |
| Remote unlock ships for the host's own account only | Phase 17 proved typed unlock at the lock screen; guests must never get it | ✓ Good — Phase 23; no 23-SECURITY.md yet (audit tech debt) |
| Complete v2.0 before the owner's Macs install v2.0.1 (SC4) | Owner delegated and asked to move on; v2.0.0/v2.0.1 published and verified, install paths carried as open items | — Pending (SC4 open) |
| Unknown leading flags are a usage error (exit 2); only no-args and macOS launch arguments (`-psn_*`, `-NS*`, `-Apple*`) start the GUI | A CLI call over SSH must never start a GUI, and a Finder/Dock/login-item launch on the remote Mac must never be refused | ✓ Good — Phase 16 (user decision 2026-11-23); every launch path passed in the VM (M-156) |
| Fix CI flakes before new features in v2.1 (tests wait on events; no sleeps or longer timeouts) | A red run must point at a real fault; reruns hide real races (owner decision 2026-11-28) | ✓ Good — v2.1 Phase 24; one more flake found and fixed the same way in Phase 26, no recovery reruns |
| Mac-reported shortcuts ride an optional field on the hello and on control-granting rights, protocol version unchanged | Older viewers ignore it; guests get control after their hello, so rights must carry it too | ✓ Good — v2.1 Phase 25; three viewer surfaces proven in the VM |
| Owner's office-Mac rc check replaced by VM browser and emulated-iPhone checks | The owner asked "Can't you do this with the VMs?" | ⚠️ Revisit — real iPhone (iOS Safari) not covered; optional follow-up |
| `portty kill`/`rename`/`unshare` resolve names like share/attach, but need at least 8 characters for an ID prefix | A one-letter abbreviation of a name must never kill or unshare an unrelated session | ✓ Good — Phase 16 (code review WR-01); unshare added by quick 261123-kcr (audit W-2) |
| Add SSH and SFTP to any host; bring back a file browser and editor for SFTP only | User wants SSH servers and their files in the same app as Portty shells (user decision 2026-12-28) | — Pending (v3.0) |
| iCloud sync of connections and credentials is opt-in and off by default | Credentials leave the Mac only when the user asks; Portty must work without iCloud (user decision 2026-12-28) | — Pending (v3.0) |
| A dropped SSH link waits for the user to click Reconnect; no auto-reconnect or tmux | User decision 2026-12-28 | — Pending (v3.0) |

## Evolution

This document evolves at phase transitions and milestone boundaries.

**After each phase transition** (via `/gsd-transition`):
1. Requirements invalidated? → Move to Out of Scope with reason
2. Requirements validated? → Move to Validated with phase reference
3. New requirements emerged? → Add to Active
4. Decisions to log? → Add to Key Decisions
5. "What This Is" still accurate? → Update if drifted

**After each milestone** (via `/gsd-complete-milestone`):
1. Full review of all sections
2. Core Value check: still the right priority?
3. Audit Out of Scope: reasons still valid?
4. Update Context with current state

---
*Last updated: 2026-12-28 at the start of milestone v3.0*
