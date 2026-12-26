<script lang="ts">
  import { untrack } from 'svelte'
  import type { SessionStart } from './api'
  import { startHeading, stepAt, stepText } from './starts'

  // What a screen reader hears of a start: each step once, whatever its clock and its stage do meanwhile. Without a start it
  // says nothing, and is there: a line that comes with its text is not read out.
  let { start, project }: {
    start?: SessionStart
    /** The name of its project, once that is known. */
    project?: string
  } = $props()

  const at = $derived(start && stepAt(start))
  const moment = $derived(start && `${start.requestId} ${start.state} ${at?.name}`)
  const said = $derived.by(() => {
    void moment
    return untrack(() => {
      if (!start) return ''
      if (at && (start.state === 'starting' || start.state === 'paused')) return stepText(start, at, project)
      return startHeading(start) + (start.sentence ? `. ${start.sentence}` : '')
    })
  })
</script>

<p class="vh" role="status">{said}</p>
