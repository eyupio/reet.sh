<script lang="ts">
  import Skeleton from './Skeleton.svelte'
  import { onMount } from 'svelte'
  import {
    deleteSetupProfile, getSetupProfile, listSetupProfiles, renameSetupProfile, updateSetupProfileOverrides,
    type SetupProfileOverrides, type SetupProfileRecord, type SetupProfileRevision, type SetupProfileSummary,
  } from './api'
  import ConfirmDialog from './ConfirmDialog.svelte'
  import CollectionPanel from './CollectionPanel.svelte'
  import PageHeader from './PageHeader.svelte'
  import CopyButton from './CopyButton.svelte'
  import FleetSetup from './FleetSetup.svelte'
  import { activeFleetSetupBatch, deleteSavedFleetSetup, fleetSetupBatches, offerSavedFleetSetup, reviewSavedFleetSetup, savedFleetSetups, type FleetSetupBatch, type SavedFleetSetup } from './terminal/api'
  import { OFFER_TO_NEW_MACHINES, SAVED_KEPT, deleteSavedQuestion, newMachineLine, savedFilesLabel, savedSetupLine, savedSetupReviewRequest, setupBatchSummary, setupErrorMessage } from './fleetSetup'
  import { setupContents, compareSetups, shellQuote } from './setupProfiles'
  import { formatWhen } from './time'

  let {
    canWrite = true,
    accounts = false,
    timeZone = '',
    dateFormat = 'locale',
    onerror,
  }: { canWrite?: boolean; accounts?: boolean; timeZone?: string; dateFormat?: string; onerror?: (e: unknown) => void } = $props()

  let profiles = $state<SetupProfileSummary[]>([])
  let selected = $state<SetupProfileRecord | null>(null)
  let loading = $state(true)
  let busy = $state('')
  let error = $state('')
  let deleteFor = $state<SetupProfileSummary | null>(null)
  let renaming = $state(false)
  let renameName = $state('')
  let editingOverrides = $state(false)
  let excludedKinds = $state<string[]>([])
  let excludedSources = $state('')
  const overrideKinds = ['settings', 'mcp', 'instructions', 'skills', 'memory']

  let query = $state('')
  let selectedRevision = $state(0)
  let scopeMachine = $state(''), scopeProject = $state(''), creating = $state(false)
  let showAllRevisions = $state(false)
  const revisionLimit = 6
  const newest = $derived(selected?.revisions.at(-1) ?? null)
  const searchedProfiles = $derived(profiles.filter((profile) => !query.trim() || profile.name.toLowerCase().includes(query.trim().toLowerCase())))
  const profileCount = $derived(profiles.length === 0 ? 'No setups' : searchedProfiles.length === profiles.length ? `${profiles.length} ${profiles.length === 1 ? 'setup' : 'setups'}` : `${searchedProfiles.length} of ${profiles.length} setups`)
  const visibleRevisions = $derived(selected ? (showAllRevisions ? selected.revisions : selected.revisions.slice(-revisionLimit)) : [])
  const latest = $derived(selected?.revisions.find(revision => revision.revision === selectedRevision) ?? newest)
  const contents = $derived(setupContents(latest, scopeMachine, scopeProject))
  const previous = $derived(selected?.revisions.find(revision => revision.revision === (latest?.revision ?? 0) - 1))
  const changes = $derived(latest ? compareSetups(previous, latest, scopeMachine, scopeProject) : null)
  const profileArg = $derived(selected ? shellQuote(selected.name) : "'work'")
  const restoreCommand = $derived(`reet setup restore --profile ${profileArg} --revision ${latest?.revision ?? 1}${scopeMachine ? ` --machine ${shellQuote(scopeMachine)}` : ''}${scopeProject ? ` --project ${shellQuote(scopeProject)}` : ''}`)
  const verifyCommand = $derived(restoreCommand.replace(' setup restore ', ' setup verify '))
  const pullCommand = $derived(`reet setup profile pull ${profileArg} --server ${shellQuote(location.origin)}`)
  const fetchCommand = $derived(`reet setup fetch --s3 --profile ${profileArg} --revision ${latest?.revision ?? 1}`)
  const hasPreview = $derived((latest?.preview?.schema_version ?? 0) > 0)
  const componentCount = $derived.by(() => {
    if (!latest?.preview?.agents) return 0
    return latest.preview.agents.reduce((n, agent) => n + (agent.components?.length ?? 0), 0)
  })
  const omissionCount = $derived.by(() => {
    if (!latest?.preview?.agents) return 0
    return latest.preview.agents.reduce((n, agent) => n + (agent.omitted?.length ?? 0), 0)
  })
  const unavailable = $derived((latest?.preview?.classes ?? []).filter((item) => item.selection !== 'include'))
  const skillCount = $derived(latest?.preview?.skills?.length ?? 0)
  const memoryCount = $derived(latest?.preview?.memories?.length ?? 0)
  const storedAgents = $derived((latest?.preview?.agents ?? []).filter((agent) => (agent.components?.length ?? 0) > 0))
  const emptyAgents = $derived((latest?.preview?.agents ?? []).filter((agent) => (agent.components?.length ?? 0) === 0))

  let copyOpen = $state(false)
  // The saved setup the copy dialog starts from, or none to start from a machine.
  let copySaved = $state('')
  // The machines the dialog reviews and ticks, or none for every machine.
  let copyTo = $state<string[] | undefined>(undefined)
  // The saved setup being compared with every machine now.
  let comparing = $state('')
  // The recent copy the dialog opens on, or none.
  let copyBatch = $state('')
  let copyRunning = $state(false)
  let recent = $state<FleetSetupBatch[]>([])
  let recentError = $state('')
  let saved = $state<SavedFleetSetup[]>([])
  let deleteSaved = $state<SavedFleetSetup | null>(null)
  let savedError = $state('')
  let savedNotice = $state('')

  async function loadSaved() {
    // Saved setups and copies live on the accounts-only fleet routes.
    if (!canWrite || !accounts) return
    try {
      saved = await savedFleetSetups()
      savedError = ''
    } catch (e) {
      savedError = setupErrorMessage(e, "Couldn't read your saved setups.")
    }
  }

  async function loadRecent() {
    if (!canWrite || !accounts) return
    try {
      recent = await fleetSetupBatches()
      recentError = ''
    } catch (e) {
      recentError = setupErrorMessage(e, "Couldn't read your recent copies.")
    }
  }

  async function offerToNew(item: SavedFleetSetup, on: boolean) {
    savedNotice = ''
    try {
      await offerSavedFleetSetup(item.id, on)
      savedError = ''
    } catch (e) {
      savedError = setupErrorMessage(e, "Couldn't change whether that setup is offered to new machines.")
    }
    await loadSaved()
  }

  // Asking each machine for its plan writes nothing; the controller remembers how each stood.
  async function compareSaved(id: string) {
    if (comparing) return
    comparing = id
    savedNotice = ''
    try {
      await reviewSavedFleetSetup(id)
      savedError = ''
    } catch (e) {
      savedError = setupErrorMessage(e, "That saved setup couldn't be compared with your machines.")
    } finally {
      comparing = ''
    }
    await loadSaved()
  }

  // A copy made from a saved setup has changed some machines, so compare again once it is over.
  async function closedCopy(copied: boolean) {
    const from = copySaved
    copyOpen = false
    copyBatch = ''
    copyRunning = false
    try { copyRunning = !!(await activeFleetSetupBatch()) } catch { /* the page just does not offer it */ }
    if (copied && from && !copyRunning) {
      try { await reviewSavedFleetSetup(from) } catch { /* the last comparison stays */ }
    }
    await loadSaved()
    await loadRecent()
  }

  async function removeSaved() {
    const target = deleteSaved
    deleteSaved = null
    if (!target) return
    savedNotice = ''
    try {
      await deleteSavedFleetSetup(target.id)
      savedNotice = `Deleted the saved setup ${target.name}.`
      savedError = ''
    } catch (e) {
      savedError = setupErrorMessage(e, "That saved setup couldn't be deleted.")
    }
    await loadSaved()
  }

  onMount(() => {
    void load()
    void loadSaved()
    void loadRecent()
    // /setups?saved=<id>&to=<agentId> (the Add a machine dialog's link) opens the review of that saved setup with that machine ticked.
    const asked = canWrite && accounts ? savedSetupReviewRequest(location.search) : undefined
    if (asked) {
      copySaved = asked.saved; copyTo = asked.to; copyOpen = true
      history.replaceState(history.state, '', location.pathname + location.hash)
    }
    // A copy that is still waiting, running or stopped is offered again here, as Fleet software does for its batch.
    if (canWrite && accounts) activeFleetSetupBatch().then((batch) => { copyRunning = !!batch }).catch(() => {})
  })

  async function load() {
    loading = true
    try {
      const result = await listSetupProfiles()
      profiles = result.profiles ?? []
      error = ''
      if (selected && !profiles.some((profile) => profile.name === selected?.name)) selected = null
      if (!selected && profiles.length > 0) await choose(profiles[0].name)
    } catch (e) {
      error = e instanceof Error ? e.message : String(e)
      onerror?.(e)
    } finally {
      loading = false
    }
  }

  async function choose(name: string) {
    busy = name
    renaming = false
    editingOverrides = false
    showAllRevisions = false
    selectedRevision = 0; scopeMachine = ''; scopeProject = ''
    try {
      selected = await getSetupProfile(name)
      error = ''
    } catch (e) {
      error = e instanceof Error ? e.message : String(e)
      onerror?.(e)
    } finally {
      busy = ''
    }
  }

  function startRename() {
    if (!selected) return
    renameName = selected.name
    renaming = true
  }

  function startOverrides() {
    if (!newest) return
    const overrides = newest.overrides ?? {}
    excludedKinds = [...(overrides.exclude_kinds ?? [])]
    excludedSources = (overrides.exclude_sources ?? []).join('\n')
    editingOverrides = true
  }

  async function saveOverrides() {
    if (!selected || !latest) return
    const previous = newest?.overrides ?? {}
    const sources = excludedSources.split('\n').map((value) => value.trim()).filter(Boolean)
    const overrides: SetupProfileOverrides = { ...previous, exclude_kinds: excludedKinds, exclude_sources: sources }
    if (excludedKinds.length === 0) delete overrides.exclude_kinds
    if (sources.length === 0) delete overrides.exclude_sources
    busy = selected.name
    try {
      const updated = await updateSetupProfileOverrides(selected.name, overrides, newest?.revision)
      const result = await listSetupProfiles()
      profiles = result.profiles ?? []
      selected = updated
      selectedRevision = 0
      showAllRevisions = false
      editingOverrides = false
      error = ''
    } catch (e) {
      error = e instanceof Error ? e.message : String(e)
      onerror?.(e)
    } finally {
      busy = ''
    }
  }

  async function renameProfile() {
    if (!selected) return
    const oldName = selected.name
    const newName = renameName.trim()
    if (!newName || newName === oldName) {
      renaming = false
      return
    }
    busy = oldName
    try {
      const updated = await renameSetupProfile(oldName, newName, newest?.revision)
      const result = await listSetupProfiles()
      profiles = result.profiles ?? []
      selected = updated
      selectedRevision = 0
      showAllRevisions = false
      renaming = false
      error = ''
    } catch (e) {
      error = e instanceof Error ? e.message : String(e)
      onerror?.(e)
    } finally {
      busy = ''
    }
  }

  async function remove() {
    if (!deleteFor) return
    const name = deleteFor.name
    deleteFor = null
    busy = name
    try {
      await deleteSetupProfile(name)
      deleteFor = null
      selected = null
      await load()
    } catch (e) {
      error = e instanceof Error ? e.message : String(e)
      onerror?.(e)
    } finally {
      busy = ''
    }
  }

  function toggleRevisionHistory() {
    if (!selected) return
    showAllRevisions = !showAllRevisions
    if (!showAllRevisions && !selected.revisions.slice(-revisionLimit).some((revision) => revision.revision === selectedRevision)) selectedRevision = 0
  }
  function stamp(value: number): string {
    if (!value) return ''
    return formatWhen(value, timeZone, dateFormat)
  }

  function updated(value: number): string {
    if (!value) return 'Updated unknown'
    const age = Math.max(0, Date.now() - value)
    const minutes = Math.floor(age / 60_000)
    if (minutes < 1) return 'Updated just now'
    if (minutes < 60) return `Updated ${minutes} min ago`
    const hours = Math.floor(minutes / 60)
    if (hours < 24) return `Updated ${hours} ${hours === 1 ? 'hour' : 'hours'} ago`
    const days = Math.floor(hours / 24)
    if (days < 30) return `Updated ${days} ${days === 1 ? 'day' : 'days'} ago`
    return `Updated ${formatWhen(value, timeZone, dateFormat)}`
  }

  function when(value: string): string {
    if (!value) return ''
    const parsed = new Date(value)
    return Number.isNaN(parsed.getTime()) ? '' : formatWhen(parsed.getTime(), timeZone, dateFormat)
  }

  function kindLabel(kind: string): string {
    return ({ settings: 'Agent settings', mcp: 'MCP servers', instructions: 'Instructions', skills: 'Skills', credentials: 'Credential references', behavior: 'Rules and commands', memory: 'Memory', history: 'History', hooks: 'Hooks', caches: 'Caches' } as Record<string, string>)[kind] ?? kind
  }

  function revisionSummary(revision: SetupProfileRevision): string {
    const components = revision.preview?.agents?.reduce((n, agent) => n + (agent.components?.length ?? 0), 0) ?? 0
    const skills = revision.preview?.skills?.length ?? 0
    return skills > 0 ? `${components} components, ${skills} skills` : `${components} components`
  }
