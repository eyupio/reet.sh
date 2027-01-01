<script module lang="ts">
  export type VariableInput = { value: string; routes: string[]; real: boolean }
  /** Why a save was refused. `again`: the same can be tried again, so the value stays in its field. */
  export type Refused = { sentence: string; field?: string; again: boolean }
</script>

<script lang="ts">
  import { onMount, tick } from 'svelte'
  import { shell } from '../dialogShell'
  import Sentence from '../Sentence.svelte'
  import { HIDDEN_FROM, MOST_SITES, nameProblem, pasteProblem, replacesLine, shortValue, sitesOf } from '../projectVariables'
  import type { ProjectVariables } from '../terminal/api'

  // One variable's value, typed once. The value is only ever in its field, never in this component's state: it is read from
  // there as it is sent, and the field is emptied when it is saved, when it cannot be tried again, and when this closes. The
  // fields are not part of the project's own form around them (form=""), so neither Enter nor Save changes sends them.
  let { variable, machine, refused, live, onsave, ondone, oncancel }: {
    /** `name` is '' for a new one. Its sites are where the last value may go; they change only with a new value. */
    variable: { name: string; routes: string[]; real: boolean }
    machine: string
    refused: ProjectVariables['refused']
    /** The names in use. */
    live: string[]
    onsave: (name: string, input: VariableInput) => Promise<Refused | null>
    ondone: (name: string) => void
    oncancel: () => void
  } = $props()

  const id = $props.id()
  let dialog = $state<HTMLDialogElement>(), nameField = $state<HTMLInputElement>(), valueField = $state<HTMLInputElement>(), sitesField = $state<HTMLTextAreaElement>()
  // svelte-ignore state_referenced_locally
  const existing = variable.name
  // Shown in capitals by its style: a field that is rewritten while it is typed in doubles letters under some keyboards.
  let typedName = $state(existing)
  const name = $derived(typedName.trim().toUpperCase())
  // svelte-ignore state_referenced_locally
  let sites = $state(variable.routes.join('\n')), real = $state(variable.real)
  let busy = $state(false), error = $state(''), wrong = $state('')
  // What is said of the value, never the value.
  let short = $state(false), pasted = $state(''), notPasted = $state(false)
  const nameWrong = $derived(name && !existing ? nameProblem(name, refused) : '')

  const errorOf = (field: string) => error && wrong === field ? ` ${id}-error` : ''

  function empty() { if (valueField) valueField.value = ''; short = false }
  function typed() {
    short = shortValue(valueField?.value ?? '')
    pasted = ''; notPasted = false
    edited()
  }
  function edited() { error = ''; wrong = '' }
  // A password field drops line breaks without a word, which would save a key that does not work.
  function brought(event: Event, from: DataTransfer | null) {
    const { refuse, say } = pasteProblem(from?.getData('text/plain') ?? '')
    if (refuse) event.preventDefault()
    // After the input event of what was pasted.
    setTimeout(() => { pasted = say; notPasted = refuse })
  }
  function fail(field: string, sentence: string) {
    error = sentence; wrong = field
    void tick().then(() => ((field === 'name' ? nameField : field === 'routes' ? sitesField : undefined) ?? valueField)?.focus())
  }

  async function save() {
    if (busy) return
    const routes = real ? [] : sitesOf(sites)
    const value = valueField?.value ?? ''
    if (!existing && nameProblem(name, refused)) return fail('name', name ? '' : 'Give the variable a name.')
    if (!value) return fail('value', 'Enter the value.')
    if (!real && !routes.length) return fail('routes', 'Name at least one site, or choose Real value.')
    busy = true; error = ''; wrong = ''; pasted = ''; notPasted = false
    const refusal = await onsave(name, { value, routes, real })
    busy = false
    if (!refusal) { empty(); shut(); ondone(name); return }
    if (!refusal.again) empty()
    await tick()
    fail(refusal.field ?? 'value', refusal.sentence)
  }
  const enter = (event: KeyboardEvent) => { if (event.key === 'Enter' && !event.isComposing) { event.preventDefault(); void save() } }

  let done = false
  function shut() { done = true; dialog?.close() }
  function cancel() {
    if (busy) return
    empty(); shut(); oncancel()
  }
  // A browser closes a dialog on a second Escape even when the first was refused: undone while the value is on its way.
  function closed() {
    if (done) return
    if (busy) dialog?.showModal()
    else cancel()
  }
  onMount(() => {
    const field = valueField
    dialog?.showModal()
    ;(existing ? valueField : nameField)?.focus()
    return () => { done = true; if (field) field.value = ''; dialog?.close() }
  })
</script>

<svelte:window onpagehide={empty} />

