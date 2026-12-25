// How the list asks the mail providers, on the module it uses.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { loadModule } from './support/loadModule.mjs'

const calls = []
globalThis.window = { go: { app: { App: new Proxy({}, { get: (_, name) => async (...args) => { calls.push([name, ...args]); return { conversations: [], cursor: '', issues: [] } } }) } } }
const { ProviderSearch } = await loadModule('components/list/providerSearch.svelte.ts')

test('a list asks in one session of its own, and cancels only that', async () => {
  const one = new ProviderSearch(), other = new ProviderSearch()
  await one.page({ virtualFolderId: 'v1', filter: 'unread', limit: 50 })
  await one.page({ query: 'hei', accountIds: ['A'], filter: '', limit: 100 }, 'page-2')
  one.cancel()
  await other.page({ filter: '', limit: 50 })
  const [first, second, cancel, elsewhere] = calls
  const { sessionId, ...request } = first[1]
  assert.deepEqual({ ...request, folderIds: request.folderIds ?? null }, { query: '', accountIds: [], folderIds: null, virtualFolderId: 'v1', cursor: '', limit: 50, filter: 'unread' })
  assert.deepEqual([second[1].query, second[1].accountIds, second[1].virtualFolderId, second[1].cursor], ['hei', ['A'], '', 'page-2'])
  assert.ok(sessionId)
  assert.deepEqual([second[1].sessionId, cancel], [sessionId, ['CancelMailSearch', sessionId]])
  assert.notEqual(elsewhere[1].sessionId, sessionId)
})

test('a warning and a failure are told apart, each with the account it is about', () => {
  const search = new ProviderSearch()
  search.report({ issues: [{ accountName: 'Työ', message: 'hidas', warning: true }, { accountName: 'Koti', message: 'ei vastaa' }, { accountName: 'Muu', message: 'poissa', warning: false }] })
  assert.deepEqual([search.warnings, search.issues], ['Työ: hidas', 'Koti: ei vastaa · Muu: poissa'])
  search.report({ issues: null })
  assert.deepEqual([search.warnings, search.issues], ['', ''])
})
