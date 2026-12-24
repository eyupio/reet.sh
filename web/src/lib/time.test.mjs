import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'

const { outputText } = ts.transpileModule(readFileSync(new URL('./time.ts', import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } })
const { dayLabel, formatWhen } = await import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`)

const at = Date.UTC(2026, 10, 3, 12, 34)

test('formatWhen follows the chosen date order and time zone without seconds', () => {
  assert.match(formatWhen(at, 'UTC', 'dmy'), /3 Nov 2026/)
  assert.match(formatWhen(at, 'UTC', 'mdy'), /Nov 3, 2026/)
  assert.match(formatWhen(at, 'UTC', 'ymd'), /2026/)
  assert.match(formatWhen(at, 'UTC', 'dmy'), /12:34/)
  assert.doesNotMatch(formatWhen(at, 'UTC', 'dmy'), /:34:/)
  assert.match(formatWhen(at, 'America/New_York', 'dmy'), /7:34/)
})

test('a day is named in the same order and zone as a time, with its year where there is room', () => {
  assert.equal(dayLabel(at, 'UTC', 'dmy'), '3 Nov')
  assert.equal(dayLabel(at, 'UTC', 'mdy', true), 'Nov 3, 2026')
  assert.equal(dayLabel(Date.UTC(2026, 10, 3, 2), 'America/New_York', 'dmy'), '2 Nov')
  // A date the controller has already put in a zone.
  assert.equal(dayLabel('2026-11-27', 'UTC', 'dmy', true), '27 Nov 2026')
  assert.equal(dayLabel('', 'UTC', 'dmy', true), '')
  assert.match(dayLabel(at, 'Not/AZone', 'dmy'), /Nov/)
  // No order chosen is the device's own, as it is for a time.
  for (const order of ['locale', '', 'dmy', 'mdy', 'ymd']) assert.ok(formatWhen(at, 'UTC', order).startsWith(dayLabel(at, 'UTC', order, true)), order)
  assert.equal(dayLabel(at, 'UTC'), new Date(at).toLocaleDateString(undefined, { day: 'numeric', month: 'short', timeZone: 'UTC' }))
})

test('formatWhen falls back for no timestamp and an unknown zone', () => {
  assert.equal(formatWhen(0), '')
  assert.match(formatWhen(at, 'Not/AZone', 'dmy'), /2026/)
})

test('year, month, day is written in figures, with English words for a day that has no year', () => {
  assert.equal(formatWhen(at, 'UTC', 'ymd'), '2026-11-03 12:34')
  assert.equal(formatWhen(Date.UTC(2026, 0, 5, 0, 7), 'UTC', 'ymd'), '2026-01-05 00:07')
  assert.equal(formatWhen(at, 'America/New_York', 'ymd'), '2026-11-03 07:34')
  assert.equal(dayLabel(at, 'UTC', 'ymd', true), '2026-11-03')
  assert.equal(dayLabel(at, 'UTC', 'ymd'), 'Nov 3')
  assert.equal(dayLabel('2026-11-27', 'UTC', 'ymd', true), '2026-11-27')
  assert.equal(dayLabel(Date.UTC(2026, 10, 3, 2), 'America/New_York', 'ymd', true), '2026-11-02')
  // The long form is a heading over a day's events, which keeps its weekday.
  assert.equal(dayLabel(at, 'UTC', 'ymd', true, true), 'Tuesday 2026-11-03')
  assert.equal(dayLabel(at, 'UTC', 'ymd', false, true), 'Tuesday, November 3')
  assert.equal(dayLabel(Date.UTC(2026, 10, 3, 2), 'America/New_York', 'ymd', true, true), 'Monday 2026-11-02')
  assert.match(dayLabel(at, 'Not/AZone', 'ymd', true, true), /^(Tuesday|Wednesday) 2026-11-0[34]$/)
  assert.equal(dayLabel('', 'UTC', 'ymd', true), '')
  assert.match(formatWhen(at, 'Not/AZone', 'ymd'), /^2026-11-0[34] \d\d:\d\d$/)
  assert.match(dayLabel(at, 'Not/AZone', 'ymd', true), /^2026-11-0[34]$/)
})

test('the other orders read as they did, with and without the year and the time', () => {
  for (const [order, locale] of [['dmy', 'en-GB'], ['mdy', 'en-US'], ['locale', undefined]]) {
    const read = options => new Date(at).toLocaleString(locale, { timeZone: 'UTC', ...options })
    assert.equal(formatWhen(at, 'UTC', order), read({ dateStyle: 'medium', timeStyle: 'short' }))
    assert.equal(dayLabel(at, 'UTC', order), new Date(at).toLocaleDateString(locale, { timeZone: 'UTC', day: 'numeric', month: 'short' }))
    assert.equal(dayLabel(at, 'UTC', order, true), new Date(at).toLocaleDateString(locale, { timeZone: 'UTC', day: 'numeric', month: 'short', year: 'numeric' }))
    assert.equal(dayLabel(at, 'UTC', order, false, true), new Date(at).toLocaleDateString(locale, { timeZone: 'UTC', weekday: 'long', day: 'numeric', month: 'long' }))
  }
})

test('an impossible date reads the same in every order, and throws in none', () => {
  for (const order of ['locale', 'dmy', 'mdy', 'ymd']) {
    assert.equal(formatWhen(1e20, 'UTC', order), 'Invalid Date', order)
    assert.equal(dayLabel('not a day', 'UTC', order, true, true), 'not a day', order)
  }
})
