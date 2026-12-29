---
phase: 28-ssh-terminal-from-saved-connections
reviewed: 2026-12-29T02:19:48Z
depth: deep
files_reviewed: 85
files_reviewed_list:
  - TESTING.md
  - app.go
  - app_ssh.go
  - app_ssh_test.go
  - build/darwin/Info.dev.plist
  - build/darwin/Info.plist
  - cmd/playwright-fixture/main.go
  - frontend/src/App.tsx
  - frontend/src/components/ConnectionSheet.tsx
  - frontend/src/components/ConnectionsGroup.tsx
  - frontend/src/components/SessionEndedBanner.tsx
  - frontend/src/components/SharePopover.tsx
  - frontend/src/components/Sidebar.tsx
  - frontend/src/components/TerminalPanel.tsx
  - frontend/src/components/__tests__/App.connections.test.tsx
  - frontend/src/components/__tests__/App.createTab.sessionsSeed.test.tsx
  - frontend/src/components/__tests__/App.shellExit.test.tsx
  - frontend/src/components/__tests__/App.test.tsx
  - frontend/src/components/__tests__/ConnectionSheet.test.tsx
  - frontend/src/components/__tests__/SharePopover.test.tsx
  - frontend/src/components/__tests__/Sidebar.connections.test.tsx
  - frontend/src/components/__tests__/TerminalPanel.ssh.test.tsx
  - frontend/src/components/__tests__/appHarness.ts
  - frontend/src/lib/__tests__/connections.test.ts
  - frontend/src/lib/__tests__/loopbackLink.test.ts
  - frontend/src/lib/connections.ts
  - frontend/src/lib/loopbackLink.ts
  - frontend/src/lib/peerSnapshots.ts
  - frontend/src/lib/relayClient.test.ts
  - frontend/src/lib/relayClient.ts
  - frontend/src/lib/shareCopy.ts
  - frontend/src/style.css
  - frontend/src/wailsjs/go/main/App.d.ts
  - frontend/src/wailsjs/go/main/App.js
  - frontend/src/wailsjs/wailsjs/go/models.ts
  - go.mod
  - internal/daemon/api.go
  - internal/daemon/api_test.go
  - internal/daemon/client.go
  - internal/daemon/client_test.go
  - internal/daemon/engine.go
  - internal/daemon/engine_fdleak_test.go
  - internal/daemon/engine_test.go
  - internal/daemon/handoff.go
  - internal/daemon/handoff_test.go
  - internal/daemon/lockdown_test.go
  - internal/daemon/ssh.go
  - internal/daemon/ssh_test.go
  - internal/daemon/testmain_test.go
  - internal/daemon/types.go
  - internal/relay/cwd_test.go
  - internal/relay/fuzz_test.go
  - internal/relay/hub.go
  - internal/relay/lockdown_test.go
  - internal/relay/oscabsorb.go
  - internal/relay/oscabsorb_clip_test.go
  - internal/relay/pathclick.go
  - internal/relay/pathclick_test.go
  - internal/relay/portprinted.go
  - internal/relay/portprinted_test.go
  - internal/relay/protocol.go
  - internal/relay/server.go
  - internal/sshconn/alias.go
  - internal/sshconn/alias_test.go
  - internal/sshconn/catalog.go
  - internal/sshconn/catalog_test.go
  - internal/sshconn/env.go
  - internal/sshconn/env_test.go
  - internal/sshconn/knownhosts.go
  - internal/sshconn/knownhosts_test.go
  - internal/sshconn/run.go
  - internal/sshconn/run_test.go
  - internal/sshconn/signin_test.go
  - internal/sshconn/testmain_test.go
  - internal/sshconn/validate.go
  - internal/sshconn/validate_test.go
  - internal/sshconn/wrapper.go
  - internal/sshconn/wrapper_test.go
  - internal/testutil/sshd.go
  - internal/webserver/capability_helpers_test.go
  - internal/webserver/portproxy_test.go
  - internal/webserver/server.go
  - internal/webserver/ssh_lockdown_test.go
  - main.go
  - testmain_test.go
findings:
  critical: 0
  warning: 1
  info: 4
  total: 5
  necessity: 1
status: resolved
---

# Phase 28: Code Review Report

