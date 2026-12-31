// Portty 31 (FILE-05, FILE-06): edits that aren't on their server and have no editor: the banner at the start, the
// list, and their rows in the SFTP tab.
//
// The App mounts with the Wails bridge faked (appHarness). Go's part is played by the test: edits() is its event.

import { describe, it, expect, vi, afterEach } from 'vitest'
import React, { act } from 'react'

import { mountApp, unmountApp, flush, wailsEvents } from './appHarness'
import { shownDate } from '../../lib/fileList'
import type { SavedConnection, SFTPEdit, SFTPEditAnswer, SFTPEditCounts, SFTPEditQuestion, SFTPFolder, SFTPItem, SFTPOpened, SFTPState } from '../../wailsjs/go/main/App'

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
  state: 'kept', reason: '', unsafe: '', unreadable: '', gone: false, missing: false, readOnly: false, cut: false, size: 4, got: 0, edited: AT, saved: 0, question: null, ...e,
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
    UploadSFTPEdit: () => 'id:c1', DiscardSFTPEdit: () => ({ moved: [], problem: OK }), CloseSFTPEdit: () => null, SaveSFTPEditAgain: () => null, AnswerSFTPEdit: () => ({ edit: null, text: '', copy: '', app: '', problem: OK }), OpenSFTPTab: () => ({ id: `sftp-${++last}`, server: 'www@shop.example', port: 0, error: '', detail: '' }), ...more,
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
    const conflict = { id: 7, case: 'file', all: false, name: 'big.iso', new: 'big.iso', folder: '/srv', keepBoth: 'big 2.iso', now: { size: 1, time: 1 }, then: { size: 1, time: 1 }, sameName: false, link: '', owner: false, gap: '' }
    await start([])
    await openTab('sftp-1')
    await link('sftp-1', { conflict })
    const theirs = title()
    expect(theirs).toContain('big.iso')
    await edits(asking())
    expect(title()).toBe(theirs)
    await link('sftp-1')
    expect(title()).toBe('“nginx.conf” changed on the server')
    await link('sftp-1', { conflict })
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
    await act(async () => { answer({ edit: next, text: 'theirs', copy: 'nginx (your version).conf', app: '', problem: OK }) })
    await flush()
    expect(names()).toEqual(['shop', 'nginx.conf', 'files'])
    expect([front().textContent, area()!.value, dialog()]).toEqual(['nginx.conf', 'theirs', null])
    expect(document.querySelector('.sftp-panel:not(.sftp-panel--hidden)')!.textContent).toContain('Your version is in Downloads as “nginx (your version).conf”.')
    expect(calls.filter(([name]) => name === 'CloseSFTPEdit')).toEqual([])
  })
})

