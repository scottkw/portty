import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { ConnectionSheet } from '../ConnectionSheet'
import { RemoveSavedSignIn, SavedSignIn, SyncSignIn, ValidateConnection, type Connection, type SignInState } from '../../wailsjs/go/main/App'

// Portty 32 (SYNC-03): the sign-ins that the user picks for all their Macs (32-UI-SPEC section 4). The secrets stay
// in the background service; here its codes are faked.

vi.mock('../../wailsjs/go/main/App', () => ({
  ChooseKeyFile: vi.fn(),
  RemoveSavedSignIn: vi.fn(),
  SavedSignIn: vi.fn(),
  SaveConnection: vi.fn(),
  SyncSignIn: vi.fn(),
  ValidateConnection: vi.fn(),
}))

const record: Connection = { id: 'c1', name: '', host: 'h', port: '', user: 'me', auth: 'auto', keyFile: '', offerToSave: '' }
const CAPTION = "Uses iCloud Keychain, which must be on on each Mac. Portty can't check that. A switch works at once, even if you cancel this sheet. If you turned the same one on on another Mac, wait until it shows here: turning it on too early can replace the other Mac's."
const LOCKED = "Couldn't turn this on: the Keychain on this Mac is locked or didn't answer. Unlock it, then try again."

/** A kind in one of the states of the switch. */
const kind = (state: string, more: Partial<SignInState> = {}): SignInState => {
  const [own, synced] = [state !== 'received', !['off', 'gone'].includes(state)]
  return { kind: 'password', state, own, synced, passphrase: false, differs: false, target: synced ? 'me@h' : '', write: synced ? 'W1' : '', ...more }
}
const answer = (...states: SignInState[]) => ({
  status: 'ok', kinds: states.filter((s) => s.own).map((s) => s.kind), target: 'me@h', differs: false,
  states, syncedKinds: states.filter((s) => s.synced).map((s) => s.kind),
})
const has = (...states: SignInState[]) => vi.mocked(SavedSignIn).mockResolvedValue(answer(...states))

let container: HTMLDivElement
let root: Root

beforeEach(() => {
  vi.mocked(ValidateConnection).mockReset().mockResolvedValue({ fieldErrors: {}, keyMissing: false })
  vi.mocked(SavedSignIn).mockReset()
  vi.mocked(SyncSignIn).mockReset()
  vi.mocked(RemoveSavedSignIn).mockReset()
})
afterEach(() => {
  act(() => root.unmount())
  container.remove()
  document.body.innerHTML = ''
})

async function render(props: Partial<Parameters<typeof ConnectionSheet>[0]> = {}) {
  if (container?.isConnected) {
    act(() => root.unmount())
    container.remove()
  }
  container = document.body.appendChild(document.createElement('div'))
  root = createRoot(container)
  await act(async () => root.render(<ConnectionSheet initial={record} shared onSaved={vi.fn()} onClose={vi.fn()} {...props} />))
}
const switches = () => Array.from(container.querySelectorAll<HTMLButtonElement>('[role="switch"]'))
const labels = () => switches().map((s) => (s as HTMLButtonElement).labels![0].textContent)
const on = () => switches().map((s) => s.getAttribute('aria-checked') === 'true')
const line = () => document.getElementById('connection-saved')?.textContent
/** What VoiceOver reads after the switch's name. */
const described = (s = switches()[0]) => s.getAttribute('aria-describedby')!.split(' ').map((id) => document.getElementById(id)!.textContent)
const alerts = () => Array.from(container.querySelectorAll('[role="alert"]'), (e) => e.textContent)
const click = (el: HTMLElement) => act(async () => { el.click() })

