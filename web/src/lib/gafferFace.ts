import type { GafferPhase } from './gafferProgress'
import type { GafferPose, GafferReaction } from './gafferPersonality'

// What Gaffer's face does, as data. A face is a set of positions for his movable parts, a beat is a face reached at a time, and
// a performance is a list of beats. GafferRig.svelte draws the parts and eases between beats, so a new performance is a new
// line in ACTS. Distances are in the units of his drawing (gafferArt.ts): 8 of them are about one pixel on the launcher.
export type GafferMouth = 'smirk' | 'flat' | 'grin' | 'frown' | 'small' | 'open'
export type GafferFace = {
  /** Where the pupils sit: right and down are positive. */
  look: [number, number]
  /** How far each lid is down, from 0 (open) to 1 (shut). */
  lids: [number, number]
  /** Each brow's height; up is negative. */
  brows: [number, number]
  /** Each brow's lean, in degrees. */
  lean: [number, number]
  mouth: GafferMouth
  /** The cap's lift and tilt. */
  cap: [number, number]
  /** The head across, down and tilted, on still shoulders. */
  head: [number, number, number]
  /** The whole of him, for a breath. */
  body: number
}
export type GafferBeat = [ms: number, face: Partial<GafferFace>]
export type GafferMood = '' | 'thinking' | 'reading' | 'focused' | 'watching' | 'talking' | 'alert' | 'worried' | 'asleep'

export const GAFFER_REST: GafferFace = { look: [0, 0], lids: [0, 0], brows: [0, 0], lean: [0, 0], mouth: 'smirk', cap: [0, 0], head: [0, 0, 0], body: 0 }

/** The face that goes with a kind of work. It is held with motion off too, so the state still shows. */
export const GAFFER_MOODS: Record<GafferMood, Partial<GafferFace>> = {
  '': {},
  thinking: { look: [-8, -8], brows: [-6, -10], mouth: 'flat' },
  reading: { look: [0, 7], lids: [.18, .18] },
  focused: { look: [6, 7], lids: [.24, .24], brows: [8, 14], mouth: 'flat' },
  watching: { look: [8, 7], brows: [0, -6] },
  talking: { mouth: 'small' },
  alert: { brows: [-16, -8], mouth: 'small', head: [0, -5, 0] },
  worried: { look: [0, 4], brows: [-6, 6], lean: [-10, 12], mouth: 'frown' },
  asleep: { lids: [1, 1], brows: [8, 16], mouth: 'flat', head: [0, 14, 0] },
}

export function gafferMood(phase: GafferPhase, pose: GafferPose = 'duty'): GafferMood {
  if (pose === 'concerned' || ['error', 'cancelled', 'connecting', 'reconnecting'].includes(phase)) return 'worried'
  if (pose === 'attention' || phase === 'approval' || phase === 'question') return 'alert'
  if (pose === 'asleep') return 'asleep'
  switch (phase) {
    case 'planning': return 'thinking'
    case 'reading': case 'searching': case 'fetching': return 'reading'
    case 'editing': return 'focused'
    case 'running': case 'background': case 'waiting': return 'watching'
    case 'responding': return 'talking'
    default: return ''
  }
}

/** Moods that keep moving for as long as they last. Each starts again after its last beat. */
export const GAFFER_LOOPS: Partial<Record<GafferMood, GafferBeat[]>> = {
  thinking: [[0, {}], [1_300, { look: [9, -8] }], [2_100, { look: [9, -8], brows: [-14, -2], head: [0, 0, 3] }], [3_100, { lids: [1, 1] }], [3_220, {}], [4_200, {}]],
  reading: [[0, { look: [-10, 7] }], [420, { look: [-2, 7] }], [840, { look: [7, 7] }], [1_300, { look: [-10, 8] }], [1_720, { look: [-2, 8] }], [2_140, { look: [7, 8] }], [2_600, { lids: [1, 1] }], [2_720, {}], [3_100, {}]],
  talking: [[0, { mouth: 'open' }], [150, { mouth: 'small' }], [310, { mouth: 'open' }], [470, { mouth: 'flat' }], [640, { mouth: 'small' }], [780, { mouth: 'open', brows: [-8, -8] }], [960, { mouth: 'flat' }], [1_250, {}], [1_400, { lids: [1, 1], mouth: 'flat' }], [1_510, { mouth: 'flat' }], [1_900, {}]],
  asleep: [[0, { head: [0, 14, 0] }], [1_700, { head: [0, 20, 0], mouth: 'small' }], [3_600, { head: [0, 14, 0] }]],
}

