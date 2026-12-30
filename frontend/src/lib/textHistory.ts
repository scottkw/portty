/** Where the cursor is, or what is selected. */
export type Range = [start: number, end: number]
/** What a step back or forth does: text in place of from to to, and then this is selected. */
export interface Change { from: number; to: number; text: string; select: Range }

/** in took the place of out. was and now are the selections before and after. */
interface Step { at: number; out: string; in: string; was: Range; now: Range; typing: boolean }

const LIMIT = 20_000_000 // characters in all steps together
const PAUSE = 1000

/** A copy: what is cut out of a text keeps all of that text in memory otherwise. */
const own = (piece: string): string => JSON.parse(JSON.stringify(piece))

const isLow = (code: number) => code >= 0xdc00 && code < 0xe000
const isHigh = (code: number) => code >= 0xd800 && code < 0xdc00

/**
 * Portty 31 (FILE-04): undo and redo of one text area. macOS keeps one list for the whole window, so its ⌘Z would
 * change the text of a hidden editor (31-RESULTS.md, fact undo). This only remembers; the editor writes.
 */
export class TextHistory {
  private back: Step[] = []
  private forward: Step[] = []
  private size = 0
  private last = 0

  /** The text went from before to after, and the selection from was to now. typing: it can be one step with what was typed just before. */
  record(before: string, after: string, was: Range, now: Range, typing = false): void {
    if (before === after) return
    // Not past the cursor: among equal letters it alone tells which one is new.
    let at = 0
    const most = Math.min(before.length, after.length, was[0], now[0])
    while (at < most && before.charCodeAt(at) === after.charCodeAt(at)) at++
    if (at > 0 && isHigh(before.charCodeAt(at - 1))) at--
    let same = 0
    const rest = Math.min(before.length, after.length) - at
    while (same < rest && before.charCodeAt(before.length - 1 - same) === after.charCodeAt(after.length - 1 - same)) same++
    if (same > 0 && isLow(before.charCodeAt(before.length - same))) same--
    const step: Step = { at, out: own(before.slice(at, before.length - same)), in: own(after.slice(at, after.length - same)), was, now, typing }

    for (const s of this.forward) this.size -= s.out.length + s.in.length
    this.forward = []
    this.size += step.out.length + step.in.length
    if (!this.join(step)) this.back.push(step)
    this.last = Date.now()
    while (this.size > LIMIT) {
      const oldest = this.back.shift()!
      this.size -= oldest.out.length + oldest.in.length
    }
  }

  /** Makes s a part of the step before it, if both were typed in one go. */
  private join(s: Step): boolean {
    const top = this.back[this.back.length - 1]
    if (!top?.typing || !s.typing || Date.now() - this.last >= PAUSE || top.now[0] !== s.was[0] || top.now[1] !== s.was[1]) return false
    if (top.in && !s.out && s.at === top.at + top.in.length && !(top.in + s.in).includes('\n')) top.in += s.in
    else if (!top.in && !s.in && s.at + s.out.length === top.at) [top.at, top.out] = [s.at, s.out + top.out] // ⌫
    else if (!top.in && !s.in && s.at === top.at) top.out += s.out // the other way
    else return false
    top.now = s.now
    return true
  }

  undo(): Change | null {
    const s = this.back.pop()
    if (!s) return null
    this.forward.push(s)
    this.last = 0
    return { from: s.at, to: s.at + s.in.length, text: s.out, select: s.was }
  }

  redo(): Change | null {
    const s = this.forward.pop()
    if (!s) return null
    this.back.push(s)
    this.last = 0
    return { from: s.at, to: s.at + s.out.length, text: s.in, select: s.now }
  }
}
