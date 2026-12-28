<script lang="ts">
  import type { Snippet } from 'svelte'
  import type { MachineHealth } from './api'
  import { paletteHost } from '../shell/paletteHost.svelte'
  import { keyLabels } from './shortcuts'
  import { age, bytes, fresh, percent, value } from './health'
  import { vmUse } from '../vmHost'

  // The bar at the foot of a desk and of a session: the machine and folder input goes to, that machine's readings, and
  // on the right what the page adds (its own switches and states). A page with no terminal gives its own facts instead.
  // On a phone the same readings stand at the top of the drawer (`stacked`).
  let { host = '', dir = '', health, now = 0, unavailable = false, stacked = false, facts, children }: {
    host?: string; dir?: string; health?: MachineHealth; now?: number; unavailable?: boolean
    stacked?: boolean
    /** In place of the machine, where no terminal is open. */
    facts?: Snippet
    children?: Snippet
  } = $props()

  const connection = $derived(health?.connection)
  const report = $derived(connection?.report)
  const current = $derived(!unavailable && fresh(health, now))
  const vms = $derived(connection?.connected ? vmUse(health?.capabilities?.vmHost) : undefined)
  const samples = $derived<{ label: string; used: number | null; detail: string; text?: string; full?: boolean }[]>([
    { label: 'CPU', used: value(report?.cpuPercent), detail: 'CPU utilisation visible to the machine agent' },
    { label: 'Memory', used: percent(report?.memory.totalBytes, report?.memory.availableBytes), detail: `Memory used · ${bytes(value(report?.memory.availableBytes))} available` },
    { label: 'Disk', used: percent(report?.disk?.totalBytes, report?.disk?.availableBytes), detail: `Disk used on the agent’s home filesystem · ${bytes(value(report?.disk?.availableBytes))} free` },
    ...(vms ? [{ label: 'microVMs', used: vms.running / vms.max * 100, text: `${vms.running} of ${vms.max}`, full: vms.full, detail: `${vms.running} of ${vms.max} microVMs running` }] : []),
  ])
  // Every microVM place taken is high, never critical: what runs goes on, and only another cannot start.
  const level = ({ used, full }: { used: number | null; full?: boolean }) => used === null ? 'Unavailable' : !current ? 'Last known' : full !== undefined ? (full ? 'High' : 'Normal') : used >= 95 ? 'Critical' : used >= 80 ? 'High' : 'Normal'
  const any = $derived(samples.some(s => s.used !== null))
  const state = $derived(!any ? 'No readings' : !current ? 'Last known' : samples.some(s => level(s) === 'Critical') ? 'Critical usage'
    : samples.some(s => level(s) === 'High') ? 'High usage' : 'Normal usage')
  const sampleAge = $derived(age(connection?.reportAt, now))
  const pressure = $derived(current ? health?.storage?.find(row => row.pressure === 'critical')
    ?? health?.storage?.find(row => row.pressure === 'low') : undefined)
  const free = $derived(value(pressure?.bytes.availableBytes))
  const inodeFree = $derived(value(pressure?.inodes?.availableBytes))
  const inodeTotal = $derived(value(pressure?.inodes?.totalBytes))
  const remaining = $derived(inodeFree !== null && inodeTotal && inodeFree / inodeTotal <= .12
    ? `${inodeFree.toLocaleString()} inodes free` : free === null ? '' : `${bytes(free)} free`)
</script>

