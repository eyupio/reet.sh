<script lang="ts">
  import Skeleton from './Skeleton.svelte'
  import Icon from './Icon.svelte'
  import { onMount } from 'svelte'
  import { getSoftwareMirror, type SoftwareMirrorStatus } from './api'
  import { shell } from './dialogShell'
  import CopyButton from './CopyButton.svelte'
  import {
    abandonSoftwareBatch,
    activeSoftwareBatch,
    applyMachineSoftware,
    createSoftwareBatch,
    fleetSoftwarePlans,
    retrySoftwareBatchMember,
    skipSoftwareBatchMember,
    softwareBatch,
    type FleetSoftwareRow,
    type SoftwareBatch,
    type SoftwareBatchAction,
  } from './terminal/api'
  import {
    batchActionButton,
    batchCanAbandon,
    batchMemberAction,
    batchMemberLabel,
    batchMemberNote,
    batchStateLabel,
    fleetSoftwareActionLabel,
    fleetSoftwareCanApply,
    fleetSoftwareCannot,
    fleetSoftwareLabel,
    fleetSoftwareGuide,
    fleetSoftwarePress,
    fleetSoftwareSummary,
    fleetSoftwareWarning,
  } from './software'

  let { onclose }: { onclose: () => void } = $props()
  const id = $props.id()
  let dialog = $state<HTMLDialogElement>()
  let confirmDialog = $state<HTMLDialogElement>()
  let batchDialog = $state<HTMLDialogElement>()
  let rows = $state<FleetSoftwareRow[]>([])
  let loading = $state(true)
  let error = $state('')
  let applying = $state('')
  let applyError = $state<Record<string, string>>({})
  let notice = $state<Record<string, string>>({})
  let confirm = $state<FleetSoftwareRow | null>(null)
  let selection = $state<string[]>([])
  let batch = $state<SoftwareBatch | null>(null)
  let batchBusy = $state(false)
  let batchError = $state('')
  let pollError = ''
  let pollTimer: ReturnType<typeof setTimeout> | undefined
  let mirror = $state<SoftwareMirrorStatus | null>(null)

  const selectedRows = $derived(
    selection
      .map((agentId) => rows.find((row) => row.agentId === agentId))
      .filter((row): row is FleetSoftwareRow => !!row),
  )
  // The machines the open question is about, in the order they will be updated. The one button and a hand-picked order both
  // end in the same question, so each has its own list here and a cancelled question leaves nothing behind.
  let confirming = $state<string[]>([])
  const confirmRows = $derived(
    confirming
      .map((agentId) => rows.find((row) => row.agentId === agentId))
      .filter((row): row is FleetSoftwareRow => !!row),
  )
  // A batch does one thing. Update (reviewed) is today's install or update per machine; rollback and remove touch only reet's
  // own copy and ask for the word to be typed, which the controller checks too.
  let batchAction = $state<SoftwareBatchAction>('update')
  let confirmingAction = $state<SoftwareBatchAction>('update')
  let typedWord = $state('')
  const canDo = (row: FleetSoftwareRow, action: SoftwareBatchAction) => action === 'update' ? fleetSoftwareCanApply(row) : !fleetSoftwareCannot(row, action)
  const offered = $derived((['update', 'rollback', 'remove'] as const).filter(action => action === 'update' || rows.some(row => canDo(row, action))))
  const confirmPress = $derived(fleetSoftwarePress(confirmRows))
  const confirmButton = $derived(confirmingAction === 'update' ? confirmPress.button : batchActionButton(confirmingAction, confirming.length))
  const confirmReady = $derived(confirmingAction === 'update' || typedWord.trim().toLowerCase() === confirmingAction)
  const batchActive = $derived(!!batch && batch.state !== 'done' && batch.state !== 'abandoned')
  // The page leads with one sentence and one button. Choosing machines, their order and one-off updates sit under Machines.
  const summary = $derived(fleetSoftwareSummary(rows, batch))
  let machinesOpen = $state(false)
  let machinesSeen = false

  async function load() {
    loading = true
    error = ''
    try {
      rows = await fleetSoftwarePlans()
      if (!offered.includes(batchAction)) batchAction = 'update'
      selection = selection.filter((agentId) => rows.some((row) => row.agentId === agentId && canDo(row, batchAction)))
      try { mirror = await getSoftwareMirror() } catch { mirror = null }
      // The dialog unmounts when closed; a batch keeps running without it.
      if (!batch) {
        try {
          batch = await activeSoftwareBatch()
          queuePoll()
        } catch { /* the batch panel just stays hidden */ }
      }
      // With nothing to press, the list is the explanation, so it starts open then.
      if (!machinesSeen) {
        machinesSeen = true
        machinesOpen = summary.state === 'blocked' || summary.state === 'attention'
      }
    } catch (caught) {
      error = caught instanceof Error ? caught.message : "Couldn't read the fleet's software plans."
    } finally {
      loading = false
    }
  }

  function toggleSelection(agentId: string) {
    if (batchActive) return
    selection = selection.includes(agentId) ? selection.filter((id) => id !== agentId) : [...selection, agentId]
  }

  function moveSelection(index: number, delta: number) {
    const to = index + delta
    if (to < 0 || to >= selection.length) return
    const next = [...selection]
    ;[next[index], next[to]] = [next[to], next[index]]
    selection = next
  }

  function chooseAction(action: SoftwareBatchAction) {
    batchAction = action
    selection = selection.filter((agentId) => rows.some((row) => row.agentId === agentId && canDo(row, action)))
  }

  // Asks once before anything starts, naming the machines in order.
  function askToStart(ids: string[], action: SoftwareBatchAction = 'update') {
    if (!ids.length) return
    batchError = ''
    typedWord = ''
    confirmingAction = action
    confirming = [...ids]
    batchDialog?.showModal()
  }

  // Starts one batch for these machines, in this order, once the question has been answered.
  async function startBatch(ids: string[], created?: () => void) {
    if (batchBusy || !ids.length || !confirmReady) return
    batchBusy = true
    batchError = ''
    const action = confirmingAction
    try {
      batch = await createSoftwareBatch(crypto.randomUUID(), 'opencode', ids, action === 'update' ? undefined : { action, confirm: typedWord.trim().toLowerCase() })
      selection = []
      batchAction = 'update'
      created?.()
      await load()
      queuePoll()
    } catch (caught) {
      batchError = caught instanceof Error ? caught.message : 'That batch did not start.'
    } finally {
      batchBusy = false
    }
  }

  function queuePoll() {
    clearTimeout(pollTimer)
    if (!batch || (batch.state !== 'pending' && batch.state !== 'running')) return
    pollTimer = setTimeout(() => {
      if (document.visibilityState === 'visible') void pollBatch()
    }, 3000)
  }

  async function pollBatch() {
    if (!batch) return
    const batchId = batch.id
    try {
      const next = await softwareBatch(batchId)
      if (!batch || batch.id !== batchId) return
      batch = next
      // A good read clears a failed read's line, never an action's.
      if (batchError === pollError) batchError = ''
      pollError = ''
    } catch (caught) {
      batchError = pollError = caught instanceof Error ? caught.message : "Couldn't read the batch."
    }
    if (batch && (batch.state === 'pending' || batch.state === 'running')) queuePoll()
    else if (batch && (batch.state === 'done' || batch.state === 'abandoned')) await load()
  }

  async function retryMember(position: number) {
    if (!batch || batchBusy) return
    batchBusy = true
    batchError = ''
    const batchId = batch.id
    try {
      const next = await retrySoftwareBatchMember(batchId, position)
      if (batch?.id === batchId) {
        batch = next
        queuePoll()
      }
    } catch (caught) {
      batchError = caught instanceof Error ? caught.message : "That machine couldn't be retried."
    } finally {
      batchBusy = false
    }
  }

  async function skipMember(position: number) {
    if (!batch || batchBusy) return
    batchBusy = true
    batchError = ''
    const batchId = batch.id
    try {
      const next = await skipSoftwareBatchMember(batchId, position)
      if (batch?.id === batchId) {
        batch = next
        queuePoll()
      }
    } catch (caught) {
      batchError = caught instanceof Error ? caught.message : "That machine couldn't be skipped."
    } finally {
      batchBusy = false
    }
  }

  async function abandon() {
    if (!batch || batchBusy || !batchCanAbandon(batch)) return
    batchBusy = true
    batchError = ''
    try {
      batch = await abandonSoftwareBatch(batch.id)
      await load()
    } catch (caught) {
      batchError = caught instanceof Error ? caught.message : "That batch couldn't be abandoned."
    } finally {
      batchBusy = false
    }
  }

  function clearBatch() {
    batch = null
    batchError = ''
    selection = []
    void load()
  }

  function wake() {
    if (document.visibilityState === 'visible' && batch && (batch.state === 'pending' || batch.state === 'running')) void pollBatch()
  }

  function openApply(row: FleetSoftwareRow) {
    if (!row.action || !fleetSoftwareCanApply(row)) return
    applyError[row.agentId] = ''
    confirm = row
    confirmDialog?.showModal()
  }

  async function applyConfirm() {
    if (!confirm || applying || !fleetSoftwareCanApply(confirm)) return
    const row = confirm
    const action = row.action
    if (!action) return
    applying = row.agentId
    applyError[row.agentId] = ''
    try {
      const answer = await applyMachineSoftware(row.agentId, 'opencode', action)
      notice[row.agentId] = `${answer.result.action === 'install' ? 'Installed' : 'Updated'} OpenCode ${answer.result.version} on ${row.host}.`
      confirmDialog?.close()
      await load()
    } catch (caught) {
      applyError[row.agentId] = caught instanceof Error ? caught.message : "That install didn't finish."
    } finally {
      applying = ''
    }
  }

  onMount(() => {
    dialog?.showModal()
    void load()
    document.addEventListener('visibilitychange', wake)
    return () => {
      clearTimeout(pollTimer)
      document.removeEventListener('visibilitychange', wake)
      if (dialog?.open) dialog.close()
    }
  })
