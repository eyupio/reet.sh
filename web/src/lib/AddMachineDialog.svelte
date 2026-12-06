<script lang="ts" module>
 // The last name typed, kept for this page's lifetime so a second open can offer it. In memory only: never in browser storage.
 let remembered = ''
</script>

<script lang="ts">
  import { onMount, untrack } from 'svelte'
 import Icon from './Icon.svelte'
 import { shell } from './dialogShell'
 import { UnauthorizedError, type Machine, type SyncSkills, type SyncState } from './api'
 import EnrolCode from './EnrolCode.svelte'
 import { reenrolDone } from './enrolCode'
 import CopyButton from './CopyButton.svelte'
 import { SIGNED_OUT, isSignedOut, sameHost } from './contentReview'
 import { JOIN_WATCH_CAP_MS, canonicalHost, joinBaseline, joinCommands, nextSteps, reenrolCommand, joinDelay, joinState, joinSyncState, validateMachineName, type JoinBaseline } from './machineJoin'
 import type { ReleaseChannel } from './machineSetup'
 import { savedFleetSetups, type SavedFleetSetup } from './terminal/api'
 import { offeredSavedSetup, readyForMachineLine, savedSetupReviewLink } from './fleetSetup'

 // Bring another machine in from where you are working. One block of commands to paste on that machine, and a status line that
 // watches the controller for it. It writes nothing to any machine and sends nothing but the enrolment code request and the
 // refresh reads. It is only offered to a signed-in writer; a controller without accounts keeps the old Connect a machine panel. Every state says only what the controller has been told.
 // opener is the element the person pressed to open this, which gets focus back on close.
 let { site, machines, snapshot, skills = null, opener = null, reenrol = '', channel = 'stable', onrefresh, onready, onstepbystep, onsignedout, onclose }: {
  site: string
  /** The name of a machine already here that is to be enrolled again with a code, instead of a new machine being named. */
  reenrol?: string
  machines: Machine[]
  /** Undefined until the machines have been read once. */
  skills?: SyncSkills | null
  snapshot: SyncState | undefined
  opener: HTMLElement | null
  channel?: ReleaseChannel
  onrefresh: () => Promise<void> | void
  onready: (r: { host: string }) => void
  onstepbystep: (name: string) => void
  onsignedout?: (e: unknown) => void
  onclose: () => void
 } = $props()

 const titleId = $props.id()
 let dialog = $state<HTMLDialogElement>()
 let nameInput = $state<HTMLInputElement>()
 // svelte-ignore state_referenced_locally
 let name = $state(reenrol || remembered)
 let touched = $state(false)
 let terminal = $state(false)
 // The code is held here, not by the step that shows it: it goes with the dialog, never into the URL or browser storage.
 let issued = $state<{ code: string; expiresAt: number } | undefined>()
 let spent = $state<'' | 'lapsed' | 'used'>('')
 // Enrolling again: seen on a personal token at some read, then not. A machine that is merely online proves nothing.
 let sawLegacy = $state(false)
 const checked = $derived(validateMachineName(name))
 const host = $derived(checked.ok ? checked.name : '')
 // What the server saves the typed name under: a saved alias belongs to an existing machine. The commands keep the typed name.
 const canonical = $derived(host ? canonicalHost(host, machines) : '')
 // The baseline is kept for this key: a refresh that leaves it unchanged never recomputes it; a saved alias appearing does, once.
 const key = $derived(host ? host + '\0' + canonical : '')

 // What was already reporting under the name, captured from loaded data when the validated name (or what it is saved under) changes and not again.
 let captured = $state<{ key: string; baseline: JoinBaseline } | undefined>()
 // Bumped after each read, so the state is asked again against the clock as it is then.
 let clock = $state(0)
 let capped = $state(false), signedOut = $state(false)
 // Aborted with the dialog: nothing may be started or applied after that.
 const life = new AbortController()
 let generation = 0, failures = 0, waitingSince = Date.now(), readingGen = -1
 let timer: ReturnType<typeof setTimeout> | undefined

 const loaded = $derived(snapshot !== undefined)
 const view = $derived.by(() => {
  void clock
  if (!host || !snapshot || captured?.key !== key) return undefined
  // A fresh clock reading every time the state is asked, never a value held from earlier.
  return joinSyncState(joinState({ name: host, machines, agents: snapshot.agents ?? [], baseline: captured.baseline, now: Date.now() }), skills)
 })
 const agent = $derived(reenrol ? snapshot?.agents?.find((a) => sameHost(a.host, reenrol)) : undefined)
 $effect(() => { if (agent?.legacyToken) sawLegacy = true })
 const reenrolled = $derived(!!reenrol && reenrolDone(agent, sawLegacy))
 $effect(() => { if (reenrolled) stop() })
 const status = $derived.by(() => {
  if (signedOut) return { stage: 'unknown', label: SIGNED_OUT, detail: '', canUse: false }
  if (reenrol) {
   if (!loaded) return { stage: 'idle', label: 'Machines are still loading.', detail: '', canUse: false }
   if (reenrolled) return { stage: 'ready', label: `${reenrol} now uses its own key.`, detail: 'Revoke the old token under Account.', canUse: false }
   return { stage: 'waiting', label: 'Waiting for it', detail: `Watching for ${reenrol} to enrol again. Until it does it still uses a personal API token.`, canUse: false }
  }
  if (!host) return { stage: 'idle', label: 'Choose a name to start watching.', detail: '', canUse: false }
  if (!loaded || !view) return { stage: 'idle', label: 'Machines are still loading.', detail: 'Nothing is claimed about this name until they have been read. If they never load, the step-by-step setup below still works.', canUse: false }
  return view
 })
 const canUse = $derived(status.canUse && !signedOut)
 const codeUsed = $derived(reenrol ? reenrolled : ['connected', 'first_scan', 'syncing', 'sync_issue', 'ready'].includes(status.stage))
 // The saved setup offered to new machines, read once the machine is ready.
 let offer = $state<SavedFleetSetup | undefined>()
 let offerAsked = false
 $effect(() => { if (!canUse || offerAsked) return; offerAsked = true; savedFleetSetups(life.signal).then((list) => { offer = offeredSavedSetup(list) }).catch(() => {}) })
 const offerTo = $derived(canUse && offer ? snapshot?.agents?.find((a) => sameHost(a.host, canonical))?.id : undefined)
 const waitingOut = $derived(capped && !signedOut && !canUse)
 const decided = $derived(!!host && loaded && captured?.key === key)
 const commands = $derived(decided ? joinCommands(site, host, channel, terminal) : '')
 const shown = $derived(touched && !checked.ok ? checked.reason : '')

 $effect.pre(() => {
  const h = host, k = key, snap = snapshot
  untrack(() => {
   if (!h) { captured = undefined; return }
   if (!snap || captured?.key === k) return
   captured = { key: k, baseline: joinBaseline(h, snap.agents ?? [], machines) }
   // A new name is a new wait.
   waitingSince = Date.now(); failures = 0
   if (capped) { capped = false; restart() }
  })
 })

 const live = (g: number) => !life.signal.aborted && g === generation
 const lost = (e: unknown) => isSignedOut(e) || e instanceof UnauthorizedError
 function stop() { clearTimeout(timer); timer = undefined; generation++ }
 function arm(g: number) {
  clearTimeout(timer); timer = undefined
  if (!live(g) || signedOut || capped || document.hidden) return
  timer = setTimeout(() => void read(g), joinDelay(failures))
 }
 function restart() { stop(); failures = 0; waitingSince = Date.now(); capped = false; arm(generation) }
 // One read at a time per generation. A failure backs the next one off; a lost sign-in stops everything.
 // At most one timer is ever pending: a read starts by dropping the handle it may have been called in place of.
 // `first` is the read made on coming back to the tab: it happens before the cap is applied.
 async function read(g: number, first = false) {
  clearTimeout(timer); timer = undefined
  if (!live(g) || signedOut || capped || document.hidden || readingGen === g) return
  if (!first && Date.now() - waitingSince >= JOIN_WATCH_CAP_MS) { capped = true; clock++; return }
  readingGen = g
  let stopped = false
  try {
   await onrefresh()
   if (!live(g)) return
   failures = 0
  } catch (e) {
   if (!live(g)) return
   if (lost(e)) { stopped = true; signOut(e); return }
   failures++
  } finally {
   if (readingGen === g) readingGen = -1
   if (live(g) && !stopped) clock++
  }
  arm(g)
 }
 function signOut(e: unknown) {
  if (signedOut) return
  signedOut = true; stop()
  onsignedout?.(e instanceof UnauthorizedError ? e : new UnauthorizedError())
 }
 function checkAgain() { restart(); void read(generation) }
 // Back in view (or back online): read at once, then carry on at the usual pace.
 function wake() {
  if (life.signal.aborted || signedOut || capped) return
  clearTimeout(timer); timer = undefined
  if (!document.hidden) void read(generation, true)
 }

 function shutdown(returnFocus: boolean) {
  life.abort(); stop()
  dialog?.close()
  if (returnFocus && opener?.isConnected) opener.focus()
 }
 function close() {
  if (!reenrol) remembered = host
  shutdown(true)
  onclose()
 }
 function use() {
  if (!canUse || !host || life.signal.aborted) return
  const chosen = canonicalHost(host, machines)
  remembered = ''
  shutdown(true)
  onready({ host: chosen })
  onclose()
 }
 function stepByStep() {
  touched = true
  if (!host) { nameInput?.focus(); return }
  const chosen = host
  remembered = ''
  shutdown(false)
  onstepbystep(chosen)
  onclose()
 }

 onMount(() => {
  dialog?.showModal()
  nameInput?.focus()
  arm(generation)
  document.addEventListener('visibilitychange', wake)
  window.addEventListener('online', wake)
  return () => { life.abort(); stop(); clearTimeout(timer); document.removeEventListener('visibilitychange', wake); window.removeEventListener('online', wake) }
 })
