import React, { useEffect, useRef, useState } from 'react'
import { ServerIcon } from '@heroicons/react/24/outline'
import { CancelSFTPConnect, ConnectSFTP, type SFTPState } from '../wailsjs/go/main/App'
import { FilePane } from './FilePane'
import { SSHText } from './SftpSignInDialog'

interface SftpTabProps {
  /** The tab's ID in the app's Go part. */
  tab: string
  server: string
  /** Set when the connection names one. */
  port?: number
  /** Its connection; undefined until the page has heard of it. */
  state?: SFTPState
  /** It is the tab in front. */
  active: boolean
}

/** What a failed connection says: before and after ssh's own text. */
function failure(kind: string, server: string): { heading: string; before?: string; after?: string } {
  switch (kind) {
    case 'hostkey': return {
      heading: "The Server's Key Has Changed",
      before: `${server} answers with another key than the one this Mac knows. Someone may be listening in, or the server was set up again. Portty stopped before signing in.`,
      after: 'If you know why it changed, remove the old key from ~/.ssh/known_hosts and try again.',
    }
    case 'saved_key': return {
      heading: "Couldn't Connect",
      before: "The server didn't accept the saved private key. Remove it in Edit Connection to use other keys.",
    }
    case 'no_sftp': return {
      heading: 'No SFTP on This Server',
      before: "The sign-in worked, but the server didn't start SFTP. Whoever runs the server has to turn it on.",
    }
  }
  return { heading: "Couldn't Connect" }
}

// Portty 30 (SFTP-01): this Mac on the left, the server on the right.
export function SftpTab({ tab, server, port, state, active }: SftpTabProps): React.ReactElement {
  const [front, setFront] = useState<'mac' | 'server'>('mac')
  const [showHidden, setShowHidden] = useState(false) // for both panes
  const panesRef = useRef<HTMLDivElement>(null)
  // The user did something in this Mac's pane while the server connected: the focus stays there.
  const busyRef = useRef(false)
  const link = state?.link ?? 'connecting'
  const up = link === 'up'

  const focusList = (side: 'mac' | 'server') =>
    panesRef.current?.children[side === 'mac' ? 0 : 1].querySelector<HTMLElement>('[role="listbox"]')?.focus()

  const activeRef = useRef(active)
  activeRef.current = active
  useEffect(() => {
    if (!up) return
    if (!activeRef.current) {
      if (!busyRef.current) setFront('server') // it gets the focus when the tab comes to the front
      return
    }
    const at = document.activeElement
    // On nothing: the button of the connecting state had it and is gone.
    const free = !at || at === document.body || (!busyRef.current && panesRef.current!.children[0].contains(at))
    if (free) focusList('server')
  }, [up])

  const act = () => {
    busyRef.current = false
    void (link === 'connecting' ? CancelSFTPConnect(tab) : ConnectSFTP(tab))
  }
  const failed = link === 'failed' ? failure(state!.error, server) : null
  const pane = { tab, active, showHidden, onShowHidden: setShowHidden }
  const touched = () => { busyRef.current = true }

  return (
    <div className="sftp-panes" ref={panesRef}>
      <FilePane
        {...pane}
        side="mac"
        title="This Mac"
        front={front === 'mac'}
        onFront={() => setFront('mac')}
        onOther={() => focusList('server')}
        onTouched={touched}
      />
      {up ? (
        <FilePane
          {...pane}
          side="server"
          title={server}
          front={front === 'server'}
          onFront={() => setFront('server')}
          onOther={() => focusList('mac')}
        />
      ) : (
        <section className="sftp-pane" role="group" aria-label={server}>
          <div className="sftp-title">
            <ServerIcon className="sftp-title__icon" aria-hidden="true" />
            <span className="sftp-title__name" title={server}>{server}</span>
          </div>
          <div className="empty-state sftp-link">
            <div className="empty-state__content">
              {/* The key makes a new element, which is what gets an alert read. The button stays, and keeps the focus. */}
              <div key={`${link} ${state?.error}`} className="sftp-link__text" role={state?.error === 'hostkey' ? 'alert' : 'status'}>
                {failed ? (
                  <>
                    <h2 className="empty-state__heading">{failed.heading}</h2>
                    {failed.before && <p className="empty-state__body">{failed.before}</p>}
                    {state!.said && <SSHText text={state!.said} />}
                    {failed.after && <p className="empty-state__body">{failed.after}</p>}
                  </>
                ) : link === 'connecting' ? (
                  <>
                    <p className="empty-state__body">{`Connecting to ${server}${port && port !== 22 ? ` port ${port}` : ''}…`}</p>
                    {state?.notice && <p className="empty-state__body">{state.notice}</p>}
                  </>
                ) : (
                  <p className="empty-state__body">Not connected.</p>
                )}
              </div>
              <div className="empty-state__actions">
                <button type="button" className={link === 'connecting' ? 'button button--secondary' : 'empty-state__button'} onClick={act}>
                  {link === 'connecting' ? 'Cancel' : failed ? 'Try Again' : 'Connect'}
                </button>
              </div>
            </div>
          </div>
        </section>
      )}
    </div>
  )
}
