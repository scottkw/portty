# Phase 30: SFTP Browser and Transfers - Context

**Gathered:** 2026-12-29
**Status:** Ready for design

<domain>
## Phase Boundary

From a saved connection the user opens an SFTP tab: local files on the left, files on the server on the right. They browse, copy, rename, move, delete and change permissions, and nothing is overwritten, half-written or deleted without being asked.

Not in this phase: preview and editing of remote files (31), iCloud sync (32), resuming a partial transfer (SFTP-14), opening at the shell's folder (SFTP-15), dragging out of Portty to Finder, copying from server to server.

</domain>

<decisions>
## Implementation Decisions

### The tab
- Two panes, local left and remote right (owner).
- A new tab starts in the last folders used for that server, on both sides; home the first time or when a folder is gone (owner, 2026-12-28).
- Default, not asked: SFTP again for the same server jumps to its open tab; "New Tab" is in the menu.
- Default, not asked: a double-click opens a folder and only selects a file, until Phase 31 gives files a meaning.
- An SFTP tab belongs to the Mac's window. It is not shared, not restored after a restart, and ends with the app. "Quit GUI Only" only hides the window and keeps it.

### Files
- Permissions can be edited (owner).
- Local deletes go to the Trash; a volume without one shows the error and deletes nothing.
- Default, not asked: every downloaded file gets macOS's "downloaded from the internet" mark.
- Default, not asked: on a server that can't swap a file in one step, Replace warns that the file is briefly missing, then does it.
- Symlinks are listed as links. A copied folder skips links and says how many. A delete removes the link, never its target.

### Links and sign-in
- Lost link: ask first, never reconnect by itself (owner). Reconnect returns to the same folder.
- Sign-in uses the saved credentials of Phase 29. Without one, Portty asks in a dialog, because this tab has no terminal. Saving is offered only after it worked, for saved connections only, under the same rules as Phase 29 (owner's rules carried over).
- A changed host key stops SFTP like SSH, also when the config turns checking off.

### Engine
- One `/usr/bin/ssh -s … sftp` per tab, started by the Mac app, sharing Phase 28's command, wrapper and known-hosts step rather than copying them.
- `github.com/pkg/sftp` over its pipes. **Needs the owner's OK before the download**; it raises `x/crypto` and `x/sys`, so the full suite runs with it.
- No route on the daemon, the share server or the tailnet. The `files_removed_test.go` guards stay.
- One safe write-and-replace routine, built once and used by every transfer; Phase 31 reuses it.
- Pane-to-pane drags use pointer events; Finder drops use Wails' native drop. Long lists are windowed by hand. No new frontend package.
- The guard that asks before an update ends a transfer sits in Go, before the install starts.

### Settle at planning
- Phase 29's askpass answers only the ssh of a terminal tab. Decide how the app's own ssh gets answers without opening that door to anything else.
- With native drop on, a Finder file dropped on a terminal must do no less than it does today. Find out what that is first.
- WKWebView: ⌘A and ⌘C in a pane, drop coordinates, 10,000 rows in React. Prove them in the first slice.

### Claude's Discretion
- Wording, placement and states: UI-SPEC. The "default, not asked" lines are shown to the owner with the design and can still change.

</decisions>

<canonical_refs>
## Canonical References

- `.planning/research/PHASE-30-FACTS.md`: AgentHub reuse, Wails drop, list speed, pkg/sftp, slices, risks
- `.planning/research/PITFALLS.md`, `ARCHITECTURE.md`: transfer and path safety
- `.planning/phases/28-ssh-terminal-from-saved-connections/28-UI-SPEC.md` and `28-CONTEXT.md`: look, wording, engine contracts
- `.planning/phases/29-reconnect-and-saved-credentials/29-UI-SPEC.md` and `29-RESULTS.md` ("For later phases")

</canonical_refs>
