import React, { useEffect, useState, useCallback, useRef, useMemo, useSyncExternalStore, startTransition } from 'react'
import type { IProgressState } from '@xterm/addon-progress'
import { TabBar, type Tab } from './components/TabBar'
import { EmptyState } from './components/EmptyState'
import { desktopTabId, hostlessWebSessionId, nextActiveTabId, peerTabParts, peerTabsRemoved, renameInList, tabLabel, webSessionTabId } from './lib/tabs'
import { RegenerateKeyModal } from './components/RegenerateKeyModal'
import { Sidebar } from './components/Sidebar'
import { connectError, connectionRows, isDisconnected, mostRecentSession, newSessionName, NEW_CONNECTION, sessionKey, SSH_DAEMON_OUTDATED, toConnection, type ConnectionRow } from './lib/connections'
import { ConnectionSheet } from './components/ConnectionSheet'
import { SettingsSheet, type Appearance } from './components/SettingsSheet'
import { ShareDesktopSheet } from './components/ShareDesktopSheet'
import { AdmitSheet } from './components/AdmitSheet'
import { ShareBanner } from './components/ShareBanner'
import { useDesktopShare, NO_SHARE_EVENTS } from './lib/desktopShare'
import { stripAnsi } from './lib/stripAnsi'
import { sanitizeFilename } from './lib/sanitizeFilename'
import { detectMode, readWebModeParams } from './lib/webMode'
import { usePhone } from './lib/phoneQuery'
import { useVisualViewportInset } from './lib/visualViewportInset'
import {
  CreateSession,
  CreateSSHSession,
  OpenSFTPTab,
  OpenSFTPFile,
  SFTPTextApp,
  CloseSFTPTab,
  UnfinishedSFTPTransfers,
  SFTPState,
  AnswerSFTPQuestion,
  SFTPSaveQuestion,
  AnswerSFTPSave,
  AnswerSFTPConflict,
  CloseSFTPEdit,
  AnswerSFTPEdit,
  OpenKeptSFTPEdit,
  SFTPEdits,
  SFTPEditCounts,
  SFTPEditsKept,
  UploadSFTPEdit,
  SaveSFTPEditAgain,
  DeleteConnection,
  SavedSignIn,
  type SavedSignInResult,
  ListConnections,
  ICloudStatus,
  DismissICloudNotice,
  KeepConnection,
  DeletedNoticeSeen,
  ListSessions,
  ListSessionsChecked,
  KillSession,
  RenameSession,
  GetRelayPort,
  GetTailscaleStatus,
  SetSessionShared,
  RetryDaemon,
  GetDaemonError,
  GetRemoteSessionsWithMeta,
  ConnectPeerSession,
  GetUpdateStatus,
  DownloadUpdate,
  GetPluginSettings,
  QuitGUIOnly,
  QuitAll,
  SaveTerminalSession,
  SetTrayProgress,
  GetAppearance,
  GetTerminalFont,
  GetDaemonRestartPrompt,
  AnswerDaemonRestart,
  GetDaemonRestartMoveFailed,
  GetDaemonUpdateNeeded,
  SSHSaveQuestion,
  AnswerSSHSave,
} from './wailsjs/go/main/App'
import { aggregateProgress } from './lib/aggregateProgress'
import type { Connection, ConnectionList, ICloudState, SavedConnection, SessionInfo, RemotePeerSessions, SFTPEdit, SFTPEditQuestion, SSHQuestion } from './wailsjs/go/main/App'
import type { RemotePeerSessions as SidebarPeer } from './lib/remoteSession'
import type { DesktopRowState } from './lib/sidebarPeers'
import { daemon } from './wailsjs/go/models'
type PluginSettings = daemon.PluginSettings
import { EventsOn } from './wailsjs/wailsjs/runtime/runtime'
import { NewSessionModal } from './components/NewSessionModal'
import { SharePopover } from './components/SharePopover'
import { clean, menuShareError, menuStopError } from './lib/shareCopy'
import { SaveSignInBanner } from './components/SaveSignInBanner'
import { deleteBody, deleteTold, ICLOUD_CHANGED } from './lib/signInCopy'
import { adaptRemoteSession } from './lib/remoteAdapter'
import { peerConnectVerdict } from './lib/closeReasons'
import type { ReconnectVerdict } from './lib/relayClient'
import { desktopConnectHost, peerView, shortHost } from './lib/sidebarPeers'
import { KEEP, keepFailed, markedBanner, SYNC_BANNER } from './lib/syncCopy'
import type { AdaptedRemoteSessionInfo } from './lib/remoteAdapter'
import { ExclamationTriangleIcon, InformationCircleIcon, XMarkIcon } from '@heroicons/react/24/outline'
import { TailscaleBanner } from './components/TailscaleBanner'
import type { TailscaleHealth } from './lib/tailscale'
import { WebShareSessionView } from './components/WebShareSessionView'
import { LinkNoLongerWorks } from './components/LinkNoLongerWorks'
import { UserRefused } from './components/UserRefused'
import { TerminalPanel } from './components/TerminalPanel'
import { DesktopTab } from './components/DesktopTab'
import { fileProblem, TO_SETTINGS, type OpenHow, type PaneQuestion, type SFTPFileProblem } from './components/FilePane'
import { MoveDialog } from './components/MoveDialog'
import { PermissionsDialog } from './components/PermissionsDialog'
import { RemoteEditor } from './components/RemoteEditor'
import { SftpTab } from './components/SftpTab'
import { SftpSignInDialog } from './components/SftpSignInDialog'
import { ConflictDialog } from './components/ConflictDialog'
import { EditQuestionDialog, answerProblem, closeAsk, openAsk, uploadAsk } from './components/EditQuestionDialog'
import { KeptEditsDialog } from './components/KeptEditsDialog'
import { closeLines, deleteLines, editName, fileCount, hasEdits, rowKeyOf } from './lib/keptEdits'
import { TransferDetailsDialog } from './components/TransferDetailsDialog'
import { ErrorBoundary } from './components/ErrorBoundary'
import { UpdateBanner } from './components/UpdateBanner'
import type { UpdateStatus } from './components/UpdateBanner'
import { WebGLRecoveryBanner } from './components/WebGLRecoveryBanner'
import { PluginToggleBanner } from './components/PluginToggleBanner'
import { QuitConfirmModal } from './components/QuitConfirmModal'
import { useColorScheme } from './lib/useColorScheme'
import { LIGHT_PALETTE, DARK_PALETTE } from './lib/terminalPalettes'
import { DEFAULT_TERMINAL_FONT_SIZE, terminalFontFamily, type TerminalFont } from './lib/terminalFont'
import { measureInitialGrid } from './lib/initialGrid'
import { dropPeerSnapshot, peerSnapshotHost } from './lib/peerSnapshots'
import { ofServer, PreviewStore } from './lib/previewStore'
import { PREVIEW_MIMES, type PreviewEvent } from './lib/previewAssembler'
import { PreviewPanel } from './components/PreviewPanel'


const SHARE_POPOVER_ID = 'share-popover'

/**
 * Phase 11 (UI-SPEC "Position"): a new preview tab goes right after its session's tab and
 * that session's earlier previews; with neither open, at the end.
 */
function insertPreviewTab(prev: Tab[], tab: Tab): Tab[] {
  if (prev.some((t) => t.id === tab.id)) return prev
  let at = -1
  prev.forEach((t, i) => { if (t.id === tab.ownerTabId || t.ownerTabId === tab.ownerTabId) at = i })
  return at === -1 ? [...prev, tab] : [...prev.slice(0, at + 1), tab, ...prev.slice(at + 1)]
}

/** An SFTP tab isn't a session, and neither is a preview or an editor from one: when the daemon's sessions are read anew they stay, and stay in front. */
const isSFTP = (t: Tab) => t.type === 'sftp' || ofServer(t)

/** What p says, or otherwise when it fails or takes longer than ms: a lost answer holds no dialog up. */
const within = <T,>(ms: number, p: Promise<T>, otherwise: T): Promise<T> =>
  Promise.race([p.catch(() => otherwise), new Promise<T>((r) => { setTimeout(() => r(otherwise), ms) })])

/** Focuses a row of the Connections group; false when it isn't there. */
function focusRow(key: string): boolean {
  const row = Array.from(document.querySelectorAll<HTMLElement>('[data-row-key]')).find((el) => el.dataset.rowKey === key)
  row?.focus()
  return !!row
}

/** Gives the keyboard to a tab's terminal, to the active pane of an SFTP tab, or to an editor's text, unless a dialog is over that. */
function focusTerminal(tabId: string): void {
  const panel = document.getElementById(`tabpanel-${tabId}`)
  if (panel?.hasAttribute('inert')) return
  panel?.querySelector<HTMLElement>('.xterm-helper-textarea, .sftp-pane--front [role="listbox"], .editor__text')?.focus()
}

/** Phase 29: one tab's question to save, and what became of the answer. */
interface TabSaveAsk {
  sessionId: string
  /** The tab's ID in Go when it is an SFTP tab: the app answers then, not the service. */
  sftp?: string
  /** The session runs on another Mac; mac is that Mac's name. */
  remote: boolean
  mac: string | null
  q: SSHQuestion
  outcome?: string
  busy?: boolean
}
const sendSaveAnswer = (a: TabSaveAsk, action: 'save' | 'never' | 'not_now') =>
  (a.sftp ? AnswerSFTPSave(a.sftp, a.q.id, action) : AnswerSSHSave(a.sessionId, a.remote, a.q.id, action))
/** Results that stay after their question is gone. */
const RESULTS = ['saved', 'expired', 'unreachable', 'unusable']
/** unkept: by edit, why its newest text isn't on this Mac's disk. */
type CountedEdits = SFTPEditCounts & { unkept: Record<string, string> }
const without = <T,>(all: Record<string, T>, key: string): Record<string, T> => {
  if (!(key in all)) return all
  const next = { ...all }
  delete next[key]
  return next
}

/**
 * App is the root component — it owns all tab state and wires
 * the Wails-generated TypeScript bindings to the child components.
 */
