// Portty 28 (CONN-01): the New and Edit Connection sheet (UI-SPEC section 2).
// It holds no validation rule: Go judges the fields and words the messages.
import React, { useEffect, useRef, useState } from 'react'
import {
  ChooseKeyFile, RemoveSavedSignIn, SaveConnection, SavedSignIn, ValidateConnection,
  type Connection, type SavedSignInResult,
} from '../wailsjs/go/main/App'
import { removeBody, savedLine } from '../lib/signInCopy'
import { useDialogFocus } from '../lib/useDialogFocus'
import { RegenerateKeyModal } from './RegenerateKeyModal'

const AUTH = [
  { id: 'auto', label: 'Automatic', caption: 'Uses your SSH config, SSH agent and keys, then asks for a password.' },
  { id: 'key', label: 'Key File', caption: 'Tries this key first. If it has a passphrase, ssh asks for it in the tab.' },
  { id: 'password', label: 'Password', caption: "ssh asks for the password in the tab. Keys aren't tried." },
]
const OFFER = [
  { id: '', label: 'Passwords', caption: 'After a sign-in that works, Portty asks whether to save the password or key passphrase.' },
  { id: 'key', label: 'Passwords and Key', caption: 'Also offers to save the private key you signed in with.' },
  { id: 'never', label: 'Never', caption: "Portty won't ask. Anything already saved is still used until you remove it." },
]
/** As laid out, so focus lands on the first invalid one. */
const FIELDS = ['name', 'host', 'port', 'user', 'auth', 'keyFile'] as const
type Field = (typeof FIELDS)[number]

// macOS would otherwise "correct" host names and paths.
const PLAIN = { type: 'text', spellCheck: false, autoCapitalize: 'off', autoComplete: 'off', autoCorrect: 'off' } as const

interface ConnectionSheetProps {
  /** id '' creates a connection; a set id changes that one. */
  initial: Connection
  /** An invalid record's errors, shown from the start. */
  initialErrors?: Record<string, string>
  onSaved: () => void
  onClose: () => void
}

