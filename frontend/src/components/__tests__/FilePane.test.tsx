// Portty 30 (SFTP-01, SFTP-02, SFTP-11): one pane by mouse, by keyboard and for VoiceOver
// (30-UI-SPEC sections 2, 3 and 11). The bindings are fakes; drops, speech and the look are M-267's.

import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { act, StrictMode } from 'react'
import { createRoot, type Root } from 'react-dom/client'

import type { SFTPChanged, SFTPFolder, SFTPFolderResult, SFTPItem, SFTPProblem, SFTPState, SFTPWhere } from '../../wailsjs/go/main/App'

const api = vi.hoisted(() => ({ open: vi.fn(), targets: vi.fn(), copy: vi.fn(), connect: vi.fn(), cancel: vi.fn(), reconnect: vi.fn(), start: vi.fn(), make: vi.fn(), rename: vi.fn(), move: vi.fn(), trash: vi.fn(), count: vi.fn(), permit: vi.fn() }))
vi.mock('../../wailsjs/go/main/App', () => ({
  OpenSFTPFolder: api.open, SFTPLinkTargets: api.targets, CopySFTPPaths: api.copy, ConnectSFTP: api.connect, CancelSFTPConnect: api.cancel, ReconnectSFTP: api.reconnect,
  StartSFTPTransfers: api.start, SFTPTransfers: async () => [], NewSFTPFolder: api.make, RenameSFTPItem: api.rename, MoveSFTPItems: api.move, TrashSFTPItems: api.trash, CountSFTPDelete: api.count, SetSFTPPermissions: api.permit,
}))
import type { MoveRequest, PermissionsRequest } from '../FilePane'
import { SftpTab } from '../SftpTab'

const item = (id: number, name: string, extra: Partial<SFTPItem> = {}): SFTPItem =>
  ({ id, name, exact: true, kind: 'file', size: 4000, time: 1_700_000_000, mode: 0o644, ...extra })
const folder = (id: number, path: string, items: SFTPItem[], extra: Partial<SFTPFolder> = {}): SFTPFolder =>
  ({ id, path, name: path.split('/').pop()!, up: 'Users', items, more: false, unusable: 0, select: 0, missing: '', ...extra })
const ok = (f: SFTPFolder): SFTPFolderResult => ({ folder: f, problem: { code: '', reason: '', name: '' } })
const no = (code: string, name = '', reason = ''): SFTPFolderResult =>
  ({ folder: folder(0, '', []), problem: { code, name, reason } as SFTPProblem })

const SITES = item(1, 'Sites', { kind: 'folder' })
const APPS = item(2, 'apps', { kind: 'folder' })
const LINK = item(3, 'current', { kind: 'link' })
const FILE2 = item(4, 'file2')
const FILE10 = item(5, 'file10', { size: 0 })
const HIDDEN = item(6, '.zshrc')
const HOME = folder(100, '~', [FILE10, SITES, HIDDEN, FILE2, LINK, APPS], { name: 'me' })
// In order: apps, Sites, current, file2, file10
const EMPTY = folder(200, '~/apps', [])
const LOGS = item(1, 'logs', { kind: 'folder', mode: 0o1777 })
const INDEX = item(2, 'index.html')
const SITE = folder(100, '/var/www', [LOGS, INDEX])
const CONNECTING: SFTPState = { tab: 'sftp-1', link: 'connecting', error: '', said: '', reason: '', server: 'www@shop', port: 0, notice: '', question: null, transfers: { rows: 0, done: 0, failed: 0, retry: 0, stopped: 0, unfinished: 0, bytes: 0, size: 0, speed: 0 }, conflict: null, count: null, opening: null, macGot: 0, serverGot: 0 }

let root: Root
let box: HTMLDivElement
/** What Move… or Permissions… asked for; null when that was taken back. */
const onAsk = vi.fn<(m: MoveRequest | PermissionsRequest | null) => void>()
const DONE: SFTPChanged = { problem: { code: '', reason: '', name: '' }, select: 0, failed: 0 }
const refused = (code: string, name = '', reason = '', failed = 0): SFTPChanged => ({ problem: { code, name, reason }, select: 0, failed })

beforeEach(() => {
  api.open.mockReset().mockImplementation(async () => ok(HOME))
  api.targets.mockReset().mockResolvedValue({})
  api.copy.mockReset().mockResolvedValue(undefined)
  api.connect.mockReset().mockResolvedValue(undefined)
  api.cancel.mockReset().mockResolvedValue(undefined)
  api.reconnect.mockReset().mockResolvedValue(undefined)
  api.start.mockReset().mockResolvedValue({ code: '', reason: '', name: '' })
  api.make.mockReset().mockResolvedValue(DONE)
  api.rename.mockReset().mockResolvedValue(DONE)
  api.move.mockReset().mockResolvedValue(DONE)
  api.trash.mockReset().mockResolvedValue(DONE)
  api.count.mockReset().mockResolvedValue({ problem: DONE.problem })
  api.permit.mockReset().mockResolvedValue(DONE)
  onAsk.mockReset()
  box = document.createElement('div')
  document.body.appendChild(box)
  root = createRoot(box)
})
afterEach(async () => {
  await act(async () => { root.unmount() })
  box.remove()
  vi.useRealTimers()
})

const settle = async () => { for (let i = 0; i < 4; i++) await act(async () => { await Promise.resolve() }) }
async function show(state: Partial<SFTPState> = {}, more: { port?: number; active?: boolean } = {}) {
  await act(async () => { root.render(<SftpTab tab="sftp-1" server="www@shop" state={{ ...CONNECTING, ...state }} active onDetails={() => {}} edits={[]} onShowEdits={() => {}} onOpenFile={async () => null} onAsk={onAsk} asks {...more} />) })
  await settle()
}
const list = () => box.querySelector<HTMLElement>('[role="listbox"]')!
const rows = () => Array.from(box.querySelectorAll<HTMLElement>('[role="option"]'))
const names = () => rows().map((r) => r.querySelector('.sftp-row__name')!.textContent)
const row = (name: string) => rows().find((r) => r.querySelector('.sftp-row__name')!.textContent === name)!
const chosen = () => rows().filter((r) => r.getAttribute('aria-selected') === 'true').map((r) => r.querySelector('.sftp-row__name')!.textContent)
const current = () => {
  const id = list().getAttribute('aria-activedescendant')
  return id ? document.getElementById(id)?.querySelector('.sftp-row__name')?.textContent : undefined
}
const status = () => box.querySelector('.sftp-status')!.textContent
const message = () => box.querySelector('.banner--warning .banner__message')?.textContent
const field = () => box.querySelector<HTMLInputElement>('input[aria-label="Folder on This Mac"]')!
const button = (name: string) => box.querySelector<HTMLButtonElement>(`button[aria-label="${name}"]`)!
const wheres = () => api.open.mock.calls.map((c) => c[2] as SFTPWhere)
const lastWhere = () => wheres().pop()
const where = (w: Partial<SFTPWhere>): SFTPWhere => ({ typed: '', up: false, item: 0, folder: 0, ...w })

/** Presses a key where the focus is; true when the pane took it. */
async function press(key: string, mods: KeyboardEventInit = {}, target: Element = document.activeElement!): Promise<boolean> {
  const e = new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true, ...mods })
  await act(async () => { target.dispatchEvent(e) })
  await settle()
  return e.defaultPrevented
}
const cmd = { metaKey: true }
const shift = { shiftKey: true }
async function click(el: Element, mods: MouseEventInit = {}) {
  await act(async () => { el.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, detail: 1, ...mods })) })
  await settle()
}
async function doubleClick(el: Element) {
  await click(el)
  await act(async () => { el.dispatchEvent(new MouseEvent('dblclick', { bubbles: true, cancelable: true, detail: 2 })) })
  await settle()
}
const menuItems = () => Array.from(document.querySelectorAll<HTMLElement>('[role="menuitem"]'))
/** Label, then the shortcut; "-" where a separator is. */
const menu = () => Array.from(document.querySelectorAll<HTMLElement>('.context-menu > *'), (n) =>
  n.getAttribute('role') === 'separator' ? '-' : [n.querySelector('.desktop-menu__text')!.textContent, n.querySelector('.desktop-menu__hint')?.textContent].filter(Boolean).join(' '))
async function rightClick(el: Element) {
  await act(async () => { el.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true })) })
}
async function choose(label: string) {
  await click(menuItems().find((i) => i.querySelector('.desktop-menu__text')!.textContent === label)!)
}
async function type(text: string) {
  await act(async () => {
    field().focus()
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(field(), text)
    field().dispatchEvent(new Event('input', { bubbles: true }))
  })
}

