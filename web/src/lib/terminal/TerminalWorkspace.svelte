<script lang="ts">
  import Sentence from '../Sentence.svelte'
  import { SESSION_LOCKED } from '../machineLock'
  import { sessionMachines, type RunsSource } from '../vmHost'
  import { listGafferOutcomes } from '../api'
  import { followTarget, readFollow, FOLLOW_KEY } from '../factory/follow'
  import { FACTORY_SESSION_END_DEFAULT, factoryEndWarning, factoryMembers, factorySessionEndModeOf, factorySessionEndRequest, offFinishedFactory, type FactoryMember, type FactorySessionEndMode } from '../gafferOutcome'
  let factory=$state<Map<string,FactoryMember>>(new Map())
 import { structuredAgent } from './api'
 import type { ChatState } from '../chat'
 import type { ChatProgressState } from '../gafferProgress'
  import { nativeTerminalView, type NativeViewInfo } from './api'
  import { onMount, tick, untrack, type ComponentProps } from 'svelte'
  import {getProfile,getSyncState,saveProfile,type Machine} from '../api'
  import { titleFor, toolName, validateDir } from '../agentLaunch'
  import { usageUpdateNote } from '../chatUsage'
  import StartAgentDialog from '../StartAgentDialog.svelte'
  import AddProjectDialog from '../home/AddProjectDialog.svelte'
  import SessionSidebar from './SessionSidebar.svelte'
  import FleetPlanMeters from '../FleetPlanMeters.svelte'
  import { onAttentionChanged } from '../attentionSignal'
  import CopyButton from '../CopyButton.svelte'
  import { answerStart, chatEnqueue, createTerminal, dismissStart, folderProjectList, machineHealth, messageStart, newStartId, readiness, readStart, retryStart, sessionHref, startImage, stopStart, terminalFleet, terminalInventory, updateFolderProject, type FolderProject, type HealthResponse, type LaunchRequest, type SessionStart, type StartMessage, type TerminalMachine, type TerminalSession } from './api'
  import type { ProjectColour } from '../projectColour'
  import { projectRunning, sessionTabTitle } from '../home'
  import { offDesks, type DeskRef } from '../home/deskSessions'
  import { listDesks } from '../desks/api'
  import MachineHealthStrip from './MachineHealthStrip.svelte'
  import TerminalPane, { type TerminalActions } from './TerminalPane.svelte'
  import MachineList from './MachineList.svelte'
  import StartPage from './StartPage.svelte'
  import StartDetails from './StartDetails.svelte'
  import StartReady from './StartReady.svelte'
  import StartView from './StartView.svelte'
  import { addedTo, formOf, letGo, newerView, projectName, reached, sentAs, sessionRuns, standIn, startRefusal, startRows, startTone, startVMs, startWord, type StartAction, type StartForm, type StartLeft, type StartWriting, wholeOf } from './starts'
  import { watchStart } from './watchStart'
  import StatusBar from './StatusBar.svelte'
  import CommandPalette from './CommandPalette.svelte'
  import { toolItems, toolKeys, type PaletteItem } from './palette'
  import { isMac, keyLabels, shortcutFor, shortcuts } from './shortcuts'
  import { readTabs, tabsKey } from './tabs'
  import ShortcutsDialog from './ShortcutsDialog.svelte'
  import { paneTools } from './paneTools'
  import { paletteHost } from '../shell/paletteHost.svelte'
  import type { JumpItem } from '../shell/tabs'
  import { needCount, needLabel } from './panelState'
  import { HOME_INSTEAD, machineRows, noFolder } from './machineRows'
  import { CONNECTION_WORDS } from './connection'
  import { dirLabel } from '../desks/paneState'
  import TerminalIcon from './TerminalIcon.svelte'
  import ChatPane from './ChatPane.svelte'
  import SessionScreen from '../sessions/SessionScreen.svelte'
  import SessionTabs from '../sessions/SessionTabs.svelte'
  import WorkspaceSkeleton from './WorkspaceSkeleton.svelte'
  import PanelResizer from '../shell/PanelResizer.svelte'
  import { sessionStatus } from '../sessionStatus'
  import { canReattachChat, closeTab, continuationFor, newVMContinuation, openTab } from '../sessions'
  import { cloneForStart, vmForTerminal, vmGone, type TerminalVM } from '../cloneForStart'
  import TerminalRuns from '../TerminalRuns.svelte'
  import { continuationFailureInPane, offersContinueAfterReattach, quietReattachRefusal, reattachTrust, recoveryInFlight, shouldAutoReattach } from './reattachState'
  import ConfirmDialog from '../ConfirmDialog.svelte'
  import HealthHistory from './HealthHistory.svelte'
  import { renameTerminal, endTerminal, terminalArchiveBody, archiveTerminal, discardWorktreeBody, unreachableWorktreeBody, terminalClosed, type UnsavedWorktree } from './api'
  import { keepDraft, restoreDraft } from './drafts'
  import { TerminalError, reattachChat, validTerminalTitle, SESSIONS_PER_MACHINE, SESSIONS_PER_ACCOUNT } from './api'
  import LaunchPage from '../LaunchPage.svelte'
  import WorkspaceDialog from './WorkspaceDialog.svelte'
  import NewSessionChoice, { type NewSessionKind } from './NewSessionChoice.svelte'
  import { gafferChatEntry } from '../gafferContext'
  import TerminalCommandReference from './TerminalCommandReference.svelte'
  import { pageViewport, browserViewport, keyboardLikelyOpen, resizeForKeyboard, PHONE_SCREEN, TOUCH_TABLET } from './sizing'
  import { chromeFocus } from '../shell/chrome.svelte'
  import { ALWAYS_DOCKED, MINI_WIDTH, PANEL_DEFAULT, PANEL_MIN, SNAP_TO_MINI } from './panelLayout'
  import { SidePanel } from './sidePanel.svelte'
  import { clearOpenTerminalRequestId, openTerminalRequestId, reusableSessionFor, wantsOpenTerminal } from './openTerminal'

  let {userId=0,ontitle}:{userId?:number;ontitle?:(title:string)=>void}=$props()
  // svelte-ignore state_referenced_locally
  const preferenceKey=`reet-terminal-layout:${userId}`
  // A session's menu on the Sessions page opens it in theatre view (?theatre=1); the address then forgets it.
  let theatre=$state(new URLSearchParams(location.search).get('theatre')==='1')
  // What the open session's terminal offers the page: its tools, its connection and Disconnect. The one beside it keeps its own.
  let terminal=$state<TerminalActions>()
  let sessionPanel=$state<{openFind?:()=>void}>()
  // The sessions panel: full, the 64 px mini rail, or closed (sidePanel.svelte.ts).
  const sidePanel=new SidePanel(preferenceKey)
  let contextResizing=$state(false)
  // The right-hand session details panel, toggled from the same toolbar row as the sessions panel.
  let contextOpen=$state(false),contextButton=$state<HTMLButtonElement>(),sessionScreen=$state<{toggleContext?:()=>void;showTerminal?:()=>void;getTerminalWay?:()=>{way:'open'|'restart'|'none';reason:string}}>()
  const phone=$derived(sidePanel.phone)
  // Theatre view hides the panel without changing it.
  const shown=$derived(theatre?'closed':sidePanel.view)
  // Focus moves to the control that undoes the change, never to the page.
  async function focusPanel(selector:string){await tick();workspace?.querySelector<HTMLElement>(selector)?.focus()}
  const TOOLBAR_SESSIONS='.workspace-toolbar [aria-controls="terminal-sessions"]'
  // A drawer covers the row its button is in, so the focus goes into it, and back to the button when it closes.
  function toggleSidebar(){if(theatre){theatre=false;sidePanel.expand()}else sidePanel.toggle();if(sidePanel.view==='drawer')void focusPanel('#terminal-sessions .collapse')}
  function dismissDrawer(){sidePanel.closeDrawer();sidePanel.save();void focusPanel(TOOLBAR_SESSIONS)}
  // The terminal's own Show/Hide sessions: shows the panel as it was (the rail stays a rail), or hides it.
  function paneSessions(){if(theatre){theatre=false;if(sidePanel.view==='closed')sidePanel.setMode('full')}else sidePanel.setMode(sidePanel.view==='closed'?'full':'closed');sidePanel.save()}
  function chevron(){const next=sidePanel.chevron();void focusPanel(next==='mini'?'#terminal-sessions .rail-expand':next==='full'?'#terminal-sessions .collapse':TOOLBAR_SESSIONS)}
  function expand(){sidePanel.expand();void focusPanel('#terminal-sessions .collapse')}
  function findSessions(){sidePanel.expand();void tick().then(()=>sessionPanel?.openFind?.())}
  let machines = $state<TerminalMachine[]>([]), sessions = $state<TerminalSession[]>([])
  // A session may be on a VM, which is never one of the machines to start on: `known` is where the machine of a
  // session that exists is looked up, and `machines` stays what is offered.
  let vmList = $state<TerminalMachine[]>([])
  // The starts the server holds, and the one on this page, which stays as it was last seen when it is not listed any more. One
  // that has started stays until a listing for its session does not have it: a listing for another says nothing of it.
  let starts = $state.raw<SessionStart[]>([])
  const known = $derived(sessionMachines(machines, [...vmList, ...startVMs(starts)], [...sessions, ...starts.map(standIn)]))
  // The desks, read with the rest of the inventory: a session on a desk leaves the workspace lists, as it leaves Home and
  // the Sessions page, whatever its state. A failed read keeps the last list and says nothing.
  let desks = $state<DeskRef[] | undefined>(), now = $state(Date.now())
  // The folder projects, read with the rest of the workspace inventory, for the panel's Projects list and the tab title.
  let projects = $state<FolderProject[] | undefined>()
  let selectedAgent = $state(new URLSearchParams(location.search).get('agent') || '')
  let selectedSession = $state(new URLSearchParams(location.search).get('session') || '')
  // A start the server runs (start=<id>), whose steps stand where its session will. A session in the address goes before it.
  let selectedStart = $state(!new URLSearchParams(location.search).get('session') && new URLSearchParams(location.search).get('start') || '')
  // `startGone` is the last one the server let go of, `startPage` counts those opened, and `retries` has the id of the next try of each.
  let startLost = $state(''), startBusy = $state(false), startReads = $state(0), startGone = $state(''), startGoneAfter = $state(0), startPage = $state(0)
  const retries = new Map<string,string>()
  // `startListed` is the last start that had started before a listing was asked for, and `startLeft` what the page of a start
  // left to its session's chat. `startsRead` are those that were read since they started, for only a read has all of one.
  let startPane = $state<StartView>(), startListed = $state(''), startLeft = $state.raw<StartLeft>()
  const startsRead = new Set<string>()
  // What is written to a start. Its text is kept as any chat's draft is, under the start's id; the rest is in memory alone.
  class Writing implements StartWriting {
    #id=''; #text=$state(''); problem=$state(''); message=$state.raw<StartMessage>(); out=$state.raw<Promise<void>>(); unsure=$state(false)
    constructor(id:string){this.#id=id;this.#text=restoreDraft(id)?.chat??''}
    get text(){return this.#text}
    set text(text:string){this.#text=text;keepDraft(this.#id,{chat:text})}
    moveTo(id:string){keepDraft(this.#id,{chat:''});this.#id=id;keepDraft(id,{chat:this.#text})}
  }
  // Those of the starts that were opened here, or whose chats were, by their ids, and the one of the start on this page.
  const writings = new Map<string,Writing>()
  function writingOf(id:string){const held=writings.get(id);if(held)return held;const made=new Writing(id);writings.set(id,made);return made}
  // svelte-ignore state_referenced_locally
  let startWriting = $state.raw(writingOf(selectedStart)), chatPane = $state<ChatPane>()
  // Each of these reads all it is made of every time. A component that goes may run them once more with the values from
  // before, and what they did not read then would not change them any more.
  const startView = $derived.by(()=>{const id=selectedStart,gone=startGone,start=starts.find(item=>item.requestId===id);return start&&gone===id?letGo(start,startGoneAfter):start})
  // The machine card's Open terminal action (?open=1) is read before remember() rewrites the address, and acted on once.
  const openTerminalIntent = wantsOpenTerminal(location.search)
  const openTerminalLinkedSession = new URLSearchParams(location.search).has('session')
  // A tap on a notification (from=push): a session that no longer exists sends the person to the sessions list, which says so.
  const fromPush = new URLSearchParams(location.search).get('from') === 'push'
  let openTerminalAttempted = false
  // The Machine page's Open terminal asks for a new shell on that machine. It must never fall back to an agent session
  // already running there, so the request is consumed once the inventory is read and never selects an existing session.
  let openingTerminal = $state(new URLSearchParams(location.search).get('new') === 'shell' ? (new URLSearchParams(location.search).get('agent') || '') : '')
  let sideSession = $state<TerminalSession | null>(null)
  // The open chat's word on whether it is busy, for the header's TUI switch; kept with the session it is about. Undefined
  // until its stream has replayed, so the header keeps to the row's word meanwhile.
  let insightChat = $state<{ id: string; state: ChatState; progress: ChatProgressState } | null>(null)
  let chatBusy = $state<{ id: string; busy: boolean | undefined } | null>(null)
  let health = $state<HealthResponse>({ serverNow:Date.now(),machines:[] })
  let receivedAt = performance.now(), elapsed = $state(0)
  let loading = $state(true), busy = $state(false), error = $state(''), title = $state('')
  // `vm`: the shell starts in a new reet microVM, with that project's code or none. `made`: the VM, once it is made, so a
  // retry starts in that same VM and never makes a second.
  type Creation = { requestId: string; title: string; dir: string; projectId?: string; error: string; vm?: { from: RunsSource; project?: FolderProject }; made?: TerminalVM }
  let creations = $state<Record<string, Creation>>({})
  // A continuation whose reply was lost keeps its request id and launch, so Continue again replays the same operation.
  type Continuation = { requestId: string; title: string; launch: LaunchRequest; vm?: { host: string; hostName: string; repo: string } }
  let continuations = $state<Record<string, Continuation>>({})
  // What the chat pane says about a Continue with history in flight for a saved chat, or why the last one failed.
  type PaneOutcome = { phase: 'pending' | 'failed'; reason?: string; code?: string; detail?: string }
  let continuing = $state<Record<string, PaneOutcome>>({})
  // An in-place reconnect of a lost chat, per session: in flight, or why the last attempt failed. No entry is idle.
  let reattach = $state<Record<string, PaneOutcome>>({})
  // The chats this page load already reconnected by itself, so a failure is never retried in a loop: only the person retries.
  const autoTried = new Set<string>()
  // Chats the server refused to reconnect because the person ended them (rows stored exited before ended chats were
  // recorded as ended): from then on they are offered Continue with history, like any ended chat.
  let personEnded = $state<Record<string, true>>({})
  /** Whether a chat is offered a reconnect in place: the machine can reattach it and the server has not said the person ended it. */
  function reconnectable(target: TerminalSession): boolean {
    return !personEnded[target.id] && canReattachChat(target, known.find(item => item.agentId === target.agentId))
  }
  /** Whether the explicit Continue with history is offered for a chat: where it cannot reconnect in place, or after a
   *  folder-trust refusal of the reconnect or one that says the person ended the chat (ruling R10). */
  function continueOffered(target: TerminalSession): boolean {
    return !reconnectable(target) || offersContinueAfterReattach(reattach[target.id])
  }
  const reconnecting = $derived(new Set(Object.entries(reattach).filter(([, item]) => item.phase === 'pending').map(([id]) => id)))
  const pendingCreation = $derived(creations[selectedAgent])
  // Draft settings do not switch the workspace behind the dialog.
  let terminalAgent=$state(''),terminalDir=$state(''),terminalProjectId=$state('')
  // A shell started without a name is called what the controller would call it: Terminal, and its folder when it has one.
  const autoName=$derived(titleFor('',terminalDir.trim()))
  const createMachine=$derived(machines.find(item=>item.agentId===terminalAgent))
  const formCreation=$derived(creations[terminalAgent])
  const requestId=$derived(formCreation?.requestId || '')
  const createActive=$derived(sessions.filter(item=>item.agentId===terminalAgent&&['creating','running','end_requested'].includes(item.state)).length)
  const dirError=$derived(terminalDir ? validateDir(terminalDir) : null)
  // The project the form's shell is in: the one it was opened on, or the one whose folder on that machine was typed.
  const terminalProject=$derived(projects?.find(p=>p.id===terminalProjectId)??projects?.find(p=>p.host===terminalAgent&&!!terminalDir.trim()&&p.dir===terminalDir.trim()))
  let terminalVM=$state(false),terminalFrom=$state<RunsSource>('github'),vmLine=$state('')
  let accessDenied=$state(false)
  let creationRequest:AbortController|undefined
  let statusError = $state('')
  const headerHeight = () => document.querySelector('.site-header')?.getBoundingClientRect().height ?? 56
  let workspace = $state<HTMLElement>(), workspaceHeight = $state(Math.max(120, innerHeight - headerHeight() - (innerWidth <= 700 ? 8 : 0)))
  // Phone keyboard open while typing in the terminal: this toolbar steps aside, and the shell's chrome with it (keyboardChrome
  // with the 'session' focus, read by AppShell through chromeFocus).
  let keyboard=$state(false)
  // Measures env(safe-area-inset-bottom): the height the workspace leaves free under itself on a phone with a home indicator.
  let safeProbe=$state<HTMLElement>()
  // ?viewport-debug=1 shows the measured heights live, for checking a real phone with its keyboard open. Nothing is stored or sent.
  const viewportDebug=new URLSearchParams(location.search).get('viewport-debug')==='1'
  let debugReading=$state('')
  $effect(()=>()=>{chromeFocus.session=false})
  // The page knows while a session is typed in with the keyboard up, so the top bar steps aside on a tablet as it does on a
  // phone (app.css). A phone's shell does the same through keyboardChrome; both may be set at once.
  $effect(()=>{const root=document.documentElement;root.toggleAttribute('data-session-typing',keyboard);return()=>root.removeAttribute('data-session-typing')})
  let detailsOpen = $state(false)
  let healthIssue=$state(''),showCreate=$state(false)
  // New session asks what to start before showing either form: an agent session, or a plain shell. A project's + opens the
  // same choice with that project's machine and folder already in hand, so either answer belongs to the project.
  let newSessionOpen=$state(false),newSessionProject=$state<FolderProject|null>(null),newSessionOpener=$state<HTMLElement|null>(null)
  // The Start an agent dialog, with the button that opened it, and the folders the machines have reported (read when it opens).
  let agentStart=$state.raw<{agent:string;opener:HTMLElement|null;projectId?:string;again?:ComponentProps<typeof StartAgentDialog>['again']}|null>(null),agentFolders=$state<Machine[]|undefined>(),folderRead=0
  // A start on a microVM is set up again there: its form has that one too, which no other form offers.
  const formMachines=$derived([...machines,...vmList.filter(vm=>vm.agentId===agentStart?.again?.form.agentId&&!vm.gone)])
  // Add a project from the session panel: the same dialog as Home, without leaving the terminal.
  let addingProject=$state<{opener:HTMLElement|null}|null>(null)
  let action = $state<'rename'|'end'|'archive'|null>(null), actionSession = $state(''), rename = $state(''), actionTitle = $state(''), actionState = $state<TerminalSession['state']>('ended'), actionBusy = $state(false)
  let removeOnClose=$state(false),removeDefault=$state(false),defaultOn=$state(false),defaultEdited=$state(false),preferenceError=$state('')
  let factoryEndDefault=$state<FactorySessionEndMode>(FACTORY_SESSION_END_DEFAULT),factoryMode=$state<FactorySessionEndMode>(FACTORY_SESSION_END_DEFAULT),factoryEndMember=$state<FactoryMember|undefined>()
  const endKeys = new Map<string,{key:string;remove:boolean;factory:FactorySessionEndMode}>()
  let refreshing = false, refreshAgain = false, disposed = false, inventoryVersion = 0
  let refreshRequest: AbortController | undefined
  // What a new session would start on: never a VM, so a control that starts something names a machine or none.
  const startMachine = $derived(machines.find(item=>item.agentId===selectedAgent))
  const ownSessions = $derived(sessions.filter(item=>item.agentId===selectedAgent))
  // The sessions listed in the workspace: a desk session is never one, whatever its state (the desk is where it is seen).
  // With no desks read, every session is listed (as before desks). The stages the Factory has finished with are left out
  // too: their pipeline is the item that says what became of them, and the stage in hand stays.
  const rows = $derived(startRows(starts.filter(item=>item.requestId!==startGone), sessions))
  const listed = $derived(offFinishedFactory(offDesks(rows.sessions, desks), factory))
  const listedOwn = $derived(listed.filter(item=>item.agentId===selectedAgent))
  const listedActive = $derived(listed.filter(item=>['creating','running','end_requested'].includes(item.state)))
  // What the "nothing open" screen offers to jump back into: the chosen machine's running sessions, or every machine's
  // when none is chosen (the Sessions tab on a phone), with anything waiting for the person first, then the latest.
  const resumeSessions = $derived((selectedAgent?listedOwn.filter(item=>['creating','running','end_requested'].includes(item.state)):listedActive)
    .map(item=>({item,status:sessionStatus(item)}))
    .sort((a,b)=>Number(b.status==='waiting')-Number(a.status==='waiting')||b.item.updatedAt-a.item.updatedAt))
  const resumeStarts = $derived(rows.starts.filter(item=>!selectedAgent||[item.machine.agentId,item.vm?.agentId].includes(selectedAgent)))
  const running = (item: TerminalSession) => ['creating','running','end_requested'].includes(item.state)
  const sessionsOn = (agent: string) => sessions.filter(item => running(item) && (item.agentId === agent || vmList.some(vm => vm.agentId === item.agentId && vm.parentId === agent))).length
  const accountActive = $derived(sessions.filter(item=>['creating','running','end_requested'].includes(item.state)).length)
  const createAtQuota=$derived(createActive>=SESSIONS_PER_MACHINE||accountActive>=SESSIONS_PER_ACCOUNT)
  const session = $derived.by(()=>{const id=selectedSession;return ownSessions.find(item=>item.id===id)})
  /** What the session screen draws: the open session, or what stands in for the one that is starting. */
  const onScreen = $derived.by(()=>{const start=startView;return session ?? (start && standIn(start))})
  const shownAgent = $derived.by(()=>{const agent=selectedAgent;return onScreen?.agentId ?? agent})
  const machine = $derived(known.find(item=>item.agentId===shownAgent))
  const startProject = $derived(startView && projectName(startView, projects))
  const startRuns = $derived.by(()=>{const start=startView,all=sessions;return !!start&&sessionRuns(start,all)})
  /** The start that the open session came from, for as long as the listing names it: its line is in the chat. */
  const opened = $derived.by(()=>{const id=selectedSession,all=starts;return id?all.find(item=>item.state==='started'&&item.session?.id===id):undefined})
  const startState = $derived(!startView || session ? undefined : { word: startWord(startView), tone: startTone(startView) })
  // How the open session can be continued, by chat history (also for a chat that ended in its TUI) or its terminal resume.
  // A chat or session that ran in a destroyed reet microVM carries on in a new one, fresh: its history went with the disk.
  function newVMFor(target: TerminalSession) {
    const vm = known.find(item => item.agentId === target.agentId)
    return newVMContinuation(target, vm, known.find(item => item.agentId === vm?.parentId))
  }
  const continuation = $derived(session && continueOffered(session)
    ? continuationFor(session, known.find(item => item.agentId === session.agentId), projects ?? []) ?? newVMFor(session) : null)
  const newVMOffered = $derived(!!continuation && 'vm' in continuation)
  const newVMNote = (target: TerminalSession) => `Its microVM was destroyed, so the agent starts fresh in a new reet microVM${target.worktreeBranch ? ' on the branch it pushed' : ''}. This transcript stays here.`
  let presentations=$state<Record<string,'chat'|'terminal'>>({}), terminalMounted=$state<Record<string,boolean>>({})
  let nativeInfo=$state<{key:string;pending:boolean;info:NativeViewInfo}>({key:'',pending:false,info:{available:false}})
  const nativeKey=$derived(session?.structured ? JSON.stringify([session.id,session.state,session.acpSessionId,machine?.capabilities?.nativeView,machine?.ready]) : '')
  const presentation=$derived(session?.structured ? presentations[session.id] ?? 'chat' : 'terminal')
  $effect(()=>{
    const key=nativeKey
    if(!key){nativeInfo={key,pending:false,info:{available:false}};return}
    const [id,state,,supported,ready]=JSON.parse(key)
    if(state!=='running'||!supported||!ready){nativeInfo={key,pending:false,info:{available:false,reason:session?.tool!=='opencode'?`${toolName(session?.tool)} has no shared terminal view.`:state!=='running'||!ready?'The shared terminal view opens only while the session is running and its machine is connected.':'Update reet on the machine to use the shared terminal view.'}};return}
    const request=new AbortController()
    nativeInfo={key,pending:true,info:{available:false}}
    void nativeTerminalView(id,request.signal).then(info=>{if(!request.signal.aborted)nativeInfo={key,pending:false,info}}).catch(()=>{if(!request.signal.aborted)nativeInfo={key,pending:false,info:{available:false,reason:'Could not check the native terminal. Reconnect the machine or reload this session.'}}})
    return ()=>request.abort()
  })
  function choosePresentation(next:'chat'|'terminal'){
    if(!session?.structured || next==='terminal' && !nativeInfo.info.available)return
    presentations={...presentations,[session.id]:next}
    if(next==='terminal')terminalMounted={...terminalMounted,[session.id]:true}
  }

  const machineStatus = $derived(health.machines.find(item=>item.agentId===shownAgent))
  // A destroyed VM's session has no machine to set up or wait for: its name says what became of it.
  const setup = $derived(machine?.gone ? '' : machine?.locked && session ? SESSION_LOCKED : readiness(machine))
  /** Why an open shell is not live: the lock's own sentence, else that its machine is away. */
  const awayNote = (m: TerminalMachine) => m.locked ? readiness(m) : `${m.host} is offline. This shell will reconnect when the machine is back.`
  const serverNow = $derived(health.serverNow+elapsed)
  const needing = $derived(needCount(sessions, serverNow))
  // What the start page says with no session on screen.
  const startWords = $derived(selectedSession
    ? { heading: 'This session has ended', lede: "It's no longer running, so there's nothing to reconnect to. Nothing was started in its place." }
    : selectedAgent && setup ? { heading: machine ? 'Your next shell starts here.' : 'This machine is unavailable', lede: setup }
    : resumeSessions.length || resumeStarts.length ? { heading: 'Pick up where you left off', lede: '' } : { heading: 'Start a new session', lede: 'Nothing is open right now.' })
  /** The connection of what is on screen, in the status bar: the terminal's own word, or whether a chat's stream is open. */
  const linkWord = $derived(!session ? '' : presentation==='terminal' ? terminal ? CONNECTION_WORDS[terminal.state] : ''
    : terminalClosed(session.state) || insightChat?.id !== session.id ? '' : { open: 'Live', connecting: 'Connecting', reconnecting: 'Reconnecting' }[insightChat.state.connection])
  const runningByProject = $derived(projectRunning(listed))
  const currentProjectId = $derived(onScreen?.projectId ?? '')
  // The tab names the work: the session, then its project (or its machine when it has none), then reet.
  const tabTitle = $derived((startState ? `${startState.word} · ` : '') + sessionTabTitle(onScreen, startState ? startProject : projects?.find(p => p.id === session?.projectId)?.name, machine?.host))
  // The tab names the work, not just the page: two reet tabs are told apart by the session they hold. Coordinating it
  // with the document title owner keeps session names aligned with global attention counts.
  $effect(() => {
    if (ontitle) {
      ontitle(tabTitle)
      return () => { ontitle('') }
    }
    document.title = tabTitle
  })
  // A saved default that arrives after the dialog opened shows in the toggle until the user changes it themselves.
  $effect(()=>{if(!defaultEdited)defaultOn=removeDefault})
  // The session screen's tabs (R20): the sessions opened in this browser tab, at most eight, kept for a reload (tabs.ts).
  // A session that leaves the listing (removed from history) leaves the strip.
  let openTabs=$state<string[]>(readKept())
  function readKept(){try{return readTabs(sessionStorage.getItem(tabsKey(userId)))}catch{return []}}
  // Written only while the account may use terminals, and once the list says which of the kept sessions are still there.
  $effect(()=>{const kept=JSON.stringify(openTabs);if(!accessDenied&&listingLoaded)try{sessionStorage.setItem(tabsKey(userId),kept)}catch{/* only a convenience */}})
  $effect(()=>{const id=session?.id;if(id)untrack(()=>{openTabs=openTab(openTabs,id)})})
  // A session that left the listing leaves the tabs too, so it never counts towards the eight nor comes back on a close.
  // Only a listing that was read successfully and lists something prunes: an empty or failed read never drops open tabs.
  let listingLoaded=$state(false)
  // The first read failed: there is no list to show, which is not the same as an empty one.
  const unread=$derived(!listingLoaded&&!!statusError)
  $effect(()=>{if(!listingLoaded||!sessions.length)return;const known=new Set(sessions.map(item=>item.id));untrack(()=>{const kept=openTabs.filter(id=>known.has(id));if(kept.length!==openTabs.length)openTabs=kept})})
  const tabSessions=$derived(openTabs.map(id=>sessions.find(item=>item.id===id)).filter((item):item is TerminalSession=>!!item))
  // Closing a tab closes the view, never the session: the current one gives way to its neighbour, the last one to the list.
  function closeSessionTab(item:TerminalSession){
    const next=closeTab(openTabs,item.id,selectedSession)
    openTabs=next.tabs
    if(next.next===selectedSession)return
    const shown=sessions.find(other=>other.id===next.next)
    if(shown)chooseSession(shown);else location.assign('/sessions')
  }

  // Only locally requested ends dismiss their view after confirmed closure.
  // Offline/uncertain ends stay visible until a successful listing confirms closure.
  const dismissAfterEnd = new Set<string>()
  function dismissConfirmedEnds() {
    for (const id of dismissAfterEnd) {
      const ended = sessions.find(item => item.id === id)
      if (ended && !['ended', 'exited'].includes(ended.state)) continue
      dismissAfterEnd.delete(id)
      const wasSelected = selectedSession === id
      const next = closeTab(openTabs, id, selectedSession)
      openTabs = next.tabs
      if (!wasSelected) continue
      const eligible = (item: TerminalSession) => next.tabs.includes(item.id) && !terminalClosed(item.state)
      const target = sessions.find(item => item.id === next.next && eligible(item)) || sessions.find(eligible)
      // A replacement must not remember the outgoing, dismissed session again.
      if (target) { selectedSession = ''; chooseSession(target) }
      // No session left to show: land on the bare workspace (session panel on the left, empty state in the middle), the same
      // page as first opening Sessions, never the older list view.
      else { selectedSession = ''; location.assign('/sessions') }
    }
  }

  function remember() { const url=new URL(location.href);if(!selectedAgent&&!selectedSession&&!url.searchParams.has('view'))return;url.searchParams.set('view','terminal');url.searchParams.delete('theatre');url.searchParams.delete('open');url.searchParams.delete('from');if(openingTerminal)url.searchParams.set('new','shell');else url.searchParams.delete('new');if(selectedAgent)url.searchParams.set('agent',selectedAgent);else url.searchParams.delete('agent');if(selectedSession)url.searchParams.set('session',selectedSession);else url.searchParams.delete('session');if(selectedStart)url.searchParams.set('start',selectedStart);else url.searchParams.delete('start');history.replaceState(null,'',url) }
  let startClock=0 // how far this clock is ahead of the server's
  // What a read or a press answered: of two views the server's clock says which is the newer.
  function holdStart(view:SessionStart){
    startClock=Date.now()-view.now
    const held=starts.find(item=>item.requestId===view.requestId)
    starts=held?starts.map(item=>item===held?newerView(held,view):item):[view,...starts]
    if(view.state==='started')void refresh()
  }
  $effect(()=>{
    void startReads
    const id=selectedStart
    if(!id)return
    const watching=new AbortController()
    const watch=(which:string,onview:(view:SessionStart)=>void,ongone:()=>void)=>watchStart(which,{signal:watching.signal,onview:view=>{startLost='';onview(view)},ongone,onlost:e=>{startLost=e instanceof TerminalError&&e.status<500?startRefusal(e):'reet cannot be reached. Trying again…'}})
    const gone=()=>{const last=starts.find(item=>item.requestId===id);startGoneAfter=last?Date.now()-startClock-last.now:0;startGone=id;startLost='';void refresh()}
    // One that is held no more may have been tried again by a press whose answer was lost.
    watch(id,holdStart,()=>{const next=retries.get(id);if(next)watch(next,view=>goOn(id,view),gone);else gone()})
    return()=>watching.abort()
  })
  // An open start that has started is its session from the moment that is listed. One that a listing asked for later does not
  // have was archived since, and is opened as any that has gone.
  $effect(()=>{
    const start=startView,pane=startPane,all=sessions,listed=startListed,writing=startWriting
    if(start?.state!=='started'||!start.session||!start.launch||!pane||unsettled(start.requestId,writing))return
    if(listed===start.requestId||all.some(item=>item.id===start.session?.id))untrack(()=>becomeSession(start.session!,pane))
  })
  function becomeSession(session:Pick<TerminalSession,'id'|'agentId'>,pane:StartView){
    const left=pane.leave(),focused=!left.focused&&workspace?.querySelector('.start-view')?.contains(document.activeElement)
    const draft=left.text&&restoreDraft(session.id)?.chat
    if(draft){
      const text=addedTo(draft,left.text),by=text.length-left.text.length,[start,end,direction]=left.cursor
      Object.assign(left,{text,sentAs:undefined,cursor:[start+by,end+by,direction]})
    }
    if(left.text)keepDraft(session.id,{chat:left.text})
    startWriting.text=''
    openSession(session)
    startLeft=left
    if(focused)void focusPanel('.start-ready button')
    void tick().then(()=>{startLeft=undefined}) // only the chat that opens now goes on with it
  }
  // What was written to a start whose page has been left goes to its session's chat once that is there: into its box, or
  // while it is not open into its draft, which is there whichever way it is opened.
  $effect(()=>{
    const here=selectedStart,open=session,chat=chatPane,all=sessions
    for(const start of starts){
      const id=start.requestId,theirs=start.session?.id,shown=open?.id===theirs
      // One that was not opened here may be open in another tab, which has its text until its chat is opened here.
      if(!theirs||id===here||!(shown||writings.has(id))||!(start.state==='started'||sessionRuns(start,all)))continue
      const writing=writingOf(id)
      if(!writing.text||unsettled(id,writing))continue
      if(!shown)untrack(()=>toDraft(theirs,writing))
      else if(chat)untrack(()=>{chat.add(writing.text,sentAs(writing));writing.text=''})
    }
  })
  function toDraft(session:string,writing:StartWriting){
    if(writing.text)keepDraft(session,{chat:addedTo(restoreDraft(session)?.chat??'',writing.text)})
    writing.text=''
  }
  $effect(()=>{const id=opened?.requestId;if(id)readStarted(id)})
  function readStarted(id:string){
    if(startsRead.has(id))return
    startsRead.add(id)
    // One that cannot be read now is tried again with the next listing.
    void readStart(id).then(holdStart,e=>{if(!(e instanceof TerminalError&&e.status===404))startsRead.delete(id)})
  }
  /** What has to end before it is known where the text belongs, if anything does. A message whose answer was lost is sent once
   *  more under its id, for the start says whether it ever had it. */
  function unsettled(id:string,writing:StartWriting):Promise<void>|undefined{
    return writing.out??(writing.unsure&&sentAs(writing)?untrack(()=>sendToStart(id,writing,true)):undefined)
  }
  function sendToStart(id:string,writing:StartWriting,again=false):Promise<void>{
    const message=writing.message!
    writing.unsure=false;writing.problem=''
    return writing.out=messageStart(id,message.id,message.text).then(view=>{
      const whole=wholeOf(starts.find(item=>item.requestId===id))
      holdStart({...view,...whole,messages:[...(whole.messages??[]).filter(item=>item.id!==message.id),message]})
      reached(writing)
    },e=>{
      writing.unsure=!again&&!(e instanceof TerminalError&&e.status<500)
      // It has moved on: a read says where to.
      if(e instanceof TerminalError&&['start_ended','start_not_held'].includes(e.code||''))startReads++
      else if(!again)writing.problem=startRefusal(e)
    }).finally(()=>{writing.out=undefined})
  }
  /** Gives the messages that did not reach it to its chat once more, under the ids they had, and lets go of the start. */
  async function sendLost(start:SessionStart):Promise<string>{
    const focused=workspace?.querySelector('.start-ready')?.contains(document.activeElement)
    try{
      for(const message of start.messages??[])if(message.failed)await chatEnqueue(start.session!.id,message.id,message.text,[])
      await dismissStart(start.requestId).catch(e=>{if(!(e instanceof TerminalError&&e.status===404))throw e})
    }catch(e){return e instanceof TerminalError?e.message:startRefusal(e)}
    inventoryVersion++;starts=starts.filter(item=>item.requestId!==start.requestId);void refresh()
    if(focused)void focusPanel('.chat-pane .composer-input') // the line goes, with the button
    return ''
  }
  function openStart(start:SessionStart){if(selectedStart!==start.requestId)startPage++;showStart(start)}
  function showStart(start:SessionStart){
    if(!starts.some(item=>item.requestId===start.requestId))starts=[start,...starts]
    if(selectedStart!==start.requestId){startLost='';startBusy=false}
    openingTerminal='';selectedSession='';selectedAgent=start.machine.agentId;selectedStart=start.requestId;startWriting=writingOf(start.requestId);error='';folderNote='';remember();sidePanel.closeDrawer()
  }
  function moveWriting(from:string,to:string,writing:Writing){writings.set(to,writing);writings.delete(from);writing.moveTo(to)}
  // Goes on with a new try of the start `id` in its place. What it was asked with is the same, and only a read has that.
  function goOn(id:string,view:SessionStart){
    inventoryVersion++
    const whole=wholeOf(starts.find(item=>item.requestId===id))
    // A listing may have gone on with it already when the answer to the press comes, which is older then.
    const held=starts.find(item=>item.requestId===view.requestId)
    starts=[{...whole,...newerView(held,view)},...starts.filter(item=>item.requestId!==id&&item.requestId!==view.requestId)]
    const writing=writings.get(id)
    if(writing)moveWriting(id,view.requestId,writing)
    if(selectedStart===id)showStart(view)
  }
  /** Opens the form over the page of the start `id`, filled in as it was asked for but for `other`, with what it holds. */
  async function changeSetup(id:string,other?:Partial<StartForm>){
    if(startBusy||agentStart||accessDenied)return
    // The keyboard goes back there when the form is closed.
    const opener=document.activeElement as HTMLElement|null
    startBusy=true;error=''
    try{
      const writing=startWriting
      while(unsettled(id,writing))await writing.out
      // Its row in a listing says nothing of what it was asked with, nor of the messages that it holds by now. Its project may
      // have been edited since the list was read, and the form asks again for other code.
      await Promise.all([readStart(id).then(holdStart,e=>{if(!startView?.launch&&!(e instanceof TerminalError&&e.status===404))throw e}),folderProjectList().then(next=>{inventoryVersion++;projects=next.projects})])
      // A message that it turns out to have leaves the box.
      await tick()
      if(selectedStart!==id)return
      const start=startView!,{images=[],messages=[]}=start
      const read=(await Promise.all(images.map((_,n)=>startImage(id,n).then(image=>new File([image],`picture ${n+1}`,{type:image.type}),()=>null)))).filter(image=>image!==null)
      if(selectedStart!==id)return
      openAgentStart('',null)
      agentStart={agent:'',opener,again:{form:{...formOf(start),...other},images:read,lost:(start.askedImages??0)-read.length,
        messages:messages.filter(message=>!message.failed).map(({id,text})=>({id,text})),old:id,typed:writing.text.trim()?writing.text:''}}
    }catch(e){if(selectedStart===id)error=startRefusal(e)}
    finally{if(selectedStart===id)startBusy=false}
  }
  // Back may bring this page as it was left, from the browser's cache, so its buttons must not stay off.
  function leaveStart(href:string){startBusy=false;location.assign(href)}
  async function actOnStart(action:StartAction){
    if(action==='change'){void changeSetup(selectedStart);return}
    // The yes was for what is on GitHub, so the person gives it for the folder, on the form.
    if(action==='copy'&&(startView?.launch?.yolo||startView?.launch?.trust)){void changeSetup(selectedStart,{from:'folder',yolo:false,trust:false});return}
    if(action==='sessions'){location.assign('/sessions?view=terminal');return}
    const id=selectedStart
    startBusy=true;error=''
    if(action==='open'){
      const theirs=startView!.session!,writing=startWriting
      while(unsettled(id,writing))await writing.out
      if(selectedStart!==id)return
      toDraft(theirs.id,writing);leaveStart(sessionHref(theirs))
      return
    }
    try{
      if(action==='stop')holdStart(await stopStart(id))
      else if(action==='answer'){if(startView?.pause)holdStart(await answerStart(id,startView.pause.kind))}
      else if(action==='dismiss'){await dismissStart(id);writingOf(id).text='';if(selectedStart===id)leaveStart('/sessions?view=terminal');else void refresh();return}
      else{
        // Pressed again after an answer that was lost, it asks for the same new start.
        const next=retries.get(id)??newStartId();retries.set(id,next)
        goOn(id,await retryStart(id,next,action==='copy'?'folder':undefined))
        void refresh();return
      }
    }catch(e){
      // One that has moved on meanwhile, as in another tab, is read again and shows what became of it.
      if(selectedStart===id&&!(e instanceof TerminalError&&['start_not_held','start_ended','start_too_late','pause_over','retry_unavailable'].includes(e.code||'')))error=startRefusal(e)
    }
    if(selectedStart===id){startBusy=false;startReads++}
  }
  onMount(()=>{
    const showSession=(event:Event)=>{
      if(!(event instanceof CustomEvent)||typeof event.detail!=='string')return
      const item=sessions.find(candidate=>candidate.id===event.detail&&candidate.structured)
      if(!item)return
      event.preventDefault();chooseSession(item)
    }
    window.addEventListener('reet:show-session',showSession)
    return()=>window.removeEventListener('reet:show-session',showSession)
  })
  // A Factory session that has ended offers the pipeline's next stage, else a Factory session that is working now.
  // Auto-follow moves there on its own, but only from a session that was live while it was open here.
  let followOn=$state(readFollow((()=>{try{return localStorage}catch{return undefined}})())),followSeen='',followDismissed=$state('')
  const sessionLive=(id:string)=>{const found=sessions.find(item=>item.id===id);return !!found&&!terminalClosed(found.state)}
  const follow=$derived(followTarget(selectedSession,factory,sessions,sessionLive))
  function setFollow(on:boolean){followOn=on;try{localStorage.setItem(FOLLOW_KEY,on?'1':'0')}catch{/* optional browser preference */}}
  function goFollow(){const item=follow&&sessions.find(row=>row.id===follow.id);if(item)chooseSession(item)}
  $effect(()=>{
    // Only a session that ends while it is the one being watched is followed: any other selection clears the marker.
    if(followSeen&&followSeen!==selectedSession)followSeen=''
    if(sessionLive(selectedSession)){followSeen=selectedSession;return}
    if(followOn&&follow&&followSeen===selectedSession)goFollow()
  })
  function openSession(item: Pick<TerminalSession,'id'|'agentId'>) { openingTerminal='';selectedStart='';startLost='';selectedAgent=item.agentId;selectedSession=item.id;title=creations[selectedAgent]?.title||'Shell';error='';folderNote='';remember() }
  function chooseSession(item: TerminalSession) { openSession(item);sidePanel.closeDrawer() }
  // Open terminal on a machine (?open=1) is one action: join a usable session, or start one plain shell. It runs once,
  // after the first listing read, and never on a deep link that already names a session.
  function openTerminalFromCard(){
    if(openTerminalAttempted)return
    openTerminalAttempted=true
    if(!openTerminalIntent||!selectedAgent||openTerminalLinkedSession)return
    const agent=selectedAgent
    const current=machines.find(item=>item.agentId===agent)
    if(selectedSession){
      // firstLoad already joined a running session (or the address named one): attach, but say when its machine is away.
      if(current&&(!current.ready||current.serverEnabled===false))error=awayNote(current)
      return
    }
    const target=reusableSessionFor(listed,agent)
    if(target){
      chooseSession(target)
      if(current&&(!current.ready||current.serverEnabled===false))error=awayNote(current)
      return
    }
    if(!current||current.serverEnabled===false||!current.ready||readiness(current)){error=current?.locked?readiness(current):`Open terminal needs ${current?.host||'that machine'} to be online. ${readiness(current)||'It is reconnecting. Try again when it is ready.'}`;return}
    if(!canCreateFor(agent)){error=accountActive>=SESSIONS_PER_ACCOUNT?`Open terminal could not start a shell: your account already has ${SESSIONS_PER_ACCOUNT} active sessions. End one and try again.`:'Open terminal could not start a shell on this machine. Try again in a moment.';return}
    selectTerminalMachine(agent)
    creations={...creations,[agent]:{requestId:openTerminalRequestId(agent),title:autoName,dir:'',projectId:undefined,error:''}}
    void create()
  }
  async function refresh(signal?: AbortSignal) {
    if(disposed)return
    if(refreshing){refreshAgain=true;return}
    refreshing=true
    const version=inventoryVersion, request=new AbortController();refreshRequest=request
    const stop=()=>request.abort()
    if(signal?.aborted)request.abort()
    signal?.addEventListener('abort',stop,{once:true})
    const timeout=setTimeout(stop,10000)
    const firstLoad=loading, askedFor=selectedSession, begun=startView?.state==='started'?selectedStart:''
    // The Factory read is a helper: bounded on its own, so a slow one cannot hold up the sessions or fail the refresh.
    const factorySignal=AbortSignal.any([request.signal,AbortSignal.timeout(4000)])
    try {
      const [nextMachines,next,nextHealth,nextProjects,nextDesks,nextOutcomes]=await Promise.all([terminalFleet(request.signal),terminalInventory(request.signal,askedFor),machineHealth(request.signal).then(data=>({data,error:''})).catch(()=>({data:null,error:'Resource readings are temporarily unavailable. Existing readings are marked by their observation time.'})),folderProjectList(request.signal).then(answer=>({projects:answer.projects})).catch(()=>({projects:null})),listDesks(request.signal).then(data=>({data})).catch(()=>({data:undefined})),listGafferOutcomes(factorySignal).then(found=>({found})).catch(()=>({found:undefined}))])
      if(disposed)return
      // A pre-mutation observation must not overwrite a confirmed local result.
      if(version!==inventoryVersion){refreshAgain=true;return}
      const nextSessions=next.sessions
      statusError='';accessDenied=false
      const selectionBeforeRefresh=selectedSession
      const removedAfterClose=sessions.find(item=>item.id===selectedSession)?.removeHistory&&!nextSessions.some(item=>item.id===selectedSession)
      if(firstLoad&&fromPush&&selectedSession&&!nextSessions.some(item=>item.id===selectedSession)){location.replace('/sessions?view=list&gone=1');return}
      machines=nextMachines.machines;vmList=nextMachines.vms;sessions=nextSessions;starts=[...next.starts.map(view=>newerView(starts.find(item=>item.requestId===view.requestId),view)),...starts.filter(item=>(item.requestId===selectedStart||(item.state==='started'&&item.session?.id!==askedFor&&next.sessions.some(their=>their.id===item.session?.id)))&&!next.starts.some(view=>view.requestId===item.requestId))];startListed=begun;listingLoaded=true;for(const [id,{text}] of writings)if(text&&!starts.some(item=>item.requestId===id))readStarted(id) // a listing for another session does not say that it has started
      healthIssue=nextHealth.error;now=Date.now()
      // The session says which machine it is on, not the link: a Factory link names a microVM's host, a Usage link none.
      selectedAgent=sessions.find(item=>item.id===selectedSession)?.agentId??selectedAgent
      // A desk read that fails keeps the last list and says nothing; the listing's own onDesk mark still keeps one out.
      if(nextDesks.data)desks=nextDesks.data
      // Which sessions belong to a Factory pipeline, so the stages the Factory has finished with leave the lists. A read
      // that fails keeps the last map and says nothing: with nothing read every session shows, as before the Factory.
      if(nextOutcomes.found)factory=factoryMembers(nextOutcomes.found)
      if(nextProjects.projects)projects=nextProjects.projects
      dismissConfirmedEnds()
      // The answer to Try again was lost, but the start that it began is there.
      const again=next.starts.find(item=>item.requestId===retries.get(selectedStart))
      if(again)goOn(selectedStart,again)
      if(removedAfterClose&&selectedSession===selectionBeforeRefresh){selectedSession='';remember()}
      if(nextHealth.data){health=nextHealth.data;receivedAt=performance.now();elapsed=0}
      const openingAgent = firstLoad && !selectedSession ? openingTerminal : ''
      if(firstLoad&&!selectedSession&&!openingAgent&&!selectedStart)selectedSession=listed.find(item=>item.agentId===selectedAgent&&item.state==='running')?.id||''
      remember()
      if(firstLoad)openTerminalFromCard()
      if(openingAgent)void openMachineTerminal(openingAgent)
    } catch(e){
      if(!signal?.aborted&&!disposed){
        statusError=request.signal.aborted?'Status refresh timed out. Your existing shell is preserved.':e instanceof TerminalError?e.message:'Could not refresh machines.'
        if(e instanceof TerminalError&&[401,403].includes(e.status)){accessDenied=true;machines=[];vmList=[];sessions=[];starts=[]}
      }
    }
    finally{
      clearTimeout(timeout);signal?.removeEventListener('abort',stop);request.abort();refreshing=false;loading=false
      if(refreshAgain&&!disposed){refreshAgain=false;void refresh(signal)}
    }
  }
  function canCreateFor(agent:string){return !busy&&!actionBusy&&!accessDenied&&!!machines.find(m=>m.agentId===agent&&m.serverEnabled!==false)?.ready&&(!!creations[agent]||accountActive<SESSIONS_PER_ACCOUNT&&sessions.filter(s=>s.agentId===agent&&['creating','running','end_requested'].includes(s.state)).length<SESSIONS_PER_MACHINE)}
  function selectTerminalMachine(agent:string){
    terminalAgent=agent
    const pending=creations[agent]
    title=pending?.title||'';terminalDir=pending?.dir||'';terminalProjectId=pending?.projectId||'';error=''
  }
  function openTerminalStart(agent=selectedAgent){
    if(accessDenied||!machines.length||busy)return
    selectTerminalMachine(agent);showCreate=true;sidePanel.closeDrawer()
  }
  function quickCreate(agent:string){openTerminalStart(agent)}
  function newSession(opener?:HTMLElement){
    if(!machines.length||busy||accessDenied)return
    // An unconfirmed creation keeps its own retry: New session opens that, never a second choice.
    if(pendingCreation){openTerminalStart();return}
    newSessionProject=null;newSessionOpener=opener??null
    newSessionOpen=true
  }
  function newSessionInProject(project:FolderProject,opener:HTMLElement){
    if(!machines.length||busy||accessDenied)return
    newSessionProject=project;newSessionOpener=opener;newSessionOpen=true
  }
  async function chooseNewSession(kind:NewSessionKind){
    const project=newSessionProject,opener=newSessionOpener
    newSessionOpen=false;newSessionProject=null;newSessionOpener=null
    // An outcome is given on the Factory page, which opens its dialog on this project.
    if(kind==='factory'){location.assign(`/factory?outcome=1${project?`&project=${encodeURIComponent(project.id)}`:''}`);return}
    await tick()
    if(kind==='agent'){
      if(project){openAgentStart(project.host,opener);agentStart={agent:project.host,opener,projectId:project.id};return}
      openAgentStart(selectedAgent,opener);return
    }
    if(project){selectTerminalMachine(project.host);terminalDir=project.dir||'';terminalProjectId=project.id;showCreate=true;sidePanel.closeDrawer();return}
    openTerminalStart()
  }
  function submitCreate(){void create()}
  // The command palette: what this page and the open session can do, with the code their buttons run.
  let palette=$state(false),keysOpen=$state(false)
  $effect(()=>{paletteHost.open=()=>{palette=true};return()=>{paletteHost.open=null}})
  function paletteKey(event:KeyboardEvent){
    const key=shortcutFor(event,$shortcuts)
    if(key!=='palette'&&key!=='keys'||palette||document.querySelector('dialog[open]'))return
    event.preventDefault();event.stopPropagation();if(event.repeat)return
    if(key==='palette')palette=true;else keysOpen=true
  }
  const openTerminalPane=$derived(session&&presentation==='terminal'?terminal:undefined)
  const NO_TERMINAL='No terminal is open here.'
  const paletteItems=$derived.by<PaletteItem[]>(()=>{
    if(!palette)return []
    const opener=workspace?.querySelector<HTMLElement>('[aria-label="Session actions"]')??null,machineOff=accessDenied?'Your access to terminals has ended.':machines.length?'':'Connect a machine first.'
    const act=(id:string,label:string,run:()=>void,over:Partial<PaletteItem>={}):PaletteItem=>({id,group:'Actions',label,run,...over})
    const open=session,closed=!!open&&terminalClosed(open.state),manageOff=actionBusy?'Wait for the last change to finish.':machine?.serverEnabled===false?'Terminals are off on this server.':''
    return [
      ...machineList.map((row):PaletteItem=>({id:`shell ${row.agentId}`,group:'Machines',label:`New shell on ${row.host}`,icon:'screen',off:machineOff||row.why,run:()=>void quickShell(row.agentId)})),
      ...toolItems(paneTools(openTerminalPane).filter(tool=>!!open?.tool||tool.id!=='skills'&&tool.id!=='suggested'),toolKeys($keyLabels,isMac)).map(item=>openTerminalPane?item:{...item,off:NO_TERMINAL}),
      act('maximise','Maximise the terminal',()=>openTerminalPane?.maximise(),{icon:'expand',key:$keyLabels.maximise,off:openTerminalPane?'':NO_TERMINAL}),
      act('new','New session…',()=>newSession(),{off:machineOff}),
      act('folder','New shell in a folder…',()=>openTerminalStart(),{off:machineOff}),
      act('agent','Start an agent…',()=>openAgentStart(selectedAgent,opener),{off:machineOff}),
      ...(open?[
        act('rename','Rename this session…',()=>openAction('rename'),{icon:'compose',detail:open.title,off:manageOff}),
        closed?act('archive','Remove this session from history…',()=>openAction('archive'),{detail:open.title,off:actionBusy?manageOff:''}):act('end','End this session…',()=>openAction('end'),{detail:open.title,off:manageOff}),
      ]:[]),
      act('side','Show or hide the side panel',toggleSidebar,{icon:'panel'}),
      ...(open&&!phone?[act('details','Show or hide session details',()=>sessionScreen?.toggleContext?.(),{icon:'panelRight',off:sideSession?'Close the terminal beside the session to use details.':''}),
        act('theatre',theatre?'Exit theatre view':'Theatre view',()=>{theatre=!theatre},{icon:'theatre'})]:[]),
      act('keys','Keyboard shortcuts',()=>{keysOpen=true},{icon:'keyboard',key:$keyLabels.keys}),
      act('help','Help',()=>{detailsOpen=true}),
    ]
  })
  /** A session Jump finds opens here, without reading the page again. */
  function openPlace(row:JumpItem){
    const to=row.kind==='session'?sessions.find(item=>sessionHref(item)===row.href):undefined
    if(to)chooseSession(to)
    return !!to
  }
  async function create() {
    if(busy||accessDenied||!createMachine?.ready||createMachine.serverEnabled===false||!validTerminalTitle(title.trim()||autoName)||dirError||createAtQuota&&!requestId)return
    busy=true;error=''
    // One immutable retry operation per machine, including its original title. A project launch keeps its projectId only
    // while the folder is the project's; editing the folder clears it, and a validation refusal (422) puts the form back so
    // the person can correct the folder instead of retrying an invalid request forever.
    const agent=terminalAgent,machine=createMachine
    const originAgent=selectedAgent,origin=selectedSession||selectedStart
    const operation=creations[agent] || {requestId:crypto.randomUUID(),title:title.trim()||autoName,dir:terminalDir,projectId:terminalProjectId||undefined,error:'',...(terminalVM?{vm:{from:terminalFrom,project:terminalProject}}:{})}
    creations={...creations,[agent]:{...operation,error:''}}
    const forget=()=>{const next={...creations};delete next[agent];creations=next;clearOpenTerminalRequestId(agent)}
    let timeout:ReturnType<typeof setTimeout>|undefined
    try {
      if(operation.vm&&!operation.made){
        const ready=await vmForTerminal(machine,operation.vm.project,operation.vm.from,projects??[],AbortSignal.timeout(300000),line=>{vmLine=line})
        if(disposed)return
        if('signedout' in ready){forget();accessDenied=true;return}
        if('sentence' in ready){forget();if(terminalAgent===agent)error=ready.sentence||'The new microVM took too long. A microVM may still have been made; reet removes an unused one after about half an hour.';return}
        projectAdded(ready.project)
        operation.made=ready
        creations={...creations,[agent]:{...operation,error:''}}
      }
      const request=new AbortController();creationRequest=request
      timeout=setTimeout(()=>request.abort(),operation.made?60000:15000)
      const launch=operation.made?.launch??((operation.dir||operation.projectId)?{...(operation.dir?{dir:operation.dir}:{}),...(operation.projectId?{projectId:operation.projectId}:{})}:undefined)
      const created=await createTerminal(operation.made?.agentId??agent,operation.requestId,operation.title,100,30,request.signal,launch)
      if(disposed)return
      inventoryVersion++
      // A retry can resolve to an old closed record; let the filtered history list
      // determine visibility instead of reintroducing an archived session locally.
      if(!terminalClosed(created.state))sessions=[created,...sessions.filter(item=>item.id!==created.id)]
      if(creations[agent]?.requestId===operation.requestId){const next={...creations};delete next[agent];creations=next}
      clearOpenTerminalRequestId(agent)
      if(selectedAgent===originAgent&&(selectedSession||selectedStart)===origin){showCreate=false;chooseSession(created)}
      await refresh()
    } catch(e){
      if(disposed)return
      // A microVM that is gone is not asked for again: retrying makes a fresh one.
      if(operation.made&&vmGone(e)){forget();if(terminalAgent===agent)error=(e as TerminalError).message}
      else if(e instanceof TerminalError&&[400,422].includes(e.status)){
        // A refusal once the microVM is made keeps it, with a new request: retrying starts there, not in a second one.
        if(operation.made){creations={...creations,[agent]:{...operation,requestId:crypto.randomUUID(),error:''}};clearOpenTerminalRequestId(agent)}
        else forget()
        if(e.status===422)terminalProjectId='';if(terminalAgent===agent)error=e.message
      }
      else creations={...creations,[agent]:{...operation,error:e instanceof TerminalError?e.message:'Creation could not be confirmed. Retry the same operation.'}}
    } finally{clearTimeout(timeout);busy=false;vmLine=''}
  }
  function openAgentStart(agent:string,opener:HTMLElement|null){
    if(accessDenied||!machines.length||agentStart)return
    agentStart={agent,opener};agentFolders=undefined
    const read=++folderRead
    void getSyncState().then(state=>{if(!disposed&&read===folderRead)agentFolders=state.machines??[]}).catch(()=>{/* the home folder and a typed path still work */})
  }
  function closeAgentStart(){agentStart=null;folderRead++}
  // A project's + opens Start an agent in that project's folder: same machine, folder and project, so the new session
  // belongs to the project from its first frame. (Home's New session here sets the launch bar's project instead.)
  function startInProject(project:FolderProject,opener:HTMLElement){
    if(accessDenied||agentStart||!machines.length)return
    openAgentStart(project.host,opener)
    agentStart={agent:project.host,opener,projectId:project.id}
  }
  function openAddProject(opener:HTMLElement){
    if(accessDenied||addingProject)return
    addingProject={opener}
  }
  function projectAdded(project:FolderProject){
    inventoryVersion++
    projects=[...(projects??[]).filter(item=>item.id!==project.id),project].sort((a,b)=>a.position-b.position)
    void refresh()
  }
  // The colour is saved on the project (it follows the person to every browser); the rail shows the choice at once and
  // puts the saved project back if the write is refused.
  async function saveProjectColour(project:FolderProject,colour:ProjectColour){
    if((project.colour||'')===colour)return
    const before=projects??[]
    projects=before.map(p=>p.id===project.id?{...p,colour}:p)
    try{
      const saved=await updateFolderProject(project.id,{colour},project.version)
      projects=(projects??[]).map(p=>p.id===saved.id?saved:p)
    }catch(e){
      projects=before
      error=e instanceof TerminalError?e.message:'That colour could not be saved. Try again in a moment.'
    }
  }
  // The machine switched a session between Gaffer and the OpenCode TUI (204, also when it was already there): the
  // row follows at once, so the pane swaps, and the listing is read again (an older read in flight is discarded).
  function modeSwitched(id:string,to:'terminal'|'chat'){inventoryVersion++;sessions=sessions.map(item=>item.id===id?{...item,structured:to==='chat'}:item);void refresh()}
  // A start from the form joins the list as a new shell does, and the workspace switches to its page.
  function agentStarted(start:SessionStart,unsent=''){
    // `unsent` is what the start that it takes the place of still held. The form keeps it as a draft, which a browser may not.
    if(start.structured)writings.delete(agentStart?.again?.old??'')
    if(unsent)writingOf(start.requestId).text=unsent
    inventoryVersion++;showCreate=false;openStart(start);void refresh()
  }
  // The Machine page's Open terminal always starts a new plain shell on the selected machine. It never reuses or selects
  // an agent session already running there, so repeated use keeps adding shells beside the agent's own session.
  // A failed attempt keeps the intent in the address: reloading tries a shell again instead of silently selecting the
  // machine's running agent session, which is what the address without it would do.
  function keepOpenTerminalIntent(agent:string){
    if(!agent)return
    const url=new URL(location.href)
    url.searchParams.set('view','terminal');url.searchParams.set('agent',agent);url.searchParams.set('new','shell')
    url.searchParams.delete('session');url.searchParams.delete('theatre')
    history.replaceState(null,'',url)
  }
  async function openMachineTerminal(agent:string){
    if(!agent||accessDenied)return
    if(actionBusy){keepOpenTerminalIntent(agent);return}
    const target=machines.find(item=>item.agentId===agent)
    if(!target?.ready||target.serverEnabled===false){error=readiness(target);keepOpenTerminalIntent(agent);return}
    actionBusy=true;error=''
    try{
      const created=await createTerminal(agent,crypto.randomUUID(),titleFor('',''),100,30,AbortSignal.timeout(15000))
      if(disposed)return
      inventoryVersion++
      if(!terminalClosed(created.state))sessions=[created,...sessions.filter(item=>item.id!==created.id)]
      chooseSession(created)
      await refresh()
    }catch(e){
      if(disposed)return
      error=e instanceof TerminalError?(e.message||'That terminal could not be opened.'):'That terminal could not be opened.'
      keepOpenTerminalIntent(agent)
    }finally{actionBusy=false}
  }
  // The side panel's machines: a press opens a shell there, in the folder last used on it. A machine with a shell on its way
  // takes no second press, so two quick ones start one shell.
  const machineList=$derived(machineRows(machines,vmList,listed,new Set(),healthIssue?undefined:health,serverNow))
  let starting=$state<ReadonlySet<string>>(new Set()),folderNote=$state('')
  // What cannot be done is said over the terminal, so a drawer in front of it goes.
  function refused(why:string){error=why;if(shown==='drawer')dismissDrawer()}
  const lastFolder=(agent:string)=>sessions.filter(item=>item.agentId===agent&&!item.tool&&!item.structured&&item.dir).sort((a,b)=>b.createdAt-a.createdAt)[0]?.dir??''
  async function quickShell(agent:string){
    if(accessDenied||starting.has(agent))return
    // One whose reply was lost may be running: it is asked about again before another starts.
    if(creations[agent]){openTerminalStart(agent);return}
    starting=new Set([...starting,agent]);error='';folderNote=''
    const origin=selectedSession||selectedStart
    let dir=lastFolder(agent),note='',requestId=crypto.randomUUID()
    const start=()=>createTerminal(agent,requestId,titleFor('',dir),100,30,AbortSignal.timeout(15000),dir?{dir}:undefined)
    try{
      let created:TerminalSession
      try{created=await start()}
      catch(e){
        if(!dir||!noFolder(e))throw e
        dir='';requestId=crypto.randomUUID();created=await start();note=HOME_INSTEAD
      }
      if(disposed)return
      inventoryVersion++
      if(!terminalClosed(created.state))sessions=[created,...sessions.filter(item=>item.id!==created.id)]
      // Someone who has moved on is left where they are: the shell waits in the tabs.
      if((selectedSession||selectedStart)===origin){chooseSession(created);folderNote=note}else openTabs=openTab(openTabs,created.id)
      await refresh()
    }catch(e){
      if(disposed)return
      if(e instanceof TerminalError&&[400,401,403,409,422].includes(e.status)){refused(e.message);return}
      creations={...creations,[agent]:{requestId,title:titleFor('',dir),dir,error:e instanceof TerminalError?e.message:'Creation could not be confirmed. Retry the same operation.'}}
      if((selectedSession||selectedStart)===origin)openTerminalStart(agent);else refused('That shell may not have started. Press its machine again to check the same request.')
    }finally{starting=new Set([...starting].filter(id=>id!==agent))}
  }
  // Continue a closed session as a new terminal in the same folder, asking the agent to resume its last conversation there.
  // The operation is kept per session until its outcome is known: an uncertain failure retries the same request id.
  // A plain shell in the folder an agent session is using. It is a separate
  // session (and row), so it can sit beside the agent rather than replace it.
  async function openPlainTerminal(target=session){
    if(!target||actionBusy)return
    actionBusy=true;error=''
    try{
      const requestId=crypto.randomUUID()
      const folder=target.dir||''
      const name=folder.split('/').filter(Boolean).pop()||target.title
      const created=await createTerminal(target.agentId,requestId,`Terminal · ${name}`,100,30,AbortSignal.timeout(15000),folder?{dir:folder}:undefined)
      if(disposed)return
      inventoryVersion++
      if(!terminalClosed(created.state))sessions=[created,...sessions.filter(item=>item.id!==created.id)]
      chooseSession(created)
      await refresh()
    }catch(e){
      if(disposed)return
      error=e instanceof TerminalError?(e.message||'That terminal could not be opened.'):'That terminal could not be opened.'
    }finally{actionBusy=false}
  }
  async function openSideTerminal(target=session){
    if(!target||actionBusy||phone||sideSession)return
    actionBusy=true;error=''
    try{
      const requestId=crypto.randomUUID()
      const folder=target.dir||''
      const name=folder.split('/').filter(Boolean).pop()||target.title
      const created=await createTerminal(target.agentId,requestId,`Terminal · ${name}`,100,30,AbortSignal.timeout(15000),folder?{dir:folder}:undefined)
      if(disposed)return
      inventoryVersion++
      if(!terminalClosed(created.state))sessions=[created,...sessions.filter(item=>item.id!==created.id)]
      sideSession=created
      await refresh()
    }catch(e){
      if(disposed)return
      error=e instanceof TerminalError?(e.message||'That terminal could not be opened.'):'That terminal could not be opened.'
    }finally{actionBusy=false}
  }
  // Closing the panel closes the view only: the shell stays a listed session, ended from its own row like any other.
  function closeSideTerminal(){sideSession=null}
  async function continueSession(target=session){
    if(!target||actionBusy||recoveryInFlight(target.id,reattach,continuing))return
    const existing=continuations[target.id]
    const plain=existing?null:continuationFor(target,known.find(item=>item.agentId===target.agentId),projects??[])
    const viaVM=existing||plain?null:newVMFor(target)
    const launch=existing?.launch??plain?.launch??viaVM?.launch
    if(!launch)return
    const operation:Continuation=existing??{requestId:crypto.randomUUID(),title:target.title,launch,...(viaVM?{vm:viaVM.vm}:{})}
    continuations={...continuations,[target.id]:operation}
    actionBusy=true;error=''
    // A chat's pane says the new session is starting, and keeps saying why if it could not.
    const shown=target.structured
    if(shown)continuing={...continuing,[target.id]:{phase:'pending'}}
    const settle=()=>{const next={...continuations};delete next[target.id];continuations=next}
    const quiet=()=>{if(!shown)return;const next={...continuing};delete next[target.id];continuing=next}
    try{
      // A new microVM is made and the repository cloned into it first; its project stays on the operation, so Continue
      // again after an uncertain failure starts in that same microVM and never makes a second.
      if(operation.vm&&!operation.launch.projectId){
        // The account's limit is read before a microVM is made, not after: a refused start would leave one unused.
        if(accountActive>=SESSIONS_PER_ACCOUNT)throw new TerminalError(409,'You are at your limit of running sessions. End one, then continue.')
        const ready=await cloneForStart(operation.vm.host,operation.vm.hostName,operation.vm.repo,projects??[],AbortSignal.timeout(300000),{vm:true})
        if('signedout' in ready){settle();quiet();accessDenied=true;return}
        if(!('project' in ready))throw new TerminalError(400,`${ready.sentence||'The new microVM took too long.'} A microVM may still have been made; reet removes an unused one after about half an hour.`.trim())
        projectAdded(ready.project)
        operation.launch={...operation.launch,dir:ready.project.dir,projectId:ready.project.id}
        operation.vm={...operation.vm,host:ready.project.host}
        continuations={...continuations,[target.id]:{...operation}}
      }
      const created=await createTerminal(operation.vm?.host&&operation.launch.projectId?operation.vm.host:target.agentId,operation.requestId,operation.title,100,30,AbortSignal.timeout(operation.launch.structured||operation.vm||known.find(item=>item.agentId===target.agentId)?.kept?60000:15000),operation.launch)
      settle()
      // What was typed, and the queue, carry over to the new session's composer.
      const kept=restoreDraft(target.id);if(kept)keepDraft(created.id,kept)
      if(disposed)return
      quiet()
      inventoryVersion++
      if(!terminalClosed(created.state))sessions=[created,...sessions.filter(item=>item.id!==created.id)]
      chooseSession(created)
      await refresh()
    }catch(e){
      if(disposed)return
      // A stated refusal of this request started nothing; an uncertain failure may have, so the operation is kept.
      const definite=e instanceof TerminalError&&[400,401,403,409,422].includes(e.status)
      // Once the microVM exists a refusal keeps it (a new request id, the same project), so Continue again makes no second one.
      if(definite&&operation.vm&&operation.launch.projectId)continuations={...continuations,[target.id]:{...operation,requestId:crypto.randomUUID()}}
      else if(definite)settle()
      const reason=e instanceof TerminalError?(e.message||'The session could not be continued.'):'The continuation may have started. Continue again to check the same operation.'
      if(shown)continuing={...continuing,[target.id]:{phase:'failed',reason}}
      // Where the chat pane will not show it (another session on screen, or the pane offers Reconnect), the workspace says it.
      const offersReconnect=(reconnectable(target)||!!reattach[target.id])&&!offersContinueAfterReattach(reattach[target.id])
      if(!continuationFailureInPane({structured:target.structured===true,selected:selectedSession===target.id,offersReconnect}))error=reason
    }
    finally{actionBusy=false}
  }
  // Reconnect a lost chat in place: the same row, URL and transcript carry on. One attempt per chat at a time (the
  // server also joins a second caller to the one in flight); it never navigates and never starts another session.
  // Trust of the folder (it has OpenCode plugins) is sent only from the person's explicit Trust this folder and
  // reconnect: never by the automatic attempt, and never remembered for a later one.
  const reattachAttempts = new Map<string, symbol>()
  async function reattachSession(target: TerminalSession, opts: { auto?: boolean; trust?: boolean } = {}) {
    const auto = opts.auto === true
    const trust = reattachTrust({ auto, trust: opts.trust })
    if (recoveryInFlight(target.id, reattach, continuing)) return
    // A chat the person reconnected by hand is not also tried by itself later in this page load.
    if (!auto) autoTried.add(target.id)
    const attempt = Symbol(target.id)
    reattachAttempts.set(target.id, attempt)
    reattach = { ...reattach, [target.id]: { phase: 'pending' } }
    const current = () => !disposed && reattachAttempts.get(target.id) === attempt
    try {
      await reattachChat(target.id, { trust }, AbortSignal.timeout(80000))
      if (!current()) return
      // The controller recorded the row as running before it answered: the pane follows at once, and the listing is read again.
      inventoryVersion++
      sessions = sessions.map(item => item.id === target.id ? { ...item, state: 'running' } : item)
      await refresh()
      if (!current()) return
      reattachAttempts.delete(target.id)
      const next = { ...reattach }; delete next[target.id]; reattach = next
    } catch (e) {
      if (!current()) return
      reattachAttempts.delete(target.id)
      const code = e instanceof TerminalError ? e.code : undefined
      const quiet = quietReattachRefusal(code, auto)
      if (quiet) {
        // Only an automatic attempt is quiet: an ended chat falls back to the ended note with Continue with history; a chat
        // found still running is read again from the listing. A reconnect the person asked for shows its refusal.
        if (quiet === 'ended') personEnded = { ...personEnded, [target.id]: true }
        const next = { ...reattach }; delete next[target.id]; reattach = next
        if (quiet === 'drop') void refresh()
        return
      }
      const detail = e instanceof TerminalError ? e.detail : undefined
      const reason = e instanceof TerminalError ? e.message
        : e instanceof DOMException && e.name === 'TimeoutError' ? 'Reconnecting took too long. Try again.'
        : 'reet could not be reached to reconnect this chat. Try again.'
      reattach = { ...reattach, [target.id]: { phase: 'failed', reason, ...(code ? { code } : {}), ...(detail ? { detail } : {}) } }
    }
  }
  // The open chat, once lost on a machine that can reattach it, reconnects by itself: once per chat per page load, on
  // view or when its machine comes back. After a failure only the person retries.
  $effect(() => {
    const target = session
    if (!target) return
    const canReattach = reconnectable(target)
    const phase = reattach[target.id]?.phase ?? 'idle'
    // Not while a Continue with history of this chat is in flight; the effect runs again once it settles.
    const continuingNow = continuing[target.id]?.phase === 'pending'
    untrack(() => {
      // A chat that is running again (reconnected from another tab, say) drops a failure left from before.
      if (phase === 'failed' && !terminalClosed(target.state)) { const next = { ...reattach }; delete next[target.id]; reattach = next; return }
      if (continuingNow) return
      if (!shouldAutoReattach({ canReattach, phase, tried: autoTried, sessionId: target.id })) return
      autoTried.add(target.id)
      void reattachSession(target, { auto: true })
    })
  })
  function openAction(kind:'rename'|'end'|'archive',target=session) { if(!target)return;actionSession=target.id;actionTitle=target.title;actionState=target.state;rename=target.title;removeOnClose=endKeys.get(target.id)?.remove??(target.state==='end_requested'?(target.removeHistory??false):removeDefault);defaultOn=removeDefault;defaultEdited=false;preferenceError='';const member=factory.get(target.id);factoryEndMember=member?.working?member:undefined;factoryMode=endKeys.get(target.id)?.factory??factorySessionEndModeOf(factoryEndDefault);action=kind }
  // Removing a session whose worktree holds uncommitted work asks here, and the removal waits for the answer.
  let discarding = $state<{ w: UnsavedWorktree; answer: (yes: boolean) => void } | null>(null)
  const askDiscard = (w: UnsavedWorktree) => new Promise<boolean>(answer => { discarding = { w, answer } })
  let unreachable = $state<{ message: string; answer: (yes: boolean) => void } | null>(null)
  const askUnreachable = (message: string) => new Promise<boolean>(answer => { unreachable = { message, answer } })
  async function performAction() {
    const kind=action,id=actionSession;action=null;if(!kind||actionBusy)return
    actionBusy=true;error=''
    try {
      if(kind==='rename'){if(!validTerminalTitle(rename.trim())){error='Use a session name of 1–80 characters without control characters.';return}await renameTerminal(id,rename.trim())}
      else if(kind==='archive'){
        await archiveTerminal(id,askDiscard,askUnreachable)
        if(disposed)return
        sessions=sessions.filter(item=>item.id!==id)
        if(selectedSession===id){selectedSession='';remember()}
      }
      else {let operation=endKeys.get(id);if(!operation){operation={key:crypto.randomUUID(),remove:removeOnClose,factory:factoryEndMember?factoryMode:'leave'};endKeys.set(id,operation)}dismissAfterEnd.add(id);await endTerminal(id,operation.key,operation.remove,factorySessionEndRequest(operation.factory));if(defaultEdited&&defaultOn!==removeDefault){try{await saveProfile({terminalRemoveOnClose:defaultOn});removeDefault=defaultOn}catch{preferenceError='Session stop requested, but your default could not be saved. Change it in Account → Profile.'}}}
      inventoryVersion++
      await refresh()
    } catch(e){
      if(kind==='end'&&e instanceof TerminalError&&e.status>=400&&e.status<500&&![408,429].includes(e.status))dismissAfterEnd.delete(id)
      if(!disposed)error=e instanceof TerminalError?e.message:'Action could not be confirmed. Retry the same action.'
    }
    finally{actionBusy=false}
  }
  $effect(() => {
    // Loading initially renders a skeleton: install measurement only once the
    // real workspace is bound, and tear it down if that surface is removed.
    if (!workspace) return
    // The layout was read above, before the first paint.
    // Only this workspace (and the desk screen) asks Android browsers to resize the page for the keyboard; other pages keep the default.
    const restoreViewport=resizeForKeyboard(),viewportMeta=document.querySelector<HTMLMetaElement>('meta[name="viewport"]')
    let frame=0
    const coarse=matchMedia('(pointer:coarse)'),narrow=matchMedia(PHONE_SCREEN),tablet=matchMedia(TOUCH_TABLET)
    const editing=()=>{const focus=document.activeElement;return focus instanceof HTMLElement&&!!focus.closest('.pane,.chat-pane')&&focus.matches('textarea,input,[contenteditable]:not([contenteditable="false"])')}
    const measure=()=>{cancelAnimationFrame(frame);frame=requestAnimationFrame(()=>{
      if(!workspace)return
      const usable=pageViewport.read(browserViewport())
      const typing=editing()
      chromeFocus.session=typing
      keyboard=keyboardLikelyOpen(usable.shrink,{coarse:coarse.matches,narrow:narrow.matches||tablet.matches,editing:typing,scale:window.visualViewport?.scale??1})
      const reserved=document.querySelector<HTMLElement>('[data-gaffer-space]')?.getBoundingClientRect().height??0
      // With the keyboard down the workspace also stops above the home indicator; a keyboard covers that strip itself.
      const safeBottom=keyboard?0:safeProbe?.offsetHeight??0
      workspaceHeight=Math.max(120,usable.height-Math.max(0,workspace.getBoundingClientRect().top-usable.top)-reserved-safeBottom-(innerWidth<=700?8:0))
      if(viewportDebug){const visual=window.visualViewport;debugReading=`visualViewport.height ${visual?Math.round(visual.height):'none'} · offsetTop ${visual?Math.round(visual.offsetTop):'none'}\ninnerHeight ${innerHeight} · screen.height ${screen.height}\nused height ${Math.round(usable.height)} · keyboard ${keyboard?'open':'closed'}\ninnerWidth ${innerWidth} · visualViewport.width ${visual?Math.round(visual.width):'none'} · scale ${visual?Math.round(visual.scale*100)/100:'none'} · offsetLeft ${visual?Math.round(visual.offsetLeft):'none'}\nclientWidth ${document.documentElement.clientWidth} · scrollWidth ${document.documentElement.scrollWidth} · screen.width ${screen.width} · dpr ${devicePixelRatio}\nmeta ${viewportMeta?.getAttribute('content')??'none'}`}
    })}
    const observer=new ResizeObserver(measure),header=document.querySelector('.site-header')
    if(header)observer.observe(header)
    // The shell hides and shows the site's chrome (keyboardChrome) after this measure has set the session focus: measure again
    // whenever it does, so the height is never one taken while the top bar was aside.
    const chrome=new MutationObserver(measure)
    chrome.observe(document.documentElement,{attributes:true,attributeFilter:['data-chrome-aside','data-bottom-tabs','data-session-focus','data-gaffer-anchor','data-gaffer-editing']})
    const viewportChanged=()=>sidePanel.measure()
    window.addEventListener('resize',viewportChanged)
    measure();window.addEventListener('resize',measure);window.visualViewport?.addEventListener('resize',measure);window.visualViewport?.addEventListener('scroll',measure);document.addEventListener('focusin',measure);document.addEventListener('focusout',measure)
    return()=>{restoreViewport();cancelAnimationFrame(frame);observer.disconnect();chrome.disconnect();window.removeEventListener('resize',viewportChanged);window.removeEventListener('resize',measure);window.visualViewport?.removeEventListener('resize',measure);window.visualViewport?.removeEventListener('scroll',measure);document.removeEventListener('focusin',measure);document.removeEventListener('focusout',measure)}
  })
  onMount(()=>{
    const abort=new AbortController();void refresh(abort.signal)
    void getProfile().then(result=>{if(!disposed){removeDefault=result.profile.terminalRemoveOnClose??false;factoryEndDefault=factorySessionEndModeOf(result.profile.factorySessionEndMode)}}).catch(()=>{/* safe default keeps history */})
    const poll=setInterval(()=>{if(document.visibilityState==='visible')void refresh(abort.signal)},15000)
    const clock=setInterval(()=>{elapsed=performance.now()-receivedAt},1000)
    const wake=()=>{if(document.visibilityState==='visible')void refresh(abort.signal)}
    document.addEventListener('visibilitychange',wake);window.addEventListener('online',wake)
    // An answer made anywhere reloads this list now, through the same fenced refresh as the poll.
    const offAttention=onAttentionChanged(()=>{void refresh(abort.signal)})
    return()=>{offAttention();disposed=true;abort.abort();refreshRequest?.abort();creationRequest?.abort();clearInterval(poll);clearInterval(clock);document.removeEventListener('visibilitychange',wake);window.removeEventListener('online',wake)}
  })
</script>

{#snippet createForm()}
  <form class="create-form" onsubmit={event => { event.preventDefault(); submitCreate() }}>
    {#if formCreation?.error}<p class="creation-error" role="alert">{formCreation.error} The creation is unconfirmed. Retry checks the original operation.</p>{/if}
    <div class="terminal-fields">
      <h2>Where should the shell open?</h2>
    <label>Machine<select aria-label="Machine" value={terminalAgent} disabled={busy} required onchange={event=>selectTerminalMachine(event.currentTarget.value)}>
      <option value="" disabled>Choose a machine…</option>
      {#each machines as item (item.agentId)}<option value={item.agentId}>{item.host}{item.ready?'':' · Unavailable'}</option>{/each}
    </select></label>
    <label>Folder<input bind:value={terminalDir} disabled={busy || !!requestId} oninput={()=>{terminalProjectId=''}} placeholder="Home folder (default)" aria-invalid={!!dirError} aria-describedby="terminal-folder-help" /></label>
    <p id="terminal-folder-help">{dirError || 'Leave empty for the machine’s home folder, or enter a full path starting with /.'}</p>
    <label>New session name<input bind:value={title} disabled={busy || !!requestId} maxlength="80" placeholder={autoName} aria-describedby="terminal-name-help" /></label>
    <p id="terminal-name-help">Optional. Left empty, the session is called {autoName}.</p>
    </div>
    <aside class="terminal-fields configuration">
      <h2>Configuration</h2>
    <TerminalRuns id="terminal-create" machine={createMachine} project={terminalProject} folder={terminalDir} disabled={busy || !!requestId} bind:vm={terminalVM} bind:from={terminalFrom} />
    {#if busy && vmLine}<p role="status">{vmLine}</p>{/if}
    {#if !createMachine?.ready || createMachine.serverEnabled===false}<p class="create-reason" role="status">{#if readiness(createMachine)}<Sentence text={readiness(createMachine)} />{:else}Choose a machine before creating a shell.{/if}</p>{/if}
    <p>{createActive} / {SESSIONS_PER_MACHINE} active on this machine · {accountActive} / {SESSIONS_PER_ACCOUNT} across your account{createAtQuota ? ' · Session limit reached' : ''}. Existing shells keep running when you switch or disconnect.</p>
    </aside>
    <div class="terminal-actions">
      <button type="button" class="btn quiet" onclick={() => showCreate = false}>{busy ? 'Back to sessions' : 'Cancel'}</button>
    <button class="btn primary" disabled={busy || !validTerminalTitle(title.trim()||autoName) || !!dirError || !createMachine?.ready || createMachine.serverEnabled===false || createAtQuota && !requestId} aria-busy={busy}>{busy ? 'Creating…' : requestId ? 'Retry creation' : 'New terminal'}</button>
    </div>
  </form>
{/snippet}

{#snippet machinesSection(mini: boolean)}
  <MachineList {mini} rows={machineList} {starting} current={selectedSession} onshell={agent=>void quickShell(agent)} onfolder={openTerminalStart} onagent={openAgentStart} onopen={chooseSession} onrefused={refused} />
{/snippet}
{#snippet startedLine()}{#if opened}{@const start = opened}<StartReady {start} project={projectName(start, projects)} onagain={() => sendLost(start)} />{/if}{/snippet}
{#snippet startPanel()}{#if startView}<StartDetails start={startView} project={startProject} />{/if}{/snippet}
{#snippet sessionDetailsControl()}
  <button class="btn details-toggle" bind:this={contextButton} aria-expanded={sideSession ? false : contextOpen} aria-controls="session-details-panel" aria-label="Session details panel"
    title={sideSession ? 'Close the terminal beside the session to use details' : contextOpen ? 'Hide session details' : 'Show session details'} disabled={!!sideSession}
    onclick={() => sessionScreen?.toggleContext?.()}><TerminalIcon name="panelRight"/><span>Details</span></button>
{/snippet}


<svelte:window onkeydowncapture={paletteKey} />
{#if loading}
  <WorkspaceSkeleton label="Loading your sessions" context={!theatre && (!!selectedSession || !!selectedAgent)} session={!!selectedSession || !!selectedStart} />
{:else}
<i class="safe-probe" bind:this={safeProbe} aria-hidden="true"></i>
<section class="workspace" class:theatre class:keyboard class:resizing={sidePanel.resizing} bind:this={workspace} style={`--workspace-height:${workspaceHeight}px;--sidebar-width:${sidePanel.wanted}px;--panel-width:${shown==='mini'?MINI_WIDTH:sidePanel.width}px`} aria-label="Remote terminal workspace">
  <div class="workspace-body" class:docked={shown==='docked'||shown==='mini'} bind:clientWidth={sidePanel.bodyWidth}>
    {#if shown!=='closed' && !unread}<SessionSidebar bind:this={sessionPanel} {factory} {machines} {known} sessions={listed} starts={rows.starts} {reconnecting} {projects} projectRunning={runningByProject} currentProject={currentProjectId} onprojectstart={startInProject} onprojectnew={newSessionInProject} onprojectadd={openAddProject} onprojectcolour={saveProjectColour} {serverNow} {selectedAgent} {selectedSession} {selectedStart} layout={shown} collapseLabel={phone?'Close session navigation':'Shrink sessions to a mini rail'} pinnable={!phone&&sidePanel.viewport<ALWAYS_DOCKED} pinned={sidePanel.keptOpen} onpin={()=>sidePanel.togglePin()} onexpand={expand} onfind={findSessions} onnewsession={newSession} preferenceKey={`${preferenceKey}:sessions`} onnew={quickCreate} cancreate={canCreateFor} onselect={chooseSession} onstart={openStart} onclose={chevron} onrefresh={()=>void refresh()} onagent={openAgentStart} onaction={openAction} ondisconnect={()=>terminal?.disconnect()} busy={actionBusy} {machinesSection} ondismiss={dismissDrawer} />{/if}
    {#if shown==='drawer'}<div class="drawer-scrim" aria-hidden="true" onclick={dismissDrawer}></div>{/if}
    {#if (shown==='docked'||shown==='mini')&&!unread}
      <!-- A focusable window splitter: drag (pointer capture), Left/Right 16 px, Home the mini rail, End the widest, double-click 248 px. -->
      <PanelResizer value={shown==='mini'?MINI_WIDTH:sidePanel.width} min={MINI_WIDTH} max={sidePanel.max} resetValue={PANEL_DEFAULT}
        label="Resize session navigation" controls="terminal-sessions" extraClass="panel-separator" mode="inline"
        position="grid-column: 2; grid-row: 1 / -1" minText="Mini rail"
        snap={{ value: MINI_WIDTH, below: SNAP_TO_MINI, restore: PANEL_MIN }}
        onchange={width=>sidePanel.setWidth(width)} oncommit={width=>sidePanel.commitWidth(width)} onresizing={active=>sidePanel.resizing=active} />
    {/if}
    <div class="workspace-main" class:unread inert={shown==='drawer'}>
    <header class="workspace-toolbar">
      {#if phone && !onScreen}<a class="home-link" href="/sessions" aria-label="Back to sessions">←</a>{/if}
      <button class="panel-toggle" aria-expanded={sidePanel.open} aria-controls="terminal-sessions" aria-label="Sessions panel" title={sidePanel.open?'Hide machines and sessions':'Show machines and sessions'} onclick={toggleSidebar}><TerminalIcon name="panel"/></button>
      {#if !onScreen}<h1>Sessions</h1>{/if}{#if (onScreen || tabSessions.length) && !accessDenied && !phone}<SessionTabs tabs={tabSessions} current={session?.id ?? ''} onselect={chooseSession} onclose={closeSessionTab} onnew={newSession} />{/if}
      <div class="workspace-actions"><span class="plan-slot"><FleetPlanMeters {machines} max={2}/></span>{#if !onScreen}<button class="btn quiet" aria-label="Help & shortcuts" onclick={() => detailsOpen = true}>Help</button>{/if}<button class="btn primary new-button" disabled={!machines.length} onclick={()=>newSession()} aria-label="New session"><span class="wide-label">New session</span><span class="mobile-label">New</span></button></div>
    </header>
    {#if preferenceError}<p class="workspace-notice bad" role="status">{preferenceError}</p>{/if}
    {#if statusError && listingLoaded}<p class="workspace-notice bad" role="status">{statusError} <button onclick={()=>void refresh()}>Retry status</button></p>{/if}
    {#if pendingCreation && !showCreate}<p class="workspace-notice" role="status">A creation on this machine is unconfirmed. <button onclick={()=>openTerminalStart()}>Review creation</button></p>{/if}
    {#if error && !showCreate}<p class="workspace-notice bad" role="alert"><Sentence text={error} /> <button onclick={() => void refresh()}>Retry status</button></p>{/if}
    {#if folderNote}<p class="workspace-notice" role="status">{folderNote}</p>{/if}
    <div class="terminal-stage">
      {#if accessDenied}<div class="empty"><h2>Terminal access unavailable</h2><p>Your account no longer has terminal access. Sign in again or ask the owner to check your permissions. Existing shells were not ended.</p><button class="btn" onclick={()=>void refresh()}>Check access again</button></div>
      {:else if unread}<div class="empty" role="status"><h2>Your sessions could not be read.</h2><p>Nothing is shown because nothing was read, not because there are no machines or sessions. Sessions that are running are not affected.</p><p class="unread-why">{statusError}</p><button class="btn" type="button" onclick={()=>void refresh()}>Try again</button></div>
      {:else if !machines.length}<div class="empty"><span class="empty-icon" aria-hidden="true">›_</span><h2>Connect your first machine</h2><p>Enroll a machine and enable terminal access locally to open a shell here.</p><a class="btn primary" href="/machines#add-machine">Connect a machine</a></div>
      {:else if onScreen}
        <!-- The session screen hosts the live terminal pane, unchanged: tabs and header above it, the context panel beside it.
             It is one screen for a start and its session, so that it stands still when the one becomes the other. -->
        {#if session&&follow&&followDismissed!==session.id}
          <div class="follow-bar" role="status">
            <span class="follow-text">{follow.why==='next'?'Next stage running':'Still working'}: <strong>{follow.title}</strong></span>
            <button class="btn primary" type="button" onclick={goFollow}>Switch to it</button>
            <label class="follow-auto"><input type="checkbox" checked={followOn} onchange={event=>setFollow(event.currentTarget.checked)}/>Follow the Factory automatically</label>
            <button class="follow-close" type="button" aria-label="Dismiss" onclick={()=>followDismissed=session.id}>✕</button>
          </div>
        {/if}
        <SessionScreen bind:this={sessionScreen} starting={startState && { ...startState, panel: startPanel }} factory={factory.get(onScreen.id)} session={onScreen} {sessions} machines={known} health={health.machines} {projects} now={serverNow} {theatre} {keyboard} busy={actionBusy}
          view={session ? presentation : undefined} onview={session ? choosePresentation : undefined} nativeAvailable={nativeInfo.key === nativeKey && nativeInfo.info.available} nativePending={nativeInfo.pending} nativeReason={nativeInfo.info.reason} contextControls={sessionDetailsControl} contextKey={`${preferenceKey}:context`} contextId="session-details-panel" bind:contextOpen oncontextclosed={() => contextButton?.focus()} onresizing={active => contextResizing = active}
          onaction={kind => openAction(kind)} ontheatre={() => theatre = !theatre} tools={phone ? null : terminal} oncommands={() => palette = true} onhelp={() => detailsOpen = true} onrefresh={() => void refresh()} onsignedout={() => { accessDenied = true }}
          insightChat={insightChat?.id === onScreen.id ? insightChat.state : undefined}
          insightProgress={insightChat?.id === onScreen.id ? insightChat.progress : undefined}
          chatBusy={session?.structured && chatBusy?.id === session.id ? chatBusy.busy : undefined} onmode={modeSwitched}
          oncontinue={session && continuation ? () => void continueSession(session) : undefined} continueChat={continuation?.chat === true} continueNewVM={newVMOffered}
          onterminal={session ? () => void openPlainTerminal(session) : undefined}
          onside={session && !phone ? () => void openSideTerminal(session) : undefined}
          showSide={!!sideSession}
          >
          {#snippet side()}
            {#if sideSession}
              {@const pane = sideSession}
              <div class="side-terminal">
                <div class="side-terminal-head"><strong>{pane.title}</strong><button type="button" onclick={closeSideTerminal}>Close</button></div>
                <TerminalPane {keyboard} session={pane} historySupported={false} uploadsSupported={false} uploadsOff host={known.find(item => item.agentId === pane.agentId)?.host || 'Unavailable machine'} user={machine?.capabilities?.osUser || ''} actionDisabled={actionBusy} />
              </div>
            {/if}
          {/snippet}
          {#if !session}
            {#key startPage}<StartView bind:this={startPane} start={startView} writing={startWriting} runs={startRuns} project={startProject} busy={startBusy} lost={startLost} gone={startGone === selectedStart} onact={action => void actOnStart(action)} onsend={() => sendToStart(selectedStart, startWriting)} />{/key}
          {:else}
          {#if setup || session.state === 'end_requested'}<div class="workspace-notice" role="status">{#if session.state === 'end_requested'}End requested. Waiting for this machine to confirm; the shell still counts towards its limit.{:else}<Sentence text={setup} />{/if}<button onclick={() => detailsOpen = true}>View details</button></div>{/if}
          {#if terminalClosed(session.state) && reattach[session.id]?.phase !== 'pending'}<div class="workspace-notice ended-banner" role="status"><span>This session has ended. Its output stays below.</span><span class="ended-banner-actions">{#if !session.structured}<button type="button" disabled={!machines.length || accountActive>=SESSIONS_PER_ACCOUNT} onclick={event=>openAgentStart(session.agentId,event.currentTarget)}>Start a new agent session</button>{/if}<button type="button" disabled={!machines.length || busy} onclick={()=>openTerminalStart()}>New terminal</button></span></div>{/if}
          <!-- Keyed by the session and its mode, so a switch between Gaffer and the OpenCode TUI mounts the other pane. -->
          {#key session.id + ':' + (session.structured ? 'chat' : 'term')}
            {#if session.structured}
              {@const reattachable = reconnectable(session)}
              <div class="session-presentation" data-session-presentation="chat" hidden={presentation !== 'chat'} inert={presentation !== 'chat'}>
              <ChatPane bind:this={chatPane} {session} opening={opened?.launch ? { prompt: opened.launch.prompt, line: startedLine, left: startLeft } : undefined} locked={machine?.locked?SESSION_LOCKED:''} project={projects?.find(p => p.id === session.projectId)} planLimits={machine?.capabilities?.agentAccounts===true} planHost={machine?.host??''} usageNote={usageUpdateNote(machine?.capabilities, machine?.host??'')} liveControls={machine?.capabilities?.acpLiveControls??false} reattach={reattach[session.id]} onreattach={reattachable || reattach[session.id] ? () => void reattachSession(session, { auto: false }) : undefined} ontrustreattach={reattachable || reattach[session.id] ? () => void reattachSession(session, { auto: false, trust: true }) : undefined} continuation={continuing[session.id]} oncontinue={continuation?.chat?()=>void continueSession(session):undefined} continueNote={newVMOffered?newVMNote(session):''} continueLabel={newVMOffered?'Continue in a new reet microVM':''} continueOff={actionBusy||accountActive>=SESSIONS_PER_ACCOUNT||!(newVMOffered||machine?.ready||machine?.kept)||machine?.serverEnabled===false} onnewchat={opener=>openAgentStart(session.agentId,opener)} onterminal={()=>sessionScreen?.showTerminal?.()} terminal={sessionScreen?.getTerminalWay?.()} newChatOff={actionBusy||!machines.length||accountActive>=SESSIONS_PER_ACCOUNT} onstate={(state, progress) => { insightChat = { id: session.id, state, progress } }} onbusy={busy => { chatBusy = { id: session.id, busy } }} uploadsSupported={machine?.capabilities?.uploads??false} uploadsOff={machine?.capabilities?.uploadsOff??false} acpImages={structuredAgent(machine?.capabilities, session.tool)?.images??false} acpModel={structuredAgent(machine?.capabilities, session.tool)?.model??false} agentModes={structuredAgent(machine?.capabilities, session.tool)?.modes??[]} />
              </div>
              {#if terminalMounted[session.id]}
                <div class="session-presentation" data-session-presentation="terminal" hidden={presentation !== 'terminal'} inert={presentation !== 'terminal'}>
                  <TerminalPane bind:actions={terminal} chrome={phone || 'state'} nativeView visible={presentation === 'terminal'} {keyboard} headerTheatre historySupported={false} uploadsSupported={false} holdSize={sidePanel.resizing || contextResizing} sessionsVisible={shown!=='closed'} onsessions={paneSessions} bind:theatre {session} host={machine?.host || 'Unavailable machine'} user={machine?.capabilities?.osUser || ''} />
                </div>
              {/if}

            {:else}
              <TerminalPane bind:actions={terminal} chrome={phone || 'state'} {keyboard} headerTheatre footnote={phone || !session.tool ? '' : `Approvals: ${session.yolo ? 'YOLO' : 'Ask me'}`} holdSize={sidePanel.resizing || contextResizing} sessionsVisible={shown!=='closed'} onsessions={paneSessions} bind:theatre {session} historySupported={machine?.capabilities?.commandHistory??false} uploadsSupported={machine?.capabilities?.uploads??false} uploadsOff={machine?.capabilities?.uploadsOff??false} host={machine?.host || 'Unavailable machine'} user={machine?.capabilities?.osUser || ''} onrename={() => openAction('rename')} onend={() => openAction('end')} onarchive={() => openAction('archive')} archiveDisabled={actionBusy} actionDisabled={actionBusy || machine?.serverEnabled === false} />
            {/if}
          {/key}
          {/if}
        </SessionScreen>
      {:else if selectedStart}
        <StartView writing={startWriting} lost={startLost} gone={startGone === selectedStart} onact={action => void actOnStart(action)} onsend={() => sendToStart(selectedStart, startWriting)} />
      {:else}
        <StartPage heading={startWords.heading} lede={startWords.lede} ondetails={selectedAgent && !selectedSession && setup ? () => detailsOpen = true : undefined} running={resumeSessions} starts={resumeStarts} rows={machineList} {machines} {sessionsOn} health={healthIssue ? undefined : health} now={serverNow} {starting}
          factory={!!$gafferChatEntry} agentOff={accountActive >= SESSIONS_PER_ACCOUNT} hostOf={agent => known.find(item => item.agentId === agent)?.host || 'Unavailable machine'}
          onopen={chooseSession} onstart={openStart} onshell={agent => void quickShell(agent)} onagent={opener => openAgentStart(selectedAgent, opener)} />
      {/if}
    </div>
    </div>
  </div>
  {#if !onScreen && machines.length && !phone && !accessDenied && !unread}
    <StatusBar>
      {#snippet facts()}
        <span class="fleet"><b>{machineList.filter(row => row.online).length} of {machineList.length} {machineList.length === 1 ? 'machine' : 'machines'} online</b></span>
        <span>{accountActive} {accountActive === 1 ? 'session' : 'sessions'} running</span>
        {#if needing}<span class="needing">{needLabel(needing)}</span>{/if}
      {/snippet}
    </StatusBar>
  {/if}
  {#if onScreen && !phone && !theatre && !keyboard}
    <StatusBar host={machine?.host || 'Unavailable machine'} dir={session ? dirLabel(session.worktreePath || session.dir || '') : ''} health={machineStatus} now={serverNow} unavailable={!!healthIssue || !machine?.ready}>
      {#if onScreen.tool && (session || startView?.launch)}<span class="approvals" class:yolo={onScreen.yolo}>Approvals: {onScreen.yolo ? 'YOLO' : 'Ask me'}</span>{/if}
      {#if linkWord}<span class="link" data-live={linkWord === 'Live' ? '' : undefined}>{linkWord}</span>{/if}
    </StatusBar>
  {/if}
</section>
{/if}

{#if viewportDebug}<pre class="viewport-debug" aria-hidden="true">{debugReading}</pre>{/if}
{#if palette}<CommandPalette actions={paletteItems} oninsert={command=>openTerminalPane?.insert(command)} insertOff={openTerminalPane?.live?'':NO_TERMINAL} own={openPlace} onclose={()=>{palette=false}} />{/if}
{#if newSessionOpen}<NewSessionChoice project={newSessionProject?.name ?? ''} machine={newSessionProject ? newSessionProject.machine || startMachine?.host || '' : startMachine?.host || ''} factory={!!$gafferChatEntry}
  onchoose={kind => void chooseNewSession(kind)} onclose={() => { newSessionOpen = false; newSessionProject = null; newSessionOpener = null }} />{/if}
{#if showCreate}<LaunchPage title="New terminal session" onback={() => showCreate = false}>{#if error}<p class="dialog-copy" role="alert">{error}</p>{/if}{@render createForm()}</LaunchPage>{/if}
{#if agentStart && !(agentStart.again && loading)}<StartAgentDialog machines={formMachines} {projects} snapshot={agentFolders} initialAgent={agentStart.agent} projectId={agentStart.projectId ?? ''} again={agentStart.again} opener={agentStart.opener} onstarted={agentStarted} onaddmachine={()=>location.assign('/machines#add-machine')} onclose={closeAgentStart} />{/if}
{#if addingProject}<AddProjectDialog {machines} opener={addingProject.opener} onadded={projectAdded} onsignedout={()=>{accessDenied=true;addingProject=null}} onclose={()=>addingProject=null} />{/if}
{#if keysOpen}<ShortcutsDialog onclose={()=>{keysOpen=false}}/>{/if}
{#if detailsOpen}<WorkspaceDialog title="Machine & terminal details" onclose={() => detailsOpen = false}>
  <p class="dialog-copy">{machine?.host || 'No machine selected'}{machine?.capabilities?.osUser ? ` · Shell user ${machine.capabilities.osUser}` : ''}</p>
  {#if setup}<section class="setup-notice"><h3>{machine?.locked ? 'Machine locked' : 'Terminal setup'}</h3><p><Sentence text={setup} /></p>{#if machine?.serverEnabled !== false && !machine?.locked && !machine?.capabilities?.terminalEnabled}<pre>reet agent terminal setup</pre><CopyButton text={'reet agent terminal setup'} label="Copy local terminal setup" />{:else if machine?.capabilities?.readiness === 'supervisor_unavailable'}<pre>reet agent stop
reet agent service install</pre><CopyButton text={'reet agent stop\nreet agent service install'} label="Copy service install command" />{/if}</section>{/if}
  {#if healthIssue}<p class="dialog-copy" role="status">{healthIssue}</p>{/if}
  <section aria-label="Machine diagnostics"><h3>Machine health</h3><MachineHealthStrip health={machineStatus} {serverNow} />{#key selectedAgent}<HealthHistory agent={selectedAgent} />{/key}</section>
  <TerminalCommandReference />
  <section class="shortcut-help"><h3>Keyboard &amp; clipboard</h3><p>Ctrl+C interrupts the shell. On Windows/Linux, Ctrl+C copies selected terminal output; use Interrupt to send Ctrl+C when text is selected. On Mac, Cmd+C copies.</p><p>Ctrl+V / Cmd+V pastes. Ctrl+Shift+V does the same. Right-click the terminal for Copy/Paste; Shift+right-click keeps the browser menu. Ctrl+X stays a shell/editor key; cut works normally in editable app fields.</p><p>Multiple lines, control characters and large pastes need review. Disconnect keeps the shell running. End session stops its running work.</p><button type="button" class="btn" onclick={()=>{detailsOpen=false;keysOpen=true}}>Keyboard shortcuts</button></section>
</WorkspaceDialog>{/if}
{#if action === 'rename'}<ConfirmDialog title="Rename session" body="Only the display name changes. The running shell stays the same." confirmLabel="Save name" onconfirm={() => void performAction()} oncancel={() => action = null}><label>Session name<input bind:value={rename} maxlength="80" required /></label></ConfirmDialog>{:else if action === 'end'}<ConfirmDialog title={`End ${actionTitle}?`} body={`${factoryEndWarning(factory.get(actionSession)) ? `${factoryEndWarning(factory.get(actionSession))} ` : ''}This stops the shell and its running jobs. Disconnecting keeps them running. If the machine is offline, the request stays pending until it reconnects.`} confirmLabel="End session" danger onconfirm={() => void performAction()} oncancel={() => action = null}><div class="end-options"><div class="option"><label><input type="checkbox" bind:checked={removeOnClose} disabled={endKeys.has(actionSession)||sessions.find(item=>item.id===actionSession)?.state==='end_requested'} /><span>Remove from history when this session ends</span></label><p>The worktree is removed when it can be; unsaved work stays listed for you to decide. Pending sessions remain visible until the machine confirms they have ended.</p></div><div class="option"><label><input type="checkbox" bind:checked={defaultOn} onchange={()=>defaultEdited=true} /><span>Remove from history by default</span></label><p>{defaultOn===removeDefault?(removeDefault?'This is your current default. Untick to change it.':'Not your current default. Tick to change it.'):(defaultOn?'Will become your default when you end this session.':'Your default will change to keeping history when you end this session.')}</p></div>{#if factoryEndMember}<fieldset class="factory-end"><legend>Factory outcome “{factoryEndMember.objective}”</legend><div class="option"><label><input type="checkbox" checked={factoryMode !== 'leave'} onchange={event=>factoryMode=event.currentTarget.checked?(factoryMode==='leave'?FACTORY_SESSION_END_DEFAULT:factoryMode):'leave'} /><span>Stop following the outcome</span></label></div>{#if factoryMode !== 'leave'}<div class="option"><label><input type="checkbox" checked={factoryMode === 'delete'} onchange={event=>factoryMode=event.currentTarget.checked?'delete':'archive'} /><span>Delete it for good, instead of archiving it</span></label><p>{factoryMode === 'delete' ? 'Its report and totals are erased. The session and pull requests it started are not touched.' : 'It leaves the Factory floor and can be restored later.'}</p></div>{/if}</fieldset>{/if}<a href="/account#profile">Manage terminal preferences →</a></div></ConfirmDialog>{:else if action === 'archive'}<ConfirmDialog title={`Remove ${actionTitle} from history?`} body={`${factoryEndWarning(factory.get(actionSession), true) ? `${factoryEndWarning(factory.get(actionSession), true)} ` : ''}${terminalArchiveBody(actionState)}`} confirmLabel="Remove from history" onconfirm={()=>void performAction()} oncancel={()=>action=null} />{/if}
{#if discarding}
  <ConfirmDialog title="Delete uncommitted changes?" body={discardWorktreeBody(discarding.w)} confirmLabel="Delete changes" danger onconfirm={() => { discarding?.answer(true); discarding = null }} oncancel={() => { discarding?.answer(false); discarding = null }}>
    <ul class="discard-paths">{#each discarding.w.paths.slice(0, 5) as path (path)}<li><code>{path}</code></li>{/each}{#if discarding.w.paths.length > 5}<li>…</li>{/if}</ul>
  </ConfirmDialog>
{/if}
{#if unreachable}
  <ConfirmDialog title="Remove session from history anyway?" body={unreachableWorktreeBody(unreachable.message)} confirmLabel="Remove anyway" danger onconfirm={() => { unreachable?.answer(true); unreachable = null }} oncancel={() => { unreachable?.answer(false); unreachable = null }} />
{/if}

<style>
  .discard-paths { margin: 0 0 12px; padding-left: 18px; font-size: 0.875rem; overflow-wrap: anywhere; }
  .ended-banner-actions{display:flex;gap:12px;flex-wrap:wrap}.ended-banner button{font-weight:600}
  .fleet{color:var(--ink)}.fleet b{font-weight:600}.needing{color:var(--status-waiting);font-weight:600}
  /* Behind an open drawer: the page dims, and a tap on it closes the drawer. */
  .drawer-scrim{position:absolute;inset:0;z-index:7;background:var(--scrim)}
  .safe-probe{position:fixed;left:0;bottom:0;width:0;height:env(safe-area-inset-bottom,0px);visibility:hidden;pointer-events:none}
  .workspace.theatre .workspace-toolbar{display:none}
  /* Keyboard focus layout (phones only, see keyboardLikelyOpen): the terminal toolbar keeps Show sessions. */
  .workspace.keyboard .workspace-toolbar{display:none}
  /* A phone's session screen has its own back arrow in the slim header (held sideways the header gives its rows to the terminal, so the toolbar keeps its arrow). */
  .side-terminal-head { display: flex; align-items: center; gap: 8px; padding: 8px 12px; border-bottom: 1px solid var(--line-soft); background: var(--bg-sunk); }
  .side-terminal-head strong { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: 0.875rem; }
  .side-terminal-head button { min-height: 36px; padding: 0 12px; border: 1px solid var(--line); border-radius: 8px; background: var(--card); color: var(--ink); font-size: 0.875rem; }
  .session-presentation{display:flex;flex:1;min-height:0;min-width:0;flex-direction:column}.session-presentation[hidden]{display:none}
  .follow-bar{display:flex;flex-wrap:wrap;align-items:center;gap:8px 12px;padding:8px 12px;background:var(--tint);border-bottom:1px solid var(--line);font-size:0.875rem;flex-shrink:0}.follow-text{flex:1 1 220px;min-width:0;overflow-wrap:anywhere}.follow-bar .btn{min-height:36px;padding:4px 12px}.follow-auto{display:inline-flex;align-items:center;gap:6px;color:var(--muted);cursor:pointer}.follow-close{border:0;background:none;color:var(--muted);cursor:pointer;min-width:36px;min-height:36px}.follow-close:hover{color:var(--ink)}.follow-bar :is(.btn,.follow-close):focus-visible,.follow-auto input:focus-visible{outline:2px solid var(--accent);outline-offset:2px}@media(pointer:coarse){.follow-bar .btn,.follow-close{min-height:44px;min-width:44px}.follow-auto{min-height:44px}}
    .workspace{height:var(--workspace-height);min-height:0;display:flex;flex-direction:column;border:0;border-radius:0;background:var(--bg);overflow:hidden}
  /* The panel runs from the top bar to the status bar. Beside it: the row of open sessions, then the session. */
  .workspace-main{min-width:0;min-height:0;display:flex;flex-direction:column}.workspace-main.unread{grid-column:1/-1}
  .workspace-toolbar{display:flex;align-items:center;gap:6px;box-sizing:content-box;height:44px;padding:0 8px 0 6px;border-bottom:1px solid var(--line-soft);flex-shrink:0}
  .home-link{display:inline-flex;align-items:center;justify-content:center;min-width:44px;min-height:44px;font-size:1.2rem;text-decoration:none;color:var(--ink)}.workspace-toolbar h1{font:600 14px/1.3 var(--sans);margin:0 0 0 6px}
  .panel-toggle{flex:none;display:grid;place-items:center;width:30px;height:30px;padding:0;border:0;border-radius:6px;background:transparent;color:var(--ink-soft);cursor:pointer}.panel-toggle:hover,.panel-toggle[aria-expanded=true]{color:var(--ink);background:var(--tint)}.panel-toggle:focus-visible{outline:2px solid var(--accent-text);outline-offset:-2px}
  .workspace-actions{display:flex;align-items:center;gap:8px;margin-left:auto;flex-shrink:0}.workspace-actions .btn{font-size:14px;padding:4px 12px;min-height:30px}
  .details-toggle{display:inline-flex;align-items:center;gap:7px;min-height:30px;padding:4px 10px;font-size:14px;border-color:var(--line-soft);background:none;color:var(--muted)}.details-toggle[aria-expanded=true]{color:var(--ink);background:var(--tint)}
  .link::before{content:'';display:inline-block;width:7px;height:7px;margin-right:6px;border-radius:50%;background:var(--muted)}.link[data-live]::before{background:var(--status-working)}.approvals.yolo{color:var(--warn)}
  .workspace-body{display:grid;grid-template-columns:minmax(0,1fr);grid-template-rows:minmax(0,1fr);flex:1;min-height:0;position:relative}.workspace-body.docked{grid-template-columns:var(--panel-width) 8px minmax(0,1fr)}.workspace-body.docked .workspace-main{border-left:1px solid var(--line-soft)}.terminal-stage{flex:1;min-height:0;min-width:0;display:flex;flex-direction:column;overflow:hidden}.terminal-stage :global(.pane:not(.maximised)){flex:1;min-height:0;border:0;border-radius:0;box-shadow:none}.empty{display:flex;flex-direction:column;align-items:center;justify-content:safe center;text-align:center;padding:24px;flex:1;min-height:0;overflow:auto;color:var(--muted)}.empty-icon{font:500 2.2rem var(--mono);color:var(--accent-text)}.empty .unread-why{color:var(--bad);overflow-wrap:anywhere}.empty[role=status] p{max-width:60ch}.empty h2{font:500 1.6rem var(--serif);color:var(--ink);margin:12px 0}.empty>p{font-size:0.875rem;max-width:55ch;margin:0 0 20px}.create-form{display:grid;grid-template-columns:minmax(0,1fr);gap:20px;width:100%;text-align:left;align-items:start}.create-form label{display:grid;gap:6px;font-size:0.875rem}.create-form input,.create-form select{width:100%;min-width:0}.create-form p{grid-column:1/-1;font-size:0.875rem;color:var(--muted);line-height:1.5;margin:0 0 16px;font-variant-numeric:tabular-nums}.workspace-notice{margin:0;padding:8px 12px;background:var(--tint);font-size:0.875rem;flex-shrink:0;display:flex;align-items:center;gap:8px;justify-content:space-between}.workspace-notice button{border:0;background:none;text-decoration:underline;cursor:pointer;white-space:nowrap;color:inherit;font:inherit}.bad{color:var(--bad)}.dialog-copy,.setup-notice p,.shortcut-help p{font-size:0.875rem;color:var(--muted);line-height:1.6;margin:0}.setup-notice{border:1px solid var(--line);border-left:3px solid var(--accent);padding:12px;border-radius:8px}.setup-notice pre{font-size:0.875rem;white-space:pre-wrap;overflow-wrap:anywhere}h3{font-size:0.875rem;margin:0 0 8px}.shortcut-help p+p{margin-top:8px}
  .creation-error{color:var(--bad)!important}

  .end-options{display:grid;gap:12px;margin-top:16px;font-size:0.875rem}.end-options .option{display:grid;gap:4px}.end-options label{display:flex;align-items:flex-start;gap:8px;line-height:1.5;cursor:pointer}.end-options input{flex:none;width:16px;height:16px;min-height:0;margin:2px 0 0;padding:0;border:0;background:none;accent-color:var(--accent)}.end-options p,.end-options a{margin:0;font-size:0.875rem;line-height:1.6;color:var(--muted)}.end-options p{margin-left:24px}.end-options a{justify-self:start;color:var(--accent-text)}.factory-end{margin:0;padding:10px 12px;border:1px solid var(--line);border-radius:8px}.factory-end legend{padding:0 4px;font-size:0.875rem;font-weight:600;overflow-wrap:anywhere}.factory-end .option+.option{margin-top:8px}
  .mobile-label{display:none}
  .viewport-debug{position:fixed;top:4px;right:4px;z-index:200;margin:0;padding:4px 6px;max-width:calc(100vw - 8px);white-space:pre-wrap;font:14px/1.3 var(--mono);color:#fff;background:rgb(0 0 0 / .72);border-radius:4px;pointer-events:none;user-select:none}
  .workspace.resizing{cursor:col-resize;user-select:none}
  .plan-slot{display:inline-flex;align-items:center;min-width:0}.plan-slot:empty{display:none}
  @media(max-width:650px){.workspace-actions .wide-label{display:none}.workspace-actions .mobile-label{display:inline}.empty{padding:20px 14px}.empty h2{font-size:1.35rem}.create-form{grid-template-columns:minmax(0,1fr)}.create-form p{grid-column:1}.workspace-notice{padding:5px 8px}}
  /* Gaffer's super focus on a phone, held upright or sideways: even the workspace frame and toolbar give their room to
     the conversation. */
  @media (max-width:650px), (max-height:500px) and (pointer:coarse) and (orientation:landscape){
    .workspace:has(:global(.session-screen.focus)){border:0;border-radius:0;background:var(--bg)}
    .workspace:has(:global(.session-screen.focus)) .workspace-toolbar{display:none}
  }
  @media(pointer:coarse){.panel-toggle{width:44px;height:44px}.workspace-actions .btn{min-height:44px;min-width:44px}}

  /* Under 700 px of row the icon stands for the word. */
  @container session-head (max-width:700px){.details-toggle{min-width:36px;padding:0;justify-content:center}.details-toggle span{display:none}}
  @media(max-width:650px){.details-toggle{padding:0;justify-content:center}.details-toggle span{display:none}}
  @media(pointer:coarse){.details-toggle{min-height:44px;min-width:44px}}

  .terminal-fields { display:grid; min-width:0; gap:10px }
  .terminal-fields.configuration { padding:18px; border-radius:12px; background:var(--card) }
  .terminal-fields h2 { margin:0; font:600 1.125rem/1.4 var(--sans) }
  .terminal-fields :is(input,select),.terminal-actions button { min-height:44px }
  .terminal-actions { grid-column:1/-1; display:flex; justify-content:space-between; gap:8px; border-top:1px solid var(--line); padding-top:16px }
  @media(min-width:900px) {
    .create-form { grid-template-columns:minmax(0,1.85fr) minmax(360px,1fr) }
    .terminal-actions { padding-right:64px }
  }
</style>
