// v2.0 desktop-browser zoom: a pinch (ctrl+wheel) zooms around the pointer and never reaches the Mac; while zoomed a
// scroll pans in View Only and Option+scroll pans in Control, where a plain scroll still goes to the Mac; Cmd+ / Cmd- /
// Cmd+0 zoom only in View Only; clicks land on the right spot at any zoom and pan. The client is mocked with emitters.

import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import type { DesktopEvents } from '../../lib/desktopClient'
import { DesktopView, PAN_HINT, type DesktopViewProps } from '../DesktopView'

type Listener = (v: never) => void
interface MockClient {
  sendInput: ReturnType<typeof vi.fn>
  emit: <K extends keyof DesktopEvents>(ev: K, v: DesktopEvents[K]) => void
}

const h = vi.hoisted(() => ({ clients: [] as unknown[] }))

vi.mock('../../lib/desktopClient', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../../lib/desktopClient')>()),
  createDesktopClient: vi.fn(() => {
    const ls = new Map<string, Set<Listener>>()
    const client = {
      start: vi.fn(),
      stop: vi.fn(),
      wake: vi.fn(),
      send: vi.fn(),
      sendInput: vi.fn(() => true),
      currentEpoch: vi.fn(() => 1),
      requestSurfaces: vi.fn(() => Promise.resolve({ displays: [], windows: [] })),
      selectSurface: vi.fn(),
      copyFromMac: vi.fn(() => Promise.resolve({ outcome: 'failed' })),
      pasteToMac: vi.fn(() => Promise.resolve({ outcome: 'ok' })),
      on: (ev: string, cb: Listener) => {
        if (!ls.has(ev)) ls.set(ev, new Set())
        ls.get(ev)!.add(cb)
        return () => ls.get(ev)!.delete(cb)
      },
      emit: (ev: string, v: unknown) => {
        for (const cb of [...(ls.get(ev) ?? [])]) (cb as (x: unknown) => void)(v)
      },
    }
    h.clients.push(client)
    return client
  }),
}))

let container: HTMLDivElement
let root: Root

const client = () => h.clients[h.clients.length - 1] as MockClient
const video = () => container.querySelector('video') as HTMLVideoElement
const stage = () => container.querySelector('.desktop-stage') as HTMLElement
const input = () => container.querySelector('textarea') as HTMLTextAreaElement
const readout = () => container.querySelector('.desktop-bar__zoom')?.textContent
const barBtn = (label: string) => container.querySelector(`button[aria-label="${label}"]`) as HTMLButtonElement
const sent = (t: string) => client().sendInput.mock.calls.map((c) => c[0] as { t: string }).filter((m) => m.t === t)

// Stage and video 1000x500, picture 1600x1000: the letterbox rect is x 100, y 0, 800x500 (Fit), so Actual Size is 2x.
async function streaming(props: DesktopViewProps = {}, View: typeof DesktopView = DesktopView) {
  act(() => root.render(<View {...props} />))
  for (const [a, b] of [['clientWidth', 1000], ['clientHeight', 500], ['videoWidth', 1600], ['videoHeight', 1000]] as const) {
    Object.defineProperty(video(), a, { configurable: true, value: b })
  }
  for (const [a, b] of [['clientWidth', 1000], ['clientHeight', 500]] as const) {
    Object.defineProperty(stage(), a, { configurable: true, value: b })
  }
  act(() => client().emit('rights', { control: true, clipboard: false, surface: true }))
  act(() => client().emit('status', { kind: 'streaming' }))
  act(() => client().emit('track', {} as MediaStream))
  await act(async () => {
    video().dispatchEvent(new Event('playing'))
  })
}

