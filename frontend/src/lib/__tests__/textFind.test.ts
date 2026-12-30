// Portty 31 (FILE-04): the matches of a plain text in a text.

import { describe, it, expect } from 'vitest'
import { findAll } from '../textFind'

describe('findAll', () => {
  it.each([
    ['nothing here', 'x', false, []],
    ['one two', 'two', false, [4]],
    ['text', '', false, []],
    ['aaa', 'aa', false, [0]],
    ['aaaa', 'aa', false, [0, 2]],
    ['Listen listen LISTEN', 'listen', false, [0, 7, 14]],
    ['Listen listen LISTEN', 'listen', true, [7]],
    ['ÄÖ äö', 'äö', false, [0, 3]],
    ['a.b axb a.b', 'a.b', false, [0, 8]],
    ['$x[0] = (a|b)*{2}^\\d-/+?', '(a|b)*{2}^\\d-/+?', false, [8]],
    ['$x[0]', '$x[0]', true, [0]],
    ['one\ntwo\none\ntwo', 'one\ntwo', false, [0, 8]],
    ['one\ntwo', 'e.t', false, []],
    ['İİ x', 'x', false, [3]], // its lower case is two characters
    ['İstanbul ISTANBUL', 'istanbul', false, [9]],
    ['ΟΔΟΣ ΟΔΟΣΑ', 'οδος', false, [0, 5]], // Σ has two lower cases
    ['😀 x 😀', '😀', false, [0, 5]],
    ['😀', '\ude00', false, []], // half a character
  ])('%j, %j, exact %s', (text, query, exact, at) => {
    expect(findAll(text, query, exact)).toEqual(at)
  })
})
