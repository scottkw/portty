# Phase 32: iCloud Sync and v3.0.0 Release - Context

**Gathered:** 2026-12-29
**Status:** Decisions settled; plan after Phase 31 is built

<domain>
## Phase Boundary

The owner's Macs share one connection list, and the sign-ins they pick, through iCloud. Then v3.0.0 is proven and published.

Not in this phase: syncing last folders (`sftp-folders.json`), known hosts, `~/.ssh/config`, app settings or key files on disk.

</domain>

<decisions>
## Implementation Decisions

### Connections
- Off by default. The route is iCloud key-value storage (measured in Phase 27).
- Both Macs have the same server saved when sync is turned on: **keep both** entries, each with its own saved sign-in; never combine (owner, 2026-12-29).
- The same connection edited on both Macs before they synced: **the newest edit wins**, without a question. The earlier edit is lost (owner, 2026-12-29).
- A deletion wins over any edit: SYNC-02 says deleted connections do not come back.
- A deletion that arrives on a Mac with its **own private key** saved for the connection asks there first: the connection stays, marked as deleted on the other Mac, until the user deletes or keeps it. Without such a key it disappears by itself, with its saved passwords (owner, 2026-12-29).
- Turning sync off on one Mac: that Mac keeps its list, the iCloud copy stays and the other Mac goes on syncing. A **separate button in Settings removes the iCloud copy**, after a warning (owner, 2026-12-29).
- Default, not asked: no Mac loses its local list by that button. It turns sync off on the other Mac too, so the list isn't put straight back.
- The local list is the source of truth. An empty, signed-out or unreachable iCloud never deletes a local connection.
- A synced record is checked like a local one; a bad one is refused.

### Sign-ins
- Synced Keychain items. A separate choice per saved sign-in, off by default.
- It is turned on **only in the connection's settings**. The question after sign-in stays as it is and saves to this Mac only (owner, 2026-12-29).
- Any action that removes a synced sign-in from the other Macs warns first, deleting a connection included. Turning sync off for one keeps the local copy and leaves the other Macs alone, unless the user confirms removal.

### Release
- Both Macs use the same Apple Account and allow iCloud (owner, 2026-12-28), so "blocked by management" needs a simulated check.
- The owner checks of Phases 28 and 29 (iPhone, other Mac, sleep) run on the first official v3.0 test build, not on an earlier one (owner, 2026-12-29). Every step is practiced in the VM first.
- The list in iCloud gets **no encryption of its own** ("Keep it simple", owner, 2026-12-31). It holds names, server addresses, user names, key file paths and sign-in choices, never a password or key; those go only through iCloud Keychain, which is end-to-end encrypted. Apple encrypts app data in transit and on its servers, but holds the keys by default, so it could read the list. The README says what is synced and that (32-11).
- The final tag and publishing need the owner's yes; README and release notes are shown first.

### Claude's Discretion
- Wording, placement and the sync status: UI-SPEC. The "default, not asked" lines are shown to the owner with the design and can still change.

</decisions>

<carried>
## Carried from Earlier Phases

- `27-RESULTS.md` "Carried to Phase 32": profile and entitlements in one change; the GitHub signing secrets (old certificate ends 2027-02-01), replaced before the first v3.0 test build with steps tested first; M-248; M-245 passes on the release candidate before any final tag; the pin test of the gate step.
- `27-RESULTS.md` not tested: a change on both Macs at once, a deletion on one Mac, iCloud Drive or Passwords off, a wake after a long sleep, the real App ID. The office Mac's record shows no change notification, so the app also reads on launch and focus.
- `28-RESULTS.md`: an installed v2.x waits only 3 s for the update installer. Test v2.1.0 to v3.0.0 in the VM and say it in the release notes if it matters.
- `28-03-SUMMARY.md`: a merge needs its own method on `Catalog`, under the same lock. Records already have stable IDs, modified times and tombstones.
- `29-RESULTS.md`: one Keychain item per connection and kind; listing and deleting work with a locked Keychain, reading and writing don't. Today's items are in the file-based login Keychain, which doesn't sync.
- Licence notices for Portty's older dependencies, in the file Phase 30 adds.
- Accessibility wording in the Phase 27 `deferred-items.md`.

</carried>

<canonical_refs>
## Canonical References

- `.planning/ROADMAP.md` Phase 32 and `.planning/REQUIREMENTS.md` SYNC-01 to SYNC-05, SIGN-03, REL-03
- `.planning/phases/27-signing-and-icloud-spike/27-RESULTS.md`
- `.planning/phases/29-reconnect-and-saved-credentials/29-UI-SPEC.md`: the connection's settings this phase extends

</canonical_refs>

## Added 2026-12-29, after PHASE-32-FACTS.md

- **No test Apple Accounts (owner: too much trouble). Don't ask again.** Signed out, iCloud Drive off, iCloud Keychain off and a changed account are covered by automated tests with a fake iCloud, and by a design that is safe whatever macOS answers: no answer from iCloud ever deletes or replaces something saved on this Mac, and the status text names no cause that Portty can't be sure of. Real sync is checked on the owner's two Macs, with the owner's account, in the same visit as the other checks of the first v3.0 test build. Nobody signs that account out, turns its iCloud settings off, or signs it in to a VM.
- Told to the owner, no objection so far: the certificate on GitHub is replaced at the start of this phase, with rehearsed steps; the final release waits as a draft until its own file has passed in the VM.
