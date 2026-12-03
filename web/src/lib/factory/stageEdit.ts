// What a running pipeline's stage panel offers: which stages can be added in order, changed, or removed. The server
// decides in the end and refuses with its own reason; this only says what is worth offering.
import { STAGES } from '../gafferOutcome'

/** The parts of a stage the panel reads. A `GafferOutcomeStage` is one. */
export type EditableStage = { kind: string; part?: string; state: string; name?: string; sessionId?: string; conversationId?: string }
/** The parts of a pipeline the panel reads. A `GafferOutcomeSession` is one. */
export type EditablePipeline = { state: string; stage?: number; stages?: readonly EditableStage[]; pathwayId?: string; archivedAt?: number; criteria?: readonly unknown[] }

const order = (kind: string): number => STAGES.findIndex(stage => stage.kind === kind)

/** Why a stage cannot be changed, or '' when it can. */
export function stageChangeBlocker(pipeline: EditablePipeline, index: number, archived = false): string {
  const stages = pipeline.stages ?? []
  if (archived || pipeline.archivedAt) return 'This outcome is archived. Bring it back before changing its stages.'
  if (pipeline.state === 'done') return 'This pipeline is done, so its stages cannot be changed.'
  if (!stages.length) return 'This pipeline has no stages to change.'
  if (index < 0 || index >= stages.length) return 'That stage is not part of this pipeline.'
  if (pipeline.pathwayId) return 'This pipeline’s stages come from a pathway, so they cannot be changed.'
  const stage = stages[index]
  if (stage.kind === 'custom') return 'A custom stage cannot be changed.'
  if (stage.part) return 'A stage split into parts cannot be changed one part at a time.'
  if (stage.state === 'done') return 'A stage that is done cannot be changed.'
  return ''
}

/** Whether a stage that has not started can be removed: not the stage in hand, not a done or started one, and not part
 *  of a pathway or split. */
export function stageRemoveBlocker(pipeline: EditablePipeline, index: number, archived = false): string {
  const stages = pipeline.stages ?? []
  const at = pipeline.stage ?? 0
  if (archived || pipeline.archivedAt) return 'This outcome is archived. Bring it back before changing its stages.'
  if (pipeline.state === 'done') return 'This pipeline is done, so its stages cannot be changed.'
  if (index < 0 || index >= stages.length) return 'That stage is not part of this pipeline.'
  if (index === at) return 'The stage in hand cannot be removed.'
  if (index < at || stages[index].state === 'done') return 'A done stage cannot be removed.'
  if (pipeline.pathwayId) return 'This pipeline’s stages come from a pathway, so they cannot be changed.'
  const stage = stages[index]
  if (stage.sessionId || stage.conversationId || stage.state !== 'pending') return 'A stage that has started cannot be removed.'
  if (stage.part) return 'A part of a split stage cannot be removed.'
  if (stage.kind === 'custom') return 'A custom stage cannot be removed.'
  return ''
}

/** The stages the pipeline does not have, in pipeline order. Nothing is offered for a pathway, a done pipeline, or one
 *  holding a custom stage; once a stage has started, only stages that run after the stage in hand. Verify only for a
 *  pipeline with acceptance criteria, which it checks. */
export function addableStages(pipeline: EditablePipeline, archived = false): { kind: string; label: string }[] {
  const stages = pipeline.stages ?? []
  if (archived || pipeline.archivedAt || pipeline.state === 'done' || pipeline.pathwayId) return []
  if (!stages.length || stages.some(stage => stage.kind === 'custom')) return []
  const have = new Set(stages.map(stage => stage.kind))
  const at = Math.min(pipeline.stage ?? 0, stages.length - 1)
  const started = (pipeline.stage ?? 0) > 0 || stages[at]?.state !== 'pending'
  const after = started ? order(stages[at].kind) : -1
  return STAGES.filter(stage => !have.has(stage.kind) && order(stage.kind) > after && (stage.kind !== 'verify' || !!pipeline.criteria?.length)).map(stage => ({ kind: stage.kind, label: stage.label }))
}
