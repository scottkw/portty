---
phase: 23-audio-adaptive-quality-unlock-and-release
reviewed: 2026-11-29T02:53:56Z
depth: standard
diff: origin/main...HEAD (excluding .planning), as published in v2.0.0
files_reviewed: 81
files_reviewed_list:
  - README.md
  - TESTING.md
  - app_mover.go
  - app_mover_test.go
  - frontend/src/components/DesktopControlBar.tsx
  - frontend/src/components/DesktopPhoneBars.tsx
  - frontend/src/components/DesktopPhoneLayer.tsx
  - frontend/src/components/DesktopSendKeysMenu.tsx
  - frontend/src/components/DesktopUnlockPanel.tsx
  - frontend/src/components/DesktopView.tsx
  - frontend/src/components/__tests__/DesktopControlBar.guest.test.tsx
  - frontend/src/components/__tests__/DesktopControlBar.test.tsx
  - frontend/src/components/__tests__/DesktopPhoneBars.sound.test.tsx
  - frontend/src/components/__tests__/DesktopPhoneBars.test.tsx
  - frontend/src/components/__tests__/DesktopPhoneLayer.test.tsx
  - frontend/src/components/__tests__/DesktopSendKeysMenu.test.tsx
  - frontend/src/components/__tests__/DesktopUnlockPanel.test.tsx
  - frontend/src/components/__tests__/DesktopView.guest.test.tsx
  - frontend/src/components/__tests__/DesktopView.sound.test.tsx
  - frontend/src/components/__tests__/DesktopView.test.tsx
  - frontend/src/components/__tests__/DesktopView.zoom.test.tsx
  - frontend/src/lib/__tests__/desktopClient.test.ts
  - frontend/src/lib/__tests__/desktopCoords.test.ts
  - frontend/src/lib/__tests__/hostVersion.test.ts
  - frontend/src/lib/desktopClient.ts
  - frontend/src/lib/desktopCoords.ts
  - frontend/src/lib/hostVersion.ts
  - frontend/src/style.css
  - internal/daemon/desktop_api.go
  - internal/daemon/desktop_stats_test.go
  - internal/daemon/share.go
  - internal/desktop/audio.go
  - internal/desktop/audio_stall_test.go
  - internal/desktop/audit.go
  - internal/desktop/audit_test.go
  - internal/desktop/encoder_recovery.go
  - internal/desktop/encoder_recovery_test.go
  - internal/desktop/encoder_wedge_test.go
  - internal/desktop/export_unlock_test.go
  - internal/desktop/fanout_test.go
  - internal/desktop/goroutine_leak_test.go
  - internal/desktop/lease.go
  - internal/desktop/loopback_test.go
  - internal/desktop/manager.go
  - internal/desktop/media_binding.go
  - internal/desktop/media_binding_test.go
  - internal/desktop/probe_vmdesktop.go
  - internal/desktop/quality.go
  - internal/desktop/quality_policy_test.go
  - internal/desktop/relock.go
  - internal/desktop/relock_test.go
  - internal/desktop/revoke.go
  - internal/desktop/revoke_test.go
  - internal/desktop/state.go
  - internal/desktop/stats.go
  - internal/desktop/still.go
  - internal/desktop/still_test.go
  - internal/desktop/unlock.go
  - internal/desktop/unlock_test.go
  - internal/relay/pathclick_test.go
  - internal/screencap/audio.go
  - internal/screencap/encoder_quality_darwin_test.go
  - internal/screencap/encoder_service_darwin_test.go
  - internal/screencap/frames_test.go
  - internal/screencap/input_darwin.go
  - internal/screencap/keytable.go
  - internal/screencap/keytable_test.go
  - internal/screencap/media_darwin.go
  - internal/screencap/media_darwin.m
  - internal/screencap/screencap.go
  - internal/tailnet/localapi_test.go
  - internal/tailnet/tailnet.go
  - internal/updater/appinstall.go
  - internal/updater/appinstall_test.go
  - internal/updater/installer.go
  - internal/updater/installer_test.go
  - internal/updater/mover.go
  - internal/updater/update.go
  - internal/updater/update_test.go
  - internal/webserver/tailscale.go
  - scripts/desktop-soak.sh
findings:
  critical: 0
  high: 0
  medium: 1
  low: 10
  total: 11
  # gsd tier mapping: critical = critical+high, warning = medium, info = low
  warning: 1
  info: 10
status: issues_found
---

# Phase 23: Code Review Report

