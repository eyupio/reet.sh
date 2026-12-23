<script lang="ts">
  import { onMount, tick } from 'svelte'
  import { ApiError, importList, loadSkillsPage, previewListImport, type ListImportPreview } from './api'
  import AddStatusDialog from './AddStatusDialog.svelte'
  import WorkspaceDialog from './terminal/WorkspaceDialog.svelte'
  import { addAllTitle, importedNotice, importSummary, skills as skillCount, type AddStatus } from './addStatus'

  // Add a list from another reet's address: preview what it holds, then add it as Active or Archived, as Add all does.
  let { onclose }: { onclose: () => void } = $props()

  const id = $props.id()
  let address = $state('')
  let preview = $state<ListImportPreview | null>(null)
  // The request running: the button that sent it says so, and nothing else can be pressed. A lookup is the machine count Add all asks for.
  let busy = $state<'' | 'preview' | 'lookup' | 'add'>('')
  let problem = $state('') // under the field: a list that could not be read, or one that changed
  let failure = $state('') // beside Add: an add that failed, with the preview kept
  let result = $state('')
  let asking = $state<{ count: number; machines: number | null } | null>(null)
  let field = $state<HTMLInputElement>()
  let previewButton = $state<HTMLButtonElement>()
  let addButton = $state<HTMLButtonElement>()

  onMount(() => field?.focus())

  const message = (e: unknown) => (e instanceof Error ? e.message : String(e))

  async function read(e: SubmitEvent) {
    e.preventDefault()
    if (!address.trim() || busy) return
    busy = 'preview'
    problem = failure = result = ''
    try {
      preview = await previewListImport(address.trim())
    } catch (e) {
      preview = null
      problem = message(e)
    } finally {
      busy = ''
    }
  }

  async function ask() {
    if (!preview || busy) return
    busy = 'lookup'
    let machines: number | null = null
    try {
      machines = (await loadSkillsPage('active')).machines
    } catch {
      /* the question names no number of machines */
    }
    busy = ''
    // A disabled button gives up focus, and the dialog hands focus back to whatever had it.
    await tick()
    addButton?.focus()
    asking = { count: preview.newCount, machines }
  }

  async function add(status: AddStatus) {
    asking = null
    if (!preview) return
    busy = 'add'
    failure = ''
    try {
      const r = await importList(address.trim(), status, preview.hash)
      preview = null
      result = importedNotice(r.added, r.skipped)
    } catch (e) {
      // The list is not what was reviewed: show it again from the address, which stays.
      if (e instanceof ApiError && e.status === 409) {
        preview = null
        problem = message(e)
      } else failure = message(e)
    }
    busy = ''
    await tick()
    // Back to what was just pressed, or to Preview when the preview is gone.
    const next = preview ? addButton : previewButton
    next?.focus()
  }
</script>

