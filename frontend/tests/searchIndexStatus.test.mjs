// The state of the search index under the open folder, on the module the list uses.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { setImmediate as settle } from 'node:timers/promises'
import { loadModule } from './support/loadModule.mjs'

const listeners = new Map()
const answers = { GetFTSIndexStatus: async () => ({ isComplete: false, totalCount: 8, indexedCount: 3 }), IsFTSIndexing: async () => true }
globalThis.window = {
  runtime: { EventsOnMultiple: (name, handle) => { listeners.set(name, handle); return () => listeners.delete(name) } },
  go: { app: { App: new Proxy({}, { get: (_, name) => answers[name] }) } },
}
const { SearchIndexStatus } = await loadModule('components/list/searchIndexStatus.svelte.ts')
const { BackendEvents } = await loadModule('components/list/backendEvents.ts')
const emit = (name, data) => listeners.get(name)?.(data)
const state = status => [status.complete, status.running, status.progress]

function open(folderId = 'inbox') {
  const events = new BackendEvents(), status = new SearchIndexStatus(() => folderId)
  status.listen(events)
  return { events, status }
}

test('before anything is known the index counts as complete, so no notice flashes', () => assert.deepEqual(state(open().status), [true, false, 0]))

test('opening a folder reads how far its index is', async () => {
  const { status } = open()
  await status.check()
  assert.deepEqual(state(status), [false, true, 38])
})

test('a view without an index asks nothing', async () => {
  answers.GetFTSIndexStatus = () => assert.fail('must not ask')
  await open(null).status.check()
})

test('progress and completion count only for the open folder', () => {
  const { status } = open()
  emit('fts:progress', { folderId: 'other', percentage: 50 })
  assert.deepEqual(state(status), [true, false, 0])
  emit('fts:progress', { folderId: 'inbox', percentage: 50 })
  assert.deepEqual(state(status), [false, true, 50])
  emit('fts:complete', { folderId: 'other' })
  assert.deepEqual(state(status), [false, true, 50])
  emit('fts:complete', { folderId: 'inbox' })
  assert.deepEqual(state(status), [true, false, 100])
})

test('the whole indexing run starting or ending counts for every folder', () => {
  const { status } = open()
  emit('fts:indexing', { status: 'started' })
  assert.deepEqual(state(status), [true, true, 0])
  emit('fts:progress', { folderId: 'inbox', percentage: 20 })
  emit('fts:indexing', { status: 'something else' })
  assert.deepEqual(state(status), [false, true, 20])
  emit('fts:indexing', { status: 'completed' })
  assert.deepEqual(state(status), [true, false, 20])
})

test('a failed question leaves the state as it was', async t => {
  t.mock.method(console, 'error', () => {})
  answers.GetFTSIndexStatus = async () => { throw new Error('helper away') }
  const { status } = open()
  await status.check(); await settle()
  assert.deepEqual(state(status), [true, false, 0])
})

test('a closed list stops its listeners', () => {
  const { events, status } = open()
  events.stop()
  assert.equal(listeners.size, 0)
  emit('fts:progress', { folderId: 'inbox', percentage: 50 })
  assert.deepEqual(state(status), [true, false, 0])
})
