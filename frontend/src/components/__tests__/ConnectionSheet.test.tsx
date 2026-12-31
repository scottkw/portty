import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { ConnectionSheet } from '../ConnectionSheet'
import { ChooseKeyFile, RemoveSavedSignIn, SaveConnection, SavedSignIn, ValidateConnection, type Connection } from '../../wailsjs/go/main/App'

// Portty 28 (CONN-01, CONN-05): the New and Edit Connection sheet. Go judges the
// fields; here its answers are faked.

vi.mock('../../wailsjs/go/main/App', () => ({
  ChooseKeyFile: vi.fn(),
  RemoveSavedSignIn: vi.fn(),
  SavedSignIn: vi.fn(),
  SaveConnection: vi.fn(),
  SyncSignIn: vi.fn(),
  ValidateConnection: vi.fn(),
}))

const EMPTY: Connection = { id: '', name: '', host: '', port: '', user: '', auth: 'auto', keyFile: '', offerToSave: '' }
const valid = { fieldErrors: {}, keyMissing: false }
const saved = (kinds: string[] = [], more: { status?: string; differs?: boolean } = {}) =>
  ({ status: 'ok', kinds, target: 'me@h:2222', differs: false, states: [], syncedKinds: [], ...more })

let container: HTMLDivElement
let root: Root

beforeEach(() => {
  vi.mocked(ValidateConnection).mockReset().mockResolvedValue(valid)
  vi.mocked(SaveConnection).mockReset().mockResolvedValue({ id: 'new', status: 'saved', error: '' })
  vi.mocked(ChooseKeyFile).mockReset()
  vi.mocked(SavedSignIn).mockReset().mockResolvedValue(saved())
  vi.mocked(RemoveSavedSignIn).mockReset().mockResolvedValue('')
})
afterEach(() => {
  act(() => root.unmount())
  container.remove()
  document.body.innerHTML = ''
})

let sheetProps: Parameters<typeof ConnectionSheet>[0]
/** What App knows changes while the sheet is open. */
const change = (props: Partial<typeof sheetProps>) => act(async () => root.render(<ConnectionSheet {...(sheetProps = { ...sheetProps, ...props })} />))
async function render(props: Partial<Parameters<typeof ConnectionSheet>[0]> = {}) {
  const all = { initial: EMPTY, onSaved: vi.fn(), onClose: vi.fn(), ...props }
  sheetProps = all
  container = document.createElement('div')
  document.body.appendChild(container)
  root = createRoot(container)
  await act(async () => root.render(<ConnectionSheet {...all} />))
  return all
}

const field = (label: string) =>
  Array.from(container.querySelectorAll('label')).find((l) => l.textContent === label)?.control as HTMLInputElement | undefined ?? null!
const button = (text: string) => Array.from(container.querySelectorAll('button')).find((b) => b.textContent === text)!
const errors = () => Array.from(container.querySelectorAll('.dialog__error'), (e) => e.textContent)
const captions = () => Array.from(container.querySelectorAll('.connection-sheet__caption'), (e) => e.textContent)
const radios = () => Array.from(container.querySelectorAll<HTMLButtonElement>('[aria-labelledby="connection-auth-label"] [role="radio"]'))
const checked = () => radios().find((r) => r.getAttribute('aria-checked') === 'true')?.textContent
const click = (el: HTMLElement) => act(async () => { el.click() })
const submit = () => act(async () => { container.querySelector('form')!.requestSubmit() })
async function type(label: string, value: string) {
  await act(async () => {
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(field(label), value)
    field(label).dispatchEvent(new Event('input', { bubbles: true }))
  })
}
const key = (el: Element | Window, k: string) =>
  act(async () => { el.dispatchEvent(new KeyboardEvent('keydown', { key: k, bubbles: true })) })

