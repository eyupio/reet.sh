<script lang="ts" module>
  // Type in all panes asks once in a page's lifetime; after that the button turns it on at once. Never saved.
  let confirmedAll = false
</script>

<script lang="ts">
  import { onMount, tick, untrack } from 'svelte'
  import { projectColourHex, type ProjectColour } from '../projectColour'
  import { sessionStatus } from '../sessionStatus'
  import { createTerminal, endTerminal, listFolderProjects, markSessionSeen, renameTerminal, SESSIONS_PER_ACCOUNT, SESSIONS_PER_MACHINE, sessionHref, startHref, TerminalError, terminalClosed, terminalInventory, validTerminalTitle, type FolderProject, type HealthResponse, type SessionStart, type TerminalMachine, type TerminalSession } from '../terminal/api'
  import { takeForm } from '../startBack.svelte'
  import { followStart, machinesFor, pressRefusal, pressStart, setupFor, setupOf, toDraft, Writing, type StartAgain } from '../terminal/actOnStart.svelte'
  import { restoreDraft } from '../terminal/drafts'
  import { letGo, newerView, projectName, sessionRuns, startActions, startHeading, startRefusal, type StartAction, type StartForm, wholeOf } from '../terminal/starts'
  import StartSteps from '../terminal/StartSteps.svelte'
  import LaunchPage from '../LaunchPage.svelte'
  import Sentence from '../Sentence.svelte'
  import { clearedOnView } from '../attention'
  import { signalAttentionChanged } from '../attentionSignal'
  import { gafferSessionContext } from '../gafferContext'
  import { continuationFor } from '../sessions'
  import { sessionMachines, type RunsSource } from '../vmHost'
  import { vmForTerminal, vmGone, type TerminalVM } from '../cloneForStart'
  import { getDesk, patchDesk, reopenPane, StaleDesk, type Desk, type DeskSummary } from './api'
  import { agentName, dirLabel, isRunning, PANE_CARDS, paneState, reopenable, type PaneActionKind, type PaneFailure } from './paneState'
  import { createAutosave, type Autosave, type Change, type SaveState } from './autosave'
  import type { TerminalActions } from '../terminal/TerminalPane.svelte'
  import { isPhone, screenShortSide } from '../terminal/panelLayout'
  import { browserViewport, fittedHeight, pageViewport, resizeForKeyboard } from '../terminal/sizing'
  import { shell } from '../dialogShell'
  import { layout as treeLayout, leaves, MAX_PANES, MAX_TABS, neighbour, newId, type Pane, type Split, type Tab } from './tree'
  import { deskKey } from './keys'
  import { isMac, keyLabels, shortcuts } from '../terminal/shortcuts'
  import ShortcutsDialog from '../terminal/ShortcutsDialog.svelte'
  import { pasteNeedsReview } from '../terminal/paste'
  import { sendToAll, stopReason, STOP_CHANGED, type Mode, type Now } from './typeInAll'
  import ClosePaneDialog from './ClosePaneDialog.svelte'
  import CombineTabsDialog from './CombineTabsDialog.svelte'
  import DeskMenu from './DeskMenu.svelte'
  import DeskPane from './DeskPane.svelte'
  import DeskTabs from './DeskTabs.svelte'
  import PaneToolButtons from '../terminal/PaneToolButtons.svelte'
  import StatusBar from '../terminal/StatusBar.svelte'
  import CommandPalette from '../terminal/CommandPalette.svelte'
  import { toolItems, toolKeys, type PaletteItem } from '../terminal/palette'
  import { paletteHost } from '../shell/paletteHost.svelte'
  import type { JumpItem } from '../shell/tabs'
  import { deskHolding } from './addSession'
  import DeskPanel from './DeskPanel.svelte'
  import PanelResizer from '../shell/PanelResizer.svelte'
  import ConfirmDialog from '../ConfirmDialog.svelte'
  import TerminalIcon from '../terminal/TerminalIcon.svelte'
  import { HOME_INSTEAD, machineRows, noFolder } from '../terminal/machineRows'
  import { MINI_WIDTH, PANEL_DEFAULT, PANEL_MIN, SNAP_TO_MINI } from '../terminal/panelLayout'
  import { SidePanel } from '../terminal/sidePanel.svelte'
  import { MENU_TOOLS, paneTools, ROW_TOOLS, TIGHT_TOOLS, type Tool, type ToolId } from '../terminal/paneTools'
  import CommandBar from './CommandBar.svelte'
  import NewTabDialog from './NewTabDialog.svelte'
  import AddSessionDialog from './AddSessionDialog.svelte'
  import StartAgentDialog from '../StartAgentDialog.svelte'
  import { paneFor, paneName as cleanName, putOnDesk, tabFor } from './addSession'
  import SplitArea from './SplitArea.svelte'

  // One desk: a row (the desk's name as its switcher, the tabs, the focused pane's tools, the splits, Layout and ⋯ with
  // everything else in words), the active tab's panes in their splits, and a status bar (the focused pane's machine, Type
  // in all panes and the save state). A phone keeps the row and puts the tabs under it. Every edit goes through autosave at
  // once and is saved after a short pause; a save that lost to another window is merged onto the newer copy. Opening a
  // desk starts nothing: a shell starts only from New tab, a split or a press on a pane's card (Reopen, Start, Reopen
  // all). The desk's keys (keys.ts) are caught
  // before the terminal sees them.
  let { id, userId, nav = [], desks, sessions, machines, vms = [], ready, health, healthNow = 0, healthUnavailable = false, removeOnClose = false, onopen, onlist, onnew, ondesk, onfromtemplate, onrefresh, onworkorder, onsignedout }: {
    id: string
    /** Takes a work order pasted in Start an agent to Factory's review. */
    onworkorder?: (prompt: string, projectId: string) => void
    /** Whose saved panel layout this is. */
    userId: number
    /** The pages of the site's bar, which a phone's drawer starts with. */
    nav?: { href: string; label: string }[]
    /** Every desk, for the switcher; read again every 15 seconds, so a newer version of this desk is read in. */
    desks: DeskSummary[]
    sessions: TerminalSession[]
    machines: TerminalMachine[]
    /** The VMs of those machines: for naming the machine of a session that runs on one, and for setting up again a start that was on one. */
    vms?: TerminalMachine[]
    health?: HealthResponse
    healthNow?: number
    healthUnavailable?: boolean
    /** Sessions and machines have been read at least once. */
    ready: boolean
    /** The person's setting for a session that ends (Account › Profile): it leaves Sessions, or stays there as ended. End
     *  the shell follows it, as the Sessions End dialog does. */
    removeOnClose?: boolean
    onopen: (id: string) => void
    onlist: () => void
    onnew: () => void
    /** A desk-level action from the menu: the page owns its dialogs and writes. */
    ondesk: (action: 'rename' | 'duplicate' | 'template' | 'delete', desk: Desk) => void
    /** A template opened by its address: make a desk from it. */
    onfromtemplate: (desk: Desk) => void
    /** Read the sessions and machines again (after a shell is started or ended here). */
    onrefresh: () => void
    onsignedout: (e: unknown) => void
  } = $props()

  let desk = $state<Desk | null>(null)
  let saveState = $state<SaveState>('saved')
  let failure = $state('')
  let auto: Autosave | undefined
  const panelId = $props.id()
  const READ_FAILED = 'This desk could not be read just now. Try again in a moment.'

  function start(deskId: string) {
    // Whatever the desk being left still has waiting is sent (and retried) before that copy stops; its late answers are
    // ignored below.
    auto?.retire()
    // Nothing of the desk being left carries over: its dialogs, menus, offers, failures and notices go with it.
    desk = null; failure = ''; saveState = 'saved'; typeAll = null; askAll = false; localTab = readTab(deskId)
    offered = {}; failures = {}; closing = null; choosing = null; menu = null; reopenNotice = ''; notice = ''; reopening = {}
    adding = null; addingOn = ''; moving = null; remoteSplit = null; agentStart = null; openStart = ''; addingRunning = null; combining = null
    continueIds.clear(); attempts.clear()
    const mine = createAutosave({
      load: () => getDesk(deskId),
      save: (d, expect, keepalive) => patchDesk(d.id, { expect, doc: d.doc }, { keepalive }),
      onState: s => { if (auto === mine) saveState = s },
      // A desk read after the first read failed is shown: the failure goes.
      onDesk: d => { if (auto === mine && d.schema <= 1) { const first = !desk; desk = d; if (failure) { failure = ''; if (first) openAt(d) } } },
      onRefused: m => { if (auto === mine) notice = m },
    })
    auto = mine
    mine.ready.then(() => {
      if (auto !== mine) return
      const loaded = mine.desk()
      // A desk written by a newer reet is neither shown nor overwritten.
      if (loaded.schema > 1) { mine.stop(); desk = null; failure = 'This desk was saved by a newer version of reet, so it is not shown here.'; return }
      desk = loaded
      openAt(loaded)
    }).catch(e => {
      if (auto !== mine) return
      if (e instanceof TerminalError && e.status === 401) { onsignedout(e); return }
      failure = e instanceof TerminalError && e.status === 404 ? 'That desk is not on this account any more.' : READ_FAILED
    })
  }
  $effect(() => {
    watching = new AbortController()
    start(id)
    // Nobody looks at the starts of a desk that is left, so they are read no more: the server then tells how they end.
    return () => { watching.abort(); leftStarts = agentStarts; agentStarts = [] }
  })
  /** `/desks/<id>#<pane>` opens the desk at that pane; `#<session>` at the pane holding that session (Home and the bell
   *  link a waiting shell so). A pane or shell no longer on the desk opens it as it is, and says so. */
  function openAt(loaded: Desk) {
    let want = ''
    try { want = decodeURIComponent(location.hash.slice(1)) } catch { /* a malformed fragment names no pane */ }
    if (!want) return
    history.replaceState(history.state, '', location.pathname + location.search)
    const t = loaded.doc.tabs.find(x => x.panes[want] || Object.values(x.panes).some(p => p.session === want))
    if (!t) { notice = 'That shell is no longer on this desk. It may have ended or moved; Sessions lists it if it is still running.'; return }
    const pid = t.panes[want] ? want : Object.values(t.panes).find(p => p.session === want)!.id
    showTab(t.id)
    if (t.active !== pid) change({ kind: 'active', tab: t.id, pane: pid })
    arrived = pid
  }
  // The pane a link opened at is marked for a moment, so the eye finds it among the others.
  let arrived = $state('')
  $effect(() => { if (!arrived) return; const timer = setTimeout(() => (arrived = ''), 1600); return () => clearTimeout(timer) })
  export function reload() { void auto?.refresh().catch(() => { /* the next save, or the next read of the desk list, tries again */ }) }
  // The Desks page reads the desk list every 15 seconds while it is in view: when it lists this desk at a newer version
  // than the one held (another browser changed it), the desk is read again. Queued edits are kept and merged on top.
  $effect(() => {
    const listed = desks.find(d => d.id === id)?.version, held = desk?.version
    if (listed !== undefined && held !== undefined && listed > held) untrack(() => reload())
  })

  onMount(() => {
    // A phone shows one pane at a time (the terminal workspace's own phone rule).
    const measure = () => { phone = isPhone(innerWidth, screenShortSide(screen, innerWidth, innerHeight)) }
    measure()
    addEventListener('resize', measure)
    const sized = () => side.measure()
    addEventListener('resize', sized)
    // Whatever is waiting is sent as the page goes away.
    const leave = () => { void auto?.flush(true) }
    addEventListener('pagehide', leave)
    const visible = () => { pageVisible = document.visibilityState !== 'hidden'; if (document.visibilityState === 'hidden') leave(); else reload() }
    document.addEventListener('visibilitychange', visible)
    pageVisible = document.visibilityState !== 'hidden'
    // The desk screen takes the window's height to the pixel, as the session workspace does.
    document.documentElement.toggleAttribute('data-desk-screen', true)
    // An on-screen keyboard that overlays the page leaves the window's height as it was, so the screen is fitted to
    // what is left above it and the terminals keep their last rows and their keys bar in view.
    // Android browsers that honour this shrink the page itself for the keyboard, so no blank band is left above it.
    const restoreViewport = resizeForKeyboard()
    let fitFrame = 0
    const fit = () => {
      cancelAnimationFrame(fitFrame)
      fitFrame = requestAnimationFrame(() => {
        const reading = browserViewport(), usable = pageViewport.read(reading), height = fittedHeight(usable, reading)
        const root = document.documentElement
        // The keyboard is up when the page is fitted above it (it overlays), or when the browser shrank the page itself.
        const keyboardUp = height !== null || (usable.shrink >= 0.15 && (reading.visual?.scale ?? 1) <= 1.05)
        // Typing in a pane on a touch screen: only the tab bar stays above it, so the terminal gets the room.
        const at = document.activeElement, inBar = !!section?.querySelector('.cbar')?.contains(at)
        typing = keyboardUp && matchMedia('(pointer: coarse)').matches && (inBar || !!section?.querySelector('.area')?.contains(at))
        barTyping = typing && inBar
        if (height === null) root.style.removeProperty('--desk-fit')
        else {
          root.style.setProperty('--desk-fit', `${height}px`)
          // The browser may have panned the page to bring the caret into view; the fitted page has nothing to pan.
          if (reading.visual && reading.visual.offsetTop > 0) scrollTo(0, 0)
        }
      })
    }
    fit()
    addEventListener('resize', fit)
    visualViewport?.addEventListener('resize', fit)
    visualViewport?.addEventListener('scroll', fit)
    document.addEventListener('focusin', fit)
    document.addEventListener('focusout', fit)
    return () => {
      cancelAnimationFrame(fitFrame)
      document.removeEventListener('focusin', fit)
      document.removeEventListener('focusout', fit)
      typing = false
      restoreViewport()
      removeEventListener('resize', fit)
      visualViewport?.removeEventListener('resize', fit)
      visualViewport?.removeEventListener('scroll', fit)
      document.documentElement.style.removeProperty('--desk-fit')
      removeEventListener('resize', measure)
      removeEventListener('resize', sized)
      document.documentElement.removeAttribute('data-desk-theatre')
      removeEventListener('pagehide', leave)
      document.removeEventListener('visibilitychange', visible)
      document.documentElement.removeAttribute('data-desk-screen')
      const last = auto
      auto = undefined
      last?.retire()
    }
  })

  function change(c: Change) {
    if (!auto || !desk) return
    auto.change(c)
    desk = auto.desk()
  }

  const tabs = $derived(desk?.doc.tabs ?? [])
  // The tab shown is this window's own choice (kept for the window in sessionStorage), so switching tabs saves nothing
  // and moves no other window. A window with no choice yet opens on the tab the desk was last worked in.
  let localTab = $state('')
  const tabKey = (deskId: string) => `reet-desk-tab:${deskId}`
  const readTab = (deskId: string) => { try { return sessionStorage.getItem(tabKey(deskId)) ?? '' } catch { return '' } }
  function showTab(tabId: string) {
    localTab = tabId
    try { if (desk) sessionStorage.setItem(tabKey(desk.id), tabId) } catch { /* only a convenience */ }
  }
  const activeTab = $derived(tabs.find(t => t.id === localTab) ?? tabs.find(t => t.id === desk?.doc.active) ?? tabs[0])
  // The tab a window opens on (and the one that takes the place of a tab closed elsewhere) becomes its own choice at
  // once, so work in another window's tab never moves this one.
  $effect(() => { const shown = activeTab?.id; if (desk && shown && shown !== untrack(() => localTab)) showTab(shown) })
  const activePaneId = $derived(activeTab ? (activeTab.panes[activeTab.active] ? activeTab.active : leaves(activeTab.root)[0] ?? '') : '')
  const activePane = $derived(activeTab && activePaneId ? activeTab.panes[activePaneId] : undefined)
  // A shell started here (New tab, a split) counts as listed until the next read of the sessions lists it.
  let fresh = $state<TerminalSession[]>([])
  // Reactive copy of the browser tab's visibility, so the seen effect subscribes to it (a page that loads hidden still
  // marks waiting shells once it is shown).
  let pageVisible = $state(false)
  const sessionById = $derived(new Map([...fresh, ...sessions].map(s => [s.id, s])))
  $effect(() => { const listed = new Set(sessions.map(s => s.id)); if (untrack(() => fresh).some(s => listed.has(s.id))) fresh = untrack(() => fresh).filter(s => !listed.has(s.id)) })
  const machineById = $derived(new Map(sessionMachines(machines, vms, [...sessionById.values()]).map(m => [m.agentId, m])))
  const live = (p: Pane) => { const s = p.session ? sessionById.get(p.session) : undefined; return !!s && !terminalClosed(s.state) }
  const panesOf = (t: Tab) => leaves(t.root).map(pid => t.panes[pid]).filter((p): p is Pane => !!p)
  const waiting = $derived(new Set(tabs.filter(t => panesOf(t).some(p => { const s = p.session ? sessionById.get(p.session) : undefined; return !!s && sessionStatus(s) === 'waiting' })).map(t => t.id)))
  const hosts = $derived(new Set(tabs.flatMap(t => Object.values(t.panes).map(p => p.host)).filter(Boolean)))
  const others = $derived(desks.filter(d => !d.template && d.id !== id))
  // Every desk the switcher's Move to its own tab can open, the one already in this window included so it can be shown off.
  const switchDesks = $derived(desks.filter(d => !d.template))
  // A template opened by its address is shown, but nothing on it starts a shell.
  const template = $derived(!!desk?.template)
  const saveWord = $derived(saveState === 'saving' ? 'Saving…' : saveState === 'unsaved' ? 'Not saved yet' : saveState === 'refused' ? 'Last change not saved' : 'Saved')
  const plural = (n: number, one: string) => `${n} ${one}${n === 1 ? '' : 's'}`

  // A waiting shell on the tab in view is marked seen, so its word stops saying "Waiting" and the tab's mark goes,
  // without waiting for the next poll. An approval, question or terminal dialog keeps it waiting. The page must be
  // visible: a background desk tab must not clear bells. A mark is sent once per session and bell (or once when the
  // session has no bell), so a refresh cannot make it post again.
  const markedSeen = new Set<string>()
  $effect(() => {
    const shown = activeTab
    if (!shown || template || !pageVisible) return
    const waiting = panesOf(shown).map(p => (p.session ? sessionById.get(p.session) : undefined)).filter((s): s is TerminalSession => !!s && clearedOnView(s))
    if (!waiting.length) return
    untrack(() => {
      const send = waiting.filter(s => { const key = `${s.id}:${s.bellAt ?? 0}`; if (markedSeen.has(key)) return false; markedSeen.add(key); return true })
      if (!send.length) return
      void Promise.all(send.map(s => markSessionSeen(s.id))).then(() => { signalAttentionChanged(); onrefresh() }, () => {
        // A mark that failed is tried again when the sessions are next read.
        for (const s of send) markedSeen.delete(`${s.id}:${s.bellAt ?? 0}`)
      })
    })
  })

  // Menus in the row: the switcher (the desk's name), Layout, + and ⋯.
  let menu = $state<{ kind: 'switch' | 'more' | 'layout' | 'add'; list?: 'ownTab'; x: number; y: number; opener: HTMLElement } | null>(null)
  function openMenu(kind: 'switch' | 'more' | 'layout', event: MouseEvent) {
    const opener = event.currentTarget as HTMLElement, box = opener.getBoundingClientRect()
    menu = { kind, opener, x: kind === 'switch' ? box.left : box.right - 220, y: box.bottom + 4 }
  }
  function pickAdd(kind: 'shell' | 'agent' | 'running') {
    const opener = menu?.opener
    closeMenu(false)
    if (!opener) return
    if (kind === 'shell') adding = opener
    else if (kind === 'agent') void openAgent(opener)
    else addingRunning = opener
  }
  /** The tab bar's +: New shell, Start an agent and Add a running session. */
  function openAdd(opener: HTMLElement) {
    if (template || tabs.length >= MAX_TABS) return
    const box = opener.getBoundingClientRect()
    menu = { kind: 'add', opener, x: box.left, y: box.bottom + 4 }
  }
  function closeMenu(focus: boolean) { const opener = menu?.opener; menu = null; if (focus) opener?.focus() }

  async function colourDesk(colour: ProjectColour) {
    closeMenu(true)
    const current = desk
    if (!current || current.colour === colour) return
    try {
      await patchDesk(current.id, { expect: current.version, colour })
    } catch (e) {
      if (e instanceof TerminalError && e.status === 401) { onsignedout(e); return }
      // A stale write is retried once on the newer copy.
      try { const fresh = await getDesk(current.id); await patchDesk(current.id, { expect: fresh.version, colour }) } catch { notice = 'That colour could not be saved. Try again.'; return }
    }
    reload()
  }

  // Tabs.
  function select(tabId: string) { if (tabId !== activeTab?.id && tabs.some(t => t.id === tabId)) showTab(tabId) }
  /** A tab chord picks its tab and leaves focus in that tab's active terminal, or its pane menu when it has none. */
  async function selectTabAndFocus(tabId: string) {
    select(tabId)
    await tick()
    const t = tabs.find(x => x.id === tabId)
    if (!t) return
    const pid = t.active && t.panes[t.active] ? t.active : leaves(t.root)[0] ?? ''
    if (pid) await focusPane(pid)
    else section?.querySelector<HTMLElement>(`[data-tab="${CSS.escape(tabId)}"] [role=tab]`)?.focus()
  }
  function duplicateTab(tabId: string) {
    const t = tabs.find(x => x.id === tabId)
    if (!t || tabs.length >= MAX_TABS) return
    // A copy holds the same machines, folders, names and colours; a session is in one pane only, so its panes start empty.
    const ids = new Map(Object.keys(t.panes).map(pid => [pid, newId()]))
    const copyNode = (n: Tab['root']): Tab['root'] => !n ? null : 'split' in n ? { split: n.split, ratio: n.ratio, a: copyNode(n.a)!, b: copyNode(n.b)! } : { pane: ids.get(n.pane)! }
    const panes: Record<string, Pane> = {}
    for (const [pid, p] of Object.entries(t.panes)) panes[ids.get(pid)!] = { ...p, id: ids.get(pid)!, session: '' }
    const name = [...`${t.name} copy`].slice(0, 80).join('')
    const copy: Tab = { id: newId(), name, colour: t.colour, root: copyNode(t.root), zoomed: '', active: ids.get(t.active) ?? '', panes }
    change({ kind: 'addTab', tab: copy, index: tabs.indexOf(t) + 1 })
  }

  // Closing: a pane or tab with a running shell asks first; one with nothing running closes at once.
  let closing = $state<{ tab: string; pane?: string; name: string; host: string; live: Pane[]; ended: Pane[] } | null>(null)
  let notice = $state('')
  /** Panes whose shell has already ended or been lost. */
  const ended = (p: Pane) => { const s = p.session ? sessionById.get(p.session) : undefined; return !!s && terminalClosed(s.state) }
  /** A pane that leaves the desk with its shell already ended: its machine forgets the pane's own command history. The
   *  controller takes a shell that stopped by itself out of Sessions when the desk is saved without it. Nothing is said if
   *  this fails (the file is the person's own, on their machine). */
  function forget(panes: Pane[]) {
    for (const p of panes) void endTerminal(p.session, crypto.randomUUID(), false, '', true).catch(() => { /* see above */ })
  }
  function askClose(tabId: string, paneId?: string) {
    const t = tabs.find(x => x.id === tabId)
    if (!t) return
    const covered = paneId ? [t.panes[paneId]].filter(Boolean) : panesOf(t)
    const running = covered.filter(live), done = covered.filter(ended)
    const name = paneId ? (t.panes[paneId]?.name || t.name) : t.name
    if (running.length === 0) { removeFromDoc(tabId, paneId); forget(done); return }
    closing = { tab: tabId, pane: paneId, name: name || 'Untitled', host: machineById.get(running[0].host)?.host ?? 'its machine', live: running, ended: done }
  }
  function removeFromDoc(tabId: string, paneId?: string) {
    const t = tabs.find(x => x.id === tabId)
    if (!t) return
    // The last pane of a tab takes the tab with it.
    if (!paneId || Object.keys(t.panes).length <= 1) {
      // This window was showing it: the tab that takes its place is shown.
      if (activeTab?.id === tabId) { const rest = tabs.filter(x => x.id !== tabId), next = rest[Math.min(tabs.indexOf(t), rest.length - 1)]; if (next) showTab(next.id) }
      change({ kind: 'closeTab', tab: tabId })
    }
    else change({ kind: 'closePane', tab: tabId, pane: paneId })
  }
  async function endAndClose() {
    const c = closing
    closing = null
    if (!c) return
    removeFromDoc(c.tab, c.pane)
    forget(c.ended)
    // The pane is gone for good, so its machine also forgets the pane's own command history (Take off this desk does not).
    // Whether the session leaves Sessions is the person's own setting, as in the Sessions End dialog.
    const results = await Promise.allSettled(c.live.map(p => endTerminal(p.session, crypto.randomUUID(), removeOnClose, '', true)))
    const failed = results.filter(r => r.status === 'rejected')
    if (failed.length) notice = failed.length === 1 ? 'Its shell could not be ended. It is still in Sessions.' : `${failed.length} shells could not be ended. They are still in Sessions.`
    onrefresh()
  }
  function takeOff() {
    const c = closing
    closing = null
    if (!c) return
    removeFromDoc(c.tab, c.pane)
    // Only the running shells stay as they are; a pane of the tab whose shell had ended is gone for good.
    forget(c.ended)
  }

  // Panes.
  function renamePane(t: Tab, p: Pane, name: string) {
    change({ kind: 'renamePane', tab: t.id, pane: p.id, name })
    // Sessions and the desk agree on the name: a pane with a session renames it too; one with none keeps it on the desk.
    const s = p.session ? sessionById.get(p.session) : undefined
    if (!s || !validTerminalTitle(name)) return
    const mine = auto
    renameTerminal(s.id, name).then(onrefresh, e => {
      if (e instanceof TerminalError && e.status === 401) { onsignedout(e); return }
      notice = 'The pane was renamed, but its session could not be. Try again.'
      // The two stay in step: the pane goes back to the session's name, unless it has been renamed again since.
      const now = paneById(p.id)
      if (auto === mine && now && now.pane.name === name && now.pane.session === s.id) change({ kind: 'renamePane', tab: now.tab.id, pane: p.id, name: s.title })
    })
  }

  // New tab: a plain shell, then the tab that holds it.
  let adding = $state<HTMLElement | null>(null)
  // The machine the side panel asked for; '' starts from the focused pane's.
  let addingOn = $state('')
  const startAgent = $derived(activePane?.host ?? '')
  // The folder the focused pane's shell is in now, else the pane's own, else the folder its shell started in.
  const startDir = $derived.by(() => { const s = activePane?.session ? sessionById.get(activePane.session) : undefined; return s?.liveDir || activePane?.dir || s?.dir || '' })
  // One request id and pane id per start (New tab on a machine and folder, a split of one pane one way), kept until the
  // shell has started: a create that timed out and is pressed again asks about the same start, so it can never start a
  // second shell. A definite refusal (a 4xx) forgets it, so the next press is a new start.
  const attempts = new Map<string, { request: string; pane: string }>()
  function attempt(key: string) {
    // One attempt of each kind: a New tab elsewhere, or a split of another pane or tab, is a new start. Each machine in the
    // side panel is a kind of its own.
    const kind = key.split('\n')[0]
    for (const k of [...attempts.keys()]) if (k !== key && k.split('\n')[0] === kind) attempts.delete(k)
    let a = attempts.get(key)
    if (!a) { a = { request: crypto.randomUUID(), pane: newId() }; attempts.set(key, a) }
    return a
  }
  const refused = (e: unknown) => e instanceof TerminalError && e.status >= 400 && e.status < 500
  /** The sentence for a new shell that could not start: a pane card's own words for a session limit and a machine that
   *  is not reporting, else the server's. */
  function startProblem(e: unknown, host: string): string {
    const where = machineById.get(host)?.host || 'That machine'
    if (e instanceof TerminalError && atLimit(e)) return limitSentence(limitKind(host), host)
    if (e instanceof TerminalError && e.status === 503) return `${where} is not reporting. Try again once it is back.`
    if (!(e instanceof TerminalError) || e.status >= 500) return 'No answer came back. Try again with the same details; reet will not start a second shell.'
    return e instanceof Error && e.message ? e.message : 'A new shell could not be started just now. Try again.'
  }
  function limitSentence(kind: PaneFailure, host: string): string {
    return PANE_CARDS.limit.heading({ host: machineById.get(host)?.host ?? '', dir: '', agent: '', perMachine: SESSIONS_PER_MACHINE, perAccount: SESSIONS_PER_ACCOUNT, accountLimit: kind === 'accountLimit', canContinue: false })
  }
  // The projects the New shell dialog offers a reet microVM for, read as it opens.
  let addingProjects = $state<FolderProject[] | undefined>()
  $effect(() => { if (adding || remoteSplit) untrack(() => { addingProjects = undefined; void folderProjects().then(list => { addingProjects = list ?? [] }) }) })
  // A reet microVM made for a new shell, by what it was made for, until a shell starts in it: trying again uses it, and
  // never makes a second.
  const vmsMade = new Map<string, TerminalVM>()
  async function shellVM(agentId: string, want: { project?: FolderProject; from: RunsSource }): Promise<TerminalVM> {
    const key = `${agentId}\n${want.project?.id ?? ''}\n${want.from}`
    const held = vmsMade.get(key)
    if (held) return held
    const ready = await vmForTerminal({ agentId, host: machineById.get(agentId)?.host ?? 'the machine' }, want.project, want.from, addingProjects ?? [], AbortSignal.timeout(300000))
    if ('signedout' in ready) { onsignedout(ready.signedout); throw new Error('You were signed out. Sign in again, then try again.') }
    if ('sentence' in ready) throw new Error(ready.sentence || 'The new microVM took too long. A microVM may still have been made; reet removes an unused one after about half an hour.')
    vmsMade.set(key, ready)
    onrefresh()
    return ready
  }
  // Once a shell starts in it, or it is gone (the sweep removed it), a held microVM is not used again.
  const dropVM = (host: string) => { for (const [k, v] of vmsMade) if (v.agentId === host) vmsMade.delete(k) }
  // `at`: the pane and tab Split on another machine was opened for. Gives the new pane's id once it is on the desk.
  async function createShell(agentId: string, dir: string, place: 'tab' | Split, vm?: { project?: FolderProject; from: RunsSource }, at?: { pane: string; tab: string }, kind?: string) {
    // The limits are read before a microVM is made, not after: a refused start would leave one unused.
    const limit = vm ? limited(agentId) : undefined
    if (limit) throw new Error(limitSentence(limit, agentId))
    const made = vm ? await shellVM(agentId, vm) : undefined
    const host = made?.agentId ?? agentId, where = made?.launch.dir ?? dir, projectId = made?.launch.projectId
    const pane = await (place === 'tab' ? createTab(host, where, projectId, kind) : splitPane(place, at?.pane ?? activePaneId, { host, dir: where, projectId, tab: at?.tab, kind }))
    dropVM(host)
    return pane
  }
  async function createTab(agentId: string, dir: string, projectId?: string, kind = 'tab'): Promise<string | void> {
    // The tab goes to the desk the dialog was opened on, even if another desk is shown by the time the shell starts.
    const mine = auto
    const name = cleanName(dir.split('/').filter(Boolean).pop() || machineById.get(agentId)?.host || 'Shell')
    // The session limits are the browser's to check, before anything is sent.
    const limit = limited(agentId)
    if (limit) throw new Error(limitSentence(limit, agentId))
    // The pane's id comes first, so the shell has the pane's own command history from its first command.
    const key = `${kind}\n${agentId}\n${dir}`, { request, pane: pid } = attempt(key)
    let created: TerminalSession
    try {
      created = await createTerminal(agentId, request, name, 100, 30, AbortSignal.timeout(projectId ? 60000 : 15000), { ...(dir ? { dir } : {}), ...(projectId ? { projectId } : {}), deskPane: pid })
    } catch (e) {
      if (refused(e)) attempts.delete(key)
      if (vmGone(e)) dropVM(agentId)
      if (e instanceof TerminalError && e.status === 401) { onsignedout(e); throw e }
      throw new Error(startProblem(e, agentId), { cause: e })
    }
    attempts.delete(key)
    const pane: Pane = { id: pid, name, colour: '', host: agentId, session: created.id, kind: 'shell', dir: created.dir || dir, dirAt: Date.now(), start: '' }
    const tab: Tab = { id: newId(), name, colour: '', root: { pane: pid }, zoomed: '', active: pid, panes: { [pid]: pane } }
    fresh = [...fresh, created]
    onrefresh()
    if (!mine || auto !== mine) { notice = `The shell “${name}” started, but its desk is no longer open. It is in Sessions.`; return }
    change({ kind: 'addTab', tab })
    // The desk may have filled from another window while the shell started.
    if (!desk?.doc.tabs.some(x => x.id === tab.id)) { notice = `The shell “${name}” started, but there was no room for a tab. It is in Sessions.`; return }
    // Shown in this window, and saved with the tab as the one the desk was last worked in.
    showTab(tab.id)
    change({ kind: 'active', tab: tab.id })
    return pid
  }
  async function closeNewTab() {
    // A New tab that is closed or cancelled is over: the next one is a new start.
    for (const k of [...attempts.keys()]) if (k.startsWith('tab\n')) attempts.delete(k)
    const opener = adding; adding = null; addingOn = ''; await tick(); opener?.focus()
  }

  // Start an agent… (the existing dialog, on the focused pane's machine, and its project when the pane is in one): the
  // session it starts is put in a new tab. An agent pane has no pane history, so no pane id is sent with it.
  let agentStart = $state.raw<{ projects: FolderProject[]; projectId: string; host: string; again?: StartAgain } | null>(null)
  // What the form was opened from, which has the keyboard back once the form and the steps are gone.
  let startOpener = $state.raw<HTMLElement>()
  async function openAgent(opener: HTMLElement, on = '') {
    const projects = await folderProjects() ?? []
    if (!desk || template || agentStart || stepsOf) return // one that was opened while the projects were read stays
    const host = on || startAgent, dir = on ? '' : startDir
    startOpener = opener
    agentStart = { host, projects, projectId: projects.find(p => p.host === host && !!dir && p.dir === dir)?.id ?? '' }
    startProjects = projects
  }
  // Back from Factory opens the form as it was left.
  $effect(() => {
    const form = desk && ready && !template ? takeForm() : undefined
    if (form) void folderProjects().then(list => {
      if (!desk || agentStart || stepsOf) return
      startProjects = list ?? []
      agentStart = { host: '', projects: startProjects, projectId: '', again: form.again }
    })
  })
  // The server starts it, so its session comes later than the press. Its steps have the form's place until then, and once they
  // are left a line says how it stands, with the way to it. `seen` is when it was last read, and `lost` why the read after that
  // failed. `said` is why one that has ended has no tab, `href` its session, and `restarted` that a restart of reet ended it. `unsent`
  // is text that its chat has yet to be given, `unkept` when this browser holds no draft of it.
  type DeskStart = { start: SessionStart; seen: number; busy?: boolean; problem?: string; lost?: string; said?: string; href?: string; restarted?: boolean; unsent?: string; unkept?: boolean }
  let watching: AbortController
  const startReads = new Map<string, AbortController>()
  let agentStarts = $state.raw<DeskStart[]>([]), startProjects = $state.raw<FolderProject[]>([])
  // Those of the desk before this one, as they stood when it was left.
  let leftStarts = $state.raw<DeskStart[]>([])
  // The one whose steps are open. The others have a line, but for one that its person stopped and that leaves nothing behind.
  let openStart = $state('')
  const stepsOf = $derived(agentStarts.find(item => item.start.requestId === openStart))
  const stoppedStart = (start: SessionStart) => start.state === 'stopping' || start.state === 'stopped'
  const startLines = $derived([...leftStarts, ...agentStarts].filter(({ start, unsent }) => start.requestId !== openStart && (!!unsent || !stoppedStart(start))))
  function startStands({ start, said }: DeskStart) {
    const name = `“${start.title}”`
    if (said) return said
    if (start.state === 'paused') return `${name} needs an answer before it goes on.`
    if (start.state === 'failed') return `${name}: ${startHeading(start)}. ${start.sentence ?? ''} It is in Sessions.`
    if (stoppedStart(start)) return start.state === 'stopped' ? `${name} was stopped.` : `${name} is being stopped.`
    return start.state === 'started' ? `${name} has started. It is in Sessions.` : `${name} is still starting. It will be in Sessions.`
  }
  /** Whether a start was let go of while it was under way, with no session known. One that has a session is never set up again. */
  const cutOff = ({ start, said }: DeskStart) => !!said && start.endedAt === undefined && !start.session
  /** Whether the line of a start has Change the setup. Nobody here reads when a stop on the desk before has ended, so there the press does. */
  const changesSetup = (item: DeskStart) => cutOff(item) || item.start.state === 'stopped' || (item.start.state === 'stopping' && !item.said && leftStarts.includes(item))
  /** What becomes of the text that a start was left with, by what can be done from its card or its line. */
  function unsentStands(item: DeskStart) {
    const { start, said, unkept } = item
    const again = 'Not sent. It goes along when you start again.', opened = 'Not sent yet. Open it to send it.', over = 'This was not sent. Copy it if you still need it.'
    if (unkept) return 'This was not sent, and this browser cannot keep it. Copy it before you leave.'
    if (said) return changesSetup(item) ? again : item.href ? opened : over
    if (stoppedStart(start)) return again
    if (start.state === 'failed') {
      const can = startActions(start, sessionRuns(start, sessions))
      // Only the card has the buttons for that. A line leads to the page that has them.
      if (can.includes('retry') || can.includes('change')) return item === stepsOf ? again : opened
      return can.includes('open') ? opened : over
    }
    // Nobody here reads one of the desk before, so its chat is given the text where it is opened.
    return leftStarts.includes(item) ? opened : 'Not sent yet. It goes into the chat’s box once the chat has started.'
  }
  const startOf = (id: string) => [...agentStarts, ...leftStarts].find(item => item.start.requestId === id)
  /** Changes what is known of a start, wherever it is by now. */
  function putStart(id: string, change: Partial<DeskStart>) {
    const next = (all: DeskStart[]) => all.map(item => item.start.requestId === id ? { ...item, ...change } : item)
    agentStarts = next(agentStarts); leftStarts = next(leftStarts)
  }
  const holdStart = (view: SessionStart) => putStart(view.requestId, { start: newerView(startOf(view.requestId)?.start, view), seen: Date.now(), lost: '' })
  function dropStart(id: string) {
    startReads.get(id)?.abort()
    const next = (all: DeskStart[]) => all.filter(item => item.start.requestId !== id)
    agentStarts = next(agentStarts); leftStarts = next(leftStarts)
  }
  async function closeSteps() { openStart = ''; await tick(); startOpener?.focus() }
  function agentStarting(begun: SessionStart, unsent: string) {
    const id = begun.requestId, old = agentStart?.again?.old
    if (old) dropStart(old)
    agentStarts = [...agentStarts, { start: begun, seen: Date.now(), unsent, unkept: !!unsent && restoreDraft(id)?.chat !== unsent }]
    openStart = id
    watchAgent(id)
  }
  function watchAgent(id: string) {
    startReads.get(id)?.abort()
    const mine = new AbortController(), signal = AbortSignal.any([watching.signal, mine.signal])
    startReads.set(id, mine)
    followStart(id, {
      signal,
      onview: view => { holdStart(view); if (view.state === 'started') void agentThere(view, signal) },
      onnext: view => nextTry(id, view),
      ongone: () => {
        const { start, seen } = startOf(id)!
        endStart(id, { said: `reet no longer holds the start of “${start.title}”. If its session began, it is in Sessions.`, restarted: letGo(start, Date.now() - seen).code === 'start_restarted',
          href: start.endedAt === undefined && start.session ? sessionHref(start.session) : undefined })
      },
      onlost: lost => putStart(id, { lost }),
    })
  }
  /** Goes on with another try of the start `id` in its place. */
  function nextTry(id: string, view: SessionStart) {
    const item = startOf(id), next = view.requestId, writing = writtenTo(id)
    if (writing.text) writing.moveTo(next) // told twice of one try, it has moved already
    if (!item) return
    startReads.get(id)?.abort()
    putStart(id, { start: { ...wholeOf(item.start), ...view }, seen: Date.now(), busy: false, problem: '', lost: '' })
    if (openStart === id) openStart = next
    if (agentStarts.some(item => item.start.requestId === next)) watchAgent(next)
  }
  function writtenTo(id: string) {
    const writing = new Writing(id), item = startOf(id)
    if (item?.unkept) writing.text = item.unsent!
    return writing
  }
  /** Gives the chat of a start the text that it was left with, as far as this browser can. */
  function passText(item: DeskStart) {
    if (!item.unsent) return
    const writing = writtenTo(item.start.requestId), { text } = writing, chat = item.start.session!.id
    toDraft(chat, writing)
    const kept = !text || !!restoreDraft(chat)?.chat?.endsWith(text)
    putStart(item.start.requestId, kept ? { unsent: '', unkept: false } : { unsent: text, unkept: true })
  }
  /** One that nothing more is read of: it says why it has no tab, or goes when there is nothing to say. */
  function endStart(id: string, end: Partial<DeskStart>) {
    if (end.said) putStart(id, { ...end, busy: false })
    else dropStart(id)
    if (openStart === id) void closeSteps()
  }
  /** Puts the session of a start on the desk it was pressed on, if its steps are still open. */
  async function agentThere(start: SessionStart, signal: AbortSignal) {
    const id = start.requestId, its = start.session!
    let said = ''
    passText(startOf(id)!)
    if (openStart === id) {
      const created = await terminalInventory(AbortSignal.any([signal, AbortSignal.timeout(15000)]), its.id).then(now => now.sessions.find(item => item.id === its.id), () => undefined)
      if (signal.aborted) return
      if (openStart === id) said = created ? agentStarted(created) : `“${start.title}” started, but it could not be read just now. It is in Sessions.`
    }
    if (!said && startOf(id)?.unkept) said = startStands({ start, seen: 0 })
    onrefresh()
    endStart(id, { said, href: sessionHref(its) })
  }
  /** Answers why the session has no tab, or ''. */
  function agentStarted(created: TerminalSession): string {
    fresh = [...fresh.filter(x => x.id !== created.id), created]
    const pane = paneFor(created), t = tabFor(pane)
    // A chat is not a terminal, so a pane cannot show it.
    if (created.structured) return `“${pane.name}” started as a chat, which a desk pane can't show. It is in Sessions.`
    change({ kind: 'addTab', tab: t })
    if (!desk?.doc.tabs.some(x => x.id === t.id)) return `“${pane.name}” started, but there was no room for a tab. It is in Sessions.`
    // Shown in this window, and saved with the tab as the one the desk was last worked in.
    showTab(t.id)
    change({ kind: 'active', tab: t.id })
    return ''
  }
  /** Opens the form for another start in the place of `id`, from its steps or from its line. */
  async function changeSetup(id: string, other?: Partial<StartForm>) {
    const { signal } = watching, from = openStart
    if (agentStart || startOf(id)?.busy) return
    putStart(id, { busy: true, problem: '' })
    let projects: FolderProject[] = []
    try {
      const again = await setupOf(id, { other, view: () => signal.aborted || openStart !== from ? undefined : startOf(id)?.start, hold: holdStart, onprojects: all => { projects = all }, writing: writtenTo(id) })
      if (again && !agentStart) { agentStart = { host: '', projects, projectId: '', again }; startProjects = projects }
    } catch (e) { putStart(id, { problem: startRefusal(e) }) }
    putStart(id, { busy: false })
  }
  async function actOnAgent(action: StartAction) {
    const item = stepsOf!, { start } = item, id = start.requestId, other = setupFor(action, start)
    if (action === 'change' || other) { void changeSetup(id, other); return }
    if (action === 'sessions') { location.assign(startHref(start)); return }
    if (action === 'open') { passText(item); location.assign(sessionHref(start.session!)); return }
    putStart(id, { busy: true, problem: '' })
    try {
      const view = await pressStart(id, action, start)
      if (action === 'dismiss') { writtenTo(id).text = ''; endStart(id, {}); return }
      if (action === 'retry' || action === 'copy') { nextTry(id, view!); return }
      if (view) holdStart(view)
    } catch (e) { putStart(id, { problem: pressRefusal(e) }) }
    putStart(id, { busy: false })
    if (agentStarts.some(item => item.start.requestId === id && !item.said)) watchAgent(id)
  }

  // Add a running session…: written straight to the saved desk (not through autosave, so a session the controller says
  // is on another desk is refused there, not retried), then read back.
  let addingRunning = $state<HTMLElement | null>(null)
  const onThisDesk = $derived(new Set(tabs.flatMap(t => Object.values(t.panes).map(p => p.session)).filter(Boolean)))
  const runningElsewhere = $derived([...sessionById.values()].filter(s => isRunning(s) && !s.structured && !onThisDesk.has(s.id)).sort((a, b) => b.updatedAt - a.updatedAt))
  async function addRunning(s: TerminalSession, from?: { id: string; name: string }) {
    const mine = auto, current = desk
    if (!mine || !current || template) return
    await mine.flush()
    if (auto !== mine) throw new Error('This desk is no longer open.')
    await putOnDesk(s, { id: current.id, name: current.name }, '', from)
    await mine.refresh().catch(() => { /* the next read of the desk list brings it in */ })
    const added = auto === mine ? desk?.doc.tabs.find(t => Object.values(t.panes).some(p => p.session === s.id)) : undefined
    if (added) showTab(added.id)
    onrefresh()
  }

  // The account's folder projects, read afresh each time they are needed (Continue, Start an agent); null when the read
  // failed, so a caller that needs them can say so rather than carry on without.
  async function folderProjects(): Promise<FolderProject[] | null> {
    try { return await listFolderProjects(AbortSignal.timeout(10_000)) } catch (e) {
      if (e instanceof TerminalError && e.status === 401) onsignedout(e)
      return null
    }
  }

  // The split area. A phone shows one pane at a time and offers no splits, presets or zoom; the saved tree is untouched.
  let phone = $state(false)
  let split = $state<SplitArea>()
  let section = $state<HTMLElement>()
  const ids = $derived(activeTab ? leaves(activeTab.root) : [])
  const zoomed = $derived(activeTab && !phone && ids.includes(activeTab.zoomed) && ids.length > 1 ? activeTab.zoomed : '')
  const paneName = (p: Pane | undefined) => p?.name || (p?.session ? sessionById.get(p.session)?.title : '') || 'Shell'
  // Each mounted terminal's toolbar actions, so the one toolbar acts on the focused pane.
  let actionsFor = $state<Record<string, TerminalActions | undefined>>({})
  function noteActions(paneId: string, a: TerminalActions | undefined) { if (actionsFor[paneId] !== a) actionsFor[paneId] = a }

  function setActive(paneId: string) {
    // Also when the pane is already its tab's focused one but the desk was last worked in another tab: working here
    // records this tab, so a new window opens on it.
    if (activeTab && activeTab.panes[paneId] && (paneId !== activePaneId || desk?.doc.active !== activeTab.id)) change({ kind: 'active', tab: activeTab.id, pane: paneId })
  }
  /** Focus moves to a pane: it becomes the tab's active pane and its terminal (or, with none, its menu) takes the keyboard. */
  async function focusPane(paneId: string) {
    setActive(paneId)
    await tick()
    const a = actionsFor[paneId]
    if (a) a.focus()
    else section?.querySelector<HTMLElement>(`[data-pane="${CSS.escape(paneId)}"] .more`)?.focus()
  }

  // Keep the source pane specific to the dialog even if the desk changes elsewhere while it is open.
  let remoteSplit = $state<{ tab: string; pane: string; host: string; opener: HTMLElement; choices: Split[] } | null>(null)
  const remoteMachines = $derived(machines.filter(m => m.agentId !== (remoteSplit?.host ?? activePane?.host) && m.capabilities?.terminalEnabled !== false))
  const recentFolders = $derived.by(() => {
    const last = new Map<string, Pane>()
    for (const tab of tabs) for (const p of Object.values(tab.panes)) {
      if (p.dir && (!last.has(p.host) || p.dirAt > last.get(p.host)!.dirAt)) last.set(p.host, p)
    }
    return new Map([...last].map(([host, p]) => [host, p.dir]))
  })
  function chooseRemoteSplit(opener: HTMLElement) {
    if (!activeTab || !activePane) return
    if (ids.length >= MAX_PANES) { notice = 'A tab holds at most nine panes.'; return }
    const choices = (['right', 'down'] as const).filter(dir => !split || split.roomFor(activePaneId, dir))
    if (!choices.length) { notice = "There isn't room to split this pane."; return }
    remoteSplit = { tab: activeTab.id, pane: activePaneId, host: activePane.host, opener, choices }
  }
  async function closeRemoteSplit() {
    const opener = remoteSplit?.opener
    remoteSplit = null
    await tick()
    if (opener?.isConnected && (document.activeElement === document.body || document.activeElement === null)) opener.focus()
  }

  // Same-host split stays one click. A split from a dialog reports failures there, so retry keeps the same request id.
  let splitting = false
  async function splitPane(dir: Split, paneId = activePaneId, on?: { host: string; dir: string; tab?: string; projectId?: string; kind?: string }): Promise<string | void> {
    const t = activeTab, p = t?.panes[paneId]
    const refuse = (message: string, cause?: unknown) => { if (on) throw new Error(message, { cause }); notice = message }
    if (!t || !p || (on?.tab && t.id !== on.tab) || phone || template) return refuse('This pane can no longer be split. Close this dialog and try again.')
    if (splitting) return refuse('Another split is still opening. Try again in a moment.')
    const host = on?.host ?? p.host
    if (ids.length >= MAX_PANES) return refuse('A tab holds at most nine panes.')
    if (split && !split.roomFor(p.id, dir)) return refuse(on ? "There isn't room to split this pane in that direction." : "There isn't room to split this pane.")
    const limit = limited(host)
    if (limit) return refuse(limitSentence(limit, host))
    splitting = true
    const mine = auto
    const key = `${on?.kind ?? 'split'}\n${t.id}\n${p.id}\n${dir}\n${on ? `${on.host}\n${on.dir}` : ''}`
    try {
      const s = p.session ? sessionById.get(p.session) : undefined
      const where = on ? on.dir : s?.liveDir || p.dir
      const name = cleanName(where.split('/').filter(Boolean).pop() || machineById.get(host)?.host || 'Shell')
      // Pane ids are unique across the whole desk; the id comes first so the shell starts with the pane's own history.
      const { request, pane: pid } = attempt(key)
      const created = await createTerminal(host, request, name, 100, 30, AbortSignal.timeout(on?.projectId ? 60000 : 15000), { ...(where ? { dir: where } : {}), ...(on?.projectId ? { projectId: on.projectId } : {}), deskPane: pid })
      attempts.delete(key)
      fresh = [...fresh, created]
      onrefresh()
      if (!mine || auto !== mine) { notice = `The shell “${name}” started, but its desk is no longer open. It is in Sessions.`; return }
      const pane: Pane = { id: pid, name, colour: '', host, session: created.id, kind: 'shell', dir: created.dir || where, dirAt: Date.now(), start: '' }
      if (t.zoomed) change({ kind: 'zoom', tab: t.id, pane: '' })
      change({ kind: 'addPane', tab: t.id, at: p.id, dir, pane })
      // The pane it was beside may have closed, or the tab filled from another window, while the shell started.
      if (!desk?.doc.tabs.find(x => x.id === t.id)?.panes[pane.id]) { notice = `The shell “${name}” started, but there was no longer room for it on this tab. It is in Sessions.`; return }
      change({ kind: 'active', tab: t.id, pane: pane.id })
      return pane.id
    } catch (e) {
      if (refused(e)) attempts.delete(key)
      if (vmGone(e)) dropVM(host)
      if (e instanceof TerminalError && e.status === 401) { onsignedout(e); return }
      refuse(startProblem(e, host), e)
    } finally { splitting = false }
  }
  function zoom(paneId = activePaneId) {
    if (!activeTab || phone || ids.length < 2) return
    // Read before the change: `zoomed` follows the desk.
    const was = zoomed
    change({ kind: 'zoom', tab: activeTab.id, pane: was === paneId ? '' : paneId })
    if (was !== paneId) setActive(paneId)
  }
  function moveToTab(from: Tab, paneId: string, toId: string) {
    if (!from.panes[paneId] || !tabs.some(t => t.id === toId)) return
    // One change: the pane reaches the other tab and leaves this one together, or neither (here, or when the change is
    // merged onto a newer copy of the desk). The last pane of a tab takes the tab with it.
    change({ kind: 'movePaneToTab', from: from.id, to: toId, pane: paneId })
    if (desk?.doc.tabs.some(x => x.id === toId && x.panes[paneId])) showTab(toId)
    if (!desk?.doc.tabs.find(t => t.id === toId)?.panes[paneId]) notice = 'That pane could not be moved there.'
  }
  function moveToNewTab(from: Tab, paneId: string) {
    if (!from.panes[paneId] || tabs.length >= MAX_TABS) return
    const id = newId()
    change({ kind: 'movePaneToNewTab', from: from.id, pane: paneId, tab: id })
    if (desk?.doc.tabs.some(x => x.id === id && x.panes[paneId])) showTab(id)
    if (!desk?.doc.tabs.find(t => t.id === id)?.panes[paneId]) notice = 'That pane could not be moved to a new tab.'
  }

  // Reopen: a fresh shell in a pane whose shell ended or was lost, through the desk's reopen route, which binds the new
  // session into the pane and answers with the desk. Pending edits are saved first so the version sent is current; the
  // desk is then read again so autosave holds the newer copy. The session limits are the browser's to check, before
  // anything is sent.
  let reopening = $state<Record<string, boolean>>({})
  /** Why a pane's last try was refused, and the session the pane had then: a pane whose session changes since (another
   *  window reopened it, or this one did) drops it, so a stale reason never outlives the fix. */
  type Failure = { kind?: PaneFailure; message?: string; home?: boolean; resume?: boolean; session: string }
  let failures = $state<Record<string, Failure>>({})
  let reopenNotice = $state('')
  const paneById = (pid: string) => { for (const t of tabs) if (t.panes[pid]) return { tab: t, pane: t.panes[pid] }; return undefined }
  // Every running session, a shell started here and not yet listed included (each counted once: `fresh` and the list
  // are merged by id).
  const runningOn = (host?: string) => [...sessionById.values()].filter(s => isRunning(s) && (!host || s.agentId === host)).length
  const REASONS: Record<PaneFailure, string> = { folderGone: 'folder gone', folderUnavailable: 'folder unavailable', machineLimit: 'at the limit', accountLimit: 'at the limit', offline: 'machine offline', machineGone: 'machine removed', projectsUnread: 'projects unread' }
  const CODES: Record<string, PaneFailure> = { folder_gone: 'folderGone', folder_unavailable: 'folderUnavailable', machine_gone: 'machineGone', machine_offline: 'offline' }
  function setFailure(pid: string, f: Omit<Failure, 'session'> | undefined) {
    const next = { ...failures }
    if (f) next[pid] = { ...f, session: paneById(pid)?.pane.session ?? '' }; else delete next[pid]
    failures = next
  }
  $effect(() => {
    // The tabs are read here, not only inside the filter: with no failure stored the filter reads nothing, and the effect
    // would never run again.
    const current = tabs
    const now = untrack(() => failures)
    const paneIn = (pid: string) => { for (const t of current) if (t.panes[pid]) return t.panes[pid]; return undefined }
    const keep = Object.entries(now).filter(([pid, f]) => { const p = paneIn(pid); return !!p && p.session === f.session })
    if (keep.length !== Object.keys(now).length) failures = Object.fromEntries(keep)
  })
  function setBusy(pid: string, on: boolean) {
    const next = { ...reopening }
    if (on) next[pid] = true; else delete next[pid]
    reopening = next
  }
  /** A refusal at a session limit. The server says the same words for the machine's limit and the account's, so the
   *  sessions this page knows of say which: a full machine, else a full account, else whichever is nearer its limit
   *  (sessions started in another window may not be listed here yet). */
  const atLimit = (e: TerminalError) => e.status === 409 && e.message === 'terminal session limit reached'
  function limitKind(host: string): PaneFailure {
    const onMachine = runningOn(host), all = runningOn()
    if (onMachine >= SESSIONS_PER_MACHINE) return 'machineLimit'
    if (all >= SESSIONS_PER_ACCOUNT) return 'accountLimit'
    return all / SESSIONS_PER_ACCOUNT > onMachine / SESSIONS_PER_MACHINE ? 'accountLimit' : 'machineLimit'
  }
  /** The limits, checked before anything is sent: the reason a new shell may not start, or undefined. */
  function limited(host: string): PaneFailure | undefined {
    if (runningOn() >= SESSIONS_PER_ACCOUNT) return 'accountLimit'
    if (runningOn(host) >= SESSIONS_PER_MACHINE) return 'machineLimit'
    return undefined
  }
  // The start-up command is offered only in a pane this page reopened or started, for that new session: never on load.
  let offered = $state<Record<string, string>>({})
  function offerDone(pid: string) { const next = { ...offered }; delete next[pid]; offered = next }
  /** Reads the desk again until it holds the session the route bound into the pane. Until then the pane stays busy, so
   *  a second press cannot send a second reopen. It gives up after about half a minute; the desk list, read every 15
   *  seconds, then brings the newer desk in. */
  async function adopt(mine: Autosave, pid: string, session: string) {
    for (let wait = 500, tries = 0; tries < 7; wait = Math.min(wait * 2, 8000), tries++) {
      if (auto !== mine) return
      try { await mine.refresh() } catch { /* tried again below */ }
      const p = paneById(pid)?.pane
      if (!p || p.session === session || auto !== mine) return
      await new Promise(resolve => setTimeout(resolve, wait))
    }
  }
  /** Reopens one pane. `home` opens it in the machine's home folder. Answers '' once a shell started, 'live' when the
   *  pane turned out to have one already (nothing started), or the reason it was not reopened. */
  async function reopen(pid: string, opts: { home?: boolean } = {}): Promise<string> {
    const mine = auto, found = paneById(pid)
    if (!mine || !found || reopening[pid]) return 'busy'
    const { pane: p } = found
    const home = opts.home ?? false
    const limit = limited(p.host)
    if (limit) { setFailure(pid, { kind: limit, home }); return REASONS[limit] }
    setBusy(pid, true)
    setFailure(pid, undefined)
    try {
      await mine.flush()
      for (let left = 1; ; left--) {
        try {
          const done = await reopenPane(mine.desk().id, pid, { expect: mine.desk().version, ...(home ? { home: true } : {}) })
          fresh = [...fresh.filter(s => s.id !== done.session.id), done.session]
          offered = { ...offered, [pid]: done.session.id }
          // A new shell: whatever ran in the last one did not carry over, so it is never called a reconnect.
          reopenNotice = `Opened a new shell in ${dirLabel(done.session.dir || p.dir)}.`
          onrefresh()
          await adopt(mine, pid, done.session.id)
          return ''
        } catch (e) {
          if (!(e instanceof StaleDesk) || left <= 0 || auto !== mine) throw e
          // The desk moved on: read it again and try once more with its version.
          await mine.refresh()
        }
      }
    } catch (e) {
      if (e instanceof TerminalError && e.status === 401) { onsignedout(e); return 'signed out' }
      // Another window reopened it first: take the desk as it is now; nothing was started here.
      if (e instanceof TerminalError && e.code === 'pane_live') { onrefresh(); await mine.refresh().catch(() => {}); return 'live' }
      const kind = e instanceof TerminalError ? (CODES[e.code ?? ''] ?? (atLimit(e) ? limitKind(p.host) : undefined)) : undefined
      if (kind) { setFailure(pid, { kind, home }); return REASONS[kind] }
      const message = e instanceof StaleDesk ? 'This desk changed in another window. Try again.' : e instanceof Error && e.message ? e.message : 'A new shell could not be started just now. Try again.'
      setFailure(pid, { message, home })
      return 'not started'
    } finally { setBusy(pid, false) }
  }

  // Continue: an agent pane whose agent ended, where the agent's own resume is on offer (the Sessions screen's rule and
  // its continue launch). A terminal resume is bound into the pane through autosave; a chat's history is not, because a
  // desk pane cannot show a chat: the new chat is in Sessions, and the notice says so.
  const continuation = (p: Pane) => {
    const s = p.session ? sessionById.get(p.session) : undefined
    return s ? continuationFor(s, machineById.get(p.host), []) : null
  }
  // One request id per pane and the session it continues, kept until the pane holds the new session (or the chat is
  // started): a create that timed out and is pressed again asks about the same start, so it can never start a second agent
  // session. A stated refusal drops it, since it started nothing.
  const continueIds = new Map<string, { from: string; id: string }>()
  async function continuePane(pid: string) {
    const mine = auto, found = paneById(pid)
    if (!mine || !found || reopening[pid]) return
    const s = found.pane.session ? sessionById.get(found.pane.session) : undefined
    if (!s || !continuation(found.pane)) return
    const limit = limited(found.pane.host)
    if (limit) { setFailure(pid, { kind: limit, resume: true }); return }
    setBusy(pid, true)
    setFailure(pid, undefined)
    try {
      // The account's folder projects go with it, so a continued session keeps its project. A session in a project is not
      // continued without them: it would lose its project, silently.
      const projects = await folderProjects()
      const next = continuationFor(s, machineById.get(found.pane.host), projects ?? [])
      if (!next) return
      // A chat keeps its project through its own record, so only a terminal resume needs the list.
      if (!projects && s.projectId && !next.chat) { setFailure(pid, { kind: 'projectsUnread', resume: true }); return }
      let op = continueIds.get(pid)
      if (!op || op.from !== s.id) { op = { from: s.id, id: crypto.randomUUID() }; continueIds.set(pid, op) }
      const title = cleanName(s.title || found.pane.name || agentName(s.tool))
      const created = await createTerminal(s.agentId, op.id, title, 100, 30, AbortSignal.timeout(next.chat ? 60000 : 15000), next.launch)
      // The machine refuses a conversation already open as a chat after the controller reserved the row, and the controller answers
      // that row, closed, with 200: nothing started, so the pane says so and the next press asks afresh.
      if (next.chat && terminalClosed(created.state)) { continueIds.delete(pid); setFailure(pid, { message: 'That conversation is already open as a chat.', resume: true }); return }
      fresh = [...fresh.filter(x => x.id !== created.id), created]
      onrefresh()
      if (next.chat) { continueIds.delete(pid); notice = `“${title}” continued as a chat, which a desk pane can't show. It is in Sessions.`; return }
      const now = paneById(pid)
      if (auto !== mine || !now) { notice = `“${title}” continued, but its pane is no longer on this desk. It is in Sessions.`; return }
      change({ kind: 'setSession', tab: now.tab.id, pane: pid, session: created.id })
      if (paneById(pid)?.pane.session !== created.id) { notice = `“${title}” continued, but this pane could not hold it. It is in Sessions.`; return }
      continueIds.delete(pid)
      await mine.flush()
    } catch (e) {
      // A stated refusal of this request started nothing, so the next press is a new request; an uncertain failure may have
      // started the session, so its request id is kept and asked about again.
      if (e instanceof TerminalError && [400, 401, 403, 409, 422].includes(e.status)) continueIds.delete(pid)
      if (e instanceof TerminalError && e.status === 401) { onsignedout(e); return }
      // A session limit is the limit card, whose Try again continues again.
      if (e instanceof TerminalError && atLimit(e)) { setFailure(pid, { kind: limitKind(found.pane.host), resume: true }); return }
      setFailure(pid, { message: e instanceof Error && e.message ? e.message : 'The session could not be continued. Try again.', resume: true })
    } finally { setBusy(pid, false) }
  }

  /** A press on a pane's card. */
  function paneAct(pid: string, kind: PaneActionKind) {
    // The press also focuses the pane. That is recorded first, so it is saved before a reopen sends the desk's version:
    // saved while the reopen is on its way, it would make the desk's own request stale.
    setActive(pid)
    // Start for a pane that has no folder opens in the home folder.
    if (kind === 'start') void reopen(pid, { home: !paneById(pid)?.pane.dir })
    else if (kind === 'reopen') void reopen(pid)
    else if (kind === 'reopenHome') void reopen(pid, { home: true })
    else if (kind === 'again' && failures[pid]?.resume) void continuePane(pid)
    else if (kind === 'again') void reopen(pid, { home: failures[pid]?.home })
    else if (kind === 'continue') void continuePane(pid)
    else if (kind === 'chooseFolder' || kind === 'chooseMachine') choosing = { pane: pid, machine: kind === 'chooseMachine' }
  }

  // Choose a folder (on the pane's machine) or a machine and a folder: the pane is given them through autosave, saved,
  // then reopened there. A folder chosen here is under the home rule, which is what the folder browser offers.
  let choosing = $state<{ pane: string; machine: boolean } | null>(null)
  async function choose(pid: string, host: string, dir: string) {
    const mine = auto, found = paneById(pid)
    if (!mine || !found) return
    change({ kind: 'setPlace', tab: found.tab.id, pane: pid, host, dir })
    await mine.flush()
    // The reopen starts the shell where the saved desk says, so the new place must be saved first.
    const saved = mine.desk().doc.tabs.find(t => t.panes[pid])?.panes[pid]
    if (auto !== mine || saveState !== 'saved' || saved?.host !== host || saved.dir !== dir) throw new Error('That folder could not be saved just now. Try again.')
    const why = await reopen(pid)
    if (why && why !== 'live' && failures[pid]?.message) throw new Error(failures[pid].message)
  }

  // Reopen all: every lost or ended shell on the desk, any tab, one at a time (each reopen moves the desk's version on,
  // so reopens side by side would only lose to each other). Only on the press.
  const reopenList = $derived(!ready || desk?.template ? [] : tabs.flatMap(t => panesOf(t)).filter(p => {
    if (failures[p.id]?.kind || reopening[p.id]) return false
    const m = machineById.get(p.host)
    const s = p.session ? sessionById.get(p.session) : undefined
    return reopenable(paneState(p, s, m ? { online: m.ready } : undefined, { conflict: false, down: false }))
  }))
  let reopeningAll = $state(false)
  async function reopenAll() {
    if (reopeningAll) return
    const list = reopenList.map(p => ({ id: p.id, name: p.name || 'Shell' }))
    if (!list.length) return
    reopeningAll = true; reopenNotice = ''
    const failed: string[] = []
    let ok = 0
    try {
      for (const item of list) {
        const why = await reopen(item.id)
        if (why === '') ok++
        else if (why !== 'live' && why !== 'busy') failed.push(`${item.name} (${why})`)
      }
    } finally { reopeningAll = false }
    // Each is a new shell, so none is said to have come back.
    const opened = `Opened ${plural(ok, 'new shell')}.`
    reopenNotice = failed.length ? `${opened} ${failed.length} could not be opened: ${failed.join(', ')}.` : opened
  }
  // Attaches for a tab start at most three at a time, the focused pane first; each pane's attach then keeps its own
  // backoff. A slot is given back once the attach has an answer, or after a while whatever happens.
  const ATTACHING = 3, SLOT_MS = 10_000
  let admitted = $state<ReadonlySet<string>>(new Set())
  let attaching = new Set<string>(), queueTab = ''
  const wanted = $derived(activeTab ? [activePaneId, ...ids.filter(x => x !== activePaneId)].filter(x => { const p = activeTab.panes[x]; return !!p && live(p) }) : [])
  function pump(list: string[]) {
    let next: Set<string> | null = null
    for (const pid of list) {
      if (attaching.size >= ATTACHING) break
      if (admitted.has(pid) || next?.has(pid)) continue
      next ??= new Set(admitted)
      next.add(pid); attaching.add(pid)
      setTimeout(() => settle(pid), SLOT_MS)
    }
    if (next) admitted = next
  }
  function settle(pid: string) { if (attaching.delete(pid)) pump(untrack(() => wanted)) }
  $effect(() => {
    const tabId = activeTab?.id ?? '', list = wanted
    untrack(() => {
      if (tabId !== queueTab) { queueTab = tabId; attaching = new Set(); admitted = new Set() }
      pump(list)
    })
  })

  // Type in all panes: what is typed, pasted or sent from Compose in the focused pane also goes to every other pane of
  // the tab that is live, on screen and connected. Per tab and never saved: off on load and on a tab or desk change, and
  // it stops itself whenever the panes receiving change (a pane drops or is taken over, a shell ends, the tab's panes are
  // split, closed, moved or zoomed, here or in another window). Each input checks the receivers again before it goes on.
  let receivable = $state<Record<string, boolean>>({})
  function noteReceivable(pid: string, ok: boolean) { if (!!untrack(() => receivable[pid]) !== ok) receivable = { ...untrack(() => receivable), [pid]: ok } }
  const receivers = $derived(phone || !activeTab ? [] : ids.filter(pid => {
    const p = activeTab.panes[pid]
    return !!p && live(p) && !!receivable[pid] && (!zoomed || zoomed === pid) && !actionsFor[pid]?.scrollback
  }))
  /** The tab's panes and splits without the ratios, and the zoomed pane: a separator drag changes nothing here. */
  const treeShape = (n: Tab['root']): string => !n ? '' : 'split' in n ? `(${n.split} ${treeShape(n.a)} ${treeShape(n.b)})` : n.pane
  const shapeNow = $derived(activeTab ? `${treeShape(activeTab.root)}|${zoomed}` : '')
  let typeAll = $state<(Mode & { desk: string; since: number }) | null>(null)
  // Asked from the status bar or from ⋯; focus goes back to the one that asked.
  let askAll = $state(false), askOpener: HTMLElement | undefined, askCancel = $state<HTMLButtonElement>()
  const allOff = $derived(!typeAll && receivers.length < 2 ? 'Needs two or more live panes on this tab.' : '')
  const sameSet = (a: string[], b: string[]) => a.length === b.length && a.every(x => b.includes(x))
  /** The tab as it is at this moment, for the gate (typeInAll.ts): each pane's terminal is read when the gate asks. */
  function tabNow(): Now {
    const t = activeTab
    return {
      tab: t?.id ?? '', shape: shapeNow, receivers,
      present: pid => !!t?.panes[pid] && ids.includes(pid),
      pane: pid => {
        const a = actionsFor[pid]
        return a ? { canSend: () => a.canSend(), scrollback: () => a.scrollback, bracketed: () => a.bracketed, send: (data, paste) => a.send(data, paste) } : undefined
      },
      name: pid => paneName(t?.panes[pid]),
    }
  }
  const review = (text: string, bracketed: boolean) => pasteNeedsReview(text, { bracketed }).reason
  function stopAll(why = '') {
    const on = typeAll
    if (!on) return
    typeAll = null
    notice = why || stopReason(on, tabNow()) || STOP_CHANGED
  }
  $effect(() => {
    const on = typeAll
    if (!on) return
    const deskId = desk?.id, tabId = activeTab?.id, now = receivers, shape = shapeNow, small = phone
    untrack(() => {
      // Changing tab or desk ends it quietly: the stripe says so.
      if (deskId !== on.desk || tabId !== on.tab || small) typeAll = null
      else if (shape !== on.shape || !sameSet(now, on.set)) stopAll()
    })
  })
  // The question goes with the tab it was asked about, and once there are not two panes to type in.
  let askTab = ''
  $effect(() => { const tabId = activeTab?.id ?? '', n = receivers.length; if (untrack(() => askAll) && (tabId !== askTab || n < 2)) askAll = false })
  function toggleAll(opener?: HTMLElement) {
    if (typeAll) { typeAll = null; return }
    if (receivers.length < 2) return
    if (confirmedAll) { startAll(); return }
    askTab = activeTab?.id ?? ''
    askOpener = opener
    askAll = true
    void tick().then(() => askCancel?.focus())
  }
  function closeAsk() { askAll = false; askOpener?.focus() }
  function startAll() {
    askAll = false
    if (!desk || !activeTab || template || receivers.length < 2) return
    confirmedAll = true
    typeAll = { desk: desk.id, tab: activeTab.id, set: [...receivers], shape: shapeNow, since: performance.now() }
    void focusPane(receivers.includes(activePaneId) ? activePaneId : receivers[0])
  }
  /** Input a pane has just sent to its own shell: from the focused pane, the gate sends it on to the other receivers,
   *  checking each of them as it is now. Input made before the mode was turned on (a paste held for review) stays put. */
  function typeInAll(from: string, data: string, paste: boolean, at: number) {
    const on = typeAll
    if (!on || from !== activePaneId || at < on.since) return
    const out = sendToAll(on, tabNow(), from, data, paste, review)
    if (out.stop) stopAll(out.stop)
  }

  // Presets and the layout menu.
  const PRESETS: { name: 'side' | 'stack' | 'grid' | 'main' | 'even'; label: string }[] = [
    { name: 'side', label: 'Side by side' }, { name: 'stack', label: 'Stacked' }, { name: 'grid', label: 'Grid' }, { name: 'main', label: 'Main and stack' }, { name: 'even', label: 'Even out' },
  ]
  function applyPreset(name: (typeof PRESETS)[number]['name']) {
    closeMenu(true)
    if (activeTab) change({ kind: 'preset', tab: activeTab.id, name })
  }
  // Combining tabs: the Layout menu brings the panes of other tabs into this one (all of them, or the ones ticked in
  // Combine tabs…). A tab is taken whole, and only while its panes fit. On a tab of one pane, which has nothing to
  // arrange, these are all the menu offers.
  const GATHER: { name: 'side' | 'stack' | 'grid'; label: string }[] = [
    { name: 'side', label: 'Show all tabs side by side' }, { name: 'stack', label: 'Show all tabs stacked' }, { name: 'grid', label: 'Show all tabs as a grid' },
  ]
  const otherTabs = $derived(activeTab ? tabs.filter(t => t.id !== activeTab.id && leaves(t.root).length > 0).map(t => ({ id: t.id, name: t.name || 'Untitled', panes: leaves(t.root).length })) : [])
  const gatherable = $derived(otherTabs.some(t => ids.length + t.panes <= MAX_PANES))
  let combining = $state<HTMLElement | null>(null)
  function gather(name: (typeof GATHER)[number]['name'], from?: string[]) {
    const t = activeTab
    if (!t) return
    const wanted = from ?? otherTabs.map(x => x.id)
    change({ kind: 'gather', tab: t.id, name, from })
    const left = wanted.filter(id => desk?.doc.tabs.some(x => x.id === id)).length
    if (left === wanted.length) notice = 'Those tabs could not be brought into this one.'
    else if (left > 0) notice = `${left === 1 ? 'One tab' : `${left} tabs`} did not fit: a tab holds at most ${MAX_PANES} panes.`
  }
  async function closeCombine() { const opener = combining; combining = null; await tick(); opener?.focus() }
  // The Layout button's picture: the tab's panes as a small grid of cells.
  const icon = $derived(zoomed || !activeTab?.root ? [{ x: 0, y: 0, w: 1, h: 1 }] : [...treeLayout(activeTab.root).values()])

  // Theatre view: the top bar and the status bar fold away, leaving the row and the panes.
  let theatre = $state(false)
  $effect(() => { document.documentElement.toggleAttribute('data-desk-theatre', theatre) })
  $effect(() => { document.documentElement.toggleAttribute('data-desk-phone', phone); return () => document.documentElement.removeAttribute('data-desk-phone') })
  // An on-screen keyboard is open over a pane the person is typing in (set where the screen is fitted above it).
  let typing = $state(false)
  // That keyboard is open for the command bar: the bar stays, and gives its lines back to a terminal that is typed in.
  let barTyping = $state(false)
  let commandBar = $state<CommandBar>()
  const activeSession = $derived(activePane?.session ? sessionById.get(activePane.session) : undefined)
  // Gaffer's chat follows the focused raw terminal, so the command bar can hand it what was typed. A desk pane that is
  // open as an agent chat has no terminal for Gaffer here, and says so with no scope.
  $effect(() => {
    const s = activeSession, pane = activePane
    if (!s || !pane || s.structured) { gafferSessionContext.set(null); return }
    const context = { id: s.id, title: paneName(pane), structured: false, model: '', tool: '', machine: machineById.get(pane.host)?.host ?? '' }
    gafferSessionContext.set(context)
    return () => gafferSessionContext.update(value => value === context ? null : value)
  })
  $effect(() => { document.documentElement.toggleAttribute('data-desk-typing', typing); return () => document.documentElement.removeAttribute('data-desk-typing') })

  // The status bar is not drawn on a phone, in theatre or while an on-screen keyboard is up.
  const foot = $derived(!phone && !theatre && !typing)

  // The focused pane's tools: four are buttons in the row, or two where the tabs need the room and on a phone; ⋯ has the
  // others in words. `fullTools` is the tools' width with all four, so having given way never makes room to come back.
  let rowWidth = $state(0), nameWidth = $state(0), tabsWanted = $state(0), toolsWidth = $state(0), fullTools = $state(0)
  const tight = $derived(!phone && nameWidth + tabsWanted + fullTools + 32 > rowWidth)
  $effect(() => { if (!tight) fullTools = toolsWidth })
  const tools = $derived(paneTools(activePane ? actionsFor[activePaneId] : undefined))
  const inRow = $derived<ToolId[]>(phone || tight ? TIGHT_TOOLS : ROW_TOOLS)
  const rowTools = $derived(tools.filter(t => inRow.includes(t.id)))
  const menuTools = $derived(tools.filter(t => MENU_TOOLS.includes(t.id) || (ROW_TOOLS.includes(t.id) && !inRow.includes(t.id))))
  const appearance = $derived(tools.find(t => t.id === 'appearance')!)
  const paneButtons = $derived<Tool[]>([
    ...(template ? [] : [
      { id: 'splitRight', name: 'Split right', label: 'Split right', icon: 'splitRight', hint: $keyLabels.splitRight, off: '', run: () => void splitPane('right') },
      { id: 'splitDown', name: 'Split down', label: 'Split down', icon: 'splitDown', hint: $keyLabels.splitDown, off: '', run: () => void splitPane('down') },
    ] satisfies Tool[]),
    { id: 'zoom', name: zoomed ? 'Show all panes' : 'Zoom', label: 'Zoom', icon: zoomed ? 'contract' : 'expand', hint: $keyLabels.zoom, off: ids.length > 1 ? '' : 'This tab has one pane.', pressed: !!zoomed, run: () => zoom() },
  ])
  /** Picks from ⋯: the menu goes and focus is back on its button before the tool runs, so what the tool opens returns it there. */
  function pickMore(run: (opener?: HTMLElement) => void) { const opener = menu?.opener; closeMenu(true); run(opener) }
  let paneRefs = $state<Record<string, DeskPane | undefined>>({})

  // The side panel: your machines, what is running elsewhere and your saved commands. Sessions and a desk share one layout.
  // svelte-ignore state_referenced_locally
  const side = new SidePanel(`reet-terminal-layout:${userId}`, true)
  const shownPanel = $derived(theatre && !phone ? 'closed' : side.view)
  const TEMPLATE = 'This is a template. Make a desk from it first.'
  // Until the desks have been read nobody can say which shells are on one, so none is listed.
  const desksKnown = $derived(desks.some(d => d.id === id))
  const onAnyDesk = $derived(new Set([...onThisDesk, ...desks.flatMap(d => d.template ? [] : d.sessions)]))
  const rows = $derived(machineRows(machines, vms, desksKnown ? [...sessionById.values()] : [], onAnyDesk, healthUnavailable ? undefined : health, healthNow))
  const elsewhere = $derived.by(() => {
    if (!desksKnown) return []
    const listed = new Set(rows.flatMap(r => r.shells.map(s => s.id))), need = (s: TerminalSession) => Number(sessionStatus(s) === 'waiting')
    return runningElsewhere.filter(s => !listed.has(s.id)).sort((a, b) => need(b) - need(a) || b.updatedAt - a.updatedAt)
      .map(session => ({ session, host: machineById.get(session.agentId)?.host ?? 'Unknown machine', desk: others.find(d => d.sessions.includes(session.id))?.name }))
  })
  let panelButton = $state<HTMLButtonElement>()
  function toggleSide() { if (theatre) { theatre = false; side.expand() } else if (side.view === 'mini') { side.setMode('closed'); side.save() } else side.toggle() }
  async function closePanel() { side.closeDrawer(); await tick(); panelButton?.focus() }
  // On a phone the panel is a drawer over the desk: it goes as soon as something is picked in it.
  const afterDrawer = async () => { if (side.view === 'drawer') { side.closeDrawer(); await tick() } }
  // A machine with a shell on its way takes no second press, so two quick ones start one shell.
  let starting = $state<ReadonlySet<string>>(new Set())
  async function quickShell(agentId: string, beside = false) {
    if (template || starting.has(agentId)) return
    notice = ''; reopenNotice = ''
    if (!beside && tabs.length >= MAX_TABS) { notice = `A desk holds at most ${MAX_TABS} tabs. Close one first.`; return }
    starting = new Set([...starting, agentId])
    const at = beside ? (['right', 'down'] as const).find(dir => !split || split.roomFor(activePaneId, dir)) ?? 'right' : 'tab'
    const open = async (dir: string) => {
      const pane = await createShell(agentId, dir, at, undefined, undefined, `panel ${agentId} ${beside}`)
      await afterDrawer()
      // The keyboard goes to the new shell, not back to the machine that was pressed.
      if (pane) await focusPane(pane)
    }
    try { await open(recentFolders.get(agentId) ?? '') } catch (e) {
      if (!(e instanceof Error) || !noFolder(e.cause)) { await afterDrawer(); notice = e instanceof Error ? e.message : READ_FAILED; return }
      try { await open(''); reopenNotice = HOME_INSTEAD } catch (again) { await afterDrawer(); notice = again instanceof Error ? again.message : READ_FAILED }
    } finally { starting = new Set([...starting].filter(x => x !== agentId)) }
  }
  function shellIn(agentId: string, opener: HTMLElement) { addingOn = agentId; adding = opener }
  // One that is on another desk asks before it is moved.
  let moving = $state<{ session: TerminalSession; from: { id: string; name: string } } | null>(null), bringing = false
  async function bring(session: TerminalSession, from?: { id: string; name: string }) {
    if (bringing || template) return
    bringing = true; notice = ''
    try { await afterDrawer(); await addRunning(session, from) } catch (e) { notice = e instanceof Error && e.message ? e.message : 'That session could not be added just now. Try again.' } finally { bringing = false }
  }
  function pickSession(session: TerminalSession) {
    const d = deskHolding(others, session.id)
    if (d) moving = { session, from: { id: d.id, name: d.name } }; else void bring(session)
  }
  async function insertCommand(command: string) { await afterDrawer(); actionsFor[activePaneId]?.insert(command) }

  // The command palette: everything the desk can do, with the code its buttons and menus run.
  let palette = $state(false)
  $effect(() => { paletteHost.open = () => (palette = true); return () => { paletteHost.open = null } })
  const NO_PANE = 'This desk has no pane yet.'
  const paletteItems = $derived.by<PaletteItem[]>(() => {
    if (!palette || !desk) return []
    const current = desk, name = activePane ? paneName(activePane) : '', moreButton = () => section?.querySelector<HTMLElement>('.tools [aria-label="More actions"]') ?? section!
    const act = (id: string, label: string, run: () => void, over: Partial<PaletteItem> = {}): PaletteItem => ({ id, group: 'Actions', label, run, ...over })
    const panes = toolItems(paneButtons, $keyLabels).map(i => ({ ...i, detail: name, off: activePane ? i.off : NO_PANE }))
    const offPhone = (items: PaletteItem[]) => phone ? [] : items
    const newTabOff = template ? TEMPLATE : tabs.length >= MAX_TABS ? 'A desk holds at most 20 tabs.' : ''
    return [
      ...offPhone(panes.filter(i => i.id !== 'zoom')),
      ...rows.map((r): PaletteItem => ({ id: `shell ${r.agentId}`, group: 'Machines', label: `New shell on ${r.host}`, icon: 'screen', off: template ? TEMPLATE : r.why, run: () => void quickShell(r.agentId) })),
      ...toolItems(tools.filter(t => !!activeSession?.tool || t.id !== 'skills' && t.id !== 'suggested'), toolKeys($keyLabels, isMac)),
      ...offPhone(panes.filter(i => i.id === 'zoom')),
      ...offPhone(template ? [] : [
        act('split-machine', 'Split on another machine…', () => chooseRemoteSplit(moreButton()), { icon: 'screen', off: !activePane ? NO_PANE : remoteMachines.length ? '' : 'No other machine can take a shell now.' }),
        act('type-all', typeAll ? 'Stop typing in all panes' : 'Type in all panes', () => toggleAll(moreButton()), { icon: 'keyboard', key: $keyLabels.typeAll, off: allOff }),
      ]),
      ...offPhone(ids.length >= 2 ? PRESETS.map(p => act(`layout ${p.name}`, `Layout: ${p.label.toLowerCase()}`, () => applyPreset(p.name))) : gatherable ? GATHER.map(g => act(`gather ${g.name}`, g.label, () => gather(g.name))) : []),
      ...offPhone(gatherable ? [act('combine', 'Combine tabs…', () => { combining = moreButton() })] : []),
      act('new-shell', 'New shell…', () => { adding = moreButton() }, { key: $keyLabels.newTab, off: newTabOff }),
      act('agent', 'Start an agent…', () => void openAgent(moreButton()), { off: newTabOff }),
      act('running', 'Add a running session…', () => { addingRunning = moreButton() }, { off: newTabOff }),
      act('close-pane', 'Close the pane…', () => { if (activeTab && activePaneId) askClose(activeTab.id, activePaneId) }, { key: $keyLabels.closePane, detail: name, off: activePane ? '' : NO_PANE }),
      act('side', 'Show or hide the side panel', () => toggleSide(), { icon: 'panel' }),
      ...offPhone([act('theatre', theatre ? 'Exit theatre view' : 'Theatre view', () => { theatre = !theatre }, { icon: 'theatre' })]),
      act('keys', 'Keyboard shortcuts', () => { keysOpen = true }, { icon: 'keyboard', key: $keyLabels.keys }),
      act('rename', 'Rename this desk', () => ondesk('rename', current), { detail: current.name }),
      act('duplicate', 'Duplicate this desk', () => ondesk('duplicate', current), { detail: current.name }),
      act('template', 'Save this desk as a template', () => ondesk('template', current), { detail: current.name }),
      act('all', 'All desks', onlist),
      act('new', 'New desk', onnew),
    ]
  })
  /** A desk Jump finds opens here, without reading the page again. */
  function openPlace(row: JumpItem) {
    const to = row.kind === 'desk' ? desks.find(d => row.href === `/desks/${encodeURIComponent(d.id)}`) : undefined
    if (to) onopen(to.id)
    return !!to
  }

  let keysOpen = $state(false)

  // The desk's keys, caught in the capture phase so the terminal never sees them. None is a plain shell key.
  // A text field keeps its keys (a rename, a search, the top bar): there Alt+Shift selects by word or types a letter on a
  // Mac layout. xterm's own helper textarea is the terminal, so the chords work there.
  function typingIn(target: EventTarget | null): boolean {
    if (!(target instanceof Element)) return false
    if (target instanceof HTMLTextAreaElement) return !target.classList.contains('xterm-helper-textarea')
    return target instanceof HTMLInputElement || target instanceof HTMLSelectElement || !!target.closest('[contenteditable]:not([contenteditable="false"])')
  }
  function onKey(event: KeyboardEvent) {
    const k = deskKey(event, $shortcuts)
    // The palette opens from a field too: that is where a chat or a rename leaves the keyboard.
    if (!k || !desk || k !== 'palette' && typingIn(event.target)) return
    // A tab chord with no tab to go to is left to the shell: Alt+Shift+digit and [ ] are readline's M-! … M-* and M-{ M-}.
    if (typeof k === 'object' ? !tabs[k.tab - 1] : (k === 'prevTab' || k === 'nextTab') && tabs.length < 2) return
    // Held down, only the focus arrows repeat: a held Alt+Shift+D must not start shell after shell.
    if (event.repeat && !(typeof k === 'string' && k.startsWith('focus'))) { event.preventDefault(); event.stopPropagation(); return }
    if (closing || adding || agentStart || stepsOf || keysOpen || palette || document.querySelector('dialog[open]')) return
    event.preventDefault()
    event.stopPropagation()
    if (typeof k === 'object') { const t = tabs[k.tab - 1]; if (t) void selectTabAndFocus(t.id); return }
    const at = activeTab ? tabs.indexOf(activeTab) : -1
    switch (k) {
      case 'splitRight': void splitPane('right'); break
      case 'splitDown': void splitPane('down'); break
      case 'zoom': zoom(); break
      case 'closePane': if (activeTab && activePaneId) askClose(activeTab.id, activePaneId); break
      case 'newTab': if (tabs.length < MAX_TABS && !template) adding = section?.querySelector<HTMLElement>('[aria-label="New tab"]') ?? section ?? null; break
      case 'prevTab': if (tabs.length > 1) void selectTabAndFocus(tabs[(at - 1 + tabs.length) % tabs.length].id); break
      case 'nextTab': if (tabs.length > 1) void selectTabAndFocus(tabs[(at + 1) % tabs.length].id); break
      case 'commandBar': commandBar?.focus(); break
      case 'typeAll': if (!phone && !template && !allOff) toggleAll(document.activeElement as HTMLElement); break
      case 'keys': keysOpen = true; break
      case 'palette': palette = true; break
      default: {
        if (!activeTab?.root || !activePaneId || zoomed) return
        const dir = k === 'focusLeft' ? 'left' : k === 'focusRight' ? 'right' : k === 'focusUp' ? 'up' : 'down'
        const order = phone ? ids : null
        const to = order ? order[(order.indexOf(activePaneId) + (dir === 'left' || dir === 'up' ? -1 : 1) + order.length) % order.length] : neighbour(activeTab.root, activePaneId, dir)
        if (to && to !== activePaneId) void focusPane(to)
      }
    }
  }
