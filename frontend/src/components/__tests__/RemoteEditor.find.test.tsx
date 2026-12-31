// Portty 31 (FILE-04): Find in the editor. It never changes the text.

import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'

import { RemoteEditor } from '../RemoteEditor'
import { FindBar } from '../FindBar/FindBar'
import type { SFTPEdit } from '../../wailsjs/go/main/App'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

const TEXT = 'Listen 80;\nlisten 8080;\n# a comment\nLISTEN 443;\n'
const CMD = { metaKey: true }
const BACK = { ...CMD, shiftKey: true }

let root: Root
let resize: () => void
beforeEach(() => {
  vi.useFakeTimers()
  vi.stubGlobal('ResizeObserver', class { constructor(f: () => void) { resize = f } observe() {} unobserve() {} disconnect() { resize = () => {} } })
  const ok = async () => ({ code: '', reason: '', name: '' })
  ;(window as unknown as Record<string, unknown>).go = { main: { App: { DraftSFTPEdit: ok, SaveSFTPEdit: ok } } }
})
afterEach(async () => {
  await act(async () => { root.unmount() })
  document.body.replaceChildren()
  delete (window as unknown as Record<string, unknown>).go
  vi.unstubAllGlobals()
  vi.useRealTimers()
})

async function mount(text = TEXT, more: Partial<SFTPEdit> = {}) {
  const host = document.body.appendChild(document.createElement('div'))
  root = createRoot(host)
  const edit: SFTPEdit = {
    id: 'e1', key: 'k', conn: 'id:c1', tab: 'sftp-1', name: 'nginx.conf', path: '/etc/nginx.conf', server: 'shop', app: '', state: 'open', reason: '',
    unsafe: '', unreadable: '', gone: false, missing: false, readOnly: false, cut: false, size: 0, got: 0, edited: 0, saved: 0, question: null, ...more,
  }
  const show = (active: boolean) => act(async () => { root.render(<RemoteEditor edit={edit} text={text} active={active} onWord={() => {}} onKeep={() => {}} />) })
  await show(true)
  return show
}
const q = <T extends HTMLElement>(css: string) => document.querySelector<T>(css)
const area = () => q<HTMLTextAreaElement>('.editor__text')!
const field = () => q<HTMLInputElement>('.find-bar__input')!
const count = () => q('.find-bar__count')!.textContent
const mark = () => q('.editor__copy mark')
/** Where the marked match is in the text. */
const at = () => (mark() ? mark()!.previousSibling?.textContent!.length ?? 0 : -1)
const wait = (ms: number) => act(async () => { await vi.advanceTimersByTimeAsync(ms) })
async function key(on: Element, k: string, more: KeyboardEventInit = {}) {
  const e = new KeyboardEvent('keydown', { key: k, bubbles: true, cancelable: true, ...more })
  await act(async () => { on.dispatchEvent(e) })
  return e.defaultPrevented
}
const write = (el: HTMLTextAreaElement | HTMLInputElement, value: string) => act(async () => {
  Object.getOwnPropertyDescriptor(Object.getPrototypeOf(el), 'value')!.set!.call(el, value)
  el.dispatchEvent(new Event('input', { bubbles: true }))
})
async function find(query: string) {
  if (!field()) await key(area(), 'f', CMD)
  await write(field(), query)
  await wait(100)
}

