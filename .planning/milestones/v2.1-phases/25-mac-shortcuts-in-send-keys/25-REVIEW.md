---
phase: 25-mac-shortcuts-in-send-keys
reviewed: 2026-12-04T00:00:00Z
depth: standard
files_reviewed: 29
files_reviewed_list:
  - frontend/src/components/DesktopControlBar.tsx
  - frontend/src/components/DesktopPhoneBars.tsx
  - frontend/src/components/DesktopPhoneLayer.tsx
  - frontend/src/components/DesktopSendKeysMenu.tsx
  - frontend/src/components/DesktopView.tsx
  - frontend/src/components/__tests__/DesktopControlBar.guest.test.tsx
  - frontend/src/components/__tests__/DesktopPhoneBars.test.tsx
  - frontend/src/components/__tests__/DesktopSendKeysMenu.test.tsx
  - frontend/src/components/__tests__/DesktopView.test.tsx
  - frontend/src/lib/__tests__/desktopClient.guest.test.ts
  - frontend/src/lib/__tests__/desktopClient.test.ts
  - frontend/src/lib/desktopClient.ts
  - internal/desktop/guest_viewer.go
  - internal/desktop/manager.go
  - internal/desktop/protocol_test.go
  - internal/desktop/rights.go
  - internal/desktop/shortcuts.go
  - internal/desktop/shortcuts_test.go
  - internal/desktop/testdata/signal-guest-v1.jsonl
  - internal/desktop/testdata/signal-v1.jsonl
  - internal/screencap/keytable.go
  - internal/screencap/keytable_test.go
  - internal/screencap/shortcuts.go
  - internal/screencap/shortcuts_darwin.go
  - internal/screencap/shortcuts_darwin.m
  - internal/screencap/shortcuts_darwin_test.go
  - internal/screencap/shortcuts_other.go
  - internal/screencap/shortcuts_test.go
  - internal/screencap/testdata/symbolichotkeys.jsonl
findings:
  critical: 0
  warning: 2
  info: 4
  total: 6
  necessity: 0
status: issues_found
---

# Phase 25: Code Review Report

**Reviewed:** 2026-12-04
**Depth:** standard
**Files Reviewed:** 29
**Status:** issues_found

## Summary

I reviewed the phase diff (`cced9f9b..4ff65740 -- ':!.planning'`) against `HOST-SHORTCUTS-SPEC.md` and `25-CONTEXT.md`, including the "Amended at plan check" block. I also read the code it calls: `SetRights` and its only caller `handleShareSetRights` (`internal/daemon/desktop_share_api.go:625`), `ServeGuestViewer` and `guestWait`, `ServeDesktopViewerAs`, `send`/`read`, `keyTable`/`KeyFlags`/`IsModifierCode`, `bridgeErr`, the `ContextMenu` item rendering, `desktopInput.sendChord`, and every `DesktopSendKeysMenu` / `DesktopControlBar` / `DesktopPhoneBars` mount.

Commands run: `GOTOOLCHAIN=go1.26.11 go vet ./internal/screencap/ ./internal/desktop/` is clean. `GOOS=linux CGO_ENABLED=0 go vet ./internal/screencap/` is clean (`internal/desktop` does not build on linux, but that was already true before this phase). `go test -race -count=1 -run 'TestShortcuts|TestParseSymbolicHotKeys|TestSymbolicHotKeysBridge|TestCodeForVK|TestReadShortcuts' ./internal/screencap/` passes, and so does `go test -race -count=1 -run TestShortcuts ./internal/desktop/`. I did not run vitest, the daemon tests, Portty, capture or injection.

**Spec / CONTEXT conformance (parser):** I found no defect.
- Modifiers come out in the order Control, Option, Shift, Command (`chordModifiers`, shortcuts.go:84).
- Fn, NumericPad, CapsLock and unknown bits are dropped.
- An off entry is always `Shortcut{Keys: []string{}}`. `slices.Clone` of a non-nil default stays non-nil, so `keys` is never `null`. The test checks for the `"keys":null` byte pattern.
- A missing id keeps its default. An off-by-default id is reported `{keys: [], enabled: false}`.
- Enabled with no value takes the default chord, or is reported off for 160/163/175 (the amendment).
- vk 65535 means off. A corrupt or unmapped entry is deleted, so the viewer falls back.
- Extra ids are canonical base-10 only, sorted, and capped at 64 with one debug line.
- The golden lines round-trip.

