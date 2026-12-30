import React from 'react'
import type { SFTPEditQuestion } from '../wailsjs/go/main/App'

export interface EditAsk { title: string; body: React.ReactNode; buttons: { label: string; action: string }[] }
export const changedOnServer = (_name: string, _q: SFTPEditQuestion): EditAsk => ({ title: '', body: null, buttons: [] })
export const answerProblem = (_problem: { code: string; reason: string }): string => ''
export function EditQuestionDialog(_: { ask: EditAsk; problem: string; busy: boolean; onAnswer: (action: string) => void }): React.ReactElement | null { return null }
