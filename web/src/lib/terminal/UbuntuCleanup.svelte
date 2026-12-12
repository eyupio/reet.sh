<script lang="ts">
  import { copyText } from '../clipboard'

  import type { DiskCleanupResult } from './api'
  import { bytes } from './health'

  let { caches = [] }: { caches?: DiskCleanupResult['goCaches'] } = $props()

  function estimate(kind: string) {
    const cache = caches.find(item => item.kind === kind)
    if (cache?.state === 'missing' || cache?.state === 'disabled') return 'No connector cache'
    if (cache?.bytes == null) return 'Size unknown'
    if (cache.state === 'partial') return `At least ${bytes(cache.bytes)} measured`
    return cache.state === 'measured' ? `About ${bytes(cache.bytes)} potentially reclaimable` : 'Size unknown'
  }

  const steps = [
    { hint: 'Check archive size locally', name: 'APT downloads', effect: 'Packages stay installed. Future installs may download them again.', check: 'sudo du -sh /var/cache/apt/archives', run: 'sudo apt-get clean' },
    { hint: 'Check older archives locally', name: 'Archived journals', effect: 'Delete archived logs older than seven days.', check: 'sudo find /var/log/journal /run/log/journal -type f -name "*@*.journal" -mmin +10080 -print0 | du --files0-from=- -ch | tail -n 1', run: 'sudo journalctl --vacuum-time=7d' },
    { kind: 'build', name: 'Clear Go build cache', effect: 'The next build recompiles dependencies.', check: 'du -sh -- "$(go env GOCACHE)"', run: 'go clean -cache' },
    { kind: 'modules', name: 'Clear Go module cache', effect: 'Future builds may need network access to fetch modules again.', check: 'du -sh -- "$(go env GOMODCACHE)"', run: 'go clean -modcache' },
  ]
  let chosen = $state<string[]>([])
  let status = $state('')
  const selected = $derived(steps.filter(step => chosen.includes(step.name)))
  const inspect = $derived(['df -h "$HOME" /var', 'df -i "$HOME" /var', ...selected.map(step => step.check)].join('\n'))
  const commands = $derived(selected.map(step => step.run).join(' &&\n'))
</script>

<details>
  <summary>Plan an Ubuntu cleanup</summary>
  <p>Choose what to clear in your own terminal. Reet runs nothing here. Check the machine, filesystem and cache paths before continuing.</p>
  {#each steps as step}
    <label>
      <input type="checkbox" bind:group={chosen} value={step.name} onchange={() => status = ''} />
      <span><strong>{step.name}</strong>{step.effect}
        <span class="estimate">{step.kind ? estimate(step.kind) : step.hint}</span>
      </span>
    </label>
  {/each}
  <p>Go estimates use the connector account. Local checks measure files on your machine. Actual savings depend on paths, shared blocks and journal retention.</p>
  <strong>1. Check space and inodes</strong>
  <pre>{inspect}</pre>
  {#if commands}
    <strong>2. Review before running</strong>
    <pre>{commands}</pre>
    <p>These commands delete files without further confirmation. Repeat the space check afterwards.</p>
  {/if}
  <button class="btn" onclick={async () => status = await copyText(inspect) ? 'Checks copied.' : 'Select the checks above to copy them.'}>Copy checks</button>
  {#if commands}
    <button class="btn" onclick={async () => status = await copyText(commands) ? 'Cleanup commands copied.' : 'Select the commands above to copy them.'}>Copy cleanup commands</button>
  {/if}
  <p role="status">{status}</p>
</details>

<style>
  details { border-top: 1px solid var(--line); }
  summary, label { cursor: pointer; min-height: 44px; padding: 12px 0; }
  summary { font-weight: 600; }
  label { display: flex; gap: 12px; align-items: start; border-top: 1px solid var(--line-soft); }
  input { margin-top: 4px; width: 18px; height: 18px; flex: none; accent-color: var(--accent); }
  span, p { color: var(--muted); }
  .estimate { display: block; margin-top: 4px; font-variant-numeric: tabular-nums; color: var(--ink); }
  strong { display: block; color: var(--ink); }
  pre { white-space: pre-wrap; overflow-wrap: anywhere; padding: 10px; background: var(--line-soft); border-radius: 6px; }
  button { min-height: 44px; margin-bottom: 6px; }
</style>
