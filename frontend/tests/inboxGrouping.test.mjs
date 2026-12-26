// The state behind the grouping link and the cards, on the module the list uses.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { loadModule } from './support/loadModule.mjs'

const stored = new Map()
globalThis.localStorage = { getItem: key => stored.get(key) ?? null, setItem: (key, value) => stored.set(key, value) }
globalThis.window = new EventTarget()
stored.set('eterno-mail:inbox-display', 'categories')
stored.set('eterno-mail:inbox-card-preferences', JSON.stringify({ news: { grouping: 'unified', visibleCount: 3, hiddenAccounts: [] } }))

const { InboxGrouping, flushSync, watch } = await loadModule('components/list/inboxGrouping.svelte.ts')
const card = (id, count, category = id) => ({ id, category, label: id, icon: '', conversations: Array.from({ length: count }, (_, i) => ({ threadId: `${id}${i}` })) })
const ids = rows => rows.map(row => row.threadId)

function open() {
  const settled = []
  const grouping = new InboxGrouping(() => settled.push(grouping.mode))
  return { grouping, settled, close: grouping.connect() }
}

test('the stored choice is read when the list opens', () => {
  const { grouping, settled, close } = open()
  assert.equal(grouping.mode, 'categories')
  assert.deepEqual(settled, [], 'opening the list does not touch the order')
  close()
})

test('a card shows its first rows until "show all"; other groups have no limit', () => {
  const { grouping, settled, close } = open()
  const news = card('news', 5), read = card('read', 5)
  assert.deepEqual(ids(grouping.rowsOf(news)), ['news0', 'news1', 'news2'])
  assert.equal(grouping.hasMore(news), true)
  assert.equal(grouping.hasMore(card('news', 3)), false, 'exactly full is not cut')
  assert.equal(grouping.rowsOf(read).length, 5)
  grouping.showAll('news')
  assert.equal(grouping.rowsOf(news).length, 5)
  assert.equal(grouping.hasMore(news), false)
  assert.equal(settled.length, 1)
  close()
})

test('the rows on screen leave out folded cards, but by day nothing is folded', () => {
  const { grouping, close } = open()
  const groups = [card('people', 2), card('news', 5)]
  grouping.toggleFolded('people')
  assert.equal(grouping.isFolded('people'), true)
  assert.deepEqual(ids(grouping.visibleRows(groups)), ['news0', 'news1', 'news2'])
  grouping.mode = 'chronological'
  assert.deepEqual(ids(grouping.visibleRows(groups)), ['people0', 'people1', 'news0', 'news1', 'news2'])
  grouping.mode = 'categories'
  grouping.toggleFolded('people')
  assert.equal(grouping.isFolded('people'), false)
  close()
})

test('switching settles the order first, is remembered, and opens all cards again', () => {
  const { grouping, settled, close } = open()
  grouping.toggleFolded('people')
  grouping.showAll('news')
  settled.length = 0
  grouping.switchMode()
  assert.equal(grouping.mode, 'chronological')
  assert.equal(settled[0], 'categories', 'the order is settled before the rows are divided anew')
  assert.equal(stored.get('eterno-mail:inbox-display'), 'chronological')
  assert.equal(grouping.isFolded('people'), false)
  grouping.switchMode()
  assert.equal(grouping.mode, 'categories')
  assert.equal(grouping.hasMore(card('news', 5)), true)
  close()
})

test('a change made in Settings reaches an open list, and a closed list no longer listens', () => {
  const { grouping, settled, close } = open()
  grouping.toggleFolded('people')
  settled.length = 0
  window.dispatchEvent(new Event('postilaatikko:inbox-card-preferences-change'))
  assert.equal(grouping.optionsVersion, 1)
  assert.equal(grouping.isFolded('people'), false)
  assert.equal(settled.length, 1)
  window.dispatchEvent(new CustomEvent('postilaatikko:inbox-display-change', { detail: 'chronological' }))
  assert.equal(grouping.mode, 'chronological')
  window.dispatchEvent(new CustomEvent('postilaatikko:inbox-display-change', { detail: 'nonsense' }))
  assert.equal(grouping.mode, 'chronological')
  close()
  window.dispatchEvent(new CustomEvent('postilaatikko:inbox-display-change', { detail: 'categories' }))
  assert.equal(grouping.mode, 'chronological')
})

test('folding a card, showing all of it and switching each redraw the list', () => {
  const { grouping, close } = open()
  grouping.mode = 'categories'
  const groups = [card('people', 1), card('news', 4)]
  const drawn = []
  const stop = watch(() => { drawn.push(ids(grouping.visibleRows(groups)).length) })
  grouping.toggleFolded('people'); flushSync()
  grouping.showAll('news'); flushSync()
  grouping.switchMode(); flushSync()
  stop()
  assert.deepEqual(drawn, [4, 3, 4, 4], 'by day: news is cut to three again and people are back')
  close()
})
