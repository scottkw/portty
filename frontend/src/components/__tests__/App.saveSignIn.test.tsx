// Phase 29 (CRED-02, CRED-03): the question to save, in the real App.
//
// The App mounts with the Wails bridge faked (appHarness); TerminalPanel is a
// stub with a textarea where xterm keeps its own, which also hands the test the
// "link heard" callback.

import { describe, it, expect, vi, afterEach, beforeEach } from 'vitest'
import React, { act } from 'react'

import { mountApp, unmountApp, flush, wailsEvents } from './appHarness'
import type { SessionInfo } from '../../wailsjs/go/main/App'

const heard: Record<string, () => void> = {}
vi.mock('../TerminalPanel', () => ({
  TerminalPanel: (p: { sessionId: string; onSSHLink?: () => void }) => {
    heard[p.sessionId] = () => p.onSSHLink?.()
    return React.createElement('textarea', { className: 'xterm-helper-textarea', 'aria-label': `input ${p.sessionId}` })
  },
}))
const peerHeard: Record<string, () => void> = {}
vi.mock('../WebShareSessionView', () => ({
  WebShareSessionView: (p: { sessionId: string; onSSHLink?: () => void }) => {
    peerHeard[p.sessionId] = () => p.onSSHLink?.()
    return React.createElement('textarea', { className: 'xterm-helper-textarea', 'aria-label': `input ${p.sessionId}` })
  },
}))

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

describe('App: the question to save on the other Mac', () => {
  const peer = { hostname: 'studio.tail1.ts.net', dnsName: 'studio.tail1.ts.net', reachable: true, sessions: [{ id: 'p1', name: 'Remote box', status: 'idle', url: '' }] }
  let asked: unknown[][] = []

  async function openPeer(question: Question) {
    asked = []
    await mountApp({
      ...impl,
      ListSessions: () => [],
      GetRemoteSessionsWithMeta: () => [peer],
      ConnectPeerSession: (host: unknown, id: unknown) => ({ sessionId: id, name: 'Remote box', host: 'studio.tail1.ts.net', url: `https://${host}:7444/sessions/${id}?cap=C`, errorCode: '' }),
      SSHSaveQuestion: (...args: unknown[]) => { asked.push(args); return question },
    })
    await click(row('Remote box'))
    await act(async () => { peerHeard.p1() })
    await flush()
  }

  it('names the other Mac, and Never and Save go there', async () => {
    await openPeer(q())
    expect(asked).toEqual([['p1', true]])
    expect(banners()).toEqual(['Save the password for “Remote box” in the Keychain on studio, the Mac running this tab?'])
    await click(button('Never for This Connection')!)
    expect(answers).toEqual([['p1', true, 'q1', 'never']])
    expect(banners()).toEqual([])
  })

  it.each([
    ['saved', 'Saved in the Keychain on studio.'],
    ['unreachable', "Couldn't reach studio, so nothing was saved."],
    ['ssh: secret hunter2 rejected', "Couldn't save to the Keychain on studio. Nothing was saved."],
  ])('says %s in its own words', async (outcome, line) => {
    await openPeer(q())
    answer = () => outcome
    await click(button('Save Password')!)
    expect(banners()).toEqual([line])
    expect(document.body.textContent).not.toContain('hunter2')
  })
})

// Phase 30 (SFTP-12): the app itself asks for an SFTP tab; the service never hears of it.
describe('App: the question to save of an SFTP tab', () => {
  const folder = { id: 1, path: '~', name: 'me', up: 'Users', more: false, unusable: 0, select: 0, missing: '', items: [] }
  let question: Question | null = null
  const list = (side: string) => document.querySelector<HTMLElement>(`[role="listbox"][aria-label$="on ${side}"]`)!
  const tell = async (event: string, data: unknown) => {
    await act(async () => { wailsEvents.get(event)!(data) })
    await flush()
  }

  async function openSFTP(over: Record<string, (...args: unknown[]) => unknown> = {}) {
    question = null
    await mountApp({
      ...impl,
      ListConnections: () => ({ hosts: ['shop'], configStatus: 'ok', saved: [], savedStatus: 'ok', savedPath: '' }),
      OpenSFTPTab: () => ({ id: 'sftp-1', server: 'www@shop', port: 0, error: '', detail: '' }),
      SFTPState: () => ({ tab: 'sftp-1', link: 'up', error: '', said: '', reason: '', server: 'www@shop', port: 0, notice: '', question: null,
        transfers: { rows: 0, done: 0, failed: 0, retry: 0, stopped: 0, unfinished: 0, bytes: 0, size: 0, speed: 0 }, conflict: null, count: null, macGot: 0, serverGot: 0 }),
      OpenSFTPFolder: () => ({ folder, problem: { code: '', reason: '', name: '' } }),
      SFTPSaveQuestion: (tab: unknown) => (tab === 'sftp-1' && question) || { id: '', kinds: null, replace: null },
      AnswerSFTPSave: (...args: unknown[]) => { answers.push(args); return answer() },
      SSHSaveQuestion: () => { throw new Error('the service was asked') },
      ...over,
    })
    const shop = Array.from(document.querySelectorAll<HTMLElement>('button[data-row-key]')).find((b) => b.textContent?.startsWith('shop'))!
    await act(async () => { shop.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true })) })
    await click(Array.from(document.querySelectorAll<HTMLElement>('[role="menuitem"]')).find((i) => i.textContent === 'Open SFTP')!)
  }

  it('shows while the tab is in front, with its name, and goes with the question', async () => {
    await openSFTP()
    question = q()
    await tell('sftp:save', 'sftp-1')
    expect(banners()).toEqual(['Save the password for “shop” in the Keychain on this Mac?'])
    await click(row('one'))
    expect(banners()).toEqual([])
    await click(document.querySelector<HTMLElement>('[role="tab"][aria-label="shop, SFTP"]')!)
    expect(banners()).toHaveLength(1)
    question = null
    await tell('sftp:save', 'sftp-1')
    expect(banners()).toEqual([])
    await tell('sftp:save', 'sftp-9') // no such tab
    expect(banners()).toEqual([])
  })

  it('answers in the app, and gives the focus back to the active pane', async () => {
    await openSFTP()
    for (const side of ['This Mac', 'www@shop']) {
      question = q({ id: side })
      await tell('sftp:save', 'sftp-1')
      await act(async () => { list(side).focus() })
      button('Not Now')!.focus()
      await click(button('Not Now')!)
      expect(answers.pop()).toEqual(['sftp-1', side, 'not_now'])
      expect(banners()).toEqual([])
      expect(document.activeElement).toBe(list(side))
    }
    question = q()
    await tell('sftp:save', 'sftp-1')
    answer = () => 'saved'
    await click(button('Save Password')!)
    expect(answers).toEqual([['sftp-1', 'q1', 'save']])
    expect(banners()).toEqual(['Saved in the Keychain on this Mac.'])
  })
})

// A browser viewer gets the link state too, and asks nothing.
describe('App: in a browser', () => {
  it('calls neither binding', async () => {
    window.history.pushState({}, '', '/app/?session=a&cap=C')
    let calls = 0
    const count = () => { calls++; return null }
    await mountApp({ SSHSaveQuestion: count, AnswerSSHSave: count })
    await act(async () => { peerHeard.a?.() })
    await flush()
    expect(Object.keys(peerHeard)).toContain('a')
    expect(calls).toBe(0)
  })
})