</script>

<dialog bind:this={dialog} use:shell onclose={onclose} aria-labelledby={`${id}-title`}>
  <div class="sheet" data-shell-body>
    <header>
      <div>
        <p class="eyebrow" data-shell-aside>Software</p>
        <h2 id={`${id}-title`}>Fleet software</h2>
        <p class="lede" data-shell-aside>Keep OpenCode up to date on every machine. Under Machines you can also roll back or remove reet's copy on several at once.</p>
        {#if mirror}<p class="hint mirror-line">Artifact mirror: {mirror.enabled ? `on${mirror.cached ? ', cached' : ', not cached yet'}${mirror.preferred ? ', machines try it before the registry' : ''}` : 'off'}. Owners and admins change it in Admin.</p>{/if}
      </div>
      <button class="icon" type="button" onclick={() => dialog?.close()} aria-label="Close fleet software" data-shell-close><Icon name="x" size={18} /></button>
    </header>

    {#if loading}
      <Skeleton label="Reading the stored plans…" shape="rows" count={3} />
    {:else if error}
      <p class="error" role="alert">{error}</p>
      <button class="btn" type="button" onclick={() => void load()}>Try again</button>
    {:else}
      {#if rows.length > 0}
        <div class="overview" data-state={summary.state} role="status" aria-live="polite">
          <span class="overview-dot" aria-hidden="true"></span>
          <div class="overview-text">
            <strong>{summary.headline}</strong>
            {#if summary.detail}<span>{summary.detail}</span>{/if}
          </div>
          {#if summary.button}<button class="btn primary" type="button" disabled={batchBusy} onclick={() => askToStart(summary.ready)}>{summary.button}</button>{/if}
        </div>
        {#if summary.button}<p class="hint">Machines that aren't connected are skipped, so nothing waits on them.</p>{/if}
      {/if}

      {#if batch}
        <section class="batch" aria-live="polite" aria-label="Batch progress">
          <div class="batch-head">
            <div>
              <strong>Batch</strong>
              <small class="label">{batchStateLabel(batch.state)}</small>
            </div>
            {#if batch.state === 'done' || batch.state === 'abandoned'}
              <button class="btn" type="button" onclick={clearBatch}>Start another batch</button>
            {/if}
          </div>
          <ol class="batch-members">
            {#each batch.members as member (member.position)}
              <li data-state={member.state}>
                <span class="pos">{member.position + 1}</span>
                <div class="copy">
                  <strong>{member.host || member.agentId}</strong>
                  {#if batchMemberAction(member)}<small>{batchMemberAction(member)}</small>{/if}
                  <small class="label">{batchMemberLabel(member)}</small>
                  {#if batchMemberNote(member)}<small class="warn">{batchMemberNote(member)}</small>{/if}
                </div>
                {#if batch.state === 'stopped' && member.state === 'failed'}
                  <div class="batch-actions">
                    <button class="btn" type="button" disabled={batchBusy} onclick={() => void retryMember(member.position)}>Retry</button>
                    <button class="btn" type="button" disabled={batchBusy} onclick={() => void skipMember(member.position)}>Skip and continue</button>
                  </div>
                {/if}
              </li>
            {/each}
          </ol>
          {#if batch.state === 'stopped'}
            <div class="batch-foot">
              <p class="hint">Retry the failed machine, skip it and continue, or abandon the batch.</p>
              <button class="btn" type="button" disabled={batchBusy || !batchCanAbandon(batch)} onclick={() => void abandon()}>Abandon batch</button>
            </div>
          {/if}
          {#if batchError}<p class="error" role="alert">{batchError}</p>{/if}
        </section>
      {/if}

      <details class="machines" bind:open={machinesOpen}>
      <summary>Machines · {rows.length}</summary>
      {#if !batchActive && offered.length > 1}
        <div class="what" role="radiogroup" aria-labelledby={`${id}-what`}>
          <span class="what-title" id={`${id}-what`}>What to do</span>
          <div class="what-options">
            {#each offered as action (action)}
              <label class="what-option">
                <input type="radio" name={`${id}-action`} value={action} checked={batchAction === action} onchange={() => chooseAction(action)} />
                <span>{action === 'update' ? 'Update (reviewed)' : action === 'rollback' ? 'Roll back' : "Remove reet's copy"}</span>
              </label>
            {/each}
          </div>
          {#if batchAction === 'rollback'}<small class="hint">Only machines where reet kept an earlier version can roll back. Each goes back to the version named.</small>{/if}
          {#if batchAction === 'remove'}<small class="hint">Only reet's own copy is removed, with the versions it kept. Its settings stay, and OpenCode installed outside reet is never touched.</small>{/if}
        </div>
      {/if}
      {#if !batchActive && selection.length > 0}
        <section class="selection" aria-label="Batch order">
          <div class="batch-head">
            <strong>Batch order</strong>
            <small class="hint">One machine at a time, in this order.</small>
          </div>
          <ol class="ordered">
            {#each selectedRows as row, index (row.agentId)}
              <li>
                <span class="pos">{index + 1}</span>
                <div class="copy">
                  <strong>{row.host}</strong>
                  <small>{fleetSoftwareActionLabel(row, batchAction)}</small>
                </div>
                <div class="order-actions">
                  <button class="icon small" type="button" aria-label={`Move ${row.host} earlier`} disabled={index === 0} onclick={() => moveSelection(index, -1)}>↑</button>
                  <button class="icon small" type="button" aria-label={`Move ${row.host} later`} disabled={index === selection.length - 1} onclick={() => moveSelection(index, 1)}>↓</button>
                  <button class="btn quiet" type="button" onclick={() => toggleSelection(row.agentId)} aria-label={`Leave out ${row.host}`}>Leave out</button>
                </div>
              </li>
            {/each}
          </ol>
          <div class="batch-foot">
            <p class="hint">{selection.length} {selection.length === 1 ? 'machine' : 'machines'} reviewed. reet stops at the first failure.</p>
            <button class="btn primary" type="button" onclick={() => askToStart(selection, batchAction)}>Review batch ({selection.length})</button>
          </div>
        </section>
      {/if}

      {#if rows.length === 0}
        <p class="hint">No enrolled machines.</p>
      {:else}
        <ul class="rows">
          {#each rows as row (row.agentId)}
            {@const warning = fleetSoftwareWarning(row)}
            {@const canApply = fleetSoftwareCanApply(row)}
            {@const guide = fleetSoftwareGuide(row)}
            {@const cannot = batchAction === 'update' ? '' : fleetSoftwareCannot(row, batchAction)}
            <li data-machine={row.host} data-state={row.state}>
              {#if !batchActive && canDo(row, batchAction)}
                <label class="pick">
                  <input
                    type="checkbox"
                    checked={selection.includes(row.agentId)}
                    onchange={() => toggleSelection(row.agentId)}
                    aria-label={`Include ${row.host} in a batch`}
                  />
                </label>
              {/if}
              <div class="copy">
                <strong>{row.host}{#if row.version}{' '}<code>{row.version}</code>{/if}</strong>
                {#if batchAction !== 'update'}
                  <small class="label">{cannot ? `Can't ${batchAction === 'rollback' ? 'roll back' : 'remove'}` : fleetSoftwareActionLabel(row, batchAction)}</small>
                  {#if cannot}<small class="warn">{cannot}</small>{/if}
                {:else}
                <small class="label">{fleetSoftwareLabel(row)}</small>
                {#if guide}
                  <div class="guide" role="group" aria-label={`What to do for ${row.host}`}>
                    <strong class="guide-title">{guide.title}</strong>
                    <small><b>Why:</b> {guide.why}</small>
                    {#if guide.found}<small><b>Found:</b> {guide.found}</small>{/if}
                    {#if guide.command}
                      <div class="guide-cmd"><code>{guide.command}</code><CopyButton text={guide.command} label="Copy" compact ariaLabel={`Copy ${guide.command} for ${row.host}`} /></div>
                    {/if}
                    <small><b>Then:</b> {guide.then}</small>
                  </div>
                {:else}
                  <small>{row.sentence}</small>
                {/if}
                {#if warning}<small class="warn">{warning}</small>{/if}
                {#if notice[row.agentId]}<small class="notice-line">{notice[row.agentId]}</small>{/if}
                {#if applyError[row.agentId]}<small class="error">{applyError[row.agentId]}</small>{/if}
                {#if row.source}<small class="source">{row.source}</small>{/if}
                {/if}
              </div>
              {#if batchAction === 'update' && row.action && (row.state === 'install' || row.state === 'update')}
                <button
                  class="btn apply"
                  type="button"
                  disabled={!canApply || applying === row.agentId || batchActive}
                  onclick={() => openApply(row)}
                  aria-label={`Apply ${row.action} plan on ${row.host}`}
                >
                  {applying === row.agentId ? 'Applying…' : 'Apply plan'}
                </button>
              {/if}
            </li>
          {/each}
        </ul>
      {/if}
      </details>

      <footer>
        <p class="hint">{batchActive ? 'A batch is in progress. Finish or abandon it before starting another.' : "Under Machines you can choose what to do, which machines, in what order, or update one on its own."}</p>
        <button class="btn" type="button" onclick={() => void load()} disabled={loading}>Refresh</button>
      </footer>
    {/if}
  </div>
</dialog>

<dialog bind:this={confirmDialog} class="confirm" aria-labelledby={`${id}-confirm`} onclose={() => { confirm = null }}>
  <div class="confirm-body">
    <h2 id={`${id}-confirm`}>Apply this {confirm?.action}?</h2>
    {#if confirm}
      <p>{confirm.sentence}</p>
      <dl>
        <dt>Machine</dt><dd>{confirm.host}</dd>
        <dt>Version</dt><dd>{confirm.target || confirm.version}</dd>
        <dt>Source</dt><dd><code>{confirm.source}</code></dd>
      </dl>
      {#if fleetSoftwareWarning(confirm)}<p class="warn">{fleetSoftwareWarning(confirm)}</p>{/if}
      <p class="hint">reet downloads the artifact, verifies its recorded checksum, and only then makes it current. Only this machine's plan runs.</p>
      {#if applyError[confirm.agentId]}<p class="error">{applyError[confirm.agentId]}</p>{/if}
    {/if}
    <div class="confirm-actions">
      <button class="btn" type="button" onclick={() => confirmDialog?.close()} disabled={!!applying}>Cancel</button>
      <button class="btn primary" type="button" onclick={() => void applyConfirm()} disabled={!!applying || !confirm || !fleetSoftwareCanApply(confirm)}>{applying ? 'Applying…' : 'Apply now'}</button>
    </div>
  </div>
</dialog>

<dialog bind:this={batchDialog} class="confirm" aria-labelledby={`${id}-batch`} onclose={() => { batchError = ''; confirming = []; typedWord = '' }}>
  <div class="confirm-body">
    <h2 id={`${id}-batch`}>{confirmButton}?</h2>
    <p>{confirmingAction === 'remove' ? "reet will remove its copy of OpenCode from" : confirmingAction === 'rollback' ? 'reet will roll back OpenCode on' : ''}{confirmingAction === 'update' ? `${confirming.length} ${confirming.length === 1 ? 'machine' : 'machines'} will be applied` : ` ${confirming.length} ${confirming.length === 1 ? 'machine' : 'machines'}`} in this order, one at a time. A machine that isn't connected is skipped. reet stops at the first failure.</p>
    <ol class="ordered compact">
      {#each confirmRows as row, index (row.agentId)}
        <li>
          <span class="pos">{index + 1}</span>
          <span class="copy"><strong>{row.host}</strong><small>{fleetSoftwareActionLabel(row, confirmingAction)}</small>{#if confirmingAction === 'update' && row.source}<code>{row.source}</code>{/if}</span>
        </li>
      {/each}
    </ol>
    {#if confirmingAction === 'update'}
      <p class="hint">Each machine re-checks its own installation before it downloads anything. A machine whose installation changed since this review refuses and stops the batch.</p>
    {:else}
      {#if confirmingAction === 'remove'}
        <p class="warn">This deletes reet's own copy of OpenCode and the versions it kept on each machine. Its settings stay: configuration, history and credentials are not touched, and OpenCode installed outside reet is left alone.</p>
      {:else}
        <p class="warn">Each machine goes back to the version named above. reet verifies that kept version before it becomes current, and keeps the one it replaces so an update brings it back.</p>
      {/if}
      <p class="hint">Each machine re-checks its own installation first. A machine whose installation changed since this review refuses and stops the batch.</p>
      <label class="typed-confirm"><span>Type <code>{confirmingAction}</code> to confirm</span>
        <input bind:value={typedWord} autocomplete="off" autocapitalize="off" spellcheck="false" onkeydown={(event) => { if (event.key === 'Enter' && confirmReady && !batchBusy && confirming.length) void startBatch(confirming, () => batchDialog?.close()) }} />
      </label>
    {/if}
    {#if batchError}<p class="error" role="alert">{batchError}</p>{/if}
    <div class="confirm-actions">
      <button class="btn" type="button" onclick={() => batchDialog?.close()} disabled={batchBusy}>Cancel</button>
      <button class="btn primary" class:danger={confirmingAction !== 'update'} type="button" onclick={() => void startBatch(confirming, () => batchDialog?.close())} disabled={batchBusy || confirming.length === 0 || !confirmReady}>{batchBusy ? 'Starting…' : confirmButton}</button>
    </div>
  </div>
</dialog>

<style>
  dialog { width: min(720px, calc(100vw - 32px)); max-height: min(88vh, 820px); padding: 0; border: 1px solid var(--line); border-radius: 16px; background: var(--card); color: var(--ink); box-shadow: 0 30px 90px color-mix(in srgb, var(--ink) 28%, transparent); }
  dialog::backdrop { background: color-mix(in srgb, var(--ink) 45%, transparent); backdrop-filter: blur(2px); }
  .sheet { display: grid; gap: 18px; padding: clamp(20px, 4vw, 30px); overflow: auto; max-height: inherit; }
  header { display: flex; align-items: flex-start; justify-content: space-between; gap: 18px; }
  .eyebrow { margin: 0; color: var(--accent-text); font-size: 0.875rem; font-weight: 600; }
  h2 { margin: 5px 0 0; font: 500 clamp(1.5rem, 3vw, 2rem)/1.1 var(--serif); letter-spacing: -0.025em; }
  .lede { margin: 8px 0 0; max-width: 54ch; color: var(--muted); font-size: 0.875rem; line-height: 1.55; }
  .icon { width: 38px; height: 38px; flex: none; border: 1px solid var(--line); border-radius: 8px; background: var(--bg); color: var(--muted); font-size: 1.25rem; cursor: pointer; }
  .icon:hover { color: var(--ink); border-color: var(--muted); }
  .icon.small { width: 32px; height: 32px; font-size: 1rem; }
  .hint { margin: 0; color: var(--muted); font-size: 0.875rem; line-height: 1.5; }
  .overview { display: flex; align-items: center; gap: 16px; padding: 18px 20px; border: 1px solid var(--line); border-radius: 12px; background: var(--bg); }
  .overview-dot { flex: none; width: 12px; height: 12px; border-radius: 50%; background: var(--muted); }
  .overview[data-state='ready'] .overview-dot, .overview[data-state='working'] .overview-dot { background: var(--accent-text); }
  .overview[data-state='working'] .overview-dot { animation: overview-pulse 1.4s ease-in-out infinite; }
  .overview[data-state='current'] .overview-dot, .overview[data-state='finished'] .overview-dot { background: var(--good); }
  .overview[data-state='blocked'] .overview-dot, .overview[data-state='attention'] .overview-dot, .overview[data-state='stopped'] .overview-dot { background: var(--warn); }
  @keyframes overview-pulse { 50% { opacity: .35; } }
  @media (prefers-reduced-motion: reduce) { .overview[data-state='working'] .overview-dot { animation: none; } }
  .overview-text { flex: 1; min-width: 0; display: grid; gap: 4px; overflow-wrap: anywhere; }
  .overview-text strong { font: 500 clamp(1.15rem, 2.6vw, 1.4rem)/1.25 var(--serif); }
  .overview-text span { color: var(--muted); font-size: 0.875rem; line-height: 1.5; }
  .overview .btn { flex: none; min-height: 44px; }
  .machines > summary { cursor: pointer; padding: 6px 0; font-size: 0.9rem; font-weight: 600; font-variant-numeric: tabular-nums; }
  .machines[open] > summary { margin-bottom: 10px; }
  .machines { display: block; }
  .mirror-line { margin-top: 8px; }
  .error { margin: 0; color: var(--bad); font-size: 0.875rem; }
  .rows, .batch-members, .ordered { list-style: none; margin: 0; padding: 0; display: grid; gap: 8px; }
  .rows li, .batch-members li, .ordered li { display: flex; align-items: flex-start; gap: 12px; padding: 12px 14px; border: 1px solid var(--line); border-radius: 10px; background: var(--bg); }
  .copy { display: grid; gap: 3px; min-width: 0; flex: 1 1 auto; }
  .copy strong { font-size: 0.9rem; }
  .copy code { font-size: 0.875rem; font-variant-numeric: tabular-nums; }
  .copy small { color: var(--muted); font-size: 0.875rem; line-height: 1.5; overflow-wrap: anywhere; }
  .copy .label { color: var(--ink); font-weight: 600; }
  .copy .warn { color: var(--warn); }
  .guide { display: grid; gap: 6px; margin-top: 6px; padding: 10px 12px; border: 1px solid var(--line); border-left: 3px solid var(--warn); border-radius: 10px; }
  .guide-title { font-size: 0.95rem; }
  .guide-cmd { display: flex; align-items: center; justify-content: space-between; gap: 10px; padding: 6px 6px 6px 10px; border-radius: 8px; background: color-mix(in srgb, var(--ink) 8%, transparent); }
  .guide-cmd code { font-family: var(--mono); font-size: 0.875rem; }
  .copy .notice-line { color: var(--good); }
  .copy .source { font: 0.875rem/1.4 var(--mono, monospace); }
  .apply { flex: none; min-height: 36px; padding: 7px 12px; font-size: 0.875rem; }
  .pick { display: flex; align-items: center; padding-top: 2px; }
  .pick input { width: 18px; height: 18px; accent-color: var(--accent); cursor: pointer; }
  .batch, .selection { display: grid; gap: 10px; padding: 14px; border: 1px solid var(--line); border-radius: 12px; background: color-mix(in srgb, var(--accent) 5%, var(--bg)); }
  .batch-head { display: flex; align-items: center; justify-content: space-between; gap: 12px; flex-wrap: wrap; }
  .batch-head strong { font-size: 0.92rem; }
  .batch-head .label { color: var(--accent-text); font-weight: 600; margin-left: 8px; font-size: 0.875rem; }
  .pos { flex: none; width: 22px; height: 22px; display: grid; place-items: center; border-radius: 6px; background: var(--card); border: 1px solid var(--line); color: var(--muted); font-size: 0.875rem; font-variant-numeric: tabular-nums; }
  .batch-members li[data-state='applied'] .label { color: var(--good); }
  .batch-members li[data-state='failed'] { border-color: color-mix(in srgb, var(--bad) 45%, var(--line)); }
  .batch-members li[data-state='excluded'] { opacity: 0.8; }
  .order-actions, .batch-actions { display: flex; align-items: center; gap: 6px; flex-wrap: wrap; flex: none; }
  .batch-actions .btn { min-height: 32px; padding: 6px 10px; font-size: 0.875rem; }
  .batch-actions .btn + .btn { margin-left: 0; }
  .batch-foot { display: flex; align-items: center; justify-content: space-between; gap: 12px; flex-wrap: wrap; }
  .batch-foot .btn { flex: none; min-height: 36px; padding: 7px 12px; font-size: 0.875rem; }
  footer { display: flex; align-items: center; justify-content: space-between; gap: 12px; flex-wrap: wrap; padding-top: 14px; border-top: 1px solid var(--line); }
  footer .btn { flex: none; min-height: 36px; padding: 7px 12px; font-size: 0.875rem; }
  .confirm { width: min(520px, calc(100vw - 32px)); border-radius: 16px; }
  .confirm-body { display: grid; gap: 12px; padding: clamp(20px, 4vw, 28px); }
  .confirm h2 { margin: 0; font: 500 clamp(1.3rem, 3vw, 1.7rem)/1.15 var(--serif); letter-spacing: -0.02em; }
  .confirm p { margin: 0; color: var(--ink); font-size: 0.88rem; line-height: 1.55; }
  .confirm .warn { color: var(--warn); }
  .confirm .hint { color: var(--muted); font-size: 0.875rem; }
  .confirm dl { display: grid; grid-template-columns: auto 1fr; gap: 4px 12px; margin: 0; font-size: 0.875rem; }
  .confirm dt { color: var(--muted); }
  .confirm dd { margin: 0; overflow-wrap: anywhere; }
  .ordered.compact { gap: 4px; }
  .ordered.compact li { padding: 6px 8px; align-items: center; }
  .ordered.compact .copy { display: flex; align-items: baseline; gap: 8px; flex-wrap: wrap; }
  .confirm-actions { display: flex; justify-content: flex-end; gap: 8px; flex-wrap: wrap; }
  .confirm-actions .btn { min-height: 38px; padding: 8px 14px; }
  .confirm-actions .primary { border-color: var(--accent); background: var(--accent); color: var(--accent-ink); }
  .confirm-actions .primary.danger { border-color: var(--bad); background: var(--bad); color: var(--bg); }
  .confirm-actions .primary:disabled { opacity: 0.55; cursor: not-allowed; }
  .typed-confirm { display: grid; gap: 6px; color: var(--muted); font-size: 0.875rem; }
  .typed-confirm input { height: 38px; padding: 0 10px; border: 1px solid var(--line-deep); border-radius: 8px; background: var(--bg); color: var(--ink); font: 14px var(--mono, monospace); }
  .what { display: grid; gap: 8px; margin-bottom: 12px; }
  .what-title { font-size: 0.875rem; font-weight: 600; }
  .what-options { display: flex; flex-wrap: wrap; gap: 8px; }
  .what-option { display: inline-flex; align-items: center; gap: 8px; min-height: 36px; padding: 6px 12px; border: 1px solid var(--line); border-radius: 8px; background: var(--bg); font-size: 0.875rem; cursor: pointer; }
  .what-option:has(input:checked) { border-color: var(--accent); background: color-mix(in srgb, var(--accent) 8%, var(--bg)); }
  .what-option input { margin: 0; accent-color: var(--accent); }
  @media (max-width: 560px) {
    .overview { flex-wrap: wrap; padding: 14px; gap: 12px; }
    .overview-text { flex-basis: calc(100% - 28px); }
    .overview .btn { width: 100%; }
    .rows li, .batch-members li, .ordered li { padding: 10px 12px; flex-wrap: wrap; }
    /* The question keeps each machine's number beside its name; its details wrap inside. */
    .ordered.compact li { flex-wrap: nowrap; }
    .apply { width: 100%; }
    .order-actions, .batch-actions { width: 100%; }
  }
  @media (pointer: coarse) {
    footer .btn, .apply, .batch-actions .btn, .what-option, .typed-confirm input, .confirm-actions .btn { min-height: 44px; }
  }
</style>
