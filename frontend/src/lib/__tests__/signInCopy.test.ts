// Phase 29: the words of the question to save, row by row from UI-SPEC section 2.
import { describe, expect, it } from 'vitest'
import { outcomeLine, saveButton, saveMessage } from '../signInCopy'

const P = 'password'
const F = 'passphrase'
const K = 'key'
const here = 'in the Keychain on this Mac'
const there = 'in the Keychain on studio, the Mac running this tab'

// name of the row, kinds, replace, the message without its "where", the button
const rows: [string, string[], string[], (where: string) => string, string][] = [
  ['Password (typed)', [P], [], (w) => `Save the password for “box” ${w}?`, 'Save Password'],
  ['Key passphrase, Passwords', [F], [], (w) => `Save the key passphrase for “box” ${w}?`, 'Save Passphrase'],
  ['Key passphrase, Passwords and Key', [F, K], [], (w) => `Save the private key and its passphrase for “box” ${w}?`, 'Save Key'],
  ['Key without passphrase', [K], [], (w) => `Save the private key for “box” ${w}?`, 'Save Key'],
  ['Passphrase and password', [P, F], [], (w) => `Save the password and key passphrase for “box” ${w}?`, 'Save Both'],
  ['Passphrase and password, with key', [P, F, K], [], (w) => `Save the password, private key and passphrase for “box” ${w}?`, 'Save All'],
  ['Password and a key without passphrase', [P, K], [], (w) => `Save the password and private key for “box” ${w}?`, 'Save Both'],
  ['Password replaced', [P], [P], (w) => `Replace the saved password for “box” ${w}?`, 'Replace Password'],
  ['Passphrase replaced', [F], [F], (w) => `Replace the saved key passphrase for “box” ${w}?`, 'Replace Passphrase'],
  ['Passphrase replaced, with a saved key', [F, K], [F], (w) => `Replace the saved private key and its passphrase for “box” ${w}?`, 'Replace Key'],
  ['Key replaced', [K], [K], (w) => `Replace the saved private key for “box” ${w}?`, 'Replace Key'],
  ['Both typed, one a replacement', [P, F], [P], (w) => `Replace what's saved for “box” ${w}?`, 'Replace Saved Sign-In'],
]

describe('the question to save', () => {
  it.each(rows)('%s', (_name, kinds, replace, message, button) => {
    expect(saveMessage({ session: 'box', mac: null, kinds, replace })).toBe(message(here))
    expect(saveMessage({ session: 'box', mac: 'studio', kinds, replace })).toBe(message(there))
    expect(saveButton({ kinds, replace })).toBe(button)
  })
})

describe('after Save', () => {
  const failed = (at: string) => `Couldn't save to the Keychain on ${at}. Nothing was saved.`
  // name of the row, code, this Mac's line, the named Mac's line, warning
  const outcomes: [string, string, string, string, boolean][] = [
    ['Saved', 'saved', 'Saved in the Keychain on this Mac.', 'Saved in the Keychain on studio.', false],
    ['Keychain locked', 'locked',
      "Couldn't save: the Keychain on this Mac is locked. Unlock it, then try again.",
      "Couldn't save: the Keychain on studio is locked. Unlock it, then try again.", true],
    ['Other write error', 'failed', failed('this Mac'), failed('studio'), true],
    ['Unusable key', 'unusable',
      "Portty can't use this kind of key from the Keychain, so the key wasn't saved.",
      "Portty can't use this kind of key from the Keychain, so the key wasn't saved.", true],
    ['Other Mac unreachable', 'unreachable', failed('this Mac'), "Couldn't reach studio, so nothing was saved.", true],
    ['Expired', 'expired',
      "It's too late to save this one. Portty asks again at the next sign-in.",
      "It's too late to save this one. Portty asks again at the next sign-in.", false],
    ['An unknown code', 'rm -rf', failed('this Mac'), failed('studio'), true],
  ]
  it.each(outcomes)('%s', (_name, code, mine, theirs, warning) => {
    expect(outcomeLine(code, null)).toEqual({ text: mine, warning })
    expect(outcomeLine(code, 'studio')).toEqual({ text: theirs, warning })
  })
})
