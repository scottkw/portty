// Portty 30 (SFTP-03, SFTP-04): the transfer list, word for word (30-UI-SPEC section 5).
// The bindings are fakes; the real copies are transfer_test.go's and M-271's.

import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'

import type { SFTPEdit, SFTPTotals, SFTPTransfer } from '../../wailsjs/go/main/App'

const api = vi.hoisted(() => ({ rows: vi.fn(), cancel: vi.fn(), retry: vi.fn(), clear: vi.fn(), upload: vi.fn(), stop: vi.fn(), again: vi.fn() }))
vi.mock('../../wailsjs/go/main/App', () => ({
  SFTPTransfers: api.rows, CancelSFTPTransfers: api.cancel, RetrySFTPTransfers: api.retry, ClearSFTPTransfers: api.clear, UploadSFTPEdit: api.upload, StopSFTPEdit: api.stop, SaveSFTPEditAgain: api.again,
}))
import { shownDate, shownTime } from '../../lib/fileList'
import { TransferList } from '../TransferList'

const PART = '.big.iso.a1b2c3.portty-part'
const transfer = (r: Partial<SFTPTransfer>): SFTPTransfer => ({
  id: 1, kind: 'upload', name: 'big.iso', from: '~/Sites/big.iso', state: 'waiting', bytes: 0, size: 0, speed: 0,
  reason: '', part: '', whole: false, unsure: false, retry: false,
  folder: false, reading: false, files: 0, filesDone: 0, failed: 0, links: 0, skipped: 0, partOf: '', of: 0, ...r,
})
const sums = (t: Partial<SFTPTotals>): SFTPTotals =>
  ({ rows: 0, done: 0, failed: 0, retry: 0, stopped: 0, unfinished: 0, bytes: 0, size: 0, speed: 0, ...t })
const folder = (r: Partial<SFTPTransfer>) => transfer({ name: 'docs', from: '~/docs', folder: true, ...r })
const RUNNING = { rows: 1, unfinished: 1 }

let root: Root
let box: HTMLDivElement
let all: SFTPTransfer[]
let edits: SFTPEdit[]
const gone = vi.fn()
const details = vi.fn()
const again = vi.fn()
const shownEdits = vi.fn()

beforeEach(() => {
  all = []
  edits = []
  gone.mockReset()
  details.mockReset()
  again.mockReset()
  shownEdits.mockReset()
  api.rows.mockReset().mockImplementation(async (_tab: string, first: number, count: number) => all.slice(first, first + count))
  for (const f of [api.cancel, api.retry, api.clear, api.upload, api.stop, api.again]) f.mockReset().mockResolvedValue(undefined)
  box = document.createElement('div')
  document.body.appendChild(box)
  root = createRoot(box)
})
afterEach(async () => {
  await act(async () => { root.unmount() })
  box.remove()
})

const settle = async () => { for (let i = 0; i < 4; i++) await act(async () => { await Promise.resolve() }) }
async function show(rows: SFTPTransfer[], totals: Partial<SFTPTotals>, connected = true) {
  all = rows
  await act(async () => { root.render(<TransferList tab="sftp-1" totals={sums({ rows: rows.length, ...totals })} connected={connected} onGone={gone} onDetails={details} onDeleteAgain={again} edits={edits} onShowEdits={shownEdits} />) })
  await settle()
}
const section = () => box.querySelector('section')
const header = () => box.querySelector('.sftp-transfers__text')!.textContent
const items = () => Array.from(box.querySelectorAll<HTMLElement>('[role="listitem"]'))
const buttons = (el: Element) => Array.from(el.querySelectorAll('button'), (b) => b.getAttribute('aria-label') ?? b.textContent)
const button = (name: string) => Array.from(box.querySelectorAll('button')).find((b) => (b.getAttribute('aria-label') ?? b.textContent) === name)!
const press = async (name: string) => { await act(async () => { button(name).click() }); await settle() }
const said = () => box.querySelector('[aria-live="polite"]')!.textContent

