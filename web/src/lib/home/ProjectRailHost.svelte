<script lang="ts">
  import { onDestroy, tick, untrack, type Snippet } from 'svelte'
  import { SvelteSet } from 'svelte/reactivity'
  import { UnauthorizedError } from '../api'
  import ConfirmDialog from '../ConfirmDialog.svelte'
  import { addedLine } from '../folderBrowser'
  import type { ProjectColour } from '../projectColour'
  import { clonedProject, lostCloneLine, outstandingClone, rememberClone, watchClone, type CloneEnd, type OutstandingClone } from '../githubRepo'
  import { cloneStatus, createProjectGroup, deleteFolderProject, deleteProjectGroup, folderProjectList, getFolderProject, importSavedProjects, refusalSentence, reorderFolderProjects,
    reorderProjectGroups, setFolderProjectGroup, terminalMachines, updateFolderProject, updateProjectGroup, keepFolderProject, TerminalError,
    type FolderProject, type ProjectGroup, type RemovedFolderProject, type TerminalMachine, type TerminalSession } from '../terminal/api'
  import AddProjectDialog from './AddProjectDialog.svelte'
  import ManageProjectsDialog from './ManageProjectsDialog.svelte'
  import ProjectGroupDialog from './ProjectGroupDialog.svelte'
  import ProjectRail from './ProjectRail.svelte'
  import { keepNote } from '../projectNotes.svelte'
  import { projectRemovalLine } from '../projectVariables'
  import RemoveProjectDialog from './RemoveProjectDialog.svelte'
  import { RAIL_DEFAULT } from '../shell/workspaceLayout'
  import ProjectWorktrees from './ProjectWorktrees.svelte'

  // The project rail with everything its cards and menus do: Add and Edit (the folder dialog), Remove from reet (confirmed),
  // Move up and down, the project colour, the migration note and the waiting folders, and Worktrees. Home holds it on a
  // desktop; the Sessions screen holds it on a tablet or phone (the phone rail, PR H). The page owns the list it read and is
  // handed every write's answer (`onsettle`), so a poll on its way never overwrites it; sentences go to the page's own live
  // region (`onnotice`). Nothing is stored in the browser.
  let { projects, groups = undefined, failed = false, savedWaiting = 0, sessions, sessionsFailed = false, reporting, running, known, worktrees, chosen = '',
    selecting = false, selected = [], onselecting, ontoggle, onchoose, onnew, signal, onsettle, onsettlegroups, onwaiting, onmachines, onnotice, onreload, onsignedout,
    variant = 'home', selectAction, rail = true, embedded = false, userId = 0, scope = null, onscope, startWord = undefined, collapsed = false, oncollapsed,
    width = RAIL_DEFAULT, onwidth, onwidthcommit, onpick, detail = undefined }: {
    projects: FolderProject[] | undefined
    /** The account's project groups, in rail order. */
    groups?: ProjectGroup[] | undefined
    failed?: boolean
    savedWaiting?: number
    sessions: TerminalSession[] | undefined
    sessionsFailed?: boolean
    reporting: Map<string, boolean>
    running: Map<string, number>
    /** Optional short text per project id for its card; Home and Sessions pass none. */
    detail?: Map<string, string>
    known: boolean
    worktrees: Map<string, number>
    chosen?: string
    selecting?: boolean
    selected?: readonly string[]
    onselecting?: (on: boolean, first?: FolderProject) => void
    ontoggle?: (project: FolderProject) => void
    onchoose: (project: FolderProject, opener: HTMLElement) => void
    /** Starts a session in a project at once (the card's +, and New session here). Without it the card chooses the project. */
    onnew?: (project: FolderProject, opener: HTMLElement) => void
    /** What `onnew` starts, for the card's + and its menu (the Factory: 'New outcome'). */
    startWord?: string
    /** A bounded abort signal for each request (the page's life and its timeout). */
    signal: () => AbortSignal
    /** A write's answer: the list as it now is. */
    onsettle: (projects: FolderProject[]) => void
    /** A group write's answer: the groups as they now are. */
    onsettlegroups?: (groups: ProjectGroup[]) => void
    onwaiting?: (count: number) => void
    /** The terminal machines read again for the folder dialog. */
    onmachines?: (machines: TerminalMachine[]) => void
    onnotice: (notice: { text: string; bad?: boolean } | null) => void
    onreload: () => void
    onsignedout: () => void
    /** 'sessions': the phone Sessions screen's heading ("Projects · N" and Add a project). */
    variant?: 'home' | 'sessions'
    /** What Select leads to where there is no launch bar (the Sessions screen). */
    selectAction?: Snippet
    /** False where the page shows no rail (Home on a tablet or phone) but still adds projects (the launch bar's slot). */
    rail?: boolean
    /** True when the rail is a section inside the workspace panel: the panel owns the width and the fold hides the list. */
    embedded?: boolean
    /** Whose rail this is: the collapse choice and folded groups are remembered for them. */
    userId?: number
    /** The project or group the board is showing, marked in the rail. */
    scope?: { kind: 'project' | 'group'; id: string } | null
    /** A card or group is chosen to say which sessions the board shows. Where absent, a card chooses the launch bar's project. */
    onscope?: (scope: { kind: 'project' | 'group'; id: string } | null) => void
    /** The user has folded the rail to its strip (desktop). */
    collapsed?: boolean
    oncollapsed?: (collapsed: boolean) => void
    /** The rail's width on a wide desktop (Home's grid column). */
    width?: number
    onwidth?: (width: number) => void
    onwidthcommit?: (width: number) => void
    /** Selects a project in the rail as a press on its card would (Home): a project cloned from GitHub when it is done. */
    onpick?: (project: FolderProject) => void
  } = $props()

  const refused = (e: unknown) => e instanceof UnauthorizedError || (e instanceof TerminalError && e.status === 401)
  const signOut = () => onsignedout()

  let terminals = $state<TerminalMachine[] | undefined>()
  let checking = $state(false), importing = $state(false), moving = $state(false)
  // One change at a time: a project with a dismiss or remove on its way, and a move on its way, ignore a second press, so
  // the second never meets the first one's new version as "someone changed this project".
  const pending = new SvelteSet<string>()
  // The Add project dialog: a new project, or the one being changed (read with its starter prompt). `host` is the machine a
  // machine card's New project named, so the dialog opens with it already chosen.
  let adding = $state<{ opener: HTMLElement | null; project?: FolderProject; host?: string } | null>(null)
  // Manage projects: the whole registry, arranged in one place. Its Add and Edit open the same dialogs as the rail's.
  let managing = $state<{ opener: HTMLElement | null } | null>(null)
  let removing = $state<{ opener: HTMLElement | null; project: FolderProject } | null>(null)
  // A copy whose VM's work a bring failed to bring back: removed only by an explicit choice to lose that work.
  let losing = $state<{ opener: HTMLElement | null; project: FolderProject; folder: string; sentence: string } | null>(null)
  let listing = $state<{ opener: HTMLElement | null; project: FolderProject } | null>(null)
  let groupDialog = $state<{ opener: HTMLElement | null; group?: ProjectGroup; error?: string } | null>(null)
  let groupRemoving = $state<{ opener: HTMLElement | null; group: ProjectGroup } | null>(null)
  let groupBusy = $state(false), arranging = $state(false), groupMoving = $state(false)

  // Read again on every open of Add project, never from an earlier one: a machine's browse capability can change while the
  // page stays open. `checking` stops a second open racing the first read.
  async function machinesForDialog(): Promise<boolean> {
    checking = true
    try { terminals = await terminalMachines(signal()); onmachines?.(terminals); return true }
    catch (e) {
      if (refused(e)) { signOut(); return false }
      onnotice({ text: "Couldn't read your machines just now. Try again in a moment.", bad: true })
      return false
    } finally { checking = false }
  }
  /** Add a project, from the rail, from elsewhere on the page (the launch bar's project slot), or a machine card's New
   *  project, which names the machine to open it on. */
  export async function openAdd(opener: HTMLElement, host?: string) {
    if (checking) return
    onnotice(null)
    if (await machinesForDialog()) adding = { opener, host }
  }
  // Edit reads the project again with its starter prompt (only the single read carries it), then opens the dialog.
  /** Opens Manage projects at once; the machines are read again in the background so its repository finder is current. */
  export function openManage(opener: HTMLElement) {
    onnotice(null)
    managing = { opener }
    if (!checking) void machinesForDialog()
  }
  async function openEdit(project: FolderProject, opener: HTMLElement) {
    if (checking) return
    onnotice(null)
    checking = true
    try {
      const [machines, full] = await Promise.all([terminalMachines(signal()), getFolderProject(project.id, signal())])
      terminals = machines
      onmachines?.(machines)
      adding = { opener, project: full }
    } catch (e) {
      if (refused(e)) { signOut(); return }
      onnotice({ text: refusalSentence(e), bad: true })
      if (e instanceof TerminalError && e.status === 404) onreload()
    } finally { checking = false }
  }
  // A project from GitHub: the page's one outstanding clone, read every two seconds while this rail's page is open, whether
  // or not the dialog is (the dialog only shows it). It lives in memory for the page's life; a page that opens later picks
  // it up again, and one that never does finds the project in its list.
  let clone = $state<OutstandingClone | null>(outstandingClone())
  let addDialog = $state<AddProjectDialog>()
  function cloneStarted(next: OutstandingClone) { rememberClone(next); clone = next }
  $effect(() => {
    const watching = clone
    if (!watching) return
    const stop = new AbortController()
    untrack(() => watchClone(watching, { status: cloneStatus, signal: stop.signal, onend: end => cloneEnded(end, watching) }))
    return () => stop.abort()
  })
  function cloneEnded(end: CloneEnd, watched: OutstandingClone) {
    if (end.state === 'signedout') { signOut(); return }
    // A clone the controller no longer knows may have finished all the same: the list is read before anything is said.
    if (end.state === 'gone') { void cloneLost(watched); return }
    // The open dialog shows the outcome first (it closes on done, or puts the sentence in its error slot), then the clone
    // leaves it.
    const shown = adding ? addDialog?.cloneEnded(end) ?? false : false
    clone = null
    if (end.state === 'done') {
      const p = end.project
      onsettle([...(projects ?? []).filter(x => x.id !== p.id), p].sort((a, b) => a.position - b.position))
      onnotice({ text: addedLine(p.name) })
      onpick?.(p)
      onreload()
    } else if (end.state === 'failed') {
      if (!shown) onnotice({ text: end.sentence, bad: true })
    } else onreload()
  }
  // The controller no longer knows a clone this page started (it restarted mid-clone, or the job expired). The project
  // list is read again first: with the project in it there is nothing to say, and the open dialog closes as it does when
  // a clone is done. Otherwise reet says it lost track, where a failure is said.
  async function cloneLost(watched: OutstandingClone) {
    let found: FolderProject | undefined
    try {
      const list = await folderProjectList(signal())
      onsettle(list.projects)
      onwaiting?.(list.savedWaiting)
      found = clonedProject(list.projects, watched)
    } catch (e) {
      if (refused(e)) { signOut(); return }
      // The list could not be read, so how the clone ended is still unknown; the page reads the list again.
      onreload()
    }
    const end: CloneEnd = found ? { state: 'done', project: found } : { state: 'failed', code: 'clone_not_found', sentence: lostCloneLine(watched.repo) }
    const shown = adding ? addDialog?.cloneEnded(end) ?? false : false
    clone = null
    if (end.state === 'failed' && !shown) onnotice({ text: end.sentence, bad: true })
  }

  function added(p: FolderProject, wasEdit: boolean) {
    onsettle([...(projects ?? []).filter(x => x.id !== p.id), p].sort((a, b) => a.position - b.position))
    onnotice({ text: wasEdit ? `Sorted. ${p.name} saved.` : addedLine(p.name) })
    if (p.message) keepNote(p, p.message)
  }
  // After a remove the focus goes to the card now in its place (or the one before, or Add); a refused remove gives it back
  // to the control that opened the confirmation.
  const leaving = new AbortController()
  onDestroy(() => leaving.abort())
  async function remove(project: FolderProject, opener: HTMLElement | null, discardWork = false) {
    if (pending.has(project.id)) return
    pending.add(project.id)
    onnotice(project.copiedFrom && !discardWork ? { text: `Bringing ${project.name}'s work back, then removing it. This can take a few minutes.` } : null)
    const at = (projects ?? []).findIndex(p => p.id === project.id)
    try {
      // The page's own signal ends after seconds; bringing a VM's work back and destroying it take minutes.
      const answer = await deleteFolderProject(project.id, project.version, discardWork || project.copiedFrom ? leaving.signal : signal(), discardWork ? { discardWork: true } : project.copiedFrom ? { bringsWork: true } : undefined)
      await removed(project, at, answer)
    } catch (e) {
      if (!discardWork && e instanceof TerminalError && e.code === 'copy_bring_failed' && e.folder) losing = { opener, project, folder: e.folder, sentence: e.message }
      else removeRefused(e, opener)
    } finally { pending.delete(project.id) }
  }
  async function removed(project: FolderProject, at: number, answer: RemovedFolderProject) {
    onsettle((projects ?? []).filter(p => p.id !== project.id))
    if (answer.warn) { onnotice(null); keepNote(project, answer.message) }
    else onnotice({ text: answer.message })
    await tick()
    const shown = (el: HTMLElement) => el.getClientRects().length > 0
    // Manage projects keeps the focus in its own dialog: the rail behind it is not where the person is working.
    if (managing) { document.querySelector<HTMLElement>('dialog[open] footer .btn:last-child')?.focus(); return }
    const cards = [...document.querySelectorAll<HTMLElement>('aside.rail .card, aside.rail .mini')].filter(shown)
    const add = [...document.querySelectorAll<HTMLElement>('aside.rail button[aria-label="Add a project"]')].find(shown)
    ;(cards[Math.min(Math.max(at, 0), cards.length - 1)] ?? add)?.focus()
  }
  function removeRefused(e: unknown, opener: HTMLElement | null) {
    if (refused(e)) { signOut(); return }
    onnotice({ text: refusalSentence(e), bad: true })
    if (opener?.isConnected) opener.focus()
    onreload()
  }
  // Moving a card sends the whole order with the version of each project as read; a changed list is read again.
  async function move(project: FolderProject, by: -1 | 1) {
    // The order names every project's version as read: a dismiss or remove on its way would make it stale.
    if (moving || pending.size > 0) return
    const list = [...(projects ?? [])]
    const at = list.findIndex(p => p.id === project.id), to = at + by
    if (at < 0 || to < 0 || to >= list.length) return
    ;[list[at], list[to]] = [list[to], list[at]]
    onnotice(null)
    moving = true
    try {
      onsettle(await reorderFolderProjects(list.map(p => p.id), list.map(p => p.version), undefined, signal()))
    } catch (e) {
      if (refused(e)) { signOut(); return }
      onnotice({ text: refusalSentence(e), bad: true })
      onreload()
    } finally { moving = false }
  }
  // A rail colour is saved on the project, so it follows the person to every browser. The card shows it at once; a
  // refusal puts the project back and says why.
  // Keep a temporary project: reet then never removes it or its clone.
  async function keep(project: FolderProject) {
    if (pending.has(project.id)) return
    pending.add(project.id)
    onnotice(null)
    try {
      const saved = await keepFolderProject(project.id, signal())
      onsettle((projects ?? []).map(p => p.id === saved.id ? saved : p))
      onnotice({ text: `Kept ${saved.name}. reet won't remove it or its clone.` })
    } catch (e) {
      if (refused(e)) { signOut(); return }
      onnotice({ text: refusalSentence(e), bad: true })
      onreload()
    } finally { pending.delete(project.id) }
  }
  async function colour(project: FolderProject, choice: ProjectColour) {
    if (pending.has(project.id) || (project.colour || '') === choice) return
    pending.add(project.id)
    onnotice(null)
    const before = projects ?? []
    onsettle(before.map(p => p.id === project.id ? { ...p, colour: choice } : p))
    try {
      const saved = await updateFolderProject(project.id, { colour: choice }, project.version, signal())
      onsettle((projects ?? []).map(p => p.id === saved.id ? saved : p))
    } catch (e) {
      onsettle(before)
      if (refused(e)) { signOut(); return }
      onnotice({ text: refusalSentence(e), bad: true })
      onreload()
    } finally { pending.delete(project.id) }
  }
  // The migration's note goes once the person has read it: clearing it is the one change made.
  async function dismiss(project: FolderProject) {
    if (pending.has(project.id)) return
    pending.add(project.id)
    try {
      const saved = await updateFolderProject(project.id, { note: '' }, project.version, signal())
      onsettle((projects ?? []).map(p => p.id === saved.id ? saved : p))
    } catch (e) {
      if (refused(e)) { signOut(); return }
      onnotice({ text: refusalSentence(e), bad: true })
      onreload()
    } finally { pending.delete(project.id) }
  }
  // A rename from Manage projects: the new name shows at once, and a refusal puts the old one back.
  async function rename(project: FolderProject, name: string) {
    if (pending.has(project.id)) return
    pending.add(project.id); onnotice(null)
    const before = projects ?? []
    onsettle(before.map(p => p.id === project.id ? { ...p, name } : p))
    try {
      const saved = await updateFolderProject(project.id, { name }, project.version, signal())
      onsettle((projects ?? []).map(p => p.id === saved.id ? saved : p))
    } catch (e) {
      onsettle(before)
      if (refused(e)) { signOut(); return }
      onnotice({ text: refusalSentence(e), bad: true })
      onreload()
    } finally { pending.delete(project.id) }
  }
  // A drag in Manage projects sends the groups' whole order, each with the version that was read.
  async function arrangeGroups(ids: string[], versions: number[]) {
    if (groupMoving || ids.length !== versions.length) return
    groupMoving = true; onnotice(null)
    try {
      settleGroups(await reorderProjectGroups(ids, versions, signal()))
    } catch (e) {
      if (refused(e)) { signOut(); return }
      onnotice({ text: refusalSentence(e), bad: true })
      onreload()
    } finally { groupMoving = false }
  }
  const sortProjects = (list: FolderProject[]) => [...list].sort((a, b) => a.position - b.position)
  const sortGroups = (list: ProjectGroup[]) => [...list].sort((a, b) => a.position - b.position)
  function settleGroups(next: ProjectGroup[]) { onsettlegroups?.(sortGroups(next)) }
  function openGroupAdd(opener: HTMLElement) { onnotice(null); groupDialog = { opener } }
  function openGroupEdit(group: ProjectGroup, opener: HTMLElement) { onnotice(null); groupDialog = { opener, group } }
  async function saveGroup(name: string, colour: string) {
    if (!groupDialog || groupBusy) return
    const target = groupDialog.group, opener = groupDialog.opener
    groupBusy = true; groupDialog = { ...groupDialog, error: '' }
    try {
      if (target) {
        const saved = await updateProjectGroup(target.id, { name, colour }, target.version, signal())
        settleGroups((groups ?? []).map(g => g.id === saved.id ? saved : g))
        onnotice({ text: `Sorted. ${saved.name} saved.` })
      } else {
        const saved = await createProjectGroup({ name, colour }, signal())
        settleGroups([...(groups ?? []), saved])
        onnotice({ text: `Group “${saved.name}” is ready. Drag projects into it.` })
      }
      groupDialog = null
      await tick()
      opener?.focus()
    } catch (e) {
      if (refused(e)) { signOut(); return }
      // The dialog stays open, so the reason is said in it, not on the page behind it.
      if (groupDialog) groupDialog = { ...groupDialog, error: refusalSentence(e) }
      if (e instanceof TerminalError && e.status === 404) onreload()
    } finally { groupBusy = false }
  }
  async function removeGroup(group: ProjectGroup, opener: HTMLElement | null) {
    if (groupMoving) return
    groupMoving = true; onnotice(null)
    try {
      const answer = await deleteProjectGroup(group.id, group.version, signal())
      settleGroups(answer)
      // The projects stay in the rail; their cards lose the group at once.
      onsettle((projects ?? []).map(p => p.groupId === group.id ? { ...p, groupId: '' } : p))
      onnotice({ text: `Group “${group.name}” removed. Its projects stay in the rail.` })
      await tick()
      if (opener?.isConnected) opener.focus()
    } catch (e) {
      if (refused(e)) { signOut(); return }
      onnotice({ text: refusalSentence(e), bad: true })
      if (opener?.isConnected) opener.focus()
      onreload()
    } finally { groupMoving = false }
  }
  async function moveGroup(group: ProjectGroup, by: -1 | 1) {
    if (groupMoving || groupBusy) return
    const list = sortGroups(groups ?? [])
    const at = list.findIndex(g => g.id === group.id), to = at + by
    if (at < 0 || to < 0 || to >= list.length) return
    ;[list[at], list[to]] = [list[to], list[at]]
    groupMoving = true; onnotice(null)
    try {
      settleGroups(await reorderProjectGroups(list.map(g => g.id), list.map(g => g.version), signal()))
    } catch (e) {
      if (refused(e)) { signOut(); return }
      onnotice({ text: refusalSentence(e), bad: true })
      onreload()
    } finally { groupMoving = false }
  }
  async function colourGroup(group: ProjectGroup, colour: string) {
    if (groupMoving || (group.colour || '') === colour) return
    const before = groups ?? []
    settleGroups(before.map(g => g.id === group.id ? { ...g, colour } : g))
    try {
      const saved = await updateProjectGroup(group.id, { colour }, group.version, signal())
      settleGroups((groups ?? []).map(g => g.id === saved.id ? saved : g))
    } catch (e) {
      settleGroups(before)
      if (refused(e)) { signOut(); return }
      onnotice({ text: refusalSentence(e), bad: true })
      onreload()
    }
  }
  // A drag's whole rail order: each project once, with its version and group.
  async function arrange(order: { id: string; version: number; groupId: string }[]) {
    if (arranging || moving || pending.size > 0 || groupMoving) return
    if (!order.length) return
    onnotice(null)
    arranging = true
    try {
      settleProjects(await reorderFolderProjects(order.map(p => p.id), order.map(p => p.version), order.map(p => p.groupId), signal()))
    } catch (e) {
      if (refused(e)) { signOut(); return }
      onnotice({ text: refusalSentence(e), bad: true })
      onreload()
    } finally { arranging = false }
  }
  function settleProjects(next: FolderProject[]) { onsettle(sortProjects(next)) }
  async function moveToGroup(project: FolderProject, groupId: string) {
    if (pending.has(project.id) || (project.groupId ?? '') === groupId) return
    pending.add(project.id); onnotice(null)
    const before = projects ?? []
    onsettle(before.map(p => p.id === project.id ? { ...p, groupId } : p))
    try {
      await setFolderProjectGroup(project.id, groupId, signal())
    } catch (e) {
      onsettle(before)
      if (refused(e)) { signOut(); return }
      onnotice({ text: refusalSentence(e), bad: true })
      onreload()
    } finally { pending.delete(project.id) }
  }

  // The saved Project folders that waited for room come in only when the person asks; the answer is said as it came.
  async function bringIn() {
    if (importing) return
    importing = true; onnotice(null)
    try {
      const answer = await importSavedProjects(signal())
      onsettle(answer.projects)
      onwaiting?.(answer.savedWaiting)
      onnotice({ text: answer.message })
    } catch (e) {
      if (refused(e)) { signOut(); return }
      onnotice({ text: refusalSentence(e), bad: true })
    } finally { importing = false }
  }
