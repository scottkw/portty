// Portty 31 (FILE-05): the question about a file that changed on the server, word for word (31-UI-SPEC section 6).

import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'

import type { SFTPEditQuestion } from '../../wailsjs/go/main/App'
import { shownDate } from '../../lib/fileList'
import { EditQuestionDialog, answerProblem, changedOnServer } from '../EditQuestionDialog'

const NONE = { code: '', reason: '', name: '' }
const question = (q: Partial<SFTPEditQuestion>): SFTPEditQuestion => ({
  id: 1, kind: 'changed', why: '', server: { size: 4000, time: 1_700_000_000 }, mine: { size: 5_200_000, time: 1_760_000_000 }, problem: NONE, ...q,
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
  await act(async () => { root.render(<EditQuestionDialog ask={changedOnServer(name, whole)} problem={answerProblem(whole.problem)} busy={busy} onAnswer={answer} />) })
}
const dialog = () => box.querySelector<HTMLElement>('[role="dialog"]')!
const paragraphs = () => Array.from(dialog().querySelectorAll('p'), (p) => p.textContent)
const buttons = () => Array.from(dialog().querySelectorAll('button'))
const click = (name: string, detail = 1) => act(async () => {
  buttons().find((b) => b.textContent === name)!.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, detail }))
})

const FIRST = 'It was changed there after you opened it. Your edit is safe on this Mac.'
const FACTS = `On the server: 4 KB, modified ${shownDate(1_700_000_000)}Yours: 5.2 MB, edited ${shownDate(1_760_000_000)}`

describe('EditQuestionDialog: changed on the server', () => {
  it('says what is where, and what each button does', async () => {
    await show()
    expect(document.getElementById(dialog().getAttribute('aria-labelledby')!)!.textContent).toBe('“nginx.conf” changed on the server')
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
  it.each([[{}], [{ why: 'not_utf8' }], [{ problem: { ...NONE, code: 'server', reason: 'no' } }]])('has Cancel as the default, and nothing else: %j', async (q) => {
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
