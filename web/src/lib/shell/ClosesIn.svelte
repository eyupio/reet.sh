<script lang="ts">
  import { closesWords } from '../home'

  // When a waiting approval or question closes: the machine then stops the agent, so the person sees it running out.
  let { closesAt }: { closesAt?: number } = $props()
  // shortcut: this browser's clock against the server's time, so a wrong clock shows wrong minutes; send the time left if that is ever seen.
  let now = $state(Date.now())
  $effect(() => {
    if (!closesAt) return
    now = Date.now()
    const timer = setInterval(() => { now = Date.now() }, 1000)
    return () => clearInterval(timer)
  })
</script>

{#if closesAt}<span class="closes" class:soon={closesAt - now < 60_000}>{closesWords(closesAt, now)}</span>{/if}

<style>
  .closes { display: block; font: 14px/1.5 var(--sans); color: var(--muted); }
  .soon { color: var(--bad); font-weight: 600; }
</style>
