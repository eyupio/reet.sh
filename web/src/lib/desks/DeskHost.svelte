<script lang="ts">
  let { name }: { name: string } = $props()
</script>

<span class="machine" title={`Machine: ${name}`}>
  <svg viewBox="0 0 16 16" aria-hidden="true"><rect x="2" y="2.5" width="12" height="9" rx="1.5"/><path d="M5.5 14h5M8 11.5V14"/></svg>
  <span>{name}</span>
</span>

<style>
  .machine { display: inline-flex; align-items: center; gap: 5px; min-width: 0; max-width: 52%; padding: 2px 6px; border: 1px solid var(--line-strong); border-radius: 5px; background: var(--card); color: var(--ink); font-size: 14px; font-weight: 650; line-height: 1.2; white-space: nowrap; }
  svg { flex: none; width: 14px; height: 14px; fill: none; stroke: currentColor; stroke-width: 1.25; stroke-linecap: round; }
  .machine > span { min-width: 0; overflow: hidden; text-overflow: ellipsis; }
</style>