**Reviewed:** 2026-12-29T02:19:48Z
**Depth:** deep
**Files Reviewed:** 85 (all production code read in full or as a full diff; tests partly, see "Not reviewed")
**Status:** issues_found

## Summary

Range `2ac8df53..HEAD` outside `.planning`. No way was found to lose a saved connection or a session, to get an option or command into ssh, to unlock an SSH hub, or to change how a shell tab behaves. One defect should be fixed: a server can print a link that passes the localhost check and still opens localhost. The other four are small.

The three accepted limits in 28-CONTEXT.md are not reported.

## Resolution (2026-12-28)

- WR-01, IN-01: fixed as suggested, each with a test.
- IN-02: fixed, but the character set is reset after the cursor is restored, because restoring the cursor brings the saved set back. Origin mode is left alone: switching it off homes the cursor, and the scroll region is reset anyway. Rendered once in xterm.js.
- IN-03: noted as a limit in the code.
- IN-04: the check stays, like the other routes' API checks; its comment is corrected.

## Narrative Findings (AI reviewer)

## Warnings

### WR-01: A link with a backslash passes the localhost check and opens localhost

**Classification:** WARNING
**File:** `frontend/src/lib/loopbackLink.ts:22-26` (callers `frontend/src/components/TerminalPanel.tsx:620` and `:1055`)
**Issue:** `opensLoopback` asks the browser's URL parser for the host, but in the Mac app the raw text goes to `/usr/bin/open`, which uses macOS's parser. The two disagree about `\`: the browser parser reads it as `/`, macOS encodes it as `%5C` and keeps reading the user name.

Scenario: a server prints `http://evil.com\@localhost:8080/x`. The user Cmd-clicks it in an SSH tab of the Mac app. `opensLoopback` sees host `evil.com` and returns false. No confirm appears for a printed link, because its shown and real address are the same text. `openLink` passes the raw text to `BrowserOpenURL`, which runs `open <url>`, and the default browser is given `http://evil.com%5C@localhost:8080/x`, which is localhost:8080. A hidden (OSC 8) link gets past the same check, but there the confirm shows the address first.

This breaks the locked decision that localhost links are off in SSH tabs. It needs a click, and the text `@localhost` is visible, so the harm is limited. The browser and iPhone views are not affected: `window.open` uses the same parser as the check.

**How sure:** high. Checked one by one: the function (type annotations removed) returns `false` for this link; the web-links addon's `isUrl` source accepts it; `NSURL URLWithString:` gives host `localhost`, port 8080; `/usr/bin/open` contains the selector `URLWithString:`; Wails 2.10.2 passes the URL on unchanged. The whole click was not run, because that would open the developer's browser.
**Fix:** treat a backslash like an address that can't be parsed, and add the case to `loopbackLink.test.ts`:
```ts
export function opensLoopback(uri: string): boolean {
  // The browser's parser reads "\" as "/", macOS's doesn't: they can see different hosts.
  if (uri.includes('\\')) return true
  const host = hostOf(trimLinkTail(uri)) ?? hostOf(uri)
  return host === null || LOOPBACK.test(host)
}
```

## Info

### IN-01: A jump host written with `%r` can still throw known hosts away

**File:** `internal/sshconn/knownhosts.go:57-62`
**Issue:** `ProxyJump` may hold tokens, and `ssh -G` prints them unexpanded. A token in the host part falls back to the session-wide override, but one in the user part does not: the hop is then evaluated for a user literally named `%r`.

Scenario: `Host box` / `ProxyJump %r@hop`, plus `Match originalhost hop user me` / `UserKnownHostsFile /dev/null`. Portty adds no override, so a changed key on `hop` shows only as the question about a new host. The function's comment says each jump host keeps its host keys.
**How sure:** high that no override is added (run through the test seam with `ssh -G`, nothing connected). That ssh then expands `%r` for the hop is from its manual, not run. The config needed is rare and is the user's own.
**Fix:** use the fallback for a token anywhere in the hop: `if !ValidAlias(hop.Host) || strings.Contains(jump, "%") { return everywhere, nil }`.

### IN-02: The closing line can be unreadable after a cut in a full-screen program

**File:** `internal/sshconn/run.go:137-139`
**Issue:** `modeReset` leaves the line-drawing character set, "no wrap", insert mode and origin mode as the server set them.

