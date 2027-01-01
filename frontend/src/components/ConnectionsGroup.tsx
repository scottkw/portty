import React, { useState } from 'react'
import { PlusIcon, ServerIcon } from '@heroicons/react/24/outline'
import type { ConnectionList, SavedConnection, SessionInfo } from '../wailsjs/go/main/App'
import { connectionRows, type ConnectionRow } from '../lib/connections'
import { KEEP } from '../lib/syncCopy'
import { ContextMenu, isMenuKey, type ContextMenuItem } from './ContextMenu'

const CONFIG_STATUS: Record<string, string> = {
  unreadable: "Couldn't read ~/.ssh/config, so its hosts aren't listed. Check that you can open the file.",
  partial: "Some of ~/.ssh/config couldn't be read. Check the files it includes.",
}
const NO_HOSTS = 'Hosts in ~/.ssh/config also appear here.'
const NEWER = 'Your connections were saved by a newer Portty. Update Portty to change them.'
const unreadable = (path: string) =>
  `Couldn't read your saved connections. Portty left the file unchanged. Fix or move it, then reopen Portty: ${path}`
/** The line that says why the saved connections can't be changed. */
const LOCKED_ID = 'sidebar-connections-locked'

/** user@host:port, unset parts left out. */
const address = (c: SavedConnection) => `${c.user ? `${c.user}@` : ''}${c.host}${c.port ? `:${c.port}` : ''}`

interface ConnectionsGroupProps {
  /** null until the first read. */
  connections: ConnectionList | null
  sessions: SessionInfo[]
  /** iCloud sync is on. */
  syncOn: boolean
  /** A click: go to the most recent session, else connect. */
  onOpen: (row: ConnectionRow, pointer: boolean) => void
  /** The menu's Connect / Connect in New Tab. */
  onConnectNew: (row: ConnectionRow) => void
  /** Open SFTP goes to the row's open SFTP tab, if it has one; fresh: Open SFTP in New Tab. */
  onOpenSFTP: (row: ConnectionRow, fresh: boolean) => void
  /** Keys of the rows with an open SFTP tab. */
  sftpRows: ReadonlySet<string>
  /** Sidebar's session row, so an SSH session behaves like a shell's. */
  renderSession: (session: SessionInfo) => React.ReactNode
  /** The + button and the New Connection row. */
  onNew: () => void
  /** A connection that another Mac deleted stays on this one. */
  onKeep: (connection: SavedConnection) => void
  onEdit: (connection: SavedConnection) => void
  onDuplicate: (connection: SavedConnection) => void
  onDelete: (connection: SavedConnection) => void
}

// Portty 28 (CONN-03, SSHT-01): connections with their running sessions nested under them.
export function ConnectionsGroup({ connections, sessions, syncOn, onOpen, onConnectNew, onOpenSFTP, sftpRows, renderSession, onNew, onKeep, onEdit, onDuplicate, onDelete }: ConnectionsGroupProps): React.ReactElement {
  const [menu, setMenu] = useState<{ row: ConnectionRow; x: number; y: number; invoker: HTMLElement } | null>(null)
  const configNote = connections && CONFIG_STATUS[connections.configStatus]
  // A file Portty can't read, or that a newer one wrote, is never written.
  const locked = connections?.savedStatus === 'unreadable'
    ? unreadable(connections.savedPath)
    : connections?.savedStatus === 'newer' ? NEWER : null
  const lockedProps = locked ? { 'aria-disabled': true, 'aria-describedby': LOCKED_ID } : {}
  const empty = !!connections && connections.hosts.length === 0 && connections.saved.length === 0
  const rows = connectionRows(connections, sessions, syncOn)
  // WebKit doesn't focus a clicked button, so a sheet would have nothing to give the focus back to.
  const add = (e: React.MouseEvent<HTMLElement>) => {
    if (locked) return
    e.currentTarget.focus()
    onNew()
  }

  function menuItems(row: ConnectionRow): ContextMenuItem[] {
    const connect = { label: row.sessions.length > 0 ? 'Connect in New Tab' : 'Connect', onSelect: () => onConnectNew(row) }
    const open = [connect, { label: 'Open SFTP', onSelect: () => onOpenSFTP(row, false) }]
    if (sftpRows.has(row.key)) open.push({ label: 'Open SFTP in New Tab', onSelect: () => onOpenSFTP(row, true) })
    const saved = row.saved
    if (!saved) return open
    const change = (label: string, run: (c: SavedConnection) => void, separatorBefore = false): ContextMenuItem =>
      ({ label, separatorBefore, onSelect: () => run(saved), disabled: !!locked, describedBy: locked ? LOCKED_ID : undefined })
    const apart = !saved.fieldErrors
    const edit = saved.state === 'marked' ? [change(KEEP, onKeep, apart), change('Edit…', onEdit)] : [change('Edit…', onEdit, apart)]
    if (saved.fieldErrors) return [...edit, change('Delete…', onDelete, true)]
    return [...open, ...edit, change('Duplicate…', onDuplicate), change('Delete…', onDelete, true)]
  }

  return (
    <section className={`sidebar__group${rows.length === 0 ? ' sidebar__group--empty' : ''}`} aria-labelledby="sidebar-group-connections">
      <div className="sidebar__group-head">
        <h2 id="sidebar-group-connections" className="sidebar__group-header">
          <ServerIcon className="sidebar__group-icon" aria-hidden="true" />
          <span className="sidebar__group-label">Connections</span>
        </h2>
        <button type="button" className="sidebar__group-add" aria-label="New Connection" title="New Connection" {...lockedProps} onClick={add}>
          <PlusIcon aria-hidden="true" />
        </button>
      </div>
      <ul className="sidebar__rows">
        {configNote && <li className="sidebar__muted">{configNote}</li>}
        {locked && <li id={LOCKED_ID} className="sidebar__muted">{locked}</li>}
        {empty && (
          <>
            <li>
              <button type="button" className="sidebar__row sidebar__row--action" {...lockedProps} onClick={add}>
                <PlusIcon className="sidebar__row-icon" aria-hidden="true" />
                <span className="sidebar__row-name">New Connection</span>
              </button>
            </li>
            {!configNote && <li className="sidebar__muted">{NO_HOSTS}</li>}
          </>
        )}
        {rows.map((row, i) => {
          const nameId = `sidebar-connection-${i}`
          // Neither connects nor can be edited: the line above says why.
          const stuck = !!locked && !!row.saved?.fieldErrors && row.sessions.length === 0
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
                  data-row-key={row.key}
                  aria-label={row.kind === 'config' ? `${row.name}, from SSH config` : undefined}
                  title={row.saved ? address(row.saved) : 'From ~/.ssh/config'}
                  {...(stuck ? lockedProps : {})}
                  onClick={(e) => {
                    if (e.detail > 1) return // the first click moved the list: this one is on another server
                    e.currentTarget.focus() // as in add: the click can open the sheet
                    onOpen(row, e.detail > 0)
                  }}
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
                  {row.hint && <span className="sidebar__row-hint" title={row.hintTip}>{row.hint}</span>}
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
          items={menuItems(menu.row)}
        />
      )}
    </section>
  )
}
