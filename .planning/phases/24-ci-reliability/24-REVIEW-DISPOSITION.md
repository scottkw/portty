---
phase: 24-ci-reliability
review: 24-REVIEW.md
counts: { critical: 0, warning: 2, info: 4 }
open: 0
---

# Phase 24 Review Disposition

| ID | Severity | Disposition | Rationale |
|----|----------|-------------|-----------|
| WR-01 | warning | deferred | Pre-existing behavior (stall clock stamped before `src.Start`), not introduced by Phase 24 and not a CI flake. Real product issue, recorded for a later phase: stamp `lastFrameAt` at publish time. Out of CIFL-01 scope. |
| WR-02 | warning | accepted | Unbounded `handlers.Wait()` follows the established `pcServer` pattern (6aaa2670). A hang surfaces as a `go test` timeout with goroutine dump naming the handler; bounding it would add a timeout CONTEXT forbids using to hide races. |
| IN-01 | info | deferred | `fanDone` nil for every no-source state; can skip a just-set retry delay. Pre-existing edge, no observed failure; note for the same later phase as WR-01. |
| IN-02 | info | accepted | Deliberate (RESEARCH OQ2, owner-delegated decision): shaped tests are relative to an A-alone control; a uniform slowdown is no longer caught by these tests. |
| IN-03 | info | fixed | Docstring of TestQualityShaped_StillScreenDoesNotCollapseEstimate updated to the relative invariant. |
| IN-04 | info | accepted | Data race only on the test's own timeout (failure) path, after it has already failed; no effect on passing runs. |
