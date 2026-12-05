# Spec: the Mac sends its keyboard shortcuts in the desktop hello

**Status:** proposed (2026-12-03). It comes from the Portty Mobile device check. The Mac app work happens in this repo. The client side is listed at the end for the Mac web viewer and for Portty Mobile.

## Problem

Send Keys (`frontend/src/components/DesktopSendKeysMenu.tsx`) sends fixed chords that assume macOS defaults:

| Item | Chord sent today | Configurable on the Mac? |
|---|---|---|
| Cmd+Tab | `MetaLeft Tab` | No (fixed system switcher) |
| Cmd+Space | `MetaLeft Space` | Yes, Spotlight (symbolic hot key 64) |
| Mission Control | `ControlLeft ArrowUp` | Yes (32) |
| Previous Space | `ControlLeft ArrowLeft` | Yes (79) |
| Next Space | `ControlLeft ArrowRight` | Yes (81) |
| Lock Screen | `ControlLeft MetaLeft KeyQ` | No (fixed) |

Some users change these shortcuts, and one person can have several Macs set up differently. A viewer can't know a Mac's shortcuts, so the menu item quietly does the wrong thing.

Real example from the device check: a Mac had Move left and right a space set to Ctrl+Cmd+Left and Right. Its `com.apple.symbolichotkeys` entries were:

```
79 = enabled 1, parameters (65535, 123, 9699328)   # 9699328 = 0x940000 = Ctrl | Cmd | Fn, vk 123 = Left
81 = enabled 1, parameters (65535, 124, 9699328)   # vk 124 = Right
```

On that Mac, Previous Space and Next Space did nothing, and the user's own keyboard showed that Ctrl+Arrow did nothing either.

## Goal

1. When a viewer connects, the Mac reports its configured system shortcuts. It reports **all the shortcut actions it knows**, not only the ones Send Keys uses today, so new menu items need no further Mac change.
2. Viewers send the Mac's configured chord for each action. A Mac that doesn't report shortcuts (v2.0.x) gets today's defaults.
3. No breaking change. The new field is optional, and old viewers ignore it.

## Mac side (this repo)

### 1. Read the shortcuts

- Source: the `AppleSymbolicHotKeys` dictionary in the `com.apple.symbolichotkeys` preferences domain, read with `CFPreferencesCopyAppValue` for the current user. This is the same data System Settings > Keyboard > Keyboard Shortcuts writes. Read it in the user session that owns the capture, the same place `internal/screencap` already runs.
- Entry shape: `id → { enabled: 0|1, value: { parameters: (char, virtualKey, modifierMask), type: "standard" } }`.
  - `char` is the ASCII code, or 65535 when there is none. Ignore it and use `virtualKey`.
  - `virtualKey` is a macOS virtual key code (kVK_*). Map it to a W3C `KeyboardEvent.code` with the reverse of the table `internal/screencap/keytable.go` already holds.
  - `modifierMask` bits:
    - Shift `0x20000`
    - Control `0x40000`
    - Option `0x80000`
    - Command `0x100000`
    - Fn/NumericPad `0x800000` and `0x200000`. These are set on arrow keys. Drop them from the reported chord, because `keytable.go` already adds them when injecting arrows.
- **A missing id means the macOS default for that id.** The Mac needs a small built-in defaults table for every id it reports (see the list below). `enabled = 0` means the shortcut is off. Report it as off, not as the default.
- Read on every hello so a change is picked up at the next connect. The read is cheap. No file watcher is needed.
- If the read fails, leave the field out and log once at debug level. Never fail the hello.

### 2. Which actions to report

Report every id below, plus any other id present in the dictionary that maps to a known `code`. Give each a stable action name so clients don't need numeric ids.

