# Phase 29: Reconnect and Saved Credentials - Context

**Gathered:** 2026-12-28
**Status:** Ready for design; the Keychain proof comes first in the build

<domain>
## Phase Boundary

A lost SSH link is noticed within about a minute and says so. Anyone viewing the tab can bring it back in the same tab, with its history. The user can save a password, a key passphrase or a private key per connection in the Keychain of the Mac that hosts the tab.

Not in this phase: SFTP (30, 31), iCloud sync of connections or credentials (32).

</domain>

<decisions>
## Implementation Decisions

### Reconnect
- Ask first: Portty never reconnects by itself (owner).
- Anyone viewing a shared tab may press Reconnect (owner).
- Offered only after a working session was lost. A failed first try keeps Phase 28's error and Return (owner, 2026-12-28).
- Default, not asked: a line in the tab plus a Reconnect button, so `portty attach` and older viewers also see a way back.
- Default, not asked: Reconnect uses the connection as it is saved now, and says so if it was deleted.

### Saved credentials
- Per connection the user chooses: passwords and passphrases only, or the private key too (owner: "Offer the user A and B and let them choose.").
- Saving and iCloud sync are separate choices, both off by default (owner). The sync choice arrives with Phase 32.
- The password is typed in the tab as usual. Once it has worked, Portty asks whether to save it (owner, 2026-12-28).
- The question appears in the Portty app on the hosting Mac and on the owner's other Mac, never in a browser or on the iPhone. The secret is always stored on the hosting Mac (owner, 2026-12-28).
- Offered only for connections saved in Portty, not for `~/.ssh/config` hosts (owner, 2026-12-28).
- Saving the private key too is chosen in the connection's settings, not in the question (owner, 2026-12-28).
- Default, not asked: a saved password answers a server's own question once, only when it is exactly "Password:".
- One-time codes are never saved. A saved credential is bound to user, host, port and jump host.

### Proof before building
- A signed build in the VM must show the Keychain read from the launchd service, including after an update and with the screen locked. If the proof fails, stop and ask the owner.

### Settle at planning
- SFTP-13 says saved credentials can't be reached from another Mac. The owner lets the other Mac's app save one, so the requirement must read: no other device can read or list a saved credential.
- "Never in a browser" must be enforced on the hosting Mac: the other Mac's app and a browser use the same share endpoint today.
- Reconnect is a request the host checks, never a typed Return (this overrides the suggestion in PHASE-29-FACTS section 4).

### Claude's Discretion
- Wording, placement and states: UI-SPEC. The "default, not asked" lines are shown to the owner with the design and can still change.

</decisions>

<canonical_refs>
## Canonical References

- `.planning/research/PHASE-29-FACTS.md`: measured askpass, keepalive, exit status and handoff facts
- `.planning/phases/28-ssh-terminal-from-saved-connections/28-UI-SPEC.md`: the look and wording this phase extends
- `.planning/phases/28-ssh-terminal-from-saved-connections/28-CONTEXT.md`: engine contracts and accepted limits

</canonical_refs>
