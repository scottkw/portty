---
phase: "32"
slug: "icloud-sync-and-v3-0-0-release"
status: approved
shadcn_initialized: false
preset: none
created: "2026-12-29"
---

# Phase 32: UI Design Contract

> Visual and interaction contract for sharing saved connections, and chosen sign-ins, between the owner's Macs through iCloud. It extends the 28 to 31 UI-SPECs (30 and 31 are approved, not built; treated here as existing). Anything not said here stays as they have it.

**Sources:** `32-CONTEXT.md` (locked), ROADMAP "Phase 32", REQUIREMENTS SYNC-01..05, SIGN-03 and REL-03, `27-RESULTS.md`, `29-RESULTS.md`, the 28 to 31 UI-SPECs, the code (`SettingsSheet`, `ConnectionSheet`, `ConnectionsGroup`, `RegenerateKeyModal`, `signInCopy.ts`, `App.tsx`, `catalog.go`, `signin.go`, `internal/keychain`), and Apple's documentation, cited as [A1] to [A8] at the end.

**UI surface:** one group in Settings with a switch, a status and one button; one switch per saved sign-in in the connection sheet; two question dialogs; one confirm; changed lines in two existing confirms; two row hints and one menu item in the sidebar; two kinds of banner. No new pane, token, icon or package.

**Reading this document.** "default" marks a choice made here that the owner hasn't made. Placeholders: `{name}` the connection's shown name, `{n}` a number, `{date}` in the Mac's format, `{kind}` **password**, **key passphrase**, **private key** or **private key and its passphrase**, `{list}` several of them as `signInCopy.ts` joins them, `{target}` as in 29. Every counted text has a singular form.

**Words used throughout.**
- **iCloud copy:** the connection list in iCloud key-value storage. No secret is ever in it.
- **iCloud Keychain:** where a synced sign-in is. It is separate from the iCloud copy.
- **This Mac's own copy:** the Keychain item Phase 29 saves. It never leaves the Mac.
- **Deletion:** the record that stays, without the server's details, when a connection is deleted. **A deletion wins over any edit** (SYNC-02).

---

## Design System

| Property | Value |
|----------|-------|
| Tool | none. React + plain CSS in `frontend/src/style.css` |
| Preset | not applicable |
| Component library | none (hand-written components) |
| Icon library | `@heroicons/react`, `24/outline`; only `XMarkIcon`, already used in banners |
| Font | `--hub-font-ui` |

### Existing pieces reused (not a design-system inventory; non-exhaustive)

| Piece | Used for |
|-------|----------|
| `Row`, `Switch` (`saving`, `blocked`, `describedBy`), `.settings-group`, `.settings-sheet__footnote`, `.settings-sheet__error` | The iCloud group |
| `.ts-status`, `.ts-status__dot--ok`, `--warn` | Sync status: a word, with a dot beside it |
| `.connection-sheet__saved`, `.connection-sheet__caption`, `.dialog__error` | Sign-in switches in the sheet |
| `RegenerateKeyModal` | Remove from iCloud; Remove Saved Sign-In; Delete Connection; the changed-while-open question |
| 31's `EditQuestionDialog` (two or three buttons) | The two sign-in questions |
| `.banner--info`, `.banner__action`, `.banner-stack` | Sync turned itself off; a connection deleted on another Mac |
| `.sidebar__row-hint`, `ContextMenu` | The hints and the menu item of section 5 |

No new component. New CSS classes, if any, start with `sync-`.

---

## Spacing, type and color

**Spacing:** inherited: 4, 8, 12, 16, 24. Exceptions: none. A sign-in switch row in the sheet: the switch's own 22px height, 8px above it, 8px between label and switch, the switch at the right edge.

**Type:** 30's sizes and weights; three of them are used.

| Role | Size / weight / line | Used for |
|------|----------------------|----------|
| Label | 11 / 600 / 14 | Group heading **iCloud** |
| Caption | 12 / 400 / 16 | Descriptions, status, captions, banner |
| Body | 13 / 400 / 18 (600 for titles) | Row labels, switch labels, dialogs, buttons |

**Color:** existing tokens only; Light and Dark follow the system live.

| Role | Token | Usage |
|------|-------|-------|
| Dominant (60%) | `--color-window` | Settings, sheet, dialogs |
| Secondary (30%) | existing group and toolbar surfaces | Settings group, banner |
| Accent (10%) | `--color-accent`, `--color-selection-fill` | Only: a switch that is on, the primary button of a dialog, the focus ring |
| Destructive | `--color-destructive` | Only: **Remove from iCloud**, **Remove for All Macs**, **Overwrite**, and the existing **Remove Saved Sign-In** and **Delete Connection** |

Green dot: only when something from another Mac has really arrived. Amber: something needs attention. No dot: off, or nothing known yet. The state is always a word as well. No new motion.

Focal points: in Settings, the switch and its status; in a question, the button with the focus.

---

## 1. Settings: the iCloud group

General, a group of its own headed **iCloud**, right before **Plugins** (default).

```
iCloud
+----------------------------------------------------------------+
| Sync connections with iCloud                             ( o)  |
| Names, server addresses, user names, key file paths and …      |
|----------------------------------------------------------------|
| Status                                               (o) On    |
| The last change from another Mac arrived on …                  |
|----------------------------------------------------------------|
| Copy in iCloud                         [ Remove from iCloud… ] |
| Each Mac keeps its own list.                                   |
+----------------------------------------------------------------+
  If you edit a connection on two Macs before they sync, …
```

