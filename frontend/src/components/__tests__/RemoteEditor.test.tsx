// Portty 31 (FILE-04, FILE-06): the editor by itself: what it says, what it keeps on this Mac and when, and its keys.
// Go's part is played by the test: tell() is what edits:state brings.

import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import React, { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'

import { RemoteEditor } from '../RemoteEditor'
import type { SFTPEdit } from '../../wailsjs/go/main/App'

const OK = { code: '', reason: '', name: '' }
const TEXT = 'server {\n    listen 80;\n}\n'
const AT = 1_800_000_000_000
const SAVED = `Saved on the server at ${new Intl.DateTimeFormat(undefined, { timeStyle: 'short' }).format(AT)}`

let calls: [string, string, string][]
let answer: (call: string, text: string) => unknown
let roots: Root[]
beforeEach(() => {
  vi.useFakeTimers()
  calls = []
  answer = () => OK
  roots = []
  const heard = (name: string) => async (id: string, text: string) => { calls.push([name, id, text]); return answer(name, text) }
  ;(window as unknown as Record<string, unknown>).go = { main: { App: { DraftSFTPEdit: heard('draft'), SaveSFTPEdit: heard('save') } } }
})
afterEach(async () => {
  for (const r of roots) await act(async () => { r.unmount() })
  document.body.replaceChildren()
  delete (window as unknown as Record<string, unknown>).go
  vi.useRealTimers()
})

const editOf = (e: Partial<SFTPEdit> = {}): SFTPEdit => ({
  id: 'e1', key: 'k', conn: 'id:c1', tab: 'sftp-1', name: 'nginx.conf', path: '/etc/nginx/nginx.conf', server: 'www@shop.example', app: '',
  state: 'open', reason: '', unsafe: '', unreadable: '', readOnly: false, cut: false, size: 0, got: 0, edited: 0, saved: 0, ...e,
})

async function mount(first: Partial<SFTPEdit> = {}, text = TEXT) {
  const host = document.createElement('div')
  document.body.appendChild(host)
  const root = createRoot(host)
  roots.push(root)
  let word = ''
  let keep: (() => Promise<boolean>) | null = null
  let edit = editOf(first)
  let active = true
  const draw = () => act(async () => {
    root.render(<RemoteEditor edit={edit} text={text} active={active} onWord={(w) => { word = w }} onKeep={(k) => { keep = k }} />)
  })
  await draw()
  const q = <T extends HTMLElement>(css: string) => host.querySelector<T>(css)
  const area = q<HTMLTextAreaElement>('.editor__text')!
  return {
    host, area, q,
    tell: (e: Partial<SFTPEdit>) => { edit = editOf({ ...first, ...e }); return draw() },
    show: (on: boolean) => { active = on; return draw() },
    type: (value: string) => act(async () => { area.value = value; area.dispatchEvent(new Event('input', { bubbles: true })) }),
    save: () => q<HTMLButtonElement>('.editor__bar .button'),
    /** Bar, tab, and how Save is. */
    says: () => {
      const b = q('.editor__bar .button')
      return [q('.editor__state')!.textContent, word, !b ? 'none' : b.getAttribute('aria-disabled') === 'true' ? 'off' : 'on']
    },
    spoken: () => q('.editor__state [role="status"]')!.textContent,
    banners: () => Array.from(host.querySelectorAll('.banner__message')).map((b) => b.textContent),
    keep: () => keep!(),
    close: () => act(async () => { root.unmount() }),
  }
}
/** A key on an element; the answer is whether it was taken. */
async function key(on: Element, k: string, more: KeyboardEventInit = {}): Promise<boolean> {
  const e = new KeyboardEvent('keydown', { key: k, bubbles: true, cancelable: true, ...more })
  await act(async () => { on.dispatchEvent(e) })
  return e.defaultPrevented
}
const cmd = { metaKey: true }
const wait = (ms: number) => act(async () => { await vi.advanceTimersByTimeAsync(ms) })

describe('RemoteEditor: what it says', () => {
  it.each([
    [{}, false, ['', '', 'off'], ''],
    [{ state: 'edited' }, true, ['Edited', 'edited', 'on'], ''],
    [{ state: 'uploading' }, false, ['Uploading…', 'uploading', 'off'], ''],
    [{ state: 'uploading' }, true, ['Uploading…', 'uploading', 'off'], ''],
    [{ saved: AT }, false, [SAVED, '', 'off'], SAVED],
    [{ state: 'waiting' }, true, ['Waiting for your answer', 'waiting', 'off'], ''],
    [{ state: 'failed', reason: 'the disk is full' }, false, ['Not uploaded', 'not uploaded', 'on'], 'Not uploaded'],
    [{ state: 'failed', reason: 'the disk is full' }, true, ['Not uploaded', 'not uploaded', 'on'], 'Not uploaded'],
    [{ readOnly: true }, false, ['Read-only', '', 'none'], ''],
  ])('%j, typed: %s', async (state, typed, says, spoken) => {
    const ed = await mount({ readOnly: !!(state as Partial<SFTPEdit>).readOnly })
    if (typed) await ed.type('mine')
    await ed.tell(state)
    expect([ed.says(), ed.spoken()]).toEqual([says, spoken])
  })

  it('compares with what the server got, whatever was typed or kept meanwhile', async () => {
    const ed = await mount()
    await ed.type('one')
    await act(async () => { ed.save()!.click() })
    await ed.tell({ state: 'uploading' })
    await ed.type('two')
    await wait(1000)
    expect(calls.slice(-1)).toEqual([['draft', 'e1', 'two']])
    await ed.tell({ state: 'edited', saved: AT })
    expect(ed.says()).toEqual(['Edited', 'edited', 'on'])
    await ed.type(TEXT) // what it had when it was opened, and hasn't now
    expect(ed.says()).toEqual(['Edited', 'edited', 'on'])
    await ed.type('one')
    expect(ed.says()).toEqual([SAVED, '', 'off'])
    await ed.type('one!')
    expect(ed.says()).toEqual(['Edited', 'edited', 'on'])
  })

  it('saves what was typed last once more when ⌘S comes during an upload', async () => {
    const ed = await mount()
    expect(await key(ed.area, 's', cmd)).toBe(true)
    expect(calls).toEqual([]) // nothing changed
    await ed.type('one')
    await key(ed.area, 's', cmd)
    await ed.tell({ state: 'uploading' })
    await ed.type('two')
    await act(async () => { ed.save()!.click() }) // not by the button
    await key(ed.area, 's', cmd)
    expect(calls).toEqual([['save', 'e1', 'one'], ['save', 'e1', 'two']])
    await ed.tell({ state: 'waiting' })
    await key(ed.area, 's', cmd)
    expect(calls).toHaveLength(2)
  })

  it('shows a text of a server as text, whole in a title where it can be cut', async () => {
    const evil = '<img src=x onerror=alert(1)>'
    const ed = await mount({ name: evil, path: `/srv/${evil}`, state: 'failed', reason: evil, unsafe: evil })
    const texts = [`/srv/${evil} on www@shop.example`, `Not uploaded: ${evil}. Your edit is kept on this Mac.`,
      `Portty can't keep a safety copy on this Mac: ${evil}. Save soon.`]
    expect(ed.q('.editor__path')!.textContent).toBe(texts[0])
    expect(ed.banners()).toEqual(texts.slice(1))
    expect(Array.from(ed.host.querySelectorAll('.editor__path, .banner__message')).map((e) => e.getAttribute('title'))).toEqual(texts)
    expect(ed.host.querySelector('img')).toBeNull()
    expect(Array.from(ed.host.querySelectorAll('.banner')).every((b) => b.getAttribute('role') === 'status')).toBe(true)
  })
})

describe('RemoteEditor: read-only', () => {
  it('shows the text and changes nothing', async () => {
    const ed = await mount({ readOnly: true })
    expect(ed.banners()).toEqual(["The server doesn't let you change this file, so it's open for reading only."])
    expect(ed.q('.banner')!.classList.contains('banner--info')).toBe(true)
    expect([ed.area.readOnly, ed.area.disabled, ed.area.value]).toEqual([true, false, TEXT])
    expect(await key(ed.area, 's', cmd)).toBe(true)
    await act(async () => { ed.q('[aria-label="Dismiss"]')!.click() })
    expect(ed.banners()).toEqual([])
    expect(document.activeElement).toBe(ed.area)
    await wait(20_000)
    expect(await ed.keep()).toBe(true)
    expect(calls).toEqual([])
  })
})

describe('RemoteEditor: the safety copy', () => {
  it('is made once, within a second of the last key', async () => {
    const ed = await mount()
    await wait(20_000)
    expect(calls).toEqual([])
    for (const text of ['a', 'ab', 'abc']) { await ed.type(text); await wait(300) }
    expect(calls).toEqual([])
    await wait(700)
    expect(calls).toEqual([['draft', 'e1', 'abc']])
    await wait(20_000)
    expect(calls).toHaveLength(1)
    await ed.type('abcd') // and back, before it was kept
    await ed.type('abc')
    await wait(20_000)
    expect(calls).toHaveLength(1)
  })

  it('is made every five seconds while typing goes on', async () => {
    const ed = await mount()
    let text = ''
    for (let i = 0; i < 80; i++) { text += 'x'; await ed.type(text); await wait(200) } // 16 s
    expect(calls.map((c) => c[2].length)).toEqual([26, 51, 76].map((n) => expect.closeTo(n, -1)))
    await wait(1000)
    expect(calls.slice(-1)).toEqual([['draft', 'e1', text]])
  })

  it('goes one at a time, so an older text never comes after a newer one', async () => {
    const open: (() => void)[] = []
    answer = () => new Promise((r) => { open.push(() => r(OK)) })
    const ed = await mount()
    await ed.type('one')
    await wait(1000)
    await ed.type('two')
    await key(ed.area, 's', cmd)
    await ed.type('one') // back to the text that is still on its way
    await wait(1000)
    expect(calls).toEqual([['draft', 'e1', 'one']])
    await act(async () => { open.shift()!() })
    expect(calls.slice(1)).toEqual([['save', 'e1', 'two']])
    await act(async () => { open.shift()!() })
    expect(calls.slice(2)).toEqual([['draft', 'e1', 'one']]) // this Mac had "two"
    await act(async () => { open.shift()!() })
    await wait(20_000)
    expect(calls).toHaveLength(3)
  })

  it('is tried again when this Mac refused it, and says so until it worked', async () => {
    answer = () => ({ ...OK, code: 'failed', reason: 'the disk is full' })
    const ed = await mount()
    await ed.type('mine')
    await wait(1000)
    await ed.tell({ unsafe: 'the disk is full' })
    expect(ed.banners()).toEqual(["Portty can't keep a safety copy on this Mac: the disk is full. Save soon."])
    expect(ed.says()[0]).toBe('Edited')
    await wait(5000)
    expect(calls).toHaveLength(2)
    answer = () => OK
    await wait(5000)
    await ed.tell({ state: 'edited' })
    expect(ed.banners()).toEqual([])
    await wait(20_000)
    expect(calls).toEqual(Array(3).fill(['draft', 'e1', 'mine']))
  })

  it('is made at once when the tab closes, and nothing comes after that', async () => {
    const ed = await mount()
    await ed.type('mine')
    let kept: boolean | undefined
    await act(async () => { kept = await ed.keep() })
    expect([kept, calls]).toEqual([true, [['draft', 'e1', 'mine']]])
    await act(async () => { kept = await ed.keep() })
    expect(calls).toHaveLength(1)
    await ed.type('mine, too')
    await ed.close()
    await wait(20_000)
    expect(calls).toHaveLength(1)
  })
})
