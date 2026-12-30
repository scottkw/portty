---
phase: 30-sftp-browser-and-transfers
verified: 2026-12-30T10:14:07Z
status: human_needed
score: 57/59 must-haves verified
covered_files: [".planning/phases/30-sftp-browser-and-transfers/30-01-PLAN.md", ".planning/phases/30-sftp-browser-and-transfers/30-01-SUMMARY.md", ".planning/phases/30-sftp-browser-and-transfers/30-02-PLAN.md", ".planning/phases/30-sftp-browser-and-transfers/30-02-SUMMARY.md", ".planning/phases/30-sftp-browser-and-transfers/30-03-PLAN.md", ".planning/phases/30-sftp-browser-and-transfers/30-03-SUMMARY.md", ".planning/phases/30-sftp-browser-and-transfers/30-04-PLAN.md", ".planning/phases/30-sftp-browser-and-transfers/30-04-SUMMARY.md", ".planning/phases/30-sftp-browser-and-transfers/30-05-PLAN.md", ".planning/phases/30-sftp-browser-and-transfers/30-05-SUMMARY.md", ".planning/phases/30-sftp-browser-and-transfers/30-06-PLAN.md", ".planning/phases/30-sftp-browser-and-transfers/30-06-SUMMARY.md", ".planning/phases/30-sftp-browser-and-transfers/30-07-PLAN.md", ".planning/phases/30-sftp-browser-and-transfers/30-07-SUMMARY.md", ".planning/phases/30-sftp-browser-and-transfers/30-08-PLAN.md", ".planning/phases/30-sftp-browser-and-transfers/30-08-SUMMARY.md", ".planning/phases/30-sftp-browser-and-transfers/30-09-PLAN.md", ".planning/phases/30-sftp-browser-and-transfers/30-09-SUMMARY.md", "TESTING.md", "THIRD_PARTY_NOTICES.txt", "app.go", "app_sftp.go", "app_sftp_test.go", "app_ssh.go", "app_ssh_secrets_test.go", "app_ssh_test.go", "app_test.go", "app_update.go", "app_update_test.go", "dropped_darwin.go", "dropped_darwin.m", "frontend/src/App.tsx", "frontend/src/__tests__/style.tokens.test.ts", "frontend/src/components/ConflictDialog.tsx", "frontend/src/components/ConnectionsGroup.tsx", "frontend/src/components/FilePane.tsx", "frontend/src/components/MoveDialog.tsx", "frontend/src/components/PermissionsDialog.tsx", "frontend/src/components/PreviewPanel.tsx", "frontend/src/components/QuitConfirmModal.tsx", "frontend/src/components/RegenerateKeyModal.tsx", "frontend/src/components/SftpSignInDialog.tsx", "frontend/src/components/SftpTab.tsx", "frontend/src/components/SharePopover.tsx", "frontend/src/components/Sidebar.tsx", "frontend/src/components/TabBar.tsx", "frontend/src/components/TransferDetailsDialog.tsx", "frontend/src/components/TransferList.tsx", "frontend/src/components/__tests__/App.connections.test.tsx", "frontend/src/components/__tests__/App.daemon-recovered.test.tsx", "frontend/src/components/__tests__/App.nav.test.tsx", "frontend/src/components/__tests__/App.saveSignIn.test.tsx", "frontend/src/components/__tests__/App.sftp.test.tsx", "frontend/src/components/__tests__/App.test.tsx", "frontend/src/components/__tests__/ConflictDialog.test.tsx", "frontend/src/components/__tests__/FilePane.test.tsx", "frontend/src/components/__tests__/MoveDialog.test.tsx", "frontend/src/components/__tests__/PermissionsDialog.test.tsx", "frontend/src/components/__tests__/QuitConfirmModal.test.tsx", "frontend/src/components/__tests__/RegenerateKeyModal.test.tsx", "frontend/src/components/__tests__/SftpSignInDialog.test.tsx", "frontend/src/components/__tests__/SftpTab.delete.test.tsx", "frontend/src/components/__tests__/SftpTab.drag.test.tsx", "frontend/src/components/__tests__/SharePopover.test.tsx", "frontend/src/components/__tests__/Sidebar.connections.test.tsx", "frontend/src/components/__tests__/Sidebar.test.tsx", "frontend/src/components/__tests__/TransferDetailsDialog.test.tsx", "frontend/src/components/__tests__/TransferList.test.tsx", "frontend/src/components/__tests__/appHarness.ts", "frontend/src/lib/__tests__/fileList.test.ts", "frontend/src/lib/__tests__/formatSize.test.ts", "frontend/src/lib/__tests__/paneDrag.test.ts", "frontend/src/lib/connections.ts", "frontend/src/lib/fileList.ts", "frontend/src/lib/formatSize.ts", "frontend/src/lib/paneDrag.ts", "frontend/src/lib/shareCopy.ts", "frontend/src/style.css", "frontend/src/wailsjs/go/main/App.d.ts", "frontend/src/wailsjs/go/main/App.js", "frontend/src/wailsjs/runtime/runtime.js", "go.mod", "go.sum", "internal/daemon/attach_viewers_test.go", "internal/daemon/client.go", "internal/daemon/desktop_share_api_test.go", "internal/daemon/engine.go", "internal/daemon/files_removed_test.go", "internal/daemon/handoff.go", "internal/daemon/share.go", "internal/daemon/ssh.go", "internal/daemon/ssh_question_test.go", "internal/daemon/ssh_test.go", "internal/daemon/types.go", "internal/sftptab/answers.go", "internal/sftptab/chmod.go", "internal/sftptab/chmod_test.go", "internal/sftptab/delete.go", "internal/sftptab/delete_test.go", "internal/sftptab/folder.go", "internal/sftptab/folder_test.go", "internal/sftptab/last.go", "internal/sftptab/local.go", "internal/sftptab/manage.go", "internal/sftptab/manage_test.go", "internal/sftptab/names.go", "internal/sftptab/names_test.go", "internal/sftptab/place.go", "internal/sftptab/remote.go", "internal/sftptab/remote_test.go", "internal/sftptab/tab.go", "internal/sftptab/tab_test.go", "internal/sftptab/taken.go", "internal/sftptab/taken_test.go", "internal/sftptab/transfer.go", "internal/sftptab/transfer_test.go", "internal/sftptab/write.go", "internal/sftptab/write_test.go", "internal/sshconn/askpass.go", "internal/sshconn/askpass_darwin.go", "internal/sshconn/catalog.go", "internal/sshconn/key.go", "internal/sshconn/knownhosts.go", "internal/sshconn/link.go", "internal/sshconn/link_test.go", "internal/sshconn/run.go", "internal/sshconn/sftp.go", "internal/sshconn/sftp_test.go", "internal/sshconn/signin.go", "internal/sshconn/start.go", "internal/sshconn/target.go", "internal/sshconn/target_test.go", "internal/sshconn/validate.go", "internal/sshconn/validate_test.go", "internal/testutil/sshd.go", "internal/updater/install.go", "internal/updater/selfinstall_test.go", "internal/updater/service.go", "internal/webserver/files_removed_test.go", "main.go", "scripts/sign-bundle.sh", "scripts/verify-bundle.sh", "spike/icloud/build.sh", "tests/verify-bundle.test.sh", "trash_darwin.go", "trash_darwin.m"]
covered_digest: "v4:sha256:62eaa57853ba685385d4bbfee25776c7d2a12a16c9504bc8a8f52b61c3a0baaf"
behavior_unverified: 0
overrides_applied: 0
human_verification:
  - test: "owner-server (M-277, step 1). Open SFTP to one of your own servers, over the internet and through a jump host if there is one. Upload a folder, download it to another place, compare the two, and delete the uploaded one."
    expected: "The files arrive whole and only the uploaded folder is gone."
    why_human: "The owner's servers. Waits for the first official v3.0 test build by the owner's decision."
  - test: "owner-iphone (M-277, step 2). With an SFTP tab open and an SSH tab shared, open the share on the iPhone."
    expected: "The iPhone shows only the shared terminal."
    why_human: "Only Safari at 390 points was used. Waits for the first official v3.0 test build."
  - test: "owner-finder (M-277, step 3). Drag with the trackpad between the panes and from Finder, in a full-screen window, and drop a file from Finder on a terminal tab."
    expected: "A drag lands where the ring is; a drop on a terminal does what it always did."
    why_human: "The VM has no trackpad. Waits for the first official v3.0 test build."
  - test: "Review the 35 plan prohibitions (table 'Prohibitions'), all still 'status: unresolved' with no verification tier."
    expected: "The owner accepts or rejects the non-authoritative verdicts."
    why_human: "unverified-prohibition - human review recommended."
  - test: "Accept the two PARTIAL rows of 30-RESULTS.md: VoiceOver doesn't say 'n of N' in a file list, and allowing a folder in System Settings was not tried."
    expected: "The owner accepts them as they are, or asks for a follow-up."
    why_human: "Decision about a known limit. Neither row breaks a success criterion."