describe('ConnectionSheet: a password in iCloud Keychain', () => {
  it('has a switch, off at first, under the saved line', async () => {
    has(kind('off'))
    await render()
    expect([labels(), on(), described()]).toEqual([['Sync password with iCloud'], [false], [CAPTION]])
    expect(line()).toBe('Saved on this Mac: password, for me@h.')
    expect(document.getElementById('connection-saved')!.compareDocumentPosition(switches()[0])).toBe(Node.DOCUMENT_POSITION_FOLLOWING)
    expect(SyncSignIn).not.toHaveBeenCalled()
  })

  it('has none where the other Macs would not have the connection or the sign-in would not fit', async () => {
    has(kind('off'))
    await render({ shared: false }) // sync off
    expect([switches().length, container.textContent!.includes('iCloud')]).toEqual([0, false])
    await render({ shared: false, apart: true }) // marked or kept
    expect(switches()).toHaveLength(0)
    has(kind('off', { differs: true }))
    await render()
    expect(switches()).toHaveLength(0)
    has()
    await render()
    expect([switches().length, line()]).toEqual([0, 'Nothing is saved for this connection.'])
    await render({ deleted: true })
    expect(switches()).toHaveLength(0)
    await render({ initial: { ...record, id: '' } })
    expect(switches()).toHaveLength(0)
  })

  it('offers nothing to turn on for a connection that another Mac deleted: that Mac takes the item away', async () => {
    for (const state of ['own', 'replaced', 'gone', 'off']) {
      has(kind(state))
      await render({ shared: false, apart: true })
      expect(switches()).toHaveLength(0)
    }
    has(kind('on'))
    await render({ shared: false, apart: true })
    vi.mocked(SyncSignIn).mockResolvedValue({ status: 'ok' })
    has(kind('own'))
    await click(switches()[0])
    await click(Array.from(container.querySelectorAll('button')).find((b) => b.textContent === 'Turn Off Here')!)
    expect(vi.mocked(SyncSignIn).mock.calls).toEqual([['c1', 'password', 'off-here', 'W1']])
    expect([switches().length, document.activeElement?.textContent]).toEqual([0, 'Remove…'])
  })

  it('keeps the switch of what is in iCloud Keychain also without sync, for a kept connection and for other details', async () => {
    has(kind('received'))
    for (const props of [{ shared: false }, { shared: false, apart: true }]) {
      await render(props)
      expect([labels(), on()]).toEqual([['Sync password with iCloud'], [true]])
    }
    has(kind('received', { differs: true }))
    await render()
    expect([on(), described()]).toEqual([[true], ['This Mac reaches the server with other details, so Portty asks.', CAPTION]])
  })

  it.each([
    ['on', true, 'Saved on this Mac: password, for me@h. In iCloud Keychain: password, for me@h.', ''],
    ['received', true, 'In iCloud Keychain: password, for me@h.', ''],
    ['own', false, 'Saved on this Mac: password, for me@h. In iCloud Keychain: password, for me@h.', 'This Mac uses its own password, not the one in iCloud Keychain.'],
    ['gone', false, 'Saved on this Mac: password, for me@h.', "The password isn't in iCloud Keychain now. This Mac uses its own copy."],
  ])('shows the state %s', async (state, checked, saved, note) => {
    has(kind(state))
    await render()
    expect([on(), line(), described()]).toEqual([[checked], saved, [note, CAPTION].filter(Boolean)])
  })

  it('turns on: dimmed and focused meanwhile, once, then as the Keychain says', async () => {
    has(kind('off'))
    await render()
    let done!: (r: { status: string }) => void
    vi.mocked(SyncSignIn).mockReturnValue(new Promise((r) => { done = r }))
    switches()[0].focus()
    await click(switches()[0])
    await click(switches()[0])
    expect(vi.mocked(SyncSignIn).mock.calls).toEqual([['c1', 'password', 'on', '']])
    expect([switches()[0].getAttribute('aria-disabled'), switches()[0].disabled, on()]).toEqual(['true', false, [false]])
    expect(document.activeElement).toBe(switches()[0])
    has(kind('on'))
    await act(async () => done({ status: 'ok' }))
    expect([on(), alerts()]).toEqual([[true], []])
    expect(document.activeElement).toBe(switches()[0])
  })

  it.each([
    ['locked', LOCKED],
    ['failed', LOCKED],
    ['no_access', "Couldn't turn this on: this copy of Portty can't use iCloud Keychain."],
    ['unreachable', "Couldn't turn this on: Portty's background service on this Mac didn't answer. Try again."],
    ['changed', 'What is in iCloud Keychain has just changed, so nothing was done. Try again.'],
  ])('says under the switch why it stays off: %s', async (status, text) => {
    has(kind('off'))
    await render()
    vi.mocked(SyncSignIn).mockResolvedValue({ status })
    await click(switches()[0])
    expect([on(), alerts(), switches()[0].getAttribute('aria-disabled')]).toEqual([[false], [text], null])
    expect(container.querySelector('.connection-sheet__sync .dialog__error')!.textContent).toBe(text)
    vi.mocked(SyncSignIn).mockResolvedValue({ status: 'ok' })
    has(kind('on'))
    await click(switches()[0]) // it works now
    expect([on(), alerts()]).toEqual([[true], []])
  })

  it.each([
    ['locked', "Couldn't check what's saved: the Keychain on this Mac is locked or didn't answer."],
    ['daemon_outdated', "Portty's background service on this Mac is too old to manage saved sign-ins. Relaunch Portty to update it."],
  ])('shows the line %s alone', async (status, text) => {
    vi.mocked(SavedSignIn).mockResolvedValue({ ...answer(), status })
    await render()
    expect([line(), switches().length, container.textContent!.includes('Remove…')]).toEqual([text, 0, false])
  })
})