describe('ConnectionSheet: new', () => {
  it('starts on Name, with placeholders and no correction by the system', async () => {
    await render()
    expect(container.querySelector('h2')!.textContent).toBe('New Connection')
    expect(document.activeElement).toBe(field('Name'))
    expect([field('Name'), field('Host'), field('Port'), field('User')].map((i) => [i.placeholder, i.value])).toEqual([
      ['user@host', ''], ['server.example.com', ''], ['22', ''], ['Default', ''],
    ])
    for (const i of container.querySelectorAll('input')) {
      expect([i.getAttribute('spellcheck'), i.getAttribute('autocapitalize'), i.getAttribute('autocomplete'), i.getAttribute('autocorrect')])
        .toEqual(['false', 'off', 'off', 'off'])
    }
    expect(field('Port').getAttribute('inputmode')).toBe('numeric')
    expect(captions()).toContain("Other options, such as ProxyJump, come from ~/.ssh/config.")
  })

  it('shows what the name will be as the fields below change', async () => {
    await render()
    await type('Host', 'box')
    expect(field('Name').placeholder).toBe('box')
    await type('User', 'me')
    expect(field('Name').placeholder).toBe('me@box')
  })

  it('saves once on a double Return, then reports it', async () => {
    let done!: () => void
    vi.mocked(SaveConnection).mockReturnValue(new Promise((r) => { done = () => r({ id: 'new', status: 'saved', error: '' }) }))
    const p = await render()
    await type('Host', 'box')
    await submit()
    await submit()
    expect(vi.mocked(SaveConnection).mock.calls).toEqual([[{ ...EMPTY, host: 'box' }, null]])
    expect(button('Save Connection').disabled).toBe(true)
    await key(window, 'Escape') // not while the write runs
    expect(p.onClose).not.toHaveBeenCalled()
    await act(async () => done())
    expect(p.onSaved).toHaveBeenCalledTimes(1)
  })

  it('cancels on Esc and returns focus to what opened it', async () => {
    const invoker = document.body.appendChild(document.createElement('button'))
    invoker.focus()
    const p = await render()
    await key(window, 'Escape')
    expect(p.onClose).toHaveBeenCalledTimes(1)
    act(() => root.unmount())
    expect(document.activeElement).toBe(invoker)
    root = createRoot(container)
    expect(SaveConnection).not.toHaveBeenCalled()
  })

  it('shows errors only after Save, focuses the first, and then follows the typing', async () => {
    vi.mocked(ValidateConnection).mockResolvedValue({ fieldErrors: { host: 'host message' }, keyMissing: false })
    const p = await render()
    await type('Name', 'n')
    await type('Host', 'a b')
    expect(errors()).toEqual([])
    vi.mocked(SaveConnection).mockResolvedValue({ id: '', status: '', error: '', fieldErrors: { user: 'user message', port: 'port message' } })
    await submit()
    expect(errors()).toEqual(['port message', 'user message'])
    expect(document.activeElement).toBe(field('Port'))
    expect(field('Port').getAttribute('aria-invalid')).toBe('true')
    expect(document.getElementById(field('Port').getAttribute('aria-describedby')!)!.textContent).toBe('port message')
    expect(field('Host').hasAttribute('aria-invalid')).toBe(false)
    await type('Port', '23')
    expect(errors()).toEqual(['host message'])
    expect(p.onSaved).not.toHaveBeenCalled()
  })

  it('never lets an older answer replace a newer one', async () => {
    await render({ initialErrors: { host: 'at first' } })
    const answers: ((message: string) => void)[] = []
    vi.mocked(ValidateConnection).mockImplementation(() =>
      new Promise((r) => { answers.push((host) => r({ fieldErrors: { host }, keyMissing: false })) }))
    await type('Host', 'a')
    await type('Host', 'ab')
    await act(async () => answers[1]('newer'))
    await act(async () => answers[0]('older'))
    expect(errors()).toEqual(['newer'])
  })

  it('keeps the sheet and says why when the write fails', async () => {
    vi.mocked(SaveConnection).mockResolvedValue({ id: '', status: '', error: 'no space left' })
    const p = await render({ initial: { ...EMPTY, host: 'box' } })
    await submit()
    expect(errors()).toEqual(["Couldn't save the connection: no space left. Fix that, then save again."])
    expect(p.onSaved).not.toHaveBeenCalled()
    expect(button('Save Connection').disabled).toBe(false)
    await submit()
    expect(SaveConnection).toHaveBeenCalledTimes(2)
  })
})

