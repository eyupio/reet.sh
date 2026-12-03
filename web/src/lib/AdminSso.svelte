<script lang="ts">
  import { ApiError, saveAdminSso, signInEnded } from './api'
  import { adminRows, ssoBodyFrom, ssoFormFrom, ssoHelp, ssoRefusalField, type AdminSso, type SsoField, type SsoForm } from './sso'

  // `initial` is the status the page read beside its own, so the panel is there when the page first shows. Null (not read,
  // or off) leaves the panel out.
  let { role = 'owner', initial = null }: { role?: string; initial?: AdminSso | null } = $props()
  const isOwner = $derived(role === 'owner')

  // svelte-ignore state_referenced_locally (The panel starts from the status the page read and owns it from then on.)
  let ssoStatus = $state<AdminSso | null>(initial)
  // The owner's form. A refused save keeps what was typed and puts the server's sentence beside its field.
  // svelte-ignore state_referenced_locally (As above.)
  let ssoForm = $state<SsoForm | null>(role === 'owner' && initial?.enabled ? ssoFormFrom(initial) : null)
  let ssoFieldError = $state<{ field: SsoField | ''; message: string } | null>(null)
  let ssoSaving = $state(false)
  let ssoSaved = $state('')

  async function saveSso(e: Event) {
    e.preventDefault()
    if (!ssoForm || ssoSaving) return
    ssoSaving = true
    ssoSaved = ''
    ssoFieldError = null
    try {
      const answer = await saveAdminSso(ssoBodyFrom(ssoForm))
      // Keep what the server did not send (reachability, linked people) and take what it stored.
      ssoStatus = { ...(ssoStatus ?? {}), ...answer }
      ssoForm = ssoFormFrom(ssoStatus)
      ssoSaved = 'Saved. The next sign-in follows these settings.'
    } catch (err) {
      if (signInEnded(err)) return
      const field = err instanceof ApiError ? ssoRefusalField(err.field) : ''
      ssoFieldError = { field, message: err instanceof Error ? err.message : 'Could not save.' }
    } finally {
      ssoSaving = false
    }
  }
</script>

