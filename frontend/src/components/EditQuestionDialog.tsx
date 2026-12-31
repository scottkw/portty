// Portty 31: the questions before anything is overwritten (31-UI-SPEC section 6), and the one before a file is opened
// that has an edit (section 8). The first button is Cancel: it has the keyboard and the primary look, so Return never
// costs anybody a version.
import React, { useRef } from 'react'
import type { SFTPEdit, SFTPEditQuestion, SFTPProblem } from '../wailsjs/go/main/App'
import { shownDate } from '../lib/fileList'
import { formatSize } from '../lib/formatSize'
import { useDialogFocus } from '../lib/useDialogFocus'

export interface EditAsk {
  title: string
  body: React.ReactNode
  /** Cancel, with the action cancel, comes first. look: another one than its action would give it. */
  buttons: { label: string; action: string; look?: 'primary' | 'secondary' | 'destructive' }[]
  /** The action of the primary button when it isn't Cancel: one that changes nothing. */
  primary?: string
}

const WHY: Record<string, string> = {
  too_large: "it's too large",
  text_too_large: "it's too large",
  not_viewable: "it isn't text",
  not_utf8: "it isn't UTF-8 text",
  mixed_lines: 'it mixes line endings',
  long_line: 'it has a very long line',
}

const CAUSE: Record<string, (folder: string) => string> = {
  owner: () => 'The file belongs to another user or group, and a new file would belong to you.',
  folder: (folder) => `You can't add files to “${folder}”, so Portty can't put a new file in place.`,
  no_swap: () => "This server can't swap a file in one step.",
}

/** What an upload can't decide by itself. */
export function uploadAsk(name: string, q: SFTPEditQuestion): EditAsk {
  if (q.kind === 'gone') return {
    title: `“${name}” is no longer on the server`,
    body: <p>It was deleted, renamed or moved after you opened it. Your edit is safe on this Mac.</p>,
    buttons: [{ label: 'Cancel', action: 'cancel' }, { label: 'Create It Again', action: 'create' }],
  }
  if (q.kind === 'into') return {
    title: `Write into “${name}”?`,
    body: (
      <>
        <p>{CAUSE[q.cause](q.folder)}</p>
        <p>Portty can write into the existing file instead. If the connection drops while it writes, the file on the server stays cut short until you save again. Your edit stays on this Mac.</p>
        <p>Portty asks this once, until you close the file.</p>
      </>
    ),
    buttons: [{ label: 'Cancel', action: 'cancel' }, { label: 'Write into File', action: 'into' }],
  }
  return {
    title: `“${name}” changed on the server`,
    body: (
      <>
        <p>It was changed there after you opened it. Your edit is safe on this Mac.</p>
        <p className="dialog__secondary">
          On the server: {formatSize(q.server.size)}, modified {shownDate(q.server.time)}<br />
          Yours: {formatSize(q.mine.size)}, edited {shownDate(q.mine.time)}
        </p>
        <p>{q.why ? `Portty can't open the server's version here: ${WHY[q.why]}. Download it to look at it.`
          : "Get Server's Version opens what is there now and puts yours in your Downloads folder."}</p>
      </>
    ),
    buttons: [
      { label: 'Cancel', action: 'cancel' },
      ...(q.why ? [] : [{ label: "Get Server's Version", action: 'server' }]),
      { label: 'Overwrite', action: 'overwrite' },
    ],
  }
}

