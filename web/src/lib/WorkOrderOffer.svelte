<script lang="ts">
  // A work order pasted where a prompt goes: offered to Factory's review instead, word for word. Nothing is read until
  // the person asks for that there.
  let { id, kept = false, onreview }: { id?: string; /** From a saved backlog item, which stays without any edits made here. */ kept?: boolean; onreview: () => void } = $props()
</script>

<p {id} role="status"><span aria-hidden="true">!</span> This is a work order from another agent. Factory reads it as pasted and opens its plan for you to review.{kept ? ' The saved item stays in your backlog as it was.' : ''} <button type="button" onclick={onreview}>Review the work order</button></p>

<style>
  p { margin: 0; font-size: 14px; line-height: 1.6; color: var(--muted); }
  button { padding: 4px 0; min-height: 32px; font: inherit; color: var(--accent-text); background: none; border: 0; text-decoration: underline; cursor: pointer; text-align: left; }
  button:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
  @media (pointer: coarse) { button { min-height: 44px; } }
</style>
