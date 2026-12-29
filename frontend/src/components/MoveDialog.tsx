// Portty 30 (SFTP-06): where to move items to, as a path (30-UI-SPEC section 7).
import React, { useEffect, useRef, useState } from 'react'
import { useDialogFocus } from '../lib/useDialogFocus'

interface MoveDialogProps {
  /** false while another dialog is in front; what was typed stays. */
  isOpen: boolean
  /** The item's, when it is one. */
  name: string
  count: number
  /** The folder they are in. */
  path: string
  /** Resolves to what is wrong with the path; null closes the dialog. left: it is closed already, and only the pane can say it. */
  move: (path: string, left: () => boolean) => Promise<string | null>
  onClose: () => void
}

export function MoveDialog({ isOpen, name, count, path, move, onClose }: MoveDialogProps): React.ReactElement | null {
  const dialogRef = useRef<HTMLFormElement>(null)
  const fieldRef = useRef<HTMLInputElement>(null)
  const [text, setText] = useState(path)
  const [error, setError] = useState<string | null>(null)
  const [moving, setMoving] = useState(false)
  const leftRef = useRef(false)
  useEffect(() => { leftRef.current = false; return () => { leftRef.current = true } }, [])
  // Also while it moves: a disk that no longer answers must not hold the whole window.
  useDialogFocus(dialogRef, { onCancel: onClose, active: isOpen })
  useEffect(() => { fieldRef.current?.select() }, [isOpen])
  if (!isOpen) return null

  const submit = async (e: React.FormEvent) => {
    e.preventDefault()
    if (moving) return
    if (text === '' || text === path) { onClose(); return }
    setMoving(true)
    const wrong = await move(text, () => leftRef.current)
    if (leftRef.current) return // onClose could close another dialog by now
    if (wrong === null) { onClose(); return }
    setError(wrong)
    setMoving(false)
  }
  const items = `${count.toLocaleString()} Items`

  return (
    <div className="dialog-scrim">
      <form
        ref={dialogRef}
        className="dialog sftp-question"
        role="dialog"
        aria-modal="true"
        aria-labelledby="sftp-move-title"
        onSubmit={(e) => void submit(e)}
        // A Return still held from the menu moves nothing.
        onKeyDown={(e) => { if (e.key === 'Enter' && e.repeat) e.preventDefault() }}
      >
        <h2 className="dialog__title" id="sftp-move-title">{count === 1 ? `Move “${name}”` : `Move ${items}`}</h2>
        <div className="dialog__body">
          <label className="new-session-modal__section-label" htmlFor="sftp-move-field">To folder</label>
          <input
            ref={fieldRef}
            id="sftp-move-field"
            type="text"
            className="settings-input"
            value={text}
            readOnly={moving}
            aria-invalid={error !== null || undefined}
            aria-describedby={error !== null ? 'sftp-move-error' : undefined}
            spellCheck={false}
            autoCapitalize="off"
            autoCorrect="off"
            autoComplete="off"
            onChange={(e) => { setText(e.target.value); setError(null) }}
          />
          {error !== null && <p className="dialog__error" id="sftp-move-error" role="alert">{error}</p>}
        </div>
        <div className="dialog__buttons">
          <button type="button" className="button button--secondary" data-dialog-cancel="" onClick={onClose}>Cancel</button>
          <button type="submit" className="button button--primary" data-dialog-primary="" disabled={moving}>{count === 1 ? 'Move Item' : `Move ${items}`}</button>
        </div>
      </form>
    </div>
  )
}
