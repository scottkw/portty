// Portty 30: the pure parts of an SFTP pane's list.
import type { SFTPItem } from '../wailsjs/go/main/App'

export const ROW_HEIGHT = 28
/** Rows drawn above and below what is in view, so a fast scroll shows no gap. */
const OVERSCAN = 20

const names = new Intl.Collator(undefined, { numeric: true, sensitivity: 'base' })

/** As Finder sorts names: capitals and accents ignored, file2 before file10. */
function byName(a: SFTPItem, b: SFTPItem): number {
  return names.compare(a.name, b.name) || (a.name < b.name ? -1 : a.name > b.name ? 1 : 0)
}

/** The rows of a folder in order: folders first, then everything else. */
export function arrange(items: SFTPItem[]): SFTPItem[] {
  return [...items].sort((a, b) => Number(b.kind === 'folder') - Number(a.kind === 'folder') || byName(a, b))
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
