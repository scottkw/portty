---
phase: 29-reconnect-and-saved-credentials
plan: 05
subsystem: ssh
tags: [ssh, keychain, ssh-agent, credentials, leak-test, react, go]

requires:
  - phase: 29-02
    provides: "The saved password, askpass, the save question, the Keychain package"
  - phase: 29-03
    provides: "Lost-link state and Reconnect"
  - phase: 29-04
    provides: "Saved passphrases, offerToSave, the save banner"
provides:
  - "Saving the private key the server accepted, and signing in with it from an in-process agent"
  - "SavedSignIn and RemoveSavedSignIn bindings, the sheet's saved line and Remove, the delete confirm's added sentences"
  - "TestSecretsNowhere and TestSecretsNowhere_SearchWorks"
  - "TESTING.md M-263 to M-266"
affects: [29-06, 30, 32]

actuals:
  tokens: 39360
  tasks: 3
  commits: 4
commits: 4
plan_head_before: 4e0a44931d93d3bf395e9d39f79f1d4693739a03
plan_head_after: 93dac00a95e5a4900927f6ff2688e4a9ba65143e

tech-stack:
  added: []
  patterns:
    - "ssh's own LogVerbose line names the accepted key; Portty never guesses it"
    - "A Keychain item carries a readable note, so the app says what is saved without reading a secret"
    - "A leak test searches every place, and a second test plants a secret in each to prove the search"

key-files:
  created:
    - internal/sshconn/key.go
    - internal/sshconn/key_test.go
    - app_ssh_secrets_test.go
  modified:
    - internal/sshconn/signin.go
    - internal/sshconn/link.go
    - internal/sshconn/run.go
    - internal/keychain/keychain.go
    - internal/keychain/keychain_darwin.go
    - app_ssh.go
    - frontend/src/components/ConnectionSheet.tsx
    - frontend/src/App.tsx
    - frontend/src/lib/signInCopy.ts
    - TESTING.md

key-decisions:
  - "The plan's primary rule is in force: this Mac's ssh prints which key the server accepted, so the narrower fallback was not needed"
  - "When key naming is on, the sign-in mark is echoed through LocalCommand, so the accept line is read before the key is looked up"
  - "Keychain items carry a note (target, and the connection's key file) that the sheet reads; the app process never reads a secret"
  - "Removing saved items goes kind by kind: if the Keychain refuses one, those already removed stay removed and the connection record is kept"

patterns-established:
  - "A binding over the Keychain answers ok, locked or daemon_outdated and never throws; unreadable is never reported as empty"

requirements-completed: []  # CRED-02 to CRED-07 close in 29-06 (plan frontmatter lists them; left open on purpose)

coverage:
  - id: D1
    description: "A private key that signed in can be saved, and signs in without its file from an agent inside the supervisor"
    requirement: "CRED-04"
    verification:
      - kind: integration
        ref: "internal/sshconn/key_test.go (10 TestKey_* gate names, -race -count=3, all pass)"
        status: pass
    human_judgment: true
    rationale: "A key in the launchd service and the real Keychain are only seen on a signed build (M-263, M-265)"
  - id: D2
    description: "The sheet shows what is saved and Remove takes it away; Delete Connection says what else goes"
    requirement: "CRED-05"
    verification:
      - kind: integration
        ref: "app_ssh_test.go#TestSavedSignIn_OutdatedService, TestRemoveSavedSignIn, TestDeleteConnection_AllKinds"
        status: pass
      - kind: unit
        ref: "frontend ConnectionSheet, App.connections and signInCopy tests (vitest 3108 of 3108)"
        status: pass
    human_judgment: true
    rationale: "Real Keychain answers and the look (M-263, M-266)"
  - id: D3
    description: "No saved secret is found where it does not belong"
    requirement: "CRED-07"
    verification:
      - kind: e2e
        ref: "app_ssh_secrets_test.go#TestSecretsNowhere, TestSecretsNowhere_SearchWorks"
        status: pass
    human_judgment: true
    rationale: "An installed service on a running Mac is searched by hand (M-264)"

duration: 53min
completed: 2026-12-29
status: complete
---

# Phase 29 Plan 05: Saved Private Key, What Is Saved, and the Leak Test Summary

**A private key can be saved per connection and signs in from memory without its file, the sheet shows and removes what is saved, and a search of every place Portty writes, sends or runs finds no secret.**

## Performance

- **Duration:** 53 min
- **Started:** 2026-12-29T08:29:37Z
- **Completed:** 2026-12-29T09:22Z
- **Tasks:** 3
- **Files modified:** 30 (2657 insertions, 147 deletions)

## Accomplishments

