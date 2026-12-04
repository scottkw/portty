// Phase 20-07 — the standalone Send Keys menu and its Lock This Mac confirm (DCTL-03).

import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { act } from 'react'
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { createRoot, type Root } from 'react-dom/client'
import { createDesktopInput, type InputMsg } from '../../lib/desktopInput'
import { parseShortcuts, type MacShortcuts } from '../../lib/desktopClient'
import { DesktopSendKeysMenu, chordGlyphs, type DesktopSendKeysMenuProps } from '../DesktopSendKeysMenu'

let container: HTMLDivElement
let root: Root
let invoker: HTMLButtonElement

function open(over: Partial<DesktopSendKeysMenuProps> = {}) {
  const props: DesktopSendKeysMenuProps = {
    anchor: { x: 10, y: 20 },
    invoker,
    onClose: vi.fn(),
    sendChord: vi.fn(),
    windowShare: false,
    ...over,
  }
  act(() => root.render(<DesktopSendKeysMenu {...props} />))
  return props
}

const menu = () => document.querySelector<HTMLElement>('[role="menu"]')
const items = () => Array.from(document.querySelectorAll<HTMLElement>('[role="menuitem"]'))
const byLabel = (t: string) => items().find((i) => i.textContent?.startsWith(t))!
const press = (k: string) =>
  act(() => {
    document.activeElement!.dispatchEvent(new KeyboardEvent('keydown', { key: k, bubbles: true, cancelable: true }))
  })
const click = (el: HTMLElement) => act(() => el.click())
const hint = (t: string) => byLabel(t).querySelector('.desktop-menu__hint')?.textContent
const sc = (v: Record<string, unknown>) => parseShortcuts(v) as MacShortcuts

beforeEach(() => {
  ;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
  invoker = document.createElement('button')
  document.body.appendChild(invoker)
  container = document.createElement('div')
  document.body.appendChild(container)
  root = createRoot(container)
})

afterEach(() => {
  act(() => root.unmount())
  container.remove()
  invoker.remove()
})

describe('Send Keys items (Task 1)', () => {
  it('offers exactly Cmd+Tab, Cmd+Space, the Spaces items and Lock Screen… with the ⌃⌘Q hint, in a role=menu', () => {
    open()
    expect(menu()).not.toBeNull()
    expect(menu()!.className).toContain('desktop-menu')
    expect(items().map((i) => i.querySelector('.desktop-menu__text')?.textContent)).toEqual([
      'Cmd+Tab', 'Cmd+Space', 'Mission Control', 'Previous Space', 'Next Space', 'Lock Screen…',
    ])
    expect(hint('Lock Screen…')).toBe('⌃⌘Q')
    expect(menu()!.querySelectorAll('[role="separator"]')).toHaveLength(1)
  })

  it('arrow keys step over the separator and wrap', () => {
    open()
    expect(document.activeElement).toBe(byLabel('Cmd+Tab'))
    press('ArrowDown')
    expect(document.activeElement).toBe(byLabel('Cmd+Space'))
    for (const t of ['Mission Control', 'Previous Space', 'Next Space', 'Lock Screen…']) {
      press('ArrowDown')
      expect(document.activeElement).toBe(byLabel(t))
    }
    press('ArrowDown')
    expect(document.activeElement).toBe(byLabel('Cmd+Tab'))
    press('End')
    expect(document.activeElement).toBe(byLabel('Lock Screen…'))
    press('Home')
    expect(document.activeElement).toBe(byLabel('Cmd+Tab'))
  })

  it('Esc closes without sending and focuses the invoker', () => {
    const p = open()
    press('Escape')
    expect(p.sendChord).not.toHaveBeenCalled()
    expect(p.onClose).toHaveBeenCalledTimes(1)
    expect(document.activeElement).toBe(invoker)
  })

  it('through a real input controller the tap is key MetaLeft down m 8, Tab down m 8, Tab up m 8, MetaLeft up m 0', () => {
    const stage = document.createElement('div')
    const input = document.createElement('textarea')
    const sent: InputMsg[] = []
    const ctl = createDesktopInput(
      stage,
      input,
      {
        send: (m) => { sent.push(m); return true },
        getRect: () => ({ x: 0, y: 0, width: 100, height: 100 }),
        getEpoch: () => 1,
        storage: null,
      },
      {},
    )
    ctl.setControl(true)
    sent.length = 0
    // Swap on: the menu names Cmd explicitly, so the swap must not apply.
    ctl.setSwap(true)
    open({ sendChord: (codes) => ctl.sendChord(codes) })
    click(byLabel('Cmd+Tab'))
    expect(sent.map((m) => (m.t === 'key' ? [m.code, m.d, m.m] : m.t))).toEqual([
      ['MetaLeft', true, 8],
      ['Tab', true, 8],
      ['Tab', false, 8],
      ['MetaLeft', false, 0],
    ])
    ctl.destroy()
  })
})

