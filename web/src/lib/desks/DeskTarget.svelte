<script lang="ts">
  import type { MachineHealth } from '../terminal/api'
  import { age, bytes, fresh, percent, value } from '../terminal/health'
  import DeskHost from './DeskHost.svelte'

  let { host, dir, health, now, unavailable = false }: {
    host: string; dir: string; health?: MachineHealth; now: number; unavailable?: boolean
  } = $props()

  const connection = $derived(health?.connection)
  const report = $derived(connection?.report)
  const current = $derived(!unavailable && fresh(health, now))
  const samples = $derived([
    { label: 'CPU', used: value(report?.cpuPercent), detail: 'CPU utilisation visible to the machine agent' },
    { label: 'Memory', used: percent(report?.memory.totalBytes, report?.memory.availableBytes), detail: `Memory used · ${bytes(value(report?.memory.availableBytes))} available` },
    { label: 'Disk', used: percent(report?.disk.totalBytes, report?.disk.availableBytes), detail: `Disk used on the agent’s home filesystem · ${bytes(value(report?.disk.availableBytes))} free` },
  ])
  const level = (used: number | null) => used === null ? 'Unavailable' : !current ? 'Last known' : used >= 95 ? 'Critical' : used >= 80 ? 'High' : 'Normal'
  const any = $derived(samples.some(s => s.used !== null))
  const state = $derived(!any ? 'No readings' : !current ? 'Last known' : samples.some(s => level(s.used) === 'Critical') ? 'Critical usage'
    : samples.some(s => level(s.used) === 'High') ? 'High usage' : 'Normal usage')
  const sampleAge = $derived(age(connection?.reportAt, now))
  const pressure = $derived(current ? health?.storage?.find(row => row.pressure === 'critical')
    ?? health?.storage?.find(row => row.pressure === 'low') : undefined)
  const free = $derived(value(pressure?.bytes.availableBytes))
  const inodeFree = $derived(value(pressure?.inodes?.availableBytes))
  const inodeTotal = $derived(value(pressure?.inodes?.totalBytes))
  const remaining = $derived(inodeFree !== null && inodeTotal && inodeFree / inodeTotal <= .12
    ? `${inodeFree.toLocaleString()} inodes free` : free === null ? '' : `${bytes(free)} free`)
</script>

<section class="band" data-state={state} aria-label={`Terminal target and resources for ${host}`}>
  <div class="target" title={`${host} · ${dir}`}><DeskHost name={host} /><span class="folder">{dir}</span></div>
  <dl aria-label="Resource utilisation">
    {#each samples as sample (sample.label)}
      {@const reading = level(sample.used)}
      <div class="reading" data-level={reading} title={`${sample.detail} · ${reading}`}>
        <div class="line">
          <dt>{sample.label}</dt>
          <dd>{sample.used === null ? '—' : `${Math.floor(sample.used)}%`}<span class="sr"> · {reading}</span></dd>
        </div>
        <div class="meter" aria-hidden="true"><span style:transform={`scaleX(${Math.min(100, Math.max(0, sample.used ?? 0)) / 100})`}></span></div>
      </div>
    {/each}
  </dl>
  <div class="sample" title={any ? `Sample ${sampleAge}` : unavailable ? 'No current resource readings' : 'No resource readings'}>
    <span class="state">{state}</span>{#if any}<span class="freshness" aria-hidden="true">{sampleAge}</span>{/if}
    {#if pressure}<a class="pressure" class:critical={pressure.pressure === 'critical'} href={`/machines?machine=${encodeURIComponent(host)}`}>Check disk space{#if remaining} · {remaining}{/if}</a>{/if}
    {#if report?.scope === 'container'}<span class="scope" title="OS-visible readings, not container quotas">Container view</span>{/if}
  </div>
</section>

<style>
  .band { display: grid; grid-template-columns: minmax(0, 1fr) auto auto; align-items: center; gap: 6px 16px; padding: 5px 14px; border-bottom: 1px solid var(--line-soft); background: var(--card); min-width: 0; font-size: 14px; }
  .target { display: flex; align-items: baseline; gap: 8px; min-width: 0; color: var(--ink); }
  .folder { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; color: var(--muted); font: 14px var(--mono); }
  dl { display: grid; grid-template-columns: repeat(3, minmax(78px, 100px)); gap: 10px; margin: 0; min-width: 0; }
  .line { display: flex; justify-content: space-between; gap: 5px; }
  dt, .sample { color: var(--muted); }
  dd { margin: 0; color: var(--ink); font-variant-numeric: tabular-nums; }
  .sample { display: flex; align-items: center; gap: 7px; white-space: nowrap; }
  .sample .state { font-weight: 600; }
  .freshness { min-width: 6ch; text-align: right; font-variant-numeric: tabular-nums; }
  .scope { color: var(--muted); }
  .pressure { color: var(--warn); text-underline-offset: 3px; }
  @media (pointer: coarse) { .pressure { min-height: 44px; display: inline-flex; align-items: center; } }
  .meter { background: var(--line); height: 4px; margin-top: 3px; border-radius: 3px; overflow: hidden; }
  .meter > span { display: block; height: 100%; transform-origin: left center; border-radius: inherit; background: var(--muted); }
  [data-level='Normal'] .meter > span { background: var(--good); }
  [data-level='High'] .meter > span { background: var(--warn); }
  [data-level='Critical'] .meter > span { background: var(--bad); }
  [data-level='High'] dd, [data-state='High usage'] .state { color: var(--warn); }
  [data-level='Critical'] dd, [data-state='Critical usage'] .state { color: var(--bad); }
  .sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
  @media (prefers-reduced-motion: no-preference) {
    .meter > span { transition: transform 320ms cubic-bezier(.16, 1, .3, 1), background-color 160ms ease-out; }
  }
  .pressure.critical { color: var(--bad); }
  @media (max-width: 980px) {
    .band { grid-template-columns: minmax(0, 1fr) auto; padding-inline: 10px; column-gap: 8px; }
    .sample { grid-column: 2; grid-row: 1; flex-wrap: wrap; justify-content: flex-end; gap: 0 6px; max-width: 170px; white-space: normal; text-align: right; }
    .scope { flex-basis: 100%; text-align: right; }
    dl { grid-column: 1 / -1; grid-template-columns: repeat(3, minmax(0, 1fr)); }
  }
</style>