Scenario: the link drops while a program is drawing a box, after `ESC ( 0` and before `ESC ( B`. "Press Return to close this tab" then appears as line-drawing symbols, and the user doesn't learn how to close the tab. Return and End Session still work.
**How sure:** high that nothing resets them (the supervisor's output was captured with all four set). The unreadable text itself was not looked at in a terminal, and the cut has to fall in a short moment.
**Fix:** add `\x0f\x1b(B\x1b[4l\x1b[?6l\x1b[?7h` before the cursor is restored.

### IN-03: A relative `Include` in /etc/ssh/ssh_config is looked up in ~/.ssh

**File:** `internal/sshconn/wrapper.go:48` (the `includes` list in `files()`)
**Issue:** the wrapper includes the system file from a file given with `-F`. OpenSSH treats a `-F` file as a user config, and a relative `Include` in a user config means `~/.ssh/`, not `/etc/ssh/`.

Scenario: an administrator's `/etc/ssh/ssh_config` has `Include ssh_config.d/*.conf`. In Terminal those options apply; in an SSH tab they are silently left out. The usual macOS form, `Include /etc/ssh/ssh_config.d/*`, is absolute and not affected.
**How sure:** medium. `ssh.c` of 10.6 shows the `-F` flag handling, and the manual states the rule for relative paths. It was not run, because it would read the real `~/.ssh`.
**Fix:** none needed for the two target Macs. Note it as a limit beside the `includes` list.

### IN-04: Already-defended-elsewhere: the API check before `POST /ssh-sessions`

**File:** `app_ssh.go:151-157`, `internal/daemon/types.go:104-107`
**Category:** necessity
**Issue:** `CreateSSHSession` first asks for `/health` and compares the API number with `SSHAPI`. A daemon without the route already answers 404 or 405 and starts nothing, and `internal/daemon/client.go:781-783` turns both into the same `SSHErrOutdated`. The comment says the check keeps an older service from answering "with a local shell", but no older service has a handler for that path. `SSHAPI` has no other use in production code.
**How sure:** high that both ways give the same result; whether to drop the first is a judgment.
**Fix:** remove the `/health` call and `SSHAPI`, and keep the 404/405 mapping; or keep the check and correct the comment.

## Checked and found sound

- **ssh permission check:** a config that others can write to is still refused ("Bad owner or permissions") although it is included through `-F`. Run through the seam.
- **Ctrl-Z and Ctrl-\\** at the password prompt and in a held tab: nothing stops or closes, and Return still ends the tab. Run through the seam.
- **Updates:** the installer's search for running Portty apps (`ParseGUIPids`) does not count an `ssh-run` supervisor.
- **Freeze during an update:** `POST /ssh-sessions` is behind the freeze gate, and the client retries it.
- **Catalog:** writes happen under a lock from a fresh read; unknown fields, tombstones and newer files are kept.
- **Lock:** it comes from the session's command, on create and on handoff.

## Tests run

- `internal/sshconn`: `-race -count=2`, pass.
- `internal/daemon`: `-race -count=2`, names matching SSH, Lockdown or Handoff, pass.
- `internal/relay`: `-race -short -count=2`, names matching the lockdown, clipboard, path, port and fuzz tests, pass.
- Root package and `internal/webserver`: `-race -short`, SSH, connection and key file tests, pass.
- Frontend: all 3026 tests pass.
- The whole `internal/relay` package with `-race -count=2` and without `-short` hit Go's 10-minute limit. `TestJoin_ExactlyOnceUnderConcurrentOutput`, an older slow test, was running then; it passes alone in 14 s. So the full relay package has no complete result here.

## Not reviewed

- Read only in part: `handoff_test.go`, `oscabsorb_clip_test.go`, relay `lockdown_test.go`, `alias_test.go`, `validate_test.go`, `catalog_test.go`, `app_ssh_test.go`, `sshd.go`, most of the frontend tests, `style.css` and `TESTING.md`.
- Not run: a real sshd, a jump host connection, `launchctl getenv`, a signed update, the Local Network question, `wails build` with the hand-written stubs, VoiceOver, and the look of the app.

---

_Reviewed: 2026-12-29T02:19:48Z_
_Reviewer: Claude (gsd-code-reviewer)_
_Depth: deep_