<!-- It stays open while an add is on its way, so what was added is always said. -->
<WorkspaceDialog title="Add from an address" {onclose} closeDisabled={busy === 'add'}>
  <form onsubmit={read}>
    <p class="lede" data-shell-aside>See what a list on another reet holds, then add its skills to your library.</p>
    <label for={id}>Address of the list</label>
    <div class="entry">
      <input {id} bind:this={field} bind:value={address} oninput={() => (preview = null)} readonly={!!busy} type="text" inputmode="url" autocomplete="off" autocapitalize="none" spellcheck="false"
        placeholder="https://skills.example.org/l/design-ui-picks" aria-describedby={problem ? `${id}-problem` : undefined} />
      <button bind:this={previewButton} type="submit" class="btn" disabled={!!busy || !address.trim()} aria-busy={busy === 'preview'}>{busy === 'preview' ? 'Reading…' : 'Preview'}</button>
    </div>
    {#if problem}<p class="error" id="{id}-problem" role="alert">{problem}</p>{/if}
    <p class="result" role="status">{result}</p>
  </form>

  {#if preview}
    <div class="preview">
      <div class="head">
        <h3>{preview.name}</h3>
        <span class="origin">from {preview.origin}</span>
      </div>
      {#if preview.description}<p class="about">{preview.description}</p>{/if}
      <p class="summary">{importSummary(preview.skills.length, preview.newCount, preview.skills.filter((skill) => skill.onShelf).length)}</p>
      <ul class="skills" aria-label="Skills in this list">
        {#each preview.skills as skill}
          <li>
            <span class="name">{skill.name}</span>
            {#if skill.onShelf}<span class="have"><span aria-hidden="true">✓</span> In your library</span>{/if}
            <span class="source">{skill.source}</span>
            <span class="kind">{skill.kind}</span>
          </li>
        {/each}
      </ul>
      {#if preview.rejected.length}
        <p class="rejected"><span class="mark" aria-hidden="true">!</span> {preview.rejected.length} could not be added: {preview.rejected.join(', ')}</p>
      {/if}
      {#if preview.newCount > 0}
        <div class="foot" data-shell-foot>
          {#if failure}<p class="error" role="alert">{failure}</p>{/if}
          <button bind:this={addButton} type="button" class="btn primary" disabled={!!busy} aria-busy={busy === 'add'} onclick={ask}>{busy === 'add' ? 'Adding…' : `Add ${skillCount(preview.newCount)}`}</button>
        </div>
      {:else}
        <p class="nothing">Nothing new to add.</p>
      {/if}
    </div>
  {/if}
</WorkspaceDialog>

{#if asking}
  <AddStatusDialog title={(status) => addAllTitle(asking?.count ?? 0, asking?.machines ?? null, status)} body="Active puts them on every machine. Archived keeps them in your library, off your machines." confirmLabel={`Add ${skillCount(asking.count)}`}
    onconfirm={(status) => void add(status)} oncancel={() => (asking = null)} />
{/if}

<style>
  .lede { margin: 0 0 16px; color: var(--muted); font-size: 0.875rem; }
  label { display: block; margin: 0 0 6px; font-size: 0.875rem; font-weight: 600; }
  .entry { display: flex; flex-wrap: wrap; gap: 8px; }
  .entry input { flex: 1 1 260px; }
  .error { margin: 8px 0 0; color: var(--bad); font-size: 0.875rem; overflow-wrap: anywhere; }
  .result { margin: 0; font-weight: 600; }
  .result:not(:empty) { margin-top: 12px; }

  .preview { padding-top: 20px; border-top: 1px solid var(--line-soft); }
  .head { display: flex; flex-wrap: wrap; align-items: baseline; gap: 2px 12px; }
  h3 { margin: 0; font: 500 1.2rem/1.3 var(--serif); letter-spacing: -0.01em; overflow-wrap: anywhere; }
  .origin, .about { color: var(--muted); font-size: 0.875rem; overflow-wrap: anywhere; }
  .about { margin: 4px 0 0; }
  .summary { margin: 8px 0 0; font-weight: 600; font-variant-numeric: tabular-nums; }
  .skills { list-style: none; margin: 12px 0 0; padding: 0; }
  .skills li { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 0 12px; padding: 8px 0; border-top: 1px solid var(--line-soft); font-size: 0.875rem; }
  .name { font-weight: 600; overflow-wrap: anywhere; }
  .have { color: var(--good); white-space: nowrap; }
  .source { grid-column: 1; color: var(--muted); font: 0.875rem/1.5 var(--mono); overflow-wrap: anywhere; }
  .kind { grid-column: 2; justify-self: end; color: var(--muted); }
  .rejected { margin: 12px 0 0; font-size: 0.875rem; overflow-wrap: anywhere; }
  .mark { display: inline-block; min-width: 1em; color: var(--warn); font-weight: 700; text-align: center; }
  .nothing { margin: 16px 0 0; color: var(--muted); }
  /* A long list scrolls under its Add, which stays in view. The shadow covers the dialog's own padding below it, where
     the list would otherwise show through. */
  .foot { position: sticky; bottom: 0; display: flex; flex-wrap: wrap; justify-content: flex-end; align-items: center; gap: 8px 12px; margin-top: 4px; padding-top: 12px; background: var(--card); border-top: 1px solid var(--line-soft); box-shadow: 0 20px 0 var(--card); }
  .foot .error { flex: 1 1 200px; margin: 0; }
  @media (max-width: 560px) { .foot .btn, .entry .btn { width: 100%; } }
</style>