describe('ConnectionSheet: edit', () => {
  const record: Connection = { id: 'a1', name: 'Office', host: 'h', port: '2222', user: 'u', auth: 'key', keyFile: '~/k', offerToSave: '' }

  it('is prefilled and keeps the ID', async () => {
    await render({ initial: record })
    expect(container.querySelector('h2')!.textContent).toBe('Edit Connection')
    expect(['Name', 'Host', 'Port', 'User', 'Key file'].map((l) => field(l).value)).toEqual(['Office', 'h', '2222', 'u', '~/k'])
    expect(checked()).toBe('Key File')
    expect(errors()).toEqual([])
    await submit()
    expect(SaveConnection).toHaveBeenCalledWith(record, record)
  })

  it('shows an invalid record’s errors at once, even those its fields alone would not give', async () => {
    await render({ initial: { ...record, port: '22' }, initialErrors: { port: 'port message' } })
    expect(errors()).toEqual(['port message'])
  })
})

describe('ConnectionSheet: authentication', () => {
  it('is one tab stop, moved by the arrow keys, with its own caption', async () => {
    await render()
    const group = container.querySelector('[role="radiogroup"]')!
    expect(document.getElementById(group.getAttribute('aria-labelledby')!)!.textContent).toBe('Authentication')
    expect(radios().map((r) => [r.textContent, r.tabIndex])).toEqual([['Automatic', 0], ['Key File', -1], ['Password', -1]])
    expect(captions()).toContain('Uses your SSH config, SSH agent and keys, then asks for a password.')
    expect(field('Key file')).toBeNull()
    await key(radios()[0], 'ArrowRight')
    expect(checked()).toBe('Key File')
    expect(document.activeElement).toBe(radios()[1])
    expect(captions()).toContain('Tries this key first. If it has a passphrase, ssh asks for it in the tab.')
    expect(field('Key file').placeholder).toBe('~/.ssh/id_ed25519')
    await key(radios()[1], 'ArrowRight')
    expect(captions()).toContain("ssh asks for the password in the tab. Keys aren't tried.")
    expect(field('Key file')).toBeNull()
    await key(radios()[2], 'ArrowRight')
    expect(checked()).toBe('Automatic')
    await key(radios()[0], 'ArrowLeft')
    expect(checked()).toBe('Password')
    expect(radios().map((r) => r.tabIndex)).toEqual([-1, -1, 0])
  })

  it('keeps a tab stop for a value that is no choice', async () => {
    await render({ initial: { ...EMPTY, auth: 'publickey' }, initialErrors: { auth: 'auth message' } })
    expect(radios().map((r) => r.tabIndex)).toEqual([0, -1, -1])
    expect(errors()).toEqual(['auth message'])
  })

  it('takes the chosen file, and says when there is none without blocking the save', async () => {
    vi.mocked(ChooseKeyFile).mockResolvedValueOnce('').mockResolvedValue('~/.ssh/id')
    vi.mocked(ValidateConnection).mockImplementation(async (c) => ({ fieldErrors: {}, keyMissing: c.keyFile === '~/.ssh/id' }))
    const p = await render({ initial: { ...EMPTY, host: 'box', auth: 'key', keyFile: '/old' } })
    await click(button('Choose…'))
    expect(field('Key file').value).toBe('/old') // cancelled
    await click(button('Choose…'))
    expect(field('Key file').value).toBe('~/.ssh/id')
    const caption = document.getElementById(field('Key file').getAttribute('aria-describedby')!)!
    expect(caption.textContent).toBe('No file at this path on this Mac.')
    await submit()
    expect(p.onSaved).toHaveBeenCalled()
  })

  it('says at once that a saved key is missing', async () => {
    vi.mocked(ValidateConnection).mockResolvedValue({ fieldErrors: {}, keyMissing: true })
    await render({ initial: { ...EMPTY, id: 'a', host: 'box', auth: 'key', keyFile: '/gone' } })
    expect(captions()).toContain('No file at this path on this Mac.')
  })
})

