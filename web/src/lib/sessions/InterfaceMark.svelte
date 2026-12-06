<script lang="ts">
  import { interfaceWord } from '../sessionStatus'
  import type { TerminalSession } from '../terminal/api'

  // The one mark every session list draws beside a session's name: Chat, or Terminal (the agent's own). A plain shell has none.
  let { session }: { session: Pick<TerminalSession, 'tool' | 'structured'> } = $props()
  const word = $derived(interfaceWord(session))
</script>

{#if word}<span class="iface" data-interface={word.toLowerCase()} title={word === 'Chat' ? 'This session is a chat' : 'This session is the agent’s own terminal'}>{word}</span>{/if}

<style>
  .iface { flex: none; padding: 0 6px; border: 1px solid var(--line-strong); border-radius: 6px; font: 400 14px/17px var(--sans); color: var(--muted); white-space: nowrap; vertical-align: 1px; }
</style>
