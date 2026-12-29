import React, { useState } from 'react'
import { ServerIcon } from '@heroicons/react/24/outline'
import type { ConnectionList, SessionInfo } from '../wailsjs/go/main/App'
import { connectionRows, type ConnectionRow } from '../lib/connections'
import { ContextMenu, isMenuKey } from './ContextMenu'

const CONFIG_STATUS: Record<string, string> = {
  unreadable: "Couldn't read ~/.ssh/config, so its hosts aren't listed. Check that you can open the file.",
  partial: "Some of ~/.ssh/config couldn't be read. Check the files it includes.",
}
const NO_HOSTS = 'Hosts in ~/.ssh/config also appear here.'

interface ConnectionsGroupProps {
  /** null until the first read. */
  connections: ConnectionList | null
  sessions: SessionInfo[]
  /** A click: go to the most recent session, else connect. */
  onOpen: (row: ConnectionRow) => void
  /** The menu's Connect / Connect in New Tab. */
  onConnectNew: (row: ConnectionRow) => void
  /** Sidebar's session row, so an SSH session behaves like a shell's. */
  renderSession: (session: SessionInfo) => React.ReactNode
}

// Portty 28 (CONN-03, SSHT-01): connections with their running sessions nested under them.
export function ConnectionsGroup({ connections, sessions, onOpen, onConnectNew, renderSession }: ConnectionsGroupProps): React.ReactElement {
  const [menu, setMenu] = useState<{ row: ConnectionRow; x: number; y: number; invoker: HTMLElement } | null>(null)
  const note = connections && (CONFIG_STATUS[connections.configStatus] ?? (connections.hosts.length === 0 ? NO_HOSTS : null))

  return (
    <section className="sidebar__group" aria-labelledby="sidebar-group-connections">
      <div className="sidebar__group-head">
        <h2 id="sidebar-group-connections" className="sidebar__group-header">
          <ServerIcon className="sidebar__group-icon" aria-hidden="true" />
          <span className="sidebar__group-label">Connections</span>
        </h2>
      </div>
      <ul className="sidebar__rows">
        {note && <li className="sidebar__muted">{note}</li>}
        {connectionRows(connections, sessions).map((row, i) => {
          const nameId = `sidebar-connection-${i}`
          return (
            <li key={row.key}>
              {row.kind === 'gone' ? (
                <div className="sidebar__host">
                  <ServerIcon className="sidebar__row-icon" aria-hidden="true" />
                  <span id={nameId} className="sidebar__row-name" title={row.name}>{row.name}</span>
                  {row.hint && <span className="sidebar__row-hint">{row.hint}</span>}
                </div>
              ) : (
                <button
                  type="button"
                  className="sidebar__row"
                  aria-label={`${row.name}, from SSH config`}
                  title="From ~/.ssh/config"
                  onClick={() => onOpen(row)}
                  onContextMenu={(e) => {
                    e.preventDefault()
                    setMenu({ row, x: e.clientX, y: e.clientY, invoker: e.currentTarget })
                  }}
                  onKeyDown={(e) => {
                    if (!isMenuKey(e)) return
                    e.preventDefault()
                    const r = e.currentTarget.getBoundingClientRect()
                    setMenu({ row, x: r.left, y: r.bottom, invoker: e.currentTarget })
                  }}
                >
                  <ServerIcon className="sidebar__row-icon" aria-hidden="true" />
                  {/* A shortened name shows whole on hover; the rest of the row keeps its own title. */}
                  <span id={nameId} className="sidebar__row-name" title={row.name}>{row.name}</span>
                  <span className="sidebar__row-hint">{row.hint}</span>
                </button>
              )}
              {row.sessions.length > 0 && (
                <ul className="sidebar__rows sidebar__rows--nested" aria-labelledby={nameId}>
                  {row.sessions.map(renderSession)}
                </ul>
              )}
            </li>
          )
        })}
      </ul>
      {menu && (
        <ContextMenu
          x={menu.x}
          y={menu.y}
          invoker={menu.invoker}
          onClose={() => setMenu(null)}
          items={[{ label: menu.row.sessions.length > 0 ? 'Connect in New Tab' : 'Connect', onSelect: () => onConnectNew(menu.row) }]}
        />
      )}
    </section>
  )
}
