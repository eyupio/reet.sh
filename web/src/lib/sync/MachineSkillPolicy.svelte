<script lang="ts">
  import { ApiError, req, type SkillPolicy } from '../api'

  const options = [
    { id: 'scan-only', name: 'Scan only', detail: 'Report what is installed. No automatic backups or skill changes.' },
    { id: 'backup-only', name: 'Backup only', detail: 'Review and save a private copy from this machine. Nothing is installed or removed.' },
    { id: 'follow-core', name: 'Follow Core', detail: 'Review the versions chosen under Core skills. Saving the mode is preview only; adding a skill needs a separate confirmation.' },
  ] as const
  const legacy = 'Use the existing library sync, subject to local permission.'
  let { agentId, host, policy, canWrite, accounts, onsaved }:
    { agentId: string; host: string; policy: SkillPolicy; canWrite: boolean; accounts: boolean; onsaved: (policy: SkillPolicy) => void } = $props()
  let choice = $state<SkillPolicy>()
  let selected = $derived(choice ?? policy)
  let saving = $state(false)
  let saved = $state(false)
  let error = $state('')
  let stale = $state(false)
  let detail = $derived(selected === 'backup-only' && !accounts ? 'Private copies require a signed-in account.' : options.find(option => option.id === selected)?.detail ?? legacy)
  const detailID = $props.id()

  async function save(event: SubmitEvent) {
    event.preventDefault()
    if (!canWrite || saving || stale || selected === policy || selected === 'legacy') return
    const next = selected
    saving = true
    saved = false
    error = ''
    try {
      const response = await req('/api/v2/sync/skills/policy', {
        method: 'PATCH', body: JSON.stringify({ agentId, expected: policy, policy: next }),
      })
      const result = await response.json() as { policy: SkillPolicy }
      onsaved(result.policy)
      choice = undefined
      saved = true
    } catch (e) {
      stale = !(e instanceof ApiError) || e.status === 409 || e.status === 404
      error = e instanceof ApiError && e.status === 403
        ? 'This account cannot change the machine’s setting.'
        : stale ? 'The saved setting could not be confirmed. Reload this page before saving again.'
          : 'Could not save this setting. Try again.'
    } finally {
      saving = false
    }
  }
</script>

<section class="policy" aria-label="Skill settings">
  <div class="policy-copy">
    <h4>Skill settings</h4>
    <p>Only for <strong>{host}</strong>. This does not grant permission to write files on the machine.</p>
  </div>
  {#if canWrite}
    <form onsubmit={save}>
      <div class="controls">
        <label>
          <span>Skill mode</span>
          <select value={selected} aria-describedby={detailID} disabled={saving || stale}
            onchange={event => {
              choice = event.currentTarget.value as SkillPolicy
              saved = false
              error = ''
            }}>
            {#if policy === 'legacy'}<option value="legacy">Existing sync</option>{/if}
            {#each options as option (option.id)}<option value={option.id} disabled={option.id === 'backup-only' && !accounts}>{option.name}{option.id === 'backup-only' && !accounts ? ' (requires accounts)' : ''}</option>{/each}
          </select>
        </label>
        <button class="btn" type="submit" aria-disabled={selected === policy || saving || stale}>{saving ? 'Saving…' : 'Save skill mode'}</button>
      </div>
      <p id={detailID}>{detail}</p>
      {#if policy === 'legacy' && selected !== 'legacy'}
        <p class="warning">Saving stops existing library sync from the next check-in. It leaves files in place and you won’t be able to switch back to Existing sync here.</p>
      {/if}
      {#if error}<p class="error" role="alert">{error}</p>{/if}
      <p class="receipt" role="status">{saved ? 'Saved. No files changed by this setting.' : ''}</p>
    </form>
  {:else}
    <p><strong>{options.find(option => option.id === policy)?.name ?? 'Existing sync'}.</strong> {detail}</p>
  {/if}
</section>

<style>
  .policy { display: grid; gap: 10px; grid-column: 1 / -1; min-width: 0; border-bottom: 1px solid var(--line); padding-bottom: 14px; }
  .policy-copy { display: grid; gap: 3px; }
  form { display: grid; gap: 7px; justify-items: start; }
  .controls { display: flex; flex-wrap: wrap; align-items: end; gap: 8px; width: 100%; }
  label { display: grid; gap: 3px; flex: 0 1 240px; min-width: 0; }
  label span { font-size: .875rem; font-weight: 600; color: var(--ink); }
  h4, p { margin: 0; overflow-wrap: anywhere; }
  h4 { font-size: .9375rem; }
  p { max-width: 68ch; font-size: .875rem; line-height: 1.5; color: var(--muted); }
  strong { color: var(--ink); }
  button[aria-disabled="true"] { color: var(--muted); background: var(--line-soft); border-color: var(--line); cursor: default; }
  .warning { color: var(--warn); }
  .error { color: var(--bad); }
  .receipt { color: var(--good); }
  .receipt:empty { display: none; }
  @media (pointer: coarse) { select, button { min-height: 44px; } }
</style>
