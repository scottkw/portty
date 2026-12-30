// Portty 30-06 (SFTP-03, SFTP-06): dragging between and within the panes, and files from Finder
// (30-UI-SPEC section 4).
// jsdom has no layout: a test says what lies under the pointer, and draws the frames itself.
// Real mouse, Finder, WebKit and full screen are M-274's.

import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'

import type { SFTPFolder, SFTPItem, SFTPState, SFTPWhere } from '../../wailsjs/go/main/App'

const api = vi.hoisted(() => ({ open: vi.fn(), start: vi.fn(), move: vi.fn(), dropped: vi.fn(), on: vi.fn(), off: vi.fn() }))
vi.mock('../../wailsjs/go/main/App', () => ({
  OpenSFTPFolder: api.open, StartSFTPTransfers: api.start, MoveSFTPItems: api.move, SFTPLinkTargets: async () => ({}), SFTPTransfers: async () => [],
  UploadDroppedFiles: api.dropped,
}))
vi.mock('../../wailsjs/wailsjs/runtime/runtime', () => ({ OnFileDrop: api.on, OnFileDropOff: api.off }))
import { SftpTab } from '../SftpTab'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

const item = (id: number, name: string, kind = 'file'): SFTPItem => ({ id, name, kind, exact: true, size: 4000, time: 1_700_000_000, mode: 0o644 })
const folder = (id: number, path: string, up: string, items: SFTPItem[]): SFTPFolder =>
  ({ id, path, name: path.split('/').pop()!, up, items, more: false, unusable: 0, select: 0, missing: '' })
const MAC = folder(100, '~/Sites', 'me', [item(1, 'old', 'folder'), item(2, 'photos', 'folder'), item(3, 'a.txt'), item(4, 'b.txt'), item(5, 'current', 'link')])
const WWW = folder(200, '/var/www', 'var', [item(1, 'logs', 'folder'), item(2, 'index.html'), item(3, 'shop', 'folder')])
const NOTHING = { code: '', reason: '', name: '' }
const UP: SFTPState = { tab: 'sftp-1', link: 'up', error: '', said: '', reason: '', server: 'www@shop', port: 0, notice: '', question: null, transfers: { rows: 0, done: 0, failed: 0, retry: 0, stopped: 0, unfinished: 0, bytes: 0, size: 0, speed: 0 }, conflict: null, count: null, opening: null, macGot: 0, serverGot: 0 }

let root: Root
let box: HTMLDivElement
let shows: Record<string, SFTPFolder>
/** What lies under the pointer, wherever that is. */
let under: Element | null
let waiting: Map<number, FrameRequestCallback>
const captured = vi.fn()
let lastX = 300

beforeEach(() => {
  shows = { mac: MAC, server: WWW }
  under = null
  waiting = new Map()
  let last = 0
  vi.spyOn(window, 'requestAnimationFrame').mockImplementation((f) => { waiting.set(++last, f); return last })
  vi.spyOn(window, 'cancelAnimationFrame').mockImplementation((id) => { waiting.delete(id) })
  document.elementFromPoint = () => under
  captured.mockReset()
  Element.prototype.setPointerCapture = function (this: Element, id: number) { captured(this, id) }
  api.open.mockReset().mockImplementation(async (_tab: string, side: string, _where: SFTPWhere) => ({ folder: shows[side], problem: NOTHING }))
  api.start.mockReset().mockResolvedValue(NOTHING)
  api.dropped.mockReset().mockResolvedValue(NOTHING)
  api.on.mockReset()
  api.off.mockReset()
  api.move.mockReset().mockResolvedValue({ problem: NOTHING, select: 0, failed: 0 })
  box = document.createElement('div')
  document.body.appendChild(box)
  root = createRoot(box)
})
afterEach(async () => {
  await act(async () => { root.unmount() })
  box.remove()
  vi.restoreAllMocks()
})

