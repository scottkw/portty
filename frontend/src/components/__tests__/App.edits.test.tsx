// Portty 31 (FILE-05, FILE-06): edits that aren't on their server and have no editor: the banner at the start, the
// list, and their rows in the SFTP tab.
//
// The App mounts with the Wails bridge faked (appHarness). Go's part is played by the test: edits() is its event.

import { describe, it, expect, vi, afterEach } from 'vitest'
import React, { act } from 'react'

import { mountApp, unmountApp, flush, wailsEvents } from './appHarness'
import { shownDate } from '../../lib/fileList'
import type { SavedConnection, SFTPEdit, SFTPEditAnswer, SFTPEditQuestion, SFTPFolder, SFTPItem, SFTPOpened, SFTPState } from '../../wailsjs/go/main/App'

vi.mock('../TerminalPanel', () => ({ TerminalPanel: () => React.createElement('textarea', { className: 'xterm-helper-textarea' }) }))
vi.mock('../WebShareSessionView', () => ({ WebShareSessionView: () => null }))

afterEach(async () => {
  await unmountApp()
  window.history.pushState({}, '', '/')
})

const AT = 1_760_000_000_000
const DATE = shownDate(AT / 1000)
const OK = { code: '', reason: '', name: '' }
const edit = (e: Partial<SFTPEdit> = {}): SFTPEdit => ({
  id: 'e1', key: 'k1', conn: 'id:c1', tab: '', name: 'nginx.conf', path: '/etc/nginx/nginx.conf', server: 'www@shop.example', app: '',
  state: 'kept', reason: '', unsafe: '', unreadable: '', gone: false, readOnly: false, cut: false, size: 4, got: 0, edited: AT, saved: 0, question: null, ...e,
})
const connection = (id: string, name: string): SavedConnection =>
  ({ id, name, displayName: name, host: `${name}.example`, port: '', user: 'www', auth: 'auto', keyFile: '', offerToSave: '' })
const up = { tab: 'sftp-1', link: 'up', error: '', said: '', reason: '', server: 'www@shop.example', port: 0, notice: '', question: null,
  transfers: { rows: 0, done: 0, failed: 0, retry: 0, stopped: 0, unfinished: 0, bytes: 0, size: 0, speed: 0 }, conflict: null, count: null, opening: null, macGot: 0, serverGot: 0 } as unknown as SFTPState
const item = (id: number, name: string): SFTPItem => ({ id, name, exact: true, kind: 'file', size: 40, time: 1_700_000_000, mode: 0o644 })
const folder = (id: number): SFTPFolder => ({ id, path: '/etc/nginx', name: 'nginx', up: 'etc', more: false, unusable: 0, select: 0, missing: '', items: [item(5, 'nginx.conf')] })

/** An App that finds these edits at its start. calls are those that are about a file or an edit, in order. */
async function start(found: Partial<SFTPEdit>[], more: Parameters<typeof mountApp>[0] = {}) {
  let last = 0
  const calls: unknown[][] = []
  const heard = (name: string, answer: (...args: unknown[]) => unknown) => ({ [name]: (...args: unknown[]) => { calls.push([name, ...args]); return answer(...args) } })
  const answers: Parameters<typeof mountApp>[0] = {
    UploadSFTPEdit: () => 'id:c1', DiscardSFTPEdit: () => OK, CloseSFTPEdit: () => null, AnswerSFTPEdit: () => ({ edit: null, text: '', copy: '' }), OpenSFTPTab: () => ({ id: `sftp-${++last}`, server: 'www@shop.example', port: 0, error: '', detail: '' }), ...more,
  }
  await mountApp({
    GetRelayPort: () => 4321,
    ListSessions: () => [],
    ListConnections: () => ({ hosts: [], configStatus: 'ok', saved: [connection('c1', 'shop'), connection('c2', 'files')], savedStatus: 'ok', savedPath: '' }),
    SFTPEdits: () => found.map(edit),
    SFTPState: (tab: unknown) => ({ ...up, tab }),
    UnfinishedSFTPTransfers: () => 0,
    OpenSFTPFolder: (...args: unknown[]) => ({ folder: folder(args[1] === 'mac' ? 1 : 2), problem: OK }),
    ...Object.fromEntries(Object.entries(answers).flatMap(([name, answer]) => Object.entries(heard(name, answer)))),
  })
  return calls
}
async function click(el: HTMLElement) {
  await act(async () => { el.click() })
  await flush()
}
/** What Go tells of its edits. */
async function edits(...list: Partial<SFTPEdit>[]) {
  await act(async () => { wailsEvents.get('edits:state')!(list.map(edit)) })
  await flush()
}
/** The link of a tab, and what else Go says of it. */
async function link(tab: string, state: Partial<SFTPState> = {}) {
  await act(async () => { wailsEvents.get('sftp:state')!({ ...up, tab, ...state }) })
  await flush()
}
/** Opens an SFTP tab from a connection's row; it gets this ID. */
async function openTab(id: string, name = 'shop') {
  const row = Array.from(document.querySelectorAll<HTMLElement>('button[data-row-key]')).find((b) => b.textContent!.includes(name))!
  await act(async () => { row.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true })) })
  await click(Array.from(document.querySelectorAll<HTMLElement>('[role="menuitem"]')).find((i) => i.textContent!.startsWith('Open SFTP'))!)
  await link(id)
}
const tabs = () => Array.from(document.querySelectorAll<HTMLElement>('[role="tab"]'))
const names = () => tabs().map((t) => t.textContent)
const front = () => tabs().find((t) => t.getAttribute('aria-selected') === 'true')!
const banner = () => document.querySelector<HTMLElement>('.banner-stack .banner')
const dialog = () => document.querySelector<HTMLElement>('[role="dialog"]')
const title = () => dialog()?.querySelector('h2')!.textContent
const named = (el: Element, name: string) => Array.from(el.querySelectorAll('button')).find((b) => (b.getAttribute('aria-label') ?? b.textContent) === name)!
const press = (name: string) => click(named(dialog()!, name))
const rows = () => Array.from(document.querySelectorAll<HTMLElement>('.sftp-panel:not(.sftp-panel--hidden) .sftp-transfers [role="listitem"]'),
  (r) => [r.querySelector('.sftp-row__name')!.textContent, r.querySelector('.sftp-row__detail')!.textContent])

