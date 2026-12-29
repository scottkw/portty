// Phase 29 (CRED-02, CRED-03): every word of the question to save (UI-SPEC
// section 2). The words come from the kinds and codes alone, so text from
// another Mac is never shown.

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

/** "password, key passphrase and private key", with the verb to match. */
function listed(kinds: string[]): { list: string; verb: string } {
  const names = kinds.map((k) => KINDS[k] ?? k)
  const last = names.pop()!
  return names.length ? { list: `${names.join(', ')} and ${last}`, verb: 'are' } : { list: last, verb: 'is' }
}

export function savedLine(kinds: string[], target: string): string {
  return `Saved on this Mac: ${listed(kinds).list}, for ${target}.`
}

export function removeBody(kinds: string[]): string {
  const { list, verb } = listed(kinds)
  const body = `The saved ${list} ${verb} removed from the Keychain on this Mac. Portty asks again at the next sign-in.`
  return kinds.includes('key') ? `${body} Your key files aren't touched. ${ONLY_COPY}` : body
}

/** What a delete says about the Keychain; '' when nothing is saved. */
export function deleteSentence(status: string, kinds: string[]): string {
  if (status !== 'ok') return "Anything saved for it in this Mac's Keychain is also removed."
  if (kinds.length === 0) return ''
  const { list, verb } = listed(kinds)
  const sentence = `The saved ${list} in this Mac's Keychain ${verb} also removed.`
  return kinds.includes('key') ? `${sentence} ${ONLY_COPY}` : sentence
}
