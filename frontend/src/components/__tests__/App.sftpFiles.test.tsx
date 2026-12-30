// Portty 31 (FILE-01, FILE-07): a file on the server opens in a preview tab, in the real App.
//
// The App mounts with the Wails bridge faked (appHarness); TerminalPanel is a stub that keeps its onPreview.

import { describe, it, expect, vi, afterEach, beforeEach } from 'vitest'
import React, { act } from 'react'
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'

import { mountApp, unmountApp, flush, wailsEvents } from './appHarness'
import type { PreviewEvent } from '../../lib/previewAssembler'
import { parseMarkdown } from '../../lib/markdown'
import type { SavedConnection, SFTPFolder, SFTPItem, SFTPOpened, SFTPState } from '../../wailsjs/go/main/App'

const terminals = vi.hoisted(() => new Map<string, (e: unknown) => void>())
vi.mock('../TerminalPanel', () => ({
  TerminalPanel: (p: { sessionId: string; onPreview: (e: unknown) => void }) => {
    terminals.set(p.sessionId, p.onPreview)
    return React.createElement('textarea', { className: 'xterm-helper-textarea' })
  },
}))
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
  vi.unstubAllGlobals()
  terminals.clear()
  window.history.pushState({}, '', '/')
})

const item = (id: number, name: string, extra: Partial<SFTPItem> = {}): SFTPItem =>
  ({ id, name, exact: true, kind: 'file', size: 4000, time: 1_700_000_000, mode: 0o644, ...extra })
const LINK = item(6, 'latest.png', { kind: 'link' })
const folder = (id: number, extra: Partial<SFTPFolder> = {}): SFTPFolder => ({
  id, path: '/srv/pics', name: 'pics', up: 'srv', more: false, unusable: 0, select: 0, missing: '',
  items: [item(5, 'cat.png'), LINK, item(7, 'Sites', { kind: 'folder' }), item(8, 'manual.pdf'), item(9, 'README.md'), item(10, 'notes.txt'), item(11, 'drawing.svg')], ...extra,
})
const OK = { code: '', reason: '', name: '' }
const PNG = '\x89PNG\r\n\x1a\n\x00\xff'
const KEY = 'a'.repeat(32)
const opened = (o: Partial<SFTPOpened> = {}): SFTPOpened =>
  ({ kind: 'image', name: 'cat.png', mime: 'image/png', key: KEY, size: PNG.length, data: btoa(PNG), problem: OK, ...o })
const refused = (code: string, more: Partial<SFTPOpened> = {}): SFTPOpened =>
  opened({ kind: '', name: '', mime: '', key: '', size: 0, data: null, problem: { code, reason: '', name: 'cat.png' }, ...more })

const saved: SavedConnection = {
  id: 'c1', name: 'shop', displayName: 'shop', host: 'shop.example', port: '', user: 'www', auth: 'auto', keyFile: '', offerToSave: '',
}
const up = { tab: 'sftp-1', link: 'up', error: '', said: '', reason: '', server: 'www@shop.example', port: 0, notice: '', question: null,
  transfers: { rows: 0, done: 0, failed: 0, retry: 0, stopped: 0, unfinished: 0, bytes: 0, size: 0, speed: 0 }, conflict: null, count: null, opening: null, macGot: 0, serverGot: 0 } as unknown as SFTPState

/** An App with one SFTP tab in front, connected. open is what OpenSFTPFile answers. */
async function connected(open: (...args: unknown[]) => unknown = () => opened(), more: Parameters<typeof mountApp>[0] = {}) {
  let last = 0
  const asked: unknown[][] = []
  const folders: unknown[][] = []
  await mountApp({
    GetRelayPort: () => 4321,
    ListSessions: () => [],
    ListConnections: () => ({ hosts: [], configStatus: 'ok', saved: [saved], savedStatus: 'ok', savedPath: '' }),
    OpenSFTPTab: () => ({ id: `sftp-${++last}`, server: 'www@shop.example', port: 0, error: '', detail: '' }),
    SFTPState: (tab: unknown) => ({ ...up, tab }),
    UnfinishedSFTPTransfers: () => 0,
    OpenSFTPFolder: (...args: unknown[]) => {
      folders.push(args)
      const to = args[2] as { item: number }
      return { folder: args[1] === 'mac' ? folder(1) : folder(2, { select: to.item === LINK.id ? LINK.id : 0 }), problem: OK }
    },
    OpenSFTPFile: (...args: unknown[]) => { asked.push(args); return open(...args) },
    ...more,
  })
  await openTab('sftp-1')
  return { asked, folders }
}