describe('App: the edits that are found at the start', () => {
  it('names one, also without any tab, until it is dismissed', async () => {
    await start([{}, { id: 'open', key: 'k2', tab: 'sftp-9' }])
    expect(tabs()).toHaveLength(0)
    expect(banner()!.textContent).toContain("“nginx.conf” has an edit that isn't on the server.")
    expect([banner()!.className, banner()!.getAttribute('role')]).toEqual(['banner banner--info', 'status'])
    await click(named(banner()!, 'Dismiss'))
    expect(banner()).toBeNull()
    await edits({}, { id: 'e2', key: 'k3', name: 'b' })
    expect(banner()).toBeNull()
  })

  it('counts files, not edits, and only those of the start that are still there', async () => {
    await start([{}, { id: 'e2' }, { id: 'e3', key: 'k3' }, { id: 'e4', key: '', name: '', unreadable: 'x' }, { id: 'e5', key: '', name: '', unreadable: 'x' }])
    expect(banner()!.textContent).toContain("4 files have edits that aren't on the server.")
    await edits({ id: 'e2' }, { id: 'e6', key: 'k6' })
    expect(banner()!.textContent).toContain("“nginx.conf” has an edit that isn't on the server.")
    await edits({ id: 'e2', tab: 'sftp-1' })
    expect(banner()).toBeNull()
  })

  it('says nothing without one, and nothing in a browser', async () => {
    await start([])
    expect(banner()).toBeNull()
    await unmountApp()
    window.history.pushState({}, '', '/app/?session=s1&cap=x')
    await start([{}])
    expect(document.body.textContent).not.toContain('nginx.conf')
    expect(wailsEvents.has('edits:state')).toBe(false)
  })

  it('shows them, and uploads one through a new tab of its server', async () => {
    const calls = await start([{}])
    await click(named(banner()!, 'Show…'))
    expect(title()).toBe('Edits Not on the Server')
    await press('Upload nginx.conf')
    expect(calls).toEqual([['UploadSFTPEdit', 'e1'], ['OpenSFTPTab', 'c1', '']])
    expect([dialog(), front().textContent]).toEqual([null, 'shop'])
    await link('sftp-1')
    expect(rows()).toEqual([['nginx.conf', `Edited ${DATE}, not uploaded`]])
    await edits({ state: 'uploading' })
    expect(rows()).toEqual([['nginx.conf', 'Uploading…']])
    await edits()
    expect([rows(), banner(), document.querySelector('.sftp-transfers')]).toEqual([[], null, null])
  })

  it('goes to the tab that is there, and stays when nothing will come of it', async () => {
    let conn = ''
    const calls = await start([{}], { UploadSFTPEdit: () => conn })
    await openTab('sftp-1')
    await openTab('sftp-2', 'files')
    expect(front().textContent).toBe('files')
    calls.length = 0
    await click(named(banner()!, 'Show…'))
    await press('Upload nginx.conf')
    expect(title()).toBe('Edits Not on the Server')
    conn = 'id:c1'
    await press('Upload nginx.conf')
    expect(calls).toEqual([['UploadSFTPEdit', 'e1'], ['UploadSFTPEdit', 'e1']])
    expect([dialog(), front().textContent]).toEqual([null, 'shop'])
  })

  it('opens the tab of a host that only ssh knows by now', async () => {
    const calls = await start([{ conn: 'alias:box' }], { UploadSFTPEdit: () => 'alias:box' })
    await click(named(banner()!, 'Show…'))
    await press('Upload nginx.conf')
    expect(calls[1]).toEqual(['OpenSFTPTab', '', 'box'])
    expect(front().textContent).toBe('box')
  })
})