const settle = async () => { for (let i = 0; i < 4; i++) await act(async () => { await Promise.resolve() }) }
async function show(state: Partial<SFTPState> = {}, active = true) {
  await act(async () => { root.render(<SftpTab tab="sftp-1" server="www@shop" state={{ ...UP, ...state }} active={active} onDetails={() => {}} edits={[]} onShowEdits={() => {}} onOpenFile={async () => null} onAsk={() => {}} asks />) })
  await settle()
}
const pane = (side: 'mac' | 'server') => box.querySelectorAll<HTMLElement>('.sftp-pane')[side === 'mac' ? 0 : 1]
const list = (side: 'mac' | 'server') => pane(side).querySelector<HTMLElement>('[role="listbox"]')!
const row = (side: 'mac' | 'server', name: string) => Array.from(pane(side).querySelectorAll<HTMLElement>('[role="option"]'))
  .find((r) => r.querySelector('.sftp-row__name')!.textContent === name)!
const up = (side: 'mac' | 'server') => pane(side).querySelector<HTMLElement>('button[aria-label="Enclosing Folder"]')!
const selected = (side: 'mac' | 'server') => Array.from(pane(side).querySelectorAll('[aria-selected="true"] .sftp-row__name'), (n) => n.textContent)
const label = () => { const l = box.querySelector('.sftp-drag'); return l && Array.from(l.children, (c) => c.textContent) }
/** What has the ring: a row's name, "list" or "up", with its pane. */
const ring = () => Array.from(box.querySelectorAll<HTMLElement>('.sftp-drop'), (el) => {
  const side = pane('mac').contains(el) ? 'mac' : 'server'
  return `${side} ${el.querySelector('.sftp-row__name') && !el.querySelector('[role="listbox"]') ? el.querySelector('.sftp-row__name')!.textContent : el.tagName === 'BUTTON' ? 'up' : 'list'}`
})
const none = () => { expect(label()).toBeNull(); expect(ring()).toEqual([]) }

/** A pointer event over el, which goes to the list once that has the pointer. */
async function point(type: string, el: Element | null, x: number, y: number, more: PointerEventInit = {}): Promise<Event> {
  under = el
  const to = type === 'pointerdown' ? el! : captured.mock.calls.length ? captured.mock.calls[0][0] as Element : el ?? document.body
  const e = new PointerEvent(type, { clientX: x, clientY: y, pointerId: 7, buttons: type === 'pointerup' ? 0 : 1, bubbles: true, cancelable: true, ...more })
  await act(async () => { to.dispatchEvent(e) })
  await settle()
  return e
}
/** Presses el and moves the pointer 10px to the right. */
async function pick(el: Element) {
  await point('pointerdown', el, 50, 50)
  await point('pointermove', el, 60, 50)
}
/** Moves the pointer onto el: to a new place each time, unless a test names one. */
const over = (el: Element | null, x = ++lastX, y = 300) => point('pointermove', el, x, y)
/** Lets go there, or where the last move without a place ended. */
const letGo = (el: Element | null, x = lastX, y = 300) => point('pointerup', el, x, y)
async function frames(n = 1) {
  for (let i = 0; i < n; i++) {
    const now = [...waiting.values()]
    waiting.clear()
    await act(async () => { now.forEach((f) => f(0)) })
  }
  await settle()
}
async function key(k: string): Promise<boolean> {
  const e = new KeyboardEvent('keydown', { key: k, bubbles: true, cancelable: true })
  await act(async () => { (document.activeElement ?? document.body).dispatchEvent(e) })
  await settle()
  return e.defaultPrevented
}
async function click(el: Element, more: MouseEventInit = {}) {
  await act(async () => { el.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, detail: 1, ...more })) })
  await settle()
}
const calls = () => [...api.start.mock.calls, ...api.move.mock.calls]