</script>

<svelte:window onkeydowncapture={onKey} />

{#snippet unsentText(item: DeskStart)}
  <div class="unsent"><p>{unsentStands(item)}</p><p class="text">{item.unsent}</p></div>
{/snippet}

<section class="desk-screen" class:phone class:typing bind:this={section} aria-label={desk ? `Desk ${desk.name}` : 'Desk'}>
  {#if failure}
    <div class="gone"><p role="alert">{failure}</p><div class="acts">{#if failure === READ_FAILED}<button type="button" class="btn primary" onclick={() => start(id)}>Try again</button>{/if}<button type="button" class="btn" onclick={onlist}>All desks</button></div></div>
  {:else if !desk}
    <div class="drow"><span class="loading" role="status">Opening the desk…</span></div>
  {:else}
    {#snippet tabBar()}
      <DeskTabs {tabs} active={activeTab?.id ?? ''} {panelId} {waiting} bind:wanted={tabsWanted} full={tabs.length >= MAX_TABS} adding={!template} menuOpen={menu?.kind === 'add'}
        onselect={select}
        onrename={(tab, name) => change({ kind: 'renameTab', tab, name })}
        oncolour={(tab, colour) => change({ kind: 'colourTab', tab, colour })}
        onduplicate={duplicateTab}
        onclose={tabId => askClose(tabId)}
        onreorder={ids => change({ kind: 'reorderTabs', ids })}
        onnew={openAdd} />
    {/snippet}
    {@const plainOff = template ? TEMPLATE : ''}
    {@const machine = activePane && !template ? machineById.get(activePane.host) : undefined}
    {#snippet counts()}<span>{plural(tabs.length, 'tab')} · {plural(hosts.size, 'machine')}</span>{/snippet}
    {#snippet readings(stacked: boolean, own?: import('svelte').Snippet)}
      <StatusBar {stacked} host={machine?.host ?? (ready ? 'Unknown machine' : 'Finding machine…')} dir={dirLabel(startDir)}
        health={health?.machines.find(m => m.agentId === activePane?.host)} now={healthNow}
        unavailable={healthUnavailable || !machine?.ready} facts={activePane && !template ? undefined : counts} children={own} />
    {/snippet}
    {#snippet drawerReadings()}{@render readings(true)}{/snippet}
    <div class="frame" class:docked={shownPanel === 'docked' || shownPanel === 'mini'} class:resizing={side.resizing} bind:clientWidth={side.bodyWidth} style={`--panel-width:${shownPanel === 'mini' ? MINI_WIDTH : side.width}px`}>
    {#if shownPanel !== 'closed'}
      <DeskPanel layout={shownPanel} {rows} {starting} off={plainOff} {elsewhere} canInsert={!template && !!actionsFor[activePaneId]?.live} nav={phone ? nav : []} readings={phone ? drawerReadings : undefined}
        {onlist} onclose={() => void closePanel()} onexpand={() => { side.expand(); panelButton?.focus() }}
        onshell={agentId => void quickShell(agentId)} onsplit={phone || !activePane ? undefined : agentId => void quickShell(agentId, true)}
        onfolder={shellIn} onagent={(agentId, opener) => void openAgent(opener, agentId)} onopen={pickSession} onrefused={why => { void afterDrawer(); notice = why }}
        oninsert={command => void insertCommand(command)} onlibrary={!template && actionsFor[activePaneId] ? () => { void afterDrawer().then(() => actionsFor[activePaneId]?.commands()) } : undefined} />
      {#if shownPanel === 'drawer'}<div class="scrim" aria-hidden="true" onclick={() => void closePanel()}></div>
      {:else}
        <PanelResizer value={shownPanel === 'mini' ? MINI_WIDTH : side.width} min={MINI_WIDTH} max={side.max} resetValue={PANEL_DEFAULT}
          label="Resize the side panel" controls="desk-panel" mode="inline" minText="Mini rail" snap={{ value: MINI_WIDTH, below: SNAP_TO_MINI, restore: PANEL_MIN }}
          onchange={width => side.setWidth(width)} oncommit={width => side.commitWidth(width)} onresizing={active => (side.resizing = active)} />
      {/if}
    {/if}
    <div class="main" inert={shownPanel === 'drawer'}>
    <header class="drow" bind:clientWidth={rowWidth}>
      <button type="button" class="more side" bind:this={panelButton} data-keeps-focus aria-label="Side panel" title={side.open || side.view === 'mini' ? 'Hide machines, sessions and commands' : 'Show machines, sessions and commands'} aria-controls="desk-panel" aria-expanded={shownPanel !== 'closed'}
        onclick={toggleSide}><TerminalIcon name="panel" /></button>
      <button type="button" class="dname" bind:offsetWidth={nameWidth} data-keeps-focus aria-haspopup="menu" aria-expanded={menu?.kind === 'switch'} aria-label={`${desk.name}, switch desk`} title={`${desk.name} · ${plural(tabs.length, 'tab')} · ${plural(hosts.size, 'machine')}`} onclick={event => openMenu('switch', event)}>
        <span class="sw" style={`--swatch:${projectColourHex(desk.colour)}`} aria-hidden="true"></span>
        <h1>{desk.name}</h1><span class="chev" aria-hidden="true">▾</span>
      </button>
      {#if !phone}<span class="rule" aria-hidden="true"></span>{@render tabBar()}{/if}
      <div class="tools" role="toolbar" bind:offsetWidth={toolsWidth} aria-label={activePane ? `Terminal tools for ${paneName(activePane)}` : 'Desk tools'}>
        {#if activePane}
          <PaneToolButtons tools={rowTools} />
          {#if !phone}<span class="rule" aria-hidden="true"></span><PaneToolButtons tools={paneButtons} />{/if}
        {/if}
        {#if !phone && activeTab}
          <button type="button" class="btn lay" class:tight aria-label="Layout" aria-haspopup="menu" aria-expanded={menu?.kind === 'layout'} disabled={ids.length < 2 && !gatherable}
            title={ids.length < 2 && !gatherable ? 'Layouts arrange the panes of a tab. Split this tab first.' : 'Layout'} onclick={event => openMenu('layout', event)}>
            <span class="lay-icon" aria-hidden="true">{#each icon as r, i (i)}<i style={`left:${r.x * 100}%;top:${r.y * 100}%;width:${r.w * 100}%;height:${r.h * 100}%`}></i>{/each}</span><span class="word">Layout</span>
          </button>
        {/if}
        {#if theatre && !phone}<button type="button" class="btn lay" onclick={event => { (event.currentTarget.nextElementSibling as HTMLElement).focus(); theatre = false }}>Exit theatre view</button>{/if}
        <button type="button" class="more" aria-label="More actions" title="More actions" aria-haspopup="menu" aria-expanded={menu?.kind === 'more'} onclick={event => openMenu('more', event)}>⋯</button>
      </div>
    </header>
    {#if phone}<div class="strip">{@render tabBar()}</div>{/if}
    {#if template}
      {@const current = desk}
      <p class="notice tpl" role="status"><span>This is a template. Make a desk from it to start shells.</span> <button type="button" class="btn primary" onclick={() => onfromtemplate(current)}>New desk from this template</button></p>
    {/if}
    {#if !foot && (saveState === 'unsaved' || saveState === 'refused')}<p class="unsaved" role="status">{saveWord}</p>{/if}
    {#if saveState === 'stale'}<p class="notice" role="status">This desk was changed in another window. Showing the latest.</p>{/if}
    {#if reopenList.length >= 2 || reopeningAll}
      <p class="notice done">{reopeningAll ? 'Reopening the shells on this desk, one at a time.' : `${reopenList.length} shells on this desk have stopped.`}
        <button type="button" class="btn primary" disabled={reopeningAll} aria-busy={reopeningAll || undefined} onclick={() => void reopenAll()}>{reopeningAll ? 'Reopening…' : `Reopen all (${reopenList.length})`}</button></p>
    {/if}
    {#if reopenNotice}<p class="notice done" role="status">{reopenNotice} <button type="button" class="btn quiet" onclick={() => (reopenNotice = '')}>Dismiss</button></p>{/if}
    {#each startLines as item (item.start.requestId)}
      {@const { start, said, problem, busy } = item}{@const bad = !!said || start.state === 'failed'}
      <div class="notice of-start" class:bad role={bad ? 'alert' : 'status'}><span>{startStands(item)}{#if problem}{' '}<Sentence text={problem} />{/if}</span>
        {#if cutOff(item) && !item.restarted}<a href="/sessions" target="_blank" rel="noopener">Sessions<span class="vh"> (opens in a new tab)</span></a>{/if}{#if changesSetup(item)}<button type="button" class="btn quiet" disabled={busy} aria-busy={busy || undefined} onclick={() => void changeSetup(start.requestId)}>Change the setup</button>
        {:else if item.href}<a href={item.href} onclick={() => passText(item)}>Open it</a>
        {:else if !said}<a href={startHref(start)}>Open it</a>{/if}
        <button type="button" class="btn quiet" onclick={() => dropStart(start.requestId)}>Dismiss</button>
        {#if item.unsent}{@render unsentText(item)}{/if}</div>
    {/each}
    {#if notice}<p class="notice bad" role="alert">{notice} <button type="button" class="btn quiet" onclick={() => (notice = '')}>Dismiss</button></p>{/if}
    {#if typeAll}<p class="stripe" role="status">Typing in {typeAll.set.length} panes on this tab. Turns off when you change tab.</p>{/if}
    {#if phone && activeTab && ids.length > 1}
      <div class="chips" role="group" aria-label="Panes on this tab">
        {#each ids as pid (pid)}
          {@const p = activeTab.panes[pid]}
          {@const machine = machineById.get(p.host)}
          {@const state = ready ? paneState(p, sessionById.get(p.session), machine ? { online: machine.ready } : undefined, { conflict: false, down: false }, failures[pid]?.kind) : 'live'}
          {@const held = sessionById.get(p.session)}
          {@const status = state !== 'live' ? PANE_CARDS[state].tag : held && sessionStatus(held) === 'waiting' ? 'Waiting' : ''}
          <button type="button" class="chip" aria-pressed={pid === activePaneId} style={`--pc:${projectColourHex(p?.colour || activeTab.colour) || 'var(--line-strong)'}`} onclick={() => void focusPane(pid)}>
            <span class="chip-copy"><strong class="chip-host">{machine?.host ?? 'Unknown machine'}</strong><span class="chip-name">{paneName(p)}{status ? ` · ${status}` : ''}</span></span>
          </button>
        {/each}
      </div>
    {/if}
    <div class="area" id={panelId} role="tabpanel" aria-labelledby={activeTab ? `desk-tab-${activeTab.id}` : undefined}>
      {#if activeTab && activePane}
        {@const t = activeTab}
        {#snippet commandBarForFocused()}
          <CommandBar bind:this={commandBar} name={paneName(activePane)} actions={actionsFor[activePaneId]} session={activeSession?.id} agentId={activePane.host}
            dir={activeSession?.liveDir || activePane.dir} shell={!!activeSession && !activeSession.tool} history={machineById.get(activePane.host)?.capabilities?.commandHistory ?? false} />
        {/snippet}
        <SplitArea bind:this={split} tab={t} focused={activePaneId} {zoomed} single={phone} name={pid => paneName(t.panes[pid])}
          onratio={(path, ratio) => change({ kind: 'ratio', tab: t.id, path, ratio })}
          onmove={(paneId, onto, edge) => change({ kind: 'move', tab: t.id, pane: paneId, onto, edge })}>
          {#snippet pane(pid, view)}
            {@const p = t.panes[pid]}
            {#if p}
              {@const next = continuation(p)}
              <DeskPane bind:this={paneRefs[pid]} tab={t} pane={p} session={p.session ? sessionById.get(p.session) : undefined} machine={machineById.get(p.host)} {ready} arrived={arrived === pid}
                failure={failures[pid]?.kind} error={failures[pid]?.message ?? ''} busy={!!reopening[pid]} canContinue={!!next} continueChat={next?.chat === true}
                onreopen={kind => paneAct(pid, kind)}
                startup={p.start && p.session && offered[pid] === p.session ? p.start : ''}
                onstartup={() => offerDone(pid)}
                receiving={!!typeAll && typeAll.set.includes(pid)}
                onreceivable={ok => noteReceivable(pid, ok)}
                oninput={(data, paste, at) => typeInAll(pid, data, paste, at)}
                onstartcommand={start => change({ kind: 'start', tab: t.id, pane: pid, start })}
                focused={pid === activePaneId} visible={view.visible} hold={view.hold} admitted={admitted.has(pid)} layout={!phone} {phone} {template} zoomed={zoomed === pid} {tabs}
                onfocus={() => setActive(pid)}
                onactions={a => noteActions(pid, a)}
                onsettled={() => settle(pid)}
                onrename={name => renamePane(t, p, name)}
                oncolour={colour => change({ kind: 'colourPane', tab: t.id, pane: pid, colour })}
                onsplit={dir => { setActive(pid); void splitPane(dir, pid) }}
                onzoom={() => zoom(pid)}
                onswap={other => change({ kind: 'swap', tab: t.id, a: pid, b: other })}
                onmovetab={to => moveToTab(t, pid, to)}
                onmovetonewtab={() => moveToNewTab(t, pid)}
                onclose={() => askClose(t.id, pid)}
                bar={pid === activePaneId && !template && (!typing || barTyping) ? commandBarForFocused : undefined} />
            {/if}
          {/snippet}
        </SplitArea>
      {:else}
        <div class="empty">
          <h2>{tabs.length ? 'This tab is empty.' : 'Nowt on this desk yet.'}</h2>
          <p>{tabs.length ? 'A tab holds a shell on one of your machines, in the folder you choose.' : 'A desk is saved to your account, so it shows in another browser.'}</p>
          {#if !template}<button type="button" class="btn primary" disabled={tabs.length >= MAX_TABS} title={`New tab · ${$keyLabels.newTab}`} onclick={event => (adding = event.currentTarget as HTMLElement)}>New shell…</button>{/if}
        </div>
      {/if}
    </div>
    {#if askAll}
      <div class="ask" role="dialog" aria-labelledby={`${panelId}-all`} aria-describedby={`${panelId}-all-body`} tabindex="-1"
        onkeydown={event => { if (event.key === 'Escape') { event.preventDefault(); closeAsk() } }}>
        <h2 id={`${panelId}-all`}>Type in all panes?</h2>
        <p id={`${panelId}-all-body`}>Everything you type, paste or send from Compose goes to all {receivers.length} live panes on this tab until you turn it off or change tab.</p>
        <div class="actions">
          <button type="button" class="btn quiet" bind:this={askCancel} onclick={closeAsk}>Cancel</button>
          <button type="button" class="btn primary" onclick={startAll}>Type in all {receivers.length}</button>
        </div>
      </div>
    {/if}
    </div>
    </div>
    {#if foot}
      {#snippet own()}
        {#if activeTab && !template}
          <button type="button" class="all" class:on={!!typeAll} aria-pressed={!!typeAll} aria-expanded={askAll} disabled={!!allOff} title={allOff || undefined}
            aria-describedby={allOff ? `${panelId}-all-why` : undefined} onclick={event => toggleAll(event.currentTarget)}>Type in all panes</button>
          {#if allOff}<span class="vh" id={`${panelId}-all-why`}>{allOff}</span>{/if}
        {/if}
        <span class="save" data-save={saveState} role="status">{saveWord}</span>
      {/snippet}
      {@render readings(false, own)}
    {/if}
  {/if}
</section>

{#if menu?.kind === 'switch' && desk && menu.list === 'ownTab'}
  <DeskMenu x={menu.x} y={menu.y} label="Move to its own tab" opener={menu.opener} onclose={closeMenu}>
    {#each switchDesks as d (d.id)}
      {#if d.id === desk.id}
        <button type="button" role="menuitem" disabled title="This desk already has this tab.">{d.name}</button>
      {:else}
        <a role="menuitem" href={`/desks/${encodeURIComponent(d.id)}`} target="_blank" rel="noopener noreferrer" onclick={() => closeMenu(false)}><span class="swatch" style={`--swatch:${projectColourHex(d.colour)}`}></span>{d.name}</a>
      {/if}
    {/each}
  </DeskMenu>
{:else if menu?.kind === 'switch' && desk}
  <DeskMenu x={menu.x} y={menu.y} label="Switch desk" opener={menu.opener} onclose={closeMenu}>
    {#each others as d (d.id)}
      <button type="button" role="menuitem" onclick={() => { closeMenu(false); onopen(d.id) }}><span class="swatch" style={`--swatch:${projectColourHex(d.colour)}`}></span>{d.name}</button>
    {/each}
    {#if others.length}<hr />{/if}
    <button type="button" role="menuitem" onclick={() => { closeMenu(false); onlist() }}>All desks</button>
    <button type="button" role="menuitem" onclick={() => { closeMenu(false); onnew() }}>New desk</button>
    <hr />
    <button type="button" role="menuitem" aria-haspopup="menu" title="Open a desk in a tab of its own" onclick={() => { if (menu) menu = { ...menu, list: 'ownTab' } }}>Move to its own tab</button>
  </DeskMenu>
{:else if menu?.kind === 'add' && desk}
  <DeskMenu x={menu.x} y={menu.y} label="New tab" opener={menu.opener} onclose={closeMenu}>
    <button type="button" role="menuitem" aria-haspopup="dialog" onclick={() => pickAdd('shell')}>New shell…</button>
    <button type="button" role="menuitem" aria-haspopup="dialog" onclick={() => pickAdd('agent')}>Start an agent…</button>
    <button type="button" role="menuitem" aria-haspopup="dialog" onclick={() => pickAdd('running')}>Add a running session…</button>
  </DeskMenu>
{:else if menu?.kind === 'layout' && desk}
  <DeskMenu x={menu.x} y={menu.y} label="Layout" opener={menu.opener} onclose={closeMenu}>
    {#if ids.length >= 2}
      {#each PRESETS as item (item.name)}<button type="button" role="menuitem" onclick={() => applyPreset(item.name)}>{item.label}</button>{/each}
    {:else}
      {#each GATHER as item (item.name)}<button type="button" role="menuitem" onclick={() => { closeMenu(true); gather(item.name) }}>{item.label}</button>{/each}
    {/if}
    {#if gatherable}<button type="button" role="menuitem" aria-haspopup="dialog" onclick={() => { const opener = menu?.opener ?? null; closeMenu(false); combining = opener }}>Combine tabs…</button>{/if}
  </DeskMenu>
{:else if menu?.kind === 'more' && desk}
  {@const current = desk}
  <DeskMenu x={menu.x} y={menu.y} label="More actions" wide opener={menu.opener} onclose={closeMenu} colour={current.colour} oncolour={c => void colourDesk(c)}>
    {#if activePane}
      <div role="group" aria-label="This pane">
        <span class="label" aria-hidden="true">This pane</span>
        {#if phone}<button type="button" role="menuitem" aria-haspopup="menu" onclick={() => pickMore(opener => { if (opener) paneRefs[activePaneId]?.openActions(opener) })}>Pane actions…</button>{/if}
        {#each menuTools as tool (tool.id)}
          {#if tool.pressed === undefined}<button type="button" role="menuitem" disabled={!!tool.off} title={tool.off || tool.hint} onclick={() => pickMore(tool.run)}>{tool.label}</button>
          {:else}<button type="button" role="menuitemcheckbox" aria-checked={tool.pressed} disabled={!!tool.off} title={tool.off || tool.hint} onclick={() => pickMore(tool.run)}>{#if tool.pressed}<span aria-hidden="true">✓</span>{/if}{tool.label}</button>{/if}
        {/each}
      </div>
    {/if}
    <div role="group" aria-label="View">
      <span class="label" aria-hidden="true">View</span>
      <button type="button" role="menuitem" aria-haspopup="dialog" onclick={() => pickMore(() => (palette = true))}>Commands</button>
      {#if !phone && !template}
        {#if activePane && remoteMachines.length}<button type="button" role="menuitem" aria-haspopup="dialog" onclick={() => pickMore(opener => { if (opener) chooseRemoteSplit(opener) })}>Split on another machine…</button>{/if}
        {#if activeTab}<button type="button" role="menuitemcheckbox" aria-checked={!!typeAll} disabled={!!allOff} title={allOff || undefined} onclick={() => pickMore(toggleAll)}>{#if typeAll}<span aria-hidden="true">✓</span>{/if}Type in all panes</button>{/if}
      {/if}
      {#if !phone}<button type="button" role="menuitem" onclick={() => pickMore(() => (theatre = !theatre))}>{theatre ? 'Exit theatre view' : 'Theatre view'}</button>{/if}
      <button type="button" role="menuitem" aria-haspopup="dialog" disabled={!!appearance.off} title={appearance.off || appearance.hint} onclick={() => pickMore(appearance.run)}>Appearance</button>
      <button type="button" role="menuitem" aria-haspopup="dialog" onclick={() => pickMore(() => (keysOpen = true))}>Keyboard shortcuts</button>
    </div>
    <div role="group" aria-label="This desk">
      <span class="label" aria-hidden="true">This desk</span>
      <button type="button" role="menuitem" onclick={() => { closeMenu(false); ondesk('rename', current) }}>Rename</button>
      <button type="button" role="menuitem" onclick={() => { closeMenu(false); ondesk('duplicate', current) }}>Duplicate</button>
      <button type="button" role="menuitem" onclick={() => { closeMenu(false); ondesk('template', current) }}>Save as template</button>
      <button type="button" role="menuitem" class="danger" onclick={() => { closeMenu(false); ondesk('delete', current) }}>Delete</button>
    </div>
  </DeskMenu>
{/if}

{#if palette}
  <CommandPalette actions={paletteItems} oninsert={command => void insertCommand(command)} insertOff={template ? TEMPLATE : actionsFor[activePaneId]?.live ? '' : 'This pane has no terminal running.'}
    own={openPlace} onclose={() => (palette = false)} />
{/if}

{#if keysOpen}<ShortcutsDialog onclose={() => (keysOpen = false)} />{/if}

{#if combining && activeTab}
  <CombineTabsDialog name={activeTab.name || 'Untitled'} room={MAX_PANES - ids.length} limit={MAX_PANES} tabs={otherTabs}
    oncombine={(from, layout) => { void closeCombine(); gather(layout, from) }} oncancel={() => void closeCombine()} />
{/if}
{#if closing}
  <ClosePaneDialog name={closing.name} host={closing.host} count={closing.live.length} removes={removeOnClose} onend={() => void endAndClose()} ontakeoff={takeOff} oncancel={() => (closing = null)} />
{/if}

{#if moving}
  {@const m = moving}
  <ConfirmDialog title={`Move “${m.session.title}” here?`} body={`It is on “${m.from.name}” now. Moving it closes its pane on that desk; a tab’s only pane stays, empty.`} confirmLabel="Move here"
    onconfirm={() => { void bring(m.session, m.from); moving = null }} oncancel={() => (moving = null)} />
{/if}

{#if adding}
  <NewTabDialog {machines} agentId={addingOn || startAgent} dir={addingOn ? recentFolders.get(addingOn) ?? '' : startDir} projects={addingProjects} beside={!phone && !template && !!activeTab && ids.length > 0 && ids.length < MAX_PANES} oncreate={createShell} onclose={() => void closeNewTab()} />
{/if}

{#if remoteSplit}
  {@const target = remoteSplit}
  <NewTabDialog machines={remoteMachines} splitChoices={target.choices} {recentFolders} projects={addingProjects}
    title="Split on another machine" aside={target.choices.length === 1 ? `A new shell opens ${target.choices[0] === 'down' ? 'below' : 'to the right of'} this pane. The current shell stays where it is.` : 'A new shell opens next to this pane. The current shell stays where it is.'} submit="Open pane"
    oncreate={(host, dir, place, vm) => createShell(host, dir, place === 'tab' ? target.choices[0] : place, vm, { pane: target.pane, tab: target.tab })} onclose={() => void closeRemoteSplit()} />
{/if}

{#if agentStart}
  <StartAgentDialog machines={machinesFor(machines, vms, agentStart.again)} snapshot={undefined} projects={agentStart.projects} initialAgent={agentStart.host} projectId={agentStart.projectId} again={agentStart.again} opener={startOpener} vms={true} terminalFirst
    onstarted={agentStarting} {onworkorder} onsignedout={onsignedout} onclose={() => { agentStart = null; if (!openStart) startOpener?.focus() }} />
{:else if stepsOf}
  <LaunchPage title="Start an agent" onback={() => void closeSteps()}>
    <div class="steps">
      {#if stepsOf.problem}<p class="refused" role="alert"><Sentence text={stepsOf.problem} /></p>{/if}
      <StartSteps start={stepsOf.start} frame="card" runs={sessionRuns(stepsOf.start, sessions)} project={projectName(stepsOf.start, startProjects)} busy={stepsOf.busy} lost={stepsOf.lost} onact={action => void actOnAgent(action)} />
      {#if stepsOf.unsent}{@render unsentText(stepsOf)}{/if}
    </div>
  </LaunchPage>
{/if}

{#if addingRunning}
  <AddSessionDialog sessions={runningElsewhere} {machines} {desks} here={id} onadd={addRunning} onclose={() => { const o = addingRunning; addingRunning = null; o?.focus() }} />
{/if}

{#if choosing}
  {@const c = choosing}
  {@const p = paneById(c.pane)?.pane}
  {#if p}
    <NewTabDialog {machines} agentId={c.machine ? '' : p.host} fixed={!c.machine} browsing={!c.machine}
      title={c.machine ? 'Choose a machine' : 'Choose a folder'} aside={c.machine ? 'A new shell opens for this pane on the machine and in the folder you choose.' : `A new shell opens for this pane in the folder you choose on ${machineById.get(p.host)?.host ?? 'its machine'}.`}
      submit="Reopen" busyLabel="Reopening…"
      oncreate={(agentId, dir) => choose(c.pane, agentId, dir)} onclose={() => (choosing = null)} />
  {/if}
{/if}

<style>
  .desk-screen { position: relative; flex: 1; min-height: 0; display: flex; flex-direction: column; background: var(--bg); }
  .frame { position: relative; flex: 1; min-height: 0; display: grid; grid-template: minmax(0, 1fr) / minmax(0, 1fr); }
  .frame.docked { grid-template-columns: var(--panel-width) 8px minmax(0, 1fr); }
  /* The line between the panel and the panes is this one, past the handle, so the rows' own lines meet it. */
  .frame.docked .main { border-left: 1px solid var(--line-soft); }
  .frame.resizing { cursor: col-resize; user-select: none; }
  .main { position: relative; min-width: 0; min-height: 0; display: flex; flex-direction: column; }
  .scrim { position: absolute; inset: 0; z-index: 40; background: var(--scrim); }
  .drow { position: relative; flex: none; display: flex; align-items: center; gap: 4px; box-sizing: border-box; height: 44px; padding: 0 6px; border-bottom: 1px solid var(--line-soft); }
  /* The tabs give up width first (they scroll), so the name is cut only once they have next to none. */
  .drow :global(.bar) { flex: 0 1000 auto; min-width: 96px; }
  .dname { flex: 0 1 auto; display: flex; align-items: center; gap: 8px; min-height: 32px; min-width: 0; max-width: 240px; padding: 2px 8px; border: 0; border-radius: 6px; background: none; color: var(--ink); cursor: pointer; }
  .dname:hover { background: var(--line-soft); }
  .dname h1 { margin: 0; font: 600 15px/1.3 var(--sans); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .chev { color: var(--muted); }
  .sw { width: 10px; height: 10px; border-radius: 3px; flex: none; background: var(--swatch); border: 1px solid var(--line-strong); }
  .rule { flex: none; width: 1px; height: 18px; margin: 0 4px; background: var(--line); }
  .tools { flex: none; display: flex; align-items: center; gap: 2px; margin-left: auto; }
  .tools .btn { min-height: 30px; padding: 0 10px; border-color: var(--line); border-radius: 6px; font-size: 14px; white-space: nowrap; }
  .more { flex: none; width: 30px; height: 30px; padding: 0; border: 0; border-radius: 6px; background: transparent; color: var(--ink-soft); font-size: 18px; line-height: 1; cursor: pointer; }
  .more:hover, .more[aria-expanded='true'] { color: var(--ink); background: var(--tint); }
  .strip { flex: none; height: 44px; padding: 0 6px; border-bottom: 1px solid var(--line-soft); }
  .save[data-save='unsaved'], .save[data-save='refused'] { color: var(--warn); }
  @media (pointer: coarse) { .drow { height: 48px; } .dname, .tools .btn { min-height: 44px; } .more { width: 44px; height: 44px; } }
  .notice { flex: none; margin: 0; padding: 6px 14px; background: color-mix(in srgb, var(--info) 14%, var(--bg)); border-bottom: 1px solid var(--line-soft); color: var(--ink); font-size: 14px; }
  .notice.done { display: flex; align-items: center; gap: 8px; }
  .notice.of-start { display: flex; flex-wrap: wrap; align-items: center; gap: 4px 8px; }
  .steps { display: grid; gap: 14px; }
  .refused { box-sizing: border-box; max-width: 704px; margin: 0; padding: 8px 10px; border-left: 2px solid var(--bad); border-radius: 0 8px 8px 0; background: var(--bg-sunk); color: var(--bad); }
  .unsent { flex: 1 0 100%; }
  .unsent p { margin: 0; }
  .unsent .text { box-sizing: border-box; max-width: 704px; max-height: 15rem; overflow: auto; margin-top: 4px; padding: 8px; border: 1px solid var(--line); border-radius: 6px; background: var(--card); white-space: pre-wrap; overflow-wrap: anywhere; }
  .notice a { flex: none; }
  @media (pointer: coarse) { .notice a { display: grid; place-items: center; min-width: 44px; min-height: 44px; } }
  .notice.tpl { display: flex; align-items: center; gap: 8px 12px; flex-wrap: wrap; }
  .notice.bad { background: color-mix(in srgb, var(--bad) 12%, var(--bg)); display: flex; align-items: center; gap: 8px; }
  .area { flex: 1; min-height: 0; display: flex; padding: 0; background: var(--line-soft); }
  /* Type in all panes: filled while on, with a stripe over the panes and "Receiving" in each pane it reaches. */
  .all { height: 24px; padding: 0 8px; border: 1px solid transparent; border-radius: 6px; background: none; color: var(--muted); font: inherit; font-size: 14px; white-space: nowrap; cursor: pointer; }
  .all:hover:not(:disabled) { color: var(--ink); background: var(--line-soft); }
  .all:disabled { opacity: 0.6; cursor: default; }
  .all.on, .all.on:hover:not(:disabled) { background: var(--accent); color: var(--accent-ink); font-weight: 600; }
  @media (pointer: coarse) { .all { height: 44px; } }
  .stripe { flex: none; margin: 0; padding: 4px 14px; background: color-mix(in srgb, var(--warn) 16%, var(--bg)); border-bottom: 1px solid var(--warn); color: var(--warn); font-size: 14px; font-weight: 600; }
  .ask { position: absolute; z-index: 20; bottom: 8px; right: 14px; width: min(360px, calc(100vw - 32px)); padding: 16px; background: var(--card-raised); border: 1px solid var(--line-strong); border-radius: 12px; box-shadow: var(--shadow); }
  .ask h2 { margin: 0; font: 600 1.125rem/1.2 var(--sans); }
  .ask p { margin: 6px 0 0; color: var(--muted); font-size: 14px; }
  .ask .actions { display: flex; justify-content: flex-end; gap: 8px; margin-top: 14px; }
  .btn.lay { gap: 7px; }
  .btn.lay.tight .word { display: none; }
  .lay-icon { position: relative; width: 16px; height: 12px; flex: none; }
  .lay-icon i { position: absolute; box-sizing: border-box; border: 0.75px solid var(--card); border-radius: 1.5px; background: currentColor; opacity: 0.85; }
  /* The phone's pane switcher: the pane names as chips under the tab bar. */
  .chips { flex: none; display: flex; gap: 6px; padding: 2px 6px; overflow-x: auto; border-bottom: 1px solid var(--line-soft); scrollbar-width: none; }
  .chip { flex: none; display: flex; align-items: center; gap: 6px; min-height: 44px; padding: 0 12px; border: 1px solid var(--line); border-radius: 999px; background: var(--card); color: var(--muted); font: inherit; font-size: 14px; white-space: nowrap; cursor: pointer; }
  .chip-copy { display: flex; flex-direction: column; align-items: flex-start; line-height: 1.25; }
  .chip-host { color: var(--ink); font-size: 14px; }
  .chip-name { color: var(--muted); }
  .unsaved { flex: none; margin: 0; padding: 4px 10px; color: var(--warn); background: var(--card); border-bottom: 1px solid var(--line-soft); font-size: 14px; }
  .chip::before { content: ''; width: 7px; height: 7px; border-radius: 50%; background: var(--pc); flex: none; }
  .chip[aria-pressed='true'] { border-color: var(--pc); color: var(--ink); background: color-mix(in srgb, var(--pc) 20%, var(--card)); }
  /* Theatre: the top bar (App's .site-header) and the status bar fold away; the row and the panes stay. A phone gives the
     top bar's height to the terminal too: All desks, in the side panel, leads to where it is again. */
  :global(html:is([data-desk-theatre], [data-desk-phone], [data-desk-typing]) .site-header) { display: none; }
  :global(html:is([data-desk-theatre], [data-desk-phone], [data-desk-typing])) .desk-screen { padding-top: env(safe-area-inset-top, 0px); }
  .phone .dname { flex: 1 1 auto; max-width: none; min-height: 44px; }
  /* Typing with an on-screen keyboard open: only the tabs stay above the panes, until the keyboard closes. */
  .typing .drow > :global(:not(.bar)) { display: none; }
  .typing.phone .drow { display: none; }
  .empty { margin: auto; display: flex; flex-direction: column; align-items: center; gap: 10px; text-align: center; padding: 24px; }
  .empty h2 { margin: 0; font: 600 1.375rem/1.2 var(--serif); }
  .empty p { margin: 0; color: var(--muted); max-width: 44ch; }
  .gone { margin: 48px auto; display: flex; flex-direction: column; align-items: center; gap: 12px; }
  .gone p { margin: 0; color: var(--muted); }
  .gone .acts { display: flex; gap: 8px; flex-wrap: wrap; justify-content: center; }
  .loading { color: var(--muted); }
  :global(html[data-desk-screen] #app) { height: var(--desk-fit, 100dvh); min-height: 0; }
  :global(html[data-desk-screen] main#main-content) { min-height: 0; display: flex; flex-direction: column; overflow: hidden; padding-bottom: 0; }
</style>
