import assert from 'node:assert/strict'
import test from 'node:test'
import { GAFFER_ACTS, GAFFER_FACE_ACTS, GAFFER_FIDGETS, GAFFER_GREETINGS, GAFFER_LOOPS, GAFFER_MOODS, GAFFER_REST, gafferFaceGap, gafferFidgetGap, gafferMood } from './gafferFace.ts'
import { gafferGestureMs } from './gafferMotion.ts'
import { gafferPerformance } from './gafferPersonality.ts'

const SHEETS = ['tip-cap', 'scan', 'sip', 'biscuit', 'shrug', 'huff', 'scratch-head', 'scratch-chin', 'scratch-ear', 'look-around', 'nose-twitch', 'rest-head']
const inOrder = beats => beats.every(([at], i) => i === 0 ? at === 0 : at > beats[i - 1][0])

test('every performance of the face starts at once, runs in order and is back at rest before its time is up', () => {
  for (const [name, beats] of Object.entries(GAFFER_ACTS)) {
    assert.ok(inOrder(beats), `${name}: beats in order`)
    assert.deepEqual(beats.at(-1)[1], {}, `${name}: ends at rest`)
    assert.ok(beats.at(-1)[0] < gafferGestureMs(name), `${name}: rests at ${beats.at(-1)[0]} ms, inside ${gafferGestureMs(name)}`)
  }
  for (const beats of [...GAFFER_FIDGETS, ...Object.values(GAFFER_LOOPS)]) assert.ok(inOrder(beats))
  for (const beats of GAFFER_FIDGETS) assert.deepEqual(beats.at(-1)[1], {})
})

test('every face sets only parts the drawing has', () => {
  const parts = Object.keys(GAFFER_REST)
  const faces = [...Object.values(GAFFER_MOODS), ...[...Object.values(GAFFER_ACTS), ...Object.values(GAFFER_LOOPS), ...GAFFER_FIDGETS].flat().map(([, face]) => face)]
  for (const face of faces) for (const [part, value] of Object.entries(face)) {
    assert.ok(parts.includes(part), part)
    assert.equal(Array.isArray(value) ? value.length : 1, Array.isArray(GAFFER_REST[part]) ? GAFFER_REST[part].length : 1, part)
  }
})

test('whatever he is asked to perform exists, as a sheet or on his face', () => {
  for (const name of [...GAFFER_FACE_ACTS, ...GAFFER_GREETINGS]) assert.ok(GAFFER_ACTS[name], name)
  for (const phase of ['idle', 'editing', 'running']) for (let i = 0; i < 40; i++) {
    const name = gafferPerformance(phase, ['sip'], () => i / 40)
    assert.ok(SHEETS.includes(name) || GAFFER_ACTS[name], `${phase}: ${name}`)
  }
})

test('a snag or a request shows on his face whatever else he was doing', () => {
  for (const phase of ['error', 'cancelled', 'connecting', 'reconnecting']) assert.equal(gafferMood(phase, 'tea'), 'worried')
  for (const phase of ['approval', 'question']) assert.equal(gafferMood(phase, 'asleep'), 'alert')
  assert.equal(gafferMood('idle', 'asleep'), 'asleep')
  assert.equal(gafferMood('planning'), 'thinking')
  assert.equal(gafferMood('idle'), '')
})

test('the button is calm: about two performances a minute, with blinks between', () => {
  for (const random of [() => 0, () => .999]) {
    assert.ok(gafferFaceGap(random) >= 25_000 && gafferFaceGap(random) <= 37_000)
    assert.ok(gafferFidgetGap(random) >= 2_400 && gafferFidgetGap(random) < 7_000)
  }
})
