// Portty 31 (FILE-04, FILE-06): the editor by itself: what it says, what it keeps on this Mac and when, and its keys.
// Go's part is played by the test: tell() is what edits:state brings.

import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'

import { RemoteEditor } from '../RemoteEditor'
import type { SFTPEdit, SFTPState } from '../../wailsjs/go/main/App'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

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
  document.execCommand = vi.fn((command: string, _ui?: boolean, text = '') => {
    if (command === 'delete') change('deleteContentBackward', '')
    else change('insertText', text)
    return true
  })
  ;(window as unknown as Record<string, unknown>).go = { main: { App: { DraftSFTPEdit: heard('draft'), SaveSFTPEdit: heard('save'),
    ...Object.fromEntries(['ReconnectSFTP', 'ConnectSFTP', 'CancelSFTPConnect'].map((name) => [name, async (tab: string) => { calls.push([name, tab, '']) }])) } } }
})
afterEach(async () => {
  for (const r of roots) await act(async () => { r.unmount() })
  document.body.replaceChildren()
  delete (window as unknown as Record<string, unknown>).go
  vi.useRealTimers()
})

/** Changes the text area with the keyboard as WebKit does: beforeinput, the text, input. It selects nothing by itself. */
function change(inputType: string, text: string) {
  const el = document.activeElement as HTMLTextAreaElement
  el.dispatchEvent(new InputEvent('beforeinput', { inputType, data: text, bubbles: true, cancelable: true }))
  el.setRangeText(text, el.selectionStart, el.selectionEnd, 'end')
  el.dispatchEvent(new InputEvent('input', { inputType, data: text, bubbles: true }))
}
const editOf = (e: Partial<SFTPEdit> = {}): SFTPEdit => ({
  id: 'e1', key: 'k', conn: 'id:c1', tab: 'sftp-1', name: 'nginx.conf', path: '/etc/nginx/nginx.conf', server: 'www@shop.example', app: '',
  state: 'open', reason: '', unsafe: '', unreadable: '', gone: false, missing: false, readOnly: false, cut: false, size: 0, got: 0, edited: 0, saved: 0, question: null, ...e,
})

async function mount(first: Partial<SFTPEdit> = {}, text = TEXT, copy?: string) {
  const host = document.createElement('div')
  document.body.appendChild(host)
  const root = createRoot(host)
  roots.push(root)
  let word = ''
  let keep: ((save?: boolean) => Promise<boolean>) | null = null
  let sftp: SFTPState | undefined
  let edit = editOf(first)
  let active = true
  const draw = () => act(async () => {
    root.render(<RemoteEditor edit={edit} text={text} copy={copy} sftp={sftp} active={active} onWord={(w) => { word = w }} onKeep={(k) => { keep = k }} />)
  })
  await draw()
  const q = <T extends HTMLElement>(css: string) => host.querySelector<T>(css)
  const area = q<HTMLTextAreaElement>('.editor__text')!
  return {
    host, area, q,
    tell: (e: Partial<SFTPEdit>) => { edit = editOf({ ...first, ...e }); return draw() },
    link: (l: Partial<SFTPState>) => { sftp = { tab: 'sftp-1', link: 'up', error: '', reason: '', server: 'www@shop.example', notice: '', ...l } as SFTPState; return draw() },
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
    /** The banners with their buttons. */
    told: () => Array.from(host.querySelectorAll('.banner')).map((b) => [b.querySelector('.banner__message')!.textContent, ...Array.from(b.querySelectorAll('button'), (x) => x.textContent)]),
    press: (label: string, detail = 1) => act(async () => {
      Array.from(host.querySelectorAll('.banner button')).find((b) => b.textContent === label)!.dispatchEvent(new MouseEvent('click', { bubbles: true, detail }))
    }),
    keep: (save?: boolean) => keep!(save),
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
    expect(await key(ed.area, 's', { ...cmd, repeat: true })).toBe(true) // held
    expect(calls).toEqual([['save', 'e1', 'one'], ['save', 'e1', 'two']])
    await ed.tell({ state: 'waiting' })
    await key(ed.area, 's', cmd)
    expect(calls).toHaveLength(2)
  })

  it('shows a text of a server as text, whole in a title where it can be cut', async () => {
    const evil = '<img src=x onerror=alert(1)>'
    const ed = await mount({ name: evil, path: `/srv/${evil}`, state: 'failed', reason: evil, unsafe: evil })
    const texts = [`/srv/${evil} on www@shop.example`, `Not uploaded: ${evil}. Your edit is kept on this Mac.`,
      `Portty can't keep a safety copy on this Mac: ${evil}. Your newest text is only in this window, so copy it somewhere safe.`]
    expect(ed.q('.editor__path')!.textContent).toBe(texts[0])
    expect(ed.banners()).toEqual(texts.slice(1))
    expect(Array.from(ed.host.querySelectorAll('.editor__path, .banner__message')).map((e) => e.getAttribute('title'))).toEqual(texts)
    expect(ed.host.querySelector('img')).toBeNull()
    expect(Array.from(ed.host.querySelectorAll('.banner')).every((b) => b.getAttribute('role') === 'status')).toBe(true)
  })
})

