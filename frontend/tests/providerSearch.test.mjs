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

const slow = { accountName: 'Työ', message: 'hidas', warning: true }, silent = { accountName: 'Koti', message: 'ei vastaa' }, gone = { accountName: 'Muu', message: 'poissa' }

test('a warning and a failure are told apart, each with the account it is about', () => {
  const search = new ProviderSearch()
  search.report({ issues: [slow, silent, gone] })
  assert.deepEqual([search.warnings, search.issues], ['Työ: hidas', 'Koti: ei vastaa · Muu: poissa'])
  search.report({ issues: null })
  assert.deepEqual([search.warnings, search.issues], ['', ''])
})

test('what is said about a search goes with it, and what was said about the folder comes back', () => {
  const search = new ProviderSearch()
  search.report({ issues: [slow] })
  search.reportSearch({ issues: [silent] })
  assert.deepEqual([search.warnings, search.issues], ['', 'Koti: ei vastaa'])
  // The folder is refreshed meanwhile, and fails.
  search.failed('palvelin poissa')
  assert.equal(search.issues, 'Koti: ei vastaa')
  search.searchClosed()
  assert.deepEqual([search.warnings, search.issues], ['Työ: hidas', 'palvelin poissa'])
  search.failed('')
  assert.deepEqual([search.warnings, search.issues], ['Työ: hidas', ''])
  search.reportSearch({ issues: [gone] })
  search.clear()
  assert.deepEqual([search.warnings, search.issues], ['', ''])
})
