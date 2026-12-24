<script lang="ts">
  import { onMount } from 'svelte'
  import { ApiError, req } from '../api'

  type Member = { item: string; name: string; revision: string }
  type Option = { item: string; name: string; head: string; revisions: { id: string; savedAt: number }[] }
  type Core = { version: number; members: Member[]; options: Option[] }
  const url = '/api/v2/sync/skills/core'
  // ready: the list above it has come.
  let { canWrite, ready }: { canWrite: boolean; ready: boolean } = $props()
  // The address asks for this part.
  let asked = $state(new URLSearchParams(location.search).get('core') === '1' || location.hash === '#core-skills')
  let open = $state(false)
  let panel = $state<HTMLDetailsElement>()
  let core = $state<Core>()
  let draft = $state<Member[]>([])
  let picked = $state('')
  let loading = $state(false)
  let saving = $state(false)
  let needsReload = $state(false)
  let problem = $state('')
  let receipt = $state('')
  let dirty = $derived(!!core && (draft.length !== core.members.length ||
    draft.some(m => !core?.members.some(saved => saved.item === m.item && saved.revision === m.revision && saved.name === m.name))))
  let options = $derived(new Map(core?.options.map(s => [s.item, s])))
  let available = $derived(core?.options.filter(s => !draft.some(m => m.item === s.item)) ?? [])
  let invalid = $derived(draft.some(m => options.get(m.item)?.name !== m.name || !options.get(m.item)?.revisions.some(r => r.id === m.revision)))
  let choose = $state<HTMLSelectElement>()
  let reload = $state<HTMLButtonElement>()
  const dates = new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'short' })

  async function load() {
    if (loading || saving) return
    loading = true
    problem = ''
    receipt = ''
    try {
      core = await (await req(url, {}, true)).json() as Core
      draft = core.members.map(m => ({...m}))
      picked = ''
      needsReload = false
    } catch {
      problem = 'Could not load Core skills. Try again.'
    } finally {
      loading = false
    }
  }

  function add() {
    const skill = options.get(picked)
    if (!skill || draft.length >= 50 || draft.some(m => m.item === skill.item)) return
    draft = [...draft, {item: skill.item, name: skill.name, revision: skill.head}]
    picked = ''
    receipt = ''
    choose?.focus()
  }

  function remove(item: string) {
    draft = draft.filter(m => m.item !== item)
    receipt = ''
    if (choose && !choose.disabled) choose.focus()
    else reload?.focus()
  }

  async function save(event: SubmitEvent) {
    event.preventDefault()
    if (!canWrite || !core || !dirty || invalid || loading || saving || needsReload) return
    saving = true
    problem = ''
    receipt = ''
    try {
      await req(url, {
        method: 'PUT',
        body: JSON.stringify({expected: core.version, members: draft.map(({item, revision}) => ({item, revision}))}),
      })
      core = { ...core, version: core.version + 1, members: draft.map(m => ({...m})) }
      receipt = 'Core saved. No machine files changed.'
    } catch (error) {
      needsReload = !(error instanceof ApiError) || error.status === 409 || error.status === 422
      problem = error instanceof ApiError && error.status === 422
        ? 'A selection is no longer available. Reload Core and choose again.'
        : needsReload ? 'Could not confirm this draft. Reload Core to check what’s saved.'
          : 'Could not save Core. Your draft is still here.'
    } finally {
      saving = false
    }
  }

  onMount(() => {
    if (asked) {
      open = true
      void load()
    }
  })
  // Once, when what is above it and in it has come: both move it.
  $effect(() => {
    if (!asked || !ready || !(core || problem)) return
    asked = false
    panel?.scrollIntoView({block: 'start'})
  })
</script>

