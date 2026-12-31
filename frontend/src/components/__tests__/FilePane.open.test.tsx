// Portty 31 (FILE-01, FILE-07): opening a file of the server by mouse, menu and key, and what the pane says
// about it (31-UI-SPEC sections 1 and 2). The bindings are fakes; the look and a real server are M-278's.

import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'

import type { SFTPEdit, SFTPFolder, SFTPItem, SFTPState } from '../../wailsjs/go/main/App'
import type { SFTPFileProblem } from '../FilePane'

const api = vi.hoisted(() => ({ folder: vi.fn(), stop: vi.fn() }))
vi.mock('../../wailsjs/go/main/App', () => ({
  OpenSFTPFolder: api.folder, StopOpeningSFTPFile: api.stop, SFTPLinkTargets: async () => ({}), SFTPTransfers: async () => [],
}))
import { SftpTab } from '../SftpTab'

const item = (id: number, name: string, kind = 'file'): SFTPItem => ({ id, name, exact: true, kind, size: 4000, time: 1_700_000_000, mode: 0o644 })
const ITEMS = [
  item(1, 'photos.png', 'folder'), item(2, 'latest', 'link'), item(3, 'pipe', 'other'), item(4, 'cat.png'), item(5, 'DOG.JPG'), item(6, 'anim.gif'), item(7, 'a.webp'), item(8, 'b.jpeg'),
  item(9, 'manual.pdf'), item(10, 'README.md'), item(11, 'more.markdown'), item(12, 'drawing.svg'), item(13, 'notes.txt'), item(14, 'png'), item(15, 'now.png', 'link'),
]
const folder = (select = 0): SFTPFolder => ({ id: 20, path: '/srv', name: 'srv', up: '/', items: ITEMS, more: false, unusable: 0, select, missing: '' })
const UP: SFTPState = { tab: 'sftp-1', link: 'up', error: '', said: '', reason: '', server: 'www@shop', port: 0, notice: '', question: null,
  transfers: { rows: 0, done: 0, failed: 0, retry: 0, stopped: 0, unfinished: 0, bytes: 0, size: 0, speed: 0 }, conflict: null, count: null, opening: null, macGot: 0, serverGot: 0 }

const openFile = vi.fn<(folder: number, item: number, how: string) => Promise<SFTPFileProblem | null>>()
let box: HTMLDivElement
let root: Root
beforeEach(() => {
  openFile.mockReset().mockResolvedValue(null)
  showEdit.mockReset()
  settings.mockReset()
  api.stop.mockReset().mockResolvedValue(undefined)
  api.folder.mockReset().mockImplementation(async (_tab: string, _side: string, to: { item: number }) =>
    ({ folder: folder(ITEMS.find((i) => i.id === to.item)?.kind === 'link' ? to.item : 0), problem: { code: '', reason: '', name: '' } }))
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
const showEdit = vi.fn()
const settings = vi.fn()
const view = (state: Partial<SFTPState>, app: string, says?: { text: string; settings?: boolean }) =>
  <SftpTab tab="sftp-1" server="www@shop" state={{ ...UP, ...state }} active onDetails={() => {}} edits={[]} onShowEdits={() => {}} onShowEdit={showEdit} onSettings={settings} says={says} onOpenFile={openFile} app={app} onAsk={() => {}} asks />
async function show(state: Partial<SFTPState> = {}, app = 'TextEdit') {
  await act(async () => { root.render(view(state, app)) })
  await settle()
}
const pane = (side: 'mac' | 'server' = 'server') => box.querySelectorAll<HTMLElement>('.sftp-pane')[side === 'mac' ? 0 : 1]
const list = (side: 'mac' | 'server' = 'server') => pane(side).querySelector<HTMLElement>('[role="listbox"]')!
const row = (name: string, side: 'mac' | 'server' = 'server') =>
  Array.from(pane(side).querySelectorAll<HTMLElement>('[role="option"]')).find((r) => r.querySelector('.sftp-row__name')!.textContent === name)!
const chosen = () => Array.from(pane().querySelectorAll('[aria-selected="true"] .sftp-row__name'), (n) => n.textContent)
const message = () => pane().querySelector('.banner--warning .banner__message')?.textContent ?? null
const status = (side: 'mac' | 'server' = 'server') => pane(side).querySelector('.sftp-status')!.textContent
const cancel = () => pane().querySelector<HTMLButtonElement>('button[aria-label="Cancel Opening"]')
const cmd = { metaKey: true }
async function press(key: string, mods: KeyboardEventInit = {}): Promise<boolean> {
  const e = new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true, ...mods })
  await act(async () => { document.activeElement!.dispatchEvent(e) })
  await settle()
  return e.defaultPrevented
}
async function click(el: Element, mods: MouseEventInit = {}) {
  await act(async () => { el.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, detail: 1, ...mods })) })
  await settle()
}
async function doubleClick(el: Element) {
  await click(el)
  await act(async () => { el.dispatchEvent(new MouseEvent('dblclick', { bubbles: true, cancelable: true, detail: 2 })) })
  await settle()
}
async function menuOf(el: Element) {
  await act(async () => { el.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true })) })
  return Array.from(document.querySelectorAll<HTMLElement>('[role="menuitem"]'))
}
const label = (i: HTMLElement) => i.querySelector('.desktop-menu__text')!.textContent
/** The files asked for since the last call. */
const asked = () => openFile.mock.calls.splice(0)

