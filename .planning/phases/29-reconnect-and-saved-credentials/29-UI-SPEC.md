---
phase: "29"
slug: "reconnect-and-saved-credentials"
status: approved
shadcn_initialized: false
preset: none
created: "2026-12-28"
---

# Phase 29: UI Design Contract

> Visual and interaction contract for Reconnect and Saved Credentials. It extends `28-UI-SPEC.md`; anything not said here stays as Phase 28 has it.

**Sources:** `29-CONTEXT.md` (locked), `PHASE-29-FACTS.md`, ROADMAP "Phase 29", REQUIREMENTS SSHT-06..08 and CRED-02..07, `28-UI-SPEC.md`, `28-CONTEXT.md`, and the code (`SessionEndedBanner`, `TerminalPanel`, `ConnectionSheet`, `ConnectionsGroup`, `Sidebar`, `SharePopover`, `WebShareSessionView`, `App.tsx`, `style.css`).

**UI surface:** one banner in the SSH tab, one sidebar word, one question banner, one field and one line in the connection sheet, one confirm, lines printed in the terminal, changed wording in two confirms. No new token, package or component file is required.

Placeholders: `{name}` connection name, `{session}` session name, `{server}` `user@host` or host, `{alias}` config alias, `{mac}` short name of the Mac running the tab, `{target}` `user@host:port` (unset parts left out, plus ` via {jump}` with a jump host). "default" marks a choice made here.

---

## Design System

| Property | Value |
|----------|-------|
| Tool | none. React + plain CSS in `frontend/src/style.css` |
| Component library | none (hand-written components) |
| Icon library | `@heroicons/react` (existing). No new icon |
| Font | `--hub-font-ui`; terminal text keeps the terminal font |

| Existing piece | Used for |
|----------------|----------|
| `SessionEndedBanner` (`.banner.banner--info.session-ended-banner`, `.banner__action`) | "SSH connection lost" and Reconnect |
| `.banner-stack`, `.banner--info`, `.banner--warning`, `.banner__action`, `.banner__dismiss` | The save question and its result |
| `.sidebar__row-hint` | `disconnected` |
| `.share-segbar` / `.share-seg` radiogroup, `.connection-sheet__caption`, `.button--secondary` | Sheet field and saved line |
| `RegenerateKeyModal` | Remove confirm, delete confirm, End Session confirm |

**Spacing, type and color:** all inherited from `28-UI-SPEC.md`. Spacing 4, 8, 12, 16, 24. Type 11/600, 12/400, 13/400, 13/600. Existing banner, sheet and sidebar rules, including the 44px banner button on touch. Surfaces `--color-window` (60%) and `--color-sidebar` (30%). Accent (10%) stays reserved for Phase 28's list: sidebar row icons, selected row fill, New Connection row, Save Connection, focus ring. Banner buttons are text in the banner's own color. Destructive color only on the confirm buttons for Remove, Delete Connection and End Session. Light and dark follow the system live through the existing `--color-banner-*` tokens. No status dot, no colored terminal output, no new motion.

---

## 1. Lost link

### When it is "lost"

Only a session that had signed in and then lost its link. A failed first try keeps Phase 28's closing line and Return. A normal `exit`, and any end Portty can't identify as a lost link, behaves as in Phase 28.

