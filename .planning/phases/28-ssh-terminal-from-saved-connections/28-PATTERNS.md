# Phase 28: SSH Terminal from Saved Connections - Pattern Map

**Mapped:** 2026-12-28
**Files analyzed:** 22 new or modified (Go, React, tests, docs)
**Analogs found:** 20 / 22

Line numbers below were checked against the working tree on branch `gsd/v3.0-ssh-sftp`. Corrections to RESEARCH.md are marked **(corrected)**.

## File Classification

| New/Modified File | Role | Data Flow | Closest Analog | Match Quality |
|-------------------|------|-----------|----------------|---------------|
| `cmd_ssh_run.go` (new) | CLI subcommand (supervisor) | process/PTY | `cmd_install_update.go` + `main.go:246` | role-match |
| `cmd_ssh_run_test.go` (new) | test | request-response | `cmd_install_update_test.go` | exact |
| `internal/sshconn/catalog.go` (new) | store (atomic JSON file) | CRUD, file-I/O | `internal/desktop/config.go:100-126` | role-match |
| `internal/sshconn/validate.go` (new) | utility (validation) | transform | `internal/daemon/types.go` + `NewSessionModal.tsx` rules | role-match |
| `internal/sshconn/alias.go` (new) | utility (config parser) | file-I/O, batch | none (no ssh-config parser in repo) | no analog |
| `internal/daemon/ssh.go` (new) | service (session create, lockdown) | request-response | `internal/daemon/engine.go` `CreateSession` path (`:198-252`) | role-match |
| `internal/daemon/api.go` (modify) | route | request-response | `api.go:235` `POST /sessions`, `handleCreateSession` | exact |
| `internal/daemon/client.go` (modify) | client method | request-response | `client.go:720-723` `OpenRemotePort` | exact |
| `internal/daemon/types.go` (modify) | types | — | `types.go:64` `APIVersion`, `SessionInfo` `:4-16` | exact |
| `internal/daemon/engine.go` (modify) | engine | event-driven | `engine.go:179`, `:198`, `:229`, `:252` | exact |
| `internal/daemon/handoff.go` (modify) | handoff gob | transform | `handoff.go:203-208` `hsSession` | exact |
| `internal/daemon/client_test.go` (modify) | test | request-response | `client_test.go:50` | exact |
| `internal/relay/hub.go` (modify) | hub, lockdown flag | streaming | `hub.go:1762-1765`, `:1825-1827`, `manager.go:27-38` | exact |
| `internal/relay/oscabsorb.go` (modify) | input filter | streaming | `oscabsorb.go:30`, `:66` `Filter` | exact |
| `internal/relay/fuzz_test.go` (modify) | fuzz test | transform | `fuzz_test.go:43` `FuzzInputAbsorberFilter` | exact |
| `app.go` (modify) | Wails binding | request-response | `app.go:1067` `CreateSession`, `app.go:1805` `OpenRemotePort` | exact |
| `frontend/src/wailsjs/go/main/App.d.ts`, `App.js`, `models.ts` (modify, plus `wailsjs/wailsjs/` copy) | generated stubs | — | existing entries for `OpenRemotePort`, `SessionInfo` | exact |
| `frontend/src/components/ConnectionSheet.tsx` (new) | sheet component | CRUD | `RegenerateKeyModal.tsx`, `NewSessionModal.tsx` | exact |
| `frontend/src/components/Sidebar.tsx` (modify) | component | — | `Sidebar.tsx` This Mac and Other Macs groups | exact |
| `frontend/src/components/SharePopover.tsx` (modify) | component | — | itself (`Share this session` row) | exact |
| `frontend/src/components/TerminalPanel.tsx` (modify) | component, viewer gates | streaming | `TerminalPanel.tsx:521`, `:950`, `~1005` | exact |
| `frontend/src/components/__tests__/ConnectionSheet.test.tsx` (new) | test | — | `RegenerateKeyModal.test.tsx`, `NewSessionModal.test.tsx` | exact |
| `frontend/src/components/__tests__/Sidebar.connections.test.tsx` (new, or extend `Sidebar.test.tsx`) | test | — | `Sidebar.test.tsx` | exact |
| `TESTING.md` (modify) | docs / manifest | — | Section 2, Section 4, Section 5 (`M-245+`) | exact |
| `build/darwin/Info.plist` (modify) | config | — | `:71-72` `NSLocalNetworkUsageDescription` | exact |

