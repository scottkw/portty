---
phase: 29-reconnect-and-saved-credentials
reviewed: 2026-12-29T09:35:00Z
depth: deep
files_reviewed: 55
files_reviewed_list:
  - app_ssh.go
  - app_ssh_secrets_test.go
  - main.go
  - frontend/src/App.tsx
  - frontend/src/components/ConnectionSheet.tsx
  - frontend/src/components/SaveSignInBanner.tsx
  - frontend/src/components/SessionEndedBanner.tsx
  - frontend/src/components/Sidebar.tsx
  - frontend/src/components/TerminalPanel.tsx
  - frontend/src/components/WebShareSessionView.tsx
  - frontend/src/components/__tests__/App.saveSignIn.test.tsx
  - frontend/src/components/__tests__/TerminalPanel.sshLink.test.tsx
  - frontend/src/lib/connections.ts
  - frontend/src/lib/relayClient.ts
  - frontend/src/lib/signInCopy.ts
  - frontend/src/style.css
  - internal/daemon/api.go
  - internal/daemon/client.go
  - internal/daemon/engine.go
  - internal/daemon/handoff_test.go
  - internal/daemon/share.go
  - internal/daemon/ssh.go
  - internal/daemon/ssh_question.go
  - internal/daemon/ssh_question_peer.go
  - internal/daemon/ssh_question_test.go
  - internal/daemon/ssh_test.go
  - internal/daemon/types.go
  - internal/keychain/keychain.go
  - internal/keychain/keychain_darwin.go
  - internal/pty/adopt_test.go
  - internal/pty/session.go
  - internal/relay/handoff_state.go
  - internal/relay/hub.go
  - internal/relay/link.go
  - internal/relay/protocol.go
  - internal/relay/server.go
  - internal/sshconn/askpass.go
  - internal/sshconn/askpass_test.go
  - internal/sshconn/catalog.go
  - internal/sshconn/key.go
  - internal/sshconn/key_test.go
  - internal/sshconn/knownhosts.go
  - internal/sshconn/link.go
  - internal/sshconn/link_test.go
  - internal/sshconn/run.go
  - internal/sshconn/signin.go
  - internal/sshconn/signin_test.go
  - internal/sshconn/target.go
  - internal/sshconn/testmain_test.go
  - internal/sshconn/wrapper.go
  - internal/testutil/sshd.go
  - internal/webserver/server.go
  - internal/webserver/ssh_link_test.go
  - internal/webserver/ssh_question.go
  - internal/webserver/ssh_question_test.go
findings:
  critical: 1
  warning: 3
  info: 4
  total: 8
  necessity: 0
status: resolved
---

# Phase 29: Code Review Report

**Reviewed:** 2026-12-29T09:35:00Z
**Depth:** deep
**Files Reviewed:** 55 (of 80 changed; the rest is listed under "Not reviewed")
**Status:** resolved (see "Resolution")

## Resolution

| Finding | What was done |
|---|---|
| CR-01 | Fixed: any number of prefixes counts. `TestLossLine` has ssh's real line, and `TestRun_WriteFails` makes a real ssh print it. |
| WR-01 | Fixed in two parts. Under Automatic the default key files are named again after the saved key (`TestDefaultKeys`). When the server takes nothing, the tab says that the saved key wasn't accepted and where to remove it (`TestKey_RejectedAndNothingElse`). Keys held only by the user's agent stay out while a key is saved: accepted limit, told to the owner. |
| WR-02 | Fixed: a question for a new password drops the one typed before (`TestSignIn_PasswordReplaced`). |
| WR-03 | Fixed: the caller must also be Portty's own program and write to a pipe that this ssh reads. `TestAskpass_ConfigCommand` fails when either check is taken out. |
| IN-01 | Fixed: the note names the key's own file. |
| IN-02 | Accepted: what a late write stores is what the user asked to save, and the sheet shows it. |
| IN-03 | Fixed: until the answer is there, or without one, the confirm says that anything saved is also removed. |
| IN-04 | Fixed: the wait for the key's release ends when the window loses the focus. |

## Summary

Scope: `git diff 42674d64..HEAD` without `.planning/`, HEAD `c2d97db5`.

The link state, the save question's routes, the handoff paths and the exec with its signals hold up. I looked for lock order problems, unbounded waits, lost signals and stale answers there and found none that I can back with a scenario.

The problems are in how the supervisor reads ssh:

- One of ssh's own messages for a lost link isn't recognised, so a really lost tab ends and its history goes (CR-01).
- A saved private key can shut out the keys that do work (WR-01).
- A password that was just replaced is offered for saving (WR-02).
- A line in the ssh config can have the saved password written to a file (WR-03).

CR-01, WR-01, WR-02, WR-03 and IN-01 were **reproduced** with throwaway tests. Those tests ran the real supervisor and `/usr/bin/ssh` through the `PORTTY_TEST_SSH_DIR` seam against servers on 127.0.0.1. They were added with `go test -overlay`, so nothing in the repo changed. IN-02 to IN-04 are **reasoned** from the code.

## Narrative Findings (AI reviewer)

## Critical Issues

