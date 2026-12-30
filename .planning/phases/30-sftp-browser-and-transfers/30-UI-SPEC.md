---
phase: "30"
slug: "sftp-browser-and-transfers"
status: approved
shadcn_initialized: false
preset: none
created: "2026-12-29"
---

# Phase 30: UI Design Contract

> Visual and interaction contract for the SFTP browser and its transfers. It extends `28-UI-SPEC.md` and `29-UI-SPEC.md`; anything not said here stays as they have it.

**Sources:** `30-CONTEXT.md` (locked), `PHASE-30-FACTS.md`, ROADMAP "Phase 30", REQUIREMENTS CONN-02, SSHT-05, SFTP-01..13, `PITFALLS.md` 9 to 11, both earlier UI-SPECs, and the code (`ConnectionsGroup`, `TabBar`, `ContextMenu`, `RegenerateKeyModal`, `QuitConfirmModal`, `SaveSignInBanner`, `SessionEndedBanner`, `UpdateBanner`, `PreviewPanel`, `App.tsx`, `signInCopy.ts`, `style.css`, `main.go`, `app_update.go`, `app_install.go`, `internal/sshconn`). The list, sort and name field start from AgentHub's file browser; its look does not carry over.

**UI surface:** one menu item, one tab type with two panes and a transfer list, seven dialogs, two existing banners with a new use, one line in two existing confirms, one native alert. No new token, package or icon library.

**Reading this document.** "default" marks a choice made here that the locked decisions don't cover. Placeholders: `{name}` item name; `{conn}` connection name; `{server}` `user@host`, or the host, or the config alias; `{folder}` a folder's own name; `{path}` full path; `{n}`, `{k}` counts; `{size}`; `{part}` the real name of Portty's unfinished copy (section 9); `{reason}` see section 11. Every counted text has a singular form: "1 item", "1 transfer isn't finished".

---

## Design System

| Property | Value |
|----------|-------|
| Tool | none. React + plain CSS in `frontend/src/style.css` |
| Preset | not applicable |
| Component library | none (hand-written components) |
| Icon library | `@heroicons/react` 2.2.0, `24/outline`; version and every icon below checked in `frontend/node_modules` on 2026-12-29 |
| Font | `--hub-font-ui`; ssh's own text and fingerprints use `--hub-font-mono` |

### Existing pieces reused (not a design-system inventory; non-exhaustive)

| Piece | Used for |
|-------|----------|
| `ContextMenu` with its `hint` field, `isMenuKey` | All menus; the hint shows the shortcut |
| `.tab__remote-icon`, `.tab__host`, `.tab__progress` | Tab icon, "waiting" mark, total progress |
| `.tab-bar__icon-button` | Up, New Folder, Refresh |
| `.settings-input`, `.settings-check` | Path field, name field, dialog fields, checkboxes |
| `.button*`, `.dialog*`, `useDialogFocus` | Buttons and dialogs |
| `RegenerateKeyModal` | Delete confirm and close-tab confirm. It needs one new prop, a disabled confirm button while counting. Both labels are always given (its own defaults speak of share links), with **Deleting…** and **Closing…** as busy words; the body is one paragraph, lines broken with `<br>`, because the component wraps it in `<p>` |
| `.banner*`, `SessionEndedBanner` kinds `ssh-lost`, `ssh-gone` | Pane message; lost link, placed over the list. "Connecting" and "Couldn't reconnect" (section 9) are the same `.banner--info` strip with other words |
| `SaveSignInBanner`, `signInCopy.ts` | The save question, unchanged words |
| `.empty-state*` | Connecting, empty and failed states of a pane |
| `.preview-receiving__bar` | Progress bar in a transfer row |
| `formatSize` in `PreviewPanel.tsx` | Sizes; move it to `lib/` and add bytes and GB. Decimal units as in Finder, so AgentHub's 1024-based `humanSize` is not copied |

New components: `SftpTab`, `FilePane` (mounted twice), `TransferList`, `ConflictDialog`, `PermissionsDialog`, `SftpSignInDialog`, `MoveDialog`, `TransferDetailsDialog`. New CSS classes start with `sftp-`.

| Icon | Meaning |
|------|---------|
| `FolderIcon` | SFTP tab, folder row |
| `DocumentIcon` | File row, and anything that isn't a file, folder or link |
| `LinkIcon` | Link row |
| `ComputerDesktopIcon`, `ServerIcon` | Pane titles, as in the sidebar |
| `ArrowUpIcon`, `FolderPlusIcon`, `ArrowPathIcon` | Up, New Folder, Refresh |
| `ArrowUpTrayIcon`, `ArrowDownTrayIcon`, `TrashIcon` | Upload, download and delete rows in the transfer list |
| `ChevronUpIcon`, `ChevronDownIcon`, `XMarkIcon` | Sort direction; cancel and clear |

---

## Spacing, type and color

**Spacing:** inherited: 4, 8, 12, 16, 24 (all multiples of 4). Exceptions: none.

| Built size | Value |
|------------|-------|
| File rows, transfer rows, transfer header | 28px |
| Pane title row, path bar | 36px each (28px control, 4px above and below) |
| Column header, status line | 24px |
| Row padding, icon-to-name gap | 8px, 8px; row radius 6px, 4px from the pane's edges |
| Row and title icons | 16px |
| Line between the panes | 1px |

**Type:** 4 sizes, 2 weights, all existing.

| Role | Size / weight / line | Used for |
|------|----------------------|----------|
| Label | 11 / 600 / 14 | Column headers, pane titles, field labels |
| Caption | 12 / 400 / 16 | Size, Modified, Permissions, status line, transfer details, pane message, ssh's text |
| Body | 13 / 400 / 18 (600 for titles) | Names, path, buttons, menus, dialogs |
| State heading | 17 / 600 / 22 (existing `.empty-state__heading`) | Failed states of the remote pane only |

Numbers in columns and transfer rows use `font-variant-numeric: tabular-nums`.

**Color:** existing tokens only; light and dark follow the system live.

| Role | Token | Usage |
|------|-------|-------|
| Dominant (60%) | `--color-window` | Both panes, dialogs |
| Secondary (30%) | `--color-sidebar`, `--color-toolbar` | Pane title, path bar, column header, status line and transfer list use `--color-toolbar` |
| Accent (10%) | `--color-accent`, `--color-selection-fill` | Only the list below |
| Destructive | `--color-destructive` | Confirm buttons of the remote delete and of closing a tab with unfinished transfers |

Accent in this tab is reserved for: selected rows in the active pane, folder icons, the drop target's ring, progress bars, the one primary button of a dialog or state, the focus ring. Files and links use `--color-text-secondary`. On a selected row icon and captions inherit `--color-on-accent`.

State is always a word or an icon shape as well as a color. No new motion.

Focal points: in the tab, the selected row; in a failed state, its one button; in a dialog, the button that has focus.

