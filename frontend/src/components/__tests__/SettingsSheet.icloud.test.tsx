// Portty 32 (SYNC-01, SYNC-05): the group iCloud in Settings (32-UI-SPEC sections 1 and 2). The bindings are
// fakes; the sync itself is app_icloud_test.go's, the words are syncCopy.test.ts's and iCloud's own part is
// checked on two real Macs.

import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { act, useState } from 'react'
import { createRoot, type Root } from 'react-dom/client'

const api = vi.hoisted(() => ({ set: vi.fn(), only: vi.fn(), remove: vi.fn() }))
vi.mock('../../wailsjs/go/main/App', async (importOriginal) => {
  const mod = await importOriginal<Record<string, unknown>>()
  return { ...Object.fromEntries(Object.keys(mod).map((k) => [k, vi.fn().mockResolvedValue(undefined)])), SetICloudSync: api.set, ICloudOnlyCount: api.only, RemoveICloudCopy: api.remove }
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
  ({ on: false, ever: false, case: 'off', count: 0, date: '', copy: false, noAccount: false, banner: '', ...s })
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

  describe('Remove from iCloud', () => {
    const button = () => Array.from(general().querySelectorAll('button')).find((b) => b.textContent === 'Remove from iCloud…')
    const dialog = () => box.querySelector('[aria-labelledby="remove-icloud-copy-title"]')
    const notes = () => Array.from(dialog()!.querySelectorAll('.end-session__note'), (n) => n.textContent)
    const inDialog = (name: string) => Array.from(dialog()!.querySelectorAll('button')).find((b) => b.textContent === name)!
    const click = (b: HTMLElement) => act(async () => { b.focus(); b.click() })
    const NOTE = 'A note without names or addresses stays in iCloud, so a Mac that was offline turns sync off too.'

    it('has its row only while a copy is seen, with sync on and off', async () => {
      for (const on of [true, false]) {
        await show({ on, case: on ? 'on' : 'off', copy: false })
        expect(button()).toBeUndefined()
        await show({ on, case: on ? 'on' : 'off', copy: true })
        const row = button()!.closest('.settings-row')!
        expect(row.querySelector('.settings-row__label')!.textContent).toBe('Copy in iCloud')
        expect(box.querySelector(`#${button()!.getAttribute('aria-describedby')}`)!.textContent).toBe('Each Mac keeps its own list.')
      }
    })

    it('asks, says what only iCloud has, and Cancel changes nothing', async () => {
      await show({ copy: true })
      let answer: (n: number) => void
      api.only.mockReturnValueOnce(new Promise<number>((r) => { answer = r }))
      await click(button()!)
      expect(dialog()!.querySelector('.dialog__title')!.textContent).toBe('Remove your connections from iCloud?')
      expect(dialog()!.querySelector('.dialog__body')!.textContent).toMatch(/^This turns sync off on this Mac now, .* aren't removed\.A note/)
      expect(notes()).toEqual([NOTE])
      expect(document.activeElement!.textContent).toBe('Cancel')
      expect(inDialog('Remove from iCloud').disabled).toBe(true) // it isn't known yet what would be lost
      await act(async () => { answer(3) })
      expect(notes()).toEqual(["3 connections in iCloud aren't on this Mac. They're lost unless another Mac has them.", NOTE])
      expect(inDialog('Remove from iCloud').disabled).toBe(false)
      expect(inDialog('Remove from iCloud').className).toContain('button--destructive')
      await click(inDialog('Cancel'))
      expect([dialog(), document.activeElement]).toEqual([null, button()])

      api.only.mockResolvedValueOnce(1)
      await click(button()!)
      expect(notes()[0]).toBe("1 connection in iCloud isn't on this Mac. It's lost unless another Mac has it.")
      await act(async () => { window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true })) })
      expect(dialog()).toBeNull()
      api.only.mockResolvedValueOnce(0)
      await click(button()!)
      expect(notes()).toEqual([NOTE])
      expect(api.remove).not.toHaveBeenCalled()
    })

    it('removes it, and the focus goes to the switch', async () => {
      await show({ on: true, case: 'arrived', date: '2026-12-31T09:04:00Z', copy: true })
      api.only.mockResolvedValue(0)
      await click(button()!)
      let done: () => void
      api.remove.mockReturnValueOnce(new Promise<string>((r) => { done = () => { now = state({ case: 'removed', date: '2026-12-31T09:05:00Z' }); r('') } }))
      await click(inDialog('Remove from iCloud'))
      expect(inDialog('Removing…').disabled).toBe(true)
      await act(async () => { done() })
      expect([dialog(), button(), toggle().getAttribute('aria-checked')]).toEqual([null, undefined, 'false'])
      expect(described()[2]).toMatch(/^Removal of the copy in iCloud was asked for on /)
      expect(document.activeElement).toBe(toggle())
    })

    it("says in the dialog why it couldn't", async () => {
      await show({ copy: true })
      api.only.mockResolvedValueOnce(0)
      api.remove.mockResolvedValue("iCloud isn't available right now")
      await click(button()!)
      await click(inDialog('Remove from iCloud'))
      const failure = "Couldn't remove the copy: iCloud isn't available right now. Nothing was changed."
      expect(dialog()!.querySelector('.dialog__error[role="alert"]')!.textContent).toBe(failure)
      await click(inDialog('Cancel'))
      expect(document.activeElement).toBe(button())

      // iCloud can't even be asked what it has.
      api.only.mockResolvedValueOnce(-1)
      await click(button()!)
      expect(dialog()!.querySelector('.dialog__error[role="alert"]')!.textContent).toBe(failure)
      expect(inDialog('Remove from iCloud').disabled).toBe(true)
      expect(api.remove).toHaveBeenCalledTimes(1)
    })
  })
})