describe('TransferList: a row', () => {
  it.each<[string, Partial<SFTPTransfer>, string, boolean, string[]]>([
    ['waiting', { state: 'waiting' }, 'Waiting', false, ['Cancel big.iso']],
    ['running', { state: 'running', bytes: 3_100_000, size: 12_000_000, speed: 8_100_000 }, '3.1 MB of 12.0 MB, 8.1 MB/s', true, ['Cancel big.iso']],
    ['stalled', { state: 'stalled', bytes: 3_100_000, size: 12_000_000 }, '3.1 MB of 12.0 MB, Waiting for the server', true, ['Cancel big.iso']],
    ['asking', { state: 'asking', size: 5 }, 'Waiting for your answer', true, ['Cancel big.iso']],
    ['cancelling', { state: 'cancelling' }, 'Cancelling…', false, []],
    ['cancelled', { state: 'cancelled', retry: true }, 'Cancelled', false, ['Retry big.iso']],
    ['done', { state: 'done', bytes: 1, size: 1 }, 'Done, 1 byte', false, []],
    ['skipped', { state: 'skipped' }, 'Skipped', false, []],
    ['link', { state: 'link' }, "Skipped: links aren't copied", false, []],
    ['failed', { state: 'failed', reason: 'the disk is full', retry: true }, 'Failed: the disk is full', false, ['Retry big.iso']],
    ['with a copy that is left', { state: 'failed', reason: 'the connection was lost', part: PART, retry: true },
      `Failed: the connection was lost. An unfinished copy may be left as “${PART}”.`, false, ['Retry big.iso']],
    ['with the whole new file left', { state: 'failed', reason: 'the connection was lost', part: PART, whole: true, retry: true },
      `Failed: the connection was lost. The new file is still there as “${PART}”.`, false, ['Retry big.iso']],
    ['with a last step that nobody answered', { state: 'cancelled', part: PART, whole: true, unsure: true, retry: true },
      `Cancelled. The new file is there as “big.iso” or still as “${PART}”.`, false, ['Retry big.iso']],
  ])('%s', async (_state, r, text, bar, names) => {
    await show([transfer(r)], RUNNING)
    const [item] = items()
    const state = item.querySelector('.sftp-transfers__state')!
    expect(state.textContent).toBe(text)
    expect(state.getAttribute('title')).toBe(text) // it can be cut off
    expect(item.querySelector('progress') !== null).toBe(bar)
    expect(buttons(item)).toEqual(names)
  })

  it.each<[string, Partial<SFTPTransfer>, string, boolean, string[]]>([
    ['being read', { state: 'running', reading: true, files: 1200, size: 40_000_000 }, '1,200 files, 40.0 MB', true, ['Cancel docs']],
    ['being read, stalled', { state: 'stalled', reading: true, files: 1, size: 5 }, '1 file, 5 bytes, Waiting for the server', true, ['Cancel docs']],
    ['running', { state: 'running', files: 340, filesDone: 12, bytes: 5, size: 50, speed: 8_100_000 }, '12 of 340 files, 8.1 MB/s', true, ['Cancel docs']],
    ['running, one file', { state: 'running', files: 1, bytes: 5, size: 50, speed: 9 }, '0 of 1 file, 9 bytes/s', true, ['Cancel docs']],
    ['stalled', { state: 'stalled', files: 340, filesDone: 12, size: 50 }, '12 of 340 files, Waiting for the server', true, ['Cancel docs']],
    ['waiting', { state: 'waiting', reading: true }, 'Waiting', false, ['Cancel docs']],
    ['asking', { state: 'asking', files: 3, size: 5 }, 'Waiting for your answer', true, ['Cancel docs']],
    ['cancelling', { state: 'cancelling', files: 3 }, 'Cancelling…', false, []],
    ['cancelled', { state: 'cancelled', files: 40, filesDone: 12, retry: true }, 'Cancelled after 12 files', false, ['Retry docs']],
    ['cancelled after one', { state: 'cancelled', files: 40, filesDone: 1, failed: 1, retry: true }, 'Cancelled after 1 file', false, ['Retry docs', 'Details docs']],
    ['done', { state: 'done', files: 340, filesDone: 340, size: 40_000_000 }, 'Done, 340 files, 40.0 MB', false, []],
    ['done, one file', { state: 'done', files: 1, filesDone: 1, size: 5 }, 'Done, 1 file, 5 bytes', false, []],
    ['done, with links', { state: 'done', files: 3, filesDone: 3, size: 5, links: 2 }, 'Done, 3 files, 5 bytes, 2 links skipped', false, ['Details docs']],
    ['done, with one link', { state: 'done', files: 3, filesDone: 3, size: 5, links: 1 }, 'Done, 3 files, 5 bytes, 1 link skipped', false, ['Details docs']],
    ['done, with links and others', { state: 'done', files: 4, filesDone: 3, size: 5, links: 2, skipped: 1 }, 'Done, 3 files, 5 bytes, 3 items skipped', false, ['Details docs']],
    ['done, with one other', { state: 'done', files: 4, filesDone: 3, size: 5, skipped: 1 }, 'Done, 3 files, 5 bytes, 1 item skipped', false, ['Details docs']],
    ['partly failed', { state: 'partly', files: 340, filesDone: 338, failed: 2, retry: true }, '338 of 340 files copied, 2 failed', false, ['Retry docs', 'Details docs']],
    ['skipped', { state: 'skipped', skipped: 1 }, 'Skipped', false, []],
    ['failed itself', { state: 'failed', reason: "you don't have permission", failed: 1, retry: true }, "Failed: you don't have permission", false, ['Retry docs']],
    ['failed on the way', { state: 'failed', reason: 'the connection was lost', files: 9, filesDone: 2, failed: 1, retry: true }, 'Failed: the connection was lost', false, ['Retry docs', 'Details docs']],
    ['with the new file of one in it left', { state: 'partly', files: 2, filesDone: 1, failed: 1, part: PART, partOf: 'big.iso', whole: true, unsure: true, retry: true },
      `1 of 2 files copied, 1 failed. The new file is there as “big.iso” or still as “${PART}”.`, false, ['Retry docs', 'Details docs']],
  ])('of a folder: %s', async (_state, r, text, bar, names) => {
    await show([folder(r)], RUNNING)
    const [item] = items()
    expect(item.querySelector('.sftp-transfers__state')!.textContent).toBe(text)
    const progress = item.querySelector('progress')
    expect(progress !== null).toBe(bar)
    if (progress) expect(progress.hasAttribute('value')).toBe(!r.reading)
    expect(buttons(item)).toEqual(names)
  })

  it('opens the details of its folder', async () => {
    await show([folder({ id: 7, state: 'partly', files: 2, filesDone: 1, failed: 1, retry: true })], { failed: 1, retry: 1 })
    expect(button('Details docs').textContent).toBe('Details…')
    await press('Details docs')
    expect(details.mock.calls).toEqual([[7, 'docs', 0]])
  })

  it('has its kind in words, the full source path and the filled part of the bar', async () => {
    await show([transfer({ state: 'running', bytes: 25, size: 100 }), transfer({ id: 2, kind: 'download', name: '<b>x</b>' })], { unfinished: 2 })
    expect(items().map((i) => i.querySelector('svg')!.getAttribute('aria-label'))).toEqual(['Upload', 'Download'])
    expect(items()[0].querySelector('.sftp-row__name')!.getAttribute('title')).toBe('~/Sites/big.iso')
    expect(items()[1].querySelector('.sftp-row__name')!.textContent).toBe('<b>x</b>')
    const bar = items()[0].querySelector('progress')!
    expect([bar.value, bar.max]).toEqual([25, 100])
    expect(button('Cancel big.iso').title).toBe('Cancel')
  })
})

