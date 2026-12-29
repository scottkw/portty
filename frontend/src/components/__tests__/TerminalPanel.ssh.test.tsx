/**
 * Phase 28 (SSHT-09): what a server prints in an SSH tab can't open a localhost
 * address or read the clipboard. xterm, the addons, RelayClient and the App
 * binding are mocked (as in TerminalPanel.remotePort.test.tsx); the clipboard
 * addon's mock keeps the provider the panel hands it, around the real browser one.
 */
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import React, { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'

type Handler = (event: MouseEvent, uri: string) => void
type Provider = { readText: (sel: string) => string | Promise<string>; writeText: (sel: string, text: string) => void | Promise<void> }
type LinkHandler = { activate: (event: MouseEvent, text: string, range: unknown) => void }

const hoisted = vi.hoisted(() => ({
  state: {
    handler: null as null | ((event: MouseEvent, uri: string) => void),
    provider: null as unknown,
    options: null as null | Record<string, unknown>,
    callbacks: null as null | { onSSH?: () => void },
  },
  openRemotePort: vi.fn(),
  openLink: vi.fn(),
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
    public clearTextureAtlas = vi.fn()
    public refresh = vi.fn()
    public resize = vi.fn()
    public registerLinkProvider = vi.fn(() => ({ dispose: () => {} }))
    public buffer = { active: { getLine: () => undefined } }
    constructor(_opts: Record<string, unknown>) {
      hoisted.state.options = this.options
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
    constructor(_base64?: unknown, provider?: unknown) { hoisted.state.provider = provider }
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
    constructor(h: (event: MouseEvent, uri: string) => void, _o?: unknown) { hoisted.state.handler = h }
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
    constructor(_port: number, _id: string, callbacks: { onSSH?: () => void }) { hoisted.state.callbacks = callbacks }
    sendInput() {}
    sendResize() {}
    sendClaim() {}
    sendPathClick() {}
    resumePoint() { return 10 }
    close() {}
  },
  RECONNECT: { bannerDelayMs: 3000 },
}))
vi.mock('../../lib/webglProbe', () => ({ isSoftwareWebGL: () => false }))
vi.mock('../../wailsjs/go/main/App', () => ({
  SetSearchConfig: () => Promise.resolve(),
  OpenRemotePort: (...args: unknown[]) => hoisted.openRemotePort(...args),
}))
vi.mock('../../wailsjs/go/models', () => ({ daemon: { SearchConfig: class { constructor(_o: unknown) {} } } }))
vi.mock('../../lib/openLink', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../../lib/openLink')>()),
  openLink: (url: string) => hoisted.openLink(url),
}))

class MockResizeObserver {
  observe() {}
  unobserve() {}
  disconnect() {}
}
;(globalThis as unknown as { ResizeObserver: typeof MockResizeObserver }).ResizeObserver = MockResizeObserver
;(globalThis as unknown as { IS_REACT_ACT_ENVIRONMENT: boolean }).IS_REACT_ACT_ENVIRONMENT = true

import { TerminalPanel } from '../TerminalPanel'

const NOTICE = "Links to localhost don't open from an SSH tab."
const META = { metaKey: true, ctrlKey: false, clientX: 5, clientY: 5 } as MouseEvent
const PLAIN = { metaKey: false, ctrlKey: false, clientX: 5, clientY: 5 } as MouseEvent
const LOOPBACKS = ['http://localhost:8000/', 'http://127.1:3000', 'https://[::1]:8443/a', 'http://app.localhost/)']
const TABS = [['host tab', {}], ['peer tab', { remote: true }]] as const

