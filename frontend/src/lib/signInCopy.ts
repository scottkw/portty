// Phase 29 (CRED-02, CRED-03): every word of the question to save (UI-SPEC
// section 2). The words come from the kinds and codes alone, so text from
// another Mac is never shown.
import type { EditAsk } from '../components/EditQuestionDialog'
import type { SignInState } from '../wailsjs/go/main/App'

/** session is the tab's name; mac the Mac running the tab, null when it is this one. */
export interface SaveAsk {
  session: string
  mac: string | null
  kinds: string[]
  replace: string[]
}

export function saveMessage({ session, mac, kinds, replace }: SaveAsk): string {
  const password = kinds.includes('password')
  const passphrase = kinds.includes('passphrase')
  const key = kinds.includes('key')
  const name = `“${session}”`
  const where = mac === null ? 'in the Keychain on this Mac' : `in the Keychain on ${mac}, the Mac running this tab`
  if (replace.length > 0) {
    if (password && (passphrase || key)) return `Replace what's saved for ${name} ${where}?`
    const what = password ? 'password' : passphrase ? (key ? 'private key and its passphrase' : 'key passphrase') : 'private key'
    return `Replace the saved ${what} for ${name} ${where}?`
  }
  let what: string
  if (password && passphrase) what = key ? 'password, private key and passphrase' : 'password and key passphrase'
  else if (password) what = key ? 'password and private key' : 'password'
  else if (passphrase) what = key ? 'private key and its passphrase' : 'key passphrase'
  else what = 'private key'
  return `Save the ${what} for ${name} ${where}?`
}

export function saveButton({ kinds, replace }: Pick<SaveAsk, 'kinds' | 'replace'>): string {
  const password = kinds.includes('password')
  const key = kinds.includes('key')
  const both = password && (key || kinds.includes('passphrase'))
  if (replace.length > 0) {
    if (both) return 'Replace Saved Sign-In'
    return password ? 'Replace Password' : key ? 'Replace Key' : 'Replace Passphrase'
  }
  if (both) return key && kinds.includes('passphrase') ? 'Save All' : 'Save Both'
  return password ? 'Save Password' : key ? 'Save Key' : 'Save Passphrase'
}

/** The line for what became of an answer; an unknown code is a save that failed. */
export function outcomeLine(code: string, mac: string | null): { text: string; warning: boolean } {
  const at = mac ?? 'this Mac'
  if (code === 'saved') return { text: `Saved in the Keychain on ${at}.`, warning: false }
  if (code === 'expired') return { text: "It's too late to save this one. Portty asks again at the next sign-in.", warning: false }
  if (code === 'locked') return { text: `Couldn't save: the Keychain on ${at} is locked. Unlock it, then try again.`, warning: true }
  if (code === 'unusable') return { text: "Portty can't use this kind of key from the Keychain, so the key wasn't saved.", warning: true }
  if (code === 'unreachable' && mac !== null) return { text: `Couldn't reach ${mac}, so nothing was saved.`, warning: true }
  return { text: `Couldn't save to the Keychain on ${at}. Nothing was saved.`, warning: true }
}

// What is saved (UI-SPEC section 3): the sheet's line and the two confirms.
const KINDS: Record<string, string> = { password: 'password', passphrase: 'key passphrase', key: 'private key' }
const ONLY_COPY = "If a key file is gone, this removes Portty's only copy."
const LAST_COPY = 'If a key file is gone, this may remove the last copy of the key.'

/** "password, key passphrase and private key", with the verb to match. */
function listed(kinds: string[]): { list: string; verb: string } {
  const names = kinds.map((k) => KINDS[k] ?? k)
  const last = names.pop()!
  return names.length ? { list: `${names.join(', ')} and ${last}`, verb: 'are' } : { list: last, verb: 'is' }
}

export function savedLine(kinds: string[], target: string): string {
  return `Saved on this Mac: ${listed(kinds).list}, for ${target}.`
}

// The switches for iCloud Keychain (32-UI-SPEC section 4). No text says that something was synced: Portty can't know.
export const syncedLine = (kinds: string[], target: string): string => `In iCloud Keychain: ${listed(kinds).list}, for ${target}.`

export const SYNC_SIGN_IN_CAPTION =
  "Uses iCloud Keychain, which must be on on each Mac. Portty can't check that. A switch works at once, even if you cancel this sheet. If you turned the same one on on another Mac, wait until it shows here: turning it on too early can replace the other Mac's."

export const syncIsOn = ({ state }: SignInState): boolean => state === 'on' || state === 'received'

export function syncLabel({ kind, passphrase }: SignInState): string {
  return `Sync ${KINDS[kind]}${kind === 'key' && passphrase ? ' and its passphrase' : ''} with iCloud`
}

/** What the switch alone doesn't say, or ''. */
export function syncNote(s: SignInState): string {
  const kind = KINDS[s.kind]
  if (syncIsOn(s)) return s.differs ? 'This Mac reaches the server with other details, so Portty asks.' : ''
  switch (s.state) {
    case 'own': return `This Mac uses its own ${kind}, not the one in iCloud Keychain.`
    case 'replaced': return `Another Mac replaced the ${kind} in iCloud Keychain. This Mac still uses its own.`
    case 'gone': return `The ${kind} isn't in iCloud Keychain now. This Mac uses its own copy.`
  }
  return ''
}

/** A question about a switch. The buttons' actions are SyncSignIn's. */
type SyncQuestion = { title: string; body: string; buttons: EditAsk['buttons'] }

