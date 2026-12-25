import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import assert from 'node:assert/strict'

const source = readFileSync(new URL('./PasswordInput.svelte', import.meta.url), 'utf8')

test('the show/hide button says its state once: its name changes, so it is not also a pressed toggle', () => {
  assert.match(source, /aria-label=\{visible \? 'Hide password' : 'Show password'\}/)
  assert.doesNotMatch(source, /aria-pressed/)
})
