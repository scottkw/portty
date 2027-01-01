# Phase 32: README and release notes, statement by statement

A draft, written on 2026-12-31 against the code of v3.0.0-rc.2 and **before the owner's visit** (32-10, task 3). The words in the app were read in the source, not on a screen.

**State:** `shown` = a check, a test or a text in the app shows it. `waits for the visit: <check>` = written as we expect it; what has been seen so far is named beside it. `waits for the owner's yes` = the owner hasn't accepted the limit yet. `not proven` = written with care, and nobody has seen it in full.

A name such as `two-lists` is a line `check=…` in the result sheet of the phase whose number stands before it. R = README.md, N = docs/releases/v3.0.0.md.

## SSH and sign-ins

| Statement | Shown by | In | State |
|---|---|---|---|
| `+` beside Connections, Automatic / Key File / Password, and what each does | ConnectionsGroup.tsx (New Connection), ConnectionSheet.tsx (AUTH); 32 rehearsal step 5; 28 signin-agent, signin-key, signin-password | R N | shown |
| One click opens a connection; Edit…, Duplicate…, Delete…, Open SFTP by right-click | ConnectionsGroup.tsx (menuItems); 32 rehearsal step 7 | R | shown |
| Portty uses the `ssh` that comes with macOS | 32 rehearsal step 11 (the tab's programs: /usr/bin/ssh) | R N | shown |
| Any server this Mac can reach, on the tailnet or not | Nothing in the code limits the address (internal/sshconn/validate.go checks its form only); so far seen with servers on the test Mac itself | R N | waits for the visit: owner-server (30) |
| Only sharing is limited to the tailnet | shareCopy.ts (SHARE_WARNING); CONTEXT, unchanged since v2.1.0 | R N | shown |
| Hosts of `~/.ssh/config` are listed, its options apply, the file is never changed | 28 signin-key, jump; `TestListConnections_FilesUnchanged`; alias.go only reads | R N | shown |
| A new server's fingerprint is shown and asked about | 28 newkey; 30 first-connect | R | shown |
| A changed key stops the connection, also if the config turns the check off | 28 changedkey, jump-changedkey; 30 changed-key | R | shown |
| macOS may ask about devices on the local network; Allow, then connect again | 28 localnet-prompt is PARTIAL: the question came and the first try failed; after Allow the port answered, but no full sign-in was possible between the guests | R | waits for the visit: owner-other-mac (29) |
| An SSH tab runs on with the window closed and through an update | 28 reopen, update-live; 29 update-lost | R N | shown |
| A shared SSH tab gives a shell on that server | shareCopy.ts (shareServerLine); 28 browser; real devices still to come | R N | waits for the visit: owner-iphone, owner-other-mac (28) |
| A server's output can't open files or localhost pages | 28 nothing-opens; `TestSSHSession_Locked`, `TestSSHLockdown_ShareViewer`; 32 rehearsal step 8 | R | shown |
| An older Portty that shows an SSH tab lacks that protection | 28-RESULTS.md, Accepted limits ("A Mac still on an older Portty") | R N | shown |
| *SSH connection lost*, usually within a minute, the text stays | SessionEndedBanner.tsx; 29 cut-network (20 to 27 s), cut-interface | R N | shown |
| Reconnect starts a new shell below the old text | 29 reconnect-app; 32 rehearsal steps 9 and 10 | R N | shown |
| Reconnect works from any Mac, browser or iPhone | 29 reconnect-browser, reconnect-phone-size, with Safari at an iPhone's width; no real iPhone and no second Mac yet | R N | waits for the visit: owner-iphone, owner-other-mac (29) |
| Reconnect after the lid was closed (not promised in words, but "when the connection drops" includes it) | 29 cut-sleep is PARTIAL: processes stopped for 150 s | R N | waits for the visit: owner-sleep (29) |
| Nothing is saved until the user says so; password or passphrase after a sign-in that worked | SaveSignInBanner.tsx; 29 save-password, save-passphrase | R N | shown |
| The private key only with Offer to save on Passwords and Key | ConnectionSheet.tsx (OFFER); 29 save-key | R N | shown |
| Used only for the same user, host, port and jump host | 29 details-changed, jump-typed; `TestAskpass_BindingDiffers`, `TestOpenTab_EditedElsewhere` | R | shown |
| One-time codes are never saved | 29 code-after-password | R | shown |
| Edit…, then Remove… | ConnectionSheet.tsx; 29 remove | R | shown |
| No offer for hosts that are only in `~/.ssh/config` | 29-CONTEXT.md (owner, 2026-12-28); internal/sshconn/signin.go (ConnectionID empty) | R | shown |

## Files on a server

| Statement | Shown by | In | State |
|---|---|---|---|
| This Mac left, the server right; never part of a share | SftpTab.tsx; 30 no-way-in; 32 rehearsal step 7 | R N | shown |
| Upload, Download, dragging, from Finder | 30 folder-up, folder-down, drag, finder-drop | R N | shown |
| The same with a trackpad and a full-screen window | 30 drag-fullscreen, with a mouse | R N | waits for the visit: owner-finder (30) |
| Replace, Skip or Keep Both | ConflictDialog.tsx; 30 conflicts | R N | shown |
| A copy that is cut short leaves the old file; a server without the one-step swap is said before | 30 big-cut, no-swap, disk-full; ConflictDialog.tsx (gap) | R | shown |
| Retry Failed copies the unfinished files again from their beginning | 30 folder-retry; resuming is SFTP-14, a later version | R N | shown |
| Links inside a folder are skipped and listed | TransferList.tsx; 30 folder-up | R | shown |
| New Folder, Rename, Move…, Permissions… (server), Move to Trash (this Mac) | FilePane.tsx (folderMenu, itemsMenu); 30 names-and-moves, permissions, trash | R | shown |
| Delete… on the server can't be undone, counts and asks first | SftpTab.tsx (DeleteQuestion); 30 delete | R | shown |
| Preview of images, PDF and Markdown by double-click, up to 20 MB | FilePane.tsx (too_large); 31 preview-light, preview-cancel | R N | shown |
| The editor: UTF-8 up to 500 KB, find and undo, no replace, no colours; Save uploads; Edit for Markdown | internal/sftptab/text.go (500,000 bytes); 31 big-text, find, undo-tabs; FilePane.tsx (Edit) | R N | shown |
| Open in TextEdit or the app chosen in Settings; each save uploads | FilePane.tsx (openIn), SettingsSheet.tsx (App for server files); 31 textedit-two, vscode-two, app-chosen | R N | shown |
| The same with the owner's own editor | 31 textedit-two stands for it | R N | waits for the visit: owner-editor (31) |
| TextEdit saves while you type, so unfinished text is uploaded | 31 textedit-autosave (32.8 s) | R N | shown |
| Portty asks if the file changed on the server | EditQuestionDialog.tsx; 31 save-changed, save-gone | R N | shown |
| An edit that isn't uploaded stays on this Mac; Details…, Upload, Save a Copy…, Discard… | KeptEditsDialog.tsx, TransferList.tsx; 31 kept-actions, crash-uploading | R | shown |
| Avoid editing while somebody else changes the file: the last instant is lost | 31-RESULTS.md, Accepted limits (owner, 2026-12-31) | R N | shown |
| Portty's editor for files with passwords; TextEdit keeps versions | 31-RESULTS.md, Accepted limits; 31 no-secret | R N | shown |
| A copy has the time of the copying; a replaced file belongs to you | 30-RESULTS.md, Accepted limits; 30 other-owner | R | shown |
| A save keeps the permissions | 31 save-keeps, save-group; a real service's file is still to come | R | waits for the visit: owner-server (31) |
| A save doesn't keep access lists, extended attributes, hard links | 31-RESULTS.md, Accepted limits | R N | shown |
| Somebody else's file is written into, and can be cut short until the next save | EditQuestionDialog.tsx (into); 31 save-into, save-into-cut | R N | shown |

## iCloud sync

Everything between two Macs was seen with a shared folder in place of iCloud, never with iCloud itself.

| Statement | Shown by | In | State |
|---|---|---|---|
| Off until turned on, in Settings ▸ General | SettingsSheet.tsx, syncCopy.ts (SYNC_LABEL); `TestSync_OffSendsNothing` | R N | shown |
| Macs with the same Apple Account share one list | 32 two-lists (stand-in) | R N | waits for the visit: owner-sync-lists |
| What is shared: names, addresses, user names, key file paths, sign-in choices | syncCopy.ts (SYNC_DESCRIPTION), the same five; 32-SECURITY-REVIEW.md, "What is in iCloud" | R N | shown |
| Apple encrypts it, but by default holds the keys and could read it | Apple's own description of iCloud; F-1, accepted by the owner on 2026-12-31. Nothing Portty could check | R N | shown |
| No encryption of Portty's own | 32-CONTEXT.md (owner, 2026-12-31); internal/cloudsync has none | R | shown |
| Passwords and keys are never in the list | 32 sync-no-secret; `TestSecretsNowhere` | R N | shown |
| Only through iCloud Keychain, per connection, with a switch such as Sync password with iCloud | signInCopy.ts (syncLabel); ConnectionSheet.icloud.test.tsx; 32 two-sign-in (stand-in) | R N | waits for the visit: owner-sync-sign-in |
| iCloud Keychain is end-to-end encrypted | Said as Apple's word, not ours | R N | shown |
| iCloud Keychain must be on on each Mac, and Portty can't check that | signInCopy.ts (SYNC_SIGN_IN_CAPTION); 32 fact icloud-without-account | R | shown |
| Not synced: known hosts, config, key files, edits, last folders, settings | syncCopy.ts (SYNC_FOOTNOTE); 32-SECURITY-REVIEW.md; the edits and last folders are files that internal/cloudsync never reads | R N | shown |
| Works while Portty is open, the window may be hidden | 32-UI-SPEC.md ("also when it is hidden in the menu bar"); syncCopy.ts (case on) | R N | waits for the visit: owner-sync-night |
| iCloud decides when; Status says only when the last change came in | syncCopy.ts (case arrived); 32 two-lists | R N | shown |
| The newest edit wins, the earlier is lost | syncCopy.ts (SYNC_FOOTNOTE); 32 two-edits (stand-in) | R N | waits for the visit: owner-sync-lists |
| A deletion always wins; a Mac with its own private key keeps the connection and asks | 32 two-deletes (stand-in); `TestArriving_OwnKey` | R N | waits for the visit: owner-sync-deletes |
| A connection both Macs had shows twice | 32 two-lists (stand-in) | R | waits for the visit: owner-sync-lists |
| Sync off leaves each Mac its list; Remove from iCloud… turns the others off too and leaves sign-ins | syncCopy.ts (REMOVE_COPY); 32 two-remove-copy (stand-in) | R | waits for the visit: owner-sync-take-away |
| Turn Off Here or Remove for All Macs | signInCopy.ts (syncOffAsk); 32 two-take-away (stand-in) | R | waits for the visit: owner-sync-take-away |
| Without iCloud, or blocked by an organization, everything works as before on this Mac | 32 no-account, managed-setting. A real restrictions profile was never tried, also not in the visit | R | not proven |
| A sign-in can stay in iCloud Keychain when the connection is deleted where iCloud Keychain is off | F-2; 32-08-SUMMARY.md, Known limits | R N | shown |
| Within 30 days, with both on again, it is still removed | internal/cloudsync/engine.go (keepLater); `TestLater`; seen in 32 two-take-away for a late one, never with a real iCloud Keychain that was off | R | not proven |
| A password changed on the server is saved on one Mac, until its switch is on again with Use This Mac's | 32-UI-SPEC.md section 4; `TestSyncSignIn_Differs`; signInCopy.ts (syncAsk) | R N | shown |
| At most 1,000 entries or 128 KB, deleted ones included; the rest stays, Partly synced | internal/cloudsync/room.go; `TestRoom_Limits`, `TestRoom_Tombstones`; 32 sync-look-light (state s7) | R | shown |
| Whoever gets into the Apple Account can change a server's address; no saved sign-in goes there; Portty doesn't warn | F-3; `TestOpenTab_EditedElsewhere`, `TestSyncSignIn_BindingHolds` | N | **waits for the owner's yes** |

## Updating and the rest

| Statement | Shown by | In | State |
|---|---|---|---|
| From v2.1.0 with Update in the banner | 32 update-app, twice in a VM; the real release page is M-298, after publishing | R N | waits for real-update-guest (32-12) |
| From v2.0.x the same | The same updater and the same 3 seconds as in v2.1.0 (`installerStartWait` in v2.0.0 and v2.0.1). Never tried with v3.0.0 | R N | not proven |
| It can end in Finder; double-click, double-click, Open, Replace; "damaged" is harmless | 32 update-finder, 3 of 5 tries; updater/service.go (the banner's sentence) | R N | shown |
| By DMG from a candidate | Like any DMG install; rc over rc wasn't tried, final-over-rc comes in 32-12 | N | waits for final-over-rc (32-12) |
| By DMG from v1.2 or older | The sentence of the notes for v2.0.0 and v2.1.0; not tried with v3.0.0 | R N | not proven |
| Sessions run on, both permissions stay | 32 update-app, rcn-update-dmg | R N | waits for the visit: owner-install |
| The question about the Downloads folder, Allow | M-170; it didn't come in the VM | N | waits for the visit: owner-install |
| Fixed: 30 seconds instead of 3 | app_install.go; `TestInstallerStartWait_CoversFirstLaunchScan` | N | shown |
| Fixed: `portty attach` in Apple's Terminal | 28 attach (44432a05) | N | shown |
| Fixed: opening Portty again after Quit GUI Only | 31 reopen-after-quit-gui (28862488) | N | shown |
| `portty open`, file paths and localhost links don't work in an SSH tab | SessionEndedBanner.tsx (ssh-localhost); `TestSSHSession_Locked`; 32 rehearsal step 8 | R | shown |
| Licence: MIT | LICENSE; the README's last section is unchanged | R | shown |
| Every other sentence of the README (Install, other Mac, desktop, iPhone, previews, older known issues) | Word for word as published with v2.1.0; its checks are the items of TESTING.md, categories BA to BP. Not checked again here | R | shown |

## Left out of both texts, for the owner to know

Accepted limits that few will meet. Say so if one of them should be in the README.

- A `ProxyCommand ssh …` of your own in `~/.ssh/config` runs without Portty's forced options; a known-hosts file named there is used as written (28).
- A public name that secretly points at your own Mac opens like any link; kitty's own clipboard protocol behind `portty attach`; Apple's Terminal keeps its own links there (28).
- Your own longer keepalive in `~/.ssh/config` makes "connection lost" come later; a server that asks in other words than "Password:" gets no saved password; a tab that signs in with a saved key forwards no agent (29).
- On a server that isn't OpenSSH, a file that appears in the last instant can be overwritten; a folder shows its first 10,000 items (30).
- A crash while you type costs about the last two seconds; a PDF's "open in Preview" button leaves the PDF among temporary files (31).
- VoiceOver doesn't say the place of a row in a folder, nor that sync turned itself off (30, 32).

## Where the app's words and these texts differ

- **"A deletion always wins"** (Settings, under the switch) leaves out the exception that the app itself has: a Mac with its own private key keeps the connection and asks. Both texts name it.
- **"Drag Portty to the Applications folder to install it."** (app_mover.go, only after Portty couldn't move itself) against the README's "Don't drag Portty to Applications while it is running". Older than this phase, and both are true where they stand.