describe('SftpTab: a drag begins', () => {
  it('after 4px and not before', async () => {
    await show()
    await point('pointerdown', row('mac', 'a.txt'), 50, 50)
    await point('pointermove', row('mac', 'a.txt'), 53, 52)
    none()
    expect(captured).not.toHaveBeenCalled()
    expect(selected('mac')).toEqual([])
    await point('pointermove', row('mac', 'a.txt'), 54, 50)
    expect(label()).toEqual(['a.txt'])
    expect(captured.mock.calls).toEqual([[list('mac'), 7]])
  })

  it('with the row it began on, which is selected first', async () => {
    await show()
    await click(row('mac', 'b.txt'))
    await pick(row('mac', 'a.txt'))
    expect(selected('mac')).toEqual(['a.txt'])
    expect(label()).toEqual(['a.txt'])
  })

  it('with all that is selected, from one of them', async () => {
    await show()
    await click(row('mac', 'photos'))
    await click(row('mac', 'b.txt'), { metaKey: true })
    await pick(row('mac', 'photos'))
    expect(selected('mac')).toEqual(['photos', 'b.txt'])
    expect(label()).toEqual(['2 items'])
  })

  it('only with the plain left button, and never from the field of a name', async () => {
    await show()
    for (const more of [{ button: 2, buttons: 2 }, { metaKey: true }, { shiftKey: true }, { ctrlKey: true }]) {
      await point('pointerdown', row('mac', 'a.txt'), 50, 50, more)
      await point('pointermove', row('mac', 'a.txt'), 90, 50, more)
      await point('pointerup', row('mac', 'a.txt'), 90, 50)
      none()
    }
    await click(row('mac', 'a.txt'))
    await key('Enter')
    const field = pane('mac').querySelector('.sftp-row__field')!
    await pick(field)
    none()
  })

  it('from no list that takes nothing', async () => {
    await show()
    await show({ link: 'lost' })
    await pick(row('server', 'logs'))
    none()
  })

  it('and clicks go on selecting', async () => {
    await show()
    await point('pointerdown', row('mac', 'a.txt'), 50, 50)
    await point('pointermove', row('mac', 'a.txt'), 51, 50)
    await letGo(row('mac', 'a.txt'), 51, 50)
    await click(row('mac', 'a.txt'))
    expect(selected('mac')).toEqual(['a.txt'])
    await click(row('mac', 'b.txt'), { metaKey: true })
    expect(selected('mac')).toEqual(['a.txt', 'b.txt'])
    await click(row('mac', 'photos'), { shiftKey: true })
    expect(selected('mac')).toEqual(['photos', 'a.txt', 'b.txt'])
    expect(calls()).toEqual([])
  })
})

