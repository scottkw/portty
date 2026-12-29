// Phase 29 (CRED-02, CRED-03): the question to save, in the banner stack. It
// takes no focus, and none from the terminal at a mouse press.
import React, { useLayoutEffect, useRef } from 'react'
import { ExclamationTriangleIcon, InformationCircleIcon, XMarkIcon } from '@heroicons/react/24/outline'
import { outcomeLine, saveButton, saveMessage, type SaveAsk } from '../lib/signInCopy'

interface SaveSignInBannerProps {
  ask: SaveAsk
  /** What became of the last answer; none yet when undefined. */
  outcome?: string
  busy?: boolean
  onSave: () => void
  onNever: () => void
  onDismiss: () => void
  /** Focus goes there when what held it leaves. */
  focusTerminal: () => void
}

export function SaveSignInBanner({ ask, outcome, busy, onSave, onNever, onDismiss, focusTerminal }: SaveSignInBannerProps): React.ReactElement {
  const node = useRef<HTMLDivElement>(null)
  const back = useRef(focusTerminal)
  back.current = focusTerminal
  // Read before React changes anything: a button that goes drops its focus.
  const held = node.current?.contains(document.activeElement) ?? false
  useLayoutEffect(() => {
    if (held && !node.current!.contains(document.activeElement)) back.current()
  })
  useLayoutEffect(() => {
    const el = node.current!
    return () => { if (el.contains(document.activeElement)) back.current() }
  }, [])

  const line = outcome === undefined ? null : outcomeLine(outcome, ask.mac)
  // Still a question: before an answer, and after a save that may work next time.
  const open = outcome === undefined || outcome === 'locked' || outcome === 'failed'
  const warning = line?.warning ?? false
  const Icon = warning ? ExclamationTriangleIcon : InformationCircleIcon
  const dismiss = open ? 'Not Now' : 'Dismiss'
  const press = (action: () => void) => () => { if (!busy) action() }

  return (
    <div ref={node} className={`banner ${warning ? 'banner--warning' : 'banner--info'}`} role="status" aria-live="polite" onMouseDown={(e) => e.preventDefault()}>
      <Icon className="banner__icon" aria-hidden="true" />
      <span className="banner__message">{line?.text ?? saveMessage(ask)}</span>
      {open && (
        <button type="button" className="banner__action" aria-disabled={busy || undefined} onClick={press(onSave)}>{saveButton(ask)}</button>
      )}
      {open && ask.replace.length === 0 && (
        <button type="button" className="banner__action" aria-disabled={busy || undefined} onClick={press(onNever)}>Never for This Connection</button>
      )}
      <button type="button" className="banner__dismiss" aria-label={dismiss} title={dismiss} aria-disabled={busy || undefined} onClick={press(onDismiss)}>
        <XMarkIcon aria-hidden="true" />
      </button>
    </div>
  )
}
