# 32-05: where it stands

Branch gsd/v3.0-32-04, from 4f8e7e4c (also in `gsd-plan-head-before-32-05` of the git folder).

- Task 1 (the status, without iCloud, another account): done.
- Task 2 (no room, refused records): done. `room.go` decides what goes; a connection that is in iCloud can lose its place to a turn-on ID or a deletion.
- Task 3 (Remove from iCloud): done.
- Row 2, "Blocked by management": not built. `fact=managed-read` is PARTIAL, so row 6 names an organization instead (UI-SPEC, "If it fails").
- Open: the full vitest and the frontend build on the last code commit (32-05-SUMMARY.md, Results).

## How it is built

- `Engine.Status()` is the one place that picks the case; `lib/syncCopy.ts` is the one place with words. App.tsx reads the state (start, focus, `icloud:changed`, opening Settings) and hands it to Settings.
- `Engine.look` is the comparison of the account, called before and after the read in `Pass`. macOS's notice "account changed" turns sync off even if the identity still compares equal, unless this Mac's own account was away in this launch, is the first one, or sync was only just turned on.
- `Engine.FirstAccount` takes the first identity after turning on without one. A pass never does that by itself, so the app can wait for the first notice in between.