describe('SftpTab: a drag says what it will do, and does that', () => {
  it('uploads into the folder shown, and into a folder', async () => {
    await show()
    await pick(row('mac', 'a.txt'))
    await over(list('server'))
    expect(label()).toEqual(['a.txt', 'Upload to “www”'])
    expect(ring()).toEqual(['server list'])
    await over(row('server', 'index.html'))
    expect(ring()).toEqual(['server list'])
    await over(row('server', 'shop'))
    expect(label()).toEqual(['a.txt', 'Upload to “shop”'])
    expect(ring()).toEqual(['server shop'])
    await letGo(row('server', 'shop'))
    expect(api.start.mock.calls).toEqual([['sftp-1', 'mac', 100, [3], { folder: 200, item: 3 }]])
    expect(api.move).not.toHaveBeenCalled()
    none()
  })

  it('downloads several items into the folder shown', async () => {
    await show()
    await click(row('server', 'index.html'))
    await click(row('server', 'logs'), { metaKey: true })
    await pick(row('server', 'index.html'))
    await over(row('mac', 'a.txt'))
    expect(label()).toEqual(['2 items', 'Download to “Sites”'])
    expect(ring()).toEqual(['mac list'])
    await letGo(row('mac', 'a.txt'))
    expect(api.start.mock.calls).toEqual([['sftp-1', 'server', 200, [1, 2], { folder: 100, item: 0 }]])
  })

  it('moves into a folder of the same pane, and to the enclosing one', async () => {
    await show()
    await pick(row('mac', 'a.txt'))
    await over(row('mac', 'old'))
    expect(label()).toEqual(['a.txt', 'Move to “old”'])
    expect(ring()).toEqual(['mac old'])
    await letGo(row('mac', 'old'))
    expect(api.move.mock.calls).toEqual([['sftp-1', 'mac', 100, [3], { folder: 100, item: 1 }]])
    captured.mockReset()
    await pick(row('server', 'shop'))
    await over(up('server'))
    expect(label()).toEqual(['shop', 'Move to “var”'])
    expect(ring()).toEqual(['server up'])
    await letGo(up('server'))
    expect(api.move.mock.calls[1]).toEqual(['sftp-1', 'server', 200, [3], { folder: 200, item: 0, up: true }])
    expect(api.start).not.toHaveBeenCalled()
  })

  it('says in the pane why a move or a copy didn’t work', async () => {
    api.move.mockResolvedValue({ problem: { code: 'into_itself', reason: '', name: '' }, select: 0, failed: 1 })
    await show()
    await pick(row('mac', 'photos'))
    await over(row('mac', 'old'))
    await letGo(row('mac', 'old'))
    expect(pane('mac').querySelector('.banner__message')!.textContent).toBe("A folder can't be moved into itself.")
    captured.mockReset()
    api.start.mockResolvedValue({ code: 'failed', reason: "it's no longer there", name: '' })
    await pick(row('server', 'shop'))
    await over(list('mac'))
    await letGo(list('mac'))
    expect(pane('server').querySelector('.banner__message')!.textContent).toBe("Couldn't start the download: it's no longer there.")
  })

  it('does nothing anywhere else, and says nothing', async () => {
    await show()
    for (const el of [list('mac'), row('mac', 'b.txt'), row('mac', 'a.txt'), up('mac').parentElement, document.body, null]) {
      captured.mockReset()
      await pick(row('mac', 'a.txt'))
      await over(list('server'))
      await over(el)
      expect(label()).toEqual(['a.txt'])
      expect(ring()).toEqual([])
      await letGo(el)
      none()
    }
    expect(calls()).toEqual([])
    expect(box.querySelector('.banner--warning')).toBeNull()
  })

  it('takes only a link nowhere but within its pane', async () => {
    await show()
    await pick(row('mac', 'current'))
    await over(list('server'))
    expect(ring()).toEqual([])
    await over(row('mac', 'old'))
    expect(ring()).toEqual(['mac old'])
  })

  it('takes nothing to a server that isn’t connected', async () => {
    await show({ link: 'connecting' })
    await pick(row('mac', 'a.txt'))
    await over(pane('server'))
    expect(ring()).toEqual([])
    await letGo(pane('server'))
    expect(calls()).toEqual([])
  })
})