---

## 1. Opening SFTP, and the tab

### Row menu in Connections

| Row | Items |
|-----|-------|
| Saved connection | **Connect** (or **Connect in New Tab**) · **Open SFTP** · **Open SFTP in New Tab** (only while an SFTP tab for this row is open) · separator · **Edit…** · **Duplicate…** · separator · **Delete…** |
| Host from `~/.ssh/config` | **Connect** (or **Connect in New Tab**) · **Open SFTP** · **Open SFTP in New Tab** (same rule) |
| Invalid record, deleted or not-listed heading | no SFTP items |

- **Open SFTP** goes to the most recently used open SFTP tab of that row, else opens one.
- A config host gets everything except saving a sign-in.
- A click on the row still means SSH. An SFTP tab has no row in the sidebar and no entry in the menu bar icon's menu (default): it isn't a session.
- Refused before ssh starts (key file missing, record invalid): Phase 28's banner or sheet, and no tab.
- No menu-bar item and no shortcut for opening SFTP (default).

### The tab

| Part | Contract |
|------|----------|
| Icon | `FolderIcon`, `.tab__remote-icon` |
| Name | `{conn}`; further tabs of the same row `{conn} 2`, `{conn} 3` (lowest free). Fixed when the tab opens |
| Tooltip | **{conn}: SFTP on {server}** |
| Accessible name | **{conn}, SFTP**; its close button **Close {conn}, SFTP**, so an SSH tab of the same name differs |
| Total progress | The existing underline: done bytes of known bytes over all unfinished rows; none when nothing runs |
| Question waiting in a background tab | ` · waiting` after the name (`.tab__host`); accessible name adds **, waiting for an answer** (default) |
| Menu | **Close Tab** only, as for other non-terminal tabs. No Rename, no Share button |

A new tab opens after the other tabs and becomes active. Both panes load at once; the left one never waits for the server. Focus goes to the right pane. Folders: the last ones used for that server on each side, else home. If a remembered folder is gone, home, without a message (default).

---

## 2. Layout

```
+ This Mac                [Upload] | user@host              [Download] +  title row
| [Up] [~/Sites/shop_______] [+][R] | [Up] [/var/www/shop____] [+][R]  |  path bar
| Name ^          Modified     Size | Name ^    Modified   Size  Perms |  column header
| > css                          —  | > css                   —  rwx.. |  list (scrolls)
|   index.html    12/29/26   4 KB   |   index.html            4 KB     |
| 24 items, 3 hidden                | 1 of 31 selected                 |  status line
+-----------------------------------+----------------------------------+
| Transfers  1 of 3 done, 45.0 MB of 1.2 GB, 8.1 MB/s     [Cancel All] |  only with transfers
| (up) photo.raw   12.4 MB of 60.1 MB, 8.1 MB/s   [=====     ]     [x] |
+----------------------------------------------------------------------+
```

| Part | Contract |
|------|----------|
| Split | Always half and half, with a 1px line between; not draggable (default) |
| Pane title | Left **This Mac**, right **{server}** (ellipsis, full text in `title`), then the pane's one button (section 4) |
| Up | `aria-label` and `title` **Enclosing Folder**. Disabled at `/`. Also a drop target for moving out of a folder |
| Path field | One text field with the full path, home written as `~` on the left; the server's own path on the right. Accessible name **Folder on This Mac** / **Folder on {server}**. No clickable path pieces (default) |
| New Folder, Refresh | Icon buttons, `aria-label` and `title` **New Folder**, **Refresh** |
| Column header | Buttons **Name**, **Modified**, **Size**. A click sorts, a second click reverses. Name starts ascending, the others descending. **Permissions** (right pane only) is a plain label |
| Status line | **{n} items**; with hidden items not shown **{n} items, {k} hidden**; with a selection **{k} of {n} selected**; while loading **Loading…** |

### Typed path and Go to Folder