{#if ssoStatus?.enabled}
  <section class="block" aria-labelledby="sso-title">
    <h2 id="sso-title">Single sign-on</h2>
    {#if isOwner && ssoForm}
      <p class="muted">How people sign in through your identity provider. Only the owner changes these, and the next sign-in follows them: nothing restarts. The provider's address, client and secret stay in the server's environment.</p>
      <dl class="ssorows">
        {#each adminRows(ssoStatus).slice(0, 3) as row (row.label)}
          <div><dt>{row.label}</dt><dd class:bad={row.label === 'Provider' && !ssoStatus.reachable}>{row.value}</dd></div>
        {/each}
        <div><dt>Linked people</dt><dd>{ssoStatus.linked ?? 0}</dd></div>
      </dl>
      <form class="ssoform" onsubmit={saveSso}>
        {#snippet ssoMsg(f: SsoField)}
          {#if ssoFieldError?.field === f}<p class="error" id={`sso-err-${f}`} role="alert">{ssoFieldError.message}</p>{/if}
        {/snippet}
        <label class="field">
          <span>Button words</span>
          <input id="sso-label" bind:value={ssoForm.label} placeholder="Sign in with single sign-on" maxlength="100" autocomplete="off" aria-describedby="sso-help-label" aria-invalid={ssoFieldError?.field === 'label'} />
          <small class="muted" id="sso-help-label">{ssoHelp.label}</small>
          {@render ssoMsg('label')}
        </label>
        {#each [['passwordLogin', 'Allow password sign-in for everyone'], ['autoCreate', 'Create accounts for new people'], ['linkByEmail', 'Link first sign-ins by email address']] as [key, text] (key)}
          <div class="ssoswitch">
            <label class="check"><input type="checkbox" bind:checked={ssoForm[key as 'passwordLogin' | 'autoCreate' | 'linkByEmail']} aria-describedby={`sso-help-${key}`} /> {text}</label>
            <small class="muted" id={`sso-help-${key}`}>{ssoHelp[key as SsoField]}</small>
            {@render ssoMsg(key as SsoField)}
          </div>
        {/each}
        <label class="field">
          <span>Role for new people</span>
          <select id="sso-default-role" bind:value={ssoForm.defaultRole} aria-describedby="sso-help-defaultRole">
            <option value="viewer">Viewer</option>
            <option value="member">Member</option>
          </select>
          <small class="muted" id="sso-help-defaultRole">{ssoHelp.defaultRole}</small>
          {@render ssoMsg('defaultRole')}
        </label>
        {#each [['nameClaim', 'Name claim', 'name'], ['emailClaim', 'Email claim', 'email'], ['groupsClaim', 'Groups claim', 'groups'], ['scopes', 'Scopes', 'openid profile email']] as [key, text, hint] (key)}
          <label class="field">
            <span>{text}</span>
            <input id={`sso-${key}`} bind:value={ssoForm[key as 'nameClaim' | 'emailClaim' | 'groupsClaim' | 'scopes']} placeholder={hint} autocomplete="off" aria-describedby={`sso-help-${key}`} aria-invalid={ssoFieldError?.field === key} />
            <small class="muted" id={`sso-help-${key}`}>{ssoHelp[key as SsoField]}</small>
            {@render ssoMsg(key as SsoField)}
          </label>
        {/each}
        {#each [['adminGroups', 'Administrator groups'], ['memberGroups', 'Member groups'], ['viewerGroups', 'Viewer groups']] as [key, text] (key)}
          <label class="field">
            <span>{text}</span>
            <textarea id={`sso-${key}`} rows="3" bind:value={ssoForm[key as 'adminGroups' | 'memberGroups' | 'viewerGroups']} autocomplete="off" spellcheck="false" aria-describedby={`sso-help-${key}`} aria-invalid={ssoFieldError?.field === key}></textarea>
            <small class="muted" id={`sso-help-${key}`}>{ssoHelp[key as SsoField]}</small>
            {@render ssoMsg(key as SsoField)}
          </label>
        {/each}
        {#if ssoFieldError && !ssoFieldError.field}<p class="error" role="alert">{ssoFieldError.message}</p>{/if}
        {#if ssoSaved}<p class="saved" role="status">{ssoSaved}</p>{/if}
        <div><button type="submit" class="btn" disabled={ssoSaving}>{ssoSaving ? 'Saving…' : 'Save single sign-on settings'}</button></div>
      </form>
    {:else}
      <p class="muted">How people can sign in through your identity provider. Only the owner changes these, so they are shown here and not changed here.</p>
      <dl class="ssorows">
        {#each adminRows(ssoStatus) as row (row.label)}
          <div><dt>{row.label}</dt><dd class:bad={row.label === 'Provider' && !ssoStatus.reachable}>{row.value}</dd></div>
        {/each}
      </dl>
    {/if}
  </section>
{/if}

<style>
  .ssorows { display: grid; grid-template-columns: repeat(auto-fit, minmax(220px, 1fr)); gap: 12px 24px; margin: 16px 0 0; }
  .ssorows div { min-width: 0; }
  .ssorows dt { color: var(--muted); font-size: 0.875rem; font-weight: 600; }
  .ssorows dd { margin: 2px 0 0; overflow-wrap: anywhere; }
  .ssorows dd.bad { color: var(--bad); }
  .ssoform { display: grid; gap: 14px; margin-top: 16px; max-width: 640px; }
  .ssoform .field { display: grid; gap: 4px; }
  .ssoform small { font-size: 0.875rem; }
  .ssoswitch { display: grid; gap: 2px; }
  .block h2 { margin: 0 0 12px; font: 500 1.5rem/1.2 var(--serif); letter-spacing: -0.025em; }
  .block { margin-top: 24px; padding: clamp(16px, 3vw, 24px); border: 1px solid var(--line); border-radius: 12px; background: var(--card); min-width: 0; }
  .muted { margin: 8px 0 0; color: var(--muted); }
  .check { display: flex; align-items: center; gap: 8px; color: var(--muted); font-size: 0.9rem; }
  .check input { min-height: 0; width: 18px; height: 18px; accent-color: var(--accent); }
  .field { display: grid; gap: 4px; font-size: 0.9rem; color: var(--muted); }
  .field input { width: 100%; }
  .saved { color: var(--good); font-size: 0.875rem; margin: 0; }
  .error { margin: 8px 0 0; color: var(--bad); font-size: 0.875rem; }
</style>