describe('TransferList: a delete', () => {
  const erase = (r: Partial<SFTPTransfer>) => folder({ kind: 'delete', from: '/var/www/docs', of: 1, ...r })

  it.each<[string, Partial<SFTPTransfer>, string, boolean, string[]]>([
    ['waiting', { state: 'waiting', reading: true }, 'Waiting', false, ['Cancel docs']],
    ['reading', { state: 'running', reading: true, files: 1200 }, 'Deleting, 0 of 1,200 items', true, ['Cancel docs']],
    ['running', { state: 'running', files: 1200, filesDone: 1012, failed: 1 }, 'Deleting, 1,012 of 1,200 items', true, ['Cancel docs']],
    ['running, one item', { state: 'running', files: 1 }, 'Deleting, 0 of 1 item', true, ['Cancel docs']],
    ['stalled', { state: 'stalled', files: 9, filesDone: 2 }, 'Deleting, 2 of 9 items, Waiting for the server', true, ['Cancel docs']],
    ['cancelling', { state: 'cancelling', files: 9 }, 'Cancelling…', false, []],
    ['done', { state: 'done', files: 1200, filesDone: 1200 }, 'Deleted, 1,200 items', false, []],
    ['done, one item', { state: 'done', files: 1, filesDone: 1 }, 'Deleted, 1 item', false, []],
    ['cancelled', { state: 'cancelled', files: 9, filesDone: 3, failed: 1 }, 'Cancelled after 3 items', false, []],
    ['cancelled after one', { state: 'cancelled', files: 9, filesDone: 1 }, 'Cancelled after 1 item', false, []],
    ['partly failed', { state: 'partly', files: 1200, filesDone: 1197, failed: 3 }, '1,197 of 1,200 items deleted, 3 failed', false, ['Delete Again docs', 'Details docs']],
    ['failed', { state: 'failed', files: 9, failed: 9, reason: "you don't have permission" }, "Failed: you don't have permission", false, ['Delete Again docs']],
  ])('%s', async (_state, r, text, bar, names) => {
    await show([erase(r)], RUNNING)
    const [item] = items()
    expect(item.querySelector('.sftp-transfers__state')!.textContent).toBe(text)
    expect(item.querySelector('progress') !== null).toBe(bar)
    expect(buttons(item)).toEqual(names)
  })

  it('has its own icon, the number of several items for a name, and a bar of items', async () => {
    await show([erase({ name: '', of: 3, from: '/var/www', state: 'running', files: 8, filesDone: 2 }), erase({ id: 2, state: 'running', reading: true, files: 4 })], { unfinished: 2 })
    const [several, reading] = items()
    expect(several.querySelector('svg')!.getAttribute('aria-label')).toBe('Delete')
    expect(several.querySelector('.sftp-row__name')!.textContent).toBe('3 items')
    expect(several.querySelector('.sftp-row__name')!.getAttribute('title')).toBe('/var/www')
    expect(buttons(several)).toEqual(['Cancel 3 items'])
    const bar = several.querySelector('progress')!
    expect([bar.value, bar.max]).toEqual([2, 8])
    expect(reading.querySelector('progress')!.hasAttribute('value')).toBe(false)
  })

  it('asks again only with a connection, and never through Retry Failed', async () => {
    const left = [erase({ id: 7, state: 'partly', files: 3, filesDone: 1, failed: 2 })]
    await show(left, { failed: 1 })
    expect(button('Delete Again docs').textContent).toBe('Delete Again…')
    expect(buttons(box.querySelector('.sftp-transfers__header')!)).toEqual(['Clear List'])
    expect(header()).toBe('0 of 1 done, 1 failed')
    await press('Delete Again docs')
    expect(again.mock.calls).toEqual([[7, 'docs']])
    await press('Details docs')
    expect(details.mock.calls).toEqual([[7, 'docs', 1]])
    await show(left, { failed: 1 }, false)
    expect(button('Delete Again docs').getAttribute('aria-disabled')).toBe('true')
    await press('Delete Again docs')
    expect(again).toHaveBeenCalledOnce()
    expect(api.retry).not.toHaveBeenCalled()
  })
})

