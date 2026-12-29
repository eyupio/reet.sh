<script lang="ts">
  import Skeleton from './Skeleton.svelte'
  import { onMount } from 'svelte'
  import CollectionPanel from './CollectionPanel.svelte'
  import { teamUsageCountLabel, teamUsageMatchesSearch } from './adminTeam'
  import { getRollup, type Rollup, type RollupSkill } from './api'
  import { csvText } from './csv'

  let { currentEmail = '', onerror }: { currentEmail?: string; onerror?: (e: unknown) => void } = $props()

  let rollup = $state<Rollup | null>(null)
  let rollupError = $state('')
  let rollupLoading = $state(true)
  let rollupList = $state(0)
  let rollupTag = $state('')
  let teamQuery = $state('')
  let rollupSort = $state<'adoption' | 'name'>('adoption')

  async function loadRollup() {
    rollupLoading = true
    try {
      rollup = await getRollup()
      rollupError = ''
    } catch (e) {
      rollupError = e instanceof Error ? e.message : String(e)
      onerror?.(e)
    } finally {
      rollupLoading = false
    }
  }

  const rollupTags = $derived.by(() => {
    const names = new Set<string>()
    for (const skill of rollup?.skills ?? []) for (const tag of skill.tags ?? []) names.add(tag)
    return [...names].sort((a, b) => a.localeCompare(b))
  })

  const rollupRows = $derived.by(() => {
    const rows = (rollup?.skills ?? []).filter((skill) => {
      if (rollupList !== 0 && !(skill.lists ?? []).some((list) => list.id === rollupList)) return false
      if (rollupTag && !(skill.tags ?? []).includes(rollupTag)) return false
      return teamUsageMatchesSearch(skill, teamQuery)
    })
    return [...rows].sort((a, b) => {
      if (rollupSort === 'name') return a.name.localeCompare(b.name)
      return b.usedBy - a.usedBy || a.name.localeCompare(b.name)
    })
  })

  const teamCount = $derived(teamUsageCountLabel(rollupRows.length, rollup?.skills.length ?? 0))
  const teamCountLabel = $derived(rollupLoading && !rollup ? 'Reading team usage…' : !rollup ? 'Team usage unavailable' : teamCount)
  const rollupSkillByID = $derived(new Map((rollup?.skills ?? []).map((skill) => [skill.id, skill] as const)))
  const unlistedSkills = $derived((rollup?.drift.unlisted ?? []).map((id) => rollupSkillByID.get(id)).filter((skill): skill is RollupSkill => Boolean(skill)))
  const majorityCount = $derived((rollup?.skills ?? []).filter((skill) => (rollup?.teamSize ?? 0) > 0 && skill.usedBy * 2 > (rollup?.teamSize ?? 0)).length)

  function clearTeamFilters() {
    teamQuery = ''
    rollupList = 0
    rollupTag = ''
    rollupSort = 'adoption'
  }

  function usedMembers(skill: RollupSkill) {
    return (skill.members ?? []).filter((member) => member.used)
  }

  function environmentChips(skill: RollupSkill) {
    return (skill.members ?? []).flatMap((member) => (member.environments ?? []).map((env) => ({ member: member.name, env })))
  }

  function downloadCSV() {
    const data = rollup
    if (!data) return
    const header = ['skill', 'source', 'lists', 'used_by', 'team_size', 'on_shelf', 'machines', 'used_members', 'environments']
    const rows = rollupRows.map((skill) => {
      const envs = environmentChips(skill).map(({ member, env }) => `${member} on ${env}`).join('; ')
      return [
        skill.name,
        skill.source,
        (skill.lists ?? []).map((list) => list.name).join('; '),
        skill.usedBy,
        data.teamSize,
        skill.onShelf,
        skill.environmentLinks,
        usedMembers(skill).map((member) => member.name).join('; '),
        envs,
      ]
    })
    const csv = csvText([header, ...rows])
    const url = URL.createObjectURL(new Blob([csv], { type: 'text/csv;charset=utf-8' }))
    const a = document.createElement('a')
    a.href = url
    a.download = 'reet-team-rollup.csv'
    document.body.appendChild(a)
    a.click()
    a.remove()
    setTimeout(() => URL.revokeObjectURL(url), 1000)
  }

  onMount(() => { void loadRollup() })
</script>

