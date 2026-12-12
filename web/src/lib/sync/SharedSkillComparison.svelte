<script lang="ts">
  import { req } from '../api'
  import { agoLabel } from '../time'

  type SharedSkillMatchState = 'match' | 'different' | 'missing' | 'local' | 'unknown'
  type SharedSkillComparison = {
    state: 'compared' | 'not_reported' | 'incomplete' | 'stale' | 'paused'
    reportedAt?: number
    skills: { name: string; state: SharedSkillMatchState }[]
  }
  async function compareSharedSkillFiles(agentId: string, signal: AbortSignal): Promise<SharedSkillComparison> {
    return (await req(`/api/v2/sync/skills/compare?agentId=${encodeURIComponent(agentId)}`, { signal }, true)).json()
  }

  let { agentId }: { agentId: string } = $props()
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

<section aria-label="Compare shared skill files">
  <div class="head">
    <div><h4>Compared with the active sync set</h4><p>Shared home folder only. This check does not change or back up files.</p></div>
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
</section>

<style>
  section { grid-column: 1 / -1; min-width: 0; padding-bottom: 14px; border-bottom: 1px solid var(--line); }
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
  @media (max-width: 650px) { .versions li { grid-template-columns: minmax(0, 1fr); } }
  @media (pointer: coarse) { summary, button { min-height: 44px; } }
</style>
