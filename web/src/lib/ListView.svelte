<script lang="ts">
  import Skeleton from './Skeleton.svelte'
  import { onMount, tick } from 'svelte'
  import AudiencePicker from './AudiencePicker.svelte'
  import {
    ApiError, addListMember, addListToShelf, audienceLabel, deleteList, getList, listSkills, removeListMember, transferList, updateList, updateListMember,
    type ListDetail, type ListMember, type Skill,
  } from './api'
  import PageHeader from './PageHeader.svelte'
  import ConfirmDialog from './ConfirmDialog.svelte'
  import CopyByHand from './CopyByHand.svelte'
  import FeedbackToast from './FeedbackToast.svelte'
  import CopyButton from './CopyButton.svelte'
  import { copyText } from './clipboard'
  import { installCommand, listInstall } from './install'
  import ListInstall from './ListInstall.svelte'
  import ListSkills from './lists/ListSkills.svelte'
  import MoreMenu, { type MenuItem } from './MoreMenu.svelte'
  import AddStatusDialog from './AddStatusDialog.svelte'
  import { addAllBody, addAllTitle, addedNotice, skills, type AddStatus } from './addStatus'
  import { addAllQuestion } from './addAll'
  import { mergeSettings, settingsChanges, type ListSettings } from './lists'

  let { id, userId, canWrite, onerror }: { id: number; userId: number; canWrite: boolean; onerror?: (e: unknown) => void } = $props()

  let detail = $state<ListDetail | null>(null)
  let loading = $state(true)
  let error = $state('')
  // Only a refusal that says the list is absent or private reads as "not here"; a failed read can be tried again.
  let gone = $state(false)
  let waiting = $state(0)
  const busy = $derived(waiting > 0)
  // The person's library, null until it has been read. A list skill they have comes from reet's copy, so it offers Copy
  // prompt and is left out of the install commands, which name each original.
  let library = $state.raw<Skill[] | null>(null)
  let libraryFailed = $state(false)
  let open = $state<'' | 'settings' | 'people'>('')
  let header = $state<HTMLElement>()
  // The settings of the list as last read, which say what has been changed in the form.
  let clean: ListSettings = { name: '', description: '', visibility: 'members', audience: { people: [], excluded: [] } }
  let form = $state(clean)
  let memberEmail = $state('')
  let memberRole = $state('viewer')
  let transferTo = $state(0)
  let confirmDelete = $state(false)
  let confirmTransfer = $state<ListMember | null>(null)
  let reviewingPublication = $state(false)
  // What the bulk bar covers at the foot of the page, which the messages sit above.
  let clearance = $state(0)

  // One message at a time. A refusal stays until it is dismissed, its button is pressed or something new is asked for. What
  // was on its way by then joins it, so nothing covers a failure or its way out. A success with an Undo is joined the same
  // way: `back` is its Undo, with the words for it alone.
  type Undo = { name: string; run: () => void }
  type Said = { text: string; back?: Undo & { text: string } }
  let notice = $state.raw<Said | null>(null)
  let failed = $state.raw<(Said & { retry: string }) | null>(null)
  // The refusal whose own button was pressed: it goes once the list has been read, so nothing joins it.
  let spent: typeof failed = null
  let saidCount = $state(0)
  let byHand = $state.raw<{ title: string; text: string; opener: HTMLElement | null } | null>(null)

  const link = $derived(detail?.slug ? `${location.origin}/l/${detail.slug}` : '')
  // The address opens, and installs, a list anyone can open: public, or link while the instance allows link sharing.
  const shared = $derived(!!detail && (detail.visibility === 'public' || (detail.visibility === 'link' && detail.linkEnabled)))
  const install = $derived(detail && shared ? listInstall(link, detail.installable ?? 0, detail.skillCount) : null)
  const commands = $derived((detail?.skills ?? []).filter((skill) => libraryFailed || !library?.some((s) => s.id === skill.id)).map(installCommand).filter((x): x is string => Boolean(x)))
  const facts = $derived(detail ? [
    skills(detail.skillCount), audienceLabel(detail.visibility),
    detail.visibility !== 'personal' && `${detail.memberCount} ${detail.memberCount === 1 ? 'person' : 'people'}`,
    roleLabel(detail.role ?? ''),
  ].filter((fact) => fact !== false) : [])

  const menu = $derived.by(() => {
    if (!detail) return []
    const items: MenuItem[] = [{ label: 'Copy install commands', disabled: !commands.length, run: () => void copy(commands.join('\n'), 'Install commands', `Copied ${commands.length} install ${commands.length === 1 ? 'command' : 'commands'}.`) }]
    const name = detail.name
    if (shared && link) items.push({ label: 'Copy link', run: () => void copy(link, `Link to ${name}`, `Copied the link to ${name}.`) })
    if (detail.canManage) {
      // A change on its way may be to what Settings would show.
      items.push({ label: 'Settings', disabled: busy, run: () => void openPart('settings') })
      if (detail.visibility !== 'personal') items.push({ label: 'People', run: () => void openPart('people') })
      items.push('line', { label: 'Delete list', danger: true, disabled: busy, run: () => { say(); confirmDelete = true } })
    }
    return items
  })

  onMount(() => {
    document.title = 'List · reet.sh'
    void load()
    void readLibrary()
    return () => {
      document.title = 'reet.sh – your whole AI setup, on every machine'
    }
  })

  const standing = () => (failed === spent ? null : failed)
  const join = (before: Said | null, text: string, undo?: Undo): Said =>
    ({ text: before ? `${before.text.replace(/\.?$/, '.')} ${text}` : text, back: undo ? { ...undo, text } : before?.back })
  // Beside other news, which can be another removal, it names what it puts back. A list that is gone can't take it back.
  const undoLabel = (said: Said | null) => (detail && said?.back ? (said.text === said.back.text ? 'Undo' : `Undo ${said.back.name}`) : '')

  function say(text = '', undo?: Undo) {
    const before = text ? standing() : null
    failed = before && { ...join(before, text, undo), retry: before.retry }
    // Of two removals in a row, the last keeps its Undo.
    notice = text && !before ? join(notice?.back && !undo ? notice : null, text, undo) : null
    saidCount++
  }

  /** `retry` names the button that reads the list again. It is offered too when somebody else changed the list first. With no
   *  list to show, the page itself says why. */
  function fail(e: unknown, retry = e instanceof ApiError && e.code === 'list_changed' ? 'Reload the list' : '') {
    if (!detail) return onerror?.(e)
    const before = standing()
    failed = { ...join(before ?? notice, e instanceof Error ? e.message : String(e)), retry: before?.retry || retry }
    notice = null
    saidCount++
    onerror?.(e)
  }

  // One at a time, in the order asked: what is confirmed while a change is on its way waits for it, then goes.
  let last: Promise<unknown> = Promise.resolve()
  function inTurn<T>(work: () => Promise<T>): Promise<T> {
    const turn = last.then(work)
    last = turn.catch(() => {})
    return turn
  }

  /** Sends a change once those before it are answered, and says what it answers. False when it was refused. `work` can run
   *  long after the press, so it is given what a form held then. `confirmed` when a dialog asked first: what opened the
   *  dialog cleared the message, and what came behind it since has not been seen. */
  async function change(work: () => Promise<string | void>, undo?: Undo, confirmed = false): Promise<boolean> {
    const pressed = document.activeElement
    waiting++
    if (!confirmed) say()
    try {
      // What waited for a read that found the list gone is not sent.
      const done = await inTurn(async () => { if (!detail) throw new Error(error); return work() })
      if (done) say(done, undo)
      return true
    } catch (e) {
      fail(e)
    } finally {
      waiting--
    }
    // The button was off while it waited, which lost it the focus.
    await tick()
    if (document.activeElement === document.body && pressed instanceof HTMLElement) pressed.focus({ preventScroll: true })
    return false
  }

  /** The server takes a hundred at most. When some are refused, the list is read again and the refusal says how far it got. */
  async function inBatches(ids: string[], send: (ids: string[]) => Promise<void>, unfinished: () => string, size = 100) {
    let sent = 0
    try {
      for (; sent < ids.length; sent += size) await send(ids.slice(sent, sent + size))
    } catch (e) {
      await getList(id).then(apply, () => {})
      if (sent && e instanceof Error) e.message = `${unfinished()}: ${e.message}`
      throw e
    }
  }

  async function copy(text: string, title: string, said: string) {
    const opener = document.activeElement as HTMLElement | null
    say()
    if (await copyText(text)) say(said)
    else byHand = { title, text, opener }
  }

  function apply(d: ListDetail) {
    detail = d
    document.title = `${d.name} · reet.sh`
    // Settings follows the list in all but what was changed in it. That is kept, whatever else is read or opened.
    const { name, description, visibility, audience = { people: [], excluded: [] } } = d
    const now = { name, description, visibility, audience }
    form = mergeSettings(draft(), clean, now)
    clean = now
    if (!d.members?.some((m) => m.id === transferTo)) transferTo = d.members?.find((m) => m.role !== 'owner')?.id ?? 0
  }

  const draft = (): ListSettings => $state.snapshot(form)

  /** Opens Settings or People under the header, with the focus on its heading and the part in view. */
  async function openPart(part: 'settings' | 'people') {
    open = part
    await tick()
    const heading = document.getElementById(`list-${part}`)
    heading?.focus({ preventScroll: true })
    if (heading && heading.getBoundingClientRect().top > innerHeight / 2) heading.closest('section')?.scrollIntoView({ block: 'start' })
  }

  async function closePart() {
    if (open === 'settings') form = clean
    open = ''
    await tick()
    header?.querySelector<HTMLElement>('.more')?.focus()
  }

  /** Reads the list, in the turn of whatever asks for it. When it is gone, so is the page's copy. */
  async function read() {
    try {
      apply(await getList(id))
      gone = false
    } catch (e) {
      gone = e instanceof ApiError && (e.status === 403 || e.status === 404)
      error = e instanceof Error ? e.message : String(e)
      if (gone) detail = null
      throw e
    }
  }

  async function load() {
    loading = true
    error = ''
    spent = failed
    try {
      // The message this answers goes, all but its Undo. What a change on its way has said meanwhile stays.
      // The list is applied before the turn ends, so a save that waits for it is put together from what was read.
      await inTurn(read).finally(() => { if (failed === spent) say(spent?.back?.text, spent?.back) })
      openAsked()
    } catch (e) {
      // What was showing stays, and the message says it could not be read again.
      fail(e, 'Try again')
    } finally {
      loading = false
    }
  }

  // The button that was pressed goes with its message, so the focus goes to the list's own ⋯, where the page is.
  async function reload() {
    await load()
    await tick()
    if (document.activeElement === document.body) header?.querySelector<HTMLElement>('.more')?.focus({ preventScroll: true })
  }

  // ?open=settings and ?open=people, from a list's menu on the Lists page, open that part for someone who may manage the
  // list. The address is spent once read, so a reload or a shared link lands on the plain page.
  function openAsked() {
    const params = new URLSearchParams(location.search)
    const part = params.get('open')
    if (part === null) return
    params.delete('open')
    const rest = params.toString()
    history.replaceState(history.state, '', `${location.pathname}${rest ? `?${rest}` : ''}${location.hash}`)
    if (!detail?.canManage) return
    if (part === 'settings' || (part === 'people' && detail.visibility !== 'personal')) void openPart(part)
  }

  async function readLibrary() {
    try {
      library = (await listSkills({ tab: 'all', q: '', sort: 'name', library: true })).skills
      libraryFailed = false
    } catch {
      libraryFailed = true
    }
  }

  // Adding to the library asks first: how many skills, on how many machines (null when that could not be read).
  let asking = $state.raw<{ count: number; machines: number | null; whole: boolean; answer: (status: AddStatus | null) => void } | null>(null)

  let asks = 0

  /** Asks, then adds the skills named, or without any the whole list as the server has it. Answers whether they were added. */
  async function addToLibrary(some?: string[]): Promise<boolean> {
    if (!detail) return false
    say()
    const ask = ++asks
    const question = await addAllQuestion(some ? { ...detail, skills: detail.skills.filter((s) => some.includes(s.id)) } : detail)
    // Pressed again meanwhile: only the last press asks.
    if (ask !== asks) return false
    if (question.count === 0) {
      say(addedNotice(0, 'active'))
      return false
    }
    const status = await new Promise<AddStatus | null>((answer) => (asking = { ...question, whole: !some, answer }))
    asking = null
    if (!status) return false
    let added = 0
    const done = await change(async () => {
      if (some) await inBatches(some, async (part) => { added += (await addListToShelf(id, status, part)).added }, () => `Added ${skills(added)} to your library. The rest were not added`)
      else added = (await addListToShelf(id, status)).added
      return addedNotice(added, status)
    }, undefined, true)
    await readLibrary()
    return done
  }

  async function saveSettings(e: SubmitEvent) {
    e.preventDefault()
    say()
    if (form.visibility === 'public' && detail?.visibility !== 'public') {
      reviewingPublication = true
      return
    }
    await persistSettings()
  }

  async function persistSettings() {
    reviewingPublication = false
    const pressed = draft(), was = clean
    let typed = false
    const saved = await change(async () => {
      // The list may have been read again since the press.
      let held = mergeSettings(pressed, was, clean)
      // shortcut: an audience goes whole, so the list is read first, and only a change made elsewhere between the two requests
      // is undone; send each person's change by itself once the API takes them with the rest.
      if (settingsChanges(held, clean)?.audience) {
        const before = clean
        await read()
        held = mergeSettings(held, before, clean)
      }
      const changes = settingsChanges(held, clean)
      const answer = changes && await updateList(id, changes)
      typed = !!settingsChanges(draft(), held)
      if (answer) {
        clean = held
        apply(answer)
      }
      // What was changed here can be done already, or no longer possible, on the list as it is now.
      const done = changes || !settingsChanges(pressed, was) ? 'Sorted. List settings saved.' : 'Nothing to save: the list was changed elsewhere, and it now shows here.'
      return `${done}${typed ? ' What you typed since is not saved yet.' : ''}`
    }, undefined, true)
    // Changed again since, or People is open by now: that stays.
    if (saved && open === 'settings' && !typed) await closePart()
  }

  async function removeList() {
    confirmDelete = false
    if (await change(() => deleteList(id), undefined, true)) location.assign('/shared')
  }

  async function addMember(e: SubmitEvent) {
    e.preventDefault()
    const email = memberEmail.trim(), role = memberRole
    if (!email) return
    await change(async () => {
      apply(await addListMember(id, email, role))
      if (memberEmail.trim() === email) memberEmail = ''
      return 'Person added to the list.'
    })
  }

  async function changeRole(member: ListMember, role: string) {
    if (role === member.role) return
    await change(async () => {
      apply(await updateListMember(id, member.id, role))
      return `${member.name} is now ${role === 'editor' ? 'an editor' : 'a viewer'}.`
    })
  }

  async function removeMember(member: ListMember) {
    const removed = await change(async () => {
      apply(await removeListMember(id, member.id))
      return `Removed ${member.name} from the list.`
    })
    if (removed) document.getElementById('list-people')?.focus()
  }

  async function handOver() {
    const member = confirmTransfer
    confirmTransfer = null
    if (!member) return
    const handed = await change(async () => {
      apply(await transferList(id, member.id))
      return `${member.name} now owns this list. You stay on as an editor.`
    }, undefined, true)
    if (handed && !detail?.canManage) await closePart()
  }

  function roleLabel(role: string): string {
    if (role === 'owner') return 'you own this list'
    if (role === 'admin') return 'admin access'
    if (role === 'editor') return 'you can edit'
    if (role === 'viewer') return 'view only'
    return 'shared with you'
  }
