<script lang="ts">
  import { copyText } from '../clipboard'

  const steps = [
    { name: 'APT downloads', effect: 'Packages stay installed. Future installs may download them again.', check: 'sudo du -sh /var/cache/apt/archives', run: 'sudo apt-get clean' },
    { name: 'Archived journals', effect: 'Delete archived logs older than seven days.', check: 'journalctl --disk-usage', run: 'sudo journalctl --vacuum-time=7d' },
    { name: 'Clear Go build cache', effect: 'The next build recompiles dependencies.', check: 'go env GOCACHE', run: 'go clean -cache' },
    { name: 'Clear Go module cache', effect: 'Future builds may need network access to fetch modules again.', check: 'go env GOMODCACHE', run: 'go clean -modcache' },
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
      <span><strong>{step.name}</strong>{step.effect}</span>
    </label>
  {/each}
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
  strong { display: block; color: var(--ink); }
  pre { white-space: pre-wrap; overflow-wrap: anywhere; padding: 10px; background: var(--line-soft); border-radius: 6px; }
  button { min-height: 44px; margin-bottom: 6px; }
</style>
