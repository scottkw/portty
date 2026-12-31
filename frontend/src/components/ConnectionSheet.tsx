// Portty 28 (CONN-01): the New and Edit Connection sheet (UI-SPEC section 2).
// It holds no validation rule: Go judges the fields and words the messages.
import React, { useEffect, useRef, useState } from 'react'
import {
  ChooseKeyFile, RemoveSavedSignIn, SaveConnection, SavedSignIn, SyncSignIn, ValidateConnection,
  type Connection, type SavedSignInResult, type SignInState,
} from '../wailsjs/go/main/App'
import { ICLOUD_CHANGED, removeBody, savedLine, SYNC_SIGN_IN_CAPTION, syncAsk, syncedLine, syncIsOn, syncLabel, syncNote, syncOffAsk, syncOffProblem, syncProblem } from '../lib/signInCopy'
import { CHANGED, DELETED, noKeyFile, NOT_SYNCED, SAVE_AS_NEW } from '../lib/syncCopy'
import { useDialogFocus } from '../lib/useDialogFocus'
import { EditQuestionDialog } from './EditQuestionDialog'
import { RegenerateKeyModal } from './RegenerateKeyModal'
import { Switch } from './Switch'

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
  /** It isn't in the list any more. */
  deleted?: boolean
  /** Another Mac deleted it, and it stays here without sync. */
  apart?: boolean
  /** The connection is shared with the user's other Macs, or will be once it is saved. */
  shared?: boolean
  onSaved: () => void
  onClose: () => void
}

