import { describe, it, expect, vi, afterEach } from 'vitest'
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { Sidebar } from '../Sidebar'
import type { SavedConnection, SessionInfo } from '../../wailsjs/go/main/App'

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
    onNewConnection: vi.fn(),
    onEditConnection: vi.fn(),
    onDuplicateConnection: vi.fn(),
    onDeleteConnection: vi.fn(),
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

describe('Sidebar: a disconnected SSH tab (SSHT-08)', () => {
  const session = (link?: string) => ({
    id: 'a', name: 'box', state: 'running', status: 'idle', createdAt: '2026-01-01T00:00:00Z', hostname: '',
    webEnabled: true, viewerCount: 0, workDir: '', ssh: { alias: 'box', name: 'box', server: 'box', link },
  })

  it.each(['lost', 'gone'])('%s: the word disconnected, part of the name, before the Shared icon', (link) => {
    const { c } = render({ sessions: [session(link)] })
    const row = c.querySelector<HTMLButtonElement>('button[title="SSH connection lost"]')!
    expect(row.textContent).toBe('boxdisconnected')
    expect(row.hasAttribute('aria-label')).toBe(false)
    const word = row.querySelector('.sidebar__row-hint')!
    expect(word.textContent).toBe('disconnected')
    expect(word.hasAttribute('aria-hidden')).toBe(false)
    expect(word.compareDocumentPosition(row.querySelector('[aria-label="Shared"]')!) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
  })

  it.each([undefined, 'up', 'connecting'])('%s: neither word nor title', (link) => {
    const { c } = render({ sessions: [session(link)] })
    expect(c.textContent).not.toContain('disconnected')
    expect(c.querySelector('[title="SSH connection lost"]')).toBeNull()
  })
})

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
    expect(props.onOpenConnection).toHaveBeenCalledWith(expect.objectContaining({ key: 'config:box', alias: 'box' }), false)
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
      expect(menuItems().map((i) => i.textContent)).toEqual(['Connect', 'Open SFTP'])
      escape()
    }
    rerender({ sessions: [session('s', 'box', 'box')] })
    openMenu(connectionRow(c))
    expect(menuItems().map((i) => i.textContent)).toEqual(['Connect in New Tab', 'Open SFTP'])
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
    expect(props.onOpenLocal).toHaveBeenCalledWith('s1', 'box', false)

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
    expect(notes()).toEqual(['New Connection', 'Hosts in ~/.ssh/config also appear here.'])
    rerender({ connections: { hosts: [], configStatus: 'unreadable', saved: [], savedStatus: 'ok', savedPath: '' } })
    expect(notes()).toEqual(["Couldn't read ~/.ssh/config, so its hosts aren't listed. Check that you can open the file.", 'New Connection'])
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

function saved(id: string, displayName: string, extra: Partial<SavedConnection> = {}): SavedConnection {
  return { id, name: '', host: 'h.lan', port: '', user: '', auth: 'auto', keyFile: '', offerToSave: '', displayName, ...extra }
}
const lists = (conns: SavedConnection[], hosts: string[] = [], extra: { savedStatus?: string; configStatus?: string } = {}) =>
  ({ hosts, configStatus: 'ok', saved: conns, savedStatus: 'ok', savedPath: '~/Library/Application Support/portty/connections.json', ...extra })
const savedRow = (c: HTMLElement, name: string) =>
  buttons(group(c, 'Connections')!).find((b) => !b.hasAttribute('aria-label') && b.querySelector('.sidebar__row-name')?.textContent === name)!
const add = (c: HTMLElement) => c.querySelector<HTMLButtonElement>('button[aria-label="New Connection"]')!
const actionRow = (c: HTMLElement) => Array.from(c.querySelectorAll<HTMLButtonElement>('.sidebar__row--action')).find((b) => b.textContent === 'New Connection')
const labels = () => menuItems().map((i) => i.textContent)
const inert = () => menuItems().filter((i) => i.getAttribute('aria-disabled') === 'true').map((i) => i.textContent)
const described = (el: Element) => document.getElementById(el.getAttribute('aria-describedby') ?? '')?.textContent
const separators = () => document.querySelectorAll('.context-menu__separator').length
const click = (el: HTMLElement) => act(() => { el.click() })

