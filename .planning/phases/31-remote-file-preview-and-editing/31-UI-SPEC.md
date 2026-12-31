---
phase: "31"
slug: "remote-file-preview-and-editing"
status: approved
shadcn_initialized: false
preset: none
created: "2026-12-29"
---

# Phase 31: UI Design Contract

> Visual and interaction contract for looking at and editing files on a server. It extends `30-UI-SPEC.md` (approved, not built yet; treated here as existing), and through it 28 and 29. Anything not said here stays as they have it.

**Sources:** `31-CONTEXT.md` (locked), `PHASE-31-FACTS.md`, ROADMAP "Phase 31", REQUIREMENTS FILE-01..07, the 28, 29 and 30 UI-SPECs, and the code (`PreviewPanel`, `ImagePreview`, `PdfPreview`, `MarkdownPreview`, `previewStore`, `previewAssembler`, `previewfile.go`, `FindBar`, `TabBar`, `SettingsSheet`, `RegenerateKeyModal`, `QuitConfirmModal`, `App.tsx`, `style.css`, `main.go`, `app.go`, `app_install.go`). AgentHub's `Editor.tsx` is CodeMirror with its own look and nothing of it is reused.

**UI surface:** three menu items, one new tab type (the editor), a second kind of row in the SFTP tab's bottom list, one Settings row, one list dialog, one question dialog used for five questions, two removal confirms, one start banner, added lines in the close, quit, update and delete-connection questions, one notification. No new token, icon library or package.

**Reading this document.** "default" marks a choice made here that the locked decisions don't cover. Placeholders as in 30: `{name}`, `{conn}`, `{server}`, `{folder}`, `{path}`, `{n}`, `{k}`, `{size}`, `{date}`, `{reason}` (30, section 11). New: `{app}` the Mac app's name as Finder shows it, control characters removed, at most 30 characters; `{time}` in the Mac's format; `{copy}` a file name on this Mac. Every counted text has a singular form. MB are decimal, as in Finder.

**Words used throughout.** An edit is **on the server** or it isn't. "Edited" means changed since the last upload. "Not uploaded" means an upload was tried and failed, or was cancelled.

---

## Changed by measurement (31-01, 2026-12-30)

These two rules win over every other line of this file and of the plans. Reasons and numbers: 31-RESULTS.md.

- **Text limit: 500,000 bytes**, not 1 MB. Larger text gets the same message and the button for the Mac app. A save from the editor still works up to 20 MB.
- **No preview for SVG from a server.** It opens in the built-in editor as text, like other text: no preview tab, no separate **Edit** in its menu, and Space does nothing on it. Markdown keeps its preview and its **Edit**. An SVG inside a Markdown preview is not drawn either.

## Design System

| Property | Value |
|----------|-------|
| Tool | none. React + plain CSS in `frontend/src/style.css` |
| Preset | not applicable |
| Component library | none (hand-written components) |
| Icon library | `@heroicons/react` 2.2.0, `24/outline`; version and every icon named here checked in `frontend/node_modules` on 2026-12-29 |
| Font | `--hub-font-ui`; editor text `--hub-font-mono` |

### Existing pieces reused (not a design-system inventory; non-exhaustive)

| Piece | Used for |
|-------|----------|
| `PreviewPanel` and its three renderers, `PreviewStore` | Remote previews. Two texts change (section 3) |
| `insertPreviewTab` rule, `.tab__remote-icon`, `.tab__host` | Place, icon and state word of an editor tab |
| `FindBar` | Find in the editor. New props: its label (now fixed to "Find in terminal") and hiding the `.*` and `[ab]` buttons |
| SFTP pane message, status line, bottom list (30) | Refusals, opening progress, files open in a Mac app |
| `.banner--warning`, `.banner--info`, `.banner__action`, `.banner-stack` | Editor problems, the lost link included; edits found at start |
| `RegenerateKeyModal` | Discard confirm, Remove Copies confirm, close SFTP tab |
| `QuitConfirmModal`, 30's native update alert, Delete Connection confirm | Added lines only |
| `Row` in Settings, `.button--secondary`, `useDialogFocus` | Settings choice, dialogs |

New components: `RemoteEditor` (bar, banner, text area), `EditQuestionDialog` (title, text, two or three buttons), `KeptEditsDialog`. New CSS classes start with `editor-` or `edits-`.

| Icon | Meaning |
|------|---------|
| `PencilSquareIcon` | Editor tab; a file open in a Mac app, in the bottom list |
| `PhotoIcon`, `DocumentIcon`, `DocumentTextIcon` | Preview tabs, unchanged |
| `ExclamationTriangleIcon`, `InformationCircleIcon`, `XMarkIcon` | Banners, dismiss and cancel |

### Why a plain text area, and no package

The editor is a native `<textarea>`. It brings undo, selection, dictation, right-click menu and VoiceOver from macOS, and the Edit menu already works with it.

| Need | How it is met |
|------|---------------|
| Line endings, BOM | Go keeps them, not the page (section 4) |
| Find | Portty's `FindBar`. A text area can't mark a match while the find field has the focus, so a copy of the text lies behind the transparent text area with only the current match marked. It exists only while Find is open |
| Undo | macOS's own, with facts 1 and 2 at the end |
| Size | up to 1 MB (default) |
| Colours, line numbers | Not possible, and not wanted (locked: no colours) |

**If facts 1 to 4 fail:** CodeMirror 6, exactly `@codemirror/state`, `view`, `commands` and `search`, no language packs. That is a download and **needs the owner's OK**. The contract below stays the same with it.

---

## Spacing, type and color

**Spacing:** inherited: 4, 8, 12, 16, 24. Exceptions: none.

| Built size | Value |
|------------|-------|
| Editor bar | 36px, padding 4px 16px, 28px button, 12px gaps |
| Editor text | padding 12px 16px, 28px free space under the last line |
| Rows in the bottom list | 28px, as in 30 |
| Entry in the kept-edits dialog | 12px padding above and below, 1px separator, 8px above its buttons |

**Type:** the 4 sizes and 2 weights of 30.

| Role | Size / weight / line | Used for |
|------|----------------------|----------|
| Label | 11 / 600 / 14 | Bottom list header |
| Caption | 12 / 400 / 16 | Path and state in the editor bar, banners, captions |
| Body | 13 / 400 / 18 (600 for titles) | Editor text (mono), names, buttons, dialogs |
| State heading | 17 / 600 / 22 | Messages in preview tabs (existing) |