- ⇧⌘G, **Go to Folder…** in the menu, or a click puts the cursor in the field with all text selected. That is the whole Go to Folder feature: no second dialog (default).
- Return goes there; Esc puts the current path back and returns to the list. Leaving the field without Return also puts it back.
- Accepted: `/…`, `~`, `~/…` (that side's home folder), and a path relative to the folder shown. A path to a file opens its folder and selects the file.
- A long path shows its end, not its start, while the field isn't focused; the full path is in `title`.
- If it can't be opened, the typed text stays for correcting and the pane message says why. Nothing there: **There is no folder “{path}”.**

### Columns by pane width (default)

| Pane width | Columns |
|------------|---------|
| under 360px | Name, Size |
| 360 to 459px | Name, Modified, Size |
| 460px and wider | the right pane adds Permissions |

Widths: Size 72px, Modified 120px, Permissions 88px, Name takes the rest. Not adjustable. A sort by a column that is hidden now stays in force; the arrow is back when the column is. CSS container queries do this; Portty's oldest macOS (14) has them.

At the smallest window (800 × 600, sidebar shown) the two panes have 552px together, so each shows Name and Size. The sidebar isn't hidden for the user.

- **Modified:** short date and time in the Mac's format. **Size:** "—" for folders and links, **0 bytes** for an empty file. **Permissions:** `rwxr-xr-x`.
- Folders first, then files and links. Names sort as in Finder: capitals ignored, `file2` before `file10`. A link sorts with the files.
- Long names end in "…" with the full name in `title`. They never wrap and never widen the pane.
- The last row is followed by 28px of free space, so there is always a place to right-click the folder itself.

### Hidden files

Names that start with a dot, on both sides. Off in every new tab; ⇧⌘. or the menu switches both panes of the tab (default). Hidden items inside a folder are always copied, counted and deleted with it.

### Links

`LinkIcon`; `title` **{name}, link to {target}**. A double-click or **Open** follows it: a folder opens under the link's own path, so Up goes back to where you were. A link to a file is only selected. A broken one gives the message **“{name}” points to something that isn't there.**

### Active pane and focus

- The pane that had the focus last is active. Its selected rows use `--color-selection-fill`; in the other pane they use `--color-selection-inactive` with normal text. No frame around a pane.
- The list is one tab stop and shows the inset 3px ring when it got focus from the keyboard.
- Tab order: left pane, right pane, transfer list. Within a pane from top to bottom: its button, Up, path, New Folder, Refresh, column headers, list. ← and → jump straight between the two lists.
- Coming back to the tab puts the focus in its active pane.

### States of a pane

| State | What shows |
|-------|-----------|
| Loading a folder | After 300 ms (the existing delay) the old rows dim and stop responding, and the status line says **Loading…**. The path field already shows the new folder. Esc, Up or another path cancels it |
| Folder can't be opened | The old folder stays. Pane message: **Couldn't open “{folder}”: {reason}.** |
| macOS refuses a local folder | Pane message: **macOS doesn't let Portty see “{folder}”. Allow it in System Settings, Privacy & Security, Files and Folders.** |
| The folder shown is gone (at Refresh or Reconnect) | Home opens, with the message **“{path}” is no longer there, so this shows your home folder.** |
| Not even home opens | Centered: heading **Couldn't Open the Folder**, the reason, button **Try Again** |
| Empty folder | Centered 13px secondary text: **This folder is empty.** |
| Only hidden items | **This folder has only hidden items.** and a button **Show Hidden Files** |
| Right pane, not connected | Section 8 |

**The pane message** is one `.banner.banner--warning` between path bar and column header, with **Dismiss**. The newest replaces the one before; the next successful action in that pane removes it. `role="status"`; it never takes the focus.

### When a list updates

After Portty's own changes in that folder, by Refresh, and the left pane also when the window gets the focus (default). A folder that receives files is re-read at most once a second. Selection, scroll position and focus stay on the items that are still there.

---

## 3. Selecting, keys and menus

### Mouse

| Action | Result |
|--------|--------|
| Click | Selects one item and makes the pane active |
| ⌘-click, ⇧-click | Adds or removes one; selects the range from the last clicked item |
| Click on free space | Selects nothing |
| Double-click | Opens a folder. A file is only selected, until Phase 31 (locked) |
| Right-click or Control-click | On an unselected item: selects it, then its menu. On a selected one: the menu for all selected |
| Drag from a row | Section 4. No rubber-band selection (default) |

Entering a folder selects nothing. Going up selects the folder you came from.

### Keys, with the focus in a list

| Key | Does |
|-----|------|
| ↑ ↓, with ⇧ | Moves the selection; extends it |
| ← → | Left list, right list (default) |
| Home, End, Page Up, Page Down, with ⇧ | First, last, one page; extends |
| ⌘A | Selects everything shown |
| ⌘↓ or ⌘O | Opens the selected folder |
| ⌘↑ | Enclosing folder |
| Return | Renames the one selected item. With several: nothing |
| ⌘⌫ | Left: moves to the Trash. Right: asks, then deletes |
| ⇧⌘N | New folder |
| ⇧⌘G | Path field |
| ⇧⌘. | Hidden files on or off |
| ⌘R | Reads the folder again |
| ⌘I | Permissions (right pane) |
| ⌘C | Copies the paths of the selected items as text, one per line (default) |
| Letters, digits, punctuation | Type-ahead: keys within one second form a beginning; the first name that starts with it is selected. No match: nothing moves. Capitals and accents are ignored |
| ⇧F10, menu key (VoiceOver: VO+⇧M) | Menu of the selection, or of the folder when nothing is selected |
| Esc | Cancels a loading folder or a drag |

- Menu-owned and untouched: ⌘T, ⌘W, `⌘,`, ⌘H, ⌘Q, ⌃⌘S, ⌘M, ⌃⌘F, and the Edit menu's ⌘Z, ⇧⌘Z, ⌘X, ⌘V, ⌥⇧⌘V. Only ⌘C and ⌘A get a meaning in a list; in a text field they keep their usual one.
- ⌘V, ⌘X and ⌘Z do nothing in a list. Copying files is Upload, Download or a drag (default).
- Reserved for Phase 31, does nothing now: Space, ⌘Y, ⌘E, ⌘S, ⌘F, and ⌘O or ⌘↓ on a file.
- Keys work only while a list has the focus, never from a terminal tab.

### Context menus

Shortcuts appear as the menu's right-aligned hint. `[Upload]` is **Upload** on the left, **Download** on the right. `[Delete]` is **Move to Trash** on the left, **Delete…** on the right.

| Right-click on | Items |
|----------------|-------|
| Folder | **Open** · separator · [Upload] · separator · **Rename** · **Move…** · **Copy Path** · **Permissions…** (right) · separator · [Delete] |
| File | the same without **Open** and its separator |
| Link | **Open** · separator · **Rename** · **Move…** · **Copy Path** · separator · [Delete] |
| Several items | **Upload {n} Items** / **Download {n} Items** · separator · **Move {n} Items…** · **Copy {n} Paths** · **Permissions…** (right) · separator · **Move {n} Items to Trash** / **Delete {n} Items…** |
| Free space, path bar, column header, status line | **New Folder** · **Go to Folder…** · separator · **Show Hidden Files** / **Hide Hidden Files** · **Refresh** |

- Only links selected: no copy item and no Permissions.
- While the server isn't connected every right-pane item is `aria-disabled`, described by the banner that says so. The same for **Upload** and **Download**.
- Phase 31 puts its items between **Open** and the first separator.

### VoiceOver and the windowed list

| Element | Role and name |
|---------|---------------|
| Pane | `role="group"`, named **This Mac** / **{server}** |
| List | `role="listbox"`, `aria-multiselectable="true"`, named **Files in {path} on This Mac** / **… on {server}**, `aria-busy` while loading; focus stays on the list and `aria-activedescendant` names the current row |
| Row | `role="option"`, `aria-selected`, `aria-posinset` and `aria-setsize` over the whole folder, not the rows drawn |
| Row name | **{name}, folder** / **{name}, {size}, modified {date}** / **{name}, link to {target}**; in the right pane add **, permissions {rwx}** |
| Column header | Button **Sort by name**, and when active **, ascending** / **, descending** |

The current row is always drawn, even when it is scrolled out of view. Opening a folder announces **{folder}, {n} items**; type-ahead reads the selected row.

---

## 4. Upload and download

### Buttons

Left title row: **Upload**. Right: **Download**. `.button.button--secondary`, 24px high as in Settings rows; Return and Space work. They copy the pane's selected items into the folder shown in the other pane; `title` **Copy the selected items to {path}**. `aria-disabled` when nothing copyable is selected, the server isn't connected, or the other pane is opening another folder: its path field already shows that one. Reading a folder again changes nothing. For VoiceOver the last case says **The other pane hasn't opened its folder yet.**

### What is copied

| Item | Result |
|------|--------|
| File, folder | Copied; a folder with everything in it, hidden items too |
| Link, selected itself or inside a folder | Never copied; counted as skipped (inside folders locked; for a link selected itself: default, one rule for all) |
| Pipe, socket, device | Never copied; counted as skipped |
| A folder into itself | Refused: **“{name}” can't be copied into itself.** |

### Dragging in the window

A drag starts after 4px. A small label (`--color-popover`, border and shadow of the context menu) follows the pointer: first line `{name}` or **{n} items**, second line what will happen. Dragging an unselected row selects it first.

| Pointer over | Ring (3px, inset, `--color-focus-ring`) | Second line | Drop |
|--------------|------|-------------|------|
| Other pane, not on a folder | around that list | **Upload to “{folder}”** / **Download to “{folder}”** | Copies into the folder shown |
| A folder in the other pane | around that row | the same with that folder's name | Copies into it |
| A folder in the same pane | around that row | **Move to “{folder}”** | Moves into it |
| The same pane's Up button | around the button | **Move to “{folder}”** | Moves to the enclosing folder |
| Anywhere else: same pane, a dragged item itself, a pane that isn't connected, sidebar, tabs, outside the window | none | none | Nothing happens, no message |

The list scrolls while the pointer is within 28px of its top or bottom edge. Folders don't open under a drag; Esc cancels. Dragging needs no keyboard twin: the buttons and **Move…** do the same.

### Dropping from Finder

| Over | Shows | Drop |
|------|-------|------|
| Right pane, connected | Ring around the list, or around the folder row under the pointer; status line **Upload to “{folder}”** | Uploads there |
| Left pane | nothing | Nothing (default). Finder itself moves files on the Mac |
| Right pane, not connected; a dialog open; anywhere else in the SFTP tab | nothing | Nothing. The page never opens the file |
| A terminal tab | as today | As today: Portty listens for file drops only while an SFTP tab is the visible one |

- The pointer may show Finder's plus sign over places that don't accept a drop, because Wails sets it for the whole window. The ring and the words are what counts.
- A dropped name with a line break arrives broken. Pane message: **Portty couldn't read the name of a dropped item. Upload it from the left pane instead.** The other dropped items are uploaded.

---

## 5. The transfer list

Across the bottom of the tab, under both panes, with a 1px separator. Named **Transfers** (`section` with a heading). It exists only while it has rows. Up to 5 rows show; more scroll, drawn with the same windowing as the files.

**One row per selected or dropped item** (default); a folder is one row. Order: as started. Remote deletes are rows here too (section 7).

### Header

| While | Text | Button |
|-------|------|--------|
| Something is unfinished | **Transfers** and **{k} of {n} done, {size} of {size}, {speed}** (the bytes part only when known) | **Cancel All** |
| Nothing runs, something failed or was cancelled | **Transfers** and **{k} of {n} done**, plus **, {m} failed** when some did | **Retry Failed** (only with failed or cancelled uploads and downloads; retries those, never a delete), and X, named **Clear List** |
| Nothing runs, nothing to retry | **Transfers** and **Done** | X, **Clear List** |

### Rows

Kind icon (accessible text **Upload**, **Download**, **Delete**), name with full source path in `title`, state text, progress bar 120px while running, then the row's buttons.

| State | Text | Bar | Buttons |
|-------|------|-----|---------|
| Waiting its turn | **Waiting** | none | X |
| A file | **{size} of {size}, {speed}** | filling | X |
| A folder, still being read | **{n} files, {size}, {speed}** | without a value | X |
| A folder, fully read | **{k} of {n} files, {speed}** | filling | X |
| No bytes for 10 seconds | **Waiting for the server** in place of the speed | unchanged | X |
| Question open | **Waiting for your answer** | unchanged | X |
| Being cancelled | **Cancelling…** | none | none |
| Cancelled | **Cancelled**; a folder: **Cancelled after {k} files** | none | **Retry** |
| Done | **Done, {size}**; a folder: **Done, {n} files, {size}** | none | none |
| Done, with skipped links | adds **, {n} links skipped** (or **{n} items skipped** with other kinds among them) | none | **Details…** |
| You chose Skip | **Skipped** | none | none |
| Failed | **Failed: {reason}** | none | **Retry** |
| Folder partly failed | **{k} of {n} files copied, {m} failed** | none | **Retry**, **Details…** |
| The item itself is a link | **Skipped: links aren't copied** | none | none |

- X is named **Cancel {name}**, `title` **Cancel**. Neither X nor **Cancel All** asks. What was fully copied stays; the unfinished file is removed.
- **Speed** is an average over about 5 seconds, updated at most twice a second: `8.1 MB/s`. No remaining time (default).
- **Retry** copies the failed or missing files from the start; files that were already copied aren't copied again. A name that exists by then is asked about as usual.
- One failure never stops the other rows.
- Up to four files of a folder's row are copied at once, a large one alone. When one of them has a question, no other file of that row begins, and the question shows once those under way are over.

**Details…** opens a dialog titled **“{name}”: What Wasn't Copied** (for a delete **What Wasn't Deleted**). Two groups when both exist, **Failed** and **Skipped**: per line the path inside the folder and the reason, up to 200 lines, then **…and {n} more**. The text can be selected. One button, **Close**.

