# Requirements: Portty v3.0 SSH & SFTP

**Defined:** 2026-12-28
**Core Value:** A terminal session started on one Mac can be attached to from another Mac (or a browser) over the tailnet, and it survives any idle gap, from minutes to overnight, with history intact.
**Milestone goal:** Connect to any SSH server from Portty, with a terminal that works like today's Portty sessions, a two-pane file browser, and saved connections that can sync through iCloud.

## v3.0 Requirements

### Signing

- [x] **SIGN-01**: The owner has a recorded pass/fail result, from a signed and notarized test build outside the release channel, for each of: iCloud key-value sync, synced Keychain items, and the app, daemon and `portty` command all launching with the new entitlements
- [x] **SIGN-02**: A build that macOS would refuse to launch cannot be published: the release pipeline runs the signed app, daemon and CLI before publishing
  - Note 2026-12-28: GitHub's runners have SIP off and start a copy that a normal Mac would kill. The owner chose "GitHub + VM check (Recommended)": releases keep building on GitHub, where the static profile checks block a wrong profile and the launch run only shows that the build starts; before each final release the release candidate is also opened in a VM with SIP on, where the canary must be killed. 2026-12-29: SIGN-02 is proven by fixtures, a GitHub runner build and signed builds in a VM; the gate step in `release.yml` has not run on a tag yet (M-248, before v3.0.0 is published).
- [ ] **SIGN-03**: User keeps existing Screen Recording and Accessibility permissions, and live sessions, when updating from v2.1.0 to v3.0

### Connections

- [x] **CONN-01**: User can create, edit, duplicate and delete saved connections (name, host, port, user, authentication) in the Mac app
- [ ] **CONN-02**: User can open an SSH terminal or an SFTP tab from a saved connection in the sidebar
- [x] **CONN-03**: User can see and connect to the hosts in `~/.ssh/config`; Portty never edits that file
- [x] **CONN-04**: User's `~/.ssh/config` options (such as `ProxyJump` and `IdentityFile`) apply to saved connections too
- [x] **CONN-05**: A saved or synced connection cannot run a command or add `ssh` options through its host, user or other fields

### Credentials

- [x] **CRED-01**: User can sign in with ssh-agent, key files, a password, a key passphrase, or a one-time code, including when Portty was opened from Finder
- [x] **CRED-02**: User can save a connection's password or passphrase in the local Keychain; this is off by default and saves only after a successful sign-in
- [x] **CRED-03**: User can choose, per connection, to save passwords and passphrases only, or the private key too
- [x] **CRED-04**: User can sign in with a private key saved in the Keychain without Portty writing the key to disk
- [x] **CRED-05**: User can remove a saved credential; deleting a connection says what else is removed
- [x] **CRED-06**: A saved credential is only ever used for the user, host, port and jump host it was saved for; if any of them changes, Portty asks again
- [x] **CRED-07**: Saved secrets never appear in the terminal, session history, process arguments, logs or shared views, and one-time codes are never saved

### SSH Terminal

- [x] **SSHT-01**: User gets the same look, settings, find, resize, rename, notifications and close behavior in an SSH tab as in a Portty shell tab
- [x] **SSHT-02**: User's SSH session keeps running when the Portty window is quit and across a Portty update
- [ ] **SSHT-03**: User can share an SSH tab to another Mac, a browser or an iPhone, and use `portty attach`, exactly as with a shell; the share screen says that viewers get a shell on that server
- [x] **SSHT-04**: User is shown the fingerprint of a new server and must accept it before connecting
- [ ] **SSHT-05**: User is stopped with a clear warning when a server's host key has changed, in both SSH and SFTP, even if `~/.ssh/config` turns checking off
- [x] **SSHT-06**: User sees "Connection lost" within about a minute of a dropped link, with the tab and its history kept
- [ ] **SSHT-07**: User can press Reconnect in the same tab, from any Mac, browser or iPhone viewing it, and gets a new shell below the old history; a normal `exit` ends the session as it does today
- [x] **SSHT-08**: A disconnected SSH tab, with its history and share, survives a Portty update
- [x] **SSHT-09**: Output from a remote server cannot open files or `localhost` ports on the Mac hosting the tab, or read a viewer's clipboard
  - Note 2026-12-29: accepted by the owner: behind `portty attach`, Apple's Terminal itself can still open a printed `localhost` address when the user Command-double-clicks it, as with plain ssh.