### CR-01: A link that fails while ssh is writing isn't called lost, and the tab ends with its history

**Classification:** BLOCKER
**File:** `internal/sshconn/link.go:116` (used at `internal/sshconn/run.go:224`); the test that hides it is `internal/sshconn/link_test.go:211`
**Evidence:** reproduced

**Issue:** When ssh's own write fails, macOS's ssh prints two prefixes:

```
client_loop: ssh_packet_write_poll: Connection to UNKNOWN port 65535: Broken pipe
```

The last pattern in `lossLines` is `^[A-Za-z0-9_]+: Connection to .+ port \d+: `. It allows one prefix only, so the line doesn't match, `said.lost` stays false, and `Run` takes the `default` branch.

What the test showed: a tab was signed in through a `ProxyCommand` that then stopped reading, and one key was typed. The tab said "Portty: ssh ended with an error. Press Return to close this tab." Return ended the session with 255. There was no "connection lost", no Reconnect button, and the history was gone. The link state stays `up`, so remote viewers get no banner either. The next Return, from anyone, removes the tab.

`strings /usr/bin/ssh` has the format `%s: ssh_packet_write_poll`, and the same code runs for a direct TCP connection. There the line comes when a write fails before a read does. A Mac that loses its address (Wi-Fi change, Tailscale going down) is a likely case. I reasoned that one and did not reproduce it.

`TestLossLine` says it checks ssh's exact forms, but it uses `ssh_packet_write_poll: Connection to …`, a line ssh doesn't print. It therefore passes with the bug in place.

**Fix:** allow more than one prefix.

```go
regexp.MustCompile(`^(?:[A-Za-z0-9_]+: )+Connection to .+ port \d+: `),
```

With this change the reproduction ends in "connection lost", and `TestLossLine`, `TestRun_NotLost` and `TestRun_EndsBeforeSignIn` still pass. Correct the form in `TestLossLine` to `client_loop: ssh_packet_write_poll: Connection to %s port %d: Broken pipe`. Add a run test with a proxy that closes its input.

## Warnings

### WR-01: With Authentication Automatic, a saved key that no longer works shuts out the agent and the default keys

**Classification:** WARNING
**File:** `internal/sshconn/key.go:257-260`, called from `internal/sshconn/run.go:283-285`
**Evidence:** reproduced for the agent; the default keys shown with `ssh -G`

**Issue:** When a saved key exists for the connection, ssh always gets `IdentityAgent=<Portty's socket>`, `IdentitiesOnly=yes` and `-i saved-key.pub`. For a connection without a chosen key file this has two effects:

- The user's own agent is replaced.
- ssh drops its default keys, because an `-i` was given. With these options `ssh -G` lists only the given file. Without them it lists `~/.ssh/id_rsa`, `id_ed25519` and so on.

Scenario: the user saves `~/.ssh/id_ed25519` under Automatic, later makes a new key and replaces the old one on the server. Plain ssh works. Every new tab and every Reconnect in Portty offers only the old key and ends with `Permission denied (publickey).`

In the test, the same connection signed in through the agent without a saved key, and failed once a stale key was saved. Nothing in the tab points to the saved key, because a refused key has no line by design. The way out is Remove in the sheet on the hosting Mac, which is the one nobody sits at. UI-SPEC section 4 says ssh goes on to its next method; here its next keys are gone.

**Fix:** keep the fallbacks for Automatic. `evaluate` already runs `ssh -G`, so let it also collect the `identityfile` lines and pass the existing ones as further `-i` options after `saved-key.pub`. Keys held only in the user's agent stay out even then, so also say in the tab when a saved key was offered and not accepted, for example "Portty: the server didn't accept the saved private key." Add a test with a refused saved key, no key file and a working agent key.

### WR-02: After a forced password change, Portty offers to save the old password

**Classification:** WARNING
**File:** `internal/sshconn/signin.go:351-371` (`answer`) and `487-488` (`toSave`)
**Evidence:** reproduced

**Issue:** `s.password` keeps the last answer to a question that is exactly a password question. When the server makes the user change an expired password in the same sign-in, the questions are `Password:`, `New password:` and `Retype new password:`. Only the first has the kind `password`, so `s.password` still holds the old one when the sign-in works.

In the test the tab asked "Save the password", the answer was Save, the outcome was `saved`, and the stored item held the old password. If one was saved before, the question even says Replace, and a right-looking press stores a password known to be dead. The next sign-in then sends a wrong password by itself, which counts as a failed login on the server. ssh's own change dialog (`…'s old password:`, `Enter …'s new password:`) goes the same way; I reasoned that part from the patterns.

**Fix:** drop the typed password when this ssh asks for a new one.

```go
// in answer, for an own question that is neither kind
if own && kind == "" && newPasswordQuestion.MatchString(req.Prompt) {
    s.keep(SecretPassword, "", nil) // what was typed before is being replaced
}
```

`newPasswordQuestion` would be something like `(?i)\bnew\b.*\bpassword\b`. Offering nothing is enough; the next sign-in asks again. One-time codes after the password must keep working (`PasswordThenCode`).

### WR-03: A command in the ssh config gets the saved password and can write it to a file

