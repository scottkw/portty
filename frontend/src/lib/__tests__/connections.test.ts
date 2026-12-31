import { describe, it, expect } from 'vitest'
import { connectionRows, isDisconnected, mostRecentSession, newSessionName, NEW_CONNECTION, toConnection } from '../connections'
import type { SavedConnection, SessionInfo } from '../../wailsjs/go/main/App'

function session(id: string, name: string, alias?: string, createdAt = '2026-01-01T00:00:00Z'): SessionInfo {
  return {
    id, name, createdAt, state: 'running', status: 'running', hostname: '', webEnabled: false,
    viewerCount: 0, workDir: '/', ssh: alias ? { alias, name: alias, server: alias } : undefined,
  }
}

const list = (hosts: string[], configStatus = 'ok') => ({ hosts, configStatus, saved: [], savedStatus: 'ok', savedPath: '' })
const summary = (rows: ReturnType<typeof connectionRows>) => rows.map((r) => [r.key, r.kind, r.hint, r.sessions.map((s) => s.id)])

describe('isDisconnected', () => {
  it('is true for a lost or gone SSH link only', () => {
    const s = session('1', 'a', 'a')
    const at = (link?: string) => isDisconnected({ ...s, ssh: { ...s.ssh!, link } })
    expect(['lost', 'gone', 'up', 'connecting', undefined].map(at)).toEqual([true, true, false, false, false])
    expect(isDisconnected(session('2', 'shell'))).toBe(false)
  })
})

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

// Phase 29: a Duplicate keeps what Portty offers to save.
describe('toConnection', () => {
  it('keeps offerToSave and drops what only the list adds', () => {
    const record = toConnection(saved('c1', 'Box', { offerToSave: 'never', fieldErrors: { host: 'x' }, state: 'kept', seen: true }))
    expect(record).toEqual({ id: 'c1', name: 'Box', host: 'h', port: '', user: '', auth: 'auto', keyFile: '', offerToSave: 'never' })
    expect(NEW_CONNECTION.offerToSave).toBe('')
  })
})

function saved(id: string, displayName: string, extra: Partial<SavedConnection> = {}): SavedConnection {
  return { id, name: displayName, host: 'h', port: '', user: '', auth: 'auto', keyFile: '', offerToSave: '', displayName, ...extra }
}
const savedSession = (id: string, connectionId: string, name: string, createdAt?: string): SessionInfo => ({
  ...session(id, name, 'x', createdAt), ssh: { connectionId, name, server: 'u@h' },
})
const both = (conns: SavedConnection[], hosts: string[], savedStatus = 'ok') => ({ ...list(hosts), saved: conns, savedStatus })

describe('connectionRows: saved connections', () => {
  it('mixes them with config hosts in one order, a saved one first among equal names', () => {
    const rows = connectionRows(both([saved('2', 'web'), saved('1', 'Web'), saved('3', 'alpha')], ['web', 'beta']), [])
    expect(rows.map((r) => r.key)).toEqual(['saved:3', 'config:beta', 'saved:1', 'saved:2', 'config:web'])
  })

  it('matches a saved session by its connection, not by name', () => {
    const rows = connectionRows(both([saved('c1', 'box')], ['box']), [
      savedSession('s', 'c1', 'box'),
      session('a', 'box 2', 'box'),
    ])
    expect(summary(rows)).toEqual([
      ['saved:c1', 'saved', undefined, ['s']],
      ['config:box', 'config', 'config', ['a']],
    ])
  })

  it('marks an invalid record', () => {
    expect(connectionRows(both([saved('c', 'n', { fieldErrors: { host: 'x' } })], []), [])[0].hint).toBe('invalid')
  })

  // Phase 32: another Mac deleted it, and it stays here.
  it.each([
    ['marked', { state: 'marked' }, 'deleted elsewhere', 'deleted elsewhere', 'Deleted on another Mac. This Mac has its own private key for it.'],
    ['marked, unsure', { state: 'marked', unsure: true }, 'deleted elsewhere', 'deleted elsewhere', 'Deleted on another Mac. This Mac may have its own private key for it.'],
    ['marked and invalid', { state: 'marked', fieldErrors: { host: 'x' } }, 'deleted elsewhere', 'deleted elsewhere', 'Deleted on another Mac. This Mac has its own private key for it.'],
    ['kept', { state: 'kept' }, undefined, 'not synced', undefined],
    ['kept and invalid', { state: 'kept', fieldErrors: { host: 'x' } }, 'invalid', 'invalid', undefined],
    ['neither', {}, undefined, undefined, undefined],
  ] as const)('gives a connection that is %s its hint', (_name, extra, off, on, tip) => {
    const row = (syncOn: boolean) => connectionRows(both([saved('c', 'n', extra)], []), [], syncOn)[0]
    expect([row(false).hint, row(true).hint, row(true).hintTip]).toEqual([off, on, tip])
  })

  it('keeps a deleted connection’s sessions under its name, and claims nothing while the file can’t be read', () => {
    const sessions = [savedSession('s', 'gone', 'Office')]
    expect(connectionRows(both([], []), sessions)).toMatchObject([{ kind: 'gone', name: 'Office', hint: 'deleted' }])
    expect(connectionRows(both([], [], 'newer'), sessions)[0].hint).toBe('deleted')
    expect(connectionRows(both([], [], 'unreadable'), sessions)[0].hint).toBeUndefined()
    expect(connectionRows(null, sessions)[0].hint).toBeUndefined()
  })

  it('heads a gone host with its alias, not with a numbered tab name', () => {
    const s = { ...session('s', 'box 2', 'box'), ssh: { alias: 'box', name: 'box 2', server: 'box' } }
    expect(connectionRows(list([]), [s])[0].name).toBe('box')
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
