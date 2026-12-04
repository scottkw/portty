import React, { useRef, useState } from 'react'
import { createPortal } from 'react-dom'
import { ContextMenu, type ContextMenuEntry } from './ContextMenu'
import { RegenerateKeyModal } from './RegenerateKeyModal'
import type { MacShortcuts } from '../lib/desktopClient'

/** Ordinary key codes: the Mac sees a normal tap, the swap never applies (these name Cmd explicitly). */
export const CMD_TAB = ['MetaLeft', 'Tab']
export const CMD_SPACE = ['MetaLeft', 'Space']
export const LOCK_SCREEN = ['ControlLeft', 'MetaLeft', 'KeyQ']
// Ctrl+Arrow on the viewer's Mac switches its own Spaces before the browser sees the keys, so these are menu items.
export const MISSION_CONTROL = ['ControlLeft', 'ArrowUp']
export const PREVIOUS_SPACE = ['ControlLeft', 'ArrowLeft']
export const NEXT_SPACE = ['ControlLeft', 'ArrowRight']

export const WINDOW_SHARE_CAPTION = 'Not available in a window share. Share the display to use these.'
/** An item the Mac reports turned off: in its hint slot, and it sends nothing. */
export const TURNED_OFF_CAPTION = 'Turned off on this Mac'
const CAPTION_ID = 'desktop-sendkeys-caption'

/** The chord an item sends: the Mac's reported one, or today's when the Mac reports none for the action (SKEY-01, SKEY-02). */
export function resolveShortcut(
  shortcuts: MacShortcuts | null | undefined, action: string, fallback: string[],
): { keys: string[]; off: boolean } {
  const s = shortcuts?.get(action)
  if (!s) return { keys: fallback, off: false }
  if (!s.enabled || s.keys.length === 0) return { keys: [], off: true }
  return { keys: s.keys, off: false }
}

// Mac modifier symbols in the fixed ⌃ ⌥ ⇧ ⌘ order.
const MODIFIERS: ReadonlyArray<[string, string]> = [['Control', '⌃'], ['Alt', '⌥'], ['Shift', '⇧'], ['Meta', '⌘']]
const KEY_GLYPHS: Readonly<Record<string, string>> = {
  ArrowLeft: '←', ArrowRight: '→', ArrowUp: '↑', ArrowDown: '↓',
  Space: 'Space', Tab: '⇥', Escape: '⎋', Enter: '↩', Backspace: '⌫',
}
const isModifier = (k: string) => MODIFIERS.some(([m]) => k === `${m}Left` || k === `${m}Right`)

/** A chord in Mac symbols, for example ControlLeft MetaLeft ArrowLeft reads ⌃⌘←. */
export function chordGlyphs(keys: string[]): string {
  const mods = MODIFIERS.filter(([m]) => keys.includes(`${m}Left`) || keys.includes(`${m}Right`)).map(([, g]) => g)
  const key = keys.find((k) => !isModifier(k))
  const glyph = key === undefined ? '' : KEY_GLYPHS[key] ?? key.replace(/^(Key|Digit)(?=.$)/, '')
  return mods.join('') + glyph
}

// The plain items: label, the Mac's action name, today's chord.
const PLAIN_ITEMS: ReadonlyArray<[string, string, string[]]> = [
  ['Cmd+Tab', 'appSwitcher', CMD_TAB],
  ['Cmd+Space', 'spotlight', CMD_SPACE],
  ['Mission Control', 'missionControl', MISSION_CONTROL],
  ['Previous Space', 'spaceLeft', PREVIOUS_SPACE],
  ['Next Space', 'spaceRight', NEXT_SPACE],
]

export interface DesktopSendKeysMenuProps {
  anchor: { x: number; y: number }
  /** Gets focus back when the menu or its confirm closes. */
  invoker: HTMLElement | null
  onClose: () => void
  /** Taps the chord: every code down in order, then every code up in reverse, as one burst. */
  sendChord: (codes: string[]) => void
  /** A window share: every item is greyed and the confirm cannot open. */
  windowShare: boolean
  /** Why everything is greyed, when it is (for example Locked); the items are inert. */
  disabledReason?: string
  /** Phase 21-10: open upward from the anchor (the iPhone bars sit at the bottom of the screen). */
  above?: boolean
  /** A guest page (22-07): Lock Screen… is not offered. */
  guest?: boolean
  /** The Mac's reported chords; absent or null is a Mac that reports none, so today's chords are used. */
  shortcuts?: MacShortcuts | null
}

/**
 * Phase 20-07 — the Send Keys menu (DCTL-03), standalone so the Phase 21 Desktop tab and
 * iPhone key bar place it unchanged. It owns the Lock This Mac confirm: only the confirm
 * sends the lock chord (the Mac's reported lockScreen, or Ctrl+Cmd+Q). Mounted while open; it calls onClose once everything it opened is gone.
 */
export function DesktopSendKeysMenu({
  anchor, invoker, onClose, sendChord, windowShare, disabledReason, above, guest = false, shortcuts,
}: DesktopSendKeysMenuProps): React.ReactElement {
  const [menuOpen, setMenuOpen] = useState(true)
  const [confirm, setConfirm] = useState(false)
  // The menu closes itself after a pick; when the pick opened the confirm, the confirm owns what follows.
  const confirming = useRef(false)
  function closeConfirm() {
    setConfirm(false)
    onClose()
  }
  const inert = windowShare || disabledReason !== undefined
  const title = disabledReason
  const describedBy = windowShare ? CAPTION_ID : undefined

  const items: ContextMenuEntry[] = PLAIN_ITEMS.map(([label, action, fallback]) => {
    const { keys, off } = resolveShortcut(shortcuts, action, fallback)
    const hint = off ? TURNED_OFF_CAPTION : chordGlyphs(keys)
    return { label, hint, onSelect: () => sendChord([...keys]), disabled: inert || off, describedBy, title }
  })
  const lock = resolveShortcut(shortcuts, 'lockScreen', LOCK_SCREEN)
  if (!guest) {
    items.push({
      label: 'Lock Screen…',
      hint: lock.off ? TURNED_OFF_CAPTION : chordGlyphs(lock.keys),
      separatorBefore: true,
      disabled: inert || lock.off,
      describedBy,
      title,
      onSelect: () => {
        confirming.current = true
        setConfirm(true)
      },
    })
  }
  if (windowShare) items.push({ kind: 'caption', text: WINDOW_SHARE_CAPTION, id: CAPTION_ID })

  return (
    <>
      {menuOpen && (
        <ContextMenu
          className="desktop-menu"
          items={items}
          x={anchor.x}
          y={anchor.y}
          above={above}
          invoker={invoker}
          onClose={() => {
            setMenuOpen(false)
            if (!confirming.current) onClose()
          }}
        />
      )}
      {confirm &&
        createPortal(
          <RegenerateKeyModal
            isOpen
            title="Lock This Mac"
            body="The Mac will lock. To unlock it from here you will need the Mac's password."
            confirmLabel="Lock Screen"
            actingLabel="Lock Screen"
            cancelLabel="Don't Lock"
            titleId="desktop-lock-title"
            destructive={false}
            onCancel={closeConfirm}
            onConfirm={async () => {
              // A window share must not grant more than a window: the chord is never sent there.
              if (!windowShare && !lock.off) sendChord([...lock.keys])
              closeConfirm()
            }}
          />,
          // As ContextMenu: inside the full-screen element when there is one, or the dialog would be invisible.
          document.fullscreenElement ?? document.body,
        )}
    </>
  )
}