const SHUT = { lids: [1, 1] as [number, number] }
/** What he does between performances, so a resting face is never a photograph. Blinks lead because people mostly blink. */
export const GAFFER_FIDGETS: GafferBeat[][] = [
  [[0, SHUT], [110, {}]],
  [[0, SHUT], [110, {}]],
  [[0, SHUT], [110, {}]],
  [[0, SHUT], [100, {}], [230, SHUT], [330, {}]],
  [[0, { look: [-13, 0] }], [900, SHUT], [1_010, {}]],
  [[0, { look: [9, 0] }], [900, SHUT], [1_010, {}]],
  [[0, { body: -4, head: [0, -4, 0] }], [900, {}]],
]

/** One-shot performances of the face. Every list ends at rest and inside gafferGestureMs of its name. */
export const GAFFER_ACTS: Partial<Record<GafferReaction, GafferBeat[]>> = {
  nod: [[0, { head: [0, 16, 0], lids: [.4, .4] }], [330, { head: [0, -4, 0] }], [620, { head: [0, 12, 0], lids: [.4, .4] }], [920, {}]],
  shake: [[0, { head: [-13, 0, -2], lids: [.35, .35], brows: [8, 10], mouth: 'frown' }], [240, { head: [13, 0, 2], lids: [.35, .35], brows: [8, 10], mouth: 'frown' }], [480, { head: [-10, 0, -1], brows: [8, 10], mouth: 'frown' }], [720, { head: [7, 0, 0], brows: [4, 6], mouth: 'flat' }], [960, {}]],
  ponder: [[0, { look: [-10, -8], brows: [-4, -16], head: [-5, -4, -4], mouth: 'flat' }], [1_050, { look: [10, -8], brows: [-14, -4], head: [5, -4, 4], mouth: 'flat' }], [1_950, SHUT], [2_070, {}]],
  scan: [[0, { look: [-13, 0], head: [-8, 0, 0], brows: [4, 6] }], [800, { look: [9, 0], head: [8, 0, 0], brows: [4, 6] }], [1_600, { look: [-13, 3], head: [-8, 2, 0], lids: [.3, .3] }], [2_300, SHUT], [2_420, {}]],
  scribble: [[0, { look: [6, 8], lids: [.3, .3], head: [0, 6, 0], mouth: 'flat' }], [500, { look: [2, 8], lids: [.3, .3], head: [0, 9, 0], mouth: 'flat' }], [900, { look: [8, 8], lids: [.3, .3], head: [0, 6, 0], mouth: 'flat' }], [1_350, {}]],
  watch: [[0, { look: [9, 8], head: [6, 8, 3] }], [900, { look: [9, 8], head: [6, 8, 3], brows: [-14, -12] }], [1_350, {}]],
  listen: [[0, { head: [-7, -4, -6], brows: [-14, -8], mouth: 'small' }], [1_350, {}]],
  startle: [[0, { cap: [-40, -6], brows: [-22, -16], head: [0, -14, 0], mouth: 'open' }], [280, { cap: [-26, 5], brows: [-18, -12], head: [0, 3, 0], mouth: 'small' }], [520, { cap: [0, -3], brows: [-10, -6], mouth: 'small' }], [760, SHUT], [860, {}]],
  stretch: [[0, { ...SHUT, head: [0, 12, 0], mouth: 'flat' }], [350, { ...SHUT, head: [0, -14, -3], brows: [-14, -10], mouth: 'open' }], [1_200, { lids: [.5, .5], head: [0, -4, 0] }], [1_500, {}]],
  handover: [[0, { head: [0, 14, 0], lids: [.5, .5] }], [380, { mouth: 'grin', brows: [-10, -8] }], [1_350, {}]],
  'tip-cap': [[0, { cap: [-10, -7], head: [0, 5, 0] }], [260, { cap: [-30, -12], head: [0, 10, 2], mouth: 'grin', lids: [.3, .3] }], [1_100, { cap: [-8, 3], mouth: 'grin' }], [1_380, { mouth: 'grin' }], [1_900, {}]],
  wink: [[0, { lids: [0, 1], brows: [-10, 12], head: [4, 3, 4], mouth: 'grin' }], [520, { brows: [-6, 0], mouth: 'grin' }], [1_050, {}]],
  eyebrow: [[0, { brows: [6, -20] }], [260, { brows: [6, 4] }], [480, { brows: [6, -20] }], [700, { brows: [6, 4] }], [940, { brows: [-20, -20], look: [0, -3] }], [1_600, {}]],
  whistle: [[0, { mouth: 'small', look: [8, -8], brows: [-10, -10] }], [500, { mouth: 'small', look: [8, -8], brows: [-10, -10], head: [-6, 0, -4] }], [1_000, { mouth: 'small', look: [8, -8], brows: [-14, -10], head: [6, 0, 4] }], [1_500, { mouth: 'small', look: [-9, -8], brows: [-10, -10], head: [-6, 0, -4] }], [2_000, { mouth: 'small', look: [-9, -8], brows: [-10, -14], head: [6, 0, 4] }], [2_500, SHUT], [2_620, {}]],
  yawn: [[0, { lids: [.5, .5], mouth: 'small' }], [450, { ...SHUT, mouth: 'open', brows: [-18, -14], head: [0, -14, -4] }], [1_750, { lids: [.7, .7], mouth: 'small', head: [0, 6, 0] }], [2_250, SHUT], [2_400, { lids: [.3, .3], mouth: 'flat' }], [2_800, {}]],
  chuckle: [[0, { mouth: 'grin', lids: [.45, .45], brows: [-8, -6] }], ...[180, 480, 780, 1_080].flatMap((at): GafferBeat[] => [[at, { ...SHUT, mouth: 'open', brows: [-10, -8], head: [0, 9, 0], body: 3 }], [at + 150, { ...SHUT, mouth: 'grin', brows: [-10, -8], head: [0, -4, 0], body: 0 }]]), [1_450, { mouth: 'grin' }], [1_900, {}]],
  'straighten-cap': [[0, { look: [0, -9], brows: [-14, -10] }], [300, { look: [0, -9], brows: [-14, -10], cap: [-24, -9] }], [680, { look: [0, -9], brows: [-14, -10], cap: [-20, 8] }], [1_060, { look: [0, -9], cap: [4, 0], head: [0, 5, 0], lids: [.3, .3] }], [1_350, { mouth: 'grin' }], [1_850, {}]],
  doze: [[0, { lids: [.5, .5], mouth: 'flat' }], [700, { lids: [.85, .85], head: [0, 8, 2], mouth: 'flat' }], [1_400, { ...SHUT, head: [0, 20, 5], mouth: 'flat', brows: [8, 16] }], [2_900, { cap: [-26, -4], head: [0, -10, 0], brows: [-20, -16], mouth: 'small' }], [3_250, { look: [-13, 0], mouth: 'small' }], [3_750, { look: [9, 0], mouth: 'flat' }], [4_250, SHUT], [4_370, {}]],
  'thumbs-up': [[0, { head: [0, 10, 0], lids: [.4, .4] }], [300, { mouth: 'grin', brows: [-14, -10], head: [0, -5, 3] }], [1_000, { mouth: 'grin', lids: [0, 1], brows: [-12, 10], head: [0, 0, 3] }], [1_450, { mouth: 'grin' }], [1_950, {}]],
}

/** Performances that read at the size of a button, where only his face shows. */
export const GAFFER_FACE_ACTS: readonly GafferReaction[] = ['wink', 'eyebrow', 'straighten-cap', 'yawn', 'chuckle', 'doze', 'tip-cap']
/** How he answers being pointed at. */
export const GAFFER_GREETINGS: readonly GafferReaction[] = ['tip-cap', 'eyebrow', 'wink']
/** The quiet between performances on a button: about half a minute, so he never competes with the work. */
export const gafferFaceGap = (random = Math.random) => 25_000 + random() * 12_000
/** The quiet between fidgets. */
export const gafferFidgetGap = (random = Math.random) => 2_400 + random() * 4_200