// Phase 29 (CRED-03): what Portty asks to save.
describe('ConnectionSheet: Offer to save', () => {
  const group = () => container.querySelector<HTMLElement>('[role="radiogroup"][aria-labelledby="connection-offer-label"]')!
  const choice = (text: string) => Array.from(group().querySelectorAll<HTMLButtonElement>('[role="radio"]')).find((r) => r.textContent === text)!
  const caption = () => document.getElementById(group().getAttribute('aria-describedby')!)!.textContent

  it('has three choices, each with its caption, and no word about iCloud', async () => {
    await render()
    expect(document.getElementById('connection-offer-label')!.textContent).toBe('Offer to save')
    expect(Array.from(group().querySelectorAll('[role="radio"]'), (r) => r.textContent)).toEqual(['Passwords', 'Passwords and Key', 'Never'])
    expect(choice('Passwords').getAttribute('aria-checked')).toBe('true')
    expect(caption()).toBe('After a sign-in that works, Portty asks whether to save the password or key passphrase.')
    await click(choice('Passwords and Key'))
    expect(caption()).toBe('Also offers to save the private key you signed in with.')
    await click(choice('Never'))
    expect(caption()).toBe("Portty won't ask. Anything already saved is still used until you remove it.")
    await click(choice('Passwords and Key'))
    await click(radios().find((r) => r.textContent === 'Password')!)
    expect(caption()).toBe("Keys aren't used while Authentication is Password.")
    expect(container.textContent).not.toMatch(/icloud/i)
  })

  it('is one tab stop that the arrow keys move in, and is saved with the form', async () => {
    await render({ initial: { ...EMPTY, id: 'c1', host: 'box' } })
    const stops = () => Array.from(group().querySelectorAll<HTMLButtonElement>('[role="radio"]'), (r) => r.tabIndex)
    expect(stops()).toEqual([0, -1, -1])
    await key(choice('Passwords'), 'ArrowLeft')
    expect(document.activeElement).toBe(choice('Never'))
    expect(stops()).toEqual([-1, -1, 0])
    await submit()
    expect(vi.mocked(SaveConnection).mock.calls).toEqual([[{ ...EMPTY, id: 'c1', host: 'box', offerToSave: 'never' }, { ...EMPTY, id: 'c1', host: 'box' }]])
  })
})

