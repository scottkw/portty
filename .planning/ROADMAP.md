# Roadmap: Portty

## Milestones

- ✅ **v1.0 Portty v1.0** — Phases 1-6 (shipped 2026-11-18)
- ✅ **v1.1 Hardening** — Phases 7-8 (shipped 2026-11-19)
- ✅ **v1.2 Previews, Remote URLs, Mobile** — Phases 9-16 (shipped 2026-11-23)
- ✅ **v2.0 Desktop Sharing** — Phases 17-23 (shipped 2026-11-28)
- ✅ **v2.1 Host Shortcuts** — Phases 24-26 (shipped 2026-12-05)
- 🚧 **v3.0 SSH & SFTP** — Phases 27-32 (in progress)

## Phases

<details>
<summary>✅ v1.0 Portty v1.0 (Phases 1-6) — SHIPPED 2026-11-18</summary>

- [x] Phase 1: Plain macOS Terminal (12/12 plans) — completed 2026-11-15
- [x] Phase 2: Tabs + Sidebar Navigation (13/13 plans) — completed 2026-11-16 (two-Mac UAT deferred)
- [x] Phase 3: Portty Brand (6/6 plans) — completed 2026-11-16 (M-70/M-73/M-74 deferred)
- [x] Phase 4: One-Click Share (10/10 plans) — completed 2026-11-17 (live two-Mac repro deferred)
- [x] Phase 5: Overnight Survival (16/16 plans) — completed 2026-11-18 (M-84/M-85, VERF-01 deferred)
- [x] Phase 6: Release Updates (4/4 plans) — completed 2026-11-18 (M-93 first real release deferred)

Full details: `.planning/milestones/v1.0-ROADMAP.md`. Audit: `.planning/milestones/v1.0-MILESTONE-AUDIT.md`.

</details>

<details>
<summary>✅ v1.1 Hardening (Phases 7-8) — SHIPPED 2026-11-19</summary>

- [x] Phase 7: Hardening (5/5 plans) — completed 2026-11-18
- [x] Phase 8: Debt Cleanup (6/6 plans) — completed 2026-11-19

Full details: `.planning/milestones/v1.1-ROADMAP.md`. Audit: `.planning/milestones/v1.1-MILESTONE-AUDIT.md`.

</details>

<details>
<summary>✅ v1.2 Previews, Remote URLs, Mobile (Phases 9-16) — SHIPPED 2026-11-23</summary>

- [x] Phase 9: Upgrades Keep Sessions (7/7 plans) — completed 2026-11-20
- [x] Phase 10: Input Path Reliability (7/7 plans) — completed 2026-11-21
- [x] Phase 11: File Preview (10/10 plans) — completed 2026-11-21
- [x] Phase 12: File Path Click (9/9 plans) — completed 2026-11-22
- [x] Phase 13: Remote Localhost URLs (7/7 plans) — completed 2026-11-22
- [x] Phase 14: Mobile Web App (14/14 plans) — completed 2026-11-22
- [x] Phase 15: v1.2 Hardening (9/9 plans) — completed 2026-11-23
- [x] Phase 16: v1.2 Cleanup (4/4 plans) — completed 2026-11-23

Full details: `.planning/milestones/v1.2-ROADMAP.md`. Audit: `.planning/milestones/v1.2-MILESTONE-AUDIT.md`. dompurify 3.4.18 follows in a v1.2.1 patch (on or after 2026-11-28).

</details>

<details>
<summary>✅ v2.0 Desktop Sharing (Phases 17-23) — SHIPPED 2026-11-28</summary>

