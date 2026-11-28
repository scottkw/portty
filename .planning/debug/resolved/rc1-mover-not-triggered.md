---
status: resolved
trigger: "rc.1 mover never ran on a real Mac: opening Portty from the mounted rc.1 DMG (v1.2.0 installed and running) showed no Replace dialog"
created: 2026-11-28
updated: 2026-11-28
resolution_kind: root cause only, no code fix (orchestrator decision: no change that would need an rc.3)
---

## Symptoms

- expected: Double-clicking Portty in the mounted rc.1 DMG window (portty-v2.0.0-rc.1-darwin-arm64.dmg, Developer ID, notarized, browser-downloaded so quarantined) on a Mac with v1.2.0 installed in /Applications and running shows "Replace Portty 1.2.0 in Applications?" (app_mover.go runMover), then installs, relaunches, ejects the DMG and moves it to the Trash.
- actual: User: "Opening the app inside the DMG just runs it from there." No Replace dialog. No update.log in the config dir. The /Applications v1.2.0 GUI and daemon kept their pids (both started before rc.1 existed); /Applications/Portty.app still 1.2.0 (Info.plist unchanged since Nov 23). Afterwards no Portty process from /Volumes was running; the DMG stayed mounted read-only at /Volumes/Portty (hdiutil info: writeable false).
- errors: none shown to the user.
- timeline: first real-Mac run of the mover (rc.1, 2026-11-28). VM rows R4-a..R4-g (18-VM-CHECKS.md) passed only with `open /Volumes/Portty/Portty.app` on unquarantined ad-hoc rig DMGs, Gatekeeper assessments disabled in the guest; P4 saw a second GUI start beside a running one.
- repro: real Mac, v1.2.0 running from /Applications; download the rc.1 arm64 DMG in a browser; open the DMG in Finder; double-click Portty in its window.

## Suspects (from the orchestrator, unverified)

1. LaunchServices activates the already-running same-bundle-id v1.2 GUI instead of launching the DMG copy for a Finder double-click (quarantined Developer ID app), unlike P4's `open` on an unquarantined ad-hoc bundle.
2. App Translocation: DetectDMGRun / statfsOrigin (internal/updater/mover.go, "shortcut: P5 saw no translocation") mis-resolve the translocated path, so detection returns not-a-DMG and the app starts normally.
3. detectMover errors are only log.Printf'd, which goes nowhere for a LaunchServices GUI (updateLogf would be visible in update.log).

Note: v1.2.0's daemon was not taken over, which argues against "rc.1 started normally" (normal start runs the daemon ensure/takeover) and toward suspect 1, or a GUI that exited early.

## Constraints

- Never run Portty, capture or input injection on the host; never contact host tailscaled or 100.x; never mount/copy/modify host ~/Downloads or /Applications (reading Info.plist is fine).
- Reproduce in Tart VM portty-test: `ssh -i ~/.ssh/transom_demo_ed25519 -o BatchMode=yes admin@$(tart ip portty-test)`. Never stop VMs. No strings/python3 in VMs (Xcode CLT dialog). VM password admin only.
- Real rc.1 DMG: `gh release download v2.0.0-rc.1 -p '*arm64.dmg'` into a fresh scratch dir under <session scratch>/, copy into the VM, set a browser-style com.apple.quarantine xattr there. Install v1.2.0 (published release) in the VM's /Applications and run it. Launch the DMG copy Finder-style (osascript `tell application "Finder" to open POSIX file "/Volumes/Portty/Portty.app"`), not plain `open`.
- A fix needs a test; mover detection failures must log via updateLogf. Stage by explicit path; never commit .gitignore, .planning/state.json, .ignore, agenthub, .gitkeep, .claude/. No tokens, links, real tailnet IPs, ts.net names or home paths in committed files (bash tests/check-brand.sh). Commit trailer: Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>. Do not tag or publish; an rc.3 tag will be the user's step.

## Current Focus