describe('Lock Screen confirm and window share (Task 3)', () => {
  const dialog = () => document.querySelector<HTMLElement>('[role="dialog"]')
  const dlgButton = (name: string) => Array.from(dialog()!.querySelectorAll('button')).find((b) => b.textContent === name)!

  it('Lock Screen… opens the Lock This Mac dialog with Don\'t Lock focused, and sends nothing yet', () => {
    const p = open()
    click(byLabel('Lock Screen…'))
    expect(dialog()).not.toBeNull()
    expect(dialog()!.getAttribute('aria-modal')).toBe('true')
    expect(dialog()!.querySelector('.dialog__title')?.textContent).toBe('Lock This Mac')
    // 23-UI-SPEC Surface 3: Phase 23 ships remote unlock, so the Phase 20 sentence became false and was replaced.
    expect(dialog()!.textContent).toContain("The Mac will lock. To unlock it from here you will need the Mac's password.")
    expect(dialog()!.textContent).not.toContain("Remote unlock isn't available yet")
    expect(dlgButton("Don't Lock")).toBeDefined()
    expect(dlgButton('Lock Screen')).toBeDefined()
    expect(document.activeElement).toBe(dlgButton("Don't Lock"))
    expect(p.sendChord).not.toHaveBeenCalled()
    expect(p.onClose).not.toHaveBeenCalled()
    expect(menu()).toBeNull()
  })

  it('Esc does what Don\'t Lock does: closes with nothing sent', () => {
    const p = open()
    click(byLabel('Lock Screen…'))
    press('Escape')
    expect(dialog()).toBeNull()
    expect(p.sendChord).not.toHaveBeenCalled()
    expect(p.onClose).toHaveBeenCalledTimes(1)
  })

  it('Don\'t Lock closes with nothing sent', () => {
    const p = open()
    click(byLabel('Lock Screen…'))
    click(dlgButton("Don't Lock"))
    expect(dialog()).toBeNull()
    expect(p.sendChord).not.toHaveBeenCalled()
    expect(p.onClose).toHaveBeenCalledTimes(1)
  })

  it('only the Lock Screen button sends the Ctrl+Cmd+Q tap, once, and closes', async () => {
    const p = open()
    click(byLabel('Lock Screen…'))
    await act(async () => { dlgButton('Lock Screen').click() })
    expect(p.sendChord).toHaveBeenCalledTimes(1)
    expect(p.sendChord).toHaveBeenCalledWith(['ControlLeft', 'MetaLeft', 'KeyQ'])
    expect(p.onClose).toHaveBeenCalledTimes(1)
    expect(dialog()).toBeNull()
  })

  it('in a window share every item is greyed with the caption and the dialog cannot open', () => {
    const p = open({ windowShare: true })
    expect(items().every((i) => i.getAttribute('aria-disabled') === 'true')).toBe(true)
    expect(document.querySelector('.desktop-menu__caption')?.textContent).toBe(
      'Not available in a window share. Share the display to use these.',
    )
    click(byLabel('Lock Screen…'))
    click(byLabel('Cmd+Tab'))
    click(byLabel('Next Space'))
    expect(dialog()).toBeNull()
    expect(p.sendChord).not.toHaveBeenCalled()
  })

  it('a window share that starts while the dialog is open still never sends the chord', async () => {
    const sendChord = vi.fn()
    open({ sendChord })
    click(byLabel('Lock Screen…'))
    open({ sendChord, windowShare: true })
    await act(async () => { dlgButton('Lock Screen').click() })
    expect(sendChord).not.toHaveBeenCalled()
  })

  it('a disabledReason (Locked) greys the items with that title', () => {
    const p = open({ disabledReason: 'Locked' })
    expect(items().every((i) => i.getAttribute('aria-disabled') === 'true' && i.getAttribute('title') === 'Locked')).toBe(true)
    click(byLabel('Cmd+Space'))
    expect(p.sendChord).not.toHaveBeenCalled()
  })

  it('renders inside the full-screen element when there is one', () => {
    const fs = document.createElement('div')
    document.body.appendChild(fs)
    Object.defineProperty(document, 'fullscreenElement', { configurable: true, get: () => fs })
    try {
      open()
      expect(fs.contains(menu())).toBe(true)
      click(byLabel('Lock Screen…'))
      expect(fs.contains(dialog())).toBe(true)
    } finally {
      delete (document as unknown as { fullscreenElement?: unknown }).fullscreenElement
      act(() => root.unmount())
      fs.remove()
      root = createRoot(container)
    }
  })

  it('the component adds no markup injection path', () => {
    const src = readFileSync(resolve(__dirname, '../DesktopSendKeysMenu.tsx'), 'utf8')
    expect(src).not.toContain('dangerouslySetInnerHTML')
  })
})

