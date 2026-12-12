<script lang="ts">
  import { req, type SkillPolicy } from '../api'
  import { agoLabel } from '../time'

  type SharedSkillMatchState = 'match' | 'different' | 'missing' | 'local' | 'unknown'
  type PreviewAction = 'candidate' | 'leave' | 'match' | 'review'
  const accessDetails = {
    'scan-only': 'Scan-only. The machine last reported that file writes are off.',
    legacy: 'This machine last reported no sync block. This preview does not change its current sync.',
    locked: 'The machine last reported that it is locked.',
    'other-enrolment': 'Another enrolment controls writes to this home folder.',
    paused: 'Skill sync is paused for this enrolment.',
    offline: 'No recent check-in. Nothing can be confirmed for a first sync.',
    'needs-update': 'Update the connector before planning changes.',
    'needs-newer-controller': 'Update the controller before planning changes.',
    unknown: 'No sync access report for this enrolment yet.',
    'inventory-only': 'Inventory only. Permission to write has not been verified.',
  }
  const previewLabels: Record<PreviewAction, string> = {
    candidate: 'Could add', leave: 'Leave alone', match: 'Already matches', review: 'Needs review',
  }
  type Entry = { name: string; action: PreviewAction; path?: string; revision?: string }
  type SharedSkillComparison = {
    state: 'compared' | 'not_reported' | 'incomplete' | 'stale' | 'paused'
    reportedAt?: number
    skills: { name: string; state: SharedSkillMatchState }[]
    core?: { version: number; count: number; access: keyof typeof accessDetails; entries: Entry[] }
    preview?: {
      machine: string
      folder: string
      access: keyof typeof accessDetails
      entries: Entry[]
    }
  }
  async function compareSharedSkillFiles(agentId: string, signal: AbortSignal): Promise<SharedSkillComparison> {
    return (await req(`/api/v2/sync/skills/compare?agentId=${encodeURIComponent(agentId)}`, { signal }, true)).json()
  }

  let { agentId, mode }: { agentId: string; mode?: SkillPolicy } = $props()
  let refresh = $state(0)
  let comparison = $state<SharedSkillComparison>()
  let failed = $state(false)
  const labels: Record<SharedSkillMatchState, string> = {
    match: 'Matches saved version', different: 'Files differ', missing: 'Not seen in shared folder',
    local: 'Outside the current sync set', unknown: 'Could not verify version',
  }
  const unavailable = {
    not_reported: 'No comparable file report for this enrolment yet. This does not mean skills are missing.',
    incomplete: 'The last file scan was incomplete. Reet cannot confirm what matches or what is missing.',
    stale: 'The file report is out of date. Refresh after the machine reports again.',
    paused: 'Skill sync is paused for this machine. No comparison is shown.',
  }
  const exceptions = $derived(comparison?.skills.filter(skill => skill.state !== 'match') ?? [])
  const matches = $derived(comparison?.skills.filter(skill => skill.state === 'match') ?? [])
  const preview = $derived(comparison?.preview)
  const core = $derived(comparison?.core)
  const ordered = (entries: Entry[]) => [...entries].sort((a, b) => Number(a.action !== 'review') - Number(b.action !== 'review'))
  const counts = $derived(core ? (['review', 'candidate', 'match', 'leave'] as const)
    .map(action => ({ label: previewLabels[action], count: core.entries.filter(e => e.action === action).length }))
    .filter(row => row.count > 0) : [])
  $effect(() => {
    const id = agentId
    refresh
    comparison = undefined
    failed = false
    const abort = new AbortController()
    void compareSharedSkillFiles(id, abort.signal).then(result => {
      if (!abort.signal.aborted) comparison = result
    }).catch(() => {
      if (!abort.signal.aborted) failed = true
    })
    return () => abort.abort()
  })
</script>

