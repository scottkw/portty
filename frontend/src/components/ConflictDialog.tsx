// Portty 30 (SFTP-05): what to do about a name that exists (30-UI-SPEC section 6). Nothing is
// replaced without an answer from here, so Replace and Merge are never what Return does.
import React, { useRef, useState } from 'react'
import type { SFTPConflict, SFTPStamp } from '../wailsjs/go/main/App'
import { shownDate } from '../lib/fileList'
import { formatSize } from '../lib/formatSize'
import { useDialogFocus } from '../lib/useDialogFocus'

export type ConflictAction = 'cancel' | 'skip' | 'keep_both' | 'merge' | 'replace'

/** Why the new item can't take the place, and what Keep Both does; for the cases that aren't file on file. */
function explain({ case: kind, keepBoth }: SFTPConflict): string {
  switch (kind) {
    case 'folder': return `Merge puts the new items into the folder that is there. Nothing in it is removed, and Portty asks before it replaces a file. Keep Both saves the new folder as “${keepBoth}”.`
    case 'file_on_folder': return `A folder has this name, so a file can't replace it. Keep Both saves the file as “${keepBoth}”.`
    case 'folder_on_file': return `A file has this name, so a folder can't replace it. Keep Both saves the folder as “${keepBoth}”.`
    case 'link': return `A link has this name, and Portty can't replace it. Keep Both saves the new one as “${keepBoth}”.`
  }
  return `Something other than a file or folder has this name, so Portty can't replace it. Keep Both saves the new one as “${keepBoth}”.`
}

const facts = (s: SFTPStamp) => `${formatSize(s.size)}, modified ${shownDate(s.time)}`

interface ConflictDialogProps {
  /** Give the dialog a key that changes with it. */
  conflict: SFTPConflict
  /** cancel ends everything that was started together. all: later questions of the same kind in it get the same answer. */
  onAnswer: (action: ConflictAction, all: boolean) => void
}

export function ConflictDialog({ conflict: c, onAnswer }: ConflictDialogProps): React.ReactElement {
  const dialogRef = useRef<HTMLDivElement>(null)
  const [all, setAll] = useState(false)
  useDialogFocus(dialogRef, { onCancel: () => onAnswer('cancel', all), initialFocus: 'primary' })
  const file = c.case === 'file'
  // The next question can come at the same place at once: a double-click answers only the first.
  const answer = (action: ConflictAction) => (e: React.MouseEvent) => { if (e.detail < 2) onAnswer(action, all) }

  return (
    <div className="dialog-scrim">
      <div
        ref={dialogRef}
        className="dialog sftp-question"
        role="dialog"
        aria-modal="true"
        aria-labelledby="sftp-conflict-title"
        aria-describedby="sftp-conflict-body"
        // A Return still held from a list or from the question before answers nothing.
        onKeyDown={(e) => { if (e.repeat && (e.key === 'Enter' || e.key === ' ')) e.preventDefault() }}
      >
        <h2 className="dialog__title" id="sftp-conflict-title">{`“${c.name}” already exists in “${c.folder}”`}</h2>
        <div className="dialog__body" id="sftp-conflict-body">
          {file ? (
            <>
              <p className="dialog__secondary">There now: {facts(c.now)}<br />New: {facts(c.then)}</p>
              <p>{`Keep Both saves the new one as “${c.keepBoth}”.`}</p>
              {c.sameName && <p>{`This disk treats “${c.new}” and “${c.name}” as the same name.`}</p>}
              {c.link === 'mac' && <p>It's a link. Replace puts the new file in its place; the file it points to isn't changed.</p>}
              {c.link && c.link !== 'mac' && <p>{`It's a link to “${c.link}”. Replace changes that file and keeps the link.`}</p>}
              {c.owner && <p>It belongs to another user on the server. The new file will belong to you.</p>}
              {c.gap && <p>{`This server can't swap a file in one step. While it's replaced, “${c.name}” is missing for a moment. If the connection breaks right then, the new file is still there as “${c.gap}”.`}</p>}
            </>
          ) : <p>{explain(c)}</p>}
        </div>
        {c.all && (
          <label className="settings-check">
            <input type="checkbox" checked={all} onChange={(e) => setAll(e.target.checked)} />
            Apply to all
          </label>
        )}
        <div className="dialog__buttons">
          <button type="button" className="button button--secondary" onClick={answer('cancel')}>Cancel</button>
          <button type="button" className="button button--primary" data-dialog-primary="" onClick={answer('skip')}>Skip</button>
          <button type="button" className="button button--secondary" onClick={answer('keep_both')}>Keep Both</button>
          {c.case === 'folder' && <button type="button" className="button button--secondary" onClick={answer('merge')}>Merge</button>}
          {file && <button type="button" className="button button--secondary" onClick={answer('replace')}>{c.gap ? 'Replace Anyway' : 'Replace'}</button>}
        </div>
      </div>
    </div>
  )
}