export function ConnectionSheet({ initial, initialErrors, deleted = false, apart = false, shared = false, onSaved, onClose }: ConnectionSheetProps): React.ReactElement {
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
  // The switch at work, by its kind, and what went wrong with the last one.
  const [turning, setTurning] = useState<string | null>(null)
  const turningRef = useRef(false)
  const [syncError, setSyncError] = useState<{ kind: string; text: string } | null>(null)
  // The question about a switch: before it goes off, or which one to keep when iCloud Keychain has another one. write
  // put the one there that it is about.
  const [question, setQuestion] = useState<{ off: boolean; kind: string; write: string } | null>(null)
  // Another change meanwhile: the question whether to write over it, and what had the focus before.
  const [asking, setAsking] = useState(false)
  const askedFromRef = useRef<HTMLElement | null>(null)
  const [refused, setRefused] = useState(false) // a save said that it was deleted
  const gone = !!initial.id && (deleted || refused)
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
    const problem = await RemoveSavedSignIn(initial.id, syncedKinds)
    if (problem) {
      const left = await SavedSignIn(initial.id)
      if (left.status === 'ok') setSignIn(left) // without an answer the question stays as it is
      throw new Error(problem === 'changed' ? ICLOUD_CHANGED
        : "Couldn't remove it: the Keychain on this Mac is locked or didn't answer. Unlock it, then try again.")
    }
    removedRef.current = true
    await readSaved()
    setRemoving(false)
  }

  /** Turns a sign-in's switch. The background service moves the secret; here is only what became of it. */
  async function turn(kind: string, action: string, write: string) {
    if (turningRef.current) return
    turningRef.current = true
    setTurning(kind)
    setSyncError(null)
    let status = 'unreachable'
    let there = ''
    try {
      const r = await SyncSignIn(initial.id, kind, action, write)
      status = r.status
      there = r.write ?? ''
    } catch (err) {
      console.warn('[ConnectionSheet] SyncSignIn failed:', err)
    }
    if (status !== 'ok' && status !== 'differs') setSyncError({ kind, text: action.startsWith('off') ? syncOffProblem(status, kind) : syncProblem(status) })
    // After these nothing has changed, and a Keychain that doesn't answer has no new state to show.
    if (!['locked', 'no_access', 'unreachable'].includes(status)) await readSaved()
    turningRef.current = false
    setTurning(null)
    if (status === 'differs') ask(false, kind, there)
  }

  function ask(off: boolean, kind: string, write: string) {
    document.getElementById(`connection-sync-${kind}`)?.focus() // a click alone doesn't focus it; the question gives the focus back
    setQuestion({ off, kind, write })
  }

  function answer(action: string) {
    const asked = question!
    setQuestion(null)
    if (action !== 'cancel') void turn(asked.kind, action, asked.write)
  }

  // A switch can go while it works, as when its sign-in was removed elsewhere. The focus isn't lost with it.
  const wasTurning = useRef(false)
  useEffect(() => {
    const over = wasTurning.current && turning === null
    wasTurning.current = turning !== null
    if (!over || document.activeElement !== document.body) return
    const dialog = dialogRef.current
    ;(dialog?.querySelector<HTMLElement>('[data-remove-saved]') ?? dialog?.querySelector<HTMLElement>('[data-offer][tabindex="0"]'))?.focus()
  }, [turning])

  // Saving dims its button, which can lose it the focus before the question opens.
  useEffect(() => {
    if (asking) return
    askedFromRef.current?.focus()
    askedFromRef.current = null
  }, [asking])

  function set(field: Field | 'offerToSave', value: string) {
    fieldsRef.current = { ...fieldsRef.current, [field]: value }
    setFields(fieldsRef.current)
    void check(fieldsRef.current, true)
  }

  async function save(overwrite: boolean) {
    if (savingRef.current) return // a second Return must not save twice
    savingRef.current = true
    checkRef.current++
    setSaving(true)
    setFailure(null)
    const from = document.activeElement as HTMLElement | null
    let changed = false
    try {
      const c = gone ? { ...fieldsRef.current, id: '' } : fieldsRef.current
      const r = await SaveConnection(c, c.id && !overwrite ? initial : null)
      if (r.fieldErrors) {
        setShown(true)
        setErrors(r.fieldErrors)
        const first = FIELDS.find((f) => r.fieldErrors![f])
        if (first) inputs.current[first]?.focus()
      } else if (r.error) {
        setFailure(r.error)
      } else if (r.status === 'changed') {
        changed = true
        askedFromRef.current = from
      } else if (r.status === 'deleted') {
        setRefused(true)
      } else {
        onSaved()
        return
      }
    } catch (err) {
      setFailure(String(err))
    }
    savingRef.current = false
    setSaving(false)
    setAsking(changed)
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
  const known = !gone && signIn?.status === 'ok' ? signIn : null
  const kinds = known?.kinds ?? []
  const syncedKinds = known?.syncedKinds ?? []
  // The other Macs have only a shared connection, so nothing is put into iCloud Keychain for another one. What is
  // there already has its switch. For one that another Mac deleted it can only be turned off: that Mac takes the item away.
  const switches = (known?.states ?? []).filter((s) => s.state && (apart ? syncIsOn(s) : s.synced || (shared && !s.differs)))
  // A saved key stands in only for the file and details it was saved for.
  const savedKey = fields.keyFile === initial.keyFile &&
    (kinds.includes('key') ? !known!.differs : !!known?.states.some((s) => s.kind === 'key' && !s.differs))
  const unlessSaved = (caption: string) =>
    kinds.length + syncedKinds.length ? caption.replace(' in the tab.', " in the tab, unless it's saved.") : caption
  const savedText = !gone && signIn && (
    signIn.status === 'locked' ? "Couldn't check what's saved: the Keychain on this Mac is locked or didn't answer."
      : signIn.status === 'daemon_outdated'
        ? "Portty's background service on this Mac is too old to manage saved sign-ins. Relaunch Portty to update it."
        : [
            kinds.length > 0 && savedLine(kinds, signIn.target),
            kinds.length > 0 && signIn.differs && 'Those details have changed, so Portty asks again.',
            syncedKinds.length > 0 && syncedLine(syncedKinds, signIn.states.find((s) => s.synced)!.target),
          ].filter(Boolean).join(' ') || 'Nothing is saved for this connection.'
  )
  const signInSwitch = (s: SignInState) => {
    const id = `connection-sync-${s.kind}`
    const note = syncNote(s)
    return (
      <div className="connection-sheet__sync" key={s.kind}>
        <div className="connection-sheet__saved">
          <label className="connection-sheet__grow" htmlFor={id}>{syncLabel(s)}</label>
          <Switch
            id={id}
            checked={syncIsOn(s)}
            saving={turning !== null}
            describedBy={[note && `${id}-note`, 'connection-sync-caption'].filter(Boolean).join(' ')}
            onChange={() => { if (syncIsOn(s)) ask(true, s.kind, s.write); else void turn(s.kind, 'on', s.write) }}
          />
        </div>
        {note && <p className="connection-sheet__caption" id={`${id}-note`}>{note}</p>}
        {syncError?.kind === s.kind && <p className="dialog__error" role="alert">{syncError.text}</p>}
      </div>
    )
  }

  const name = initial.name || (initial.user ? `${initial.user}@${initial.host}` : initial.host)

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
        onSubmit={(e) => { e.preventDefault(); void save(false) }}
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
                  {noKeyFile(shared, savedKey)}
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
              {kinds.length + syncedKinds.length > 0 && (
                <button type="button" className="button button--secondary" data-remove-saved="" aria-describedby="connection-saved" onClick={() => setRemoving(true)}>
                  Remove…
                </button>
              )}
            </div>
          )}
          {switches.length > 0 && (
            <div className="connection-sheet__field">
              {switches.map(signInSwitch)}
              <p className="connection-sheet__caption" id="connection-sync-caption">{SYNC_SIGN_IN_CAPTION}</p>
            </div>
          )}
          {apart && <p className="connection-sheet__caption connection-sheet__field">{NOT_SYNCED}</p>}
          <p className="connection-sheet__caption connection-sheet__field">
            Other options, such as ProxyJump, come from ~/.ssh/config.
          </p>
          {gone && <p className="dialog__error" role="alert">{DELETED}</p>}
          {failure && (
            <p className="dialog__error" role="alert">{`Couldn't save the connection: ${failure}. Fix that, then save again.`}</p>
          )}
        </div>
        <div className="dialog__buttons">
          <button type="button" className="button button--secondary" data-dialog-cancel="" disabled={saving} onClick={onClose}>Cancel</button>
          <button type="submit" className="button button--primary" data-dialog-primary="" disabled={saving}>{gone ? SAVE_AS_NEW : 'Save Connection'}</button>
        </div>
      </form>
    </div>
    {/* After the sheet in the DOM, so it is the topmost dialog. */}
    <RegenerateKeyModal
      isOpen={removing && !gone}
      titleId="remove-saved-title"
      title={`Remove what's saved for “${name}”?`}
      body={removeBody(kinds, syncedKinds)}
      confirmLabel="Remove Saved Sign-In"
      actingLabel="Removing…"
      cancelLabel="Cancel"
      destructive
      onConfirm={removeSaved}
      onCancel={() => setRemoving(false)}
    />
    {question && !gone && (() => {
      const words = (question.off ? syncOffAsk : syncAsk)(question.kind, name)
      return <EditQuestionDialog ask={{ ...words, body: <p>{words.body}</p> }} problem="" busy={false} onAnswer={answer} />
    })()}
    <RegenerateKeyModal
      isOpen={asking && !gone}
      titleId="connection-changed-title"
      title={CHANGED.title(name)}
      body={CHANGED.body}
      confirmLabel={CHANGED.confirm}
      actingLabel={CHANGED.acting}
      cancelLabel="Cancel"
      destructive
      onConfirm={() => save(true)}
      onCancel={() => setAsking(false)}
    />
    </>
  )
}
