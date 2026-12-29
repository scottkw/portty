/**
 * Phase 29 (SSHT-07, SSHT-08): the banner of a lost SSH link and its Reconnect
 * button. A press asks to reconnect and never types anything into the terminal.
 */
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import React, { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'

type Callbacks = {
  onLink?: (link: string | undefined) => void
  onStateChange?: (state: string) => void
  onClose?: (code?: number, reason?: string) => void
  onPasteInterrupted?: (info: { sentBytes: number | null; totalBytes: number }) => void
}

const hoisted = vi.hoisted(() => ({
  state: { callbacks: null as null | Record<string, unknown> },
  reconnect: vi.fn(() => true),
  input: vi.fn(),
  focus: vi.fn(),
  phone: false,
}))

vi.mock('@xterm/xterm', async () => {
  const { vi } = await import('vitest')
  class MockTerminal {
    public cols = 80
    public rows = 24
    public options: Record<string, unknown> = {}
    public unicode = { activeVersion: '6' as string }
    public parser = { registerCsiHandler: vi.fn(() => ({ dispose: () => {} })), registerEscHandler: vi.fn(() => ({ dispose: () => {} })) }
    public element: HTMLElement | null = null
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    public _core: any
    public loadAddon = vi.fn((addon: { activate?: (t: unknown) => void }) => {
      if (typeof addon?.activate === 'function') addon.activate(this)
    })
    public open = vi.fn((container: HTMLElement) => {
      this.element = document.createElement('div')
      container.appendChild(this.element)
    })
    public attachCustomKeyEventHandler = vi.fn()
    public onData = vi.fn(() => ({ dispose: () => {} }))
    public onResize = vi.fn(() => ({ dispose: () => {} }))
    public write = vi.fn((_data: unknown, done?: () => void) => done?.())
    public dispose = vi.fn()
    public focus = () => hoisted.focus()
    public clearTextureAtlas = vi.fn()
    public refresh = vi.fn()
    public resize = vi.fn()
    public registerLinkProvider = vi.fn(() => ({ dispose: () => {} }))
    public buffer = { active: { getLine: () => undefined } }
    constructor(_opts: Record<string, unknown>) {
      this._core = {
        _renderService: { dimensions: { css: { cell: { width: 9, height: 17 } } }, clear: vi.fn() },
        _createRenderer: vi.fn(),
      }
    }
  }
  return { Terminal: MockTerminal }
})
vi.mock('@xterm/addon-fit', () => ({
  FitAddon: class { activate(_t: unknown) {} proposeDimensions() { return { cols: 80, rows: 24 } } },
}))
vi.mock('@xterm/addon-image', () => ({ ImageAddon: class { activate(_t: unknown) {} dispose() {} } }))
vi.mock('@xterm/addon-unicode11', () => ({ Unicode11Addon: class { activate(_t: unknown) {} } }))
vi.mock('@xterm/addon-clipboard', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@xterm/addon-clipboard')>()),
  ClipboardAddon: class {
    constructor(_base64?: unknown, _provider?: unknown) {}
    activate(_t: unknown) {}
    dispose() {}
  },
}))
vi.mock('@xterm/addon-search', () => ({
  SearchAddon: class {
    activate(_t: unknown) {}
    dispose() {}
    onDidChangeResults() { return { dispose: () => {} } }
  },
}))
vi.mock('@xterm/addon-web-links', () => ({
  WebLinksAddon: class {
    constructor(_h?: unknown, _o?: unknown) {}
    activate(_t: unknown) {}
    dispose() {}
  },
}))
vi.mock('@xterm/addon-serialize', () => ({
  SerializeAddon: class { activate(_t: unknown) {} dispose() {} serialize() { return 'screen' } },
}))
vi.mock('@xterm/addon-progress', () => ({
  ProgressAddon: class { activate(_t: unknown) {} dispose() {} onChange() { return { dispose: () => {} } } },
}))
vi.mock('@xterm/addon-webgl', () => ({
  WebglAddon: class { activate(_t: unknown) {} dispose() {} onContextLoss() { return { dispose: () => {} } } },
}))
vi.mock('../../lib/relayClient', () => ({
  RelayClient: class {
    constructor(_port: number, _id: string, callbacks: Record<string, unknown>) { hoisted.state.callbacks = callbacks }
    sendInput(data: string) { hoisted.input(data) }
    sendReconnect() { return hoisted.reconnect() }
    sendResize() {}
    sendClaim() {}
    sendPathClick() {}
    resumePoint() { return 10 }
    close() {}
  },
  RECONNECT: { bannerDelayMs: 3000 },
}))
vi.mock('../../lib/webglProbe', () => ({ isSoftwareWebGL: () => false }))
vi.mock('../../lib/phoneQuery', () => ({ usePhone: () => hoisted.phone, isPhone: () => hoisted.phone }))
vi.mock('../../wailsjs/go/main/App', () => ({ SetSearchConfig: () => Promise.resolve(), OpenRemotePort: vi.fn() }))
vi.mock('../../wailsjs/go/models', () => ({ daemon: { SearchConfig: class { constructor(_o: unknown) {} } } }))

