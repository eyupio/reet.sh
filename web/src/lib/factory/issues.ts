// A GitHub issue as the outcome form is filled in with it. No imports, so the page and its test share it as it is.

export type IssueWhole = { projectId: string; repo: string; number: number; title: string; author: string; text: string; cut: boolean; revision: string }

const bytes = (text: string) => new TextEncoder().encode(text)

export const issueUrl = (repo: string, number: number) => `https://github.com/${repo}/issues/${number}`

const CHANGES: Record<string, string> = { edited: 'was edited', unlabelled: 'lost its label', closed: 'was closed' }

/** What became of an issue while its work goes on, as a sentence without its number. */
export const issueChanged = (what: string[]) => `${what.map(one => CHANGES[one] ?? 'changed').join(' and ')} on GitHub after you started it. The work goes on as it was started.`

/** The outcome an issue asks for: its title, then its text marked as its author's, within `max` bytes. `shortened` says
 *  that some of the issue's text did not fit. A line that would make the form read the text as a work order is quoted:
 *  whoever wrote the issue is not the person starting it. */
export function issueObjective(issue: IssueWhole, max = 4000): { objective: string; shortened: boolean } {
  const text = issue.text.replace(/^(?=\s*reet:\s*work-order\/)/gm, '> ').trim()
  const head = `${issue.title}\n\nFrom GitHub issue #${issue.number} in ${issue.repo}${issue.author ? `, written by ${issue.author}` : ''}: ${issueUrl(issue.repo, issue.number)}`
  const whole = text ? `${head}\n\n${text}` : head
  if (!issue.cut && bytes(whole).length <= max) return { objective: whole, shortened: false }
  const tail = '\n\n[Shortened. The whole issue is at the link above.]'
  // Cut between characters: a half of one decodes to U+FFFD, which is dropped.
  const kept = new TextDecoder().decode(bytes(whole).slice(0, max - bytes(tail).length)).replace(/\uFFFD+$/, '').trimEnd()
  return { objective: kept + tail, shortened: true }
}
