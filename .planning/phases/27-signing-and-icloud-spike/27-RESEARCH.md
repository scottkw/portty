# Phase 27: Signing and iCloud Spike - Research

**Researched:** 2026-12-28
**Domain:** macOS Developer ID signing with restricted entitlements, iCloud key-value storage, synced Keychain, release gating, Tart VM testing
**Confidence:** MEDIUM. Apple rules and repo facts are HIGH. Portal click labels, KVS from a launchd agent, and AMFI enforcement on GitHub runners are unproven; each has a step that proves it.

<user_constraints>
## User Constraints (from CONTEXT.md)

### Locked Decisions

#### Test build identity
- The sync test on real Macs uses a separate small app with its own App ID, LaunchAgent label, support folder and command name; it never touches the installed Portty. The real `app.portty.Portty` ID with the new entitlements is tested only in a VM. Two App IDs and two Developer ID profiles are needed. — **Reversibility:** costly — App IDs, capabilities and Keychain access groups are registered with Apple, and synced data is tied to them
- Success criteria 1 and 2 are met on the two real Macs by the separate test app (app, launchd daemon, command through a symlink). Launching with the real ID is proven in the VM.

#### Provisioning profile
- The shipping app's Developer ID profile is committed to the repo and copied to `Contents/embedded.provisionprofile` before signing. The owner knows the repo is public and the profile names the team. — **Reversibility:** one-way — a file pushed to a public repo stays in its history

#### Test machines
- The two real Macs are this one and the office Mac, on one Apple Account. The owner installs the test app on the office Mac and runs commands that Claude rehearsed in the VM first.
- The Tart VMs were gone on 2026-12-28. Rebuild them on the owner's external drive `Sandisk-2TB`, not on the internal disk. If the drive is not mounted, wait for it; never fall back to the internal disk.

#### Decided autonomously
- [Release gate] Q: "How does the pipeline check that the app launches?" → Selected: "A script run in sign-macos after stapling and before the artifact upload runs the signed app, `daemon` and CLI, and checks the profile against the entitlements" — it is one script and one workflow step
- [Release gate] Q: "How is the gate tested without publishing?" → Selected: "Fixture tests plus local Developer ID signing; no v* tag for a deliberately broken build" — test method only
- [Test app] Q: "Where does the test app live?" → Selected: "A nested module under spike/, like spike/desktop, never built by the app or the release" — archived or deleted freely
- [Branching] Q: "Which branch do phases use?" → Selected: "All v3.0 phases stay on gsd/v3.0-ssh-sftp (git.branching_strategy: milestone)" — owner's standing preference, one config value

### Claude's Discretion
None

### Deferred Ideas (OUT OF SCOPE)
None — discussion stayed within phase scope

### Also from CONTEXT.md (Specific Ideas)
- One profile must be able to carry both the iCloud/Keychain entitlements and the pending persistent-content-capture entitlement
- Rehearse every owner step in the VM exactly as it will be given
</user_constraints>

**Drive name conflict (resolve before any VM step):** `/Volumes` holds only `Extreme Pro`, not `Sandisk-2TB`. The coordinator's background notes say the owner swapped drives for speed and named the new one "Extreme Pro", but CONTEXT.md still says `Sandisk-2TB`. The planner should have this confirmed and CONTEXT.md updated. See Pitfall 1: the drive is also ExFAT.

<phase_requirements>
## Phase Requirements

| ID | Description | Research Support |
|----|-------------|------------------|
| SIGN-01 | Recorded pass/fail, from a signed and notarized test build outside the release channel, for KVS sync, synced Keychain items, and app, daemon, `portty` all launching with the new entitlements | Probe design, entitlements, portal steps, result classification, VM update test |
| SIGN-02 | A build macOS would refuse to launch cannot be published: the pipeline runs the signed app, daemon and CLI before publishing | Gate design (static checks, launch, canary), fixtures, runner SIP risk |
</phase_requirements>

## Project Constraints (from CLAUDE.md)

- `TESTING.md` is the regression home. New test files go in Section 2; non-automatable behaviour gets a new M-NN item in Section 5 (last used today: M-244); v4.0-or-later requirement coverage gets a Section 4 row with a repo-relative file path only; run `bash tests/check-traceability-paths.sh` before committing. If `build.yml` matrix entries change, re-apply branch protection.
- MIT license; macOS Apple Silicon only; keep the inherited stack; no new cloud dependency beyond what the milestone defines; Chesterton's Fence for deletions.
- Never kill `node.exe`; do not catch errors into silent fallbacks.
- File changes go through a GSD workflow.
- Owner rules from memory: never touch the installed Portty; rehearse every real-Mac command in the VM first; reliability first (nobody can fix the office Mac remotely); VM evidence checks must use timed logs because guest clocks step.

