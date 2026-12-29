---
phase: 29-reconnect-and-saved-credentials
verified: 2026-12-29T12:21:36Z
status: human_needed
score: 22/26 must-haves verified
covered_files: [".planning/phases/29-reconnect-and-saved-credentials/29-01-PLAN.md", ".planning/phases/29-reconnect-and-saved-credentials/29-01-SUMMARY.md", ".planning/phases/29-reconnect-and-saved-credentials/29-02-PLAN.md", ".planning/phases/29-reconnect-and-saved-credentials/29-02-SUMMARY.md", ".planning/phases/29-reconnect-and-saved-credentials/29-03-PLAN.md", ".planning/phases/29-reconnect-and-saved-credentials/29-03-SUMMARY.md", ".planning/phases/29-reconnect-and-saved-credentials/29-04-PLAN.md", ".planning/phases/29-reconnect-and-saved-credentials/29-04-SUMMARY.md", ".planning/phases/29-reconnect-and-saved-credentials/29-05-PLAN.md", ".planning/phases/29-reconnect-and-saved-credentials/29-05-SUMMARY.md", ".planning/phases/29-reconnect-and-saved-credentials/29-06-PLAN.md", ".planning/phases/29-reconnect-and-saved-credentials/29-06-SUMMARY.md", "TESTING.md", "app_ssh.go", "app_ssh_secrets_test.go", "app_ssh_test.go", "frontend/src/App.tsx", "frontend/src/components/ConnectionSheet.tsx", "frontend/src/components/SaveSignInBanner.tsx", "frontend/src/components/SessionEndedBanner.tsx", "frontend/src/components/Sidebar.tsx", "frontend/src/components/TerminalPanel.tsx", "frontend/src/components/WebShareSessionView.tsx", "frontend/src/components/__tests__/App.connections.test.tsx", "frontend/src/components/__tests__/App.saveSignIn.test.tsx", "frontend/src/components/__tests__/ConnectionSheet.test.tsx", "frontend/src/components/__tests__/SessionEndedBanner.test.tsx", "frontend/src/components/__tests__/Sidebar.connections.test.tsx", "frontend/src/components/__tests__/TerminalPanel.sshLink.test.tsx", "frontend/src/components/__tests__/style.redesign.test.ts", "frontend/src/lib/__tests__/connections.test.ts", "frontend/src/lib/__tests__/signInCopy.test.ts", "frontend/src/lib/connections.ts", "frontend/src/lib/relayClient.test.ts", "frontend/src/lib/relayClient.ts", "frontend/src/lib/signInCopy.ts", "frontend/src/style.css", "frontend/src/wailsjs/go/main/App.d.ts", "frontend/src/wailsjs/go/main/App.js", "frontend/src/wailsjs/wailsjs/go/models.ts", "internal/attach/loop.go", "internal/attach/loop_test.go", "internal/daemon/api.go", "internal/daemon/api_test.go", "internal/daemon/client.go", "internal/daemon/client_test.go", "internal/daemon/engine.go", "internal/daemon/handoff_test.go", "internal/daemon/share.go", "internal/daemon/ssh.go", "internal/daemon/ssh_question.go", "internal/daemon/ssh_question_peer.go", "internal/daemon/ssh_question_peer_test.go", "internal/daemon/ssh_question_test.go", "internal/daemon/ssh_test.go", "internal/daemon/testmain_test.go", "internal/daemon/types.go", "internal/keychain/keychain.go", "internal/keychain/keychain_darwin.go", "internal/keychain/keychain_test.go", "internal/pty/adopt_test.go", "internal/pty/session.go", "internal/relay/handoff_state.go", "internal/relay/handoff_state_test.go", "internal/relay/hub.go", "internal/relay/link.go", "internal/relay/link_test.go", "internal/relay/protocol.go", "internal/relay/protocol_test.go", "internal/relay/server.go", "internal/sshconn/askpass.go", "internal/sshconn/askpass_darwin.go", "internal/sshconn/askpass_test.go", "internal/sshconn/catalog.go", "internal/sshconn/catalog_test.go", "internal/sshconn/key.go", "internal/sshconn/key_test.go", "internal/sshconn/knownhosts.go", "internal/sshconn/knownhosts_test.go", "internal/sshconn/link.go", "internal/sshconn/link_test.go", "internal/sshconn/run.go", "internal/sshconn/run_test.go", "internal/sshconn/signin.go", "internal/sshconn/signin_test.go", "internal/sshconn/target.go", "internal/sshconn/target_test.go", "internal/sshconn/testmain_test.go", "internal/sshconn/wrapper.go", "internal/statusbar/bar.go", "internal/testutil/sshd.go", "internal/webserver/server.go", "internal/webserver/ssh_link_test.go", "internal/webserver/ssh_question.go", "internal/webserver/ssh_question_test.go", "main.go", "testmain_test.go"]
covered_digest: "v4:sha256:b0c3261fa5fd79eecccb708bd8c17c3f3ba73282f4282f5f3b14e7b1f6cda974"
behavior_unverified: 0
overrides_applied: 0
human_verification:
  - test: "owner-iphone (M-259). With a v3.0 test build, share an SSH tab, let the server's network go away, and press Reconnect once on the real iPhone."
    expected: "The press brings a new shell in the same tab. The iPhone never asks to save. Also: 'SSH connection lost.' shows before the press, the button is finger sized and no keyboard jumps up."
    why_human: "Only a phone-size Safari window was used. SSHT-07 stays open until this passes."
  - test: "owner-other-mac (M-259, M-261). Press Reconnect once in the app on the other Mac. On the other Mac also type a password at a fresh sign-in and press Save Password."
    expected: "The press brings a new shell in the same tab. The other Mac asks whether to save, names the Mac that runs the tab, and the next connect there needs no typing."
    why_human: "No second Mac. The share route was only called by hand (peer-save PARTIAL). SSHT-07 stays open until this passes."
  - test: "owner-sleep (M-258, and M-257's wake case). Close the hosting Mac's lid for five minutes with an SSH tab open to a connection with a saved password, then open it and press Reconnect."
    expected: "After the lid the tab says that the connection is lost within about a minute, or is still alive; after Reconnect it signs in by itself, or says that the Keychain is locked and lets the password be typed."
    why_human: "No guest can sleep (cut-sleep and keychain-after-wake PARTIAL)."
  - test: "Local Network: with a saved connection to another machine on the LAN, lose the link and press Reconnect. Note whether macOS asks about Local Network access and whether the sign-in works."
    expected: "No question that nobody could click on an unattended Mac, and the new shell comes."
    why_human: "localnet-reconnect is PARTIAL (no sign-in to another machine). None of the three owner lines in 29-RESULTS.md names it; M-259 step 4 does."
  - test: "Review the 25 plan prohibitions (table 'Prohibitions'), all still 'status: unresolved' with no verification tier."
    expected: "The owner accepts or rejects the non-authoritative verdicts."
    why_human: "unverified-prohibition - human review recommended."
  - test: "Accept, or have corrected, the look-dark row: it says PASS, but the passphrase-only and Replace banners were seen in Light only."
    expected: "Row or 'Unproven' list names the two, or the owner accepts it as is."
    why_human: "Decision about a result record."
