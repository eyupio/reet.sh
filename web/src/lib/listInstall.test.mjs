import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'

const compile = name => ts.transpileModule(readFileSync(new URL(name, import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } }).outputText
const { SKILLS_CLI, listInstall } = await import(`data:text/javascript;base64,${Buffer.from(compile('./install.ts')).toString('base64')}`)

const address = 'https://x.example/l/a-1'

test('a list address installs with the plain command and with every skill', () => {
  const got = listInstall(address, 3, 5)
  assert.equal(got.pick, `npx ${SKILLS_CLI} add ${address}`)
  assert.equal(got.pick, 'npx skills@1.7.4 add https://x.example/l/a-1')
  assert.equal(got.every, `${got.pick} --skill '*'`)
})

test('the summary says how many of the list install with one command', () => {
  assert.equal(listInstall(address, 3, 5).summary, '3 of 5 install with one command')
  assert.equal(listInstall(address, 4, 4).summary, 'All 4 install with one command')
  assert.equal(listInstall(address, 1, 1).summary, 'All 1 install with one command')
})

test('nothing is offered when no skill installs', () => {
  assert.equal(listInstall(address, 0, 5), null)
  assert.equal(listInstall(address, 0, 0), null)
})

test('an address that is not safe to paste into a shell is not offered', () => {
  for (const bad of ['', 'https://x.example/l/a b', `https://x.example/l/a'b`, 'https://x.example/l/a"b', 'https://x.example/l/a`b', 'https://x.example/l/a$b', 'https://x.example/l/a\\b', 'https://x.example/l/a\nb']) {
    assert.equal(listInstall(bad, 3, 5), null, JSON.stringify(bad))
  }
})

test('the all-agents flag is never offered', () => {
  const got = listInstall(address, 3, 5)
  for (const text of Object.values(got)) assert.equal(text.includes('--all'), false, text)
})
