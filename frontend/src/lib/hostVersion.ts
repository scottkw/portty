/**
 * An open browser page keeps running the JavaScript it loaded, so after the host
 * upgrades a reconnecting viewer would run the old page against the new daemon.
 * The page's first hello names the version that served it; a later hello with
 * another version reloads the page once (same URL, fragment included).
 */

const RELOADED_FOR = 'portty.reloadedFor'

/** The host version of this page load's first hello: the Portty that served the page. */
let pageVersion: string | undefined

/** Call with each hello's version. Returns whether it asked for a reload. */
export function reloadIfHostUpgraded(version: string | undefined, reload: () => void = () => window.location.reload()): boolean {
  if (!version) return false
  if (pageVersion === undefined) {
    pageVersion = version
    return false
  }
  if (version === pageVersion) return false
  // At most once per version, so a host that keeps reporting a new version cannot loop the page.
  try {
    if (sessionStorage.getItem(RELOADED_FOR) === version) return false
    sessionStorage.setItem(RELOADED_FOR, version)
  } catch {
    return false
  }
  reload()
  return true
}