function App(): React.ReactElement {
  // Phase 120-06 — single source of truth for "is this React shell running in
  // a regular browser under /app/ vs inside the Wails desktop runtime?" Used
  // to gate the Wails RPC suite (init, retryInit, sessions polls) so the SPA
  // can be served to web-share viewers without crashing on Wails-only calls.
  // See 120-VERIFICATION.md Human Verification #2 + lib/webMode.ts.
  const mode = detectMode()
  // webParams is captured once on first mount — URL params don't change for
  // the lifetime of the SPA. useMemo keeps the reference stable so dependency
  // arrays of downstream effects never see false re-evaluations.
  const webParams = useMemo(() => readWebModeParams(), [])
  // Portty 04-06 (SHAR-03): web mode with an incomplete link, or a cap the server
  // refuses, shows Link No Longer Works and no tab.
  const [webLinkDead, setWebLinkDead] = useState(() => mode === 'web' && (!webParams.sessionId || !webParams.capToken))
  // Portty 14-04 (MOB-05): the share server refused this device's Tailscale account. Final, no redial.
  const [webOtherUser, setWebOtherUser] = useState(false)
  // Host label from the cap-verified session info, for the stopped-sharing banner.
  const [webHost, setWebHost] = useState('')
  // Portty 14-10: the web viewer's capability has write (from /info perms); undefined until known or when the call failed.
  const [webCanWrite, setWebCanWrite] = useState<boolean | undefined>(undefined)
  // Portty 14-11 (MOB-01): on a phone in the browser, the root follows the visual viewport so the key bar rides above the keyboard.
  const phone = usePhone()
  const { keyboardUp } = useVisualViewportInset(mode === 'web' && phone)
  // NAV-03: both modes start with no tabs. Desktop init restores running
  // sessions as tabs; web mode opens the ?session= view (effect below).
  const [tabs, setTabs] = useState<Tab[]>([])
  const [activeId, setActiveId] = useState<string | null>(null)
  const [relayPort, setRelayPort] = useState<number | null>(null)
  const [tabCounter, setTabCounter] = useState(1)
  const [showNewSessionModal, setShowNewSessionModal] = useState(false)
  // Hide/Show Sidebar (button, toolbar button, View menu ⌃⌘S). Not persisted.
  const [sidebarHidden, setSidebarHidden] = useState(false)
  // Full hostname of the peer whose (one mounted) tab shows the reconnecting banner; its sidebar dot turns amber.
  const [reconnectingHost, setReconnectingHost] = useState<string | null>(null)
  // Session id the End Session… confirm is open for (TERM-03); null = closed.
  const [endSessionTarget, setEndSessionTarget] = useState<string | null>(null)
  // Portty 04-05: the sidebar menu's last Share / Stop Sharing failure (UI-SPEC
  // warning banner); cleared on Dismiss or that session's next success.
  const [shareFailure, setShareFailure] = useState<{ sessionId: string; text: string } | null>(null)
  // Track font size per session: sessionId -> fontSize (pixels)
  const [fontSizes, setFontSizes] = useState<Record<string, number>>({})
  // Quick 261116-ku9 R1: Settings ▸ Terminal Font. Unzoomed tabs follow its size;
  // ⌘+/⌘− zoom starts from it. The family applies to every local tab.
  const [terminalFont, setTerminalFont] = useState<TerminalFont>({ family: '', size: DEFAULT_TERMINAL_FONT_SIZE })
  const terminalFontStack = useMemo(() => terminalFontFamily(terminalFont.family), [terminalFont.family])
  // Quick 261116-ku9 R2: the grid each new session's PTY was spawned at, so its xterm starts there too.
  const spawnGridRef = useRef<Record<string, { cols: number; rows: number }>>({})
  // Tailscale health state
  const [tailscaleHealth, setTailscaleHealth] = useState<TailscaleHealth | null>(null)
  // NET-01: null means "not checked yet" (and always in web mode), which is not "off".
  const tailscaleOff = tailscaleHealth !== null && !tailscaleHealth.connected
  // Phase 22 click-to-share: the tray, a notification or Settings opens the sheet. No Wails events in web mode.
  const share = useDesktopShare(mode === 'web' ? NO_SHARE_EVENTS : undefined)
  // Secure Event Input blinds the physical-input check only while someone could be typing remotely.
  const secureInputBanner = share.state.secureInput && share.state.anyController
  const [daemonError, setDaemonError] = useState<string | null>(null)
  // Plugin settings state (PLUG-03): updated by GetPluginSettings on mount
  // and by the EventsOn('settings:plugins') subscription. Threaded into every
  // open TerminalPanel via prop. Phase 92 contract: TerminalPanel accepts the
  // prop but does not consume it; Phase 93 wires consumption.
  const [pluginConfig, setPluginConfig] = useState<PluginSettings | null>(null)
  // Phase 12 gap 1: a desktop peer tab follows this Mac's own web-links toggle and modifier, and nothing
  // else (no webgl, clipboard, search, serialize or progress). See the comment at the peer tab below.
  const peerPluginConfig = useMemo(
    () => daemon.PluginSettings.createFrom({
      webLinks: pluginConfig?.webLinks === true,
      webLinksConfig: pluginConfig?.webLinksConfig,
    }),
    [pluginConfig],
  )

  // Phase 97 SER-01: saver registry. TerminalPanel registers a closure
  // that returns the addon's serialize() output keyed by sessionId; App
  // uses it when handleRequestSave fires from the TabBar context menu.
  // Cleared on unmount via TerminalPanel's useEffect cleanup (Pitfall #6).
  const [serializerRegistry, setSerializerRegistry] = useState<
    Record<string, (() => string) | null>
  >({})

  // Phase 97 SER-01: one-shot save-feedback banner. Mirrors the
  // localBanner pattern — info kind for "Serialize disabled"
  // affordance, error kind for write/dialog failures.
  const [saveBanner, setSaveBanner] = useState<{ kind: 'info' | 'error'; text: string } | null>(null)

  // Phase 98 PRG-02/PRG-03 — progress registry (mirrors Phase 97 saver registry shape).
  // useRef Map is the aggregation source: no re-render on .set/.delete; the actual
  // per-tab UI prop lives in tabProgress (useState Record). The Wails-RPC dispatch
  // is debounced via trayDebounceRef + idempotency-guarded by lastDispatchedQuartileRef.
  const progressRegistry = useRef(new Map<string, IProgressState>())
  const [tabProgress, setTabProgress] = useState<Record<string, number>>({})
  const trayDebounceRef = useRef<ReturnType<typeof setTimeout> | null>(null) // 200ms debounce window
  const lastDispatchedQuartileRef = useRef<number>(-1)

  // NAV-01: every daemon session, from the always-on 3 s poll (desktop only).
  const [sessions, setSessions] = useState<SessionInfo[]>([])
  const activeShared = !!sessions.find((s) => s.id === activeId)?.webEnabled
  const sessionsRef = useRef(sessions)
  sessionsRef.current = sessions
  // Portty 28: the Connections group's list (null until read) and the last refused connect.
  const [connections, setConnections] = useState<ConnectionList | null>(null)
  // edit: the saved connection the banner's Edit… opens.
  const [connectFailure, setConnectFailure] = useState<{ text: string; edit?: string } | null>(null)
  // Phase 29: the question to save of each tab that has one, keyed by tab id.
  const [saveAsks, setSaveAsks] = useState<Record<string, TabSaveAsk>>({})
  const saveAsksRef = useRef(saveAsks)
  saveAsksRef.current = saveAsks
  // Only the newest read of a tab counts.
  const saveReadRef = useRef<Record<string, number>>({})
  // The open New/Edit Connection sheet, and the connection Delete asks about.
  const [sheet, setSheet] = useState<{ initial: Connection; errors?: Record<string, string> } | null>(null)
  const [deleteTarget, setDeleteTarget] = useState<SavedConnection | null>(null)
  const [deleteEdits, setDeleteEdits] = useState<string[]>([]) // what its question says of edits
  // What is saved for that connection, so that the confirm can say what else goes.
  const [deleteSaved, setDeleteSaved] = useState<{ id: string; saved: SavedSignInResult } | null>(null)
  // The sidebar row to focus once a delete closes its dialog; '' is the + button.
  const focusAfterDeleteRef = useRef<string | null>(null)
  // Rows with a connect in flight, so a double-click makes one session.
  const sshConnectingRef = useRef(new Set<string>())
  const sftpOpeningRef = useRef(new Set<string>())
  // Phase 30: the connection of each SFTP tab, by its ID in Go.
  const [sftpStates, setSftpStates] = useState<Record<string, SFTPState>>({})
  // Phase 31: the edits as Go told them last; by tab, an editor's state in a word, and what puts its text on this Mac.
  const [edits, setEdits] = useState<SFTPEdit[]>([])
  const [textApp, setTextApp] = useState('') // the Mac's app for texts of servers
  const [editWords, setEditWords] = useState<Record<string, string>>({})
  const editWordsRef = useRef(editWords)
  editWordsRef.current = editWords
  const editKeepsRef = useRef<Record<string, (save?: boolean) => Promise<boolean>>>({})
  // The editor tab whose close waits for an answer, and how its edit was when that was asked; and the one that closes
  // once the upload is confirmed that Save began, with the time of the last one before it.
  const [editClose, setEditClose] = useState<{ tab: string; word: string; up: boolean; cut: boolean; unsafe: string } | null>(null)
  const editCloseRef = useRef(editClose)
  editCloseRef.current = editClose
  const [closeSaved, setCloseSaved] = useState<{ tab: string; saved: number } | null>(null)
  const editClosingRef = useRef(false) // its text is on its way to this Mac's disk
  const editsRef = useRef(edits)
  // The ones that were there at the start, for its banner; and whether the list of those without an editor is open.
  const [foundEdits, setFoundEdits] = useState<ReadonlySet<string>>(new Set())
  const [showKept, setShowKept] = useState(false)
  // The file of an SFTP tab that has edits, whose opening waits for an answer.
  const [keptAsk, setKeptAsk] = useState<{ id: number; tab: string; name: string; kept: SFTPEdit[]; answer: (action: string) => void } | null>(null)
  const dialogTurnRef = useRef('') // which of an SFTP tab's questions is open
  // By edit, its question once it is answered: on its way to Go, or held back (unsafe says why) since the newest text isn't on this Mac.
  const [editAnswers, setEditAnswers] = useState<Record<string, { question: SFTPEditQuestion; unsafe?: string }>>({})
  // What the pane of an SFTP tab has to say of an edit, and the row that is to be shown.
  const [sftpSays, setSftpSays] = useState<Record<string, { text: string; settings?: boolean }>>({})
  const [sftpRow, setSftpRow] = useState<{ tab: string; edit: string } | undefined>()
  const sftpStatesRef = useRef(sftpStates)
  sftpStatesRef.current = sftpStates
  const [sftpDetails, setSftpDetails] = useState<{ tab: string; row: number; name: string; deleted: number } | null>(null)
  const [sftpAsk, setSftpAsk] = useState<PaneQuestion & { tab: string } | null>(null)
  // The SFTP tab whose close waits for a yes, with its unfinished transfers and its edits.
  const [sftpClose, setSftpClose] = useState<{ id: string; sftp: string; name: string; unfinished: number; edits: CountedEdits } | null>(null)
  const sftpCloseRef = useRef(sftpClose)
  sftpCloseRef.current = sftpClose
  const sftpClosingRef = useRef(new Set<string>()) // tabs whose count is on its way
  const otherDialogRef = useRef(false) // a dialog that isn't an SFTP tab's is open
  // When each session's tab last became active, as a rising number: a row click goes to the highest.
  const lastActiveRef = useRef<Record<string, number>>({})
  const activeSeqRef = useRef(0)
  // Portty 04-05: the Share popover for the active local session, anchored on the toolbar button.
  const [sharePopoverOpen, setSharePopoverOpen] = useState(false)
  const shareButtonRef = useRef<HTMLButtonElement>(null)
  // NAV-02: remote peers for the sidebar peer groups (30 s poll while Tailscale is connected).
  const [remotePeers, setRemotePeers] = useState<RemotePeerSessions[]>([])
  // True after the first successful peer poll; clears the "Looking for other Macs…" line.
  const [remoteLoaded, setRemoteLoaded] = useState(false)

  // Update notification state (lifted to App — Phase 81 D-06; Go's Status since Portty 06-03)
  const [updateStatus, setUpdateStatus] = useState<UpdateStatus | null>(null)
  // The latest version whose banner the user dismissed; a newer version or a download shows it again.
  const [dismissedUpdate, setDismissedUpdate] = useState<string | null>(null)
  // Local network banner dismiss state (session-only, D-04)
  const [updateExiting, setUpdateExiting] = useState(false)

  // Phase 93 WGL-02 / WGL-03: WebGL recovery banner state. One-shot per
  // app session — webglBannerDismissed gates rendering even if the
  // underlying webglContextLost / webglSoftwareDetected event fires
  // multiple times (e.g., user toggles WebGL OFF/ON while context lost).
  const [webglContextLost, setWebglContextLost] = useState(false)
  const [webglSoftwareDetected, setWebglSoftwareDetected] = useState(false)
  const [webglBannerDismissed, setWebglBannerDismissed] = useState(false)

  // Phase 99 PUI-02: one-shot post-save Unicode 11 / Image toggle banners.
  // Each kind appears at most once at any moment; dismissing removes that kind
  // from the set; auto-dismiss fires from the PluginToggleBanner component.
  // Set deduplication via Array.from(new Set(...)) caps the array at 2 entries max.
  type PluginToggleKindLocal = 'unicode11' | 'image'
  const [pluginToggleBanners, setPluginToggleBanners] = useState<PluginToggleKindLocal[]>([])

  const handlePluginToggleSideEffect = useCallback((kinds: PluginToggleKindLocal[]) => {
    setPluginToggleBanners((prev) => Array.from(new Set([...prev, ...kinds])))
  }, [])

  // Quit confirmation modal state (Phase 85)
  const [showQuitModal, setShowQuitModal] = useState(false)
  // DEBT-08: live sessions in an old-version daemon Go kept; 0 means no question, -1 an unknown count.
  const [restartPrompt, setRestartPrompt] = useState(0)
  // Read by the app:quit-requested listener, which subscribes once (one modal at a time, UPGR-05).
  const restartPromptRef = useRef(0)
  restartPromptRef.current = restartPrompt
  // UPGR-03: the open restart question follows a failed session handoff.
  const [restartMoveFailed, setRestartMoveFailed] = useState(false)
  // UPGR-04: version of a daemon too old for this app ('' when compatible).
  const [updateNeeded, setUpdateNeeded] = useState('')
  // NAV-03: Settings is a sheet over the window (menu Settings… ⌘,), never a tab.
  const [showSettings, setShowSettings] = useState(false)
  // Phase 32: the sync with iCloud as Go told it last, and whether Settings was opened for it.
  const [iCloud, setICloud] = useState<ICloudState | null>(null)
  const iCloudReadRef = useRef(0)
  const [settingsForICloud, setSettingsForICloud] = useState(false)
  const [quitSessions, setQuitSessions] = useState<Array<{ id: string; name: string }> | null>([])
  const [quitTransfers, setQuitTransfers] = useState(0)
  const [quitEdits, setQuitEdits] = useState<SFTPEditCounts>()
  // Ref to removeTabState so the session:exit event handler (with [] deps) can call
  // the latest version without a stale closure
  const removeTabStateRef = useRef<((id: string) => void) | undefined>(undefined)
  const closeTabRef = useRef<((id: string) => void) | undefined>(undefined) // the same for Cmd+W
  // The menu:close-tab listener ([] deps) reads the active tab through this ref.
  const activeIdRef = useRef<string | null>(null)
  activeIdRef.current = activeId
  const tabsRef = useRef(tabs)
  tabsRef.current = tabs
  // Phase 11: this viewer's previews, held outside every terminal view so they outlive it.
  const [previewStore] = useState(() => new PreviewStore())
  const previews = useSyncExternalStore(previewStore.subscribe, previewStore.getSnapshot)
  // The preview tab a focused arrival switched to; its pane takes keyboard focus once.
  const [focusPreview, setFocusPreview] = useState<string | null>(null)
  // The session tab whose terminal takes focus once it is shown (closing its active preview).
  const focusTerminalRef = useRef<string | null>(null)
  // UI-SPEC "Accessibility Contract": one polite announcement per arrival.
  const [previewAnnouncement, setPreviewAnnouncement] = useState('')
  // Every session:exit id, so createTab and the init/retryInit restore skip a
  // shell that exited while their RPCs were pending (exits are reported once).
  const exitedIdsRef = useRef(new Set<string>())
  // Bumped on every tailscale:health event; init/retryInit apply their
  // GetTailscaleStatus reply only if no event arrived while it was pending.
  const healthEventSeqRef = useRef(0)

  // THEM-01: follow the system appearance. Palettes are module constants, so
  // the TerminalPanel theme effect only re-runs on a real scheme change.
  // Portty 02-13: the Settings override is desktop only; the web share page
  // always follows the browser.
  const [appearance, setAppearance] = useState<Appearance>('system')
  const terminalTheme = useColorScheme(mode === 'web' ? 'system' : appearance) === 'dark' ? DARK_PALETTE : LIGHT_PALETTE

  // Phase 97 SER-01: TerminalPanel calls this on attach/detach to
  // register/unregister its serialize() closure. Empty deps because
  // setSerializerRegistry is stable.
  const handleRegisterSaver = useCallback(
    (sessionId: string, fn: (() => string) | null) => {
      setSerializerRegistry((prev) => ({ ...prev, [sessionId]: fn }))
    },
    []
  )

  // Phase 98 PRG-02/PRG-03 — fired by every TerminalPanel via the onProgressChange prop.
  // state:1 (set) updates registry+tabProgress; everything else (state:0/2/3/4) clears the entry
  // (v3.2 ships state:1+state:0 in the UI; 2/3/4 deferred to v3.3 per RESEARCH "Cuttable Inside Cuttable").
  const handleProgressChange = useCallback(
    (sessionId: string, state: IProgressState) => {
      if (state.state === 1) {
        progressRegistry.current.set(sessionId, state)
        setTabProgress((prev) => ({ ...prev, [sessionId]: state.value }))
      } else {
        progressRegistry.current.delete(sessionId)
        setTabProgress((prev) => {
          // Strip the key without mutating the previous object.
          // eslint-disable-next-line @typescript-eslint/no-unused-vars
          const { [sessionId]: _drop, ...rest } = prev
          return rest
        })
      }
      // Recompute aggregate quartile + schedule debounced RPC.
      const quartile = aggregateProgress(progressRegistry.current)
      if (trayDebounceRef.current) {
        clearTimeout(trayDebounceRef.current)
      }
      trayDebounceRef.current = setTimeout(() => {
        if (lastDispatchedQuartileRef.current === quartile) return  // idempotent
        lastDispatchedQuartileRef.current = quartile
        void SetTrayProgress(quartile)
      }, 200)
    },
    []
  )

  // Phase 97 SER-01: TabBar calls this when the user picks "Save Terminal As…"
  // from the right-click context menu. Looks up the saver closure for the
  // tab's session, strips ANSI, sanitizes the filename, and invokes the
  // SaveTerminalSession Wails RPC. Shows a banner if no saver is registered
  // (Serialize toggled OFF) — per RESEARCH §"User Constraints / Whether
  // the Save menu item appears when Serialize is toggled OFF": always show
  // the menu item; show toast on click if disabled (discoverability).
  const handleRequestSave = useCallback(
    async (tabId: string) => {
      const tab = tabs.find((t) => t.id === tabId)
      if (!tab || !tab.sessionId) {
        setSaveBanner({ kind: 'info', text: 'Open a terminal session to save its scrollback.' })
        return
      }
      const fn = serializerRegistry[tab.sessionId]
      if (!fn) {
        setSaveBanner({ kind: 'info', text: 'Enable the Serialize plugin in Settings to save sessions.' })
        return
      }
      const plainText = stripAnsi(fn())
      const stamp = new Date().toISOString().replace(/[:T]/g, '-').replace(/\..+/, '')
      const fname = sanitizeFilename(tabLabel(tab, sessions)) + '-' + stamp + '.txt'
      try {
        await SaveTerminalSession('', fname, plainText)
      } catch (err) {
        setSaveBanner({ kind: 'error', text: 'Could not save terminal: ' + String(err) })
      }
    },
    [tabs, sessions, serializerRegistry]
  )

  const dismissLatest = updateStatus?.latest ?? null
  const handleDismissUpdate = useCallback(() => {
    setUpdateExiting(true)
    setTimeout(() => {
      setDismissedUpdate(dismissLatest)
      setUpdateExiting(false)
    }, 200)
  }, [dismissLatest])

  // Go reports the outcome through update:status events; the result is ignored.
  const handleDownloadUpdate = useCallback(() => {
    DownloadUpdate().catch(() => {})
  }, [])

  // Phase 93 WGL-02 / WGL-03: stable callback for TerminalPanel's hot-swap
  // useEffect dep array. useCallback with [] keeps the identity stable so
  // the hot-swap effect doesn't re-run when App re-renders for unrelated
  // reasons.
  const handleWebGLContextLost = useCallback((reason: 'context-loss' | 'software-rasterized') => {
    if (reason === 'software-rasterized') {
      setWebglSoftwareDetected(true)
    } else {
      setWebglContextLost(true)
    }
  }, [])

  // Phase 98 PRG-03 — clear the debounce timer on App unmount so a pending
  // tray-RPC doesn't fire after the React tree is torn down (cosmetic but
  // matches the established cleanup pattern from Phase 94 BannerStack).
  useEffect(() => {
    return () => {
      if (trayDebounceRef.current) {
        clearTimeout(trayDebounceRef.current)
        trayDebounceRef.current = null
      }
    }
  }, [])

  // On mount: hide static HTML splash and initialize.
  useEffect(() => {
    const splashEl = document.getElementById('splash-static')
    if (splashEl) splashEl.style.display = 'none'

    async function init() {
      // Phase 120-06 — skip the entire Wails RPC suite when running in web
      // mode (regular browser under /app/?session=…&cap=…). Wails RPCs are
      // unreachable from a browser; session+cap come from URL params and the
      // session view is auto-opened by a separate effect below that runs
      // AFTER openWebSessionTab is declared. We return early here before
      // any Wails-bound call to avoid the partially-functional shell flagged
      // in 120-VERIFICATION.md Human Verification #2.
      if (mode === 'web') {
        return
      }
      // Check if startup() failed before calling methods that need a.client.
      const startupErr = await GetDaemonError()
      if (startupErr) {
        setDaemonError(startupErr)
        return
      }
      // DEBT-08: startup's daemon:restart-needed may have fired before this subscribed.
      GetDaemonRestartPrompt().then((n) => { if (n) setRestartPrompt(n) }).catch(() => { /* no prompt */ })
      // UPGR-04: likewise for daemon:update-needed (null from a stub means compatible).
      GetDaemonUpdateNeeded().then((v) => { if (v) setUpdateNeeded(v) }).catch(() => { /* compatible */ })
      try {
        const healthSeq = healthEventSeqRef.current
        const [port, allSessions, health] = await Promise.all([
          GetRelayPort(),
          ListSessions(),
          GetTailscaleStatus(),
        ])
        // A shell that exited while no GUI was watching is removed, not restored (TERM-05).
        const sessions = allSessions.filter((s) => s.state !== 'stopped' && !exitedIdsRef.current.has(s.id))
        allSessions.filter((s) => s.state === 'stopped').forEach((s) => {
          KillSession(s.id).catch((err) => console.warn('[App] KillSession of stopped session failed:', err))
        })
        setRelayPort(port)
        if (healthEventSeqRef.current === healthSeq) setTailscaleHealth(health)
        // Seed the sidebar and Share lookup from the restore call, before the first poll tick.
        setSessions(sessions)

        // Portty 02-13 THEM-01: the stored Appearance override (keep 'system' on failure).
        GetAppearance()
          .then((v) => { if (v === 'light' || v === 'dark') setAppearance(v) })
          .catch(() => { /* stay 'system' */ })
        // Quick 261116-ku9 R1: the stored Terminal Font (keep the default on failure).
        GetTerminalFont().then(setTerminalFont).catch(() => { /* keep default */ })

        // Restore existing sessions as tabs (SESS-02 reattachment after window re-show).
        if (sessions.length > 0) {
          const restoredTabs: Tab[] = sessions.map((s) => ({
            id: s.id,
            name: s.name || 'shell',
            sessionId: s.id,
          }))
          setTabs((prev) => [...restoredTabs, ...prev.filter(isSFTP)])
          setActiveId((cur) => (tabsRef.current.some((t) => t.id === cur && isSFTP(t)) ? cur : restoredTabs[0].id))
        }
      } catch (err) {
        console.error('[App] init failed:', err)
        setDaemonError(String(err))
      }
    }
    void init()

    const offHealth = EventsOn('tailscale:health', (h: TailscaleHealth) => {
      healthEventSeqRef.current++
      setTailscaleHealth(h)
    })

    const offDaemonError = EventsOn('daemon:error', (msg: string) => {
      setDaemonError(msg)
    })
    const offRestartNeeded = EventsOn('daemon:restart-needed', (n: number) => setRestartPrompt(n))
    const offUpdateNeeded = EventsOn('daemon:update-needed', (v: string) => setUpdateNeeded(v || ''))

    // Plugin settings (PLUG-03): initial fetch + change subscription. The
    // PluginsSection component does its own fetch on mount; this top-level
    // fetch ensures App-state has the value for the prop drill before any
    // TerminalPanel mounts. Failure leaves pluginConfig at null (toggles in
    // PluginsSection surface the error via its own loadError state).
    GetPluginSettings()
      .then((s) => setPluginConfig(s))
      .catch(() => { /* keep null; PluginsSection surfaces its own error */ })

    const offPlugins = EventsOn('settings:plugins', (s: PluginSettings) => {
      setPluginConfig(s)
    })

    // Closing a tab only detaches (TERM-03), so the tray lists sessions with no
    // tab: focus the open tab or open one. The label comes from tabLabel.
    const cancelTrayFocus = EventsOn('tray:focus-session', (sessionId: string) => {
      if (exitedIdsRef.current.has(sessionId)) return
      setTabs(prev => {
        const tab = prev.find(t => t.sessionId === sessionId)
        setActiveId(tab ? tab.id : sessionId)
        return tab ? prev : [...prev, { id: sessionId, name: 'shell', sessionId }]
      })
    })

    const offExit = EventsOn(
      'session:exit',
      (data: { sessionId: string }) => {
        // TERM-05: any shell exit, at any age and with any exit code, closes
        // its tab. The Go exit watcher has already removed the session from
        // the daemon, so this only updates UI state (no daemon calls).
        exitedIdsRef.current.add(data.sessionId)
        setSessions((prev) => prev.filter((s) => s.id !== data.sessionId))
        removeTabStateRef.current?.(data.sessionId)
      }
    )

    // 05-13: the Go wake/network detector, re-dispatched on window so RelayClient
    // (which also runs in the browser) never imports the Wails runtime.
    const offWake = EventsOn('system:wake', (reason: string) => {
      window.dispatchEvent(new CustomEvent('portty:wake', { detail: reason }))
    })

    // The native window occlusion (covered or uncovered): a covered window still reads visible to the
    // web view, so the Desktop tab hears it as a window event (21-08, T-21-26).
    const offOcclusion = EventsOn('window:occluded', (hidden: boolean) => {
      window.dispatchEvent(new CustomEvent('portty:window-hidden', { detail: hidden === true }))
    })

    // Native menu: File > New Session (Cmd+T).
    const offMenuNewSession = EventsOn('menu:new-session', () => setShowNewSessionModal(true))
    // Native menu: File > Close Tab (Cmd+W). Detach only; with no tab open it does nothing.
    const offMenuCloseTab = EventsOn('menu:close-tab', () => {
      const id = activeIdRef.current
      if (id !== null) closeTabRef.current?.(id)
    })
    // Native menu: Settings… (Cmd+,).
    const offMenuSettings = EventsOn('menu:settings', () => setShowSettings(true))
    // Native menu: View > Hide/Show Sidebar (Ctrl+Cmd+S). Functional update: no stale closure.
    const offMenuToggleSidebar = EventsOn('menu:toggle-sidebar', () => setSidebarHidden((h) => !h))

    // Subscribe to quit-requested event from Go backend (Phase 85)
    const offQuit = EventsOn('app:quit-requested', () => {
      // One modal at a time (UPGR-05): Cmd-Q under the restart dialog answers Not Now, then shows Quit.
      if (restartPromptRef.current !== 0) {
        restartPromptRef.current = 0
        setRestartPrompt(0)
        void AnswerDaemonRestart(false)
      }
      setShowQuitModal(prev => {
        if (prev) return prev  // Ignore if modal already showing (double-fire guard)
        // V-05b: a hung daemon must not hold the dialog; after 2 s it opens with an unknown (null) count.
        // WR-04: the checked binding rejects on a failed read; the plain one resolves [] ("No active sessions.").
        void Promise.all([
          within(2000, ListSessionsChecked().then((all) => all
            .filter((s: SessionInfo) => s.state !== 'stopped')
            .map((s: SessionInfo) => ({ id: s.id, name: s.name || 'shell' }))), null),
          within(2000, UnfinishedSFTPTransfers(''), 0),
          countEdits('', ''),
        ]).then(([sessions, transfers, edits]) => {
          setQuitSessions(sessions)
          setQuitTransfers(transfers)
          setQuitEdits(edits)
          setShowQuitModal(true)
        })
        return prev
      })
    })

    return () => {
      offHealth()
      offDaemonError()
      offRestartNeeded()
      offUpdateNeeded()
      offPlugins()
      cancelTrayFocus()
      offExit()
      offQuit()
      offMenuNewSession()
      offMenuCloseTab()
      offMenuSettings()
      offMenuToggleSidebar()
      offWake()
      offOcclusion()
    }
  }, [])

  // UPGR-03: whenever the restart dialog opens, read whether a session handoff failed first.
  const restartOpen = restartPrompt !== 0
  useEffect(() => {
    if (!restartOpen) { setRestartMoveFailed(false); return }
    let live = true
    GetDaemonRestartMoveFailed().then((v) => { if (live) setRestartMoveFailed(v === true) }).catch(() => { /* plain copy */ })
    return () => { live = false }
  }, [restartOpen])

  // Quick 261116-ku9 R2: spawn the PTY at the grid the new tab's xterm will
  // fit to, so zsh's first prompt (PROMPT_SP) is padded for the same width.
  const measureGrid = useCallback(() => {
    const container = document.querySelector('.terminal-container') as HTMLElement | null
    const grid = container ? measureInitialGrid(container, terminalFontStack, terminalFont.size) : null
    if (!grid) console.warn('[App] measureInitialGrid: no layout; the daemon spawns at 80×24')
    return grid
  }, [terminalFontStack, terminalFont.size])

  // Adds a just-created session's tab and lists it at once; createTab and the SSH connect share it.
  const addSessionTab = useCallback((sessionId: string, name: string, grid: { cols: number; rows: number } | null, fields: Partial<SessionInfo>) => {
    if (exitedIdsRef.current.has(sessionId)) return
    if (grid) spawnGridRef.current[sessionId] = grid
    const tab: Tab = {
      id: sessionId,
      name,
      sessionId,
    }
    setTabs((prev) => [...prev, tab])
    setActiveId(sessionId)

    // CR-01 fix: seed sessions synchronously so the sidebar row and the
    // toolbar Share button work for a just-created session before
    // the next 3 s poll; that poll reconciles the fields we guess here.
    setSessions((prev) => [
      // The poll may have listed it already; two rows with one id confuse React.
      ...prev.filter((s) => s.id !== sessionId),
      {
        id: sessionId,
        name,
        state: 'running',
        status: 'running',
        createdAt: new Date().toISOString(),
        hostname: '',
        webEnabled: false,
        viewerCount: 0,
        workDir: '',
        ...fields,
      } as SessionInfo,
    ])
  }, [])

  const createTab = useCallback(async (workDir: string) => {
    const defaultName = `shell ${tabCounter}`
    setTabCounter((n) => n + 1)

    const grid = measureGrid()

    try {
      const sessionId = await CreateSession(defaultName, workDir, grid?.cols ?? 0, grid?.rows ?? 0)
      addSessionTab(sessionId, defaultName, grid, { workDir })

      // SEC-01 / D-06: new sessions start with web-sharing OFF. The user must
      // explicitly toggle web on to share. The daemon enforces this at the
      // handleCreateSession layer (TestHandleCreateSession_NoAutoEnable); the
      // previous auto-seed here created a UI-daemon state mismatch that made
      // the removed Sessions page show bogus "WEB ON" state with broken URLs.
    } catch (err) {
      console.error('[App] CreateSession failed:', err)
      throw err // the New Session dialog stays open and shows it
    }
  }, [tabCounter, measureGrid, addSessionTab])

  // UI-only removal of a session's tab state. session:exit calls it directly
  // (the daemon already removed the session); closeTab is nothing more.
  const removeTabState = useCallback((id: string) => {
    setSaveAsks((prev) => without(prev, id))
    // DEBT-04: every tab removal (close button, Cmd+W, End Session, session:exit)
    // comes through here, so a peer tab's snapshot dies with its tab. Read from
    // the ref: the setTabs updater may run twice and must stay side-effect free.
    const tab = tabsRef.current.find((t) => t.id === id)
    const host = tab?.type === 'web-session' && tab.peerHost ? peerSnapshotHost(tab) : undefined
    if (tab && host) dropPeerSnapshot(host, tab.sessionId)
    // Phase 11: closing a preview releases its URL; closing the active one returns to its session's tab.
    const owner = (tab?.type === 'preview' || tab?.edit) && tabsRef.current.some((t) => t.id === tab.ownerTabId) ? tab.ownerTabId : undefined
    if (tab?.type === 'preview') previewStore.close(id)
    setTabs((prev) => {
      // Right neighbour, else left, else the empty state (TERM-03).
      setActiveId((cur) => nextActiveTabId(prev, id, cur))
      return prev.filter((t) => t.id !== id)
    })
    if (owner && activeIdRef.current === id) {
      focusTerminalRef.current = owner
      setActiveId(owner)
    }
    // Clean up font size for the closed session.
    setFontSizes((prev) => { const n = { ...prev }; delete n[id]; return n })
    delete spawnGridRef.current[id]
  }, [previewStore])
  // Keep the ref in sync so the session:exit event handler ([] deps) always calls the latest version
  removeTabStateRef.current = removeTabState

  // Phase 31: puts an editor's newest text on this Mac's disk, and says why it isn't there, '' when it is. With the count after it
  // no question waits longer than two seconds.
  const keepText = useCallback(async (tab: Tab): Promise<string> => {
    const kept = await within<boolean | null>(1500, Promise.resolve(editKeepsRef.current[tab.id]?.() ?? true), null)
    return kept ? '' : kept === null ? 'it took too long' : editsRef.current.find((e) => e.id === tab.edit!.first.id)?.unsafe || 'Portty made a mistake'
  }, [])
  /** The same for some editors at once: by edit, why those aren't kept that couldn't be. */
  const keepTexts = useCallback(async (which: (tab: Tab) => boolean): Promise<Record<string, string>> => {
    const editors = tabsRef.current.filter((t) => t.edit && which(t))
    const why = await Promise.all(editors.map(keepText))
    return Object.fromEntries(editors.flatMap((t, i) => (why[i] ? [[t.edit!.first.id, why[i]]] : [])))
  }, [keepText])
  /** What goes with an SFTP tab, a connection or, with neither, the app, once every editor's newest text is kept. unkept: those that couldn't be. */
  const countEdits = useCallback(async (sftp: string, conn: string): Promise<CountedEdits> => {
    const unkept = await keepTexts(({ edit }) => (!sftp || edit!.first.tab === sftp) && (!conn || edit!.first.conn === conn))
    const lost = Object.values(unkept)
    const counts = await within<SFTPEditCounts | null>(500, SFTPEditCounts(sftp, conn, unkept), null)
    if (counts) return { ...counts, unkept }
    // Go hangs: what the page knows has to do.
    const all = editsRef.current.filter((e) => e.state !== 'opening' && (!sftp || e.tab === sftp) && (!conn || e.conn === conn))
    const inApps = all.filter((e) => e.app && e.tab)
    return {
      unsent: fileCount(all.filter((e) => e.state !== 'open' && !(e.id in unkept))), unsafe: lost.length, reason: lost[0] ?? '', writing: [], cut: [],
      inApps: fileCount(inApps), app: inApps.every((e) => e.app === inApps[0].app) ? inApps[0]?.app ?? '' : '', unkept,
    }
  }, [keepTexts])

  const dropEditor = useCallback((tab: Tab, kept: boolean) => {
    removeTabState(tab.id)
    setEditWords((prev) => without(prev, tab.id))
    void CloseSFTPEdit(tab.edit!.first.id, kept)
  }, [removeTabState])
  // An editor closes once its newest text is on this Mac; Go keeps it when the server hasn't got it. When it can't be kept, the
  // tab stays and says so.
  const closeEditor = useCallback(async (tab: Tab) => {
    if (await keepText(tab)) { setActiveId(tab.id); return false }
    dropEditor(tab, true)
    return true
  }, [keepText, dropEditor])

  // How an edit is: the editor's word for it, whether it could be uploaded, and what is left on the server.
  const editNow = (tab: Tab) => {
    const e = editsRef.current.find((e) => e.id === tab.edit!.first.id) ?? tab.edit!.first
    return { word: editWordsRef.current[tab.id] ?? '', up: sftpStatesRef.current[e.tab]?.link === 'up', cut: e.cut }
  }
  // The user closes an editor by itself. With changes it asks, once its newest text is on this Mac, or can't be.
  const askToClose = async (tab: Tab) => {
    if (editClosingRef.current || editClose || sftpCloseRef.current) return // its SFTP tab's question is about it too
    editClosingRef.current = true
    try {
      const unsafe = await keepText(tab)
      const now = { ...editNow(tab), unsafe }
      if (!now.word && !unsafe) { await closeEditor(tab); return }
      if (otherDialogRef.current || sftpCloseRef.current) return
      setCloseSaved(null)
      setEditClose({ tab: tab.id, ...now })
      setActiveId(tab.id)
    } finally { editClosingRef.current = false }
  }
  const askToCloseRef = useRef(askToClose)
  askToCloseRef.current = askToClose
  const answerClose = async (tab: Tab, action: string) => {
    const asked = editClose!
    if (action === 'discard') {
      const unsafe = asked.unsafe && await keepText(tab) // there may be room by now
      if (editCloseRef.current !== asked) return // cancelled meanwhile
      const now = { ...editNow(tab), unsafe }
      if (now.unsafe !== asked.unsafe || !unsafe && now.word !== asked.word || now.cut !== asked.cut) { // that isn't what the question was about
        setEditClose({ tab: tab.id, ...now })
        return
      }
      dropEditor(tab, false)
    }
    setEditClose(null)
    if (action === 'keep' && !(await closeEditor(tab))) void askToCloseRef.current(tab)
    if (action !== 'save') return
    setCloseSaved({ tab: tab.id, saved: editsRef.current.find((e) => e.id === tab.edit!.first.id)?.saved ?? 0 })
    if (!(await editKeepsRef.current[tab.id]?.(true))) setCloseSaved(null)
  }
  // An upload ends while its tab waits for that, or for an answer.
  useEffect(() => {
    const id = editClose?.tab ?? closeSaved?.tab
    if (!id) return
    const tab = tabsRef.current.find((t) => t.id === id)
    if (tab && editClose?.unsafe) return // no upload has that text
    const word = editWords[id] ?? ''
    if (tab && word) {
      const e = edits.find((e) => e.id === tab.edit!.first.id)
      const typedOn = e?.state === 'edited' && e.saved !== closeSaved?.saved // by Go: the editor's word can be of just before
      if (editClose || (word === 'uploading' || word === 'edited') && !typedOn) return
    } else if (tab) void closeEditor(tab)
    setEditClose(null)
    setCloseSaved(null)
  }, [editClose, closeSaved, editWords, edits, tabs, closeEditor])

  // Takes an SFTP tab that Go closes off the page.
  const removeSFTPTab = useCallback((id: string, sftp: string) => {
    removeTabState(id)
    setSftpStates((prev) => without(prev, sftp))
    setSftpDetails((prev) => (prev?.tab === sftp ? null : prev))
    setSftpAsk((prev) => (prev?.tab === sftp ? null : prev))
    setKeptAsk((prev) => (prev?.tab === id ? null : prev))
    setSftpClose((prev) => (prev?.id === id ? null : prev))
  }, [removeTabState])

  // The editors of an SFTP tab go before it. Not when a text can't be kept and the user wasn't told: then none does.
  const closeEditors = useCallback(async (id: string, told: Record<string, string>) => {
    const mine = (t: Tab) => t.ownerTabId === id
    if (Object.keys(await keepTexts(mine)).some((edit) => !(edit in told))) return false
    for (const t of tabsRef.current) if (t.edit && mine(t)) dropEditor(t, true)
    return true
  }, [keepTexts, dropEditor])
  // Closes an SFTP tab, or asks first: with unfinished transfers, and with edits that aren't on the server.
  const leaveSFTP = useCallback(async (id: string, sftp: string, name: string): Promise<void> => {
    const [unfinished, edits] = await Promise.all([
      within(2000, UnfinishedSFTPTransfers(sftp), sftpStatesRef.current[sftp]?.transfers.unfinished ?? 0),
      countEdits(sftp, ''),
    ])
    if (unfinished > 0 || hasEdits(edits)) {
      if (!otherDialogRef.current) setSftpClose({ id, sftp, name, unfinished, edits })
      return
    }
    if (!(await closeEditors(id, {}))) return leaveSFTP(id, sftp, name) // typed just now
    removeSFTPTab(id, sftp)
    void CloseSFTPTab(sftp)
  }, [countEdits, closeEditors, removeSFTPTab])
  // Closing a tab only detaches (TERM-03): no session RPC, the shell keeps
  // running in the daemon and stays in the sidebar. An SFTP tab ends with it.
  const closeTab = useCallback((id: string) => {
    const tab = tabsRef.current.find((t) => t.id === id)
    if (tab?.edit) { void askToCloseRef.current(tab); return }
    if (!tab?.sftp) { removeTabState(id); return }
    const sftp = tab.sftp.id
    if (sftpClosingRef.current.has(id) || sftpCloseRef.current) return
    sftpClosingRef.current.add(id)
    void leaveSFTP(id, sftp, tab.name).finally(() => sftpClosingRef.current.delete(id))
  }, [removeTabState, leaveSFTP])
  closeTabRef.current = closeTab

  // Phase 11: a session view's preview events. A new preview opens its tab beside the session's tab.
  // from: the tab the user opened it in, when that isn't its owner.
  const handlePreview = useCallback((ownerTabId: string, ev: PreviewEvent, from = ownerTabId) => {
    const r = previewStore.handle(ownerTabId, ev)
    if (!r || ev.type !== 'start') return
    // A refresh keeps its tab (insertPreviewTab skips an id already open).
    const o = tabsRef.current.find((t) => t.id === ownerTabId)
    const tab: Tab = {
      id: r.tabId, name: ev.name, sessionId: r.tabId, type: 'preview', ownerTabId, previewKind: ev.kind,
      owner: o && { name: o.name, type: o.type, peerHost: o.peerHost },
    }
    setTabs((prev) => insertPreviewTab(prev, tab))
    setPreviewAnnouncement(`Preview opened: ${ev.name}`)
    // Locked (CONTEXT "Preview tab focus"): only the viewer that typed last switches, and only
    // while it shows this session's tab or one of its previews. Everything else is a background tab.
    const cur = activeIdRef.current
    const curOwner = tabsRef.current.find((t) => t.id === cur)?.ownerTabId
    if (ev.focus && cur !== null && (cur === from || curOwner === from)) {
      setActiveId(r.tabId)
      setFocusPreview(r.tabId)
    }
  }, [previewStore])

  // Phase 31: a text of a server, in an editor tab beside the SFTP tab that has the edit. One that is open comes to the front.
  // behind: another file was asked for meanwhile, so it leaves that tab in front.
  const showEditor = useCallback((from: string, first: SFTPEdit, text: string, copy?: string, behind = false) => {
    const id = `__edit__${first.id}`
    const ownerTabId = tabsRef.current.find((t) => t.sftp?.id === first.tab)?.id ?? from
    // Go keeps nothing of a file that is open for reading only, so it comes anew each time and takes the place of its tab.
    const old = (t: Tab) => !!t.edit?.first.readOnly && t.edit.first.key === first.key
    setTabs((prev) => insertPreviewTab(prev.filter((t) => !old(t)), { id, name: first.name, sessionId: id, type: 'editor', ownerTabId, edit: { first, text, copy } }))
    const front = activeIdRef.current
    if ((behind || front !== from) && !tabsRef.current.some((t) => t.id === front && old(t))) return
    focusTerminalRef.current = id
    setActiveId(id)
  }, [])

  // Phase 31: answers the question about an upload of an edit, in its editor's tab or, without one, in its server's. After Get
  // Server's Version another edit has the place of this one: a new editor, so there is nothing to undo.
  const answerEdit = useCallback(async (tab: Tab, edit: string, question: SFTPEditQuestion, action: string) => {
    if (action === 'cancel') { void AnswerSFTPEdit(edit, question.id, action); return }
    const now = (a: { question: SFTPEditQuestion; unsafe?: string }) => setEditAnswers((prev) => ({ ...prev, [edit]: a }))
    now({ question })
    try {
      const keep = editKeepsRef.current[tab.id]
      if (action === 'server' && keep && !(await keep())) {
        now({ question, unsafe: editsRef.current.find((e) => e.id === edit)?.unsafe || 'Portty made a mistake' })
        return
      }
      const r = await AnswerSFTPEdit(edit, question.id, action)
      const next = r?.edit
      const say = (text: string, settings?: boolean) => { if (tab.sftp) setSftpSays((prev) => ({ ...prev, [tab.sftp!.id]: { text, settings } })) }
      if (r?.problem.code) {
        const { app, problem, copy } = r
        say(fileProblem({ ...problem, size: 0, app }, problem.name) + (copy ? ` Your version is also in Downloads, as “${copy}”.` : ''), TO_SETTINGS.includes(problem.code))
      } else if (next?.app) {
        say(`Your version is in Downloads as “${r.copy}”. The server's version is now open in ${next.app}. Close the older window: saves there no longer reach the server.`)
      } else if (next && !tabsRef.current.some((t) => t.id === tab.id)) void CloseSFTPEdit(next.id, true) // closed meanwhile
      else if (next && !tab.edit) showEditor(tab.id, next, r.text, r.copy)
      else if (next) {
        const id = `__edit__${next.id}`
        setTabs((prev) => prev.map((t) => (t.id === tab.id ? { ...t, id, sessionId: id, edit: { first: next, text: r.text, copy: r.copy } } : t)))
        setActiveId((cur) => (cur === tab.id ? id : cur))
        setEditWords((prev) => without(prev, tab.id))
      }
    } catch (err) {
      console.error('[App] an answer got lost:', err)
    }
    setEditAnswers((prev) => without(prev, edit))
  }, [showEditor])

  // Phase 31: a file of a server, as a preview beside its SFTP tab, or as text to edit. Only this window gets it: it takes no
  // way that a share or another Mac is on. A newer opening of the same tab ends an older one.
  const fileOpeningRef = useRef({ last: 0, of: {} as Record<string, number> })
  // Whether the user goes on with the one edit that a file has. All of them can be shown instead.
  const askKept = useCallback(async (tab: string, id: number, name: string, kept: SFTPEdit[]): Promise<boolean> => {
    const action = await new Promise<string>((answer) => setKeptAsk((prev) => {
      prev?.answer('cancel')
      return { id, tab, name, kept, answer }
    }))
    if (action === 'show') setShowKept(true)
    return action === 'open'
  }, [])
  const openSFTPFile = useCallback(async (ownerTabId: string, sftp: string, folder: number, item: number, how: OpenHow): Promise<SFTPFileProblem | null> => {
    if (how === 'app') { // its edit is a row, and Go tells of that; a newer opening doesn't end it
      await keepTexts(() => true) // Go closes an editor of this file when it has no changes
      let r = await OpenSFTPFile(sftp, folder, item, how)
      if (r.kept) {
        const { name, kept } = r
        if (!(await askKept(ownerTabId, ++fileOpeningRef.current.last, name, kept))) return null
        await keepTexts(() => true)
        r = await OpenKeptSFTPEdit(sftp, kept[0].id)
        r.problem.name ||= name
      }
      const { problem, size, app, other, closed } = r
      const editor = closed && tabsRef.current.find((t) => t.edit?.first.id === closed)
      if (editor && !(await keepText(editor))) { // else it has the only copy of what was typed right now, and says so
        removeTabState(editor.id)
        setEditWords((prev) => without(prev, editor.id))
      }
      return problem.code ? { ...problem, size, app, other } : null
    }
    const o = fileOpeningRef.current
    const id = o.of[ownerTabId] = ++o.last
    const r = await OpenSFTPFile(sftp, folder, item, how)
    if (!tabsRef.current.some((t) => t.id === ownerTabId)) return null
    const late = o.of[ownerTabId] !== id
    if (late && (!r.edit || r.edit.readOnly)) return null // else Go has it open, and would show this text the next time
    if (r.problem.code) return { ...r.problem, size: r.size, other: r.other }
    if (r.kind === 'text' && r.edit) { showEditor(ownerTabId, r.edit, r.text, undefined, late); return null }
    if (r.kept) {
      if (!(await askKept(ownerTabId, id, r.name, r.kept))) return null
      const mine = await OpenKeptSFTPEdit(sftp, r.kept[0].id)
      if (!mine.edit) return { ...mine.problem, name: r.name, size: 0 }
      if (tabsRef.current.some((t) => t.id === ownerTabId)) showEditor(ownerTabId, mine.edit, mine.text)
      else void CloseSFTPEdit(mine.edit.id, true) // closed meanwhile
      return null
    }
    // The type is the page's own, as for a terminal's preview.
    // Without SVG: one from a server can stop the whole window (31-RESULTS.md, fact image-bomb).
    const known = PREVIEW_MIMES.find(([mime, kind]) => mime === r.mime && kind !== 'svg')
    if (!known || r.data === null) return { code: 'not_viewable', reason: '', name: r.name, size: r.size }
    const [mime, kind] = known
    const text = atob(r.data)
    const bytes = new Uint8Array(text.length)
    for (let i = 0; i < text.length; i++) bytes[i] = text.charCodeAt(i)
    // The file can have a preview already, from another tab of the same server too, and under a link's name.
    const old = previewStore.getSnapshot().find((e) => ofServer(e) && e.key === r.key)
    const owner = old?.ownerTabId ?? ownerTabId
    handlePreview(owner, { type: 'start', id, name: r.name, kind, mime, size: bytes.length, key: r.key, focus: activeIdRef.current === ownerTabId }, ownerTabId)
    handlePreview(owner, { type: 'complete', id, blob: new Blob([bytes], { type: mime }) })
    if (old) setTabs((prev) => prev.map((t) => (t.id === old.tabId ? { ...t, name: r.name, previewKind: kind } : t)))
    return null
  }, [handlePreview, previewStore, showEditor, keepText, keepTexts, removeTabState, askKept])

  useEffect(() => { previewStore.setActive(activeId) }, [previewStore, activeId])
  useEffect(() => { if (activeId !== null) lastActiveRef.current[activeId] = ++activeSeqRef.current }, [activeId])
  useEffect(() => () => previewStore.closeAll(), [previewStore])
  useEffect(() => {
    setFocusPreview((f) => (f === activeId ? f : null))
    if (activeId !== null && focusTerminalRef.current === activeId) {
      focusTerminalRef.current = null
      focusTerminal(activeId)
    }
  }, [activeId])

  // Entries the store dropped (the 10-tab and 100 MiB limits) take their tabs with them.
  useEffect(() => {
    setTabs((prev) => {
      const next = prev.filter((t) => t.type !== 'preview' || previews.some((e) => e.tabId === t.id))
      return next.length === prev.length ? prev : next
    })
  }, [previews])

  // End Session… after its confirm (TERM-03). The daemon's kill path drops
  // the session's share and disconnects its viewers (Portty 04-02). Errors
  // reach the confirm dialog. The exit watcher and the poll agree with the
  // instant removal below.
  const endSession = useCallback(async (id: string) => {
    await KillSession(id)
    exitedIdsRef.current.add(id) // an in-flight poll must not bring it back
    removeTabState(id)
    setSessions((prev) => prev.filter((s) => s.id !== id))
  }, [removeTabState])

  // Rename from the tab or the sidebar row. Tab labels derive from sessions
  // (tabLabel), so the optimistic rename shows in both places at once; a
  // failed RPC puts the old name back in both (RESEARCH Pitfall 6).
  const renameSession = useCallback(async (id: string, name: string) => {
    const previous = sessions.find((s) => s.id === id)?.name ?? ''
    setSessions((prev) => renameInList(prev, id, name))
    try {
      await RenameSession(id, name)
    } catch (err) {
      console.warn('[App] RenameSession failed:', err)
      setSessions((prev) => renameInList(prev, id, previous))
    }
  }, [sessions])

  // Share state lives on the session list; the Share popover reports a toggle
  // here so the toolbar and sidebar show it before the next poll.
  const setSessionWebEnabled = useCallback((id: string, enabled: boolean) => {
    setSessions((prev) => prev.map((s) => (s.id === id ? { ...s, webEnabled: enabled } : s)))
  }, [])
  const closeSharePopover = useCallback(() => setSharePopoverOpen(false), [])

  // Portty 04-05: the sidebar menu's Share / Stop Sharing, on the same binding as
  // the popover. Success shows only through the row icon and the toolbar; a
  // failure shows one warning banner (copy picked by code, detail from the local binding).
  const toggleShareFromMenu = useCallback(async (id: string, shared: boolean) => {
    const name = sessions.find((s) => s.id === id)?.name || 'shell'
    let r: { shared: boolean; errorCode: string; errorDetail: string }
    try {
      r = await SetSessionShared(id, shared)
    } catch (err) {
      r = { shared: !shared, errorCode: shared ? 'start_failed' : 'stop_failed', errorDetail: String(err) }
    }
    if (r.errorCode) {
      setShareFailure({ sessionId: id, text: shared ? menuShareError(name, r.errorDetail) : menuStopError(name, r.errorDetail) })
      return
    }
    setSessionWebEnabled(id, r.shared)
    setShareFailure((f) => (f?.sessionId === id ? null : f))
  }, [sessions, setSessionWebEnabled])

  // UI-SPEC "Open, close and focus": a tab switch (local or peer), ending the
  // session and opening Settings close the popover. Esc, an outside click and
  // the window losing key status are handled inside SharePopover.
  useEffect(() => { setSharePopoverOpen(false) }, [activeId])
  useEffect(() => { if (showSettings) setSharePopoverOpen(false) }, [showSettings])

  const handleFontSizeChange = useCallback((sessionId: string, delta: number) => {
    setFontSizes((prev) => {
      const current = prev[sessionId] ?? terminalFont.size
      const next = Math.max(6, Math.min(32, current + delta))
      return { ...prev, [sessionId]: next }
    })
  }, [terminalFont.size])

  // NAV-01: always-on session poll, so the sidebar lists every daemon session
  // (including ones created from the CLI) and the open Share popover stays live.
  useEffect(() => {
    if (mode === 'web') return // Phase 120-06: no Wails RPC in browser mode.
    let cancelled = false
    async function refresh() {
      try {
        const list = await ListSessions()
        // A poll in flight across session:exit or End Session may still list it.
        if (!cancelled) setSessions(list.filter((s) => !exitedIdsRef.current.has(s.id)))
        // 05-16 (R6): a respawned daemon listens on a new relay port, and new
        // local tabs dial it. init owns the first set (no empty-state flash).
        const port = await GetRelayPort()
        if (!cancelled) setRelayPort((prev) => (prev !== null && port > 0 ? port : prev))
      } catch {
        // Keep the last list until the next tick succeeds.
      }
    }
    void refresh()
    const interval = setInterval(() => void refresh(), 3000)
    return () => { cancelled = true; clearInterval(interval) }
  }, [])

  // NAV-02: poll remote peers whenever the desktop app is open and Tailscale is
  // connected; not gated on any tab. Errors keep the last list. 05-13: every 5 s
  // while visible (a new share shows up fast), 30 s while hidden, at once on
  // focus, visibility and wake. Each poll is a fan-out to every peer, so never two at once.
  useEffect(() => {
    if (mode === 'web') return // Phase 120-06: no Wails RPC in browser mode.
    // NET-01: while Tailscale is off, list no peers; tailscaleOff is a dep so
    // polling resumes (and "Looking for other Macs…" shows again) on reconnect.
    if (tailscaleOff) {
      setRemotePeers([])
      setRemoteLoaded(false)
      return
    }
    let cancelled = false
    let inFlight = false
    let lastAt = 0
    async function refresh() {
      if (inFlight) return
      inFlight = true
      lastAt = Date.now()
      try {
        const peers = await GetRemoteSessionsWithMeta()
        if (!cancelled) {
          setRemotePeers(peers ?? [])
          setRemoteLoaded(true)
          // A peer that answered and stopped announcing its desktop takes its muted line with it. A peer that
          // did not answer (one failed probe) says nothing: the Mac only sends its state on change.
          setDesktopStates((prev) => {
            const keep = Object.entries(prev).filter(([host]) => !(peers ?? []).some((p) => desktopConnectHost(p) === host && p.reachable && p.desktop !== true))
            return keep.length === Object.keys(prev).length ? prev : Object.fromEntries(keep)
          })
        }
      } catch {
        // Absorbed: the sidebar keeps its last state until the next poll succeeds.
      } finally {
        inFlight = false
      }
    }
    const visible = () => document.visibilityState === 'visible'
    const now = () => void refresh()
    const onVisibility = () => { if (visible()) now() }
    void refresh()
    const interval = setInterval(() => {
      if (visible() || Date.now() - lastAt >= 30_000) now()
    }, 5_000)
    window.addEventListener('focus', now)
    document.addEventListener('visibilitychange', onVisibility)
    window.addEventListener('portty:wake', now)
    return () => {
      cancelled = true
      clearInterval(interval)
      window.removeEventListener('focus', now)
      document.removeEventListener('visibilitychange', onVisibility)
      window.removeEventListener('portty:wake', now)
    }
  }, [tailscaleOff])

  // NET-01: recheck Tailscale when the window gains focus or becomes visible
  // (launch and the 10 s poller cover the other triggers). Desktop only.
  useEffect(() => {
    if (mode === 'web') return
    // The check emits tailscale:health on change; the response is not applied,
    // so a late reply cannot overwrite a newer event.
    const recheck = () => {
      GetTailscaleStatus().catch(() => { /* keep the last value */ })
    }
    const onVisibility = () => {
      if (document.visibilityState === 'visible') recheck()
    }
    window.addEventListener('focus', recheck)
    document.addEventListener('visibilitychange', onVisibility)
    return () => {
      window.removeEventListener('focus', recheck)
      document.removeEventListener('visibilitychange', onVisibility)
    }
  }, [mode])

  // UI-SPEC: while the window is not key, the selected sidebar row dims
  // (html.is-inactive in style.css). Desktop only.
  useEffect(() => {
    if (mode === 'web') return
    const root = document.documentElement
    const onBlur = () => root.classList.add('is-inactive')
    const onFocus = () => root.classList.remove('is-inactive')
    window.addEventListener('blur', onBlur)
    window.addEventListener('focus', onFocus)
    return () => {
      window.removeEventListener('blur', onBlur)
      window.removeEventListener('focus', onFocus)
    }
  }, [mode])

  // update:status subscription, lifted to App (Phase 81 D-06; Portty 06-03)
  useEffect(() => {
    if (mode === 'web') return // Phase 120-06: the updater is Wails-only.
    const apply = (s: UpdateStatus | null) => {
      if (!s || s.state === 'checking') return // the daily re-check never flickers the banner
      if (s.state === 'downloading' || s.state === 'installing' || s.state === 'relaunching') setDismissedUpdate(null) // a started download or install brings the banner back
      setUpdateStatus(s)
    }
    // The snapshot's reply can land after a newer event; once an event has arrived, drop it.
    let gotEvent = false
    const offUpdate = EventsOn('update:status', (s: UpdateStatus | null) => { gotEvent = true; apply(s) })
    GetUpdateStatus().then((s) => { if (!gotEvent) apply(s) }).catch(() => {})
    // The notification click asks for the banner again; showUpdateBanner still needs an available-like state.
    const offShow = EventsOn('update:show', () => setDismissedUpdate(null))
    return () => { offUpdate(); offShow() }
  }, [])

  const showUpdateBanner =
    updateStatus !== null &&
    ['available', 'downloading', 'verifying', 'installing', 'relaunching', 'revealed'].includes(updateStatus.state) &&
    updateStatus.latest !== dismissedUpdate

  // Phase 155-03 — open (or focus) the WebShareSessionView tab for a web-share
  // session.
  //
  // Phase 168-03 (FIX-03) — extended to (sessionId, baseURL?, capToken?). The
  // app's own web-share bootstrap tab (mode==='web') still omits baseURL/
  // capToken and is resolved from the mount-stable webParams at render time
  // (unchanged behavior). Remote-peer tabs (opened via the remote-open action)
  // pass a baseURL + capToken that are carried PER-TAB on the Tab object, so
  // two different remote sessions never share params (RESEARCH Pitfall 3).
  // Portty 02-04: name is the tab label; peer tabs pass '<host> › <session>'.
  // Portty 04-06: peer tabs also pass peerHost and connectFailed; reopening an
  // existing tab with peer fields (a retry) replaces them.
  // INPT-04: one view per host plus session (find-or-focus); the bootstrap tab has no host.
  const openWebSessionTab = useCallback((sessionId: string, baseURL?: string, capToken?: string, name = 'Session', peer?: { peerHost: string; connectHost?: string; connectFailed?: boolean }) => {
    const tabId = webSessionTabId(sessionId, peer ? peerSnapshotHost(peer) : undefined)
    const newTab: Tab = {
      id: tabId,
      name,
      sessionId,
      type: 'web-session',
      baseURL,
      capToken,
      ...peer,
    }
    // Portty 05-09: decide add-or-update on the latest state, never a stale
    // snapshot; two appends of one id made duplicate tabs.
    setTabs((prev) => {
      if (!prev.some((t) => t.id === tabId)) return [...prev, newTab]
      return peer ? prev.map((t) => (t.id === tabId ? { ...newTab, name: t.name } : t)) : prev
    })
    setActiveId(tabId)
  }, [])

  // Phase 131 UAT follow-up — re-attach to an already-running session.
  // Opens (or focuses) a terminal tab for an existing session id. Mirrors the
  // startup-restore path (SESS-02): a terminal tab is { id: sessionId, name,
  // sessionId } with no `type`, and the Terminal component attaches to the
  // live PTY by sessionId. Wired to both the Hub cards and the Sessions panel so
  // a session created in another window (or whose tab was closed) can be reopened.
  // NOTE: the Hub surfaces this via an explicit "Open" button rather than a
  // whole-card click — card-click is reserved for the Phase 134 modal gesture.
  // pointer: a mouse click also moves the keyboard to the terminal. Return and Space leave it
  // on the row: a held Return would go on into the shell.
  const handleOpenSessionTab = useCallback((sessionId: string, name: string, pointer = false) => {
    if (exitedIdsRef.current.has(sessionId)) return // no exit event would ever close it
    if (pointer) {
      if (activeIdRef.current === sessionId) focusTerminal(sessionId)
      else focusTerminalRef.current = sessionId // once it is shown
    }
    const existing = tabs.find((t) => t.id === sessionId)
    if (existing) {
      setActiveId(existing.id)
      return
    }
    const newTab: Tab = {
      id: sessionId,
      name: name || 'shell',
      sessionId,
    }
    setTabs((prev) => [...prev, newTab])
    setActiveId(newTab.id)
  }, [tabs])

  // Portty 28 (CONN-03): the config is read at launch, when the window gains focus and before a
  // connect, so a hand edit shows without a notice. A failed read keeps the last list.
  const readConnections = useCallback(async () => {
    try {
      const list = await ListConnections()
      if (list) setConnections(list)
      return list
    } catch {
      return null // keep the last list
    }
  }, [])

  // Phase 29: the terminal hears its link again when a question comes or goes.
  // Nothing polls, and a browser never asks.
  const readSaveAsk = useCallback(async (tabId: string, sessionId: string, remote: boolean, mac: string | null) => {
    const mine = (saveReadRef.current[tabId] ?? 0) + 1
    saveReadRef.current[tabId] = mine
    const sftp = tabsRef.current.find((t) => t.id === tabId)?.sftp?.id
    let q: SSHQuestion | null = null
    try {
      q = sftp ? await SFTPSaveQuestion(sftp) : await SSHSaveQuestion(sessionId, remote)
      if (!q?.id) q = null
    } catch (err) {
      console.warn('[App] reading the question to save failed:', err)
    }
    if (saveReadRef.current[tabId] !== mine) return
    setSaveAsks((prev) => {
      const cur = prev[tabId]
      if (q) return { ...prev, [tabId]: cur?.q.id === q.id ? { ...cur, q } : { sessionId, sftp, remote, mac, q } }
      // A result stays on screen; a question that is gone doesn't.
      if (!cur || cur.busy || (cur.outcome !== undefined && RESULTS.includes(cur.outcome))) return prev
      return without(prev, tabId)
    })
  }, [])

  const answerSaveAsk = useCallback(async (tabId: string, action: 'save' | 'never') => {
    const cur = saveAsksRef.current[tabId]
    if (!cur || cur.busy) return
    setSaveAsks((prev) => ({ ...prev, [tabId]: { ...cur, busy: true } }))
    let outcome = 'failed'
    try {
      outcome = await sendSaveAnswer(cur, action)
    } catch (err) {
      console.warn('[App] answering the question to save failed:', err)
    }
    saveReadRef.current[tabId] = (saveReadRef.current[tabId] ?? 0) + 1
    // The sheet must show the new choice, not save the old one back.
    if (action === 'never' && outcome === 'done') void readConnections()
    const same = (prev: Record<string, TabSaveAsk>) => prev[tabId]?.q.id === cur.q.id
    setSaveAsks((prev) => {
      if (!same(prev)) return prev
      return outcome === 'done' ? without(prev, tabId) : { ...prev, [tabId]: { ...prev[tabId], busy: false, outcome } }
    })
    if (outcome === 'saved') setTimeout(() => setSaveAsks((prev) => (same(prev) ? without(prev, tabId) : prev)), 6000)
  }, [readConnections])

  // The dismiss button: Not Now while there is a question to say it to.
  const dismissSaveAsk = useCallback((tabId: string) => {
    const cur = saveAsksRef.current[tabId]
    if (!cur) return
    saveReadRef.current[tabId] = (saveReadRef.current[tabId] ?? 0) + 1
    setSaveAsks((prev) => without(prev, tabId))
    if (cur.outcome === undefined || cur.outcome === 'locked' || cur.outcome === 'failed') {
      void sendSaveAnswer(cur, 'not_now').catch((err) => console.warn('[App] answering the question to save failed:', err))
    }
  }, [])
  useEffect(() => {
    if (mode === 'web') return // connections never leave the Mac app
    const read = () => void readConnections()
    read()
    window.addEventListener('focus', read)
    const off = EventsOn('connections:changed', read) // another Mac's change came through iCloud
    return () => { window.removeEventListener('focus', read); off?.() }
  }, [mode, readConnections])

  const readICloud = useCallback(async () => {
    const mine = ++iCloudReadRef.current
    try {
      const now = await ICloudStatus()
      if (now && mine === iCloudReadRef.current) setICloud(now) // else a later answer is on its way
    } catch (err) {
      console.warn('[App] ICloudStatus failed:', err)
    }
  }, [])
  useEffect(() => {
    if (mode === 'web') return
    const read = () => void readICloud()
    read()
    window.addEventListener('focus', read)
    const off = EventsOn('icloud:changed', read)
    return () => { window.removeEventListener('focus', read); off?.() }
  }, [readICloud, showSettings])
  useEffect(() => { if (!showSettings) setSettingsForICloud(false) }, [showSettings])
  const inSheet = connections?.saved.find((c) => c.id === sheet?.initial.id) // as it is now
  const iCloudBanner = iCloud ? SYNC_BANNER[iCloud.banner] : ''
  const dismissICloud = () => {
    setICloud((s) => s && { ...s, banner: '' })
    void DismissICloudNotice().catch((err) => console.warn('[App] DismissICloudNotice failed:', err))
  }

  // Phase 32: connections that another Mac deleted and that wait for the user's choice, in a banner until it is closed.
  const [closedMarks, setClosedMarks] = useState<ReadonlySet<string>>(new Set())
  const [keepFailure, setKeepFailure] = useState<string | null>(null)
  const marked = (connections?.saved ?? []).filter((c) => c.state === 'marked' && !c.seen && !closedMarks.has(c.id))
  const closeMarks = () => {
    if (keepFailure !== null) { setKeepFailure(null); return }
    const ids = marked.map((c) => c.id)
    setClosedMarks((prev) => new Set([...prev, ...ids]))
    void DeletedNoticeSeen(ids).catch((err) => console.warn('[App] DeletedNoticeSeen failed:', err))
  }
  const keepConnection = async (c: SavedConnection) => {
    const reason = await KeepConnection(c.id).catch(String)
    setKeepFailure(reason ? keepFailed(reason) : null)
    if (reason) return
    await readConnections()
    focusRow(`saved:${c.id}`)
  }

  const editConnection = useCallback((c: SavedConnection) => {
    // A late answer from a connect never replaces a sheet that is already open.
    setSheet((open) => open ?? { initial: toConnection(c), errors: c.fieldErrors })
  }, [])

  // Why a row couldn't be connected, with the way to repair it.
  const showRefusal = useCallback(async (row: ConnectionRow, code: string, detail: string) => {
    const { saved } = row
    if (code === 'daemon_outdated') {
      setConnectFailure({ text: SSH_DAEMON_OUTDATED })
    } else if (saved && code === 'key_missing') {
      setConnectFailure({ text: connectError(row.name, `the key file ${detail} isn't on this Mac`), edit: saved.id })
    } else {
      // The record changed under us: show what is in the file now.
      const list = saved ? await readConnections() : null
      const record = list?.savedStatus === 'ok' ? list.saved.find((c) => c.id === saved!.id) : undefined
      if (record && code === 'invalid_connection') editConnection(record)
      else setConnectFailure({ text: connectError(row.name, detail) })
    }
  }, [readConnections, editConnection])

  // Opens a new SSH tab to a row. It never opens a shell instead.
  const connect = useCallback(async (row: ConnectionRow) => {
    const { alias, saved } = row
    if ((!alias && !saved) || sshConnectingRef.current.has(row.key)) return
    sshConnectingRef.current.add(row.key)
    setConnectFailure(null)
    try {
      await readConnections()
      const name = newSessionName(row.name, sessionsRef.current.filter((s) => s.ssh && sessionKey(s.ssh) === row.key))
      const grid = measureGrid()
      const target = saved ? { connectionId: saved.id } : { alias }
      const r = await CreateSSHSession({ ...target, name, cols: grid?.cols ?? 0, rows: grid?.rows ?? 0 })
      if (r.errorCode) {
        await showRefusal(row, r.errorCode, r.detail)
        return
      }
      // The sidebar button holds focus after the click; a password must be typeable at once.
      focusTerminalRef.current = r.sessionId
      // What the daemon captures, until the next poll brings it.
      const server = saved ? (saved.user ? `${saved.user}@${saved.host}` : saved.host) : alias!
      addSessionTab(r.sessionId, name, grid, { ssh: { ...target, name: row.name, server } })
    } catch (err) {
      setConnectFailure({ text: connectError(row.name, String(err)) })
    } finally {
      sshConnectingRef.current.delete(row.key)
    }
  }, [readConnections, measureGrid, addSessionTab, showRefusal])

  // Phase 30: files are for the Mac app alone, so a browser never listens.
  useEffect(() => {
    if (mode === 'web') return
    // Thousands of small files change it faster than the page is drawn: a transition draws only the newest.
    return EventsOn('sftp:state', (s: SFTPState) => startTransition(() => setSftpStates((prev) => ({ ...prev, [s.tab]: s }))))
  }, [])
  useEffect(() => {
    if (mode === 'web') return
    let heard = false
    const take = (all: SFTPEdit[]) => { editsRef.current = all; setEdits(all) }
    const off = EventsOn('edits:state', (all: SFTPEdit[]) => { heard = true; take(all) })
    const offKeep = EventsOn('edits:keep', (n: number) => { void keepTexts(() => true).then(() => SFTPEditsKept(n)) })
    SFTPEdits().then((all) => {
      if (!all) return
      if (!heard) take(all) // else it is older
      setFoundEdits(new Set(all.filter((e) => e.tab === '').map((e) => e.id)))
    }).catch((err) => console.warn('[App] SFTPEdits failed:', err))
    return () => { off(); offKeep() }
  }, [])
  useEffect(() => {
    if (mode === 'web') return
    // Finder can change it while Portty is behind, and Settings while that is open.
    const read = () => { SFTPTextApp().then((name) => setTextApp(name ?? '')).catch((err) => console.warn('[App] SFTPTextApp failed:', err)) }
    read()
    window.addEventListener('focus', read)
    return () => window.removeEventListener('focus', read)
  }, [showSettings])
  useEffect(() => {
    if (mode === 'web') return
    return EventsOn('sftp:save', (id: string) => {
      const tab = tabsRef.current.find((t) => t.sftp?.id === id)
      if (tab) void readSaveAsk(tab.id, tab.sessionId, false, null)
    })
  }, [readSaveAsk])

  // Wails' file drop, which SFTP tabs need, reads every dragged link as a path and ends the app when
  // it has none, as a mailto link. So no link may be dropped anywhere, not even on a text field.
  useEffect(() => {
    if (mode === 'web') return
    const refuse = (e: DragEvent) => {
      if (!e.dataTransfer?.types.includes('text/uri-list')) return // a drag from Finder has only Files
      e.preventDefault()
      e.stopImmediatePropagation()
      e.dataTransfer.dropEffect = 'none'
    }
    const over = ['dragenter', 'dragover'] as const
    over.forEach((type) => window.addEventListener(type, refuse, true))
    return () => over.forEach((type) => window.removeEventListener(type, refuse, true))
  }, [])

  // Phase 30 (CONN-02): goes to the row's most recently used SFTP tab, else opens one; fresh always opens one.
  const openSFTP = useCallback(async (row: ConnectionRow, fresh: boolean) => {
    const mine = tabsRef.current.filter((t) => t.sftp?.rowKey === row.key)
    if (mine.length > 0 && !fresh) {
      const used = (t: Tab) => lastActiveRef.current[t.id] ?? 0
      setActiveId(mine.reduce((a, b) => (used(b) > used(a) ? b : a)).id)
      return
    }
    if (sftpOpeningRef.current.has(row.key)) return
    sftpOpeningRef.current.add(row.key)
    setConnectFailure(null)
    try {
      const r = await OpenSFTPTab(row.saved?.id ?? '', row.saved ? '' : row.alias ?? '')
      if (r.error) {
        await showRefusal(row, r.error, r.detail)
        return
      }
      const id = `sftp:${r.id}`
      setTabs((prev) => {
        const name = newSessionName(row.name, prev.filter((t) => t.sftp?.rowKey === row.key))
        return [...prev, { id, sessionId: id, name, type: 'sftp', sftp: { id: r.id, server: r.server, port: r.port, rowKey: row.key } }]
      })
      setActiveId(id)
      // For events from before the page listened; one that has come since is newer than this answer.
      const first = await SFTPState(r.id)
      setSftpStates((prev) => (prev[r.id] ? prev : { ...prev, [r.id]: first }))
    } catch (err) {
      setConnectFailure({ text: connectError(row.name, String(err)) })
    } finally {
      sftpOpeningRef.current.delete(row.key)
    }
  }, [showRefusal])

  // Phase 31: Go uploads it as soon as its connection has a link; the page goes to that connection's tab, or opens one.
  const uploadKept = useCallback(async (e: SFTPEdit) => {
    if (e.tab) { // an app has it, and its tab is open
      void SaveSFTPEditAgain(e.id)
      setShowKept(false)
      const tab = tabsRef.current.find((t) => t.sftp?.id === e.tab)
      if (tab) setActiveId(tab.id)
      return
    }
    const conn = await UploadSFTPEdit(e.id)
    if (!conn) return // the list says why
    setShowKept(false)
    const key = rowKeyOf(conn)
    const id = conn.slice(conn.indexOf(':') + 1)
    const saved = conn.startsWith('id:')
    // A connection that isn't listed (any more) is refused by Go with its reason.
    const row = connectionRows(connections, []).find((r) => r.key === key) ??
      { key, name: saved ? e.server : id, sessions: [], ...(saved ? { kind: 'saved', saved: { ...NEW_CONNECTION, id, displayName: e.server } } : { kind: 'config', alias: id }) }
    await openSFTP(row, false)
  }, [connections, openSFTP])

  // Phase 31: to what has the file of an edit: its editor, the list of what waits for the user, or its row.
  const showEdit = useCallback((asked: SFTPEdit) => {
    const e = editsRef.current.find((x) => x.id === asked.id) ?? asked
    const tab = tabsRef.current.find((t) => (e.app ? t.sftp?.id === e.tab : t.edit?.first.id === e.id))
    if (!tab || (e.app && e.state === 'failed' && !e.missing)) { setShowKept(true); return }
    if (e.app) setSftpRow({ tab: e.tab, edit: e.id })
    setActiveId(tab.id)
  }, [])

  // A click on a row: the most recently used of its sessions, else connect. An invalid record
  // never connects; its click opens the sheet, unless the file can't be written.
  const openConnection = useCallback((row: ConnectionRow, pointer: boolean) => {
    const recent = mostRecentSession(row.sessions, lastActiveRef.current)
    if (recent) handleOpenSessionTab(recent.id, recent.name, pointer)
    else if (!row.saved?.fieldErrors) void connect(row)
    else if (connections?.savedStatus === 'ok') editConnection(row.saved)
  }, [handleOpenSessionTab, connect, connections, editConnection])

  const askDelete = useCallback(async (c: SavedConnection) => {
    const edits = await countEdits('', `id:${c.id}`)
    if (otherDialogRef.current) return
    setDeleteEdits(deleteLines(edits))
    // Where focus goes if the delete happens: the next row that can take it, else +.
    const rows = connectionRows(connections, sessionsRef.current)
    const next = rows.slice(rows.findIndex((r) => r.saved?.id === c.id) + 1).find((r) => r.kind !== 'gone')
    focusAfterDeleteRef.current = next?.key ?? ''
    setDeleteTarget(c)
    setDeleteSaved(null)
    void SavedSignIn(c.id)
      .then((saved) => { if (saved) setDeleteSaved({ id: c.id, saved }) })
      .catch((err) => console.warn('[App] SavedSignIn failed:', err))
  }, [connections, countEdits])

  // After the dialog has handed focus back to the row that is now gone.
  useEffect(() => {
    const key = focusAfterDeleteRef.current
    if (deleteTarget || key === null) return
    focusAfterDeleteRef.current = null
    if (!focusRow(key)) document.querySelector<HTMLElement>('.sidebar__group-add[aria-label="New Connection"]')?.focus()
  }, [deleteTarget])

  // Phase 120-06 / 155-03 — web-mode bootstrap: when the SPA loads under /app/
  // with a ?session=<id> param, open the session view (WebShareSessionView:
  // terminal) as the active tab.
  // Effect runs exactly once because mode + webParams are mount-stable.
  // Portty 04-06: check the cap first. 401/403 is a dead link; any other answer
  // (or a network error) opens the tab, and the WebSocket reports the real state.
  // Portty 14-04 (MOB-05): a 403 carrying X-Portty: 1 is the same-account refusal
  // (refuseOtherUser), not a revoked cap: show the own-devices screen instead.
  // eslint-disable-next-line react-hooks/exhaustive-deps
  useEffect(() => {
    const { sessionId, capToken } = webParams
    if (mode !== 'web' || !sessionId || !capToken) return
    let cancelled = false
    fetch(`/api/sessions/${encodeURIComponent(sessionId)}/info?cap=${encodeURIComponent(capToken)}`)
      .then(async (res) => {
        if (cancelled) return
        if (res.status === 403 && res.headers.get('X-Portty') === '1') {
          setWebOtherUser(true)
          return
        }
        if (res.status === 401 || res.status === 403) {
          setWebLinkDead(true)
          return
        }
        if (res.ok) {
          const info = await res.json().catch(() => null) as { hostname?: unknown; perms?: unknown } | null
          if (!cancelled && typeof info?.hostname === 'string') setWebHost(info.hostname)
          if (!cancelled && typeof info?.perms === 'string') setWebCanWrite(info.perms.split(',').includes('write'))
        }
        if (!cancelled) openWebSessionTab(sessionId)
      })
      .catch(() => { if (!cancelled) openWebSessionTab(sessionId) })
    return () => { cancelled = true }
  }, [])

  // Portty 04-06: a peer row opens (or activates) its tab at once. The daemon
  // asks the peer through the same-account routes (no code) and keeps the cap;
  // the returned URL gives the tab's origin and cap. A failure opens the tab
  // with the connect-failed banner, and clicking the row again retries.
  // Portty 05-09: tab ids (host plus session, INPT-04) whose connect is in
  // flight. A repeat click during a slow connect only activates an existing tab.
  const connectingRef = useRef(new Set<string>())
  const handleOpenRemoteSession = useCallback(
    async (session: AdaptedRemoteSessionInfo): Promise<void> => {
      const peerHost = session.hostname
      const connectHost = session.peerDNSName || peerHost
      // INPT-04: the same host value openWebSessionTab keys the tab by (peerSnapshotHost).
      const tabId = webSessionTabId(session.id, connectHost)
      const existing = tabs.find((t) => t.id === tabId)
      if (connectingRef.current.has(tabId)) {
        if (existing) setActiveId(existing.id)
        return
      }
      if (existing && !existing.connectFailed && !existing.shareStopped) {
        setActiveId(existing.id)
        return
      }
      connectingRef.current.add(tabId)
      let label = `${shortHost(peerHost)} › ${session.name}`
      try {
        const result = await ConnectPeerSession(connectHost, session.id)
        label = `${shortHost(result.host || peerHost)} › ${result.name || session.name}`
        if (!result.errorCode) {
          const parsed = new URL(result.url)
          openWebSessionTab(session.id, parsed.origin, parsed.searchParams.get('cap') ?? '', label, { peerHost, connectHost })
          return
        }
      } catch {
        // A rejected binding or a malformed URL is a failed connect, shown the same way.
      } finally {
        connectingRef.current.delete(tabId)
      }
      // connectHost too, so the re-click's retry finds this tab by the same id.
      openWebSessionTab(session.id, undefined, undefined, label, { peerHost, connectHost, connectFailed: true })
    },
    [tabs, openWebSessionTab],
  )

  // DVWR-01: a peer's Desktop row opens its one Desktop tab, or focuses it. The tab itself connects
  // (DesktopTab calls ConnectPeerDesktop), so the tab shows its Connecting card at once.
  const handleOpenDesktop = useCallback((peer: SidebarPeer) => {
    const connectHost = desktopConnectHost(peer)
    const id = desktopTabId(connectHost)
    setTabs((prev) => (prev.some((t) => t.id === id)
      ? prev
      : [...prev, { id, sessionId: id, name: `${shortHost(peer.hostname)} › Desktop`, type: 'desktop', peerHost: peer.hostname, connectHost }]))
    setActiveId(id)
  }, [])

  // The Mac's last muted state per Desktop tab (connect host), for the sidebar row's line. In memory only.
  const [desktopStates, setDesktopStates] = useState<Record<string, DesktopRowState>>({})
  const handleDesktopState = useCallback((host: string, s: DesktopRowState | null) => {
    setDesktopStates((prev) => {
      if (s === null) {
        if (!(host in prev)) return prev
        const { [host]: _gone, ...rest } = prev
        return rest
      }
      return prev[host] === s ? prev : { ...prev, [host]: s }
    })
  }, [])

  // Each Desktop tab's toolbar label, by tab id: a tab that stops being active reports null after the new
  // active tab reported its own, so the label shown is the active tab's entry, never the last one reported.
  type DesktopLabel = NonNullable<React.ComponentProps<typeof TabBar>['desktopLabel']>
  const [desktopLabels, setDesktopLabels] = useState<Record<string, DesktopLabel | null>>({})
  const handleDesktopLabel = useCallback((tabId: string, l: DesktopLabel | null) => {
    setDesktopLabels((prev) => {
      const old = prev[tabId] ?? null
      if (old === l || (old && l && old.line1 === l.line1 && old.line2 === l.line2 && old.controlling === l.controlling)) return prev
      return { ...prev, [tabId]: l }
    })
  }, [])

  // The Desktop tabs whose sound is on and connected (23-08). A tab reports false on mute, disconnect and close.
  const [playingTabs, setPlayingTabs] = useState<ReadonlySet<string>>(() => new Set())
  const handleDesktopPlaying = useCallback((tabId: string, playing: boolean) => {
    setPlayingTabs((prev) => {
      if (prev.has(tabId) === playing) return prev
      const next = new Set(prev)
      if (playing) next.add(tabId)
      else next.delete(tabId)
      return next
    })
  }, [])

  // Portty 05-05 (SHAR-07): run before each peer-tab redial. Re-running the
  // connect re-checks same-account access and Share, refills this daemon's cap
  // store, and the relay port may be new after a daemon restart. It must not
  // touch tabs: changing the view's key would remount it and drop the buffer.
  const reconnectPeerTab = useCallback(async (host: string, sessionId: string, sawEnded: boolean): Promise<ReconnectVerdict> => {
    try {
      const port = await GetRelayPort()
      const result = await ConnectPeerSession(host, sessionId)
      return result.errorCode ? peerConnectVerdict(result.errorCode, sawEnded) : { kind: 'ok', port }
    } catch {
      return { kind: 'retry' }
    }
  }, [])

  // Portty 04-06: the host stopped sharing a session this Mac has a tab on. Drop
  // its row at once (the tab stays); the next peer poll reconciles. The tab is
  // marked so clicking the row again, once it is re-shared, reconnects (WR-06).
  // host is the connect host (peerSnapshotHost): HostNames can repeat, MagicDNS names can't.
  const dropPeerSession = useCallback((host: string, sessionId: string) => {
    setRemotePeers((prev) => prev.map((p) => (
      (p.dnsName || p.hostname) === host ? { ...p, sessions: p.sessions.filter((x) => x.id !== sessionId) } : p
    )))
    // INPT-04: host plus session; another Mac's tab with the same id stays live.
    setTabs((prev) => prev.map((t) => (
      t.type === 'web-session' && t.peerHost && peerSnapshotHost(t) === host && t.sessionId === sessionId ? { ...t, shareStopped: true } : t
    )))
  }, [])

  // 15-05: the guest got the session-ended close. Remember it on the tab so a later
  // no_such_session from ConnectPeerSession reads as ended, not stopped sharing.
  // The flag lives on the Tab (not the panel) because the panel remounts on a tab switch.
  const markPeerSessionEnded = useCallback((host: string, sessionId: string) => {
    setTabs((prev) => prev.map((t) => (
      t.type === 'web-session' && t.peerHost && peerSnapshotHost(t) === host && t.sessionId === sessionId ? { ...t, sessionEnded: true } : t
    )))
  }, [])

  const retryInit = useCallback(async () => {
    setDaemonError(null)
    // Phase 120-06 — web mode has no daemon to retry against. The web-share
    // shell never sets daemonError (init early-returns before any RPC), so
    // this is defensive — but keeping the guard documents the contract that
    // every Wails-bound effect must consult `mode` first.
    if (mode === 'web') return
    try {
      await RetryDaemon()
    } catch (err) {
      setDaemonError(String(err))
      return
    }
    try {
      const healthSeq = healthEventSeqRef.current
      const [port, allSessions, health] = await Promise.all([
        GetRelayPort(),
        ListSessions(),
        GetTailscaleStatus(),
      ])
      // Mirror init: stopped sessions are removed, not restored (TERM-05).
      const sessions = allSessions.filter((s) => s.state !== 'stopped' && !exitedIdsRef.current.has(s.id))
      allSessions.filter((s) => s.state === 'stopped').forEach((s) => {
        KillSession(s.id).catch((err) => console.warn('[App] KillSession of stopped session failed:', err))
      })
      setRelayPort(port)
      if (healthEventSeqRef.current === healthSeq) setTailscaleHealth(health)
      // Mirror the mount-time sessions seed (see init above).
      setSessions(sessions)

      // Mirror init: the stored Appearance override (keep 'system' on failure).
      GetAppearance()
        .then((v) => { if (v === 'light' || v === 'dark') setAppearance(v) })
        .catch(() => { /* stay 'system' */ })
      GetTerminalFont().then(setTerminalFont).catch(() => { /* keep default */ })

      if (sessions.length > 0) {
        const restoredTabs: Tab[] = sessions.map((s) => ({
          id: s.id,
          name: s.name || 'shell',
          sessionId: s.id,
        }))
        // INPT-04: a peer tab opened while RetryDaemon was pending is replaced here;
        // drop its snapshot and font size as removeTabState would (IN-06; outside
        // the updater, which must stay pure).
        const removed = peerTabsRemoved(tabsRef.current, restoredTabs)
        removed.forEach((t) => {
          const host = peerSnapshotHost(t)
          if (host) dropPeerSnapshot(host, t.sessionId)
        })
        if (removed.length > 0) {
          setFontSizes((prev) => { const n = { ...prev }; removed.forEach((t) => { delete n[t.id] }); return n })
        }
        // The restored tabs hold no terminal's preview, so release those blobs and URLs (11-REVIEW WR-04).
        previewStore.closeAll((e) => !ofServer(e))
        setTabs((prev) => [...restoredTabs, ...prev.filter(isSFTP)])
        setActiveId((cur) => (tabsRef.current.some((t) => t.id === cur && isSFTP(t)) ? cur : restoredTabs[0].id))
      }
    } catch (err) {
      console.error('[App] retry init failed:', err)
      setDaemonError(String(err))
    }
  }, []) // previewStore is a stable useState value

  // Review IN-01: the poller brought the daemon back after an error. With no tabs, or
  // only SFTP tabs (retryInit keeps those), reload as Retry would; otherwise only clear the
  // error, since retryInit replaces the tab list and would drop peer tabs and move focus
  // (review it3 WR-02).
  useEffect(() => {
    if (mode === 'web') return
    return EventsOn('daemon:recovered', () => {
      if (tabsRef.current.every(isSFTP)) { void retryInit(); return }
      setDaemonError(null)
      GetRelayPort().then((p) => { if (p > 0) setRelayPort(p) }).catch(() => { /* keep the port */ })
    })
  }, [retryInit])

  // relayPort is set with the restored tabs, so launch never flashes the empty state.
  // R4 (quick 261116-ku9): one boolean gates the empty state and hides the
  // sidebar's New Session row, so the empty state's button is the only labelled CTA.
  const showEmptyState = mode !== 'web' && relayPort !== null && tabs.length === 0

  // Phase 11 (UI-SPEC "Viewer Connection Requirement"): while a preview is active, its
  // session's tab stays the session tab: its view stays mounted (hidden) and connected,
  // and the sidebar keeps its row selected.
  const activePreview = tabs.find((t) => t.id === activeId && (t.type === 'preview' || t.edit))
  const sessionTabId = activePreview?.ownerTabId ?? activeId
  const saveAsk = activeId !== null ? saveAsks[activeId] : undefined
  const saveTab = tabs.find((t) => t.id === activeId)
  // A tab of another Mac is named "host › session"; the question names the session and the Mac.
  const saveSession = clean(saveTab ? peerTabParts(saveTab)?.session ?? tabLabel(saveTab, sessions) : '')
  // Phase 30: the question of the SFTP tab in front, under no other dialog.
  // The server of the newest attempt: the connection can have been edited since the tab opened.
  const sftpNow = (sftp: NonNullable<Tab['sftp']>) => {
    const s = sftpStates[sftp.id]
    return s?.server ? { ...sftp, server: s.server, port: s.port } : sftp
  }
  // An editor in front has its sign-in's question, for it has Reconnect too; what is about files waits for the SFTP tab.
  const askingTab = saveTab?.edit ? tabs.find((t) => t.id === saveTab.ownerTabId)?.sftp : saveTab?.sftp
  const askingState = askingTab && sftpStates[askingTab.id]
  const asking = askingTab && { ...sftpNow(askingTab), question: askingState?.question, conflict: saveTab?.sftp && askingState?.conflict, count: saveTab?.sftp && askingState?.count }
  // Of a name that exists and a delete the one that was asked first: the other must not slip under a click meant for it.
  const deleteFirst = !!asking?.count && !(asking.conflict && asking.conflict.id < asking.count.id)
  const otherDialog = showSettings || share.sheetOpen || share.state.pending.length > 0 || sessions.some((s) => s.id === endSessionTarget) ||
    sheet !== null || deleteTarget !== null || showKept || showNewSessionModal || showQuitModal || restartPrompt !== 0
  otherDialogRef.current = otherDialog
  const closingTab = editClose ? tabs.find((t) => t.id === editClose.tab) : undefined
  const dialogOpen = otherDialog || sftpDetails !== null || sftpAsk !== null || sftpClose !== null || !!closingTab
  const kept = edits.filter((e) => e.tab === '')
  const rowsOf = ({ sftp }: Tab) => (sftp ? [...edits.filter((e) => e.app && e.tab === sftp.id), ...kept.filter((e) => rowKeyOf(e.conn) === sftp.rowKey)] : [])
  // Phase 31: the question of the editor in front, or in an SFTP tab the one that came first of its edits without an editor. While
  // Go carries an answer out the dialog stays, also when the edit is gone already: nobody can type into the old text then.
  const editAsk = (() => {
    const row = saveTab && rowsOf(saveTab).filter((e) => e.question).sort((a, b) => a.question!.id - b.question!.id)[0]
    const id = saveTab?.edit?.first.id ?? row?.id
    if (!saveTab || !id) return null
    const now = edits.find((e) => e.id === id)
    const last = editAnswers[id]
    const question = now ? now.question : last?.unsafe ? null : last?.question
    if (!question) return null
    const answer = last?.question.id === question.id ? last : undefined
    return { tab: saveTab, id, name: row ? editName(row) : saveTab.name, question, busy: !!answer && !answer.unsafe, problem: answer?.unsafe ? { code: 'downloads', reason: answer.unsafe } : question.problem }
  })()
  // One question at a time, and the one that is open stays: another must not slip under a click meant for it.
  const turns = dialogOpen ? [] : asking?.question ? ['sign-in'] : [
    asking?.count && deleteFirst && 'delete', asking?.conflict && !deleteFirst && 'conflict', editAsk && 'edit', keptAsk && keptAsk.tab === activeId && 'open',
  ].filter((turn) => typeof turn === 'string')
  const turn = turns.includes(dialogTurnRef.current) ? dialogTurnRef.current : turns[0]
  dialogTurnRef.current = turn ?? ''
  const askingEdit = turn === 'edit' ? editAsk : null
  const found = kept.filter((e) => foundEdits.has(e.id))
  const sftpProgress = Object.fromEntries(tabs.flatMap((t) => {
    const sum = t.sftp && sftpStates[t.sftp.id]?.transfers
    return sum && sum.unfinished > 0 && sum.size > 0 ? [[t.sessionId, (100 * sum.bytes) / sum.size]] : []
  }))
  const previewProgress = useMemo(() => Object.fromEntries(previews
    .filter((e) => e.state === 'receiving' || e.refreshing)
    .map((e) => [e.tabId, e.size > 0 ? (100 * e.received) / e.size : 0])), [previews])

  return (
    <div className="app">
      <div className="visually-hidden" aria-live="polite">{previewAnnouncement}</div>
      <div className="app__row">
      {/* Phase 159-02 (WEBCHAT-03) — web-share guest scope. In web mode the SPA
          is served to a remote guest holding a capability for ONE session; the
          desktop navigation chrome (the Sessions sidebar and its peer list) must
          NOT be rendered, or the guest could navigate away from the scoped
          session and reach the open /api/sessions/meta enumeration surface.
          Mirrors the existing `mode !== 'web'` gates on the Settings surface. */}
      {mode !== 'web' && !sidebarHidden && (
      <Sidebar
        sessions={sessions}
        activeTab={tabs.find((t) => t.id === sessionTabId) ?? null}
        onOpenLocal={handleOpenSessionTab}
        connections={connections}
        syncOn={!!iCloud?.on}
        onOpenConnection={openConnection}
        onConnectNew={(row) => void connect(row)}
        onOpenSFTP={(row, fresh) => void openSFTP(row, fresh)}
        sftpRows={new Set(tabs.flatMap((t) => t.sftp?.rowKey ?? []))}
        onNewConnection={() => setSheet({ initial: NEW_CONNECTION })}
        onKeepConnection={(c) => void keepConnection(c)}
        onEditConnection={editConnection}
        onDuplicateConnection={(c) => setSheet({ initial: { ...toConnection(c), id: '', name: `${c.displayName} copy` } })}
        onDeleteConnection={(c) => void askDelete(c)}
        peerView={peerView(tailscaleOff, remoteLoaded, remotePeers, reconnectingHost)}
        onOpenPeer={(peer, s) => void handleOpenRemoteSession(adaptRemoteSession(peer, s))}
        onOpenDesktop={handleOpenDesktop}
        desktopStates={desktopStates}
        tailscaleHealth={tailscaleHealth}
        onHide={() => setSidebarHidden(true)}
        onRename={(id, name) => void renameSession(id, name)}
        onEndSession={setEndSessionTarget}
        onShareToggle={(id, shared) => void toggleShareFromMenu(id, shared)}
        onNewSession={() => setShowNewSessionModal(true)}
        hideNewSessionRow={showEmptyState}
        reconnectingHost={reconnectingHost}
      />
      )}
      <div className="app__content">
        <TabBar
          tabs={tabs.map((t) => ({
            ...t, name: tabLabel(t, sessions), waiting: t.id !== activeId && !!t.sftp && !!(sftpStates[t.sftp.id]?.question || sftpStates[t.sftp.id]?.conflict || sftpStates[t.sftp.id]?.count || rowsOf(t).some((e) => e.question)),
            sftp: t.sftp && sftpNow(t.sftp), word: t.edit ? editWords[t.id] : rowsOf(t).some((e) => e.state === 'failed') && !rowsOf(t).some((e) => e.question) ? 'not uploaded' : undefined,
          }))}
          activeId={activeId}
          onSelect={(id) => {
            if (mode !== 'web' && id === activeId) focusTerminal(id) // WebKit took the keyboard from it, and no effect gives it back
            setActiveId(id)
          }}
          onClose={closeTab}
          onRename={(id, name) => void renameSession(id, name)}
          onEndSession={setEndSessionTarget}
          onRequestSave={pluginConfig?.serialize ? handleRequestSave : undefined}
          tabProgress={{ ...tabProgress, ...previewProgress, ...sftpProgress }}
          webMode={mode === 'web'}
          sidebarHidden={mode !== 'web' && sidebarHidden}
          onShowSidebar={() => setSidebarHidden(false)}
          onNewSession={() => setShowNewSessionModal(true)}
          onShare={() => setSharePopoverOpen((open) => !open)}
          shareOpen={sharePopoverOpen}
          sharePopoverId={SHARE_POPOVER_ID}
          shareButtonRef={shareButtonRef}
          shared={activeShared}
          shareDisabled={tailscaleOff && !activeShared && !sharePopoverOpen}
          desktopLabel={activeId !== null ? desktopLabels[activeId] ?? null : null}
          playingTabIds={playingTabs}
        />

        {/* INVARIANT: this gating expression must include the trigger of EVERY banner
            rendered inside .banner-stack below. A banner whose own render condition is
            true but whose trigger is missing here will never mount (the whole stack is
            conditionally rendered). Phase 129 DNS-03 regressed exactly this way. */}
        {(tailscaleOff ||
          updateNeeded !== '' ||
          showUpdateBanner ||
          ((webglContextLost || webglSoftwareDetected) && !webglBannerDismissed) ||
          saveBanner !== null ||
          shareFailure !== null ||
          connectFailure !== null ||
          saveAsk !== undefined ||
          secureInputBanner ||
          share.stoppedNotice ||
          found.length > 0 ||
          iCloudBanner !== '' ||
          keepFailure !== null ||
          marked.length > 0 ||
          pluginToggleBanners.length > 0) && (
          <div className="banner-stack">
            {tailscaleOff && <TailscaleBanner />}
            {secureInputBanner && <ShareBanner kind="secure-input" />}
            {/* closeSheet is the dismiss: it clears the notice, and the sheet cannot be open under a click here. */}
            {share.stoppedNotice && <ShareBanner kind="stopped" onShare={share.openSheet} onDismiss={share.closeSheet} />}
            {/* Phase 31: from before this start. */}
            {found.length > 0 && (
              <div className="banner banner--info" role="status">
                <InformationCircleIcon className="banner__icon" aria-hidden="true" />
                <span className="banner__message">
                  {fileCount(found) === 1 ? `“${editName(found[0])}” has an edit that isn't on the server.` : `${fileCount(found).toLocaleString()} files have edits that aren't on the server.`}
                </span>
                <button type="button" className="banner__action" onClick={() => setShowKept(true)}>Show…</button>
                <button type="button" className="banner__dismiss" onClick={() => setFoundEdits(new Set())} aria-label="Dismiss">
                  <XMarkIcon aria-hidden="true" />
                </button>
              </div>
            )}
            {/* Phase 32: sync turned itself off. It stays, also over a restart, until it was seen. */}
            {iCloudBanner !== '' && (
              <div className="banner banner--info" role="status">
                <InformationCircleIcon className="banner__icon" aria-hidden="true" />
                <span className="banner__message">{iCloudBanner}</span>
                <button type="button" className="banner__action" onClick={() => { dismissICloud(); setSettingsForICloud(true); setShowSettings(true) }}>Settings…</button>
                <button type="button" className="banner__dismiss" onClick={dismissICloud} aria-label="Dismiss">
                  <XMarkIcon aria-hidden="true" />
                </button>
              </div>
            )}
            {/* Phase 32: deleted on another Mac, and still here for its private key. Closing it decides nothing. */}
            {(keepFailure !== null || marked.length > 0) && (
              <div className={keepFailure !== null ? 'banner banner--warning' : 'banner banner--info'} role="status">
                {keepFailure !== null
                  ? <ExclamationTriangleIcon className="banner__icon" aria-hidden="true" />
                  : <InformationCircleIcon className="banner__icon" aria-hidden="true" />}
                <span className="banner__message">{keepFailure ?? markedBanner(marked)}</span>
                {keepFailure === null && marked.length === 1 && (
                  <>
                    <button type="button" className="banner__action" onClick={() => void keepConnection(marked[0])}>{KEEP}</button>
                    <button type="button" className="banner__action" onClick={() => void askDelete(marked[0])}>Delete…</button>
                  </>
                )}
                <button type="button" className="banner__dismiss" onClick={closeMarks} aria-label="Dismiss">
                  <XMarkIcon aria-hidden="true" />
                </button>
              </div>
            )}
            {/* UPGR-04: no action here may end sessions; relaunching hands off or asks (DEBT-08). */}
            {updateNeeded !== '' && (
              <div className="banner banner--warning" role="status">
                <ExclamationTriangleIcon className="banner__icon" aria-hidden="true" />
                <span className="banner__message">
                  <strong>Update needed</strong>
                  <br />
                  {`Portty's background service (version ${updateNeeded}) is too old for this version of the app. Relaunch Portty to update it.`}
                </span>
              </div>
            )}
            {shareFailure && (
              <div className="banner banner--warning" role="status">
                <ExclamationTriangleIcon className="banner__icon" aria-hidden="true" />
                <span className="banner__message">{shareFailure.text}</span>
                <button type="button" className="banner__dismiss" onClick={() => setShareFailure(null)} aria-label="Dismiss">
                  <XMarkIcon aria-hidden="true" />
                </button>
              </div>
            )}
            {connectFailure !== null && (
              <div className="banner banner--warning" role="status">
                <ExclamationTriangleIcon className="banner__icon" aria-hidden="true" />
                <span className="banner__message">{connectFailure.text}</span>
                {connectFailure.edit && (
                  <button
                    type="button"
                    className="banner__action"
                    onClick={() => {
                      const record = connections?.saved.find((c) => c.id === connectFailure.edit)
                      setConnectFailure(null)
                      if (record) editConnection(record)
                    }}
                  >
                    Edit…
                  </button>
                )}
                <button type="button" className="banner__dismiss" onClick={() => setConnectFailure(null)} aria-label="Dismiss">
                  <XMarkIcon aria-hidden="true" />
                </button>
              </div>
            )}
            {saveAsk && activeId !== null && (
              <SaveSignInBanner
                key={`${activeId}:${saveAsk.q.id}`}
                ask={{ session: saveSession, mac: saveAsk.mac, kinds: saveAsk.q.kinds, replace: saveAsk.q.replace ?? [] }}
                outcome={saveAsk.outcome}
                busy={saveAsk.busy}
                onSave={() => void answerSaveAsk(activeId, 'save')}
                onNever={() => void answerSaveAsk(activeId, 'never')}
                onDismiss={() => dismissSaveAsk(activeId)}
                focusTerminal={() => focusTerminal(activeId)}
              />
            )}
            {(webglContextLost || webglSoftwareDetected) && !webglBannerDismissed && (
              <WebGLRecoveryBanner
                reason={webglSoftwareDetected ? 'software-rasterized' : 'context-loss'}
                onDismiss={() => setWebglBannerDismissed(true)}
              />
            )}
            {showUpdateBanner && (
              <UpdateBanner
                status={updateStatus}
                onDownload={handleDownloadUpdate}
                onDismiss={handleDismissUpdate}
                className={updateExiting ? 'banner-exit' : undefined}
              />
            )}
            {/* Phase 99 PUI-02: one-shot toggle-change banners for unicode11 / image.
                Both auto-dismiss after 6000ms; user can also dismiss via the Dismiss button. */}
            {pluginToggleBanners.map((kind) => (
              <PluginToggleBanner
                key={kind}
                kind={kind}
                onDismiss={() =>
                  setPluginToggleBanners((prev) => prev.filter((k) => k !== kind))
                }
              />
            ))}
            {/* Phase 97 SER-01: save-feedback banner (info = Serialize disabled,
                warning = write/dialog failure). Mirrors localBanner one-shot pattern. */}
            {saveBanner && (
              <div
                className={saveBanner.kind === 'error' ? 'banner banner--warning' : 'banner banner--info'}
                role="status"
              >
                {saveBanner.kind === 'error'
                  ? <ExclamationTriangleIcon className="banner__icon" aria-hidden="true" />
                  : <InformationCircleIcon className="banner__icon" aria-hidden="true" />}
                <span className="banner__message">{saveBanner.text}</span>
                <button type="button" className="banner__dismiss" onClick={() => setSaveBanner(null)} aria-label="Dismiss">
                  <XMarkIcon aria-hidden="true" />
                </button>
              </div>
            )}
          </div>
        )}
        {/* An SFTP tab needs no service and says nothing about it. Its panel fills the container, so this is above. */}
        {daemonError && tabs.every(isSFTP) && (
          <div className="banner banner--warning" role="alert">
            <ExclamationTriangleIcon className="banner__icon" aria-hidden="true" />
            <span className="banner__message">
              <strong>Unable to connect to session daemon</strong>
              <br />
              {daemonError}
            </span>
            <button type="button" className="banner__action" onClick={retryInit}>
              Retry Connection
            </button>
          </div>
        )}
        <div className="terminal-container">
        {webLinkDead && <LinkNoLongerWorks />}
        {webOtherUser && <UserRefused />}
        {/* Phase 155-03 — WebShareSessionView render branch. Activated when
            the active tab id starts with __websession__. This is the primary
            surface for web-share viewers: TerminalPanel
            connected to the webserver WS (not the loopback relay). relayPort
            is 0 on web-share; wsURL inside WebShareSessionView overrides the
            loopback construction so the sentinel 0 is never used for socket
            connects.

            Phase 168-03 (FIX-03) — per-tab param resolution. A remote-peer
            tab (opened via handleOpenRemoteSession) carries its OWN
            baseURL/capToken on the Tab object; those are read here instead
            of the single mount-stable webParams (RESEARCH Pitfall 3 — reading
            the global webParams for a remote tab would silently reuse the
            FIRST remote session's cap/host for a SECOND one). The app's own
            web-share bootstrap tab (mode==='web', no per-tab baseURL) still
            falls back to webParams, preserving prior behavior. pluginConfig
            is this daemon's own config for the local bootstrap tab. A
            remote tab cannot read the host's /api/plugin-config from the
            app's wails:// origin (the share server deliberately sends no
            CORS response header), so it gets peerPluginConfig: this Mac's
            own web-links toggle and modifier and nothing else (Phase 12
            gap 1, ratified by the user 2026-11-21), and makes no request
            for the host's config. The host still enforces the printed-token
            check and the write capability on every path click. */}
        {!webOtherUser && sessionTabId !== null && sessionTabId.startsWith('__websession__') && (() => {
          const activeWebTab = tabs.find((t) => t.id === sessionTabId)
          // Portty 05-09: never fall back to window.location.origin on the desktop (wails://, the WebSocket throws).
          if (!activeWebTab && mode !== 'web') return null
          // IN-05: a missing peer tab's id is host/id, never a session id to dial.
          const fallbackId = hostlessWebSessionId(sessionTabId)
          if (!activeWebTab && fallbackId === null) return null
          const isRemoteWebTab = activeWebTab?.baseURL !== undefined
          const wsSessionId = activeWebTab?.sessionId ?? webParams.sessionId ?? fallbackId ?? ''
          const wsCapToken = isRemoteWebTab ? (activeWebTab?.capToken ?? '') : (webParams.capToken ?? '')
          const peerHost = activeWebTab?.peerHost
          // Hidden behind one of its previews: mounted and connected, never claiming the grid.
          const display = activePreview ? 'none' : 'flex'
          // Portty 04-06: a peer tab whose connect failed shows only the warning banner.
          if (activeWebTab?.connectFailed) {
            return (
              <div className="terminal-wrapper" id={`tabpanel-${sessionTabId}`} role="tabpanel" style={{ display }}>
                <div className="banner banner--warning" role="status">
                  <ExclamationTriangleIcon className="banner__icon" aria-hidden="true" />
                  <span className="banner__message">
                    {`Couldn't connect to ${shortHost(peerHost ?? '')}. Check that it's awake and signed in to your Tailscale account.`}
                  </span>
                </div>
              </div>
            )
          }
          return (
            // FIX-03 (plan 09) RC-B: WebShareSessionView's flex:1 root (its
            // interactive Hub-modal body class) is inert under the block-context
            // .terminal-container, collapsing to content height (--hub-bg dead
            // band). Wrap in .terminal-wrapper (height:100%; display:flex;
            // flex-direction:column) — the same full-height chain normal
            // terminal tabs use — so flex:1 fills the pane. Fixes both the remote
            // tab and the native web-guest bootstrap tab without touching the
            // shared Hub-modal classes (still used by HubInteractiveModal).
            <div className="terminal-wrapper" id={`tabpanel-${sessionTabId}`} role="tabpanel" style={{ display }}>
              {/* CR-03: key on the session's tab id (host plus session, INPT-04) so
                  React remounts (drops stale plugin-config useState) when
                  the active tab switches to a different remote session,
                  even one with the same id on another Mac; the cap too, so
                  a reconnect after a re-share dials afresh (WR-06). Phase 11:
                  the session's tab id, not the active one, so showing one of
                  its previews never remounts it or closes its socket. */}
              <ErrorBoundary label="web-session" resetKey={sessionTabId} webMode={mode === 'web'}>
              <WebShareSessionView
                key={`${sessionTabId}:${wsCapToken}`}
                sessionId={wsSessionId}
                capToken={wsCapToken}
                baseURL={activeWebTab?.baseURL}
                relayPort={relayPort ?? 0}
                theme={terminalTheme}
                pluginConfig={isRemoteWebTab ? peerPluginConfig : (pluginConfig ?? undefined)}
                remote={isRemoteWebTab}
                // Desktop: the viewer's own font (it must be installed here). Web: the host's, self-fetched.
                // INPT-06: a desktop peer tab keeps its own size under its tab id (removeTabState drops it).
                fontFamily={mode !== 'web' ? terminalFontStack : undefined}
                fontSize={mode !== 'web' && activeWebTab ? fontSizes[activeWebTab.id] ?? terminalFont.size : undefined}
                onFontSizeChange={mode !== 'web' && activeWebTab ? (delta) => handleFontSizeChange(activeWebTab.id, delta) : undefined}
                hostLabel={peerHost ? shortHost(peerHost) : (mode === 'web' ? webHost : undefined)}
                onOtherAccount={mode === 'web' ? () => setWebOtherUser(true) : undefined}
                onShareStopped={peerHost && activeWebTab ? () => dropPeerSession(peerSnapshotHost(activeWebTab)!, wsSessionId) : undefined}
                onSessionEnded={peerHost && activeWebTab ? () => markPeerSessionEnded(peerSnapshotHost(activeWebTab)!, wsSessionId) : undefined}
                beforeReconnect={peerHost ? () => reconnectPeerTab(activeWebTab?.connectHost ?? peerHost, wsSessionId, !!activeWebTab?.sessionEnded) : undefined}
                onReconnectingChange={peerHost ? (on) => setReconnectingHost((h) => (on ? peerHost : h === peerHost ? null : h)) : undefined}
                snapshotHost={peerHost && activeWebTab ? peerSnapshotHost(activeWebTab) : undefined}
                isActive={!activePreview}
                canWrite={mode === 'web' ? webCanWrite : undefined}
                keyboardUp={mode === 'web' ? keyboardUp : undefined}
                onPreview={(ev) => handlePreview(sessionTabId, ev)}
                onSSHLink={mode !== 'web' && peerHost && activeWebTab ? () => void readSaveAsk(activeWebTab.id, wsSessionId, true, shortHost(peerHost)) : undefined}
              />
              </ErrorBoundary>
            </div>
          )
        })()}

        {/* Phase 120-06 — SettingsSheet is Wails-bound (calls
            HasCTDisclosure, GetStartMinimized, etc. on open). In web mode none
            of those RPCs are reachable, so it is never mounted there. The
            Settings surface has no meaning for a web-share viewer (no daemon
            to configure). */}
        {mode !== 'web' && (
          <SettingsSheet
            isOpen={showSettings}
            onClose={() => setShowSettings(false)}
            tailscaleHealth={tailscaleHealth}
            onPluginToggleSideEffect={handlePluginToggleSideEffect}
            onAppearanceChange={setAppearance}
            onTerminalFontChange={setTerminalFont}
            iCloud={iCloud}
            readICloud={readICloud}
            focusICloud={settingsForICloud}
            share={{ active: share.state.active, viewers: share.state.viewers.length, onOpen: share.openSheet }}
          />
        )}
        {/* Phase 22: after the Settings sheet in the DOM, so it is topmost when opened from Settings. */}
        {mode !== 'web' && (
          <ShareDesktopSheet
            open={share.sheetOpen}
            onClose={share.closeSheet}
            tailscaleHealth={tailscaleHealth}
            state={share.state}
            stoppedNotice={share.stoppedNotice}
          />
        )}
        {showEmptyState && (
          <EmptyState onNewSession={() => setShowNewSessionModal(true)} />
        )}
        {relayPort != null && relayPort > 0 &&
          tabs.map((tab) => {
            if (tab.type === 'web-session' || tab.type === 'preview' || tab.type === 'desktop' || tab.type === 'sftp' || tab.type === 'editor') return null
            const isActive = tab.id === activeId
            return (
              <div
                key={tab.sessionId}
                id={`tabpanel-${tab.id}`}
                role="tabpanel"
                className="terminal-wrapper"
                style={{ display: isActive ? 'flex' : 'none' }}
              >
                <ErrorBoundary label="terminal">
                <TerminalPanel
                  sessionId={tab.sessionId}
                  isActive={isActive}
                  relayPort={relayPort}
                  fontFamily={terminalFontStack}
                  initialCols={spawnGridRef.current[tab.sessionId]?.cols}
                  initialRows={spawnGridRef.current[tab.sessionId]?.rows}
                  fontSize={fontSizes[tab.sessionId] ?? terminalFont.size}
                  onFontSizeChange={(delta) => handleFontSizeChange(tab.sessionId, delta)}
                  theme={terminalTheme}
                  pluginConfig={pluginConfig}
                  onWebGLContextLost={handleWebGLContextLost}
                  onRegisterSaver={handleRegisterSaver}
                  onProgressChange={handleProgressChange}
                  onPreview={(ev) => handlePreview(tab.id, ev)}
                  onSSHLink={mode !== 'web' ? () => void readSaveAsk(tab.id, tab.sessionId, false, null) : undefined}
                />
                </ErrorBoundary>
              </div>
            )
          })}
        {/* DVWR-01: a Desktop tab is never a terminal. Its panel stays mounted and connected behind another
            tab: hidden with opacity and inert, never display none, so the video keeps decoding. */}
        {relayPort != null && relayPort > 0 &&
          tabs.map((tab) => {
            if (tab.type !== 'desktop') return null
            const hidden = tab.id !== activeId
            return (
              <div
                key={tab.id}
                id={`tabpanel-${tab.id}`}
                role="tabpanel"
                className={hidden ? 'desktop-tab desktop-tab--hidden' : 'desktop-tab'}
                aria-hidden={hidden || undefined}
                inert={hidden}
              >
                <ErrorBoundary label="desktop">
                  <DesktopTab
                    tab={tab}
                    active={!hidden}
                    onDesktopState={handleDesktopState}
                    onLabel={(l) => handleDesktopLabel(tab.id, l)}
                    onPlaying={(on) => handleDesktopPlaying(tab.id, on)}
                  />
                </ErrorBoundary>
              </div>
            )
          })}
        {/* Phase 30: files are for the Mac app alone, and need no background service, so no relayPort here. */}
        {mode !== 'web' && tabs.map((tab) => {
          if (!tab.sftp) return null
          const hidden = tab.id !== activeId
          const { id, server, port } = sftpNow(tab.sftp)
          return (
            <div
              key={tab.id}
              id={`tabpanel-${tab.id}`}
              role="tabpanel"
              className={hidden ? 'sftp-panel sftp-panel--hidden' : 'sftp-panel'}
              aria-hidden={hidden || undefined}
              inert={hidden}
            >
              <ErrorBoundary label="sftp">
                <SftpTab tab={id} server={server} port={port} state={sftpStates[id]} active={!hidden} asks={turn === 'delete'}
                  app={textApp} edits={rowsOf(tab)} onShowEdits={() => setShowKept(true)}
                  onShowEdit={showEdit} onSettings={() => setShowSettings(true)} says={sftpSays[id]} row={sftpRow?.tab === id ? sftpRow : undefined}
                  onDetails={(row, name, deleted) => setSftpDetails({ tab: id, row, name, deleted })}
                  onOpenFile={(folder, item, how) => openSFTPFile(tab.id, id, folder, item, how)}
                  onAsk={(m) => setSftpAsk((prev) => (m ? { ...m, tab: id } : prev?.tab === id && prev.side === 'server' ? null : prev))} />
              </ErrorBoundary>
            </div>
          )
        })}
        {/* Phase 31: an editor stays mounted behind other tabs, or its undo is gone. */}
        {mode !== 'web' && tabs.map((tab) => {
          if (!tab.edit) return null
          const hidden = tab.id !== activeId
          const { first, text, copy } = tab.edit
          const asked = dialogOpen || turn !== undefined // under any dialog it takes no keys: they would go into the server's file
          const now = edits.find((e) => e.id === first.id) ?? first
          return (
            <div
              key={tab.id}
              id={`tabpanel-${tab.id}`}
              role="tabpanel"
              className={hidden ? 'sftp-panel sftp-panel--hidden' : 'sftp-panel'}
              aria-hidden={hidden || undefined}
              inert={hidden || asked}
            >
              <ErrorBoundary label="editor">
                <RemoteEditor edit={now} text={text} copy={copy} sftp={sftpStates[now.tab]} active={!hidden && !asked}
                  onWord={(word) => setEditWords((prev) => ({ ...prev, [tab.id]: word }))}
                  onKeep={(keep) => { if (keep) editKeepsRef.current[tab.id] = keep; else delete editKeepsRef.current[tab.id] }} />
              </ErrorBoundary>
            </div>
          )
        })}
        {(() => {
          // Only the visible preview renders (11-CONTEXT: a slow parser must never run for a background tab).
          const entry = activeId !== null ? previews.find((e) => e.tabId === activeId) : undefined
          return entry ? <PreviewPanel key={entry.tabId} entry={entry} webMode={mode === 'web'} autoFocus={focusPreview === entry.tabId} /> : null
        })()}
        </div>
      </div>
      </div>{/* end app__row */}

      {/* Portty 04-05: the one Share popover, for the active local session only
          (a peer tab's id matches no local session). */}
      {(() => {
        const session = sharePopoverOpen ? sessions.find((s) => s.id === activeId) : undefined
        return session ? (
          <SharePopover
            sessionId={session.id}
            sessionName={session.name || 'shell'}
            shared={!!session.webEnabled}
            anchor={shareButtonRef.current}
            popoverId={SHARE_POPOVER_ID}
            tailscaleOff={tailscaleOff}
            tailscaleDomain={tailscaleHealth?.domain ?? ''}
            server={session.ssh?.server}
            serverChanged={session.ssh?.shareStopped}
            onClose={closeSharePopover}
            onSharedChange={setSessionWebEnabled}
          />
        ) : null
      })()}

      {(() => {
        const target = sessions.find((s) => s.id === endSessionTarget)
        return (
          <RegenerateKeyModal
            isOpen={!!target}
            titleId="end-session-title"
            title={`End “${target?.name || 'shell'}”?`}
            body={
              <>
                {target && isDisconnected(target)
                  ? "The tab and its history will be removed. This can't be undone."
                  : target?.ssh
                  ? `The connection to ${target.ssh.server} will close and programs running in it may stop. This can't be undone.`
                  : "The shell and everything running in it will stop. This can't be undone."}
                {target?.webEnabled && (
                  <span className="end-session__note">Anyone attached from another Mac or a browser will be disconnected.</span>
                )}
              </>
            }
            confirmLabel="End Session"
            actingLabel="Ending…"
            cancelLabel="Cancel"
            destructive
            onConfirm={async () => {
              await endSession(endSessionTarget!)
              setEndSessionTarget(null)
            }}
            onCancel={() => setEndSessionTarget(null)}
          />
        )
      })()}

      {asking?.question && turn === 'sign-in' && (
        <SftpSignInDialog
          key={`${asking.id} ${asking.question.id}`}
          server={asking.server}
          question={asking.question}
          onAnswer={(ok, answer) => void AnswerSFTPQuestion(asking.id, asking.question!.id, ok, answer)}
        />
      )}
      {asking?.conflict && turn === 'conflict' && (
        <ConflictDialog
          key={`${asking.id} ${asking.conflict.id}`}
          conflict={asking.conflict}
          onAnswer={(action, all) => void AnswerSFTPConflict(asking.id, asking.conflict!.id, action, all)}
        />
      )}
      {askingEdit && (
        <EditQuestionDialog
          key={`${askingEdit.tab.id} ${askingEdit.question.id}`}
          ask={uploadAsk(askingEdit.name, askingEdit.question)}
          problem={answerProblem(askingEdit.problem)}
          busy={askingEdit.busy}
          onAnswer={(action) => void answerEdit(askingEdit.tab, askingEdit.id, askingEdit.question, action)}
        />
      )}
      {keptAsk && turn === 'open' && (
        <EditQuestionDialog
          key={`open ${keptAsk.id}`}
          ask={openAsk(keptAsk.name, keptAsk.kept)}
          problem=""
          busy={false}
          onAnswer={(action) => { keptAsk.answer(action); setKeptAsk(null) }}
        />
      )}
      {closingTab && !otherDialog && !sftpClose && (
        <EditQuestionDialog
          key={`${closingTab.id} ${editClose!.word} ${editClose!.up} ${editClose!.unsafe}`}
          ask={closeAsk(closingTab.name, closingTab.edit!.first.server, editClose!)}
          problem=""
          busy={false}
          onAnswer={(action) => void answerClose(closingTab, action)}
        />
      )}
      {showKept && !showQuitModal && <KeptEditsDialog edits={edits.filter((e) => e.tab === '' || (e.app && e.state === 'failed' && !e.missing))} onUpload={(e) => void uploadKept(e)} onClose={() => setShowKept(false)} />}
      {sftpDetails && !sftpClose && !showQuitModal && <TransferDetailsDialog {...sftpDetails} onClose={() => setSftpDetails(null)} />}
      {sftpAsk && ('move' in sftpAsk
        ? <MoveDialog {...sftpAsk} isOpen={!sftpClose && !showQuitModal} onClose={() => setSftpAsk(null)} />
        : <PermissionsDialog {...sftpAsk} isOpen={!sftpClose && !showQuitModal} onClose={() => setSftpAsk(null)} />)}
      <RegenerateKeyModal
        isOpen={sftpClose !== null && !showQuitModal && restartPrompt === 0}
        titleId="close-sftp-title"
        title={`Close “${sftpClose?.name}”?`}
        body={sftpClose && [
          ...(sftpClose.unfinished === 0 ? [] : [`${sftpClose.unfinished === 1
            ? "1 transfer isn't finished. Closing the tab cancels it."
            : `${sftpClose.unfinished.toLocaleString()} transfers aren't finished. Closing the tab cancels them.`} Files already copied stay.`]),
          ...closeLines(sftpClose.edits),
        ].map((line, i) => <span key={i} className="edits-line">{line}</span>)}
        confirmLabel={sftpClose?.unfinished ? 'Cancel Transfers and Close' : 'Close Tab'}
        actingLabel="Closing…"
        cancelLabel="Keep Open"
        destructive={!!sftpClose && sftpClose.unfinished + sftpClose.edits.unsafe > 0}
        onConfirm={async () => {
          const { id, sftp, name, edits } = sftpClose!
          if (!(await closeEditors(id, edits.unkept))) return leaveSFTP(id, sftp, name)
          await within(6000, CloseSFTPTab(sftp), undefined) // Go takes at most 4 s
          removeSFTPTab(id, sftp)
        }}
        onCancel={() => setSftpClose(null)}
      />

      {/* Portty 28: connections exist only in the Mac app. A cancelled delete leaves focus on its row. */}
      {mode !== 'web' && sheet && (
        <ConnectionSheet
          initial={sheet.initial}
          initialErrors={sheet.errors}
          deleted={!!connections && connections.savedStatus !== 'unreadable' && !inSheet}
          apart={!!inSheet?.state}
          shared={!!iCloud?.on && !inSheet?.state}
          onSaved={() => {
            setSheet(null)
            void readConnections()
          }}
          onClose={() => setSheet(null)}
        />
      )}

      {mode !== 'web' && (() => {
        const running = sessions.filter((s) => s.ssh?.connectionId === deleteTarget?.id).length
        const sftpOpen = tabs.filter((t) => t.sftp?.rowKey === `saved:${deleteTarget?.id}`).length
        const saved = deleteSaved?.id === deleteTarget?.id ? deleteSaved?.saved : undefined
        const state = (connections?.saved.find((c) => c.id === deleteTarget?.id) ?? deleteTarget)?.state // it can change under the question
        const known = !!state || !!iCloud // until Go's first answer nobody can say what a delete does on the other Macs
        const sync = state ? 'off' : iCloud?.on ? 'on' : iCloud?.ever ? 'ever' : 'off'
        const signIns = { sync, status: saved?.status ?? 'reading', kinds: saved?.kinds ?? [], synced: saved?.syncedKinds ?? [] } as const
        return (
          <RegenerateKeyModal
            isOpen={!!deleteTarget}
            titleId="delete-connection-title"
            title={`Delete “${deleteTarget?.displayName}”?`}
            body={
              <>
                {known ? deleteBody(signIns) : 'Checking…'}
                {running > 0 && (
                  <span className="end-session__note">
                    {running === 1
                      ? '1 session to this server is running. It stays open until it ends.'
                      : `${running} sessions to this server are running. They stay open until they end.`}
                    {" If one loses its connection, it can't reconnect."}
                  </span>
                )}
                {sftpOpen > 0 && (
                  <span className="end-session__note">
                    {sftpOpen === 1
                      ? "An SFTP tab to this server is open. It stays open, but it can't reconnect."
                      : `${sftpOpen} SFTP tabs to this server are open. They stay open, but they can't reconnect.`}
                  </span>
                )}
                {deleteEdits.map((line, i) => <span key={i} className="end-session__note">{line}</span>)}
              </>
            }
            confirmLabel="Delete Connection"
            confirmDisabled={!known}
            actingLabel="Deleting…"
            cancelLabel="Cancel"
            destructive
            onConfirm={async () => {
              const { id } = deleteTarget!
              const reason = await DeleteConnection(id, deleteTold(signIns))
              if (['changed', 'icloud', 'keychain'].includes(reason)) {
                setDeleteSaved({ id, saved: await SavedSignIn(id) }) // the question names what is there now
                throw new Error(reason === 'changed' ? ICLOUD_CHANGED : "Couldn't delete the connection: its saved sign-in couldn't be removed from the Keychain. Unlock the Keychain, then try again.")
              }
              if (reason) throw new Error(`Couldn't delete the connection: ${reason}. Fix that, then try again.`)
              await readConnections()
              setDeleteTarget(null)
            }}
            onCancel={() => {
              focusAfterDeleteRef.current = null
              setDeleteTarget(null)
            }}
          />
        )
      })()}

      {showNewSessionModal && (
        <NewSessionModal
          isOpen={showNewSessionModal}
          onConfirm={async (workDir) => {
            await createTab(workDir)
            setShowNewSessionModal(false)
          }}
          onClose={() => setShowNewSessionModal(false)}
        />
      )}

      {/* One modal at a time: never under the restart dialog (UPGR-05). */}
      {showQuitModal && restartPrompt === 0 && (
        <QuitConfirmModal
          isOpen={showQuitModal}
          sessions={quitSessions}
          sharing={share.state.active}
          transfers={quitTransfers}
          edits={quitEdits}
          onQuitGUI={() => { setShowQuitModal(false); void QuitGUIOnly() }}
          onQuitAll={() => { setShowQuitModal(false); void QuitAll() }}
          onCancel={() => setShowQuitModal(false)}
        />
      )}

      {/* DEBT-08: Not Now (focused first, Esc) keeps the old daemon for this launch. */}
      <RegenerateKeyModal
        isOpen={restartPrompt !== 0}
        titleId="daemon-restart-title"
        title="Update Portty's background service?"
        body={
          (restartMoveFailed ? "Portty couldn't move your sessions to the new version. They're still running on the old version. " : '') +
          (restartPrompt < 0 ? 'Sessions may be running. Restarting ends them.'
            : restartPrompt === 1 ? '1 session is running. Restarting ends it.'
              : `${restartPrompt} sessions are running. Restarting ends them.`)
        }
        confirmLabel="Restart Now"
        actingLabel="Restarting…"
        cancelLabel="Not Now"
        destructive
        onConfirm={async () => {
          await AnswerDaemonRestart(true)
          setRestartPrompt(0)
        }}
        onCancel={() => { setRestartPrompt(0); void AnswerDaemonRestart(false) }}
      />

      {/* Phase 22: the last modal in the DOM, so a knock is topmost over every sheet and confirm. */}
      {mode !== 'web' && <AdmitSheet pending={share.state.pending} />}
    </div>
  )
}

export default App
