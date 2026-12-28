# Phase 27: Signing and iCloud Spike - Pattern Map

**Mapped:** 2026-12-28
**Files analyzed:** 17
**Analogs found:** 16 / 17

All analog paths below are git-tracked.

## File Classification

| New/Modified File | Role | Data Flow | Closest Analog | Match |
|---|---|---|---|---|
| `spike/icloud/go.mod` | config | - | `spike/desktop/go.mod` | exact |
| `spike/icloud/main.go` | utility (CLI/daemon) | request-response | `spike/desktop/main.go` | role |
| `spike/icloud/probe_darwin.m` (+ cgo header in a `.go`) | service (bridge) | event-driven | `spike/desktop/sys_darwin.m`, `spike/desktop/bridge_darwin.go` | role |
| `spike/icloud/build.sh` | build script | batch | `spike/desktop/bundle/build.sh`, `build.sh` `sign_and_notarize` | exact |
| `spike/icloud/Info.plist` | config | - | `spike/desktop/bundle/Info.plist` | exact |
| `spike/icloud/entitlements.plist`, `portty-real.entitlements.plist` | config | - | `build/entitlements.plist` | role |
| `spike/icloud/.gitignore`, `README.md` | config, docs | - | `spike/desktop/.gitignore`, `spike/desktop/README.md` | exact |
| probe `install`/`uninstall` (in `main.go`) | utility | file-I/O | `internal/daemon/launchd.go` | partial |
| `scripts/verify-launch.sh` | gate script | batch | `scripts/verify-bundle.sh`; `internal/updater/appinstall.go` `CheckStagedApp` | role |
| `tests/verify-launch.test.sh` | test | batch | `tests/verify-bundle.test.sh` | exact |
| `scripts/sign-bundle.sh` (optional `PROFILE`) | build script | file-I/O | itself | exact |
| `.github/workflows/build.yml` | config (CI) | batch | itself, lines 47-51 | exact |
| `.github/workflows/release.yml` | config (CI) | batch | itself, lines 39-42 and 239-250 | exact |
| `internal/updater/release_workflow_test.go` | test | transform | itself | exact |
| `TESTING.md` | docs | - | itself | exact |
| `build/Portty.provisionprofile` | asset (owner download) | - | none | none |
| Phase VM update rig use (no new file unless wrapped) | test harness | batch | `.planning/milestones/v2.0-phases/18-self-installing-updates/rig/p18-rig.sh` | exact |

## Pattern Assignments

### `spike/icloud/` probe

**Module** (`spike/desktop/go.mod` lines 1-3): own `module portty-spike-desktop` and `go` line. Use `portty-spike-icloud`, no `require` block. A nested module is left out of root `go test ./...`.

**Command dispatch** (`spike/desktop/main.go`): `func main() { os.Exit(run(os.Args[1:], os.Stderr)) }`, a `usage` const, a `switch cmd` in `dispatch`, unknown command returns 2. Difference: the desktop spike treats no arguments as help; the probe's no-argument mode is the GUI (RESEARCH table).

**cgo header** (`spike/desktop/bridge_darwin.go` preamble):
```go
/*
#include <stdlib.h>
#cgo darwin CFLAGS: -x objective-c -fobjc-arc -mmacosx-version-min=14.0
#cgo darwin LDFLAGS: -framework Foundation -framework Security
...C prototypes...
*/
import "C"
```
`spike/desktop/hostrun.go:38` shows `runtime.LockOSThread()` before the Cocoa loop.

**ObjC to Go results** (`spike/desktop/sys_darwin.m`): one C function per capability, returning JSON that Go copies at once:
```objc
static const char *jsonC(id obj, NSData *__strong *slot) {
	NSError *e = nil;
	NSData *d = [NSJSONSerialization dataWithJSONObject:obj options:NSJSONWritingSortedKeys error:&e];
	...
	NSMutableData *m = [d mutableCopy];
	[m appendBytes:"" length:1];
	*slot = m;
	return (const char *)m.bytes;
}
```
The KVS and SecItem calls themselves have no repo analog; use the RESEARCH code example.