**Color:** existing tokens only; light and dark follow the system live.

| Role | Token | Usage |
|------|-------|-------|
| Dominant (60%) | `--color-window` | Editor text, dialogs, previews |
| Secondary (30%) | `--color-toolbar`, `--color-sidebar` | Editor bar, bottom list |
| Accent (10%) | `--color-accent`, `--color-selection-fill` | Only the list below |
| Destructive | `--color-destructive` | **Discard Edit**, **Remove Copies**, and **Close Tab** when edits would be lost (section 9) |

Accent is reserved for: **Save** in the editor bar, the primary button of a dialog, progress bars, the focus ring. Text selection keeps the system's color. The current find match: `--color-selection-inactive` with a 1px `--color-accent` outline, so it doesn't depend on color. State is always words. No new motion.

Focal points: in the editor, the text, then **Save**; in a question, the button with the focus.

---

## 1. Opening a file

Only files in the right pane. In the left pane a double-click still only selects a file (editing local files is out of scope).

### By kind

The content decides, not the name; only SVG and Markdown also need their extension (`previewfile.MIME`, unchanged).

| File | Double-click, **Open**, ⌘O, ⌘↓ | **Open in {app}** |
|------|--------------------------------|-------------------|
| PNG, JPEG, GIF, WebP, SVG; PDF; Markdown (`.md`, `.markdown`); up to 20 MB | Preview tab | SVG and Markdown yes; pictures and PDF refused |
| Other UTF-8 text up to 1 MB, an empty file, HTML, scripts, `.command` | Built-in editor, as text | yes, up to 20 MB |
| UTF-8 text over 1 MB, other text encodings, mixed line endings, one very long line | Refused, with a button for the Mac app | yes, up to 20 MB |
| Anything else (contains a zero byte) | Refused | Refused |
| App bundle | It is a folder: it opens as one | Not in a folder's menu |
| Link to a file | As its target. The tab shows the link's name; a save changes the target and keeps the link | same |

- Nothing is ever opened by its type. Portty reads the bytes itself, or starts `{app}` by name.
- An SVG or `.md` file that isn't valid as one opens as text when it is UTF-8 text.
- A file that is already open goes to its tab, also from a second SFTP tab of the same server. **Open in {app}** for a file already open there opens the same copy again and downloads nothing.
- Several files selected: **Open** does nothing (default: one at a time).

### While it loads

- Portty reads the first bytes, decides or refuses, then reads the rest. No tab opens before the file is complete and its kind is known (default), so there is never a tab of the wrong kind.
- After 300 ms the right pane's status line says **Opening “{name}”, {size} of {size}** with an X, named **Cancel Opening**. Esc in the list does the same. Opening another file replaces the one still loading.
- The new tab becomes active if the SFTP tab is still the visible one; otherwise it opens in the background.
- Portty stops at the limit, whatever size the server claims.

### Refused: pane message in the right pane

Nothing else happens; the file stays selected.

| Case | Text | Button |
|------|------|--------|
| No access, link lost, disk error | **Couldn't open “{name}”: {reason}.** | |
| The window's protection against foreign pages is missing | **Couldn't open “{name}”: Portty's window isn't protected. Restart Portty.** | |
| Over 20 MB | **“{name}” is {size}. Portty opens files up to 20 MB. Download it instead.** | |
| Text over 1 MB | **“{name}” is {size}, too large for Portty's editor.** | **Open in {app}** |
| Text, but not UTF-8 | **“{name}” isn't UTF-8 text, so Portty's editor could damage it.** | **Open in {app}** |
| Mixed line endings (more than one kind, or old Mac ones) | **“{name}” mixes kinds of line endings, and Portty's editor would change them.** | **Open in {app}** |
| A line over 100,000 characters | **“{name}” has a line too long for Portty's editor.** | **Open in {app}** |
| Not previewable, not text | **“{name}” isn't a picture, PDF or text file. Download it to open it on this Mac.** | |
| Picture over 100 million pixels (default) | **“{name}” has too many pixels to preview. Download it instead.** | |
| Pipe, socket, device | **“{name}” isn't a regular file, so Portty can't open it.** | |

---

## 2. Menu and keys

In the slot 30 reserved, before the first separator:

| Row | Items |
|-----|-------|
| File named as SVG or Markdown | **Open** (hint ⌘O) · **Edit** · **Open in {app}** (hint ⌘E) |
| File named as another picture or PDF | **Open** |
| Any other file, link to a file | **Open** · **Open in {app}** |
| Folder, several items, left pane | as in 30 |

- **Edit** opens the built-in editor. It exists only where **Open** means preview.
- `{app}` is always the real name, for example **Open in TextEdit**. No default app and none chosen: **Open in Mac Editor**, which gives section 5's message.
- Not connected: `aria-disabled`, as in 30.

| Key | Where | Does |
|-----|-------|------|
| ⌘O, ⌘↓ | file list | Opens the one selected file |
| Space | file list | The same for pictures, PDF, SVG and Markdown by name; otherwise nothing. Within a type-ahead it stays a space (default) |
| ⌘E | file list | Open in {app} |
| ⌘S | editor | Save |
| ⌘F | editor | Find; again: selects the find field |
| ⌘G, ⇧⌘G | editor, find field | Next, previous match |
| Return, ⇧Return | find field | Next, previous match; the focus stays in the field |
| Esc | editor, find field | Closes Find. Nothing else |
| Tab | editor text | A tab character. ⇧Tab leaves the text to **Save** |
| ⌘Z, ⇧⌘Z, ⌘X, ⌘C, ⌘V, ⌘A | editor text | The Edit menu's, unchanged |

Return still renames in a list. ⌘Y, which 30 reserved, stays unused (default). No new menu-bar item. ⌘S and ⌘F act only in the visible editor; the terminal's own ⌘F must not hear them.

---

## 3. Preview tabs

As today: right after the owner tab, `{name}`, type icon, tooltip, accessible name **{name}, preview from {conn}**, 10 tabs and 100 MiB at most, the oldest unseen one closes first. Pictures, PDF and Markdown look and behave as they do now; Markdown keeps placeholders instead of pictures.

