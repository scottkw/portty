// Portty 31 (FILE-06): the list of edits that aren't on their server, word for word (31-UI-SPEC section 8).
// The bindings are fakes; the real files are kept_test.go's and M-282's.

import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'

import type { SFTPEdit } from '../../wailsjs/go/main/App'

const api = vi.hoisted(() => ({ edits: vi.fn(), copy: vi.fn(), discard: vi.fn() }))
vi.mock('../../wailsjs/go/main/App', () => ({ SFTPEdits: api.edits, SaveSFTPEditCopy: api.copy, DiscardSFTPEdit: api.discard }))
import { shownDate } from '../../lib/fileList'
import { KeptEditsDialog } from '../KeptEditsDialog'

const NONE = { code: '', reason: '', name: '' }
const AT = 1_760_000_000_000
const edit = (e: Partial<SFTPEdit>): SFTPEdit => ({
  id: 'e1', key: 'k1', conn: 'id:c1', tab: '', name: 'nginx.conf', path: '/etc/nginx/nginx.conf', server: 'www@shop', app: '',
  state: 'kept', reason: '', unsafe: '', unreadable: '', gone: false, missing: false, readOnly: false, cut: false, size: 4, got: 0, edited: AT, saved: 0, question: null, ...e,
})

let root: Root
let box: HTMLDivElement
const upload = vi.fn()
const close = vi.fn()

beforeEach(() => {
  for (const f of [upload, close, api.edits, api.copy, api.discard]) f.mockReset()
  api.edits.mockResolvedValue([])
  api.discard.mockResolvedValue({ moved: [], problem: NONE })
  box = document.createElement('div')
  document.body.appendChild(box)
  root = createRoot(box)
})
afterEach(async () => {
  await act(async () => { root.unmount() })
  box.remove()
})

const show = (...list: Partial<SFTPEdit>[]) =>
  act(async () => { root.render(<KeptEditsDialog edits={list.map(edit)} onUpload={upload} onClose={close} />) })
const dialog = () => box.querySelector<HTMLElement>('[role="dialog"]')!
const title = () => document.getElementById(dialog().getAttribute('aria-labelledby')!)!.textContent
const entries = () => Array.from(dialog().querySelectorAll('li'))
const captions = (li: Element) => Array.from(li.querySelectorAll('p'), (p) => p.textContent)
const buttons = (el: Element) => Array.from(el.querySelectorAll('button'), (b) => [b.textContent, b.getAttribute('aria-disabled')])
const press = (name: string) => act(async () => { Array.from(box.querySelectorAll('button')).find((b) => (b.getAttribute('aria-label') ?? b.textContent) === name)!.click() })
const said = () => dialog().querySelector('[role="status"]')!.textContent

