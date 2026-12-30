// What a machine says about hosting VMs (reet agent vm status on the machine), in the card's words.
import type { Capabilities, VMHost } from './terminal/api'

/** The reasons a machine cannot host VMs yet, in its own words; none when it can or says nothing. */
export function vmHostMissing(report: VMHost | undefined): string[] {
  return (report?.missing ?? []).slice(0, 12)
}

/**
 * What a machine that sends no report says by that: its VMs are off (`off`), or it cannot have any (`not-linux`).
 * A reet that has the VM code says `vmEnd` while terminal access is on, whether VMs are on or off, and sends a report
 * only while they are on. Nothing for a machine that sent a report, and for one that says nothing about VMs at all.
 */
export function vmHostOff(capabilities: Pick<Capabilities, 'os' | 'vmEnd' | 'vmHost'> | undefined): 'off' | 'not-linux' | undefined {
  if (!capabilities?.vmEnd || capabilities.vmHost) return undefined
  return capabilities.os === 'linux' ? 'off' : 'not-linux'
}

/** The card's line. `templateAt` is unix seconds; `ago` words a time in milliseconds. */
export function vmHostLine(report: VMHost | undefined, ago: (atMs: number) => string): string {
  if (!report) return ''
  if (vmHostMissing(report).length) return 'Cannot run VMs yet'
  return report.templateAt ? `Can run VMs · template made ${ago(report.templateAt * 1000)}` : 'Can run VMs'
}

function list(names: readonly string[]): string {
  return names.length < 2 ? names.join('') : `${names.slice(0, -1).join(', ')} and ${names[names.length - 1]}`
}

// The agents reet can put in a template, as people know them.
const AGENTS: Record<string, string> = { claude: 'Claude Code', codex: 'Codex', opencode: 'OpenCode', cline: 'Cline', copilot: 'GitHub Copilot' }
const agentNames = (ids: readonly string[]) => list(ids.map(id => AGENTS[id] ?? id))

/** The limits, and the names of what each VM is handed, for a machine that can host VMs. */
export function vmHostDetail(report: VMHost | undefined): string {
  if (!report || vmHostMissing(report).length) return ''
  const one = report.maxVMs === 1
  const memory = Math.round(report.memoryMiB / 1024 * 10) / 10
  const limits = `Up to ${report.maxVMs} ${one ? 'VM' : 'VMs'} at once, ${one ? '' : 'each '}with ${report.cpus} ${report.cpus === 1 ? 'CPU' : 'CPUs'}, ${memory} GiB of memory and a disk of up to ${report.diskGiB} GiB.`
  const names = report.signIns ?? []
  const only = report.only ? ' VM only: agents start in its VMs and not on the machine itself.' : ''
  const agents = report.agents?.length ? ` Its template has ${agentNames(report.agents)}.` : ''
  return (names.length ? `${limits} Each VM is handed ${list(names)} when it starts.` : limits) + agents + only
}

/** How many of the machine's VM places are taken; nothing for one that cannot host VMs, or whose reet does not say. */
export function vmUse(report: VMHost | undefined): { running: number; max: number; full: boolean } | undefined {
  if (report?.running === undefined || vmHostMissing(report).length) return undefined
  return { running: report.running, max: report.maxVMs, full: report.running >= report.maxVMs }
}

/** Said when `need` more VMs do not fit under the machine's limit; '' when they do, or it does not say. */
export function vmFullLine(host: string, report: VMHost | undefined, need = 1): string {
  const use = vmUse(report)
  if (!use || use.running + need <= use.max) return ''
  return `${host} is running ${use.running} of ${use.max} reet microVMs, so ${need === 1 ? 'another' : `${need} more`} cannot start. End one, or raise the limit on Machines.`
}

export type VMLimits = { maxVMs?: number; cpus?: number; memoryMiB?: number; diskGiB?: number }

/** The limits form's fields, memory in GiB as the card shows it. */
export function vmLimitsForm(report: VMHost) {
  return { maxVMs: report.maxVMs, cpus: report.cpus, memoryGiB: Math.round(report.memoryMiB / 1024 * 100) / 100, diskGiB: report.diskGiB }
}