**cgo memory and exception safety:** I found no defect.
- `hotKeysJSON` frees only on rc 0, and the C side assigns `*json` only after a successful `malloc` + `memcpy`. A zero-length buffer cannot happen (minimum `{}`).
- `CFBridgingRelease` balances the `Copy` under ARC (`media_darwin.go` sets `-fobjc-arc` package-wide).
- `pcHotkeySafe` removes every input that would make `NSJSONSerialization` throw: non-string keys, NSData, NSDate, NaN/Inf and depth > 8. `isValidJSONObject` gates the serialization, and both entry points are wrapped in `@try/@catch` inside `@autoreleasepool`.
- Go panics on these paths are recovered (`recoverLog` in both serve functions; net/http for `SetRights`).
- See IN-03 for the narrow gap that remains.

**Security:** These hold:
- Shortcuts go only to a viewer whose rights include control (`shortcutsFor`, shortcuts.go:17).
- The guest knock hello never carries them, and a view-only admission never reads the preferences (tested).
- `parseShortcuts` handles the hostile cases. It returns a `Map`. Names must match `[A-Za-z0-9]{1,32}`, so `__proto__` is rejected, and it reads own entries only. Keys are at most 6 codes, each `[A-Za-z0-9]{1,16}`. At most 128 entries are kept, `enabled` must be `=== true`, and keys are copied.
- The client does not check codes against the injection table. That is safe: the host drops unknown codes (`KeyCode` miss), so a stray code only taps the modifiers. The hint is React-escaped text.

**Frontend:** All three mounts receive `shortcuts`. The phone path goes through `{...bars}` (DesktopPhoneLayer.tsx:515).

The v2.0.x fallback sends exactly today's constants (copied). The only visible difference is the hint glyphs, which CONTEXT asks for. An off item is disabled with "Turned off on this Mac" and sends nothing. Lock Screen's confirm sends the resolved chord, and it sends nothing when `windowShare` or `lock.off` is set, so the window-share block stays (DesktopSendKeysMenu.tsx:145-148). A hello sets or clears the shortcuts. A guest `rights` message sets them only when it carries a valid field.

**Tests:** No new test uses a fixed sleep. The Go tests wait on `readType` / `g.wait(..., rightsIs(...))`, and the vitest tests use `settle()` and the fake clock.

**Concurrency:** No preference read happens under `m.rmu`, `m.vmu` or `m.mu`. Two robustness issues remain on the send paths (WR-01, WR-02).

## Narrative Findings (AI reviewer)

## Warnings

### WR-01: SetRights now does a blocking preferences read between the rights swap and the send, widening an existing reorder race

**File:** `internal/desktop/rights.go:52-70`, `internal/desktop/shortcuts.go:20`
**Issue:** `SetRights` swaps the live bits under `m.rmu` (line 52) and releases the lock (63). It then calls `syncTap`/`kickLease` and finally `send(... msgRights{..., Shortcuts: m.shortcutsFor(r)})` (70).

Nothing serializes two `SetRights` calls for the same viewer. They come from concurrent HTTP handlers (`handleShareSetRights`, desktop_share_api.go:625). `shortcutsFor` makes a synchronous cgo call, and `CFPreferencesAppSynchronize` plus `CopyAppValue` is an XPC round trip to cfprefsd. That call now runs only on the control-on path, so a "grant" call is reliably slower to reach its send than a "revoke" call:

1. A (control on) swaps to on, releases `rmu`, and starts the preferences read.
2. B (control off) swaps to off, queues the held-key release, skips the read, and sends `rights{control:false}`.
3. A finishes the read and sends `rights{control:true, shortcuts}`.

