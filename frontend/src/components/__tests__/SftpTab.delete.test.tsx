// Portty 30-07 (SFTP-07): the question before a delete on the server, word for word
// (30-UI-SPEC section 7). The bindings are fakes; what is deleted is delete_test.go's.

import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'

import type { SFTPCount, SFTPFolder, SFTPItem, SFTPProblem, SFTPState } from '../../wailsjs/go/main/App'

const api = vi.hoisted(() => ({ open: vi.fn(), trash: vi.fn(), count: vi.fn(), again: vi.fn(), stop: vi.fn(), erase: vi.fn(), rows: vi.fn() }))
vi.mock('../../wailsjs/go/main/App', () => ({
  OpenSFTPFolder: api.open, SFTPLinkTargets: async () => ({}), SFTPTransfers: api.rows, TrashSFTPItems: api.trash,
  CountSFTPDelete: api.count, CountSFTPDeleteAgain: api.again, StopSFTPDelete: api.stop, DeleteSFTPItems: api.erase,
}))
import { SftpTab } from '../SftpTab'

const item = (id: number, name: string, kind = 'file'): SFTPItem => ({ id, name, kind, exact: true, size: 4000, time: 1_700_000_000, mode: 0o644 })
const folder = (id: number, path: string, items: SFTPItem[]): SFTPFolder =>
  ({ id, path, name: path.split('/').pop()!, up: 'up', items, more: false, unusable: 0, select: 0, missing: '' })
const MAC = folder(100, '~/Sites', [item(1, 'a.txt')])
const WWW = folder(200, '/var/www', [item(1, 'logs', 'folder'), item(2, 'index.html'), item(3, 'current', 'link')])
const NOTHING: SFTPProblem = { code: '', reason: '', name: '' }
const SUMS = { rows: 0, done: 0, failed: 0, retry: 0, stopped: 0, unfinished: 0, bytes: 0, size: 0, speed: 0 }
const UP: SFTPState = { tab: 'sftp-1', link: 'up', error: '', said: '', reason: '', server: 'www@shop', port: 0, notice: '', question: null, transfers: SUMS, conflict: null, count: null, opening: null, macGot: 0, serverGot: 0 }
const LOGS: SFTPCount = { id: 4, items: 0, links: false, done: false, reason: '', of: 1, kind: 'folder', folders: true, path: '/var/www/logs', names: ['logs'] }

let root: Root
let box: HTMLDivElement

beforeEach(() => {
  api.open.mockReset().mockImplementation(async (_tab: string, side: string) => ({ folder: side === 'mac' ? MAC : WWW, problem: NOTHING }))
  api.trash.mockReset().mockResolvedValue({ problem: NOTHING, select: 0, failed: 0 })
  api.rows.mockReset().mockResolvedValue([])
  for (const f of [api.count, api.again]) f.mockReset().mockResolvedValue({ count: LOGS, problem: NOTHING })
  api.stop.mockReset().mockResolvedValue(undefined)
  api.erase.mockReset().mockResolvedValue(NOTHING)
  box = document.createElement('div')
  document.body.appendChild(box)
  root = createRoot(box)
})
afterEach(async () => {
  await act(async () => { root.unmount() })
  box.remove()
})

