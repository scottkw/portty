# Phase 30: Deferred items

Found while working on this phase, not caused by it, not fixed here.

- **`tests/check-share-removal.sh` fails, and CI runs it** (found in 30-01). It reports `internal/sshconn/link.go:128` and `internal/sshconn/link_test.go:396`: the help line about macOS's Local Network setting, added by `b45d70dd` (Phase 28), contains four words the gate forbids because the removed LAN server used them. The line has nothing to do with that server. To fix it, either change the line's wording, or have the gate skip these two lines. Do it before the next push; the build job stops at this step.
