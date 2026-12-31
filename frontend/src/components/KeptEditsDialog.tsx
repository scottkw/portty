// Portty 31 (FILE-06): what is only on this Mac, after a crash, a closed tab or Keep for Later (31-UI-SPEC section 8).
import React, { useEffect, useRef, useState } from 'react'
import { DiscardSFTPEdit, SaveSFTPEditCopy, SFTPEdits, type SFTPEdit } from '../wailsjs/go/main/App'
import { shownDate } from '../lib/fileList'
import { editName } from '../lib/keptEdits'
import { useDialogFocus } from '../lib/useDialogFocus'
import { RegenerateKeyModal } from './RegenerateKeyModal'

const CUT = 'The file on the server may be cut short.'

const movedText = (moved: string[]) => (moved.length === 0 ? ''
  : moved.length === 1 ? `“${moved[0]}” was beside your edit and is in Downloads now.`
  : `${moved.length.toLocaleString()} other items were beside your edit and are in Downloads now.`)

interface KeptEditsDialogProps {
  /** Those without an editor, and those that a Mac app has and whose upload failed; not one whose copy alone is missing. */
  edits: SFTPEdit[]
  onUpload: (edit: SFTPEdit) => void
  onClose: () => void
}

export function KeptEditsDialog({ edits, onUpload, onClose }: KeptEditsDialogProps): React.ReactElement {
  const [discarding, setDiscarding] = useState('')
  const [said, setSaid] = useState<{ text: string; failed: boolean; last?: boolean }>({ text: '', failed: false }) // last: also after the last entry
  const savingRef = useRef(false)
  // Go tries again to read what it couldn't, and tells what it finds with edits:state.
  useEffect(() => { void SFTPEdits() }, [])
  const none = edits.length === 0
  const over = none && !discarding && !said.last
  useEffect(() => { if (over) onClose() }, [over]) // eslint-disable-line react-hooks/exhaustive-deps

  const saveCopy = async (e: SFTPEdit) => {
    if (savingRef.current) return
    savingRef.current = true
    setSaid({ text: '', failed: false })
    try {
      const { name, problem } = await SaveSFTPEditCopy(e.id)
      if (problem.code) setSaid({ text: `Couldn't save the copy: ${problem.reason}.`, failed: true })
      else if (name) setSaid({ text: `Saved as “${name}”.`, failed: false })
    } finally { savingRef.current = false }
  }

  const asked = edits.find((e) => e.id === discarding)
  if (asked) return (
    <RegenerateKeyModal
      isOpen
      titleId="discard-edit-title"
      title={`Discard your edit of “${editName(asked)}”?`}
      body={`Your changes${asked.edited ? ` from ${shownDate(asked.edited / 1000)}` : ''} are deleted from this Mac. The file on the server stays as it is. This can't be undone.${asked.app ? ` If it's still open in ${asked.app}, close it there without saving.` : ''}${asked.cut ? ` ${CUT}` : ''}`}
      confirmLabel="Discard Edit"
      actingLabel="Discarding…"
      cancelLabel="Cancel"
      destructive
      onConfirm={async () => {
        const { moved, problem } = await DiscardSFTPEdit(asked.id)
        const text = movedText(moved)
        if (problem.code) throw new Error(`Couldn't discard the edit: ${problem.reason}.${text && ` ${text}`}`)
        setSaid({ text, failed: false, last: text !== '' })
        setDiscarding('')
      }}
      onCancel={() => setDiscarding('')}
    />
  )
  return <List edits={edits} said={said} onUpload={onUpload} onSave={(e) => void saveCopy(e)} onDiscard={(e) => setDiscarding(e.id)} onClose={onClose} />
}

interface ListProps {
  edits: SFTPEdit[]
  said: { text: string; failed: boolean }
  onUpload: (edit: SFTPEdit) => void
  onSave: (edit: SFTPEdit) => void
  onDiscard: (edit: SFTPEdit) => void
  onClose: () => void
}

function List({ edits, said, onUpload, onSave, onDiscard, onClose }: ListProps): React.ReactElement {
  const dialogRef = useRef<HTMLDivElement>(null)
  useDialogFocus(dialogRef, { onCancel: onClose, initialFocus: 'primary' })
  const button = (e: SFTPEdit, label: string, off: boolean, act: (e: SFTPEdit) => void) => (
    <button type="button" className="button button--secondary" aria-label={`${label.replace('…', '')} ${editName(e)}`} aria-disabled={off || undefined}
      onClick={() => { if (!off) act(e) }}>{label}</button>
  )
  return (
    <div className="dialog-scrim">
      <div ref={dialogRef} className="dialog edits-dialog" role="dialog" aria-modal="true" aria-labelledby="edits-title" aria-describedby={edits.length === 0 ? 'edits-said' : 'edits-text'}>
        <h2 className="dialog__title" id="edits-title">Edits Not on the Server</h2>
        <div className="dialog__body" hidden={edits.length === 0}>
          <p id="edits-text">They stay on this Mac until you upload or discard them.</p>
          <ul>
            {[...edits].sort((a, b) => b.edited - a.edited).map((e) => (
              <li key={e.id}>
                <h3 className="edits-dialog__name">{editName(e)}</h3>
                {e.path && <p className="dialog__secondary">{e.path} on {e.server}{e.edited > 0 && `, edited ${shownDate(e.edited / 1000)}`}</p>}
                {e.cut && <p className="dialog__secondary">{CUT}</p>}
                {e.gone && <p className="dialog__secondary">Its connection was deleted.</p>}
                {e.unreadable && <p className="dialog__secondary">Portty can&apos;t read this copy: {e.unreadable}.</p>}
                <div className="edits-dialog__buttons">
                  {!e.gone && button(e, 'Upload', !!e.unreadable || e.state === 'uploading', onUpload)}
                  {button(e, 'Save a Copy…', !!e.unreadable, onSave)}
                  {button(e, 'Discard…', e.state === 'uploading', onDiscard)}
                </div>
              </li>
            ))}
          </ul>
        </div>
        <p className={said.failed ? 'dialog__error' : 'edits-dialog__said'} id="edits-said" role="status">{said.text}</p>
        <div className="dialog__buttons">
          <button type="button" className="button button--primary" data-dialog-primary="" onClick={onClose}>Close</button>
        </div>
      </div>
    </div>
  )
}
