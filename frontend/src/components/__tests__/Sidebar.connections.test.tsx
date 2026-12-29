import { describe, it, expect, vi, afterEach } from 'vitest'
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { Sidebar } from '../Sidebar'
import type { SessionInfo } from '../../wailsjs/go/main/App'

// Portty 28 (CONN-03, SSHT-01): the sidebar's Connections group.

function session(id: string, name: string, alias?: string, extra: Partial<SessionInfo> = {}): SessionInfo {
  return {
    id, name, state: 'running', status: 'running', createdAt: '2026-01-01T00:00:00Z', hostname: '',
    webEnabled: false, viewerCount: 0, workDir: '/', ssh: alias ? { alias, name: alias, server: alias } : undefined,
    ...extra,
  }
}

type Props = Parameters<typeof Sidebar>[0]

let container: HTMLDivElement | null = null
let root: Root | null = null

function render(overrides: Partial<Props> = {}) {
  container = document.createElement('div')
  document.body.appendChild(container)
  root = createRoot(container)
  const props: Props = {
    sessions: [],
    activeTab: null,
    onOpenLocal: vi.fn(),
    peerView: { kind: 'none' },
    onOpenPeer: vi.fn(),
    onHide: vi.fn(),
    onRename: vi.fn(),
    onEndSession: vi.fn(),
    onShareToggle: vi.fn(),
    onNewSession: vi.fn(),
    tailscaleHealth: { connected: true, hasCerts: true, ip: '100.64.0.1', domain: 'a.tail1.ts.net' },
    connections: { hosts: ['box'], configStatus: 'ok', saved: [], savedStatus: 'ok', savedPath: '' },
    onOpenConnection: vi.fn(),
    onConnectNew: vi.fn(),
    ...overrides,
  }
  const rerender = (next: Partial<Props>) => act(() => root!.render(<Sidebar {...Object.assign(props, next)} />))
  rerender({})
  return { c: container, props, rerender }
}

afterEach(() => {
  if (root) act(() => root!.unmount())
  container?.remove()
  container = null
  root = null
})

function group(c: HTMLElement, label: string): HTMLElement | undefined {
  return Array.from(c.querySelectorAll('h2')).find((h) => h.textContent === label)?.closest('section') ?? undefined
}
const buttons = (el: HTMLElement) => Array.from(el.querySelectorAll<HTMLButtonElement>('button.sidebar__row'))
const connectionRow = (c: HTMLElement, name = 'box') =>
  c.querySelector<HTMLButtonElement>(`button[aria-label="${name}, from SSH config"]`)!
const sessionButton = (c: HTMLElement, name: string) =>
  buttons(c).find((b) => !b.hasAttribute('aria-label') && b.textContent === name)!
const menuItems = () => Array.from(document.querySelectorAll<HTMLButtonElement>('[role^="menuitem"]'))
const openMenu = (el: HTMLElement) => act(() => { el.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true })) })
const key = (el: HTMLElement, init: KeyboardEventInit) =>
  act(() => { el.dispatchEvent(new KeyboardEvent('keydown', { bubbles: true, ...init })) })
