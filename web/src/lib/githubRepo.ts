import type { FolderProject } from './terminal/api'

// A project from GitHub (docs/projects.md): the person names a repository and a machine; the machine clones it into
// ~/reet/repos/<owner>/<repo> with its own GitHub sign-in and the controller saves it as a project. The clone runs on the
// controller as a job that the page reads every two seconds until it ends.

// The same names GitHub takes and the controller checks (terminalproto.ValidGitHubOwner, ValidGitHubRepo): ASCII only.
const OWNER = /^[A-Za-z0-9](?:[A-Za-z0-9-]{0,37}[A-Za-z0-9])?$/
const REPO = /^[A-Za-z0-9._-]{1,100}$/
// What Go's strings.TrimSpace takes off each end (the Unicode White_Space set). JavaScript's trim differs: it also takes
// the byte-order mark and leaves the next-line control, so the controller's set is spelled out here.
const SPACE = '[\\t\\n\\v\\f\\r \\u0085\\u00a0\\u1680\\u2000-\\u200a\\u2028\\u2029\\u202f\\u205f\\u3000]'
const EDGES = new RegExp(`^${SPACE}+|${SPACE}+$`, 'g')
const CONTROL = /\p{Cc}/u
const PREFIX = 'https://github.com/'

function validRepo(s: string): boolean {
  return REPO.test(s) && s.replace(/^\.+|\.+$/g, '') !== '' && !s.endsWith('.') && !s.endsWith('.git')
}

/**
 * The repository a person named, read exactly as the controller reads it (terminalproto.ParseGitHubRepo):
 * `owner/repo` or `https://github.com/owner/repo`, each with an optional `.git` and, on the link only, one trailing
 * slash; the host in any letter case. Anything else (another host or scheme, a port, a sign-in, a query, more path) is
 * null.
 */
export function parseGitHubRepo(input: string): { owner: string; repo: string } | null {
  let s = input.replace(EDGES, '')
  if (CONTROL.test(s)) return null
  if (s.slice(0, PREFIX.length).replace(/[A-Z]/g, c => c.toLowerCase()) === PREFIX) {
    s = s.slice(PREFIX.length)
    if (s.endsWith('/')) s = s.slice(0, -1)
  }
  const slash = s.indexOf('/')
  if (slash < 0) return null
  const owner = s.slice(0, slash)
  let repo = s.slice(slash + 1)
  if (repo.endsWith('.git')) repo = repo.slice(0, -4)
  return OWNER.test(owner) && validRepo(repo) ? { owner, repo } : null
}

/**
 * The repositories whose `owner/name` contains `query`, ignoring letter case and surrounding space; every one, in the
 * order given, when the query is empty. The picker filters the list it already has, locally, so typing never asks GitHub
 * for anything and an account with hundreds of repositories stays responsive.
 */
export function filterRepositories<T extends { name: string }>(repos: readonly T[], query: string): T[] {
  const q = query.trim().toLowerCase()
  return q === '' ? [...repos] : repos.filter(r => r.name.toLowerCase().includes(q))
}

/** What is said when the controller no longer knows a clone this page started (it restarted mid-clone, or the job
 *  expired): the page cannot tell how it ended. `repo` is owner/name. */
export const lostCloneLine = (repo: string): string => repo ? `reet lost track of cloning ${repo}. Add it again; if the clone finished, reet picks it up.` : 'reet lost track of copying the folder into the microVM. Check your sessions, then start again.'

/** What is said when the request that starts a clone got no answer in time: the controller may have started it all the
 *  same, and this page then has no clone to follow. */
export const startUnheardLine = "reet didn't hear back about starting the clone. Check the project list in a minute."
/** Whether a request ended because its own time limit ran out (AbortSignal.timeout), not because it never arrived. */
export const timedOut = (e: unknown): boolean => (e as { name?: string } | undefined)?.name === 'TimeoutError'