| Part | Copy |
|------|------|
| Switch label | **Sync connections with iCloud** |
| Description | **Names, server addresses, user names, key file paths and sign-in choices are shared with your other Macs that use the same Apple Account. Passwords and keys stay on this Mac, unless you turn them on in a connection's settings.** |
| Status | Label **Status**, then the word and the explanation from section 2 |
| Third row, only when this Mac sees a copy in iCloud, whether sync is on or off. Hidden while Portty remembers an Apple Account from turning sync on and the present one is another or none: it can't say whose copy it sees | Label **Copy in iCloud**, description **Each Mac keeps its own list.**, button **Remove from iCloud…** |
| Footnote, always | **If you edit a connection on two Macs before they sync, the newest edit wins and everything in the earlier edit is lost. A deletion always wins, also when you turn sync on again later. Known hosts, ~/.ssh/config, key files and Portty's settings aren't synced.** |

### Turning it on

- Off by default. The switch acts at once and asks nothing (default): the description beside it says what is shared.
- At a first turn-on both lists are kept in full. The same server saved on both Macs becomes two rows, each with the sign-in of the Mac it came from. Nothing is combined and nothing marks them (default); the user deletes one if they like.
- Turning it on again after a pause merges the same way: for each connection the newest edit wins, and deletions made on another Mac meanwhile take effect here as in section 5, with its question for a private key.
- The row list may change while the user looks at it. The selected row and the focus stay on the same connection; if that row goes, the focus moves as it does after Delete Connection.
- If the choice can't be stored: the switch goes back, **Couldn't change iCloud sync: {reason}.**

### Turning it off

At once, without a question. This Mac keeps its list, the iCloud copy isn't removed, and the other Macs aren't told. Sign-ins in iCloud Keychain stay as they are.

---

## 2. Sync status

One state at a time; the first row that applies wins. **In no state does Portty change or delete a local connection because iCloud is empty or unreachable.** Every connection works as before in all of them.

| # | Case | Word | Explanation | Dot |
|---|------|------|-------------|-----|
| 1 | Connection list unreadable, or from a newer Portty | **Paused** | **This Mac's connection list can't be used, so nothing is synced. See Connections in the sidebar.** | amber |
| 2 | iCloud data blocked by management | **Blocked** | **This Mac's management doesn't allow apps to use iCloud. Your connections work as before.** | amber |
| 3 | Off: another Apple Account | **Off** | **This Mac now uses another Apple Account, so sync was turned off. Turning it on puts this Mac's connections in that account's iCloud.** | none |
| 4 | Off: the iCloud copy was removed, here or on another Mac | **Off** | **Removal of the copy in iCloud was asked for on {date}. This Mac kept its connections.** | none |
| 5 | Off | **Off** | With a copy: **The copy in iCloud isn't removed.** Without: **No copy seen in iCloud.** | none |
| 6 | On, no iCloud identity | **Waiting for iCloud** | **iCloud isn't available on this Mac. Check in System Settings that you're signed in and iCloud Drive is on. Your connections work as before.** | amber |
| 7 | On, not everything fits | **Partly synced** | **iCloud has no room for {n} connections, so they stay on this Mac.** | amber |
| 8 | On, records refused | **Partly synced** | **Portty can't use {n} connections in iCloud. They aren't valid, or they come from a newer Portty. Check for an update.** | amber |
| 9 | On, nothing has come from another Mac | **On** | **Nothing has arrived from another Mac yet. Turn sync on there too and keep Portty open; it can take a few minutes. If nothing comes, check that iCloud is allowed for Portty in System Settings on both Macs.** | none |
| 10 | On, something has come | **On** | **The last change from another Mac arrived on {date}.** | green |

- Row 2 with sync off: the switch is `blocked`, with the explanation as its description. With sync on it can always be turned off.
- Row 4 gives way to row 5 once a copy is seen again.
- Row 6, when sync was turned on without an iCloud identity and none has been seen since: **iCloud isn't available on this Mac. Check in System Settings that you're signed in and iCloud Drive is on. Syncing starts once this Mac is signed in, with the Apple Account it then uses. Your connections work as before.**
- Row 7: connections already in iCloud go on syncing. If only the system's quota notice says so and Portty can't count: **iCloud has no room for more connections, so some changes stay on this Mac.**

### What Portty can really tell

| Case | Can Portty tell? | So |
|------|------------------|----|
| Off, list unusable, record refused, own size limit | Yes, its own knowledge | Exact text |
| Blocked by management | Probably, by reading the managed setting `allowCloudDocumentSync`. Security guides read its Keychain sibling this way [A7] | Row 2; fact 1. If not: row 6 or 9 |
| Signed out, or iCloud Drive off | Not apart. Apple's identity token stands for iCloud Drive and is empty when "iCloud is unavailable or there is no logged-in user" [A3] | One text naming both, row 6; fact 2 |
| iCloud switched off for Portty alone | Not known; Apple documents no way | Row 9 names it as a thing to check; fact 2 |
| Other Mac offline, sync off there, Portty closed there | No | Row 9 or 10 |
| Whether this Mac's changes have reached iCloud | No. Apple: `synchronize` "doesn't force the system to write new keys and values to iCloud" [A2] | Never claimed. No "synced", "up to date" or "last synced" anywhere |
| When something from another Mac arrived here | Yes: a newer record appeared that this Mac didn't write | The date in row 10. It says nothing about the other direction |
| iCloud Keychain off | No public way found | Caption in section 4; fact 5 |