**Reviewed:** 2026-11-29T02:53:56Z
**Depth:** standard (unlock, re-lock and updater call chains traced across files)
**Files Reviewed:** 81
**Status:** issues_found

## Summary

Scope: `git diff origin/main...HEAD -- . ':!.planning'`. This is the code published as v2.0.0. The merge base already holds the early Phase 23 unlock work (23-04), so for unlock and re-lock the whole flow was read, not only the diff lines:
- `internal/desktop/unlock.go`, `relock.go` and `input.go` (the binary data-channel hand-off)
- `internal/screencap/unlock_darwin.go`
- `frontend/src/lib/unlockSecret.ts`, `DesktopUnlockPanel.tsx` and `desktopClient.sendUnlock`

Test files were read only to judge coverage. Nothing was run. Portty was not started, and no VM was touched.

Priority-order verdicts:

1. **Remote unlock, security.** No critical or high defect found. Each check from the request:
   - **Who may unlock.** `unlockCap` is set only on the own-account hello path (`manager.go:744`). `handleUnlockBytes` refuses any viewer without it before it reads a byte (`unlock.go:223`). A guest's binary message is counted and dropped.
   - **Logs, audit, stats, crash output.** The password is never a Go string. `secretBytes` redacts every fmt, JSON and slog path (`unlock.go:69-77`). Audit lines carry only fixed reasons (`audit.go`). `/desktop/stats` carries counts and states only, is on the daemon socket only, and no share-server route proxies it.
   - **Zeroing.** The daemon buffer and the strokes are zeroed in defers that also run on a panic (`unlock.go:237-245`). Copies outside Portty's control remain (LO-01).
   - **Rate limit and pause.** 5 s spacing, 3 failed submits, then a 15 min pause. The pause is cleared early only by an actual unlock read (`unlockLatePoll`).
   - **Re-lock.** No skip path was found. The rule ends only on a locked read, or on untagged physical input from a healthy tap. An unconfirmed chord is re-posted (5 s, then every 30 s) and is audited `relock_failed`. A late success arms the rule like any other success.
   - **Transport.** The password goes only over the input SCTP channel inside the WebRTC DTLS session. That channel is accepted only for a registered viewer with `inputCap` (`input.go`). The signalling socket is the existing token-gated one.
   - **CSP.** Untouched: no change under `internal/webserver/csp_mw.go`. The zoom transform is set through React's style property (CSSOM), which `style-src` does not block.
   - **Input validation.** Length is 2 to 1025 bytes, the type byte must be 0x01, and the unlock capability is required. Characters with no key on the layout are refused before any key is posted.

   The one real weakness is timing. The per-key lock gate reads a flag that, by the code's own comment, clears about 2 s after macOS accepts a password. The retype can therefore type into a desktop that has just unlocked (ME-01).
2. **Updater and mover.** `ComparePre` follows SemVer for well-formed suffixes, and the never-downgrade rule holds on every mover path:
   - An unreadable `--version` opens the installed copy rather than replacing it.
   - The staged copy is still checked in this order: `VerifyApp`, then `spctl` "Notarized Developer ID", then the plist core, then `--version` == `v`+full version. Only after that does the installer swap.

   Three low gaps: malformed suffixes are accepted (LO-05); the installed bundle is run unverified, though the risk is small (LO-06); and results of pre-release moves are silently dropped (LO-07).
3. **Viewer.**
   - Zoom, pan and edge-pan maths is consistent: `getRect` uses `zoomedRect`, so clicks land where the user sees them.
   - Auto-reload cannot loop. It reloads at most once per version via `sessionStorage`, the pages are `no-store`, and it does nothing when storage is unavailable.
   - `hostVersion` does not reach guests: the guest hello at `guest_viewer.go:124` has no `Version`, and the app's embedded tab skips the reload.
   - The 3840 cap with `ceilingFor` (8 to 16 Mbps, proportional above 2560x1600) is applied through `trackBase` before the per-viewer loop, so the new ceiling governs that same tick.
   - One low: a window-level shortcut handler reaches hidden Desktop tabs (LO-08).
4. **General.**
   - `closeSocket`'s `drop` is always set before any `cutViewer` can reach the viewer.
   - The shared `tailnet.LocalAPI` client is safe for concurrent use.
   - The encoder-service reset is guarded twice: `gEnc != nil` refuses, and only instances whose responsible pid is this process are selected.
   - The audio stall restart can hold the media lock for up to 10 s (LO-09).

## Medium

### ME-01: The per-key lock gate cannot see the lock flag's own ~2 s lag, so the retype can type the password, and Return, into a Mac that has just unlocked