<details id="core-skills" class="core" bind:this={panel} {open} ontoggle={event => { open = event.currentTarget.open; if (open && !core && !problem) void load() }}>
  <summary><strong>Core skills</strong><span>{core ? `${core.members.length} saved` : 'Choose what belongs in Core'}</span></summary>
  <div class="body">
    <p>Choose exact saved versions for machines that will follow Core. Saving this list does not change Active or Archived skills, grant access, or change files.</p>
    {#if loading}<p role="status">Reading Core skills…</p>{/if}
    {#if problem}<p role="alert">{problem}</p>{/if}
    {#if !core && !loading && problem}
      <button class="btn" type="button" onclick={load}>Try again</button>
    {:else if core}
      <form onsubmit={save} aria-busy={saving || loading}>
        {#if !draft.length}<p class="empty">Core is empty. {canWrite ? 'Choose a skill with saved files to get started.' : 'No versions have been chosen.'}</p>{/if}
        {#if draft.length}
          <ul aria-label="Skills in Core">
            {#each draft as member (member.item)}
              {@const skill = options.get(member.item)}
              {@const revisions = skill?.revisions ?? []}
              <li>
                <div><strong>{skill?.name ?? member.name}</strong>
                  {#if skill && skill.name !== member.name}<p>Renamed since it was saved. Remove and add it again to use the new name.</p>
                  {:else if !revisions.some(r => r.id === member.revision)}<p>Saved version unavailable. Choose another version or remove this entry.</p>{/if}
                </div>
                {#if canWrite && revisions.length}
                  <select aria-label={`Version of ${skill?.name ?? member.name}`} value={member.revision} disabled={saving || loading || needsReload}
                    onchange={event => {
                      const revision = event.currentTarget.value
                      draft = draft.map(m => m.item === member.item ? {...m, revision} : m)
                      receipt = ''
                    }}>
                    {#if !revisions.some(r => r.id === member.revision)}<option value={member.revision} disabled>Unavailable version</option>{/if}
                    {#each revisions as rev (rev.id)}
                      <option value={rev.id}>{rev.id === skill?.head ? 'Current · ' : ''}{dates.format(rev.savedAt)} · {rev.id.slice(0, 8)}</option>
                    {/each}
                  </select>
                {:else}
                  <code>{member.revision}</code>
                {/if}
                {#if canWrite}<button class="btn quiet" type="button" aria-label={`Remove ${skill?.name ?? member.name} from Core`} disabled={saving || loading || needsReload} onclick={() => remove(member.item)}>Remove</button>{/if}
              </li>
            {/each}
          </ul>
        {/if}
        {#if canWrite}
          <div class="pick">
            <label>Skill to add
              <select bind:this={choose} bind:value={picked} disabled={saving || loading || needsReload || !available.length || draft.length >= 50}>
                <option value="">{available.length ? 'Choose a saved skill' : 'No other saved skills'}</option>
                {#each available as skill (skill.item)}<option value={skill.item}>{skill.name}</option>{/each}
              </select>
            </label>
            <button class="btn" type="button" disabled={!picked || saving || loading || needsReload || draft.length >= 50} onclick={add}>Add to draft</button>
          </div>
          <div class="actions">
            <button class="btn primary" type="submit" aria-disabled={!dirty || invalid || saving || loading || needsReload}>{saving ? 'Saving…' : 'Save Core'}</button>
            <button class="btn quiet" type="button" bind:this={reload} disabled={saving || loading} onclick={load}>{dirty ? 'Discard draft and reload' : 'Reload Core'}</button>
            {#if dirty}<span>Unsaved changes</span>{/if}
          </div>
        {/if}
        <p role="status">{receipt}</p>
      </form>
      {#if dirty}
        <p>Save or discard this draft before opening the machine preview.</p>
      {:else}
        <a href="/machines">Preview Core on a machine</a>
      {/if}
    {/if}
  </div>
</details>

<style>
  .core { border: 1px solid var(--line-strong); border-radius: var(--radius); margin: 12px 0; background: var(--card); }
  summary { padding: 10px 14px; cursor: pointer; }
  summary span { margin-inline-start: 8px; color: var(--muted); }
  .body { display: grid; gap: 10px; max-width: 54rem; padding: 2px 14px 14px; }
  .body p, .actions span { margin: 0; color: var(--muted); overflow-wrap: anywhere; }
  .body p { max-width: 68ch; }
  .body p[role="alert"] { color: var(--accent-text); }
  form { display: grid; gap: 8px; }
  ul { list-style: none; margin: 0; padding: 0; border-bottom: 1px solid var(--line); }
  li { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 18rem) auto; gap: 6px 10px; align-items: center; border-top: 1px solid var(--line); padding: 6px 0; overflow-wrap: anywhere; }
  .pick, .actions { display: flex; flex-wrap: wrap; align-items: end; gap: 8px; }
  label { display: grid; gap: 2px; min-width: 0; width: min(100%, 18rem); font-weight: 600; }
  select { padding: 8px; width: 100%; min-width: 0; color: var(--ink); background: var(--bg); border: 1px solid var(--line-strong); border-radius: 8px; font: inherit; }
  .actions { align-items: center; margin-top: 4px; }
  .actions button[aria-disabled="true"] { background: var(--line-soft); border-color: var(--line); color: var(--muted); cursor: default; }
  p[role="status"]:empty { display: none; }
  .body a { width: fit-content; }
  @media (max-width: 650px) {
    li { grid-template-columns: minmax(0, 1fr); }
    li .btn { justify-self: start; }
    summary span { display: block; margin-inline-start: 18px; }
  }
  @media (pointer: coarse) { summary, select, .btn, .body a { min-height: 44px; } select { font-size: 1rem; } .body a { display: inline-flex; align-items: center; } }
</style>