</script>

<PageHeader
  title="Setups"
  lede="Keep a portable record of your agent settings and supported memory; your skills come from your library. Review coverage before restoring on another machine."
>
 {#snippet actions()}{#if canWrite}{#if accounts}<button class="btn" type="button" onclick={() => { copySaved = ''; copyTo = undefined; copyBatch = ''; copyOpen = true }}>Copy to other machines</button>{/if}<button class="btn primary" onclick={() => creating = !creating} aria-expanded={creating}>Create a setup</button>{/if}{/snippet}
</PageHeader>
{#if canWrite && !accounts}<p class="muted">Copying a setup to other machines needs an account.</p>{/if}
{#if copyRunning && !copyOpen}<p class="notice"><span role="status">A setup copy is in progress.</span> <button class="btn quiet" type="button" onclick={() => { copySaved = ''; copyTo = undefined; copyBatch = ''; copyOpen = true }}>Open it</button></p>{/if}
{#if copyOpen}<FleetSetup {timeZone} {dateFormat} saved={copySaved} to={copyTo} open={copyBatch} onclose={(copied) => void closedCopy(!!copied)} />{/if}
{#if creating}
 <section class="empty-state"><h2>Create a setup locally</h2><p>Run the wizard on the machine you want to capture. It creates an encrypted snapshot, saves a named profile and offers to sync its metadata here.</p><pre><code>reet setup profile</code></pre><CopyButton text="reet setup profile" label="Copy wizard command" /><p>The snapshot stays on that machine. The wizard offers to upload it when S3 is set up there; later, run reet setup remote put SNAPSHOT. Keep its passphrase somewhere you can recover independently.</p><a class="btn quiet" href="/machines#connect-machine">Install or connect the CLI →</a></section>
{/if}

{#if canWrite && (saved.length > 0 || savedError || savedNotice)}
  <section class="saved" aria-label="Saved setups">
    <h2 class="saved-title">Saved setups</h2>
    {#if savedError}<p class="notice bad" role="alert">{savedError}</p>{/if}
    {#if savedNotice}<p class="muted small" role="status">{savedNotice}</p>{/if}
    {#if saved.length > 0}
      <ul class="saved-list">
        {#each saved as item (item.id)}
          <li data-saved={item.name}>
            <div class="saved-text">
              <span class="name">{item.name}</span>
              <span class="muted small">Read from {item.sourceHost} on <time datetime={new Date(item.readAt).toISOString()}>{formatWhen(item.readAt, timeZone, dateFormat)}</time></span>
              <span class="muted small">{savedFilesLabel(item.items.length)}</span>
              <span class="muted small" data-saved-line>{savedSetupLine(item)}</span>
              {#each (item.machines ?? []).filter((machine) => machine.state === 'differs') as machine (machine.agentId)}
                <span class="saved-differs small">{machine.host} <button class="btn quiet" type="button" onclick={() => { copySaved = item.id; copyTo = [machine.agentId]; copyBatch = ''; copyOpen = true }}>Review and copy<span class="sr-only"> to {machine.host} from {item.name}</span></button></span>
              {/each}
              <label class="saved-offer small"><input type="checkbox" checked={item.forNewMachines} onchange={(event) => void offerToNew(item, event.currentTarget.checked)} /> {OFFER_TO_NEW_MACHINES}<span class="sr-only"> ({item.name})</span></label>
              {#each (item.forNewMachines ? (item.newMachines ?? []) : []) as machine (machine.agentId)}
                <span class="saved-differs small" data-new-machine={machine.host}>{newMachineLine(machine.host)} <button class="btn quiet" type="button" onclick={() => { copySaved = item.id; copyTo = [machine.agentId]; copyBatch = ''; copyOpen = true }}>Review and copy<span class="sr-only"> to {machine.host} from {item.name}</span></button></span>
              {/each}
            </div>
            <div class="saved-actions">
              <button class="btn" type="button" disabled={comparing !== ''} aria-busy={comparing === item.id} onclick={() => void compareSaved(item.id)}>{comparing === item.id ? 'Comparing…' : 'Compare with machines'}<span class="sr-only"> with {item.name}</span></button>
              <button class="btn" type="button" onclick={() => { copySaved = item.id; copyTo = undefined; copyBatch = ''; copyOpen = true }}>Copy to machines<span class="sr-only"> from {item.name}</span></button>
              <button class="btn quiet" type="button" onclick={() => { savedNotice = ''; deleteSaved = item }}>Delete<span class="sr-only"> {item.name}</span></button>
            </div>
          </li>
        {/each}
      </ul>
      <p class="muted small">{SAVED_KEPT}</p>
    {/if}
  </section>
{/if}

{#if canWrite && (recent.length > 0 || recentError)}
  <section class="saved" aria-label="Recent copies">
    <h2 class="saved-title">Recent copies</h2>
    {#if recentError}<p class="notice bad" role="alert">{recentError}</p>{/if}
    {#if recent.length > 0}
      <ul class="saved-list">
        {#each recent as batch (batch.id)}
          {@const summary = setupBatchSummary(batch)}
          <li data-recent={batch.id}>
            <div class="saved-text">
              <span class="name">From {batch.sourceHost}, <time datetime={new Date(batch.createdAt).toISOString()}>{formatWhen(batch.createdAt, timeZone, dateFormat)}</time></span>
              <span class="muted small" data-recent-line>{summary.headline}</span>
            </div>
            <div class="saved-actions">
              <button class="btn" type="button" onclick={() => { copySaved = ''; copyTo = undefined; copyBatch = batch.id; copyOpen = true }}>Open<span class="sr-only"> the copy from {batch.sourceHost}</span></button>
            </div>
          </li>
        {/each}
      </ul>
    {/if}
  </section>
{/if}

{#if error}<p class="notice bad" role="alert">{error} <button class="btn quiet" onclick={() => selected ? choose(selected.name) : load()} disabled={busy !== ''}>Reload setup</button></p>{/if}

{#if loading}
  <Skeleton label="Loading setups…" shape="cards" count={3} />
{:else if error && profiles.length === 0}
  <!-- The read failed: the line above says so, with Reload. "No setups yet" would not be true. -->
{:else if profiles.length === 0}
  <section class="empty-state">
    <h2>No setups yet.</h2>
    <p>Run the interactive wizard; it can create or choose a snapshot, save a profile and push it here:</p>
    <pre><code>reet setup profile</code></pre>
    <p>Or save and push in steps:</p>
    <pre><code>reet setup profile save work
reet setup profile push work</code></pre>
    <details class="stored"><summary>How setups are stored</summary><p>The synced profile is metadata, not the encrypted snapshot. On another machine, pull the profile first, then copy the snapshot or fetch it from your configured S3 destination.</p></details><a class="btn quiet" href="/machines#connect-machine">Install or connect the CLI →</a>
  </section>
{:else}
  <div class="profiles">
    <CollectionPanel label="Setups" count={profileCount}>
      {#snippet toolbar()}
        {#if profiles.length > 3 || query !== ''}
          <div class="profile-toolbar">
            <label class="profile-search">Search setups
              <input type="search" bind:value={query} placeholder="Setup name" />
            </label>
          </div>
        {/if}
      {/snippet}
      {#if searchedProfiles.length === 0}
        <div class="list-empty">
          <p>No setup matches “{query}”.</p>
          <button type="button" class="btn" onclick={() => (query = '')}>Clear search</button>
        </div>
      {:else}
        <div class="profile-list">
          {#each searchedProfiles as profile (profile.name)}
            <button
              type="button"
              class="profile-row"
              class:active={selected?.name === profile.name}
              aria-pressed={selected?.name === profile.name}
              onclick={() => choose(profile.name)}
              disabled={busy !== ''}
            >
              <span class="name">{profile.name}</span>
              <span class="revision">Revision {profile.revision}</span>
              <time class="updated" datetime={new Date(profile.updatedAt).toISOString()} title={stamp(profile.updatedAt)}>{updated(profile.updatedAt)}</time>
            </button>
          {/each}
        </div>
      {/if}
    </CollectionPanel>

    <section class="profile-detail" aria-live="polite">
      {#if !selected}
        <p class="empty">Choose a profile to inspect it.</p>
      {:else if latest}
        <header class="detail-head">
          <div>
            <p class="eyebrow">Setup profile</p>
            <h2>{selected.name}</h2>
            <p class="muted">{latest.revision === newest?.revision ? 'Latest revision' : 'Viewing revision'} {latest.revision}{#if latest.revision !== newest?.revision} of {newest?.revision ?? latest.revision}{/if} · {selected.revisions.length} kept</p>
          </div>
          {#if canWrite}
            <div class="detail-actions">
              <button type="button" class="btn quiet" onclick={startOverrides} disabled={busy !== '' || latest.revision !== newest?.revision}>Edit exclusions</button>
              <button type="button" class="btn quiet" onclick={startRename} disabled={busy !== ''}>Rename</button>
              <button type="button" class="btn quiet danger" onclick={() => (deleteFor = profiles.find((profile) => profile.name === selected?.name) ?? null)} disabled={busy !== ''}>Delete</button>
            </div>
          {/if}
        </header>

        {#if editingOverrides}
          <form class="rename-form" onsubmit={(event) => { event.preventDefault(); void saveOverrides() }}>
            <span class="rename-label">New server revision exclusions</span>
            <div class="override-kinds">
              {#each overrideKinds as kind}
                <label><input type="checkbox" value={kind} bind:group={excludedKinds} /> {kindLabel(kind)}</label>
              {/each}
            </div>
            <label for="profile-exclude-sources">Excluded source paths, one per line</label>
            <textarea id="profile-exclude-sources" bind:value={excludedSources} rows="3" placeholder="/path/to/source"></textarea>
            <div class="rename-row">
              <button type="submit" class="btn" disabled={busy !== ''}>Save revision</button>
              <button type="button" class="btn quiet" onclick={() => (editingOverrides = false)} disabled={busy !== ''}>Cancel</button>
            </div>
            <p class="muted small">Adds a server revision with the same snapshot. Machine/project scopes are preserved; local profiles change only after a pull.</p>
          </form>
        {/if}

        {#if renaming}
          <form class="rename-form" onsubmit={(event) => { event.preventDefault(); void renameProfile() }}>
            <label for="profile-rename">New server copy name</label>
            <div class="rename-row">
              <input id="profile-rename" bind:value={renameName} maxlength="64" pattern="[A-Za-z0-9_-]+" required autocomplete="off" />
              <button type="submit" class="btn" disabled={busy !== '' || !renameName.trim() || renameName.trim() === selected.name}>Save</button>
              <button type="button" class="btn quiet" onclick={() => (renaming = false)} disabled={busy !== ''}>Cancel</button>
            </div>
            <p class="muted small">Renames the server copy only. Your local profile keeps its name until you run <code>reet setup profile rename</code>.</p>
          </form>
        {/if}

        <section class="coverage" aria-label="Restore coverage">
          <p class="eyebrow">Restore coverage</p>
          {#if hasPreview}
            <p class="coverage-count">{contents.count.components} components · {contents.count.skills} skills · {contents.count.memories} memory databases</p>
            <p class="muted small">Selected after exclusions for the scope below; the local plan determines which files can be mapped. Captured: {componentCount} components, {skillCount} skills and {memoryCount} memory databases. {contents.excluded} excluded.</p>
          {:else}<p>Coverage not recorded</p>{/if}
          <div class="scope-controls">
            <label>Machine scope<select bind:value={scopeMachine}><option value="">Global exclusions only</option>{#each Object.keys(latest.overrides?.machines ?? {}) as machine}<option value={machine}>{machine}</option>{/each}</select></label>
            <label>Destination project<input bind:value={scopeProject} data-combo-list="setup-project-scopes" placeholder="/absolute/path (optional)" autocomplete="off" /></label><datalist id="setup-project-scopes">{#each Object.keys(latest.overrides?.projects ?? {}) as project}<option value={project}></option>{/each}</datalist>
          </div>
          <p class="muted small">Snapshot location and destination health are not checked by this page. File restore is supported for selected components; cross-OS recovery and runtime behaviour remain unverified.</p>
        </section>

        <details class="prepare">
          <summary>Prepare this machine</summary>
          <ol>
            <li><strong>Install and authenticate.</strong> <a href="/machines#connect-machine">Get the CLI</a>, then check <code>reet setup support</code>. Use a personal token from this site when prompted.</li>
            <li><strong>Pull the profile.</strong><pre>{pullCommand}</pre><CopyButton text={pullCommand} label="Copy pull command" /><p>A divergent local copy is preserved. Rename it locally before pulling if you need to keep both histories.</p></li>
            <li><strong>Obtain the encrypted snapshot.</strong> Copy it securely from the source machine, or use your configured S3 destination:<pre>{fetchCommand}</pre><CopyButton text={fetchCommand} label="Copy fetch command" /><p>Syncing a profile does not upload the snapshot. S3 must already be configured on this machine. If fetch finds nothing, run reet setup remote put on the machine that made the snapshot.</p></li>
            <li><strong>Stop destination agents and preview.</strong><pre>{restoreCommand}</pre><CopyButton text={restoreCommand} label="Copy restore preview" /><p>Enter the snapshot passphrase locally. Review paths, omissions and compatibility warnings. Without <code>--project</code>, project files are omitted.</p></li>
            <li><strong>Apply and verify locally.</strong> Re-run the reviewed command with <code>--apply</code>. Where a file already exists, choose merge (keeps its other settings), skip or replace. Then verify the selected files:<pre>{verifyCommand}</pre><CopyButton text={verifyCommand} label="Copy verification command" /><p>Keep the journal for rollback; a file match does not establish working agents.</p></li>
          </ol>
        </details>

        <details class="technical"><summary>Snapshot and capture details</summary>
        <dl class="facts">
          <div><dt>Snapshot ID</dt><dd><code>{latest.snapshot_id}</code></dd></div>
          <div><dt>Snapshot captured</dt><dd>{when(latest.snapshot_taken_at)}</dd></div>
          <div><dt>Revision recorded</dt><dd>{when(latest.created_at)}</dd></div>
          <div><dt>Source platform</dt><dd>{latest.preview?.os || 'Not recorded'} / {latest.preview?.architecture || 'Not recorded'}</dd></div>
          <div><dt>Capture omissions</dt><dd>{hasPreview ? `${omissionCount} records` : 'Not recorded'}</dd></div>
          <div><dt>Software evidence</dt><dd>{latest.software?.length ? `${latest.software.length} agents` : 'None recorded'}</dd></div>
        </dl></details>

        {#if !hasPreview}
          <p class="notice">Preview not recorded. Run <code>reet setup profile</code> or <code>reet setup profile push</code> and open the snapshot, or save with <code>--password-file</code>, to include selected/omitted counts.</p>
        {/if}
        {#if latest.preview?.credentials_included}
          <p class="notice good">Credential references and any literal credentials are inside the encrypted snapshot. Values are never shown here.</p>
        {/if}

        {#if hasPreview}
          <details class="stored">
            <summary class="stored-summary">
              <span>Captured contents before exclusions</span>
              <span class="muted small">{componentCount} components · {skillCount} skills</span>
            </summary>
            <div class="stored-body">
            {#if storedAgents.length === 0}
              <p class="muted small">No components were selected in this revision.</p>
            {/if}
            {#each storedAgents as agent}
              <article class="agent-card">
                <header class="agent-head">
                  <strong>{agent.name}</strong>
                  <span class="tag">{agent.state ?? 'unknown'}</span>
                </header>
                {#each agent.components ?? [] as component}
                  <div class="component">
                    <div class="component-head">
                      <strong>{kindLabel(component.kind)}</strong>
                      <span class="tag">{component.scope || 'global'}</span>
                    </div>
                    <code>{component.source}</code>
                    {#if component.kind === 'mcp'}
                      {#if component.declaration_names?.length}
                        <div class="chips">
                          {#each component.declaration_names as name}
                            <span class="chip mono">{name}</span>
                          {/each}
                        </div>
                      {:else if !component.declarations}
                        <p class="muted small">No MCP declarations selected.</p>
                      {:else}
                        <p class="muted small">{(component.selected_declarations ?? 0)} of {component.declarations} declarations selected; server names were not recorded in this revision.</p>
                      {/if}
                    {/if}
                    {#if component.included_fields?.length}
                      <p class="fieldline"><span class="tag">fields</span> {component.included_fields.join(', ')}</p>
                    {/if}
                    {#if component.encrypted_fields?.length}
                      <p class="fieldline"><span class="tag warn">encrypted values</span> {component.encrypted_fields.join(', ')} <span class="muted">(names only; values are not shown)</span></p>
                    {/if}
                    {#if component.reference_fields?.length}
                      <p class="fieldline"><span class="tag">references only</span> {component.reference_fields.join(', ')}</p>
                    {/if}
                    {#if component.excluded_fields?.length}
                      <p class="fieldline muted small">Not copied: {component.excluded_fields.join(', ')}</p>
                    {/if}
                    {#if component.unknown_fields}
                      <p class="fieldline muted small">{component.unknown_fields} unrecognised field{component.unknown_fields === 1 ? '' : 's'} not copied.</p>
                    {/if}
                    {#if component.kind === 'mcp' && component.declarations}
                      <p class="fieldline muted small">{component.selected_declarations ?? 0} of {component.declarations} declarations selected.</p>
                    {/if}
                  </div>
                {/each}
                {#if agent.omitted?.length}
                  <details class="omitted">
                    <summary>{agent.omitted.length} omitted record{agent.omitted.length === 1 ? '' : 's'}</summary>
                    <ul>
                      {#each agent.omitted as item}
                        <li><strong>{kindLabel(item.kind)}</strong>: {item.reason}{item.count ? ` (${item.count})` : ''}</li>
                      {/each}
                    </ul>
                  </details>
                {/if}
              </article>
            {/each}
            {#if emptyAgents.length}
              <p class="muted small">No selected components for {emptyAgents.map((agent) => agent.name).join(', ')}.</p>
            {/if}
            {#if latest.preview?.memories?.length}
              <div class="skills">
                <h3>Memory databases</h3>
                <ul>
                  {#each latest.preview.memories as memory}
                    <li>
                      <strong>{memory.name}</strong>
                      <span class="tag">{memory.agent_id} · {memory.scope}</span>
                      <span class="muted small">{memory.bytes} bytes</span>
                    </li>
                  {/each}
                </ul>
              </div>
            {/if}
            <div class="skills">
              <h3>Skills</h3>
              {#if latest.preview?.skills?.length}
                <ul>
                  {#each latest.preview.skills as skill}
                    <li>
                      <strong>{skill.name}</strong>
                      <span class="tag">{skill.agent_id} · {skill.scope}</span>
                      {#if skill.origin}<span class="tag">{skill.origin}</span>{/if}
                      <span class="muted small">{skill.files} file{skill.files === 1 ? '' : 's'}, {skill.bytes} bytes</span>
                    </li>
                  {/each}
                </ul>
              {:else}
                <p class="muted small">No installed skill folders were recorded in this revision.</p>
              {/if}
            </div>
            {#if unavailable.length}
              <div class="not-stored">
                <h3>Not stored here</h3>
                <ul>
                  {#each unavailable as item}
                    <li><strong>{kindLabel(item.kind)}.</strong> {item.reason}</li>
                  {/each}
                </ul>
              </div>
            {/if}
            <p class="notice small">Skill and memory contents stay inside the encrypted snapshot; this page shows their names, sizes and digests only. Credential values are never displayed; encrypted fields are listed by name only.</p>
            </div>
          </details>
        {/if}

        {#if latest.software?.length}
          <div class="software">
            <h3>Software evidence</h3>
            <ul>
              {#each latest.software as item}
                <li><strong>{item.name}</strong>{#if item.application_version} <span class="muted">{item.application_version}</span>{/if}{#if item.installation_package} <span class="muted">({item.installation_package})</span>{/if}</li>
              {/each}
            </ul>
          </div>
        {/if}

        {#if latest.overrides && ((latest.overrides.exclude_kinds?.length ?? 0) > 0 || (latest.overrides.exclude_sources?.length ?? 0) > 0 || Object.keys(latest.overrides.machines ?? {}).length > 0 || Object.keys(latest.overrides.projects ?? {}).length > 0)}
          <div class="overrides">
            <h3>Overrides</h3>
            {#if latest.overrides.exclude_kinds?.length}
              <p><span class="tag">excluded kinds</span> {latest.overrides.exclude_kinds.join(', ')}</p>
            {/if}
            {#if latest.overrides.exclude_sources?.length}
              <p><span class="tag">excluded sources</span> {latest.overrides.exclude_sources.join(', ')}</p>
            {/if}
            {#each Object.entries(latest.overrides.machines ?? {}) as [machine, scope] (machine)}
              <p><span class="tag">machine {machine}</span> kinds {scope.exclude_kinds?.join(', ') || '—'}; sources {scope.exclude_sources?.join(', ') || '—'}</p>
            {/each}
            {#each Object.entries(latest.overrides.projects ?? {}) as [project, scope] (project)}
              <p><span class="tag">project {project}</span> kinds {scope.exclude_kinds?.join(', ') || '—'}; sources {scope.exclude_sources?.join(', ') || '—'}</p>
            {/each}
          </div>
        {/if}

        <div class="history">
          <div class="history-head"><h3>Revision history</h3>{#if selected.revisions.length > revisionLimit}<span class="muted small">{showAllRevisions ? `All ${selected.revisions.length} revisions` : `Latest ${revisionLimit} of ${selected.revisions.length}`}</span>{/if}</div>
          <ol>
            {#each visibleRevisions as revision (revision.revision)}
              <li class:current={revision.revision === latest.revision}>
                <button type="button" class="btn quiet rev" aria-pressed={revision.revision === latest.revision} onclick={() => { selectedRevision = revision.revision; editingOverrides = false; renaming = false; scopeMachine = ''; scopeProject = '' }}>View r{revision.revision}</button>
                <span>{when(revision.created_at)}</span>
                <span class="muted">{revisionSummary(revision)}</span>
              </li>
            {/each}
          </ol>
          {#if selected.revisions.length > revisionLimit}
            <button type="button" class="btn quiet" onclick={toggleRevisionHistory}>{showAllRevisions ? 'Show latest only' : `Show all ${selected.revisions.length} revisions`}</button>
          {/if}
        </div>

        {#if previous && changes}
          <details class="revision-diff"><summary>Changes from r{previous.revision} to r{latest.revision}</summary>
            <p class="muted small">{changes.added.length} added · {changes.removed.length} removed · {changes.changed.length} changed in the selected scope. Exclusions {changes.exclusionsChanged ? 'changed' : 'unchanged'}.</p>
            {#each [['Added', changes.added], ['Removed', changes.removed], ['Changed', changes.changed]] as [label, items]}
              {#if Array.isArray(items) && items.length}<h3>{label}</h3><ul>{#each items as item}<li class="muted small">{item}</li>{/each}</ul>{/if}
            {/each}
            <p class="muted small">Metadata comparison only; encrypted values and file contents are not available here.</p>
          </details>
        {/if}
      {:else}
        <p class="empty">This profile has no revisions.</p>
      {/if}
    </section>
  </div>
{/if}

{#if deleteSaved}
  <ConfirmDialog
    title={`Delete ${deleteSaved.name}?`}
    body={deleteSavedQuestion(deleteSaved.name)}
    confirmLabel="Delete"
    danger
    onconfirm={removeSaved}
    oncancel={() => (deleteSaved = null)}
  />
{/if}

{#if deleteFor}
  <ConfirmDialog
    title={`Delete ${deleteFor.name}?`}
    body="This removes the server copy of the profile. Local snapshots and local profiles are not deleted."
    confirmLabel="Delete profile"
    danger
    onconfirm={remove}
    oncancel={() => (deleteFor = null)}
  />
{/if}

<style>
  .coverage {margin:20px 0;padding:16px;border:1px solid var(--line);border-radius:10px;background:var(--tint)}
  .coverage-count {font-size:1.05rem;font-weight:600;margin:8px 0;font-variant-numeric:tabular-nums}
  .scope-controls {display:flex;gap:12px;flex-wrap:wrap;margin:14px 0}.scope-controls label {display:grid;gap:6px;font-size:0.875rem;min-width:0;flex:1}.scope-controls select,.scope-controls input {max-width:100%;min-width:0}
  .prepare,.technical,.revision-diff {border-top:1px solid var(--line);padding:14px 0;margin-top:12px} .prepare summary,.technical summary,.revision-diff summary {cursor:pointer;font-weight:600;font-size:.9rem}.prepare ol {padding-left:22px}.prepare li {margin:16px 0;font-size:0.875rem}.prepare p {color:var(--muted)}
  .saved { margin: 0 0 18px; display: grid; gap: 10px; }
  .saved-title { margin: 0; font: 500 1.15rem/1.2 var(--serif); letter-spacing: -0.01em; }
  .saved-list { list-style: none; margin: 0; padding: 0; display: grid; gap: 8px; }
  .saved-list li { display: flex; align-items: center; justify-content: space-between; gap: 12px; padding: 12px 14px; border: 1px solid var(--line); border-radius: 10px; background: var(--card); }
  .saved-actions { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: 8px; }
  .saved-text { display: grid; gap: 2px; min-width: 0; }
  .saved-differs { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; }
  .saved-offer { display: flex; align-items: center; gap: 8px; color: var(--muted); }
  .saved .small, .saved .muted { margin: 0; }
  .sr-only { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); white-space: nowrap; }
  @media (pointer: coarse) { .saved-list .btn { min-height: 44px; } .saved-offer { min-height: 44px; } }
  .profiles { display: grid; grid-template-columns: minmax(200px, 0.55fr) minmax(0, 1.6fr); gap: 18px; align-items: start; }
  .profile-list { display: grid; }
  .profile-toolbar { display: flex; align-items: end; gap: 12px; }
  .profile-search { flex: 1; display: grid; gap: 6px; color: var(--muted); font-size: 0.875rem; }
  .profile-search input { width: 100%; }
  .list-empty { padding: 18px 0 6px; }
  .list-empty p { margin: 0 0 10px; color: var(--muted); }
  .profile-row {
    display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 3px 12px; width: 100%; text-align: left; padding: 14px 2px;
    border: 0; border-top: 1px solid var(--line-soft); border-radius: 0; background: transparent; color: var(--ink); cursor: pointer;
  }
  .profile-row:first-child { border-top: 0; }
  .profile-row:hover { background: color-mix(in srgb, var(--tint) 45%, transparent); }
  .profile-row.active { background: var(--tint); box-shadow: inset 3px 0 0 var(--accent); }
  .profile-row:disabled { opacity: 0.65; cursor: default; }
  .name { font-weight: 600; overflow-wrap: anywhere; }
  .revision { color: var(--accent-text); font-size: 0.875rem; font-weight: 600; white-space: nowrap; font-variant-numeric: tabular-nums; }
  .updated { grid-column: 1 / -1; color: var(--muted); font-size: 0.875rem; overflow-wrap: anywhere; font-variant-numeric: tabular-nums; }
  .profile-detail { border: 1px solid var(--line); border-radius: 12px; background: var(--card); padding: 20px; min-width: 0; }
  .detail-head { display: flex; justify-content: space-between; align-items: flex-start; gap: 12px; }
  .detail-actions { display: flex; gap: 8px; flex-wrap: wrap; justify-content: flex-end; }
  .rename-form { margin-top: 14px; padding: 12px; border: 1px solid var(--line); border-radius: 8px; background: var(--bg); }
  .rename-form label { display: block; font-size: 0.875rem; color: var(--muted); margin-bottom: 6px; }
  .rename-label { display: block; font-size: 0.875rem; color: var(--muted); margin-bottom: 6px; }
  .rename-row { display: flex; gap: 8px; flex-wrap: wrap; }
  .rename-row input, .rename-form textarea { flex: 1 1 180px; min-width: 0; }
  .rename-form p { margin: 8px 0 0; }
  .rename-form textarea { width: 100%; box-sizing: border-box; margin: 4px 0 8px; font: inherit; }
  .override-kinds { display: flex; flex-wrap: wrap; gap: 8px 14px; margin: 4px 0 10px; font-size: 0.875rem; }
  .override-kinds label { display: flex; align-items: center; gap: 4px; margin: 0; }
  .eyebrow { margin: 0; color: var(--accent-text); font-size: 0.875rem; font-weight: 600; }
  h2 { margin: 4px 0 6px; font: 500 1.7rem/1.1 var(--serif); letter-spacing: -0.02em; overflow-wrap: anywhere; }
  h3 { margin: 22px 0 8px; font-size: 0.875rem; font-weight: 600; color: var(--muted); }
  .muted { color: var(--muted); overflow-wrap: anywhere; }
  .small { font-size: 0.875rem; }
  .facts { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 10px 16px; margin: 18px 0 0; }
  .facts div { min-width: 0; }
  dt { color: var(--muted); font-size: 0.875rem; margin-bottom: 2px; }
  dd { margin: 0; overflow-wrap: anywhere; font-size: 0.875rem; font-variant-numeric: tabular-nums; }
  code { font-size: 0.875rem; }
  .notice { margin-top: 16px; }
  .overrides p { margin: 6px 0; font-size: 0.875rem; overflow-wrap: anywhere; }
  .history-head { display: flex; align-items: baseline; justify-content: space-between; gap: 12px; }
  .history-head h3 { margin-bottom: 8px; }
  .stored { margin-top: 18px; }
  .stored-summary { display: flex; align-items: baseline; justify-content: space-between; gap: 12px; cursor: pointer; padding: 8px 0; color: var(--ink); font-size: 0.875rem; font-weight: 600; }
  .stored-summary::before { content: ""; flex: 0 0 auto; width: 0; height: 0; border-left: 5px solid currentColor; border-top: 4px solid transparent; border-bottom: 4px solid transparent; transition: transform 150ms ease; }
  .stored[open] .stored-summary::before { transform: rotate(90deg); }
  .stored-summary .muted { font-weight: 400; font-variant-numeric: tabular-nums; }
  .stored-body { margin-top: 4px; }
  .agent-card { border: 1px solid var(--line); border-radius: 10px; padding: 12px; margin-top: 10px; }
  .agent-head, .component-head { display: flex; align-items: baseline; justify-content: space-between; gap: 10px; }
  .component { border-top: 1px solid var(--line); margin-top: 10px; padding-top: 10px; min-width: 0; }
  .component code { display: block; margin-top: 4px; overflow-wrap: anywhere; }
  .chips { display: flex; flex-wrap: wrap; gap: 6px; margin-top: 8px; }
  .chip { border: 1px solid var(--line); border-radius: 6px; padding: 2px 8px; background: var(--bg); font-size: 0.875rem; overflow-wrap: anywhere; }
  .mono { font-family: var(--mono); }
  .fieldline { margin: 6px 0 0; font-size: 0.875rem; overflow-wrap: anywhere; }
  .tag.warn { color: var(--muted); border-color: var(--line); }
  .omitted { margin-top: 10px; font-size: 0.875rem; }
  .omitted summary { cursor: pointer; color: var(--muted); }
  .omitted ul, .not-stored ul, .software ul { margin: 6px 0 0; padding-left: 18px; font-size: 0.875rem; }
  .omitted li, .not-stored li { margin: 4px 0; overflow-wrap: anywhere; }
  .software li { display: flex; flex-wrap: wrap; align-items: baseline; gap: 3px 8px; margin: 4px 0; overflow-wrap: anywhere; }
  .skills { margin-top: 16px; }
  .skills h3 { margin-bottom: 4px; }
  .skills ul { margin: 6px 0 0; padding-left: 18px; font-size: 0.875rem; }
  .skills li { margin: 4px 0; overflow-wrap: anywhere; }
  .not-stored { margin-top: 16px; }
  .not-stored h3, .software h3 { margin-bottom: 4px; }
  .software { margin-top: 16px; }
  .history ol { list-style: none; margin: 0; padding: 0; display: grid; gap: 6px; }
  .history li { display: grid; grid-template-columns: auto minmax(0, 1fr) auto; gap: 6px 14px; align-items: baseline; padding: 6px 8px; border-radius: 6px; font-size: 0.875rem; font-variant-numeric: tabular-nums; }
  .history li > .muted { grid-column: 3; text-align: right; }
  .history button { font-size: 0.875rem; }
  .history li.current { background: var(--tint); }
  .rev { color: var(--accent-text); font-weight: 600; }
  .empty-state { border: 1px dashed var(--line); border-radius: 12px; padding: 24px; }
  .empty-state h2 { margin-top: 0; }
  .empty-state p { color: var(--muted); max-width: 60ch; }
  .stored { margin: 6px 0 12px; }
  .stored summary { display: inline-flex; align-items: center; min-height: 32px; color: var(--muted); font-weight: 600; cursor: pointer; }
  .stored summary:hover { color: var(--ink); }
  pre { overflow: auto; padding: 12px; border: 1px solid var(--line); border-radius: 8px; background: var(--bg); }
  @media (max-width: 900px) {
    .profiles { grid-template-columns: 1fr; }
    .facts { grid-template-columns: 1fr; }
  }
  @media (max-width: 560px) {
    .profile-detail { padding: 16px; }
    .detail-head { flex-direction: column; }
    .profile-search input { min-height: 44px; }
    .history li { grid-template-columns: auto minmax(0, 1fr); }
    .history li > .muted { grid-column: 2; text-align: left; }
  }
</style>
