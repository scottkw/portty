// Every text about iCloud sync (32-UI-SPEC sections 1 to 3). Go says which case it is
// (cloudsync.Status), the words are here. A text says what Portty has seen, never that something
// reached iCloud or another Mac: Apple gives no way to know that.
import type { ICloudState } from '../wailsjs/go/main/App'

export const SYNC_LABEL = 'Sync connections with iCloud'
export const SYNC_DESCRIPTION =
  "Names, server addresses, user names, key file paths and sign-in choices are shared with your other Macs that use the same Apple Account. Passwords and keys stay on this Mac, unless you turn them on in a connection's settings."
export const SYNC_FOOTNOTE =
  "If you edit a connection on two Macs before they sync, the newest edit wins and everything in the earlier edit is lost. A deletion always wins, also when you turn sync on again later. Known hosts, ~/.ssh/config, key files and Portty's settings aren't synced."
export const syncFailed = (reason: string): string => `Couldn't change iCloud sync: ${reason}.`

/** The banner after sync turned itself off, by the reason. */
export const SYNC_BANNER = {
  '': '',
  account: 'iCloud sync is off: this Mac now uses another Apple Account. This Mac kept its connections.',
}

/** A date from Go in the Mac's form. */
const shown = (date: string): string => new Date(date).toLocaleString(undefined, { dateStyle: 'long', timeStyle: 'short' })

const DRIVE = "iCloud isn't available on this Mac. Check in System Settings that you're signed in and iCloud Drive is on."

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
