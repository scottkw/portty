// Portty 31 (FILE-01, FILE-07): a file on the server opens in a preview tab, in the real App.
//
// The App mounts with the Wails bridge faked (appHarness); TerminalPanel is a stub.

import { describe, it, expect, vi, afterEach, beforeEach } from 'vitest'
import React, { act } from 'react'

import { mountApp, unmountApp, flush, wailsEvents } from './appHarness'
import type { SavedConnection, SFTPFolder, SFTPItem, SFTPOpened, SFTPState } from '../../wailsjs/go/main/App'

vi.mock('../TerminalPanel', () => ({ TerminalPanel: () => React.createElement('textarea', { className: 'xterm-helper-textarea' }) }))
vi.mock('../WebShareSessionView', () => ({ WebShareSessionView: () => null }))

const blobs: Blob[] = []
beforeEach(() => {
  blobs.length = 0
  // jsdom has no object URLs.
  URL.createObjectURL = vi.fn((b: Blob) => `blob:test/${blobs.push(b)}`) as typeof URL.createObjectURL
  URL.revokeObjectURL = vi.fn()
})
afterEach(async () => {
  await unmountApp()
  window.history.pushState({}, '', '/')
})

const item = (id: number, name: string, extra: Partial<SFTPItem> = {}): SFTPItem =>
  ({ id, name, exact: true, kind: 'file', size: 4000, time: 1_700_000_000, mode: 0o644, ...extra })
const LINK = item(6, 'latest.png', { kind: 'link' })
const folder = (id: number, extra: Partial<SFTPFolder> = {}): SFTPFolder => ({
  id, path: '/srv/pics', name: 'pics', up: 'srv', more: false, unusable: 0, select: 0, missing: '',
  items: [item(5, 'cat.png'), LINK, item(7, 'Sites', { kind: 'folder' })], ...extra,
})
const OK = { code: '', reason: '', name: '' }
const PNG = '\x89PNG\r\n\x1a\n\x00\xff'
const KEY = 'a'.repeat(32)
const opened = (o: Partial<SFTPOpened> = {}): SFTPOpened =>
  ({ kind: 'image', name: 'cat.png', mime: 'image/png', key: KEY, size: PNG.length, data: btoa(PNG), problem: OK, ...o })

const saved: SavedConnection = {
  id: 'c1', name: 'shop', displayName: 'shop', host: 'shop.example', port: '', user: 'www', auth: 'auto', keyFile: '', offerToSave: '',
}
const up = { tab: 'sftp-1', link: 'up', error: '', said: '', reason: '', server: 'www@shop.example', port: 0, notice: '', question: null,
  transfers: { rows: 0, done: 0, failed: 0, retry: 0, stopped: 0, unfinished: 0, bytes: 0, size: 0, speed: 0 }, conflict: null, count: null, macGot: 0, serverGot: 0 } as unknown as SFTPState

/** An App with one SFTP tab in front, connected. open is what OpenSFTPFile answers. */
async function connected(open: (...args: unknown[]) => unknown = () => opened()) {
  const asked: unknown[][] = []
  const folders: unknown[][] = []
  await mountApp({
    GetRelayPort: () => 4321,
    ListSessions: () => [],
    ListConnections: () => ({ hosts: [], configStatus: 'ok', saved: [saved], savedStatus: 'ok', savedPath: '' }),
    OpenSFTPTab: () => ({ id: 'sftp-1', server: 'www@shop.example', port: 0, error: '', detail: '' }),
    SFTPState: () => up,
    UnfinishedSFTPTransfers: () => 0,
    OpenSFTPFolder: (...args: unknown[]) => {
      folders.push(args)
      const to = args[2] as { item: number }
      return { folder: args[1] === 'mac' ? folder(1) : folder(2, { select: to.item === LINK.id ? LINK.id : 0 }), problem: OK }
    },
    OpenSFTPFile: (...args: unknown[]) => { asked.push(args); return open(...args) },
  })
  const row = document.querySelector<HTMLElement>('button[data-row-key]')!
  await act(async () => { row.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true })) })
  await click(Array.from(document.querySelectorAll<HTMLElement>('[role="menuitem"]')).find((i) => i.textContent === 'Open SFTP')!)
  await act(async () => { wailsEvents.get('sftp:state')!(up) })
  await flush()
  return { asked, folders }
}

async function click(el: HTMLElement) {
  await act(async () => { el.click() })
  await flush()
}
const pane = (side: 'mac' | 'server') => document.querySelectorAll<HTMLElement>('.sftp-pane')[side === 'mac' ? 0 : 1]
async function open(name: string, side: 'mac' | 'server' = 'server') {
  const row = Array.from(pane(side).querySelectorAll<HTMLElement>('[role="option"]')).find((r) => r.querySelector('.sftp-row__name')!.textContent === name)!
  await act(async () => { row.dispatchEvent(new MouseEvent('dblclick', { bubbles: true })) })
  await flush()
}
const tabs = () => Array.from(document.querySelectorAll<HTMLElement>('[role="tab"]'))
const front = () => tabs().find((t) => t.getAttribute('aria-selected') === 'true')?.textContent
const picture = () => document.querySelector<HTMLImageElement>('.preview-panel img')
const message = () => pane('server').querySelector('.banner__message')?.textContent ?? null

