<script lang="ts">
  import { gafferTooltip } from '../gafferTooltip'
  import { modelLabel } from '../models'
  import { onMount, tick } from 'svelte'
  import { shell } from '../dialogShell'
  import { yoloSandboxOffNotice } from '../launch/yoloWording'
  import { heldLine } from '../sessionStatus'

  // Switch a running agent session between Gaffer and the agent's TUI: what happens on the machine, what is not
  // kept, and (to Gaffer, when the machine answers that the folder has plugins) the folder-trust confirmation.
  let {
    to,
    agentTui,
    machine,
    trust,
    sandboxOff = false,
    model = '',
    factory = false,
    held = false,
    onconfirm,
    oncancel,
  }: {
    to: 'terminal' | 'chat'
    /** The agent's own TUI, as the header names it ("Claude Code TUI"). */
    agentTui: string
    machine: string
    /** Set when the machine refused for want of trust: its sentence naming the plugin files. */
    trust?: { detail: string }
    /** The chat is a Codex chat on YOLO: its terminal runs without Codex's sandbox, so going there needs an explicit yes. */
    sandboxOff?: boolean
    /** The row's model, when it has one. */
    model?: string
    /** The session is a Factory worker: the Factory follows it, and a switch stops that. */
    factory?: boolean
    /** The chat's turn ended with work it started still running: how many tasks, or true when only that there is some. */
    held?: number | boolean
    onconfirm: (trust: boolean) => void
    oncancel: () => void
  } = $props()

  let dialog = $state<HTMLDialogElement>()
  let keep = $state<HTMLButtonElement>(), trustBox = $state<HTMLInputElement>()
  let trusted = $state(false), fullAccess = $state(false)
  const needsFullAccess = $derived(sandboxOff && to === 'terminal')
  const blocked = $derived((!!trust && !trusted) || (needsFullAccess && !fullAccess))
  const titleId = $props.id()
  const target = $derived(to === 'chat' ? 'Gaffer' : agentTui)
  const from = $derived(to === 'chat' ? agentTui : 'Gaffer')

  onMount(() => {
    dialog?.showModal()
    keep?.focus()
    return () => dialog?.close()
  })
  // The trust question arrives after the first answer: focus goes to it, so it is the next thing read.
  $effect(() => { if (trust) { trusted = false; void tick().then(() => trustBox?.focus()) } })
  function cancel() { dialog?.close(); oncancel() }
  function confirm() { if (blocked) return; dialog?.close(); onconfirm(!!trust && trusted) }
</script>