describe('SftpTab: what ends a drag', () => {
  const dragOver = async () => {
    await show()
    await pick(row('mac', 'a.txt'))
    await over(row('server', 'shop'))
    expect(ring()).toEqual(['server shop'])
  }
  const nothing = async () => {
    none()
    await letGo(row('server', 'shop'))
    await frames(3)
    expect(calls()).toEqual([])
    none()
  }

  it('Esc, which reaches nothing else', async () => {
    await dragOver()
    const heard = vi.fn()
    box.addEventListener('keydown', heard)
    expect(await key('Escape')).toBe(true)
    expect(heard).not.toHaveBeenCalled()
    await nothing()
  })
  it.each(['pointercancel', 'lostpointercapture'])('%s', async (type) => {
    await dragOver()
    await point(type, row('server', 'shop'), 300, 300)
    await nothing()
  })
  it('another app in front', async () => {
    await dragOver()
    await act(async () => { window.dispatchEvent(new Event('blur')) })
    await nothing()
  })
  it('a lost link', async () => {
    await dragOver()
    await show({ link: 'lost' })
    await nothing()
  })
  it('another tab in front', async () => {
    await dragOver()
    await show({}, false)
    await nothing()
  })
  it('a button that is up without a word', async () => {
    await dragOver()
    await point('pointermove', row('server', 'shop'), ++lastX, 300, { buttons: 0 })
    await nothing()
  })
  it('another folder in the pane it came from', async () => {
    await dragOver()
    shows.mac = folder(101, '~/Other', 'me', [item(9, 'x')])
    await show({ macGot: 1 })
    await frames()
    await nothing()
  })

  it('and the click that follows it does nothing, nor opens anything; the next one does', async () => {
    await show()
    await pick(row('mac', 'photos'))
    await letGo(row('mac', 'photos'), 60, 50)
    const reads = api.open.mock.calls.length
    await click(list('mac'))
    expect(selected('mac')).toEqual(['photos'])
    expect(api.open.mock.calls).toHaveLength(reads)
    await point('pointerdown', list('mac'), 50, 400)
    await letGo(list('mac'), 50, 400)
    await click(list('mac'))
    expect(selected('mac')).toEqual([])
  })

  it('no text is selected while it runs', async () => {
    await show()
    const select = () => { const e = new Event('selectstart', { bubbles: true, cancelable: true }); document.body.dispatchEvent(e); return e.defaultPrevented }
    expect(select()).toBe(false)
    await pick(row('mac', 'a.txt'))
    expect(select()).toBe(true)
    await letGo(null)
    expect(select()).toBe(false)
  })
})

describe('SftpTab: a target that changes under a pointer that stays', () => {
  /** The server's folder is read again and shows this. */
  let reads = 0
  const reread = async (f: SFTPFolder) => {
    shows.server = f
    await show({ serverGot: ++reads })
  }

  it('is no target until the pointer moves', async () => {
    await show()
    await pick(row('mac', 'a.txt'))
    await over(row('server', 'shop'))
    under = row('server', 'logs') // the rows moved
    await frames()
    expect(ring()).toEqual([])
    expect(label()).toEqual(['a.txt'])
    await frames(5)
    expect(ring()).toEqual([])
    await over(row('server', 'logs'))
    expect(ring()).toEqual(['server logs'])
  })

  it('takes no drop in the moment before the ring goes', async () => {
    await show()
    await pick(row('mac', 'a.txt'))
    await over(row('server', 'shop'))
    await letGo(row('server', 'logs'))
    expect(calls()).toEqual([])
    captured.mockReset()
    await pick(row('mac', 'a.txt'))
    await over(row('server', 'shop'))
    await letGo(row('server', 'logs'), lastX + 5, 340) // further than the last move
    expect(calls()).toEqual([])
    none()
  })

  it('goes with another folder in the pane', async () => {
    await show()
    await pick(row('mac', 'a.txt'))
    await over(list('server'))
    await reread(folder(201, '/srv', '/', [item(9, 'x', 'folder')]))
    await frames()
    expect(ring()).toEqual([])
    await letGo(list('server'))
    expect(calls()).toEqual([])
  })

  it('goes with an item that is gone, and stays with one that is still there', async () => {
    await show()
    await pick(row('mac', 'a.txt'))
    await over(row('server', 'shop'))
    await reread({ ...WWW, items: [...WWW.items, item(4, 'new')] })
    under = row('server', 'shop')
    await frames()
    expect(ring()).toEqual(['server shop'])
    await reread({ ...WWW, items: [WWW.items[1]] })
    under = list('server')
    await frames()
    expect(ring()).toEqual([])
    await letGo(list('server'))
    expect(calls()).toEqual([])
  })

  it('goes under a dialog, and is asked for anew when that closes', async () => {
    await show()
    await pick(row('mac', 'a.txt'))
    await over(row('server', 'shop'))
    const dialog = document.createElement('div')
    dialog.setAttribute('aria-modal', 'true')
    document.body.appendChild(dialog)
    await frames()
    expect(ring()).toEqual([])
    dialog.remove()
    await frames()
    expect(ring()).toEqual([])
    await letGo(row('server', 'shop'))
    expect(calls()).toEqual([])
  })
})