---

# Phase 29: Reconnect and Saved Credentials Verification Report

**Phase Goal:** An SSH tab on an unattended Mac survives a lost link. The user brings it back from wherever they are watching, without typing a password if they chose to save it, and the saved secret goes nowhere but to `ssh`.
**Verified:** 2026-12-29T12:21:36Z
**Status:** human_needed
**Re-verification:** No - initial verification

No gap in the code was found. What is open needs the owner's hardware, plus a few record errors to fix (Warnings).

## Goal Achievement

### Observable Truths: roadmap success criteria

| # | Truth | Status | Evidence |
|---|---|---|---|
| 1 | "Connection lost" within about a minute in every viewer, history kept, also in full-screen programs; `exit` ends the session | VERIFIED | `internal/sshconn/link.go`, `run.go` (lost only after sign-in, status 255 and a loss line), keepalive 15 s x 3 in `wrapper.go`. vm-link.log: 20 to 28 s. `TestSSHLink_EndToEnd`, `TestRun_NotLost`, `TestHubLink_*`. Another Mac and a real iPhone: owner checks. |
| 2 | Reconnect from the app, another Mac, browser or iPhone; two presses start one connection; lost tab survives an update | UNCERTAIN | Code and VM good: `relay/link.go` `RequestReconnect`, frame 0x14 in `relay/server.go` and `webserver/server.go`, `pty.Session.Wake`; `TestSSHLink_TwoPressesAndReturn`, `_LatePress`, `TestHandoff_LostSSHSession`; vm-viewers.log. Another Mac and iPhone never run. |
| 3 | Save only after a successful sign-in, off until pressed, key per connection; used with window quit, screen locked, after update | VERIFIED | `signin.go` `signedIn`/`toSave`/`save`, `key.go`. vm-signin.log and vm-secrets.log on Developer ID signed builds (not notarized). `TestSaveQuestion_OnlyAfterSuccess`, `_Handoff`, `TestKey_SignInWithoutFile`. |
| 4 | Changed details or a rejected secret ask again without a loop; remove; delete says what else goes | VERIFIED | `binding.equal`, `savedRead.used` (once per attempt), `app_ssh.go` `DeleteConnection`/`RemoveSavedSignIn`, `signInCopy.ts` `deleteSentence`. `TestAskpass_RejectedOnce`, `_BindingDiffers`, `TestDeleteConnection_AllKinds`; vm-signin.log. |
| 5 | No secret in terminal, history, arguments, environment, logs or shared views; no key file; no code offered | VERIFIED | `TestSecretsNowhere`, `TestKey_NeverOnDisk`, `askpass_darwin.go` (`answersTo`), `webserver/ssh_question.go` (`fromBrowser`); vm-secrets.log. ssh's own environment can't be read on macOS (named in RESULTS). |

