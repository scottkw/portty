import React, { useCallback, useEffect, useImperativeHandle, useLayoutEffect, useRef, useState } from 'react'
import {
  ArrowPathIcon,
  ClipboardDocumentCheckIcon,
  ClipboardIcon,
  ClockIcon,
  ArrowsPointingOutIcon,
  ArrowsRightLeftIcon,
  ComputerDesktopIcon,
  CursorArrowRaysIcon,
  ExclamationTriangleIcon,
  EyeIcon,
  EyeSlashIcon,
  HandRaisedIcon,
  InformationCircleIcon,
  LockClosedIcon,
  LockOpenIcon,
  MoonIcon,
  NoSymbolIcon,
  PlayIcon,
  SignalIcon,
  SignalSlashIcon,
  SpeakerXMarkIcon,
  StopIcon,
  UserIcon,
  WindowIcon,
} from '@heroicons/react/24/outline'
import {
  CLIP_MAX_BYTES,
  clipByteLength,
  createDesktopClient,
  defaultGuestMode,
  type ClientStatus,
  type ClipOutcome,
  type DesktopClientOptions,
  type DesktopControlMsg,
  type DesktopClient,
  type DesktopLeaseMsg,
  type DesktopStateMsg,
  type DesktopSurfaceMsg,
  type DesktopUnlockMsg,
  type MacShortcuts,
} from '../lib/desktopClient'
import { HINT_KEY, LINE_PX, createDesktopInput, type DesktopInput, type ReleaseReason } from '../lib/desktopInput'
import { FIT, MIN_ZOOM, actualSizeScale, edgePanVelocity, panBy, videoTransform, zoomAround, zoomedRect, type ZoomState } from '../lib/desktopCoords'
import { reloadIfHostUpgraded } from '../lib/hostVersion'
import { isPhone, usePhone } from '../lib/phoneQuery'
import { PASTE_NOTICES as HOME_PASTE_WORDS, type HomeClipboard } from '../lib/controlMode'
import { UserRefused } from './UserRefused'
import { DesktopCopyPopover, DesktopPastePopover } from './DesktopClipboardPopover'
import { DEFAULT_RELEASE_CHORD, DesktopControlBar, SWITCH_TIMEOUT_MS, type ControlMode, type SurfacePick } from './DesktopControlBar'
import { DesktopPhoneLayer } from './DesktopPhoneLayer'
import { DesktopUnlockPanel } from './DesktopUnlockPanel'
import {
  SOUND_HINT,
  SOUND_HINT_MS,
  SOUND_HINT_PHONE,
  SOUND_PLAY_REJECTED,
  SOUND_PLAY_REJECTED_PHONE,
  SOUND_UNAVAILABLE_NOTICE,
  type SoundNotice,
} from './DesktopSoundButton'
import * as copy from '../lib/shareDesktopCopy'

const TITLE = 'Portty Desktop'

export interface VideoRect {
  x: number
  y: number
  width: number
  height: number
}

/**
 * Where the picture sits inside the video element under object-fit: contain,
 * in CSS pixels. Phase 20 normalises pointer coordinates against this rect so
 * a click on the black letterbox is not a click on the desktop. Zero when
 * either size is unknown.
 */
export function videoContentRect(elementWidth: number, elementHeight: number, videoWidth: number, videoHeight: number): VideoRect {
  if (elementWidth <= 0 || elementHeight <= 0 || videoWidth <= 0 || videoHeight <= 0) {
    return { x: 0, y: 0, width: 0, height: 0 }
  }
  const scale = Math.min(elementWidth / videoWidth, elementHeight / videoHeight)
  const width = videoWidth * scale
  const height = videoHeight * scale
  return { x: (elementWidth - width) / 2, y: (elementHeight - height) / 2, width, height }
}

type Icon = React.ComponentType<React.SVGProps<SVGSVGElement>>
export type CardKey =
  | 'connecting' | 'needs_permission' | 'awaiting_approval' | 'display_asleep' | 'capture_paused'
  | 'tap' | 'unreachable' | 'token_rejected' | 'desktop_off'

// Copy is 19-UI-SPEC's Copywriting Contract, word for word. Nothing here is
// rendered from the wire: the server picks a key by enum, never supplies text.
const CARDS: Record<CardKey, { Icon: Icon; heading: string; body: string }> = {
  connecting: {
    Icon: ComputerDesktopIcon,
    heading: 'Connecting…',
    body: 'Waiting for the first picture from your Mac. If your browser asks to find devices nearby, choose Allow.',
  },
  needs_permission: {
    Icon: ExclamationTriangleIcon,
    heading: 'Needs permission',
    body: "Portty doesn't have permission to show this Mac's screen. On the Mac, open Portty, go to Settings, then Sharing, and choose Set Up Permissions.",
  },
  awaiting_approval: {
    Icon: ClockIcon,
    heading: 'Waiting for approval at the Mac',
    body: "macOS is asking someone at the Mac to approve Portty's screen access. The picture comes back once it is approved.",
  },
  display_asleep: {
    Icon: MoonIcon,
    heading: 'Display asleep',
    body: "The Mac's display is off. The picture comes back when it wakes.",
  },
  capture_paused: {
    Icon: ExclamationTriangleIcon,
    heading: 'Desktop paused',
    body: "Portty stopped showing this Mac's screen after repeated errors. On the Mac, open Portty, go to Settings, then Sharing, and run Test Capture.",
  },
  tap: {
    Icon: PlayIcon,
    heading: 'Tap to start',
    body: 'Your browser needs a tap to start the picture.',
  },
  unreachable: {
    Icon: SignalSlashIcon,
    heading: "Can't reach this Mac",
    body: "Check that it's awake and on your tailnet. This page keeps trying.",
  },
  token_rejected: {
    Icon: ExclamationTriangleIcon,
    heading: 'This desktop link no longer works',
    body: 'The link is incomplete or has been replaced. On the Mac, open Portty, go to Settings, then Sharing, and use Copy Link under Desktop.',
  },
  desktop_off: {
    Icon: ComputerDesktopIcon,
    heading: 'Desktop sharing is off on this Mac',
    body: "Turn on Always-available desktop in Portty's Settings, under Sharing, then copy the link from there.",
  },
}

/** The guest page's cards (22-UI-SPEC Surface 6); the words are shareDesktopCopy's and `mac` is set as text. */
type GuestCardKey = 'guest_waiting' | 'guest_denied' | 'guest_timeout' | 'guest_revoked' | 'guest_replaced' | 'guest_ended' | 'guest_link' | 'guest_connecting' | 'guest_unreachable'
const guestCards = (mac: string): Record<GuestCardKey, { Icon: Icon; heading: string; body: string }> => ({
  guest_waiting: { Icon: ClockIcon, heading: copy.guestWaitingHeading(mac), body: copy.GUEST_CARD_WAITING_BODY },
  guest_denied: { Icon: NoSymbolIcon, heading: copy.GUEST_CARD_NOT_ADMITTED, body: copy.GUEST_CARD_DENIED_BODY },
  guest_timeout: { Icon: ClockIcon, heading: copy.GUEST_CARD_NOT_ADMITTED, body: copy.GUEST_CARD_TIMEOUT_BODY },
  guest_revoked: { Icon: NoSymbolIcon, heading: copy.GUEST_CARD_REVOKED, body: copy.GUEST_CARD_REVOKED_BODY },
  guest_replaced: { Icon: ComputerDesktopIcon, heading: copy.GUEST_CARD_REPLACED, body: copy.GUEST_CARD_REPLACED_BODY },
  guest_ended: { Icon: StopIcon, heading: copy.GUEST_CARD_ENDED, body: copy.GUEST_CARD_ENDED_BODY },
  guest_link: { Icon: ExclamationTriangleIcon, heading: copy.GUEST_CARD_LINK, body: copy.GUEST_CARD_LINK_BODY },
  guest_connecting: { Icon: ComputerDesktopIcon, heading: copy.GUEST_CARD_CONNECTING, body: copy.guestConnectingBody(mac) },
  guest_unreachable: { Icon: SignalSlashIcon, heading: copy.GUEST_CARD_UNREACHABLE, body: copy.GUEST_CARD_UNREACHABLE_BODY },
})
/** The guest cards that offer Reload Page. */
const GUEST_RELOAD: ReadonlySet<GuestCardKey> = new Set<GuestCardKey>(['guest_timeout', 'guest_replaced', 'guest_unreachable'])
const GUEST_FINAL_CARDS = {
  denied: 'guest_denied',
  admit_timeout: 'guest_timeout',
  revoked: 'guest_revoked',
  replaced: 'guest_replaced',
  share_ended: 'guest_ended',
  token_invalid: 'guest_link',
} as const

/** The short host name: the first DNS label of the page's own host. */
const isGuestCard = (k: CardKey | GuestCardKey): k is GuestCardKey => k.startsWith('guest_')

const macLabel = (hostname: string): string => hostname.split('.')[0] || hostname

/** What the host shell may do to a viewer in control mode (Task 3 fills the handle). */
export interface DesktopControlHandle {
  releaseAll(): void
  releaseKeyboard(): void
  notify(text: string, kind: 'status' | 'alert', dwell?: number): void
}

/** What a host may replace on a card: its words, and the label of its one action. */
export interface CardOverride {
  heading: string
  body: string
  action?: string
}

/** A card the host shell shows over every client card (the app's Local Network card). Its actions sit outside the live region. */
export interface HostCard {
  heading: string
  body: string
  actions: { label: string; onClick: () => void }[]
}

/** The page's own button on a card, when the host gives none. Only the unreachable card has one. */
const DEFAULT_ACTIONS: Partial<Record<CardKey, string>> = { unreachable: 'Reload Page' }