Link states, known to the host and sent to every viewer (also in the replay for late joiners, and carried over a Portty update): **up**, **lost**, **connecting**, **gone** (lost, and can't reconnect).

### In the terminal (every viewer, including `portty attach`)

ssh's own message stays. Terminal modes are reset as in Phase 28 (leaves a full-screen program, nothing cleared), pending input is discarded, then:

> **Portty: connection lost. Press Return to reconnect.**

Lines are plain, uncolored, and appended. History is never cleared, so the new shell appears below the old output.

### The banner (Mac app, the other Mac, browser, iPhone)

In the tab, over the top of the terminal, where "Session ended" already appears. It takes no space, so the terminal grid doesn't change. No dismiss button.

| State | May this viewer type? | Banner |
|-------|----------------------|--------|
| lost | yes | **SSH connection lost.** [**Reconnect**] |
| lost | no (read-only capability) | **SSH connection lost.** |
| connecting | either | none. `Connecting to {server}…` in the terminal carries the state, and nothing covers the prompts |
| gone | either | **SSH connection lost. This tab can't reconnect.** |
| up | either | none |

- "May type" is the existing rule (`canWrite !== false`). Shares Portty makes today can all type; a read-only view exists only with a capability without write.
- One banner at a time, in this order: session ended or sharing stopped; the viewer's own **Connection lost — reconnecting…** (its link to the host Mac, which hides Reconnect because a press couldn't arrive); SSH lost or gone; then the paste, path and port notices.
- An inactive tab shows its banner when it becomes visible. On the iPhone the key bar stays as it is; its Return key also reconnects.
- `portty attach`: the line only. Return reconnects; the detach key works as always.

### Pressing

1. The press sends a **reconnect request, never a Return**. The host acts on it only while the state is lost and the viewer may type; in every other state it drops it. This is the contract that keeps a late press out of a live shell.
2. The button is disabled at once. The banner leaves when the state changes to connecting.
3. Portty confirms the connecting state with its service, then discards pending input, then starts ssh. So a second press, or a typed Return racing the button, never reaches ssh or the new shell.
4. Terminal line: **Connecting to {server}…** (with ` port {port}` as in Phase 28).

Two people pressing, or typing Return, start one connection. Both see the same line and both lose the button. No message about who pressed.

### While connecting

ssh's prompts, saved sign-in lines (section 4) and errors appear in the terminal as usual. Any viewer who can type can answer. Ctrl-C gives up and returns to lost.

On success the state is up, there is no banner, and the new shell is below. Rename and history are unchanged, and so is the share unless the server is another one (28-UI-SPEC, section 5). `{server}` in the Share popover and in the End Session confirm is updated to what was just connected to.

### Failed again (default: offer it again)

Refused, unreachable, wrong password, cancelled, changed host key: ssh's message, then

> **Portty: couldn't reconnect. Press Return to try again.**

State returns to lost and the button is back. The tab does not close on Return: the session had worked, so its history is kept until End Session. No automatic retry, no countdown, no limit.

### Connection edited, deleted or unreadable meanwhile

Reconnect reads the saved connection (or `~/.ssh/config` host) at the moment of the press.

| At the press | Terminal line | State after |
|--------------|---------------|-------------|
| Edited | only `Connecting to {server}…` with the new details. If that is another server, sharing stops first (28-UI-SPEC, section 5) | connecting |
| Saved connection deleted | **Portty: this connection was deleted, so this tab can't reconnect.** | gone |
| Config alias no longer listed (file read in full) | **Portty: {alias} is no longer in ~/.ssh/config, so this tab can't reconnect.** | gone |
| Saved connections file can't be read | **Portty: couldn't read your saved connections. Press Return to try again.** | lost |
| Record now invalid | **Portty: the saved connection isn't valid. Fix it on the Mac running this tab, then press Return to try again.** | lost |
| Key file missing and no saved key | **Portty: the key file for this connection isn't on this Mac. Press Return to try again.** | lost |
| Portty's own program can't be started, for example while an update replaces it | **Portty: couldn't start the connection. Press Return to try again.** | lost |

Apart from the config file's standard name, these lines name no path, because browser and iPhone viewers see them. In the **gone** state Return does nothing. A browser or iPhone viewer leaves by closing the view; the tab itself is ended in Portty on the Mac running it.

A read-only viewer sees the same terminal line, though Return does nothing for them (accepted: Portty makes no read-only shares today).

### Sidebar

A lost or gone SSH session row gets the trailing hint **disconnected** (`.sidebar__row-hint`), before the Shared icon, read as part of the row's name; row `title` **SSH connection lost**. The word goes while connecting. The row, its place, menu and tab are unchanged; names ellipsize first. Clicking the connection row goes to the session as before; **Connect in New Tab** stays. No mark on the tab itself and none in other Macs' **Other Macs** list (default).

