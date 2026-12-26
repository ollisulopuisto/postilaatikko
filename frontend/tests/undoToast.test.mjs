// Taking an action back from the notification that told about it.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { get } from 'svelte/store'
import { viteModules } from './fixtures/viteModules.mjs'

const events = [], asked = []
let waiting = null, refused = new Set()
globalThis.window = Object.assign(new EventTarget(), { go: { app: { App: { UndoOperation: async id => {
  asked.push(id)
  await waiting?.promise
  if (refused.has(id)) throw new Error('gone')
  return `archived ${id}`
} } } } })
for (const what of ['created', 'completed']) window.addEventListener(`postilaatikko:undo-operation-${what}`, event => events.push([what, event.detail]))

globalThis.document = { documentElement: { setAttribute() {} } }

const load = await viteModules()
const { BatchedUndo, undoable, undoOperation } = await load('components/list/undoToast.ts')
const { toasts } = await load('stores/toast.ts')
await (await load('i18n/index.ts')).initI18n('en')

const shown = id => get(toasts).find(toast => toast.id === id)
const settle = () => new Promise(resolve => setTimeout(resolve, 2))
const press = async id => { shown(id).actions[0].onClick(); await settle() }
test.beforeEach(() => { events.length = asked.length = 0; waiting = null; refused = new Set() })
test.after(() => { for (const toast of get(toasts)) toasts.remove(toast.id) })

test('what was done is told, and can be taken back once, in the same notification', async () => {
  let after = 0
  const id = undoable('Archived', 'a1', { messageIds: ['m1', 'm2'], action: 'archive', after: () => { after++ } })
  assert.deepEqual(events, [['created', { operationId: 'a1', messageIds: ['m1', 'm2'], action: 'archive' }]])
  assert.deepEqual([shown(id).message, shown(id).type, shown(id).actions.map(a => a.label)], ['Archived', 'success', ['Undo']])

  waiting = Promise.withResolvers()
  const undo = shown(id).actions[0].onClick
  undo(); undo(); await settle()
  assert.deepEqual([asked, shown(id).message, shown(id).actions, after], [['a1'], 'Undoing…', [], 0])
  waiting.resolve(); await settle()
  assert.deepEqual([shown(id).message, shown(id).type, after], ['Undone: archived a1', 'success', 1])
  assert.deepEqual(events.at(-1), ['completed', 'a1'], 'the lists bring the mail back')
  undo(); await settle()
  assert.deepEqual(asked, ['a1'], 'nothing is undone twice')
})

test('without anything to take back there is no button, and nothing is announced', () => {
  for (const operation of ['', undefined, [], ['']]) {
    const id = undoable('Deleted', operation, { messageIds: ['m1'], action: 'trash' })
    assert.deepEqual(shown(id).actions, [])
  }
  assert.deepEqual(events, [])
})

test('a failure is told in the same notification, and it can be tried again elsewhere', async t => {
  t.mock.method(console, 'error', () => {})
  let after = 0
  refused.add('a2')
  const id = undoable('Moved', 'a2', { after: () => { after++ } })
  await press(id)
  assert.deepEqual([shown(id).message, shown(id).type, shown(id).actions, after], ['Undo failed.', 'error', [], 0])
  assert.deepEqual(events, [])
  refused.clear()
  const again = undoable('Moved', 'a2')
  await press(again)
  assert.equal(shown(again).message, 'Undone: archived a2')
})

test('undone from the notification and from the history at once, it is done once and both know', async () => {
  waiting = Promise.withResolvers()
  const id = undoable('Moved', 'h1')
  const history = undoOperation('h1')
  shown(id).actions[0].onClick(); await settle()
  waiting.resolve()
  assert.equal(await history, 'archived h1'); await settle()
  assert.equal(shown(id).message, 'Undone: archived h1')
  assert.deepEqual([asked, events], [['h1'], [['completed', 'h1']]])
})

test('several operations are taken back latest first, and what was reached is told', async t => {
  t.mock.method(console, 'error', () => {})
  let after = 0
  const all = undoable('Snoozed', ['s1', 's2', 's3'], { after: () => { after++ } })
  await press(all)
  assert.deepEqual([asked.splice(0), shown(all).message, after], [['s3', 's2', 's1'], 'Undone: 3 × archived s1', 1])

  refused.add('t1')
  const some = undoable('Snoozed', ['t1', 't2'], { after: () => { after++ } })
  await press(some)
  assert.deepEqual([shown(some).message, shown(some).type, after], ['Undo failed. (1/2)', 'error', 2], 'the list shows the one that came back')
})

test('mail archived one after another shares a notification', async t => {
  t.mock.timers.enable({ apis: ['Date'], now: 1_000_000 })
  const batch = new BatchedUndo(() => 'Archived')
  const count = () => get(toasts).length
  const before = count()
  batch.add('b1'); t.mock.timers.tick(1700); batch.add('b2'); t.mock.timers.tick(1700); batch.add('b3')
  assert.equal(count(), before + 1)
  const first = get(toasts).at(-1)
  assert.equal(first.message, 'Archived (3)')
  t.mock.timers.tick(1900); batch.add('b4')
  const second = get(toasts).at(-1)
  assert.notEqual(second.id, first.id); assert.equal(second.message, 'Archived')

  // Undone: the next one starts anew. The undone notification is not added to.
  await press(second.id)
  batch.add('b5')
  assert.equal(shown(second.id).message, 'Undone: archived b4')
  assert.equal(get(toasts).at(-1).message, 'Archived')
  await press(first.id)
  assert.deepEqual(asked, ['b4', 'b3', 'b2', 'b1'])
  assert.equal(shown(first.id).message, 'Undone: 3 × archived b1')

  // Closed by hand: the next one is told about in a new notification.
  toasts.remove(get(toasts).at(-1).id)
  batch.add('b6'); batch.add('')
  assert.deepEqual(get(toasts).slice(-2).map(toast => [toast.message, toast.actions.length]), [['Archived', 1], ['Archived', 0]])
})
