import { describe, it, expect } from 'vitest'
import { drawnRows } from '../fileList'

describe('drawnRows', () => {
  it('returns about 60 rows around what is in view', () => {
    const rows = drawnRows(10_000, 28 * 5000, 560, -1)
    expect(rows.length).toBeGreaterThan(50)
    expect(rows.length).toBeLessThan(70)
    expect(rows).toContain(5000)
    expect(rows).toContain(5019)
  })
  it('stays inside the list at both ends', () => {
    expect(drawnRows(10_000, 0, 560, -1)[0]).toBe(0)
    expect(drawnRows(10_000, 28 * 10_000, 560, -1).at(-1)).toBe(9999)
    expect(drawnRows(3, 0, 560, -1)).toEqual([0, 1, 2])
    expect(drawnRows(0, 0, 560, -1)).toEqual([])
  })
  it('always includes the current row, once', () => {
    expect(drawnRows(10_000, 0, 560, 9000).at(-1)).toBe(9000)
    expect(drawnRows(10_000, 28 * 9000, 560, 3)[0]).toBe(3)
    expect(drawnRows(10_000, 0, 560, 4).filter((i) => i === 4)).toHaveLength(1)
    expect(drawnRows(3, 0, 560, 7)).toEqual([0, 1, 2]) // the row went away
  })
})