## Pattern Assignments

### `cmd_ssh_run.go` (CLI subcommand, process/PTY)

**Analog:** `cmd_install_update.go`, routed from `main.go`.

**Routing** (`main.go:246-248`, verified):
```go
if cmd == installUpdateCmd { // internal: no daemon flags, no daemon ensure, no usage entry
    os.Exit(runInstallUpdateFunc(args[1:]))
}
```
Add `sshRunCmd = "ssh-run"` beside it, before the daemon is ensured. Also keep it out of the usage text, as `cmd_install_update_test.go:28` checks for `installUpdateCmd` in usage.

**Test seam that refuses under `go test`** (`cmd_install_update.go:89-91`, verified):
```go
func openApp(ctx context.Context, app string, env ...string) error {
	if testing.Testing() {
		return errors.New("refusing to open an app from a test binary")
	}
```
Copy this for any real `/usr/bin/ssh`, `launchctl` or `/usr/bin/open` call that the supervisor makes. For `launchctl getenv SSH_AUTH_SOCK`, follow `internal/daemon/launchd.go:60` (`var runLaunchctl = defaultLaunchctl`) so tests swap it.

**Supervisor core** (from RESEARCH.md, prototype run; use `Notify`, never `Ignore`):
```go
signal.Notify(sigs, syscall.SIGINT, syscall.SIGQUIT)
signal.Notify(stop, syscall.SIGHUP, syscall.SIGTERM)
cmd := exec.Command("/usr/bin/ssh", args...)   // no Setpgid
cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
```

### `cmd_ssh_run_test.go` (test)

**Analog:** `cmd_install_update_test.go:28-34` (`launchMode` and usage checks). Table-driven argv and `launchMode`-style parse tests. Real `/usr/bin/ssh` is never run in unit tests. Use the in-process `golang.org/x/crypto/ssh` server only in the integration test (RESEARCH.md Pattern 2).

### `internal/sshconn/catalog.go` (atomic JSON store, CRUD)

**Analog:** `internal/desktop/config.go:100-126` (verified). It is the repo's atomic write: `CreateTemp` in the same dir, `Chmod 0600`, `Write`, `Sync`, `Close`, `os.Rename`, with a deferred `Remove` of the temp name.
```go
tmp, err := os.CreateTemp(dir, ConfigFile+".tmp-*")
if err != nil { return err }
defer func() { _ = os.Remove(tmp.Name()) }() // no-op after a successful rename
if err := tmp.Chmod(0o600); err != nil { _ = tmp.Close(); return err }
if _, err := tmp.Write(append(b, '\n')); err != nil { _ = tmp.Close(); return err }
if err := tmp.Sync(); err != nil { _ = tmp.Close(); return err }
if err := tmp.Close(); err != nil { return err }
return os.Rename(tmp.Name(), filepath.Join(dir, ConfigFile))
```
Add the sidecar `flock` (no analog in repo; RESEARCH A7 says no single-instance lock exists). Directory mode 0700 is from `daemonConfigDir()` (`engine.go:61-69`). Keep unknown fields with `map[string]json.RawMessage`, the same way `desktop/config.go` marshals its `c`. Refuse to write when `schemaVersion` is higher.

### `internal/sshconn/validate.go` (validation)

**Analog:** the field rules in UI-SPEC section 2 (one Go function, used on save and at connect). There is no Go validator in the repo to copy. Rules are as in RESEARCH.md Pattern 5. Errors should be returned as values, not silently defaulted. The CLAUDE.md "silent fallbacks" rule applies.

### `internal/sshconn/alias.go` (config alias parser)

**Analog:** none in the repo. Design is in RESEARCH.md Pattern 6 (about 60 lines, read-only, depth limit 16). Test with fixtures under `tests/fixtures/` style (`settings_v3.2.json` shows the naming).