### When it shows and clears (default)

- It appears with the first transfer and doesn't take the focus.
- It stays until **Clear List**, or until the next transfer starts, which removes the finished rows and keeps the failed and cancelled ones. It never disappears by itself.
- VoiceOver hears one polite line when all is over: **Transfers finished.** or **Transfers finished. {m} failed.** Not the progress.

---

## 6. Name conflicts

One dialog at a time, for the item whose turn it is; other rows go on. It opens only while its tab is active (otherwise the tab says ` · waiting`), so a Return meant for a terminal never answers it.

Title: **“{name}” already exists in “{folder}”**

| Case | Text under the title | Buttons, left to right |
|------|----------------------|------------------------|
| File on file | two caption lines: **There now: {size}, modified {date}** and **New: {size}, modified {date}**; then **Keep Both saves the new one as “{new name}”.** | **Cancel** · **Skip** · **Keep Both** · **Replace** |
| Folder on folder | **Merge puts the new items into the folder that is there. Nothing in it is removed, and Portty asks before it replaces a file. Keep Both saves the new folder as “{new name}”.** | **Cancel** · **Skip** · **Keep Both** · **Merge** |
| File on folder | **A folder has this name, so a file can't replace it. Keep Both saves the file as “{new name}”.** | **Cancel** · **Skip** · **Keep Both** |
| Folder on file | **A file has this name, so a folder can't replace it. Keep Both saves the folder as “{new name}”.** | the same |
| Folder on a link; file on a broken link or on a link to a folder | **A link has this name, and Portty can't replace it. Keep Both saves the new one as “{new name}”.** | the same |

Lines added to the file-on-file case:

| When | Added line |
|------|-----------|
| The names differ only in capitals, or in how accents are stored | **This disk treats “{new}” and “{existing}” as the same name.** The title uses the existing name. Same buttons |
| On the server the existing name is a link to a file | **It's a link to “{target}”. Replace changes that file and keeps the link.** |
| On the Mac the existing name is a link to a file | **It's a link. Replace puts the new file in its place; the file it points to isn't changed.** |
| On the server the existing file belongs to somebody else, as far as Portty can tell | **It belongs to another user on the server. The new file will belong to you.** Nothing is said when the owner can't be told. The first such file is always asked about; once this line has been read, **Apply to all** covers it |
| The server can't swap in one step | **This server can't swap a file in one step. While it's replaced, “{name}” is missing for a moment. If the connection breaks right then, the new file is still there as “{part}”.** The button reads **Replace Anyway**. After such a break the row says **The new file is still there as “{part}”.**, or, when the last step was sent and not answered, **The new file is there as “{name}” or still as “{part}”.** |