describe('App: a picture on the server', () => {
  it('opens beside its SFTP tab with a double-click', async () => {
    const { asked } = await connected()
    await open('cat.png')

    expect(asked).toEqual([['sftp-1', 2, 5]])
    expect(tabs().map((t) => t.textContent)).toEqual(['shop', 'cat.png'])
    expect(front()).toBe('cat.png')
    expect(tabs()[1].getAttribute('aria-label')).toBe('cat.png, preview from shop')
    expect(tabs()[1].querySelector('svg')).not.toBeNull()
    expect(picture()!.getAttribute('src')).toBe('blob:test/1')
    expect(blobs[0].type).toBe('image/png')
    const bytes = await new Promise<ArrayBuffer>((done) => { const r = new FileReader(); r.onload = () => done(r.result as ArrayBuffer); r.readAsArrayBuffer(blobs[0]) })
    expect([...new Uint8Array(bytes)]).toEqual([...PNG].map((c) => c.charCodeAt(0)))
  })

  it('hides its SFTP tab, which keeps its folder, and closing it goes back to the list', async () => {
    const { folders } = await connected()
    const read = folders.length
    await open('cat.png')
    const panel = document.querySelector<HTMLElement>('.sftp-panel')!
    expect(panel.classList.contains('sftp-panel--hidden')).toBe(true)
    expect(panel.inert || panel.hasAttribute('inert')).toBe(true)

    await click(document.querySelector<HTMLElement>('[aria-label="Close cat.png"]')!)
    expect(front()).toBe('shop')
    expect(panel.classList.contains('sftp-panel--hidden')).toBe(false)
    expect(folders).toHaveLength(read)
    expect(document.activeElement).toBe(pane('server').querySelector('[role="listbox"]'))
    expect(URL.revokeObjectURL).toHaveBeenCalledWith('blob:test/1')
  })

  it('opens by a link once that has shown to lead to a file', async () => {
    const { asked } = await connected(() => opened({ name: 'latest.png' }))
    await open('latest.png')
    expect(asked).toEqual([['sftp-1', 2, 6]])
    expect(front()).toBe('latest.png')
  })

  it("isn't opened from this Mac's pane, and a folder opens as one", async () => {
    const { asked, folders } = await connected()
    await open('cat.png', 'mac')
    await open('latest.png', 'mac')
    await open('Sites')
    expect(asked).toEqual([])
    expect(folders[folders.length - 1]).toEqual(['sftp-1', 'server', { typed: '', up: false, item: 7, folder: 2 }])
  })

  it('says why it failed, and shows a name as the text it is', async () => {
    const name = '<img src=x onerror=alert(1)>.png'
    const no = (reason: string) => opened({ kind: '', name: '', mime: '', key: '', data: '', problem: { code: 'failed', reason, name: '' } })
    let answer = no("Portty's window isn't protected. Restart Portty")
    await connected(() => answer)
    await open('cat.png')
    expect(message()).toBe("Couldn't open “cat.png”: Portty's window isn't protected. Restart Portty.")
    expect(tabs()).toHaveLength(1)

    answer = opened({ name })
    await open('cat.png')
    expect(message()).toBeNull()
    expect(front()).toBe(name)
    expect(document.querySelectorAll('img')).toHaveLength(1)
  })

  it('opens only a type of its own table, whatever is answered', async () => {
    await connected(() => opened({ mime: 'text/html' }))
    await open('cat.png')
    expect(tabs()).toHaveLength(1)
    expect(blobs).toHaveLength(0)
  })

  it('opens behind another tab that came to the front meanwhile, and only the file asked for last', async () => {
    const answers: ((o: SFTPOpened) => void)[] = []
    await connected(() => new Promise<SFTPOpened>((r) => { answers.push(r) }))
    await open('cat.png')
    await open('cat.png')
    answers[0](opened({ name: 'old.png' }))
    await flush()
    expect(tabs()).toHaveLength(1)
    answers[1](opened())
    await flush()
    expect(front()).toBe('cat.png')

    await click(tabs()[0])
    await open('latest.png')
    await click(tabs()[1])
    answers[2](opened({ name: 'latest.png', key: 'b'.repeat(32) }))
    await flush()
    expect(tabs().map((t) => t.textContent)).toEqual(['shop', 'cat.png', 'latest.png'])
    expect(front()).toBe('cat.png')
  })

  it('opens nothing once its SFTP tab is closed', async () => {
    let answer!: (o: SFTPOpened) => void
    await connected(() => new Promise<SFTPOpened>((r) => { answer = r }))
    await open('cat.png')
    await click(document.querySelector<HTMLElement>('[aria-label="Close shop, SFTP"]')!)
    answer(opened())
    await flush()
    expect(tabs()).toHaveLength(0)
    expect(blobs).toHaveLength(0)
  })
})

describe('App: web mode', () => {
  it('never asks for a file of a server', async () => {
    window.history.pushState({}, '', '/app/?session=s1&cap=good')
    vi.stubGlobal('fetch', vi.fn(async () => new Response('{}', { status: 200 })))
    const asked = vi.fn()
    try {
      await mountApp({ OpenSFTPFile: asked })
      await act(async () => { wailsEvents.get('sftp:state')?.(up) })
      expect(document.querySelector('.sftp-panel, .sftp-row')).toBeNull()
      expect(asked).not.toHaveBeenCalled()
    } finally {
      vi.unstubAllGlobals()
    }
  })
})
