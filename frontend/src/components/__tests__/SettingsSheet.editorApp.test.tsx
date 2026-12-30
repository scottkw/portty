// Portty 31 (FILE-02, FILE-06, FILE-07): the row "App for server files" in Settings (31-UI-SPEC section 5). The
// bindings are fakes; the real panel and real apps are M-284's.

import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'

import type { SFTPEditorAppInfo } from '../../wailsjs/go/main/App'

const api = vi.hoisted(() => ({ now: vi.fn(), choose: vi.fn(), reset: vi.fn(), remove: vi.fn() }))
vi.mock('../../wailsjs/go/main/App', async (importOriginal) => {
  const mod = await importOriginal<Record<string, unknown>>()
  return { ...Object.fromEntries(Object.keys(mod).map((k) => [k, vi.fn().mockResolvedValue(undefined)])), SFTPEditorApp: api.now, ChooseSFTPEditorApp: api.choose, ResetSFTPEditorApp: api.reset, RemoveSFTPCopies: api.remove }
})
// Wails-generated daemon.* constructors fail under jsdom.
vi.mock('../../wailsjs/go/models', () => {
  class Stub { constructor(o: Record<string, unknown> = {}) { Object.assign(this, o) } }
  return { daemon: { PluginSettings: Stub, SearchConfig: Stub, WebLinksConfig: Stub, ImageConfig: Stub } }
})
vi.mock('../../wailsjs/wailsjs/runtime/runtime', () => ({ BrowserOpenURL: vi.fn(), ClipboardSetText: vi.fn() }))
import { SettingsSheet } from '../SettingsSheet'
import appRaw from '../../App.tsx?raw'

const app = (more: Partial<SFTPEditorAppInfo> = {}): SFTPEditorAppInfo => ({ name: 'TextEdit', chosen: false, missing: false, copies: 0, bytes: 0, error: '', ...more })
let box: HTMLDivElement
let root: Root
beforeEach(() => {
  Object.values(api).forEach((f) => f.mockReset())
  box = document.createElement('div')
  document.body.appendChild(box)
  root = createRoot(box)
})
afterEach(async () => {
  await act(async () => { root.unmount() })
  box.remove()
})
async function show(now: Partial<SFTPEditorAppInfo>) {
  api.now.mockResolvedValue(app(now))
  await act(async () => { root.render(<SettingsSheet isOpen onClose={() => {}} tailscaleHealth={null} />) })
  await act(async () => { await new Promise<void>((r) => setTimeout(r, 0)) })
}
const row = () => Array.from(box.querySelectorAll<HTMLElement>('#settings-pane-general .settings-row')).find((r) => r.querySelector('.settings-row__label')?.textContent === 'App for server files')!
const buttons = (el: Element = row()) => Array.from(el.querySelectorAll('button'))
const value = () => row().querySelector('.settings-row__value')!.textContent
const error = () => box.querySelector('#settings-pane-general .settings-sheet__error')?.textContent ?? null
const press = (name: string, el?: Element) => act(async () => { buttons(el).find((b) => b.textContent === name)!.click() })