describe('FilePane: what it shows', () => {
  it('shows the folder with its columns, and the counts', async () => {
    await show()
    expect(api.open.mock.calls).toEqual([['sftp-1', 'mac', where({})]])
    expect(names()).toEqual(['apps', 'Sites', 'current', 'file2', 'file10'])
    expect(field().value).toBe('~')
    expect(row('file2').querySelector('.sftp-col--size')!.textContent).toBe('4 KB')
    expect(row('file10').querySelector('.sftp-col--size')!.textContent).toBe('0 bytes')
    expect(row('Sites').querySelector('.sftp-col--size')!.textContent).toBe('—')
    expect(row('current').querySelector('.sftp-col--size')!.textContent).toBe('—')
    expect(row('file2').querySelector('.sftp-col--modified')!.textContent)
      .toBe(new Intl.DateTimeFormat(undefined, { dateStyle: 'short', timeStyle: 'short' }).format(1_700_000_000_000))
    expect(status()).toBe('5 items, 1 hidden')
    await click(row('file2'))
    expect(status()).toBe('1 of 5 selected')
    expect(box.querySelector('.sftp-pane')!.textContent).toContain('This Mac')
  })

  it('shows the folder when React mounts it twice, as it does in development', async () => {
    await act(async () => { root.render(<StrictMode><SftpTab tab="sftp-1" server="www@shop" state={CONNECTING} active onDetails={() => {}} edits={[]} onShowEdits={() => {}} onOpenFile={async () => null} onAsk={onAsk} asks /></StrictMode>) })
    await settle()
    expect(names()).toContain('Sites')
  })

  it('counts one item as one', async () => {
    api.open.mockResolvedValue(ok(folder(1, '~', [FILE2])))
    await show()
    expect(status()).toBe('1 item')
  })

  it('sorts by a column header, and says so', async () => {
    await show()
    expect(button('Sort by name, ascending').textContent).toBe('Name')
    await click(button('Sort by name, ascending'))
    expect(names()).toEqual(['Sites', 'apps', 'file10', 'file2', 'current'])
    await click(button('Sort by size'))
    expect(button('Sort by size, descending')).not.toBeNull()
    expect(names()).toEqual(['apps', 'Sites', 'file2', 'file10', 'current'])
    await click(button('Sort by modified'))
    expect(button('Sort by modified, descending')).not.toBeNull()
    await click(button('Sort by name'))
    expect(button('Sort by name, ascending')).not.toBeNull()
  })

  it('says when a folder is empty, or has only hidden items', async () => {
    api.open.mockResolvedValue(ok(EMPTY))
    await show()
    expect(box.textContent).toContain('This folder is empty.')
    expect(status()).toBe('0 items')

    api.open.mockResolvedValue(ok(folder(201, '~/dots', [HIDDEN])))
    await press('r', cmd)
    expect(box.textContent).toContain('This folder has only hidden items.')
    await click(Array.from(box.querySelectorAll('button')).find((b) => b.textContent === 'Show Hidden Files')!)
    expect(names()).toEqual(['.zshrc'])
  })

  it('shows names as text, never as HTML', async () => {
    const evil = '<img src=x onerror="window.hacked=1">'
    api.open.mockResolvedValue(ok(folder(1, `~/${evil}`, [item(9, evil)], { name: evil })))
    await show()
    expect(names()).toEqual([evil])
    expect(box.querySelector('img')).toBeNull()
    api.open.mockResolvedValue(no('failed', evil, 'you don\'t have permission'))
    await press('r', cmd)
    expect(message()).toContain(evil)
    expect(box.querySelector('img')).toBeNull()
  })

  it('says that a name can’t be shown, and doesn’t copy its path', async () => {
    api.open.mockResolvedValue(ok(folder(1, '~', [item(9, 'a\\nb', { exact: false })])))
    await show()
    expect(row('a\\nb').title).toBe("This name has characters that can't be shown.")
    expect(row('a\\nb').getAttribute('aria-label')).toMatch(/^a\\nb, this name has characters that can't be shown, 4 KB, modified /)
    await rightClick(row('a\\nb'))
    expect(menuItems()[3].getAttribute('aria-disabled')).toBe('true')
    expect(menuItems()[3].title).toBe("This name has characters that can't be shown.")
    await press('Escape')
    await press('c', cmd, list())
    expect(api.copy).not.toHaveBeenCalled()
  })

  it('draws a part of 10,000 rows and counts them all', async () => {
    const many = Array.from({ length: 10_000 }, (_, i) => item(i + 1, `f${i}`))
    api.open.mockResolvedValue(ok(folder(20_000, '~', many, { more: true })))
    await show()
    expect(rows().length).toBeLessThan(80)
    expect(status()).toBe(`${(10_000).toLocaleString()} items shown`)
    expect(message()).toBe('This folder has more than 10,000 items. Only the first 10,000 are shown.')
    await press('End')
    expect(current()).toBe('f9999')
    const last = row('f9999')
    expect([last.getAttribute('aria-posinset'), last.getAttribute('aria-setsize')]).toEqual(['10000', '10000'])
  })
})

describe('FilePane: the mouse', () => {
  it('selects one, adds and removes with ⌘, takes a range with ⇧, and nothing on free space', async () => {
    await show()
    await click(row('Sites'))
    expect(chosen()).toEqual(['Sites'])
    expect(document.activeElement).toBe(list())
    await click(row('file2'), cmd)
    expect(chosen()).toEqual(['Sites', 'file2'])
    await click(row('Sites'), cmd)
    expect(chosen()).toEqual(['file2'])
    await click(row('apps'))
    await click(row('current'), shift)
    expect(chosen()).toEqual(['apps', 'Sites', 'current'])
    await click(row('Sites'), shift) // still from the last plain click
    expect(chosen()).toEqual(['apps', 'Sites'])
    await click(list())
    expect(chosen()).toEqual([])
  })

  it('opens a folder with a double-click and only selects a file', async () => {
    await show()
    await doubleClick(row('file2'))
    expect(api.open).toHaveBeenCalledTimes(1)
    expect(chosen()).toEqual(['file2'])
    api.open.mockResolvedValue(ok(EMPTY))
    await doubleClick(row('apps'))
    expect(lastWhere()).toEqual(where({ item: APPS.id, folder: HOME.id }))
    expect(field().value).toBe('~/apps')
    expect(document.activeElement).toBe(list())
    expect(box.querySelector('[aria-live="polite"]')!.textContent).toBe('apps, 0 items')
  })

  it('goes up with the button and selects the folder it came from', async () => {
    api.open.mockResolvedValue(ok(EMPTY))
    await show()
    api.open.mockResolvedValue(ok({ ...HOME, select: APPS.id }))
    expect(button('Enclosing Folder').title).toBe('Enclosing Folder')
    await click(button('Enclosing Folder'))
    expect(lastWhere()).toEqual(where({ up: true, folder: EMPTY.id }))
    expect(chosen()).toEqual(['apps'])
    expect(document.activeElement).toBe(list())

    api.open.mockResolvedValue(ok(folder(300, '/', [SITES], { name: '/' })))
    await click(button('Enclosing Folder'))
    expect(button('Enclosing Folder').getAttribute('aria-disabled')).toBe('true')
    const calls = api.open.mock.calls.length
    await click(button('Enclosing Folder'))
    expect(api.open).toHaveBeenCalledTimes(calls)
  })
})

describe('FilePane: keys in the list', () => {
  it('moves and extends the selection', async () => {
    await show()
    expect(document.activeElement).toBe(list())
    expect(current()).toBeUndefined()
    expect(await press('ArrowDown')).toBe(true)
    expect([chosen(), current()]).toEqual([['apps'], 'apps'])
    await press('ArrowDown', shift)
    await press('ArrowDown', shift)
    expect([chosen(), current()]).toEqual([['apps', 'Sites', 'current'], 'current'])
    await press('ArrowUp', shift)
    expect(chosen()).toEqual(['apps', 'Sites'])
    await press('ArrowDown')
    expect(chosen()).toEqual(['current'])
    await press('End')
    expect(chosen()).toEqual(['file10'])
    await press('Home', shift)
    expect([chosen(), current()]).toEqual([['apps', 'Sites', 'current', 'file2', 'file10'], 'apps'])
    await press('Home')
    expect(chosen()).toEqual(['apps'])
    await press('PageDown')
    expect(chosen()).not.toEqual(['apps'])
    await press('PageUp')
    expect(chosen()).toEqual(['apps'])
    await press('PageDown', shift)
    expect(chosen()[0]).toBe('apps')
    expect(chosen().length).toBeGreaterThan(1)
    await press('a', cmd)
    expect(status()).toBe('5 of 5 selected')
  })

  it('starts at the last row with ↑', async () => {
    await show()
    await press('ArrowUp')
    expect(chosen()).toEqual(['file10'])
  })

  it('opens with ⌘↓ and ⌘O, and goes up with ⌘↑', async () => {
    await show()
    await click(row('Sites'))
    await press('ArrowDown', cmd)
    expect(lastWhere()).toEqual(where({ item: SITES.id, folder: HOME.id }))
    await click(row('current'))
    await press('o', cmd)
    expect(lastWhere()).toEqual(where({ item: LINK.id, folder: HOME.id }))
    await press('ArrowUp', cmd)
    expect(lastWhere()).toEqual(where({ up: true, folder: HOME.id }))
    // On a file, or on several items, there is nothing to open.
    const calls = api.open.mock.calls.length
    await click(row('file2'))
    expect(await press('o', cmd)).toBe(true)
    await press('ArrowDown', cmd)
    await click(row('apps'))
    await click(row('Sites'), cmd)
    await press('o', cmd)
    // A held key doesn't walk down the tree.
    await click(row('apps'))
    await press('o', { ...cmd, repeat: true })
    expect(api.open).toHaveBeenCalledTimes(calls)
  })

  it('reads again with ⌘R, switches hidden files with ⇧⌘. and goes to the path with ⇧⌘G', async () => {
    await show()
    expect(await press('r', cmd)).toBe(true)
    expect(lastWhere()).toEqual(where({ folder: HOME.id }))
    expect(await press('.', { ...cmd, ...shift })).toBe(true)
    expect(names()).toContain('.zshrc')
    expect(status()).toBe('6 items')
    await press('.', { ...cmd, ...shift })
    expect(names()).not.toContain('.zshrc')
    expect(await press('g', { ...cmd, ...shift })).toBe(true)
    expect(document.activeElement).toBe(field())
    expect([field().selectionStart, field().selectionEnd]).toEqual([0, 1])
  })

  it('copies the paths of the selection in the order shown', async () => {
    await show()
    await press('c', cmd)
    expect(api.copy).not.toHaveBeenCalled()
    await click(row('file10'))
    await click(row('apps'), cmd)
    expect(await press('c', cmd)).toBe(true)
    expect(api.copy).toHaveBeenCalledExactlyOnceWith('sftp-1', 'mac', HOME.id, [APPS.id, FILE10.id])
    api.copy.mockRejectedValue(new Error('it\'s no longer there'))
    await press('c', cmd)
    expect(message()).toBe("Couldn't copy the paths: it's no longer there.")
  })

  it('finds a name by its first letters within one second', async () => {
    vi.useFakeTimers({ toFake: ['Date'] })
    await show()
    await press('f')
    expect(chosen()).toEqual(['file2'])
    for (const k of 'ile1') await press(k)
    expect(chosen()).toEqual(['file10'])
    await press('z')
    expect(chosen()).toEqual(['file10']) // no match: nothing moves
    vi.setSystemTime(Date.now() + 1100)
    await press('S', shift)
    expect(chosen()).toEqual(['Sites'])
  })

  it('takes Space and Esc so that nothing scrolls or leaves full screen, and does nothing with them', async () => {
    await show()
    await click(row('file2'))
    expect(await press(' ')).toBe(true)
    expect(await press('Escape')).toBe(true)
    expect(chosen()).toEqual(['file2'])
  })

  it('leaves every key alone that has no meaning here', async () => {
    await show()
    await click(row('file2'))
    const calls = api.open.mock.calls.length
    for (const [key, mods] of [
      ['Enter', cmd], ['Tab', {}], ['y', cmd], ['e', cmd], ['s', cmd], ['f', cmd], ['v', cmd], ['x', cmd], ['z', cmd], ['z', { ...cmd, ...shift }],
      ['t', cmd], ['w', cmd], [',', cmd], ['h', cmd], ['q', cmd], ['m', cmd], ['s', { ...cmd, ctrlKey: true }], ['f', { ...cmd, ctrlKey: true }],
      ['v', { ...cmd, ...shift, altKey: true }], ['Backspace', { ...cmd, ...shift }], ['Backspace', {}], ['n', cmd], ['i', cmd], ['a', { ctrlKey: true }],
      ['c', { ...cmd, ...shift }], ['r', { ...cmd, ...shift }], ['a', { ...cmd, altKey: true }],
    ] as [string, KeyboardEventInit][]) {
      expect([key, mods, await press(key, mods)]).toEqual([key, mods, false])
    }
    expect(chosen()).toEqual(['file2'])
    expect(api.open).toHaveBeenCalledTimes(calls)
    expect(api.copy).not.toHaveBeenCalled()
  })

  it('leaves the keys of the path field to the field', async () => {
    await show()
    field().focus()
    for (const [key, mods] of [['a', cmd], ['c', cmd], ['ArrowDown', {}], ['f', {}], [' ', {}]] as [string, KeyboardEventInit][]) {
      expect(await press(key, mods)).toBe(false)
    }
    expect(chosen()).toEqual([])
  })
})

describe('FilePane: the path', () => {
  it('goes to a typed path with Return, from the folder shown', async () => {
    await show()
    await act(async () => { field().focus() })
    expect([field().selectionStart, field().selectionEnd]).toEqual([0, 1])
    api.open.mockResolvedValue(ok(folder(300, '~/Sites', [FILE2], { select: FILE2.id })))
    await type('Sites/file2')
    await press('Enter')
    expect(lastWhere()).toEqual(where({ typed: 'Sites/file2', folder: HOME.id }))
    expect(field().value).toBe('~/Sites')
    expect(field().title).toBe('~/Sites')
    expect(chosen()).toEqual(['file2'])
    expect(document.activeElement).toBe(list())
  })

  it('puts the path back with Esc and when the field is left', async () => {
    await show()
    await type('/nope')
    expect(await press('Escape')).toBe(true)
    expect(field().value).toBe('~')
    expect(document.activeElement).toBe(list())
    await type('/nope')
    await act(async () => { field().blur() })
    expect(field().value).toBe('~')
    // Return on what is there already only goes back to the list.
    await act(async () => { field().focus() })
    await press('Enter')
    expect(document.activeElement).toBe(list())
    expect(api.open).toHaveBeenCalledTimes(1)
  })

  it('shows the typed path while its folder opens, also when the field is left', async () => {
    await show()
    let answer!: (result: SFTPFolderResult) => void
    api.open.mockReturnValue(new Promise<SFTPFolderResult>((resolve) => { answer = resolve }))
    await type('~/nope')
    await press('Enter')
    await act(async () => { field().blur() })
    expect(field().value).toBe('~/nope')
    await act(async () => { answer(no('no_folder', '~/nope')) })
    expect(field().value).toBe('~')
  })

  it('keeps what was typed when there is no such folder', async () => {
    await show()
    api.open.mockResolvedValue(no('no_folder', '~/nope'))
    await type('~/nope')
    await press('Enter')
    expect(message()).toBe('There is no folder “~/nope”.')
    expect(field().value).toBe('~/nope')
    expect(document.activeElement).toBe(field())
    expect(names()).toContain('Sites')
  })
})

describe('FilePane: messages', () => {
  it.each([
    [no('failed', 'Sites', "you don't have permission"), "Couldn't open “Sites”: you don't have permission."],
    [no('failed', '', "it's no longer there"), "Couldn't open “Sites”: it's no longer there."],
    [no('private', 'Documents'), "macOS doesn't let Portty see “Documents”. Allow it in System Settings, Privacy & Security, Files and Folders."],
    [no('broken_link', 'current'), "“current” points to something that isn't there."],
  ])('says why a folder stays shut (%#)', async (answer, text) => {
    await show()
    api.open.mockResolvedValue(answer)
    await doubleClick(row('Sites'))
    expect(message()).toBe(text)
    expect(box.querySelector('.banner--warning')!.getAttribute('role')).toBe('status')
    expect(field().value).toBe('~')
    expect(names()).toContain('Sites')
    expect(document.activeElement).toBe(list())
    await click(button('Dismiss'))
    expect(message()).toBeUndefined()
    expect(document.activeElement).toBe(list())
  })

  it('goes away with the next thing that works', async () => {
    await show()
    api.open.mockResolvedValue(no('failed', 'Sites', 'x'))
    await doubleClick(row('Sites'))
    api.open.mockResolvedValue(ok(EMPTY))
    await doubleClick(row('apps'))
    expect(message()).toBeUndefined()
  })

  it('says that the folder shown is gone, and that names were left out', async () => {
    api.open.mockResolvedValue(ok({ ...HOME, missing: '~/shop' }))
    await show()
    expect(message()).toBe('“~/shop” is no longer there, so this shows your home folder.')
    api.open.mockResolvedValue(ok({ ...HOME, unusable: 2 }))
    await press('r', cmd)
    expect(message()).toBe("2 items have names Portty can't use, so they aren't shown.")
    api.open.mockResolvedValue(ok({ ...HOME, unusable: 1 }))
    await press('r', cmd)
    expect(message()).toBe("1 item has a name Portty can't use, so it isn't shown.")
  })

  it('offers Try Again when not even home opens', async () => {
    api.open.mockResolvedValue(no('failed', 'me', "you don't have permission"))
    await show()
    expect(box.querySelector('h2')!.textContent).toBe("Couldn't Open the Folder")
    expect(box.textContent).toContain("You don't have permission.")
    api.open.mockResolvedValue(ok(HOME))
    await click(Array.from(box.querySelectorAll('button')).find((b) => b.textContent === 'Try Again')!)
    expect(lastWhere()).toEqual(where({}))
    expect(names()).toContain('Sites')
    expect(box.querySelector('h2')).toBeNull()
    expect(document.activeElement).toBe(list())
  })
})

describe('FilePane: a folder that takes its time', () => {
  /** Makes the next read wait until the returned function is called. */
  function hold() {
    let answer!: (r: SFTPFolderResult) => void
    api.open.mockImplementationOnce(() => new Promise((r) => { answer = r }))
    return async (r: SFTPFolderResult) => { await act(async () => { answer(r) }); await settle() }
  }
  const wait = async (ms: number) => { await act(async () => { vi.advanceTimersByTime(ms) }) }

  it('dims after 300 ms, shows where it goes and stops responding', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
    await show()
    const answer = hold()
    await doubleClick(row('Sites'))
    expect(field().value).toBe('~/Sites')
    await wait(299)
    expect(status()).toBe('1 of 5 selected')
    await wait(1)
    expect(status()).toBe('Loading…')
    expect(list().getAttribute('aria-busy')).toBe('true')
    await click(row('file2'))
    await press('ArrowDown')
    await press('a', cmd)
    expect(chosen()).toEqual(['Sites'])
    await answer(ok(EMPTY))
    expect(list().getAttribute('aria-busy')).toBeNull()
    expect(status()).toBe('0 items')
  })

  it.each([
    ['Esc', () => press('Escape')],
    ['⌘↑', () => press('ArrowUp', cmd)],
    ['Up', () => click(button('Enclosing Folder'))],
  ])('is cancelled by %s, and a late answer changes nothing', async (_name, cancel) => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
    await show()
    const answer = hold()
    await doubleClick(row('Sites'))
    await wait(300)
    await cancel()
    // Reading the folder on show again is what makes the app let go of the other one.
    expect(lastWhere()).toEqual(where({ folder: HOME.id }))
    expect(status()).toBe('1 of 5 selected')
    expect(field().value).toBe('~')
    await answer(ok(EMPTY))
    expect(field().value).toBe('~')
    await click(row('file2'))
    expect(chosen()).toEqual(['file2'])
  })

  it('lets go of a Refresh that hangs, too', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
    await show()
    hold()
    await press('r', cmd)
    await wait(300)
    expect(status()).toBe('Loading…')
    await press('Escape')
    expect(status()).toBe('5 items, 1 hidden')
    await click(row('file2'))
    expect(chosen()).toEqual(['file2'])
  })

  it('goes to another path meanwhile', async () => {
    await show()
    const answer = hold()
    await doubleClick(row('Sites'))
    api.open.mockResolvedValue(ok(EMPTY))
    await type('~/apps')
    await press('Enter')
    expect(field().value).toBe('~/apps')
    await answer(ok(folder(300, '~/Sites', [])))
    expect(field().value).toBe('~/apps')
  })

  it('leaves the first folder for home with Esc', async () => {
    const answer = hold()
    await show()
    await press('Escape')
    expect(lastWhere()).toEqual(where({ typed: '~' }))
    expect(names()).toContain('Sites')
    await answer(ok(EMPTY))
    expect(names()).toContain('Sites')
  })

  it('reads again when the window gets the focus, but never twice at once', async () => {
    await show()
    const focus = async () => { await act(async () => { window.dispatchEvent(new Event('focus')) }); await settle() }
    const answer = hold()
    await focus()
    expect(lastWhere()).toEqual(where({ folder: HOME.id }))
    await focus()
    await press('r', cmd)
    expect(api.open).toHaveBeenCalledTimes(2)
    await answer(ok(HOME))
    await focus()
    expect(api.open).toHaveBeenCalledTimes(3)
    // It doesn't cut a folder short that is being opened.
    const opened = hold()
    await doubleClick(row('Sites'))
    await focus()
    await doubleClick(row('Sites'))
    expect(api.open).toHaveBeenCalledTimes(4)
    await opened(ok(EMPTY))
    expect(field().value).toBe('~/apps')
  })

  it('keeps the selection and the place over a re-read', async () => {
    await show()
    await click(row('file2'))
    await click(row('Sites'), cmd)
    const top = list().scrollTop
    api.open.mockResolvedValue(ok({ ...HOME, items: HOME.items.filter((i) => i.id !== SITES.id) }))
    await press('r', cmd)
    expect(chosen()).toEqual(['file2'])
    expect(list().scrollTop).toBe(top)
    expect(box.querySelector('[aria-live="polite"]')!.textContent).toBe('me, 5 items') // said once, at the start
  })
})

