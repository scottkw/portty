// Portty 32 (SYNC-01, SYNC-05): the group iCloud in Settings (32-UI-SPEC sections 1 and 2). The bindings are
// fakes; the sync itself is app_icloud_test.go's, the words are syncCopy.test.ts's and iCloud's own part is
// checked on two real Macs.

import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { act, useState } from 'react'
import { createRoot, type Root } from 'react-dom/client'

const api = vi.hoisted(() => ({ set: vi.fn() }))
vi.mock('../../wailsjs/go/main/App', async (importOriginal) => {
  const mod = await importOriginal<Record<string, unknown>>()
  return { ...Object.fromEntries(Object.keys(mod).map((k) => [k, vi.fn().mockResolvedValue(undefined)])), SetICloudSync: api.set }
})
// Wails-generated daemon.* constructors fail under jsdom.
vi.mock('../../wailsjs/go/models', () => {
  class Stub { constructor(o: Record<string, unknown> = {}) { Object.assign(this, o) } }
  return { daemon: { PluginSettings: Stub, SearchConfig: Stub, WebLinksConfig: Stub, ImageConfig: Stub } }
})
vi.mock('../../wailsjs/wailsjs/runtime/runtime', () => ({ BrowserOpenURL: vi.fn(), ClipboardSetText: vi.fn() }))
import { SettingsSheet } from '../SettingsSheet'
import type { ICloudState } from '../../wailsjs/go/main/App'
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
// What Go says now; App reads it when the sheet asks.
let now: ICloudState
const state = (s: Partial<ICloudState>): ICloudState =>
  ({ on: false, case: 'off', count: 0, date: '', copy: false, noAccount: false, banner: '', ...s })
function Sheet({ focusICloud }: { focusICloud: boolean }) { // as App has it
  const [, again] = useState(0)
  return <SettingsSheet isOpen onClose={() => {}} tailscaleHealth={null} iCloud={now} readICloud={async () => again((n) => n + 1)} focusICloud={focusICloud} />
}
async function show(s: Partial<ICloudState>, focusICloud = false) {
  now = state(s)
  await act(async () => { root.render(<Sheet focusICloud={focusICloud} />) })
  await act(async () => { await new Promise<void>((r) => setTimeout(r, 0)) })
}
const general = () => box.querySelector('#settings-pane-general')!
const toggle = () => general().querySelector<HTMLButtonElement>('#icloud-sync')!
const press = () => act(async () => { toggle().click() })
const described = () => toggle().getAttribute('aria-describedby')!.split(' ').map((id) => box.querySelector(`#${id}`)!.textContent)
const statusRow = () => general().querySelector('#icloud-status')!.closest('.settings-row')!
const said = () => general().querySelector('[aria-live="polite"]')!.textContent
const error = () => general().querySelector('.settings-sheet__error')?.textContent ?? null

