# Requirements: Portty

**Defined:** 2026-12-03
**Core Value:** A terminal session started on one Mac can be attached to from another Mac (or a browser) over the tailnet, and it survives any idle gap, from minutes to overnight, with history intact.

## v2.1 Requirements (Host Shortcuts)

Input spec: `HOST-SHORTCUTS-SPEC.md` (repo root).

### CI reliability

- [x] **CIFL-01**: A CI run on an unchanged commit passes without a flaky-test rerun. Covers the five tests seen in v2.0: TestHandoffDesktop_SessionsAndLinkSurvive, TestQualityShaped_SlowViewerDoesNotStallOthers, TestWatchdog_RetryProbeFailKeepsLapse, TestDesktopShareAPI_DisconnectViewer, and the setupTestServer cleanup gap. Each passes 60 runs in a row locally (`-race -cpu=1 -count=60`).

### Mac reports its shortcuts

- [x] **HKEY-01**: When a viewer connects, the Mac reads its configured system shortcuts from `com.apple.symbolichotkeys` for the logged-in user, freshly on every connect.
- [x] **HKEY-02**: The Mac reports every action in the spec's table under a stable action name, including ids missing from the preferences, which get the macOS default. That covers Mission Control, App Windows, Show Desktop, Spaces, desktops 1–9, Spotlight, Finder search, input sources, screenshots, Launchpad, Notification Center and Do Not Disturb. It also reports the fixed shortcuts: app switcher, lock screen and force quit.
- [x] **HKEY-03**: A shortcut the user turned off is reported as off, not as the default, and a remapped shortcut is reported with its new keys. The spec's Ctrl+Cmd+Arrow Spaces example is the test case.
- [x] **HKEY-04**: The shortcuts arrive in an optional `shortcuts` field of the desktop hello. Each entry is a key list (W3C codes, modifiers first in the order Control, Option, Shift, Command) plus an enabled flag. The hello protocol version is unchanged, and older viewers ignore the field.
- [x] **HKEY-05**: Only viewers that can send input get the field: own-account viewers, and guests who were allowed control. View-only viewers don't get it.
- [x] **HKEY-06**: If reading the shortcuts fails, the field is left out, one debug line is logged, and the viewer still connects normally.

### Web viewer uses them

- [x] **SKEY-01**: Each Send Keys item sends the Mac's reported chord for its action: Cmd+Tab → appSwitcher, Cmd+Space → spotlight, Mission Control → missionControl, Previous/Next Space → spaceLeft/spaceRight, Lock Screen → lockScreen.
- [x] **SKEY-02**: Connected to a Mac that doesn't report shortcuts (v2.0.x), Send Keys sends exactly today's chords.
- [x] **SKEY-03**: An item the Mac reports as off is shown disabled, with the caption "Turned off on this Mac".
- [x] **SKEY-04**: Each Send Keys item shows the Mac's chord as a hint, for example "Previous Space ⌃⌘←".

### Release

- [x] **REL-02**: v2.1.0 ships with written release notes (`docs/releases/v2.1.0.md`) and a README that matches the shipped build. A Mac with Spaces remapped to Ctrl+Cmd+Arrow switches Spaces from Send Keys, checked in the VM first and then on the office Mac.

## Future Requirements

- Installer follow-ups: store the full rc version in Info.plist, log mover detection failures, show an alert when an rc install fails (v2.2 candidate)
- Opt-in automatic clipboard sync between the owner's own Macs, never for guests (v2.2 candidate)
- Persistent content capture entitlement in signing, once Apple grants request T558S9Q5B3
- New Send Keys menu items (desktops 1–9, screenshots, Show Desktop) built on the reported shortcuts

## Out of Scope

| Feature | Reason |
|---------|--------|
| Portty Mobile changes | Separate repo (`portty-mobile`); this milestone only sends the field it expects |
| Bumping the hello protocol version | The field is additive and optional; old viewers ignore it |
| A per-Mac shortcut setting in viewers | Unneeded once Macs report their own shortcuts |
| A file watcher on the preferences | A read on every hello is cheap and picks up changes at the next connect |

## Traceability

| Requirement | Phase | Status |
|-------------|-------|--------|
| CIFL-01 | Phase 24 | Complete |
| HKEY-01 | Phase 25 | Complete |
| HKEY-02 | Phase 25 | Complete |
| HKEY-03 | Phase 25 | Complete |
| HKEY-04 | Phase 25 | Complete |
| HKEY-05 | Phase 25 | Complete (guests get control after their hello; see Phase 25 notes) |
| HKEY-06 | Phase 25 | Complete |
| SKEY-01 | Phase 25 | Complete |
| SKEY-02 | Phase 25 | Complete |
| SKEY-03 | Phase 25 | Complete |
| SKEY-04 | Phase 25 | Complete |
| REL-02 | Phase 26 | Complete (office-Mac check waived by the owner for VM browser and emulated-iPhone checks) |

**Coverage:**
- v2.1 requirements: 12 total
- Mapped to phases: 12
- Unmapped: 0
- Per phase: 24 (1), 25 (10), 26 (1)

---
*Requirements defined: 2026-12-03*
*Last updated: 2026-12-05 after Phase 26 (REL-02 complete, v2.1.0 published)*