describe('SftpTab: a list scrolls under a drag', () => {
  /** The server's list lies from 100 to 500 and holds 1,000px. */
  const tall = (side: 'mac' | 'server') => {
    const el = list(side)
    el.getBoundingClientRect = () => ({ top: 100, bottom: 500, left: 0, right: 400, width: 400, height: 400, x: 0, y: 100, toJSON: () => '' })
    Object.defineProperty(el, 'clientHeight', { value: 400, configurable: true })
    Object.defineProperty(el, 'scrollHeight', { value: 1000, configurable: true })
    let top = 0
    Object.defineProperty(el, 'scrollTop', { get: () => top, set: (v: number) => { top = Math.max(0, Math.min(600, v)) }, configurable: true })
    return el
  }

  it('within 28px of its edges, faster the closer it is, and no further', async () => {
    await show()
    const el = tall('server')
    await pick(row('mac', 'a.txt'))
    await over(el, 300, 471)
    await frames(3)
    expect(el.scrollTop).toBe(0)
    await over(el, 300, 474)
    await frames()
    const slow = el.scrollTop
    expect(slow).toBeGreaterThan(0)
    await over(el, 300, 498)
    await frames()
    expect(el.scrollTop - slow).toBeGreaterThan(slow)
    await frames(100)
    expect(el.scrollTop).toBe(600)
    await over(el, 300, 101)
    await frames(100)
    expect(el.scrollTop).toBe(0)
    await over(document.body, 300, 499) // below it, or beside it
    await frames(3)
    expect(el.scrollTop).toBe(0)
  })

  it('also in the pane it began in, and stops with the drag', async () => {
    await show()
    const el = tall('mac')
    await pick(row('mac', 'a.txt'))
    await over(el, 50, 495)
    await frames(2)
    const at = el.scrollTop
    expect(at).toBeGreaterThan(0)
    await key('Escape')
    await frames(5)
    expect(el.scrollTop).toBe(at)
  })

  it('and no row that runs by is a target, only the folder shown', async () => {
    await show()
    tall('server')
    tall('mac')
    await pick(row('mac', 'a.txt'))
    await over(row('server', 'shop'), 300, 490)
    expect(ring()).toEqual(['server list'])
    await frames()
    under = row('server', 'logs')
    await frames()
    expect(ring()).toEqual(['server list'])
    await over(row('mac', 'old'), 50, 490)
    expect(ring()).toEqual([])
    await over(row('server', 'shop'), 300, 490)
    await letGo(row('server', 'shop'), 300, 490)
    expect(api.start.mock.calls).toEqual([['sftp-1', 'mac', 100, [3], { folder: 200, item: 0 }]])
  })

  it('keeps the dragged items when their rows are no longer drawn', async () => {
    shows.mac = { ...MAC, items: [...MAC.items, ...Array.from({ length: 500 }, (_, i) => item(1000 + i, `z${i}`))] }
    await show()
    await pick(row('mac', 'a.txt'))
    const el = list('mac')
    await act(async () => {
      Object.defineProperty(el, 'clientHeight', { value: 280, configurable: true })
      el.scrollTop = 9000
      el.dispatchEvent(new Event('scroll'))
    })
    await over(list('server'))
    await letGo(list('server'))
    expect(api.start.mock.calls).toEqual([['sftp-1', 'mac', 100, [3], { folder: 200, item: 0 }]])
  })
})