---

# Phase 30: SFTP Browser and Transfers Verification Report

**Phase Goal:** The user moves and manages files on any saved server from a two-pane tab, and can trust that nothing is overwritten, half-written or deleted without being asked.
**Verified:** 2026-12-30T10:14:07Z, at commit 3d765e1e
**Status:** human_needed
**Re-verification:** No - initial verification

No gap was found. The five success criteria hold in the code, in tests run at this commit and on signed builds in the VM. What is open needs the owner.

## Goal Achievement

### Observable Truths: roadmap success criteria

| # | Truth | Status | Evidence |
|---|---|---|---|
| 1 | SSH terminal or SFTP tab from a saved connection; path bar, sorting, hidden files, multi-select, keys and context menu in both panes; 10,000 items stay usable | VERIFIED | `ConnectionsGroup.tsx`, `App.tsx` `openSFTP`, `FilePane.tsx`, `lib/fileList.ts`. FilePane, App.sftp and Sidebar.connections vitest pass. vm-look.log: look-light, look-dark, keys, list-10000, list-12000. |
| 2 | Upload and download by button, drag and Finder drop, larger than memory; progress, cancel one or all, retry; one failure stops nothing else | VERIFIED | `transfer.go`, `folder.go`, `paneDrag.ts`, `TransferList.tsx`. `TestTransfers_*`, `TestFolder_*`, `TestUploadDropped`, `TestWrite_BigFile` pass. vm-transfers.log (5.7 GB with 4 GB of memory, app at most 45 MB), vm-folders.log, vm-manage.log. |
| 3 | Replace, Skip, Keep Both with Apply to all; rename, move, new folder never overwrite; Trash; counted remote delete that leaves link targets alone; permissions; no partial file under the real name | VERIFIED | `write.go` (part file, copy, check, commit), `place.go`, `taken.go`, `manage.go`, `delete.go`, `chmod.go`. `TestWrite_*`, `TestManage_*`, `TestDelete_*`, `TestChmod`, `TestTrash` pass. vm-transfers.log, vm-rechecks.log, vm-manage.log. |
| 4 | Errors inline; Reconnect to the same folder; changed host key stops SFTP and SSH, also with checking turned off | VERIFIED | `sshconn/{start,sftp,knownhosts,wrapper}.go`: one preparation for both kinds of tab. `TestSFTP_ChangedHostKey`, `TestRun_ChangedHostKeyStops`, `TestTab_*` pass. vm-signin.log: changed-key, changed-key-jump, cut-reconnect. |
| 5 | Crafted names write nowhere else; no way to SFTP, the connection list or a saved credential from a browser, iPhone or another Mac | VERIFIED | `names.go`; files on the Mac are made relative to an open folder. `TestNames_*`, `TestAskpass_OtherCaller` pass. No route exists; `TestSFTP_NotInTheService` checks the imports. vm-no-way-in.log. The other Mac was a stand-in. |

