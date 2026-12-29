// Portty 30 (SFTP-12): one question of a sign-in in a dialog, word for word (30-UI-SPEC section 8).

import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'

import type { SFTPQuestion } from '../../wailsjs/go/main/App'
import { SftpSignInDialog } from '../SftpSignInDialog'

const question = (q: Partial<SFTPQuestion>): SFTPQuestion =>
  ({ id: 1, kind: 'password', text: "www@shop's password: ", line: '', key: '', other: false, ...q })

let root: Root
let box: HTMLDivElement
const answer = vi.fn()

beforeEach(() => {
  answer.mockReset()
  box = document.createElement('div')
  document.body.appendChild(box)
  root = createRoot(box)
})
afterEach(async () => {
  await act(async () => { root.unmount() })
  box.remove()
})

async function show(q: Partial<SFTPQuestion>) {
  const whole = question(q)
  await act(async () => { root.render(<SftpSignInDialog key={whole.id} server="www@shop" question={whole} onAnswer={answer} />) })
}
const dialog = () => box.querySelector<HTMLElement>('[role="dialog"]')!
const title = () => document.getElementById(dialog().getAttribute('aria-labelledby')!)!.textContent
const paragraphs = () => Array.from(dialog().querySelectorAll('p'), (p) => p.textContent)
const said = () => dialog().querySelector('.sftp-said')
const field = () => dialog().querySelector('input')
const label = () => dialog().querySelector(`label[for="${field()!.id}"]`)!.textContent
const buttons = () => Array.from(dialog().querySelectorAll('button'), (b) => b.textContent)
const button = (name: string) => Array.from(dialog().querySelectorAll('button')).find((b) => b.textContent === name)!
const click = (name: string) => act(async () => { button(name).click() })
function type(text: string) {
  Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(field()!, text)
  field()!.dispatchEvent(new Event('input', { bubbles: true }))
}
const esc = () => act(async () => { window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', cancelable: true })) })

describe('SftpSignInDialog: a question with a field', () => {
  it.each([
    ['password', { kind: 'password' }, 'Sign In to www@shop', 'Password', 'Sign In'],
    ['passphrase', { kind: 'passphrase', key: '~/.ssh/id_work' }, 'Unlock Key', 'Passphrase for ~/.ssh/id_work', 'Unlock Key'],
    ['answer', { kind: 'answer', text: 'Code: ' }, 'www@shop Needs an Answer', 'Answer', 'Send Answer'],
  ])('%s', async (_kind, q, heading, name, send) => {
    await show(q)
    expect(title()).toBe(heading)
    expect(label()).toBe(name)
    expect(buttons()).toEqual(['Cancel', send])
    expect(paragraphs()).toEqual([])
    expect(field()!.type).toBe('password')
    expect(field()!.autocomplete).toBe('off')
    expect(document.activeElement).toBe(field())
    type(' s3cret ')
    await click(send)
    expect(answer).toHaveBeenCalledExactlyOnceWith(true, ' s3cret ')
    expect(field()!.value).toBe('')
  })

  it('shows ssh’s words only for a question that isn’t its own', async () => {
    await show({ kind: 'password' })
    expect(said()).toBeNull()
    await show({ id: 2, kind: 'answer', text: 'Code from <b>your</b> phone\nor a spare one:' })
    expect(said()!.textContent).toBe('Code from <b>your</b> phone\nor a spare one:')
    expect(said()!.children).toHaveLength(0)
  })

  it('says above the field why it asks, and reads it with the field', async () => {
    const line = "The server didn't accept that password. Type it again."
    await show({ line })
    expect(paragraphs()).toEqual([line])
    const p = dialog().querySelector('p')!
    expect(p.compareDocumentPosition(field()!) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    expect(field()!.getAttribute('aria-describedby')).toBe(p.id)
  })

  it('says when a server on the way can be asking', async () => {
    await show({ kind: 'answer', text: 'Password: ', other: true })
    expect(paragraphs()).toEqual(['This question can come from a server on the way. A saved password never answers it.'])
  })

  it('is empty for the next question', async () => {
    await show({})
    type('half')
    await show({ id: 2 })
    expect(field()!.value).toBe('')
  })

  it('takes no Return that is still held from before', async () => {
    await show({})
    const press = (repeat: boolean) => {
      const e = new KeyboardEvent('keydown', { key: 'Enter', repeat, bubbles: true, cancelable: true })
      field()!.dispatchEvent(e)
      return e.defaultPrevented
    }
    expect(press(true)).toBe(true)
    expect(press(false)).toBe(false)
  })
})

describe('SftpSignInDialog: yes or no', () => {
  it('asks what ssh asks, with No in focus', async () => {
    await show({ kind: 'confirm', text: 'Allow use of key work?' })
    expect(title()).toBe('ssh Has a Question')
    expect(said()!.textContent).toBe('Allow use of key work?')
    expect(field()).toBeNull()
    expect(buttons()).toEqual(['No', 'Yes'])
    expect(document.activeElement).toBe(button('No'))
    await click('No')
    expect(answer).toHaveBeenLastCalledWith(true, 'no')
    await click('Yes')
    expect(answer).toHaveBeenLastCalledWith(true, 'yes')
  })

  it('asks about an unknown host, and Return cancels', async () => {
    const text = "The authenticity of host 'shop' can't be established.\nED25519 key fingerprint is SHA256:abc."
    await show({ kind: 'hostkey', text })
    expect(title()).toBe('First Connection to www@shop')
    expect(paragraphs()).toEqual([
      "This Mac doesn't know this server yet. Compare the fingerprint below with one you got from whoever runs the server.",
      'If you connect, the key is added to ~/.ssh/known_hosts.',
    ])
    expect(said()!.textContent).toBe(text)
    expect(buttons()).toEqual(['Cancel', 'Trust and Connect'])
    expect(document.activeElement).toBe(button('Cancel')) // so Return presses it
    await click('Cancel')
    expect(answer).toHaveBeenLastCalledWith(false, '')
    await click('Trust and Connect')
    expect(answer).toHaveBeenLastCalledWith(true, 'yes')
  })
})

describe('SftpSignInDialog: giving up', () => {
  it.each(['password', 'passphrase', 'answer', 'confirm', 'hostkey'])('Esc ends the attempt at a %s question', async (kind) => {
    await show({ kind })
    await esc()
    expect(answer).toHaveBeenCalledExactlyOnceWith(false, '')
  })

  it.each(['password', 'passphrase', 'answer'])('Cancel ends it at a %s question, without what was typed', async (kind) => {
    await show({ kind })
    type('half')
    await click('Cancel')
    expect(answer).toHaveBeenCalledExactlyOnceWith(false, '')
  })
})
