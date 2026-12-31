// Portty 32 (SYNC-01): another Mac's change reaches the sidebar, in the real App. The Wails bridge is
// faked (appHarness); Go's side is app_icloud_test.go's.

import { describe, it, expect, vi, afterEach } from 'vitest'
import React, { act } from 'react'

import { mountApp, unmountApp, flush, wailsEvents } from './appHarness'
import type { SavedConnection } from '../../wailsjs/go/main/App'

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
    expect(wailsEvents.has('connections:changed')).toBe(false)
  })
})