- bug_class: Bohrbug (deterministic, reproduced with the real rc.1 DMG in the VM)
- status: resolved (root cause recorded, no product code change). A fix for defect (b) was prepared and verified, then reverted, by orchestrator direction. The patch was saved to session scratch only (rc-prerelease-mover-fix.patch, applies cleanly to 0ab2f968).
- reasoning_checkpoint:
  hypothesis: "(a) The reported run: Gatekeeper's first-open prompt was answered with a non-Open button, so syspolicyd killed the DMG copy before main() (no Portty bug). (b) Any pre-release DMG's mover fails because the mover and installer require the bundle's numeric plist version and Compare/ParseVersion to equal/accept the binary's pre-release version string (2.0.0 vs 2.0.0-rc.1)."
  confirming_evidence:
    - "host syspolicyd: Prompt shown -> Code evaluation completed: 1 -> Blocking executable due to user not allowing -> Terminating process due to Gatekeeper rejection: 7577; VM Open gives code 2 / Allowing"
    - "VM, real rc.1, Open then Replace: update.log 'mover: install failed: safety check: app-version'; plist 2.0.0, --version v2.0.0-rc.1"
    - "installer.go checkMoveJob: Compare(j.NewVersion, j.OldVersion) and ParseVersion(j.NewVersion); versionRE refuses any '-suffix'"
  falsification_test: "with the fix, a pre-release build passes CheckStagedApp (plist core + exact --version) and checkMoveJob accepts NewVersion 2.0.0-rc.N over 1.2.0; if a test of either still fails or the installer refuses, (b) is incomplete"
  fix_rationale: "compare the plist and the never-downgrade rules on the version's MAJOR.MINOR.PATCH core (what release.yml stamps), keep the exact pre-release string for the --version smoke check and the post-install daemon health check, so identity stays exact while ordering uses what the plist can hold"
  blind_spots: "no signed rc rig to run the full Replace -> installer -> relaunch path in the VM; an installed rc and a final of the same core compare equal (mover opens the installed copy instead of upgrading rc -> final); result readers (consumeInstallResult/showEarlierResult) still treat a pre-release NewVersion as malformed and show no alert"
  candidate_causes:
    - "environment/user: Gatekeeper prompt answered Cancel/Show Disk Image (confirmed on host)"
    - "code: CheckStagedApp exact plist==version, checkMoveJob Compare on pre-release (confirmed in VM + source)"
    - "config: release.yml strips the suffix from the plist only (the reason the two strings differ)"
  and_gate: "yes for 'the rc session could never succeed': (a) stopped this run; (b) would have stopped it right after Replace. (a) needs no code change; (b) does."
- next_action: none. The session is closed. The follow-ups for after v2.0 are listed in Resolution.

## Evidence

- timestamp: 2026-11-28
  checked: main.go, app.go startup, app_mover.go
  found: no Wails SingleInstanceLock; startMover runs inside OnStartup (after wails.Run creates the window); detectMover errors go to log.Printf only
  implication: a second-instance refusal inside Portty is not the cause; if the rc.1 binary ran, either the mover or a normal start would follow

- timestamp: 2026-11-28 18:04 (VM clock)
  checked: VM portty-test (macOS 27.2, spctl assessments disabled), v1.2.0 installed from the published DMG and running (GUI 76888, daemon 76897); real rc.1 arm64 DMG (sha256 c7965bea...) with xattr 0083;...;Safari;...; mounted with `open` (DiskImageMounter, mount flags include quarantine); Finder open of /Volumes/Portty/Portty.app via osascript
  found: LaunchServices DID spawn the DMG copy (pid 77145, /Volumes/Portty/Portty.app/Contents/MacOS/Portty, launchd job application.app.portty.Portty.16.22) beside the running v1.2.0. `sample` shows it parked at _dyld_start (RSS 32 KB): Gatekeeper's first-open prompt "Portty is an app downloaded from the Internet... This item is on the disk image ..." with Open / Show Disk Image / Cancel was on screen (VM screen had been locked). Process path is /Volumes, not AppTranslocation.
  implication: suspect 1 (LS activates the running copy instead) is refuted for a Finder open, at least with assessments off. The binary is held until the user answers the prompt; Cancel kills it with no Portty code run (matches "no process from /Volumes afterwards, no update.log").

