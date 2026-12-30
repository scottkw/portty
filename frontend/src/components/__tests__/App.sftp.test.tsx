// Portty 30 (CONN-02, SFTP-01): from a connection's menu to a folder's rows, in the real App.
//
// The App mounts with the Wails bridge faked (appHarness); TerminalPanel is a stub.

import { describe, it, expect, vi, afterEach } from 'vitest'
import React, { act } from 'react'

import { mountApp, unmountApp, flush, runtimeCalls, wailsEvents } from './appHarness'
import type { SavedConnection, SessionInfo, SFTPConflict, SFTPCount, SFTPFolder, SFTPItem, SFTPQuestion, SFTPState, SFTPTotals, SFTPTransfer } from '../../wailsjs/go/main/App'

vi.mock('../TerminalPanel', () => ({
  TerminalPanel: (p: { sessionId: string }) =>
    React.createElement('textarea', { className: 'xterm-helper-textarea', 'aria-label': `input ${p.sessionId}` }),
}))
vi.mock('../WebShareSessionView', () => ({ WebShareSessionView: () => null }))

afterEach(async () => {
  await unmountApp()
  window.history.pushState({}, '', '/')
})

const item = (id: number, name: string, extra: Partial<SFTPItem> = {}): SFTPItem =>
  ({ id, name, exact: true, kind: 'file', size: 4000, time: 1_700_000_000, mode: 0o644, ...extra })

const HOME: SFTPFolder = {
  id: 1, path: '~', name: 'me', up: 'Users', more: false, unusable: 0, select: 0, missing: '',
  items: [item(2, 'notes.txt'), item(3, 'Sites', { kind: 'folder' })],
}

const saved: SavedConnection = {
  id: 'c1', name: 'shop', displayName: 'shop', host: 'shop.example', port: '', user: 'www', auth: 'auto', keyFile: '', offerToSave: '',
}

const totals = (t: Partial<SFTPTotals>): SFTPTotals =>
  ({ rows: 0, done: 0, failed: 0, retry: 0, stopped: 0, unfinished: 0, bytes: 0, size: 0, speed: 0, ...t })
const state = (s: Partial<SFTPState>): SFTPState => ({
  tab: 'sftp-1', link: 'connecting', error: '', said: '', reason: '', server: 'www@shop.example', port: 0, notice: '', question: null,
  transfers: totals({}), conflict: null, count: null, opening: null, macGot: 0, serverGot: 0, ...s,
})
const PASSWORD: SFTPQuestion = { id: 7, kind: 'password', text: "www@shop.example's password: ", line: '', key: '', other: false }

function fake(overrides: Record<string, (...args: unknown[]) => unknown> = {}) {
  const calls = { open: [] as unknown[][], close: [] as unknown[], folder: [] as unknown[][], answer: [] as unknown[][], state: [] as unknown[] }
  const impl = {
    GetRelayPort: () => 0, // no relay: an SFTP tab doesn't need one
    ListSessions: () => [] as SessionInfo[],
    ListConnections: () => ({ hosts: ['box'], configStatus: 'ok', saved: [saved], savedStatus: 'ok', savedPath: '' }),
    OpenSFTPTab: (...args: unknown[]) => {
      calls.open.push(args)
      return { id: `sftp-${calls.open.length}`, server: 'www@shop.example', port: 0, error: '', detail: '' }
    },
    SFTPState: (id: unknown) => { calls.state.push(id); return state({ tab: id as string }) },
    AnswerSFTPQuestion: (...args: unknown[]) => { calls.answer.push(args) },
    OpenSFTPFolder: (...args: unknown[]) => {
      calls.folder.push(args)
      return { folder: HOME, problem: { code: '', reason: '', name: '' } }
    },
    CloseSFTPTab: (id: unknown) => { calls.close.push(id) },
    ...overrides,
  }
  return { impl, calls }
}

const row = (name = 'shop') => Array.from(document.querySelectorAll<HTMLButtonElement>('button[data-row-key]'))
  .find((b) => b.textContent?.startsWith(name))!
const tabs = () => Array.from(document.querySelectorAll<HTMLElement>('[role="tab"]'))
const options = () => Array.from(document.querySelectorAll('[role="option"] .sftp-row__name'), (n) => n.textContent)

async function click(el: HTMLElement) {
  await act(async () => { el.click() })
  await flush()
}
async function openMenu(el: HTMLElement) {
  await act(async () => { el.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true })) })
  return Array.from(document.querySelectorAll<HTMLElement>('[role="menuitem"]'))
}
async function menu(el: HTMLElement, label: string) {
  await click((await openMenu(el)).find((i) => i.textContent === label)!)
}

