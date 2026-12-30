<script lang="ts">
  import { onMount } from 'svelte'
  import CollectionPanel from './CollectionPanel.svelte'
  import {
    cacheSoftwareMirror, getBranchPruneSetting, getSoftwareMirror, getYoloSetting, saveAdminSettings, setBranchPruneSetting, setSoftwareMirror, setYoloSetting,
    type AdminStatus, type BranchPruneSetting, type SoftwareMirrorStatus, type YoloSetting,
  } from './api'
  import { bytes } from './terminal/health'

  let { settings, role = 'owner', onerror }: { settings: AdminStatus['settings']; role?: string; onerror?: (e: unknown) => void } = $props()
  const isOwner = $derived(role === 'owner')

  let error = $state('')
  let saving = $state(false)
  let saved = $state('')
  // svelte-ignore state_referenced_locally (The form starts from the settings the page read and owns them from then on.)
  let form = $state({ ...settings })
  let yolo = $state<YoloSetting | null>(null)
  let yoloSaving = $state(false)
  let yoloNotice = $state('')
  let branchPrune = $state<BranchPruneSetting | null>(null)
  let branchPruneSaving = $state(false)
  let branchPruneNotice = $state('')
  let mirror = $state<SoftwareMirrorStatus | null>(null)
  let mirrorSaving = $state(false)
  let mirrorCaching = $state(false)
  let mirrorNotice = $state('')

  async function load() {
    try { yolo = await getYoloSetting() } catch { yolo = null }
    try { branchPrune = await getBranchPruneSetting() } catch { branchPrune = null }
    try { mirror = await getSoftwareMirror() } catch { mirror = null }
  }

  async function save(e: SubmitEvent) {
    e.preventDefault()
    saving = true
    saved = ''
    error = ''
    try {
      // An emptied days field means off, as its hint says; sent empty, the server would keep the old value.
      form.pruneServerEnvironmentsDays ||= 0
      await saveAdminSettings(form)
      saved = 'Sorted. Settings saved.'
    } catch (e) {
      error = e instanceof Error ? e.message : String(e)
      onerror?.(e)
    } finally {
      saving = false
    }
  }

  async function saveBranchPrune(event: Event) {
    if (!branchPrune) return
    const input = event.currentTarget as HTMLInputElement
    const afterWorktree = input.checked
    branchPruneSaving = true
    branchPruneNotice = ''
    error = ''
    try {
      branchPrune = await setBranchPruneSetting(afterWorktree)
      branchPruneNotice = afterWorktree ? 'The repository is updated to main and merged local branches are pruned after a worktree is removed.' : 'Automatic cleanup after a worktree is removed is off.'
    } catch (e) {
      input.checked = branchPrune.afterWorktree
      error = e instanceof Error ? e.message : String(e)
      onerror?.(e)
    } finally {
      branchPruneSaving = false
    }
  }

  async function saveYolo(event: Event) {
    if (!yolo) return
    const input = event.currentTarget as HTMLInputElement
    const allowed = input.checked
    yoloSaving = true
    yoloNotice = ''
    error = ''
    try {
      yolo = await setYoloSetting(allowed)
      yoloNotice = allowed ? 'YOLO is allowed on this server.' : 'YOLO is off on this server.'
    } catch (e) {
      input.checked = yolo.allowed
      error = e instanceof Error ? e.message : String(e)
      onerror?.(e)
    } finally {
      yoloSaving = false
    }
  }

  async function saveMirror(event: Event, field: 'enabled' | 'preferred' = 'enabled') {
    if (!mirror) return
    const input = event.currentTarget as HTMLInputElement
    const on = input.checked
    mirrorSaving = true
    mirrorNotice = ''
    error = ''
    try {
      mirror = await setSoftwareMirror({ [field]: on })
      mirrorNotice = field === 'preferred'
        ? (on ? 'Machines try this controller first.' : 'Machines try the registry first.')
        : (on ? 'Machines may fetch the reviewed artifact from this controller.' : 'The artifact mirror is off.')
    } catch (e) {
      input.checked = !!mirror[field]
      error = e instanceof Error ? e.message : String(e)
      onerror?.(e)
    } finally {
      mirrorSaving = false
    }
  }

  async function cacheMirror() {
    if (!mirror || mirrorCaching) return
    mirrorCaching = true
    mirrorNotice = ''
    error = ''
    try {
      mirror = await cacheSoftwareMirror()
      mirrorNotice = 'The reviewed artifact is cached.'
    } catch (e) {
      error = e instanceof Error ? e.message : String(e)
      onerror?.(e)
    } finally {
      mirrorCaching = false
    }
  }

  onMount(() => { void load() })
</script>

