<script lang="ts">
  // The agent's own approval mode for a chat that offers one (Codex: read-only, workspace-write and agent). The wording says what each mode
  // means for the person, because "agent" never asks and a refused request is silent. The mode is shown only as the machine last
  // confirmed it; after a switch the machine did not confirm, no mode is shown as active and the person is told to choose one.
  import { codexModesPredate2x, yoloModeMeaning } from '../launch/yoloWording'
  import { TerminalError } from './api'
  let { tool, modes, current, disabled = false, yolo = false, onchoose }: {
    tool: string
    modes: string[]
    /** The mode the machine last confirmed, or '' when it is not known. */
    current: string
    disabled?: boolean
    /** YOLO answers the requests Codex asks for in the two modes that ask the person, so they cannot promise that the person is asked. In the agent mode it answers none. */
    yolo?: boolean
    onchoose: (mode: string) => Promise<void>
  } = $props()

  const LABELS: Record<string, { label: string; meaning: (tool: string) => string }> = {
    'read-only': { label: 'Read only: asks before every change', meaning: t => `${t} can read this folder and asks before it changes a file or uses the network.` },
    'workspace-write': { label: 'Ask before leaving the folder', meaning: t => `${t} changes files in this folder on its own, and asks before it writes outside the folder or uses the network.` },
    agent: { label: 'Let Codex decide', meaning: t => `${t} decides for itself what needs your approval. You may not be asked.` },
    act: { label: 'Make changes', meaning: t => `${t} explores and changes the project, and asks before each command or edit.` },
    plan: { label: 'Plan only', meaning: t => `${t} explores and plans without changing files.` }
  }
  // A machine that lists no workspace-write may run the 1.x adapter, where read-only edits the workspace without asking: it is worded only as
  // asking before Codex leaves its sandbox, which holds for both adapters.
  const legacy = $derived(codexModesPredate2x(modes))
  const LEGACY_READ_ONLY = { label: 'Ask before leaving the sandbox', meaning: (t: string) => `${t} runs commands inside its sandbox and asks before one leaves it.` }
  const wording = (mode: string) => mode === 'read-only' && legacy ? LEGACY_READ_ONLY : LABELS[mode]
  const labelOf = (mode: string) => wording(mode)?.label ?? mode
  const meaning = $derived((yolo && yoloModeMeaning(current, tool, legacy)) || (current ? wording(current)?.meaning(tool) ?? `${tool} is in ${current} mode.` : `${tool}’s mode isn’t confirmed. Choose one before you send anything else.`))
  let busy = $state(''), problem = $state('')
  const groupId = $props.id()

  async function choose(mode: string) {
    if (busy || disabled || mode === current) return
    busy = mode; problem = ''
    try { await onchoose(mode) }
    catch (e) { problem = e instanceof TerminalError ? e.message : 'The mode could not be changed. Try again.' }
    finally { busy = '' }
  }
</script>

<div class="mode-control" role="radiogroup" aria-labelledby={`${groupId}-label`} aria-describedby={`${groupId}-meaning`}>
  <span class="label" id={`${groupId}-label`}>Approvals</span>
  <div class="options">
    {#each modes as mode (mode)}
      <button type="button" role="radio" aria-checked={current === mode} class="option" class:on={current === mode} disabled={disabled || !!busy} onclick={() => void choose(mode)}>{busy === mode ? 'Changing…' : labelOf(mode)}</button>
    {/each}
  </div>
  <p class="meaning" id={`${groupId}-meaning`} role="status">{meaning}</p>
  {#if problem}<p class="problem" role="alert">{problem}</p>{/if}
</div>

<style>
  .mode-control { display: grid; gap: 4px; min-width: 0; }
  .label { font: 600 14px var(--sans); letter-spacing: .09em; text-transform: uppercase; color: var(--faint); }
  .options { display: flex; flex-wrap: wrap; gap: 6px; }
  .option { min-height: 32px; padding: 0 10px; border: 1px solid var(--line); border-radius: 7px; background: transparent; color: var(--ink); font: 500 14px/1 var(--sans); cursor: pointer; }
  .option.on { border-color: var(--accent); background: color-mix(in srgb, var(--accent) 14%, transparent); }
  .option:disabled { opacity: .55; cursor: default; }
  .meaning { margin: 0; font-size: 14px; color: var(--muted); overflow-wrap: anywhere; }
  .problem { margin: 0; font-size: 14px; color: var(--bad); overflow-wrap: anywhere; }
  @media (pointer: coarse) { .option { min-height: 44px; } }
</style>
