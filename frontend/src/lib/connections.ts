// Portty 28: what the sidebar's Connections group lists (UI-SPEC section 1).
import type { Connection, ConnectionList, SavedConnection, SessionInfo } from '../wailsjs/go/main/App'
import { clean } from './shareCopy'
import { KEPT_HINT, MARKED_HINT, markedTip } from './syncCopy'

export interface ConnectionRow {
  /** saved:{id} or config:{alias}; a session's sessionKey names its row. */
  key: string
  /** gone: the connection was deleted, or the host left the config, while sessions run. */
  kind: 'saved' | 'config' | 'gone'
  alias?: string
  /** Set for a saved row. */
  saved?: SavedConnection
  name: string
  hint?: string
  /** What the hint means, on hover. */
  hintTip?: string
  /** Oldest first. */
  sessions: SessionInfo[]
}

export const SSH_DAEMON_OUTDATED =
  "Portty's background service on this Mac is too old to open SSH sessions. Relaunch Portty to update it."

/** The banner for a connect refused before ssh started; detail is the service's text. */
export function connectError(name: string, detail: string): string {
  return `Couldn't connect to “${name}”: ${clean(detail)}.`
}

export const NEW_CONNECTION: Connection = { id: '', name: '', host: '', port: '', user: '', auth: 'auto', keyFile: '', offerToSave: '' }

/** The record without what only the list adds to it. */
export const toConnection = ({ id, name, host, port, user, auth, keyFile, offerToSave }: Connection): Connection =>
  ({ id, name, host, port, user, auth, keyFile, offerToSave })

/** A saved connection is matched by its ID, a config host by its alias. */
export const sessionKey = (ssh: NonNullable<SessionInfo['ssh']>) =>
  ssh.connectionId ? `saved:${ssh.connectionId}` : `config:${ssh.alias ?? ssh.name}`

/** Phase 29: an SSH tab whose link to its server is down, for now or for good. */
export const isDisconnected = (s: Pick<SessionInfo, 'ssh'>) => s.ssh?.link === 'lost' || s.ssh?.link === 'gone'

/** Equal names: saved before config. */
const KIND_ORDER = { saved: 0, config: 1, gone: 2 }

const created = (s: SessionInfo) => Date.parse(s.createdAt)

/** A kept connection isn't synced, which is worth a word only while the others are. */
function savedHint(c: SavedConnection, syncOn: boolean): Pick<ConnectionRow, 'hint' | 'hintTip'> {
  if (c.state === 'marked') return { hint: MARKED_HINT, hintTip: markedTip(c.unsure) }
  if (c.fieldErrors) return { hint: 'invalid' }
  return { hint: c.state === 'kept' && syncOn ? KEPT_HINT : undefined }
}

export function connectionRows(list: ConnectionList | null, sessions: SessionInfo[], syncOn = false): ConnectionRow[] {
  const running = new Map<string, SessionInfo[]>()
  for (const s of [...sessions].sort((a, b) => created(a) - created(b))) {
    if (!s.ssh) continue
    const key = sessionKey(s.ssh)
    running.set(key, [...(running.get(key) ?? []), s])
  }
  const take = (key: string) => {
    const own = running.get(key) ?? []
    running.delete(key)
    return own
  }
  const rows: ConnectionRow[] = [
    ...(list?.saved ?? []).map((saved): ConnectionRow => {
      const key = `saved:${saved.id}`
      return { key, kind: 'saved', saved, name: saved.displayName, ...savedHint(saved, syncOn), sessions: take(key) }
    }),
    ...(list?.hosts ?? []).map((alias): ConnectionRow => {
      const key = `config:${alias}`
      return { key, kind: 'config', alias, name: alias, hint: 'config', sessions: take(key) }
    }),
  ]
  // Only a file that was read says that something is not in it.
  const notListed = list?.configStatus === 'ok' || list?.configStatus === 'none' ? 'not listed' : undefined
  const deleted = list && list.savedStatus !== 'unreadable' ? 'deleted' : undefined
  for (const [key, own] of running) {
    const { connectionId, alias, name } = own[0].ssh!
    rows.push({
      key,
      kind: 'gone',
      // A saved connection's name at connect; a config host is its alias.
      name: connectionId ? name : (alias ?? name),
      hint: connectionId ? deleted : notListed,
      sessions: own,
    })
  }
  return rows.sort((a, b) =>
    a.name.localeCompare(b.name, undefined, { sensitivity: 'base', numeric: true }) ||
    KIND_ORDER[a.kind] - KIND_ORDER[b.kind] ||
    a.key.localeCompare(b.key))
}

/** '{name}', then '{name} 2', '{name} 3': the lowest one no running session, or open tab, has. */
export function newSessionName(name: string, running: { name: string }[]): string {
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
