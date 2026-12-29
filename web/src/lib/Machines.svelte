<script lang="ts">
  import EnvironmentSync from './EnvironmentSync.svelte'
  import WorkspaceSkeleton from './terminal/WorkspaceSkeleton.svelte'
  import PageHeader from './PageHeader.svelte'
  import ProjectsBar from './ProjectsBar.svelte'
  import FleetSoftware from './FleetSoftware.svelte'
  import { onMount, type Component, type Snippet } from 'svelte'
  let { canWrite, accounts, monitoring=false, userId=0, timeZone = '', dateFormat = 'locale', onworkorder, onsignedout, ontitle }: { canWrite: boolean; accounts: boolean; monitoring?:boolean;userId?:number; timeZone?: string; dateFormat?: string; /** Takes a work order pasted in Start an agent to Factory's review. */ onworkorder?: (prompt: string, projectId: string) => void; onsignedout?: (e: unknown) => void; ontitle?: (title: string) => void } = $props()
  let error = $state(''), softwareOpen = $state(false)
  // A session address (?session=, ?agent= or view=terminal) opens the workspace. A bare /sessions reaches this page only for
  // someone without Sessions (a viewer, a token or an open instance), who gets the Machines page itself.
  const query = new URLSearchParams(location.search)
  // Without Sessions (not a writer in accounts mode) a session address shows the Machines page with its header too.
  // svelte-ignore state_referenced_locally
  const terminals = (location.pathname === '/sessions' && query.get('view') !== 'list' || query.get('view') === 'terminal') && accounts && canWrite
  // svelte-ignore state_referenced_locally
  const focus = (new URLSearchParams(location.search).get('machine') ?? '')
  const workspaceContext = query.get('theatre') !== '1' && !!(query.get('session') || query.get('agent'))
  let TerminalView = $state<Component<{userId?:number; ontitle?: (title: string) => void; onworkorder?: (prompt: string, projectId: string) => void}>>()
  onMount(()=>{let disposed=false;if(terminals&&accounts&&canWrite)void import('./terminal/TerminalWorkspace.svelte').then(module=>{if(!disposed)TerminalView=module.default}).catch(()=>{if(!disposed)error='Could not load the terminal workspace. Refresh this page to retry.'});return()=>{disposed=true}})
</script>
{#snippet header(tools: Snippet)}
  <PageHeader group="Machines" groupHref={focus ? '/machines' : undefined} title={focus || "Machines"} lede={focus ? "Inspect this machine's install locations and health, or continue in its terminal." : "The computers and servers your agents run on. Choose on each one's Skills tab what reet does with its skills."}
    sections={[{ label: 'Inventory & connection', href: '/machines', current: true }, { label: 'Sync', href: '/sync', current: false }]} sectionsLabel="Machines">
    <!-- Software is an action, not a place: beside the title at every width, so a phone does not open the folded menu first. -->
    {#snippet actions()}{#if accounts && canWrite}<button type="button" class="btn software" onclick={() => (softwareOpen = true)}>Software</button>{/if}{@render tools()}{/snippet}
  </PageHeader>
{/snippet}
{#if terminals && accounts && canWrite}{#if TerminalView}<TerminalView {userId} {ontitle} {onworkorder} />{:else if error}<p class="notice bad" role="alert">{error}</p>{:else}
  <WorkspaceSkeleton label="Loading the terminal workspace" context={workspaceContext} />
  {/if}{:else}
<EnvironmentSync {header} {canWrite} {accounts} {timeZone} {dateFormat} monitorAccess={monitoring} terminalAccess={accounts&&canWrite} {onworkorder} {onsignedout} startConnect={location.hash === '#connect-machine'}>
  {#snippet tokenSetup()}<p>Use the token configured for this instance when the CLI asks. Instances without authentication do not require one.</p>{/snippet}
</EnvironmentSync>
{/if}
{#if softwareOpen}<FleetSoftware onclose={() => (softwareOpen = false)} />{/if}
{#if !terminals && accounts && canWrite}
  <details class="projects-drawer">
    <summary>Projects</summary>
    <ProjectsBar {canWrite} {accounts} {onworkorder} {onsignedout} />
  </details>
{/if}
<style>
 p {font-size:0.875rem;color:var(--muted)}
 .software {min-height:40px}
 .projects-drawer {margin:20px 0 0;border-top:1px solid var(--line);padding-top:12px}
 .projects-drawer > summary {cursor:pointer;color:var(--muted);font-size:0.875rem;font-weight:600;min-height:32px}
 @media(pointer:coarse),(max-width:650px){.software{min-height:44px}}
 @media(pointer:coarse){.projects-drawer > summary{padding:12px 0}}
</style>
