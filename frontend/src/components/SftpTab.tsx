import React, { useEffect, useRef, useState } from 'react'
import { createPortal } from 'react-dom'
import { InformationCircleIcon, ServerIcon } from '@heroicons/react/24/outline'
import {
  CancelSFTPConnect, ConnectSFTP, DeleteSFTPItems, ReconnectSFTP, StopSFTPDelete, type SFTPCount, type SFTPEdit, type SFTPFolder, type SFTPState,
} from '../wailsjs/go/main/App'
import { FilePane, type OpenHow, type PaneQuestion, type SFTPFileProblem } from './FilePane'
import { RegenerateKeyModal } from './RegenerateKeyModal'
import { SessionEndedBanner } from './SessionEndedBanner'
import { SSHText } from './SftpSignInDialog'
import { TransferList } from './TransferList'
import { usePaneDrag, type PaneHandle } from '../lib/paneDrag'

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
  /** Shows what of a folder's row wasn't copied, or wasn't deleted: then deleted is how many items that was about. */
  onDetails: (row: number, name: string, deleted: number) => void
  /** Asks where to move items of a pane, or for their permissions; null takes the question back. */
  onAsk: (q: PaneQuestion | null) => void
  /** Opens a file of the server beside this tab. Resolves to what went wrong, or null. */
  onOpenFile: (folder: number, item: number, how: OpenHow) => Promise<SFTPFileProblem | null>
  /** What the Mac's app for texts is called; '' for none. */
  app?: string
  /** No other dialog comes before the question of a delete. */
  asks: boolean
  /** The files of this tab that are open in a Mac app, and the edits of this server that have no editor. */
  edits: SFTPEdit[]
  /** Shows every edit that isn't on its server. */
  onShowEdits: () => void
  /** Goes to the editor, the list or the row that has the file of an edit. */
  onShowEdit?: (edit: SFTPEdit) => void
  /** The server's pane says it; a new object says it again. */
  says?: { text: string; settings?: boolean }
  /** Opens Settings, where the app for texts is chosen. */
  onSettings?: () => void
  /** The edit whose row is to be shown; a new object shows it again. */
  row?: { edit: string }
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

/** What the server's pane says over its list while the link is down (30-UI-SPEC section 9). */
function LinkStrip({ tab, server, state }: { tab: string; server: string; state: SFTPState }): React.ReactElement {
  const [pressedIn, setPressedIn] = useState<SFTPState | null>(null) // the next state takes a press again
  const pressed = pressedIn === state
  const reconnect = () => { setPressedIn(state); void ReconnectSFTP(tab) }
  if (state.link === 'gone') return <SessionEndedBanner kind="ssh-gone" />
  if (state.link === 'lost' && !state.reason) return <SessionEndedBanner kind="ssh-lost" onReconnect={reconnect} reconnectPressed={pressed} />
  const failed = state.link === 'lost'
  return (
    <div className="banner banner--info" role="status" aria-live="polite" onMouseDown={(e) => e.preventDefault()}>
      <InformationCircleIcon className="banner__icon" aria-hidden="true" />
      <span className="banner__message">
        {failed ? `Couldn't reconnect: ${state.reason}.` : `Connecting to ${server}…${state.notice && ` ${state.notice}`}`}
      </span>
      {failed ? (
        <button type="button" className="banner__action" aria-disabled={pressed || undefined} onClick={() => { if (!pressed) reconnect() }}>Reconnect</button>
      ) : (
        <button type="button" className="banner__action" onClick={() => void CancelSFTPConnect(tab)}>Cancel</button>
      )}
    </div>
  )
}

interface DeleteQuestionProps {
  server: string
  count: SFTPCount
  onDelete: () => void
  onStop: () => void
}

/** The question before a delete on the server (30-UI-SPEC section 7). The number is what Go counted until now. */
function DeleteQuestion({ server, count: c, onDelete, onStop }: DeleteQuestionProps): React.ReactElement {
  const items = (n: number) => `${n.toLocaleString()} ${n === 1 ? 'item' : 'items'}`
  const all = items(c.items + c.of)
  const more = c.of - c.names.length
  let found = ''
  if (c.done && c.reason) found = `Portty couldn't look into every folder: ${c.reason}. It found ${all}; there may be more.`
  else if (c.done && c.kind === 'folder' && c.items === 0) found = 'The folder is empty.'
  else if (c.done && c.folders) found = `With everything inside, that's ${all}, hidden ones included.`
  const what = c.of > 1 ? `${c.of.toLocaleString()} Items` : ({ file: 'File', folder: 'Folder', link: 'Link' }[c.kind] ?? 'Item')
  return (
    <RegenerateKeyModal
      isOpen
      titleId="sftp-delete-title"
      title={c.of === 1 ? `Delete “${c.names[0]}”?` : `Delete ${items(c.of)}?`}
      body={(
        <>
          {`${c.of === 1 ? '' : `${items(c.of)} in `}“${c.path}” on ${server} will be deleted. The server has no Trash, so this can't be undone.`}
          {c.of > 1 && c.names.map((name, i) => <React.Fragment key={i}><br />{name}</React.Fragment>)}
          {c.of > 1 && more > 0 && <><br />{`…and ${more.toLocaleString()} more`}</>}
          {!c.done && c.folders && <><br />{`Counting what's inside… ${c.items.toLocaleString()} so far.`}</>}
          {found && <br />}
          <span role="status">{found}</span>
          {c.links && <><br />Links are deleted, not what they point to.</>}
        </>
      )}
      confirmLabel={c.reason ? 'Delete Anyway' : `Delete ${what}`}
      actingLabel="Deleting…"
      cancelLabel="Cancel"
      destructive
      confirmDisabled={!c.done}
      onConfirm={async () => onDelete()}
      onCancel={onStop}
    />
  )
}