| Topic | Contract |
|-------|----------|
| Loading | In the status line (section 1). The tab's own receiving view isn't used |
| Refresh | Opening the file again puts the new content in the same tab and goes to it (default: no refresh button). A preview never changes by itself, also not after a save |
| Refresh fails | The old content stays; the pane message says why |
| Link lost, SFTP tab closed | The preview stays. It is a finished copy and needs no server |
| Can't be drawn | Existing: **Couldn't Show File** · **{name} may be damaged, or its format isn't supported.** |
| Too large, incomplete | Not reached for server files. If it ever is, **Download it instead.** and **Open it again from the SFTP tab.** replace the words about `portty open` |
| Closing | Never asks. The focus returns to the SFTP tab |

Names use 30's escaped form, not the one that drops characters. Previews go only through the existing sanitizer; no remote text is ever written as HTML elsewhere.

---

## 4. The built-in editor

```
+-------------------------------------------------------------------+
| /etc/nginx/nginx.conf on deploy@shop           Edited     [ Save ] |  bar
| (!) Not uploaded: the disk is full. Your edit…    [Upload Again] |  only when needed
| server {                                      [ Find  3 of 12  x ] |
|     listen 80;                                                    |
+-------------------------------------------------------------------+
```

### Tab

| Part | Contract |
|------|----------|
| Place, icon | After its SFTP tab and that tab's previews and editors; `PencilSquareIcon` |
| Name | `{name}`, then the state word in `.tab__host` |
| Tooltip | **{name}, {path} on {server}** |
| Accessible name | **{name}, editing on {conn}**, plus **, {state word}** |
| Menu | **Close Tab** only |

### States

| State | Bar | Tab | Save |
|-------|-----|-----|------|
| As on the server | nothing | nothing | `aria-disabled` |
| Changed | **Edited** | ` · edited` | on |
| Uploading | **Uploading…** | ` · uploading` | `aria-disabled`; ⌘S meanwhile saves once more afterwards |
| Uploaded | **Saved on the server at {time}**, until the next change | nothing | `aria-disabled` |
| Question open, or waiting for its tab | **Waiting for your answer** | ` · waiting` | `aria-disabled` |
| Failed, cancelled, no longer allowed to write, or saved while the link is down | **Not uploaded**, with the banner of section 7 | ` · not uploaded` | on |
| Server doesn't allow writing when the file opens | **Read-only** | nothing | not shown |

If several apply, the tab shows waiting, then not uploaded, then uploading, then edited. Undoing back to the uploaded text removes **Edited**. Typing goes on during an upload; what is typed then is **Edited** again.

### Text

| Topic | Contract |
|-------|----------|
| Start | Focus in the text, cursor and view at the top |
| Wrapping | Long lines wrap at the window's edge (default); nothing is inserted |
| Typing | No spelling, no auto-correction, no smart quotes or dashes, no automatic capitals or full stops, no indenting |
| Line endings | All LF or all CRLF: kept, new lines get the same. Other files don't open here (section 1) |
| End of file | No final newline is added or removed, and no message is shown |
| UTF-8 mark (BOM) | Kept, not shown |
| Check at opening | Go turns the text back into bytes and compares. Any difference is refused with the "could damage it" message |
| After switching tabs | Text, cursor, scroll position, selection and undo are as they were |
| Growing over 1 MB | Saving still works up to 20 MB. Above that: **Not uploaded: the file is now larger than 20 MB** |

### Find

Field, **{i} of {n}**, previous, next, **Aa**, close. Capitals are ignored until **Aa** is on. Typing counts and shows the first match from the cursor on; **0 of 0** as today. The find field keeps the focus, so Return never changes the text. Closing selects the current match in the text and puts the focus there. No replace (default). Accessible name **Find in {name}**.

### Read-only

When a file opens, Portty asks the server whether it may be written to, without changing it. If not, the text can be read, selected and searched but not changed. Info banner with Dismiss: **The server doesn't let you change this file, so it's open for reading only.** Portty never replaces such a file, not even where the folder would allow it (default: no "save anyway"). Whoever owns the file can use **Permissions…** and open it again.

The same is asked again before every upload. If the answer is now no, nothing is written: **Not uploaded**, with 30's reason **you don't have permission**. The text stays editable. If the file is gone, section 6 asks instead.

### VoiceOver

The text is a text area named **{name}, {path} on {server}**. When it is read-only, **, read-only** follows in the name: macOS doesn't announce it (seen in M-285, changed 2026-12-30 after the review). The state in the bar is `role="status"`: **Saved on the server** and **Not uploaded** are read, **Edited** and **Uploading…** aren't. Banners are `role="status"` and never take the focus.

---

## 5. Opening in the Mac app

### The row in the bottom list

Files open in a Mac app are rows at the top of 30's bottom list, above the transfers. `PencilSquareIcon` (accessible text **Open in {app}**), name with the path in `title`, state, buttons. One row per edit, each with its own state; when a file has two, each name's `title` adds **, edited {date}**.

| State | Text | Bar | Buttons |
|-------|------|-----|---------|
| Getting the file | **Opening in {app}, {size} of {size}** | filling | X, **Cancel {name}** |
| Open, nothing saved yet | **Open in {app}** | none | **Stop Uploading** |
| A save was noticed | **Uploading…** | filling, after 300 ms | none |
| Uploaded | **Saved on the server at {time}** | none | **Stop Uploading** |
| Question | **Waiting for your answer** | none | none |
| Failed or cancelled | **Not uploaded: {reason}** (cancelled: **Not uploaded: you chose Cancel**) | none | **Upload Again**, **Details…** |
| Copy renamed, moved or deleted (2026-12-31) | **Not uploaded: its copy was renamed, moved or deleted, so later saves stay on this Mac**; `title` goes on **. Open the file again to go on.** | none | **Stop Uploading** |
| Link down, nothing unsent | **Open in {app}, not connected** | none | **Stop Uploading** |
| Kept edit (section 8) | **Edited {date}, not uploaded** | none | **Upload**, **Details…** |

