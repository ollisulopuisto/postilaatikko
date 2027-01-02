import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'
import { readFile } from 'node:fs/promises'

const source = await readFile(new URL('../src/lib/undoHistory.ts', import.meta.url), 'utf8')
const { outputText } = ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } })
const { historyAction, historyDays, historyStatus } = await import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`)

const at = (day, hour, minute = 0) => new Date(2027, 0, day, hour, minute).toISOString()
const entry = (operationId, action, createdAt, more = {}) => ({ operationId, action, createdAt, description: action, expiresAt: '', messageCount: 1, state: 'sent', undoState: 'available', undoAvailable: true, ...more })
const shape = days => days.map(day => day.rows.map(row => row.kind === 'run' ? row.entries.map(e => e.operationId) : row.entry.operationId))

test('operations are under their day, and marking read many times in a row is one row', () => {
  const days = historyDays([
    entry('g', 'archive_read', at(2, 9)),
    entry('f', 'mark_read', at(2, 8, 3)), entry('e', 'mark_read', at(2, 8, 2)), entry('d', 'mark_read', at(2, 8, 1)),
    entry('c', 'mark_read', at(1, 23)), entry('b', 'mark_read', at(1, 22)),
    entry('a', 'trash', at(1, 21)),
  ])
  assert.deepEqual(shape(days), [['g', ['f', 'e', 'd']], ['c', 'b', 'a']], 'a run ends at midnight, and two are not a run')
})

test('archiving many times in a row keeps a row for each: they are what one comes to undo', () => {
  assert.deepEqual(shape(historyDays([1, 2, 3, 4].map(n => entry(String(n), 'archive', at(2, 9 - n))))), [['1', '2', '3', '4']])
})

test('an open run keeps its name when a newer one joins it', () => {
  const three = ['c', 'b', 'a'].map((id, n) => entry(id, 'mark_read', at(2, 9 - n)))
  const id = entries => historyDays(entries)[0].rows[0].id
  assert.equal(id([entry('d', 'mark_read', at(2, 10)), ...three]), id(three))
})

test('each operation is undoable or has one reason why not', () => {
  const status = more => historyStatus(entry('x', 'archive', at(2, 9), { undoAvailable: false, ...more }))
  assert.equal(historyStatus(entry('x', 'archive', at(2, 9))), 'undoable')
  assert.equal(status({ undoState: 'undone' }), 'undone')
  assert.equal(status({ blocked: 'changed' }), 'changed')
  assert.equal(status({ undoState: 'expired' }), 'expired')
  assert.equal(status({ undoState: 'outcome_unknown' }), 'unknown')
  assert.equal(status({ undoState: 'unavailable', state: 'outcome_unknown' }), 'unknown')
  assert.equal(status({ undoState: 'unavailable' }), 'unavailable')
})

test('every action of the service has a text of its own', async () => {
  const actions = await readFile(new URL('../../internal/automation/v1/actions.go', import.meta.url), 'utf8')
  const kinds = [...actions.matchAll(/ActionKind = "([a-z_]+)"/g)].map(match => match[1])
  assert.ok(kinds.length >= 16, 'the actions were found')
  const en = JSON.parse(await readFile(new URL('../src/lib/i18n/locales/en.json', import.meta.url), 'utf8'))
  const text = key => key.split('.').reduce((at, part) => at?.[part], en)
  assert.deepEqual(kinds.filter(kind => typeof text(historyAction(entry('x', kind, at(2, 9))).key) !== 'string'), [])
})
