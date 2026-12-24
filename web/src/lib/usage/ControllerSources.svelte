<script lang="ts">
  import { untrack } from 'svelte'
  import ClineUsagePage from '../ClineUsagePage.svelte'
  import OllamaCloudUsage from '../OllamaCloudUsage.svelte'
  import OpencodeUsage from '../OpencodeUsage.svelte'
  import Skeleton from '../Skeleton.svelte'
  import type { UsagePeriod, UsageRange } from '../usage'

  // What the controller reads for itself: the histories on its own disk, and its own Ollama Cloud account.
  let { period, range, dateFormat, cline, wanted, placed, onsignedout }: {
    period: UsagePeriod
    range: UsageRange
    dateFormat: string
    /** Opens with Cline's details, on every recorded day. */
    cline: boolean
    /** Read at once rather than when the section is near the screen. */
    wanted: boolean
    /** What stands above has been read, so the section is where it will stay. */
    placed: boolean
    onsignedout?: (e: unknown) => void
  } = $props()

  const open = $state({ cline: untrack(() => cline), opencode: false, ollama: false })
  let all = $state(untrack(() => cline))

  // Each read goes through files on the controller's disk, or asks a provider, so opening the page does not start them.
  let section = $state<HTMLElement>()
  let near = $state(untrack(() => wanted) || typeof IntersectionObserver !== 'function')
  $effect(() => {
    if (near || !placed || !section) return
    const watch = new IntersectionObserver(seen => { near ||= seen.some(entry => entry.isIntersecting) }, { rootMargin: '400px' })
    watch.observe(section)
    return () => watch.disconnect()
  })
</script>

<section data-usage-sources aria-labelledby="usage-sources" bind:this={section}>
  <div class="head"><h2 id="usage-sources" tabindex="-1">Read from the controller</h2></div>
  <p class="intro">Controller history may include work outside reet.</p>
  {#if near}
    <ul class="panel sources">
      <ClineUsagePage range={all ? undefined : range} {dateFormat} bind:open={open.cline} {onsignedout}>
        {#snippet choice()}
          <div class="periods" role="group" aria-label="Days of Cline’s history">
            <button type="button" class="period" aria-pressed={!all} onclick={() => (all = false)}>This period</button>
            <button type="button" class="period" aria-pressed={all} onclick={() => (all = true)}>All recorded days</button>
          </div>
        {/snippet}
      </ClineUsagePage>
      {#key `${range.from}:${range.to}:${range.tz}`}<OpencodeUsage {range} {dateFormat} bind:open={open.opencode} {onsignedout} />{/key}
      <OllamaCloudUsage {period} {dateFormat} bind:open={open.ollama} {onsignedout} />
    </ul>
  {:else}
    <Skeleton label="Reading from the controller…" shape="rows" count={3} />
  {/if}
</section>

<style>
  .sources { margin: 0; padding: 0; list-style: none; }
</style>
