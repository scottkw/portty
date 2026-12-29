# Phase 27: results (SIGN-01, SIGN-02)

## Rules

- The only Mac labels are `home` and `office`. No account names, e-mail addresses, host names or home paths.
- A nonce of this Mac that the other Mac echoes back inside a named window is conclusive for PASS, even from one window. The echo may be read from either Mac's `status` output.
- A value that is absent is never conclusive from one window: FAIL needs a 15 minute window and a recheck at least 18 hours later.
- A one-way arrival, a same-Mac read or a stale nonce is never a pass.
- Nothing from the VM, and no Mac's read of its own value, counts as sync.

## Setup facts

| Fact | Result | When (UTC) | Evidence | Notes |
|------|--------|------------|----------|-------|
| Release certificate serial | 2E47997D90B13B39 | 2026-12-28 | `codesign -d --extract-certificates` of the installed Portty 2.1.0 (`spctl`: Notarized Developer ID), read with `openssl` | Developer ID Application, team S2K7P43927. This is the one to pick in the portal |
| Release certificate expiry | 2027-02-01T22:12:15Z | 2026-12-28 | same | **35 days from 2026-12-28.** See "Certificate expiry" below |
| Same certificate as this Mac's signing identity | yes | 2026-12-28 | `security find-identity -v -p codesigning`, compared by fingerprint | The only Developer ID Application identity of the team on this Mac. Both profiles name the same certificate |
| New certificate (both profiles name this one) | serial 725F2CF0618EC1576EEE573C31271BF0, issuer Developer ID G2, valid 2026-12-28 to 2028-01-27T18:46:44Z | 2026-12-28 | `security find-certificate` read with `openssl`; listed as a valid signing identity on this Mac | Replaces the row above for all signing in this phase; the old one stays installed and is not revoked |
| Notary login `portty-notarize` present | no | 2026-12-28 | `xcrun notarytool history --keychain-profile portty-notarize`, exit 69, output discarded | 27-03 asks the owner for the one-time `store-credentials` command |
| Notary login since 19:30 | yes, stored by the owner | 2026-12-28 | `notarytool history` exit 0, output discarded | |
| Probe notarized | Accepted, source=Notarized Developer ID; launches here with both entitlements | 2026-12-28 | evidence/probe-build.log | Answers research A3 to A5 for the probe ID |
| Owner on pushing | "Push the branch" | 2026-12-28 | asked for now and later updates during Phase 27 | |
| Probe profile (27-03) | "Portty Probe Developer ID", expires 2044-12-23, names the new certificate | 2026-12-28 | `security cms -D` | Allows app ID S2K7P43927.app.portty.iCloudProbe, key-value and Keychain groups S2K7P43927.*; all devices; kept out of git |
| Portty profile (27-03) | "Portty Developer ID", expires 2044-12-23, names the new certificate | 2026-12-28 | `security cms -D` | Allows app ID S2K7P43927.app.portty.Portty, same groups; all devices; build/Portty.provisionprofile |

### Certificate expiry

Signing anything new after 2027-02-01 needs a new Developer ID Application certificate, a new profile that lists it (both App IDs), and new certificate secrets for `release.yml`. Apps already signed with a secure timestamp are expected to keep launching. Not checked: whether a profile created with the expiring certificate still gets an expiry a year or more out (the launch gate requires that), and whether the CI secret holds this same certificate. The owner may prefer to make the new certificate before creating the profiles in 27-03.

## Runner (launch gate on GitHub)

| Check | Result | When (UTC) | Evidence | Notes |
|-------|--------|------------|----------|-------|
| Canary exit | 0, it survived | 2026-12-28 19:52 | evidence/runner-launch-gate.log | The runner ran an app macOS should kill; the gate failed the build for exactly this |
| `csrutil status` line | System Integrity Protection status: disabled. | 2026-12-28 19:52 | evidence/runner-launch-gate.log | macOS 26.7.3 |
| Launch: command `--version` | started, no failure line | 2026-12-28 19:52 | evidence/runner-launch-gate.log | Proves that it starts, not that macOS accepts its entitlements |
| Launch: symlink | started, no failure line | 2026-12-28 19:52 | evidence/runner-launch-gate.log | Proves that it starts, not that macOS accepts its entitlements |
| Launch: daemon | started, no failure line | 2026-12-28 19:52 | evidence/runner-launch-gate.log | Proves that it starts, not that macOS accepts its entitlements |
| Launch: app | started, no failure line | 2026-12-28 19:52 | evidence/runner-launch-gate.log | Proves that it starts, not that macOS accepts its entitlements |
| Build with the decision applied | green, Build run 52387218834 (8b3527ad), second try | 2026-12-28 22:11 | evidence/runner-launch-gate.log | canary: exit=0 is reported, app, daemon, command and symlink start; first try found no free machine |
| Owner's decision, if one was needed | "GitHub + VM check (Recommended)" | 2026-12-28 | the main session's question card, relayed to the executor | The plan's static-guard option: keep building on GitHub, where the file checks block a wrong profile; before each final release Claude also opens the release candidate in the virtual Mac, where macOS protection is on; this needs the external drive for each release |