/** What becomes of an edit whose tab closes. word is the editor's: edited, uploading, waiting or not uploaded; unsafe says why its newest text isn't on this Mac's disk, '' when it is. */
export function closeAsk(name: string, server: string, { word, up, cut, unsafe }: { word: string; up: boolean; cut: boolean; unsafe: string }): EditAsk {
  const [uploading, savable] = [!unsafe && word === 'uploading', word === 'edited' && up]
  const text = unsafe ? `Your newest changes can't be kept on this Mac: ${unsafe}. They are lost if you go on.`
    : uploading ? "The upload isn't finished. It goes on if you close the tab, and Portty keeps your changes on this Mac until it's done."
    : savable ? `Save uploads them to ${server}. If you don't save, they are deleted.`
    : `${word === 'waiting' ? 'Portty needs an answer before it can upload them.' : "They aren't uploaded yet."} Portty can keep them on this Mac so you can upload them later. If you don't save, they are deleted.`
  return {
    title: `Save your changes to “${name}”?`,
    body: <p>{text}{cut && ' The file on the server may be cut short.'}</p>,
    buttons: [
      { label: 'Cancel', action: 'cancel' },
      ...(uploading ? [] : [{ label: "Don't Save", action: 'discard' }]),
      ...(unsafe ? [] : [savable ? { label: 'Save', action: 'save' } : { label: 'Keep for Later', action: 'keep' }]),
    ],
  }
}

/** What to do about the edits that a file has on this Mac before it is opened. There is one at least. */
export function openAsk(name: string, kept: SFTPEdit[]): EditAsk {
  const [{ edited, unreadable }] = kept
  const one = kept.length === 1 && !unreadable
  const text = one ? `It was kept on this Mac on ${shownDate(edited / 1000)}. Open it to go on where you stopped. To start from the server's version, discard the edit first.`
    : kept.length > 1 ? `There are ${kept.length.toLocaleString()} edits. Upload or discard them until one is left.`
    : `Portty can't read the copy kept on this Mac: ${unreadable}.`
  return {
    title: `“${name}” has an edit that isn't on the server`,
    body: <p>{text}</p>,
    buttons: [{ label: 'Cancel', action: 'cancel' }, one ? { label: 'Open My Edit', action: 'open' } : { label: 'Show…', action: 'show' }],
    primary: one ? 'open' : undefined,
  }
}

/** Why the last answer changed nothing, '' when there is nothing to say. */
export function answerProblem({ code, reason }: Pick<SFTPProblem, 'code' | 'reason'>): string {
  if (code === 'server') return `Couldn't get the server's version: ${reason}. Your version is unchanged.`
  if (code === 'downloads') return `Couldn't put your version in Downloads: ${reason}. Nothing was changed.`
  return ''
}

interface EditQuestionDialogProps {
  /** Give the dialog a key that changes with the question. */
  ask: EditAsk
  problem: string
  /** An answer is on its way: only Cancel still counts. */
  busy: boolean
  onAnswer: (action: string) => void
}

export function EditQuestionDialog({ ask, problem, busy, onAnswer }: EditQuestionDialogProps): React.ReactElement {
  const dialogRef = useRef<HTMLDivElement>(null)
  useDialogFocus(dialogRef, { onCancel: () => onAnswer('cancel'), initialFocus: 'primary' })
  return (
    <div className="dialog-scrim">
      <div
        ref={dialogRef}
        className="dialog sftp-question"
        role="dialog"
        aria-modal="true"
        aria-labelledby="edit-question-title"
        aria-describedby="edit-question-body"
        // A Return still held from the text answers nothing.
        onKeyDown={(e) => { if (e.repeat && (e.key === 'Enter' || e.key === ' ')) e.preventDefault() }}
      >
        <h2 className="dialog__title" id="edit-question-title">{ask.title}</h2>
        <div className="dialog__body" id="edit-question-body">
          {ask.body}
          {problem && <p className="dialog__error" role="alert">{problem}</p>}
        </div>
        <div className="dialog__buttons">
          {ask.buttons.map(({ label, action, look }) => {
            const off = busy && action !== 'cancel'
            const primary = action === (ask.primary ?? 'cancel')
            return (
              <button key={action} type="button" className={`button button--${look ?? (primary ? 'primary' : 'secondary')}`}
                data-dialog-primary={primary ? '' : undefined} aria-disabled={off || undefined}
                // The second click of a double-click was meant for what was there before.
                onClick={(e) => { if (e.detail < 2 && !off) onAnswer(action) }}>
                {label}
              </button>
            )
          })}
        </div>
      </div>
    </div>
  )
}
