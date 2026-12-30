<script lang="ts" module>
  import type { GafferOutcome as Outcome, GafferOutcomeSession } from '../api'
  import { short as shortObjective, type NeedChoice } from '../gafferOutcome'

  /** Where a pipeline's session is opened. */
  export const sessionHref = (record: Outcome, id: string) => `/sessions?agent=${encodeURIComponent(record.agentId)}&session=${encodeURIComponent(id)}`
  /** Whether a pipeline merges by itself: on YOLO only where the yes to YOLO covered it, and never where its merge stage is set to ask. */
  export const mergesByItself = (record: Outcome, piece: GafferOutcomeSession) => !!piece.autoMerge && (!record.yolo || !!piece.yoloMergeOk) && !piece.stages?.some(stage => stage.kind === 'merge' && stage.stageMode === 'ask')
  /** An objective can run to paragraphs; a title or a notice names it in a line. */
  export const short = shortObjective
  /** What running a stage again does while its session is still open, said before the person confirms it. */
  export const RESTART_BODY = 'This ends the session doing this stage now and starts the stage again in a new one, in the same folder and branch. Files the agent has written stay there. The new agent starts from the stage’s instruction, not from what was said in this session, which is kept in its history.'
  /** The choices a pipeline can actually take right now: no moving on without a stage in hand, no telling an agent that
   *  is not there, no opening a session that was removed. */
  export const usable = (choice: NeedChoice, piece: GafferOutcomeSession) => {
    const alive = piece.sessionState !== 'ended' && piece.sessionState !== 'gone'
    if (choice.id === 'move') return piece.state === 'following' && !!piece.stages?.length && !!piece.conversationId
    if (choice.id === 'tell') return !!piece.sessionId && !!piece.conversationId && alive
    if (choice.id === 'open' || choice.id === 'answer') return !!piece.sessionId && piece.sessionState !== 'gone'
    return true
  }
</script>

