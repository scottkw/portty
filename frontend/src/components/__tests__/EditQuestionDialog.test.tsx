// Portty 31 (FILE-05, FILE-06): the questions about an upload, word for word (31-UI-SPEC section 6).

import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'

import type { SFTPEdit, SFTPEditQuestion } from '../../wailsjs/go/main/App'
import { shownDate } from '../../lib/fileList'
import { EditQuestionDialog, answerProblem, openAsk, uploadAsk } from '../EditQuestionDialog'

const NONE = { code: '', reason: '', name: '' }
const question = (q: Partial<SFTPEditQuestion>): SFTPEditQuestion => ({
  id: 1, kind: 'changed', cause: '', folder: '', why: '', server: { size: 4000, time: 1_700_000_000 }, mine: { size: 5_200_000, time: 1_760_000_000 }, problem: NONE, ...q,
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

async function show(q: Partial<SFTPEditQuestion> = {}, busy = false, name = 'nginx.conf') {
  const whole = question(q)
  await act(async () => { root.render(<EditQuestionDialog ask={uploadAsk(name, whole)} problem={answerProblem(whole.problem)} busy={busy} onAnswer={answer} />) })
}
const dialog = () => box.querySelector<HTMLElement>('[role="dialog"]')!
const paragraphs = () => Array.from(dialog().querySelectorAll('p'), (p) => p.textContent)
const title = () => document.getElementById(dialog().getAttribute('aria-labelledby')!)!.textContent
const buttons = () => Array.from(dialog().querySelectorAll('button'))
const click = (name: string, detail = 1) => act(async () => {
  buttons().find((b) => b.textContent === name)!.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, detail }))
})

const FIRST = 'It was changed there after you opened it. Your edit is safe on this Mac.'
const FACTS = `On the server: 4 KB, modified ${shownDate(1_700_000_000)}Yours: 5.2 MB, edited ${shownDate(1_760_000_000)}`

