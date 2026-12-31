import React, { useCallback, useEffect, useImperativeHandle, useLayoutEffect, useMemo, useRef, useState } from 'react'
import {
  ArrowPathIcon,
  ArrowUpIcon,
  ChevronDownIcon,
  ChevronUpIcon,
  ComputerDesktopIcon,
  DocumentIcon,
  ExclamationTriangleIcon,
  FolderIcon,
  FolderPlusIcon,
  LinkIcon,
  ServerIcon,
  XMarkIcon,
} from '@heroicons/react/24/outline'
import {
  CopySFTPPaths, CountSFTPDelete, CountSFTPDeleteAgain, MoveSFTPItems, NewSFTPFolder, OpenSFTPFolder, RenameSFTPItem, SetSFTPPermissions, SFTPLinkTargets, StartSFTPTransfers, StopOpeningSFTPFile,
  TrashSFTPItems, UploadDroppedFiles, type SFTPChanged, type SFTPCountResult, type SFTPEdit, type SFTPFolder, type SFTPFolderResult, type SFTPItem, type SFTPProblem, type SFTPState, type SFTPTarget, type SFTPWhere,
} from '../wailsjs/go/main/App'
import { arrange, drawnRows, permissions, range, ROW_HEIGHT, shownDate, shownSize, typeAhead, type Sort, type SortKey } from '../lib/fileList'
import { formatSize } from '../lib/formatSize'
import { copyable as canCopy, type DropMeaning, type PaneHandle } from '../lib/paneDrag'
import { ContextMenu, isMenuKey, type ContextMenuItem } from './ContextMenu'

const NOWHERE: SFTPWhere = { typed: '', up: false, item: 0, folder: 0 }
/** A folder that opens at once never dims the one before it. */
const LOADING_DELAY_MS = 300
const TYPE_AHEAD_MS = 1000
const COLUMNS: { key: SortKey; label: string; className: string }[] = [
  { key: 'name', label: 'Name', className: 'sftp-col--name' },
  { key: 'time', label: 'Modified', className: 'sftp-col--modified' },
  { key: 'size', label: 'Size', className: 'sftp-col--size' },
]
/** What Space opens: files named as something with a preview. What they are, only their content says. */
const MARKDOWN = /\.(md|markdown)$/i // Open shows a preview, so these have Edit too
const PREVIEWED = /\.(png|jpe?g|gif|webp|pdf|md|markdown)$/i
/** What the Mac's app for texts isn't offered for. */
const NO_TEXT = /\.(png|jpe?g|gif|webp|pdf)$/i
/** What Portty's editor can't have, and that app can. */
const FOR_APP = ['text_too_large', 'not_utf8', 'mixed_lines', 'long_line']
/** What another choice in Settings puts right. */
export const TO_SETTINGS = ['app_gone', 'no_app', 'would_rewrite']
const ODD_NAME = "This name has characters that can't be shown."

const size = (item: SFTPItem) => { const n = shownSize(item); return n === null ? '—' : formatSize(n) }
const count = (n: number) => `${n.toLocaleString()} ${n === 1 ? 'item' : 'items'}`

function problemText(p: SFTPProblem, name: string): string {
  switch (p.code) {
    case 'no_folder': return `There is no folder “${p.name}”.`
    case 'private': return `macOS doesn't let Portty see “${name}”. Allow it in System Settings, Privacy & Security, Files and Folders.`
    case 'broken_link': return `“${name}” points to something that isn't there.`
  }
  return `Couldn't open “${name}”: ${p.reason}.`
}

/** Why a file of the server didn't open. */
export type SFTPFileProblem = SFTPProblem & { size: number; app?: string; other?: SFTPEdit | null }

/** Why it isn't opened a second time: a Mac app has it, or an edit from there is left. */
function openThere(name: string, { app, state, missing }: SFTPEdit): string {
  if (!missing) switch (state) {
    case 'opening':
    case 'uploading': return `Portty is still working on “${name}” for ${app}. Try again in a moment.`
    case 'waiting': return `Answer the question about “${name}” first.`
    case 'failed':
    case 'kept': return `“${name}” has an edit from ${app} that isn't uploaded. Upload or discard it first.`
  }
  return `“${name}” is open in ${app}. Choose Stop Uploading in its row first.`
}

/** The same for the user (31-UI-SPEC sections 1 and 5). */
export function fileProblem(p: SFTPFileProblem, name: string): string {
  switch (p.code) {
    case 'too_large': return `“${name}” is ${formatSize(p.size)}. Portty opens files up to 20 MB. Download it instead.`
    case 'text_too_large': return `“${name}” is ${formatSize(p.size)}, too large for Portty's editor.`
    case 'not_utf8': return `“${name}” isn't UTF-8 text, so Portty's editor could damage it.`
    case 'mixed_lines': return `“${name}” mixes kinds of line endings, and Portty's editor would change them.`
    case 'long_line': return `“${name}” has a line too long for Portty's editor.`
    case 'not_viewable': return `“${name}” isn't a picture, PDF or text file. Download it to open it on this Mac.`
    case 'too_many_pixels': return `“${name}” has too many pixels to preview. Download it instead.`
    case 'not_a_file': return `“${name}” isn't a regular file, so Portty can't open it.`
    case 'app_gone': return `${p.app} isn't on this Mac any more. Choose another app in Settings.`
    case 'no_app': return 'This Mac has no app for text files. Choose one in Settings.'
    case 'app_failed': return `Couldn't open “${name}” in ${p.app}: ${p.reason}.`
    case 'not_text': return `“${name}” isn't a text file. Download it to open it on this Mac.`
    case 'would_rewrite': return `TextEdit shows “${name}” as a web page and would rewrite it. Edit it in Portty, or choose another app in Settings.`
    case 'read_only': return `The server doesn't let you change “${name}”. ${MARKDOWN.test(name) ? 'Choose Edit to read it as text.' : 'Double-click opens it for reading.'}`
    case 'bad_name': return `This Mac can't use the name “${name}”. Rename it on the server first.`
    case 'open_here': return `“${name}” is open in Portty with changes. Save or close it first.`
    case 'edit_here': return `“${name}” has an edit from Portty's editor that isn't uploaded. Upload or discard it first.`
    case 'open_there': if (p.other) return openThere(name, p.other)
  }
  return problemText(p, name)
}

/** Why an item, or a new folder for old null, didn't get a name (30-UI-SPEC section 7). */
function nameProblem(p: SFTPProblem, old: string | null): string {
  const couldnt = old === null ? "Couldn't create the folder" : `Couldn't rename “${old}”`
  switch (p.code) {
    case 'exists': return `“${p.name}” already exists here. Choose another name.`
    case 'bad_name': return p.name.includes('/') ? "A name can't contain “/”." : `“${p.name}” can't be used as a name.`
    case 'moved_part': return `${couldnt}: ${p.reason}. It's now called “${p.name}”.`
    case 'may_be_moved': return `${couldnt}: ${p.reason}. It may now be called “${p.name}”.`
    case 'private': return problemText(p, p.name)
  }
  return `${couldnt}: ${p.reason}.`
}

