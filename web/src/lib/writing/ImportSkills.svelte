<script lang="ts">
  import { onDestroy } from 'svelte'
  import { ApiError, saveHostedSkill, type HostedSkill } from '../api'
  import { MAX_BUNDLE_BYTES, prepareImports, renameSkillContent, uniqueSkillName, type ImportInput, type PreparedImport } from '../skillImport'
  import OnMachines from './OnMachines.svelte'
  import { reason } from './written'
  import { chosenFiles, droppedFiles, formatSize, importablePath, readText, toBase64, type Dropped } from './files'

  let { skills, prefix, following, unsaved = $bindable(false), onsaved, ondone }: {
    skills: HostedSkill[]
    prefix: string
    /** How many machines install skills by themselves: see followers. Null too while the page was not read. */
    following: number | null
    /** Skills are chosen here that leaving would drop. */
    unsaved?: boolean
    onsaved: (skill: HostedSkill) => void
    ondone: (message: string) => void
  } = $props()

  let bundles = $state.raw<PreparedImport[]>([])
  let on = $state(false)
  let error = $state('')
  let notice = $state('')
  let busy = $state(false)
  let progress = $state('')
  let dropActive = $state(false)
  let filePicker = $state<HTMLInputElement>()
  let folderPicker = $state<HTMLInputElement>()
  // Names found in use since the list was read.
  const alsoTaken: string[] = []
  const chosen = $derived(bundles.filter(skill => skill.selected && !skill.problem))
  const skillsWord = (count: number) => (count === 1 ? 'skill' : 'skills')
  $effect(() => { unsaved = bundles.length > 0 })
  // Leaving in the middle of an import stops it after the skill on its way.
  let here = true
  onDestroy(() => { here = false })

  async function load(collected: Dropped[]) {
    if (busy) return
    const kept = collected.filter(item => importablePath(item.path))
    bundles = []
    error = notice = ''
    if (!kept.length) { error = 'Choose a skill folder or SKILL.md file.'; return }
    busy = true
    progress = 'Reading files…'
    try {
      if (kept.length > 2000) notice = 'Only the first 2,000 files were read.'
      const inputs: ImportInput[] = []
      for (const { path, file } of kept.slice(0, 2000)) {
        if (file.size > MAX_BUNDLE_BYTES) { inputs.push({ path, size: file.size, unread: true }); continue }
        const bytes = new Uint8Array(await file.arrayBuffer())
        const markdown = /\.(md|markdown)$/i.test(path) ? readText(bytes) ?? undefined : undefined
        inputs.push({ path, size: file.size, markdown, base64: toBase64(bytes) })
      }
      bundles = prepareImports(inputs, skills.map(skill => skill.slug), prefix)
      if (!bundles.length) error = 'No skills found. Drop a skill folder, a folder of skills, or choose SKILL.md or markdown skill files.'
    } catch (e) {
      error = e instanceof Error ? e.message : String(e)
    } finally {
      busy = false
      progress = ''
    }
  }

  async function dropped(event: DragEvent) {
    event.preventDefault()
    dropActive = false
    if (event.dataTransfer) await load(await droppedFiles(event.dataTransfer))
  }

  async function run() {
    const wanted = chosen
    if (!wanted.length || busy) return
    busy = true
    error = notice = ''
    const succeeded = new Set<string>()
    const failures: string[] = []
    const names = new Set([...skills.map(skill => skill.slug), ...alsoTaken])
    for (const [index, skill] of wanted.entries()) {
      if (!here) return
      progress = `Importing ${index + 1} of ${wanted.length}…`
      const name = uniqueSkillName(skill.name, names)
      try {
        const saved = await saveHostedSkill({ slug: name, description: skill.description, content: renameSkillContent(skill.content, name), files: skill.files, published: false, status: on ? 'active' : 'archived', createdAt: 0, updatedAt: 0, new: true })
        onsaved(saved)
        names.add(saved.slug)
        succeeded.add(skill.key)
      } catch (e) {
        if (e instanceof ApiError && e.code === 'hosted_name_taken') alsoTaken.push(name)
        failures.push(`${name}: ${reason(e)}`)
      }
    }
    if (!here) return
    busy = false
    progress = ''
    bundles = bundles.filter(skill => !succeeded.has(skill.key))
    if (failures.length) { error = `Imported ${succeeded.size} of ${wanted.length}. ${failures.join(' ')}`; return }
    unsaved = false
    ondone(`Imported ${succeeded.size} ${skillsWord(succeeded.size)} as ${succeeded.size === 1 ? 'a draft' : 'drafts'}. Review and publish when ready.`)
  }
</script>