describe('FilePane: Open', () => {
  it.each<[string, () => Promise<unknown>]>([
    ['a double-click', () => doubleClick(row('notes.txt'))],
    ['the menu', async () => click((await menuOf(row('notes.txt'))).find((i) => label(i) === 'Open')!)],
    ['⌘O', async () => { await click(row('notes.txt')); expect(await press('o', cmd)).toBe(true) }],
    ['⌘↓', async () => { await click(row('notes.txt')); expect(await press('ArrowDown', cmd)).toBe(true) }],
  ])('opens a file with %s, once, and it stays selected', async (_how, open) => {
    await show()
    await open()
    expect(asked()).toEqual([[20, 13, 'open']])
    expect(chosen()).toEqual(['notes.txt'])
    expect(message()).toBeNull()
  })

  it('opens a folder as a folder, and a link once it has shown to lead to a file', async () => {
    await show()
    for (const open of [() => doubleClick(row('photos.png')), async () => { await click(row('photos.png')); await press('o', cmd) }]) {
      api.folder.mockClear()
      await open()
      expect(api.folder).toHaveBeenCalledExactlyOnceWith('sftp-1', 'server', { typed: '', up: false, item: 1, folder: 20 })
    }
    expect(asked()).toEqual([])
    await doubleClick(row('latest'))
    expect(asked()).toEqual([[20, 2, 'open']])
  })

  it('does nothing for several, for a held key, in this Mac’s pane and without a link', async () => {
    await show()
    await click(row('cat.png'))
    await press('o', { ...cmd, repeat: true })
    await click(row('notes.txt'), cmd)
    for (const [key, mods] of [['o', cmd], ['ArrowDown', cmd], [' ', {}]] as const) expect(await press(key, mods)).toBe(true)

    await doubleClick(row('cat.png', 'mac'))
    for (const [key, mods] of [['o', cmd], ['ArrowDown', cmd], [' ', {}]] as const) expect(await press(key, mods)).toBe(true)

    await click(row('cat.png'))
    await show({ link: 'lost' })
    await doubleClick(row('cat.png'))
    list().focus()
    for (const [key, mods] of [['o', cmd], [' ', {}]] as const) expect(await press(key, mods)).toBe(true)
    expect(asked()).toEqual([])
  })

  it('is first in the menu of one item, and in no other', async () => {
    await show()
    const first = async (el: Element) => {
      const [open] = await menuOf(el)
      const is = [label(open), open.querySelector('.desktop-menu__hint')?.textContent]
      await press('Escape')
      return is
    }
    for (const name of ['photos.png', 'latest', 'pipe', 'cat.png', 'drawing.svg', 'notes.txt']) expect(await first(row(name))).toEqual(['Open', '⌘O'])
    for (const [name, has] of [['notes.txt', false], ['drawing.svg', false], ['cat.png', false], ['README.md', true]] as const) {
      expect([name, (await menuOf(row(name))).map(label).includes('Edit')]).toEqual([name, has]) // only what Open shows as something else
      await press('Escape')
    }
    expect(await first(row('cat.png', 'mac'))).toEqual(['Upload', undefined])
    await click(row('cat.png'))
    await click(row('notes.txt'), cmd)
    expect(await first(row('notes.txt'))).toEqual(['Download 2 Items', undefined])
    expect((await menuOf(pane().querySelector('.sftp-list__rows')!)).map(label)).not.toContain('Open')
  })
})

