// Reading ahead on hover and on load, on the module the list uses.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { setTimeout as wait } from 'node:timers/promises'
import { loadModule } from './support/loadModule.mjs'

const calls = []
globalThis.window = { go: { app: { App: new Proxy({}, { get: (_, name) => async (...args) => { calls.push([name, ...args]); return name === 'GetConversation' ? { threadId: args[0], messages: [] } : null } }) } } }
const { RowPrefetch } = await loadModule('components/list/rowPrefetch.ts')
const view = { accountId: 'A', folderId: 'inbox', searching: false }
const take = () => calls.splice(0)

test('each message is asked for once, in the row\'s own folder, ten at most', () => {
  const prefetch = new RowPrefetch(() => view)
  prefetch.bodies({ threadId: 't', messageIds: ['1', '2'] })
  prefetch.bodies({ threadId: 't', messageIds: ['1', '2', '3'] })
  prefetch.bodies({ threadId: 't', messageIds: ['1', '2', '3'] })
  prefetch.bodies({ threadId: 'u', accountId: 'B', folderId: 'archive', messages: [{ id: '4' }] })
  prefetch.bodies({ threadId: 'v', messageIds: Array.from({ length: 14 }, (_, i) => `m${i}`) })
  const asked = take()
  assert.deepEqual(asked.slice(0, 3), [
    ['PrefetchMessageBodies', 'A', 'inbox', ['1', '2']],
    ['PrefetchMessageBodies', 'A', 'inbox', ['3']],
    ['PrefetchMessageBodies', 'B', 'archive', ['4']],
  ])
  assert.equal(asked[3][3].length, 10)
  assert.equal(asked.length, 4)
})

test('a row without a real account or folder asks for nothing', () => {
  const prefetch = new RowPrefetch(() => ({ accountId: 'virtual', folderId: 'view', searching: false }))
  prefetch.bodies({ threadId: 't', messageIds: ['1'] })
  prefetch.bodies(undefined)
  new RowPrefetch(() => ({ accountId: null, folderId: null, searching: false })).bodies({ threadId: 't', messageIds: ['1'] })
  assert.deepEqual(take(), [])
})

test('moving over several rows reads only the one the pointer rests on', async () => {
  const prefetch = new RowPrefetch(() => view)
  prefetch.hover({ threadId: 'one', messageIds: ['h1'] })
  prefetch.hover({ threadId: 'two', messageIds: ['h2'] })
  await wait(130)
  assert.deepEqual(take(), [['PrefetchMessageBodies', 'A', 'inbox', ['h2']], ['GetConversation', 'two', 'inbox']])
})

test('a search result has its text downloaded, but its thread is not read ahead', async () => {
  const prefetch = new RowPrefetch(() => ({ ...view, searching: true }))
  prefetch.hover({ threadId: 'three', messageIds: ['h3'] })
  await wait(130)
  assert.deepEqual(take(), [['PrefetchMessageBodies', 'A', 'inbox', ['h3']]])
})
