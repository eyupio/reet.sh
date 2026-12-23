<script lang="ts">
  import CopyButton from './CopyButton.svelte'

  // What listInstall returns for a list: the commands that install it from its address.
  // `folded` keeps them under the summary until it is opened.
  let { install, folded = false }: { install: { pick: string; every: string; summary: string }; folded?: boolean } = $props()
</script>

{#snippet commands()}
  <p class="what">Choose the skills and agents</p>
  <div class="command"><code>{install.pick}</code><CopyButton text={install.pick} compact ariaLabel="Copy the command for choosing skills" /></div>
  <p class="what">Every skill</p>
  <div class="command"><code>{install.every}</code><CopyButton text={install.every} compact ariaLabel="Copy the command for every skill" /></div>
{/snippet}

<section class="install" class:folded aria-label="Install this list">
  {#if folded}
    <details><summary>{install.summary}</summary><div class="inside">{@render commands()}</div></details>
  {:else}
    <p class="summary">{install.summary}</p>
    {@render commands()}
  {/if}
</section>

<style>
  .install { display: grid; gap: 8px; margin-top: 18px; padding: 14px; border: 1px solid var(--line); border-radius: 12px; background: var(--card); }
  .summary { margin: 0; font-weight: 600; }
  .install.folded { margin: 0 0 12px; padding: 0 16px; font-size: 0.875rem; }
  summary { min-height: 44px; padding: 11px 0; box-sizing: border-box; cursor: pointer; }
  .inside { display: grid; gap: 8px; padding-bottom: 14px; }
  .what { margin: 4px 0 0; color: var(--muted); font-size: 0.875rem; }
  .command { display: flex; align-items: flex-start; gap: 8px; min-width: 0; max-width: 760px; padding: 10px 12px; border: 1px solid var(--line); border-radius: 8px; background: var(--bg-sunk); }
  .command code { flex: 1; min-width: 0; font-size: 0.875rem; line-height: 1.5; white-space: pre-wrap; overflow-wrap: anywhere; }
  @media (max-width: 560px) {
    .command { flex-direction: column; align-items: stretch; }
    .command :global(.copy) { align-self: flex-start; }
  }
</style>