**SIGN-02 (2026-12-29).** Proven by fixtures, a GitHub runner build and full signed builds in a VM. GitHub's Macs don't enforce entitlements, so there only the static checks block a wrong profile; the owner chose "GitHub + VM check". Not yet proven: the gate step in `release.yml` has not run on a tag; its first tag run is M-248, before v3.0.0 is published.

## Launch with the new entitlements

| Build and role | Result | When (UTC) | Evidence | Notes |
|----------------|--------|------------|----------|-------|
| Probe on home: app | PASS | 2026-12-28 22:03 | evidence/home-launch.log | Launched from /Applications, both entitlements present, `icloudToken` true, key-value synchronize true, Keychain own write accepted (read of the office item: -25300, not there yet) |
| Probe on home: daemon | PASS | 2026-12-28 22:03 | evidence/home-launch.log | launchd label `app.portty.iCloudProbe.daemon`, state running, both entitlements present, `icloudToken` true, synchronize true, Keychain as the app |
| Probe on home: command through the symlink | PASS | 2026-12-28 22:03 | evidence/home-launch.log | `status` ran; both entitlements present |
| Probe on office: app | PASS | 2026-12-29 13:47 | evidence/sync-window.log | Second build, for macOS 14 and newer. Launched from /Applications, both entitlements, `icloudToken` true, reads and writes both stores |
| Probe on office: daemon | PASS | 2026-12-29 13:47 | evidence/sync-window.log | launchd label `app.portty.iCloudProbe.daemon`, both entitlements, `icloudToken` true |
| Probe on office: command through the symlink | PASS | 2026-12-29 13:47 | evidence/sync-window.log | `status` ran in the Terminal app and printed both entitlements |
| Real App ID in the VM: app | PASS | 2026-12-28 21:11 | evidence/vm-launch-gate.log | Process still alive 10 s after `open`; canary exit 137 in the same run |
| Real App ID in the VM: daemon | PASS | 2026-12-28 21:11 | evidence/vm-launch-gate.log | `/health` answered v2.9.0 and `portty list` worked |
| Real App ID in the VM: command through the symlink | PASS | 2026-12-28 21:11 | evidence/vm-launch-gate.log | `--version` printed v2.9.0, also without the symlink |

**A wrong-App-ID profile is not killed by macOS (finding, 2026-12-28).** The same build signed with the probe's profile was refused by the static checks (exit 1), but in the VM (macOS 27.3, SIP enabled, canary killed in the same run) its command, symlink, daemon and app all ran. The guest log shows `taskgated-helper` disallowing `com.apple.application-identifier` and `amfid` calling it a "Soft-restriction provisioning profile validation failure". So for this mismatch only the static checks stop a release, on GitHub and on a Mac with SIP on. Plan 27-04 Task 2 expected exit 137 here and is amended. Follow-up the same day, with Gatekeeper off and on: macOS does kill (exit 137) the new entitlements with no embedded profile, and Portty's profile with an entitlement it does not grant (endpoint-security); both also fail the static checks. Not tried: whether iCloud or Keychain access works in the mismatched build; a profile of another team.

The `portty` command of success criterion 1 is proven on the two real Macs by `portty-probe` (CONTEXT, Test build identity: the real App ID never runs there with new entitlements) and as the real `portty` in the VM.

**VM rehearsal of the office Mac steps (2026-12-28, evidence/vm-probe-rehearsal.log).** It proves install, launch and the commands of the probe only, on a Mac without an Apple Account. It says nothing about sync, which needs the two real Macs, and nothing about delivery by iCloud Drive.

## Sync

Allowed words per direction: PENDING, ARRIVED, OPEN, NOT ARRIVED, NOT PROVEN. Before the recheck of 27-06 an absent value is always OPEN, never NOT ARRIVED. Per pair: PENDING, PASS, OPEN, FAIL, NOT PROVEN.

| Pair | home to office | office to home | Pair result | Window start and end (UTC) | Minutes to arrive | Evidence |
|------|----------------|----------------|-------------|----------------------------|-------------------|----------|
| kv-app | ARRIVED | ARRIVED | PASS | 2026-12-29 13:31 to 13:47 | under 3 | evidence/sync-window.log, echoed nonces 4229dfe2bd825d2b on home, 005ce299179ff183 on office |
| kv-daemon | ARRIVED | ARRIVED | PASS | 2026-12-29 13:31 to 13:47 | 3 | evidence/sync-window.log, echoed nonces a337a92abd2ef9e9 on home, cd659f24dad15ec1 on office |
| kc-app | ARRIVED | ARRIVED | PASS | 2026-12-29 13:31 to 13:47 | 1 | evidence/sync-window.log, echoed nonces 1e283d6b49fddb76 on home, 6b146bf1b0d29d45 on office |
| kc-daemon | ARRIVED | ARRIVED | PASS | 2026-12-29 13:31 to 13:47 | under 1 | evidence/sync-window.log, echoed nonces 134eb885fb72dae2 on home, ef865b1b41547710 on office |

### Route tables

"Both" means both directions of that pair arrived, shown by an echoed nonce. "One way" means only that direction arrived. Every cell is one of the 16 states a route can be in.

