// Portty 30 (SFTP-08): the permissions of items on the server (30-UI-SPEC section 7).
import React from 'react'
import type { SFTPItem } from '../wailsjs/go/main/App'

interface PermissionsDialogProps {
  /** false while another dialog is in front; what was changed stays. */
  isOpen: boolean
  /** Without the links, which have no permissions of their own. */
  items: SFTPItem[]
  links: number
  /** Changes these bits and no others. Resolves to what went wrong; null closes the dialog. */
  change: (set: number, clear: number) => Promise<string | null>
  onClose: () => void
}

export function PermissionsDialog(_: PermissionsDialogProps): React.ReactElement | null {
  return null
}
