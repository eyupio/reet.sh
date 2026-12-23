<script lang="ts">
  // Gaffer's face at the size of a button. He blinks and glances, gives a small performance about twice a minute, answers
  // being pointed at when he sits in a button, and tips his cap when the reply he was writing is done.
  import { onMount, untrack } from 'svelte'
  import './gafferCompanionAvatar.css'
  import GafferRig from './GafferRig.svelte'
  import { GAFFER_FACE_ACTS, GAFFER_GREETINGS, type GafferMood } from './gafferFace'
  import { gafferStill } from './gafferMotion'

  // `lively` is off for a face that is only a mark, such as an older reply's.
  let { size = 32, mood = '', lively = true }: { size?: number; mood?: GafferMood; lively?: boolean } = $props()
  let el: HTMLElement, rig: GafferRig
  onMount(() => {
    const button = el.closest('button')
    let greetings = 0
    const greet = () => rig.play(GAFFER_GREETINGS[greetings++ % GAFFER_GREETINGS.length])
    button?.addEventListener('pointerenter', greet); button?.addEventListener('focus', greet)
    return () => { button?.removeEventListener('pointerenter', greet); button?.removeEventListener('focus', greet) }
  })
  let was: GafferMood = ''
  $effect(() => {
    const now = mood
    untrack(() => { if (!now && (was === 'thinking' || was === 'talking')) rig.play('tip-cap'); was = now })
  })
</script>

<span bind:this={el} class="companion-face" data-mood={mood} style:width={`${size}px`} style:height={`${size}px`} aria-hidden="true">
  <svg viewBox="-13 6 418 432"><GafferRig bind:this={rig} {mood} still={$gafferStill || !lively} repertoire={GAFFER_FACE_ACTS} /></svg>
</span>
