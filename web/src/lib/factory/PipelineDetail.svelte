<script lang="ts" module>
  import type { Event as ActivityEvent, GafferGoalOverview, GafferOutcome as Outcome, GafferOutcomeSession } from '../api'
  import type { NeedChoice } from '../gafferOutcome'
  import { evidenceLine } from './stops'
  import type { PlanEntry } from '../agentAccounts'
  import type { NeedCard } from '../home'

  type Pair = { record: Outcome; piece: GafferOutcomeSession }
  /** What the detail asks the page to do. Each keeps the name of the page's own handler, or of the dialog it opens. */
  export type DetailActions = {
    choose: (choice: NeedChoice, record: Outcome, piece: GafferOutcomeSession, goal: GafferGoalOverview | undefined) => void
    setDecisions: (record: Outcome, on: boolean) => void
    /** Whether this run's agents ask before they act. Who decides when a stage stops is left as it is. */
    setApprovals: (record: Outcome, on: boolean) => void
    answerApproval: (record: Outcome, approve: boolean) => void
    setYolo: (record: Outcome, on: boolean, allow?: { sessionId: string; permissionId: string }) => void
    mergeMode: (record: Outcome, piece: GafferOutcomeSession, on: boolean) => void
    report: (record: Outcome) => void
    /** Reads the outcome's history afresh, a failed read included. Never takes the entry away. */
    loadHistory: (record: Outcome) => void
    stop: (record: Outcome) => void
    putAway: (record: Outcome, mode: 'archive' | 'delete' | 'restore') => void
    /** Puts one finished pipeline away on its own, or brings it back, leaving the outcome as it is. */
    putPipelineAway: (record: Outcome, piece: GafferOutcomeSession, mode: 'archive' | 'delete' | 'restore') => void
    retry: (record: Outcome, piece: GafferOutcomeSession) => void
    pick: (record: Outcome, title: string, on: boolean) => void
    releasing: (record: Outcome) => void
    deleting: (record: Outcome) => void
    /** Opens the confirmation that deletes one finished pipeline from its outcome. */
    deletingPipeline: (pair: Pair) => void
    adding: (record: Outcome) => void
    /** Copies the outcome's work report, the Markdown an outside agent reads, to the clipboard. */
    copyReport: (record: Outcome, opener?: HTMLElement) => void
    /** Opens the work order dialog on this outcome, to paste what the person's agent wrote back. */
    pasting: (record: Outcome, opener?: HTMLElement) => void
    /** Saves the finished outcome's plan as a private template. */
    savingTemplate: (record: Outcome) => void
    /** Opens a template, from the line that says an outcome was started from it. */
    openTemplate: (id: string) => void
    moving: (pair: Pair) => void
    /** Opens the Tell dialog with no words of Gaffer's in it, as today's Tell the agent… button does. */
    telling: (pair: Pair) => void
    sending: (pair: Pair) => void
    merging: (pair: Pair) => void
    managing: (goal: GafferGoalOverview) => void
    /** A delivery decision, evidence, criteria or stage was recorded: the page reads the outcomes again, and takes a
     *  fresh outcome it is handed without waiting for that read. */
    changed: (outcome?: Outcome) => void | Promise<void>
  }
  /** The page's pure helpers, under their own names. */
  export type DetailHelpers = {
    crew: (piece: GafferOutcomeSession, record: Outcome) => string
    planFor: (record: Outcome, piece: GafferOutcomeSession) => PlanEntry[]
    sessionHref: (record: Outcome, id: string) => string
    when: (at: number) => string
    usable: (choice: NeedChoice, piece: GafferOutcomeSession) => boolean
    mergesByItself: (record: Outcome, piece: GafferOutcomeSession) => boolean
    /** Why the outcome cannot be put on YOLO; empty when it can. */
    yoloWhy: (record: Outcome) => string
    /** What its project's setting says of YOLO; empty when it allows it. */
    noYolo: (record: Outcome) => string
    /** Whether a stopped pipeline would only be refused on YOLO again, and can go on asking the person instead. */
    askMe: (record: Outcome, piece: GafferOutcomeSession) => boolean
    pipelineOf: (event: ActivityEvent) => string
    /** The project's delivery policy as the page last read it, as one text to compare. */
    policyOf: (record: Outcome) => string | undefined
  }
  /** An outcome's history as the page reads it when asked. */
  export type HistoryEntry = { events: ActivityEvent[]; error: string; loading: boolean }
</script>

