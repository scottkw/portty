// Portty 32 (SYNC-01): the group iCloud in Settings (32-UI-SPEC section 1). The bindings are fakes; the sync
// itself is app_icloud_test.go's and iCloud's own part is checked on two real Macs.

import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'

const api = vi.hoisted(() => ({ status: vi.fn(), set: vi.fn() }))
vi.mock('../../wailsjs/go/main/App', async (importOriginal) => {
  const mod = await importOriginal<Record<string, unknown>>()
  return { ...Object.fromEntries(Object.keys(mod).map((k) => [k, vi.fn().mockResolvedValue(undefined)])), ICloudStatus: api.status, SetICloudSync: api.set }
})
// Wails-generated daemon.* constructors fail under jsdom.
vi.mock('../../wailsjs/go/models', () => {
  class Stub { constructor(o: Record<string, unknown> = {}) { Object.assign(this, o) } }
  return { daemon: { PluginSettings: Stub, SearchConfig: Stub, WebLinksConfig: Stub, ImageConfig: Stub } }
})
vi.mock('../../wailsjs/wailsjs/runtime/runtime', () => ({ BrowserOpenURL: vi.fn(), ClipboardSetText: vi.fn() }))
import { SettingsSheet } from '../SettingsSheet'
import appRaw from '../../App.tsx?raw'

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
async function show(on: boolean) {
  api.status.mockResolvedValue({ on })
  await act(async () => { root.render(<SettingsSheet isOpen onClose={() => {}} tailscaleHealth={null} />) })
  await act(async () => { await new Promise<void>((r) => setTimeout(r, 0)) })
}
const general = () => box.querySelector('#settings-pane-general')!
const toggle = () => general().querySelector<HTMLButtonElement>('#icloud-sync')!
const press = () => act(async () => { toggle().click() })
const error = () => general().querySelector('.settings-sheet__error')?.textContent ?? null

describe('SettingsSheet: iCloud', () => {
  it('has its switch, off, with what is shared and what is lost', async () => {
    await show(false)
    expect(toggle().getAttribute('aria-checked')).toBe('false')
    const row = toggle().closest('.settings-row')!
    expect(row.querySelector('label[for="icloud-sync"]')!.textContent).toBe('Sync connections with iCloud')
    expect(box.querySelector(`#${toggle().getAttribute('aria-describedby')}`)!.textContent).toBe(
      "Names, server addresses, user names, key file paths and sign-in choices are shared with your other Macs that use the same Apple Account. Passwords and keys stay on this Mac, unless you turn them on in a connection's settings.")
    expect(row.parentElement!.nextElementSibling!.textContent).toBe(
      "If you edit a connection on two Macs before they sync, the newest edit wins and everything in the earlier edit is lost. A deletion always wins, also when you turn sync on again later. Known hosts, ~/.ssh/config, key files and Portty's settings aren't synced.")
    expect(row.parentElement!.children).toHaveLength(1) // nothing yet about iCloud's state
    const headings = Array.from(general().querySelectorAll('h3'), (h) => h.textContent)
    expect(headings.slice(headings.indexOf('iCloud'))).toEqual(['iCloud', 'Terminal Plugins'])
  })

  it('is for the Mac app alone, as the whole sheet', () => {
    expect(appRaw).toMatch(/\{mode !== 'web' && \(\s*<SettingsSheet\s/)
  })

  it('turns on and off at once', async () => {
    await show(false)
    api.set.mockResolvedValue('')
    await press()
    expect(toggle().getAttribute('aria-checked')).toBe('true')
    await press()
    expect(toggle().getAttribute('aria-checked')).toBe('false')
    expect(api.set.mock.calls).toEqual([[true], [false]])
    expect(error()).toBeNull()
  })

  it('goes back and says why, until the next try', async () => {
    await show(true)
    api.set.mockResolvedValueOnce("Couldn't change iCloud sync: permission denied.").mockResolvedValue('')
    await press()
    expect(toggle().getAttribute('aria-checked')).toBe('true')
    expect(error()).toBe("Couldn't change iCloud sync: permission denied.")
    await press()
    expect([toggle().getAttribute('aria-checked'), error()]).toEqual(['false', null])
  })
})