// Phase 29 (CRED-05): what is saved, and Remove (UI-SPEC section 3).
describe('ConnectionSheet: what is saved', () => {
  const record: Connection = { ...EMPTY, id: 'c1', host: 'h', port: '2222', user: 'me' }
  const line = () => document.getElementById('connection-saved')?.textContent
  const remove = () => button('Remove…')
  const confirm = () => document.querySelectorAll<HTMLElement>('[role="dialog"]')[1]
  const inConfirm = (text: string) => Array.from(confirm().querySelectorAll('button')).find((b) => b.textContent === text)!
  const ALL = ['password', 'passphrase', 'key']

  it.each([
    ['nothing saved', saved(), 'Nothing is saved for this connection.', false],
    ['something saved', saved(['password']), 'Saved on this Mac: password, for me@h:2222.', true],
    ['other details', saved(ALL, { differs: true }),
      'Saved on this Mac: password, key passphrase and private key, for me@h:2222. Those details have changed, so Portty asks again.', true],
    ['a locked Keychain', saved([], { status: 'locked' }),
      "Couldn't check what's saved: the Keychain on this Mac is locked or didn't answer.", false],
    ['an old service', saved([], { status: 'daemon_outdated' }),
      "Portty's background service on this Mac is too old to manage saved sign-ins. Relaunch Portty to update it.", false],
  ])('says %s', async (_name, answer, text, button_) => {
    vi.mocked(SavedSignIn).mockResolvedValue(answer)
    await render({ initial: record })
    expect(vi.mocked(SavedSignIn).mock.calls).toEqual([['c1']])
    expect(line()).toBe(text)
    expect(!!remove()).toBe(button_)
    if (button_) expect(remove().getAttribute('aria-describedby')).toBe('connection-saved')
  })

  it('says nothing while it reads, and nothing for a new connection', async () => {
    vi.mocked(SavedSignIn).mockReturnValue(new Promise(() => {}))
    await render({ initial: record })
    expect(line()).toBeUndefined()
    expect(remove()).toBeUndefined()
    act(() => root.unmount())
    container.remove()
    vi.mocked(SavedSignIn).mockClear()
    await render()
    expect(SavedSignIn).not.toHaveBeenCalled()
    expect(line()).toBeUndefined()
  })

  it('adds “unless it’s saved” to the two captions, only when something is', async () => {
    const key = () => radios().find((r) => r.textContent === 'Key File')!
    const password = () => radios().find((r) => r.textContent === 'Password')!
    await render({ initial: record })
    await click(key())
    expect(captions()).toContain('Tries this key first. If it has a passphrase, ssh asks for it in the tab.')
    act(() => root.unmount())
    container.remove()
    vi.mocked(SavedSignIn).mockResolvedValue(saved(['password']))
    await render({ initial: record })
    await click(key())
    expect(captions()).toContain("Tries this key first. If it has a passphrase, ssh asks for it in the tab, unless it's saved.")
    await click(password())
    expect(captions()).toContain("ssh asks for the password in the tab, unless it's saved. Keys aren't tried.")
  })

  it('says that a saved key stands in for a missing file', async () => {
    vi.mocked(ValidateConnection).mockResolvedValue({ fieldErrors: {}, keyMissing: true })
    const withKey: Connection = { ...record, auth: 'key', keyFile: '/gone' }
    vi.mocked(SavedSignIn).mockResolvedValue(saved(['key']))
    await render({ initial: withKey })
    expect(captions()).toContain('No file at this path on this Mac. The saved key is used.')
    await type('Key file', '/elsewhere') // the saved key is for the other path
    expect(captions()).toContain('No file at this path on this Mac.')
    act(() => root.unmount())
    container.remove()
    vi.mocked(SavedSignIn).mockResolvedValue(saved(['key'], { differs: true }))
    await render({ initial: withKey })
    expect(captions()).toContain('No file at this path on this Mac.')
  })

  it('confirms Remove above the sheet: Cancel first, and Esc closes only the confirm', async () => {
    vi.mocked(SavedSignIn).mockResolvedValue(saved(['password', 'key']))
    const p = await render({ initial: record })
    remove().focus()
    await click(remove())
    expect(confirm().querySelector('h2')!.textContent).toBe('Remove what\'s saved for “me@h”?')
    expect(confirm().querySelector('p')!.textContent).toBe(
      'The saved password and private key are removed from the Keychain on this Mac. Portty asks again at the next sign-in.' +
      " Your key files aren't touched. If a key file is gone, this removes Portty's only copy.")
    expect(document.activeElement).toBe(inConfirm('Cancel'))
    expect(inConfirm('Remove Saved Sign-In').className).toContain('button--destructive')
    await key(window, 'Escape')
    expect(confirm()).toBeUndefined()
    expect(p.onClose).not.toHaveBeenCalled()
    expect(document.activeElement).toBe(remove())
    expect(RemoveSavedSignIn).not.toHaveBeenCalled()
  })

  it('removes at once, both buttons off meanwhile, then focuses Offer to save', async () => {
    vi.mocked(SavedSignIn).mockResolvedValue(saved(['password']))
    let done!: (reason: string) => void
    vi.mocked(RemoveSavedSignIn).mockReturnValue(new Promise((r) => { done = r }))
    const p = await render({ initial: { ...record, name: 'Office', offerToSave: 'key' } })
    await click(remove())
    expect(confirm().querySelector('h2')!.textContent).toBe('Remove what\'s saved for “Office”?')
    await click(inConfirm('Remove Saved Sign-In'))
    expect(Array.from(confirm().querySelectorAll('button'), (b) => b.disabled)).toEqual([true, true])
    vi.mocked(SavedSignIn).mockResolvedValue(saved())
    await act(async () => done(''))
    expect(vi.mocked(RemoveSavedSignIn).mock.calls).toEqual([['c1', []]])
    expect(confirm()).toBeUndefined()
    expect(line()).toBe('Nothing is saved for this connection.')
    expect(document.activeElement?.textContent).toBe('Passwords and Key')
    expect(SaveConnection).not.toHaveBeenCalled()
    await click(button('Cancel')) // undoes nothing: the sheet has no more to do
    expect(p.onClose).toHaveBeenCalledTimes(1)
    expect(RemoveSavedSignIn).toHaveBeenCalledTimes(1)
  })

  it('keeps the confirm and says why when it can’t remove', async () => {
    vi.mocked(SavedSignIn).mockResolvedValue(saved(['password']))
    vi.mocked(RemoveSavedSignIn).mockResolvedValue('keychain')
    await render({ initial: record })
    await click(remove())
    await click(inConfirm('Remove Saved Sign-In'))
    expect(confirm().querySelector('[role="alert"]')!.textContent).toBe(
      "Couldn't remove it: the Keychain on this Mac is locked or didn't answer. Unlock it, then try again.")
    await click(inConfirm('Cancel'))
    expect(line()).toBe('Saved on this Mac: password, for me@h:2222.')
  })
})