### SFTP Browser

- [ ] **SFTP-01**: User can browse local files on the left and remote files on the right in one tab, with a path bar, sorting, and a hidden-files toggle
- [ ] **SFTP-02**: User can select several items and use Mac keyboard shortcuts and a context menu on them
- [ ] **SFTP-03**: User can upload and download files and folders with buttons, by dragging between panes, or by dropping from Finder
- [ ] **SFTP-04**: User can see progress for each transfer, cancel one or all, and retry failed ones; one failure does not stop the rest
- [ ] **SFTP-05**: User chooses Replace, Skip or Keep Both when a name already exists, with "Apply to all"
- [ ] **SFTP-06**: User can create folders, and rename and move items, without silently overwriting anything
- [ ] **SFTP-07**: User can delete items: local items go to the Trash; remote deletes ask first with an item count and never follow symlinks
- [ ] **SFTP-08**: User can change permissions on remote items
- [ ] **SFTP-09**: An interrupted or cancelled transfer never leaves a partial file under the real name
- [ ] **SFTP-10**: A server cannot use crafted file names to write outside the folder the user chose
- [ ] **SFTP-11**: User can keep working in folders with 10,000 items and transfer files larger than memory
- [ ] **SFTP-12**: User sees server errors inline and can reconnect to the same folder after a dropped link
- [ ] **SFTP-13**: SFTP and the connection list cannot be reached from a browser, an iPhone or another Mac, and no other device can read or list a saved credential; the app on the owner's other Mac can only ask the Mac that runs a tab to save what was just typed there

### Files

- [ ] **FILE-01**: User can preview remote images, PDFs and Markdown in Portty's preview tabs
- [ ] **FILE-02**: User can open a remote file in the Mac's default text editor, or in one other app chosen in Settings
- [ ] **FILE-03**: User's changes upload each time they save in that editor, with a visible uploading, saved or failed state
- [ ] **FILE-04**: User can edit UTF-8 text files in a built-in editor with save, find, an unsaved-changes warning, and line endings kept
- [ ] **FILE-05**: User is asked what to do when the file changed on the server since it was opened
- [ ] **FILE-06**: Saving a remote file keeps its permissions and symlink, and a failed upload never loses the user's edits
- [ ] **FILE-07**: A remote file can never run on the Mac by being opened, previewed or edited in Portty

### iCloud Sync

- [ ] **SYNC-01**: User can turn on iCloud sync for connections; it is off by default, and turning it on merges both Macs' lists without losing any
- [ ] **SYNC-02**: User's connection edits and deletions reach the other Mac, and deleted connections do not come back
- [ ] **SYNC-03**: User can turn on iCloud sync separately for each saved credential; it is off by default
- [ ] **SYNC-04**: User is warned before an action that removes a synced credential from their other Macs
- [ ] **SYNC-05**: User can turn sync off, sign out of iCloud or be blocked by company management and still use everything locally, with a clear sync status

### Release

- [ ] **REL-03**: User can install v3.0.0 as a notarized DMG or through the built-in updater, with README, release notes and `TESTING.md` updated

## Future Requirements

- **SFTP-14**: Resume a partial transfer from where it stopped
- **SFTP-15**: Open SFTP at the SSH shell's current folder
- Clipboard sync between the owner's own Macs, new Send Keys items, installer follow-ups and the remaining real-device checks stay in PROJECT.md as later candidates

## Out of Scope

