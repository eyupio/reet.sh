<script lang="ts">
  // Says an agent outside reet, connected over MCP, runs this Factory work, and which one. Home, the Factory page and the
  // session lists all draw it, so it reads the same wherever the work shows up.
  // `compact` is for lists with no room for the sentence: the mark and the name, which is the part that matters.
  let { name, client = '', compact = false }: { name: string; client?: string; compact?: boolean } = $props()
  const who = $derived(name === 'Your agent' ? 'your agent' : name)
</script>

<span class="agent-control" title={`Run by ${who}, an agent connected to reet over MCP${client ? ` as ${client}` : ''}.`}>
  <svg viewBox="0 0 16 16" width="14" height="14" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
    <circle cx="3.5" cy="8" r="2.25" /><path d="M5.75 8h3.5" /><rect x="9.25" y="5.25" width="5.5" height="5.5" rx="1.25" />
  </svg>
  {#if compact}<span class="vh">Run by </span>{/if}<span class="who">{compact ? name : `Run by ${who}`}</span>
</span>

<style>
  .agent-control { display: inline-flex; align-items: center; gap: 5px; max-width: 100%; box-sizing: border-box; padding: 1px 8px 1px 6px; border: 1px solid var(--info); border-radius: 6px; background: color-mix(in srgb, var(--info) 12%, transparent); color: var(--info); font-size: 0.875rem; font-weight: 600; line-height: 1.4; vertical-align: middle; white-space: nowrap; }
  .agent-control svg { flex: none; }
  .who { min-width: 0; overflow: hidden; text-overflow: ellipsis; }
</style>