describe('TransferList: the header', () => {
  it.each<[string, Partial<SFTPTotals>, string, string[]]>([
    ['running', { rows: 12, done: 3, unfinished: 9, bytes: 40_000_000, size: 100_000_000, speed: 8_100_000 }, '3 of 12 done, 40.0 MB of 100.0 MB, 8.1 MB/s', ['Cancel All']],
    ['running with no size', { rows: 1, unfinished: 1 }, '0 of 1 done', ['Cancel All']],
    ['some failed', { rows: 12, done: 11, failed: 1, retry: 1 }, '11 of 12 done, 1 failed', ['Retry Failed', 'Clear List']],
    ['only cancelled', { rows: 2, done: 1, retry: 1 }, '1 of 2 done', ['Retry Failed', 'Clear List']],
    ['only a cancelled delete', { rows: 2, done: 1, stopped: 1 }, '1 of 2 done', ['Clear List']],
    ['nothing to retry', { rows: 2, done: 2 }, 'Done', ['Clear List']],
  ])('%s', async (_name, totals, text, names) => {
    await show([], totals)
    expect(section()!.getAttribute('aria-labelledby')).toBe(box.querySelector('h2')!.id)
    expect(box.querySelector('h2')!.textContent).toBe('Transfers')
    expect(header()).toBe(text)
    expect(buttons(box.querySelector('.sftp-transfers__header')!)).toEqual(names)
  })

  it('is not there without rows', async () => {
    await show([], {})
    expect(section()).toBeNull()
    expect(api.rows).not.toHaveBeenCalled()
  })
})

