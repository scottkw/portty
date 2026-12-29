import { describe, it, expect } from 'vitest'
import { arrange, drawnRows, permissions, range, typeAhead, type Sort } from '../fileList'
import type { SFTPItem } from '../../wailsjs/go/main/App'

const item = (name: string, extra: Partial<SFTPItem> = {}): SFTPItem =>
  ({ id: 0, name, exact: true, kind: 'file', size: 0, time: 0, mode: 0, ...extra })
const names = (items: SFTPItem[]) => items.map((i) => i.name)
const byName: Sort = { key: 'name', desc: false }

describe('arrange', () => {
  it('puts folders first and a link with the files, as Finder sorts names', () => {
    const items = [
      item('file10'), item('File2'), item('élan'), item('eel'), item('Zoo', { kind: 'folder' }), item('apps', { kind: 'folder' }),
      item('ego', { kind: 'link' }), item('fifo', { kind: 'other' }),
    ]
    expect(names(arrange(items, byName, false))).toEqual(['apps', 'Zoo', 'eel', 'ego', 'élan', 'fifo', 'File2', 'file10'])
    expect(names(arrange(items, { key: 'name', desc: true }, false)))
      .toEqual(['Zoo', 'apps', 'file10', 'File2', 'fifo', 'élan', 'ego', 'eel'])
    expect(items[0].name).toBe('file10') // the input stays as it is
  })
  it('sorts by size and date both ways, equal ones by name', () => {
    const items = [
      item('b', { size: 5, time: 30 }), item('a', { size: 5, time: 10 }), item('c', { size: 900, time: 20 }),
      item('l', { kind: 'link', size: 9999, time: 25 }), item('z', { kind: 'folder', size: 1, time: 1 }), item('y', { kind: 'folder', size: 64, time: 2 }),
    ]
    // A folder and a link show no size, so they don't sort by one.
    expect(names(arrange(items, { key: 'size', desc: true }, false))).toEqual(['y', 'z', 'c', 'a', 'b', 'l'])
    expect(names(arrange(items, { key: 'size', desc: false }, false))).toEqual(['y', 'z', 'l', 'a', 'b', 'c'])
    expect(names(arrange(items, { key: 'time', desc: true }, false))).toEqual(['y', 'z', 'b', 'l', 'c', 'a'])
    expect(names(arrange(items, { key: 'time', desc: false }, false))).toEqual(['z', 'y', 'a', 'c', 'l', 'b'])
  })
  it('leaves hidden items out unless they are wanted', () => {
    const items = [item('.zshrc'), item('a'), item('.config', { kind: 'folder' })]
    expect(names(arrange(items, byName, false))).toEqual(['a'])
    expect(names(arrange(items, byName, true))).toEqual(['.config', '.zshrc', 'a'])
  })
})

describe('typeAhead', () => {
  const items = ['apps', 'Élan', 'elbow', 'file2', '-x'].map((n) => item(n))
  it('finds the first name that starts with the keys, whatever the capitals and accents', () => {
    expect(typeAhead(items, 'e')).toBe(1)
    expect(typeAhead(items, 'ELB')).toBe(2)
    expect(typeAhead(items, 'él')).toBe(1)
    expect(typeAhead(items, '-')).toBe(4)
    expect(typeAhead(items, 'lan')).toBe(-1)
  })
})

describe('range', () => {
  it('takes everything between two rows, in either direction', () => {
    const items = [1, 2, 3, 4].map((id) => item(`f${id}`, { id }))
    expect(range(items, 1, 3)).toEqual([2, 3, 4])
    expect(range(items, 2, 0)).toEqual([1, 2, 3])
    expect(range(items, 2, 2)).toEqual([3])
  })
})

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
    expect(drawnRows(10_000, 28 * 10_000, 560, -1).pop()).toBe(9999)
    expect(drawnRows(3, 0, 560, -1)).toEqual([0, 1, 2])
    expect(drawnRows(0, 0, 560, -1)).toEqual([])
  })
  it('always includes the current row, once', () => {
    expect(drawnRows(10_000, 0, 560, 9000).pop()).toBe(9000)
    expect(drawnRows(10_000, 28 * 9000, 560, 3)[0]).toBe(3)
    expect(drawnRows(10_000, 0, 560, 4).filter((i) => i === 4)).toHaveLength(1)
    expect(drawnRows(3, 0, 560, 7)).toEqual([0, 1, 2]) // the row went away
  })
})

describe('permissions', () => {
  it('writes the bits as ls does', () => {
    expect([0o755, 0o644, 0, 0o4755, 0o4644, 0o2710, 0o2700, 0o1777, 0o1776].map(permissions)).toEqual([
      'rwxr-xr-x', 'rw-r--r--', '---------', 'rwsr-xr-x', 'rwSr--r--', 'rwx--s---', 'rwx--S---', 'rwxrwxrwt', 'rwxrwxrwT',
    ])
  })
})
