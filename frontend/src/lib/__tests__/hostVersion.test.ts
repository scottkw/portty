// Fix 3 (2026-11-28): an open viewer page reloads once when the host it reconnects to runs another Portty version.

import { describe, it, expect, vi, beforeEach } from 'vitest'

// Each test is a fresh page load: the page's version lives in the module.
async function page() {
  vi.resetModules()
  return (await import('../hostVersion')).reloadIfHostUpgraded
}

beforeEach(() => {
  sessionStorage.clear()
})

describe('reloadIfHostUpgraded', () => {
  it('reloads once when a reconnect hello names another version', async () => {
    const check = await page()
    const reload = vi.fn()
    expect(check('v2.0.0-rc.4', reload)).toBe(false) // the first hello: the host that served the page
    expect(check('v2.0.0-rc.4', reload)).toBe(false) // a reconnect to the same host
    expect(check('v2.0.0-rc.6', reload)).toBe(true)
    expect(reload).toHaveBeenCalledTimes(1)
  })

  it('never reloads while the version matches, or when a host sends none', async () => {
    const check = await page()
    const reload = vi.fn()
    check('v2.0.0-rc.6', reload)
    check('v2.0.0-rc.6', reload)
    check(undefined, reload)
    check('', reload)
    expect(reload).not.toHaveBeenCalled()
  })

  it('does not loop: the reloaded page, or one still told another version, reloads no more for it', async () => {
    let check = await page()
    const reload = vi.fn()
    check('v2.0.0-rc.4', reload)
    check('v2.0.0-rc.6', reload)
    expect(reload).toHaveBeenCalledTimes(1)
    // The reload: a new page load, in the same tab session.
    check = await page()
    check('v2.0.0-rc.6', reload)
    check('v2.0.0-rc.6', reload)
    expect(reload).toHaveBeenCalledTimes(1)
    // A page that somehow still runs old code and hears rc.6 again does not reload a second time.
    check = await page()
    check('v2.0.0-rc.4', reload)
    check('v2.0.0-rc.6', reload)
    expect(reload).toHaveBeenCalledTimes(1)
  })

  it('does not reload when sessionStorage is unavailable', async () => {
    const check = await page()
    const reload = vi.fn()
    vi.spyOn(window, 'sessionStorage', 'get').mockImplementation(() => {
      throw new Error('SecurityError')
    })
    check('v2.0.0-rc.4', reload)
    expect(check('v2.0.0-rc.6', reload)).toBe(false)
    expect(reload).not.toHaveBeenCalled()
    vi.restoreAllMocks()
  })
})