describe('Sidebar: saved connections', () => {
  it('lists a saved and a config host of one name, told apart by mark, tooltip and name', () => {
    const { c, props } = render({ connections: lists([saved('1', 'web', { user: 'me', port: '2222' })], ['web']) })
    const own = savedRow(c, 'web')
    expect(own.textContent).toBe('web')
    expect(own.title).toBe('me@h.lan:2222')
    expect(own.querySelector('.sidebar__row-name')!.getAttribute('title')).toBe('web')
    expect(connectionRow(c, 'web').textContent).toBe('webconfig')
    click(own)
    expect(props.onOpenConnection).toHaveBeenCalledWith(expect.objectContaining({ key: 'saved:1' }), false)
  })

  it.each([
    [{ user: '', port: '' }, 'h.lan'],
    [{ user: 'me', port: '' }, 'me@h.lan'],
    [{ user: '', port: '22' }, 'h.lan:22'],
  ])('leaves unset parts out of the tooltip: %o', (extra, title) => {
    const { c } = render({ connections: lists([saved('1', 'n', extra)]) })
    expect(savedRow(c, 'n').title).toBe(title)
  })

  it('opens the sheet from + always, and from a New Connection row only when nothing is listed', () => {
    const { c, props, rerender } = render({ connections: lists([], [], { configStatus: 'none' }) })
    expect(add(c).title).toBe('New Connection')
    expect(group(c, 'Connections')!.classList.contains('sidebar__group--empty')).toBe(true)
    click(add(c))
    click(actionRow(c)!)
    expect(props.onNewConnection).toHaveBeenCalledTimes(2)
    expect(group(c, 'Connections')!.textContent).toContain('Hosts in ~/.ssh/config also appear here.')
    for (const l of [lists([saved('1', 'n')]), lists([], ['box'])]) {
      rerender({ connections: l })
      expect(actionRow(c)).toBeUndefined()
      expect(group(c, 'Connections')!.textContent).not.toContain('also appear here')
      expect(add(c)).not.toBeNull()
    }
  })

  it('gives each kind of row its menu', () => {
    const conn = saved('1', 'mine')
    const bad = saved('2', 'bad', { fieldErrors: { host: 'x' } })
    const running = session('s', 'mine', undefined, { ssh: { connectionId: '1', name: 'mine', server: 'h.lan' } })
    const { c, props, rerender } = render({ connections: lists([conn, bad], ['box']) })

    openMenu(savedRow(c, 'mine'))
    expect(labels()).toEqual(['Connect', 'Open SFTP', 'Edit…', 'Duplicate…', 'Delete…'])
    expect(separators()).toBe(2)
    expect(inert()).toEqual([])
    click(menuItems()[0])
    expect(props.onConnectNew).toHaveBeenCalledWith(expect.objectContaining({ key: 'saved:1' }))
    for (const [item, fn] of [['Edit…', props.onEditConnection], ['Duplicate…', props.onDuplicateConnection], ['Delete…', props.onDeleteConnection]] as const) {
      openMenu(savedRow(c, 'mine'))
      click(menuItems().find((i) => i.textContent === item)!)
      expect(fn).toHaveBeenLastCalledWith(conn)
    }

    openMenu(savedRow(c, 'bad'))
    expect(labels()).toEqual(['Edit…', 'Delete…'])
    expect(separators()).toBe(1)
    escape()

    openMenu(connectionRow(c))
    expect(labels()).toEqual(['Connect', 'Open SFTP'])
    escape()

    rerender({ sessions: [running] })
    openMenu(savedRow(c, 'mine'))
    expect(labels()).toEqual(['Connect in New Tab', 'Open SFTP', 'Edit…', 'Duplicate…', 'Delete…'])
  })

  // Phase 32: deleted on another Mac, and still here.
  it('marks one that another Mac deleted, and offers to keep it right before Edit…', () => {
    const conn = saved('1', 'mine', { state: 'marked' })
    const bad = saved('2', 'bad', { state: 'marked', fieldErrors: { host: 'x' } })
    const onKeepConnection = vi.fn()
    const { c, props, rerender } = render({ connections: lists([conn, bad]), onKeepConnection })
    const hint = () => savedRow(c, 'mine').querySelector('.sidebar__row-hint')
    expect([hint()!.textContent, hint()!.getAttribute('title')]).toEqual(['deleted elsewhere', 'Deleted on another Mac. This Mac has its own private key for it.'])
    expect(savedRow(c, 'mine').hasAttribute('aria-label')).toBe(false) // so the hint is read after the name
    openMenu(savedRow(c, 'mine'))
    expect(labels()).toEqual(['Connect', 'Open SFTP', 'Keep on This Mac', 'Edit…', 'Duplicate…', 'Delete…'])
    expect(separators()).toBe(2)
    click(menuItems()[2])
    expect(onKeepConnection).toHaveBeenCalledWith(conn)
    openMenu(savedRow(c, 'bad'))
    expect(labels()).toEqual(['Keep on This Mac', 'Edit…', 'Delete…'])
    expect(separators()).toBe(1)
    escape()

    rerender({ connections: lists([saved('1', 'mine', { state: 'kept' })]) })
    expect(hint()).toBeNull()
    rerender({ syncOn: true })
    expect(hint()!.textContent).toBe('not synced')
    openMenu(savedRow(c, 'mine'))
    expect(labels()).toEqual(['Connect', 'Open SFTP', 'Edit…', 'Duplicate…', 'Delete…'])
    expect(props.onEditConnection).not.toHaveBeenCalled()
  })

  it('opens the menu from the keyboard', () => {
    const { c } = render({ connections: lists([saved('1', 'mine')]) })
    key(savedRow(c, 'mine'), { key: 'F10', shiftKey: true })
    expect(labels()).toHaveLength(5)
  })

  it('says an unreadable file was left alone, shows its path and blocks adding', () => {
    const line = "Couldn't read your saved connections. Portty left the file unchanged. Fix or move it, then reopen Portty: ~/Library/Application Support/portty/connections.json"
    const { c, props } = render({ connections: lists([], [], { savedStatus: 'unreadable' }) })
    expect(group(c, 'Connections')!.textContent).toContain(line)
    for (const el of [add(c), actionRow(c)!]) {
      expect(el.getAttribute('aria-disabled')).toBe('true')
      expect(described(el)).toBe(line)
      click(el)
    }
    expect(props.onNewConnection).not.toHaveBeenCalled()
  })

  it('lists and connects a newer file’s rows but changes nothing', () => {
    const line = 'Your connections were saved by a newer Portty. Update Portty to change them.'
    const { c, props } = render({ connections: lists([saved('1', 'mine'), saved('2', 'bad', { fieldErrors: { host: 'x' } })], [], { savedStatus: 'newer' }) })
    expect(group(c, 'Connections')!.textContent).toContain(line)
    expect(add(c).getAttribute('aria-disabled')).toBe('true')
    click(add(c))
    openMenu(savedRow(c, 'mine'))
    expect(inert()).toEqual(['Edit…', 'Duplicate…', 'Delete…'])
    for (const i of menuItems().slice(2)) {
      expect(described(i)).toBe(line)
      click(i)
    }
    expect([props.onNewConnection, props.onEditConnection, props.onDuplicateConnection, props.onDeleteConnection].map((f) => vi.mocked(f!).mock.calls.length))
      .toEqual([0, 0, 0, 0])
    click(menuItems()[0])
    expect(props.onConnectNew).toHaveBeenCalled()
    // An invalid row there can neither connect nor be edited.
    expect(savedRow(c, 'bad').getAttribute('aria-disabled')).toBe('true')
  })
})
