<script lang="ts">
  import type { SkillPolicy, SyncEnvironment, SyncMachine } from '../api'
  import { groupLabel } from '../machines'
  import { agoLabel, formatWhen } from '../time'
  import SharedSkillComparison from './SharedSkillComparison.svelte'
  import MachineSkillPolicy from './MachineSkillPolicy.svelte'
  import Sentence from '../Sentence.svelte'

  const copyable = new Set(['agents', 'claude', 'cursor', 'codex', 'opencode'])

  let { groups, report, agentId, host, policy, canWrite, accounts, onpolicy, timeZone, dateFormat, oncopy }:
    { groups: SyncEnvironment[]; report?: SyncMachine; agentId?: string; host: string; policy?: SkillPolicy; canWrite: boolean; accounts: boolean; onpolicy: () => void; timeZone: string; dateFormat: string; oncopy?: (group: SyncEnvironment) => void } = $props()
  let open = $state(false)
  let changed = $state<{ agentId: string; policy: SkillPolicy; previous: SkillPolicy }>()
  let mode = $derived(changed && changed.agentId === agentId && changed.previous === policy ? changed.policy : policy)
  let followsExisting = $derived(!mode || mode === 'legacy')
</script>

<details ontoggle={event => { open = event.currentTarget.open }}>
  <summary>Review skills on this machine</summary>
  <div class="review">
    {#if open && agentId}
      {#if mode}
        {#key agentId}
          <MachineSkillPolicy {agentId} {host} policy={mode} {canWrite} {accounts}
            onsaved={next => {
              if (policy) changed = { agentId, policy: next, previous: policy }
              onpolicy()
            }} />
        {/key}
      {/if}
      {#key agentId}<SharedSkillComparison {agentId} {mode} {canWrite} />{/key}
    {/if}
    <section aria-label="Skill inventory">
      <h4>What Reet saw</h4>
      {#if groups.length}
        <ul>
          {#each groups as group (group.id)}
            <li>
              <strong>{groupLabel(group)}</strong>
              <span>{!group.scannedAt ? 'No scan recorded' : group.complete ? 'Reported inventory' : 'Incomplete scan'}</span>
              {#if group.scannedAt}<span>Last scan: <time title={formatWhen(group.scannedAt, timeZone, dateFormat)}>{agoLabel(group.scannedAt)}</time></span>{/if}
              {#if oncopy && mode !== 'scan-only' && group.complete && copyable.has(group.agent) && group.content?.skills.some(skill => skill.complete)}
                <button type="button" onclick={() => oncopy?.(group)}>Choose a skill to copy</button>
              {/if}
            </li>
          {/each}
        </ul>
      {:else}
        <p>No skill locations reported yet.</p>
      {/if}
    </section>
    <section aria-label="Skill sync evidence">
      <h4>What sync reported</h4>
      {#if report}
        {#if report.online === false || report.state === 'offline'}<p>Last known only. The machine is offline.</p>{/if}
        {#if report.lastSeen}<p>Connector last seen: <time title={formatWhen(report.lastSeen, timeZone, dateFormat)}>{agoLabel(report.lastSeen)}</time></p>{/if}
        {#if followsExisting && report.failed.length}
          <p class="label">Needs attention</p>
          <ul>
            {#each report.failed as item}
              <li><strong>{item.name}</strong><span><Sentence text={item.detail} /></span></li>
            {/each}
          </ul>
        {/if}
        {#if followsExisting && report.waiting.length}
          <p class="label">Waiting for sync</p>
          <ul>{#each report.waiting as name}<li>{name}</li>{/each}</ul>
        {/if}
        {#if !followsExisting}<p>No automatic skill changes are scheduled under this mode.</p>
        {:else if !report.failed.length && !report.waiting.length}<p>No pending changes or failures were listed in this report.</p>{/if}
      {:else}
        <p>{agentId ? 'No sync report for this enrolment.' : 'This machine does not have a connected enrolment here.'}</p>
      {/if}
      <a href="/sync">View fleet sync activity</a>
    </section>
    <p class="recovery"><strong>Recovery</strong><span>This view does not verify a restorable copy.</span></p>
  </div>
</details>

<style>
  details { min-width: 0; border-top: 1px solid var(--line); }
  summary { width: fit-content; padding: 9px 0; cursor: pointer; font-weight: 600; color: var(--accent-text); }
  summary:hover { color: var(--ink); }
  .review { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 16px 24px; padding: 4px 0 12px; overflow-wrap: anywhere; }
  section, .recovery { min-width: 0; }
  h4, p { margin: 0; }
  h4 { margin-bottom: 6px; font-size: 0.9375rem; }
  p, li { font-size: 0.875rem; line-height: 1.45; color: var(--muted); }
  strong, .label { color: var(--ink); }
  .label { margin-top: 8px; font-weight: 600; }
  ul { margin: 4px 0 0; padding-inline-start: 18px; }
  li + li { margin-top: 6px; }
  li span { display: block; }
  .recovery { grid-column: 1 / -1; padding-top: 10px; border-top: 1px solid var(--line); }
  .recovery strong { display: block; }
  button { font: inherit; padding: 0; border: 0; background: none; text-decoration: underline; cursor: pointer; text-align: start; }
  a, button { color: var(--accent-text); text-underline-offset: 2px; }
  @media (max-width: 650px) { .review { grid-template-columns: minmax(0, 1fr); } }
  @media (pointer: coarse) {
    summary, a, button { min-height: 44px; }
    a { display: inline-flex; align-items: center; }
  }
</style>
