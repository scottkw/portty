// Phase 29 (CRED-02, CRED-03): the question to save, in the real App.
//
// The App mounts with the Wails bridge faked (appHarness); TerminalPanel is a
// stub with a textarea where xterm keeps its own, which also hands the test the
// "link heard" callback.

import { describe, it, expect, vi, afterEach, beforeEach } from 'vitest'
import React, { act } from 'react'

import { mountApp, unmountApp, flush } from './appHarness'
import type { SessionInfo } from '../../wailsjs/go/main/App'

const heard: Record<string, () => void> = {}
vi.mock('../TerminalPanel', () => ({
  TerminalPanel: (p: { sessionId: string; onSSHLink?: () => void }) => {
    heard[p.sessionId] = () => p.onSSHLink?.()
    return React.createElement('textarea', { className: 'xterm-helper-textarea', 'aria-label': `input ${p.sessionId}` })
  },
}))
vi.mock('../WebShareSessionView', () => ({ WebShareSessionView: () => null }))

interface Question { id: string; kinds: string[]; replace: string[] | null }

const ssh = (id: string, name: string): SessionInfo => ({
  id, name, state: 'running', status: 'idle', createdAt: '2026-01-01T00:00:00Z', hostname: '', webEnabled: false,
  viewerCount: 0, workDir: '', ssh: { connectionId: 'c1', name: 'box', server: 'box', link: 'up' },
} as SessionInfo)

const questions: Record<string, Question | null> = {}
let answers: unknown[][] = []
let answer: () => unknown = () => 'done'
let listed = 0

const impl = {
  GetRelayPort: () => 4321,
  ListSessions: () => [ssh('a', 'one'), ssh('b', 'two')],
  ListConnections: () => { listed++; return { hosts: [], configStatus: 'none', saved: [], savedStatus: 'ok', savedPath: '' } },
  SSHSaveQuestion: (id: unknown) => questions[id as string] ?? null,
  AnswerSSHSave: (...args: unknown[]) => { answers.push(args); return answer() },
}

const q = (over: Partial<Question> = {}): Question => ({ id: 'q1', kinds: ['password'], replace: null, ...over })
const saveOne = 'Save the password for “one” in the Keychain on this Mac?'
const banners = () => Array.from(document.querySelectorAll('.banner-stack .banner__message'), (b) => b.textContent)
const banner = () => document.querySelector<HTMLElement>('.banner-stack .banner')!
const button = (name: string) =>
  Array.from(document.querySelectorAll<HTMLButtonElement>('.banner-stack button')).find((b) => (b.getAttribute('aria-label') ?? b.textContent) === name)
const terminal = (id: string) => document.querySelector<HTMLElement>(`[aria-label="input ${id}"]`)!

async function click(el: HTMLElement) {
  await act(async () => { el.click() })
  await flush()
}
/** The session's row in the sidebar: opens its tab, or shows it. */
const row = (name: string) =>
  Array.from(document.querySelectorAll<HTMLButtonElement>('button.sidebar__row')).find((b) => b.textContent?.startsWith(name))!
/** The tab's terminal hears its link again. */
async function hear(id: string) {
  await act(async () => { heard[id]() })
  await flush()
}
async function open(...names: string[]) {
  await mountApp(impl)
  for (const name of names) await click(row(name))
}
async function ask(question: Question = q()) {
  await open('one')
  questions.a = question
  await hear('a')
}

beforeEach(() => {
  delete questions.a
  delete questions.b
  answers = []
  answer = () => 'done'
  listed = 0
})
afterEach(async () => {
  vi.useRealTimers()
  await unmountApp()
  window.history.pushState({}, '', '/')
})