- timestamp: 2026-11-28 18:07 (VM clock)
  checked: VM, clicked Open on the Gatekeeper prompt (synthetic click in the guest)
  found: syspolicyd "Code evaluation completed: 2" / "Allowing code due to user approval" / "Marked application as user approved"; pid 77145 resumed (RSS 110 MB) and rc.1's mover showed "Replace Portty 1.2.0 in Applications?  This copy is version 2.0.0-rc.1." with Cancel / Replace
  implication: the real rc.1 DMG, launched Finder-style beside a running v1.2.0, reaches runMover's dialog once the user allows it. Detection (DetectDMGRun on /Volumes/Portty, no translocation) works.

- timestamp: 2026-11-28 (host unified log, read-only; host = the real Mac in the report: rc.1 DMG from Chrome in ~/Downloads, quarantine 0181;...;Chrome, mounted read-only at /Volumes/Portty, /Applications/Portty.app 1.2.0 running since 11:35:01 CST)
  checked: `log show` 11:30-12:10 CST for syspolicyd / AppleSystemPolicy / runningboardd / loginwindow lines about Portty
  found: exactly one launch of the DMG copy: 11:56:44.48 runningboardd exPath:/Volumes/Portty/Portty.app/Contents/MacOS/Portty (pid 7577, no AppTranslocation); 11:56:44.91 syspolicyd "GK evaluateScanResult: 0, PST: (path: d3b1530abb5e8325) ... 1, 0, 1, 0, 4, 4, 1" (identical to the VM line) and "Prompt shown (5, 0), waiting for response"; 11:56:57.616 CoreServicesUIAgent "trackMouse send action on mouseUp" (a mouse click on the prompt); 11:56:57.638 "Code evaluation completed: 1"; "Blocking executable due to user not allowing"; "Terminating process due to Gatekeeper rejection: 7577"; kernel ASP "Security policy would not allow process: 7577". RustDesk had started on the host at 11:56:53.
  implication: ROOT CAUSE for the report: the Gatekeeper first-open prompt was answered with a non-Open button (code 1; Open is code 2 per the VM), so syspolicyd killed the DMG copy before any Portty code ran. That is why there was no Replace dialog, no update.log, no /Volumes process, no daemon takeover, and v1.2.0 kept its pids. No Portty code path is involved. Suspect 2 (translocation) is refuted: the signed DMG is not translocated, the exec path is /Volumes/Portty. Suspect 3 (log.Printf) is real but did not matter here: detectMover never ran.

- timestamp: 2026-11-28 18:09-18:11 (VM clock)
  checked: VM, clicked Replace in rc.1's mover dialog
  found: update.log "mover: install failed: safety check: app-version"; alert "Portty couldn't move itself to the Applications folder. The new version didn't pass the safety check, so it wasn't installed. Drag Portty to the Applications folder to install it."; /Applications stayed 1.2.0, no installer started. rc.1's `--version` prints v2.0.0-rc.1 while its Info.plist CFBundleShortVersionString is 2.0.0 (release.yml "Stamp bundle version from tag" drops the pre-release suffix because plist versions must be numeric).
  implication: SECOND, LATENT DEFECT: even with Open clicked, every pre-release DMG's mover fails. runMover passes version = "2.0.0-rc.1" to StageFrom -> CheckStagedApp, which requires plist == version exactly. Past that, the installer's checkMoveJob runs Compare/ParseVersion on NewVersion "2.0.0-rc.1", which refuse any pre-release ("versions"). The VM mover rows (R4-a..g) used numeric rig versions (1.8.0/1.8.1), so this never ran before rc.1.

