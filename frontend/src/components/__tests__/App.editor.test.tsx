// Portty 31 (FILE-04): a text file on the server opens in an editor tab, and Save puts it back.
//
// The App mounts with the Wails bridge faked (appHarness). Go's part is played by the test: edits() is its event.

import { describe, it, expect, vi, afterEach } from 'vitest'
import React, { act } from 'react'

import { mountApp, unmountApp, flush, wailsEvents } from './appHarness'
import type { SavedConnection, SFTPEdit, SFTPFolder, SFTPItem, SFTPOpened, SFTPState } from '../../wailsjs/go/main/App'

vi.mock('../TerminalPanel', () => ({ TerminalPanel: () => React.createElement('textarea', { className: 'xterm-helper-textarea' }) }))
vi.mock('../WebShareSessionView', () => ({ WebShareSessionView: () => null }))

afterEach(async () => {
  await unmountApp()
  window.history.pushState({}, '', '/')
})

const item = (id: number, name: string): SFTPItem => ({ id, name, exact: true, kind: 'file', size: 40, time: 1_700_000_000, mode: 0o644 })
const folder = (id: number): SFTPFolder => ({
  id, path: '/etc/nginx', name: 'nginx', up: 'etc', more: false, unusable: 0, select: 0, missing: '',
  items: [item(5, 'nginx.conf'), item(6, 'README.md'), item(7, 'drawing.svg'), item(8, 'notes.markdown')],
})
const OK = { code: '', reason: '', name: '' }
const TEXT = 'server {\n    listen 80;\n}\n'
const edit = (e: Partial<SFTPEdit> = {}): SFTPEdit => ({
  id: 'e1', key: 'a'.repeat(32), conn: 'id:c1', tab: 'sftp-1', name: 'nginx.conf', path: '/etc/nginx/nginx.conf', server: 'www@shop.example', app: '',
  state: 'open', reason: '', unsafe: '', unreadable: '', readOnly: false, cut: false, size: TEXT.length, got: 0, edited: 0, saved: 0, ...e,
})
const opened = (e: Partial<SFTPEdit> = {}, text = TEXT): SFTPOpened => {
  const one = edit(e)
  return { kind: 'text', name: one.name, mime: 'text/plain', key: one.key, size: one.size, data: null, problem: OK, edit: one, text }
}
const saved: SavedConnection = {
  id: 'c1', name: 'shop', displayName: 'shop', host: 'shop.example', port: '', user: 'www', auth: 'auto', keyFile: '', offerToSave: '',
}
const up = { tab: 'sftp-1', link: 'up', error: '', said: '', reason: '', server: 'www@shop.example', port: 0, notice: '', question: null,
  transfers: { rows: 0, done: 0, failed: 0, retry: 0, stopped: 0, unfinished: 0, bytes: 0, size: 0, speed: 0 }, conflict: null, count: null, opening: null, macGot: 0, serverGot: 0 } as unknown as SFTPState

/** An App with one SFTP tab in front, connected. calls are those that are about a file or an edit, in order. */
async function connected(open: (...args: unknown[]) => unknown = () => opened(), more: Parameters<typeof mountApp>[0] = {}, draft: () => unknown = () => OK) {
  let last = 0
  const calls: unknown[][] = []
  const heard = (name: string, answer: (...args: unknown[]) => unknown) => ({ [name]: (...args: unknown[]) => { calls.push([name, ...args]); return answer(...args) } })
  await mountApp({
    GetRelayPort: () => 4321,
    ListSessions: () => [],
    ListConnections: () => ({ hosts: [], configStatus: 'ok', saved: [saved], savedStatus: 'ok', savedPath: '' }),
    OpenSFTPTab: () => ({ id: `sftp-${++last}`, server: 'www@shop.example', port: 0, error: '', detail: '' }),
    SFTPState: (tab: unknown) => ({ ...up, tab }),
    UnfinishedSFTPTransfers: () => 0,
    OpenSFTPFolder: (...args: unknown[]) => ({ folder: folder(args[1] === 'mac' ? 1 : 2), problem: OK }),
    ...heard('OpenSFTPFile', open),
    ...heard('DraftSFTPEdit', draft),
    ...heard('SaveSFTPEdit', () => OK),
    ...heard('CloseSFTPEdit', () => null),
    ...heard('CloseSFTPTab', () => null),
    ...more,
  })
  await openTab('sftp-1')
  return calls
}