<script lang="ts">
  // Carries out a pipeline's choice, and holds the dialogs those choices open: move on, tell the agent, approve merge,
  // stop following, and goal and limits. The Factory page mounts it once, and so does Home. It reads nothing by itself:
  // what changed is said through `onchanged`, and what happened through `onnotice`. A choice that was carried out also
  // tells the app's attention read (the bell, the title), while `busy` is still set, so a page that listens and shares
  // `busy` can leave that signal to its own `onchanged`.
  import { approveGafferMerge, checkGafferPipelineLaunch, queueGafferPipeline, controlGafferGoal, getGafferGoal, getGafferSettings, moveGafferPipelineOn, recoverGafferPipeline, restartGafferPipeline, retryGafferPipeline, setGafferOutcomeAutomation, setGafferOutcomeYolo, setGafferStageMode, setupGafferGoal, stopFollowingGafferOutcome, tellGafferPipelineAgent, type GafferGoalOverview, type GafferGoalView } from '../api'
  import { controllerPrompt, heldStops, sessionLost, stageInSentence, stageKey, stageOnYolo, withTask } from '../gafferOutcome'
  import { copyText } from '../clipboard'
  import { toolName } from '../agentLaunch'
  import { signalAttentionChanged } from '../attentionSignal'
  import { attemptIds, mayHaveArrived } from './delivery'
  import { endTerminal } from '../terminal/api'
  import ConfirmDialog from '../ConfirmDialog.svelte'
  import WorkspaceDialog from '../terminal/WorkspaceDialog.svelte'
  import GafferGoal from '../GafferGoal.svelte'
  import PipelineNote from './PipelineNote.svelte'
  import RecoverWorker from './RecoverWorker.svelte'

  let { userId = 0, timeZone = '', dateFormat = 'locale', goals, busy = $bindable(false), latest = record => record, notice = '', onchanged, onnotice }: {
    userId?: number
    timeZone?: string
    dateFormat?: string
    /** Gaffer's goals by conversation id: a pipeline's goal is found here. */
    goals: ReadonlyMap<string, GafferGoalOverview>
    /** True while an action is under way. Shared with the page, so one action waits for another as before. */
    busy?: boolean
    /** The newest read of an outcome, so an action is sent against its current revision. */
    latest?: (record: Outcome) => Outcome
    /** The notice the page shows now, so that one that no longer holds is cleared and no other is. */
    notice?: string
    /** Something was done or a dialog closed: the page reads again. */
    onchanged: () => void | Promise<void>
    /** What an action did, or with `bad`, why it did not. An empty text clears the last one. */
    onnotice: (text: string, bad?: boolean) => void
    /** Accepted for the pages that mount this; nothing here signs out today, a refused action is said in a notice. */
    onsignedout?: (e: unknown) => void
  } = $props()

  type Pair = { record: Outcome; piece: GafferOutcomeSession }
  let moving = $state<Pair | null>(null), telling = $state<Pair | null>(null), merging = $state<Pair | null>(null)
  let replacing = $state<Pair | null>(null)
  // The stage's session is still open: running it again ends that session, so the person confirms first.
  let restarting = $state<Pair | null>(null)
  let allowing = $state<{ piece: GafferOutcomeSession; view: GafferGoalView } | null>(null)
  let managing = $state<GafferGoalOverview | null>(null), releasing = $state<Outcome | null>(null)
  // Taking an outcome back from its agent: who decides from now on. `gafferWhy` is why Gaffer cannot, '' when it can.
  let taking = $state<{ record: Outcome; gafferWhy: string } | null>(null)
  // What Gaffer would say to the agent, as the words the Tell dialog starts from.
  let tellStart = $state('')
  // Why the Tell dialog's last attempt was refused, shown inside it rather than behind it.
  let dialogError = $state('')
  const fail = (e: unknown, fallback: string) => onnotice(e instanceof Error ? e.message : fallback, true)
  const requestId = () => Array.from(crypto.getRandomValues(new Uint8Array(16)), byte => byte.toString(16).padStart(2, '0')).join('')
  // One request ID for each opening of the dialog: a second press after a lost answer reads the first's receipt instead of telling the agent twice.
  let tellRequest = ''
  $effect(() => { if (telling) tellRequest = requestId(); dialogError = '' })

  // One choice from an item or the detail. Each does what its button says and nothing else; "restart" is also a failed
  // pipeline's Try again, which has no goal.
  export function choose(choice: NeedChoice, record: Outcome, piece: GafferOutcomeSession) {
    const goal = piece.conversationId ? goals.get(piece.conversationId) : undefined
    if (choice.id === 'answer' || choice.id === 'open') { if (piece.sessionId) location.href = sessionHref(record, piece.sessionId) }
    else if (choice.id === 'retry' || choice.id === 'again') void reviewAgain(piece)
    else if (choice.id === 'tell') { tellStart = choice.recommended && goal?.goal.advice?.choice === 'tell' ? goal.goal.advice.text ?? '' : ''; telling = { record, piece } }
    else if (choice.id === 'merge') merging = { record, piece }
    else if (choice.id === 'move') moving = { record, piece }
    else if (choice.id === 'budget') { if (goal) managing = goal }
    else if (choice.id === 'replace-worker') replacing = { record, piece }
    else if (choice.id === 'restart' && piece.state === 'following' && piece.sessionId && !sessionLost(piece)) restarting = { record, piece }
    else if (choice.id === 'restart' || choice.id === 'backup') void retry(record, piece, choice.id === 'backup')
    else if (choice.id === 'ask-me') void askMe(record, piece)
    else if (choice.id === 'check-launch') void checkLaunch(record, piece)
    else if (choice.id === 'start-anyway' || choice.id === 'start-next' || choice.id === 'stop-waiting') void queue(record, piece, choice.id)
    else if (choice.id === 'follow-again') void retry(record, piece, false, false, true)
    else if (choice.id === 'stop-worker') { if (piece.sessionId) stoppingWorker = { record, piece } }
    else if (choice.id === 'stop') releasing = record
    else if (choice.id === 'control') void takeControl(record)
    else if (choice.id === 'controller-prompt') void copyControllerPrompt(record)
  }
  /** Asks to stop following an outcome, as its menu's Stop following does. */
  export function release(record: Outcome) { releasing = record }
  /** Opens a goal and its limits, as the detail's Goal and limits button does. */
  export function manage(goal: GafferGoalOverview) { managing = goal }
  /** While the goal or the merge dialog is open, the page holds its refresh. */
  export function holdsRefresh() { return !!managing || !!merging }

  // A review of Gaffer's own that did not complete is tried again by resuming the goal under its current permissions.
  async function reviewAgain(piece: GafferOutcomeSession) {
    if (busy || !piece.conversationId) return
    busy = true; onnotice('')
    try {
      const view = await getGafferGoal(piece.conversationId)
      if (!view.goal) throw new Error('That goal is no longer there.')
      if (!view.allowed) {
        // What Gaffer may see or send has to be allowed again first, which is the person's to do: ask, then do both.
        if (!view.setupAllowed || view.requiresProviderAccess) throw new Error('Gaffer’s provider is paused or no longer allowed session text and code, or the session’s chat is not running. Check the provider in Gaffer settings and the session, then try again.')
        allowing = { piece, view }
        busy = false
        return
      }
      await controlGafferGoal(piece.conversationId, view.goal.revision, 'resume', view.pins, true)
      signalAttentionChanged()
      onnotice(`Gaffer is reviewing “${piece.title}” again.`)
    } catch (e) { fail(e, 'The review was not tried again.') }
    busy = false
    await onchanged()
  }
  async function allowAgain() {
    if (!allowing || busy) return
    const { piece, view } = allowing
    allowing = null
    if (!piece.conversationId || !view.goal) return
    busy = true; onnotice('')
    try {
      await setupGafferGoal(piece.conversationId, { ...view.pins, revision: view.goal.revision, conversationRevision: view.conversationRevision ?? 0, confirmed: true, action: 'resume' })
      signalAttentionChanged()
      onnotice(`Gaffer is following “${piece.title}” again.`)
    } catch (e) { fail(e, 'Gaffer was not allowed this session again.') }
    busy = false
    await onchanged()
  }
  // A launch reet could not confirm is asked about, never tried again: what the machine reported decides.
  async function checkLaunch(record: Outcome, piece: GafferOutcomeSession) {
    if (busy) return
    busy = true; onnotice('')
    try {
      const after = (await checkGafferPipelineLaunch(latest(record), piece.key)).sessions.find(p => p.key === piece.key)
      signalAttentionChanged()
      onnotice(after && ['failed', 'unfollowed', 'cancelled'].includes(after.state) ? `“${piece.title}”: ${after.note}` : `“${piece.title}” did start. Gaffer is following it.`)
    } catch (e) { fail(e, 'The machine was not checked.') }
    busy = false
    await onchanged()
  }
  // A pipeline that waits: started without the one it waits for, moved to the front of the line, or stopped before it
  // began. Try again undoes the stop.
  async function queue(record: Outcome, piece: GafferOutcomeSession, choice: 'start-anyway' | 'start-next' | 'stop-waiting') {
    if (busy) return
    busy = true; onnotice('')
    const [send, done, failed] = ({
      'start-anyway': ['start', piece.place === 'plan' ? 'no longer waits for its plan to reset.' : 'no longer waits for another pipeline.', 'The pipeline was not started.'],
      'start-next': ['next', 'starts next, after work that has already begun.', 'The pipeline was not moved.'],
      'stop-waiting': ['stop', 'was stopped before it started.', 'The pipeline was not stopped.'],
    } as const)[choice]
    try {
      await queueGafferPipeline(latest(record), piece.key, send)
      signalAttentionChanged()
      onnotice(`“${piece.title}” ${done}`)
    } catch (e) { fail(e, failed) }
    busy = false
    await onchanged()
  }
  // Stopping the worker ends its session on the machine, history kept. Nothing was following it, so no outcome changes.
  let stoppingWorker = $state<{ record: Outcome; piece: GafferOutcomeSession } | null>(null)
  // A stop whose answer was lost is asked again under the same request, as the sessions list does.
  let stopKey: { session: string; id: string } | null = null
  async function stopWorker() {
    if (!stoppingWorker || busy) return
    const { piece } = stoppingWorker
    stoppingWorker = null
    if (!piece.sessionId) return
    busy = true; onnotice('')
    try {
      if (stopKey?.session !== piece.sessionId) stopKey = { session: piece.sessionId, id: crypto.randomUUID() }
      await endTerminal(piece.sessionId, stopKey.id)
      stopKey = null
      signalAttentionChanged()
      onnotice(`The worker of “${piece.title}” is stopping. What it wrote stays in its folder.`)
    } catch (e) { if (!mayHaveArrived(e)) stopKey = null; fail(e, 'The worker was not stopped.') }
    busy = false
    await onchanged()
  }
  async function retry(record: Outcome, piece: GafferOutcomeSession, backup = false, end = false, follow = false) {
    if (busy) return
    busy = true; onnotice('')
    try {
      if (backup && piece.sessionId) await recoverGafferPipeline(latest(record), piece.key, piece.sessionId, { backup: piece.stages?.[piece.stage ?? 0]?.nextUsageBackup })
      else if (end && piece.sessionId) await restartGafferPipeline(latest(record), piece.key, piece.sessionId)
      else await retryGafferPipeline(latest(record), piece.key)
      signalAttentionChanged()
      onnotice(backup ? 'Gaffer is continuing this stage on its backup.' : end ? `Running “${piece.title}” again in a new session. The old one is ending.` : follow ? `Following “${piece.title}” again.` : `Trying “${piece.title}” again.`)
    }
    catch (e) { fail(e, 'That pipeline was not tried again.') }
    busy = false
    await onchanged()
  }
  // A stage refused on YOLO, by its project or Settings, goes on asking the person: it is put on Ask me, then tried again. What the first
  // step answered is kept, so a second press after the second one failed only tries again.
  let asking: Outcome | null = null
  async function askMe(record: Outcome, piece: GafferOutcomeSession) {
    if (busy) return
    busy = true; onnotice('')
    let now = latest(record), done = '', left = ''
    if (asking?.id === now.id && asking.revision > now.revision) now = asking
    try {
      const row = now.sessions.find(item => item.key === piece.key) ?? piece, at = row.stage ?? 0, stage = row.stages?.[at]
      if (stageOnYolo(now, stage)) {
        if (stage) {
          // Its own Ask me, also where the run asks: a merge stage that follows the run can still merge by itself.
          const answer = await setGafferStageMode(now, piece.key, at, 'ask')
          now = answer.outcome
        } else {
          const answer = await setGafferOutcomeYolo(now, false)
          now = answer.outcome
          if (answer.notSwitched.length) left = ` The session in hand for ${answer.notSwitched.map(title => `“${title}”`).join(', ')} could not be switched and keeps its own setting.`
        }
        asking = now
      }
      done = stage ? `“${piece.title}” now asks you at this stage.${stage.kind === 'merge' ? ' The merge waits for you.' : ''}` : `This whole run now asks you.${left}`
      await retryGafferPipeline(now, piece.key)
      signalAttentionChanged()
      onnotice(`${done} Trying it again.`)
    } catch (e) {
      const why = e instanceof Error ? e.message : ''
      onnotice(!done ? `Nothing was started. ${why || 'It could not be put on Ask me.'}`
        : mayHaveArrived(e) ? `${done} reet did not hear whether it was tried again. If it still says it stopped, press Try again.`
        : `${done} It was not tried again. ${why}`, true)
    }
    busy = false
    await onchanged()
  }
  async function moveOn() {
    if (!moving || busy) return
    const { record, piece } = moving
    busy = true; onnotice(''); moving = null
    const inHand = piece.stages?.[piece.stage ?? 0]
    try { await moveGafferPipelineOn(record, piece.key, stageKey(inHand ?? { kind: '' }), inHand?.part ?? ''); signalAttentionChanged(); onnotice(`Moved “${piece.title}” on. The controller is starting its next stage.`) }
    catch (e) { fail(e, 'That pipeline was not moved on.') }
    busy = false
    await onchanged()
  }
  async function tell(text: string) {
    if (!telling || busy) return
    const { record, piece } = telling
    busy = true; onnotice(''); dialogError = ''
    try {
      const sent = await tellGafferPipelineAgent(record, piece.key, tellRequest, text)
      signalAttentionChanged()
      onnotice(sent.message.state === 'sent' || sent.message.state === 'queued' || sent.message.state === 'sending' ? `Your instruction is with the agent of “${piece.title}” for its next turn.` : `The instruction for “${piece.title}” was not delivered: ${sent.message.note || sent.message.state}.`)
      telling = null
    } catch (e) { dialogError = e instanceof Error ? e.message : 'The instruction was not sent.' }
    busy = false
    await onchanged()
  }
  // An approval whose answer was lost keeps its request ID, so approving the same pipeline again is recorded once.
  const mergeIds = attemptIds()
  // What the approval's notice says holds until the merge is refused or done.
  let approved = $state<{ text: string; record: Outcome; key: string } | null>(null) // `record` as the approval left it
  $effect(() => {
    if (!approved || notice !== approved.text) return
    const now = latest(approved.record), piece = now.sessions.find(p => p.key === approved!.key)
    // The page's record may still be the one from before the approval: a read can fail or be overtaken.
    if (now.revision < approved.record.revision) return
    if (!piece?.mergeApproved || ['done', 'failed', 'unfollowed', 'cancelled'].includes(piece.state)) { approved = null; onnotice('') }
  })
  async function approve() {
    if (!merging || busy) return
    const { record, piece } = merging
    busy = true; onnotice('')
    try {
      const after = await approveGafferMerge(latest(record), piece.key, mergeIds.idFor(`${record.id}:${piece.key}`))
      mergeIds.clear()
      signalAttentionChanged()
      const text = `Merge approved for “${piece.title}”. Its agent merges once every check passes, no review thread is open and there are no conflicts.`
      onnotice(text); approved = { text, record: after, key: piece.key }
    } catch (e) {
      if (!mayHaveArrived(e)) { mergeIds.clear(); fail(e, 'The merge was not approved.') }
      else onnotice(`${e instanceof Error && e.message ? e.message : 'No answer came back.'} The merge approval for “${piece.title}” may not have arrived. Approving again is safe: it is recorded once.`, true)
    }
    busy = false; merging = null
    await onchanged()
  }
  // Gaffer can take the decisions only while the outcome's pinned provider is still on; the dialog says so before asking.
  async function takeControl(record: Outcome) {
    if (busy) return
    let gafferWhy = 'Gaffer’s provider could not be read, so only you can take the decisions for now.'
    try {
      const provider = (await getGafferSettings()).providers.find(p => p.id === record.providerId)
      gafferWhy = !provider ? 'This outcome’s Gaffer provider was removed, so Gaffer cannot take its decisions.' : !provider.enabled ? `${provider.name} is paused in Gaffer settings, so Gaffer cannot take this outcome’s decisions.` : ''
    } catch { /* said in gafferWhy */ }
    taking = { record, gafferWhy }
  }
  async function decideFor(record: Outcome, gaffer: boolean) {
    if (busy) return
    const name = record.controllerName || 'Your agent'
    busy = true; onnotice(''); taking = null
    try {
      await setGafferOutcomeAutomation(latest(record), gaffer)
      signalAttentionChanged()
      onnotice(`${name} no longer controls “${short(record.objective)}”. ${gaffer ? 'Gaffer decides when a stage stops.' : 'You decide when a stage stops.'}`)
    } catch (e) { fail(e, 'Control was not taken back.') }
    busy = false
    await onchanged()
  }
  // The prompt that wakes a quiet agent: the controller skill, the outcome's project and what to carry on with.
  async function copyControllerPrompt(record: Outcome) {
    onnotice('')
    const base = controllerPrompt(location.origin, { project: record.projectName, crew: false })
    const copied = await copyText(withTask(base, `Carry on as the controller of the outcome “${short(record.objective)}” (id ${record.id}). It is already running: do not start another one.`))
    onnotice(copied ? `✓ Controller prompt copied. Paste it to ${record.controllerName || 'your agent'} to wake it.` : 'This browser did not let reet copy the controller prompt.', !copied)
  }
  // Ends an outcome that is not finished (a session was lost or removed, or the work is no longer wanted) so it can be archived or deleted.
  async function stopFollowing(record: Outcome) {
    if (busy) return
    busy = true; onnotice(''); releasing = null
    try { await stopFollowingGafferOutcome(latest(record)); signalAttentionChanged(); onnotice(`Stopped following “${short(record.objective)}”. Sessions that still exist keep running. You can now archive or delete it.`) }
    catch (e) { fail(e, 'The outcome was not stopped.') }
    busy = false
    await onchanged()
  }