describe('KeptEditsDialog', () => {
  it('lists the newest first, says where each belongs, and asks this Mac anew', async () => {
    await show({ id: 'a', name: 'old', edited: AT - 1e9 }, { id: 'b' }, { id: 'c', name: 'cut', cut: true, edited: AT - 1e8 })
    expect(title()).toBe('Edits Not on the Server')
    expect(document.getElementById(dialog().getAttribute('aria-describedby')!)!.textContent).toBe('They stay on this Mac until you upload or discard them.')
    expect(entries().map((li) => li.querySelector('h3')!.textContent)).toEqual(['nginx.conf', 'cut', 'old'])
    expect(captions(entries()[0])).toEqual([`/etc/nginx/nginx.conf on www@shop, edited ${shownDate(AT / 1000)}`])
    expect(captions(entries()[1])[1]).toBe('The file on the server may be cut short.')
    expect(buttons(entries()[0])).toEqual([['Upload', null], ['Save a Copy…', null], ['Discard…', null]])
    expect(entries()[0].querySelectorAll('button')[1].getAttribute('aria-label')).toBe('Save a Copy nginx.conf')
    expect(document.activeElement!.textContent).toBe('Close')
    expect(api.edits).toHaveBeenCalledTimes(1)
    await press('Upload nginx.conf')
    expect(upload.mock.calls.map(([e]) => e.id)).toEqual(['b'])
    await press('Close')
    expect(close).toHaveBeenCalledTimes(1)
  })

  it('offers what is possible', async () => {
    await show(
      { id: 'gone', name: 'gone', gone: true },
      { id: 'bad', name: '', path: '', server: '', edited: 0, unreadable: 'what Portty noted about it is damaged' },
      { id: 'up', name: 'up', state: 'uploading', edited: AT - 1 },
    )
    const [gone, up, bad] = entries()
    expect(captions(gone)[1]).toBe('Its connection was deleted.')
    expect(buttons(gone)).toEqual([['Save a Copy…', null], ['Discard…', null]])
    expect(bad.querySelector('h3')!.textContent).toBe('Unknown file')
    expect(captions(bad)).toEqual(["Portty can't read this copy: what Portty noted about it is damaged."])
    expect(buttons(bad)).toEqual([['Upload', 'true'], ['Save a Copy…', 'true'], ['Discard…', null]])
    expect(buttons(up)).toEqual([['Upload', 'true'], ['Save a Copy…', null], ['Discard…', 'true']])
    for (const name of ['Upload Unknown file', 'Save a Copy Unknown file', 'Upload up', 'Discard up']) await press(name)
    expect([upload.mock.calls, api.copy.mock.calls, entries().length]).toEqual([[], [], 3])
  })

  it('saves a copy, and says what became of it', async () => {
    let answer = (_: unknown) => {}
    api.copy.mockReturnValueOnce(new Promise((r) => { answer = r }))
    await show({})
    expect(said()).toBe('')
    await press('Save a Copy nginx.conf')
    await press('Save a Copy nginx.conf') // the panel is open
    expect(api.copy.mock.calls).toEqual([['e1']])
    await act(async () => { answer({ name: 'mine.conf', problem: NONE }) })
    expect(said()).toBe('Saved as “mine.conf”.')
    api.copy.mockResolvedValueOnce({ name: '', problem: NONE }) // cancelled
    await press('Save a Copy nginx.conf')
    expect(said()).toBe('')
    api.copy.mockResolvedValueOnce({ name: '', problem: { ...NONE, code: 'failed', reason: 'the disk is full' } })
    await press('Save a Copy nginx.conf')
    expect(said()).toBe("Couldn't save the copy: the disk is full.")
    expect(entries()).toHaveLength(1)
  })

  it('asks before it discards, with Cancel as the default', async () => {
    await show({ cut: true }, { id: 'e2', name: 'other' })
    await press('Discard nginx.conf')
    expect(box.querySelectorAll('[role="dialog"]')).toHaveLength(1)
    expect(title()).toBe('Discard your edit of “nginx.conf”?')
    expect(dialog().querySelector('p')!.textContent).toBe(
      `Your changes from ${shownDate(AT / 1000)} are deleted from this Mac. The file on the server stays as it is. This can't be undone. The file on the server may be cut short.`)
    expect(buttons(dialog()).map(([b]) => b)).toEqual(['Cancel', 'Discard Edit'])
    expect(document.activeElement!.textContent).toBe('Cancel')
    expect(dialog().querySelector('.button--destructive')!.textContent).toBe('Discard Edit')
    await press('Cancel')
    expect([title(), api.discard.mock.calls.length]).toEqual(['Edits Not on the Server', 0])

    api.discard.mockResolvedValueOnce({ moved: [], problem: { ...NONE, code: 'failed', reason: "you don't have permission" } })
    await press('Discard nginx.conf')
    await press('Discard Edit')
    expect(dialog().querySelector('[role="alert"]')!.textContent).toBe("Couldn't discard the edit: you don't have permission.")
    await press('Discard Edit')
    expect(api.discard.mock.calls).toEqual([['e1'], ['e1']])
    expect(title()).toBe('Edits Not on the Server')
    await show({ id: 'e2', name: 'other' })
    await press('Discard other')
    expect(dialog().querySelector('p')!.textContent).not.toContain('cut short')
  })

  it('says what lay beside a discarded edit and is in Downloads now, also after the last entry', async () => {
    let answer = (_: unknown) => {}
    api.discard.mockResolvedValueOnce({ moved: ['a', 'b'], problem: NONE })
      .mockResolvedValueOnce({ moved: ['a'], problem: { ...NONE, code: 'failed', reason: 'the disk is full' } })
      .mockReturnValueOnce(new Promise((r) => { answer = r }))
    await show({}, { id: 'e2', name: 'other' })
    await press('Discard nginx.conf')
    await press('Discard Edit')
    expect(said()).toBe('2 other items were beside your edit and are in Downloads now.')
    await show({ id: 'e2', name: 'other' })
    await press('Discard other')
    await press('Discard Edit')
    expect(dialog().querySelector('[role="alert"]')!.textContent).toBe("Couldn't discard the edit: the disk is full. “a” was beside your edit and is in Downloads now.")
    await press('Discard Edit')
    await show() // Go tells of it before it answers
    expect(close).not.toHaveBeenCalled()
    await act(async () => { answer({ moved: ['notes 2.txt'], problem: NONE }) })
    expect([said(), close.mock.calls.length]).toEqual(['“notes 2.txt” was beside your edit and is in Downloads now.', 0])
    await press('Close')
    expect(close).toHaveBeenCalledTimes(1)
  })

  it('goes with its last entry', async () => {
    await show({})
    expect(close).not.toHaveBeenCalled()
    await show()
    expect(close).toHaveBeenCalledTimes(1)
  })
})