Sync runs while Portty is open, also when it is hidden in the menu bar. Portty reads iCloud when a notice arrives, at launch and when the window gets the focus (Phase 27 saw no notice on one Mac).

### When sync turns itself off

Only rows 3 and 4 do that. A `.banner--info` appears once on that Mac, stays until dismissed or used, and survives a restart (default):

- **iCloud sync is off: another Mac asked to remove the copy in iCloud. This Mac kept its connections.**
- **iCloud sync is off: this Mac now uses another Apple Account. This Mac kept its connections.**

Button **Settings…** opens General with the focus on the switch. The Mac where **Remove from iCloud** was pressed shows no banner. Every other state shows only in Settings.

---

## 3. Remove from iCloud

`RegenerateKeyModal`, destructive.

| Part | Copy |
|------|------|
| Title | **Remove your connections from iCloud?** |
| Body | **This turns sync off on this Mac now, and on each other Mac when it next hears from iCloud. Each Mac keeps the connections it has, but changes that haven't reached your other Macs yet won't get there. A Mac that has just turned sync on may stay on and put its list back. Sign-ins in iCloud Keychain aren't removed.** |
| Added when iCloud holds connections this Mac doesn't have | **{n} connections in iCloud aren't on this Mac. They're lost unless another Mac has them.** |
| Last line | **A note without names or addresses stays in iCloud, so a Mac that was offline turns sync off too.** |
| Buttons | **Cancel** (focused, Esc) · **Remove from iCloud** (**Removing…**) |
| Failure, in the dialog | **Couldn't remove the copy: iCloud isn't available right now. Nothing was changed.** |

**Result here:** the switch goes off, status row 4, the third row disappears, the focus goes to the switch. Portty can't know when iCloud has carried it out; if this Mac is offline, that is later (fact 3).

**How the other Macs are kept from putting it back.** No clock decides anything. Each time a Mac turns sync on it makes a new random **turn-on ID**, keeps it, and writes it to iCloud. The button deletes every record and adds a **marker**, one key of its own per removal, that names the turn-on IDs this Mac has seen. A Mac turns sync off if any marker names its current turn-on ID; all others mean nothing to it. A marker's date is only shown. Old markers stay for good: they are tiny and hold no names or addresses, and no Mac can know whether one that was offline still needs them.

| Situation on another Mac | What happens |
|--------------------------|--------------|
| A marker names its turn-on ID | Turns its own sync off, keeps its whole list, shows the banner. If iCloud holds no turn-on ID that is missing from all markers, nobody has started again: it also removes the records it had still sent |
| No marker names it: turned on again later, or turned on without the other Mac knowing yet | Stays on, leaves the markers and writes its records again. The copy is back, and **Copy in iCloud** shows it on every Mac that sees it |
| Sync was off already | Nothing, no banner |
| User turns sync on again, anywhere | A new turn-on ID, which no earlier marker names. Lists merge as in section 1. Every other Mac needs its switch turned on too |

An old marker never deletes a record and never makes a Mac ignore one. A record deleted too early is written again by any Mac that is on, because its own list counts. Deletions are remembered on each Mac, so a connection deleted before the removal stays deleted after sync is turned on again.

---

## 4. Sign-ins in the connection sheet

Only in **Edit Connection**, under the existing "Saved on this Mac" line. The question after a sign-in, its texts and its buttons don't change, and it saves to this Mac only (locked).

```
Saved on this Mac: password and private key, for deploy@shop.  [Remove…]
Sync password with iCloud                                       ( o)
Sync private key with iCloud                                    (o )
Uses iCloud Keychain, which must be on on each Mac. …
```

| Part | Copy |
|------|------|
| Saved line, own copies | As today: **Saved on this Mac: {list}, for {target}.** |
| Saved line, in iCloud Keychain | **In iCloud Keychain: {list}, for {target}.** Both sentences when both apply |
| Nothing in either | As today: **Nothing is saved for this connection.** |
| Switch, one per kind that is saved | **Sync password with iCloud** · **Sync key passphrase with iCloud** (for a key file) · **Sync private key with iCloud**, or **Sync private key and its passphrase with iCloud** when both are saved |
| Caption under the switches | **Uses iCloud Keychain, which must be on on each Mac. Portty can't check that. A switch works at once, even if you cancel this sheet. If you turned the same one on on another Mac, wait until it shows here: turning it on too early can replace the other Mac's.** |

**When a switch is there:** the connection is synced and that kind is saved here, or that kind is in iCloud Keychain. With sync off, or for a marked or kept connection (section 5), and nothing in iCloud Keychain, the sheet looks as it does today: the other Macs wouldn't have the connection. A sign-in saved for other details gets no switch, unless it is already in iCloud Keychain. A switch that is on can always be turned off. For a marked or kept connection only such a switch shows, and once it is off it goes: the Mac that deleted the connection takes its items out of iCloud Keychain, so nothing may be turned on for it.

### A private key and its passphrase are one