/** The project in `list` that a clone became: the same machine and repository (GitHub names ignore letter case). */
export function clonedProject<P extends { host: string; origin?: string }>(list: readonly P[], clone: Pick<OutstandingClone, 'host' | 'repo'>): P | undefined {
  const repo = clone.repo.toLowerCase()
  return list.find(p => p.host === clone.host && !!p.origin && p.origin.toLowerCase() === repo)
}
/** The project in `list` that already is this repository on this machine, to start in rather than clone it again: one
 *  reet cloned from it, else a folder added by path whose origin it is. */
export function repoProject<P extends { host: string; origin?: string; remote?: string }>(list: readonly P[], want: Pick<OutstandingClone, 'host' | 'repo'>): P | undefined {
  const repo = want.repo.toLowerCase()
  return clonedProject(list, want) ?? list.find(p => p.host === want.host && !p.origin && !!p.remote && p.remote.toLowerCase() === repo)
}

/** Where a project's repository is, in words, for a label: "from GitHub owner/name" for one reet cloned, "on GitHub
 *  owner/name" for a folder added by path whose origin is on GitHub, else "". */
export const projectSource = (p: { origin?: string; remote?: string }): string => (p.origin ? `from GitHub ${p.origin}` : p.remote ? `on GitHub ${p.remote}` : '')
/** The GitHub repository a project is (owner/name): where it was cloned from, else where its folder pushes to; "" when
 *  neither is known. */
export const projectRepo = (p: { origin?: string; remote?: string }): string => p.origin || p.remote || ''
/** Where the machine puts the clone, as the person reads it. */
export const cloneFolder = (r: { owner: string; repo: string }): string => `~/reet/repos/${r.owner}/${r.repo}`

/** A clone this page started: the controller's job id, the machine (enrollment id and name) and the repository. */
export type OutstandingClone = { id: string; host: string; machine: string; repo: string }
/** `stage` is the step of a clone into a new VM (vm, connect, clone, skills); `withoutSkills` that the VM's skills had not come in time. */
export type CloneStatus = { state: 'cloning'; stage?: string } | { state: 'done'; project: FolderProject; withoutSkills?: boolean } | { state: 'failed'; code: string; sentence: string }
/** How a watched clone ended: as the controller said, `gone` when it no longer knows the job, `signedout` on a 401. */
export type CloneEnd = Exclude<CloneStatus, { state: 'cloning' }> | { state: 'gone' } | { state: 'signedout'; error: unknown }

export const CLONE_POLL_MS = 2000

// The page's one outstanding clone, kept in memory for the page's life only: never in browser storage.
let outstanding: OutstandingClone | null = null
export const outstandingClone = (): OutstandingClone | null => outstanding
export function rememberClone(clone: OutstandingClone | null): void { outstanding = clone }
function forget(id: string) { if (outstanding?.id === id) outstanding = null }

/**
 * Reads a clone's state every `interval` until it ends, then forgets it and calls `onend` once. A read that does not
 * arrive is tried again at the same pace; aborting `signal` stops the reads and keeps the clone outstanding, so a page
 * that opens later can watch it again. A signed-out answer keeps it too.
 */
export function watchClone(clone: OutstandingClone, { status, onend, interval = CLONE_POLL_MS, signal }: {
  status: (id: string, signal?: AbortSignal) => Promise<CloneStatus>
  onend: (end: CloneEnd) => void
  interval?: number
  signal?: AbortSignal
}): void {
  let timer: ReturnType<typeof setTimeout> | undefined
  const next = () => { timer = setTimeout(read, interval) }
  signal?.addEventListener('abort', () => clearTimeout(timer), { once: true })
  async function read() {
    if (signal?.aborted) return
    let answer: CloneStatus
    try {
      answer = await status(clone.id, signal)
    } catch (e) {
      if (signal?.aborted) return
      const code = (e as { status?: number })?.status
      if (code === 404) { forget(clone.id); onend({ state: 'gone' }); return }
      if (code === 401) { onend({ state: 'signedout', error: e }); return }
      next()
      return
    }
    if (signal?.aborted) return
    if (answer?.state === 'done' && answer.project) { forget(clone.id); onend(answer); return }
    if (answer?.state === 'failed') { forget(clone.id); onend(answer); return }
    next()
  }
  if (!signal?.aborted) next()
}