export function ConnectionSheet({ initial, initialErrors, onSaved, onClose }: ConnectionSheetProps): React.ReactElement {
  const [fields, setFields] = useState(initial)
  const [errors, setErrors] = useState(initialErrors ?? {})
  // Errors wait for the first Save; an invalid record shows them at once.
  const [shown, setShown] = useState(!!initialErrors)
  const [keyMissing, setKeyMissing] = useState(false)
  const [saving, setSaving] = useState(false)
  const [failure, setFailure] = useState<string | null>(null)
  // What is saved in the Keychain for this connection; null while it is read.
  const [signIn, setSignIn] = useState<SavedSignInResult | null>(null)
  const [removing, setRemoving] = useState(false)
  // Remove takes its own button away: the focus then goes to Offer to save.
  const removedRef = useRef(false)
  const fieldsRef = useRef(fields)
  const savingRef = useRef(false)
  // Only the newest check's answer counts.
  const checkRef = useRef(0)
  const dialogRef = useRef<HTMLFormElement>(null)
  const inputs = useRef<Partial<Record<Field, HTMLElement | null>>>({})
  useDialogFocus(dialogRef, { onCancel: () => { if (!savingRef.current) onClose() } })

  async function check(next: Connection, replaceErrors: boolean) {
    const mine = ++checkRef.current
    try {
      const r = await ValidateConnection(next)
      if (mine !== checkRef.current) return
      setKeyMissing(r.keyMissing)
      if (replaceErrors) setErrors(r.fieldErrors)
    } catch (err) {
      console.warn('[ConnectionSheet] ValidateConnection failed:', err) // Save checks again
    }
  }
  // Only the key file caption: the record's own errors may say more than a check of these fields.
  // eslint-disable-next-line react-hooks/exhaustive-deps
  useEffect(() => { void check(initial, false) }, [])

  async function readSaved() {
    if (!initial.id) return // nothing can be saved for a new connection
    try {
      setSignIn(await SavedSignIn(initial.id))
    } catch (err) {
      console.warn('[ConnectionSheet] SavedSignIn failed:', err) // then no line
    }
  }
  // eslint-disable-next-line react-hooks/exhaustive-deps
  useEffect(() => { void readSaved() }, [])

  // After the confirm has handed focus back to a button that is now gone.
  useEffect(() => {
    if (removing || !removedRef.current) return
    removedRef.current = false
    dialogRef.current?.querySelector<HTMLElement>('[data-offer][tabindex="0"]')?.focus()
  }, [removing])

  async function removeSaved() {
    if (await RemoveSavedSignIn(initial.id)) {
      throw new Error("Couldn't remove it: the Keychain on this Mac is locked or didn't answer. Unlock it, then try again.")
    }
    removedRef.current = true
    await readSaved()
    setRemoving(false)
  }

  function set(field: Field | 'offerToSave', value: string) {
    fieldsRef.current = { ...fieldsRef.current, [field]: value }
    setFields(fieldsRef.current)
    void check(fieldsRef.current, true)
  }

  async function save(e: React.FormEvent) {
    e.preventDefault()
    if (savingRef.current) return // a second Return must not save twice
    savingRef.current = true
    checkRef.current++
    setSaving(true)
    setFailure(null)
    try {
      const r = await SaveConnection(fieldsRef.current)
      if (r.fieldErrors) {
        setShown(true)
        setErrors(r.fieldErrors)
        const first = FIELDS.find((f) => r.fieldErrors![f])
        if (first) inputs.current[first]?.focus()
      } else if (r.error) {
        setFailure(r.error)
      } else {
        onSaved()
        return
      }
    } catch (err) {
      setFailure(String(err))
    }
    savingRef.current = false
    setSaving(false)
  }

  async function choose() {
    const path = await ChooseKeyFile()
    if (path) set('keyFile', path)
  }

  const error = (f: Field) => (shown ? errors[f] : undefined)
  const described = (f: Field, also?: string) => ({
    'aria-invalid': error(f) ? true : undefined,
    'aria-describedby': [error(f) && `connection-${f}-error`, also].filter(Boolean).join(' ') || undefined,
  })
  const errorLine = (f: Field) =>
    error(f) && <p className="dialog__error" id={`connection-${f}-error`}>{error(f)}</p>
  const input = (f: Exclude<Field, 'auth'>, placeholder: string, extra: React.InputHTMLAttributes<HTMLInputElement> = {}) => (
    <input
      {...PLAIN}
      {...extra}
      {...described(f, extra['aria-describedby'])}
      id={`connection-${f}`}
      ref={(el) => { inputs.current[f] = el }}
      className="settings-input"
      placeholder={placeholder}
      value={fields[f]}
      onChange={(e) => set(f, e.target.value)}
    />
  )
  const label = (f: Field, text: string) => <label className="new-session-modal__section-label" htmlFor={`connection-${f}`}>{text}</label>

  const host = fields.host.trim()
  const user = fields.user.trim()
  const auth = AUTH.find((a) => a.id === fields.auth)
  const offer = OFFER.find((o) => o.id === fields.offerToSave)
  const offerCaption = offer?.id === 'key' && fields.auth === 'password' ? "Keys aren't used while Authentication is Password." : offer?.caption
  const missing = fields.auth === 'key' && keyMissing
  const kinds = signIn?.status === 'ok' ? signIn.kinds : []
  // A saved key stands in only for the file and details it was saved for.
  const savedKey = kinds.includes('key') && !signIn!.differs && fields.keyFile === initial.keyFile
  const unlessSaved = (caption: string) =>
    kinds.length ? caption.replace(' in the tab.', " in the tab, unless it's saved.") : caption
  const savedText = signIn && (
    signIn.status === 'locked' ? "Couldn't check what's saved: the Keychain on this Mac is locked or didn't answer."
      : signIn.status === 'daemon_outdated'
        ? "Portty's background service on this Mac is too old to manage saved sign-ins. Relaunch Portty to update it."
        : kinds.length === 0 ? 'Nothing is saved for this connection.'
          : savedLine(kinds, signIn.target) + (signIn.differs ? ' Those details have changed, so Portty asks again.' : '')
  )

  return (
    <>
    <div className="dialog-scrim">
      <form
        ref={dialogRef}
        className="dialog connection-sheet"
        role="dialog"
        aria-modal="true"
        aria-labelledby="connection-sheet-title"
        noValidate
        onSubmit={(e) => void save(e)}
      >
        <h2 className="dialog__title" id="connection-sheet-title">{initial.id ? 'Edit Connection' : 'New Connection'}</h2>
        <div className="dialog__body">
          <div className="connection-sheet__field">
            {label('name', 'Name')}
            {input('name', host ? (user ? `${user}@${host}` : host) : 'user@host')}
            {errorLine('name')}
          </div>
          <div className="connection-sheet__field connection-sheet__row">
            <div className="connection-sheet__grow">
              {label('host', 'Host')}
              {input('host', 'server.example.com', { 'aria-required': true })}
              {errorLine('host')}
            </div>
            <div className="connection-sheet__port">
              {label('port', 'Port')}
              {input('port', '22', { inputMode: 'numeric' })}
              {errorLine('port')}
            </div>
          </div>
          <div className="connection-sheet__field">
            {label('user', 'User')}
            {input('user', 'Default')}
            {errorLine('user')}
          </div>
          <div className="connection-sheet__field">
            <span className="new-session-modal__section-label" id="connection-auth-label">Authentication</span>
            <div
              className="share-segbar settings-appearance"
              role="radiogroup"
              aria-labelledby="connection-auth-label"
              {...described('auth', auth && 'connection-auth-caption')}
              onKeyDown={(e) => {
                if (e.key !== 'ArrowLeft' && e.key !== 'ArrowRight') return
                e.preventDefault()
                const i = AUTH.findIndex((a) => a.id === fields.auth)
                const next = AUTH[(i + (e.key === 'ArrowRight' ? 1 : -1) + AUTH.length) % AUTH.length].id
                e.currentTarget.querySelector<HTMLElement>(`[data-auth="${next}"]`)?.focus()
                set('auth', next)
              }}
            >
              {AUTH.map((a, i) => {
                const on = a.id === fields.auth
                // One tab stop, also when a hand-edited value matches no choice.
                const stop = on || (!auth && i === 0)
                return (
                  <button
                    key={a.id}
                    ref={stop ? (el) => { inputs.current.auth = el } : undefined}
                    type="button"
                    role="radio"
                    data-auth={a.id}
                    aria-checked={on}
                    tabIndex={stop ? 0 : -1}
                    className={on ? 'share-seg is-active' : 'share-seg'}
                    onClick={() => set('auth', a.id)}
                  >
                    {a.label}
                  </button>
                )
              })}
            </div>
            {auth && <p className="connection-sheet__caption" id="connection-auth-caption">{unlessSaved(auth.caption)}</p>}
            {errorLine('auth')}
          </div>
          {fields.auth === 'key' && (
            <div className="connection-sheet__field">
              {label('keyFile', 'Key file')}
              <div className="connection-sheet__row">
                <div className="connection-sheet__grow">
                  {input('keyFile', '~/.ssh/id_ed25519', { 'aria-describedby': missing ? 'connection-key-missing' : undefined })}
                </div>
                <button type="button" className="button button--secondary" onClick={() => void choose()}>Choose…</button>
              </div>
              {missing && (
                <p className="connection-sheet__caption" id="connection-key-missing">
                  {`No file at this path on this Mac.${savedKey ? ' The saved key is used.' : ''}`}
                </p>
              )}
              {errorLine('keyFile')}
            </div>
          )}
          <div className="connection-sheet__field">
            <span className="new-session-modal__section-label" id="connection-offer-label">Offer to save</span>
            <div
              className="share-segbar settings-appearance"
              role="radiogroup"
              aria-labelledby="connection-offer-label"
              aria-describedby={offer && 'connection-offer-caption'}
              onKeyDown={(e) => {
                if (e.key !== 'ArrowLeft' && e.key !== 'ArrowRight') return
                e.preventDefault()
                const i = OFFER.findIndex((o) => o.id === fields.offerToSave)
                const next = OFFER[(i + (e.key === 'ArrowRight' ? 1 : -1) + OFFER.length) % OFFER.length].id
                e.currentTarget.querySelector<HTMLElement>(`[data-offer="${next}"]`)?.focus()
                set('offerToSave', next)
              }}
            >
              {OFFER.map((o, i) => {
                const on = o.id === fields.offerToSave
                return (
                  <button
                    key={o.id}
                    type="button"
                    role="radio"
                    data-offer={o.id}
                    aria-checked={on}
                    tabIndex={on || (!offer && i === 0) ? 0 : -1}
                    className={on ? 'share-seg is-active' : 'share-seg'}
                    onClick={() => set('offerToSave', o.id)}
                  >
                    {o.label}
                  </button>
                )
              })}
            </div>
            {offer && <p className="connection-sheet__caption" id="connection-offer-caption">{offerCaption}</p>}
          </div>
          {savedText && (
            <div className="connection-sheet__field connection-sheet__saved">
              <p className="connection-sheet__caption connection-sheet__grow" id="connection-saved">{savedText}</p>
              {kinds.length > 0 && (
                <button type="button" className="button button--secondary" aria-describedby="connection-saved" onClick={() => setRemoving(true)}>
                  Remove…
                </button>
              )}
            </div>
          )}
          <p className="connection-sheet__caption connection-sheet__field">
            Other options, such as ProxyJump, come from ~/.ssh/config.
          </p>
          {failure && (
            <p className="dialog__error" role="alert">{`Couldn't save the connection: ${failure}. Fix that, then save again.`}</p>
          )}
        </div>
        <div className="dialog__buttons">
          <button type="button" className="button button--secondary" data-dialog-cancel="" disabled={saving} onClick={onClose}>Cancel</button>
          <button type="submit" className="button button--primary" data-dialog-primary="" disabled={saving}>Save Connection</button>
        </div>
      </form>
    </div>
    {/* After the sheet in the DOM, so it is the topmost dialog. */}
    <RegenerateKeyModal
      isOpen={removing}
      titleId="remove-saved-title"
      title={`Remove what's saved for “${initial.name || (initial.user ? `${initial.user}@${initial.host}` : initial.host)}”?`}
      body={kinds.length ? removeBody(kinds) : ''}
      confirmLabel="Remove Saved Sign-In"
      actingLabel="Removing…"
      cancelLabel="Cancel"
      destructive
      onConfirm={removeSaved}
      onCancel={() => setRemoving(false)}
    />
    </>
  )
}
