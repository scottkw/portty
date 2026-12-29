import React, { useEffect, useRef, useState } from 'react'
import { useDialogFocus } from '../lib/useDialogFocus'
import { QUIT_WARNING } from '../lib/shareDesktopCopy'

interface QuitConfirmModalProps {
  isOpen: boolean
  // null: the daemon did not answer in time, so the count is unknown (V-05b).
  sessions: Array<{ id: string; name: string }> | null
  // A click-to-share is active: every quit choice ends it (22-09), so the modal says so.
  sharing?: boolean
  // SFTP transfers that aren't finished, over all tabs.
  transfers?: number
  onQuitGUI: () => void
  onQuitAll: () => void
  onCancel: () => void
}

function QuitConfirmModal({ isOpen, sessions, sharing = false, transfers = 0, onQuitGUI, onQuitAll, onCancel }: QuitConfirmModalProps): React.ReactElement | null {
  const [acting, setActing] = useState(false)
  const dialogRef = useRef<HTMLDivElement>(null)
  // "Keep Running" first: both other choices end the GUI.
  useDialogFocus(dialogRef, { onCancel, initialFocus: 'cancel', active: isOpen })

  // Reset acting state when modal reopens
  useEffect(() => {
    if (isOpen) setActing(false)
  }, [isOpen])

  if (!isOpen) return null

  const visible = sessions?.slice(0, 5) ?? []
  const overflow = (sessions?.length ?? 0) - 5

  const subtitleText =
    sessions === null
      ? "Portty couldn't check whether any sessions are running."
      : sessions.length === 0
      ? 'No active sessions.'
      : sessions.length === 1
        ? 'You have 1 active session running.'
        : `You have ${sessions.length} active sessions running.`

  const none = sessions?.length === 0 && transfers === 0

  return (
    <div className="dialog-scrim">
      <div
        ref={dialogRef}
        className="dialog"
        role="dialog"
        aria-modal="true"
        aria-labelledby="quit-modal-title"
      >
        <h2 className="dialog__title" id="quit-modal-title">Quit Portty?</h2>
        <div className="dialog__body">
          {(sessions?.length !== 0 || none) && <p>{subtitleText}</p>}
          {transfers > 0 && (
            <p>
              {transfers === 1
                ? "1 SFTP transfer isn't finished. Quit Everything cancels it. Quit GUI Only lets it go on."
                : `${transfers.toLocaleString()} SFTP transfers aren't finished. Quit Everything cancels them. Quit GUI Only lets them go on.`}
            </p>
          )}
          {sharing && <p className="dialog__secondary">{QUIT_WARNING}</p>}
          {visible.length > 0 && (
            <div className="quit-modal__session-list">
              {visible.map((s) => (
                <div className="quit-modal__session-item" key={s.id}>
                  <span className="quit-modal__session-name">{s.name}</span>
                </div>
              ))}
              {overflow > 0 && (
                <span className="quit-modal__overflow dialog__secondary">...and {overflow} more</span>
              )}
            </div>
          )}
          {none && (
            <p className="quit-modal__no-sessions dialog__secondary">No active sessions.</p>
          )}
        </div>
        <div className="dialog__buttons">
          <button
            className="button button--secondary"
            data-dialog-cancel=""
            disabled={acting}
            onClick={onCancel}
          >
            Keep Running
          </button>
          <button
            className="button button--secondary"
            disabled={acting}
            onClick={() => { setActing(true); onQuitGUI() }}
          >
            Quit GUI Only
          </button>
          <button
            className="button button--primary"
            data-dialog-primary=""
            disabled={acting}
            onClick={() => { setActing(true); onQuitAll() }}
          >
            Quit Everything
          </button>
        </div>
      </div>
    </div>
  )
}

export { QuitConfirmModal }
