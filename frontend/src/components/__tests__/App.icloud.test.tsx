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
  const off = (s: Partial<ICloudState>): ICloudState => ({ on: false, ever: true, case: 'off', count: 0, date: '', copy: false, noAccount: false, banner: '', ...s })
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

// UI-SPEC section 5, "When the deletion arrives on another Mac".
describe('App: a connection that another Mac deleted, and that has its own private key here', () => {
  const banners = () => Array.from(document.querySelectorAll('.banner-stack .banner'))
  const text = () => banners().map((b) => b.querySelector('.banner__message')!.textContent)
  const buttons = () => Array.from(banners()[0].querySelectorAll('button'), (b) => b.getAttribute('aria-label') ?? b.textContent)
  const press = async (el: Element | null | undefined) => {
    await act(async () => { (el as HTMLElement).click() })
    await flush()
  }
  const inBanner = (name: string) => Array.from(banners()[0].querySelectorAll('button')).find((b) => (b.getAttribute('aria-label') ?? b.textContent) === name)
  const hints = () => rows().map((r) => r.querySelector('.sidebar__row-hint')?.textContent)
  const menu = async (row: HTMLElement, item: string) => {
    await act(async () => { row.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true })) })
    await press(Array.from(document.querySelectorAll('[role="menuitem"]')).find((i) => i.textContent === item))
  }
  const sheet = () => document.querySelector('form.connection-sheet')
  const mark = (id: string, name: string, more: Partial<SavedConnection> = {}): SavedConnection => ({ ...saved(id, name), state: 'marked', ...more })

  async function mount(first: SavedConnection[], sync = true) {
    let list = first
    let reason = ''
    const calls = { seen: [] as unknown[], kept: [] as unknown[], saved: [] as unknown[][], deleted: [] as unknown[] }
    const change = (id: unknown, more: Partial<SavedConnection>) => { list = list.map((c) => (c.id === id ? { ...c, ...more } : c)) }
    await mountApp({
      GetRelayPort: () => 4321,
      ListConnections: () => ({ hosts: [], configStatus: 'ok', saved: list, savedStatus: 'ok', savedPath: '' }),
      ICloudStatus: (): ICloudState => ({ on: sync, ever: true, case: sync ? 'on' : 'off', count: 0, date: '', copy: true, noAccount: false, banner: '' }),
      KeepConnection: (id) => {
        calls.kept.push(id)
        if (!reason) change(id, { state: 'kept', unsure: undefined })
        return reason
      },
      DeletedNoticeSeen: (ids) => { calls.seen.push(ids); for (const id of ids as string[]) change(id, { seen: true }) },
      ValidateConnection: () => ({ fieldErrors: {}, keyMissing: false }),
      SaveConnection: (...args) => { calls.saved.push(args); return { id: 'new', status: 'saved', error: '' } },
      SavedSignIn: () => ({ status: 'ok', kinds: [], target: '', differs: false, states: [], syncedKinds: [] }),
      DeleteConnection: (id) => { calls.deleted.push(id); list = list.filter((c) => c.id !== id); return '' },
    })
    return {
      calls,
      refuse: (why: string) => { reason = why },
      arrive: async (next: SavedConnection[]) => {
        list = next
        await act(async () => { wailsEvents.get('connections:changed')!() })
        await flush()
      },
    }
  }

  it('asks once: Keep on This Mac, Delete… or later', async () => {
    const go = await mount([saved('a', 'Alpha'), saved('b', 'Bravo')])
    expect(banners()).toEqual([])
    await go.arrive([mark('a', 'Alpha'), saved('b', 'Bravo')])
    expect(text()).toEqual(["“Alpha” was deleted on another Mac. It's still here because this Mac has its own private key for it."])
    expect([banners()[0].className, banners()[0].getAttribute('role')]).toEqual(['banner banner--info', 'status'])
    expect(buttons()).toEqual(['Keep on This Mac', 'Delete…', 'Dismiss'])
    expect(banners()[0].contains(document.activeElement)).toBe(false)
    expect(hints()).toEqual(['deleted elsewhere', undefined])

    await press(inBanner('Delete…'))
    expect(document.querySelector('[role="dialog"] h2')!.textContent).toBe('Delete “Alpha”?')
    await press(Array.from(document.querySelectorAll('[role="dialog"] button')).find((b) => b.textContent === 'Cancel'))
    expect(text()).toHaveLength(1)

    await press(inBanner('Keep on This Mac'))
    expect(go.calls.kept).toEqual(['a'])
    expect(banners()).toEqual([])
    expect(hints()).toEqual(['not synced', undefined])
    expect(document.activeElement).toBe(rows()[0])
    expect(go.calls.seen).toEqual([])
  })

  it('leaves the mark when it is dismissed, and asks again only about another one', async () => {
    const go = await mount([mark('a', 'Alpha', { unsure: true })], false) // from before this start, sync is off
    expect(text()).toEqual(["“Alpha” was deleted on another Mac. It's still here because this Mac may have its own private key for it."])
    await press(inBanner('Dismiss'))
    expect([banners(), go.calls.seen, go.calls.kept]).toEqual([[], [['a']], []])
    expect(hints()).toEqual(['deleted elsewhere'])
    await go.arrive([mark('a', 'Alpha', { seen: true }), mark('b', 'Bravo')])
    expect(text()).toEqual(["“Bravo” was deleted on another Mac. It's still here because this Mac has its own private key for it."])
  })

  it('counts several, which are chosen in the sidebar', async () => {
    const go = await mount([mark('a', 'Alpha'), mark('b', 'Bravo'), mark('c', 'Charlie')])
    expect(text()).toEqual(["3 connections were deleted on another Mac. They're still here because this Mac has its own private keys for them. They're marked in the sidebar."])
    expect(buttons()).toEqual(['Dismiss'])
    await go.arrive([mark('a', 'Alpha'), mark('b', 'Bravo', { unsure: true })])
    expect(text()).toEqual(["2 connections were deleted on another Mac. They're still here because this Mac may have its own private keys for them. They're marked in the sidebar."])
    await menu(rows()[1], 'Keep on This Mac')
    expect(go.calls.kept).toEqual(['b'])
    expect(document.activeElement).toBe(rows()[1])
    expect(hints()).toEqual(['deleted elsewhere', 'not synced'])
    expect(text()).toEqual(["“Alpha” was deleted on another Mac. It's still here because this Mac has its own private key for it."])
    await press(inBanner('Delete…'))
    await press(Array.from(document.querySelectorAll('[role="dialog"] button')).find((b) => b.textContent === 'Delete Connection'))
    expect([go.calls.deleted, banners()]).toEqual([['a'], []])
    expect(document.activeElement).toBe(rows()[0])
  })

  it('says why the choice could not be stored, in the place of the question', async () => {
    const go = await mount([mark('a', 'Alpha')])
    go.refuse('permission denied')
    await press(inBanner('Keep on This Mac'))
    expect(text()).toEqual(["Couldn't save the choice: permission denied."])
    expect([banners()[0].className, buttons()]).toEqual(['banner banner--warning', ['Dismiss']])
    expect(hints()).toEqual(['deleted elsewhere'])
    await press(inBanner('Dismiss'))
    expect(buttons()).toEqual(['Keep on This Mac', 'Delete…', 'Dismiss']) // it still asks
    expect(go.calls.seen).toEqual([])
  })

  it('says in the sheet that it is not synced, and Duplicate… makes one that is', async () => {
    const go = await mount([{ ...saved('a', 'Alpha'), state: 'kept' }])
    expect(banners()).toEqual([])
    await menu(rows()[0], 'Edit…')
    expect(sheet()!.textContent).toContain("This connection was deleted on another Mac, so it isn't synced any more.")
    await press(Array.from(sheet()!.querySelectorAll('button')).find((b) => b.textContent === 'Cancel'))
    await menu(rows()[0], 'Duplicate…')
    expect(sheet()!.textContent).not.toContain('synced')
    await press(Array.from(sheet()!.querySelectorAll('button')).find((b) => b.textContent === 'Save Connection'))
    expect(go.calls.saved).toEqual([[{ id: '', name: 'Alpha copy', host: 'a.example', port: '', user: '', auth: 'auto', keyFile: '', offerToSave: '' }, null]])
  })
})

