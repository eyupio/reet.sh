<script lang="ts">
  import AgentMark from '../AgentMark.svelte'
  import Skeleton from '../Skeleton.svelte'
  import TryAgain from './TryAgain.svelte'
  import { readAgo, type PlanEntry } from '../agentAccounts'
  import { planLines, planNote, planSentence, sameWhy, type MachinePlanRead } from '../usage'

  // What each signed-in plan has left, a row for each, then a line for the agents with nothing to read, and why.
  let { rows, machines, failed, checking, now, oncheck }: {
    rows: { tool: string; name: string; entries: PlanEntry[] }[]
    /** What the machines answered; null until they have. */
    machines: MachinePlanRead[] | null
    /** The last read of the machines failed. */
    failed: boolean
    checking: boolean
    now: number
    /** `refresh` asks the machines to read again; without it the kept answers are read. */
    oncheck: (refresh: boolean) => void
  } = $props()

  const none = $derived(machines ? sameWhy(rows.filter(row => !row.entries.length).map(row => ({ tool: row.tool, name: row.name, why: planSentence(row.tool, row.name, machines, now) }))) : [])
  const capital = (word: string) => word[0].toUpperCase() + word.slice(1)
</script>

<section data-usage-plans aria-labelledby="usage-plans">
  <div class="head">
    <h2 id="usage-plans" tabindex="-1">Plan limits</h2>
    <button type="button" class="btn" aria-disabled={checking} aria-busy={checking} onclick={() => checking || oncheck(true)}>{checking ? 'Checking…' : 'Check plan limits'}</button>
  </div>
  <p class="intro">Allowances apply to each provider account. The machine shown is where reet read it.</p>
  {#if failed}
    <div class="notice" role="alert"><p>reet could not read your machines’ sign-ins.{#if machines}{' '}What is below is from the last read.{/if}</p><TryAgain busy={checking} to="usage-plans" onretry={() => oncheck(false)} /></div>
  {/if}
  {#if machines}
    <ul class="panel plans">
      {#each rows as row (row.tool)}
        {#each row.entries as entry (entry.key)}
          {@const note = planNote(entry, row.name, now)}
          {@const age = readAgo(entry.account.limitsAt, now)}
          <!-- Running low goes to a plan's own row, so the row can hold the focus. -->
          <li class="plan" class:stale={entry.stale} data-usage-plan-agent={row.tool} data-plan-key={entry.key} tabindex="-1">
            <div class="who">
              <h3><AgentMark tool={row.tool} size={18} />{row.name}</h3>
              {#if entry.account.account}<span class="account">{entry.account.account}</span>{/if}
              {#if entry.account.plan}<span class="pill">{capital(entry.account.plan)} plan</span>{/if}
              {#if entry.stale}<span class="pill">Last known</span>{/if}
            </div>
            <div class="read">
              <ul class="windows" aria-label={`${row.name} plan left`}>
                {#each planLines(entry, now) as line (line.key)}
                  <li class:low={line.low && !entry.stale} class:expired={line.expired}>
                    <span class="words">{line.words}</span>
                    <span class="meter" role="meter" aria-label={`${line.name} left`} aria-valuemin={0} aria-valuemax={100} aria-valuenow={line.left} aria-valuetext={`${entry.stale || line.expired ? 'Last known ' : ''}${line.left}% left`}><span style:width={line.left > 0 ? `max(4px, ${line.left}%)` : '0'}></span></span>
                  </li>
                {/each}
              </ul>
              <p class="detail source">Provider reading via {entry.host}{age ? ` ${age}` : ''}.{#if note}{' '}<span data-plan-note>{note}</span>{/if}</p>
            </div>
          </li>
        {/each}
      {/each}
      {#if none.length}
        <li class="without">
          <ul class="reasons" aria-label="Agents with no plan to read">
            {#each none as line (line.why)}<li data-plan-none={line.tools}>{#if line.names}<strong>{line.names}</strong>{/if}<span data-plan-why>{line.why}</span></li>{/each}
          </ul>
        </li>
      {/if}
    </ul>
  {:else if !failed}
    <Skeleton label="Reading sign-ins…" shape="rows" count={3} />
  {/if}
</section>

<style>
  .plans { margin: 0; padding: 0; list-style: none; }
  .plan { display: grid; grid-template-columns: 220px minmax(0, 1fr); gap: 8px 24px; padding: 14px 16px; scroll-margin: 80px; }
  .plan + .plan { border-top: 1px solid var(--line-soft); }
  .plan:focus { outline: 2px solid var(--focus); outline-offset: -2px; border-radius: 12px; }
  .who { display: flex; flex-wrap: wrap; align-content: start; align-items: center; gap: 4px 8px; min-width: 0; font-size: 14px; }
  .who h3 { width: 100%; }
  .account { min-width: 0; color: var(--muted); overflow-wrap: anywhere; }
  .pill { flex: none; padding: 0 8px; border: 1px solid var(--line); border-radius: 999px; color: var(--muted); line-height: 20px; }
  .read { display: grid; align-content: start; gap: 8px; min-width: 0; }
  .windows { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 10px 20px; margin: 0; padding: 0; list-style: none; }
  .windows li { display: grid; align-content: space-between; gap: 6px; min-width: 0; }
  .words { font-size: 14px; font-variant-numeric: tabular-nums; }
  .meter > span { background: var(--good); }
  .low .words { color: var(--warn); font-weight: 600; }
  .low .meter > span { background: var(--warn); }
  .stale .words, .expired .words { color: var(--muted); font-weight: 400; }
  .stale .meter > span, .expired .meter > span { background: var(--muted); }
  .without .reasons { border-top: 0; }
  .plan + .without { border-top: 1px solid var(--line-soft); }
  @media (max-width: 1100px) { .windows { grid-template-columns: repeat(auto-fill, minmax(min(100%, 220px), 1fr)); } }
  @media (max-width: 699px) { .plan { grid-template-columns: minmax(0, 1fr); } .who h3 { width: auto; } }
</style>
