<script lang="ts">
  import type { SavedFleetSetup } from '../terminal/api'
  import { SAVED_KEPT, comparedAt, savedFilesLabel, savedMachines, type SavedMachine } from '../fleetSetup'
  import { agoLabel, formatWhen } from '../time'
  import MoreMenu, { type MenuItem } from '../MoreMenu.svelte'

  // Each saved setup with the machines it was compared with, named with how they stood then, and when that was.
  let { saved, comparing, now, timeZone = '', dateFormat = 'locale', menu, oncompare, oncopy }: {
    saved: SavedFleetSetup[]
    /** The id of the setup being compared now, or none. One at a time, as a machine answers one question at a time. */
    comparing: string
    now: number
    timeZone?: string
    dateFormat?: string
    menu: (item: SavedFleetSetup) => MenuItem[]
    oncompare: (item: SavedFleetSetup) => void
    /** Opens the review: of one machine, or without any, of every machine. */
    oncopy: (item: SavedFleetSetup, agentId?: string) => void
  } = $props()

  const MARKS: Record<SavedMachine['state'], string> = { new: '!', differs: '!', same: '✓', unchecked: '·' }
</script>

{#snippet ago(at: number)}<time datetime={new Date(at).toISOString()} title={formatWhen(at, timeZone, dateFormat)}>{agoLabel(at, now)}</time>{/snippet}

<ul class="setups">
  {#each saved as item (item.id)}
    {@const machines = savedMachines(item)}
    {@const compared = comparedAt(item)}
    <li data-saved={item.name}>
      <div class="head">
        <div class="about">
          <h2>{item.name}</h2>
          <p class="facts">
            <span>Read from {item.sourceHost} {@render ago(item.readAt)}</span>
            <span>{savedFilesLabel(item.items.length)}</span>
            <span>{#if compared}compared {@render ago(compared)}{:else if item.machines?.length}not compared since it changed{:else}not compared yet{/if}</span>
            {#if item.forNewMachines}<span>offered to new machines</span>{/if}
          </p>
        </div>
        <div class="acts">
          <button class="btn" type="button" disabled={!!comparing && comparing !== item.id} aria-busy={comparing === item.id} onclick={() => oncompare(item)}>{comparing === item.id ? 'Comparing…' : compared ? 'Compare again' : 'Compare'}<span class="vh"> {item.name}</span></button>
          <button class="btn" type="button" onclick={() => oncopy(item)}>Copy to…<span class="vh"> from {item.name}</span></button>
          <MoreMenu label={`More for ${item.name}`} items={menu(item)} />
        </div>
      </div>
      {#if machines.length}
        <ul class="machines" aria-label={`Machines and ${item.name}`}>
          {#each machines as machine (machine.agentId)}
            <li data-machine={machine.host} data-state={machine.state}>
              <span class="mark" aria-hidden="true">{MARKS[machine.state]}</span>
              <span class="who"><strong>{machine.host}</strong> {machine.words}</span>
              {#if machine.state === 'differs' || machine.state === 'new'}<button class="btn" type="button" onclick={() => oncopy(item, machine.agentId)}>Review<span class="vh"> {item.name} on {machine.host}</span></button>{/if}
            </li>
          {/each}
        </ul>
      {/if}
    </li>
  {/each}
</ul>
<p class="kept">{SAVED_KEPT}</p>

<style>
  ul { list-style: none; margin: 0; padding: 0; }
  .setups > li { padding: 16px; border-bottom: 1px solid var(--line); }
  .head { display: flex; align-items: flex-start; justify-content: space-between; gap: 12px 16px; }
  .about { min-width: 0; }
  h2 { margin: 0; font: 600 1.1875rem/1.3 var(--serif); letter-spacing: -0.01em; overflow-wrap: anywhere; }
  .facts { margin: 2px 0 0; color: var(--muted); font-size: 0.875rem; font-variant-numeric: tabular-nums; overflow-wrap: anywhere; }
  .facts > :not(:last-child)::after { content: ' · '; }
  .acts { flex: none; display: flex; align-items: center; gap: 8px; }
  .machines { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 260px), 1fr)); gap: 8px; margin-top: 12px; }
  .machines li { display: flex; align-items: center; gap: 8px; min-width: 0; min-height: 46px; box-sizing: border-box; padding: 5px 12px; border: 1px solid var(--line); border-radius: 8px; background: var(--bg); font-size: 0.875rem; }
  .machines [data-state='differs'], .machines [data-state='new'] { border-color: color-mix(in srgb, var(--accent-text) 55%, var(--line)); }
  .mark { flex: none; width: 12px; color: var(--muted); font-weight: 700; text-align: center; }
  [data-state='same'] .mark { color: var(--good); }
  [data-state='differs'] .mark, [data-state='new'] .mark { color: var(--accent-text); }
  .who { flex: 1; min-width: 0; color: var(--muted); overflow-wrap: anywhere; }
  .who strong { margin-right: 4px; color: var(--ink); font-weight: 600; }
  .machines .btn { flex: none; margin-right: -6px; min-height: 34px; padding: 4px 12px; font-size: 0.875rem; }
  .kept { margin: 0; padding: 12px 16px; color: var(--muted); font-size: 0.875rem; }
  @media (max-width: 760px) {
    .head { flex-direction: column; align-items: stretch; }
    .acts .btn { flex: 1; }
  }
  @media (pointer: coarse) { .machines .btn { min-height: 44px; } }
</style>