describe('App: SFTP tab', () => {
  it('goes from the menu item to the rows of the home folder', async () => {
    const f = fake()
    await mountApp(f.impl)
    await menu(row(), 'Open SFTP')

    expect(f.calls.open).toEqual([['c1', '']])
    expect(f.calls.folder).toEqual([['sftp-1', 'mac', { typed: '', up: false, item: 0, folder: 0 }]])
    expect(options()).toEqual(['Sites', 'notes.txt'])
    expect(document.body.textContent).toContain('Connecting to www@shop.example…')
    expect(f.calls.state).toEqual(['sftp-1'])
  })

  it('names the tab, its tooltip and its close button', async () => {
    const f = fake()
    await mountApp(f.impl)
    await menu(row(), 'Open SFTP')
    const [tab] = tabs()
    expect(tab.textContent).toBe('shop')
    expect(tab.getAttribute('aria-selected')).toBe('true')
    expect(tab.getAttribute('aria-label')).toBe('shop, SFTP')
    expect(tab.querySelector('svg.tab__remote-icon')).not.toBeNull()
    expect(tab.closest('.tab')!.getAttribute('title')).toBe('shop: SFTP on www@shop.example')
    expect(document.querySelector('.tab__close')!.getAttribute('aria-label')).toBe('Close shop, SFTP')
    expect((await openMenu(tab)).map((i) => i.textContent)).toEqual(['Close Tab'])
    expect(document.querySelector('.toolbar-share')).toBeNull()
  })

  it('goes to the open tab, and opens a second one only from its own item', async () => {
    const f = fake()
    await mountApp(f.impl)
    expect((await openMenu(row())).map((i) => i.textContent)).toEqual(['Connect', 'Open SFTP', 'Edit…', 'Duplicate…', 'Delete…'])
    await menu(row(), 'Open SFTP')
    await menu(row('box'), 'Open SFTP')
    expect(f.calls.open[1]).toEqual(['', 'box'])
    expect(tabs()[1].getAttribute('aria-selected')).toBe('true')

    await menu(row(), 'Open SFTP')
    expect(f.calls.open).toHaveLength(2)
    expect(tabs()[0].getAttribute('aria-selected')).toBe('true')

    await menu(row(), 'Open SFTP in New Tab')
    expect(tabs().map((t) => t.textContent)).toEqual(['shop', 'box', 'shop 2'])
    await click(document.querySelector<HTMLElement>('[aria-label="Close shop, SFTP"]')!)
    await menu(row(), 'Open SFTP in New Tab')
    expect(tabs().map((t) => t.textContent)).toEqual(['box', 'shop 2', 'shop']) // the lowest free one
    // The most recently used one of the row, not the first.
    await click(tabs()[1])
    await click(tabs()[0])
    await menu(row(), 'Open SFTP')
    expect(tabs()[1].getAttribute('aria-selected')).toBe('true')
  })

  it('opens one tab for a press that comes twice', async () => {
    let release!: () => void
    const held = new Promise<void>((r) => { release = r })
    const f = fake({ OpenSFTPTab: async () => { await held; return { id: 'sftp-1', server: 'h', port: 0, error: '', detail: '' } } })
    await mountApp(f.impl)
    await menu(row(), 'Open SFTP')
    await menu(row(), 'Open SFTP')
    release()
    await flush()
    expect(tabs()).toHaveLength(1)
  })

  it('shows why it was refused, and opens no tab', async () => {
    const f = fake({ OpenSFTPTab: () => ({ id: '', server: '', port: 0, error: 'key_missing', detail: '~/.ssh/nope' }) })
    await mountApp(f.impl)
    await menu(row(), 'Open SFTP')
    expect(tabs()).toHaveLength(0)
    expect(document.querySelector('.banner-stack')!.textContent).toContain("Couldn't connect to “shop”: the key file ~/.ssh/nope isn't on this Mac.")
  })

  it('closes once with ⌘W and once with the button', async () => {
    const f = fake()
    await mountApp(f.impl)
    await menu(row(), 'Open SFTP')
    await menu(row(), 'Open SFTP in New Tab')
    await act(async () => { wailsEvents.get('menu:close-tab')!() })
    await flush()
    expect(f.calls.close).toEqual(['sftp-2'])
    await click(document.querySelector<HTMLElement>('[aria-label="Close shop, SFTP"]')!)
    expect(f.calls.close).toEqual(['sftp-2', 'sftp-1'])
    expect(tabs()).toHaveLength(0)
  })

  it('stays open when the background service comes back', async () => {
    let up = false
    let release!: () => void
    const session: SessionInfo = {
      id: 's1', name: 'zsh', state: 'running', status: 'idle', createdAt: '2026-01-01T00:00:00Z', hostname: '', webEnabled: false, viewerCount: 0, workDir: '',
    }
    const f = fake({
      GetDaemonError: () => (up ? '' : 'down'),
      ListSessions: () => (up ? [session] : []),
      RetryDaemon: () => new Promise<void>((done) => { release = () => { up = true; done() } }),
    })
    await mountApp(f.impl)
    // Retry is pending while the user opens SFTP.
    await click(document.querySelector<HTMLElement>('[role="alert"] .banner__action')!)
    await menu(row(), 'Open SFTP')
    release()
    await flush()
    expect(tabs().map((t) => t.textContent)).toEqual(['zsh', 'shop'])
    expect(tabs()[1].getAttribute('aria-selected')).toBe('true')
    expect(options()).toEqual(['Sites', 'notes.txt'])
    expect(f.calls.close).toEqual([])
  })

  // An SFTP tab needs no service, so it says nothing about one.
  it('hides neither a failed start of the service nor the sessions when it is back', async () => {
    let up = false
    const session: SessionInfo = {
      id: 's1', name: 'zsh', state: 'running', status: 'idle', createdAt: '2026-01-01T00:00:00Z', hostname: '', webEnabled: false, viewerCount: 0, workDir: '',
    }
    const f = fake({
      GetDaemonError: () => (up ? '' : 'down'),
      ListSessions: () => (up ? [session] : []),
      RetryDaemon: () => null,
    })
    await mountApp(f.impl)
    await menu(row(), 'Open SFTP')
    const alert = () => document.querySelector('[role="alert"]')
    expect(alert()?.textContent).toContain('Unable to connect to session daemon')
    expect(alert()!.closest('.terminal-container')).toBeNull() // the tab's panel covers all of that

    up = true
    await act(async () => { wailsEvents.get('daemon:recovered')!() })
    await flush()
    expect(alert()).toBeNull()
    expect(tabs().map((t) => t.textContent)).toEqual(['zsh', 'shop'])
    expect(tabs()[1].getAttribute('aria-selected')).toBe('true')
    expect(f.calls.close).toEqual([])
  })

  it('gives its list the focus when it opens and when it comes back', async () => {
    const f = fake()
    await mountApp(f.impl)
    const list = () => document.querySelector('.sftp-panel:not([aria-hidden]) [role="listbox"]')
    await menu(row(), 'Open SFTP')
    expect(document.activeElement).toBe(list())
    await menu(row('box'), 'Open SFTP')
    expect(document.activeElement).toBe(list())
    await click(tabs()[0])
    expect(document.activeElement).toBe(list())
    expect(list()!.closest('.sftp-panel')!.id).toBe('tabpanel-sftp:sftp-1')
  })

  it('stays mounted but inert behind another tab', async () => {
    const f = fake()
    await mountApp(f.impl)
    await menu(row(), 'Open SFTP')
    await menu(row('box'), 'Open SFTP')
    const panels = Array.from(document.querySelectorAll<HTMLElement>('.sftp-panel'))
    expect(panels.map((p) => p.getAttribute('aria-hidden'))).toEqual(['true', null])
    expect(f.calls.folder.filter(([, , where]) => !(where as { folder: number }).folder)).toHaveLength(2)
  })
})