<dialog bind:this={dialog} use:shell={{ sheet: 'bottom' }} aria-labelledby={`${id}-title`} oncancel={(e) => { e.preventDefault(); cancel() }} onclose={closed}>
  <div class="box" data-shell-card>
    <h2 id={`${id}-title`}>{existing ? `Replace ${existing}` : 'Add a variable'}</h2>
    {#if existing}<p class="hint">reet cannot show the value it has. To change only its sites, enter the value again.</p>{/if}

    {#if !existing}
      <div class="field">
        <label for={`${id}-name`}>Name</label>
        <input form="" id={`${id}-name`} class="mono capitals" bind:this={nameField} bind:value={typedName} oninput={edited} onkeydown={enter} disabled={busy} placeholder="API_TOKEN"
          autocomplete="off" autocapitalize="off" autocorrect="off" spellcheck="false" aria-invalid={!!nameWrong || wrong === 'name'} aria-describedby={`${id}-name-note${errorOf('name')}`} />
        <p class="hint" class:bad={!!nameWrong} id={`${id}-name-note`} aria-live="polite">{#if nameWrong}{nameWrong}{:else if live.includes(name)}{replacesLine(name)}{/if}</p>
      </div>
    {/if}

    <div class="field">
      <label for={`${id}-value`}>{existing ? 'New value' : 'Value'}</label>
      <!-- Password managers are asked to leave it alone: it is not this page's password, and one saved there would be a copy. -->
      <input form="" id={`${id}-value`} class="mono" type="password" bind:this={valueField} oninput={typed} onkeydown={enter} disabled={busy}
        onpaste={(e) => brought(e, e.clipboardData)} ondrop={(e) => brought(e, e.dataTransfer)}
        autocomplete="off" autocapitalize="off" autocorrect="off" spellcheck="false" data-1p-ignore data-bwignore data-lpignore="true" data-form-type="other"
        aria-invalid={notPasted || wrong === 'value'} aria-describedby={`${id}-value-hint ${id}-value-note${errorOf('value')}`} />
      <p class="hint" id={`${id}-value-hint`}>One line. It goes to {machine} and is kept there.</p>
      <p class="hint" class:bad={notPasted} class:warn={!notPasted && short} id={`${id}-value-note`} aria-live="polite">{#if pasted}{pasted}{/if}{#if short}{' '}<span aria-hidden="true">!</span> Under {HIDDEN_FROM} characters reet does not hide it if an agent repeats it in a chat.{/if}</p>
    </div>

    {#if !real}
      <div class="field">
        <label for={`${id}-sites`}>Only these sites</label>
        <textarea form="" id={`${id}-sites`} class="mono" bind:this={sitesField} bind:value={sites} oninput={edited} disabled={busy} rows="2" placeholder="api.example.com"
          autocomplete="off" autocapitalize="off" spellcheck="false" aria-invalid={wrong === 'routes'} aria-describedby={`${id}-sites-hint${errorOf('routes')}`}></textarea>
        <p class="hint" id={`${id}-sites-hint`}>One on a line, up to {MOST_SITES}. In a fenced microVM the agent holds a stand-in, and the value goes only to these. Anywhere else the session holds the real value.</p>
      </div>
    {/if}
    <label class="real">
      <input form="" type="checkbox" bind:checked={real} onchange={edited} disabled={busy} aria-labelledby={`${id}-real`} aria-describedby={`${id}-real-hint`} />
      <span><strong id={`${id}-real`}>Real value</strong><span class="hint" class:warn={real} id={`${id}-real-hint`}>{#if real}<span aria-hidden="true">!</span>{' '}{/if}An agent in a fenced microVM will hold the real value, and could send it to any site that microVM reaches. For what cannot be swapped, such as a database password.</span></span>
    </label>

    <div class="status" role="alert" id={`${id}-error`}>{#if error}<p class="hint bad"><Sentence text={error} /></p>{/if}</div>
    <div class="actions" data-shell-foot>
      <button type="button" class="btn quiet" disabled={busy} onclick={cancel}>Cancel</button>
      <button type="button" class="btn primary" disabled={busy} aria-busy={busy} onclick={() => void save()}>{busy ? 'Saving…' : existing ? 'Replace value' : 'Save variable'}</button>
    </div>
  </div>
</dialog>

<style>
  /* The frame is ConfirmDialog's. */
  dialog { width: min(480px, calc(100vw - 32px)); max-height: calc(100dvh - 32px); overflow-y: auto; overflow-x: hidden; padding: 0; border: 0; background: transparent; color: var(--ink); }
  dialog::backdrop { background: var(--scrim); }
  .box { padding: 24px; background: var(--card); border: 1px solid var(--line); border-radius: 16px; box-shadow: var(--shadow); overflow-wrap: anywhere; }
  h2 { margin: 0; font: 600 1.5rem/1.15 var(--serif); letter-spacing: -0.02em; overflow-wrap: anywhere; }
  h2 + .hint { margin-top: 8px; }
  .field { display: flex; flex-direction: column; gap: 6px; margin-top: 16px; }
  .field label { color: var(--muted); font-size: 14px; }
  .mono { width: 100%; font-family: var(--mono); font-size: 14px; }
  textarea { line-height: 1.45; }
  textarea[aria-invalid='true'] { border-color: var(--bad); }
  .hint { margin: 0; color: var(--muted); font-size: 14px; line-height: 1.45; }
  /* A live region stays there while it is empty, and takes no room. */
  .field > .hint:empty { margin-top: -6px; }
  .capitals { text-transform: uppercase; }
  .warn { color: var(--warn); }
  .bad { color: var(--bad); }
  .real { display: flex; align-items: flex-start; gap: 10px; margin-top: 16px; padding: 10px 12px; border: 1px solid var(--line); border-radius: 8px; cursor: pointer; }
  .real input { flex: none; width: 18px; height: 18px; margin: 2px 0 0; }
  .real strong { display: block; font-size: 14px; font-weight: 600; }
  .status .hint { margin-top: 16px; }
  .actions { display: flex; justify-content: flex-end; gap: 8px; margin-top: 24px; }
  .actions .btn { min-height: 44px; }
  @media (max-width: 560px), (pointer: coarse) { .mono { font-size: 16px; } }
  @media (max-width: 560px) {
    .box { padding: 20px; border-radius: 12px; }
    .actions { flex-direction: column; }
    .actions .btn { width: 100%; }
  }
  @media (prefers-reduced-motion: no-preference) {
    .box { animation: rise 200ms var(--ease-out) both; }
    @keyframes rise { from { opacity: 0; transform: scale(0.97); } to { opacity: 1; transform: scale(1); } }
  }
</style>
