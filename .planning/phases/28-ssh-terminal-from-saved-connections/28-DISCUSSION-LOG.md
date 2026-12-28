# Phase 28: SSH Terminal from Saved Connections - Discussion Log

> **Audit trail only.** Decisions are in CONTEXT.md; this log preserves the alternatives.

**Date:** 2026-12-28
**Phase:** 28-ssh-terminal-from-saved-connections
**Mode:** Smart discuss (autonomous)

| Question | Options shown | Answer |
|----------|---------------|--------|
| Where should `~/.ssh/config` hosts appear? | One mixed list; Own collapsible group; Only when adding | One mixed list |
| Where should a running SSH tab be listed? | Under its connection; Under This Mac | Under its connection |
| What should clicking a connection with an open session do? | Go to the open one; Always start another | You decide |
| May a server put text on the clipboard? | Block it; Allow, like shells; Choose per connection | You decide |

## Claude's Discretion
- Click: go to the open session.
- Clipboard: allow writes as in shells, under the existing Settings switch; reads refused.