function wheel(init: WheelEventInit): WheelEvent {
  const e = new WheelEvent('wheel', { clientX: 500, clientY: 250, bubbles: true, cancelable: true, ...init })
  act(() => {
    video().dispatchEvent(e)
  })
  return e
}
function cmdKey(target: EventTarget, key: string, code: string): KeyboardEvent {
  const e = new KeyboardEvent('keydown', { key, code, metaKey: true, bubbles: true, cancelable: true })
  act(() => {
    target.dispatchEvent(e)
  })
  return e
}
function pointer(type: string, x: number, y: number) {
  act(() => {
    stage().dispatchEvent(new PointerEvent(type, { clientX: x, clientY: y, bubbles: true, cancelable: true, button: 0, pointerId: 7 }))
  })
}
function click(x: number, y: number) {
  act(() => {
    stage().dispatchEvent(new PointerEvent('pointerdown', { clientX: x, clientY: y, bubbles: true, button: 0, pointerId: 1 }))
  })
}

beforeEach(() => {
  ;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
  vi.useFakeTimers()
  h.clients.length = 0
  window.localStorage.clear()
  vi.spyOn(HTMLMediaElement.prototype, 'play').mockResolvedValue(undefined)
  container = document.createElement('div')
  document.body.appendChild(container)
  root = createRoot(container)
})

afterEach(() => {
  act(() => root.unmount())
  container.remove()
  vi.useRealTimers()
  vi.restoreAllMocks()
})

