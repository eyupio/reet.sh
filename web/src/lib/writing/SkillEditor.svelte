<script module lang="ts">
  /** What a new skill starts from. `typed` is text from the person's own file, so leaving it asks. */
  export type Start = { slug: string; content: string; typed: boolean }
  export const blankSkill = (body = ''): Start => ({ slug: '', content: `---\nname: \ndescription: \n---\n\n${body}`, typed: false })
</script>

<script lang="ts">
  import { onDestroy, tick } from 'svelte'
  import { ApiError, getHosting, renameHostedSkill, saveHostedSkill, type HostedSkill, type SkillRow } from '../api'
  import ConfirmDialog from '../ConfirmDialog.svelte'
  import Markdown from '../Markdown.svelte'
  import MoreMenu, { type MenuItem } from '../MoreMenu.svelte'
  import PageHeader from '../PageHeader.svelte'
  import { missingFromDraft, readDraft, readyToPublish, saveBar, writeDraft } from '../skillDraft'
  import { MAX_BUNDLE_BYTES, MAX_SUPPORTING_FILES, addPrefix, parseFrontmatter, sanitizeSkillName, supportingPathProblem } from '../skillImport'
  import { elapsed } from '../time'
  import OnMachines from './OnMachines.svelte'
  import { chosenFiles, droppedFiles, formatSize, importablePath, readText, sizeOf, textSize, toBase64, type Dropped } from './files'
  import { MARKS, inTurn, machineLine, reason } from './written'

  type Draft = { slug: string; content: string; files: Record<string, string> }

  let { skill, start, row, username, prefix, taken, canWrite, titleId, menu, unsaved = $bindable(false), clearance = $bindable(0), latest, onsaved, onstatus, onretry, onpublish }: {
    /** The skill as reet holds it, or null until a new one is saved. */
    skill: HostedSkill | null
    start: Start
    /** Its row on the Skills page, when that could be read. */
    row?: SkillRow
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
    /** `was` is the name it had, or '' for a new skill. `here`: this editor is still the one on the page. */
    onsaved: (skill: HostedSkill, was: string, here: boolean) => void
    onstatus: (skill: HostedSkill, status: 'active' | 'archived') => Promise<void>
    onretry: (skill: HostedSkill) => Promise<void>
    /** Publish… was pressed, with nothing missing, on the skill of this name. */
    onpublish: (slug: string) => void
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
  const change = (to: Partial<Draft>) => (draft = { ...draft, ...to })
  const sameFiles = (a: Draft['files'], b: Draft['files']) => a === b || (Object.keys(a).length === Object.keys(b).length && Object.entries(a).every(([name, data]) => b[name] === data))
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
  // The name's own line and no other, in a header the fields can't show too.
  function matchName() {
    failed = ''
    change({ content: draft.content.replace(/^name[ \t]*:.*$/m, () => `name: ${draft.slug}`) })
  }

  let failed = $state('')
  // reet holds a version made somewhere else, and `kept` is that one.
  let elsewhere = $state(false)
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
  const saveState = $derived(saveBar({ published, saved: !!skill, dirty, busy: !!saving, failed, missing: missing?.says ?? '', elsewhere, revived }))
  const LABELS = { save: 'Save draft', publish: 'Publish…', update: 'Save and update public page', view: 'View public page' }

  const id = $props.id()
  let bar = $state<HTMLElement>()
  let barHeight = $state(0)
  $effect(() => { clearance = canWrite ? barHeight + 28 : 0 })

  const TAKEN = 'You already have a skill with this name. Give this one another name, or open that one from your skills.'
  /** Whether it can be sent. If not, the bar says why and the field to change has the focus. */
  function sendable(): boolean {
    failed = ''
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

  type Sent = { draft: Draft; description: string; status: 'active' | 'archived'; publish: boolean; /** The name the page has it under. */ was: string }
  /** Saves the draft as it is now, after a save already on its way; publish puts it on the public page too. */
  export async function save(publish = false): Promise<HostedSkill | null> {
    while (saving) await saving
    if (!sendable()) return null
    // Always said: were the skill gone by now, it would be written again, and that is a draft off the machines.
    const sent: Sent = { draft, description, status: !skill && wanted ? 'active' : 'archived', publish, was: skill?.slug ?? '' }, from = skill
    saving = inTurn(() => send(sent, from))
    try { return await saving } finally {
      saving = null
      await tick()
      // The button pressed may have gone with what it did.
      if (document.activeElement === document.body) bar?.focus()
    }
  }
  async function send(sent: Sent, from: HostedSkill | null, again = false): Promise<HostedSkill | null> {
    const was = from && latest(from)
    if (was === undefined) return null // deleted here while this waited its turn
    const text = sent.draft
    try {
      let saved: HostedSkill | null = null
      if (was && was.slug !== text.slug) {
        const renamed = await renameHostedSkill(was.slug, text.slug, base)
        kept = textOf(renamed)
        base = renamed.updatedAt
        onsaved(renamed, sent.was, here)
        sent.was = renamed.slug
        // The new name was the whole change.
        if (!sent.publish && renamed.content === text.content && sameFiles(renamed.files, text.files)) saved = renamed
      }
      saved ??= await saveHostedSkill({ ...text, description: sent.description, status: sent.status, published: sent.publish || !!was?.published, createdAt: 0, ...(was ? { updatedAt: base } : { updatedAt: 0, new: true }) })
      // What was typed since the press stays, and is unsaved.
      if (draft === text) kept = draft = textOf(saved)
      else kept = { ...text, slug: saved.slug }
      base = saved.updatedAt
      elsewhere = false
      revived = again && !from
      savedAt = Date.now()
      onsaved(saved, sent.was, here)
      return saved
    } catch (e) {
      const { code, status } = e instanceof ApiError ? e : { code: '', status: 0 }
      if (code === 'hosted_skill_changed' || status === 404 || (code === 'hosted_name_taken' && !from)) {
        const found = await newest(from, text.slug).catch(() => undefined)
        const mine = !!found && isMine(found, from)
        if (found) {
          if (from || mine) { kept = textOf(found); base = found.updatedAt }
          onsaved(found, sent.was, here && (!!from || mine))
          if (from || mine) sent.was = found.slug
        }
        // Only the answer was lost.
        if (!again && mine) return send(sent, found, true)
        // Deleted somewhere else: written again, and public only once that is asked for again.
        if (!again && found === null && from) return send({ ...sent, publish: false }, null, true)
        if (found && !mine) {
          if (from) elsewhere = true
          else { failed = TAKEN; if (here) void focusOn('name') }
          return null
        }
      }
      failed = reason(e)
      lost = text
      return null
    }
  }
  // The text of a save that failed. reet may have it even so.
  let lost: Draft | null = null
  /** The skill as reet has it now, whatever its name, or else the skill that has its name. */
  async function newest(from: HostedSkill | null, name: string): Promise<HostedSkill | null> {
    const { skills } = await getHosting()
    return skills.find(other => !!from?.itemId && other.itemId === from.itemId) ?? skills.find(other => other.slug === (from?.slug ?? name)) ?? null
  }
  // Whether a version of the skill holds only what this page had or sent, under a name it had or sent. A rename writes its
  // line, and its line ends.
  function isMine(found: HostedSkill, from: HostedSkill | null) {
    const nameless = (content: string) => content.replaceAll('\r\n', '\n').replace(/^name[ \t]*:.*$/m, '')
    return [from?.slug, lost?.slug].includes(found.slug) && found.published === !!from?.published && [lost, kept].some(text => !!text && nameless(text.content) === nameless(found.content) && sameFiles(text.files, found.files))
  }
  async function press(action: 'save' | 'publish' | 'update') {
    if (saving) return
    if (action === 'publish') { if (sendable()) onpublish(draft.slug); return }
    await save()
  }

  // The switch. One press is one change: it waits for a save on its way, and presses until the answer count for nothing.
  let turning = $state(false)
  let wanted = $state(false)
  let refused = $state('')
  const line = $derived(skill && machineLine(skill, row))
  const on = $derived(turning || !skill ? wanted : skill.status === 'active')
  const machineWords = $derived.by(() => {
    if (refused) return refused
    if (!skill) return on ? 'Goes on your machines when you save it' : 'Stays in reet until you switch this on'
    if (turning) return on ? 'Going on your machines…' : 'Coming off your machines…'
    if (line?.text) return `${MARKS[line.tone]} ${line.text}`
    return on ? 'Goes on every machine that follows your library' : 'Saved in reet, not on your machines'
  })
  async function turn(to: boolean) {
    if (turning) return
    turning = true
    wanted = to
    refused = ''
    try {
      let target = skill
      if (saving) {
        target = await saving
        if (!target) { wanted = false; return }
      }
      // A new skill starts as the switch says. With nothing missing it is saved now, as turning on any draft does.
      if (!target) { if (to && !missing) wanted = !!(await save()); return }
      if (to && !target.published && dirty && !elsewhere && here) target = await save()
      if (target) await onstatus(target, to ? 'active' : 'archived')
    } catch (e) {
      refused = `${to ? 'Not switched on' : 'Not switched off'}: ${reason(e)}`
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

  const files = $derived(Object.entries(draft.files))
  const size = $derived(textSize(draft.content) + files.reduce((sum, [, data]) => sum + sizeOf(data), 0))
  let filePicker = $state<HTMLInputElement>()
  let adder = $state<HTMLButtonElement>()
  let reading = $state(false)
  let dropActive = $state(false)
  let filesFailed = $state('')
  let filesSaid = $state('')
  async function addFiles(collected: Dropped[]) {
    filesFailed = filesSaid = ''
    // A folder brings what the system keeps in it; a file chosen by itself was meant.
    const chosen = collected.filter(({ path }) => !path.includes('/') || importablePath(path))
    if (!chosen.length || reading) return
    const names = new Set([...Object.keys(draft.files), ...chosen.map(({ path }) => path)])
    const total = chosen.reduce((sum, { path, file }) => sum + file.size - (path in draft.files ? sizeOf(draft.files[path]) : 0), size)
    if (names.size > MAX_SUPPORTING_FILES) { filesFailed = 'A skill can have at most 100 supporting files, so nothing was added.'; return }
    if (total > MAX_BUNDLE_BYTES) { filesFailed = 'A skill can be at most 2 MiB with its files, so nothing was added.'; return }
    reading = true
    try {
      const added: Draft['files'] = {}
      for (const { path, file } of chosen) added[path] = toBase64(new Uint8Array(await file.arrayBuffer()))
      const replaced = Object.keys(added).filter(path => path in draft.files)
      filesSaid = replaced.length ? `Replaced ${replaced.join(', ')}.` : `Added ${chosen.length} ${chosen.length === 1 ? 'file' : 'files'}.`
      change({ files: { ...draft.files, ...added } })
    } catch (e) {
      filesFailed = `Could not read that: ${e instanceof Error ? e.message : String(e)}`
    } finally {
      reading = false
    }
  }
  function renameFile(event: Event, was: string) {
    const input = event.currentTarget as HTMLInputElement, name = input.value.trim()
    filesFailed = filesSaid = ''
    if (!name || (name !== was && name in draft.files)) {
      filesFailed = name ? `Another file has that path already, so ${was} keeps its own.` : `A file needs a path, so ${was} keeps its own.`
      input.value = was
    } else change({ files: Object.fromEntries(files.map(([path, data]) => [path === was ? name : path, data])) })
  }
  function removeFile(name: string) {
    filesFailed = filesSaid = ''
    change({ files: Object.fromEntries(files.filter(([path]) => path !== name)) })
    adder?.focus()
  }

  const items = $derived<MenuItem[]>([
    { label: 'Upload a SKILL.md', run: () => uploader?.click() },
    plain ? { label: 'Edit with the fields', disabled: !fields, run: () => { plain = false; void focusOn('body') } }
      : { label: 'Edit as plain SKILL.md', run: () => { plain = true; void focusOn('body') } },
    ...(menu.length ? ['line' as const, ...menu] : []),
  ])
</script>

<div class="head">
  <PageHeader group="Write a skill" groupHref="/hosting" {titleId} title={skill?.slug ?? (draft.slug || 'New skill')} lede={published ? 'Anyone can read and install this.' : 'Only you can see this.'}>
    {#snippet badge()}<span class="pill" class:published>{published ? 'Published' : 'Draft'}</span>{/snippet}
    {#snippet actions()}{#if canWrite}<MoreMenu label={`More for ${skill?.slug ?? (draft.slug || 'this skill')}`} {items} />{/if}{/snippet}
  </PageHeader>
</div>
<input class="vh" type="file" accept=".md" tabindex="-1" aria-hidden="true" bind:this={uploader} onchange={event => { const [chosen] = chosenFiles(event); if (chosen) void upload(chosen.file) }} />

<div class="editor">
  <section class="card writing" aria-label="The skill">
    <div class="tabs" role="tablist" aria-label="The skill">
      {#each TABS as name (name)}
        <button type="button" role="tab" id={`${id}-tab-${name}`} aria-selected={tab === name} aria-controls={`${id}-panel-${name}`} tabindex={tab === name ? 0 : -1}
          onclick={() => (tab = name)} onkeydown={tabKeys}>{name === 'write' ? 'Write' : name === 'preview' ? 'Preview' : 'Files'}{#if name === 'files'}{' '}<small>{files.length}</small>{/if}</button>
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
    <div class="files" role="tabpanel" id={`${id}-panel-files`} aria-labelledby={`${id}-tab-files`} hidden={tab !== 'files'}>
      {#if canWrite}
        <button type="button" class="dropzone" class:active={dropActive} bind:this={adder} aria-disabled={reading} onclick={() => { if (!reading) filePicker?.click() }}
          ondragover={event => { event.preventDefault(); dropActive = true }} ondragleave={() => (dropActive = false)}
          ondrop={async event => { event.preventDefault(); dropActive = false; if (event.dataTransfer) await addFiles(await droppedFiles(event.dataTransfer)) }}>
          <strong>{reading ? 'Reading files…' : 'Add files'}</strong> <span>Choose them, or drop files and folders here.</span>
        </button>
        <input class="vh" type="file" multiple tabindex="-1" aria-hidden="true" bind:this={filePicker} onchange={event => void addFiles(chosenFiles(event))} />
      {/if}
      <p class="hint">Scripts, examples or notes that go with the skill. {formatSize(size)} of 2 MiB, up to 100 files.{#if files.length && canWrite}{' '}Edit a path to put a file in a folder, such as scripts/ or references/.{/if}</p>
      {#if filesFailed}<p class="bad" role="alert">{filesFailed}</p>{:else}<p class="hint" role="status">{filesSaid}</p>{/if}
      {#if files.length}
        <ul>
          {#each files as [name, data], at}
            {@const problem = supportingPathProblem(name, Object.keys(draft.files).filter(other => other !== name))}
            <li>
              <div class="file">
                {#if canWrite}<input aria-label={`Path for ${name}`} value={name} onchange={event => renameFile(event, name)} aria-invalid={!!problem} aria-describedby={problem ? `${id}-file-${at}` : undefined} spellcheck="false" autocapitalize="off" />
                {:else}<code>{name}</code>{/if}
                <span class="hint">{formatSize(sizeOf(data))}</span>
                {#if canWrite}<button type="button" class="btn quiet" aria-label={`Remove ${name}`} onclick={() => removeFile(name)}>Remove</button>{/if}
              </div>
              {#if problem}<p class="bad" id={`${id}-file-${at}`}>! {problem}. Rename it to save.</p>{/if}
            </li>
          {/each}
        </ul>
      {/if}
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
        <OnMachines {on} busy={turning} words={machineWords} bad={!!refused || (!turning && line?.tone === 'bad')} onchange={turn} />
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
      {#if (failed || (elsewhere && dirty)) && !saving}<p class={failed ? 'bad' : 'warn'} role="alert">{saveState.says}</p>
      {:else}<p><span role="status">{saveState.says}</span>{#if saveState.says === 'Saved'}{' '}<span>{ago}</span>{/if}</p>{/if}
      <div class="buttons">
        {#each saveState.actions as action (action)}
          {#if action === 'view'}<a class="btn" href={`/${username}/${skill?.slug}`} target="_blank" rel="noopener noreferrer">{LABELS.view}</a>
          {:else}
            <button type="button" class="btn" class:primary={action !== 'save'} aria-disabled={!!saving} aria-busy={!!saving && action !== 'publish'} onclick={() => press(action)}>{action === 'publish' ? LABELS.publish : elsewhere ? 'Save over it' : renaming ? 'Rename and save' : LABELS[action]}</button>
          {/if}
        {/each}
      </div>
    </div>
  {/if}
</div>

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
  .preview, .files { padding: 16px; }
  .preview { min-height: 200px; overflow-x: auto; }
  .files:not([hidden]) { display: grid; grid-template-columns: minmax(0, 1fr); gap: 12px; }
  .dropzone { display: grid; gap: 2px; width: 100%; padding: 20px 16px; border: 1px dashed var(--line-strong); border-radius: 12px; background: var(--bg); color: var(--ink); text-align: center; cursor: pointer; }
  .dropzone:hover, .dropzone.active { border-color: var(--accent); background: var(--accent-wash); }
  .dropzone > * { pointer-events: none; } /* so a drag over the words is still over the box */
  .dropzone span { color: var(--muted); font-size: 0.875rem; }
  ul { display: grid; grid-template-columns: minmax(0, 1fr); gap: 8px; margin: 0; padding: 0; list-style: none; }
  .file { display: flex; align-items: center; gap: 4px 12px; }
  .file input, .file code { flex: 1; min-width: 0; font-family: var(--mono); overflow-wrap: anywhere; }

  label { font-weight: 600; }
  .name { display: flex; }
  .name input { flex: 1; width: 100%; }
  .prefix { display: flex; align-items: center; padding: 0 10px; border: 1px solid var(--line-strong); border-right: 0; border-radius: 8px 0 0 8px; background: var(--tint); color: var(--muted); }
  .prefix + input { border-radius: 0 8px 8px 0; }
  .inline { padding: 0; border: 0; background: none; color: inherit; font: inherit; font-weight: 600; text-decoration: underline; text-underline-offset: 3px; cursor: pointer; }
  .side textarea:disabled { opacity: 0.7; }
  .on-machines .btn { justify-self: start; }
  .ready h2 { margin: 0; font: 600 1rem/1.4 var(--sans); }
  .ready ul { gap: 4px; }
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
    .file { flex-wrap: wrap; }
    .file input { flex: 1 0 100%; }
  }
  @media (pointer: coarse) {
    .tabs button, .inline { min-height: 44px; }
    .head :global(.more) { width: 44px; height: 44px; }
  }
</style>
