<script lang="ts">
  import { onDestroy, onMount, untrack } from 'svelte'
  import './gafferAvatar.css'
  import gestures from './gaffer-gestures.webp'
  import expressions from './gaffer-expressions.webp'
  import comfortSheet from './gaffer-comfort.webp'
  import quietSheet from './gaffer-quiet.webp'
  import GafferRig from '../GafferRig.svelte'
  import { gafferMood } from '../gafferFace'
  import { GAFFER_TRANSITION_MS, gafferGestureMs, gafferStill } from '../gafferMotion'
  import type { GafferPhase } from '../gafferProgress'
  import type { GafferPose, GafferReaction } from '../gafferPersonality'

  const id = $props.id()
  let { active = false, paused = false, phase = 'working', pose = 'duty', reaction = '', reactionKey = 0, variant = 'portrait', pokeKind = '', pokeKey = 0 }: {
    active?: boolean; paused?: boolean; phase?: GafferPhase; pose?: GafferPose; reaction?: GafferReaction; reactionKey?: number
    variant?: 'portrait' | 'bust'
    pokeKind?: 'flinch' | 'bob' | 'sway' | ''
    pokeKey?: number
  } = $props()
  // Requests and snags outrank decorative tea breaks and greetings, including in standalone uses.
  const concern = $derived(pose === 'concerned' || ['error', 'cancelled', 'connecting', 'reconnecting'].includes(phase))
  const attention = $derived(!concern && (pose === 'attention' || phase === 'approval' || phase === 'question'))
  const newPerformance = $derived(['scratch-head', 'scratch-chin', 'scratch-ear', 'look-around', 'nose-twitch', 'rest-head'].includes(reaction))
  const scene = $derived(concern || attention || pose === 'asleep' ? variant : newPerformance ? reaction : pose === 'tea' || reaction === 'sip' ? 'tea' : reaction === 'tip-cap' ? 'greeting' : reaction === 'biscuit' || reaction === 'shrug' || reaction === 'huff' ? reaction : phase === 'reading' && (!reaction || reaction === 'scan') ? 'reading' : variant)
  const comfort = $derived(['scratch-head', 'scratch-chin', 'scratch-ear'].includes(scene))
  const quiet = $derived(['look-around', 'nose-twitch', 'rest-head'].includes(scene))
  const expressive = $derived(scene === 'biscuit' || scene === 'shrug' || scene === 'huff')
  const sprite = $derived(comfort || quiet || expressive || scene === 'greeting' || scene === 'reading' || scene === 'tea')
  const row = $derived(comfort ? ['scratch-head', 'scratch-chin', 'scratch-ear'].indexOf(scene) : quiet ? ['look-around', 'nose-twitch', 'rest-head'].indexOf(scene) : scene === 'reading' || scene === 'shrug' ? 1 : scene === 'tea' || scene === 'huff' ? 2 : 0)
  const sheet = $derived(comfort ? comfortSheet : quiet ? quietSheet : expressive ? expressions : gestures)
  const play = $derived(sprite && (comfort || quiet || expressive || scene === 'greeting' || scene === 'tea' || reaction === 'scan'))
  const motion = $derived(scene === 'greeting' ? 'tip-cap' : scene === 'tea' ? 'sip' : scene === 'reading' ? 'scan' : expressive ? scene as GafferReaction : reaction)
  // The rig stays one element through every change of phase or gesture and eases between them; only the sheets are swapped.
  const appearance = $derived({ key: sprite ? `${scene}:${pose}:${reaction}:${reactionKey}` : variant, phase, pose, reaction, scene, expressive, sprite, row, sheet, play, concern, attention, duration: gafferGestureMs(motion) })
  type Layer = typeof appearance & { entering: boolean; leaving: boolean; from: number; alternate: boolean }
  let layers = $state<Layer[]>([]), mounted = $state(false)
  const still = $derived(paused || $gafferStill)
  const sceneNodes = new Map<string, SVGGElement>()
  let transitionTimer: ReturnType<typeof setTimeout> | undefined

  function registerScene(node: SVGGElement, key: string) {
    sceneNodes.set(key, node)
    return { destroy() { if (sceneNodes.get(key) === node) sceneNodes.delete(key) } }
  }
  $effect(() => {
    const next = appearance, instant = still || !mounted || concern || attention
    untrack(() => {
      if (!instant && layers.at(-1)?.key === next.key) {
        layers = layers.map(layer => layer.key === next.key ? { ...layer, ...next } : layer)
        return
      }
      clearTimeout(transitionTimer)
      if (instant || !layers.length || layers.at(-1)?.key === next.key) {
        layers = [{ ...next, entering: false, leaving: false, from: 1, alternate: false }]
        return
      }
      // Preserve the actual opacity when a second state arrives during a blend; never flash back to full ink.
      const previous = layers.filter(layer => layer.key !== next.key).map(layer => {
        const node = sceneNodes.get(layer.key)
        return { ...layer, entering: false, leaving: true, from: node ? Number(getComputedStyle(node).opacity) : layer.entering ? 0 : 1, alternate: !layer.alternate }
      }).filter(layer => layer.from > .025)
      const keep = new Set([...previous].sort((a, b) => b.from - a.from).slice(0, 3).map(layer => layer.key))
      const returning = sceneNodes.get(next.key)
      layers = [...previous.filter(layer => keep.has(layer.key)), { ...next, entering: true, leaving: false, from: returning ? Number(getComputedStyle(returning).opacity) : 0, alternate: false }]
      transitionTimer = setTimeout(() => {
        const latest = layers.at(-1)
        if (latest?.key === next.key) layers = [{ ...latest, entering: false, leaving: false, from: 1, alternate: false }]
      }, GAFFER_TRANSITION_MS)
    })
  })
  onMount(() => { mounted = true })
  onDestroy(() => clearTimeout(transitionTimer))

  let warmed = false
  $effect(() => {
    if (mounted && (active || phase === 'idle' || phase === 'ended') && !still && !warmed) {
      warmed = true
      // Warm active cards only, so their first new performance has no blank frame.
      for (const source of [comfortSheet, quietSheet]) { const image = new Image(); image.fetchPriority = 'low'; image.src = source; void image.decode().catch(() => {}) }
    }
  })

  // A nudge is answered in whatever scene is already playing: a quick physical acknowledgement on a wrapper around every layer, so
  // the artwork, pose and gesture underneath are never swapped or interrupted. Translations only: a person flinches, nods and glances;
  // they do not tip sideways like a board. The Web Animations API restarts cleanly on a second nudge.
  const POKES: Record<'flinch' | 'bob' | 'sway', { duration: number; easing: string; frames: Keyframe[] }> = {
    flinch: { duration: 620, easing: 'ease-out', frames: [{ transform: 'translateY(0) scale(1)' }, { transform: 'translateY(-1.8px) scale(1.02)', offset: .22 }, { transform: 'translateY(.5px) scale(1)', offset: .55 }, { transform: 'translateY(0) scale(1)' }] },
    bob: { duration: 820, easing: 'ease-in-out', frames: [{ transform: 'translateY(0)' }, { transform: 'translateY(1.6px)', offset: .22 }, { transform: 'translateY(0)', offset: .45 }, { transform: 'translateY(1.1px)', offset: .68 }, { transform: 'translateY(0)' }] },
    sway: { duration: 860, easing: 'ease-in-out', frames: [{ transform: 'translateX(0)' }, { transform: 'translateX(-1.5px)', offset: .3 }, { transform: 'translateX(1.2px)', offset: .62 }, { transform: 'translateX(0)' }] },
  }
  let pokeEl = $state<SVGGElement>()
  let lastPoke = untrack(() => pokeKey)
  $effect(() => {
    const key = pokeKey, kind = pokeKind, el = pokeEl, off = still
    if (!key || key === lastPoke) return
    untrack(() => {
      lastPoke = key
      if (off || !el || !kind) return
      const poke = POKES[kind]
      el.animate(poke.frames, { duration: poke.duration, easing: poke.easing })
    })
  })
