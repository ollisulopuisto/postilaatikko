import { test } from 'node:test'
import assert from 'node:assert/strict'
import ts from 'typescript'
import { readFile } from 'node:fs/promises'
const source = await readFile(new URL('../src/lib/components/list/frozenOrder.ts', import.meta.url), 'utf8')
const { outputText } = ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 } })
const { freezeOrder, updateFrozenOrder, frozenRows, appendFrozenRows, dropFrozenRows, restoreFrozenRows } = await import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`)
const key = row => JSON.stringify([row.accountId, row.threadId])
const clone = row => structuredClone(row)
// Cards by sender: an unread row and a read one have different places.
const signature = { place: row => JSON.stringify([row.latestDate, row.unreadCount > 0]), newer: (row, before) => row.latestDate > before.latestDate, clone }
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
  assert.deepEqual(next.changed, [key(row(2))])
  assert.deepEqual(next.fresh, [], 'a removal is not new mail')
  assert.deepEqual(frozenRows(next, key).map(item => item.threadId), ['t1', 't2', 't3', 't4', 't5', 't6', 't7', 't8', 't9'], 'older mail fills the end without notice')
})

test('a retained row confirmed gone leaves the snapshot and the pending count', () => {
  const c = { accountId: 'one', threadId: 'gone', unreadCount: 0 }
  let state = freezeOrder([a, c, b], clone)
  state = updateFrozenOrder(state, [a, b], key, signature)
  assert.deepEqual(frozenRows(state, key).map(row => row.threadId), ['same', 'gone', 'same'], 'passive removal keeps the row in place')
  assert.equal(state.changed.length, 1)
  state = dropFrozenRows(state, new Set([key(c)]), key)
  assert.deepEqual(frozenRows(state, key).map(row => row.accountId + row.threadId), ['onesame', 'twosame'])
  assert.equal(state.changed.length, 0, 'nothing left to re-sort for it')
})

// Owner report 2026-12-23: after an archive the list claimed "3 new or changed".
// They were the archived row, the older one that filled the page, and the next
// message, which had been read on opening.
test('an archive followed by reading the next message claims nothing', () => {
  const row = (n, unreadCount = 1) => ({ accountId: 'one', threadId: `t${n}`, unreadCount, latestDate: 100 - n })
  const byDay = { ...signature, place: item => String(item.latestDate) }
  let state = dropFrozenRows(freezeOrder([1, 2, 3, 4].map(n => row(n)), clone), new Set([key(row(2))]), key)
  state = updateFrozenOrder(state, [row(1), row(3, 0), row(4), row(5)], key, byDay)
  assert.deepEqual([state.changed, state.fresh], [[], []])
  assert.deepEqual(frozenRows(state, key).map(item => [item.threadId, item.unreadCount]), [['t1', 1], ['t3', 0], ['t4', 1], ['t5', 1]])
})

test('new mail is a new row above, or a newer message in a known one', () => {
  const row = (n, latestDate = 100 - n) => ({ accountId: 'one', threadId: `t${n}`, unreadCount: 1, latestDate })
  const state = updateFrozenOrder(freezeOrder([1, 2, 3].map(n => row(n)), clone), [row(9, 200), row(3, 150), row(1), row(2)], key, signature)
  assert.deepEqual(state.fresh.sort(), [key(row(3)), key(row(9))])
})

test('mail read in an unread view is not a change to announce', () => {
  const row = n => ({ accountId: 'one', threadId: `t${n}`, unreadCount: 1, latestDate: 100 - n })
  let state = freezeOrder([1, 2, 3].map(row), clone)
  frozenRows(state, key)[1].unreadCount = 0
  const expected = item => item.unreadCount === 0
  state = updateFrozenOrder(state, [row(1), row(3)], key, { ...signature, expected })
  assert.deepEqual(state.changed, [])
  assert.equal(updateFrozenOrder(state, [row(1)], key, { ...signature, expected }).changed.length, 1, 'an unread one that vanished is')
})

test('rows whose action failed return to their places', () => {
  const row = n => ({ accountId: 'one', threadId: `t${n}`, unreadCount: 1, latestDate: 100 - n })
  const rows = [1, 2, 3, 4].map(row)
  const dropped = dropFrozenRows(freezeOrder(rows, clone), new Set([key(rows[0]), key(rows[2])]), key)
  assert.deepEqual(frozenRows(dropped, key).map(item => item.threadId), ['t2', 't4'])
  const back = restoreFrozenRows(dropped, [{ row: rows[2], index: 2 }, { row: rows[0], index: 0 }], key, clone)
  assert.deepEqual(frozenRows(back, key).map(item => item.threadId), ['t1', 't2', 't3', 't4'])
  assert.deepEqual(restoreFrozenRows(back, [{ row: rows[0], index: 0 }], key, clone).baseline.length, 4, 'once')
})
