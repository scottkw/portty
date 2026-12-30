// Portty 30: the pure parts of an SFTP pane's list.
import type { SFTPItem } from '../wailsjs/go/main/App'

export const ROW_HEIGHT = 28
/** Rows drawn above and below what is in view, so a fast scroll shows no gap. */
const OVERSCAN = 20

export type SortKey = 'name' | 'time' | 'size'
export interface Sort { key: SortKey; desc: boolean }

const collator = new Intl.Collator(undefined, { numeric: true, sensitivity: 'base' })

/** As Finder sorts names: capitals and accents ignored, file2 before file10. */
function byName(a: SFTPItem, b: SFTPItem): number {
  return collator.compare(a.name, b.name) || (a.name < b.name ? -1 : a.name > b.name ? 1 : 0)
}

/** The size a row shows: none for a folder or a link. */
export const shownSize = (i: SFTPItem): number | null => (i.kind === 'folder' || i.kind === 'link' ? null : i.size)

const dates = new Intl.DateTimeFormat(undefined, { dateStyle: 'short', timeStyle: 'short' })
/** A time in Unix seconds; 0 when it isn't known. */
export const shownDate = (seconds: number): string => (seconds === 0 ? '—' : dates.format(seconds * 1000))

const times = new Intl.DateTimeFormat(undefined, { timeStyle: 'short' })
/** When a file was saved, in Unix milliseconds. */
export const shownTime = (ms: number): string => times.format(ms)

/** The rows of a folder in order: folders first, then everything else; equal ones by name. */
export function arrange(items: SFTPItem[], { key, desc }: Sort, showHidden: boolean): SFTPItem[] {
  const value = (i: SFTPItem) => (key === 'time' ? i.time : shownSize(i) ?? -1)
  const flip = desc ? -1 : 1
  return items.filter((i) => showHidden || !i.name.startsWith('.')).sort((a, b) =>
    Number(b.kind === 'folder') - Number(a.kind === 'folder') ||
    (key === 'name' ? flip * byName(a, b) : flip * (value(a) - value(b)) || byName(a, b)))
}

/** The indexes to draw: what is in view, some rows around it, and always the current one. */
export function drawnRows(count: number, scrollTop: number, height: number, current: number): number[] {
  const first = Math.max(0, Math.min(count, Math.floor(scrollTop / ROW_HEIGHT)) - OVERSCAN)
  const end = Math.min(count, Math.ceil((scrollTop + height) / ROW_HEIGHT) + OVERSCAN)
  const rows = Array.from({ length: end - first }, (_, i) => first + i)
  if (current >= 0 && current < first) rows.unshift(current)
  if (current >= end && current < count) rows.push(current)
  return rows
}

const fold = (s: string) => s.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase()

/** The first row whose name starts with text, -1 for none. */
export function typeAhead(rows: SFTPItem[], text: string): number {
  const start = fold(text)
  return rows.findIndex((r) => fold(r.name).startsWith(start))
}

/** The IDs from one row to another, whichever comes first. */
export function range(rows: SFTPItem[], from: number, to: number): number[] {
  return rows.slice(Math.min(from, to), Math.max(from, to) + 1).map((r) => r.id)
}

/** Permission bits as ls writes them: rwxr-xr-x, with s and t for the special ones. */
export function permissions(mode: number): string {
  const bit = (at: number, letter: string) => (mode & at ? letter : '-')
  const x = (at: number, special: number, letter: string) =>
    mode & special ? (mode & at ? letter : letter.toUpperCase()) : bit(at, 'x')
  return bit(0o400, 'r') + bit(0o200, 'w') + x(0o100, 0o4000, 's') +
    bit(0o40, 'r') + bit(0o20, 'w') + x(0o10, 0o2000, 's') +
    bit(0o4, 'r') + bit(0o2, 'w') + x(0o1, 0o1000, 't')
}
