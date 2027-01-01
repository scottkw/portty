// Portty 28 (CONN-03, SSHT-01, SSHT-03): connecting from the sidebar, in the real App.
//
// The App mounts with the Wails bridge faked (appHarness); TerminalPanel is a
// stub with a textarea where xterm keeps its own.

import { describe, it, expect, vi, afterEach } from 'vitest'
import React, { act } from 'react'

import { mountApp, unmountApp, flush, wailsEvents } from './appHarness'
import type { Connection, SavedConnection, SessionInfo } from '../../wailsjs/go/main/App'

vi.mock('../TerminalPanel', () => ({
  TerminalPanel: (p: { sessionId: string }) =>
    React.createElement('textarea', { className: 'xterm-helper-textarea', 'aria-label': `input ${p.sessionId}` }),
}))
vi.mock('../WebShareSessionView', () => ({ WebShareSessionView: () => null }))

afterEach(async () => {
  await unmountApp()
  window.history.pushState({}, '', '/')
})

function ssh(id: string, name: string, extra: Partial<SessionInfo> = {}): SessionInfo {
  return {
    id, name, state: 'running', status: 'idle', createdAt: '2026-01-01T00:00:00Z', hostname: '', webEnabled: false,
    viewerCount: 0, workDir: '', ssh: { alias: 'box', name: 'box', server: 'box' }, ...extra,
  }
}

/** A daemon that keeps what it created, as the 3 s poll would report it. */
function fakeDaemon(start: SessionInfo[] = [], saved: SavedConnection[] = []) {
  const sessions = [...start]
  let savedList = [...saved]
  let deleteReason = ''
  let signIn = { status: 'ok', kinds: [] as string[], target: '', differs: false, states: [], syncedKinds: [] }
  const changes = { saved: [] as Connection[], deleted: [] as string[] }
  const calls = { list: 0, order: [] as string[], create: [] as unknown[], kill: [] as unknown[] }
  let refuse: { errorCode: string; detail: string } | null = null
  let hold: Promise<void> | null = null
  const impl = {
    GetRelayPort: () => 4321,
    ListSessions: () => [...sessions],
    GetTailscaleStatus: () => ({ connected: true, hasCerts: true, ip: '100.64.0.1', domain: 'a.tail1.ts.net' }),
    ListConnections: () => {
      calls.list++
      calls.order.push('list')
      return { hosts: ['box'], configStatus: 'ok', saved: [...savedList], savedStatus: 'ok', savedPath: '' }
    },
    ValidateConnection: () => ({ fieldErrors: {}, keyMissing: false }),
    SaveConnection: (c: unknown) => {
      changes.saved.push(c as Connection)
      return { id: 'saved', status: 'saved', error: '' }
    },
    SavedSignIn: () => signIn,
    DeleteConnection: (id: unknown) => {
      if (deleteReason) return deleteReason
      changes.deleted.push(id as string)
      savedList = savedList.filter((c) => c.id !== id)
      return ''
    },
    CreateSSHSession: async (req: unknown) => {
      calls.create.push(req)
      calls.order.push('create')
      await hold
      if (refuse) return { sessionId: '', ...refuse }
      const { name } = req as { name: string }
      const id = `n${calls.create.length}`
      const { connectionId } = req as { connectionId?: string }
      sessions.push(ssh(id, name, {
        createdAt: new Date().toISOString(),
        ...(connectionId ? { ssh: { connectionId, name, server: 'h' } } : {}),
      }))
      return { sessionId: id, errorCode: '', detail: '' }
    },
    KillSession: (id: unknown) => { calls.kill.push(id) },
  }
  return {
    impl,
    calls,
    changes,
    failDelete: (reason: string) => { deleteReason = reason },
    saved: (kinds: string[], status = 'ok') => { signIn = { ...signIn, status, kinds } },
    refuse: (r: typeof refuse) => { refuse = r },
    /** Keeps the next create pending until the returned function is called. */
    hold: () => {
      let release!: () => void
      hold = new Promise((r) => { release = r })
      return async () => { hold = null; release(); await flush() }
    },
  }
}

