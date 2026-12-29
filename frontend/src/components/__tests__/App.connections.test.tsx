// Portty 28 (CONN-03, SSHT-01, SSHT-03): connecting from the sidebar, in the real App.
//
// The App mounts with the Wails bridge faked (appHarness); TerminalPanel is a
// stub with a textarea where xterm keeps its own.

import { describe, it, expect, vi, afterEach } from 'vitest'
import React, { act } from 'react'

import { mountApp, unmountApp, flush, wailsEvents } from './appHarness'
import type { SessionInfo } from '../../wailsjs/go/main/App'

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
function fakeDaemon(start: SessionInfo[] = []) {
  const sessions = [...start]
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
      return { hosts: ['box'], configStatus: 'ok' }
    },
    CreateSSHSession: async (req: unknown) => {
      calls.create.push(req)
      calls.order.push('create')
      await hold
      if (refuse) return { sessionId: '', ...refuse }
      const { name } = req as { name: string }
      const id = `n${calls.create.length}`
      sessions.push(ssh(id, name, { createdAt: new Date().toISOString() }))
      return { sessionId: id, errorCode: '', detail: '' }
    },
    KillSession: (id: unknown) => { calls.kill.push(id) },
  }
  return {
    impl,
    calls,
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
