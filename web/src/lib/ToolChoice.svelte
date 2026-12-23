<script lang="ts">
  // One choice of several inside a ToolMenu: every option in view, the chosen one ticked. The arrow keys move between them.
  let { label, options, value = $bindable() }: { label: string; options: readonly (readonly [string, string])[]; value: string } = $props()
  const name = $props.id()
</script>

<fieldset>
  <legend>{label}</legend>
  {#each options as [key, text] (key)}
    <label><input type="radio" {name} value={key} bind:group={value} /><span>{text}</span></label>
  {/each}
</fieldset>

<style>
  fieldset { display: grid; margin: 0; padding: 0; border: 0; min-width: 0; }
  legend { padding: 0 0 4px; color: var(--muted); font-size: 0.875rem; font-weight: 600; }
  label { display: flex; align-items: center; gap: 10px; min-height: 34px; padding: 0 8px; margin: 0 -8px; border-radius: 8px; font-size: 0.9375rem; cursor: pointer; }
  label:hover { background: var(--tint); }
  input { width: 16px; height: 16px; margin: 0; flex: none; }
  @media (pointer: coarse), (max-width: 650px) { label { min-height: 44px; } }
</style>
