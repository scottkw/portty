# Milestones

## v2.1 Host Shortcuts (Shipped: 2026-12-05)

**Phases completed:** 3 phases (24-26), 8 plans, 17 tasks

**Delivered:** Send Keys uses each Mac's own configured system shortcuts (Next Space works on a Mac with Spaces remapped to Ctrl+Cmd+Arrow), and the CI suite no longer fails at random. Released as v2.1.0 (https://github.com/scottkw/portty/releases/tag/v2.1.0, tag on 28489bb2).

**Closeout:** override_closeout. Audit tech_debt, 12/12 requirements, 3/3 phases, integration 7/7, flows 3/3. The override is for the verification digests only: 24-VERIFICATION and 25-VERIFICATION read "stale" because later commits legitimately edited files they cover (Phase 25 edited internal/desktop/manager.go, and the Phase 26 close edited TESTING.md's M-241..M-244 Last run lines). Both reports passed, and CI passed on every later commit, including the v2.1.0 tag. Known verification overrides: 0 newly acknowledged, 51 carried forward (audit-open was clear after Phase 25's UAT was closed with the Phase 26 VM results).

### Known Gaps
- Phase 26 SC2 (the owner's office-Mac rc check) was waived by the owner for the VM Chrome and emulated-iPhone checks. Optional follow-up: M-241 on the office Mac and a real iPhone (iOS Safari).
- CIFL-01 one-week no-rerun watch still running (to about 2026-12-11). So far: one tag-run flake (TestHandoff_RefusesPIDMismatch, a sixth test) fixed in 8300155f, with no recovery rerun.
- IN-02 (latent): F-key and keypad chords are posted without Fn/NumericPad and do not fire. No v2.1 Send Keys item uses one.
- Phase 24 WR-01/IN-01 (stall clock stamped before src.Start; fanDone retry edge) and the @catch (id) follow-up for the sibling .m bridges. Full list: milestones/v2.1-MILESTONE-AUDIT.md.

**Key accomplishments:**
- The five v2.0 timing-sensitive tests (and the relay setupTestServer cleanup gap) wait on events instead of time and pass 60 runs in a row under -race -cpu=1. One product race was fixed: the takeover share server under startMu.
- The Mac reads com.apple.symbolichotkeys fresh on every connect (a cgo CFPreferences bridge with a sanitizer, parsed in Go) and reports every action in the spec's table, with macOS defaults, remaps and disabled entries.
- An optional `shortcuts` field goes on the own-account hello and on the rights message that grants a guest control. View-only guests never get it, a failed read leaves it out with one debug line, and the protocol stays v1.
- Send Keys sends the Mac's reported chord, shows it as a hint (Previous Space ⌃⌘←), disables items the Mac turned off ("Turned off on this Mac"), and keeps today's chords for Macs that report nothing. This is shared by the Desktop tab, the browser and the iPhone viewer.
- v2.1.0 published after VM proof on all three viewer surfaces. Both DMGs are notarized and stapled, and a v2.0.1 VM self-updated to v2.1.0 with its terminal session intact.

---

## v2.0 Desktop Sharing (Shipped: 2026-11-28)

**Phases completed:** 8 phases (17, 18, 18.1, 19-23), 96 plans, 37 tasks

**Delivered:** The office Mac's whole desktop can be used from home in the Portty app, a browser or an iPhone, over the tailnet only (pion WebRTC, ScreenCaptureKit, hardware H.264, no STUN/TURN/cloud). Always-available mode works with nobody at the Mac; click-to-share links let other tailnet people watch, view-only until admitted and granted control. Full pointer and keyboard control, clipboard, system audio (starts muted), adaptive quality, display or window choice, and remote unlock of a locked Mac for the host's own account. Updates now install themselves (verify, swap, relaunch, roll back a bad build, DMG cleanup), and the release pipeline builds one arm64 notarized app, minimum macOS 14. Released as v2.0.0, then v2.0.1.

**Closeout:** override_closeout. Audit tech_debt, 37/39 requirements (DVWR-03 and DSHR-03 partial: real iPhone touch and a live second Tailscale account are human-only, not code gaps), 8/8 phases, 9/9 integration, 6/7 flows. Completed before Phase 23 SC4 closed, by owner decision. Phase verifications human_needed for real-Mac, iPhone and two-account checks. Known verification overrides: 20 newly acknowledged, 32 carried forward from a prior close (see STATE.md Deferred Items).

### Known Gaps
- Phase 23 SC4: no installed v1.2.x or Phase 18-era copy has updated from a published release yet. Closes when the home and office Macs install v2.0.1 through their updaters (M-93 step 3, M-172 step 4, M-171; or VM V-01/V-02).
- DVWR-03: iPhone trackpad mode and touch controls on a real iPhone (M-194..M-200).
- DSHR-03: guest link opened from a second Tailscale account (M-206, M-207).
- Office one-hour soak M-232 waived for VM H-03; 22 real-Mac rows from 23-14 deferred; no 23-SECURITY.md threat register for remote unlock (code review done, ME-01 fixed in v2.0.1). Full list: milestones/v2.0-MILESTONE-AUDIT.md.

**Key accomplishments:**
- A feasibility spike on real macOS and two Tart VMs settled every risky assumption with a recorded go/no-go matrix (24 rows: 19 GO, 2 NO-GO, 3 PARTIAL) and put the capture host in the daemon (FEAS-02).
- Self-installing updates: stage, hand off to a copy of the running app, RENAME_SWAP, relaunch, roll back a build that never becomes healthy, Trash the old app and the DMG; a first launch from a mounted DMG installs itself. Terminal sessions survive every path.
- An arm64-only release pipeline signs every nested Mach-O inside out with the v1.2 designated requirement, notarizes and verifies in CI, and publishes one build under both DMG names.
- Always-available desktop with nobody at the Mac: guided Screen Recording and Accessibility setup, live view in Chrome and Safari, stall watchdog, display kept awake, automatic reconnect, media bound to the tailnet address only, and the same link after an upgrade.
- Remote control from every viewer (pointer, keyboard, Send-keys menu, explicit clipboard), display or single-window choice, and display switching mid-session.
- A Desktop tab in the Portty app with Cmd shortcuts forwarded in control mode, and an iPhone viewer with trackpad mode and touch controls.
- Click-to-share for tailnet people: Admit by tailnet identity, view-only until granted, instant stop and revoke, a "shared with N" indicator, a 0600 audit log and soft control hand-off.
- System audio (Opus, starts muted), sharp-when-still and smooth-when-moving video with per-viewer adaptation, and remote unlock (10 of 10 clean unlocks in the VM, password never stored or logged, never offered to guests). v2.0.0 published after an rc.1-rc.9 dry run; v2.0.1 published and verified.

---

## v1.2 Previews, Remote URLs, Mobile (Shipped: 2026-11-23)

**Phases completed:** 8 phases, 67 plans, 25 tasks

**Delivered:** Upgrading Portty no longer costs a session: the new daemon takes over live shells and history and viewers carry on by themselves. Remote sessions got easier to work in: `portty open` and Cmd-click preview images, PDFs and Markdown; remote `localhost` links open in the normal browser through a consented tailnet proxy; and the share view works on an iPhone (key bar, Home Screen, reconnect after sleep), limited to the host's own Tailscale account. Released as v1.2.0.

**Closeout:** override_closeout. Re-audit tech_debt, 26/26 requirements (UPGR-01..05, INPT-01..06, PREV-01..05, PATH-01..02, URL-01..03, MOB-01..05), 14/14 integration, 7/7 flows; W-2 fixed after the audit (quick 261123-kcr). Phase verifications marked stale only by a TESTING.md note edit after re-verification. dompurify 3.4.18 deferred to v1.2.1 (14-day rule, user decision 2026-11-23). Known verification overrides: 7 newly acknowledged (1 more resolved in place), 25 carried forward from a prior close (see STATE.md Deferred Items).

**Key accomplishments:**
- A hub can be frozen at a read boundary, exported to gob-able plain data (ring with its end offset, history, modes, wraps, charset state, grid, an emulator seed that carries the main screen behind a full-screen app) and rebuilt as a staged hub whose deltas, renders and continuations equal a reference hub's; viewers can be told 1012 service restart.
- The INPT-05 flake was caught failing 3 of 20 times in a full-package `-race -count=20` run, at the "running" assertion. Its cause is that the exit watcher had already stopped the PTY-less spy session. The test is now split into a real-PTY running case and a stopped case that waits for the exit watcher. The split passes 200 of 200 runs under -race, and the whole repo passes one `-race -short` run.
- Every new session gets `PORTTY_SESSION_ID=<its id>` (generated before spawn, required over any inherited value) and `PATH=<configDir>/bin:<daemon PATH>`, where `<configDir>/bin/portty` is an atomically refreshed symlink to this build's resolved executable.
- `portty open <file>` reads the file in the shell, checks the type by content (or by extension plus content for SVG and Markdown), and posts the bytes, base name, MIME type and a path-derived key to the daemon hosting the session. It never starts or restarts that daemon. Portty ▸ Install Command-Line Tool… links `/usr/local/bin/portty` to this copy through the macOS admin prompt, and never replaces anything already at that path.
- `portty open`'s file checks now live in the leaf package internal/previewfile (stat, non-blocking open, descriptor re-check, bounded read, type sniff, symlink-resolved key), with every CLI line unchanged, and the preview name cleaner moved to relay as CleanPreviewName.
- Every new Portty zsh session now reports its working directory with OSC 7 through an embedded `.zshenv` shim the daemon writes atomically and verifies before pointing ZDOTDIR at it, leaving the user's own startup files untouched and in their normal order.
- The relay hub parses OSC 7 inside the live emulator write and keeps a bounded log of directory changes keyed to absolute output rows, so each retained line resolves to the directory in effect when it was printed, and the log crosses upgrade handoffs.
- A write-capable viewer's MsgPathClick (0x13 plus the clicked text) now makes the host preview the file in every viewer, focused for the clicker, but only for text the session itself printed as a whole token, resolved against the directory in effect at the row it was printed, through `previewfile.Open`.
- Browser and peer viewers with a write capability can now Cmd-click printed paths through the share server's read pump, a read-only capability's click reaches nothing, the daemon reports API 4, and 12-SECURITY-REVIEW.md records the PREV-03 amendment and its argument.
- Every TerminalPanel (local tab, peer tab, browser viewer) now underlines path-like text under a held Cmd/Ctrl and sends a modifier-click to the host as one 0x13 frame on the session's own socket, but only after the host's replay meta said path clicks are available; a refused type or size shows a fixed 5-second notice in the clicking pane.
- Absolute output rows stay monotonic across ED 3 (History.Skip counts the dropped emulator scrollback), the first Cmd-click after leave-and-return to a changed cell works (mouseleave calls invalidate), and the real-Linkifier tests wait on events instead of sleeps.
- A peer tab that already saw the session-ended close now remembers it on the Tab (`sessionEnded`), and `peerConnectVerdict` maps a later `no_such_session` to `ended` instead of `share-stopped`, so clicking the tab again shows "Session ended" rather than "stopped sharing".
- ED 3 inside the alternate screen no longer double-counts main-screen scrollback (path-click rows), plus the IN-02/IN-06 tidy-ups, the unused PathClickAPI constant removed, and 30 s timeouts on two load-sensitive vitest cases.
- SUMMARY frontmatter `requirements-completed` now covers INPT-01..06, PREV-01..05 and MOB-01..05 for the audit's summary-extract reader, each backed by a passed VERIFICATION.md, and the selection-offset todo records its 7a37bfb4 triage.
- TESTING.md records Phase 16 (Section 2 note, PATH-02 row fixed, Category BG with M-156), IN-02/IN-03/IN-06 are marked fixed, the full Go `-race` and vitest suites passed once and clean (14 of 14 packages, 1826 of 1826 tests), and the three fixed todos are in completed.

---

## v1.1 Hardening (Shipped: 2026-11-19)

**Phases completed:** 2 phases (7 Hardening, 8 Debt Cleanup), 11 plans

**Delivered:** v1.0's reliability and test debt is closed. Daemon memory stays bounded under full-screen apps. Every pasted byte arrives, from every surface. The catch-up replay is faithful and query-free. Launch and upgrades do no wasted or destructive recovery work. The full test suite passes with nothing skipped, and tests never touch the host's config or tailnet.

**Closeout:** audit passed, 16/16 requirements (HARD-01..08, DEBT-01..08). 9 open items (8 todos plus the v1.2 seed) acknowledged and scheduled into v1.2 via SEED-261119-nus. Known verification overrides: 9 newly acknowledged, 25 carried forward.

**Key accomplishments:**
- A full-screen app no longer grows daemon memory: the alt screen keeps no scrollback (+0.1 MiB at 80 and 220 columns, where it used to grow 94-269 MiB). Main-screen history survives the app's exit.
- Pastes over 32 KiB arrive complete and in order from local tabs, peer tabs, the browser share viewer and `portty attach`. The 32 KiB per-frame guard stays. A dropped connection mid-paste says so, and a large paste no longer pins the CPU.
- Replays are faithful. They strip reply-eliciting queries, keep soft wraps, modes, charsets and OSC 8 links (with malicious links rejected), and binary output can no longer freeze a session.
- Peer tabs rejoin with a delta from an in-memory snapshot (bounded, keyed by host plus session).
- Launch and upgrade: the login-time launch blip has a root cause and a fix. A daemon that dies at spawn fails fast, an upgrade never leaves you with no daemon, and an upgrade with live sessions asks first (GUI dialog, or `--restart-daemon` on the CLI).
- Tests are hermetic and deterministic: HOME isolation, a test-binary tailnet guard (tests no longer probe the user's tailnet devices), fixed fan-out and CLI attach races, no `-skip`. Phase 7 security audit: 20/20 threats closed.

---

## v1.0 Portty v1.0 (Shipped: 2026-11-18)

**Phases completed:** 6 phases, 61 plans, 50 tasks

**Delivered:** AgentHub stripped to a plain macOS terminal, rebranded Portty, with tabs + sidebar, one-click tailnet sharing (peers + browser link), sessions that survive sleep, network changes and daemon death, and a verified GitHub-release update flow.

**Closeout:** override_closeout. Known verification overrides: 34 newly acknowledged, 0 carried forward from a prior close (see STATE.md Deferred Items).

### Known Gaps
- VERF-01: overnight two-Mac end-to-end test (M-84; M-85 lid sleep / AP switch). Code and two-VM evidence complete; physical run deferred by the user on 2026-11-18.
- Phases 2-6 verification human_needed: two-Mac UI checks (Phases 2-4) and first-real-release checks M-93 (Phase 6). Audit: milestones/v1.0-MILESTONE-AUDIT.md.

**Key accomplishments:**
- Every new session, from the New Session modal or `agenthub new [dir]`, now runs `GetShellPath()` with exactly `-l`. A real-zsh test proves it is a login shell. The modal is now a directory picker plus a read-only shell line, and the OpenCode theme/config code is gone.
- The shell shown in the New Session modal and Settings is now the exact binary the daemon spawns, resolved by one checked function: settings shellPath, else `$SHELL` if it is an absolute path to an existing executable file, else `/bin/zsh`. Agent-CLI detection and shell discovery are gone from the daemon, the Wails bindings and the UI. Settings → Paths now has exactly two rows: shell and tailscale.
- The daemon, webserver, tailnet peer metadata, CLI list and attach bar no longer carry cli/cli_type, and the webserver resolver now returns an explicit `ok` flag, so unknown sessions still 404 on `/api/sessions/{id}/info`.
- One app-wide 500 ms exit watcher (no deadline) closes the tab and removes the session on every shell exit; the exit toast, countdown, Keep Open, auto-close setting, tab dots, quit-dialog status, Hub status/attention UI and the briefing modal are deleted.
- Hidden-inset translucent window (HiddenInset ships, click-tested on macOS 27.2), 52px drag strips with no-drag controls, and a rebuilt native menu bar where Cmd+T opens New Session, Cmd+, opens Settings and Help > Portty Help opens https://portty.app.
- Chat, presence, typing, alias and self frames (0x30-0x37) are retired on both WebSocket read pumps, and the daemon chat/alias stores, the webserver chat routes and WhoIs identity, the relay presence hub, the sanitizer and the chat-only CORS helpers are deleted. Old clients' frames are dropped and their sockets keep working.
- The sidebar is now a macOS source list: a "This Mac" group fed by an always-on 3 s ListSessions poll, one group per tailnet peer that attaches through the unchanged capability handshake in a `<host> › <session>` tab, and a Tailscale footer. App launches straight into sidebar plus tabs with no Hub, Welcome or Help tab, and the sidebar hides and shows from its button, the tab bar and ⌃⌘S.
- Closing a tab now only detaches (the shell stays in the sidebar), a confirmed End Session... kills it, rename works in place on the tab and the sidebar row from one session list, and Share moved from the deleted status bar into a 52px pill-tab toolbar. While Tailscale is off, Share uses aria-disabled with aria-describedby pointing at the banner sentence, so the reason is visible on screen.
- Every dialog is now a light/dark macOS-style sheet under the toolbar, with no header ×, the buttons bottom-right and the primary on the accent. Focus is trapped by one `useDialogFocus` hook (Esc cancels, a scrim click does nothing, focus returns to the invoker). The Share dialog closes with a footer Done, and its Funnel consent gate is untouched.
- Homebrew distribution removed, the release pipeline builds and codesigns a `portty-<tag>-darwin-universal.dmg` with hdiutil, a brand gate (tests/check-brand.sh) runs in CI, README/CHANGELOG are rewritten for Portty, and the old product name now has zero hits in tracked files outside .planning/.
- Funnel, the public-write gate, join codes, QR codes, read-only links and the one-time shell share warning are deleted from every Go layer, the web pages and the Playwright fixture; each share now mints one read,write capability, and go-qrcode is gone from the module.
- The daemon now owns one in-memory share record per session behind `PUT /sessions/{id}/share`: share-on starts the tailnet share server once and returns a full-control link, share-off revokes, disconnects and stops the server when nothing is shared, and `portty share` / `portty unshare` and two new App bindings flip that same state. No server starts at boot and the password-gated LAN fallback is gone.
- Peers signed in to the same Tailscale account now get the host's shared sessions and the share's own capability through a WhoIs check that fails closed. Turning Share off disconnects every viewer with close code 1000 and the fixed reason `share stopped`. A dead link now opens a static "Link No Longer Works" page.
- `portty attach <host>:<session>` now works from any terminal: the local daemon finds the Mac in Tailscale's own peer list, gets the shared session and its capability through the same-account routes from 04-03, and the CLI attaches through the daemon's relay proxy. When the host turns Share off, the CLI prints `Portty: <host> stopped sharing <session>.` and exits 0. The GUI gets the same path as `ConnectPeerSession`.
- In-process harness of the real CLI attach path, one variant per hypothesis, and a fix for the one that went red: the catch-up replay no longer carries terminal queries, whose answers a joining terminal used to type into the shared shell. UAT gap 1's root cause is still not pinned.
- The detached daemon now writes to a 0600 daemon.log in its config dir instead of /dev/null. The host hub, the share server's read pump and the viewing daemon's proxy write `viewer-diag:` lines at each point where H-grid or H-net would show. The lines carry counts and sizes only, never tokens, links or typed bytes. TESTING.md M-83 says which lines to collect from both Macs.
- The share server now names the host by its MagicDNS short name (one `magicDNSLabel` rule shared with `peerShortName`), and with Tailscale off a shared session's Shared button opens the popover so its switch can stop sharing.
- The viewing daemon's proxy upstream conn and the CLI attach conn now read host frames up to `relay.ViewerReadLimit` (1 MiB, 4x the 256 KiB ring), so a GUI tab or `portty attach` joining a shared session with more than 32 KiB of history gets the whole replay instead of being dropped after the grid frame (UAT gap 4).
- Real xterm.js renders the Go wrapped replay exactly like the host. Guest resets and host grid changes now go through xterm's write queue (RIS, empty-write callback), so they apply in stream order. The scaled guest terminal is stretched so its scrollbar sits at the pane edge. Two VMs showed identical rows (29/29) after 390 KB of Claude-like output.
- The 05-10 wake/network detector now runs inside the GUI app and reaches every guest view as a Wails `system:wake` event, which App.tsx re-dispatches as a window `portty:wake` event. RelayClient handles it: if a backoff wait is pending, it redials at once and restarts the schedule; if the socket is open, it sends a probe. Browser views get the same handling when a watchdog tick arrives more than 5 s late. A WebSocket constructor that throws no longer kills the loop. Folded in: the sidebar's peer list now refreshes every 5 s while the window is visible and at once on focus or wake, instead of every 30 s.
- Matrix rows R1 to R8, plus the orchestrator's extra row R9, were run on the real tailnet (DERP-relayed) between two Tart VMs on build `39b0153e`. In each row the home VM watched the office session through both the GUI tab and `portty attach`. 8 rows pass and 1 fails. R6 FAIL: nothing restarts the viewing Mac's daemon, so after it dies both home viewers retry forever. The ECONNREFUSED question is answered with PASS: no transient condition made the host refuse a connection, so no viewer was falsely told sharing had stopped.
- When the viewing Mac's daemon dies, the GUI's 5 s poller or `portty attach` now starts it again in-process. GUI tabs, the CLI and new local tabs recover on their own in 1.4 to 5 s. R6 passes on the two Tart VMs.

---