describe('ConnectionSheet: a private key in iCloud Keychain', () => {
  const key = (state: string, more: Partial<SignInState> = {}) => kind(state, { kind: 'key', ...more })
  /** The passphrase that goes with an own key has no switch of its own. */
  const phrase = kind('', { kind: 'passphrase', synced: false, write: '', target: '' })

  it('has one switch for the key and its passphrase', async () => {
    has(key('off'))
    await render()
    expect(labels()).toEqual(['Sync private key with iCloud'])
    has(kind('off'), phrase, key('off', { passphrase: true }))
    await render()
    expect(labels()).toEqual(['Sync password with iCloud', 'Sync private key and its passphrase with iCloud'])
    expect(switches().map((s) => described(s))).toEqual([[CAPTION], [CAPTION]])
    expect(line()).toBe('Saved on this Mac: password, key passphrase and private key, for me@h.')
    vi.mocked(SyncSignIn).mockResolvedValue({ status: 'failed' })
    await click(switches()[1])
    expect(vi.mocked(SyncSignIn).mock.calls).toEqual([['c1', 'key', 'on', '']])
    expect(switches()[1].closest('.connection-sheet__sync')!.querySelector('[role="alert"]')!.textContent).toBe(LOCKED)
    expect(alerts()).toHaveLength(1) // not under the password's
    has(kind('off', { kind: 'passphrase' })) // of a key file
    await render()
    expect(labels()).toEqual(['Sync key passphrase with iCloud'])
  })

  it('names a passphrase that nobody can use here, without a switch', async () => {
    const alone = { ...phrase, own: false, synced: true, write: 'W1', target: 'me@h' }
    has(alone, key('off'))
    await render()
    expect(labels()).toEqual(['Sync private key with iCloud'])
    expect(line()).toBe('Saved on this Mac: private key, for me@h. In iCloud Keychain: key passphrase, for me@h.')
  })

  it.each([
    ['on', true, ''],
    ['received', true, ''],
    ['own', false, 'This Mac uses its own private key, not the one in iCloud Keychain.'],
    ['replaced', false, 'Another Mac replaced the private key in iCloud Keychain. This Mac still uses its own.'],
    ['gone', false, "The private key isn't in iCloud Keychain now. This Mac uses its own copy."],
  ])('shows the state %s', async (state, checked, note) => {
    has(key(state))
    await render()
    expect([on(), described()]).toEqual([[checked], [note, CAPTION].filter(Boolean)])
  })

  it('says that a key from another Mac stands in for the missing file, where it fits', async () => {
    vi.mocked(ValidateConnection).mockResolvedValue({ fieldErrors: {}, keyMissing: true })
    const missing = () => document.getElementById('connection-key-missing')!.textContent
    const initial = { ...record, auth: 'key', keyFile: '~/.ssh/id' }
    const NONE = 'No file at this path on this Mac.'
    const SHARED = `${NONE} Your Macs share this path, so changing it here changes it on all of them.`
    has(key('received'))
    await render({ initial })
    expect(missing()).toBe(`${SHARED} The saved key is used.`)
    await render({ initial, shared: false })
    expect(missing()).toBe(`${NONE} The saved key is used.`)
    has(key('received', { differs: true }))
    await render({ initial })
    expect(missing()).toBe(SHARED)
    has(kind('received'))
    await render({ initial })
    expect(missing()).toBe(SHARED)
  })
})

