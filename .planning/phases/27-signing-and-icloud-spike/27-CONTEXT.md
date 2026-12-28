# Phase 27: Signing and iCloud Spike - Context

**Gathered:** 2026-12-28
**Status:** Ready for planning

<domain>
## Phase Boundary

Find out, with signed and notarized builds, which iCloud route works for Portty (iCloud key-value storage or synced Keychain items), and make the release pipeline refuse a build that macOS would not launch. No sync feature, no catalog and no entitlement change in the shipping app: those land in Phase 32.

</domain>

<decisions>
## Implementation Decisions

### Test build identity
- The sync test on real Macs uses a separate small app with its own App ID, LaunchAgent label, support folder and command name; it never touches the installed Portty. The real `app.portty.Portty` ID with the new entitlements is tested only in a VM. Two App IDs and two Developer ID profiles are needed. — **Reversibility:** costly — App IDs, capabilities and Keychain access groups are registered with Apple, and synced data is tied to them
- Success criteria 1 and 2 are met on the two real Macs by the separate test app (app, launchd daemon, command through a symlink). Launching with the real ID is proven in the VM.

### Provisioning profile
- The shipping app's Developer ID profile is committed to the repo and copied to `Contents/embedded.provisionprofile` before signing. The owner knows the repo is public and the profile names the team. — **Reversibility:** one-way — a file pushed to a public repo stays in its history

### Test machines
- The two real Macs are this one and the office Mac, on one Apple Account. The owner installs the test app on the office Mac and runs commands that Claude rehearsed in the VM first.
- The Tart VMs were gone on 2026-12-28. Rebuild them on the owner's external drive, not on the internal disk. The owner first named `Sandisk-2TB`, then swapped it for `Extreme Pro` the same day. That drive is exFAT, so the VMs live in an APFS sparsebundle on it (no reformat), with `TART_HOME` inside the mounted image. If the drive is not mounted, wait for it; never fall back to the internal disk.

### Decided autonomously
- [Release gate] Q: "How does the pipeline check that the app launches?" → Selected: "A script run in sign-macos after stapling and before the artifact upload runs the signed app, `daemon` and CLI, and checks the profile against the entitlements" — it is one script and one workflow step
- [Release gate] Q: "How is the gate tested without publishing?" → Selected: "Fixture tests plus local Developer ID signing; no v* tag for a deliberately broken build" — test method only
- [Test app] Q: "Where does the test app live?" → Selected: "A nested module under spike/, like spike/desktop, never built by the app or the release" — archived or deleted freely
- [Branching] Q: "Which branch do phases use?" → Selected: "All v3.0 phases stay on gsd/v3.0-ssh-sftp (git.branching_strategy: milestone)" — owner's standing preference, one config value

### Claude's Discretion
None

</decisions>

<code_context>
## Existing Code Insights

### Reusable Assets
- `scripts/sign-bundle.sh` signs inside out and marks the profile slot (R-3); `scripts/verify-bundle.sh` checks team, runtime, designated requirement and entitlements, but never launches the app
- `spike/desktop/bundle/build.sh` and its plists: the pattern for a signed throwaway app with a LaunchAgent
- `tests/verify-bundle.test.sh`: fixture-test pattern for bundle gates
- VM helper scripts in `~/.local/share/portty-vm-tools` (`vm.sh` has a hard-coded IP)

### Established Patterns
- GUI, daemon and CLI are one executable; launchd runs it with `daemon` (`internal/daemon/launchd.go`)
- `release.yml` runs only on `v*` tags; `-rc` tags create draft prereleases
- The designated requirement must stay byte for byte the same, or Screen Recording and Accessibility grants are lost

### Integration Points
- `release.yml` job `sign-macos`, after "Notarize .app"
- `build/entitlements.plist` stays unchanged for shipping builds until Phase 32

</code_context>

<specifics>
## Specific Ideas

- One profile must be able to carry both the iCloud/Keychain entitlements and the pending persistent-content-capture entitlement
- Rehearse every owner step in the VM exactly as it will be given

</specifics>

<deferred>
## Deferred Ideas

None — discussion stayed within phase scope

</deferred>
