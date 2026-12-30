import React, { useEffect, useRef, useState } from 'react'
import { ExclamationTriangleIcon, InformationCircleIcon, XMarkIcon } from '@heroicons/react/24/outline'
import { DraftSFTPEdit, SaveSFTPEdit, type SFTPEdit, type SFTPProblem } from '../wailsjs/go/main/App'
import { TextHistory, type Range } from '../lib/textHistory'

const times = new Intl.DateTimeFormat(undefined, { timeStyle: 'short' })

const PAUSE = 800 // ms after the last key; with the call itself that is within a second
const STEADY = 5000 // ms while typing goes on, and after a copy that failed

interface RemoteEditorProps {
  /** As Go told it last. */
  edit: SFTPEdit
  /** What the text area starts with; later values change nothing. */
  text: string
  /** Its tab is in front. */
  active: boolean
  /** The state for the tab, '' for none. */
  onWord: (word: string) => void
  /** Takes the function that puts the newest text on this Mac's disk, and says whether it is there; null when the editor is gone. */
  onKeep: (keep: (() => Promise<boolean>) | null) => void
}

/** What bar, tab and Save say; of several states the first counts. dirty: the text isn't what the server got last. */
function wordsOf(edit: SFTPEdit, dirty: boolean): { bar: string; tab: string; save?: 'on' | 'off'; spoken?: boolean } {
  if (edit.readOnly) return { bar: 'Read-only', tab: '' }
  if (edit.state === 'waiting') return { bar: 'Waiting for your answer', tab: 'waiting', save: 'off' }
  if (edit.state === 'failed') return { bar: 'Not uploaded', tab: 'not uploaded', save: 'on', spoken: true }
  if (edit.state === 'uploading') return { bar: 'Uploading…', tab: 'uploading', save: 'off' }
  if (dirty) return { bar: 'Edited', tab: 'edited', save: 'on' }
  return { bar: edit.saved > 0 ? `Saved on the server at ${times.format(edit.saved)}` : '', tab: '', save: 'off', spoken: true }
}

/**
 * Portty 31 (FILE-04): a text file of a server. The text area holds the text by itself, so that typing draws
 * nothing: React never writes it. This compares it with what the server got last, and has its undo; everything else
 * Go tells.
 */