- A sign-in with a key, on a connection set to "Passwords and Key", now offers to save that key. The next sign-in uses it from an agent inside the tab's own supervisor, also when the key file is gone.
- Edit Connection says what is saved and for which target, and Remove takes it away behind a confirm.
- Delete Connection names what else is removed, and keeps the connection if the Keychain refuses.
- One test signs in with a password, a passphrase and a key, loses and restores the link, changes the port, and searches processes, terminals, history, the service log, folders, the daemon socket, share lists and frames, and the state a handoff sends.

## Task Commits

1. **Task 1: Save the key that signed in, and sign in with it from memory** - `ccef7542` (feat)
2. **Task 2: See what is saved, remove it, and delete a connection with it** - `cbfe4938` (test, failing), `d0301052` (feat)
3. **Task 3: Look for the secrets everywhere, and TESTING.md** - `93dac00a` (test)

## Verification

| Check | Result |
|-------|--------|
| Task 1 gate, 10 `TestKey_*`, `-race -count=3` | each passed 3 of 3 (188 s) |
| Task 2 Go gates (5 names) and Task 3 gates (2 names) | all PASS |
| `go vet ./...` | exit 0 |
| `go test -race -short` over all packages but `internal/desktop` | all `ok`, exit 0 |
| vitest | 165 files, 3108 tests passed |
| `tsc --noEmit` and frontend build | pass |
| `check-traceability-paths.sh`, `check-brand.sh`, `check-share-removal.sh` | OK |
| `go.mod`, `go.sum` against `2e50bb7e` | unchanged |

- `internal/daemon` with `-race`: 249.6 s before the plan, 250.0 s after Task 1, 246.1 s in the final full run.
- Root package: about 26 s before the leak tests, 69.5 s in the final full run. `TestSecretsNowhere` alone takes 39 s.
- The leak test was also checked against a real fault: with the save code temporarily writing each secret to the temporary folder, it failed naming the password, the passphrase and the key file. The fault was removed.

## Deviations from Plan

### Process

1. **Task 1 has no failing-test commit.** The code was written before `key_test.go`. Tasks 2 and 3 followed test-first where it applies.
2. **`TestSaveQuestion_ConnectionDeleted` passed as soon as it was written**, because Task 1 had already made a save after a delete write nothing.
3. **The Task 3 commit was amended once**, before any push, for a `gofmt` comment alignment.

### Auto-fixed Issues

**1. [Rule 2 - Missing critical] The accept line could be read after the key was looked up**
- **Found during:** Task 1
- **Fix:** when key naming is on, `LocalCommand` also echoes a mark to stderr; the supervisor waits up to 1 s for it.
- **Files:** `internal/sshconn/link.go`, `run.go` (commit `ccef7542`)

**2. [Rule 1 - Bug] A new test lost its connection list**
- **Found during:** Task 2
- **Issue:** `fakeShareDaemon` moves `HOME`, so `TestSavedSignIn_OutdatedService` read no items.
- **Fix:** the test restores `HOME` (commit `d0301052`).

### How the leak test differs from a literal reading of the plan

- **ssh's environment:** macOS shows no environment for its own programs in `ps`, so the scratch ssh config dumps it to a searched file through `Match exec`.
- **Handoff session frame:** the test encodes the same content (`Hub.Export` plus the session's details). It does not call the daemon's private frame writer.
- **Hubs, replays and share frames** are reread for the tabs of the current sign-in kind only. Terminal output, the log, the folders, the socket record and process samples cover all tabs.

### Files

- Touched beyond the plan's list: `internal/testutil/sshd.go`, `internal/sshconn/testmain_test.go`, `internal/sshconn/askpass_test.go`, `internal/daemon/ssh_question_peer.go`, `testmain_test.go`.
- Listed but unchanged: `link_test.go`, `run_test.go`, `target_test.go`, `internal/daemon/ssh.go`, `ssh_test.go`, `App.saveSignIn.test.tsx`, both `models.ts` (they hold none of the hand-written result types).
- Extra tests: `TestKey_CantOpen`, `TestSaveQuestion_Unusable`.

## What the Owner May Notice

- While a saved key is used, that tab does not use their own ssh agent and forwards no agent.
- With Authentication on Automatic and a saved key, the default `~/.ssh/id_*` files are not tried.
- A PEM-encrypted key with no `.pub` file beside it is never named by ssh, so it is never offered for saving.
- The sheet's "Those details have changed" compares the connection's own fields. A change made only in `~/.ssh/config` is not shown there, although the saved item is still refused at sign-in.

## Not Proven

- How the real Keychain answers note reads and deletes, locked or after an update (M-263).
- A saved key served by the installed service under launchd (M-265).
- No secret anywhere on a running Mac (M-264).
- The look of the new line and confirms (M-266).
- A real jump host (M-262, unchanged).

## Known Stubs

None.

## Next Phase Readiness

29-06 can run M-258 to M-266 in the portty-test VM on a signed build. CRED-02 to CRED-07 stay open until then.

## Self-Check: PASSED