/** What a move of n items didn't move; name is the item's when it is one. */
function moveProblem({ problem: p, failed }: SFTPChanged, n: number, name: string): string {
  if (p.code === 'private') return problemText(p, p.name)
  const some = n === 1 ? `Couldn't move “${name}”:` : `${failed.toLocaleString()} of ${n.toLocaleString()} items ${failed === 1 ? "wasn't" : "weren't"} moved`
  if (p.code === 'other_disk') return `${some}${n === 1 ? '' : '.'} “${p.name}” is on another disk. Use Finder for that.`
  if (p.code === 'exists') {
    if (n === 1) return `${some} “${p.name}” already has an item with that name.`
    return `${some}. “${p.name}” already has ${failed === 1 ? 'an item with its name' : 'items with their names'}.`
  }
  if (n === 1) return `${some} ${p.reason}.`
  return p.name ? `${some}. “${p.name}”: ${p.reason}.` : `${some}: ${p.reason}.`
}

/** What of n items isn't in the Trash; name is the item's when it is one. */
function trashProblem({ problem: p, failed }: SFTPChanged, n: number, name: string): string {
  if (p.code === 'private') return problemText(p, p.name)
  const some = `${failed.toLocaleString()} of ${n.toLocaleString()} items ${failed === 1 ? "wasn't" : "weren't"}`
  if (p.code === 'no_trash') return `This disk has no Trash, so ${n === 1 ? `“${name}” wasn't` : some} deleted.`
  if (n === 1) return `Couldn't move “${name}” to the Trash: ${p.reason}. It wasn't deleted.`
  return `${some} moved to the Trash: ${p.reason}. ${failed === 1 ? "It wasn't" : "They weren't"} deleted.`
}

const failure = (err: unknown): SFTPChanged => ({ problem: { code: 'failed', reason: err instanceof Error ? err.message : String(err), name: '' }, select: 0, failed: 0 })

/** What a file is called without its last extension; a folder or a link has none. */
function stem(item: SFTPItem): number {
  const dot = item.name.lastIndexOf('.')
  return item.kind === 'file' && dot > 0 ? dot : item.name.length
}

interface Naming { item: number; saving: boolean }

interface NameFieldProps {
  label: string
  name: string
  /** So many characters are selected at first. */
  select: number
  saving: boolean
  onSave: (name: string) => void
  onCancel: () => void
}

/** The name of a new folder, or an item's new one: Return saves, Esc and a click elsewhere cancel. */
function NameField({ label, name, select, saving, onSave, onCancel }: NameFieldProps): React.ReactElement {
  const ref = useRef<HTMLInputElement>(null)
  useLayoutEffect(() => {
    ref.current!.focus()
    ref.current!.setSelectionRange(0, select)
  }, [])
  // The list below the field takes neither its clicks nor its menu.
  const own = (e: React.SyntheticEvent) => e.stopPropagation()
  return (
    <input
      ref={ref}
      type="text"
      className="settings-input sftp-row__field"
      aria-label={label}
      defaultValue={name}
      readOnly={saving} // disabled would drop the focus
      aria-disabled={saving || undefined}
      spellCheck={false}
      autoCapitalize="off"
      autoCorrect="off"
      autoComplete="off"
      onClick={own}
      onDoubleClick={own}
      onContextMenu={own}
      onKeyDown={(e) => {
        // 229: the Return that ends a composition comes after it in WebKit.
        if (e.nativeEvent.isComposing || e.keyCode === 229 || e.repeat) return
        if (e.key === 'Escape') {
          e.preventDefault()
          if (!saving) onCancel()
        } else if (e.key === 'Enter') {
          e.preventDefault()
          if (!saving) onSave(e.currentTarget.value)
        }
      }}
      onBlur={(e) => {
        // Still the active element: another app is in front. A dialog gives the focus back.
        if (document.activeElement === e.currentTarget || e.relatedTarget?.closest('[aria-modal="true"]')) return
        onCancel()
      }}
    />
  )
}

/** What a folder that did open has to say for itself. */
function folderNote(f: SFTPFolder): string | null {
  if (f.missing) return `“${f.missing}” is no longer there, so this shows your home folder.`
  if (f.more) return 'This folder has more than 10,000 items. Only the first 10,000 are shown.'
  if (f.unusable === 1) return "1 item has a name Portty can't use, so it isn't shown."
  if (f.unusable > 1) return `${f.unusable.toLocaleString()} items have names Portty can't use, so they aren't shown.`
  return null
}

/** Move… was chosen: what the dialog needs. */
export interface MoveRequest {
  side: 'mac' | 'server'
  /** The item's, when it is one. */
  name: string
  count: number
  /** The folder they are in. */
  path: string
  /**
   * Moves them to the folder with this path. Resolves to what is wrong with the path; the pane says all else.
   * left: the dialog was closed meanwhile. The move went on, so the pane says how it ended.
   */
  move: (path: string, left: () => boolean) => Promise<string | null>
}

/** Permissions… was chosen, on the server. */
export interface PermissionsRequest {
  side: 'server'
  /** The selected items but for the links. */
  items: SFTPItem[]
  /** How many links are left out. */
  links: number
  /** Switches these bits on and off. Resolves to what went wrong. left: as for a move. */
  change: (set: number, clear: number, left: () => boolean) => Promise<string | null>
}

/** As OpenSFTPFile takes it. */
export type OpenHow = 'open' | 'edit' | 'app'

/** What a pane needs a dialog of the app for. */
export type PaneQuestion = MoveRequest | PermissionsRequest

interface FilePaneProps {
  /** The tab's ID in the app's Go part. */
  tab: string
  side: 'mac' | 'server'
  /** This Mac, or the server. */
  title: string
  /** The tab is in front. */
  active: boolean
  /** This pane had the focus last: it gets it back, and shows its selection in the accent colour. */
  front: boolean
  onFront: () => void
  showHidden: boolean
  onShowHidden: (on: boolean) => void
  /** ← or → was pressed toward the other pane. */
  onOther: () => void
  /** A key or the mouse was pressed in this pane. */
  onTouched?: () => void
  /** The link is down, and this says so: the list stays but takes nothing. Without it again, the folder is read anew. */
  strip?: React.ReactNode
  /** The folder on show, for the other pane to copy into; null while another one is being opened. */
  onShown: (folder: SFTPFolder | null) => void
  /** The folder the other pane shows: where Upload and Download copy to. null while it opens another one, and while the server isn't connected. */
  into: SFTPFolder | null
  /** Id of the text that says why nothing can be copied now. */
  notNow?: string
  /** Asks where to move items, or for their permissions; null takes the question back. */
  onAsk: (q: PaneQuestion | null) => void
  /** Changes when a transfer or the other pane changed the folder on show. */
  got: number
  /** Opens a file, for the server's pane. Resolves to what went wrong, or null. */
  onOpenFile?: (folder: number, item: number, how: OpenHow) => Promise<SFTPFileProblem | null>
  /** What the Mac's app for texts is called; '' for none. */
  app?: string
  /** The file that is being opened. */
  coming?: SFTPState['opening']
  /** What became of a question about an edit; a new object says it again. */
  says?: { text: string; settings?: boolean }
  /** Goes to what has a file that this pane couldn't open. */
  onShowEdit?: (edit: SFTPEdit) => void
  /** Opens Settings, where the app is chosen. */
  onSettings?: () => void
  /** What a drag needs of this pane. */
  handle: React.RefObject<PaneHandle | null>
  /** What a drag that is over this pane would do here. */
  drop: DropMeaning | null
  /** That drag comes from Finder: the status line says what it would do. */
  offered: boolean
  /** The button went down on a row. begin is called if that becomes a drag, and returns what is dragged. */
  onPress: (e: React.PointerEvent, begin: () => SFTPItem[]) => void
}

