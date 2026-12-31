# 32-06: where it stands

Branch gsd/v3.0-32-04, from 6e53d889 (also in `gsd-plan-head-before-32-06` of the git folder).

- Task 1 (the save with its three answers): done, d32017ab.
- Task 2 (a deletion arrives; the mark, Keep): done, bd7471b0.
- Task 3 (the delete question with sync, open tabs, TESTING.md): done, 3d9c11a2 and 467e62a0.
- Full runs: done, see 32-06-SUMMARY.md. Nothing is open.

## How it is built

- `Catalog.Save(conn, seen *Connection)`: `seen` is the connection as the sheet was opened with it; nil writes over any change. `ErrChanged` if other values are stored now, `ErrDeleted` for a tombstone in every case. The plan wanted the time; only the values can say whether a value really differs, so no time is passed and `Entry` has no UpdatedAt. Binding: `SaveConnection(c, opened | null)`, answer in `status`.
- The mark is in the record's `local.elsewhere`: state (`marked`, `kept`), unsure, seen, and the deletion as it came. `shared(r)` in merge.go gives that deletion instead of the record, so everything about iCloud (Merge, Live, room, Held) sees a deleted connection.
- `Merge(cloud, keys)`: keys are the answers of `OwnKeys` for `Incoming(cloud)`. An arriving deletion without an answer waits.
- Engine: `forget` in the state file is the note of sign-ins still to remove. `Engine.forget` runs at the end of every pass, also with sync off, asks for a key again and removes only with the answer "none".
- `DeletedNoticeSeen(ids)` takes the IDs, so that a mark that came meanwhile isn't taken as seen.
- `deleteBody({sync, status, kinds})` in signInCopy.ts builds the whole delete question. A comment marks where 32-08 puts the sentence about iCloud Keychain; it adds its own input then.
- `Status.Ever` / `ICloudState.ever`: sync is or was on; "off, but on before" has its own sentence.
- A test with an SSH tab that reconnects must set PORTTY_TEST_DAEMON_SOCKET, or its supervisor waits about 30 s for a daemon in the test's empty HOME.