/** Opens an SFTP tab from the connection's row; it gets this ID. */
async function openTab(tab: string, fresh = false) {
  const row = document.querySelector<HTMLElement>('button[data-row-key]')!
  await act(async () => { row.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true })) })
  await click(Array.from(document.querySelectorAll<HTMLElement>('[role="menuitem"]')).find((i) => i.textContent === (fresh ? 'Open SFTP in New Tab' : 'Open SFTP'))!)
  await tell({ tab })
}
async function tell(state: Partial<SFTPState>) {
  await act(async () => { wailsEvents.get('sftp:state')!({ ...up, ...state }) })
  await flush()
}

async function click(el: HTMLElement) {
  await act(async () => { el.click() })
  await flush()
}
/** Of the SFTP tab in front, or of the only one. */
const pane = (side: 'mac' | 'server') =>
  (document.querySelector('.sftp-panel:not(.sftp-panel--hidden)') ?? document).querySelectorAll<HTMLElement>('.sftp-pane')[side === 'mac' ? 0 : 1]
async function open(name: string, side: 'mac' | 'server' = 'server') {
  const row = Array.from(pane(side).querySelectorAll<HTMLElement>('[role="option"]')).find((r) => r.querySelector('.sftp-row__name')!.textContent === name)!
  await act(async () => { row.dispatchEvent(new MouseEvent('dblclick', { bubbles: true })) })
  await flush()
}
const tabs = () => Array.from(document.querySelectorAll<HTMLElement>('[role="tab"]'))
const front = () => tabs().find((t) => t.getAttribute('aria-selected') === 'true')?.textContent
const picture = () => document.querySelector<HTMLImageElement>('.preview-panel img')
const close = (name: string) => click(document.querySelector<HTMLElement>(`[aria-label="Close ${name}"]`)!)
const tab = (name: string) => tabs().find((t) => t.textContent === name)!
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
    let mime = 'text/html'
    await connected(() => opened({ mime }))
    await open('cat.png')
    expect(tabs()).toHaveLength(1)
    mime = 'image/svg+xml' // of this Mac's files alone: one from a server can stop the window
    await open('drawing.svg')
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

describe('App: the other files of a server', () => {
  it('opens a PDF and Markdown as their tab', async () => {
    stubWorker()
    const answers = [
      opened({ kind: 'pdf', name: 'manual.pdf', mime: 'application/pdf', data: btoa('%PDF-1.7') }),
      opened({ kind: 'markdown', name: 'README.md', mime: 'text/markdown', key: 'b'.repeat(32), data: base64('# Grüße\n') }),
    ]
    await connected(() => answers.shift())
    await open('manual.pdf')
    expect(front()).toBe('manual.pdf')
    expect(document.querySelector('.preview-panel iframe')!.getAttribute('src')).toBe('blob:test/1')
    expect(blobs[0].type).toBe('application/pdf')

    await click(tab('shop'))
    await open('README.md')
    expect(tabs().map((t) => t.textContent)).toEqual(['shop', 'manual.pdf', 'README.md'])
    expect(front()).toBe('README.md')
    await shown('Grüße')
    expect(document.querySelector('.preview-markdown h1')!.textContent).toBe('Grüße')
  })

  it('opens nothing for text yet, and says nothing', async () => {
    const { asked } = await connected(() => opened({ kind: 'text', name: 'notes.txt', mime: 'text/plain', data: null }))
    await open('notes.txt')
    expect(asked).toEqual([['sftp-1', 2, 10]])
    expect(tabs()).toHaveLength(1)
    expect(message()).toBeNull()
  })

  it('says why, with the size that Go counted, and opens no tab', async () => {
    await connected(() => refused('too_large', { size: 21_300_000 }))
    await open('cat.png')
    expect(message()).toBe('“cat.png” is 21.3 MB. Portty opens files up to 20 MB. Download it instead.')
    expect(tabs()).toHaveLength(1)
  })
})

