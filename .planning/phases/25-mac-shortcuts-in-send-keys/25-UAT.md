---
status: complete
phase: 25-mac-shortcuts-in-send-keys
source: [25-VERIFICATION.md]
started: 2026-12-04T14:04:48Z
updated: 2026-12-05T18:20:00Z
---

## Current Test

[testing complete]

## Tests

### 1. M-241 (Phase 26, portty-test VM then office Mac): first capture the VM's real AppleSymbolicHotKeys and compare every id and default with hotKeyDefaults in internal/screencap/shortcuts.go and testdata/symbolichotkeys.jsonl (fix both before tagging if any differ). Then set Move left/right a space to Ctrl+Cmd+Left/Right, keep two or more Spaces, and from another Mac open Send Keys in the browser viewer, then the Portty app's Desktop tab, then the iPhone web viewer
expected: Previous Space reads ⌃⌘← and Next Space ⌃⌘→. Choosing each one moves the remote Mac's Space, and the viewer Mac's own Spaces do not move. Cmd+Tab, Cmd+Space, Mission Control and Lock Screen (through its confirm) do what their labels say
result: pass (2026-12-04, portty-test VM, Desktop tab, scratch v2.1.0 of e837c178: the VM dictionary matched the table, no change; ⌃⌘← / ⌃⌘→, Space 1→4→1, Cmd+Tab, Cmd+Space, Mission Control and Lock Screen did what they say. 2026-12-05 on the v2.1.0-rc.1 release DMG: Chrome 158 browser viewer and Chrome iPhone emulation, same hints, Space 1→4→1. Office Mac and real iPhone waived by the owner; optional follow-up). Evidence: 26-VM-CHECK.md, 26-VM-BROWSER-CHECK.md

### 2. M-242 (Phase 26): with a viewer connected, change Move right a space to another chord (for example Ctrl+Opt+Right). Disconnect and reconnect the viewer without restarting Portty
expected: Next Space's hint and action follow the new chord
result: pass (2026-12-04, VM: Next Space read ⌃⌥→ after the change and ⌃⌘→ after setting it back, each moved the Space; daemon pid unchanged). Evidence: 26-VM-CHECK.md

### 3. M-243 (Phase 26): turn Spotlight's shortcut off, then reconnect. Turn it back on, then reconnect
expected: While it is off, Cmd+Space is greyed, reads 'Turned off on this Mac', and does nothing on the remote Mac. After it is back on, it is enabled and reads ⌘Space
result: pass (2026-12-04, VM: with 64 off, Cmd+Space read "Turned off on this Mac", disabled, no Spotlight; back on, ⌘Space opened it). Evidence: 26-VM-CHECK.md

### 4. M-244 (Phase 26): from the v2.1 Portty app's Desktop tab, connect to a Mac on v2.0.1. Then connect to a v2.1 Mac with default settings
expected: Every item sends today's chord and shows today's hints (⌃←, ⌃→, ⌃↑, ⌘⇥, ⌘Space, ⌃⌘Q). The default-settings v2.1 Mac gives the same chords and hints
result: pass (2026-12-04, VM: same six hints against a v2.0.1 Mac and a v2.1 Mac with defaults; each item worked). Evidence: 26-VM-CHECK.md

### 5. Phase 26 read latency on the VM and the office Mac: connect an own-account viewer with debug logging on
expected: The hello carries shortcuts, and there is no 'desktop: shortcuts unreadable ... timed out' line. That shows the cgo/XPC read finishes inside the 500 ms shortcutsWait added by the WR-02 fix
result: pass (indirect, 2026-12-04, VM: six fresh connects each delivered the Mac's current chords inside the 500 ms wait; the daemon logs at Info, so the debug line can't be read either way). Evidence: 26-VM-CHECK.md

### 6. IN-02 deferral (Phase 26, remapped VM): send Show Desktop (F11) and one keypad-key shortcut through a client that uses the host-reported chord
expected: WindowServer matches the hotkey even though the posted chord has no Fn or NumericPad flag. If it does not, widen KeyFlags before any Send Keys item uses such a key
result: issue (2026-12-04, VM): F11 posted without Fn did not fire Show Desktop; with Fn it did. Latent: no Send Keys item uses an F-key or keypad key. Keypad half not run. Carried to the next milestone. Evidence: 26-VM-CHECK.md

## Summary

total: 6
passed: 5
issues: 1
pending: 0
skipped: 0
blocked: 0

## Gaps

- truth: "WindowServer matches an F-key or keypad hotkey posted without the Fn or NumericPad flag"
  status: failed
  reason: "VM 2026-12-04: Show Desktop (default F11, vk 103) posted without Fn did nothing; with Fn (0x800000) it fired. KeyFlags (internal/screencap/keytable.go) adds Fn/NumericPad only for vk 0x7B-0x7E."
  severity: minor
  test: 6
  disposition: "Latent, deferred to the next milestone (v2.1 audit tech debt). No v2.1 Send Keys item uses such a key."