describe('TransferList: what its buttons do', () => {
  it('cancels one row or all, with no question', async () => {
    await show([transfer({ id: 4, name: 'a' }), transfer({ id: 9, name: 'b' })], { unfinished: 2 })
    await press('Cancel b')
    await press('Cancel All')
    expect(api.cancel.mock.calls).toEqual([['sftp-1', [9]], ['sftp-1', []]])
  })

  it('retries one row or all, and clears', async () => {
    await show([transfer({ id: 4, name: 'a', state: 'failed', reason: 'x', retry: true })], { failed: 1, retry: 1 })
    await press('Retry a')
    await press('Retry Failed')
    await press('Clear List')
    expect(api.retry.mock.calls).toEqual([['sftp-1', [4]], ['sftp-1', []]])
    expect(api.clear.mock.calls).toEqual([['sftp-1']])
  })

  it('retries nothing without a connection', async () => {
    await show([transfer({ id: 4, name: 'a', state: 'failed', reason: 'x', retry: true })], { failed: 1, retry: 1 }, false)
    expect(button('Retry a').getAttribute('aria-disabled')).toBe('true')
    expect(button('Retry Failed').getAttribute('aria-disabled')).toBe('true')
    await press('Retry a')
    await press('Retry Failed')
    expect(api.retry).not.toHaveBeenCalled()
  })

  it('ignores a held Return', async () => {
    await show([transfer({})], RUNNING)
    const held = new KeyboardEvent('keydown', { key: 'Enter', repeat: true, bubbles: true, cancelable: true })
    button('Cancel big.iso').dispatchEvent(held)
    expect(held.defaultPrevented).toBe(true)
  })
})

describe('TransferList: many rows, focus and speech', () => {
  const many = Array.from({ length: 500 }, (_, i) => transfer({ id: i + 1, name: `f${i}` }))

  it('is five rows high and asks only for those it draws', async () => {
    await show(many, { unfinished: 500 })
    const list = box.querySelector<HTMLElement>('[role="list"]')!
    expect(list.style.height).toBe('140px')
    expect(api.rows.mock.calls).toEqual([['sftp-1', 0, 25]])
    expect(items()).toHaveLength(25)
    expect(items()[0].getAttribute('aria-setsize')).toBe('500')

    await act(async () => { list.scrollTop = 300 * 28; list.dispatchEvent(new Event('scroll', { bubbles: true })) })
    await settle()
    expect(api.rows.mock.lastCall).toEqual(['sftp-1', 280, 45])
    expect(items()[20].textContent).toContain('f300')
    expect(items()[20].getAttribute('aria-posinset')).toBe('301')
    expect(items()[20].style.top).toBe(`${300 * 28}px`)
  })

  it('asks once at a time, and again after the last change', async () => {
    const answers: (() => void)[] = []
    api.rows.mockImplementation((_t: string, first: number, count: number) => new Promise((done) => { answers.push(() => done(all.slice(first, first + count))) }))
    await show([transfer({ state: 'running', bytes: 1, size: 9 })], RUNNING)
    await show([transfer({ state: 'running', bytes: 5, size: 9 })], RUNNING)
    await show([transfer({ state: 'done', bytes: 9, size: 9 })], { done: 1 })
    expect(api.rows).toHaveBeenCalledTimes(1)
    answers[0]()
    await settle()
    expect(api.rows).toHaveBeenCalledTimes(2)
    answers[1]()
    await settle()
    expect(items()[0].textContent).toContain('Done, 9 bytes')
    expect(api.rows).toHaveBeenCalledTimes(2)
  })

  it('never takes the focus, by coming or by a click', async () => {
    const field = document.body.appendChild(document.createElement('input'))
    field.focus()
    await show([], {})
    await show([transfer({})], RUNNING)
    expect(document.activeElement).toBe(field)
    const down = new MouseEvent('mousedown', { bubbles: true, cancelable: true })
    button('Cancel All').dispatchEvent(down)
    expect(down.defaultPrevented).toBe(true)
    field.remove()
  })

  it('moves the focus of a button that goes to the rows, and gives it back when the list goes', async () => {
    await show([transfer({})], RUNNING)
    button('Cancel All').focus()
    await show([transfer({ state: 'cancelled', retry: true })], { retry: 1 })
    expect(document.activeElement).toBe(box.querySelector('[role="list"]')) // not Clear List: a second Return would press it
    expect(gone).not.toHaveBeenCalled()
    button('Clear List').focus()
    await show([], {})
    expect(gone).toHaveBeenCalledOnce()
  })

  it('says one line when all is over, and nothing about the progress', async () => {
    await show([transfer({ state: 'running' })], { unfinished: 1, bytes: 1, size: 9 })
    expect(said()).toBe('')
    await show([transfer({ state: 'running' })], { unfinished: 1, bytes: 5, size: 9 })
    expect(said()).toBe('')
    await show([transfer({ state: 'done' })], { done: 1 })
    expect(said()).toBe('Transfers finished.')
    await show([transfer({ state: 'failed', reason: 'x' })], { failed: 2 })
    expect(said()).toBe('Transfers finished. 2 failed.')
    expect(box.querySelectorAll('[aria-live], [role="status"], [role="alert"]')).toHaveLength(1)
  })
})

