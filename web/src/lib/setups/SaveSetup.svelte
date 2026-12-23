<script lang="ts">
  import { onMount, tick } from 'svelte'
  import { readFleetSetup, saveFleetSetup, terminalMachines, type FleetSetupItem, type FleetSetupReview, type SavedFleetSetup, type TerminalMachine } from '../terminal/api'
  import { NEVER_COPIED, SAVED_KEPT, leftOutReason, saveBlockedReason, savedLaterLine, setupErrorMessage, setupItemId, setupItemName, sizeLabel } from '../fleetSetup'
  import Skeleton from '../Skeleton.svelte'
  import WorkspaceDialog from '../terminal/WorkspaceDialog.svelte'

  let { onclose, onsaved, oncopy }: {
    onclose: () => void
    /** Also called for a save that finishes after the dialog has closed. */
    onsaved: (saved: SavedFleetSetup) => void
    oncopy: (savedId: string) => void
  } = $props()

  const STEPS = ['Machine', 'What to keep', 'Name']
  const uid = $props.id()
  // The last step's number is STEPS.length: saved.
  let step = $state(0)
  let machines = $state.raw<TerminalMachine[]>()
  let loadError = $state('')
  let agentId = $state('')
  // The machine the files were read from, the files, and the read of them that the controller holds: its id and which
  // files it covers.
  let readFrom = ''
  let review = $state.raw<FleetSetupReview | null>(null)
  let items = $state.raw<FleetSetupItem[]>([])
  let held: { readId: string; keys: string[] } | null = null
  let unticked = $state<string[]>([])
  let name = $state('')
  let busy = $state(false)
  let error = $state('')
  let clash = $state(false)
  let saved = $state.raw<SavedFleetSetup | null>(null)
  let body = $state<HTMLElement>()
  const stop = new AbortController()
  let closed = false

  const kept = $derived(items.filter((item) => !unticked.includes(setupItemId(item))))

  async function focusStep() {
    await tick()
    ;(body?.querySelector<HTMLElement>('input:checked:not([type="checkbox"])') ?? body?.querySelector<HTMLElement>('input, [data-first]'))?.focus()
  }

  function go(to: number, problem = '') {
    step = to
    error = problem
    clash = false
    void focusStep()
  }

  async function load() {
    loadError = ''
    try {
      const list = (await terminalMachines(stop.signal)).filter((machine) => !machine.gone)
      if (closed) return
      machines = list
      agentId = list.find((machine) => !saveBlockedReason(machine))?.agentId ?? ''
      void focusStep()
    } catch (caught) {
      if (!closed) loadError = setupErrorMessage(caught, "Couldn't read your machines.")
    }
  }

  // The machine itself is the one target: an empty list would ask every machine for a plan while the person waits.
  async function read(only?: FleetSetupItem[]) {
    const answer = await readFleetSetup(agentId, [agentId], stop.signal, only?.map(({ agent, kind, name }) => ({ agent, kind, name })))
    held = { readId: answer.readId, keys: answer.items.map(setupItemId) }
    return answer
  }

  const refusal = (caught: unknown) => setupErrorMessage(caught, "Couldn't read that machine's setup.")

  async function chosen() {
    if (busy || !agentId) return
    if (held && readFrom === agentId) return go(1)
    busy = true
    error = ''
    try {
      const answer = await read()
      if (closed) return
      if (readFrom !== agentId) unticked = []
      readFrom = agentId
      review = answer
      items = answer.items
      go(1)
    } catch (caught) {
      if (!closed) error = refusal(caught)
    } finally {
      busy = false
    }
  }

  function tickItem(key: string) {
    unticked = unticked.includes(key) ? unticked.filter((other) => other !== key) : [...unticked, key]
  }

  async function save(replace = false) {
    const called = name.trim()
    if (busy || !called || !kept.length) return
    busy = true
    if (!replace) { error = ''; clash = false }
    try {
      const keys = kept.map(setupItemId)
      if (!held || held.keys.length !== keys.length || keys.some((key) => !held!.keys.includes(key))) {
        try {
          await read(kept)
        } catch (caught) {
          held = null
          if (!closed) go(0, refusal(caught))
          return
        }
        if (closed) return
        // A file can have gone since the first read, and a save must not hold less than was ticked.
        const gone = keys.filter((key) => !held!.keys.includes(key))
        if (gone.length) {
          items = items.filter((item) => !gone.includes(setupItemId(item)))
          return go(1, `Some of those files are no longer on ${review?.source.host}, so nothing was saved. Check what to keep.`)
        }
      }
      const answer = await saveFleetSetup(held!.readId, called, replace)
      onsaved(answer)
      if (closed) return
      saved = answer
      go(STEPS.length)
    } catch (caught) {
      if (closed) return
      const code = (caught as { code?: string })?.code
      const problem = setupErrorMessage(caught, "That setup couldn't be saved.")
      if (code === 'setup_read_expired') {
        held = null
        go(0, problem)
      } else {
        error = problem
        clash = code === 'setup_saved_exists'
      }
    } finally {
      busy = false
    }
  }

  function submit(event: SubmitEvent) {
    event.preventDefault()
    if (step === 0) void chosen()
    else if (step === 1) { if (kept.length) go(2) }
    else void save()
  }

  onMount(() => {
    void load()
    return () => { closed = true; stop.abort() }
  })