// Phase 25 (SKEY-01..04): the chord table runs once for a Mac that reports nothing and once for a remapped Mac.
const REMAPPED = {
  appSwitcher: { keys: ['MetaLeft', 'Tab'], enabled: true },
  spotlight: { keys: ['AltLeft', 'Space'], enabled: true },
  missionControl: { keys: ['ControlLeft', 'ShiftLeft', 'ArrowUp'], enabled: true },
  spaceLeft: { keys: ['ControlLeft', 'MetaLeft', 'ArrowLeft'], enabled: true },
  spaceRight: { keys: ['ControlLeft', 'MetaLeft', 'ArrowRight'], enabled: true },
  lockScreen: { keys: ['ControlLeft', 'MetaLeft', 'KeyQ'], enabled: true },
  launchpad: { keys: [], enabled: false },
}
const TODAY: Record<string, [string[], string]> = {
  'Cmd+Tab': [['MetaLeft', 'Tab'], '⌘⇥'],
  'Cmd+Space': [['MetaLeft', 'Space'], '⌘Space'],
  'Mission Control': [['ControlLeft', 'ArrowUp'], '⌃↑'],
  'Previous Space': [['ControlLeft', 'ArrowLeft'], '⌃←'],
  'Next Space': [['ControlLeft', 'ArrowRight'], '⌃→'],
  'Lock Screen…': [['ControlLeft', 'MetaLeft', 'KeyQ'], '⌃⌘Q'],
}
const SCENARIOS: { name: string; shortcuts: MacShortcuts | null | undefined; expect: Record<string, [string[], string]> }[] = [
  { name: 'a Mac that reports nothing (v2.0.x, prop omitted)', shortcuts: undefined, expect: TODAY },
  { name: 'a Mac that reports nothing (null)', shortcuts: null, expect: TODAY },
  {
    name: 'a Mac with remapped shortcuts',
    shortcuts: sc(REMAPPED),
    expect: {
      'Cmd+Tab': [['MetaLeft', 'Tab'], '⌘⇥'],
      'Cmd+Space': [['AltLeft', 'Space'], '⌥Space'],
      'Mission Control': [['ControlLeft', 'ShiftLeft', 'ArrowUp'], '⌃⇧↑'],
      'Previous Space': [['ControlLeft', 'MetaLeft', 'ArrowLeft'], '⌃⌘←'],
      'Next Space': [['ControlLeft', 'MetaLeft', 'ArrowRight'], '⌃⌘→'],
      'Lock Screen…': [['ControlLeft', 'MetaLeft', 'KeyQ'], '⌃⌘Q'],
    },
  },
]