describe('EditQuestionDialog: changed on the server', () => {
  it('says what is where, and what each button does', async () => {
    await show()
    expect(title()).toBe('“nginx.conf” changed on the server')
    expect(document.getElementById(dialog().getAttribute('aria-describedby')!)!.textContent).toContain(FIRST)
    expect(paragraphs()).toEqual([FIRST, FACTS, "Get Server's Version opens what is there now and puts yours in your Downloads folder."])
    expect(buttons().map((b) => b.textContent)).toEqual(['Cancel', "Get Server's Version", 'Overwrite'])
  })

  it.each([
    ['too_large', "it's too large"], ['text_too_large', "it's too large"], ['not_viewable', "it isn't text"], ['not_utf8', "it isn't UTF-8 text"],
    ['mixed_lines', 'it mixes line endings'], ['long_line', 'it has a very long line'],
  ])('offers no version that this editor cannot open: %s', async (why, words) => {
    await show({ why })
    expect(paragraphs()).toEqual([FIRST, FACTS, `Portty can't open the server's version here: ${words}. Download it to look at it.`])
    expect(buttons().map((b) => b.textContent)).toEqual(['Cancel', 'Overwrite'])
  })

  // Nothing is overwritten or replaced by a Return that was meant for the text.
  it.each([[{}], [{ why: 'not_utf8' }], [{ problem: { ...NONE, code: 'server', reason: 'no' } }], [{ kind: 'gone' }], [{ kind: 'into', cause: 'owner' }]])('has Cancel as the default, and nothing else: %j', async (q) => {
    await show(q)
    expect(document.activeElement!.textContent).toBe('Cancel')
    expect(buttons().filter((b) => b.classList.contains('button--primary')).map((b) => b.textContent)).toEqual(['Cancel'])
    expect(buttons().every((b) => b.type === 'button')).toBe(true)
    expect(dialog().closest('form')).toBeNull()
    const held = new KeyboardEvent('keydown', { key: 'Enter', repeat: true, bubbles: true, cancelable: true })
    document.activeElement!.dispatchEvent(held)
    expect(held.defaultPrevented).toBe(true)
    await act(async () => { window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', cancelable: true })) })
    expect(answer.mock.calls).toEqual([['cancel']])
  })

  it('answers with what was pressed, and only once', async () => {
    await show()
    for (const name of ['Cancel', "Get Server's Version", 'Overwrite']) await click(name)
    expect(answer.mock.calls).toEqual([['cancel'], ['server'], ['overwrite']])
    answer.mockReset()
    for (const name of ['Cancel', "Get Server's Version", 'Overwrite']) await click(name, 2) // the second click of a double-click
    expect(answer).not.toHaveBeenCalled()
    await show({}, true)
    expect(buttons().map((b) => b.getAttribute('aria-disabled'))).toEqual([null, 'true', 'true'])
    for (const name of ["Get Server's Version", 'Overwrite', 'Cancel']) await click(name) // the way out stays open
    expect(answer.mock.calls).toEqual([['cancel']])
  })

  it.each([
    ['server', "you don't have permission", "Couldn't get the server's version: you don't have permission. Your version is unchanged."],
    ['downloads', 'the disk is full', "Couldn't put your version in Downloads: the disk is full. Nothing was changed."],
  ])('says why nothing changed: %s', async (code, reason, words) => {
    await show()
    expect(dialog().querySelector('[role="alert"]')).toBeNull()
    await show({ problem: { ...NONE, code, reason } })
    expect(dialog().querySelector('[role="alert"]')!.textContent).toBe(words)
    expect(buttons()).toHaveLength(3)
  })

  it('shows a name as plain text', async () => {
    await show({}, false, '<img src=x>')
    expect(dialog().querySelector('img')).toBeNull()
    expect(dialog().textContent).toContain('“<img src=x>” changed')
  })
})

describe('EditQuestionDialog: gone from the server', () => {
  it('offers to make it again', async () => {
    await show({ kind: 'gone' })
    expect(title()).toBe('“nginx.conf” is no longer on the server')
    expect(paragraphs()).toEqual(['It was deleted, renamed or moved after you opened it. Your edit is safe on this Mac.'])
    expect(buttons().map((b) => b.textContent)).toEqual(['Cancel', 'Create It Again'])
    await click('Create It Again')
    expect(answer.mock.calls).toEqual([['create']])
  })
})

describe("EditQuestionDialog: can't be swapped", () => {
  it.each([
    ['owner', 'The file belongs to another user or group, and a new file would belong to you.'],
    ['folder', "You can't add files to “conf.d”, so Portty can't put a new file in place."],
    ['no_swap', "This server can't swap a file in one step."],
  ])('says why, and what a drop would do: %s', async (cause, first) => {
    await show({ kind: 'into', cause, folder: 'conf.d' })
    expect(title()).toBe('Write into “nginx.conf”?')
    expect(paragraphs()).toEqual([
      first,
      'Portty can write into the existing file instead. If the connection drops while it writes, the file on the server stays cut short until you save again. Your edit stays on this Mac.',
      'Portty asks this once, until you close the file.',
    ])
    expect(buttons().map((b) => b.textContent)).toEqual(['Cancel', 'Write into File'])
    await click('Write into File')
    expect(answer.mock.calls).toEqual([['into']])
  })
})

describe('EditQuestionDialog: opening a file that has an edit', () => {
  const kept = (e: Partial<SFTPEdit> = {}) => ({ id: 'e1', edited: 1_760_000_000_000, unreadable: '', ...e }) as SFTPEdit
  const ask = (...list: SFTPEdit[]) =>
    act(async () => { root.render(<EditQuestionDialog key={list.length} ask={openAsk('nginx.conf', list)} problem="" busy={false} onAnswer={answer} />) })

  it('opens the one edit by default, which changes nothing', async () => {
    await ask(kept())
    expect(title()).toBe("“nginx.conf” has an edit that isn't on the server")
    expect(paragraphs()).toEqual([
      `It was kept on this Mac on ${shownDate(1_760_000_000)}. Open it to go on where you stopped. To start from the server's version, discard the edit first.`])
    expect(buttons().map((b) => [b.textContent, b.classList.contains('button--primary')])).toEqual([['Cancel', false], ['Open My Edit', true]])
    expect(document.activeElement!.textContent).toBe('Open My Edit')
    await act(async () => { window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', cancelable: true })) })
    await click('Open My Edit')
    expect(answer.mock.calls).toEqual([['cancel'], ['open']])
  })

  it.each([
    [[kept(), kept({ id: 'e2' })], 'There are 2 edits. Upload or discard them until one is left.'],
    [[kept({ unreadable: 'what Portty noted about it is damaged' })], "Portty can't read the copy kept on this Mac: what Portty noted about it is damaged."],
  ])('shows them all when it is not that simple: %#', async (list, words) => {
    await ask(...list)
    expect(paragraphs()).toEqual([words])
    expect(buttons().map((b) => [b.textContent, b.classList.contains('button--primary')])).toEqual([['Cancel', true], ['Show…', false]])
    expect(document.activeElement!.textContent).toBe('Cancel')
    await click('Show…')
    expect(answer.mock.calls).toEqual([['show']])
  })
})