describe('FilePane: Space', () => {
  it('opens what is named as a picture, a PDF or Markdown, and nothing else', async () => {
    await show()
    for (const { id, name } of ITEMS) {
      await click(row(name))
      expect([name, await press(' ')]).toEqual([name, true]) // it never scrolls
      expect([name, asked()]).toEqual([name, [4, 5, 6, 7, 8, 9, 10, 11, 15].includes(id) ? [[20, id, 'open']] : []])
    }
    await click(row('cat.png'))
    for (const mods of [{ repeat: true }, { shiftKey: true }, { altKey: true }]) expect(await press(' ', mods)).toBe(true)
    expect(asked()).toEqual([])
  })

  it('is a letter in a name that is being typed', async () => {
    vi.useFakeTimers()
    ITEMS.push(item(16, 'cat 2.png'))
    try {
      await show()
      await click(row('notes.txt'))
      for (const key of ['c', 'a', 't', ' ']) expect(await press(key)).toBe(true)
      expect(chosen()).toEqual(['cat 2.png'])
      expect(asked()).toEqual([])
      vi.advanceTimersByTime(1000)
      await press(' ')
      expect(asked()).toEqual([[20, 16, 'open']])
    } finally {
      ITEMS.pop()
    }
  })
})

describe('FilePane: why a file didn’t open', () => {
  const no = (code: string, more: Partial<SFTPFileProblem> = {}): SFTPFileProblem => ({ code, reason: '', name: 'notes.txt', size: 0, ...more })

  it.each<[SFTPFileProblem, string]>([
    [no('failed', { reason: "you don't have permission" }), "Couldn't open “notes.txt”: you don't have permission."],
    [no('failed', { name: '', reason: "Portty's window isn't protected. Restart Portty" }), "Couldn't open “notes.txt”: Portty's window isn't protected. Restart Portty."],
    [no('failed', { reason: "its size in pixels can't be read" }), "Couldn't open “notes.txt”: its size in pixels can't be read."],
    [no('too_large', { size: 21_300_000 }), '“notes.txt” is 21.3 MB. Portty opens files up to 20 MB. Download it instead.'],
    [no('text_too_large', { size: 512_345 }), "“notes.txt” is 512 KB, too large for Portty's editor."],
    [no('text_too_large', { size: 1 }), "“notes.txt” is 1 byte, too large for Portty's editor."],
    [no('not_utf8'), "“notes.txt” isn't UTF-8 text, so Portty's editor could damage it."],
    [no('mixed_lines'), "“notes.txt” mixes kinds of line endings, and Portty's editor would change them."],
    [no('long_line'), "“notes.txt” has a line too long for Portty's editor."],
    [no('not_viewable'), "“notes.txt” isn't a picture, PDF or text file. Download it to open it on this Mac."],
    [no('too_many_pixels'), '“notes.txt” has too many pixels to preview. Download it instead.'],
    [no('not_a_file'), "“notes.txt” isn't a regular file, so Portty can't open it."],
  ])('says it for %o', async (problem, text) => {
    openFile.mockResolvedValue(problem)
    await show()
    await doubleClick(row('notes.txt'))
    expect(message()).toBe(text)
    expect(chosen()).toEqual(['notes.txt'])
    expect(box.querySelector('.banner--warning')!.getAttribute('role')).toBe('status')
  })

  it('says why for a pipe, too, and takes a name for text', async () => {
    const name = '<img src=x onerror=alert(1)>'
    openFile.mockResolvedValue(no('not_a_file', { name }))
    await show()
    await doubleClick(row('pipe'))
    expect(asked()).toEqual([[20, 3, 'open']])
    expect(message()).toBe(`“${name}” isn't a regular file, so Portty can't open it.`)
    expect(box.querySelector('img')).toBeNull()
  })

  it('says nothing when it was stopped, and takes the message back with the next opening', async () => {
    openFile.mockResolvedValue(no('not_utf8'))
    await show()
    await doubleClick(row('notes.txt'))
    expect(message()).not.toBeNull()
    let answer!: (p: SFTPFileProblem | null) => void
    openFile.mockReturnValue(new Promise((r) => { answer = r }))
    await doubleClick(row('cat.png'))
    expect(message()).toBeNull()
    await act(async () => { answer(no('cancelled')) })
    expect(message()).toBeNull()
  })

  it.each(['before', 'after'])('says it %s the news that the link is lost', async (when) => {
    const text = "Couldn't open “cat.png”: the connection was lost."
    let answer!: (p: SFTPFileProblem) => void
    openFile.mockReturnValue(new Promise((r) => { answer = r }))
    const answered = () => act(async () => { answer(no('failed', { name: 'cat.png', reason: 'the connection was lost' })) })
    await show()
    await doubleClick(row('cat.png'))
    if (when === 'before') await answered()
    await show({ link: 'lost' })
    if (when === 'after') await answered()
    expect(message()).toBe(text)
  })

  it('says it when the app doesn’t answer at all', async () => {
    openFile.mockRejectedValue(new Error('no answer'))
    await show()
    await doubleClick(row('cat.png'))
    expect(message()).toBe("Couldn't open “cat.png”: no answer.")
  })
})