const settle = async () => { for (let i = 0; i < 4; i++) await act(async () => { await Promise.resolve() }) }
async function show(state: Partial<SFTPState> = {}, more: { active?: boolean; asks?: boolean } = {}) {
  await act(async () => { root.render(<SftpTab tab="sftp-1" server="www@shop" state={{ ...UP, ...state }} active asks onDetails={() => {}} edits={[]} onShowEdits={() => {}} onOpenFile={async () => null} onAsk={() => {}} {...more} />) })
  await settle()
}
const count = (c: Partial<SFTPCount>) => show({ count: { ...LOGS, ...c } })
const pane = (side: 'mac' | 'server') => box.querySelectorAll<HTMLElement>('.sftp-pane')[side === 'mac' ? 0 : 1]
const list = (side: 'mac' | 'server') => pane(side).querySelector<HTMLElement>('[role="listbox"]')!
const row = (name: string) => Array.from(box.querySelectorAll<HTMLElement>('[role="option"]')).find((r) => r.querySelector('.sftp-row__name')!.textContent === name)!
const message = () => box.querySelector('.banner--warning .banner__message')?.textContent
const click = async (el: Element, mods: MouseEventInit = {}) => {
  await act(async () => { el.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, detail: 1, ...mods })) })
  await settle()
}
const press = async (key: string, mods: KeyboardEventInit = {}) => {
  const e = new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true, ...mods })
  await act(async () => { document.activeElement!.dispatchEvent(e) })
  await settle()
  return e.defaultPrevented
}
const choose = async (on: string, label: string) => {
  await act(async () => { row(on).dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true })) })
  await click(Array.from(document.querySelectorAll('[role="menuitem"]')).find((i) => i.querySelector('.desktop-menu__text')!.textContent === label)!)
}
const dialog = () => document.querySelector<HTMLElement>('[role="dialog"]')
const title = () => dialog()!.querySelector('h2')!.textContent
/** The body's lines. */
const body = () => {
  const p = dialog()!.querySelector('.dialog__body p')!.cloneNode(true) as HTMLElement
  p.querySelectorAll('br').forEach((br) => br.replaceWith('\n'))
  return p.textContent!.split('\n')
}
const buttons = () => Array.from(dialog()!.querySelectorAll('button'), (b) => `${b.textContent}${b.disabled ? ' (off)' : ''}`)
const button = (name: string) => Array.from(dialog()!.querySelectorAll('button')).find((b) => b.textContent === name)!

describe('SftpTab: what asks', () => {
  it('trashes on the left without a question, and asks on the right', async () => {
    await show()
    await click(row('a.txt'))
    expect(await press('Backspace', { metaKey: true })).toBe(true)
    expect(api.trash.mock.calls).toEqual([['sftp-1', MAC.id, [1]]])
    expect(api.count).not.toHaveBeenCalled()

    await click(row('logs'))
    expect(await press('Backspace', { metaKey: true })).toBe(true)
    expect(api.count.mock.calls).toEqual([['sftp-1', WWW.id, [1]]])
    await choose('index.html', 'Delete…')
    expect(api.count).toHaveBeenLastCalledWith('sftp-1', WWW.id, [2])
    await click(row('logs'), { metaKey: true })
    await choose('logs', 'Delete 2 Items…')
    expect(api.count).toHaveBeenLastCalledWith('sftp-1', WWW.id, [1, 2])
    expect(api.trash).toHaveBeenCalledOnce()
    expect(api.erase).not.toHaveBeenCalled()
  })

  it('asks once for a held key, and nothing without a selection', async () => {
    await show()
    list('server').focus()
    await press('Backspace', { metaKey: true })
    await click(row('logs'))
    await press('Backspace', { metaKey: true, repeat: true })
    await press('Backspace')
    expect(api.count).not.toHaveBeenCalled()
  })

  it.each<[SFTPProblem, string | undefined]>([
    [{ code: 'home_folder', reason: '', name: 'logs' }, "Portty doesn't delete your home folder on the server, or a folder that contains it."],
    [{ code: 'failed', reason: "it's no longer there", name: '' }, "Couldn't delete “logs”: it's no longer there."],
    [{ code: 'cancelled', reason: '', name: '' }, undefined],
  ])('says in the pane why there is no question: %j', async (problem, text) => {
    api.count.mockResolvedValue({ count: { ...LOGS, id: 0 }, problem })
    await show()
    await click(row('logs'))
    await press('Backspace', { metaKey: true })
    expect(message()).toBe(text)
    expect(dialog()).toBeNull()
  })
})

