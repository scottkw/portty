import React, { useEffect, useRef, useState } from 'react'
import { ExclamationTriangleIcon } from '@heroicons/react/24/outline'
import { DraftSFTPEdit, SaveSFTPEdit, type SFTPEdit, type SFTPProblem } from '../wailsjs/go/main/App'

const times = new Intl.DateTimeFormat(undefined, { timeStyle: 'short' })

interface RemoteEditorProps {
  /** As Go told it last. */
  edit: SFTPEdit
  /** What the text area starts with; later values change nothing. */
  text: string
  /** The state for the tab, '' for none. */
  onWord: (word: string) => void
  /** Takes the function that puts the newest text on this Mac's disk, and says whether it is there; null when the editor is gone. */
  onKeep: (keep: (() => Promise<boolean>) | null) => void
}

/**
 * Portty 31 (FILE-04): a text file of a server. The text area holds the text by itself, so that typing draws
 * nothing and undo is WebKit's. This only compares it with what the server got last; everything else Go tells.
 */
export function RemoteEditor({ edit, text, onWord, onKeep }: RemoteEditorProps): React.ReactElement {
  const area = useRef<HTMLTextAreaElement>(null)
  const given = useRef(text) // what Go has on the disk
  const onServer = useRef(edit.state === 'open' ? text : null) // null: not a text this page had
  const [dirty, setDirty] = useState(onServer.current === null)
  const compare = () => setDirty(area.current!.value !== onServer.current)

  // Go carries out calls side by side, so an older text could arrive after a newer one: one at a time.
  const line = useRef<Promise<unknown>>(Promise.resolve())
  const [calls, setCalls] = useState(0)
  const give = (call: (id: string, text: string) => Promise<SFTPProblem>): Promise<boolean> => {
    const now = area.current!.value
    setCalls((n) => n + 1)
    const done = line.current.then(() => call(edit.id, now)).then(
      (problem) => { if (!problem.code) given.current = now; return !problem.code },
      (err) => { console.error('[RemoteEditor] an edit was not kept:', err); return false },
    ).finally(() => setCalls((n) => n - 1))
    line.current = done
    return done
  }
  // Go says "open" of the last text it got, and only without a call under way is that the one here.
  useEffect(() => {
    if (edit.state !== 'open' || calls > 0) return
    onServer.current = given.current
    compare()
  }, [edit, calls])

  const word = edit.state === 'waiting' ? 'waiting' : edit.state === 'failed' ? 'not uploaded' : edit.state === 'uploading' ? 'uploading' : dirty ? 'edited' : ''
  useEffect(() => { onWord(word) }, [word])
  useEffect(() => {
    onKeep(async () => {
      while (area.current && area.current.value !== given.current) if (!(await give(DraftSFTPEdit))) return false
      return true
    })
    area.current!.setSelectionRange(0, 0)
    return () => onKeep(null)
  }, [])

  const canSave = word === 'edited' || word === 'not uploaded'
  const saved = word === '' && edit.saved > 0
  const place = `${edit.path} on ${edit.server}`
  return (
    <div className="editor">
      <div className="editor__bar">
        <span className="editor__path" title={place}>{place}</span>
        <span className="editor__state">
          {/* Read out only when the server has it, or hasn't. */}
          <span role="status">{saved ? `Saved on the server at ${times.format(edit.saved)}` : word === 'not uploaded' ? 'Not uploaded' : ''}</span>
          {word === 'waiting' ? 'Waiting for your answer' : word === 'uploading' ? 'Uploading…' : word === 'edited' ? 'Edited' : ''}
        </span>
        <button type="button" className="button button--primary" aria-disabled={canSave ? undefined : true}
          onClick={() => { if (canSave) void give(SaveSFTPEdit) }}>
          Save
        </button>
      </div>
      {word === 'not uploaded' && <Banner text={`Not uploaded: ${edit.reason}. Your edit is kept on this Mac.`} />}
      {edit.unsafe && <Banner text={`Portty can't keep a safety copy on this Mac: ${edit.unsafe}. Save soon.`} />}
      <textarea ref={area} className="editor__text" aria-label={`${edit.name}, ${place}`} defaultValue={text} onInput={compare}
        spellCheck={false} autoCorrect="off" autoCapitalize="off" autoComplete="off" />
    </div>
  )
}

function Banner({ text }: { text: string }): React.ReactElement {
  return (
    <div className="banner banner--warning" role="status">
      <ExclamationTriangleIcon className="banner__icon" aria-hidden="true" />
      <span className="banner__message">{text}</span>
    </div>
  )
}
