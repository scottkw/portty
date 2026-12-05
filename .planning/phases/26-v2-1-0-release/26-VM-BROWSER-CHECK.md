# Phase 26 VM check: M-241 in the browser viewer and the (emulated) iPhone web viewer, on v2.1.0-rc.1

Date: 2026-12-05 (UTC). Build: the **v2.1.0-rc.1 release DMG** (`portty-v2.1.0-rc.1-darwin-arm64.dmg`, sha256 `e8d68441...b04c7`, matches the release's `checksums.txt`) in both VMs. No tag was pushed and no code changed.

Roles as in `26-VM-CHECK.md`: office = `portty-test` (the remote Mac whose Spaces are switched), home = `portty-test-2` (the viewer, now a browser). macOS 27.2 in both. Every capture, input, AX call and browser action ran inside the VMs over ssh. The host only downloaded the release DMGs into the session scratchpad and compiled one helper (a small Go CDP client, compile only). The desktop link was read inside office from its daemon socket (`GET /desktop/link`) and was only ever written to `~/p19/link.txt` (mode 0600) in the guests. The page was loaded with a CDP `Page.navigate` built inside home from that file. No output or file here carries the link or token. Nothing contacted the host's tailscaled or a 100.x address from the host. Neither VM was stopped.

**RESULT: PASS for the browser viewer and PASS for the emulated iPhone viewer.** Both show Previous Space **⌃⌘←** and Next Space **⌃⌘→**, and choosing them really switches office's Space. Spotlight works from both. After the upgrade office had its permissions and did not show "Needs permission".

## Office upgraded to rc.1 the owner's way

- Office started on the scratch v2.1.0 from `26-VM-CHECK.md`. A v2.1.0 daemon would refuse a handoff from v2.1.0-rc.1 (semver ranks it older), so the scratch build was stopped (`launchctl bootout`, GUI killed), and v2.0.1 from its release DMG (sha256 `5b6e501a...`, matches its `checksums.txt`) went into /Applications with `ditto` and was opened. `/health` reported `v2.0.1`. Its probe gave `{"sr":true,"ax":true}` and `/desktop` reported state `idle` with always-available on.
- The rc DMG was copied to the VM's `~/Downloads`, given a Safari-style `com.apple.quarantine`, opened with `open`, and Portty was opened through Finder (`tell application "Finder" to open POSIX file ...`), as in `26-RC1-INSTALL-CHECK.md`.
  1. Gatekeeper: "“Portty” is an app downloaded from the Internet. Are you sure you want to open it?" with the disk-image text, the checkbox and **Open / Show Disk Image / Cancel**. Pressed **Open** (AXPress) at 03:32:15.
  2. Mover, about 2 s later: "Replace Portty 2.0.1 in Applications?" / "This copy is version 2.1.0-rc.1." Pressed **Replace** at 03:32:24.
  3. Installer: `installer: updated` at 03:32:33. `update-result.json`: `outcome updated`, `2.0.1` to `2.1.0-rc.1`. The DMG went to the Trash with **no Downloads-folder prompt**. This VM granted Portty Downloads access in earlier phases, so this does not contradict the prompt seen on `portty-test-2`.
- After the upgrade: `/health` `v2.1.0-rc.1` (daemon 22721, under launchd), one GUI and one daemon, both from /Applications. `codesign`: `app.portty.Portty`, team `S2K7P43927`. (`spctl` in this VM reports `override=security disabled`. The Gatekeeper dialog still appeared because of the quarantine flag.)
- The Spaces remap from `26-VM-CHECK.md` was confirmed before the check: `AppleSymbolicHotKeys` 79 = `[65535,123,9699328]` and 81 = `[65535,124,9699328]`, enabled (Ctrl+Cmd+Fn Left/Right, typed integers).

## Permission state after the upgrade (what the owner was warned about)

- **Office: no "Needs permission".** Before the upgrade, the system TCC.db had `kTCCServiceScreenCapture` and `kTCCServiceAccessibility` for `app.portty.Portty`, both `auth_value 2` (allowed), with the Developer ID requirement (`identifier "app.portty.Portty" and anchor apple generic ... leaf[subject.OU] = S2K7P43927`). After the rc.1 install, `GET /desktop/permissions` gave `{"sr":true,"ax":true}` and `/desktop` reported state `idle`, then `streaming` with the viewer on. There was no `needs_permission` and no probe warning in the daemon log. No re-grant was needed.
- **Home (`portty-test-2`) still reports `needs_permission`,** as recorded in `26-RC1-INSTALL-CHECK.md`. That VM never had a Screen Recording grant for the release-signed app (its earlier grants were for ad-hoc and scratch builds). Office is the Mac that held a release-requirement grant before the upgrade, and that grant carried over. This supports the expectation that the office Mac keeps its grants. The "check Settings, Sharing" owner step stays as a safety net.

## Browser viewer (Google Chrome 158 in home)

Chrome was already installed in home. It was started with a throwaway profile and DevTools on loopback only (`--user-data-dir=/tmp/p26-chrome-profile --remote-debugging-port=9222 --remote-debugging-address=127.0.0.1`). It was driven by `~/p26/cdp`, which keeps one DevTools session open and sends `Runtime.evaluate` for reads and `Input.dispatchMouseEvent` (real press and release) or `Input.dispatchTouchEvent` for clicks. The Safari WebDriver route from `26-VM-CHECK.md` was not retried.

| Step | Result |
|------|--------|
| Load the always-available link | Page "Portty Desktop" at `/desktop/`. Status "Streaming". The picture was live: `<video>` at 2560×1440 with decoded frames rising 55 → 78 in 3 s. Office `/desktop`: `streaming`, `viewers 1`, `control ok`, surface Main Display. Mode was Control. |
| Send Keys hints | Cmd+Tab ⌘⇥, Cmd+Space ⌘Space, Mission Control ⌃↑, **Previous Space ⌃⌘←**, **Next Space ⌃⌘→**, Lock Screen… ⌃⌘Q. All enabled. |
| Next Space | Office active Space **1 → 4** (`SLSGetActiveSpace` via `~/p26/obs`). Home stayed on 1. |
| Previous Space | Office **4 → 1**. Home stayed on 1. |
| Spotlight (Cmd+Space item) | The layer-23 `Siri` panel appeared in office. Choosing it again closed it. |

**Browser viewer: PASS.**

## iPhone web viewer: Chrome device emulation, not a real iPhone

The same Chrome tab, same DevTools session, with `Emulation.setDeviceMetricsOverride` (390×844, DPR 3, `mobile:true`, portrait), `Emulation.setTouchEmulationEnabled` (5 touch points), `Emulation.setUserAgentOverride` (iOS 18.5 Mobile Safari UA, platform `iPhone`) and `Emulation.setEmitTouchEventsForMouse`, then a reload. Taps were CDP touch events (`touchStart`/`touchEnd`). **This is Chromium emulating an iPhone, not iOS Safari on a real iPhone.** It exercises Portty's phone layout and its touch handlers. It does not exercise WebKit or iOS behaviour, such as the iOS autoplay rule or the real soft keyboard.

| Step | Result |
|------|--------|
| Phone layout | `matchMedia("(pointer: coarse) and (hover: none)")` true (Portty's `PHONE_QUERY`), `innerWidth` 390, DPR 3. The desktop toolbar was gone. The bottom bar "Desktop controls" (y 796, 44 pt) held **Main Display, Send Keys, Show Keyboard, More, Unmute**. The video was playing (2560 wide, frames rising). Office reported `streaming`, `control ok`. |
| Send Keys from the bottom bar | The menu opens upward. Hints: ⌘⇥, ⌘Space, ⌃↑, **Previous Space ⌃⌘←**, **Next Space ⌃⌘→**, ⌃⌘Q. |
| Next Space (bottom bar) | Office **1 → 4**. Home stayed on 1. |
| Previous Space (bottom bar) | Office **4 → 1**. Home stayed on 1. |
| Send Keys from the key row (after Show Keyboard) | The "Desktop keys" row: Esc, Tab, Ctrl, Opt, Cmd, four arrows, **Send Keys**. Its menu shows Previous Space ⌃⌘← and Next Space ⌃⌘→. Next Space moved office **1 → 4**. The key row closes after a pick, so it was reopened, and Previous Space moved office **4 → 1**. |
| Spotlight (bottom bar) | The `Siri` L23 panel appeared in office. A second pick closed it. |

Send Keys sits directly on the bottom bar, not under More. **Emulated iPhone viewer: PASS** (hints and real Space changes).

## Incidents and observations

1. **Tester slip (office): an old pre-v2.0 build was run.** Before the upgrade, a command meant only to list `~/ptest` also ran `~/ptest/Portty.app/.../Portty list --local`. That bundle is a `v1.2.0-vm16` VM build with no handoff support. It replaced the running v2.1.0 scratch daemon with its own. The next `Portty list --local` from /Applications printed `EnsureDaemon: version mismatch (daemon="v1.2.0-vm16", binary="v2.1.0"), restarting`, and launchd's v2.1.0 daemon came back (pid 22274). Both `daemon.log` and `daemon.log.1` were left at 0 bytes, so the earlier log is lost. Afterwards office listed no terminal sessions. Whether it had any before is not known: none was being tracked, and a daemon replaced without a handoff would end them. Always-available desktop stayed on. This is the pre-v2.0 binary's behaviour (it predates the handoff and its never-downgrade guard), it happened before the scratch build was replaced anyway, and it says nothing about rc.1. It is the second time an old `~/ptest` bundle has been run by mistake (see `26-RC1-INSTALL-CHECK.md`). Consider deleting `~/ptest/Portty.app` from both VMs.
2. The sound control read "Mute" (sound on) after the phone-layout taps. Sound was not part of this check and was not followed up.
3. Load in office reached a 1-minute average of 44 during the v2.0.1 launch. Nothing timed out, and the permission probe answered normally.

## Final state (both VMs left running)

- `portty-test` (office): v2.1.0-rc.1 in /Applications (GUI 22706, daemon 22721 under launchd). Always-available desktop on, `idle`, 0 viewers, permissions `sr:true ax:true`. Spaces 79/81 still Ctrl+Cmd+Left/Right. Active Space 1 of 2, unlocked. `~/Downloads` empty (the rc DMG is in the guest's Trash). The v2.0.1 DMG is in `~/rc1check`. The link is unchanged in `~/p19/link.txt` (same grant, so the same link as before the upgrade).
- `portty-test-2` (home): v2.1.0-rc.1 (daemon 10989), `needs_permission` as before. Chrome and its temporary profile were closed and removed. `~/p26/cdp` (the CDP helper) was added next to the observers.

## Blocking the final release?

Nothing found. The browser and emulated-iPhone surfaces show the Mac-reported Spaces chords and act on them. The upgrade kept office's Screen Recording and Accessibility grants. The only open item is the real iPhone (iOS Safari), which the VM cannot cover. The hint and chord code is the same code that passed here.
