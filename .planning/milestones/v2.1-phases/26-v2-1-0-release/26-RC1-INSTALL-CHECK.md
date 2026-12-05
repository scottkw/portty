# Phase 26: v2.1.0-rc.1 install check, as the owner will do it on the office Mac

Date: 2026-12-05 (UTC). VM: `portty-test-2`, macOS 27.2. Release: the draft prerelease `v2.1.0-rc.1` (assets `portty-v2.1.0-rc.1-darwin-arm64.dmg`, `portty-v2.1.0-rc.1-darwin-universal.dmg`, `checksums.txt`). No tag was pushed and no code changed.

**RESULT: PASS for the install path.** The DMG installs over a running v2.0.1, replaces it in /Applications, relaunches, and keeps the terminal session with its full history. The always-available desktop setting stays on. One open point is about the desktop's permissions, not the install. See "Desktop permissions" below.

## How it was run

- Host: `gh release download v2.1.0-rc.1 -p '*arm64.dmg' -p checksums.txt` into the session scratchpad. sha256 `e8d684410e2e114e602fa2795909f6b0e37793a82bd256bf4fd42577e70b04c7` matches `checksums.txt`. The v2.0.1 arm64 DMG was downloaded the same way. Its sha256 `5b6e501a...` matches v2.0.1's `checksums.txt`.
- Starting point matched to the owner: the VM's scratch v2.1.0 was stopped (`launchctl bootout` of `app.portty.Portty.daemon`, GUI killed) and removed. v2.0.1 went into /Applications with `ditto` from its DMG (mounted read-only in the guest), then `open /Applications/Portty.app`. Result: GUI 10030, daemon 10051 under launchd, `/health` `v2.0.1`.
- Always-available desktop turned on through the daemon socket (`PUT /desktop {"alwaysAvailable":true}`). `GET /desktop` reported `alwaysAvailable:true`, state `idle`, `launchd:true`, and `desktop.json` was written.
- A terminal session (`Portty new`, id `299b54ef`, shell 10159, child of daemon 10051) was given 300 marked lines (`RC1HIST 1..300`), then a ticker that appends the epoch to a file and prints `TICK n` every second. A pre-upgrade attach replay showed `RC1HIST 1..300`.
- The rc DMG was copied into the guest's `~/Downloads` (the VM's) and given a browser-style `com.apple.quarantine` (`0083;<hex time>;Safari;<uuid>`), as in the Phase 23 rehearsals. It was opened with `open` (DiskImageMounter: `/Volumes/Portty`, read-only, quarantine, mounted about 10 to 15 s after `open`). Portty was then opened the way a Finder double-click does: `osascript -e 'tell application "Finder" to open POSIX file "/Volumes/Portty/Portty.app"'`. Dialogs were read with `~/ptest/axpid <pid>` and pressed with `~/ptest/axpid <pid> press <Title>`.
- The DMG window holds only `Portty.app`. There is no Applications shortcut to drag to.

## Dialogs, in order (as seen)

1. **Gatekeeper** (CoreServicesUIAgent, 02:43:15, right after the double-click). The DMG's Portty (pid 10650) waited behind it.
   - "“Portty” is an app downloaded from the Internet. Are you sure you want to open it?"
   - "This item is on the disk image “portty-v2.1.0-rc.1-darwin-arm64.dmg”. Safari downloaded this disk image today at 2:42 AM. Apple checked it for malicious software and none was detected." (On the office Mac this names the browser actually used.)
   - Checkbox "Don’t warn me when opening applications on this disk image" (left unticked).
   - Buttons: **Open**, **Show Disk Image**, **Cancel**. Pressed **Open** at 02:43:47.
2. **Portty's mover** (about 20 s later, 02:44:12).
   - "Replace Portty 2.0.1 in Applications?"
   - "This copy is version 2.1.0-rc.1."
   - Buttons: **Cancel**, **Replace** (Replace is the default). Pressed **Replace** at 02:44:23.
   - Then, with no further clicks, the app copied itself out of the DMG and started the installer. The DMG volume was ejected, the old GUI quit, the new GUI opened at 02:44:55, the new daemon took the session over, and update.log logged `installer: updated` at 02:45:10.
3. **Downloads folder access** (UserNotificationCenter, 02:45:16, about 53 s after Replace, with the new Portty already running).
   - "“Portty” would like to access files in your Downloads folder."
   - Buttons: **Don’t Allow**, **Allow**. Pressed **Allow** at 02:46:03. This lets the installer move the DMG to the Trash. Once that was done, ~/Downloads was empty, the DMG was in `~/.Trash`, and no Portty volume was mounted.

No other dialog appeared: no error alert, no Screen Recording or Accessibility prompt, no keychain prompt.

## Checks after the install (02:46 to 02:53 UTC)