describe('FilePane: menus', () => {
  it.each([
    ['apps', ['Open ⌘O', '-', 'Upload', '-', 'Rename ↩', 'Move…', 'Copy Path ⌘C', '-', 'Move to Trash ⌘⌫']],
    ['file2', ['Upload', '-', 'Rename ↩', 'Move…', 'Copy Path ⌘C', '-', 'Move to Trash ⌘⌫']],
    ['current', ['Open ⌘O', '-', 'Rename ↩', 'Move…', 'Copy Path ⌘C', '-', 'Move to Trash ⌘⌫']],
  ])('of %s', async (name, items) => {
    await show()
    await rightClick(row(name))
    expect(menu()).toEqual(items)
    expect(chosen()).toEqual([name])
  })

  it('of several items keeps the selection', async () => {
    await show()
    await click(row('apps'))
    await click(row('file2'), cmd)
    await rightClick(row('file2'))
    expect(menu()).toEqual(['Upload 2 Items', '-', 'Move 2 Items…', 'Copy 2 Paths ⌘C', '-', 'Move 2 Items to Trash ⌘⌫'])
    await choose('Copy 2 Paths')
    expect(api.copy).toHaveBeenCalledExactlyOnceWith('sftp-1', 'mac', HOME.id, [APPS.id, FILE2.id])
    expect(document.activeElement).toBe(list())
    await rightClick(row('Sites')) // outside the selection
    expect(chosen()).toEqual(['Sites'])
  })

  it('of the folder, from free space, the bars and the header', async () => {
    await show()
    const own = ['New Folder ⇧⌘N', 'Go to Folder… ⇧⌘G', '-', 'Show Hidden Files ⇧⌘.', 'Refresh ⌘R']
    for (const sel of ['.sftp-list__rows', '.sftp-path', '.sftp-columns', '.sftp-status']) {
      await rightClick(box.querySelector(sel)!)
      expect([sel, menu()]).toEqual([sel, own])
      await press('Escape')
    }
    await rightClick(list())
    await choose('Show Hidden Files')
    expect(names()).toContain('.zshrc')
    await rightClick(list())
    expect(menu()).toEqual(['New Folder ⇧⌘N', 'Go to Folder… ⇧⌘G', '-', 'Hide Hidden Files ⇧⌘.', 'Refresh ⌘R'])
    await choose('Go to Folder…')
    expect(document.activeElement).toBe(field())
  })

  it('opens from the keyboard for the selection, or for the folder', async () => {
    await show()
    expect(await press('F10', shift)).toBe(true)
    expect(menu()[0]).toBe('New Folder ⇧⌘N')
    await press('Escape')
    expect(document.activeElement).toBe(list())
    await press('ArrowDown')
    await press('ContextMenu')
    expect(menu()[0]).toBe('Open ⌘O')
    api.open.mockResolvedValue(ok(EMPTY))
    await choose('Open')
    expect(lastWhere()).toEqual(where({ item: APPS.id, folder: HOME.id }))
  })
})

describe('FilePane: for VoiceOver', () => {
  it('names the pane, the list and every kind of row', async () => {
    api.targets.mockResolvedValue({ [LINK.id]: 'releases/42' })
    await show()
    expect(Array.from(box.querySelectorAll('[role="group"]'), (g) => g.getAttribute('aria-label'))).toEqual(['This Mac', 'www@shop'])
    expect(list().getAttribute('aria-label')).toBe('Files in ~ on This Mac')
    expect(list().getAttribute('aria-multiselectable')).toBe('true')
    expect(row('apps').getAttribute('aria-label')).toBe('apps, folder')
    const date = row('file2').querySelector('.sftp-col--modified')!.textContent
    expect(row('file2').getAttribute('aria-label')).toBe(`file2, 4 KB, modified ${date}`)
    expect(api.targets).toHaveBeenCalledExactlyOnceWith('sftp-1', 'mac', HOME.id, [LINK.id])
    expect(row('current').getAttribute('aria-label')).toBe('current, link to releases/42')
    expect(row('current').title).toBe('current, link to releases/42')
    expect(row('file2').title).toBe('file2')
  })
})

/** The right pane while it has no list. */
const right = () => box.querySelectorAll<HTMLElement>('.sftp-pane')[1]
const texts = () => Array.from(right().querySelectorAll('h2, p, .sftp-said'), (e) => e.textContent)
const lists = () => Array.from(box.querySelectorAll<HTMLElement>('[role="listbox"]'))

