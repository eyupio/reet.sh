import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import assert from 'node:assert/strict'

test('Deliver a change takes the same primary accent as Work with an agent', () => {
  const source = readFileSync(new URL('./StartWorkbench.svelte', import.meta.url), 'utf8')
  const buttons = source.split('<button').slice(1).map(chunk => chunk.slice(0, chunk.indexOf('</button>')))
  for (const label of ['Work with an agent', 'Deliver a change']) {
    const button = buttons.find(chunk => chunk.includes(`>${label}`)) ?? ''
    assert.match(button, /class="btn"/, `${label} keeps the shared button`)
    assert.match(button, /class:primary=\{!quiet\}/, `${label} takes the accent when the workbench is filled`)
  }
})