// Phase 32 (SYNC-02): another Mac, or a tab here, changes the connection while the sheet is open (UI-SPEC section 6).
describe('ConnectionSheet: changed or deleted meanwhile', () => {
  const record: Connection = { ...EMPTY, id: 'c1', name: 'Office', host: 'h', user: 'me' }
  const question = () => document.querySelectorAll<HTMLElement>('[role="dialog"]')[1]
  const inQuestion = (text: string) => Array.from(question().querySelectorAll('button')).find((b) => b.textContent === text)!
  const buttons = () => Array.from(container.querySelectorAll('form .dialog__buttons button'), (b) => b.textContent)
  const alert = () => container.querySelector('form [role="alert"]')?.textContent
  const DELETED = 'This connection was deleted while the sheet was open. Saving makes a new connection with these details, without saved sign-ins.'

  it('asks before it writes over a change, and Cancel keeps everything typed', async () => {
    vi.mocked(SaveConnection).mockResolvedValue({ id: '', status: 'changed', error: '' })
    const p = await render({ initial: record })
    await type('Host', 'mine.example')
    button('Save Connection').focus()
    await submit()
    expect(question().querySelector('h2')!.textContent).toBe('“Office” has changed')
    expect(question().querySelector('p')!.textContent).toBe(
      'It was changed while this sheet was open. Overwriting replaces that change with everything in this sheet.' +
      ' With iCloud sync on, that applies to all your Macs. To see the change, cancel here, then close and reopen the sheet.')
    expect(Array.from(question().querySelectorAll('button'), (b) => b.textContent)).toEqual(['Cancel', 'Overwrite'])
    expect(document.activeElement).toBe(inQuestion('Cancel'))
    expect(inQuestion('Overwrite').className).toContain('button--destructive')
    await key(window, 'Escape')
    expect(question()).toBeUndefined()
    expect(p.onClose).not.toHaveBeenCalled()
    expect(field('Host').value).toBe('mine.example')
    expect(document.activeElement).toBe(button('Save Connection'))

    await submit() // it asks again
    vi.mocked(SaveConnection).mockResolvedValue({ id: 'c1', status: 'saved', error: '' })
    await click(inQuestion('Overwrite'))
    const mine = { ...record, host: 'mine.example' }
    expect(vi.mocked(SaveConnection).mock.calls).toEqual([[mine, record], [mine, record], [mine, null]])
    expect(p.onSaved).toHaveBeenCalledTimes(1)
  })

  it('says why Overwrite could not write, in the sheet', async () => {
    vi.mocked(SaveConnection).mockResolvedValue({ id: '', status: 'changed', error: '' })
    const p = await render({ initial: { ...record, name: '' } })
    await submit()
    expect(question().querySelector('h2')!.textContent).toBe('“me@h” has changed')
    vi.mocked(SaveConnection).mockResolvedValue({ id: '', status: '', error: 'no space left' })
    await click(inQuestion('Overwrite'))
    expect(question()).toBeUndefined()
    expect(errors()).toEqual(["Couldn't save the connection: no space left. Fix that, then save again."])
    expect(p.onSaved).not.toHaveBeenCalled()
  })

  it.each(['the list', 'the first save', 'Overwrite'])('makes a new one of a deleted connection, noticed by %s', async (how) => {
    vi.mocked(SavedSignIn).mockResolvedValue(saved(['password']))
    const p = await render({ initial: record })
    await type('Host', 'mine.example')
    expect(buttons()).toEqual(['Cancel', 'Save Connection'])
    if (how === 'the list') {
      await change({ deleted: true })
      expect(SaveConnection).not.toHaveBeenCalled()
    } else {
      if (how === 'Overwrite') {
        vi.mocked(SaveConnection).mockResolvedValue({ id: '', status: 'changed', error: '' })
        await submit()
      }
      vi.mocked(SaveConnection).mockResolvedValue({ id: '', status: 'deleted', error: '' })
      if (how === 'Overwrite') await click(inQuestion('Overwrite'))
      else await submit()
      expect(question()).toBeUndefined()
    }
    expect(alert()).toBe(DELETED)
    expect(document.getElementById('connection-saved')).toBeNull()
    expect(button('Remove…')).toBeUndefined()
    expect(buttons()).toEqual(['Cancel', 'Save as New Connection'])
    expect(field('Host').value).toBe('mine.example')
    expect(p.onSaved).not.toHaveBeenCalled()

    vi.mocked(SaveConnection).mockClear().mockResolvedValue({ id: 'new', status: 'saved', error: '' })
    await submit()
    expect(vi.mocked(SaveConnection).mock.calls).toEqual([[{ ...record, id: '', host: 'mine.example' }, null]])
    expect(p.onSaved).toHaveBeenCalledTimes(1)
  })

  it('takes the question about a saved sign-in away with it', async () => {
    vi.mocked(SavedSignIn).mockResolvedValue(saved(['password']))
    await render({ initial: record })
    await click(button('Remove…'))
    expect(question()).toBeDefined()
    await change({ deleted: true })
    expect(question()).toBeUndefined()
    expect(alert()).toBe(DELETED)
  })

  it('does not call a new connection deleted', async () => {
    await render({ deleted: true })
    expect(alert()).toBeUndefined()
    expect(buttons()).toEqual(['Cancel', 'Save Connection'])
  })

  it('says above its footnote that a marked or kept connection is not synced', async () => {
    const line = "This connection was deleted on another Mac, so it isn't synced any more. Duplicate it to share it again. A saved key stays with this one."
    const p = await render({ initial: record })
    expect(captions()).not.toContain(line)
    await change({ apart: true }) // the deletion arrives now
    expect(captions().slice(-2)).toEqual([line, 'Other options, such as ProxyJump, come from ~/.ssh/config.'])
    expect(alert()).toBeUndefined()
    await submit()
    expect(vi.mocked(SaveConnection).mock.calls).toEqual([[record, record]])
    expect(p.onSaved).toHaveBeenCalled()
  })

  it('says that the Macs share the path of a missing key file', async () => {
    vi.mocked(ValidateConnection).mockResolvedValue({ fieldErrors: {}, keyMissing: true })
    vi.mocked(SavedSignIn).mockResolvedValue(saved(['key']))
    await render({ initial: { ...record, auth: 'key', keyFile: '/gone' }, shared: true })
    const line = 'No file at this path on this Mac. Your Macs share this path, so changing it here changes it on all of them.'
    expect(captions()).toContain(`${line} The saved key is used.`)
    await type('Key file', '/elsewhere')
    expect(captions()).toContain(line)
  })
})