### End Session on a lost tab

Lost or gone only; in other states Phase 28's body stands.

- Title **End “{session}”?**
- Body **The tab and its history will be removed. This can't be undone.** plus the existing attached-viewers line when shared.
- **Cancel** (focused), **End Session**.

Close Tab still only detaches.

---

## 2. The question to save

### When

Right after a sign-in that worked, on a first connect or a Reconnect, when that sign-in gave Portty something savable that isn't already saved: a secret the user typed and the server accepted, or a key file that signed in. A refused saved item alone never raises the question. A password counts only when it answered ssh's own password prompt or a server question that is exactly “Password:”, the only two places a saved one is used. Saved connections only; a `~/.ssh/config` host is never asked (owner). Never after a failed sign-in, never for a one-time code, a host-key answer, or a jump host's question, and never for a wrong earlier attempt.

### Where

The existing `.banner-stack` above the terminal, info variant, in the Portty app only: on the Mac running the tab and on the owner's other Mac, and only while that session's tab is the active one (otherwise it waits). It pushes the terminal down instead of covering it, so the prompt stays visible. It never takes focus; keystrokes keep going to the terminal. **Browser and iPhone never receive it**, and `portty attach` doesn't show it.

### Wording

On the Mac running the tab, "where" is **in the Keychain on this Mac**. On the other Mac it is **in the Keychain on {mac}, the Mac running this tab**.

