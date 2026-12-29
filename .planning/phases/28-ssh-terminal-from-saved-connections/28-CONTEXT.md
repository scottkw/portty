# Phase 28: SSH Terminal from Saved Connections - Context

**Gathered:** 2026-12-28
**Status:** Ready for planning

<domain>
## Phase Boundary

The user saves a server once, or picks one from `~/.ssh/config`, and works on it in a tab that looks, behaves and shares like any Portty shell. Secrets are typed at ssh's own prompts in the tab. The server gets no reach into the Mac hosting the tab.

Not in this phase: saved credentials, the Reconnect button and link state (29), SFTP (30, 31), iCloud sync (32).

</domain>

<decisions>
## Implementation Decisions

### Sidebar
- `~/.ssh/config` hosts and saved connections share one mixed list in a "Connections" group; config hosts carry a small mark (user decision).
- Running SSH sessions are nested under their connection, not under "This Mac" (user decision).

### Engine and contracts (settled by the approved roadmap and research C2, C4)
- `/usr/bin/ssh` runs in the daemon PTY under a per-tab supervisor, built in this phase — **Reversibility:** costly — a supervisor started by one build must keep working after an update to the next, so its environment and arguments are a contract between builds.
- New unix-socket route `POST /ssh-sessions`; an older daemon answers 404 and never opens a local shell instead — **Reversibility:** one-way — GUI, CLI and daemon of different builds talk over it during updates.
- The catalog record is sync-ready from version 1: stable IDs, modified times, tombstones, schema version, unknown fields kept, a file with a higher schema version never rewritten — **Reversibility:** one-way — Phase 32 syncs these records between Macs and must need no migration.
- Forced ssh options beat the user's config: `ControlMaster=no`, `ControlPath=none`, `StrictHostKeyChecking=ask`; the destination follows `--`; a changed host key always stops the connection.
- Path click, `localhost` links and clipboard reads are off in SSH tabs, enforced on the hosting Mac and not only in the viewer.
- Fields are validated on save and again at connect.

### Claude's Discretion
- Clicking a connection with a running session: the user said "You decide". Decided: go to its most recently used session; the context menu starts another. With no session running, a click connects.
- Clipboard write from a server (OSC 52): the user said "You decide". Decided: allowed as in a shell, following the existing Clipboard (OSC 52) switch in Settings, with no new setting. Running `ssh` in a shell tab behaves this way today. Reads are always refused.
- A running session whose connection was deleted, or whose alias left the config file, must stay visible and reachable in the Connections group until it ends.
- Wording, icons and states: UI-SPEC.

### Accepted limits (owner, 2026-12-28, during the build)
The owner was shown these three with the suggestion to leave them, and answered "Whatever you think.":
- A public DNS name that resolves to 127.0.0.1 still opens when clicked in an SSH tab.
- kitty's own clipboard protocol (OSC 5522) isn't filtered behind `portty attach`; kitty asks its user first.
- A Mac on an older Portty that views an SSH tab still opens some localhost links until it is updated.

</decisions>

<code_context>
## Existing Code Insights

### Reusable Assets
- `frontend/src/components/Sidebar.tsx`: groups, nested rows under a host, inline rename, `ContextMenu`, muted lines
- `NewSessionModal.tsx`, `SettingsRow.tsx`, `Switch.tsx`, `SettingsSheet.tsx`: sheet and form styles
- `SharePopover.tsx`: where the "viewers get a shell on that server" line goes
- `internal/relay/hub.go`: already filters terminal queries, including OSC 52 reads, from replayed history

### Established Patterns
- A sidebar row click focuses or opens; destructive actions live in the context menu with a confirm
- Text, not color, carries state
- The updater hands live PTYs to the new daemon through a gob handoff

### Integration Points
- `internal/daemon/api.go:234` session routes; engine, client, types and handoff in the same package
- `ListSessionsChecked` copies fields one by one and drops new ones silently
- The sidebar's local list must leave SSH sessions out of "This Mac"

</code_context>

<specifics>
## Specific Ideas

- User, verbatim: "The SSH terminal should mimic the remote terminal used for standard Portty shell connections. The configuration, UI/UX, etc. should be the same."
- Look: native macOS, few options, no "test connection" button.
- The Connections group appears only in the Mac app, never in the browser or iPhone view.

</specifics>

<deferred>
## Deferred Ideas

- Per-connection clipboard switch: offered, not chosen.

</deferred>
