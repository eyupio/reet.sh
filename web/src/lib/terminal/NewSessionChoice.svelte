<script lang="ts">
  import LaunchPage from '../LaunchPage.svelte'

  // What to start: an agent session, a plain terminal, or an outcome for Gaffer's Factory. Home's project rail and the
  // Sessions workspace both ask on this page. It starts nothing itself: the page does what the choice says.
  export type NewSessionKind = 'agent' | 'terminal' | 'factory'
  let { project = '', machine = '', factory = false, onchoose, onclose }: {
    /** The project the session starts in; without one the choice is for the machine. */
    project?: string
    machine?: string
    /** Whether this account has the Factory. */
    factory?: boolean
    onchoose: (kind: NewSessionKind) => void
    onclose: () => void
  } = $props()
</script>

<LaunchPage title={project ? `New session in ${project}` : 'New session'} onback={onclose}>
  <p class="copy">Choose what to start{#if project}{' '}in <strong>{project}</strong> on <strong>{machine || 'this machine'}</strong>{:else if machine}{' '}on <strong>{machine}</strong>{/if}.</p>
  <div class="choice">
    <button type="button" class="option" aria-label="Agent session" onclick={() => onchoose('agent')}><strong>Agent session</strong><span>Give an agent a brief and let it work in a folder.</span></button>
    <button type="button" class="option" aria-label="Terminal session" onclick={() => onchoose('terminal')}><strong>Terminal session</strong><span>A shell on the machine, with no agent.</span></button>
    {#if factory}<button type="button" class="option" aria-label="Factory outcome" onclick={() => onchoose('factory')}><strong>Factory outcome</strong><span>Give Gaffer a goal, approve the plan and follow the work in Factory.</span></button>{/if}
  </div>
</LaunchPage>

<style>
  .copy{margin:0 0 12px;color:var(--muted);line-height:1.5;overflow-wrap:anywhere}.copy strong{color:var(--ink)}
  .choice{display:grid;gap:14px;grid-template-columns:repeat(auto-fit,minmax(min(100%,260px),1fr))}.option{display:grid;gap:4px;min-height:44px;text-align:left;padding:24px;align-content:start;border:1px solid var(--line);border-radius:8px;background:var(--card);color:var(--ink);font:inherit;cursor:pointer}.option:hover,.option:focus-visible{border-color:var(--accent)}.option strong{font-size:1.125rem}.option span{font-size:0.875rem;color:var(--muted);line-height:1.5}
</style>