A saved private key and its passphrase share one switch, and every action here takes both or neither. A passphrase is only ever used with the key it was saved with. While this Mac has its own private key, neither the key nor its passphrase is ever updated by itself, and a passphrase that is in iCloud Keychain without a key is neither used nor given a switch here; the saved line, **Remove…** and Delete Connection still name it.

### States of one switch

| Own copy | In iCloud Keychain | Switch | Used for signing in | Extra line |
|----------|--------------------|--------|---------------------|------------|
| yes | no | off | own copy | |
| yes, switch was turned on here | yes | on | iCloud's. An own password is updated after iCloud's has worked, and so is a key file's passphrase when no own private key is saved here. An own private key and its passphrase never are | |
| yes, a private key, switch was turned on here | yes, but another Mac replaced it or its passphrase | off | own copy | **Another Mac replaced the {kind} in iCloud Keychain. This Mac still uses its own.** Turning the switch on asks which one to keep |
| yes, not turned on here | yes | off | own copy | **This Mac uses its own {kind}, not the one in iCloud Keychain.** |
| no | yes: it came from another Mac | on | iCloud's | |
| yes, switch was turned on here | no longer | off | own copy | **The {kind} isn't in iCloud Keychain now. This Mac uses its own copy.** |

- **Turning on keeps this Mac's own copy.** Signing out of iCloud or turning iCloud Keychain off may take synced items away; the Mac where the user saved a sign-in must still work (SYNC-05).
- A Mac that only received a sign-in has no own copy and makes none by itself, so a removal really removes it there (default).
- Portty never puts a sign-in back in iCloud Keychain by itself.
- A synced sign-in answers only for the exact details it was saved for, as today. If they differ on this Mac: **This Mac reaches the server with other details, so Portty asks.**
- A server password changed: the user types the new one, and the unchanged question saves it on this Mac. It replaces nothing in iCloud Keychain, and that switch is then off here. Turning it on asks which one to keep (below), and **Use This Mac's** puts the new one in iCloud Keychain.

### Turning a switch on

| Situation | What happens |
|-----------|--------------|
| Nothing in iCloud Keychain, or the same content | No question. The switch dims while it works, then is on |
| Another one is there | Question, below |
| Keychain locked, or no answer | Nothing changes: **Couldn't turn this on: the Keychain on this Mac is locked or didn't answer. Unlock it, then try again.** |
| iCloud Keychain blocked by management, if Portty can tell (fact 1) | Switch `blocked`: **This Mac's management doesn't allow iCloud Keychain.** |

Question: title **iCloud Keychain has another {kind} for “{name}”**. Body **Use This Mac's replaces the one in iCloud Keychain, for the Macs that use it. Use iCloud's replaces this Mac's copy.** For a private key add **A Mac with its own key keeps it. If a key file is gone, the one replaced may be the last copy.** Buttons **Cancel** (focused, Esc) · **Use iCloud's** · **Use This Mac's**. No button is a default for Return except the focused one.

A Mac with its own private key keeps that key and its passphrase also after **Use This Mac's** elsewhere, until the user turns its switch on there. For a key, both buttons replace key and passphrase together, also when one side has no passphrase. If that fails halfway, the old pair is put back: **Couldn't turn this on: …** as above.

### Turning a switch off

Question: title **Stop syncing the {kind} for “{name}” on this Mac?** Body **This Mac keeps its own copy. Your other Macs can go on using the one in iCloud Keychain. If you remove it there, Macs without their own copy ask at the next sign-in.** For a private key add **A Mac without the key file then can't use this key.**

| Button | Does |
|--------|------|
| **Cancel** (focused, Esc) | Nothing |
| **Remove for All Macs** (destructive) | First makes sure this Mac has its own, readable copy, then removes the item from iCloud Keychain on all Macs |
| **Turn Off Here** (primary) | First makes sure this Mac has its own copy, then uses only that. The other Macs notice nothing |

| Failure | Text |
|---------|------|
| Own copy can't be written or read back | **Couldn't turn this off: the Keychain on this Mac is locked or didn't answer. Nothing was changed.** The switch stays on |
| Own copy is safe, removal failed | **Turned off on this Mac, but the {kind} is still in iCloud Keychain. Your other Macs can use it.** |

Errors stand under the switch in `.dialog__error`, `role="alert"`. Another Mac loses a removed item when it next hears from iCloud; no text promises when.

### Remove…

Takes away everything saved for this connection. With nothing in iCloud Keychain, all as today. Otherwise the body is the existing text for the own copies, if any, plus:

**The {list} in iCloud Keychain {is/are} removed for all your Macs. A Mac without its own copy asks at the next sign-in.** With a key: **If a key file is gone, this may remove the last copy of the key.** instead of the existing sentence about Portty's only copy.

Title, **Remove Saved Sign-In** and the failure text stay. iCloud's items go first. After a failure the sheet reads again what is left and shows it.

### Locked Keychain or old background service

The existing line **Couldn't check what's saved: …** or **Portty's background service on this Mac is too old…** stands alone, with no switches and no **Remove…**.

---

## 5. Delete Connection

The body depends on sync as below; the rest, the title and the buttons stay. A marked or kept connection (below) is deleted as with sync off.

