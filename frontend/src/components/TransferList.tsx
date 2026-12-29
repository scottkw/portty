import type React from 'react'
import type { SFTPTotals } from '../wailsjs/go/main/App'

export function TransferList(_props: { tab: string; totals: SFTPTotals; connected: boolean; onGone: () => void }): React.ReactElement {
  return <div className="visually-hidden" aria-live="polite" />
}