/** Opens an SFTP tab from the connection's row; it gets this ID. */
async function openTab(id: string, fresh = false) {
  const row = document.querySelector<HTMLElement>('button[data-row-key]')!
  await act(async () => { row.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true })) })
  await choose(fresh ? 'Open SFTP in New Tab' : 'Open SFTP')
  await act(async () => { wailsEvents.get('sftp:state')!({ ...up, tab: id }) })
  await flush()
}
const menu = () => Array.from(document.querySelectorAll<HTMLElement>('[role="menuitem"]'))
const choose = (label: string) => click(menu().find((i) => i.textContent!.startsWith(label))!)
async function click(el: HTMLElement) {
  await act(async () => { el.click() })
  await flush()
}
/** What Go tells of its edits. */
async function edits(...list: Partial<SFTPEdit>[]) {
  await act(async () => { wailsEvents.get('edits:state')!(list.map(edit)) })
  await flush()
}
const row = (name: string) =>
  Array.from(document.querySelectorAll('.sftp-panel:not(.sftp-panel--hidden) .sftp-pane')[1].querySelectorAll<HTMLElement>('[role="option"]'))
    .find((r) => r.querySelector('.sftp-row__name')!.textContent === name)!
async function open(name: string) {
  await act(async () => { row(name).dispatchEvent(new MouseEvent('dblclick', { bubbles: true })) })
  await flush()
}
const tabs = () => Array.from(document.querySelectorAll<HTMLElement>('[role="tab"]'))
const front = () => tabs().find((t) => t.getAttribute('aria-selected') === 'true')!
const texts = () => Array.from(document.querySelectorAll<HTMLTextAreaElement>('.editor__text'))
const shown = () => document.querySelector<HTMLElement>('.sftp-panel:not(.sftp-panel--hidden)')!
const area = () => shown().querySelector<HTMLTextAreaElement>('.editor__text')!
const state = () => shown().querySelector('.editor__state')!.textContent
const save = () => shown().querySelector<HTMLButtonElement>('.editor__bar .button')!
/** Types text as WebKit does: the value changes, then the event. */
async function type(text: string) {
  await act(async () => { area().value = text; area().dispatchEvent(new Event('input', { bubbles: true })) })
}
const clock = (ms: number) => new Intl.DateTimeFormat(undefined, { timeStyle: 'short' }).format(ms)

