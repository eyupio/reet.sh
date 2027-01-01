<script lang="ts">
  import { onMount, tick, untrack } from 'svelte'
  import ConfirmDialog from '../ConfirmDialog.svelte'
  import Sentence from '../Sentence.svelte'
  import Skeleton from '../Skeleton.svelte'
  import { REMOVING_LINE, doubtLine, heldRows, lostSentence, outcome, removeBody, whereLine, judge, type Doubt } from '../projectVariables'
  import { doubts, doubtsOfOwner, endedAway, setDoubt } from '../projectNotes.svelte'
  import { projectVariables, refusalSentence, removeProjectVariable, saveProjectVariable, type FolderProject, type ProjectVariables, type TerminalMachine } from '../terminal/api'
  import { agoLabel, formatWhen } from '../time'
  import VariableDialog, { type Refused, type VariableInput } from './VariableDialog.svelte'

  // A project's variables (docs/superpowers/specs/2026-12-31-project-variables-design.md, "What the person sees"). The values
  // are on the project's machine: what is read here is names, sites and dates, and a value only passes through VariableDialog.
  let { project, shared = false, machines, onchanged, onsignedout }: {
    project: Pick<FolderProject, 'id' | 'machine'>
    shared?: boolean
    machines: TerminalMachine[]
    /** A variable was saved or removed. */
    onchanged?: () => void
    onsignedout?: (error: unknown) => void
  } = $props()

  type Row = { name: string; routes: string[]; real: boolean; setAt: number; removing: boolean; doubt?: Doubt }

  const id = $props.id()
  const life = new AbortController()
  let section = $state<HTMLElement>(), addButton = $state<HTMLButtonElement>()
  let data = $state.raw<ProjectVariables | null>(null)
  let failed = $state(''), said = $state(''), bad = $state(false)
  // The one change this page waits for: its row is not in doubt yet, and no other can be made.
  let sending = $state('')
  // The server refused a change to this account (it became read-only while the page was open): what is listed stays, to look at.
  let lookOnly = $state(false)
  let form = $state<{ name: string; routes: string[]; real: boolean } | null>(null)
  let asking = $state('')

  const machine = $derived(project.machine || 'its machine')
  const ready = $derived(data?.state === 'ready')
  const live = $derived(data?.variables.filter(v => !v.removing).map(v => v.name) ?? [])
  const full = $derived(!!data && live.length >= data.most)
  const held = $derived(heldRows(data?.heldBy ?? [], machines, project.machine ?? ''))
  const sessions = $derived(held.filter(h => h.kind === 'session')), vms = $derived(held.filter(h => h.kind === 'vm'))
  const keyOf = (name: string) => `${project.id}/${name}`
  // What is listed, then what may have been saved and is not listed.
  const rows = $derived.by((): Row[] => {
    const listed: Row[] = (data?.variables ?? []).map(v => ({ ...v, doubt: v.name === sending ? undefined : doubts.get(keyOf(v.name)) }))
    for (const [key, doubt] of doubts) {
      if (key === keyOf(doubt.name) && doubt.name !== sending && !listed.some(v => v.name === doubt.name)) listed.push({ ...doubt, setAt: 0, removing: false, doubt })
    }
    return listed
  })

  function show(answer: ProjectVariables) {
    data = answer
    failed = ''
    for (const [key, doubt] of doubts) {
      const left = judge(doubt, answer.variables)
      if (key === keyOf(doubt.name) && left !== doubt) setDoubt(key, left)
    }
  }
  // Of two reads, or a read and a change, only the later one's list is shown.
  let latest = 0
  async function read() {
    const mine = ++latest
    failed = ''
    try {
      const answer = await projectVariables(project.id, life.signal)
      if (!life.signal.aborted && mine === latest) show(answer)
    } catch (e) {
      if (life.signal.aborted || mine !== latest) return
      if ((e as { status?: number }).status === 401) onsignedout?.(e)
      failed = refusalSentence(e)
    }
  }
  // As it opens, and again when a change that an earlier one left under way has ended.
  $effect(() => {
    endedAway.get(project.id)
    untrack(() => void read())
  })
  onMount(() => () => life.abort())

  // One change. It is doubted from before it is sent until its answer comes, whatever becomes of this page meanwhile.
  async function change(doubt: Omit<Doubt, 'was' | 'answered' | 'at'>, send: () => Promise<ProjectVariables>): Promise<Refused | null> {
    const key = keyOf(doubt.name), before = doubts.get(key), write = doubtsOfOwner()
    const was = data?.variables.find(v => v.name === doubt.name && !v.removing)?.setAt ?? null
    const now: Doubt = { ...doubt, was, answered: false, at: Date.now() }
    write(key, now)
    sending = doubt.name
    said = ''
    try {
      const answer = await send()
      write(key, null)
      sending = ''
      if (life.signal.aborted) ended()
      else { latest++; show(answer); bad = false; onchanged?.() }
      return null
    } catch (e) {
      sending = ''
      const { lost, answered, again } = outcome(e)
      const sentence = lost && !answered ? lostSentence(doubt.name, doubt.kind) : refusalSentence(e)
      // Refused, what was not known before still is not.
      write(key, lost ? { ...now, answered, was: answered ? undefined : was } : before)
      if (life.signal.aborted) { ended(); return null }
      const { status, field } = e as { status?: number; field?: string }
      if (status === 401) onsignedout?.(e)
      if (status === 403) lookOnly = true
      // What the machine did, or why it cannot, is in the list as it is now.
      if (status !== 401 && status !== 403 && status !== 422 && status !== 429) await read()
      return { sentence, field, again }
    }
  }

  const ended = () => endedAway.set(project.id, (endedAway.get(project.id) ?? 0) + 1)

  async function save(name: string, input: VariableInput): Promise<Refused | null> {
    const refused = await change({ name, kind: 'save', routes: input.routes, real: input.real }, () => saveProjectVariable(project.id, name, input))
    if (!refused) said = shared ? `${name} is saved for all microVMs.` : `${name} is saved on ${machine}.`
    return refused
  }
  async function remove(name: string) {
    const v = rows.find(r => r.name === name)
    if (!v || sending) return
    const going = change({ name, kind: 'remove', routes: v.routes, real: v.real }, () => removeProjectVariable(project.id, name))
    await tick()
    const row = rowOf(name)
    row?.focus() // its button is off while this runs
    const refused = await going
    if (life.signal.aborted) return
    bad = !!refused
    said = refused ? refused.sentence : rows.some(r => r.name === name) ? '' : `${name} is removed.`
    // By now the person may be somewhere else, typing.
    const at = document.activeElement
    if (!at || at === document.body || row?.contains(at)) void focusRow(name)
  }

  const rowOf = (name: string) => section?.querySelector<HTMLElement>(`[data-variable="${CSS.escape(name)}"]`)
  // After a dialog the focus goes to the row it was about, and where that has gone to Add.
  async function focusRow(name: string) {
    await tick()
    const row = name ? rowOf(name) : null
    const target = row?.querySelector<HTMLElement>('button:not(:disabled)') ?? row ?? (addButton?.disabled ? section : addButton) ?? section
    target?.focus()
  }
  function closeForm(name = form?.name ?? '') { form = null; void focusRow(name) }