</script>

{#if rail}<ProjectRail {projects} {groups} {failed} {reporting} {running} {detail} {known} {worktrees} {savedWaiting} {chosen} busy={checking} {importing} {pending} {moving}
  {selecting} {selected} {onselecting} {ontoggle} {variant} {selectAction} {embedded} {userId} {scope} {onscope} {collapsed} {oncollapsed}
  {width} {onwidth} {onwidthcommit}
  {onnew} {startWord} onadd={(opener) => void openAdd(opener)} onmanage={(opener) => void openManage(opener)} {onchoose} onedit={openEdit} onworktrees={(project, opener) => (listing = { project, opener })}
  onremove={(project, opener) => (removing = { project, opener })} onmove={move} ondismiss={dismiss} onimport={bringIn} oncolour={colour} onkeep={keep}
  onarrange={(order) => void arrange(order)} ongroupadd={openGroupAdd} ongroupedit={openGroupEdit}
  ongroupremove={(group, opener) => (groupRemoving = { group, opener })} ongroupmove={moveGroup} ongroupcolour={colourGroup} ongroupmovebusy={groupMoving}
  onmovetogroup={(project, groupId) => void moveToGroup(project, groupId)} />{/if}
{#if managing}
  <ManageProjectsDialog projects={projects} {groups} machines={terminals ?? []} {signal} opener={managing.opener}
    onadd={(opener) => void openAdd(opener)} onedit={openEdit}
    onremove={(project, opener) => (removing = { project, opener })} oncolour={colour} onrename={rename}
    onmovetogroup={(project, groupId) => void moveToGroup(project, groupId)} onarrange={(order) => void arrange(order)}
    ongroupadd={openGroupAdd} ongroupedit={openGroupEdit}
    ongroupremove={(group, opener) => (groupRemoving = { group, opener })} ongroupcolour={colourGroup}
    ongroupsarrange={(ids, versions) => void arrangeGroups(ids, versions)}
    onsettle={settleProjects} onnotice={onnotice} onreload={onreload} onsignedout={signOut}
    onclose={() => (managing = null)} />
{/if}
{#if groupDialog}
  <ProjectGroupDialog group={groupDialog.group} busy={groupBusy} failed={groupDialog.error} onsave={(name, colour) => void saveGroup(name, colour)}
    onclose={() => { const opener = groupDialog?.opener; groupDialog = null; opener?.focus() }} />
{/if}
{#if groupRemoving}
  {@const g = groupRemoving.group}
  <ConfirmDialog title={`Remove group “${g.name}”?`} body="The group leaves the rail. Its projects stay, ungrouped, and nothing on your machines changes."
    confirmLabel="Remove group" danger onconfirm={() => { const target = g, opener = groupRemoving?.opener ?? null; groupRemoving = null; void removeGroup(target, opener) }}
    oncancel={() => { const o = groupRemoving?.opener; groupRemoving = null; o?.focus() }} />
{/if}

{#if adding && terminals}
  {@const wasEdit = !!adding.project}
  <AddProjectDialog bind:this={addDialog} machines={terminals} project={adding.project} initialHost={adding.host} opener={adding.opener} {clone} onclone={cloneStarted}
    onadded={(p) => added(p, wasEdit)} onsignedout={signOut} onclose={() => (adding = null)} />
{/if}
{#if removing?.project.cloned}
  <!-- A project reet cloned: the same confirmation, which can also delete the clone when the machine says nothing would be lost. -->
  {@const p = removing.project}
  <RemoveProjectDialog project={p} onsignedout={signOut}
    onplain={() => { const target = p, opener = removing?.opener ?? null; removing = null; void remove(target, opener) }}
    onremoved={(answer) => { const target = p, at = (projects ?? []).findIndex(x => x.id === p.id); removing = null; onnotice(null); void removed(target, at, answer) }}
    onrefused={(e) => { const opener = removing?.opener ?? null; removing = null; removeRefused(e, opener) }}
    oncancel={() => { const o = removing?.opener; removing = null; o?.focus() }} />
{:else if removing}
  {@const p = removing.project}
  <ConfirmDialog title={`Remove ${p.name} from reet?`} body={`It leaves the rail. Its sessions and any worktrees stay on ${p.machine || 'its machine'}, and the folder isn't touched.${p.onVm ? '' : ` ${projectRemovalLine(p.machine || 'its machine')}`}`}
    confirmLabel="Remove from reet" danger onconfirm={() => { const target = p, opener = removing?.opener ?? null; removing = null; void remove(target, opener) }} oncancel={() => { const o = removing?.opener; removing = null; o?.focus() }} />
{/if}
{#if losing}
  {@const l = losing}
  <ConfirmDialog title={`Remove ${l.project.name} and lose its work?`}
    body={`${l.sentence} Removing it now destroys its reet microVM and loses the work in it that never came back to ${l.folder}. It cannot be undone.`}
    confirmLabel="Remove and lose its work" danger onconfirm={() => { const target = l.project, opener = l.opener; losing = null; void remove(target, opener, true) }}
    oncancel={() => { const opener = l.opener; losing = null; opener?.focus() }} />
{/if}
{#if listing}
  <ProjectWorktrees project={listing.project} {sessions} {sessionsFailed} opener={listing.opener} onsignedout={signOut} onclose={() => (listing = null)} />
{/if}
