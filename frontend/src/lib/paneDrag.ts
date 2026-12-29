import type { SFTPFolder, SFTPItem, SFTPTarget } from '../wailsjs/go/main/App'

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

export function dropMeaning(_from: Side | 'finder', _items: SFTPItem[], _over: Over, _connected: boolean): DropMeaning | null {
  return null
}
