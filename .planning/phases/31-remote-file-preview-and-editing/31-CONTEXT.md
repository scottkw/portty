# Phase 31: Remote File Preview and Editing - Context

**Gathered:** 2026-12-29
**Status:** Ready for design; built after Phase 30

<domain>
## Phase Boundary

From the SFTP tab of Phase 30 the user looks at files on the server and edits them: in Portty's previews, in Portty's own text editor, or in an editor on the Mac whose saves upload by themselves. No edit is lost, and no remote file can run on the Mac.

Not in this phase: iCloud sync (32), editing local files, comparing or merging versions, syntax colouring.

</domain>

<decisions>
## Implementation Decisions

### Opening
- All of preview, Mac editor, built-in editor (owner, 2026-12-28).
- Double-click: pictures, PDFs and Markdown open as a preview, other text in the built-in editor. The Mac editor, and editing Markdown, are in the menu (owner, 2026-12-29).
- Mac editor: the default text editor, or one other app chosen in Settings (owner, 2026-12-28).
- Default, not asked: a file that is neither previewable nor UTF-8 text is only selected, with a message.
- Default, not asked: the built-in editor shows plain text, with find and undo and no colours.

### Saving
- A save in the Mac editor uploads by itself, with a visible uploading, saved or failed state.
- Closing the SFTP tab while a file is open in the Mac editor asks first. After that Portty stops watching, and the copy on the Mac is kept (owner, 2026-12-29).
- The file changed on the server since it was opened: ask. Cancel is the default; get the server's version, with the user's kept as a copy; overwrite (owner, 2026-12-29).
- A file that can't be swapped without changing its owner, or in a folder the user can't write to: ask, then write into the existing file, saying that a drop can leave it cut short until the next save (owner, 2026-12-29).
- Line endings, permissions and symlinks are kept. A failed upload never loses the edit.

### Safety
- The app that opens a file is always named; never a bare `open`.
- Previews go only through the existing sanitizing pipeline. The Mac app's page has no script CSP today: this phase settles that, with a security review before it closes.
- Working copies live in a private folder, survive a crash, and are deleted only after a confirmed upload or an explicit discard.
- Every write to the server goes through Phase 30's one routine.

### Accepted with the design (owner, 2026-12-29: "All six are fine")
- Built-in editor: plain text with find and undo, up to 1 MB; no line numbers, no replace, no package.
- Files the user may not change open for reading only.
- Saves made while the link was down upload by themselves after Reconnect, after the changed-on-server check.
- A Mac notification for a failed upload or an open question, nothing else.
- "Get Server's Version" puts the user's version in Downloads; copies made for a Mac app stay until **Remove Copies…** in Settings.
- Closing an editor tab with changes: Return means Cancel.

### Settle at planning
- Which way of saving each editor uses (TextEdit, VS Code, vim): two saves in each must upload.
- Editors that save without being asked upload unfinished files; the visible state is the minimum.

### Claude's Discretion
- Wording, placement and states: UI-SPEC. The "default, not asked" lines are shown to the owner with the design and can still change.

</decisions>

<canonical_refs>
## Canonical References

- `.planning/research/PHASE-31-FACTS.md`
- `.planning/phases/30-sftp-browser-and-transfers/30-CONTEXT.md` and `30-UI-SPEC.md`: the tab this phase extends
- `.planning/phases/29-reconnect-and-saved-credentials/29-UI-SPEC.md`: banners and wording

</canonical_refs>

## Added 2026-12-29, after the plans

- **VS Code may be downloaded from Microsoft's official site and installed in the test VM only (owner's yes).** Download it inside the guest, not on this Mac, and check its signature before it is opened. It is in no build and on no real Mac.
