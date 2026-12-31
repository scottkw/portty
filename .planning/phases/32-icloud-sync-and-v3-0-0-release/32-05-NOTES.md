# 32-05: where it stands

Branch gsd/v3.0-32-04, from 4f8e7e4c (also in `gsd-plan-head-before-32-05` of the git folder).

- Task 1 (the status, without iCloud, another account): done but for row 2, "Blocked by management".
- Task 2 (no room, refused records): done. `room.go` decides what goes; a connection that is in iCloud can lose its place to a turn-on ID or a deletion.
- Task 3 (Remove from iCloud): done.
- Last: row 2, once `fact=managed-read` in the main tree's 32-RESULTS.md has a result (PENDING on 2026-12-31, 9:17).

## How it is built

- `Engine.Status()` is the one place that picks the case; `lib/syncCopy.ts` is the one place with words. App.tsx reads the state (start, focus, `icloud:changed`, opening Settings) and hands it to Settings.
- `Engine.look` is the comparison of the account, called before and after the read in `Pass`. macOS's notice "account changed" turns sync off even if the identity still compares equal, unless this Mac's own account was away in this launch, is the first one, or sync was only just turned on.
- `Engine.FirstAccount` takes the first identity after turning on without one. A pass never does that by itself, so the app can wait for the first notice in between.
