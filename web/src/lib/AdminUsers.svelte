<script lang="ts">
  import Skeleton from './Skeleton.svelte'
  import { onMount } from 'svelte'
  import CollectionPanel from './CollectionPanel.svelte'
  import { ADMIN_USER_SCOPES, adminUserCountLabel, adminUserMatchesSearch, adminUserRoleCounts } from './adminUsers'
  import { createInvite, deleteAdminUser, listAdminUsers, resetUserPassword, revokeUserTokens, transferOwner, updateAdminUser, type UserMeta } from './api'
  import ConfirmDialog from './ConfirmDialog.svelte'
  import CopyButton from './CopyButton.svelte'
  import Sentence from './Sentence.svelte'
  import { elapsed } from './time'

  let { role = 'owner', currentEmail = '', onerror }: { role?: string; currentEmail?: string; onerror?: (e: unknown) => void } = $props()

  let users = $state<UserMeta[]>([])
  let usersError = $state('')
  let usersLoading = $state(true)
  let userQuery = $state('')
  let userScope = $state<'all' | 'owner' | 'admin' | 'member' | 'viewer'>('all')
  const searchedUsers = $derived(users.filter(user => adminUserMatchesSearch(user, userQuery)))
  const userCounts = $derived(adminUserRoleCounts(searchedUsers))
  const shownUsers = $derived(searchedUsers.filter(user => userScope === 'all' || user.role === userScope))
  const userCountLabel = $derived(usersLoading ? 'Reading people…' : adminUserCountLabel(shownUsers.length, users.length))
  let inviteEmail = $state('')
  let inviteRole = $state('member')
  let inviteLink = $state('')
  let inviteExpires = $state(0)
  let inviteEmailed = $state(false)
  let resetPassword = $state('')
  let resetNotice = $state('')
  let resetName = $state('')
  let deleteNotice = $state('')
  let busyID = $state(0)
  let confirmAction = $state<{ kind: 'delete' | 'transfer' | 'disable' | 'reset' | 'revoke'; user: UserMeta } | null>(null)
  const confirmText = {
    delete: ['Delete', 'Their library, tokens and sessions are deleted. Transfer ownership first if this is the owner.'],
    transfer: ['Transfer', 'You become an admin and they become the owner. You can transfer it back later.'],
    disable: ['Disable', 'They are signed out, their terminals end and every API token they have is revoked. Enabling them again does not bring the tokens back.'],
    reset: ['Reset password', 'Their API tokens are revoked. With a mail server they are sent a reset link; without one their password is replaced now and you are shown the new one.'],
    revoke: ['Revoke tokens', 'Every API token they have stops working at once. They can make new ones.'],
  } as const
  const confirmTitle = (a: { kind: keyof typeof confirmText; user: UserMeta }) =>
    a.kind === 'delete' ? `Delete ${a.user.name}?` : a.kind === 'transfer' ? `Make ${a.user.name} the owner?` : a.kind === 'disable' ? `Disable ${a.user.name}?` : a.kind === 'reset' ? `Reset ${a.user.name}’s password?` : `Revoke ${a.user.name}’s tokens?`

  async function loadUsers() {
    usersLoading = true
    try {
      users = (await listAdminUsers()).users
      usersError = ''
    } catch (e) {
      usersError = e instanceof Error ? e.message : String(e)
      onerror?.(e)
    } finally {
      usersLoading = false
    }
  }

  function lastActiveLabel(user: UserMeta): string {
    if (!user.lastActive) return 'Never active'
    const age = elapsed(user.lastActive)
    return age === 'just now' ? 'Active just now' : `Active ${age} ago`
  }

  function canManage(user: UserMeta): boolean {
    if (user.email === currentEmail || user.role === 'owner') return false
    if (role === 'admin' && user.role === 'admin') return false
    return true
  }

  function roleOptions(user: UserMeta): string[] {
    const options = ['member', 'viewer']
    if (role === 'owner' && user.role !== 'owner') options.push('admin')
    return options
  }

  async function saveRole(user: UserMeta, newRole: string, select: HTMLSelectElement) {
    if (newRole === user.role) return
    busyID = user.id
    try {
      users = (await updateAdminUser({ id: user.id, role: newRole })).users
      usersError = ''
    } catch (e) {
      select.value = user.role
      usersError = e instanceof Error ? e.message : String(e)
      onerror?.(e)
    } finally {
      busyID = 0
    }
  }

  async function toggleDisabled(user: UserMeta) {
    busyID = user.id
    try {
      users = (await updateAdminUser({ id: user.id, disabled: user.disabledAt === undefined || user.disabledAt === 0 })).users
      usersError = ''
    } catch (e) {
      usersError = e instanceof Error ? e.message : String(e)
      onerror?.(e)
    } finally {
      busyID = 0
    }
  }

  async function resetPasswordFor(user: UserMeta) {
    busyID = user.id
    resetPassword = ''
    resetNotice = ''
    try {
      const r = await resetUserPassword(user.id)
      if (r.emailed) {
        resetNotice = `A reset link is on its way to ${r.email || user.email}.`
      } else {
        resetPassword = r.password || ''
        resetName = user.name
      }
      usersError = ''
    } catch (e) {
      usersError = e instanceof Error ? e.message : String(e)
      onerror?.(e)
    } finally {
      busyID = 0
    }
  }

  async function revokeTokensFor(user: UserMeta) {
    busyID = user.id
    try {
      await revokeUserTokens(user.id)
      await loadUsers()
    } catch (e) {
      usersError = e instanceof Error ? e.message : String(e)
      onerror?.(e)
    } finally {
      busyID = 0
    }
  }

  async function invite() {
    if (!inviteEmail.trim()) return
    busyID = -1
    inviteLink = ''
    try {
      const r = await createInvite(inviteEmail.trim(), inviteRole)
      inviteLink = location.origin + r.url
      inviteExpires = r.expiresAt
      inviteEmailed = Boolean(r.emailed)
      inviteEmail = ''
      usersError = ''
    } catch (e) {
      usersError = e instanceof Error ? e.message : String(e)
      onerror?.(e)
    } finally {
      busyID = 0
    }
  }

  async function runConfirmed() {
    const action = confirmAction
    confirmAction = null
    if (!action) return
    busyID = action.user.id
    if (action.kind === 'disable') return void toggleDisabled(action.user)
    if (action.kind === 'reset') return void resetPasswordFor(action.user)
    if (action.kind === 'revoke') return void revokeTokensFor(action.user)
    try {
      if (action.kind === 'delete') {
        deleteNotice = await deleteAdminUser(action.user.id)
        await loadUsers()
      } else {
        users = (await transferOwner(action.user.id)).users
        location.reload()
        return
      }
      usersError = ''
    } catch (e) {
      usersError = e instanceof Error ? e.message : String(e)
      onerror?.(e)
    } finally {
      busyID = 0
    }
  }

  onMount(() => { void loadUsers() })