describe('FilePane: Open in the Mac’s editor', () => {
  // By name alone, as far as that tells: what a file is, only its content says.
  const HAS = ['latest', 'README.md', 'more.markdown', 'drawing.svg', 'notes.txt', 'png']

  it('is in the menu of what can be text, with its key, after Open and Edit', async () => {
    await show()
    for (const { name } of ITEMS) {
      const menu = await menuOf(row(name))
      const at = menu.findIndex((i) => label(i).startsWith('Open in'))
      expect([name, at >= 0]).toEqual([name, HAS.includes(name)])
      if (at >= 0) {
        expect([label(menu[at]), menu[at].querySelector('.desktop-menu__hint')!.textContent]).toEqual(['Open in TextEdit', '⌘E'])
        expect(menu.slice(0, at).map(label)).toEqual(/\.(md|markdown)$/.test(name) ? ['Open', 'Edit'] : ['Open'])
      }
      await press('Escape')
    }
    for (const name of ['notes.txt', 'photos.png']) {
      expect((await menuOf(row(name, 'mac'))).map(label).filter((l) => l.startsWith('Open in'))).toEqual([])
      await press('Escape')
    }
    await click(row('README.md'))
    await click(row('notes.txt'), cmd)
    expect((await menuOf(row('notes.txt'))).map(label).filter((l) => l.startsWith('Open in'))).toEqual([])
  })

  it('opens with the menu and with ⌘E, once, and tells of no app by its general name', async () => {
    await show({}, '')
    await click((await menuOf(row('notes.txt'))).find((i) => label(i) === 'Open in Mac Editor')!)
    expect(asked()).toEqual([[20, 13, 'app']])
    for (const { id, name } of ITEMS) {
      await click(row(name))
      expect([name, await press('e', cmd)]).toEqual([name, true])
      expect([name, asked()]).toEqual([name, HAS.includes(name) ? [[20, id, 'app']] : []])
    }
    await click(row('notes.txt'))
    await press('e', { ...cmd, repeat: true })
    await click(row('README.md'), cmd)
    await press('e', cmd)
    await click(row('notes.txt', 'mac'))
    await press('e', cmd)
    await click(row('notes.txt'))
    await show({ link: 'lost' })
    list().focus()
    await press('e', cmd)
    expect(asked()).toEqual([])
  })

  const no = (code: string, more: Partial<SFTPFileProblem> = {}): SFTPFileProblem => ({ code, reason: '', name: 'notes.txt', size: 0, ...more })
  const action = () => pane().querySelector<HTMLButtonElement>('.banner--warning .banner__action')

  it.each(['text_too_large', 'not_utf8', 'mixed_lines', 'long_line'])('is offered when Portty’s editor can’t have the file: %s', async (code) => {
    openFile.mockResolvedValueOnce(no(code))
    await show()
    await doubleClick(row('notes.txt'))
    expect(action()!.textContent).toBe('Open in TextEdit')
    await click(row('cat.png')) // it is about the file of the message
    asked()
    await click(action()!)
    expect(asked()).toEqual([[20, 13, 'app']])
    expect([message(), document.activeElement]).toEqual([null, list()])
  })

  const other = (state: string, app = 'TextEdit', missing = false) => ({ other: { id: 'e7', app, state, missing } as SFTPEdit })
  it.each<[SFTPFileProblem, string]>([
    [no('app_gone', { app: 'Nova' }), "Nova isn't on this Mac any more. Choose another app in Settings."],
    [no('no_app'), 'This Mac has no app for text files. Choose one in Settings.'],
    [no('app_failed', { app: 'Nova', reason: 'the application can’t be opened' }), "Couldn't open “notes.txt” in Nova: the application can’t be opened."],
    [no('not_text'), "“notes.txt” isn't a text file. Download it to open it on this Mac."],
    [no('would_rewrite', { app: 'TextEdit' }), 'TextEdit shows “notes.txt” as a web page and would rewrite it. Edit it in Portty, or choose another app in Settings.'],
    [no('read_only'), "The server doesn't let you change “notes.txt”. Double-click opens it for reading."],
    [no('read_only', { name: 'README.md' }), "The server doesn't let you change “README.md”. Choose Edit to read it as text."],
    [no('bad_name'), "This Mac can't use the name “notes.txt”. Rename it on the server first."],
    [no('open_here', other('edited', '')), '“notes.txt” is open in Portty with changes. Save or close it first.'],
    [no('edit_here', other('kept', '')), "“notes.txt” has an edit from Portty's editor that isn't uploaded. Upload or discard it first."],
    [no('open_there', other('open')), '“notes.txt” is open in TextEdit. Choose Stop Uploading in its row first.'],
    [no('open_there', other('opening')), 'Portty is still working on “notes.txt” for TextEdit. Try again in a moment.'],
    [no('open_there', other('uploading')), 'Portty is still working on “notes.txt” for TextEdit. Try again in a moment.'],
    [no('open_there', other('waiting')), 'Answer the question about “notes.txt” first.'],
    [no('open_there', other('failed')), "“notes.txt” has an edit from TextEdit that isn't uploaded. Upload or discard it first."],
    [no('open_there', other('failed', 'TextEdit', true)), '“notes.txt” is open in TextEdit. Choose Stop Uploading in its row first.'],
    [no('open_there', other('kept')), "“notes.txt” has an edit from TextEdit that isn't uploaded. Upload or discard it first."],
    [no('too_large', { size: 21_300_000 }), '“notes.txt” is 21.3 MB. Portty opens files up to 20 MB. Download it instead.'],
  ])('says why it didn’t for %o, and offers what has it, and never another app', async (problem, text) => {
    openFile.mockResolvedValue(problem)
    await show()
    await click(row('notes.txt'))
    await press('e', cmd)
    expect(message()).toBe(text)
    const toSettings = ['app_gone', 'no_app', 'would_rewrite'].includes(problem.code)
    expect(action()?.textContent).toBe(problem.other ? 'Show' : toSettings ? 'Settings…' : undefined)
    if (!action()) return
    await click(action()!)
    expect([showEdit.mock.calls, settings.mock.calls.length]).toEqual([problem.other ? [[problem.other]] : [], toSettings ? 1 : 0])
    expect([message(), document.activeElement]).toEqual([null, list()])
  })

  it('says what the app tells it', async () => {
    await show()
    await act(async () => { root.render(view({}, 'TextEdit', { text: 'Your version is in Downloads.' })) })
    await act(async () => { root.render(view({ link: 'lost' }, 'TextEdit', { text: 'Your version is in Downloads.' })) })
    expect(message()).toBe('Your version is in Downloads.')
    await click(pane().querySelector('.banner--warning [aria-label="Dismiss"]')!)
    await show()
    expect(message()).toBeNull()
    await act(async () => { root.render(view({}, 'TextEdit', { text: 'Your version is in Downloads.' })) }) // the same words, of another answer
    expect([message(), action()]).toEqual(['Your version is in Downloads.', null])
  })

  it('leads from there to Settings too, and keeps the name of the copy', async () => {
    await show()
    await act(async () => { root.render(view({}, '', { text: 'This Mac has no app. Your version is in Downloads.', settings: true })) })
    expect(action()!.textContent).toBe('Settings…')
    await click(action()!)
    expect([settings.mock.calls.length, message()]).toEqual([1, 'This Mac has no app. Your version is in Downloads.'])
  })
})