describe('ConnectionSheet: iCloud Keychain has another one', () => {
  const question = () => document.querySelectorAll<HTMLElement>('[role="dialog"]')[1]
  const buttons = () => Array.from(question().querySelectorAll('button'))
  const inQuestion = (text: string) => buttons().find((b) => b.textContent === text)!
  const press = (k: string) => act(async () => { window.dispatchEvent(new KeyboardEvent('keydown', { key: k, bubbles: true })) })
  const BODY = "Use This Mac's replaces the one in iCloud Keychain, for the Macs that use it. Use iCloud's replaces this Mac's copy."

  async function ask(state: SignInState) {
    has(state)
    await render({ initial: { ...record, name: 'Office' } })
    vi.mocked(SyncSignIn).mockResolvedValue({ status: 'differs', write: 'W2' })
    await click(switches()[0]) // the focus stays elsewhere, as after a click in WebKit
  }

  it.each([
    [kind('own'), 'iCloud Keychain has another password for “Office”', BODY],
    [kind('own', { kind: 'passphrase' }), 'iCloud Keychain has another key passphrase for “Office”', BODY],
    [kind('replaced', { kind: 'key', passphrase: true }), 'iCloud Keychain has another private key for “Office”',
      `${BODY} A Mac with its own key keeps it. If a key file is gone, the one replaced may be the last copy.`],
  ])('asks which one to keep: %#', async (state, title, body) => {
    await ask(state)
    expect([question().querySelector('h2')!.textContent, question().querySelector('p')!.textContent]).toEqual([title, body])
    expect(buttons().map((b) => b.textContent)).toEqual(['Cancel', "Use iCloud's", "Use This Mac's"])
    // Return is the button with the focus, and no other one looks like the default.
    expect(document.activeElement).toBe(inQuestion('Cancel'))
    expect(buttons().map((b) => b.className.includes('button--primary'))).toEqual([true, false, false])
    expect([on(), alerts()]).toEqual([[false], []])
  })

  it.each(['Cancel', 'Escape'])('changes nothing with %s, and the focus goes back to the switch', async (how) => {
    await ask(kind('own'))
    if (how === 'Escape') await press(how)
    else await click(inQuestion(how))
    expect(question()).toBeUndefined()
    expect(SyncSignIn).toHaveBeenCalledTimes(1)
    expect(on()).toEqual([false])
    expect(document.activeElement).toBe(switches()[0])
  })

  it.each([["Use iCloud's", 'on-icloud'], ["Use This Mac's", 'on-this-mac']])('%s names what the user was asked about', async (label, action) => {
    await ask(kind('own'))
    vi.mocked(SyncSignIn).mockResolvedValue({ status: 'ok' })
    has(kind('on'))
    await click(inQuestion(label))
    expect(vi.mocked(SyncSignIn).mock.calls[1]).toEqual(['c1', 'password', action, 'W2'])
    expect([question(), on(), alerts()]).toEqual([undefined, [true], []])
    expect(document.activeElement).toBe(switches()[0])
  })

  it('says under the switch why an answer did nothing', async () => {
    for (const [status, text] of [['locked', LOCKED], ['changed', 'What is in iCloud Keychain has just changed, so nothing was done. Try again.']]) {
      await ask(kind('own'))
      vi.mocked(SavedSignIn).mockClear()
      vi.mocked(SyncSignIn).mockResolvedValue({ status })
      await click(inQuestion("Use This Mac's"))
      expect([question(), on(), alerts()]).toEqual([undefined, [false], [text]])
      expect(SavedSignIn).toHaveBeenCalledTimes(status === 'changed' ? 1 : 0) // it reads again what is there
    }
  })

  it.each([[kind('off', { differs: true }), 'Remove…'], [null, 'Passwords']])('leaves the focus somewhere when the switch is gone: %#', async (left, label) => {
    await ask(kind('own'))
    vi.mocked(SyncSignIn).mockResolvedValue({ status: 'changed' })
    has(...(left ? [left] : []))
    await click(inQuestion("Use iCloud's"))
    expect([switches().length, document.activeElement!.textContent]).toEqual([0, label])
  })

  it('takes the question away with a deleted connection', async () => {
    await ask(kind('own'))
    await act(async () => root.render(<ConnectionSheet initial={record} shared deleted onSaved={vi.fn()} onClose={vi.fn()} />))
    expect([question(), switches().length]).toEqual([undefined, 0])
  })
})

