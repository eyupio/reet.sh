<script lang="ts">
  // Gaffer's portrait in his chat: the same artwork and gestures as on a session card, driven by the chat's own state.
  // He tips his cap on arrival, keeps his idle repertoire between turns, thinks while a reply is written, looks up when a
  // call waits for the person, and hands a ticket over when he has started work for them.
  import { onMount, untrack } from 'svelte'
  import GafferAvatar from './terminal/GafferAvatar.svelte'
  import { GAFFER_SETTLE_MS, gafferAnimations, gafferGestureMs } from './gafferMotion'
  import { gafferGesture, gafferMayPerform, gafferPerformance, gafferPerformanceGap, gafferPoke, gafferPose, type GafferReaction } from './gafferPersonality'
  import type { GafferPhase } from './gafferProgress'

  let { phase = 'idle', variant = 'portrait', handover = 0, poke = 0, greet = true }: {
    phase?: GafferPhase; variant?: 'portrait' | 'bust'
    /** Raised each time Gaffer has just started work for the person. */
    handover?: number
    /** Raised each time the person nudges him. */
    poke?: number
    /** Tip the cap when he first appears. */
    greet?: boolean
  } = $props()
  let reaction = $state<GafferReaction>(''), reactionKey = $state(0), reduced = $state(false), hidden = $state(false)
  const still = $derived(!$gafferAnimations || reduced || hidden)
  const recent: GafferReaction[] = []
  let gestureTimer: ReturnType<typeof setTimeout> | undefined, idleTimer: ReturnType<typeof setTimeout> | undefined

  function play(next: GafferReaction) {
    clearTimeout(gestureTimer); clearTimeout(idleTimer)
    if (still) { reaction = ''; return }
    reaction = next; reactionKey++
    gestureTimer = setTimeout(() => { reaction = ''; wait() }, gafferGestureMs(next) + GAFFER_SETTLE_MS)
  }
  // Between gestures he waits a while, then picks something from his repertoire he has not just done.
  function wait() {
    clearTimeout(idleTimer)
    if (still || !gafferMayPerform(phase)) return
    idleTimer = setTimeout(() => { const next = gafferPerformance(phase, recent); recent.unshift(next); recent.length = Math.min(recent.length, 6); play(next) }, gafferPerformanceGap(phase))
  }

  let seenPhase: GafferPhase | undefined
  $effect(() => {
    const next = phase, off = still
    untrack(() => {
      if (off) { clearTimeout(gestureTimer); clearTimeout(idleTimer); reaction = ''; seenPhase = undefined; return }
      if (next === seenPhase) return
      const first = seenPhase === undefined
      seenPhase = next
      if (first && greet && next === 'idle') play('tip-cap')
      else if (!first || next !== 'idle') play(gafferGesture(next))
      else wait()
    })
  })
  let seenHandover = untrack(() => handover)
  $effect(() => {
    const key = handover
    if (key === seenHandover) return
    untrack(() => { seenHandover = key; play('handover') })
  })
  onMount(() => {
    const media = matchMedia('(prefers-reduced-motion: reduce)')
    const motion = () => { reduced = media.matches }, visibility = () => { hidden = document.hidden }
    motion(); visibility()
    media.addEventListener('change', motion); document.addEventListener('visibilitychange', visibility)
    return () => { clearTimeout(gestureTimer); clearTimeout(idleTimer); media.removeEventListener('change', motion); document.removeEventListener('visibilitychange', visibility) }
  })
</script>

<GafferAvatar {variant} active={phase !== 'idle'} {phase} pose={gafferPose(phase)} {reaction} {reactionKey} pokeKind={poke ? gafferPoke(poke) : ''} pokeKey={poke} paused={still} />
