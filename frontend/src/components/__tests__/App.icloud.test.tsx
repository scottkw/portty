// Portty 32 (SYNC-01, SYNC-05): another Mac's change reaches the sidebar, and what turned sync off is said,
// in the real App. The Wails bridge is
// faked (appHarness); Go's side is app_icloud_test.go's.

import { describe, it, expect, vi, afterEach } from 'vitest'
import React, { act } from 'react'

import { mountApp, unmountApp, flush, wailsEvents } from './appHarness'
import type { ICloudState, SavedConnection } from '../../wailsjs/go/main/App'

vi.mock('../TerminalPanel', () => ({ TerminalPanel: () => React.createElement('div') }))
vi.mock('../WebShareSessionView', () => ({ WebShareSessionView: () => null }))

afterEach(async () => {
  await unmountApp()
  window.history.pushState({}, '', '/')
})

const saved = (id: string, name: string): SavedConnection =>
  ({ id, name, host: `${id}.example`, port: '', user: '', auth: 'auto', keyFile: '', offerToSave: '', displayName: name })
const rows = () => Array.from(document.querySelectorAll<HTMLButtonElement>('button[data-row-key^="saved:"]'))
const names = () => rows().map((r) => r.querySelector('.sidebar__row-name')!.textContent)

describe('App: connections from another Mac', () => {
  it('shows them at once, and the focus and the open session stay with their connection', async () => {
    let list = [saved('b', 'Bravo'), saved('d', 'Delta')]
    const session = {
      id: 's1', name: 'Delta', state: 'running', status: 'idle', createdAt: '2026-01-01T00:00:00Z', hostname: '', webEnabled: false,
      viewerCount: 0, workDir: '', ssh: { connectionId: 'd', name: 'Delta', server: 'd.example' },
    }
    await mountApp({
      GetRelayPort: () => 4321,
      ListSessions: () => [session],
      ListConnections: () => ({ hosts: [], configStatus: 'ok', saved: list, savedStatus: 'ok', savedPath: '' }),
    })
    expect(names()).toEqual(['Bravo', 'Delta'])
    const current = () => document.querySelector('[aria-current="page"]')
    await act(async () => { rows()[1].click() })
    await flush()
    const open = current()?.closest('li')?.parentElement?.closest('li')?.querySelector('[data-row-key]')?.getAttribute('data-row-key')
    expect(open).toBe('saved:d')
    const bravo = rows()[0]
    bravo.focus()

    // One is new and sorts first, and the one with the focus has a name that sorts last.
    list = [saved('a', 'Alpha'), saved('b', 'Zulu'), saved('d', 'Delta')]
    await act(async () => { wailsEvents.get('connections:changed')!() })
    await flush()
    expect(names()).toEqual(['Alpha', 'Delta', 'Zulu'])
    expect(document.activeElement).toBe(bravo)
    expect(bravo.getAttribute('data-row-key')).toBe('saved:b')
    expect(current()?.closest('li')?.parentElement?.closest('li')?.querySelector('[data-row-key]')?.getAttribute('data-row-key')).toBe('saved:d')
  })

  it('does not listen in a browser', async () => {
    window.history.pushState({}, '', '/app/')
    await mountApp({ GetRelayPort: () => 4321 })
    expect([wailsEvents.has('connections:changed'), wailsEvents.has('icloud:changed')]).toEqual([false, false])
  })
})

describe('App: sync that turned itself off', () => {
  const banner = () => Array.from(document.querySelectorAll('.banner')).find((b) => b.textContent!.includes('iCloud'))
  const button = (name: string) => Array.from(banner()!.querySelectorAll('button')).find((b) => (b.getAttribute('aria-label') ?? b.textContent) === name)!
  const off = (s: Partial<ICloudState>): ICloudState => ({ on: false, case: 'off', count: 0, date: '', copy: false, noAccount: false, banner: '', ...s })
  // Go as far as this needs it.
  async function mount(first: ICloudState) {
    let now = first
    const tell = async (s: ICloudState) => {
      now = s
      await act(async () => { wailsEvents.get('icloud:changed')!() })
      await flush()
    }
    let dismissed = 0
    await mountApp({
      GetRelayPort: () => 4321,
      ICloudStatus: () => now,
      DismissICloudNotice: () => { dismissed++; now = { ...now, banner: '' } },
    })
    return { tell, dismissed: () => dismissed }
  }

  it('shows the banner until it is dismissed', async () => {
    const go = await mount(off({}))
    expect(banner()).toBeUndefined()
    await go.tell(off({ case: 'account', banner: 'account' }))
    expect(banner()!.className).toBe('banner banner--info')
    expect(banner()!.getAttribute('role')).toBe('status')
    expect(banner()!.querySelector('.banner__message')!.textContent).toBe('iCloud sync is off: this Mac now uses another Apple Account. This Mac kept its connections.')
    expect(banner()!.contains(document.activeElement)).toBe(false)
    await act(async () => { button('Dismiss').click() })
    await flush()
    expect([banner(), go.dismissed(), document.querySelector('.dialog--settings')]).toEqual([undefined, 1, null])
  })

  it("says that another Mac removed the copy, also once there is a new one", async () => {
    await mount(off({ case: 'off', copy: true, banner: 'removed' }))
    expect(banner()!.querySelector('.banner__message')!.textContent).toBe('iCloud sync is off: another Mac asked to remove the copy in iCloud. This Mac kept its connections.')
  })

  it('leads to the switch in Settings', async () => {
    const go = await mount(off({ case: 'account', banner: 'account' })) // from before this start
    await act(async () => { button('Settings…').click() })
    await flush()
    expect([banner(), go.dismissed()]).toEqual([undefined, 1])
    expect(document.querySelector('.settings-sheet__title')!.textContent).toBe('General')
    expect(document.activeElement!.id).toBe('icloud-sync')

    // Opened by the menu it is as always.
    await act(async () => { (document.querySelector('.dialog--settings [data-dialog-primary]') as HTMLElement).click() })
    await act(async () => { wailsEvents.get('menu:settings')!() })
    await flush()
    expect(document.activeElement!.textContent).toBe('Done')
  })
})
