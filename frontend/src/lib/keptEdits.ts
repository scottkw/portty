// Portty 31: edits that aren't on their server and have no editor; and what is said of edits before something ends.
import type { SFTPEdit, SFTPEditCounts } from '../wailsjs/go/main/App'

/** What the page calls the connection that Go calls conn: ConnectionRow.key. */
export const rowKeyOf = (conn: string): string => conn.replace(/^id:/, 'saved:').replace(/^alias:/, 'config:')

/** One that can't be read may have no name. */
export const editName = (e: SFTPEdit): string => e.name || 'Unknown file'

/** How many files they are of: one can have several. */
export const fileCount = (edits: SFTPEdit[]): number => new Set(edits.map((e) => e.key || e.id)).size

export const hasEdits = (c: SFTPEditCounts): boolean => c.unsent + c.unsafe + c.inApps > 0

const counted = (n: number, one: string, many: (n: string) => string): string[] => (n === 0 ? [] : [n === 1 ? one : many(n.toLocaleString())])
const unkept = ({ unsafe, reason }: SFTPEditCounts): string[] =>
  counted(unsafe, `1 edit can't be kept on this Mac: ${reason}. It is lost if you go on.`, (n) => `${n} edits can't be kept on this Mac: ${reason}. They are lost if you go on.`)

// What becomes of edits, a line each (31-UI-SPEC section 9). An update's are in Go: editLines.

/** When an SFTP tab closes. */
export const closeLines = (c: SFTPEditCounts): string[] => [
  ...counted(c.inApps, `1 file is open in ${c.app}. After closing, later saves there stay on this Mac.`,
    (n) => `${n} files are open in ${c.app || 'other apps'}. After closing, later saves there stay on this Mac.`),
  ...counted(c.unsent, "1 file has an edit that isn't on the server. It's kept on this Mac, and you can upload it later.",
    (n) => `${n} files have edits that aren't on the server. They're kept on this Mac, and you can upload them later.`),
  ...unkept(c),
  ...c.cut.map((name) => `${c.unsent + c.unsafe > 1 ? `“${name}”: ` : ''}The file on the server may be cut short.`),
  ...c.writing.map((name) => `Portty is writing into “${name}” right now. If you go on, that file stays cut short until you upload again.`),
]

/** When the user quits. */
export const quitLines = (c: SFTPEditCounts): string[] => [
  ...counted(c.unsent, "1 file has an edit that isn't on the server. Quit Everything keeps it on this Mac for later.",
    (n) => `${n} files have edits that aren't on the server. Quit Everything keeps them on this Mac for later.`),
  ...counted(c.inApps, '1 file is open in another app. After Quit Everything, later saves there stay on this Mac.',
    (n) => `${n} files are open in other apps. After Quit Everything, later saves there stay on this Mac.`),
  ...unkept(c),
  ...c.writing.map((name) => `Portty is writing into “${name}” right now. Quit Everything leaves that file cut short until you upload again.`),
]

/** When a connection is deleted. Its editors stay open, so nothing is lost by that. */
export const deleteLines = (c: SFTPEditCounts): string[] => [
  ...counted(c.unsent, "1 edit for this server isn't uploaded. It stays on this Mac, but Portty can't upload it any more.",
    (n) => `${n} edits for this server aren't uploaded. They stay on this Mac, but Portty can't upload them any more.`),
  ...counted(c.unsafe, `1 edit can't be kept on this Mac: ${c.reason}.`, (n) => `${n} edits can't be kept on this Mac: ${c.reason}.`),
]
