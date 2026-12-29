import React from 'react'
import { FilePane } from './FilePane'

interface SftpTabProps {
  /** The tab's ID in the app's Go part. */
  tab: string
  server: string
  /** It is the tab in front. */
  active: boolean
}

// Portty 30 (SFTP-01): this Mac on the left, the server on the right.
export function SftpTab({ tab, server, active }: SftpTabProps): React.ReactElement {
  return (
    <div className="sftp-panes">
      <FilePane tab={tab} side="mac" title="This Mac" focused={active} />
      <section className="sftp-pane" role="group" aria-label={server}>
        <div className="sftp-title"><span className="sftp-title__name" title={server}>{server}</span></div>
        <div className="empty-state">
          <div className="empty-state__content">
            <p className="empty-state__body">Not connected.</p>
          </div>
        </div>
      </section>
    </div>
  )
}