**Classification:** WARNING
**File:** `internal/sshconn/askpass.go:131-143` (`fromSSH`), `internal/sshconn/signin.go:347-362`
**Evidence:** reproduced

**Issue:** The supervisor answers from the Keychain when the helper's parent process is this attempt's ssh. ssh is also the parent of every command its config names. This config line, with a script that runs `exec "$SSH_ASKPASS" "tester@127.0.0.1's password: " > file`, was enough:

```
Match exec "exec /path/x.sh"
```

The file held the saved password in plain text before ssh had even connected. The tab showed only the normal line "signing in with the saved password". The binding check doesn't notice, because the target is unchanged. `KnownHostsCommand` should work the same way (reasoned).

The attacker must already run as this user and be able to write `~/.ssh/config` or a file it includes, which is why this isn't Critical. But the Keychain item's access list exists to keep other programs of the same user out, and this goes around it without a dialog. The plan lists T-29-02 ("another process asks the socket for the password", high) as mitigated by the parent check. `TestAskpass_OtherCaller` only tries a caller that isn't ssh's child.

**Fix:** besides the parent, check that the helper's standard output is a pipe whose other end this ssh holds (`proc_pidfdinfo` with `PROC_PIDFDPIPEINFO` gives both handles). ssh reads its helper that way, while a command that redirects the output doesn't have it. `KnownHostsCommand` also has such a pipe, but its output stays in ssh. If that is too much, record it as an accepted risk with the owner and correct T-29-02. Either way, add the config-command case as a test.

## Info

### IN-01: The sheet doesn't say that a key saved under Automatic no longer fits

**File:** `internal/sshconn/signin.go:113` and `651-654`
**Evidence:** reproduced (`SavedFor`)

**Issue:** The note stores the connection's chosen key file, which is empty under Automatic. If the connection is then switched to Key File with another path, `SavedFor` returns `Differs: false`. The sheet leaves out "Those details have changed", and for a missing file it says "The saved key is used." In the tab, `useSavedKey` compares with the path in the item and refuses the key.

**Fix:** for a key, write `t.bound.KeyFile` into the note instead of `s.keyFile`.

### IN-02: A slow Keychain can be reported as "Nothing was saved" although it was

**File:** `internal/keychain/keychain.go:73-89`, `internal/daemon/ssh_question.go:22` and `176-178`
**Evidence:** reasoned

**Issue:** There are two ways this happens:

- `bounded` gives up after 5 seconds, but the write goes on. If it succeeds later, the item exists, the banner said nothing was saved, and `undo` doesn't cover that item.
- A save makes up to three calls per kind, so with slow calls it can pass the 15 seconds the PUT waits. The answer is then `failed` while the supervisor still writes.

**Fix:** after a write that timed out, report a result that doesn't claim nothing was saved. Give the whole save one limit below `saveAnswerTimeout`.

### IN-03: The delete confirm says nothing about the Keychain while it is still being read

**File:** `frontend/src/App.tsx:1166-1169` and `1897-1898`
**Evidence:** reasoned

**Issue:** Until `SavedSignIn` answers, or when it throws, `sentence` is empty, yet Delete removes everything saved. With a Keychain that doesn't answer this takes 5 seconds or more. A user who deletes in that time gets no warning that a saved key may be Portty's only copy.

**Fix:** use the "Anything saved for it in this Mac's Keychain is also removed." sentence until the answer is there, and when it fails.

### IN-04: A key release that never arrives leaves a listener that takes the focus later

**File:** `frontend/src/components/TerminalPanel.tsx:426-431`
**Evidence:** reasoned

**Issue:** After Reconnect with a held Return, the focus waits for the `keyup` of Enter on the window. If the user switches to another app while the key is down, that `keyup` goes there. The next Enter released anywhere in Portty, for example in the rename field or a sheet, then moves the focus into this terminal.

**Fix:** also call `dropKeyUp` on the window's `blur`.

## Not reviewed

- Not read: the `TESTING.md` changes, the generated `wailsjs` files, and these tests: `app_ssh_test.go`, both changed `testmain_test.go` outside `internal/sshconn`, `internal/keychain/keychain_test.go`, `internal/relay/*_test.go`, `internal/daemon/{api,client,ssh_question_peer}_test.go`, `internal/sshconn/{catalog,knownhosts,run,target}_test.go` (`run_test.go` only for its helpers), and the frontend tests for `App.connections`, `ConnectionSheet`, `SessionEndedBanner`, `Sidebar.connections`, `connections`, `signInCopy` and `relayClient`.
- Read in part: `internal/sshconn/{link,key,signin,askpass}_test.go` and `internal/webserver/ssh_question_test.go`.
- Not run: the full Go and frontend suites, the race detector, and anything in `internal/desktop`.
- Not checkable here: the real Keychain, signed builds and updates between them, a real jump host, a second Mac, a real browser or iPhone, sleep and wake, VoiceOver. Old and new builds together were judged from the code only.

---

_Reviewed: 2026-12-29T09:35:00Z_
_Reviewer: Claude (gsd-code-reviewer)_
_Depth: deep_
