---
phase: 28-ssh-terminal-from-saved-connections
plan: 04
subsystem: ssh
tags: [ssh, security, relay, osc52, clipboard, links, webshare, react, go]

requires:
  - phase: 28-01
    provides: "Hubs locked by default: no path clicks and no port grants for a session that does not run the shell"
provides:
  - "Hub.NewInputAbsorber: in a locked session no clipboard content reaches the server, for any split into frames"
  - "MetaPayload.SSH (`ssh: true` on the replay meta of a locked hub) and the relayClient callback onSSH"
  - "lib/loopbackLink.ts opensLoopback; viewer refuses localhost links and clipboard reads in an SSH tab"
affects: [28-05, 28-06]

actuals:
  tokens: 21000
  tasks: 2
  commits: 3
commits: 3
plan_head_before: 33f87989bb7ed123452598ede766077869707a33
plan_head_after: e2b6be30a0296ab00067eb3c968e8c166abdc7d5

tech-stack:
  added: []
  patterns:
    - "A connection's input filter comes from its hub, never from a literal"
    - "Hostile output is tested on the socket path, the share server path and in the viewer"

key-files:
  created:
    - internal/relay/oscabsorb_clip_test.go
    - internal/webserver/ssh_lockdown_test.go
    - frontend/src/lib/loopbackLink.ts
    - frontend/src/lib/__tests__/loopbackLink.test.ts
    - frontend/src/components/__tests__/TerminalPanel.ssh.test.tsx
  modified:
    - internal/relay/oscabsorb.go
    - internal/relay/hub.go
    - internal/relay/protocol.go
    - internal/relay/server.go
    - internal/webserver/server.go
    - internal/relay/fuzz_test.go
    - internal/relay/lockdown_test.go
    - internal/webserver/capability_helpers_test.go
    - app_ssh_test.go
    - frontend/src/lib/relayClient.ts
    - frontend/src/lib/relayClient.test.ts
    - frontend/src/lib/peerSnapshots.ts
    - frontend/src/components/TerminalPanel.tsx
    - frontend/src/components/SessionEndedBanner.tsx
    - TESTING.md

key-decisions:
  - "The clipboard filter follows the outgoing bytes, so a reply cut in any way is caught; it holds nothing back"
  - "A selection name that is not base64 does not end the removal: the server chooses it and a terminal may echo it"
  - "A peer tab's snapshot remembers that the session is SSH, so a restored screen is locked before the host answers"

requirements-completed: []  # SSHT-09 and SSHT-03 close in 28-06

duration: 17min
completed: 2026-12-28
status: complete
---

# Phase 28 Plan 04: Nothing a server prints reaches the Mac Summary

**The hosting Mac now removes clipboard content from a locked session's input however a viewer cuts its answer into frames, and every viewer refuses localhost links and clipboard reads in an SSH tab.**

## Task Commits

1. **Task 1a: the clipboard filter and the hostile-output tests** - `14baf27d`
2. **Task 1b: the `ssh` bit in the replay meta** - `43df0108`
3. **Task 2: the viewer gates and TESTING.md** - `e2b6be30`

A further commit holds this summary with STATE.md and ROADMAP.md.

## Verification

Go commands with `GOTOOLCHAIN=go1.26.11`.

| Command | Result |
|---------|--------|
| `go test -race -short -count=1 ./internal/relay/ ./internal/webserver/` | ok (relay 121 s, webserver 17 s) |
| `go test -run '^$' -fuzz FuzzInputAbsorberFilter -fuzztime 75s ./internal/relay/` | PASS, 5.3 million runs (plan asked for 20 s) |
| `go test -race -short -count=1 -run 'TestSSH_' .` | ok |
| `pnpm --dir frontend test && pnpm --dir frontend run build` | 162 files, 3026 tests passed; built |
| `go test -race -short` on every package but internal/desktop | exit 0, 16 packages ok, no race (test cache allowed for unchanged packages) |
| `check-traceability-paths.sh`, `check-brand.sh`, `check-share-removal.sh` | ok (388 paths) |

