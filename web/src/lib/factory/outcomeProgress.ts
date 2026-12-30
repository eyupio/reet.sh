import type { OutcomeLaunchPhase } from '../gafferOutcome'

export type PlanStep = 'cloning' | 'sending' | 'writing' | 'checking'

export function phasePath(phase: OutcomeLaunchPhase): string {
  return phase === 'vm' || phase === 'vm-wait' ? 'M4 6.5h12v7H4zM7 4.5v2M10 4.5v2M13 4.5v2M7 13.5v2M10 13.5v2M13 13.5v2M8 10h4'
    : phase === 'session' ? 'M3.5 5.5h13v9h-13zM7 8.5l2.6 1.5L7 11.5'
    : phase === 'stage' ? 'M10.6 3.3 5.4 10.9h4.1l-.7 5.8 5.6-7.9h-4.2z'
    : phase === 'done' ? 'M4.5 10.4 8.2 14l7.3-7.8'
    : phase === 'failed' ? 'M6 6l8 8M14 6l-8 8'
    : phase === 'unfollowed' ? 'M10 4.3a5.7 5.7 0 1 0 0 11.4 5.7 5.7 0 0 0 0-11.4zM10 7.5v3M10 13.1h.01'
    : 'M10 4.3a5.7 5.7 0 1 0 0 11.4 5.7 5.7 0 0 0 0-11.4zM10 6.9v3.2l2.1 1.3'
}

export function planMark(steps: PlanStep[], phase: PlanStep | '', busy: boolean, at: number): string {
  const now = steps.indexOf(phase as PlanStep)
  return at < now ? '✓' : at > now ? '·' : busy ? '…' : '✕'
}

export function planStepText(step: PlanStep, phase: PlanStep | '', providerName: string, providerModel: string, cloneOf: { repo: string; host: string }): string {
  return step === 'cloning' ? phase === 'cloning' ? `Cloning ${cloneOf.repo} on ${cloneOf.host}` : `${cloneOf.repo} is ready on ${cloneOf.host}`
    : step === 'sending' ? `${phase === 'sending' || phase === 'cloning' ? 'Sending' : 'Sent'} to ${providerName || 'the provider'}`
    : step === 'writing' ? `${providerModel || 'The model'} is writing the plan` : 'Checking the plan'
}

export function formatClock(seconds: number): string {
  return `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, '0')}`
}