### `internal/daemon/api.go` (route) and `internal/daemon/client.go` (client)

**Route analog** (`api.go:235`, verified):
```go
a.mux.HandleFunc("POST /sessions", a.handleCreateSession)
```
Add `a.mux.HandleFunc("POST /ssh-sessions", a.handleCreateSSHSession)` directly under it. Do not register on `RelayHandler` or the web server.

**Client analog** (`client.go:720-723`, verified): `func (c *DaemonClient) OpenRemotePort(sessionID, rawURL string, consent bool) (PortOpenResponse, error)`. Copy its request, JSON decode and `PortOpenError` mapping for `CreateSSHSession`.

**App gate analog** (`app.go:1805-1820`, verified, the pattern the research cites):
```go
h, err := a.client.HealthInfo()
if err != nil { return RemotePortResult{ErrorCode: daemon.PortErrUnreachable} }
// An API 4 daemon kept running after an upgrade has no forward code.
if daemon.DaemonAPI(h) < daemon.PortProxyAPI {
    return RemotePortResult{ErrorCode: daemon.PortErrDaemonOutdated}
}
```
Use `daemon.SSHAPI` (= 6) here. A `CreateSession` binding at `app.go:1067` is the model for the Wails method shape.

### `internal/daemon/types.go` (APIVersion 6)

**Analog:** `types.go:64` `const APIVersion = 5` becomes 6, and `SSHAPI = 6` is added next to `PortProxyAPI`. `SessionInfo` at `types.go:4-16` gets the new fields (kind, connection id or alias, connection name, server string).

**Break to fix:** `internal/daemon/client_test.go:50` (verified) pins `DaemonAPI(h) != 5 || APIVersion != 5 || PortProxyAPI != 5 || PreviewAPI != 3`. Change to 6 and add `SSHAPI`.

### `internal/daemon/engine.go` (session create, lockdown)

**Analogs** (verified, with one correction):
- `engine.go:179` `const sessionShell = "/bin/zsh"`
- `engine.go:198` `e.spawnCommand = func() (string, []string) { return sessionShell, []string{"-l"} }`
- `engine.go:229` `if cliPath == sessionShell {` (existing shell check; the lockdown rule reads `CLI != sessionShell` in the same place)
- `engine.go:252` **(corrected: research says 251)** `hub := e.manager.Create(id, sess, sess, resizeFn)`

**Lockdown pattern:** `relay.HubManager.Create` (`internal/relay/manager.go:27-38`, verified) already calls `go hub.Run()`. Pass the locked flag before `Run`, through a parameter or option, not by a setter after creation.

**Test seam:** `engine.go:171-174` `SetSpawnCommandForTest(path string, args []string)`. Tests use `/bin/cat` or `/bin/sh` through it. Under the new rule they count as "not the shell" and so start locked. `portforward_e2e_test.go:65,198` expect printed ports and will break. Give the seam an option that marks the test command as the shell, for both fresh create and handoff import.

### `internal/daemon/handoff.go` (gob fields)

**Analog:** `handoff.go:203-208` (verified):
```go
type hsSession struct {
	ID, Name, WorkDir, CLI string
	CreatedAt              time.Time
	Pid                    int
	Hub                    relay.HubState
}
```
Add the new fields here (additive, `HandoffVersion` stays 1). Then update the export (~675), import (~985) and the size caps in `invalid` (~1159). The mixed-build test is `internal/daemon/handoff*_test.go`; check that fields added are gob-compatible with an older-build decode (new fields zero on old data). `internal/relay/handoff_fuzz_test.go:94` `FuzzHandoffRoundTrip` is the round-trip fuzz model.

### `internal/relay/hub.go` (lockdown flag)

**Analogs** (verified):
- `hub.go:1762-1765`: `PathClick bool` on the replay meta, with the comment about writable subscribers.
- `hub.go:1825-1827` (`Join`): `r.PathClick = !sub.ReadOnly`. Locked hub sets it false here.
- `hub.go:1842-1854` (`Replay.Frames`): the place for the meta bit (`ssh: true`).

