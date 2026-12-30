<script lang="ts">
  import type { WorkOrderSteer } from '../api'
  import { steerLabel, stageInSentence } from '../gafferOutcome'

  let { formId, steering = $bindable(), busy, sessionsLength }: {
    formId: string
    steering: (WorkOrderSteer & { on: boolean })[]
    busy: boolean
    sessionsLength: number
  } = $props()
</script>

{#if steering.length}<fieldset class="steering"><legend>{steering.length === 1 ? 'An action on a running pipeline' : 'Actions on running pipelines'}</legend>
  <ul>{#each steering as one, at (at)}<li>
    <input type="checkbox" id={`${formId}-steer-${at}`} bind:checked={one.on} disabled={busy} aria-describedby={`${formId}-steer-${at}-text`}/>
    <label for={`${formId}-steer-${at}`}><strong>{steerLabel(one)}</strong> <span class="hint">· {one.stageInHand ? `at ${stageInSentence(one.stageInHand)} now` : 'no stage in hand'}</span></label>
    <p class="steer-text" id={`${formId}-steer-${at}-text`}>{one.text}</p>
  </li>{/each}</ul>
  <p class="hint">Each ticked action is applied only if its pipeline is still at the stage shown. Send backs go first, then tells{sessionsLength ? ', then the new pipelines' : ''}.</p>
</fieldset>{/if}

<style>
  .btn{min-height:44px}
  .hint{color:var(--muted)}
  .steering{border:0;margin:0;padding:0;display:grid;gap:6px;min-width:0}.steering legend{font-weight:600;padding:0;margin-bottom:6px}
  .steering ul{list-style:none;margin:0;padding:0;display:grid;gap:8px}
  .steering li{display:grid;grid-template-columns:20px minmax(0,1fr);gap:2px 10px;align-items:start;padding:10px 14px;border:1px solid var(--line);border-radius:12px;min-width:0}
  .steering input{width:20px;height:20px;min-height:0;margin:12px 0 0;padding:0;accent-color:var(--accent)}
  .steering label{display:block;min-height:44px;align-content:center;font-weight:400;cursor:pointer;overflow-wrap:anywhere}.steering label strong{font-weight:600}
  .steer-text{grid-column:2;white-space:pre-wrap;color:var(--ink-soft)}
</style>
