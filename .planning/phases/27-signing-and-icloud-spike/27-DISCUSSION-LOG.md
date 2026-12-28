# Phase 27: Signing and iCloud Spike - Discussion Log

> **Audit trail only.** Do not use as input to planning, research, or execution agents.
> Decisions are captured in CONTEXT.md — this log preserves the alternatives considered.

**Date:** 2026-12-28
**Phase:** 27-signing-and-icloud-spike
**Areas discussed:** Test VMs, Test app ID, Profile, Second Mac

---

## Test VMs

| Option | Description | Selected |
|--------|-------------|----------|
| Rebuild them (recommended) | Install Tart, download a macOS image | ✓ |
| I'll restore them | Owner restores from a backup | |
| Go without VMs for now | Leave VM checks open | |

**User's choice:** "Rebuiild them, but do so on the Sandisk-2TB external drive."

## Test app ID

| Option | Description | Selected |
|--------|-------------|----------|
| Separate test app (recommended) | Own ID on real Macs, real ID in the VM only; two profiles | ✓ |
| Real Portty ID everywhere | One profile, risk of confusing macOS | |

**User's choice:** Separate test app

## Profile

| Option | Description | Selected |
|--------|-------------|----------|
| In the repo (recommended) | Reviewable and reproducible | ✓ |
| GitHub secret | Not public, changes invisible | |

**User's choice:** In the repo

## Second Mac

| Option | Description | Selected |
|--------|-------------|----------|
| Office Mac | The exact pair that will be used | ✓ |
| A test VM | Nothing on the office Mac, less conclusive | |

**User's choice:** Office Mac

## Decided autonomously

[auto] [Release gate] — Q: "How does the pipeline check that the app launches?" → Selected: "A script in sign-macos before the artifact upload" (reversible technical — decided autonomously: one script and one step)
[auto] [Release gate] — Q: "How is the gate tested without publishing?" → Selected: "Fixture tests plus local signing" (reversible technical — decided autonomously: test method only)
[auto] [Test app] — Q: "Where does the test app live?" → Selected: "Nested module under spike/" (reversible technical — decided autonomously: throwaway code)
[auto] [Branching] — Q: "Which branch do phases use?" → Selected: "The milestone branch" (reversible technical — decided autonomously: owner's standing preference, one config value)

## Deferred Ideas

None
