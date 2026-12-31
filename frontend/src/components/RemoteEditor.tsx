import React, { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { ExclamationTriangleIcon, InformationCircleIcon, XMarkIcon } from '@heroicons/react/24/outline'
import { CancelSFTPConnect, ConnectSFTP, DraftSFTPEdit, ReconnectSFTP, SaveSFTPEdit, type SFTPEdit, type SFTPProblem, type SFTPState } from '../wailsjs/go/main/App'
import { findAll } from '../lib/textFind'
import { TextHistory, type Range } from '../lib/textHistory'
import { shownTime } from '../lib/fileList'
import { FindBar } from './FindBar/FindBar'

const PAUSE = 800 // ms after the last key; with the call itself that is within a second
const STEADY = 2000 // ms while typing goes on, and after a copy that failed; one of 500,000 bytes takes the page about 2 ms (31-RESULTS.md)

interface RemoteEditorProps {
  /** As Go told it last. */
  edit: SFTPEdit
  /** What the text area starts with; later values change nothing. */
  text: string
  /** After Get Server's Version: what the user's own is called in Downloads. */
  copy?: string
  /** The connection of its SFTP tab. */
  sftp?: SFTPState
  /** Its tab is in front, and has no question open. */
  active: boolean
  /** The state for the tab, '' for none. */
  onWord: (word: string) => void
  /** Takes the function that puts the newest text on this Mac's disk, with save also on its way to the server, and says whether it is there; null when the editor is gone. */
  onKeep: (keep: ((save?: boolean) => Promise<boolean>) | null) => void
}

/** Find while its bar is open: what is asked for, and what was found in which text; at is the current one of hits, -1 for none. */
interface Find { query: string; exact: boolean; text: string; length: number; hits: number[]; at: number }

/** What bar, tab and Save say; of several states the first counts. dirty: the text isn't what the server got last. */
function wordsOf(edit: SFTPEdit, dirty: boolean): { bar: string; tab: string; save?: 'on' | 'off'; spoken?: boolean } {
  if (edit.readOnly) return { bar: 'Read-only', tab: '' }
  if (edit.state === 'waiting') return { bar: 'Waiting for your answer', tab: 'waiting', save: 'off' }
  if (edit.state === 'failed') return { bar: 'Not uploaded', tab: 'not uploaded', save: 'on', spoken: true }
  if (edit.state === 'uploading') return { bar: 'Uploading…', tab: 'uploading', save: 'off' }
  if (dirty) return { bar: 'Edited', tab: 'edited', save: 'on' }
  return { bar: edit.saved > 0 ? `Saved on the server at ${shownTime(edit.saved)}` : '', tab: '', save: 'off', spoken: true }
}

interface Told { text: string; info?: boolean; button?: string; act?: () => void }

/** What is wrong with the upload and with the link, and what to press (31-UI-SPEC section 7). */
function troubles(edit: SFTPEdit, sftp: SFTPState | undefined, changed: boolean, save: () => void): Told[] {
  const all: Told[] = []
  const link = sftp?.link || 'up'
  if (edit.state === 'failed') all.push({
    text: `Not uploaded: ${edit.reason}.${edit.cut ? ' The file on the server is cut short until you upload again.' : ''} Your edit is kept on this Mac.`,
    ...(link === 'up' && { button: 'Upload Again', act: save }),
  })
  if (!sftp || link === 'up') return all
  if (link === 'gone') return [...all, { text: `SSH connection lost, and this tab can't reconnect.${changed ? ' Close it to keep your changes for later.' : ''}` }]
  if (link === 'connecting' || link === 'reconnecting') return [...all, {
    text: `Connecting to ${sftp.server}…${sftp.notice && ` ${sftp.notice}`}`, info: true, button: 'Cancel', act: () => void CancelSFTPConnect(sftp.tab),
  }]
  return [...all, {
    text: link === 'failed' ? "Couldn't reconnect. The SFTP tab says why." // of a server with another key, which needs more than a sentence
      : sftp.reason ? `Couldn't reconnect: ${sftp.reason}.`
      : `SSH connection lost.${edit.readOnly ? '' : ' You can go on editing. Saves are uploaded after you reconnect.'}`,
    button: 'Reconnect',
    act: () => void (link === 'lost' ? ReconnectSFTP : ConnectSFTP)(sftp.tab),
  }]
}

/**
 * Portty 31 (FILE-04): a text file of a server. The text area holds the text by itself, so that typing draws
 * nothing: React never writes it. This compares it with what the server got last, and has its undo; everything else
 * Go tells.
 */
export function RemoteEditor({ edit, text, copy: kept, sftp, active, onWord, onKeep }: RemoteEditorProps): React.ReactElement {
  const root = useRef<HTMLDivElement>(null)
  const area = useRef<HTMLTextAreaElement>(null)
  const given = useRef(text) // what Go has on the disk
  const asked = useRef('') // what Save gave it last
  const onServer = useRef(edit.state === 'open' ? text : null) // null: not a text this page had
  const saved = useRef(edit.saved)
  const [dirty, setDirty] = useState(onServer.current === null)
  const [told, setTold] = useState(true) // the banner of a read-only file
  const [where, setWhere] = useState(!!kept) // the banner about Downloads
  const compare = () => setDirty(area.current!.value !== onServer.current)
  // Not as defaultValue: React would write all of that into the text area again at every key.
  useLayoutEffect(() => { area.current!.value = text }, [])

  // Go carries out calls side by side, so an older text could arrive after a newer one: one at a time.
  const line = useRef<Promise<unknown>>(Promise.resolve())
  const [calls, setCalls] = useState(0)
  const [refused, setRefused] = useState('') // why the last text wasn't taken: Go's edit doesn't say it when Go doesn't know the edit, or didn't answer
  const behind = useRef(false) // the same, for draft: Go still says that a text isn't kept
  const give = (call: typeof DraftSFTPEdit): Promise<boolean> => {
    const now = area.current!.value
    setCalls((n) => n + 1)
    const done = line.current.then(() => call(edit.id, now)).then(
      (problem: SFTPProblem) => {
        setRefused(problem.code && problem.reason)
        behind.current = !!problem.code
        if (problem.code) return false
        given.current = now
        if (call === SaveSFTPEdit) asked.current = now
        return true
      },
      (err) => { console.error('[RemoteEditor] an edit was not kept:', err); setRefused('Portty made a mistake'); behind.current = true; return false },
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
  const waits = useRef<Promise<boolean>>(null) // one at most, or they pile up when a disk is slower than STEADY
  const draft = (): Promise<boolean> => {
    stopClocks()
    return waits.current ??= (async () => {
      for (let last; last !== line.current;) await (last = line.current)
      waits.current = null // a later one has a later text
      return !area.current || area.current.value === given.current && !behind.current || give(DraftSFTPEdit)
    })()
  }
  const typed = (e: React.FormEvent) => {
    compare()
    if (find) later(recount)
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
    onKeep(async (save) => {
      if (save) return give(SaveSFTPEdit)
      do { if (!(await draft())) return false } while (area.current && area.current.value !== given.current)
      return true
    })
    area.current!.setSelectionRange(0, 0)
    return () => { onKeep(null); stopClocks(); clearTimeout(waiting.current?.timer) }
  }, [])

  const last = useRef<HTMLElement>(null) // what had the keyboard here
  const takeKeys = () => (last.current?.isConnected ? last.current : area.current!).focus({ preventScroll: true })
  useEffect(() => { if (active) takeKeys() }, [active])

  // Find. A text area can't mark a match while another field has the keyboard, so a copy of the text lies behind it with the mark.
  const [find, setFind] = useState<Find | null>(null)
  const [asks, setAsks] = useState(0) // how often ⌘F was pressed
  const copy = useRef<HTMLDivElement>(null)
  const show = useRef(false) // the current match is to be scrolled to
  useEffect(() => {
    const field = asks > 0 && root.current!.querySelector<HTMLInputElement>('.find-bar__input')
    if (field) { field.focus(); field.select() }
  }, [asks])
  const openFind = () => {
    if (!find) setFind({ query: '', exact: false, text: '', length: 0, hits: [], at: -1 })
    setAsks((n) => n + 1)
  }
  /** Counts, and takes the first match from this place on. */
  const count = (f: Find, from: number): Find => {
    const now = area.current!.value
    const hits = findAll(now, f.query, f.exact)
    return { ...f, text: now, length: f.query.length, hits, at: hits.length ? Math.max(0, hits.findIndex((h) => h >= from)) : -1 }
  }
  const search = (f: Find): Find => { show.current = true; return count(f, area.current!.selectionStart) }
  /** The text changed: the current match stays the same one, wherever it is now. */
  const recount = (f: Find): Find => {
    const cursor = area.current!.selectionEnd
    if (f.at < 0) return count(f, cursor)
    const moved = area.current!.value.length - f.text.length
    return count(f, f.hits[f.at] + (cursor <= f.hits[f.at] + Math.max(0, moved) ? moved : 0))
  }
  // Counting waits until typing pauses, as in the terminal.
  const waiting = useRef<{ how: (f: Find) => Find; timer: number }>(null)
  const later = (how: (f: Find) => Find) => {
    clearTimeout(waiting.current?.timer)
    waiting.current = { how, timer: window.setTimeout(() => { waiting.current = null; setFind((f) => f && how(f)) }, 100) }
  }
  /** What find is once nothing is waiting. */
  const settled = (f: Find): Find => {
    const w = waiting.current
    if (!w) return f
    clearTimeout(w.timer)
    waiting.current = null
    return w.how(f)
  }
  const go = (by: 1 | -1) => {
    if (!find) return
    const counted = !waiting.current
    const f = settled(find)
    show.current = true
    setFind(counted && f.at >= 0 ? { ...f, at: (f.at + by + f.hits.length) % f.hits.length } : f)
  }
  const closeFind = () => {
    const f = settled(find!)
    if (f.at >= 0) area.current!.setSelectionRange(f.hits[f.at], f.hits[f.at] + f.length)
    setFind(null)
    area.current!.focus()
  }
  const follow = () => {
    if (!copy.current) return
    copy.current.style.width = `${area.current!.clientWidth}px` // without the scroll bar
    copy.current.scrollTop = area.current!.scrollTop
  }
  useLayoutEffect(() => {
    if (!find) return
    follow()
    const el = area.current!
    const mark = copy.current!.querySelector('mark')
    if (mark && show.current) {
      const top = mark.offsetTop
      if (top < el.scrollTop + 56 || top + mark.offsetHeight > el.scrollTop + el.clientHeight) el.scrollTop = top - el.clientHeight / 2 // 56: the bar
      follow()
    }
    show.current = false
  }, [find])
  const finding = find !== null
  useEffect(() => {
    if (!finding) return
    const sizes = new ResizeObserver(follow)
    sizes.observe(area.current!)
    return () => sizes.disconnect()
  }, [finding])

  const saveRef = useRef<HTMLButtonElement>(null)
  const onKeyDown = (e: React.KeyboardEvent) => {
    if (e.defaultPrevented || e.ctrlKey || e.altKey || e.nativeEvent.isComposing || e.keyCode === 229) return // 229: an input method's key
    const inText = e.target === area.current
    const key = e.key.toLowerCase()
    const act =
      e.metaKey && key === 's' && !e.shiftKey ? () => { if (!e.repeat && (words.save === 'on' || edit.state === 'uploading')) void give(SaveSFTPEdit) } // Go does it after the one that runs
      : e.metaKey && key === 'f' && !e.shiftKey ? openFind
      : e.metaKey && key === 'g' ? () => go(e.shiftKey ? -1 : 1)
      : find && !e.metaKey && key === 'escape' ? closeFind
      : inText && e.metaKey && key === 'z' ? () => step(e.shiftKey)
      : inText && !edit.readOnly && !e.metaKey && key === 'tab' ? () => { if (e.shiftKey) saveRef.current!.focus(); else document.execCommand('insertText', false, '\t') }
      : null
    if (!act) return
    e.preventDefault()
    act()
  }

  const place = `${edit.path} on ${edit.server}`
  const unsafe = edit.unsafe || refused
  const hit = find && find.at >= 0 ? find.hits[find.at] : -1
  return (
    // A click on anything but a field leaves the keyboard here: ⌘S and ⌘F are heard nowhere else.
    <div ref={root} className="editor" onKeyDown={onKeyDown} onFocus={(e) => { last.current = e.target }}
      onMouseDown={(e) => {
        if ((e.target as Element).closest('textarea, input')) return
        e.preventDefault()
        if (!root.current!.contains(document.activeElement)) takeKeys()
      }}>
      <div className="editor__bar">
        <span className="editor__path" title={place}>{place}</span>
        <span className="editor__state">
          {/* Read out only when the server has it, or hasn't. */}
          <span role="status">{words.spoken ? words.bar : ''}</span>
          {words.spoken ? '' : words.bar}
        </span>
        {words.save && (
          <button ref={saveRef} type="button" className="button button--primary" aria-disabled={words.save === 'off' || undefined}
            onClick={() => { if (words.save === 'on') void give(SaveSFTPEdit) }}>
            Save
          </button>
        )}
      </div>
      {where && (
        <Banner info text={`Your version is in Downloads as “${kept}”.`} onDismiss={() => { setWhere(false); area.current!.focus() }} />
      )}
      {edit.readOnly && told && (
        <Banner info text="The server doesn't let you change this file, so it's open for reading only."
          onDismiss={() => { setTold(false); area.current!.focus() }} />
      )}
      {/* Another button for each state: a press meant for the old one must not reach the next. */}
      {troubles(edit, sftp, words.tab !== '', () => void give(SaveSFTPEdit)).map(({ act, ...told }) => (
        <Banner key={`${told.button} ${told.text}`} {...told} onAct={act && (() => { act(); area.current!.focus() })} />
      ))}
      {unsafe && <Banner text={`Portty can't keep a safety copy on this Mac: ${unsafe}. Your newest text is only in this window, so copy it somewhere safe.`} />}
      <div className="editor__body">
        {find && (
          <div ref={copy} className="editor__copy" aria-hidden="true">
            {/* The last line break makes an empty last line as high as the text area has it. */}
            {hit >= 0 && <>{find.text.slice(0, hit)}<mark>{find.text.slice(hit, hit + find.length)}</mark>{`${find.text.slice(hit + find.length)}\n`}</>}
          </div>
        )}
        {find && (
          <FindBar label={`Find in ${edit.name}`} plain query={find.query} matchCount={find.hits.length} currentMatchIndex={find.at}
            onQueryChange={(query) => { setFind({ ...find, query }); later(search) }}
            searchOptions={{ caseSensitive: find.exact, regex: false, wholeWord: false }}
            onSearchOptionsChange={(o) => setFind(search({ ...find, exact: o.caseSensitive }))}
            onNext={() => go(1)} onPrev={() => go(-1)} onClose={closeFind} />
        )}
        <textarea ref={area} className="editor__text" aria-label={`${edit.name}, ${place}${edit.readOnly ? ', read-only' : ''}`} readOnly={edit.readOnly}
          onInput={typed} onScroll={follow}
          onCompositionStart={() => { known.current.select = selected(); composing.current = true }} onCompositionEnd={() => { composing.current = false; remember(true) }}
          spellCheck={false} autoCorrect="off" autoCapitalize="off" autoComplete="off" />
      </div>
    </div>
  )
}

interface BannerProps { text: string; info?: boolean; button?: string; onAct?: () => void; onDismiss?: () => void }

function Banner({ text, info, button, onAct, onDismiss }: BannerProps): React.ReactElement {
  const Icon = info ? InformationCircleIcon : ExclamationTriangleIcon
  const down = useRef(false)
  return (
    <div className={info ? 'banner banner--info' : 'banner banner--warning'} role="status">
      <Icon className="banner__icon" aria-hidden="true" />
      <span className="banner__message" title={text}>{text}</span>
      {onAct && (
        <button type="button" className="banner__action"
          // The keyboard goes to the text then, where a Return that is still held would make new lines.
          onKeyDown={(e) => { if (e.key === 'Enter') { e.preventDefault(); down.current ||= !e.repeat } }}
          onKeyUp={(e) => { if (e.key === 'Enter' && down.current) { down.current = false; onAct() } }}
          onClick={(e) => { if (e.detail < 2) onAct() }}>
          {button}
        </button>
      )}
      {onDismiss && (
        <button type="button" className="banner__dismiss" onClick={onDismiss} aria-label="Dismiss">
          <XMarkIcon aria-hidden="true" />
        </button>
      )}
    </div>
  )
}