### Observable Truths: plan must-haves (54)

| Plan | Truths | Verified | Main evidence besides the table above |
|---|---|---|---|
| 30-01 panes on the Mac | 5 | 5 | spike.log (six facts from a real WKWebView, before the panes were built) |
| 30-02 the server's pane | 6 | 6 | `TestSFTP_Questions`, `_CancelWhileAsked`, `_NoSubsystem`, `_ConfigCantReachIn`; `THIRD_PARTY_NOTICES.txt` and its check in `verify-bundle.sh` |
| 30-03 saved sign-ins, reconnect | 5 | 5 | `TestSFTP_SavedSignIns`, `_SavedRefused`, `_ConfigHostReadsNoKeychain`, `_NoSecretInProcess`, `TestReconnect_*` |
| 30-04 the write routine | 7 | 7 | `TestWrite_CutInTheGap`, `_NoSwapServer`, `_CancelAndCut`, `_Quarantine`, `_BigFile` |
| 30-05 folders, closing, updating | 7 | 7 | `TestFolder_Quarantine`, `_SeveralAtOnce`, `_SameName`, `_Ask`; QuitConfirmModal vitest; vm-folders.log |
| 30-06 names, moves, drags | 5 | 5 | `TestManage_NoHardLinks`, `_NewerThanTheAnswer`; SftpTab.drag and paneDrag vitest |
| 30-07 Trash, delete, permissions | 5 | 5 | `TestDelete_WhileOthersRun`, `TestCount`, `TestChmod`; SftpTab.delete vitest |
| 30-08 signed builds, first half | 7 | 6 | "No guest runs outside a check": UNCERTAIN, only the logs' on and off times say so |
| 30-09 signed builds, second half | 7 | 6 | "No guest runs outside a check, and none after this plan": UNCERTAIN, same reason |

