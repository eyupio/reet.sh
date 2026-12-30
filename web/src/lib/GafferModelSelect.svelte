<script lang="ts">
  // A model for one agent, chosen from what the machine actually offers: the person's favourites, the machine's own
  // list and reet's suggestions, with "Other…" for a name none of them has. An empty value is the agent's default.
  import { modelOptions, modelStatus, type MachineModels, type ModelFavourite } from './models'
  import { modelSuggestions, toolName, validateModel } from './agentLaunch'
  import { sourceLabel } from './clineSource'
  import { listOf, type ModelsRead } from './factory/launchReadiness'

  // `everywhere` says the list is every machine on the account merged (Gaffer settings), not one machine's; `note`
  // replaces the line under a model no list has, and null says nothing there (the list is still being read).
  // `machine` is 'reading' while the list is read and null when there is none. `source` is the Cline billing source in force.
  let { tool, value = $bindable(''), machine = null, favourites = [], host = '', everywhere = false, note = '', source = '', label, disabled = false, onchange }: {
    tool: string; value?: string; machine?: ModelsRead; favourites?: ModelFavourite[]; host?: string
    everywhere?: boolean; note?: string | null; source?: string; label: string; disabled?: boolean; onchange?: (value: string) => void
  } = $props()
  const OTHER = '\u0000other'
  const READING = '\u0000reading'
  const noteId = $props.id()
  let other = $state(false)
  const reading = $derived(machine === 'reading')
  const list = $derived<MachineModels | null>(listOf(machine))
  const options = $derived(tool ? modelOptions({ tool, current: '', machine: list, favourites, recent: [], suggestions: modelSuggestions(tool), selectedModel: other ? '' : value, host, everywhere, source, sourceName: sourceLabel(source) }) : [])
  const groups = $derived([...new Set(options.filter(option => option.value).map(option => option.group))])
  const listed = $derived(options.some(option => option.value === value))
  // Why the list is short, when there is no list to choose from.
  const short = $derived.by(() => {
    if (!tool || reading || list?.models?.length) return ''
    if (!list) return everywhere ? `${toolName(tool)}’s models have not been read from your machines.` : `reet could not read ${toolName(tool)}’s models${host ? ` from ${host}` : ''}.`
    if (list.state === 'listed') return `${everywhere ? 'Your machines list' : `${host || 'This machine'} lists`} no models for ${toolName(tool)}.`
    return modelStatus(list, everywhere ? '' : host).sentence
  })
  // A name the machine did not list cannot be checked here: the agent confirms it at launch and refuses one it does not offer.
  const unchecked = $derived(!!value.trim() && !(list?.models ?? []).some(entry => entry.id === value.trim()))
  const stops = 'If the agent does not offer this model, the stage stops when it starts.'
  const line = $derived(!unchecked || reading || note === null ? short
    : note || (short ? `${short} ${stops}` : everywhere ? 'None of your machines lists this model. If the agent does not offer it, the stage stops when it starts.' : `Not checked against this machine. ${stops}`))
  const invalid = $derived(other ? validateModel(value) : null)
  // A value no list, favourite or suggestion has is the row's own, kept under "Current": Other… keeps it in the box to be
  // corrected rather than retyped. A listed value is a choice of the list, and Other… starts from an empty box.
  const ownValue = $derived(options.find(option => option.value === value)?.group === 'Current')
  // What this select last set, trimmed as its callers may: a value from anywhere else (another stage, the crew put back) closes Other….
  let mine = ''
  const set = (next: string) => { mine = next.trim(); value = next; onchange?.(next) }
  function pick(event: Event) {
    const chosen = (event.currentTarget as HTMLSelectElement).value
    if (chosen === OTHER) { const keep = ownValue; other = true; if (keep) mine = value.trim(); else set('') } else { other = false; set(chosen) }
  }
  // Another agent's model name means nothing to this one.
  let before = ''
  $effect(() => {
    if (tool !== before) { if (before) other = false; before = tool }
    if (value.trim() !== mine) { other = false; mine = value.trim() }
  })
</script>

<span class="model">
  <select aria-label={label} aria-describedby={line ? noteId : undefined} {disabled} value={other ? OTHER : listed ? value : ''} onchange={pick}>
    <option value="">Agent’s default model</option>
    {#each groups as group (group)}<optgroup label={group}>
      {#each options.filter(option => option.value && option.group === group) as option (option.value)}<option value={option.value}>{option.label}{option.detail ? ` (${option.detail})` : ''}</option>{/each}
    </optgroup>{/each}
    {#if reading}<option value={READING} disabled>Reading {toolName(tool)}’s models…</option>{/if}
    <option value={OTHER}>Other…</option>
  </select>
  {#if line}<span class="unchecked" id={noteId}>{line}</span>{/if}
  {#if other}<input aria-label={`${label} name`} {value} maxlength="100" placeholder="Model name" spellcheck="false" autocomplete="off" {disabled} aria-invalid={invalid ? 'true' : undefined} aria-describedby={invalid ? `${noteId}-invalid` : undefined} oninput={event => set((event.currentTarget as HTMLInputElement).value)}/>
    {#if invalid}<span class="unchecked invalid" id={`${noteId}-invalid`} role="alert">{invalid}</span>{/if}{/if}
</span>

<style>
  .model{display:grid;gap:6px;min-width:0}.unchecked{font-size:.875rem;font-weight:400;color:var(--muted)}.unchecked.invalid{color:var(--bad)}
  select,input{font:inherit;font-weight:400;color:var(--ink);background:var(--bg);border:1px solid var(--line);border-radius:8px;padding:10px 12px;min-width:0;width:100%;max-width:100%;min-height:44px;box-sizing:border-box}
  select:focus-visible,input:focus-visible{outline:2px solid var(--focus);outline-offset:2px}
</style>
