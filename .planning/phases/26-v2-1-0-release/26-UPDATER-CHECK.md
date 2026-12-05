# Phase 26 success criterion 4: a v2.0.1 Mac updates itself to the published v2.1.0

Date: 2026-12-05 (UTC). VM: `portty-test-2` (home role), macOS 27.2. v2.1.0 was the **Latest** GitHub release (published 16:49:43Z). Every launch, AX press and check below ran inside the VM over ssh. The host only downloaded the v2.0.1 release DMG and its `checksums.txt` into the session scratchpad. Nothing ran Portty, captured the screen or injected input on the host. Nothing contacted the host's tailscaled or a 100.x address from the host. No old `~/ptest` bundle was run. The VM was not stopped. No tag was pushed and no code changed.

**RESULT: PASS.** v2.0.1 found v2.1.0 on its own about 10 s after launch and showed the banner. One AXPress on **Update** downloaded, verified and installed it. /Applications holds v2.1.0, the launchd daemon reports v2.1.0, and the terminal session kept running with its history through the update. No dialog appeared.

## Back to v2.0.1 (rc builds never check for updates)

- Start: v2.1.0-rc.1 (GUI 10954, daemon 10989 under launchd). Always-available on, `needs_permission`, one older session.
- v2.0.1 DMG: `portty-v2.0.1-darwin-arm64.dmg`, sha256 `5b6e501a36634ad3a4c74016aa5bde8120d7f3a8ccffc635509bd854103d82fb`. It matches the release's `checksums.txt`, and the copy in the VM's `~/Downloads` matched too.
- Stopping rc.1: asking it to quit through AppleScript (`tell application id ... to quit`) returned "User canceled (-128)". I then booted the daemon out with `launchctl bootout`. The still-running rc GUI started a new daemon (24542) at once. Killing the GUI (SIGTERM), then a second bootout and a SIGTERM to the daemon, stopped both. Lesson: stop the GUI before you boot out the daemon. The older session ended with the rc daemon, as expected when there is no handoff.
- Install: mounted the DMG, `ditto` Portty.app into /Applications, detached it, then moved the DMG to `~/u26`. `--version` gave `v2.0.1`. `codesign`: `app.portty.Portty`, team `S2K7P43927`.

## The update

| Time (UTC) | Event |
|------------|-------|
| 16:52:10 | `open -a /Applications/Portty.app` (v2.0.1). GUI 24681, daemon 24689 under launchd. `/health` gave `v2.0.1`. |
| by 16:52:38 | AX tree: banner "Portty 2.1.0 is available." with **Update** and Dismiss. `update_notified` held `2.1.0` (written 16:52), so the once-per-version notification fired. The first automatic check runs 10 s after launch (`updateFirstDelay`). |
| 16:52:40–16:53:10 | New session `2a88e591…` made with `portty new`. Over `portty attach` (my own expect helper in `~/u26`, which runs only /Applications/Portty.app): `U26-MARK-1..3 pre-update`, `seq` lines up to `U26-HIST-0300`, and a background ticker that prints `TICK n time` each second and appends it to `~/u26/tick.log`. Then I detached. |
| 16:53:25 | `~/ptest/axpid 24681 press Update` returned `press: 0`. |
| 16:53:29 | New GUI 25053 started. |
| 16:53:32 | New launchd daemon 25090 started. |
| 16:53:35 | `/health` gave `v2.1.0` (pid 25072 for a moment, with no `launchd` field). By 16:54:00 it gave `v2.1.0`, `launchd:true`, pid 25090. |
| 16:53:36 | `update.log`: `installer started (copy 423ms, start 608ms)` and `installer: updated`. |

About **10 s** from the press to a v2.1.0 daemon, and about **85 s** from launch to the update being installed (most of that was me setting up the session). `update-result.json`: `outcome updated`, `2.0.1` to `2.1.0`, `keepDaemon false`. Through its own updater, v2.0.1 fetched `portty-v2.1.0-darwin-universal.dmg` into `~/Library/Caches/app.portty.Portty/updates`. That folder was empty afterwards. The old bundle went to the Trash as `Portty 16-53-36-654.app`.

**Dialogs: none.** No Gatekeeper, mover, Replace or Downloads-folder prompt, and no alert in the new GUI. The update path doesn't touch `~/Downloads` (the DMG stays in Caches), so no Downloads access was needed. The banner was gone after the restart.

## After the update

- `/Applications/Portty.app/Contents/MacOS/Portty --version`: `v2.1.0`. `codesign`: `app.portty.Portty`, team `S2K7P43927`.
- One GUI (25053) and one daemon (25090, `app.portty.Portty.daemon` under launchd), both from /Applications.
- **Session survived:** `portty list --local` still shows `2a88e591…` `shell` `running`. The shell PIDs were the same before and after (24804 login shell, 24851 ticker subshell). `ticks.sh` over `tick.log`: 55 ticks, 1 to 55 at the time of the check, **no gaps, no duplicates**. Around the swap the ticks came every 1.3–2 s instead of 1 s, which is VM load, and none was lost. Re-attaching after the update replayed `U26-MARK-1/2/3 pre-update 16:53:05/05/06`, `U26-HIST-0298..0300` and `TICK 1` through `TICK 58`. So output written during the handoff reached the session's history.
- **Always-available desktop: still on.** `desktop.json` has `alwaysAvailable: true`, and `/desktop` gives `alwaysAvailable:true`, `tailscale ok`, `launchd true`.

## Permission state

- Before and after: `GET /desktop/permissions` gave `{"sr":false,"ax":false}`, and `/desktop` reported state `needs_permission`. **Nothing changed.**
- System TCC.db (read-only, with sudo) has one row for `app.portty.Portty`: `kTCCServiceAccessibility`, `auth_value 0` (denied), `auth_reason 4`, last changed 2026-12-05 02:45 (during the rc.1 install). It has no `kTCCServiceScreenCapture` row. This VM never had a Screen Recording grant for the release-signed app (see `26-RC1-INSTALL-CHECK.md` and `26-VM-BROWSER-CHECK.md`). So this run can't show whether an existing grant survives the self-update. It does show the self-update didn't add or change permission rows. `26-VM-BROWSER-CHECK.md` showed `portty-test`'s release grant surviving a DMG-route upgrade. Both paths install the same signed bundle to the same path.

## Problems and notes

1. AppleScript `quit` against the rc GUI returned "User canceled", and booting the daemon out while the GUI ran just made the GUI start a new daemon. Stop the GUI first. This came up while setting the test up, not in the updater.
2. For about 3 s, `/health` was answered by a short-lived v2.1.0 daemon (pid 25072) with no `launchd` field. Then the launchd daemon (25090) took over. The session stayed up through that change.
3. Recording the notification: the `update_notified` file shows it was sent. I didn't read the notification banner itself.

## Final state (VM left running)

`portty-test-2`: v2.1.0 in /Applications (GUI 25053, daemon 25090 under launchd). Session `2a88e591…` is still running with the ticker going (it appends to `~/u26/tick.log`). Always-available on, `needs_permission`. The v2.0.1 DMG is in `~/u26`. `~/Downloads` is empty.
