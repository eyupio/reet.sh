<script lang="ts">
  import WorkspaceDialog from '../terminal/WorkspaceDialog.svelte'
  import { TEMPLATES } from '../skillDraft'
  import { chosenFiles } from './files'

  let { onstart, onfile, onclose }: { onstart: (body: string) => void; onfile: (file: File) => void; onclose: () => void } = $props()
  let picker = $state<HTMLInputElement>()
</script>

<WorkspaceDialog title="New skill" {onclose}>
  <div class="start">
    <p id="start-from">Start from</p>
    <div class="templates" role="group" aria-labelledby="start-from">
      {#each TEMPLATES as template (template.id)}
        <button type="button" onclick={() => onstart(template.body)}><strong>{template.name}</strong> <span>{template.about}</span></button>
      {/each}
    </div>
    <p class="file">You can also start from a file: <button type="button" onclick={() => picker?.click()}>upload a SKILL.md</button>.</p>
    <input class="vh" type="file" accept=".md" tabindex="-1" aria-hidden="true" bind:this={picker} onchange={event => { const [chosen] = chosenFiles(event); if (chosen) onfile(chosen.file) }} />
  </div>
</WorkspaceDialog>

<style>
  .start { display: grid; gap: 12px; }
  p { margin: 0; }
  .templates { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 220px), 1fr)); gap: 12px; }
  .templates button { display: grid; gap: 2px; padding: 12px 16px; border: 1px solid var(--line); border-radius: 12px; background: var(--card); color: var(--ink); text-align: left; cursor: pointer; }
  .templates button:hover { border-color: var(--accent); background: var(--accent-wash); }
  .templates span, .file { color: var(--muted); font-size: 0.875rem; }
  .file button { padding: 0; border: 0; background: none; color: inherit; font: inherit; text-decoration: underline; text-underline-offset: 3px; cursor: pointer; }
  .file button:hover { color: var(--ink); }
  @media (pointer: coarse) { .file button { min-height: 44px; } }
</style>
