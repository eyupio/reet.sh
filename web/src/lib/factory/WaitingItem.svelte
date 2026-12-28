<script lang="ts">
  import { agentActivity, short, type NeedChoice } from '../gafferOutcome'
  import type { NeedCard } from '../home'
  import AgentControl from '../AgentControl.svelte'
  import Approval from '../shell/Approval.svelte'
  import type { SessionStart } from '../terminal/api'
  import { stepText } from '../terminal/starts'
  import StagePipeline from './StagePipeline.svelte'
  import StartLine from './StartLine.svelte'
  import { evidenceLine } from './stops'
  import type { FactoryItem } from './factoryList'

  // One pipeline in the Factory list: what it is, where it stands and, when it waits on the person, the one thing most
  // likely wanted as a filled button. `compact` is the list beside an open detail: the whole item is one button. `row` is
  // one line of a list on a wide screen (chip, text, stages, buttons in columns that line up from row to row); a row
  // narrower than ROW_MIN of its own width is drawn as a card.
  // The page passes the hash-link `id` (and any other attributes) in `rest`.
  // With `detailsHref`, Details is a link to that address (Home); without it, a button that calls `ondetails` (the Factory).
  // With `sessionHref`, a card that waits on the person also links to the stage's session, so what the agent did can be read before choosing.
  // With `sessionLabel` too, every other card links there under that label: the session is where the work is.
  // `putaway` is the one way to clear a finished outcome from the list itself; `note` says why a card cannot be cleared yet.
  let { item, start, layout, pipeline, selected = false, busy = false, permission, sessionId = '', sessionHref = '', sessionLabel = '', putaway, note = '', yolo, askMe = false, askMeNote = '', standing = false, usable, onchoose, ondetails, detailsHref = '', onanswered, onselectstage, ...rest }: {
    item: FactoryItem
    /** How far its start is, for one that has steps to show. */
    start?: SessionStart
    layout: 'card' | 'row' | 'compact'
    pipeline: 'labelled' | 'circles' | 'dots'
    selected?: boolean
    busy?: boolean
    permission?: NonNullable<NeedCard['approval']>
    sessionId?: string
    sessionHref?: string
    sessionLabel?: string
    putaway?: { label: string; run: () => void }
    note?: string
    /** The outcome's run mode switch, drawn only on the one item the Factory page gives it. */
    yolo?: { on: boolean; partly: boolean; canTurnOn: boolean; why: string; run: (on: boolean) => void }
    /** Its project does not allow the YOLO it would start on again: it is offered on Ask me instead of Try again. */
    askMe?: boolean
    /** What that does besides the stage itself (`askMeNote`), said on the item and linked to the button. */
    askMeNote?: string
    /** Passed to the approval: the Factory page also shows an edit's change and offers to allow it for the session. */
    standing?: boolean
    usable: (choice: NeedChoice) => boolean
    onchoose: (choice: NeedChoice) => void
    ondetails: () => void
    detailsHref?: string
    onanswered?: () => void | Promise<void>
    /** A stage tapped in the stages line, for the panel that shows and changes it. */
    onselectstage?: (index: number) => void
    [key: string]: unknown
  } = $props()

  const uid = $props.id()
  // An archived outcome's pipeline offers nothing but its Details, whatever it was doing when it was put away.
  const filled = $derived.by((): NeedChoice | undefined => {
    if (item.archived) return undefined
    if (item.kind === 'failed' && askMe) return { id: 'ask-me', label: 'Continue on Ask me' }
    if (item.kind === 'failed') return { id: 'restart', label: 'Try again' }
    if (item.kind === 'uncertain') return { id: 'check-launch', label: 'Check the machine' }
    // The filled button is the choice marked primary, without its trailing "…": the dialog that choice opens still asks first.
    const primary = item.need?.choices.find(choice => choice.primary && usable(choice))
    return primary && { ...primary, label: primary.label.replace(/…$/, '') }
  })
  const hint = $derived(filled?.id === 'ask-me' ? askMeNote : '')
  // What its agent waits to be allowed. One nothing follows still asks, beside the way to follow it again.
  const asks = $derived((item.kind === 'approval' || item.kind === 'unwatched') && !!permission && !item.archived)
  // With Gaffer's advice the card says it in the detail's words, and marks the filled button as the detail's bar does.
  const advised = $derived(!item.archived && item.need?.recommend?.by === 'gaffer' ? item.need.recommend : undefined)
  // A worker that ran out of its plan has two ways on: the filled backup, and any other model. Both are offered here, so
  // neither needs the detail. With no backup the other model is the filled button already.
  // A worker nothing follows has the same two: follow it again (filled), or stop it.
  const recover = $derived(!item.archived && filled?.id !== 'replace-worker' ? item.need?.choices.find(choice => (choice.id === 'replace-worker' || choice.id === 'stop-worker' || choice.id === 'stop-waiting') && usable(choice)) : undefined)
  // The session is a link on the card, not a button: it is a place to go. When opening it is the filled choice, that button does it.
  const session = $derived.by(() => {
    if (item.archived || !sessionHref) return ''
    const offered = item.need?.choices.find(choice => choice.id === 'open' && !choice.primary && usable(choice))?.label
    return offered ?? (filled?.id === 'open' || filled?.id === 'answer' ? '' : sessionLabel)
  })
  const tone = $derived(item.kind === 'failed' || (item.section === 'waiting' && item.need?.problem) ? 'bad' : item.section === 'waiting' ? 'you' : item.kind === 'starting' ? 'starting' : item.kind === 'running' || item.kind === 'controller' ? 'good' : 'plain')
  // A starting one shows the step it is at in place of its stages and of its note, which says less.
  const step = $derived(item.kind === 'starting' ? start?.steps.find(step => step.state === 'running') : undefined)
  // What a pipeline that has not begun waits for or does, unless its chip says that already.
  const doing = $derived(step ? stepText(start!, step) : (item.kind === 'queued' || item.kind === 'starting') && item.why !== `${item.chip}.` ? item.why : '')
  // What the stage's agent is doing, so the person can judge before opening its session.
  const activity = $derived.by(() => { const text = item.agent ? agentActivity(item.agent, Date.now()).text : ''; return text ? `Agent: ${text[0].toLowerCase()}${text.slice(1)}` : '' })
  // What the stop rests on and how old it is, or that it is not verified.
  const evidence = $derived(item.need?.evidence ? evidenceLine(item.need.evidence, Date.now()) : '')
  // A quiet agent's item: beside Take control, the prompt that wakes the agent, as a link-like button.
  const wake = $derived(item.archived ? undefined : item.need?.choices.find(choice => choice.id === 'controller-prompt'))
  const detailsLabel = $derived(`Details and other actions for ${item.title}`)

  const ROW_MIN = 600
  let holderWidth = $state(0)
  // Before the first measurement a row stays a row, so a wide list does not flash as cards.
  const wide = $derived(holderWidth === 0 || holderWidth >= ROW_MIN)