describe('SettingsSheet: App for server files', () => {
  it.each<[Partial<SFTPEditorAppInfo>, string, string[]]>([
    [{}, "TextEdit (Mac's default)", ['Choose…']],
    [{ name: 'Nova', chosen: true }, 'Nova', ['Choose…', 'Use Default']],
    [{ name: 'Nova', chosen: true, missing: true }, 'Nova (not found)', ['Choose…', 'Use Default']],
    [{ name: '' }, 'None', ['Choose…']],
  ])('shows %o as %s', async (now, text, names) => {
    await show(now)
    expect([value(), buttons().map((b) => b.textContent)]).toEqual([text, names])
    expect(row().querySelector('.settings-row__description')!.textContent).toBe(
      '“Open in” in an SFTP tab uses this app. Each save there uploads the file. Some apps save by themselves while you type, so unfinished changes are uploaded too.')
    expect(error()).toBeNull()
  })

  it('is for the Mac app alone, as the whole sheet', () => {
    expect(appRaw).toMatch(/\{mode !== 'web' && \(\s*<SettingsSheet\s/)
    expect(appRaw.match(/<SettingsSheet\s/g)).toHaveLength(1)
  })

  it('has the new choice at once, and goes back to the default', async () => {
    await show({})
    api.choose.mockResolvedValue(app({ name: 'Nova', chosen: true }))
    await press('Choose…')
    expect(value()).toBe('Nova')
    api.reset.mockResolvedValue(app())
    buttons()[1].focus()
    await press('Use Default')
    expect([value(), document.activeElement]).toEqual(["TextEdit (Mac's default)", buttons()[0]]) // its button is gone
    expect([api.choose.mock.calls, api.reset.mock.calls]).toEqual([[[]], [[]]])
  })

  it.each(["Terminal can't edit text files. Choose a text editor.", "Couldn't save the choice: the disk is full."])('says why not: %s', async (why) => {
    await show({ name: 'Nova', chosen: true })
    api.choose.mockResolvedValueOnce(app({ name: 'Nova', chosen: true, error: why }))
    await press('Choose…')
    expect([value(), error()]).toEqual(['Nova', why])
    api.choose.mockResolvedValueOnce(app({ name: 'Zed', chosen: true }))
    await press('Choose…')
    expect([value(), error()]).toEqual(['Zed', null])
  })

  const line = () => row().nextElementSibling as HTMLElement
  const dialog = () => Array.from(box.querySelectorAll<HTMLElement>('[role="dialog"]'))[1]
  it.each<[Partial<SFTPEditorAppInfo>, string, string]>([
    [{ copies: 1, bytes: 1 }, '1 unchanged copy of server files, 1 byte, is on this Mac.', 'Remove 1 unchanged copy?'],
    [{ copies: 1200, bytes: 3_400_000 }, '1,200 unchanged copies of server files, 3.4 MB, are on this Mac.', 'Remove 1,200 unchanged copies?'],
  ])('counts old copies and asks before it removes them: %o', async (now, text, question) => {
    await show(now)
    expect(line().textContent).toBe(text + 'Remove Copies…')
    const button = buttons(line())[0]
    button.focus()
    await press('Remove Copies…', line())
    expect(dialog().querySelector('h2')!.textContent).toBe(question)
    expect(dialog().querySelector('p')!.textContent).toBe("Edits that aren't on the server stay. If a copy is still open in an app, close it there first, or later saves to it are lost.")
    expect([document.activeElement!.textContent, buttons(dialog())[1].className]).toEqual(['Cancel', 'button button--destructive'])
    await press('Cancel', dialog())
    expect([dialog(), document.activeElement, api.remove.mock.calls.length]).toEqual([undefined, button, 0])

    let done = (_: SFTPEditorAppInfo) => {}
    api.remove.mockReturnValue(new Promise((r) => { done = r }))
    await press('Remove Copies…', line())
    await press('Remove Copies', dialog())
    expect(buttons(dialog()).map((b) => [b.textContent, b.disabled])).toEqual([['Cancel', true], ['Removing…', true]])
    await act(async () => { done(app()) })
    expect([dialog(), document.activeElement!.textContent, box.textContent!.includes('unchanged cop')]).toEqual([undefined, 'Choose…', false])
  })

  it('has no line without old copies, and says when some could not be removed', async () => {
    await show({})
    expect(box.textContent).not.toContain('unchanged cop')
    act(() => root.unmount())
    root = createRoot(box)
    await show({ copies: 3, bytes: 12 })
    const why = "Couldn't remove all copies: you don't have permission."
    api.remove.mockResolvedValue(app({ copies: 1, bytes: 4, error: why }))
    await press('Remove Copies…', line())
    await press('Remove Copies', dialog())
    expect([dialog(), error(), line().textContent]).toEqual([undefined, why, '1 unchanged copy of server files, 4 bytes, is on this Mac.Remove Copies…'])
  })
})