### Observable Truths: further plan must-haves

| # | Truth | Status | Evidence |
|---|---|---|---|
| 6 | Remote `exit 255`, normal exit and failed first try behave as in Phase 28 | VERIFIED | `TestRun_NotLost`; vm-link.log exit-normal |
| 7 | ssh's reason stays readable after vim or top | VERIFIED | `errOut` holds the lines past `modeReset`; `TestRun_ReasonReadable`; vm-link.log (see W4) |
| 8 | Next attempt that can't start says so and Return retries | VERIFIED | `TestRun_ProgramMissing` |
| 9 | Ctrl-C while the supervisor replaces itself can't end the tab | VERIFIED | `TestRun_CtrlCWhileRestarting` |
| 10 | Read-only viewer has no button and its request is dropped | VERIFIED | `TerminalPanel.tsx` (`canWrite === false`), `relay/link.go`; `TestWebShare_ReconnectFrame`, sshLink vitest |
| 11 | A late press types nothing | VERIFIED | `TestSSHLink_LatePress`; vm-viewers.log |
| 12 | Reconnect uses the connection as saved now; a deleted one can't reconnect | VERIFIED | `TestReconnect_Edited`, `_Deleted`; vm-viewers.log |
| 13 | Sidebar says disconnected; End Session says tab and history go | VERIFIED | `Sidebar.tsx`; vm-viewers.log deleted |
| 14 | Older viewer, service or supervisor loses only the button | VERIFIED | `TestSSHLink_OldService`, `TestHubState_LinkCompat` |
| 15 | A saved password is used once per attempt, only by Portty's ssh, only for its target | VERIFIED | `fromSSH`, `answersTo`, `fromSaved` |
| 16 | Nothing stored without "save" after a working sign-in | VERIFIED | `offer()` saves on `ActionSave` only; `TestSaveQuestion_OnlyAfterSuccess` |
| 17 | An update while the question waits does not lose it | VERIFIED | `TestSaveQuestion_Handoff` |
| 18 | Locked Keychain says so quickly and leaves no dialog | VERIFIED | `keychain.go` (5 s), vm-proof.log, vm-signin.log save-locked |
| 19 | The app removes what a supervisor saved, without a dialog | VERIFIED | vm-proof.log keychain-app-delete |
| 20 | Signs in with the saved password after sleep and wake (29-02) | UNCERTAIN | Not run: keychain-after-wake PARTIAL, allowed by 29-02 |
| 21 | The question appears in the app on the owner's other Mac | UNCERTAIN | `TestPeerQuestion_TwoMacs`, `_FirstWins`, `App.saveSignIn` vitest pass; no second Mac |
| 22 | Not Now silences the tab, Never the connection; first answer wins | VERIFIED | `TestSaveQuestion_NotNow`, `_Never`, `TestPeerQuestion_FirstWins` |
| 23 | Key offered only when ssh named it; no agent forwarding with a saved key | VERIFIED | `key.go` (`ForwardAgent=no`), `TestKey_SSHNamesIt` |
| 24 | Edit Connection shows what is saved, Remove takes it all | VERIFIED | `ConnectionSheet.tsx`, `TestRemoveSavedSignIn`; vm-signin.log |
| 25 | A browser gets no question and is refused | VERIFIED | `TestPeerQuestion_BrowserRefused`; vm-signin.log |
| 26 | Every result line has evidence and what was not proven is named | UNCERTAIN | Owner lines are honestly PENDING, but see W3 |