<section class="import">
  <p>Drop one or more skill folders, a folder of skill folders, or SKILL.md files. Each skill is saved as a draft that only you can see, to review before publishing.</p>
  <button type="button" class="dropzone" class:active={dropActive} onclick={() => filePicker?.click()} ondragover={event => { event.preventDefault(); dropActive = true }} ondragleave={() => (dropActive = false)} ondrop={dropped} disabled={busy}>
    <strong>{busy ? progress : 'Drop files or folders here'}</strong>
    <span>Choose several SKILL.md files, or drop folders that contain SKILL.md and supporting files.</span>
  </button>
  <div class="pickers">
    <button type="button" class="btn" onclick={() => filePicker?.click()} disabled={busy}>Choose files</button>
    <button type="button" class="btn" onclick={() => folderPicker?.click()} disabled={busy}>Choose folder</button>
  </div>
  <input class="vh" bind:this={filePicker} type="file" multiple accept=".md,.markdown,text/markdown" tabindex="-1" aria-hidden="true" onchange={event => void load(chosenFiles(event))} />
  <input class="vh" bind:this={folderPicker} type="file" multiple webkitdirectory tabindex="-1" aria-hidden="true" onchange={event => void load(chosenFiles(event))} />
  <div class="on-machines"><OnMachines {on} {busy} words={on ? 'Every skill you import goes on machines using Existing sync' : 'Saved in reet, not on your machines'} alone={on && following === 0 ? 'Import them, add them to' : ''} onchange={to => (on = to)} /></div>
  {#if error}<p class="problem" role="alert">{error}</p>{/if}
  {#if notice}<p role="status">{notice}</p>{/if}
  {#if bundles.length}
    {#if prefix}
      <p class="hint">Imported names start with <code>{prefix}</code> from your profile. <a href="/account/profile">Change prefix</a>.</p>
    {:else}
      <p class="hint">Your profile has the skill name prefix turned off, so imported names are used as they are. <a href="/account/profile">Add a prefix</a>.</p>
    {/if}
    <ul class="import-list">
      {#each bundles as skill (skill.key)}
        <li class:invalid={!!skill.problem}>
          <label>
            <input type="checkbox" checked={skill.selected} disabled={!!skill.problem || busy} onchange={event => { const selected = event.currentTarget.checked; bundles = bundles.map(other => (other.key === skill.key ? { ...other, selected } : other)) }} />
            <span><strong>{skill.name}</strong><small>{skill.description || 'No description found'}</small></span>
          </label>
          <p class="facts"><span>{skill.fileCount} {skill.fileCount === 1 ? 'file' : 'files'}</span><span>{formatSize(skill.size)}</span>{#if skill.problem}<span class="problem">{skill.problem}</span>{/if}</p>
        </li>
      {/each}
    </ul>
    <div class="pickers">
      <button type="button" class="btn primary" onclick={run} disabled={busy || !chosen.length} aria-busy={busy}>{busy ? progress : `Import ${chosen.length} ${skillsWord(chosen.length)}`}</button>
      <button type="button" class="btn quiet" onclick={() => { bundles = []; error = notice = '' }} disabled={busy}>Clear</button>
    </div>
  {/if}
</section>

<style>
  .import { display: grid; grid-template-columns: minmax(0, 1fr); gap: 16px; padding: 16px; border: 1px solid var(--line); border-radius: 12px; background: var(--card); }
  p { margin: 0; overflow-wrap: anywhere; }
  .dropzone { display: grid; gap: 6px; width: 100%; padding: 28px 20px; border: 1px dashed var(--line-strong); border-radius: 12px; background: var(--bg); color: var(--ink); text-align: center; cursor: pointer; }
  .dropzone:hover:not(:disabled), .dropzone.active { border-color: var(--accent); background: var(--accent-wash); }
  .dropzone:disabled { cursor: progress; }
  .dropzone > * { pointer-events: none; } /* so a drag over the words is still over the box */
  .dropzone span, .hint, .facts, small { color: var(--muted); font-size: 0.875rem; }
  .pickers { display: flex; flex-wrap: wrap; gap: 8px; }
  .problem { color: var(--bad); font-size: 0.875rem; }
  .import-list { display: grid; gap: 8px; margin: 0; padding: 0; list-style: none; }
  li { display: grid; gap: 6px; min-width: 0; padding: 12px; border: 1px solid var(--line); border-radius: 10px; }
  li.invalid { border-color: color-mix(in srgb, var(--bad) 45%, var(--line)); }
  label { display: flex; align-items: flex-start; gap: 10px; cursor: pointer; }
  label input { flex: none; margin-top: 3px; }
  label span { display: grid; gap: 2px; min-width: 0; overflow-wrap: anywhere; }
  .facts { display: flex; flex-wrap: wrap; gap: 4px 12px; padding-left: 26px; font-variant-numeric: tabular-nums; }
  @media (pointer: coarse) { label { min-height: 44px; } }
</style>