<dialog bind:this={dialog} role="alertdialog" use:shell={{ sheet: 'bottom' }} aria-labelledby={titleId} aria-describedby={`${titleId}-body`}
  oncancel={(event) => { event.preventDefault(); cancel() }}>
  <div class="box" data-shell-card>
    <h2 id={titleId}>Switch to {to === 'chat' ? target : `the ${target}`}?</h2>
    <p id={`${titleId}-body`}>reet stops {to === 'chat' ? `the ${from}` : from} and starts {to === 'chat' ? target : `the ${target}`} on {machine}, on the same conversation in the same folder.</p>
    <ul class="terms">
      {#if held}<li class="held">{heldLine(held)}</li>{/if}
      <li>One process is stopped and another started: anything the agent was doing in {to === 'chat' ? `the ${from}` : from} is stopped with it.</li>
      {#if to === 'chat'}
        <li>Terminal scrollback is not kept. Gaffer rebuilds the conversation from the agent's history.</li>
        {#if model}<li>Gaffer opens on {modelLabel(model)}, the model this chat last used in Gaffer. A model chosen in the {agentTui} is not kept.</li>{/if}
      {:else}
        <li>Terminal scrollback is not kept: the {agentTui} starts on a fresh screen with the conversation loaded.</li>
        <li>You can switch back to Gaffer from this session's header.</li>
      {/if}
      {#if factory}<li>The Factory is following this session. Switching stops that until you resume the pipeline.</li>{/if}
      <li>It can take a few minutes. The session's header says when it is done.</li>
    </ul>
    {#if trust}
      <div class="trust" role="group" aria-labelledby={`${titleId}-trust`}>
        <p class="warn" id={`${titleId}-trust`}><span class="mark" aria-hidden="true">!</span>This folder has agent plugins. They run when Gaffer opens the session.</p>
        <p class="detail">{trust.detail}</p>
        <label><input type="checkbox" bind:this={trustBox} bind:checked={trusted} />I trust this folder. Plugins in it may run.</label>
      </div>
    {/if}
    {#if needsFullAccess}
      <div class="trust" role="group" aria-labelledby={`${titleId}-sandbox`}>
        <p class="warn" id={`${titleId}-sandbox`}><span class="mark" aria-hidden="true">!</span>{yoloSandboxOffNotice(machine)}</p>
        <label><input type="checkbox" bind:checked={fullAccess} />I understand Codex will run without its sandbox.</label>
      </div>
    {/if}
    <div class="actions" data-shell-foot>
      <button type="button" class="btn quiet" bind:this={keep} onclick={cancel}>Cancel</button>
      <button use:gafferTooltip={to === 'chat'} type="button" class="btn primary" disabled={blocked} onclick={confirm}>Switch to {to === 'chat' ? target : `the ${target}`}</button>
    </div>
  </div>
</dialog>

<style>
  dialog { max-width: min(520px, calc(100vw - 32px)); max-height: calc(100dvh - 32px); overflow-y: auto; overflow-x: hidden; padding: 0; border: 0; background: transparent; color: var(--ink); }
  dialog::backdrop { background: color-mix(in srgb, var(--ink) 45%, transparent); backdrop-filter: blur(2px); }
  .box { padding: 28px; background: var(--card); border: 1px solid var(--line); border-radius: var(--radius); box-shadow: var(--shadow-dock); overflow-wrap: anywhere; }
  h2 { margin: 0; font: 600 1.5rem/1.15 var(--serif); letter-spacing: -0.02em; text-wrap: balance; }
  p { margin: 10px 0 0; color: var(--muted); }
  .terms { margin: 16px 0 0; padding: 12px 0 0 20px; border-top: 1px solid var(--line); display: grid; gap: 8px; color: var(--muted); font-size: 0.875rem; list-style: disc; }
  .terms .held { color: var(--ink); font-weight: 500; }
  .trust { margin-top: 16px; padding: 12px 14px; border: 1px solid var(--warn); border-radius: 10px; background: color-mix(in srgb, var(--warn) 8%, transparent); }
  .trust .warn { margin: 0; display: flex; gap: 8px; align-items: flex-start; color: var(--ink); font-weight: 500; }
  .trust .mark { flex: none; width: 20px; height: 20px; display: grid; place-items: center; border: 1px solid var(--warn); border-radius: 50%; color: var(--warn); font-size: 0.875rem; font-weight: 700; }
  .trust .detail { margin: 6px 0 0 28px; font-size: 0.875rem; }
  .trust label { display: flex; align-items: flex-start; gap: 9px; margin: 12px 0 0; font-size: 0.875rem; line-height: 1.4; color: var(--ink); cursor: pointer; }
  .trust input { flex: none; width: 16px; height: 16px; min-height: 0; margin: 2px 0 0; padding: 0; accent-color: var(--accent); }
  .actions { display: flex; justify-content: flex-end; gap: 8px; margin-top: 22px; flex-wrap: wrap; }
  @media (pointer: coarse) { .trust label { min-height: 44px; align-items: center; } .trust input { margin-top: 0; width: 20px; height: 20px; } }
  @media (max-width: 560px) {
    .box { padding: 20px; border-radius: 14px; }
    .actions { flex-direction: column; }
    .actions button { width: 100%; }
  }
  @media (prefers-reduced-motion: no-preference) {
    .box { animation: rise 200ms var(--ease-out) both; }
    @keyframes rise { from { opacity: 0; transform: scale(0.97); } to { opacity: 1; transform: scale(1); } }
  }
</style>