describe('App: a preview of a server’s file', () => {
  it('shows the new content when the file is opened again, in the same tab, and keeps the old when that fails', async () => {
    let answer = opened()
    const { asked } = await connected(() => answer)
    await open('cat.png')
    await click(tab('shop'))
    answer = refused('failed', { problem: { code: 'failed', reason: "it's no longer there", name: 'cat.png' } })
    await open('cat.png')
    expect(front()).toBe('shop')
    expect(message()).toBe("Couldn't open “cat.png”: it's no longer there.")
    await click(tab('cat.png'))
    expect(picture()!.getAttribute('src')).toBe('blob:test/1')
    expect(URL.revokeObjectURL).not.toHaveBeenCalled()

    await click(tab('shop'))
    answer = opened({ name: 'latest.png', mime: 'image/gif', data: btoa('GIF89a') }) // the same file by its link
    await open('latest.png')
    expect(asked).toHaveLength(3)
    expect(tabs().map((t) => t.textContent)).toEqual(['shop', 'latest.png'])
    expect(front()).toBe('latest.png')
    expect(picture()!.getAttribute('src')).toBe('blob:test/2')
    expect(picture()!.getAttribute('alt')).toBe('latest.png')
    expect(URL.revokeObjectURL).toHaveBeenCalledExactlyOnceWith('blob:test/1')
  })

  it('has one tab for all SFTP tabs of the server', async () => {
    await connected()
    await open('cat.png')
    await openTab('sftp-2', true)
    expect(tabs()).toHaveLength(3)
    const second = front()!
    await open('cat.png')
    expect(tabs()).toHaveLength(3)
    expect(front()).toBe('cat.png')
    expect(picture()!.getAttribute('src')).toBe('blob:test/2')

    // The second tab still finds it when the first one, which it belongs to, is closed.
    await close('shop, SFTP')
    await click(tab(second))
    await open('cat.png')
    expect(tabs().map((t) => t.textContent)).toEqual(['cat.png', second])
    expect(front()).toBe('cat.png')
    expect(picture()!.getAttribute('src')).toBe('blob:test/3')
  })

  it('never takes a terminal’s preview for its own, whatever key that one has', async () => {
    await connected(() => opened(), { ListSessions: () => [session] })
    await play(terminals.get('s1')!, KEY)
    await open('cat.png')
    expect(tabs().map((t) => t.textContent)).toEqual(['shell', 'local.png', 'shop', 'cat.png'])
  })

  it('outlives the link and its SFTP tab; closing it then goes to its neighbour', async () => {
    await connected()
    await open('cat.png')
    await tell({ link: 'lost' })
    expect(picture()).not.toBeNull()
    await close('shop, SFTP')
    expect(tabs().map((t) => t.textContent)).toEqual(['cat.png'])
    expect(tabs()[0].getAttribute('aria-label')).toBe('cat.png, preview from shop')
    expect(front()).toBe('cat.png')
    expect(picture()!.getAttribute('src')).toBe('blob:test/1')

    await openTab('sftp-2')
    const other = front()
    await click(tab('cat.png'))
    await close('cat.png')
    expect(front()).toBe(other)
    expect(URL.revokeObjectURL).toHaveBeenCalledExactlyOnceWith('blob:test/1')
  })

  it('outlives a restart of the background service, in front; a terminal’s preview goes', async () => {
    const retries: ((v: unknown) => void)[] = []
    let sessions: unknown[] = []
    await connected(() => opened(), { ListSessions: () => sessions, RetryDaemon: () => new Promise((r) => { retries.push(r) }) })
    await open('cat.png')
    const recovered = () => act(async () => { wailsEvents.get('daemon:recovered')!() })
    await recovered()
    await recovered() // only one of them finds the terminal's preview
    expect(retries).toHaveLength(2) // a preview of a server needs the service as little as its SFTP tab
    sessions = [session]
    await act(async () => { retries[0](null) })
    await flush()
    expect(tabs().map((t) => t.textContent)).toEqual(['shell', 'shop', 'cat.png'])
    await play(terminals.get('s1')!, 'c'.repeat(32))
    expect(tabs().map((t) => t.textContent)).toEqual(['shell', 'local.png', 'shop', 'cat.png'])

    await act(async () => { retries[1](null) })
    await flush()
    expect(tabs().map((t) => t.textContent)).toEqual(['shell', 'shop', 'cat.png'])
    expect(front()).toBe('cat.png')
    expect(picture()!.getAttribute('src')).toBe('blob:test/1')
    expect(URL.revokeObjectURL).toHaveBeenCalledExactlyOnceWith('blob:test/2')
  })
})

