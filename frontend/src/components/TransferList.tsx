// Portty 30 (SFTP-03, SFTP-04): the transfers of an SFTP tab, under both panes (30-UI-SPEC section 5).
import React, { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { ArrowDownTrayIcon, ArrowUpTrayIcon, XMarkIcon } from '@heroicons/react/24/outline'
import {
  CancelSFTPTransfers, ClearSFTPTransfers, RetrySFTPTransfers, SFTPTransfers,
  type SFTPTotals, type SFTPTransfer,
} from '../wailsjs/go/main/App'
import { drawnRows, ROW_HEIGHT } from '../lib/fileList'
import { formatSize } from '../lib/formatSize'

const ROWS_SHOWN = 5

const progress = (bytes: number, size: number) => `${formatSize(bytes)} of ${formatSize(size)}`
const speed = (n: number) => `${formatSize(n)}/s`

/** What a row says after its name. */
export function rowText(r: SFTPTransfer): string {
  const text = stateText(r)
  if (!r.part) return text
  if (r.unsure) return `${text}. The new file is there as “${r.partOf || r.name}” or still as “${r.part}”.`
  if (r.whole) return `${text}. The new file is still there as “${r.part}”.`
  return `${text}. An unfinished copy may be left as “${r.part}”.`
}

const count = (n: number, one: string) => `${n.toLocaleString()} ${one}${n === 1 ? '' : 's'}`

/** What a folder's row says where it differs from a file's. */
function folderText(r: SFTPTransfer): string | null {
  const going = r.state === 'stalled' ? 'Waiting for the server' : speed(r.speed)
  switch (r.state) {
    case 'running':
    case 'stalled':
      if (!r.reading) return `${r.filesDone.toLocaleString()} of ${count(r.files, 'file')}, ${going}`
      return `${count(r.files, 'file')}, ${formatSize(r.size)}${r.state === 'stalled' ? `, ${going}` : ''}` // nothing is copied yet: no speed
    case 'cancelled': return `Cancelled after ${count(r.filesDone, 'file')}`
    case 'partly': return `${r.filesDone.toLocaleString()} of ${count(r.files, 'file')} copied, ${r.failed.toLocaleString()} failed`
    case 'done': {
      const left = r.links + r.skipped
      return `Done, ${count(r.filesDone, 'file')}, ${formatSize(r.size)}${left > 0 ? `, ${count(left, r.skipped > 0 ? 'item' : 'link')} skipped` : ''}`
    }
  }
  return null
}

/** Whether there is more to say about a folder than its row does. */
function hasDetails(r: SFTPTransfer): boolean {
  if (!r.folder || !(r.failed || r.links || r.skipped || r.part)) return false
  return r.state === 'done' || r.state === 'partly' || r.state === 'cancelled' || (r.state === 'failed' && r.files > 0)
}

function stateText(r: SFTPTransfer): string {
  const text = r.folder ? folderText(r) : null
  if (text !== null) return text
  switch (r.state) {
    case 'waiting': return 'Waiting'
    case 'running': return `${progress(r.bytes, r.size)}, ${speed(r.speed)}`
    case 'stalled': return `${progress(r.bytes, r.size)}, Waiting for the server`
    case 'asking': return 'Waiting for your answer'
    case 'cancelling': return 'Cancelling…'
    case 'cancelled': return 'Cancelled'
    case 'done': return `Done, ${formatSize(r.size)}`
    case 'skipped': return 'Skipped'
    case 'link': return "Skipped: links aren't copied"
  }
  return `Failed: ${r.reason}`
}

function headerText(t: SFTPTotals): string {
  const done = `${t.done.toLocaleString()} of ${t.rows.toLocaleString()} done`
  if (t.unfinished > 0) return t.size > 0 ? `${done}, ${progress(t.bytes, t.size)}, ${speed(t.speed)}` : done
  if (t.failed > 0) return `${done}, ${t.failed.toLocaleString()} failed`
  return t.retry > 0 ? done : 'Done'
}

interface TransferListProps {
  /** The tab's ID in the app's Go part. */
  tab: string
  /** A new object whenever a row changed. */
  totals: SFTPTotals
  /** Without a link nothing can be tried again. */
  connected: boolean
  /** The list went while it had the focus. */
  onGone: () => void
  /** Shows what of a folder's row wasn't copied. */
  onDetails: (row: number, name: string) => void
}

export function TransferList({ tab, totals, connected, onGone, onDetails }: TransferListProps): React.ReactElement {
  const [shown, setShown] = useState<{ first: number; rows: SFTPTransfer[] }>({ first: 0, rows: [] })
  const [top, setTop] = useState(0)
  const sectionRef = useRef<HTMLElement>(null)
  const rowsRef = useRef<HTMLDivElement>(null)
  // Read before React changes anything: a button that goes drops its focus.
  const held = sectionRef.current?.contains(document.activeElement) ?? false

  const height = Math.min(totals.rows, ROWS_SHOWN) * ROW_HEIGHT
  const drawn = drawnRows(totals.rows, top, height, -1)
  const [first, count] = [drawn[0] ?? 0, drawn.length]
  // One call at a time, and always one after the last change: thousands of small files change faster than they are drawn.
  const reads = useRef({ want: { first, count }, running: false, again: false, alive: true })
  reads.current.want = { first, count }
  useEffect(() => {
    const r = reads.current
    r.alive = true
    return () => { r.alive = false }
  }, [])
  useEffect(() => {
    const r = reads.current
    r.again = true
    if (r.running || count === 0) return
    r.running = true
    void (async () => {
      while (r.again && r.alive) {
        r.again = false
        const want = r.want
        try {
          const rows = await SFTPTransfers(tab, want.first, want.count)
          if (r.alive) setShown({ first: want.first, rows })
        } catch (err) {
          console.warn('[TransferList] SFTPTransfers failed:', err)
        }
      }
      r.running = false
    })()
  }, [tab, totals, first, count])

  // To the rows, not to the next button: a second Return must not cancel or clear anything.
  useLayoutEffect(() => {
    if (!held || (document.activeElement && document.activeElement !== document.body)) return
    if (rowsRef.current) rowsRef.current.focus()
    else onGone()
  })

  const over = totals.rows > 0 && totals.unfinished === 0
  const retry = (rows: number[]) => { if (connected) void RetrySFTPTransfers(tab, rows) }

  return (
    <>
      {/* Always there, so that the words are a change and get read. */}
      <div className="visually-hidden" aria-live="polite">
        {over && `Transfers finished.${totals.failed > 0 ? ` ${totals.failed.toLocaleString()} failed.` : ''}`}
      </div>
      {totals.rows > 0 && (
        <section
          ref={sectionRef}
          className="sftp-transfers"
          aria-labelledby={`${tab}-transfers`}
          onMouseDown={(e) => { if ((e.target as Element).closest('button')) e.preventDefault() }} // the pane keeps the focus
          onKeyDown={(e) => { if (e.repeat && (e.key === 'Enter' || e.key === ' ')) e.preventDefault() }}
        >
          <div className="sftp-transfers__header">
            <h2 className="sftp-transfers__title" id={`${tab}-transfers`}>Transfers</h2>
            <span className="sftp-transfers__text">{headerText(totals)}</span>
            {totals.unfinished > 0 ? (
              <button key="cancel" type="button" className="button button--secondary" onClick={() => void CancelSFTPTransfers(tab, [])}>Cancel All</button>
            ) : (
              <>
                {totals.retry > 0 && (
                  <button key="retry" type="button" className="button button--secondary" aria-disabled={!connected || undefined} onClick={() => retry([])}>Retry Failed</button>
                )}
                <button key="clear" type="button" className="tab-bar__icon-button" aria-label="Clear List" title="Clear List" onClick={() => void ClearSFTPTransfers(tab)}>
                  <XMarkIcon aria-hidden="true" />
                </button>
              </>
            )}
          </div>
          <div ref={rowsRef} className="sftp-transfers__rows" role="list" aria-label="Transfers" tabIndex={0} style={{ height }} onScroll={(e) => setTop(e.currentTarget.scrollTop)}>
            <div className="sftp-list__rows" style={{ height: totals.rows * ROW_HEIGHT }}>
              {shown.rows.map((r, i) => {
                const Icon = r.kind === 'upload' ? ArrowUpTrayIcon : ArrowDownTrayIcon
                const text = rowText(r)
                const moving = r.state === 'running' || r.state === 'stalled' || r.state === 'asking'
                return (
                  <div key={r.id} className="sftp-row" role="listitem" aria-posinset={shown.first + i + 1} aria-setsize={totals.rows} style={{ top: (shown.first + i) * ROW_HEIGHT }}>
                    <Icon className="sftp-row__icon" role="img" aria-label={r.kind === 'upload' ? 'Upload' : 'Download'} />
                    <span className="sftp-row__name" title={r.from}>{r.name}</span>
                    <span className={`sftp-row__detail sftp-transfers__state${r.part ? ' sftp-transfers__state--part' : ''}`} title={text}>{text}</span>
                    {/* The text says the same. */}
                    {moving && <progress className="preview-receiving__bar" aria-hidden="true" {...(r.reading ? {} : { max: Math.max(1, r.size), value: r.bytes })} />}
                    {(moving || r.state === 'waiting') && (
                      <button type="button" className="tab-bar__icon-button" aria-label={`Cancel ${r.name}`} title="Cancel" onClick={() => void CancelSFTPTransfers(tab, [r.id])}>
                        <XMarkIcon aria-hidden="true" />
                      </button>
                    )}
                    {r.retry && (
                      <button type="button" className="button button--secondary" aria-label={`Retry ${r.name}`} aria-disabled={!connected || undefined} onClick={() => retry([r.id])}>Retry</button>
                    )}
                    {hasDetails(r) && (
                      <button type="button" className="button button--secondary" aria-label={`Details ${r.name}`} onClick={() => onDetails(r.id, r.name)}>Details…</button>
                    )}
                  </div>
                )
              })}
            </div>
          </div>
        </section>
      )}
    </>
  )
}
