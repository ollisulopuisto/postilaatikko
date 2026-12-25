// The search on the mail server and what both searches share, on the modules
// the list uses. Opening a result is in laterActionSurfaces.test.mjs; the
// whole in the browser in searchSources.browser.test.mjs.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { loadModule } from './support/loadModule.mjs'

const waiting = []
const ask = name => (...args) => new Promise((answer, fail) => waiting.push({ name, args, answer, fail }))
globalThis.window = { go: { app: { App: { IMAPSearchFolder: ask('folder'), IMAPSearchUnifiedInbox: ask('unified') } } } }
const { ServerSearch } = await loadModule('components/list/serverSearch.svelte.ts')
const { SearchResults } = await loadModule('components/list/searchResults.svelte.ts')

const folder = { accountId: 'A', folderId: 'inbox', isUnified: false }
const hit = n => ({ accountId: 'A', folderId: 'inbox', uid: n, messageId: `m${n}`, isLocal: true })
const answer = (numbers, totalCount) => ({ results: numbers.map(hit), totalCount })
const uids = search => search.rows.map(row => row._uid)
function open({ withoutRemoved = rows => rows } = {}) {
  waiting.length = 0
  const selected = []
  return { search: new ServerSearch(withoutRemoved, row => selected.push(row._uid)), selected }
}
/** A search that has found these. */
async function found(numbers, total = numbers.length, options) {
  const state = open(options), run = state.search.run('hei', folder)
  waiting.shift().answer(answer(numbers, total)); await run
  return state
}

test('a folder and the shared inbox are asked for the first results, or for all', () => {
  const { search } = open()
  void search.run('hei', folder); void search.run('hei', folder, true)
  void search.run('hei', { accountId: 'unified', folderId: 'inbox', isUnified: true })
  assert.deepEqual(waiting.map(call => [call.name, ...call.args]), [['folder', 'A', 'inbox', 'hei', 200], ['folder', 'A', 'inbox', 'hei', 0], ['unified', 'hei', 200]])
})

test('the first result is selected, and the count is what the server has', async () => {
  const { search, selected } = await found([1, 2], 40)
  assert.deepEqual([uids(search), search.total, search.busy, search.error, selected], [[1, 2], 40, false, null, [1]])
})

test('mail that an action is taking away is left out and not counted', async () => {
  const { search } = await found([1, 2, 3], 3, { withoutRemoved: rows => rows.filter(row => row._uid !== 2) })
  assert.deepEqual(uids(search), [1, 3])
})

test('only the latest question is answered; a late failure is not shown either', async () => {
  const { search, selected } = open()
  const first = search.run('he', folder), second = search.run('hei', folder)
  const [early, late] = waiting
  late.answer(answer([2], 1)); await second
  early.answer(answer([1], 1)); await first
  assert.deepEqual([uids(search), selected, search.busy], [[2], [2], false])
  const third = search.run('hein', folder); search.stop()
  waiting.at(-1).fail(new Error('timeout')); await third
  assert.deepEqual([search.error, search.busy, uids(search)], [null, false, [2]])
})

test('while the question is being typed the search still counts as running', async () => {
  const { search } = open()
  const run = search.run('hei', folder)
  search.supersede()
  waiting[0].answer(answer([1], 1)); await run
  assert.deepEqual([search.busy, uids(search)], [true, []])
})

test('a failure is told by its kind, and the next search forgets it', async t => {
  t.mock.method(console, 'error', () => {})
  const { search } = open()
  const run = search.run('hei', folder)
  waiting[0].fail(new Error('something odd')); await run
  assert.deepEqual([search.error, search.busy], ['other', false])
  void search.run('hei', folder)
  assert.equal(search.error, null)
})

test('a removed result stays away from later answers to the same question, and the action chooses the next row', async () => {
  const { search, selected } = await found([1, 2, 3], 10)
  search.remove('hei', ['m2'])
  assert.deepEqual([uids(search), search.total], [[1, 3], 9])
  const again = search.run('hei', folder)
  waiting.at(-1).answer(answer([1, 2, 3], 10)); await again
  assert.deepEqual([uids(search), search.total, selected], [[1, 3], 9, [1]])
  search.stop()
  const other = search.run('moi', folder)
  waiting.at(-1).answer(answer([2], 1)); await other
  assert.deepEqual([uids(search), selected], [[2], [1, 2]], 'another question')
})

