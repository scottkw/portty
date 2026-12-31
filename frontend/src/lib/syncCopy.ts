// Every text about iCloud sync (32-UI-SPEC sections 1 to 3, 5 and 6). Go says which case it is
// (cloudsync.Status), the words are here. A text says what Portty has seen, never that something
// reached iCloud or another Mac: Apple gives no way to know that.
import type { ICloudState, SavedConnection } from '../wailsjs/go/main/App'

export const SYNC_LABEL = 'Sync connections with iCloud'
export const SYNC_DESCRIPTION =
  "Names, server addresses, user names, key file paths and sign-in choices are shared with your other Macs that use the same Apple Account. Passwords and keys stay on this Mac, unless you turn them on in a connection's settings."
export const SYNC_FOOTNOTE =
  "If you edit a connection on two Macs before they sync, the newest edit wins and everything in the earlier edit is lost. A deletion always wins, also when you turn sync on again later. Known hosts, ~/.ssh/config, key files and Portty's settings aren't synced."
export const syncFailed = (reason: string): string => `Couldn't change iCloud sync: ${reason}.`

/** The banner after sync turned itself off, by the reason. */
export const SYNC_BANNER = {
  '': '',
  removed: 'iCloud sync is off: another Mac asked to remove the copy in iCloud. This Mac kept its connections.',
  account: 'iCloud sync is off: this Mac now uses another Apple Account. This Mac kept its connections.',
}

export const COPY_LABEL = 'Copy in iCloud'
export const COPY_DESCRIPTION = 'Each Mac keeps its own list.'
export const COPY_REMOVE = 'Remove from iCloud…'

/** The question before the copy is removed. */
export const REMOVE_COPY = {
  title: 'Remove your connections from iCloud?',
  body: "This turns sync off on this Mac now, and on each other Mac when it next hears from iCloud. Each Mac keeps the connections it has, but changes that haven't reached your other Macs yet won't get there. A Mac that has just turned sync on may stay on and put its list back. Sign-ins in iCloud Keychain aren't removed.",
  note: 'A note without names or addresses stays in iCloud, so a Mac that was offline turns sync off too.',
  confirm: 'Remove from iCloud',
  acting: 'Removing…',
}
export const NO_ICLOUD = "iCloud isn't available right now"
export const removeCopyFailed = (reason: string): string => `Couldn't remove the copy: ${reason}. Nothing was changed.`
export const onlyInICloud = (n: number): string => n === 1
  ? "1 connection in iCloud isn't on this Mac. It's lost unless another Mac has it."
  : `${n.toLocaleString()} connections in iCloud aren't on this Mac. They're lost unless another Mac has them.`

// A connection that another Mac deleted while this one has, or may have, its own private key for it (section 5).
const has = (unsure = false): string => (unsure ? 'may have' : 'has')
export const MARKED_HINT = 'deleted elsewhere'
export const KEPT_HINT = 'not synced'
export const markedTip = (unsure?: boolean): string => `Deleted on another Mac. This Mac ${has(unsure)} its own private key for it.`
export const markedBanner = (waiting: Pick<SavedConnection, 'displayName' | 'unsure'>[]): string => waiting.length === 1
  ? `“${waiting[0].displayName}” was deleted on another Mac. It's still here because this Mac ${has(waiting[0].unsure)} its own private key for it.`
  : `${waiting.length.toLocaleString()} connections were deleted on another Mac. They're still here because this Mac ${has(waiting.some((c) => c.unsure))} its own private keys for them. They're marked in the sidebar.`
export const KEEP = 'Keep on This Mac'
export const keepFailed = (reason: string): string => `Couldn't save the choice: ${reason}.`
export const NOT_SYNCED = "This connection was deleted on another Mac, so it isn't synced any more. Duplicate it to share it again. A saved key stays with this one."

// Something else changed or deleted a connection while its sheet was open (section 6).
export const CHANGED = {
  title: (name: string): string => `“${name}” has changed`,
  body: 'It was changed while this sheet was open. Overwriting replaces that change with everything in this sheet. With iCloud sync on, that applies to all your Macs. To see the change, cancel here, then close and reopen the sheet.',
  confirm: 'Overwrite',
  acting: 'Saving…',
}
export const DELETED = 'This connection was deleted while the sheet was open. Saving makes a new connection with these details, without saved sign-ins.'
export const SAVE_AS_NEW = 'Save as New Connection'

/** shared: the connection is synced, and its key file's path with it. */
export const noKeyFile = (shared: boolean, savedKey: boolean): string =>
  `No file at this path on this Mac.${shared ? ' Your Macs share this path, so changing it here changes it on all of them.' : ''}${savedKey ? ' The saved key is used.' : ''}`

/** A date from Go in the Mac's form. */
const shown = (date: string): string => new Date(date).toLocaleString(undefined, { dateStyle: 'long', timeStyle: 'short' })

// Whether an organization blocks iCloud isn't a state of its own: a program that runs doesn't see the managed
// setting change (32-RESULTS.md, managed-read), so it is only named as possible.
const DRIVE = "iCloud isn't available on this Mac. Check in System Settings that you're signed in and iCloud Drive is on, or your organization may block it."

export interface SyncStatus {
  word: string
  text: string
  dot: 'on' | 'warn' | null
}

export function syncStatus(s: ICloudState): SyncStatus {
  switch (s.case) {
    case 'list':
      return { word: 'Paused', dot: 'warn', text: "This Mac's connection list can't be used, so nothing is synced. See Connections in the sidebar." }
    case 'account':
      return { word: 'Off', dot: null, text: "This Mac now uses another Apple Account, so sync was turned off. Turning it on puts this Mac's connections in that account's iCloud." }
    case 'removed':
      return { word: 'Off', dot: null, text: `Removal of the copy in iCloud was asked for on ${shown(s.date)}. This Mac kept its connections.` }
    case 'off':
      return { word: 'Off', dot: null, text: s.copy ? "The copy in iCloud isn't removed." : 'No copy seen in iCloud.' }
    case 'noAccount':
      return {
        word: 'Waiting for iCloud',
        dot: 'warn',
        text: `${DRIVE} ${s.noAccount ? 'Syncing starts once this Mac is signed in, with the Apple Account it then uses. ' : ''}Your connections work as before.`,
      }
    case 'noRoom': // count is 0 when only macOS says so
      return {
        word: 'Partly synced',
        dot: 'warn',
        text: s.count === 0 ? 'iCloud has no room for more connections, so some changes stay on this Mac.'
          : s.count === 1 ? 'iCloud has no room for 1 connection, so it stays on this Mac.'
          : `iCloud has no room for ${s.count.toLocaleString()} connections, so they stay on this Mac.`,
      }
    case 'refused':
      return {
        word: 'Partly synced',
        dot: 'warn',
        text: s.count === 1
          ? "Portty can't use 1 connection in iCloud. It isn't valid, or it comes from a newer Portty. Check for an update."
          : `Portty can't use ${s.count.toLocaleString()} connections in iCloud. They aren't valid, or they come from a newer Portty. Check for an update.`,
      }
    case 'on':
      return {
        word: 'On',
        dot: null,
        text: 'Nothing has arrived from another Mac yet. Turn sync on there too and keep Portty open; it can take a few minutes. If nothing comes, check that iCloud is allowed for Portty in System Settings on both Macs.',
      }
    case 'arrived':
      return { word: 'On', dot: 'on', text: `The last change from another Mac arrived on ${shown(s.date)}.` }
  }
}
