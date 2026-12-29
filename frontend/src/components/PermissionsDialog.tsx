// Portty 30 (SFTP-08): the permissions of items on the server (30-UI-SPEC section 7).
import React, { useEffect, useRef, useState } from 'react'
import type { SFTPItem } from '../wailsjs/go/main/App'
import { useDialogFocus } from '../lib/useDialogFocus'

const WHO = ['Owner', 'Group', 'Everyone']
const WHAT = ['Read', 'Write', 'Execute']
const ALL = 0o777
const bitOf = (who: number, what: number) => 0o400 >> (3 * who + what)

interface PermissionsDialogProps {
  /** false while another dialog is in front; what was changed stays. */
  isOpen: boolean
  /** Without the links, which have no permissions of their own. */
  items: SFTPItem[]
  links: number
  /** Changes these bits and no others. Resolves to what went wrong; null closes the dialog. left: as in MoveDialog. */
  change: (set: number, clear: number, left: () => boolean) => Promise<string | null>
  onClose: () => void
}

export function PermissionsDialog({ isOpen, items, links, change, onClose }: PermissionsDialogProps): React.ReactElement | null {
  const dialogRef = useRef<HTMLFormElement>(null)
  const fieldRef = useRef<HTMLInputElement>(null)
  // The bits that the user gave a value. A number gives it to all nine.
  const [touched, setTouched] = useState({ set: 0, clear: 0 })
  const [typed, setTyped] = useState<string | null>(null) // null: the number follows the boxes
  const [refused, setRefused] = useState(false) // an unfinished number was sent
  const [error, setError] = useState<string | null>(null)
  const [saving, setSaving] = useState(false)
  const leftRef = useRef(false)
  useEffect(() => { leftRef.current = false; return () => { leftRef.current = true } }, [])
  useDialogFocus(dialogRef, { onCancel: onClose, active: isOpen })
  if (!isOpen) return null

  // null: the items differ.
  const was = (bit: number) => {
    const n = items.filter((i) => i.mode & bit).length
    return n === items.length ? true : n === 0 ? false : null
  }
  const now = (bit: number) => (touched.set & bit ? true : touched.clear & bit ? false : was(bit))
  const bits = WHO.flatMap((_, who) => WHAT.map((_, what) => bitOf(who, what)))
  const number = bits.some((b) => now(b) === null) ? '' : bits.reduce((n, b) => (now(b) ? n | b : n), 0).toString(8).padStart(3, '0')
  const unfinished = typed !== null && !/^[0-7]{3}$/.test(typed)
  const wrong = unfinished && (refused || !/^[0-7]{0,3}$/.test(typed)) ? 'Enter three digits from 0 to 7.' : error

  const edit = (next: { set: number; clear: number }, text: string | null) => {
    if (saving) return
    setTouched(next)
    setTyped(text)
    setRefused(false)
    setError(null)
  }
  const toggle = (bit: number) => edit(now(bit)
    ? { set: touched.set & ~bit, clear: touched.clear | bit }
    : { set: touched.set | bit, clear: touched.clear & ~bit }, null)
  const type = (text: string) => {
    const n = /^[0-7]{3}$/.test(text) ? parseInt(text, 8) : null
    edit(n === null ? touched : { set: n, clear: ALL & ~n }, text === '' && number === '' ? null : text)
  }
  const submit = async (e: React.FormEvent) => {
    e.preventDefault()
    if (saving) return
    if (unfinished) {
      setRefused(true)
      fieldRef.current?.focus()
      return
    }
    setSaving(true)
    const said = await change(touched.set, touched.clear, () => leftRef.current)
    if (leftRef.current) return
    if (said === null) { onClose(); return }
    setError(said)
    setSaving(false)
  }

  const folders = items.some((i) => i.kind === 'folder')
  const captions = [
    folders && 'For a folder, Execute means opening it.',
    folders && "Items inside the folders aren't changed.",
    links > 0 && (links === 1 ? '1 link is left out.' : `${links.toLocaleString()} links are left out.`),
    items.some((i) => i.mode & ~ALL) && 'Special bits stay as they are.',
  ].filter((c) => c !== false)

  return (
    <div className="dialog-scrim">
      <form
        ref={dialogRef}
        className="dialog sftp-question"
        role="dialog"
        aria-modal="true"
        aria-labelledby="sftp-permissions-title"
        aria-describedby={captions.length > 0 ? 'sftp-permissions-captions' : undefined}
        onSubmit={(e) => void submit(e)}
        // A Return still held from the list changes nothing.
        onKeyDown={(e) => { if (e.key === 'Enter' && e.repeat) e.preventDefault() }}
      >
        <h2 className="dialog__title" id="sftp-permissions-title">{`Permissions for ${items.length === 1 ? `“${items[0].name}”` : `${items.length.toLocaleString()} Items`}`}</h2>
        <div className="dialog__body">
          <div className="sftp-permissions">
            <span />
            {WHAT.map((what) => <span key={what} aria-hidden="true">{what}</span>)}
            {WHO.map((who, row) => (
              <React.Fragment key={who}>
                <span aria-hidden="true">{who}</span>
                {WHAT.map((what, col) => {
                  const is = now(bitOf(row, col))
                  return (
                    <input
                      key={what}
                      type="checkbox"
                      aria-label={`${who}, ${what.toLowerCase()}`}
                      aria-checked={is === null ? 'mixed' : undefined}
                      ref={(el) => { if (el) el.indeterminate = is === null }}
                      checked={is === true}
                      onChange={() => toggle(bitOf(row, col))}
                    />
                  )
                })}
              </React.Fragment>
            ))}
            <label htmlFor="sftp-permissions-number">Number</label>
            <input
              ref={fieldRef}
              id="sftp-permissions-number"
              type="text"
              inputMode="numeric"
              className="settings-input"
              value={typed ?? number}
              placeholder="Mixed"
              readOnly={saving}
              aria-invalid={(unfinished && wrong !== null) || undefined}
              aria-describedby={wrong !== null ? 'sftp-permissions-error' : undefined}
              spellCheck={false}
              autoComplete="off"
              onChange={(e) => type(e.target.value)}
            />
          </div>
          {captions.length > 0 && <div className="sftp-permissions__captions" id="sftp-permissions-captions">{captions.map((c) => <span key={c}>{c}</span>)}</div>}
          {wrong !== null && <p className="dialog__error" id="sftp-permissions-error" role="alert">{wrong}</p>}
        </div>
        <div className="dialog__buttons">
          <button type="button" className="button button--secondary" data-dialog-cancel="" onClick={onClose}>Cancel</button>
          <button type="submit" className="button button--primary" data-dialog-primary="" disabled={saving || !(unfinished || bits.some((b) => now(b) !== was(b)))}>Change Permissions</button>
        </div>
      </form>
    </div>
  )
}