**Score:** 22/26 truths verified (0 present, behavior-unverified)

### The four PARTIAL rows

| Row | Reason matches the log | Covered by an owner check |
|---|---|---|
| keychain-after-wake (29-02) | Yes (vm-proof.log) | Only through the owner-sleep script in 29-06-PLAN.md; see W5 |
| cut-sleep | Yes (vm-link.log) | owner-sleep |
| localnet-reconnect | Yes (vm-viewers.log) | Not named by any of the three owner lines; added above |
| peer-save | Yes (vm-signin.log) | owner-other-mac |

### Warnings (records; none blocks the goal)

| # | Where | Finding |
|---|---|---|
| W1 | `TESTING.md:1286-1288` | Five test names don't exist: `TestAskpass_EveryPasswordQuestionReachesTheTab` (1286), `TestDeleteConnection_SavedPassword` (1287, gone since 29-05), `TestAskpass_RejectedSavedPassword`, `_ChangedHost`, `_LockedKeychain` (1288; the nearest real ones, `_RejectedOnce`, `_BindingDiffers`, `_KeychainLocked`, pass). The traceability script checks paths only. |
| W2 | `TESTING.md:3284` | M-263 passes when "the locked Keychain says it couldn't check" and "the delete keeps the record when the Keychain is locked". The opposite was seen (remove-locked: list and delete work while locked), yet M-263 is recorded PASS. The criteria need rewording. |
| W3 | `29-RESULTS.md:63` | look-dark is PASS, but vm-look.log says the passphrase-only and Replace banners were seen in Light only. Neither the row nor "Unproven" says so. |
| W4 | `29-RESULTS.md:27` | cut-fullscreen killed the server's sshd process. The 29-06 must-have asks for a real network cut also inside vim and top. The log says how; the row does not. The reset path is the same code for any loss. |
| W5 | `TESTING.md:3239-3241`, `29-RESULTS.md:68` | owner-sleep is filed under M-258 only. Neither M-258's steps nor the row mention the saved-password sign-in after wake, which only the 29-06-PLAN.md human-check asks for. |

### Required Artifacts and Key Links