</script>

<div class="section" bind:this={section} tabindex="-1" role="group" aria-label="Variables">
  {#if !data}
    {#if failed}
      <p class="line bad" role="alert"><Sentence text={failed} /></p>
      <div><button type="button" class="btn" onclick={read}>Try again</button></div>
    {:else}<Skeleton shape="rows" count={2} label="Loading variables…" />{/if}
  {:else}
    <div class="top">
      {#if shared}
        <p class="line">These variables go to agents and terminals in every microVM across your machines, including future hosts. The controller stores an encrypted copy and sends values to each host when it connects. A project's own value takes precedence. Only share values you trust every project to use. Restart running microVMs after changes.</p>
      {:else}
      <p class="line">{#if rows.length}Added to agents and terminals reet opens for this project. The values are kept on {machine}, and reet never shows one again.{:else if data.state === 'vm'}None here.{:else}None yet. Save a token or password here and agents and terminals that reet opens for this project get it. Its value is kept on {machine}, and reet never shows it again.{/if}{#if data.state !== 'vm'}{' '}Each is saved or removed at once, not with Save changes.{/if}</p>
      {/if}
      {#if !lookOnly && data.state !== 'vm'}<button type="button" class="btn" bind:this={addButton} disabled={!ready || full || !!sending} aria-describedby={!ready ? `${id}-why` : full ? `${id}-full` : undefined}
        onclick={() => { said = ''; form = { name: '', routes: [], real: false } }}><span aria-hidden="true">+</span> Add<span class="vh"> a variable</span></button>{/if}
    </div>
    {#if data.reason}<p class="line warn" id={`${id}-why`}><span aria-hidden="true">!</span> <Sentence text={data.reason} /></p>{/if}
    {#if full && ready}<p class="line" id={`${id}-full`}>That is {data.most}, the most a project may have. Remove one to add another.</p>{/if}
    <p class="line warn live" role="status">{#if data.message}<span aria-hidden="true">!</span>{' '}<Sentence text={data.message} />{/if}</p>
    <p class="line bad live" role="alert">{#if failed}<Sentence text={failed} />{/if}</p>
    {#if data.state !== 'vm'}<p class="line">Outside a fenced microVM an agent holds the real value, and on the machine itself it could read other projects' variables too.</p>{/if}

    {#if rows.length}
      <ul class="rows" aria-label={shared ? 'Shared microVM variables' : 'Variables of this project'}>
        {#each rows as v (v.name)}
          <li data-variable={v.name} tabindex="-1" aria-busy={sending === v.name}>
            <div class="what">
              <p class="name">{v.name}</p>
              {#if v.doubt}<p class="line warn"><span aria-hidden="true">!</span> {doubtLine(v.doubt, !!v.setAt && !v.removing)}</p>
              {:else if v.removing}<p class="line warn"><span aria-hidden="true">…</span> {REMOVING_LINE}</p>{/if}
              <p class="line"><span class:warn={v.real}>{#if v.real}<span aria-hidden="true">!</span>{' '}{/if}{whereLine(v)}</span>{#if v.setAt && !v.removing}<span class="dot">{' · '}</span><time datetime={new Date(v.setAt).toISOString()} title={formatWhen(v.setAt)}>set {agoLabel(v.setAt)}</time>{/if}</p>
            </div>
            {#if !lookOnly && data.state !== 'vm' && (!v.removing || v.doubt)}
              {@const word = v.doubt && (v.removing || !v.setAt) ? 'Save again' : 'Replace'}
              <div class="acts">
                <button type="button" class="btn quiet" disabled={!ready || !!sending} aria-label={`${word}: ${v.name}`} onclick={() => { said = ''; form = { name: v.name, routes: v.routes, real: v.real } }}>{word}</button>
                {#if v.setAt && !v.removing}<button type="button" class="btn quiet danger" disabled={!!sending} aria-busy={sending === v.name} aria-label={`Remove: ${v.name}`} onclick={() => (asking = v.name)}>{sending === v.name ? 'Removing…' : 'Remove'}</button>{/if}
              </div>
            {/if}
          </li>
        {/each}
      </ul>
    {/if}
    <p class="said line live" class:bad role="status" aria-live="polite">{#if said}{#if !bad}<span aria-hidden="true">✓</span>{' '}{/if}<Sentence text={said} />{/if}</p>

    {#if held.length}
      <section class="held" aria-labelledby={`${id}-held`}>
        <h3 id={`${id}-held`}>Old values</h3>
        {#if sessions.length}
          <p class="line">Still running with an old value. End each one, or reconnect it if its agent has stopped.</p>
          <ul>{#each sessions as h (h.key)}<li><a href={h.href}>{h.name}</a></li>{/each}</ul>
        {/if}
        {#if vms.length}
          <p class="line">{vms.length > 1 ? 'These microVMs' : 'This microVM'} may still hold an old value. Stop {vms.length > 1 ? 'each' : 'it'} on its machine, then start it on Machines: Start it again shows there after about five minutes.</p>
          <ul>{#each vms as h (h.key)}<li><a href={h.href}>{h.host ? `${h.name} on ${h.host}` : h.name}</a> <code>reet agent vm stop {h.name}</code></li>{/each}</ul>
        {/if}
      </section>
    {/if}
  {/if}
</div>

{#if form && data}
  <VariableDialog variable={form} {machine} refused={data.refused} {live} onsave={save} ondone={closeForm} oncancel={() => closeForm()} />
{/if}
{#if asking}
  <ConfirmDialog title={`Remove ${asking}?`} body={shared ? `Remove ${asking} from all microVM hosts? Offline machines keep their copies until they reconnect. Restart running microVMs to clear old values.` : removeBody(asking, machine, ready)} confirmLabel="Remove variable" danger
    onconfirm={() => { const name = asking; asking = ''; void remove(name) }} oncancel={() => { const name = asking; asking = ''; void tick().then(() => section?.querySelector<HTMLElement>(`[data-variable="${CSS.escape(name)}"] .danger`)?.focus()) }} />
{/if}

<style>
  .section { display: flex; flex-direction: column; gap: 12px; min-width: 0; }
  .section:focus:not(:focus-visible), .rows li:focus:not(:focus-visible) { outline: none; }
  .top { display: flex; align-items: flex-start; gap: 16px; }
  .top .line { flex: 1; }
  .top .btn { flex: none; gap: 6px; font-size: 14px; }
  .line { margin: 0; color: var(--muted); font-size: 14px; line-height: 1.45; overflow-wrap: anywhere; }
  .warn { color: var(--warn); }
  .bad { color: var(--bad); }
  /* There before they have something to say, so that it is announced. Empty, one takes no room. */
  .live:empty { margin-top: -12px; }
  .said:not(.bad) { color: var(--ink); }
  ul { margin: 0; padding: 0; list-style: none; }
  .rows { border: 1px solid var(--line); border-radius: 10px; background: var(--bg); }
  .rows li { display: flex; align-items: center; gap: 8px; padding: 10px 6px 10px 14px; }
  .rows li + li { border-top: 1px solid var(--line-soft); }
  .what { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 2px; }
  .name { margin: 0; color: var(--ink); font: 600 14px/1.45 var(--mono); overflow-wrap: anywhere; }
  .acts { display: flex; flex: none; }
  .acts .btn { padding: 8px 10px; font-size: 14px; }
  time { white-space: nowrap; }
  .held { display: flex; flex-direction: column; gap: 6px; padding: 12px 14px; border: 1px solid var(--line-strong); border-radius: 10px; background: var(--bg); }
  h3 { margin: 0; color: var(--ink); font-size: 14px; font-weight: 600; }
  .held li { display: flex; flex-wrap: wrap; align-items: center; gap: 0 10px; font-size: 14px; line-height: 1.45; overflow-wrap: anywhere; }
  .held code { color: var(--muted); font-size: 14px; }
  @media (pointer: coarse) { .held a { display: inline-flex; align-items: center; min-height: 44px; } }
  @media (max-width: 650px) {
    .dot { display: none; }
    time { display: block; }
    .top { flex-direction: column; gap: 10px; }
    .rows { background: var(--card); }
    .rows li { flex-direction: column; align-items: stretch; gap: 0; padding: 12px 14px 2px; }
    .rows li:not(:has(.acts)) { padding-bottom: 12px; }
    /* The words line up with the name above them. */
    .acts { margin-left: -10px; }
    .held { background: var(--card); }
  }
</style>