/** The limits that differ from the form as it opened: the rest are left to the machine, which may have changed them since. */
export function vmLimitsChanged(was: ReturnType<typeof vmLimitsForm>, now: ReturnType<typeof vmLimitsForm>): VMLimits {
  return {
    ...(now.maxVMs !== was.maxVMs ? { maxVMs: now.maxVMs } : {}), ...(now.cpus !== was.cpus ? { cpus: now.cpus } : {}),
    ...(now.memoryGiB !== was.memoryGiB ? { memoryMiB: Math.round(now.memoryGiB * 1024) } : {}), ...(now.diskGiB !== was.diskGiB ? { diskGiB: now.diskGiB } : {}),
  }
}

/**
 * The agents the machine has that its template lacks, and what it is doing about them, or that it could not be made again;
 * '' when there is nothing to say.
 */
export function vmAgentsLine(report: VMHost | undefined): string {
  const lacks = report?.lacks ?? []
  if (!lacks.length) return report?.rebuilding ? 'Making the template again. A VM started before that is done is made from the old one.' : report?.rebuildFailed ? 'New VMs are made from the template it already has.' : ''
  const names = agentNames(lacks), them = lacks.length === 1 ? 'it' : 'them'
  return report?.rebuilding ? `Adding ${names} to the template now. A VM started before that is done does not have ${them}.` : `The template lacks ${names}, which this machine has.`
}

/**
 * A host's VMs, by name. A VM's record is named `<name>.<its host's name>`; the name has no dot. A VM that was shut
 * down with its disk because it holds work is `kept`: why, and the disk's size (0 when the host did not say). One that is
 * not kept and has not been heard from since `quietSince` is `down`, as when its machine was restarted.
 */
export function vmsOf(vms: readonly { id: string; host: string; parentId?: string; keptAt?: number; keptBecause?: string; keptBytes?: number; lastSeen?: number }[] | undefined, hostId: string, quietSince = 0): { id: string; name: string; kept?: { because: string; bytes: number }; down?: true }[] {
  if (!hostId) return []
  return (vms ?? []).filter(vm => vm.parentId === hostId).map(vm => ({ id: vm.id, name: vm.host.split('.')[0], ...(vm.keptAt ? { kept: { because: vm.keptBecause ?? '', bytes: vm.keptBytes ?? 0 } } : vm.lastSeen !== undefined && vm.lastSeen < quietSince ? { down: true as const } : {}) })).sort((a, b) => a.name.localeCompare(b.name))
}

/** Said before a session is ended: one in a VM may lose what was not pushed. '' for a session on a machine itself. */
export function vmEndWarning(agentId: string, machines: readonly { agentId: string; parentId?: string; gone?: boolean }[]): string {
  const vm = machines.find(m => m.agentId === agentId)
  return vm?.parentId && !vm.gone ? 'It runs in a reet microVM, which reet may destroy once nothing uses it: push any work you want to keep first.' : ''
}

export function vmCount(n: number): string {
  return n === 1 ? '1 VM' : `${n} VMs`
}

/**
 * The machines `sessions` may be on: the machines, then the VMs that one of those sessions runs on. A VM is named for
 * its host and says it is one, as a session on it reads everywhere; a destroyed VM's record, kept while it has sessions
 * to read, says that too. A VM's record is named `<name>.<its host's name>`. Only for looking up the machine of a
 * session that exists: nothing that offers machines to choose from reads this, and a VM no session is on is left out,
 * so it is never one more name in a filter.
 */
export function sessionMachines<M extends { agentId: string; host: string; gone?: boolean }>(machines: readonly M[], vms: readonly M[] | undefined, sessions: readonly { agentId: string }[]): M[] {
  const used = new Set(sessions.map(s => s.agentId))
  return [...machines, ...(vms ?? []).filter(vm => used.has(vm.agentId)).map(vm => ({ ...vm, host: `${vm.host.slice(vm.host.indexOf('.') + 1)} · reet microVM${vm.gone ? ', destroyed' : ''}` }))]
}

/** The projects offered to start an agent or a Factory outcome in: not the ones reet made on its microVMs. */
export function withoutVMProjects<T extends { onVm?: boolean }>(projects: readonly T[]): T[] {
  return projects.filter(project => !project.onVm)
}

type AgentPlace = { name: string; isolation?: '' | 'worktree' | 'vm' }
/** What a project's setting says of where its agents may work, for a choice it takes away; '' when it takes none. */
export function isolationRule(project: AgentPlace | undefined): string {
  return !project?.isolation ? '' : `${project.name} only lets agents work in ${project.isolation === 'vm' ? 'a microVM' : 'a worktree or a microVM'}.`
}

