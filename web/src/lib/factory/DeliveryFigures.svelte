<script lang="ts">
  // What one finished pipeline took. It is read when its section is opened, and again when the pipeline changes.
  import { untrack } from 'svelte'
  import { listOutcomeDeliveries, type DeliveryFigures } from '../api'
  import { reportedCost, sentBackText, tookText, waitedText } from './deliveryFigures'

  let { outcome, pipeline, updatedAt }: { outcome: string; pipeline: string; updatedAt: number } = $props()
  let figures = $state<DeliveryFigures>()
  let said = $state('Reading what it took…')
  // The page hands over new objects every few seconds: only a pipeline that is another one, or has changed, is read again.
  const asked = $derived(JSON.stringify([outcome, pipeline, updatedAt]))
  $effect(() => {
    const [id, key] = JSON.parse(asked) as [string, string], stop = new AbortController()
    const shown = untrack(() => figures)
    if (shown?.outcome !== id || shown.pipeline !== key) { figures = undefined; said = 'Reading what it took…' }
    listOutcomeDeliveries(id, stop.signal).then(all => {
      figures = all.find(entry => entry.pipeline === key)
      if (!figures) said = 'The activity log does not hold what this pipeline took.'
    }, () => { if (!stop.signal.aborted) { figures = undefined; said = 'What it took could not be read.' } })
    return () => stop.abort()
  })
</script>

{#if figures}<dl class="facts" aria-label="What it took">
    <div><dt>Time to finish</dt><dd>{tookText(figures)}</dd></div>
    <div><dt>Waiting for you</dt><dd>{waitedText(figures)}</dd></div>
    <div><dt>Sent back</dt><dd>{sentBackText(figures)}</dd></div>
    <div><dt>Reported cost</dt><dd>{reportedCost(figures)}</dd></div>
  </dl>
{:else}<p class="hint" role="status">{said}</p>{/if}

<style>
  .facts{display:flex;flex-wrap:wrap;gap:8px 24px;margin:0}.facts div{display:grid;gap:0;min-width:0}
  .facts dt{font-size:0.875rem;color:var(--muted)}.facts dd{margin:0;font-variant-numeric:tabular-nums;overflow-wrap:anywhere}
  .hint{margin:0;color:var(--muted)}
</style>