The daemon now enforces view-only (correct), but the guest page last heard `control:true`. Its bar shows control and every input it sends is silently dropped until the sharer toggles again. The sharer's switch shows off. This is not a privilege escalation, because `pressAllowed` reads the live bits. But the page and the daemon disagree on a remote-control surface, and nothing corrects it. The race existed in principle before (syncTap/kickLease sat in the same span), but this phase put the slowest call in the span on only one side of it.
**Fix:** Serialize the swap and the send per viewer, and do the read before taking the lock so the critical section stays short:
```go
// viewer gets: rightsSendMu sync.Mutex
var sc map[string]Shortcut
if control {
    sc = m.shortcutsFor(RightsControl) // read first, outside every lock
}
v.rightsSendMu.Lock()
defer v.rightsSendMu.Unlock()
m.rmu.Lock()
// ... existing cut checks, Swap, SetGrants ...
m.rmu.Unlock()
// ... arb.forget / queueReleaseHeld / syncTap / kickLease ...
_ = send(context.Background(), v.ws, msgRights{Type: typeRights, Rights: rightsMap(r), Shortcuts: sc})
```
At a minimum, re-check before sending: `if Rights(v.rights.Load()) != r { return nil }` (a newer call owns the message). Add a test where a fake `Deps.Shortcuts` blocks on a channel. Run SetRights(on) in one goroutine and SetRights(off) in another, release the reader, and assert that the guest's last `rights` message says `control:false`.

### WR-02: The own-account hello and the guest admission wait on an unbounded cgo/XPC read, so a wedged cfprefsd blocks every connect

**File:** `internal/desktop/manager.go:750`, `internal/desktop/guest_viewer.go:171`, `internal/screencap/shortcuts_darwin.m:86-95`
**Issue:** The spec says "If the read fails, leave the field out ... Never fail the hello", and CONTEXT says the read is cheap. It is cheap when cfprefsd answers. But `shortcutsFor` runs synchronously before `send(ctx, c, hello)`, with no deadline. `CFPreferencesAppSynchronize` and `CFPreferencesCopyAppValue` are blocking XPC calls to cfprefsd. If cfprefsd is slow or wedged (it restarts under memory pressure, or hangs during a login-session transition), the hello does not go out:
- The page's `RECONNECT.helloTimeoutMs` fires and it reconnects (desktopClient.ts:688).
- Each reconnect parks another goroutine, and its OS thread, inside cgo. That thread cannot be cancelled.
- Every own-account connect fails until cfprefsd recovers. If it never recovers, the threads pile up toward the runtime's thread limit, which crashes the process.

On an unattended office Mac this turns an optional, additive field into a hard dependency of the core connect path. The project's top priority is that the remote Mac stays reachable.
**Fix:** Bound the read, and treat a timeout as a read failure (field omitted). Collapse concurrent callers so a hang leaks at most one thread:
```go
// desktop/shortcuts.go
const shortcutsReadTimeout = 500 * time.Millisecond

func (m *Manager) shortcutsFor(r Rights) map[string]Shortcut {
    if r&RightsControl == 0 {
        return nil
    }
    ch := m.shortcutsSF.DoChan("read", func() (any, error) { return m.d.Shortcuts() }) // x/sync/singleflight, or a hand-rolled in-flight flag
    select {
    case res := <-ch:
        if res.Err != nil {
            slog.Debug("desktop: shortcuts unreadable", "err", res.Err)
            return nil
        }
        return res.Val.(map[string]Shortcut)
    case <-time.After(shortcutsReadTimeout):
        slog.Debug("desktop: shortcuts read timed out")
        return nil
    }
}
```
If adding `x/sync` is unwanted, a `sync.Mutex`-guarded "read in flight" channel does the same job. Add a test with a `Deps.Shortcuts` that blocks forever: the hello still arrives without the field within the timeout, and the viewer joins.

## Info

### IN-01: A readable `enabled: false` is discarded when the entry's value is malformed, so the viewer re-enables the default chord

