// The first-session guide on Home: when it shows, the one read-only prompt it suggests, and what counts as a first reply.
// Pure. The sign-in and model words come from launchReadiness, agentAccounts and models; nothing here words them again.
import type { TerminalSession } from '../terminal/api'

/** Asks for a look and changes nothing: the agent only says where it is and lists what it sees. */
export const FIRST_PROMPT = 'Say which folder you are in and list the files and folders you can see there. Do not change, create or delete anything.'

/** Useful first tasks offered once the agent has answered. Each only asks it to read and explain, and each fills in Start an
 *  agent rather than being sent, so the person chooses the project and nothing runs, or costs, until they press Start. */
export const NEXT_TASKS: readonly { label: string; prompt: string }[] = [
  { label: 'Explain what this project does', prompt: 'Explain what this project does, how it is organised and where a newcomer should start reading. Do not change any files.' },
  { label: 'Explain how to run its tests', prompt: 'Explain how to run this project’s tests, including anything to install first. Do not change any files.' },
  { label: 'Suggest improvements', prompt: 'Review this project and suggest the three most useful improvements, naming the files involved. Do not change any files.' },
]

/** What the person did with the guide in this browser: `dismissed` with Not now, `done` once a first reply arrived. */
export type FirstRunMemory = '' | 'dismissed' | 'done'

/** The guide shows to someone with a connected machine whose sessions, if any, are all ones the guide started, until they
 *  dismiss it or a first reply arrives. Sessions not yet read, or failed to read, never show it. */
export function guideShown(memory: FirstRunMemory, machine: boolean, sessions: readonly Pick<TerminalSession, 'id'>[] | undefined, started: readonly string[]): boolean {
  if (memory || !machine || !sessions) return false
  return sessions.every(session => started.includes(session.id))
}

/** Not now was said, and the guide would otherwise still be due: Home then offers the way back. */
export function guideBack(memory: FirstRunMemory, machine: boolean, sessions: readonly Pick<TerminalSession, 'id'>[] | undefined, started: readonly string[]): boolean {
  return memory === 'dismissed' && guideShown('', machine, sessions, started)
}

/** "A", "A and B", "A, B and C" (or with `or`). */
export function nameList(names: readonly string[], joiner = 'and'): string {
  return names.length < 2 ? (names[0] ?? '') : `${names.slice(0, -1).join(', ')} ${joiner} ${names.at(-1)}`
}

export type FirstReply = 'none' | 'asking' | 'replied' | 'ended'

/** Where the guide's own session stands. A chat that has finished its turn, or waits for the person with nothing to
 *  approve, has replied; a session that ended or stopped first has not, and a terminal never counts: reet cannot see its turn end. */
export function replyOf(session: Pick<TerminalSession, 'state' | 'attention' | 'pendingPermission' | 'pendingQuestion' | 'structured' | 'completedAt'> | undefined): FirstReply {
  if (!session) return 'none'
  if (session.structured && session.attention === 'finished') return 'replied'
  // Once the person has seen a finished turn the controller reports it as quiet; its completion time is what is left of it.
  if (session.structured && session.attention === 'quiet' && session.state === 'running' && (session.completedAt ?? 0) > 0) return 'replied'
  if (session.structured && session.attention === 'waiting' && !session.pendingPermission && !session.pendingQuestion) return 'replied'
  if (session.attention === 'failed' || session.state === 'ended' || session.state === 'exited' || session.state === 'lost') return 'ended'
  return 'asking'
}