## Summary

Use one tiny Go + cgo + Objective-C probe app under `spike/icloud/` with its own App ID. It runs in three roles from one Mach-O (GUI, `daemon` under launchd, CLI via symlink), which is Portty's production shape, so what it proves transfers to Phase 32. Add no dependencies.

Add one gate script, `scripts/verify-launch.sh`, run in `sign-macos` right after "Notarize .app". Its static checks (profile against entitlements, team, expiry, leaf certificate) are deterministic and catch the known failure anywhere. Its launch checks run the signed binary as CLI, symlink, daemon and GUI. A launch check is only evidence if the runner actually enforces AMFI, so the gate must include a canary: a deliberately unauthorized copy that has to be killed. GitHub's hosted macOS runners are widely reported to run with SIP off, so this is the biggest unknown for SIGN-02 and should be settled by the first task (a cheap ad-hoc canary pushed to `build.yml`).

Apple's two pages still disagree on KVS: the class reference says App Store only; the macOS capability table (parsed this session) marks "iCloud key-value storage" and "Keychain sharing" as supported for Developer ID. Only the probe on two Macs decides it.

**Primary recommendation:** Settle runner enforcement first, then gate, then probe; hand the owner the portal steps once, only after the probe and gate are ready to consume the profiles.

## Architectural Responsibility Map

| Capability | Primary Tier | Secondary Tier | Rationale |
|------------|-------------|----------------|-----------|
| Authorizing restricted entitlements | macOS (AMFI) + embedded profile | Apple portal | Enforced at exec, before any Portty code |
| Refusing an unlaunchable release | CI `sign-macos` job | Built-in updater (`CheckStagedApp` runs `--version`) | Updater protects only in-app updates, not a DMG drag |
| KVS write/read/notify | Probe GUI and daemon (user launchd session) | `syncdefaultsd` | Needs a run loop for notifications |
| Synced Keychain item | Probe daemon and CLI (user login context) | iCloud Keychain | Data protection keychain exists only in a user login context |
| Update survival (sessions, TCC) | Tart VM | Real Mac in Phase 32 | Early evidence only here |

## Standard Stack

| Tool | Version found | Purpose |
|------|---------------|---------|
| Go + cgo, one `.m` file | host go 1.27.5; build with `GOTOOLCHAIN=go1.26.11` | Probe |
| Foundation, Security frameworks | macOS SDK (Xcode 27.3) | KVS, SecItem, SecTask |
| `codesign`, `security cms -D`, `plutil`, `xcrun notarytool`/`stapler` | system | Sign, inspect, notarize |
| Tart | 2.43.0 | VM |

**Why Go + cgo instead of Swift or a standalone ObjC tool:** CONTEXT asks for a nested module like `spike/desktop`; Portty is Go with `.m` files, so a Go runtime hosting a Foundation run loop under launchd is exactly the combination Phase 32 needs, and the ObjC is reusable. A Swift probe would prove something Portty will not ship.

**Alternatives considered:** plain `clang` single-file ObjC is slightly smaller but leaves the Go-runtime question open. Not recommended.

## Package Legitimacy Audit

No external packages are installed. Probe `go.mod` has no `require` block.

## Apple Developer portal: owner steps

Sources: enable-capabilities, register-an-App-ID, edit-profiles help pages (read this session). I found no Apple help page for creating a Developer ID profile (two guessed URLs returned "page not found"), so step 4's labels are `[ASSUMED]`; the owner should report any mismatch.

Role: Account Holder or Admin `[CITED]`. All at developer.apple.com/account, "Certificates, Identifiers & Profiles".

1. **Before step 4, Claude tells the owner which certificate to pick.** Extract the leaf certificate from the published v2.1.0 DMG's app (`codesign -d --extract-certificates`) and report its serial and expiry. The CI secret's certificate, the profile's certificate and the gate's check must agree. Do not assume the host keychain identity is the same one.
2. **Real app.** Identifiers, click `app.portty.Portty`, tick **iCloud**, under compatibility choose **"Compatible with Xcode 5"** (the no-CloudKit option), Save, Confirm. Do not press Configure/Edit to add containers. `[CITED: developer.apple.com/help/account/identifiers/enable-app-capabilities]`
3. **Probe.** Identifiers, **+**, App IDs, Continue, type App, Continue. Description "Portty iCloud Probe", **Explicit** Bundle ID `app.portty.iCloudProbe`, tick iCloud with the same compatibility choice, Continue, Register.
4. **Profiles** (twice): Profiles, **+**, under Distribution pick **Developer ID**, Continue, pick the App ID, Continue, pick the certificate from step 1, Continue, name it, Generate, Download (`.provisionprofile`). `[ASSUMED]`
5. Give Claude the two file paths.