describe('App: opening a file that has an edit', () => {
  const asks = (...list: Partial<SFTPEdit>[]): SFTPOpened =>
    ({ kind: 'text', name: 'nginx.conf', mime: '', key: 'k1', size: 0, data: null, edit: null, text: '', kept: list.map(edit), app: '', other: null, closed: '', problem: OK })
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

describe('App: what ends while edits are not on their server', () => {
  const counts = (c: Partial<SFTPEditCounts> = {}): SFTPEditCounts => ({ unsent: 0, inApps: 0, app: '', writing: [], cut: [], unsafe: 0, reason: '', ...c })
  const FULL = { code: 'failed', reason: 'the disk is full', name: '' }
  const TWO = "2 files have edits that aren't on the server. They're kept on this Mac, and you can upload them later."
  const mine = edit({ tab: 'sftp-1', state: 'open' })
  /** What the dialog says, line by line, and its buttons. */
  const says = () => dialog() && [title(), ...Array.from(dialog()!.querySelectorAll('.edits-line'), (l) => l.textContent), '|', ...Array.from(dialog()!.querySelectorAll('button'), (b) => b.textContent)]
  const fire = async (event: string, ...args: unknown[]) => { await act(async () => { wailsEvents.get(event)!(...args) }); await flush() }
  const closeShop = () => click(document.querySelector<HTMLElement>('[aria-label^="Close shop, SFTP"]')!)
  const type = async (text: string) => { await act(async () => { area()!.value = text; area()!.dispatchEvent(new Event('input', { bubbles: true })) }) }
  const of = (calls: unknown[][], ...names: string[]) => calls.filter(([name]) => names.includes(name as string))

  /** An SFTP tab with an editor in front, in which something was typed. now is what Go answers; tests change it. */
  async function typing(now: { counts: SFTPEditCounts | null; draft?: unknown; unfinished?: number }, more: Parameters<typeof mountApp>[0] = {}) {
    const calls = await start([], {
      OpenSFTPFile: () => ({ kind: 'text', name: 'nginx.conf', mime: 'text/plain', key: 'k1', size: 4, data: null, edit: mine, text: 'one', kept: null, problem: OK }),
      DraftSFTPEdit: () => {
        if (now.draft) wailsEvents.get('edits:state')!([edit({ ...mine, unsafe: FULL.reason })])
        return now.draft ?? OK
      },
      SFTPEditCounts: () => now.counts, UnfinishedSFTPTransfers: () => now.unfinished ?? 0, CloseSFTPTab: () => null, SFTPEditsKept: () => null, ListSessionsChecked: () => [],
      QuitAll: () => null, QuitGUIOnly: () => null, ...more,
    })
    await openTab('sftp-1')
    const row = document.querySelectorAll('.sftp-panel:not(.sftp-panel--hidden) .sftp-pane')[1].querySelector<HTMLElement>('[role="option"]')!
    await act(async () => { row.dispatchEvent(new MouseEvent('dblclick', { bubbles: true })) })
    await flush()
    await type('mine')
    calls.length = 0
    return calls
  }

  it('closing the SFTP tab asks once, after the newest text is kept, and takes its editors with it', async () => {
    const calls = await typing({ counts: counts({ unsent: 2 }) })
    await closeShop()
    expect(calls).toEqual([['UnfinishedSFTPTransfers', 'sftp-1'], ['DraftSFTPEdit', 'e1', 'mine'], ['SFTPEditCounts', 'sftp-1', '', {}]])
    expect(says()).toEqual(['Close “shop”?', TWO, '|', 'Keep Open', 'Close Tab'])
    expect(document.activeElement!.textContent).toBe('Keep Open')
    expect(named(dialog()!, 'Close Tab').className).toBe('button button--primary')
    await act(async () => { document.activeElement!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true })) })
    expect([dialog(), tabs().length]).toEqual([null, 2])
    await closeShop()
    calls.length = 0
    await press('Close Tab')
    expect(calls).toEqual([['CloseSFTPEdit', 'e1', true], ['CloseSFTPTab', 'sftp-1']])
    expect([dialog(), tabs()]).toEqual([null, []])
  })

  it.each([
    ['one', { unsent: 1, cut: ['a.conf'] }, 0, ["1 file has an edit that isn't on the server. It's kept on this Mac, and you can upload it later.", 'The file on the server may be cut short.'], 'Close Tab'],
    ['several, two cut short', { unsent: 2, cut: ['a.conf', 'b.conf'] }, 0, [TWO, '“a.conf”: The file on the server may be cut short.', '“b.conf”: The file on the server may be cut short.'], 'Close Tab'],
    ['transfers too', { unsent: 2 }, 3, ["3 transfers aren't finished. Closing the tab cancels them. Files already copied stay.", TWO], 'Cancel Transfers and Close'],
    ['written into', { unsent: 2, writing: ['a.conf'] }, 0, [TWO, 'Portty is writing into “a.conf” right now. If you go on, that file stays cut short until you upload again.'], 'Close Tab'],
    ['not kept', { unsafe: 1, reason: 'the disk is full' }, 0, ["1 edit can't be kept on this Mac: the disk is full. It is lost if you go on."], 'Close Tab'],
    ['open in an app', { inApps: 1, app: 'Nova' }, 0, ['1 file is open in Nova. After closing, later saves there stay on this Mac.'], 'Close Tab'],
    ['several in it', { inApps: 1200, app: 'Nova' }, 0, ['1,200 files are open in Nova. After closing, later saves there stay on this Mac.'], 'Close Tab'],
    ['open in several apps, and not uploaded', { inApps: 2, unsent: 2 }, 0, ['2 files are open in other apps. After closing, later saves there stay on this Mac.', TWO], 'Close Tab'],
    ['open in an app, and transfers', { inApps: 2, app: 'Nova' }, 1, ["1 transfer isn't finished. Closing the tab cancels it. Files already copied stay.", '2 files are open in Nova. After closing, later saves there stay on this Mac.'], 'Cancel Transfers and Close'],
    ['kept and not', { unsent: 2, unsafe: 2, reason: 'the disk is full', cut: ['a.conf'] }, 0, [TWO, "2 edits can't be kept on this Mac: the disk is full. They are lost if you go on.", '“a.conf”: The file on the server may be cut short.'], 'Close Tab'],
  ] as const)('closing the SFTP tab says what becomes of them: %s', async (_name, c, unfinished, lines, button) => {
    await typing({ counts: counts(c as Partial<SFTPEditCounts>), unfinished })
    await closeShop()
    expect(says()).toEqual(['Close “shop”?', ...lines, '|', 'Keep Open', button])
    expect(named(dialog()!, button).className).toBe(`button button--${unfinished || 'unsafe' in c ? 'destructive' : 'primary'}`)
  })

  it('closing the SFTP tab asks nothing when all is on the server, and its editors go with it', async () => {
    const calls = await typing({ counts: counts() })
    await closeShop()
    expect([dialog(), tabs(), of(calls, 'CloseSFTPEdit', 'CloseSFTPTab')]).toEqual([null, [], [['CloseSFTPEdit', 'e1', true], ['CloseSFTPTab', 'sftp-1']]])
  })

  it('no editor closes, and none asks, behind the question about its SFTP tab', async () => {
    const calls = await typing({ counts: counts({ unsent: 1 }) })
    await closeShop()
    const asks = says()
    calls.length = 0
    await act(async () => { wailsEvents.get('menu:close-tab')!() })
    await flush()
    expect(says()).toEqual(asks)
    await press('Keep Open')
    expect([dialog(), tabs().length, calls]).toEqual([null, 2, []])
  })

  it('leaves the edit to the other tab of its server, as a row', async () => {
    const calls = await typing({ counts: counts({ unsent: 1 }) })
    await click(tabs()[0])
    const row = Array.from(document.querySelectorAll<HTMLElement>('button[data-row-key]')).find((b) => b.textContent!.includes('shop'))!
    await act(async () => { row.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true })) })
    await click(Array.from(document.querySelectorAll<HTMLElement>('[role="menuitem"]')).find((i) => i.textContent!.startsWith('Open SFTP in New Tab'))!)
    await link('sftp-2')
    await click(tabs()[0])
    await closeShop()
    expect(of(calls, 'SFTPEditCounts')).toEqual([['SFTPEditCounts', 'sftp-1', '', {}]])
    await press('Close Tab')
    await edits({})
    expect([names(), rows()]).toEqual([['shop 2'], [['nginx.conf', `Edited ${DATE}, not uploaded`]]])
  })

  it('a text that cannot be kept is lost only after the question said so', async () => {
    const now: Parameters<typeof typing>[0] = { counts: counts({ unsent: 1 }) }
    const calls = await typing(now)
    await closeShop()
    now.draft = FULL // the disk is full while the question is open, and something was typed after all
    now.counts = counts({ unsafe: 1, reason: 'the disk is full' })
    area()!.value = 'mine, newer'
    await press('Close Tab')
    expect(of(calls, 'CloseSFTPEdit', 'CloseSFTPTab')).toEqual([])
    expect(of(calls, 'SFTPEditCounts')[1]).toEqual(['SFTPEditCounts', 'sftp-1', '', { e1: 'the disk is full' }])
    expect(says()![1]).toBe("1 edit can't be kept on this Mac: the disk is full. It is lost if you go on.")
    await press('Close Tab')
    expect([dialog(), tabs(), of(calls, 'CloseSFTPEdit', 'CloseSFTPTab')]).toEqual([null, [], [['CloseSFTPEdit', 'e1', true], ['CloseSFTPTab', 'sftp-1']]])
  })

  it('quitting keeps every text first, and says what becomes of the edits', async () => {
    const calls = await typing({ counts: counts({ unsent: 1, unsafe: 1, reason: 'the disk is full', writing: ['a.conf'], cut: ['b.conf'] }) })
    await fire('app:quit-requested')
    expect(of(calls, 'DraftSFTPEdit', 'SFTPEditCounts')).toEqual([['DraftSFTPEdit', 'e1', 'mine'], ['SFTPEditCounts', '', '', {}]])
    const text = Array.from(dialog()!.querySelectorAll('.dialog__body > p'), (p) => p.textContent)
    expect(text).toEqual([
      "1 file has an edit that isn't on the server. Quit Everything keeps it on this Mac for later.",
      "1 edit can't be kept on this Mac: the disk is full. It is lost if you go on.",
      'Portty is writing into “a.conf” right now. Quit Everything leaves that file cut short until you upload again.',
    ])
    expect(document.activeElement!.textContent).toBe('Keep Running')
    await press('Quit GUI Only')
    expect(of(calls, 'CloseSFTPEdit', 'CloseSFTPTab', 'QuitAll', 'QuitGUIOnly')).toEqual([['QuitGUIOnly']])
    expect([tabs().length, area()!.value]).toEqual([2, 'mine'])
  })

  it('no question waits longer than two seconds for a text, or for a Go that hangs', async () => {
    const never = () => new Promise(() => {})
    const calls = await typing({ counts: null }, { DraftSFTPEdit: never, SFTPEditCounts: never })
    await edits({ ...mine, state: 'edited' }, { id: 'e2', key: 'k2' })
    vi.useFakeTimers()
    try {
      const wait = async (ms: number) => { await act(async () => { await vi.advanceTimersByTimeAsync(ms) }) }
      await fire('app:quit-requested')
      await wait(1900)
      expect(dialog()).toBeNull()
      await wait(200)
      expect(of(calls, 'SFTPEditCounts')).toEqual([['SFTPEditCounts', '', '', { e1: 'it took too long' }]])
      expect(dialog()!.textContent).toContain("1 edit can't be kept on this Mac: it took too long. It is lost if you go on.")
      expect(dialog()!.textContent).toContain("1 file has an edit that isn't on the server. Quit Everything keeps it on this Mac for later.")
    } finally { vi.useRealTimers() }
  })

  it('a question names the files in Mac apps also when Go hangs', async () => {
    const calls = await typing({ counts: null }, { SFTPEditCounts: () => new Promise(() => {}) })
    const inApp = { tab: 'sftp-1', app: 'Nova' }
    await edits({ ...inApp, state: 'open' }, { ...inApp, id: 'e2', key: 'k2', state: 'failed', reason: 'x' }, { ...inApp, id: 'e3', key: 'k3', state: 'opening' }, { id: 'e4', key: 'k4', app: 'Zed' })
    await closeShop()
    await act(async () => { await new Promise((r) => setTimeout(r, 600)) })
    expect(says()).toEqual(['Close “shop”?', '2 files are open in Nova. After closing, later saves there stay on this Mac.',
      "1 file has an edit that isn't on the server. It's kept on this Mac, and you can upload it later.", '|', 'Keep Open', 'Close Tab'])
    await press('Close Tab')
    expect(of(calls, 'StopSFTPEdit', 'DiscardSFTPEdit', 'CloseSFTPTab')).toEqual([['CloseSFTPTab', 'sftp-1']]) // Go ends the watching with the tab, and keeps the copies
  })

  it('quitting names the files in Mac apps, and Quit GUI Only ends nothing', async () => {
    const calls = await typing({ counts: counts({ inApps: 2, app: 'Nova', unsent: 1 }) })
    await fire('app:quit-requested')
    expect(Array.from(dialog()!.querySelectorAll('.dialog__body > p'), (p) => p.textContent)).toEqual([
      "1 file has an edit that isn't on the server. Quit Everything keeps it on this Mac for later.",
      '2 files are open in other apps. After Quit Everything, later saves there stay on this Mac.',
    ])
    calls.length = 0
    await press('Quit GUI Only')
    expect(calls).toEqual([['QuitGUIOnly']])
  })

  it('keeps every text when Go asks for that before an update, and says so', async () => {
    const calls = await typing({ counts: counts() })
    await fire('edits:keep', 7)
    expect(calls).toEqual([['DraftSFTPEdit', 'e1', 'mine'], ['SFTPEditsKept', 7]])
    calls.length = 0
    await fire('edits:keep', 8)
    expect(calls).toEqual([['SFTPEditsKept', 8]])
  })

  it.each([
    ['one', { unsent: 1 }, ["1 edit for this server isn't uploaded. It stays on this Mac, but Portty can't upload it any more."]],
    ['several', { unsent: 2, cut: ['a.conf'], writing: ['b.conf'] }, ["2 edits for this server aren't uploaded. They stay on this Mac, but Portty can't upload them any more."]],
    ['a full disk', { unsafe: 1, reason: 'the disk is full' }, ["1 edit can't be kept on this Mac: the disk is full."]],
    ['open in an app, which goes on', { inApps: 1, app: 'Nova' }, []],
    ['none', {}, []],
  ] as const)('deleting the connection says what becomes of them, and keeps the editors: %s', async (_name, c, lines) => {
    const calls = await typing({ counts: counts(c as unknown as Partial<SFTPEditCounts>) }, { DeleteConnection: () => '' })
    const row = Array.from(document.querySelectorAll<HTMLElement>('button[data-row-key]')).find((b) => b.textContent!.includes('shop'))!
    await act(async () => { row.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true })) })
    await click(Array.from(document.querySelectorAll<HTMLElement>('[role="menuitem"]')).find((i) => i.textContent!.startsWith('Delete'))!)
    expect(of(calls, 'DraftSFTPEdit', 'SFTPEditCounts')).toEqual([['DraftSFTPEdit', 'e1', 'mine'], ['SFTPEditCounts', '', 'id:c1', {}]])
    expect(Array.from(dialog()!.querySelectorAll('.end-session__note'), (l) => l.textContent)).toEqual([expect.stringContaining('An SFTP tab to this server is open.'), ...lines])
    await press('Delete Connection')
    expect([dialog(), tabs().length, of(calls, 'CloseSFTPEdit')]).toEqual([null, 2, []])
  })
})

