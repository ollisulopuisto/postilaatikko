import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'
import { readFile } from 'node:fs/promises'

async function loadTracker() {
  const source = await readFile(new URL('../src/lib/components/viewer/pendingReadOnLeave.ts', import.meta.url), 'utf8')
  const { outputText } = ts.transpileModule(source, {
    compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 },
  })
  return import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`)
}

const { PendingReadOnLeave, readLimit } = await loadTracker()

test('opening and waiting keep unread messages pending without marking them', () => {
  const pending = new PendingReadOnLeave()
  pending.capture([{ id: 'a', isRead: false }, { id: 'b', isRead: true }])
  assert.deepEqual(pending.take(), ['a'])
})

test('leaving a thread marks exactly all messages unread at entry', () => {
  const pending = new PendingReadOnLeave()
  pending.capture([
    { id: 'read', isRead: true },
    { id: 'unread-1', isRead: false },
    { id: 'unread-2', isRead: false },
  ])
  assert.deepEqual(pending.take(), ['unread-1', 'unread-2'])
  assert.deepEqual(pending.take(), [])
})

test('direct A to B finalizes A before B gets its own unchanged snapshot', () => {
  const pending = new PendingReadOnLeave()
  pending.capture([{ id: 'a', isRead: false }])
  assert.deepEqual(pending.take(), ['a'])
  pending.capture([{ id: 'b', isRead: false }])
  assert.deepEqual(pending.take(), ['b'])
})

test('a later manual or external read-state update cancels only those IDs', () => {
  const pending = new PendingReadOnLeave()
  pending.capture([{ id: 'a', isRead: false }, { id: 'b', isRead: false }])
  pending.cancel(['a'])
  assert.deepEqual(pending.take(), ['b'])
})

test('refreshes cannot add a message that became unread after opening', () => {
  const pending = new PendingReadOnLeave()
  pending.capture([{ id: 'already-read', isRead: true }, { id: 'opened-unread', isRead: false }])
  assert.deepEqual(pending.take(), ['opened-unread'])
})

test('an unrendered or discarded snapshot can be cleared without a read operation', () => {
  const pending = new PendingReadOnLeave()
  pending.capture([{ id: 'startup', isRead: false }])
  pending.clear()
  assert.deepEqual(pending.take(), [])
})

test('unmatched unread context messages are not marked read when leaving the thread', () => {
  const pending = new PendingReadOnLeave()
  pending.capture([
    { id: 'matched-unread', isRead: false, matched: true },
    { id: 'context-unread', isRead: false, matched: false },
    { id: 'local-unread', isRead: false },
  ])
  assert.deepEqual(pending.take(), ['matched-unread', 'local-unread'])
})

test('the setting tells how long mail must be open before it counts as read', () => {
  assert.deepEqual([0, 1000, -2, -10, -1].map(readLimit), [0, 1000, 2000, 10000, null])
})

test('the time runs from the first showing until the mail is left', t => {
  let now = 100
  t.mock.method(performance, 'now', () => now)
  const pending = new PendingReadOnLeave()
  assert.equal(pending.openFor(), 0)
  pending.capture([{ id: 'a', isRead: false }])
  now = 1600
  pending.capture([{ id: 'a', isRead: false }]) // the same mail, loaded again
  assert.equal(pending.openFor(), 1500)
  pending.clear()
  assert.equal(pending.openFor(), 0)
  pending.capture([{ id: 'b', isRead: false }])
  now = 1700
  assert.equal(pending.openFor(), 100)
})
