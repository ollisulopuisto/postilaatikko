import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'
import { readFile } from 'node:fs/promises'

const load = async path => {
  const { outputText } = ts.transpileModule(await readFile(new URL(path, import.meta.url), 'utf8'), { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } })
  return import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`)
}
const { rowSentence } = await load('../src/lib/components/list/rowSentence.ts')
const { spokenDate } = await load('../src/lib/utils/relativeDate.ts')

test('a mail row is one sentence, and a resting state is not said', () => {
  const row = { first: [], who: 'Aino Esimerkki', subject: 'Kokous perjantaina', when: 'Eilen', marks: [] }
  assert.equal(rowSentence(row), 'Aino Esimerkki: Kokous perjantaina. Eilen.')
  assert.equal(rowSentence({ ...row, first: [false, 'Lukematon'], subject: 'Tuletko?', marks: ['3 viestiä', false, 'liite'] }), 'Lukematon. Aino Esimerkki: Tuletko? Eilen. 3 viestiä, liite.')
  assert.equal(rowSentence({ ...row, when: '' }), 'Aino Esimerkki: Kokous perjantaina.', 'a mail without a date')
})

test('a short time is said in words, a day as it is shown', () => {
  const now = new Date(2026, 11, 28, 15, 0), labels = { justNow: 'just now', yesterday: 'Yesterday' }
  const said = (date, locale = 'en') => spokenDate(date, now, locale, labels)
  assert.equal(said(new Date(2026, 11, 28, 14, 55)), '5 minutes ago')
  assert.equal(said(new Date(2026, 11, 28, 12, 0)), '3 hours ago')
  assert.equal(said(new Date(2026, 11, 28, 12, 0), 'fi'), '3 tuntia sitten')
  assert.equal(said(new Date(2026, 11, 27, 23, 0)), 'Yesterday')
  assert.equal(said(new Date(2026, 11, 28, 14, 59, 50)), 'just now')
  assert.equal(said(new Date('not a date')), '')
})
