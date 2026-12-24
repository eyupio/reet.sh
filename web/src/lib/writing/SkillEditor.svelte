<script module lang="ts">
  /** What a new skill starts from. `typed` is text from the person's own file, so leaving it asks. */
  export type Start = { slug: string; content: string; typed: boolean }
  export const blankSkill = (body = ''): Start => ({ slug: '', content: `---\nname: \ndescription: \n---\n\n${body}`, typed: false })
</script>

<script lang="ts">
  import { onDestroy, tick } from 'svelte'
  import { ApiError, renameHostedSkill, saveHostedSkill, type HostedSkill, type SkillRow } from '../api'
  import ConfirmDialog from '../ConfirmDialog.svelte'
  import Markdown from '../Markdown.svelte'
  import MoreMenu, { type MenuItem } from '../MoreMenu.svelte'
  import PageHeader from '../PageHeader.svelte'
  import { missingFromDraft, readDraft, readyToPublish, saveBar, underName, writeDraft } from '../skillDraft'
  import { MAX_BUNDLE_BYTES, addPrefix, parseFrontmatter, sanitizeSkillName } from '../skillImport'
  import { elapsed } from '../time'
  import OnMachines from './OnMachines.svelte'
  import PublishSkill from './PublishSkill.svelte'
  import SkillFiles from './SkillFiles.svelte'
  import { chosenFiles, readText } from './files'
  import { MARKS, answerLost, inTurn, isOurs, machineLine, outcome, perhaps, publishesOn, reason, sameFiles, type Version } from './written'

  type Draft = { slug: string; content: string; files: Record<string, string> }

  let { skill, start, row, following, username, prefix, taken, canWrite, titleId, menu, unsaved = $bindable(false), clearance = $bindable(0), latest, newest, onsaved, onstatus, onretry, onclaimed, onprefix }: {
    /** The skill as reet holds it, or null until a new one is saved. */
    skill: HostedSkill | null
    start: Start
    /** Its row on the Skills page, when that could be read. */
    row?: SkillRow
    /** How many machines install skills by themselves: see followers. Null too while the page was not read. */
    following: number | null
    username: string
    prefix: string
    taken: string[]
    canWrite: boolean
    titleId: string
    menu: MenuItem[]
    unsaved?: boolean
    /** How far up the screen the save bar reaches, for what floats above it. */
    clearance?: number
    /** The page's copy of a skill as it is now, or undefined once it was deleted here. */
    latest: (skill: HostedSkill) => HostedSkill | undefined
    /** The skill as reet has it now, whatever its name, or else the one of this name; null when there is none. */
    newest: (skill: HostedSkill | null, name: string) => Promise<HostedSkill | null>
    /** `was` is the name it had, or '' for a new skill. `here`: this editor is still the one on the page. */
    onsaved: (skill: HostedSkill, was: string, here: boolean) => void
    onstatus: (skill: HostedSkill, status: 'active' | 'archived') => Promise<void>
    onretry: (skill: HostedSkill) => Promise<void>
    /** The person chose this username while publishing. */
    onclaimed: (username: string) => void
    /** They went to change the prefix, on another page. */
    onprefix: () => void
  } = $props()

  const textOf = (from: HostedSkill): Draft => ({ slug: from.slug, content: from.content, files: from.files })
  // svelte-ignore state_referenced_locally
  let draft = $state.raw<Draft>(skill ? textOf(skill) : { slug: start.slug, content: start.content, files: {} })
  // What reet holds, as far as this page knows: a draft that differs from it is unsaved.
  // svelte-ignore state_referenced_locally
  let kept = $state.raw<Draft>(!skill && start.typed ? { slug: '', content: '', files: {} } : draft)
  // The version the draft is based on. It is the draft's own: the page's copy of the skill may be read again under it.
  // svelte-ignore state_referenced_locally
  let base = skill?.updatedAt ?? 0
  /** This page made the version `now`, with the text of `before`. */
  export function rebase(before: number, now: number) { if (base === before) base = now }
  // The versions that are this page's own: the one it shows, and each one it sent whose answer was lost.
  // svelte-ignore state_referenced_locally
  let known: Version[] = skill ? [skill] : []
  /** The page changed who gets the skill, or may have, when the answer was lost. `unread`: reet could not be asked which. */
  export function changed(to: Partial<Version>, sure: boolean, unread: boolean) {
    known = sure ? known.map(had => ({ ...had, ...to })) : perhaps(known, to)
    if (to.published !== undefined) doubt = unread
  }
  // Whether the skill is public is not known, and then the page says neither.
  let doubt = $state(false)
  const change = (to: Partial<Draft>) => (draft = { ...draft, ...to })
  const dirty = $derived(draft.slug !== kept.slug || draft.content !== kept.content || !sameFiles(draft.files, kept.files))
  $effect(() => { unsaved = dirty })

  // The fields and the plain file are two views of one text, draft.content. Null fields: the header can't be read simply.
  const fields = $derived(readDraft(draft.content))
  const header = $derived(parseFrontmatter(draft.content))
  const description = $derived(fields?.description ?? header?.fields.description ?? '')
  const body = $derived(fields?.body ?? header?.body ?? draft.content)
  // svelte-ignore state_referenced_locally
  let plain = $state(!fields)
  $effect(() => { if (!fields) plain = true })
  const published = $derived(skill?.published ?? false)

  // Of a header the fields can't show, only the server can say what is missing.
  const missing = $derived(missingFromDraft(fields ? { slug: draft.slug, description, body } : { slug: draft.slug, description: 'x', body: 'x' }))
  const contentName = $derived((header?.fields.name ?? '').trim())
  const nameDiffers = $derived(!!draft.slug && !!contentName && contentName !== draft.slug)
  const renaming = $derived(!!skill && draft.slug !== '' && draft.slug !== skill.slug)
  const prefixed = $derived(!!prefix && (!draft.slug || draft.slug.startsWith(prefix)))
  const shortName = $derived(prefixed ? draft.slug.slice(prefix.length) : draft.slug)
  const ready = $derived([...readyToPublish({ slug: draft.slug, description, body }), ...(username ? [] : [{ says: 'Username, chosen when you publish', ok: false }])])

  function setName(value: string) {
    const clean = sanitizeSkillName(value)
    const short = prefix && clean.startsWith(prefix) ? clean.slice(prefix.length) : clean
    const slug = short && prefix ? `${prefix}${short}` : short
    change({ slug, content: writeDraft(draft.content, { name: slug }) })
  }
  // The prefix was changed on another page: a skill not saved yet takes the new one, once the Publish dialog, which shows its
  // address, is closed. One that is saved keeps its name, and the page says that it has no such prefix.
  // svelte-ignore state_referenced_locally
  let hadPrefix = prefix
  $effect(() => {
    if (publishing || prefix === hadPrefix) return
    const was = hadPrefix
    hadPrefix = prefix
    if (!skill && draft.slug.startsWith(was)) setName(draft.slug.slice(was.length))
  })
  function matchName() {
    failed = ''
    change({ content: underName(draft.content, draft.slug) })
  }

  let failed = $state('')
  // reet holds a version the page did not show when the save was pressed, and `kept` is that one: see saveBar.
  let news = $state<'' | 'theirs' | 'ours'>('')
  // The save that failed, or was stopped, had given the skill its new name by then.
  let moved = $state(false)
  // It was taken off the machines for a publish that then failed, or was stopped.
  let off = $state(false)
  // The last save wrote the skill again, as it had been deleted somewhere else.
  let revived = $state(false)
  // What it resolves to is the skill as saved, or null when it was not.
  let saving = $state.raw<Promise<HostedSkill | null> | null>(null)
  // A save can answer after the person has gone to another skill, when the props are that skill's.
  let here = true
  onDestroy(() => { here = false })
  // svelte-ignore state_referenced_locally
  let savedAt = $state(skill?.updatedAt ?? 0)
  let minutes = $state(0)
  $effect(() => { const timer = setInterval(() => minutes++, 30_000); return () => clearInterval(timer) })
  const ago = $derived.by(() => { void minutes; const age = elapsed(savedAt); return age === 'just now' ? age : `${age} ago` })
  const saveState = $derived(saveBar({ published, active: skill?.status === 'active', saved: !!skill, dirty, busy: !!saving, failed, missing: missing?.says ?? '', news, moved, off, becomes: renaming ? draft.slug : '', revived, doubt }))
  const LABELS = { save: 'Save draft', publish: 'Publish…', update: 'Save and update public page', view: 'View public page' }

  const id = $props.id()
  let bar = $state<HTMLElement>()
  let barHeight = $state(0)
  // The bar rests at the foot of the screen, and goes up with the end of the page.
  const measure = () => { clearance = bar ? Math.round(innerHeight - bar.getBoundingClientRect().top) + 12 : 0 }
  $effect(() => { void [barHeight, tab]; measure() })

  const TAKEN = 'You already have a skill with this name. Give this one another name, or open that one from your skills.'
  /** Whether it can be sent. If not, the bar says why and the field to change has the focus. */
  function sendable(): boolean {
    failed = ''
    moved = off = false
    if (missing) { void focusOn(missing.field); return false }
    if (nameDiffers) failed = `SKILL.md says name: ${contentName}, but this skill is ${draft.slug}. Make them match to save: use the Match name button under the name, or edit the header.`
    else if (prefix && !draft.slug.startsWith(prefix) && draft.slug !== skill?.slug) failed = `Skill names must start with ${prefix}. Add the prefix or change it in Account → Profile.`
    else if (!skill && taken.includes(draft.slug)) failed = TAKEN
    if (failed) void focusOn('name')
    return !failed
  }
  async function focusOn(field: 'name' | 'description' | 'body') {
    if (field === 'body') tab = 'write'
    await tick()
    document.getElementById(`${id}-${field}`)?.focus()
  }

  type Sent = { draft: Draft; description: string; status: 'active' | 'archived'; publish: boolean; /** The name the page has it under. */ was: string; /** The name it had when this was pressed. */ named: string; revived: boolean; tries: number }
  /** Saves the draft as it is now, after a save already on its way. `publish` puts it on the public page too, and says whether it
   *  goes on the machines. */
  async function save(publish?: { on: boolean }): Promise<HostedSkill | null> {
    while (saving) await saving
    unpublished = ''
    if (!sendable()) return null
    // Where it goes is asked of a new skill, by the switch, and of one that is published, by the dialog.
    const name = skill?.slug ?? '', status = (publish ? publish.on : !skill && wanted) ? 'active' : 'archived'
    const sent: Sent = { draft, description, status, publish: !!publish, was: name, named: name, revived: false, tries: 0 }, from = skill
    saving = inTurn(() => send(sent, from))
    let saved: HostedSkill | null = null
    try { saved = await saving } finally { saving = null }
    // A skill that reet had already keeps its place, whatever the save says. turn() sees to it itself. A plain save takes nothing
    // off the machines that the person did not switch off: it may have been put there somewhere else.
    if (saved && saved.status !== status && (publish ? saved.published : !from && (status === 'active' || turnedOff)) && !turning) await place(saved, status)
    // The same for words changed since that save, which stopped this one: they are saved once the skill is off the machines.
    if (!saved && !publish && !from && turnedOff && here && news === 'ours' && !turning) {
      news = ''
      await turn(false)
      if (here && !refused && !published) return save()
      news = 'ours'
    }
    await tick()
    // The button pressed may have gone with what it did.
    if (document.activeElement === document.body) bar?.focus()
    return saved
  }
  async function place(saved: HostedSkill, status: 'active' | 'archived') {
    const to = status === 'active'
    turning = true
    wanted = to
    refused = ''
    try { await onstatus(saved, status) } catch (e) {
      failed = `${saved.published ? 'Published' : 'Saved'}. ${outcome(e, `It could not be ${to ? 'put on' : 'taken off'} your machines`, 'it may or may not be on your machines.')}`
    } finally { turning = false }
  }
  async function send(sent: Sent, from: HostedSkill | null): Promise<HostedSkill | null> {
    const was = from && latest(from)
    if (was === undefined) return null // deleted here while this waited its turn
    const text = sent.draft
    // Whether it has its new name by now, though its words were not saved.
    const renamed = () => !!from && sent.named !== text.slug && latest(from)?.slug === text.slug
    // Who gets the words is what the page shows, or what the person answered in the Publish dialog. When more would get them, the
    // save is refused and the person told.
    const version: Version = { ...text, published: sent.publish || !!was?.published, status: was && !sent.publish ? was.status : sent.status }
    try {
      let saved: HostedSkill | null = null
      if (was && was.slug !== text.slug) {
        const moved = await renameHostedSkill(was.slug, text.slug, base)
        adopt(moved, sent)
        known = [{ ...moved, status: version.status }]
        // The new name was the whole change.
        if (!sent.publish && moved.content === text.content && sameFiles(moved.files, text.files)) saved = moved
      }
      return done(saved ?? await saveHostedSkill({ ...version, description: sent.description, createdAt: 0, ...(was ? { updatedAt: base } : { updatedAt: 0, new: true }) }), sent)
    } catch (e) {
      const { code, status } = e instanceof ApiError ? e : { code: '', status: 0 }, lost = answerLost(e)
      // A save leaves a skill that is there already on or off the machines, as it is.
      if (lost) known = perhaps(isOurs(version, known) ? known : [...known, { ...version, status: was?.status ?? version.status }], { slug: text.slug })
      const read = lost || code === 'hosted_skill_changed' || status === 404 || (code === 'hosted_name_taken' && !from)
      const found = read ? await newest(from, from?.slug ?? text.slug).catch(() => undefined) : undefined
      if (found && lost && isOurs(found, [version])) return done(found, sent)
      // Deleted somewhere else: written again, and public only once that is asked for again.
      if (found === null && from) return send({ ...sent, publish: false, status: 'archived', revived: true }, null)
      if (found) {
        const ours = isOurs(found, known)
        if (!ours && !from) {
          onsaved(found, sent.was, false)
          failed = TAKEN
          if (here) void focusOn('name')
          return null
        }
        if (!ours || (found.published && !version.published) || (found.status === 'active' && version.status !== 'active')) {
          // The name it was given there, unless another was typed here.
          if (!ours && draft.slug === kept.slug) change({ slug: found.slug, content: underName(draft.content, found.slug) })
          moved = renamed()
          adopt(found, sent)
          news = ours ? 'ours' : 'theirs'
          return null
        }
        // Based on what an earlier change of this page made, unless this one is all that was lost, and never arrived.
        if (sent.tries < 2 && !(lost && found.updatedAt === base)) {
          adopt(found, sent)
          return send({ ...sent, tries: sent.tries + 1 }, found)
        }
      }
      moved = renamed()
      if (lost && found === undefined) {
        if (version.published !== !!was?.published) doubt = true
        failed = `${moved ? 'The new name is saved. ' : ''}reet could not be reached, so ${sent.publish ? 'this skill may or may not be published' : `your ${moved ? 'other ' : ''}changes may or may not be saved`}. Try again to find out.`
      } else failed = `${moved ? 'The new name is saved, but not your other changes. ' : ''}${sent.publish ? 'This skill was not published: ' : ''}${reason(e)}`
      // Nothing to look at on the page first, unless it was refused for a change made somewhere else.
      if (sent.publish && (lost || !read)) unpublished = failed
      return null
    }
  }
  /** What reet has is what the draft is measured against from here on, and what the page shows. */
  function adopt(found: HostedSkill, sent: Sent) {
    kept = textOf(found)
    known = [found]
    base = found.updatedAt
    refused = ''
    doubt = false
    onsaved(found, sent.was, here)
    sent.was = found.slug
  }
  function done(saved: HostedSkill, sent: Sent) {
    // What was typed since the press stays, and is unsaved.
    if (draft === sent.draft) draft = textOf(saved)
    adopt(saved, sent)
    news = ''
    moved = false
    revived = sent.revived
    savedAt = Date.now()
    return saved
  }
  async function press(action: 'save' | 'publish' | 'update') {
    if (saving) return
    if (action !== 'publish') await save()
    else if (sendable()) {
      opener = document.activeElement as HTMLElement
      publishing = { name: draft.slug, on: !skill || publishesOn(on ? 'active' : 'archived', wasPublic ? undefined : row?.shelfId) }
    }
  }

  // The Publish dialog is open, on the skill of this name, with its switch starting so unless the person has answered it before.
  let publishing = $state.raw<{ name: string; on: boolean } | null>(null)
  // Their last answer, until the skill is public or they use the page's own switch.
  let answer = $state<boolean | null>(null)
  // Its row may be from before a publish made here.
  let wasPublic = false
  // Not while the dialog is open: it shows the answer until the machines are told.
  $effect(() => { if (published && !publishing) { wasPublic = true; answer = null } })
  let opener: HTMLElement | null = null
  // Why the last publish failed, when there is nothing to see on the page before it is tried again.
  let unpublished = ''
  async function closePublish() {
    publishing = null
    await tick()
    if (failed === TAKEN) await focusOn('name')
    else (opener?.isConnected ? opener : bar)?.focus({ preventScroll: true })
  }
  async function publish(on: boolean) {
    await turned // a press on the page's own switch, before this one
    if (!skill && prefix !== hadPrefix) {
      await closePublish() // which gives it the new name
      failed = `Your prefix was changed, so this skill is ${draft.slug} now. It was not published.`
      return
    }
    let took = off
    // Off its machines before it has the words, so they never get there.
    if (!on && skill?.status === 'active') try {
      await onstatus(skill, 'archived')
      took = true
    } catch (e) {
      // One that was deleted is on no machine, and the save sees to the rest.
      if (!(e instanceof ApiError && e.status === 404)) {
        failed = unpublished = outcome(e, 'This skill was not published, as it could not be taken off your machines', 'this skill may or may not be on your machines. It was not published.')
        throw new Error(unpublished)
      }
    }
    const saved = await save({ on })
    if (!saved?.published) off = took
    if (unpublished) throw new Error(saveState.says)
    await closePublish()
  }

  // The switch. One press is one change: it waits for a save on its way, and presses until the answer count for nothing.
  let turning = $state(false)
  let wanted = $state(false)
  // The person's last press was off. A new skill may be on the machines all the same, by a save whose answer was lost.
  let turnedOff = false
  let refused = $state('')
  let turned = Promise.resolve()
  const line = $derived(skill && machineLine(skill, row))
  const on = $derived(turning || !skill ? wanted : skill.status === 'active')
  const machineWords = $derived.by(() => {
    if (refused) return refused
    if (!skill) return on ? 'Goes on machines using Existing sync once it is saved' : 'Stays in reet until you switch this on'
    if (turning) return on ? 'Switching on…' : 'Coming off your machines…'
    if (line?.text) return `${MARKS[line.tone]} ${line.text}`
    return on ? 'Goes on machines using Existing sync' : 'Saved in reet, not on your machines'
  })
  // What went wrong with it, or is under way, is said first.
  const alone = $derived(on && following === 0 && !refused && !turning && (!line?.text || line.tone === 'off') ? (skill ? 'Add it to' : 'Save it, add it to') : '')
  async function turn(to: boolean) {
    const status = to ? 'active' : 'archived'
    turning = true
    wanted = to
    turnedOff = !to
    refused = failed = ''
    off = false
    answer = null
    try {
      let target = skill
      if (saving) {
        // One that reet has, as this save may have found, comes off whether or not it was saved.
        target = (await saving) ?? (to ? null : here ? skill : target)
        if (!target) { wanted = false; return }
      }
      if (!target) {
        // A new skill starts as the switch says. With nothing missing it is saved now, as turning on any draft does.
        if (!to || missing) return
        target = await save()
        wanted = !!target
      } else if (to && !target.published && dirty && !news && here) target = await save()
      if (target && target.status !== status) await onstatus(target, status)
    } catch (e) {
      refused = outcome(e, to ? 'Not switched on' : 'Not switched off', 'this skill may or may not be on your machines. Try again to find out.')
    } finally {
      turning = false
    }
  }
  let retrying = $state(false)
  async function retry() {
    if (!skill || retrying) return
    retrying = true
    refused = ''
    try { await onretry(skill) } catch (e) { refused = reason(e) } finally { retrying = false }
  }

  type Tab = 'write' | 'preview' | 'files'
  const TABS: Tab[] = ['write', 'preview', 'files']
  let tab = $state<Tab>('write')
  function tabKeys(event: KeyboardEvent) {
    const at = TABS.indexOf(tab)
    const to = event.key === 'ArrowRight' ? at + 1 : event.key === 'ArrowLeft' ? at - 1 : event.key === 'Home' ? 0 : event.key === 'End' ? TABS.length - 1 : null
    if (to === null) return
    event.preventDefault()
    tab = TABS[(to + TABS.length) % TABS.length]
    document.getElementById(`${id}-tab-${tab}`)?.focus()
  }

  // A field has \n for every line end; the file keeps its own.
  const shown = (text: string) => text.replaceAll('\r\n', '\n')
  const typed = (value: string) => (draft.content.includes('\r\n') ? value.replaceAll('\n', '\r\n') : value)

  let uploader = $state<HTMLInputElement>()
  let replacing = $state.raw<string | null>(null)
  async function upload(file: File) {
    failed = ''
    if (file.size > MAX_BUNDLE_BYTES) { failed = `${file.name} is over 2 MiB, the most a skill can be.`; return }
    const text = readText(new Uint8Array(await file.arrayBuffer()))
    if (text === null) failed = `${file.name} is not text, so it can't be a SKILL.md. Nothing here has changed.`
    // The name and the use are in the text; a new skill takes the file's name as well.
    else if (draft.content !== kept.content || (!skill && draft.slug !== kept.slug)) replacing = text
    else replace(text)
  }
  function replace(content: string) {
    replacing = null
    tab = 'write'
    plain = !readDraft(content)
    const name = parseFrontmatter(content)?.fields.name ?? ''
    if (skill || !name) change({ content })
    else { const slug = addPrefix(sanitizeSkillName(name), prefix); change({ slug, content: writeDraft(content, { name: slug }) }) }
  }

  const items = $derived<MenuItem[]>([
    { label: 'Upload a SKILL.md', run: () => uploader?.click() },
    plain ? { label: 'Edit with the fields', disabled: !fields, run: () => { plain = false; void focusOn('body') } }
      : { label: 'Edit as plain SKILL.md', run: () => { plain = true; void focusOn('body') } },
    ...(menu.length ? ['line' as const, ...menu] : []),
  ])