/** The question when this Mac and iCloud Keychain have different ones. */
export function syncAsk(kind: string, name: string): SyncQuestion {
  return {
    title: `iCloud Keychain has another ${KINDS[kind]} for “${name}”`,
    body: "Use This Mac's replaces the one in iCloud Keychain, for the Macs that use it. Use iCloud's replaces this Mac's copy." +
      (kind === 'key' ? ' A Mac with its own key keeps it. If a key file is gone, the one replaced may be the last copy.' : ''),
    buttons: [{ label: 'Cancel', action: 'cancel' }, { label: "Use iCloud's", action: 'on-icloud' }, { label: "Use This Mac's", action: 'on-this-mac' }],
  }
}

/** Nothing was done: what is in iCloud Keychain isn't what a question was about. */
export const ICLOUD_CHANGED = 'What is in iCloud Keychain has just changed, so nothing was done. Try again.'

/** Why a switch couldn't be turned on, by SyncSignIn's status. */
export function syncProblem(status: string): string {
  switch (status) {
    case 'changed': return ICLOUD_CHANGED
    case 'no_access': return "Couldn't turn this on: this copy of Portty can't use iCloud Keychain."
    case 'unreachable': return "Couldn't turn this on: Portty's background service on this Mac didn't answer. Try again."
  }
  return "Couldn't turn this on: the Keychain on this Mac is locked or didn't answer. Unlock it, then try again."
}

/** The question before a switch is turned off. */
export function syncOffAsk(kind: string, name: string): SyncQuestion {
  return {
    title: `Stop syncing the ${KINDS[kind]} for “${name}” on this Mac?`,
    body: 'This Mac keeps its own copy. Your other Macs can go on using the one in iCloud Keychain. If you remove it there, Macs without their own copy ask at the next sign-in.' +
      (kind === 'key' ? " A Mac without the key file then can't use this key." : ''),
    buttons: [
      { label: 'Cancel', action: 'cancel', look: 'secondary' },
      { label: 'Remove for All Macs', action: 'off-for-all', look: 'destructive' },
      { label: 'Turn Off Here', action: 'off-here', look: 'primary' },
    ],
  }
}

/** What went wrong when a switch was turned off. */
export function syncOffProblem(status: string, kind: string): string {
  switch (status) {
    case 'still_synced': return `Turned off on this Mac, but the ${KINDS[kind]} is still in iCloud Keychain. Your other Macs can use it.`
    case 'changed': return ICLOUD_CHANGED
    case 'unreachable': return "Couldn't turn this off: Portty's background service on this Mac didn't answer. Try again."
  }
  return "Couldn't turn this off: the Keychain on this Mac is locked or didn't answer. Nothing was changed."
}

/** The body of Remove…: kinds are the own copies, synced what is in iCloud Keychain, which goes too. */
export function removeBody(kinds: string[], synced: string[] = []): string {
  const key = [...kinds, ...synced].includes('key')
  const here = listed(kinds)
  const there = listed(synced)
  return [
    kinds.length > 0 && `The saved ${here.list} ${here.verb} removed from the Keychain on this Mac. Portty asks again at the next sign-in.`,
    kinds.includes('key') && "Your key files aren't touched.",
    synced.length > 0 && `The ${there.list} in iCloud Keychain ${there.verb} removed for all your Macs. A Mac without its own copy asks at the next sign-in.`,
    key && (synced.length > 0 ? LAST_COPY : ONLY_COPY),
  ].filter(Boolean).join(' ')
}

/**
 * The question before a connection is deleted (32-UI-SPEC section 5). sync: ever is off now and on before on this Mac.
 * A marked or kept connection is deleted as with sync off. status, kinds and synced are SavedSignIn's.
 */
export function deleteBody({ sync, status, kinds, synced }: { sync: 'off' | 'ever' | 'on'; status: string; kinds: string[]; synced: string[] }): string {
  const known = status === 'ok'
  const { list, verb } = listed(kinds)
  const there = listed(synced)
  const stays = `for your other Macs${sync === 'ever' ? ' until then' : ''}.`
  // What may take the last copy of a key from all Macs, now or once sync is on again.
  const last = !known ? sync !== 'off' : sync === 'on' ? [...kinds, ...synced].includes('key') : sync === 'ever' && synced.includes('key')
  return [
    sync === 'on'
      ? 'This removes the saved connection from Portty on this Mac, and on each other Mac that syncs when it next hears from iCloud, with the passwords saved there. A Mac with its own private key for it asks first.'
      : 'This removes the saved connection from Portty.',
    sync === 'ever' && "If you turn sync on again, it's also deleted on your other Macs that sync, with the passwords saved there. A Mac with its own private key for it asks first.",
    'Your ~/.ssh/config and known hosts stay as they are.',
    !known ? `Anything saved for it in this Mac's Keychain ${sync === 'on' ? 'and in iCloud Keychain ' : ''}is also removed.`
      : kinds.length > 0 && `The saved ${list} in this Mac's Keychain ${verb} also removed.`,
    !known ? sync !== 'on' && `Anything in iCloud Keychain stays ${stays}`
      : synced.length > 0 && `The ${there.list} in iCloud Keychain ${sync === 'on' ? `${there.verb} removed for all your Macs.` : `${synced.length > 1 ? 'stay' : 'stays'} ${stays}`}`,
    last ? LAST_COPY : kinds.includes('key') && !synced.includes('key') && ONLY_COPY,
  ].filter(Boolean).join(' ')
}

/** The kinds in iCloud Keychain that deleteBody says are removed. */
export const deleteTold = ({ sync, status, synced }: { sync: string; status: string; synced: string[] }): string[] =>
  sync !== 'on' ? [] : status === 'ok' ? synced : Object.keys(KINDS)
