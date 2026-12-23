<svelte:options namespace="svg" />

<script lang="ts">
  // Gaffer's face (and shoulders) as parts that move: brows, lids, pupils, mouth, cap, and a head on still shoulders. Every
  // dark part is cut out of the ink rather than painted, so he sits on any background in the ink colour around him.
  import { onDestroy, untrack } from 'svelte'
  import './gafferRig.css'
  import { CAP, SHOULDERS, SKULL } from './gafferArt'
  import { gafferGestureMs } from './gafferMotion'
  import { GAFFER_ACTS, GAFFER_FIDGETS, GAFFER_LOOPS, GAFFER_MOODS, GAFFER_REST, gafferFaceGap, gafferFidgetGap, type GafferBeat, type GafferFace, type GafferMood } from './gafferFace'
  import type { GafferReaction } from './gafferPersonality'

  const id = $props.id()
  let { figure = 'face', mood = '', act = '', actKey = 0, still = false, repertoire = [] }: {
    figure?: 'face' | 'bust'; mood?: GafferMood; act?: GafferReaction; actKey?: number
    still?: boolean
    /** Performances he gives by himself, now and then. A caller with its own schedule leaves this out. */
    repertoire?: readonly GafferReaction[]
  } = $props()

  let beat = $state<Partial<GafferFace>>({}), playing = $state<GafferReaction>('')
  const face = $derived<GafferFace>({ ...GAFFER_REST, ...GAFFER_MOODS[mood], ...(still ? {} : beat) })
  let timer: ReturnType<typeof setTimeout> | undefined, nextAct = Date.now() + gafferFaceGap(), lastAct: GafferReaction = ''

  function run(beats: GafferBeat[], lasts: number, then: () => void) {
    clearTimeout(timer)
    const step = (i: number) => {
      beat = beats[i][1]
      timer = setTimeout(() => i + 1 < beats.length ? step(i + 1) : then(), (beats[i + 1]?.[0] ?? lasts) - beats[i][0])
    }
    step(0)
  }
  function perform(next: GafferReaction) {
    const beats = GAFFER_ACTS[next]
    if (!beats) { rest(); return }
    playing = next
    run(beats, gafferGestureMs(next), rest)
  }
  // At rest he keeps to his mood's own movement, or blinks and glances, with a performance now and then if he has any.
  function rest() {
    clearTimeout(timer); beat = {}; playing = ''
    if (still) return
    const loop = GAFFER_LOOPS[mood]
    if (loop) { run(loop, loop.at(-1)![0], rest); return }
    timer = setTimeout(() => {
      const options = repertoire.filter(name => name !== lastAct)
      if (!mood && options.length && Date.now() >= nextAct) {
        lastAct = options[Math.floor(Math.random() * options.length)]
        nextAct = Date.now() + gafferFaceGap(); perform(lastAct)
        return
      }
      const fidget = GAFFER_FIDGETS[Math.floor(Math.random() * GAFFER_FIDGETS.length)]
      run(fidget, fidget.at(-1)![0], rest)
    }, gafferFidgetGap())
  }
  /** Play one now, for a caller that has an event rather than a state. */
  export function play(next: GafferReaction) { if (!still) perform(next) }
  let seen = ''
  $effect(() => {
    const next = act, key = `${act}:${actKey}`, urgent = mood === 'alert' || mood === 'worried', off = still
    untrack(() => {
      const fresh = key !== seen
      seen = key
      // A performance outlives an ordinary change of mood, never a request or a snag.
      if (off || !next) rest(); else if (fresh) perform(next); else if (!playing || urgent) rest()
    })
  })
  onDestroy(() => clearTimeout(timer))

  const MOUTHS = {
    smirk: 'M142 329H242V322h8v-7h7v-14h19v19h-11v8h-8v7h-7v8H142z',
    flat: 'M146 329h112v14H146z',
    grin: 'M130 307h18v14h108v-14h18v20h-9v11h-10v9h-106v-9h-10v-11h-9z',
    frown: 'M142 344v-13h14v-8h92v8h14v13h-20v-8h-80v8z',
    small: 'M186 321h30v7h7v17h-7v7h-30v-7h-7v-17h7z',
    open: 'M168 312h68v8h9v36h-9v10h-68v-10h-9v-36h9z',
  }
  const px = (x: number, y: number, turn = 0) => `translate(${x}px, ${y}px)${turn ? ` rotate(${turn}deg)` : ''}`
