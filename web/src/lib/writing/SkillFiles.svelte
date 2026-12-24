<script lang="ts">
  // The Files tab: what goes with the SKILL.md. It keeps nothing: each change is handed over as the whole set.
  import { MAX_BUNDLE_BYTES, MAX_SUPPORTING_FILES, supportingPathProblem } from '../skillImport'
  import { chosenFiles, droppedFiles, formatSize, importablePath, sizeOf, textSize, toBase64, type Dropped } from './files'

  let { files, content, canWrite, onchange }: {
    files: Record<string, string>
    /** The SKILL.md, which counts in the size. */
    content: string
    canWrite: boolean
    onchange: (files: Record<string, string>) => void
  } = $props()

  const id = $props.id()
  const list = $derived(Object.entries(files))
  // Not `in`: every object has a constructor, and a file can be called that.
  const has = (path: string) => Object.hasOwn(files, path)
  const size = $derived(textSize(content) + list.reduce((sum, [, data]) => sum + sizeOf(data), 0))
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
    const names = new Set([...Object.keys(files), ...chosen.map(({ path }) => path)])
    const total = chosen.reduce((sum, { path, file }) => sum + file.size - (has(path) ? sizeOf(files[path]) : 0), size)
    if (names.size > MAX_SUPPORTING_FILES) { filesFailed = 'A skill can have at most 100 supporting files, so nothing was added.'; return }
    if (total > MAX_BUNDLE_BYTES) { filesFailed = 'A skill can be at most 2 MiB with its files, so nothing was added.'; return }
    reading = true
    try {
      const added = Object.fromEntries(await Promise.all(chosen.map(async ({ path, file }) => [path, toBase64(new Uint8Array(await file.arrayBuffer()))])))
      const replaced = Object.keys(added).filter(has)
      filesSaid = replaced.length ? `Replaced ${replaced.join(', ')}.` : `Added ${chosen.length} ${chosen.length === 1 ? 'file' : 'files'}.`
      onchange({ ...files, ...added })
    } catch (e) {
      filesFailed = `Could not read that: ${e instanceof Error ? e.message : String(e)}`
    } finally {
      reading = false
    }
  }
  function renameFile(event: Event, was: string) {
    const input = event.currentTarget as HTMLInputElement, name = input.value.trim()
    filesFailed = filesSaid = ''
    if (!name || (name !== was && has(name))) {
      filesFailed = name ? `Another file has that path already, so ${was} keeps its own.` : `A file needs a path, so ${was} keeps its own.`
      input.value = was
    } else onchange(Object.fromEntries(list.map(([path, data]) => [path === was ? name : path, data])))
  }
  function removeFile(name: string) {
    filesFailed = filesSaid = ''
    onchange(Object.fromEntries(list.filter(([path]) => path !== name)))
    adder?.focus()
  }
</script>

<div class="files">
  {#if canWrite}
    <button type="button" class="dropzone" class:active={dropActive} bind:this={adder} aria-disabled={reading} onclick={() => { if (!reading) filePicker?.click() }}
      ondragover={event => { event.preventDefault(); dropActive = true }} ondragleave={() => (dropActive = false)}
      ondrop={async event => { event.preventDefault(); dropActive = false; if (event.dataTransfer) await addFiles(await droppedFiles(event.dataTransfer)) }}>
      <strong>{reading ? 'Reading files…' : 'Add files'}</strong> <span>Choose them, or drop files and folders here.</span>
    </button>
    <input class="vh" type="file" multiple tabindex="-1" aria-hidden="true" bind:this={filePicker} onchange={event => void addFiles(chosenFiles(event))} />
  {/if}
  <p class="hint">Scripts, examples or notes that go with the skill. {formatSize(size)} of 2 MiB, up to 100 files.{#if list.length && canWrite}{' '}Edit a path to put a file in a folder, such as scripts/ or references/.{/if}</p>
  {#if filesFailed}<p class="bad" role="alert">{filesFailed}</p>{:else}<p class="hint" role="status">{filesSaid}</p>{/if}
  {#if list.length}
    <ul>
      {#each list as [name, data], at}
        {@const problem = supportingPathProblem(name, Object.keys(files).filter(other => other !== name))}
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

<style>
  .files { display: grid; grid-template-columns: minmax(0, 1fr); gap: 12px; padding: 16px; }
  .dropzone { display: grid; gap: 2px; width: 100%; padding: 20px 16px; border: 1px dashed var(--line-strong); border-radius: 12px; background: var(--bg); color: var(--ink); text-align: center; cursor: pointer; }
  .dropzone:hover, .dropzone.active { border-color: var(--accent); background: var(--accent-wash); }
  .dropzone > * { pointer-events: none; } /* so a drag over the words is still over the box */
  .dropzone span { color: var(--muted); font-size: 0.875rem; }
  ul { display: grid; grid-template-columns: minmax(0, 1fr); gap: 8px; margin: 0; padding: 0; list-style: none; }
  .file { display: flex; align-items: center; gap: 4px 12px; }
  .file input, .file code { flex: 1; min-width: 0; font-family: var(--mono); overflow-wrap: anywhere; }
  p { margin: 0; font-size: 0.875rem; overflow-wrap: anywhere; }
  .hint { color: var(--muted); font-size: 0.875rem; }
  .bad { color: var(--bad); }
  @media (max-width: 560px) {
    .file { flex-wrap: wrap; }
    .file input { flex: 1 0 100%; }
  }
</style>