| State | Copy |
|-------|------|
| Portty hasn't found out yet whether sync is on | **Checking…**, and **Delete Connection** can't be pressed. Not for a marked or kept connection |
| Sync off | As today: **This removes the saved connection from Portty. Your ~/.ssh/config and known hosts stay as they are.** |
| Sync on | **This removes the saved connection from Portty on this Mac, and on each other Mac that syncs when it next hears from iCloud, with the passwords saved there. A Mac with its own private key for it asks first. Your ~/.ssh/config and known hosts stay as they are.** |
| Sync off, but it was on before on this Mac | As with sync off, with **If you turn sync on again, it's also deleted on your other Macs that sync, with the passwords saved there. A Mac with its own private key for it asks first.** after the first sentence. Not for a marked or kept connection |
| Own copies here | As today: **The saved {list} in this Mac's Keychain {is/are} also removed.** |
| In iCloud Keychain, sync on | **The {list} in iCloud Keychain {is/are} removed for all your Macs.** |
| In iCloud Keychain, sync off | **The {list} in iCloud Keychain {stays/stay} for your other Macs until then.** Without the sentence above: **… for your other Macs.** |
| Keychain can't be read, sync on | **Anything saved for it in this Mac's Keychain and in iCloud Keychain is also removed.** |
| Keychain can't be read, sync off | As today, plus **Anything in iCloud Keychain stays for your other Macs until then.**, or without **until then** as above |
| A key is among them, or it can't be known, with sync on | **If a key file is gone, this may remove the last copy of the key.** |

Sign-ins go first, then the connection. If one can't be removed, the connection isn't deleted, with today's text.

An item that another Mac turned on can reach this Mac only after the deletion. This Mac goes on looking for 30 days after iCloud has the deletion, under the same Apple Account and with sync on, and removes it then. It can't do that while iCloud Keychain is off here.

### When the deletion arrives on another Mac

This holds for a deletion that arrives now and for an old one that arrives because sync is turned on again.

| That Mac has | What happens |
|--------------|--------------|
| No own private key for the connection | The row goes without a word, with its own password and passphrase. If the Keychain refuses, Portty tries again at the next launch and focus |
| **Its own private key** (also when its switch is on), or Portty can't find out | Nothing is removed. The connection stays, works as before, is no longer synced, and is marked until the user chooses (owner) |

Kept edits of 31 stay in both cases. A key that came only through iCloud Keychain isn't an own one. A Mac with a marked or kept connection still sends the deletion, never the details, so a third Mac that missed it can't put the server back.

**The mark:** the row hint **deleted elsewhere**, tooltip **Deleted on another Mac. This Mac has its own private key for it.** It takes the place of **invalid**. A `.banner--info` asks once:

| Case | Text | Buttons |
|------|------|---------|
| One | **“{name}” was deleted on another Mac. It's still here because this Mac has its own private key for it.** | **Keep on This Mac** · **Delete…** · dismiss |
| Several waiting | **{n} connections were deleted on another Mac. They're still here because this Mac has its own private keys for them. They're marked in the sidebar.** | dismiss |

If Portty couldn't find out, the texts say **may have** instead of **has**. Dismissing decides nothing: the mark stays, also after a restart or with sync off. The row's menu has the same two choices: **Keep on This Mac**, right before **Edit…**, and the existing **Delete…**.

| Choice | Does |
|--------|------|
| **Keep on This Mac** | At once. The connection keeps its details and sign-ins. Its details are never sent to iCloud, and whatever iCloud holds for it is ignored from then on. So the old deletion can't remove it again, and it doesn't come back on the Mac where it was deleted. The hint becomes **not synced**, shown while sync is on |
| **Delete…** | The Delete Connection confirm with today's texts, the sentence about Portty's only copy included. It changes nothing in iCloud |
| Can't be stored | The mark stays: **Couldn't save the choice: {reason}.** in the banner's place |

The sheet of a marked or kept connection shows above its footnote: **This connection was deleted on another Mac, so it isn't synced any more. Duplicate it to share it again. A saved key stays with this one.** Saving it changes nothing about the mark. **Duplicate…** makes a new connection, without sign-ins, as today; that one is synced.

---

## 6. When the other Mac changes something

### The sheet is open

Nothing changes under the user's hands. On **Save Connection**, Portty compares the stored connection with the one the sheet was opened with.

**Changed meanwhile,** and a value really differs: a `RegenerateKeyModal` asks.

| Part | Copy |
|------|------|
| Title | **“{name}” has changed** |
| Body | **It was changed while this sheet was open. Overwriting replaces that change with everything in this sheet. With iCloud sync on, that applies to all your Macs. To see the change, cancel here, then close and reopen the sheet.** |
| Buttons | **Cancel** (focused, Esc) · **Overwrite** (destructive) |

**Cancel** returns to the sheet with everything typed still in it. The same question covers a change made on this Mac, for example **Never for This Connection** in a tab.

**Deleted meanwhile:** the deletion stands. As soon as Portty notices, at the latest on the first **Save Connection**, which then saves nothing, the sheet shows a line above its buttons, `role="alert"`: **This connection was deleted while the sheet was open. Saving makes a new connection with these details, without saved sign-ins.** The sign-in lines and switches go, and the button reads **Save as New Connection**. It saves under a new ID, and the deleted one stays deleted. If this Mac has its own private key, the connection wasn't removed (section 5) and saves as usual.

