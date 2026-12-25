<script lang="ts">
  import type { SessionStart } from './api'
  import { vmName } from './starts'

  // The facts of a start, where its session's stand. One that is not known yet has a bar in its place.
  let { start, project }: { start: SessionStart; /** What its project is called, once that is known. */ project?: string } = $props()

  const vm = $derived(start.where === 'vm')
  const inProject = $derived(!!(project || start.projectId || start.askedProjectId))
  const facts = $derived([
    ['Machine', vm ? start.vm && vmName(start) : start.machine.host],
    ...(vm ? [['On', start.machine.host]] : []),
    ['Project', inProject ? project : 'None'],
    ...(inProject ? [['Branch', start.launch?.base]] : []),
  ])
</script>

<section>
  <h3>Where it's working</h3>
  <dl>
    {#each facts as [name, fact] (name)}
      <div><dt>{name}</dt><dd title={fact || undefined}>{#if fact}{fact}{:else}<span class="bar"></span><span class="vh">Not known yet</span>{/if}</dd></div>
    {/each}
  </dl>
</section>
{#if start.steps.some(step => step.name === 'code')}
  <section>
    <h3>Changed files</h3>
    <p>Shown once the code is there.</p>
  </section>
{/if}

<style>
  section { margin-bottom: 20px; }
  section + section { padding-top: 17px; border-top: 1px solid var(--line-soft); }
  h3 { margin: 0 0 10px; font: 600 14px var(--sans); letter-spacing: .01em; color: var(--muted); }
  dl { display: grid; gap: 8px; margin: 0; font-size: 14px; }
  dl > div { display: flex; justify-content: space-between; align-items: center; gap: 12px; min-width: 0; min-height: 24px; }
  dt { flex: none; color: var(--muted); }
  dd { position: relative; min-width: 0; margin: 0; overflow: hidden; text-align: right; text-overflow: ellipsis; white-space: nowrap; }
  .bar { display: block; width: 96px; height: 8px; border-radius: 4px; background: var(--line); }
  p { margin: 0; font-size: 14px; line-height: 1.65; color: var(--muted); }
  .vh { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
  @media (pointer: coarse) { dl > div { min-height: 44px; } }
</style>