describe('RemoteEditor: a file that is cut short', () => {
  it('says so until it is whole again', async () => {
    const ed = await mount({ state: 'failed', reason: 'the connection was lost', cut: true })
    const cut = (why: string) => [`Not uploaded: ${why}. The file on the server is cut short until you upload again. Your edit is kept on this Mac.`]
    expect(ed.banners()).toEqual(cut('the connection was lost'))
    await ed.type('mine')
    expect(ed.banners()).toEqual(cut('the connection was lost'))
    await ed.tell({ reason: 'you chose Cancel' })
    expect(ed.banners()).toEqual(cut('you chose Cancel'))
    await ed.tell({ state: 'edited', cut: false, saved: AT })
    expect(ed.banners()).toEqual([])
  })
})

const LOST = ['SSH connection lost. You can go on editing. Saves are uploaded after you reconnect.', 'Reconnect']

describe('RemoteEditor: failures and a lost link', () => {
  it.each([
    ['the disk is full', 'Not uploaded: the disk is full. Your edit is kept on this Mac.'],
    ['this connection leads to another server now', 'Not uploaded: this connection leads to another server now. Your edit is kept on this Mac.'],
  ])('%s: Upload Again saves what is there', async (reason, text) => {
    const ed = await mount()
    await ed.link({})
    await ed.type('mine')
    await ed.tell({ state: 'failed', reason })
    expect(ed.told()).toEqual([[text, 'Upload Again']])
    expect(ed.q('.banner')!.className).toBe('banner banner--warning')
    await ed.type('mine, and more')
    await ed.press('Upload Again', 2) // of a double-click for what was there before
    expect(calls).toEqual([])
    await ed.press('Upload Again')
    expect(calls).toEqual([['save', 'e1', 'mine, and more']])
    await ed.tell({ state: 'uploading' })
    expect(ed.told()).toEqual([])
  })

  it('says how the link is, and has its buttons', async () => {
    const ed = await mount()
    for (const link of ['', 'up']) {
      await ed.link({ link })
      expect(ed.told()).toEqual([])
    }
    await ed.link({ link: 'lost' })
    expect(ed.told()).toEqual([LOST])
    expect(ed.q('.banner')!.className).toBe('banner banner--warning')
    await ed.press('Reconnect')
    await ed.link({ link: 'reconnecting', server: 'www@new.example' })
    expect(ed.told()).toEqual([['Connecting to www@new.example…', 'Cancel']])
    await ed.press('Cancel', 2)
    await ed.link({ link: 'reconnecting', server: 'www@new.example', notice: 'Using the saved password.' })
    expect(ed.told()).toEqual([['Connecting to www@new.example… Using the saved password.', 'Cancel']])
    await ed.press('Cancel')
    await ed.link({ link: 'lost', reason: 'Connection refused' })
    expect(ed.told()).toEqual([["Couldn't reconnect: Connection refused.", 'Reconnect']])
    await ed.press('Reconnect')
    expect(calls).toEqual([['ReconnectSFTP', 'sftp-1', ''], ['CancelSFTPConnect', 'sftp-1', ''], ['ReconnectSFTP', 'sftp-1', '']])
    // A server with another key, and what can follow in the SFTP tab: that isn't a reconnect any more for Go.
    calls = []
    await ed.link({ link: 'failed', error: 'hostkey' })
    expect(ed.told()).toEqual([["Couldn't reconnect. The SFTP tab says why.", 'Reconnect']])
    await ed.press('Reconnect')
    await ed.link({ link: 'connecting' })
    expect(ed.told()).toEqual([['Connecting to www@shop.example…', 'Cancel']])
    await ed.link({ link: 'cancelled' })
    expect(ed.told()).toEqual([LOST])
    await ed.press('Reconnect')
    expect(calls).toEqual([['ConnectSFTP', 'sftp-1', ''], ['ConnectSFTP', 'sftp-1', '']])
  })

  it('has no button when its connection was deleted', async () => {
    const ed = await mount()
    await ed.link({ link: 'gone' })
    expect(ed.told()).toEqual([["SSH connection lost, and this tab can't reconnect."]])
    await ed.type('mine')
    expect(ed.told()).toEqual([["SSH connection lost, and this tab can't reconnect. Close it to keep your changes for later."]])
  })

  it('promises nothing for a file that is only read', async () => {
    const ed = await mount({ readOnly: true })
    await act(async () => { ed.q<HTMLButtonElement>('[aria-label="Dismiss"]')!.click() })
    await ed.link({ link: 'lost' })
    expect(ed.told()).toEqual([['SSH connection lost.', 'Reconnect']])
  })

  it('goes on while the link is down, and a save says that it was not uploaded', async () => {
    const ed = await mount()
    await ed.link({ link: 'lost' })
    await ed.type('mine')
    expect([ed.says(), ed.area.readOnly]).toEqual([['Edited', 'edited', 'on'], false])
    await key(ed.area, 's', cmd)
    expect(calls).toEqual([['save', 'e1', 'mine']])
    await ed.tell({ state: 'failed', reason: 'the connection was lost' })
    expect(ed.says()).toEqual(['Not uploaded', 'not uploaded', 'on'])
    // Upload Again could only fail once more.
    expect(ed.told()).toEqual([['Not uploaded: the connection was lost. Your edit is kept on this Mac.'], LOST])
    await ed.link({})
    await ed.tell({ state: 'uploading' })
    expect(ed.told()).toEqual([])
  })

  it('takes Return only when it is let go, so that none of a held one reaches the text', async () => {
    const ed = await mount({ state: 'failed', reason: 'the disk is full' })
    const again = ed.q<HTMLButtonElement>('.banner__action')!
    again.focus()
    expect(await key(again, 'Enter')).toBe(true)
    await key(again, 'Enter', { repeat: true })
    expect([calls, document.activeElement]).toEqual([[], again])
    await act(async () => { again.dispatchEvent(new KeyboardEvent('keyup', { key: 'Enter', bubbles: true })) })
    expect([calls, document.activeElement]).toEqual([[['save', 'e1', TEXT]], ed.area])
  })

  it('saves for a tab that closes', async () => {
    const ed = await mount()
    await ed.type('mine')
    let ok: boolean | undefined
    await act(async () => { ok = await ed.keep(true) })
    expect([ok, calls]).toEqual([true, [['save', 'e1', 'mine']]])
    answer = () => ({ code: 'failed', reason: 'the disk is full', name: '' })
    await act(async () => { ok = await ed.keep(true) })
    expect(ok).toBe(false)
  })
})