**Score:** 57/59 truths verified (0 present, behavior-unverified). The two uncertain ones are rules for the work, not product behaviour; they need no action.

### Fixes made after the plans

Each fix is still in the code at 3d765e1e. No later commit undid one.

| Fix | Pinned by | Run here |
|---|---|---|
| ef03af84, dfe9b9e8 (bare OK answers, short reads) | `TestRemote_OKForEverything`, `TestWrite_ShortReads` | pass |
| 4e682141 (memory for ssh's error text) | `TestErrOut_HoldsTheLastOnly` | pass |
| de4f2c13 (rows belong to one server) | `TestTransfers_AnotherServer`, `TestTab_ReconnectCancelled` | pass |
| 8c2bb087 (never replace what is newer than the answer) | `TestManage_NewerThanTheAnswer`, `TestDelete_WhileOthersRun`, `TestTaken` | pass |
| 1c03c0ef, 62ee737d, ad657ea2, 6c9bf440 (panes, dialogs, scroll bar) | FilePane, MoveDialog, PermissionsDialog, style.tokens vitest | pass |
| d2ddd30c, 65789c13 (modes per folder, disks without hard links) | `TestWrite_ModesOfEachDisk`, `TestWrite_NoHardLinks`, `TestManage_NoHardLinks` | pass |
| 654a2342 (four files at once) | `TestFolder_SeveralAtOnce`, `_End`, `_Ask`, `_SameName`, `_Progress` | pass |
| b44d824d (service notice) | App.sftp, App.daemon-recovered vitest | pass |
| 2bcd415b (a share ends at another server) | `TestSSHLink_ShareEndsAtAnotherServer`, `_ShareByReports`; SharePopover vitest | vitest pass; daemon tests read only |
| 03a56495, a32dc623 (old save question) | `TestSaveQuestion_NewerSaved`, `_EndsBehindAReport`, `_EndsInAFreeze` | read only |
| 89933d6f (reload ends SFTP tabs), 5015b82a (delete a connection) | `TestDomReady_ReloadEndsSFTPTabs`, `TestDeleteConnection_AllKinds` | read only |
| 71e7033b (keyboard in the update's question) | none | seen on signed 2.9.15 |
| 83b56ed2 (Put Back for several items; replaces 2c1298fb) | `TestTrash` pins which item waits, not the 2.5 s | pass; seen on signed 2.9.18 |

"Read only" means that daemon and app tests were not allowed in this run. The full suites had passed in the main session.

### Evidence older than the last change of its code

Last product commit: 83b56ed2, which is build 2.9.18. None of these breaks a criterion.

| Seen on | What | Changed after | Does it matter |
|---|---|---|---|
| 2.9.9 | conflicts, other-owner, no-swap, disk-full, changing-source (M-272) | d2ddd30c, 65789c13, 654a2342 | No. The matching tests pass here, and 2.9.13 repeated a merge with every answer and cuts on exFAT. The path for servers without the swap is unchanged. |
| 2.9.9 | 5.7 GB files, big-cancel, big-cut, quarantine (M-271) | 654a2342 changed the read loop | Little. 1 GB both ways and cuts were repeated on 2.9.13, reads are limited to 64 pieces of 32 KB, and `TestWrite_BigFile` passes. |
| 2.9.7, 2.9.8 | sign-ins, changed key, dialogs (M-269, M-270) | de4f2c13, 03a56495 | No. Password, code, passphrase, key and jump host were used again on 2.9.13 or 2.9.18. |
| 2.9.7, 2.9.8 | changed key on the jump host | the same | Little. Not repeated; the direct case is tested here and uses the same preparation. |
| never | saving from an SFTP tab after 03a56495; deleting a connection after 5015b82a, both with the real Keychain | - | Little. Small changes, each with a test. Worth a look on the first v3.0 test build. |
| 2.9.8, 2.9.9 | look, keys, 10,000 rows (M-267, M-268) | one line in FilePane, one notice | No. Both changes were seen later. |

### Warnings (none blocks the goal)

| # | Where | Finding |
|---|---|---|
| W1 | `30-RESULTS.md`, voiceover | PARTIAL: VoiceOver reads rows but not "n of N". `FilePane.tsx:880,919` sets the roles; the cause is unknown. |
| W2 | `30-RESULTS.md`, privacy-question | PARTIAL: allowing a refused folder in System Settings was not tried, because macOS asks for a password there. |
| W3 | `app_update.go` | Esc does nothing in the update's question about transfers; UI-SPEC section 10 wants Not Now. Return is Not Now, so nothing is installed by mistake. |
| W4 | `app_update.go`, `app_sftp.go:327` | Two waits (400 ms, 2.5 s) rest on measurements on macOS 27.3 and have no test. If macOS changes, the keyboard or Put Back can fail again; no file is lost. |
| W5 | `internal/sftptab/transfer.go:742` | When the last rename of a new file gets no answer, the file isn't noted as this row's own. At worst Retry asks about it, or an "Apply to all" answer covers it. No visible harm found. |
| W6 | `evidence/vm-manage.log:76-77` | Names the home path of the VM's throwaway user, which the plan's rule about home paths forbids. Nothing private. |

### Required Artifacts and Key Links

| Artifact / link | Status |
|---|---|
| `internal/sftptab/*.go`, `app_sftp.go`, `trash_darwin.*`, `dropped_darwin.*` | VERIFIED: substantive, bound to the page through `App`, real SFTP and file data |
| `internal/sshconn/{start,sftp,wrapper,knownhosts}.go` | VERIFIED: used by both kinds of tab |
| `frontend/src` SftpTab, FilePane, TransferList, the dialogs, `paneDrag.ts` | VERIFIED: fed by `sftp:state` events and `App` calls, no static data |
| `updater.Service.MayInstall` to the question in `app_update.go` | VERIFIED: asked before the install, "no" puts the update back to available |

The automatic check of the plans reports three pattern misses, all about how something is written: `func walk` (a method, `folder.go:131`), `func countItems` (now `countAll`, `delete.go:210`) and the `SignedIn` link (the call is at `tab.go:361`, not in `app_sftp.go`). The function is there in each case.

### Behavioral Spot-Checks

| Behavior | Result |
|---|---|
| Nearly all tests of `internal/sftptab`, with the race detector | pass |
| 52 selected tests of `internal/sshconn`, with the race detector | pass |
| 17 vitest files of this phase, one at a time | pass |
| `check-traceability-paths.sh`, `check-brand.sh`, `check-share-removal.sh` | pass |

Probe execution: none declared. Full suites were not repeated here.

### Requirements Coverage

| Requirement | Marked | Assessment |
|---|---|---|
| CONN-02, SSHT-05 | Complete | Satisfied |
| SFTP-01 to SFTP-12 | Complete | Satisfied; SFTP-01, 02 and 11 with W1 and W2 |
| SFTP-13 | Complete | Satisfied from this Mac's side; the real iPhone is owner-iphone |

No orphaned requirement. The phase's box in ROADMAP.md is still open, as expected before this report.

### Deferred items

None in `deferred-items.md` breaks a success criterion. The speed of folders, exFAT disks, modes and Put Back were fixed after they were written down. Servers that refuse to set permissions take no uploads: they fail with the server's own words, and no file is harmed.

### Anti-Patterns Found

No TBD, FIXME, XXX, TODO or HACK in the phase's product files, no stub, no skipped test.

### Prohibitions (judgment tier, NON-AUTHORITATIVE, unverified-prohibition - human review recommended)

| Plan | Prohibitions | Verdict from reading the code and logs |
|---|---|---|
| 30-01 (3) | nothing in daemon, relay, share server or tailnet; no real home folder in tests, no names in logs; no file name as HTML or as an item's identity | Holds |
| 30-02 (4) | answers only to this tab's ssh; no way past a changed key; no forwarding or commands; no jump connection on this Mac | Holds; the last can't be checked from the repository |
| 30-03 (3) | no Keychain for config hosts; the question stays in the app; no reconnect without a press | Holds |
| 30-04 (4) | content only in own part files; nothing replaced that differs from the question; no foreign part file removed; no server name in a Mac path | Holds, with the accepted limit for servers that aren't OpenSSH |
| 30-05 (4) | no link followed; nothing removed from a merged folder; no install without a press; no false Done | Holds |
| 30-06 (3) | no replace by rename or move; no drop listener outside SFTP tabs; no relative path or link from a drop | Holds |
| 30-07 (4) | only the Trash on the Mac; no invented count; no link entered, home folder refused; only touched bits | Holds |
| 30-08 (5) | nothing on this Mac; no password in a macOS dialog; no secret or path in the repository; no idle guest; no PASS for a partial check | Rests on the logs; no key or address found in the evidence |
| 30-09 (5) | the same, and no requirement closed on a partial check | Same. W6 is a small breach. The checks named for each requirement are all PASS; the two PARTIAL rows are not among them. |

### Not verified

- The owner's servers, a real iPhone, a trackpad and a second real Mac.
- SFTP servers other than macOS's own and the invented ones of the tests.
- The error screen's Reload button; secrets in the running app's memory.
- Speed on the real MacBook Airs.

### Gaps Summary

None. The phase can be closed once the owner's items above are done or accepted.

---

_Verified: 2026-12-30T10:14:07Z_
_Verifier: Claude (gsd-verifier)_
