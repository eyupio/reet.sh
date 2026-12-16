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

/** The limits, and the names of what each VM is handed, for a machine that can host VMs. */
export function vmHostDetail(report: VMHost | undefined): string {
  if (!report || vmHostMissing(report).length) return ''
  const one = report.maxVMs === 1
  const memory = Math.round(report.memoryMiB / 1024 * 10) / 10
  const limits = `Up to ${report.maxVMs} ${one ? 'VM' : 'VMs'} at once, ${one ? '' : 'each '}with ${report.cpus} ${report.cpus === 1 ? 'CPU' : 'CPUs'}, ${memory} GiB of memory and a disk of up to ${report.diskGiB} GiB.`
  const names = report.signIns ?? []
  const only = report.only ? ' VM only: agents start in its VMs and not on the machine itself.' : ''
  return (names.length ? `${limits} Each VM is handed ${list(names)} when it starts.` : limits) + only
}

/**
 * A host's VMs, by name. A VM's record is named `<name>.<its host's name>`; the name has no dot. A VM that was shut
 * down with its disk because it holds work is `kept`: why, and the disk's size (0 when the host did not say).
 */
export function vmsOf(vms: readonly { id: string; host: string; parentId?: string; keptAt?: number; keptBecause?: string; keptBytes?: number }[] | undefined, hostId: string): { id: string; name: string; kept?: { because: string; bytes: number } }[] {
  if (!hostId) return []
  return (vms ?? []).filter(vm => vm.parentId === hostId).map(vm => ({ id: vm.id, name: vm.host.split('.')[0], ...(vm.keptAt ? { kept: { because: vm.keptBecause ?? '', bytes: vm.keptBytes ?? 0 } } : {}) })).sort((a, b) => a.name.localeCompare(b.name))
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

/** Whether a repository from GitHub starts in a new VM on `machine`: asked for, or the machine is VM only, and it can. */
export function inVMFor(machine: Parameters<typeof vmChoice>[0], github: boolean, asked: boolean): boolean {
  const choice = vmChoice(machine, github)
  return !!choice?.offer && (asked || choice.only === true)
}

/**
 * What Start an agent says about running a session in a VM on `machine`: whether to offer the choice, and the line
 * under it (or in its place). Nothing for a machine that says nothing about VMs. `github` is whether what is being
 * started is a repository on GitHub, the only thing a VM can be given: it clones it for itself.
 */
export function vmChoice(machine: { host: string; capabilities?: Capabilities } | undefined, github: boolean): { offer: boolean; line: string; only?: true } | undefined {
  const report = machine?.capabilities?.vmHost
  if (!machine || !report) return undefined
  // The machine's owner set it to start agents in VMs only: the machine itself is not a choice.
  const only = report.only ? { only: true as const } : {}
  const why = vmHostMissing(report)[0]
  if (why) return { offer: false, ...only, line: `${machine.host} cannot run reet microVMs yet. ${why.replace(/\.$/, '')}.` }
  // The controller refuses a start in a VM on a machine that cannot both make one and end it.
  if (!machine.capabilities?.vmMake || !machine.capabilities?.vmEnd) return { offer: false, ...only, line: `${machine.host} needs a newer reet to start a session in a reet microVM.` }
  if (!github) return { offer: false, ...only, line: report.only ? `${machine.host} is set to VM only, and a reet microVM needs a repository on GitHub. Choose From GitHub to start there.` : 'A reet microVM needs a repository on GitHub. Choose From GitHub to start in one.' }
  let line = `A fresh reet microVM from this machine's template. Nothing else on ${machine.host} is visible to it.`
  if (!(report.signIns ?? []).includes('GH_TOKEN')) line += ' Its microVMs are handed no GitHub sign-in, so only a public repository can be cloned and nothing can be pushed.'
  if (report.only) line += ` ${machine.host} is set to VM only, so agents start there in a reet microVM and not on the machine itself.`
  return { offer: true, ...only, line }
}