describe('ConnectionSheet: Remove… with iCloud Keychain', () => {
  const remove = () => container.querySelector<HTMLButtonElement>('[data-remove-saved]')
  const confirm = () => document.querySelectorAll<HTMLElement>('[role="dialog"]')[1]
  const body = () => confirm().querySelector('p')!.textContent
  const alert = () => confirm().querySelector('[role="alert"]')?.textContent
  const go = () => click(Array.from(confirm().querySelectorAll('button')).find((b) => b.textContent === 'Remove Saved Sign-In')!)
  const THERE = 'The password in iCloud Keychain is removed for all your Macs. A Mac without its own copy asks at the next sign-in.'
  const OWN = 'The saved password is removed from the Keychain on this Mac. Portty asks again at the next sign-in.'
  const REFUSED = "Couldn't remove it: the Keychain on this Mac is locked or didn't answer. Unlock it, then try again."

  it('is there for what only iCloud Keychain has, and says that all Macs lose it', async () => {
    has(kind('received'))
    await render()
    await click(remove()!)
    expect([body(), document.activeElement!.textContent]).toEqual([THERE, 'Cancel'])
    expect(RemoveSavedSignIn).not.toHaveBeenCalled()
    vi.mocked(RemoveSavedSignIn).mockResolvedValue('')
    has()
    await go()
    expect(vi.mocked(RemoveSavedSignIn).mock.calls).toEqual([['c1', ['password']]])
    expect([confirm(), line(), remove(), document.activeElement!.textContent]).toEqual([undefined, 'Nothing is saved for this connection.', null, 'Passwords'])
  })

  it('shows what is left after a failure', async () => {
    has(kind('on'))
    await render()
    await click(remove()!)
    expect(body()).toBe(`${OWN} ${THERE}`)
    vi.mocked(RemoveSavedSignIn).mockResolvedValue('keychain')
    has(kind('gone'))
    await go()
    expect([alert(), body(), line()]).toEqual([REFUSED, OWN, 'Saved on this Mac: password, for me@h.'])
    vi.mocked(SavedSignIn).mockResolvedValue({ ...answer(), status: 'locked' }) // nobody knows what is left: the question stays as it is
    vi.mocked(RemoveSavedSignIn).mockResolvedValue('icloud')
    await go()
    expect([alert(), body()]).toEqual([REFUSED, OWN])
  })

  it('asks again when something came into iCloud Keychain since it asked', async () => {
    has(kind('off'))
    await render()
    await click(remove()!)
    expect(body()).toBe(OWN)
    vi.mocked(RemoveSavedSignIn).mockResolvedValue('changed')
    has(kind('own'))
    await go()
    expect(vi.mocked(RemoveSavedSignIn).mock.calls).toEqual([['c1', []]])
    expect([alert(), body()]).toEqual(['What is in iCloud Keychain has just changed, so nothing was done. Try again.', `${OWN} ${THERE}`])
    await go()
    expect(vi.mocked(RemoveSavedSignIn).mock.calls[1]).toEqual(['c1', ['password']])
  })
})

