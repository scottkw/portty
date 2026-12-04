# Phase 26 VM check: Mac-reported shortcuts in Send Keys (M-241..M-244, IN-02)

Date: 2026-12-04. Build: v2.1.0 scratch build of `e837c178` (branch `gsd/v2.1-host-shortcuts`, CI green), made with the Phase 23 recipe (`p23-rig.sh build` → `p22-rig.sh build22`: `git archive HEAD`, tags `wailsassets vmdesktop`, Developer ID signature, outside the repo). Not an rc. No tag was pushed.

Roles: office = `portty-test` (the remote Mac: Portty GUI and daemon, the shortcuts being read and acted on), home = `portty-test-2` (the viewer: the real Portty.app's Desktop tab). macOS 27.2 (26B123) in both. All capture, input posting, preference writes and AX calls ran inside the VMs over ssh. The host only compiled helpers (Swift, compile only) and the app. Nothing contacted the host's tailscaled or a 100.x address from the host. Neither VM was stopped.

## Setup

- Both VMs had been stopped for 4 days. On boot both nodes were still logged in and signed under Tailnet Lock. No re-key was needed.
- Office started on v2.0.0 and home on v2.0.1. For M-244 part 1, home's own v2.0.1 bundle (Developer ID, `app.portty.Portty`) was copied into office (office `/health` reported `v2.0.1`), and v2.1.0 was installed on home. After that row, office got v2.1.0 too (`/health` `v2.1.0`).
- Observers (helpers built on the host, run only in the guests): `obs` (SkyLight `SLSGetActiveSpace` and `SLSCopyManagedDisplaySpaces`, `CGSSessionScreenIsLocked`), `wins`/`wpos` (CGWindowList), `lsappinfo` (front app), `axin` (AXPress on a titled element inside a named ancestor). Office has two Spaces (managed ids 1 and 4). A local Ctrl+Right/Ctrl+Left posted in office moved it 1→4→1, which shows the observer sees real switches.
- Effect signals: Space = active id change; Mission Control = a full-screen `Dock` window at layer 20 appears, then goes on the second press; Spotlight = a layer-23 panel owned by `Siri` (on macOS 27.2 a local Cmd+Space makes the same window); Cmd+Tab = the front app changes; Lock Screen = `CGSSessionScreenIsLocked` true (then unlocked with `p19-rig.sh unlock`).
- Send Keys was driven in the Desktop tab by AXPress on the `Send Keys` pop-up and then on the menu item. Hints were read from the AX titles (`<label> <hint>`).

## Step 1: the VM's real `com.apple.symbolichotkeys`, compared with the table

The VM's dictionary before any change (`defaults export`) is sparse. macOS stores only the ids it has touched:

| id | enabled | parameters | Table (`hotKeyDefaults`) |
|----|---------|------------|--------------------------|
| 15-26 | false | none | not in the table; skipped (no value) |
| 60 | false | (32, 49, 262144) = Ctrl+Space | inputSourcePrevious Ctrl+Space ✓ (reported off, as stored) |
| 61 | false | (32, 49, 786432) = Ctrl+Opt+Space | inputSourceNext Ctrl+Opt+Space ✓ (reported off) |
| 79, 81 | true | none | spaceLeft/spaceRight: no value, so the table default is used ✓ |
| 80, 82 | true | none | not in the table (the Shift variants); skipped |
| 164 | true | (262144, 9223372036854775807), two parameters | not in the table; skipped as malformed (`host-shapes` fixture already covers it) |

The only full list on the guest, the User Template plist (`/System/Library/Templates/Data/Library/User Template/English.lproj/Library/Preferences/com.apple.symbolichotkeys.plist`), has exactly the same entries minus 79-82. So macOS ships no complete defaults list, and the rest of the defaults live inside WindowServer. Every id and value present on the VM matches the table and the fixtures. The table's defaults for the four ids the Send Keys menu uses (32 Ctrl+Up, 64 Cmd+Space, 79 Ctrl+Left, 81 Ctrl+Right) were proved by behaviour in M-244: each default chord did its action. **No mismatch, no code change.**

## Results

| Row | Verdict | Evidence |
|-----|---------|----------|
| M-244 part 1: v2.1 Desktop tab → v2.0.1 Mac, default shortcuts | **PASS** | Hints: Cmd+Tab ⌘⇥, Cmd+Space ⌘Space, Mission Control ⌃↑, Previous Space ⌃←, Next Space ⌃→, Lock Screen… ⌃⌘Q. Next Space: office active 1→4; Previous Space 4→1; Mission Control: Dock L20 window present, gone after the second press; Cmd+Space: the Spotlight panel appeared; Cmd+Tab: front app Portty→Finder; Lock Screen… opened the "Lock This Mac" confirm, office stayed unlocked until Lock Screen was pressed, then `locked=true`. Home's own Space stayed 1. |
| M-244 part 2: v2.1 Mac, default shortcuts | **PASS** | Same six hints as against v2.0.1. Next/Previous Space 1→4→1, Mission Control open/close, Spotlight panel, Cmd+Tab Portty→Finder. Home stayed on Space 1. |
| M-241: Spaces remapped to Ctrl+Cmd+Arrow | **PASS in the Desktop tab** (browser and iPhone surfaces not run, see Limits) | Wrote 79 = (65535, 123, 9699328) and 81 = (65535, 124, 9699328) (Ctrl+Cmd+Fn, as System Settings stores them), then ran `activateSettings -u`. Local check in office: old Ctrl+Right did nothing; Ctrl+Cmd+Right/Left moved 1→4→1. Fresh connect (tab closed and reopened; office daemon pid unchanged): **Previous Space ⌃⌘←, Next Space ⌃⌘→**, other hints unchanged. Next Space 1→4, Previous Space 4→1, home stayed on Space 1; Mission Control open/close; Spotlight panel; Cmd+Tab Finder→Portty; Lock Screen… through the confirm locked office (`locked=true`), then unlocked. |
| M-242: change seen at next connect, no Portty restart | **PASS** | 81 changed to Ctrl+Opt+Right (9175040). Reconnect: Next Space read **⌃⌥→** and moved office 1→4 (Previous Space ⌃⌘← moved it back). 81 set back to Ctrl+Cmd+Right. Reconnect: Next Space read **⌃⌘→** again and moved 1→4. Office daemon pid 3279 before and after: no restart. |
| M-243: Spotlight off shows as off | **PASS** | 64 set to `enabled=false` (Cmd+Space kept as the value). A local Cmd+Space in office then opened nothing (macOS honours it). Reconnect: the item read **"Cmd+Space Turned off on this Mac"** and AX reported it disabled; choosing it opened no Spotlight panel. 64 set back to enabled. Reconnect: **⌘Space**, enabled, and choosing it opened the Spotlight panel. |
| Read latency (25-UAT test 5) | **PASS (indirect)** | Every connect in M-241..M-243 (6 fresh connects) delivered the Mac's current chords, so the read finished inside the 500 ms `shortcutsWait` each time. The daemon logs at Info level, so the `desktop: shortcuts unreadable` debug line can't be seen either way. |
| IN-02: F-key shortcut without the Fn flag | **FAIL (latent)** | Show Desktop (id 36 absent, so the default F11) posted locally in office as vk 103: **without Fn nothing happened** (window positions unchanged after two presses); **with Fn (0x800000) Show Desktop fired** (every window pushed off to the edges) and a second press brought them back. `KeyFlags` (`internal/screencap/keytable.go`) adds Fn/NumericPad only for vk 0x7B-0x7E, so Portty's injector would post a host-reported `showDesktop: ["F11"]` without Fn, and it would not fire. None of the six Send Keys items uses an F-key or keypad key, so this does not affect v2.1 as shipped. The keypad-shortcut half was not run (no default shortcut uses a keypad key). |

## Findings and incidents

1. **IN-02 is real (latent).** Widen `KeyFlags` so Fn is added for the F-keys (and Home/End/PageUp/PageDown/ForwardDelete/Help), and NumericPad for the keypad keys, before any client adds an item for such a key. This also matters for a viewer pressing a real F11 in the picture (pre-existing v2.0 behaviour, not a v2.1 regression). It does not block the rc.
2. **Writing the prefs with the old-style `defaults write ... -dict-add 79 "{...}"` syntax stores every number and bool as a string.** WindowServer then keeps the old chord, so it is not a valid way to remap. Use `defaults export` → `plutil -replace ... -json` → `defaults import` → `activateSettings -u` (as here) or System Settings. If the owner is given a command for the office-Mac check, it must be the typed form.
3. **Office's system tailscaled exited during the run** (launchd last-exit status 1, around 18:00 guest time; no log file, no `KeepAlive` in its plist, and nothing in the unified log). The office node went offline for about 22 minutes and the Desktop tab showed "Can't reach this Mac". `launchctl kickstart -k system/com.tailscale.tailscaled` inside the VM brought it back with its existing key, still signed under Tailnet Lock (no re-key). The cause is unknown. It is VM tooling (the system tailscaled), not Portty's own tsnet node.
4. **Incident: one accidental Desktop connect to a real Mac.** The home sidebar reflowed between an AX read and a position-based click (a third peer row appeared above the office VM), so the click opened a Desktop tab to the owner's personal MacBook Air. It showed "Connecting…" for about 15 s and was closed by AXPress on its close button. No Send Keys or input was sent. From then on, peer rows were pressed only through a scoped AXPress inside the office VM's own list.
5. **Safari route not usable this run.** Two attempts: first a stale Safari blocked the WebDriver session; after a restart, the session's script context stayed on `about:blank` while `/url` reported the viewer page, and a refresh hung. The Safari session was closed. All rows used the Portty app's Desktop tab.

## Limits

- M-241's browser-viewer and iPhone-web-viewer surfaces were not run in the VM (Safari WebDriver failure above; no iPhone in the VM). The hint and chord logic is shared code (`DesktopSendKeysMenu`, the same `shortcuts` event in `desktopClient.ts`), and the owner's office-Mac check covers the browser and iPhone surfaces.
- Prefs were changed through cfprefsd (`defaults import`), not by clicking in System Settings. Both go through cfprefsd, and M-242 shows that the long-running daemon picks up a cfprefsd write on its next read.
- The hello's `shortcuts` field was not captured off the wire. Remapped hints (⌃⌘←, ⌃⌥→, "Turned off on this Mac") can only come from that field, because the fallback is today's chords.

## Final state (both VMs left running)

- portty-test (office): Portty v2.1.0 (scratch build of `e837c178`), daemon running, always-available desktop on, tailnet online and signed. Shortcuts: 79 and 81 remapped to Ctrl+Cmd+Left/Right (typed integers); 64 now has an explicit entry, enabled with Cmd+Space (it was absent before; same effect); 60/61/80/82/164 unchanged. Active Space 1 of 2, unlocked.
- portty-test-2 (home): Portty v2.1.0 (was v2.0.1), the Desktop tab to office open, tailnet online and signed. Safari closed.
- Helper binaries in `~/p26` in both guests (observers and `axin`). `~/p19/link.txt` (mode 0600) holds the desktop link in both, as in earlier phases.

## Blocking the rc?

Nothing. Recommended before the office-Mac check: give the owner the typed-plist command form (finding 2) if a command is used rather than System Settings. The IN-02 `KeyFlags` widening can follow as a separate fix.