**File:** `internal/desktop/unlock.go:44-47, 320-328, 343-354, 372-396, 400-411`
**Issue:**
- **The lag.** The constant's comment states the measured behaviour: "The flag clears about 2 s after macOS accepts the password, and a loaded Mac took 2.3 s to accept it." `lockedForKey` is the only guard against typing into an unlocked desktop, and it reads that same flag (`SessionLocked`). For about 2 s after acceptance it still reads "locked".
- **What happens next.** `lockedAfterReturn` gives up at exactly `unlockCheck` (10 s) and returns "still locked". `attemptUnlock` then starts the retype at once, with no settle and no second read spaced past the lag.

**Failure scenario:**
1. A heavily loaded office Mac accepts the first typing about 9 s after Return. This is the 23-10 F-late-success case, roughly 4x slower than the worst measured.
2. At 10 s the flag still reads locked, so the retype begins.
3. `lockedForKey` passes for each key until about 11 s.
4. At 60 ms gaps plus a 60 ms press, a password of 8 to 10 characters is posted in about 1.2 s, and Return goes out if the flag has not cleared by then.

Keys posted after acceptance go to the session that is coming up. Its frontmost app is often the terminal running Claude Code, so the password lands in a shell prompt or an AI prompt, with Return. A shorter window applies to the first typing when someone at the Mac unlocks with Touch ID within about 2 s of the wake key. The re-lock and the audit line both still happen, but the secret has already left the lock screen.
**Fix:** Do not start the retype on the same read that ended the poll. Require the Mac to stay locked across a gap longer than the measured lag before the first retype key:
```go
// after lockedAfterReturn() == true
m.unlockSleep(3 * time.Second) // > the ~2 s flag lag after acceptance
if res, ok := m.lockedForKey(r); !ok {
	return res // typed: a late success is ulUnlocked, never retyped over
}
```
Better still, gate each key on a signal that changes at acceptance rather than about 2 s later (for example, loginwindow being frontmost or the shield window being present). Alternatively, drop the automatic retype and leave the second attempt to the user. Add a test with a fake bridge whose `SessionLocked` keeps returning true for 2 s after the "accept" instant.

## Low

### LO-01: The "one daemon-owned buffer" promise is not true of the receive path: pion keeps the password in its read buffer and in SCTP chunks

**File:** `internal/desktop/unlock.go:9-12, 215-233`; `internal/desktop/input.go:310-318`; pion `webrtc/v4@v4.2.29/datachannel.go:418-423`
**Issue:**
- **pion's read buffer.** pion's `readLoop` reads each message into a long-lived `buffer` and hands `OnMessage` a copy: `append([]byte{}, buffer[:n]...)`. `handleUnlockBytes` zeroes the copy (`defer clear(data)`) and its own clone, but cannot reach `buffer`. That buffer keeps the password bytes until a later message of at least that length overwrites them.
- **SCTP and DTLS.** The SCTP chunk payloads and DTLS record buffers that carried the message are freed without zeroing.
- **Browser.** In the viewer, the JS string from `el.value` cannot be erased. That is acknowledged in `unlockSecret.ts:2-3`.

**Failure scenario:** After the unlock the viewer watches without moving the pointer, so no input message reaches the data channel. The password stays in plain text in the daemon heap for the life of that PeerConnection. A same-user debugger or memory dump can read it. Crash output does not expose it: Go panics print no heap, and core dumps are off by default.
**Fix:** Correct the package comment so it does not over-promise. Optionally, after an unlock message, send a fixed-length zero "scrub" message of `maxUnlockBytes+1` bytes from the viewer. It is dropped as malformed, and it overwrites pion's buffer prefix.

### LO-02: An in-flight unlock is neither refused nor stopped when the host disconnects the submitting viewer

**File:** `internal/desktop/unlock.go:220-245`; `internal/desktop/revoke.go:126-139`
**Issue:**
- **Not refused.** `handleUnlockBytes` checks only `v.unlockCap`, which never changes. `cutViewer` drops rights to view-only first so that "nothing the viewer sends is honoured", but unlock does not read rights or `v.cut`.
- **Not stopped.** `runUnlock` keeps typing after the viewer is gone.

**Failure scenario:** The host sees an unexpected own-account viewer (for example, a lost laptop that is still signed in to the tailnet) and clicks Disconnect. A submit already queued on the SCTP loop, or one arriving in the same instant, still starts. A running attempt then goes on to type and retype for up to about 25 s. A wrong guess costs the attacker nothing extra, because the failure is still counted. A right guess unlocks the Mac with no viewer left to watch it. The re-lock is armed in that case, so this is low.
**Fix:** In `handleUnlockBytes`, refuse when `v.cut.Load()`. In `typeStrokes`, stop (return `ulError`) when `v.cut.Load()`, alongside the existing `m.closed` check.

