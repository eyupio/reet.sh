<script lang="ts">
  // Write a skill: the list of what the person wrote, the editor, and the import step. The address says which is open
  // (?edit=, ?new, ?import), and going between them loads no page. ?item= opens a skill they did not write here.
  import { onMount, tick } from 'svelte'
  import {
    ApiError, deleteHostedSkill, getHosting, getSkillContent, loadSkillsPage, publishSkill, retrySkill, saveSkillContent, setSkillStatus, signInEnded,
    type Hosting, type HostedSkill, type SkillContent, type SkillRow,
  } from './api'
  import ConfirmDialog from './ConfirmDialog.svelte'
  import CopyByHand from './CopyByHand.svelte'
  import FeedbackToast from './FeedbackToast.svelte'
  import type { MenuItem } from './MoreMenu.svelte'
  import PageHeader from './PageHeader.svelte'
  import Skeleton from './Skeleton.svelte'
  import { copyText } from './clipboard'
  import { SKILLS_CLI } from './install'
  import { MAX_BUNDLE_BYTES, addPrefix, parseFrontmatter, sanitizeSkillName } from './skillImport'
  import { writeDraft } from './skillDraft'
  import { copyPrompt, deleteConfirm, followers } from './skills/skillsPage'
  import ImportSkills from './writing/ImportSkills.svelte'
  import NewSkill from './writing/NewSkill.svelte'
  import SkillEditor, { blankSkill, type Start } from './writing/SkillEditor.svelte'
  import WrittenSkills from './writing/WrittenSkills.svelte'
  import { readText, toBase64 } from './writing/files'
  import { Unsure, answerLost, inTurn, machineLine, outcome } from './writing/written'

  let { userId, canWrite, timeZone, dateFormat }: { userId: number; canWrite: boolean; timeZone: string; dateFormat: string } = $props()

  let username = $state('')
  let prefix = $state('')
  let skills = $state.raw<HostedSkill[]>([])
  let loading = $state(true)
  let error = $state('')
  const ready = $derived(!loading && !error)

  type View = { kind: 'list' } | { kind: 'import' } | { kind: 'edit'; start: Start }
  let view = $state.raw<View>({ kind: 'list' })
  // The skill in the editor, '' for one that was never saved.
  let slug = $state('')
  const open = $derived(skills.find(skill => skill.slug === slug) ?? null)
  let unsaved = $state(false)
  let clearance = $state(0)
  let editor = $state<ReturnType<typeof SkillEditor>>()
  const TITLE = 'written-title'

  function take(data: Hosting) {
    username = data.username
    prefix = data.prefix ?? ''
    skills = data.skills
    behind = false
  }
  // A change was made, or not, and reet could not be read to see which: the list is read again on the way back to it.
  let behind = false
  // The skill as it is now: a save on its way may have changed it, and its name.
  const latest = (skill: HostedSkill) => skills.find(other => (skill.itemId ? other.itemId === skill.itemId : other.slug === skill.slug))
  /** The skill as reet has it now, whatever its name, or else the one of this name; null when there is none. */
  async function newest(skill: HostedSkill | null, name: string) {
    behind = true
    const { skills, username: now } = await getHosting()
    behind = false
    username = now // it may have been chosen in another tab, where the skill was then published
    return skills.find(other => !!skill?.itemId && other.itemId === skill.itemId) ?? skills.find(other => other.slug === name) ?? null
  }
  const put = (skill: HostedSkill, was = skill.slug) => (skills = [...skills.filter(other => other.slug !== skill.slug && other.slug !== was), skill])

  async function load() {
    loading = true
    error = ''
    try {
      take(await getHosting())
      openAddress()
      address = here() // the list may have written its order in it meanwhile
    } catch (e) {
      if (!signInEnded(e)) error = e instanceof Error ? e.message : String(e)
    } finally {
      loading = false
    }
  }

  async function refresh() {
    const before = skills, data = await getHosting().catch(() => null)
    if (data && skills === before) take(data)
  }
  // The prefix is set on the profile page, which the editor opens beside this one: it is read on the way back here.
  let prefixAsked = false
  async function returned() {
    if (!prefixAsked) return
    const data = await getHosting().catch(() => null)
    if (data) prefix = data.prefix ?? ''
  }

  // A page restored from the browser's cache shows the skills as they were. Words not saved stay: their save sees to it.
  async function restored(event: PageTransitionEvent) {
    if (!event.persisted || itemId || !ready || unsaved) return
    void readMachines()
    const before = skills, was = open
    const data = await getHosting().catch(() => null)
    if (!data || unsaved || skills !== before) return
    take(data)
    const now = was && latest(was)
    // The name too: a page from before versions renames without one.
    if (was && (now?.updatedAt !== was.updatedAt || now.slug !== was.slug)) { openAddress(); void moved() }
  }

  // Where each skill stands on the machines, from the Skills page's own reads. It is extra: without it the page works.
  let machines = $state.raw(new Map<string, SkillRow>())
  // How many machines install skills by themselves: see followers. Null too while the page was not read.
  let following = $state<number | null>(null)
  let reads = 0
  async function readMachines() {
    const mine = ++reads
    const pages = await Promise.all((['active', 'archived'] as const).map(status => loadSkillsPage(status).catch(() => null)))
    const some = pages.find(Boolean)
    if (mine !== reads || !some) return
    machines = new Map(pages.flatMap(page => page?.skills ?? []).map(row => [row.id, row]))
    following = followers(some)
  }

  onMount(() => {
    // Edit on the Skills page opens a skill the person did not write here by its library item.
    const id = new URLSearchParams(location.search).get('item')
    if (id) { void loadItem(id); return }
    void load()
    void readMachines()
    const moving = setInterval(() => {
      if (!document.hidden && skills.some(skill => machineLine(skill, machines.get(skill.itemId ?? ''))?.tone === 'work')) void readMachines()
    }, 15_000)
    return () => clearInterval(moving)
  })

  // Going between the list, an editor and the import step.
  function openAddress() {
    const params = new URLSearchParams(location.search), wanted = params.get('edit') ?? ''
    unsaved = false
    slug = skills.some(skill => skill.slug === wanted) ? wanted : ''
    if (wanted && !slug) say('That skill is not here any more. It may have been renamed or deleted.', true)
    view = slug || (params.has('new') && canWrite) ? { kind: 'edit', start: blankSkill() } : params.has('import') && canWrite ? { kind: 'import' } : { kind: 'list' }
  }
  const here = () => location.pathname + location.search
  let address = here()
  async function moved(from = '') {
    address = here()
    if (behind && view.kind === 'list') void refresh()
    await tick()
    const row = view.kind === 'list' && from ? document.querySelector<HTMLElement>(`a[data-slug="${CSS.escape(from)}"]`) : null
    if (row) { row.focus(); return }
    const title = document.getElementById(TITLE)
    title?.setAttribute('tabindex', '-1')
    title?.focus({ preventScroll: true })
    scrollTo(0, 0)
  }
  function go(path: string) {
    const from = slug
    history.pushState(null, '', path)
    openAddress()
    return moved(from)
  }
  function start(from: Start) {
    starting = false
    history.pushState(null, '', '/hosting?new')
    unsaved = false
    slug = ''
    view = { kind: 'edit', start: from }
    void moved()
  }
  function leave(run: () => void) {
    if (unsaved) leaving = run
    else run()
  }
  // Every link of this page to itself is followed here, so nothing is read again and unsaved writing is asked about once.
  // It sees the click on its way in: a menu takes its own link off the page as it closes.
  function followed(event: MouseEvent) {
    const link = (event.target as Element).closest<HTMLAnchorElement>('main a[href]')
    if (!link || itemId || event.button || event.ctrlKey || event.metaKey || event.shiftKey || event.altKey || link.target || link.origin !== location.origin || link.pathname !== '/hosting') return
    event.preventDefault()
    leave(() => void go(link.pathname + link.search))
  }
  function stepped() {
    // A link into the page itself, such as Skip to content, steps here too.
    if (itemId || location.pathname !== '/hosting' || here() === address) return
    if (unsaved) {
      // The browser has already moved: go back to the writing's own address, and step again once the person has said so.
      history.pushState(null, '', address)
      leaving = () => { unsaved = false; history.back() }
      return
    }
    const from = slug, was = view.kind
    openAddress()
    if (was !== 'list' || view.kind !== 'list') void moved(from)
  }
  // A file dropped beside the box would open in place of the page.
  function keepPage(event: DragEvent) { if (event.dataTransfer?.types.includes('Files')) event.preventDefault() }
  function unload(event: BeforeUnloadEvent) { if (unsaved || itemDirty) { event.preventDefault(); event.returnValue = '' } }

  // What the page asks. One dialog is open at a time.
  let starting = $state(false)
  let leaving = $state.raw<(() => void) | null>(null)
  let deleting = $state.raw<HostedSkill | null>(null)
  let unpublishing = $state.raw<HostedSkill | null>(null)
  // A dialog that is removed as it closes gives no focus back by itself.
  let opener: HTMLElement | null = null
  const opened = () => { opener = document.activeElement as HTMLElement | null }
  const closed = () => void tick().then(() => opener?.focus({ preventScroll: true }))
  let byHand = $state.raw<{ title: string; text: string; opener: HTMLElement | null } | null>(null)
  let said = $state.raw<{ text: string; bad: boolean } | null>(null)
  let saidCount = $state(0)
  function say(text: string, bad = false) { said = { text, bad }; saidCount++ }

  async function startFromFile(file: File) {
    if (file.size > MAX_BUNDLE_BYTES) { say(`${file.name} is over 2 MiB, the most a skill can be.`, true); return }
    const content = readText(new Uint8Array(await file.arrayBuffer()))
    if (content === null) { say(`${file.name} is not text, so it can't be a SKILL.md.`, true); return }
    const name = addPrefix(sanitizeSkillName(parseFrontmatter(content)?.fields.name ?? ''), prefix)
    leave(() => start({ slug: name, content: name ? writeDraft(content, { name }) : content, typed: true }))
  }

  const publicPage = (skill: HostedSkill) => `${location.origin}/${username}/${skill.slug}`
  async function copy(what: string, skill: HostedSkill, text: string) {
    const opener = document.activeElement as HTMLElement | null
    if (await copyText(text)) say(`Copied the ${what} for ${skill.slug}.`)
    else byHand = { title: `${what[0].toUpperCase()}${what.slice(1)} for ${skill.slug}`, text, opener }
  }
  function menuFor(skill: HostedSkill): MenuItem[] {
    return [
      ...(skill.published && username ? [
        { label: 'View public page', href: `/${username}/${skill.slug}`, newTab: true },
        { label: 'Copy install command', run: () => void copy('install command', skill, `npx ${SKILLS_CLI} add ${publicPage(skill)}`) },
        { label: 'Copy prompt', run: () => void copy('prompt', skill, copyPrompt({ name: skill.slug, description: skill.description, published: true, publicUrl: publicPage(skill) })) },
      ] : []),
      ...(skill.published ? [{ label: 'Unpublish', run: () => (unpublishing = skill) }] : []),
      { label: 'Delete skill', danger: true, run: () => (deleting = skill) },
    ]
  }

  function saved(skill: HostedSkill, was: string, showing: boolean) {
    put(skill, was)
    if (!showing) return
    slug = skill.slug
    history.replaceState(history.state, '', `/hosting?edit=${encodeURIComponent(skill.slug)}`)
    address = here()
    void readMachines()
  }
  // Changes who gets a skill, and tells its editor. An answer that was lost is null when reet says the change was made, and
  // Unsure when reet can't be asked.
  async function setTo<T>(skill: HostedSkill, to: { status: 'active' | 'archived' } | { published: boolean }, ask: () => Promise<T>): Promise<T | null> {
    const tell = (sure: boolean, unread = false) => { if (open && open === latest(skill)) editor?.changed(to, sure, unread) }
    try {
      const out = await ask()
      tell(true)
      return out
    } catch (e) {
      if (!answerLost(e)) throw e
      const now = await newest(skill, skill.slug).catch(() => undefined)
      const made = !!now && ('status' in to ? now.status === to.status : now.published === to.published)
      tell(made, now === undefined)
      if (!made) throw now === undefined ? new Unsure() : e
      return null
    }
  }
  const setStatus = (skill: HostedSkill, status: 'active' | 'archived') => inTurn(async () => {
    const page = await setTo(skill, { status }, () => setSkillStatus([skill.itemId ?? ''], status))
    if (page) {
      reads++ // a read that began before this one knows less
      machines = new Map([...machines, ...page.skills.map(row => [row.id, row] as const)])
      following = followers(page)
    } else void readMachines()
    put({ ...(latest(skill) ?? skill), status: (page && machines.get(skill.itemId ?? '')?.status) ?? status })
  })
  async function retry(skill: HostedSkill) {
    await retrySkill(skill.itemId ?? '')
    await readMachines()
  }
  async function unpublish() {
    const skill = unpublishing!
    unpublishing = null
    try {
      await inTurn(async () => {
        const out = await setTo(skill, { published: false }, () => publishSkill(skill.itemId ?? '', false))
        if (out) editor?.rebase(out.before, out.updatedAt)
        // Its text is the one here only if this page had the version before.
        const held = latest(skill) ?? skill
        put({ ...held, published: false, updatedAt: out && held.updatedAt === out.before ? out.updatedAt : held.updatedAt })
      })
      say(`Unpublished ${(latest(skill) ?? skill).slug}. It is a draft again.`)
    } catch (e) {
      say(outcome(e, `${skill.slug} is still published`, `${skill.slug} may or may not still be published. Try again to find out.`), true)
    }
  }
  async function remove() {
    let skill = deleting!
    deleting = null
    try {
      await inTurn(async () => {
        skill = latest(skill) ?? skill
        try { await deleteHostedSkill(skill.slug) } catch (e) {
          // Gone all the same, when the answer was lost or it was deleted somewhere else first.
          if (!answerLost(e) && !(e instanceof ApiError && e.status === 404)) throw e
          const now = await newest(skill, skill.slug).catch(() => undefined)
          if (now !== null) throw now ? e : new Unsure()
        }
        skills = skills.filter(other => other.slug !== skill.slug)
      })
      say(`Deleted ${skill.slug}.`)
      // The person may be writing something else by now.
      if (view.kind === 'edit' && slug === skill.slug) {
        history.replaceState(history.state, '', '/hosting')
        openAddress()
      }
      await tick()
      if (view.kind === 'list' && document.activeElement === document.body) await moved()
    } catch (e) {
      say(outcome(e, `${skill.slug} was not deleted`, `${skill.slug} may or may not be deleted. Try again to find out.`), true)
    }
  }

  // A library skill edited by its item (imported, or kept from a machine): its SKILL.md as reet holds it, saved as the
  // skill's next revision against the revision it was read at. Its other files are kept as they are.
  let itemId = $state('')
  let item = $state<SkillContent | null>(null)
  let itemText = $state('')
  let itemBase = $state('')
  let itemBusy = $state(false)
  let itemError = $state('')
  let itemNotice = $state('')
  // Why the public page could not follow the last save: a warning of its own, not part of the save's success.
  let itemPublicProblem = $state('')
  const itemFiles = $derived(item ? item.files.filter(f => f.path !== 'SKILL.md') : [])
  const itemDirty = $derived(itemText !== itemBase)
  // Where a save goes, for the status it has. Nothing is claimed while that is not known.
  const itemGoes = $derived.by(() => {
    const status = machines.get(itemId)?.status
    return !status ? '' : status === 'archived' ? 'It is Archived, so it stays in reet. ' : following ? 'It goes on machines that follow your library. ' : 'No machine installs it by itself. '
  })
  // The front matter's name does not rename the skill: machines keep it under the library's name.
  const itemContentName = $derived(item ? (parseFrontmatter(itemText)?.fields.name ?? '').trim() : '')
  const itemNameDiffers = $derived(!!item && itemContentName !== '' && itemContentName !== item.name)
  function fromBase64(data: string) {
    const binary = atob(data)
    const bytes = new Uint8Array(binary.length)
    for (let i = 0; i < binary.length; i++) bytes[i] = binary.charCodeAt(i)
    return new TextDecoder().decode(bytes)
  }
  async function loadItem(id: string) {
    itemId = id
    void readMachines()
    try {
      item = await getSkillContent(id)
      const md = item.files.find(f => f.path === 'SKILL.md')
      itemText = itemBase = md ? fromBase64(md.data) : `---\nname: ${item.name}\ndescription: Describe what this skill does and when to use it.\n---\n\n`
    } catch (e) {
      if (!signInEnded(e)) itemError = e instanceof Error ? e.message : String(e)
    }
  }
  async function saveItem(event: SubmitEvent) {
    event.preventDefault()
    if (!item || itemBusy) return
    itemBusy = true; itemError = ''; itemNotice = ''; itemPublicProblem = ''
    const md = { path: 'SKILL.md', data: toBase64(new TextEncoder().encode(itemText)), executable: item.files.find(f => f.path === 'SKILL.md')?.executable ?? false }
    const files = [md, ...item.files.filter(f => f.path !== 'SKILL.md')]
    try {
      const out = await saveSkillContent(item.id, item.revision, files)
      item = { ...item, revision: out.revision, files }
      itemBase = itemText
      itemNotice = `Sorted. Saved ${item.name}. ${itemGoes}The version before stays in its history.`
      itemPublicProblem = out.publicProblem ?? ''
    } catch (e) {
      itemError = e instanceof Error ? e.message : String(e)
    } finally {
      itemBusy = false
    }
  }