Facts:
- **No iCloud container** is needed for key-value only: the store is identified by the entitlement string, and the Xcode 5 option has no CloudKit. `[ASSUMED]`; the probe proves it.
- **Keychain sharing** is not expected to be a portal checkbox; Developer ID profiles normally allow `keychain-access-groups` as `TEAM.*` `[ASSUMED]`. Claude must confirm by decoding each downloaded profile before signing anything.
- **Changing capabilities invalidates profiles** containing that App ID; they must be regenerated `[CITED: same help page]`. So when Apple grants persistent content capture (request T558S9Q5B3), enable it on the App ID, regenerate one profile that holds both, and replace the committed file. Portty uses no profile today, so step 2 breaks nothing.
- Developer ID profiles made after 2017-02-22 last 18 years and are evaluated **at every launch**; an expired one stops the app launching `[CITED: developer.apple.com/help/account/certificates/create-developer-id-certificates]`.

## Entitlements

Literal values (no `$(TeamIdentifierPrefix)`; Xcode is not used). For the probe, replace `app.portty.Portty` with `app.portty.iCloudProbe`.

| Key | Value | Why | Source |
|-----|-------|-----|--------|
| `com.apple.application-identifier` | `S2K7P43927.app.portty.Portty` | macOS App ID entitlement; ties the signature to the profile | `[CITED: TN3125]` |
| `com.apple.developer.team-identifier` | `S2K7P43927` | Present in Apple's profile-bearing examples | `[CITED: TN3125, signing-a-daemon article]` |
| `keychain-access-groups` | array: `S2K7P43927.app.portty.Portty` | Data protection keychain access group | `[CITED: sharing-access-to-keychain-items]` |
| `com.apple.developer.ubiquity-kvstore-identifier` | `S2K7P43927.app.portty.Portty` | KVS store identifier | Key `[CITED]`; value form `[ASSUMED]`, check against the profile allowlist |
| `com.apple.security.network.client` / `.server` | `true` | Existing; unrestricted | `[VERIFIED: build/entitlements.plist]` `<key>com.apple.security.network.client</key> <true/> <key>com.apple.security.network.server</key> <true/>` |

- The profile's `Entitlements` is an **allowlist**; every restricted claim must be in it, wildcards (`TEAM.*`) allowed there but not in the signature `[CITED: TN3125]`.
- **One executable:** entitlements are in the code signature of `Contents/MacOS/Portty`, so GUI, `daemon` and the CLI via symlink all carry them. Nothing differs per mode. The profile sits in the enclosing bundle, which the kernel reaches through the resolved symlink `[ASSUMED]`; a lone copy of the executable outside the bundle is already known to be killed `[VERIFIED: 18-VM-CHECKS.md row P2d]`.
- TN3137: the data protection keychain "is only available in a user login context". A `gui/$UID` LaunchAgent qualifies; a CLI run over SSH likely does not, so owner instructions say "in Terminal on that Mac" `[CITED: TN3137]`.

The team prefix and App ID prefix are assumed equal. Confirm from the downloaded profile.

## Architecture Patterns

### Data flow

```
owner portal -> 2 profiles
   |                         |
   v                         v
spike/icloud/build.sh     VM: real-ID test build (ENTITLEMENTS + PROFILE)
   sign -> notarize -> staple            |
   |                                     v
   v                              v2.1.0 -> in-app update -> sessions? grants?
Mac A: kv-set / kc-set  --iCloud-->  Mac B: daemon.jsonl (every 30 s + notifications)
   |
   v
recorded route for Phase 32

release tag -> build -> sign -> notarize .app -> [verify-launch.sh] -> DMG -> upload -> publish
                                                   | static: profile vs entitlements vs cert vs expiry
                                                   | launch: --version, symlink, daemon, GUI
                                                   | canary: unauthorized copy must die
                                                   fail => nothing uploaded
```

### Recommended structure

```
spike/icloud/              # module portty-spike-icloud, never built by app or release
  go.mod  main.go  probe_darwin.m  build.sh  Info.plist  entitlements.plist
  portty-real.entitlements.plist   # VM-only test of the real ID; Phase 32 moves it to build/
  README.md                        # owner commands, rehearsed verbatim
scripts/verify-launch.sh   # the gate
tests/verify-launch.test.sh
build/Portty.provisionprofile      # NOT build/darwin/ (see Pitfall 3)
```

