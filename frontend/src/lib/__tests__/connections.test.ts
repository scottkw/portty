import { describe, it, expect } from 'vitest'
import { connectionRows, mostRecentSession, newSessionName } from '../connections'
import type { SessionInfo } from '../../wailsjs/go/main/App'

function session(id: string, name: string, alias?: string, createdAt = '2026-01-01T00:00:00Z'): SessionInfo {
  return {
    id, name, createdAt, state: 'running', status: 'running', hostname: '', webEnabled: false,
    viewerCount: 0, workDir: '/', ssh: alias ? { alias, name: alias, server: alias } : undefined,
  }
}

const list = (hosts: string[], configStatus = 'ok') => ({ hosts, configStatus, saved: [], savedStatus: 'ok', savedPath: '' })
const summary = (rows: ReturnType<typeof connectionRows>) => rows.map((r) => [r.key, r.kind, r.hint, r.sessions.map((s) => s.id)])

describe('connectionRows', () => {
  it('orders by name, ignoring case and reading numbers as numbers', () => {
    const rows = connectionRows(list(['web10', 'Web2', 'alpha', 'Beta']), [])
    expect(rows.map((r) => r.name)).toEqual(['alpha', 'Beta', 'Web2', 'web10'])
  })

  it('matches sessions by alias, oldest first, without moving the row', () => {
    const rows = connectionRows(list(['a', 'b']), [
      session('new', 'b', 'b', '2026-01-02T00:00:00Z'),
      session('shell', 'b'),
      session('old', 'b 2', 'b', '2026-01-01T00:00:00Z'),
    ])
    expect(summary(rows)).toEqual([
      ['config:a', 'config', 'config', []],
      ['config:b', 'config', 'config', ['old', 'new']],
    ])
  })

  it('keeps a session whose alias left the file under a heading at its place in the order', () => {
    const sessions = [session('s', 'renamed', 'box')]
    expect(summary(connectionRows(list(['a', 'c']), sessions))).toEqual([
      ['config:a', 'config', 'config', []],
      ['config:box', 'gone', 'not listed', ['s']],
      ['config:c', 'config', 'config', []],
    ])
    expect(connectionRows(list([], 'none'), sessions)[0]).toMatchObject({ name: 'box', hint: 'not listed' })
  })

  it('claims nothing about a missing host when the file was not read completely', () => {
    const sessions = [session('s', 'box', 'box')]
    for (const l of [null, list([], 'unreadable'), list([], 'partial')]) {
      expect(summary(connectionRows(l, sessions))).toEqual([['config:box', 'gone', undefined, ['s']]])
    }
    expect(connectionRows(null, [])).toEqual([])
  })
})

describe('newSessionName', () => {
  it('numbers further sessions with the lowest free number', () => {
    expect(newSessionName('box', [])).toBe('box')
    expect(newSessionName('box', [session('1', 'box')])).toBe('box 2')
    expect(newSessionName('box', [session('1', 'box'), session('2', 'box 2')])).toBe('box 3')
    expect(newSessionName('box', [session('1', 'box'), session('3', 'box 3')])).toBe('box 2')
    expect(newSessionName('box', [session('1', 'migration'), session('2', 'box 2')])).toBe('box')
  })
})

describe('mostRecentSession', () => {
  const older = session('older', 'a', 'a', '2026-01-01T00:00:00Z')
  const newer = session('newer', 'a 2', 'a', '2026-01-02T00:00:00Z')

  it('takes the session that was active last', () => {
    expect(mostRecentSession([older, newer], { newer: 1, older: 2 })).toBe(older)
    expect(mostRecentSession([older, newer], { older: 1 })).toBe(older)
  })

  it('takes the newest without history, and the later one of the same second', () => {
    expect(mostRecentSession([newer, older], {})).toBe(newer)
    const twin = session('twin', 'a 3', 'a', newer.createdAt)
    expect(mostRecentSession([newer, twin], {})).toBe(twin)
    expect(mostRecentSession([], {})).toBeUndefined()
  })
})