**LaunchAgent install** (`internal/daemon/launchd.go`): `RenderAgentPlist` (XML-escaped exe, `ProgramArguments` = exe + `daemon`, `RunAtLoad`, no log paths); domain `"gui/" + strconv.Itoa(os.Getuid())`; `launchctl bootstrap <domain> <plist>` and `bootout <domain>/<label>`; `unsafeExe` refuses `/Volumes/` and `/AppTranslocation/`. `AgentControl("install")` resolves `filepath.EvalSymlinks(exe)` before writing the plist. Copy these ideas, with label `app.portty.iCloudProbe.daemon`; do not import the package.

**build.sh** (`spike/desktop/bundle/build.sh`):
```bash
set -euo pipefail
TEAM=S2K7P43927
ID="${SPIKE_SIGN_ID:-Developer ID Application: Ken Scott ($TEAM)}"
# refuses "-" (ad-hoc) and any other team with exit 2
GOTOOLCHAIN=local CGO_ENABLED=1 GOARCH=arm64 go -C "$SPIKE_DIR" build -o build/spike .
rm -rf "$APP"; mkdir -p "$APP/Contents/MacOS"
cp "$HERE/Info.plist" "$APP/Contents/Info.plist"
codesign --force --options runtime --timestamp --entitlements "$HERE/entitlements.plist" --sign "$ID" "$APP"
codesign --verify --strict --verbose=2 "$APP"
```
Changes: use `GOTOOLCHAIN=go1.26.11`; copy the profile to `Contents/embedded.provisionprofile` before `codesign`. Do not call `scripts/sign-bundle.sh` (pinned to `app.portty.Portty`).

**Notarize** (`build.sh` lines 144-165, `release.yml` 241-249): `ditto -c -k --keepParent` zip, `notarytool submit --keychain-profile portty-notarize --wait`, `stapler staple`. The probe should assume the owner-stored profile and not run `store-credentials` with a password in argv. Re-zip after stapling for delivery.

**Plists:** `Info.plist` as `spike/desktop/bundle/Info.plist` (set `LSMinimumSystemVersion` 14.0; `LSUIElement` true is optional). Entitlements: the two `network.*` keys of `build/entitlements.plist` plus the four restricted keys from RESEARCH.

**README** (`spike/desktop/README.md`): title, `Status:` line, "Never part of the app", Layout table, Rebuild block. `.gitignore`: `/build/`.

### `scripts/verify-launch.sh`

**Analog:** `scripts/verify-bundle.sh`

**Header, pins, usage** (lines 1-45): header comment with usage, needed tools and `Exit: 0 ok, 1 gate failed, 2 usage`.
```bash
set -uo pipefail
TEAM_ID="S2K7P43927" # equals updater.TeamID
usage() { echo "Usage: ..." >&2; exit 2; }
APP="${1%/}"
[[ -d "$APP" ]] || usage
```
**Collect all failures** (lines 47-51, 138-141):
```bash
FAILED=0
fail() { echo "FAIL: $1"; FAILED=1; }
...
if [[ $FAILED -ne 0 ]]; then exit 1; fi
echo "OK: ..."
```
**Plist and signature reads** (lines 55, 124): `plutil -extract KEY raw -o - "$PLIST" 2>/dev/null`; `codesign -d --entitlements - --xml "$APP"`.

**Fail closed** (lines 116-123): a missing tool fails the gate, never compares two empty strings. Apply the same to `security cms -D` and `plutil` failures.

**Launch check** (`internal/updater/appinstall.go` lines 234-239): `--version` under a timeout, output exactly `v`+version. macOS ships no `timeout` command, so the script needs its own background-and-kill watchdog. Daemon health is `GET /health` (`internal/daemon/api.go:233`) over `daemon.sock`.

### `scripts/sign-bundle.sh` (optional `PROFILE=`)

Follow the existing `ENTITLEMENTS` handling:
```bash
ENTITLEMENTS="${ENTITLEMENTS:-$ROOT/build/entitlements.plist}"
if [[ ! -f "$ENTITLEMENTS" ]]; then
  echo "ERROR: entitlements file not found: $ENTITLEMENTS" >&2
  exit 1
fi
```
Unlike it, `PROFILE` has no default. If set and missing, exit 1. Copy it after every "nothing signed" refusal and before the nested-signing loop, at the `# R-3:` comment; reword that comment. Update the Usage line in the header and in the `echo`. The header of `tests/verify-bundle.test.sh`'s sign section asserts exactly four `codesign` calls; a `cp` does not change that. Add PROFILE cases there, in the style of the `noident`/`wrongid` cases (assert exit code and empty codesign log).