| Action name | Symbolic id | macOS default |
|---|---|---|
| `missionControl` | 32 | Ctrl+Up |
| `appWindows` | 33 | Ctrl+Down |
| `showDesktop` | 36 | F11 |
| `spotlight` | 64 | Cmd+Space |
| `finderSearch` | 65 | Cmd+Opt+Space |
| `spaceLeft` | 79 | Ctrl+Left |
| `spaceRight` | 81 | Ctrl+Right |
| `desktop1` … `desktop9` | 118 … 126 | Ctrl+1 … Ctrl+9 (off by default) |
| `inputSourcePrevious` | 60 | Ctrl+Space |
| `inputSourceNext` | 61 | Ctrl+Opt+Space |
| `screenshotScreen` | 28 | Shift+Cmd+3 |
| `screenshotScreenClipboard` | 29 | Ctrl+Shift+Cmd+3 |
| `screenshotArea` | 30 | Shift+Cmd+4 |
| `screenshotAreaClipboard` | 31 | Ctrl+Shift+Cmd+4 |
| `screenshotToolbar` | 184 | Shift+Cmd+5 |
| `launchpad` | 160 | none (off by default) |
| `notificationCenter` | 163 | none (off by default) |
| `doNotDisturb` | 175 | none (off by default) |

Fixed shortcuts that macOS doesn't let users change are also reported, so clients can treat every action the same way:
- `appSwitcher` = Cmd+Tab
- `lockScreen` = Ctrl+Cmd+Q
- `forceQuit` = Cmd+Opt+Esc

Before shipping, check the ids and defaults against the macOS version in use. They're well known but undocumented by Apple. Write each check as a unit test with a fixture.

### 3. Wire format

Add an optional `shortcuts` field to `msgHello` (`internal/desktop/manager.go`):

```go
// Shortcuts maps an action name to the Mac's configured chord (W3C codes, modifiers first).
// Omitted by hosts that cannot read them; a viewer then uses its built-in defaults.
Shortcuts map[string]Shortcut `json:"shortcuts,omitempty"`

type Shortcut struct {
    Keys    []string `json:"keys"`              // e.g. ["ControlLeft","MetaLeft","ArrowLeft"]; empty when off
    Enabled bool     `json:"enabled"`
}
```

- Put modifiers first, in the order Control, Option (`AltLeft`), Shift, Command (`MetaLeft`), then the key. That matches today's chord arrays, so clients can pass `keys` straight to their existing `sendChord`.
- Send it to every viewer that holds the control right (own-account and admitted guests). Leave it out when the viewer can't send input. Shortcuts aren't secret, but a viewer that can't send input has no use for them.
- Bump nothing. The hello `v` stays the same, because the field is additive.

### 4. Tests (Mac)

- Parse fixtures of `AppleSymbolicHotKeys` covering:
  - defaults (ids missing)
  - a remapped id (the Ctrl+Cmd+Arrow case above)
  - a disabled id
  - a key with no `code` mapping (dropped)
  - a corrupt entry (skipped, other entries still reported)
- Hello encoding: the field is present with control and absent without it. Its JSON shape matches the example above.
- A read failure leaves the field out and doesn't fail the hello.

## Mac web viewer (this repo, `frontend/`)

- `desktopClient.ts`: keep `hello.shortcuts` (optional) on the client state, next to `caps` and `rights`.
- `DesktopSendKeysMenu.tsx`: each item looks up its action:
  - Cmd+Tab → `appSwitcher`
  - Cmd+Space → `spotlight`
  - Mission Control → `missionControl`
  - Previous / Next Space → `spaceLeft` / `spaceRight`
  - Lock Screen → `lockScreen`

  It sends `keys` when present and enabled, and falls back to today's constants when the field is missing. When the Mac reports an action as off, disable the item with a caption such as "Turned off on this Mac".
- Labels stay the same. Optionally show the Mac's chord as a hint (for example "Previous Space ⌃⌘←").
- Tests: the existing `DesktopSendKeysMenu.test.tsx` table runs once with no `shortcuts` (today's chords) and once with a remapped fixture.

## Portty Mobile (separate repo, for reference)

Planned as a Phase 4 addition in `~/dev/portty-mobile`:

- `PorttyKit/Sources/PorttyKit/Desktop/SendKeysChord.swift`: `keys` takes the Mac's reported chord, falling back to today's Mac v2.0.1 constants.
- The page forwards `hello.shortcuts` to native with the existing `rights` / `caps` event. Native keeps it per connection, because each Mac can differ.
- Send Keys items reported as off are shown disabled.
- Older Macs (no field) keep working with the defaults. No per-Mac setting is needed once Macs send the field.

## Done when

- A Mac with Space shortcuts remapped to Ctrl+Cmd+Arrow switches Spaces from Previous / Next Space in both the Mac web viewer and Portty Mobile.
- A Mac with default settings behaves exactly as today.
- A viewer connecting to an older Mac (no `shortcuts` field) behaves exactly as today.