class MockResizeObserver {
  observe() {}
  unobserve() {}
  disconnect() {}
}
;(globalThis as unknown as { ResizeObserver: typeof MockResizeObserver }).ResizeObserver = MockResizeObserver
;(globalThis as unknown as { IS_REACT_ACT_ENVIRONMENT: boolean }).IS_REACT_ACT_ENVIRONMENT = true

import { TerminalPanel } from '../TerminalPanel'

const LOST = 'SSH connection lost.'
const GONE = "SSH connection lost. This tab can't reconnect."
const OWN = 'Connection lost — reconnecting…'
const TABS = [['host tab', {}], ['peer tab', { remote: true }], ['browser', { wsURL: 'wss://h/ws', canWrite: true }]] as const

describe('SSH tab: a lost link (SSHT-07, SSHT-08)', () => {
  let container: HTMLElement
  let root: Root
  let session = 0

  beforeEach(() => {
    session++
    hoisted.state.callbacks = null
    hoisted.reconnect.mockReset().mockReturnValue(true)
    hoisted.input.mockReset()
    hoisted.focus.mockReset()
    hoisted.phone = false
    container = document.createElement('div')
    document.body.appendChild(container)
    root = createRoot(container)
  })

  afterEach(() => {
    act(() => root.unmount())
    container.remove()
    vi.useRealTimers()
  })

  function render(extra: object = {}) {
    act(() => {
      root.render(React.createElement(TerminalPanel, {
        sessionId: `l${session}`, isActive: true, relayPort: 1234, fontSize: 13,
        onFontSizeChange: () => {}, theme: {}, hostLabel: 'office-air', ...extra,
      } as never))
    })
  }
  const callbacks = () => hoisted.state.callbacks as Callbacks
  const link = (state: string | undefined) => act(() => callbacks().onLink?.(state))
  const banners = () => Array.from(container.querySelectorAll('[role="status"] .banner__message')).map((e) => e.textContent)
  const button = () => Array.from(container.querySelectorAll('button')).find((b) => b.textContent === 'Reconnect')
  const key = (type: 'keydown' | 'keyup', k: string, target: EventTarget = button()!, repeat = false) =>
    act(() => { target.dispatchEvent(new KeyboardEvent(type, { key: k, bubbles: true, repeat })) })
  const click = () => act(() => { button()?.click() })

  it.each(TABS)('%s: lost shows the text and Reconnect; up, connecting and unknown show nothing', (_name, props) => {
    render(props)
    for (const state of [undefined, 'up', 'connecting']) {
      link(state)
      expect(banners()).toEqual([])
    }
    link('lost')
    expect(banners()).toEqual([LOST])
    expect(button()).toBeDefined()
    expect(container.querySelector('.banner__dismiss')).toBeNull()
    expect(hoisted.focus).not.toHaveBeenCalled()
    link('connecting')
    expect(banners()).toEqual([])
  })

  it('a viewer that may not write gets the text alone; a gone tab has no button', () => {
    render({ wsURL: 'wss://h/ws', canWrite: false })
    link('lost')
    expect(banners()).toEqual([LOST])
    expect(button()).toBeUndefined()
    render({ wsURL: 'wss://h/ws', canWrite: true })
    link('gone')
    expect(banners()).toEqual([GONE])
    expect(button()).toBeUndefined()
  })

  it('a press sends one request and no input, disables the button and focuses the terminal', () => {
    render()
    link('lost')
    click()
    expect(button()!.getAttribute('aria-disabled')).toBe('true')
    click()
    expect(hoisted.reconnect).toHaveBeenCalledTimes(1)
    expect(hoisted.input).not.toHaveBeenCalled()
    expect(hoisted.focus).toHaveBeenCalledTimes(1)
    link('lost') // the next report: it failed
    expect(button()!.getAttribute('aria-disabled')).toBeNull()
  })

  it('a request that could not be sent leaves the button usable', () => {
    hoisted.reconnect.mockReturnValue(false)
    render()
    link('lost')
    click()
    expect(button()!.getAttribute('aria-disabled')).toBeNull()
  })

  it('on a touch device the focus stays where it is', () => {
    hoisted.phone = true
    render()
    link('lost')
    click()
    expect(hoisted.reconnect).toHaveBeenCalledTimes(1)
    expect(hoisted.focus).not.toHaveBeenCalled()
  })

  // Return activates a button on keydown, and again for every repeat.
  it.each([['stays', false], ['has left', true]])('Return held down: one request, focus only after it is up (the banner %s)', (_name, leaves) => {
    render()
    link('lost')
    key('keydown', 'Enter')
    click()
    for (let i = 0; i < 3 && button(); i++) {
      key('keydown', 'Enter', button()!, true)
      click()
    }
    if (leaves) link('connecting')
    expect(hoisted.reconnect).toHaveBeenCalledTimes(1)
    expect(hoisted.focus).not.toHaveBeenCalled()
    expect(hoisted.input).not.toHaveBeenCalled()
    key('keyup', 'Shift', document.body)
    expect(hoisted.focus).not.toHaveBeenCalled()
    key('keyup', 'Enter', document.body)
    expect(hoisted.focus).toHaveBeenCalledTimes(1)
    key('keyup', 'Enter', document.body)
    expect(hoisted.focus).toHaveBeenCalledTimes(1)
  })

  it('Return held down and released in another app: a later Return moves no focus', () => {
    render()
    link('lost')
    key('keydown', 'Enter')
    click()
    act(() => { window.dispatchEvent(new Event('blur')) })
    key('keyup', 'Enter', document.body)
    expect(hoisted.reconnect).toHaveBeenCalledTimes(1)
    expect(hoisted.focus).not.toHaveBeenCalled()
  })

  // Space activates a button once, after the key is up.
  it('Space: one request, then the terminal is focused', () => {
    render()
    link('lost')
    key('keydown', ' ')
    key('keydown', ' ', button()!, true)
    expect(hoisted.focus).not.toHaveBeenCalled()
    key('keyup', ' ')
    click()
    expect(hoisted.reconnect).toHaveBeenCalledTimes(1)
    expect(hoisted.focus).toHaveBeenCalledTimes(1)
    expect(hoisted.input).not.toHaveBeenCalled()
  })

  it('one banner: the own link and the end of the session come first, notices last', () => {
    vi.useFakeTimers()
    render({ wsURL: 'wss://h/ws' })
    act(() => callbacks().onPasteInterrupted?.({ sentBytes: 2048, totalBytes: 4096 }))
    link('lost')
    expect(banners()).toEqual([LOST])
    act(() => callbacks().onStateChange?.('reconnecting'))
    act(() => { vi.advanceTimersByTime(3000) })
    expect(banners()).toContain(OWN)
    expect(banners()).not.toContain(LOST)
    act(() => callbacks().onStateChange?.('open'))
    expect(banners()).toEqual([LOST])
    link('up')
    expect(banners()).toEqual(['Paste interrupted: 2 of 4 KB sent'])
    link('lost')
    act(() => callbacks().onClose?.(1000, 'session ended'))
    expect(banners()).not.toContain(LOST)
  })
})
