<script lang="ts">
  // A Cline model the billing source in force does not offer, with that source's own id for it one click away. Account, Start
  // an agent, the launch bar, the backlog composer and Add project say it with this one line.
  import { sourceLabel } from './clineSource'
  import { clineMismatch, type MachineModels } from './models'

  let { list, source, model, disabled = false, onuse }: {
    list: Pick<MachineModels, 'models' | 'more'> | null | undefined
    source: string
    model: string
    disabled?: boolean
    onuse: (model: string) => void
  } = $props()
  const found = $derived(clineMismatch(list, source, model))
</script>

{#if found}
  <p class="mismatch" role="status">{sourceLabel(source)} does not offer {model}.
    {#if found.same}<button type="button" {disabled} onclick={() => onuse(found.same)}>Use {found.same}</button>{:else}Choose another model or source.{/if}</p>
{/if}

<style>
  .mismatch { margin: 0; color: var(--warn); font-size: .875rem; line-height: 1.5; overflow-wrap: anywhere; }
  button { padding: 0; border: 0; background: none; color: var(--accent-text); font: inherit; text-align: left; text-decoration: underline; cursor: pointer; }
  button:disabled { opacity: .55; cursor: default; }
  @media (pointer: coarse) { button { min-height: 44px; } }
</style>
