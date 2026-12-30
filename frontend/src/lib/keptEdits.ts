// Portty 31: edits that aren't on their server and have no editor.
import type { SFTPEdit } from '../wailsjs/go/main/App'

/** What the page calls the connection that Go calls conn: ConnectionRow.key. */
export const rowKeyOf = (conn: string): string => conn.replace(/^id:/, 'saved:').replace(/^alias:/, 'config:')

/** One that can't be read may have no name. */
export const editName = (e: SFTPEdit): string => e.name || 'Unknown file'

/** How many files they are of: one can have several. */
export const fileCount = (edits: SFTPEdit[]): number => new Set(edits.map((e) => e.key || e.id)).size