### LO-03: The late-success watch credits any unlock within 30 s to the remote viewer and clears the pause

**File:** `internal/desktop/unlock.go:449-451, 494-519`
**Issue:** For 30 s after a typed submit that failed, `unlockLatePoll` takes any unlocked read as that submit's success. It then does three things:
- audits `unlocked` for the remote identity
- resets `failures` to 0
- clears `pauseUntil`

The comment accepts this ("a hand at the Mac cannot be told apart"). The side effects go beyond arming the re-lock.

**Failure scenario:** A stolen but still signed-in device makes 3 wrong guesses, and unlock pauses for 15 min. The owner, at the office, unlocks the Mac at the keyboard 20 s later. The audit log now says the remote device unlocked the Mac, the pause is gone and the count is 0, so the attacker has 3 fresh guesses immediately. The attacker would have them anyway once the owner leaves, but the audit trail is wrong.
**Fix:** Arm the re-lock (the safety goal) but keep the attribution honest: audit with a distinct reason (for example `late` or `unlocked_unattributed`). Clear the pause only when the late success follows a submit that was not the one that started the pause.

### LO-04: Each unlock message starts a goroutine and a native lock read before the throttle

**File:** `internal/desktop/unlock.go:231-232, 252-284`
**Issue:** `handleUnlockBytes` runs `go m.runUnlock` for every well-formed message. `attemptUnlock` calls `SessionLocked()` before it reaches the spacing and running checks. Each refused message then also sends a `rate_limited` message over the socket.
**Failure scenario:** A buggy or hostile own-account page sends unlock messages in a tight loop. The SCTP loop returns at once, so goroutines and `CGSessionCopyCurrentDictionary` calls pile up without bound, along with socket writes to that viewer. Spacing stops typing, but not the work.
**Fix:** Take the running and spacing check, a cheap mutex read, in `handleUnlockBytes` before spawning. Alternatively, keep a per-viewer `atomic.Bool` "submit in flight" and drop extras.

### LO-05: `ComparePre` accepts non-SemVer suffixes and misorders them

**File:** `internal/updater/update.go:41, 47-52, 91-124`
**Issue:**
- **Too permissive.** `preRE` (`^[0-9A-Za-z.-]{1,32}$`) accepts empty identifiers (`rc..1`, `.`) and numeric identifiers with leading zeros (`rc.01`).
- **Wrong order.** Numeric identifiers are compared by length first, so `rc.01` ranks above `rc.2`. SemVer forbids both forms. `ParseVersion` is strict about the core, so the suffix is the only loose part.

**Failure scenario:** A mistyped tag `v2.0.1-rc.01` gets built. An installed `2.0.1-rc.01` then reads as newer than a later `2.0.1-rc.2` DMG, and the mover opens the old rc instead of replacing it.
**Fix:** Validate each dot-separated identifier: non-empty, and no leading zero on a numeric one (`^(0|[1-9][0-9]*|[0-9]*[A-Za-z-][0-9A-Za-z-]*)$`). Return an error otherwise, as `Compare` does for a bad core.

### LO-06: The mover runs the installed bundle's binary without a signature check and trusts its self-reported version

**File:** `app_mover.go:176-185`; `internal/updater/mover.go:126-142`
**Issue:**
- **No check before running.** When the plist cores match, `InstalledBuildVersion` executes `<target>/Contents/MacOS/Portty --version`. It does not run `VerifyApp` or `spctl` first. The staged copy gets both.
- **Trusted output.** The output decides between opening the installed copy and replacing it.

**Failure scenario and risk:** Planting `/Applications/Portty.app` takes admin rights. `~/Applications/Portty.app` is writable by the user, but it is checked only when the system copy is absent (`ExistingCopy`). Code that can write either place can already replace the app the user launches, so this adds no new privilege. It does add one effect: a planted bundle that answers `2.0.0` keeps a genuine DMG from replacing it. The installed copy is then opened, and the planted app runs on the user's own "install" click.
**Fix (optional, cheap):** Run `VerifyApp(ctx, run, target)` (team ID and signature) before `InstalledBuildVersion`. On failure, treat the version as unreadable and fall through to the Replace dialog rather than the open path.

### LO-07: Results of pre-release mover installs are silently dropped