describe('App: hostile files of a server', () => {
  const fixture = (name: string) => readFileSync(resolve(process.cwd(), 'src/lib/__tests__/fixtures/preview', name), 'utf8')
  const NESTED = `<svg xmlns="http://www.w3.org/2000/svg"><g id="a"><rect width="9" height="9"/></g>${[...'bcdefg'].map((id, i) => `<g id="${id}">${`<use href="#${'abcdef'[i]}"/>`.repeat(10)}</g>`).join('')}</svg>`

  it.each([['script', fixture('hostile-script.svg')], ['external', fixture('hostile-external.svg')], ['nested', NESTED]])('an SVG (%s) is never drawn', async (_what, svg) => {
    const answers = [
      opened({ kind: 'text', name: 'drawing.svg', mime: 'text/plain', data: null }),
      opened({ name: 'drawing.svg', mime: 'image/svg+xml', data: base64(svg) }), // Go never sends this, and the page doesn't take it
      opened({ name: 'drawing.svg', data: base64(svg) }), // taken for a picture of another kind
    ]
    await connected(() => answers.shift())
    await open('drawing.svg')
    await open('drawing.svg')
    expect(tabs()).toHaveLength(1)
    expect(blobs).toHaveLength(0)

    await open('drawing.svg')
    const panel = document.querySelector('.preview-panel')!
    expect(panel.querySelectorAll('img')).toHaveLength(1)
    expect(picture()!.getAttribute('src')).toBe('blob:test/1')
    expect(blobs[0].type).toBe('image/png') // so WebKit reads no SVG in it
    expect(panel.querySelector('svg, script, iframe, form, object')).toBeNull()
  })

  it('Markdown gets no picture, script, frame, form or handler into the page, and no address but links', async () => {
    stubWorker()
    const fetched = vi.fn()
    vi.stubGlobal('fetch', fetched)
    const more = '\n\n![inside](data:image/svg+xml;base64,PHN2Zy8+) ![png](data:image/png;base64,iVBORw0KGgo=) ![beside](drawing.svg) ![own](blob:test/1)\n\nthe end\n'
    await connected(() => opened({ kind: 'markdown', name: 'README.md', mime: 'text/markdown', data: base64(fixture('hostile.md') + more) }))
    await open('README.md')
    await shown('the end')
    const panel = document.querySelector('.preview-panel')!
    expect(panel.querySelector('img, picture, image, use, video, audio, script, style, link, iframe, object, embed, form, input, button, meta, base')).toBeNull()
    for (const svg of panel.querySelectorAll('svg')) expect(svg.getAttribute('class')).toBe('md-image__icon') // Portty's own, for a picture that isn't shown
    const outside: string[] = []
    for (const el of panel.querySelectorAll('*')) {
      for (const { name, value } of el.attributes) {
        expect(name).not.toMatch(/^on|^style$|^src/)
        if (/[a-z]+:\/?\/?|BEACON/i.test(value) && !(el.tagName === 'A' && (name === 'href' || name === 'title'))) outside.push(`${el.tagName} ${name}=${value}`)
      }
    }
    expect(outside.filter((o) => !/aria-label=Image:/.test(o))).toEqual([])
    for (const a of panel.querySelectorAll('a[href]')) expect(a.getAttribute('href')).toMatch(/^(https?:|mailto:|#)/)
    expect(fetched).not.toHaveBeenCalled()
  })
})

const session = { id: 's1', name: 'shell', state: 'running', status: 'idle', createdAt: '', hostname: '', webEnabled: false, viewerCount: 0, workDir: '/' }

/** Text as Go sends its bytes. */
function base64(text: string) { return btoa(String.fromCharCode(...new TextEncoder().encode(text))) }

/** A picture from `portty open` in a terminal. */
async function play(onPreview: (e: unknown) => void, key: string) {
  const events: PreviewEvent[] = [
    { type: 'start', id: 1, name: 'local.png', kind: 'image', mime: 'image/png', size: 4, key, focus: false },
    { type: 'complete', id: 1, blob: new Blob(['1234'], { type: 'image/png' }) },
  ]
  for (const e of events) await act(async () => { onPreview(e) })
  await flush()
}

/** Waits until the Markdown preview has this text. */
async function shown(text: string) {
  for (let i = 0; i < 400 && !document.querySelector('.preview-markdown')?.textContent?.includes(text); i++) {
    await act(async () => { await new Promise((r) => { setTimeout(r, 5) }) })
  }
  expect(document.querySelector('.preview-markdown')?.textContent).toContain(text)
}

/** jsdom has no Worker: this one runs the real parse on a later tick. */
function stubWorker() {
  vi.stubGlobal('Worker', class {
    onmessage: ((e: { data: unknown }) => void) | null = null
    postMessage(src: string) { setTimeout(() => this.onmessage?.({ data: parseMarkdown(src) })) }
    terminate() {}
  })
}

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