{#snippet teamDetails(skill: RollupSkill)}
  {#if rollup?.individual}
    <details class="team-details">
      <summary>{usedMembers(skill).length} {usedMembers(skill).length === 1 ? 'person' : 'people'} · {environmentChips(skill).length} {environmentChips(skill).length === 1 ? 'agent report' : 'agent reports'}</summary>
      {#if usedMembers(skill).length}
        <div class="memberchips">{#each usedMembers(skill) as member (member.id)}<span class="memberchip">{member.name}</span>{/each}</div>
      {:else}<p class="muted">Nobody yet</p>{/if}
      <ul class="report-list">{#each environmentChips(skill) as chip}<li><strong>{chip.member}</strong><span>{chip.env}</span></li>{/each}</ul>
    </details>
  {:else}<span class="muted">Counts only</span>{/if}
{/snippet}

<section aria-labelledby="admin-team">
  <h2 id="admin-team" class="vh">Skill adoption</h2>
  <CollectionPanel label="Team usage" count={teamCountLabel}>
    {#snippet actions()}
      <button type="button" class="btn quiet" onclick={downloadCSV} disabled={rollupRows.length === 0}>Download CSV</button>
      <button type="button" class="btn quiet" onclick={loadRollup} disabled={rollupLoading}>Refresh</button>
    {/snippet}
    {#snippet toolbar()}
      {#if rollup}
        <div class="team-summary" role="group" aria-label="Team usage summary">
          <span><strong>{rollup.teamSize}</strong> {rollup.teamSize === 1 ? 'person' : 'people'}</span>
          <span><strong>{majorityCount}</strong> used by more than half</span>
          <span><strong>{unlistedSkills.length}</strong> in use, on no list</span>
          <span><strong>{rollup.drift.unused.length}</strong> list skills unused</span>
        </div>
      {/if}
      {#if rollup && !rollup.individual}<p class="privacy-note">Per-person rows are hidden by the owner. This view shows counts only.</p>{/if}
      <div class="team-toolbar">
        <label class="team-search">Search skills
          <input type="search" bind:value={teamQuery} placeholder="Name, source, list or tag" />
        </label>
        <div class="team-filters">
          <label>List<select aria-label="List" bind:value={rollupList}><option value={0}>All lists</option>{#each rollup?.lists ?? [] as list (list.id)}<option value={list.id}>{list.name}</option>{/each}</select></label>
          <label>Tag<select aria-label="Tag" bind:value={rollupTag}><option value="">All tags</option>{#each rollupTags as tag}<option value={tag}>{tag}</option>{/each}</select></label>
          <label>Sort<select aria-label="Sort" bind:value={rollupSort}><option value="adoption">Adoption</option><option value="name">Name</option></select></label>
        </div>
      </div>
    {/snippet}

    {#if rollupError && !rollup}
      <div class="state-block error" role="alert"><p>{rollupError}</p><button type="button" class="btn" onclick={loadRollup}>Try again</button></div>
    {:else if rollupLoading && !rollup}
      <Skeleton label="Reading team usage…" shape="lines" count={4} />
    {:else if !rollup}
      <div class="state-block"><h2>The rollup is not available yet.</h2><p>Refresh to read it again.</p></div>
    {:else}
      {#if rollupError}<p class="error" role="alert">{rollupError}</p>{/if}
      {#if rollupRows.length === 0}
        <div class="state-block">
          <h2>No skill matches those filters.</h2>
          <p>Try another search, or clear the list and tag filters.</p>
          <button type="button" class="btn" onclick={clearTeamFilters}>Clear filters</button>
        </div>
      {:else}
        <div class="usage-list">
          {#each rollupRows as skill (skill.id)}
            <div class="usage-row">
              <div class="usage-identity">
                <strong>{skill.name}</strong>
                <code>{skill.source || 'Local skill'}</code>
                {#if skill.lists?.length}<div class="listchips">{#each skill.lists as list (list.id)}<a class="listchip" href={`/lists/${list.id}`}>{list.name}</a>{/each}</div>{/if}
                {#if skill.tags?.length}<div class="tagchips">{#each skill.tags as tag}<span class="tagchip">{tag}</span>{/each}</div>{/if}
              </div>
              <div class="usage-metrics">
                <div class="adoption"><span class="metric-label">In use</span><strong>{skill.usedBy} / {rollup.teamSize}</strong><span class="bar" aria-hidden="true"><i style={`width:${rollup.teamSize ? Math.round((skill.usedBy / rollup.teamSize) * 100) : 0}%`}></i></span></div>
                <div><span class="metric-label">Saved by</span><strong>{skill.onShelf}</strong></div>
                <div><span class="metric-label">Agent reports</span><strong>{skill.environmentLinks}</strong></div>
              </div>
              <div class="usage-team">{@render teamDetails(skill)}</div>
            </div>
          {/each}
        </div>
      {/if}
    {/if}
  </CollectionPanel>

  {#if rollup}
    <details class="additional-usage"><summary>List gaps & people</summary>
    <div class="drift">
      <div class="driftcol">
        <h4>In use, on no list <small>{unlistedSkills.length}</small></h4>
        {#if unlistedSkills.length === 0}
          <p class="muted">Every skill in use is on a list.</p>
        {:else}
          <ul>
            {#each unlistedSkills as skill (skill.id)}
              <li><strong>{skill.name}</strong><small>{skill.usedBy} of {rollup.teamSize} use it</small>{#if rollup.individual && usedMembers(skill).length}<span>{usedMembers(skill).map((member) => member.name).join(', ')}</span>{/if}</li>
            {/each}
          </ul>
        {/if}
      </div>
      <div class="driftcol">
        <h4>On a list, nobody uses <small>{rollup.drift.unused.length}</small></h4>
        {#if rollup.drift.unused.length === 0}
          <p class="muted">Every listed skill is in use by someone.</p>
        {:else}
          <ul>
            {#each rollup.drift.unused as item (`${item.listId}-${item.skillId}`)}
              <li><strong>{item.name}</strong><small>{item.listName}</small><span>{item.source}</span></li>
            {/each}
          </ul>
        {/if}
      </div>
    </div>

    <div class="people-summary">
      <h4>People <small>{rollup.teamSize}</small></h4>
      {#if rollup.individual}
        <div class="peoplegrid">
          {#each rollup.members as member (member.id)}
            <article class:empty-person={member.installed === 0}>
              <strong>{member.name}</strong>
              <small>{member.role}{#if member.email === currentEmail} · you{/if}</small>
              <span>{member.used} in use · {member.installed} installed</span>
            </article>
          {/each}
        </div>
      {:else}
        <p class="muted">{rollup.teamSize} active people; {rollup.nothingInstalled === 1 ? '1 has' : `${rollup.nothingInstalled} have`} nothing installed.</p>
      {/if}
    </div>
    </details>
  {/if}
</section>

<style>
  .muted { margin: 8px 0 0; color: var(--muted); }
  .error { margin: 8px 0 0; color: var(--bad); font-size: 0.875rem; }
  .state-block { padding: 24px 0 16px; max-width: 58ch; }
  .state-block h2 { font: 500 1.25rem/1.2 var(--serif); letter-spacing: -0.02em; margin: 0; }
  .state-block p { margin: 6px 0 12px; color: var(--muted); }
  .team-summary { display: flex; flex-wrap: wrap; gap: 6px 16px; margin-bottom: 12px; color: var(--muted); font-size: 0.875rem; font-variant-numeric: tabular-nums; }
  .team-summary strong { color: var(--ink); font-variant-numeric: tabular-nums; }
  .privacy-note { margin: 0 0 12px; color: var(--muted); font-size: 0.875rem; }
  .team-toolbar { display: flex; align-items: flex-end; flex-wrap: wrap; gap: 12px 16px; }
  .team-search { flex: 1 1 240px; display: grid; gap: 6px; color: var(--muted); font-size: 0.875rem; }
  .team-search input { width: 100%; }
  .team-filters { display: flex; align-items: flex-end; flex-wrap: wrap; gap: 10px; }
  .team-filters label { display: grid; gap: 4px; color: var(--muted); font-size: 0.875rem; font-weight: 600; }
  .team-filters select { min-height: 36px; padding: 6px 10px; }
  .usage-list { display: grid; }
  .usage-row { display: grid; grid-template-columns: minmax(0, 1.1fr) minmax(0, 1fr); gap: 10px 20px; padding: 16px 2px; border-top: 1px solid var(--line-soft); }
  .usage-row:first-child { border-top: 0; }
  .usage-identity { min-width: 0; }
  .usage-identity strong { display: block; font-size: 0.95rem; overflow-wrap: anywhere; }
  .usage-identity code { display: block; margin-top: 2px; color: var(--muted); font-size: 0.875rem; overflow-wrap: anywhere; }
  .usage-identity .listchips { margin-top: 6px; }
  .tagchips { display: flex; flex-wrap: wrap; gap: 4px; margin-top: 6px; }
  .tagchip { padding: 2px 7px; border: 1px solid var(--line); border-radius: 6px; color: var(--muted); font-size: 0.875rem; }
  .usage-metrics { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 10px; align-content: start; font-variant-numeric: tabular-nums; }
  .usage-metrics > div { display: grid; gap: 2px; align-content: start; }
  .metric-label { color: var(--muted); font-size: 0.875rem; }
  .usage-metrics strong { font-size: 0.9rem; font-variant-numeric: tabular-nums; }
  .adoption .bar { margin-top: 4px; }
  .usage-team { grid-column: 2; border-top: 1px solid var(--line-soft); padding-top: 6px; }
  .listchips, .memberchips { display: flex; flex-wrap: wrap; gap: 4px; }
  .listchip {
    display: inline-flex; padding: 2px 7px; border: 1px solid color-mix(in srgb, var(--accent) 30%, var(--line));
    border-radius: 6px; background: color-mix(in srgb, var(--tint) 25%, var(--card)); color: var(--accent-text);
    font-size: 0.875rem; font-weight: 600; text-decoration: none;
  }
  .listchip:hover { border-color: var(--accent); text-decoration: underline; text-underline-offset: 2px; }
  .memberchip { padding: 2px 7px; border: 1px solid color-mix(in srgb, var(--good) 30%, var(--line)); border-radius: 6px; color: var(--good); font-size: 0.875rem; }
  .adoption { display: grid; gap: 4px; min-width: 72px; }
  .bar { display: block; height: 4px; min-width: 64px; border-radius: 4px; background: var(--line); overflow: hidden; }
  .bar i { display: block; height: 100%; border-radius: inherit; background: var(--accent); }
  .drift { display: grid; grid-template-columns: 1fr 1fr; gap: 16px; margin-top: 24px; }
  .driftcol h4, .people-summary h4 { margin: 0; font-size: 0.875rem; font-weight: 600; }
  .driftcol h4 small, .people-summary h4 small { margin-left: 5px; color: var(--muted); font-weight: 500; font-variant-numeric: tabular-nums; }
  .driftcol ul { list-style: none; margin: 8px 0 0; padding: 0; }
  .driftcol li { display: grid; gap: 1px; padding: 7px 0; border-bottom: 1px solid var(--line); font-size: 0.875rem; }
  .driftcol li strong { font-weight: 600; overflow-wrap: anywhere; }
  .driftcol li small { color: var(--muted); font-variant-numeric: tabular-nums; }
  .driftcol li span { color: var(--muted); font-size: 0.875rem; overflow-wrap: anywhere; }
  .people-summary { margin-top: 24px; }
  .peoplegrid { display: grid; grid-template-columns: repeat(auto-fill, minmax(150px, 1fr)); gap: 8px; margin-top: 8px; }
  .peoplegrid article { padding: 8px 10px; border: 1px solid var(--line); border-radius: 8px; background: var(--card); }
  .peoplegrid article.empty-person { border-color: color-mix(in srgb, var(--bad) 32%, var(--line)); }
  .peoplegrid strong { display: block; font-size: 0.875rem; overflow-wrap: anywhere; }
  .peoplegrid small { display: block; color: var(--muted); font-size: 0.875rem; }
  .peoplegrid span { display: block; margin-top: 3px; color: var(--muted); font-size: 0.875rem; font-variant-numeric: tabular-nums; }
  @media (max-width: 720px) {
    .drift { grid-template-columns: 1fr; gap: 22px; }
  }
  @media (max-width: 650px) {
    .team-search { flex-basis: 100%; }
    .usage-row { grid-template-columns: 1fr; }
    .usage-team { grid-column: 1; }
  }
  .report-list { list-style: none; padding: 0; margin: 10px 0 0; }
  .team-details summary, .additional-usage > summary { cursor: pointer; min-height: 36px; font-size: 0.875rem; color: var(--ink); padding: 8px 0; }
  .team-details .memberchips { margin-top: 8px; }
  .report-list li { display: grid; gap: 3px; padding: 8px 0; border-top: 1px solid var(--line); overflow-wrap: anywhere; }
  .report-list strong { font-size: 0.875rem; font-weight: 500; }
  .report-list span { font-size: 0.875rem; color: var(--muted); }
  .additional-usage { border-top: 1px solid var(--line); margin-top: 20px; }
  @media (pointer: coarse) { .team-search input, .team-filters select { min-height: 44px; } .listchip { display: inline-flex; align-items: center; min-height: 44px; } .team-details summary, .additional-usage > summary { padding-block: 12px; } }
</style>
