import { useEffect, useLayoutEffect, useRef, useState, type MouseEvent as Click, type PointerEvent as Press, type RefObject } from 'react'
import type { SFTPFolder, SFTPItem, SFTPProblem, SFTPTarget } from '../wailsjs/go/main/App'
import { OnFileDrop, OnFileDropOff } from '../wailsjs/wailsjs/runtime/runtime'

export type Side = 'mac' | 'server'

/** What is under the pointer: a pane with the folder it shows, and in it an item or the Up button. null: any other place. */
export type Over = { pane: Side; folder: SFTPFolder; item?: SFTPItem; up?: boolean } | null

/** What letting go would do. The ring, the words and the drop all come from this. */
export interface DropMeaning {
  action: 'upload' | 'download' | 'move'
  pane: Side
  ring: 'list' | 'row' | 'up'
  words: string
  to: SFTPTarget
}

/** Links and pipes alone are never copied. */
export const copyable = (items: SFTPItem[]) => items.some((i) => i.kind === 'file' || i.kind === 'folder')

/** The two tables of 30-UI-SPEC section 4. null: no ring, no words, and a drop does nothing. */
export function dropMeaning(from: Side | 'finder', items: SFTPItem[], over: Over, connected: boolean): DropMeaning | null {
  if (!over || (over.pane === 'server' && !connected)) return null
  const { pane, folder, up } = over
  const into = over.item?.kind === 'folder' ? over.item : null
  if (from === pane) {
    if (up) return folder.up ? { action: 'move', pane, ring: 'up', words: `Move to “${folder.up}”`, to: { folder: folder.id, item: 0, up: true } } : null
    if (!into || items.some((i) => i.id === into.id)) return null
    return { action: 'move', pane, ring: 'row', words: `Move to “${into.name}”`, to: { folder: folder.id, item: into.id } }
  }
  if (!connected || (from === 'finder' ? pane === 'mac' : !copyable(items))) return null
  return {
    action: pane === 'server' ? 'upload' : 'download',
    pane,
    ring: into ? 'row' : 'list',
    words: `${pane === 'server' ? 'Upload' : 'Download'} to “${(into ?? folder).name}”`,
    to: { folder: folder.id, item: into?.id ?? 0 },
  }
}

/** What a drag and the transfer list need of a pane, as it is on the screen now. */
export interface PaneHandle {
  folder: SFTPFolder | null
  /** Nothing in the list can be used. */
  still: boolean
  list: HTMLElement
  copy: (items: SFTPItem[], to: SFTPTarget) => void
  move: (items: SFTPItem[], to: SFTPTarget) => void
  /** Uploads files that another app dropped. */
  upload: (paths: string[], to: SFTPTarget) => void
  /** Asks about what the delete row left; name is empty for several items. */
  deleteAgain: (row: number, name: string) => void
  /** Says why something with this name didn't start. */
  started: (asked: Promise<SFTPProblem>, word: string) => void
}

const START_PX = 4
const EDGE_PX = 28

interface Drag {
  from: Side | 'finder'
  /** None from Finder: the page hears what they are only after the drop. */
  items: SFTPItem[]
  /** The folder they are in. */
  folder: number
  x: number
  y: number
  /** What lay at x and y when the pointer came there; null once that is no longer sure. */
  seen: string | null
  drop: DropMeaning | null
  /** From Finder, let go: what that does once Wails brings the paths. */
  landed?: DropMeaning | null
}

/** How far a list scrolls in a frame while the pointer is at y: the closer to the edge, the further. 0: it doesn't. */
function step(list: HTMLElement, y: number): number {
  const { top, bottom } = list.getBoundingClientRect()
  if (y < top || y >= bottom) return 0
  const up = top + EDGE_PX - y
  const down = y - bottom + EDGE_PX
  if (down > 0) return list.scrollTop + list.clientHeight < list.scrollHeight ? down : 0
  return up > 0 && list.scrollTop > 0 ? -up : 0
}

/**
 * Dragging in an SFTP tab: with pointer events between the panes, with the page's own drag events from
 * Finder. A drag holds items and their folder, never elements.
 */