describe('SftpTab: the server’s pane without a connection', () => {
  const failed = { link: 'failed', said: 'ssh: line 1\n<b>line 2</b>' }
  it.each([
    ['connecting', {}, undefined, ['Connecting to www@shop…'], 'Cancel'],
    ['connecting to a port', {}, 2222, ['Connecting to www@shop port 2222…'], 'Cancel'],
    ['connecting to the usual port', {}, 22, ['Connecting to www@shop…'], 'Cancel'],
    ['a saved sign-in', { notice: 'Signing in with the saved password.' }, undefined, ['Connecting to www@shop…', 'Signing in with the saved password.'], 'Cancel'],
    ['cancelled', { link: 'cancelled' }, undefined, ['Not connected.'], 'Connect'],
    ['refused', { ...failed, error: 'failed' }, undefined, ["Couldn't Connect", failed.said], 'Try Again'],
    ['refused without a word', { link: 'failed', error: 'failed' }, undefined, ["Couldn't Connect"], 'Try Again'],
    ['a saved key', { ...failed, error: 'saved_key' }, undefined, ["Couldn't Connect", "The server didn't accept the saved private key. Remove it in Edit Connection to use other keys.", failed.said], 'Try Again'],
    ['a changed host key', { ...failed, error: 'hostkey' }, undefined, ["The Server's Key Has Changed",
      'www@shop answers with another key than the one this Mac knows. Someone may be listening in, or the server was set up again. Portty stopped before signing in.',
      failed.said, 'If you know why it changed, remove the old key from ~/.ssh/known_hosts and try again.'], 'Try Again'],
    ['no SFTP', { ...failed, error: 'no_sftp' }, undefined, ['No SFTP on This Server',
      "The sign-in worked, but the server didn't start SFTP. Whoever runs the server has to turn it on.", failed.said], 'Try Again'],
  ])('%s', async (_state, state, port, shown, name) => {
    await show(state, { port })
    expect(texts()).toEqual(shown)
    const buttons = right().querySelectorAll('button')
    expect(Array.from(buttons, (b) => b.textContent)).toEqual([name])
    expect(right().querySelector('.sftp-title__name')!.textContent).toBe('www@shop')
    expect(right().querySelectorAll('[role="alert"]')).toHaveLength(state && 'error' in state && state.error === 'hostkey' ? 1 : 0)
    expect(right().querySelector('.sftp-said')?.children.length ?? 0).toBe(0) // text, never HTML
    await click(buttons[0])
    expect(name === 'Cancel' ? api.cancel : api.connect).toHaveBeenCalledExactlyOnceWith('sftp-1')
    expect(name === 'Cancel' ? api.connect : api.cancel).not.toHaveBeenCalled()
  })

  it('leaves the keys of this Mac’s pane alone', async () => {
    await show()
    expect(document.activeElement).toBe(list())
    await press('ArrowDown')
    expect(chosen()).toEqual(['apps'])
    await press('ArrowRight')
    expect(document.activeElement).toBe(list())
    expect(api.open.mock.calls.every((c) => c[1] === 'mac')).toBe(true)
  })

  it('keeps its button in focus when the state changes', async () => {
    await show()
    right().querySelector('button')!.focus()
    await show({ link: 'failed', error: 'failed', said: 'no' })
    expect(document.activeElement!.textContent).toBe('Try Again')
  })
})

describe('SftpTab: the server’s files', () => {
  beforeEach(() => { api.open.mockImplementation(async (_tab: string, side: string) => ok(side === 'mac' ? HOME : SITE)) })
  const up = { link: 'up' }

  it('shows them with their permissions', async () => {
    await show(up)
    expect(api.open.mock.calls).toEqual([['sftp-1', 'mac', where({})], ['sftp-1', 'server', where({})]])
    expect(right().getAttribute('aria-label')).toBe('www@shop')
    expect(lists()[1].getAttribute('aria-label')).toBe('Files in /var/www on www@shop')
    expect(right().querySelector('input')!.getAttribute('aria-label')).toBe('Folder on www@shop')
    const rows = Array.from(right().querySelectorAll('[role="option"]'))
    expect(rows.map((r) => r.querySelector('.sftp-col--permissions')!.textContent)).toEqual(['rwxrwxrwt', 'rw-r--r--'])
    expect(rows[0].getAttribute('aria-label')).toBe('logs, folder, permissions rwxrwxrwt')
    expect(rows[1].getAttribute('aria-label')).toMatch(/^index\.html, 4 KB, modified .*, permissions rw-r--r--$/)
    expect(rows[0].id).not.toBe(row('apps').id) // the two sides count their IDs apart
    const header = right().querySelector('.sftp-columns .sftp-col--permissions')!
    expect([header.tagName, header.textContent]).toEqual(['SPAN', 'Permissions'])
    expect(box.querySelectorAll('.sftp-pane')[0].querySelector('.sftp-col--permissions')).toBeNull()
    expect(row('file2').getAttribute('aria-label')).not.toContain('permissions')
  })

  it('gives the server’s list the focus once it is there', async () => {
    await show()
    await show(up)
    expect(document.activeElement).toBe(lists()[1])
    expect(right().className).toContain('sftp-pane--front')
  })

  it('leaves the focus where the user is working', async () => {
    await show()
    await press('ArrowDown')
    await show(up)
    expect(document.activeElement).toBe(lists()[0])
    expect(right().className).not.toContain('sftp-pane--front')
  })

  it('counts a click in this Mac’s pane as work too, until the user connects again', async () => {
    await show()
    await act(async () => { row('file2').dispatchEvent(new MouseEvent('mousedown', { bubbles: true })) })
    await show({ link: 'cancelled' })
    await click(right().querySelector('button')!)
    await show(up)
    expect(document.activeElement).toBe(lists()[1])
  })

  it('takes no focus from outside the tab', async () => {
    const other = document.createElement('button')
    document.body.appendChild(other)
    await show()
    other.focus()
    await show(up)
    expect(document.activeElement).toBe(other)
    other.remove()
  })

  it('has the focus there when a tab that connected in the background comes to the front', async () => {
    const other = document.createElement('button')
    document.body.appendChild(other)
    await show({}, { active: false })
    other.focus()
    await show(up, { active: false })
    expect(document.activeElement).toBe(other)
    await show(up)
    expect(document.activeElement).toBe(lists()[1])
    other.remove()
  })

  it('goes from list to list with ← and →', async () => {
    await show(up)
    expect(await press('ArrowRight')).toBe(true)
    expect(document.activeElement).toBe(lists()[1])
    expect(await press('ArrowLeft')).toBe(true)
    expect(document.activeElement).toBe(lists()[0])
    expect(await press('ArrowLeft')).toBe(true)
    expect(document.activeElement).toBe(lists()[0])
    await press('ArrowRight')
    expect(document.activeElement).toBe(lists()[1])
  })

  it('isn’t read again each time the window gets the focus', async () => {
    await show(up)
    api.open.mockClear()
    await act(async () => { window.dispatchEvent(new Event('focus')) })
    await settle()
    expect(api.open.mock.calls.map((c) => c[1])).toEqual(['mac'])
  })
})

describe('SftpTab: a lost link', () => {
  beforeEach(() => { api.open.mockImplementation(async (_tab: string, side: string) => ok(side === 'mac' ? HOME : SITE)) })
  const up = { link: 'up' }
  const lost = { link: 'lost' }
  const again = { link: 'reconnecting' }
  const failed = { link: 'lost', reason: 'ssh: connect to host shop port 22: Connection refused' }
  const strip = () => right().querySelector('.banner')
  const says = () => strip()?.querySelector('.banner__message')!.textContent
  const button_ = () => strip()!.querySelector<HTMLButtonElement>('.banner__action')
  const serverRows = () => Array.from(right().querySelectorAll<HTMLElement>('[role="option"]'))
  const picked = () => serverRows().filter((r) => r.getAttribute('aria-selected') === 'true').map((r) => r.querySelector('.sftp-row__name')!.textContent)
  const serverCalls = () => api.open.mock.calls.filter((c) => c[1] === 'server').map((c) => c[2])

  it('says so over the list, which stays and takes nothing', async () => {
    await show(up)
    await click(serverRows()[1])
    api.open.mockClear()
    await show(lost)
    expect(says()).toBe('SSH connection lost.')
    expect(strip()!.getAttribute('role')).toBe('status')
    expect(button_()!.textContent).toBe('Reconnect')
    expect(strip()!.compareDocumentPosition(right().querySelector('.sftp-columns')!)).toBe(Node.DOCUMENT_POSITION_FOLLOWING)
    expect(serverRows()).toHaveLength(2)
    expect(lists()[1].className).toContain('sftp-list--busy')
    expect(lists()[1].getAttribute('aria-disabled')).toBe('true')
    expect(right().querySelector('.sftp-status')!.textContent).toBe('1 of 2 selected')

    await click(serverRows()[0])
    await doubleClick(serverRows()[0])
    expect(picked()).toEqual(['index.html'])
    await rightClick(serverRows()[0])
    await rightClick(lists()[1])
    expect(menuItems()).toEqual([])
    lists()[1].focus()
    for (const key of ['ArrowUp', 'a', 'Home']) await press(key)
    for (const key of ['ArrowUp', 'ArrowDown', 'o', 'r', 'a', 'c']) expect(await press(key, cmd)).toBe(true)
    expect(picked()).toEqual(['index.html'])
    expect(api.copy).not.toHaveBeenCalled()

    const path = right().querySelector<HTMLInputElement>('.sftp-path input')!
    expect(path.readOnly).toBe(true)
    for (const el of right().querySelectorAll('.sftp-path > *')) expect(el.getAttribute('aria-disabled')).toBe('true')
    for (const el of right().querySelectorAll('.sftp-path button')) await click(el)
    path.focus()
    await press('Enter')
    expect(serverCalls()).toEqual([])
    // This Mac's side goes on.
    await click(row('file2'))
    expect(chosen()).toContain('file2')
  })

  it('leaves the focus where it was, in every state', async () => {
    await show(up)
    for (const at of [lists()[0], lists()[1], right().querySelector<HTMLElement>('.sftp-path input')!]) {
      at.focus()
      for (const state of [lost, again, failed, again, up]) {
        await show(state)
        expect(document.activeElement).toBe(at)
      }
    }
  })

  it('reconnects once, whatever is pressed twice', async () => {
    await show(up)
    await show(lost)
    const button = button_()!
    const press = new MouseEvent('mousedown', { bubbles: true, cancelable: true })
    button.dispatchEvent(press)
    expect(press.defaultPrevented).toBe(true)
    button.focus()
    await click(button)
    await click(button) // a second press, or a held Return
    expect(api.reconnect).toHaveBeenCalledExactlyOnceWith('sftp-1')
    expect(api.connect).not.toHaveBeenCalled()
    // Held on: what comes in its place must not get the key.
    await show(again)
    expect(document.activeElement).toBe(lists()[1])
    button_()!.focus()
    await show(failed)
    expect(document.activeElement).toBe(lists()[1])
    button_()!.focus()
    await click(button_()!)
    await click(button_()!)
    expect(api.reconnect).toHaveBeenCalledTimes(2)
  })

  it('takes the next press when an attempt failed too fast to be drawn', async () => {
    await show(up)
    await show(failed)
    await click(button_()!)
    await show({ ...failed }) // "reconnecting" and this came together
    await click(button_()!)
    expect(api.reconnect).toHaveBeenCalledTimes(2)
    // A held Return doesn't press again each time.
    for (const repeat of [false, true]) {
      const key = new KeyboardEvent('keydown', { key: 'Enter', repeat, bubbles: true, cancelable: true })
      await act(async () => { button_()!.dispatchEvent(key) })
      expect(key.defaultPrevented).toBe(repeat)
    }
  })

  it('shows the attempt with a way out, and why it failed', async () => {
    await show(up)
    await show(lost)
    await show(again)
    expect(says()).toBe('Connecting to www@shop…')
    expect(serverRows()).toHaveLength(2)
    await show({ ...again, notice: 'Signing in with the saved password.' })
    expect(says()).toBe('Connecting to www@shop… Signing in with the saved password.')
    expect(button_()!.textContent).toBe('Cancel')
    await click(button_()!)
    expect(api.cancel).toHaveBeenCalledExactlyOnceWith('sftp-1')
    await show(failed)
    expect(says()).toBe("Couldn't reconnect: ssh: connect to host shop port 22: Connection refused.")
    expect(button_()!.textContent).toBe('Reconnect')
    expect(lists()[1].getAttribute('aria-disabled')).toBe('true')
  })

  it('reads the same folder again when it is back, with what is still selected', async () => {
    await show(up)
    await click(serverRows()[1])
    await click(serverRows()[0], cmd)
    await show(lost)
    await show(again)
    api.open.mockClear()
    let answer!: (r: SFTPFolderResult) => void
    api.open.mockImplementation(() => new Promise((r) => { answer = r }))
    await show(up)
    expect(strip()).toBeNull()
    expect(serverCalls()).toEqual([where({ folder: SITE.id })])
    expect(lists()[1].className).toContain('sftp-list--busy') // the old list, until the new one is there
    expect(serverRows()).toHaveLength(2)
    await act(async () => { answer(ok({ ...SITE, items: [INDEX, item(7, 'new')] })) })
    await settle()
    expect(lists()[1].className).not.toContain('sftp-list--busy')
    expect(lists()[1].getAttribute('aria-disabled')).toBeNull()
    expect(picked()).toEqual(['index.html'])
    expect(serverRows()).toHaveLength(2)
  })

  it('shows home when the folder is gone', async () => {
    await show(up)
    await show(lost)
    await show(again)
    api.open.mockImplementation(async () => ok(folder(300, '/home/www', [INDEX], { missing: '/var/www' })))
    await show(up)
    expect(says()).toBe('“/var/www” is no longer there, so this shows your home folder.')
    expect(right().querySelector('input')!.value).toBe('/home/www')
  })

  it('drops a read, a message and a menu that the loss caught', async () => {
    await show(up)
    let answer!: (r: SFTPFolderResult) => void
    api.open.mockImplementation(() => new Promise((r) => { answer = r }))
    await doubleClick(serverRows()[0])
    await rightClick(serverRows()[1])
    expect(menuItems()).not.toEqual([])
    await show(lost)
    expect(menuItems()).toEqual([])
    expect(document.activeElement).toBe(lists()[1])
    await act(async () => { answer(no('failed', 'logs', 'the connection was lost')) })
    await settle()
    expect(says()).toBe('SSH connection lost.')
    expect(right().querySelectorAll('.banner')).toHaveLength(1)
    expect(right().querySelector('input')!.value).toBe('/var/www')
  })

  it('starts at the beginning when the link went before the first folder', async () => {
    api.open.mockImplementation(async (_tab: string, side: string) => (side === 'mac' ? ok(HOME) : no('cancelled')))
    await show(up)
    await show(lost)
    await show(again)
    api.open.mockClear()
    await show(up)
    expect(serverCalls()).toEqual([where({})])
  })

  it('has no button when the connection is gone', async () => {
    await show(up)
    await show(lost)
    await show({ link: 'gone' })
    expect(says()).toBe("SSH connection lost. This tab can't reconnect.")
    expect(strip()!.querySelector('button')).toBeNull()
    expect(serverRows()).toHaveLength(2)
  })

  it('takes the list away when the server has another key', async () => {
    await show(up)
    await press('ArrowRight')
    await show(lost)
    await show(again)
    await show({ link: 'failed', error: 'hostkey', said: 'known_hosts:1' })
    expect(texts()[0]).toBe("The Server's Key Has Changed")
    expect(right().querySelector('[role="listbox"]')).toBeNull()
    expect(document.activeElement).toBe(lists()[0])
    await click(right().querySelector('.empty-state__button')!)
    expect(api.connect).toHaveBeenCalledExactlyOnceWith('sftp-1')
    expect(api.reconnect).not.toHaveBeenCalled()
  })
})