// Portty 30 (SFTP-01): this Mac on the left, the server on the right.
export function SftpTab({ tab, server, port, state, active, onDetails, onAsk, onOpenFile, app, asks, edits, onShowEdits, onShowEdit, onSettings, says, row }: SftpTabProps): React.ReactElement {
  const [front, setFront] = useState<'mac' | 'server'>('mac')
  const [showHidden, setShowHidden] = useState(false) // for both panes
  const [macFolder, setMacFolder] = useState<SFTPFolder | null>(null)
  const [serverFolder, setServerFolder] = useState<SFTPFolder | null>(null)
  const panesRef = useRef<HTMLDivElement>(null)
  // The user did something in this Mac's pane while the server connected: the focus stays there.
  const busyRef = useRef(false)
  const link = state?.link ?? 'connecting'
  const down = link === 'lost' || link === 'reconnecting' || link === 'gone'
  const listed = link === 'up' || down // the list outlives the link
  const macPane = useRef<PaneHandle>(null)
  const serverPane = useRef<PaneHandle>(null)
  const { drag, labelRef, press, clicks } = usePaneDrag({ mac: macPane, server: serverPane }, active, link === 'up')
  const dropIn = (side: 'mac' | 'server') => (drag?.drop?.pane === side ? drag.drop : null)

  const focusList = (side: 'mac' | 'server') =>
    panesRef.current?.children[side === 'mac' ? 0 : 1].querySelector<HTMLElement>('[role="listbox"]')?.focus()

  const activeRef = useRef(active)
  activeRef.current = active
  const wasListed = useRef(false)
  useEffect(() => {
    if (!listed) {
      // Another host key took the list away, and the focus with it.
      if (wasListed.current && activeRef.current && document.activeElement === document.body) focusList('mac')
      wasListed.current = false
      return
    }
    wasListed.current = true
    if (!activeRef.current) {
      if (!busyRef.current) setFront('server') // it gets the focus when the tab comes to the front
      return
    }
    const at = document.activeElement
    // On nothing: the button of the connecting state had it and is gone.
    const free = !at || at === document.body || (!busyRef.current && panesRef.current!.children[0].contains(at))
    if (free) focusList('server')
  }, [listed])

  const act = () => {
    busyRef.current = false
    void (link === 'connecting' ? CancelSFTPConnect(tab) : ConnectSFTP(tab))
  }
  const failed = link === 'failed' ? failure(state!.error, server) : null
  const linkText = `${tab}-link`
  const waitText = `${tab}-wait`
  const notNow = (into: SFTPFolder | null) => (link !== 'up' ? linkText : into ? undefined : waitText)
  const pane = { tab, active, showHidden, onShowHidden: setShowHidden, onAsk }
  const touched = () => { busyRef.current = true }

  const panes = (
    <div className="sftp-panes" ref={panesRef}>
      <FilePane
        {...pane}
        side="mac"
        title="This Mac"
        front={front === 'mac'}
        onFront={() => setFront('mac')}
        onOther={() => focusList('server')}
        onTouched={touched}
        onShown={setMacFolder}
        into={link === 'up' ? serverFolder : null}
        notNow={notNow(serverFolder)}
        got={state?.macGot ?? 0}
        handle={macPane}
        drop={dropIn('mac')}
        offered={false}
        onPress={(e, begin) => press('mac', e, begin)}
      />
      {listed ? (
        <FilePane
          {...pane}
          side="server"
          title={server}
          onOpenFile={onOpenFile}
          onShowEdit={onShowEdit}
          onSettings={onSettings}
          says={says}
          app={app}
          coming={state?.opening}
          front={front === 'server'}
          onFront={() => setFront('server')}
          onOther={() => focusList('mac')}
          // Another strip for each state: a second press meant for the old button must not reach the next.
          strip={down && <div id={linkText}><LinkStrip key={`${link} ${state!.reason}`} tab={tab} server={server} state={state!} /></div>}
          onShown={setServerFolder}
          into={macFolder}
          notNow={notNow(macFolder)}
          got={state?.serverGot ?? 0}
          handle={serverPane}
          drop={dropIn('server')}
          offered={drag?.what === ''}
          onPress={(e, begin) => press('server', e, begin)}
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
              <div key={`${link} ${state?.error}`} id={linkText} className="sftp-link__text" role={state?.error === 'hostkey' ? 'alert' : 'status'}>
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
  return (
    <div className="sftp-tab" {...clicks}>
      {panes}
      <div id={waitText} hidden>The other pane hasn't opened its folder yet.</div>
      {state && <TransferList tab={tab} totals={state.transfers} connected={link === 'up'} onGone={() => focusList(front)} onDetails={onDetails}
        onDeleteAgain={(row, name) => serverPane.current?.deleteAgain(row, name)} edits={edits} onShowEdits={onShowEdits} row={row} />}
      {state?.count && active && asks && createPortal(
        <DeleteQuestion
          key={state.count.id}
          server={server}
          count={state.count}
          onDelete={() => serverPane.current?.started(DeleteSFTPItems(tab, state.count!.id), 'delete')}
          onStop={() => void StopSFTPDelete(tab, state.count!.id)}
        />, document.body)}
      {drag?.what && (
        <div ref={labelRef} className="sftp-drag" aria-hidden="true">
          <div className="sftp-drag__line">{drag.what}</div>
          {drag.drop && <div className="sftp-drag__line sftp-drag__words">{drag.drop.words}</div>}
        </div>
      )}
    </div>
  )
}