</script>

{#snippet head(heading: boolean)}
  {#if heading}<div class="line"><span class="chip {tone}">{item.chip}</span><h3 class="title">{item.title}</h3></div>
  {:else}<span class="line"><span class="chip {tone}">{item.chip}</span><strong class="title">{item.title}</strong></span>{/if}
  <span class="objective">For: {item.objective}</span>
  {#if item.orchestrator}<span class="orch"><AgentControl name={item.orchestrator} client={item.orchestratorClient} /></span>{/if}
{/snippet}
{#snippet stages(size: 'labelled' | 'circles' | 'dots' = pipeline)}
  {#if step}<StartLine start={start!} />
  {:else}<StagePipeline nodes={item.nodes} at={item.at} {size} waiting={item.section === 'waiting'} note={item.caption} onselect={item.archived ? undefined : onselectstage} label={`Stages of ${item.title}`} />{/if}
{/snippet}

{#snippet why()}
  {#if advised}<p class="why"><strong>Gaffer recommends: {advised.label.replace(/…$/, '')}.</strong> {advised.why}</p>
  {:else if item.need?.problem}<p class="why problem"><span class="mark" aria-hidden="true">!</span><span>{item.why}</span></p>
  {:else if item.why && !step}<p class="why">{item.why}</p>{/if}
  {#if evidence}<p class="activity">{evidence}</p>{/if}
  {#if activity}<p class="activity">{activity}</p>{/if}
  {#if hint}<p class="activity" id={`${uid}-ask-me`}>{hint}</p>{/if}
{/snippet}
{#snippet yoloLine()}
  {#if yolo}<p class="yolo"><span>Run mode: <strong class:on={yolo.on || yolo.partly}>{yolo.on ? 'YOLO' : yolo.partly ? 'Partly YOLO' : 'Ask me'}</strong></span>
    {#if yolo.on || yolo.partly}<button type="button" class="btn quiet" disabled={busy} aria-label="Make this whole run ask me" onclick={() => yolo.run(false)}>Make it ask me</button>{/if}
    {#if !yolo.on}{#if yolo.canTurnOn}<button type="button" class="btn quiet" disabled={busy} aria-label="Put this whole run on YOLO" onclick={() => yolo.run(true)}>Switch run to YOLO…</button>
    {:else}<span class="why">{yolo.why}</span>{/if}{/if}
  </p>{/if}
{/snippet}
{#snippet approval()}
  <Approval {sessionId} approval={permission!} {onanswered} {standing} />
{/snippet}
<!-- In a row the approval sits in the text column, where its command has room; the buttons column then holds Details alone. -->
{#snippet buttons(withApproval: boolean = true)}
  {#if item.kind === 'approval' && asks}
    {#if withApproval}{@render approval()}{/if}
  {:else if filled}
    {#snippet fill()}<button type="button" class="btn primary" disabled={busy} aria-busy={busy ? 'true' : undefined} aria-describedby={hint ? `${uid}-ask-me` : undefined} onclick={() => onchoose(filled)}>{filled.label}{#if advised}<span class="sr-only">{' '}Recommended</span>{/if}</button>{/snippet}
    <!-- Marked as the detail's bar marks it: a caption above the button. -->
    {#if advised}<span class="lead"><span class="rec" aria-hidden="true">Recommended</span>{@render fill()}</span>{:else}{@render fill()}{/if}
  {/if}
  <!-- A usage limit has two ways on: the filled one above, and the other with Details on a line of their own under it. -->
  {#if wake}<button type="button" class="btn quiet" onclick={() => onchoose(wake)}>{wake.label}</button>{/if}
  {#if recover}<span class="pair"><button type="button" class="btn" disabled={busy} aria-busy={busy ? 'true' : undefined} onclick={() => onchoose(recover)}>{recover.label}</button>{@render more()}</span>{:else}{@render more()}{/if}
{/snippet}
{#snippet more()}
  {#if detailsHref}<a class="btn quiet" href={detailsHref} aria-label={detailsLabel}>Details</a>
  {:else}<button type="button" class="btn quiet" aria-label={detailsLabel} onclick={ondetails}>Details</button>{/if}
{/snippet}
{#snippet card(size: 'labelled' | 'circles' | 'dots')}
  <article class="item card" {...rest}>
    {@render head(true)}
    {@render stages(size)}
    {@render why()}
    {@render yoloLine()}
    {#if note}<p class="activity">{note}</p>{/if}
    <!-- An approval's command and its Allow and Deny sit above the row of buttons, so Details never squeezes them. -->
    {#if asks}{@render approval()}{/if}
    <div class="buttons" data-floating-clearance="avoid">{@render buttons(false)}{#if session}<a class="btn quiet" href={sessionHref} aria-label={`${session} for ${item.title}`}>{session}</a>{/if}{#if putaway}<button type="button" class="btn quiet" disabled={busy} aria-label={`${putaway.label}: ${short(item.objective)}`} onclick={putaway.run}>{putaway.label}</button>{/if}</div>
  </article>
{/snippet}

{#if layout === 'compact'}
  <!-- The title opens the detail; each stage in the line is its own button, so a stage can be opened on its own. The
       opener's name says what a starting one is doing, but not its clock, which would be read out as it runs. -->
  <div class="item compact" class:selected {...rest}>
    <button type="button" class="opener" aria-pressed={selected} aria-label={`${item.chip}: ${item.title}${doing ? `. ${doing}` : ''}`} onclick={ondetails}>{@render head(false)}{#if step}{@render stages()}{:else if doing}<span class="why">{doing}</span>{/if}</button>
    {#if !step}{@render stages()}{/if}
    {@render yoloLine()}
  </div>
{:else if layout === 'row'}
  <div class="holder" bind:clientWidth={holderWidth}>
    {#if wide}
      <article class="row" {...rest}>
        <span class="chipcell"><span class="chip {tone}">{item.chip}</span></span>
        <div class="text">
          <div class="what"><h3 class="title">{item.title}</h3>{" "}<span class="where" title={item.objective}>· Factory · {short(item.objective)}</span></div>
          {#if item.orchestrator}<span class="orch"><AgentControl name={item.orchestrator} client={item.orchestratorClient} /></span>{/if}
          {@render why()}
          {@render yoloLine()}
          {#if asks}{@render approval()}{/if}
        </div>
        <div class="stagecell">{@render stages('dots')}</div>
        <div class="buttons end" data-floating-clearance="avoid">{@render buttons(false)}</div>
      </article>
    {:else}
      {@render card(pipeline === 'dots' ? 'labelled' : pipeline)}
    {/if}
  </div>
{:else}
  {@render card(pipeline)}
{/if}

<style>
  .item{display:grid;grid-template-columns:minmax(0,1fr);gap:8px;min-width:0;box-sizing:border-box;padding:14px 16px;border:1px solid var(--line);border-radius:10px;background:var(--card);color:var(--ink);font:inherit;text-align:left}
  .item.compact{width:100%;padding:12px 14px}
  .item.compact .opener{display:grid;gap:8px;width:100%;min-width:0;padding:0;border:0;background:none;color:inherit;font:inherit;text-align:left;cursor:pointer}
  .item.compact .opener:focus-visible{outline:2px solid var(--accent);outline-offset:2px;border-radius:6px}
  .item.compact:hover{border-color:var(--line-strong)}
  .item.compact.selected{border-color:var(--accent);box-shadow:0 0 0 1px var(--accent)}
  .item.compact:focus-visible{outline:2px solid var(--accent);outline-offset:2px}
  .holder{container-type:inline-size;min-width:0}
  .row{display:grid;grid-template-columns:var(--col-chip,124px) minmax(0,1fr) var(--col-stages,180px) var(--col-actions,248px);grid-template-areas:'chip text stages actions';column-gap:16px;align-items:start;min-width:0;box-sizing:border-box;padding:14px 16px;color:var(--ink);text-align:left}
  .chipcell{grid-area:chip;align-self:start}
  .text{grid-area:text;display:grid;gap:4px;min-width:0}
  .stagecell{grid-area:stages;min-width:0}
  .row .buttons{grid-area:actions}
  /* Bottom-aligned, so Details sits level with a filled button that has Recommended above it. */
  .buttons.end{justify-content:flex-end;align-items:flex-end}
  .what{min-width:0;overflow-wrap:anywhere;line-height:1.4}
  .what .title{display:inline}
  .where{color:var(--muted);font-size:0.875rem}
  .orch{display:flex;min-width:0}
  /* Narrower, the chip sits over the title rather than beside it, so the words keep a readable width, and the stages take
     the room under the buttons. */
  @container (max-width:899px){
    .row{grid-template-columns:minmax(0,1fr) var(--col-actions,248px);grid-template-areas:'chip actions' 'text actions' 'text stages';grid-template-rows:auto auto 1fr;row-gap:6px}
  }
  .line{display:flex;flex-wrap:wrap;align-items:center;gap:4px 10px;min-width:0}
  .chip{flex:none;padding:2px 10px;border-radius:999px;border:1px solid var(--line-strong);font-size:0.875rem;font-weight:600;white-space:nowrap}
  .chip.you{border-color:var(--accent);color:var(--accent-text)}
  .chip.good{border-color:var(--good);color:var(--good)}
  .chip.starting{border-color:var(--status-starting);color:var(--status-starting)}
  .chip.bad{border-color:var(--bad);color:var(--bad)}
  .title{min-width:0;margin:0;font:inherit;font-weight:700;overflow-wrap:anywhere}
  .objective,.why{min-width:0;margin:0;color:var(--muted);font-size:0.875rem;line-height:1.4;overflow-wrap:anywhere}
  .objective{display:-webkit-box;-webkit-box-orient:vertical;-webkit-line-clamp:1;line-clamp:1;overflow:hidden}
  .why{color:var(--ink);white-space:pre-line}
  .yolo{display:flex;flex-wrap:wrap;align-items:center;gap:4px 6px;min-width:0;margin:0;color:var(--muted);font-size:0.875rem;line-height:1.4;overflow-wrap:anywhere}
  .yolo strong{color:var(--ink)}.yolo strong.on{color:var(--warn)}
  .yolo .btn{min-height:44px;padding-inline:10px;color:var(--ink);text-decoration:underline;text-underline-offset:3px}
  /* A need that came from something going wrong: a full border and a tint, led by the product's own ! mark. */
  .why.problem{display:flex;gap:10px;align-items:baseline;padding:10px 12px;border:1px solid color-mix(in srgb,var(--bad) 50%,var(--line));border-radius:8px;background:color-mix(in srgb,var(--bad) 8%,var(--card))}
  .mark{flex:none;font-weight:700;color:var(--bad)}
  .activity{min-width:0;margin:0;color:var(--muted);font-size:0.875rem;line-height:1.4}
  .buttons{display:flex;flex-wrap:wrap;align-items:flex-end;gap:8px}
  .buttons .btn{min-height:44px;max-width:100%}
  a.btn{display:inline-flex;align-items:center;text-decoration:none}
  .pair{display:flex;gap:8px;flex:1 0 100%;min-width:0}.pair .btn{flex:1 1 auto;min-width:0}
  .lead{display:grid;gap:2px;min-width:0}
  .rec{font-size:0.875rem;font-weight:600;color:var(--accent-text);line-height:1.3}
  .sr-only{position:absolute;width:1px;height:1px;padding:0;margin:-1px;overflow:hidden;clip:rect(0,0,0,0);white-space:nowrap;border:0}
  /* Details and Open the session are ways to look, not the next step: plain underlined text beside the one filled button. */
  .buttons .btn.quiet{padding-inline:10px;color:var(--ink);text-decoration:underline;text-underline-offset:3px}
  @media (pointer: coarse){.item.compact{min-height:44px}}
</style>