describe('RemoteEditor: the server’s version', () => {
  it('says where the user’s own is, until that is dismissed', async () => {
    const ed = await mount({}, TEXT, 'nginx (your version).conf')
    expect(ed.banners()).toEqual(['Your version is in Downloads as “nginx (your version).conf”.'])
    expect(ed.q('.banner')!.className).toBe('banner banner--info')
    expect(ed.says()).toEqual(['', '', 'off'])
    await act(async () => { ed.q<HTMLButtonElement>('[aria-label="Dismiss"]')!.click() })
    expect([ed.banners(), document.activeElement]).toEqual([[], ed.area])
  })

  it('says it beside the banner of a file that is only read', async () => {
    const ed = await mount({ readOnly: true }, TEXT, 'a')
    expect(ed.banners()).toHaveLength(2)
    await act(async () => { ed.q<HTMLButtonElement>('[aria-label="Dismiss"]')!.click() })
    expect(ed.banners()).toEqual(["The server doesn't let you change this file, so it's open for reading only."])
  })
})

describe('RemoteEditor: typing', () => {
  const state = (a: HTMLTextAreaElement) => [a.value, a.selectionStart, a.selectionEnd]
  const put = (text: string, inputType = 'insertText') => act(async () => { for (const c of inputType === 'insertText' ? text : [text]) change(inputType, c) })
  /** The Edit menu's Undo or Redo; WebKit names the text area of its own last step. */
  const menu = async (on: Element, inputType = 'historyUndo') => {
    const e = new InputEvent('beforeinput', { inputType, bubbles: true, cancelable: true })
    await act(async () => { on.dispatchEvent(e) })
    return e.defaultPrevented
  }
  const shift = { ...cmd, shiftKey: true }

  it('begins at the top with the keyboard, and macOS changes nothing by itself', async () => {
    const { area } = await mount()
    expect([document.activeElement, area.selectionStart, area.selectionEnd, area.scrollTop]).toEqual([area, 0, 0, 0])
    expect(['spellcheck', 'autocorrect', 'autocapitalize', 'autocomplete'].map((a) => area.getAttribute(a))).toEqual(['false', 'off', 'off', 'off'])
  })

  it('puts in a tab character, and ⇧Tab leaves to Save', async () => {
    const ed = await mount({}, 'one two')
    expect(await key(ed.area, 'Tab')).toBe(true)
    expect(state(ed.area)).toEqual(['\tone two', 1, 1])
    ed.area.setSelectionRange(1, 5)
    await key(ed.area, 'Tab')
    expect(state(ed.area)).toEqual(['\t\ttwo', 2, 2])
    expect(ed.says()[0]).toBe('Edited')
    await key(ed.area, 'Tab', { shiftKey: true })
    expect([document.activeElement, ed.area.value]).toEqual([ed.save(), '\t\ttwo'])
    expect(await key(ed.save()!, 'Tab')).toBe(false)
    expect(await key(ed.area, 'Tab', { ctrlKey: true })).toBe(false)
  })

  it('has ⌘Z and ⇧⌘Z for its own text, saved or not', async () => {
    const ed = await mount({}, 'one two')
    ed.area.setSelectionRange(0, 3)
    await put('1')
    await put('\n', 'insertLineBreak')
    await put('pasted', 'insertFromPaste')
    await put('', 'deleteContentBackward') // nothing is selected, and this fake deletes nothing then
    await act(async () => { ed.save()!.click() })
    await ed.tell({ state: 'edited' })
    await ed.tell({ saved: AT })
    expect(state(ed.area)).toEqual(['1\npasted two', 8, 8])
    expect(await key(ed.area, 'z', cmd)).toBe(true)
    expect(state(ed.area)).toEqual(['1\n two', 2, 2])
    expect(ed.says()[0]).toBe('Edited')
    await key(ed.area, 'z', cmd)
    await key(ed.area, 'z', cmd)
    expect(state(ed.area)).toEqual(['one two', 0, 3])
    expect(await key(ed.area, 'z', cmd)).toBe(true) // or macOS would undo in another tab
    expect(state(ed.area)).toEqual(['one two', 0, 3])
    for (let i = 0; i < 4; i++) await key(ed.area, 'Z', shift)
    expect(state(ed.area)).toEqual(['1\npasted two', 8, 8])
    expect(ed.says()[0]).toBe(SAVED)
    await wait(1000)
    expect(calls).toHaveLength(1) // the text is the saved one
    await key(ed.area, 'z', cmd)
    await wait(1000)
    expect(calls.slice(1)).toEqual([['draft', 'e1', '1\n two']])
  })

  it('writes a long step at once but for its last character, for WebKit takes 30 ms a line', async () => {
    const long = 'a line\n'.repeat(20_000) + '😀'
    const ed = await mount({}, long)
    ed.area.select()
    await put('', 'deleteByCut')
    await key(ed.area, 'z', cmd)
    expect(ed.area.value === long).toBe(true)
    expect([ed.area.selectionStart, ed.area.selectionEnd]).toEqual([0, long.length])
    expect(vi.mocked(document.execCommand).mock.calls).toEqual([['insertText', false, '😀']])
  })

  it('undoes in the text that has the keyboard, whichever one macOS names', async () => {
    const a = await mount({ id: 'a' }, '')
    await put('alpha')
    await a.show(false)
    const b = await mount({ id: 'b' }, '')
    await put('beta')
    expect(await menu(a.area)).toBe(true)
    expect([a.area.value, b.area.value]).toEqual(['alpha', ''])
    expect(await menu(a.area)).toBe(true)
    expect(await menu(b.area, 'historyRedo')).toBe(true)
    expect([a.area.value, b.area.value]).toEqual(['alpha', 'beta'])

    const field = document.body.appendChild(document.createElement('input'))
    field.focus()
    expect(await menu(b.area)).toBe(true) // nobody is in it
    expect(await menu(field)).toBe(false) // its own affair
    expect([a.area.value, b.area.value]).toEqual(['alpha', 'beta'])
    await a.show(true)
    expect(document.activeElement).toBe(a.area)
    await key(a.area, 'z', cmd)
    expect([a.area.value, b.area.value]).toEqual(['', 'beta'])
  })

  it('has what an input method made as one step, and no undo and no tab inside of it', async () => {
    const ed = await mount({}, '')
    const fire = (type: string) => act(async () => { ed.area.dispatchEvent(new CompositionEvent(type, { bubbles: true })) })
    await fire('compositionstart')
    for (const text of ['k', 'か', '漢']) await act(async () => { ed.area.setSelectionRange(0, ed.area.value.length); change('insertCompositionText', text) })
    await key(ed.area, 'z', cmd)
    await key(ed.area, 'Tab', { isComposing: true })
    expect(ed.area.value).toBe('漢')
    await fire('compositionend')
    await key(ed.area, 'z', cmd)
    expect(ed.area.value).toBe('')
    await key(ed.area, 'Z', shift)
    expect(ed.area.value).toBe('漢')
  })

  it('goes back to where an accent was typed, not to the change before that', async () => {
    const ed = await mount({}, 'one\ntwo\n')
    await put('x')
    ed.area.setSelectionRange(8, 8)
    await act(async () => { ed.area.dispatchEvent(new CompositionEvent('compositionstart', { bubbles: true })); change('insertCompositionText', 'é') })
    await act(async () => { ed.area.dispatchEvent(new CompositionEvent('compositionend', { bubbles: true })) })
    expect(state(ed.area)).toEqual(['xone\ntwoé\n', 9, 9])
    await key(ed.area, 'z', cmd)
    expect(state(ed.area)).toEqual(['xone\ntwo\n', 8, 8])
  })

  it('writes a step again as a whole when WebKit made something else of it', async () => {
    const ed = await mount({}, 'e')
    ed.area.setSelectionRange(1, 1)
    await put('\u0301')
    const plain = document.execCommand
    let odd = 1
    document.execCommand = vi.fn((...args: Parameters<Document['execCommand']>) => { // it takes the letter with its accent
      if (odd-- > 0) ed.area.setSelectionRange(0, 2)
      return plain(...args)
    })
    await key(ed.area, 'z', cmd)
    expect(state(ed.area)).toEqual(['e', 1, 1])
  })

  it('keeps text, selection and keyboard through a change of tabs, a save and its answers', async () => {
    const ed = await mount()
    await put('mine')
    ed.area.setSelectionRange(2, 9)
    ed.area.scrollTop = 40
    const was = [...state(ed.area), 40]
    const now = () => [...state(ed.area), ed.area.scrollTop]
    await ed.show(false)
    ed.area.blur()
    await ed.show(true)
    expect([now(), document.activeElement]).toEqual([was, ed.area])
    await key(ed.area, 's', cmd)
    for (const e of [{ state: 'uploading' }, { state: 'failed', reason: 'x' }, { state: 'uploading' }, { saved: AT }]) {
      await ed.tell(e)
      expect([now(), document.activeElement]).toEqual([was, ed.area])
    }
  })

  it('is written into by nobody but the user: not by React either, at each key', async () => {
    const ed = await mount()
    await ed.type('mine')
    await ed.tell({ state: 'edited' })
    expect([ed.area.value, ed.area.defaultValue]).toEqual(['mine', ''])
  })

  it('keeps the keyboard, or gets it, with a click on anything but a field', async () => {
    const ed = await mount({ readOnly: false, state: 'failed', reason: 'the disk is full' })
    const down = (on: Element) => {
      const e = new MouseEvent('mousedown', { bubbles: true, cancelable: true })
      on.dispatchEvent(e)
      return e.defaultPrevented // else WebKit takes the keyboard from the text
    }
    const others = ['.editor__path', '.editor__state', '.editor__bar .button', '.banner__message', '.banner__action'].map((css) => ed.q(css)!)
    expect(others.map(down)).toEqual(others.map(() => true))
    expect(down(ed.area)).toBe(false) // it sets the cursor
    ed.area.blur()
    down(ed.q('.editor__path')!)
    expect(document.activeElement).toBe(ed.area)
  })
})