describe('App: drops from other apps', () => {
  const session: SessionInfo = {
    id: 's1', name: 'zsh', state: 'running', status: 'idle', createdAt: '2026-01-01T00:00:00Z', hostname: '', webEnabled: false, viewerCount: 0, workDir: '',
  }
  /** What the runtime was told about drops since the last look. */
  const told = () => runtimeCalls.splice(0).filter((k) => k.startsWith('OnFileDrop'))
  /** A drag of these types over what the page shows; true when the page let nobody else hear of it. */
  const refused = (types: string[]) => {
    const heard = vi.fn()
    window.addEventListener('dragover', heard)
    const e = Object.assign(new MouseEvent('dragover', { bubbles: true, cancelable: true }), { dataTransfer: { types, dropEffect: 'copy' } })
    document.body.dispatchEvent(e)
    window.removeEventListener('dragover', heard)
    return e.defaultPrevented && e.dataTransfer.dropEffect === 'none' && heard.mock.calls.length === 0
  }

  it('listens while an SFTP tab is the visible one, and never else', async () => {
    const f = fake({ ListSessions: () => [session] })
    await mountApp(f.impl)
    expect(tabs().map((t) => t.textContent)).toEqual(['zsh'])
    expect(told()).toEqual([])
    await menu(row(), 'Open SFTP')
    expect(told()).toEqual(['OnFileDrop'])
    await click(tabs()[0])
    expect(told()).toEqual(['OnFileDropOff'])
    await click(tabs()[1])
    expect(told()).toEqual(['OnFileDrop'])
    await menu(row('box'), 'Open SFTP') // from one SFTP tab to another: off before on, for Wails takes one listener
    expect(told()).toEqual(['OnFileDropOff', 'OnFileDrop'])
    await act(async () => { wailsEvents.get('menu:close-tab')!() })
    await flush()
    expect(told()[0]).toBe('OnFileDropOff')
    await click(tabs()[0])
    told()
    await click(document.querySelector<HTMLElement>('[aria-label="Close shop, SFTP"]')!)
    expect(told()).toEqual([])
  })

  it('lets a terminal have files as before, and takes no link anywhere', async () => {
    const f = fake({ ListSessions: () => [session] })
    await mountApp(f.impl)
    expect(refused(['Files'])).toBe(false)
    expect(refused(['text/plain'])).toBe(false)
    expect(refused(['text/uri-list', 'text/plain'])).toBe(true)
    expect(refused(['Files', 'text/uri-list'])).toBe(true) // a picture of a web page
  })
})

