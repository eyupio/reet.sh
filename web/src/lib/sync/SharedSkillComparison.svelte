<script lang="ts">
  import { tick } from 'svelte'
  import { ApiError, req, type SkillPolicy } from '../api'
  import { agoLabel } from '../time'
  import { copyText } from '../clipboard'

  type SharedSkillMatchState = 'match' | 'different' | 'missing' | 'local' | 'unknown'
  type PreviewAction = 'candidate' | 'leave' | 'match' | 'review' | 'update'
  const accessDetails = {
    'scan-only': 'Scan-only. The machine last reported that file writes are off.',
    legacy: 'This machine last reported no sync block. This preview does not change its current sync.',
    locked: 'The machine last reported that it is locked.',
    'other-enrolment': 'Another enrolment controls writes to this home folder.',
    paused: 'Skill sync is paused for this enrolment.',
    offline: 'No recent check-in. Nothing can be confirmed for a first sync.',
    'needs-update': 'Update the connector before planning changes.',
    'needs-newer-controller': 'Update the controller before planning changes.',
    unknown: 'No sync access report for this enrolment yet.',
    'inventory-only': 'Inventory only. Permission to write has not been verified.',
  }
  const previewLabels: Record<PreviewAction, string> = {
    candidate: 'Could add', leave: 'Leave alone', match: 'Already matches', review: 'Needs review', update: 'Update available',
  }
  type Choice = { name: string; revision: string; fromRevision?: string }
  type Entry = { name: string; action: PreviewAction; path?: string; revision?: string; fromRevision?: string }
  type SharedSkillComparison = {
    state: 'compared' | 'not_reported' | 'incomplete' | 'stale' | 'paused'
    reportedAt?: number
    skills: { name: string; state: SharedSkillMatchState }[]
    core?: { version: number; count: number; access: keyof typeof accessDetails; entries: Entry[] }
    preview?: {
      machine: string
      folder: string
      access: keyof typeof accessDetails
      entries: Entry[]
    }
  }
  async function compareSharedSkillFiles(agentId: string, signal: AbortSignal): Promise<SharedSkillComparison> {
    return (await req(`/api/v2/sync/skills/compare?agentId=${encodeURIComponent(agentId)}`, { signal }, true)).json()
  }

  let { agentId, mode, canWrite = false }: { agentId: string; mode?: SkillPolicy; canWrite?: boolean } = $props()
  let refresh = $state(0)
  let comparison = $state<SharedSkillComparison>()
  let failed = $state(false)
  const labels: Record<SharedSkillMatchState, string> = {
    match: 'Matches saved version', different: 'Files differ', missing: 'Not seen in shared folder',
    local: 'Outside the current sync set', unknown: 'Could not verify version',
  }
  const unavailable = {
    not_reported: 'No comparable file report for this enrolment yet. This does not mean skills are missing.',
    incomplete: 'The last file scan was incomplete. Reet cannot confirm what matches or what is missing.',
    stale: 'The file report is out of date. Refresh after the machine reports again.',
    paused: 'Skill sync is paused for this machine. No comparison is shown.',
  }
  const exceptions = $derived(comparison?.skills.filter(skill => skill.state !== 'match') ?? [])
  const matches = $derived(comparison?.skills.filter(skill => skill.state === 'match') ?? [])
  const preview = $derived(comparison?.preview)
  const core = $derived(comparison?.core)
  const ordered = (entries: Entry[]) => [...entries].sort((a, b) => Number(a.action !== 'review') - Number(b.action !== 'review'))
  const counts = $derived(core ? (['review', 'update', 'candidate', 'match', 'leave'] as const)
    .map(action => ({ label: previewLabels[action], count: core.entries.filter(e => e.action === action).length }))
    .filter(row => row.count > 0) : [])
  type ReceiptItem = Choice & { id: string; state: string }
  type Receipt = ReceiptItem & { items?: ReceiptItem[] }
  const batchLimit = 8
  const receiptText: Record<string, string> = {
    waiting: 'Waiting for this machine.',
    claimed: 'Checking the destination folder.',
    added: 'Added. No existing files were replaced.',
    occupied: 'Skipped. A file or folder with this name already exists.',
    blocked: 'Not added. The machine could not verify permission, ownership or a current preview.',
    failed: 'The machine could not safely place this copy. Check the folder before trying again.',
    changed: 'Not added. Core or the machine report changed. Refresh the comparison.',
    expired: 'Not added. The request expired before the machine took it.',
    unconfirmed: 'No receipt from the machine. Check the folder before trying again.',
  }
  const updateText: Record<string, string> = {
    waiting: 'Waiting for this machine. Its connector must support reviewed updates.',
    claimed: 'Checking the installed files before updating.',
    updated: 'Updated. The previous folder is still on this machine.',
    'local-changed': 'Not updated. The local copy changed and was left alone.',
    occupied: 'Not updated. Another file or folder took its place.',
    'check-backup': 'Update not confirmed. Check the skill folder and local backup before retrying.',
    blocked: 'Not updated. The preview or machine permissions changed.',
    changed: 'Not updated. Refresh the comparison and review again.',
    failed: 'The update could not be safely completed.',
    expired: 'Not updated. The machine did not pick up the request in time.',
    unconfirmed: 'No receipt from the machine. Check the skill folder and local backup before retrying.',
  }
  const restoreText: Record<string, string> = {
    waiting: 'Waiting for this machine. Its connector must support reviewed restores.',
    claimed: 'Checking both folders before restoring.',
    restored: 'Restored. The copy it replaced is still on this machine.',
    'local-changed': 'Not restored. The installed copy changed and was left alone.',
    'backup-changed': 'Not restored. The previous folder is missing or is not what the update set aside. Nothing was changed.',
    occupied: 'Not restored. Another file or folder took its place.',
    'check-backup': 'Restore not confirmed. Check the skill folder and both backup folders before retrying.',
    blocked: 'Not restored. The preview or machine permissions changed.',
    changed: 'Not restored. Refresh the comparison and review again.',
    failed: 'The restore could not be safely completed.',
    expired: 'Not restored. The machine did not pick up the request in time.',
    unconfirmed: 'No receipt from the machine. Check the skill folder and both backup folders before retrying.',
  }
  type Restore = { id: string; updateId: string; name: string; revision: string; fromRevision: string; state: string }
  let restore = $state<Restore | null>()
  let restoreStatus = $state<HTMLDivElement>()
  let restoring = $state(false)
  let restoreHeading = $state<HTMLHeadingElement>()
  let restoreTrigger = $state<HTMLButtonElement>()
  let receipt = $state<Receipt | null>()
  let receiptStatus = $state<HTMLDivElement>()
  let receiptCheckFailed = $state(false)
  let chosen = $state<Choice[]>([])
  let reviewing = $state<Entry>()
  let updateHeading = $state<HTMLHeadingElement>()
  let reviewTrigger: HTMLButtonElement | undefined
  let keptLocal = $state('')
  let needsRefresh = $state(false)
  let sending = $state(false)
  let sendError = $state('')
  const activeReceipt = $derived(['waiting', 'claimed'].includes(receipt?.state ?? '') || ['waiting', 'claimed'].includes(restore?.state ?? ''))
  const candidates = $derived(core?.entries.filter(e => e.action === 'candidate') ?? [])
  const updates = $derived(core?.entries.filter(e => e.action === 'update') ?? [])
  const canUpdate = $derived(canWrite && mode === 'follow-core' && comparison?.state === 'compared' && !!comparison.reportedAt)
  const leftOut = $derived(core?.entries.filter(e => e.action !== 'candidate' && (e.action !== 'update' || !canUpdate)) ?? [])
  const receiptItems = $derived(receipt?.items ?? (receipt ? [receipt] : []))
  const updateReceipt = $derived(receiptItems.find(item => !!item.fromRevision))
  const putBack = $derived(restore?.state === 'restored' && restore.updateId === updateReceipt?.id)
  const backupPath = $derived(preview && updateReceipt && ['updated', 'check-backup', 'unconfirmed'].includes(updateReceipt.state) && !putBack
    ? `${preview.folder}/.reet-core-backups/${updateReceipt.id}/previous` : '')
  // A restore is offered only from a confirmed update that the last scan still shows installed and unedited.
  const canRestore = $derived(canUpdate && !activeReceipt && updateReceipt?.state === 'updated' && !!core?.entries.some(e =>
    e.name === updateReceipt.name && (e.action === 'match' && e.revision === updateReceipt.revision ||
      e.action === 'update' && e.fromRevision === updateReceipt.revision)))
  const shownRestore = $derived(restore && (!updateReceipt || restore.updateId === updateReceipt.id) ? restore : undefined)
  const replacedPath = $derived(preview && shownRestore && ['restored', 'check-backup', 'unconfirmed'].includes(shownRestore.state)
    ? `${preview.folder}/.reet-core-backups/${shownRestore.id}/previous` : '')
  let copiedBackup = $state<{ path: string; message: string }>()
  async function copyBackup(path: string) {
    const ok = await copyText(path)
    copiedBackup = { path, message: ok ? 'Backup path copied.' : 'Could not copy. Select and copy the path above.' }
  }
  const added = $derived(receiptItems.filter(item => item.state === 'added').length)
  const waiting = $derived(receiptItems.filter(item => item.state === 'waiting' || item.state === 'claimed').length)
  const unknown = $derived(receiptItems.filter(item => item.state === 'unconfirmed').length)
  const skipped = $derived(receiptItems.length - added - waiting - unknown)
  const canAdd = $derived(canWrite && mode === 'follow-core' && comparison?.state === 'compared' &&
    !!comparison.reportedAt && candidates.length > 0)
  function isChosen(skill: Entry) {
    return chosen.some(e => e.name === skill.name && e.revision === skill.revision)
  }
  function choose(skill: Entry, checked: boolean) {
    if (checked && skill.revision && chosen.length < batchLimit && !isChosen(skill)) {
      chosen = [...chosen, { name: skill.name, revision: skill.revision }]
    } else if (!checked) {
      chosen = chosen.filter(e => e.name !== skill.name)
    }
  }
  function refreshReview() {
    chosen = []
    reviewing = undefined
    restoring = false
    keptLocal = ''
    needsRefresh = false
    sendError = ''
    refresh++
  }
  async function reviewUpdate(skill: Entry, trigger: HTMLButtonElement) {
    if (sending || activeReceipt || needsRefresh) return
    if (reviewing?.name === skill.name) {
      reviewing = undefined
      return
    }
    reviewTrigger = trigger
    reviewing = skill
    keptLocal = ''
    sendError = ''
    await tick()
    updateHeading?.focus()
  }
  async function keepLocal() {
    keptLocal = reviewing?.name ?? ''
    reviewing = undefined
    await tick()
    reviewTrigger?.focus()
  }
  async function reviewRestore(open: boolean) {
    if (sending || !canRestore && open) return
    restoring = open
    sendError = ''
    await tick()
    if (open) restoreHeading?.focus()
    else restoreTrigger?.focus()
  }
  async function submitRestore() {
    if (!canRestore || !core || !updateReceipt?.fromRevision || sending || needsRefresh) return
    sending = true
    sendError = ''
    try {
      restore = await (await req('/api/v2/sync/skills/core-restore', {
        method: 'POST', body: JSON.stringify({ agentId, updateId: updateReceipt.id, name: updateReceipt.name,
          revision: updateReceipt.fromRevision, fromRevision: updateReceipt.revision,
          version: core.version, reportedAt: comparison?.reportedAt }),
      })).json()
      restoring = false
      await tick()
      restoreStatus?.focus()
    } catch (error) {
      if (error instanceof ApiError && error.status === 409) needsRefresh = true
      sendError = error instanceof Error ? error.message : 'Could not request this restore. Refresh the comparison.'
    } finally {
      sending = false
    }
  }
  function submitAdd() {
    if (!canAdd || !chosen.length || reviewing) return
    const choices = candidates.filter(isChosen).filter(e => !!e.revision).map(e => ({ name: e.name, revision: e.revision! }))
    if (choices.length === chosen.length) void submitChange(choices)
  }
  function submitUpdate() {
    if (!canUpdate || !reviewing?.fromRevision || !reviewing.revision) return
    const {name, revision, fromRevision} = reviewing
    if (updates.some(e => e.name === name && e.revision === revision && e.fromRevision === fromRevision)) {
      void submitChange([{name, revision, fromRevision}])
    }
  }
  async function submitChange(choices: Choice[]) {
    if (!core || sending || activeReceipt || needsRefresh) return
    sending = true
    sendError = ''
    try {
      receipt = await (await req('/api/v2/sync/skills/core-add', {
        method: 'POST', body: JSON.stringify({ agentId, choices,
          version: core.version, reportedAt: comparison?.reportedAt }),
      })).json()
      chosen = []
      reviewing = undefined
      await tick()
      receiptStatus?.focus()
    } catch (error) {
      if (error instanceof ApiError && error.status === 409) needsRefresh = true
      sendError = error instanceof Error ? error.message : 'Could not request this change. Refresh the comparison.'
    } finally {
      sending = false
    }
  }
  $effect(() => {
    const keepChecking = activeReceipt
    if (!canWrite || (mode !== 'follow-core' && !keepChecking)) return
    const id = agentId
    refresh
    const abort = new AbortController()
    async function readReceipt() {
      try {
        const [result, restoreResult] = await Promise.all(['core-add', 'core-restore'].map(async kind =>
          (await req(`/api/v2/sync/skills/${kind}?agentId=${encodeURIComponent(id)}`, { signal: abort.signal }, true)).json()))
        if (!abort.signal.aborted) {
          const live = (state?: string) => state === 'waiting' || state === 'claimed'
          if (keepChecking && (live(receipt?.state) && ['added', 'finished', 'updated', 'local-changed', 'check-backup', 'changed'].includes(result?.state) ||
            live(restore?.state) && !live(restoreResult?.state))) refreshReview()
          receipt = result
          restore = restoreResult
          receiptCheckFailed = false
        }
      } catch {
        if (!abort.signal.aborted) receiptCheckFailed = true
      }
    }
    void readReceipt()
    const timer = keepChecking ? setInterval(readReceipt, 4000) : undefined
    return () => { abort.abort(); clearInterval(timer) }
  })
  $effect(() => {
    const id = agentId
    refresh
    comparison = undefined
    failed = false
    const abort = new AbortController()
    void compareSharedSkillFiles(id, abort.signal).then(result => {
      if (!abort.signal.aborted) comparison = result
    }).catch(() => {
      if (!abort.signal.aborted) failed = true
    })
    return () => abort.abort()
  })
