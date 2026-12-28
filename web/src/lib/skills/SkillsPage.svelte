<script lang="ts">
  import { onMount, tick } from 'svelte'
  import { MediaQuery, SvelteMap } from 'svelte/reactivity'
  import ConfirmDialog from '../ConfirmDialog.svelte'
  import Icon from '../Icon.svelte'
  import Skeleton from '../Skeleton.svelte'
  import ToolChoice from '../ToolChoice.svelte'
  import ToolMenu from '../ToolMenu.svelte'
  import { closeKey, rowKey, slashKey } from '../listKeys'
  import { readKept, readView, showInAddress, viewKeeper } from '../listView'
  import SkillRowView from './SkillRow.svelte'
  import CoreSkills from './CoreSkills.svelte'
  import PublishSkill from '../writing/PublishSkill.svelte'
  import { Unsure, answerLost, outcome, publishesOn } from '../writing/written'
  import NewOnMachineDialog from './NewOnMachineDialog.svelte'
  import SkillsBulkBar from './SkillsBulkBar.svelte'
  import UndoToast, { type UndoMessage } from './UndoToast.svelte'
  import { addListSkill, addListSkills, addSkill, addSkillTags, ApiError, deleteSkills, getSkillContent, loadSkillsPage, patchSkill, publishSkill, retryMachineSkills, retrySkill, setSkillStatus, skillNotice, tagSkills, undeleteSkills, UnauthorizedError, updateFromOriginal, useMachineVersion, type ListRef, type SkillRow } from '../api'
  import { deleteConfirm, focusAfterRemoval, followers, groupRows, matchesSearch, onMachines, pausedSentence, retryText, sourceTitle, syncSentence, toastText, type SkillGrouping } from './skillsPage'
  import { other, SkillsPageState, TABS, type Sort, type Tab } from './skillsState.svelte'
  import { skillsExport } from './exportFilters.svelte'

  // The Skills page: Active and Archived, one list, pruning in place. Archive, Delete and Restore never switch the tab,
  // scroll the page or open another one: the row leaves the list where it is, focus moves to the next row's button
  // (the one before when it was last, the tab when none is left), and a toast names the skill and the machines with Undo.
  // What the page holds, and how it reads and writes it, is in skillsState.svelte.ts.
  let { canWrite, accounts = false }: { canWrite: boolean; accounts?: boolean } = $props()

  type Flags = { written: boolean; noCopy: boolean }
  type Act = 'archive' | 'restore' | 'delete'
  // How often the page reads where its skills stand on the machines.
  const POLL_MS = 15000
  // The server tells the machines about a change only after its grace period (store.SkillGrace, 10 s), so an Undo
  // inside it costs them nothing; until then the machines' work does not count it. One read just after the grace
  // brings the header's line up to date without waiting for the next poll.
  const GRACE_MS = 10000
  let graceTimer: ReturnType<typeof setTimeout> | undefined
  // A change that answers after the page has gone sets no timer: nothing would clear it.
  function readAfterGrace() {
    clearTimeout(graceTimer)
    if (page.destroyed) return
    graceTimer = setTimeout(() => { void read(page.tab, true); void read(other(page.tab), true) }, GRACE_MS + 1000)
  }

  const page = new SkillsPageState()

  // The choices the list is seen with: in the address, so a view can be shared, and kept in this browser, so it is there on
  // return. The search and the tab are only in the address: the page opens on Active, with nothing hidden by an old search.
  const VIEW_KEY = 'reet-skills-view'
  const SORTS = [['name', 'Name'], ['attention', 'Needs a look first'], ['liked', 'Liked first'], ['new', 'Recently added']] as const
  const GROUPS = [['none', 'No groups'], ['tag', 'Tag'], ['list', 'List'], ['source', 'Where from']] as const
  const ROWS = [['comfortable', 'Comfortable'], ['compact', 'Compact']] as const
  const STANDS = [['bad', 'Needs a look'], ['work', 'On its way'], ['ok', 'In place'], ['off', 'Off your machines']] as const
  const FIRST_VIEW = { q: '', tab: 'active', liked: '', stand: '', tag: '', list: '', from: '', sort: 'name', group: 'none', rows: 'comfortable' }
  const keys = (pairs: readonly (readonly [string, string])[]) => pairs.map(([key]) => key)
  const begin = readView(FIRST_VIEW, { tab: ['active', 'archived'], liked: ['', 'yes'], stand: ['', ...keys(STANDS)], sort: keys(SORTS), group: keys(GROUPS), rows: keys(ROWS) }, location.search, readKept(VIEW_KEY))
  page.q = begin.q
  page.tab = begin.tab as Tab
  page.onlyLiked = begin.liked === 'yes'
  page.standFilter = begin.stand as typeof page.standFilter
  page.tagFilter = begin.tag
  page.listFilter = begin.list
  page.sourceFilter = begin.from
  page.sort = begin.sort as Sort
  let grouping = $state(begin.group as SkillGrouping)
  let rowSize = $state(begin.rows)
  const view = $derived({
    q: page.q, tab: page.tab as string, liked: page.onlyLiked ? 'yes' : '', stand: page.standFilter as string, tag: page.tagFilter, list: page.listFilter, from: page.sourceFilter,
    sort: page.sort as string, group: grouping as string, rows: rowSize,
  })
  const keep = viewKeeper(VIEW_KEY, FIRST_VIEW, ['q', 'tab'])
  $effect(() => {
    const now = view
    keep(now)
    const timer = setTimeout(() => showInAddress(FIRST_VIEW, now), 250)
    return () => clearTimeout(timer)
  })
  // The filters that are on, each with what lets go of it.
  const using = $derived([
    page.onlyLiked && { text: 'Liked', off: () => (page.onlyLiked = false) },
    page.standFilter && { text: STANDS.find(([key]) => key === page.standFilter)?.[1] ?? '', off: () => (page.standFilter = '') },
    page.tagFilter && { text: `Tag: ${page.tagFilter}`, off: () => (page.tagFilter = '') },
    page.listFilter && { text: `List: ${page.lists.find(l => String(l.id) === page.listFilter)?.name ?? 'unknown'}`, off: () => (page.listFilter = '') },
    page.sourceFilter && { text: sourceTitle(page.sourceFilter), off: () => (page.sourceFilter = '') },
  ].filter(item => !!item))
  const groups = $derived(groupRows(page.shown, grouping))
  // Each skill once, in the order the page lists it: where focus goes when a row leaves.
  const shownOrder = () => [...new Set(groups.flatMap(group => group.rows.map(row => row.id)))]

  let selecting = $state(false)
  let selected = $state<string[]>([])
  // The open row, by its place in the list: a skill under two headings has two rows.
  let openAt = $state('')
  const placeOf = (group: string, id: string) => (grouping === 'none' ? id : `${group} ${id}`)
  const openRow = $derived(groups.flatMap(group => group.rows.map(row => ({ row, at: placeOf(group.key, row.id) }))).find(item => item.at === openAt)?.row)
  const wide = new MediaQuery('min-width: 1200px')
  let searchEl = $state<HTMLInputElement>()
  function pageKeys(event: KeyboardEvent) {
    if (closeKey(event)) {
      if (openRow && (event.target === document.body || listEl?.contains(event.target as Node))) closeRow()
      return
    }
    const to = rowKey(event, listEl, searchEl)
    if (to && wide.current && openRow) openAt = to.dataset.row!
  }
  function closeRow() {
    const at = openAt
    openAt = ''
    void tick().then(() => focusQuietly(listEl?.querySelector<HTMLElement>(`[data-row="${CSS.escape(at)}"]`)))
  }

  let addInput = $state('')
  let adding = $state(false)
  let addingBuiltin = $state('')
  let addError = $state('')
  let addEl = $state<HTMLInputElement>()

  type Ask = { title: string; body: string; rows: SkillRow[]; flags: Flags; order: string[] }
  let ask = $state<Ask | null>(null)
  let reviewOpen = $state(false)

  let toast = $state<UndoMessage | null>(null)
  let toastSeq = 0

  let listEl = $state<HTMLElement>()
  let reviewEl = $state<HTMLButtonElement>()
  let tabEls = $state<Record<Tab, HTMLButtonElement | undefined>>({ active: undefined, archived: undefined })
  // Rows with a change on its way, and which: their buttons say so, and a second press on the same row sends nothing.
  const pending = new SvelteMap<string, Act>()

  // The machines that need a look and what the rest are doing, as the server counts it over every skill: a deleted one
  // still coming off has left the list but not the machines.
  // A paused machine is left alone, and said so beside the rest; "No machine follows your library" only when none would.
  const paused = $derived(pausedSentence(page.work))
  const sync = $derived.by(() => {
    const work = page.work
    const stuck = !!(work.needsUpdate || work.needsNewerController)
    if (!work.failed && !work.updating && !stuck && page.machines === 0) return paused ? { text: paused, tone: 'off' } : { text: 'No machine follows your library', tone: 'off' }
    const main = syncSentence(work)
    const text = paused ? `${main}${/[.…]$/.test(main) ? '' : '.'} ${paused}` : main
    return { text, tone: work.failed || stuck ? 'bad' : work.updating ? 'work' : 'ok' }
  })

  const lede = $derived('Everything Active goes on each machine that follows your library. Archive a skill to keep it here and off those machines. Delete it to remove it from reet.'
    + (paused ? ` ${paused.slice(0, -1)}, so reet leaves ${(page.work.paused ?? 0) > 1 ? 'their' : 'its'} skills as they are.` : ''))

  const newHosts = $derived([...new Set(page.newOnMachines.flatMap(n => n.copies.map(c => c.host)))])
  const newWhere = $derived(newHosts.length === 1 ? newHosts[0] : newHosts.length === 2 ? `${newHosts[0]} and ${newHosts[1]}` : `${newHosts.length} machines`)
  const newTitle = $derived(`${page.newOnMachines.length === 1 ? '1 new skill' : `${page.newOnMachines.length} new skills`} turned up on ${newWhere}`)

  const noticeText = $derived.by(() => {
    const notice = page.notice
    if (!notice) return ''
    const parts: string[] = []
    if (notice.parked) parts.push(notice.parked === 1 ? '1 Parked skill is now Archived and came off your machines.' : `${notice.parked} Parked skills are now Archived and came off your machines.`)
    if (notice.removed) parts.push(notice.removed === 1 ? 'The skill you removed before the upgrade is here too.' : `The ${notice.removed} you removed before the upgrade are here too.`)
    return parts.join(' ')
  })

  const archivedMatch = $derived(page.tab === 'active' && !page.filterCount && !!page.q.trim()
    && !page.shown.length && page.held.archived?.some(row => matchesSearch(row, page.q)))
  const emptyText = $derived(page.filtering
    ? page.q.trim() ? `Nowt matches “${page.q.trim()}”.` : 'Nowt matches these filters.'
    : page.tab === 'archived' ? 'Nowt archived. Archive a skill to take it off your machines and keep it here.'
    : !canWrite ? 'Nowt active yet. This account can view skills but not add them.'
    : page.counts.archived ? 'Nowt active. Everything is in Archived. Restore a skill to make it Active again, or paste a link above to add one.'
    : 'Nowt active. Paste a skill link above to get cracking.')

  const read = (status: Tab, quiet = false) => page.read(status, quiet)
  const write = <T,>(fn: () => Promise<T>) => page.write(fn)
  const fail = (e: unknown) => page.fail(e)

  // The server keeps a deleted skill for Undo for a minute (store.SkillUndoWindow); a Delete's toast closes a little
  // before, counted from when the page heard the delete went through.
  const DELETE_UNDO_MS = 55000
  function say(text: string, undo?: () => Promise<void>, undoFor?: number) {
    const id = ++toastSeq
    toast = { id, text, undoFor, undo: undo && (async () => {
      toast = null
      try { await undo() } catch (e) { fail(e) }
    }) }
  }

  // Without machines the toast says only what changed.
  function pruneText(action: 'archived' | 'deleted' | 'restored', names: string[], onMachines: boolean): string {
    const text = toastText(action, names, page.machines)
    return onMachines && page.machines > 0 ? text : text.split(' · ')[0]
  }

  const rowEl = (id: string) => listEl?.querySelector<HTMLElement>(`[data-skill="${CSS.escape(id)}"]`) ?? null
  // Focus moves without scrolling: the page stays exactly where it was.
  function focusQuietly(el: HTMLElement | null | undefined) { el?.focus({ preventScroll: true }) }
  async function refocus(order: string[], removed: string[], act: Act) {
    await tick()
    const id = focusAfterRemoval(order, removed)
    const row = id ? rowEl(id) : null
    focusQuietly(row?.querySelector<HTMLElement>(`[data-act="${act}"]`) ?? row?.querySelector<HTMLElement>('[data-act]') ?? tabEls[page.tab])
  }
  // After an Undo: the row it brought back, or the tab when that row is on the other one.
  async function focusRow(id: string, act: Act) {
    await tick()
    const row = rowEl(id)
    focusQuietly(row?.querySelector<HTMLElement>(`[data-act="${act}"]`) ?? row?.querySelector<HTMLElement>('[data-act]') ?? tabEls[page.tab])
  }
  // After a Delete, focus lands on the next row's Archive or Restore, never its Delete: pressing Enter again must not
  // delete that one too.
  const keepAct = (): Act => (page.tab === 'active' ? 'archive' : 'restore')

  function endSelecting() {
    selecting = false
    selected = []
  }

  function claim(ids: string[], act: Act): boolean {
    if (ids.some(id => pending.has(id))) return false
    for (const id of ids) pending.set(id, act)
    return true
  }
  function release(ids: string[]) { for (const id of ids) pending.delete(id) }

  // The rows leave the tab in view for the other one.
  async function move(ids: string[], to: Tab) {
    const from = page.tab
    const leaves = to !== from
    await page.writePage(() => setSkillStatus(ids, to, from), from, leaves ? ids : [])
    if (leaves && openRow && ids.includes(openRow.id)) openAt = ''
    void read(other(from), true)
    readAfterGrace()
  }

  // Archive (to archived) or Restore (to active), one row or the selection.
  async function changeStatus(targets: SkillRow[], to: Tab, act: 'archive' | 'restore') {
    const ids = targets.map(r => r.id)
    if (!ids.length || !claim(ids, act)) return
    const names = targets.map(r => r.name), from = page.tab, order = shownOrder()
    try {
      await move(ids, to)
    } catch (e) {
      fail(e)
      return
    } finally {
      release(ids)
    }
    endSelecting()
    await refocus(order, ids, act)
    say(pruneText(to === 'archived' ? 'archived' : 'restored', names, true), async () => {
      // The rows go back to the tab they left: off the one in view when that is the other tab.
      const tab = page.tab
      page.release(ids)
      await page.writePage(() => setSkillStatus(ids, from, tab), tab, tab === from ? [] : ids)
      readAfterGrace()
      void read(other(tab), true)
      await focusRow(ids[0], act)
    })
  }

  // Delete asks first only when deleteConfirm says so: a skill you wrote, or one reet has no copy of.
  function askDelete(targets: SkillRow[]) {
    if (!targets.length) return
    const order = shownOrder()
    const dialog = deleteConfirm(targets)
    if (!dialog) {
      void remove(targets, { written: false, noCopy: false }, order)
      return
    }
    ask = { title: dialog.title, body: dialog.body, rows: targets, flags: { written: dialog.writtenConfirmed, noCopy: dialog.noCopyConfirmed }, order }
  }

  async function remove(targets: SkillRow[], flags: Flags, order: string[]) {
    const ids = targets.map(r => r.id)
    if (!claim(ids, 'delete')) return
    const names = targets.map(r => r.name), from = page.tab
    try {
      await page.write(() => deleteSkills(ids, { writtenConfirmed: flags.written, noCopyConfirmed: flags.noCopy }), () => page.takeOff(from, ids), { shared: true })
    } catch (e) {
      // The server knows better than the page: it refused a skill you wrote, or one reet has no copy of. The same
      // dialog asks, and the delete goes again with that flag only once the person agrees. A refusal for a flag already
      // sent is not asked again.
      const code = e instanceof ApiError && e.status === 409 ? e.code : ''
      if ((code === 'written' && !flags.written) || (code === 'no-copy' && !flags.noCopy)) {
        const named = new Set((e as ApiError).names)
        const marked = targets.map(r => !named.has(r.name) ? r : code === 'written' ? { ...r, yours: true } : { ...r, hasCopy: false })
        const dialog = deleteConfirm(marked)
        if (dialog) {
          ask = { title: dialog.title, body: dialog.body, rows: marked, flags: { written: flags.written || dialog.writtenConfirmed, noCopy: flags.noCopy || dialog.noCopyConfirmed }, order }
          return
        }
      }
      fail(e)
      return
    } finally {
      release(ids)
    }
    page.counts = { ...page.counts, [from]: Math.max(0, page.counts[from] - ids.length) }
    // The delete answers with no page: read it now for the counts, and again once the grace is over, when the machines
    // start taking it off and their work counts it.
    void read(from, true)
    readAfterGrace()
    endSelecting()
    if (openRow && ids.includes(openRow.id)) openAt = ''
    await refocus(order, ids, keepAct())
    say(pruneText('deleted', names, targets.some(onMachines)), async () => {
      // The undelete answers with no page: its tab is read again once no write is on its way, and focus waits for that,
      // so it lands on the row brought back even when another change was on its way.
      const tab = page.tab
      page.release(ids)
      await page.write(() => undeleteSkills(ids), () => page.markStale(tab), { shared: true })
      await page.settled()
      readAfterGrace()
      void read(other(tab), true)
      await focusRow(ids[0], keepAct())
    }, DELETE_UNDO_MS)
  }

  async function retry(row: SkillRow, withoutBlocked = false) {
    if (row.health.state === 'failed') return retryOnMachines(row)
    try {
      const retried = await write(() => retrySkill(row.id, withoutBlocked))
      // Only a skill the server cleared is tried again now; otherwise it is on its way already.
      const trying = withoutBlocked ? `Copying ${row.name} without the files reet will not copy.` : `Trying ${row.name} again.`
      say(retried > 0 ? trying : `${row.name} is already being tried again.`)
      void read(page.tab)
    } catch (e) {
      fail(e)
    }
  }

  // A failure on a machine: each machine it failed on is asked to try it again on its next poll.
  async function retryOnMachines(row: SkillRow) {
    const failed = row.health.machines.filter(m => m.state === 'failed' && m.agentId)
    if (!failed.length) return
    // Each machine is asked on its own: one that refuses does not hide that the others were asked.
    let results: PromiseSettledResult<string[]>[]
    try {
      results = await write(() => Promise.allSettled(failed.map(m => retryMachineSkills(m.agentId!, [row.name]))))
    } catch (e) {
      fail(e)
      return
    }
    const signedOut = results.find(r => r.status === 'rejected' && r.reason instanceof UnauthorizedError) as PromiseRejectedResult | undefined
    if (signedOut) return fail(signedOut.reason)
    const asked = failed.filter((_, i) => results[i].status === 'fulfilled').map(m => m.host)
    const refused = failed.flatMap((m, i) => {
      const r = results[i]
      return r.status === 'rejected' ? [`Couldn't ask ${m.host}: ${r.reason instanceof Error ? r.reason.message : String(r.reason)}`] : []
    })
    if (!asked.length) {
      fail(new Error(refused.join(' ')))
      return
    }
    say([retryText(row.name, asked), ...refused].join(' '))
    void read(page.tab, true)
  }

  // The heart shows the change at once; an older change's answer landing meanwhile does not undo it (writeRow).
  async function like(row: SkillRow) {
    const liked = !row.liked
    try {
      await page.writeRow(row.id, { liked }, { liked: !liked }, () => patchSkill(row.shelfId, { liked }))
    } catch (e) {
      fail(e)
    }
  }

  // Notes show at once, as the heart does; a failure puts them back and says why.
  async function saveNotes(row: SkillRow, notes: string) {
    try {
      await page.writeRow(row.id, { notes }, { notes: row.notes }, () => patchSkill(row.shelfId, { notes }))
      say(notes ? `Saved the note on ${row.name}.` : `Cleared the note on ${row.name}.`)
    } catch (e) {
      fail(e)
      throw e
    }
  }

  // The opened row's writes. Each says what happened, and hands a refusal back to the row, which shows it beside what
  // was pressed; an ended sign-in goes to the page. None of them changes what the rest of the app lists.
  function refuse(e: unknown): never {
    if (e instanceof UnauthorizedError) fail(e)
    throw e
  }
  async function tag(row: SkillRow, name: string) {
    try {
      const skill = await write(() => addSkillTags(row.shelfId, [name], []))
      const tags = skill.tags ?? [...row.tags, { id: -Date.now(), name }]
      page.setRow(row.id, { tags })
      say(`Sorted. Tagged ${row.name} with ${name}.`)
    } catch (e) {
      refuse(e)
    }
  }
  async function addToList(row: SkillRow, list: ListRef) {
    try {
      await write(() => addListSkill(list.id, { id: row.shelfId }))
      page.setRow(row.id, { lists: [...row.lists.filter(l => l.id !== list.id), list] })
      say(`Sorted. Added ${row.name} to ${list.name}.`)
    } catch (e) {
      refuse(e)
    }
  }
  async function setPublic(row: SkillRow, isPublic: boolean) {
    const out = await write(() => publishSkill(row.id, isPublic))
    page.setRow(row.id, { published: out.published, publicUrl: out.publicUrl || undefined })
    return out
  }
  // What was published, by its address: it may have been renamed somewhere else since this page read it.
  const publicName = (row: SkillRow, url = '') => url.split('/').pop() || row.name
  async function publish(row: SkillRow, isPublic: boolean) {
    try {
      const out = await setPublic(row, isPublic)
      say(out.published ? `Published ${publicName(row, out.publicUrl)}. Anyone can install it from its public page.` : `${row.name} is private again. Its public page is gone.`)
    } catch (e) {
      if (!isPublic || !(e instanceof ApiError) || e.code !== 'username-needed') refuse(e)
      const files = await getSkillContent(row.id).then(({ files }) => files.filter(file => file.path !== 'SKILL.md').length, () => null)
      await new Promise<void>(done => { publishing = { row, files, username: '', on: publishesOn(row.status, row.shelfId), unsure: false, el: rowEl(row.id), order: shownOrder(), done } })
    }
  }
  // Publishing without a username: the dialog of Write a skill asks for one, and the row has its answer once that is closed.
  // `on` is how its switch stands, and `unsure` that nobody knows whether the last press published the skill.
  let publishing = $state.raw<{ row: SkillRow; files: number | null; username: string; on: boolean; unsure: boolean; el: HTMLElement | null; order: string[]; done: () => void } | null>(null)
  async function closePublish(text = '') {
    const { row, unsure, el, order, done } = publishing!
    publishing = null
    done()
    if (unsure) {
      text = `reet could not be reached, so ${row.name} may or may not be published. This page shows which once reet answers.`
      for (const { id } of TABS) void read(id, true)
    }
    if (text) say(text)
    await tick()
    // The row has the focus back by itself, unless it went to the other tab, or went and came back.
    const now = rowEl(row.id)
    if (!now) await refocus(order, [row.id], keepAct())
    else if (now !== el) await focusRow(row.id, keepAct())
  }
  // After a change that failed: the row, when reet has it as asked all the same. Throws why it does not, or Unsure when nobody
  // knows, be it of this press or of the one before.
  async function madeAnyway(e: unknown, id: string, made: (row: SkillRow) => boolean) {
    const pages = await Promise.all(TABS.map(t => loadSkillsPage(t.id))).catch(() => { throw answerLost(e) || publishing?.unsure ? new Unsure() : e })
    const row = pages.flatMap(({ skills }) => skills).find(row => row.id === id)
    if (!row || !made(row)) throw e
    return row
  }
  async function publishAs(on: boolean) {
    const { row } = publishing!, status = on ? 'active' : 'archived'
    // Public first, so a refusal leaves the machines as they are: they follow these same files already.
    let name: string
    try {
      const { publicUrl } = await setPublic(row, true).catch(async e => {
        const now = await madeAnyway(e, row.id, now => now.published)
        page.setRow(row.id, { published: now.published, publicUrl: now.publicUrl })
        return now
      })
      name = publicName(row, publicUrl)
    } catch (e) {
      publishing = { ...publishing!, unsure: e instanceof Unsure }
      throw new Error(outcome(e, 'This skill was not published', 'this skill may or may not be published. Try again to find out.'))
    }
    publishing = { ...publishing!, unsure: false }
    let more = status === row.status ? 'Anyone can install it from its public page.'
      : on ? (page.machines ? 'It is on its way to your machines too.' : 'It is Active now too.')
      : page.machines ? 'It is coming off your machines.' : 'It is Archived now.'
    // Said whatever the row says: it may have been moved somewhere else since the dialog opened.
    try {
      await move([row.id], status).catch(async e => {
        await madeAnyway(e, row.id, now => now.status === status)
        if (status !== page.tab) openAt = ''
        await Promise.all(TABS.map(t => read(t.id, true)))
      })
    } catch (e) { more = outcome(e, `It could not be ${on ? 'put on' : 'taken off'} your machines`, 'it may or may not be on your machines.') }
    await closePublish(`Published ${name}. ${more}`)
  }
  async function useVersion(row: SkillRow) {
    const from = row.editedOn
    if (!from) return
    try {
      const out = await write(() => useMachineVersion(row.id, from.agentId))
      if (out.publicProblem) page.setRow(row.id, { publicProblem: out.publicProblem })
      say(`Asked ${from.host} for its version of ${row.name}. It goes to machines that follow your library once it arrives.`)
      readUntilLanded(row.id, from.agentId)
    } catch (e) {
      refuse(e)
    }
  }
  // Use this version asks the machine for its copy, which lands a little later. The page reads itself again soon after,
  // and then less often, until the row no longer says that machine's edit was put back (or two minutes have passed),
  // rather than leave it to the next poll.
  let landTimer: ReturnType<typeof setTimeout> | undefined
  function readUntilLanded(id: string, agentId: string) {
    clearTimeout(landTimer)
    let wait = 2000, waited = 0
    const next = () => {
      if (page.destroyed) return
      landTimer = setTimeout(async () => {
        waited += wait
        await read(page.tab, true)
        const edited = page.shown.find(r => r.id === id)?.editedOn?.agentId === agentId
        if (edited && waited < 120000) {
          wait = Math.min(wait * 2, 30000)
          next()
        }
      }, wait)
    }
    next()
  }
  async function updateOriginal(row: SkillRow, digest: string, revision: string) {
    let updated: boolean
    try {
      const out = await write(() => updateFromOriginal(row.id, digest, revision))
      updated = out.updated
      // A public page that could not follow says so on the row at once, before the page is read again.
      page.setRow(row.id, { publicProblem: out.publicProblem })
    } catch (e) {
      refuse(e)
    }
    say(updated ? (page.machines ? `Updated ${row.name} from its original · going to machines that follow your library` : `Updated ${row.name} from its original.`) : `${row.name} already matches its original.`)
    void read(page.tab, true)
  }

  const selectedRows = () => page.shown.filter(r => selected.includes(r.id))
  function pick(row: SkillRow, on: boolean) {
    selected = on ? [...new Set([...selected, row.id])] : selected.filter(id => id !== row.id)
  }
  function toggleSelecting() {
    if (selecting) endSelecting()
    else selecting = true
  }

  async function bulkTag(name: string) {
    const targets = selectedRows()
    const shelfIds = targets.map(r => r.shelfId).filter(Boolean)
    if (!name || !shelfIds.length) return
    try {
      await write(() => tagSkills(shelfIds, [name], []))
      say(`Sorted. Tagged ${shelfIds.length === 1 ? targets.find(r => r.shelfId)!.name : `${shelfIds.length} skills`} with ${name}.`)
      endSelecting()
      await read(page.tab)
      void read(other(page.tab), true)
    } catch (err) {
      fail(err)
    }
  }

  // A hundred at a time is the server's limit. A skill it refuses is named with its reason and the rest still go on.
  async function bulkList(list: ListRef) {
    const targets = selectedRows().filter(r => r.shelfId)
    if (!targets.length) return
    try {
      const results: Awaited<ReturnType<typeof addListSkills>>['results'] = []
      for (let i = 0; i < targets.length; i += 100) results.push(...(await write(() => addListSkills(list.id, targets.slice(i, i + 100).map(r => r.shelfId)))).results)
      const refused = targets.flatMap((r, i) => results[i]?.ok ? [] : [`${r.name}: ${results[i]?.message ?? 'no answer'}`])
      const added = targets.filter((_, i) => results[i]?.ok)
      for (const r of added) page.setRow(r.id, { lists: [...r.lists.filter(l => l.id !== list.id), list] })
      const failed = refused.length ? `Not added: ${refused.join('. ')}.` : ''
      if (!added.length) return fail(new Error(failed))
      say([`Sorted. Added ${added.length === 1 ? added[0].name : `${added.length} skills`} to ${list.name}.`, failed].filter(Boolean).join(' '))
      endSelecting()
    } catch (err) {
      fail(err)
    }
  }

  function friendlyAddError(e: unknown): string {
    const text = e instanceof Error ? e.message : String(e)
    if (text.toLowerCase().includes('expected a skills.sh')) {
      return "That doesn't look like a skill yet. Paste a skills.sh link like skills.sh/anthropics/skills/pdf, or an npx skills add command."
    }
    return text
  }

  async function add(value: string, builtin = false) {
    if (!value || adding) return
    adding = true
    addingBuiltin = builtin ? value : ''
    addError = ''
    try {
      const added = await page.write(() => addSkill(value), undefined, { shared: true })
      if (!builtin) addInput = ''
      say(!added.created && added.status === 'archived' ? `${added.name} is in your library as Archived. Restore it to put it on machines that follow your library.`
        : !added.created ? `${added.name} is already in your library.`
        : page.machines ? `Added ${added.name} · going to machines that follow your library` : `Added ${added.name} to your library.`)
      await read(page.tab)
      void read(other(page.tab), true)
    } catch (err) {
      if (builtin || err instanceof UnauthorizedError) return fail(err)
      addError = friendlyAddError(err)
      await tick()
      addEl?.focus()
      addEl?.select()
    } finally {
      adding = false
      addingBuiltin = ''
    }
  }

  async function restoreParked() {
    const parked = (page.held.archived ?? []).filter(r => r.upgradedFrom === 'parked')
    const ids = parked.map(r => r.id)
    try {
      await page.write(() => skillNotice('restore-parked'), () => page.takeOff('archived', ids), { shared: true })
    } catch (e) {
      fail(e)
      return
    }
    page.notice = null
    await read(page.tab)
    void read(other(page.tab), true)
    readAfterGrace()
    focusQuietly(tabEls[page.tab])
    if (!parked.length) return
    say(pruneText('restored', parked.map(r => r.name), true), async () => {
      const tab = page.tab
      page.release(ids)
      await page.writePage(() => setSkillStatus(ids, 'archived', tab), tab, tab === 'archived' ? [] : ids)
      readAfterGrace()
      void read(other(tab), true)
    })
  }

  async function dismissNotice() {
    try {
      await write(() => skillNotice('dismiss'))
      page.notice = null
      focusQuietly(tabEls[page.tab])
    } catch (e) {
      fail(e)
    }
  }

  function choose(next: Tab) {
    if (next === page.tab) return
    page.tab = next
    selected = []
    openAt = ''
    void read(next)
  }
  // The tabs follow the arrow keys, Home and End, as tabs do.
  function tabKeys(e: KeyboardEvent) {
    const order = TABS.map(t => t.id)
    const at = order.indexOf(page.tab)
    const step = e.key === 'ArrowRight' ? 1 : e.key === 'ArrowLeft' ? order.length - 1 : 0
    const to = step ? order[(at + step) % order.length] : e.key === 'Home' ? order[0] : e.key === 'End' ? order[order.length - 1] : null
    if (!to) return
    e.preventDefault()
    choose(to)
    tabEls[to]?.focus()
  }

  // Library tools' Markdown and CSV export follows what the page shows.
  $effect(() => {
    const tag = page.everyRow.flatMap(r => r.tags).find(t => t.name === page.tagFilter)
    skillsExport.stage = page.tab
    skillsExport.tab = page.onlyLiked ? 'liked' : 'all'
    skillsExport.q = page.q.trim()
    skillsExport.tags = tag ? [tag.id] : []
  })

  // A filter that hides rows lets go of them.
  $effect(() => {
    void [page.q, page.onlyLiked, page.tagFilter, page.listFilter, page.standFilter, page.sourceFilter]
    selected = []
  })
  // So does a read that no longer lists a selected row (deleted on another device, say): the bar counts and sends only
  // what the list shows.
  $effect(() => {
    const shown = new Set(page.shown.map(r => r.id))
    const kept = selected.filter(id => shown.has(id))
    if (kept.length !== selected.length) selected = kept
  })

  // A Jump result opens this page with ?skill=<id>: the row is brought into view once, and marked for a moment.
  async function flash(id: string) {
    await tick()
    const el = rowEl(id)
    if (!el) return
    const reduced = window.matchMedia('(prefers-reduced-motion: reduce)').matches
    el.scrollIntoView({ behavior: reduced ? 'auto' : 'smooth', block: 'center' })
    el.classList.remove('flash')
    void el.offsetWidth
    el.classList.add('flash')
    setTimeout(() => el.classList.remove('flash'), 2000)
  }

  async function start() {
    const params = new URLSearchParams(location.search)
    const jump = params.get('skill') ?? ''
    if (jump) {
      // The jump is spent once read: a reload or a shared link lands on the page, not on this row again.
      params.delete('skill')
      const rest = params.toString()
      history.replaceState(history.state, '', `${location.pathname}${rest ? `?${rest}` : ''}${location.hash}`)
    }
    const first = page.tab
    await read(first)
    page.loaded = true
    const rest = read(other(first), true)
    if (jump) {
      const match = (list: SkillRow[] | null) => list?.find(r => r.id === jump || r.shelfId === jump)
      let found = match(page.held[first])
      if (!found) {
        await rest
        found = match(page.held[other(first)])
        if (found) page.tab = other(first)
      }
      if (found) {
        // The person asked for this skill, so filters that hide it are let go of.
        if (!page.shown.some(r => r.id === found.id)) page.clearFilters()
        await flash(found.id)
      }
    }
    // Home's Waiting for you links to ?review=new.
    if (params.get('review') === 'new') {
      params.delete('review')
      const rest = params.toString()
      window.history.replaceState(window.history.state, '', `${location.pathname}${rest ? `?${rest}` : ''}${location.hash}`)
      if (canWrite && page.newOnMachines.length) reviewOpen = true
    }
  }

  onMount(() => {
    void start()
    const poll = setInterval(() => {
      if (!page.loaded || page.writing || ask || reviewOpen || document.visibilityState !== 'visible') return
      page.poll()
    }, POLL_MS)
    // Another part of the app changed the library. A change this page made itself is already on it.
    const changed = (e: Event) => { if (page.own(e)) return; void read(page.tab, true); void read(other(page.tab), true) }
    window.addEventListener('reet-shelf-changed', changed)
    return () => {
      page.destroyed = true
      clearInterval(poll)
      clearTimeout(graceTimer)
      clearTimeout(landTimer)
      window.removeEventListener('reet-shelf-changed', changed)
    }
  })
