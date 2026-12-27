// The machines in the side panel of Sessions and of a desk: whether a shell can start on each, how busy it is, and the
// plain shells left running there that no desk holds. Pure.
import { readiness, terminalClosed, TerminalError, type HealthResponse, type MachineHealth, type TerminalMachine, type TerminalSession } from './api'
import { diskPressure, fresh, percent, value } from './health'
import { vmUse } from '../vmHost'

// What a machine answers when a shell cannot start in the folder it was asked for: it is gone, it is outside the home
// folder, or reet there is too old to choose one. A press on a machine then opens the home folder and says so.
const NO_FOLDER = ['folder_unavailable', 'folder_gone', 'shell_dir_unsupported']
export const noFolder = (e: unknown): boolean => e instanceof TerminalError && NO_FOLDER.includes(e.code ?? '')
export const HOME_INSTEAD = 'That folder could not be opened, so this shell is in the home folder.'

export type MachineRow = {
  agentId: string
  host: string
  online: boolean
  /** The whole per cent, only while the reading is recent. */
  cpu: number | null
  /** 'offline', 'locked' or 'terminals off' when a shell cannot start there; '' when it can. */
  word: string
  /** The sentence said when it is pressed anyway. */
  why: string
  /** Live plain shells here, or on a microVM of this machine, that are on no desk. */
  shells: TerminalSession[]
}

export type ResourceLevel = 'normal' | 'high' | 'critical'

export type MachineResource = {
  label: 'CPU' | 'Memory' | 'Disk' | 'microVMs'
  /** Whole per cent, clamped to 0..100 for display and bar width. */
  used: number
  level: ResourceLevel
  /** What is said in place of the per cent: how many microVM places are taken. */
  count?: string
}

// Fresh CPU, memory, disk and microVM figures for a machine card, each tagged with its load level.
export function machineResources(health: MachineHealth | undefined, now: number): MachineResource[] {
  const report = fresh(health, now) ? health?.connection?.report : undefined
  if (!report) return []
  const pressure = diskPressure(health, now)
  const vms = vmUse(health?.capabilities?.vmHost)
  const items: [MachineResource['label'], number | null][] = [
    ['CPU', value(report.cpuPercent)],
    ['Memory', percent(report.memory?.totalBytes, report.memory?.availableBytes)],
    ['Disk', percent(report.disk?.totalBytes, report.disk?.availableBytes)],
  ]
  const usage = items.flatMap(([label, raw]): MachineResource[] => {
    if (raw === null) return []
    const used = Math.max(0, Math.min(100, Math.floor(raw)))
    const level: ResourceLevel = used >= 95 || (label === 'Disk' && pressure === 'critical') ? 'critical'
      : used >= 80 || (label === 'Disk' && pressure === 'low') ? 'high'
      : 'normal'
    return [{ label, used, level }]
  })
  return vms ? [...usage, { label: 'microVMs', used: Math.min(100, Math.floor(vms.running / vms.max * 100)), level: vms.full ? 'high' : 'normal', count: `${vms.running} of ${vms.max}` }] : usage
}

// The machine's card on Start: its shell user and the fresh figures it can show.
export function machineFacts(osUser: string | undefined, health: MachineHealth | undefined, now: number): string {
  return [osUser, ...machineResources(health, now).map(r => `${r.label} ${r.count ?? `${r.used}%`}`)].filter(Boolean).join(' · ')
}

function reason(m: TerminalMachine): Pick<MachineRow, 'word' | 'why'> {
  if (m.ready && !m.locked && m.serverEnabled !== false) return { word: '', why: '' }
  if (m.locked || m.capabilities?.locked) return { word: 'locked', why: readiness(m) }
  if (m.serverEnabled === false || (m.capabilities && !m.capabilities.terminalEnabled)) return { word: 'terminals off', why: readiness(m) }
  return { word: 'offline', why: `${m.host} is not reporting. Try again once it is back.` }
}

/** The machines a shell can start on first, each group in the order given. */
export function machineRows(machines: readonly TerminalMachine[], vms: readonly TerminalMachine[], sessions: readonly TerminalSession[],
  onDesk: ReadonlySet<string>, health: HealthResponse | undefined, now: number): MachineRow[] {
  const parent = new Map(vms.map(vm => [vm.agentId, vm.parentId]))
  const loose = sessions.filter(s => !s.tool && !s.structured && !s.onDesk && !onDesk.has(s.id) && !terminalClosed(s.state))
  const rows = machines.map(m => {
    const h = health?.machines.find(x => x.agentId === m.agentId)
    const cpu = fresh(h, now) ? value(h?.connection?.report?.cpuPercent) : null
    return {
      agentId: m.agentId, host: m.host, online: m.ready || !!h?.connection?.connected, cpu: cpu === null ? null : Math.floor(cpu), ...reason(m),
      shells: loose.filter(s => (parent.get(s.agentId) ?? s.agentId) === m.agentId),
    }
  })
  return [...rows.filter(r => !r.word), ...rows.filter(r => r.word)]
}