Tests to copy: `internal/relay/hub_test.go` and `hub_grid_owner_test.go` for hub flags and `Join` behaviour.

### `internal/relay/oscabsorb.go` (input absorber drop mode)

**Analog** (verified): `oscabsorb.go:30` `const maxEnvelopeBytes = 4096`, `:66` `func (a *InputAbsorber) Filter(in []byte) []byte`, `:101` overflow check in the OSC branch, `:165` `completeOSC`, `:186` `completeCSI`. Add the discard state for `ESC ] 52 ;` next to these. Do not buffer.

**Correction:** RESEARCH.md says `relay/server.go:166` is the absorber. The filter itself is in `oscabsorb.go`. `server.go` only calls it; check before editing.

**Test analogs:** `internal/relay/oscabsorb_test.go`, `oscabsorb_relay_test.go`. Fuzz: `internal/relay/fuzz_test.go:43-50` `FuzzInputAbsorberFilter` (seed corpus with `f.Add`, split uint). Extend its seeds with `"\x1b]52;c;?\x07"` split at ESC and at `]`.

### `frontend/src/components/ConnectionSheet.tsx` (sheet with validation)

**Analogs:** `RegenerateKeyModal.tsx` (confirm and dialog shell, Cancel focused first) and `NewSessionModal.tsx` (form fields, `.new-session-modal__section-label`, `.settings-input`). Also `ContextMenu.tsx`. Use the existing `.dialog`, `.dialog__*`, `.share-segbar`/`.share-seg` for the Authentication radiogroup (UI-SPEC section 2), `useDialogFocus` (`lib/useDialogFocus.ts`). No new CSS tokens.

### `frontend/src/components/Sidebar.tsx` (Connections group, nested rows)

**Analog:** the existing This Mac and Other Macs groups in `Sidebar.tsx`: `.sidebar__group*`, `.sidebar__row`, `.sidebar__rows--nested`, `.sidebar__row--action`, `.sidebar__row-hint`, `.sidebar__host`, `ContextMenu`, `InlineSessionName`. The local list must filter out `kind === 'ssh'` sessions (CONTEXT code insights).

### `frontend/src/components/SharePopover.tsx`

**Analog:** itself. Add one caption line under the **Share this session** switch row: `Viewers get a shell on {server}.` (UI-SPEC section 5). Caption style is `.sidebar__muted`/caption (12px).

### `frontend/src/components/TerminalPanel.tsx` (viewer gates)

**Analogs** (RESEARCH cites; verify before editing):
- `:521` `new Terminal(...)`: set `linkHandler` here (xterm default OSC 8 calls `window.open`).
- `:950` `ClipboardAddon` provider: an SSH tab uses a provider whose read returns `''`.
- `~1005` web-links handler: gate on SSH meta.

Do not reuse `classifyLoopbackUrl` for the gate (RESEARCH). Compare `new URL(uri).hostname` instead.

## Test Patterns (frontend, how Wails bindings are mocked)

- **Type-only import for Wails types, no `vi.mock` of `wailsjs`:** `Sidebar.test.tsx:8` `import type { SessionInfo } from '../../wailsjs/go/main/App'`. Sidebar tests render with plain props. Copy this for the Connections group tests.
- **Static source check:** `Sidebar.test.tsx:407` `readFileSync(resolve(__dirname, '../TerminalPanel.tsx'), 'utf-8')`. Used to assert gates in source. Use it for the link and clipboard gates if no runtime seam is practical.
- **Module mocks for native libs:** `TerminalPanel.reconnect.test.tsx:33-82` `vi.mock('@xterm/xterm', ...)`, `vi.mock('@xterm/addon-fit', ...)`. Copy for `TerminalPanel` gate tests.
- **Mock a lib module with original kept:** `DesktopView.sound.test.tsx:19` `vi.mock('../../lib/desktopClient', async (importOriginal) => ({ ...await importOriginal(), ... }))`.
- **Sheet tests:** `RegenerateKeyModal.test.tsx` (React 19 `createRoot`, `act` from `react`, `afterEach` cleanup). Copy this structure for `ConnectionSheet.test.tsx`.
- **Generated stubs:** `frontend/src/wailsjs/go/main/App.d.ts`, `App.js`, `models.ts` and the duplicate `frontend/src/wailsjs/wailsjs/go/models.ts` are both committed. Update both copies when `SessionInfo` or a binding changes.

