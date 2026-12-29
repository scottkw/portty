/**
 * createTab seeds the sessions list and always activates the new tab.
 *
 * Originally Phase 168 code review CR-01 (168-REVIEW.md): the footer
 * "Share Session" button resolves the active session via
 * `sessions.find(s => s.id === activeId)`, so createTab must append a
 * SessionInfo-shaped entry synchronously, or Share silently no-ops for a
 * just-created session until the next poll.
 *
 * Portty 02-06 (NAV-03): the Hub and its "stay on Hub after creating a
 * session" preference are gone, so createTab always activates the new tab
 * and reads no preference.
 *
 * App.tsx's createTab is not exported and App is not fully mounted in this
 * codebase's test suite (established convention: source-inspection via
 * App.tsx?raw for App-level logic — see App.open-remote.test.tsx,
 * App.wiring.test.tsx).
 */
import { describe, it, expect } from 'vitest'
import raw from '../../App.tsx?raw'

// Portty 28: createTab and the SSH connect share addSessionTab, which adds the tab and seeds the list.
const shared = () => raw.slice(raw.indexOf('const addSessionTab = useCallback'), raw.indexOf('const createTab = useCallback'))
const createTab = () => raw.slice(raw.indexOf('const createTab = useCallback'), raw.indexOf('const removeTabState = useCallback'))

describe('createTab seeds sessions and activates the new tab — source contract', () => {
  it('createTab and the SSH connect both add through addSessionTab, which calls setSessions (not just setTabs)', () => {
    expect(createTab()).toContain('addSessionTab(sessionId, defaultName, grid, { workDir })')
    expect(raw).toContain('addSessionTab(r.sessionId, name, grid, { ssh:')
    expect(shared()).toContain('setTabs((prev) => [...prev, tab])')
    expect(shared()).toContain('setSessions((prev) => [')
    // Neither caller has its own copy.
    expect(raw.match(/setTabs\(\(prev\) => \[\.\.\.prev, tab\]\)/g)).toHaveLength(1)
  })

  it('the appended sessions entry is keyed by the same sessionId as the new tab', () => {
    const seedIdx = shared().indexOf('setSessions((prev) => [')
    expect(seedIdx).toBeGreaterThan(-1)
    expect(shared().slice(seedIdx, seedIdx + 500)).toContain('id: sessionId,')
  })

  it('the entry is added inside the same try block as CreateSession — after the id is known, before the catch', () => {
    const body = createTab()
    const sessionIdIdx = body.indexOf('const sessionId = await CreateSession(')
    const addIdx = body.indexOf('addSessionTab(sessionId')
    const catchIdx = body.indexOf('} catch (err) {')
    expect(sessionIdIdx).toBeGreaterThan(-1)
    expect(addIdx).toBeGreaterThan(sessionIdIdx)
    expect(catchIdx).toBeGreaterThan(addIdx)
  })

  it('the Share popover resolves its session from sessions + activeId (works before the next poll)', () => {
    expect(raw).toContain('sharePopoverOpen ? sessions.find((s) => s.id === activeId) : undefined')
  })

  it('a new session tab is always activated, with no stay-on-Hub preference (NAV-03)', () => {
    const body = shared()
    const tabsIdx = body.indexOf('setTabs((prev) => [...prev, tab])')
    const activeIdx = body.indexOf('setActiveId(sessionId)')
    expect(tabsIdx).toBeGreaterThan(-1)
    expect(activeIdx).toBeGreaterThan(tabsIdx)
    // Unconditional: no if-guard sits between adding the tab and activating it.
    expect(body.slice(tabsIdx, activeIdx)).not.toMatch(/\bif\s*\(/)
    expect(raw).not.toMatch(/stayOnHub/i)
  })
})