TDD: the new tests were written first and run failing (relay, share server, root and frontend), then committed together with the code.

## Proof that no key is delayed or lost

`TestClipboardReply_LockedKeysAsShell` compares the locked and the shell filter call by call over Alt, arrow, function, mouse, focus, paste and UTF-8 input. The fuzz target asserts the same for any input that holds no `ESC ] 52` and no 8-bit introducer. A shell session's filter is unchanged: the new code is behind one flag, and no existing absorber expectation changed.

## Accepted limits, for the owner

- **A web address that secretly points at your own Mac.** A public name (DNS) can be set to 127.0.0.1. Portty can't tell without looking it up, so such a link opens. Any web page can hold the same link. (T-28-29)
- **kitty's own clipboard protocol.** If you run `portty attach` inside the kitty terminal, a server can ask for your clipboard through kitty's separate protocol (OSC 5522), which Portty does not filter. kitty asks you before every read. (T-28-41)
- **A Mac still on an older Portty** that views an SSH tab does not get the new link rules: a hidden link, or a localhost address written as `https://` or `127.1`, opens there as it did before. Paths, port forwards and clipboard content are still refused by the hosting Mac.
- **What the server can still learn:** that a viewer answered, never what with. A reply cut right after its first byte, or longer than 4096 bytes, reaches it as an empty answer.
- **Typing Esc ] 5 2 ; by hand in an SSH tab** loses the letters, digits and `+ / = ;` typed right after, until another key such as Space, Return, Esc or an arrow. If it was a Space, a later `;` before Return starts the removal again. Shell tabs are not affected.
- **Two cases no known terminal produces:** an 8-bit reply that follows half of a UTF-8 character, and a selection name that holds a control character.

## Deviations from Plan

**1. [Rule 2 - Security] A non-base64 selection name ended the removal.** The planned rule stops at the first byte outside base64. The viewer echoes the server's selection name (xterm's addon does), so a query for selection `!` would have let `;content` through on the split and over-4096 paths. Before the first `;`, such a byte now passes without ending the search. Effect on typed text is in the limits above.

**2. [Rule 2 - Security] 0x9D is judged by the UTF-8 character, not only the byte before it.** With the planned rule, a typed `é` followed by an 8-bit reply would have leaked.

**3. [Rule 2] `lib/peerSnapshots.ts` (not in the plan's file list) stores `ssh`.** A peer tab restored while its host is asleep showed the SSH screen with every link live until a meta arrived.

**4. [Rule 1] `opensLoopback` parses the untrimmed text when the trimmed one fails.** `trimLinkTail` removes the `]` of a bare IPv6 address, which would have called every such public address localhost.

**5. Small differences:** the clipboard provider wraps the browser provider instead of extending it; its import is a second line, so the existing source-contract test is unchanged and no test mock needed a new export. The new Go tests are in `oscabsorb_clip_test.go`. `FuzzInputAbsorberFilter` takes fuzzed frame lengths and a selection name.

**The old raw viewer** (`web/terminal.html`): no route serves the page (the share link redirects to `/app/`). `assets/terminal.js` is served as a static file and no served page loads it. Nothing was changed there.

## Notes for later plans

- **28-06:** check in the VM, with real xterm, that a hidden link in an SSH tab shows the popover (in the app, a browser and the iPhone view) and that a tap on a link behaves. The tests here use a stand-in terminal.
- **28-05:** an imported hub's `ssh` bit comes from the lock the engine decides again, so a handoff needs no new field.

## Not checked

A real iPhone, a real browser window, WKWebView, a second Mac, real xterm's link activation, Playwright and `internal/desktop` tests. The app was never started.

## Known Stubs

None.

## Self-Check: PASSED

The three commits and the five created files exist.