- [x] Phase 17: Desktop Feasibility Spike (12/12 plans) — completed 2026-11-25 (office-Mac M-163 deferred)
- [x] Phase 18: Self-Installing Updates (10/10 plans) — completed 2026-11-26 (real Gatekeeper and M-171 deferred)
- [x] Phase 18.1: Apple Silicon Release Pipeline (4/4 plans, INSERTED) — completed 2026-11-26 (M-172 step 4 deferred)
- [x] Phase 19: Unattended Desktop Viewing (17/17 plans) — completed 2026-11-26 (real-Mac rows deferred)
- [x] Phase 20: Remote Control (11/11 plans) — completed 2026-11-27 (real-Mac rows deferred)
- [x] Phase 21: Portty App and iPhone Viewers (13/13 plans) — completed 2026-11-27 (real iPhone DVWR-03 deferred)
- [x] Phase 22: Click-to-Share for Tailnet People (13/13 plans) — completed 2026-11-27 (second-account DSHR-03 deferred)
- [x] Phase 23: Audio, Adaptive Quality, Unlock and Release (16/16 plans) — completed 2026-11-28 (v2.0.0 and v2.0.1 published; SC4 install paths on the owner's Macs deferred)

Full details: `.planning/milestones/v2.0-ROADMAP.md`. Audit: `.planning/milestones/v2.0-MILESTONE-AUDIT.md`. Released as v2.0.0, then v2.0.1.

</details>

<details>
<summary>✅ v2.1 Host Shortcuts (Phases 24-26) — SHIPPED 2026-12-05</summary>

- [x] Phase 24: CI Reliability (4/4 plans) — completed 2026-12-04
- [x] Phase 25: Mac Shortcuts in Send Keys (4/4 plans) — completed 2026-12-04 (human checks passed in the VM in Phase 26)
- [x] Phase 26: v2.1.0 Release (no plans; run from the roadmap notes) — completed 2026-12-05 (office-Mac SC2 waived by the owner for VM checks)

Full details: `.planning/milestones/v2.1-ROADMAP.md`. Audit: `.planning/milestones/v2.1-MILESTONE-AUDIT.md`. Released as v2.1.0.

</details>

### 🚧 v3.0 SSH & SFTP

**Milestone Goal:** Connect to any SSH server from Portty, with a terminal that works like today's Portty sessions, a two-pane file browser, and saved connections that can sync through iCloud. Research: `.planning/research/SUMMARY.md`.

**Holds for every phase:**
- Reliability comes first, because nobody can get to the unattended office Mac to fix it. Everything except sync works on a build with no new entitlements; those entitlements enter the shipping app only in Phase 32.
- Research did not run anything against a real SSH server, a signed build, the Keychain or iCloud. Where a success criterion says "proven", a passing unit test is not enough.
- SFTP, the connection list and saved credentials are Mac-app only. No daemon, relay or share-server route exists for them, and no API returns a secret. Links stay token-gated and tailnet-only, and the CSP is unchanged.
- Research, tests and agents never touch this host's Keychain, `~/.ssh`, iCloud data or live tailscaled. `ssh` finds `~` from the password database, not `$HOME`, so tests need `-F /dev/null`, a temporary known-hosts file, no agent, and an in-process or VM sshd. Claude drives VM checks in `portty-test`.
- Every phase that adds, renames or removes tests updates TESTING.md: the Section 2 manifest, Section 4 traceability rows (repo-relative paths, checked with `bash tests/check-traceability-paths.sh`), and Section 5 M-NN items for anything that cannot be automated.
- All work stays on `gsd/v3.0-ssh-sftp` and merges to main at milestone end.

- [x] **Phase 27: Signing and iCloud Spike** - A signed test build shows which iCloud route works for Portty, and the release pipeline refuses to publish a build macOS will not launch
- [ ] **Phase 28: SSH Terminal from Saved Connections** - Save a connection in the sidebar, open it, sign in, and get an SSH tab that behaves and shares like a Portty shell
- [ ] **Phase 29: Reconnect and Saved Credentials** - A dropped SSH tab keeps its history and comes back with one Reconnect press from any viewer, using a Keychain credential if the user saved one
- [ ] **Phase 30: SFTP Browser and Transfers** - A two-pane browser that moves and manages files on any saved server without silently overwriting or leaving partial files
- [ ] **Phase 31: Remote File Preview and Editing** - Preview remote files, edit them in a Mac editor or in Portty, and never lose an edit or run a remote file
- [ ] **Phase 32: iCloud Sync and v3.0.0 Release** - Connections and chosen credentials sync between the user's Macs, and v3.0.0 ships without costing a permission or a live session

## Phase Details

### Phase 27: Signing and iCloud Spike

**Goal**: The owner knows which iCloud route works for Portty before any sync code is written, and no release from here on can ship a build that macOS refuses to launch.
**Depends on**: Nothing
**Requirements**: SIGN-01, SIGN-02
**Success Criteria** (what must be TRUE):
  1. A signed and notarized test build carrying the new entitlements, installed outside the release channel, launches on two Macs signed in to one Apple Account: the app opens, the launchd daemon runs, and `portty` runs from Terminal through its symlink. Each has a recorded pass or fail. (SIGN-01)
  2. A test value written on one Mac arrives on the other by iCloud key-value sync, and by a synced Keychain item that the other Mac's launchd daemon can read. Each route has its own recorded pass or fail, and the route for Phase 32 is written down: key-value if it passes, synced Keychain items if only they pass. If both fail, the owner is asked before any sync work is planned. (SIGN-01)
  3. A signed build whose entitlements do not match its profile stops the release pipeline before anything is published, with a message naming what would not launch. A good build passes the same gate, which runs the signed app, daemon and CLI. (SIGN-02)
  4. In a VM, updating v2.1.0 to the test build shows whether a live shell session and the Screen Recording and Accessibility permissions survive. The result is recorded as early evidence for SIGN-03, which closes in Phase 32. (SIGN-01)

**Plans:** 4/6 plans executed

Plans:

- [x] 27-01-PLAN.md — Launch gate: profile checks, launch checks and canary, in build.yml and release.yml; PROFILE= in sign-bundle.sh (wave 1)
- [x] 27-02-PLAN.md — Portty Probe test app with its own App ID, its signing script and owner command sheet, results sheet (wave 1)
- [x] 27-03-PLAN.md — One owner stop (Apple portal, notary login, push OK); profile committed, gate run on a GitHub runner, probe notarized (wave 2)
- [x] 27-04-PLAN.md — Test VM on the external drive; real App ID passes the gate, mismatched build refused, owner steps rehearsed; probe started on the home Mac (wave 3)
- [x] 27-05-PLAN.md — Office Mac step, VM update test from v2.1.0, first sync window (wave 4)
- [x] 27-06-PLAN.md — Next-day recheck only if a route is still open, route for Phase 32, SIGN-02's remaining gap and TESTING.md records (wave 5)

**Notes**:
- Owner steps first: in the Apple portal, the iCloud capability on the App ID and a Developer ID profile. Claude writes each step out and tries what it can in the VM before handing it over. The test build must not replace the installed Portty on the office Mac.
- This phase can run beside Phase 28 and blocks only Phase 32. The launch gate ships whatever the iCloud result is.
- Apple's own pages disagree on key-value sync for Developer ID apps (research C5), so desk research cannot settle it.
- `scripts/sign-bundle.sh` already reserves the single `embedded.provisionprofile` slot for the pending persistent-content-capture entitlement (R-3). One profile has to carry both.
- `release.yml` runs only on `v*` tags. Settle at planning how to exercise the gate and the test build without publishing something installed copies would find.

### Phase 28: SSH Terminal from Saved Connections

**Goal**: The user saves a server once, or picks one from `~/.ssh/config`, and works on it in a tab that looks, behaves and shares like any Portty shell. The server gets no reach into the Mac hosting the tab.
**Depends on**: Nothing
**Requirements**: CONN-01, CONN-03, CONN-04, CONN-05, CRED-01, SSHT-01, SSHT-02, SSHT-03, SSHT-04, SSHT-09
**Success Criteria** (what must be TRUE):
  1. In the Mac app's sidebar the user can create, edit, duplicate and delete connections, see the hosts from `~/.ssh/config`, and open an SSH tab from either. Options such as `ProxyJump` and `IdentityFile` in that file apply to both kinds, and the file is byte-for-byte unchanged afterwards. (CONN-01, CONN-03, CONN-04)
  2. With Portty opened from Finder, the user signs in to a real sshd by ssh-agent, key file, password, key passphrase and one-time code, each proven. A new server shows its fingerprint and waits for the user to accept it. A changed host key stops the connection with a clear warning, even when the config file turns checking off. (CRED-01, SSHT-04, and the SSH half of SSHT-05)
  3. Fonts, colors, find, resize, rename, notifications and close behave in an SSH tab as in a shell tab. The same SSH session, with its history, is still running after the Portty window is quit and reopened, and after an update from one v3.0 build to the next. (SSHT-01, SSHT-02)
  4. The user can share an SSH tab to another Mac, a browser and the iPhone view, and reach it with `portty attach`, as with a shell. The share screen says that viewers get a shell on that server. (SSHT-03)
  5. A connection whose host, user or other field carries an `ssh` option, a shell command or a newline is refused when saved, and refused again at connect if the catalog file was edited by hand. File paths, `localhost` links and clipboard-read sequences printed by a server open nothing on the hosting Mac and read no viewer's clipboard. (CONN-05, SSHT-09)

**Plans:** 5/6 plans executed

Plans:
**Wave 1**
- [x] 28-01-PLAN.md — One SSH tab end to end by config alias: supervisor, `POST /ssh-sessions`, forced options, hold on failure, locked on the hosting Mac (wave 1)

**Wave 2** *(blocked on Wave 1 completion)*
- [x] 28-02-PLAN.md — `~/.ssh/config` hosts in the sidebar's Connections group, click to connect, sessions nested, End Session and Share wording (wave 2)

**Wave 3** *(blocked on Wave 2 completion)*
- [x] 28-03-PLAN.md — Saved connections: sync-ready `connections.json`, field rules at save and connect, sheet, menus, delete (wave 3)

**Wave 4** *(blocked on Wave 3 completion)*
- [x] 28-04-PLAN.md — Nothing a server prints reaches the Mac: clipboard replies dropped, `localhost` links refused in every viewer (wave 4)

**Wave 5** *(blocked on Wave 4 completion)*
- [x] 28-05-PLAN.md — Every sign-in method, known-hosts override, SSH sessions through an update handoff, VM checklist (wave 5)

**Wave 6** *(blocked on Wave 5 completion)*
- [ ] 28-06-PLAN.md — Signed build in the VM: real sshd, jump hosts, Local Network, real update, viewers, look; closes the requirements (wave 6, needs the external drive)

**Notes**:
- Engine: `/usr/bin/ssh` in the daemon PTY under a small per-tab supervisor (research C2). Build the supervisor here, not in Phase 29, so that Reconnect does not have to rework how sessions end.
- The catalog's record format is sync-ready from its first version: stable IDs, modified times, tombstones, a schema version, and unknown fields kept. Phase 32 must need no migration.
- In this phase secrets are typed into the tab at ssh's own prompts. Saving them is Phase 29.
- An older daemon must refuse an SSH session request, never open a local shell in its place (research, new route `POST /ssh-sessions`).
- Settle at discuss: whether a server may write to the clipboard (OSC 52 write), as a shell can today. Reads are blocked either way.
- To prove at planning: how sign-in prompts look under macOS's OpenSSH, which `SSH_AUTH_SOCK` a launchd daemon sees, and whether a daemon session to a LAN host raises the Local Network prompt, which nobody can click on an unattended Mac.

**UI hint**: yes

### Phase 29: Reconnect and Saved Credentials

**Goal**: An SSH tab on an unattended Mac survives a lost link. The user brings it back from wherever they are watching, without typing a password if they chose to save it, and the saved secret goes nowhere but to `ssh`.
**Depends on**: Phase 28
**Requirements**: SSHT-06, SSHT-07, SSHT-08, CRED-02, CRED-03, CRED-04, CRED-05, CRED-06, CRED-07
**Success Criteria** (what must be TRUE):
  1. Within about a minute of the link being cut, every viewer of the tab shows "Connection lost" with the tab and its history kept, including when a full-screen program was running. A normal `exit` still ends the session as it does today. (SSHT-06, SSHT-07)
  2. Pressing Reconnect in the Mac app, on another Mac, in a browser or in the iPhone view starts a new shell below the old history in the same tab, with the same name and share. Two viewers pressing at once start one connection. A disconnected tab, its history and its share survive a Portty update and can still be reconnected. (SSHT-07, SSHT-08)
  3. After a successful sign-in, and only then, the user can save the password or passphrase, or for that connection the private key too; saving is off by default. The next connect and Reconnect then sign in without asking. This is proven on a signed build through the launchd daemon, with the Portty window quit, with the screen locked, and after an update. (CRED-02, CRED-03, CRED-04)
  4. If the user, host, port or jump host of a connection changes, or the server rejects the saved secret, Portty asks again and does not retry the old one in a loop. The user can remove a saved credential, and deleting a connection says what else is removed. (CRED-05, CRED-06)
  5. After sign-ins with a saved password, passphrase and key, no secret is found in the terminal, session history, process arguments, environment, logs or any shared view, and no key file is on disk. One-time codes are never offered for saving. (CRED-04, CRED-07)

**Plans:** 6/6 plans executed

Plans:

- [x] 29-01-PLAN.md — A lost link keeps the tab and its history; Return reconnects; ssh's reason stays readable after full-screen programs (wave 1)
- [x] 29-02-PLAN.md — Keychain proof on two signed builds in the VM: askpass, saved password; stops for the owner if it fails (wave 2, needs the external drive)
- [x] 29-03-PLAN.md — Link state and the Reconnect button in every viewer; a lost tab survives an update (wave 3)
- [x] 29-04-PLAN.md — Save question on this Mac and the other Mac, passphrases, "Offer to save", refusal for browsers (wave 4)
- [x] 29-05-PLAN.md — Private key in the Keychain, Remove, Delete, leak test (wave 5)
- [x] 29-06-PLAN.md — Signed builds in the VM: cuts, Keychain, update, viewers; closes the requirements (wave 6, needs the external drive)

**Notes**:
- Any viewer may press Reconnect (owner decision 2026-12-28). Terminal shares open only for the host's own Tailscale account, so no guest gets this.
- Start with a short proof of the two unproven parts: `SSH_ASKPASS` answering a real sign-in, and a Keychain read from the launchd daemon. A Keychain prompt that nobody can click must fail with a clear message, not hang the tab. If the proof fails, stop and ask the owner; the research fallback is typing the secret at every sign-in.
- The daemon-side supervisor reads the Keychain and answers askpass; the askpass helper never reads it (research C3). Phase 30 reuses this helper.
- A remote command can also exit with 255, the code `ssh` uses for its own failures. Decide at planning how to tell them apart, so a normal exit does not offer Reconnect.

**UI hint**: yes

### Phase 30: SFTP Browser and Transfers

**Goal**: The user moves and manages files on any saved server from a two-pane tab, and can trust that nothing is overwritten, half-written or deleted without being asked.
**Depends on**: Phase 28, Phase 29
**Requirements**: CONN-02, SSHT-05, SFTP-01, SFTP-02, SFTP-03, SFTP-04, SFTP-05, SFTP-06, SFTP-07, SFTP-08, SFTP-09, SFTP-10, SFTP-11, SFTP-12, SFTP-13
**Success Criteria** (what must be TRUE):
  1. From a saved connection in the sidebar the user opens either an SSH terminal or an SFTP tab, with local files on the left and remote files on the right. Path bar, sorting, hidden-files toggle, multi-select, Mac shortcuts and the context menu work in both panes, and a folder of 10,000 items stays usable. (CONN-02, SFTP-01, SFTP-02, SFTP-11)
  2. The user uploads and downloads files and folders with buttons, by dragging between panes and by dropping from Finder, including a file larger than the Mac's memory. Each transfer shows progress, can be cancelled alone or with all others, and can be retried; one failure does not stop the rest. (SFTP-03, SFTP-04, SFTP-11)
  3. An existing name offers Replace, Skip or Keep Both with "Apply to all", and rename, move and new folder never overwrite silently. Local deletes go to the Trash; remote deletes ask first with an item count and leave symlink targets alone. Remote permissions can be changed. Cutting the link or cancelling mid-transfer leaves no partial file under the real name. (SFTP-05, SFTP-06, SFTP-07, SFTP-08, SFTP-09)
  4. Server errors appear inline, and after a dropped link the user reconnects to the same folder. A changed host key stops SFTP and SSH with a clear warning, even when `~/.ssh/config` turns checking off. (SFTP-12, SSHT-05)
  5. A server that sends names such as `../x` or `a/b` cannot write outside the folder the user chose. Requests from a browser, the iPhone view or another Mac find no way to SFTP or the connection list, and no other device can read or list a saved credential. (SFTP-10, SFTP-13)

**Plans:** 9/9 plans executed

Plans:

- [x] 30-01-PLAN.md — Facts from a real WKWebView in the VM, then the SFTP tab with this Mac's files on the left (wave 1, needs the external drive)
- [x] 30-02-PLAN.md — The server's files on the right: one ssh start shared with the terminal, questions in dialogs, changed host key stops, licence notices (wave 2)
- [x] 30-03-PLAN.md — Saved sign-ins, the save question, lost link and Reconnect to the same folder (wave 3)
- [x] 30-04-PLAN.md — Files up and down through the one safe write routine: conflicts, progress, Cancel, Retry (wave 4)
- [x] 30-05-PLAN.md — Folders, Merge, Apply to all, Details; close, quit and update ask first (wave 5)
- [x] 30-06-PLAN.md — New folder, rename, move, drags between the panes, drops from Finder (wave 6)
- [x] 30-07-PLAN.md — Trash, counted delete on the server, permissions (wave 7)
- [x] 30-08-PLAN.md — Signed builds in the VM: sign-in, look, lost link, big files, conflicts (wave 8, needs the external drive)
- [x] 30-09-PLAN.md — Signed builds in the VM: folders, quit and update, drags, deletes, no way in; closes the requirements (wave 9, needs the external drive)

**Notes**:
- The file panes and local-file side need only Phase 28 and can start beside Phase 29. Sign-in cannot: SFTP has no terminal to prompt in, so it needs Phase 29's askpass helper.
- Engine: `github.com/pkg/sftp` over `ssh -s` in the Mac app's own process, one `ssh` per SFTP tab. An open SFTP tab therefore ends with the app, so quit, tab close and update install ask first while a transfer is running.
- Start from AgentHub's file browser (`~/dev/agenthub`), restyled, with one pane component used twice. The research lists four AgentHub defects not to carry over.
- One safe write-and-replace routine is built here and reused by Phase 31. Decide at planning what it does on servers without atomic rename.
- CONN-02 and SSHT-05 sit here because this is where their SFTP halves exist. Their SSH halves are proven in Phase 28.

**UI hint**: yes

### Phase 31: Remote File Preview and Editing

**Goal**: The user looks at and edits files on a server as if they were local, in the editor they like, with no lost edits and no way for a remote file to run on the Mac.
**Depends on**: Phase 30
**Requirements**: FILE-01, FILE-02, FILE-03, FILE-04, FILE-05, FILE-06, FILE-07
**Success Criteria** (what must be TRUE):
  1. The user previews remote images, PDFs and Markdown in Portty's preview tabs. (FILE-01)
  2. The user opens a remote file in the Mac's default text editor, or in one other app chosen in Settings, and each save uploads with a visible uploading, saved or failed state. Proven with TextEdit, VS Code and vim, two saves in each. (FILE-02, FILE-03)
  3. The user edits a UTF-8 text file in the built-in editor with save and find, keeps its line endings, and is warned about unsaved changes when closing the tab, quitting or installing an update. (FILE-04)
  4. If the file changed on the server since it was opened, the user is asked before anything is overwritten. A save keeps the file's permissions and symlink. An edit saved while the link is down, or when Portty quits before the upload finishes, is still there afterwards and can be uploaded. (FILE-05, FILE-06)
  5. Opening, previewing or editing a remote `.command` script, an app bundle, or an SVG or Markdown file with embedded script never runs it. (FILE-07)

**Plans:** 10/10 plans executed

Plans:

- [x] 31-01-PLAN.md — Facts in the VM, the page's two protections, first picture preview (wave 1, needs the external drive)
- [x] 31-02-PLAN.md — All previews, limits, progress and messages (wave 2)
- [x] 31-03-PLAN.md — Built-in editor: open and save, safe store, only to its own server (wave 3)
- [x] 31-04-PLAN.md — Undo, Find, read-only, states and safety copy (wave 4)
- [x] 31-05-PLAN.md — Questions before overwriting, failures, Reconnect (wave 5)
- [x] 31-06-PLAN.md — Edits survive crash, quit, update and deletion, and can always be finished (wave 6)
- [x] 31-07-PLAN.md — Mac editor: open by name, upload on every save (wave 7)
- [x] 31-08-PLAN.md — App in Settings, old copies, notifications (wave 8)
- [x] 31-09-PLAN.md — VM: previews, editor, hostile files, security review (wave 9, needs the external drive)
- [x] 31-10-PLAN.md — VM: saving, Mac editors, endings, closing the phase (wave 10, needs the external drive)

**Notes**:
- This is the phase where remote content reaches the Mac app's web view, which has no script CSP, so injected script would reach every app binding. Preview only through the existing sanitizing pipeline, and run a security review before the phase closes.
- Never a bare `open` on a remote file: use the text-editor route or the chosen app. Working copies live in a private folder that survives a crash and are deleted only after a confirmed upload or an explicit discard.
- Uploads go through Phase 30's write-and-replace routine. Preview, Mac editor and built-in editor are separate slices and can be built in parallel.
- Settle at discuss: the wording and the default of the changed-on-server question. The default should not be Overwrite.

**UI hint**: yes

### Phase 32: iCloud Sync and v3.0.0 Release

**Goal**: The home and office Macs share one connection list, and the credentials the user picks, by iCloud. v3.0.0 is published after proof that updating to it costs no permission and no live session.
**Depends on**: Phase 27, Phase 28, Phase 29, Phase 31
**Requirements**: SYNC-01, SYNC-02, SYNC-03, SYNC-04, SYNC-05, SIGN-03, REL-03
**Success Criteria** (what must be TRUE):
  1. Sync is off by default. Turning it on for two Macs that each have connections merges both lists and loses none. Edits and deletions reach the other Mac, and deleted connections stay deleted even after a Mac that was offline comes back. A crafted synced record is refused as a local one is. (SYNC-01, SYNC-02)
  2. The user turns on sync separately for a saved credential, also off by default, and the other Mac's launchd daemon signs in with it. Any action that would remove it from the other Macs warns first. (SYNC-03, SYNC-04)
  3. With sync turned off, with iCloud unavailable (signed out or iCloud Drive off, which macOS doesn't let Portty tell apart), or with iCloud blocked by company management, every connection and credential saved on this Mac still works, and the sync status says which of these three it is. (SYNC-05)
  4. On a release candidate, updating from v2.1.0 through the built-in updater keeps the Screen Recording and Accessibility permissions with no new prompt, and keeps live sessions. Proven in the VM first, then on a real Mac. (SIGN-03)
  5. The owner has read the README and `docs/releases/v3.0.0.md` against the shipped build and decided to publish. v3.0.0 then installs as a notarized DMG and through the built-in updater, and `TESTING.md` is up to date. (REL-03)

**Plans:** 7/12 plans executed

Plans:

- [x] 32-01-PLAN.md — Script for replacing the certificate secrets, its rehearsal in the VM, and owner visit 1 (wave 1, needs the external drive and the owner)
- [x] 32-02-PLAN.md — One signed build with the iCloud entitlements through both launch gates, and releases that always wait as a draft (wave 2)
- [x] 32-03-PLAN.md — First release candidate in the VM: strict launch, update from v2.1.0 in the app and by DMG (wave 3, needs the external drive)
- [x] 32-04-PLAN.md — Turn sync on, and a connection arrives on the other Mac; merge rules and refusals (wave 4)
- [x] 32-05-PLAN.md — Status for every case, limits, and Remove from iCloud (wave 5)
- [x] 32-06-PLAN.md — Changes and deletions that arrive while a connection is open or in use (wave 6)
- [x] 32-07-PLAN.md — Chosen sign-ins through iCloud Keychain, read by the background service (wave 7)
- [ ] 32-08-PLAN.md — Warnings before a sign-in is taken from the other Macs, and licence notices (wave 8)
- [ ] 32-09-PLAN.md — Finished sync in the VM: no iCloud, two Macs, the look, no way in, security review (wave 9, needs the external drive)
- [ ] 32-10-PLAN.md — New candidate in the VM, rehearsed owner steps, and owner visit 2 on both Macs with one night (wave 10, needs the external drive and the owner)
- [ ] 32-11-PLAN.md — README, release notes, TESTING.md, and the owner's three answers (wave 11, needs the owner)
- [ ] 32-12-PLAN.md — Final file checked as a draft, published, first real updates, phase closed (wave 12, needs the external drive and the owner)
**Notes**:
- Do not plan the sync work until Phase 27 has recorded its route. If both routes failed, the owner decides whether v3.0.0 ships without sync; the release part does not depend on sync.
- The local list stays the source of truth. An empty, signed-out or unreachable iCloud never deletes a local connection.
- Changing or deleting a synced Keychain item changes it on every Mac, so turning sync off for a credential keeps the local copy and leaves the other Macs alone unless the user confirms removal.
- Under the Keychain route there is no change notification: the app re-reads on launch and focus, and iCloud Keychain must be on.
- Both Macs use the same Apple Account and allow iCloud (owner, 2026-12-28). The blocked-by-management case therefore needs a simulated check.
- Order: sync, then Claude pushes `v3.0.0-rc.N` once CI is green, then VM checks, the real-Mac check, README and release notes together, and the owner's publish decision. Claude does not push the final tag unasked. Every command the owner runs on a real Mac is run in the VM first.

**UI hint**: yes

## Progress

**Execution Order:** 27 and 28 can run in parallel → 29 → 30 → 31 → 32. Phase 27 blocks only Phase 32. The file-pane part of Phase 30 can start beside Phase 29; its sign-in part cannot.

| Phase | Milestone | Plans Complete | Status | Completed |
|-------|-----------|----------------|--------|-----------|
| 27. Signing and iCloud Spike | v3.0 | 6/6 | Complete | 2026-12-29 |
| 28. SSH Terminal from Saved Connections | v3.0 | 5/6 | In Progress | - |
| 29. Reconnect and Saved Credentials | v3.0 | 6/6 | In Progress | - |
| 30. SFTP Browser and Transfers | v3.0 | 9/9 | In Progress | - |
| 31. Remote File Preview and Editing | v3.0 | 10/10 | In Progress | - |
| 32. iCloud Sync and v3.0.0 Release | v3.0 | 7/12 | In Progress | - |