The check and the write happen in one step, so a change can't slip in between. An open Delete Connection confirm stays valid. A sign-in switch reads the state again before it acts.

### A tab is open

| Change | What the user sees |
|--------|--------------------|
| Edited | The tab goes on. Reconnect uses the new details, as in 29. A sign-in saved for the old details isn't sent to the new ones; Portty asks |
| Deleted, own private key here | The tab goes on and can reconnect; its row says **deleted elsewhere** |
| Deleted otherwise | The tab goes on; its row gets the existing hint **deleted**. After a lost link: the existing **Portty: this connection was deleted, so this tab can't reconnect.** SFTP tabs and editors as in 30 and 31 |
| Sign-in removed | The tab goes on; the next sign-in asks |

No notice names the other Mac: Portty doesn't record which Mac made a change (default).

### The key file isn't on this Mac

The path is one of the synced values, so all Macs share it (default). `~/` stands for each Mac's own home folder.

| Place | Copy |
|-------|------|
| Sheet, sync off | As today |
| Sheet, sync on | **No file at this path on this Mac. Your Macs share this path, so changing it here changes it on all of them.** With a usable saved or synced key add **The saved key is used.** |
| Connect | As today: **Couldn't connect to “{name}”: the key file {path} isn't on this Mac.** with **Edit…** |
| Lost tab | As today |

With a usable key in iCloud Keychain, the connection isn't refused. A key file is never copied to another Mac.

---

## 7. Browser, iPhone, other Macs, release

- No iCloud switch, status, banner or question appears in a browser, on the iPhone, or in `portty` on the command line. A tab that another Mac shows signs in on the Mac that runs it, with that Mac's own copy or its iCloud Keychain; 29's lines in the tab stay.
- The update to v3.0.0 uses today's update window and texts. Sync is off after it, on both Macs. The release adds no screen.

---

## Keyboard and VoiceOver

| Element | Keys | VoiceOver |
|---------|------|-----------|
| Sync switch | Tab, Space | Its label, on or off, then description and status |
| Status | not a tab stop | `aria-live="polite"`: word, then explanation, only when the case changes, not when just the date does. The dot is hidden |
| **Remove from iCloud…** | Tab, Space | The visible text; described by its row |
| Sign-in switches | Tab order: **Remove…**, then each switch, then the sheet's buttons | Label with the kind; described by its extra line and the caption |
| A switch at work | keeps the focus, ignores presses | `aria-disabled` |
| Questions | Tab, Esc = **Cancel**, Return = the button with the focus | Title and body are read; the focus returns to the switch or button. If that is gone, to the saved line's **Remove…**, else to **Offer to save** |
| Banners | not focused by themselves; after a choice the focus goes to the connection's row | `role="status"` |
| Row hints | part of the row | Read after the name, as **invalid** is today |
| **Keep on This Mac** | the row's menu, as today | The visible text |

---

## Copywriting Contract

| Element | Copy |
|---------|------|
| Primary control | **Sync connections with iCloud** (switch); **Save Connection** in the sheet, unchanged |
| Empty state | **Nothing has arrived from another Mac yet. …** (section 2, row 9) |
| Error states | Section 2, sections 3 and 4: what happened, what still works, what to do |
| Destructive confirmations | **Remove from iCloud** (3), **Remove for All Macs** (4), **Overwrite** (6), **Remove Saved Sign-In** (4), **Delete Connection** (5). Never the default; **Cancel** has the focus |

Sentence case for text, title case for buttons and titles, "Can't" / "Couldn't", no exclamation marks, typographic quotes around names, `…` as one character. **Cancel** is a plain dismiss label. A text never says that something was synced, only what Portty has seen.

---

## Locked defaults shown with this design

They follow from `32-CONTEXT.md` and hold unless the owner objects.

| Default | What you notice |
|---------|-----------------|
| Remove from iCloud turns sync off on the other Macs too, each when it next hears from iCloud | Every Mac keeps its list. To sync again you turn it on on each one |
| Deleting a connection while sync is off leaves its synced sign-ins in iCloud Keychain until sync is turned on again on this Mac | The delete question says so |
| The question after a sign-in saves to this Mac only | A new password over a synced one reaches the other Macs only after you turn its switch on again and choose **Use This Mac's** |

---

## Deliberately left out

A Sync Now button. A "last synced" time. A mark for connections that sync normally. Syncing a kept connection again under its old ID. Finding or combining duplicates. A history of changes, undo for a lost edit, merging field by field. A dialog when turning sync on. One switch for all sign-ins. Turning sync on for a sign-in in the question after sign-in (locked). A key file path per Mac. Names of the other Macs. A list of the refused records. Links into System Settings.

---

## Data the UI needs (for the planner)