**File:** `internal/screencap/shortcuts.go:102-149`, `internal/screencap/shortcuts.go:226-227`
**Issue:** `decodeHotKeyEntry` decodes all or nothing. `{"enabled": false, "value": "oops"}`, or parameters that are not three integers, return `ok == false`. The table branch then runs `delete(out, d.name)`, so the viewer falls back to its built-in default. For example, Previous Space sends Ctrl+Left even though the Mac says that shortcut is off, and the keystroke lands in the front app (in Terminal, word-left). The same applies to an entry missing `enabled` (the `default:` case at line 122). macOS is unlikely to write such entries, so this is Info. But "off is off" is the one fact the user expressed, and it is decodable.
**Fix:** Decode `enabled` first. If it is a readable false, report `offShortcut()` whatever the value is. Only treat the entry as corrupt when `enabled` is true or unreadable. Add a `corrupt-entry` fixture case: `"79": {"enabled": false, "value": {"parameters": [65535, "x", 0]}}` should give `spaceLeft` = off.

### IN-02: Fn and NumericPad are dropped for every key, but only arrows get them back at injection

**File:** `internal/screencap/shortcuts.go:81-89`, `internal/screencap/keytable.go:30-35`
**Issue:** The spec and CONTEXT drop Fn (0x800000) and NumericPad (0x200000) because "keytable.go already adds them when injecting". `KeyFlags` re-adds them only for vk 0x7B-0x7E (arrows). macOS also stores Fn on F-key shortcuts: the stock Show Desktop entry is `(65535, 103, 8388608)`, which is Fn alone. Real presses of Home/End/PageUp/PageDown/ForwardDelete carry Fn too, and keypad keys carry NumericPad. A host-reported `showDesktop: ["F11"]`, a `hotkey<id>` on a keypad key, or a future Send Keys item for one of these keys may then be posted without the flag the hotkey matcher expects. None of the six current menu items is affected (Tab, Space, Q and arrows only), so this is latent. Whether WindowServer matches without the flag is unverified.
**Fix:** Have Phase 26 test Show Desktop (F11) and one keypad shortcut on the remapped VM before any client adds those items. If it fails, widen `KeyFlags` to the Fn-carrying vks (F1-F20, Home, End, PageUp, PageDown, ForwardDelete, Help) and NumericPad to the keypad vks. Until then, fix the code comment so it does not claim more than `KeyFlags` does.

### IN-03: `@catch (NSException *)` does not catch a non-NSException throw, and ARC code is not exception-safe

**File:** `internal/screencap/shortcuts_darwin.m:93`, `internal/screencap/shortcuts_darwin.m:126`
**Issue:** The file header promises that no ObjC exception escapes into the daemon. `@catch (NSException *e)` matches only NSException and its subclasses. An `@throw` of any other object (legal in ObjC, rare in Foundation) still unwinds through cgo and aborts the process. Also, under `-fobjc-arc` without `-fobjc-arc-exceptions`, objects retained in the `@try` scope leak when an exception is thrown. That is only a leak, but it repeats on every hello if the failure is persistent. This matches the existing `.m` files (input_darwin.m, inputtap_darwin.m, audio_darwin.m), so it is a package-wide pattern, not a regression.
**Fix:** Add a trailing `@catch (id e) { return kPCHotkeyExceptionErr; }` after the NSException clause, here and in the sibling bridges in a follow-up. The leak is acceptable, given that the sanitizer already removes the known throwers.

### IN-04: TESTING.md is not updated in this range (standing rule), pending plan 25-04

**File:** `TESTING.md` (Sections 2, 4 and 5)
**Issue:** The repo's CLAUDE.md standing rule requires every phase that adds tests to update the Section 2 manifest, the Section 4 traceability rows (HKEY-01..06, SKEY-01..04) and the Section 5 manual items. This range adds `internal/screencap/shortcuts_test.go`, `shortcuts_darwin_test.go` and `internal/desktop/shortcuts_test.go`, plus the vitest cases, and TESTING.md has no shortcuts entry. `25-04-PLAN.md` (TESTING.md, Category BP, M-241..M-244) exists without a SUMMARY. The work is planned, not dropped.
**Fix:** Run plan 25-04 before the phase is verified. Confirm that `bash tests/check-traceability-paths.sh` passes, and that M-items cover the real-Mac Spaces check and the deferred check of ids and defaults on the VM (CONTEXT "Amended at plan check").

---

_Reviewed: 2026-12-04_
_Reviewer: Claude (gsd-code-reviewer)_
_Depth: standard_