| Artifact / link | Status |
|---|---|
| `internal/sshconn/{link,target,askpass,askpass_darwin,signin,key}.go`, `internal/keychain/*` | VERIFIED: substantive and used by `run.go`, `main.go`, `app_ssh.go` |
| `internal/daemon/{ssh,ssh_question,ssh_question_peer}.go`, `internal/webserver/ssh_question.go`, `internal/relay/link.go` | VERIFIED: routes registered, hub wired for new and adopted sessions (`engine.go:285,399`) |
| `internal/statusbar/bar.go` `KeepRegion` used in `internal/attach/loop.go` | VERIFIED |
| `frontend/src` banner, `signInCopy.ts`, `TerminalPanel.tsx`, `App.tsx` | VERIFIED: `onLink` to banner, `sendReconnect`, `SSHSaveQuestion`/`AnswerSSHSave` to real daemon calls; no static data |

### Behavioral Spot-Checks

Targeted runs only (full suites were running in the main session). All named Go tests in the tables above were run and passed, as did the `TerminalPanel.sshLink` and `App.saveSignIn` vitest files (25 tests). Probe execution: none declared. `tests/check-traceability-paths.sh` and `tests/check-brand.sh` pass.

### Requirements Coverage

| Requirement | Marked | Assessment |
|---|---|---|
| SSHT-06 | Complete | Satisfied (other Mac and iPhone display still to be seen) |
| SSHT-07 | Pending | Correct: open until owner-iphone and owner-other-mac |
| SSHT-08 | Complete | Satisfied |
| CRED-02, 03, 04, 05, 06, 07 | Complete | Satisfied |
| SFTP-13 | Pending, Phase 30 | Nothing due here; Phase 29 only reworded it, and the new wording is in REQUIREMENTS.md |

No orphaned requirement. ROADMAP, STATE, REQUIREMENTS and RESULTS agree on what is open.

### Anti-Patterns Found

No TODO, FIXME, XXX or TBD in the phase's changed files, and no stubs. The `shortcut:` comments are recorded limits.

### Prohibitions (judgment tier, NON-AUTHORITATIVE, unverified-prohibition - human review recommended)

| Plan | Prohibitions | Verdict from reading the code and logs |
|---|---|---|
| 29-01 (3) | no reconnect without Return; "lost" only with all three signs; no Keychain in that plan | Holds (the third is history; the Reconnect button of 29-03 is the intended second way) |
| 29-02 (5) | no secret outside ssh and Keychain; no dialog, no write after a failed read; no real Keychain or build on this Mac; answer only our ssh; no PASS for a partial proof | Holds; "no build started on this Mac" can't be checked from the repo |
| 29-03 (4) | no typed-input button; no read-only request or chosen target; no names in link state; no signal to a reaped pid | Holds |
| 29-04 (4) | browsers shut out; no secret or names in the question; no default save; no offer for config hosts | Holds |
| 29-05 (4) | no key on disk; no forwarding; touch only Portty's items; never "Nothing is saved" on a failed read | Holds |
| 29-06 (5) | host untouched; no push or tag; no password in a macOS dialog; no secret or home path in the repo; no PASS for a partial check | No `v2.9*` tag, brand gate clean; host and dialog claims rest on the logs; the last one is doubtful for look-dark (W3) |

### Gaps Summary

None in the code. Open: three owner hardware checks, the Local Network question, and the record errors W1 to W5. Editing `TESTING.md` makes `covered_digest` stale, so re-run `verification.fingerprint` after such fixes.

### Resolution (main session, 2026-12-29)

W1 to W5 are corrected in `TESTING.md` and `29-RESULTS.md`. W1: the names now exist, and the row of the replaced delete test is gone (`TestDeleteConnection_AllKinds` covers it). W2: M-263 has corrected criteria and says that they were changed after the run. W3 and W4: the rows and "Unproven" name what was not seen. W5: M-258 and owner-sleep include the saved sign-in after the wake, owner-other-mac the Local Network question. The owner's checks stay open, and so does SSHT-07. The score is the verifier's and was not changed.

---

_Verified: 2026-12-29T12:21:36Z_
_Verifier: Claude (gsd-verifier)_