describe('App: the sign-in of an SFTP tab', () => {
  const tell = async (s: Partial<SFTPState>) => {
    await act(async () => { wailsEvents.get('sftp:state')!(state(s)) })
    await flush()
  }
  const dialog = () => document.querySelector<HTMLElement>('[role="dialog"]')
  const session: SessionInfo = {
    id: 's1', name: 'zsh', state: 'running', status: 'idle', createdAt: '2026-01-01T00:00:00Z', hostname: '', webEnabled: false, viewerCount: 0, workDir: '',
  }

  it('asks in a dialog and sends the answer with the question’s number', async () => {
    const f = fake()
    await mountApp(f.impl)
    await menu(row(), 'Open SFTP')
    const list = document.activeElement
    await tell({ question: PASSWORD })
    expect(dialog()!.textContent).toContain('Sign In to www@shop.example')
    expect(dialog()!.closest('[inert]')).toBeNull()
    await act(async () => { (dialog() as HTMLFormElement).requestSubmit() })
    expect(f.calls.answer).toEqual([['sftp-1', 7, true, '']])
    await tell({})
    expect(dialog()).toBeNull()
    expect(document.activeElement).toBe(list)
    await tell({ link: 'up' })
    expect(f.calls.folder.map((c) => c[1])).toEqual(['mac', 'server'])
    expect(document.activeElement!.getAttribute('aria-label')).toBe('Files in ~ on www@shop.example')
  })

  it('waits with the question while another tab is in front', async () => {
    const f = fake({ GetRelayPort: () => 1234, ListSessions: () => [session] })
    await mountApp(f.impl)
    await menu(row(), 'Open SFTP')
    await click(tabs()[0])
    const terminal = document.querySelector<HTMLElement>('.xterm-helper-textarea')!
    terminal.focus()
    await tell({ question: PASSWORD })
    expect(dialog()).toBeNull()
    expect(document.activeElement).toBe(terminal)
    expect(tabs()[1].textContent).toBe('shop · waiting')
    expect(tabs()[1].getAttribute('aria-label')).toBe('shop, SFTP, waiting for an answer')
    expect(document.querySelector('[aria-label="Close shop, SFTP"]')).not.toBeNull()
    await act(async () => { terminal.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true })) })
    expect(f.calls.answer).toEqual([])

    await click(tabs()[1])
    expect(dialog()!.textContent).toContain('Sign In to')
    expect(dialog()!.contains(document.activeElement)).toBe(true)
    expect(tabs()[1].textContent).toBe('shop')
    expect(tabs()[1].getAttribute('aria-label')).toBe('shop, SFTP')
  })

  it('waits while another dialog is open', async () => {
    const f = fake()
    await mountApp(f.impl)
    await menu(row(), 'Open SFTP')
    await menu(row(), 'Edit…')
    await tell({ question: PASSWORD })
    expect(document.querySelectorAll('[role="dialog"]')).toHaveLength(1)
    expect(dialog()!.textContent).toContain('Edit Connection')
    await click(Array.from(dialog()!.querySelectorAll('button')).find((b) => b.textContent === 'Cancel')!)
    expect(dialog()!.textContent).toContain('Sign In to')
  })

  it('closes the dialog when the link goes, and names the server of the newest attempt', async () => {
    const f = fake()
    await mountApp(f.impl)
    await menu(row(), 'Open SFTP')
    await tell({ link: 'up' })
    await tell({ link: 'lost' })
    expect(document.querySelector('.sftp-panel .banner__message')!.textContent).toBe('SSH connection lost.')
    // The connection was edited meanwhile: nobody types a password for the old server.
    await tell({ link: 'reconnecting', server: 'www@new.example', question: PASSWORD })
    expect(dialog()!.textContent).toContain('Sign In to www@new.example')
    expect(tabs()[0].closest('.tab')!.getAttribute('title')).toBe('shop: SFTP on www@new.example')
    expect(document.querySelector('.sftp-panel .banner__message')!.textContent).toBe('Connecting to www@new.example…')
    await tell({ link: 'lost', reason: 'Connection reset by peer', server: 'www@new.example' })
    expect(dialog()).toBeNull()
    expect(document.querySelector('.sftp-panel .banner__message')!.textContent).toBe("Couldn't reconnect: Connection reset by peer.")
  })

  it('doesn’t let the first answer of a late page undo an event', async () => {
    let release!: () => void
    const held = new Promise<void>((r) => { release = r })
    const f = fake({ SFTPState: async () => { await held; return state({}) } })
    await mountApp(f.impl)
    await menu(row(), 'Open SFTP')
    await tell({ link: 'up' })
    release()
    await flush()
    expect(document.body.textContent).not.toContain('Connecting to')
  })
})