const connectionRow = () => document.querySelector<HTMLButtonElement>('button[aria-label="box, from SSH config"]')!
const nested = () => Array.from(document.querySelectorAll<HTMLButtonElement>('.sidebar__rows--nested button.sidebar__row'))
const tabCount = () => document.querySelectorAll('[role="tab"]').length
const banners = () => Array.from(document.querySelectorAll('.banner-stack .banner__message'), (b) => b.textContent)
const dialog = () => document.querySelector<HTMLElement>('[role="dialog"], [role="alertdialog"]')!

async function click(el: HTMLElement) {
  await act(async () => { el.click() })
  await flush()
}
/** A mouse click as WebKit does it: the press takes the focus away, and the button doesn't get it. */
async function mouse(el: HTMLElement, detail = 1) {
  (document.activeElement as HTMLElement | null)?.blur()
  await act(async () => { el.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, detail })) })
  await flush()
}
async function menu(row: HTMLElement, item: string) {
  await act(async () => { row.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true })) })
  await click(Array.from(document.querySelectorAll<HTMLElement>('[role="menuitem"]')).find((i) => i.textContent === item)!)
}

describe('App: connect from the sidebar', () => {
  it('reads the list at launch, on window focus and before a connect', async () => {
    const d = fakeDaemon()
    await mountApp(d.impl)
    expect(d.calls.list).toBe(1)
    await act(async () => { window.dispatchEvent(new Event('focus')) })
    expect(d.calls.list).toBe(2)
    await click(connectionRow())
    expect(d.calls.order).toEqual(['list', 'list', 'list', 'create'])
  })

  it('opens one tab, lists it under its host and gives the terminal the focus', async () => {
    const d = fakeDaemon()
    await mountApp(d.impl)
    connectionRow().focus()
    await click(connectionRow())
    expect(d.calls.create).toEqual([{ alias: 'box', name: 'box', cols: 0, rows: 0 }])
    expect(tabCount()).toBe(1)
    expect(nested().map((b) => b.textContent)).toEqual(['box'])
    expect(nested()[0].getAttribute('aria-current')).toBe('page')
    expect(document.activeElement?.getAttribute('aria-label')).toBe('input n1')
  })

  it('opens nothing for the second click of a double-click: the list has moved under the pointer', async () => {
    const d = fakeDaemon()
    await mountApp(d.impl)
    await mouse(connectionRow(), 2) // the first one was on the row above
    expect(d.calls.create).toEqual([])
    await mouse(connectionRow())
    expect(d.calls.create.length).toBe(1)
  })

  it('makes one session from two clicks, and a failure frees the row', async () => {
    const d = fakeDaemon()
    d.refuse({ errorCode: 'failed', detail: 'no ssh on this Mac.' })
    await mountApp(d.impl)
    const release = d.hold()
    await click(connectionRow())
    await click(connectionRow())
    expect(d.calls.create.length).toBe(1)
    await release()
    d.refuse(null)
    await click(connectionRow())
    expect(d.calls.create.length).toBe(2)
    expect(tabCount()).toBe(1)
    expect(banners()).toEqual([])
  })

  it('moves the keyboard to the terminal of a session clicked with the mouse, shell or SSH', async () => {
    const d = fakeDaemon([ssh('s', 'shell 1', { ssh: undefined }), ssh('a', 'box')])
    await mountApp(d.impl)
    const shell = document.querySelector<HTMLButtonElement>('.sidebar__group button.sidebar__row')!
    const focused = () => document.activeElement?.getAttribute('aria-label')
    await mouse(nested()[0])
    expect(focused()).toBe('input a')
    await mouse(nested()[0]) // its tab is already shown
    expect(focused()).toBe('input a')
    await mouse(shell)
    expect(focused()).toBe('input s')
    await mouse(connectionRow()) // goes to its running session
    expect(focused()).toBe('input a')
    await act(async () => { wailsEvents.get('menu:close-tab')!() })
    await mouse(nested()[0]) // detached: a new tab
    expect(focused()).toBe('input a')

    // Return and Space click without a pointer: the row keeps the keyboard.
    shell.focus()
    await click(shell)
    expect(shell.getAttribute('aria-current')).toBe('page')
    expect(document.activeElement).toBe(shell)

    // The double-click that renames ends in the name, not in the terminal.
    await mouse(shell)
    await mouse(shell)
    await act(async () => { shell.querySelector('.sidebar__row-name')!.dispatchEvent(new MouseEvent('dblclick', { bubbles: true })) })
    expect(focused()).toBe('Session name')
  })

  it('goes to the most recently used session, reopening its tab, and numbers further ones', async () => {
    const d = fakeDaemon([ssh('a', 'box'), ssh('b', 'box 2', { createdAt: '2026-01-02T00:00:00Z' })])
    await mountApp(d.impl) // restores both as tabs; 'a' is shown first
    await click(nested()[1])
    await click(nested()[0])
    await click(connectionRow())
    expect(d.calls.create).toEqual([])
    expect(nested()[0].getAttribute('aria-current')).toBe('page')

    await act(async () => { wailsEvents.get('menu:close-tab')!() })
    await act(async () => { wailsEvents.get('menu:close-tab')!() })
    expect(tabCount()).toBe(0)
    await click(connectionRow())
    expect(tabCount()).toBe(1) // detached is not ended: the row reopens it
    expect(d.calls.create).toEqual([])
    expect(d.calls.kill).toEqual([])

    await menu(connectionRow(), 'Connect in New Tab')
    expect(d.calls.create).toEqual([expect.objectContaining({ name: 'box 3' })])
    expect(nested().map((b) => b.textContent)).toEqual(['box', 'box 2', 'box 3'])
  })

  it.each([
    ['daemon_outdated', '', "Portty's background service on this Mac is too old to open SSH sessions. Relaunch Portty to update it."],
    ['failed', 'the service said no.', 'Couldn\'t connect to “box”: the service said no.'],
    ['invalid_connection', 'not a config alias', 'Couldn\'t connect to “box”: not a config alias.'],
  ])('shows a dismissable banner for %s and opens nothing', async (errorCode, detail, text) => {
    const d = fakeDaemon()
    d.refuse({ errorCode, detail })
    const createShell = vi.fn()
    await mountApp({ ...d.impl, CreateSession: createShell })
    expect(banners()).toEqual([]) // no other banner holds the stack open
    await click(connectionRow())
    expect(banners()).toEqual([text])
    expect(tabCount()).toBe(0)
    expect(createShell).not.toHaveBeenCalled()
    await click(document.querySelector<HTMLButtonElement>('.banner-stack [aria-label="Dismiss"]')!)
    expect(banners()).toEqual([])
  })

  it('closes the tab and row of a session that exits, like a shell', async () => {
    const d = fakeDaemon()
    await mountApp(d.impl)
    await click(connectionRow())
    await act(async () => { wailsEvents.get('session:exit')!({ sessionId: 'n1' }) })
    expect(tabCount()).toBe(0)
    expect(nested()).toEqual([])
  })

  it('words End Session for the server, with the viewers line when shared', async () => {
    const d = fakeDaemon([ssh('a', 'box', { webEnabled: true })])
    await mountApp(d.impl)
    await menu(nested()[0], 'End Session…')
    expect(dialog().textContent).toContain(
      "The connection to box will close and programs running in it may stop. This can't be undone.")
    expect(dialog().textContent).toContain('Anyone attached from another Mac or a browser will be disconnected.')
    expect(dialog().textContent).not.toContain('The shell and everything')
  })

  it.each(['lost', 'gone'])('words End Session for a %s tab as removing it', async (link) => {
    const d = fakeDaemon([ssh('a', 'box', { webEnabled: true, ssh: { alias: 'box', name: 'box', server: 'box', link } })])
    await mountApp(d.impl)
    await menu(nested()[0], 'End Session…')
    expect(dialog().textContent).toContain('End “box”?')
    expect(dialog().textContent).toContain("The tab and its history will be removed. This can't be undone.")
    expect(dialog().textContent).toContain('Anyone attached from another Mac or a browser will be disconnected.')
    expect(dialog().textContent).not.toContain('The connection to')
    expect(document.activeElement?.textContent).toBe('Cancel')
  })

  it('says in the Share popover that a change of server ended the share', async () => {
    const d = fakeDaemon([ssh('a', 'box', { ssh: { alias: 'box', name: 'box', server: 'new.example', link: 'up', shareStopped: true } })])
    await mountApp(d.impl)
    await click(document.querySelector<HTMLElement>('.toolbar-share')!)
    expect(document.querySelector('.share-popover')!.textContent).toContain('Sharing stopped because this tab now connects to another server.')
  })

  it('keeps the server wording while a tab is connecting', async () => {
    const d = fakeDaemon([ssh('a', 'box', { ssh: { alias: 'box', name: 'box', server: 'box', link: 'connecting' } })])
    await mountApp(d.impl)
    await menu(nested()[0], 'End Session…')
    expect(dialog().textContent).toContain('The connection to box will close')
  })

  it('keeps the shell wording for a shell', async () => {
    const d = fakeDaemon([ssh('a', 'shell 1', { ssh: undefined })])
    await mountApp(d.impl)
    await menu(document.querySelector<HTMLElement>('button.sidebar__row')!, 'End Session…')
    expect(dialog().textContent).toContain("The shell and everything running in it will stop. This can't be undone.")
  })

  it('has no group and reads no list in web mode', async () => {
    window.history.pushState({}, '', '/app/')
    const d = fakeDaemon()
    await mountApp(d.impl)
    await act(async () => { window.dispatchEvent(new Event('focus')) })
    expect(d.calls.list).toBe(0)
    expect(document.body.textContent).not.toContain('Connections')
  })
})

