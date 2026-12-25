/** The server's clock, by its time in the newest answer, `read`. It runs on by itself until `over`. */
export function serverClock(read: () => number, over: () => boolean): { readonly now: number } {
  // A read says it late by the time its answer took, so the furthest on is the nearest, and a clock never goes back; one
  // far behind means that this computer's own clock was put right.
  const newest = $derived(read())
  let offset = -Infinity, counted = 0
  const ahead = $derived.by(() => {
    // Svelte can run this again for a read that was counted before, which is old by now.
    if (newest === counted) return offset
    counted = newest
    const now = newest - Date.now()
    return offset = now > offset || now < offset - 5000 ? now : offset
  })
  let here = $state(Date.now())
  const now = $derived(here + ahead)
  $effect(() => {
    if (over()) return
    const timer = setInterval(() => { here = Date.now() }, 250)
    return () => clearInterval(timer)
  })
  return { get now() { return now } }
}
