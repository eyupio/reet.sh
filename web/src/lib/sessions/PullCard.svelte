<script lang="ts">
  import type { InsightPull } from '../sessionInsights'
  import { conflictFact, reviewsLine, reviewWord } from './pullFacts'
  import { splitChecks } from './pullVerdict'
  import InsightIcon from './InsightIcon.svelte'

  // `pull` is absent while GitHub is loading, not read, or has nothing for this branch; `placeholder` then says which, in the 76 px row the changes card also uses.
  // `stale` is the "Last known" marker for a read the machine can no longer vouch for; empty while the read is current.
  let { id, pull, placeholder, onfull, stale = '' }: { id: string; pull?: InsightPull; placeholder: string; onfull: () => void; stale?: string } = $props()
  const checks = $derived(pull?.checks ?? [])
  const split = $derived(splitChecks(checks))
  const total = $derived(checks.length)
  const reviews = $derived(pull ? reviewsLine(pull) : '')
  const review = $derived(pull ? reviewWord(pull) : undefined)
  const checksName = $derived(total ? `Checks: ${split.failed.length} failing, ${split.running.length} running, ${split.passed.length} passed` : 'Checks: none reported')
  const conflict = $derived(pull ? conflictFact(pull) : undefined)
</script>

<div class="pull-card" role="group" aria-labelledby={`${id}-pull`}>
  <h4 id={`${id}-pull`}>Pull request</h4>
  {#if pull && conflict}
    <div class="pull">
      <!-- The summary: what a person scans for, in rows of fixed height, so the folded card is one height whatever the pull request says. -->
      <div class="row ident"><span class="grow"><b>#{pull.number}</b> · {pull.state.toLowerCase()}{#if pull.draft} · draft{/if}</span>{#if stale}<span class="muted stale" title={stale}>{stale}</span>{/if}</div>
      <div class="row title" title={pull.title}>{pull.title}</div>
      <div class="summary-facts">
        <!-- Each count has its own shape as well as its colour; the words are its name and its title, and stay as chips in the fold. -->
        <span class="checks" role="img" aria-label={checksName} title={checksName}>
          {#if split.failed.length}<span class="count" data-tone="bad"><InsightIcon name="conflict" />{split.failed.length}</span>{/if}
          {#if split.running.length}<span class="count" data-tone="warn"><InsightIcon name="clock" />{split.running.length}</span>{/if}
          {#if split.passed.length}<span class="count" data-tone="good"><InsightIcon name="check" />{split.passed.length}</span>{/if}
          {#if !total}<span class="none">No checks reported</span>{/if}
        </span>
        {#if review}<span class="review" data-tone={review.tone} title={reviews}>{review.text}</span>{/if}
        {#if conflict.tone === 'bad'}<span class="conflicts" data-tone="bad" title={conflict.text}>Conflicts</span>{/if}
      </div>
      <div class="actions">
        <button type="button" class="btn full" onclick={() => onfull()}>Full detail</button>
      </div>
    </div>
  {:else}
    <div class="placeholder" role={placeholder.startsWith('Checking') ? 'status' : undefined}><p>{placeholder}</p></div>
  {/if}
</div>

<style>
  /* The card is a summary of rows with fixed heights: the number and state (and the Last known marker), the title, one row of
     the facts a person scans for (checks, review, conflicts) and the button that opens the GitHub view. What the pull request needs next is the
     Progress block's to say, and every other fact is in the GitHub view that "Full detail" opens, so neither is repeated here.
     Measured at 14px: the summary row needs 308 px inside with two-digit counts of all three kinds of check, "Changes requested"
     and "Conflicts", so under 340 px of card width it takes two lines and no word in it is cut. */
  .pull-card { min-width: 0; --btn: 32px; --summary: 24px; container-type: inline-size; }
  h4 { margin: 0 0 10px; font: 600 14px var(--sans); letter-spacing: 0.01em; color: var(--muted); }
  .placeholder { box-sizing: border-box; height: 76px; display: flex; align-items: center; padding: 0 12px; border: 1px solid var(--line); border-radius: 8px; background: var(--card); }
  .placeholder p { margin: 0; font-size: 14px; line-height: 20px; color: var(--muted); display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 2; line-clamp: 2; overflow: hidden; overflow-wrap: anywhere; }
  .pull { box-sizing: border-box; min-width: 0; padding: 10px; border: 1px solid var(--line); border-radius: 8px; background: var(--card); color: var(--ink); }
  .row { display: flex; align-items: center; gap: 8px; height: 20px; font-size: 14px; line-height: 20px; color: var(--ink-soft); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .row.ident { color: var(--muted); } .ident b { color: var(--ink); font-weight: 600; }
  .grow { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; }
  /* The number and state are the card's name and never shrink; the marker gives way, with its words in a title. */
  .ident .grow { flex: 1 0 auto; }
  .muted { flex: none; color: var(--muted); }
  .stale { flex: 0 1 auto; min-width: 0; overflow: hidden; text-overflow: ellipsis; font-weight: 600; }
  .title { display: block; margin-top: 2px; font-weight: 600; color: var(--ink); }
  .count :global(svg) { flex: none; }
  .summary-facts { margin-top: 6px; height: var(--summary); display: grid; grid-template-columns: auto minmax(0, auto) auto; grid-template-areas: 'checks review conflicts'; justify-content: start; align-items: center; column-gap: 10px; overflow: hidden; font-size: 14px; line-height: 20px; white-space: nowrap; }
  .checks { grid-area: checks; display: inline-flex; align-items: center; gap: 6px; }
  .count { display: inline-flex; align-items: center; gap: 2px; font-variant-numeric: tabular-nums; font-weight: 600; }
  .count :global(svg) { width: 14px; height: 14px; }
  .none { color: var(--muted); }
  .review { grid-area: review; min-width: 0; overflow: hidden; text-overflow: ellipsis; color: var(--muted); }
  .conflicts { grid-area: conflicts; font-weight: 500; }
  .actions { margin-top: 8px; display: flex; }
  .full { flex: 1; }
  .btn { box-sizing: border-box; min-width: 0; height: var(--btn); min-height: var(--btn); display: inline-flex; align-items: center; justify-content: center; padding: 0 8px; border: 1px solid var(--line); border-radius: 8px; background: var(--card); color: var(--ink); font: inherit; font-size: 14px; text-decoration: none; cursor: pointer; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .btn:hover { background: var(--tint); }
  [data-tone='bad'] { color: var(--bad); } [data-tone='warn'] { color: var(--warn); } [data-tone='good'] { color: var(--good); }
  @container (max-width: 339px) {
    /* The summary row takes two lines: the counts and the conflicts word on the first, the review word on the second. */
    .pull { --summary: 44px; }
    .summary-facts { grid-template-columns: auto minmax(0, 1fr); grid-template-areas: 'checks conflicts' 'review review'; row-gap: 4px; }
  }
  button:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
  @media (pointer: coarse) { .pull-card { --btn: 44px; } }
</style>