</script>

{#if replacing}
  <RecoverWorker record={latest(replacing.record)} piece={replacing.piece} oncancel={() => replacing = null}
    onstarted={async () => { replacing = null; signalAttentionChanged(); onnotice('Gaffer is continuing this stage with the model you chose.'); await onchanged() }}/>
{/if}
{#if restarting}{@const pair = restarting}<ConfirmDialog title={`Run “${pair.piece.title}” again in a new session?`} body={RESTART_BODY} confirmLabel="Run again" oncancel={() => restarting = null} onconfirm={() => { const { record, piece } = pair; restarting = null; void retry(record, piece, false, true) }}/>{/if}
{#if allowing}<ConfirmDialog title={`Let Gaffer follow “${allowing.piece.title}” again?`} body={`Gaffer stopped because what it may see for this session no longer matches what was allowed when the stage started: its provider was changed, or sharing was. This allows ${allowing.view.providerName || 'Gaffer’s provider'} to read this session’s history and message text and to send its agent instructions, as before, and Gaffer then reviews the stage. Nothing else is changed.`} confirmLabel="Allow and look again" oncancel={() => allowing = null} onconfirm={() => void allowAgain()}/>{/if}
{#if taking}{@const { record, gafferWhy } = taking}<ConfirmDialog title={`Take “${short(record.objective)}” back from ${record.controllerName || 'your agent'}?`} body={`${record.controllerName || 'Your agent'} stops controlling this outcome. Nothing that is running stops: choose who decides when a stage stops from now on.`} confirmLabel="I’ll decide" secondaryLabel={gafferWhy ? undefined : 'Gaffer decides'} secondaryTone="plain" oncancel={() => taking = null} onconfirm={() => void decideFor(record, false)} onsecondary={() => void decideFor(record, true)}>{#if gafferWhy}<p class="why-not">Gaffer decides is not offered: {gafferWhy}</p>{/if}</ConfirmDialog>{/if}
{#if stoppingWorker}<ConfirmDialog title={`Stop the worker of “${stoppingWorker.piece.title}”?`} body="This ends its session on the machine. Files it has written stay in its folder and branch, and its history is kept. Nothing is merged or closed." confirmLabel="Stop the worker" oncancel={() => stoppingWorker = null} onconfirm={() => void stopWorker()}/>{/if}
{#if releasing}<ConfirmDialog title={`Stop following “${short(releasing.objective)}”?`} body="Gaffer and the controller stop looking after every unfinished pipeline in this outcome and start nothing more for it. Sessions that still exist keep running, and nothing is merged or closed. Use this when a session was lost or removed, or the work is no longer wanted; you can then archive or delete the outcome." confirmLabel="Stop following" oncancel={() => releasing = null} onconfirm={() => releasing && void stopFollowing(releasing)}/>{/if}
{#if moving}{@const inHand = moving.piece.stages?.[moving.piece.stage ?? 0]}{@const at = stageInSentence(inHand ?? { kind: '' })}{@const heldNow = inHand?.agentState === 'background'}{@const nextStage = moving.piece.stages?.[(moving.piece.stage ?? 0) + 1]}{@const next = nextStage?.kind ?? ''}{@const nextName = nextStage ? stageInSentence(nextStage) : ''}<ConfirmDialog title={next ? `Move “${moving.piece.title}” on to ${nextName}?` : `Finish the ${at} stage of “${moving.piece.title}”?`} body={`${heldNow ? `${heldStops(toolName(inHand?.tool ?? ''), inHand?.agentHeldSince, Date.now())} ` : ''}This is your call: the ${at} stage is closed as it stands, without waiting for Gaffer to find it done${next ? `, and the controller starts the ${nextName} stage with Gaffer’s last review as its handover` : ''}. ${next === 'merge' && !mergesByItself(moving.record, moving.piece) ? 'It then stops at Ready to merge and waits for you.' : next === 'merge' ? 'This pipeline merges by itself once every check passes.' : 'Nothing is merged by this.'}`} confirmLabel={next ? 'Move on' : 'Finish stage'} oncancel={() => moving = null} onconfirm={() => void moveOn()}/>{/if}
{#if telling}<PipelineNote title={`Tell the agent of “${telling.piece.title}”`} intro="Your words go to this pipeline’s working agent for its next turn, exactly as you write them. It cannot interrupt the agent or answer an approval." label="Instruction" placeholder="Write the plan as text now: files, approach, risks. Change no code." initial={tellStart} confirmLabel="Send to the agent" {busy} error={dialogError} oncancel={() => telling = null} onconfirm={text => void tell(text)}/>{/if}
{#if merging}<ConfirmDialog title={`Merge “${merging.piece.title}”?`} body="This tells the pipeline’s agent to merge its pull request once every check passes, no review thread is open and there are no conflicts. If any of those is not true, that is put right first or brought back to you. A merge cannot be undone from here." confirmLabel="Approve merge" oncancel={() => merging = null} onconfirm={() => void approve()}/>{/if}
{#if managing}<WorkspaceDialog title="Look after this session" onclose={() => { managing = null; void onchanged() }}><GafferGoal id={managing.goal.conversationId} sessionId={managing.goal.sessionId} {userId} {timeZone} {dateFormat} {onchanged}/></WorkspaceDialog>{/if}

<style>
  .why-not{margin:12px 0 0;font-size:0.875rem;color:var(--muted);overflow-wrap:anywhere}
</style>