- **Header:** 30's counts, **Cancel All**, **Retry Failed** and **Clear List** are about transfers only. With no transfers it reads **Editing** and **{n} files**, without a button.
- Rows of this kind leave only by **Stop Uploading**, an upload of a kept edit, or a discard; never by Clear List or a new transfer.
- Portty can't see when you close the file in `{app}`. The row stays until you end it.
- **Stop Uploading** doesn't ask; `title` **Later saves in {app} stay on this Mac**. The working copy is kept (locked); see below.
- **Details…** opens the dialog of section 8.
- **A missing copy (2026-12-31, the owner's decision "fix").** Apps can take the copy away for a moment while they save, so the row says it only after the copy was missing for ten seconds. It isn't guessed which other file it could be, and nothing of another name is uploaded. Is the copy back under its name, the row says what it said before, and saves are uploaded again. What wasn't uploaded before is said first, with its own reason and **Upload Again**. The server has all that Portty knows of such a file, so it isn't in the dialog of section 8 and doesn't count as an edit that isn't on the server; it counts as open in `{app}`. **Open in {app}** on the file makes a new copy, and the old row goes.
- A save during an upload is uploaded after it. Always the newest saved content is sent.
- The SFTP tab shows ` · waiting`, else ` · not uploaded`, while a row has that state.

### The working copy

`{app}` may have a copy open long after Portty stopped watching it, so Portty never removes one by itself, not even an unchanged one.

- Copies that are no longer watched are compared again at start, when an SFTP tab to that server opens, and when that file is opened. A changed one is a kept edit (section 8). An unchanged one isn't shown.
- Nothing is ever downloaded over a copy, and an unchanged old one is never used again: **Open in {app}** makes a new one beside it. The same copy opens again only for a file still open there, or to go on with its edit (section 8).
- Unchanged copies can add up. They go only by **Remove Copies…** in Settings, below (default).

### Portty isn't in front

A failed upload or an open question would go unseen while the user looks at `{app}`. So when Portty isn't the front app, a macOS notification appears, once per failure (default):

| Case | Title | Text |
|------|-------|------|
| Failed | **“{name}” wasn't uploaded** | **Your edit is kept on this Mac. Open Portty to upload it again.** |
| Copy missing | **“{name}” isn't uploaded any more** | **Its copy was renamed, moved or deleted, so later saves stay on this Mac. Open the file in Portty again.** |
| Question | **“{name}” needs an answer** | **It isn't uploaded yet. Open Portty to answer.** |

No path, server or reason in it. Nothing for successful uploads. A click only brings Portty to the front.

Added while building (31-08): the next notification of the same file takes the place of the one before. None for a question that ended with Cancel, or for a tab that closes.

### Can't open: pane message, no other app is used instead

| Case | Text | Button |
|------|------|--------|
| Chosen app is gone | **{app} isn't on this Mac any more. Choose another app in Settings.** | **Settings…** |
| No default app for text | **This Mac has no app for text files. Choose one in Settings.** | **Settings…** |
| App doesn't start | **Couldn't open “{name}” in {app}: {reason}.** | |
| Not text | **“{name}” isn't a text file. Download it to open it on this Mac.** | |
| `.html` or `.htm` in TextEdit, if fact 6 shows that it rewrites them | **TextEdit shows “{name}” as a web page and would rewrite it. Edit it in Portty, or choose another app in Settings.** | **Settings…** |
| Read-only on the server | **The server doesn't let you change “{name}”. Double-click opens it for reading.** (SVG and Markdown: **Choose Edit to read it as text.**) | |
| Name this Mac can't use | **This Mac can't use the name “{name}”. Rename it on the server first.** | |
| Open in the built-in editor with changes | **“{name}” is open in Portty with changes. Save or close it first.** | **Show** |
| Has an edit from the built-in editor, without a tab | **“{name}” has an edit from Portty's editor that isn't uploaded. Upload or discard it first.** | **Show** |

Without changes the built-in tab closes and the file opens in `{app}`. An upload or a question still open counts as changes. An edit is never carried from one editor to the other.

The other way round, opening a file in the built-in editor while it is open in the Mac app, or has an edit from there, gives a pane message with the button **Show**. A preview of it opens as usual.

**Show** goes to what has the edit: its editor tab; for an edit that waits to be uploaded or discarded, the dialog of section 8, which lists it whatever tab or connection it came from; else the SFTP tab with its row.

| Row shows | Text |
|-----------|------|
| **Stop Uploading**, also of a missing copy | **“{name}” is open in {app}. Choose Stop Uploading in its row first.** |
| Opening, Uploading | **Portty is still working on “{name}” for {app}. Try again in a moment.** |
| Waiting for your answer | **Answer the question about “{name}” first.** |
| Not uploaded, or kept edit | **“{name}” has an edit from {app} that isn't uploaded. Upload or discard it first.** |

### Settings

General, after **Terminal Font**, one `Row`:

| Part | Copy |
|------|------|
| Label | **App for server files** |
| Description | **“Open in” in an SFTP tab uses this app. Each save there uploads the file. Some apps save by themselves while you type, so unfinished changes are uploaded too.** |
| Value | **{app} (Mac's default)**, or **{app}**, or **{app} (not found)**, or **None** |
| Buttons | **Choose…** (Mac's file panel, Applications folder); **Use Default** only when another app is chosen |
| Old copies, only when there are some | Second line **{n} unchanged copies of server files, {size}, are on this Mac.** and button **Remove Copies…** |

Refused, in `.settings-sheet__error`: **{app} can't edit text files. Choose a text editor.** (also for terminals, which could run the file) · **Couldn't save the choice: {reason}.** Files already open stay with the app they were opened in.

**Remove Copies…:** `RegenerateKeyModal`, destructive. **Remove {n} unchanged copies?** · **Edits that aren't on the server stay. If a copy is still open in an app, close it there first, or later saves to it are lost.** · **Cancel** (focused), **Remove Copies** (**Removing…**). It covers only copies that aren't watched, and compares each once more right before removing it.

Added while building (31-08): for one copy **1 unchanged copy of server files, {size}, is on this Mac.** and **Remove 1 unchanged copy?** · **Couldn't remove all copies: {reason}.** below the group, with what is left counted anew; one that changed in the meantime is no failure and is listed as an edit. An old copy that is missing isn't counted and isn't an edit: the app may be saving it. One with another file beside it isn't counted and stays: **Save As** in an app offers that folder, so the file can be the user's own. After **Open My Edit** the row of a copy says **Not uploaded: you haven't uploaded it yet**. **Upload** of an edit whose copy can't be read leaves its entry with **Portty can't read this copy: {reason}.**

---

## 6. Questions before anything is overwritten

`EditQuestionDialog`: `.dialog`, `useDialogFocus`, one at a time. Esc is **Cancel**. In all four questions here **Cancel has the focus and the primary look**, and the other buttons are secondary, so Return never overwrites or discards. A question opens only while the editor tab, or for a Mac app the SFTP tab, is active; until then ` · waiting`.

### Changed on the server

Before each upload, after the write check of section 4, Portty reads the file again and compares the content, not the date. No question if the server has what Portty last opened or uploaded there. If it has exactly your current version, that counts as uploaded. If it has exactly what Portty last sent, but you changed the file since, that is only the new baseline: no question, and your current version is uploaded. If the file can't be read: **Not uploaded: {reason}**.

- Title **“{name}” changed on the server**
- **It was changed there after you opened it. Your edit is safe on this Mac.** Captions **On the server: {size}, modified {date}** and **Yours: {size}, edited {date}**. Then **Get Server's Version opens what is there now and puts yours in your Downloads folder.**
- **Cancel** · **Get Server's Version** · **Overwrite**
- If the server's version can't open where yours is open, the question has only **Cancel** and **Overwrite**, and its last sentence is **Portty can't open the server's version here: {why}. Download it to look at it.** `{why}`: **it's too large**, **it isn't text**, **it isn't UTF-8 text**, **it mixes line endings**, **it has a very long line**.

| Answer | Result |
|--------|--------|
| **Cancel** | Nothing is written. State Not uploaded; the next save asks again |
| **Get Server's Version** | Portty reads the server's version, saves yours in Downloads as `{copy}` (`nginx (your version).conf`, with a number if taken; marked "from the internet", no execute permission), then opens the server's. Built-in: in the same tab, with a new undo history. **Your version is in Downloads as “{copy}”.** Mac app: as a new copy; Portty never changes a file under an open editor. The message goes on **The server's version is now open in {app}. Close the older window: saves there no longer reach the server.** The older copy is kept, and is listed as an edit if it changes |
| It can't be read | **Couldn't get the server's version: {reason}. Your version is unchanged.** The question stays; if the link is lost it closes, and the edit is Not uploaded |
| The copy fails | **Couldn't put your version in Downloads: {reason}. Nothing was changed.** The question stays |
| `{app}` doesn't open it | Section 5's message. Then, since the user's version is there by now: **Your version is also in Downloads, as “{copy}”.** The edit stays as it was, Not uploaded |
| **Overwrite** | Uploads. If the file changed yet again meanwhile, Portty asks again |

### Gone from the server

- Title **“{name}” is no longer on the server**
- **It was deleted, renamed or moved after you opened it. Your edit is safe on this Mac.**
- **Cancel** · **Create It Again**. If the name exists again by then, the question above comes instead. Folder gone too: no question, **Not uploaded: the folder “{folder}” is no longer there**.

### Can't be swapped

- Title **Write into “{name}”?**
- First line, by cause: **The file belongs to another user or group, and a new file would belong to you.** / **You can't add files to “{folder}”, so Portty can't put a new file in place.** / **This server can't swap a file in one step.** (default: the third cause uses this question too, instead of 30's brief gap)
- Then **Portty can write into the existing file instead. If the connection drops while it writes, the file on the server stays cut short until you save again. Your edit stays on this Mac.** Then **Portty asks this once, until you close the file.**
- **Cancel** · **Write into File**

### Closing an editor tab with changes

Tab button, menu or ⌘W.

- Title **Save your changes to “{name}”?**

| State | Text | Buttons |
|-------|------|---------|
| Edited, connected | **Save uploads them to {server}. If you don't save, they are deleted.** | **Cancel** · **Don't Save** · **Save** |
| Not uploaded, or link down | **They aren't uploaded yet. Portty can keep them on this Mac so you can upload them later. If you don't save, they are deleted.** | **Cancel** · **Don't Save** · **Keep for Later** |
| Waiting for your answer | **Portty needs an answer before it can upload them.** Then as above from **Portty can keep** | the same |
| Uploading | **The upload isn't finished. It goes on if you close the tab, and Portty keeps your changes on this Mac until it's done.** | **Cancel** · **Keep for Later** |

If the server's file may be cut short, each of these texts adds **The file on the server may be cut short.**

The question keeps its text and buttons while it is open, so none moves under the pointer. If the upload is confirmed meanwhile, the tab closes. If the edit's state is another one when **Don't Save** is pressed, nothing is deleted and the question comes anew (31-05).

**When this Mac can't keep the newest text** (a full disk), closing an editor by itself still asks, instead of refusing to close (decided 2026-12-30, 31-06 Task 3). Title as above. Text **Your newest changes can't be kept on this Mac: {reason}. They are lost if you go on.**, and the sentence about a cut file where it applies. Buttons **Cancel** (focused, primary, Esc) · **Don't Save**. No **Save** and no **Keep for Later**: neither could keep its promise. **Don't Save** closes the tab and deletes the edit; if the newest text could be kept meanwhile, or the reason is another one, nothing is deleted and the question comes anew.

**Save** closes the tab once the upload is confirmed; if it fails or needs an answer the tab stays. After **Keep for Later** a running upload ends normally; once it is confirmed and nothing newer was typed, nothing is kept. Until then the edit has a row in the SFTP tab's bottom list, its icon named **Edit of {name}**, with section 5's **Uploading…**, **Waiting for your answer** or **Not uploaded** states and buttons, and its question opens there. Get Server's Version then opens an editor tab. If newer text is left after the upload, the row becomes section 5's **Kept edit** row.

---

## 7. Failed uploads and a lost link

The edit is always on this Mac first. The server's file stays whole, except when writing into it stops partway.

**Editor banner** (`.banner--warning`, no dismiss; it goes with the next successful upload):

| Case | Text | Button |
|------|------|--------|
| Upload failed | **Not uploaded: {reason}. Your edit is kept on this Mac.** | **Upload Again** |
| Stopped while writing into the file | **Not uploaded: {reason}. The file on the server is cut short until you upload again. Your edit is kept on this Mac.** | **Upload Again** |
| The connection was changed to another server | **Not uploaded: this connection leads to another server now. Your edit is kept on this Mac.** | **Upload Again** |
| Link lost | **SSH connection lost. You can go on editing. Saves are uploaded after you reconnect.** | **Reconnect** |
| Can't reconnect (connection deleted) | **SSH connection lost, and this tab can't reconnect. Close it to keep your changes for later.** Without changes only the first half | |
| Reconnect found another server key, or failed in the SFTP tab | **Couldn't reconnect. The SFTP tab says why.** | **Reconnect** |
| Safety copy fails | **Portty can't keep a safety copy on this Mac: {reason}. Your newest text is only in this window, so copy it somewhere safe.** | |

- While the link is down, a failed upload keeps its banner without **Upload Again**, which could only fail once more; the link's banner stands below it (31-05). A file that is only read says **SSH connection lost.** alone.
- **Reconnect** is the SFTP tab's: one link for the SFTP tab and its editors. Sign-in questions may open over the editor. The banner shows **Connecting to {server}…** and **Couldn't reconnect: {reason}.** as in 30.
- After **Reconnect**, everything saved while the link was down is uploaded by itself, after the changed-on-server check (default). You already pressed save. Transfers still wait for **Retry Failed**.
- After a write that stopped partway, the changed-on-server question is skipped only if the server's content is exactly the beginning of what Portty was writing. Anything else is asked about.
- Mac app rows: **Not uploaded: the connection was lost**, then the same.
- An edit belongs to the server it came from. If its connection leads to another one now, Portty neither reads nor writes there, also for kept edits and Mac app rows. **Save a Copy…** and **Discard…** in section 8 remain, and **Upload Again** works once the connection leads back.
- No automatic retry for other failures.

**Safety copy:** what is typed in the built-in editor is kept on this Mac within a second of the last key, and every 2 seconds while typing goes on (5 until 2026-12-31), in texts of any size. On a slow disk one copy waits for the one before it, never several. Before a tab closes, Portty quits or an update installs, it is written once more and Portty waits for the result. Nothing is shown for it.

---

## 8. Edits that aren't on the server

After a crash, quit, update, logout, a closed SFTP tab or **Keep for Later**, one list for both editors.

### Where they show

| Place | What |
|-------|------|
| At start, `.banner-stack`, also without any tab | Info banner **“{name}” has an edit that isn't on the server.** / **{n} files have edits that aren't on the server.** [**Show…**], Dismiss until the next start |
| SFTP tab of that server | A row in the bottom list (section 5) as soon as the tab opens |
| Opening that file | The question below |

Finding them needs no connection; Portty never signs in or uploads by itself after a start. A built-in editor's copy without changes is removed without a word; a Mac app's never is (section 5).

### The dialog

Title **Edits Not on the Server**. Text **They stay on this Mac until you upload or discard them.** One entry each, newest first, scrolling:

- `{name}`, caption **{path} on {server}, edited {date}**. When it applies: **The file on the server may be cut short.** · **Its connection was deleted.** · **Portty can't read this copy: {reason}.** (then **Upload** and **Save a Copy…** are `aria-disabled`; tried again each time the dialog opens)
- Buttons **Upload** · **Save a Copy…** · **Discard…**
- Below the list **Close** (focused). When the last entry goes, the dialog closes.

| Button | Does |
|--------|------|
| **Upload** | Closes the dialog and goes to the server's SFTP tab, or opens one and signs in as usual. The row shows the upload; section 6 asks where needed. After success the row goes, and the copy too unless it was made for a Mac app. Not shown when the connection was deleted |
| **Save a Copy…** | Mac's save panel. The file is marked "from the internet" and has no execute permission. The entry stays. **Saved as “{copy}”.** / **Couldn't save the copy: {reason}.** |
| **Discard…** | `RegenerateKeyModal`, destructive. **Discard your edit of “{name}”?** · **Your changes from {date} are deleted from this Mac. The file on the server stays as it is. This can't be undone.** Made for a Mac app: **If it's still open in {app}, close it there without saving.** When it applies: **The file on the server may be cut short.** · **Cancel** (focused), **Discard Edit** (**Discarding…**) |

An edit open in a built-in tab isn't listed; the tab shows it.

Added while building (31-06): an edit that can't be read may have no name, and is then called **Unknown file**. The banner and the header **Editing** count files, not edits. While one is being uploaded, its **Upload** and **Discard…** are `aria-disabled`. **Couldn't discard the edit: {reason}.** in the question, which stays. A row whose copy can't be read says **Portty can't read this copy: {reason}** and has only **Details…**. If the edit is gone when **Open My Edit** is pressed, the pane says **Couldn't open “{name}”: the edit is no longer on this Mac.**

Added while checking (31-09): **Discard Edit** deletes nothing that the user saved beside the copy, where an app's Save As leads. It goes to Downloads first, and the dialog says so in its message place: **“{name}” was beside your edit and is in Downloads now.** or **{n} other items were beside your edit and are in Downloads now.** After the last entry the dialog then stays, with only that message and **Close**. If something can't be moved, nothing is deleted, and the question says **Couldn't discard the edit: {reason}.** Items that begin with a dot or end in "~" are the editors' own and go with the edit. Changed on 2026-12-31: without the copy they can be the copy itself under another name, so then they go to Downloads too, and so does what lies one folder further up. **Remove Copies…** leaves an edit with any such item alone.

### Opening a file that has one

Asked when the edit comes from the editor that would open the file; for one from the other editor section 5's message comes instead. For SVG and Markdown that is only **Edit** and **Open in {app}**: the preview opens and shows the server's version.

- Title **“{name}” has an edit that isn't on the server**
- **It was kept on this Mac on {date}. Open it to go on where you stopped. To start from the server's version, discard the edit first.**
- **Cancel** · **Open My Edit** (primary, focused: it changes nothing). It opens as **Edited**, or in the Mac app as the same copy, with a **Not uploaded** row.
- Several edits of one file, or a copy that can't be read: the text is **There are {n} edits. Upload or discard them until one is left.** or **Portty can't read the copy kept on this Mac: {reason}.** Buttons **Cancel** (focused) · **Show…**, which opens the dialog.

---

## 9. Closing the SFTP tab, quitting, updating, logging out

Texts join 30's questions; there is never a second dialog. With nothing edited and nothing open in a Mac app, nobody asks: editor tabs without changes just close with their SFTP tab. Preview tabs stay.

| Event | Added lines | Buttons |
|-------|-------------|---------|
| Close SFTP tab | **{n} files are open in {app}. After closing, later saves there stay on this Mac.** (different apps: **in other apps**) · **{n} files have edits that aren't on the server. They're kept on this Mac, and you can upload them later.** | **Keep Open** (focused, Esc), **Close Tab**; with unfinished transfers 30's **Cancel Transfers and Close** |
| Quit | **{n} files have edits that aren't on the server. Quit Everything keeps them on this Mac for later.** · **{n} files are open in other apps. After Quit Everything, later saves there stay on this Mac.** | Unchanged; **Keep Running** has the focus |
| Update, before the install starts | **{n} files have edits that aren't on the server. They're kept on this Mac, and you can upload them after the restart.** · **{n} files are open in other apps. After the restart, later saves there stay on this Mac.** | **Not Now** (default), **Install and Restart**; with transfers 30's button |
| Logout, restart, shutdown, SIGTERM | No question. At most the last seconds of typing are missing | |
| Delete Connection | **{n} edits for this server aren't uploaded. They stay on this Mac, but Portty can't upload them any more.** | Unchanged |

- Unsaved text, a running upload and an unanswered question all count as edits that aren't on the server. A file both open in an app and not uploaded counts in both lines.
- The safety copies are written before the question opens. If one can't be, the text says instead: **{n} edits can't be kept on this Mac: {reason}. They are lost if you go on.** **Close Tab** then has the destructive look; the quit dialog and the update's native alert look as always, and **Keep Running** and **Not Now** stay the defaults.
- Close SFTP tab, when it applies: **The file on the server may be cut short.** If the question is about several files, one line for each such file with its name in front: **“{name}”: The file on the server may be cut short.**
- While Portty is writing into a file on the server, add: **Portty is writing into “{name}” right now. If you go on, that file stays cut short until you upload again.** The quit question says instead: **Portty is writing into “{name}” right now. Quit Everything leaves that file cut short until you upload again.**
- **Quit GUI Only** hides the window: saves in Mac apps are still uploaded, and questions wait, with the notification.
- Moving Portty to Applications says nothing about edits; they are listed afterwards. A save after an install began stays on this Mac and is listed after the restart.

Added while building (31-06):

- For one file: **1 file has an edit that isn't on the server. It's kept on this Mac, and you can upload it later.** (quit: **Quit Everything keeps it on this Mac for later.**; update: **… and you can upload it after the restart.**) · **1 edit can't be kept on this Mac: {reason}. It is lost if you go on.** · **1 edit for this server isn't uploaded. It stays on this Mac, but Portty can't upload it any more.**
- An edit is in one line only: the ones that can't be kept aren't in the line about kept ones. {reason} is **it took too long** when a text isn't on the disk after a second and a half; with the counting no question waits longer than two seconds.
- Closing an SFTP tab counts its editors, and the rows it uploads or has a question or failure of. A row that is only kept loses nothing with the tab, so nobody asks for it. Quit and update count all edits.
- Several files being written into have a line each. Such a file isn't also said to be cut short.
- (31-08) For one file open in an app: **1 file is open in {app}. After closing, later saves there stay on this Mac.** Quit: **1 file is open in another app. After Quit Everything, later saves there stay on this Mac.** Update: **1 file is open in another app. After the restart, later saves there stay on this Mac.** On closing a tab that line comes before the one about edits, else after it. A file that is still opening isn't counted. Delete Connection says nothing about them: their tab stays.
- Delete Connection leaves the editors open, so a text that can't be kept isn't lost by it: **1 edit can't be kept on this Mac: {reason}.** alone.
- While an update is being installed a save says **Not uploaded: Portty is about to restart for an update.** If the install fails it goes up by itself.

---

## 10. Browser, iPhone, other Macs

Nothing. No remote preview, editor, file name, edit, state or question appears in a browser, on the iPhone, in another Mac's Portty or in `portty` on the command line, and no address answers for it. Previews of server files don't travel the way `portty open` previews do, which would reach viewers. Web mode renders none of this, the start banner included. Section 5's notification is a local one on this Mac. As in 30, someone who may watch the Mac's screen sees what is on it.

---

## Copywriting Contract

| Element | Copy |
|---------|------|
| Primary CTA | **Save** (editor); **Open in {app}** (menu); **Upload** (kept edits) |
| Empty state | An empty file is an empty text area. The kept-edits dialog never opens empty |
| Error states | Pane messages (1, 5), editor banner (7), rows (5): what happened, that the edit is kept, what to do |
| Destructive confirmations | **Discard Edit** (8), **Remove Copies** (5), **Don't Save** and **Overwrite** (6): never the default |

Sentence case for text, title case for buttons, menu items and titles, "Can't" / "Couldn't", no exclamation marks, typographic quotes around names, `…` as one character. **Cancel** and **Close** are plain dismiss labels; **Save**, **Edit** and **Upload** are the Mac's own one-word verbs, with the file named beside them.

---

## Locked defaults shown with this design

`31-CONTEXT.md` marks these "default, not asked". They hold unless the owner objects.

| Default | What you notice |
|---------|-----------------|
| A file that is neither previewable nor UTF-8 text is only selected | A message says why; other text encodings get a button for the Mac app |
| The built-in editor has find and undo, no colours | Code and config files are plain text in one color |

---

## Deliberately left out

Colours, line numbers, go to line, replace, search patterns, automatic indent, choosing an encoding or line ending, converting mixed files. New File. Comparing or merging versions. Editing local files. A refresh button in previews, previews that follow the file. Opening several files at once. Choosing an app per file or file type. "Always overwrite". Noticing changes on the server while a file is just open. Pictures inside remote Markdown. A menu-bar list of edits. Any sync wording (32).

---

## Data the UI needs (for the planner)

- Bindings take the tab and the entry ID, or an edit's ID; never a path or an app from the page.
- Opening returns the kind, or a refusal code with a size; for text also: may it be written to.
- Per edit: ID, shown name, path, connection, app or built-in, state, reason code, date, consent to in-place writing (while open). States live in Go: the quit and update questions need the counts there.
- Also per edit, on disk before the file opens or an upload starts, so it survives a restart: the **baseline** (hash of the server's content last opened or uploaded; an upload changes it only when confirmed); the hash of the copy that needs no listing (last opened, uploaded, or put in Downloads); which server it came from; and, until an upload is confirmed, what is being sent and whether it is written into the file. Writing into a file goes from front to back, or the "beginning of" check in section 7 fails.
- `PreviewPanel` is mounted only while visible. An editor must stay mounted and hidden instead, or its undo is gone. `retryInit` replaces the tab list and must not drop editor tabs.
- The close question sits where 30 puts its own: before `removeTabState` in `closeTab` and in the ⌘W handler.
- `App.tsx` derives `sessionTabId` from a preview's owner; SFTP owners and editor tabs need the same treatment. The `.banner-stack` condition must include the start banner.
- 30's write routine must check the write permission each time, and accept an expected content, the mode to keep, the resolved link target, and "write into the file".
- The page's script policy (locked: settled in this phase) must be in place before the first remote byte is shown.

---

## UI Considerations

Applicable state considerations resolved: 17 covered, 5 backstop, 1 unresolved.

| Category | Element(s) | Status | Resolution / Reason |
|----------|------------|--------|---------------------|
| empty | empty file, no edits | ✅ covered | Empty text area; no banner, row or dialog |
| loading | opening, uploading | ✅ covered | Status line with Cancel; Uploading… in bar, tab and row |
| error | file refused | ✅ covered | Section 1 table |
| error | app missing or not starting | ✅ covered | Section 5 table, no silent other app |
| error | upload failed, link lost | ✅ covered | Section 7; edit kept, Upload Again |
| error | changed, gone, can't be swapped | ✅ covered | Section 6, Cancel is the default |
| error | crash, quit, update, logout | ✅ covered | Sections 8 and 9 |
| error | write permission taken away while editing | ✅ covered | Checked before every upload; Not uploaded |
| loading | tab closed while uploading or waiting | ✅ covered | Section 6, Keep for Later |
| error | safety copy can't be written | ✅ covered | Sections 7 and 9 |
| partial | server file cut short | ✅ covered | Said in the question, banner and dialog |
| partial | deleted connection with edits; unreadable copy | ✅ covered | Save a Copy… and Discard… remain; Discard… alone |
| overflow | unchanged copies piling up | ✅ covered | Remove Copies… in Settings, never by itself |
| zero-one-many | files open in apps, kept edits | ✅ covered | One row each; singular and plural texts |
| overflow | bottom list, kept-edits dialog | ✅ covered | Both scroll |
| long-text | names, paths, app names | ✅ covered | Ellipsis with `title`; dialogs wrap; 30 characters for an app |
| long-text | very long line in a file | ✅ covered | Refused over 100,000 characters |
| populated | light and dark, 800 × 600 | 🧪 backstop | VM look in both appearances |
| populated | 1 MB in the editor: type, find, undo, tab switch | 🧪 backstop | VM, measured first |
| populated | two saves each in TextEdit, VS Code, vim | 🧪 backstop | VM rows |
| populated | hostile `.command`, bundle, SVG, Markdown, PDF | 🧪 backstop | VM rows and the security review |
| populated | VoiceOver in the editor and its questions | 🧪 backstop | VM row |
| error | picture or SVG that exhausts the web view | ⚠ unresolved | The window with its terminals might go blank; fact 7 |

---

## Registry Safety

| Registry | Blocks Used | Safety Gate |
|----------|-------------|-------------|
| none | none | not applicable: no shadcn, no third-party registry, no new package |

---

## Checker Sign-Off

- [x] Dimension 1 Copywriting
- [x] Dimension 2 Visuals
- [x] Dimension 3 Color
- [x] Dimension 4 Typography
- [x] Dimension 5 Spacing
- [x] Dimension 6 Registry Safety
- [x] Dimension 7 Inventory Provenance

**Approval:** the seven dimensions passed on 2026-12-29 (copywriting with flags, taken). Two rounds on safety: six blockers closed and confirmed; the second round's one blocker and five flags were corrected by the main session and not checked again. The owner accepted all six choices below on 2026-12-29.

---

## Choices the owner accepted (2026-12-29)

| # | Choice | My pick | What you would notice |
|---|--------|---------|------------------------|
| 1 | How much the built-in editor can do | The Mac's plain text area with Find, for text up to 1 MB. No extra package | No line numbers and no replace. Larger text files, or files with mixed line endings, get a button that opens them in your Mac editor |
| 2 | Files you aren't allowed to change | They open for reading only | No "save anyway". You change the permissions first, or use the terminal |
| 3 | Saves made while the connection was down | They upload by themselves after you press Reconnect | No extra click for edits. Interrupted uploads and downloads still wait for Retry Failed |
| 4 | An upload fails while you are in your Mac editor | A Mac notification, only for a failure or a question | You learn about it without looking at Portty. Phase 30 has no notifications, so this is new |
| 5 | Copies on your Mac | "Get Server's Version" puts your version in Downloads. Copies made for your Mac editor stay until you press Remove Copies in Settings | A file like "nginx (your version).conf" in Downloads; macOS may ask once whether Portty may use that folder. Settings shows how many old copies there are |
| 6 | Closing an editor tab with changes | Return means Cancel, not Save as in most Mac apps | Return never uploads to the server or throws an edit away; you click Save, Don't Save or Keep for Later |

## Facts to prove early

| # | Unproven | What depends on it | If it fails |
|---|----------|--------------------|-------------|
| 1 | ⌘Z in one editor tab never undoes typing in another, hidden one; macOS may keep one undo list for the whole window | Section 4 | Own undo per tab, or CodeMirror (owner's OK) |
| 2 | Undo, cursor and scroll position survive hiding the tab, a save and a tab character | Section 4 | same |
| 3 | 1 MB of wrapped text, and a line of 100,000 characters, type without a visible delay on macOS 14 and newer | Limits in section 1 | Lower limits, same messages |
| 4 | The marked copy behind the text area wraps exactly like it, with both scroll bar styles | Find | CodeMirror (owner's OK) |
| 5 | macOS inserts no curly quotes, long dashes or automatic full stops into the text area | A config file is damaged silently | Block those insertions in the page |
| 6 | How TextEdit and VS Code save, whether they save by themselves, and what they do when their file is no longer watched | Sections 5, 6 | Adjust the watching and the Settings text |
| 7 | A small picture with a huge pixel size, a nested SVG or a hostile PDF can't blank the window or lead the page elsewhere | FILE-07, section 1 | Lower pixel limit; no preview for SVG |
| 8 | A working copy without execute permission and marked "from the internet" opens in the named app without a warning, also `.command` and `.sh`, and never runs | FILE-07, section 5 | Drop the mark, keep the missing permission; review again |
| 9 | Asking the server for write access changes nothing on the file, and its answer is reliable | Read-only, section 4 | Decide from the permission bits; in doubt the file counts as read-only |
| 10 | Apps that can't edit text, and terminals, can be told apart in Settings | Section 5 | Refuse a fixed list of terminals |