- timestamp: 2026-11-28 12:16-12:28 CST (host) / 18:26-18:28 (VM)
  checked: the defect-(b) fix (updater.Core: CheckStagedApp compares Info.plist with the numeric core and keeps the exact --version smoke check; checkMoveJob and runMover/takeStaleKeep rank a pre-release by its core; the installer's health check keeps the full version; detectMover's DetectDMGRun errors go to updateLogf), tests, then an end-to-end VM run
  found: RED before the fix and GREEN after it: TestCheckStagedApp pre-release cases, TestJob_MoveKinds pre-release cases, TestInstaller_MovePreRelease, TestRunMover_PreRelease (before the fix: the exact VM alert "safety check: app-version", and an rc offered to replace an installed 10.0.0), TestCore, TestDetectMover_FailureLogsToUpdateLog. Full suites `go test . ./internal/...` pass under GOTOOLCHAIN=go1.26.11; gofmt/vet clean; check-traceability-paths OK; check-brand OK. VM end-to-end: a vmpreview rig build, Version v2.0.0-rc.9 with plist 2.0.0 (the rc.1 bundle with its binary swapped, ad-hoc, verify-mode adhoc, file removed afterwards), Finder-opened from its DMG beside a running real v1.2.0. It showed "Replace Portty 1.2.0 in Applications? This copy is version 2.0.0-rc.9." After Replace: installer started, v1.2.0 GUI stopped, /Applications now 2.0.0, new GUI and daemon from /Applications, "installer: updated", result {"outcome":"updated","oldVersion":"1.2.0","newVersion":"2.0.0-rc.9"}, /health {"version":"v2.0.0-rc.9","launchd":true,"handoff":1}, volume ejected, old 1.2.0 bundle in the Trash. The one-time Downloads prompt then appeared. It was answered after the 60 s cap, so the DMG was kept ("dmg kept: no answer to the Trash within 1m0s", as designed).
  implication: the fix makes a pre-release DMG's mover work end to end. Not committed (STOP directive). The working tree was restored and the patch saved in scratch.

## Eliminated

- hypothesis: suspect 1, LaunchServices activates the running v1.2.0 instead of launching the DMG copy
  evidence: VM and host logs both show the DMG copy spawned (VM pid 77145, host pid 7577) from /Volumes/Portty/Portty.app beside the running v1.2.0
  timestamp: 2026-11-28

- hypothesis: suspect 2, App Translocation makes DetectDMGRun miss the volume
  evidence: host runningboardd exPath and VM ps both show /Volumes/Portty/Portty.app/Contents/MacOS/Portty (signed DMG, no translocation); in the VM detection succeeded and the Replace dialog appeared
  timestamp: 2026-11-28

- hypothesis: suspect 3, a detection error was swallowed by log.Printf
  evidence: on the host no Portty code ran at all (syspolicyd terminated pid 7577 at the Gatekeeper prompt), so detectMover never executed. The log.Printf gap is real but not the cause.
  timestamp: 2026-11-28

## Resolution