The real-ID VM build must pass the same `ENTITLEMENTS=` to `verify-bundle.sh --signed`, which compares for equality.

### `tests/verify-launch.test.sh`

**Analog:** `tests/verify-bundle.test.sh`. Copy:
- Preamble: `set -uo pipefail`, `SCRIPT_DIR`, `GATE=`, `PASS/FAIL` counters, `WORK="$(mktemp -d)"` with `trap 'rm -rf "$WORK"' EXIT`, header line `# Run: bash tests/...`.
- `build_macho`, `write_plist`, `make_app` (fixtures compiled with `cc` from a file).
- `expect NAME WANT_EXIT WANT_TEXT CMD...`.
- `fake_case NAME WANT_TAG VAR=value...`: fake tools written to `$WORK/bin` with heredocs, driven by `FAKE_*` variables, logging to `FAKE_LOG`; passes only when every `FAIL:` line carries the wanted tag.
- Footer: `Results: N passed, M failed`, exit 1 if any failed.

Add a fake `security` next to the fake `codesign`. The fake `codesign` must also answer `--extract-certificates` and the canary's `--force`. Launch-half fixtures need `VERIFY_LAUNCH_OK=1` or `CI`; CI sets `CI`, so the "refuses on a host" case must unset it (`env -u CI`).

Gate temp HOME must be `mktemp -d /tmp/pg.XXXXXX` (socket path limit, RESEARCH pitfall 4).

### CI wiring (where shell tests run)

`.github/workflows/build.yml` lines 47-51, job `build`:
```yaml
      - name: Run build script tests
        run: bash tests/build-script.test.sh

      - name: Run bundle gate tests (REL-01)
        run: bash tests/verify-bundle.test.sh
```
`.github/workflows/release.yml` lines 39-42, job `validate`:
```yaml
      # A v* tag may point at a commit build.yml never checked; the gates are only trustworthy if
      # their fixture tests pass.
      - name: Run bundle gate tests (REL-01)
        run: bash tests/verify-bundle.test.sh
```
Add the new test as a step in both places. New steps leave the matrix unchanged, so branch protection is untouched. `e2e.yml` runs no shell tests. The runner-enforcement canary test (needs no secrets) goes in the same `build` job.

**Gate step** goes between `release.yml` "Notarize .app" (lines 239-250) and "Create and sign DMG" (252), in job `sign-macos`:
```yaml
      - name: <gate name>
        run: |
          EXPECTED_VERSION="${GITHUB_REF_NAME#v}" SIGN_IDENTITY="$MACOS_CERTIFICATE_NAME" \
            bash scripts/verify-launch.sh build/bin/Portty.app
```
`main.Version` is the full tag (line 125), so `${GITHUB_REF_NAME#v}` keeps any `-rc` suffix. The bundle plist version drops the suffix (line 114).

### `internal/updater/release_workflow_test.go`

Use the existing helpers `readWorkflow`, `job`, `step`, `before`. Pattern (from `TestReleaseWorkflow_InsideOutSigning`):
```go
if !strings.Contains(job(t, wf, "validate"), "run: bash tests/verify-bundle.test.sh") {
	t.Error("the validate job does not run tests/verify-bundle.test.sh")
}
j := job(t, wf, "sign-macos")
if !before(j, "- name: Notarize .app\n", "- name: Create and sign DMG\n") { ... }
```
Assert: Notarize, then gate, then Create DMG and "Upload signed DMG"; the gate step runs `scripts/verify-launch.sh`; `validate` and `build.yml` run the new test (see `TestBuildWorkflow_Arm64MinOS14`). `step` matches `- name: X\n` exactly.

### `TESTING.md`