// UI-SPEC section 5 and "A tab is open": the words themselves are signInCopy.test.ts's.
describe('App: deleting with sync, here and elsewhere', () => {
  const ON = /^This removes the saved connection from Portty on this Mac, and on each other Mac that syncs/
  const EVER = / If you turn sync on again, it's also deleted on your other Macs that sync/
  const TODAY = 'This removes the saved connection from Portty. Your ~/.ssh/config and known hosts stay as they are.'
  const session = {
    id: 's1', name: 'Alpha', state: 'running', status: 'idle', createdAt: '2026-01-01T00:00:00Z', hostname: '', webEnabled: false,
    viewerCount: 0, workDir: '', ssh: { connectionId: 'a', name: 'Alpha', server: 'a.example' },
  }
  const body = () => document.querySelector('[role="dialog"] p')?.textContent
  const press = async (el: Element | null | undefined) => {
    await act(async () => { (el as HTMLElement).click() })
    await flush()
  }
  const inDialog = (name: string) => Array.from(document.querySelectorAll('[role="dialog"] button')).find((b) => b.textContent === name)
  async function mount(sync: Partial<ICloudState>, first: SavedConnection[], sessions: unknown[] = [], answer: Promise<unknown> = Promise.resolve()) {
    let list = first
    const deleted: unknown[] = []
    const told: unknown[] = []
    let signIn = { status: 'ok', kinds: [] as string[], target: '', differs: false, states: [], syncedKinds: [] as string[] }
    let reason = ''
    await mountApp({
      GetRelayPort: () => 4321,
      ListSessions: () => sessions,
      ListConnections: () => ({ hosts: [], configStatus: 'ok', saved: list, savedStatus: 'ok', savedPath: '' }),
      ICloudStatus: async (): Promise<ICloudState> => {
        await answer
        return { on: false, ever: false, case: 'off', count: 0, date: '', copy: false, noAccount: false, banner: '', ...sync }
      },
      SavedSignIn: () => signIn,
      DeleteConnection: (id, kinds) => { told.push(kinds); if (reason) return reason; deleted.push(id); list = list.filter((c) => c.id !== id); return '' },
    })
    return {
      deleted,
      told,
      has: (kinds: string[], syncedKinds: string[], status = 'ok') => { signIn = { ...signIn, status, kinds, syncedKinds } },
      refuse: (why: string) => { reason = why },
      ask: async () => {
        await act(async () => { rows()[0].dispatchEvent(new MouseEvent('contextmenu', { bubbles: true })) })
        await press(Array.from(document.querySelectorAll('[role="menuitem"]')).find((i) => i.textContent === 'Delete…'))
      },
      arrive: async (next: SavedConnection[]) => {
        list = next
        await act(async () => { wailsEvents.get('connections:changed')!() })
        await flush()
      },
    }
  }

  it.each([
    ['never on', {}, {}, TODAY],
    ['on', { on: true, ever: true, case: 'on' }, {}, ON],
    ['off, on before', { ever: true }, {}, EVER],
    ['on, marked', { on: true, ever: true, case: 'on' }, { state: 'marked', seen: true }, TODAY],
    ['on, kept', { on: true, ever: true, case: 'on' }, { state: 'kept' }, TODAY],
    ['off, on before, kept', { ever: true }, { state: 'kept' }, TODAY],
  ] as [string, Partial<ICloudState>, Partial<SavedConnection>, string | RegExp][])('says what a delete does: sync %s', async (_name, sync, more, want) => {
    const go = await mount(sync, [{ ...saved('a', 'Alpha'), ...more }])
    await go.ask()
    if (typeof want === 'string') expect(body()).toBe(want)
    else expect(body()).toMatch(want)
  })

  it('waits for the first answer about the sync before it says anything or deletes', async () => {
    let known!: (v: unknown) => void
    const go = await mount({ on: true, ever: true, case: 'on' }, [saved('a', 'Alpha')], [], new Promise((r) => { known = r }))
    go.has([], ['password'])
    await go.ask()
    expect([body(), (inDialog('Delete Connection') as HTMLButtonElement).disabled]).toEqual(['Checking…', true])
    await press(inDialog('Delete Connection'))
    expect(go.deleted).toEqual([])
    await act(async () => known(null))
    await flush()
    expect(body()).toMatch(ON)
    await press(inDialog('Delete Connection'))
    expect([go.deleted, go.told]).toEqual([['a'], [['password']]])
  })

  it('needs no answer for a connection that is not synced any more', async () => {
    const go = await mount({ on: true, ever: true, case: 'on' }, [{ ...saved('a', 'Alpha'), state: 'kept' }], [], new Promise(() => {}))
    await go.ask()
    expect(body()).toBe(TODAY)
    await press(inDialog('Delete Connection'))
    expect(go.deleted).toEqual(['a'])
  })

  const KEY_LAST = ' If a key file is gone, this may remove the last copy of the key.'
  it.each([
    ['on', { on: true, ever: true, case: 'on' }, {}, 'ok', 'The password in iCloud Keychain is removed for all your Macs.', ['password']],
    ['on, a locked Keychain', { on: true, ever: true, case: 'on' }, {}, 'locked',
      `Anything saved for it in this Mac's Keychain and in iCloud Keychain is also removed.${KEY_LAST}`, ['password', 'passphrase', 'key']],
    ['off, on before', { ever: true }, {}, 'ok', 'The password in iCloud Keychain stays for your other Macs until then.', []],
    ['never on', {}, {}, 'ok', 'The password in iCloud Keychain stays for your other Macs.', []],
    ['on, marked', { on: true, ever: true, case: 'on' }, { state: 'marked', seen: true }, 'ok', 'The password in iCloud Keychain stays for your other Macs.', []],
    ['off, on before, kept', { ever: true }, { state: 'kept' }, 'ok', 'The password in iCloud Keychain stays for your other Macs.', []],
  ] as [string, Partial<ICloudState>, Partial<SavedConnection>, string, string, string[]][])('names what is in iCloud Keychain, and passes on what it named: sync %s', async (_name, sync, more, status, end, told) => {
    const go = await mount(sync, [{ ...saved('a', 'Alpha'), ...more }])
    go.has([], status === 'ok' ? ['password'] : [], status)
    await go.ask()
    expect(body()!.endsWith(` ${end}`)).toBe(true)
    expect(go.told).toEqual([])
    await press(inDialog('Delete Connection'))
    expect([go.deleted, go.told]).toEqual([['a'], [told]])
  })

  it('asks again when something came into iCloud Keychain since it asked', async () => {
    const go = await mount({ on: true, ever: true, case: 'on' }, [saved('a', 'Alpha')])
    await go.ask()
    expect(body()).not.toContain('in iCloud Keychain')
    go.has([], ['key'])
    go.refuse('changed')
    await press(inDialog('Delete Connection'))
    expect(document.querySelector('[role="dialog"] [role="alert"]')!.textContent).toBe('What is in iCloud Keychain has just changed, so nothing was done. Try again.')
    expect(body()!.endsWith(` The private key in iCloud Keychain is removed for all your Macs.${KEY_LAST}`)).toBe(true)
    go.refuse('')
    await press(inDialog('Delete Connection'))
    expect([go.deleted, go.told]).toEqual([['a'], [[], ['key']]])
  })

  it('keeps an open question right when the other Mac deletes the connection first', async () => {
    const go = await mount({ on: true, ever: true, case: 'on' }, [saved('a', 'Alpha'), saved('b', 'Bravo')])
    await go.ask()
    await go.arrive([{ ...saved('a', 'Alpha'), state: 'marked' }, saved('b', 'Bravo')]) // with an own key here
    expect(body()).toBe(TODAY)
    await go.arrive([saved('b', 'Bravo')]) // without one
    expect(document.querySelector('[role="dialog"] h2')!.textContent).toBe('Delete “Alpha”?')
    await press(inDialog('Delete Connection'))
    expect(document.querySelector('[role="dialog"]')).toBeNull()
    expect(go.deleted).toEqual(['a'])
    expect(document.activeElement).toBe(rows()[0])
  })

  it('says in the row of an open tab that its connection is gone, or marked', async () => {
    const go = await mount({ on: true, ever: true, case: 'on' }, [saved('a', 'Alpha')], [session])
    const hint = () => document.querySelector('.sidebar__group .sidebar__rows--nested')!.closest('li')!.querySelector('.sidebar__row-hint')?.textContent
    expect(hint()).toBeUndefined()
    await go.arrive([{ ...saved('a', 'Alpha'), state: 'marked' }])
    expect(hint()).toBe('deleted elsewhere')
    await go.arrive([])
    expect(hint()).toBe('deleted')
    expect(document.querySelectorAll('.sidebar__rows--nested button')).toHaveLength(1) // it goes on
  })
})
