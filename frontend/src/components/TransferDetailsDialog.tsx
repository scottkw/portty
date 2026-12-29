// Portty 30 (SFTP-03, SFTP-04): what of a folder wasn't copied, or wasn't deleted, and why (30-UI-SPEC sections 5 and 7).
import React, { useEffect, useRef, useState } from 'react'
import { SFTPTransferDetails, type SFTPDetail, type SFTPDetails } from '../wailsjs/go/main/App'
import { useDialogFocus } from '../lib/useDialogFocus'

interface TransferDetailsDialogProps {
  tab: string
  row: number
  /** Empty for a delete of several items. */
  name: string
  /** How many items a delete was about; 0: it was a copy. */
  deleted: number
  onClose: () => void
}

export function TransferDetailsDialog({ tab, row, name, deleted, onClose }: TransferDetailsDialogProps): React.ReactElement {
  const dialogRef = useRef<HTMLDivElement>(null)
  useDialogFocus(dialogRef, { onCancel: onClose, initialFocus: 'primary' })
  const [details, setDetails] = useState<SFTPDetails | null>(null)
  const [problem, setProblem] = useState('')
  useEffect(() => {
    let alive = true
    SFTPTransferDetails(tab, row).then(
      (d) => { if (alive) setDetails(d) },
      (err: unknown) => { if (alive) setProblem(err instanceof Error ? err.message : String(err)) },
    )
    return () => { alive = false }
  }, [tab, row])

  const group = (id: string, title: string, lines: SFTPDetail[], more: number) => lines.length > 0 && (
    <section aria-labelledby={id}>
      <h3 className="new-session-modal__section-label" id={id}>{title}</h3>
      <ul>
        {lines.map((l, i) => <li key={i}><span>{l.path}</span><span className="dialog__secondary">{l.reason}</span></li>)}
      </ul>
      {more > 0 && <p>{`…and ${more.toLocaleString()} more`}</p>}
    </section>
  )

  return (
    <div className="dialog-scrim">
      <div ref={dialogRef} className="dialog sftp-details" role="dialog" aria-modal="true" aria-labelledby="sftp-details-title">
        <h2 className="dialog__title" id="sftp-details-title">{`${name ? `“${name}”` : `${deleted.toLocaleString()} items`}: What Wasn't ${deleted ? 'Deleted' : 'Copied'}`}</h2>
        {/* Focusable, so that the arrow keys can scroll it. */}
        <div className="dialog__body" tabIndex={0} role="group" aria-labelledby="sftp-details-title">
          {problem && <p>{`Couldn't read the list: ${problem}.`}</p>}
          {details && group('sftp-details-failed', 'Failed', details.failed, details.moreFailed)}
          {details && group('sftp-details-skipped', 'Skipped', details.skipped, details.moreSkipped)}
        </div>
        <div className="dialog__buttons">
          <button type="button" className="button button--primary" data-dialog-primary="" onClick={onClose}>Close</button>
        </div>
      </div>
    </div>
  )
}
