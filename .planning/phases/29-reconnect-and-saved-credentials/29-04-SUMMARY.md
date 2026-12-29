---
phase: 29-reconnect-and-saved-credentials
plan: 04
subsystem: ssh
tags: [ssh, keychain, askpass, credentials, share-server, daemon-api, react, go]

requires:
  - phase: 29-01
    provides: "The sign-in marker, reconnect by exec, phase contracts"
  - phase: 29-02
    provides: "The saved password, askpass, the save question on the socket"
  - phase: 29-03
    provides: "The link state every viewer hears"
provides:
  - "Saved key passphrases, replacing a saved secret, and rules for what may be offered"
  - "offerToSave on a saved connection (passwords, key, never) and Offer to save in the sheet"
  - "The save question as a banner in the Mac app, on the Mac running the tab and on the owner's other Mac"
  - "POST /api/peer/sessions/{id}/ssh-question (share server) and POST /peers/ssh-question (socket)"
  - "SFTP-13 reworded"
affects: [29-05, 29-06, 30]

actuals:
  tokens: 32167
  tasks: 4
  commits: 6
commits: 6
plan_head_before: b27650838a74267218bb8725217948238a103cc8
plan_head_after: e7c41589229dbc8be6521224e1e0e7265ffe4e7a

tech-stack:
  added: []
  patterns:
    - "The hub repeats its link state to make viewers ask again; the frame holds nothing new"
    - "A route that no browser may use refuses any Origin or Sec-Fetch-* header before anything else"

key-files:
  created:
    - internal/webserver/ssh_question.go
    - internal/daemon/ssh_question_peer.go
    - frontend/src/components/SaveSignInBanner.tsx
    - frontend/src/lib/signInCopy.ts
    - internal/webserver/ssh_question_test.go
    - internal/daemon/ssh_question_peer_test.go
    - frontend/src/components/__tests__/App.saveSignIn.test.tsx
    - frontend/src/lib/__tests__/signInCopy.test.ts
  modified:
    - internal/sshconn/signin.go
    - internal/sshconn/catalog.go
    - internal/sshconn/run.go
    - internal/keychain/keychain.go
    - internal/keychain/keychain_darwin.go
    - internal/daemon/ssh_question.go
    - internal/relay/link.go
    - app_ssh.go
    - frontend/src/App.tsx
    - frontend/src/components/ConnectionSheet.tsx
    - TESTING.md

key-decisions:
  - "A passphrase is offered only when ssh asked for it fewer times than NumberOfPasswordPrompts"
  - "The daemon writes Never to the connection itself; a file that can't be written leaves the question open"
  - "A browser header alone refuses the other Mac's route, also with a write capability"

requirements-completed: []  # CRED-02, 03, 06, 07 close in 29-06

duration: 39min
completed: 2026-12-29
status: complete
---

# Phase 29 Plan 04: Passphrases, the save question, and the other Mac Summary

**Key passphrases can be saved and replaced, the Mac app asks in a banner (also on the owner's other Mac), and a browser is refused.**

## Accomplishments

- A saved passphrase answers only the key it was saved for. Passwords and passphrases are replaced on request.
- Only what was typed, accepted and not saved already is offered. Nothing is offered after a failed Keychain read, for a jump host's question, or for an uncertain passphrase. Two items are written both or neither.
- **Offer to save** (Passwords, Passwords and Key, Never) in the connection sheet. Never and Not Now are kept; Not Now also over Reconnect.
- The banner names the session and the Mac, takes no focus, and uses fixed words for every outcome.
- The other Mac's route refuses any `Origin` or `Sec-Fetch-*` header. The viewing Mac never holds a secret.

## Task Commits

| Task | Commit | What |
|------|--------|------|
| 1 (RED) | `a3b9bf94` | failing tests for passphrases, replacing, what may be saved |
| 1 | `7a9d3454` | implementation |
| 2 | `b1431b05` | banner, bindings, sheet field (tests and code together) |
| 3 (RED) | `47d5f906` | failing tests for the other Mac and browsers |
| 3 | `86d2166e` | route, viewing service, peer banner |
| 4 | `e7c41589` | SFTP-13, TESTING.md (M-261, M-262), two UI-SPEC lines |

## Test results

- Whole Go suite, `go test -race -short`, all packages but `internal/desktop`: every package ok.
- Task 1 gates: 4 sshconn tests PASS; 8 `TestSaveQuestion_*` PASS in 3 rounds each.
- Task 2 and 3 named tests PASS.
- vitest: 3087 of 3087 in 165 files. `tsc --noEmit` and `pnpm build` pass. `go vet ./...` clean.
- Removing the question from the banner stack's condition fails all 8 banner tests there were at Task 2.
- Traceability (403 paths), brand and share-removal gates pass. Counts: 309 Go, 165 vitest test files.

## Deviations from Plan

### Auto-fixed

1. **[Rule 2] Removing a connection now removes its passphrase too.** `RemoveSaved` deleted the password only. `TestDeleteConnection_SavedPassword` covers both. (`7a9d3454`)
2. **[Rule 1] A question from the other Mac with no kinds is dropped.** The banner would have failed on it. (`86d2166e`)

### Other differences

3. **`keychain.Exists` added** (not in the file list): "is something saved" without reading a secret. 29-05's `keychain.Note` may replace it.
4. **Footnote:** only "Other options, such as ProxyJump, come from ~/.ssh/config." as the dispatching agent asked. UI-SPEC had two more sentences; both UI-SPEC lines are updated.
5. **Banner is its own component**, `SaveSignInBanner.tsx`, not markup in `App.tsx`.
6. **Task 2 has no RED commit or RED run.** Tests and code were committed together. Tasks 1 and 3 have both.
7. **RED commits carry small declarations** so the tests compile. `TestPeerQuestion_BrowserSeesNothing` already passed before the implementation, as a test for absence does.
8. **Other files touched outside the lists:** `knownhosts.go`, `link.go`, `target.go`, `testutil/sshd.go` (key then password), `daemon/types.go`, older tests with the new record field. `validate.go`, `askpass.go` and the wails `models.ts` files needed no change.

## Known limits

- Accepted (T-29-28): a request built by hand under the owner's account (for example curl) can answer never, save or not now. It cannot read a secret.
- With `NumberOfPasswordPrompts 1`, a passphrase is never offered.
- **Passwords and Key** does nothing more than **Passwords** until 29-05.
- If **Never** can't be written to the connections file, the banner says "Couldn't save to the Keychain …", which is the only failure line UI-SPEC has.
- `shortcut:` a Keychain that stops answering between two writes keeps the first one.

## Not proven

- The real Keychain: the passphrase item and the new attribute-only query (`pk_find`) never ran; tests use the stand-in. M-261.
- A real browser's headers, a real second Mac over the tailnet. M-261.
- A real jump host: a test process stood in as the foreign caller. M-262.
- The app was not started on this Mac, so the banner and the sheet were seen in jsdom only, VoiceOver included.

## Next

29-05 (private keys). 29-04's manual items wait for 29-06.

## Self-Check: PASSED
