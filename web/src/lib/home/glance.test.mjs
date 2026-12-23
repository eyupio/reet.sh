import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'

const compile = path => ts.transpileModule(readFileSync(new URL(path, import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText
const g = await import(`data:text/javascript;base64,${Buffer.from(compile('./glance.ts')).toString('base64')}`)

const row = (top, left, width = 400) => ({ top, left, right: left + width, bottom: top + 40 })
const within = (p, w, h, vw, vh) => p.x >= 8 && p.y >= 8 && p.x + w <= vw - 8 && p.y + h <= vh - 8

test('sits to the right of the row when there is room', () => {
  assert.deepEqual(g.glancePosition(row(40, 20), 320, 280, 1200, 800), { x: 430, y: 40 })
})

test('flips to the left near the right edge', () => {
  const p = g.glancePosition(row(40, 800), 320, 280, 1200, 800)
  assert.ok(p.x < 800)
  assert.ok(within(p, 320, 280, 1200, 800))
})

test('stays inside a narrow viewport', () => {
  const p = g.glancePosition(row(300, 12, 360), 320, 280, 380, 720)
  assert.ok(within(p, 320, 280, 380, 720))
})

test('drops under a row that spans the width, clear of the names below it', () => {
  const p = g.glancePosition({ top: 100, bottom: 140, left: 24, right: 1256 }, 372, 320, 1280, 900)
  assert.deepEqual(p, { x: 900, y: 150 })
})

test('clamps a tall card above the bottom edge and below the top', () => {
  assert.equal(g.glancePosition(row(700, 20), 320, 280, 1200, 800).y, 512)
  assert.equal(g.glancePosition(row(-30, 20), 320, 280, 1200, 800).y, 8)
})
