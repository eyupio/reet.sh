<script lang="ts">
  import { onMount, tick, untrack } from 'svelte'
  import { ApiError, UnauthorizedError, answerGafferTool, getGafferTools, saveGafferTools, listGafferGoals, cancelGafferAnswer, configureGafferConversation, controlGafferGoal, createGafferConversation, gafferTurnEventsURL, getGafferConversation, getGafferModels, getGafferSettings, getTerminalPermission, removeGafferConversation, saveTerminalPermission, sendGafferMessage,getWorkerSettings,getGafferGoal,
    type GafferConversationView, type GafferSettings, type GafferTurn, type TerminalPermission, type TerminalPermissionMode } from './api'
  import { gafferSessionContext, gafferChatEntry, GAFFER_GOALS_CHANGED } from './gafferContext'
  import { gafferScope } from './gafferScope'
  import { gafferStartedSession, gafferStartedCount, type GafferStartedSession, gafferMessageBytes, gafferMessageId, gafferSendKey, gafferEfforts, gafferTurnLabel, newerGafferTurn, parseGafferTurn, readGafferReceipt, writeGafferReceipt, type PendingGafferSend } from './gafferChat'
  import GafferCompanionAvatar from './GafferCompanionAvatar.svelte'
  import GafferChatPortrait from './GafferChatPortrait.svelte'
  import GafferFloorReview from './GafferFloorReview.svelte'
  import { floorRoom, type FloorSession } from './gafferFloor'
  import { gafferMood } from './gafferFace'
  import type { GafferPhase } from './gafferProgress'
  import {readGafferLayout,moveGafferPanel,type GafferPanelSize,type GafferPanelSide} from './gafferPanel'
  import {keepLauncherClear} from './floatingLauncher'
  import {visiblePoll} from './visiblePoll'
  import ConfirmDialog from './ConfirmDialog.svelte'
  import GafferChatHistory from './GafferChatHistory.svelte'
  import GafferProse from './GafferProse.svelte'
  import WorkerMessaging from './WorkerMessaging.svelte'
 import GafferGoal from './GafferGoal.svelte'
 import { activeFollow } from './sessions/stageActions'
 import { goalPrefill } from './sessions/goalPrefill'
 import { copyText } from './clipboard'
  import GafferFollowedSessions from './GafferFollowedSessions.svelte'
  import ContextSharing from './ContextSharing.svelte'
  import WorkspaceDialog from './terminal/WorkspaceDialog.svelte'
  import CopyButton from './CopyButton.svelte'
  import { shell } from './dialogShell'
  import { canAutoFocus } from './focus'
  import { gafferStanding } from './gafferMotion'
  import { formatWhen } from './time'
  import { toolName } from './agentLaunch'

  let { userId, onerror, timeZone = '', dateFormat = 'locale', hideLauncher = false }: { userId: number; onerror?: (e: unknown) => void; timeZone?: string; dateFormat?: string; /** An open desk has no floating button over its terminal: the command bar opens Gaffer instead. */ hideLauncher?: boolean } = $props()
  const START_TOOLS = ['reet_start_agent_session', 'reet_start_outcome'], START_READS = ['reet_list_machines', 'reet_list_factory_projects', 'reet_list_factory']
  const contextDescriptionId = $props.id()
  const composeHelpId = `${contextDescriptionId}-keys`
  let historyOpen = $state(false), optionsOpen = $state(false), workerOpen = $state(false), goalOpen=$state(false), relay = $state(false)
  let followedOpen = $state(false)
  let modelButton = $state<HTMLButtonElement>(), historyButton = $state<HTMLButtonElement>(), contextButton = $state<HTMLButtonElement>(), optionsButton = $state<HTMLButtonElement>(), freshButton = $state<HTMLButtonElement>()
  let modelBefore: {providerId:string;model:string;effort:string;manual:boolean} | undefined
  let contextOpen = $state(false)
  let open = $state(false), phone = $state(false), full = $state(false), generalFor = $state<string | null>(null), keyboardEditing=$state(false)
  // A phone chat carries Gaffer in its status row: the floating circle would hover over the conversation. Remove it
  // from the page rather than merely hiding it, so keyboard and assistive order never reach an invisible duplicate.
  let phoneChat = $state(false)
  // The saved corner is read while the widget is created, so the workspace reserves Gaffer's space in the same frame the
  // launcher can first be seen. Waiting for onMount left a frame where the panel overlapped the workspace.
  const savedGafferLayout=(()=>{try{return readGafferLayout(localStorage.getItem(`reet.gaffer.layout.${userId}`))}catch{return readGafferLayout(null)}})()
  let panelSize=$state<GafferPanelSize>(savedGafferLayout.size),panelSide=$state<GafferPanelSide>(savedGafferLayout.side)

  let layoutRevision=$state(0)
  const modal=$derived(phone||full)
  let panel = $state<HTMLDialogElement>(), launcher = $state<HTMLButtonElement>(), composer = $state<HTMLTextAreaElement>(), transcript = $state<HTMLDivElement>()
  let inlineOpener: HTMLElement | undefined
  let settings = $state<GafferSettings | null>(null), view = $state<GafferConversationView | null>(null), loadedScope = $state<string | null>(null)
  let loading = $state(false), sending = $state(false), updating = $state(false), cancelling = $state(false), confirming = $state(false), freshConfirm = $state(false)
  let said = $state(''), error = $state(''), notice = $state(''), streamError = $state(''), choicesOpen = $state(false)
  let providerId = $state(''), model = $state(''), effort = $state(''), models = $state<string[]>([]), fetchingModels = $state(false), modelsError = $state(''), manualModel = $state(false)
  let drafts = $state<Record<string,string>>({}), pending = $state<PendingGafferSend | null>(null)
  const pendingMemory = new Map<string,PendingGafferSend>()
  let request: AbortController | undefined, modelRequest: AbortController | undefined, stream: EventSource | undefined, epoch = 0, modelEpoch = 0, stickToBottom = true
  const scope = $derived(gafferScope($gafferSessionContext?.id ?? null, generalFor))
  const scopeTitle = $derived(scope ? $gafferSessionContext?.title || 'This session' : 'General Gaffer chat')
  // A raw terminal session has its own Gaffer chat now. It has no worker history or follow goal,
  // so only typed messages and the terminal tools beneath it are offered.
  const terminalOnly = $derived(!!scope && !$gafferSessionContext?.structured)
  let terminalPermission = $state<TerminalPermission | null>(null), terminalPermissionBusy = $state(false), terminalPermissionError = $state('')
  // A Desk command bar handed words over; if commands are off, say how to let Gaffer propose them, without granting.
  let handedOver = $state(false)
  // A line handed over while this shell's chat holds a different draft: neither changes until Append, Replace or Cancel.
  // It stays bound to the shell it was meant for; if that leaves the screen, nothing is applied and the line can be copied.
  let clash = $state<{ key: string; text: string; shell: string; machine: string; gone: boolean; done?: (taken: boolean) => void } | null>(null)
  $effect(() => { if (clash && !clash.gone && $gafferSessionContext?.id !== clash.key) { clash.gone = true; clash.done?.(false) } })
  const clashPlace = $derived(clash ? (clash.machine ? `${clash.shell} on ${clash.machine}` : clash.shell) : '')
  function takeHandOff(handed: boolean, done?: (taken: boolean) => void) {
    // Whether Commands is off is said once this chat's own permission has been read, so nothing stale is repeated here.
    generalFor = null; open = true; if (handed) handedOver = true
    done?.(true)
  }
  function settleClash(choice: 'append' | 'replace' | null) {
    const c = clash; clash = null
    if (!c) return
    if (choice && !c.gone && $gafferSessionContext?.id === c.key) {
      const draft = drafts[c.key] ?? ''
      drafts[c.key] = choice === 'append' ? `${draft.trimEnd()}\n${c.text}` : c.text
      takeHandOff(true, c.done)
      return
    }
    if (!c.gone) c.done?.(false)
    void tick().then(() => focusEntry())
  }
  let allowCommandForSession = $state<Record<string, boolean>>({})
  const allowForSession = (tool: string) => allowCommandForSession[tool] === true
  const current = $derived(loadedScope === scope ? view : null)
  // Which stage follow-up the running goal came from, if any: the chat names it so the person can see what Gaffer is doing.
  const following = $derived(activeFollow(current))
  // A reet tool Gaffer asked to use waits on its turn for the person's answer.
  let answering = $state('')
  const toolArgs = (raw: string) => { try { return JSON.stringify(JSON.parse(raw), null, 2) } catch { return raw } }
  async function answerTool(turn: string, tool: string, approve: boolean) {
    if (!view || answering) return
    const conversation = view.conversation.id, forSession = approve && allowForSession(tool)
    answering = tool; error = ''; said = ''
    try {
      const next = await answerGafferTool(conversation, turn, tool, approve, forSession)
      if (view?.conversation.id === conversation) view = { ...view, turns: view.turns.map(t => t.id === next.id ? next : t) }
      if (forSession) void refreshTerminalPermission()
    } catch (e) {
      error = e instanceof Error ? e.message : 'That answer was not saved.'
      if (e instanceof ApiError && e.status === 409) void refreshTerminalPermission()
    }
    delete allowCommandForSession[tool]
    answering = ''
  }
  async function refreshTerminalPermission() {
    if (!terminalOnly || !scope) { terminalPermission = null; return }
    try { terminalPermission = await getTerminalPermission(scope); terminalPermissionError = '' }
    catch (e) { terminalPermissionError = e instanceof Error ? e.message : 'The terminal permission could not be read.' }
  }
  async function setTerminalMode(mode: TerminalPermissionMode) {
    if (!terminalOnly || !scope || !terminalPermission || terminalPermissionBusy) return
    terminalPermissionBusy = true; terminalPermissionError = ''
    try { terminalPermission = await saveTerminalPermission(scope, mode, terminalPermission.revision) }
    catch (e) {
      terminalPermissionError = e instanceof Error ? e.message : 'The terminal permission could not be saved.'
      if (e instanceof ApiError && e.status === 409) await refreshTerminalPermission()
    }
    terminalPermissionBusy = false
  }
  const running = $derived(current?.turns.find(t => t.state === 'running'))
  // What Gaffer's portrait shows: the chat's latest turn, as a session card shows its agent's.
  const lastTurn = $derived(current?.turns.at(-1))
  const chatPhase = $derived<GafferPhase>(!lastTurn ? 'idle' : lastTurn.tools?.some(t => t.state === 'pending') ? 'approval' : lastTurn.state === 'running' ? (lastTurn.answer ? 'responding' : 'planning') : lastTurn.state === 'failed' ? 'error' : 'idle')
  // Work Gaffer started for the person. The portrait hands a ticket over only for a start seen arriving, not for one read back.
  const startedCount = $derived(current ? gafferStartedCount(current.turns) : -1)
  // The launcher shows only what is going on now: a reply being written, or a call that waits for the person.
  const awayMood = $derived(['planning', 'responding', 'approval'].includes(chatPhase) ? gafferMood(chatPhase) : '')
  // The reply's stream closes with the panel, so while one is being written the launcher asks how it is getting on. An
  // answer that cannot be read is not drawn as one still being written.
  $effect(() => {
    if (open || hideLauncher || !running) return
    const key = scope, controller = new AbortController()
    const timer = setInterval(() => void getGafferConversation(key, controller.signal).catch(() => null).then(next => { if (!controller.signal.aborted) view = next }), 5_000)
    return () => { clearInterval(timer); controller.abort() }
  })
  let handover = $state(0), poke = $state(0), seenStarts = { conversation: '', count: -1 }
  $effect(() => {
    const id = current?.conversation.id ?? '', count = startedCount
    untrack(() => {
      if (id && id === seenStarts.conversation && count > seenStarts.count) handover++
      seenStarts = { conversation: id, count }
    })
  })
  // First run, in the general chat: the welcome lists only the steps still missing before Gaffer can start work for the
  // person, and does each one where it can. The tool modes are read when the chat opens; a failed read lists nothing.
  let toolModes = $state<Record<string, string> | null>(null), toolsBusy = $state(false), toolsError = $state(''), toolsJustOn = $state(false)
  const readTools = (tools: { name: string; mode: string }[]) => { toolModes = Object.fromEntries(tools.map(tool => [tool.name, tool.mode])) }
  $effect(() => {
    if (!open || scope) return
    void getGafferTools().then(readTools).catch(() => { toolModes = null })
  })
  const toolsOn = $derived(!!toolModes && START_TOOLS.every(name => toolModes![name] && toolModes![name] !== 'off'))
  const onboardKey = () => `reet.gaffer.onboarded.v1.${userId}`
  let onboardDismissed = $state((() => { try { return localStorage.getItem(onboardKey()) === '1' } catch { return false } })())
  function dismissOnboarding() { onboardDismissed = true; try { localStorage.setItem(onboardKey(), '1') } catch { /* optional preference */ } }
  // The two starts ask the person every time; the three reads only let Gaffer find the machine, project and progress to name.
  async function turnOnStartTools() {
    if (!toolModes || toolsBusy) return
    toolsBusy = true; toolsError = ''
    const modes: Record<string, string> = Object.fromEntries(Object.entries(toolModes).filter(([, mode]) => mode !== 'off'))
    for (const name of START_TOOLS) if (!modes[name]) modes[name] = 'ask'
    for (const name of START_READS) if (!modes[name]) modes[name] = 'allow'
    try { readTools(await saveGafferTools(modes)); toolsJustOn = true }
    catch (e) { toolsError = e instanceof Error ? e.message : 'Gaffer’s tools were not changed.' }
    toolsBusy = false
  }
  function askToStart(words: string) { drafts[scope] = words; void tick().then(() => { composer?.focus(); composer?.setSelectionRange(words.length, words.length) }) }
  // Looking after a session Gaffer started: the same reviewed setup as the floor's, pre-approved when the person said so.
  let lookingAfter = $state<{ sessions: FloorSession[]; room: number } | null>(null), lookAfterBusy = $state('')
  async function lookAfter(started: GafferStartedSession) {
    if (lookAfterBusy) return
    lookAfterBusy = started.id; notice = ''
    try {
      const { goals } = await listGafferGoals()
      if (goals.some(row => row.goal.sessionId === started.id && ['active', 'needs_user'].includes(row.goal.state))) notice = 'Gaffer is already looking after that session.'
      else lookingAfter = { sessions: [{ id: started.id, agentId: started.agentId, title: started.title, state: 'running', structured: true, tool: started.tool }], room: floorRoom(goals.map(row => row.goal)) }
    } catch (e) { error = e instanceof Error ? e.message : 'Your followed sessions could not be read.' }
    lookAfterBusy = ''
  }
  const provider = $derived(settings?.providers.find(p => p.id === providerId))
  const brainsReady = $derived(!!settings?.available && !!provider?.enabled)
  const showReady = $derived(!scope && !onboardDismissed && !!settings && !!toolModes && (!brainsReady || !toolsOn || toolsJustOn))
  const dirty = $derived(!!current && (current.conversation.providerId !== providerId || current.conversation.model !== model || (current.conversation.effort ?? '') !== effort))
  const bytes = $derived(gafferMessageBytes(drafts[scope] ?? ''))
  const blocked = $derived(loadedScope !== scope || loading || sending || updating || !!running || !!pending || !!streamError || !settings?.available || !provider?.enabled || dirty || !!current?.context?.needsReview || (manualModel && !model.trim()))
  const contextLabel = $derived(current?.context?.needsReview ? 'Review context sharing' : current?.context?.grant && (current.context.grant.status || current.context.grant.history || current.context.grant.text) ? 'Selected context shared' : 'Context off · typed messages only')
  // A fresh chat is only useful when this saved conversation holds something to
  // clear: messages, a running goal or shared context. An empty chat keeps the
  // tool disabled rather than pretending to do something.
  const canStartFresh = $derived(!!current && !loading && !sending && !updating && !pending && (current.turns.length > 0 || !!current.goal || !!(current.context?.grant && (current.context.grant.status || current.context.grant.history || current.context.grant.text))))
  const brainTitle = $derived([provider?.name, model || provider?.model].filter(Boolean).join(' · ') || 'No provider chosen yet')
  const freshTitle = $derived(canStartFresh ? 'Start a fresh chat' : !current ? 'No saved chat to clear yet' : loading || sending || updating || pending ? 'Wait for this chat to settle' : 'Nothing to clear in this chat yet')

  onMount(() => {
    if (!hideLauncher) document.documentElement.setAttribute('data-gaffer-anchor',panelSide)
    const entry = (opener: HTMLElement, intent?: 'followed', ask?: string, done?: (taken: boolean) => void) => {
      inlineOpener = opener
      if (intent === 'followed') { followedOpen = true; return }
      // A Desk command bar opens this session's chat, and hands over what was typed when there is a line: it becomes the
      // chat's draft, ready to send. A different draft already there is kept until the person chooses what to do.
      const text = ask?.trim(), context = $gafferSessionContext, key = context?.id ?? ''
      if (text && key && drafts[key]?.trim() && drafts[key].trim() !== text) {
        clash = { key, text, shell: context!.title || 'this shell', machine: context!.machine ?? '', gone: false, done }
        return
      }
      // With no shell in scope the line is not taken, so the bar keeps it.
      if (text && !key) { open = true; done?.(false); return }
      if (text && drafts[key]?.trim() !== text) drafts[key] = text
      takeHandOff(!!text, done)
    }
    gafferChatEntry.set(entry)
    const arrival=new URL(location.href)
    if(arrival.pathname==='/sessions'&&arrival.searchParams.get('gaffer')==='1'){
      open=true;arrival.searchParams.delete('gaffer');history.replaceState(history.state,'',arrival)
    }
    const mq = matchMedia('(max-width:767px), (max-height:500px) and (pointer:coarse) and (orientation:landscape)'); const resize = () => phone = mq.matches
    resize(); mq.addEventListener('change', resize)
    // Give the worker the whole keyboard-visible area while typing. Returning
    // from the keyboard restores the same corner, rather than moving the mascot.
    const vv=window.visualViewport,coarse=matchMedia('(pointer:coarse)')
    let seenWidth=innerWidth,tallest=innerHeight,frame=0
    const measureKeyboard=()=>{frame=0;if(innerWidth!==seenWidth){seenWidth=innerWidth;tallest=0}tallest=Math.max(tallest,innerHeight);const focus=document.activeElement;keyboardEditing=coarse.matches&&!!focus?.closest('.pane,.chat-pane')&&((!!vv&&Math.abs(vv.scale-1)<.01&&vv.height<innerHeight*.85)||innerHeight<tallest*.85);document.documentElement.toggleAttribute('data-gaffer-editing',keyboardEditing)}
    const scheduleKeyboard=()=>{cancelAnimationFrame(frame);frame=requestAnimationFrame(measureKeyboard)}
    measureKeyboard();window.addEventListener('resize',scheduleKeyboard);vv?.addEventListener('resize',scheduleKeyboard);document.addEventListener('focusin',scheduleKeyboard);document.addEventListener('focusout',scheduleKeyboard)
    return () => { cancelAnimationFrame(frame);window.removeEventListener('resize',scheduleKeyboard);vv?.removeEventListener('resize',scheduleKeyboard);document.removeEventListener('focusin',scheduleKeyboard);document.removeEventListener('focusout',scheduleKeyboard);document.documentElement.removeAttribute('data-gaffer-editing');document.documentElement.removeAttribute('data-gaffer-anchor');gafferChatEntry.update(current => current === entry ? null : current); mq.removeEventListener('change', resize); dispose(); drafts = {}; pendingMemory.clear() }
  })
  // The floating corner reserves room on ordinary pages. An open desk hides the button, so it must not keep the reserve
  // when this widget stays mounted across the route change.
  $effect.pre(() => {
    try {
      if (hideLauncher) document.documentElement.removeAttribute('data-gaffer-anchor')
      else document.documentElement.setAttribute('data-gaffer-anchor', panelSide)
    } catch { /* no document outside a browser */ }
  })
  $effect(() => {
    if (!phone) { phoneChat = false; return }
    let frame = 0
    const update = () => { frame = 0; phoneChat = !!document.querySelector('.chat-pane') }
    update()
    const observer = new MutationObserver(() => { if (!frame) frame = requestAnimationFrame(update) })
    observer.observe(document.body, { childList: true, subtree: true })
    return () => { observer.disconnect(); cancelAnimationFrame(frame) }
  })
  $effect(() => { const key = scope, shown = open; untrack(() => { contextOpen=false; choicesOpen=false; optionsOpen=false; workerOpen=false;goalOpen=false;followedOpen=false;relay=false; if (shown) void load(key); else dispose() }) })
  $effect(() => {
    if (!open || !panel) return
    const mobile = modal, dialog = panel
    if (dialog.open) dialog.close()
    if (mobile) dialog.showModal(); else dialog.show()
    if (canAutoFocus()) void tick().then(() => { if (dialog.open && !mobile) composer?.focus({preventScroll:true}) })
  })
  function layout(size=panelSize,side=panelSide){panelSize=size;panelSide=side;layoutRevision++;if(!hideLauncher)document.documentElement.setAttribute('data-gaffer-anchor',side);try{localStorage.setItem(`reet.gaffer.layout.${userId}`,JSON.stringify({size,side}))}catch{/* optional preference */}}
  // The snap-back tool asks the drag action to return the panel (and any native
  // resize) to the saved corner without changing the saved preset itself.
  function snapPanel(){panel?.dispatchEvent(new Event('gaffer-place'))}
  function startFresh(){if(canStartFresh)freshConfirm=true}
  function phoneShell(node: HTMLDialogElement, mobile: boolean) {
    let handle: ReturnType<typeof shell>
    function update(value: boolean) { handle?.destroy?.(); node.removeAttribute('data-shell'); if (value) handle = shell(node, {sheet:'full'}); else handle = undefined }
    update(mobile)
    return { update, destroy() { handle?.destroy?.() } }
  }
  function dispose() { epoch++; request?.abort(); modelRequest?.abort(); modelEpoch++; closeStream() }
  // Focus goes back to the control that opened the panel, or to an entry that can be seen: on a touch screen's session
  // the floating launcher is hidden and the session's own Ask Gaffer may have been drawn again while the panel was open.
  function focusEntry(button?: HTMLElement) {
    const seen = (node?: HTMLElement | null): node is HTMLElement => !!node?.isConnected && node.getClientRects().length > 0
    const entry = seen(button) ? button : seen(inlineOpener) ? inlineOpener : seen(launcher) ? launcher
      : [...document.querySelectorAll<HTMLElement>('.gaffer-entry')].find(seen)
    entry?.focus({preventScroll:true})
  }
  function message(e: unknown): string { if (e instanceof UnauthorizedError) onerror?.(e); return e instanceof Error ? e.message : 'Gaffer could not reach the controller just now.' }
  function remember(key: string, value: PendingGafferSend | null) {
    if (value) pendingMemory.set(key, value); else pendingMemory.delete(key)
    writeGafferReceipt(userId, key, value)
    if (scope === key) pending = value
  }
  async function load(key = scope) {
    dispose(); const mine = epoch, controller = new AbortController(); request = controller
    loading = true; sending = false; updating = false; cancelling = false; confirming = false; freshConfirm = false; said = ''; error = ''; notice = ''; streamError = ''; loadedScope = null; view = null
    models = []; modelsError = ''; fetchingModels = false; manualModel = false
    pending = pendingMemory.get(key) ?? readGafferReceipt(userId, key)
    try {
      const [configuration, conversation] = await Promise.all([
        getGafferSettings(controller.signal),
        getGafferConversation(key, controller.signal).catch(e => { if (e instanceof ApiError && e.status === 404) return null; throw e }),
      ])
      if (mine !== epoch || controller.signal.aborted) return
      settings = configuration; view = conversation; loadedScope = key
      terminalPermission = null; terminalPermissionError = ''; allowCommandForSession = {}
      if (terminalOnly) { try { terminalPermission = await getTerminalPermission(key, controller.signal) } catch (e) { if (!(e instanceof ApiError && e.status === 401)) terminalPermissionError = e instanceof Error ? e.message : 'The terminal permission could not be read.' } }
      if (mine !== epoch || controller.signal.aborted) return
      if (handedOver) { if (terminalOnly && terminalPermission?.mode === 'read') notice = 'Commands are off for this shell. Set Commands to Ask first to let Gaffer propose them.'; handedOver = false }
      providerId = conversation?.conversation.providerId ?? configuration.providers.find(p => p.isDefault)?.id ?? ''
      model = conversation?.conversation.model ?? ''; effort = conversation?.conversation.effort ?? ''; choicesOpen = false
      if (pending) {
        const seen = conversation?.turns.find(t => t.id === pending?.id && t.conversationId === pending?.conversationId)
        if (seen) { if (!pending.text || drafts[key] === pending.text) drafts[key] = ''; remember(key, null) }
        else if (!conversation || conversation.conversation.id !== pending.conversationId) remember(key, null)
      }
      stickToBottom = true; scrollEnd()
      const active = conversation?.turns.find(t => t.state === 'running'); if (active) observe(active, mine)
    } catch (e) { if (mine === epoch && !controller.signal.aborted) error = message(e) }
    finally { if (mine === epoch) { loading = false; if (canAutoFocus() && panel?.contains(document.activeElement)) void tick().then(() => { if (mine === epoch && open && panel?.contains(document.activeElement)) composer?.focus({preventScroll:true}) }) } }
  }
  function scrollEnd() { if (stickToBottom) void tick().then(() => transcript?.scrollTo({top: current?.turns.length ? transcript.scrollHeight : 0})) }
  // The controller pings a reply stream every 10 s. Once one is heard, this long with no event at all means the connection
  // died without saying so. A check that runs late means the page was asleep, so it waits one more ping before it judges.
  const pingEvery = 10_000, silenceLimit = 25_000, lateBy = 5_000
  let watch: ReturnType<typeof setTimeout> | undefined
  function closeStream() { clearTimeout(watch); watch = undefined; stream?.close(); stream = undefined }
  function paused() { closeStream(); streamError = 'The reply connection paused. Reconnect to read Gaffer’s saved answer.' }
  function observe(turn: GafferTurn, mine = epoch) {
    closeStream(); streamError = ''
    const source = new EventSource(gafferTurnEventsURL(turn.conversationId, turn.id), {withCredentials:true}); stream = source
    // An older controller sends no ping, and its silence is never judged.
    let pinged = false
    const heard = (wait = silenceLimit) => {
      clearTimeout(watch); const due = Date.now() + wait
      watch = setTimeout(() => {
        if (Date.now() - due > lateBy) heard(pingEvery + lateBy); else paused()
      }, wait)
    }
    source.addEventListener('ping', () => { if (mine === epoch && stream === source) { pinged = true; heard() } })
    source.addEventListener('turn', event => {
      if (mine !== epoch || stream !== source || !open || !view || view.conversation.id !== turn.conversationId) return
      if (pinged) heard()
      try {
        const next = parseGafferTurn((event as MessageEvent).data, turn.conversationId, turn.id)
        view = {...view, turns: view.turns.map(t => t.id === next.id ? newerGafferTurn(t, next) : t)}; scrollEnd()
        const ask = next.tools?.find(t => t.state === 'pending')
        if (ask) said = `Gaffer asks to use ${ask.name}. Approve or decline.`; else if (next.state !== 'running') said = `Gaffer: ${gafferTurnLabel(next)}.`
        if (next.state !== 'running') {
          closeStream(); cancelling = false
          // A fresh revision is required before another send or model change.
          updating = true
          void getGafferConversation(scope, request?.signal).then(answer => {
            if (mine === epoch) view = answer
          }).catch(e => { if (mine === epoch) streamError = message(e) }).finally(() => { if (mine === epoch) updating = false })
        }
      } catch (e) { closeStream(); streamError = message(e) }
    })
    source.onerror = () => {
      source.close()
      if (mine === epoch && stream === source && open) paused()
    }
  }
  async function close() { wantedDraft = null; open = false;full=false; confirming = false; freshConfirm = false; historyOpen = false; choicesOpen = false; optionsOpen = false; workerOpen = false; goalOpen = false; followedOpen = false; relay = false; handedOver = false; dispose(); await tick(); focusEntry() }
  const efforts = $derived(gafferEfforts(provider?.kind ?? '', `Provider default${provider?.reasoningEffort ? ` · ${provider.reasoningEffort}` : ''}`))
  function chooseProvider(value: string) { providerId = value; model = ''; effort = ''; manualModel = false; invalidateModels(); if (provider?.enabled) void fetchModels() }
  function invalidateModels() { modelEpoch++; modelRequest?.abort(); fetchingModels = false; models = []; modelsError = '' }
  async function fetchModels() {
    if (!provider) return
    const p = provider; modelRequest?.abort(); const controller = new AbortController(); modelRequest = controller
    const mine = ++modelEpoch; fetchingModels = true; modelsError = ''
    try {
      const answer = await getGafferModels({id:p.id,revision:p.revision,name:p.name,kind:p.kind,baseUrl:p.baseUrl,model:p.model,reasoningEffort:p.reasoningEffort,enabled:p.enabled,localOnly:p.localOnly,allowStatus:p.allowStatus,allowSessions:p.allowSessions,allowCode:p.allowCode}, AbortSignal.any([controller.signal, AbortSignal.timeout(25_000)]))
      if (mine === modelEpoch && !controller.signal.aborted) { models = answer.models; if (!models.length) modelsError = 'No models were listed. You can enter an exact name.' }
    } catch (e) { if (mine === modelEpoch && !controller.signal.aborted) modelsError = message(e) }
    finally { if (mine === modelEpoch) fetchingModels = false }
  }
  function openChoices() {
    modelBefore = {providerId, model, effort, manual:manualModel}; choicesOpen = true
    if (provider?.enabled) void fetchModels()
  }
  function closeChoices() {
    if (modelBefore) { providerId=modelBefore.providerId; model=modelBefore.model; effort=modelBefore.effort; manualModel=modelBefore.manual }
    choicesOpen=false; invalidateModels(); void tick().then(()=>modelButton?.focus({preventScroll:true}))
  }
  async function applyChoice(event: SubmitEvent) {
    event.preventDefault()
    if (!provider?.enabled || (manualModel && !model.trim())) return
    const mine = epoch; updating = true; error = ''; notice = ''
    try {
      if (current) {
        const answer = await configureGafferConversation(current.conversation, providerId, model, request?.signal, effort)
        if (mine !== epoch) return
        view=answer; providerId=answer.conversation.providerId; model=answer.conversation.model; effort=answer.conversation.effort ?? ''
      }
      if (mine === epoch) { choicesOpen=false;relay=false; invalidateModels(); notice='Choice of brains saved.'; void tick().then(()=>modelButton?.focus({preventScroll:true})) }
    } catch (e) { if (mine === epoch) error = message(e) }
    finally { if (mine === epoch) updating = false }
  }
  async function contextChoices(){
    if(loading||sending||updating||dirty)return
    if(manualModel&&!model.trim()){openChoices();error='Enter an exact model name first.';return}
    if(!current&&!provider?.enabled){openChoices();return}
    const mine=epoch;updating=true;error=''
    try{
      if(!current){const v=await createGafferConversation(scope,providerId,model,request?.signal,effort);if(mine!==epoch)return;view=v}
      if(mine===epoch)contextOpen=true
    }catch(e){if(mine===epoch)error=message(e)}finally{if(mine===epoch)updating=false}
  }
  async function workerChoices(){
    optionsOpen=false
    if(loading||sending||updating||dirty||!scope)return
    const mine=epoch;updating=true;error=''
    try{if(!current){const c=await createGafferConversation(scope,providerId,model,request?.signal,effort);if(mine!==epoch)return;view=c}if(mine===epoch)workerOpen=true}catch(e){if(mine===epoch)error=message(e)}finally{if(mine===epoch)updating=false}
  }
  async function workerPermissionSaved(){
    relay=false;const mine=epoch,key=scope;updating=true
    try{const fresh=await getGafferConversation(key,request?.signal);if(mine===epoch)view=fresh}catch(e){if(mine===epoch)error=message(e)}finally{if(mine===epoch)updating=false}
  }
  $effect(()=>{
    if(!open||!current?.messages?.some(m=>m.state==='queued'||m.state==='sending'))return
    const id=current.conversation.id,key=scope,mine=epoch
    const timer=setInterval(()=>{if(loading||sending||updating)return;void getWorkerSettings(`/api/v2/gaffer/conversations/${encodeURIComponent(id)}/worker`,request?.signal).then(next=>{if(mine===epoch&&view?.conversation.id===id)view={...view,messages:next.messages}}).catch(()=>{/* the next poll, 3 s on, tries again; a reply stream is not involved */})},3000)
    return()=>clearInterval(timer)
  })
  // `draft` is a goal the session overview wrote for the person; the editor opens with it and nothing is started.
 let goalDraft=$state(''),wantedDraft=$state<{id:string;text:string}|null>(null),goalSeen=0
 // `quick` is the composer's own control with looking-after pre-approved: a session with no goal yet starts at once
 // with the usual goal and limits. Chat options still opens the review first.
 let goalQuick=$state(false)
 async function goalChoices(draft='',quick=false){
 goalQuick=quick&&!draft&&!current?.goal
 optionsOpen=false
 if(loading||sending||updating||dirty||!scope)return
 goalDraft=draft
 const mine=epoch;updating=true;error=''
 try{if(!current){const c=await createGafferConversation(scope,providerId,model,request?.signal,effort);if(mine!==epoch)return;view=c}if(mine===epoch)goalOpen=true}catch(e){if(mine===epoch){error=message(e);if(draft){goalDraft='';void copyText(draft).then(ok=>{if(ok&&mine===epoch)notice='The goal could not be opened here, so it was copied instead.'})}}}finally{if(mine===epoch)updating=false}
 }
 // The overview asks for the follow-up editor for the chat session Gaffer is showing. Answering at once says it is ours; the editor opens
 // as soon as the chat has loaded, which is why this only records the wish.
 $effect(()=>{
  const ask=$goalPrefill,ctx=$gafferSessionContext
  if(!ask||ask.nonce<=goalSeen||!ctx||ask.sessionId!==ctx.id)return
  goalSeen=ask.nonce
  const taken=untrack(()=>!!ctx.structured&&settings?.available!==false&&!!ask.text.trim())
  if(taken)untrack(()=>{generalFor=null;wantedDraft={id:ctx.id,text:ask.text};open=true})
  ask.answer?.(taken)
 })
 $effect(()=>{
  if(wantedDraft===null||!open||goalOpen||!scope||loadedScope!==scope||loading||sending||updating||dirty)return
  // A wish made for another session (Gaffer was moved on before the chat loaded) is dropped, not carried to this one.
  const wish=wantedDraft;wantedDraft=null
  if(wish.id===scope)void untrack(()=>goalChoices(wish.text))
 })
 // Stopping the goal from the chat is the same act as the Goal editor's Stop: it removes queued instructions and leaves the worker running.
 async function stopFollowing(){
 const goal=current?.goal
 if(!goal||updating)return
 const mine=epoch;updating=true;error='';notice=''
 // Moved to another chat before the answer: the goal is stopped all the same, so the lists that show it are still told.
 try{const {providerId:p,providerRevision:pr,model:m,contextRevision:cr,workerRevision:wr}=goal;const next=await controlGafferGoal(goal.conversationId,goal.revision,'stop',{providerId:p,providerRevision:pr,model:m,contextRevision:cr,workerRevision:wr},true);if(mine!==epoch){window.dispatchEvent(new Event(GAFFER_GOALS_CHANGED));return}if(view)view={...view,goal:next.goal??undefined};notice='Stopped following this session. The working agent keeps running.';await goalChanged()}catch(e){if(mine===epoch)error=message(e)}finally{if(mine===epoch)updating=false}
 }
 async function goalChanged(){
 window.dispatchEvent(new Event(GAFFER_GOALS_CHANGED))
 const mine=epoch,key=scope;updating=true
 try{const fresh=await getGafferConversation(key,request?.signal);if(mine!==epoch)return;view=fresh;const live=fresh.turns.find(t=>t.state==='running');if(live&&!stream)observe(live,mine)}catch(e){if(mine===epoch)error=message(e)}finally{if(mine===epoch)updating=false}
 }
 $effect(()=>{
 if(!open||current?.goal?.state!=='active')return
 const id=current.conversation.id,mine=epoch
 let reading=false
 return visiblePoll(()=>{if(reading||loading||sending||updating)return;reading=true;void getGafferGoal(id,request?.signal).then(async next=>{if(mine!==epoch||view?.conversation.id!==id)return;const previous=view.goal;view={...view,goal:next.goal??undefined};if(previous?.activeTurnId!==next.goal?.activeTurnId||previous?.usedReviews!==next.goal?.usedReviews||previous?.summary!==next.goal?.summary)await goalChanged()}).catch(e=>{if(mine===epoch)error=message(e)}).finally(()=>reading=false)},4000)
 })
  async function contextSaved(){contextOpen=false;await load(scope);notice='Context sharing updated. The working agent keeps running.'}
  // Enter sends and never starts a new line; Shift+Enter keeps the line break.
  // The send guard still decides whether the message is admitted.
  function composeKey(event: KeyboardEvent) {
    if (!gafferSendKey(event)) return
    event.preventDefault()
    void send()
  }
  // `again` is the prompt of a failed turn: it is sent as it was, and a draft being typed is left alone.
  async function send(existing?: PendingGafferSend, again?: string) {
    if (!existing && (blocked || (again === undefined && (!drafts[scope]?.trim() || bytes > 8000)))) return
    const mine = epoch, key = scope, text = existing?.text ?? again ?? drafts[key] ?? ''
    // Cleared so that the same words for the next turn are a change, and are announced again.
    sending = true; error = ''; notice = ''; said = ''
    let admitted = false, accepted = false
    try {
      let answer = current
      if (!answer) answer = await createGafferConversation(key, providerId, model, request?.signal, effort)
      if (mine !== epoch) return
      view = answer
      const receipt: PendingGafferSend = existing ?? {conversationId:answer.conversation.id,id:gafferMessageId(),revision:answer.conversation.revision,text,...(relay?{relay:true}:{})}
      remember(key, receipt); admitted = true;relay=false
      const turn = await sendGafferMessage({...answer.conversation,revision:receipt.revision}, receipt.id, text, request?.signal,receipt.relay??false)
      if (mine !== epoch) return
      if (turn.id !== receipt.id || turn.conversationId !== receipt.conversationId) throw new Error('The message receipt did not match. Check delivery before sending again.')
      accepted = true
      remember(key, null); if (drafts[key] === text) drafts[key] = ''; stickToBottom = true
      view = {...answer, turns:[...answer.turns.filter(t => t.id !== turn.id),turn]}; scrollEnd()
      if (turn.state === 'running') observe(turn, mine)
      else { updating = true; const fresh = await getGafferConversation(key, request?.signal); if (mine === epoch) { view = fresh; updating = false } }
    } catch (e) {
      if (mine !== epoch) return
      // Gateway/server failures cannot prove the controller rejected a send.
      // Keep its original receipt until a read confirms the saved outcome.
      if (admitted && !existing && e instanceof ApiError && [400,401,403,404,409,413,422,429].includes(e.status)) remember(key, null)
      if (accepted) streamError = 'Reload the saved conversation before sending another message.'
      error = message(e)
    } finally { if (mine === epoch) { sending = false; updating = false } }
  }
  async function cancelAnswer() {
    if (!current || !running) return
    const mine = epoch; cancelling = true; error = ''
    try { await cancelGafferAnswer(current.conversation, running.id, request?.signal); if (mine === epoch) notice = 'Cancellation requested. Waiting for the saved outcome.' }
    catch (e) { if (mine === epoch) { cancelling = false; error = message(e) } }
  }
  async function removeConversation(fresh = false) {
    if (!current) return
    const mine = epoch, key = scope; updating = true; confirming = false; freshConfirm = false; error = ''; streamError = ''; cancelling = false
    try { await removeGafferConversation(current.conversation, request?.signal); if (mine === epoch) { closeStream(); remember(key, null); view = null; drafts[key] = ''; notice = fresh ? 'Fresh chat ready. Ask away.' : 'Conversation removed. Fresh brew, fresh start.'; if (fresh && canAutoFocus()) void tick().then(() => composer?.focus({preventScroll:true})) } }
    catch (e) { if (mine === epoch) error = message(e) }
    finally { if (mine === epoch) updating = false }
  }
