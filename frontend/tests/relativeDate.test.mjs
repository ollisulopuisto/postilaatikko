import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'
import { readFile } from 'node:fs/promises'

// The list's dates follow the app language (owner 2026-12-13: "Dec 9" in a
// Finnish interface). Transpiles the real module.
process.env.TZ = 'Europe/Helsinki'
const source = await readFile(new URL('../src/lib/utils/relativeDate.ts', import.meta.url), 'utf8')
const { outputText } = ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } })
const { comingTime, relativeDate } = await import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`)

const now = new Date('2026-12-13T12:00:00+02:00') // Sunday
const fi = { justNow: 'juuri nyt', yesterday: 'Eilen' }
const en = { justNow: 'just now', yesterday: 'Yesterday' }

test('Finnish dates in a Finnish interface', () => {
  assert.equal(relativeDate(new Date('2026-12-09T08:00:00+02:00'), now, 'fi', fi), 'Keskiviikko')
  assert.equal(relativeDate(new Date('2026-12-01T08:00:00+02:00'), now, 'fi', fi), '1.12.')
  assert.equal(relativeDate(new Date('2025-11-30T08:00:00+02:00'), now, 'fi', fi), '30.11.2025')
  assert.equal(relativeDate(new Date('2026-12-12T08:00:00+02:00'), now, 'fi', fi), 'Eilen')
})

test('English keeps its short month form', () => {
  assert.equal(relativeDate(new Date('2026-12-01T08:00:00+02:00'), now, 'en', en), 'Dec 1')
  assert.equal(relativeDate(new Date('2025-11-30T08:00:00+02:00'), now, 'en', en), 'Nov 30, 2025')
  assert.equal(relativeDate(new Date('2026-12-09T08:00:00+02:00'), now, 'en', en), 'Wednesday')
})

test('recent and invalid dates', () => {
  assert.equal(relativeDate(new Date(now.getTime() - 20_000), now, 'fi', fi), 'juuri nyt')
  assert.equal(relativeDate(new Date(now.getTime() - 5 * 60_000), now, 'fi', fi), '5m')
  assert.equal(relativeDate(new Date(now.getTime() - 3 * 3600_000), now, 'fi', fi), '3h')
  assert.equal(relativeDate(new Date('nope'), now, 'fi', fi), '')
  // Seven days back is no longer "this week": no weekday name that could mean next week.
  assert.equal(relativeDate(new Date('2026-12-06T08:00:00+02:00'), now, 'fi', fi), '6.12.')
})

test('a coming time names the weekday, and the date when it is far away', () => {
  const now = new Date(2026, 11, 25, 1, 0)
  assert.equal(comingTime(new Date(2026, 11, 27, 9), now, 'fi'), 'su 9.00')
  assert.equal(comingTime(new Date(2027, 0, 1, 9), now, 'fi'), 'pe 1.1. klo 9.00')
  assert.match(comingTime(new Date(2026, 11, 27, 9), now, 'en'), /^Sun 9:00\sAM$/)
})