describe('App: a text file on the server', () => {
  it('opens in an editor tab, is changed, and is saved on the server', async () => {
    const calls = await connected()
    await open('nginx.conf')
    expect(calls).toEqual([['OpenSFTPFile', 'sftp-1', 2, 5, 'open']])
    expect(tabs().map((t) => t.textContent)).toEqual(['shop', 'nginx.conf'])
    expect(front().getAttribute('aria-label')).toBe('nginx.conf, editing on shop')
    expect(front().closest('.tab')!.getAttribute('title')).toBe('nginx.conf, /etc/nginx/nginx.conf on www@shop.example')
    expect(front().querySelector('svg')).not.toBeNull()
    expect(area().value).toBe(TEXT)
    expect(document.activeElement).toBe(area())
    expect([area().selectionStart, area().selectionEnd]).toEqual([0, 0])
    expect(area().getAttribute('aria-label')).toBe('nginx.conf, /etc/nginx/nginx.conf on www@shop.example')
    expect([state(), save().getAttribute('aria-disabled')]).toEqual(['', 'true'])
    await click(save())
    expect(calls).toHaveLength(1)

    const next = TEXT.replace('80', '8080')
    await type(next)
    expect([state(), save().getAttribute('aria-disabled')]).toEqual(['Edited', null])
    expect(front().textContent).toBe('nginx.conf · edited')
    expect(front().querySelector('.tab__host')!.textContent).toBe(' · edited')
    expect(front().getAttribute('aria-label')).toBe('nginx.conf, editing on shop, edited')

    await click(save())
    expect(calls.slice(1)).toEqual([['SaveSFTPEdit', 'e1', next]])
    await edits({ state: 'uploading' })
    expect([state(), save().getAttribute('aria-disabled')]).toEqual(['Uploading…', 'true'])
    expect(front().textContent).toBe('nginx.conf · uploading')
    await edits({ saved: 1_800_000_000_000 })
    expect([state(), save().getAttribute('aria-disabled')]).toEqual([`Saved on the server at ${clock(1_800_000_000_000)}`, 'true'])
    expect(front().textContent).toBe('nginx.conf')
    expect(area().value).toBe(next)
    expect(calls).toHaveLength(2)
  })

  it('compares with what the server got last, also when typing went on meanwhile', async () => {
    const calls = await connected()
    await open('nginx.conf')
    await type('one')
    await type(TEXT)
    expect([state(), front().textContent]).toEqual(['', 'nginx.conf'])

    await type('one')
    await click(save())
    await edits({ state: 'uploading' })
    await type('two')
    expect([state(), front().textContent]).toEqual(['Uploading…', 'nginx.conf · uploading'])
    await click(save()) // not while one runs
    await edits({ saved: 1_800_000_000_000 })
    expect([state(), front().textContent]).toEqual(['Edited', 'nginx.conf · edited'])
    await type('one')
    expect(state()).toBe(`Saved on the server at ${clock(1_800_000_000_000)}`)
    expect(calls.slice(1)).toEqual([['SaveSFTPEdit', 'e1', 'one']])
  })

  it('says why it was not uploaded, reads out that and the success alone, and can be saved again', async () => {
    const calls = await connected()
    const spoken = () => shown().querySelector('.editor__state [role="status"]')!.textContent
    await open('nginx.conf')
    await type('one')
    expect(spoken()).toBe('')
    await click(save())
    await edits({ state: 'uploading' })
    expect(spoken()).toBe('')
    await edits({ state: 'failed', reason: 'it changed on the server' })
    expect([state(), spoken(), front().textContent]).toEqual(['Not uploaded', 'Not uploaded', 'nginx.conf · not uploaded'])
    expect(shown().querySelector('.banner__message')!.textContent).toBe('Not uploaded: it changed on the server. Your edit is kept on this Mac.')
    await click(save())
    await edits({ state: 'uploading' })
    expect(shown().querySelector('.banner')).toBeNull()
    await edits({ saved: 1_800_000_000_000 })
    expect(spoken()).toBe(`Saved on the server at ${clock(1_800_000_000_000)}`)
    expect(calls.slice(1)).toEqual([['SaveSFTPEdit', 'e1', 'one'], ['SaveSFTPEdit', 'e1', 'one']])
  })

  it('shows a text and a name as the text they are', async () => {
    const evil = '</textarea><img src=x onerror=alert(1)>'
    await connected(() => opened({ name: evil }, evil))
    await open('nginx.conf')
    expect(area().value).toBe(evil)
    expect(front().textContent).toBe(evil)
    expect(document.querySelectorAll('img')).toHaveLength(0)
  })

  it('has Edit in the menu for Markdown alone, and Open on that stays a preview', async () => {
    const calls = await connected((_tab, _folder, id, how) => (how === 'edit' ? opened({ id: `e${id}`, name: 'README.md' }, '# Hi') :
      { ...opened(), kind: 'markdown', name: 'README.md', mime: 'text/markdown', data: btoa('# Hi'), edit: null, text: '' }))
    URL.createObjectURL = vi.fn(() => 'blob:test/1') as typeof URL.createObjectURL
    URL.revokeObjectURL = vi.fn()
    const itemsOf = async (name: string) => {
      await act(async () => { row(name).dispatchEvent(new MouseEvent('contextmenu', { bubbles: true })) })
      const all = menu().map((i) => i.firstChild!.textContent)
      await act(async () => { document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true })) })
      return all
    }
    for (const [name, has] of [['nginx.conf', false], ['README.md', true], ['drawing.svg', false], ['notes.markdown', true]] as const) {
      const all = await itemsOf(name)
      expect([name, all[0], all.includes('Edit')]).toEqual([name, 'Open', has])
    }
    await open('README.md')
    expect(front().getAttribute('aria-label')).toBe('README.md, preview from shop')
    await click(tabs()[0])
    await act(async () => { row('README.md').dispatchEvent(new MouseEvent('contextmenu', { bubbles: true })) })
    await choose('Edit')
    expect(calls).toEqual([['OpenSFTPFile', 'sftp-1', 2, 6, 'open'], ['OpenSFTPFile', 'sftp-1', 2, 6, 'edit']])
    expect(front().getAttribute('aria-label')).toBe('README.md, editing on shop')
    expect(area().value).toBe('# Hi')
    expect(tabs()).toHaveLength(3)
  })

  it('goes to the editor that has the file already, with what was typed', async () => {
    await connected()
    await open('nginx.conf')
    const mine = area()
    await type('mine')
    await click(tabs()[0])
    await open('nginx.conf')
    expect(tabs()).toHaveLength(2)
    expect(area()).toBe(mine)
    expect([mine.value, document.activeElement === mine]).toEqual(['mine', true])
  })

  it('stays mounted behind another tab, and when the sessions are read anew', async () => {
    let sessions: unknown[] = []
    await connected(undefined, { ListSessions: () => sessions, RetryDaemon: () => null })
    await open('nginx.conf')
    const mine = area()
    await type('mine')
    await click(tabs()[0])
    const panel = mine.closest<HTMLElement>('.sftp-panel')!
    expect(panel.classList.contains('sftp-panel--hidden')).toBe(true)
    expect(panel.inert || panel.hasAttribute('inert')).toBe(true)
    await click(tabs()[1])
    sessions = [{ id: 's1', name: 'zsh', state: 'running', status: 'running', createdAt: '', hostname: '' }]
    await act(async () => { wailsEvents.get('daemon:recovered')!() })
    await flush()
    expect(tabs().map((t) => t.textContent)).toEqual(['zsh', 'shop', 'nginx.conf · edited'])
    expect(texts()).toEqual([mine])
    expect([mine.value, front().textContent]).toEqual(['mine', 'nginx.conf · edited'])
  })

  it('closes with what was typed on this Mac, and only then', async () => {
    let problem = { code: 'failed', reason: 'the disk is full', name: '' }
    const calls = await connected(undefined, {}, () => problem)
    await open('nginx.conf')
    await type('mine')
    calls.length = 0
    const close = () => click(document.querySelector<HTMLElement>('[aria-label="Close nginx.conf"]')!)
    await close()
    expect(calls).toEqual([['DraftSFTPEdit', 'e1', 'mine']])
    await edits({ state: 'open', unsafe: 'the disk is full' })
    expect(area().value).toBe('mine')
    expect(state()).toBe('Edited')
    expect(shown().querySelector('.banner__message')!.textContent).toBe("Portty can't keep a safety copy on this Mac: the disk is full. Save soon.")
    await click(document.querySelector<HTMLElement>('[aria-label="Close shop, SFTP"]')!)
    expect([tabs().length, front().textContent]).toEqual([2, 'nginx.conf · edited'])

    problem = OK
    calls.length = 0
    await close()
    expect(calls).toEqual([['DraftSFTPEdit', 'e1', 'mine'], ['CloseSFTPEdit', 'e1', true]])
    expect(tabs()).toHaveLength(1)
    expect(document.activeElement!.getAttribute('role')).toBe('listbox')
  })

  it('opens a read-only file anew, in the place of its tab', async () => {
    let next = opened({ id: 'r1', readOnly: true })
    const calls = await connected(() => next)
    await open('nginx.conf')
    expect([state(), save(), front().textContent]).toEqual(['Read-only', null, 'nginx.conf'])
    expect(front().getAttribute('aria-label')).toBe('nginx.conf, editing on shop')
    await click(tabs()[0])
    next = opened({ id: 'e2' }, 'new') // may be written to now
    await open('nginx.conf')
    expect(tabs().map((t) => t.textContent)).toEqual(['shop', 'nginx.conf'])
    expect([area().value, area().readOnly, texts().length]).toEqual(['new', false, 1])
    expect(calls.filter(([name]) => name !== 'OpenSFTPFile')).toEqual([])
  })

  it('comes to the front when the tab it replaces is there', async () => {
    let next: unknown = opened({ id: 'r1', readOnly: true })
    await connected(() => next)
    await open('nginx.conf')
    await click(tabs()[0])
    let answer = (_: SFTPOpened) => {}
    next = new Promise<SFTPOpened>((r) => { answer = r })
    await open('nginx.conf')
    await click(tabs()[1])
    await act(async () => { answer(opened({ id: 'r2', readOnly: true }, 'new')) })
    await flush()
    expect([tabs().length, front().textContent, area().value]).toEqual([2, 'nginx.conf', 'new'])
  })

  it('belongs to the SFTP tab it was opened in, also when it is asked for from another', async () => {
    let id = 'e1'
    let owner = 'sftp-1'
    let text = TEXT
    const calls = await connected(() => opened({ id, tab: owner }, text))
    await open('nginx.conf')
    await type('mine')
    await openTab('sftp-2', true)
    expect(front().textContent).toBe('shop 2')
    calls.length = 0
    await open('nginx.conf')
    expect(tabs().map((t) => t.textContent)).toEqual(['shop', 'nginx.conf · edited', 'shop 2'])
    expect([front().textContent, area().value]).toEqual(['nginx.conf · edited', 'mine'])

    await click(document.querySelector<HTMLElement>('[aria-label="Close shop, SFTP"]')!)
    expect(calls).toEqual([['OpenSFTPFile', 'sftp-2', 2, 5, 'open'], ['DraftSFTPEdit', 'e1', 'mine'], ['CloseSFTPEdit', 'e1', true], ['CloseSFTPTab', 'sftp-1']])
    expect(tabs().map((t) => t.textContent)).toEqual(['shop 2'])
    expect(front().textContent).toBe('shop 2')

    ;[id, owner, text] = ['e2', 'sftp-2', 'new']
    await open('nginx.conf')
    expect(tabs().map((t) => t.textContent)).toEqual(['shop 2', 'nginx.conf'])
    expect(area().value).toBe('new')
    expect(front().getAttribute('aria-label')).toBe('nginx.conf, editing on shop 2')
  })
})

describe('App: a browser', () => {
  it('has no editor, and hears of no edit', async () => {
    window.history.pushState({}, '', '/app/?session=s1&cap=tok')
    const called: string[] = []
    await mountApp(Object.fromEntries(['SFTPEdits', 'DraftSFTPEdit', 'SaveSFTPEdit', 'CloseSFTPEdit', 'OpenSFTPFile'].map((k) => [k, () => { called.push(k); return null }])))
    expect([...wailsEvents.keys()]).not.toContain('edits:state')
    expect(called).toEqual([])
    expect(texts()).toHaveLength(0)
  })
})