- `/Applications/Portty.app/Contents/MacOS/Portty --version`: `v2.1.0-rc.1`. Plist `CFBundleShortVersionString` `2.1.0`. `codesign`: `app.portty.Portty`, team `S2K7P43927`. `spctl -a -vv`: accepted, `Notarized Developer ID`. PASS.
- `/health`: `{"status":"ok","version":"v2.1.0-rc.1","api":5,"handoff":1,"launchd":true,"pid":10989}`. Exactly one GUI (10954) and one daemon (10989), both from /Applications. Nothing ran from /Volumes. PASS.
- Old daemon's log: `handoff: takeover pid 10989 (build "v2.1.0-rc.1") accepted` then `handoff: committed: 1 sessions moved to pid 10989 in 357ms; exiting`.
- Session kept: `Portty list --local` shows `299b54ef shell running`. The shell is still pid 10159 (now a child of launchd). The ticker kept counting. A post-upgrade attach replay showed all 300 `RC1HIST` lines (1 to 300) and `TICK 1..168`. PASS.
- `update-result.json`: `outcome updated`, `2.0.1` to `2.1.0-rc.1`, `keepDaemon false`. update.log: `update: installer started (copy 1946ms, start 2648ms)`, `installer: updated`. No failure line. PASS.
- Always-available desktop: `GET /desktop` reports `alwaysAvailable:true`, `launchd:true`, `tailscale:"ok"`, and `desktop.json` is unchanged (02:40). The setting survived. PASS for the setting. The state is not `idle`, though; see the next section.

## Desktop permissions (open point, environment-specific as far as can be told)

- Right after the takeover, the new daemon logged `WARN desktop: probe failed err="perm-probe: signal: killed"`. `GET /desktop` then carried `reason: "probe: perm-probe: signal: killed"`. The permission probe child has a 3 s limit (`internal/desktop/permissions.go`). During the run the guest was at load average about 105 with 0% idle, and the host was at about 420. Run by hand over ssh, the rc.1 probe took 0.6 to 1.7 s, and v2.0.1's cold first run took 2.6 s. So the timeout is a load artifact.
- Once load fell (around 02:49:39), the daemon's probe answered `{"sr":false,"ax":false}`, and the state became `needs_permission`.
- System TCC.db in the guest has no Screen Recording row for `app.portty.Portty` at all. Its Accessibility row is `auth_value 0`, `auth_reason 4`, last modified 02:45:34, with the release requirement (`identifier "app.portty.Portty" and anchor apple generic ... leaf[subject.OU] = S2K7P43927`). This VM's earlier Portty grants were for ad-hoc or scratch builds, so it never held a Screen Recording grant for the release-signed app. v2.0.1 and rc.1 share the same designated requirement, so a grant on the office Mac should carry over. Portty's only TCC code is the non-prompting preflight (`internal/screencap/preflight_darwin.m`), and nothing in the repo resets TCC.
- Not proven: what wrote the Accessibility row at 02:45:34 (tccd's log for that window is empty), and whether v2.0.1 would also have reported `needs_permission` here. Its `idle` at 02:40 was read before its first permission probe ran. A second downgrade to prove this was not done.
- For the owner: after the install, open Settings, Sharing and check that Always-available desktop is on and does not say Needs permission. If it does, use **Set Up Permissions…** there.

## Other observations

- Under the overload, the ticker had gaps of 3 to 12 s throughout: 4 s and 7 s before the DMG was opened (02:41:54, 02:42:47), 12 s across the takeover (02:44:55 to 02:45:07), and 10 s after it (02:45:40). Tart guest clock steps can also fake gaps. The shell process never changed and no history was lost, but the Phase 23 "no gap over 2 s" criterion could not be judged on this run.
- Tester slip, recorded: at 02:50:45, `~/ptest/Portty.app/Contents/MacOS/Portty --version` was run to read an old scratch bundle's version. That bundle is a pre-v2.0 VM build that does not know `--version`, so it started and asked the rc.1 daemon for a handoff. The rc.1 daemon refused (`handoff: the running daemon refused: an older release cannot take the sessions`), the old build said it was keeping the daemon, and it was killed (pid 12150) at about 02:53. Afterwards the daemon (10989), the session, shell 10159 and the ticker were unchanged. This was an unplanned, real check of the never-downgrade handoff rule.
- `axpid` was copied from `portty-test` (read-only) into `portty-test-2:~/ptest`.

## Owner steps (quote these)

On the office Mac, with Portty v2.0.x running (sessions and the always-available desktop can stay on):

1. On the GitHub release page for v2.1.0-rc.1, download `portty-v2.1.0-rc.1-darwin-arm64.dmg`.
2. Open the downloaded DMG. A window opens with Portty in it.
3. Double-click **Portty** in that window.
4. macOS asks: “Portty” is an app downloaded from the Internet. Are you sure you want to open it? Click **Open**.
5. Portty asks: Replace Portty 2.0.x in Applications? This copy is version 2.1.0-rc.1. Click **Replace**. Don't click anything else. The DMG ejects and Portty quits and reopens by itself within about 30 to 45 s.
6. If macOS asks: “Portty” would like to access files in your Downloads folder, click **Allow**. This lets Portty move the DMG to the Trash. It can take up to about a minute to appear.
7. Check: Portty ▸ About Portty (or `portty version` in a Portty tab) shows v2.1.0-rc.1; your sessions are still in the sidebar with their history; Settings, Sharing still shows Always-available desktop on and not Needs permission.

Don't drag Portty to Applications yourself while it is running. On the VM, step 4 came about immediately, step 5 about 20 s after Open, and step 6 about 50 s after Replace.

## VM state left

`portty-test-2`: v2.1.0-rc.1 in /Applications (GUI 10954, daemon 10989 under launchd), session `299b54ef` (shell 10159) still running its ticker, always-available desktop on (`needs_permission` in this VM), ~/Downloads empty, rc DMG in the guest's Trash. Scratch files are in the guest's `~/rc1check`. The VM was not stopped.
