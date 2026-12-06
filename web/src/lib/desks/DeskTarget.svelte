<script lang="ts">
  import type { MachineHealth } from '../terminal/api'
  import { age, bytes, fresh, percent, value } from '../terminal/health'

  let { host, dir, health, now, unavailable = false }: {
    host: string; dir: string; health?: MachineHealth; now: number; unavailable?: boolean
  } = $props()

  const connection = $derived(health?.connection)
  const report = $derived(connection?.report)
  const current = $derived(!unavailable && fresh(health, now))
  const samples = $derived([
    { label: 'CPU', used: value(report?.cpuPercent), detail: 'CPU utilisation visible to the machine agent' },
    { label: 'Memory', used: percent(report?.memory.totalBytes, report?.memory.availableBytes), detail: 'Memory used' },
    { label: 'Disk', used: percent(report?.disk.totalBytes, report?.disk.availableBytes), detail: `Disk used on the agent’s home filesystem · ${bytes(value(report?.disk.availableBytes))} free` },
  ])
  const any = $derived(samples.some(s => s.used !== null))
</script>

<section class="band" class:stale={!current} aria-label={`Terminal target and resources for ${host}`}>
  <div class="target" title={`${host} · ${dir}`}><strong>{host}</strong><span class="folder">{dir}</span></div>
  <dl aria-label="Resource utilisation">
      {#each samples as sample (sample.label)}
        <div class="reading" class:high={current && sample.used !== null && sample.used >= 80} title={sample.detail}>
          <div class="line"><dt>{sample.label}</dt><dd aria-label={sample.used === null ? `${sample.label} reading unavailable` : undefined}>{sample.used === null ? '—' : `${Math.round(sample.used)}%`}</dd></div>
          <div class="meter" aria-hidden="true">{#if sample.used !== null}<span style:width={`${Math.min(100, Math.max(0, sample.used))}%`}></span>{/if}</div>
        </div>
      {/each}
  </dl>
  {#if any}
    <span class="sample" title={`Sample ${age(connection?.reportAt, now)}`}>{report?.scope === 'container' ? 'Container view · ' : ''}{current ? 'Recent' : 'Last known'}</span>
  {:else}
    <span class="sample">{unavailable ? 'No current readings' : 'No resource readings'}</span>
  {/if}
</section>

<style>
  .band { display: grid; grid-template-columns: minmax(0, 1fr) auto auto; align-items: center; gap: 6px 16px; padding: 5px 14px; border-bottom: 1px solid var(--line-soft); background: var(--card); min-width: 0; font-size: 14px; }
  .target { display: flex; align-items: baseline; gap: 8px; min-width: 0; color: var(--ink); }
  .target strong { min-width: 0; max-width: 56%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .folder { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; color: var(--muted); font: 14px var(--mono); }
  dl { display: grid; grid-template-columns: repeat(3, minmax(78px, 100px)); gap: 10px; margin: 0; min-width: 0; }
  .line { display: flex; justify-content: space-between; gap: 5px; }
  dt, .sample { color: var(--muted); }
  dd { margin: 0; color: var(--ink); font-variant-numeric: tabular-nums; }
  .sample { white-space: nowrap; }
  .meter { background: var(--line-soft); height: 3px; margin-top: 2px; border-radius: 2px; overflow: hidden; }
  .meter > span { display: block; height: 100%; background: var(--good); }
  .high .meter > span { background: var(--warn); }
  .stale .meter > span { background: var(--muted); }
  @media (max-width: 700px) {
    .band { grid-template-columns: minmax(0, 1fr) auto; padding-inline: 10px; column-gap: 8px; }
    .sample { grid-column: 2; grid-row: 1; }
    dl { grid-column: 1 / -1; grid-template-columns: repeat(3, minmax(0, 1fr)); }
  }
</style>