describe('SftpTab: the question', () => {
  const NO_TRASH = "The server has no Trash, so this can't be undone."
  const ONE = `“/var/www/logs” on www@shop will be deleted. ${NO_TRASH}`

  it.each<[string, Partial<SFTPCount>, string, string[], string]>([
    ['a file', { kind: 'file', folders: false, done: true, path: '/var/www/index.html', names: ['index.html'] },
      'Delete “index.html”?', [`“/var/www/index.html” on www@shop will be deleted. ${NO_TRASH}`], 'Delete File'],
    ['a link', { kind: 'link', folders: false, links: true, done: true, path: '/var/www/current', names: ['current'] },
      'Delete “current”?', [`“/var/www/current” on www@shop will be deleted. ${NO_TRASH}`, 'Links are deleted, not what they point to.'], 'Delete Link'],
    ['something else', { kind: 'other', folders: false, done: true, path: '/var/www/pipe', names: ['pipe'] },
      'Delete “pipe”?', [`“/var/www/pipe” on www@shop will be deleted. ${NO_TRASH}`], 'Delete Item'],
    ['a folder', { items: 1233, done: true }, 'Delete “logs”?', [ONE, "With everything inside, that's 1,234 items, hidden ones included."], 'Delete Folder'],
    ['a folder with links', { items: 1, links: true, done: true }, 'Delete “logs”?',
      [ONE, "With everything inside, that's 2 items, hidden ones included.", 'Links are deleted, not what they point to.'], 'Delete Folder'],
    ['an empty folder', { done: true }, 'Delete “logs”?', [ONE, 'The folder is empty.'], 'Delete Folder'],
    ['several', { of: 3, kind: '', items: 9, path: '/var/www', names: ['a', 'b', 'c'], done: true }, 'Delete 3 items?',
      [`3 items in “/var/www” on www@shop will be deleted. ${NO_TRASH}`, 'a', 'b', 'c', "With everything inside, that's 12 items, hidden ones included."], 'Delete 3 Items'],
    ['many, no folder', { of: 1005, kind: '', folders: false, path: '/var/www', names: ['a', 'b', 'c', 'd', 'e'], done: true }, 'Delete 1,005 items?',
      [`1,005 items in “/var/www” on www@shop will be deleted. ${NO_TRASH}`, 'a', 'b', 'c', 'd', 'e', '…and 1,000 more'], 'Delete 1,005 Items'],
    ['counted in part', { items: 41, done: true, reason: "you don't have permission" }, 'Delete “logs”?',
      [ONE, "Portty couldn't look into every folder: you don't have permission. It found 42 items; there may be more."], 'Delete Anyway'],
    ['not counted at all', { done: true, reason: "you don't have permission" }, 'Delete “logs”?',
      [ONE, "Portty couldn't look into every folder: you don't have permission. It found 1 item; there may be more."], 'Delete Anyway'],
  ])('about %s', async (_what, c, head, lines, confirm) => {
    await count(c)
    expect(title()).toBe(head)
    expect(body()).toEqual(lines)
    expect(buttons()).toEqual(['Cancel', confirm])
    expect(button(confirm).className).toContain('button--destructive')
    expect(document.activeElement).toBe(button('Cancel'))
  })

  it('counts with the button off, always as a number so far', async () => {
    await count({})
    expect(body()).toEqual([ONE, "Counting what's inside… 0 so far."])
    expect(buttons()).toEqual(['Cancel', 'Delete Folder (off)'])
    await count({ items: 1200, links: true })
    expect(body()).toEqual([ONE, "Counting what's inside… 1,200 so far.", 'Links are deleted, not what they point to.'])
    await click(button('Delete Folder'))
    expect(api.erase).not.toHaveBeenCalled()
    await count({ items: 1200, done: true })
    expect(buttons()).toEqual(['Cancel', 'Delete Folder'])
    expect(document.activeElement).toBe(button('Cancel'))
    // Read out once, when it is known.
    expect(dialog()!.querySelector('[role="status"]')!.textContent).toBe("With everything inside, that's 1,201 items, hidden ones included.")
  })

  it('stops with Cancel and Esc; Return is Cancel, too', async () => {
    await count({ done: true })
    await click(button('Cancel'))
    await press('Escape')
    expect(api.stop.mock.calls).toEqual([['sftp-1', 4], ['sftp-1', 4]])
    // Return presses the button with the focus, and nothing else takes the key.
    expect(document.activeElement).toBe(button('Cancel'))
    expect(await press('Enter')).toBe(false)
    expect(dialog()!.closest('form')).toBeNull()
    expect(api.erase).not.toHaveBeenCalled()
  })

  it('deletes what it asked about with its button, and closes', async () => {
    await count({ done: true })
    await click(button('Delete Folder'))
    expect(api.erase.mock.calls).toEqual([['sftp-1', 4]])
    await show()
    expect(dialog()).toBeNull()
    expect(message()).toBeUndefined()
  })

  it.each([
    [{ code: 'installing', reason: 'Portty is about to restart for an update. Start this again afterwards', name: '' }, 'Portty is about to restart for an update. Start this again afterwards.'],
    [{ code: 'failed', reason: 'the connection was lost', name: '' }, "Couldn't start the delete: the connection was lost."],
    [{ code: 'cancelled', reason: '', name: '' }, undefined],
  ])('says in the pane why nothing started: %j', async (problem, text) => {
    api.erase.mockResolvedValue(problem)
    await count({ done: true })
    await click(button('Delete Folder'))
    await show()
    expect(message()).toBe(text)
  })

  it('shows names and reasons as plain text', async () => {
    await count({ names: ['<b>x</b>'], path: '/<i>y</i>', reason: '<img src=x>', done: true })
    expect(dialog()!.querySelector('b, i, img')).toBeNull()
    expect(title()).toBe('Delete “<b>x</b>”?')
  })

  it('closes when the link goes, and waits behind another tab or dialog', async () => {
    await count({})
    expect(dialog()).not.toBeNull()
    await show({ link: 'lost' })
    expect(dialog()).toBeNull()
    await show({ count: LOGS }, { active: false })
    expect(dialog()).toBeNull()
    await show({ count: LOGS }, { asks: false })
    expect(dialog()).toBeNull()
    await show({ count: LOGS })
    expect(title()).toBe('Delete “logs”?')
    expect(api.stop).not.toHaveBeenCalled()
  })

  it('is a new dialog for a new question', async () => {
    await count({ done: true })
    const first = dialog()
    await show({ count: { ...LOGS, id: 5, names: ['other'] } })
    expect(dialog()).not.toBe(first)
    expect(buttons()).toEqual(['Cancel', 'Delete Folder (off)'])
  })
})

describe('SftpTab: Delete Again…', () => {
  it('asks about a row of the list with a new count', async () => {
    api.rows.mockResolvedValue([{ id: 7, kind: 'delete', name: 'logs', from: '/var/www/logs', state: 'partly', bytes: 0, size: 0, speed: 0, reason: '', part: '', whole: false, unsure: false, retry: false,
      folder: true, reading: false, files: 3, filesDone: 1, failed: 2, links: 0, skipped: 0, partOf: '', of: 1 }])
    await show({ transfers: { ...SUMS, rows: 1, failed: 1 } })
    const again = () => box.querySelector('[aria-label="Delete Again logs"]')!
    await click(again())
    expect(api.again.mock.calls).toEqual([['sftp-1', 7]])
    expect(api.erase).not.toHaveBeenCalled()
    api.again.mockResolvedValue({ count: LOGS, problem: { code: 'failed', reason: 'something else has the name by now', name: '' } })
    await click(again())
    expect(message()).toBe("Couldn't delete “logs”: something else has the name by now.")
  })
})
