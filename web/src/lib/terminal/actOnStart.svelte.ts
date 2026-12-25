import { tick, type ComponentProps } from 'svelte'
import type StartAgentDialog from '../StartAgentDialog.svelte'
import { signalAttentionChanged } from '../attentionSignal'
import { answerStart, dismissStart, folderProjectList, newStartId, readStart, retryStart, startImage, stopStart, TerminalError, type FolderProject, type SessionStart, type StartMessage, type TerminalMachine } from './api'
import { keepDraft, restoreDraft } from './drafts'
import { addedTo, formOf, startRefusal, type StartAction, type StartForm, type StartWriting } from './starts'
import { watchStart } from './watchStart'

// What a page that shows a start does with it, the same on Sessions and on a desk.

/** What is written to a start. Its text is kept as any chat's draft is, under the start's id; the rest is in memory alone. */
export class Writing implements StartWriting {
  #id = ''
  #text = $state('')
  problem = $state('')
  message = $state.raw<StartMessage>()
  out = $state.raw<Promise<void>>()
  unsure = $state(false)
  constructor(id: string) { this.#id = id; this.#text = restoreDraft(id)?.chat ?? '' }
  get text() { return this.#text }
  set text(text: string) { this.#text = text; keepDraft(this.#id, { chat: text }) }
  moveTo(id: string) { keepDraft(this.#id, { chat: '' }); this.#id = id; keepDraft(id, { chat: this.#text }) }
}
/** Gives what is written to a start to the chat of its session, whichever way that is opened. */
export function toDraft(session: string, writing: StartWriting) {
  if (writing.text) keepDraft(session, { chat: addedTo(restoreDraft(session)?.chat ?? '', writing.text) })
  writing.text = ''
}

/** The id of the next try of each start. */
export const retries = new Map<string, string>()

/** Watches the start `id`. One that is held no more may have been tried again by a press whose answer was lost, which `onnext` is told. */
export function followStart(id: string, { signal, onview, onnext, ongone, onlost }: {
  signal: AbortSignal; onview: (start: SessionStart) => void; onnext: (start: SessionStart) => void; ongone: () => void; onlost: (why: string) => void
}) {
  // The bell has one that needs its person, and lets go of a failed one that this page has shown.
  const needs = (state?: string) => state === 'failed' || state === 'paused'
  let was: string | undefined
  const viewed = (start: SessionStart, then: (start: SessionStart) => void) => {
    if (start.state !== was && (needs(start.state) || needs(was))) signalAttentionChanged()
    was = start.state
    then(start)
  }
  const watch = (which: string, onview: (start: SessionStart) => void, ongone: () => void) => watchStart(which, { signal, onview: start => viewed(start, onview), ongone,
    onlost: e => onlost(e instanceof TerminalError && e.status < 500 ? startRefusal(e) : 'reet cannot be reached. Trying again…') })
  watch(id, onview, () => { const next = retries.get(id); if (next) watch(next, onnext, ongone); else ongone() })
}

/** What a press changes in the form that it opens, or undefined for a press that opens none. */
export function setupFor(action: StartAction, start?: SessionStart): Partial<StartForm> | undefined {
  if (action === 'change') return {}
  // The yes was for what is on GitHub, so the person gives it for the folder, on the form.
  if (action === 'copy' && (start?.launch?.yolo || start?.launch?.trust)) return { from: 'folder', yolo: false, trust: false }
}

/** Does what a button says to the start `id`. Its view after that, or for another try the view of the new one. */
export async function pressStart(id: string, action: Exclude<StartAction, 'change' | 'sessions' | 'open'>, start?: SessionStart): Promise<SessionStart | void> {
  if (action === 'stop') return stopStart(id)
  if (action === 'answer') return start?.pause && answerStart(id, start.pause.kind)
  if (action === 'dismiss') return dismissStart(id)
  // Pressed again after an answer that was lost, it asks for the same new start.
  const next = retries.get(id) ?? newStartId()
  retries.set(id, next)
  return retryStart(id, next, action === 'copy' ? 'folder' : undefined)
}
/** Why a press was refused. '' for a start that has moved on meanwhile, as in another tab: a read shows what became of it. */
export const pressRefusal = (e: unknown): string =>
  e instanceof TerminalError && ['start_not_held', 'start_ended', 'start_too_late', 'pause_over', 'retry_unavailable'].includes(e.code || '') ? '' : startRefusal(e)

/** What the form starts from when it is to make another start in the place of one. */
export type StartAgain = NonNullable<ComponentProps<typeof StartAgentDialog>['again']>
/** Reads what the start `id` was asked with but for `other`, and what it holds. Undefined once the page has none by `view` any more. */
export async function setupOf(id: string, { other, view, hold, onprojects, writing }: {
  other?: Partial<StartForm>; view: () => SessionStart | undefined; hold: (start: SessionStart) => void; onprojects: (projects: FolderProject[]) => void; writing: StartWriting
}): Promise<StartAgain | undefined> {
  // Its row in a listing says nothing of what it was asked with, nor of the messages that it holds by now. Its project may
  // have been edited since the list was read, and the form asks again for other code.
  await Promise.all([
    readStart(id).then(hold, e => { if (!view()?.launch && !(e instanceof TerminalError && e.status === 404)) throw e }),
    folderProjectList().then(answer => onprojects(answer.projects)),
  ])
  // A message that it turns out to have leaves the box.
  await tick()
  const start = view()
  if (!start) return
  const { images = [], messages = [] } = start
  const read = (await Promise.all(images.map((_, n) => startImage(id, n).then(image => new File([image], `picture ${n + 1}`, { type: image.type }), () => null)))).filter(image => image !== null)
  if (!view()) return
  return {
    form: { ...formOf(start), ...other }, images: read, lost: (start.askedImages ?? 0) - read.length,
    messages: messages.filter(message => !message.failed).map(({ id, text }) => ({ id, text })), old: id, typed: writing.text.trim() ? writing.text : '',
  }
}
/** The machines of that form: a start on a microVM needs that one among them. */
export const machinesFor = (machines: TerminalMachine[], vms: TerminalMachine[], again?: StartAgain): TerminalMachine[] =>
  [...machines, ...vms.filter(vm => vm.agentId === again?.form.agentId && !vm.gone)]