</script>

<svelte:window onkeydowncapture={(event) => slashKey(event, searchEl)} onkeydown={pageKeys} />

<div class="skills-page" class:selecting>
  <header class="head">
    <div class="copy">
      <p class="eyebrow">EY UP. YOUR SKILLS.</p>
      <h1>Skills<span aria-hidden="true">.</span></h1>
      <p class="lede">{lede}</p>
    </div>
    <div class="side">
      <!-- The Sync page reads the machines as this line does: one row each, with what failed and a Retry. -->
      {#if page.readOk}<a class="sync-chip" href="/sync" data-tone={sync.tone}><span class="dot" aria-hidden="true"></span>{sync.text}</a>{/if}
      {#if canWrite}
        <form class="add" onsubmit={e => { e.preventDefault(); void add(addInput.trim()) }} aria-busy={adding}>
          <label class="vh" for="add-skill">Add a skill</label>
          <input id="add-skill" bind:this={addEl} bind:value={addInput} type="text" autocomplete="off" placeholder="Paste a skills.sh link or npx command"
            aria-invalid={addError ? 'true' : undefined} aria-describedby={addError ? 'add-skill-error' : undefined} />
          <button type="submit" class="btn primary" disabled={adding || !addInput.trim()} aria-busy={adding}>{adding && !addingBuiltin ? 'Adding…' : 'Add'}</button>
          <a class="btn" href="/hosting">Write a skill</a>
        </form>
        {#if addError}<p class="add-error" id="add-skill-error" role="alert">{addError}</p>{/if}
      {/if}
    </div>
  </header>

  {#if page.error}<p class="problem" role="alert">{page.error}</p>{/if}

  {#if canWrite && page.newOnMachines.length}
    <section class="new" aria-label="New on a machine">
      <svg class="mark" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true"><circle cx="12" cy="12" r="9"></circle><path d="M12 7.5v5.5M12 16.5v.01"></path></svg>
      <div class="new-copy">
        <strong>{newTitle}</strong>
        <span>{page.newOnMachines.map(n => n.name).join(', ')}. {newHosts.length === 1 ? `They stay on ${newHosts[0]} only until you keep or archive them.` : 'They stay where they are until you keep or archive them.'}</span>
      </div>
      <button type="button" class="btn primary" bind:this={reviewEl} onclick={() => (reviewOpen = true)}>Review</button>
    </section>
  {/if}

  <div class="tools">
    <div class="toolbar">
      <div class="tabs" role="tablist" aria-label="Skill state">
        {#each TABS as t (t.id)}
          <button type="button" role="tab" id={`skills-tab-${t.id}`} class="tab" aria-selected={page.tab === t.id} aria-controls="skills-panel" tabindex={page.tab === t.id ? 0 : -1}
            bind:this={tabEls[t.id]} onclick={() => choose(t.id)} onkeydown={tabKeys}>{t.label}{#if page.readOk}{' '}<small>{page.counts[t.id]}</small>{/if}</button>
        {/each}
      </div>
      <div class="find" role="group" aria-label="Find skills">
        <div class="search">
          <Icon name="search" size={18} />
          <input type="search" aria-label="Search skills" placeholder={page.tab === 'active' ? 'Search library and built-ins' : 'Search archived skills'} bind:this={searchEl} bind:value={page.q} />
        </div>
        <ToolMenu label="Filters" icon="filter" count={page.filterCount}>
          <button type="button" class="btn liked" aria-pressed={page.onlyLiked} onclick={() => (page.onlyLiked = !page.onlyLiked)}>
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linejoin="round" aria-hidden="true"><path d="M12 20s-7-4.4-7-10a4 4 0 0 1 7-2.6A4 4 0 0 1 19 10c0 5.6-7 10-7 10z"></path></svg>Liked
          </button>
          <label class="choice">On your machines<select bind:value={page.standFilter}>
            <option value="">Any</option>
            {#each STANDS as [key, text] (key)}<option value={key}>{text}</option>{/each}
          </select></label>
          {#if page.tagNames.length || page.tagFilter}
            <label class="choice">Tag<select bind:value={page.tagFilter}>
              <option value="">All tags</option>
              {#each page.tagNames as name (name)}<option value={name}>{name}</option>{/each}
            </select></label>
          {/if}
          {#if page.lists.length || page.listFilter}
            <label class="choice">List<select bind:value={page.listFilter}>
              <option value="">All lists</option>
              {#each page.lists as list (list.id)}<option value={String(list.id)}>{list.name}</option>{/each}
            </select></label>
          {/if}
          {#if page.sources.length > 1 || page.sourceFilter}
            <label class="choice">Where from<select bind:value={page.sourceFilter}>
              <option value="">Anywhere</option>
              {#each page.sources as source (source)}<option value={source}>{sourceTitle(source)}</option>{/each}
            </select></label>
          {/if}
        </ToolMenu>
        <ToolMenu label="View" icon="sliders" count={Number(page.sort !== 'name') + Number(grouping !== 'none') + Number(rowSize !== 'comfortable')}>
          <div class="view-choices">
            <ToolChoice label="Sort by" options={SORTS} bind:value={() => page.sort, value => (page.sort = value as Sort)} />
            <ToolChoice label="Group by" options={GROUPS} bind:value={() => grouping, value => (grouping = value as SkillGrouping)} />
          </div>
          <ToolChoice label="Rows" options={ROWS} bind:value={rowSize} />
          <p class="keys"><kbd>/</kbd> search, <kbd>↑</kbd> <kbd>↓</kbd> move, <kbd>Enter</kbd> open, <kbd>Esc</kbd> close</p>
        </ToolMenu>
        {#if canWrite}<button type="button" class="btn pick-mode" aria-pressed={selecting} onclick={toggleSelecting}>Select</button>{/if}
      </div>
    </div>
    {#if using.length}
      <div class="using" role="group" aria-label="Filters in use">
        {#each using as item (item.text)}<button type="button" class="chip" aria-label={`Stop filtering by ${item.text}`} onclick={item.off}>{item.text}<Icon name="x" size={14} /></button>{/each}
        {#if using.length > 1}<button type="button" class="clear" onclick={() => page.clearFilters()}>Clear all</button>{/if}
      </div>
    {/if}
    {#if selecting && page.shown.length}
      <label class="pick-all"><input type="checkbox" checked={selected.length === page.shown.length} indeterminate={selected.length > 0 && selected.length < page.shown.length}
        onchange={e => (selected = e.currentTarget.checked ? page.shown.map(r => r.id) : [])} />Select all {page.shown.length}</label>
    {/if}
  </div>

  {#if page.tab === 'archived' && page.notice && noticeText && canWrite}
    <section class="notice" aria-label="Upgrade">
      <p>{noticeText}</p>
      {#if page.notice.parked}<button type="button" class="btn" onclick={restoreParked}>Restore the Parked ones</button>{/if}
      <button type="button" class="btn quiet" onclick={dismissNotice}>Got it</button>
    </section>
  {/if}

  <div class="panel split" id="skills-panel" role="tabpanel" aria-labelledby={`skills-tab-${page.tab}`}>
    {#if page.held[page.tab] === null}
      {#if !page.error}<div class="card"><Skeleton label="Loading your skills" shape="rows" count={4} /></div>{/if}
    {:else if page.shown.length}
      <div class="lists" class:compact={rowSize === 'compact'} bind:this={listEl}>
        {#each groups as group (group.key)}
          {#if grouping !== 'none'}<h2 class="group">{group.title} <small>{group.rows.length}</small></h2>{/if}
          <ul class="card" aria-label={grouping !== 'none' ? group.title : page.tab === 'active' ? 'Active skills' : 'Archived skills'}>
            {#each group.rows as row (row.id)}
              {@const place = placeOf(group.key, row.id)}
              <SkillRowView {row} {place} {selecting} selected={selected.includes(row.id)} open={openAt === place} machines={page.machines} {canWrite} {accounts} busy={pending.get(row.id) ?? ''}
                onarchive={r => changeStatus([r], 'archived', 'archive')}
                onrestore={r => changeStatus([r], 'active', 'restore')}
                ondelete={r => askDelete([r])}
                onselect={pick}
                onopen={() => (openAt === place ? closeRow() : (openAt = place))}
                onretry={retry}
                onlike={like}
                onnotes={saveNotes}
                tagNames={page.tagNames}
                ontag={tag}
                onlist={addToList}
                onpublish={publish}
                onuseversion={useVersion}
                onoriginal={updateOriginal}
                onputback={(row, publicProblem) => page.setRow(row.id, { publicProblem })}
                onerror={fail} />
            {/each}
          </ul>
        {/each}
      </div>
    {:else if archivedMatch}
      <div class="card empty">
        <button type="button" class="btn" onclick={() => choose('archived')}>Show matches in Archived</button>
      </div>
    {:else if !page.suggestions.length}
      <div class="card empty">
        <p>{emptyText}</p>
        {#if page.filtering}<button type="button" class="btn" onclick={() => page.clearFilters()}>Clear filters</button>{/if}
      </div>
    {/if}
    {#if page.suggestions.length}
      <section aria-label="Built-in skills">
        <h2 class="group">Built-in skills <small>{page.suggestions.length}</small></h2>
        <ul class="card">
          {#each page.suggestions as skill (skill.id)}
            <li class="suggestion">
              <div>
                <a href={skill.url}>{skill.name}</a>
                <p>{skill.description}</p>
              </div>
              {#if canWrite}
                <button type="button" class="btn" disabled={adding} aria-label={`Add to library · ${skill.name}`}
                  onclick={() => add(skill.url, true)}>{addingBuiltin === skill.url ? 'Adding…' : 'Add to library'}</button>
              {/if}
            </li>
          {/each}
        </ul>
      </section>
    {/if}
  </div>

  <CoreSkills {canWrite} ready={page.loaded} />
</div>

{#if selecting && canWrite}
  {#key page.tab}
    <SkillsBulkBar count={selected.length} tab={page.tab} tagNames={page.tagNames}
      onarchive={() => changeStatus(selectedRows(), 'archived', 'archive')}
      onrestore={() => changeStatus(selectedRows(), 'active', 'restore')}
      ondelete={() => askDelete(selectedRows())}
      ontag={bulkTag}
      onlist={bulkList}
      onerror={fail}
      oncancel={endSelecting} />
  {/key}
{/if}

<UndoToast {toast} raised={selecting} onclose={() => (toast = null)} />

{#if ask}
  <ConfirmDialog title={ask.title} body={ask.body} confirmLabel="Delete" danger
    onconfirm={() => { const a = ask!; ask = null; void remove(a.rows, a.flags, a.order) }}
    oncancel={() => (ask = null)} />
{/if}

{#if publishing}
  <PublishSkill name={publishing.row.name} username={publishing.username} files={publishing.files} following={followers(page)} on={publishing.on} cancelLabel="Cancel"
    onanswer={on => (publishing = publishing && { ...publishing, on })} onpublish={publishAs} onclaimed={username => (publishing = publishing && { ...publishing, username })} oncancel={() => void closePublish()} />
{/if}

{#if reviewOpen}
  <NewOnMachineDialog items={page.newOnMachines} onerror={fail}
    ondecided={() => { page.announce(); void read(page.tab, true); void read(other(page.tab), true); readAfterGrace() }}
    onclose={() => { reviewOpen = false; void tick().then(() => focusQuietly(reviewEl ?? tabEls[page.tab])) }} />
{/if}

<style>
  .skills-page { display: flex; flex-direction: column; gap: 20px; }
  .skills-page > :global(*) { min-width: 0; }
  .skills-page.selecting { padding-bottom: 88px; }
  .head { display: grid; gap: 16px 40px; align-items: end; }
  .copy { display: flex; flex-direction: column; gap: 6px; max-width: 66ch; min-width: 0; }
  .eyebrow { margin: 0; color: var(--accent-text); font: 500 0.875rem/1.4 var(--mono); letter-spacing: 0.14em; }
  h1 { margin: 0; font: 600 2.25rem/1.05 var(--serif); letter-spacing: -0.02em; }
  .lede { margin: 0; color: var(--ink-soft); font-size: 1rem; line-height: 1.5; }
  .side { display: grid; gap: 12px; min-width: 0; }
  .sync-chip {
    justify-self: start; display: inline-flex; align-items: center; gap: 8px; min-height: 44px; margin: 0; padding: 0 14px; border-radius: 999px; text-decoration: none;
    font-weight: 600; font-size: 0.875rem; border: 1px solid var(--line); background: var(--card); color: var(--muted);
  }
  .sync-chip[data-tone='ok'] { color: var(--good); border-color: color-mix(in srgb, var(--good) 35%, var(--line)); background: color-mix(in srgb, var(--good) 8%, var(--card)); }
  .sync-chip[data-tone='work'] { color: var(--info); border-color: color-mix(in srgb, var(--info) 35%, var(--line)); background: color-mix(in srgb, var(--info) 8%, var(--card)); }
  .sync-chip[data-tone='bad'] { color: var(--bad); border-color: color-mix(in srgb, var(--bad) 35%, var(--line)); background: color-mix(in srgb, var(--bad) 8%, var(--card)); }
  .sync-chip:hover { text-decoration: underline; text-underline-offset: 3px; }
  .dot { width: 8px; height: 8px; border-radius: 50%; background: currentColor; flex: none; }
  @media (min-width: 1100px) {
    .head { grid-template-columns: minmax(0, 1fr) minmax(480px, 600px); }
    .sync-chip { justify-self: end; }
  }

  .add { display: flex; gap: 8px; flex-wrap: wrap; }
  .add input { flex: 1 1 220px; min-height: 44px; padding: 0 14px; font-size: 1rem; }
  .add .btn { min-height: 44px; padding: 0 18px; }
  .add-error { margin: 0; color: var(--bad); font-size: 0.875rem; }
  .problem { margin: 0; padding: 10px 14px; border: 1px solid var(--bad); border-radius: 10px; background: var(--card); color: var(--ink); }

  .new { display: flex; align-items: center; gap: 12px 14px; padding: 10px 10px 10px 16px; border-radius: 12px; background: var(--tint); border: 1px solid color-mix(in srgb, var(--accent) 25%, var(--tint)); flex-wrap: wrap; }
  .new .mark { width: 22px; height: 22px; color: var(--accent-text); flex: none; }
  .new-copy { flex: 1 1 320px; min-width: 0; display: flex; flex-wrap: wrap; gap: 0 10px; font-size: 0.9375rem; line-height: 1.45; overflow-wrap: anywhere; }
  .new-copy span { color: var(--ink-soft); }
  .new .btn { min-height: 40px; }

  .tools { display: grid; gap: 10px; }
  .toolbar { display: flex; align-items: center; gap: 10px 12px; flex-wrap: wrap; }
  .tabs { display: flex; gap: 4px; padding: 3px; border-radius: 10px; background: var(--bg-sunk); }
  .tab { min-height: 36px; padding: 0 14px; border: 0; border-radius: 8px; background: transparent; color: var(--muted); font-size: 0.875rem; font-weight: 600; cursor: pointer; display: inline-flex; align-items: center; justify-content: center; gap: 8px; }
  .tab small { font: 400 0.875rem var(--mono); font-variant-numeric: tabular-nums; }
  .tab:hover { color: var(--ink); }
  .tab[aria-selected='true'] { background: var(--card); color: var(--accent-text); box-shadow: 0 0 0 1px var(--line); }
  .find { display: flex; flex: 1 1 420px; gap: 8px; align-items: center; min-width: 0; }
  .search { position: relative; display: flex; flex: 1 1 140px; min-width: 0; max-width: 420px; margin-right: auto; }
  .search :global(svg) { position: absolute; left: 12px; top: 50%; transform: translateY(-50%); color: var(--muted); pointer-events: none; }
  .search input { width: 100%; min-width: 0; padding-left: 38px; }
  .pick-mode { padding: 0 12px; color: var(--muted); font-size: 0.875rem; }
  .pick-mode[aria-pressed='true'] { color: var(--ink); border-color: var(--accent); background: var(--tint); }
  .choice { display: grid; gap: 4px; color: var(--muted); font-size: 0.875rem; font-weight: 600; min-width: 220px; }
  .choice select { width: 100%; font-weight: 400; color: var(--ink); }
  .liked { justify-content: flex-start; gap: 8px; padding: 0 12px; font-weight: 500; }
  .liked svg { width: 18px; height: 18px; color: var(--muted); }
  .liked[aria-pressed='true'] { background: var(--tint); color: var(--ink); border-color: var(--heart); }
  .liked[aria-pressed='true'] svg { color: var(--heart); fill: currentColor; }
  .view-choices { display: grid; grid-template-columns: 1fr 1fr; gap: 20px; }
  .keys { margin: 0; padding-top: 12px; border-top: 1px solid var(--line); color: var(--muted); font-size: 0.875rem; line-height: 1.7; }
  .keys kbd { padding: 1px 5px; border: 1px solid var(--line-strong); border-radius: 4px; background: var(--bg); color: var(--ink); font-size: 0.875rem; }
  .using { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; }
  .using .chip { display: inline-flex; align-items: center; gap: 6px; min-height: 32px; padding: 0 8px 0 12px; border: 1px solid var(--line-strong); border-radius: 8px; background: var(--card); color: var(--ink); font-size: 0.875rem; cursor: pointer; }
  .using .chip:hover { border-color: var(--muted); }
  .using .clear { min-height: 32px; padding: 0 8px; border: 0; background: none; color: var(--accent-text); font-size: 0.875rem; font-weight: 600; cursor: pointer; text-decoration: underline; text-underline-offset: 3px; }
  .pick-all { display: flex; align-items: center; gap: 12px; min-height: 40px; padding-left: 19px; font-size: 0.875rem; font-weight: 500; cursor: pointer; }
  .pick-all input { width: 18px; height: 18px; margin: 0; }

  .notice { display: flex; align-items: center; gap: 12px 16px; padding: 14px 16px 14px 20px; border-radius: 12px; background: var(--card); border: 1px solid var(--line); flex-wrap: wrap; }
  .notice p { margin: 0; flex: 1 1 320px; font-size: 0.9375rem; line-height: 1.5; }
  .notice .btn { min-height: 44px; border-radius: 10px; }

  .card { list-style: none; margin: 0; padding: 0; border: 1px solid var(--line); border-radius: 12px; background: var(--card); }
  .card :global(.skeleton) { padding: 16px 20px; }
  .group { margin: 24px 0 8px; font: 600 1.125rem/1.3 var(--serif); letter-spacing: -0.01em; }
  .group:first-child { margin-top: 4px; }
  .group small { color: var(--muted); font: 400 0.875rem var(--mono); }
  .lists :global([data-skill].flash) { background: var(--tint); }
  @media (prefers-reduced-motion: no-preference) {
    .lists :global([data-skill].flash) { animation: flash 2s var(--ease-out); }
    @keyframes flash { 0%, 60% { background: var(--tint); } 100% { background: transparent; } }
  }
  .suggestion { display: flex; flex-wrap: wrap; align-items: center; gap: 12px; padding: 16px 20px; }
  .suggestion + .suggestion { border-top: 1px solid var(--line); }
  .suggestion div { flex: 1 1 340px; min-width: 0; overflow-wrap: anywhere; }
  .suggestion .btn { min-height: 44px; }
  .suggestion a { font-weight: 600; color: var(--accent-text); }
  .suggestion p { color: var(--ink-soft); margin: 4px 0 0; line-height: 1.5; }
  .empty { padding: 40px 20px; text-align: center; color: var(--muted); display: grid; justify-items: center; gap: 12px; }
  .empty p { margin: 0; font-size: 1rem; }

  @media (pointer: coarse), (max-width: 650px) {
    .keys { display: none; }
    .tab, .new .btn, .search input, .pick-mode, .liked, .choice select, .using .chip, .using .clear, .pick-all { min-height: 44px; }
  }
  @media (max-width: 760px) {
    .tabs, .find { width: 100%; flex-basis: 100%; }
    .tab { flex: 1; }
  }
  @media (max-width: 560px) {
    .skills-page { gap: 16px; }
    .find { flex-wrap: wrap; }
    .search { flex-basis: 100%; max-width: none; }
    .lede { display: none; }
    .add input { flex: 1 1 100%; }
    .add .btn { flex: 1; }
    .new { padding: 12px 12px 12px 14px; }
    .new .mark { display: none; }
    .new .btn { width: 100%; }
  }
</style>
