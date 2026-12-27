// The rows of the open folder: arrivals do not move them, removals leave at
// once and come back when they should. On the module the list uses, with real
// Svelte state and synthetic mail.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { loadModule } from './support/loadModule.mjs'

const { FolderRows } = await loadModule('components/list/folderRows.svelte.ts')
const mail = (n, more = {}) => ({ threadId: `t${n}`, accountId: 'A', folderId: 'inbox', latestDate: new Date(Date.UTC(2026, 11, 20) - n * 60000).toISOString(), unreadCount: 1, messageIds: [`m${n}`], participants: [], ...more })
const mails = (...numbers) => numbers.map(n => mail(n))

function open(numbers, more = {}) {
  const view = { accountId: 'A', folderId: 'inbox', filterMode: '', isVirtual: false, bySender: false, ...more }
  let reloads = 0
  const list = new FolderRows(() => view, () => { reloads += 1 })
  const answer = (rows, mode = 'passive') => { list.loadStarted(); list.receive(rows, mode) }
  answer(mails(...numbers), 'replace')
  list.total = numbers.length
  const remove = (ids, { delay = 0, search = '', results = [] } = {}) => list.remove(ids, delay, search, results, removal => list.takeOut(removal))
  return { list, view, answer, remove, reloads: () => reloads, shown: () => list.rows.map(row => Number(row.threadId.slice(1))) }
}

test('new mail waits: the rows stay, the count tells, and a deliberate action shows it', () => {
  const { list, answer, shown } = open([1, 2, 3])
  answer(mails(-1, 0, 1, 2, 3))
  assert.deepEqual(shown(), [1, 2, 3])
  assert.deepEqual([list.newMailCount, list.orderChanged, list.latest.length], [2, true, 5])
  list.settleOrder()
  assert.deepEqual(shown(), [-1, 0, 1, 2, 3])
  assert.deepEqual([list.newMailCount, list.orderChanged], [0, false])
})

test('an answer that says the same keeps the very same rows, so nothing is drawn anew', () => {
  const { list, answer } = open([1, 2])
  const before = [...list.rows]
  answer(mails(1, 2))
  assert.ok(list.rows.every((row, index) => row === before[index]))
})

test('reading a mail changes its mark, not the order', () => {
  const byDay = open([1, 2])
  assert.equal(byDay.list.countRead(['m1'], true), true)
  assert.deepEqual(byDay.list.rows.map(row => row.unreadCount), [0, 1])
  assert.equal(byDay.list.orderChanged, false)
  assert.equal(byDay.list.settledRow(byDay.list.rows[0]).unreadCount, 1, 'it is still grouped as when it took its place')
  assert.equal(byDay.list.countRead(['elsewhere'], true), false)
})

test('a mail that was read stays read when the rows are arranged anew', () => {
  const { list } = open([1, 2])
  list.countRead(['m1'], true)
  assert.deepEqual(list.latest.map(row => row.unreadCount), [0, 1])
  list.settleOrder()
  assert.deepEqual(list.rows.map(row => row.unreadCount), [0, 1])
  const waiting = open([1, 2])
  waiting.answer(mails(0, 1, 2)); waiting.list.countRead(['m1'], true); waiting.list.settleOrder()
  assert.deepEqual(waiting.list.rows.map(row => row.unreadCount), [1, 0, 1], 'also with new mail waiting')
})

test('a mail read in Unread stays until the user acts, and is not announced as a change', () => {
  const { list, answer, shown } = open([1, 2], { filterMode: 'unread' })
  list.countRead(['m1'], true); answer(mails(2))
  assert.deepEqual([shown(), list.orderChanged], [[1, 2], false])
})

test('a removed row leaves at once and an older answer does not bring it back', () => {
  const { list, answer, remove, shown } = open([1, 2, 3])
  remove(['m2'])
  assert.deepEqual([shown(), list.total], [[1, 3], 2])
  answer(mails(1, 2, 3))
  assert.deepEqual([shown(), list.orderChanged], [[1, 3], false])
  assert.deepEqual([list.removing(), list.removing(['t2']), list.removing(['t1'])], [true, true, false])
  list.settle(['m2'])
  assert.equal(list.removing(), false)
  answer(mails(1, 3))
  assert.deepEqual([shown(), list.removals.length, list.orderChanged], [[1, 3], 0, false])
})

test('an answer that was asked for before the action was confirmed does not settle it', () => {
  const { list, remove, shown } = open([1, 2])
  remove(['m1'])
  list.loadStarted(); list.settle(['m1']); list.receive(mails(1, 2), 'passive')
  assert.deepEqual([shown(), list.removals.length], [[2], 1])
})

test('a failed action puts the row back where it was, and the folder is read again', () => {
  const { list, remove, shown, reloads } = open([1, 2, 3])
  remove(['m2'])
  for (const removal of list.removalsOf(['m2'])) list.cancel(removal)
  assert.deepEqual([shown(), list.total, list.removals.length, reloads()], [[1, 2, 3], 3, 0, 1])
})

test('mail that stays in this view after the action, as in All Mail, takes its place again', () => {
  const { list, answer, remove, shown } = open([1, 2, 3])
  remove(['m2']); list.settle(['m2']); answer(mails(1, 2, 3))
  assert.deepEqual([shown(), list.orderChanged, list.removals.length], [[1, 2, 3], false, 0])
})