- **Merge:** a method on `Catalog` under its lock. A deletion beats any live record, whatever the times; between two live ones the newest `updatedAt` wins. An unusable file is never read as an empty list, and nothing is written to iCloud from it. When iCloud holds an older version than this Mac, or none, this Mac writes its newer one again. That also repairs a write made before the first download had finished [A5].
- **`Catalog.Save` revives a deleted ID today.** It must answer "deleted" instead, and the sheet then saves without an ID.
- **Marked and kept connections** keep their ID, so their Keychain items stay valid. A local field that is never sent says "marked" or "kept"; it also holds the deletion's times. This Mac ignores what iCloud has for such an ID, but writes the deletion there whenever iCloud has none or has a live record. Whether an own key exists is asked without reading it, which works with a locked Keychain; any other answer than "none" counts as a key.
- **Same time, different content:** every Mac picks the same record, by comparing the two in one fixed form in which the order of fields doesn't matter. A deletion beats an edit of the same time too. A local record that isn't valid isn't sent.
- **Refused records** stay untouched in iCloud. A record from a newer Portty is never overwritten, also not by a later local edit; an invalid one is, by a later valid edit. The record in iCloud needs its own format version. If this Mac has the connection, it keeps its version.
- **Account:** remember the identity token when sync is turned on, and compare it before every read and write. Without a token nothing is written: Apple keeps changes made while signed out and forwards them at the next sign-in, to whichever account that is [A1]. After an account change the storage holds the new account's data [A4], which must never be merged by itself. One exception: if there was no token when sync was turned on, the first one seen afterwards is remembered then, as row 6 announced; every later one is compared with it.
- **Markers:** one key per removal, never changed or deleted, with a date and the turn-on IDs it covers; one key per turn-on ID, removed when that Mac turns sync off. Two Macs removing at once make two markers, and neither replaces the other. All count towards the 1024 keys.
- **Limits:** Apple allows 1024 keys and 1 MB in all [A1]. Portty stops at 1,000 keys and 900 KB by its own count and doesn't wait for the system's notice. Deleted connections count.
- **Never for This Connection** is an edit of the whole record. Pressed later than an address change on another Mac, it wins and the address change is lost.
- **Sheet:** `SaveConnection` takes the `updatedAt` it was opened with, and answers "changed" or "deleted" instead of writing.
- **Sign-ins:** `SavedSignIn` returns per kind: own copy, "turned on here", in iCloud Keychain, differs, and for a key whether the two are the same. All readable without a secret, so "turned on here" is a readable attribute of the own item. Each write to iCloud Keychain gets a random ID, also readable, and the own item keeps the one it matched; a key's fingerprint wouldn't show a changed passphrase.
- **Key and passphrase** go into iCloud Keychain as one item, so no Mac ever gets half of them. The own items stay two: read both, write both, read both back, and put the old ones back after a failure.
- **Moving secrets:** a switch is turned by the daemon only; the page never gets a secret. For a sign-in the secrets are read by the process that signs in: the daemon's supervisor for a terminal, the app itself for an SFTP tab (as since Phase 30), which then can also bring this Mac's own copy up to date. A write is read back before anything is removed.
- **29's `Replace` list** counts own copies only, or the question would say "Replace" where nothing on this Mac is replaced.
- **A passphrase is tied to its key's path as ssh prints it,** which contains the home folder's name. If the two Macs' home folders differ, a synced passphrase would never fit. Compare paths relative to the home folder.
- **An arriving deletion** removes this Mac's own items unless a key is among them; keep a note of the ones still to do. It never touches iCloud Keychain: the deleting Mac does that, for a deletion made with sync off when sync is turned on again and the deletion is sent.

---

## UI Considerations

Applicable state considerations resolved: 22 covered, 5 backstop, 1 unresolved.

| Category | Element(s) | Status | Resolution / Reason |
|----------|------------|--------|---------------------|
| empty | first turn-on, nothing from another Mac | ✅ covered | Section 2, row 9 |
| empty | iCloud empty while this Mac has a list | ✅ covered | Never deletes anything; this Mac writes its list |
| loading | waiting for iCloud | ✅ covered | Rows 6 and 9, no progress claimed |
| loading | a sign-in switch at work | ✅ covered | Dimmed, focus kept |
| error | signed out, blocked, iCloud Drive off | ✅ covered | Rows 2 and 6 |
| error | another Apple Account | ✅ covered | Sync turns itself off, banner |
| error | list too large | ✅ covered | Row 7; what is there goes on syncing |
| error | record refused or too new | ✅ covered | Row 8 |
| error | connection list unreadable here | ✅ covered | Row 1, nothing is written |
| error | Keychain locked | ✅ covered | Section 4; nothing changes |
| partial | own copy safe, removal from iCloud failed | ✅ covered | Said in the sheet |
| partial | iCloud holds connections this Mac lacks | ✅ covered | Counted in the removal warning |
| partial | offline Mac returns after a removal | ✅ covered | Markers name turn-on IDs, section 3 |
| partial | both Macs edited the same connection | ✅ covered | Newest wins; a deletion beats both; the footnote says so |
| partial | deletion arrives where an own private key is saved | ✅ covered | Marked, Keep on This Mac or Delete…, section 5 |
| partial | connection deleted while its sheet is open | ✅ covered | Saved as a new one, said in the sheet |
| partial | another Mac replaced the synced private key or its passphrase | ✅ covered | Own pair stays; asks when turned on; both or neither |
| partial | edit arrives while the sheet is open | ✅ covered | Question on save, section 6 |
| partial | two different passwords for one connection | ✅ covered | Question, section 4 |
| partial | key file only on one Mac | ✅ covered | Section 6 |
| zero-one-many | counts, kinds | ✅ covered | Singular and plural; one switch per saved kind |
| long-text | names, targets, paths | ✅ covered | Dialogs and captions wrap |
| populated | Light and Dark, 800 × 600, sheet with two switches | 🧪 backstop | VM look; the sheet's body scrolls |
| populated | VoiceOver in the group, sheet and questions | 🧪 backstop | VM row |
| populated | merge, newest wins, deletion with an offline Mac | 🧪 backstop | Tests with two lists, then a check on both real Macs |
| error | crafted record, crafted marker | 🧪 backstop | Tests; a marker can only turn sync off |
| error | blocked by management | 🧪 backstop | VM with a restrictions profile (fact 1) |
| error | a change that never leaves this Mac, without any notice | ⚠ unresolved | macOS may not say so. Row 10's date growing old is the only hint |