// Portty 30 (SFTP-01, SFTP-02): one side of an SFTP tab. The rows have IDs; the
// real names stay in the app's Go part, and a name is only ever text here.
export function FilePane({ tab, side, title, active, front, onFront, showHidden, onShowHidden, onOther, onTouched, strip, onShown, into, notNow, onAsk, got, handle, drop, offered, onPress, onOpenFile, app, coming, says, onShowEdit, onSettings }: FilePaneProps): React.ReactElement {
  const [folder, setFolder] = useState<SFTPFolder | null>(null)
  const [sort, setSort] = useState<Sort>({ key: 'name', desc: false })
  // By item ID, so that a new sort or a re-read keeps them on their items; 0 is none.
  const [selected, setSelected] = useState<ReadonlySet<number>>(new Set())
  const [current, setCurrent] = useState(0)
  const [anchor, setAnchor] = useState(0)
  const [message, setMessage] = useState<string | null>(null)
  const [halfway, setHalfway] = useState<{ name: string; text: string } | null>(null) // an item has this name, which nobody chose: that outlives a lost link
  const [naming, setNaming] = useState<Naming | null>(null) // 0: a new folder
  const [shut, setShut] = useState<string | null>(null) // not even home opens: why
  const [busy, setBusy] = useState(false)
  const [heading, setHeading] = useState<string | null>(null) // the path being opened
  const [leaving, setLeaving] = useState(false) // another folder is being opened, whether its path is known or not
  const [typed, setTyped] = useState<string | null>(null) // the path field while it is edited
  const [targets, setTargets] = useState<Record<number, string>>({})
  // What the message with this text has a button for, by default another opening
  const offer = useRef<{ text: string; label?: string; run: () => void } | null>(null)
  const openIn = `Open in ${app || 'Mac Editor'}`
  const [said, setSaid] = useState('')
  const [view, setView] = useState({ top: 0, height: 0 })
  const [menu, setMenu] = useState<{ of: 'items' | 'folder'; x: number; y: number } | null>(null)
  const listRef = useRef<HTMLDivElement>(null)
  const fieldRef = useRef<HTMLInputElement>(null)
  const reads = useRef({ last: 0, running: '', reread: false, timer: 0 })
  const askedTargets = useRef(new Set<number>())
  const keys = useRef({ text: '', at: 0 })
  const revealRef = useRef(false)
  const stripRef = useRef<HTMLDivElement>(null)
  const statusRef = useRef<HTMLDivElement>(null)
  // Read before React changes anything: a button that goes drops its focus.
  const focused = document.activeElement
  const held = focused !== listRef.current && [stripRef, listRef, statusRef].some((r) => r.current?.contains(focused)) // the field of a name, too
  const down = !!strip
  const downRef = useRef(down)
  downRef.current = down
  const still = busy || down // nothing in the list can be used
  const next = useRef<(() => void) | null>(null) // what a menu item does with the focus: the closing menu gives it to the list first

  const rows = useMemo(() => arrange(folder?.items ?? [], sort, showHidden), [folder, sort, showHidden])
  const at = useMemo(() => new Map(rows.map((r, i) => [r.id, i])), [rows])
  // What isn't shown isn't selected: no action may touch an item the user can't see.
  const chosen = useMemo(() => rows.filter((r) => selected.has(r.id)), [rows, selected])
  const now = at.get(current) ?? -1
  const shift = naming?.item === 0 ? 1 : 0 // the row of a new folder is above the others
  const rowId = (id: number) => `${tab}-${side}-${id}`

  const select = (ids: number[], cur: number, from = cur) => {
    setSelected(new Set(ids))
    setCurrent(cur)
    setAnchor(from)
  }

  const finish = () => {
    const r = reads.current
    r.running = ''
    clearTimeout(r.timer)
    setBusy(false)
    setHeading(null)
    setLeaving(false)
  }

  // Opens a folder, or reads the one on show again. The app answers only the newest call of a pane.
  // quiet: nobody asked for it, so nothing dims and a failure says nothing.
  // changed: the user changed something in the folder. A re-read that began before that doesn't count, and a failure is said;
  // the item with this ID is selected, 0 keeps the selection.
  // Resolves to the folder that is on show now, if it is this call's.
  const go = async (to: Partial<SFTPWhere>, opts: { heading?: string; name?: string; quiet?: boolean; changed?: number } = {}): Promise<SFTPFolder | undefined> => {
    const change = opts.changed !== undefined
    if (down || (change && folder?.id !== to.folder)) return
    const r = reads.current
    const where = { ...NOWHERE, ...to }
    const key = JSON.stringify(where)
    const reread = where.folder !== 0 && !where.typed && !where.up && where.item === 0
    // A re-read would cut short what is being opened, and a second one of the same folder gains nothing.
    if (r.running && (change ? !r.reread : reread || r.running === key)) return
    clearTimeout(r.timer)
    const mine = ++r.last
    r.running = key
    r.reread = reread
    setLeaving(!reread)
    if (!opts.quiet) {
      setHeading(opts.heading ?? null)
      r.timer = window.setTimeout(() => setBusy(true), LOADING_DELAY_MS)
    }
    let result: SFTPFolderResult
    try {
      result = await OpenSFTPFolder(tab, side, where)
    } catch (err) {
      result = { folder: null as unknown as SFTPFolder, problem: { code: 'failed', reason: String(err), name: '' } }
    }
    if (mine !== r.last) return
    finish()
    const { folder: next, problem } = result
    if (problem.code) {
      if (problem.code === 'cancelled' || (opts.quiet && !change)) return
      // Without a folder there is nothing to stay in, unless a typed path was only a try.
      if (!folder && (!where.typed || where.typed === '~')) {
        setShut(problem.code === 'failed' ? `${problem.reason.charAt(0).toUpperCase()}${problem.reason.slice(1)}.` : problemText(problem, problem.name))
      } else {
        setMessage(problemText(problem, problem.name || opts.name || ''))
      }
      return
    }
    const other = next.id !== folder?.id
    const note = folderNote(next)
    if (!opts.quiet || next.missing) setMessage(note)
    setShut(null)
    setFolder(next)
    askedTargets.current = new Set()
    const pick = next.select || opts.changed
    if (other || pick) {
      select(pick ? [pick] : [], pick ?? 0)
      revealRef.current = true
    }
    if (other || change) setNaming(null)
    if (other) {
      if (listRef.current) listRef.current.scrollTop = 0
      setSaid(`${next.name}, ${count(arrange(next.items, sort, showHidden).length)}`)
    }
    if (where.typed && document.activeElement === fieldRef.current) listRef.current?.focus()
    if (where.typed) setTyped(null)
    return next
  }
  const goRef = useRef(go)
  goRef.current = go

  // Lets go of a folder that takes too long. Reading the one on show again is what makes the app do the same.
  const cancel = () => {
    finish()
    if (folder) void go({ folder: folder.id }, { quiet: true })
    else void go({ typed: '~' })
  }
  const opening = () => reads.current.running !== '' && !reads.current.reread

  useEffect(() => {
    const r = reads.current
    void goRef.current({})
    return () => { r.last++; r.running = ''; clearTimeout(r.timer) }
  }, [tab, side])

  const cutOff = useRef('') // the message of a file that didn't open; the loss of the link can be why, and be told after it
  const wasDown = useRef(false)
  useEffect(() => {
    if (down === wasDown.current) return
    wasDown.current = down
    if (down) { // the strip says it all; what was being read doesn't come any more
      reads.current.last++
      finish()
      setMessage((m) => (m === cutOff.current ? m : null))
      setNaming(null)
      onAsk(null)
      if (document.activeElement?.closest('[role="menu"]')) listRef.current?.focus()
      setMenu(null)
    } else {
      void goRef.current(folder ? { folder: folder.id } : {}, { name: folder?.name })
      setBusy(true) // at once: the old list was dimmed until now
    }
  }, [down])
  useLayoutEffect(() => {
    if (held && document.activeElement === document.body) listRef.current?.focus()
  })

  // Only this Mac's side: a server isn't asked each time the user comes back to Portty.
  const shownId = folder?.id
  useEffect(() => {
    if (side !== 'mac' || shownId === undefined) return
    const read = () => void goRef.current({ folder: shownId }, { quiet: true })
    window.addEventListener('focus', read)
    return () => window.removeEventListener('focus', read)
  }, [side, shownId])

  // Coming to the tab, not to the pane: a click into the other pane's path field must keep its focus.
  const frontRef = useRef(front)
  frontRef.current = front
  useEffect(() => { if (active && frontRef.current) listRef.current?.focus() }, [active])

  useEffect(() => {
    const el = listRef.current!
    const measure = () => setView({ top: el.scrollTop, height: el.clientHeight })
    const watch = new ResizeObserver(measure)
    watch.observe(el)
    measure()
    return () => watch.disconnect()
  }, [])

  // After a key, not after a click: a row under the pointer is in view already.
  useLayoutEffect(() => {
    if (!revealRef.current) return
    revealRef.current = false
    const el = listRef.current
    if (!el || now < 0) return
    const top = (now + shift) * ROW_HEIGHT
    if (top < el.scrollTop) el.scrollTop = top
    else if (top + ROW_HEIGHT > el.scrollTop + el.clientHeight) el.scrollTop = top + ROW_HEIGHT - el.clientHeight
  }, [now, folder, naming])

  const path = heading ?? folder?.path ?? ''
  // A long path shows its end. In the next frame, because leaving the field scrolls it back to its start.
  useEffect(() => {
    if (typed !== null) return
    const frame = requestAnimationFrame(() => { if (fieldRef.current) fieldRef.current.scrollLeft = fieldRef.current.scrollWidth })
    return () => cancelAnimationFrame(frame)
  }, [typed, path])

  const drawn = drawnRows(rows.length, view.top - shift * ROW_HEIGHT, view.height, now)
  const drawnLinks = drawn.map((i) => rows[i]).filter((r) => r.kind === 'link').map((r) => r.id)
  const wanted = drawnLinks.join()
  const askTargets = useCallback(async (id: number, links: number[]) => {
    try {
      const found = await SFTPLinkTargets(tab, side, id, links)
      setTargets((prev) => ({ ...prev, ...found }))
    } catch (err) {
      console.warn('[FilePane] SFTPLinkTargets failed:', err)
    }
  }, [tab, side])
  useEffect(() => {
    if (!folder || !wanted || down) return
    const ask = wanted.split(',').map(Number).filter((id) => !askedTargets.current.has(id))
    if (ask.length === 0) return
    ask.forEach((id) => askedTargets.current.add(id))
    void askTargets(folder.id, ask)
  }, [folder, wanted, askTargets, down])

  useEffect(() => { onShown(leaving ? null : folder) }, [folder, leaving])
  // A folder that is being opened comes first. What ends that, a folder or a message, brings this back here.
  const gotRead = useRef(got)
  useEffect(() => {
    if (got === gotRead.current || !folder || reads.current.running) return
    gotRead.current = got
    void goRef.current({ folder: folder.id }, { quiet: true })
  }, [got, folder, message])

  const copyWord = side === 'mac' ? 'Upload' : 'Download'
  const copyable = !down && into !== null && canCopy(chosen)
  const started = async (asked: Promise<SFTPProblem>, word: string) => {
    const { code, reason } = await asked.catch((err) => failure(err).problem)
    if (code === 'installing') setMessage(`${reason}.`)
    else if (code === 'bad_drop') setMessage("Portty couldn't read the name of a dropped item. Upload it from the left pane instead.")
    else if (code !== 'cancelled') setMessage(code ? `Couldn't start the ${word}: ${reason}.` : null)
  }
  const copyTo = async (items: SFTPItem[], to: SFTPTarget) => {
    if (folder) await started(StartSFTPTransfers(tab, side, folder.id, items.map((i) => i.id), to), copyWord.toLowerCase())
  }
  const starting = useRef(false)
  const copy = async () => {
    if (!copyable || still || starting.current) return
    starting.current = true
    await copyTo(chosen, { folder: into.id, item: 0 })
    starting.current = false
  }

  const openFile = async (item: SFTPItem, folder: SFTPFolder, how: OpenHow) => {
    if (!onOpenFile) return
    setMessage(null)
    const problem: SFTPFileProblem | null = await onOpenFile(folder.id, item.id, how).catch((err) => ({ ...failure(err).problem, size: 0 }))
    if (!problem || problem.code === 'cancelled') return
    const text = fileProblem(problem, problem.name || item.name)
    if (problem.code === 'failed') cutOff.current = text
    const other = problem.other
    if (other) offer.current = { text, label: 'Show', run: () => { setMessage(null); onShowEdit?.(other) } }
    else if (TO_SETTINGS.includes(problem.code)) offer.current = { text, label: 'Settings…', run: () => { setMessage(null); onSettings?.() } }
    else offer.current = FOR_APP.includes(problem.code) ? { text, run: () => void openFile(item, folder, 'app') } : null
    setMessage(text)
  }
  useEffect(() => {
    if (!says) return
    cutOff.current = says.text // it says what to do in another app: the loss of the link must not take that away
    if (says.settings) offer.current = { text: says.text, label: 'Settings…', run: () => onSettings?.() }
    setMessage(says.text)
  }, [says])
  const stopFile = () => void StopOpeningSFTPFile(tab)
  const [slow, setSlow] = useState(false) // it takes long enough to be told
  useEffect(() => {
    setSlow(false)
    if (coming?.name === undefined) return
    const timer = setTimeout(() => setSlow(true), LOADING_DELAY_MS)
    return () => clearTimeout(timer)
  }, [coming?.name])
  const forApp = (item: SFTPItem) => !!onOpenFile && (item.kind === 'file' || item.kind === 'link') && !NO_TEXT.test(item.name)
  const openItem = async (item: SFTPItem | undefined, how: OpenHow = 'open') => {
    if (!folder || !item) return
    if (item.kind === 'file' || item.kind === 'other') return openFile(item, folder, how)
    if (item.kind !== 'folder' && item.kind !== 'link') return
    const inside = `${folder.path === '/' ? '' : folder.path}/${item.name}`
    const found = await go({ item: item.id, folder: folder.id }, { heading: item.kind === 'folder' ? inside : undefined, name: item.name })
    // A link to a file only selects itself.
    if (found?.id === folder.id && found.select === item.id) await openFile(item, found, how)
  }
  const atTop = folder?.path === '/'
  const up = () => {
    if (opening()) cancel() // the path field shows the folder that is being opened, so up from it is here
    else if (folder && !atTop) void go({ up: true, folder: folder.id })
  }
  const refresh = () => { if (folder) void go({ folder: folder.id }, { name: folder.name }) }
  const toField = () => { fieldRef.current?.focus() }
  const copyPaths = async () => {
    if (down || !folder || chosen.length === 0 || chosen.some((i) => !i.exact)) return
    try {
      await CopySFTPPaths(tab, side, folder.id, chosen.map((i) => i.id))
      setMessage(null)
    } catch (err) {
      setMessage(`Couldn't copy the ${chosen.length === 1 ? 'path' : 'paths'}: ${err instanceof Error ? err.message : String(err)}.`)
    }
  }

  // A folder that was read again without the item ends its new name.
  useEffect(() => { if (naming?.item && !at.has(naming.item)) setNaming(null) }, [naming, at])
  const startName = (item: number) => {
    if (still || !folder || naming?.saving) return
    if (item) {
      select([item], item)
      revealRef.current = true
    } else listRef.current!.scrollTop = 0
    setNaming({ item, saving: false })
  }
  const elsewhere = useRef(false) // the user left the field while its answer was on the way
  const cancelName = () => {
    if (naming?.saving) elsewhere.current = true
    else setNaming(null)
  }
  const saveName = async (text: string) => {
    if (!folder || !naming) return
    const { item } = naming
    const old = item ? rows[at.get(item)!] : null
    if (text === '' || (old?.exact && text === old.name)) { setNaming(null); return }
    const mine = { item, saving: true }
    const settle = (to: Naming | null) => setNaming((n) => (n === mine ? to : n))
    elsewhere.current = false
    setNaming(mine)
    const c = await (old ? RenameSFTPItem(tab, side, folder.id, item, text) : NewSFTPFolder(tab, side, folder.id, text)).catch(failure)
    const { code } = c.problem
    const stopped = code === 'moved_part' || code === 'may_be_moved'
    if (code && !stopped) {
      if (code !== 'cancelled' && !downRef.current) setMessage(nameProblem(c.problem, old && old.name))
      settle(code === 'cancelled' || elsewhere.current ? null : { item, saving: false })
      return
    }
    setMessage(null)
    if (stopped) setHalfway({ name: c.problem.name, text: nameProblem(c.problem, old && old.name) })
    else setHalfway((h) => (h?.name === old?.name ? null : h))
    await goRef.current({ folder: folder.id }, { quiet: true, name: folder.name, changed: c.select })
    settle(null)
  }

  // Moves items of the folder on show. Resolves to what is wrong with the target; all else is a message here.
  // done is what to say when all of them were moved.
  const moveTo = async (items: SFTPItem[], to: SFTPTarget, done: () => string | null = () => null): Promise<string | null> => {
    if (!folder || down || items.length === 0) return null
    const c = await MoveSFTPItems(tab, side, folder.id, items.map((i) => i.id), to).catch(failure)
    const { code } = c.problem
    if (code === 'cancelled') return null
    if (code === 'no_folder') return problemText(c.problem, c.problem.name)
    if (code === 'into_itself') return "A folder can't be moved into itself."
    const failed = c.failed || (code ? items.length : 0)
    if (!downRef.current) setMessage(code ? moveProblem({ ...c, failed }, items.length, items[0].name) : done())
    if (failed < items.length) await goRef.current({ folder: folder.id }, { quiet: true, name: folder.name, changed: 0 })
    return null
  }
  const askMove = (items: SFTPItem[]) => {
    if (!folder) return
    const move: MoveRequest['move'] = async (typed, left) => {
      const what = items.length === 1 ? `“${items[0].name}” was` : `${items.length.toLocaleString()} items were`
      const wrong = await moveTo(items, { folder: folder.id, item: 0, typed }, () => (left() ? `${what} moved to “${typed}”.` : null))
      if (wrong === null || !left()) return wrong
      if (!downRef.current) setMessage(wrong)
      return null
    }
    onAsk({ side, name: items[0].name, count: items.length, path: folder.path, move })
  }

  const askPermissions = () => {
    const items = chosen.filter((i) => i.kind !== 'link')
    if (still || !folder || items.length === 0) return
    const n = items.length
    const change: PermissionsRequest['change'] = async (set, clear, left) => {
      const c = await SetSFTPPermissions(tab, folder.id, items.map((i) => i.id), set, clear).catch(failure)
      const { code, reason } = c.problem
      if (code === 'cancelled') return null
      const failed = c.failed || (code ? n : 0)
      if (failed < n) void goRef.current({ folder: folder.id }, { quiet: true, name: folder.name, changed: 0 })
      let wrong: string | null = null
      if (code && n === 1) wrong = `Couldn't change “${items[0].name}”: ${reason}.`
      else if (code) wrong = `${failed.toLocaleString()} of ${n.toLocaleString()} items ${failed === 1 ? "wasn't" : "weren't"} changed: ${reason}.`
      if (!left()) return wrong
      if (!downRef.current) setMessage(wrong ?? `The permissions of ${n === 1 ? `“${items[0].name}”` : `${n.toLocaleString()} items`} were changed.`)
      return null
    }
    onAsk({ side: 'server', items, links: chosen.length - n, change })
  }

  // One at a time: a second ⌘⌫ would only find that the items are gone.
  const removing = useRef(false)
  const toTrash = async (items: SFTPItem[]) => {
    if (!folder) return
    const c = await TrashSFTPItems(tab, folder.id, items.map((i) => i.id)).catch(failure)
    const { code } = c.problem
    if (code === 'cancelled') return
    const failed = c.failed || (code ? items.length : 0)
    setMessage(code ? trashProblem({ ...c, failed }, items.length, items[0].name) : null)
    if (failed < items.length) await goRef.current({ folder: folder.id }, { quiet: true, name: folder.name, changed: 0 })
  }
  // The question itself comes with the tab's state. name is empty for several items.
  const askDelete = async (asked: Promise<SFTPCountResult>, name: string) => {
    const { problem: { code, reason } } = await asked.catch(failure)
    if (code === 'cancelled' || downRef.current) return
    if (code === 'home_folder') setMessage("Portty doesn't delete your home folder on the server, or a folder that contains it.")
    else setMessage(code ? `Couldn't delete ${name ? `“${name}”` : 'the items'}: ${reason}.` : null)
  }
  const remove = async () => {
    if (still || !folder || chosen.length === 0 || removing.current) return
    removing.current = true
    if (side === 'mac') await toTrash(chosen)
    else await askDelete(CountSFTPDelete(tab, folder.id, chosen.map((i) => i.id)), chosen.length === 1 ? chosen[0].name : '')
    removing.current = false
  }

  useImperativeHandle(handle, () => ({
    folder,
    still,
    list: listRef.current!,
    copy: (items, to) => void copyTo(items, to),
    move: async (items, to) => {
      const wrong = await moveTo(items, to)
      if (wrong) setMessage(wrong)
    },
    upload: (paths, to) => void started(UploadDroppedFiles(tab, paths, to), 'upload'),
    deleteAgain: (row, name) => void askDelete(CountSFTPDeleteAgain(tab, row), name),
    started: (asked, word) => void started(asked, word),
  }))
  const pressRow = (e: React.PointerEvent, item: SFTPItem) => {
    if (e.button !== 0 || e.metaKey || e.shiftKey || e.ctrlKey || e.altKey || still) return
    onPress(e, () => {
      if (selected.has(item.id)) return chosen
      select([item.id], item.id)
      return [item]
    })
  }

  const folderMenu = (): ContextMenuItem[] => [
    { label: 'New Folder', hint: '⇧⌘N', onSelect: () => { next.current = () => startName(0) } },
    { label: 'Go to Folder…', hint: '⇧⌘G', onSelect: () => { next.current = toField } },
    { label: showHidden ? 'Hide Hidden Files' : 'Show Hidden Files', hint: '⇧⌘.', onSelect: () => onShowHidden(!showHidden), separatorBefore: true },
    { label: 'Refresh', hint: '⌘R', onSelect: refresh },
  ]
  const itemsMenu = (items: SFTPItem[]): ContextMenuItem[] => {
    if (items.length === 0) return folderMenu()
    const odd = items.some((i) => !i.exact)
    const paths: ContextMenuItem = {
      label: items.length === 1 ? 'Copy Path' : `Copy ${items.length.toLocaleString()} Paths`,
      hint: '⌘C', onSelect: () => void copyPaths(), disabled: odd, title: odd ? ODD_NAME : undefined,
    }
    const [one] = items
    const menu: ContextMenuItem[] = items.length === 1 && (one.kind === 'folder' || one.kind === 'link' || onOpenFile)
      ? [{ label: 'Open', hint: '⌘O', onSelect: () => openItem(one) }] : []
    if (items.length === 1 && onOpenFile && one.kind !== 'folder' && MARKDOWN.test(one.name)) menu.push({ label: 'Edit', onSelect: () => openItem(one, 'edit') })
    if (items.length === 1 && forApp(one)) menu.push({ label: openIn, hint: '⌘E', onSelect: () => openItem(one, 'app') })
    if (items.some((i) => i.kind !== 'link')) {
      menu.push({
        label: items.length === 1 ? copyWord : `${copyWord} ${items.length.toLocaleString()} Items`,
        onSelect: () => void copy(), disabled: !copyable, describedBy: notNow, separatorBefore: true,
      })
    }
    if (items.length === 1) menu.push({ label: 'Rename', hint: '↩', onSelect: () => { next.current = () => startName(one.id) }, separatorBefore: true })
    menu.push({
      label: items.length === 1 ? 'Move…' : `Move ${items.length.toLocaleString()} Items…`,
      onSelect: () => { next.current = () => askMove(items) }, separatorBefore: items.length > 1,
    })
    const rights: ContextMenuItem[] = side === 'server' && items.some((i) => i.kind !== 'link')
      ? [{ label: 'Permissions…', hint: '⌘I', onSelect: () => { next.current = askPermissions } }] : []
    const n = `${items.length.toLocaleString()} Items`
    const gone: ContextMenuItem = {
      label: side === 'mac' ? (items.length === 1 ? 'Move to Trash' : `Move ${n} to Trash`) : (items.length === 1 ? 'Delete…' : `Delete ${n}…`),
      hint: '⌘⌫', onSelect: () => void remove(), separatorBefore: true,
    }
    return [...menu, paths, ...rights, gone].map((i, at) => (at === 0 ? { ...i, separatorBefore: false } : i))
  }

  const clickRow = (e: React.MouseEvent, i: number) => {
    e.stopPropagation()
    listRef.current?.focus()
    if (still) return
    const id = rows[i].id
    if (e.metaKey) {
      const next = new Set(chosen.map((r) => r.id))
      if (!next.delete(id)) next.add(id)
      select([...next], id)
    } else if (e.shiftKey && at.has(anchor)) {
      select(range(rows, at.get(anchor)!, i), id, anchor)
    } else {
      select([id], id)
    }
  }

  const move = (to: number, extend: boolean) => {
    if (rows.length === 0) return
    const i = Math.max(0, Math.min(rows.length - 1, to))
    const from = extend && at.has(anchor) ? at.get(anchor)! : i
    select(range(rows, from, i), rows[i].id, rows[from].id)
    revealRef.current = true
  }

  // Takes only the keys it knows: a key it takes never reaches the menu bar.
  const onListKey = (e: React.KeyboardEvent) => {
    if (e.target !== e.currentTarget) return // the field of a name
    const take = () => { e.preventDefault(); return !still }
    if (isMenuKey(e)) {
      if (!take()) return
      const r = (document.getElementById(rowId(current)) ?? listRef.current!).getBoundingClientRect()
      setMenu({ of: chosen.length > 0 ? 'items' : 'folder', x: r.left, y: chosen.length > 0 ? r.bottom : r.top })
      return
    }
    const key = e.key.length === 1 ? e.key.toLowerCase() : e.key
    if (e.metaKey) {
      if (e.ctrlKey || e.altKey) return
      if (e.shiftKey) {
        if (key === '.' || key === '>' || key === ':') { // ⇧. by layout
          if (take()) onShowHidden(!showHidden)
        } else if (key === 'g') {
          e.preventDefault()
          if (!down) toField()
        } else if (key === 'n') {
          if (take() && !e.repeat) startName(0)
        }
        return
      }
      if (key === 'a') {
        if (take()) select(rows.map((r) => r.id), now < 0 ? rows[0]?.id ?? 0 : current)
      } else if (key === 'c') {
        if (take() && !e.repeat) void copyPaths()
      } else if (key === 'r') {
        if (take() && !e.repeat) refresh()
      } else if (key === 'o' || key === 'ArrowDown') {
        if (take() && !e.repeat && chosen.length === 1) openItem(chosen[0])
      } else if (key === 'e' && side === 'server') {
        if (take() && !e.repeat && chosen.length === 1 && forApp(chosen[0])) openItem(chosen[0], 'app')
      } else if (key === 'ArrowUp') {
        e.preventDefault()
        if (!e.repeat) up()
      } else if (key === 'Backspace') {
        if (take() && !e.repeat) void remove()
      } else if (key === 'i' && side === 'server') {
        if (take() && !e.repeat) askPermissions()
      }
      return
    }
    if (e.ctrlKey) return
    const page = Math.max(1, Math.floor(view.height / ROW_HEIGHT) - 1)
    const last = rows.length - 1
    const goal: Record<string, number> = {
      ArrowDown: now + 1, ArrowUp: now < 0 ? last : now - 1, Home: 0, End: last,
      PageDown: Math.max(0, now) + page, PageUp: now < 0 ? last : now - page,
    }
    if (key in goal && !e.altKey) {
      if (take()) move(goal[key], e.shiftKey)
    } else if ((key === 'ArrowLeft' || key === 'ArrowRight') && !e.shiftKey && !e.altKey) {
      e.preventDefault()
      if ((key === 'ArrowLeft') === (side === 'server')) onOther()
    } else if (key === 'Escape') {
      e.preventDefault() // else it ends full screen
      if (coming) stopFile()
      else if (opening() || busy) cancel()
    } else if (key === 'Enter' && !e.shiftKey && !e.altKey) {
      if (take() && !e.repeat && chosen.length === 1) startName(chosen[0].id)
    } else if (key === ' ' && Date.now() - keys.current.at >= TYPE_AHEAD_MS) { // else it belongs to the name that is being typed
      if (!take() || e.repeat || e.shiftKey || e.altKey || chosen.length !== 1) return // taken, or it scrolls
      const [one] = chosen
      if (onOpenFile && one.kind !== 'folder' && PREVIEWED.test(one.name)) void openItem(one)
    } else if ([...e.key].length === 1) {
      if (!take()) return
      const k = keys.current
      const text = Date.now() - k.at < TYPE_AHEAD_MS ? k.text + e.key : e.key
      keys.current = { text, at: Date.now() }
      const i = typeAhead(rows, text)
      if (i >= 0) move(i, false)
    }
  }

  const onFieldKey = (e: React.KeyboardEvent<HTMLInputElement>) => {
    if (e.nativeEvent.isComposing) return
    if (e.key === 'Escape') {
      e.preventDefault()
      setTyped(null)
      if (opening()) cancel()
      listRef.current?.focus()
    } else if (e.key === 'Enter') {
      e.preventDefault()
      const text = e.currentTarget.value
      if (text === '' || (text === folder?.path && !opening())) {
        setTyped(null)
        listRef.current?.focus()
      } else {
        void go({ typed: text, folder: folder?.id ?? 0 }, { heading: text })
      }
    }
  }

  // WebKit gives a clicked button no focus and takes it from the list; the keyboard keeps its button.
  const back = (e: React.MouseEvent) => { if (e.detail > 0) listRef.current?.focus() }
  const barMenu = (e: React.MouseEvent) => {
    if (e.target === fieldRef.current) return // a text field has its own menu
    e.preventDefault()
    if (!down) setMenu({ of: 'folder', x: e.clientX, y: e.clientY })
  }
  const TitleIcon = side === 'mac' ? ComputerDesktopIcon : ServerIcon

  let status = ''
  if (busy) status = 'Loading…'
  else if (chosen.length > 0) status = `${chosen.length.toLocaleString()} of ${rows.length.toLocaleString()} selected`
  else if (folder) {
    const hidden = folder.items.length - rows.length
    status = `${count(rows.length)}${folder.more ? ' shown' : ''}${hidden > 0 ? `, ${hidden.toLocaleString()} hidden` : ''}`
  }

  return (
    <section className={`sftp-pane${front ? ' sftp-pane--front' : ''}`} role="group" aria-label={title} onFocus={onFront} onMouseDownCapture={onTouched} onKeyDownCapture={onTouched}>
      <div className="visually-hidden" aria-live="polite">{said}</div>
      <div className="sftp-title">
        <TitleIcon className="sftp-title__icon" aria-hidden="true" />
        <span className="sftp-title__name" title={title}>{title}</span>
        <button
          type="button"
          className="button button--secondary"
          title={into ? `Copy the selected items to ${into.path}` : undefined}
          aria-disabled={!copyable || undefined}
          aria-describedby={notNow}
          onKeyDown={(e) => { if (e.repeat) e.preventDefault() }} // a held Return presses once
          onClick={(e) => { void copy(); back(e) }}
        >
          {copyWord}
        </button>
      </div>
      <div className="sftp-path" onContextMenu={barMenu}>
        <button type="button" data-drop="up" className={`tab-bar__icon-button${drop?.ring === 'up' ? ' sftp-drop' : ''}`} aria-label="Enclosing Folder" title="Enclosing Folder" aria-disabled={down || (atTop && !busy) || undefined} onClick={(e) => { up(); back(e) }}>
          <ArrowUpIcon aria-hidden="true" />
        </button>
        <input
          ref={fieldRef}
          type="text"
          className="settings-input sftp-path__field"
          aria-label={`Folder on ${title}`}
          title={path}
          value={typed ?? path}
          readOnly={down}
          aria-disabled={down || undefined}
          spellCheck={false}
          autoCapitalize="off"
          autoCorrect="off"
          autoComplete="off"
          onMouseDown={(e) => {
            if (document.activeElement === e.currentTarget) return
            e.preventDefault() // the click would undo the selection
            e.currentTarget.focus()
          }}
          onFocus={(e) => { setTyped(path); e.currentTarget.select() }}
          onBlur={() => setTyped(null)}
          onChange={(e) => setTyped(e.target.value)}
          onKeyDown={onFieldKey}
        />
        <button type="button" className="tab-bar__icon-button" aria-label="New Folder" title="New Folder" aria-disabled={down || undefined} aria-describedby={down ? notNow : undefined} onClick={(e) => { back(e); startName(0) }}>
          <FolderPlusIcon aria-hidden="true" />
        </button>
        <button type="button" className="tab-bar__icon-button" aria-label="Refresh" title="Refresh" aria-disabled={down || undefined} onClick={(e) => { refresh(); back(e) }}>
          <ArrowPathIcon aria-hidden="true" />
        </button>
      </div>
      {/* A held Return presses once. */}
      {strip && <div ref={stripRef} onKeyDown={(e) => { if (e.repeat) e.preventDefault() }}>{strip}</div>}
      {([[halfway?.text ?? null, () => setHalfway(null)], [message, () => setMessage(null)]] as const).map(([text, dismiss], i) => text !== null && (
        <div key={i} className="banner banner--warning" role="status">
          <ExclamationTriangleIcon className="banner__icon" aria-hidden="true" />
          <span className="banner__message">{text}</span>
          {offer.current?.text === text && !down && (
            <button type="button" className="banner__action" onClick={() => { listRef.current?.focus(); offer.current?.run() }}>{offer.current.label ?? openIn}</button>
          )}
          <button type="button" className="banner__dismiss" aria-label="Dismiss" onClick={() => { dismiss(); listRef.current?.focus() }}>
            <XMarkIcon aria-hidden="true" />
          </button>
        </div>
      ))}
      <div className="sftp-columns" onContextMenu={barMenu}>
        {COLUMNS.map(({ key, label, className }) => {
          const on = sort.key === key
          const Arrow = sort.desc ? ChevronDownIcon : ChevronUpIcon
          return (
            <button
              key={key}
              type="button"
              className={`sftp-columns__button ${className}`}
              aria-label={`Sort by ${label.toLowerCase()}${on ? (sort.desc ? ', descending' : ', ascending') : ''}`}
              onClick={(e) => { setSort({ key, desc: on ? !sort.desc : key !== 'name' }); back(e) }}
            >
              {label}{on && <Arrow className="sftp-columns__arrow" aria-hidden="true" />}
            </button>
          )
        })}
        {side === 'server' && <span className="sftp-columns__label sftp-col--permissions">Permissions</span>}
      </div>
      <div className={`sftp-body${drop?.ring === 'list' ? ' sftp-drop' : ''}`}>
        <div
          ref={listRef}
          className={`sftp-list${still ? ' sftp-list--busy' : ''}`}
          role="listbox"
          tabIndex={0}
          aria-label={`Files in ${folder?.path ?? ''} on ${title}`}
          aria-multiselectable="true"
          aria-busy={busy || undefined}
          aria-disabled={down || undefined}
          aria-activedescendant={now >= 0 ? rowId(current) : undefined}
          onScroll={(e) => setView({ top: e.currentTarget.scrollTop, height: e.currentTarget.clientHeight })}
          onKeyDown={onListKey}
          onClick={() => { listRef.current?.focus(); if (!still) select([], 0) }}
          onContextMenu={(e) => {
            e.preventDefault()
            listRef.current?.focus()
            if (still) return
            select([], 0)
            setMenu({ of: 'folder', x: e.clientX, y: e.clientY })
          }}
        >
          <div className="sftp-list__rows" style={{ height: (rows.length + 1 + shift) * ROW_HEIGHT }}>
            {shift > 0 && (
              <div className="sftp-row" style={{ top: 0 }}>
                <FolderIcon className="sftp-row__icon sftp-row__icon--folder" aria-hidden="true" />
                <NameField label="New folder name" name="untitled folder" select={15} saving={naming!.saving} onSave={(n) => void saveName(n)} onCancel={cancelName} />
              </div>
            )}
            {drawn.map((i) => {
              const item = rows[i]
              const Icon = item.kind === 'folder' ? FolderIcon : item.kind === 'link' ? LinkIcon : DocumentIcon
              const link = targets[item.id] === undefined ? 'link' : `link to ${targets[item.id]}`
              const named = naming?.item === item.id
              const what = item.kind === 'folder' ? 'folder' : item.kind === 'link' ? link : `${size(item)}, modified ${shownDate(item.time)}`
              return (
                <div
                  key={item.id}
                  id={rowId(item.id)}
                  data-drop={item.id}
                  className={`sftp-row${drop?.ring === 'row' && drop.to.item === item.id ? ' sftp-drop' : ''}`}
                  role={named ? undefined : 'option'} // an option hides what is in it from VoiceOver
                  aria-selected={selected.has(item.id)}
                  aria-posinset={i + 1}
                  aria-setsize={rows.length}
                  aria-label={`${item.name}, ${item.exact ? '' : "this name has characters that can't be shown, "}${what}${side === 'server' ? `, permissions ${permissions(item.mode)}` : ''}`}
                  title={!item.exact ? ODD_NAME : item.kind === 'link' ? `${item.name}, ${link}` : item.name}
                  style={{ top: (i + shift) * ROW_HEIGHT }}
                  onPointerDown={named ? undefined : (e) => pressRow(e, item)}
                  onClick={(e) => clickRow(e, i)}
                  onDoubleClick={() => { if (!still) openItem(item) }}
                  onContextMenu={(e) => {
                    e.preventDefault()
                    e.stopPropagation()
                    listRef.current?.focus()
                    if (still) return
                    if (!selected.has(item.id)) select([item.id], item.id)
                    setMenu({ of: 'items', x: e.clientX, y: e.clientY })
                  }}
                >
                  <Icon className={`sftp-row__icon sftp-row__icon--${item.kind}`} aria-hidden="true" />
                  {named
                    ? <NameField label={`New name for ${item.name}`} name={item.exact ? item.name : ''} select={stem(item)} saving={naming.saving} onSave={(n) => void saveName(n)} onCancel={cancelName} />
                    : <span className="sftp-row__name">{item.name}</span>}
                  <span className="sftp-row__detail sftp-col--modified">{shownDate(item.time)}</span>
                  <span className="sftp-row__detail sftp-col--size">{size(item)}</span>
                  {side === 'server' && <span className="sftp-row__detail sftp-col--permissions">{permissions(item.mode)}</span>}
                </div>
              )
            })}
          </div>
        </div>
        {shut !== null ? (
          <div className="empty-state sftp-body__cover">
            <div className="empty-state__content">
              <h2 className="empty-state__heading">Couldn't Open the Folder</h2>
              <p className="empty-state__body">{shut}</p>
              <div className="empty-state__actions">
                <button type="button" className="empty-state__button" onClick={() => { listRef.current?.focus(); void go({}) }}>Try Again</button>
              </div>
            </div>
          </div>
        ) : folder && rows.length === 0 && !naming && (
          <div className="sftp-body__note">
            <p>{folder.items.length === 0 ? 'This folder is empty.' : 'This folder has only hidden items.'}</p>
            {folder.items.length > 0 && (
              <button type="button" className="button button--secondary" onClick={() => { onShowHidden(true); listRef.current?.focus() }}>Show Hidden Files</button>
            )}
          </div>
        )}
      </div>
      <div ref={statusRef} className="sftp-status" onContextMenu={barMenu}>
        {offered && drop ? drop.words : coming && slow ? (
          <div className="sftp-opening">
            <span className="sftp-opening__name" title={coming.name}>{`Opening “${coming.name}”`}</span>
            {coming.size > 0 && <span>{`, ${formatSize(coming.got)} of ${formatSize(coming.size)}`}</span>}
            <button type="button" className="tab-bar__icon-button" aria-label="Cancel Opening" title="Cancel Opening" onClick={() => { stopFile(); listRef.current?.focus() }}>
              <XMarkIcon aria-hidden="true" />
            </button>
          </div>
        ) : status}
      </div>
      {menu && (
        <ContextMenu
          x={menu.x}
          y={menu.y}
          invoker={listRef.current}
          onClose={() => {
            setMenu(null)
            next.current?.()
            next.current = null
          }}
          items={menu.of === 'items' ? itemsMenu(chosen) : folderMenu()}
        />
      )}
    </section>
  )
}