root_cause: "The reported run on the real Mac: Gatekeeper's first-open prompt for the quarantined, notarized DMG copy was answered with a button other than Open. syspolicyd logged 'Code evaluation completed: 1', 'Blocking executable due to user not allowing', then 'Terminating process due to Gatekeeper rejection: 7577'. The DMG copy was killed at _dyld_start, before main(), so no Portty code ran. That explains every symptom: no Replace dialog, no update.log, no process left in /Volumes, no daemon takeover, and v1.2.0 keeping its pids. Not a Portty defect. In the VM, with the real rc.1 DMG opened Finder-style beside a running v1.2.0, clicking Open gives 'completed: 2' / 'Allowing code due to user approval', and rc.1's mover shows 'Replace Portty 1.2.0 in Applications?'. Detection works and there is no translocation. Which non-Open button gives code 1 (Cancel or Show Disk Image) was not tested."
fix: "None. No product code changed, by orchestrator decision: nothing that would need an rc.3. Operator action for the real-Mac session: click Open on the Gatekeeper first-open prompt, then answer the one-time Downloads-folder prompt within 60 s, or the DMG is kept instead of going to the Trash."
known_issue_open: "Defect (b) is NOT fixed. Every pre-release DMG's mover passes the Replace dialog and then fails with 'mover: install failed: safety check: app-version'. The user sees: 'Portty couldn't move itself to the Applications folder. The new version didn't pass the safety check, so it wasn't installed. Drag Portty to the Applications folder to install it.' This was reproduced in the VM with the real rc.1 DMG. Cause: release.yml stamps Info.plist with the numeric core (2.0.0), while main.Version keeps the suffix (v2.0.0-rc.N). CheckStagedApp (internal/updater/appinstall.go) requires plist == version exactly. Past that, checkMoveJob (internal/updater/installer.go) runs Compare/ParseVersion, which refuse any pre-release. Impact: an rc.2 DMG's mover will fail the same way in the real-Mac session, so the workaround is a manual drag to /Applications. Inferred, not run: a final v2.0.0 is unaffected, because its plist and version are both 2.0.0, which is the same numeric shape as the passing VM rows R4-a..g at 1.8.0/1.8.1. A verified patch exists only in session scratch (rc-prerelease-mover-fix.patch, applies cleanly to 0ab2f968). It adds updater.Core, compares the plist with Core(version) while keeping the exact --version smoke check, ranks by Core in checkMoveJob, runMover and takeStaleKeep, and routes DetectDMGRun failures to updateLogf. It carries tests: RED before, GREEN after, go test . ./internal/... green under go1.26.11. A VM end-to-end rig install of a v2.0.0-rc.9 build with plist 2.0.0 replaced v1.2.0, with /health v2.0.0-rc.9 and launchd true. The patch's known limits: an installed rc and its final share a plist version, so the final's DMG would open the installed rc instead of replacing it; and the result readers still treat a pre-release newVersion as malformed and show no alert."
follow_ups_after_v2_0:
  - "Suspect 3 (real gap, not the cause here): detectMover's detection errors only go to log.Printf, which a LaunchServices-launched GUI sends nowhere. Route them through updateLogf so they land in update.log, and add a test (the scratch patch has TestDetectMover_FailureLogsToUpdateLog)."
  - "Defect (b): apply the pre-release mover fix before any future pre-release DMG is expected to self-install, and add a VM mover row with a pre-release version string, since rows R4-a..g used only numeric versions."
  - "Mover VM rows should include a Finder-style open of a quarantined DMG with the Gatekeeper prompt answered both ways. R4-a..g used plain open on unquarantined ad-hoc DMGs."
verification: "Root cause: host unified log, read only (one DMG-copy launch, pid 7577, Gatekeeper prompt, non-Open click, Gatekeeper termination). VM reproduction with the real rc.1 DMG plus Safari-style quarantine and a Finder open: the process is held at the prompt; Open -> Replace dialog; Replace -> app-version failure (defect b). No code change, so no regression test was added."
vm_end_state: "portty-test is back on its earlier test build AG 23.12.0 (Developer ID, built from 472268ef, the same bundle deployed for 23-VM-CHECKS rows RL-02c/RL-02). It was redeployed with the p23 rig and is running with /health v23.12.0, launchd true. No /Volumes/Portty, no Replace dialog. The debugger's DMG copies, rig files and the trashed v1.2.0 bundle were removed, along with the rc.9 update-result.json. Left as found or not restored: update.log keeps its appended lines; the Gatekeeper user-approval for the rc.1 bundle and the Downloads-folder TCC answer given to the rc.9 build are still in the guest; ~/p18 is absent; the screen is unlocked (it was locked at the end of RL-02)."
files_changed: []
