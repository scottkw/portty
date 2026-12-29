// Portty 30-07 (SFTP-08): the permissions of items on the server, word for word (30-UI-SPEC section 7).

import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'

import type { SFTPItem } from '../../wailsjs/go/main/App'
import { PermissionsDialog } from '../PermissionsDialog'

let root: Root
let box: HTMLDivElement
const change = vi.fn<(set: number, clear: number, left: () => boolean) => Promise<string | null>>()
const changes = () => change.mock.calls.map((c) => c.slice(0, 2))
const close = vi.fn()

beforeEach(() => {
  change.mockReset().mockResolvedValue(null)
  close.mockReset()
  box = document.createElement('div')
  document.body.appendChild(box)
  root = createRoot(box)
})
afterEach(async () => {
  await act(async () => { root.unmount() })
  box.remove()
})

const item = (mode: number, kind = 'file', name = 'a.txt'): SFTPItem => ({ id: 1, name, kind, exact: true, size: 1, time: 1, mode })
async function show(items: SFTPItem[], more: { links?: number; isOpen?: boolean } = {}) {
  await act(async () => { root.render(<PermissionsDialog isOpen items={items} links={0} change={change} onClose={close} {...more} />) })
}
const dialog = () => box.querySelector<HTMLFormElement>('[role="dialog"]')!
const title = () => document.getElementById(dialog().getAttribute('aria-labelledby')!)!.textContent
const boxes = () => Array.from(dialog().querySelectorAll<HTMLInputElement>('input[type="checkbox"]'))
/** Every box as ls writes it, a dash that is mixed as ?. */
const shown = () => boxes().map((b, i) => (b.indeterminate ? '?' : b.checked ? 'rwx'[i % 3] : '-')).join('')
const named = (name: string) => boxes().find((b) => b.getAttribute('aria-label') === name)!
const field = () => dialog().querySelector<HTMLInputElement>('input[type="text"]')!
const captions = () => Array.from(dialog().querySelectorAll('.sftp-permissions__captions span'), (p) => p.textContent)
const buttons = () => Array.from(dialog().querySelectorAll('button'))
const error = () => dialog().querySelector('[role="alert"]')?.textContent
const toggle = (name: string) => act(async () => { named(name).click() })
async function type(text: string) {
  await act(async () => {
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(field(), text)
    field().dispatchEvent(new Event('input', { bubbles: true }))
  })
}
const submit = () => act(async () => { dialog().requestSubmit() })