</script>

{#if !detail && loading}
  <Skeleton label="Loading the list…" shape="rows" count={4} />
{:else if !detail}
  <section class="start">
    <p class="eyebrow">Shared list</p>
    {#if gone}
      <h1>That list is not here.</h1>
      <p class="lede">{error || 'It may have been deleted, or it is private.'}</p>
    {:else}
      <h1>The list could not be read.</h1>
      <p class="lede">{error || 'Check your connection, then try again.'}</p>
      <p><button type="button" class="btn" onclick={load}>Try again</button></p>
    {/if}
    <p><a class="back" href="/skills">Back to your library</a></p>
  </section>
{:else}
  <div bind:this={header}>
    <PageHeader group="Lists" groupHref="/shared" title={detail.name} lede={detail.description}>
      {#snippet meta()}<p class="facts">{#each facts as fact (fact)}<span>{fact}</span>{/each}</p>{/snippet}
      {#snippet actions()}
        <div class="head-actions">
          <a class="btn" href={`/machines?view=compare&list=${id}`}>Prepare a machine</a>
          {#if canWrite}<button type="button" class="btn primary" onclick={() => void addToLibrary()} disabled={detail?.skillCount === 0}>Add all to my library</button>{/if}
          <MoreMenu label={`More for ${detail?.name}`} items={menu} />
        </div>
      {/snippet}
    </PageHeader>
  </div>

  {#if open === 'settings' && detail.canManage}
    <section class="panel" aria-labelledby="list-settings">
      <h2 id="list-settings" tabindex="-1">List settings</h2>
      <form onsubmit={saveSettings}>
        <label class="field"><span>Name</span><input bind:value={form.name} maxlength="80" required /></label>
        <label class="field"><span>Description</span><input bind:value={form.description} maxlength="240" placeholder="What is this list for?" /></label>
        <AudiencePicker bind:visibility={form.visibility} bind:audience={form.audience} linkEnabled={detail.linkEnabled} legacyAllowed={detail.visibility === 'members'} />
        <div class="row">
          <button type="submit" class="btn primary" disabled={busy} aria-busy={busy}>{busy ? 'Saving…' : form.visibility === 'public' && detail.visibility !== 'public' ? 'Publish to public community' : 'Save settings'}</button>
          <button type="button" class="btn quiet" onclick={closePart} disabled={busy}>Cancel</button>
        </div>
      </form>
      {#if detail.visibility === 'link' || detail.visibility === 'public'}
        <div class="linkbox">
          <p>{detail.visibility === 'public' ? 'Published in the public community. Anyone can discover and read the skills and list notes.' : detail.linkEnabled ? 'Anyone with this link can read the list. No account, names or emails.' : 'Link sharing is turned off by the instance owner. Existing links stop working until it is turned back on.'}</p>
          {#if detail.slug}
            <div class="linkline"><code>{link}</code><CopyButton text={link} compact /></div>
          {/if}
        </div>
      {/if}
    </section>
  {/if}

  {#if open === 'people' && detail.canManage}
    <section class="panel" aria-labelledby="list-people">
      <div class="panel-head"><h2 id="list-people" tabindex="-1">People</h2><button type="button" class="btn quiet" onclick={closePart}>Done</button></div>
      <p class="panel-lede">Editors can add skills and notes. Viewers can read the list. The owner can also change who sees it.</p>
      <ul class="people">
        {#each detail.members ?? [] as member (member.id)}
          <li>
            <div class="who">
              <strong>{member.name}{#if member.id === detail.ownerId} <span class="tag-owner">owner</span>{/if}</strong>
              <small>{member.email}</small>
            </div>
            {#if member.role === 'owner'}
              <span class="role">owner</span>
            {:else}
              <select value={member.role} onchange={(e) => changeRole(member, e.currentTarget.value)} disabled={busy} aria-label="Role for {member.name}">
                <option value="editor">Editor</option>
                <option value="viewer">Viewer</option>
              </select>
              <button type="button" class="btn quiet danger" onclick={() => removeMember(member)} disabled={busy}>Remove</button>
            {/if}
          </li>
        {/each}
      </ul>
      <form class="addperson" onsubmit={addMember}>
        <label class="vh" for="member-email">Email of a person on this instance</label>
        <input id="member-email" type="email" bind:value={memberEmail} placeholder="sam@example.com" autocomplete="off" />
        <label class="vh" for="member-role">Their role</label>
        <select id="member-role" bind:value={memberRole}>
          <option value="viewer">Viewer</option>
          <option value="editor">Editor</option>
        </select>
        <button type="submit" class="btn" disabled={busy || !memberEmail.trim()}>Add person</button>
      </form>
      {#if detail.canTransfer && (detail.members?.length ?? 0) > 1}
        <div class="handover">
          <label for="transfer-to">Hand this list to</label>
          <select id="transfer-to" bind:value={transferTo}>
            {#each detail.members ?? [] as member (member.id)}
              {#if member.role !== 'owner'}<option value={member.id}>{member.name}</option>{/if}
            {/each}
          </select>
          <button
            type="button" class="btn quiet"
            onclick={() => { const m = detail?.members?.find((x) => x.id === transferTo); if (m) { say(); confirmTransfer = m } }}
            disabled={busy || !transferTo}
          >Hand over</button>
        </div>
      {/if}
    </section>
  {/if}

  {#if install}<ListInstall {install} folded />{/if}

  <ListSkills {detail} {userId} {canWrite} {library} {libraryFailed} {busy} bind:clearance {apply} {say} {change} {inBatches} {copy} {addToLibrary} {readLibrary} />
{/if}

<!-- Said where it can be seen: what it is about can be far down the page. -->
<div style:--sync-dock-clearance={clearance ? `calc(${clearance}px + var(--bottom-chrome, 0px))` : undefined}>
  <FeedbackToast message={failed?.text ?? ''} resetKey={saidCount} tone="bad" duration={0} actionLabel={failed?.retry || undoLabel(failed)} onaction={() => (failed?.retry ? reload() : failed?.back?.run())} ondismiss={() => (failed = null)} />
  <FeedbackToast message={notice?.text ?? ''} resetKey={saidCount} actionLabel={undoLabel(notice)} onaction={() => notice?.back?.run()} ondismiss={() => (notice = null)} />
</div>

{#if asking}
  <AddStatusDialog title={(status) => addAllTitle(asking?.count ?? 0, asking?.machines ?? null, status)} body={addAllBody} confirmLabel={asking.whole ? 'Add all' : 'Add'}
    onconfirm={asking.answer} oncancel={() => asking?.answer(null)} />
{/if}
{#if byHand}<CopyByHand {...byHand} onclose={() => (byHand = null)} />{/if}

{#if confirmDelete}
  <ConfirmDialog
    title="Delete this list?"
    body="The skills stay in the catalogue, but the list, its notes and its people go away. This cannot be undone."
    confirmLabel="Delete list"
    danger
    onconfirm={removeList}
    oncancel={() => (confirmDelete = false)}
  />
{/if}
{#if reviewingPublication}
  <ConfirmDialog
    title="Publish this list to everyone?"
    body="Anyone, including people without an account, will be able to discover and read the content below. Your personal library notes, people and machine reports stay private. Copies others make may remain after you unpublish."
    confirmLabel="Publish to public community"
    onconfirm={persistSettings}
    oncancel={() => (reviewingPublication = false)}
  >
    {#snippet children()}
      <div class="publication-preview">
        <h3>{form.name}</h3>
        {#if form.description}<p>{form.description}</p>{/if}
        <p><strong>{detail?.skillCount ?? 0} skills and their shared list notes</strong></p>
        <ul>{#each detail?.skills ?? [] as skill (skill.id)}<li><strong>{skill.name}</strong><p>{skill.description}</p><code>{skill.source}</code><p class="public-note">{skill.note || 'No shared note.'}</p></li>{/each}</ul>
      </div>
    {/snippet}
  </ConfirmDialog>
{/if}
{#if confirmTransfer}
  <ConfirmDialog
    title={`Hand this list to ${confirmTransfer.name}?`}
    body="They become the owner. You stay on the list as an editor."
    confirmLabel="Hand over"
    onconfirm={handOver}
    oncancel={() => (confirmTransfer = null)}
  />
{/if}

<style>
  .facts { margin: 0; overflow-wrap: anywhere; }
  .facts span:not(:last-child)::after { content: ' · '; }
  .head-actions { display: flex; align-items: center; gap: 8px; }
  .head-actions :global(.more) { width: 40px; height: 40px; border: 1px solid var(--line-strong); background: var(--card); color: var(--ink); }
  .head-actions :global(.more:hover) { border-color: var(--muted); }
  .publication-preview { margin-top: 18px; padding: 14px; border: 1px solid var(--line); border-radius: 10px; background: var(--bg); overflow-wrap: anywhere; font-size: 0.875rem; }
  .publication-preview h3 { margin: 0; font: 500 1.3rem/1.3 var(--serif); }
  .publication-preview ul { list-style: none; padding: 0; }
  .publication-preview li { border-top: 1px solid var(--line); padding-top: 10px; margin-top: 10px; }
  .publication-preview p { margin: 6px 0; }
  .public-note { white-space: pre-wrap; border-left: 2px solid var(--accent); padding-left: 8px; }
  .back { color: var(--muted); font-size: 0.875rem; text-decoration: none; }
  .back:hover { color: var(--ink); text-decoration: underline; text-underline-offset: 3px; }
  .eyebrow { margin: 0; color: var(--accent-text); font-size: 0.875rem; font-weight: 600; }
  h1 { margin: 6px 0 0; font: 600 clamp(1.9rem, 5vw, 2.6rem)/1.06 var(--serif); letter-spacing: -0.025em; overflow-wrap: anywhere; }
  .lede { margin: 10px 0 0; color: var(--muted); max-width: 58ch; }
  .start { margin-top: 28px; padding: 24px; background: var(--card); border: 1px solid var(--line); border-radius: 16px; }
  .start h1 { margin: 8px 0 0; }

  .panel { margin-bottom: 20px; padding: 18px; border: 1px solid var(--line); border-radius: 14px; background: color-mix(in srgb, var(--bg) 38%, var(--card)); }
  .panel-head { display: flex; align-items: baseline; justify-content: space-between; gap: 12px; }
  .panel h2 { width: fit-content; margin: 0 0 4px; font: 600 1.375rem/1.2 var(--serif); letter-spacing: -0.01em; }
  .panel h2:focus-visible { outline-offset: 4px; border-radius: 4px; }
  .panel-lede { margin: 0 0 12px; color: var(--muted); font-size: 0.875rem; }
  .field { display: grid; gap: 5px; margin-top: 10px; font-size: 0.875rem; font-weight: 600; }
  .field input { width: 100%; font-weight: 400; }
  .row { display: flex; flex-wrap: wrap; gap: 8px; margin-top: 12px; }
  .linkbox { margin-top: 16px; padding-top: 14px; border-top: 1px dashed var(--line); }
  .linkbox p { margin: 0 0 8px; color: var(--muted); font-size: 0.875rem; }
  .linkline { display: flex; gap: 8px; align-items: center; flex-wrap: wrap; }
  .linkline code { flex: 1 1 240px; min-width: 0; padding: 8px 10px; border: 1px solid var(--line); border-radius: 8px; background: var(--bg); font-size: 0.875rem; overflow-wrap: anywhere; }

  .people { list-style: none; margin: 0; padding: 0; display: grid; gap: 8px; }
  .people li { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; padding: 8px 0; border-bottom: 1px dashed var(--line); }
  .who { flex: 1 1 200px; display: grid; gap: 1px; min-width: 0; }
  .who strong { font-size: 0.9rem; overflow-wrap: anywhere; }
  .who small { color: var(--muted); font-size: 0.875rem; overflow-wrap: anywhere; }
  .tag-owner { margin-left: 4px; padding: 1px 6px; border-radius: 6px; background: var(--tint); color: var(--ink); font-size: 0.875rem; font-weight: 600; }
  .role { color: var(--muted); font-size: 0.875rem; }
  .people select { width: auto; padding: 6px 10px; }
  .addperson { display: flex; gap: 8px; flex-wrap: wrap; margin-top: 14px; }
  .addperson input { flex: 1 1 220px; }
  .handover { display: flex; gap: 8px; align-items: center; flex-wrap: wrap; margin-top: 16px; padding-top: 14px; border-top: 1px solid var(--line); font-size: 0.875rem; }
  .handover select { width: auto; padding: 6px 10px; }

  @media (max-width: 650px) {
    /* The two buttons share the line with ⋯, and wrap their words before they push it down. */
    .head-actions { width: 100%; }
    .head-actions .btn { flex: 1 1 0; padding-inline: 8px; text-align: center; line-height: 1.25; }
    .row .btn { flex: 1 1 100%; }
  }
  @media (pointer: coarse) {
    .btn, .back { min-height: 44px; }
    .head-actions :global(.more) { width: 44px; height: 44px; }
  }
</style>
