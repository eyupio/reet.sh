<script lang="ts">
 import { untrack } from 'svelte'
 import RunsChoice from './RunsChoice.svelte'
 import { vmChoice, type RunsSource } from './vmHost'
 import type { Capabilities, FolderProject } from './terminal/api'

 // Where a plain terminal runs. With a project, In a reet microVM is chosen first wherever it is offered, and its code
 // comes from where an agent start's would; with no project and no folder (a home-folder shell) On the machine is chosen
 // first, and the VM is empty. A folder typed that is no project cannot go into a VM, so nothing is offered for it.
 // A machine set to VM only insists for a project, as for agents; a home-folder shell may still start on it, as the
 // machine's own work (reet agent vm prepare) needs.
 let { id, machine, project, folder = '', disabled = false, was, line, chosen = $bindable(false), vm = $bindable(false), from = $bindable<RunsSource>('github') }: {
  id: string; machine: { agentId: string; host: string; parentId?: string; capabilities?: Capabilities } | undefined; project: FolderProject | undefined
  folder?: string; disabled?: boolean
  /** What was chosen for the start that is set up again, which is chosen first in place of the above. */
  was?: { inVM: boolean; from?: RunsSource }
  /** What is said of the microVM where it is not a fresh one. */
  line?: string
  /** Whether the person chose On the machine for it, and not this form. */
  chosen?: boolean
  /** Whether the terminal starts in a reet microVM. */
  vm?: boolean
  /** Where a project's code comes from in the VM. */
  from?: RunsSource
 } = $props()
 const choice = $derived.by(() => {
  if (machine?.parentId || folder.trim() && !project) return undefined // a microVM hosts none
  const c = vmChoice(machine, { repo: project?.origin || project?.remote || '', folder: !!project, shell: true, project: project?.name })
  return c && !project && c.only ? { ...c, only: undefined } : c
 })
 // svelte-ignore state_referenced_locally
 let onMachine = $state(!project)
 // Keyed by ids, not objects: a fleet refresh hands over a new machine object and must not undo the person's choice. Nor must a
 // project that is moved to another machine, so the machine counts only where there is no project, or while it is not listed.
 const place = $derived(machine && (project?.id ?? machine.agentId))
 // svelte-ignore state_referenced_locally
 let first = was
 $effect(() => { void place; untrack(() => { onMachine = first ? !first.inVM : !project; from = first?.from ?? choice?.from ?? 'github'; chosen = false; if (place) first = undefined }) })
 // A source that is off, as when the machine reports late, moves to the choice's own: a start never sends one. While no VM is
 // offered none is sent, so what was chosen stays for a machine that is only reconnecting.
 $effect(() => { if (choice?.offer && choice.sources.some(s => s.id === from && s.off)) untrack(() => { from = choice.from }) })
 $effect(() => { vm = !!choice?.offer && (!onMachine || !!choice.only) })
</script>

<RunsChoice {id} choice={choice && line ? { ...choice, line } : choice} host={machine?.host ?? ''} {onMachine} {from} {disabled} onchange={next => { onMachine = chosen = next.onMachine; from = next.from }} />
