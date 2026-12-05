<script lang="ts">
  import { onMount } from 'svelte'
  import { exportAll, exportLibraryArchive, importLibraryArchive, importText, listSkills, restoreAll, type Backup, type SkillQuery } from './api'
  import { restoreNotice } from './restoreNotice'
  import Bookmarklets from './Bookmarklets.svelte'
  import ConfirmDialog from './ConfirmDialog.svelte'
  import ManageTags from './ManageTags.svelte'

  let { onchange, ok, fail, token, filters, canManageTags = true, startOpen = false, hideBookmarklets = false, quiet = false }: {
    onchange: () => Promise<void>
    ok: (message: string) => void
    fail: (e: unknown) => void
    token: string
    filters: SkillQuery
    canManageTags?: boolean
    startOpen?: boolean
    hideBookmarklets?: boolean
    // An empty shelf shows one small button instead of a section; its own start card already offers the bookmarklets.
    quiet?: boolean
  } = $props()

  let open = $state(false)
  let importBox = $state('')
  let pending = $state<{ data: Backup; overwrite: number } | null>(null)
  let pendingArchive = $state<File | null>(null)
  let includeHistory = $state(true)
  let format = $state<'json' | 'archive' | 'md' | 'csv'>('json')
  let showTags = $state(false)
  let restoreInput = $state<HTMLInputElement>()
  let archiveInput = $state<HTMLInputElement>()
  const noBookmarklets = $derived(hideBookmarklets || quiet)
  const title = $derived(noBookmarklets ? 'tools' : 'bookmarklets and tools')
  const toggle = () => { open = !open }

  onMount(() => {
    open = startOpen
  })

  async function runImport() {
    try {
      const r = await importText(importBox)
      importBox = ''
      // A skill already in the library keeps its state: only new ones become Active.
      const created = r.created ?? r.imported, existing = r.imported - created
      const what = (created ? `Imported ${created} new as Active` : 'Nothing new to import') + (existing ? `; ${existing} already in your library kept ${existing === 1 ? 'its' : 'their'} state` : '')
      ok(what + (r.errors.length ? `, skipped ${r.errors.length}: ${r.errors.join('; ')}` : ''))
      await onchange()
    } catch (e) {
      fail(e)
    }
  }
  async function backup() {
    try {
      const blob = format === 'archive' ? await exportLibraryArchive() : await exportAll(includeHistory, format, filters)
      const a = document.createElement('a')
      a.href = URL.createObjectURL(blob)
      a.download = format === 'archive' ? 'reet-library.tar.gz' : format === 'json' ? 'reet-export.json' : `reet-skills.${format}`
      a.click()
      URL.revokeObjectURL(a.href)
      await onchange()
    } catch (e) {
      fail(e)
    }
  }
  async function pickRestore(e: Event) {
    const input = e.currentTarget as HTMLInputElement
    const file = input.files?.[0]
    input.value = ''
    if (!file) return
    try {
      const data = JSON.parse(await file.text()) as Backup
      if (!Array.isArray(data.skills)) throw new Error('That file is not a reet backup.')
      const current = await listSkills({ tab: 'all', q: '', sort: 'recent' })
      const ids = new Set(current.skills.map((s) => s.id))
      const overwrite = data.skills.filter((s) => ids.has(s.id)).length
      pending = { data, overwrite }
    } catch (err) {
      fail(err)
    }
  }

  function pickArchive(e: Event) {
    const input = e.currentTarget as HTMLInputElement
    pendingArchive = input.files?.[0] ?? null
    input.value = ''
  }

  async function runArchiveRestore() {
    const file = pendingArchive
    if (!file) return
    pendingArchive = null
    try {
      ok(restoreNotice(await importLibraryArchive(file)))
      await onchange()
    } catch (err) {
      fail(err)
    }
  }

  async function runRestore() {
    const p = pending
    if (!p) return
    pending = null
    try {
      const r = await restoreAll(p.data)
      ok(restoreNotice(r))
      await onchange()
    } catch (err) {
      fail(err)
    }
  }
</script>