<script lang="ts">
  // One pipeline, all of it: where it stands, what waits on the person, the facts of the stage they pick, the rest in
  // rows that open, and one bar of what can be done. Every action is the page's own; this only draws and asks.
  import { tick, type Snippet } from 'svelte'
  import { changedAfterAccept, DEFAULT_STAGES, GOAL_ACCESS_NOTE, MAX_STAGE_DECISIONS, agentActivity, agentTokensText, ago, contextLeft, decisionText, mergeHeld, outcomeAgentUsage, outcomeFinished, outcomeUsage, pipelineAgentUsage, pipelineFinished, pipelineStatus, pipelineUsage, runMode, runModeLabel, sessionLost, stageChoice, stageOnYolo, stillYours, stageKey, stageLabel, timeLeft, tokensText } from '../gafferOutcome'
  import { chatToolName, type SessionStart } from '../terminal/api'
  import { effortWord } from '../catalogue'
  import { sourceLabel } from '../clineSource'
  import { eventLabel } from '../events'
  import { checkLabel, checkTone, safeInsightURL } from '../sessionInsights'
  import { ensurePullInsight, sessionInsights } from '../sessions/insightStore'
  import GafferProse from '../GafferProse.svelte'
  import SkillBuddy from '../SkillBuddy.svelte'
  import PlanMeters from '../PlanMeters.svelte'
  import Approval from '../shell/Approval.svelte'
  import StagePipeline from './StagePipeline.svelte'
  import StagePanel from './StagePanel.svelte'
  import PipelineStart from './PipelineStart.svelte'
  import StartSaid from '../terminal/StartSaid.svelte'
  import { cameBackWhy } from './delivery'
  import { issueChanged, issueUrl } from './issues'
  import DeliveryFigures from './DeliveryFigures.svelte'
  import DeliveryReview from './DeliveryReview.svelte'
  import TemplateLine from './TemplateLine.svelte'
  import { canSaveAsTemplate } from './templates'
  import { ciRun, ciWord, gafferFixes, pullLink } from './githubFacts'
  import { askMeNote as noteOf, type FactoryItem } from './factoryList'

  let { record, piece, item, issueWhat, start, goal, goals, busy, reporting, copying = '', clock, planClock, timeline, ticked, expanded = $bindable(), narrow = false, reviewShown = false, removeMode = 'archive', position, permission, onanswered, actions, helpers, onback, onprev, onnext }: {
    record: Outcome
    piece: GafferOutcomeSession
    item: FactoryItem
    /** How the GitHub issue it was started from has changed since. */
    issueWhat?: string[]
    /** How far its start is, for one that has steps to show. */
    start?: SessionStart
    goal: GafferGoalOverview | undefined
    goals: ReadonlyMap<string, GafferGoalOverview>
    busy: boolean
    reporting: string
    /** The outcome whose work report is being read to copy, while that read is under way. */
    copying?: string
    clock: number
    planClock: number
    timeline: HistoryEntry | undefined
    ticked: string[]
    expanded: Record<string, boolean>
    narrow?: boolean
    /** The address or a button asked for the delivery review: it is read at once. */
    reviewShown?: boolean
    /** The account's default for putting a finished outcome away: that entry comes first in the menu. */
    removeMode?: 'archive' | 'delete'
    position?: { at: number; of: number }
    /** The tool approval the pipeline's session holds, answered at the head of the bar as on the waiting card. */
    permission?: NonNullable<NeedCard['approval']>
    onanswered?: () => void | Promise<void>
    actions: DetailActions
    helpers: DetailHelpers
    onback?: () => void
    onprev?: () => void
    onnext?: () => void
  } = $props()

  const uid = $props.id()
  // What a finished pipeline took is read only once its section is open.
  let usageOpen = $state(false)
  // The delivery's two decisions, given by its review while one is waited for.
  let decision = $state<Snippet>()
  // A pipeline that has just had its last criterion removed keeps its card for this visit, so the notice and the focus have somewhere to be.
  let hadCriteria = $state(false)
  $effect(() => { if (piece.criteria?.length) hadCriteria = true })
  const nodes = $derived(item.nodes)
  const status = $derived(pipelineStatus(piece, !!goal?.attention))
  const lost = $derived(sessionLost(piece))
  const alive = $derived(piece.sessionState !== 'ended' && piece.sessionState !== 'gone')
  const finished = $derived(outcomeFinished(record))
  // An archived outcome's pipelines are kept to be read: their only action is Restore, in the menu. A pipeline put
  // away on its own is read the same way, and restored from the bar or the menu.
  const archived = $derived(!!record.archivedAt)
  const pipelineArchived = $derived(!!piece.archivedAt)
  const locked = $derived(archived || pipelineArchived)
  // Allow once and Deny, when the item is an approval and the session holds one on record.
  const asking = $derived(!locked && (item.kind === 'approval' || item.kind === 'unwatched') && !!permission && !!piece.sessionId)
  const taken = $derived(record.decisions ?? [])
  // An agent outside reet runs this outcome in Gaffer's place: its name, and what it did here as the history records it.
  const controller = $derived(record.controllerId ? record.controllerName || 'Your agent' : '')
  const takeControl = () => actions.choose({ id: 'control', label: 'Take control…' }, record, piece, goal)
  const detailOf = (event: ActivityEvent): { connection?: string } => { try { return JSON.parse(event.detail ?? '{}') ?? {} } catch { return {} } }
  const agentDid = $derived(controller && timeline ? timeline.events.filter(event => event.source === 'mcp' && detailOf(event).connection === controller) : [])
  const inHand = $derived(piece.stages?.[piece.stage ?? 0])
  const last = $derived((piece.stage ?? 0) >= nodes.length - 1)
  // The run's mode, and each stage's: its own where the person gave it one, else the run's.
  const mode = $derived(runMode(record))
  const stageYolo = $derived((piece.stages ?? []).map(stage => stageOnYolo(record, stage)))
  const ownModes = $derived((piece.stages ?? []).filter(stage => stage.stageMode).length)
  const hasMerge = $derived(nodes.some(node => node.kind === 'merge'))
  const auto = $derived(helpers.mergesByItself(record, piece))
  const mergeText = $derived(auto ? 'By itself when green' : piece.mergeApproved ? 'You approved it' : 'Waits for you')
  const mergeOpen = $derived(hasMerge && !piece.mergeApproved && !['done', 'ready_to_merge', 'unfollowed', 'cancelled', 'failed'].includes(piece.state))
  // Why YOLO cannot be chosen, where it cannot.
  const yoloWhy = $derived(helpers.noYolo(record) || (controller ? `Take control first: ${controller} decides on this run.` : helpers.yoloWhy(record)))
  // Only what the page has read for certain holds back a yes to YOLO that was asked for: its project's rule, and the
  // setting that came with the outcomes. Where that is not known the server answers.
  const approveWhy = $derived(helpers.noYolo(record))
  const tone = $derived(item.section === 'waiting' ? 'you' : item.kind === 'starting' ? 'starting' : item.kind === 'running' || item.kind === 'controller' ? 'good' : 'plain')

  // A pipeline on its way to its first session has its start above everything else. It goes by itself once that is there,
  // and must not take the keyboard's place on the page with it.
  const begins = $derived(!locked && (item.kind === 'starting' || !!start))
  let band = $state<HTMLElement>(), heading = $state<HTMLElement>()
  $effect.pre(() => {
    void [begins, item.section]
    const held = document.activeElement
    if (!band?.contains(held)) return
    void tick().then(() => { if (!held?.isConnected && document.activeElement === document.body) heading?.focus({ preventScroll: true }) })
  })

  // GitHub is read from the session in hand, whose folder and branch the whole pipeline shares. The store keeps one
  // observation per session, so every surface asking about this pipeline shares it.
  const github = $derived(piece.sessionId ? $sessionInsights[piece.sessionId]?.github : undefined)
  const pull = $derived(github?.pull)
  const pullURL = $derived(safeInsightURL(pull?.url))
  const result = $derived(item.section === 'finished' || item.kind === 'failed' || item.kind === 'unavailable' || item.kind === 'held' ? pullLink(pull?.url ?? piece.pullUrl, (piece.stages ?? []).map(stage => stage.summary)) : undefined)
  const checks = $derived(pull?.checks ?? [])
  const checksWord = $derived(ciWord(checks))
  const ciClock = $derived(ciRun(checks, clock))
  const fixes = $derived(gafferFixes(record.decisions, piece.key))
  const readAt = $derived(github?.checkedAt ? helpers.when(github.checkedAt) : '')
  $effect(() => {
    const id = piece.sessionId
    if (!id || record.archivedAt) return
    void ensurePullInsight(id, alive)
  })

  // The stage the person picked, for this pipeline only: another pipeline starts on its stage in hand.
  let chosen = $state<{ id: string; index: number } | null>(null)
  // A stage opened to show and change its agent, model and effort, from the stages line.
  let stagePanel = $state(false)
  const selected = $derived(chosen?.id === item.id ? chosen.index : item.at)
  const node = $derived(selected >= 0 ? nodes[selected] : undefined)
  const here = $derived(!node || (selected === item.at && node.state !== 'done'))
  const agentLine = (n: NonNullable<typeof node>) => `${chatToolName(n.tool)}${n.model ? ` · ${n.model}` : ''}${n.source ? ` · ${sourceLabel(n.source)}` : ''}${n.effort ? ` · ${effortWord(n.effort)} effort` : ''}${n.effortNotOffered ? `${n.effort ? '' : " · agent's default effort"} (${effortWord(n.effortNotOffered)} is not offered)` : ''}`

  // Gaffer's latest review sits with what waits when it is why the pipeline waits, and with the stage otherwise.
  const usageLimited = $derived(!lost && !!goal?.workerUsageLimited)
  const reviewWaits = $derived(item.section === 'waiting' && !usageLimited && !lost && status.label === 'Needs you' && !!goal)
  const used = $derived(inHand?.decided ?? 0)
  // A decision Gaffer could not take, or chose to leave, keeps this stop with the person; saying it is deciding would be
  // a promise nothing is going to keep.
  const leftToYou = $derived(used > 0 && taken.some(d => d.failed && d.key === piece.key && !!inHand && d.stage === stageKey(inHand)))
  const gafferNote = $derived(locked || !record.automation || item.kind === 'merge' || item.kind === 'held' || item.kind === 'delivery' || usageLimited ? '' : goal?.goal.note === GOAL_ACCESS_NOTE ? 'Only you can allow this again. Have Gaffer look again asks first.' : leftToYou ? 'Gaffer left this one to you. See what it decided, below.' : goal?.goal.waitingOnWorker ? (used >= MAX_STAGE_DECISIONS ? '' : 'If the agent is asking a multiple-choice question and nothing else, Gaffer answers it. You can still answer first.') : used >= MAX_STAGE_DECISIONS ? `Gaffer has taken its ${MAX_STAGE_DECISIONS} decisions on this stage, so this one is yours.` : 'Gaffer is deciding this. You can still choose first.')

  // Its project or Settings does not allow the YOLO it would start on again. With no stages the mode to change is the whole run's.
  const askMe = $derived(item.kind !== 'unavailable' && helpers.askMe(record, piece))
  const askMeNote = $derived(askMe ? noteOf(piece) : '')

  // One bar: the choices of what waits, then the buttons a pipeline has today, each only once. A choice and a button
  // that do the same thing share a key. Opening the session is a link (`href`).
  type Entry = { key: string; label: string; primary?: boolean; recommended?: boolean; href?: string; note?: string; run: () => void }
  const bar = $derived.by(() => {
    const out: Entry[] = [], does = new Set<string>()
    if (archived) return out
    if (pipelineArchived) {
      out.push({ key: 'pipeline-restore', label: 'Restore pipeline', primary: true, run: () => actions.putPipelineAway(record, piece, 'restore') })
      return out
    }
    if (item.section === 'waiting' && item.need) for (const choice of item.need.choices) {
      // Stopping the outcome is in its menu. Opening the session is in the head, and in the bar too only when it is the
      // choice to take (Gaffer advised it, or it is the only one); with an approval on record, Allow and Deny answer instead.
      // Running a stuck stage again is offered in the card above, with what it does: the bar keeps to one line of four.
      // The controller prompt is a link where the card says why the pipeline waits.
      // The delivery's own decisions take the place of the way to its review.
      if (choice.id === 'review' && decision) continue
      if (choice.id === 'stop' || choice.id === 'controller-prompt' || (choice.id === 'open' && !choice.primary) || (choice.id === 'restart' && !choice.primary) || (choice.id === 'answer' && asking)) continue
      if (lost ? choice.id === 'move' && !(nodes.length && piece.conversationId) : !helpers.usable(choice, piece)) continue
      does.add(choice.id)
      const href = (choice.id === 'open' || choice.id === 'answer') && piece.sessionId ? helpers.sessionHref(record, piece.sessionId) : undefined
      out.push({ key: choice.id, label: choice.label, primary: choice.primary, recommended: choice.recommended, href, run: () => actions.choose(choice, record, piece, goal) })
    }
    const add = (entry: Entry) => { if (!does.has(entry.key)) { does.add(entry.key); out.push(entry) } }
    if (piece.state === 'ready_to_merge') add({ key: 'merge', label: 'Approve merge', run: () => actions.merging({ record, piece }) })
    if (!usageLimited && piece.sessionId && piece.conversationId && alive && !goal?.goal.waitingOnWorker && ['following', 'unfollowed', 'ready_to_merge'].includes(piece.state)) add({ key: 'tell', label: 'Tell the agent…', run: () => actions.telling({ record, piece }) })
    if (!usageLimited && nodes.length && !lost && (['following', 'ready_to_merge', 'done', 'unfollowed'].includes(piece.state) || mergeHeld(record, piece))) add({ key: 'send', label: 'Send back…', run: () => actions.sending({ record, piece }) })
    if (!usageLimited && piece.state === 'following' && nodes.length && piece.conversationId) add({ key: 'move', label: last ? 'Finish this stage' : 'Move to next stage', run: () => actions.moving({ record, piece }) })
    // A launch reet could not confirm is checked first: Try again is offered once the machine has said what became of it.
    if (item.kind === 'uncertain') add({ key: 'check-launch', label: 'Check the machine', primary: true, run: () => actions.choose({ id: 'check-launch', label: 'Check the machine' }, record, piece, goal) })
    else if (item.kind !== 'unwatched' && item.kind !== 'unavailable' && ['failed', 'unfollowed', 'cancelled'].includes(piece.state)) {
      if (askMe) add({ key: 'ask-me', label: 'Continue on Ask me', primary: true, note: askMeNote, run: () => actions.choose({ id: 'ask-me', label: 'Continue on Ask me' }, record, piece, goal) })
      add({ key: 'restart', label: 'Try again', primary: item.kind === 'failed' && !askMe, run: () => actions.retry(record, piece) })
    }
    // One that waits is the person's to settle: started without the pipeline or the plan it waits for, moved to the front of the line,
    // or stopped, which is offered only while none of its work has begun.
    const queue = (id: 'start-anyway' | 'start-next' | 'stop-waiting', label: string) => add({ key: id, label, run: () => actions.choose({ id, label }, record, piece, goal) })
    if (piece.state === 'waiting' && (piece.place === 'after' || piece.place === 'plan')) queue('start-anyway', 'Start it anyway')
    if (piece.state === 'waiting' && piece.place === 'waiting') queue('start-next', 'Start next')
    if (piece.state === 'waiting' && (piece.place === 'after' || (piece.place === 'waiting' || piece.place === 'plan') && !piece.workDir && !piece.stage)) queue('stop-waiting', 'Stop it')
    // A finished outcome needs nothing from the line, so the one thing to do next is to put it away. The account's
    // default comes first, and Delete asks first in its own dialog.
    if (finished) {
      if (canSaveAsTemplate(record)) add({ key: 'template', label: 'Save as template…', run: () => actions.savingTemplate(record) })
      const archive = { key: 'putaway-archive', label: 'Archive outcome', primary: item.kind !== 'unwatched' && item.kind !== 'failed' && !askMe, run: () => actions.putAway(record, 'archive') }
      const remove = { key: 'putaway-delete', label: 'Delete outcome…', run: () => actions.deleting(record) }
      if (removeMode === 'delete') { add(remove); add(archive) } else { add(archive); add(remove) }
    } else if (pipelineFinished(piece)) {
      // Its outcome is still on the line, so this pipeline is put away on its own.
      const archive = { key: 'pipeline-archive', label: 'Archive pipeline', primary: item.kind !== 'unwatched' && item.kind !== 'failed' && !askMe, run: () => actions.putPipelineAway(record, piece, 'archive') }
      const remove = { key: 'pipeline-delete', label: 'Delete pipeline…', run: () => actions.deletingPipeline({ record, piece }) }
      if (removeMode === 'delete') { add(remove); add(archive) } else { add(archive); add(remove) }
    }
    return out
  })
  // The way out of a session that is still open but stuck, offered where the card says why the stage waits.
  const stuckRestart = $derived(locked || item.section !== 'waiting' ? undefined : item.need?.choices.find(choice => choice.id === 'restart' && !choice.primary))
  // A goal's limits are opened from Usage and budget, unless the bar already offers a new budget.
  const goalButton = $derived(!!goal && !locked && !bar.some(entry => entry.key === 'budget'))

  // The headlines the closed rows show.
  const proposals = $derived(record.report?.proposals ?? [])
  const chosenCount = $derived(proposals.filter(p => ticked.includes(p.title)).length)
  const reportLine = $derived(proposals.length ? `${proposals.length} ${proposals.length === 1 ? 'pipeline' : 'pipelines'} proposed` : record.report ? `written ${helpers.when(record.report.at)}` : 'Not asked for yet')
  const usageLine = $derived(`Gaffer ${tokensText(pipelineUsage(piece, goal?.goal))} · agents ${agentTokensText(pipelineAgentUsage(piece))}`)
  const decidedLine = $derived(controller ? (!timeline ? 'Open to read' : timeline.loading ? 'Reading…' : timeline.error ? 'Could not be read' : agentDid.length ? `${agentDid.length} ${agentDid.length === 1 ? 'action' : 'actions'} · last ${ago(agentDid[0].at, clock)} ago` : 'Nothing yet') : taken.length ? `${taken.length} ${taken.length === 1 ? 'decision' : 'decisions'}` : 'Nothing yet')
  const historyLine = $derived(!timeline ? 'Open to read' : timeline.loading ? 'Reading…' : timeline.error ? 'Could not be read' : !timeline.events.length ? 'Nothing recorded yet' : `${timeline.events.length} ${timeline.events.length === 1 ? 'event' : 'events'} · last ${ago(timeline.events[0].at, clock)} ago`)
  const settingsLine = $derived([runModeLabel(record), controller ? `${controller} decides` : record.automation ? 'Gaffer decides' : 'You decide', ...(hasMerge ? [auto ? 'merges by itself' : 'merge waits for you'] : [])].join(' · '))
  const totals = $derived(outcomeUsage(record.sessions.map(p => pipelineUsage(p, p.conversationId ? goals.get(p.conversationId)?.goal : undefined)), record.report))
  const agents = $derived(outcomeAgentUsage(record.sessions))

  let menu = $state<HTMLDetailsElement>(), menuButton = $state<HTMLElement>()
  const fromMenu = (run: () => void) => { if (menu) menu.open = false; run() }
  // The menu closes on Escape and on a press outside it, and the focus goes back to its button (unless the press was on
  // something that takes the focus itself).
  // After a press the browser moves the focus itself once the press is handled, so the focus is given back after that.
  function closeMenu(refocus: boolean) { if (!menu?.open) return; menu.open = false; if (refocus) setTimeout(() => menuButton?.focus({ preventScroll: true })) }
  $effect(() => {
    const key = (event: KeyboardEvent) => { if (event.key === 'Escape' && menu?.open) { event.preventDefault(); closeMenu(true) } }
    const press = (event: PointerEvent) => {
      const target = event.target as Element | null
      if (!menu?.open || !target || menu.contains(target)) return
      closeMenu(!target.closest('a[href],button,input,select,textarea,summary,label'))
    }
    document.addEventListener('keydown', key); document.addEventListener('pointerdown', press, true)
    return () => { document.removeEventListener('keydown', key); document.removeEventListener('pointerdown', press, true) }
  })
  // The round trip with an outside agent: its report out, its work order back in. A work order adds to a running
  // outcome only, as the add request allows; the report of a finished one can still be copied.
  let copyButton = $state<HTMLButtonElement>(), pasteButton = $state<HTMLButtonElement>()
  const canPaste = $derived(!locked && !finished && record.state !== 'stopped')
  // The objective is a sentence; before " · pipeline n of m" its closing full stop goes.
  const objective = $derived(record.objective.trim().replace(/\.+$/, ''))
  // A long objective would push the pipeline's own name down the pane: it is cut at a word until asked for.
  const OBJECTIVE_SHOWN = 160
  const objectiveLong = $derived(objective.length > OBJECTIVE_SHOWN + 40)
  const objectiveWhole = $derived(!!expanded[`objective-${record.id}`])
  const objectiveText = $derived(objectiveLong && !objectiveWhole ? `${objective.slice(0, OBJECTIVE_SHOWN).replace(/\s+\S*$/, '')}…` : objective)