describe('App: the transfers of an SFTP tab', () => {
  const tell = async (s: Partial<SFTPState>) => {
    await act(async () => { wailsEvents.get('sftp:state')!(state({ link: 'up', ...s })) })
    await flush()
  }
  const dialog = () => document.querySelector<HTMLElement>('[role="dialog"]')
  const press = (name: string) => click(Array.from(dialog()!.querySelectorAll('button')).find((b) => b.textContent === name)!)
  const conflict = (id: number, name: string): SFTPConflict => ({
    id, case: 'file', all: false, name, new: name, folder: 'me', keepBoth: `${name} 2`, now: { size: 1, time: 1 }, then: { size: 2, time: 2 },
    sameName: false, link: '', owner: false, gap: '',
  })
  const withAnswers = (f2: Partial<SFTPTransfer> = {}) => {
    const answers: unknown[][] = []
    const starts: unknown[][] = []
    const asked: unknown[][] = []
    const f = fake({
      AnswerSFTPConflict: (...args: unknown[]) => { answers.push(args) },
      StartSFTPTransfers: (...args: unknown[]) => { starts.push(args); return { code: '', reason: '', name: '' } },
      SFTPTransfers: () => [{ id: 1, kind: 'upload', name: 'notes.txt', from: '~/notes.txt', state: 'running', bytes: 30, size: 100, speed: 9, reason: '', part: '', whole: false, unsure: false, retry: false,
        folder: true, reading: false, files: 3, filesDone: 1, failed: 0, links: 0, skipped: 0, partOf: '', of: 0, ...f2 }],
      SFTPTransferDetails: (...args: unknown[]) => { asked.push(args); return { failed: [{ path: 'sub/a', reason: 'the disk is full' }], skipped: [], moreFailed: 0, moreSkipped: 0 } },
    })
    return { ...f, answers, starts, asked }
  }

  it('goes from the button to the row and the line under the tab', async () => {
    const f = withAnswers()
    await mountApp(f.impl)
    await menu(row(), 'Open SFTP')
    await tell({})
    const file = Array.from(document.querySelectorAll<HTMLElement>('[role="option"]')).find((o) => o.textContent!.includes('notes.txt'))!
    await click(file)
    await click(Array.from(document.querySelectorAll<HTMLElement>('.sftp-title button')).find((b) => b.textContent === 'Upload')!)
    expect(f.starts).toEqual([['sftp-1', 'mac', HOME.id, [2], { folder: HOME.id, item: 0 }]])

    const line = () => document.querySelector<HTMLElement>('.tab__progress')!.style.transform
    expect(line()).toBe('scaleX(0)')
    await tell({ transfers: totals({ rows: 1, unfinished: 1, bytes: 30, size: 100, speed: 9 }) })
    expect(document.querySelector('.sftp-transfers')!.textContent).toContain('0 of 1 done, 30 bytes of 100 bytes, 9 bytes/s')
    expect(document.querySelector('.sftp-transfers [role="listitem"]')!.textContent).toContain('notes.txt')
    expect(line()).toBe('scaleX(0.3)')
    await tell({ transfers: totals({ rows: 1, done: 1, bytes: 100, size: 100 }) })
    expect(line()).toBe('scaleX(0)')
  })

  it('asks about a name in the tab in front, one question after the other', async () => {
    const f = withAnswers()
    await mountApp(f.impl)
    await menu(row(), 'Open SFTP')
    await tell({ conflict: conflict(3, 'a.txt') })
    expect(dialog()!.textContent).toContain('“a.txt” already exists in “me”')
    expect(document.activeElement!.textContent).toBe('Skip')
    await press('Replace')
    expect(f.answers).toEqual([['sftp-1', 3, 'replace', false]])
    await tell({ conflict: conflict(4, 'b.txt') })
    expect(document.querySelectorAll('[role="dialog"]')).toHaveLength(1)
    expect(dialog()!.textContent).toContain('“b.txt” already exists')
    expect(document.activeElement!.textContent).toBe('Skip')
    await tell({})
    expect(dialog()).toBeNull()
    expect(document.activeElement!.getAttribute('role')).toBe('listbox')
  })

  it('waits with the question while another tab is in front', async () => {
    const f = withAnswers()
    await mountApp(f.impl)
    await menu(row(), 'Open SFTP')
    await menu(row('box'), 'Open SFTP')
    await tell({ conflict: conflict(3, 'a.txt') })
    expect(dialog()).toBeNull()
    expect(tabs()[0].textContent).toBe('shop · waiting')
    await click(tabs()[0])
    expect(tabs()[0].textContent).toBe('shop')
    expect(dialog()!.textContent).toContain('“a.txt” already exists')
    expect(f.answers).toEqual([])
  })

  it('shows the question that was first, a delete or a name that exists, and never swaps them', async () => {
    const f = withAnswers()
    const erase = (id: number): SFTPCount => ({ id, items: 0, links: false, done: true, reason: '', of: 1, kind: 'folder', folders: true, path: '/docs', names: ['docs'] })
    await mountApp(f.impl)
    await menu(row(), 'Open SFTP')
    await menu(row('box'), 'Open SFTP')
    await tell({ count: erase(3) })
    expect(dialog()).toBeNull()
    expect(tabs()[0].textContent).toBe('shop · waiting')
    await click(tabs()[0])
    expect(dialog()!.textContent).toContain('Delete “docs”?')
    await tell({ count: erase(3), conflict: conflict(4, 'a.txt') })
    expect(document.querySelectorAll('[role="dialog"]')).toHaveLength(1)
    expect(dialog()!.textContent).toContain('Delete “docs”?')
    await tell({ count: erase(5), conflict: conflict(4, 'a.txt') })
    expect(document.querySelectorAll('[role="dialog"]')).toHaveLength(1)
    expect(dialog()!.textContent).toContain('“a.txt” already exists')
    await tell({ count: erase(5) })
    expect(dialog()!.textContent).toContain('Delete “docs”?')
    await menu(row(), 'Edit…')
    expect(document.querySelectorAll('[role="dialog"]')).toHaveLength(1)
    expect(dialog()!.textContent).toContain('Edit Connection')
  })

  it('passes Apply to all on', async () => {
    const f = withAnswers()
    await mountApp(f.impl)
    await menu(row(), 'Open SFTP')
    await tell({ conflict: { ...conflict(3, 'a.txt'), all: true } })
    await click(dialog()!.querySelector<HTMLElement>('input[type="checkbox"]')!)
    await press('Replace')
    expect(f.answers).toEqual([['sftp-1', 3, 'replace', true]])
    await tell({ conflict: { ...conflict(4, 'b.txt'), all: true } })
    expect(dialog()!.querySelector<HTMLInputElement>('input[type="checkbox"]')!.checked).toBe(false)
  })

  it('opens the details of a folder, and holds a question back until they are closed', async () => {
    const f = withAnswers({ name: 'docs', state: 'partly', failed: 1, retry: true })
    await mountApp(f.impl)
    await menu(row(), 'Open SFTP')
    await tell({ transfers: totals({ rows: 1, failed: 1, retry: 1 }) })
    await click(document.querySelector<HTMLElement>('[aria-label="Details docs"]')!)
    expect(f.asked).toEqual([['sftp-1', 1]])
    expect(dialog()!.textContent).toContain("“docs”: What Wasn't Copied")
    expect(dialog()!.textContent).toContain('sub/a')
    await tell({ transfers: totals({ rows: 1, failed: 1, retry: 1 }), conflict: conflict(3, 'a.txt') })
    expect(document.querySelectorAll('[role="dialog"]')).toHaveLength(1)
    await press('Close')
    expect(dialog()!.textContent).toContain('“a.txt” already exists')
  })

  it('shows one dialog at a time', async () => {
    const f = withAnswers()
    await mountApp(f.impl)
    await menu(row(), 'Open SFTP')
    await menu(row(), 'Edit…')
    await tell({ conflict: conflict(3, 'a.txt') })
    expect(document.querySelectorAll('[role="dialog"]')).toHaveLength(1)
    expect(dialog()!.textContent).toContain('Edit Connection')
    await press('Cancel')
    expect(dialog()!.textContent).toContain('“a.txt” already exists')
  })
})

