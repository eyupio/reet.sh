<script lang="ts">
  import { onMount, tick } from 'svelte'
  import {
    deleteSetupProfile, getSetupProfile, renameSetupProfile, updateSetupProfileOverrides,
    type SetupProfileOverrides, type SetupProfileRecord, type SetupProfileRevision, type SetupProfileSummary,
  } from '../api'
  import ConfirmDialog from '../ConfirmDialog.svelte'
  import CopyButton from '../CopyButton.svelte'
  import Skeleton from '../Skeleton.svelte'
  import { showInAddress } from '../listView'
  import { setupContents, compareSetups, shellQuote } from '../setupProfiles'
  import { agoLabel, formatWhen } from '../time'

  // What `reet setup profile push` keeps: a table of the records, or the one the address names, across the whole width.
  let { records, open = '', canWrite, now, timeZone = '', dateFormat = 'locale', onerror, onchanged }: {
    records: SetupProfileSummary[]
    /** The name of the record to show, or none for the table. */
    open?: string
    canWrite: boolean
    now: number
    timeZone?: string
    dateFormat?: string
    onerror?: (e: unknown) => void
    /** A change here is one the table should show. */
    onchanged?: () => void
  } = $props()

  const TABLE = '?tab=command-line'

  let selected = $state<SetupProfileRecord | null>(null)
  let head = $state<HTMLElement>()
  let busy = $state('')
  let error = $state('')
  let deleting = $state(false)
  let renaming = $state(false)
  let renameName = $state('')
  let editingOverrides = $state(false)
  let excludedKinds = $state<string[]>([])
  let excludedSources = $state('')
  const overrideKinds = ['settings', 'mcp', 'instructions', 'skills', 'memory']

  let query = $state('')
  let search = $state<HTMLInputElement>()
  let selectedRevision = $state(0)
  let scopeMachine = $state(''), scopeProject = $state('')
  let showAllRevisions = $state(false)
  const revisionLimit = 6
  const newest = $derived(selected?.revisions.at(-1) ?? null)
  const searched = $derived(records.filter((record) => record.name.toLowerCase().includes(query.trim().toLowerCase())))
  const countText = $derived(searched.length === records.length ? `${records.length} ${records.length === 1 ? 'setup' : 'setups'}` : `${searched.length} of ${records.length} setups`)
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

  // svelte-ignore state_referenced_locally
  onMount(() => { if (open) void choose(open) })

  // A form that closes, or a button that was off while it waited, loses the focus. It goes back to what was pressed, or to
  // the actions beside the name.
  async function refocus(pressed: Element | null) {
    await tick()
    if (pressed === document.body || document.activeElement !== document.body) return
    const to = pressed?.isConnected ? pressed : head?.querySelector('button:not(:disabled)')
    if (to instanceof HTMLElement) to.focus({ preventScroll: true })
  }

  async function choose(name: string) {
    const pressed = document.activeElement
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
      void refocus(pressed)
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
    const pressed = document.activeElement
    busy = selected.name
    try {
      const updated = await updateSetupProfileOverrides(selected.name, overrides, newest?.revision)
      selected = updated
      selectedRevision = 0
      showAllRevisions = false
      editingOverrides = false
      error = ''
      onchanged?.()
    } catch (e) {
      error = e instanceof Error ? e.message : String(e)
      onerror?.(e)
    } finally {
      busy = ''
      void refocus(pressed)
    }
  }

  function cancel() {
    const pressed = document.activeElement
    editingOverrides = renaming = false
    void refocus(pressed)
  }

  async function renameProfile() {
    if (!selected) return
    const oldName = selected.name
    const newName = renameName.trim()
    if (!newName || newName === oldName) return cancel()
    const pressed = document.activeElement
    busy = oldName
    try {
      const updated = await renameSetupProfile(oldName, newName, newest?.revision)
      selected = updated
      selectedRevision = 0
      showAllRevisions = false
      renaming = false
      error = ''
      showInAddress({ profile: '' }, { profile: updated.name })
      onchanged?.()
    } catch (e) {
      error = e instanceof Error ? e.message : String(e)
      onerror?.(e)
    } finally {
      busy = ''
      void refocus(pressed)
    }
  }

  async function remove() {
    if (!selected) return
    deleting = false
    busy = selected.name
    try {
      await deleteSetupProfile(selected.name)
      location.replace(TABLE)
    } catch (e) {
      error = e instanceof Error ? e.message : String(e)
      onerror?.(e)
      busy = ''
    }
  }

  function toggleRevisionHistory() {
    if (!selected) return
    showAllRevisions = !showAllRevisions
    if (!showAllRevisions && !selected.revisions.slice(-revisionLimit).some((revision) => revision.revision === selectedRevision)) selectedRevision = 0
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

{#if open}
  <section class="profile-detail" aria-live="polite">
    <a class="back" href={TABLE}>← All setups from the command line</a>
    {#if error}<p class="notice bad" role="alert">{error} <button class="btn quiet" onclick={() => choose(selected?.name ?? open)} disabled={busy !== ''}>Reload setup</button></p>{/if}
    {#if !selected}
      {#if !error}<Skeleton label="Loading the setup…" shape="lines" count={5} />{/if}
    {:else if latest}
      <header class="detail-head" bind:this={head}>
        <div>
          <p class="eyebrow">Setup profile</p>
          <h2>{selected.name}</h2>
          <p class="muted">{latest.revision === newest?.revision ? 'Latest revision' : 'Viewing revision'} {latest.revision}{#if latest.revision !== newest?.revision} of {newest?.revision ?? latest.revision}{/if} · {selected.revisions.length} kept</p>
        </div>
        {#if canWrite}
          <div class="detail-actions">
            <button type="button" class="btn quiet" onclick={startOverrides} disabled={busy !== '' || latest.revision !== newest?.revision}>Edit exclusions</button>
            <button type="button" class="btn quiet" onclick={startRename} disabled={busy !== ''}>Rename</button>
            <button type="button" class="btn quiet danger" onclick={() => (deleting = true)} disabled={busy !== ''}>Delete</button>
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
            <button type="button" class="btn quiet" onclick={cancel} disabled={busy !== ''}>Cancel</button>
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
            <button type="button" class="btn quiet" onclick={cancel} disabled={busy !== ''}>Cancel</button>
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
{:else}
  <div class="made">
    <div>
      <p><code>reet setup profile push</code> keeps these: what a machine's encrypted snapshot holds, so its agents can be set up the same way on another.</p>
      <details class="stored"><summary>How setups are stored</summary>
        <p>The synced profile is metadata, not the encrypted snapshot. On another machine, pull the profile first, then copy the snapshot or fetch it from your configured S3 destination.</p>
        <p>The snapshot stays on the machine that made it. The wizard offers to upload it when S3 is set up there; later, run <code>reet setup remote put SNAPSHOT</code>. Keep its passphrase somewhere you can recover independently.</p>
      </details>
    </div>
    {#if canWrite}
      <div class="make">
        <p>To make one, run this on the machine you want to capture:</p>
        <div class="command"><code>reet setup profile</code><CopyButton compact text="reet setup profile" label="Copy" ariaLabel="Copy wizard command" /></div>
        <a href="/machines#connect-machine">Install or connect the CLI →</a>
      </div>
    {/if}
  </div>
  {#if records.length === 0}
    <div class="none">
      <p>No setups from the command line yet.</p>
      {#if canWrite}
        <p class="muted">The wizard makes or chooses a snapshot, names the setup and offers to push it here. Or save and push in steps:</p>
        <pre><code>reet setup profile save work
reet setup profile push work</code></pre>
      {/if}
    </div>
  {:else}
    <div class="found">
      {#if records.length > 3 || query !== ''}<label class="search">Search setups <input type="search" bind:this={search} bind:value={query} placeholder="Setup name" /></label>{/if}
      <p class="muted" role="status">{countText}</p>
    </div>
    {#if searched.length === 0}
      <div class="none">
        <p>No setup matches “{query}”.</p>
        <button type="button" class="btn" onclick={() => { query = ''; search?.focus() }}>Clear search</button>
      </div>
    {:else}
      <table>
        <thead><tr><th scope="col">Name</th><th scope="col">Revision</th><th scope="col">Updated</th></tr></thead>
        <tbody>
          {#each searched as record (record.name)}
            <tr>
              <td><a href={`${TABLE}&profile=${encodeURIComponent(record.name)}`}>{record.name}</a></td>
              <td>{record.revision}</td>
              <td>{#if record.updatedAt}<time datetime={new Date(record.updatedAt).toISOString()} title={formatWhen(record.updatedAt, timeZone, dateFormat)}>{agoLabel(record.updatedAt, now)}</time>{:else}Not known{/if}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    {/if}
  {/if}
{/if}

{#if deleting && selected}
  <ConfirmDialog
    title={`Delete ${selected.name}?`}
    body="This removes the server copy of the profile. Local snapshots and local profiles are not deleted."
    confirmLabel="Delete profile"
    danger
    onconfirm={remove}
    oncancel={() => (deleting = false)}
  />
{/if}

<style>
  .made { display: flex; align-items: flex-start; justify-content: space-between; gap: 16px 32px; padding: 16px; border-bottom: 1px solid var(--line); font-size: 0.875rem; }
  .made p { margin: 0; max-width: 66ch; color: var(--muted); overflow-wrap: anywhere; }
  .made > div { min-width: 0; }
  .made .stored { margin-bottom: 0; }
  .made code { color: var(--ink); }
  .make { flex: none; display: grid; gap: 6px; }
  .make a { display: inline-flex; align-items: center; min-height: 32px; color: var(--muted); text-underline-offset: 3px; }
  .make a:hover { color: var(--ink); }
  .command { display: flex; align-items: center; justify-content: space-between; gap: 12px; padding: 6px 6px 6px 12px; border: 1px solid var(--line); border-radius: 8px; background: var(--bg); }
  .found { display: flex; align-items: center; justify-content: space-between; flex-wrap: wrap; gap: 8px 16px; padding: 12px 16px; font-size: 0.875rem; }
  .found p { margin: 0 0 0 auto; font-variant-numeric: tabular-nums; }
  .found p:only-child { margin-left: 0; }
  .search { display: flex; align-items: center; flex: 0 1 420px; gap: 12px; color: var(--muted); white-space: nowrap; }
  .search input { flex: 1; min-width: 0; }
  .none { display: grid; justify-items: start; gap: 12px; padding: 16px; }
  .none p { margin: 0; max-width: 66ch; overflow-wrap: anywhere; }
  .none pre { margin: 0; max-width: 100%; box-sizing: border-box; }
  table { width: 100%; border-collapse: collapse; font-size: 0.875rem; font-variant-numeric: tabular-nums; }
  th, td { padding: 12px; border-top: 1px solid var(--line-soft); text-align: left; vertical-align: baseline; }
  th { padding-block: 8px; color: var(--muted); font-weight: 600; }
  th:first-child, td:first-child { width: 100%; padding-left: 16px; }
  th:last-child, td:last-child { padding-right: 16px; white-space: nowrap; }
  td:not(:first-child) { color: var(--muted); }
  /* The name's link covers its row, so the whole row opens it. */
  tbody tr { position: relative; }
  tbody tr:hover { background: var(--line-soft); }
  tbody a { color: var(--ink); font-size: 1rem; font-weight: 600; text-decoration: none; overflow-wrap: anywhere; }
  tbody a::after { content: ''; position: absolute; inset: 0; }
  tbody tr:hover a { text-decoration: underline; text-underline-offset: 3px; }
  tbody a:focus-visible { outline: none; }
  tbody a:focus-visible::after { outline: 2px solid var(--focus); outline-offset: -2px; border-radius: 8px; }
  .back { display: inline-flex; align-items: center; min-height: 36px; margin-bottom: 8px; color: var(--muted); font-size: 0.875rem; text-underline-offset: 3px; }
  .back:hover { color: var(--ink); }
  @media (pointer: coarse) { .back, .make a { min-height: 44px; } }
  @media (max-width: 760px) { .made { flex-direction: column; } .make { width: 100%; } .search { flex-basis: 100%; } .found p { margin-left: 0; } }
  .coverage {margin:20px 0;padding:16px;border:1px solid var(--line);border-radius:10px;background:var(--tint)}
  .coverage-count {font-size:1.05rem;font-weight:600;margin:8px 0;font-variant-numeric:tabular-nums}
  .scope-controls {display:flex;gap:12px;flex-wrap:wrap;margin:14px 0}.scope-controls label {display:grid;gap:6px;font-size:0.875rem;min-width:0;flex:1}.scope-controls select,.scope-controls input {max-width:100%;min-width:0}
  .prepare,.technical,.revision-diff {border-top:1px solid var(--line);padding:14px 0;margin-top:12px} .prepare summary,.technical summary,.revision-diff summary {cursor:pointer;font-weight:600;font-size:.9rem}.prepare ol {padding-left:22px}.prepare li {margin:16px 0;font-size:0.875rem}.prepare p {color:var(--muted)}
  .profile-detail { padding: 12px 20px 20px; min-width: 0; }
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
  .stored { margin: 6px 0 12px; }
  .stored summary { display: inline-flex; align-items: center; min-height: 32px; color: var(--muted); font-weight: 600; cursor: pointer; }
  .stored summary:hover { color: var(--ink); }
  pre { overflow: auto; padding: 12px; border: 1px solid var(--line); border-radius: 8px; background: var(--bg); }
  @media (pointer: coarse) {
    .stored summary, .override-kinds label { min-height: 44px; }
    /* These stay list items, which keeps their triangle. */
    .prepare summary, .technical summary, .revision-diff summary { padding-block: 11px; }
  }
  @media (max-width: 900px) {
    .facts { grid-template-columns: 1fr; }
  }
  @media (max-width: 560px) {
    .profile-detail { padding: 8px 16px 16px; }
    .detail-head { flex-direction: column; }
    .history li { grid-template-columns: auto minmax(0, 1fr); }
    .history li > .muted { grid-column: 2; text-align: left; }
  }
</style>