## Shared Patterns

### Repo rules that new files must satisfy

**`files_removed_test.go`** (`internal/daemon/files_removed_test.go`, verified): negative route tests that assert removed routes return 404 or 405 (`assertRouteGone`, `:16-25`). Do not reuse a removed route name for SSH. Mirrors in `internal/webserver/files_removed_test.go`.

**`tests/check-traceability-paths.sh`** (verified): scans TESTING.md for table cells `| path.go |`, `.ts`, `.tsx`, `.sh`, and checks each path exists. Every new test file path in the Section 4 rows must be repo-relative and exact. No test names in the path column. Run it before commit.

**`tests/check-share-removal.sh`, `tests/check-brand.sh`**: repo-wide greps. New files must not reintroduce removed share vocabulary or non-Portty brand strings in user-facing text (for example `Build Connection`, old product names). Check the grep patterns in those scripts before writing UI copy.

**`tests/verify-bundle.test.sh`, `tests/verify-launch.test.sh`**: bundle checks. Adding `AssociatedBundleIdentifiers` and the Local Network string to `build/darwin/Info.plist` must keep these passing.

**`TESTING.md` manifest (Section 2, line 22+):** add each new Go and vitest file to the suite group. No build tags, no file moves (CLAUDE.md).

**`TESTING.md` Section 4 (line 412+):** traceability rows `| REQ-ID | path | runner | note |`. Rows for CONN-01, 03, 04, 05, CRED-01, SSHT-01..04, 09, and the SSH halves of CONN-02 and SSHT-05.

**`TESTING.md` Section 5 (line 1207+):** manual items. Last existing item is **M-244** (line 3047), so new items start at **M-245**, as RESEARCH says. Add a category heading like `### Category AY — SSH Sessions (CONN-..., SSHT-...)` following the `### Category AX` pattern (line 1820).

**Go test-refusal rule:** every real side effect (`/usr/bin/ssh`, `launchctl`, `/usr/bin/open`, LAN, Finder) sits behind `if testing.Testing() { return ... }` (examples: `cmd_install_update.go:89`, `app_install.go:175`, `internal/daemon/process.go:311`). ssh reads `~/.ssh` from the password database, not `$HOME` (RESEARCH pitfall 4), so the seam must also override the config and known-hosts paths.

**Error handling:** return errors, never `or {}`-style silent defaults (CLAUDE.md). `PortErrDaemonOutdated`-style codes are the model for the new SSH error codes.

## No Analog Found

| File | Role | Data Flow | Reason |
|------|------|-----------|--------|
| `internal/sshconn/alias.go` | utility | batch | No `~/.ssh/config` parser in the repo. Use RESEARCH.md Pattern 6 |
| catalog `flock` sidecar | utility | file-I/O | No file lock in repo. Use `syscall.Flock` per RESEARCH.md Pattern 5 |
| `build/darwin/Info.plist` SSH string | config | — | Only the existing `NSLocalNetworkUsageDescription` (`:71-72`) to reword |

## Metadata

**Analog search scope:** `/Users/ken/dev/portty` root Go files, `internal/daemon`, `internal/relay`, `internal/desktop`, `internal/updater`, `frontend/src/components` and `__tests__`, `frontend/src/wailsjs`, `tests/`, `TESTING.md`
**Files scanned:** about 30 (targeted reads and greps; no full-file loads)
**Not checked:** `internal/daemon/handoff*_test.go` exact names, `TerminalPanel.tsx` line numbers beyond the RESEARCH citations, `hub.go:1842-1854` contents, and the tracked-source gate for `.gsd` mirror paths (no mirror paths are named here)
**Pattern extraction date:** 2026-12-28
