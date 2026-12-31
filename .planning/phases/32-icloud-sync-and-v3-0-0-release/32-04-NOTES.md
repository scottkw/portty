# 32-04: where it stands

Branch gsd/v3.0-32-04, from d8dd0415 (also in `gsd-plan-head-before-32-04` of the git folder).

- Task 1 (switch, engine, bridge, page): done.
- Task 2 (which record wins, what is refused): done. `change` got no way to pass an error out: `Merge` has none to pass, and `SetOffer` shows how a caller keeps one in a variable.
- Task 3 (offline, late, any order): done. The random test found nothing to repair in seeds 1 to 500 and in six more blocks of 500.
- Left: the full runs at a load under 8 (Go with -race but internal/desktop, frontend, build, gates), then the summary.
