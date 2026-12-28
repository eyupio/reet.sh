<script lang="ts">
  // The GitHub issues that wait on the Factory page: the open ones with the project's label. Nothing starts from here:
  // Start opens the outcome form filled in with the issue, and Not this one only puts it out of sight in reet.
  import type { FactoryIssue, FactoryIssues } from '../api'
  import { issueChanged, issueUrl } from './issues'
  let { view, busy, when, onstart, onhide, onopen }: { view: FactoryIssues; busy: boolean; when: (at: number) => string; onstart: (issue: FactoryIssue) => void; onhide: (issue: FactoryIssue, hidden: boolean) => void; /** Shows the work started from an issue. */ onopen: (outcomeId: string) => void } = $props()
  let showHidden = $state(false)
  const waiting = $derived(view.issues.filter(issue => !issue.hidden)), hidden = $derived(view.issues.filter(issue => issue.hidden))
</script>

{#snippet row(issue: FactoryIssue)}
  <li>
    <p class="title"><a href={issueUrl(view.repo, issue.number)} target="_blank" rel="noopener">#{issue.number} {issue.title || 'Untitled'}<span class="sr-only"> (opens GitHub in a new tab)</span></a></p>
    <p class="hint">{issue.author ? `${issue.author} · ` : ''}updated {when(issue.updatedAt * 1000)}</p>
    <div class="actions">
      {#if issue.hidden}<button class="btn quiet" type="button" disabled={busy} aria-label={`Bring back issue #${issue.number}`} onclick={() => onhide(issue, false)}>Bring back</button>
      {:else}
        <button class="btn" type="button" disabled={busy} aria-label={`Start issue #${issue.number}`} onclick={() => onstart(issue)}>Start</button>
        <button class="btn quiet" type="button" disabled={busy} aria-label={`Not this one: hide issue #${issue.number}`} onclick={() => onhide(issue, true)}>Not this one</button>
      {/if}
    </div>
  </li>
{/snippet}

<div class="issues">
  {#if view.problem}<p class="warning" role="status">! {view.problem}</p>{/if}
  {#if view.changed?.length}<ul aria-label="Started issues that changed">{#each view.changed as change (change.outcomeId)}<li>
    <p role="status">! Issue #{change.number} {issueChanged(change.what)}</p>
    <div class="actions"><button class="btn" type="button" aria-label={`Open the pipeline of issue #${change.number}`} onclick={() => onopen(change.outcomeId)}>Open its pipeline</button><a class="btn quiet" href={issueUrl(view.repo, change.number)} target="_blank" rel="noopener">Read the issue<span class="sr-only"> #{change.number} (opens GitHub in a new tab)</span></a></div>
  </li>{/each}</ul>{/if}
  {#if waiting.length}<ul>{#each waiting as issue (issue.number)}{@render row(issue)}{/each}</ul>
  {:else if view.readAt}<p class="hint">{hidden.length ? 'Every issue here is hidden.' : `No issue with the label ${view.label} is waiting to start.`}</p>{/if}
  {#if hidden.length}
    <button class="btn quiet more" type="button" aria-expanded={showHidden} onclick={() => (showHidden = !showHidden)}>{showHidden ? 'Close hidden issues' : `Show hidden (${hidden.length})`}</button>
    {#if showHidden}<ul>{#each hidden as issue (issue.number)}{@render row(issue)}{/each}</ul>{/if}
  {/if}
  <p class="hint">{view.repo ? `Open issues in ${view.repo} with the label ${view.label}. ` : ''}{view.more ? 'Only the most recently updated are listed. ' : ''}{view.readAt ? `Read ${when(view.readAt)}, and again every few minutes.` : view.problem ? '' : 'Not read yet.'} Nothing starts until you start it.</p>
</div>

<style>
  .issues,ul{display:grid;grid-template-columns:minmax(0,1fr);gap:10px}
  ul{list-style:none;margin:0;padding:0}
  li{display:grid;gap:4px;padding:12px 14px;border:1px solid var(--line);border-radius:12px;background:var(--card)}
  p{margin:0;overflow-wrap:anywhere}
  .sr-only{position:absolute;width:1px;height:1px;overflow:hidden;clip-path:inset(50%);white-space:nowrap}
  .title{font-weight:600}.title a{color:var(--ink)}.title a:focus-visible{outline:2px solid var(--accent);outline-offset:2px}
  .hint{color:var(--muted);font-size:14px}.warning{color:var(--bad)}
  .actions{display:flex;flex-wrap:wrap;gap:8px;margin-top:4px}.more{justify-self:start}
  @media(pointer:coarse){.btn{min-height:44px}.title a{display:inline-flex;align-items:center;min-height:44px}}
</style>
