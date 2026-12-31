// Portty 31 (FILE-04): a text file on the server opens in an editor tab, and Save puts it back.
//
// The App mounts with the Wails bridge faked (appHarness). Go's part is played by the test: edits() is its event.

import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import React, { act } from 'react'

import { mountApp, unmountApp, flush, wailsEvents } from './appHarness'
import type { SavedConnection, SFTPEdit, SFTPEditAnswer, SFTPEditQuestion, SFTPFolder, SFTPItem, SFTPOpened, SFTPState } from '../../wailsjs/go/main/App'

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
  state: 'open', reason: '', unsafe: '', unreadable: '', gone: false, missing: false, readOnly: false, cut: false, size: TEXT.length, got: 0, edited: 0, saved: 0, question: null, ...e,
})
const opened = (e: Partial<SFTPEdit> = {}, text = TEXT): SFTPOpened => {
  const one = edit(e)
  return { kind: 'text', name: one.name, mime: 'text/plain', key: one.key, size: one.size, data: null, problem: OK, edit: one, text, kept: null, app: '', other: null, closed: '' }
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

const dialog = () => document.querySelector<HTMLElement>('[role="dialog"]')
const press = (label: string) => click(Array.from(dialog()!.querySelectorAll('button')).find((b) => b.textContent === label)!)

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
    const calls = await connected(undefined, { SFTPEditCounts: () => ({ unsent: 0, inApps: 0, app: '', writing: [], cut: [], unsafe: 1, reason: 'the disk is full' }) }, () => { // Go tells of the edit before it answers
      wailsEvents.get('edits:state')!([edit(problem.code ? { state: 'open', unsafe: problem.reason } : { state: 'edited' })])
      return problem
    })
    await open('nginx.conf')
    await type('mine')
    calls.length = 0
    const close = () => click(document.querySelector<HTMLElement>('[aria-label="Close nginx.conf"]')!)
    await close()
    expect(calls).toEqual([['DraftSFTPEdit', 'e1', 'mine']])
    await press('Cancel')
    expect(calls).toHaveLength(1)
    expect(area().value).toBe('mine')
    expect(state()).toBe('Edited')
    expect(shown().querySelector('.banner__message')!.textContent).toBe("Portty can't keep a safety copy on this Mac: the disk is full. Your newest text is only in this window, so copy it somewhere safe.")
    await click(document.querySelector<HTMLElement>('[aria-label="Close shop, SFTP"]')!)
    expect(dialog()!.textContent).toContain('It is lost if you go on.')
    await press('Keep Open')
    expect([tabs().length, front().textContent]).toEqual([2, 'nginx.conf · edited'])

    problem = OK
    calls.length = 0
    await close()
    expect(calls).toEqual([['DraftSFTPEdit', 'e1', 'mine']])
    await press("Don't Save")
    expect(calls.slice(1)).toEqual([['CloseSFTPEdit', 'e1', false]])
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

  it.each(['menu:settings', 'menu:new-session', 'app:quit-requested'])('takes no keys from the dialog of %s when it arrives behind it', async (event) => {
    let answer = (_: SFTPOpened) => {}
    await connected(() => new Promise<SFTPOpened>((r) => { answer = r }))
    await open('nginx.conf')
    await act(async () => { wailsEvents.get(event)!() })
    await flush()
    const modal = document.querySelector<HTMLElement>('[aria-modal="true"]')!
    expect(modal.contains(document.activeElement)).toBe(true)
    await act(async () => { answer(opened()) })
    await flush()
    expect([front().textContent, shown().hasAttribute('inert')]).toEqual(['nginx.conf', true])
    expect(modal.contains(document.activeElement)).toBe(true)

    await act(async () => { window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', cancelable: true })) })
    await flush()
    expect(document.querySelector('[aria-modal="true"]')).toBeNull()
    expect([shown().hasAttribute('inert'), document.activeElement]).toEqual([false, area()])
  })

  it('has the keyboard again after a click on its own tab', async () => {
    await connected()
    await open('nginx.conf')
    front().focus() // WebKit takes it from the text; jsdom doesn't
    await click(front())
    expect(document.activeElement).toBe(area())
  })

  it('that was complete when another one was asked for opens behind it, for Go has it open', async () => {
    const answers: ((o: SFTPOpened) => void)[] = []
    const calls = await connected(() => new Promise<SFTPOpened>((r) => { answers.push(r) }))
    const other = { id: 'e2', key: 'b'.repeat(32), name: 'notes.markdown' }
    await open('nginx.conf')
    await open('notes.markdown')
    await act(async () => { answers[0](opened()) })
    await flush()
    expect([tabs().map((t) => t.textContent), front().textContent]).toEqual([['shop', 'nginx.conf'], 'shop'])
    await act(async () => { answers[1](opened(other, 'notes')) })
    await flush()
    expect([tabs().map((t) => t.textContent), front().textContent, area().value]).toEqual([['shop', 'nginx.conf', 'notes.markdown'], 'notes.markdown', 'notes'])

    // The same file twice is one edit, and one tab.
    await click(document.querySelector<HTMLElement>('[aria-label="Close nginx.conf"]')!)
    await click(tabs()[0])
    await open('nginx.conf')
    await open('nginx.conf')
    await act(async () => { answers[2](opened({ id: 'e3' })) })
    await act(async () => { answers[3](opened({ id: 'e3' })) })
    await flush()
    expect([tabs().map((t) => t.textContent), front().textContent]).toEqual([['shop', 'notes.markdown', 'nginx.conf'], 'nginx.conf'])

    // Of one that is only read Go keeps nothing.
    await click(tabs()[0])
    await open('notes.markdown')
    await open('nginx.conf')
    await act(async () => { answers[4](opened({ ...other, id: 'r1', readOnly: true })) })
    await flush()
    expect(tabs()).toHaveLength(3)
    expect(calls.filter(([name]) => name === 'CloseSFTPEdit')).toEqual([['CloseSFTPEdit', 'e1', true]])
  })
})

describe('App: the file changed on the server', () => {
  const question = (q: Partial<SFTPEditQuestion> = {}): SFTPEditQuestion => ({
    id: 3, kind: 'changed', cause: '', folder: '', why: '', server: { size: 7, time: 1_700_000_000 }, mine: { size: 5, time: 1_760_000_000 }, problem: OK, ...q,
  })
  const waits = (q: Partial<SFTPEditQuestion> = {}) => edits({ state: 'waiting', question: question(q) })
  const NOTHING: SFTPEditAnswer = { edit: null, text: '', copy: '', app: '', problem: OK }

  /** An editor with typed text whose save has a question. reply gives Go's answers to it. */
  async function asked(reply: () => unknown = () => NOTHING, draft: () => unknown = () => OK) {
    const calls: unknown[][] = await connected(undefined, { AnswerSFTPEdit: (...args: unknown[]) => { calls.push(['AnswerSFTPEdit', ...args]); return reply() } }, draft)
    await open('nginx.conf')
    await type('mine')
    await click(save())
    calls.length = 0
    return calls
  }

  it('asks only while the editor is in front, and under no other dialog', async () => {
    const calls = await asked()
    await click(tabs()[0])
    await waits()
    expect(dialog()).toBeNull()
    expect(tabs().map((t) => t.textContent)).toEqual(['shop', 'nginx.conf · waiting'])
    expect(tabs()[1].getAttribute('aria-label')).toBe('nginx.conf, editing on shop, waiting')
    await click(tabs()[1])
    expect(dialog()!.textContent).toContain('“nginx.conf” changed on the server')
    expect(document.activeElement!.textContent).toBe('Cancel')
    expect([state(), save().getAttribute('aria-disabled'), shown().hasAttribute('inert') || shown().inert]).toEqual(['Waiting for your answer', 'true', true])

    await act(async () => { wailsEvents.get('app:quit-requested')!() })
    await flush()
    expect(document.querySelectorAll('[role="dialog"], [role="alertdialog"]')).toHaveLength(1)
    expect(dialog()?.textContent ?? '').not.toContain('changed on the server')
    expect(calls).toEqual([])
  })

  it('leaves the keyboard to Settings over its question', async () => {
    await asked()
    await waits()
    await act(async () => { wailsEvents.get('menu:settings')!() })
    await flush()
    expect(document.querySelectorAll('[aria-modal="true"]')).toHaveLength(1)
    expect(document.querySelector('[aria-modal="true"]')!.contains(document.activeElement)).toBe(true)
    await act(async () => { window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', cancelable: true })) })
    await flush()
    expect(document.activeElement!.textContent).toBe('Cancel')
  })

  it('opens the question also for a file that is opened again, and keeps the keyboard in it', async () => {
    await asked()
    await click(tabs()[0])
    await waits()
    await open('nginx.conf')
    expect(front().textContent).toBe('nginx.conf · waiting')
    expect(document.activeElement!.textContent).toBe('Cancel')
  })

  it('Esc cancels, and the keyboard goes back to the text', async () => {
    const calls = await asked()
    await waits()
    await act(async () => { window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', cancelable: true })) })
    expect(calls).toEqual([['AnswerSFTPEdit', 'e1', 3, 'cancel']])
    await edits({ state: 'failed', reason: 'you chose Cancel' })
    expect([dialog(), document.activeElement, area().value]).toEqual([null, area(), 'mine'])
    expect(shown().querySelector('.banner__message')!.textContent).toBe('Not uploaded: you chose Cancel. Your edit is kept on this Mac.')
  })

  it('Overwrite goes with the number of the question that is shown', async () => {
    const calls = await asked()
    await waits()
    await waits({ id: 4 })
    await press('Overwrite')
    expect(calls).toEqual([['AnswerSFTPEdit', 'e1', 4, 'overwrite']])
    await edits({ state: 'uploading' })
    await edits({ saved: 1_800_000_000_000 })
    expect([dialog(), state(), area().value]).toEqual([null, `Saved on the server at ${clock(1_800_000_000_000)}`, 'mine'])
  })

  it('asks what the question is about, and answers that', async () => {
    const calls = await asked()
    await waits({ kind: 'gone' })
    expect(dialog()!.textContent).toContain('“nginx.conf” is no longer on the server')
    await press('Create It Again')
    await waits({ id: 4, kind: 'into', cause: 'folder', folder: 'nginx' })
    expect(dialog()!.textContent).toContain('You can\'t add files to “nginx”')
    await press('Write into File')
    expect(calls).toEqual([['AnswerSFTPEdit', 'e1', 3, 'create'], ['AnswerSFTPEdit', 'e1', 4, 'into']])
  })

  it("shows the server's version in the same tab, with nothing to undo", async () => {
    let answer = (_: SFTPEditAnswer) => {}
    const calls = await asked(() => new Promise((r) => { answer = r }))
    await type('mine, and more')
    await waits()
    await press("Get Server's Version")
    // The newest text is on this Mac before Go is asked.
    expect(calls).toEqual([['DraftSFTPEdit', 'e1', 'mine, and more'], ['AnswerSFTPEdit', 'e1', 3, 'server']])
    await press("Get Server's Version")
    expect(calls).toHaveLength(2)

    // The event can be there before the answer: nobody types into the old text in between.
    const theirs = edit({ id: 'e2', size: 6 })
    await edits(theirs)
    expect(dialog()).not.toBeNull()
    const old = area()
    await act(async () => { answer({ edit: theirs, text: 'theirs', copy: 'nginx (your version).conf', app: '', problem: OK }) })
    await flush()
    expect(dialog()).toBeNull()
    expect(tabs().map((t) => t.textContent)).toEqual(['shop', 'nginx.conf'])
    expect([area().value, area() === old, state(), document.activeElement === area()]).toEqual(['theirs', false, '', true])
    expect(shown().querySelector('.banner__message')!.textContent).toBe('Your version is in Downloads as “nginx (your version).conf”.')
    await act(async () => { area().dispatchEvent(new KeyboardEvent('keydown', { key: 'z', metaKey: true, bubbles: true, cancelable: true })) })
    expect(area().value).toBe('theirs')

    calls.length = 0
    await type('theirs, changed')
    await click(save())
    expect(calls).toEqual([['SaveSFTPEdit', 'e2', 'theirs, changed']])
  })

  it('asks Go for nothing when the newest text is only in the window', async () => {
    let problem = { code: 'failed', reason: 'the disk is full', name: '' }
    const calls = await asked(undefined, () => problem)
    await type('mine, and more')
    await edits({ state: 'waiting', question: question(), unsafe: 'the disk is full' })
    await press("Get Server's Version")
    expect(calls).toEqual([['DraftSFTPEdit', 'e1', 'mine, and more']])
    expect(dialog()!.querySelector('[role="alert"]')!.textContent).toBe("Couldn't put your version in Downloads: the disk is full. Nothing was changed.")
    expect(area().value).toBe('mine, and more')
    problem = OK
    await press("Get Server's Version")
    expect(calls.slice(-1)).toEqual([['AnswerSFTPEdit', 'e1', 3, 'server']])
  })

  it('stays with the reason when Go changed nothing', async () => {
    const calls = await asked()
    await waits()
    await press("Get Server's Version")
    await waits({ problem: { code: 'server', reason: "you don't have permission", name: '' } })
    expect(dialog()!.querySelector('[role="alert"]')!.textContent).toBe("Couldn't get the server's version: you don't have permission. Your version is unchanged.")
    expect(area().value).toBe('mine')
    await press('Overwrite')
    expect(calls.slice(-1)).toEqual([['AnswerSFTPEdit', 'e1', 3, 'overwrite']])
  })

  it("gives the server's version back when its tab was closed meanwhile", async () => {
    let answer = (_: SFTPEditAnswer) => {}
    const calls = await asked(() => new Promise((r) => { answer = r }))
    await waits()
    await press("Get Server's Version")
    calls.length = 0
    await click(document.querySelector<HTMLElement>('[aria-label="Close nginx.conf"]')!)
    await press('Keep for Later')
    await act(async () => { answer({ edit: edit({ id: 'e2' }), text: 'theirs', copy: 'x', app: '', problem: OK }) })
    await flush()
    expect(calls).toEqual([['CloseSFTPEdit', 'e1', true], ['CloseSFTPEdit', 'e2', true]])
    expect([tabs().length, dialog()]).toEqual([1, null])
  })
})

describe('App: a browser', () => {
  it('has no editor, and hears of no edit', async () => {
    window.history.pushState({}, '', '/app/?session=s1&cap=tok')
    const called: string[] = []
    await mountApp(Object.fromEntries(['SFTPEdits', 'DraftSFTPEdit', 'SaveSFTPEdit', 'CloseSFTPEdit', 'AnswerSFTPEdit', 'OpenSFTPFile'].map((k) => [k, () => { called.push(k); return null }])))
    expect([...wailsEvents.keys()]).not.toContain('edits:state')
    expect(called).toEqual([])
    expect(texts()).toHaveLength(0)
  })
})

describe('App: closing an editor with changes', () => {
  const link = (l: Partial<SFTPState>) => act(async () => { wailsEvents.get('sftp:state')!({ ...up, ...l }) })
  const TITLE = 'Save your changes to “nginx.conf”?'
  const EDITED = "Save uploads them to www@shop.example. If you don't save, they are deleted."
  const KEEP = "Portty can keep them on this Mac so you can upload them later. If you don't save, they are deleted."
  const UPLOADING = "The upload isn't finished. It goes on if you close the tab, and Portty keeps your changes on this Mac until it's done."
  const CUT = ' The file on the server may be cut short.'
  const LATER = ['Cancel', "Don't Save", 'Keep for Later']
  const question = (kind: string) => ({ id: 1, kind, cause: 'owner', folder: 'nginx', why: '', server: { size: 1, time: 1 }, mine: { size: 1, time: 1 }, problem: OK })
  const says = () => dialog() && [dialog()!.querySelector('h2')!.textContent, dialog()!.querySelector('.dialog__body')!.textContent, ...Array.from(dialog()!.querySelectorAll('button'), (b) => b.textContent)]
  const byButton = () => click(document.querySelector<HTMLElement>('[aria-label="Close nginx.conf"]')!)
  const byKey = async () => { await act(async () => { wailsEvents.get('menu:close-tab')!() }); await flush() }
  const byMenu = async () => {
    await act(async () => { front().dispatchEvent(new MouseEvent('contextmenu', { bubbles: true })) })
    await click(menu().find((i) => i.textContent!.startsWith('Close Tab'))!)
  }

  // The editor's safety copy comes 0.8 s after the last key. On a busy Mac that was in the middle of a test, so here time stands still.
  beforeEach(() => { vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] }) })
  afterEach(() => { vi.useRealTimers() })
  async function typed(more: Parameters<typeof mountApp>[0] = {}, draft: () => unknown = () => OK) {
    const calls = await connected(undefined, more, draft)
    await open('nginx.conf')
    await type('mine')
    await edits({ state: 'edited' })
    calls.length = 0
    return calls
  }

  it('asks nothing without changes', async () => {
    for (const close of [byButton, byMenu, byKey]) {
      const calls = await connected()
      await open('nginx.conf')
      await type('mine')
      await type(TEXT)
      await close()
      expect(dialog()).toBeNull()
      expect([tabs().length, calls.slice(-1)]).toEqual([1, [['CloseSFTPEdit', 'e1', true]]])
      await unmountApp()
    }
  })

  it.each([
    ['edited', {}, {}, EDITED, ['Cancel', "Don't Save", 'Save']],
    ['edited, link down', { state: 'edited' }, { link: 'lost' }, `They aren't uploaded yet. ${KEEP}`, LATER],
    ['not uploaded', { state: 'failed', reason: 'the disk is full' }, {}, `They aren't uploaded yet. ${KEEP}`, LATER],
    ['waiting', { state: 'waiting', question: question('changed') }, {}, `Portty needs an answer before it can upload them. ${KEEP}`, LATER],
    ['uploading', { state: 'uploading' }, {}, UPLOADING, ['Cancel', 'Keep for Later']],
  ] as const)('says what becomes of them: %s', async (_name, now, down, text, buttons) => {
    for (const [close, cut] of [[byButton, false], [byMenu, true], [byKey, false]] as const) {
      const calls = await typed()
      await edits({ state: 'edited', ...now, cut } as Partial<SFTPEdit>)
      await link(down)
      await close()
      expect(calls).toEqual([['DraftSFTPEdit', 'e1', 'mine']])
      expect(says()).toEqual([TITLE, text + (cut ? CUT : ''), ...buttons])
      expect(document.activeElement!.textContent).toBe('Cancel')
      expect(shown().hasAttribute('inert') || shown().inert).toBe(true)
      if (close === byKey) await act(async () => { document.activeElement!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true })) })
      else await press('Cancel')
      await flush()
      expect(dialog()?.textContent ?? '').not.toContain(TITLE)
      expect([tabs().length, calls.length, area().value]).toEqual([2, 1, 'mine'])
      await unmountApp()
    }
  })

  it('Save closes the tab once the server has it', async () => {
    const calls = await typed()
    await byKey()
    await press('Save')
    expect(calls.slice(1)).toEqual([['SaveSFTPEdit', 'e1', 'mine']])
    await edits({ state: 'edited' }) // a late one of the safety copy
    await edits({ state: 'uploading' })
    expect([tabs().length, dialog()]).toEqual([2, null])
    await edits({ saved: 1_800_000_000_000 })
    expect([tabs().length, calls.slice(2)]).toEqual([1, [['CloseSFTPEdit', 'e1', true]]])
  })

  it.each([
    ['it fails', { state: 'failed', reason: 'the disk is full' }],
    ['it asks', { state: 'waiting', question: question('gone') }],
    ['typing went on', { state: 'edited', saved: 1_800_000_000_000 }],
  ] as const)('Save leaves the tab, now and later, when %s', async (_name, end) => {
    const calls = await typed()
    await byKey()
    await press('Save')
    await edits({ state: 'uploading' })
    if (end.state === 'edited') await type('mine, newer')
    await edits(end as Partial<SFTPEdit>)
    expect(tabs()).toHaveLength(2)
    await edits({ saved: 1_800_000_000_001 })
    expect([tabs().length, calls.filter(([name]) => name === 'CloseSFTPEdit')]).toEqual([2, []])
  })

  it('Save leaves the tab when this Mac refuses the text', async () => {
    const calls = await typed({ SaveSFTPEdit: () => ({ code: 'failed', reason: 'the disk is full', name: '' }) })
    await byKey()
    await press('Save')
    expect(shown().textContent).toContain("Portty can't keep a safety copy on this Mac: the disk is full.")
    await edits({ state: 'edited', unsafe: 'the disk is full' })
    expect([tabs().length, calls.filter(([name]) => name === 'CloseSFTPEdit')]).toEqual([2, []])
  })

  it('Keep for Later closes and keeps', async () => {
    const calls = await typed()
    await edits({ state: 'failed', reason: 'the disk is full' })
    await byKey()
    await press('Keep for Later')
    expect([tabs().length, calls.slice(1)]).toEqual([1, [['CloseSFTPEdit', 'e1', true]]])
  })

  it('keeps the newest text first, and asks once for two quick closes', async () => {
    let kept = (_: unknown) => {}
    const calls = await typed({}, () => new Promise((r) => { kept = r }))
    await byKey()
    await byKey()
    await byButton()
    expect([dialog(), calls]).toEqual([null, [['DraftSFTPEdit', 'e1', 'mine']]])
    await act(async () => { kept(OK) })
    await flush()
    expect(says()![0]).toBe(TITLE)
    await byKey()
    expect(document.querySelectorAll('[role="dialog"]')).toHaveLength(1)
    await press('Cancel')
    expect([dialog(), tabs().length]).toEqual([null, 2])
  })

  describe('when this Mac cannot keep the newest text', () => {
    const FULL = { code: 'failed', reason: 'the disk is full', name: '' }
    const LOST = "Your newest changes can't be kept on this Mac: the disk is full. They are lost if you go on."
    /** problem is Go's answer to each text, which it tells of the edit first; tests change it. */
    async function full(e: Partial<SFTPEdit> = {}) {
      const go = { problem: FULL }
      const calls = await typed({}, () => {
        wailsEvents.get('edits:state')!([edit({ state: 'edited', ...e, unsafe: go.problem.code && go.problem.reason })])
        return go.problem
      })
      await byKey()
      return { go, calls }
    }

    it('asks all the same, and Cancel changes nothing', async () => {
      const { calls } = await full({ cut: true })
      expect(says()).toEqual([TITLE, LOST + CUT, 'Cancel', "Don't Save"])
      expect([document.activeElement!.textContent, document.activeElement!.className]).toEqual(['Cancel', 'button button--primary'])
      await act(async () => { document.activeElement!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true })) })
      await flush()
      expect([dialog(), tabs().length, area().value, calls]).toEqual([null, 2, 'mine', [['DraftSFTPEdit', 'e1', 'mine']]])
    })

    it("Don't Save closes the tab and deletes the edit", async () => {
      const { calls } = await full()
      expect(says()![1]).toBe(LOST)
      await press("Don't Save")
      expect([dialog(), tabs().length, calls.slice(-1)]).toEqual([null, 1, [['CloseSFTPEdit', 'e1', false]]])
    })

    it("Don't Save deletes nothing when the text could be kept meanwhile, or for another reason not", async () => {
      const { go, calls } = await full()
      go.problem = { ...FULL, reason: 'permission denied' }
      await press("Don't Save")
      expect(says()!.slice(1)).toEqual(["Your newest changes can't be kept on this Mac: permission denied. They are lost if you go on.", 'Cancel', "Don't Save"])
      go.problem = OK
      await press("Don't Save")
      expect(says()!.slice(1)).toEqual([EDITED, 'Cancel', "Don't Save", 'Save'])
      expect([tabs().length, calls.filter(([name]) => name === 'CloseSFTPEdit')]).toEqual([2, []])
    })

    it("Cancel counts while Don't Save looks once more", async () => {
      let answer = (_: unknown) => {}
      const { go, calls } = await full()
      go.problem = new Promise((r) => { answer = r }) as unknown as typeof FULL
      await press("Don't Save")
      await press('Cancel')
      await act(async () => { answer(FULL) })
      await flush()
      expect([dialog(), tabs().length, calls.filter(([name]) => name === 'CloseSFTPEdit')]).toEqual([null, 2, []])
    })

    it('Keep for Later comes back with that question when the disk filled up meanwhile', async () => {
      const { go, calls } = await full({ state: 'failed', reason: 'the connection was lost' })
      await press('Cancel')
      go.problem = OK
      await byKey()
      expect(says()!.slice(2)).toEqual(LATER)
      go.problem = FULL
      area().value = 'mine, newer'
      await press('Keep for Later')
      expect(says()!.slice(1)).toEqual([LOST, 'Cancel', "Don't Save"])
      expect(calls.filter(([name]) => name === 'CloseSFTPEdit')).toEqual([])
    })
  })

  it('steps aside for the quit question, and is still there after it', async () => {
    await typed()
    await byKey()
    await act(async () => { wailsEvents.get('app:quit-requested')!() })
    await flush()
    expect(document.querySelectorAll('[role="dialog"], [role="alertdialog"]')).toHaveLength(1)
    expect(document.body.textContent).not.toContain(TITLE)
    await click(Array.from(document.querySelectorAll<HTMLElement>('[role="dialog"] button, [role="alertdialog"] button')).find((b) => b.textContent === 'Keep Running')!)
    expect(says()![0]).toBe(TITLE)
  })

  it('goes with the tab when the upload ends well meanwhile', async () => {
    const calls = await typed()
    await click(save())
    await edits({ state: 'uploading' })
    await byKey()
    await edits({ saved: 1_800_000_000_000 })
    expect([dialog(), tabs().length, calls.slice(-1)]).toEqual([null, 1, [['CloseSFTPEdit', 'e1', true]]])
  })

  it('does not throw away what is not as the question said any more', async () => {
    const calls = await typed()
    await edits({ state: 'failed', reason: 'the connection was lost' })
    await link({ link: 'reconnecting' })
    await byKey()
    await link({})
    await edits({ state: 'uploading' })
    expect(says()!.slice(2)).toEqual(LATER) // no button moves under the pointer
    await press("Don't Save")
    expect(says()!.slice(1)).toEqual([UPLOADING, 'Cancel', 'Keep for Later'])
    expect([tabs().length, calls.filter(([name]) => name === 'CloseSFTPEdit')]).toEqual([2, []])
  })

  it('asks about a tab behind others in front of it', async () => {
    await typed()
    await click(tabs()[0])
    await byButton()
    expect([front().textContent, says()![0]]).toEqual(['nginx.conf · edited', TITLE])
  })

  it('has the question of a sign-in over the editor', async () => {
    const answered: unknown[][] = []
    await typed({ AnswerSFTPQuestion: (...args: unknown[]) => { answered.push(args) } })
    await link({ link: 'reconnecting', question: { id: 7, kind: 'password', text: "www@shop.example's password: ", line: '', key: '', other: false } } as Partial<SFTPState>)
    expect(dialog()).not.toBeNull()
    await press('Cancel')
    expect(answered[0].slice(0, 3)).toEqual(['sftp-1', 7, false])
  })
})