The last line is the locked warning. It is part of this dialog, not a second one (default), so **Apply to all** covers it once it has been read; the first such file on a server without the one-step swap is always asked about, also after an earlier **Replace** with the checkbox.

- **Default button: Skip** (default): it has the focus and the primary look, so Return leaves both files as they are. **Replace**, **Replace Anyway** and **Merge** are secondary buttons and never the default.
- **Cancel** and Esc cancel every unfinished item that was started together with this one. Finished files stay.
- **Apply to all** (`.settings-check`, off each time) shows when more than one item is unfinished in what was started together. It covers the later conflicts of the same kind in it: plain file on plain file with the same spelling, folder on folder, or can't replace. Choosing **Merge** with it never answers for the files inside. A file whose existing name is a link, or differs only in capitals or accents, always gets its own question without the checkbox, because its added line has to be read. The same goes for two items of one batch that end up with one name. And for what came after the batch began: a name that the user gave with New Folder, Rename or Move, and a file that another transfer made, from whatever tab and by whatever path to the folder.
- **Keep Both name:** a space and the lowest free number from 2, before the last extension: `report.pdf` → `report 2.pdf`, `docs` → `docs 2`, `.env` → `.env 2`, `site.tar.gz` → `site.tar 2.gz`. The new item gets it, never the existing one.
- A name that turns up between the question and the write is asked about again.
- On a server's disk without hard links (exFAT on a Mac), a new file, or a file that is renamed or moved there, first takes the name with an empty file. If the connection breaks right then, that empty file stays, and Retry asks about it as about any other: **There now: 0 bytes**. The file itself is whole at its old place.

---

## 7. New folder, rename, move, delete, permissions

### New folder and rename

- **New Folder** puts a row at the top of the list with the name field (`.settings-input`, 24px), filled with **untitled folder** and selected. Nothing is created before Return.
- **Rename** turns the name into the same field. For a file the part before the last extension is selected; for a folder or a link everything.
- Return saves; the field is disabled until the answer comes, then the item is selected and scrolled into view. Esc cancels. Clicking elsewhere cancels too (default: nothing changes by accident). Switching to another app doesn't.
- Empty, or unchanged: cancels. Spaces are kept as typed.
- Field names for VoiceOver: **New folder name**, **New name for {name}**.

| Problem | Pane message; the field stays open |
|---------|-----------------------------------|
| Name exists | **“{name}” already exists here. Choose another name.** |
| Contains `/` | **A name can't contain “/”.** |
| `.` or `..` | **“{name}” can't be used as a name.** |
| Refused | **Couldn't create the folder: {reason}.** / **Couldn't rename “{name}”: {reason}.** If only capitals changed and the first of the two steps can't be undone: **Couldn't rename “{name}”: {reason}. It's now called “{temp}”.** |

Changing only capitals (`readme` to `README`) is allowed.

### Move

By dragging onto a folder or Up, or with **Move…** (default: a text field, no folder tree). Dialog:

- Title **Move “{name}”** / **Move {n} Items**. Field **To folder**, filled with the current folder and selected, same rules as the path field. Buttons **Cancel**, **Move Item** / **Move {n} Items** (primary).
- While it moves, Esc and **Cancel** close the dialog, since a disk that no longer answers would hold the whole window. The move goes on, and the pane says how it ended: **“{name}” was moved to “{typed}”.** / **{n} items were moved to “{typed}”.**, or what the dialog would have said.
- Errors under the field: **There is no folder “{path}”.** · **A folder can't be moved into itself.**
- A name that exists in the target is not replaced and not asked about (default): **Couldn't move “{name}”: “{folder}” already has an item with that name.** Several: **{k} of {n} items weren't moved. “{folder}” already has items with their names.**
- Another disk: **Couldn't move “{name}”: “{folder}” is on another disk. Use Finder for that.** On the server its own reason shows.
- Moved items leave the list; the selection is then empty.

### Delete on the Mac

**Move to Trash** doesn't ask, like Finder (default). Failure, as a pane message: **Couldn't move “{name}” to the Trash: {reason}. It wasn't deleted.** Several: **{k} of {n} items weren't moved to the Trash: {reason}. They weren't deleted.** A disk without a Trash: **This disk has no Trash, so “{name}” wasn't deleted.**

### Delete on the server

`RegenerateKeyModal`, destructive, **Cancel** has the focus. Counting starts when it opens.

| Part | Text |
|------|------|
| Title | **Delete “{name}”?** / **Delete {n} items?** |
| Body, one item | **“{path}” on {server} will be deleted. The server has no Trash, so this can't be undone.** |
| Body, several | **{n} items in “{path}” on {server} will be deleted. The server has no Trash, so this can't be undone.** Then up to 5 names and **…and {n} more** |
| Folder counted | **With everything inside, that's {n} items, hidden ones included.** An empty folder: **The folder is empty.** |
| Links among them | **Links are deleted, not what they point to.** |
| While counting | **Counting what's inside… {n} so far.** The delete button is disabled; Cancel stops the count |
| Counting failed in part | **Portty couldn't look into every folder: {reason}. It found {n} items; there may be more.** The button becomes **Delete Anyway** |
| Buttons | **Cancel**, and **Delete File** / **Delete Folder** / **Delete Link** / **Delete {n} Items** |

A failed count never shows as 0, and never as a plain number.

After the press the dialog closes and a row appears in the transfer list (default: a large delete then has progress and a Cancel):

| State | Row text | Buttons |
|-------|----------|---------|
| Running | **Deleting, {k} of {n} items** | X |
| Done | **Deleted, {n} items** | none |
| Cancelled | **Cancelled after {k} items** (deleted ones stay deleted) | none |
| Partly failed | **{k} of {n} items deleted, {m} failed** | **Delete Again…**, **Details…** |
| Failed | **Failed: {reason}** | **Delete Again…** |

**Delete Again…** opens the confirm again, with a new count: something may have been added since. **Retry Failed** never repeats a delete.

The server's `/`, the home folder of the signed-in user and any folder that holds it are refused with a pane message, before any confirm: **Portty doesn't delete your home folder on the server, or a folder that contains it.**

### Permissions (server only)

Title **Permissions for “{name}”** / **Permissions for {n} Items**.

```
              Read   Write  Execute
  Owner       [x]    [x]    [x]
  Group       [x]    [ ]    [x]
  Everyone    [x]    [ ]    [x]
  Number      [755]
```