| Signed in with | "Offer to save" setting | Message | Save button |
|----------------|-------------------------|---------|-------------|
| Password (typed) | either saving choice | **Save the password for “{session}” {where}?** | **Save Password** |
| Key passphrase | Passwords | **Save the key passphrase for “{session}” {where}?** | **Save Passphrase** |
| Key passphrase | Passwords and Key | **Save the private key and its passphrase for “{session}” {where}?** | **Save Key** |
| Key without passphrase (the connection's key file) | Passwords and Key | **Save the private key for “{session}” {where}?** | **Save Key** |
| Key without passphrase, or ssh agent | Passwords | no question | |
| Passphrase and password | either | **Save the password and key passphrase for “{session}” {where}?** (with key: **the password, private key and passphrase**) | **Save Both** (with key: **Save All**) |
| Password typed, and the saved one was refused or was for other details | either | **Replace the saved password for “{session}” {where}?** | **Replace Password** |
| Passphrase typed, and the saved one didn't open the key or was for other details | either | **Replace the saved key passphrase for “{session}” {where}?** (with a saved key: **Replace the saved private key and its passphrase…**) | **Replace Passphrase** (**Replace Key**) |
| Key file signed in, and the saved key was for other details | Passwords and Key | **Replace the saved private key for “{session}” {where}?** | **Replace Key** |
| Both typed, and at least one is a replacement | either | **Replace what's saved for “{session}” {where}?** | **Replace Saved Sign-In** |

Portty asks about the private key only when it knows which one signed in. ssh may offer several keys, and a passphrase question alone doesn't prove which key the server took, so the plan must show how this is known; when it isn't, there is no question about the key.

### Saying no, and not nagging

Actions after the Save button, in this order:

- **Never for This Connection**: sets the connection's **Offer to save** to Never. Not shown on the Replace question.
- Dismiss (X), `aria-label` and `title` **Not Now**: no more questions for this tab, including after Reconnect (default). The next new tab asks again.

No checkbox, no sheet, no default answer. Ignoring it saves nothing.

The first answer from either Mac wins and the banner leaves both. It also leaves, saving nothing, when the link drops, the session ends, or after 10 minutes (default); Portty then forgets the typed secret.

### After Save

| Outcome | Banner |
|---------|--------|
| Saved | **Saved in the Keychain on this Mac.** / **Saved in the Keychain on {mac}.** Leaves after 6 seconds |
| Keychain locked | warning: **Couldn't save: the Keychain on {this Mac / mac} is locked. Unlock it, then try again.** Save button stays |
| Other write error | warning: **Couldn't save to the Keychain on {this Mac / mac}. Nothing was saved.** Save button stays |
| Key Portty can't use from the Keychain | warning: **Portty can't use this kind of key from the Keychain, so the key wasn't saved.** |
| Other Mac can't reach the host | warning: **Couldn't reach {mac}, so nothing was saved.** |
| Question had already expired, or another sign-in was saved for the connection since: that one stays | **It's too late to save this one. Portty asks again at the next sign-in.** |

While the save runs, the buttons are disabled. Error text from another Mac is never rendered; the banner picks fixed copy by code.

---

## 3. Connection sheet and confirms

### New field: "Offer to save"

Below Authentication (and Key file), above the footnote. Label **Offer to save**, the same segmented radiogroup as Authentication.

| Choice | Caption |
|--------|---------|
| **Passwords** (default) | **After a sign-in that works, Portty asks whether to save the password or key passphrase.** |
| **Passwords and Key** | **Also offers to save the private key you signed in with.** With Authentication set to **Password**: **Keys aren't used while Authentication is Password.** |
| **Never** | **Portty won't ask. Anything already saved is still used until you remove it.** |

The choice only controls what Portty asks. Saving is off until the user presses a Save button. It is saved with **Save Connection**; **Duplicate…** copies the choice, never the secrets.

Phase 28's two captions that say ssh asks in the tab end with **, unless it's saved** when something is saved.

Footnote replaces Phase 28's (29-04: the first sentence is gone and nothing replaces it): **Other options, such as ProxyJump, come from ~/.ssh/config.**

The sheet body scrolls if the window is too short; title and buttons stay.

### What is saved now (Edit Connection only)

Under the field, one line and one button. No secret, length, key fingerprint or reveal control.

| Case | Line | Button |
|------|------|--------|
| Nothing saved | **Nothing is saved for this connection.** | none |
| Something saved | **Saved on this Mac: {list}, for {target}.** `{list}` from **password**, **key passphrase**, **private key** | **Remove…** |
| Saved for details that differ from the stored record | the line above, plus **Those details have changed, so Portty asks again.** | **Remove…** |
| Still being read | nothing | |
| Keychain locked or unreadable | **Couldn't check what's saved: the Keychain on this Mac is locked or didn't answer.** | none |

With a saved key, Phase 28's missing-file caption reads **No file at this path on this Mac. The saved key is used.**, and the connection is not refused.

**Remove…** removes everything saved for the connection (default: one button, not one per kind), at once, not waiting for Save Connection.

- Title **Remove what's saved for “{name}”?**
- Body **The saved {list} {is/are} removed from the Keychain on this Mac. Portty asks again at the next sign-in.** With a key, add **Your key files aren't touched. If a key file is gone, this removes Portty's only copy.**
- **Cancel** (focused), **Remove Saved Sign-In** (destructive). Both disabled while it runs.
- Failure: **Couldn't remove it: the Keychain on this Mac is locked or didn't answer. Unlock it, then try again.**

A running session is unaffected. Focus returns to the sheet, on **Offer to save**.

### Delete Connection

Phase 28's body, then, as applicable:

| Case | Added sentence |
|------|----------------|
| Something saved | **The saved {list} in this Mac's Keychain {is/are} also removed.** With a key, add **If a key file is gone, this removes Portty's only copy.** |
| Keychain can't be checked | **Anything saved for it in this Mac's Keychain is also removed.** |
| Sessions running | after the running sentence: **If one loses its connection, it can't reconnect.** |

If the Keychain removal fails, nothing is deleted: **Couldn't delete the connection: its saved sign-in couldn't be removed from the Keychain. Unlock the Keychain, then try again.**

No iCloud control, caption or wording anywhere. Phase 32 adds them.

---

## 4. In the tab: saved sign-in and failures

Askpass relays ssh's questions for connections that may save or have something saved. A relayed question looks like ssh's own: same text (control characters removed), typed input not echoed except the host-key answer, waits as long as ssh does. This replaces Phase 28's "Portty never answers a prompt" for saved items only.

Each line below is printed once per attempt, on its own row. After a failure ssh's question follows and the user types as usual. A saved item is tried once, never in a loop, and never deleted because of a failure.

| Situation | Line |
|-----------|------|
| Using a saved item | **Portty: signing in with the saved password.** (or **key passphrase**, **private key**) |
| Server rejected the saved password | **Portty: the server didn't accept the saved password. Type it here.** |
| Saved passphrase doesn't open the key | **Portty: the saved passphrase doesn't open this key. Type it here.** |
| User, host, port or jump host differ from what it was saved for | **Portty: this connection's details changed since the sign-in was saved, so the saved one isn't used.** |
| Keychain locked, or no answer in time | **Portty: the Keychain on the Mac running this tab is locked or didn't answer. Type it here.** |
| Keychain item can't be read or used | **Portty: couldn't use the saved sign-in from the Keychain. Type it here.** |
| The server took none of the keys, a saved one among them, and the sign-in failed | **Portty: the server didn't accept the saved private key. Remove it in Edit Connection to use other keys.** |
| A server's own question | The saved password answers it once, only when it is exactly “Password:”. Any other question is typed in the tab |
| A jump host's question | Always typed in the tab. A saved item never answers it; if Portty can't tell whose question it is, it counts as a jump host's |
| Portty can't relay a question | ssh's question, unchanged, typed in the tab. Never an empty answer |

A Keychain read never waits on a system dialog: it times out to the locked line. A rejected saved key has no line of its own; ssh goes on to its next method.

### Older Portty on one side

| Case | What the user gets |
|------|--------------------|
| Older Mac app or browser page viewing a newer host | The terminal lines; Return reconnects. No button, no question |
| Newer viewer, older host | No button, no question; the host behaves as before |
| This Mac's background service older than the app | Lines and Return work; no button and no question. **Remove…** and the saved line are replaced by **Portty's background service on this Mac is too old to manage saved sign-ins. Relaunch Portty to update it.** |
| Tab opened before an update | Reconnect behaves like a new tab's; nothing to say |

No version warning is shown to viewers.

---

## Copywriting Contract

| Element | Copy |
|---------|------|
| Primary CTA | **Reconnect**; **Save Password** / **Save Passphrase** / **Save Key** / **Save Both** / **Save All** / **Replace Password** / **Replace Passphrase** / **Replace Key** / **Replace Saved Sign-In**; **Save Connection** (existing) |
| Empty state | **Nothing is saved for this connection.** (sheet) |
| Error states | Section 1 failure lines, section 2 outcomes, section 4 lines: each says what happened and what to do |
| Destructive confirmations | **Remove Saved Sign-In**, **Delete Connection**, **End Session**, sections 1 and 3 |

Sentence case for text, title case for buttons and titles, "Can't" / "Couldn't", no exclamation marks. Typographic quotes around names, `…` as one character.

---

## 5. Keyboard, focus and VoiceOver

| Surface | Keyboard | Focus | VoiceOver |
|---------|----------|-------|-----------|
| Lost link | Return in the terminal reconnects. No new shortcut | Appearing moves nothing. A press on the button leaves or puts focus in the terminal on Mac and desktop browser, so a password can be typed; on touch, focus is left alone so the keyboard doesn't jump up. Activating the button from the keyboard must deliver no Return to the terminal, held key included | Banner is `role="status"`, polite; button named **Reconnect**. Terminal lines read by existing terminal behavior |
| Sidebar word | none | none | Part of the row's name |
| Save question | Buttons reachable with Tab from outside the terminal and with Full Keyboard Access. No shortcut (default): the terminal keeps Tab and Return | Never takes focus. A mouse press doesn't pull focus from the terminal. When the banner leaves and held focus, focus goes to the terminal | `role="status"`, polite; message includes the session and the Mac. Dismiss is named **Not Now** |
| Sheet field | Arrow keys in the radiogroup; one tab stop | Unchanged order, after Key file | Group labelled **Offer to save**, caption tied to it |
| Saved line and Remove | Tab to **Remove…** | Confirm focuses Cancel; Esc closes the confirm only, not the sheet | Button described by the saved line |
| Confirms | Existing `useDialogFocus` behavior | Existing | Existing |

Focus rings are the existing 3px ones. State is always words; nothing relies on color.

---

## 6. Deliberately left out

Automatic reconnect, countdown or retry limit. A notification or tray mark for a lost link. A tab-bar mark, and link state in other Macs' sidebar lists. Saving from a browser, iPhone or `portty attach`. Typing a password into the sheet, showing or copying a saved secret, exporting a saved key. Per-kind removal. Saving for config hosts or jump hosts. One-time codes. A list of all saved credentials in Settings. Choosing the keepalive interval. Every iCloud control (Phase 32).

---

## Data the UI needs (for the planner)

- Link state (up, lost, connecting, gone) in session meta, replay meta, the local session list and the update handoff. A new request type for Reconnect that older hosts drop.
- The save question (kinds, replace or new, id) goes only to the Mac apps, never on anything a browser or iPhone page receives; the answer returns the same way. No secret is ever part of either.
- Per connection: the **Offer to save** value (part of the record), and from the Keychain only the kinds saved and the target they were saved for.
- The `.banner-stack` render condition in `App.tsx` must include the save banner.

---

## Decisions made here (default; the owner may change)

| Decision | Choice | Why |
|----------|--------|-----|
| Button wire format | A request the host checks, not a typed Return | A stale button can't press Enter in a live shell |
| Banner while connecting | None | It would cover prompts after a cleared screen |
| Failed Reconnect | Offered again; tab kept | A rebooting server shouldn't cost the history |
| Deleted connection | Tab kept, End Session closes it | A second person's Return must not discard history |
| "No" to saving | Not Now (this tab) and Never for This Connection | Two clear answers, no setting to hunt for |
| Key choice | In the sheet; the question has one Save button | Fewest controls (owner) |
| Removal | One Remove for everything saved | One button covers CRED-05 |
| Sign-in line | Printed when a saved item is used | Explains a sign-in nobody typed |

---

## UI Considerations

| Category | Element | Status | Resolution |
|----------|---------|--------|------------|
| loading | reconnect in flight | covered | Connecting state, button gone, further presses dropped |
| error | failed reconnect, deleted or unreadable connection | covered | Section 1 tables |
| error | Keychain locked, rejected, changed details, write failure | covered | Sections 2, 3, 4 |
| partial | older app, service or viewer | covered | Section 4 table |
| zero-one-many | viewers pressing or answering; saved kinds | covered | First wins; `{list}` wording |
| permission | read-only view, browser, iPhone | covered | No button without write; no save question |
| long-text | session and Mac names in banners, sheet line | covered | Banners and captions wrap; rows ellipsize |
| populated | light and dark, iPhone banner size | backstop | VM look in both appearances and a phone-size view |
| populated | banner resize while a full-screen program runs, save question on screen | backstop | VM row |
| error | stray Return: two presses, stale button, keyboard activation | backstop | Automated test plus VM row |
| partial | a tab opened before an update signs in with a saved item on Reconnect | unresolved | Needs the VM; the approach is unproven |
| loading | real cut and sleep reaching "lost" within about a minute | unresolved | Needs the VM; keepalive choice is in the plan |

---

## Registry Safety

| Registry | Blocks Used | Safety Gate |
|----------|-------------|-------------|
| none | none | not applicable: no shadcn, no third-party registry, no new package |

---

## Owner answers (2026-12-28)

- Saving is offered only for connections saved in Portty, never for `~/.ssh/config` hosts.
- Saving the private key too is chosen in the connection's settings; the question has one Save button.

---

## Checker Sign-Off

- [x] Dimension 1 Copywriting
- [x] Dimension 2 Visuals
- [x] Dimension 3 Color
- [x] Dimension 4 Typography
- [x] Dimension 5 Spacing
- [x] Dimension 6 Registry Safety
- [x] Dimension 7 Inventory Provenance

Visual anchors: in a lost tab, the Reconnect button; in the question, the Save button; in the sheet, Save Connection.

**Approval:** checked 2026-12-28; four blocking findings and nine flags fixed in this document. Owner's two answers above.
