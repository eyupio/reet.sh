<script lang="ts">
  import Skeleton from './Skeleton.svelte'
  import { onMount } from 'svelte'
  import PageHeader from './PageHeader.svelte'
  import { getAdminSso, getAdminStatus, type AdminStatus } from './api'
  import type { AdminSso as SsoStatus } from './sso'
  import AdminActivity from './AdminActivity.svelte'
  import AdminEmail from './AdminEmail.svelte'
  import AdminEnvironments from './AdminEnvironments.svelte'
  import AdminSystemSkills from './AdminSystemSkills.svelte'
  import AdminNotifications from './AdminNotifications.svelte'
  import AdminOperatorTokens from './AdminOperatorTokens.svelte'
  import AdminOverview from './AdminOverview.svelte'
  import AdminSettings from './AdminSettings.svelte'
  import AdminSso from './AdminSso.svelte'
  import AdminTeam from './AdminTeam.svelte'
  import AdminTickets from './AdminTickets.svelte'
  import AdminUsers from './AdminUsers.svelte'
  import Backups from './Backups.svelte'
  import ControllerMove from './ControllerMove.svelte'

  let {
    onerror, role = 'owner', accounts = false, currentEmail = '', supportDesk = false, timeZone = '', dateFormat = 'locale',
  }: { onerror?: (e: unknown) => void; role?: string; accounts?: boolean; currentEmail?: string; supportDesk?: boolean; timeZone?: string; dateFormat?: string } = $props()

  // svelte-ignore state_referenced_locally (Account mode is fixed for this page.)
  const sections = [
    { key: 'overview', label: 'Overview' }, { key: 'environments', label: 'Environments' }, { key: 'system-skills', label: 'System skills' },
    ...(accounts ? [{ key: 'users', label: 'Users' }, { key: 'team', label: 'Team usage' }] : []),
    ...(supportDesk ? [{ key: 'support', label: 'Support' }] : []), { key: 'email', label: 'Email' }, { key: 'notifications', label: 'Notifications' }, { key: 'backups', label: 'Backups' }, ...(role === 'owner' ? [{ key: 'move', label: 'Move' }] : []), ...(accounts && role === 'owner' ? [{ key: 'operator', label: 'Operator tokens' }] : []), { key: 'settings', label: 'Instance settings' }, { key: 'activity', label: 'Activity' },
  ]
  const legacy: Record<string, string> = { 'admin-overview': 'overview', 'admin-envs': 'environments', 'admin-users': 'users', 'admin-team': 'team', 'admin-backups': 'backups', 'admin-settings': 'settings', 'admin-events': 'activity' }
  const requested = legacy[location.hash.slice(1)] || location.pathname.split('/')[2] || 'overview'
  const section = requested === 'move' || sections.some(s => s.key === requested) ? requested : 'overview'
  const sectionTitle = section === 'move' ? 'Move' : sections.find(s => s.key === section)!.label
  const descriptions: Record<string, string> = {
    'system-skills': 'Maintain the guidance Gaffer recommends across sessions and Factory stages.',
    overview: 'Keep the place running reet. Check health, jobs and storage.',
    environments: 'Inspect scanned machines and agent reports, with server heartbeats kept separate.',
    users: 'Invite people and manage their access.',
    team: 'See which skills are earning their keep and where shared lists need attention.',
    support: 'Answer support tickets from people and teams, assign them and keep notes.',
    notifications: 'Set what staff and people are told by default, and for which staff roles.',
    email: 'Set the one mail server every message goes through, and watch the outbox.',
    backups: 'Protect the whole instance with encrypted backups.',
    move: 'Move this controller to another machine or bring an existing controller here.',
    operator: 'Give whoever looks after this controller a token that does their upkeep and nothing more.',
    settings: 'Set background jobs, sharing rules and usage privacy for this instance.',
    activity: 'Recent changes across the instance.',
  }

  let status = $state<AdminStatus | null>(null)
  let sso = $state<SsoStatus | null>(null)

  let error = $state('')
  let loading = $state(true)

  async function load() {
    loading = true
    try {
      // The single sign-on status is read beside the page's own, so its panel is there when the page first shows. It is
      // read-only and an addition: if it cannot be read the panel is simply not shown.
      const [r, s] = await Promise.all([getAdminStatus(), accounts && section === 'users' ? getAdminSso().catch(() => null) : null])
      status = r
      sso = s
      error = ''
    } catch (e) {
      error = e instanceof Error ? e.message : String(e)
      onerror?.(e)
    } finally {
      loading = false
    }
  }

  onMount(() => {
    history.replaceState(null, '', `/admin/${section}`)
    document.title = `${sectionTitle} · Admin · reet.sh`
    void load()
    return () => {
      document.title = 'reet.sh – your whole AI setup, on every machine'
    }
  })
</script>

<div class="admin">
  <PageHeader group="Instance administration" title={sectionTitle} titleId="admin-title" lede={descriptions[section]} sectionsLabel="Instance administration" sections={sections.map(s => ({ label: s.label, href: `/admin/${s.key}`, current: section === s.key }))}>
    {#snippet actions()}{#if accounts}<a class="btn" href="/account/profile">Your personal settings</a>{/if}{/snippet}
  </PageHeader>

  {#if loading}
    <Skeleton label="Loading the administration page…" shape="cards" count={3} />
  {:else if !status}
    <p class="notice bad" role="alert">{error || 'Could not load the admin status.'} <button type="button" class="btn quiet" onclick={() => void load()}>Try again</button></p>
  {:else}
    {#if section === 'system-skills'}<AdminSystemSkills/>
    {:else if section === 'overview'}<AdminOverview {status} />
    {/if}
    {#if section === 'environments'}<AdminEnvironments {status} />{/if}

    {#if accounts && section === 'users'}
      <AdminSso {role} initial={sso} />
      <AdminUsers {role} {currentEmail} {onerror} />
    {/if}

    {#if section === 'team'}<AdminTeam {currentEmail} {onerror} />{/if}
    {#if section === 'support'}
    <div id="admin-support">
      <AdminTickets {onerror} />
    </div>
    {/if}
    {#if section === 'notifications'}
    <div id="admin-notifications">
      <AdminNotifications {role} {onerror} />
    </div>
    {/if}
    {#if section === 'email'}
    <div id="admin-email">
      <AdminEmail {role} {onerror} {timeZone} {dateFormat} />
    </div>
    {/if}
    {#if section === 'backups'}
    <div id="admin-backups">
      <Backups {onerror} {role} admin {timeZone} {dateFormat} />
    </div>

    {/if}
    {#if section === 'move'}
      <ControllerMove {onerror} {role} {timeZone} {dateFormat} />
    {/if}
    {#if section === 'operator'}
      <AdminOperatorTokens {onerror} {timeZone} {dateFormat} />
    {/if}
    {#if section === 'settings'}<AdminSettings settings={status.settings} {role} {onerror} />{/if}
    {#if section === 'activity'}<AdminActivity events={status.events} />{/if}
  {/if}
</div>

<style>
  .admin { padding-top: 4px; }
  #admin-backups { scroll-margin-top: 24px; }
  .notice { margin: 16px 0 0; padding: 8px 12px; border: 1px solid var(--line); border-radius: 8px; background: var(--card); }
  .notice.bad { border-color: var(--bad); }
</style>