describe('TransferList: edits without an editor', () => {
  const AT = 1_760_000_000_000
  const edit = (e: Partial<SFTPEdit>): SFTPEdit => ({
    id: 'e1', key: 'k1', conn: 'id:c1', tab: '', name: 'nginx.conf', path: '/etc/nginx/nginx.conf', server: 'www@shop', app: '',
    state: 'kept', reason: '', unsafe: '', unreadable: '', gone: false, missing: false, readOnly: false, cut: false, size: 4, got: 0, edited: AT, saved: 0, question: null, ...e,
  })
  const text = (el: Element) => el.querySelector('.sftp-row__detail')!.textContent
  const title = (el: Element) => el.querySelector('.sftp-row__name')!.getAttribute('title')

  it.each<[Partial<SFTPEdit>, string, string[]]>([
    [{}, `Edited ${shownDate(AT / 1000)}, not uploaded`, ['Upload nginx.conf', 'Details nginx.conf']],
    [{ state: 'uploading' }, 'Uploading…', []],
    [{ state: 'waiting' }, 'Waiting for your answer', []],
    [{ state: 'failed', reason: 'the connection was lost' }, 'Not uploaded: the connection was lost', ['Upload Again nginx.conf', 'Details nginx.conf']],
    [{ gone: true }, `Edited ${shownDate(AT / 1000)}, not uploaded`, ['Details nginx.conf']],
    [{ unreadable: 'the text is missing' }, "Portty can't read this copy: the text is missing", ['Details nginx.conf']],
  ])('says how it is: %o', async (e, words, has) => {
    edits = [edit(e)]
    await show([], {})
    const [row] = items()
    expect([text(row), buttons(row)]).toEqual([words, has])
    expect(row.querySelector('svg')!.getAttribute('aria-label')).toBe('Edit of nginx.conf')
    expect(title(row)).toBe('/etc/nginx/nginx.conf')
    expect(row.querySelector('.sftp-row__detail')!.getAttribute('title')).toBe(words)
  })

  it('has a header of its own without a transfer, and no button there', async () => {
    edits = [edit({}), edit({ id: 'e2', edited: AT + 60_000 }), edit({ id: 'e3', key: 'k3', name: 'b', path: '/b' })]
    await show([], {})
    expect([section()!.querySelector('h2')!.textContent, header()]).toEqual(['Editing', '2 files'])
    expect(buttons(box.querySelector('.sftp-transfers__header')!)).toEqual([])
    expect(items().map(title)).toEqual([`/etc/nginx/nginx.conf, edited ${shownDate(AT / 1000)}`, `/etc/nginx/nginx.conf, edited ${shownDate(AT / 1000 + 60)}`, '/b'])
    edits = [edit({})]
    await show([], {})
    expect(header()).toBe('1 file')
    edits = []
    await show([], {})
    expect(section()).toBeNull()
  })

  it('stands above the transfers, which come and go without it', async () => {
    edits = [edit({})]
    await show([transfer({ state: 'failed', reason: 'x', retry: true })], { failed: 1, retry: 1 })
    expect([section()!.querySelector('h2')!.textContent, header()]).toEqual(['Transfers', '0 of 1 done, 1 failed'])
    expect(items().map((r) => r.querySelector('.sftp-row__name')!.textContent)).toEqual(['nginx.conf', 'big.iso'])
    await press('Retry Failed')
    await press('Clear List')
    expect([api.retry.mock.calls, api.clear.mock.calls, api.upload.mock.calls]).toEqual([[['sftp-1', []]], [['sftp-1']], []])
    await show([], {})
    expect(items()).toHaveLength(1)
  })

  it('uploads with a link alone, and keeps the keyboard when the button goes', async () => {
    edits = [edit({})]
    await show([], {}, false)
    expect(button('Upload nginx.conf').getAttribute('aria-disabled')).toBe('true')
    await press('Upload nginx.conf')
    expect(api.upload).not.toHaveBeenCalled()
    await show([], {})
    button('Upload nginx.conf').focus()
    await press('Upload nginx.conf')
    expect(api.upload.mock.calls).toEqual([['e1']])
    edits = [edit({ state: 'uploading' })]
    await show([], {})
    expect(document.activeElement!.getAttribute('aria-label')).toBe('Edits')
    edits = [edit({ state: 'failed', reason: 'x' })]
    await show([], {})
    await press('Details nginx.conf')
    expect(shownEdits).toHaveBeenCalledTimes(1)
    edits = []
    await show([], {})
    expect(gone).toHaveBeenCalled()
  })
})