const escape = () => act(() => { document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' })) })

describe('Sidebar: Connections', () => {
  it('comes last, and only when App passes the list', () => {
    const { c } = render()
    expect(Array.from(c.querySelectorAll('h2'), (h) => h.textContent)).toEqual(['This Mac', 'Other Macs', 'Connections'])
    act(() => root!.unmount())
    root = null
    container!.remove()
    const { c: web } = render({ connections: undefined })
    expect(group(web, 'Connections')).toBeUndefined()
  })

  it('shows a long host name whole on hover over the name, and the file on the rest of the row', () => {
    const long = 'a-very-long-host-alias.internal.example.com'
    const { c } = render({ connections: { hosts: [long], configStatus: 'ok', saved: [], savedStatus: 'ok', savedPath: '' } })
    const row = connectionRow(c, long)
    expect(row.querySelector('.sidebar__row-name')!.getAttribute('title')).toBe(long)
    expect(row.title).toBe('From ~/.ssh/config')
  })

  it('never lists an SSH session under This Mac, which keeps its New Session row and visible +', () => {
    const { c } = render({ sessions: [session('s', 'box', 'box')] })
    const local = group(c, 'This Mac')!
    expect(buttons(local).map((b) => b.getAttribute('aria-label'))).toEqual(['New Session'])
    expect(local.classList.contains('sidebar__group--empty')).toBe(true)
    expect(buttons(group(c, 'Connections')!).map((b) => b.textContent)).toEqual(['boxconfig', 'box'])
  })

  it('names a config row, shows its mark and calls onOpenConnection on a click', () => {
    const { c, props } = render()
    const row = connectionRow(c)
    expect(row.title).toBe('From ~/.ssh/config')
    expect(row.querySelector('.sidebar__row-hint')!.textContent).toBe('config')
    act(() => row.click())
    expect(props.onOpenConnection).toHaveBeenCalledWith(expect.objectContaining({ key: 'config:box', alias: 'box' }))
    expect(props.onConnectNew).not.toHaveBeenCalled()
  })

  it('offers Connect, or Connect in New Tab when a session runs, by right-click and from the keyboard', () => {
    const { c, props, rerender } = render()
    for (const open of [
      () => openMenu(connectionRow(c)),
      () => key(connectionRow(c), { key: 'F10', shiftKey: true }),
      () => key(connectionRow(c), { key: 'ContextMenu' }),
    ]) {
      open()
      expect(menuItems().map((i) => i.textContent)).toEqual(['Connect'])
      escape()
    }
    rerender({ sessions: [session('s', 'box', 'box')] })
    openMenu(connectionRow(c))
    expect(menuItems().map((i) => i.textContent)).toEqual(['Connect in New Tab'])
    act(() => menuItems()[0].click())
    expect(props.onConnectNew).toHaveBeenCalledWith(expect.objectContaining({ key: 'config:box' }))
    expect(props.onOpenConnection).not.toHaveBeenCalled()
  })

  it('nests sessions in a list named by the connection, and they work like shell rows', () => {
    const sessions = [session('s1', 'box', 'box'), session('s2', 'migration', 'box', { webEnabled: true })]
    const { c, props } = render({ sessions, activeTab: { id: 's2', name: 'migration', sessionId: 's2' } })
    const nested = group(c, 'Connections')!.querySelector('ul.sidebar__rows--nested')!
    expect(c.querySelector(`#${nested.getAttribute('aria-labelledby')}`)!.textContent).toBe('box')
    expect(Array.from(nested.querySelectorAll('.sidebar__row-name'), (n) => n.textContent)).toEqual(['box', 'migration'])
    expect(nested.querySelectorAll('[aria-label="Shared"]').length).toBe(1)
    expect(Array.from(c.querySelectorAll('[aria-current="page"]'), (e) => e.textContent)).toEqual(['migration'])

    act(() => sessionButton(c, 'box').click())
    expect(props.onOpenLocal).toHaveBeenCalledWith('s1', 'box')

    openMenu(sessionButton(c, 'migration'))
    expect(menuItems().map((i) => i.textContent)).toEqual(['Rename', 'Stop Sharing', 'End Session…'])
    act(() => menuItems()[1].click())
    expect(props.onShareToggle).toHaveBeenCalledWith('s2', false)
    openMenu(sessionButton(c, 'box'))
    act(() => menuItems()[2].click())
    expect(props.onEndSession).toHaveBeenCalledWith('s1')

    act(() => {
      sessionButton(c, 'box').querySelector('.sidebar__row-name')!.dispatchEvent(new MouseEvent('dblclick', { bubbles: true }))
    })
    expect(c.querySelector('ul.sidebar__rows--nested input[aria-label="Session name"]')).not.toBeNull()
  })

  it('keeps a host that left the file as a heading without button or menu', () => {
    const { c } = render({ sessions: [session('s', 'old', 'old')] })
    const heading = group(c, 'Connections')!.querySelector<HTMLElement>('div.sidebar__host')!
    expect(heading.textContent).toBe('oldnot listed')
    openMenu(heading)
    expect(menuItems()).toEqual([])
    expect(sessionButton(c, 'old')).toBeDefined()
  })

  it('says what is wrong with the file, or where hosts come from, and nothing before the first read', () => {
    const { c, rerender } = render({ connections: null })
    const notes = () => Array.from(group(c, 'Connections')!.querySelectorAll('li'), (li) => li.textContent)
    expect(notes()).toEqual([])
    rerender({ connections: { hosts: [], configStatus: 'none', saved: [], savedStatus: 'ok', savedPath: '' } })
    expect(notes()).toEqual(['Hosts in ~/.ssh/config also appear here.'])
    rerender({ connections: { hosts: [], configStatus: 'unreadable', saved: [], savedStatus: 'ok', savedPath: '' } })
    expect(notes()).toEqual(["Couldn't read ~/.ssh/config, so its hosts aren't listed. Check that you can open the file."])
    rerender({ connections: { hosts: ['box'], configStatus: 'partial', saved: [], savedStatus: 'ok', savedPath: '' } })
    expect(notes()).toEqual(["Some of ~/.ssh/config couldn't be read. Check the files it includes.", 'boxconfig'])
  })

  it('scrolls the active row into view when the active tab changes', () => {
    const scrolled: [string | null, unknown][] = []
    HTMLElement.prototype.scrollIntoView = function (arg) { scrolled.push([this.textContent, arg]) }
    try {
      const sessions = [session('a', 'alpha'), session('s', 'box', 'box')]
      const { rerender } = render({ sessions })
      expect(scrolled).toEqual([])
      rerender({ activeTab: { id: 's', name: 'box', sessionId: 's' } })
      rerender({ sessions: [...sessions] }) // a poll alone does not move the list
      rerender({ activeTab: { id: 'a', name: 'alpha', sessionId: 'a' } })
      expect(scrolled).toEqual([['box', { block: 'nearest' }], ['alpha', { block: 'nearest' }]])
    } finally {
      delete (HTMLElement.prototype as { scrollIntoView?: unknown }).scrollIntoView
    }
  })
})
