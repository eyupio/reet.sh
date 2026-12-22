import { repoProject, lostCloneLine, parseGitHubRepo, rememberClone, startUnheardLine, timedOut, watchClone, type CloneEnd } from './githubRepo'
import { addFromGitHub, cloneStatus, refusalSentence, TerminalError, type FolderProject } from './terminal/api'

/** What making a repository ready to start in came to: its project, a sentence saying why not, or a lost sign-in. */
export type CloneForStart = { project: FolderProject; withoutSkills?: boolean } | { sentence: string; field?: 'repo' | 'host' } | { signedout: unknown }

/**
 * Makes a GitHub repository ready to start an agent or an outcome in, without the person adding a project first. A
 * project already cloned from that repository on that machine is used as it is; otherwise the machine clones it into
 * ~/reet/repos/owner/name and the controller saves it as a temporary project, as Add a project From GitHub does but
 * removed with its clone once nothing uses it and nothing would be lost, and this waits for that to finish. Aborting
 * `signal` stops the waiting, never the clone: the project still appears when it is done.
 *
 * With `vm` the machine makes a new VM and the clone lands there, so a project already on the machine is never used:
 * the project's machine is the VM. `onwaiting` then hears each step, and the answer says when the VM's skills had
 * not come in time. `like` is the saved project the VM's clone stands in for, whose base branch and settings it takes.
 * With `empty` (and `vm`) the VM gets no code at all, for a plain terminal in its home folder: `typed` is not read.
 */
export async function cloneForStart(host: string, machine: string, typed: string, projects: readonly FolderProject[], signal: AbortSignal,
  { onwaiting, vm = false, like = '', from, empty = false }: { onwaiting?: (line: string) => void; vm?: boolean; like?: string; from?: 'github' | 'folder'; empty?: boolean } = {}): Promise<CloneForStart> {
  empty = vm && empty
  const parsed = empty ? null : parseGitHubRepo(typed)
  // A copy of a project's folder needs no repository: the controller takes everything from the project it stands in for.
  const copy = vm && from === 'folder' && !!like
  if (!parsed && !copy && !empty) return { sentence: 'Write the repository as owner/name, or paste its github.com link.', field: 'repo' }
  const repo = parsed ? `${parsed.owner}/${parsed.repo}` : ''
  const known = vm ? undefined : repoProject(projects, { host, repo })
  if (known) return { project: known }
  let started: { cloneId: string }
  try {
    // Cloned for this start: reet removes it, with its clone, once nothing uses it and nothing would be lost.
    started = await addFromGitHub(host, repo, '', signal, empty ? { temporary: true, vm, empty } : vm ? { temporary: true, vm, ...(like ? { like } : {}), ...(from ? { from } : {}) } : { temporary: true })
  } catch (e) {
    if (e instanceof TerminalError && e.status === 401) return { signedout: e }
    const field = e instanceof TerminalError && (e.field === 'repo' || e.field === 'host') ? e.field : undefined
    return { sentence: timedOut(e) ? startUnheardLine : refusalSentence(e), field }
  }
  const clone = { id: started.cloneId, host, machine, repo }
  rememberClone(clone)
  onwaiting?.(vm ? vmStageLine(undefined, repo, machine) : `Cloning ${repo} on ${machine}… This can take a few minutes; the agent starts when it's done.`)
  const status = !vm ? cloneStatus : async (id: string, s?: AbortSignal) => {
    const answer = await cloneStatus(id, s)
    if (answer.state === 'cloning') onwaiting?.(vmStageLine(answer.stage, repo, machine))
    return answer
  }
  const end = await new Promise<CloneEnd>(resolve => {
    signal.addEventListener('abort', () => resolve({ state: 'gone' }), { once: true })
    watchClone(clone, { status, onend: resolve, signal })
  })
  if (signal.aborted) return { sentence: '' }
  if (end.state === 'done') return end.withoutSkills ? { project: end.project, withoutSkills: true } : { project: end.project }
  if (end.state === 'failed') return { sentence: end.sentence }
  if (end.state === 'signedout') return { signedout: end.error }
  return { sentence: lostCloneLine(repo) }
}

/** The step of a clone into a new VM, in the waiting line's words. A step this browser does not know is the first. */
export function vmStageLine(stage: string | undefined, repo: string, machine: string): string {
  if (stage === 'clone') return repo ? `Cloning ${repo} in the microVM…` : 'Copying the folder into the microVM…'
  if (stage === 'skills') return 'Fetching skills…'
  return `Starting a reet microVM on ${machine}…`
}

/** A plain terminal's reet microVM, made: the VM is `agentId`, and `launch` is what createTerminal starts the shell with. */
/** A start refused because its microVM is gone (the sweep removed it): asking again needs a new one. One that did not start
 *  again (`vm_not_started`) still holds its work, and a 403 is not this. */
export const vmGone = (e: unknown) => e instanceof TerminalError && (e.status === 404 || e.status === 409 && e.code === 'vm_destroyed')

export type TerminalVM = { agentId: string; project: FolderProject; launch: { dir: string; projectId: string } }

/**
 * Makes the reet microVM a plain terminal starts in, by the same start as an agent's: with a project its code comes from
 * GitHub or a copy of its folder (`from`), and its work comes back when the VM ends; with none the VM is empty and the
 * shell starts in the VM's home folder.
 */
export async function vmForTerminal(machine: { agentId: string; host: string }, project: FolderProject | undefined, from: 'github' | 'folder',
  projects: readonly FolderProject[], signal: AbortSignal, onwaiting?: (line: string) => void): Promise<TerminalVM | { sentence: string } | { signedout: unknown }> {
  const ready = await cloneForStart(machine.agentId, machine.host, project ? project.origin || project.remote || '' : '', projects, signal,
    project ? { vm: true, like: project.id, from, onwaiting } : { vm: true, empty: true, onwaiting })
  if (!('project' in ready)) return ready
  return { agentId: ready.project.host, project: ready.project, launch: { dir: ready.project.dir, projectId: ready.project.id } }
}