describe('RemoteEditor: read-only', () => {
  it('shows the text and changes nothing', async () => {
    const ed = await mount({ readOnly: true })
    expect(ed.banners()).toEqual(["The server doesn't let you change this file, so it's open for reading only."])
    expect(ed.q('.banner')!.classList.contains('banner--info')).toBe(true)
    expect([ed.area.readOnly, ed.area.disabled, ed.area.value]).toEqual([true, false, TEXT])
    expect(ed.area.getAttribute('aria-label')).toBe('nginx.conf, /etc/nginx/nginx.conf on www@shop.example, read-only') // VoiceOver doesn't say it by itself
    for (const k of ['s', 'z', 'Z']) expect(await key(ed.area, k, { ...cmd, shiftKey: k === 'Z' })).toBe(true)
    for (const shiftKey of [false, true]) expect(await key(ed.area, 'Tab', { shiftKey })).toBe(false)
    expect(document.execCommand).not.toHaveBeenCalled()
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

  it('is made every two seconds while typing goes on', async () => {
    const ed = await mount()
    let text = ''
    for (let i = 0; i < 80; i++) { text += 'x'; await ed.type(text); await wait(200) } // 16 s
    const had = calls.map((c) => c[2].length)
    expect(had.length).toBeGreaterThanOrEqual(7)
    expect(Math.max(...had.map((n, i) => n - (had[i - 1] ?? 0)))).toBeLessThanOrEqual(11) // what a crash can cost: 2.2 s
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

  it('does not pile up when a disk is slower than the clock: one waits, with the newest text', async () => {
    const open: (() => void)[] = []
    answer = () => new Promise((r) => { open.push(() => r(OK)) })
    const ed = await mount()
    let text = ''
    const typing = async (ms: number) => { for (let i = 0; i < ms / 200; i++) { text += 'x'; await ed.type(text); await wait(200) } }
    await typing(12_000)
    expect(calls).toHaveLength(1)
    await act(async () => { open.shift()!() })
    expect(calls.slice(1)).toEqual([['draft', 'e1', text]])
    await typing(400)
    answer = () => OK
    await act(async () => { open.shift()!() })
    expect(calls).toHaveLength(2) // the clock has begun anew
    await wait(20_000)
    expect(calls.slice(2)).toEqual([['draft', 'e1', text]])
  })

  it('is tried again when this Mac refused it, and says so until it worked', async () => {
    answer = () => ({ ...OK, code: 'failed', reason: 'the disk is full' })
    const ed = await mount()
    await ed.type('mine')
    await wait(1000)
    await ed.tell({ unsafe: 'the disk is full' })
    expect(ed.banners()).toEqual(["Portty can't keep a safety copy on this Mac: the disk is full. Your newest text is only in this window, so copy it somewhere safe."])
    expect(ed.says()[0]).toBe('Edited')
    await wait(2000)
    expect(calls).toHaveLength(2)
    answer = () => OK
    await wait(2000)
    await ed.tell({ state: 'edited' })
    expect(ed.banners()).toEqual([])
    await wait(20_000)
    expect(calls).toEqual(Array(3).fill(['draft', 'e1', 'mine']))
  })

  it('is over once the text is again the one this Mac has, and Go hears of it', async () => {
    const ed = await mount()
    answer = () => ({ ...OK, code: 'failed', reason: 'the disk is full' })
    await ed.type('mine')
    await wait(1000)
    answer = () => OK
    await ed.type(TEXT)
    let kept: boolean | undefined
    await act(async () => { kept = await ed.keep() })
    expect([kept, calls]).toEqual([true, [['draft', 'e1', 'mine'], ['draft', 'e1', TEXT]]])
    expect(ed.banners()).toEqual([])
    await wait(20_000)
    expect(calls).toHaveLength(2)
  })

  it('says so too when Go does not know the edit, or gives no answer', async () => {
    const said = (why: string) => [`Portty can't keep a safety copy on this Mac: ${why}. Your newest text is only in this window, so copy it somewhere safe.`]
    vi.spyOn(console, 'error').mockImplementation(() => {})
    const ed = await mount()
    await ed.type('mine')
    answer = () => ({ ...OK, code: 'failed', reason: "it isn't there any more" })
    await wait(1000)
    expect(ed.banners()).toEqual(said("it isn't there any more"))
    answer = () => Promise.reject(new Error('no'))
    await wait(2000)
    expect(ed.banners()).toEqual(said('Portty made a mistake'))
    answer = () => OK
    await wait(2000)
    expect(ed.banners()).toEqual([])
    vi.restoreAllMocks()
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