test('rows wait for the exit animation unless the action was quicker', t => {
  t.mock.timers.enable({ apis: ['setTimeout'] })
  const { list, remove, shown } = open([1, 2, 3])
  remove(['m1'], { delay: 200 }); remove(['m2'], { delay: 200 })
  assert.deepEqual(shown(), [1, 2, 3])
  assert.deepEqual(list.notLeaving(['m1', 'm3']), ['m3'])
  t.mock.timers.tick(200)
  assert.deepEqual(list.notLeaving(['m1', 'm3']), ['m1', 'm3'])
  assert.deepEqual([shown(), list.total], [[3], 1])
})

test('an answer during the exit animation is checked when the row is gone', t => {
  t.mock.timers.enable({ apis: ['setTimeout'] })
  const { list, remove, reloads } = open([1, 2])
  remove(['m1'], { delay: 200 })
  const before = reloads()
  list.settle(['m1'])
  assert.equal(reloads(), before)
  t.mock.timers.tick(200)
  assert.equal(reloads(), before + 1)
})

test('a second action on the same mail, or on part of a conversation, removes nothing more', () => {
  const { list, remove, shown } = open([1, 2])
  remove(['m1']); remove(['m1'])
  assert.equal(list.removals.length, 1)
  list.receive([mail(2, { messageIds: ['m2', 'reply'] })], 'replace')
  remove(['m2'])
  assert.deepEqual([shown(), list.removals.length], [[2], 1])
})

test('after a switch of folder a late removal leaves the open rows and their count alone', t => {
  t.mock.timers.enable({ apis: ['setTimeout'] })
  const { list, view, remove, shown } = open([1, 2])
  remove(['m1'], { delay: 200 })
  const [removal] = list.removals
  view.folderId = 'other'; list.show(mails(1, 5), 9)
  t.mock.timers.tick(200)
  assert.deepEqual([shown(), list.total, list.isOpen(removal)], [[1, 5], 9, false])
  list.cancel(removal)
  assert.deepEqual([shown(), list.total], [[1, 5], 9])
})

test('a virtual folder hides the row until the provider agrees, and 30 seconds at most', t => {
  t.mock.timers.enable({ apis: ['setTimeout', 'Date'] })
  const { list, answer, remove, shown, reloads } = open([1, 2, 3], { isVirtual: true })
  remove(['m1']); remove(['m2'])
  list.settle(['m1', 'm2'])
  answer(mails(1, 2, 3))
  assert.deepEqual([shown(), list.removals.length], [[3], 2], 'the provider still answers with them')
  for (const removal of list.removalsOf(['m1'])) removal.reconciled = true
  answer(mails(2, 3))
  assert.deepEqual([shown(), list.removals.length], [[3], 1], 'the first is gone for good')
  const asked = reloads()
  t.mock.timers.tick(30_000)
  assert.equal(reloads(), asked + 1, 'when the time is up it asks once more')
  answer(mails(2, 3))
  assert.deepEqual([shown(), list.removals.length], [[2, 3], 0], 'and then believes the answer')
})

test('in a virtual folder one message decides, and the rest of the conversation can stay', () => {
  const { answer, remove, shown } = open([1], { isVirtual: true })
  answer([mail(1, { messageIds: ['m1', 'own-reply'] }), mail(2)], 'replace')
  remove(['m1'])
  assert.deepEqual(shown(), [2])
  answer([mail(1, { messageIds: ['own-reply'] }), mail(2)])
  assert.deepEqual(shown(), [1, 2])
})

test('a search result leaves too; the folder keeps a conversation that only partly left', () => {
  const { list, remove, shown } = open([1, 2])
  const result = mail(7, { messageIds: ['m7', 'own-reply'] })
  remove(['m7'], { search: 'local:hei', results: [result, mail(1)] })
  const [removal] = list.removals
  assert.deepEqual([removal.search, [...removal.threads], shown()], ['local:hei', ['t7'], [1, 2]])
  assert.deepEqual([list.takesOutResult(removal, result), list.takesOut(removal, result)], [true, false])
  assert.deepEqual(list.withoutRemoved([result, mail(1)]).map(row => row.threadId), ['t1'])
  list.settle(['m7'])
  assert.equal(list.withoutRemoved([result]).length, 1, 'a later search is believed')
})

test('older mail goes to the end; a row kept in its place is known as such and can be taken out', () => {
  const { list, answer, shown } = open([1, 2])
  answer(mails(1, 2, 3, 4), 'append')
  assert.deepEqual(shown(), [1, 2, 3, 4])
  answer(mails(1, 3, 4))
  assert.deepEqual([shown(), list.orderChanged], [[1, 2, 3, 4], true])
  assert.deepEqual(list.rows.map(row => list.isRetained(row)), [false, true, false, false])
  list.forget(list.rows[1])
  assert.deepEqual([shown(), list.orderChanged], [[1, 3, 4], false])
})

test('an empty screen is not a frozen order', () => {
  const { list, answer, shown } = open([1])
  list.clear()
  assert.deepEqual([shown(), list.total, list.isRetained(mail(1))], [[], 0, false])
  answer(mails(1, 2))
  assert.deepEqual([shown(), list.newMailCount], [[1, 2], 0])
})
