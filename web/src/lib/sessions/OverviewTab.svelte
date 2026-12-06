<script lang="ts">
  import { stateWord, type FleetCard } from '../home'
  import { heldWork, sessionStatus, stoppedWaiting, turnEndedAgo } from '../sessionStatus'
  import { pendingPermissions, pendingQuestions, toolLabel, type ChatState } from '../chat'
  import { decisionsLine } from '../sessions'
  import type { TerminalSession } from '../terminal/api'
  import { chatInsight, elapsedWord, insightReason, type SessionInsight } from '../sessionInsights'
  import InsightIcon from './InsightIcon.svelte'
  import PromptCard from './PromptCard.svelte'
  import PullCard from './PullCard.svelte'
  import StageTracker from './StageTracker.svelte'
  import WhereCard from './WhereCard.svelte'
  import { copyText } from '../clipboard'
  import { onDestroy } from 'svelte'
  import { offerPrefill } from './composerPrefill'
  import { offerGoalPrefill } from './goalPrefill'
  import type { ActiveFollow, FollowItem } from './stageActions'
  import { copyNote, fixRoute } from './fixDelivery'
  import { fixMessage, type FixKind } from './fixMessages'
  import { deriveStages } from './overviewStages'
  import { githubStale, placeholderLine } from './pullFacts'
  import { splitChecks } from './pullVerdict'
  import { runLine } from './runClock'
  import type { ChatUsageView } from '../chatUsage'

  // The panel owns reading and polling; the Overview only shows what it is handed, so it can grow cards without touching either.
  let { id, session, host, status, project, skills, now, chat, usage = null, usageNote = '', supported, workspace, github, checking, base, remote, pending, errors, docked = false, following = null, unfollowBusy = false, onterminal, onunfollow, onpick, onfull }: {
    id: string; session: TerminalSession; host: string; status: FleetCard['status'] | undefined
    project: string; skills: FleetCard['skills'] | null | undefined; now: number; chat?: ChatState; supported: boolean
    /** What the chat's agent has reported using, worded for a line; null when it has said nothing. */
    usage?: ChatUsageView | null
    /** Said in the usage line's place when the machine's reet cannot report usage at all. */
    usageNote?: string
    workspace: SessionInsight | null; github: SessionInsight | null; checking: boolean; base?: string; remote?: string; pending: Record<string, boolean>; errors: Record<string, string>
    /** The panel sits beside the session; otherwise it is a sheet over it, which a filled composer must not stay behind. */
    docked?: boolean
    /** The goal Gaffer is following this session with, if any, and the way to stop it from here. */
    following?: ActiveFollow | null; unfollowBusy?: boolean; onunfollow?: () => void
    onterminal?: () => void; onpick: (tab: 'changes') => void; onfull: () => void
  } = $props()
  const chatAttention = $derived(chat?.connection === 'open' ? ({ working: 'working', waiting: 'waiting', starting: 'starting', idle: 'quiet', error: 'failed', ended: 'finished', cancelled: 'quiet' } as const)[chat.status.state as 'working' | 'waiting' | 'starting' | 'idle' | 'error' | 'ended' | 'cancelled'] : undefined)
  // A turn that ended holding work reads as working in the background, as the session list says.
  const chatHeld = $derived(chat?.connection === 'open' && chat.status.state === 'idle' && (chat.status.background ?? 0) > 0)
  const shownSession = $derived(chatAttention ? { ...session, attention: chatHeld ? 'working' as const : chatAttention, attentionSource: 'chat' as const, chatStatus: chatHeld ? 'background' : chat?.status.code === 'unwatched' ? 'unwatched' : session.chatStatus } : session)
  const sessionState = $derived(stateWord(shownSession))
  const activity = $derived(chatInsight(chat))
  const attention = $derived(chat && chat.connection === 'open' ? pendingQuestions(chat)[0]?.question.message || pendingPermissions(chat)[0]?.title || (chat.status.state === 'waiting' ? 'The agent is waiting for your answer.' : '') : session.pendingQuestion?.message || session.pendingPermission?.title || (session.attention === 'waiting' ? 'The agent is waiting for your answer.' : ''))
  const branch = $derived(workspace?.branch || session.worktreeBranch || '')
  // The overview never changes height when the agent moves on: each of these fills a slot of fixed size (one line, or a box that scrolls), so the sections after them stay where they are.
  const headline = $derived(attention ? 'Your input is needed' : activity.active[0] ? activity.active[0].title || toolLabel(activity.active[0].toolKind) : session.attention === 'working' ? 'The agent is working' : 'Session at a glance')
  const sourceSentence = $derived(chat?.connection === 'reconnecting' ? 'Showing the last known activity' : sessionState.source.charAt(0).toUpperCase() + sessionState.source.slice(1))
  const subline = $derived(heldWork(shownSession) ? `${turnEndedAgo(session.heldSince, now)}; work still running.`
    : stoppedWaiting(shownSession) ? `Stopped waiting; work may still be running on ${host}.`
    : `${sourceSentence}. Last activity ${elapsedWord(session.activityAt, now)}.`)
  const validStart = $derived(Number.isFinite(session.createdAt) && session.createdAt > 0)
  const startedIso = $derived(validStart ? new Date(session.createdAt).toISOString() : undefined)
  const startedFull = $derived(validStart ? new Date(session.createdAt).toLocaleString(undefined, { dateStyle: 'full', timeStyle: 'short' }) : undefined)
  const running = $derived(activity.active[activity.active.length - 1])
  // The stage derivation takes facts only. Whether the pull request was read at all is decided here: no read yet, no support, or an error is "not read", never "none".
  const live = $derived(session.state === 'creating' || session.state === 'running' || session.state === 'end_requested')
  const planning = $derived(/plan/i.test(session.agentMode ?? ''))
  const worked = $derived(activity.active.length > 0 || (workspace?.changed ?? 0) > 0)
  const pull = $derived(github?.pull)
  const pullReason = $derived(github?.reason || (errors.github ? 'error' : undefined))
  const unread = $derived(!github && !errors.github)
  // "Checking" is only said while a read is running; an unread view with nothing running says it was not read.
  const reading = $derived(supported && unread && checking)
  const stages = $derived.by(() => {
    const derived = deriveStages({ live, planning, needsInput: attention, active: worked, pull, pullReason })
    if (pull || attention || (supported && !unread)) return derived
    return { ...derived, next: { text: placeholderLine({ supported, loading: reading }), tone: 'muted' as const } }
  })
  const placeholder = $derived(placeholderLine({ supported, loading: reading, reason: pullReason }))
  // The footer's freshness is the workspace read, not GitHub's, so the pull request card and the Next line say for themselves when what they show is only the last known state.
  const canRead = $derived(supported && status !== 'offline' && status !== 'paused')
  // A question from the agent comes live from the chat, not from GitHub, so the tracker drops the marker while the Next line asks it.
  const githubMarker = $derived(github && githubStale({ canRead, checkedAt: github.checkedAt, now }) ? `Last known · checked ${elapsedWord(github.checkedAt, now)}` : '')
  const runText = $derived(runLine(session, now))
  // The message is made here, from what the pull request says, and either put in the chat composer for the person to read and send,
  // or copied. A chat whose composer cannot take it (nearly full, disabled, not on screen) falls back to the copy, so it is never lost.
  let fixNote = $state(''), fixTimer: ReturnType<typeof setTimeout> | undefined
  onDestroy(() => clearTimeout(fixTimer))
  function say(text: string) { fixNote = text; clearTimeout(fixTimer); fixTimer = setTimeout(() => { fixNote = '' }, 6000) }
  // A second click while the first is still being answered would race it: the first would time out and copy although the second applied.
  let offering = false
  async function fix(kind: FixKind) {
    if (offering) return
    offering = true
    try { await deliver(kind) } finally { offering = false }
  }
  async function deliver(kind: FixKind) {
    const message = fixMessage(kind, { base: pull?.base, checks: splitChecks(pull?.checks ?? []).failed.map(c => c.name), threads: pull?.threads?.open })
    const structured = !!session.structured
    fixNote = ''
    if (fixRoute(structured) === 'composer' && await offerPrefill(session.id, message)) {
      // A sheet covers the composer it just filled: dismiss it the way Review does, which also puts focus back in the composer.
      if (!docked) onterminal?.()
      return
    }
    say(copyNote(structured, await copyText(message)))
  }
  // A stage's follow-up item is only words. In a chat it opens Gaffer's follow-up editor with them written in, for the person to adjust and
  // start; where Gaffer cannot take it (a terminal session, the panel not showing this chat) the same words are copied for the agent.
  async function follow(item: FollowItem) {
    if (offering) return
    offering = true
    try {
      fixNote = ''
      if (session.structured && await offerGoalPrefill(session.id, item.text)) {
        if (!docked) onterminal?.()
        return
      }
      const copied = await copyText(item.text)
      say(!copied ? 'Could not copy the message. Try again.' : session.structured ? 'Copied. Open Gaffer on this chat to start a follow-up.' : 'Copied')
    } finally { offering = false }
  }
  const errorDetail = $derived(chat?.status.state === 'error' ? chat.status.detail : '')
  const statusText = $derived(attention || errorDetail || subline)
