import type { SessionState, TerminalSession } from './terminal/api'

// One status vocabulary for every session surface. `stateWord` says what to read; this says which colour family the
// surface paints, so Home, the sessions panel, the session tabs and the session screen cannot disagree.
// working green · waiting amber · starting orange · finished blue · failed red · ended/quiet slate.

export type SessionStatus = 'working' | 'waiting' | 'starting' | 'ending' | 'finished' | 'failed' | 'ended' | 'quiet'

type SessionSignals = Pick<TerminalSession, 'state' | 'exitCode' | 'attention' | 'attentionSource'>

/** The colour family for a session: what needs the person first, then what the agent last did, then the lifecycle state. */
export function sessionStatus(session: SessionSignals): SessionStatus {
  switch (session.attention) {
    case 'waiting': return 'waiting'
    case 'working': return 'working'
    case 'quiet': return session.attentionSource === 'chat' ? 'finished' : 'quiet'
    case 'starting': return 'starting'
    case 'finished': return 'finished'
    case 'failed': return 'failed'
  }
  switch (session.state) {
    case 'creating': return 'starting'
    case 'running': return 'working'
    case 'end_requested': return 'ending'
    case 'ended': return 'ended'
    case 'exited':
      if (typeof session.exitCode === 'number') return session.exitCode === 0 ? 'finished' : 'failed'
      return 'ended'
    case 'lost': return 'failed'
    default: return 'ended'
  }
}

/** The status for a lifecycle state alone, when no session record is at hand (the panel's compact marks do this). */
export function stateStatus(state: SessionState): SessionStatus {
  return sessionStatus({ state, exitCode: null, attention: undefined, attentionSource: undefined })
}

/** The colour family for a Needs you card: a question or approval is waiting, a broken session has failed, and a
 *  finished turn (with or without a worktree to review) is finished. */
export function needStatus(kind: 'waiting' | 'failed' | 'review' | 'finished' | 'stopped'): SessionStatus {
  if (kind === 'waiting') return 'waiting'
  if (kind === 'failed') return 'failed'
  return 'finished'
}

/** A chat whose turn ended while work it started still runs. It keeps the working colour; surfaces draw a hollow ring for
 *  it where working has a solid dot, and say so in words. */
export function heldWork(session: Pick<TerminalSession, 'attention' | 'attentionSource' | 'chatStatus'>): boolean {
  return session.attention === 'working' && session.attentionSource === 'chat' && session.chatStatus === 'background'
}

/** How long reet waits for work a turn left running before it stops waiting (terminalproto.BackgroundHoldLimit). */
export const BACKGROUND_HOLD_MS = 30 * 60_000

/** A chat whose held work reet stopped waiting for: it is not a clean finish, and the work may still be running. */
export function stoppedWaiting(session: Pick<TerminalSession, 'attention' | 'attentionSource' | 'chatStatus'>): boolean {
  return (session.attention === 'finished' || session.attention === 'quiet') && session.attentionSource === 'chat' && session.chatStatus === 'unwatched'
}

/** "Turn ended 12 min ago", from when the hold began; bare when that is not known. */
export function turnEndedAgo(heldSince: number | undefined, now: number): string {
  if (!heldSince) return 'Turn ended'
  const minutes = Math.floor(Math.max(0, now - heldSince) / 60_000)
  return minutes < 1 ? 'Turn ended just now' : `Turn ended ${minutes} min ago`
}

/** "stops waiting in 10 min": when reet gives up on held work that began at heldSince. */
export function stopsWaitingIn(heldSince: number, now: number): string {
  const minutes = Math.floor((heldSince + BACKGROUND_HOLD_MS - now) / 60_000)
  return minutes < 1 ? 'stops waiting soon' : `stops waiting in ${minutes} min`
}

/** What a session that is no longer working means for its result, said where its details are, or '' while it is still
 *  under way. An agent stopping is never a checked result: only Factory reviews what it delivers, and merging is a
 *  separate approval there. */
export function resultLine(status: SessionStatus, inFactory: boolean, stopped = false): string {
  if (status === 'working' || status === 'waiting' || status === 'starting' || status === 'ending' || status === 'quiet') return ''
  if (inFactory) return 'Part of a Factory delivery. Factory reviews the result before it is accepted, and merging is a separate approval.'
  if (stopped) return 'reet stopped waiting for work this turn started, which may still be running. Open the session to check.'
  if (status === 'finished') return 'The agent says it has finished. reet has not checked the result: read the reply and review any changes before you rely on them.'
  if (status === 'failed') return 'It stopped before it finished. Open the session to see what happened.'
  return 'The session has ended. It stays in your session history.'
}

/** The line a stopped wait carries where a sentence fits. */
export const STOPPED_LINE = 'Work it started may still be running.'

/** The full sentence a held session's short label stands for, for a tooltip and assistive technology. */
export const HELD_SENTENCE = 'Turn ended; work it started is still running.'

/** The switch dialog's line for a chat whose turn ended with work it started still running: how many tasks, when the
 *  open chat has the count, else only that there is some. A switch stops them. */
export function heldLine(held: number | true): string {
  if (held === true) return 'Work the agent started in the background is still running, and will stop.'
  return held === 1 ? '1 task the agent started in the background is still running, and will stop.' : `${held} tasks the agent started in the background are still running, and will stop.`
}

/** Which interface an agent session is open in, as every list says it: its chat, or its agent's own terminal. A plain
 *  shell has no choice to show. */
export function interfaceWord(session: Pick<TerminalSession, 'tool' | 'structured'>): 'Chat' | 'Terminal' | '' {
  return session.structured ? 'Chat' : session.tool ? 'Terminal' : ''
}

/** A compact name for the colour family, where a row has no room for stateWord's full sentence ("Waiting for you"). */
export function statusLabel(status: SessionStatus, held = false, stopped = false): string {
  return status === 'working' && held === true ? 'In background'
    : stopped === true ? 'Stopped waiting'
    : status === 'working' ? 'Working'
    : status === 'waiting' ? 'Waiting'
    : status === 'starting' ? 'Starting'
    : status === 'ending' ? 'Ending'
    : status === 'finished' ? 'Finished'
    : status === 'failed' ? 'Failed'
    : status === 'quiet' ? 'Quiet'
    : 'Ended'
}