describe('FilePane: Upload and Download', () => {
  const START = { code: '', reason: '', name: '' }
  const copy = (name: string) => Array.from(box.querySelectorAll<HTMLButtonElement>('.sftp-title button')).find((b) => b.textContent === name)!
  const off = (name: string) => copy(name).getAttribute('aria-disabled') === 'true'
  const server = () => box.querySelectorAll<HTMLElement>('[role="group"]')[1]
  const serverRow = (name: string) => Array.from(server().querySelectorAll<HTMLElement>('[role="option"]')).find((r) => r.querySelector('.sftp-row__name')!.textContent === name)!
  const both = async () => {
    api.open.mockImplementation(async (_t: string, side: string) => ok(side === 'mac' ? HOME : SITE))
    await show({ link: 'up' })
  }

  it('copy the selected files into the folder that the other pane shows', async () => {
    await both()
    expect(copy('Upload').title).toBe('Copy the selected items to /var/www')
    expect(copy('Download').title).toBe('Copy the selected items to ~')
    await click(row('file2'))
    await click(row('file10'), cmd)
    await click(row('current'), cmd) // a link: Go says in its row that it isn't copied
    await click(copy('Upload'))
    expect(api.start.mock.calls).toEqual([['sftp-1', 'mac', HOME.id, [LINK.id, FILE2.id, FILE10.id], { folder: SITE.id, item: 0 }]])
    expect(document.activeElement).toBe(list())
    await click(serverRow('index.html'))
    await click(copy('Download'))
    expect(api.start.mock.lastCall).toEqual(['sftp-1', 'server', SITE.id, [INDEX.id], { folder: HOME.id, item: 0 }])
  })

  it('do the same from the menu', async () => {
    await both()
    await click(row('file2'))
    await click(row('file10'), cmd)
    await rightClick(row('file2'))
    await choose('Upload 2 Items')
    expect(api.start.mock.lastCall![3]).toEqual([FILE2.id, FILE10.id])
    await rightClick(serverRow('index.html'))
    await choose('Download')
    expect(api.start.mock.lastCall!.slice(1, 4)).toEqual(['server', SITE.id, [INDEX.id]])
  })

  it('need something that can be copied', async () => {
    await both()
    expect(off('Upload')).toBe(true)
    for (const [names, disabled] of [[['current'], true], [['apps'], false], [['file2'], false], [['file2', 'apps'], false], [['file2', 'current'], false]] as [string[], boolean][]) {
      await click(row(names[0]))
      for (const n of names.slice(1)) await click(row(n), cmd)
      expect([names, off('Upload')]).toEqual([names, disabled])
      const before = api.start.mock.calls.length
      await click(copy('Upload'))
      expect(api.start.mock.calls.length - before).toBe(disabled ? 0 : 1)
    }
  })

  it('need a connection, and point to the text that says there is none', async () => {
    await show()
    await click(row('file2'))
    expect(off('Upload')).toBe(true)
    await both()
    await click(serverRow('index.html'))
    expect(off('Upload')).toBe(false)
    expect(off('Download')).toBe(false)
    await show({ link: 'lost' })
    for (const name of ['Upload', 'Download']) {
      expect(off(name)).toBe(true)
      expect(document.getElementById(copy(name).getAttribute('aria-describedby')!)!.textContent).toContain('SSH connection lost.')
      await click(copy(name))
    }
    await rightClick(row('file2'))
    expect(menuItems()[0].textContent).toBe('Upload')
    expect(menuItems()[0].getAttribute('aria-disabled')).toBe('true')
    expect(api.start).not.toHaveBeenCalled()
  })

  describe('while the other pane opens a folder', () => {
    const ALIAS = item(3, 'alias', { kind: 'link' })
    const WWW = folder(100, '/var/www', [LOGS, INDEX, ALIAS])
    const NEXT = folder(300, '/var/www/logs', [])
    let answer: (r: SFTPFolderResult) => void
    const says = (el: Element) => el.getAttribute('aria-describedby') && document.getElementById(el.getAttribute('aria-describedby')!)!.textContent
    const answered = async (r: SFTPFolderResult) => { await act(async () => { answer(r) }); await settle() }
    /** Both panes show a folder, a file is selected on the left, and the server answers when it is told to. */
    const begin = async () => {
      api.open.mockImplementation(async (_t: string, side: string) => ok(side === 'mac' ? HOME : WWW))
      await show({ link: 'up' })
      await click(row('file2'))
      expect(off('Upload')).toBe(false)
      expect(says(copy('Upload'))).toBeNull()
      api.open.mockImplementation((_t: string, side: string) => (side === 'mac' ? Promise.resolve(ok(HOME)) : new Promise((r) => { answer = r })))
    }
    const path = () => server().querySelector<HTMLInputElement>('.sftp-path__field')!
    const typePath = async () => {
      await act(async () => {
        path().focus()
        Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(path(), '/var/www/logs')
        path().dispatchEvent(new Event('input', { bubbles: true }))
      })
      await press('Enter', {}, path())
    }
    const ways: [string, () => Promise<unknown>][] = [
      ['a row', () => doubleClick(serverRow('logs'))],
      ['a link', () => doubleClick(serverRow('alias'))],
      ['a typed path', typePath],
      ['Up', () => click(server().querySelector('button[aria-label="Enclosing Folder"]')!)],
    ]
    it.each(ways)('are off, and copy into the new one after that: %s', async (_how, go) => {
      await begin()
      await go()
      expect(off('Upload')).toBe(true)
      expect(says(copy('Upload'))).toBe("The other pane hasn't opened its folder yet.")
      await click(copy('Upload'))
      await rightClick(row('file2'))
      const inMenu = menuItems().find((i) => i.textContent === 'Upload')!
      expect(inMenu.getAttribute('aria-disabled')).toBe('true')
      expect(says(inMenu)).toBe("The other pane hasn't opened its folder yet.")
      await press('Escape')
      expect(api.start).not.toHaveBeenCalled()
      await answered(ok(NEXT))
      expect(off('Upload')).toBe(false)
      expect(says(copy('Upload'))).toBeNull()
      await click(copy('Upload'))
      expect(api.start.mock.lastCall![4]).toEqual({ folder: NEXT.id, item: 0 })
    })

    it.each(ways)('are on again for the old one when it fails: %s', async (_how, go) => {
      await begin()
      await go()
      await answered(no('failed', 'logs', "you don't have permission"))
      expect(off('Upload')).toBe(false)
      await click(copy('Upload'))
      expect(api.start.mock.lastCall![4]).toEqual({ folder: WWW.id, item: 0 })
    })

    it.each(ways)('are on again after Esc: %s', async (_how, go) => {
      await begin()
      await go()
      await press('Escape', {}, server().querySelector('[role="listbox"]')!)
      expect(lastWhere()).toEqual(where({ folder: WWW.id })) // which makes Go let go of the other one
      expect(off('Upload')).toBe(false)
    })

    it('stay on while it only reads its folder again', async () => {
      await begin()
      await click(server().querySelector('button[aria-label="Refresh"]')!)
      expect(lastWhere()).toEqual(where({ folder: WWW.id }))
      expect(off('Upload')).toBe(false)
      await answered(ok(WWW))
      await show({ link: 'up', serverGot: 1 })
      expect(off('Upload')).toBe(false)
      await click(copy('Upload'))
      expect(api.start.mock.lastCall![4]).toEqual({ folder: WWW.id, item: 0 })
    })

    it('holds for Download, too', async () => {
      await begin()
      await click(serverRow('index.html'))
      expect(off('Download')).toBe(false)
      api.open.mockImplementation(() => new Promise((r) => { answer = r }))
      await doubleClick(row('apps'))
      expect(off('Download')).toBe(true)
      await answered(ok(EMPTY))
      expect(off('Download')).toBe(false)
    })
  })

  it('start once for two presses, and say why nothing started', async () => {
    let done!: (p: SFTPProblem) => void
    api.start.mockReturnValue(new Promise((r) => { done = r }))
    await both()
    await click(row('file2'))
    await click(copy('Upload'))
    await click(copy('Upload'))
    expect(api.start).toHaveBeenCalledOnce()
    await act(async () => { done({ code: 'failed', reason: "it's no longer there", name: '' }) })
    await settle()
    expect(message()).toBe("Couldn't start the upload: it's no longer there.")
    api.start.mockResolvedValue({ code: 'installing', reason: 'Portty is about to restart for an update. Start this again afterwards', name: '' })
    await click(copy('Upload'))
    expect(message()).toBe('Portty is about to restart for an update. Start this again afterwards.')
    api.start.mockResolvedValue(START)
    await click(copy('Upload'))
    expect(message()).toBeUndefined()
  })

  it('read the folder again that got a file, with its selection', async () => {
    await both()
    await click(serverRow('index.html'))
    api.open.mockClear()
    api.open.mockImplementation(async () => ok({ ...SITE, items: [...SITE.items, item(9, 'new.txt')] }))
    await show({ link: 'up', serverGot: 1 })
    expect(api.open.mock.calls.map((c) => c[1])).toEqual(['server'])
    expect(lastWhere()).toEqual(where({ folder: SITE.id }))
    expect(serverRow('new.txt')).toBeDefined()
    expect(serverRow('index.html').getAttribute('aria-selected')).toBe('true')
    await show({ link: 'up', serverGot: 1 })
    expect(api.open).toHaveBeenCalledOnce()
  })
})

