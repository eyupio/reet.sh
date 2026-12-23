// The words of Cline's row on the Usage page: the range of days read, the
// totals, the model labels and the sentences for an empty history or skipped
// records. Pure so the row and its unit test share one wording.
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

/** A YYYY-MM-DD day as "27 Nov 2026". OpenCode's row uses it too. */
export function dayLabel(date: string): string {
  const [year, month, day] = date.split('-').map(Number)
  if (!year || !month || !day) return date
  return new Date(Date.UTC(year, month - 1, day)).toLocaleDateString('en-GB', { day: 'numeric', month: 'short', year: 'numeric', timeZone: 'UTC' })
}

export function rangeSentence(report: ClineUsage): string {
  if (!report.from || !report.to) return ''
  return report.from === report.to ? dayLabel(report.from) : `${dayLabel(report.from)} to ${dayLabel(report.to)}`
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