describe('RemoteEditor: Find', () => {
  it('opens on ⌘F with its own name and without patterns, and again selects the field', async () => {
    await mount()
    expect(q('.editor__copy')).toBeNull()
    expect(await key(area(), 'g', CMD)).toBe(true)
    expect(await key(area(), 'Escape')).toBe(false)
    expect(q('.find-bar')).toBeNull()
    expect(await key(area(), 'f', CMD)).toBe(true)
    expect(q('[role="search"]')!.getAttribute('aria-label')).toBe('Find in nginx.conf')
    expect(document.activeElement).toBe(field())
    expect(Array.from(document.querySelectorAll('.find-bar button')).map((b) => b.getAttribute('aria-label')))
      .toEqual(['Previous match', 'Next match', 'Case sensitive', 'Close find bar'])
    await find('listen')
    area().focus()
    await key(area(), 'f', CMD)
    expect([document.activeElement, field().selectionStart, field().selectionEnd]).toEqual([field(), 0, 6])
    field().setSelectionRange(3, 3)
    await key(field(), 'f', CMD)
    expect([field().selectionStart, field().selectionEnd]).toEqual([0, 6])
  })

  it('takes keys only from its own editor', async () => {
    await mount()
    const other = document.body.appendChild(document.createElement('textarea'))
    other.focus()
    for (const [k, more] of [['f', CMD], ['g', CMD], ['s', CMD], ['z', CMD], ['Tab', {}]] as const) expect(await key(other, k, more)).toBe(false)
    expect([q('.find-bar'), document.activeElement]).toEqual([null, other])
  })

  it('counts, goes to the first match from the cursor on, and around the ends', async () => {
    await mount()
    area().setSelectionRange(5, 5)
    await key(area(), 'f', CMD)
    await write(field(), 'l')
    await write(field(), 'listen')
    await wait(99)
    expect(mark()).toBeNull()
    await wait(1)
    expect([count(), at()]).toEqual(['2 of 3', 11])
    await key(field(), 'Enter')
    expect([count(), at()]).toEqual(['3 of 3', 36])
    await key(field(), 'g', CMD)
    expect([count(), at()]).toEqual(['1 of 3', 0])
    await key(field(), 'Enter', { shiftKey: true })
    expect([count(), at()]).toEqual(['3 of 3', 36])
    await key(area(), 'G', BACK)
    await key(area(), 'g', CMD)
    await key(area(), 'g', CMD)
    expect([count(), at()]).toEqual(['1 of 3', 0])

    await act(async () => { q('[aria-label="Case sensitive"]')!.click() })
    expect([count(), at()]).toEqual(['1 of 1', 11])
    await find('nothing')
    expect([count(), mark()]).toEqual(['0 of 0', null])
    await key(field(), 'Enter')
    await write(field(), '443')
    await key(field(), 'Enter') // before it was counted: to the first
    expect([count(), at()]).toEqual(['1 of 1', 43])
    expect([document.activeElement, area().value, area().selectionStart]).toEqual([field(), TEXT, 5])
  })

  it('marks the match in a copy that is only there meanwhile, made of text', async () => {
    const evil = '<img src=x onerror=alert(1)><script>alert(1)</script>\nend'
    await mount(evil)
    await find('<script>')
    const copy = q('.editor__copy')!
    expect(copy.getAttribute('aria-hidden')).toBe('true')
    expect([copy.textContent, mark()!.textContent]).toEqual([evil + '\n', '<script>'])
    expect(copy.querySelectorAll('*')).toHaveLength(1)
    expect(document.querySelector('img, script')).toBeNull()
    await key(field(), 'Escape')
    expect([q('.editor__copy'), q('.find-bar')]).toEqual([null, null])
  })

  it('follows scrolling, a new width, and brings a match into view that is not', async () => {
    await mount()
    const on = (el: Element, what: string, n: number) => Object.defineProperty(el, what, { value: n, configurable: true })
    const place = vi.spyOn(HTMLElement.prototype, 'offsetTop', 'get').mockReturnValue(1000)
    vi.spyOn(HTMLElement.prototype, 'offsetHeight', 'get').mockReturnValue(18)
    on(area(), 'clientWidth', 700)
    on(area(), 'clientHeight', 400)
    await find('listen')
    const copy = q('.editor__copy')!
    expect([area().scrollTop, copy.scrollTop, copy.style.width]).toEqual([800, 800, '700px'])
    place.mockReturnValue(1100)
    await key(field(), 'Enter')
    expect(area().scrollTop).toBe(800) // it can be seen
    place.mockReturnValue(810)
    await key(field(), 'Enter')
    expect(area().scrollTop).toBe(610) // it was under the bar
    area().scrollTop = 90
    await act(async () => { area().dispatchEvent(new Event('scroll')) })
    expect(copy.scrollTop).toBe(90)
    on(area(), 'clientWidth', 650)
    await act(async () => { resize() })
    expect(copy.style.width).toBe('650px')
    vi.restoreAllMocks()
  })

  it('counts again when typing pauses, stays with its match, and scrolls nowhere', async () => {
    await mount()
    area().setSelectionRange(5, 5)
    await find('listen')
    expect(at()).toBe(11)
    const place = vi.spyOn(HTMLElement.prototype, 'offsetTop', 'get').mockReturnValue(5000)
    area().focus()
    const type = async (text: string, cursor: number) => {
      await act(async () => { area().value = text; area().setSelectionRange(cursor, cursor); area().dispatchEvent(new Event('input', { bubbles: true })) })
    }
    await type('x' + TEXT, 1)
    expect(at()).toBe(11)
    await wait(100)
    expect([count(), at()]).toEqual(['2 of 3', 12])
    await type(TEXT.slice(4), 0)
    await wait(100)
    expect([count(), at()]).toEqual(['1 of 2', 7])
    await type(TEXT.slice(4) + 'listen', TEXT.length + 2)
    await wait(100)
    expect([count(), at()]).toEqual(['1 of 3', 7])
    expect([area().scrollTop, document.activeElement]).toEqual([0, area()])
    place.mockRestore()
  })

  it.each(['field', 'text'])('closes on Esc in the %s, and selects the match', async (where) => {
    await mount()
    await find('443')
    if (where === 'text') area().focus()
    expect(await key(where === 'text' ? area() : field(), 'Escape')).toBe(true) // or macOS ends full screen
    expect(q('.find-bar')).toBeNull()
    expect([document.activeElement, area().selectionStart, area().selectionEnd, area().value]).toEqual([area(), 43, 46, TEXT])
    await key(area(), 'f', CMD)
    expect([field().value, count()]).toEqual(['', ''])
    await key(field(), 'Escape')
    expect([area().selectionStart, area().selectionEnd]).toEqual([43, 46])
  })

  it('works in a file that is only read, and has the keyboard again after a change of tabs', async () => {
    const show = await mount(TEXT, { readOnly: true })
    await find('listen')
    expect(count()).toBe('1 of 3')
    const down = new MouseEvent('mousedown', { bubbles: true, cancelable: true })
    q('[aria-label="Next match"]')!.dispatchEvent(down)
    expect(down.defaultPrevented).toBe(true) // or a click takes the keyboard out of the field
    await show(false)
    field().blur()
    await show(true)
    expect([document.activeElement, count()]).toEqual([field(), '1 of 3'])
  })
})

describe('FindBar: the terminal’s', () => {
  it('has its name and all buttons', async () => {
    root = createRoot(document.body.appendChild(document.createElement('div')))
    const no = () => {}
    await act(async () => {
      root.render(<FindBar query="" onQueryChange={no} matchCount={0} currentMatchIndex={-1} searchOptions={{ regex: false, caseSensitive: false, wholeWord: false }}
        onSearchOptionsChange={no} onNext={no} onPrev={no} onClose={no} />)
    })
    expect(q('[role="search"]')!.getAttribute('aria-label')).toBe('Find in terminal')
    expect(document.querySelectorAll('.find-bar button')).toHaveLength(6)
  })
})