**Key-value route** (the app pair decides, because Portty's key-value store will live in the app):

| app pair \ daemon pair | both | home to office only | office to home only | none |
|---|---|---|---|---|
| both | PASS | PASS | PASS | PASS |
| home to office only | FAIL | FAIL | FAIL | FAIL |
| office to home only | FAIL | FAIL | FAIL | FAIL |
| none | FAIL | FAIL | FAIL | FAIL |

**Keychain route** (the daemon pair decides, because success criterion 2 asks for the other Mac's launchd daemon):

| daemon pair \ app pair | both | home to office only | office to home only | none |
|---|---|---|---|---|
| both | PASS | PASS | PASS | PASS |
| home to office only | FAIL | FAIL | FAIL | FAIL |
| office to home only | FAIL | FAIL | FAIL | FAIL |
| none | FAIL | FAIL | FAIL | FAIL |

FAIL in both tables is written only after the recheck; until then the pair is OPEN. The state of the pair that does not decide goes into the notes: Phase 32 must know, for example, that the daemon gets no key-value data.

**Route line:**

| Key-value route | Keychain route | Route for Phase 32 | Credentials (SYNC-03) |
|---|---|---|---|
| PASS | PASS | iCloud key-value | synced Keychain items |
| PASS | FAIL | iCloud key-value | not possible by this route, owner decides when Phase 32 is planned |
| FAIL | PASS | synced Keychain items | synced Keychain items |
| FAIL | FAIL | none, owner decision | not possible by this route, owner decides when Phase 32 is planned |

## VM update from v2.1.0 to the test build

| Item | Result | When (UTC) | Evidence | Notes |
|------|--------|------------|----------|-------|
| Live session survives | PASS | 2026-12-28 22:20 | evidence/vm-update.log | Early evidence for SIGN-03. Same two session IDs and shell pids, no missing tick; the daemon handed both to the new version under launchd; `portty` through `/usr/local/bin` printed v2.9.0 |
| Screen Recording grant survives | PASS | 2026-12-28 22:53 | evidence/vm-update.log | Early evidence for SIGN-03. `sr` true before and after with no new grant; a Test Capture from the new daemon returned the guest's real screen. The window-picker dialog was allowed before the update |
| Accessibility grant survives | PASS | 2026-12-28 22:53 | evidence/vm-update.log | Early evidence for SIGN-03. `ax` true before and after with no new grant, read from the flag only (no input injected). On macOS 27.3 the grant is made under "System & App Protection Override" |
| No new permission prompt | PASS | 2026-12-28 22:53 | evidence/vm-update.log | Early evidence for SIGN-03, with both permissions granted; also none in an earlier run with neither |

Limits of these rows: the old app is a rebuild of the v2.1.0 source, not the published file; the update feed and Tailscale are fake; one virtual Mac on macOS 27.3. The update goes from the old certificate to the new G2 one, as the real v3.0 update will. SIGN-03 closes in Phase 32.

## Route

Recheck: not needed

Key-value route: PASS

Keychain route: PASS

Route for Phase 32: iCloud key-value

Credentials (SYNC-03): synced Keychain items

Remarks for Phase 32:
- The daemon gets key-value data too, not only the app.
- After the office probe started, everything was there within about 3 minutes, the Keychain items first. That is one start on one day with both Macs awake; nothing here says how long it takes after a day apart.
- The change notification was seen on home for key-value data (`changedKeys` named the office keys). The office record shows none.
- Not tested: a value changed on both Macs at once, deletion on one Mac, iCloud Drive or Passwords turned off, a Mac that wakes after a long sleep, the real App ID.
- Whether iCloud Drive and Passwords were on was not asked again: both stores synced. The office Mac runs macOS 27.2, home 27.3.1.
- **Found on the way:** the first probe copy had this Mac's macOS as its minimum, because its build set none, and the office Mac refused it. Portty's own builds set 14.0 and check it (REL-01).

## Resume

Done. Nothing waits on the owner but the removal of the probe from the office Mac (`uninstall`, close the window, Trash).

## Carried to Phase 32

- `release.yml` passes `PROFILE=build/Portty.provisionprofile` and `build/entitlements.plist` gains the four keys, in one change.
- When Apple grants request T558S9Q5B3, enable it on the App ID, regenerate the one profile and replace the file.
- M-248: the launch gate step of `release.yml` has not run on a tag; its first tag run comes before v3.0.0 is published.
- The GitHub secrets `MACOS_CERTIFICATE` and `MACOS_CERTIFICATE_PWD` most likely still hold the old certificate (they are older than the new one; it expires 2027-02-01). The profile names the new one, so the gate will refuse the build until the owner replaces both. Before the first v3.0 test release; the steps are tested first.
- The strict VM gate (M-245) is a step by hand: nothing in `release.yml` waits for it, and a final tag publishes at once. So: no final tag before M-245 has passed on the release candidate.
- `internal/updater/release_workflow_test.go` pins where the gate step sits, but an added `if:` or `|| true` on it would still pass. Pin that too when `release.yml` changes for the profile.
