import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { DocumentIcon, FolderIcon, LinkIcon } from '@heroicons/react/24/outline'
import { OpenSFTPFolder, type SFTPFolder, type SFTPWhere } from '../wailsjs/go/main/App'
import { arrange, drawnRows, ROW_HEIGHT } from '../lib/fileList'

const NOWHERE: SFTPWhere = { typed: '', up: false, item: 0, folder: 0 }

interface FilePaneProps {
  tab: string
  side: 'mac' | 'server'
  title: string
  /** The tab is in front: the list takes the focus. */
  focused: boolean
}

// Portty 30 (SFTP-01): one side of an SFTP tab. Names are only ever text here.
export function FilePane({ tab, side, title, focused }: FilePaneProps): React.ReactElement {
  const [folder, setFolder] = useState<SFTPFolder | null>(null)
  const [view, setView] = useState({ top: 0, height: 0 })
  const listRef = useRef<HTMLDivElement>(null)
  const rows = useMemo(() => arrange(folder?.items ?? []), [folder])

  const go = useCallback(async (where: Partial<SFTPWhere>) => {
    const r = await OpenSFTPFolder(tab, side, { ...NOWHERE, ...where })
    if (!r.problem.code) setFolder(r.folder)
  }, [tab, side])
  useEffect(() => { void go({}) }, [go])
  useEffect(() => { if (focused) listRef.current?.focus() }, [focused])

  useEffect(() => {
    const el = listRef.current!
    const measure = () => setView({ top: el.scrollTop, height: el.clientHeight })
    const watch = new ResizeObserver(measure)
    watch.observe(el)
    measure()
    return () => watch.disconnect()
  }, [])

  return (
    <section className="sftp-pane" role="group" aria-label={title}>
      <div className="sftp-title"><span className="sftp-title__name" title={title}>{title}</span></div>
      <div
        ref={listRef}
        className="sftp-list"
        role="listbox"
        tabIndex={0}
        aria-label={`Files in ${folder?.path ?? ''} on ${title}`}
        onScroll={(e) => setView({ top: e.currentTarget.scrollTop, height: e.currentTarget.clientHeight })}
      >
        <div className="sftp-list__rows" style={{ height: (rows.length + 1) * ROW_HEIGHT }}>
          {drawnRows(rows.length, view.top, view.height, -1).map((i) => {
            const item = rows[i]
            const Icon = item.kind === 'folder' ? FolderIcon : item.kind === 'link' ? LinkIcon : DocumentIcon
            return (
              <div key={item.id} className="sftp-row" role="option" aria-selected={false} aria-posinset={i + 1} aria-setsize={rows.length} style={{ top: i * ROW_HEIGHT }}>
                <Icon className={`sftp-row__icon sftp-row__icon--${item.kind}`} aria-hidden="true" />
                <span className="sftp-row__name" title={item.name}>{item.name}</span>
              </div>
            )
          })}
        </div>
      </div>
    </section>
  )
}