describe('App: closing and quitting with unfinished transfers', () => {
  const dialogs = () => Array.from(document.querySelectorAll<HTMLElement>('[role="dialog"]'))
  const text = () => dialogs().map((d) => Array.from(d.querySelectorAll('h2, p, button'), (e) => e.textContent).join(' | ')).join(' || ')
  const press = (name: string) => click(Array.from(document.querySelectorAll<HTMLElement>('[role="dialog"] button')).find((b) => b.textContent === name)!)
  const fire = async (event: string) => { await act(async () => { wailsEvents.get(event)!() }); await flush() }
  const tell = async (s: Partial<SFTPState>) => {
    await act(async () => { wailsEvents.get('sftp:state')!(state({ link: 'up', ...s })) })
    await flush()
  }
  const CONFLICT: SFTPConflict = {
    id: 3, case: 'file', all: false, name: 'a.txt', new: 'a.txt', folder: 'me', keepBoth: 'a 2.txt', now: { size: 1, time: 1 }, then: { size: 2, time: 2 },
    sameName: false, link: '', owner: false, gap: '',
  }
  const QUESTION = "Close “shop”? | 3 transfers aren't finished. Closing the tab cancels them. Files already copied stay. | Keep Open | Cancel Transfers and Close"
  /** n is what Go answers. */
  const open = async (n: { is: number }, overrides: Record<string, (...args: unknown[]) => unknown> = {}) => {
    const asked: unknown[] = []
    const f = fake({ UnfinishedSFTPTransfers: (tab: unknown) => { asked.push(tab); return n.is }, ListSessionsChecked: () => [], SFTPTransfers: () => [], ...overrides })
    await mountApp(f.impl)
    await menu(row(), 'Open SFTP')
    await tell({})
    return { ...f, asked }
  }

  it('asks before ⌘W, the button and the menu close a tab, and closes on one button only', async () => {
    const n = { is: 3 }
    const f = await open(n)
    const ways = [
      () => fire('menu:close-tab'),
      () => click(document.querySelector<HTMLElement>('[aria-label="Close shop, SFTP"]')!),
      () => menu(tabs()[0], 'Close Tab'),
    ]
    for (const close of ways) {
      await close()
      expect(text()).toBe(QUESTION)
      expect(document.activeElement!.textContent).toBe('Keep Open')
      await fire('menu:close-tab') // a second ⌘W is no answer
      expect(text()).toBe(QUESTION)
      await press('Keep Open')
      expect(dialogs()).toHaveLength(0)
    }
    expect(f.asked.every((t) => t === 'sftp-1')).toBe(true)
    expect(f.calls.close).toEqual([])
    await fire('menu:close-tab')
    n.is = 0 // all over while the question is open
    await fire('menu:close-tab')
    expect(text()).toBe(QUESTION)
    await act(async () => { document.activeElement!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true })) })
    expect(dialogs()).toHaveLength(0)
    expect(tabs()).toHaveLength(1)
    await fire('menu:close-tab')
    expect(f.calls.close).toEqual(['sftp-1'])
    expect(tabs()).toHaveLength(0)
  })

  it('says that it is closing until the transfers have cleared up', async () => {
    let release!: () => void
    const f = await open({ is: 1 }, { CloseSFTPTab: () => new Promise<void>((r) => { release = r }) })
    await fire('menu:close-tab')
    expect(text()).toContain("1 transfer isn't finished. Closing the tab cancels it. Files already copied stay.")
    await press('Cancel Transfers and Close')
    expect(text()).toContain('Closing…')
    expect(tabs()).toHaveLength(1)
    release()
    await flush()
    expect(dialogs()).toHaveLength(0)
    expect(tabs()).toHaveLength(0)
    expect(f.calls.open).toHaveLength(1)
  })

  it('puts an SFTP dialog aside for the question, and back after it', async () => {
    const f = await open({ is: 2 })
    await tell({ conflict: CONFLICT })
    for (const [event, title, keep] of [['menu:close-tab', 'Close “shop”?', 'Keep Open'], ['app:quit-requested', 'Quit Portty?', 'Keep Running']]) {
      expect(dialogs()[0].textContent).toContain('“a.txt” already exists')
      await fire(event)
      expect(dialogs()).toHaveLength(1)
      expect(dialogs()[0].textContent).toContain(title)
      await press(keep)
    }
    expect(dialogs()).toHaveLength(1)
    expect(dialogs()[0].textContent).toContain('“a.txt” already exists')
    expect(document.activeElement!.textContent).toBe('Skip')
    // The quit question comes before the one about the tab.
    await fire('menu:close-tab')
    await fire('app:quit-requested')
    await fire('menu:close-tab')
    expect(dialogs()).toHaveLength(1)
    expect(dialogs()[0].textContent).toContain('Quit Portty?')
    expect(f.calls.close).toEqual([])
  })

  it('puts Move… aside for the question, keeps what was typed, and shows no other dialog under it', async () => {
    const moved: unknown[][] = []
    const none = { code: '', reason: '', name: '' }
    await open({ is: 2 }, { MoveSFTPItems: (...args: unknown[]) => { moved.push(args); return { problem: none, select: 0, failed: 0 } } })
    await menu(document.querySelector<HTMLElement>('.sftp-row')!, 'Move…')
    expect(text()).toBe('Move “Sites” | Cancel | Move Item')
    const field = () => dialogs()[0].querySelector('input')!
    await act(async () => {
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(field(), '~/x')
      field().dispatchEvent(new Event('input', { bubbles: true }))
    })
    await tell({ conflict: CONFLICT })
    for (const [event, keep] of [['menu:close-tab', 'Keep Open'], ['app:quit-requested', 'Keep Running']]) {
      await fire(event)
      expect(dialogs()).toHaveLength(1)
      expect(dialogs()[0].textContent).not.toContain('Move')
      await press(keep)
      expect(dialogs()).toHaveLength(1)
      expect(field().value).toBe('~/x')
    }
    await press('Move Item')
    expect(moved).toEqual([['sftp-1', 'mac', HOME.id, [3], { folder: HOME.id, item: 0, typed: '~/x' }]])
    expect(text()).toContain('“a.txt” already exists')
  })

  it('shows the permissions of an item on the server, and puts them aside like Move…', async () => {
    const changed: unknown[][] = []
    await open({ is: 2 }, { SetSFTPPermissions: (...args: unknown[]) => { changed.push(args); return { problem: { code: '', reason: '', name: '' }, select: 0, failed: 0 } } })
    const right = document.querySelectorAll('.sftp-pane')[1]
    const ask = () => menu(right.querySelector<HTMLElement>('.sftp-row')!, 'Permissions…⌘I')
    await ask()
    expect(dialogs()[0].textContent).toContain('Permissions for “Sites”')
    const write = () => dialogs()[0].querySelector<HTMLInputElement>('[aria-label="Group, write"]')!
    const was = write().checked
    await act(async () => { write().click() })
    await fire('menu:close-tab')
    expect(dialogs()).toHaveLength(1)
    expect(dialogs()[0].textContent).not.toContain('Permissions')
    await press('Keep Open')
    expect(write().checked).toBe(!was)
    await press('Change Permissions')
    expect(changed).toEqual([['sftp-1', HOME.id, [3], was ? 0 : 0o020, was ? 0o020 : 0]])
    expect(dialogs()).toHaveLength(0)
    await ask()
    expect(dialogs()).toHaveLength(1)
    await tell({ link: 'lost' })
    expect(dialogs()).toHaveLength(0)
  })

  it('counts the transfers of all tabs when the user quits', async () => {
    const f = await open({ is: 2 })
    await fire('app:quit-requested')
    expect(f.asked).toEqual([''])
    expect(text()).toBe("Quit Portty? | 2 SFTP transfers aren't finished. Quit Everything cancels them. Quit GUI Only lets them go on. | Keep Running | Quit GUI Only | Quit Everything")
  })

  it('waits for no answer that never comes', async () => {
    const f = await open({ is: 0 }, { UnfinishedSFTPTransfers: () => new Promise(() => {}), CloseSFTPTab: () => new Promise(() => {}) })
    await tell({ transfers: totals({ rows: 4, unfinished: 4 }) })
    vi.useFakeTimers()
    try {
      const wait = async (ms: number) => { await act(async () => { await vi.advanceTimersByTimeAsync(ms) }) }
      await fire('app:quit-requested')
      await wait(2000)
      expect(text()).toContain('Quit Portty? | No active sessions.')
      await press('Keep Running')
      await fire('menu:close-tab') // what the page knows has to do
      await wait(2000)
      expect(text()).toContain("4 transfers aren't finished.")
      await press('Cancel Transfers and Close')
      expect(text()).toContain('Closing…')
      await wait(6000)
      expect(dialogs()).toHaveLength(0)
      expect(tabs()).toHaveLength(0)
    } finally {
      vi.useRealTimers()
    }
    expect(f.calls.open).toHaveLength(1)
  })
})

describe('App: no SFTP in web mode', () => {
  it('has no item, no tab, no panel and no call', async () => {
    window.history.pushState({}, '', '/app/?session=s1&cap=good')
    const fetchMock = vi.fn(async () => new Response('{}', { status: 200 }))
    vi.stubGlobal('fetch', fetchMock)
    try {
      const f = fake()
      await mountApp(f.impl)
      expect(document.querySelector('[data-row-key]')).toBeNull()
      expect(document.body.innerHTML).not.toContain('SFTP')
      expect(document.querySelector('.sftp-panel')).toBeNull()
      expect(runtimeCalls.filter((k) => k.startsWith('OnFileDrop'))).toEqual([])
      await act(async () => { wailsEvents.get('sftp:state')?.(state({ question: PASSWORD })) })
      expect(document.querySelector('[role="dialog"]')).toBeNull()
      expect(f.calls).toEqual({ open: [], close: [], folder: [], answer: [], state: [] })
    } finally {
      vi.unstubAllGlobals()
    }
  })
})
