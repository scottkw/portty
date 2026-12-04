---
status: testing
phase: 25-mac-shortcuts-in-send-keys
source: [25-VERIFICATION.md]
started: 2026-12-04T14:04:48Z
updated: 2026-12-04T14:04:48Z
---

## Current Test

number: 1
name: M-241 (Phase 26, portty-test VM then office Mac): first capture the VM's real AppleSymbolicHotKeys and compare every id and default with hotKeyDefaults in internal/screencap/shortcuts.go and testdata/symbolichotkeys.jsonl (fix both before tagging if any differ). Then set Move left/right a space to Ctrl+Cmd+Left/Right, keep two or more Spaces, and from another Mac open Send Keys in the browser viewer, then the Portty app's Desktop tab, then the iPhone web viewer
expected: |
  Previous Space reads ⌃⌘← and Next Space ⌃⌘→. Choosing each one moves the remote Mac's Space, and the viewer Mac's own Spaces do not move. Cmd+Tab, Cmd+Space, Mission Control and Lock Screen (through its confirm) do what their labels say
awaiting: user response

## Tests

### 1. M-241 (Phase 26, portty-test VM then office Mac): first capture the VM's real AppleSymbolicHotKeys and compare every id and default with hotKeyDefaults in internal/screencap/shortcuts.go and testdata/symbolichotkeys.jsonl (fix both before tagging if any differ). Then set Move left/right a space to Ctrl+Cmd+Left/Right, keep two or more Spaces, and from another Mac open Send Keys in the browser viewer, then the Portty app's Desktop tab, then the iPhone web viewer
expected: Previous Space reads ⌃⌘← and Next Space ⌃⌘→. Choosing each one moves the remote Mac's Space, and the viewer Mac's own Spaces do not move. Cmd+Tab, Cmd+Space, Mission Control and Lock Screen (through its confirm) do what their labels say
result: [pending]

### 2. M-242 (Phase 26): with a viewer connected, change Move right a space to another chord (for example Ctrl+Opt+Right). Disconnect and reconnect the viewer without restarting Portty
expected: Next Space's hint and action follow the new chord
result: [pending]

### 3. M-243 (Phase 26): turn Spotlight's shortcut off, then reconnect. Turn it back on, then reconnect
expected: While it is off, Cmd+Space is greyed, reads 'Turned off on this Mac', and does nothing on the remote Mac. After it is back on, it is enabled and reads ⌘Space
result: [pending]

### 4. M-244 (Phase 26): from the v2.1 Portty app's Desktop tab, connect to a Mac on v2.0.1. Then connect to a v2.1 Mac with default settings
expected: Every item sends today's chord and shows today's hints (⌃←, ⌃→, ⌃↑, ⌘⇥, ⌘Space, ⌃⌘Q). The default-settings v2.1 Mac gives the same chords and hints
result: [pending]

### 5. Phase 26 read latency on the VM and the office Mac: connect an own-account viewer with debug logging on
expected: The hello carries shortcuts, and there is no 'desktop: shortcuts unreadable ... timed out' line. That shows the cgo/XPC read finishes inside the 500 ms shortcutsWait added by the WR-02 fix
result: [pending]

### 6. IN-02 deferral (Phase 26, remapped VM): send Show Desktop (F11) and one keypad-key shortcut through a client that uses the host-reported chord
expected: WindowServer matches the hotkey even though the posted chord has no Fn or NumericPad flag. If it does not, widen KeyFlags before any Send Keys item uses such a key
result: [pending]

## Summary

total: 6
passed: 0
issues: 0
pending: 6
skipped: 0
blocked: 0

## Gaps
