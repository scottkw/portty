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
  state: 'open', reason: '', unsafe: '', readOnly: false, cut: false, size: TEXT.length, got: 0, edited: 0, saved: 0, ...e,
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
async function connected(open: (...args: unknown[]) => unknown = () => opened(), more: Parameters<typeof mountApp>[0] = {}) {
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
    ...heard('DraftSFTPEdit', () => OK),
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
})
