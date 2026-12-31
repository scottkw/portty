// Portty 30 (SFTP-03, SFTP-04, SFTP-07): the transfers of an SFTP tab, under both panes (30-UI-SPEC section 5),
// and the deletes on its server (section 7).
import React, { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { ArrowDownTrayIcon, ArrowUpTrayIcon, PencilSquareIcon, TrashIcon, XMarkIcon } from '@heroicons/react/24/outline'
import {
  CancelSFTPTransfers, ClearSFTPTransfers, RetrySFTPTransfers, SaveSFTPEditAgain, SFTPTransfers, StopSFTPEdit, UploadSFTPEdit,
  type SFTPEdit, type SFTPTotals, type SFTPTransfer,
} from '../wailsjs/go/main/App'
import { drawnRows, ROW_HEIGHT, shownDate, shownTime } from '../lib/fileList'
import { formatSize } from '../lib/formatSize'
import { editName, fileCount } from '../lib/keptEdits'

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

const amount = (n: number, one: string) => `${n.toLocaleString()} ${one}${n === 1 ? '' : 's'}`

/** What a folder's row says where it differs from a file's. */
function folderText(r: SFTPTransfer): string | null {
  const going = r.state === 'stalled' ? 'Waiting for the server' : speed(r.speed)
  switch (r.state) {
    case 'running':
    case 'stalled':
      if (!r.reading) return `${r.filesDone.toLocaleString()} of ${amount(r.files, 'file')}, ${going}`
      return `${amount(r.files, 'file')}, ${formatSize(r.size)}${r.state === 'stalled' ? `, ${going}` : ''}` // nothing is copied yet: no speed
    case 'cancelled': return `Cancelled after ${amount(r.filesDone, 'file')}`
    case 'partly': return `${r.filesDone.toLocaleString()} of ${amount(r.files, 'file')} copied, ${r.failed.toLocaleString()} failed`
    case 'done': {
      const left = r.links + r.skipped
      return `Done, ${amount(r.filesDone, 'file')}, ${formatSize(r.size)}${left > 0 ? `, ${amount(left, r.skipped > 0 ? 'item' : 'link')} skipped` : ''}`
    }
  }
  return null
}

function deleteText(r: SFTPTransfer): string | null {
  switch (r.state) {
    case 'running':
    case 'stalled': return `Deleting, ${r.filesDone.toLocaleString()} of ${amount(r.files, 'item')}${r.state === 'stalled' ? ', Waiting for the server' : ''}`
    case 'cancelled': return `Cancelled after ${amount(r.filesDone, 'item')}`
    case 'partly': return `${r.filesDone.toLocaleString()} of ${amount(r.files, 'item')} deleted, ${r.failed.toLocaleString()} failed`
    case 'done': return `Deleted, ${amount(r.files, 'item')}`
  }
  return null
}

/** Whether there is more to say about a folder than its row does. */
function hasDetails(r: SFTPTransfer): boolean {
  if (r.kind === 'delete') return r.state === 'partly'
  if (!r.folder || !(r.failed || r.links || r.skipped || r.part)) return false
  return r.state === 'done' || r.state === 'partly' || r.state === 'cancelled' || (r.state === 'failed' && r.files > 0)
}

function stateText(r: SFTPTransfer): string {
  const text = r.kind === 'delete' ? deleteText(r) : r.folder ? folderText(r) : null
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
  return t.retry + t.stopped > 0 ? done : 'Done'
}

const KINDS: Record<string, { label: string; Icon: typeof TrashIcon }> = {
  upload: { label: 'Upload', Icon: ArrowUpTrayIcon },
  download: { label: 'Download', Icon: ArrowDownTrayIcon },
  delete: { label: 'Delete', Icon: TrashIcon },
}

/** Phase 31: what the row of a file in a Mac app, or of an edit without an editor, says. */
function editText(e: SFTPEdit, connected: boolean): string {
  if (e.unreadable) return `Portty can't read this copy: ${e.unreadable}`
  switch (e.state) {
    case 'opening': return `Opening in ${e.app}${e.got < e.size ? `, ${progress(e.got, e.size)}` : ''}`
    case 'open':
      if (!connected) return `Open in ${e.app}, not connected`
      return e.saved > 0 ? `Saved on the server at ${shownTime(e.saved)}` : `Open in ${e.app}`
    case 'uploading': return 'Uploading…'
    case 'waiting': return 'Waiting for your answer'
    case 'failed': return `Not uploaded: ${e.reason}`
  }
  return `Edited ${shownDate(e.edited / 1000)}, not uploaded`
}

/** How much of a file is on its way. An upload is mostly over before a bar is of use. */
function EditBar({ edit: { got, size }, late }: { edit: SFTPEdit; late: boolean }): React.ReactElement | null {
  const [shown, setShown] = useState(!late)
  useEffect(() => {
    if (shown) return
    const timer = setTimeout(() => setShown(true), 300)
    return () => clearTimeout(timer)
  }, [shown])
  return shown ? <progress className="preview-receiving__bar" aria-hidden="true" max={Math.max(1, size)} value={got} /> : null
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
  /** Shows what of a folder's row wasn't copied, or wasn't deleted: then deleted is how many items that was about. */
  onDetails: (row: number, name: string, deleted: number) => void
  /** Asks whether to delete what a delete left; what is its name for a message. */
  onDeleteAgain: (row: number, name: string) => void
  /** The files of this tab that are open in a Mac app, and the edits of this server that have no editor. */
  edits: SFTPEdit[]
  /** Shows every edit that isn't on its server. */
  onShowEdits: () => void
  /** The edit whose row is to be shown; a new object shows it again. */
  row?: { edit: string }
}

export function TransferList({ tab, totals, connected, onGone, onDetails, onDeleteAgain, edits, onShowEdits, row }: TransferListProps): React.ReactElement {
  const [shown, setShown] = useState<{ first: number; rows: SFTPTransfer[] }>({ first: 0, rows: [] })
  const [top, setTop] = useState(0)
  const sectionRef = useRef<HTMLElement>(null)
  const rowsRef = useRef<HTMLDivElement>(null)
  // Read before React changes anything: a button that goes drops its focus.
  const held = sectionRef.current?.contains(document.activeElement) ?? false
  const editsRef = useRef<HTMLDivElement>(null)
  const heldEdit = editsRef.current?.contains(document.activeElement) ?? false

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
    const list = (heldEdit && editsRef.current) || rowsRef.current || editsRef.current
    if (list) list.focus()
    else onGone()
  })

  useEffect(() => {
    if (!row || !editsRef.current) return
    editsRef.current.scrollTop = edits.findIndex((e) => e.id === row.edit) * ROW_HEIGHT
    editsRef.current.focus()
  }, [row]) // eslint-disable-line react-hooks/exhaustive-deps

  const over = totals.rows > 0 && totals.unfinished === 0
  const retry = (rows: number[]) => { if (connected) void RetrySFTPTransfers(tab, rows) }

  return (
    <>
      {/* Always there, so that the words are a change and get read. */}
      <div className="visually-hidden" aria-live="polite">
        {over && `Transfers finished.${totals.failed > 0 ? ` ${totals.failed.toLocaleString()} failed.` : ''}`}
      </div>
      {(totals.rows > 0 || edits.length > 0) && (
        <section
          ref={sectionRef}
          className="sftp-transfers"
          aria-labelledby={`${tab}-transfers`}
          onMouseDown={(e) => { if ((e.target as Element).closest('button')) e.preventDefault() }} // the pane keeps the focus
          onKeyDown={(e) => { if (e.repeat && (e.key === 'Enter' || e.key === ' ')) e.preventDefault() }}
        >
          <div className="sftp-transfers__header">
            <h2 className="sftp-transfers__title" id={`${tab}-transfers`}>{totals.rows > 0 ? 'Transfers' : 'Editing'}</h2>
            <span className="sftp-transfers__text">{totals.rows > 0 ? headerText(totals) : amount(fileCount(edits), 'file')}</span>
            {totals.rows === 0 ? null : totals.unfinished > 0 ? (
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
          {edits.length > 0 && (
            <div ref={editsRef} className="sftp-transfers__rows" role="list" aria-label="Edits" tabIndex={0} style={{ height: Math.min(edits.length, ROWS_SHOWN) * ROW_HEIGHT }}>
              <div className="sftp-list__rows" style={{ height: edits.length * ROW_HEIGHT }}>
                {edits.map((e, i) => {
                  const name = editName(e)
                  const text = editText(e, connected)
                  const failed = e.state === 'failed' && !e.missing // then there is nothing to upload again
                  const several = e.edited > 0 && edits.some((other) => other !== e && other.key === e.key && e.key !== '')
                  const coming = e.state === 'opening'
                  return (
                    <div key={e.id} className="sftp-row" role="listitem" style={{ top: i * ROW_HEIGHT }}>
                      <PencilSquareIcon className="sftp-row__icon" role="img" aria-label={e.app ? `Open in ${e.app}` : `Edit of ${name}`} />
                      <span className="sftp-row__name" title={`${e.path || name}${several ? `, edited ${shownDate(e.edited / 1000)}` : ''}`}>{name}</span>
                      <span className="sftp-row__detail sftp-transfers__state" title={e.missing ? `${text}. Open the file again to go on.` : text}>{text}</span>
                      {((coming && e.got < e.size) || (e.app && e.state === 'uploading')) && <EditBar key={e.state} edit={e} late={!coming} />}
                      {coming && (
                        <button key="cancel" type="button" className="tab-bar__icon-button" aria-label={`Cancel ${name}`} title="Cancel" onClick={() => void StopSFTPEdit(e.id)}>
                          <XMarkIcon aria-hidden="true" />
                        </button>
                      )}
                      {e.tab && (e.state === 'open' || e.missing) && (
                        <button key="stop" type="button" className="button button--secondary" aria-label={`Stop Uploading ${name}`} title={`Later saves in ${e.app} stay on this Mac`}
                          onClick={() => void StopSFTPEdit(e.id)}>Stop Uploading</button>
                      )}
                      {(failed || e.state === 'kept') && (
                        <>
                          {!e.gone && !e.unreadable && (
                            <button key="upload" type="button" className="button button--secondary" aria-label={`${failed ? 'Upload Again' : 'Upload'} ${name}`} aria-disabled={!connected || undefined}
                              onClick={() => { if (connected) void (e.tab ? SaveSFTPEditAgain : UploadSFTPEdit)(e.id) }}>{failed ? 'Upload Again' : 'Upload'}</button>
                          )}
                          <button key="details" type="button" className="button button--secondary" aria-label={`Details ${name}`} onClick={onShowEdits}>Details…</button>
                        </>
                      )}
                    </div>
                  )
                })}
              </div>
            </div>
          )}
          {totals.rows > 0 && <div ref={rowsRef} className="sftp-transfers__rows" role="list" aria-label="Transfers" tabIndex={0} style={{ height }} onScroll={(e) => setTop(e.currentTarget.scrollTop)}>
            <div className="sftp-list__rows" style={{ height: totals.rows * ROW_HEIGHT }}>
              {shown.rows.map((r, i) => {
                const { label, Icon } = KINDS[r.kind]
                const name = r.name || amount(r.of, 'item')
                const [size, bytes] = r.kind === 'delete' ? [r.files, r.filesDone] : [r.size, r.bytes]
                const text = rowText(r)
                const moving = r.state === 'running' || r.state === 'stalled' || r.state === 'asking'
                return (
                  <div key={r.id} className="sftp-row" role="listitem" aria-posinset={shown.first + i + 1} aria-setsize={totals.rows} style={{ top: (shown.first + i) * ROW_HEIGHT }}>
                    <Icon className="sftp-row__icon" role="img" aria-label={label} />
                    <span className="sftp-row__name" title={r.from}>{name}</span>
                    <span className={`sftp-row__detail sftp-transfers__state${r.part ? ' sftp-transfers__state--part' : ''}`} title={text}>{text}</span>
                    {/* The text says the same. */}
                    {moving && <progress className="preview-receiving__bar" aria-hidden="true" {...(r.reading ? {} : { max: Math.max(1, size), value: bytes })} />}
                    {(moving || r.state === 'waiting') && (
                      <button type="button" className="tab-bar__icon-button" aria-label={`Cancel ${name}`} title="Cancel" onClick={() => void CancelSFTPTransfers(tab, [r.id])}>
                        <XMarkIcon aria-hidden="true" />
                      </button>
                    )}
                    {r.retry && (
                      <button type="button" className="button button--secondary" aria-label={`Retry ${r.name}`} aria-disabled={!connected || undefined} onClick={() => retry([r.id])}>Retry</button>
                    )}
                    {r.kind === 'delete' && (r.state === 'partly' || r.state === 'failed') && (
                      <button type="button" className="button button--secondary" aria-label={`Delete Again ${name}`} aria-disabled={!connected || undefined} onClick={() => { if (connected) onDeleteAgain(r.id, r.name) }}>Delete Again…</button>
                    )}
                    {hasDetails(r) && (
                      <button type="button" className="button button--secondary" aria-label={`Details ${name}`} onClick={() => onDetails(r.id, r.name, r.of)}>Details…</button>
                    )}
                  </div>
                )
              })}
            </div>
          </div>}
        </section>
      )}
    </>
  )
}