describe('TransferList: files that are open in a Mac app', () => {
  const AT = 1_760_000_000_000
  const edit = (e: Partial<SFTPEdit>): SFTPEdit => ({
    id: 'e1', key: 'k1', conn: 'id:c1', tab: 'sftp-1', name: 'nginx.conf', path: '/etc/nginx/nginx.conf', server: 'www@shop', app: 'TextEdit',
    state: 'open', reason: '', unsafe: '', unreadable: '', gone: false, missing: false, readOnly: false, cut: false, size: 4_000_000, got: 0, edited: 0, saved: 0, question: null, ...e,
  })
  const LOST = 'its copy was renamed, moved or deleted, so later saves stay on this Mac'
  const bar = () => items()[0].querySelector('progress')
  afterEach(() => { vi.useRealTimers() })

  it.each<[Partial<SFTPEdit>, string, string[], number | null]>([
    [{ state: 'opening', got: 1_000_000 }, 'Opening in TextEdit, 1.0 MB of 4.0 MB', ['Cancel nginx.conf'], 1_000_000],
    [{ state: 'opening', got: 4_000_000 }, 'Opening in TextEdit', ['Cancel nginx.conf'], null], // only macOS is left
    [{ state: 'opening', size: 0 }, 'Opening in TextEdit', ['Cancel nginx.conf'], null],
    [{}, 'Open in TextEdit', ['Stop Uploading nginx.conf'], null],
    [{ edited: AT, saved: AT }, `Saved on the server at ${shownTime(AT)}`, ['Stop Uploading nginx.conf'], null],
    [{ state: 'uploading', edited: AT }, 'Uploading…', [], null],
    [{ state: 'waiting', edited: AT }, 'Waiting for your answer', [], null],
    [{ state: 'failed', edited: AT, reason: 'the connection was lost' }, 'Not uploaded: the connection was lost', ['Upload Again nginx.conf', 'Details nginx.conf'], null],
    [{ state: 'failed', edited: AT, reason: 'you chose Cancel' }, 'Not uploaded: you chose Cancel', ['Upload Again nginx.conf', 'Details nginx.conf'], null],
    [{ state: 'failed', missing: true, edited: AT, saved: AT, reason: LOST }, `Not uploaded: ${LOST}`, ['Stop Uploading nginx.conf'], null],
    [{ tab: '', state: 'kept', edited: AT }, `Edited ${shownDate(AT / 1000)}, not uploaded`, ['Upload nginx.conf', 'Details nginx.conf'], null],
  ])('says how it is: %o', async (e, words, has, value) => {
    edits = [edit(e)]
    await show([], {})
    const [row] = items()
    expect([row.querySelector('.sftp-row__detail')!.textContent, buttons(row), bar()?.value ?? null]).toEqual([words, has, value])
    expect(row.querySelector('svg')!.getAttribute('aria-label')).toBe('Open in TextEdit')
    expect([row.querySelector('.sftp-row__name')!.textContent, row.querySelector('.sftp-row__name')!.getAttribute('title')]).toEqual(['nginx.conf', '/etc/nginx/nginx.conf'])
    expect([section()!.querySelector('h2')!.textContent, header()]).toEqual(['Editing', '1 file'])
    expect(buttons(box.querySelector('.sftp-transfers__header')!)).toEqual([])
  })

  it('shows an upload’s bar only when that takes a while', async () => {
    vi.useFakeTimers()
    const wait = (ms: number) => act(async () => { vi.advanceTimersByTime(ms) })
    edits = [edit({ state: 'uploading', got: 1_000_000 })]
    await show([], {})
    await wait(299)
    expect([items()[0].querySelector('.sftp-row__detail')!.textContent, bar()]).toEqual(['Uploading…', null])
    await wait(1)
    expect([bar()!.value, bar()!.max]).toEqual([1_000_000, 4_000_000])
    edits = [edit({ edited: AT, saved: AT })]
    await show([], {})
    expect(bar()).toBeNull()
    edits = [edit({ state: 'uploading' })]
    await show([], {})
    expect(bar()).toBeNull()
  })

  it('ends the opening of the one file, whether there is a link or not', async () => {
    edits = [edit({ state: 'opening' }), edit({ id: 'e2', key: 'k2', name: 'b', path: '/b' })]
    await show([], {}, false)
    await press('Cancel nginx.conf')
    expect(api.stop.mock.calls).toEqual([['e1']])
  })

  it('says how to go on when the copy is missing, also without a link', async () => {
    edits = [edit({ state: 'failed', missing: true, reason: LOST })]
    await show([], {}, false)
    expect(items()[0].querySelector('.sftp-row__detail')!.getAttribute('title')).toBe(`Not uploaded: ${LOST}. Open the file again to go on.`)
    await press('Stop Uploading nginx.conf')
    expect(api.stop.mock.calls).toEqual([['e1']])
  })

  it('stops with one click, and says before it what that means', async () => {
    edits = [edit({}), edit({ id: 'e2', key: 'k2', name: 'b', path: '/b', edited: AT, saved: AT })]
    await show([], {}, false)
    expect(items().map((r) => r.querySelector('.sftp-row__detail')!.textContent)).toEqual(['Open in TextEdit, not connected', 'Open in TextEdit, not connected'])
    expect([button('Stop Uploading b').textContent, button('Stop Uploading b').title]).toEqual(['Stop Uploading', 'Later saves in TextEdit stay on this Mac'])
    button('Stop Uploading b').focus()
    await press('Stop Uploading b')
    expect([api.stop.mock.calls, document.querySelector('[role="dialog"]')]).toEqual([[['e2']], null])
    edits = [edit({})]
    await show([], {}, false)
    expect(document.activeElement!.getAttribute('aria-label')).toBe('Edits')
  })

  it('uploads again what is still watched, and shows the details', async () => {
    edits = [edit({ state: 'failed', reason: 'x', edited: AT })]
    await show([], {}, false)
    expect(button('Upload Again nginx.conf').getAttribute('aria-disabled')).toBe('true')
    await press('Upload Again nginx.conf')
    expect(api.again).not.toHaveBeenCalled()
    await show([], {})
    await press('Upload Again nginx.conf')
    await press('Details nginx.conf')
    expect([api.again.mock.calls, api.upload.mock.calls, shownEdits.mock.calls.length]).toEqual([[['e1']], [], 1])
  })

  it('stays when the transfers are cleared or tried again', async () => {
    edits = [edit({ state: 'failed', reason: 'x', edited: AT }), edit({ id: 'e2', key: 'k2' })]
    await show([transfer({ state: 'failed', reason: 'x', retry: true })], { failed: 1, retry: 1 })
    await press('Retry Failed')
    await press('Clear List')
    await show([], {})
    expect([items().length, api.again.mock.calls, api.stop.mock.calls]).toEqual([2, [], []])
  })

  it('tells two edits of one file apart by their dates', async () => {
    edits = [edit({ edited: AT, saved: AT }), edit({ id: 'e2', tab: '', state: 'kept', edited: AT + 60_000 }), edit({ id: 'e3', key: 'k3', name: 'b', path: '/b' })]
    await show([transfer({ state: 'waiting' })], RUNNING)
    expect(items().map((r) => r.querySelector('.sftp-row__name')!.getAttribute('title'))).toEqual([
      `/etc/nginx/nginx.conf, edited ${shownDate(AT / 1000)}`, `/etc/nginx/nginx.conf, edited ${shownDate(AT / 1000 + 60)}`, '/b', '~/Sites/big.iso'])
    expect(section()!.querySelector('h2')!.textContent).toBe('Transfers')
    expect(buttons(items()[1])).toEqual(['Upload nginx.conf', 'Details nginx.conf'])
  })
})