### Pattern 1: Probe

Identity: bundle ID `app.portty.iCloudProbe`, label `app.portty.iCloudProbe.daemon`, support folder `~/Library/Application Support/PorttyProbe`, command `portty-probe`, app `Portty Probe.app`.

| Invocation | Does |
|------------|------|
| no args (opened from Finder) | app mode: register KVS observer, synchronize, record kv/kc once per 5 s for 60 s, show pass/fail alert or just write `app.jsonl` |
| `daemon` | run loop forever; observer; every 30 s record `kv-get` + `kc-get` to `daemon.jsonl` |
| `install` / `uninstall` | write plist, `launchctl bootstrap` / `bootout` its own label; uninstall also removes its KVS keys and Keychain item and support folder |
| `kv-set <value>`, `kv-get` | KVS with `synchronize`; after set, stay alive about 10 s |
| `kc-set <value>`, `kc-get`, `kc-del` | synchronizable item |
| `status` | print latest line from `app.jsonl` and `daemon.jsonl` |

No IPC: the daemon's evidence is its log file, which is what "the other Mac's launchd daemon can read" needs.

Every output is one JSON line: `ts`, `mode`, `mac` (a label such as `home`/`office` given at install, not the hostname), `bundlePath`, `bundleID`, `launchdLabel` (`XPC_SERVICE_NAME`), `ent_kvstore`, `ent_keychain_groups` (from `SecTaskCopyValueForEntitlement`), `icloudToken` (bool), `syncReturned`, `found`, `value`, `writtenBy`, `changeReason`, `changedKeys`, `osstatus`, `osstatusText`.

The stored value is `"<mac>|<unix time>|<random nonce>"`. It is test data; never a secret (KVS is unencrypted on disk `[CITED: NSUbiquitousKeyValueStore]`).

**KVS from a non-GUI launchd agent:** no Apple statement found either way. Treat as unknown; the daemon mode is the test. If only the app mode receives values, record that; `STACK.md` already puts KVS in the GUI only, so Phase 32 is unaffected.

### Telling failures apart

| Observation | Record as |
|-------------|-----------|
| Process exits 137 before printing | not launchable (signing) |
| `ent_*` empty | not entitled (wrong build) |
| `syncReturned:false` | KVS error; Apple: false e.g. when entitlements are missing `[CITED: synchronize()]` |
| `osstatus -34018` | not entitled (Keychain) `[CITED: errSecMissingEntitlement]` |
| `osstatus -25308` | locked or no UI allowed, not "absent" `[ASSUMED]` |
| `icloudToken:false` | not signed in, or iCloud Drive off. It is the **iCloud Drive** identity `[CITED: ubiquityIdentityToken]`, so record it but do not fail KVS on it alone |
| entitled, no error, value absent after N minutes (KVS: not found; Keychain: `-25300`) | not arrived; write N down |

No public API says whether iCloud Keychain is on. The owner reads System Settings, Apple Account, iCloud on both Macs and reports it; an MDM block on the office Mac is a valid recorded failure.

Controls: a same-Mac write then read proves only the local store (KVS works locally with no account `[CITED]`), so pass requires the **other** Mac to show the writer's nonce. Test both directions. Suggested window: 15 minutes with the app open on the receiver, and check again the next day before calling a route failed.

### Pattern 2: Launch gate `scripts/verify-launch.sh APP`

Inputs: `EXPECTED_VERSION`, `SIGN_IDENTITY` (for the canary), `ENTITLEMENTS` optional. Exit 0/1/2 like `verify-bundle.sh`. Collect all failures, then fail; each message says what would not launch (all three roles share one binary, so say "Portty.app, its background service and the portty command").

**Static (deterministic; the authoritative half):**
1. Read claimed entitlements from the signature (`codesign -d --entitlements - --xml`). Restricted = any key not starting `com.apple.security.`.
2. If any restricted key: `Contents/embedded.provisionprofile` must exist. Phase 27 shipping builds claim none, so no profile is required until Phase 32; if one is embedded anyway, still check it.
3. `security cms -D -i` the profile; require `ProvisionsAllDevices` true, `TeamIdentifier` contains `S2K7P43927`, `ExpirationDate` at least a year out.
4. Every restricted claim is allowed by the profile's `Entitlements` (exact, or trailing `*`; arrays element by element). `com.apple.application-identifier` must equal team + `CFBundleIdentifier` and must be present whenever any restricted key is.
5. Leaf certificate of the signature equals one of `DeveloperCertificates.N`.