- The checkboxes and the 3-digit **Number** field follow each other. Each checkbox is named by row and column: **Owner, read**.
- **Several items:** a permission they don't share shows a dash (`aria-checked="mixed"`) and the number is empty with the placeholder **Mixed**. Only what you change is changed; a dash left alone stays as it is on each item.
- Captions, when they apply: **For a folder, Execute means opening it.** · **Items inside the folders aren't changed.** · **{n} links are left out.** · **Special bits stay as they are.** (when setuid, setgid or sticky is set)
- A link alone has no **Permissions…** item. No owner or group change, no changing of contents (default).
- Number not three digits 0 to 7: **Enter three digits from 0 to 7.**
- Buttons **Cancel**, **Change Permissions** (primary, disabled until something changed). Refused: the dialog stays, **Couldn't change “{name}”: {reason}.** / **{k} of {n} items weren't changed: {reason}.** While it saves, Esc and **Cancel** close the dialog and the change goes on; the pane then says that, or **The permissions of “{name}” were changed.** / **The permissions of {n} items were changed.**

---

## 8. Sign-in without a terminal

The right pane carries the state; questions are dialogs. They open only while the tab is active; the left pane works throughout (default).

### Right pane while not connected

`.empty-state`, no list, no path bar. The title row stays. **Download** and the left pane's **Upload** are disabled.

| State | Heading | Text | Button |
|-------|---------|------|--------|
| Connecting | none | **Connecting to {server}…** (` port {port}` as in Phase 28). Below, when it applies: **Signing in with the saved password.** (or **key passphrase**, **private key**), or a notice from ssh such as the request to touch a security key | **Cancel** |
| Cancelled | none | **Not connected.** | **Connect** |
| Refused, unreachable, wrong sign-in, bad config line | **Couldn't Connect** | ssh's own text | **Try Again** |
| Saved key not accepted | **Couldn't Connect** | **The server didn't accept the saved private key. Remove it in Edit Connection to use other keys.** and ssh's own text | **Try Again** |
| Changed host key | **The Server's Key Has Changed** | below | **Try Again** |
| Signed in, but no SFTP | **No SFTP on This Server** | **The sign-in worked, but the server didn't start SFTP. Whoever runs the server has to turn it on.** and ssh's own text | **Try Again** |

**ssh's own text** is a box: 12px mono, `--color-field`, control border, radius 6px, line breaks kept, selectable, scrolls after 160px. Control characters are removed. It is never read as HTML.

**Changed host key:** **{server} answers with another key than the one this Mac knows. Someone may be listening in, or the server was set up again. Portty stopped before signing in.** Then ssh's own text, which names the line in `known_hosts`. Then **If you know why it changed, remove the old key from ~/.ssh/known_hosts and try again.** `role="alert"`. Never a "connect anyway", also when the config turns checking off.

### Dialogs

`.dialog`, real `<form>`, `useDialogFocus`. Esc and **Cancel** end the attempt (state Cancelled). ssh gives up while a question is open: the dialog closes and the pane shows why.

| Question | Title | Text and field | Buttons |
|----------|-------|----------------|---------|
| ssh's password question, or a server's exact “Password:” | **Sign In to {server}** | Field **Password** | **Cancel**, **Sign In** |
| Key passphrase | **Unlock Key** | Field **Passphrase for {key file}** | **Cancel**, **Unlock Key** |
| One-time code, any other question of the server, any question of a jump host | **{server} Needs an Answer** | ssh's question, unchanged, in the box above; field **Answer** | **Cancel**, **Send Answer** |
| Yes-or-no question of ssh (security key, renewed host keys) | **ssh Has a Question** | ssh's question in the box | **No** (focused), **Yes** |
| Unknown host | **First Connection to {server}** | **This Mac doesn't know this server yet. Compare the fingerprint below with one you got from whoever runs the server.** Then ssh's text in the box: host, key type, SHA256 fingerprint, other names for the key. Then **If you connect, the key is added to ~/.ssh/known_hosts.** | **Cancel** (focused), **Trust and Connect** |

- Password, passphrase and answer fields never show what is typed, as in the terminal, and are emptied when the dialog closes. Paste works. `autoComplete="off"`.
- **Trust and Connect** is primary but never has the focus first, so Return cancels.
- For a jump host's question add: **This question can come from a server on the way. A saved password never answers it.**