describe('desktop-browser zoom', () => {
  it('a pinch (ctrl+wheel) zooms around the pointer and never reaches the Mac', async () => {
    await streaming()
    const e = wheel({ ctrlKey: true, deltaY: -100 * Math.log(2) })
    expect(e.defaultPrevented).toBe(true)
    expect(video().style.transform).toBe('translate(-500px, -250px) scale(2)')
    expect(readout()).toBe('200%')
    expect(sent('wheel')).toHaveLength(0)
  })

  it('in Control a plain scroll still scrolls the Mac while zoomed; Option+scroll pans instead', async () => {
    await streaming()
    wheel({ ctrlKey: true, deltaY: -100 * Math.log(2) })
    wheel({ deltaY: 40 })
    expect(sent('wheel')).toHaveLength(1)
    expect(video().style.transform).toBe('translate(-500px, -250px) scale(2)')
    const pan = wheel({ altKey: true, deltaX: 100, deltaY: 50 })
    expect(pan.defaultPrevented).toBe(true)
    expect(sent('wheel')).toHaveLength(1)
    expect(video().style.transform).toBe('translate(-600px, -300px) scale(2)')
  })

  it('in View Only a scroll pans while zoomed, clamped so the picture never leaves the stage', async () => {
    await streaming({ controlMode: 'view' })
    wheel({ ctrlKey: true, deltaY: -100 * Math.log(2) })
    wheel({ deltaX: -10000, deltaY: 10000 })
    expect(video().style.transform).toBe('translate(0px, -500px) scale(2)')
    expect(sent('wheel')).toHaveLength(0)
  })

  it('an unzoomed scroll in Control is unchanged: it goes to the Mac and the picture does not move', async () => {
    await streaming()
    wheel({ altKey: true, deltaY: 40 })
    expect(sent('wheel')).toHaveLength(1)
    expect(video().style.transform).toBe('')
  })

  it('Cmd+= in Control (keyboard captured) is forwarded to the Mac, not zoomed', async () => {
    await streaming()
    click(500, 250)
    const e = cmdKey(input(), '=', 'Equal')
    expect(sent('key').some((m) => (m as unknown as { code: string }).code === 'Equal')).toBe(true)
    expect(e.defaultPrevented).toBe(true) // by the forwarder
    expect(video().style.transform).toBe('')
  })

  it('Cmd+= / Cmd+- / Cmd+0 zoom in View Only', async () => {
    await streaming({ controlMode: 'view' })
    expect(cmdKey(document.body, '=', 'Equal').defaultPrevented).toBe(true)
    expect(readout()).toBe('125%')
    cmdKey(document.body, '=', 'Equal')
    cmdKey(document.body, '-', 'Minus')
    expect(readout()).toBe('125%')
    cmdKey(document.body, '0', 'Digit0')
    expect(readout()).toBe('100%')
    expect(video().style.transform).toBe('')
    expect(sent('key')).toHaveLength(0)
  })

  it('Cmd+= with focus outside the view (a terminal beside a hidden Desktop tab) is left alone', async () => {
    await streaming({ controlMode: 'view' })
    const outside = document.createElement('input')
    document.body.appendChild(outside)
    outside.focus()
    expect(cmdKey(outside, '=', 'Equal').defaultPrevented).toBe(false)
    expect(readout()).toBe('100%')
    outside.remove()
  })

  it('Actual Size, Zoom In, Zoom Out and Fit on the bar', async () => {
    await streaming()
    act(() => barBtn('Actual Size').click())
    expect(readout()).toBe('200%')
    act(() => barBtn('Zoom In').click())
    expect(readout()).toBe('250%')
    act(() => barBtn('Zoom Out').click())
    expect(readout()).toBe('200%')
    act(() => barBtn('Fit').click())
    expect(readout()).toBe('100%')
    expect(barBtn('Fit').getAttribute('aria-disabled')).toBe('true')
  })

  it('a click lands on the remote spot under the pointer at Actual Size after a pan', async () => {
    await streaming()
    act(() => barBtn('Actual Size').click()) // tx -500, ty -250
    wheel({ altKey: true, deltaX: 100 }) // tx -600
    click(500, 250)
    const [btn] = sent('btn') as unknown as { x: number; y: number }[]
    // Zoomed rect: x = -600 + 2*100 = -400, width 1600; y = -250, height 1000.
    expect(btn.x).toBeCloseTo(900 / 1600)
    expect(btn.y).toBeCloseTo(0.5)
  })

  it('returns to Fit when the shared surface switches', async () => {
    await streaming()
    act(() => client().emit('surface', { e: 1, kind: 'display', id: 1, name: 'Main Display', w: 1470, h: 956, reason: '' }))
    act(() => barBtn('Actual Size').click())
    act(() => client().emit('surface', { e: 2, kind: 'display', id: 2, name: 'Display 2', w: 3440, h: 1440, reason: '' }))
    expect(readout()).toBe('100%')
    expect(video().style.transform).toBe('')
  })

  it('keeps the zoom and pan when the stream resolution changes (the quality ladder)', async () => {
    await streaming()
    act(() => barBtn('Actual Size').click())
    for (const [a, b] of [['videoWidth', 1280], ['videoHeight', 800]] as const) {
      Object.defineProperty(video(), a, { configurable: true, value: b })
    }
    act(() => {
      video().dispatchEvent(new Event('resize'))
      client().emit('size', { w: 1280, h: 800 })
    })
    expect(readout()).toBe('200%')
    expect(video().style.transform).toBe('translate(-500px, -250px) scale(2)')
  })

  it('keeps the zoom on a window resize, the pan rescaled with the stage and re-clamped', async () => {
    await streaming()
    act(() => barBtn('Actual Size').click()) // tx -500, ty -250 on a 1000x500 stage
    for (const el of [stage(), video()]) {
      for (const [a, b] of [['clientWidth', 500], ['clientHeight', 250]] as const) {
        Object.defineProperty(el, a, { configurable: true, value: b })
      }
    }
    act(() => {
      window.dispatchEvent(new Event('resize'))
    })
    expect(readout()).toBe('200%')
    expect(video().style.transform).toBe('translate(-250px, -125px) scale(2)')
  })

  it('in View Only a drag pans while zoomed; in Control a drag goes to the Mac and does not pan', async () => {
    await streaming({ controlMode: 'view' })
    pointer('pointermove', 600, 300) // no drag before zoom
    act(() => barBtn('Actual Size').click()) // tx -500, ty -250
    expect(stage().classList.contains('desktop-stage--pan')).toBe(true)
    pointer('pointerdown', 500, 250)
    pointer('pointermove', 600, 300)
    expect(video().style.transform).toBe('translate(-400px, -200px) scale(2)')
    pointer('pointerup', 600, 300)
    pointer('pointermove', 900, 500) // released: no more pan
    expect(video().style.transform).toBe('translate(-400px, -200px) scale(2)')
    expect(sent('btn')).toHaveLength(0)

    act(() => root.unmount())
    root = createRoot(container)
    await streaming()
    act(() => barBtn('Actual Size').click())
    expect(stage().classList.contains('desktop-stage--pan')).toBe(false)
    pointer('pointerdown', 500, 250)
    pointer('pointermove', 600, 300)
    expect(video().style.transform).toBe('translate(-500px, -250px) scale(2)')
    expect((sent('btn')[0] as unknown as { d: boolean }).d).toBe(true) // the press reached the Mac
  })

  describe('edge auto-pan in Control', () => {
    // Picture 2000x1000 fills the 1000x500 stage, so Actual Size is 2x (tx -500, ty -250) and the pan clamps at tx -1000.
    async function zoomedFull(props: DesktopViewProps = {}) {
      await streaming(props)
      for (const [a, b] of [['videoWidth', 2000], ['videoHeight', 1000]] as const) {
        Object.defineProperty(video(), a, { configurable: true, value: b })
      }
      act(() => barBtn('Actual Size').click())
      expect(video().style.transform).toBe('translate(-500px, -250px) scale(2)')
    }
    const move = (x: number, y: number, buttons = 0) =>
      act(() => {
        stage().dispatchEvent(new PointerEvent('pointermove', { clientX: x, clientY: y, buttons, bubbles: true, pointerId: 1 }))
      })
    const frames = (ms: number) =>
      act(() => {
        vi.advanceTimersByTime(ms)
      })
    const txOf = () => Number(/translate\((-?[\d.]+)px/.exec(video().style.transform)?.[1])

    it('a pointer in the right band pans right, faster at the edge, and clamps', async () => {
      await zoomedFull()
      move(995, 250)
      frames(17)
      expect(txOf()).toBeLessThan(-500)
      expect(txOf()).toBeGreaterThan(-520) // 5 px in: slower than 1200 px/s
      frames(2000)
      expect(video().style.transform).toBe('translate(-1000px, -250px) scale(2)')
    })

    it('the move sent to the Mac stays on the spot under the pointer after a pan', async () => {
      await zoomedFull()
      move(995, 250)
      frames(2000)
      const moves = sent('move') as unknown as { x: number; y: number }[]
      const last = moves[moves.length - 1]
      // Zoomed rect at tx -1000: x -1000, width 2000; y -250, height 1000.
      expect(last.x).toBeCloseTo(1995 / 2000)
      expect(last.y).toBeCloseTo(0.5)
    })

    it('stops when the pointer leaves the stage or a button is down', async () => {
      await zoomedFull()
      move(1000, 250)
      frames(17)
      const after = txOf()
      act(() => {
        stage().dispatchEvent(new PointerEvent('pointerleave', { bubbles: false }))
      })
      frames(500)
      expect(txOf()).toBe(after)

      move(1000, 250, 1) // a remote drag in progress
      frames(500)
      expect(txOf()).toBe(after)

      move(1000, 250)
      act(() => {
        stage().dispatchEvent(new PointerEvent('pointerdown', { clientX: 1000, clientY: 250, button: 0, buttons: 1, bubbles: true, pointerId: 1 }))
      })
      frames(500)
      expect(txOf()).toBe(after)
    })

    it('does nothing at Fit or in View Only', async () => {
      await streaming()
      move(1000, 250)
      frames(500)
      expect(video().style.transform).toBe('')

      act(() => root.unmount())
      root = createRoot(container)
      await zoomedFull({ controlMode: 'view' })
      move(1000, 250)
      frames(500)
      expect(video().style.transform).toBe('translate(-500px, -250px) scale(2)')
    })
  })

  it('the first zoom above Fit in a page load shows the pan hint, once', async () => {
    vi.resetModules() // a fresh page load: the once-per-load flag lives in the module
    const fresh = await import('../DesktopView')
    await streaming({ controlMode: 'view' }, fresh.DesktopView)
    const notice = () => container.querySelector('.desktop-chip--notice')?.textContent
    expect(notice()).toBeUndefined()
    act(() => barBtn('Zoom In').click())
    expect(notice()).toBe(PAN_HINT)
    act(() => {
      vi.advanceTimersByTime(6000)
    })
    expect(notice()).toBeUndefined()
    act(() => barBtn('Fit').click())
    act(() => barBtn('Zoom In').click())
    expect(notice()).toBeUndefined()
  })
})