describe('SettingsSheet: iCloud', () => {
  it('has its switch, off, with what is shared and what is lost', async () => {
    await show({})
    expect(toggle().getAttribute('aria-checked')).toBe('false')
    const row = toggle().closest('.settings-row')!
    expect(row.querySelector('label[for="icloud-sync"]')!.textContent).toBe('Sync connections with iCloud')
    expect(described()[0]).toBe(
      "Names, server addresses, user names, key file paths and sign-in choices are shared with your other Macs that use the same Apple Account. Passwords and keys stay on this Mac, unless you turn them on in a connection's settings.")
    expect(general().querySelector('#icloud-status')!.closest('.settings-group')).toBe(row.parentElement)
    expect(row.parentElement!.parentElement!.querySelector('.settings-group + [aria-live] + .settings-sheet__footnote')!.textContent).toBe(
      "If you edit a connection on two Macs before they sync, the newest edit wins and everything in the earlier edit is lost. A deletion always wins, also when you turn sync on again later. Known hosts, ~/.ssh/config, key files and Portty's settings aren't synced.")
    const headings = Array.from(general().querySelectorAll('h3'), (h) => h.textContent)
    expect(headings.slice(headings.indexOf('iCloud'))).toEqual(['iCloud', 'Terminal Plugins'])
  })

  it('is for the Mac app alone, as the whole sheet', () => {
    expect(appRaw).toMatch(/\{mode !== 'web' && \(\s*<SettingsSheet\s/)
  })

  it('turns on and off at once', async () => {
    await show({})
    api.set.mockImplementation(async (on: boolean) => { now = state({ on, case: on ? 'on' : 'off' }); return '' })
    await press()
    expect([toggle().getAttribute('aria-checked'), statusRow().querySelector('#icloud-status')!.textContent]).toEqual(['true', 'On'])
    await press()
    expect([toggle().getAttribute('aria-checked'), statusRow().querySelector('#icloud-status')!.textContent]).toEqual(['false', 'Off'])
    expect(api.set.mock.calls).toEqual([[true], [false]])
    expect(error()).toBeNull()
  })

  it('goes back and says why, until the next try', async () => {
    await show({ on: true, case: 'on' })
    api.set.mockResolvedValueOnce("Couldn't change iCloud sync: permission denied.").mockImplementation(async () => { now = state({}); return '' })
    await press()
    expect(toggle().getAttribute('aria-checked')).toBe('true')
    expect(error()).toBe("Couldn't change iCloud sync: permission denied.")
    await press()
    expect([toggle().getAttribute('aria-checked'), error()]).toEqual(['false', null])
  })

  it('shows the state as a word, with its dot, and explains it', async () => {
    const dots = () => Array.from(statusRow().querySelectorAll('.ts-status__dot'), (d) => [d.className, d.getAttribute('aria-hidden')])
    await show({ on: true, case: 'noAccount' })
    expect(statusRow().querySelector('.settings-row__label')!.textContent).toBe('Status')
    expect(described().slice(1)).toEqual(['Waiting for iCloud', statusRow().querySelector('.settings-row__description')!.textContent])
    expect(described()[2]).toMatch(/^iCloud isn't available on this Mac\. .* Your connections work as before\.$/)
    expect(dots()).toEqual([['ts-status__dot ts-status__dot--warn', 'true']])
    await show({ on: true, case: 'noRoom', count: 1200, copy: true })
    expect(described().slice(1)).toEqual(['Partly synced', `iCloud has no room for ${(1200).toLocaleString()} connections, so they stay on this Mac.`])
    await show({ on: true, case: 'arrived', date: '2026-12-31T09:04:00Z' })
    expect(dots()).toEqual([['ts-status__dot ts-status__dot--ok', 'true']])
    await show({ on: true, case: 'on' })
    expect(dots()).toEqual([])
    expect(statusRow().querySelectorAll('button, [tabindex]')).toHaveLength(0)
  })

  it('tells VoiceOver of another case, not of another date', async () => {
    await show({ on: true, case: 'on' })
    expect(said()).toMatch(/^On\. Nothing has arrived/)
    await show({ on: true, case: 'arrived', date: '2026-12-30T09:04:00Z' })
    const first = said()
    expect(first).toMatch(/^On\. The last change .*30/)
    await show({ on: true, case: 'arrived', date: '2026-12-31T09:04:00Z' })
    expect(described()[2]).toContain('31')
    expect(said()).toBe(first)
    await show({ on: true, case: 'noAccount' })
    expect(said()).toMatch(/^Waiting for iCloud\. /)
  })

  it('has the focus on Done, or on the switch when it was opened for it', async () => {
    await show({})
    expect(document.activeElement!.textContent).toBe('Done')
    await act(async () => { root.render(null) })
    await show({}, true)
    expect(document.activeElement).toBe(toggle())
    ;(document.querySelector('[data-dialog-primary]') as HTMLElement).focus()
    await show({ copy: true }, true) // a new answer doesn't take the focus again
    expect(document.activeElement!.textContent).toBe('Done')
  })
})