const STATE_CARDS: Partial<Record<DesktopStateMsg['state'], CardKey>> = {
  needs_permission: 'needs_permission',
  awaiting_approval: 'awaiting_approval',
  display_asleep: 'display_asleep',
  capture_paused: 'capture_paused',
}

const HINT_ID = 'desktop-stage-hint'
/** After a Portty unlock the daemon's by_portty message is expected this soon after the state flips; later, the Mac was unlocked at its keyboard. */
const UNLOCK_WAIT_MS = 1500
const UNLOCKED_BY_PORTTY = 'Mac unlocked. It will lock again after you disconnect.'
// Surface 3: every viewer's clicks and keys are dropped while the Mac is locked; the viewer says so instead of letting typing do nothing.
const BLOCKED_GUEST = 'Clicks and typing are off while this Mac is locked.'
const BLOCKED_OWN = `${BLOCKED_GUEST} Use Unlock This Mac to enter the password.`
/** After the first notice of a lock episode, no more often than this while the user keeps typing. */
const BLOCKED_REPEAT_MS = 10000
const SURFACE_FALLBACKS: Record<string, string | undefined> = {
  window_closed: 'The shared window closed; showing the main display',
  display_gone: 'The shared display disconnected; showing the main display',
}
/** "Someone is using this Mac" stays up at least this long, so a hand on the trackpad cannot make it flicker. */
const PHYSICAL_MIN_MS = 2000
const CHIP_SHOW_MS = 3000
const CHIP_FADE_MS = 150
/** A transfer that takes longer than this shows Copying from the Mac… or Sending to the Mac… until it ends. */
export const CLIP_SLOW_MS = 400
/** One Zoom In / Zoom Out step (bar buttons, Cmd+ and Cmd-). */
export const ZOOM_STEP = 1.25
/** A pinch's wheel deltaY to a zoom factor: exp(-deltaY * rate). */
const PINCH_RATE = 0.01
/** Shown the first time a page load zooms above Fit, so panning is findable. */
export const PAN_HINT = 'Move to an edge or Option-scroll to look around.'
let panHintShown = false

// Notice copy is 20-UI-SPEC Surface C word for word. Every string is fixed here; the wire only picks one.
/** "Ctrl+Option+Cmd+Return" as the screen reader hears it: "Control, Option, Command and Return". */
const chordWords = (chord: string): string => {
  const w = chord.split('+').map((k) => ({ Ctrl: 'Control', Cmd: 'Command' })[k as 'Ctrl' | 'Cmd'] ?? k)
  return `${w.slice(0, -1).join(', ')} and ${w[w.length - 1]}`
}
const RELEASE_CHORD_HINT = 'Typing goes to the Mac. To give the keyboard back, press Ctrl+Option+Cmd+Return.'
const WINDOW_CHIPS = {
  raise_failed: { Icon: ExclamationTriangleIcon, text: "Couldn't bring the window to the front. Click the picture to try again." },
  minimized: { Icon: WindowIcon, text: 'The shared window is minimized. Click the picture to bring it back.' },
} as const
/** The daemon put this viewer below its quality floor (23-UI-SPEC Surface 4). No setting, no sharpening indicator. */
const SLOW_CHIP = { Icon: SignalIcon, text: 'Slow connection. The picture may freeze.' }
const ACCESSIBILITY_CHIP = {
  Icon: ExclamationTriangleIcon,
  text: 'Control needs Accessibility. On the Mac, allow Portty in Privacy & Security.',
}
/** Releases the viewer did not choose and that the user can be told about (a user's own blur says nothing). */
const HELD_NOTICE: ReadonlySet<ReleaseReason> = new Set<ReleaseReason>(['lock', 'surface', 'disconnect', 'channel'])

interface Notice {
  id: number
  Icon: React.ComponentType<React.SVGProps<SVGSVGElement>>
  text: string
  dwell: number
  alert?: boolean
  /** Stays until a newer notice replaces it (a transfer in flight); dwell is ignored. */
  persistent?: boolean
}

// Clipboard notices are 20-UI-SPEC Surface B and C word for word. Every string is fixed here.
type NoticeSpec = Omit<Notice, 'id'>
const COPY_NOTICES: Partial<Record<ClipOutcome, NoticeSpec>> = {
  ok: { Icon: ClipboardDocumentCheckIcon, text: 'Copied from Mac', dwell: 3000 },
  concealed: {
    Icon: EyeSlashIcon,
    text: "The Mac's clipboard holds a hidden item (password manager); not copied",
    dwell: 5000,
  },
  empty: { Icon: ClipboardIcon, text: "The Mac's clipboard has no text", dwell: 3000 },
  waiting_approval: {
    Icon: ClockIcon,
    text: "Waiting for approval at the Mac. macOS is asking before Portty reads its clipboard.",
    dwell: 5000,
  },
  too_large: { Icon: ExclamationTriangleIcon, text: "The Mac's clipboard text is too large to copy (limit 1 MB)", dwell: 5000 },
}
const COPY_FAILED: NoticeSpec = { Icon: ExclamationTriangleIcon, text: "Couldn't copy from the Mac. Try again.", dwell: 5000, alert: true }
const PASTE_NOTICES: Partial<Record<ClipOutcome, NoticeSpec>> = {
  ok: { Icon: ClipboardDocumentCheckIcon, text: "Sent to the Mac's clipboard; press ⌘V", dwell: 5000 },
  empty: { Icon: ClipboardIcon, text: 'Your clipboard has no text', dwell: 3000 },
  too_large: { Icon: ExclamationTriangleIcon, text: 'Your clipboard text is too large to send (limit 1 MB)', dwell: 5000 },
}
const PASTE_CONCEALED: NoticeSpec = { Icon: ExclamationTriangleIcon, text: HOME_PASTE_WORDS.concealed, dwell: 5000 }
const PASTE_FAILED: NoticeSpec = { Icon: ExclamationTriangleIcon, text: "Couldn't send to the Mac. Try again.", dwell: 5000, alert: true }

/** The two Sound failure notices (23-UI-SPEC Surface 1); the phone's words say Tap. */
function soundNoticeSpec(kind: SoundNotice, phone: boolean): NoticeSpec {
  const text = kind === 'unavailable' ? SOUND_UNAVAILABLE_NOTICE : phone ? SOUND_PLAY_REJECTED_PHONE : SOUND_PLAY_REJECTED
  return { Icon: ExclamationTriangleIcon, text, dwell: 5000, alert: true }
}

export type { ControlMode }

/** Safari with storage blocked throws on the property read itself; the setting then reads as off. */
function safeStorage(): Storage | null {
  try {
    return window.localStorage
  } catch {
    return null
  }
}

interface KeyboardApi {
  lock?: (codes?: string[]) => Promise<void>
  unlock?: () => void
}
/** navigator.keyboard (Chrome, Edge); absent in Safari and Firefox. */
function keyboardApi(): KeyboardApi | undefined {
  return (navigator as Navigator & { keyboard?: KeyboardApi }).keyboard
}

export interface DesktopViewProps {
  /** Phase 20 normalises pointer coordinates against this rect. */
  onVideoRect?: (r: VideoRect) => void
  /** View Only or Control; the bar (20-07) owns the choice. Control is the default, and View Only is not remembered. */
  controlMode?: ControlMode
  /** A bar menu, popover or dialog is open: everything held is released and the keyboard is given back. */
  menuOpen?: boolean
  /** Told when the viewer's ability to control, or its keyboard capture, changes. */
  onControlChange?: (c: { available: boolean; captured: boolean }) => void
  /** Ctrl+Option+Cmd+Return was pressed: the host moves focus to its Control segment. */
  onReleaseChord?: () => void
  /** Reload Page; a Home Screen web app has no browser reload. Defaults to location.reload. */
  onReload?: () => void
  /**
   * Phase 21-08, the Portty app's Desktop tab embeds this view. Every prop below is optional and its
   * default leaves the /desktop/ page as Phase 20 built it.
   * Connection options for createDesktopClient (the loopback transport and its hooks); read once at mount.
   */
  clientOptions?: DesktopClientOptions
  /** Inside a tab: no page title, no splash removal, and the root is contained by the tab, not fixed to the window. No Swap: it is Mac to Mac. */
  embedded?: boolean
  /** The client, once created, and null when it is torn down. */
  onClient?: (c: DesktopClient | null) => void
  /** Every status the client reports. */
  onStatus?: (s: ClientStatus) => void
  /** The Mac's last state message; null when the connection that sent it is gone. */
  onDesktopState?: (s: DesktopStateMsg | null) => void
  /** Per-card words and action label, merged over the page's copy (the app's wording has no link, page or browser). */
  cards?: Partial<Record<CardKey, CardOverride>>
  /**
   * Where Paste to Mac reads the viewer's clipboard. The app passes its Go bridge, which refuses concealed
   * pasteboard items; without it the page uses navigator.clipboard.
   */
  readClipboard?: () => Promise<HomeClipboard>
  /** A card that wins over every client card. */
  hostCard?: HostCard | null
  /** The host stopped the client (a hidden window): shows the Reconnecting chip until the host clears it. */
  paused?: boolean
  /**
   * The app tab's playing indicator (23-08): true while this viewer's sound is on and connected; false on mute,
   * on disconnect (a hidden-window pause included) and on unmount.
   */
  onSound?: (on: boolean) => void
  /** True while a picture shows and no card covers it. */
  onPicture?: (has: boolean) => void
  /** True when the stage has the keyboard (the user clicked or tabbed onto it), false when it goes. */
  onCaptureChange?: (captured: boolean) => void
  /** The bar's View Only or Control choice, reported at mount and on every change. */
  onModeChange?: (mode: ControlMode) => void
  /** What the host shell may do in control mode: release keys, give the keyboard back, show a notice. */
  controlRef?: React.Ref<DesktopControlHandle>
  /** The host shows who owns the keyboard itself, so the two capture notices (Typing goes to the Mac, Typing stays on this device) never render. */
  hideCaptureNotices?: boolean
  /** The release chord the page names in its hint and the Control tooltip; the app's differs from the browser viewer's. */
  releaseChord?: string
  /**
   * Phase 22-07: the guest page (the share server's own socket, Admit, grants that change live).
   * Absent, it follows the path: /desktop/guest/ is guest mode.
   */
  guest?: boolean
}

