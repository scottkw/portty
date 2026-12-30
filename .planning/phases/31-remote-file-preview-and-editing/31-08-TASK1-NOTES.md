# Phase 31, plan 08: notes on Task 1 (the app for server files)

For the executor of Tasks 2 and 3 and for 31-08-SUMMARY.md. FILE-01 to FILE-07 stay open.

## Commits

`plan_head_before: f24706467f9c34b2f877ac6eb22458240109d14a` (also in `.git/gsd-plan-head-before-31-08`)

| Commit | What |
|---|---|
| 6cee7dfa | failing Go tests, with stubs |
| 0f32bde9 | failing page tests, and the bindings' page side |
| dc34d713 | Go |
| c4ee4f58 | page |
| the one with this file | TESTING.md and these notes |

## What the code gives

- `openwith_darwin.{go,m}`: `editsText(app) (id, ok)` reads `Contents/Info.plist` and nothing else, also in tests. `terminals` is the list, in one place, with the reason. The entry of `CFBundleDocumentTypes` that is most narrowly about plain text decides (plain text, then all text, then everything), so Notes, a viewer for text that edits "data", is refused as macOS refuses it.
- `app_editorapp.go`: `editorApp() (app, chosen, problem)`, `textApp()`, `appName(path)`, `isThere(app)`, `openIn(app, file)`; `defaultAppFunc` (path of the Mac's default) and `openInAppFunc` are what a test sets. `textAppFunc` is gone. Bindings `SFTPEditorApp`, `ChooseSFTPEditorApp`, `ResetSFTPEditorApp`; `EditorApp.Copies` and `Bytes` are still 0.
- **The look at the app is in `openIn`, and every file gets to an app through it** (`Tabs.OpenIn`, only called by `Tabs.launch`): first opening, opening again, Get Server's Version. Open My Edit must go through `launch` too. `sftptab.ErrAppGone` becomes the problem `app_gone`.
- `sftptab.AppName`, `sftptab.Reason` are new and exported.
- Page: `TO_SETTINGS` and `onSettings` in FilePane.tsx; `says.settings` puts the same button beside what the pane says after Get Server's Version. The row is in `SettingsSheetContent`: `changeEditorApp(ask)` takes any binding that answers with an `SFTPEditorAppInfo`.

## Differences from the plan

| What | Why |
|---|---|
| Endings and old type codes count when an app names no kinds | VS Code and Zed say what they edit only that way |
| A terminal is also refused by what follows its bundle ID after a dot or a hyphen | Warp's is `dev.warp.Warp-Stable`. Warp does claim to edit plain text, so the list is needed |
| The menu names a chosen app that is gone | UI-SPEC section 2: always the real name; the click then says that it is gone |
| An app that edits text no more counts as gone | the third state would need a text of its own |
| The page's message goes when its **Settings…** is pressed, except after Get Server's Version | that one names the copy in Downloads |

## Not checked

The real panel (whether a bundle can be picked with the filter `*.app`), the look of the row, a real app. All of it is M-284.
