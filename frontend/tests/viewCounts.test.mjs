// The numbers on Unread and Later, on the module the list uses.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { loadModule } from './support/loadModule.mjs'

let asked = []
globalThis.window = { go: { app: { App: new Proxy({}, { get: (_, name) => (...args) => new Promise((resolve, reject) => asked.push({ call: [name, ...args], resolve, reject })) }) } } }
const { ViewCounts } = await loadModule('components/list/viewCounts.svelte.ts')
const inbox = { accountId: 'A', folderId: 'inbox', unified: false }
const shown = counts => [counts.unread, counts.readLater]
const answer = (questions, unread, readLater) => { questions[0].resolve(unread); questions[1].resolve(readLater) }
const take = () => asked.splice(0)

test('a folder and a shared scope are counted by their own questions', async () => {
  const counts = new ViewCounts()
  const done = counts.refresh(inbox)
  const questions = take()
  assert.deepEqual(questions.map(item => item.call), [['GetConversationCount', 'A', 'inbox', 'unread'], ['GetConversationCount', 'A', 'inbox', 'readLater']])
  assert.deepEqual(shown(counts), [null, null])
  answer(questions, 7, 3); await done
  assert.deepEqual(shown(counts), [7, 3])
  void counts.refresh({ accountId: 'unified', folderId: 'inbox', unified: true })
  assert.deepEqual(take().map(item => item.call), [['GetUnifiedFolderCount', 'inbox', 'unread'], ['GetUnifiedFolderCount', 'inbox', 'readLater']])
})

test('a slow answer for the folder that was left does not replace the counts of the open one', async () => {
  const counts = new ViewCounts()
  const slow = counts.refresh(inbox), late = take()
  const quick = counts.refresh({ ...inbox, folderId: 'work' })
  answer(take(), 2, 1); await quick
  answer(late, 99, 99); await slow
  assert.deepEqual(shown(counts), [2, 1])
})

test('one failed count leaves only that number out', async () => {
  const counts = new ViewCounts()
  const done = counts.refresh(inbox), [unread, later] = take()
  unread.reject(new Error('away')); later.resolve(4); await done
  assert.deepEqual(shown(counts), [null, 4])
})

test('a view without counts asks nothing and shows none', async () => {
  const counts = new ViewCounts()
  const done = counts.refresh(inbox)
  answer(take(), 7, 3); await done
  await counts.refresh(null)
  assert.deepEqual(take(), [])
  assert.deepEqual(shown(counts), [null, null])
})