<section class="tools" class:quiet aria-labelledby={quiet ? undefined : 'tools-title'} aria-label={quiet ? 'Library tools' : undefined}>
  {#if quiet}
    <button type="button" class="btn quiet" onclick={toggle} aria-expanded={open} aria-controls="tools-panel">
      {open ? 'Hide import and restore' : 'Import or restore a backup'}
    </button>
  {:else}
    <div class="tools-heading">
      <div><p class="eyebrow">Make it yours</p><h2 id="tools-title">Library tools</h2></div>
      <button type="button" class="btn" onclick={toggle} aria-expanded={open} aria-controls="tools-panel">
        {open ? 'Hide' : 'Show'} {title}
      </button>
    </div>
  {/if}
  {#if open}
    <div class="panel" id="tools-panel">
      <section class="tool-card import" aria-labelledby="import-title">
        <h3 id="import-title">Import what you have installed</h3>
        <p>Paste install commands, names, <code>owner/repo/skill</code> slugs or skills.sh URLs below, one per line. New skills become Active and go on every machine; ones already in your library keep their state. Likes and notes are kept.</p>
        <label class="vh" for="import-box">Skills to import</label>
        <textarea id="import-box" rows="4" bind:value={importBox} placeholder="find-skills&#10;anthropics/skills/pptx"></textarea>
        <button type="button" class="btn primary" onclick={runImport} disabled={!importBox.trim()}>Import</button>
      </section>
      {#if !noBookmarklets}
        <section class="tool-card" aria-labelledby="bookmarklets-title">
          <h3 id="bookmarklets-title">Keep a good find</h3>
          <p>Drag these bookmarklets to your bookmarks bar. On any skills.sh skill page, click one to send it here.</p>
          <Bookmarklets {token} />
        </section>
      {/if}
      <section class="tool-card" aria-labelledby="backup-title">
        <h3 id="backup-title">Backup and export</h3>
        <p>Take your library with you. Both ways out list which skills you have, whether each is Active or Archived, and your likes, tags and notes; JSON can add your history. JSON does not hold the skills' files: after a restore reet fetches them again from their links, and skills you wrote or kept from a machine are not in it. The archive holds each skill's current files too, so it brings back every skill reet holds a copy of, links or not, on this reet or another. Earlier versions, public pages and history stay behind. Markdown and CSV follow the Skills tab, search, Liked and tag you have chosen.</p>
        <p>Lists, teams, accounts and sync references are not included. For encrypted, scheduled copies, open <a href="/account/backups">Account → Backups</a>. Instance backups are managed in <a href="/admin/backups">Admin → Backups</a>.</p>
        <div class="export-row">
          <label for="export-format">Format</label>
          <select id="export-format" bind:value={format}>
            <option value="json">JSON (list of skills, no files)</option>
            <option value="archive">Archive with files (.tar.gz)</option>
            <option value="md">Markdown (as filtered above)</option>
            <option value="csv">CSV (as filtered above)</option>
          </select>
          <button type="button" class="btn" onclick={backup}>Download</button>
        </div>
        {#if format === 'json'}
          <label class="check"><input type="checkbox" bind:checked={includeHistory} />Include local history in the backup</label>
        {/if}
        <p class="links">
          <button type="button" class="btn" onclick={() => restoreInput?.click()}>Restore from JSON</button>
          <input bind:this={restoreInput} type="file" accept="application/json" aria-label="Choose a JSON backup" onchange={pickRestore} hidden />
          <button type="button" class="btn" onclick={() => archiveInput?.click()}>Restore from an archive</button>
          <input bind:this={archiveInput} type="file" accept=".tar.gz,.tgz,application/gzip" aria-label="Choose a library archive" onchange={pickArchive} hidden />
        </p>
      </section>
      {#if canManageTags}
        <section class="tool-card organise" aria-labelledby="organise-title">
          <h3 id="organise-title">A little order</h3>
          <p>Rename or merge tags for everyone on this reet.</p>
          <button type="button" class="btn" onclick={() => (showTags = true)}>Manage tags</button>
        </section>
      {/if}
    </div>
  {/if}

  {#if showTags}
    <ManageTags onclose={() => (showTags = false)} onchanged={onchange} onerror={fail} />
  {/if}

  {#if pending}
    <ConfirmDialog
      title="Restore this backup?"
      body={`Restore ${pending.data.skills.length} ${pending.data.skills.length === 1 ? 'skill' : 'skills'}? ${
        pending.overwrite === 0
          ? 'Nothing in your library will be overwritten.'
          : `${pending.overwrite} ${pending.overwrite === 1 ? 'skill' : 'skills'} already in your library will be overwritten.`
      } The backup's flags and notes replace what is stored here.`}
      confirmLabel="Restore"
      danger
      onconfirm={runRestore}
      oncancel={() => (pending = null)}
    />
  {/if}

  {#if pendingArchive}
    <ConfirmDialog
      title="Restore this archive?"
      body="Its skills join your library with their files and the status each had. A skill added from the same link that is already here takes the archive's files as a new version. Any other skill whose name your library already has is left out."
      confirmLabel="Restore"
      danger
      onconfirm={runArchiveRestore}
      oncancel={() => (pendingArchive = null)}
    />
  {/if}
</section>

<style>
  .tools { margin-top: 48px; padding-top: 28px; border-top: 1px solid var(--line); }
  .tools.quiet { margin-top: 24px; padding-top: 0; border-top: 0; }
  .tools-heading { display: flex; align-items: center; justify-content: space-between; flex-wrap: wrap; gap: 16px; }
  .eyebrow { margin: 0 0 6px; color: var(--accent-text); font-size: 0.875rem; font-weight: 600; }
  h2 { margin: 0; font: 500 1.8rem/1.2 var(--serif); letter-spacing: -0.025em; }
  h3 { margin: 0 0 12px; font: 500 1.5rem/1.2 var(--serif); letter-spacing: -0.025em; }
  .panel { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); gap: 18px; margin-top: 22px; }
  .tool-card { min-width: 0; padding: 24px; background: var(--card); border: 1px solid var(--line); border-radius: var(--radius); }
  .import, .organise { grid-column: 1 / -1; }
  p { margin: 8px 0 14px; color: var(--muted); font-size: 0.875rem; max-width: 75ch; }
  code { font-size: 0.875rem; overflow-wrap: anywhere; }
  .links { display: flex; gap: 8px; flex-wrap: wrap; margin: 16px 0 0; }
  textarea { display: block; margin: 16px 0 12px; }
  .check { display: flex; align-items: center; gap: 8px; margin-top: 12px; color: var(--muted); font-size: 0.875rem; }
  .export-row { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; margin: 14px 0; }
  .export-row label { color: var(--muted); font-size: 0.875rem; }
  .export-row select { max-width: 100%; }
  .check input { min-height: 0; }
  @media (max-width: 720px) { .panel { grid-template-columns: minmax(0, 1fr); } }
  @media (max-width: 560px) { .tool-card { padding: 20px; } }
</style>