</script>

{#snippet eye(side: 0 | 1, x: number, width: number, pupil: number, pupilWidth: number, lines: string)}
  <clipPath id={`${id}-eye-${side}`}><rect {x} y="224.5" {width} height="52.5" /></clipPath>
  <g class="eyes" clip-path={`url(#${id}-eye-${side})`}>
    <rect {x} y="224" {width} height="53" class="cut" />
    <rect x={x + 2} y="233" width={width - 3.5} height="42" class="ink" />
    <g class="part" style:transform={px(...face.look)}>
      <rect x={pupil} y="230" width={pupilWidth} height="38" class="cut" />
      <rect x={pupil + pupilWidth * .52} y="237" width="11.5" height="10.5" class="ink" />
    </g>
    <g class="part lid" style:transform={px(0, face.lids[side] * 40)}>
      <rect x={x - 1} y="176" width={width + 2} height="50" class="ink" />
      <path class="mesh" d={lines} />
      <rect {x} y="224.5" {width} height="9" class="cut" />
    </g>
  </g>
{/snippet}

<mask id={`${id}-ink`} maskUnits="userSpaceOnUse" x="-80" y="-80" width="760" height="780">
  <g class="gaffer-rig part" class:still data-act={playing || undefined} style:transform={px(0, face.body)}>
    {#if figure === 'bust'}
      <!-- Placed so the shoulders and head land where the gesture sheets draw them, and he does not jump when one starts. -->
      <g transform="translate(-180 -29.6) scale(2.278)">
        <path class="ink" d={`${SHOULDERS.ink}${SHOULDERS.dash}`} />
        <path class="mesh shirt" d={SHOULDERS.grid} />
        <path d={SHOULDERS.cut} class="cut" />
      </g>
    {/if}
    <g transform={figure === 'bust' ? 'translate(94 -1) scale(1.01 .945)' : undefined}>
      <g class="part skull" style:transform={px(...face.head)}>
        <path class="gap" d={SKULL.ink} />
        <path class="ink" d={`${SKULL.ink}${SKULL.dash}${figure === 'face' ? SKULL.chin : ''}`} />
        <path class="mesh" d={SKULL.grid} />
        <path class="cut" d={`${SKULL.cut}M186 370h26v8h-26zM182 274h33v27h-33z`} />
        <rect x="185" y="274" width="29" height="14.5" class="ink" />
        {@render eye(0, 102, 71, 125.5, 38, 'M121.5 176V226M143.5 176V226M165.5 176V226M101 200H174')}
        {@render eye(1, 224, 75, 246, 35.5, 'M234 176V226M257.5 176V226M279.5 176V226M223 200H300')}
        <path class="part cut brow" d="M91 195.5h84V214H91z" style:transform={px(0, face.brows[0], face.lean[0])} />
        <path class="part cut brow right" d="M220 195h37v-9h9v-12h36v19h-27v7h-9v5h-8v9h-38z" style:transform={px(0, face.brows[1], face.lean[1])} />
        <path d={MOUTHS[face.mouth]} class="cut" />
        {#if face.mouth === 'open'}<path d="M174 319h56v8h-56z" class="ink" />{:else if face.mouth === 'grin'}<path d="M157 328h90v7h-90z" class="ink" />{/if}
        <g class="part cap" style:transform={px(...face.cap)}>
          <path class="ink" d={`${CAP.ink}${CAP.dash}`} />
          <path class="mesh" d={CAP.grid} />
        </g>
      </g>
    </g>
  </g>
</mask>
<!-- Larger than he is, so that nothing is cropped when he moves; it must not take a click meant for what is beside him. -->
<rect x="-80" y="-80" width="760" height="780" fill="currentColor" pointer-events="none" mask={`url(#${id}-ink)`} />
