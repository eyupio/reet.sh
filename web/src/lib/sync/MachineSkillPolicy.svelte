<script lang="ts">
  import { tick } from 'svelte'
  import { ApiError, req, type SkillPolicy } from '../api'
  import CopyButton from '../CopyButton.svelte'
  import { agoLabel } from '../time'
  import { followBlocked, followLines, type FollowLook } from './followLibrary'

  const options = [
    { id: 'scan-only', name: 'Scan only', detail: 'Report what is installed. No automatic backups or skill changes.' },
    { id: 'backup-only', name: 'Backup only', detail: 'Review and save a private copy from this machine. Nothing is installed or removed.' },
    { id: 'follow-core', name: 'Follow Core', detail: 'Review the versions chosen under Core skills. Saving the mode is preview only; adding a skill needs a separate confirmation.' },
    { id: 'legacy', name: 'Follow library', detail: 'Install and update your Active skills, and take off Archived or Deleted ones, if the machine lets reet change its skills.' },
  ] as const
  /** As long as the server takes a machine's report (contentobs.FreshMillis). The page counts from its own read, so a scan
   *  that was nearly this old then can be up to 10 minutes old when saved from. */
  const FRESH_MS = 5 * 60_000
  const FOLD = 8
  let { agentId, host, policy, hostsVMs, canWrite, accounts, onsaved }:
    { agentId: string; host: string; policy: SkillPolicy; hostsVMs: boolean; canWrite: boolean; accounts: boolean; onsaved: (policy: SkillPolicy) => void } = $props()
  let choice = $state<SkillPolicy>()
  let selected = $derived(choice ?? policy)
  let saving = $state(false)
  let saved = $state<{ policy: SkillPolicy; text: string }>()
  let error = $state('')
  let stale = $state(false)
  let detail = $derived(selected === 'backup-only' && !accounts ? 'Private copies require a signed-in account.' : options.find(option => option.id === selected)?.detail)
  const detailID = $props.id()

  // Following the library changes files by itself, so what it would do there is read and named before it can be saved.
  const following = $derived(selected === 'legacy' && policy !== 'legacy')
  let look = $state<FollowLook>()
  let looks = $state(0)
  let reading = $state(false)
  let failed = $state(false)
  let readAt = $state(0)
  let now = $state(0)
  let unfolded = $state<Record<string, boolean>>({})
  let heading = $state<HTMLHeadingElement>()
  let againButton = $state<HTMLButtonElement>()
  // How long the page has had it, as this clock can be off from the server's.
  // After a refused save only a reload helps, so nothing about the scan is said to be in the way.
  const blocked = $derived(look && !stale ? followBlocked(host, look, now - readAt > FRESH_MS) : undefined)
  const why = $derived(reading || !look && !failed ? 'Looking at what is there…' : failed ? `Couldn't read what is on ${host}. Try again.` : blocked ?? '')
  const again = $derived(failed ? 'Try again' : blocked ? 'Check again' : '')
  const lines = $derived(look && !followBlocked(host, look, false) ? followLines(look.library) : [])

  async function readLook(signal: AbortSignal) {
    let next: FollowLook | undefined
    try {
      next = await (await req(`/api/v2/sync/skills/compare?agentId=${encodeURIComponent(agentId)}`, { signal }, true)).json()
    } catch {
      /* said beside the button */
    }
    if (signal.aborted) return
    const hadFocus = !!againButton && document.activeElement === againButton
    if (next) {
      look = next
      readAt = now = Date.now()
    }
    failed = !next
    reading = false
    await tick()
    if (hadFocus && !againButton) heading?.focus()
  }
  $effect(() => {
    if (!following) return
    looks
    reading = true
    const abort = new AbortController()
    void readLook(abort.signal)
    const clock = setInterval(() => (now = Date.now()), 15_000)
    return () => { abort.abort(); clearInterval(clock) }
  })

  async function save(event: SubmitEvent) {
    event.preventDefault()
    now = Date.now() // the clock below stands still while the computer sleeps
    if (!canWrite || saving || stale || selected === policy || following && why) return
    const next = selected
    saving = true
    saved = undefined
    error = ''
    try {
      const response = await req('/api/v2/sync/skills/policy', {
        method: 'PATCH', body: JSON.stringify({ agentId, expected: policy, policy: next }),
      })
      const result = await response.json() as { policy: SkillPolicy }
      onsaved(result.policy)
      choice = undefined
      saved = { policy: result.policy, text: next === 'legacy' ? `Saved. ${host} follows your library from its next check-in.` : 'Saved. No files changed by this setting.' }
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
      <label>
        <span>Skill mode</span>
        <select value={selected} aria-describedby={detailID} disabled={saving || stale}
          onchange={event => {
            choice = event.currentTarget.value as SkillPolicy
            saved = undefined
            error = ''
            look = undefined
            failed = false
          }}>
          {#each options as option (option.id)}<option value={option.id} disabled={option.id === 'backup-only' && !accounts}>{option.name}{option.id === 'backup-only' && !accounts ? ' (requires accounts)' : ''}</option>{/each}
        </select>
      </label>
      <p id={detailID}>{detail}</p>
      {#if policy === 'legacy' && selected !== 'legacy'}
        <p>Saving stops changes from your library at the next check-in. The skills on {host} stay as they are.</p>
      {/if}
      {#if following}
        <div class="look">
          <h5 tabindex="-1" bind:this={heading}>What this would do on {host}</h5>
          {#if look && lines.length}
            <p>From its scan {agoLabel(look.library.reportedAt ?? 0, now)}.</p>
            {#each lines as line}
              <div>
                <p class="label">{line.text}</p>
                {#if line.names.length}
                  <ul>{#each unfolded[line.text] ? line.names : line.names.slice(0, FOLD) as name}<li>{name}</li>{/each}</ul>
                {/if}
                {#if line.names.length > FOLD}
                  <button class="fold" type="button" aria-expanded={!!unfolded[line.text]} onclick={() => (unfolded[line.text] = !unfolded[line.text])}>{unfolded[line.text] ? 'Show fewer' : `Show all ${line.names.length}`}</button>
                {/if}
              </div>
            {/each}
            <p>{look.library.replace.length ? 'A copy whose files already match is left as it is. ' : ''}What it takes off is kept on {host} for 30 days. So is what it replaces, except a copy reet installed that nobody edited: your library has that one.</p>
            <p>This names skills only. A file or folder there without a SKILL.md is moved aside and kept too if it has the same name as one of your Active, Archived or Deleted skills.</p>
            {#if hostsVMs}<p>Its VMs take this mode too. They are not in this list.</p>{/if}
            <p>{host} must also let reet change its skills. If it does not yet, run this there:</p>
            <p class="command"><code>reet agent allow-apply on</code> <CopyButton compact text="reet agent allow-apply on" label="Copy command" /></p>
          {/if}
          {#if failed && !reading}
            <p id={`${detailID}-why`} class="error" role="alert">{why}</p>
          {:else}
            <p id={`${detailID}-why`} class:vh={!why} role="status">{why || lines.map(line => line.text).join(' · ')}</p>
          {/if}
        </div>
      {/if}
      <div class="controls">
        <button class="btn" type="submit" aria-disabled={selected === policy || saving || stale || following && !!why} aria-describedby={stale ? `${detailID}-error` : following ? `${detailID}-why` : undefined}>{saving ? 'Saving…' : following ? 'Follow library' : 'Save skill mode'}</button>
        {#if following && again}<button class="btn" type="button" bind:this={againButton} onclick={() => looks++}>{again}</button>{/if}
      </div>
      {#if error}<p class="error" role="alert" id={`${detailID}-error`}>{error}</p>{/if}
      <p class="receipt" role="status">{saved?.policy === policy ? saved.text : ''}</p>
    </form>
  {:else}
    <p><strong>{options.find(option => option.id === policy)?.name}.</strong> {detail}</p>
  {/if}
</section>

<style>
  .policy { display: grid; gap: 10px; grid-column: 1 / -1; min-width: 0; border-bottom: 1px solid var(--line); padding-bottom: 14px; }
  .policy-copy { display: grid; gap: 3px; }
  form { display: grid; gap: 7px; justify-items: start; }
  .controls { display: flex; flex-wrap: wrap; gap: 8px; }
  label { display: grid; gap: 3px; width: min(240px, 100%); }
  label span { font-size: .875rem; font-weight: 600; color: var(--ink); }
  .look { display: grid; gap: 8px; justify-items: start; width: 100%; max-width: 48rem; border-top: 1px solid var(--line); padding: 10px 0 8px; }
  h4, h5, p { margin: 0; overflow-wrap: anywhere; }
  h4, h5 { font-size: .9375rem; }
  p { max-width: 68ch; font-size: .875rem; line-height: 1.5; color: var(--muted); }
  strong, .label { color: var(--ink); }
  .label { font-weight: 600; }
  ul { margin: 2px 0 0; padding-inline-start: 18px; overflow-wrap: anywhere; }
  li { font-size: .875rem; line-height: 1.45; color: var(--muted); }
  .command { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
  code { color: var(--ink); }
  .fold { padding: 6px 0; border: 0; background: none; color: var(--accent-text); font-size: .875rem; text-decoration: underline; text-underline-offset: 2px; cursor: pointer; }
  button[aria-disabled="true"] { color: var(--muted); background: var(--line-soft); border-color: var(--line); cursor: default; }
  .error { color: var(--bad); }
  .receipt { color: var(--good); }
  .receipt:empty { display: none; }
  @media (pointer: coarse) { select, button { min-height: 44px; } }
</style>
