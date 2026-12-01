<script lang="ts">
  import type { AdminStatus } from './api'
  import { groupLabel } from './machines'

  let { status }: { status: AdminStatus } = $props()

  const environmentHosts = $derived([...new Set((status.environments ?? []).filter(env => !env.agent.startsWith('reet')).map(env => env.host))])
  const serverReports = $derived((status.environments ?? []).filter(env => env.agent.startsWith('reet')).sort((a, b) => b.lastSeen - a.lastSeen))

  function when(value: string): string {
    const n = Number(value)
    return n ? new Date(n).toLocaleString() : 'Never'
  }
</script>

<section class="block" aria-labelledby="admin-envs">
  <h2 id="admin-envs">Scanned machines</h2>
  <p class="muted">Agent inventories are grouped by machine. Server heartbeats are separate from skill scans.</p>
  {#if environmentHosts.length === 0}<p class="muted">No agent scans yet. Run <code>reet scan --env NAME</code> on a machine.</p>{/if}
  <div class="environment-machines">
    {#each environmentHosts as host (host)}
      <details class="machine-group">
        <summary><strong>{host}</strong><span>{status.environments.filter(env => env.host === host && !env.agent.startsWith('reet')).length} install locations</span></summary>
        <ul>{#each status.environments.filter(env => env.host === host && !env.agent.startsWith('reet')) as env (env.id)}
          <li><div><strong>{groupLabel(env)}</strong><span>{env.skillCount ?? 0} skills · Last seen {when(String(env.lastSeen))}</span></div><code>{env.path || 'No path reported'}</code></li>
        {/each}</ul>
      </details>
    {/each}
  </div>
  {#if serverReports.length}
    <details class="server-reports"><summary>Server heartbeats <span>{serverReports.length} reports</span></summary>
      <p class="muted">These record running servers, not installed skills. Container restarts may create new host IDs.</p>
      <ul>{#each serverReports as env (env.id)}<li><code>{env.host}</code><span>Last seen {when(String(env.lastSeen))}</span></li>{/each}</ul>
    </details>
  {/if}
</section>

<style>
  .block h2 { margin: 0 0 12px; font: 500 1.5rem/1.2 var(--serif); letter-spacing: -0.025em; }
  .block { margin-top: 24px; padding: clamp(16px, 3vw, 24px); border: 1px solid var(--line); border-radius: 12px; background: var(--card); min-width: 0; }
  .muted { margin: 8px 0 0; color: var(--muted); }
  /* Above the .machine-group li rule it is meant to override, so it has never applied; moving it below would change the phone layout. */
  @media (max-width: 560px) {
    .machine-group li { grid-template-columns: minmax(0, 1fr); gap: 4px; }
  }
  .environment-machines { display: grid; gap: 10px; margin-top: 16px; }
  .machine-group, .server-reports { border: 1px solid var(--line); border-radius: 10px; padding: 12px; min-width: 0; }
  .machine-group summary, .server-reports summary { cursor: pointer; overflow-wrap: anywhere; min-height: 24px; }
  .machine-group summary span, .server-reports summary span { margin-left: 10px; color: var(--muted); font-size: 0.875rem; }
  .machine-group ul, .server-reports ul { list-style: none; padding: 0; margin: 10px 0 0; }
  /* minmax(0, 1fr): a plain 1fr column is at least as wide as its longest unbreakable word, so a long scope path widened the page. */
  .machine-group li { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); gap: 12px; padding: 12px 0; border-top: 1px solid var(--line); }
  .machine-group li strong { overflow-wrap: anywhere; }
  .machine-group li span, .server-reports li span { display: block; color: var(--muted); font-size: 0.875rem; margin-top: 4px; }
  .machine-group code, .server-reports code { overflow-wrap: anywhere; font-size: 0.875rem; }
  .server-reports { margin-top: 20px; }
  .server-reports li { padding: 10px 0; border-top: 1px solid var(--line); }
</style>