</script>

<section class="session-summary" aria-label="Current session status">
  <div class="eyebrow">Right now <span class="state" data-status={sessionStatus(shownSession)} data-held={heldWork(shownSession) ? '' : undefined}>{chat?.connection === 'reconnecting' ? 'Reconnecting' : sessionState.word}</span></div>
  <h3 title={headline}>{headline}</h3>
  <div class="status-line" class:warn={!!attention} class:bad={!attention && !!errorDetail}>
    <p class="one-line" title={statusText}>{statusText}</p>
    {#if attention}<button class="notice-action" aria-label="Review and answer in session" title="Review and answer in session" onclick={() => onterminal?.()}>Review <InsightIcon name="arrow" /></button>{/if}
  </div>
  <!-- Not live: a clock that a screen reader announced every minute would be noise. The person reads it when they look. -->
  <!-- With no real start time there is nothing to say, and the line keeps its height empty. -->
  <p class="run-line one-line">{#if runText}<time datetime={startedIso} title={startedFull}>{runText}</time>{/if}</p>
  <!-- A chat says what its agent has used, or that it has said nothing yet; the line always has its height, so nothing below it moves when a figure arrives. A terminal session reports none, so it has no line. -->
  {#if session.structured}<p class="usage-line one-line" class:low={usage?.low} title={usage?.detail}>{#if usage}Usage: {usage.label}<span class="vh">. {usage.detail}</span>{:else if usageNote}{usageNote}{:else}Usage: not reported yet{/if}</p>{/if}
</section>
<div class="stage-slot"><StageTracker {id} {stages} {now} onsession={() => onterminal?.()} onfix={fix} onfollow={follow} {following} {unfollowBusy} {onunfollow} terminal={!session.structured} note={fixNote} stale={attention ? '' : githubMarker} /></div>
<div class="pull-slot"><PullCard {id} {pull} {placeholder} {now} {onfull} stale={githubMarker} /></div>
<div class="prompt-slot"><PromptCard {session} {chat} {now} /></div>
{#if session.structured}
  <section class="live" aria-label="Agent activity">
    <div class="slot"><div class="slot-head"><h4>In progress</h4>{#if activity.active.length > 1}<span class="count">{activity.active.length} running</span>{/if}</div><div class="slot-box tool-row">{#if running}<div class="activity-row"><InsightIcon name="clock" /><span><span class="tool-title">{running.title || toolLabel(running.toolKind)}</span><small>{running.command || running.path || toolLabel(running.toolKind)}</small></span></div>{:else}<p class="slot-empty">Nothing is running right now.</p>{/if}</div></div>
    <div class="slot fails">{#if activity.failed.length}<details class="failed-tools"><summary>{activity.failed.length} tool{activity.failed.length === 1 ? '' : 's'} reported failure</summary><div class="failed-list"><p class="quiet">These are reported tool results; the agent may have recovered later.</p>{#each activity.failed.slice(-5) as tool}<p>{tool.title || toolLabel(tool.toolKind)}</p>{/each}</div></details>{:else}<p class="slot-empty">No tool failures reported.</p>{/if}</div>
    <div class="slot"><div class="slot-head"><h4 id={`${id}-latest`}>Latest agent update</h4><button class="text-action" onclick={() => onterminal?.()}>Read in conversation <InsightIcon name="arrow" /></button></div><!-- svelte-ignore a11y_no_noninteractive_tabindex (the read-only update scrolls with the keyboard) --><div class="slot-box latest-text" role="region" aria-labelledby={`${id}-latest`} tabindex="0">{#if activity.latest}{activity.latest.slice(0, 1800)}{activity.latest.length > 1800 ? '…' : ''}{:else}<span class="slot-empty">The agent has not posted an update yet.</span>{/if}</div></div>
  </section>
{/if}
<section class="change-summary"><h4>Workspace changes</h4>{#if workspace && !workspace.reason}<button onclick={() => onpick('changes')}><InsightIcon name={workspace.conflicts ? 'conflict' : 'changes'} /><span><strong>{workspace.changed}{workspace.changedMore ? "+" : ""} changed files</strong><small>{workspace.conflicts ? `${workspace.conflicts} conflict${workspace.conflicts === 1 ? ' needs' : 's need'} attention` : workspace.upstream ? `${workspace.ahead} ahead · ${workspace.behind} behind upstream` : 'No upstream comparison reported'}</small></span><InsightIcon name="arrow" /></button>{:else}<p class="quiet">{pending.status ? 'Checking the workspace…' : workspace?.reason ? insightReason(workspace.reason) : supported ? errors.status || 'Workspace status has not been read.' : 'Update reet on this machine for checkout changes, files and GitHub status.'}</p>{/if}</section>
<section aria-labelledby={`${id}-where`}><h4 id={`${id}-where`}>Where it's working</h4><WhereCard {session} {host} {status} {project} {branch} {base} {remote} {now} /></section>
<details class="session-details"><summary>Skills & session decisions</summary><h4>Skills on this machine</h4><div class="skills"><span class="skills-line">{skills === undefined ? 'Checking…' : skills === null ? 'Not checked' : skills.text}</span><a aria-label={`Manage skills on ${host}`} href="/skills">Manage</a></div><h4>Decisions in this session</h4><p class="decisions">{decisionsLine(session)}{#if session.yolo} <a href="/activity">Activity</a>{/if}</p></details>

<!-- Scoped styles do not reach a child component, so the rules the panel's other tabs also use (button, section, h3, .bad, .quiet, .text-action, focus) are declared again here with the panel's values; the rest moved from ContextPanel. -->
<style>
  button{font:inherit;cursor:pointer}section,.prompt-slot,.stage-slot,.pull-slot{margin-bottom:20px}section+section,.prompt-slot,.stage-slot,.pull-slot,.prompt-slot+section{padding-top:17px;border-top:1px solid var(--line-soft)}h3{font:600 16px/1.5 var(--sans);margin:10px 0 8px;overflow-wrap:anywhere}h4{margin:0 0 10px;font:600 14px var(--sans);letter-spacing:.07em;text-transform:uppercase;color:var(--muted)}.eyebrow{display:flex;justify-content:space-between;align-items:center;font-size:14px;color:var(--muted)}.state{border:1px solid var(--status-edge);border-radius:99px;padding:3px 8px;font-size:14px;font-weight:600;color:var(--status-ink);background:var(--status-wash)}.bad{color:var(--bad)}.run-line{height:20px;margin:0 0 8px;font-size:14px;line-height:20px;color:var(--muted)}.usage-line{height:20px;margin:-4px 0 8px;font-size:14px;line-height:20px;color:var(--muted)}.usage-line.low{color:var(--warn)}.quiet{font-size:14px;line-height:1.65;color:var(--muted);margin:8px 0}.session-summary h3,.one-line{white-space:nowrap;overflow:hidden;text-overflow:ellipsis}.status-line{display:flex;align-items:center;gap:8px;min-width:0;height:34px;margin-top:2px}.status-line>p{flex:1;min-width:0;margin:0;font-size:14px;line-height:20px;color:var(--muted)}.status-line.warn>p{color:var(--warn)}.status-line.bad>p{color:var(--bad)}.notice-action{flex:none;display:inline-flex;align-items:center;gap:5px;min-height:34px;padding:0 10px;background:var(--accent);color:var(--accent-ink);border:0;border-radius:7px;font-size:14px}.live{display:grid;grid-template-columns:minmax(0,1fr);gap:12px}.slot-head{display:flex;align-items:center;justify-content:space-between;gap:8px;min-height:30px}.slot-head h4{margin:0}.count{font-size:14px;color:var(--muted)}.slot-box{display:flex;align-items:center;box-sizing:border-box;min-width:0}.tool-row{height:44px}.slot-box>.activity-row{width:100%;min-width:0;padding:0}.tool-title{display:block;line-height:20px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}.slot-empty{margin:0;font-size:14px;color:var(--muted)}.fails{min-height:32px;display:flex;align-items:center}.fails>.failed-tools{width:100%;margin:0}.failed-list{max-height:120px;overflow:auto}.latest-text{display:block;height:84px;overflow:auto;white-space:pre-wrap;font-size:14px;line-height:1.6;overflow-wrap:anywhere}.text-action{display:inline-flex;align-items:center;gap:7px;border:0;background:none;padding:5px 0;min-height:30px;color:var(--ink);font-size:14px}.activity-row{display:flex;align-items:flex-start;gap:8px;padding:7px 0;font-size:14px}.activity-row>span{min-width:0;flex:1;overflow-wrap:anywhere}.activity-row small{display:block;margin-top:4px;font:14px/20px var(--mono);color:var(--muted);white-space:nowrap;overflow:hidden;text-overflow:ellipsis}.change-summary>button{display:flex;align-items:center;gap:10px;width:100%;text-align:left;padding:12px;border:1px solid var(--line);border-radius:9px;background:var(--card);color:var(--ink)}.change-summary>button>span{flex:1;min-width:0}.change-summary>button,.change-summary>.quiet{box-sizing:border-box;min-height:76px}.change-summary>.quiet{display:flex;align-items:center;margin:0}.change-summary strong{font-size:14px;font-weight:500}.change-summary small{display:block;color:var(--muted);font-size:14px;margin-top:5px}.session-details{border-top:1px solid var(--line-soft);padding-top:10px;font-size:14px;line-height:1.7}.session-details summary,.failed-tools summary{min-height:32px;cursor:pointer;color:var(--muted);font-size:14px}.session-details h4{margin-top:16px}.skills{display:flex;justify-content:space-between;gap:10px}.session-details a{color:var(--ink);text-decoration:underline}.failed-tools{margin-bottom:16px;color:var(--bad);font-size:14px}.failed-tools summary{color:var(--bad)}:is(button,a,summary):focus-visible{outline:2px solid var(--accent);outline-offset:2px}@media(pointer:coarse){.text-action,.session-details summary,.failed-tools summary,.notice-action{min-height:44px}.text-action,.notice-action{min-width:44px}.status-line{height:44px}.fails{min-height:44px}.session-details a{display:inline-flex;align-items:center;min-width:44px;min-height:44px}}
</style>
