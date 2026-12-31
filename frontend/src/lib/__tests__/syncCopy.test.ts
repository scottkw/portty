// Portty 32 (SYNC-05): the words of 32-UI-SPEC section 2, letter for letter.

import { describe, it, expect } from 'vitest'
import { SYNC_BANNER, syncFailed, syncStatus } from '../syncCopy'
import * as copy from '../syncCopy'
import raw from '../syncCopy.ts?raw'
import type { ICloudState } from '../../wailsjs/go/main/App'

const state = (s: Partial<ICloudState>): ICloudState =>
  ({ on: true, case: 'on', count: 0, date: '', copy: false, noAccount: false, banner: '', ...s })

const ROWS: [string, Partial<ICloudState>, string, 'on' | 'warn' | null, string][] = [
  ['1', { case: 'list' }, 'Paused', 'warn', "This Mac's connection list can't be used, so nothing is synced. See Connections in the sidebar."],
  ['3', { case: 'account', on: false }, 'Off', null, "This Mac now uses another Apple Account, so sync was turned off. Turning it on puts this Mac's connections in that account's iCloud."],
  ['5, a copy', { case: 'off', on: false, copy: true }, 'Off', null, "The copy in iCloud isn't removed."],
  ['5, none', { case: 'off', on: false }, 'Off', null, 'No copy seen in iCloud.'],
  ['6', { case: 'noAccount' }, 'Waiting for iCloud', 'warn', "iCloud isn't available on this Mac. Check in System Settings that you're signed in and iCloud Drive is on. Your connections work as before."],
  ['6, none seen yet', { case: 'noAccount', noAccount: true }, 'Waiting for iCloud', 'warn', "iCloud isn't available on this Mac. Check in System Settings that you're signed in and iCloud Drive is on. Syncing starts once this Mac is signed in, with the Apple Account it then uses. Your connections work as before."],
  ['7', { case: 'noRoom', count: 12 }, 'Partly synced', 'warn', 'iCloud has no room for 12 connections, so they stay on this Mac.'],
  ['7, one', { case: 'noRoom', count: 1 }, 'Partly synced', 'warn', 'iCloud has no room for 1 connection, so it stays on this Mac.'],
  ['7, as macOS says', { case: 'noRoom', count: 0 }, 'Partly synced', 'warn', 'iCloud has no room for more connections, so some changes stay on this Mac.'],
  ['8', { case: 'refused', count: 3 }, 'Partly synced', 'warn', "Portty can't use 3 connections in iCloud. They aren't valid, or they come from a newer Portty. Check for an update."],
  ['8, one', { case: 'refused', count: 1 }, 'Partly synced', 'warn', "Portty can't use 1 connection in iCloud. It isn't valid, or it comes from a newer Portty. Check for an update."],
  ['9', { case: 'on' }, 'On', null, 'Nothing has arrived from another Mac yet. Turn sync on there too and keep Portty open; it can take a few minutes. If nothing comes, check that iCloud is allowed for Portty in System Settings on both Macs.'],
]

describe('syncCopy', () => {
  it.each(ROWS)('row %s', (_row, s, word, dot, text) => {
    expect(syncStatus(state(s))).toEqual({ word, dot, text })
  })

  it('row 10, with the date in the form of the Mac', () => {
    const date = '2026-12-31T09:04:00-06:00'
    const { word, dot, text } = syncStatus(state({ case: 'arrived', date }))
    expect([word, dot]).toEqual(['On', 'on'])
    const inMacsForm = new Intl.DateTimeFormat(undefined, { dateStyle: 'long', timeStyle: 'short' }).format(new Date(date))
    expect(text).toBe(`The last change from another Mac arrived on ${inMacsForm}.`)
  })

  it('says why sync turned itself off', () => {
    expect(SYNC_BANNER.account).toBe('iCloud sync is off: this Mac now uses another Apple Account. This Mac kept its connections.')
    expect(SYNC_BANNER['']).toBe('')
    expect(syncFailed('permission denied')).toBe("Couldn't change iCloud sync: permission denied.")
  })

  it('never claims that something was synced, nor names a cause Portty only guesses', () => {
    expect(Object.keys(copy).length).toBeGreaterThan(4)
    expect(raw).not.toMatch(/up to date|last synced|was synced|has synced|were synced|have synced|signed out/i)
  })
})