---

## Registry Safety

| Registry | Blocks Used | Safety Gate |
|----------|-------------|-------------|
| none | none | not applicable: no shadcn, no third-party registry, no new package |

---

## Checker Sign-Off

- [ ] Dimension 1 Copywriting
- [ ] Dimension 2 Visuals
- [ ] Dimension 3 Color
- [ ] Dimension 4 Typography
- [ ] Dimension 5 Spacing
- [ ] Dimension 6 Registry Safety
- [ ] Dimension 7 Inventory Provenance

**Approval:** approved 2026-12-29 after a recheck that closed all earlier findings and found one blocker and five small points. The seven corrections for them (key and passphrase as one, deleting with sync off, Duplicate, sending the deletion on, one marker per removal, the removal warning, wording) were applied after that recheck and haven't been checked again. The check of the plans changed three more points: row 6 and the account when sync is turned on without an identity, when the third row is hidden, and the same time with different content.

---

## Choices the owner made (2026-12-29)

No question is open.

| Choice | Decision | What you would notice |
|--------|----------|------------------------|
| A connection is deleted on one Mac, and the other Mac has its own private key for it | Ask there first | It stays there, marked **deleted elsewhere**, until you keep or delete it. All others disappear by themselves, with their saved passwords |

To tell the owner: the first line of "Locked defaults shown with this design".

## Facts to prove early

| # | Unproven | What depends on it | If it fails |
|---|----------|--------------------|-------------|
| 1 | Portty can read the managed settings for iCloud data and iCloud Keychain, `allowCloudDocumentSync` really stops key-value storage, and a hand-installed restrictions profile shows both in the VM (Apple allows manual install on macOS [A6]) | Row 2, the blocked switches, the simulated check | Row 6's text gets **or your organization may block it**; no blocked switch |
| 2 | What the identity token and `synchronize` say when signed out, with iCloud Drive off, and with iCloud off for Portty alone; and whether key-value storage still works with iCloud Drive off | Rows 6 and 9, "no token, no writing" | If storage works without a token, use another sign of the account, or say **Portty needs iCloud Drive to be on** |
| 3 | A removal made offline takes effect later, also after Portty was quit; and in what order deleted records and a marker arrive | Section 3 | This Mac's own marker is written again at each launch until sync is turned on again |
| 4 | The token stays equal over a restart, an update and signing out and in with the same account, and a change is seen before the new account's data is read | Row 3 | A needless "Off", harmless. If the data comes first: compare the account notice too, and merge nothing for that launch |
| 5 | What saving, reading and removing a synced item does with iCloud Keychain off, after signing out, and before the first unlock; for the app and the daemon | Section 4, own copies | The own copies carry it. If saving fails, show the locked text with **or iCloud Keychain is off** |
| 6 | A synced item removed on one Mac goes away on the other, and one replaced arrives as replaced (Apple: it "affects all copies" [A8]; not tested in 27) | Both sign-in questions, Delete Connection | Change the texts to what really happens |
| 7 | Both Macs changing at once, a deletion with one Mac offline, a wake after a long sleep, all with the real App ID (not tested in 27) | Sections 1 and 2 | Read more often while Portty is in front |
| 8 | Storage over the limit: whether macOS says so | Row 7 | Portty's own count is the only guard, as designed |
| 9 | What happens when a sign-in is turned on here before the other Mac's item has arrived: whether one replaces the other, and which | The caption in section 4 | If nothing is replaced, drop that part of the caption. An own private key survives either way |

## Apple's documentation used

- [A1] `NSUbiquitousKeyValueStore`: https://developer.apple.com/documentation/foundation/nsubiquitouskeyvaluestore. It also says not to store personal or sensitive information there, because it is unencrypted on disk, and that the app must come from an app store. `connections.json` is unencrypted on disk today as well, and Phase 27 measured that the store works for a Developer ID app.
- [A2] `synchronize()`: https://developer.apple.com/documentation/foundation/nsubiquitouskeyvaluestore/synchronize()
- [A3] `ubiquityIdentityToken`: https://developer.apple.com/documentation/foundation/filemanager/ubiquityidentitytoken
- [A4] Account change: https://developer.apple.com/documentation/foundation/nsubiquitouskeyvaluestoreaccountchange
- [A5] First download: https://developer.apple.com/documentation/foundation/nsubiquitouskeyvaluestoreinitialsyncchange
- [A6] Restrictions profile: https://developer.apple.com/documentation/devicemanagement/restrictions
- [A7] Not Apple: a security guide that reads the managed iCloud Keychain setting, https://www.stigviewer.com/stigs/apple_macos_26_tahoe/2026-02-11/finding/V-277110
- [A8] `kSecAttrSynchronizable`: https://developer.apple.com/documentation/security/ksecattrsynchronizable