**File:** `internal/updater/installer.go:237-253` (now admits pre-release move jobs); `app_mover.go:110`; `app_install.go:377-382`
**Issue:**
- **Writer.** This phase lets move and open-installed jobs carry versions like `2.0.0-rc.5`. The installer writes its `Result` with those strings (`installer.go:409`), and its health check compares `"v"+NewVersion` exactly, so the install itself works.
- **Readers.** Both readers of a failed or rolled-back result gate the alert on `ParseVersion(res.NewVersion)`, which refuses any suffix. `showEarlierResult` returns quietly, and `consumeInstallResult` logs "result versions malformed".

**Failure scenario:** The user opens a `v2.0.1-rc.1` DMG and agrees to Replace. The new copy fails its health check and rolls back. On the next start nobody is told: the user believes they are testing rc.1 and is running the old build.
**Fix:** Validate with `ComparePre(v, v)` (or `ParseVersion(Core(v))` plus the suffix check) in both readers.

### LO-08: The Cmd+= / Cmd+- / Cmd+0 handler on `window` reaches hidden Desktop tabs and swallows the keys

**File:** `frontend/src/components/DesktopView.tsx:1363-1380`; `frontend/src/App.tsx:1535-1556`
**Issue:**
- **Hidden tabs stay live.** Desktop tabs stay mounted when hidden: they are `inert` and `aria-hidden`, not unmounted. Each mounted, View Only DesktopView with a picture adds a `window` keydown listener.
- **Focus test.** The guard lets the key through to the hidden view when `document.activeElement` is `document.body`. That is the case after clicking an empty area or closing a menu.

**Failure scenario:** The user is on a terminal tab, focus is on body, and they press Cmd+=. Every hidden Desktop tab in View Only zooms, and `preventDefault()` swallows the shortcut. Switching back shows an unexpectedly zoomed picture.
**Fix:** Pass the tab's `active` into DesktopView (DesktopTab already has it) and register the listener only while the tab is visible. Or require `rootRef.current?.contains(document.activeElement)` in embedded mode.

### LO-09: The audio stall restart holds `nativeMu` and the source mutex for up to 10 s, from inside the state loop

**File:** `internal/desktop/audio.go:218-243`; `internal/screencap/media_darwin.go:500-512`; `internal/screencap/media_darwin.m:999-1026`
**Issue:** `audioWatchStep` runs under `tickMu` and calls `RestartAudio`. That holds `d.mu` and the process-wide `nativeMu` across two `updateConfiguration` waits of 5 s each. `nativeMu` is needed by:
- `ForceKeyframe`, `SetBitrate`, `SetFPS`, `Refine` and `Rebuild`
- `Stop`, which `leave()` calls while holding `m.mu`

**Failure scenario:** coreaudiod restarts (the A-03 trigger), and ScreenCaptureKit is slow to answer `updateConfiguration`. For up to 10 s:
- a joining viewer gets no keyframe
- quality changes stall
- a leaving viewer blocks `m.mu`, and with it joins and status

The backoff caps at one retry a minute, so a persistently hung SCK repeats this about every 60 s.
**Fix:** Run `RestartAudio` on its own goroutine, guarded by an "audio restart in flight" atomic, so the state loop never waits on it. Shorten the per-step timeout (1 to 2 s is ample for a healthy `updateConfiguration`).

### LO-10: `desktop-soak.sh` can exit mid-soak on a transient tool error (`set -e` with `pipefail` on the sampling pipelines)

**File:** `scripts/desktop-soak.sh:14, 39-40`
**Issue:**
- **Sampling lines.** `fp=$(footprint ... | sed ... | head -1)` and `fds=$(lsof ... | tail ... | wc -l)` are plain assignments under `set -euo pipefail`. A non-zero `footprint` or `lsof` exit fails the assignment and ends the script. `lsof` returns 1 when it hits any file it cannot stat. The `2>/dev/null` hides the message, not the status.
- **Guard mismatch.** The script guards the stats call (`if j=$(...)`) but not these.

**Failure scenario:** Hours into the office-Mac soak, one `lsof` sample returns 1. The script exits silently with status 1, the same signal it uses for "the daemon is gone". The soak reads as a daemon crash.
**Fix:** Write `fds=$(lsof ... 2>/dev/null | tail -n +2 | wc -l | tr -d ' ' || true)`, and the same for `fp`, and keep the explicit `kill -0` check as the only crash signal.

---

_Reviewed: 2026-11-29T02:53:56Z_
_Reviewer: Claude (gsd-code-reviewer)_
_Depth: standard_
