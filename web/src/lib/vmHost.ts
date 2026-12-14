// What a machine says about hosting VMs (reet agent vm status on the machine), in the card's words.
import type { VMHost } from './terminal/api'

/** The reasons a machine cannot host VMs yet, in its own words; none when it can or says nothing. */
export function vmHostMissing(report: VMHost | undefined): string[] {
  return (report?.missing ?? []).slice(0, 12)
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
  return names.length ? `${limits} Each VM is handed ${list(names)} when it starts.` : limits
}

/** A host's VMs, by name. A VM's record is named `<name>.<its host's name>`; the name has no dot. */
export function vmsOf(vms: readonly { id: string; host: string; parentId?: string }[] | undefined, hostId: string): { id: string; name: string }[] {
  if (!hostId) return []
  return (vms ?? []).filter(vm => vm.parentId === hostId).map(vm => ({ id: vm.id, name: vm.host.split('.')[0] })).sort((a, b) => a.name.localeCompare(b.name))
}

export function vmCount(n: number): string {
  return n === 1 ? '1 VM' : `${n} VMs`
}
