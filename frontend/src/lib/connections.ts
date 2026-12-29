// Portty 28: what the sidebar's Connections group lists (UI-SPEC section 1).
import type { ConnectionList, SessionInfo } from '../wailsjs/go/main/App'
import { clean } from './shareCopy'

export interface ConnectionRow {
  key: string
  /** gone: the host left the config while sessions run. */
  kind: 'config' | 'gone'
  alias?: string
  name: string
  hint?: string
  /** Oldest first. */
  sessions: SessionInfo[]
}

export const SSH_DAEMON_OUTDATED =
  "Portty's background service on this Mac is too old to open SSH sessions. Relaunch Portty to update it."

/** The banner for a connect refused before ssh started; detail is the service's text. */
export function connectError(name: string, detail: string): string {
  return `Couldn't connect to “${name}”: ${clean(detail)}.`
}

const created = (s: SessionInfo) => Date.parse(s.createdAt)

export function connectionRows(list: ConnectionList | null, sessions: SessionInfo[]): ConnectionRow[] {
  const running = new Map<string, SessionInfo[]>()
  for (const s of [...sessions].sort((a, b) => created(a) - created(b))) {
    if (!s.ssh) continue
    const alias = s.ssh.alias ?? s.ssh.name
    running.set(alias, [...(running.get(alias) ?? []), s])
  }
  const rows: ConnectionRow[] = (list?.hosts ?? []).map((alias) => {
    const own = running.get(alias) ?? []
    running.delete(alias)
    return { key: `config:${alias}`, kind: 'config', alias, name: alias, hint: 'config', sessions: own }
  })
  // Only a file read completely says that a host is not in it.
  const complete = list?.configStatus === 'ok' || list?.configStatus === 'none'
  for (const [alias, own] of running) {
    rows.push({ key: `config:${alias}`, kind: 'gone', alias, name: own[0].ssh!.name, hint: complete ? 'not listed' : undefined, sessions: own })
  }
  return rows.sort((a, b) => a.name.localeCompare(b.name, undefined, { sensitivity: 'base', numeric: true }))
}

/** '{name}', then '{name} 2', '{name} 3': the lowest one no running session has. */
export function newSessionName(name: string, running: SessionInfo[]): string {
  const taken = new Set(running.map((s) => s.name))
  let out = name
  for (let n = 2; taken.has(out); n++) out = `${name} ${n}`
  return out
}

/** The session that was active last; without history, the newest. */
export function mostRecentSession(running: SessionInfo[], lastActive: Record<string, number>): SessionInfo | undefined {
  const rank = (s: SessionInfo) => lastActive[s.id] ?? 0
  return running.reduce<SessionInfo | undefined>(
    (best, s) => (!best || (rank(s) - rank(best) || created(s) - created(best)) >= 0 ? s : best),
    undefined,
  )
}
