// Portty 30-06 (SFTP-03, SFTP-06): what a drag over a place means. One test for each row of the
// two tables in 30-UI-SPEC section 4.

import { describe, it, expect } from 'vitest'
import type { SFTPFolder, SFTPItem } from '../../wailsjs/go/main/App'
import { dropMeaning, type Side } from '../paneDrag'

const item = (id: number, name: string, kind = 'file'): SFTPItem => ({ id, name, kind, exact: true, size: 1, time: 1, mode: 0o644 })
const FILE = item(1, 'a.txt')
const DIR = item(2, 'photos', 'folder')
const LINK = item(3, 'current', 'link')
const PIPE = item(4, 'pipe', 'other')
const TARGET = item(5, 'old', 'folder')
const folder = (id: number, name: string, up = 'home'): SFTPFolder =>
  ({ id, path: `~/${name}`, name, up, items: [FILE, DIR, LINK, PIPE, TARGET], more: false, unusable: 0, select: 0, missing: '' })
const SHOWN: Record<Side, SFTPFolder> = { mac: folder(10, 'Sites'), server: folder(20, 'www') }

describe.each([
  { from: 'mac', other: 'server', action: 'upload', word: 'Upload' },
  { from: 'server', other: 'mac', action: 'download', word: 'Download' },
] as const)('a drag that starts in the pane $from', ({ from, other, action, word }) => {
  const there = SHOWN[other], here = SHOWN[from]

  it('copies into the folder shown, over the other pane', () => {
    const want = { action, pane: other, ring: 'list', words: `${word} to “${there.name}”`, to: { folder: there.id, item: 0 } }
    expect(dropMeaning(from, [FILE], { pane: other, folder: there }, true)).toEqual(want)
    expect(dropMeaning(from, [FILE, LINK], { pane: other, folder: there }, true)).toEqual(want)
    // What isn't a folder takes nothing: the folder it is in does. So does the other pane's Up button.
    for (const over of [{ item: FILE }, { item: LINK }, { item: PIPE }, { up: true }]) {
      expect(dropMeaning(from, [DIR], { pane: other, folder: there, ...over }, true)).toEqual(want)
    }
  })

  it('copies into a folder of the other pane', () => {
    expect(dropMeaning(from, [DIR], { pane: other, folder: there, item: TARGET }, true))
      .toEqual({ action, pane: other, ring: 'row', words: `${word} to “old”`, to: { folder: there.id, item: 5 } })
  })

  it('moves into a folder of the same pane', () => {
    for (const items of [[FILE], [DIR, LINK], [PIPE]]) {
      expect(dropMeaning(from, items, { pane: from, folder: here, item: TARGET }, true))
        .toEqual({ action: 'move', pane: from, ring: 'row', words: 'Move to “old”', to: { folder: here.id, item: 5 } })
    }
  })

  it('moves to the enclosing folder, over the same pane’s Up button', () => {
    expect(dropMeaning(from, [LINK], { pane: from, folder: here, up: true }, true))
      .toEqual({ action: 'move', pane: from, ring: 'up', words: 'Move to “home”', to: { folder: here.id, item: 0, up: true } })
    expect(dropMeaning(from, [FILE], { pane: from, folder: folder(11, '', ''), up: true }, true)).toBeNull()
  })

  it('means nothing anywhere else', () => {
    expect(dropMeaning(from, [FILE], null, true)).toBeNull()
    expect(dropMeaning(from, [FILE], { pane: from, folder: here }, true)).toBeNull()
    for (const over of [FILE, LINK, PIPE]) expect(dropMeaning(from, [DIR], { pane: from, folder: here, item: over }, true)).toBeNull()
    // A dragged folder itself, alone and as one of several.
    expect(dropMeaning(from, [DIR], { pane: from, folder: here, item: DIR }, true)).toBeNull()
    expect(dropMeaning(from, [FILE, DIR], { pane: from, folder: here, item: DIR }, true)).toBeNull()
  })

  it('means nothing in the other pane for what is never copied', () => {
    expect(dropMeaning(from, [LINK], { pane: other, folder: there }, true)).toBeNull()
    expect(dropMeaning(from, [LINK, PIPE], { pane: other, folder: there, item: TARGET }, true)).toBeNull()
  })
})

it('copies nothing, and moves nothing on the server, while that isn’t connected', () => {
  const [mac, server] = [{ pane: 'mac', folder: SHOWN.mac }, { pane: 'server', folder: SHOWN.server }] as const
  expect(dropMeaning('mac', [FILE], server, false)).toBeNull()
  expect(dropMeaning('server', [FILE], mac, false)).toBeNull()
  expect(dropMeaning('finder', [], server, false)).toBeNull()
  expect(dropMeaning('server', [FILE], { ...server, item: TARGET }, false)).toBeNull()
  expect(dropMeaning('mac', [FILE], { ...mac, item: TARGET }, false)?.action).toBe('move')
})

it('uploads what comes from Finder, to the server’s pane only', () => {
  const server = { pane: 'server', folder: SHOWN.server } as const
  expect(dropMeaning('finder', [], server, true)).toEqual({ action: 'upload', pane: 'server', ring: 'list', words: 'Upload to “www”', to: { folder: 20, item: 0 } })
  expect(dropMeaning('finder', [], { ...server, item: TARGET }, true)).toEqual({ action: 'upload', pane: 'server', ring: 'row', words: 'Upload to “old”', to: { folder: 20, item: 5 } })
  expect(dropMeaning('finder', [], { ...server, item: FILE }, true)?.ring).toBe('list')
  expect(dropMeaning('finder', [], { pane: 'mac', folder: SHOWN.mac }, true)).toBeNull()
  expect(dropMeaning('finder', [], { pane: 'mac', folder: SHOWN.mac, item: TARGET }, true)).toBeNull()
  expect(dropMeaning('finder', [], { pane: 'mac', folder: SHOWN.mac, up: true }, true)).toBeNull()
  expect(dropMeaning('finder', [], null, true)).toBeNull()
})
