<script lang="ts">
  import { checkGafferOutcome, type GafferOutcomeInput, type GafferPlanSkills } from '../api'
  import { stageLabel } from '../gafferOutcome'

  // The skills each stage of the plan will carry, shown as a compact summary before approval. When the parent already
  // reads the check (`checked` / `checking`), this uses that answer directly so only one request is sent.
  let { body, checked, checking }: {
    body?: Omit<GafferOutcomeInput, 'requestId'>
    checked?: GafferPlanSkills | null
    checking?: boolean
  } = $props()

  let ownRead = $state<GafferPlanSkills | null>(null)
  let ownReading = $state(false)
  const managed = $derived(checked !== undefined || checking !== undefined)
  const key = $derived(body ? JSON.stringify(body) : '')

  $effect(() => {
    if (managed || !body) return
    const sent = body, mine = key
    const life = new AbortController()
    ownReading = true
    const timer = setTimeout(async () => {
      try {
        const out = await checkGafferOutcome(sent, life.signal)
        if (!life.signal.aborted && mine === key) ownRead = out
      } catch {
        if (!life.signal.aborted) ownRead = null
      } finally {
        if (!life.signal.aborted) ownReading = false
      }
    }, 650)
    return () => { clearTimeout(timer); life.abort() }
  })

  const read = $derived(managed ? (checked ?? null) : ownRead)
  const reading = $derived(managed ? !!checking : ownReading)

  const lines = $derived((read?.pipelines ?? []).flatMap(pipeline => pipeline.stages
    .filter(stage => stage.skills.length)
    .map(stage => `${pipeline.title} · ${stageLabel(stage.stage)}${stage.part ? ` (${stage.part})` : ''}: ${stage.skills.map(skill => skill.name || skill.id).join(', ')}`)))
</script>

{#if reading && !read}
  <p class="plan-skills hint" role="status">Reading the skills each stage will carry…</p>
{:else if read}
  <section class="plan-skills" aria-label="Skills each stage will carry" aria-busy={reading}>
    <h3>Skills each stage will carry</h3>
    {#if lines.length}
      <ul>{#each lines as line, at (at)}<li>{line}</li>{/each}</ul>
    {:else}
      <p>No stage carries a skill.</p>
    {/if}
    <p class="hint">These come from the pathway, your pins, your crew's verify skills and any skills chosen per stage above. You can also change a stage's skills on its pipeline once the work has started.</p>
  </section>
{/if}

<style>
  .plan-skills { margin: 0; display: grid; gap: 4px; }
  h3 { margin: 0; font-size: 14px; }
  p { margin: 0; }
  ul { margin: 0; padding-left: 18px; display: grid; gap: 2px; }
  li { overflow-wrap: anywhere; }
  .hint { color: var(--muted); }
</style>