| Feature | Reason |
|---------|--------|
| Automatic reconnect, tmux integration | Owner chose a Reconnect button |
| SFTP or connection list in the browser or iPhone view | Would turn a share link into file access on other servers |
| Port-forwarding and jump-host screens, snippets, telnet, serial, RDP | `~/.ssh/config` already covers forwarding and jump hosts |
| Key generation, `ssh-copy-id` | `ssh-keygen` and existing key apps cover it |
| FIDO/hardware security keys out of the box | Apple's `ssh` ships without built-in support; works only with a helper the user installs |
| Folder sync, recursive permissions, changing owner | High risk of data loss on servers |
| Drag from the remote pane to Finder | Needs native support not found in Wails v2; drag to the local pane instead |
| FTP, S3, WebDAV, mounting as a drive | Not SSH |
| Groups, tags and colors for connections | A personal list is short |

## Notes

- If SIGN-01 shows iCloud key-value sync does not work for a Developer ID app, SYNC-01 and SYNC-02 use synced Keychain items instead (owner decision 2026-12-28). If both fail, stop and ask the owner.
- Both of the owner's Macs use the same Apple Account and allow iCloud (owner, 2026-12-28).

## Traceability

Each requirement maps to the phase that can verify all of it.

| Requirement | Phase | Status |
|-------------|-------|--------|
| SIGN-01 | Phase 27 | Complete |
| SIGN-02 | Phase 27 | Complete |
| SIGN-03 | Phase 32 | Pending (early evidence in Phase 27) |
| CONN-01 | Phase 28 | Complete |
| CONN-02 | Phase 30 | Pending (SSH half proven in Phase 28) |
| CONN-03 | Phase 28 | Complete |
| CONN-04 | Phase 28 | Complete |
| CONN-05 | Phase 28 | Complete |
| CRED-01 | Phase 28 | Complete |
| CRED-02 | Phase 29 | Complete |
| CRED-03 | Phase 29 | Complete |
| CRED-04 | Phase 29 | Complete |
| CRED-05 | Phase 29 | Complete |
| CRED-06 | Phase 29 | Complete |
| CRED-07 | Phase 29 | Complete |
| SSHT-01 | Phase 28 | Complete |
| SSHT-02 | Phase 28 | Complete |
| SSHT-03 | Phase 28 | Pending |
| SSHT-04 | Phase 28 | Complete |
| SSHT-05 | Phase 30 | Pending (SSH half proven in Phase 28) |
| SSHT-06 | Phase 29 | Complete |
| SSHT-07 | Phase 29 | Pending |
| SSHT-08 | Phase 29 | Complete |
| SSHT-09 | Phase 28 | Complete |
| SFTP-01 | Phase 30 | Pending |
| SFTP-02 | Phase 30 | Pending |
| SFTP-03 | Phase 30 | Pending |
| SFTP-04 | Phase 30 | Pending |
| SFTP-05 | Phase 30 | Pending |
| SFTP-06 | Phase 30 | Pending |
| SFTP-07 | Phase 30 | Pending |
| SFTP-08 | Phase 30 | Pending |
| SFTP-09 | Phase 30 | Pending |
| SFTP-10 | Phase 30 | Pending |
| SFTP-11 | Phase 30 | Pending |
| SFTP-12 | Phase 30 | Pending |
| SFTP-13 | Phase 30 | Pending |
| FILE-01 | Phase 31 | Pending |
| FILE-02 | Phase 31 | Pending |
| FILE-03 | Phase 31 | Pending |
| FILE-04 | Phase 31 | Pending |
| FILE-05 | Phase 31 | Pending |
| FILE-06 | Phase 31 | Pending |
| FILE-07 | Phase 31 | Pending |
| SYNC-01 | Phase 32 | Pending |
| SYNC-02 | Phase 32 | Pending |
| SYNC-03 | Phase 32 | Pending |
| SYNC-04 | Phase 32 | Pending |
| SYNC-05 | Phase 32 | Pending |
| REL-03 | Phase 32 | Pending |

**Coverage:**
- v3.0 requirements: 50 total
- Mapped to phases: 50
- Unmapped: 0
- Per phase: 27 (2), 28 (10), 29 (9), 30 (15), 31 (7), 32 (7)

---
*Requirements defined: 2026-12-28*
*Last updated: 2026-12-28 after roadmap creation (traceability filled, Phases 27-32)*