export function usePaneDrag(panes: Record<Side, RefObject<PaneHandle | null>>, active: boolean, connected: boolean) {
  /** what is empty for files from Finder: macOS draws those. */
  const [shown, setShown] = useState<{ what: string; drop: DropMeaning | null } | null>(null)
  const drag = useRef<Drag | null>(null)
  const frame = useRef(0)
  const pressed = useRef<AbortController | null>(null)
  const dragged = useRef(false)
  const labelRef = useRef<HTMLDivElement>(null)
  const linkUp = useRef(connected)
  linkUp.current = connected

  const end = () => {
    drag.current = null
    cancelAnimationFrame(frame.current)
    frame.current = 0
    pressed.current?.abort()
    setShown(null)
  }

  const paneAt = (x: number, y: number) => {
    if (document.querySelector('[aria-modal="true"]')) return null
    const el = document.elementFromPoint(x, y)
    const section = el?.closest('.sftp-pane')
    const pane = section && (['mac', 'server'] as const).find((s) => panes[s].current?.list.closest('.sftp-pane') === section)
    return pane ? { el: el!, pane, at: panes[pane].current! } : null
  }
  const overAt = (x: number, y: number): Over => {
    const found = paneAt(x, y)
    if (!found?.at.folder || found.at.still) return null
    const { el, pane, at: { folder, list } } = found
    const on = el.closest<HTMLElement>('[data-drop]')?.dataset.drop
    if (on === 'up') return { pane, folder, up: true }
    // A row that runs by under the pointer is nobody's choice.
    const item = on && step(list, y) === 0 ? folder!.items.find((i) => i.id === Number(on)) : undefined
    return { pane, folder: folder!, item }
  }

  const place = () => {
    const [d, el] = [drag.current, labelRef.current]
    if (!d || !el) return
    el.style.left = `${Math.min(d.x + 12, window.innerWidth - el.offsetWidth - 8)}px`
    el.style.top = `${Math.min(d.y + 12, window.innerHeight - el.offsetHeight - 8)}px`
  }
  useLayoutEffect(place)

  /** Looks what a drop at x and y would do. What changes under a pointer that stays is no target until it moves. */
  const look = (d: Drag, x: number, y: number) => {
    const meaning = dropMeaning(d.from, d.items, overAt(x, y), linkUp.current)
    const now = JSON.stringify(meaning)
    if (x !== d.x || y !== d.y) d.seen = now
    else if (d.seen !== now) d.seen = null
    d.x = x
    d.y = y
    const drop = d.seen === null ? null : meaning
    if (JSON.stringify(drop) !== JSON.stringify(d.drop)) {
      d.drop = drop
      setShown((s) => s && { ...s, drop })
    }
    place()
  }
  /** What the drop at x and y does: only what the ring and the words said until now. */
  const land = (d: Drag, x: number, y: number): DropMeaning | null => {
    const said = JSON.stringify(d.drop)
    look(d, x, y)
    return JSON.stringify(d.drop) === said ? d.drop : null
  }

  const tick = () => {
    const d = drag.current
    if (!d) return
    if (d.from !== 'finder' && panes[d.from].current?.folder?.id !== d.folder) return end()
    const list = paneAt(d.x, d.y)?.at.list
    if (list) list.scrollTop += step(list, d.y)
    look(d, d.x, d.y)
    frame.current = requestAnimationFrame(tick)
  }

  const press = (from: Side, e: Press, begin: () => SFTPItem[]) => {
    end()
    const { pointerId, clientX, clientY } = e
    const { signal } = (pressed.current = new AbortController())
    const on = { capture: true, signal }
    window.addEventListener('pointermove', (m) => {
      if (m.pointerId !== pointerId) return
      if (!(m.buttons & 1)) return end()
      if (!drag.current) {
        const pane = panes[from].current
        if (Math.hypot(m.clientX - clientX, m.clientY - clientY) < START_PX || !pane?.folder) return
        pane.list.setPointerCapture(pointerId)
        const items = begin()
        dragged.current = true
        drag.current = { from, items, folder: pane.folder.id, x: clientX, y: clientY, seen: null, drop: null }
        setShown({ what: items.length === 1 ? items[0].name : `${items.length.toLocaleString()} items`, drop: null })
        frame.current = requestAnimationFrame(tick)
      }
      look(drag.current, m.clientX, m.clientY)
    }, on)
    window.addEventListener('pointerup', (u) => {
      if (u.pointerId !== pointerId) return
      const d = drag.current
      const pane = panes[from].current
      const drop = d && pane?.folder?.id === d.folder ? land(d, u.clientX, u.clientY) : null
      end()
      if (drop) pane![drop.action === 'move' ? 'move' : 'copy'](d!.items, drop.to)
    }, on)
    for (const type of ['pointercancel', 'lostpointercapture']) window.addEventListener(type, end, on)
    window.addEventListener('blur', end, { signal }) // not of what is in the page, which only capture hears
    window.addEventListener('selectstart', (s) => s.preventDefault(), on)
    window.addEventListener('keydown', (k) => {
      if (k.key !== 'Escape' || !drag.current) return
      k.preventDefault() // else it ends full screen
      k.stopPropagation()
      end()
    }, on)
  }
  /** The click that comes after a drag selects and opens nothing. */
  const clicks = {
    onPointerDownCapture: () => { dragged.current = false },
    onClickCapture: (e: Click) => {
      if (!dragged.current || e.detail === 0) return // 0: pressed with the keyboard
      e.preventDefault()
      e.stopPropagation()
    },
  }

  useEffect(() => { if (!connected && drag.current) end() }, [connected])
  useEffect(() => {
    if (!active) return
    const stop = new AbortController()
    const on = { capture: true, signal: stop.signal }
    // The page never opens or takes what is dropped, and Wails' own listeners would accept it in every place.
    const own = (e: DragEvent) => { e.preventDefault(); e.stopPropagation() }
    const over = (e: DragEvent) => {
      own(e)
      const types = e.dataTransfer?.types
      const files = types?.includes('Files') && !types.includes('text/uri-list') // that is a picture of a web page
      if (files) {
        if (drag.current?.from !== 'finder' || drag.current.landed !== undefined) {
          end()
          drag.current = { from: 'finder', items: [], folder: 0, x: NaN, y: NaN, seen: null, drop: null }
        }
        if (!frame.current) {
          setShown({ what: '', drop: null })
          frame.current = requestAnimationFrame(tick)
        }
        look(drag.current, e.clientX, e.clientY)
      }
      if (e.dataTransfer) e.dataTransfer.dropEffect = files && drag.current?.drop ? 'copy' : 'none'
    }
    const hide = (d: Drag) => {
      d.drop = null
      cancelAnimationFrame(frame.current)
      frame.current = 0
      setShown(null)
    }
    window.addEventListener('dragenter', over, on)
    window.addEventListener('dragover', over, on)
    window.addEventListener('dragleave', (e) => {
      own(e)
      // It leaves the window, or only an element: then a dragover follows at once.
      if (drag.current?.from === 'finder' && !e.relatedTarget) hide(drag.current)
    }, on)
    window.addEventListener('drop', (e) => {
      own(e)
      const d = drag.current
      if (d?.from !== 'finder' || d.landed !== undefined) return
      d.landed = land(d, e.clientX, e.clientY)
      hide(d)
    }, on)
    // No pointer moves in the page during a drag from outside: that one is over.
    window.addEventListener('pointermove', () => { if (drag.current?.from === 'finder' && drag.current.landed === undefined) end() }, on)
    // Wails tells of a drop before the page does, but nothing promises that.
    OnFileDrop((x, y, paths) => {
      const d = drag.current
      if (d?.from !== 'finder') return
      const drop = d.landed !== undefined ? d.landed : land(d, x, y)
      end()
      if (drop && paths.some((p) => p !== '')) panes.server.current?.upload(paths, drop.to)
    }, false)
    return () => {
      stop.abort()
      OnFileDropOff()
      end()
    }
  }, [active])

  return { drag: shown, labelRef, press, clicks }
}