describe('FilePane: new folder and rename', () => {
  const name = () => box.querySelector<HTMLInputElement>('.sftp-row__field')
  const marked = () => name()!.value.slice(name()!.selectionStart!, name()!.selectionEnd!)
  const write = async (text: string) => {
    await act(async () => {
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(name(), text)
      name()!.dispatchEvent(new Event('input', { bubbles: true }))
    })
  }
  /** The bindings of a change answer when the test says so. */
  const hold = (binding: typeof api.make) => {
    let answer!: (c: SFTPChanged) => void
    binding.mockImplementation(() => new Promise((r) => { answer = r }))
    return async (c: SFTPChanged) => { await act(async () => { answer(c) }); await settle() }
  }
  const MADE = item(9, 'untitled folder', { kind: 'folder' })

  it.each([
    ['⇧⌘N', () => press('N', { ...cmd, ...shift })],
    ['the menu', async () => { await rightClick(list()); await choose('New Folder') }],
    ['the button', () => click(button('New Folder'))],
  ])('makes a folder with %s, in a field at the top of the list', async (_way, start) => {
    await show()
    expect(button('New Folder').title).toBe('New Folder')
    expect(box.querySelector('.sftp-path')!.children[2]).toBe(button('New Folder'))
    await start()
    expect(document.activeElement).toBe(name())
    expect(name()!.getAttribute('aria-label')).toBe('New folder name')
    expect(marked()).toBe('untitled folder')
    expect(name()!.closest<HTMLElement>('.sftp-row')!.style.top).toBe('0px')
    expect(row('apps').style.top).toBe('28px')
    expect(api.make).not.toHaveBeenCalled()

    api.make.mockResolvedValue({ ...DONE, select: MADE.id })
    api.open.mockResolvedValue(ok({ ...HOME, items: [...HOME.items, MADE] }))
    expect(await press('Enter')).toBe(true)
    expect(api.make).toHaveBeenCalledExactlyOnceWith('sftp-1', 'mac', HOME.id, 'untitled folder')
    expect(lastWhere()).toEqual(where({ folder: HOME.id }))
    expect(name()).toBeNull()
    expect(chosen()).toEqual(['untitled folder'])
    expect(document.activeElement).toBe(list())
    expect(row('apps').style.top).toBe('0px')
  })

  it('offers the first folder of an empty one', async () => {
    api.open.mockResolvedValue(ok(EMPTY))
    await show()
    await press('n', { ...cmd, ...shift })
    expect(name()).not.toBeNull()
    expect(box.textContent).not.toContain('This folder is empty.')
  })

  it.each([
    ['file2', 'file2'], ['archive.tar.gz', 'archive.tar'], ['.zshrc', '.zshrc'], ['photos.d', 'photos.d'], ['link.txt', 'link.txt'],
  ])('starts the new name of %s with the right part selected', async (which, part) => {
    api.open.mockResolvedValue(ok(folder(1, '~', [FILE2, HIDDEN, item(7, 'archive.tar.gz'), item(8, 'photos.d', { kind: 'folder' }), item(9, 'link.txt', { kind: 'link' })])))
    await show()
    await press('.', { ...cmd, ...shift })
    await click(row(which))
    expect(await press('Enter')).toBe(true)
    expect(document.activeElement).toBe(name())
    expect(name()!.getAttribute('aria-label')).toBe(`New name for ${which}`)
    expect(name()!.value).toBe(which)
    expect(marked()).toBe(part)
  })

  it('renames with Return and from the menu, keeps the spaces, and shows the item under its new name', async () => {
    const scrolled = vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(28)
    await show()
    await rightClick(row('apps'))
    await choose('Rename')
    const answer = hold(api.rename)
    await write(' zebra ')
    await press('Enter')
    expect(api.rename).toHaveBeenCalledExactlyOnceWith('sftp-1', 'mac', HOME.id, APPS.id, ' zebra ')
    // Until the answer comes the field takes nothing.
    expect(name()!.readOnly).toBe(true)
    expect(name()!.getAttribute('aria-disabled')).toBe('true')
    await press('Enter')
    expect(await press('Escape')).toBe(true)
    expect(name()).not.toBeNull()
    expect(api.rename).toHaveBeenCalledOnce()

    const zebra = item(APPS.id, ' zebra ', { kind: 'folder' })
    api.open.mockResolvedValue(ok({ ...HOME, items: [FILE10, SITES, FILE2, LINK, zebra] }))
    await answer({ ...DONE, select: APPS.id })
    expect(name()).toBeNull()
    expect(chosen()).toEqual([' zebra '])
    expect(current()).toBe(' zebra ')
    expect(list().scrollTop).toBe(names().indexOf(' zebra ') * 28)
    expect(document.activeElement).toBe(list())
    scrolled.mockRestore()
  })

  it('changes nothing with Esc, a click elsewhere, an empty name or the same one', async () => {
    await show()
    const ends: [string, () => Promise<unknown>, () => Element | null][] = [
      ['Escape', () => press('Escape'), list],
      ['empty', async () => { await write(''); await press('Enter') }, list],
      ['the same', () => press('Enter'), list],
      ['the path field', async () => { await act(async () => { field().focus() }) }, field],
      ['another row', async () => { await act(async () => { name()!.blur() }); await click(row('file10')) }, list],
    ]
    for (const [how, end, focus] of ends) {
      await click(row('file2'))
      await press('Enter')
      if (how !== 'the same') await write('other')
      await end()
      expect([how, name()]).toEqual([how, null])
      expect([how, document.activeElement === focus()]).toEqual([how, true])
    }
    await press('n', { ...cmd, ...shift })
    await press('Escape')
    expect(name()).toBeNull()
    expect(api.rename).not.toHaveBeenCalled()
    expect(api.make).not.toHaveBeenCalled()
    expect(names()).toContain('file2')
  })

  it('stays open while another app or a dialog is in front', async () => {
    await show()
    await click(row('file2'))
    await press('Enter')
    await write('half')
    // Another app: the field is still the page's active element.
    await act(async () => { name()!.dispatchEvent(new FocusEvent('focusout', { bubbles: true })) })
    expect(name()!.value).toBe('half')
    await act(async () => { window.dispatchEvent(new Event('focus')) }) // coming back reads the folder again
    await settle()
    expect(name()!.value).toBe('half')
    const dialog = document.createElement('div')
    dialog.setAttribute('aria-modal', 'true')
    dialog.innerHTML = '<button>Skip</button>'
    document.body.appendChild(dialog)
    await act(async () => { dialog.querySelector('button')!.focus() })
    expect(name()!.value).toBe('half')
    dialog.remove()
  })

  it('stays open and keeps the focus when the server connects', async () => {
    await show()
    await click(row('file2'))
    await press('Enter')
    await act(async () => { list().dispatchEvent(new KeyboardEvent('keydown', { key: 'x', bubbles: true })) })
    await write('half')
    await show({ link: 'up' })
    expect(name()!.value).toBe('half')
    expect(document.activeElement).toBe(name())
  })

  it('leaves the keys of the field to the field', async () => {
    await show()
    await click(row('file2'))
    await press('Enter')
    for (const [key, mods] of [['a', cmd], ['c', cmd], ['ArrowUp', {}], ['Home', shift], ['ArrowLeft', {}], ['x', {}], [' ', {}], ['Enter', { isComposing: true }], ['Enter', { keyCode: 229 }], ['Enter', { repeat: true }]] as [string, KeyboardEventInit][]) {
      expect([key, await press(key, mods)]).toEqual([key, false])
    }
    expect(chosen()).toEqual([])
    expect(api.copy).not.toHaveBeenCalled()
    expect(name()).not.toBeNull()
  })

  it.each([
    ['exists', 'taken', '', '“taken” already exists here. Choose another name.'],
    ['bad_name', 'a/b', '', 'A name can\'t contain “/”.'],
    ['bad_name', '..', '', '“..” can\'t be used as a name.'],
    ['failed', 'x', "you don't have permission", 'Couldn\'t rename “file2”: you don\'t have permission.'],
  ])('keeps the field open after a refusal: %s %s', async (code, typed_, reason, text) => {
    api.rename.mockResolvedValue(refused(code, typed_, reason))
    await show()
    await click(row('file2'))
    await press('Enter')
    await write(typed_)
    const reads = api.open.mock.calls.length
    await press('Enter')
    expect(message()).toBe(text)
    expect(document.activeElement).toBe(name())
    expect(name()!.value).toBe(typed_)
    expect(name()!.readOnly).toBe(false)
    expect(api.open).toHaveBeenCalledTimes(reads)
    api.rename.mockResolvedValue({ ...DONE, select: FILE2.id })
    await write('free')
    await press('Enter')
    expect(message()).toBeUndefined()
    expect(name()).toBeNull()
  })

  it('says why no folder was made', async () => {
    api.make.mockResolvedValue(refused('failed', 'untitled folder', 'the disk is full'))
    await show()
    await press('n', { ...cmd, ...shift })
    await press('Enter')
    expect(message()).toBe("Couldn't create the folder: the disk is full.")
    expect(name()!.value).toBe('untitled folder')
    api.make.mockRejectedValue(new Error('no answer'))
    await press('Enter')
    expect(message()).toBe("Couldn't create the folder: no answer.")
  })

  it('leaves the field when the refusal finds the user elsewhere', async () => {
    const answer = hold(api.rename)
    await show()
    await click(row('file2'))
    await press('Enter')
    await write('taken')
    await press('Enter')
    await act(async () => { field().focus() })
    expect(name()).not.toBeNull() // the answer is still to come
    await answer(refused('exists', 'taken'))
    expect(message()).toBe('“taken” already exists here. Choose another name.')
    expect(name()).toBeNull()
    expect(document.activeElement).toBe(field())
  })

  it('starts empty for a name that can’t be shown, and never sends the shown form', async () => {
    api.open.mockResolvedValue(ok(folder(1, '~', [item(7, 'caf\\xE9.txt', { exact: false })])))
    await show()
    await click(rows()[0])
    await press('Enter')
    expect(name()!.value).toBe('')
    expect(name()!.getAttribute('aria-label')).toBe('New name for caf\\xE9.txt')
    await press('Enter')
    expect(name()).toBeNull()
    expect(api.rename).not.toHaveBeenCalled()
    await press('Enter')
    await write('caf\\xE9.txt')
    await press('Enter')
    expect(api.rename.mock.lastCall![4]).toBe('caf\\xE9.txt') // the user typed it
  })

  it('renames nothing with Return when several items are selected, or none', async () => {
    await show()
    expect(await press('Enter')).toBe(true)
    await click(row('file2'))
    await click(row('file10'), cmd)
    expect(await press('Enter')).toBe(true)
    await click(row('file2'))
    await press('Enter', { repeat: true })
    expect(name()).toBeNull()
  })

  it('reads the folder anew after a change although a read is running, and doesn’t go back to a folder the user left', async () => {
    const answer = hold(api.rename)
    await show()
    await click(row('file2'))
    await press('Enter')
    await write('new')
    await press('Enter')
    let old!: (r: SFTPFolderResult) => void
    api.open.mockImplementationOnce(() => new Promise((r) => { old = r }))
    await act(async () => { window.dispatchEvent(new Event('focus')) })
    api.open.mockResolvedValue(ok({ ...HOME, items: [item(FILE2.id, 'new')] }))
    await answer({ ...DONE, select: FILE2.id })
    await act(async () => { old(ok(HOME)) }) // began before the change
    await settle()
    expect(names()).toEqual(['new'])

    const late = hold(api.rename)
    await press('Enter')
    await write('newer')
    await press('Enter')
    api.open.mockResolvedValue(ok(EMPTY))
    await press('ArrowUp', cmd, list())
    await type('~/apps')
    await press('Enter', {}, field())
    expect(names()).toEqual([])
    const reads = api.open.mock.calls.length
    await late({ ...DONE, select: FILE2.id })
    expect(api.open).toHaveBeenCalledTimes(reads)
    expect(field().value).toBe('~/apps')
  })

  describe('on the server', () => {
    const lists = () => Array.from(box.querySelectorAll<HTMLElement>('[role="listbox"]'))
    const right = () => box.querySelectorAll<HTMLElement>('.sftp-pane')[1]
    const says = () => Array.from(right().querySelectorAll('.banner__message'), (n) => n.textContent)
    const start = async () => {
      api.open.mockImplementation(async (_tab: string, side: string) => ok(side === 'mac' ? HOME : SITE))
      await show({ link: 'up' })
      await click(right().querySelectorAll<HTMLElement>('[role="option"]')[1])
      await press('Enter')
      await write('INDEX.html')
    }
    it.each([
      ['moved_part', "Couldn't rename “index.html”: the connection was lost. It's now called “index.html.01.portty-rename”."],
      ['may_be_moved', "Couldn't rename “index.html”: the connection was lost. It may now be called “index.html.01.portty-rename”."],
    ])('says what an item is called that stopped halfway, over a lost link and after it: %s', async (code, text) => {
      const c = refused(code, 'index.html.01.portty-rename', 'the connection was lost')
      for (const first of ['the answer', 'the loss']) {
        const answer = hold(api.rename)
        await start()
        await press('Enter')
        if (first === 'the answer') await answer(c)
        await show({ link: 'lost' })
        if (first === 'the loss') await answer(c)
        expect(name()).toBeNull()
        expect(says()).toEqual(['SSH connection lost.', text])
        await show({ link: 'reconnecting' })
        await show({ link: 'up' })
        expect(says()).toEqual([text])
        await click(right().querySelector('.banner__dismiss')!)
        expect(says()).toEqual([])
      }
    })

    it('shows an item that stopped halfway on a link that is up', async () => {
      await start()
      const now = item(INDEX.id, 'index.html.01.portty-rename')
      api.open.mockImplementation(async () => ok({ ...SITE, items: [LOGS, now] }))
      api.rename.mockResolvedValue({ ...refused('moved_part', now.name, "you don't have permission"), select: INDEX.id })
      await press('Enter')
      expect(says()).toEqual(["Couldn't rename “index.html”: you don't have permission. It's now called “index.html.01.portty-rename”."])
      expect(right().querySelector('[aria-selected="true"] .sftp-row__name')!.textContent).toBe(now.name)
      // It is said until that item has another name, or the user dismisses it.
      api.rename.mockResolvedValue({ ...DONE, select: LOGS.id })
      for (const [which, left] of [[0, 1], [1, 0]]) {
        await click(right().querySelectorAll<HTMLElement>('[role="option"]')[which])
        await press('Enter')
        await write('good')
        await press('Enter')
        expect(says()).toHaveLength(left)
      }
    })

    it('says only that the link is lost for a change that it stopped, and takes no change until it is back', async () => {
      const answer = hold(api.rename)
      await start()
      await press('Enter')
      await show({ link: 'lost' })
      await answer(refused('failed', 'INDEX.html', 'the connection was lost'))
      expect(name()).toBeNull()
      expect(says()).toEqual(['SSH connection lost.'])
      const make = right().querySelector<HTMLElement>('[aria-label="New Folder"]')!
      expect(make.getAttribute('aria-disabled')).toBe('true')
      expect(document.getElementById(make.getAttribute('aria-describedby')!)!.textContent).toContain('SSH connection lost.')
      await click(make)
      lists()[1].focus()
      expect(await press('Enter')).toBe(true)
      expect(await press('n', { ...cmd, ...shift })).toBe(true)
      expect(name()).toBeNull()
      // This Mac's side goes on.
      expect(button('New Folder').getAttribute('aria-disabled')).toBeNull()
    })
  })
})

