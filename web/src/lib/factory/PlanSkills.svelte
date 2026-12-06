<script lang="ts">
  import { checkGafferOutcome, type GafferOutcomeInput, type GafferPlanSkills } from '../api'
  import { stageLabel } from '../gafferOutcome'

  // The skills each stage of the plan will carry, read from the server a moment after the plan last changed, so a person
  // sees what a pin, a pathway or the crew's verify skills do before they approve. It saves nothing. A refusal shows
  // nothing: the approve button's own blocker says what is wrong.
  let { body }: { body: Omit<GafferOutcomeInput, 'requestId'> } = $props()

  let read = $state<GafferPlanSkills | null>(null)
  let reading = $state(false)
  const key = $derived(JSON.stringify(body))

  $effect(() => {
    const sent = body, mine = key
    const life = new AbortController()
    reading = true
    const timer = setTimeout(async () => {
      try {
        const out = await checkGafferOutcome(sent, life.signal)
        if (!life.signal.aborted && mine === key) read = out
      } catch {
        if (!life.signal.aborted) read = null
      } finally {
        if (!life.signal.aborted) reading = false
      }
    }, 650)
    return () => { clearTimeout(timer); life.abort() }
  })

  const lines = $derived((read?.pipelines ?? []).flatMap(pipeline => pipeline.stages
    .filter(stage => stage.skills.length)
    .map(stage => `${pipeline.title} · ${stageLabel(stage.stage)}: ${stage.skills.map(skill => skill.name || skill.id).join(', ')}`)))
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
    <p class="hint">These come from the pathway, your pins and your crew's verify skills. Change a stage's skills on its pipeline once the work has started.</p>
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