function conn(id: string, displayName: string, extra: Partial<SavedConnection> = {}): SavedConnection {
  return { id, name: displayName, host: 'h', port: '', user: 'me', auth: 'auto', keyFile: '', offerToSave: '', displayName, ...extra }
}
const savedRow = (name: string) => Array.from(document.querySelectorAll<HTMLButtonElement>('button[data-row-key^="saved:"]'))
  .find((b) => b.querySelector('.sidebar__row-name')!.textContent === name)!
const sheet = () => document.querySelector<HTMLFormElement>('form.connection-sheet')
const sheetTitle = () => sheet()?.querySelector('h2')!.textContent
const value = (id: string) => document.querySelector<HTMLInputElement>(`#connection-${id}`)!.value
const press = (text: string) => click(Array.from(dialog().querySelectorAll('button')).find((b) => b.textContent === text)!)

describe('App: saved connections', () => {
  it('connects by ID, lists the session under it and numbers the next one', async () => {
    const d = fakeDaemon([], [conn('c1', 'Office')])
    await mountApp(d.impl)
    await click(savedRow('Office'))
    expect(d.calls.create).toEqual([{ connectionId: 'c1', name: 'Office', cols: 0, rows: 0 }])
    expect(nested().map((b) => b.textContent)).toEqual(['Office'])
    await menu(savedRow('Office'), 'Connect in New Tab')
    expect(d.calls.create[1]).toEqual(expect.objectContaining({ connectionId: 'c1', name: 'Office 2' }))
  })

  it('opens the sheet with the errors for an invalid row, and its session when one runs', async () => {
    const bad = conn('c1', 'bad', { fieldErrors: { host: 'the message' } })
    const d = fakeDaemon([], [bad])
    await mountApp(d.impl)
    await click(savedRow('bad'))
    expect(sheetTitle()).toBe('Edit Connection')
    expect(sheet()!.textContent).toContain('the message')
    expect(d.calls.create).toEqual([])
    await unmountApp()

    const running = fakeDaemon([ssh('a', 'bad', { ssh: { connectionId: 'c1', name: 'bad', server: 'h' } })], [bad])
    await mountApp(running.impl)
    await click(savedRow('bad'))
    expect(sheet()).toBeNull()
    expect(nested()[0].getAttribute('aria-current')).toBe('page')
    expect(running.calls.create).toEqual([])
  })

  it('opens New from +, Edit with the ID kept, and Duplicate as a new copy that isn’t saved yet', async () => {
    const d = fakeDaemon([], [conn('c1', 'Office', { port: '2222' })])
    await mountApp(d.impl)
    await click(document.querySelector<HTMLButtonElement>('button[aria-label="New Connection"]')!)
    expect([sheetTitle(), value('name'), value('host')]).toEqual(['New Connection', '', ''])
    await press('Cancel')
    expect(sheet()).toBeNull()

    savedRow('Office').focus()
    await menu(savedRow('Office'), 'Duplicate…')
    expect([sheetTitle(), value('name'), value('port')]).toEqual(['New Connection', 'Office copy', '2222'])
    expect(d.changes.saved).toEqual([])
    await press('Cancel')
    expect(document.activeElement).toBe(savedRow('Office'))

    await menu(savedRow('Office'), 'Edit…')
    expect(sheetTitle()).toBe('Edit Connection')
    const reads = d.calls.list
    await press('Save Connection')
    expect(d.changes.saved).toEqual([{ id: 'c1', name: 'Office', host: 'h', port: '2222', user: 'me', auth: 'auto', keyFile: '', offerToSave: '' }])
    expect(sheet()).toBeNull()
    expect(d.calls.list).toBe(reads + 1)
  })

  it('makes a new connection of one that another Mac deleted while its sheet was open', async () => {
    const d = fakeDaemon([], [conn('c1', 'Office')])
    await mountApp(d.impl)
    await menu(savedRow('Office'), 'Edit…')
    expect(sheet()!.querySelector('[role="alert"]')).toBeNull()
    d.impl.DeleteConnection('c1') // elsewhere
    await act(async () => { wailsEvents.get('connections:changed')!() })
    await flush()
    expect(sheet()!.querySelector('[role="alert"]')!.textContent).toMatch(/^This connection was deleted while the sheet was open\./)
    await press('Save as New Connection')
    expect(d.changes.saved.map((c) => [c.id, c.host])).toEqual([['', 'h']])
    expect(sheet()).toBeNull()
  })

  it('gives the focus back to what the mouse opened the sheet from', async () => {
    const d = fakeDaemon([], [conn('c1', 'bad', { fieldErrors: { host: 'the message' } })])
    await mountApp(d.impl)
    for (const opener of [document.querySelector<HTMLButtonElement>('button[aria-label="New Connection"]')!, savedRow('bad')]) {
      await mouse(opener)
      expect(document.activeElement?.id).toBe('connection-name')
      await act(async () => { window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' })) })
      expect(sheet()).toBeNull()
      expect(document.activeElement).toBe(opener)
    }
  })

  const WARNING = 'This removes the saved connection from Portty. Your ~/.ssh/config and known hosts stay as they are.'
  const running = (n: number) => Array.from({ length: n }, (_, i) =>
    ssh(`r${i}`, `Office ${i}`, { ssh: { connectionId: 'c1', name: 'Office', server: 'me@h' } }))

  it.each([
    [0, ''],
    [1, '1 session to this server is running. It stays open until it ends. If one loses its connection, it can\'t reconnect.'],
    [2, '2 sessions to this server are running. They stay open until they end. If one loses its connection, it can\'t reconnect.'],
  ])('asks before deleting, with %i sessions running, and ends none', async (n, note) => {
    const d = fakeDaemon(running(n), [conn('c1', 'Office')])
    await mountApp(d.impl)
    await menu(savedRow('Office'), 'Delete…')
    expect(dialog().querySelector('h2')!.textContent).toBe('Delete “Office”?')
    expect(dialog().querySelector('p')!.textContent).toBe(WARNING + note)
    expect(document.activeElement?.textContent).toBe('Cancel')
    await press('Delete Connection')
    expect(d.changes.deleted).toEqual(['c1'])
    expect(document.querySelector('[role="dialog"]')).toBeNull()
    expect(d.calls.kill).toEqual([])
    expect(nested()).toHaveLength(n)
  })

  it.each([
    [1, "An SFTP tab to this server is open. It stays open, but it can't reconnect."],
    [2, "2 SFTP tabs to this server are open. They stay open, but they can't reconnect."],
  ])('says before deleting that %i SFTP tabs are open', async (n, note) => {
    const d = fakeDaemon(running(1), [conn('c1', 'Office'), conn('c2', 'Other')])
    let opened = 0
    await mountApp({
      ...d.impl,
      OpenSFTPTab: () => ({ id: `sftp-${++opened}`, server: 'h', port: 0, error: '', detail: '' }),
      SFTPState: (tab: unknown) => ({ tab, link: 'connecting', error: '', said: '', reason: '', server: 'h', port: 0, notice: '', question: null,
        transfers: { rows: 0, done: 0, failed: 0, retry: 0, stopped: 0, unfinished: 0, bytes: 0, size: 0, speed: 0 }, conflict: null, count: null, macGot: 0, serverGot: 0 }),
      OpenSFTPFolder: () => ({ folder: null, problem: { code: 'cancelled', reason: '', name: '' } }),
    })
    for (let i = 0; i < n; i++) await menu(savedRow('Office'), i === 0 ? 'Open SFTP' : 'Open SFTP in New Tab')
    await menu(savedRow('Other'), 'Delete…')
    expect(dialog().querySelector('p')!.textContent).toBe(WARNING)
    await press('Cancel')
    await menu(savedRow('Office'), 'Delete…')
    expect(dialog().querySelector('p')!.textContent).toBe(
      `${WARNING}1 session to this server is running. It stays open until it ends. If one loses its connection, it can't reconnect.${note}`)
  })

  const ONLY_COPY = " If a key file is gone, this removes Portty's only copy."
  it.each([
    ['a password', ['password'], 'ok', "The saved password in this Mac's Keychain is also removed."],
    ['all three', ['password', 'passphrase', 'key'], 'ok',
      "The saved password, key passphrase and private key in this Mac's Keychain are also removed." + ONLY_COPY],
    ['a Keychain that can’t be read', [], 'locked', "Anything saved for it in this Mac's Keychain is also removed. Anything in iCloud Keychain stays for your other Macs."],
  ])('says before deleting what else goes: %s', async (_name, kinds, status, sentence) => {
    const d = fakeDaemon(running(1), [conn('c1', 'Office')])
    d.saved(kinds, status)
    await mountApp(d.impl)
    await menu(savedRow('Office'), 'Delete…')
    expect(dialog().querySelector('p')!.textContent).toBe(
      `${WARNING} ${sentence}1 session to this server is running. It stays open until it ends. If one loses its connection, it can't reconnect.`)
  })

  it.each(['keychain', 'icloud'])('says that a saved sign-in that can’t be removed stops the delete: %s', async (side) => {
    const d = fakeDaemon([], [conn('c1', 'Office')])
    d.failDelete(side)
    await mountApp(d.impl)
    await menu(savedRow('Office'), 'Delete…')
    await press('Delete Connection')
    expect(dialog().querySelector('[role="alert"]')!.textContent).toBe(
      "Couldn't delete the connection: its saved sign-in couldn't be removed from the Keychain. Unlock the Keychain, then try again.")
    expect(savedRow('Office')).toBeDefined()
  })

  it('keeps the dialog and the row when the delete can’t be written', async () => {
    const d = fakeDaemon([], [conn('c1', 'Office')])
    d.failDelete('permission denied')
    await mountApp(d.impl)
    await menu(savedRow('Office'), 'Delete…')
    await press('Delete Connection')
    expect(dialog().textContent).toContain("Couldn't delete the connection: permission denied. Fix that, then try again.")
    expect(savedRow('Office')).toBeDefined()
    await press('Cancel')
    expect(document.activeElement).toBe(savedRow('Office'))
  })

  it('moves focus to the next row after a delete, or to + after the last', async () => {
    const d = fakeDaemon([], [conn('c1', 'aaa'), conn('c2', 'zzz')])
    await mountApp(d.impl)
    await menu(savedRow('aaa'), 'Delete…')
    await press('Delete Connection')
    expect(document.activeElement).toBe(connectionRow()) // "box" sorts between them
    await menu(savedRow('zzz'), 'Delete…')
    await press('Delete Connection')
    expect(document.activeElement?.getAttribute('aria-label')).toBe('New Connection')
  })

  it('says which key file is missing, and Edit… opens the sheet', async () => {
    const d = fakeDaemon([], [conn('c1', 'Office', { auth: 'key', keyFile: '~/k' })])
    d.refuse({ errorCode: 'key_missing', detail: '~/k' })
    await mountApp(d.impl)
    await click(savedRow('Office'))
    expect(banners()).toEqual(['Couldn\'t connect to “Office”: the key file ~/k isn\'t on this Mac.'])
    expect(tabCount()).toBe(0)
    await click(document.querySelector<HTMLButtonElement>('.banner-stack .banner__action')!)
    expect([sheetTitle(), value('keyFile')]).toEqual(['Edit Connection', '~/k'])
    expect(banners()).toEqual([])
  })

  it('opens the sheet when the service finds the record invalid', async () => {
    const d = fakeDaemon([], [conn('c1', 'Office')])
    d.refuse({ errorCode: 'invalid_connection', detail: 'not valid' })
    await mountApp(d.impl)
    await click(savedRow('Office'))
    expect(sheetTitle()).toBe('Edit Connection')
    expect(banners()).toEqual([])
    expect(tabCount()).toBe(0)
  })
})