**Launch (on a `ditto` copy in a temp dir):**
6. Print `sw_vers` and `csrutil status`.
7. `"$BIN" --version` equals `v$EXPECTED_VERSION` within 30 s; status 137 means killed.
8. Same through `ln -s "$BIN" "$T/portty"`.
9. `HOME=$T "$BIN" daemon &`, poll `/health` on `$T/Library/Application Support/portty/daemon.sock`, check the version, run `HOME=$T "$T/portty" list`, kill that PID only. Only run CLI commands that reach the daemon after `/health` answers, or the CLI may try to kickstart the real LaunchAgent.
10. GUI: `open -n -g --env HOME=$T "$COPY"`, require the process (matched by the copy's full path) still alive after 10 s, then kill only those PIDs.

**Canary:** copy again, add `com.apple.developer.endpoint-security.client` (no profile of ours will ever allow it) to the entitlements, re-sign the main executable with `SIGN_IDENTITY` (`--timestamp=none`), run `--version`, require 137. If it survives, the runner is not enforcing and steps 7 to 10 prove nothing: fail, and say so. The canary copy lives only in the temp dir.

Steps 7 to 10 must not run on this Mac with the real bundle ID (installed Portty is running). Have the script refuse the launch half unless `CI` is set or `VERIFY_LAUNCH_OK=1` (VM use).

**Workflow placement:** new step after "Notarize .app" (`release.yml:239`) and before "Create and sign DMG" (`:252`), so the build keychain still exists for the canary and nothing is uploaded on failure. `[VERIFIED: .github/workflows/release.yml:239,252,310,316]` step names "Notarize .app", "Create and sign DMG", "Cleanup keychain", "Upload signed DMG". Add one assertion in `internal/updater/release_workflow_test.go` that the gate step precedes the upload.

**Profile in shipping builds:** give `sign-bundle.sh` an optional `PROFILE=` that it copies to `Contents/embedded.provisionprofile` before signing (slot at the R-3 comment, `sign-bundle.sh:71`). Test builds set it now; Phase 32 sets it in `release.yml` together with the entitlements. See Open Question 2.

**Fixture tests** (`tests/verify-launch.test.sh`, run by `build.yml` and `release.yml` validate): follow `tests/verify-bundle.test.sh`, which already uses tiny `cc`-built bundles and a fake `codesign` on PATH. Fake `security`/`codesign` outputs for: claim not in profile, no profile, expired, wrong team, wrong certificate, wildcard allowed. For the launch half, a tiny C program that does `raise(SIGKILL)` stands in for an AMFI kill. `plutil -convert json` fails on a whole profile (it has dates and data), so extract sub-keys.

**Local proof with Developer ID (CONTEXT):** sign a tiny throwaway fixture bundle (not Portty) with a claim its profile lacks, run it, expect 137. The full broken Portty is run in the VM only.

### Pattern 3: Tart VM on the external drive

- `export TART_HOME="/Volumes/.../tart"` for every `tart` command; fail if the volume is not mounted (locked decision: no internal fallback).
- Image `ghcr.io/cirruslabs/macos-golden-gate-vanilla:27.3`. Clone per test so it can be reset.
- `~/.local/share/portty-vm-tools/vm.sh` hard-codes `192.168.64.108`; use `tart ip`. `vshot.sh` and `vdeploy.sh` point at a dead scratchpad path. Push an SSH key over `admin/admin` as Phase 17 did.
- **SIP:** the current `vanilla-golden-gate.pkr.hcl` template contains no `csrutil` call; SIP is disabled by a separate `disable-sip.pkr.hcl` `[CITED: github.com/cirruslabs/macos-image-templates]`, and the earlier 27.2 vanilla guest reported SIP enabled `[VERIFIED: 18-VM-CHECKS.md F5b "csrutil status: enabled"]`. Still check `csrutil status` in the new guest first. If disabled: `tart run --recovery <vm>`, open Terminal, `csrutil enable`, reboot.
- The template **does** disable Gatekeeper (`spctl --global-disable`), so no `spctl` "accepted" in the guest is an enforcement result. It does not affect AMFI. `[CITED: same template]`
- Whatever SIP says, run the broken fixture in the VM and require the kill. That is the proof the VM's passes mean something.

### Pattern 4: VM update test (SIGN-01, early SIGN-03)

The published v2.1.0 only talks to GitHub, so drive the built-in updater with a `vmpreview` build of the `v2.1.0` tag, using the Phase 18 rig (`.planning/milestones/v2.0-phases/18-self-installing-updates/rig/p18-rig.sh`: build, sign, dmg, `cmd/fakegh` feed, state).

1. Host: from a worktree at `v2.1.0`, build with tags `wailsassets vmpreview`, `-X main.Version=v2.1.0`; sign with `scripts/sign-bundle.sh` (not the rig's `--deep` sign). Same designated requirement as the release.
2. Host: build the current branch as v2.9.0 (any unused higher number), same tags, `ENTITLEMENTS=` the real-ID test plist, `PROFILE=` the real profile; sign; DMG named `portty-v2.9.0-darwin-universal.dmg`, signed with that identifier; **notarize and staple** (no `~/p18/verify-mode`, so the real chain runs, including the `source=Notarized Developer ID` check in `CheckStagedApp`).
3. VM: install v2.1.0, grant Screen Recording and Accessibility in System Settings, confirm the daemon is under launchd, open two sessions with a tick counter, record PIDs and session IDs.
4. Update by the banner. Record: versions, one daemon under launchd, same session IDs and shell PIDs, ticks continuous (count, not wall clock), `GET /desktop/permissions` on the daemon socket before and after (`[VERIFIED: internal/daemon/desktop_api.go:751-754]` `SR bool \`json:"sr"\``, `AX bool \`json:"ax"\``), no new TCC prompt.
5. Then in the VM: app opens, daemon runs, `portty` via `/usr/local/bin` symlink, all with the new entitlements.

Fidelity limit to record: the "old" app is a rebuild of the v2.1.0 source with a fake feed and fake Tailscale, not the published binary.

### Notarizing locally

`build.sh` takes `MACOS_APPLE_ID`, `MACOS_TEAM_ID`, `MACOS_APP_PASSWORD` and stores a `portty-notarize` profile. The repo's GitHub secrets exist by name (`MACOS_NOTARIZATION_APPLE_ID`, `_PWD`, `_TEAM_ID`) but cannot be read back. Whether a local profile already exists was not checked (Keychain off limits).

Owner runs once in his own terminal, so the app-specific password never appears in chat or argv:

```bash
xcrun notarytool store-credentials portty-notarize --apple-id <your Apple ID> --team-id S2K7P43927
```

It prompts for the password `[VERIFIED: notarytool submit --help]`. After that, scripts use `--keychain-profile portty-notarize`.

## Don't Hand-Roll

| Problem | Don't build | Use instead |
|---------|-------------|-------------|
| Profile parsing | ASN.1/CMS reader | `security cms -D -i` + `plutil -extract` |
| Entitlement dump | Mach-O parsing | `codesign -d --entitlements - --xml` |
| "Am I entitled?" | guessing from errors | `SecTaskCopyValueForEntitlement` |
| VM update feed | new server | `cmd/fakegh` + `vmpreview` |
| Live TCC state | TCC.db reads | daemon `GET /desktop/permissions` |
| Signing order | new signer | `scripts/sign-bundle.sh` (probe signs its own single binary; the script is pinned to `app.portty.Portty`) |

## Common Pitfalls

1. **The external drive is ExFAT, `noowners`** `[VERIFIED: mount]`. No APFS clones, so each `tart clone` is a full copy, and Tart's locks and permissions on ExFAT are untested. The volume is effectively empty (112 MiB used). Options for the owner: reformat as APFS (erases it; his action), or keep it and put an APFS sparsebundle on it (`hdiutil create -type SPARSEBUNDLE -fs APFS`) holding `TART_HOME`. Ask before the 31 GB pull.
2. **A green launch test on a runner that does not enforce.** GitHub's macOS 13+ images have shipped with SIP disabled `[CITED: actions/runner-images#8162]`; third-party projects report it on `macos-26-arm64` too `[ASSUMED]`. This repo's runs use `macos-26-arm64`. SIP off does not necessarily disable AMFI's entitlement check (community sources say that also needs a boot-arg) `[ASSUMED]`. Settle it first: a report-only test that compiles a tiny binary, ad-hoc signs it with `keychain-access-groups`, runs it and prints the exit status and `csrutil status`. It needs no secrets, so it runs in `build.yml` on a branch push.
3. **`build/darwin/*` is git-ignored** except three named files `[VERIFIED: .gitignore]` `build/darwin/*`, `!build/darwin/Info.plist`, `!build/darwin/Info.dev.plist`, `!build/darwin/iconfile.icns`. A profile put there is silently never committed. Use `build/Portty.provisionprofile`.
4. **Unix socket path limit is 104 bytes** (`sun_path[104]`, SDK `sys/un.h`). `$TMPDIR` plus `Library/Application Support/portty/daemon.sock` is over it. The gate's temp HOME must be `mktemp -d /tmp/pg.XXXXXX`.
5. **Wrong certificate in the profile.** A profile lists specific certificates; if it names one other than CI's, the build dies at launch. Gate step 5 plus portal step 1.
6. **Killed with no message.** Shell shows `Killed: 9` / exit 137. Look with `/usr/bin/log show --last 5m --style syslog --predicate 'process == "amfid" OR eventMessage CONTAINS "AMFI"'` (use `/usr/bin/log`; zsh has a `log` builtin). Seen in this repo: `Code=-420`, `load code signature error 4`, `Security policy would not allow process` `[VERIFIED: 18-VM-CHECKS.md P2d]`. For a missing profile expect `Code=-413 "No matching profile found"` `[CITED: Apple forums, via search]`.
7. **Gatekeeper is not AMFI.** Notarization, stapling, `spctl` and `verify-bundle.sh` all pass a build whose profile does not authorize its entitlements.
8. **`plutil` keypaths split on dots.** Use `Entitlements.com\.apple\.application-identifier` (tested).
9. **Office Mac copy.** Deliver the notarized, stapled probe zip by AirDrop or iCloud Drive; move it to `/Applications` in Finder before first launch so it is not translocated, then `install` writes a stable path `[ASSUMED]`.
10. **Deleting a synced item deletes it everywhere** `[CITED: kSecAttrSynchronizable]`. Probe queries must be pinned to its own service and access group, and `uninstall` runs on one Mac only after results are recorded.
11. **Evidence hygiene.** Public repo: no hostnames, emails, or account data in committed evidence. Use `home`/`office` labels.

## Code Examples

```objc
// probe_darwin.m core. Sources: Apple docs for the two APIs.
static NSDictionary *kcQuery(void) {
  return @{ (id)kSecClass: (id)kSecClassGenericPassword,
            (id)kSecAttrService: @"app.portty.iCloudProbe",
            (id)kSecAttrAccount: @"sync-test",
            (id)kSecAttrAccessGroup: @"S2K7P43927.app.portty.iCloudProbe",
            (id)kSecAttrSynchronizable: @YES,
            (id)kSecUseDataProtectionKeychain: @YES };
}
// add: kcQuery + kSecValueData + kSecAttrAccessible: kSecAttrAccessibleAfterFirstUnlock
//      (errSecDuplicateItem -> SecItemUpdate)
// get: kcQuery + kSecReturnData, kSecMatchLimitOne; delete: kcQuery

NSUbiquitousKeyValueStore *s = NSUbiquitousKeyValueStore.defaultStore;
[NSNotificationCenter.defaultCenter addObserverForName:NSUbiquitousKeyValueStoreDidChangeExternallyNotification
    object:s queue:nil usingBlock:^(NSNotification *n) { /* record reason + changed keys */ }];
BOOL ok = [s synchronize];   // register first, then synchronize
```

In daemon and app modes call `runtime.LockOSThread()` in `init` and run `[NSRunLoop.mainRunLoop run]` on the main thread.

## Environment Availability

| Dependency | Available | Note |
|------------|-----------|------|
| Xcode 27.3 (clang, notarytool) | yes | |
| Go | 1.27.5 | build with `GOTOOLCHAIN=go1.26.11` (`go.mod` toolchain) |
| Developer ID identity S2K7P43927 | reported by task | not queried |
| Tart 2.43.0 | yes | no VM, image not pulled |
| External drive | `Extreme Pro`, ExFAT | Pitfall 1 |
| Provisioning profiles | no | owner, blocks probe signing and real-ID VM test |
| Notary credential profile | unknown | owner |
| Host SIP / Gatekeeper | enabled / assessments enabled | |
| Office Mac | owner-operated | |

The gate script, fixtures and runner-enforcement test need none of the owner items and can go first.

## Security Domain

| ASVS category | Applies | Control |
|---------------|---------|---------|
| V2 Authentication, V3 Session | no | |
| V4 Access Control | yes | Keychain access group per app; probe and real app never share one |
| V5 Input Validation | minor | probe bounds the value length; gate treats unparseable tool output as failure |
| V6 Cryptography | yes | none hand-written |
| V14 Configuration | yes | least entitlements; shipping plist unchanged until Phase 32 |

| Threat | STRIDE | Mitigation |
|--------|--------|------------|
| Team ID visible in committed profile | Information disclosure | accepted by owner; no private key in it |
| Canary or probe build published | Tampering | canary stays in temp dir; `spike/` never built by release; upload glob is `portty-*.dmg` |
| Notary password leaks | Information disclosure | interactive prompt only; never argv, chat or files |
| `vmpreview` verify bypass shipped | Elevation | existing `check-brand.sh` and release binary check; keep the tag out of `scripts/` |
| Secrets in probe output | Information disclosure | test nonce only |

## Assumptions Log

| # | Claim | Risk if wrong |
|---|-------|---------------|
| A1 | Developer ID profile creation labels | owner gets stuck; adjust live |
| A2 | No iCloud container needed for KVS only | probe KVS fails; add container or record |
| A3 | Profile allows `keychain-access-groups` as `TEAM.*` without a portal checkbox | decode profile before signing |
| A4 | kvstore value `TEAM.bundleID`, prefix equals team ID | gate/static check against profile catches it |
| A5 | Symlinked CLI finds the bundle's profile | probe and VM test record it |
| A6 | AMFI kills on runners despite SIP off | gate launch half proves nothing; canary detects it |
| A7 | Ad-hoc plus restricted entitlement is killed on a SIP-on Mac | first test is inconclusive; use Developer ID fixture locally |
| A8 | `-25308` means locked/no UI | mislabelled result only |
| A9 | A short-lived CLI's KVS write is still pushed | use daemon/app as the writer if not |
| A10 | macOS GitHub runners can open a GUI app | GUI step flakes; CLI and daemon still cover the same binary |
| A11 | Office Mac translocation/AirDrop behaviour | rehearse in VM |

## Open Questions

1. **Drive.** Confirm `Extreme Pro` replaces `Sandisk-2TB`, and reformat versus sparsebundle. Ask the owner before the image pull.
2. **When is the profile embedded in shipping releases?** CONTEXT says the profile is committed and copied before signing, and also that no entitlement change ships until Phase 32. Recommendation: commit the file and add `PROFILE=` now; `release.yml` sets it in Phase 32. A profile with no matching claim adds an expiry dependency and no function.
3. **What if the canary survives on the runner?** SIGN-02 says the pipeline runs the app before publishing. If the runner cannot enforce, static checks are the only real guard and the run proves only that the binary starts. That is a change to what "gate" means: tell the owner; do not quietly downgrade the canary to a warning.
4. **Exercising the gate step on a real runner.** `release.yml` runs only on tags, and CONTEXT rules out a tag for a broken build. A good-build `-rc` tag (draft, never offered by the updater) would prove the step runs before Phase 32. Optional; ask the owner.

## Sources

**Primary (read this session)**
- developer.apple.com documentation: TN3125, TN3137, "Signing a daemon with a restricted entitlement", `NSUbiquitousKeyValueStore` (class, `synchronize()`, change notification), `kSecAttrSynchronizable`, `kSecUseDataProtectionKeychain`, "Sharing access to keychain items", `errSecMissingEntitlement`, `ubiquityIdentityToken`
- developer.apple.com/help/account: supported-capabilities-macos, enable-app-capabilities, register-an-app-id, edit-download-or-delete-profiles, create-developer-id-certificates
- github.com/cirruslabs/macos-image-templates: `vanilla-golden-gate.pkr.hcl`, `disable-sip.pkr.hcl`
- Repo: `sign-bundle.sh`, `verify-bundle.sh`, `release.yml`, `build.sh`, `entitlements.plist`, `launchd.go`, `process.go`, `socket.go`, `appinstall.go`, `updates_vmpreview.go`, `p18-rig.sh`, `18-VM-CHECKS.md`

**Secondary / tertiary**
- [actions/runner-images#8162](https://github.com/actions/runner-images/issues/8162), [kubetail#2399](https://github.com/kubetail-org/kubetail/issues/2399) (runner SIP)
- [blog.scottjlittle.net KVS](https://blog.scottjlittle.net/2023/05/23/icloud-keyvalue-store.html) (one developer report)
- Web search summaries for AMFI log codes and boot-arg behaviour (forum pages themselves returned bot checks or HTTP 429 and were not read)

Not done: nothing was signed, launched, or run against the Keychain, iCloud or a VM; the research-plan cache and confidence seams were not used (provenance tags only).

## Metadata

- Entitlements and Apple rules: HIGH. Portal labels: LOW. Probe behaviour (KVS from an agent): LOW until run. Gate static half: HIGH; launch half on CI: LOW until the canary runs. VM plan: MEDIUM.
- **Valid until:** about 2027-01-27; recheck the Cirrus template and runner image if later.
