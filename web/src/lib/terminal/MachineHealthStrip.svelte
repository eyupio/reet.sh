<script lang="ts">
  import type { MachineHealth } from './api'
  import { age, bytes, fresh, missing, percent, uptime, value } from './health'
  import { vmUse } from '../vmHost'
  let { health, serverNow, compact=false }: { health?: MachineHealth; serverNow: number; compact?:boolean } = $props()
  const connection = $derived(health?.connection)
  const report = $derived(connection?.report)
  const isFresh = $derived(fresh(health, serverNow))
  const cpu = $derived(value(report?.cpuPercent))
  const memory = $derived(percent(report?.memory.totalBytes, report?.memory.availableBytes))
  const diskUsed = $derived(percent(report?.disk?.totalBytes, report?.disk?.availableBytes))
  const vms = $derived(connection?.connected ? vmUse(health?.capabilities?.vmHost) : undefined)
  const rtt = $derived(connection?.connected && connection.rttMillis != null ? connection.rttMillis : null)
</script>

<section class="health" class:compact class:stale={!isFresh} aria-label="Machine health">
  <div class="health-title"><span class="dot" class:connected={connection?.connected}></span><strong>{connection?.connected ? 'Private connection' : 'Awaiting connection'}</strong><span>{report?.scope === 'container' ? 'Container environment · ' : ''}{isFresh ? `Updated ${age(connection?.reportAt, serverNow)}` : report ? `Last known · ${age(connection?.reportAt, serverNow)}` : 'No resource samples yet'}</span></div>
  {#if report?.scope==='container'}<p class="scope-note">OS-visible counters may reflect the host. These are not container quota or cgroup utilisation readings.</p>{/if}
  <dl class:with-vms={vms}>
    <div title="Controller-to-host application round trip over the private connection"><dt>Host RTT</dt><dd>{rtt == null ? '—' : rtt < 1 ? '<1' : Math.round(rtt)}<small>{rtt == null ? '' : ' ms'}</small></dd></div>
    <div title={cpu == null ? missing(report?.cpuPercent) : isFresh ? 'CPU utilisation visible to the agent OS' : 'Last observed CPU, currently stale'}><dt>{report?.scope === 'container' ? 'Observed CPU' : 'Host CPU'}</dt><dd>{cpu == null ? '—' : cpu.toFixed(1)}<small>{cpu == null ? '' : '%'}</small></dd><span class="meter" aria-hidden="true">{#if cpu !== null}<span style:width={`${Math.max(0, Math.min(100, cpu))}%`}></span>{/if}</span></div>
    <div title={memory == null ? missing(value(report?.memory.totalBytes)===null?report?.memory.totalBytes:report?.memory.availableBytes) : `${bytes(value(report?.memory.availableBytes))} available`}><dt>Memory used</dt><dd>{memory == null ? '—' : Math.round(memory)}<small>{memory == null ? '' : '%'}</small></dd><span class="meter" aria-hidden="true">{#if memory !== null}<span style:width={`${Math.max(0, Math.min(100, memory))}%`}></span>{/if}</span>{#if memory !== null}<div class="capacity">{bytes(value(report?.memory.availableBytes))} free of {bytes(value(report?.memory.totalBytes))}</div>{/if}</div>
    <div title={diskUsed == null ? missing(value(report?.disk?.totalBytes)===null?report?.disk?.totalBytes:report?.disk?.availableBytes) : 'Space available to the agent user on the home filesystem'}><dt>Disk available</dt><dd class="compact">{bytes(value(report?.disk?.availableBytes))}</dd><span class="meter" aria-hidden="true">{#if diskUsed !== null}<span style:width={`${Math.max(0, Math.min(100, diskUsed))}%`}></span>{/if}</span>{#if diskUsed !== null}<div class="capacity">{Math.floor(diskUsed)}% used of {bytes(value(report?.disk?.totalBytes))}</div>{/if}</div>
    {#if vms}<div title="microVMs running, of how many this machine allows at once"><dt>microVMs</dt><dd class="compact">{vms.running} of {vms.max}</dd><span class="meter" aria-hidden="true"><span style:width={`${Math.min(100, vms.running / vms.max * 100)}%`}></span></span></div>{/if}
    <div title="Host uptime at the last resource observation, not agent uptime"><dt>Host uptime</dt><dd class="compact">{uptime(value(report?.hostUptimeSeconds))}</dd></div>
  </dl>
  {#if connection}<details class="connection-details"><summary>Connection diagnostics</summary><dl><div><dt>RTT p50 / p95</dt><dd class="diagnostic">{connection.rttP50Millis==null?'—':`${Math.round(connection.rttP50Millis)} ms`} / {connection.rttP95Millis==null?'—':`${Math.round(connection.rttP95Millis)} ms`}</dd></div><div><dt>Consecutive missed probes</dt><dd class="diagnostic">{connection.missedProbes}</dd></div><div><dt>Observed reconnects</dt><dd class="diagnostic">{connection.reconnects}</dd></div><div><dt>Transport path</dt><dd class="diagnostic">{connection.path==='unknown'?'Not reported':connection.path}</dd></div></dl><p>Controller observations; reconnect counts reset when the controller restarts. RTT percentiles describe recent valid probes{connection.connected?'':'; currently last known'}.</p></details>{/if}
</section>

<style>
  .capacity { margin-top: 6px; color: var(--muted); font-size: .875rem; font-variant-numeric: tabular-nums; }
  .health { container-type: inline-size; }
  @container (max-width: 360px) {
    .health dl { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  }
  .scope-note,.connection-details p{font-size:0.875rem;line-height:1.5;color:var(--muted);margin:8px 0 0}.connection-details{margin-top:14px;border-top:1px solid var(--line);padding-top:10px;font-size:0.875rem}.connection-details summary{cursor:pointer}.connection-details dl{grid-template-columns:repeat(2,minmax(0,1fr));gap:12px}.connection-details dl>div{border:0}.connection-details dd.diagnostic{font-size:0.875rem;line-height:1.5}
  .health:not(.compact) dl.with-vms{grid-template-columns:repeat(6,minmax(0,1fr))}
  .health.compact{border-top:1px solid var(--line-soft);padding-top:14px}.compact dl{grid-template-columns:repeat(3,minmax(0,1fr));gap:12px}.compact dl>div{border:0;padding:0}.compact dd,.compact dd.compact{font-size:1rem}.compact .health-title>span:last-child{width:100%;margin-left:0}
  .health:not(.compact) { border:1px solid var(--line);border-radius:12px;background:var(--card);padding:16px 20px }.health{min-width:0}
  .health-title {display:flex;gap:8px;align-items:center;font-size:0.875rem;flex-wrap:wrap;color:var(--muted)} .health-title strong{color:var(--ink);font-weight:600}.health-title>span:last-child{margin-left:auto}
  .dot{width:7px;height:7px;border-radius:50%;background:var(--muted)}.dot.connected{background:var(--good);box-shadow:0 0 0 3px color-mix(in srgb,var(--good) 12%,transparent)}
  dl{display:grid;grid-template-columns:repeat(5,minmax(0,1fr));gap:12px;margin:16px 0 0}dl>div{min-width:0;border-right:1px solid var(--line);padding-right:12px}dl>div:last-child{border:0}dt{font-size:0.875rem;color:var(--muted);margin-bottom:6px}dd{font:500 1.5rem/1.2 var(--mono,monospace);margin:0;font-variant-numeric:tabular-nums}dd.compact{font-size:1.15rem}dd small{font-size:0.875rem;color:var(--muted)}.meter{display:block;height:3px;margin-top:6px;border-radius:2px;background:var(--line-soft);overflow:hidden}.meter>span{display:block;height:100%;border-radius:2px;background:var(--accent)}.stale .meter>span{background:var(--muted)}.stale dd{color:var(--muted)}
  @media(max-width:650px){.health:not(.compact){padding:14px}dl,.health:not(.compact) dl.with-vms{grid-template-columns:repeat(3,minmax(0,1fr));gap:16px 10px}.health-title>span:last-child{margin-left:0;width:100%}dl>div{border:0;padding:0}dd{font-size:1.2rem}dd.compact{font-size:.95rem}}
  @media(pointer:coarse){.connection-details summary{padding-block:11px}}
</style>