{#snippet entries(list: Entry[], label: string)}
  <ul aria-label={label} class="plan-entries">
    {#each ordered(list) as skill (skill.name)}
      <li>
        <div>
          <strong>{skill.name}</strong>
          {#if skill.path}<code>{skill.path}</code>{/if}
          {#if skill.revision}<span>Revision <code>{skill.revision}</code></span>{/if}
        </div>
        <span class:attention={skill.action === 'review'}>{previewLabels[skill.action]}</span>
      </li>
    {/each}
  </ul>
  {#if list.some(skill => skill.action === 'candidate')}
    <p>“Could add” is based on the last skill scan. The machine must still check that the target path is free.</p>
  {/if}
{/snippet}

<section aria-label="Compare shared skill files">
  {#if core && preview}
    <section class="core-preview" aria-label="Core preview">
      <h4>Core preview</h4>
      <p><strong>{preview.machine}</strong> · <code>{preview.folder}</code> only</p>
      <p>{mode === 'follow-core' ? 'This machine is set to Follow Core.' : 'This machine is not set to Follow Core.'} Preview only; no files will change.</p>
      {#if core.count === 0}
        <p>Core is empty. <a href="/skills?core=1">Choose Core skills</a>.</p>
      {:else}
        <p>{core.count} {core.count === 1 ? 'saved skill' : 'saved skills'} · <a href="/skills?core=1">View Core skills</a></p>
        {#if comparison?.state !== 'compared'}
          <p>No file actions can be previewed without a complete, recent scan.</p>
        {:else}
          <p>{accessDetails[core.access]}</p>
          {#if counts.length}
            <ul class="totals" aria-label="Core preview summary">
              {#each counts as row (row.label)}<li><strong>{row.count}</strong> {row.label.toLowerCase()}</li>{/each}
            </ul>
          {/if}
          {@render entries(core.entries, 'Core skill actions')}
        {/if}
      {/if}
    </section>
  {/if}

  <div class="head">
    <div><h4>Compared with saved Active skills</h4><p>Shared home folder only. This check does not change or back up files.</p></div>
    <button type="button" onclick={() => refresh++}>Refresh comparison</button>
  </div>
  {#if failed}
    <p role="alert">Could not load this comparison. Try refreshing it.</p>
  {:else if !comparison}
    <p role="status">Reading the last file report…</p>
  {:else if comparison.state !== 'compared'}
    <p role="status">{unavailable[comparison.state]}</p>
  {:else}
    <p class="label">At the last file report{comparison.reportedAt ? ` (${agoLabel(comparison.reportedAt)})` : ''}</p>
    {#if exceptions.length}
      <ul class="versions">
        {#each exceptions as skill (skill.name)}
          <li><strong>{skill.name}</strong><span>{labels[skill.state]}</span></li>
        {/each}
      </ul>
    {/if}
    {#if matches.length}
      <details>
        <summary>{matches.length} {matches.length === 1 ? 'skill matches' : 'skills match'} the saved version</summary>
        <ul>{#each matches as skill (skill.name)}<li>{skill.name}</li>{/each}</ul>
      </details>
    {/if}
    {#if !comparison.skills.length}<p>No skills in this comparison.</p>{/if}
  {/if}
  {#if preview && !core}
    <details class="first-sync">
      <summary>Preview a first sync</summary>
      <div class="plan">
        <div class="target">
          <h5>{preview.machine}</h5>
          <p><code>{preview.folder}</code> only</p>
        </div>
        <p>{accessDetails[preview.access]}</p>
        <p>This illustrates a first sync using saved Active skills, not a configured Core set. It queues nothing and would not remove or replace any files.</p>
        {#if comparison?.state !== 'compared'}
          <p>No file actions can be previewed until there is a complete, recent report for this folder.</p>
        {:else if preview.entries.length}
          {@render entries(preview.entries, 'Previewed skill actions')}
        {:else}
          <p>No saved or local skills to preview in this folder.</p>
        {/if}
      </div>
    </details>
  {/if}
</section>

<style>
  section { grid-column: 1 / -1; min-width: 0; padding-bottom: 14px; border-bottom: 1px solid var(--line); }
  .core-preview { display: grid; gap: 6px; max-width: 48rem; margin-bottom: 12px; overflow-wrap: anywhere; }
  .core-preview h4 { margin: 0; }
  .totals { display: flex; flex-wrap: wrap; gap: 4px 14px; border-bottom: 1px solid var(--line); padding-bottom: 5px; list-style: none; margin: 2px 0; padding-inline: 0; }
  .totals strong { font-variant-numeric: tabular-nums; }
  @media (pointer: coarse) { .core-preview a { display: inline-flex; min-height: 44px; align-items: center; } }
  .head { display: flex; justify-content: space-between; align-items: start; gap: 8px 16px; flex-wrap: wrap; margin-bottom: 8px; }
  h4, p { margin: 0; }
  h4 { font-size: 0.9375rem; margin-bottom: 3px; }
  p, li { font-size: 0.875rem; line-height: 1.45; color: var(--muted); }
  .label, strong { color: var(--ink); }
  .label { font-weight: 600; }
  .versions { max-width: 48rem; list-style: none; margin: 6px 0; padding: 0; }
  .versions li { display: grid; grid-template-columns: minmax(0, 2fr) minmax(0, 3fr); gap: 2px 16px; border-top: 1px solid var(--line); padding: 6px 0; }
  summary, button { color: var(--accent-text); cursor: pointer; }
  summary { padding: 8px 0; }
  button { font: inherit; font-size: 0.875rem; text-decoration: underline; text-underline-offset: 2px; background: none; border: 0; padding: 0; }
  .first-sync { margin-top: 6px; border-top: 1px solid var(--line); }
  .plan { display: grid; gap: 8px; max-width: 48rem; padding: 4px 0 10px; overflow-wrap: anywhere; }
  .plan h5 { margin: 0 0 2px; font-size: 0.9375rem; }
  .plan-entries { margin: 0; padding: 0; list-style: none; }
  .plan-entries li { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 3px 16px; border-top: 1px solid var(--line); padding: 8px 0; }
  .plan-entries li div { display: grid; gap: 2px; }
  .plan-entries .attention { color: var(--ink); font-weight: 600; }
  @media (max-width: 650px) { .versions li, .plan-entries li { grid-template-columns: minmax(0, 1fr); } }
  @media (pointer: coarse) { summary, button { min-height: 44px; } }
</style>
