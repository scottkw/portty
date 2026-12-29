// Portty 30 (SFTP-12): one question of an SFTP sign-in (30-UI-SPEC section 8). ssh and the
// server wrote the text in it, so it is only ever text, in a box of its own.
import React, { useRef } from 'react'
import type { SFTPQuestion } from '../wailsjs/go/main/App'
import { useDialogFocus } from '../lib/useDialogFocus'

/** Words of ssh or of a server, line breaks kept. */
export function SSHText({ text }: { text: string }): React.ReactElement {
  // Focusable, so that the keyboard can scroll it.
  return <div className="sftp-said" role="group" aria-label="Message from ssh" tabIndex={0}>{text}</div>
}

/** What each kind of question is called, what its field is for, and its two buttons. */
function words(q: SFTPQuestion, server: string): { title: string; field?: string; no: string; yes: string } {
  switch (q.kind) {
    case 'password': return { title: `Sign In to ${server}`, field: 'Password', no: 'Cancel', yes: 'Sign In' }
    case 'passphrase': return { title: 'Unlock Key', field: `Passphrase for ${q.key}`, no: 'Cancel', yes: 'Unlock Key' }
    case 'confirm': return { title: 'ssh Has a Question', no: 'No', yes: 'Yes' }
    case 'hostkey': return { title: `First Connection to ${server}`, no: 'Cancel', yes: 'Trust and Connect' }
  }
  return { title: `${server} Needs an Answer`, field: 'Answer', no: 'Cancel', yes: 'Send Answer' }
}

interface SftpSignInDialogProps {
  server: string
  /** Give the dialog a key that changes with it: the field must be empty for the next one. */
  question: SFTPQuestion
  /** ok false gives the sign-in up. */
  onAnswer: (ok: boolean, answer: string) => void
}

export function SftpSignInDialog({ server, question, onAnswer }: SftpSignInDialogProps): React.ReactElement {
  const dialogRef = useRef<HTMLFormElement>(null)
  const fieldRef = useRef<HTMLInputElement>(null)
  const { title, field, no, yes } = words(question, server)
  const cancel = () => onAnswer(false, '')
  // Never the button that says yes: a Return meant for something else must not trust a server.
  useDialogFocus(dialogRef, { onCancel: cancel, initialFocus: field ? 'first-input' : 'cancel' })

  const submit = (e: React.FormEvent) => {
    e.preventDefault()
    const input = fieldRef.current
    onAnswer(true, input ? input.value : 'yes')
    if (input) input.value = ''
  }
  const described = [question.line && 'sftp-question-line', question.other && 'sftp-question-other'].filter(Boolean).join(' ') || undefined

  return (
    <div className="dialog-scrim">
      <form
        ref={dialogRef}
        className="dialog sftp-question"
        role="dialog"
        aria-modal="true"
        aria-labelledby="sftp-question-title"
        aria-describedby={field ? undefined : 'sftp-question-body'}
        onSubmit={submit}
        // A Return still held from the question before, or from a list, answers nothing.
        onKeyDown={(e) => { if (e.key === 'Enter' && e.repeat) e.preventDefault() }}
      >
        <h2 className="dialog__title" id="sftp-question-title">{title}</h2>
        <div className="dialog__body" id="sftp-question-body">
          {question.kind === 'hostkey' && (
            <p>This Mac doesn't know this server yet. Compare the fingerprint below with one you got from whoever runs the server.</p>
          )}
          {question.kind !== 'password' && question.kind !== 'passphrase' && <SSHText text={question.text} />}
          {question.kind === 'hostkey' && <p>If you connect, the key is added to ~/.ssh/known_hosts.</p>}
          {question.other && (
            <p id="sftp-question-other">This question can come from a server on the way. A saved password never answers it.</p>
          )}
          {question.line && <p id="sftp-question-line">{question.line}</p>}
          {field && (
            <>
              <label className="new-session-modal__section-label" htmlFor="sftp-question-field">{field}</label>
              <input
                ref={fieldRef}
                id="sftp-question-field"
                type="password"
                className="settings-input"
                autoComplete="off"
                aria-describedby={described}
              />
            </>
          )}
        </div>
        <div className="dialog__buttons">
          <button
            type="button"
            className="button button--secondary"
            data-dialog-cancel=""
            onClick={() => (question.kind === 'confirm' ? onAnswer(true, 'no') : cancel())}
          >
            {no}
          </button>
          <button type="submit" className="button button--primary" data-dialog-primary="">{yes}</button>
        </div>
      </form>
    </div>
  )
}