</script>

<svelte:window onscroll={measure} onresize={measure} />

<div class="head">
  <PageHeader group="Write a skill" groupHref="/hosting" {titleId} title={skill?.slug ?? (draft.slug || 'New skill')} lede={doubt ? 'reet could not be reached, so this may or may not be public.' : published ? 'Anyone can read and install this.' : 'Only you can see this.'}>
    {#snippet badge()}{#if !doubt}<span class="pill" class:published>{published ? 'Published' : 'Draft'}</span>{/if}{/snippet}
    {#snippet actions()}{#if canWrite}<MoreMenu label={`More for ${skill?.slug ?? (draft.slug || 'this skill')}`} {items} />{/if}{/snippet}
  </PageHeader>
</div>
<input class="vh" type="file" accept=".md" tabindex="-1" aria-hidden="true" bind:this={uploader} onchange={event => { const [chosen] = chosenFiles(event); if (chosen) void upload(chosen.file) }} />

<div class="editor">
  <section class="card writing" aria-label="The skill">
    <div class="tabs" role="tablist" aria-label="The skill">
      {#each TABS as name (name)}
        <button type="button" role="tab" id={`${id}-tab-${name}`} aria-selected={tab === name} aria-controls={`${id}-panel-${name}`} tabindex={tab === name ? 0 : -1}
          onclick={() => (tab = name)} onkeydown={tabKeys}>{name === 'write' ? 'Write' : name === 'preview' ? 'Preview' : 'Files'}{#if name === 'files'}{' '}<small>{Object.keys(draft.files).length}</small>{/if}</button>
      {/each}
    </div>
    <!-- Hidden, not removed, so the text field keeps its place and its undo. -->
    <div role="tabpanel" id={`${id}-panel-write`} aria-labelledby={`${id}-tab-write`} hidden={tab !== 'write'}>
      {#if plain}
        <p class="about" class:warn={!fields}>
          {#if fields}This is the whole SKILL.md, header and all.
          {:else if header}! This header is written in a way the fields can't show, so this is the whole file, just as it is. Saving keeps it that way.
          {:else}! There is no header at the top for the fields to show, so this is the whole file. Start it with a line of ---, then name: and description:, then --- again.{/if}
        </p>
        <textarea id={`${id}-body`} class="text" aria-label="SKILL.md" value={shown(draft.content)} oninput={event => change({ content: typed(event.currentTarget.value) })} readonly={!canWrite} spellcheck="false"></textarea>
      {:else}
        <textarea id={`${id}-body`} class="text" aria-label="Instructions" value={shown(body)} oninput={event => change({ content: writeDraft(draft.content, { body: event.currentTarget.value }) })} readonly={!canWrite} placeholder="What should an agent do, step by step?"></textarea>
      {/if}
    </div>
    <div class="preview" role="tabpanel" id={`${id}-panel-preview`} aria-labelledby={`${id}-tab-preview`} hidden={tab !== 'preview'}>
      {#if tab === 'preview'}{#if body.trim()}<Markdown text={body} />{:else}<p class="hint">Nothing to preview yet.</p>{/if}{/if}
    </div>
    <div role="tabpanel" id={`${id}-panel-files`} aria-labelledby={`${id}-tab-files`} hidden={tab !== 'files'}>
      <SkillFiles files={draft.files} content={draft.content} {canWrite} onchange={files => change({ files })} />
    </div>
  </section>

  <div class="side">
    <section class="card" aria-label="Name and use">
      <label for={`${id}-name`}>Name</label>
      <div class="name">
        {#if prefixed}<span class="prefix" id={`${id}-prefix`}>{prefix}</span>{/if}
        <input id={`${id}-name`} value={shortName} oninput={event => setName(event.currentTarget.value)} onchange={event => (event.currentTarget.value = shortName)} maxlength={prefixed ? 64 - prefix.length : 64}
          readonly={!canWrite} aria-describedby={prefixed ? `${id}-prefix` : undefined} placeholder="release-notes" autocomplete="off" autocapitalize="off" spellcheck="false" />
      </div>
      {#if canWrite && prefixed}<p class="hint change">New names start with <code>{prefix}</code>. <a href="/account/profile" target="_blank" rel="noopener" aria-describedby={`${id}-change`} onclick={onprefix}>Change it</a><span class="vh" id={`${id}-change`}>Opens your profile in a new tab</span></p>{/if}
      {#if canWrite && prefix && skill && !skill.slug.startsWith(prefix) && !prefixed}
        <p class="warn" role="status">! This skill predates your <code>{prefix}</code> prefix. <button type="button" class="inline" onclick={() => setName(draft.slug)}>Add prefix</button></p>
      {/if}
      {#if renaming}
        <p class="warn" role="status">! Renaming {skill?.slug} to {draft.slug}{published ? ' changes its public URL and install command.' : '.'} Your library, lists and tags move with it.</p>
      {/if}
      {#if nameDiffers}
        <p class="warn" role="status">! SKILL.md says name: {contentName}, but this skill is {draft.slug}. They must match before it can be saved. {#if canWrite}<button type="button" class="inline" onclick={matchName}>Match name</button>{/if}</p>
      {/if}
      <label for={`${id}-description`}>When should an agent use it?</label>
      <!-- It is one line of the header, so Enter does nothing in it. -->
      <textarea id={`${id}-description`} rows="3" value={description} oninput={event => change({ content: writeDraft(draft.content, { description: event.currentTarget.value }) })} onkeydown={event => { if (event.key === 'Enter' && !event.isComposing) event.preventDefault() }}
        readonly={!canWrite} disabled={!fields} aria-describedby={`${id}-use`}></textarea>
      <p class="hint" id={`${id}-use`}>{fields ? 'Agents read this line to decide whether to open the skill.' : 'Edit this in the file: its header is written in a way this field can\'t change.'}</p>
      {#if fields?.also.length}<p class="hint">Also sets {fields.also.join(', ')}. Edit as plain SKILL.md to change {fields.also.length === 1 ? 'it' : 'them'}.</p>{/if}
    </section>

    {#if canWrite}
      <section class="card on-machines" aria-label="Machines">
        <OnMachines {on} busy={turning} words={machineWords} {alone} bad={!!refused || (!turning && line?.tone === 'bad')} onchange={to => { if (!turning) turned = turn(to) }} />
        <!-- Only for the copy reet itself makes: what failed on a machine is tried again on the Skills page. -->
        {#if line?.retry && row?.health.state === 'fetch-failed'}<button type="button" class="btn" aria-disabled={retrying} aria-busy={retrying} onclick={retry}>Try again</button>{/if}
      </section>
      {#if !published}
        <section class="card ready">
          <h2>Ready to publish?</h2>
          <ul>
            {#each ready as item (item.says)}<li class:ok={item.ok}><span aria-hidden="true">{item.ok ? '✓' : '·'}</span> <span>{item.says}{#if item.ok}<span class="vh">, done</span>{/if}</span></li>{/each}
          </ul>
        </section>
      {/if}
    {/if}
  </div>

  {#if canWrite}
    <div class="bar" data-floating-clearance role="region" aria-label="Save your skill" tabindex="-1" bind:this={bar} bind:offsetHeight={barHeight}>
      {#if saveState.tone}<p class={saveState.tone} role="alert">{saveState.says}</p>
      {:else}<p><span role="status">{saveState.says}</span>{#if saveState.says === 'Saved'}{' '}<span>{ago}</span>{/if}</p>{/if}
      <div class="buttons">
        {#each saveState.actions as action (action)}
          {#if action === 'view' && username}<a class="btn" href={`/${username}/${skill?.slug}`} target="_blank" rel="noopener noreferrer">{LABELS.view}</a>
          {:else if action !== 'view'}
            <button type="button" class="btn" class:primary={action !== 'save'} aria-disabled={!!saving} aria-busy={!!saving && action !== 'publish'} onclick={() => press(action)}>{action === 'publish' ? LABELS.publish : news === 'theirs' ? 'Save over it' : renaming ? 'Rename and save' : LABELS[action]}</button>
          {/if}
        {/each}
      </div>
    </div>
  {/if}
</div>

{#if publishing}
  <PublishSkill name={publishing.name} {username} {following} files={Object.keys(draft.files).length} on={answer ?? publishing.on} onanswer={to => (answer = to)} onpublish={publish} {onclaimed} oncancel={closePublish} />
{/if}
{#if replacing !== null}
  <ConfirmDialog title="Replace what you have written?" body="The file takes the place of everything written here, which is not saved. Your supporting files stay." confirmLabel="Replace it" danger oncancel={() => (replacing = null)} onconfirm={() => replace(replacing!)} />
{/if}

<style>
  .head :global(.more) { width: 40px; height: 40px; border: 1px solid var(--line-strong); background: var(--card); color: var(--ink); }
  .head :global(.more:hover) { border-color: var(--muted); }
  /* ⋯ is all there is to do up here, so it stays beside the title on a phone. */
  .head :global(.page-heading) { grid-template-columns: minmax(0, 1fr) auto; grid-template-areas: 'group group' 'title actions' 'lede lede'; }
  .head :global(.actions) { margin-top: 0; }
  .pill { display: inline-block; vertical-align: middle; padding: 2px 8px; border: 1px solid var(--line); border-radius: 6px; color: var(--muted); font: 400 0.875rem/1.4 var(--sans); letter-spacing: 0; }
  .pill.published { border-color: color-mix(in srgb, var(--good) 45%, var(--line)); color: var(--good); }

  .editor { display: grid; grid-template-columns: minmax(0, 1fr) 300px; align-items: start; gap: 16px; }
  .side { display: grid; grid-template-columns: minmax(0, 1fr); gap: 12px; }
  .card { min-width: 0; border: 1px solid var(--line); border-radius: 12px; background: var(--card); }
  .side .card { display: grid; grid-template-columns: minmax(0, 1fr); gap: 8px; padding: 16px; }
  p { margin: 0; overflow-wrap: anywhere; }
  .hint, .warn, .bad, .about { font-size: 0.875rem; }
  .hint, .about { color: var(--muted); }
  .warn { color: var(--warn); }
  .bad { color: var(--bad); }

  .tabs { display: flex; gap: 4px; padding: 8px; border-bottom: 1px solid var(--line); }
  .tabs button { min-height: 36px; padding: 4px 12px; border: 0; border-radius: 8px; background: none; color: var(--muted); font-weight: 500; cursor: pointer; }
  .tabs button:hover { color: var(--ink); }
  .tabs button[aria-selected='true'] { background: var(--tint); color: var(--ink); font-weight: 600; }
  .tabs small { font-size: 0.875rem; font-variant-numeric: tabular-nums; }
  .about { padding: 12px 16px 0; }
  .text { display: block; height: max(360px, calc(100dvh - 352px)); padding: 16px; border: 0; border-radius: 0 0 11px 11px; background: none; font-family: var(--mono); line-height: 1.6; overscroll-behavior: contain; }
  .text:focus-visible { outline-offset: -2px; }
  .preview { min-height: 200px; padding: 16px; overflow-x: auto; }

  label { font-weight: 600; }
  .name { display: flex; }
  .name input { flex: 1; width: 100%; }
  .prefix { display: flex; align-items: center; padding: 0 10px; border: 1px solid var(--line-strong); border-right: 0; border-radius: 8px 0 0 8px; background: var(--tint); color: var(--muted); }
  .prefix + input { border-radius: 0 8px 8px 0; }
  .change a { color: inherit; }
  .inline { padding: 0; border: 0; background: none; color: inherit; font: inherit; font-weight: 600; text-decoration: underline; text-underline-offset: 3px; cursor: pointer; }
  .side textarea:disabled { opacity: 0.7; }
  .on-machines .btn { justify-self: start; }
  .ready h2 { margin: 0; font: 600 1rem/1.4 var(--sans); }
  .ready ul { display: grid; grid-template-columns: minmax(0, 1fr); gap: 4px; margin: 0; padding: 0; list-style: none; }
  .ready li { display: flex; gap: 8px; color: var(--muted); font-size: 0.875rem; }
  .ready li > span:first-child { flex: none; width: 12px; }
  .ready li.ok { color: var(--ink); }
  .ready li.ok > span:first-child { color: var(--good); }

  /* Sticky, so it is at the foot of the screen while there is more of the page, and covers nothing at its end. */
  .bar { grid-column: 1 / -1; position: sticky; bottom: calc(16px + var(--bottom-chrome, 0px)); z-index: 14; display: flex; align-items: center; justify-content: space-between; gap: 8px 16px; padding: 10px 12px 10px 16px; border: 1px solid var(--line-strong); border-radius: 12px; background: var(--card); box-shadow: 0 18px 50px -20px var(--scrim); }
  .bar:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
  .bar p { min-width: 0; color: var(--muted); font-size: 0.875rem; }
  .bar p.bad { color: var(--bad); }
  .bar p.warn { color: var(--warn); }
  .buttons { flex: none; display: flex; gap: 8px; }
  .buttons [aria-disabled='true'] { opacity: 0.7; cursor: progress; }
  /* The launcher rests above the bar, so nothing keeps room for it under the bar. */
  :global(html[data-gaffer-anchor]:has(.bar[data-floating-clearance])) { --gaffer-reserve: 0px; }
  /* A field reached by Tab, or a line typed at the foot of the text, is brought above the bar. */
  :global(html:has(.bar[data-floating-clearance])) { scroll-padding-bottom: calc(120px + var(--bottom-chrome, 0px)); }

  @media (max-width: 1000px) {
    .editor { grid-template-columns: minmax(0, 1fr); gap: 12px; }
    .text { height: max(300px, calc(100dvh - 424px)); }
  }
  @media (max-width: 560px) {
    .bar { bottom: calc(8px + var(--bottom-chrome, 0px)); flex-direction: column; align-items: stretch; padding: 10px 12px 12px; }
    .buttons { flex: 1; }
    .buttons .btn { flex: 1 1 0; padding-inline: 8px; text-align: center; line-height: 1.25; }
  }
  @media (pointer: coarse) {
    .tabs button, .inline { min-height: 44px; }
    .change a { display: inline-block; line-height: 44px; }
    .head :global(.more) { width: 44px; height: 44px; }
  }
</style>