</script>

<dialog bind:this={dialog} use:shell oncancel={(event) => { event.preventDefault(); close() }} aria-labelledby={titleId}>
 <header data-shell-head>
  <div>
   <p class="eyebrow" data-shell-aside>Machines</p>
   <h2 id={titleId}>{reenrol ? `Enrol ${reenrol} again` : 'Add a machine'}</h2>
   <p class="lede" data-shell-aside>{reenrol ? 'Give it a key of its own. Its name and history stay as they are.' : 'Connect once. Reet brings your skill library to this machine and keeps it up to date.'}</p>
  </div>
  <button type="button" class="btn" onclick={close} aria-label="Close" data-shell-close>Close <Icon name="x" size={14} /></button>
 </header>
 <div class="body" data-shell-body>
 {#if reenrol}
  <section aria-labelledby={`${titleId}-run`}>
   <h3 id={`${titleId}-run`}><span class="num" aria-hidden="true">1</span>Run it</h3>
   <p class="hint">On <strong>{reenrol}</strong>, run this. You make the code in the next step.</p>
   <div class="command"><pre class="commands">{reenrolCommand()}</pre><CopyButton text={reenrolCommand()} label="Copy command" /></div>
   <p class="hint">It keeps the machine's settings and asks for the code.</p>
  </section>
  <section aria-labelledby={`${titleId}-key`}>
   <h3 id={`${titleId}-key`}><span class="num" aria-hidden="true">2</span>Give it an enrolment code</h3>
   <EnrolCode bind:issued bind:spent connected={codeUsed} onsignedout={signOut} />
  </section>
 {:else}
  <section aria-labelledby={`${titleId}-name`}>
   <h3 id={`${titleId}-name`}><span class="num" aria-hidden="true">1</span>Name it</h3>
   <form onsubmit={(event) => { event.preventDefault(); touched = true }}>
    <label for={`${titleId}-field`}>Machine name</label>
    <input id={`${titleId}-field`} bind:this={nameInput} bind:value={name} data-combo-list={`${titleId}-known`} autocomplete="off" spellcheck="false" placeholder="e.g. studio-laptop"
     aria-invalid={shown ? 'true' : undefined} aria-describedby={shown ? `${titleId}-hint ${titleId}-reason` : `${titleId}-hint`}
     oninput={() => (touched = true)} onblur={() => (touched = true)} />
    <datalist id={`${titleId}-known`}>{#each machines as machine (machine.host)}<option value={machine.host}></option>{/each}</datalist>
    <p class="hint" id={`${titleId}-hint`}>This is how the machine appears in reet.sh. Keep it the same between scans.</p>
    <!-- The line is kept free: the field losing focus to a click must not move what was clicked. -->
    <div class="reason-slot">{#if shown}<p class="reason" id={`${titleId}-reason`}>{shown}</p>{/if}</div>
   </form>
  </section>

  <section aria-labelledby={`${titleId}-run`}>
   <h3 id={`${titleId}-run`}><span class="num" aria-hidden="true">2</span>Run it</h3>
   {#if host && !decided}
    <p class="hint">Machines are still loading. The commands appear once they have been read.</p>
   {:else if host}
    <p class="hint">Paste this in a terminal on the machine. It installs reet, connects it and enables skill sync. Reet checks changes and backs up replaced copies.</p>
    <div class="command"><pre class="commands">{commands}</pre><CopyButton text={commands} label="Copy commands" /></div>
    <label class="check"><input type="checkbox" bind:checked={terminal} />Also let reet start sessions on this machine</label>
    <p class="hint">reet can then open terminals there as the user who runs the command. Needs tmux 3.2 or newer. Turn it off on the machine with reet agent terminal disable.</p>
    <p class="hint">The machine will ask for an enrolment code. Make one in the next step.</p>
   {:else}
    <p class="hint">Enter a name above and the commands will appear here.</p>
   {/if}
   <p class="hint">Nothing happens on that machine until you run this there. reet.sh never logs in to it.</p>
   <button type="button" class="linklike" onclick={stepByStep}>Prefer the step-by-step setup?</button>
  </section>

  <section aria-labelledby={`${titleId}-key`}>
   <h3 id={`${titleId}-key`}><span class="num" aria-hidden="true">3</span>Give it an enrolment code</h3>
   <EnrolCode bind:issued bind:spent connected={codeUsed} onsignedout={signOut} />
  </section>
 {/if}

  <div class="join-status" role="status" aria-live="polite" aria-atomic="true" data-stage={status.stage}>
   <span class="dot {status.stage}" aria-hidden="true"></span>
   <div>
    <strong>{status.label}</strong>
    {#if status.detail}<span class="detail">{status.detail}</span>{/if}
    {#if status.stage === 'ready' && !reenrol}<span class="detail">{nextSteps(terminal)}</span>{/if}
    {#if waitingOut}<span class="detail">Still waiting. Check again.</span>{/if}
   </div>
  </div>
  {#if waitingOut}<p class="again"><button type="button" class="btn" onclick={checkAgain}>Check again</button></p>{/if}
  {#if status.stage === 'sync_issue'}<a class="btn" href="/sync">Open sync activity</a>{/if}
  {#if reenrolled}<a class="btn" href="/account/tokens">Open API tokens</a>{/if}
  {#if offer && offerTo}<p class="hint" data-saved-offer>{readyForMachineLine(offer.name)}</p><a class="btn" href={savedSetupReviewLink(offer.id, offerTo)}>Review and copy setup</a>{/if}
 </div>
 <footer data-shell-foot>
  <small data-shell-aside>Active skills follow your library. Sync continues after you close this dialog.</small>
  <div class="actions">
   {#if reenrolled}<button type="button" class="btn primary" onclick={close}>Done</button>
   {:else if host && !canUse}<button type="button" class="btn" onclick={checkAgain}>I've run it, check again</button>{/if}
   {#if canUse}<button type="button" class="btn primary" onclick={use}>Done, show {canonical}</button>{/if}
  </div>
 </footer>
</dialog>

<style>
 dialog { width: min(720px, calc(100vw - 28px)); max-height: calc(100dvh - 28px); padding: 0; color: var(--ink); background: var(--card); border: 1px solid var(--line); border-radius: 16px; box-shadow: var(--shadow); }
 dialog[open] { display: grid; grid-template-rows: auto minmax(0, 1fr) auto; }
 dialog::backdrop { background: rgb(20 18 15 / 0.45); }
 header { display: flex; gap: 20px; align-items: flex-start; justify-content: space-between; padding: 22px; border-bottom: 1px solid var(--line); border-radius: 16px 16px 0 0; }
 header > div { min-width: 0; }
 h2 { margin: 4px 0 0; font: 500 1.65rem/1.2 var(--serif); overflow-wrap: anywhere; }
 .eyebrow { margin: 0; color: var(--accent-text); font-size: 0.875rem; font-weight: 600; }
 .lede { margin: 8px 0 0; color: var(--muted); font-size: .88rem; line-height: 1.5; }
 header .btn { flex: none; white-space: nowrap; }
 .body { display: grid; gap: 22px; padding: 22px; min-height: 0; overflow: auto; overflow-wrap: anywhere; align-content: start; }
 section { min-width: 0; }
 h3 { display: flex; align-items: center; gap: 10px; margin: 0 0 8px; font: 600 1rem/1.3 var(--sans); }
 .num { display: inline-grid; place-items: center; flex: none; width: 24px; height: 24px; border-radius: 6px; background: var(--tint); color: var(--accent-text); font-size: 0.875rem; font-variant-numeric: tabular-nums; }
 form { display: grid; gap: 6px; }
 label { font-size: 0.875rem; font-weight: 600; }
 input { min-width: 0; width: 100%; min-height: 42px; padding: 8px 10px; font: inherit; color: var(--ink); background: var(--bg); border: 1px solid var(--line); border-radius: 8px; }
 input[aria-invalid='true'] { border-color: var(--bad); }
 .hint, small { margin: 6px 0; color: var(--muted); font-size: 0.875rem; line-height: 1.5; }
 .reason { margin: 0; color: var(--bad); font-size: 0.875rem; line-height: 1.5; }
 .reason-slot { min-height: 1.3125rem; margin: -6px 0 -12px; }
 .command { display: flex; align-items: flex-start; gap: 12px; flex-wrap: wrap; margin: 10px 0; padding: 12px; background: var(--bg); border: 1px solid var(--line); border-radius: 8px; }
 pre { flex: 1 1 260px; min-width: 0; margin: 0; white-space: pre-wrap; overflow-wrap: anywhere; font: 0.875rem/1.6 var(--mono); }
 .check { display: flex; align-items: center; gap: 8px; margin: 6px 0; font-weight: 400; }
 .check input { flex: none; width: 18px; height: 18px; min-height: 0; accent-color: var(--accent); }
 .linklike { padding: 4px 0; min-height: 32px; font: inherit; font-size: 0.875rem; color: var(--accent-text); background: none; border: 0; text-decoration: underline; cursor: pointer; text-align: left; }
 .join-status { display: flex; align-items: flex-start; gap: 12px; padding: 12px 14px; border: 1px solid var(--line); border-radius: 12px; background: var(--bg); }
 .join-status > div { display: grid; gap: 4px; min-width: 0; }
 .detail { color: var(--muted); font-size: 0.875rem; line-height: 1.5; }
 .dot { flex: none; width: 12px; height: 12px; margin-top: 4px; border-radius: 50%; background: var(--muted); }
 .dot.waiting, .dot.first_scan, .dot.idle { background: var(--muted); }
 .dot.syncing { background: var(--accent-text); }
 .dot.sync_issue { background: var(--warn); }
 .dot.connected, .dot.already_here { background: var(--warn); }
 .dot.ready { background: var(--good); }
 .dot.unknown { background: var(--bad); }
 .again { margin: -12px 0 0; }
 footer { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 10px 16px; padding: 14px 22px; border-top: 1px solid var(--line); border-radius: 0 0 16px 16px; }
 footer small { margin: 0; }
 .actions { display: flex; flex-wrap: wrap; gap: 10px; }
 @media (pointer: coarse) { .linklike { min-height: 44px; } .check { min-height: 44px; } .check input { width: 22px; height: 22px; } }
 @media (max-width: 500px) { header, .body { padding: 16px; } footer { padding: 12px 16px; } h2 { font-size: 1.35rem; } .command :global(button) { width: 100%; } }
</style>