- Section 2, line 31: build-script row `**2**` becomes `**3**`, add the file to Location list and run command; line 32 Total `**453**` becomes `**454**`; add a `> Note: Portty Phase 27 ...` above the Phase 25 note (line 36). Spike tests are excluded from counts. Go file count is unchanged when only `release_workflow_test.go` is edited.
- "CI Workflow Mapping" (line 341): mention the new test and the gate step.
- Section 4 rows, format `| REQ | path | Suite Group | Notes |` (see line 534 onward): `| SIGN-02 | tests/verify-launch.test.sh | build-script | ... |` and `| SIGN-02 | internal/updater/release_workflow_test.go | Go | ... |`.
- Section 5: new `### Category BQ — Signing and iCloud Spike (Phase 27: SIGN-01, SIGN-02)` after Category BP, items from **M-245**, in the M-243/M-244 shape (numbered steps, `PASS when`, `_Last run:_`, `_Why not automatable:_`). Release-run items can follow M-172 (line 2362).
- Run `bash tests/check-traceability-paths.sh`.

### `build/Portty.provisionprofile`

No analog. Not under `build/darwin/` (git-ignored by `build/darwin/*`). `build/entitlements.plist` stays unchanged, and `tests/verify-bundle.test.sh` pins its exact content.

## Phase 18 rig: building and serving update DMGs

`.planning/milestones/v2.0-phases/18-self-installing-updates/rig/p18-rig.sh` (tracked, also present at tag `v2.1.0`), with `cmd/fakegh/main.go`.

| Verb | What it does |
|---|---|
| `build VERSION OUTDIR` | refuses if `wails.json` or `frontend/src/wailsjs` is dirty; stamps `productVersion`; `GOTOOLCHAIN=go1.26.11 wails build -platform darwin/arm64 -tags "wailsassets vmpreview" -ldflags "-X main.Version=v$ver"`; copies the app to OUTDIR; restores both paths. Builds the repo that holds the script (`git -C "$HERE"`) |
| `sign APP_DIR` | only under `$P18_SCRATCH`; signs with `codesign --deep`. **Do not reuse**; use `scripts/sign-bundle.sh` |
| `deploy-n APP` | VM: wipes Portty and update leftovers, untars the app into `/Applications` |
| `dmg APP VERSION` | VM: `hdiutil create` of `~/p18/portty-v$ver-darwin-universal.dmg`, **unsigned and not notarized** |
| `feed VERSION` | builds `./cmd/fakegh` into scratch, copies it to the VM, runs `fakegh -scenario newer -version V -dmg <that path>` on `127.0.0.1:8788` |
| `state [ROW]`, `quit-gui`, `clean` | evidence capture and teardown |

Consequences for this phase:
- For the notarized new build, make the DMG on the host like `release.yml` lines 262-286 (`hdiutil create`, `codesign --identifier portty-v<ver>-darwin-universal`, `notarytool submit`, `stapler staple`), copy it to the VM path above, then use `feed`. Skip the `dmg` verb.
- `state ROW` writes into the v2.0 milestone's `evidence/` folder. Run `state` without ROW and save output into the Phase 27 directory.
- `vm()` goes through `~/.local/share/portty-vm-tools/vm.sh` (override with `P18_VM_SH`), which has a hard-coded IP.

## Shared Patterns

- **Team and identity pins:** `S2K7P43927` literal in `scripts/verify-bundle.sh:20`, `release.yml`, `spike/desktop/bundle/build.sh`; `release_workflow_test.go` pins script constants against `updater.TeamID`. The designated requirement string must not change.
- **Shell conventions:** header comment with usage and exit codes; `set -euo pipefail` for build/sign scripts, `set -uo pipefail` for gates and tests; exit 2 for usage.
- **Brand gate** (`tests/check-brand.sh`, runs over all tracked files): no `/Users/<name>/` paths (spike README, evidence), no real 100.64/10 addresses in `.planning/` or `TESTING.md`, no mention of the macOS package manager, and no `vm*` build tags in `scripts/`, `build.sh` or `.github`.

## No Analog Found

| File | Role | Reason |
|---|---|---|
| `build/Portty.provisionprofile` | asset | first provisioning profile in the repo; owner downloads it |

Also without a repo analog, inside mapped files: KVS and synchronizable Keychain calls, profile decoding (`security cms -D`), and the AMFI canary. Use RESEARCH.md.

## Metadata

**Search scope:** `spike/`, `scripts/`, `tests/`, `.github/workflows/`, `build/`, `internal/updater/`, `internal/daemon/launchd.go`, `cmd/fakegh/`, `TESTING.md`, Phase 18 rig