describe('SSH tab: what a server cannot do (SSHT-09)', () => {
  let container: HTMLElement
  let root: Root
  const readText = vi.fn(() => Promise.resolve('the clipboard'))
  const writeText = vi.fn((_text: string) => Promise.resolve())
  const origPlatform = Object.getOwnPropertyDescriptor(navigator, 'platform')
  const origClipboard = Object.getOwnPropertyDescriptor(navigator, 'clipboard')

  let session = 0

  beforeEach(() => {
    session++ // peer snapshots outlive a test, keyed by session
    Object.assign(hoisted.state, { handler: null, provider: null, options: null, callbacks: null })
    hoisted.openRemotePort.mockReset().mockResolvedValue({ status: 'open', url: 'http://localhost:1/', host: '', port: 1, errorCode: '' })
    hoisted.openLink.mockReset()
    readText.mockClear()
    writeText.mockClear()
    Object.defineProperty(navigator, 'platform', { value: 'MacIntel', configurable: true })
    Object.defineProperty(navigator, 'clipboard', { value: { readText, writeText }, configurable: true })
    container = document.createElement('div')
    document.body.appendChild(container)
    root = createRoot(container)
  })

  afterEach(() => {
    act(() => root.unmount())
    container.remove()
    if (origPlatform) Object.defineProperty(navigator, 'platform', origPlatform)
    if (origClipboard) Object.defineProperty(navigator, 'clipboard', origClipboard)
    else delete (navigator as { clipboard?: unknown }).clipboard
  })

  function render(extra: object = {}) {
    act(() => {
      root.render(React.createElement(TerminalPanel, {
        sessionId: `s${session}`, isActive: true, relayPort: 1234, fontSize: 13,
        onFontSizeChange: () => {}, theme: {}, hostLabel: 'office-air',
        pluginConfig: { webLinks: true, clipboard: true, webLinksConfig: { modifier: 'cmd' } }, ...extra,
      } as never))
    })
  }
  const ssh = () => act(() => hoisted.state.callbacks?.onSSH?.())
  const click = async (uri: string, event: MouseEvent = META) => {
    await act(async () => { (hoisted.state.handler as Handler)(event, uri) })
  }
  const linkHandler = () => hoisted.state.options?.linkHandler as LinkHandler | undefined
  const hidden = async (uri: string) => {
    await act(async () => { linkHandler()!.activate(PLAIN, uri, {}) })
  }
  const provider = () => hoisted.state.provider as Provider
  const notice = () => container.querySelector('[role="status"] .banner__message')?.textContent
  const dialog = () => document.querySelector('[role="dialog"]')

  it.each(TABS)('%s: a printed localhost link opens nothing and says why', async (_name, props) => {
    render(props)
    ssh()
    for (const uri of LOOPBACKS) await click(uri)
    expect(hoisted.openLink).not.toHaveBeenCalled()
    expect(hoisted.openRemotePort).not.toHaveBeenCalled()
    expect(dialog()).toBeNull()
    expect(notice()).toBe(NOTICE)
  })

  it('without the modifier nothing happens at all', async () => {
    render()
    ssh()
    await click(LOOPBACKS[0], PLAIN)
    expect(notice()).toBeUndefined()
  })

  it('a normal web link opens as in a shell tab', async () => {
    render()
    ssh()
    await click('https://example.com/docs')
    expect(hoisted.openLink).toHaveBeenCalledExactlyOnceWith('https://example.com/docs')
    expect(notice()).toBeUndefined()
  })

  it.each(TABS)('%s: a hidden (OSC 8) localhost link gets the notice and nothing else', async (_name, props) => {
    render(props)
    ssh()
    for (const uri of LOOPBACKS) await hidden(uri)
    expect(notice()).toBe(NOTICE)
    expect(dialog()).toBeNull()
    expect(hoisted.openLink).not.toHaveBeenCalled()
    expect(hoisted.openRemotePort).not.toHaveBeenCalled()
  })

  it('a hidden link to another site asks first, shows the address and opens after Continue', async () => {
    render()
    ssh()
    const uri = 'https://example.com/a/very/long/path?token=1'
    await hidden(uri)
    expect(hoisted.openLink).not.toHaveBeenCalled()
    expect(dialog()?.textContent).toContain('This link displays one address but points to another.')
    expect(dialog()?.querySelector('code')?.textContent).toBe(uri)
    const go = Array.from(dialog()!.querySelectorAll('button')).find((b) => b.textContent === 'Continue to site')!
    await act(async () => go.click())
    expect(hoisted.openLink).toHaveBeenCalledExactlyOnceWith(uri)
    expect(dialog()).toBeNull()
  })

  it('a hidden javascript: or file: target does nothing', async () => {
    render()
    ssh()
    await hidden('javascript:alert(1)')
    await hidden('file:///etc/hosts')
    expect(dialog()).toBeNull()
    expect(notice()).toBeUndefined()
    expect(hoisted.openLink).not.toHaveBeenCalled()
  })

  it('the server cannot read the clipboard; it can still write it', async () => {
    render()
    ssh()
    expect(await provider().readText('c')).toBe('')
    expect(readText).not.toHaveBeenCalled()
    await provider().writeText('c', 'from the server')
    expect(writeText).toHaveBeenCalledExactlyOnceWith('from the server')
  })

  it('a clipboard addon loaded after the meta arrived refuses reads too', async () => {
    render({ pluginConfig: { webLinks: true, clipboard: false } })
    ssh()
    render()
    expect(await provider().readText('c')).toBe('')
    expect(readText).not.toHaveBeenCalled()
  })

  it('shell tab: no link handler, the clipboard reads, a peer localhost link goes through the port forward', async () => {
    render({ remote: true })
    expect(linkHandler()).toBeUndefined()
    expect(await provider().readText('c')).toBe('the clipboard')
    await click('http://localhost:8000/')
    expect(hoisted.openRemotePort).toHaveBeenCalledExactlyOnceWith(`s${session}`, 'http://localhost:8000/', false)
    expect(notice()).toBeUndefined()
  })

  // HARD-05: a returning peer tab shows its saved screen before (or, with the host
  // asleep, without) the replay meta that would say "SSH" again.
  it('a peer tab restored from its snapshot is locked before any meta arrives', async () => {
    render({ remote: true, snapshotHost: 'office-air' })
    ssh()
    act(() => root.render(React.createElement('div')))
    Object.assign(hoisted.state, { handler: null, provider: null, options: null, callbacks: null })
    render({ remote: true, snapshotHost: 'office-air' })
    expect(linkHandler()).toBeDefined()
    await click('http://localhost:8000/')
    expect(notice()).toBe(NOTICE)
    expect(await provider().readText('c')).toBe('')
    expect(hoisted.openRemotePort).not.toHaveBeenCalled()
  })
})