describe('FilePane: a file that takes its time', () => {
  const coming = (got: number, size = 12_400_000, name = 'cat.png') => ({ opening: { name, got, size } })
  const wait = (ms: number) => act(async () => { vi.advanceTimersByTime(ms) })
  beforeEach(() => { vi.useFakeTimers() })

  it('is told after 300 ms, with how far it is, in the server’s pane alone', async () => {
    await show()
    await click(row('cat.png'))
    const before = status()
    await show(coming(0))
    await wait(299)
    expect(status()).toBe(before)
    expect(cancel()).toBeNull()
    await wait(1)
    expect(status()).toBe('Opening “cat.png”, 0 bytes of 12.4 MB')
    await show(coming(3_200_000))
    expect(status()).toBe('Opening “cat.png”, 3.2 MB of 12.4 MB')
    expect(status('mac')).toBe('15 items')
    await show(coming(5_000, 0))
    expect(status()).toBe('Opening “cat.png”') // the server doesn't say its size
    await show()
    expect(status()).toBe(before)
    await show(coming(0, 10, 'notes.txt'))
    expect(status()).toBe(before)
  })

  it('takes its name for text', async () => {
    const name = '<img src=x>'
    await show(coming(1, 2, name))
    await wait(300)
    expect(status()).toBe(`Opening “${name}”, 1 byte of 2 bytes`)
    expect(box.querySelector('img')).toBeNull()
  })

  it('stops with its button, and the list has the focus again', async () => {
    await show(coming(1))
    await wait(300)
    cancel()!.focus()
    await click(cancel()!)
    expect(api.stop).toHaveBeenCalledExactlyOnceWith('sftp-1')
    expect(document.activeElement).toBe(list())
  })

  it('gives the list the focus when it ends while its button has it', async () => {
    await show(coming(1))
    await wait(300)
    cancel()!.focus()
    await show()
    expect(document.activeElement).toBe(list())
  })

  it('stops with Esc from the start; without one Esc lets go of a folder, as before', async () => {
    await show(coming(1))
    await click(row('cat.png'))
    expect(await press('Escape')).toBe(true)
    expect(api.stop).toHaveBeenCalledExactlyOnceWith('sftp-1')

    await show()
    api.folder.mockReturnValueOnce(new Promise(() => {}))
    await doubleClick(row('photos.png'))
    await wait(300)
    expect(status()).toBe('Loading…')
    await press('Escape')
    expect(status()).not.toBe('Loading…')
    expect(api.stop).toHaveBeenCalledTimes(1)
  })
})
