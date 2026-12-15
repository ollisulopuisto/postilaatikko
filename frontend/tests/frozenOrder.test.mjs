import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'
import { readFile } from 'node:fs/promises'
const source = await readFile(new URL('../src/lib/components/list/frozenOrder.ts', import.meta.url), 'utf8')
const { outputText } = ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } })
const { freezeOrder, updateFrozenOrder, frozenRows, appendFrozenRows, dropFrozenRow } = await import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`)
const key = row => JSON.stringify([row.accountId, row.threadId])
const signature = row => JSON.stringify(row)
const clone = row => structuredClone(row)
const a = { accountId: 'one', threadId: 'same', unreadCount: 1 }
const b = { accountId: 'two', threadId: 'same', unreadCount: 1 }

test('selection/read and then another selection retain every identity and original group basis', () => {
  let state = freezeOrder([a, b], clone)
  state = updateFrozenOrder(state, [{ ...b, unreadCount: 0 }, { ...a, unreadCount: 0 }], key, signature)
  assert.deepEqual(frozenRows(state, key).map(key), [key(a), key(b)])
  assert.deepEqual(frozenRows(state, key).map(row => row.unreadCount), [0, 0], 'read indicators remain live')
  assert.deepEqual(state.baseline.map(row => row.unreadCount), [1, 1], 'group basis does not change on reading')
  assert.equal(state.changed.length, 2)
})
test('new arrivals, external removals and reordered rows wait until deliberate release', () => {
  const c = { accountId: 'one', threadId: 'new', unreadCount: 1 }
  const state = updateFrozenOrder(freezeOrder([a, b], clone), [c, b], key, signature)
  assert.deepEqual(frozenRows(state, key).map(key), [key(a), key(b)], 'passive removal retains the row until reconciliation')
  assert.equal(state.changed.length, 2)
  const released = freezeOrder(state.latest, clone)
  assert.deepEqual(frozenRows(released, key).map(key), [key(c), key(b)])
  assert.equal(released.changed.length, 0)
})
test('count is deduplicated and pagination adds only requested new identities', () => {
  let state = updateFrozenOrder(freezeOrder([a], clone), [{ ...a, unreadCount: 0 }], key, signature)
  state = updateFrozenOrder(state, [{ ...a, unreadCount: 0 }], key, signature)
  assert.equal(state.changed.length, 1)
  state = appendFrozenRows(state, [a, b], key, clone)
  assert.deepEqual(frozenRows(state, key).map(key), [key(a), key(b)])
  assert.equal(state.changed.length, 1)
})


test('retained filter-excluded rows keep last live read state, independent of grouping basis', () => {
  let state = freezeOrder([a, b], clone)
  const live = frozenRows(state, key)
  live[0].unreadCount = 0
  state = updateFrozenOrder(state, [b], key, signature)
  assert.equal(frozenRows(state, key)[0].unreadCount, 0)
  assert.equal(state.baseline[0].unreadCount, 1)
  frozenRows(state, key)[0].unreadCount = 2
  state = updateFrozenOrder(state, [b], key, signature)
  assert.equal(frozenRows(state, key)[0].unreadCount, 2, 'later flag events still update a retained row')
})

test('cached release followed by passive arrival still freezes, pagination appends rather than replacing', () => {
  const c = { accountId: 'three', threadId: 'c', unreadCount: 1 }
  const released = freezeOrder([a, b], clone)
  const passive = updateFrozenOrder(released, [c, a, b], key, signature)
  assert.deepEqual(frozenRows(passive, key).map(key), [key(a), key(b)])
  const next = appendFrozenRows(released, [a, b, c], key, clone)
  assert.deepEqual(frozenRows(next, key).map(key), [key(a), key(b), key(c)])
})

test('live headers stay bounded to frozen rows plus the current backend window', () => {
  const base = [{ ...a }, { ...b }]
  let state = freezeOrder(base, clone)
  state.live[0].unreadCount = 0
  for (let window = 0; window < 20; window++) {
    const next = Array.from({ length: 50 }, (_, i) => ({ accountId: 'one', threadId: `${window}-${i}`, unreadCount: 1 }))
    state = updateFrozenOrder(state, next, key, signature)
    assert.equal(state.live.length, base.length + next.length)
    assert.equal(frozenRows(state, key)[0].unreadCount, 0)
    assert.ok(state.live.every(row => base.some(item => key(item) === key(row)) || next.some(item => key(item) === key(row))))
  }
})

// 2026-12-07: five new mails showed "10 uutta tai muuttunutta". The list loads
// one page; the five oldest rows that fell off the page's end were counted as
// removed. Rows pushed past a full page are not changes.
test('rows pushed off the end of a full page by new arrivals are not counted', () => {
  const row = n => ({ accountId: 'one', threadId: `t${n}`, unreadCount: 0 })
  const page = [1, 2, 3, 4, 5, 6, 7, 8].map(row)
  const state = freezeOrder(page, clone)
  const arrivals = [101, 102, 103, 104, 105].map(row)
  const next = updateFrozenOrder(state, [...arrivals, ...page.slice(0, 3)], key, signature)
  assert.equal(next.changed.length, 5)
})

test('a row removed from inside a full page still counts', () => {
  const row = n => ({ accountId: 'one', threadId: `t${n}`, unreadCount: 0 })
  const page = [1, 2, 3, 4, 5, 6, 7, 8].map(row)
  const state = freezeOrder(page, clone)
  // t2 was archived elsewhere; t9 moved up to fill the page.
  const next = updateFrozenOrder(state, [1, 3, 4, 5, 6, 7, 8, 9].map(row), key, signature)
  assert.deepEqual(next.changed.sort(), [key(row(2)), key(row(9))].sort())
})

test('a retained row confirmed gone leaves the snapshot and the pending count', () => {
  const c = { accountId: 'one', threadId: 'gone', unreadCount: 0 }
  let state = freezeOrder([a, c, b], clone)
  state = updateFrozenOrder(state, [a, b], key, signature)
  assert.deepEqual(frozenRows(state, key).map(row => row.threadId), ['same', 'gone', 'same'], 'passive removal keeps the row in place')
  assert.equal(state.changed.length, 1)
  state = dropFrozenRow(state, key(c), key)
  assert.deepEqual(frozenRows(state, key).map(row => row.accountId + row.threadId), ['onesame', 'twosame'])
  assert.equal(state.changed.length, 0, 'nothing left to re-sort for it')
})