describe('App: the question to save', () => {
  it('shows in the banner stack with no other banner there, and leaves when the question does', async () => {
    await ask()
    expect(banners()).toEqual([saveOne])
    expect(banner().getAttribute('role')).toBe('status')
    expect(banner().className).toContain('banner--info')
    questions.a = null
    await hear('a')
    expect(banners()).toEqual([])
  })

  it('shows the active tab its own question only', async () => {
    await open('one', 'two')
    questions.a = q()
    questions.b = q({ id: 'q2', kinds: ['passphrase'] })
    await hear('a') // the hidden tab
    expect(banners()).toEqual([])
    await hear('b')
    expect(banners()).toEqual(['Save the key passphrase for “two” in the Keychain on this Mac?'])
    await click(row('one'))
    expect(banners()).toEqual([saveOne])
    await click(button('Not Now')!)
    expect(answers).toEqual([['a', false, 'q1', 'not_now']])
    await click(row('two'))
    expect(banners()).toHaveLength(1)
  })

  it('disables its buttons while saving, then says it saved, and leaves after 6 seconds', async () => {
    await ask()
    let finish!: (outcome: string) => void
    answer = () => new Promise((r) => { finish = r })
    vi.useFakeTimers()
    await click(button('Save Password')!)
    for (const name of ['Save Password', 'Never for This Connection', 'Not Now']) {
      expect(button(name)!.getAttribute('aria-disabled')).toBe('true')
    }
    await click(button('Save Password')!)
    expect(answers).toEqual([['a', false, 'q1', 'save']])
    questions.a = null // the service holds no question while it saves
    await hear('a')
    expect(banners()).toEqual([saveOne])

    await act(async () => { finish('saved') })
    await flush()
    expect(banners()).toEqual(['Saved in the Keychain on this Mac.'])
    expect(button('Save Password')).toBeUndefined()
    await hear('a')
    await act(async () => { vi.advanceTimersByTime(5900) })
    expect(banners()).toHaveLength(1)
    await act(async () => { vi.advanceTimersByTime(200) })
    expect(banners()).toEqual([])
  })

  it.each([
    ['locked', "Couldn't save: the Keychain on this Mac is locked. Unlock it, then try again."],
    ['failed', "Couldn't save to the Keychain on this Mac. Nothing was saved."],
  ])('keeps Save after %s', async (outcome, line) => {
    await ask()
    answer = () => outcome
    await click(button('Save Password')!)
    await hear('a')
    expect(banners()).toEqual([line])
    expect(banner().className).toContain('banner--warning')
    await click(button('Save Password')!)
    expect(answers).toHaveLength(2)
  })

  it('sends Never, and reads the connections again so the sheet shows it', async () => {
    await ask()
    const before = listed
    await click(button('Never for This Connection')!)
    expect(answers).toEqual([['a', false, 'q1', 'never']])
    expect(banners()).toEqual([])
    expect(listed).toBeGreaterThan(before)
  })

  it('has no Never on a replacement, and names its dismiss Not Now', async () => {
    await ask(q({ replace: ['password'] }))
    expect(banners()).toEqual(['Replace the saved password for “one” in the Keychain on this Mac?'])
    expect(button('Replace Password')).toBeDefined()
    expect(button('Never for This Connection')).toBeUndefined()
    expect(button('Not Now')!.title).toBe('Not Now')
    await click(button('Not Now')!)
    expect(answers).toEqual([['a', false, 'q1', 'not_now']])
    expect(banners()).toEqual([])
  })

  it('takes no focus, none at a mouse press, and hands held focus to the terminal', async () => {
    await open('one')
    terminal('a').focus()
    questions.a = q()
    await hear('a')
    expect(document.activeElement).toBe(terminal('a'))
    const press = new MouseEvent('mousedown', { bubbles: true, cancelable: true })
    button('Save Password')!.dispatchEvent(press)
    expect(press.defaultPrevented).toBe(true)

    // By keyboard: the button that goes held focus.
    answer = () => 'saved'
    button('Save Password')!.focus()
    await click(button('Save Password')!)
    expect(document.activeElement).toBe(terminal('a'))

    // The banner that goes held focus.
    button('Dismiss')!.focus()
    await click(button('Dismiss')!)
    expect(banners()).toEqual([])
    expect(document.activeElement).toBe(terminal('a'))
  })
})
