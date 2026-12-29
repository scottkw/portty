import type React from 'react'
import type { SFTPConflict } from '../wailsjs/go/main/App'

export type ConflictAction = 'cancel' | 'skip' | 'keep_both' | 'merge' | 'replace'

export function ConflictDialog(_props: { conflict: SFTPConflict; onAnswer: (action: ConflictAction) => void }): React.ReactElement {
  return <div role="dialog" />
}
