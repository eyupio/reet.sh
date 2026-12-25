import type { GafferOutcome, GafferOutcomeSession } from '../api'
import type { SessionStart } from '../terminal/api'

/** A pipeline's record as the start that the step components take, undefined where there is nothing to draw. `now` is the
 *  server's clock, and `host` the name of the machine that makes its microVM. */
export function pipelineStart(record: GafferOutcome, piece: GafferOutcomeSession, now: number, host = 'its machine'): SessionStart | undefined {
  const { vm, state } = piece, failed = state === 'failed'
  const begins = state === 'waiting' || state === 'starting' || failed && !piece.unsureRequest
  if (!begins || piece.stage || piece.sessionId || !vm?.steps?.length) return
  return {
    requestId: `${record.id}.${piece.key}`, state: failed ? 'failed' : 'starting', by: 'gaffer', title: piece.title, tool: piece.stages?.[0]?.tool ?? record.tool, structured: true,
    where: 'vm', from: 'github', repo: vm.repo, machine: { agentId: vm.host, host }, vm: vm.name ? { agentId: vm.agentId ?? '', host: vm.name } : undefined, steps: vm.steps,
    ...(failed ? { sentence: vm.note || piece.note, endedAt: piece.updatedAt } : {}),
    canStop: false, canRetry: false, canCopy: false, createdAt: vm.steps[0].began ?? now, now,
  }
}