</script>

<svg class="gaffer-avatar" class:active class:paused={still} data-phase={phase} data-pose={pose} data-reaction={reaction} data-artwork={scene} style:--gaffer-transition-duration={`${GAFFER_TRANSITION_MS}ms`} viewBox="0 0 64 64" fill="none" aria-hidden="true">
  <defs>
    <clipPath id={`${id}-frame`}><rect width="384" height="341.333333" /></clipPath>
    <filter id={`${id}-ink`} color-interpolation-filters="sRGB">
      <!-- Extract the luminous drawing as alpha, dropping the baked-in screen and its dark scanline noise. -->
      <feColorMatrix in="SourceGraphic" type="matrix" values="0 0 0 0 0  0 0 0 0 0  0 0 0 0 0  .2445 .8225 .083 0 -.1" result="drawing" />
      <feFlood flood-color="currentColor" result="ink" />
      <feComposite in="ink" in2="drawing" operator="in" />
    </filter>
  </defs>
  <g class="poke" bind:this={pokeEl} data-poke={pokeKind || undefined}>
  {#each layers as layer (layer.key)}
  <g class="scene" class:entering={layer.entering} class:leaving={layer.leaving} class:alternate={layer.alternate} class:performing={layer.play} data-reaction={layer.reaction} data-pose={layer.pose} data-artwork={layer.scene} style:--gaffer-fade-from={layer.from} style:--gaffer-gesture-duration={`${layer.duration}ms`} use:registerScene={layer.key}>
  <g class="body">
    <g class="head" class:sprite={layer.sprite} class:concern={layer.concern} class:attention={layer.attention}>
      {#if layer.sprite}
        <svg x={layer.expressive ? -9 : -7.6} y="2" width="76.8" height="68.266667" viewBox="0 0 384 341.333333" overflow="hidden">
          <g clip-path={`url(#${id}-frame)`}>
            <image class="frames" class:play={layer.play} class:browse={!layer.play} href={layer.sheet} style:--gaffer-ink-filter={`url(#${id}-ink)`} width="1536" height="1024" y={-layer.row * 1024 / 3} />
          </g>
        </svg>
      {:else}
        <g transform={variant === 'portrait' ? 'translate(3.67 2) scale(.1333)' : 'translate(8.2 4.6) scale(.0878)'}><GafferRig figure={variant === 'portrait' ? 'face' : 'bust'} mood={gafferMood(layer.phase, layer.pose)} act={(layer.concern || layer.attention) && !['shake', 'listen', 'watch'].includes(layer.reaction) ? '' : layer.reaction} actKey={reactionKey} {still} /></g>
      {/if}
    </g>
    <!-- The surrounding work card carries the semantic status colour and text. -->
    {#if layer.concern}
      <g class="badge snag"><path d="m53 39 10 20H43z" /><path d="M53 45v6m0 3v1" class="ink" /></g>
    {:else if layer.attention}
      <g class="badge question"><path d="M45 41h17v15H52l-5 4v-4h-2z" /><path class="ink" d="M50 46v-1h7v5h-3v2m0 1v2" /></g>
    {:else if layer.pose === 'asleep'}
      <path class="zzz" d="M50 10h6l-6 6h6" /><path class="zzz late" d="M56 3h6l-6 5h6" />
    {:else if layer.reaction === 'handover'}
      <!-- A job ticket with a tick, handed out to the right: the job is started and on its way. -->
      <g class="badge ticket"><path d="M44 42h13l5 5v15H44z" /><path class="ink" d="m48 53 3 3 7-8" /></g>
    {:else if layer.reaction === 'thumbs-up'}
      <g class="badge thumb"><path d="M44 49h4v-3h2v-9h5v10h7v15H44z" /><path class="ink" d="M48 50v11M55 51.5h7M55 56.5h7" /></g>
    {:else if layer.reaction === 'whistle'}
      <g class="badge tune"><path d="M55 14V5l7-2v9" /><circle cx="53.5" cy="14" r="1.6" /><circle cx="60.5" cy="12" r="1.6" /></g>
    {:else if !layer.sprite && (layer.phase === 'searching' || layer.phase === 'fetching')}
      <g class="badge magnifier"><circle cx="52" cy="47" r="7" /><path d="m57 53 5 8" /></g>
    {:else if !layer.sprite && layer.phase === 'editing'}
      <g class="badge pencil"><path d="m49 58 9-19 4 2-9 19-5 3z" /><path class="ink" d="m48 63 2-5 3 2" /></g>
    {:else if !layer.sprite && layer.phase === 'running'}
      <g class="badge watch"><path d="M52 40v-3m-3 0h6" /><circle cx="52" cy="51" r="10" /><path class="watch-hand ink" d="M52 44v7l4 3" /></g>
    {:else if !layer.sprite && layer.phase === 'responding'}
      <g class="badge notes"><path d="M44 42h16v20H44z" /><path class="ink" d="M47 47h10m-10 4h10m-10 4h7" /></g>
    {:else if !layer.sprite && layer.phase === 'planning'}
      <path class="thought" d="M49 12h4v4h-4zM56 5h5v5h-5zM49 20h2v2h-2z" />
    {/if}
  </g>
  </g>
  {/each}
  </g>
</svg>

<style>
  .gaffer-avatar { display: block; width: 100%; height: 100%; overflow: visible; isolation: isolate; }
  /* Scenes blend with each other as they swap, never with the tile behind them. */
  .poke { transform-origin: 32px 52px; isolation: isolate; }
  .scene { mix-blend-mode: plus-lighter; }
  .scene.entering { animation: scene-in var(--gaffer-transition-duration) ease-out; }
  .scene.leaving { animation: scene-out var(--gaffer-transition-duration) ease-out forwards; }
  /* Restart only the fade when interrupted, keeping the existing pose and body animation. */
  .scene.leaving.alternate { animation-name: scene-out-alternate; }
  .body { transform-origin: 32px 52px; }
  .head { transform-origin: 32px 44px; }
  /* The shadows are a hard edge in the background's colour, so a badge stands clear of the shirt behind it. */
  .badge { fill: var(--gaffer-paper); stroke: var(--gaffer-paper); stroke-width: 1.5; stroke-linejoin: round; filter: drop-shadow(1.3px 0 var(--gaffer-ink)) drop-shadow(-1.3px 0 var(--gaffer-ink)) drop-shadow(0 1.3px var(--gaffer-ink)) drop-shadow(0 -1.3px var(--gaffer-ink)); }
  .badge .ink { fill: none; stroke: var(--gaffer-ink); }
  .magnifier { fill: var(--gaffer-screen); stroke-width: 2.5; }
  .zzz { stroke: var(--gaffer-paper); stroke-width: 1.5; animation: snooze 3.6s ease-in-out infinite; }
  .zzz.late { animation-delay: 600ms; }
  .thought { fill: var(--gaffer-paper); }
  .tune path { fill: none; }
  /* Anticipation, action, a held expression, then settling; the last frame is a still resting pose. Each gesture keeps its own
     time: a scratch goes back for more, a sip is held, a biscuit is dunked twice. */
  .frames { transform: translateX(-1152px); }
  .frames.play { animation: tip-frames var(--gaffer-gesture-duration) steps(1, end); }
  .scene[data-artwork='reading'] .frames.play { animation-name: read-frames; }
  /* A long read is still a read: with no gesture playing he works down the page. */
  .scene[data-artwork='reading'] .frames.browse { animation: read-frames 6s steps(1, end) infinite; }
  .scene[data-artwork='tea'] .frames.play { animation-name: sip-frames; }
  .scene[data-artwork='biscuit'] .frames.play { animation-name: dunk-frames; }
  .scene[data-artwork='shrug'] .frames.play { animation-name: shrug-frames; }
  .scene[data-artwork='huff'] .frames.play { animation-name: huff-frames; }
  .scene:is([data-artwork='scratch-head'], [data-artwork='scratch-ear']) .frames.play { animation-name: scratch-frames; }
  .scene[data-artwork='scratch-chin'] .frames.play { animation-name: rub-frames; }
  .scene[data-artwork='look-around'] .frames.play { animation-name: glance-frames; }
  .scene[data-artwork='nose-twitch'] .frames.play { animation-name: twitch-frames; }
  .scene[data-artwork='rest-head'] .frames.play { animation-name: rest-frames; }
  .scene.performing .body { animation: bust-motion var(--gaffer-gesture-duration) cubic-bezier(.37, 0, .25, 1); }
  .scene.performing[data-artwork='shrug'] .body { animation-name: shrug-motion; }
  .scene.performing[data-artwork='huff'] .body { animation-name: huff-motion; }
  .scene.performing[data-artwork='rest-head'] .body { animation-name: rest-motion; }
  /* The sheets draw the whole bust, shoulders included, so nothing here rotates it: a person nods, leans and glances, they do
     not tip over like a rigid board. A head that moves by itself belongs to the rig. */
  .badge { transform-origin: 53px 51px; animation: badge-in 320ms cubic-bezier(.2, 1.4, .4, 1); }
  .scene[data-reaction='scribble'] .pencil { transform-origin: 51px 56px; animation: scribble var(--gaffer-gesture-duration) ease-in-out; }
  .scene[data-reaction='watch'] .watch-hand { transform-origin: 52px 51px; animation: clock-check var(--gaffer-gesture-duration) ease-in-out; }
  .ticket { transform-origin: 53px 52px; }
  .scene[data-reaction='handover'] .ticket { animation: handover var(--gaffer-gesture-duration) cubic-bezier(.16, 1, .3, 1) both; }
  .scene[data-reaction='thumbs-up'] .thumb { transform-origin: 53px 62px; animation: thumb-up var(--gaffer-gesture-duration) cubic-bezier(.16, 1, .3, 1) both; }
  .scene[data-reaction='whistle'] .tune { transform-origin: 57px 12px; animation: tune-drift 1.5s ease-in-out 2 both; }
  .paused * { animation: none !important; }
  @keyframes scene-in { from { opacity: var(--gaffer-fade-from); } to { opacity: 1; } }
  @keyframes scene-out { from { opacity: var(--gaffer-fade-from); } to { opacity: 0; } }
  @keyframes scene-out-alternate { from { opacity: var(--gaffer-fade-from); } to { opacity: 0; } }
  @keyframes tip-frames { 0% { transform: translateX(0); } 20% { transform: translateX(-384px); } 44% { transform: translateX(-768px); } 56% { transform: translateX(-384px); } 64% { transform: translateX(-768px); } 74%, 100% { transform: translateX(-1152px); } }
  @keyframes read-frames { 0% { transform: translateX(0); } 20% { transform: translateX(-384px); } 34% { transform: translateX(-768px); } 42% { transform: translateX(-384px); } 48% { transform: translateX(-768px); } 60% { transform: translateX(-384px); } 67% { transform: translateX(-768px); } 76%, 100% { transform: translateX(-1152px); } }
  @keyframes sip-frames { 0% { transform: translateX(0); } 18% { transform: translateX(-384px); } 32% { transform: translateX(-768px); } 60% { transform: translateX(-384px); } 70%, 100% { transform: translateX(-1152px); } }
  @keyframes dunk-frames { 0% { transform: translateX(0); } 18% { transform: translateX(-384px); } 32% { transform: translateX(-768px); } 39% { transform: translateX(-384px); } 46% { transform: translateX(-768px); } 60% { transform: translateX(-384px); } 68%, 100% { transform: translateX(-1152px); } }
  @keyframes shrug-frames { 0% { transform: translateX(0); } 16% { transform: translateX(-384px); } 30% { transform: translateX(-768px); } 38% { transform: translateX(-384px); } 45% { transform: translateX(-768px); } 62% { transform: translateX(-384px); } 74%, 100% { transform: translateX(-1152px); } }
  @keyframes huff-frames { 0% { transform: translateX(0); } 16% { transform: translateX(-384px); } 40% { transform: translateX(-768px); } 76%, 100% { transform: translateX(-1152px); } }
  @keyframes scratch-frames { 0% { transform: translateX(0); } 18% { transform: translateX(-384px); } 27% { transform: translateX(-768px); } 33% { transform: translateX(-384px); } 39% { transform: translateX(-768px); } 45% { transform: translateX(-384px); } 49% { transform: translateX(-768px); } 56% { transform: translateX(-384px); } 62% { transform: translateX(-768px); } 68% { transform: translateX(-384px); } 74%, 100% { transform: translateX(-1152px); } }
  @keyframes rub-frames { 0% { transform: translateX(0); } 18% { transform: translateX(-384px); } 33% { transform: translateX(-768px); } 41% { transform: translateX(-384px); } 48% { transform: translateX(-768px); } 58% { transform: translateX(-384px); } 66% { transform: translateX(-768px); } 76%, 100% { transform: translateX(-1152px); } }
  @keyframes glance-frames { 0% { transform: translateX(0); } 16% { transform: translateX(-384px); } 36% { transform: translateX(-1152px); } 42% { transform: translateX(-768px); } 72%, 100% { transform: translateX(-1152px); } }
  @keyframes twitch-frames { 0% { transform: translateX(0); } 18% { transform: translateX(-384px); } 28% { transform: translateX(-768px); } 34% { transform: translateX(-384px); } 40% { transform: translateX(-768px); } 45% { transform: translateX(-384px); } 48% { transform: translateX(-768px); } 56% { transform: translateX(-384px); } 64%, 100% { transform: translateX(-1152px); } }
  @keyframes rest-frames { 0% { transform: translateX(0); } 12% { transform: translateX(-384px); } 26% { transform: translateX(-768px); } 90% { transform: translateX(-384px); } 95%, 100% { transform: translateX(-1152px); } }
  @keyframes bust-motion { 0%, 100% { transform: none; } 12% { transform: translateY(.4px); } 38% { transform: translateY(-.4px); } 68% { transform: translateY(.3px); } 88% { transform: none; } }
  @keyframes shrug-motion { 0%, 14%, 78%, 100% { transform: none; } 32%, 58% { transform: translateY(-1.2px); } }
  @keyframes huff-motion { 0%, 14%, 100% { transform: none; } 30% { transform: translateY(-1.4px); } 46%, 74% { transform: translateY(.8px); } }
  @keyframes rest-motion { 0%, 20%, 94%, 100% { transform: none; } 38%, 74% { transform: translateY(1px); } 56% { transform: translateY(-.3px); } }
  @keyframes badge-in { from { opacity: 0; transform: translateY(3px) scale(.6); } }
  @keyframes snooze { 0%, 100% { opacity: .35; transform: translate(-1px, 2px); } 50% { opacity: 1; transform: none; } }
  @keyframes scribble { 20%, 60% { transform: rotate(-8deg); } 40%, 80% { transform: rotate(5deg); } }
  @keyframes clock-check { 60% { transform: rotate(30deg); } }
  /* Out from his chest, held long enough to read, then off to the right where the work goes. */
  @keyframes handover { 0% { opacity: 0; transform: translate(-10px, 6px) scale(.7); } 22% { opacity: 1; transform: none; } 78% { opacity: 1; transform: none; } 100% { opacity: 0; transform: translate(6px, -3px); } }
  @keyframes thumb-up { 0% { opacity: 0; transform: translateY(12px) scale(.7); } 18% { opacity: 1; transform: none; } 30%, 50% { transform: translateY(-2px); } 40%, 60% { transform: none; } 84% { opacity: 1; transform: none; } 100% { opacity: 0; transform: translateY(8px); } }
  @keyframes tune-drift { 0% { opacity: 0; transform: translate(-1px, 7px) scale(.6) rotate(-8deg); } 25% { opacity: 1; } 60% { transform: translate(1px, 1px) rotate(8deg); } 75% { opacity: 1; } 100% { opacity: 0; transform: translate(3px, -6px) rotate(-6deg); } }
  @media (prefers-reduced-motion: reduce) { .gaffer-avatar * { animation: none !important; } }
</style>