<div class="status-bar" class:stacked>
  {#if facts}<div class="target facts">{@render facts()}</div>{:else}{#key host}
  <section class="target" data-state={state} aria-label={`Terminal target and resources for ${host}`}>
    <span class="host" title={`Machine: ${host}`}><svg viewBox="0 0 16 16" aria-hidden="true"><rect x="2" y="2.5" width="12" height="9" rx="1.5"/><path d="M5.5 14h5M8 11.5V14"/></svg><b>{host}</b></span>
    <span class="folder" title={dir}>{dir}</span>
    {#if any}<dl aria-label="Resource utilisation">
      {#each samples as sample (sample.label)}
        {@const reading = level(sample)}
        <div class="reading" data-level={reading} title={`${sample.detail} · ${reading}`}>
          <dt>{sample.label}</dt>
          <dd>{sample.used === null ? '·' : sample.text ?? `${Math.floor(sample.used)}%`}<span class="sr"> · {reading}</span></dd>
          <span class="meter" aria-hidden="true"><span style:transform={`scaleX(${Math.min(100, Math.max(0, sample.used ?? 0)) / 100})`}></span></span>
        </div>
      {/each}
    </dl>{/if}
    <span class="state" class:sr={state === 'Normal usage'} title={any ? `Sample ${sampleAge}` : unavailable ? 'No current resource readings' : 'No resource readings'}>{state}</span>
    {#if pressure}<a class="pressure" class:critical={pressure.pressure === 'critical'} href={`/machines?machine=${encodeURIComponent(host)}`}>Check disk space{#if remaining} · {remaining}{/if}</a>{/if}
    {#if report?.scope === 'container'}<span class="scope" title="OS-visible readings, not container quotas">Container view</span>{/if}
  </section>
  {/key}{/if}
  {#if children || paletteHost.open && !stacked}<div class="own">
    {@render children?.()}
    {#if paletteHost.open && !stacked}<button type="button" class="run" onclick={paletteHost.open}>Commands <kbd>{$keyLabels.palette}</kbd></button>{/if}
  </div>{/if}
</div>

<style>
  /* What is fixed over the page (toasts, Gaffer) rests this much higher where the bar is. */
  :global(html:has(.status-bar:not(.stacked))) { --status-bar: 30px; }
  .status-bar { container: status-bar / inline-size; flex: none; display: flex; align-items: center; gap: 16px; min-width: 0; height: var(--status-bar); box-sizing: border-box; padding: 0 12px; border-top: 1px solid var(--line-soft); background: var(--bg); color: var(--muted); font-size: 14px; line-height: 1.2; white-space: nowrap; }
  .target { flex: 1 1 auto; display: flex; align-items: center; gap: 14px; min-width: 0; overflow: hidden; }
  .host { flex: 0 1 auto; display: inline-flex; align-items: center; gap: 6px; min-width: 0; color: var(--ink); }
  .host b { min-width: 0; overflow: hidden; text-overflow: ellipsis; font-weight: 600; }
  svg { flex: none; width: 14px; height: 14px; fill: none; stroke: currentColor; stroke-width: 1.25; stroke-linecap: round; }
  /* The folder gives way before the machine's name does. */
  .folder { flex: 0 9999 auto; min-width: 0; overflow: hidden; text-overflow: ellipsis; font: 14px var(--mono); }
  dl { flex: none; display: flex; gap: 14px; margin: 0; }
  .reading { display: inline-flex; align-items: center; gap: 5px; }
  dd { margin: 0; color: var(--ink-soft); font-variant-numeric: tabular-nums; }
  .meter { width: 40px; height: 4px; border-radius: 2px; background: var(--line); overflow: hidden; }
  .meter > span { display: block; height: 100%; transform-origin: left center; border-radius: inherit; background: var(--muted); }
  [data-level='Normal'] .meter > span { background: var(--good); }
  [data-level='High'] .meter > span { background: var(--warn); }
  [data-level='Critical'] .meter > span { background: var(--bad); }
  [data-level='High'] dd, [data-state='High usage'] .state { color: var(--warn); }
  [data-level='Critical'] dd, [data-state='Critical usage'] .state { color: var(--bad); }
  .state { flex: none; }
  .pressure { flex: none; color: var(--warn); text-underline-offset: 3px; }
  .pressure.critical { color: var(--bad); }
  .scope { flex: none; }
  .own { flex: none; display: flex; align-items: center; gap: 14px; height: 100%; margin-left: auto; }
  .run { display: inline-flex; align-items: center; gap: 6px; height: 100%; margin-right: -6px; padding: 0 6px; border: 0; background: none; color: inherit; font: inherit; cursor: pointer; }
  .run:hover { color: var(--ink); }
  kbd { font: 14px var(--mono); }
  .sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
  @media (prefers-reduced-motion: no-preference) {
    .meter > span { transition: transform 320ms cubic-bezier(.16, 1, .3, 1), background-color 160ms ease-out; }
  }
  /* As it narrows the bars go first, then the readings that need no attention. One that is high stays. */
  @container status-bar (max-width: 1120px) { .status-bar:not(.stacked) :is(.meter, .scope) { display: none; } }
  @container status-bar (max-width: 860px) { .status-bar:not(.stacked) .reading:not([data-level='High'], [data-level='Critical']) { display: none; } }
  @media (pointer: coarse) { :global(html:has(.status-bar:not(.stacked))) { --status-bar: 45px; } }
  /* In a phone's drawer: the machine and folder on a line, the readings under it. */
  .stacked { height: auto; padding: 8px 12px; border-top: 0; background: transparent; white-space: normal; }
  .stacked .target { flex-wrap: wrap; gap: 6px 12px; }
  .stacked .folder { flex: 1 1 0; white-space: nowrap; }
  .stacked dl { flex: 1 0 100%; flex-wrap: wrap; gap: 6px 14px; justify-content: space-between; }
  .stacked .pressure { min-height: 44px; display: inline-flex; align-items: center; }
</style>