</script>

{#snippet review(text: string, key: string)}{@const whole = expanded[key]}
  <div class="report"><p class="eyebrow">Gaffer’s latest review</p><div class="prose-clamp" class:open={whole}><GafferProse {text}/></div>{#if text.length > 280}<button class="inline" type="button" aria-expanded={!!whole} onclick={() => expanded = { ...expanded, [key]: !whole }}>{whole ? 'Show less' : 'Read all of it'}</button>{/if}</div>
{/snippet}

<section class="detail" aria-labelledby={`${uid}-title`}>
  {#if narrow}<nav class="back-bar" aria-label="Waiting items">
    <button class="btn quiet" type="button" onclick={() => onback?.()}>‹ Factory</button>
    {#if position}<span class="place">{position.at} of {position.of} waiting for you</span>
      <button class="btn step" type="button" aria-label="Previous waiting item" disabled={position.at <= 1} onclick={() => onprev?.()}>‹</button>
      <button class="btn step" type="button" aria-label="Next waiting item" disabled={position.at >= position.of} onclick={() => onnext?.()}>›</button>{/if}
  </nav>{/if}

  <header class="head">
    <div class="title">
      <p class="eyebrow">{objectiveText}{item.of > 1 ? ` · pipeline ${item.index} of ${item.of}` : ''}{#if objectiveLong}{' '}<button class="inline" type="button" aria-expanded={objectiveWhole} onclick={() => expanded = { ...expanded, [`objective-${record.id}`]: !objectiveWhole }}>{objectiveWhole ? 'Show less' : 'Read all of it'}</button>{/if}</p>
      <div class="name"><h2 id={`${uid}-title`} tabindex="-1" bind:this={heading}>{piece.title}</h2><span class="chip {tone}">{item.chip}</span></div>
      <p class="meta">{record.projectName || 'Project'} · started {helpers.when(record.createdAt)}{#if record.state === 'starting'}{' · '}<span class="live">the controller is starting sessions</span>{:else if record.state === 'stopped'}{' · '}stopped{/if}{#if record.archivedAt}{' · '}archived {helpers.when(record.archivedAt)}{:else if piece.archivedAt}{' · '}archived {helpers.when(piece.archivedAt)}{/if}</p>
      {#if controller}<p class="controller">Controlled by <strong>{controller}</strong>{record.controllerClient ? ` (${record.controllerClient})` : ''} · {record.controllerSeenAt ? `last acted ${ago(record.controllerSeenAt, clock)} ago` : 'has not acted yet'}{#if !locked}{' '}<button class="inline" type="button" disabled={busy} onclick={takeControl}>Take control</button>{/if}</p>{/if}
      {#if controller && record.approvalAsk && !locked}<div class="ask" role="group" aria-label={`${controller} asks you to approve YOLO`}><p><strong>{controller}</strong> asks to put this run on YOLO: {record.approvalAsk.reason}</p><p class="hint">Its agents then act without asking you. {controller} keeps deciding when a stage stops.</p>{#if approveWhy}<p id={`${uid}-approve-why`}>{approveWhy}</p>{/if}<div class="row"><button class="btn primary" type="button" disabled={busy || !!approveWhy} aria-describedby={approveWhy ? `${uid}-approve-why` : undefined} onclick={() => actions.answerApproval(record, true)}>Approve YOLO</button><button class="btn" type="button" disabled={busy} onclick={() => actions.answerApproval(record, false)}>Decline</button></div></div>{/if}
      {#if record.templateId && record.templateVersion}{#key record.templateId + record.templateVersion}<TemplateLine id={record.templateId} version={record.templateVersion} name={record.templateName} onopen={actions.openTemplate}/>{/key}{/if}
      {#if record.issue}<p class="issue">From GitHub issue <a href={issueUrl(record.issue.repo, record.issue.number)} target="_blank" rel="noopener">#{record.issue.number} {record.issue.title}<span class="sr-only"> (opens GitHub in a new tab)</span></a>.{#if issueWhat?.length}{' '}<strong>! It {issueChanged(issueWhat)}</strong>{/if}</p>{/if}
    </div>
    <div class="head-actions">
      {#if piece.sessionId && piece.sessionState !== 'gone'}<a class="btn quiet" href={helpers.sessionHref(record, piece.sessionId)}>{alive ? 'Open session' : 'Read the ended session'}</a>{/if}
      <details class="menu" bind:this={menu}>
        <!-- Said outright: not every reader of the page, a test runner among them, takes a summary to be a button. -->
        <!-- svelte-ignore a11y_no_redundant_roles -->
        <summary class="btn quiet" role="button" aria-label="More for this outcome" bind:this={menuButton}>⋯</summary>
        <ul>
          {#if record.archivedAt}<li><button type="button" disabled={busy} onclick={() => fromMenu(() => actions.putAway(record, 'restore'))}>Restore</button></li>
          {:else if pipelineArchived}<li><button type="button" disabled={busy} onclick={() => fromMenu(() => actions.putPipelineAway(record, piece, 'restore'))}>Restore pipeline</button></li>
          {:else}
            <li><button type="button" aria-busy={copying === record.id} onclick={() => { closeMenu(true); actions.copyReport(record, menuButton) }}>{copying === record.id ? 'Copying…' : 'Copy for your agent'}</button></li>
            {#if controller}<li><button type="button" disabled={busy} onclick={() => fromMenu(takeControl)}>Take control…</button></li>{/if}
            {#if record.state === 'starting'}<li><button type="button" disabled={busy} onclick={() => fromMenu(() => actions.stop(record))}>Stop starting sessions</button></li>{/if}
            {#if !finished}<li><button type="button" disabled={busy} onclick={() => fromMenu(() => actions.releasing(record))}>Stop following</button></li>
            {:else}{#snippet archive()}<li><button type="button" disabled={busy} onclick={() => fromMenu(() => actions.putAway(record, 'archive'))}>Archive outcome</button></li>{/snippet}
              {#snippet remove()}<li><button class="danger" type="button" disabled={busy} onclick={() => fromMenu(() => actions.deleting(record))}>Delete outcome…</button></li>{/snippet}
              {#if removeMode === 'delete'}{@render remove()}{@render archive()}{:else}{@render archive()}{@render remove()}{/if}{/if}
          {/if}
        </ul>
      </details>
    </div>
  </header>

  <StagePipeline {nodes} at={item.at} size="labelled" waiting={item.section === 'waiting'} {selected} yolo={stageYolo} onselect={index => { chosen = { id: item.id, index }; stagePanel = true }} label={`Choose a stage of ${piece.title}`}/>
  <!-- One for as long as the pipeline is chosen: the band is drawn anew when its start fails or is tried again. -->
  <StartSaid start={locked ? undefined : start}/>
  {#snippet firstSteps()}{#if begins}<div class="first-steps" bind:this={band}>
    <PipelineStart {piece} stage={nodes[item.at]?.label ?? piece.title} agent={chatToolName(inHand?.tool ?? record.tool)} later={nodes.length > 1 && !!piece.vm && piece.vm.state !== 'failed'} {start} note={item.why} failed={start?.state === 'failed'} {busy} whole={!!expanded[`brief-${item.id}`]} onwhole={whole => expanded = { ...expanded, [`brief-${item.id}`]: whole }} onstop={record.state === 'starting' ? () => actions.stop(record) : undefined}/>
  </div>{/if}{/snippet}
  {#if item.section !== 'waiting'}{@render firstSteps()}{/if}
  <!-- What the person chose at the launch, each changed on its own. It is ticked once it is saved: a choice that still
       asks for a yes, or is refused, leaves the old one ticked. -->
  {#snippet setting(name: string, options: { label: string; on: boolean; off?: boolean; run: () => void }[], hint: string, warn = false)}
    <div class="setting"><p class="setting-name">{name}</p>
      <div class="who" role="radiogroup" aria-label={name}>{#each options as option (option.label)}<label class:on={option.on} class:off={option.off}><input type="radio" name={`${uid}-${name}`} checked={option.on} disabled={busy || option.off} onclick={event => { event.preventDefault(); if (!option.on) option.run() }}/>{option.label}</label>{/each}</div>
      <p class="hint" class:warn>{hint}</p></div>
  {/snippet}
  {#snippet runSettings()}{#if locked || finished}<p class="run-mode">Run mode: <strong class:on={mode !== 'ask'}>{runModeLabel(record)}</strong></p>
  {:else}<div class="run-settings" role="group" aria-label="How this run works">
    {@render setting('Approvals', [
      { label: 'Ask me', on: !record.yolo, run: () => actions.setApprovals(record, false) },
      { label: 'YOLO', on: !!record.yolo, off: !record.yolo && !!yoloWhy, run: () => actions.setApprovals(record, true) },
    ], record.yolo ? 'Agents run commands and change files without asking you.' : yoloWhy || 'Agents ask before they run commands or change files.', !!record.yolo)}
    {#if controller}<div class="setting"><p class="setting-name">When a stage stops</p>
      <p>{controller} decides <button class="inline" type="button" disabled={busy} onclick={takeControl}>Take control</button></p>
      <p class="hint">An agent outside reet runs this outcome in Gaffer’s place, through MCP or the API. Taking control ends that: you choose whether you or Gaffer decide from then on.</p></div>
    {:else}{@render setting('When a stage stops', [
      { label: 'I decide', on: !record.automation, run: () => actions.setDecisions(record, false) },
      { label: 'Gaffer decides', on: !!record.automation, run: () => actions.setDecisions(record, true) },
    ], record.automation ? `Gaffer chooses what happens next, at most ${MAX_STAGE_DECISIONS} times for a stage, and records why. Where you agreed criteria, it also accepts a delivery or sends it back. ${stillYours(!!record.yolo, auto)}` : 'You choose what happens next.')}{/if}
    {#if mergeOpen}{@render setting('Merge', [
      { label: 'Wait for me', on: !auto, run: () => actions.mergeMode(record, piece, false) },
      { label: 'By itself when green', on: auto, run: () => actions.mergeMode(record, piece, true) },
    ], auto ? 'It merges once every check passes, no review thread is open and there are no conflicts.' : 'It stops at Ready to merge until you approve it.')}
    {:else if hasMerge}<div class="setting"><p class="setting-name">Merge</p><p>{mergeText}</p></div>{/if}
    <p class="hint">{record.sessions.length > 1 ? `Approvals and decisions apply to all ${record.sessions.length} pipelines of this run, merge to this one. ` : ''}{ownModes ? `${ownModes} ${ownModes === 1 ? 'stage has its' : 'stages have their'} own mode. ` : ''}Choose a stage to give it its own mode.</p>
  </div>{/if}{/snippet}
  <!-- On a phone what waits for the person is read first, and these follow it. -->
  {#if !narrow || item.section !== 'waiting'}{@render runSettings()}{/if}

  <!-- What waits for the person comes first: on a phone the skill suggestions would push it off the screen. -->
  {#snippet skills()}{#if node && selected >= 0}<SkillBuddy compact={item.section !== 'waiting'} context={{outcomeId: record.id, pipeline: piece.key, stage: selected}} disabled={locked} sessionHref={piece.stages?.[selected]?.sessionId ? helpers.sessionHref(record, piece.stages[selected].sessionId!) : ''}/>{/if}{/snippet}
  {#snippet resultLink(pull: { url: string; label: string })}<a href={pull.url} target="_blank" rel="noopener noreferrer">Open pull request {pull.label}<span class="sr-only">{' '}(opens GitHub in a new tab)</span></a>{/snippet}
  {#if item.section !== 'waiting' && item.why && !begins}<p class="note">{#if item.section === 'working'}<strong>Nothing is needed from you.</strong>{' '}{/if}{item.why}{#if result}{' '}{@render resultLink(result)}{/if}</p>{/if}

  {#if item.section === 'waiting'}<section class="waits" aria-label="What is waiting">
    <p class="waits-head">{usageLimited ? 'Worker usage limit reached' : 'Waiting for you'}</p>
    <p>{item.need?.why ?? item.why}{#if result}{' '}{@render resultLink(result)}{/if}</p>
    {#if item.need?.evidence}<p class="hint">{evidenceLine(item.need.evidence, Date.now())}</p>{/if}
    {#if usageLimited}{@const plan = helpers.planFor(record, piece)}{#if plan.length}<p class="hint">{plan.map(entry => `${chatToolName(entry.tool)} plan: ${entry.plan.detail}`).join(' ')}</p>{/if}{/if}
    {#if reviewWaits && goal?.goal.summary}{@render review(goal.goal.summary, piece.conversationId ?? '')}{/if}
    {#if item.need?.recommend?.by === 'gaffer'}<p class="advice"><strong>Gaffer recommends: {item.need.recommend.label.replace(/…$/, '')}.</strong> {item.need.recommend.why}</p>{/if}
    {#if !usageLimited && goal?.goal.advice?.choice === 'tell' && goal.goal.advice.text}<p class="said">It would say: “{goal.goal.advice.text}”</p>{/if}
    {#if gafferNote}<p class="hint">{gafferNote}</p>{/if}
    {#if !locked && item.need?.choices.some(choice => choice.id === 'controller-prompt')}<p class="hint">To wake {controller} instead, <button class="inline" type="button" onclick={() => actions.choose({ id: 'controller-prompt', label: 'Copy controller prompt' }, record, piece, goal)}>Copy controller prompt</button> and paste it to your agent.</p>{/if}
    {#if stuckRestart}<p class="hint">If its agent is stuck, <button class="inline" type="button" disabled={busy} onclick={() => actions.choose(stuckRestart, record, piece, goal)}>{stuckRestart.label}</button> ends its session and runs the stage again in a new one. It asks first.</p>{/if}
    {#if item.kind === 'delivery'}{@const back = cameBackWhy(piece.note)}{#if back}<p class="said">{back}</p>{/if}<p class="hint">{changedAfterAccept(piece.note) ? 'The work changed after you accepted it, so your acceptance and any merge approval were withdrawn. Review what is there now.' : back ? '' : 'The pipeline’s work is ready to be checked against the criteria you agreed.'} The delivery review is below. Accepting the delivery is not approving the merge.</p>{/if}
    {#if lost}<p class="hint">A new session works in the same folder and branch. Moving on starts the next stage in a session of its own.</p>{/if}
  </section>{@render firstSteps()}{#if narrow}{@render runSettings()}{/if}{@render skills()}{/if}

  {#if piece.criteria?.length || hadCriteria}<DeliveryReview {record} {piece} archived={locked} {reviewShown} policy={helpers.policyOf(record)} when={helpers.when} onchanged={actions.changed} bind:decision/>{/if}

  <section class="stage" aria-label={node ? `${node.label} stage` : 'This pipeline'}>
    <p class="stage-head"><strong>{node ? `${node.label} stage` : 'This pipeline'}</strong>{#if nodes.length > 1}<span class="hint">Pick another stage above to see that one.</span>{/if}</p>
    {#if here}
      <dl class="facts">
        <div><dt>Agent</dt><dd>{helpers.crew(piece, record)}</dd></div>
        {#if piece.state !== 'done' && inHand?.tierHeld}<div><dt>Tier</dt><dd>{inHand.tierHeld}</dd></div>{/if}
        {#if piece.state !== 'done' && inHand?.balanced}<div><dt>{inHand.usageFailover ? 'Usage limit' : 'Balanced'}</dt><dd>{inHand.balanced}</dd></div>{/if}
        {#if piece.state !== 'done'}{@const plan = helpers.planFor(record, piece)}
          {#if plan.length}<div><dt>Plan left</dt><dd><PlanMeters entries={plan} now={planClock} wide /></dd></div>{/if}{/if}
        {#if piece.state === 'following' || piece.state === 'delivery_review' || piece.state === 'ready_to_merge'}{@const applied = stageChoice(piece.stages?.length ? inHand : piece.applied)}
          {#if applied}<div><dt>Applied</dt><dd class:low={applied.tone === 'bad'}><strong>{applied.label}.</strong> {applied.text}</dd></div>{/if}{/if}
        {#if piece.state === 'following'}{@const activity = agentActivity(inHand, clock)}
          {#if inHand?.startedAt}<div><dt>In this stage</dt><dd>{ago(inHand.startedAt, clock)}</dd></div>{/if}
          {#if activity.text}<div><dt>Doing now</dt><dd class:low={activity.quiet}>{activity.text}</dd></div>{/if}{/if}
        {#if goal}<div><dt>Gaffer reviews</dt><dd>{goal.goal.usedReviews} of {goal.goal.maxReviews}</dd></div>{/if}
      </dl>
      {#if !reviewWaits && goal?.goal.summary}{@render review(goal.goal.summary, piece.conversationId ?? '')}{/if}
    {:else if node && node.state === 'done'}
      <dl class="facts">
        <div><dt>Who did it</dt><dd>{node.tier ? `${node.tier} stage · ` : ''}{agentLine(node)}</dd></div>
        <div><dt>How it ended</dt><dd>{node.merged ? 'Done: it was already merged on GitHub' : node.moved ? 'Done: you moved it on' : node.controller ? `Done: ${record.controllerName || 'your agent'} moved it on` : node.auto ? 'Done: Gaffer decided to move on' : 'Done: Gaffer handed it over'}</dd></div>
      </dl>
      {#if node.tierWhy}<p class="handover">{node.tierWhyFrom === 'work-order' ? 'The work order’s reason' : 'Gaffer’s assessment'}: {node.tierWhy}</p>{/if}
      {#if node.tierHeld}<p class="handover">{node.tierHeld}</p>{/if}
      {#if node.balanced}<p class="handover"><strong>{node.usageFailover ? 'Another model took over after a usage limit.' : 'Balanced.'}</strong> {node.balanced}</p>{/if}
      {#if node.choice}<p class="handover" class:low={node.choice.tone === 'bad'}><strong>{node.choice.label}.</strong> {node.choice.text}</p>{/if}
      {#if node.summary}<div class="report"><p class="eyebrow">Handover</p><p>{node.summary}</p></div>{/if}
    {:else if node}
      <p>{node.tier ? `${node.tier} stage · ` : ''}{agentLine(node)} will do this stage.</p>
      {#if node.tierWhy}<p class="handover">{node.tierWhyFrom === 'work-order' ? 'The work order’s reason' : 'Gaffer’s assessment'}: {node.tierWhy}</p>{/if}
      {#if node.tierHeld}<p class="handover">{node.tierHeld}</p>{/if}
    {/if}
  </section>
  {#if item.section !== 'waiting'}{@render skills()}{/if}

  {#if pull}
    <section class="github" aria-label="GitHub">
      <p class="stage-head"><strong>GitHub</strong>{#if readAt}<span class="hint">Read {readAt}</span>{/if}</p>
      <dl class="facts">
        <div><dt>Pull request</dt><dd>{#if pullURL}<a href={pullURL} target="_blank" rel="noopener noreferrer">#{pull.number}</a>{:else}#{pull.number}{/if} · {pull.state.toLowerCase()}{#if pull.draft} · draft{/if}{#if pull.title} <span class="split">{pull.title}</span>{/if}</dd></div>
        <div><dt>CI</dt><dd>{checksWord}</dd></div>
        <div><dt>CI run time</dt><dd class:low={ciClock.tone === 'warn'}>{ciClock.text}</dd></div>
        <div><dt>Gaffer fixes</dt><dd class:low={fixes.count > 0}>{fixes.count ? `${fixes.count} ${fixes.count === 1 ? 'fix' : 'fixes'}${fixes.stages.length ? ` · ${fixes.stages.map(stageLabel).join(', ')}` : ''}` : 'None'}</dd></div>
      </dl>
      {#if checks.length}
        <details class="ci">
          <summary>{checks.length} CI {checks.length === 1 ? 'stage' : 'stages'}</summary>
          <ul aria-label="CI stages">
            {#each checks as check, index (check.name + (check.url ?? '') + index)}
              {@const link = safeInsightURL(check.url)}
              <li><span class="ci-state" data-tone={checkTone(check.state)}>{checkLabel(check.state)}</span>{#if link}<a href={link} target="_blank" rel="noopener noreferrer">{check.name}</a>{:else}<span>{check.name}</span>{/if}</li>
            {/each}
          </ul>
        </details>
      {:else}<p class="hint">No CI checks were reported for this pull request.</p>{/if}
    </section>
  {/if}

  <div class="rows">
    {#if !locked}<div class="row agent" role="group" aria-labelledby={`${uid}-agent`}>
      <span class="label" id={`${uid}-agent`}>Work with your agent</span>
      <div class="agent-actions">
        <button class="btn" type="button" bind:this={copyButton} aria-busy={copying === record.id} onclick={() => actions.copyReport(record, copyButton)}>{copying === record.id ? 'Copying…' : 'Copy for your agent'}</button>
        {#if canPaste}<button class="btn" type="button" bind:this={pasteButton} onclick={() => actions.pasting(record, pasteButton)}>Paste a work order</button>{/if}
      </div>
    </div>{/if}
    <details class="row">
      <summary><span class="label">Gaffer’s report</span><span class="headline">{reportLine}</span></summary>
      <div class="body">
        {#if record.report}
          <p class="eyebrow">Gaffer’s report · {helpers.when(record.report.at)}{record.report.auto ? ' · made by itself when a pipeline finished or stopped' : ''}</p>
          <div class="prose-clamp report-clamp" class:open={expanded[`report-${record.id}`]}><GafferProse text={record.report.text}/></div>
          {#if record.report.text.length > 400}<button class="inline" type="button" aria-expanded={!!expanded[`report-${record.id}`]} onclick={() => expanded = { ...expanded, [`report-${record.id}`]: !expanded[`report-${record.id}`] }}>{expanded[`report-${record.id}`] ? 'Show less' : 'Read all of it'}</button>{/if}
          {#if proposals.length && archived}
            <p class="hint">Gaffer suggested adding {proposals.length === 1 ? 'this pipeline' : 'these pipelines'}. Restore the outcome to add any.</p>
            <ul class="proposals" aria-label="Proposed pipelines">
              {#each proposals as proposal (proposal.title)}<li><span class="proposal"><strong>{proposal.title}</strong>{#if proposal.why}<span class="why">{proposal.why}</span>{/if}<span class="why">{(proposal.stages?.length ? proposal.stages : DEFAULT_STAGES).map(stageLabel).join(' → ')}</span></span></li>{/each}
            </ul>
          {:else if proposals.length}
            <p class="hint">Gaffer suggests adding {proposals.length === 1 ? 'this pipeline' : 'these pipelines'}. Nothing is added or started unless you approve it, and you choose each one’s agent, model and effort then.</p>
            <ul class="proposals" aria-label="Proposed pipelines">
              {#each proposals as proposal (proposal.title)}<li><label><input type="checkbox" checked={ticked.includes(proposal.title)} onchange={event => actions.pick(record, proposal.title, event.currentTarget.checked)}/><span><strong>{proposal.title}</strong>{#if proposal.why}<span class="why">{proposal.why}</span>{/if}<span class="why">{(proposal.stages?.length ? proposal.stages : DEFAULT_STAGES).map(stageLabel).join(' → ')}</span></span></label></li>{/each}
            </ul>
            <div class="actions"><button class="btn primary" type="button" disabled={busy || !chosenCount} onclick={() => actions.adding(record)}>{chosenCount === 1 ? 'Add 1 pipeline' : `Add ${chosenCount} pipelines`}</button></div>
          {/if}
        {/if}
        {#if !record.report && archived}<p class="hint">No report was asked for.</p>{/if}
        {#if !locked}<div class="actions"><button class="btn" type="button" disabled={busy || !!reporting} onclick={() => actions.report(record)}>{reporting === record.id ? 'Gaffer is reporting…' : record.report ? 'Ask Gaffer again' : 'Ask Gaffer for a report'}</button></div>{/if}
      </div>
    </details>

    <details class="row" ontoggle={event => usageOpen = event.currentTarget.open}>
      <summary><span class="label">Usage and budget</span><span class="headline">{usageLine}</span></summary>
      <div class="body">
        {#if usageOpen && piece.state === 'done'}<DeliveryFigures outcome={record.id} pipeline={piece.key} updatedAt={piece.updatedAt}/>{/if}
        <dl class="facts" aria-label="This pipeline">
          {#if goal && goal.goal.state === 'active'}<div><dt>Reviews left</dt><dd>{Math.max(0, goal.goal.maxReviews - goal.goal.usedReviews)} of {goal.goal.maxReviews}</dd></div>
            <div><dt>Time left</dt><dd>{timeLeft(goal.goal.expiresAt, clock)}</dd></div>{/if}
          {#if goal?.goal.lastReviewedAt}<div><dt>Last review</dt><dd>{helpers.when(goal.goal.lastReviewedAt)}</dd></div>{/if}
          <div><dt>Gaffer tokens</dt><dd>{tokensText(pipelineUsage(piece, goal?.goal))}</dd></div>
          <div><dt>Agent tokens</dt><dd>{agentTokensText(pipelineAgentUsage(piece))}</dd></div>
          {#if piece.state === 'following'}{@const room = contextLeft(inHand)}<div><dt>Context left</dt><dd class:low={room.low}>{room.text || 'Not reported'}</dd></div>{/if}
        </dl>
        <dl class="facts totals" aria-label="This outcome so far">
          <div><dt>Pipelines</dt><dd>{record.sessions.length}</dd></div>
          <div><dt>Gaffer reviews</dt><dd>{totals.reviews}</dd></div>
          <div><dt>Gaffer tokens</dt><dd>{tokensText(totals)}</dd></div>
          <div><dt>Agent tokens</dt><dd>{agentTokensText(agents.total)}{#if agents.byAgent.length > 1}{' '}<span class="split">({agents.byAgent.map(entry => `${entry.name ?? chatToolName(entry.tool)} ${agentTokensText({ tokens: entry.tokens, cached: 0, reported: true })}`).join(', ')})</span>{/if}</dd></div>
          <div><dt>Budget per stage</dt><dd>{record.maxReviews} {record.maxReviews === 1 ? 'review' : 'reviews'} · {record.hours} h</dd></div>
        </dl>
        {#if goal && goalButton}{@const g = goal}<div class="actions"><button class="btn" type="button" onclick={() => actions.managing(g)}>{lost || status.label === 'Needs you' ? 'Goal and limits' : 'Review goal'}</button></div>{/if}
      </div>
    </details>

    {#if controller}<!-- Read afresh at every opening, as History is: it is the history's own entries. -->
    <details class="row" ontoggle={event => { if (event.currentTarget.open) actions.loadHistory(record) }}>
      <summary><span class="label">What {controller} did</span><span class="headline">{decidedLine}</span></summary>
      <div class="body">
        {#if timeline}
          {#if timeline.loading}<p role="status">Reading the history…</p>
          {:else if timeline.error}<p role="alert" class="warning">{timeline.error}</p>
          {:else if agentDid.length}<ol class="history" aria-label={`What ${controller} did, newest first`}>{#each agentDid as event (event.id)}{@const title = record.sessions.length > 1 ? record.sessions.find(p => p.key === helpers.pipelineOf(event))?.title : ''}<li><time datetime={new Date(event.at).toISOString()}>{helpers.when(event.at)}</time><span>{eventLabel(event)}{#if title}<span class="why">{title}</span>{/if}</span></li>{/each}</ol>
          {:else}<p class="hint">{controller} has not changed anything on this outcome yet.</p>{/if}
        {/if}
      </div>
    </details>
    {:else}    <details class="row">
      <summary><span class="label">What Gaffer decided</span><span class="headline">{decidedLine}</span></summary>
      <div class="body">
        {#if taken.length}<ol class="taken" aria-label="What Gaffer decided, newest first">{#each [...taken].reverse() as d (`${d.at}-${d.key}`)}{@const words = decisionText(d)}<li class:failed={d.failed}>
          <p class="taken-head"><time datetime={new Date(d.at).toISOString()}>{helpers.when(d.at)}</time><span>{d.title} · {stageLabel(d.stage)}</span></p>
          <p><span class="about">{words.about}.</span> <strong>{words.did}.</strong> {d.why}</p>
          {#if d.text}<p class="said">{d.choice === 'answer' ? d.text : `It told the agent: “${d.text}”`}</p>{/if}
        </li>{/each}</ol>
        {:else}<p class="hint">Gaffer has taken no decision on this outcome.</p>{/if}
      </div>
    </details>{/if}

    <!-- Read afresh at every opening, so a move or a send-back since the last one is there. -->
    <details class="row" ontoggle={event => { if (event.currentTarget.open) actions.loadHistory(record) }}>
      <summary><span class="label">History</span><span class="headline">{historyLine}</span></summary>
      <div class="body">
        {#if timeline}
          <p class="eyebrow">Newest first</p>
          {#if timeline.loading}<p role="status">Reading the history…</p>
          {:else if timeline.error}<p role="alert" class="warning">{timeline.error}</p>
          {:else if !timeline.events.length}<p class="hint">Nothing recorded yet. Moves and stops are recorded from the controller version that added this history.</p>
          {:else}<ol class="history">{#each timeline.events as event (event.id)}{@const title = record.sessions.length > 1 ? record.sessions.find(p => p.key === helpers.pipelineOf(event))?.title : ''}<li><time datetime={new Date(event.at).toISOString()}>{helpers.when(event.at)}</time><span>{eventLabel(event)}{#if title}<span class="why">{title}</span>{/if}</span></li>{/each}</ol>{/if}
        {/if}
      </div>
    </details>

    <details class="row">
      <summary><span class="label">Settings for this outcome</span><span class="headline">{settingsLine}</span></summary>
      <div class="body settings">
        {#if !locked && !finished}<p class="hint">Change approvals, decisions and the merge under the stages, near the top of this page.</p>{/if}
        <dl class="facts">
          <div><dt>Run mode</dt><dd><span class:yolo={mode !== 'ask'}>{runModeLabel(record)}</span>{#if mode === 'partly'}<span class="why"> · agents {record.yolo ? 'act without asking' : 'ask you'}, {record.automation ? 'Gaffer decides' : 'you decide'}</span>{/if}</dd></div>
          {#if hasMerge}<div><dt>Merge</dt><dd>{mergeText}</dd></div>{/if}
          {#if piece.pathwayName}<div><dt>Pathway</dt><dd>{piece.pathwayName}</dd></div>{/if}
          <div><dt>Reports</dt><dd>{record.autoReport ? 'By itself and on request' : 'On request'}</dd></div>
        </dl>
      </div>
    </details>
  </div>

  {#if stagePanel && selected >= 0}
    <StagePanel {record} pipelineKey={piece.key} at={selected} noYolo={helpers.noYolo(record)} inline={!narrow} onchanged={next => actions.changed(next)} onclose={() => (stagePanel = false)} onrestart={() => { stagePanel = false; actions.retry(record, piece) }} />
  {/if}

  {#if bar.length || asking || decision}<div class="bar" role="group" data-floating-clearance="controls" aria-labelledby={`${uid}-ask`}>
    <p class="ask" id={`${uid}-ask`}>What do you want to do?</p>
    {#if asking && permission && piece.sessionId}<Approval sessionId={piece.sessionId} approval={permission} {onanswered} standing onyolo={record.yolo || finished || approveWhy || item.kind === 'unwatched' || inHand?.stageMode ? undefined : () => actions.setYolo(record, true, { sessionId: piece.sessionId!, permissionId: permission.permissionId })} />{/if}
    {@render decision?.()}
    {#if askMeNote}<p class="hint" id={`${uid}-ask-me`}>{askMeNote}</p>{/if}
    {#if bar.length}<div class="choices">{#each bar as entry (entry.key)}
      {#snippet choice()}{#if entry.href}<a class="btn" class:primary={entry.primary} href={entry.href}>{entry.label}{#if entry.recommended}<span class="sr-only">{' '}Recommended</span>{/if}</a>
      {:else}<button class="btn" class:primary={entry.primary} type="button" disabled={busy} aria-describedby={entry.note ? `${uid}-ask-me` : undefined} onclick={entry.run}>{entry.label}{#if entry.recommended}<span class="sr-only">{' '}Recommended</span>{/if}</button>{/if}{/snippet}
      <!-- The recommended choice is marked by a caption above it, which widens nothing, so the choices keep one line. -->
      {#if entry.recommended}<span class="lead"><span class="rec" aria-hidden="true">Recommended</span>{@render choice()}</span>{:else}{@render choice()}{/if}{/each}</div>{/if}
  </div>{/if}
</section>

<style>
  /* A column that fills the pane it is put in, so the bar can rest at the foot of it. The page sets --detail-inset (the
     pane's side padding, which the bar runs across) and --detail-bottom (what covers the foot of the screen). */
  .detail{display:flex;flex-direction:column;gap:16px;min-width:0;min-height:100%;box-sizing:border-box;font-size:14px;line-height:1.5}
  p{margin:0;overflow-wrap:anywhere}
  h2{font:500 1.35rem var(--serif);margin:0;overflow-wrap:anywhere;min-width:0}
  .eyebrow,.meta,.hint,.why{font-size:0.875rem;color:var(--muted)}
  .warning{color:var(--bad)}
  .issue{color:var(--muted)}.issue a,.issue strong{color:var(--ink)}
  .back-bar{display:flex;align-items:center;gap:8px;padding:8px 0;border-bottom:1px solid var(--line)}
  .back-bar .place{margin-left:auto;color:var(--muted);font-size:0.875rem}
  .back-bar .btn{min-height:44px}.back-bar .step{min-width:44px;padding:0 12px}
  .head{display:flex;align-items:flex-start;justify-content:space-between;gap:12px;flex-wrap:wrap}
  .title{display:grid;gap:2px;min-width:0;flex:1 1 280px}
  .name{display:flex;align-items:center;flex-wrap:wrap;gap:6px 12px;min-width:0}
  .live{font-weight:600}
  div.ask{border:1px solid var(--warn);border-radius:8px;padding:12px;margin:8px 0;display:grid;gap:6px}div.ask p{margin:0;overflow-wrap:anywhere}div.ask .row{display:flex;gap:8px;flex-wrap:wrap}
  @media(pointer:coarse){div.ask button{min-height:44px}}
  .controller{font-size:0.875rem;color:var(--muted)}.controller strong{color:var(--ink);font-weight:600}
  .chip{padding:2px 10px;border-radius:999px;border:1px solid var(--line-strong);font-size:0.875rem;font-weight:600;white-space:nowrap}
  .chip.you{border-color:var(--accent);color:var(--accent-text)}.chip.good{border-color:var(--good);color:var(--good)}.chip.starting{border-color:var(--status-starting);color:var(--status-starting)}
  .head-actions{display:flex;align-items:center;gap:8px}
  .head-actions .btn{min-height:44px;text-decoration:none}
  .menu{position:relative}
  .menu summary{list-style:none;min-width:44px;font-weight:600}.menu summary::-webkit-details-marker{display:none}
  .menu ul{position:absolute;right:0;top:calc(100% + 4px);z-index:6;list-style:none;margin:0;padding:6px;min-width:220px;display:grid;gap:2px;border:1px solid var(--line);border-radius:10px;background:var(--card);box-shadow:var(--shadow)}
  .menu ul button{width:100%;min-height:40px;padding:0 12px;border:0;border-radius:6px;background:none;color:var(--ink);font:inherit;text-align:left;cursor:pointer}
  .menu ul button:hover:not(:disabled){background:var(--line-soft)}.menu ul button:disabled{opacity:.5;cursor:default}
  .menu ul button.danger{color:var(--bad)}
  /* On a phone the menu's button sits at the head's right, or at its left once the session link wraps the actions
     onto a line of their own, so a menu hung from either of its edges runs off the screen in the other layout. It
     hangs under the whole head instead, across its width, which is on the screen in both and covers none of its lines. */
  @media(max-width:599px){.head{position:relative}.menu{position:static}.menu ul{left:0;right:0}}
  .waits{display:grid;gap:6px;padding:12px 16px;border-radius:10px;background:var(--tint);border:1px solid var(--accent)}
  .waits-head{font-weight:600}
  .advice{overflow-wrap:anywhere}.said{color:var(--muted);overflow-wrap:anywhere}
  .note{color:var(--ink)}.note a{color:var(--accent-text);font-weight:600;overflow-wrap:anywhere}
  .said{white-space:pre-line}
  .first-steps{display:grid;gap:16px;min-width:0}
  h2:focus{outline:none}h2:focus-visible{outline:2px solid var(--focus);outline-offset:2px}
  .stage{display:grid;gap:10px;padding:12px 16px;border:1px solid var(--line);border-radius:10px;background:var(--card);min-width:0}
  .github{display:grid;gap:10px;padding:12px 16px;border:1px solid var(--line);border-radius:10px;background:var(--card);min-width:0}
  .github a{color:var(--accent-text);font-weight:600}
  .ci{border-top:1px solid var(--line);padding-top:8px}
  .ci summary{display:flex;align-items:center;gap:8px;min-height:32px;cursor:pointer;font-weight:600}
  .ci summary::-webkit-details-marker{display:none}.ci summary{list-style:none}
  .ci summary::before{content:"›";display:inline-block;width:12px;color:var(--muted);transition:transform .15s}
  .ci[open] summary::before{transform:rotate(90deg)}
  .ci ul{list-style:none;margin:4px 0 0;padding:0;display:grid;gap:4px;max-height:260px;overflow:auto}
  .ci li{display:flex;align-items:baseline;gap:10px;min-width:0;padding:4px 0;border-top:1px solid var(--line-soft)}
  .ci li:first-child{border-top:0}
  .ci li a,.ci li>span:last-child{min-width:0;overflow-wrap:anywhere}
  .ci-state{flex:none;min-width:6.5rem;font-size:0.875rem;font-weight:600;color:var(--muted)}
  .ci-state[data-tone="good"]{color:var(--good)}.ci-state[data-tone="warn"]{color:var(--warn)}.ci-state[data-tone="bad"]{color:var(--bad)}
  .stage-head{display:flex;flex-wrap:wrap;align-items:baseline;gap:4px 10px}
  .handover{color:var(--muted);font-size:0.875rem}.handover.low{color:var(--warn);font-weight:600}
  .report{border-left:2px solid var(--line-strong);padding-left:12px;display:grid;gap:4px;justify-items:start}
  .prose-clamp{max-height:6.2em;overflow:hidden;min-width:0;max-width:100%}.prose-clamp.open{max-height:none}.report-clamp{max-height:9em}
  .facts{display:flex;flex-wrap:wrap;gap:8px 24px;margin:0}.facts div{display:grid;gap:0;min-width:0}
  .facts dt{font-size:0.875rem;color:var(--muted)}.facts dd{margin:0;font-variant-numeric:tabular-nums;overflow-wrap:anywhere}
  .facts dd.low{color:var(--warn);font-weight:600}.facts dd .yolo{color:var(--warn);font-weight:600}.split{color:var(--muted)}
  .totals{padding-top:10px;border-top:1px solid var(--line)}
  .rows{border:1px solid var(--line);border-radius:10px;background:var(--card);min-width:0}
  .row+.row{border-top:1px solid var(--line)}
  .row summary{display:flex;align-items:center;flex-wrap:wrap;gap:4px 12px;min-height:44px;padding:4px 16px;cursor:pointer}
  .row summary::before{content:"›";display:inline-block;width:12px;color:var(--muted);transition:transform .15s}
  .row[open] summary::before{transform:rotate(90deg)}
  .row summary::-webkit-details-marker{display:none}.row summary{list-style:none}
  .row .headline{margin-left:auto;color:var(--muted);font-size:0.875rem;overflow-wrap:anywhere}
  .row summary:focus-visible{outline:2px solid var(--focus);outline-offset:-2px}
  /* A row of its own, not a disclosure: the label where the others have theirs, the two actions where their headline is. */
  .agent{display:flex;align-items:center;flex-wrap:wrap;gap:6px 12px;min-height:44px;padding:6px 16px 6px 40px}
  .agent-actions{display:flex;flex-wrap:wrap;gap:8px;margin-left:auto}.agent-actions .btn{min-height:44px}
  @media(max-width:560px){.agent{padding:8px 16px 12px}.agent-actions{margin-left:0;width:100%;flex-wrap:nowrap}.agent-actions .btn{flex:1 1 0;padding-inline:8px}}
  .body{display:grid;gap:10px;padding:4px 16px 14px;min-width:0}
  .actions{display:flex;flex-wrap:wrap;gap:8px}.actions .btn{min-height:44px}
  .proposals{list-style:none;margin:0;padding:0;border:1px solid var(--line);border-radius:12px}.proposals li+li{border-top:1px solid var(--line)}
  .proposals label{display:flex;align-items:flex-start;gap:12px;padding:10px 14px;min-height:44px;cursor:pointer}
  .proposals input{width:20px;height:20px;margin:2px 0 0;flex:none;accent-color:var(--accent)}
  .proposals label>span,.proposals .proposal{display:grid;gap:2px;min-width:0;overflow-wrap:anywhere}.proposals .proposal{padding:10px 14px}
  .taken{list-style:none;margin:0;padding:0;display:grid;gap:8px}
  .taken li{display:grid;gap:4px;padding:8px 10px;border-radius:8px;background:var(--bg);border:1px solid var(--line);overflow-wrap:anywhere}.taken li.failed{border-style:dashed}
  .taken-head{display:flex;flex-wrap:wrap;gap:4px 10px;color:var(--muted)}.taken .about,.taken .said{color:var(--muted)}
  .history{list-style:none;margin:0;padding:0;display:grid;gap:6px;max-height:320px;overflow:auto}
  .history li{display:grid;grid-template-columns:minmax(0,11rem) minmax(0,1fr);gap:12px;font-size:.9375rem}.history time{color:var(--muted)}
  .history .why{display:block}
  .setting{display:grid;gap:6px}.setting-name{font-size:0.875rem;color:var(--muted)}
  /* clip, not hidden: hidden would let a row squeeze the choices narrower than their words, and they would run off the page. */
  .who{display:inline-flex;justify-self:start;border:1px solid var(--line);border-radius:10px;overflow:clip;background:var(--card)}
  .who label{display:flex;align-items:center;gap:8px;min-height:44px;padding:0 14px;font-weight:600;cursor:pointer;color:var(--muted)}
  .who label+label{border-left:1px solid var(--line)}.who label.on{color:var(--ink);background:var(--tint)}.who label.off{cursor:not-allowed;opacity:.6}.who input{margin:0;accent-color:var(--accent)}
  .run-settings{display:flex;flex-wrap:wrap;gap:12px 20px}.run-settings>.setting{flex:1 1 15rem;align-content:start}.run-settings>.hint{flex-basis:100%}@media(min-width:360px){.run-settings label{white-space:nowrap}}.hint.warn{color:var(--warn)}
  .run-mode{display:flex;flex-wrap:wrap;align-items:center;gap:4px 10px;margin:0;font-size:0.875rem;color:var(--muted)}.run-mode strong{color:var(--ink)}.run-mode strong.on{color:var(--warn)}
  .inline{border:0;background:none;padding:0 2px;font:inherit;font-weight:600;color:var(--accent-text);cursor:pointer;min-height:24px;text-decoration:underline}
  .bar{position:sticky;bottom:var(--detail-bottom,0px);z-index:4;display:grid;gap:6px;margin:auto calc(-1 * var(--detail-inset,0px)) 0;padding:12px var(--detail-inset,0px) 16px;border-top:1px solid var(--line);background:var(--card)}
  .ask{font-size:0.875rem;color:var(--muted)}
  .choices{display:flex;flex-wrap:wrap;align-items:flex-end;gap:8px 6px}.choices .btn{min-height:44px;padding-inline:12px;text-decoration:none;display:inline-flex;align-items:center;justify-content:center}
  .lead{display:grid;gap:2px;min-width:0}
  .rec{font-size:0.875rem;font-weight:600;color:var(--accent-text);line-height:1.3}
  .sr-only{position:absolute;width:1px;height:1px;padding:0;margin:-1px;overflow:hidden;clip:rect(0,0,0,0);white-space:nowrap;border:0}
  a:focus-visible,button:focus-visible,summary:focus-visible{outline:2px solid var(--focus);outline-offset:2px}
  @media(max-width:560px){.choices .btn,.choices .lead{flex:1 1 auto}.history li{grid-template-columns:minmax(0,1fr);gap:0}.row .headline{margin-left:24px;flex-basis:100%}}
  @media(pointer:coarse){.inline{min-height:44px}.note a{display:inline-flex;align-items:center;min-height:44px}.menu ul button{min-height:44px}}
</style>
