// Portty 30 (SFTP-03, SFTP-04): the transfer list, word for word (30-UI-SPEC section 5).
// The bindings are fakes; the real copies are transfer_test.go's and M-271's.

import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'

import type { SFTPTotals, SFTPTransfer } from '../../wailsjs/go/main/App'

const api = vi.hoisted(() => ({ rows: vi.fn(), cancel: vi.fn(), retry: vi.fn(), clear: vi.fn() }))
vi.mock('../../wailsjs/go/main/App', () => ({
  SFTPTransfers: api.rows, CancelSFTPTransfers: api.cancel, RetrySFTPTransfers: api.retry, ClearSFTPTransfers: api.clear,
}))
import { TransferList } from '../TransferList'

const PART = '.big.iso.a1b2c3.portty-part'
const transfer = (r: Partial<SFTPTransfer>): SFTPTransfer => ({
  id: 1, kind: 'upload', name: 'big.iso', from: '~/Sites/big.iso', state: 'waiting', bytes: 0, size: 0, speed: 0,
  reason: '', part: '', whole: false, unsure: false, retry: false, ...r,
})
const sums = (t: Partial<SFTPTotals>): SFTPTotals =>
  ({ rows: 0, done: 0, failed: 0, retry: 0, unfinished: 0, bytes: 0, size: 0, speed: 0, ...t })
const RUNNING = { rows: 1, unfinished: 1 }

let root: Root
let box: HTMLDivElement
let all: SFTPTransfer[]
const gone = vi.fn()

beforeEach(() => {
  all = []
  gone.mockReset()
  api.rows.mockReset().mockImplementation(async (_tab: string, first: number, count: number) => all.slice(first, first + count))
  for (const f of [api.cancel, api.retry, api.clear]) f.mockReset().mockResolvedValue(undefined)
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
  await act(async () => { root.render(<TransferList tab="sftp-1" totals={sums({ rows: rows.length, ...totals })} connected={connected} onGone={gone} />) })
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

describe('TransferList: the header', () => {
  it.each<[string, Partial<SFTPTotals>, string, string[]]>([
    ['running', { rows: 12, done: 3, unfinished: 9, bytes: 40_000_000, size: 100_000_000, speed: 8_100_000 }, '3 of 12 done, 40.0 MB of 100.0 MB, 8.1 MB/s', ['Cancel All']],
    ['running with no size', { rows: 1, unfinished: 1 }, '0 of 1 done', ['Cancel All']],
    ['some failed', { rows: 12, done: 11, failed: 1, retry: 1 }, '11 of 12 done, 1 failed', ['Retry Failed', 'Clear List']],
    ['only cancelled', { rows: 2, done: 1, retry: 1 }, '1 of 2 done', ['Retry Failed', 'Clear List']],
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