Line above the field, when it applies (Phase 29's words without "Portty: "):

| Situation | Line |
|-----------|------|
| Asked again after a typed password | **The server didn't accept that password. Type it again.** |
| Asked again after a typed passphrase | **That passphrase doesn't open this key. Type it again.** |
| Saved password rejected | **The server didn't accept the saved password. Type it here.** |
| Saved passphrase wrong | **The saved passphrase doesn't open this key. Type it here.** |
| Details changed since saving | **This connection's details changed since the sign-in was saved, so the saved one isn't used.** |
| Keychain locked or silent | **The Keychain on this Mac is locked or didn't answer. Type it here.** |
| Keychain item unusable | **Couldn't use the saved sign-in from the Keychain. Type it here.** |

### The save question

Phase 29's banner, table and rules, unchanged: `SaveSignInBanner` in the `.banner-stack`, only after the sign-in worked and the first folder was read, only for saved connections, only while this tab is active. `{session}` is the tab's name; "where" is always **in the Keychain on this Mac**. **Not Now** covers this tab, also after Reconnect. When the banner leaves and held the focus, the focus goes to the active pane.

### Changes to a connection while an SFTP tab is open

The tab goes on. Reconnect uses the new details. When these lead to another server (another user, host or port, as ssh itself evaluates them, so also another HostName behind an alias), the right pane starts there like a new tab, and nothing meant for the server before happens on this one: **Retry** and **Retry Failed** end those rows with **Failed: this tab leads to another server now**, without another Retry, and **Delete Again** says the same. The Delete Connection confirm adds: **An SFTP tab to this server is open. It stays open, but it can't reconnect.** / **{n} SFTP tabs to this server are open. They stay open, but they can't reconnect.**

---

## 9. Lost link and Reconnect

Portty never reconnects by itself.

| State | Right pane |
|-------|-----------|
| Lost | Banner over the list, `SessionEndedBanner`: **SSH connection lost.** [**Reconnect**]. The last list stays, dimmed; nothing in it can be selected, opened or dropped on. Path bar, **Download** and **Upload** are disabled |
| Connecting again | Banner **Connecting to {server}…** [**Cancel**]; dialogs as in section 8. A notice of section 8 (saved sign-in used, security key) follows in the same banner |
| Cancelled, in the banner or a dialog | Back to Lost, with **Reconnect**; the list stays |
| Back | Banner gone; the same folder, read again, with the selection that is still there |
| Back, folder gone | Home, with section 2's message |
| Failed again | Banner **Couldn't reconnect: {reason}.** [**Reconnect**]. A changed host key replaces the list with section 8's state |
| Connection deleted, or the alias left the config | Banner **SSH connection lost. This tab can't reconnect.** No button |

The left pane works on. Focus stays where it was; **Reconnect** ignores further presses.

**In the middle of a transfer:** every unfinished upload, download and delete becomes **Failed: the connection was lost**. After Reconnect nothing starts again by itself (default); **Retry Failed** does it for uploads and downloads, each file from the start. No real name ever holds a half file. Portty writes to `{part}`: a name of its own, `.{name}.{random}.portty-part` (the name shortened if it gets too long), created only if nothing has that name. It removes only a file it created itself in this tab, never one it finds. One that couldn't be removed on the server is removed after Reconnect; if the tab closes first it stays there, and the row's text or Details said: **An unfinished copy may be left as “{part}”.** An open conflict question, delete confirm, Move or Permissions dialog for the server closes with the link; nothing of it is done.

---

## 10. Closing, quitting, updating while something runs

"Unfinished" means waiting, running, or waiting for an answer, deletes included. Failed rows don't count. With nothing unfinished nobody asks.

| Event | Question |
|-------|----------|
| Close Tab: button, menu or ⌘W | `RegenerateKeyModal`, destructive. **Close “{conn}”?** · **{n} transfers aren't finished. Closing the tab cancels them. Files already copied stay.** · **Keep Open** (focused, Esc), **Cancel Transfers and Close** |
| Quit: ⌘Q, menu, red button | The existing quit dialog, unfinished over all SFTP tabs added under the first line: **{n} SFTP transfers aren't finished. Quit Everything cancels them. Quit GUI Only lets them go on.** With no session running, it takes the place of “No active sessions.” Buttons and default unchanged |
| Update, after download and check, before the install starts | Native alert from Go. **Install Portty {version} now?** · **{n} SFTP transfers aren't finished. Installing restarts Portty and cancels them. Files already copied stay.** · **Not Now** (default, Esc), **Cancel Transfers and Install** |
| Logout, restart, shutdown | No question. No half file under a real name |

- **Not Now** puts the update banner back to **Portty {version} is available.** with **Update**. It is never shown as a failed install.
- Once the install has begun, a new transfer is refused: **Portty is about to restart for an update. Start this again afterwards.**
- One dialog at a time: an SFTP dialog steps aside for the close or quit question and comes back after **Keep Open** or **Keep Running**.
- With the window hidden by **Quit GUI Only**, transfers go on; a conflict waits until the window is back.
- An update or **Quit Everything** ends SFTP tabs that have nothing unfinished without a word (locked: the tab ends with the app).

---

## 11. Odd names, large folders, reasons

### Names

| Name | Shown as | What works |
|------|----------|------------|
| Bytes that aren't text | Those bytes as `\xE9` | Everything on the server except **Copy Path** (`aria-disabled`); Portty refers to the item itself, never to the shown text. Rename starts with an empty field. Download fails: **Failed: this Mac can't use the name. Rename it on the server first** |
| Control characters, line breaks, marks that turn the text around | As `\n`, `\u202E` | Everything, except **Copy Path**, which is `aria-disabled`: pasted into a terminal, a line break would run a command |
| Contains `/` or a NUL, is empty, `.` or `..` | Not listed | Nothing. Pane message: **{n} items have names Portty can't use, so they aren't shown.** Inside a copied folder they count as failed |
| Two names equal on the Mac's disk but not on the server | Both | Section 6 asks at the second |

A row with an escaped name has the `title` **This name has characters that can't be shown.** and VoiceOver reads it after the name. Dialogs, messages and the transfer list use the same escaped form. A name is always plain text on the page, never HTML.

### Large folders

- Up to 10,000 items: all listed, sorted and searchable by type-ahead. Only about 60 rows are drawn.
- More: the first 10,000 the server or the disk gives are shown (default), status line **10,000 items shown**, and the pane message **This folder has more than 10,000 items. Only the first 10,000 are shown.** ⌘A selects those. Copying, counting or deleting the folder itself covers everything. Conflicts are checked against the disk or server, not the list.

### `{reason}`

| Cause | Words |
|-------|-------|
| No permission | **you don't have permission** |
| Gone | **it's no longer there** |
| Disk or quota full | **the disk is full** |
| Link lost | **the connection was lost** |
| A reconnect that failed | ssh's own last line, control characters removed |
| Changed while it was copied | **it changed while it was copied** |
| Anything else from a server | **the server said “{text}”**: its own text, control characters removed, up to 200 characters |
| Anything else on the Mac | macOS's own text |

---

## 12. Browser, iPhone and other Macs

Nothing. No SFTP item, tab, name, count, path or transfer appears in a browser, on the iPhone, in another Mac's **Other Macs** list, in `portty` on the command line or in a notification, and no address answers for it. Web mode never renders any of this. A shared SSH tab to the same server doesn't mention it either. Only someone you let watch or control your Mac's screen sees the window as you do.

---

## Copywriting Contract

| Element | Copy |
|---------|------|
| Primary CTA | **Open SFTP** (menu); **Upload**, **Download** (panes); **Reconnect**, **Retry Failed** |
| Empty state | **This folder is empty.**; **This folder has only hidden items.** with **Show Hidden Files** |
| Error states | Pane messages (sections 2, 7, 11), transfer rows (section 5), pane states (section 8): what happened, and what to do where there is something |
| Destructive confirmations | **Delete File** / **Folder** / **Link** / **{n} Items** (section 7); **Cancel Transfers and Close** (section 10). **Replace** is in the conflict dialog and never the default |

Sentence case for text, title case for buttons, menu items and titles, "Can't" / "Couldn't", no exclamation marks, typographic quotes around names, `…` as one character. **Cancel** and **Close** are plain dismiss labels.

---

## Locked defaults shown with this design

`30-CONTEXT.md` marks these "default, not asked" and wants them shown with the design. They hold unless the owner objects.

| Default | What you notice |
|---------|-----------------|
| SFTP again for the same server goes to its open tab | One tab per server unless you pick **Open SFTP in New Tab** |
| Double-click opens folders and only selects files | Files get a meaning in Phase 31 |
| Every download is marked "from the internet" | macOS asks the first time you open a downloaded app or script |
| Replace on a server without a one-step swap warns first | One extra line and **Replace Anyway**, on unusual servers only |

---

## Deliberately left out

Clickable path pieces, back and forward, a folder tree, filter or search, adjustable columns, a movable split, tree view, rubber-band selection, spring-loaded folders. Copying files with ⌘C and ⌘V, dragging out to Finder, dropping from Finder onto the left pane, copying from server to server, copying links. Resuming, pausing or reordering transfers, a speed limit, remaining time, a transfer history, a notification when done. New File, preview, editing (31). Owner or group changes, permissions of a folder's contents, local permissions. Undo. Any sync wording (32).

**Room for Phase 31:** the menu slot after **Open**, the reserved keys, double-click on a file, and the transfer list's rows for "uploading" and "failed" saves. Nothing else is prepared.

---

## Data the UI needs (for the planner)

- An entry carries an ID, the shown name, whether that name is exact, kind, size, modified time, permission bits and a link's target. Every action sends IDs, never names, except typed ones. Link targets are read for the drawn rows only: each one is a question to the server.
- Per tab: link state, home folder on both sides, whether the server can swap in one step, the open question, the transfer rows. The count of unfinished transfers over all tabs lives in Go, because the update question needs it there.
- Last folders per server are kept on this Mac, by connection ID or alias, written at every folder change and dropped with the connection.
- `closeTab` and the ⌘W handler each call `removeTabState` directly today. The question on closing belongs before that call in both, not on the button and not in `removeTabState`, which can't be refused.
- The SFTP panel is not tied to `relayPort`: it needs no background service. `retryInit` replaces the whole tab list; an open SFTP tab must survive that.
- `App.tsx`'s `.banner-stack` condition already includes the save question; SFTP feeds the same state from the app instead of the background service.

---

## UI Considerations

Applicable state considerations resolved: 14 covered, 5 backstop, 1 unresolved.

| Category | Element(s) | Status | Resolution / Reason |
|----------|------------|--------|---------------------|
| empty | file list | ✅ covered | "This folder is empty.", or only-hidden text with a button |
| empty | transfer list | ✅ covered | Not shown without rows |
| loading | folder, sign-in, delete count | ✅ covered | Dimmed old list; Connecting with Cancel; running count with the button disabled |
| error | folder, name, move, Trash, permissions | ✅ covered | Pane message or a line in the dialog; the old state stays |
| error | sign-in, host key, no SFTP | ✅ covered | Section 8 states, no way past a changed key |
| error | link lost, also mid-transfer | ✅ covered | Section 9 |
| partial | folder with failures or skipped links, uncountable delete | ✅ covered | Counts plus Details…; "there may be more" |
| partial | list above 10,000 | ✅ covered | First 10,000 and a message |
| zero-one-many | selection, transfers, delete | ✅ covered | Singular and plural texts; menus change with several items |
| overflow | both lists, Details…, ssh's text | ✅ covered | Windowed or scrolling, with limits |
| long-text | names, paths, server | ✅ covered | Ellipsis with `title` in rows; dialogs wrap |
| long-text | hostile names | ✅ covered | Escaped, plain text |
| populated | question while another tab is active | ✅ covered | Waits; ` · waiting` on the tab |
| error | quit, close, update with transfers | ✅ covered | Section 10 |
| populated | light and dark, 800 × 600 and full width | 🧪 backstop | VM look in both appearances |
| populated | 10,000 rows: scroll, sort, ⌘A, type-ahead | 🧪 backstop | VM, measured in the first slice |
| populated | drag in the window and from Finder | 🧪 backstop | VM rows |
| populated | VoiceOver on the windowed list | 🧪 backstop | VM row |
| error | update question from the menu bar icon with the window hidden | 🧪 backstop | VM row |
| loading | macOS's own folder permission question while nobody is at the Mac | ⚠ unresolved | The listing would wait for a click; other folders must stay usable |

---

## Registry Safety

| Registry | Blocks Used | Safety Gate |
|----------|-------------|-------------|
| none | none | not applicable: no shadcn, no third-party registry, no new frontend package |

---

## Checker Sign-Off

- [x] Dimension 1 Copywriting
- [x] Dimension 2 Visuals
- [x] Dimension 3 Color
- [x] Dimension 4 Typography
- [x] Dimension 5 Spacing
- [x] Dimension 6 Registry Safety
- [x] Dimension 7 Inventory Provenance

**Approval:** checked 2026-12-29. The checker's three blocks (Apply to all and links, the name of the unfinished copy, Retry of a delete), its flags and both simplifications are worked in. The owner sees the locked defaults and the choices below; each can still change.

---

## Choices the owner should see

| # | Choice | My pick | What you would notice |
|---|--------|---------|------------------------|
| 1 | How the path looks | One text field with the whole path, plus an Up button | You can type or paste any path. You can't click on a folder in the middle of it |
| 2 | ⌘C and ⌘V in a file list | ⌘C copies the paths as text; ⌘V does nothing | Files are copied with the buttons, the menu or by dragging, not with ⌘C and ⌘V as in Finder |
| 3 | When a name already exists | Return means Skip. Two folders with one name can be merged, never replaced | Pressing Return never overwrites or deletes. To get an exact copy of a folder you delete the old one first |
| 4 | Links | Never copied, also when you select only the link | The row says "Skipped: links aren't copied". Go to the real file and copy that |
| 5 | After a lost connection | Reconnect brings the folder back; the transfers wait for Retry Failed | One more click, and interrupted files start from the beginning |
| 6 | Moving to a folder you can't see | Move… asks for the folder as text; a name that exists there is refused | No folder tree to click through. A move never replaces anything |
| 7 | Permissions | Only the items you selected, not what is inside a folder | To change a whole tree you use the terminal |
| 8 | Folders with more than 10,000 items | The first 10,000 are shown, with a message | Later items can't be seen or picked in the list; the folder as a whole still copies completely |

## Facts to prove early

| # | Unproven | What depends on it | If it fails |
|---|----------|--------------------|-------------|
| 1 | ⌘A and ⌘C reach the page while a list, not a text field, has the focus; the Edit menu owns both | Section 3 | Listen for the page's `selectall`/`copy` events, or change the Edit menu in `main.go` |
| 2 | ⌘⌫ and ⌘↑ ↓ reach the page; the Edit menu has a "Delete" item on plain ⌫ | Section 3 | Another key for delete; the menu item stays |
| 3 | Finder drop coordinates match the page under the hidden title bar, at normal and full-screen size | Section 4, folder rows as targets | Drop only into the folder shown |
| 4 | Wails' drop option can be on while a terminal tab behaves exactly as today, when the page listens only in SFTP tabs. First find out what a Finder drop on a terminal does now | Section 4 | Route drops outside the right pane to what they did before |
| 5 | A pointer drag in the page starts no native drag and no text selection, and goes on outside the window | Section 4 | Buttons and Move… carry the feature; drags end at the window edge |
| 6 | 10,000 entries cross the Wails bridge in one reply and React sorts and scrolls them without a visible stall | Sections 2, 11 | Send them in parts, or a lower limit with the same message |
| 7 | VoiceOver in WKWebView reads the current row and "n of N" from a list with only some rows drawn | Section 3 | `role="grid"` with row counts |
| 8 | Questions can reach a dialog of the app: Phase 29's askpass answers only a terminal tab and isn't started at all for a config host | Section 8 | No sign-in but agent and keys, so it must be settled before the remote pane |
| 9 | The update can be held between "checked" and "install" and go back to "available" without looking like a failure | Section 10 | Ask before the download instead |
