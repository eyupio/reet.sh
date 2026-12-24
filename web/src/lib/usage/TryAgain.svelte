<script lang="ts">
  import { onDestroy } from 'svelte'

  // Asks again for something that could not be read. It stays, and holds the focus, until there is an answer; when it then
  // goes, the focus goes to the heading it stood under and not to the top of the page.
  let { busy = false, to, onretry }: { busy?: boolean; /** The id of that heading. */ to: string; onretry: () => void } = $props()

  let focused = false
  // A button that is taken away while it has the focus can lose it first, so what `blur` says counts only once that is over.
  const blurred = ({ currentTarget }: FocusEvent) => queueMicrotask(() => { focused = document.activeElement === currentTarget })
  onDestroy(() => {
    const heading = focused && document.getElementById(to)
    if (!heading) return
    heading.tabIndex = -1
    heading.focus({ preventScroll: true })
  })
</script>

<button type="button" class="btn" aria-disabled={busy} aria-busy={busy} onfocus={() => (focused = true)} onblur={blurred} onclick={() => busy || onretry()}>{busy ? 'Trying…' : 'Try again'}</button>