</script>

<WorkspaceDialog title="Save a setup" {onclose}>
  <form class="save-setup" bind:this={body} onsubmit={submit}>
    {#if step < STEPS.length}
      <ol class="steps" aria-label="Steps">
        {#each STEPS as label, index (label)}
          <li aria-current={step === index ? 'step' : undefined} class:done={step > index}>
            <span aria-hidden="true">{step > index ? '✓' : index + 1}</span> {label}{#if step > index}<span class="vh">, done</span>{/if}
          </li>
        {/each}
      </ol>
    {/if}
    <p class="vh" role="status">{step < STEPS.length ? `Step ${step + 1} of ${STEPS.length}: ${STEPS[step]}` : ''}</p>

    {#if step === 0}
      {#if loadError}
        <p class="error" role="alert">{loadError}</p>
        <button class="btn again" type="button" onclick={() => void load()}>Try again</button>
      {:else if !machines}
        <Skeleton label="Reading your machines…" shape="rows" count={3} />
      {:else if !machines.length}
        <p>Connect a machine to read its setup.</p>
        <a class="btn again" href="/machines#add-machine" data-first>Connect a machine</a>
      {:else}
        <p class="hint">reet reads the machine's global instruction files and portable settings for Claude Code, Codex, OpenCode and Pi. Nothing is written to it.</p>
        <ul class="choices">
          {#each machines as machine (machine.agentId)}
            {@const why = saveBlockedReason(machine)}
            {#if why}
              <li class="cannot"><span aria-hidden="true">·</span> <span><strong>{machine.host}</strong> <span class="why">{why}</span></span></li>
            {:else}
              <li><label class="opt" class:on={agentId === machine.agentId}><input type="radio" name={`${uid}-machine`} value={machine.agentId} bind:group={agentId} disabled={busy} onchange={() => (error = '')} /> <strong>{machine.host}</strong></label></li>
            {/if}
          {/each}
        </ul>
        {#if !agentId}<p class="hint" tabindex="-1" data-first>None of your machines can be read just now.</p>{/if}
      {/if}
    {:else if step === 1 && review}
      <p>From <strong>{review.source.host}</strong>.</p>
      <ul class="choices">
        {#each items as item (setupItemId(item))}
          {@const on = !unticked.includes(setupItemId(item))}
          <li class="file">
            <label class="opt" class:on>
              <input type="checkbox" checked={on} onchange={() => tickItem(setupItemId(item))} />
              <span class="what"><strong>{setupItemName(item)}</strong>{#if item.label}<span class="path">{item.label}</span>{/if}</span>
              <span class="size">{sizeLabel(item.bytes)}</span>
            </label>
          </li>
        {/each}
      </ul>
      {#if review.leftOut?.length}
        <div class="hint">
          <p>Left out on {review.source.host}:</p>
          <ul>{#each review.leftOut as file (`${file.agent}/${file.kind}/${file.name}`)}<li><span aria-hidden="true">!</span> {setupItemName(file)}: {leftOutReason(file.reason)}</li>{/each}</ul>
        </div>
      {/if}
      <p class="hint">{NEVER_COPIED}</p>
    {:else if step === 2}
      <label class="name">Name <input type="text" maxlength="64" autocomplete="off" bind:value={name} readonly={busy} aria-invalid={clash} aria-describedby={error ? `${uid}-error` : undefined} oninput={() => { error = ''; clash = false }} /></label>
      <p class="hint">{kept.length} {kept.length === 1 ? 'file' : 'files'} from {review?.source.host}. {SAVED_KEPT}</p>
    {:else if saved}
      <h3 tabindex="-1" data-first>Saved as {saved.name}.</h3>
      <p>{savedLaterLine(saved.sourceHost)}</p>
      <p class="hint">{SAVED_KEPT}</p>
    {/if}

    {#if error}
      <p class="error" id={`${uid}-error`} role="alert">{error}</p>
      {#if clash}<button class="btn again" type="button" aria-busy={busy} onclick={() => void save(true)}>Save over it</button>{/if}
    {/if}

    <div class="foot" data-shell-foot>
      {#if step === 0}
        <button class="btn primary" type="submit" disabled={!agentId} aria-busy={busy}>{busy ? 'Reading…' : 'Next: what to keep'}</button>
      {:else if step < STEPS.length}
        <button class="btn quiet" type="button" disabled={busy} onclick={() => go(step - 1)}>Back</button>
        {#if step === 1}<button class="btn primary" type="submit" disabled={!kept.length}>Next: name it</button>
        {:else}<button class="btn primary" type="submit" disabled={!name.trim()} aria-busy={busy}>{busy ? 'Saving…' : 'Save setup'}</button>{/if}
      {:else if saved}
        <button class="btn quiet" type="button" onclick={onclose}>Done</button>
        <button class="btn primary" type="button" onclick={() => oncopy(saved!.id)}>Copy to other machines</button>
      {/if}
    </div>
  </form>
</WorkspaceDialog>

<style>
  .save-setup { display: grid; grid-template-columns: minmax(0, 1fr); gap: 16px; overflow-wrap: anywhere; }
  p, h3 { margin: 0; }
  h3 { font: 500 1.25rem/1.3 var(--serif); }
  .steps { display: flex; flex-wrap: wrap; gap: 4px 16px; margin: 0; padding: 0; list-style: none; color: var(--muted); font-size: 0.875rem; }
  .steps .done { color: var(--good); }
  .steps [aria-current] { color: var(--ink); font-weight: 600; text-decoration: underline 2px; text-underline-offset: 6px; }
  .hint { color: var(--muted); font-size: 0.875rem; line-height: 1.5; }
  .hint ul { margin: 4px 0 0; padding: 0; list-style: none; }
  .error { color: var(--bad); font-size: 0.875rem; }
  .again { justify-self: start; }
  .choices { display: grid; grid-template-columns: minmax(0, 1fr); gap: 8px; margin: 0; padding: 0; list-style: none; }
  .opt, .cannot { display: flex; align-items: center; gap: 12px; min-height: 44px; padding: 10px 12px; border: 1px solid var(--line); border-radius: 8px; }
  .opt { cursor: pointer; }
  .opt.on { border-color: var(--accent); background: var(--accent-wash); }
  .opt input { flex: none; width: 18px; height: 18px; margin: 0; }
  .cannot { color: var(--muted); border-style: dashed; }
  .cannot strong { color: var(--ink); }
  .why { font-size: 0.875rem; }
  .what { display: grid; flex: 1; min-width: 0; }
  .what strong { font-size: 0.875rem; }
  .path { color: var(--muted); font: 0.875rem/1.5 var(--mono, monospace); }
  .size { flex: none; color: var(--muted); font-size: 0.875rem; font-variant-numeric: tabular-nums; }
  .name { display: grid; gap: 6px; font-size: 0.875rem; font-weight: 600; }
  .name input { font-weight: 400; }
  /* Stays at the foot of the dialog's scrolling part, over its padding. */
  .foot { position: sticky; bottom: -20px; display: flex; flex-wrap: wrap; justify-content: flex-end; gap: 8px; margin: 0 -20px -20px; padding: 14px 20px; border-top: 1px solid var(--line); background: var(--card); }
  .foot .quiet { margin-right: auto; }
  @media (pointer: coarse) { .btn, .name input { min-height: 44px; } .opt input { width: 22px; height: 22px; } }
</style>
