// Portty 30 (SFTP-03, SFTP-04): what of a folder wasn't copied, word for word (30-UI-SPEC section 5).

import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { readFileSync } from 'node:fs'

import type { SFTPDetail, SFTPDetails } from '../../wailsjs/go/main/App'

const api = vi.hoisted(() => ({ details: vi.fn() }))
vi.mock('../../wailsjs/go/main/App', () => ({ SFTPTransferDetails: api.details }))
import { TransferDetailsDialog } from '../TransferDetailsDialog'

let root: Root
let box: HTMLDivElement
const close = vi.fn()

beforeEach(() => {
  close.mockReset()
  api.details.mockReset()
  box = document.createElement('div')
  document.body.appendChild(box)
  root = createRoot(box)
})
afterEach(async () => {
  await act(async () => { root.unmount() })
  box.remove()
})

async function show(d: Partial<SFTPDetails>) {
  api.details.mockResolvedValue({ failed: [], skipped: [], moreFailed: 0, moreSkipped: 0, ...d })
  await act(async () => { root.render(<TransferDetailsDialog tab="sftp-1" row={7} name="docs" deleted={0} onClose={close} />) })
}
const dialog = () => box.querySelector<HTMLElement>('[role="dialog"]')!
const groups = () => Array.from(dialog().querySelectorAll('section'), (s) => [
  document.getElementById(s.getAttribute('aria-labelledby')!)!.textContent,
  Array.from(s.querySelectorAll('li'), (l) => Array.from(l.children, (c) => c.textContent)),
  s.querySelector('p')?.textContent,
])
const lines = (n: number, reason: string): SFTPDetail[] => Array.from({ length: n }, (_, i) => ({ path: `sub/${i}`, reason }))

describe('TransferDetailsDialog', () => {
  it('has a title, both groups and one button', async () => {
    await show({ failed: [{ path: 'sub/a', reason: 'the disk is full' }], skipped: [{ path: 'link', reason: "links aren't copied" }, { path: 'b', reason: 'you chose Skip' }] })
    expect(api.details.mock.calls).toEqual([['sftp-1', 7]])
    expect(document.getElementById(dialog().getAttribute('aria-labelledby')!)!.textContent).toBe("“docs”: What Wasn't Copied")
    expect(groups()).toEqual([
      ['Failed', [['sub/a', 'the disk is full']], undefined],
      ['Skipped', [['link', "links aren't copied"], ['b', 'you chose Skip']], undefined],
    ])
    expect(Array.from(dialog().querySelectorAll('button'), (b) => b.textContent)).toEqual(['Close'])
    expect(document.activeElement!.textContent).toBe('Close')
  })

  it.each([['docs', 1, "“docs”: What Wasn't Deleted"], ['', 3, "3 items: What Wasn't Deleted"]])('says so of a delete: %j', async (name, of, title) => {
    api.details.mockResolvedValue({ failed: [{ path: 'sub', reason: "it isn't empty" }], skipped: [], moreFailed: 0, moreSkipped: 0 })
    await act(async () => { root.render(<TransferDetailsDialog tab="sftp-1" row={7} name={name} deleted={of} onClose={close} />) })
    expect(document.getElementById(dialog().getAttribute('aria-labelledby')!)!.textContent).toBe(title)
    expect(groups()).toEqual([['Failed', [['sub', "it isn't empty"]], undefined]])
  })

  it('leaves out a group with nothing in it, and says how many more there are', async () => {
    await show({ skipped: lines(200, 'x'), moreSkipped: 1205 })
    expect(groups().map(([title, all, more]) => [title, (all as unknown[]).length, more])).toEqual([['Skipped', 200, '…and 1,205 more']])
  })

  it('has text that can be selected, and shows names as plain text', async () => {
    await show({ failed: [{ path: '<img src=x>\\n', reason: '<b>x</b>' }] })
    expect(dialog().querySelector('img, b')).toBeNull()
    expect(dialog().textContent).toContain('<img src=x>\\n')
    const rule = readFileSync('src/style.css', 'utf8').match(/\.sftp-details \.dialog__body \{[^}]*\}/)![0]
    expect(rule).toMatch(/[^-]user-select: text/)
  })

  it('closes with its button and with Esc', async () => {
    await show({})
    await act(async () => { dialog().querySelector('button')!.click() })
    await act(async () => { window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', cancelable: true })) })
    expect(close).toHaveBeenCalledTimes(2)
  })

  it('says so when the list can\'t be read', async () => {
    api.details.mockRejectedValue(new Error('gone'))
    await act(async () => { root.render(<TransferDetailsDialog tab="sftp-1" row={7} name="docs" deleted={0} onClose={close} />) })
    expect(dialog().textContent).toContain("Couldn't read the list: gone.")
  })
})