describe('SftpTab: files dropped from Finder', () => {
  const FILES = ['/Users/me/Desktop/a.txt', '/Users/me/Desktop/photos']
  const status = (side: 'mac' | 'server' = 'server') => pane(side).querySelector('.sftp-status')!.textContent
  const message = () => pane('server').querySelector('.banner__message')?.textContent
  /** A drag event of the page. Its default is always prevented, and nobody else hears of it. */
  async function finder(type: string, el: Element | null, x: number, types = ['Files']): Promise<string> {
    under = el
    const heard = vi.fn()
    window.addEventListener(type, heard)
    const e = Object.assign(new MouseEvent(type, { clientX: x, clientY: 300, bubbles: true, cancelable: true }), { dataTransfer: { types, dropEffect: 'uninitialized' } })
    await act(async () => { (el ?? document.body).dispatchEvent(e) })
    await settle()
    window.removeEventListener(type, heard)
    expect(heard).not.toHaveBeenCalled()
    if (type !== 'dragleave') expect(e.defaultPrevented).toBe(true)
    return e.dataTransfer.dropEffect
  }
  const hover = (el: Element | null, x = ++lastX) => finder('dragover', el, x)
  /** What Wails tells the page of a drop. */
  async function wails(paths = FILES, x = lastX) {
    await act(async () => { (api.on.mock.lastCall![0] as (x: number, y: number, paths: string[]) => void)(x, 300, paths) })
    await settle()
  }
  /** Lets go of the files: Wails and the page tell of it, one before the other. */
  const ORDERS = {
    'Wails first': async (el: Element | null, paths = FILES) => { under = el; await wails(paths); await finder('drop', el, lastX) },
    'the page first': async (el: Element | null, paths = FILES) => { await finder('drop', el, lastX); none(); await wails(paths) },
  }
  const drop = ORDERS['Wails first']

  describe.each(Object.entries(ORDERS))('%s', (_order, letGoOf) => {
    it('uploads into the folder shown, and into a folder', async () => {
      await show()
      expect(await hover(list('server'))).toBe('copy')
      expect(ring()).toEqual(['server list'])
      expect(status()).toBe('Upload to “www”')
      expect(label()).toBeNull()
      await letGoOf(list('server'))
      none()
      expect(status()).toBe('3 items')
      await hover(row('server', 'index.html'))
      expect(ring()).toEqual(['server list'])
      await hover(row('server', 'shop'))
      expect(ring()).toEqual(['server shop'])
      expect(status()).toBe('Upload to “shop”')
      await letGoOf(row('server', 'shop'))
      expect(api.dropped.mock.calls).toEqual([['sftp-1', FILES, { folder: 200, item: 0 }], ['sftp-1', FILES, { folder: 200, item: 3 }]])
      expect(calls()).toEqual([])
      none()
    })

    it('does nothing in any other place', async () => {
      await show({ transfers: { ...UP.transfers, rows: 1 } })
      const places = [list('mac'), row('mac', 'old'), up('mac'), box.querySelector('.sftp-transfers')!, document.body, null]
      expect(places[3]).toBeTruthy()
      for (const el of places) {
        await hover(list('server'))
        expect(await hover(el)).toBe('none')
        expect(ring()).toEqual([])
        expect([status('mac'), status()]).toEqual(['5 items', '3 items'])
        await letGoOf(el)
      }
      expect(api.dropped).not.toHaveBeenCalled()
      expect(message()).toBeUndefined()
    })

    it('takes only the target that had the ring', async () => {
      await show()
      await hover(row('server', 'shop'))
      await letGoOf(row('server', 'logs')) // the rows moved in the last moment
      await hover(row('server', 'shop'))
      under = row('server', 'logs')
      await frames()
      expect(ring()).toEqual([])
      expect(await hover(row('server', 'logs'), lastX)).toBe('none')
      await letGoOf(row('server', 'logs'))
      await hover(list('server'))
      shows.server = folder(201, '/srv', '/', [])
      await show({ serverGot: 1 })
      await letGoOf(list('server'))
      expect(api.dropped).not.toHaveBeenCalled()
      none()
    })

    it('takes a drop once, and none without a drag', async () => {
      await show()
      await wails()
      await hover(list('server'))
      await letGoOf(list('server'))
      await wails()
      expect(api.dropped).toHaveBeenCalledTimes(1)
    })

    it('ignores a drop of no file', async () => {
      await show()
      await hover(list('server'))
      await letGoOf(list('server'), [''])
      expect(api.dropped).not.toHaveBeenCalled()
    })
  })

  it('does nothing without a server, under a dialog, and once the link is lost', async () => {
    await show({ link: 'connecting' })
    expect(await hover(pane('server'))).toBe('none')
    await drop(pane('server'))
    await show()
    const dialog = document.createElement('div')
    dialog.setAttribute('aria-modal', 'true')
    document.body.appendChild(dialog)
    expect(await hover(list('server'))).toBe('none')
    await drop(list('server'))
    dialog.remove()
    await hover(list('server'))
    expect(ring()).toEqual(['server list'])
    await show({ link: 'lost' })
    await frames()
    none()
    await drop(list('server'))
    expect(api.dropped).not.toHaveBeenCalled()
  })

  it('leaves no ring when the drag leaves the window, ends, or the tab goes', async () => {
    await show()
    await hover(list('server'))
    await finder('dragleave', list('server'), lastX)
    none()
    expect(status()).toBe('3 items')
    await frames(3)
    none()
    await wails()
    await hover(list('server'))
    await act(async () => { document.body.dispatchEvent(new PointerEvent('pointermove', { bubbles: true })) }) // no mouse moves in the page during a drag from outside
    none()
    await hover(list('server'))
    await show({}, false)
    none()
    expect(api.dropped).not.toHaveBeenCalled()
  })

  it('refuses links and text, for Wails takes a link for a file', async () => {
    await show()
    for (const types of [['text/uri-list'], ['text/plain'], ['Files', 'text/uri-list']]) {
      for (const el of [list('server'), row('server', 'shop'), pane('server').querySelector('input')!, document.body]) {
        expect(await finder('dragenter', el, ++lastX, types)).toBe('none')
        expect(await finder('dragover', el, lastX, types)).toBe('none')
        none()
        await wails()
      }
    }
    expect(api.dropped).not.toHaveBeenCalled()
  })

  it('says what it couldn’t read, and why nothing started', async () => {
    await show()
    const said = async (problem: { code: string; reason: string }) => {
      api.dropped.mockResolvedValue({ name: '', ...problem })
      await hover(list('server'))
      await drop(list('server'))
      return message()
    }
    expect(await said({ code: 'bad_drop', reason: '' })).toBe("Portty couldn't read the name of a dropped item. Upload it from the left pane instead.")
    expect(await said({ code: 'failed', reason: "it's no longer there" })).toBe("Couldn't start the upload: it's no longer there.")
    expect(await said({ code: '', reason: '' })).toBeUndefined()
    api.dropped.mockRejectedValue(new Error('gone'))
    await hover(list('server'))
    await drop(list('server'))
    expect(message()).toBe("Couldn't start the upload: gone.")
  })

  it('listens only while the tab is in front', async () => {
    await show({}, false)
    expect(api.on).not.toHaveBeenCalled()
    await show()
    expect(api.on.mock.calls).toEqual([[expect.any(Function), false]])
    await show({ link: 'lost' })
    expect(api.on).toHaveBeenCalledTimes(1)
    await show({}, false)
    expect(api.off).toHaveBeenCalledTimes(1)
    const e = new MouseEvent('dragover', { bubbles: true, cancelable: true })
    document.body.dispatchEvent(e)
    expect(e.defaultPrevented).toBe(false)
  })
})
