// The search in this computer's mail and at the providers, on the module the
// list uses. What it shares with the server search is in serverSearch.test.mjs.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { loadModule } from './support/loadModule.mjs'

const { LocalSearch } = await loadModule('components/list/localSearch.svelte.ts')

const row = (n, more = {}) => ({ threadId: `t${n}`, accountId: 'A', messageIds: [`m${n}`], latestDate: `2026-11-${String(30 - n).padStart(2, '0')}T10:00:00Z`, ...more })
const rows = (...numbers) => numbers.map(n => row(n))
const ids = search => search.rows.map(item => Number(item.threadId.slice(1)))
function open({ withoutRemoved = found => found } = {}) {
  const asked = [], selected = []
  const search = new LocalSearch(2, (...args) => new Promise((answer, fail) => asked.push({ args, answer, fail })), withoutRemoved, found => selected.push(found[0].threadId))
  return { search, asked, selected }
}
async function found(page, options) {
  const state = open(options), run = state.search.run('hei')
  state.asked.shift().answer(page); await run
  return state
}

test('the first page is shown newest first, and its first row is chosen', async () => {
  const { search, selected } = await found({ rows: rows(2, 1), total: 5 })
  assert.deepEqual([ids(search), search.total, search.busy, selected], [[1, 2], 5, false, ['t1']])
  search.order = 'oldest'; search.arrange()
  assert.deepEqual(ids(search), [2, 1])
})

test('refreshing keeps the chosen row', async () => {
  const { search, asked, selected } = await found({ rows: rows(1), total: 1 })
  const run = search.run('hei', true)
  asked[0].answer({ rows: rows(3, 1), total: 2 }); await run
  assert.deepEqual([ids(search), selected], [[1, 3], ['t1']])
})

test('pages follow each other; a row that is there already is not repeated', async t => {
  t.mock.method(console, 'error', () => {})
  const { search, asked } = await found({ rows: rows(1, 2), total: 5 })
  const more = search.more('hei')
  assert.deepEqual(asked[0].args, ['hei', 2, ''])
  asked.shift().answer({ rows: rows(2, 3) }); await more
  assert.deepEqual([ids(search), search.total], [[1, 2, 3], 5])
  const next = search.more('hei')
  assert.deepEqual(asked[0].args, ['hei', 4, ''])
  asked.shift().fail(new Error('odd')); await next
  void search.more('hei')
  assert.deepEqual(asked[0].args, ['hei', 4, ''], 'the page that failed is asked again')
  void search.run('hei')
  assert.deepEqual(asked[1].args, ['hei', 0, ''], 'a new search begins from the start')
})

test('one page at a time', async () => {
  const { search, asked } = await found({ rows: rows(1, 2), total: 5 })
  void search.more('hei'); void search.more('hei')
  assert.equal(asked.length, 1)
})

test('a source with a cursor is followed to its end; it tells only that there is more', async () => {
  let shown = 0
  const { search, asked } = await found({ rows: rows(1, 2), cursor: 'p2', shown: () => { shown += 1 } })
  assert.deepEqual([search.total, search.cursor, shown], [3, 'p2', 1])
  const more = search.more('hei')
  assert.deepEqual(asked[0].args, ['hei', 2, 'p2'])
  asked.shift().answer({ rows: rows(3), cursor: '', shown: () => { shown += 1 } }); await more
  assert.deepEqual([ids(search), search.total, search.cursor, shown], [[1, 2, 3], 3, '', 2])
  const none = search.more('hei')
  asked.shift().answer(null); await none
  assert.deepEqual([ids(search), search.busy], [[1, 2, 3], false])
})

test('an empty page ends a counted list', async () => {
  const { search, asked } = await found({ rows: rows(1, 2), total: 4 })
  const more = search.more('hei')
  asked[0].answer({ rows: [], total: 4 }); await more
  assert.equal(search.total, 2)
})

test('mail that an action is taking away is neither shown nor counted', async () => {
  const withoutRemoved = found => found.filter(item => item.threadId !== 't2')
  const { search } = await found({ rows: rows(1, 2), total: 5 }, { withoutRemoved })
  assert.deepEqual([ids(search), search.total], [[1], 4])
  const { search: paged } = await found({ rows: rows(1, 2), cursor: 'p2' }, { withoutRemoved })
  assert.equal(paged.total, 2)
})

test('answers and failures that come too late change nothing', async () => {
  for (const leave of ['supersede', 'stop', 'clear', 'run']) for (const step of ['run', 'more']) for (const outcome of ['answer', 'fail']) {
    const { search, asked, selected } = await found({ rows: rows(1), total: 3 })
    const late = search[step]('hei')
    const before = leave === 'clear' ? [] : [1]
    if (leave === 'run') void search.run('heippa'); else search[leave]()
    let shown = 0
    asked[0][outcome](outcome === 'answer' ? { rows: rows(9), total: 9, cursor: 'late', shown: () => { shown += 1 } } : new Error('late')); await late
    assert.deepEqual([ids(search), search.cursor, search.error, selected, shown], [before, '', null, ['t1'], 0], `${leave} ${step} ${outcome}`)
    // Typing and a new search go on searching; the others have ended it.
    assert.equal(search.busy, leave === 'supersede' || leave === 'run', `${leave} ${step} ${outcome}`)
  }
})

test('a failure is told by its kind and keeps the rows; a cancelled search is no failure', async t => {
  t.mock.method(console, 'error', () => {})
  const { search, asked } = await found({ rows: rows(1), total: 3 })
  const run = search.run('hei')
  asked.shift().fail(new Error('something odd')); await run
  assert.deepEqual([search.error, ids(search), search.busy], ['other', [1], false])
  const again = search.run('hei')
  assert.equal(search.error, null)
  asked.shift().fail(new Error('context canceled')); await again
  assert.deepEqual([search.error, search.busy], [null, false])
})

test('after paging, a new search pages from its own start; clearing forgets the next page', async () => {
  const { search, asked } = await found({ rows: rows(1, 2), cursor: 'p2' })
  const more = search.more('hei')
  asked.shift().answer({ rows: rows(3), cursor: 'p3' }); await more
  const other = search.run('moi')
  asked.shift().answer({ rows: rows(4), cursor: 'q2' }); await other
  void search.more('moi')
  assert.deepEqual(asked[0].args, ['moi', 2, 'q2'])
  search.clear()
  assert.deepEqual([ids(search), search.total, search.cursor, search.busy], [[], 0, '', false])
})
