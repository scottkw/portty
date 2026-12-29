// Portty 30 (SFTP-06): the dialog that moves items to a typed folder, word for word (30-UI-SPEC section 7).

import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'

import { MoveDialog } from '../MoveDialog'

let root: Root
let box: HTMLDivElement
const move = vi.fn<(path: string, left: () => boolean) => Promise<string | null>>()
const close = vi.fn()

beforeEach(() => {
  move.mockReset().mockResolvedValue(null)
  close.mockReset()
  box = document.createElement('div')
  document.body.appendChild(box)
  root = createRoot(box)
})
afterEach(async () => {
  await act(async () => { root.unmount() })
  box.remove()
})

async function show(more: Partial<React.ComponentProps<typeof MoveDialog>> = {}) {
  await act(async () => { root.render(<MoveDialog isOpen name="docs" count={1} path="/var/www" move={move} onClose={close} {...more} />) })
}
const dialog = () => box.querySelector<HTMLFormElement>('[role="dialog"]')!
const title = () => document.getElementById(dialog().getAttribute('aria-labelledby')!)!.textContent
const field = () => dialog().querySelector('input')!
const buttons = () => Array.from(dialog().querySelectorAll('button'))
const error = () => dialog().querySelector('[role="alert"]')
async function type(text: string) {
  await act(async () => {
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(field(), text)
    field().dispatchEvent(new Event('input', { bubbles: true }))
  })
}
const submit = () => act(async () => { dialog().requestSubmit() })

describe('MoveDialog', () => {
  it.each([
    [1, 'Move “docs”', 'Move Item'],
    [3, 'Move 3 Items', 'Move 3 Items'],
    [1200, `Move ${(1200).toLocaleString()} Items`, `Move ${(1200).toLocaleString()} Items`],
  ])('names what it moves: %d', async (count, heading, primary) => {
    await show({ count })
    expect(title()).toBe(heading)
    expect(dialog().querySelector(`label[for="${field().id}"]`)!.textContent).toBe('To folder')
    expect(buttons().map((b) => b.textContent)).toEqual(['Cancel', primary])
    expect(buttons()[1].className).toContain('button--primary')
    expect(document.activeElement).toBe(field())
    expect(field().value.slice(field().selectionStart!, field().selectionEnd!)).toBe('/var/www')
  })

  it('moves to what was typed, once, and closes', async () => {
    let done!: (said: string | null) => void
    move.mockReturnValue(new Promise((r) => { done = r }))
    await show()
    await type('~/new place')
    await submit()
    await submit()
    expect(move).toHaveBeenCalledExactlyOnceWith('~/new place', expect.any(Function))
    expect(field().readOnly).toBe(true)
    expect(buttons().map((b) => b.disabled)).toEqual([false, true])
    expect(close).not.toHaveBeenCalled()
    expect(move.mock.lastCall![1]()).toBe(false)
    await act(async () => { done(null) })
    expect(close).toHaveBeenCalledOnce()
  })

  // A disk that no longer answers must not hold the window.
  it.each([
    ['Cancel', () => buttons()[0].click()],
    ['Esc', () => window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))],
  ])('closes while it moves, and leaves the rest to the pane: %s', async (_how, leave) => {
    let done!: (said: string | null) => void
    move.mockReturnValue(new Promise((r) => { done = r }))
    close.mockImplementation(() => root.render(null))
    await show()
    await type('~/x')
    await submit()
    await act(async () => { leave() })
    expect(dialog()).toBeNull()
    expect(move.mock.lastCall![1]()).toBe(true)
    await act(async () => { done('There is no folder “~/x”.') })
    expect(close).toHaveBeenCalledOnce() // by now it could be another dialog's
  })

  it.each(['There is no folder “~/nope”.', "A folder can't be moved into itself."])('stays with what is wrong under the field: %s', async (text) => {
    move.mockResolvedValue(text)
    await show()
    await type('~/nope')
    await submit()
    expect(error()!.textContent).toBe(text)
    expect(field().getAttribute('aria-describedby')).toBe(error()!.id)
    expect(field().getAttribute('aria-invalid')).toBe('true')
    expect(document.activeElement).toBe(field())
    expect(field().value).toBe('~/nope')
    expect(close).not.toHaveBeenCalled()
    await type('~/n')
    expect(error()).toBeNull()
  })

  it('closes without a move for Cancel, Esc, an empty path and the folder they are in', async () => {
    await show()
    await act(async () => { buttons()[0].click() })
    await act(async () => { window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' })) })
    await submit()
    await type('')
    await submit()
    expect(close).toHaveBeenCalledTimes(4)
    expect(move).not.toHaveBeenCalled()
  })

  it('keeps what was typed while another dialog is in front', async () => {
    await show()
    await type('~/half')
    await show({ isOpen: false })
    expect(dialog()).toBeNull()
    await show()
    expect(field().value).toBe('~/half')
    expect(document.activeElement).toBe(field())
  })

  it('takes no held Return', async () => {
    await show()
    const key = new KeyboardEvent('keydown', { key: 'Enter', repeat: true, bubbles: true, cancelable: true })
    await act(async () => { field().dispatchEvent(key) })
    expect(key.defaultPrevented).toBe(true)
  })
})
