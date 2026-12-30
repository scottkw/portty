/** Where the cursor is, or what is selected. */
export type Range = [start: number, end: number]
/** What a step back or forth does: text in place of from to to, and then this is selected. */
export interface Change { from: number; to: number; text: string; select: Range }

/** Portty 31: placeholder for the failing tests. */
export class TextHistory {
  record(_before: string, _after: string, _was: Range, _now: Range, _typing = false): void {}
  undo(): Change | null { return null }
  redo(): Change | null { return null }
}