describe('FilePane: Move…', () => {
  let left = false // the dialog was closed while it moved
  beforeEach(() => { left = false })
  /** Opens Move… for items and gives what the dialog calls with the typed path. */
  const ask = async (...which: string[]) => {
    await click(row(which[0]))
    for (const n of which.slice(1)) await click(row(n), cmd)
    await rightClick(row(which[0]))
    await choose(which.length === 1 ? 'Move…' : `Move ${which.length} Items…`)
    const m = onAsk.mock.lastCall![0] as MoveRequest
    return { m, move: async (path: string) => { let said: string | null = null; await act(async () => { said = await m.move(path, () => left) }); await settle(); return said } }
  }
  const THREE = ['apps', 'Sites', 'file2']

  it('asks with the folder on show, and moves to what was typed', async () => {
    await show()
    const { m, move } = await ask('file2')
    expect([m.name, m.count, m.path, m.side]).toEqual(['file2', 1, '~', 'mac'])
    expect(document.activeElement).toBe(list())
    api.open.mockResolvedValue(ok({ ...HOME, items: HOME.items.filter((i) => i.id !== FILE2.id) }))
    expect(await move('Sites')).toBeNull()
    expect(api.move).toHaveBeenCalledExactlyOnceWith('sftp-1', 'mac', HOME.id, [FILE2.id], { folder: HOME.id, item: 0, typed: 'Sites' })
    expect(lastWhere()).toEqual(where({ folder: HOME.id }))
    expect(names()).not.toContain('file2')
    expect(chosen()).toEqual([])
    expect(message()).toBeUndefined()
  })

  it.each([
    ['no_folder', 'nope', 'There is no folder “nope”.'],
    ['into_itself', 'apps', "A folder can't be moved into itself."],
  ])('gives the dialog what belongs under its field: %s', async (code, path, text) => {
    api.move.mockResolvedValue(refused(code, path, '', 1))
    await show()
    const { move } = await ask('apps')
    expect(await move(path)).toBe(text)
    expect(message()).toBeUndefined()
  })

  it.each([
    [['file2'], refused('exists', 'Sites', '', 1), 'Couldn\'t move “file2”: “Sites” already has an item with that name.'],
    [THREE, refused('exists', 'www', '', 2), '2 of 3 items weren\'t moved. “www” already has items with their names.'],
    [THREE, refused('exists', 'www', '', 1), '1 of 3 items wasn\'t moved. “www” already has an item with its name.'],
    [['file2'], refused('other_disk', 'USB', '', 1), 'Couldn\'t move “file2”: “USB” is on another disk. Use Finder for that.'],
    [THREE, refused('other_disk', 'USB', '', 3), '3 of 3 items weren\'t moved. “USB” is on another disk. Use Finder for that.'],
    [['file2'], refused('failed', 'file2', 'the server said “Failure”', 1), 'Couldn\'t move “file2”: the server said “Failure”.'],
    [THREE, refused('failed', 'Sites', "you don't have permission", 2), '2 of 3 items weren\'t moved. “Sites”: you don\'t have permission.'],
    [THREE, refused('failed', '', "it's no longer there", 3), "3 of 3 items weren't moved: it's no longer there."],
    [['file2'], refused('private', 'Documents', '', 1), "macOS doesn't let Portty see “Documents”. Allow it in System Settings, Privacy & Security, Files and Folders."],
  ] as [string[], SFTPChanged, string][])('says in the pane what wasn’t moved: %j', async (which, answer, text) => {
    api.move.mockResolvedValue(answer)
    await show()
    const { move } = await ask(...which)
    const reads = api.open.mock.calls.length
    expect(await move('/x')).toBeNull()
    expect(message()).toBe(text)
    // Read again only when something was moved.
    expect(api.open.mock.calls.length - reads).toBe(answer.failed < which.length ? 1 : 0)
  })

  it('says that the folder can’t be read after a move', async () => {
    await show()
    const { move } = await ask('file2')
    api.open.mockResolvedValue(no('failed', 'me', "it's no longer there"))
    expect(await move('/x')).toBeNull()
    expect(message()).toBe("Couldn't open “me”: it's no longer there.")
  })

  it('says how it ended when the dialog was closed before that', async () => {
    left = true
    await show()
    let { move } = await ask('file2')
    expect(await move('~/apps')).toBeNull()
    expect(message()).toBe('“file2” was moved to “~/apps”.')
    ;({ move } = await ask(...THREE))
    expect(await move('/x')).toBeNull()
    expect(message()).toBe('3 items were moved to “/x”.')
    for (const [answer, text] of [
      [refused('no_folder', 'nope', '', 3), 'There is no folder “nope”.'],
      [refused('into_itself', 'apps', '', 3), "A folder can't be moved into itself."],
      [refused('failed', '', "it's no longer there", 3), "3 of 3 items weren't moved: it's no longer there."],
    ] as [SFTPChanged, string][]) {
      api.move.mockResolvedValue(answer)
      expect(await move('nope')).toBeNull()
      expect(message()).toBe(text)
    }
  })

  it('says it when the move doesn’t answer', async () => {
    api.move.mockRejectedValue(new Error('no answer'))
    await show()
    const { move } = await ask('file2')
    expect(await move('/x')).toBeNull()
    expect(message()).toBe("Couldn't move “file2”: no answer.")
  })

  it('takes the dialog back when the server is lost', async () => {
    api.open.mockImplementation(async (_tab: string, side: string) => ok(side === 'mac' ? HOME : SITE))
    await show({ link: 'up' })
    await show({ link: 'lost' })
    expect(onAsk.mock.calls).toEqual([[null]])
  })
})