describe("Send Keys with the Mac's shortcuts (Phase 25)", () => {
  const dialog = () => document.querySelector<HTMLElement>('[role="dialog"]')
  const dlgButton = (name: string) => Array.from(dialog()!.querySelectorAll('button')).find((b) => b.textContent === name)!

  for (const sn of SCENARIOS) {
    describe(sn.name, () => {
      for (const [label, [codes, glyphs]] of Object.entries(sn.expect)) {
        if (label === 'Lock Screen…') continue
        it(`${label} shows ${glyphs}, taps ${codes.join('+')} once and closes`, () => {
          const p = open({ shortcuts: sn.shortcuts })
          expect(hint(label)).toBe(glyphs)
          click(byLabel(label))
          expect(p.sendChord).toHaveBeenCalledTimes(1)
          expect(p.sendChord).toHaveBeenCalledWith(codes)
          expect(p.onClose).toHaveBeenCalledTimes(1)
          expect(menu()).toBeNull()
        })
      }
      it(`Lock Screen… shows ${sn.expect['Lock Screen…'][1]} and only its confirm sends the chord`, async () => {
        const p = open({ shortcuts: sn.shortcuts })
        expect(hint('Lock Screen…')).toBe(sn.expect['Lock Screen…'][1])
        click(byLabel('Lock Screen…'))
        expect(p.sendChord).not.toHaveBeenCalled()
        await act(async () => { dlgButton('Lock Screen').click() })
        expect(p.sendChord).toHaveBeenCalledTimes(1)
        expect(p.sendChord).toHaveBeenCalledWith(sn.expect['Lock Screen…'][0])
      })
    })
  }

  it('a partial report changes only that item: Previous Space is remapped, the rest fall back', () => {
    const p = open({ shortcuts: sc({ spaceLeft: REMAPPED.spaceLeft }) })
    for (const [label, [, glyphs]] of Object.entries(TODAY)) {
      expect(hint(label)).toBe(label === 'Previous Space' ? '⌃⌘←' : glyphs)
    }
    click(byLabel('Previous Space'))
    expect(p.sendChord).toHaveBeenCalledWith(['ControlLeft', 'MetaLeft', 'ArrowLeft'])
  })

  it('a partial report: Next Space still taps today\'s Ctrl+Right', () => {
    const p = open({ shortcuts: sc({ spaceLeft: REMAPPED.spaceLeft }) })
    click(byLabel('Next Space'))
    expect(p.sendChord).toHaveBeenCalledWith(['ControlLeft', 'ArrowRight'])
  })

  for (const [what, spotlight] of [
    ['enabled false', { keys: [], enabled: false }],
    ['enabled true with no keys', { keys: [], enabled: true }],
  ] as const) {
    it(`spotlight off (${what}): Cmd+Space is disabled, reads Turned off on this Mac, sends nothing and is skipped by the arrows`, () => {
      const p = open({ shortcuts: sc({ spotlight }) })
      expect(byLabel('Cmd+Space').getAttribute('aria-disabled')).toBe('true')
      expect(hint('Cmd+Space')).toBe('Turned off on this Mac')
      click(byLabel('Cmd+Space'))
      expect(p.sendChord).not.toHaveBeenCalled()
      expect(document.activeElement).toBe(byLabel('Cmd+Tab'))
      press('ArrowDown')
      expect(document.activeElement).toBe(byLabel('Mission Control'))
      expect(p.sendChord).not.toHaveBeenCalled()
    })
  }

  it('lockScreen off: Lock Screen… is disabled with the caption and its confirm cannot open', () => {
    const p = open({ shortcuts: sc({ lockScreen: { keys: ['ControlLeft', 'MetaLeft', 'KeyQ'], enabled: false } }) })
    expect(byLabel('Lock Screen…').getAttribute('aria-disabled')).toBe('true')
    expect(hint('Lock Screen…')).toBe('Turned off on this Mac')
    click(byLabel('Lock Screen…'))
    expect(dialog()).toBeNull()
    expect(p.sendChord).not.toHaveBeenCalled()
  })

  for (const over of [{ windowShare: true }, { disabledReason: 'Locked' }] as Partial<DesktopSendKeysMenuProps>[]) {
    it(`inert (${JSON.stringify(over)}) with the remapped report: every item disabled, hints still show the remapped glyphs`, () => {
      const p = open({ ...over, shortcuts: sc(REMAPPED) })
      expect(items().every((i) => i.getAttribute('aria-disabled') === 'true')).toBe(true)
      for (const [label, [, glyphs]] of Object.entries(SCENARIOS[2].expect)) expect(hint(label)).toBe(glyphs)
      if (over.windowShare) {
        expect(document.querySelector('.desktop-menu__caption')?.textContent).toBe(
          'Not available in a window share. Share the display to use these.',
        )
      }
      click(byLabel('Previous Space'))
      click(byLabel('Lock Screen…'))
      expect(dialog()).toBeNull()
      expect(p.sendChord).not.toHaveBeenCalled()
    })
  }
})

describe('chordGlyphs', () => {
  for (const [keys, want] of [
    [['ControlLeft', 'MetaLeft', 'ArrowLeft'], '⌃⌘←'],
    [['MetaLeft', 'Tab'], '⌘⇥'],
    [['MetaLeft', 'Space'], '⌘Space'],
    [['AltLeft', 'MetaLeft', 'Escape'], '⌥⌘⎋'],
    [['ShiftLeft', 'MetaLeft', 'Digit3'], '⇧⌘3'],
    [['F11'], 'F11'],
    [['ControlLeft', 'MetaLeft', 'KeyQ'], '⌃⌘Q'],
    [['MetaLeft', 'ControlLeft', 'ArrowUp'], '⌃⌘↑'],
    [['MetaRight', 'ShiftRight', 'AltRight', 'ControlRight', 'ArrowDown'], '⌃⌥⇧⌘↓'],
    [['MetaLeft', 'Enter'], '⌘↩'],
    [['MetaLeft', 'Backspace'], '⌘⌫'],
  ] as const) {
    it(`${keys.join('+')} reads ${want}`, () => expect(chordGlyphs([...keys])).toBe(want))
  }
})
