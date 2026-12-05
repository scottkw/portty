# Phase 26 CI flake: TestHandoff_RefusesPIDMismatch (CIFL-01)

Date: 2026-12-04. Found on Build run 47413153337 (tag `v2.1.0-rc.1`, commit `dc5797cf`). The same commit had passed on the branch.

```
handoff: takeover aborted (code 4): HELLO-OK pid 2447 does not match the socket peer (0, no peer pid)
handoff: rolled back at state after 34ms: session 3ed4f7c4: write unix /tmp/dtest187_ho.sock->: write: broken pipe (sessions=1, takeover pid 2447)
--- FAIL: TestHandoff_RefusesPIDMismatch/mismatch (0.56s)
    handoff_test.go:930: after the refusal: 1 descriptors not open before: fd 589 (dev 16777227 ino 3161648 rdev 0)
```

## Root cause: the test measured too early (no product leak)

- The extra fd is a regular file on the data volume (rdev 0, real dev). An fstat check shows a unix listener reports dev -1 and a TCP listener dev 0, so this fd is the scene's `daemon.lock`.
- The takeover refuses right after HELLO-OK and never calls recvmsg, so nothing it received is open. The old daemon has already sent HELLO-OK and keeps going in its own goroutine (same process in tests): FREEZE, GLOBAL, then `fdpass.Send`. That function dups each fd it sends (`F_DUPFD_CLOEXEC`: lock first, then the listeners) and closes the dups in a defer after `WriteMsgUnix`. Next comes a session send, the broken pipe, and the rollback.
- `runTakeover` returns as soon as it refuses. The test then read `/dev/fd` straight away and could catch the old side's short-lived lock dup.
- Evidence: before the fix, `-race -cpu=1 -count=60` failed 1/60 locally with the same message (fd 536, a regular file, load average about 300). A temporary probe (not committed) polled the receivable fds after the refused takeover until the old side's handoff ended. In one run of about 10 it saw an extra fd while the old handoff was active. In every run, 0 extra fds were left once it ended.

## Fix (test only)

`waitOldHandoffEnded` in `internal/daemon/handoff_test.go` waits until the old API's `handoffDone` is nil, which `endHandoff` sets when `serveHandoff` returns. The old side sets `handoffDone` before it writes HELLO-OK, so once the takeover has returned, this condition means "the old side is done", including the deferred close of its dups. The wait is on a condition: no fixed sleep and no longer timeout (the 5 s `waitFor` bound fails loudly).

It is used in:
- `TestHandoff_RefusesPIDMismatch` before its fd check.
- `TestHandoffFault_EveryStep` before its fd check. Its `new:after-hello` step has the same shape: the existing "old daemon thawed" wait already holds when the old side hasn't frozen yet.

## Evidence (all `-race`, GOTOOLCHAIN=go1.26.11)

| Run | Result | Load average (before / after) |
|-----|--------|-------------------------------|
| TestHandoff_RefusesPIDMismatch, before the fix, `-cpu=1 -count=60` | 1/60 FAIL (the CI message) | ~284 / ~370 |
| TestHandoff_RefusesPIDMismatch, after, `-cpu=1 -count=60` | 60/60 pass, 95.5 s | 467 / 340 |
| Whole `internal/daemon`, `-race -short -count=1` (CI's flags) | run 1: one FAIL in an unrelated test, `TestGetSessionStyledTailLines_UnstrippedQueryNeverHangs` (its 10 s wall-clock hang guard tripped on a 192 KiB random blob); run 2: ok, 167.9 s | run 1: 324 / ~250; run 2: 169 / 87 |
| TestHandoffFault_EveryStep, after, `-cpu=1 -count=20` | 20/20 pass, 161.4 s | ~250 / 187 |
| Build (CI) on the fix commit `8300155f` | run 47470829047: success, attempt 1 (no rerun) | n/a |

## Not changed: TestGetSessionStyledTailLines_UnstrippedQueryNeverHangs

It failed once in the first local package run, at a host load average of about 320 to 380 (other agents were running on 8 cores). It passed on the rerun at lower load, and it has not failed in CI. It's a wall-clock guard against a parser hang, so raising its bound would hide the thing it checks. Recorded here as load-induced. If it ever fails on a CI runner, look at it first.
