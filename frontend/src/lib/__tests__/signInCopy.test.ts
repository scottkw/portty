// Phase 29: the words of the question to save, row by row from UI-SPEC section 2.
import { describe, expect, it } from 'vitest'
import { deleteBody, outcomeLine, removeBody, saveButton, savedLine, saveMessage, syncedLine, syncLabel, syncNote } from '../signInCopy'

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

describe('what is saved (UI-SPEC section 3)', () => {
  // kinds, the list, its verb
  it.each([
    [[P], 'password', 'is'],
    [[F], 'key passphrase', 'is'],
    [[K], 'private key', 'is'],
    [[P, F], 'password and key passphrase', 'are'],
    [[P, F, K], 'password, key passphrase and private key', 'are'],
  ])('%j', (kinds, list, verb) => {
    const key = kinds.includes(K)
    expect(savedLine(kinds, 'me@h:22')).toBe(`Saved on this Mac: ${list}, for me@h:22.`)
    expect(removeBody(kinds)).toBe(
      `The saved ${list} ${verb} removed from the Keychain on this Mac. Portty asks again at the next sign-in.` +
      (key ? " Your key files aren't touched. If a key file is gone, this removes Portty's only copy." : ''))
  })
})

// 32-UI-SPEC section 5, the table at its beginning, without the lines about iCloud Keychain (32-08).
describe('deleteBody', () => {
  const OFF = 'This removes the saved connection from Portty.'
  const FILES = ' Your ~/.ssh/config and known hosts stay as they are.'
  const EVER = " If you turn sync on again, it's also deleted on your other Macs that sync, with the passwords saved there. A Mac with its own private key for it asks first."
  const ON = 'This removes the saved connection from Portty on this Mac, and on each other Mac that syncs when it next hears from iCloud, with the passwords saved there. A Mac with its own private key for it asks first.'
  const ONLY = " If a key file is gone, this removes Portty's only copy."
  const LAST = ' If a key file is gone, this may remove the last copy of the key.'
  const PASSWORD = " The saved password in this Mac's Keychain is also removed."
  const TWO = " The saved password and key passphrase in this Mac's Keychain are also removed."
  const ALL = " The saved password, key passphrase and private key in this Mac's Keychain are also removed."
  const UNKNOWN = " Anything saved for it in this Mac's Keychain is also removed."
  it.each([
    ['off', 'ok', [], OFF + FILES],
    ['off', 'ok', [P], OFF + FILES + PASSWORD],
    ['off', 'ok', [P, F], OFF + FILES + TWO],
    ['off', 'ok', [P, F, K], OFF + FILES + ALL + ONLY],
    ['off', 'locked', [], OFF + FILES + UNKNOWN],
    ['off', 'daemon_outdated', [], OFF + FILES + UNKNOWN],
    ['ever', 'ok', [], OFF + EVER + FILES],
    ['ever', 'ok', [P], OFF + EVER + FILES + PASSWORD],
    ['ever', 'ok', [P, F, K], OFF + EVER + FILES + ALL + ONLY],
    ['ever', 'locked', [], OFF + EVER + FILES + UNKNOWN],
    ['on', 'ok', [], ON + FILES],
    ['on', 'ok', [P], ON + FILES + PASSWORD],
    ['on', 'ok', [P, F, K], ON + FILES + ALL + LAST],
    ['on', 'locked', [], ON + FILES + UNKNOWN + LAST],
  ] as const)('sync %s, %s, %j', (sync, status, kinds, body) => {
    expect(deleteBody({ sync, status, kinds: [...kinds] })).toBe(body)
  })
})

// Portty 32 (SYNC-03): the switches (32-UI-SPEC section 4). The sheet's test has the caption and the errors.
describe('a sign-in in iCloud Keychain', () => {
  const state = (kind: string, state = 'off', passphrase = false, differs = false) =>
    ({ kind, state, own: true, synced: true, passphrase, differs, target: '', write: '' })

  it('names what a switch is for', () => {
    expect([state(P), state(F), state(K), state(K, 'off', true)].map(syncLabel)).toEqual([
      'Sync password with iCloud', 'Sync key passphrase with iCloud', 'Sync private key with iCloud', 'Sync private key and its passphrase with iCloud',
    ])
    expect(syncedLine([P, F, K], 'me@h:2222')).toBe('In iCloud Keychain: password, key passphrase and private key, for me@h:2222.')
  })

  it.each([
    [P, 'off', false, ''],
    [P, 'on', false, ''],
    [P, 'received', false, ''],
    [K, 'on', false, ''],
    [K, 'received', true, 'This Mac reaches the server with other details, so Portty asks.'],
    [P, 'own', false, 'This Mac uses its own password, not the one in iCloud Keychain.'],
    [K, 'own', false, 'This Mac uses its own private key, not the one in iCloud Keychain.'],
    [K, 'replaced', false, 'Another Mac replaced the private key in iCloud Keychain. This Mac still uses its own.'],
    [P, 'gone', false, "The password isn't in iCloud Keychain now. This Mac uses its own copy."],
    [F, 'gone', false, "The key passphrase isn't in iCloud Keychain now. This Mac uses its own copy."],
  ])('%s, %s, other details %s: %s', (kind, word, differs, text) => {
    expect(syncNote(state(kind, word, false, differs))).toBe(text)
  })
})