{#if error}<p class="notice bad" role="alert">{error}</p>{/if}
{#if isOwner}
  <CollectionPanel label="Instance settings" count="6 settings">
    {#snippet actions()}
      <button type="submit" form="admin-settings-form" class="btn primary" disabled={saving} aria-busy={saving}>{saving ? 'Saving…' : 'Save settings'}</button>
    {/snippet}
    {#snippet toolbar()}
      <p class="note">These settings apply to everyone on this instance. Only the owner can change the settings in this form.</p>
    {/snippet}
    <form id="admin-settings-form" class="instance-settings" onsubmit={save}>
      <fieldset>
        <legend>Background jobs</legend>
        <label class="check"><input type="checkbox" bind:checked={form.refreshEnabled} /> Six-hourly metadata refresh</label>
        <label class="check"><input type="checkbox" bind:checked={form.topicsEnabled} /> Daily skills.sh topic seed</label>
        <label class="field">
          <span>Prune empty reet-server reports older than (days; 1 unless changed, 0 keeps them)</span>
          <input type="number" min="0" max="3650" bind:value={form.pruneServerEnvironmentsDays} placeholder="0 = keep" />
        </label>
      </fieldset>
      <fieldset>
        <legend>Sharing and identity</legend>
        <label class="check"><input type="checkbox" bind:checked={form.linkListsEnabled} /> Let list owners share read-only links</label>
        <label class="check"><input type="checkbox" bind:checked={form.rollupIndividual} /> Show per-person usage in the team rollup</label>
        <label class="field">
          <span>Instance name</span>
          <input bind:value={form.instanceName} placeholder="Team library" autocomplete="off" />
        </label>
      </fieldset>
      {#if saved}<p class="saved" role="status">{saved}</p>{/if}
    </form>
  </CollectionPanel>
{:else}
  <section class="block" aria-labelledby="admin-settings">
    <h2 id="admin-settings">Instance settings</h2>
    <p class="muted">Only the owner can change these settings.</p>
    <dl class="readonly-settings">
      <div><dt>Six-hourly metadata refresh</dt><dd>{form.refreshEnabled ? 'On' : 'Off'}</dd></div>
      <div><dt>Daily skills.sh topic seed</dt><dd>{form.topicsEnabled ? 'On' : 'Off'}</dd></div>
      <div><dt>Read-only list links</dt><dd>{form.linkListsEnabled ? 'On' : 'Off'}</dd></div>
      <div><dt>Per-person rollup rows</dt><dd>{form.rollupIndividual ? 'On' : 'Off'}</dd></div>
      <div><dt>Empty reet-server reports</dt><dd>{form.pruneServerEnvironmentsDays > 0 ? `Pruned after ${form.pruneServerEnvironmentsDays} ${form.pruneServerEnvironmentsDays === 1 ? 'day' : 'days'}` : 'Kept'}</dd></div>
      <div><dt>Instance name</dt><dd>{form.instanceName || 'Not set'}</dd></div>
    </dl>
  </section>
{/if}
{#if (role === 'owner' || role === 'admin') && yolo}
<section class="block" aria-labelledby="admin-yolo">
  <h2 id="admin-yolo">Approvals</h2>
  <p class="muted">Lets people start sessions and Factory runs where the agent doesn't ask before acting. Each session needs its own confirmation. A Factory run needs one for all its stages.</p>
  <label class="check"><input type="checkbox" checked={yolo.allowed} disabled={yoloSaving} onchange={saveYolo} /> Allow YOLO</label>
  <p class="muted">Turning this off stops new YOLO starts on this server. In Factory, the agent at work finishes, and the next stage on YOLO waits for the person whose run it is. A chat already on YOLO carries on until reet restarts on its machine, then asks first. An agent on YOLO in its own terminal carries on until it ends.</p>
  <p class="muted" role="status">{yoloNotice || (yolo.changedBy ? `Last changed by ${yolo.changedBy}.` : 'Off unless an owner or admin allows it.')}</p>
</section>
{/if}
{#if (role === 'owner' || role === 'admin') && branchPrune}
<section class="block" aria-labelledby="admin-branch-prune">
  <h2 id="admin-branch-prune">Repository maintenance</h2>
  <p class="muted">After a worktree is removed, bring its source repository up to date with main, then prune the local branches whose work is already merged. The folder is only fast-forwarded: never when it has uncommitted changes, is on another branch or has diverged from main. Only the proven-safe set of branches is deleted: never unmerged work, the current or default branch, or one a worktree has checked out. Remote branches are left alone, and each run is recorded in Activity.</p>
  <label class="check"><input type="checkbox" checked={branchPrune.afterWorktree} disabled={branchPruneSaving} onchange={saveBranchPrune} /> Clean up after a worktree is removed (update main, prune merged branches)</label>
  <p class="muted" role="status">{branchPruneNotice || (branchPrune.changedBy ? `Last changed by ${branchPrune.changedBy}.` : 'On unless an owner or admin turns it off.')}</p>
</section>
{/if}
{#if (role === 'owner' || role === 'admin') && mirror}
<section class="block mirror" aria-labelledby="admin-software-mirror">
  <h2 id="admin-software-mirror">Software artifact mirror</h2>
  <p class="muted">Lets machines download the one reviewed OpenCode archive from this controller instead of the registry. Every machine still checks the pinned checksum before it installs anything.</p>
  <label class="check"><input type="checkbox" checked={mirror.enabled} disabled={mirrorSaving || mirrorCaching} onchange={e => saveMirror(e)} /> Serve the reviewed artifact to machines</label>
  <label class="check dep"><input type="checkbox" checked={mirror.enabled && !!mirror.preferred} disabled={!mirror.enabled || mirrorSaving || mirrorCaching} aria-describedby="admin-mirror-first-hint" onchange={e => saveMirror(e, 'preferred')} /> Download from this controller first</label>
  <p class="note" id="admin-mirror-first-hint">{mirror.enabled ? 'Best when machines reach this controller faster than the registry. If this controller is slow or has no copy, machines fall back to the registry.' : 'Turn the mirror on to use this.'}</p>
  {#if mirror.enabled && mirror.preferred && !mirror.cached}
    <p class="warnline"><span class="mark" aria-hidden="true">!</span><span>Not cached yet. The first download fills it, which can take a few minutes.</span></p>
  {/if}
  <p class="muted" role="status">{mirrorNotice || (mirror.cached ? `Cached ${mirror.version ?? 'the reviewed version'} (${bytes(mirror.size ?? 0)}).` : 'Not cached yet.')}</p>
  {#if !mirror.cached}
    <button class="btn" type="button" disabled={mirrorCaching || mirrorSaving} onclick={() => void cacheMirror()}>{mirrorCaching ? 'Caching…' : 'Cache the reviewed artifact now'}</button>
  {/if}
</section>
{/if}

<style>
  .block h2 { margin: 0 0 12px; font: 500 1.5rem/1.2 var(--serif); letter-spacing: -0.025em; }
  .notice { margin: 16px 0 0; padding: 8px 12px; border: 1px solid var(--line); border-radius: 8px; background: var(--card); }
  .notice.bad { border-color: var(--bad); }
  .block { margin-top: 24px; padding: clamp(16px, 3vw, 24px); border: 1px solid var(--line); border-radius: 12px; background: var(--card); min-width: 0; }
  .muted { margin: 8px 0 0; color: var(--muted); }
  form { display: grid; gap: 12px; margin-top: 12px; max-width: 460px; }
  .check { display: flex; align-items: center; gap: 8px; color: var(--muted); font-size: 0.9rem; }
  .check input { min-height: 0; width: 18px; height: 18px; accent-color: var(--accent); }
  .field { display: grid; gap: 4px; font-size: 0.9rem; color: var(--muted); }
  .field input { width: 100%; }
  .saved { color: var(--good); font-size: 0.875rem; margin: 0; }
  .note { margin: 0; color: var(--muted); font-size: 0.875rem; line-height: 1.45; }
  .instance-settings { max-width: none; margin-top: 0; gap: 16px; }
  .instance-settings fieldset { margin: 0; padding: 16px; border: 1px solid var(--line); border-radius: 8px; min-width: 0; }
  .instance-settings legend { padding: 0 5px; color: var(--muted); font-size: 0.875rem; font-weight: 600; }
  .instance-settings .check { min-height: 32px; }
  .mirror .check { min-height: 32px; }
  .mirror .check input { margin: 0; }
  .mirror .dep { margin-left: 26px; }
  .mirror .note { margin-left: 52px; max-width: 60ch; }
  .mirror .warnline { margin: 8px 0 0 26px; max-width: 60ch; display: flex; gap: 8px; align-items: flex-start; color: var(--warn); font-size: 0.875rem; line-height: 1.45; }
  .mirror .mark { flex: none; width: 20px; height: 20px; display: grid; place-items: center; border: 1px solid currentColor; border-radius: 50%; font-size: 0.875rem; font-weight: 700; line-height: 1; }
  .instance-settings .field { max-width: 24rem; }
  .readonly-settings { display: grid; grid-template-columns: repeat(auto-fit, minmax(180px, 1fr)); gap: 12px 24px; margin: 16px 0 0; }
  .readonly-settings dt { color: var(--muted); font-size: 0.875rem; font-weight: 600; }
  .readonly-settings dd { margin: 2px 0 0; overflow-wrap: anywhere; }
  @media (pointer: coarse) { .instance-settings .check, .mirror .check { min-height: 44px; } }
  @media (min-width: 900px) { .instance-settings { grid-template-columns: 1fr 1fr; align-items: start; } .instance-settings .saved { grid-column: 1 / -1; } }
</style>