</script>

{#if !hideLauncher}<div class="gaffer-anchor-space" data-gaffer-space aria-hidden="true"></div>{/if}
{#if !hideLauncher&&!open&&!keyboardEditing&&!phoneChat}
  <button class="gaffer-launcher" data-side={panelSide} bind:this={launcher} use:keepLauncherClear={{avoid: true}} aria-label="Ask Gaffer" aria-haspopup="dialog" title="Ask Gaffer" onclick={() => open = true}>
    <GafferCompanionAvatar size={56} mood={awayMood}/>
  </button>
{/if}
{#if open}
  <dialog class="gaffer-chat" data-size={panelSize} data-side={panelSide} data-full={full||undefined} bind:this={panel} use:keepLauncherClear={{dock: true}} use:phoneShell={modal} use:moveGafferPanel={{reset:`${panelSize}:${panelSide}:${full}:${phone}:${layoutRevision}`,modal}} aria-labelledby="gaffer-chat-title" aria-modal={modal ? 'true' : 'false'} oncancel={event => {event.preventDefault(); void close()}} onkeydown={event => { if (event.key === 'Escape') {event.preventDefault(); event.stopPropagation(); void close()} }}>
    <header class="chat-head" data-shell-head data-gaffer-drag>
      <button class="identity" type="button" data-gaffer-move disabled={modal} aria-keyshortcuts="ArrowLeft ArrowRight ArrowUp ArrowDown" aria-label="Move Gaffer panel with arrow keys or by dragging" title={modal ? 'Gaffer moves with the screen on this size' : 'Drag to move · arrow keys nudge · double-click to snap back'}><span class="identity-portrait"><GafferChatPortrait variant="bust" phase={chatPhase} {handover} greet={false}/></span></button>
      <div class="heading"><h2 id="gaffer-chat-title">Gaffer</h2><p class="scope-title" title={`${scopeTitle} · ${brainTitle}`}>{#if scope}{scopeTitle}{:else}General chat · <a class="follow-scope" href="/factory" title="Open the Factory: every pipeline Gaffer runs and every session it looks after">Factory <span aria-hidden="true">›</span></a>{/if}</p></div>
      <div class="head-actions" role="group" aria-label="Gaffer panel tools">
        <button class="icon" type="button" bind:this={freshButton} aria-label="New conversation" title={freshTitle} aria-haspopup="dialog" disabled={!canStartFresh} onclick={startFresh}><svg aria-hidden="true" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="M12 5v14M5 12h14" /></svg></button>
        <button class="icon" bind:this={historyButton} aria-label="Conversation history" title="Conversation history" aria-haspopup="dialog" onclick={() => historyOpen = true}><svg aria-hidden="true" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="M3 11a9 9 0 1 1 2.6 7M3 4v7h7M12 7v5l3 2" /></svg></button>
        <button class="icon" bind:this={optionsButton} aria-label="Chat options" title="Chat options" aria-haspopup="dialog" onclick={() => optionsOpen=true}><svg aria-hidden="true" width="18" height="18" viewBox="0 0 24 24" fill="currentColor"><circle cx="5" cy="12" r="1.6"/><circle cx="12" cy="12" r="1.6"/><circle cx="19" cy="12" r="1.6"/></svg></button>
        <button class="icon expand" aria-label={full ? 'Restore panel' : 'Full screen'} aria-pressed={full} title={full ? 'Restore panel' : 'Full screen'} onclick={() => full = !full}><svg aria-hidden="true" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d={full ? 'M4 10h6V4M20 14h-6v6M10 10 3 3m11 11 7 7' : 'M14 4h6v6M10 20H4v-6M20 4l-7 7M4 20l7-7'} /></svg></button>
        <button class="icon" data-shell-close aria-label="Close Gaffer" title="Close the panel; keep the current answer running" onclick={() => void close()}><svg aria-hidden="true" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"><path d="M6 6l12 12M18 6L6 18" /></svg></button>
      </div>
    </header>
      <div class="conversation-body" data-shell-body>
      <p class="sr-only" role="status">{said}</p>
      {#if following}
        <div class="follow-bar" role="status" data-state={following.state}>
          <span class="follow-dot" aria-hidden="true"></span>
          <p>Following <strong title={following.label}>{following.label}</strong>{#if following.state === 'paused'} · paused{:else if following.state === 'needs_user'} · needs you{:else if following.state === 'limit'} · limit reached{/if}</p>
          <button type="button" class="quiet" disabled={updating} title="Stop Gaffer looking after this session. Queued goal instructions are removed; the working agent keeps running." onclick={() => void stopFollowing()}>{updating ? 'Stopping…' : 'Stop'}</button>
        </div>
      {/if}
      <!-- svelte-ignore a11y_no_noninteractive_tabindex (The scrolling history must be reachable with a keyboard.) -->
      <div class="transcript" bind:this={transcript} data-shell-body onscroll={() => {if (transcript) stickToBottom = transcript.scrollHeight - transcript.scrollTop - transcript.clientHeight < 90}} tabindex="0" role="region" aria-label="Gaffer conversation messages">
        {#if loading}<p class="empty finding" role="status"><GafferCompanionAvatar size={36} mood="reading"/>Finding our place…</p>
        {:else if loadedScope === scope && !error && !current?.turns.length}<div class="welcome"><button class="welcome-portrait" type="button" aria-label="Say ey up to Gaffer" title="Say ey up" onclick={() => poke++}><GafferChatPortrait {poke} /></button><div class="welcome-copy"><h3>Ey up. I’m Gaffer.</h3><p>Talk it through, question the plan, or ask for a second pair of eyes.</p>{#if scope}<p class="note">Choose “Look after this session” to review access and set a goal in one place.</p>{:else}<p class="note">Ask me to start an agent session on one of your machines or a Factory outcome, and I’ll look after it.</p>{#if showReady}<section class="ready" aria-labelledby={`${contextDescriptionId}-ready`}><h4 id={`${contextDescriptionId}-ready`}>Before I can start work for you</h4><ol>
            <li class:done={brainsReady}><span class="ready-mark" aria-hidden="true">{brainsReady ? '✓' : '1'}</span><div><p><strong>Choose my brains</strong>{brainsReady ? ` · ${provider?.name}` : ''}</p>{#if !brainsReady}<p class="note">A model provider and its key. Nothing is sent until you write to me.</p><a class="btn" href="/account/gaffer">Set up Gaffer</a>{/if}</div></li>
            <li class:done={toolsOn}><span class="ready-mark" aria-hidden="true">{toolsOn ? '✓' : '2'}</span><div><p><strong>Let me start work</strong>{toolsOn ? ' · I ask you first' : ''}</p>{#if toolsOn}{#if toolsJustOn}<p class="note" role="status">Done. I’ll show you each start before it runs. <a href="/account/gaffer">Change in Gaffer settings</a></p>{/if}{:else}<p class="note">Starting sessions and outcomes, each one asking you first, and reading your machines and Factory projects to fill them in.</p><div class="ready-actions"><button class="btn primary" type="button" disabled={toolsBusy} onclick={() => void turnOnStartTools()}>{toolsBusy ? 'Turning on…' : 'Turn it on'}</button><a class="quiet" href="/account/gaffer">Choose tools one by one</a></div>{#if toolsError}<p class="turn-error" role="alert">{toolsError}</p>{/if}{/if}</div></li>
          </ol>{#if !toolsJustOn}<button class="quiet ready-skip" type="button" onclick={dismissOnboarding}>Just chat for now</button>{/if}</section>{/if}<div class="floor-entry">{#if toolsOn}<button class="btn" type="button" onclick={() => askToStart('Start an agent session on ')}>Start an agent session</button>{/if}<a class="btn" href="/factory?outcome=1">New Factory outcome</a><a class="btn" href="/factory">View Factory</a></div>{/if}</div></div>{/if}
        {#if loadedScope === scope}{#each current?.turns ?? [] as turn (turn.id)}
          <article class="turn">
            <div class="user-message"><p class="speaker">{turn.goalId?'Goal review':'You'}</p><p class="message-text">{turn.prompt}</p></div>
            <div class="gaffer-message"><div class="reply-head"><p class="speaker"><GafferCompanionAvatar size={36} mood={turn.state==='running' ? turn.answer ? 'talking' : 'thinking' : turn.state==='failed' ? 'worried' : ''} lively={turn.id===lastTurn?.id}/>Gaffer</p><span class="state" class:bad={turn.state === 'failed'}>{gafferTurnLabel(turn)}</span></div>
              {#if turn.answer}<GafferProse text={turn.answer} />{:else if turn.state === 'running'}<p class="thinking" role="status">Putting the thinking cap on…</p>{/if}
              {#if turn.error}<p class="turn-error" role="status">{turn.error}</p>{/if}
              {#if turn.state==='failed'&&!turn.goalId&&turn.id===current?.turns.at(-1)?.id}<button class="btn" type="button" disabled={blocked} onclick={() => void send(undefined, turn.prompt)}>Try again</button>{/if}
              {#if turn.cut}<p class="turn-error">This reply reached its output limit and may be incomplete.</p>{/if}
              {#each turn.tools ?? [] as tool (tool.id)}{@const started = gafferStartedSession(tool)}<div class="tool-call" class:pending={tool.state === 'pending'}>
                <p class="tool-head"><strong>{tool.state === 'pending' ? 'Gaffer asks to use' : tool.state === 'denied' ? 'Not allowed' : tool.state === 'declined' ? 'You declined' : tool.state === 'failed' ? 'Tool failed' : tool.state === 'approved' ? 'Running' : 'Gaffer used'}</strong> <code>{tool.name}</code></p>
                {#if tool.terminalAction?.kind === 'command'}<pre class="terminal-command">{tool.terminalAction.command}</pre>{/if}
                {#if tool.args && tool.args !== '{}'}<pre class="tool-args" aria-label={`Arguments for ${tool.name}`}>{toolArgs(tool.args)}</pre>{/if}
                {#if tool.state === 'pending'}<p class="note">Nothing has run. Approve runs exactly this {tool.terminalAction?.kind === 'command' ? 'command' : 'call'} once.</p>
                  {#if tool.terminalAction?.kind === 'command'}<label class="allow-session"><input type="checkbox" bind:checked={allowCommandForSession[tool.id]} /> Allow commands in this session from now on</label>{/if}
                  <div class="tool-actions"><button class="btn primary" type="button" disabled={!!answering} onclick={() => void answerTool(turn.id, tool.id, true)}>{answering === tool.id ? 'Running…' : 'Approve'}</button><button class="btn" type="button" disabled={!!answering} onclick={() => void answerTool(turn.id, tool.id, false)}>Decline</button></div>
                {:else if tool.result}<details class="tool-result"><summary>{tool.state === 'failed' ? 'Why it failed' : 'Result'}</summary><pre>{tool.result}</pre></details>{/if}
                {#if started}<div class="started"><p><span class="started-mark" aria-hidden="true">✓</span> <strong>{started.title}</strong> started{started.machine ? ` on ${started.machine}` : ''}.</p><div class="tool-actions"><button class="btn primary" type="button" disabled={!!lookAfterBusy} onclick={() => void lookAfter(started)}>{lookAfterBusy === started.id ? 'Checking…' : 'Look after it'}</button><a class="btn" href={started.href}>Open session</a></div></div>
                {:else if tool.name === 'reet_start_outcome' && tool.state === 'ran'}<div class="started"><p><span class="started-mark" aria-hidden="true">✓</span> Outcome started. I follow it stage by stage in Factory.</p><div class="tool-actions"><a class="btn" href="/factory">View Factory</a></div></div>{/if}
              </div>{/each}
              {#if turn.workerGrantRevision&&turn.state!=='running'&&!updating&&!loading&&!streamError&&!current?.messages?.some(m=>m.turnId===turn.id)}<p class="note">No worker instruction was queued for this request.</p>{/if}
              {#each current?.messages?.filter(m=>m.turnId===turn.id)??[] as instruction (instruction.id)}<details class="worker-receipt"><summary>Worker instruction · {instruction.state==='sent'?'accepted':instruction.state}</summary><p class="message-text">{instruction.text}</p><p class="note">{instruction.note||'Acceptance is not completion. Read Worker messages for the current delivery state.'}</p><button class="quiet" type="button" onclick={()=>void workerChoices()}>Worker messages</button></details>{/each}
              <div class="reply-foot">{#if turn.answer}<CopyButton text={turn.answer} label="Copy Gaffer reply" />{/if}
                <details class="reply-details"><summary>Reply details</summary><p>{turn.providerName} · {turn.model}</p><p>{formatWhen(turn.startedAt,timeZone,dateFormat)}</p>
                  {#if turn.state !== 'running'}<p>{turn.usageReported ? `${turn.inputTokens} input · ${turn.outputTokens} output tokens` : 'Usage not reported'}</p>{/if}
                  {#if turn.context}<p>Retained context · read {formatWhen(turn.context.readAt,timeZone,dateFormat)}{turn.context.lastSeq?` · through event #${turn.context.lastSeq}`:''}{turn.context.truncated?' · trimmed or incomplete':''}</p>{/if}
                </details>
              </div>
            </div>
          </article>
        {/each}{/if}
      </div>

      {#if error}<div class="feedback bad" role="alert"><p>{error}</p><button class="quiet" onclick={() => void load()}>Reload conversation</button></div>{/if}
      {#if streamError}<div class="feedback" role="alert"><p>{streamError}</p><button class="btn" onclick={() => void load()}>Reconnect reply</button></div>{/if}
      {#if notice}<p class="notice" role="status">{notice}</p>{/if}
      {#if pending && !sending}<div class="feedback uncertain" role="alert"><strong>Message delivery is unconfirmed.</strong><p>Check the saved conversation before sending another message. Gaffer will not resend it automatically.</p><button class="btn" onclick={() => void load()}>Check delivery</button>{#if pending.text}<button class="quiet" onclick={() => void send(pending!)}>Send same message safely</button>{/if}</div>{/if}
      {#if settings && !settings.providers.length}{#if !showReady}<div class="setup"><p>Nowt configured yet. Choose Gaffer’s brains first.</p><a class="btn" href="/account/gaffer">Set up Gaffer</a></div>{/if}
      {:else if settings && (!settings.available || !provider?.enabled)}<p class="feedback" role="status">{!settings.available ? 'Provider-key storage is unavailable. Check Gaffer settings.' : 'Choose an enabled Gaffer provider to continue.'} <a href="/account/gaffer">Gaffer settings →</a></p>{/if}
      {#if terminalPermissionError}<p class="feedback" role="alert">{terminalPermissionError}</p>{/if}
      </div>
      <form class="composer" data-shell-foot onsubmit={event => {event.preventDefault(); void send()}}>
        {#if relay}<p class="request-mode" role="status">One worker message enabled for this request.<button class="quiet" type="button" onclick={()=>relay=false}>Cancel</button></p>{/if}
        <label class="sr-only" for="gaffer-message">Message Gaffer</label>
        <p class="sr-only" id={composeHelpId}>Enter sends your message. Shift plus Enter adds a new line.</p>
        <textarea id="gaffer-message" bind:this={composer} value={drafts[scope] ?? ''} oninput={event => drafts[scope] = event.currentTarget.value} disabled={sending || loading} rows="2" placeholder="Talk it through with Gaffer…" aria-describedby={composeHelpId} title="Enter to send · Shift + Enter for a new line" onkeydown={composeKey}></textarea>
        <div class="compose-actions">
          <div class="compose-tools"><button class="model-control" bind:this={modelButton} type="button" aria-label={`Model: ${model || provider?.model || 'Choose model'}`} aria-haspopup="dialog" title={`Gaffer: ${provider?.name || 'Choose a provider'} · ${model || provider?.model || 'Choose a model'}`} disabled={loading||sending||updating} onclick={openChoices}><span>{model || provider?.model || 'Choose model'}</span><svg aria-hidden="true" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="m6 9 6 6 6-6"/></svg></button>
            {#if terminalOnly && terminalPermission}<label class="terminal-permission"><span>Commands</span><select aria-label="Terminal command permission" disabled={terminalPermissionBusy||loading||sending||updating||!!running} value={terminalPermission.mode} onchange={e=>void setTerminalMode((e.currentTarget as HTMLSelectElement).value as TerminalPermissionMode)}><option value="read">Off</option><option value="propose">Ask first</option><option value="update">Allow</option></select></label>{/if}
          {#if scope&&!terminalOnly}<button class="context-control" class:shared={current?.goal?.state==='active'} type="button" aria-label={current?.goal?`${current.goal.state==='active'?'Gaffer following':current.goal.state==='needs_user'?'Goal needs you':current.goal.state==='limit'?'Goal limit reached':`Goal ${current.goal.state}`} · ${current.goal.usedReviews}/${current.goal.maxReviews} reviews`:'Look after this session'} title="Look after this session" aria-haspopup="dialog" disabled={loading||sending||updating||dirty} onclick={()=>void goalChoices('',$gafferStanding)}><span class="context-dot" aria-hidden="true"></span><span>{current?.goal?(current.goal.state==='active'?'Following':current.goal.state==='needs_user'?'Needs you':current.goal.state==='limit'?'Limit reached':current.goal.state):'Look after'}</span></button>{:else if !scope}          <button class="context-control" bind:this={contextButton} class:attention={current?.context?.needsReview} class:shared={contextLabel==='Selected context shared'} type="button" aria-describedby={contextDescriptionId} aria-haspopup="dialog" title={contextLabel} disabled={loading||sending||updating||dirty} onclick={()=>void contextChoices()}><span class="context-dot" aria-hidden="true"></span><span>{current?.context?.needsReview?'Review context':contextLabel==='Selected context shared'?'Context on':'Context off'}</span></button>{/if}<span id={contextDescriptionId} class="sr-only">{contextLabel}</span></div>
          {#if running}<button class="send-control stop" type="button" aria-label="Cancel answer" title="Cancel Gaffer’s answer" disabled={cancelling || sending} onclick={() => void cancelAnswer()}><svg aria-hidden="true" width="16" height="16" viewBox="0 0 24 24" fill="currentColor"><rect x="5" y="5" width="14" height="14" rx="2"/></svg></button>{:else}<button class="send-control" aria-label="Send message" title="Send message · Enter" disabled={blocked || !drafts[scope]?.trim() || bytes > 8000}><svg aria-hidden="true" width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 19V5m-6 6 6-6 6 6"/></svg></button>{/if}
        </div>
        {#if bytes>7200||dirty}<p class="compose-hint" class:bad={bytes>8000}>{bytes>7200?`${bytes.toLocaleString()} / 8,000 bytes`:'Apply your model choice first'}</p>{/if}
      </form>

  </dialog>
{/if}
{#if historyOpen}<GafferChatHistory {timeZone} {dateFormat} activeSession={$gafferSessionContext} currentScope={scope} onselect={value=>{generalFor=value==='general'?($gafferSessionContext?.id??null):null;historyOpen=false;open=true}} onerror={message} onclose={()=>{historyOpen=false;void tick().then(()=>focusEntry(open ? historyButton : undefined))}} onremoved={c => { if (current?.conversation.id === c.id || pending?.conversationId === c.id) { remember(scope, null); drafts[scope] = ''; void load() } }} />{/if}
{#if clash}<ConfirmDialog title={clash.gone ? `${clashPlace} is no longer in view` : `Gaffer already has a draft for ${clashPlace}`}
  body={clash.gone ? 'Nothing was handed over, and its draft is unchanged. Your line is below if you want it.' : 'Append adds your line after the draft. Replace swaps the draft for your line. Nothing is sent or run until you say so.'}
  cancelLabel={clash.gone ? 'Close' : 'Cancel'} confirmLabel={clash.gone ? 'Copy line' : 'Append'} secondaryLabel={clash.gone ? undefined : 'Replace'}
  oncancel={() => settleClash(null)} onsecondary={() => settleClash('replace')}
  onconfirm={() => { if (!clash?.gone) { settleClash('append'); return } const text = clash.text; settleClash(null); void copyText(text) }}>
  <dl class="clash">{#if !clash.gone}<dt>Draft in Gaffer</dt><dd>{drafts[clash.key]}</dd>{/if}<dt>Your line</dt><dd>{clash.text}</dd></dl>
</ConfirmDialog>{/if}
{#if confirming && current}<ConfirmDialog title="Remove this Gaffer conversation?" body="This deletes its messages and stops its current answer. Your working agent keeps running. Provider credits already used cannot be recovered." confirmLabel="Remove conversation" danger oncancel={() => confirming = false} onconfirm={() => void removeConversation()} />{/if}
{#if lookingAfter}<GafferFloorReview auto={$gafferStanding} sessions={lookingAfter.sessions} room={lookingAfter.room} {userId} onstarted={() => { notice = 'Gaffer is looking after it now.' }} onclose={() => { lookingAfter = null }} />{/if}
{#if freshConfirm && current}<ConfirmDialog title="Start a new Gaffer conversation?" body="This clears the saved messages, shared context and any session goal for this chat, and stops its current answer. Your working agent keeps running. Provider credits already used cannot be recovered." confirmLabel="Start fresh chat" danger oncancel={() => {freshConfirm = false; void tick().then(() => freshButton?.focus({preventScroll:true}))}} onconfirm={() => void removeConversation(true)} />{/if}

{#if contextOpen && current}<WorkspaceDialog title="What Gaffer can read" onclose={()=>{contextOpen=false;void tick().then(()=>contextButton?.focus({preventScroll:true}))}}><ContextSharing {timeZone} {dateFormat} path={`/api/v2/gaffer/conversations/${encodeURIComponent(current.conversation.id)}/context`} gaffer onchanged={contextSaved}/></WorkspaceDialog>{/if}

{#if choicesOpen && settings}<WorkspaceDialog title="Gaffer model" onclose={closeChoices}>
        <form class="choices" onsubmit={applyChoice}>
          <fieldset disabled={!!running || sending || updating || !!pending}>
            <label>Gaffer provider<select aria-label="Gaffer provider" value={providerId} onchange={event => chooseProvider(event.currentTarget.value)}><option value="">Choose a provider</option>{#if providerId && !settings.providers.some(p => p.id === providerId)}<option value={providerId}>Unavailable provider</option>{/if}{#each settings.providers as p}<option value={p.id} disabled={!p.enabled}>{p.name}{p.enabled ? '' : ' · paused'}</option>{/each}</select></label>
            <div class="model-head"><label for="gaffer-chat-model">Gaffer model</label><button class="quiet" type="button" disabled={!provider?.enabled || fetchingModels} onclick={() => void fetchModels()}>{fetchingModels ? 'Reading…' : 'Fetch models'}</button></div>
            <select id="gaffer-chat-model" value={manualModel ? '__manual__' : model} onchange={event => {manualModel = event.currentTarget.value === '__manual__'; if (!manualModel) model = event.currentTarget.value}}>
              <option value="">Provider default{provider ? ` · ${provider.model}` : ''}</option>
              {#if model && !models.includes(model)}<option value={model}>{model} · current choice</option>{/if}{#each models as id}<option value={id}>{id}</option>{/each}<option value="__manual__">Enter a model name…</option>
            </select>
            {#if manualModel}<label>Exact Gaffer model<input value={model} oninput={event => model = event.currentTarget.value} required maxlength="256" autocomplete="off" /></label>{/if}
            {#if modelsError}<p class="bad" role="status">{modelsError}</p>{/if}
            <label>Reasoning effort<select aria-label="Reasoning effort" bind:value={effort}>{#each efforts as [value, label] (value)}<option {value}>{label}</option>{/each}</select></label>
            <p class="note">Your next message shares this Gaffer conversation’s history with the chosen provider. Working-agent settings stay separate.</p>
            <div class="model-actions"><button class="btn" type="button" onclick={closeChoices}>Cancel</button><button class="btn primary" disabled={!!running || sending || updating || !!pending || (current && !dirty) || !provider?.enabled || (manualModel && !model.trim())}>{updating ? 'Saving…' : current ? 'Apply choice' : 'Use model'}</button></div>
          </fieldset>
          <a href="/account/gaffer">Manage providers and keys →</a>
        </form>
</WorkspaceDialog>{/if}
{#if optionsOpen}<WorkspaceDialog title="Chat options" onclose={()=>{optionsOpen=false;void tick().then(()=>optionsButton?.focus({preventScroll:true}))}}>
  <div class="chat-options"><p><strong>{scopeTitle}</strong></p>
    {#if scope && $gafferSessionContext}<p>Working agent: {toolName($gafferSessionContext.tool)||'Agent'} · {$gafferSessionContext.model||'Model not reported'}</p>{/if}
    <p>Gaffer: {provider?.name||'Choose a provider'} · {model||provider?.model||'Choose a model'}</p>
    <p>Your critical buddy, with a brew standing by. Closing the panel keeps the current answer running.</p>
    <a class="btn" href="/account/gaffer">Gaffer settings</a>
    {#if !modal}<div class="panel-layout"><div class="panel-sizes" role="group" aria-label="Gaffer panel size">{#each [['compact','Compact'],['comfortable','Default'],['expanded','Expanded']] as [value,label]}<button type="button" aria-pressed={panelSize===value} onclick={()=>layout(value as GafferPanelSize)}>{label}</button>{/each}</div><div class="panel-position" role="group" aria-label="Panel position"><button type="button" aria-label="Place Gaffer on the left" title="Dock Gaffer on the left" aria-pressed={panelSide==='left'} onclick={()=>layout(panelSize,'left')}><svg aria-hidden="true" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="3" width="18" height="18" rx="2.5" /><path d="M9 3v18" /></svg></button><button type="button" aria-label="Place Gaffer on the right" title="Dock Gaffer on the right" aria-pressed={panelSide==='right'} onclick={()=>layout(panelSize,'right')}><svg aria-hidden="true" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="3" width="18" height="18" rx="2.5" /><path d="M15 3v18" /></svg></button><button class="snap" type="button" aria-label="Snap Gaffer back to its corner" title="Reset a moved or resized panel" onclick={snapPanel}><svg aria-hidden="true" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="M3 12a9 9 0 1 0 2.6-6.4" /><path d="M3 4v5h5" /></svg></button></div></div>{/if}
    {#if scope&&!terminalOnly}<button class="btn" type="button" disabled={loading||sending||updating||dirty} onclick={()=>void goalChoices()}>Look after this session</button><details><summary>Advanced session controls</summary><div class="chat-options"><button class="btn" type="button" disabled={loading||sending||updating||dirty} onclick={()=>void workerChoices()}>Worker messages</button><button class="btn" type="button" title={contextLabel} aria-describedby={contextDescriptionId} disabled={loading||sending||updating||dirty} onclick={()=>{optionsOpen=false;void contextChoices()}}>Context sharing</button></div></details>{/if}
    <button class="btn" type="button" onclick={()=>{optionsOpen=false;followedOpen=true}}>Factory floor</button>
    {#if current}<button class="btn remove" aria-label="Remove conversation" disabled={sending||updating||loading} onclick={()=>{optionsOpen=false;confirming=true}}>Remove chat</button>{/if}
  </div>
</WorkspaceDialog>{/if}

{#if goalOpen&&current}<WorkspaceDialog title="Look after this session" onclose={()=>{goalOpen=false;goalDraft='';void tick().then(()=>optionsButton?.focus({preventScroll:true}))}}><GafferGoal id={current.conversation.id} sessionId={scope} quick={goalQuick} {userId} {timeZone} {dateFormat} draft={goalDraft} onchanged={goalChanged}/></WorkspaceDialog>{/if}{#if followedOpen}<GafferFollowedSessions {userId} {timeZone} {dateFormat} onerror={message} onchanged={async()=>{if(open&&scope&&current)await goalChanged();else window.dispatchEvent(new Event(GAFFER_GOALS_CHANGED))}} onselect={()=>{generalFor=null;followedOpen=false;open=true}} onhistory={()=>{followedOpen=false;historyOpen=true}} onclose={()=>{followedOpen=false;void tick().then(()=>focusEntry(open ? optionsButton : undefined))}}/>{/if}
{#if workerOpen&&current}<WorkspaceDialog title="Worker messages" onclose={()=>{workerOpen=false;void tick().then(()=>optionsButton?.focus({preventScroll:true}))}}><WorkerMessaging path={`/api/v2/gaffer/conversations/${encodeURIComponent(current.conversation.id)}/worker`} gaffer {timeZone} {dateFormat} onchanged={workerPermissionSaved} onrequest={()=>{relay=true;workerOpen=false;if(canAutoFocus())void tick().then(()=>composer?.focus({preventScroll:true}))}}/></WorkspaceDialog>{/if}

<style>

  /* Both rest on the same floor, and both rise above a composer or action dock that grows beneath them. The panel's
     top stays where it was and its foot comes up (--gaffer-lift), so lifting it covers nothing it did not cover before. */
  .gaffer-launcher,.gaffer-chat{--gaffer-rest:calc(var(--bottom-chrome,0px) - var(--gaffer-reserve,0px) + var(--status-bar,0px) + 40px);--gaffer-floor:var(--launcher-clearance,var(--gaffer-rest));--gaffer-lift:calc(var(--gaffer-floor) - var(--gaffer-rest))}
  .gaffer-anchor-space{position:fixed;inset:auto 0 0;height:var(--bottom-chrome,0px);pointer-events:none;z-index:-1}
  .gaffer-launcher{position:fixed;z-index:18;right:calc(20px + env(safe-area-inset-right,0px));bottom:var(--gaffer-floor);display:flex;width:56px;height:56px;padding:0;border:0;border-radius:50%;background:var(--card);box-shadow:0 5px 22px var(--scrim);cursor:pointer}
  .gaffer-launcher[data-side=left]{right:auto;left:calc(20px + env(safe-area-inset-left,0px))}
  .gaffer-chat{box-sizing:border-box;position:fixed;z-index:30;inset:auto calc(16px + env(safe-area-inset-right,0px)) var(--gaffer-floor) auto;margin:0;width:min(28rem,calc(100vw - 32px));height:calc(min(42rem,calc(100dvh - var(--gaffer-rest) - 24px)) - var(--gaffer-lift));min-width:min(22rem,calc(100vw - 32px));min-height:min(26rem,calc(100dvh - var(--gaffer-floor) - 24px));max-width:calc(100vw - 32px);max-height:calc(100dvh - var(--gaffer-floor) - 24px);padding:0;border:1px solid var(--line-strong);border-radius:12px;background:var(--card);color:var(--ink);box-shadow:0 16px 64px var(--scrim);overflow:hidden;resize:both}
  .gaffer-chat[open]{display:flex;flex-direction:column}.gaffer-chat[data-side=left]{inset:auto auto var(--gaffer-floor) calc(16px + env(safe-area-inset-left,0px))}
  .gaffer-chat[data-size=compact]{width:min(24rem,calc(100vw - 32px));height:calc(min(32rem,calc(100dvh - var(--gaffer-rest) - 24px)) - var(--gaffer-lift))}
  .gaffer-chat[data-size=expanded]{width:min(46rem,calc(100vw - 32px));height:calc(min(52rem,calc(100dvh - var(--gaffer-rest) - 24px)) - var(--gaffer-lift))}
  .gaffer-chat[data-full]{inset:16px; width:calc(100vw - 32px);height:calc(100dvh - 32px);max-height:calc(100dvh - 32px);resize:none}
  .gaffer-chat::backdrop{background:var(--scrim)}
  .chat-head{display:flex;align-items:center;gap:10px;padding:8px 12px;border-bottom:1px solid var(--line);flex:none;background:linear-gradient(180deg,var(--card-raised),var(--bg-sunk));cursor:grab;touch-action:none;user-select:none;transition:box-shadow .15s ease}
  .chat-head:active{cursor:grabbing}
  :global(.gaffer-chat[data-gaffer-dragging]){box-shadow:0 24px 80px var(--scrim);cursor:grabbing}
  .identity{display:grid;place-items:center;flex:none;width:40px;height:40px;padding:0;border:1px solid var(--line-soft);border-radius:50%;background:var(--card);cursor:grab;touch-action:none;transition:border-color .15s ease,box-shadow .15s ease,transform .15s ease}
  .identity:hover:not(:disabled){border-color:var(--accent);box-shadow:0 0 0 3px var(--tint)}
  .identity:active:not(:disabled){cursor:grabbing;transform:scale(.96)}
  .identity:disabled{cursor:default;border-color:transparent;background:transparent}
  .identity:focus-visible{outline:2px solid var(--focus);outline-offset:2px}
  @media (prefers-reduced-motion:reduce){.identity{transition:none}.identity:active:not(:disabled){transform:none}}
  .panel-layout{display:flex;flex-wrap:wrap;align-items:center;justify-content:space-between;gap:8px}
  .panel-sizes,.panel-position{display:flex;align-items:center;gap:3px}
  .panel-layout button{display:grid;place-items:center;min-height:32px;padding:5px 10px;border:1px solid transparent;border-radius:8px;background:transparent;color:var(--muted);font:500 14px var(--sans);cursor:pointer;transition:background .15s ease,color .15s ease,border-color .15s ease}
  .panel-layout button:hover:not(:disabled){background:var(--tint);color:var(--ink)}
  .panel-layout button[aria-pressed=true]{color:var(--accent-text);background:var(--tint);border-color:var(--accent-text)}
  .panel-layout button:disabled{opacity:.45;cursor:default}
  .panel-position button{width:32px;padding:0}
  .panel-layout svg{display:block}
  .heading{position:relative;flex:1;min-width:0}
  .follow-scope{color:var(--accent-text);border-radius:4px}
  .follow-scope:focus-visible{outline:2px solid var(--focus);outline-offset:2px}
  /* Padding on an inline link grows what a finger can hit without growing the line. */
  @media (pointer:coarse){.follow-scope{padding:14px 8px 14px 0}}
  h2{font:600 18px/1.15 var(--serif);margin:0;letter-spacing:-.01em}
  h3{font:600 23px/1.25 var(--serif);margin:0 0 10px}
  .scope-title{margin:3px 0 0;font-size:14px;line-height:1.3;color:var(--muted);overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
  .head-actions{display:flex;align-items:center;gap:2px;flex:none}
  .icon{display:grid;place-items:center;width:36px;height:36px;min-height:36px;padding:0;border:1px solid transparent;border-radius:9px;background:transparent;color:var(--muted);cursor:pointer;transition:background .15s ease,color .15s ease,border-color .15s ease}
  .icon:hover:not(:disabled){background:var(--tint);color:var(--ink)}
  .icon:active:not(:disabled){background:var(--accent-wash)}
  .icon:disabled{opacity:.4;cursor:default}
  .icon[aria-pressed=true]{background:var(--tint);border-color:var(--accent-text);color:var(--accent-text)}
  .head-actions svg{display:block}
  .icon:hover,.quiet:hover,.model-control:hover,.context-control:hover { background:var(--tint);color:var(--ink); }
  select,input,textarea { width:100%;box-sizing:border-box;min-height:42px;border:1px solid var(--line-strong);border-radius:8px;background:var(--bg);color:var(--ink);padding:8px 10px;font:400 14px/1.45 var(--sans);min-width:0; }
  .conversation-body { display:flex;flex-direction:column;flex:1;min-height:0;overflow:auto;overscroll-behavior:contain; }
  .quiet { border:0;background:transparent;color:var(--accent-text);padding:8px;min-height:36px;font:600 14px var(--sans);cursor:pointer;border-radius:6px; }
  .choices { display:grid;gap:16px;min-width:0; }
  fieldset { border:0;padding:0;margin:0;display:grid;gap:12px;min-width:0; }
  .choices label { font-size:14px;display:grid;gap:6px; }
  .model-head,.model-actions { display:flex;align-items:center;justify-content:space-between;gap:10px; }
  .choices a { font-size:14px; }
  .note { font-size:14px;color:var(--muted);line-height:1.5;margin:4px 0; }
  .transcript { overflow:auto;overscroll-behavior:contain;flex:1;min-height:80px;padding:22px 20px;scrollbar-gutter:stable; }
  .welcome { padding:16px 4px;display:flex;align-items:flex-start;flex-wrap:wrap;gap:16px 20px; }.welcome-copy{flex:1 1 220px;min-width:0}
  /* Gaffer's animated portrait: 112 px on the welcome, the 32 px bust in the header's round handle. */
  .welcome-portrait { width:112px;height:112px;flex:none;padding:0;border:0;border-radius:18px;background:none;cursor:pointer; }
  .welcome-portrait:focus-visible { outline:2px solid var(--focus);outline-offset:3px; }
  .identity { overflow:hidden; }.identity-portrait { display:block;width:32px;height:32px;pointer-events:none; }
  .started { margin-top:8px;padding:10px 12px;border:1px solid var(--line);border-radius:8px;background:var(--bg-sunk);display:grid;gap:8px; }
  .started p { margin:0;font-size:14px; }.started .btn { text-decoration:none;display:inline-flex;align-items:center; }
  .started-mark { color:var(--good);font-weight:700; }
  .welcome h3 { margin:0 0 10px; }
  .welcome-copy>p { font-size:15px;line-height:1.6; }
  .welcome .note { margin-top:16px;font-size:14px; }
  /* First run: only the steps still missing, done in place. A list, not cards: a mark, the step, its one action. */
  .ready { margin-top:18px;padding-top:14px;border-top:1px solid var(--line); }
  .ready-skip { margin:8px 0 0 26px; }
  .ready h4 { margin:0;font-size:14px;font-weight:600;color:var(--ink); }
  .ready ol { margin:10px 0 0;padding:0;list-style:none;display:grid;gap:14px; }
  .ready li { display:grid;grid-template-columns:24px minmax(0,1fr);gap:10px;align-items:start; }
  .ready li p { margin:0;font-size:14px;line-height:1.5; }.ready li .note { margin-top:4px;color:var(--muted); }
  .ready li .btn { margin-top:8px;min-height:40px;text-decoration:none;display:inline-flex;align-items:center; }
  .ready-mark { width:24px;height:24px;border-radius:50%;display:grid;place-items:center;font-size:14px;font-weight:700;border:1px solid var(--line);color:var(--muted);font-variant-numeric:tabular-nums; }
  .ready li.done .ready-mark { border-color:var(--good);color:var(--good); }
  .ready li.done strong { color:var(--muted);font-weight:600; }
  .ready-actions { display:flex;flex-wrap:wrap;align-items:center;gap:6px 14px; }.ready-actions .quiet { font-size:14px; }
  @media (pointer:coarse) { .ready li .btn,.ready-skip,.ready-actions .quiet { min-height:44px; } }

  .welcome .floor-entry { margin-top:14px;display:flex;flex-wrap:wrap;gap:8px; }.welcome .floor-entry .btn { min-height:44px;text-decoration:none;display:inline-flex;align-items:center; }
  .turn+.turn { margin-top:28px; }
  .user-message { background:var(--tint);border:1px solid var(--line-soft);border-radius:12px 12px 4px 12px;padding:12px 14px;margin:0 0 18px 24px; }
  .user-message .speaker { position:absolute;width:1px;height:1px;overflow:hidden;clip:rect(0,0,0,0); }
  .speaker { display:flex;align-items:center;gap:8px;margin:0 0 10px;font-size:14px;font-weight:600; }
  .message-text { margin:0;white-space:pre-wrap;overflow-wrap:anywhere;font-size:15px;line-height:1.65; }
  .reply-head { display:flex;flex-wrap:wrap;justify-content:space-between;gap:6px; }
  .state { color:var(--muted);font-size:14px;border-radius:6px; }
  .reply-foot { display:flex;align-items:flex-start;gap:12px;margin-top:10px;color:var(--muted);font-size:14px;font-variant-numeric:tabular-nums; }
  .reply-details { min-width:0;flex:1; }
  .reply-details summary { cursor:pointer;min-height:32px;align-content:center; }
  .reply-details p { overflow-wrap:anywhere;line-height:1.5;margin:4px 0; }
  .tool-call { margin:10px 0;padding:10px;border:1px solid var(--line);border-radius:8px;display:grid;gap:8px;min-width:0; }.tool-call.pending { border-color:var(--accent-text); }.tool-head { margin:0;font-size:14px; }.tool-head code { font:14px var(--mono);overflow-wrap:anywhere; }
  .terminal-command { margin:0;padding:8px;border:1px solid var(--line);border-radius:6px;font:14px var(--mono);white-space:pre-wrap;overflow-wrap:anywhere; }
  .allow-session,.terminal-permission { display:flex;align-items:center;gap:6px;font-size:14px;min-width:0; }
  .terminal-permission select { max-width:9rem; }
  .tool-args,.tool-result pre { margin:0;padding:8px;border-radius:6px;background:var(--bg);font:14px/1.45 var(--mono);white-space:pre-wrap;overflow-wrap:anywhere;max-height:220px;overflow:auto; }.tool-actions { display:flex;gap:8px;flex-wrap:wrap; }.tool-actions button { min-height:44px; }.tool-result summary { cursor:pointer;font-size:14px;min-height:32px; }
  .turn-error { display:flex;gap:8px;font-size:14px;color:var(--ink-soft);line-height:1.5; }.turn-error::before { content:"!";flex:none;font-weight:700;color:var(--bad); }
  .thinking { font-size:14px;color:var(--muted); }
  .finding { display:flex;align-items:center;gap:10px; }
  .feedback { flex:none;margin:8px 16px;padding:10px 12px;border:1px solid var(--line-strong);border-radius:8px;background:var(--bg-sunk);font-size:14px;overflow-wrap:anywhere; }
  .feedback p { margin:0 0 6px;line-height:1.4; }
  .bad,.attention { color:var(--bad); }
  .notice { font-size:14px;margin:6px 16px;color:var(--accent-text); }
  .follow-bar { flex:none;display:flex;align-items:center;gap:8px;margin:10px 14px 0;padding:6px 10px;border:1px solid color-mix(in srgb,var(--accent) 35%,var(--line));border-radius:8px;background:color-mix(in srgb,var(--accent) 8%,transparent);font-size:14px;line-height:1.4; }
  .follow-bar p { flex:1;min-width:0;margin:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;color:var(--ink-soft); }
  .follow-bar strong { color:var(--ink); }
  .follow-dot { flex:none;width:7px;height:7px;border-radius:50%;background:var(--accent-text); }
  .follow-bar .quiet { flex:none;min-height:30px;padding:0 8px;color:var(--bad); }
  @media (pointer:coarse) { .follow-bar .quiet { min-height:44px;min-width:44px; } }
  .setup { padding:16px;font-size:14px;line-height:1.5; }
  .composer { padding:10px 14px 12px;border-top:1px solid var(--line);flex:none;background:var(--card); }
  textarea { resize:vertical;height:72px;max-height:150px;min-height:54px;background:var(--bg-sunk);border-color:var(--line);border-radius:12px; }
  .compose-actions { display:flex;align-items:center;justify-content:space-between;gap:8px;margin-top:6px; }
  .compose-tools { display:flex;align-items:center;gap:4px;flex:1;min-width:0; }
  .model-control,.context-control { display:flex;align-items:center;gap:6px;min-height:36px;min-width:0;padding:6px 8px;border:0;background:transparent;color:var(--muted);font:500 14px var(--sans);border-radius:8px;cursor:pointer; }
  .model-control { flex:0 1 auto;max-width:58%; }
  .model-control span { overflow:hidden;text-overflow:ellipsis;white-space:nowrap; }
  .model-control svg { flex:none; }
  .context-control { flex:none;white-space:nowrap; }
  .context-dot { width:6px;height:6px;border-radius:50%;background:var(--muted);flex:none; }
  .shared .context-dot { background:var(--good); }.attention .context-dot { background:var(--bad); }
  .send-control { display:grid;place-items:center;width:40px;min-height:40px;flex:none;border:0;border-radius:50%;background:var(--accent);color:var(--accent-ink);cursor:pointer; }
  .send-control:disabled { opacity:.45;cursor:default; }.send-control.stop { background:var(--ink);color:var(--card); }
  .compose-hint { font-size:14px;margin:4px 8px 0;color:var(--muted);font-variant-numeric:tabular-nums; }.compose-hint.bad { color:var(--bad); }
  .chat-options { display:grid;gap:14px;font-size:14px;line-height:1.5; }.chat-options p { margin:0;overflow-wrap:anywhere; }.chat-options .btn { text-align:center; }.remove { color:var(--bad); }
  .request-mode { margin:0 0 6px;display:flex;align-items:center;justify-content:space-between;gap:8px;font-size:14px;color:var(--accent-text); }.worker-receipt { margin:12px 0;padding:10px;border:1px solid var(--line);border-radius:8px; }.worker-receipt summary { cursor:pointer;font-size:14px; }.worker-receipt p { margin-top:8px; }
  .sr-only { position: absolute; width: 1px; height: 1px; padding: 0; margin: -1px; overflow: hidden; clip: rect(0,0,0,0); white-space: nowrap; border: 0; }
  button:focus-visible, select:focus-visible, input:focus-visible, textarea:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
  @media (pointer:coarse) { .icon { width:44px;height:44px;min-height:44px; }.identity { width:44px;height:44px; }.panel-layout button { min-height:44px; }.send-control { width:44px;min-height:44px; }.model-control,.context-control,.reply-details summary,.tool-result summary,.quiet { min-height:44px; }.panel-position button { width:44px; } }
  @media (max-width:767px), (max-height:500px) and (pointer:coarse) and (orientation:landscape) {
    .gaffer-launcher,.gaffer-chat{--gaffer-rest:calc(var(--bottom-chrome,0px) - var(--gaffer-reserve,0px) + var(--status-bar,0px) + max(8px,env(safe-area-inset-bottom,0px)))}
    .gaffer-launcher{right:calc(12px + env(safe-area-inset-right,0px))}.gaffer-launcher[data-side=left]{left:calc(12px + env(safe-area-inset-left,0px))}
    .gaffer-chat,.gaffer-chat[data-size],.gaffer-chat[data-side],.gaffer-chat[data-full]{--gaffer-sides:calc(24px + env(safe-area-inset-left,0px) + env(safe-area-inset-right,0px));inset:calc(var(--shell-top,0px) + 12px) auto auto calc(12px + env(safe-area-inset-left,0px));width:calc(100vw - var(--gaffer-sides));min-width:0;max-width:calc(100vw - var(--gaffer-sides));height:calc(var(--shell-height,100dvh) - 24px);min-height:0;max-height:calc(var(--shell-height,100dvh) - 24px);resize:none}.expand{display:none}
    .chat-head { padding:8px 10px;gap:8px; }.icon { width:44px;height:44px;min-height:44px; }.identity { width:44px;height:44px; }.transcript { padding:20px 16px; }.composer { padding:8px 12px; }
    .btn,.quiet,select,input { min-height:44px; }.model-control,.context-control { min-height:44px; }.send-control { width:44px;min-height:44px; }textarea { font-size:16px; }
  }
  @media (max-width:380px) { .chat-head { padding:8px;gap:6px; }.head-actions { gap:0; }.scope-title { font-size:14px; } }
  @media (max-height:600px) { .chat-head { padding-block:4px; }.composer { padding-block:6px; }textarea { height:48px;min-height:44px;max-height:90px; } }
  :global(.gaffer-chat[data-shell-short]) .composer { margin-top:0;padding:6px 12px; }
  :global(.gaffer-chat[data-shell-short]) textarea { height:44px;min-height:44px;max-height:60px; }
  /* The two texts of a draft clash, as they will be sent: line breaks kept, long lines wrapped, a long draft scrolled. */
  .clash { margin:16px 0 0;display:grid;gap:4px; }
  .clash dt { color:var(--muted);font-size:14px;font-weight:600; }
  .clash dt:not(:first-child) { margin-top:8px; }
  .clash dd { margin:0;max-height:120px;overflow:auto;padding:8px 10px;border:1px solid var(--line);border-radius:8px;background:var(--bg-sunk);color:var(--ink);font:14px/1.45 var(--mono);white-space:pre-wrap;overflow-wrap:anywhere; }
</style>
