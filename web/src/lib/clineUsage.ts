// The words of Cline's row on the Usage page: the range of days read, the
// totals, the model labels and the sentences for an empty history or skipped
// records. Pure so the row and its unit test share one wording.
import { dayLabel } from './time'

export const UNKNOWN_MODEL = 'Unknown model'

export type ClineTotals = { input: number; output: number; cacheWrite: number; cacheRead: number; total: number }
export type ClineDay = ClineTotals & { date: string }
export type ClineModel = ClineTotals & { model: string }
export type ClineUsage = {
  directories: string[]
  tasks: number
  skipped: number
  from?: string
  to?: string
  totals: ClineTotals
  days: ClineDay[]
  models: ClineModel[]
}

const count = (n: number) => n.toLocaleString('en-GB')

export function modelLabel(model: string | undefined): string {
  return model && model.trim() ? model : UNKNOWN_MODEL
}

export function rangeSentence(report: ClineUsage, dateFormat?: string): string {
  if (!report.from || !report.to) return ''
  const first = dayLabel(report.from, 'UTC', dateFormat, true)
  return report.from === report.to ? first : `${first} to ${dayLabel(report.to, 'UTC', dateFormat, true)}`
}

export function totalsLine(report: ClineUsage): string {
  if (!report.totals?.total && !report.tasks) return ''
  const tasks = report.tasks === 1 ? '1 task' : `${count(report.tasks)} tasks`
  return `${count(report.totals.total)} ${report.totals.total === 1 ? 'token' : 'tokens'} across ${tasks}`
}

export function totalsDetail(report: ClineUsage): string {
  const t = report.totals
  return `Input ${count(t.input)} · Output ${count(t.output)} · Cache write ${count(t.cacheWrite)} · Cache read ${count(t.cacheRead)}`
}

export function emptySentence(report: ClineUsage): string {
  return report.directories?.length ? 'No Cline usage found in the history reet read.' : 'No Cline history found on this machine.'
}

export function skippedSentence(skipped: number): string {
  if (skipped <= 0) return ''
  return skipped === 1 ? '1 malformed or incomplete record was skipped.' : `${count(skipped)} malformed or incomplete records were skipped.`
}