describe('FilePane: Move to Trash', () => {
  const THREE = ['apps', 'Sites', 'file2']
  const pick = async (which: string[]) => {
    await click(row(which[0]))
    for (const n of which.slice(1)) await click(row(n), cmd)
  }

  it('takes the selected items with ⌘⌫ and from the menu, without a question', async () => {
    await show()
    await pick(['file2'])
    api.open.mockResolvedValue(ok({ ...HOME, items: HOME.items.filter((i) => i.id !== FILE2.id) }))
    expect(await press('Backspace', cmd)).toBe(true)
    expect(api.trash).toHaveBeenCalledExactlyOnceWith('sftp-1', HOME.id, [FILE2.id])
    expect(lastWhere()).toEqual(where({ folder: HOME.id }))
    expect(names()).not.toContain('file2')
    expect([chosen(), message(), document.querySelector('[role="dialog"]')]).toEqual([[], undefined, null])

    await pick(['apps', 'Sites'])
    await rightClick(row('Sites'))
    await choose('Move 2 Items to Trash')
    expect(api.trash).toHaveBeenLastCalledWith('sftp-1', HOME.id, [APPS.id, SITES.id])
    expect(api.count).not.toHaveBeenCalled()
  })

  it('does it once for a held key or a second press, and nothing without a selection', async () => {
    await show()
    expect(await press('Backspace', cmd)).toBe(true)
    await press('Backspace')
    expect(api.trash).not.toHaveBeenCalled()
    await pick(['file2'])
    await press('Backspace', { ...cmd, repeat: true })
    await press('Backspace', { ...cmd, shiftKey: true })
    expect(api.trash).not.toHaveBeenCalled()
    let done!: (c: SFTPChanged) => void
    api.trash.mockReturnValue(new Promise((r) => { done = r }))
    await press('Backspace', cmd)
    await press('Backspace', cmd)
    expect(api.trash).toHaveBeenCalledOnce()
    await act(async () => { done(DONE) })
  })

  it.each([
    [['file2'], refused('failed', 'file2', "you don't have permission", 1), "Couldn't move “file2” to the Trash: you don't have permission. It wasn't deleted."],
    [THREE, refused('failed', 'Sites', "you don't have permission", 2), "2 of 3 items weren't moved to the Trash: you don't have permission. They weren't deleted."],
    [THREE, refused('failed', 'Sites', "you don't have permission", 1), "1 of 3 items wasn't moved to the Trash: you don't have permission. It wasn't deleted."],
    [['file2'], refused('no_trash', 'file2', 'this disk has no Trash', 1), "This disk has no Trash, so “file2” wasn't deleted."],
    [THREE, refused('no_trash', 'apps', 'this disk has no Trash', 3), "This disk has no Trash, so 3 of 3 items weren't deleted."],
    [['file2'], refused('private', 'Documents', '', 1), "macOS doesn't let Portty see “Documents”. Allow it in System Settings, Privacy & Security, Files and Folders."],
  ] as [string[], SFTPChanged, string][])('says in the pane what is still there: %j', async (which, answer, text) => {
    api.trash.mockResolvedValue(answer)
    await show()
    await pick(which)
    const reads = api.open.mock.calls.length
    await press('Backspace', cmd)
    expect(message()).toBe(text)
    expect(api.open.mock.calls.length - reads).toBe(answer.failed < which.length ? 1 : 0)
  })
})

describe('FilePane: Permissions…', () => {
  const NOW = item(3, 'now', { kind: 'link' })
  const WWW = folder(100, '/var/www', [LOGS, INDEX, NOW])
  const right = () => box.querySelectorAll<HTMLElement>('.sftp-pane')[1]
  const there = (name: string) => Array.from(right().querySelectorAll<HTMLElement>('[role="option"]')).find((r) => r.querySelector('.sftp-row__name')!.textContent === name)!
  const asked = () => onAsk.mock.lastCall![0] as PermissionsRequest
  let left = false // the dialog was closed while it saved
  beforeEach(() => { left = false })
  const both = async () => {
    api.open.mockImplementation(async (_tab: string, side: string) => ok(side === 'mac' ? HOME : WWW))
    await show({ link: 'up' })
    onAsk.mockClear()
  }

  it('asks with ⌘I and from the menu, on the right only, and never for links alone', async () => {
    await both()
    await click(row('file2'))
    expect(await press('i', cmd)).toBe(false)
    expect(onAsk).not.toHaveBeenCalled()

    await click(there('index.html'))
    expect(await press('i', { ...cmd, repeat: true })).toBe(true)
    expect(onAsk).not.toHaveBeenCalled()
    await press('i', cmd)
    expect(asked()).toMatchObject({ items: [INDEX], links: 0 })
    await click(there('now'), cmd)
    await click(there('logs'), cmd)
    await rightClick(there('logs'))
    await choose('Permissions…')
    expect(asked()).toMatchObject({ items: [LOGS, INDEX], links: 1 })

    onAsk.mockClear()
    await click(there('now'))
    await press('i', cmd)
    await rightClick(there('now'))
    expect(menu()).not.toContain('Permissions… ⌘I')
    expect(onAsk).not.toHaveBeenCalled()
  })

  it('changes the bits, shows them, and says what wasn’t changed in the dialog', async () => {
    await both()
    await click(there('index.html'))
    await press('i', cmd)
    api.open.mockResolvedValue(ok({ ...WWW, items: [LOGS, { ...INDEX, mode: 0o600 }, NOW] }))
    let said: string | null = ''
    await act(async () => { said = await asked().change(0, 0o044, () => left) })
    await settle()
    expect(said).toBeNull()
    expect(api.permit).toHaveBeenCalledExactlyOnceWith('sftp-1', WWW.id, [INDEX.id], 0, 0o044)
    expect(there('index.html').textContent).toContain('rw-------')
    expect(there('index.html').getAttribute('aria-selected')).toBe('true')

    const reads = api.open.mock.calls.length
    api.permit.mockResolvedValue(refused('failed', 'index.html', "you don't have permission", 1))
    expect(await asked().change(0, 0o044, () => left)).toBe("Couldn't change “index.html”: you don't have permission.")
    expect(api.open.mock.calls).toHaveLength(reads)
    await click(there('logs'), cmd)
    await press('i', cmd)
    expect(await asked().change(0, 0o044, () => left)).toBe("1 of 2 items wasn't changed: you don't have permission.")
    await settle()
    expect(api.open.mock.calls).toHaveLength(reads + 1)
    api.permit.mockResolvedValue(refused('failed', 'index.html', "you don't have permission", 2))
    expect(await asked().change(0, 0o044, () => left)).toBe("2 of 2 items weren't changed: you don't have permission.")
    api.permit.mockResolvedValue(refused('cancelled'))
    expect(await asked().change(0, 0o044, () => left)).toBeNull()
  })

  it('says how it ended when the dialog was closed before that', async () => {
    left = true
    const change = async () => { let said: string | null = ''; await act(async () => { said = await asked().change(0, 0o044, () => left) }); await settle(); return said }
    await both()
    await click(there('index.html'))
    await press('i', cmd)
    expect(await change()).toBeNull()
    expect(message()).toBe('The permissions of “index.html” were changed.')
    api.permit.mockResolvedValue(refused('failed', 'index.html', "you don't have permission", 1))
    expect(await change()).toBeNull()
    expect(message()).toBe("Couldn't change “index.html”: you don't have permission.")
    api.permit.mockResolvedValue(DONE)
    await click(there('logs'), cmd)
    await press('i', cmd)
    expect(await change()).toBeNull()
    expect(message()).toBe('The permissions of 2 items were changed.')
    // Without a link the strip says what there is to say.
    const { change: late } = asked()
    await show({ link: 'lost' })
    await act(async () => { await late(0, 0o044, () => true) })
    expect(message()).toBeUndefined()
  })

  it('takes the question back when the link is lost', async () => {
    await both()
    await click(there('index.html'))
    await press('i', cmd)
    await show({ link: 'lost' })
    expect(onAsk).toHaveBeenLastCalledWith(null)
  })
})

// 30-UI-SPEC section 3, its two tables, on both sides.
describe('FilePane: every menu and key', () => {
  const WWW = folder(100, '/var/www', [item(1, 'logs', { kind: 'folder' }), item(2, 'a.txt'), item(3, 'now', { kind: 'link' }), item(4, 'old', { kind: 'link' })])
  const pane = (side: string) => box.querySelectorAll<HTMLElement>('.sftp-pane')[side === 'mac' ? 0 : 1]
  const there = (side: string, name: string) => Array.from(pane(side).querySelectorAll<HTMLElement>('[role="option"]')).find((r) => r.querySelector('.sftp-row__name')!.textContent === name)!
  const both = async () => {
    api.open.mockImplementation(async () => ok(WWW))
    await show({ link: 'up' })
  }
  const FREE = ['New Folder ⇧⌘N', 'Go to Folder… ⇧⌘G', '-', 'Show Hidden Files ⇧⌘.', 'Refresh ⌘R']

  it.each<[string, string[], string[]]>([
    ['mac', ['logs'], ['Open ⌘O', '-', 'Upload', '-', 'Rename ↩', 'Move…', 'Copy Path ⌘C', '-', 'Move to Trash ⌘⌫']],
    ['mac', ['a.txt'], ['Upload', '-', 'Rename ↩', 'Move…', 'Copy Path ⌘C', '-', 'Move to Trash ⌘⌫']],
    ['mac', ['now'], ['Open ⌘O', '-', 'Rename ↩', 'Move…', 'Copy Path ⌘C', '-', 'Move to Trash ⌘⌫']],
    ['mac', ['logs', 'a.txt'], ['Upload 2 Items', '-', 'Move 2 Items…', 'Copy 2 Paths ⌘C', '-', 'Move 2 Items to Trash ⌘⌫']],
    ['mac', ['now', 'old'], ['Move 2 Items…', 'Copy 2 Paths ⌘C', '-', 'Move 2 Items to Trash ⌘⌫']],
    ['mac', [], FREE],
    ['server', ['logs'], ['Open ⌘O', '-', 'Download', '-', 'Rename ↩', 'Move…', 'Copy Path ⌘C', 'Permissions… ⌘I', '-', 'Delete… ⌘⌫']],
    ['server', ['a.txt'], ['Open ⌘O', 'Open in Mac Editor ⌘E', '-', 'Download', '-', 'Rename ↩', 'Move…', 'Copy Path ⌘C', 'Permissions… ⌘I', '-', 'Delete… ⌘⌫']],
    ['server', ['now'], ['Open ⌘O', 'Open in Mac Editor ⌘E', '-', 'Rename ↩', 'Move…', 'Copy Path ⌘C', '-', 'Delete… ⌘⌫']],
    ['server', ['logs', 'a.txt', 'now'], ['Download 3 Items', '-', 'Move 3 Items…', 'Copy 3 Paths ⌘C', 'Permissions… ⌘I', '-', 'Delete 3 Items… ⌘⌫']],
    ['server', ['now', 'old'], ['Move 2 Items…', 'Copy 2 Paths ⌘C', '-', 'Delete 2 Items… ⌘⌫']],
    ['server', [], FREE],
  ])('menu on %s of %j', async (side, which, items) => {
    await both()
    for (const [i, n] of which.entries()) await click(there(side, n), i ? cmd : {})
    await rightClick(which.length > 0 ? there(side, which[0]) : pane(side).querySelector('.sftp-list__rows')!)
    expect(menu()).toEqual(items)
  })

  it.each(['mac', 'server'])('keys on %s', async (side) => {
    const taken: [string, KeyboardEventInit][] = [
      ['ArrowDown', {}], ['ArrowUp', {}], ['ArrowDown', shift], ['ArrowUp', shift], ['ArrowLeft', {}], ['ArrowRight', {}],
      ['Home', {}], ['End', {}], ['PageUp', {}], ['PageDown', {}], ['Home', shift], ['End', shift], ['PageUp', shift], ['PageDown', shift],
      ['a', cmd], ['ArrowDown', cmd], ['o', cmd], ['ArrowUp', cmd], ['Enter', {}], ['Backspace', cmd], ['n', { ...cmd, ...shift }], ['g', { ...cmd, ...shift }],
      ['.', { ...cmd, ...shift }], ['r', cmd], ['c', cmd], ['x', {}], ['7', {}], ['F10', shift], ['ContextMenu', {}], ['Escape', {}], [' ', {}],
    ]
    const left: [string, KeyboardEventInit][] = [
      ['t', cmd], ['w', cmd], [',', cmd], ['h', cmd], ['q', cmd], ['s', { ...cmd, ctrlKey: true }], ['m', cmd], ['f', { ...cmd, ctrlKey: true }],
      ['z', cmd], ['z', { ...cmd, ...shift }], ['x', cmd], ['v', cmd], ['v', { ...cmd, ...shift, altKey: true }], ['y', cmd], ['s', cmd], ['f', cmd],
    ]
    ;(side === 'server' ? taken : left).push(['i', cmd], ['e', cmd])
    await both()
    for (const [keys, want] of [[taken, true], [left, false]] as const) {
      for (const [key, mods] of keys) {
        await click(there(side, 'a.txt'))
        expect([key, mods, await press(key, mods)]).toEqual([key, mods, want])
        if (document.querySelector('[role="menu"]') || box.querySelector('.sftp-row__field')) await press('Escape')
      }
    }
  })
})