describe('App: an edit without an editor, in the tab of its server', () => {
  it('has a row there alone, with its state in the tab bar', async () => {
    const calls = await start([{}])
    await openTab('sftp-1')
    await openTab('sftp-2', 'files')
    expect(rows()).toEqual([])
    await edits({ state: 'waiting', question: { id: 1 } as SFTPEdit['question'] })
    expect(names()).toEqual(['shop · waiting', 'files'])
    expect(tabs()[0].getAttribute('aria-label')).toBe('shop, SFTP, waiting for an answer')
    await edits({ state: 'failed', reason: 'you chose Cancel' })
    expect(names()).toEqual(['shop · not uploaded', 'files'])
    expect(tabs()[0].getAttribute('aria-label')).toBe('shop, SFTP, not uploaded')
    await click(tabs()[0])
    expect(rows()).toEqual([['nginx.conf', 'Not uploaded: you chose Cancel']])
    calls.length = 0
    await click(named(document.querySelector('.sftp-transfers')!, 'Upload Again nginx.conf'))
    expect(calls).toEqual([['UploadSFTPEdit', 'e1']])
    await click(named(document.querySelector('.sftp-transfers')!, 'Details nginx.conf'))
    expect(title()).toBe('Edits Not on the Server')
    await edits({ state: 'edited', tab: 'sftp-1' })
    expect([dialog(), rows(), names()]).toEqual([null, [], ['shop', 'files']])
  })
})

const question = (q: Partial<SFTPEditQuestion> = {}): SFTPEditQuestion =>
  ({ id: 1, kind: 'changed', cause: 'owner', folder: 'nginx', why: '', server: { size: 1, time: 1 }, mine: { size: 1, time: 1 }, problem: OK, ...q })
const area = () => document.querySelector<HTMLTextAreaElement>('.sftp-panel:not(.sftp-panel--hidden) .editor__text')

describe('App: the question of an edit without an editor', () => {
  const asking = (q: Partial<SFTPEditQuestion> = {}, e: Partial<SFTPEdit> = {}): Partial<SFTPEdit> => ({ state: 'waiting', question: question(q), ...e })

  it('opens over the tab of its server alone, one after the other, in the order they came', async () => {
    const calls = await start([])
    await openTab('sftp-1')
    await openTab('sftp-2', 'files')
    calls.length = 0
    await edits(asking({ id: 5 }), asking({ id: 4 }, { id: 'e2', key: 'k2', name: 'first' }))
    expect(dialog()).toBeNull()
    await click(tabs()[0])
    expect(title()).toBe('“first” changed on the server')
    expect(names()).toEqual(['shop', 'files'])
    await press('Overwrite')
    expect(calls).toEqual([['AnswerSFTPEdit', 'e2', 4, 'overwrite']])
    await edits(asking({ id: 5 }))
    expect(title()).toBe('“nginx.conf” changed on the server')
    await press('Cancel')
    expect(calls[1]).toEqual(['AnswerSFTPEdit', 'e1', 5, 'cancel'])
    await edits({ state: 'failed', reason: 'you chose Cancel' })
    expect([dialog(), rows()]).toEqual([null, [['nginx.conf', 'Not uploaded: you chose Cancel']]])
  })

  it.each([
    ['changed', 'Cancel', 'cancel'], ['changed', "Get Server's Version", 'server'], ['changed', 'Overwrite', 'overwrite'],
    ['gone', 'Cancel', 'cancel'], ['gone', 'Create It Again', 'create'], ['into', 'Cancel', 'cancel'], ['into', 'Write into File', 'into'],
  ])('%s takes %s', async (kind, label, action) => {
    const calls = await start([asking({ kind })])
    await openTab('sftp-1')
    calls.length = 0
    await press(label)
    expect(calls).toEqual([['AnswerSFTPEdit', 'e1', 1, action]])
  })

  it('waits for another dialog, and none that comes later takes its place', async () => {
    const conflict = { id: 7, row: 1, kind: 'exists', up: true, name: 'big.iso', folder: '~', theirs: { size: 1, time: 1 }, mine: { size: 1, time: 1 }, more: 0, keepBoth: 'big 2.iso', into: '' }
    await start([])
    await openTab('sftp-1')
    await link('sftp-1', { conflict } as unknown as Partial<SFTPState>)
    const theirs = title()
    expect(theirs).toContain('big.iso')
    await edits(asking())
    expect(title()).toBe(theirs)
    await link('sftp-1')
    expect(title()).toBe('“nginx.conf” changed on the server')
    await link('sftp-1', { conflict } as unknown as Partial<SFTPState>)
    expect(title()).toBe('“nginx.conf” changed on the server')
    await edits()
    expect(title()).toBe(theirs)
  })

  it("opens the server's version in an editor after the tab, and says where the user's is", async () => {
    const next = edit({ id: 'e9', tab: 'sftp-1', state: 'open', edited: 0 })
    let answer = (_: SFTPEditAnswer) => {}
    const calls = await start([asking()], { AnswerSFTPEdit: () => new Promise<SFTPEditAnswer>((r) => { answer = r }) })
    await openTab('sftp-1')
    await openTab('sftp-2', 'files')
    await click(tabs()[0])
    await press("Get Server's Version")
    expect(named(dialog()!, 'Overwrite').getAttribute('aria-disabled')).toBe('true')
    await edits(next)
    await act(async () => { answer({ edit: next, text: 'theirs', copy: 'nginx (your version).conf' }) })
    await flush()
    expect(names()).toEqual(['shop', 'nginx.conf', 'files'])
    expect([front().textContent, area()!.value, dialog()]).toEqual(['nginx.conf', 'theirs', null])
    expect(document.querySelector('.sftp-panel:not(.sftp-panel--hidden)')!.textContent).toContain('Your version is in Downloads as “nginx (your version).conf”.')
    expect(calls.filter(([name]) => name === 'CloseSFTPEdit')).toEqual([])
  })
})

