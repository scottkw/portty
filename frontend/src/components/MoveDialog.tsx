import React from 'react'

interface MoveDialogProps {
  isOpen: boolean
  name: string
  count: number
  path: string
  move: (path: string) => Promise<string | null>
  onClose: () => void
}

export function MoveDialog(_: MoveDialogProps): React.ReactElement | null { return null }