describe('PermissionsDialog', () => {
  it('names the item, its boxes and its number', async () => {
    await show([item(0o755)])
    expect(title()).toBe('Permissions for “a.txt”')
    expect(boxes().map((b) => b.getAttribute('aria-label'))).toEqual(
      ['Owner', 'Group', 'Everyone'].flatMap((who) => ['read', 'write', 'execute'].map((what) => `${who}, ${what}`)))
    expect(dialog().querySelector(`label[for="${field().id}"]`)!.textContent).toBe('Number')
    for (const text of ['Read', 'Write', 'Execute', 'Owner', 'Group', 'Everyone']) expect(dialog().textContent).toContain(text)
    expect([shown(), field().value]).toEqual(['rwxr-xr-x', '755'])
    expect(buttons().map((b) => [b.textContent, b.disabled])).toEqual([['Cancel', false], ['Change Permissions', true]])
    expect(buttons()[1].className).toContain('button--primary')
    expect(captions()).toEqual([])
  })

  it('lets boxes and number follow each other', async () => {
    await show([item(0o755)])
    await toggle('Group, write')
    expect([shown(), field().value]).toEqual(['rwxrwxr-x', '775'])
    await type('640')
    expect(shown()).toBe('rw-r-----')
    await type('007')
    expect(shown()).toBe('------rwx')
    await toggle('Everyone, read')
    expect(field().value).toBe('003')
  })

  it('sends only what was touched, once', async () => {
    let done!: (said: string | null) => void
    change.mockReturnValue(new Promise((r) => { done = r }))
    await show([item(0o644)])
    await toggle('Owner, execute')
    await toggle('Everyone, read')
    await submit()
    await submit()
    expect(changes()).toEqual([[0o100, 0o004]])
    expect(buttons().map((b) => b.disabled)).toEqual([false, true])
    await toggle('Owner, read')
    expect(shown()).toBe('rwxr-----')
    expect(close).not.toHaveBeenCalled()
    expect(change.mock.lastCall![2]()).toBe(false)
    await act(async () => { done(null) })
    expect(close).toHaveBeenCalledOnce()
  })

  it.each([
    ['Cancel', () => buttons()[0].click()],
    ['Esc', () => window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))],
  ])('closes while it saves, and leaves the rest to the pane: %s', async (_how, leave) => {
    let done!: (said: string | null) => void
    change.mockReturnValue(new Promise((r) => { done = r }))
    close.mockImplementation(() => root.render(null))
    await show([item(0o644)])
    await toggle('Owner, execute')
    await submit()
    await act(async () => { leave() })
    expect(dialog()).toBeNull()
    expect(change.mock.lastCall![2]()).toBe(true)
    await act(async () => { done('no') })
    expect(close).toHaveBeenCalledOnce()
  })

  it('means all nine with a number', async () => {
    await show([item(0o640)])
    await type('600')
    await submit()
    expect(changes()).toEqual([[0o600, 0o177]])
  })

  it('shows a dash where they differ, and leaves it alone unless it is touched', async () => {
    await show([item(0o755, 'file', 'a'), item(0o644, 'file', 'b')])
    expect(title()).toBe('Permissions for 2 Items')
    expect([shown(), field().value, field().placeholder]).toEqual(['rw?r-?r-?', '', 'Mixed'])
    expect(boxes().map((b) => b.getAttribute('aria-checked'))).toEqual([null, null, 'mixed', null, null, 'mixed', null, null, 'mixed'])
    await toggle('Group, write')
    expect([shown(), field().value]).toEqual(['rw?rw?r-?', ''])
    await toggle('Owner, execute')
    expect(shown()).toBe('rwxrw?r-?')
    await submit()
    expect(changes()).toEqual([[0o120, 0]])
  })

  it('takes a number for all of them', async () => {
    await show([item(0o755), item(0o644)])
    await type('7')
    await type('')
    expect([buttons()[1].disabled, field().value]).toEqual([true, ''])
    await type('755')
    expect(shown()).toBe('rwxr-xr-x')
    await submit()
    expect(changes()).toEqual([[0o755, 0o022]])
  })

  it('is off again when nothing differs any more', async () => {
    await show([item(0o644)])
    await toggle('Owner, execute')
    expect(buttons()[1].disabled).toBe(false)
    await toggle('Owner, execute')
    expect(buttons()[1].disabled).toBe(true)
    await type('600')
    await type('644')
    expect(buttons()[1].disabled).toBe(true)
  })

  it.each(['8', '7a', '0755', '1755', ' 75'])('says at once what a number is: %s', async (text) => {
    await show([item(0o644)])
    await type(text)
    expect(error()).toBe('Enter three digits from 0 to 7.')
    expect(field().getAttribute('aria-invalid')).toBe('true')
    expect(shown()).toBe('rw-r--r--')
    await submit()
    expect(change).not.toHaveBeenCalled()
  })

  it('waits with that for a number that is only begun, and a box ends it', async () => {
    await show([item(0o644)])
    await type('75')
    expect([error(), shown()]).toEqual([undefined, 'rw-r--r--'])
    await submit()
    expect([error(), document.activeElement]).toEqual(['Enter three digits from 0 to 7.', field()])
    await type('')
    expect(error()).toBeUndefined()
    await submit()
    expect(error()).toBe('Enter three digits from 0 to 7.')
    await toggle('Owner, execute')
    expect([error(), field().value]).toEqual([undefined, '744'])
    expect(change).not.toHaveBeenCalled()
  })

  const FOLDER = ['For a folder, Execute means opening it.', "Items inside the folders aren't changed."]
  it.each<[string, SFTPItem[], number, string[]]>([
    ['a folder', [item(0o755, 'folder')], 0, FOLDER],
    ['one link beside it', [item(0o644)], 1, ['1 link is left out.']],
    ['setuid', [item(0o4755)], 0, ['Special bits stay as they are.']],
    ['setgid', [item(0o2755)], 0, ['Special bits stay as they are.']],
    ['all', [item(0o644), item(0o1777, 'folder')], 1200, [...FOLDER, `${(1200).toLocaleString()} links are left out.`, 'Special bits stay as they are.']],
  ])('says what applies: %s', async (_what, items, links, texts) => {
    await show(items, { links })
    expect(captions()).toEqual(texts)
  })

  it('never sends a special bit', async () => {
    await show([item(0o4755)])
    expect(field().value).toBe('755')
    await type('700')
    await submit()
    expect(changes()).toEqual([[0o700, 0o077]])
  })

  it('stays with what went wrong, and can try again', async () => {
    change.mockResolvedValue("Couldn't change “a.txt”: you don't have permission.")
    await show([item(0o644)])
    await toggle('Owner, execute')
    await submit()
    expect(error()).toBe("Couldn't change “a.txt”: you don't have permission.")
    expect([close.mock.calls.length, shown(), buttons()[1].disabled]).toEqual([0, 'rwxr--r--', false])
    change.mockResolvedValue(null)
    await submit()
    expect(changes()).toEqual([[0o100, 0], [0o100, 0]])
    expect(close).toHaveBeenCalledOnce()
  })

  it('changes nothing with Cancel, Esc or a held Return, and keeps its boxes behind another dialog', async () => {
    await show([item(0o644)])
    await toggle('Owner, execute')
    const key = new KeyboardEvent('keydown', { key: 'Enter', repeat: true, bubbles: true, cancelable: true })
    await act(async () => { field().dispatchEvent(key) })
    expect(key.defaultPrevented).toBe(true)
    await show([item(0o644)], { isOpen: false })
    expect(dialog()).toBeNull()
    await show([item(0o644)])
    expect(shown()).toBe('rwxr--r--')
    await act(async () => { buttons()[0].click() })
    await act(async () => { window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' })) })
    expect(close).toHaveBeenCalledTimes(2)
    expect(change).not.toHaveBeenCalled()
  })
})