</script>

{#snippet skillInfo(skill: Entry, showRevision = true)}
  <span class="skill-info">
    <strong>{skill.name}</strong>
    {#if skill.path}<code>{skill.path}</code>{/if}
    {#if showRevision && skill.revision}<span>Revision <code>{skill.revision}</code></span>{/if}
  </span>
{/snippet}

{#snippet entries(list: Entry[], label: string, selectable = false)}
  <ul aria-label={label} class="plan-entries">
    {#each ordered(list) as skill (skill.name)}
      <li>
        {#if selectable && skill.action === 'candidate' && skill.revision}
          <label class="batch-choice">
            <input type="checkbox" checked={isChosen(skill)}
              disabled={sending || needsRefresh || (!isChosen(skill) && chosen.length >= batchLimit)}
              onchange={event => choose(skill, event.currentTarget.checked)} />
            {@render skillInfo(skill)}
          </label>
        {:else}
          {@render skillInfo(skill)}
        {/if}
        <span class:attention={skill.action === 'review'}>{previewLabels[skill.action]}</span>
      </li>
    {/each}
  </ul>
  {#if list.some(skill => skill.action === 'candidate')}
    <p>“Could add” is based on the last skill scan. The machine must still check that the target path is free.</p>
  {/if}
{/snippet}

<section aria-label="Compare shared skill files">
  {#if core && preview}
    <section class="core-preview" aria-label="Core preview">
      <h4>Core preview</h4>
      <p><strong>{preview.machine}</strong> · <code>{preview.folder}</code> only</p>
      <p>{mode === 'follow-core' ? 'This machine is set to Follow Core.' : 'This machine is not set to Follow Core.'} Saving the mode does not change files.</p>
      {#if receipt}
        <div class="core-add" tabindex="-1" bind:this={receiptStatus}>
          {#if updateReceipt}
            <h5>Latest update on {preview.machine}</h5>
            <p><strong>{updateReceipt.name}</strong> · <code>{updateReceipt.revision}</code></p>
            <p role="status" class="receipt-summary">{putBack ? 'Updated, then restored to the previous version.' : updateText[updateReceipt.state] ?? 'No confirmed result yet.'}</p>
            {#if backupPath}
              {#key backupPath}
                <details class="backup-guide" open={updateReceipt.state !== 'updated'}>
                  <summary>Find the previous version</summary>
                  <p>On <strong>{preview.machine}</strong>, {updateReceipt.state === 'updated' ? 'the previous folder is at:' : 'look for the previous folder at:'}</p>
                  <p><code>{backupPath}</code></p>
                  <p>Previous revision: <code>{updateReceipt.fromRevision}</code></p>
                  <button class="btn" type="button" onclick={() => void copyBackup(backupPath)}>Copy backup path</button>
                  {#if copiedBackup?.path === backupPath}<p role="status">{copiedBackup.message}</p>{/if}
                  <p>If the backup is there, copy it to a separate folder outside shared skills and compare it with the live copy. Don’t overwrite local edits.</p>
                </details>
              {/key}
            {/if}
            {#if canRestore}
              <button type="button" class="review-link" disabled={sending || needsRefresh} aria-expanded={restoring} bind:this={restoreTrigger}
                onclick={() => void reviewRestore(!restoring)}>{restoring ? 'Close review' : 'Restore previous version'}</button>
              {#if restoring}
                <form class="update-review" onsubmit={event => { event.preventDefault(); void submitRestore() }}>
                  <h5 tabindex="-1" bind:this={restoreHeading}>Restore {updateReceipt.name} on {preview.machine}</h5>
                  <dl>
                    <div><dt>Machine</dt><dd>{preview.machine}</dd></div>
                    <div><dt>Folder</dt><dd><code>{preview.folder}/{updateReceipt.name}</code></dd></div>
                    <div><dt>Installed now</dt><dd><code>{updateReceipt.revision}</code></dd></div>
                    <div><dt>Restores</dt><dd><code>{updateReceipt.fromRevision}</code></dd></div>
                  </dl>
                  <p>Reet rechecks both folders for edits, then moves the installed copy to a new folder under <code>{preview.folder}/.reet-core-backups</code> and puts the previous folder back. The receipt names where the installed copy went.</p>
                  <p>This changes this installation only. Core stays pinned to <code>{updateReceipt.revision}</code>, and an agent that is already running keeps what it loaded.</p>
                  <div class="update-buttons">
                    <button class="btn primary" type="submit" disabled={sending || needsRefresh}>{sending ? 'Confirming…' : 'Confirm restore'}</button>
                    <button class="btn" type="button" disabled={sending} onclick={() => void reviewRestore(false)}>Leave it</button>
                  </div>
                  {#if sendError}<p role="alert">{sendError}</p>{/if}
                  {#if needsRefresh}<button type="button" onclick={refreshReview}>Refresh and review again</button>{/if}
                </form>
              {/if}
            {/if}
            {#if receiptCheckFailed}<p>Could not refresh this result. Showing the last known status.</p>{/if}
          {:else}
          <h5>Latest additions on {preview.machine}</h5>
          <p role="status" class="receipt-summary">
            {added} added · {skipped} not added{waiting ? ` · ${waiting} pending` : ''}{unknown ? ` · ${unknown} unconfirmed` : ''}
          </p>
          {#if receiptCheckFailed}<p>Could not refresh these results. Showing the last known status.</p>{/if}
          <ul class="plan-entries" aria-label="Addition results">
            {#each receiptItems as item (item.id)}
              <li>
                <span class="skill-info"><strong>{item.name}</strong><span>Revision <code>{item.revision}</code></span></span>
                <span class="receipt-detail">{receiptText[item.state] ?? 'No confirmed result yet.'}</span>
              </li>
            {/each}
          </ul>
          {/if}
        </div>
      {/if}
      {#if shownRestore}
        <div class="core-add" tabindex="-1" bind:this={restoreStatus}>
          <h5>Latest restore on {preview.machine}</h5>
          <p><strong>{shownRestore.name}</strong> · <code>{shownRestore.revision}</code></p>
          <p role="status" class="receipt-summary">{restoreText[shownRestore.state] ?? 'No confirmed result yet.'}</p>
          {#if replacedPath}
            {#key replacedPath}
              <details class="backup-guide" open={shownRestore.state !== 'restored'}>
                <summary>Find the copy it replaced</summary>
                <p>On <strong>{preview.machine}</strong>, {shownRestore.state === 'restored' ? 'the replaced folder is at:' : 'look for the replaced folder at:'}</p>
                <p><code>{replacedPath}</code></p>
                <p>Replaced revision: <code>{shownRestore.fromRevision}</code></p>
                <button class="btn" type="button" onclick={() => void copyBackup(replacedPath)}>Copy replaced path</button>
                {#if copiedBackup?.path === replacedPath}<p role="status">{copiedBackup.message}</p>{/if}
                <p>Core still pins that revision. Review the update again to return to it.</p>
              </details>
            {/key}
          {/if}
        </div>
      {/if}
      {#if receiptCheckFailed && !receipt}<p>Could not check for earlier Core changes.</p>{/if}
      {#if core.count === 0}
        <p>Core is empty. <a href="/skills?core=1">Choose Core skills</a>.</p>
      {:else}
        <p>{core.count} {core.count === 1 ? 'saved skill' : 'saved skills'} · <a href="/skills?core=1">View Core skills</a></p>
        {#if comparison?.state !== 'compared'}
          <p>No file actions can be previewed without a complete, recent scan.</p>
        {:else}
          <p>{accessDetails[core.access]}</p>
          {#if counts.length}
            <ul class="totals" aria-label="Core preview summary">
              {#each counts as row (row.label)}<li><strong>{row.count}</strong> {row.label.toLowerCase()}</li>{/each}
            </ul>
          {/if}
          {#if canUpdate && updates.length && !activeReceipt}
            <div class="core-add">
              <h5>Updates you can review</h5>
              <p>Only copies that still match what Reet installed can be updated.</p>
              <ul class="plan-entries" aria-label="Core updates">
                {#each updates as skill (skill.name)}
                  <li>
                    {@render skillInfo(skill, false)}
                    <button type="button" class="review-link" disabled={sending || needsRefresh} aria-expanded={reviewing?.name === skill.name}
                      aria-label={`${reviewing?.name === skill.name ? 'Close review' : 'Review update'} for ${skill.name}`}
                      onclick={event => void reviewUpdate(skill, event.currentTarget)}>{reviewing?.name === skill.name ? 'Close review' : 'Review update'}</button>
                    {#if reviewing?.name === skill.name}
                      <form class="update-review" onsubmit={event => { event.preventDefault(); submitUpdate() }}>
                        <h5 tabindex="-1" bind:this={updateHeading}>Update {skill.name} on {preview.machine}</h5>
                        <dl>
                          <div><dt>Last installed by Reet</dt><dd><code>{skill.fromRevision}</code></dd></div>
                          <div><dt>Pinned in Core</dt><dd><code>{skill.revision}</code></dd></div>
                        </dl>
                        <p>Reet rechecks for local edits and keeps the previous folder before installing. Only files in the pinned revision will be active.</p>
                        <div class="update-buttons">
                          <button class="btn primary" type="submit" disabled={sending || needsRefresh}>{sending ? 'Confirming…' : 'Confirm update'}</button>
                          <button class="btn" type="button" disabled={sending} onclick={() => void keepLocal()}>Keep local</button>
                        </div>
                        {#if sendError}<p role="alert">{sendError}</p>{/if}
                        {#if needsRefresh}<button type="button" onclick={refreshReview}>Refresh and review again</button>{/if}
                      </form>
                    {/if}
                  </li>
                {/each}
              </ul>
              {#if keptLocal}<p role="status">{keptLocal} left unchanged.</p>{/if}
            </div>
          {/if}
          {#if canAdd && !activeReceipt}
            <form class="core-add" onsubmit={event => { event.preventDefault(); void submitAdd() }}>
              <fieldset>
                <legend>Choose skills to add</legend>
                <p>Only missing skills can be selected. Local edits stay as they are.</p>
                {@render entries(candidates, 'Core skills to add', true)}
              </fieldset>
              <div class="batch-actions">
                <p role="status"><strong>{chosen.length} selected</strong> · up to {batchLimit} per batch</p>
                <p>On <strong>{preview.machine}</strong> only. Requires local skill writes. No replacements, removals or automatic updates.</p>
                <button class="btn primary" disabled={!chosen.length || sending || needsRefresh || !!reviewing} type="submit">
                  {sending ? 'Confirming…' : chosen.length ? `Confirm ${chosen.length} ${chosen.length === 1 ? 'addition' : 'additions'}` : 'Confirm additions'}
                </button>
                {#if sendError && !reviewing}<p role="alert">{sendError}</p>{/if}
                {#if needsRefresh && !reviewing}<button type="button" onclick={refreshReview}>Refresh and review again</button>{/if}
              </div>
            </form>
            {#if leftOut.length}
              <details>
                <summary>{leftOut.length} {leftOut.length === 1 ? 'skill' : 'skills'} outside this batch</summary>
                {@render entries(leftOut, 'Core skills outside this batch')}
              </details>
            {/if}
          {:else}
            {@render entries(canUpdate && !activeReceipt ? core.entries.filter(e => e.action !== 'update') : core.entries, 'Core skill actions')}
          {/if}
        {/if}
      {/if}
    </section>
  {/if}

  <div class="head">
    <div><h4>Compared with saved Active skills</h4><p>Shared home folder only. This check does not change or back up files.</p></div>
    <button type="button" onclick={refreshReview}>Refresh comparison</button>
  </div>
  {#if failed}
    <p role="alert">Could not load this comparison. Try refreshing it.</p>
  {:else if !comparison}
    <p role="status">Reading the last file report…</p>
  {:else if comparison.state !== 'compared'}
    <p role="status">{unavailable[comparison.state]}</p>
  {:else}
    <p class="label">At the last file report{comparison.reportedAt ? ` (${agoLabel(comparison.reportedAt)})` : ''}</p>
    {#if exceptions.length}
      <ul class="versions">
        {#each exceptions as skill (skill.name)}
          <li><strong>{skill.name}</strong><span>{labels[skill.state]}</span></li>
        {/each}
      </ul>
    {/if}
    {#if matches.length}
      <details>
        <summary>{matches.length} {matches.length === 1 ? 'skill matches' : 'skills match'} the saved version</summary>
        <ul>{#each matches as skill (skill.name)}<li>{skill.name}</li>{/each}</ul>
      </details>
    {/if}
    {#if !comparison.skills.length}<p>No skills in this comparison.</p>{/if}
  {/if}
  {#if preview && !core}
    <details class="first-sync">
      <summary>Preview a first sync</summary>
      <div class="plan">
        <div class="target">
          <h5>{preview.machine}</h5>
          <p><code>{preview.folder}</code> only</p>
        </div>
        <p>{accessDetails[preview.access]}</p>
        <p>This illustrates a first sync using saved Active skills, not a configured Core set. It queues nothing and would not remove or replace any files.</p>
        {#if comparison?.state !== 'compared'}
          <p>No file actions can be previewed until there is a complete, recent report for this folder.</p>
        {:else if preview.entries.length}
          {@render entries(preview.entries, 'Previewed skill actions')}
        {:else}
          <p>No saved or local skills to preview in this folder.</p>
        {/if}
      </div>
    </details>
  {/if}
</section>

<style>
  section { grid-column: 1 / -1; min-width: 0; padding-bottom: 14px; border-bottom: 1px solid var(--line); }
  .core-preview { display: grid; gap: 6px; max-width: 48rem; margin-bottom: 12px; overflow-wrap: anywhere; }
  .core-preview h4 { margin: 0; }
  .core-add { display: grid; gap: 8px; border-top: 1px solid var(--line); padding: 12px 0 4px; }
  .core-add h5 { font-size: 0.9375rem; margin: 0; }
  fieldset { display: grid; gap: 8px; min-inline-size: 0; margin: 0; padding: 0; border: 0; }
  legend { color: var(--ink); font-weight: 600; padding: 0; }
  .batch-choice { display: flex; gap: 10px; align-items: start; min-height: 44px; cursor: pointer; }
  .batch-choice input { margin: 3px 0 0; flex: 0 0 auto; accent-color: var(--accent); }
  .batch-actions { display: grid; gap: 6px; border-top: 1px solid var(--line); padding-top: 10px; }
  .batch-actions button { justify-self: start; }
  .receipt-summary { color: var(--ink); font-variant-numeric: tabular-nums; }
  .backup-guide summary { min-height: 44px; padding-block: 11px; cursor: pointer; }
  .backup-guide p, .backup-guide .btn { margin-bottom: 6px; }
  .receipt-detail { max-width: 24ch; }
  @media (max-width: 650px) { .receipt-detail { max-width: none; } }
  .core-add .btn { justify-self: start; text-decoration: none; min-height: 44px; padding-inline: 12px; }
  .review-link { justify-self: start; min-height: 44px; }
  .update-review { grid-column: 1 / -1; display: grid; gap: 10px; padding: 12px 0 4px; }
  .update-review dl { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(12rem, 100%), 1fr)); gap: 8px 16px; margin: 0; }
  .update-review dt { color: var(--ink); font-weight: 600; }
  .update-review dd { margin: 2px 0 0; }
  .update-buttons { display: flex; flex-wrap: wrap; gap: 8px; }
  .totals { display: flex; flex-wrap: wrap; gap: 4px 14px; border-bottom: 1px solid var(--line); padding-bottom: 5px; list-style: none; margin: 2px 0; padding-inline: 0; }
  .totals strong { font-variant-numeric: tabular-nums; }
  @media (pointer: coarse) { .core-preview a { display: inline-flex; min-height: 44px; align-items: center; } }
  .head { display: flex; justify-content: space-between; align-items: start; gap: 8px 16px; flex-wrap: wrap; margin-bottom: 8px; }
  h4, p { margin: 0; }
  h4 { font-size: 0.9375rem; margin-bottom: 3px; }
  p, li { font-size: 0.875rem; line-height: 1.45; color: var(--muted); }
  .label, strong { color: var(--ink); }
  .label { font-weight: 600; }
  .versions { max-width: 48rem; list-style: none; margin: 6px 0; padding: 0; }
  .versions li { display: grid; grid-template-columns: minmax(0, 2fr) minmax(0, 3fr); gap: 2px 16px; border-top: 1px solid var(--line); padding: 6px 0; }
  summary, button { color: var(--accent-text); cursor: pointer; }
  summary { padding: 8px 0; }
  button { font: inherit; font-size: 0.875rem; text-decoration: underline; text-underline-offset: 2px; background: none; border: 0; padding: 0; }
  .first-sync { margin-top: 6px; border-top: 1px solid var(--line); }
  .plan { display: grid; gap: 8px; max-width: 48rem; padding: 4px 0 10px; overflow-wrap: anywhere; }
  .plan h5 { margin: 0 0 2px; font-size: 0.9375rem; }
  .plan-entries { margin: 0; padding: 0; list-style: none; }
  .plan-entries li { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 3px 16px; border-top: 1px solid var(--line); padding: 8px 0; }
  .skill-info { display: grid; min-width: 0; gap: 2px; }
  .plan-entries .attention { color: var(--ink); font-weight: 600; }
  @media (max-width: 650px) { .versions li, .plan-entries li { grid-template-columns: minmax(0, 1fr); } }
  @media (pointer: coarse) { summary, button { min-height: 44px; } }
</style>
