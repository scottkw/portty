// Portty 31 (FILE-04): the steps of one text area, back and forth.

import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { TextHistory, type Range } from '../textHistory'

beforeEach(() => { vi.useFakeTimers() })
afterEach(() => { vi.useRealTimers() })

/** A text with a cursor, changed as a text area is. */
function pad(text = '') {
  const history = new TextHistory()
  const p = {
    text, sel: [0, 0] as Range,
    /** Puts s in place of what is selected. */
    put(s: string, typing = true) {
      const [was, sel] = [p.text, p.sel]
      p.text = was.slice(0, sel[0]) + s + was.slice(sel[1])
      p.sel = [sel[0] + s.length, sel[0] + s.length]
      history.record(was, p.text, sel, p.sel, typing)
    },
    key(s: string) { for (const c of s) { p.put(c); vi.advanceTimersByTime(100) } },
    /** Deletes as ⌫ does, or as fn⌫. */
    del(n: number, forward = false) {
      for (let i = 0; i < n; i++) {
        const [was, sel] = [p.text, p.sel]
        const at = forward ? sel[0] : sel[0] - 1
        p.text = was.slice(0, at) + was.slice(at + 1)
        p.sel = [at, at]
        history.record(was, p.text, sel, p.sel, true)
      }
    },
    step(forward: boolean): [string, Range] | null {
      const c = forward ? history.redo() : history.undo()
      if (!c) return null
      p.text = p.text.slice(0, c.from) + c.text + p.text.slice(c.to)
      p.sel = c.select
      return [p.text, p.sel]
    },
    undo: () => p.step(false),
    redo: () => p.step(true),
  }
  return p
}

describe('TextHistory', () => {
  it('goes back and forth over typing, with the selections', () => {
    const p = pad('ab')
    expect([p.undo(), p.redo()]).toEqual([null, null])
    p.sel = [1, 1]
    p.key('xyz')
    expect(p.text).toBe('axyzb')
    expect([p.undo(), p.undo()]).toEqual([['ab', [1, 1]], null])
    expect([p.redo(), p.redo()]).toEqual([['axyzb', [4, 4]], null])
  })

  it('makes a new step after a pause, a new line, a moved cursor, and between typing and deleting', () => {
    const p = pad()
    p.key('one')
    vi.advanceTimersByTime(1000)
    p.key('two')
    p.key('\n')
    p.key('four')
    p.del(2)
    p.sel = [0, 0]
    p.key('0')
    const all = []
    for (let s = p.undo(); s; s = p.undo()) all.push(s[0])
    expect(all).toEqual(['onetwo\nfo', 'onetwo\nfour', 'onetwo\n', 'onetwo', 'one', ''])
  })

  it('joins letters that are the same as the ones beside them', () => {
    const p = pad('--')
    p.key('---')
    expect(p.text).toBe('-----')
    expect([p.undo(), p.undo()]).toEqual([['--', [0, 0]], null])
    const q = pad('aaaa')
    q.sel = [3, 3]
    q.del(2)
    expect(q.undo()).toEqual(['aaaa', [3, 3]])
    q.sel = [1, 1]
    q.del(2, true)
    expect([q.undo(), q.undo()]).toEqual([['aaaa', [1, 1]], null])
  })

  it('has a paste and a replaced selection as steps, with what was selected', () => {
    const p = pad('one two three')
    p.sel = [4, 7]
    p.key('2!')
    expect(p.text).toBe('one 2! three')
    p.put('a\nb', false)
    p.key('c')
    expect(p.text).toBe('one 2!a\nbc three')
    expect([p.undo(), p.undo(), p.undo(), p.undo()]).toEqual([['one 2!a\nb three', [9, 9]], ['one 2! three', [6, 6]], ['one two three', [4, 7]], null])
    expect([p.redo(), p.redo(), p.redo()].map((s) => s![0])).toEqual(['one 2! three', 'one 2!a\nb three', 'one 2!a\nbc three'])
  })

  it('has no way forward after new typing, and doesn’t join over an undo', () => {
    const p = pad()
    p.put('a', false)
    p.key('b')
    p.undo()
    p.key('c')
    expect(p.redo()).toBeNull()
    expect([p.undo(), p.undo()]).toEqual([['a', [1, 1]], ['', [0, 0]]])
  })

  it('takes any change, wherever the cursor was, and never cuts a character in two', () => {
    const h = new TextHistory()
    for (const [a, b] of [['x😀y', 'x😁y'], ['😀', '😀😀'], ['abc', 'c'], ['e', 'é'], ['teh cat', 'the cat'], ['aXbXc', 'aYbYc'], ['', '\ud83d']]) {
      h.record(a, b, [a.length, a.length], [b.length, b.length])
      const back = h.undo()!
      expect(b.slice(0, back.from) + back.text + b.slice(back.to)).toBe(a)
      const on = h.redo()!
      expect(a.slice(0, on.from) + on.text + a.slice(on.to)).toBe(b)
      if (a.length > 1) expect([back.text, on.text].join('')).not.toMatch(/^[\udc00-\udfff]|[\ud800-\udbff]$/)
    }
    h.record('same', 'same', [0, 0], [4, 4])
    expect(h.undo()!.text).toBe('') // the one before: nothing changed
  })

  it('drops the oldest steps over 20 MB of text', () => {
    const p = pad()
    const big = 'x'.repeat(8_000_000)
    for (let i = 0; i < 4; i++) p.put(big, false)
    expect([p.undo(), p.undo(), p.undo()].map((s) => s && s[0].length)).toEqual([24_000_000, 16_000_000, null])
    p.put('y'.repeat(20_000_001), false) // too much for one step
    expect(p.undo()).toBeNull()
  })
})