</script>

<section class="block" aria-labelledby="admin-invite">
  <h2 id="admin-invite">Invite someone</h2>
  <p class="muted">Send a link yourself, or let the instance email it when a mail server is set.</p>
  <div class="invite">
    <label for="invite-email">Invite by email</label>
    <div class="invite-row">
      <input id="invite-email" bind:value={inviteEmail} type="email" placeholder="sam@example.com" />
      <label class="vh" for="invite-role">Invite role</label>
      <select id="invite-role" bind:value={inviteRole}>
        <option value="member">Member</option>
        <option value="viewer">Viewer</option>
        {#if role === 'owner'}<option value="admin">Admin</option>{/if}
      </select>
      <button type="button" class="btn" onclick={invite} disabled={busyID !== 0 || !inviteEmail.trim()}>Create invite</button>
    </div>
    {#if inviteLink}
      <div class="fresh">
        <p>{inviteEmailed ? `Invitation queued for email. You can also send this link.` : `Send this link.`} It expires {new Date(inviteExpires).toLocaleString()}.</p>
        <div class="tokenline">
          <code>{inviteLink}</code>
          <CopyButton text={inviteLink} />
        </div>
      </div>
    {/if}
  </div>

  {#if resetNotice}
    <div class="fresh"><p>{resetNotice}</p></div>
  {/if}
  {#if resetPassword}
    <div class="fresh">
      <p>Temporary password for {resetName}. Copy it now.</p>
      <div class="tokenline">
        <code>{resetPassword}</code>
        <CopyButton text={resetPassword} />
        <button type="button" class="btn quiet" onclick={() => (resetPassword = '')}>Dismiss</button>
      </div>
    </div>
  {/if}
</section>

{#if deleteNotice}<p class="muted" role="status"><Sentence text={`Account deleted. ${deleteNotice}`} /></p>{/if}
{#if usersError}<p class="error" role="alert">{usersError} <button type="button" class="btn quiet" onclick={loadUsers}>Try again</button></p>{/if}
<CollectionPanel label="Users" count={userCountLabel}>
  {#snippet actions()}
    <button type="button" class="btn quiet" onclick={loadUsers} disabled={usersLoading}>Refresh</button>
  {/snippet}
  {#snippet toolbar()}
    <div class="user-toolbar">
      <label class="user-search">Search people
        <input type="search" bind:value={userQuery} placeholder="Name, email or role" />
      </label>
      <div class="user-scopes" role="group" aria-label="Show people">
        {#each ADMIN_USER_SCOPES as item (item.id)}
          <button type="button" class="scope" aria-pressed={userScope === item.id} onclick={() => (userScope = item.id)}>{item.label}<small>{userCounts[item.id]}</small></button>
        {/each}
      </div>
    </div>
  {/snippet}

  {#if usersLoading}
    <Skeleton label="Reading people…" shape="lines" count={4} />
  {:else if shownUsers.length === 0}
    <div class="state-block">
      <h2>{users.length === 0 ? 'No people yet.' : 'No person matches that search or role.'}</h2>
      <p>{users.length === 0 ? 'Invite someone above and they appear here.' : 'Try another search or show everyone.'}</p>
      {#if users.length > 0}<button type="button" class="btn" onclick={() => { userQuery = ''; userScope = 'all' }}>Clear filters</button>{/if}
    </div>
  {:else}
    <div class="user-list">
      {#each shownUsers as user (user.id)}
        <div class="user-row" class:disabled={user.disabledAt}>
          <div class="user-identity">
            <strong>{user.name}{#if user.email === currentEmail} <span class="you">you</span>{/if}</strong>
            <small>{user.email}</small>
          </div>
          <div class="user-meta">
            {#if !(canManage(user) && role === 'owner')}<span class="role-badge">{user.role}</span>{/if}
            <span>{user.tokens} {user.tokens === 1 ? 'token' : 'tokens'}</span>
            <span title={user.lastActive ? new Date(user.lastActive).toLocaleString() : undefined}>{lastActiveLabel(user)}</span>
            {#if user.disabledAt}<span class="disabled-badge">Disabled</span>{/if}
          </div>
          <div class="user-tools">
            {#if canManage(user) && role === 'owner'}
              <select aria-label={`Instance role for ${user.name}`} value={user.role} onchange={(e) => saveRole(user, e.currentTarget.value, e.currentTarget)} disabled={busyID === user.id}>
                {#each roleOptions(user) as option}
                  <option value={option} selected={option === user.role}>{option}</option>
                {/each}
              </select>
            {/if}
            {#if canManage(user)}
              <details class="user-actions"><summary>Manage {user.name}</summary><div>
                <button type="button" class="btn quiet" onclick={() => (user.disabledAt ? toggleDisabled(user) : (confirmAction = { kind: 'disable', user }))} disabled={busyID === user.id}>
                  {user.disabledAt ? 'Enable' : 'Disable'}
                </button>
                <button type="button" class="btn quiet" onclick={() => (confirmAction = { kind: 'reset', user })} disabled={busyID === user.id}>Reset password</button>
                <button type="button" class="btn quiet" onclick={() => (confirmAction = { kind: 'revoke', user })} disabled={busyID === user.id}>Revoke tokens</button>
                {#if role === 'owner'}
                  <button type="button" class="btn quiet" onclick={() => (confirmAction = { kind: 'transfer', user })} disabled={busyID === user.id}>Make owner</button>
                  <button type="button" class="btn quiet danger" onclick={() => (confirmAction = { kind: 'delete', user })} disabled={busyID === user.id}>Delete</button>
                {/if}
              </div></details>
            {/if}
          </div>
        </div>
      {/each}
    </div>
  {/if}
</CollectionPanel>

{#if confirmAction}
  <ConfirmDialog
    title={confirmTitle(confirmAction)}
    body={confirmText[confirmAction.kind][1]}
    confirmLabel={confirmText[confirmAction.kind][0]}
    danger={confirmAction.kind !== 'transfer'}
    onconfirm={runConfirmed}
    oncancel={() => (confirmAction = null)}
  />
{/if}

<style>
  .block h2 { margin: 0 0 12px; font: 500 1.5rem/1.2 var(--serif); letter-spacing: -0.025em; }
  .block { margin-top: 24px; padding: clamp(16px, 3vw, 24px); border: 1px solid var(--line); border-radius: 12px; background: var(--card); min-width: 0; }
  .muted { margin: 8px 0 0; color: var(--muted); }
  .error { margin: 8px 0 0; color: var(--bad); font-size: 0.875rem; }
  .invite { margin-top: 12px; }
  .invite > label { display: block; margin-bottom: 4px; color: var(--muted); font-size: 0.875rem; }
  .invite-row { display: flex; gap: 8px; flex-wrap: wrap; }
  .invite-row input { flex: 1; min-width: 180px; }
  .fresh { margin-top: 12px; padding: 12px; border: 1px solid var(--accent); border-radius: 8px; background: var(--tint); }
  .fresh p { margin: 0 0 8px; font-size: 0.875rem; }
  .tokenline { display: flex; align-items: flex-start; gap: 8px; flex-wrap: wrap; }
  .tokenline code { flex: 1; min-width: 0; overflow-wrap: anywhere; font-size: 0.875rem; }
  .you { margin-left: 4px; color: var(--muted); font-size: 0.875rem; font-weight: 500; }
  .user-toolbar { display: flex; align-items: flex-end; flex-wrap: wrap; gap: 12px 16px; }
  .user-search { flex: 1 1 240px; display: grid; gap: 6px; color: var(--muted); font-size: 0.875rem; }
  .user-search input { width: 100%; }
  .user-scopes { display: flex; align-items: center; flex-wrap: wrap; gap: 6px; }
  .scope { min-height: 36px; padding: 5px 10px; border: 1px solid var(--line); border-radius: 8px; background: transparent; color: var(--muted); font: inherit; font-size: 0.875rem; cursor: pointer; }
  .scope:hover { border-color: var(--muted); color: var(--ink); }
  .scope[aria-pressed='true'] { background: var(--tint); border-color: var(--accent); color: var(--ink); font-weight: 600; }
  .scope small { margin-left: 5px; font-size: 0.875rem; font-variant-numeric: tabular-nums; }
  .user-list { display: grid; }
  .user-row { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 6px 16px; align-items: start; padding: 16px 2px; border-top: 1px solid var(--line-soft); }
  .user-row:first-child { border-top: 0; }
  .user-row.disabled strong { color: var(--muted); }
  .user-identity { min-width: 0; }
  .user-identity strong { display: block; overflow-wrap: anywhere; }
  .user-identity small { display: block; color: var(--muted); font-size: 0.875rem; overflow-wrap: anywhere; }
  .user-meta { grid-column: 1; display: flex; flex-wrap: wrap; align-items: center; gap: 4px 12px; color: var(--muted); font-size: 0.875rem; font-variant-numeric: tabular-nums; }
  .role-badge, .disabled-badge { border: 1px solid var(--line); border-radius: 6px; padding: 2px 8px; color: var(--ink); font-size: 0.875rem; }
  .disabled-badge { color: var(--bad); border-color: color-mix(in srgb, var(--bad) 35%, var(--line)); }
  .user-tools { grid-column: 2; grid-row: 1 / span 2; display: flex; flex-direction: column; align-items: flex-end; gap: 6px; }
  .user-tools select { width: auto; }
  .user-actions { min-width: 140px; }
  .user-actions > summary { cursor: pointer; min-height: 44px; padding: 8px 0; font-size: 0.875rem; }
  .user-actions > div { display: grid; gap: 6px; padding-top: 8px; }
  .state-block { padding: 24px 0 16px; max-width: 58ch; }
  .state-block h2 { font: 500 1.25rem/1.2 var(--serif); letter-spacing: -0.02em; margin: 0; }
  .state-block p { margin: 6px 0 12px; color: var(--muted); }
  @media (max-width: 650px) { .user-row { grid-template-columns: 1fr; } .user-tools { grid-column: 1; grid-row: auto; align-items: flex-start; } .user-search { flex-basis: 100%; } }
  @media (pointer: coarse) { .scope, .user-search input { min-height: 44px; } }
  @media (prefers-reduced-motion: no-preference) { .scope, .user-row { transition: background-color 0.15s, border-color 0.15s, color 0.15s; } }
</style>