describe('App: a file in a Mac app', () => {
  const inApp = { tab: 'sftp-1', app: 'Nova', state: 'open' }
  const rows = () => Array.from(document.querySelectorAll('.sftp-panel:not(.sftp-panel--hidden) .sftp-transfers [role="listitem"]'), (r) => r.textContent)
  const press = async (init: KeyboardEventInit) => {
    await act(async () => { document.activeElement!.dispatchEvent(new KeyboardEvent('keydown', { bubbles: true, cancelable: true, ...init })) })
    await flush()
  }

  it('opens by ⌘E in the app that Go names, and is a row of its own tab alone', async () => {
    let app = 'TextEdit'
    const calls = await start([], { SFTPTextApp: () => app, OpenSFTPFile: () => ({ kind: 'text', name: 'nginx.conf', mime: '', key: 'k1', size: 4, data: null, edit: edit(inApp), text: '', kept: null, app: 'Nova', other: null, closed: '', problem: OK }) })
    await openTab('sftp-1')
    app = 'Nova' // the user chose another one in Finder
    await act(async () => { window.dispatchEvent(new Event('focus')) })
    await flush()
    const item = document.querySelectorAll('.sftp-panel .sftp-pane')[1].querySelector<HTMLElement>('[role="option"]')!
    await click(item)
    await act(async () => { item.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true })) })
    expect(Array.from(document.querySelectorAll('[role="menuitem"] .desktop-menu__text'), (i) => i.textContent)).toContain('Open in Nova')
    await press({ key: 'Escape' })
    await press({ key: 'e', metaKey: true })
    expect(calls.filter(([name]) => name === 'OpenSFTPFile')).toEqual([['OpenSFTPFile', 'sftp-1', 2, 5, 'app']])
    expect(document.querySelector('.editor, textarea.editor__text')).toBeNull()

    await edits(inApp)
    expect(rows()).toEqual(['nginx.confOpen in NovaStop Uploading'])
    await openTab('sftp-2', 'files')
    expect(rows()).toEqual([])
    expect(document.body.textContent).not.toContain('not uploaded')
    await edits({ ...inApp, state: 'failed', reason: 'x', edited: AT })
    expect(document.querySelector('[role="tablist"]')!.textContent).toContain('not uploaded')
    expect(document.body.textContent).not.toContain('Edits Not on the Server') // neither the banner's nor the list's
  })

  const opened = (more: Partial<SFTPOpened> = {}) => ({ kind: 'text', name: 'nginx.conf', mime: '', key: 'k1', size: 4, data: null, edit: null, text: '', kept: null, app: 'Nova', other: null, closed: '', problem: OK, ...more })
  const file = () => document.querySelectorAll('.sftp-panel:not(.sftp-panel--hidden) .sftp-pane')[1].querySelector<HTMLElement>('[role="option"]')!
  const inTheApp = async () => {
    await click(file())
    await press({ key: 'e', metaKey: true })
  }
  const message = () => document.querySelector('.sftp-panel:not(.sftp-panel--hidden) .sftp-pane .banner--warning .banner__message')?.textContent
  const panel = () => document.querySelector('.sftp-panel:not(.sftp-panel--hidden)')!
  const nginx = { name: 'nginx.conf', reason: '' }

  it('leads to Settings, and names the app that is chosen there', async () => {
    let now = ''
    await start([], { SFTPTextApp: () => now, SFTPEditorApp: () => ({ name: now, chosen: true, missing: false, copies: 0, bytes: 0, error: '' }), OpenSFTPFile: () => opened({ app: '', problem: { ...nginx, code: 'no_app' } }) })
    await openTab('sftp-1')
    await inTheApp()
    await click(named(panel(), 'Settings…'))
    expect(title()).toBe('General')
    now = 'Nova'
    await click(named(dialog()!, 'Done'))
    expect([dialog(), message()]).toEqual([null, undefined])
    await act(async () => { file().dispatchEvent(new MouseEvent('contextmenu', { bubbles: true })) })
    expect(Array.from(document.querySelectorAll('[role="menuitem"] .desktop-menu__text'), (i) => i.textContent)).toContain('Open in Nova')
  })

  /** An editor of the file, and the SFTP tab in front again. now is what Go answers to the next opening. */
  async function beside(now: { next: Partial<SFTPOpened>; draft: unknown }, more: Parameters<typeof start>[1] = {}) {
    const calls = await start([], {
      ...more,
      OpenSFTPFile: (...args: unknown[]) => (args[3] === 'app' ? opened(now.next) : opened({ edit: edit({ tab: 'sftp-1', state: 'open' }), text: 'one', app: '' })),
      DraftSFTPEdit: () => now.draft,
    })
    await openTab('sftp-1')
    await act(async () => { file().dispatchEvent(new MouseEvent('dblclick', { bubbles: true })) })
    await flush()
    await edits({ tab: 'sftp-1', state: 'open' })
    return calls
  }
  const type = async (text: string) => { await act(async () => { area()!.value = text; area()!.dispatchEvent(new Event('input', { bubbles: true })) }) }

  it('closes the editor that Go closed for it, after the newest text is kept', async () => {
    const now = { next: { edit: edit(inApp), closed: 'e1' }, draft: OK as unknown }
    const calls = await beside(now)
    await type('mine')
    await click(tabs()[0])
    calls.length = 0
    await inTheApp()
    expect(calls.map(([name]) => name)).toEqual(['DraftSFTPEdit', 'OpenSFTPFile'])
    expect([names(), front().textContent]).toEqual([['shop'], 'shop'])
  })

  it('closes it as well when the app then fails, but never one with a text that nobody else has', async () => {
    const now = { next: { closed: 'e1', problem: { ...nginx, code: 'app_failed', reason: 'it is damaged' } }, draft: { code: 'failed', reason: "it's no longer there", name: '' } as unknown }
    await beside(now)
    await type('mine')
    await click(tabs()[0])
    await inTheApp()
    expect([names().length, message()]).toEqual([2, "Couldn't open “nginx.conf” in Nova: it is damaged."])
    await click(tabs()[1])
    expect([area()!.value, panel().textContent]).toEqual(['mine', expect.stringContaining('Your newest text is only in this window')])
    now.draft = OK // it was only once
    await type('mine too')
    await click(tabs()[0])
    await inTheApp()
    expect(names()).toEqual(['shop'])
  })

  it('goes on with an edit that the app left, in the app of today and without an editor', async () => {
    const kept = [edit({ app: 'Nova' })]
    let now: Partial<SFTPOpened> = { edit: edit({ ...inApp, app: 'Zed', state: 'failed', reason: "you haven't uploaded it yet" }), app: 'Zed' }
    const calls = await start([kept[0]], { OpenSFTPFile: () => opened({ kept }), OpenKeptSFTPEdit: () => opened(now) })
    await openTab('sftp-1')
    await inTheApp()
    expect([title(), document.activeElement!.textContent]).toEqual(["“nginx.conf” has an edit that isn't on the server", 'Open My Edit'])
    calls.length = 0
    await click(named(dialog()!, 'Open My Edit'))
    expect([calls, dialog(), names(), message()]).toEqual([[['OpenKeptSFTPEdit', 'sftp-1', 'e1']], null, ['shop'], undefined])
    await edits(now.edit!)
    expect(rows()).toEqual([expect.stringMatching(/^nginx\.confNot uploaded: you haven't uploaded it yetUpload Again/)])

    now = { app: 'Zed', problem: { code: 'app_gone', reason: '', name: '' } }
    await edits(kept[0])
    await inTheApp()
    await click(named(dialog()!, 'Open My Edit'))
    expect(message()).toBe("Zed isn't on this Mac any more. Choose another app in Settings.")
  })

  it('closes the editor that Go closed for that edit', async () => {
    const calls = await beside({ next: { kept: [edit({ id: 'e2', app: 'Nova' })] }, draft: OK }, { OpenKeptSFTPEdit: () => opened({ edit: edit({ ...inApp, id: 'e2' }), closed: 'e1' }) })
    await type('mine')
    await click(tabs()[0])
    await inTheApp()
    calls.length = 0
    await click(named(dialog()!, 'Open My Edit'))
    expect([calls.map(([name]) => name), names()]).toEqual([['OpenKeptSFTPEdit'], ['shop']])
  })

  it('Show goes to the editor tab', async () => {
    const mine = edit({ tab: 'sftp-1', state: 'edited' })
    await beside({ next: { other: mine, problem: { ...nginx, code: 'open_here' } }, draft: OK })
    await edits(mine)
    await click(tabs()[0])
    await inTheApp()
    await click(named(panel(), 'Show'))
    expect([front().textContent, dialog()]).toEqual([expect.stringContaining('nginx.conf'), null])
  })

  it.each<[string, Partial<SFTPEdit>]>([
    ['one from the editor, of another connection', { conn: 'id:c2' }],
    ['one from the app, of a connection that was deleted', { app: 'Nova', conn: 'id:gone', gone: true }],
    ['a failed one that is still watched', { ...inApp, state: 'failed', reason: 'x' }],
  ])('Show opens the list for what waits to be uploaded or discarded: %s', async (_what, e) => {
    const other = edit(e)
    await start([], { OpenSFTPFile: () => opened({ other, problem: { ...nginx, code: other.app ? 'open_there' : 'edit_here' } }) })
    await openTab('sftp-1')
    await edits(other)
    await inTheApp()
    await click(named(panel(), 'Show'))
    expect([title(), dialog()!.querySelector('h3')!.textContent]).toEqual(['Edits Not on the Server', 'nginx.conf'])
  })

  it('Show goes to the SFTP tab with its row, and the row has the keyboard', async () => {
    const other = edit(inApp)
    await start([], { OpenSFTPFile: () => opened({ other, app: '', problem: { ...nginx, code: 'open_there' } }) })
    await openTab('sftp-1')
    await openTab('sftp-2')
    await edits(other)
    await act(async () => { file().dispatchEvent(new MouseEvent('dblclick', { bubbles: true })) })
    await flush()
    await click(named(panel(), 'Show'))
    expect([tabs().indexOf(front()), rows(), dialog()]).toEqual([0, ['nginx.confOpen in NovaStop Uploading'], null])
    expect(document.activeElement).toBe(panel().querySelector('.sftp-transfers [role="list"]'))
  })

  it('shows the row of one whose copy is missing: the server has what Portty knows of it', async () => {
    const other = edit({ ...inApp, state: 'failed', missing: true, reason: 'its copy was moved' })
    await start([], { OpenSFTPFile: () => opened({ other, app: '', problem: { ...nginx, code: 'open_there' } }) })
    await openTab('sftp-1')
    await edits(other, { ...inApp, id: 'e2', key: 'k2', name: 'b', state: 'failed', reason: 'x' })
    await act(async () => { file().dispatchEvent(new MouseEvent('dblclick', { bubbles: true })) })
    await flush()
    await click(named(panel(), 'Show'))
    expect([rows()[0], dialog()]).toEqual(['nginx.confNot uploaded: its copy was movedStop Uploading', null])
    await click(named(panel(), 'Details b'))
    expect(Array.from(dialog()!.querySelectorAll('h3'), (h) => h.textContent)).toEqual(['b'])
  })

  it('lists a failed one with those that nobody watches, and uploads it from there', async () => {
    const calls = await start([])
    await openTab('sftp-1')
    await openTab('sftp-2', 'files')
    await edits({ ...inApp, state: 'failed', reason: 'x' }, { ...inApp, id: 'e2', key: 'k2', name: 'open' }, { ...inApp, id: 'e3', key: 'k3', name: 'waits', state: 'waiting', question: question() })
    await click(tabs()[0])
    await click(named(dialog()!, 'Cancel')) // the question of the third is open
    await edits({ ...inApp, state: 'failed', reason: 'x' }, { ...inApp, id: 'e2', key: 'k2', name: 'open' })
    await click(named(panel(), 'Details nginx.conf'))
    expect(Array.from(dialog()!.querySelectorAll('h3'), (h) => h.textContent)).toEqual(['nginx.conf'])
    calls.length = 0
    const button = (name: string) => click(named(dialog()!, name))
    await button('Discard nginx.conf')
    expect(dialog()!.textContent).toContain("If it's still open in Nova, close it there without saving.")
    await button('Cancel')
    await button('Upload nginx.conf')
    expect([calls, dialog(), tabs().indexOf(front())]).toEqual([[['SaveSFTPEditAgain', 'e1']], null, 0])
  })

  it('asks for its row only while its tab is in front', async () => {
    const calls = await start([])
    await openTab('sftp-1')
    await openTab('sftp-2', 'files')
    calls.length = 0
    await edits({ ...inApp, state: 'waiting', question: question() })
    expect([dialog(), names()]).toEqual([null, ['shop · waiting', 'files']])
    await click(tabs()[0])
    expect(title()).toBe('“nginx.conf” changed on the server')
    await click(named(dialog()!, 'Overwrite'))
    expect(calls).toEqual([['AnswerSFTPEdit', 'e1', 1, 'overwrite']])
  })

  it.each<[string, Partial<SFTPEditAnswer>, string]>([
    ['opened', { edit: edit({ ...inApp, id: 'e9' }), copy: 'nginx (your version).conf' },
      "Your version is in Downloads as “nginx (your version).conf”. The server's version is now open in Nova. Close the older window: saves there no longer reach the server."],
    ['the app failed', { copy: 'nginx (your version).conf', problem: { ...nginx, code: 'app_failed', reason: 'it is damaged' } },
      "Couldn't open “nginx.conf” in Nova: it is damaged. Your version is also in Downloads, as “nginx (your version).conf”."],
    ['there is no app', { app: '', problem: { ...nginx, code: 'no_app' } }, 'This Mac has no app for text files. Choose one in Settings.'],
  ])("says in the pane what became of Get Server's Version: %s", async (_what, answer, text) => {
    let reply = (_: SFTPEditAnswer) => {}
    const calls = await start([], { AnswerSFTPEdit: () => new Promise<SFTPEditAnswer>((r) => { reply = r }) })
    await openTab('sftp-1')
    await edits({ ...inApp, state: 'waiting', question: question() })
    await click(named(dialog()!, "Get Server's Version"))
    expect(named(dialog()!, 'Overwrite').getAttribute('aria-disabled')).toBe('true')
    await edits(answer.edit ? { ...inApp, id: 'e9' } : { ...inApp, state: 'failed', reason: 'it changed on the server' })
    await act(async () => { reply({ edit: null, text: '', copy: '', app: 'Nova', problem: OK, ...answer }) })
    await flush()
    expect(!!named(panel(), 'Settings…')).toBe(answer.problem?.code === 'no_app')
    expect([message(), names(), dialog(), rows().length]).toEqual([text, [answer.edit ? 'shop' : 'shop · not uploaded'], null, 1])
    expect(calls.filter(([name]) => name === 'CloseSFTPEdit')).toEqual([])
  })
})