/** What a project's setting, or Allow YOLO in Settings (`allowed`, absent when not asked or not known), says of reet's YOLO, for a choice it takes away; '' when it allows it. */
export function yoloRule(project: { name: string; noYolo?: boolean } | undefined, allowed?: boolean): string {
  return project?.noYolo ? `${project.name} does not allow YOLO.` : allowed === false ? 'An owner or admin can allow YOLO for this account in Settings.' : ''
}

export type RunsSource = 'github' | 'folder'
export type VMChoice = { offer: boolean; only?: true; why: string; line: string; /** How many VM places are taken, said under the line; `full` when no other fits. */ use?: { text: string; full: boolean }; sources: { id: RunsSource; label: string; off?: string }[]; from: RunsSource }

/**
 * The one rule for starting in a reet microVM, for every start surface: whether to offer it, why not (`why`, empty
 * exactly when offered), the line under the choice, and where the code may come from. Nothing without a machine.
 * `what.repo` is the project's GitHub remote, `what.folder` whether its folder may be copied in, `what.pipelines` a
 * Factory start (which clones), `what.project` the name used in the no-remote sentence. `what.shell` a plain terminal,
 * which may start in an empty VM with no code at all, and from which nothing comes back. `what.agentIn` is the project an
 * agent would work in: one that keeps its agents to microVMs leaves the machine itself no choice, wherever it is.
 */
export function vmChoice(machine: { host: string; capabilities?: Capabilities } | undefined, what: { repo: string; folder: boolean; pipelines?: boolean; shell?: boolean; project?: string; agentIn?: AgentPlace }): VMChoice | undefined {
  if (!machine) return undefined
  const caps = machine.capabilities
  const report = caps?.vmHost
  const host = machine.host
  const held = what.agentIn?.isolation === 'vm' ? isolationRule(what.agentIn) : ''
  const only = report?.only || held ? { only: true as const } : {}
  const sources: VMChoice['sources'] = []
  if (what.repo || what.folder) sources.push({ id: 'github', label: 'Latest from GitHub', ...(what.repo ? {} : { off: `${what.project ?? 'This project'} has no GitHub remote.` }) })
  if (what.folder) sources.push({ id: 'folder', label: 'Copy my folder', ...(caps?.vmHost?.copy ? {} : { off: caps?.projectWork ? `Run reet agent vm prepare on ${host} again to copy folders into VMs.` : `Update reet on ${host} to copy folders into VMs.` }) })
  const from = sources.find(s => !s.off)?.id ?? 'github'
  const no = (reason: string): VMChoice => { const why = held ? `${held} ${reason}` : reason; return { offer: false, ...only, why, line: why, sources, from } }
  if (!report) {
    const off = vmHostOff(caps)
    return no(off === 'off' ? `VMs are off on ${host}. Turn them on there with reet agent vm on to start in a reet microVM.`
      : off === 'not-linux' ? `${host} cannot run reet microVMs because it is not a Linux machine.`
      : `${host} cannot run a reet microVM from here. Turn VMs on there with reet agent vm on, and update its reet if it is older than this one.`)
  }
  const missing = vmHostMissing(report)[0]
  if (missing) return no(`${host} cannot run reet microVMs yet. ${missing.replace(/\.$/, '')}.`)
  // The controller refuses a start in a VM on a machine that cannot both make one and end it.
  if (!caps?.vmMake || !caps?.vmEnd) return no(`${host} needs a newer reet to start a session in a reet microVM.`)
  if (!sources.length && !what.shell) return no(what.pipelines ? "A pipeline's reet microVM clones its project from GitHub, and this project has no GitHub remote." : 'Choose a project, or From GitHub, to start in a reet microVM.')
  // Every source is off here; the last one added (the folder copy, else the only one) is the one to explain.
  const off = !sources.length || sources.find(s => !s.off) ? '' : sources[sources.length - 1].off
  if (off) return no(off)
  let line = `A fresh reet microVM from this machine's template. Nothing else on ${host} is visible to it.`
  if (!(report.signIns ?? []).includes('GH_TOKEN')) line += ' Its microVMs are handed no GitHub sign-in, so only a public repository can be cloned and nothing can be pushed.'
  if (report.only) line += ` ${host} is set to VM only, so agents start there in a reet microVM and not on the machine itself.`
  else if (held) line += ` ${held}`
  const taken = vmUse(report)
  const use = taken && { use: { text: vmFullLine(host, report) || `${taken.running} of ${taken.max} reet microVMs running on ${host}.`, full: taken.full } }
  return { offer: true, ...only, why: '', line, ...use, sources, from }
}