describe('App: opening a file that has an edit', () => {
  const asks = (...list: Partial<SFTPEdit>[]): SFTPOpened =>
    ({ kind: 'text', name: 'nginx.conf', mime: '', key: 'k1', size: 0, data: null, edit: null, text: '', kept: list.map(edit), problem: OK })
  const mine = edit({ tab: 'sftp-1', state: 'edited' })
  const open = async () => {
    const row = document.querySelectorAll('.sftp-panel:not(.sftp-panel--hidden) .sftp-pane')[1].querySelector<HTMLElement>('[role="option"]')!
    await act(async () => { row.dispatchEvent(new MouseEvent('dblclick', { bubbles: true })) })
    await flush()
  }

  it('goes on with it, and then it is neither in the banner nor a row', async () => {
    const calls = await start([{}], { OpenSFTPFile: () => asks({}), OpenKeptSFTPEdit: () => ({ ...asks(), kept: null, edit: mine, text: 'mine' }) })
    await openTab('sftp-1')
    await open()
    expect(title()).toBe("“nginx.conf” has an edit that isn't on the server")
    expect(dialog()!.textContent).toContain(`It was kept on this Mac on ${DATE}.`)
    expect(document.activeElement!.textContent).toBe('Open My Edit')
    await press('Cancel')
    expect([dialog(), names()]).toEqual([null, ['shop']])
    await open()
    calls.length = 0
    await press('Open My Edit')
    await edits(mine)
    expect(calls).toEqual([['OpenKeptSFTPEdit', 'sftp-1', 'e1']])
    expect(names()).toEqual(['shop', 'nginx.conf · edited'])
    expect([front().textContent, area()!.value, dialog(), banner()]).toEqual(['nginx.conf · edited', 'mine', null, null])
    await click(tabs()[0])
    expect(rows()).toEqual([])
  })

  it('says why it could not be opened', async () => {
    await start([{}], { OpenSFTPFile: () => asks({}), OpenKeptSFTPEdit: () => ({ ...asks(), kept: null, problem: { code: 'failed', reason: 'the edit is no longer on this Mac', name: '' } }) })
    await openTab('sftp-1')
    await open()
    await press('Open My Edit')
    expect(names()).toEqual(['shop'])
    expect(document.body.textContent).toContain('Couldn\'t open “nginx.conf”: the edit is no longer on this Mac.')
  })

  it('shows them all when there are several', async () => {
    const calls = await start([{}, { id: 'e2' }], { OpenSFTPFile: () => asks({}, { id: 'e2' }) })
    await openTab('sftp-1')
    await open()
    expect(document.activeElement!.textContent).toBe('Cancel')
    calls.length = 0
    await press('Show…')
    expect([title(), calls]).toEqual(['Edits Not on the Server', []])
  })

  it('waits until its tab is in front, and goes with it', async () => {
    let answer = (_: SFTPOpened) => {}
    await start([{}], { OpenSFTPFile: () => new Promise<SFTPOpened>((r) => { answer = r }) })
    await openTab('sftp-1')
    await open()
    await openTab('sftp-2', 'files')
    await act(async () => { answer(asks({})) })
    await flush()
    expect(dialog()).toBeNull()
    await click(tabs()[0])
    expect(title()).toBe("“nginx.conf” has an edit that isn't on the server")
  })
})