</script>

<svelte:window onclickcapture={followed} onpopstate={stepped} onbeforeunload={unload} onpageshow={restored} onfocus={returned}
  ondragover={keepPage} ondrop={keepPage} />

{#if itemId}
  <PageHeader group="Skills & tools" title="Write a skill" lede="Keep it on your machines, or publish it for anyone to install." />
  {#if !canWrite}<p class="notice">Your account is read-only. Ask an admin for publishing access.</p>
  {:else if !item && !itemError}<Skeleton label="Loading the skill…" shape="cards" count={1} />
  {:else}
    <section class="panel editor item-editor" aria-labelledby="item-heading">
      <div class="panel-head">
        <div>
          <h2 id="item-heading">Edit {item?.name ?? 'skill'}</h2>
          <p class="hint">Saving makes a new version. {itemGoes}The version before stays in its history.</p>
        </div>
        <a class="btn quiet" href="/skills">Back to Skills</a>
      </div>
      {#if itemError}<p class="notice bad" role="alert">{itemError}</p>{/if}
      {#if itemNotice}<p class="notice good" role="status">{itemNotice}</p>{/if}
      {#if itemPublicProblem}<p class="notice warn" role="status">{itemPublicProblem}</p>{/if}
      {#if item}
        <form onsubmit={saveItem}>
          <div class="form-block">
            <label for="item-content">SKILL.md</label>
            <textarea id="item-content" bind:value={itemText} rows="18" required spellcheck="false" disabled={itemBusy}></textarea>
            <p class="hint">Keep <code>name: {item.name}</code> in the front matter: each machine keeps the skill under that name.</p>
            {#if itemNameDiffers}<p class="notice warn" role="status">SKILL.md says name: {itemContentName}, but this skill is {item.name}. Saving keeps it {item.name}; changing the name here does not rename it.{#if item.published} Its public page stops following it until the names match.{/if}</p>{/if}
          </div>
          {#if itemFiles.length}
            <div class="form-block">
              <h3>Supporting files</h3>
              <p class="hint">Kept as they are.</p>
              <ul class="file-list">{#each itemFiles as file (file.path)}<li><code>{file.path}</code></li>{/each}</ul>
            </div>
          {/if}
          <div class="actions"><button class="btn primary" disabled={itemBusy || !itemDirty} aria-busy={itemBusy}>{itemBusy ? 'Saving…' : 'Save'}</button></div>
        </form>
      {/if}
    </section>
  {/if}
{:else if view.kind === 'edit'}
  {#key view}
    <SkillEditor bind:this={editor} skill={open} start={view.start} row={machines.get(open?.itemId ?? '')} {following} {username} {prefix} taken={skills.map(skill => skill.slug)} {canWrite} titleId={TITLE} menu={open && canWrite ? menuFor(open) : []}
      bind:unsaved bind:clearance {latest} {newest} onsaved={saved} onstatus={setStatus} onretry={retry} onclaimed={name => (username = name)} onprefix={() => (prefixAsked = true)} />
  {/key}
{:else if view.kind === 'import'}
  <PageHeader group="Write a skill" groupHref="/hosting" titleId={TITLE} title="Import skills" lede="Bring in skills you already have as files." />
  <ImportSkills {skills} {prefix} {following} bind:unsaved onsaved={skill => put(skill)} ondone={message => { say(message); void readMachines(); void go('/hosting') }} />
{:else}
  <PageHeader group="Skills & tools" titleId={TITLE} title="Write a skill" lede="Teach your agents something once. Keep it on your machines, or publish it for anyone to install.">
    {#snippet actions()}
      {#if canWrite}
        <button type="button" class="btn" disabled={!ready} onclick={() => void go('/hosting?import')}>Import skills</button>
        <button type="button" class="btn primary" disabled={!ready} onclick={() => { opened(); starting = true }}>New skill</button>
      {/if}
    {/snippet}
  </PageHeader>
  {#if username && canWrite}<p class="hint as">Publishing as <strong>{username}</strong></p>{/if}
  <WrittenSkills {skills} {machines} {userId} {canWrite} {loading} {error} {menuFor} {timeZone} {dateFormat} onretry={() => { void load(); void readMachines() }} onnew={() => { opened(); starting = true }} />
{/if}

<div style:--sync-dock-clearance={view.kind === 'edit' && clearance ? `${clearance}px` : undefined}>
  <FeedbackToast message={said?.text ?? ''} resetKey={saidCount} tone={said?.bad ? 'bad' : 'ok'} duration={said?.bad ? 0 : undefined} ondismiss={() => (said = null)} />
</div>

{#if starting}<NewSkill onstart={body => start(blankSkill(body))} onfile={file => { starting = false; void startFromFile(file) }} onclose={() => { starting = false; closed() }} />{/if}
{#if byHand}<CopyByHand {...byHand} onclose={() => (byHand = null)} />{/if}
{#if leaving}
  <ConfirmDialog title={view.kind === 'import' ? 'Discard these imports?' : 'Discard your changes?'} danger confirmLabel={view.kind === 'import' ? 'Discard imports' : 'Discard and continue'}
    body={view.kind === 'import' ? 'You have chosen skills that are not imported yet. Leaving now discards that list.' : slug ? `You have unsaved changes to ${slug}. Leaving now discards them.` : 'You are partway through a new skill. Leaving now discards what you have written.'}
    oncancel={() => (leaving = null)} onconfirm={() => { const run = leaving; leaving = null; run?.() }} />
{/if}
{#if deleting}
  {@const row = machines.get(deleting.itemId ?? '')}
  <ConfirmDialog title={`Delete ${deleting.slug}?`} confirmLabel="Delete skill" danger oncancel={() => (deleting = null)} onconfirm={remove}
    body={`${(row && deleteConfirm([row])?.body) ?? 'This permanently deletes your writing and its supporting files, and takes the skill off machines that follow your library.'}${deleting.published ? ' Its public page and install command stop working; copies other people installed stay with them.' : ''}`} />
{/if}
{#if unpublishing}
  <ConfirmDialog title={`Unpublish ${unpublishing.slug}?`} confirmLabel="Unpublish" oncancel={() => (unpublishing = null)} onconfirm={unpublish}
    body="Its public page and install command stop working, and copies other people installed stay with them. The skill stays here as a draft, and on your machines if it is on them." />
{/if}

<style>
  .panel { background: var(--card); border: 1px solid var(--line); border-radius: 14px; padding: 24px; min-width: 0; }
  .panel h2 { margin: 0; font-size: 1.1rem; }
  .panel-head { display: flex; align-items: flex-start; justify-content: space-between; gap: 12px; }
  form { display: flex; flex-direction: column; gap: 10px; }
  .form-block { display: grid; gap: 8px; padding: 16px; border: 1px solid var(--line); border-radius: 12px; background: var(--bg); }
  .form-block h3 { margin: 0; font-size: .9rem; }
  label { font-weight: 600; }
  textarea, code { font-family: var(--mono); }
  textarea { resize: vertical; }
  .file-list { list-style: none; margin: 0; padding: 0; display: grid; gap: 6px; }
  .actions { display: flex; flex-wrap: wrap; align-items: center; gap: 12px; margin-top: 12px; }
  .hint { margin: 0; color: var(--muted); font-size: 0.875rem; }
  .as { margin: -8px 0 12px; }
  .item-editor code { font-size: 0.875rem; }
  /* Each notice wears its tone in the app's colours, which follow light and dark: done, a warning, a refusal. */
  .notice { margin: 12px 0 0; padding: 8px 12px; border: 1px solid var(--line); border-left-width: 4px; border-radius: 10px; background: var(--card); color: var(--ink); }
  .notice.good { border-color: color-mix(in srgb, var(--good) 45%, var(--line)); border-left-color: var(--good); background: color-mix(in srgb, var(--good) 7%, var(--card)); }
  .notice.bad { border-color: color-mix(in srgb, var(--bad) 45%, var(--line)); border-left-color: var(--bad); background: color-mix(in srgb, var(--bad) 7%, var(--card)); }
  .notice.warn { border-color: color-mix(in srgb, var(--warn) 45%, var(--line)); border-left-color: var(--warn); background: color-mix(in srgb, var(--warn) 9%, var(--card)); }
  @media (max-width: 720px) { .panel { padding: 16px; } }
</style>