test('removing a result ends the search under way; other mail does not', async () => {
  const { search } = await found([1, 2])
  const run = search.run('hei', folder)
  search.remove('hei', ['elsewhere', 'm3'])
  assert.equal(search.busy, true)
  waiting.at(-1).answer(answer([1, 2, 3], 3)); await run
  assert.deepEqual([uids(search), search.total], [[1, 2], 2])
  const second = search.run('hei', folder)
  search.remove('hei', ['m1'])
  assert.equal(search.busy, false)
  waiting.at(-1).answer(answer([1, 2, 3], 3)); await second
  assert.deepEqual(uids(search), [2])
})

test('a result the server no longer has is removed by itself, also when it was never listed', async () => {
  const { search } = await found([1, 2])
  const [{ result }] = search.holding(['m2'])
  assert.equal(search.remove('hei', [], ['A:inbox:uid:2'])[0].result, result)
  assert.deepEqual(uids(search), [1])
  const run = search.run('hei', folder)
  search.remove('hei', [], ['A:inbox:uid:9'])
  waiting.at(-1).answer(answer([1, 9], 2)); await run
  assert.deepEqual([uids(search), search.busy], [[1], false], 'the answer is from before')
})

test('undo brings results back to their places, and to the search they were found with', async () => {
  const { search } = await found([1, 2, 3, 4], 10)
  search.remove('hei', ['m2', 'm3'])
  search.undoableAs('', ['m2'])
  search.undoableAs('op', ['m2', 'm3'])
  search.undo('other', 'hei')
  assert.deepEqual(uids(search), [1, 4])
  void search.run('hei', folder)
  search.undo('op', 'hei')
  assert.deepEqual([uids(search), search.total, search.busy], [[1, 2, 3, 4], 10, false])
  search.undo('op', 'hei')
  assert.equal(search.total, 10, 'once')
  search.remove('hei', ['m2'])
  search.undo('op', 'hei')
  assert.deepEqual(uids(search), [1, 3, 4], 'an undo that is spent does not bring it back')
  search.putBack(['m2'], 'hei')
  const again = search.run('hei', folder)
  waiting.at(-1).answer(answer([1, 2, 3, 4], 10)); await again
  assert.deepEqual(uids(search), [1, 2, 3, 4], 'the next answer may hold them')

  search.remove('hei', ['m1']); search.undoableAs('late', ['m1'])
  search.undo('late', 'heippa')
  assert.deepEqual(uids(search), [2, 3, 4])
})

test('an action that failed puts its results back', async () => {
  const { search } = await found([1, 2])
  search.remove('hei', ['m1'])
  search.putBack(['m1', 'unknown'], 'hei')
  assert.deepEqual([uids(search), search.total], [[1, 2], 2])
})

test('leaving the server keeps what it found; clearing keeps nothing', async () => {
  const { search } = await found([1, 2], 5)
  void search.run('hei', folder)
  search.stop()
  assert.deepEqual([uids(search), search.total, search.busy], [[1, 2], 5, false])
  search.error = 'timeout'
  void search.run('hei', folder); search.error = 'timeout'
  search.clear()
  assert.deepEqual([uids(search), search.total, search.busy, search.error], [[], 0, false, null])
})

test('two rows of one conversation leave together, and the count never goes below what is shown', () => {
  const search = new SearchResults()
  search.rows = [{ threadId: 't', folderId: 'inbox', messageIds: ['m1', 'm2'] }, { threadId: 't', folderId: 'work', messageIds: ['m1'] }, { threadId: 'u', folderId: 'inbox', messageIds: ['m3'] }]
  search.total = 1
  assert.equal(search.remove('hei', ['m1']).length, 2)
  assert.deepEqual([search.rows.map(row => row.threadId), search.total], [['u'], 1])
})