export function RemoteEditor({ edit, text, active, onWord, onKeep }: RemoteEditorProps): React.ReactElement {
  const area = useRef<HTMLTextAreaElement>(null)
  const given = useRef(text) // what Go has on the disk
  const asked = useRef('') // what Save gave it last
  const onServer = useRef(edit.state === 'open' ? text : null) // null: not a text this page had
  const saved = useRef(edit.saved)
  const [dirty, setDirty] = useState(onServer.current === null)
  const [told, setTold] = useState(true) // the banner of a read-only file
  const compare = () => setDirty(area.current!.value !== onServer.current)

  // Go carries out calls side by side, so an older text could arrive after a newer one: one at a time.
  const line = useRef<Promise<unknown>>(Promise.resolve())
  const [calls, setCalls] = useState(0)
  const give = (call: typeof DraftSFTPEdit): Promise<boolean> => {
    const now = area.current!.value
    setCalls((n) => n + 1)
    const done = line.current.then(() => call(edit.id, now)).then(
      (problem: SFTPProblem) => {
        if (problem.code) return false
        given.current = now
        if (call === SaveSFTPEdit) asked.current = now
        return true
      },
      (err) => { console.error('[RemoteEditor] an edit was not kept:', err); return false },
    ).then((ok) => {
      setCalls((n) => n - 1)
      if (!ok && area.current) steady.current ||= window.setTimeout(draft, STEADY)
      return ok
    })
    line.current = done
    return done
  }

  // The safety copy (FILE-06). It is compared once the calls before it are answered: only then is it known what this Mac has.
  const soon = useRef(0)
  const steady = useRef(0)
  const stopClocks = () => { clearTimeout(soon.current); clearTimeout(steady.current); soon.current = steady.current = 0 }
  const draft = async (): Promise<boolean> => {
    stopClocks()
    for (let last; last !== line.current;) await (last = line.current)
    return !area.current || area.current.value === given.current || give(DraftSFTPEdit)
  }
  const typed = (e: React.FormEvent) => {
    compare()
    if (!stepping.current && !composing.current) remember(/^(insertText|deleteContent(Backward|Forward))$/.test((e.nativeEvent as InputEvent).inputType))
    clearTimeout(soon.current)
    soon.current = window.setTimeout(draft, PAUSE)
    steady.current ||= window.setTimeout(draft, STEADY)
  }

  // Undo, for this text alone.
  const history = useRef<TextHistory>(null)
  history.current ??= new TextHistory()
  const known = useRef<{ text: string; select: Range }>({ text, select: [0, 0] }) // before the next change
  const stepping = useRef(false)
  const composing = useRef(false) // an input method is at work: what it makes is one step
  const selected = (): Range => [area.current!.selectionStart, area.current!.selectionEnd]
  const remember = (typing: boolean) => {
    const now = { text: area.current!.value, select: selected() }
    history.current!.record(known.current.text, now.text, known.current.select, now.select, typing)
    known.current = now
  }
  const step = (forward: boolean) => {
    const el = area.current!
    const change = composing.current ? null : forward ? history.current!.redo() : history.current!.undo()
    if (!change) return
    const { from, to, text, select } = change
    const want = el.value.slice(0, from) + text + el.value.slice(to)
    // The end goes in as typing does, never by value: macOS announces its menu's Undo only while its own list has steps
    // (31-RESULTS.md, fact undo). Not all of it: WebKit takes 30 ms for each line of that, a minute for a large file.
    const put = (start: number, end: number, piece: string) => {
      const last = Array.from(piece.slice(-2)).pop() ?? ''
      if (piece.length > last.length) {
        el.setRangeText(piece.slice(0, -last.length), start, end, 'end')
        start = end = el.selectionEnd
      }
      el.setSelectionRange(start, end)
      document.execCommand(piece ? 'insertText' : 'delete', false, last)
    }
    stepping.current = true
    put(from, to, text)
    if (el.value !== want) put(0, el.value.length, want) // WebKit can take a letter with its accent
    stepping.current = false
    if (el.value !== want) history.current = new TextHistory() // the other steps don't fit this text
    el.setSelectionRange(...select)
    el.blur() // WebKit scrolls to the cursor only for a key, and for a text area that gets the keyboard
    el.focus()
    known.current = { text: el.value, select }
  }
  useEffect(() => {
    const el = area.current!
    // The menu's Undo and Redo name the text area of macOS's last step, which can be a hidden one.
    const before = (e: InputEvent) => {
      const here = document.activeElement === el
      if (e.inputType === 'historyUndo' || e.inputType === 'historyRedo') {
        if (here || e.target === el) e.preventDefault()
        if (here) step(e.inputType === 'historyRedo')
      } else if (e.target === el && !composing.current) known.current.select = selected()
    }
    document.addEventListener('beforeinput', before, true)
    return () => document.removeEventListener('beforeinput', before, true)
  }, [])

  // Go's state is about the last text it got, so it counts once no call is under way.
  useEffect(() => {
    if (calls > 0) return
    if (edit.state === 'open') onServer.current = given.current
    else if (edit.state === 'edited' && edit.saved !== saved.current) onServer.current = asked.current // typing went on since
    else return
    saved.current = edit.saved
    compare()
  }, [edit, calls])

  const words = wordsOf(edit, dirty)
  useEffect(() => { onWord(words.tab) }, [words.tab])
  useEffect(() => {
    onKeep(async () => {
      do { if (!(await draft())) return false } while (area.current && area.current.value !== given.current)
      return true
    })
    area.current!.setSelectionRange(0, 0)
    return () => { onKeep(null); stopClocks() }
  }, [])

  useEffect(() => { if (active) area.current!.focus({ preventScroll: true }) }, [active])

  const saveRef = useRef<HTMLButtonElement>(null)
  const onKeyDown = (e: React.KeyboardEvent) => {
    if (e.defaultPrevented || e.ctrlKey || e.altKey || e.nativeEvent.isComposing || e.keyCode === 229) return // 229: an input method's key
    const inText = e.target === area.current
    const key = e.key.toLowerCase()
    const act =
      e.metaKey && key === 's' && !e.shiftKey ? () => { if (words.save === 'on' || edit.state === 'uploading') void give(SaveSFTPEdit) } // Go does it after the one that runs
      : inText && e.metaKey && key === 'z' ? () => step(e.shiftKey)
      : inText && !edit.readOnly && !e.metaKey && key === 'tab' ? () => { if (e.shiftKey) saveRef.current!.focus(); else document.execCommand('insertText', false, '\t') }
      : null
    if (!act) return
    e.preventDefault()
    act()
  }

  const place = `${edit.path} on ${edit.server}`
  return (
    <div className="editor" onKeyDown={onKeyDown}>
      <div className="editor__bar">
        <span className="editor__path" title={place}>{place}</span>
        <span className="editor__state">
          {/* Read out only when the server has it, or hasn't. */}
          <span role="status">{words.spoken ? words.bar : ''}</span>
          {words.spoken ? '' : words.bar}
        </span>
        {words.save && (
          <button ref={saveRef} type="button" className="button button--primary" onMouseDown={(e) => e.preventDefault() /* the keyboard stays in the text */} aria-disabled={words.save === 'off' || undefined}
            onClick={() => { if (words.save === 'on') void give(SaveSFTPEdit) }}>
            Save
          </button>
        )}
      </div>
      {edit.readOnly && told && (
        <Banner info text="The server doesn't let you change this file, so it's open for reading only."
          onDismiss={() => { setTold(false); area.current!.focus() }} />
      )}
      {edit.state === 'failed' && <Banner text={`Not uploaded: ${edit.reason}. Your edit is kept on this Mac.`} />}
      {edit.unsafe && <Banner text={`Portty can't keep a safety copy on this Mac: ${edit.unsafe}. Save soon.`} />}
      <textarea ref={area} className="editor__text" aria-label={`${edit.name}, ${place}`} defaultValue={text} readOnly={edit.readOnly} onInput={typed}
        onCompositionStart={() => { composing.current = true }} onCompositionEnd={() => { composing.current = false; remember(true) }}
        spellCheck={false} autoCorrect="off" autoCapitalize="off" autoComplete="off" />
    </div>
  )
}

function Banner({ text, info, onDismiss }: { text: string; info?: boolean; onDismiss?: () => void }): React.ReactElement {
  const Icon = info ? InformationCircleIcon : ExclamationTriangleIcon
  return (
    <div className={info ? 'banner banner--info' : 'banner banner--warning'} role="status">
      <Icon className="banner__icon" aria-hidden="true" />
      <span className="banner__message" title={text}>{text}</span>
      {onDismiss && (
        <button type="button" className="banner__dismiss" onClick={onDismiss} aria-label="Dismiss">
          <XMarkIcon aria-hidden="true" />
        </button>
      )}
    </div>
  )
}
