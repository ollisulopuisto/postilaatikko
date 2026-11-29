import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'
import { readFile } from 'node:fs/promises'
const source = await readFile(new URL('../src/lib/components/list/archiveTombstones.ts', import.meta.url), 'utf8')
const { outputText } = ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } })
const { ArchiveTombstones } = await import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`)

test('unread All Mail stale reloads cannot resurrect an archived row before reconciliation', () => {
  const state = new ArchiveTombstones()
  state.start(['m1'], 0)
  assert.deepEqual([...state.ids(1)], ['m1'])
  state.reconcile(new Set(['m1']))
  state.settle(['m1'])
  state.reconcile(new Set())
  assert.deepEqual([...state.ids(2)], ['m1'], 'a stale empty page before mail:reconciled is not confirmation')
  state.reconciled(['unrelated'])
  state.reconcile(new Set())
  assert.deepEqual([...state.ids(3)], ['m1'])
  state.reconciled(['m1'])
  state.reconcile(new Set(['m1']))
  assert.deepEqual([...state.ids(4)], ['m1'], 'a stale positive result remains hidden')
  state.reconcile(new Set())
  assert.equal(state.ids(5).size, 0)
})
test('failed action restores rows immediately without changing backend arrays', () => {
  const state = new ArchiveTombstones()
  const rows = [{ messageIds: ['m1'] }, { messageIds: ['m2'] }]
  state.start(['m1'], 0)
  const visible = () => rows.filter(row => !row.messageIds.some(id => state.ids(1).has(id)))
  assert.equal(visible().length, 1)
  state.fail(['m1'])
  assert.deepEqual(visible(), rows)
})
test('undo and bounded expiry do not hide mail forever', () => {
  const state = new ArchiveTombstones()
  state.start(['m1', 'm2'], 0)
  state.associate('op1', ['m1'])
  state.undo('op1')
  assert.deepEqual([...state.ids(1)], ['m2'])
  assert.equal(state.ids(30_000).size, 0)
  state.start(['m3'], 40_000)
  state.clear()
  assert.equal(state.ids(40_001).size, 0)
})
const list = await readFile(new URL('../src/lib/components/list/MessageList.svelte', import.meta.url), 'utf8')
test('displayed virtual rows and keyboard navigation use the same tombstone-filtered list', () => {
  assert.match(list, /\{#each displayedConversations as conv, index/)
  assert.match(list, /: displayedConversations\s*\)/)
  assert.match(list, /phase === 'failed'\) \{\s*archiveTombstones.fail\(ids\)/)
  assert.match(list, /archiveTombstones.reconciled\(/)
})
