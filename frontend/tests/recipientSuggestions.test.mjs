import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'
import { readFile } from 'node:fs/promises'

const source = await readFile(new URL('../src/lib/components/composer/recipientSuggestions.ts', import.meta.url), 'utf8')
const { outputText } = ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } })
const { acceptSuggestions } = await import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`)

const nas = { name: 'majavapato - Synology NAS', email: 'Olli.Sulopuisto@gmail.com' }
const other = { name: 'Other', email: 'other@example.test' }

test('a contact already added as a recipient is not suggested again', () => {
  const shown = acceptSuggestions([nas, other], { query: 'olli', currentQuery: 'olli', focused: true, recipients: [{ address: 'olli.sulopuisto@gmail.com' }] })
  assert.deepEqual(shown, [other])
})

test('results that arrive after the field lost focus are dropped', () => {
  assert.deepEqual(acceptSuggestions([other], { query: 'oth', currentQuery: 'oth', focused: false, recipients: [] }), [])
})

test('results for an older query are dropped', () => {
  assert.deepEqual(acceptSuggestions([other], { query: 'ot', currentQuery: '', focused: true, recipients: [] }), [])
})