/**
 * Phase 19-06 — the /desktop/ viewer root. Owns one DesktopClient and one
 * <video> for the life of the page; no Wails imports. Phase 20-06 wraps the
 * video in the stage, which owns every pointer and key listener of a viewer
 * that may control the Mac; a phone, and a viewer without the control right,
 * stays the view-only page.
 */
export function DesktopView({
  onVideoRect,
  onReload,
  controlMode = 'control',
  menuOpen = false,
  onControlChange,
  onReleaseChord,
  clientOptions,
  embedded = false,
  onClient,
  onStatus,
  onDesktopState,
  cards,
  hostCard = null,
  readClipboard,
  paused: hostPaused = false,
  onSound,
  onPicture,
  onCaptureChange,
  onModeChange,
  controlRef,
  hideCaptureNotices = false,
  releaseChord = DEFAULT_RELEASE_CHORD,
  guest: guestProp,
}: DesktopViewProps = {}): React.ReactElement {
  const guest = guestProp ?? defaultGuestMode(window.location)
  const mac = macLabel(window.location.hostname)
  const rootRef = useRef<HTMLDivElement>(null)
  const controlSegRef = useRef<HTMLButtonElement>(null)
  const videoRef = useRef<HTMLVideoElement>(null)
  const stageRef = useRef<HTMLDivElement>(null)
  const inputRef = useRef<HTMLTextAreaElement>(null)
  const dotRef = useRef<HTMLDivElement>(null)
  const inputCtl = useRef<DesktopInput | null>(null)
  const rectCb = useRef(onVideoRect)
  rectCb.current = onVideoRect
  const chordCb = useRef(onReleaseChord)
  chordCb.current = onReleaseChord
  const changeCb = useRef(onControlChange)
  changeCb.current = onControlChange
  const optionsRef = useRef(clientOptions)
  const clientCb = useRef(onClient)
  clientCb.current = onClient
  const statusCb = useRef(onStatus)
  statusCb.current = onStatus
  const stateCb = useRef(onDesktopState)
  stateCb.current = onDesktopState
  const pictureCb = useRef(onPicture)
  pictureCb.current = onPicture
  const captureCb = useRef(onCaptureChange)
  captureCb.current = onCaptureChange
  const modeCb = useRef(onModeChange)
  modeCb.current = onModeChange
  const hideCaptureRef = useRef(hideCaptureNotices)
  hideCaptureRef.current = hideCaptureNotices
  const capturedRef = useRef(false)
  const noticeSeq = useRef(0)

  // Phase 21-10: on a phone (and only there) the touch layer replaces Phase 20's controller.
  const phoneMode = usePhone()
  const [phoneClient, setPhoneClient] = useState<DesktopClient | null>(null)
  const [phoneRights, setPhoneRights] = useState<{ control: boolean; surface: boolean; clipboard: boolean } | null>(null)
  const [status, setStatus] = useState<ClientStatus>({ kind: 'connecting' })
  const [desk, setDesk] = useState<DesktopStateMsg | null>(null)
  const [viewers, setViewers] = useState<number | null>(null)
  // Guest mode: where this connection stands at Admit. Null until the share server says, and again after a drop.
  const [admission, setAdmission] = useState<'waiting' | 'admitted' | null>(null)
  // Who holds the lease (guests and own-account controllers), and whether physical input at the Mac has held it for the 2 s minimum.
  const [lease, setLease] = useState<DesktopLeaseMsg | null>(null)
  const [someoneUsing, setSomeoneUsing] = useState(false)
  const prevClipboard = useRef(false)
  const [hasFrame, setHasFrame] = useState(false)
  // The server hello offered sound (23-06). Without it no Sound item is shown at all.
  const [hasAudio, setHasAudio] = useState(false)
  // The server hello carried caps unlock 1 (own-account viewers only; 23-04). Without it the Unlock panel is not in the DOM.
  const [hasUnlock, setHasUnlock] = useState(false)
  // The Mac's reported shortcuts for Send Keys (Phase 25); null is a Mac that reports none, so today's chords.
  const [shortcuts, setShortcuts] = useState<MacShortcuts | null>(null)
  // The daemon's last unlock message for this lock episode. The viewer keeps no counters of its own.
  const [unlockMsg, setUnlockMsg] = useState<DesktopUnlockMsg | null>(null)
  const wasLocked = useRef(false)
  const lockedSeen = useRef(false)
  // When a by_portty unlock message arrived before the state flip, and the timer that waits for one after it.
  const byPorttyAt = useRef(0)
  const flipTimer = useRef<ReturnType<typeof setTimeout> | null>(null)
  // The Phase 20 capture notice is suppressed once, so Mac unlocked stays readable.
  const suppressCapture = useRef(false)
  // The lock episode counts up each time the Mac locks; the blocked-input notice shows once per episode, then at most every 10 s.
  const lockEpisode = useRef(0)
  const blockedShown = useRef({ episode: 0, at: 0 })
  // Sound is on for this viewer. Not remembered: every page load starts muted.
  const [soundOn, setSoundOn] = useState(false)
  // The phone's Unlock field has focus: the bar slot is empty so the panel is the only thing above the keyboard.
  const [unlockFocused, setUnlockFocused] = useState(false)
  // The one-time Sound hint has been shown (or its moment passed) in this page load.
  const hintDone = useRef(false)
  const hintId = useRef(0)
  const wasFailed = useRef(false)
  // The daemon says this viewer is below its quality floor. It belongs to one connection, so a lost connection clears it.
  const [slow, setSlow] = useState(false)
  const [needsTap, setNeedsTap] = useState(false)
  const [chipPhase, setChipPhase] = useState<'gone' | 'shown' | 'fading'>('gone')
  // The viewer may control the Mac (the hello grants it and this is not a phone). The keyboard is not
  // captured until a click gives the stage focus.
  const [canControl, setCanControl] = useState(false)
  const [captured, setCaptured] = useState(false)
  const [ctlState, setCtlState] = useState<DesktopControlMsg>({ input: 'ok', window: '' })
  const [notice, setNotice] = useState<Notice | null>(null)
  const [noticeFading, setNoticeFading] = useState(false)
  // The shared surface as the daemon last said it, and whether a bar menu or dialog is open.
  const [surf, setSurf] = useState<DesktopSurfaceMsg | null>(null)
  // A pick is in flight until its surface message arrives, the daemon refuses, or SWITCH_TIMEOUT_MS passes.
  const [switching, setSwitching] = useState<(SurfacePick & { previous: string }) | null>(null)
  const clientRef = useRef<DesktopClient | null>(null)
  const surfRef = useRef<DesktopSurfaceMsg | null>(null)
  const switchingRef = useRef<(SurfacePick & { previous: string }) | null>(null)
  const [barMenuOpen, setBarMenuOpen] = useState(false)
  // The bar owns View Only or Control; the controlMode prop sets it, and a change of the prop wins.
  const [mode, setMode] = useState<ControlMode>(controlMode)
  useEffect(() => setMode(controlMode), [controlMode])
  const [swapOn, setSwapOn] = useState(false)
  const [canSurface, setCanSurface] = useState(false)
  const [canClipboard, setCanClipboard] = useState(false)
  // A clipboard transfer is in flight: both Clipboard items are greyed so two never overlap.
  const [clipBusy, setClipBusy] = useState(false)
  const clipBusyRef = useRef(false)
  // The one open popover. The Copy popover holds the Mac's text for as long as it is open: memory only, never logged.
  const [popover, setPopover] = useState<{ kind: 'copy'; text: string } | { kind: 'paste' } | null>(null)
  const clipboardBtnRef = useRef<HTMLButtonElement>(null)
  const chipRef = useRef<HTMLDivElement>(null)
  const [chipH, setChipH] = useState(0)
  const showBarRef = useRef(false)
  const barMenuOpenRef = useRef(false)
  const [fullscreen, setFullscreen] = useState(false)
  // Whether the stage had the keyboard when the pointer went down on the bar (the press itself blurs it).
  const stageHadFocus = useRef(false)
  // Local picture zoom on a desktop browser (the phone layer has its own). Per tab, memory only; the ref is
  // what event handlers read, so several wheel events between two renders build on each other.
  const [zoom, setZoom] = useState<ZoomState>(FIT)
  const zoomRef = useRef<ZoomState>(FIT)
  // The stage size the zoom's pan was last laid out for.
  const stageSize = useRef({ w: 0, h: 0 })
  const applyZoom = useCallback((z: ZoomState) => {
    zoomRef.current = z
    const s = stageRef.current
    if (s) stageSize.current = { w: s.clientWidth, h: s.clientHeight }
    setZoom(z)
  }, [])
  /** Zoom to a scale around the stage centre (bar buttons and keys); 1 or less is Fit. */
  const zoomTo = useCallback(
    (scale: number) => {
      const s = stageRef.current
      if (!s) return
      const { clientWidth: w, clientHeight: h } = s
      applyZoom(scale <= MIN_ZOOM ? FIT : zoomAround(zoomRef.current, scale, w / 2, h / 2, w, h))
    },
    [applyZoom],
  )

  const pushNotice = useCallback((n: Omit<Notice, 'id'>) => {
    noticeSeq.current++
    setNoticeFading(false)
    setNotice({ ...n, id: noticeSeq.current })
  }, [])
  const unlockedNotice = useCallback(
    (byPortty: boolean) => {
      pushNotice({ Icon: LockOpenIcon, text: byPortty ? UNLOCKED_BY_PORTTY : 'Mac unlocked', dwell: byPortty ? 5000 : 3000 })
    },
    [pushNotice],
  )
  const typingStays = useCallback(() => {
    if (hideCaptureRef.current) return
    pushNotice({ Icon: CursorArrowRaysIcon, text: 'Typing stays on this device', dwell: 3000 })
  }, [pushNotice])

  // The label returns to the previous surface and the user is told, in words, that it did not happen.
  const switchFailed = useCallback(() => {
    const sw = switchingRef.current
    if (!sw) return
    switchingRef.current = null
    setSwitching(null)
    pushNotice({
      Icon: ExclamationTriangleIcon,
      text: `Couldn't switch to ${sw.name}. Still showing ${sw.previous}.`,
      dwell: 5000,
      alert: true,
    })
  }, [pushNotice])

  const switchFailedRef = useRef(switchFailed)
  switchFailedRef.current = switchFailed
  useEffect(() => {
    if (!switching) return
    const id = setTimeout(switchFailed, SWITCH_TIMEOUT_MS)
    return () => clearTimeout(id)
  }, [switching, switchFailed])

  // A notice dwells, then fades, then goes; a newer one replaces it and restarts the clock.
  useEffect(() => {
    if (!notice || notice.persistent) return
    const fade = setTimeout(() => setNoticeFading(true), notice.dwell)
    const gone = setTimeout(() => setNotice(null), notice.dwell + CHIP_FADE_MS)
    return () => {
      clearTimeout(fade)
      clearTimeout(gone)
    }
  }, [notice])

  useEffect(() => {
    // Inside the app, the window's title and splash are App's, not this view's.
    if (!embedded) {
      document.title = TITLE
      let meta = document.querySelector<HTMLMetaElement>('meta[name="apple-mobile-web-app-title"]')
      if (!meta) {
        meta = document.createElement('meta')
        meta.name = 'apple-mobile-web-app-title'
        document.head.appendChild(meta)
      }
      meta.content = TITLE
      // index.html's static splash belongs to the Wails window (App hides it on mount). The viewer never
      // mounts App, so left alone it sits opaque over the picture and takes every pointer event (20-09, E1).
      document.getElementById('splash-static')?.remove()
    }
    // React sets the muted property but not the attribute; Safari's autoplay policy reads the attribute.
    videoRef.current?.setAttribute('muted', '')
  }, [embedded])

  // Called when the picture's size changes (the Mac's size message, the video's own resize, the window's). The zoom is
  // kept: the quality ladder changes the stream resolution mid-session at the same aspect, so the scale relative to Fit
  // still holds; the pan is rescaled with the stage (the same fraction of the picture) and re-clamped. Only a surface
  // switch or the user's Fit resets it.
  const updateRect = useCallback(() => {
    const s = stageRef.current
    if (s) {
      const { clientWidth: w, clientHeight: h } = s
      const prev = stageSize.current
      stageSize.current = { w, h }
      const z = zoomRef.current
      if (z.scale > MIN_ZOOM) {
        const kx = prev.w > 0 ? w / prev.w : 1
        const ky = prev.h > 0 ? h / prev.h : 1
        applyZoom(panBy({ scale: z.scale, tx: z.tx * kx, ty: z.ty * ky }, 0, 0, w, h))
      }
    }
    const v = videoRef.current
    if (v && rectCb.current) rectCb.current(videoContentRect(v.clientWidth, v.clientHeight, v.videoWidth, v.videoHeight))
  }, [applyZoom])

  useEffect(() => {
    const v = videoRef.current
    v?.addEventListener('resize', updateRect)
    window.addEventListener('resize', updateRect)
    return () => {
      v?.removeEventListener('resize', updateRect)
      window.removeEventListener('resize', updateRect)
    }
  }, [updateRect])

  // A rejected play() (autoplay policy, always on iPhone) is the Tap to start card, not an error.
  // With sound on (a reconnect inside the page) a refusal first drops the sound and tries once more:
  // the picture matters more, and Unmute is one click away.
  const startPlay = useCallback(() => {
    const v = videoRef.current
    if (!v) return
    const refused = () => {
      if (!v.muted) {
        v.muted = true
        pushNotice(soundNoticeSpec('play-rejected', isPhone()))
        void Promise.resolve(v.play()).then(() => setNeedsTap(false), () => setNeedsTap(true))
        return
      }
      setNeedsTap(true)
    }
    try {
      void Promise.resolve(v.play()).then(() => setNeedsTap(false), refused)
    } catch {
      refused()
    }
  }, [pushNotice])

  useEffect(() => {
    const client = createDesktopClient(guestProp === undefined ? optionsRef.current : { ...optionsRef.current, guest: guestProp })
    clientRef.current = client
    clientCb.current?.(client)
    const phone = isPhone()
    if (phone) setPhoneClient(client)
    let lastEpoch: number | null = null
    const dwell: { since: number; timer: ReturnType<typeof setTimeout> | null } = { since: 0, timer: null }
    const resetLease = () => {
      if (dwell.timer !== null) clearTimeout(dwell.timer)
      dwell.timer = null
      dwell.since = 0
      setLease(null)
      setSomeoneUsing(false)
    }
    const offs = [
      () => {
        if (dwell.timer !== null) clearTimeout(dwell.timer)
      },
      client.on('rights', (r) => {
        if (phone) setPhoneRights({ control: r.control, surface: r.surface, clipboard: r.clipboard })
        if (guest) {
          // Grants change live. A guest never picks the display, and the clipboard grant has no chip: a notice says it.
          setCanSurface(false)
          setCanClipboard(r.clipboard)
          if (r.clipboard !== prevClipboard.current) {
            prevClipboard.current = r.clipboard
            pushNotice(
              r.clipboard
                ? { Icon: ClipboardDocumentCheckIcon, text: copy.GUEST_NOTICE_CLIPBOARD_ON, dwell: 3000 }
                : { Icon: ClipboardIcon, text: copy.GUEST_NOTICE_CLIPBOARD_OFF, dwell: 3000 },
            )
          }
          if (!r.control) {
            // Everything held is released, the ring and dot go with the control, and the View only chip says so.
            inputCtl.current?.setControl(false)
            setCanControl(false)
            resetLease()
          } else if (inputCtl.current) setCanControl(true)
        }
        if (!guest && !phone && inputCtl.current) {
          // A later hello (a reconnect) is the grant as it stands now: drop what it no longer allows.
          setCanSurface(r.surface)
          setCanClipboard(r.clipboard)
          if (!r.control) {
            inputCtl.current.setControl(false)
            setCanControl(false)
          } else setCanControl(true)
        }
        const stage = stageRef.current
        const input = inputRef.current
        if (!r.control || phone || inputCtl.current || !stage || !input) return
        const ctl = createDesktopInput(
          stage,
          input,
          {
            send: (msg, droppable = false) => client.sendInput(msg, droppable),
            getEpoch: () => client.currentEpoch(),
            getRect: () => {
              const v = videoRef.current
              // The rect as zoomed and panned on screen, so a click lands where the user sees it.
              return v
                ? zoomedRect(videoContentRect(v.clientWidth, v.clientHeight, v.videoWidth, v.videoHeight), zoomRef.current)
                : { x: 0, y: 0, width: 0, height: 0 }
            },
            storage: embedded ? null : safeStorage(),
          },
          {
            // Straight to the element, on the animation frame of the move: no React render between.
            onDot: (p) => {
              const d = dotRef.current
              if (!d) return
              d.hidden = p === null
              if (p) d.style.transform = `translate(${p.x - 4}px, ${p.y - 4}px)`
            },
            onCapture: (c) => {
              capturedRef.current = c
              setCaptured(c)
              if (!c || hideCaptureRef.current || suppressCapture.current) return
              let seen = false
              try {
                seen = window.localStorage.getItem(HINT_KEY) === '1'
                if (!seen) window.localStorage.setItem(HINT_KEY, '1')
              } catch {
                // Storage blocked: the long hint shows each time, which is harmless.
              }
              pushNotice(
                seen
                  ? { Icon: CursorArrowRaysIcon, text: 'Typing goes to the Mac', dwell: 3000 }
                  : { Icon: CursorArrowRaysIcon, text: RELEASE_CHORD_HINT, dwell: 5000 },
              )
            },
            onReleaseChord: () => {
              typingStays()
              chordCb.current?.()
              // The keyboard is the viewer's own again: the bar shows and focus waits on its Control segment.
              controlSegRef.current?.focus()
            },
            onReleased: (reason) => {
              if (HELD_NOTICE.has(reason)) pushNotice({ Icon: HandRaisedIcon, text: 'Held keys were released', dwell: 3000 })
            },
          },
        )
        ctl.setControl(true)
        inputCtl.current = ctl
        setSwapOn(ctl.swap())
        setCanSurface(r.surface && !guest)
        setCanClipboard(r.clipboard)
        setCanControl(true)
      }),
      client.on('caps', ({ audio, unlock, version }) => {
        // The app's Desktop tab ships with the app; only a browser page can be left behind by an upgrade.
        if (!embedded) reloadIfHostUpgraded(version)
        setHasAudio(audio)
        setHasUnlock(unlock && !guest)
      }),
      client.on('shortcuts', setShortcuts),
      client.on('quality', ({ slow: s }) => setSlow(s)),
      client.on('unlock', (m) => {
        if (m.state === 'unlocked') {
          // Success is shown when the state flips to unlocked; this only says who typed it. Never stored: a stale
          // 'unlocked' would greet the next lock episode.
          if (!m.byPortty || guest) return
          if (flipTimer.current !== null) {
            clearTimeout(flipTimer.current)
            flipTimer.current = null
            unlockedNotice(true)
          } else byPorttyAt.current = Date.now()
          return
        }
        setUnlockMsg(m)
      }),
      client.on('input', ({ open }) => {
        if (open) return
        inputCtl.current?.releaseAll('channel')
        setCtlState({ input: 'ok', window: '' })
      }),
      client.on('control', setCtlState),
      client.on('surface', (sf) => {
        // Every viewer, a phone too, hears what the Mac now shows. The notice goes first so that, when
        // something was held, "Held keys were released" (sent by the release below) is the one that stays.
        const prev = surfRef.current
        surfRef.current = sf
        setSurf(sf)
        if (prev && (prev.kind !== sf.kind || prev.id !== sf.id)) applyZoom(FIT)
        const sw = switchingRef.current
        if (sw && (sf.reason !== '' || (sf.kind === sw.kind && sf.id === sw.id))) {
          switchingRef.current = null
          setSwitching(null)
        }
        const surfaceNotice = SURFACE_FALLBACKS[sf.reason]
        if (surfaceNotice) pushNotice({ Icon: InformationCircleIcon, text: surfaceNotice, dwell: 5000 })
        else if (prev && (prev.kind !== sf.kind || prev.id !== sf.id)) {
          pushNotice({
            Icon: sf.kind === 'window' ? WindowIcon : ComputerDesktopIcon,
            text: sf.kind === 'display' && sf.name === 'Main Display' ? 'Showing the main display' : `Showing ${sf.name}`,
            dwell: 3000,
          })
        }
        if (lastEpoch !== null && sf.e !== lastEpoch) inputCtl.current?.releaseAll('surface')
        lastEpoch = sf.e
      }),
      client.on('selectFailed', () => switchFailedRef.current()),
      client.on('admission', ({ state }) => setAdmission(state)),
      client.on('lease', (l) => {
        setLease(l)
        const physical = l.state === 'physical' || l.state === 'owner'
        if (dwell.timer !== null) clearTimeout(dwell.timer)
        dwell.timer = null
        if (physical) {
          if (dwell.since === 0) dwell.since = Date.now()
          setSomeoneUsing(true)
        } else if (dwell.since !== 0) {
          // A free lease right after physical input still leaves the chip up for the 2 s minimum.
          const left = dwell.since + PHYSICAL_MIN_MS - Date.now()
          const since = dwell.since
          const done = () => {
            if (dwell.since === since) dwell.since = 0
            dwell.timer = null
            setSomeoneUsing(false)
          }
          if (left <= 0) done()
          else dwell.timer = setTimeout(done, left)
        }
      }),
      client.on('track', (stream) => {
        const v = videoRef.current
        if (!v) return
        v.srcObject = stream
        startPlay()
      }),
      client.on('state', (s) => {
        setDesk(s)
        setViewers(s.viewers)
        stateCb.current?.(s)
      }),
      client.on('size', updateRect),
      client.on('status', (s) => {
        setStatus(s)
        // What the share server said about the lost connection is stale; the next connection says it afresh.
        if (s.kind === 'reconnecting' || s.kind === 'unreachable') {
          setAdmission(null)
          resetLease()
          setUnlockMsg(null)
          setSlow(false)
        }
        // A state card describes the connection that is gone; the next state message replaces it.
        if (s.kind !== 'streaming' && s.kind !== 'connecting') {
          setDesk(null)
          stateCb.current?.(null)
        }
        statusCb.current?.(s)
      }),
    ]
    client.start()
    return () => {
      for (const off of offs) off()
      if (flipTimer.current !== null) clearTimeout(flipTimer.current)
      flipTimer.current = null
      inputCtl.current?.destroy()
      inputCtl.current = null
      client.stop()
      clientRef.current = null
      clientCb.current?.(null)
      setPhoneClient(null)
    }
  }, [startPlay, updateRect, pushNotice, typingStays, unlockedNotice, guest, guestProp, embedded, applyZoom])

  // The count chip: 3 s after the first frame, and again whenever the count changes.
  useEffect(() => {
    if (!hasFrame || viewers === null || viewers < 1) return
    setChipPhase('shown')
    const fade = setTimeout(() => setChipPhase('fading'), CHIP_SHOW_MS)
    const gone = setTimeout(() => setChipPhase('gone'), CHIP_SHOW_MS + CHIP_FADE_MS)
    return () => {
      clearTimeout(fade)
      clearTimeout(gone)
    }
  }, [hasFrame, viewers])

  const video = (
    <video
      ref={videoRef}
      className="desktop-view__video"
      aria-label="Mac desktop"
      muted
      playsInline
      autoPlay
      // The phone layer sets its own transform on this element, so React leaves it alone there.
      style={phoneMode || zoom.scale <= MIN_ZOOM ? undefined : { transform: videoTransform(zoom), transformOrigin: '0 0' }}
      onPlaying={() => { setHasFrame(true); setNeedsTap(false) }}
      onLoadedData={() => setHasFrame(true)}
    />
  )

  const locked = desk?.locked === true || desk?.state === 'locked'
  const accessNeeded = ctlState.input === 'needs_accessibility'
  const active = canControl && mode === 'control'
  const inputPaused = hostPaused || locked || status.kind === 'reconnecting' || status.kind === 'unreachable' || accessNeeded

  useEffect(() => {
    const ctl = inputCtl.current
    if (!ctl) return
    // The user choosing View Only while the keyboard was captured gives it back with a word.
    if (!active && capturedRef.current) typingStays()
    ctl.setControl(active)
    // canControl too: the controller is made in control on the first rights, which leaves active false in View Only.
  }, [active, canControl, typingStays])

  useEffect(() => {
    inputCtl.current?.setPaused(inputPaused)
  }, [inputPaused, canControl])

  useEffect(() => {
    if (locked) lockEpisode.current++
  }, [locked])
  // A viewer with Control on pressed a printable key or the picture while Locked: nothing is sent (the Phase 20 pause).
  const blockedInput = useCallback(() => {
    if (!locked || !active) return
    const seen = blockedShown.current
    const now = Date.now()
    if (seen.episode === lockEpisode.current && now - seen.at < BLOCKED_REPEAT_MS) return
    blockedShown.current = { episode: lockEpisode.current, at: now }
    pushNotice({ Icon: LockClosedIcon, text: guest ? BLOCKED_GUEST : BLOCKED_OWN, dwell: 5000 })
  }, [locked, active, guest, pushNotice])

  // The Mac leaving Locked (23-UI-SPEC Surface 2): the panel is already gone with the lock. After a Portty unlock the
  // stage takes focus (capture notice suppressed once) and the notice says it will lock again; if no by_portty message
  // comes within 1.5 s the Mac was unlocked at its own keyboard. A dropped connection is not a flip.
  useEffect(() => {
    if (!desk) return
    const nowLocked = desk.locked || desk.state === 'locked'
    if (nowLocked) {
      if (flipTimer.current !== null) clearTimeout(flipTimer.current)
      flipTimer.current = null
      byPorttyAt.current = 0
    } else if (wasLocked.current && (desk.state === 'streaming' || desk.state === 'idle')) {
      setUnlockMsg(null)
      if (!phoneMode && active && document.activeElement === document.body) {
        suppressCapture.current = true
        stageRef.current?.focus({ preventScroll: true })
        suppressCapture.current = false
      }
      if (!guest) {
        if (byPorttyAt.current !== 0 && Date.now() - byPorttyAt.current < 10000) unlockedNotice(true)
        else {
          flipTimer.current = setTimeout(() => {
            flipTimer.current = null
            unlockedNotice(false)
          }, UNLOCK_WAIT_MS)
        }
        byPorttyAt.current = 0
      }
    }
    wasLocked.current = nowLocked
  }, [desk, guest, active, phoneMode, unlockedNotice])

  // Held input is let go of when the Mac locks or the picture is lost; the user keeps the keyboard.
  useEffect(() => {
    if (locked) inputCtl.current?.releaseAll('lock')
  }, [locked, canControl])
  useEffect(() => {
    if (hostPaused || status.kind === 'reconnecting' || status.kind === 'unreachable') inputCtl.current?.releaseAll('disconnect')
  }, [hostPaused, status.kind, canControl])

  // Opening a bar menu or dialog is a user action: release, hand the keyboard back, say so.
  const anyMenuOpen = menuOpen || barMenuOpen || popover !== null
  // At most one menu, popover or dialog: opening a bar menu closes a popover.
  useEffect(() => {
    if (barMenuOpen) setPopover(null)
  }, [barMenuOpen])

  useEffect(() => {
    const ctl = inputCtl.current
    if (!anyMenuOpen || !ctl) return
    if (capturedRef.current) typingStays()
    ctl.releaseAll('menu')
  }, [anyMenuOpen, canControl, typingStays])

  useEffect(() => {
    changeCb.current?.({ available: canControl, captured })
  }, [canControl, captured])
  useEffect(() => {
    captureCb.current?.(captured)
  }, [captured])
  useEffect(() => {
    modeCb.current?.(mode)
  }, [mode])

  useImperativeHandle(
    controlRef,
    () => ({
      // The user's own doing (a tab switch, a click away), so no Held keys notice.
      releaseAll: () => inputCtl.current?.releaseAll('blur'),
      releaseKeyboard: () => inputRef.current?.blur(),
      notify: (text, kind, dwell = 3000) => pushNotice({ Icon: InformationCircleIcon, text, dwell, alert: kind === 'alert' }),
    }),
    [pushNotice],
  )

  // Leaving full screen (the button, a long Esc, the browser) lets go of the keyboard lock and every held key.
  useEffect(() => {
    const onChange = () => {
      const on = document.fullscreenElement != null
      setFullscreen(on)
      if (on) return
      keyboardApi()?.unlock?.()
      inputCtl.current?.releaseAll('blur')
    }
    document.addEventListener('fullscreenchange', onChange)
    return () => document.removeEventListener('fullscreenchange', onChange)
  }, [])

  async function toggleFullscreen() {
    if (document.fullscreenElement) {
      await document.exitFullscreen().catch(() => {})
      return
    }
    const root = rootRef.current
    if (!root) return
    try {
      await root.requestFullscreen()
    } catch {
      return // The browser refused full screen itself; nothing changed, nothing to explain.
    }
    // The click on the button blurred the stage, and Keyboard Lock only helps a focused page.
    stageRef.current?.focus({ preventScroll: true })
    let granted = false
    try {
      await keyboardApi()?.lock?.()
      granted = keyboardApi()?.lock !== undefined
    } catch {
      // A refused lock is never an error: the browser keeps its shortcuts.
    }
    pushNotice({
      Icon: ArrowsPointingOutIcon,
      text: granted
        ? 'Cmd and Esc shortcuts now go to the Mac. Hold Esc to leave full screen.'
        : 'Full screen is on. This browser keeps Cmd shortcuts; use Send Keys for Cmd+Tab and Cmd+Space.',
      dwell: 5000,
    })
  }

  function pickSurface(pick: SurfacePick) {
    if (switchingRef.current) return
    const sw = { ...pick, previous: surfRef.current?.name ?? 'the main display' }
    switchingRef.current = sw
    setSwitching(sw)
    clientRef.current?.selectSurface(pick.kind, pick.id)
  }

  function toggleSwap(on: boolean) {
    inputCtl.current?.setSwap(on)
    setSwapOn(on)
    pushNotice({
      Icon: ArrowsRightLeftIcon,
      text: on ? 'Ctrl and Cmd are swapped' : 'Ctrl and Cmd are back to normal',
      dwell: 3000,
    })
  }

  /** Marks a transfer in flight; the slow notice shows only if it outlasts CLIP_SLOW_MS. Returns the end of the transfer. */
  function beginTransfer(slowText: string): () => void {
    clipBusyRef.current = true
    setClipBusy(true)
    const slow = setTimeout(() => pushNotice({ Icon: ClipboardIcon, text: slowText, dwell: 0, persistent: true }), CLIP_SLOW_MS)
    return () => {
      clearTimeout(slow)
      clipBusyRef.current = false
      setClipBusy(false)
    }
  }

  /** Opens a popover unless something else is in the way (a bar menu, or no bar). The popover is the feedback, so a Copying… notice goes. */
  function openPopover(p: NonNullable<typeof popover>): boolean {
    if (!showBarRef.current || barMenuOpenRef.current) return false
    setNotice((n) => (n?.persistent ? null : n))
    setPopover(p)
    return true
  }

  /** Copy from Mac. Runs inside the click: the browser write starts now, with a promise for the text (Safari's gesture rule). */
  function copyFromMac() {
    const client = clientRef.current
    if (!client || clipBusyRef.current) return
    const end = beginTransfer('Copying from the Mac…')
    const result = client.copyFromMac()
    const clip = navigator.clipboard
    let written: Promise<boolean>
    if (typeof ClipboardItem !== 'undefined' && clip?.write) {
      // Rejects on any outcome but ok, so a refused copy writes nothing.
      const blob = result.then((r) => {
        if (r.outcome !== 'ok' || !r.text) throw new Error(r.outcome)
        return new Blob([r.text], { type: 'text/plain' })
      })
      blob.catch(() => {})
      try {
        written = clip.write([new ClipboardItem({ 'text/plain': blob })]).then(() => true, () => false)
      } catch {
        written = Promise.resolve(false)
      }
    } else {
      written = result.then(async (r) => {
        if (r.outcome !== 'ok' || !r.text || !clip?.writeText) return false
        try {
          await clip.writeText(r.text)
          return true
        } catch {
          return false
        }
      })
    }
    void (async () => {
      const r = await result
      const ok = await written
      end()
      if (r.outcome === 'ok' && r.text) {
        if (ok) pushNotice(COPY_NOTICES.ok!)
        else if (!openPopover({ kind: 'copy', text: r.text })) pushNotice(COPY_FAILED)
      } else {
        pushNotice(r.outcome === 'ok' ? COPY_NOTICES.empty! : (COPY_NOTICES[r.outcome] ?? COPY_FAILED))
      }
    })()
  }

  async function sendToMac(text: string) {
    const client = clientRef.current
    if (!client) return
    const n = clipByteLength(text)
    if (n === 0) return pushNotice(PASTE_NOTICES.empty!)
    if (n > CLIP_MAX_BYTES) return pushNotice(PASTE_NOTICES.too_large!)
    if (clipBusyRef.current) return
    const end = beginTransfer('Sending to the Mac…')
    const { outcome } = await client.pasteToMac(text)
    end()
    pushNotice(PASTE_NOTICES[outcome] ?? PASTE_FAILED)
  }

  /** Paste to Mac. The read of the viewer's clipboard starts inside the click; it is sent at once. */
  async function pasteToMac() {
    if (!clientRef.current || clipBusyRef.current) return
    if (readClipboard) {
      clipBusyRef.current = true
      setClipBusy(true)
      let read: HomeClipboard
      try {
        read = await readClipboard()
      } catch {
        read = { outcome: 'failed' }
      }
      clipBusyRef.current = false
      setClipBusy(false)
      switch (read.outcome) {
        case 'ok':
          return sendToMac(read.text ?? '')
        case 'empty':
          return pushNotice(PASTE_NOTICES.empty!)
        case 'too_large':
          return pushNotice(PASTE_NOTICES.too_large!)
        case 'concealed':
          return pushNotice(PASTE_CONCEALED)
        default:
          return pushNotice(PASTE_FAILED)
      }
    }
    const clip = navigator.clipboard
    if (!clip?.readText) {
      // Still inside the menu item's own handler, where the Clipboard menu counts as open until it closes just after.
      await Promise.resolve()
      if (!openPopover({ kind: 'paste' })) pushNotice(PASTE_FAILED)
      return
    }
    clipBusyRef.current = true
    setClipBusy(true)
    let text: string
    try {
      text = await clip.readText()
    } catch {
      clipBusyRef.current = false
      setClipBusy(false)
      if (!openPopover({ kind: 'paste' })) pushNotice(PASTE_FAILED)
      return
    }
    clipBusyRef.current = false
    setClipBusy(false)
    await sendToMac(text)
  }

  // One card or one chip at a time; the first that applies wins.
  const stateCard = desk ? STATE_CARDS[desk.state] : undefined
  let cardKey: CardKey | GuestCardKey | null = null
  let chip: { Icon?: Icon; text: string; fading?: boolean } | null = null
  // A phone has no desktop controller, so canControl stays false there; its grant is phoneRights.
  const mayControl = phoneMode ? phoneRights?.control === true : canControl
  // Embedded, the other-account case is the Refused card (the page's Refused screen talks about a link).
  const clientStatus = embedded && status.kind === 'other_account' ? 'token_rejected' : status.kind
  if (hostCard) cardKey = null
  else if (hostPaused) chip = { Icon: ArrowPathIcon, text: 'Reconnecting…' }
  else if (guest && status.kind === 'guest_final') cardKey = GUEST_FINAL_CARDS[status.reason]
  else if (guest && clientStatus === 'unreachable') cardKey = 'guest_unreachable'
  else if (clientStatus === 'token_rejected' || clientStatus === 'desktop_off' || clientStatus === 'unreachable') cardKey = clientStatus
  else if (guest && admission === 'waiting') cardKey = 'guest_waiting'
  else if (stateCard) cardKey = stateCard
  else if (needsTap) cardKey = 'tap'
  else if (status.kind === 'reconnecting') chip = { Icon: ArrowPathIcon, text: 'Reconnecting…' }
  else if (!hasFrame) cardKey = guest ? 'guest_connecting' : 'connecting'
  else if (locked) chip = { Icon: LockClosedIcon, text: guest ? copy.GUEST_CHIP_LOCKED : 'Locked' }
  else if (canControl && ctlState.window !== '') chip = WINDOW_CHIPS[ctlState.window]
  else if (canControl && accessNeeded) chip = ACCESSIBILITY_CHIP
  // The lease chips are for every viewer that can control, own-account viewers included (22-UI-SPEC chip table, WR-07).
  else if (mayControl && lease?.state === 'unavailable') chip = { Icon: ExclamationTriangleIcon, text: copy.CHIP_CONTROL_UNAVAILABLE }
  else if (mayControl && someoneUsing) chip = { Icon: HandRaisedIcon, text: copy.GUEST_CHIP_SOMEONE }
  else if (phoneMode && mayControl && mode === 'view') chip = { Icon: EyeIcon, text: 'View Only' }
  else if (slow) chip = SLOW_CHIP
  else if (mayControl && lease?.state === 'other') chip = { Icon: UserIcon, text: copy.controllingChip(lease.name || 'Someone') }
  else if (guest && mayControl) chip = { Icon: CursorArrowRaysIcon, text: copy.GUEST_CHIP_CONTROL }
  else if (guest) chip = { Icon: EyeIcon, text: copy.GUEST_CHIP_VIEW_ONLY }
  else if (chipPhase !== 'gone' && viewers !== null && viewers >= 1) {
    chip = { text: `Streaming to ${viewers} ${viewers === 1 ? 'viewer' : 'viewers'}`, fading: chipPhase === 'fading' }
  }
  // The bar is for a viewer that may control the Mac, while a picture is up and no card covers it.
  // A guest granted only the clipboard still has a bar, holding the Clipboard menu alone.
  // A viewer with sound and no other right still gets the bar, holding the Sound item alone. The phone's own bar holds its Sound item (23-08)
  // and its Clipboard (a phone guest's clipboard grant), so a phone never gets this bar.
  const soundBar = hasAudio && !phoneMode
  const barAllowed = !phoneMode && (canControl || canClipboard || soundBar)
  const showBar = barAllowed && cardKey === null && !hostCard && !hostPaused && (status.kind === 'streaming' || status.kind === 'reconnecting')
  showBarRef.current = showBar
  const picture = hasFrame && cardKey === null && !hostCard && !hostPaused
  // The Unlock panel: Locked (kept through a reconnect, when the state card is gone) and the hello's unlock capability, under no card.
  if (desk) lockedSeen.current = locked
  const unlockReconnecting = hostPaused || status.kind === 'reconnecting'
  const showUnlock = hasUnlock && !guest && cardKey === null && !hostCard && (locked || (desk === null && unlockReconnecting && lockedSeen.current))
  useEffect(() => {
    pictureCb.current?.(picture)
  }, [picture])

  // Desktop-browser zoom. A pinch (wheel with ctrlKey, Chrome and Safari) zooms around the pointer and never reaches
  // the Mac. While zoomed, a scroll or a drag pans in View Only; in Control a plain scroll still scrolls the Mac and
  // Option+scroll pans. Capture phase, so it runs before desktopInput's wheel listener on the same stage and can stop it.
  // No Space-drag in Control: Space goes to the Mac on keydown, and holding it back to tell a tap from a drag would
  // reorder fast typing and break holding Space on the Mac.
  const zoomOn = picture && !phoneMode
  const activeRef = useRef(active)
  activeRef.current = active
  useEffect(() => {
    const stage = stageRef.current
    if (!zoomOn || !stage) return
    const onWheel = (e: WheelEvent) => {
      const z = zoomRef.current
      const { clientWidth: w, clientHeight: h } = stage
      if (e.ctrlKey) {
        const r = stage.getBoundingClientRect()
        applyZoom(zoomAround(z, z.scale * Math.exp(-e.deltaY * PINCH_RATE), e.clientX - r.left, e.clientY - r.top, w, h))
      } else if (z.scale > MIN_ZOOM && (!activeRef.current || e.altKey)) {
        const unit = e.deltaMode === 1 ? LINE_PX : 1
        applyZoom(panBy(z, e.deltaX * unit, e.deltaY * unit, w, h))
      } else return
      e.preventDefault()
      e.stopImmediatePropagation()
    }
    let drag: { id: number; x: number; y: number } | null = null
    const onDown = (e: PointerEvent) => {
      if (activeRef.current || e.button !== 0 || zoomRef.current.scale <= MIN_ZOOM) return
      drag = { id: e.pointerId, x: e.clientX, y: e.clientY }
      try {
        stage.setPointerCapture?.(e.pointerId)
      } catch {
        // A synthetic or already-released pointer: the drag still follows moves over the stage.
      }
      e.preventDefault()
    }
    const onMove = (e: PointerEvent) => {
      if (!drag || e.pointerId !== drag.id) return
      applyZoom(panBy(zoomRef.current, drag.x - e.clientX, drag.y - e.clientY, stage.clientWidth, stage.clientHeight))
      drag.x = e.clientX
      drag.y = e.clientY
    }
    const onUp = (e: PointerEvent) => {
      if (drag?.id === e.pointerId) drag = null
    }
    // Edge auto-pan in Control: a pointer resting in the visible picture's edge band pans toward that edge, on the
    // animation frame. Never with a button down (a remote drag is in progress). View Only has the drag instead.
    let edge: { cx: number; cy: number; x: number; y: number } | null = null
    let frame: number | null = null
    let last: number | null = null
    const stopEdge = () => {
      edge = null
      last = null
      if (frame !== null) cancelAnimationFrame(frame)
      frame = null
    }
    const tick = (t: number) => {
      frame = null
      const v = videoRef.current
      if (!edge || !v || !activeRef.current) return stopEdge()
      const z = zoomRef.current
      const { clientWidth: w, clientHeight: h } = stage
      const rect = videoContentRect(v.clientWidth, v.clientHeight, v.videoWidth, v.videoHeight)
      const { vx, vy } = edgePanVelocity(edge.x, edge.y, z, rect, w, h)
      const dt = last === null ? 1 / 60 : Math.min(t - last, 50) / 1000
      const next = panBy(z, vx * dt, vy * dt, w, h)
      if (next.tx === z.tx && next.ty === z.ty) {
        last = null // out of the band or clamped at the edge: the next move starts it again
        return
      }
      last = t
      applyZoom(next)
      frame = requestAnimationFrame(tick)
      // The same spot on screen is now a different spot on the Mac: resend the move so the Mac's pointer stays under ours.
      stage.dispatchEvent(new PointerEvent('pointermove', { clientX: edge.cx, clientY: edge.cy, bubbles: true }))
    }
    const onEdgeMove = (e: PointerEvent) => {
      if (!activeRef.current || e.buttons !== 0 || zoomRef.current.scale <= MIN_ZOOM) return stopEdge()
      const r = stage.getBoundingClientRect()
      edge = { cx: e.clientX, cy: e.clientY, x: e.clientX - r.left, y: e.clientY - r.top }
      frame ??= requestAnimationFrame(tick)
    }
    stage.addEventListener('wheel', onWheel, { capture: true, passive: false })
    stage.addEventListener('pointerdown', onDown)
    stage.addEventListener('pointermove', onMove)
    stage.addEventListener('pointerup', onUp)
    stage.addEventListener('pointercancel', onUp)
    stage.addEventListener('pointermove', onEdgeMove)
    stage.addEventListener('pointerdown', stopEdge)
    stage.addEventListener('pointerleave', stopEdge)
    return () => {
      stopEdge()
      stage.removeEventListener('pointermove', onEdgeMove)
      stage.removeEventListener('pointerdown', stopEdge)
      stage.removeEventListener('pointerleave', stopEdge)
      stage.removeEventListener('wheel', onWheel, { capture: true })
      stage.removeEventListener('pointerdown', onDown)
      stage.removeEventListener('pointermove', onMove)
      stage.removeEventListener('pointerup', onUp)
      stage.removeEventListener('pointercancel', onUp)
    }
  }, [zoomOn, applyZoom])
  useEffect(() => {
    if (zoom.scale <= MIN_ZOOM || panHintShown) return
    panHintShown = true
    pushNotice({ Icon: InformationCircleIcon, text: PAN_HINT, dwell: 5000 })
  }, [zoom.scale, pushNotice])

  // Cmd+ / Cmd- / Cmd+0 zoom only when not controlling: in Control the stage's input forwards them to the Mac.
  // Only while focus is in this view or nowhere, so a terminal tab beside a hidden Desktop tab keeps its keys.
  useEffect(() => {
    if (!zoomOn || active) return
    const onKey = (e: KeyboardEvent) => {
      if (!e.metaKey || e.ctrlKey || e.altKey) return
      const at = document.activeElement
      if (at && at !== document.body && !rootRef.current?.contains(at)) return
      const z = zoomRef.current.scale
      if (e.key === '=' || e.key === '+') zoomTo(z * ZOOM_STEP)
      else if (e.key === '-') zoomTo(z / ZOOM_STEP)
      else if (e.key === '0') zoomTo(MIN_ZOOM)
      else return
      e.preventDefault()
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [zoomOn, active, zoomTo])
  // Sound (23-06). Audio failing is the daemon's state; the picture is never touched by it.
  const audioFailed = desk?.audio === 'failed'
  const soundNotice = useCallback((kind: SoundNotice) => pushNotice(soundNoticeSpec(kind, phoneMode)), [pushNotice, phoneMode])
  const phoneSound = hasAudio && phoneMode ? { video: videoRef.current, failed: audioFailed, onNotice: soundNotice, onChange: setSoundOn } : undefined
  // The app tab's playing indicator: sound on and a live connection. Mute, a lost connection (the hidden-window pause too) and unmount clear it.
  const playing = soundOn && status.kind === 'streaming' && !hostPaused
  const onSoundRef = useRef(onSound)
  onSoundRef.current = onSound
  useEffect(() => {
    onSoundRef.current?.(playing)
  }, [playing])
  useEffect(() => () => onSoundRef.current?.(false), [])
  // A field removed while focused fires no focusout everywhere (the Mac unlocked under it): the slot comes back with the panel's end.
  useEffect(() => {
    if (!showUnlock) setUnlockFocused(false)
  }, [showUnlock])
  // Focus in the Unlock password field empties the phone's bar slot. Document-level focus events are the only way to see it:
  // the panel is a sibling of the stage, and the field is uncontrolled.
  useEffect(() => {
    if (!phoneMode) return
    const field = (e: Event) => (e.target as Element | null)?.matches?.('.desktop-unlock__input') === true
    const on = (e: FocusEvent) => { if (field(e)) setUnlockFocused(true) }
    const off = (e: FocusEvent) => { if (field(e)) setUnlockFocused(false) }
    document.addEventListener('focusin', on)
    document.addEventListener('focusout', off)
    return () => {
      document.removeEventListener('focusin', on)
      document.removeEventListener('focusout', off)
      setUnlockFocused(false)
    }
  }, [phoneMode])
  // The one-time hint: the first time the picture is up with sound negotiated and off, never under a card.
  // It is not repeated after a reconnect, and unmuting takes it away.
  useEffect(() => {
    if (hintDone.current || !picture || !hasAudio || soundOn) return
    hintDone.current = true
    pushNotice({ Icon: SpeakerXMarkIcon, text: phoneMode ? SOUND_HINT_PHONE : SOUND_HINT, dwell: SOUND_HINT_MS })
    hintId.current = noticeSeq.current
  }, [picture, hasAudio, soundOn, phoneMode, pushNotice])
  useEffect(() => {
    if (soundOn) setNotice((n) => (n?.id === hintId.current ? null : n))
  }, [soundOn])
  // Losing sound that was playing says so once; a viewer that was muted is not told.
  useEffect(() => {
    if (audioFailed && !wasFailed.current && soundOn) soundNotice('unavailable')
    wasFailed.current = audioFailed
  }, [audioFailed, soundOn, soundNotice])

  // A popover belongs to the bar: when the bar goes (a card covers the picture), so does it.
  // A menu open when the bar went would otherwise block the copy/paste fallback popover
  // (the barMenuOpenRef guard) after the bar returns.
  useEffect(() => {
    if (!showBar) {
      setPopover(null)
      barMenuOpenRef.current = false
      setBarMenuOpen(false)
    }
  }, [showBar])

  // The notice chip sits below the state chip, so it needs the state chip's height once that wraps.
  const measureChip = useCallback(() => {
    const h = chipRef.current?.offsetHeight ?? 0
    setChipH((prev) => (prev === h ? prev : h))
  }, [])
  useLayoutEffect(measureChip)
  useEffect(() => {
    window.addEventListener('resize', measureChip)
    return () => window.removeEventListener('resize', measureChip)
  }, [measureChip])

  if (status.kind === 'other_account' && !embedded) return <UserRefused />
  const scrim = hostCard !== null || (cardKey !== null && cardKey !== 'connecting' && cardKey !== 'guest_connecting') || chip?.Icon === ArrowPathIcon
  const card = hostCard
    ? { Icon: ExclamationTriangleIcon, heading: hostCard.heading, body: hostCard.body }
    : cardKey && isGuestCard(cardKey)
      ? guestCards(mac)[cardKey]
      : cardKey
        ? { ...CARDS[cardKey], ...cards?.[cardKey] }
        : null
  const cardAction = cardKey && !isGuestCard(cardKey) ? (cards?.[cardKey]?.action ?? DEFAULT_ACTIONS[cardKey]) : undefined

  return (
    <div
      ref={rootRef}
      className={`desktop-view${barAllowed ? ' desktop-view--bar' : ''}${embedded ? ' desktop-view--embedded' : ''}${phoneMode ? ' desktop-view--phone' : ''}`}
    >
      <div
        className={
          active && !inputPaused
            ? 'desktop-stage desktop-stage--live'
            : zoomOn && zoom.scale > MIN_ZOOM && !active
              ? 'desktop-stage desktop-stage--pan'
              : 'desktop-stage'
        }
        ref={stageRef}
        onKeyDown={(e) => {
          if (e.key.length === 1 && !e.ctrlKey && !e.metaKey) blockedInput()
        }}
        onPointerDown={blockedInput}
        {...(canControl
          ? { role: 'application', 'aria-label': 'Mac desktop', 'aria-describedby': HINT_ID, tabIndex: active ? 0 : -1 }
          : guest
            ? { tabIndex: -1 }
            : {})}
      >
        {video}
        {canControl && captured && <div className="desktop-ring" aria-hidden="true" />}
        {canControl && <div className="desktop-dot" ref={dotRef} aria-hidden="true" hidden />}
        {phoneMode && phoneClient && (
          <DesktopPhoneLayer
            client={phoneClient}
            video={videoRef.current}
            stage={stageRef.current}
            rights={phoneRights}
            locked={locked}
            reconnecting={hostPaused || status.kind === 'reconnecting' || status.kind === 'unreachable'}
            onSelectSurface={pickSurface}
            guest={guest}
            sound={phoneSound}
            slotHidden={unlockFocused}
            bars={{
              mode,
              onModeChange: setMode,
              swapOn,
              onSwapChange: toggleSwap,
              clipboard: phoneRights?.clipboard ? { onCopy: copyFromMac, onPaste: () => void pasteToMac(), busy: clipBusy } : undefined,
              shortcuts,
            }}
          />
        )}
        <span id={HINT_ID} className="visually-hidden">
          While this has focus, your keyboard and pointer control the Mac. To give the keyboard back, press {chordWords(releaseChord)} together.
        </span>
        <textarea
          ref={inputRef}
          className="desktop-stage__input"
          aria-label="Mac desktop"
          aria-describedby={HINT_ID}
          autoCapitalize="off"
          autoComplete="off"
          autoCorrect="off"
          spellCheck={false}
          tabIndex={-1}
        />
      </div>
      {scrim && <div className="desktop-scrim" onClick={needsTap ? startPlay : undefined} />}
      <div
        className="desktop-status"
        style={chipH > 32 ? ({ '--desktop-chip-h': `${chipH}px` } as React.CSSProperties) : undefined}
      >
        {/* The wrapper and the live region stay mounted, so every change is announced.
            The region holds text only; the card's buttons sit beside it, so an update
            never re-reads a control and focus is never inside the region. */}
        <div className={card ? 'desktop-card' : undefined}>
          <div role="status" aria-live="polite" className="desktop-status__text">
            {chip && (
              <div ref={chipRef} className={chip.fading ? 'desktop-chip desktop-chip--fading' : 'desktop-chip'}>
                {chip.Icon && <chip.Icon className="desktop-chip__icon" aria-hidden="true" />}
                {chip.text}
              </div>
            )}
            {card && (
              <>
                <card.Icon className="desktop-card__icon" aria-hidden="true" />
                <h1 className="desktop-card__heading">{card.heading}</h1>
                <p className="desktop-card__body">{card.body}</p>
              </>
            )}
            {!chip && !card && status.kind === 'streaming' && <span className="visually-hidden">Streaming</span>}
          </div>
          {cardKey === 'tap' && (
            <button type="button" className="button button--primary desktop-card__action" autoFocus onClick={startPlay}>
              {cards?.tap?.action ?? 'Tap to Start'}
            </button>
          )}
          {cardKey && isGuestCard(cardKey) && GUEST_RELOAD.has(cardKey) && (
            <button type="button" className="button button--secondary desktop-card__action" onClick={onReload ?? (() => window.location.reload())}>
              {copy.RELOAD_PAGE}
            </button>
          )}
          {(cardKey === 'unreachable' || cardKey === 'token_rejected') && cardAction && (
            <button
              type="button"
              className="button button--secondary desktop-card__action"
              onClick={onReload ?? (() => window.location.reload())}
            >
              {cardAction}
            </button>
          )}
          {hostCard?.actions.map((a) => (
            <button key={a.label} type="button" className="button button--secondary desktop-card__action" onClick={a.onClick}>
              {a.label}
            </button>
          ))}
        </div>
        {/* The notice slot: one at a time, the newest replaces the older, directly below the state chip. */}
        <div role="status" aria-live="polite" className="desktop-notice-slot">
          {notice && (
            <div
              key={notice.id}
              role={notice.alert ? 'alert' : undefined}
              className={noticeFading ? 'desktop-chip desktop-chip--notice desktop-chip--fading' : 'desktop-chip desktop-chip--notice'}
            >
              <notice.Icon className="desktop-chip__icon" aria-hidden="true" />
              {notice.text}
            </div>
          )}
        </div>
      </div>
      {showUnlock && clientRef.current && (
        <DesktopUnlockPanel
          client={clientRef.current}
          unlock={unlockMsg}
          reconnecting={unlockReconnecting}
          needsAccessibility={accessNeeded}
          phone={phoneMode}
        />
      )}
      {showBar && (
        <div
          className="desktop-overlay"
          onPointerDownCapture={() => {
            // The press itself takes the keyboard off the stage, so read it now.
            stageHadFocus.current = capturedRef.current
            if (capturedRef.current) typingStays()
          }}
        >
          <DesktopControlBar
            state={{
              locked,
              reconnecting: status.kind === 'reconnecting',
              accessNeeded,
              switching: switching !== null,
              mode,
              canSurface,
              fullscreenAvailable: !embedded && document.fullscreenEnabled === true,
              canClipboard,
              canControl,
              embedded,
            }}
            surface={surf ? { kind: surf.kind, id: surf.id, name: surf.name } : null}
            requestSurfaces={() => clientRef.current?.requestSurfaces() ?? Promise.reject(new Error('not connected'))}
            onSelectSurface={pickSurface}
            sendChord={(codes) => inputCtl.current?.sendChord(codes)}
            onMenuOpenChange={(open) => {
                barMenuOpenRef.current = open // eagerly, for a popover that opens before the next render
                setBarMenuOpen(open)
              }}
            onSendKeysDone={() => { if (stageHadFocus.current) inputRef.current?.focus({ preventScroll: true }) }}
            swapOn={swapOn}
            onSwapChange={toggleSwap}
            onModeChange={setMode}
            fullscreen={fullscreen}
            onFullscreen={() => void toggleFullscreen()}
            controlRef={controlSegRef}
            onCopy={copyFromMac}
            onPaste={() => void pasteToMac()}
            clipBusy={clipBusy}
            clipboardRef={clipboardBtnRef}
            popoverOpen={popover !== null}
            releaseChord={releaseChord}
            guest={guest}
            shortcuts={shortcuts}
            sound={soundBar ? { video: videoRef.current, failed: audioFailed, onNotice: soundNotice, onChange: setSoundOn } : undefined}
            zoom={
              phoneMode
                ? undefined
                : {
                    scale: zoom.scale,
                    onZoomIn: () => zoomTo(zoom.scale * ZOOM_STEP),
                    onZoomOut: () => zoomTo(zoom.scale / ZOOM_STEP),
                    onFit: () => zoomTo(MIN_ZOOM),
                    onActualSize: () => {
                      const v = videoRef.current
                      if (v) zoomTo(actualSizeScale(videoContentRect(v.clientWidth, v.clientHeight, v.videoWidth, v.videoHeight), v.videoWidth))
                    },
                  }
            }
          />
        </div>
      )}
      {showBar && popover?.kind === 'copy' && (
        <DesktopCopyPopover text={popover.text} anchor={clipboardBtnRef.current} onClose={() => setPopover(null)} />
      )}
      {showBar && popover?.kind === 'paste' && (
        <DesktopPastePopover
          anchor={clipboardBtnRef.current}
          onSend={(text) => void sendToMac(text)}
          onClose={() => setPopover(null)}
        />
      )}
    </div>
  )
}