describe('ConnectionSheet: turning a switch off', () => {
  const question = () => document.querySelectorAll<HTMLElement>('[role="dialog"]')[1]
  const buttons = () => Array.from(question().querySelectorAll('button'))
  const inQuestion = (text: string) => buttons().find((b) => b.textContent === text)!
  const BODY = 'This Mac keeps its own copy. Your other Macs can go on using the one in iCloud Keychain. If you remove it there, Macs without their own copy ask at the next sign-in.'
  const UNCHANGED = "Couldn't turn this off: the Keychain on this Mac is locked or didn't answer. Nothing was changed."

  async function ask(state: SignInState) {
    has(state)
    await render({ initial: { ...record, name: 'Office' } })
    await click(switches()[0])
  }

  it.each([
    [kind('on'), 'password', ''],
    [kind('received'), 'password', ''],
    [kind('on', { kind: 'passphrase' }), 'key passphrase', ''],
    [kind('received', { kind: 'key', passphrase: true }), 'private key', " A Mac without the key file then can't use this key."],
  ])('asks before it does anything: %#', async (state, word, more) => {
    await ask(state)
    expect([question().querySelector('h2')!.textContent, question().querySelector('p')!.textContent])
      .toEqual([`Stop syncing the ${word} for “Office” on this Mac?`, BODY + more])
    expect(buttons().map((b) => [b.textContent, b.className])).toEqual([
      ['Cancel', 'button button--secondary'], ['Remove for All Macs', 'button button--destructive'], ['Turn Off Here', 'button button--primary'],
    ])
    expect(document.activeElement).toBe(inQuestion('Cancel'))
    expect(SyncSignIn).not.toHaveBeenCalled()
    expect(on()).toEqual([true])
  })

  it.each(['Cancel', 'Escape'])('changes nothing with %s, and the focus goes back to the switch', async (how) => {
    await ask(kind('on'))
    if (how === 'Escape') await act(async () => { window.dispatchEvent(new KeyboardEvent('keydown', { key: how, bubbles: true })) })
    else await click(inQuestion(how))
    expect([question(), on(), document.activeElement]).toEqual([undefined, [true], switches()[0]])
    expect(SyncSignIn).not.toHaveBeenCalled()
  })

  it.each([['Turn Off Here', 'off-here', kind('own')], ['Remove for All Macs', 'off-for-all', kind('off')]])('%s', async (label, action, then) => {
    await ask(kind('on'))
    vi.mocked(SyncSignIn).mockResolvedValue({ status: 'ok' })
    has(then)
    await click(inQuestion(label))
    expect(vi.mocked(SyncSignIn).mock.calls).toEqual([['c1', 'password', action, 'W1']])
    expect([question(), on(), alerts(), document.activeElement]).toEqual([undefined, [false], [], switches()[0]])
  })

  it.each([
    ['locked', UNCHANGED, true],
    ['failed', UNCHANGED, true],
    ['unreachable', "Couldn't turn this off: Portty's background service on this Mac didn't answer. Try again.", true],
    ['changed', 'What is in iCloud Keychain has just changed, so nothing was done. Try again.', true],
    ['still_synced', 'Turned off on this Mac, but the password is still in iCloud Keychain. Your other Macs can use it.', false],
  ])('says under the switch what became of it: %s', async (status, text, stays) => {
    await ask(kind('on'))
    vi.mocked(SyncSignIn).mockResolvedValue({ status })
    if (!stays) has(kind('own'))
    await click(inQuestion('Remove for All Macs'))
    expect([question(), on(), alerts()]).toEqual([undefined, [stays], [text]])
    expect(container.querySelector('.connection-sheet__sync .dialog__error')!.textContent).toBe(text)
  })

  it('names a private key that is still there', async () => {
    await ask(kind('on', { kind: 'key', passphrase: true }))
    vi.mocked(SyncSignIn).mockResolvedValue({ status: 'still_synced' })
    has(kind('own', { kind: 'key', passphrase: true }))
    await click(inQuestion('Remove for All Macs'))
    expect(alerts()).toEqual(['Turned off on this Mac, but the private key is still in iCloud Keychain. Your other Macs can use it.'])
  })
})
