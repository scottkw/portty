---
phase: 25-mac-shortcuts-in-send-keys
review: 25-REVIEW.md
counts: { critical: 0, warning: 2, info: 4 }
open: 0
---

# Phase 25 Review Disposition

| ID | Severity | Disposition | Commit | Rationale |
|----|----------|-------------|--------|-----------|
| WR-01 | warning | fixed | d2040274 | `SetRights` reads the shortcuts before taking any lock, then holds a per-viewer mutex across the rights swap and the `rights` send, so the last swap is always the last message the guest hears. Test `TestShortcuts_SetRightsLastSwapIsLastMessage` blocks the fake `Deps.Shortcuts` on a channel, races grant against revoke, and asserts the guest's last `rights` says `control:false`. |
| WR-02 | warning | fixed | f2e4446f | `shortcutsFor` bounds the cgo/XPC read with a timeout (treated as a read failure: field omitted, hello still sent) and shares one in-flight read, so a wedged cfprefsd leaks at most one thread. Tests `TestShortcuts_WedgedReadDoesNotHoldTheHello` and `TestShortcuts_WedgedReadIsShared` use a `Deps.Shortcuts` that never returns. |
| IN-01 | info | fixed | 3268864a | `decodeHotKeyEntry` reads `enabled` first; a readable `false` reports the shortcut off whatever the value holds. Fixture line added; test `TestParseSymbolicHotKeys_DisabledCorruptIsOff`. |
| IN-02 | info | deferred | — | Latent: none of the six Send Keys items uses an F-key, Home/End/Page or keypad key. Whether WindowServer matches an F11 / keypad hotkey posted without Fn / NumericPad is unverified; Phase 26 tests Show Desktop (F11) and a keypad shortcut on the remapped VM before any client adds such an item, and widens `KeyFlags` if it fails. |
| IN-03 | info | fixed | 94874e73 | Trailing `@catch (id e)` added after the `NSException` clause at both entry points in `shortcuts_darwin.m`, so a non-NSException throw cannot unwind through cgo. The ARC-exception leak is accepted (the sanitizer removes the known throwers). The same pattern in the sibling bridges (input, inputtap, audio) is pre-existing and left for a follow-up. |
| IN-04 | info | resolved | 94547a06, 10cc0f22 | Plan 25-04 recorded Phase 25 in TESTING.md: manifest, HKEY-01..06 / SKEY-01..04 traceability rows, Category BP, and manual items M-241..M-244. `bash tests/check-traceability-paths.sh` passes. |
