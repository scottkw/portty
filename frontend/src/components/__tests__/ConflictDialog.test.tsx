// Portty 30 (SFTP-05): the question about a name that exists, word for word (30-UI-SPEC section 6).

import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'

import type { SFTPConflict } from '../../wailsjs/go/main/App'
import { shownDate } from '../../lib/fileList'
import { ConflictDialog } from '../ConflictDialog'

const conflict = (c: Partial<SFTPConflict>): SFTPConflict => ({
  id: 1, case: 'file', all: false, name: 'report.pdf', new: 'report.pdf', folder: 'docs', keepBoth: 'report 2.pdf',
  now: { size: 4000, time: 1_700_000_000 }, then: { size: 5_200_000, time: 1_760_000_000 },
  sameName: false, link: '', owner: false, gap: '', ...c,
})

let root: Root
let box: HTMLDivElement
const answer = vi.fn()

beforeEach(() => {
  answer.mockReset()
  box = document.createElement('div')
  document.body.appendChild(box)
  root = createRoot(box)
})
afterEach(async () => {
  await act(async () => { root.unmount() })
  box.remove()
})

async function show(c: Partial<SFTPConflict>) {
  await act(async () => { root.render(<ConflictDialog conflict={conflict(c)} onAnswer={answer} />) })
}
const dialog = () => box.querySelector<HTMLElement>('[role="dialog"]')!
const paragraphs = () => Array.from(dialog().querySelectorAll('p'), (p) => p.innerText ?? p.textContent)
const buttons = () => Array.from(dialog().querySelectorAll('button'))
const names = () => buttons().map((b) => b.textContent)
const click = (name: string, detail = 1) => act(async () => {
  buttons().find((b) => b.textContent === name)!.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, detail }))
})

const FACTS = `There now: 4 KB, modified ${shownDate(1_700_000_000)}New: 5.2 MB, modified ${shownDate(1_760_000_000)}`
const KEEP = 'Keep Both saves the new one as “report 2.pdf”.'
const CASES: [string, Partial<SFTPConflict>, string[], string[]][] = [
  ['file on file', {}, [FACTS, KEEP], ['Cancel', 'Skip', 'Keep Both', 'Replace']],
  ['folder on folder', { case: 'folder', name: 'docs', keepBoth: 'docs 2' },
    ['Merge puts the new items into the folder that is there. Nothing in it is removed, and Portty asks before it replaces a file. Keep Both saves the new folder as “docs 2”.'],
    ['Cancel', 'Skip', 'Keep Both', 'Merge']],
  ['file on folder', { case: 'file_on_folder' },
    ["A folder has this name, so a file can't replace it. Keep Both saves the file as “report 2.pdf”."], ['Cancel', 'Skip', 'Keep Both']],
  ['folder on file', { case: 'folder_on_file', name: 'docs', keepBoth: 'docs 2' },
    ["A file has this name, so a folder can't replace it. Keep Both saves the folder as “docs 2”."], ['Cancel', 'Skip', 'Keep Both']],
  ['on a link', { case: 'link' },
    ["A link has this name, and Portty can't replace it. Keep Both saves the new one as “report 2.pdf”."], ['Cancel', 'Skip', 'Keep Both']],
  ['on a pipe', { case: 'other' },
    ["Something other than a file or folder has this name, so Portty can't replace it. Keep Both saves the new one as “report 2.pdf”."], ['Cancel', 'Skip', 'Keep Both']],
  ['a name that differs in capitals', { name: 'Report.pdf', sameName: true },
    [FACTS, KEEP, 'This disk treats “report.pdf” and “Report.pdf” as the same name.'], ['Cancel', 'Skip', 'Keep Both', 'Replace']],
  ['a link on the server', { link: '/srv/real.pdf' },
    [FACTS, KEEP, "It's a link to “/srv/real.pdf”. Replace changes that file and keeps the link."], ['Cancel', 'Skip', 'Keep Both', 'Replace']],
  ['a link on the Mac', { link: 'mac' },
    [FACTS, KEEP, "It's a link. Replace puts the new file in its place; the file it points to isn't changed."], ['Cancel', 'Skip', 'Keep Both', 'Replace']],
  ["somebody else's file and no swap", { owner: true, gap: '.report.pdf.x1.portty-part' },
    [FACTS, KEEP, 'It belongs to another user on the server. The new file will belong to you.',
      "This server can't swap a file in one step. While it's replaced, “report.pdf” is missing for a moment. If the connection breaks right then, the new file is still there as “.report.pdf.x1.portty-part”."],
    ['Cancel', 'Skip', 'Keep Both', 'Replace Anyway']],
]

describe('ConflictDialog', () => {
  it.each(CASES)('%s', async (_name, c, texts, all) => {
    await show(c)
    const whole = conflict(c)
    expect(document.getElementById(dialog().getAttribute('aria-labelledby')!)!.textContent).toBe(`“${whole.name}” already exists in “docs”`)
    expect(paragraphs()).toEqual(texts)
    expect(names()).toEqual(all)
  })

  // Nothing is replaced by a Return that was meant for something else.
  it.each(CASES)('%s: Skip is the default, and nothing else', async (_name, c) => {
    await show(c)
    expect(document.activeElement!.textContent).toBe('Skip')
    expect(buttons().filter((b) => b.classList.contains('button--primary')).map((b) => b.textContent)).toEqual(['Skip'])
    expect(buttons().every((b) => b.type === 'button')).toBe(true) // no form that Return submits
    expect(dialog().closest('form')).toBeNull()
  })

  it('answers with what was pressed', async () => {
    await show({})
    for (const name of ['Cancel', 'Skip', 'Keep Both', 'Replace']) await click(name)
    await show({ case: 'folder' })
    await click('Merge')
    await show({ gap: 'x' })
    await click('Replace Anyway')
    expect(answer.mock.calls).toEqual(['cancel', 'skip', 'keep_both', 'replace', 'merge', 'replace'].map((a) => [a, false]))
  })

  it.each(CASES)('%s: has Apply to all when it is offered, off', async (_name, c) => {
    await show(c)
    expect(dialog().querySelector('input')).toBeNull()
    await show({ ...c, all: true })
    const check = dialog().querySelector<HTMLInputElement>('.settings-check input[type="checkbox"]')!
    expect(check.closest('label')!.textContent).toBe('Apply to all')
    expect(check.checked).toBe(false)
    await act(async () => { check.click() })
    await click('Keep Both')
    await act(async () => { check.click() })
    await click('Skip')
    expect(answer.mock.calls).toEqual([['keep_both', true], ['skip', false]])
  })

  it('answers only once to a double-click, and never to a held key', async () => {
    await show({})
    await click('Replace', 2) // the second click of one that answered the question before
    expect(answer).not.toHaveBeenCalled()
    const held = new KeyboardEvent('keydown', { key: 'Enter', repeat: true, bubbles: true, cancelable: true })
    document.activeElement!.dispatchEvent(held)
    expect(held.defaultPrevented).toBe(true)
  })

  it('cancels with Esc', async () => {
    await show({})
    await act(async () => { window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', cancelable: true })) })
    expect(answer.mock.calls).toEqual([['cancel', false]])
  })

  it('shows names as plain text', async () => {
    await show({ name: '<img src=x>\\n\\u202E', keepBoth: '<b>2</b>', link: '<i>t</i>' })
    expect(dialog().querySelector('img, b, i')).toBeNull()
    expect(dialog().textContent).toContain('“<img src=x>\\n\\u202E” already exists')
  })
})
