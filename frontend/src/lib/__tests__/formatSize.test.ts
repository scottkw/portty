import { describe, it, expect } from 'vitest'
import { formatSize } from '../formatSize'

describe('formatSize', () => {
  it.each([
    [0, '0 bytes'], [1, '1 byte'], [999, '999 bytes'], [1000, '1 KB'], [4_096, '4 KB'], [640_000, '640 KB'],
    [12_400_000, '12.4 MB'], [18_600_000, '18.6 MB'], [1_200_000_000, '1.2 GB'], [2_500_000_000_000, '2500.0 GB'],
  ])('%i is %s', (n, text) => { expect(formatSize(n)).toBe(text) })
  it('never shows a rounded-up thousand of the smaller unit', () => {
    expect(formatSize(999_999)).toBe('1.0 MB')
    expect(formatSize(999_999_999)).toBe('1.0 GB')
  })
})
